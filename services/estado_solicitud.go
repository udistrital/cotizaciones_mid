package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/beego/beego/v2/core/logs"

	"github.com/udistrital/cotizaciones_mid/models"
)

// MinimoCaracteresJustificacion es el largo mínimo de la justificación en las
// acciones que la exigen (RN-24). Se cuentan caracteres, no bytes.
const MinimoCaracteresJustificacion = 20

// Endpoint del CRUD con el historial de estados de la solicitud.
const endpointEstadoHistSolicitud = "hist_mst_solicitud_cotizacion_estado_hist"

// Mensajes públicos del cambio de estado.
const (
	msgAccionInvalida         = "Accion no es válida"
	msgEstadoActualInvalido   = "EstadoActualId debe ser un entero positivo"
	msgEstadoDesactualizado   = "El estado de la solicitud cambió. Actualice la información antes de decidir"
	msgEstadoSinAcciones      = "El estado actual de la solicitud no admite cambios"
	msgTransicionNoPermitida  = "La acción no está permitida desde el estado actual de la solicitud"
	msgTransicionDelSistema   = "Esta acción la ejecuta el sistema y no se puede solicitar directamente"
	msgRolNoAutorizado        = "No tiene permisos para ejecutar esta acción"
	msgJustificacionRequerida = "Justificacion es obligatoria para esta acción"
	msgJustificacionCorta     = "Justificacion debe tener al menos 20 caracteres"
	msgCambioNoConfigurado    = "El servicio de cambio de estado no está configurado correctamente"
	msgSolicitudNoConfigurada = "El servicio de solicitudes no está configurado correctamente"
	// Si el PUT falla, el CRUD pudo haber aplicado el cambio (por ejemplo, si
	// la respuesta se perdió): no se afirma que el estado no cambió.
	msgActualizarEstado    = "No fue posible confirmar el cambio de estado de la solicitud. Consulte la solicitud antes de intentarlo de nuevo"
	msgRegistrarHistorial  = "No fue posible registrar el cambio de estado. El estado no cambió"
	msgEstadoInconsistente = "No fue posible registrar el cambio de estado y el estado pudo quedar inconsistente. Contacte a soporte"
)

// EstadoSolicitudConfig reúne los valores que dependen del ambiente.
type EstadoSolicitudConfig struct {
	// TipoParametroEstadoSolicitud es el código del tipo de parámetro de los
	// estados de la solicitud (EST_SOL_COT).
	TipoParametroEstadoSolicitud string
	// Roles son los roles del autenticador que pertenecen a cada grupo.
	Roles map[GrupoRol][]string
}

// EstadoSolicitudService ejecuta las transiciones de estado de la solicitud de
// cotización y deja su trazabilidad en el historial de estados.
type EstadoSolicitudService struct {
	config     EstadoSolicitudConfig
	parametros ResolvedorParametros
	sesion     ResolvedorSesion
	validador  ValidadorCompletitudEnvio
}

// NewEstadoSolicitudService crea el service de cambio de estado. El validador
// de completitud es opcional para conservar las pruebas de transiciones que no
// necesitan el expediente completo.
func NewEstadoSolicitudService(
	config EstadoSolicitudConfig,
	parametros ResolvedorParametros,
	sesion ResolvedorSesion,
	validadores ...ValidadorCompletitudEnvio,
) *EstadoSolicitudService {
	var validador ValidadorCompletitudEnvio
	if len(validadores) > 0 {
		validador = validadores[0]
	}
	return &EstadoSolicitudService{config: config, parametros: parametros, sesion: sesion, validador: validador}
}

// estadoHistCRUD es la porción del historial de estados que usa el MID.
type estadoHistCRUD struct {
	Id            int    `json:"Id"`
	FechaCreacion string `json:"FechaCreacion"`
}

// CambiarEstado ejecuta la acción sobre la versión vigente de la solicitud.
//
// Orden de validación: datos (400), sesión (401), solicitud y versión (404 o
// 409), estado que ve el usuario (409), transición (409; también si la ejecuta
// el sistema), rol (403) y motivo
// (400). Luego actualiza el estado y registra el historial; si el historial
// falla, devuelve la solicitud a su estado anterior.
func (s *EstadoSolicitudService) CambiarEstado(
	ctx context.Context,
	solicitudID int,
	entrada models.CambioEstadoEntrada,
) (models.CambioEstado, error) {
	if solicitudID <= 0 {
		return models.CambioEstado{}, errorSolicitud(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	accion := normalizarAccion(entrada.Accion)
	if !accionConocida(accion) {
		return models.CambioEstado{}, errorSolicitud(http.StatusBadRequest, msgAccionInvalida, nil)
	}
	if entrada.EstadoActualId <= 0 {
		return models.CambioEstado{}, errorSolicitud(http.StatusBadRequest, msgEstadoActualInvalido, nil)
	}
	justificacion := strings.TrimSpace(entrada.Justificacion)
	if s.parametros == nil || s.sesion == nil || s.config.TipoParametroEstadoSolicitud == "" {
		return models.CambioEstado{}, errorSolicitud(http.StatusInternalServerError, msgCambioNoConfigurado,
			errors.New("faltan Parámetros, la sesión o el tipo de parámetro del estado"))
	}

	sesion, err := s.sesion.Resolver(ctx)
	if err != nil {
		return models.CambioEstado{}, err
	}

	if err := verificarSolicitudActiva(ctx, solicitudID); err != nil {
		return models.CambioEstado{}, aErrorSolicitud(err)
	}
	cabecera, err := consultarCabeceraVigente(ctx, solicitudID)
	if err != nil {
		return models.CambioEstado{}, aErrorSolicitud(err)
	}
	// Evita decisiones duplicadas o tomadas sobre información desactualizada.
	if cabecera.EstadoId != entrada.EstadoActualId {
		return models.CambioEstado{}, errorSolicitud(http.StatusConflict, msgEstadoDesactualizado, nil)
	}

	estados, err := resolverEstadosSolicitud(ctx, s.parametros, s.config.TipoParametroEstadoSolicitud)
	if err != nil {
		return models.CambioEstado{}, err
	}
	origen, ok := codigoDeEstado(estados, cabecera.EstadoId)
	if !ok {
		return models.CambioEstado{}, errorSolicitud(http.StatusConflict, msgEstadoSinAcciones,
			fmt.Errorf("el estado %d de la solicitud %d no está en la tabla de transiciones", cabecera.EstadoId, solicitudID))
	}
	transicion, ok := buscarTransicion(origen, accion)
	if !ok {
		return models.CambioEstado{}, errorSolicitud(http.StatusConflict, msgTransicionNoPermitida, nil)
	}
	if transicion.Sistema {
		return models.CambioEstado{}, errorSolicitud(http.StatusConflict, msgTransicionDelSistema, nil)
	}
	if !s.tieneGrupo(sesion.Roles, transicion.Grupos) {
		return models.CambioEstado{}, errorSolicitud(http.StatusForbidden, msgRolNoAutorizado, nil)
	}
	if justificacion == "" {
		if transicion.MotivoObligatorio {
			return models.CambioEstado{}, errorSolicitud(http.StatusBadRequest, msgJustificacionRequerida, nil)
		}
		justificacion = transicion.MotivoPorDefecto
	} else if transicion.MotivoObligatorio && utf8.RuneCountInString(justificacion) < MinimoCaracteresJustificacion {
		// RN-24: el mismo mínimo que aplica el MF en sus formularios de decisión.
		return models.CambioEstado{}, errorSolicitud(http.StatusBadRequest, msgJustificacionCorta, nil)
	}
	destinoID := estados[transicion.Destino]

	// El envío a proveedores exige que el expediente persistido esté completo.
	// Se valida después del rol y la transición para no exponer el detalle a
	// usuarios sin permiso o estados inválidos.
	if accion == AccionEnviar {
		if err := validarEnvioPersistido(ctx, s.validador, solicitudID, cabecera.Id); err != nil {
			return models.CambioEstado{}, err
		}
	}

	// 1. Cambia el estado de la versión vigente. El PUT del CRUD conserva los
	// campos que no se envían.
	if err := actualizarEstadoVersion(ctx, cabecera.Id, destinoID, sesion.TerceroId); err != nil {
		return models.CambioEstado{}, errorSolicitud(http.StatusBadGateway, msgActualizarEstado, err)
	}

	// 2. Registra la trazabilidad. Si falla, se deshace el paso 1 para no dejar
	// un estado sin historial.
	historial, err := registrarHistorialEstado(ctx, cabecera.Id, destinoID, sesion.TerceroId, justificacion)
	if err != nil {
		if errReversa := actualizarEstadoVersion(ctx, cabecera.Id, cabecera.EstadoId, sesion.TerceroId); errReversa != nil {
			logs.Critical("estado inconsistente: solicitud=%d version=%d quedó en %d sin historial (anterior %d): historial=%v reversa=%v",
				solicitudID, cabecera.Id, destinoID, cabecera.EstadoId, err, errReversa)
			return models.CambioEstado{}, errorSolicitud(http.StatusBadGateway, msgEstadoInconsistente, err)
		}
		return models.CambioEstado{}, errorSolicitud(http.StatusBadGateway, msgRegistrarHistorial, err)
	}

	return models.CambioEstado{
		SolicitudId:          solicitudID,
		VersionId:            cabecera.Id,
		Accion:               accion,
		EstadoAnterior:       models.EstadoSolicitud{Id: cabecera.EstadoId, Codigo: origen},
		EstadoNuevo:          models.EstadoSolicitud{Id: destinoID, Codigo: transicion.Destino},
		ResponsableTerceroId: sesion.TerceroId,
		Justificacion:        justificacion,
		Fecha:                historial.FechaCreacion,
	}, nil
}

// tieneGrupo indica si alguno de los roles del usuario pertenece a alguno de
// los grupos permitidos.
func (s *EstadoSolicitudService) tieneGrupo(roles []string, grupos []GrupoRol) bool {
	return rolEnGrupos(s.config.Roles, roles, grupos)
}

// rolEnGrupos indica si alguno de los roles del usuario está configurado en
// alguno de los grupos. La comparación ignora mayúsculas y espacios.
func rolEnGrupos(config map[GrupoRol][]string, roles []string, grupos []GrupoRol) bool {
	for _, g := range grupos {
		for _, permitido := range config[g] {
			for _, r := range roles {
				if strings.EqualFold(strings.TrimSpace(r), strings.TrimSpace(permitido)) {
					return true
				}
			}
		}
	}
	return false
}

// actualizarEstadoVersion cambia el estado de la versión de la solicitud y
// verifica que el CRUD lo haya guardado.
func actualizarEstadoVersion(ctx context.Context, versionID, estadoID, terceroID int) error {
	payload := map[string]any{
		"EstadoId":              estadoID,
		"RegistroActual":        true,
		"UsuarioModificacionId": terceroID,
	}
	var respuesta struct {
		Data cabeceraSolicitudCRUD `json:"Data"`
	}
	endpoint := fmt.Sprintf("%s/%d", endpointCabeceraSolicitud, versionID)
	ok, _, err := PutCotizaciones(ctx, endpoint, payload, &respuesta)
	if !ok {
		return err
	}
	if respuesta.Data.Id != versionID || respuesta.Data.EstadoId != estadoID {
		return fmt.Errorf("el CRUD respondió Id=%d EstadoId=%d al cambiar la versión %d al estado %d",
			respuesta.Data.Id, respuesta.Data.EstadoId, versionID, estadoID)
	}
	return nil
}

// registrarHistorialEstado crea el registro del historial de estados.
func registrarHistorialEstado(ctx context.Context, versionID, estadoID, terceroID int, justificacion string) (estadoHistCRUD, error) {
	payload := map[string]any{
		"HistMstSolicitudCotizacionId": map[string]any{"Id": versionID},
		"EstadoHistId":                 estadoID,
		"ResponsableTerceroId":         terceroID,
		"Justificacion":                justificacion,
	}
	var respuesta struct {
		Data estadoHistCRUD `json:"Data"`
	}
	ok, _, err := PostCotizaciones(ctx, endpointEstadoHistSolicitud, payload, &respuesta)
	if !ok {
		return estadoHistCRUD{}, err
	}
	if respuesta.Data.Id <= 0 {
		return estadoHistCRUD{}, errors.New("el CRUD respondió sin el Id del historial creado")
	}
	return respuesta.Data, nil
}

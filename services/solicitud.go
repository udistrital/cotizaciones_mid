package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// Endpoints del CRUD de cotizaciones usados por la solicitud.
const (
	endpointMstSolicitud    = "mst_solicitud_cotizacion"
	endpointHistSolicitud   = "hist_mst_solicitud_cotizacion"
	endpointEstadoHistorial = "hist_mst_solicitud_cotizacion_estado_hist"
)

// Mensajes públicos del dominio de solicitudes. No revelan host, puerto ni URL.
const (
	msgUsuarioCreacion               = "UsuarioCreacionId debe ser un entero positivo"
	msgUsuarioModificacion           = "UsuarioModificacionId debe ser un entero positivo"
	msgResponsableInvalido           = "ResponsableTerceroId debe ser un entero positivo"
	msgVigenciaInvalida              = "Vigencia debe ser un entero positivo"
	msgUnidadInvalida                = "UnidadEjecutoraId debe ser un entero positivo"
	msgTituloObligatorio             = "Titulo es obligatorio"
	msgIDInvalido                    = "El identificador de la versión de la solicitud debe ser un entero positivo"
	msgSolicitudNoExiste             = "La solicitud de cotización no existe"
	msgSolicitudNoBorrador           = "La solicitud de cotización no está en estado Borrador"
	msgVersionNoExiste               = "La versión de la solicitud de cotización no existe"
	msgVersionConflicto              = "La versión de la solicitud cambió durante la actualización. Intente de nuevo"
	msgModificacionVigenteNoEditable = "La versión en Modificando debe ser no vigente para editarse"
	msgCrearSolicitud                = "No fue posible registrar la solicitud de cotización"
	msgActualizarSolicitud           = "No fue posible actualizar la solicitud de cotización"
	msgConsultarSolicitud            = "No fue posible consultar la solicitud de cotización"
	msgConsultarEstado               = "No fue posible consultar el estado de la solicitud en Parámetros"
	msgServicioNoConfigurado         = "El servicio de solicitudes no está configurado correctamente"
	msgAutenticacionRequerida        = "Se requiere un token de autenticación válido"
	msgSinPermisoParametros          = "No tiene permisos para consultar el estado de la solicitud"
	msgNumeroNecesidad               = "NumeroNecesidad debe ser un entero o un código NEC-AAAA-NNNN"
	msgNumeroNecesidadObligatorio    = "NumeroNecesidad es obligatorio"
	msgOrdenadorObligatorio          = "OrdenadorGastoId es obligatorio"
	msgFechaInvalida                 = "Las fechas deben tener formato YYYY-MM-DD"
	msgCierreMenor                   = "FechaCierre debe ser posterior a FechaApertura"
	msgPaso2Incompleto               = "El paso 2 requiere dependencias, fechas y criterio de selección"
	msgVersionNoCreada               = "No se pudo crear la versión vigente de la solicitud"
	msgEstadoNoCreado                = "No se pudo registrar el historial de estado de la solicitud"
	msgCancelarSolicitud             = "No fue posible cancelar la solicitud de cotización"
	msgSinPermisoCancelar            = "No tiene permisos para cancelar esta solicitud de cotización"
	msgJustificacionCancelacion      = "La justificación de la cancelación es obligatoria"
)

var patronNumeroNecesidad = regexp.MustCompile(`^NEC-\d{4}-(\d+)$`)

// intentosEscrituraVersion es el número de veces que Actualizar lee y escribe la
// versión. Un cambio de FechaModificacion en el primer intento repite la escritura
// una vez; un segundo cambio responde 409.
const intentosEscrituraVersion = 2

// SolicitudConfig reúne los códigos de catálogo que dependen del ambiente.
type SolicitudConfig struct {
	TipoParametroEstadoSolicitud string
	CodigoEstadoBorrador         string
	CodigoEstadoCancelada        string
}

// ResolvedorEstado obtiene el Id de un parámetro por su código y el código de
// su tipo. Lo implementa ParametroResolver.
type ResolvedorEstado interface {
	ResolverPorCodigo(ctx context.Context, tipo, codigo string) (int, error)
}

// SolicitudService implementa el registro, la actualización y la consulta de
// solicitudes de cotización sobre cotizaciones_crud.
type SolicitudService struct {
	config     SolicitudConfig
	parametros ResolvedorEstado
}

// NewSolicitudService crea el service de solicitudes.
func NewSolicitudService(config SolicitudConfig, parametros ResolvedorEstado) *SolicitudService {
	return &SolicitudService{config: config, parametros: parametros}
}

// SolicitudError describe un fallo del dominio con el código HTTP que debe
// recibir el consumidor. Message es público; Cause solo va al log.
type SolicitudError struct {
	StatusCode int
	Message    string
	Cause      error
}

func (e *SolicitudError) Error() string { return e.Message }

func (e *SolicitudError) Unwrap() error { return e.Cause }

func errorSolicitud(status int, mensaje string, causa error) *SolicitudError {
	return &SolicitudError{StatusCode: status, Message: mensaje, Cause: causa}
}

// SolicitudResultado contiene la respuesta del MID y, cuando aplica, los
// avisos de una operación parcial.
type SolicitudResultado struct {
	Data    models.SolicitudData
	Avisos  []utils.Aviso
	Parcial bool
}

// referencia es la forma mínima de una llave foránea del CRUD.
type referencia struct {
	Id int `json:"Id"`
}

// histSolicitud es la versión de la solicitud tal como la devuelve el CRUD.
type histSolicitud struct {
	Id                       int         `json:"Id"`
	MstSolicitudCotizacionId *referencia `json:"MstSolicitudCotizacionId"`
	NumeroSolicitud          *string     `json:"NumeroSolicitud"`
	Vigencia                 *int16      `json:"Vigencia"`
	Consecutivo              *int        `json:"Consecutivo"`
	FechaProcesamiento       *string     `json:"FechaProcesamiento"`
	EstadoId                 int         `json:"EstadoId"`
	UnidadEjecutoraId        *int        `json:"UnidadEjecutoraId"`
	TipoBienServicioId       *int        `json:"TipoBienServicioId"`
	Titulo                   *string     `json:"Titulo"`
	FechaApertura            *string     `json:"FechaApertura"`
	FechaCierre              *string     `json:"FechaCierre"`
	Objetivo                 *string     `json:"Objetivo"`
	Requisitos               *string     `json:"Requisitos"`
	Observaciones            *string     `json:"Observaciones"`
	OrdenadorGastoId         *int        `json:"OrdenadorGastoId"`
	DependenciaSolicitanteId *int        `json:"DependenciaSolicitanteId"`
	JustificacionSeleccion   *string     `json:"JustificacionSeleccion"`
	MedioPagoId              *int        `json:"MedioPagoId"`
	PlanAccion               *string     `json:"PlanAccion"`
	ResponsableTerceroId     *int        `json:"ResponsableTerceroId"`
	MetodoSeleccionId        *int        `json:"MetodoSeleccionId"`
	NumeroNecesidad          *float64    `json:"NumeroNecesidad"`
	DependenciaDestinoId     *int        `json:"DependenciaDestinoId"`
	TipoContratoId           *int        `json:"TipoContratoId"`
	CriterioSeleccion        *string     `json:"CriterioSeleccion"`
	PlazoEjecucion           *string     `json:"PlazoEjecucion"`
	RegistroActual           bool        `json:"RegistroActual"`
	AnteriorId               *referencia `json:"AnteriorId"`
	Activo                   bool        `json:"Activo"`
	FechaCreacion            *string     `json:"FechaCreacion"`
	UsuarioCreacionId        *int        `json:"UsuarioCreacionId"`
	FechaModificacion        *string     `json:"FechaModificacion"`
	UsuarioModificacionId    *int        `json:"UsuarioModificacionId"`
}

// Crear registra la solicitud base del paso 1 en estado Borrador. Secuencia:
// maestro, versión vigente e historial de estado inicial.
func (s *SolicitudService) Crear(ctx context.Context, entrada models.SolicitudCreacion) (SolicitudResultado, error) {
	if err := validarCreacion(entrada); err != nil {
		return SolicitudResultado{}, err
	}
	if err := validarFechas(entrada.FechaApertura, entrada.FechaCierre); err != nil {
		return SolicitudResultado{}, err
	}
	numero, err := normalizarNumeroNecesidad(entrada.NumeroNecesidad)
	if err != nil {
		return SolicitudResultado{}, err
	}
	estadoID, estadoCodigo, err := s.resolverBorrador(ctx)
	if err != nil {
		return SolicitudResultado{}, err
	}

	usuarioID := *entrada.UsuarioCreacionId
	responsable := usuarioID
	if entrada.ResponsableTerceroId != nil {
		responsable = *entrada.ResponsableTerceroId
	}

	maestroID, err := crearMaestro(ctx, usuarioID)
	if err != nil {
		return SolicitudResultado{}, err
	}

	payload := construirPayloadVersion(maestroID, entrada, numero, estadoID, usuarioID, responsable)
	histID, histMap, err := crearVersion(ctx, payload)
	if err != nil {
		// Si la versión no se creó, se intenta revertir el maestro para no
		// dejar un padre huérfano. Si la compensación también falla, se
		// devuelve una operación parcial con el Id materializado.
		if compensarMaestro(ctx, maestroID) == nil {
			return SolicitudResultado{}, errorSolicitud(http.StatusBadGateway, msgCrearSolicitud, err)
		}
		return SolicitudResultado{
			Data: models.SolicitudData{
				SolicitudId: maestroID,
				EstadoId:    estadoID,
				Estado:      estadoCodigo,
			},
			Avisos: []utils.Aviso{{
				Path:    endpointHistSolicitud,
				Service: "cotizaciones",
				Message: msgVersionNoCreada,
				Kind:    "partial_creation",
			}},
			Parcial: true,
		}, nil
	}
	histMap = normalizarSolicitudMap(histMap, maestroID)

	if err := crearEstadoHist(ctx, histID, estadoID, responsable, usuarioID); err != nil {
		return SolicitudResultado{
			Data: models.SolicitudData{
				Id:          histID,
				SolicitudId: maestroID,
				VersionId:   &histID,
				EstadoId:    estadoID,
				Estado:      estadoCodigo,
				Solicitud:   histMap,
			},
			Avisos: []utils.Aviso{{
				Path:    endpointEstadoHistorial,
				Service: "cotizaciones",
				Message: msgEstadoNoCreado,
				Kind:    "partial_creation",
			}},
			Parcial: true,
		}, nil
	}

	return SolicitudResultado{
		Data: models.SolicitudData{
			Id:          histID,
			SolicitudId: maestroID,
			VersionId:   &histID,
			EstadoId:    estadoID,
			Estado:      estadoCodigo,
			Solicitud:   histMap,
		},
	}, nil
}

// Actualizar aplica un cuerpo parcial sobre una versión en Borrador o sobre una
// versión activa no vigente en Modificando. El {id} de la ruta es
// hist_mst_solicitud_cotizacion.id. El cuerpo se mezcla: los campos omitidos
// conservan su valor y los enviados como null se limpian. EstadoId y
// RegistroActual conservan los valores almacenados.
//
// Antes de escribir, compara FechaModificacion con una lectura hecha justo antes
// del PUT. Si cambió, repite la lectura y la mezcla una vez; si vuelve a cambiar,
// responde 409 sin escribir.
func (s *SolicitudService) Actualizar(ctx context.Context, id int, cuerpo []byte) (SolicitudResultado, error) {
	if id <= 0 {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest, msgIDInvalido, nil)
	}

	var entrada models.SolicitudActualizacion
	dec := json.NewDecoder(bytes.NewReader(cuerpo))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entrada); err != nil {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest,
			"La petición no es un JSON válido o contiene campos no permitidos", err)
	}
	if err := asegurarFinJSON(dec); err != nil {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest,
			"La petición debe contener un único objeto JSON", err)
	}
	if entrada.UsuarioModificacionId == nil || *entrada.UsuarioModificacionId <= 0 {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest, msgUsuarioModificacion, nil)
	}

	for intento := 1; intento <= intentosEscrituraVersion; intento++ {
		resultado, repetir, err := s.intentarActualizacion(ctx, id, cuerpo, entrada)
		if err != nil {
			return SolicitudResultado{}, err
		}
		if !repetir {
			return resultado, nil
		}
	}
	return SolicitudResultado{}, errorSolicitud(http.StatusConflict, msgVersionConflicto, nil)
}

// intentarActualizacion hace un intento de Actualizar. Devuelve repetir=true, sin
// escribir, si FechaModificacion cambió entre la lectura de la versión y la lectura
// previa al PUT; el llamador repite el intento.
func (s *SolicitudService) intentarActualizacion(
	ctx context.Context,
	id int,
	cuerpo []byte,
	entrada models.SolicitudActualizacion,
) (SolicitudResultado, bool, error) {
	hist, actualRaw, mstID, err := s.cargarVersionPorID(ctx, id)
	if err != nil {
		return SolicitudResultado{}, false, err
	}
	estadoID, estadoCodigo, err := s.resolverBorrador(ctx)
	if err != nil {
		return SolicitudResultado{}, false, err
	}
	if hist.EstadoId != estadoID {
		estadoModificandoID, estadoModificandoCodigo, err := s.resolverEstadoSolicitud(ctx, codigoEstadoModificando)
		if err != nil {
			return SolicitudResultado{}, false, err
		}
		if hist.EstadoId != estadoModificandoID {
			return SolicitudResultado{}, false, errorSolicitud(http.StatusConflict, msgSolicitudNoBorrador, nil)
		}
		if hist.RegistroActual {
			return SolicitudResultado{}, false, errorSolicitud(http.StatusConflict, msgModificacionVigenteNoEditable, nil)
		}
		estadoID = estadoModificandoID
		estadoCodigo = estadoModificandoCodigo
	}

	var campos map[string]json.RawMessage
	if err := json.Unmarshal(cuerpo, &campos); err != nil {
		return SolicitudResultado{}, false, errorSolicitud(http.StatusBadRequest,
			"La petición no es un JSON válido o contiene campos no permitidos", err)
	}
	for clave, valor := range campos {
		actualRaw[clave] = valor
	}
	// Campos de solo lectura: se fuerzan desde la ruta o desde el registro.
	// RegistroActual no se fuerza: conserva el valor almacenado.
	actualRaw["Id"] = rawInt(hist.Id)
	actualRaw["MstSolicitudCotizacionId"] = rawObjectId(mstID)
	actualRaw["EstadoId"] = rawInt(estadoID)
	actualRaw["Activo"] = json.RawMessage("true")
	if hist.UsuarioCreacionId != nil {
		actualRaw["UsuarioCreacionId"] = rawInt(*hist.UsuarioCreacionId)
	}
	if hist.FechaCreacion != nil {
		actualRaw["FechaCreacion"] = rawString(*hist.FechaCreacion)
	}
	actualRaw["UsuarioModificacionId"] = rawInt(*entrada.UsuarioModificacionId)

	if _, presente := campos["NumeroNecesidad"]; presente {
		numero, err := normalizarNumeroNecesidad(entrada.NumeroNecesidad)
		if err != nil {
			return SolicitudResultado{}, false, err
		}
		if numero == nil {
			return SolicitudResultado{}, false, errorSolicitud(http.StatusBadRequest,
				msgNumeroNecesidadObligatorio, nil)
		}
		actualRaw["NumeroNecesidad"] = json.RawMessage(strconv.FormatFloat(*numero, 'f', -1, 64))
	}

	fusionadoBytes, err := json.Marshal(actualRaw)
	if err != nil {
		return SolicitudResultado{}, false, errorSolicitud(http.StatusBadRequest,
			"La petición no es un JSON válido o contiene campos no permitidos", err)
	}
	var fusionado histSolicitud
	if err := json.Unmarshal(fusionadoBytes, &fusionado); err != nil {
		return SolicitudResultado{}, false, errorSolicitud(http.StatusBadRequest,
			"La petición no es un JSON válido o contiene campos no permitidos", err)
	}
	if err := validarActualizacion(entrada, campos, fusionado); err != nil {
		return SolicitudResultado{}, false, err
	}

	releido, _, err := leerVersionRaw(ctx, id)
	if err != nil {
		return SolicitudResultado{}, false, err
	}
	if fechaModificacion(actualRaw) != fechaModificacion(releido) {
		return SolicitudResultado{}, true, nil
	}

	var respuesta respuestaConData
	ok, status, err := PutCotizaciones(ctx, endpointHistorial(hist.Id), actualRaw, &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return SolicitudResultado{}, false, errorSolicitud(http.StatusNotFound, msgVersionNoExiste, err)
		}
		return SolicitudResultado{}, false, errorSolicitud(http.StatusBadGateway, msgActualizarSolicitud, err)
	}
	histMap, err := mapaDesdeRaw(respuesta.Data)
	if err != nil {
		return SolicitudResultado{}, false, errorSolicitud(http.StatusBadGateway, msgActualizarSolicitud, err)
	}
	histMap = normalizarSolicitudMap(histMap, mstID)

	return SolicitudResultado{
		Data: models.SolicitudData{
			Id:          hist.Id,
			SolicitudId: mstID,
			VersionId:   &hist.Id,
			EstadoId:    estadoID,
			Estado:      estadoCodigo,
			Solicitud:   histMap,
		},
	}, false, nil
}

// Cancelar cambia a Cancelada una versión en estado Borrador. Valida que el
// usuario sea el creador o el ordenador del gasto y registra la justificación
// en el historial de estados. El {id} de la ruta es la versión.
func (s *SolicitudService) Cancelar(
	ctx context.Context,
	id int,
	cuerpo []byte,
) (SolicitudResultado, error) {
	if id <= 0 {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest, msgIDInvalido, nil)
	}

	var entrada models.SolicitudCancelacion
	dec := json.NewDecoder(bytes.NewReader(cuerpo))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entrada); err != nil {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest,
			"La petición no es un JSON válido o contiene campos no permitidos", err)
	}
	if err := asegurarFinJSON(dec); err != nil {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest,
			"La petición debe contener un único objeto JSON", err)
	}
	if entrada.UsuarioModificacionId == nil || *entrada.UsuarioModificacionId <= 0 {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest, msgUsuarioModificacion, nil)
	}
	justificacion := ""
	if entrada.Justificacion != nil {
		justificacion = strings.TrimSpace(*entrada.Justificacion)
	}
	if justificacion == "" {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest, msgJustificacionCancelacion, nil)
	}
	usuarioID := *entrada.UsuarioModificacionId

	hist, actualRaw, mstID, err := s.cargarVersionPorID(ctx, id)
	if err != nil {
		return SolicitudResultado{}, err
	}
	estadoBorradorID, _, err := s.resolverBorrador(ctx)
	if err != nil {
		return SolicitudResultado{}, err
	}
	if hist.EstadoId != estadoBorradorID {
		return SolicitudResultado{}, errorSolicitud(http.StatusConflict, msgSolicitudNoBorrador, nil)
	}
	esCreador := hist.UsuarioCreacionId != nil && *hist.UsuarioCreacionId == usuarioID
	esOrdenador := hist.OrdenadorGastoId != nil && *hist.OrdenadorGastoId == usuarioID
	if !esCreador && !esOrdenador {
		return SolicitudResultado{}, errorSolicitud(http.StatusForbidden, msgSinPermisoCancelar, nil)
	}

	estadoCanceladaID, estadoCanceladaCodigo, err := s.resolverCancelada(ctx)
	if err != nil {
		return SolicitudResultado{}, err
	}

	actualRaw["Id"] = rawInt(hist.Id)
	actualRaw["MstSolicitudCotizacionId"] = rawObjectId(mstID)
	actualRaw["EstadoId"] = rawInt(estadoCanceladaID)
	actualRaw["Activo"] = json.RawMessage("true")
	if hist.UsuarioCreacionId != nil {
		actualRaw["UsuarioCreacionId"] = rawInt(*hist.UsuarioCreacionId)
	}
	if hist.FechaCreacion != nil {
		actualRaw["FechaCreacion"] = rawString(*hist.FechaCreacion)
	}
	actualRaw["UsuarioModificacionId"] = rawInt(usuarioID)

	var respuesta respuestaConData
	ok, status, err := PutCotizaciones(ctx, endpointHistorial(hist.Id), actualRaw, &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return SolicitudResultado{}, errorSolicitud(http.StatusNotFound, msgVersionNoExiste, err)
		}
		return SolicitudResultado{}, errorSolicitud(http.StatusBadGateway, msgCancelarSolicitud, err)
	}
	histMap, err := mapaDesdeRaw(respuesta.Data)
	if err != nil {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadGateway, msgCancelarSolicitud, err)
	}
	histMap = normalizarSolicitudMap(histMap, mstID)

	data := models.SolicitudData{
		Id:          hist.Id,
		SolicitudId: mstID,
		VersionId:   &hist.Id,
		EstadoId:    estadoCanceladaID,
		Estado:      estadoCanceladaCodigo,
		Solicitud:   histMap,
	}

	if err := crearEstadoHistConJustificacion(ctx, hist.Id, estadoCanceladaID, usuarioID, usuarioID, justificacion); err != nil {
		return SolicitudResultado{
			Data: data,
			Avisos: []utils.Aviso{{
				Path:    endpointEstadoHistorial,
				Service: "cotizaciones",
				Message: msgEstadoNoCreado,
				Kind:    "partial_cancel",
			}},
			Parcial: true,
		}, nil
	}
	return SolicitudResultado{Data: data}, nil
}

// Obtener devuelve una versión de la solicitud. El {id} de la ruta es
// hist_mst_solicitud_cotizacion.id. Incluye MaxDetSolicitudCotizacionId, el mayor
// DetSolicitudCotizacionId de los ítems de la solicitud raíz, o 0 si no tiene
// ítems. También ensambla en Data.Detalle la información de todos los pasos a
// partir de las relaciones persistidas. Si terceroID llega, verifica que el
// tercero sea el creador o el ordenador del gasto de la versión.
func (s *SolicitudService) Obtener(ctx context.Context, id int, terceroID *int) (SolicitudResultado, error) {
	if id <= 0 {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest, msgIDInvalido, nil)
	}
	hist, actualRaw, mstID, err := s.cargarVersionPorID(ctx, id)
	if err != nil {
		return SolicitudResultado{}, err
	}
	detalle, err := s.construirDetalle(ctx, hist, mstID, terceroID)
	if err != nil {
		return SolicitudResultado{}, err
	}
	maximo, err := maximoDetSolicitudCotizacionId(ctx, mstID)
	if err != nil {
		return SolicitudResultado{}, err
	}
	histMap, err := mapaDesdeRawMapa(actualRaw)
	if err != nil {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	histMap = normalizarSolicitudMap(histMap, mstID)
	return SolicitudResultado{
		Data: models.SolicitudData{
			Id:                          hist.Id,
			SolicitudId:                 mstID,
			VersionId:                   &hist.Id,
			EstadoId:                    hist.EstadoId,
			Estado:                      detalle.Estado,
			Solicitud:                   histMap,
			MaxDetSolicitudCotizacionId: &maximo,
			Detalle:                     detalle,
		},
	}, nil
}

// ObtenerPorNumero resuelve el Id raíz de una solicitud a partir de su
// NumeroSolicitud, consultando únicamente la versión vigente y activa.
func (s *SolicitudService) ObtenerPorNumero(ctx context.Context, numero string) (int, error) {
	numero = strings.TrimSpace(numero)
	if numero == "" {
		return 0, errorSolicitud(http.StatusBadRequest,
			"El número de solicitud es obligatorio", nil)
	}

	filtros := url.Values{
		"query": {fmt.Sprintf("NumeroSolicitud:%s,RegistroActual:true,Activo:true", numero)},
		"limit": {"2"},
	}

	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointHistSolicitud, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return 0, errorSolicitud(http.StatusNotFound,
				"No se encontró una solicitud vigente con ese número", err)
		}
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}

	lista, err := decodeAPIListWithTotal[histSolicitud](raw)
	if err != nil {
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}

	if lista.Total == 0 || len(lista.Data) == 0 {
		return 0, errorSolicitud(http.StatusNotFound,
			"No se encontró una solicitud vigente con ese número", nil)
	}

	if lista.Total > 1 || len(lista.Data) > 1 {
		return 0, errorSolicitud(http.StatusConflict,
			"Se encontraron varios registros vigentes para el número de solicitud", nil)
	}

	hist := lista.Data[0]
	if hist.NumeroSolicitud == nil || strings.TrimSpace(*hist.NumeroSolicitud) != numero ||
		!hist.RegistroActual || !hist.Activo {
		return 0, errorSolicitud(http.StatusNotFound,
			"No se encontró una solicitud vigente con ese número", nil)
	}

	if hist.MstSolicitudCotizacionId == nil || hist.MstSolicitudCotizacionId.Id <= 0 {
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
			fmt.Errorf("la versión vigente no contiene un Id raíz válido"))
	}

	maestroID := hist.MstSolicitudCotizacionId.Id
	if err := verificarMaestroActivo(ctx, maestroID); err != nil {
		return 0, err
	}

	return maestroID, nil
}

// resolverBorrador obtiene de Parámetros el Id del estado Borrador.
func (s *SolicitudService) resolverBorrador(ctx context.Context) (int, string, error) {
	return s.resolverEstadoSolicitud(ctx, s.config.CodigoEstadoBorrador)
}

// resolverCancelada obtiene de Parámetros el Id del estado Cancelada.
func (s *SolicitudService) resolverCancelada(ctx context.Context) (int, string, error) {
	return s.resolverEstadoSolicitud(ctx, s.config.CodigoEstadoCancelada)
}

// resolverEstadoSolicitud resuelve un estado de EST_SOL_COT por su código.
func (s *SolicitudService) resolverEstadoSolicitud(
	ctx context.Context,
	codigo string,
) (int, string, error) {
	if s.parametros == nil || strings.TrimSpace(s.config.TipoParametroEstadoSolicitud) == "" ||
		strings.TrimSpace(codigo) == "" {
		return 0, "", errorSolicitud(http.StatusInternalServerError, msgServicioNoConfigurado,
			fmt.Errorf("estado de solicitud no configurado"))
	}
	id, err := s.parametros.ResolverPorCodigo(ctx,
		s.config.TipoParametroEstadoSolicitud, codigo)
	if err == nil {
		return id, codigo, nil
	}
	if errors.Is(err, errParametroNoEncontrado) {
		return 0, "", errorSolicitud(http.StatusInternalServerError, msgServicioNoConfigurado, err)
	}
	var consulta *errorConsultaParametro
	if errors.As(err, &consulta) {
		switch consulta.status {
		case http.StatusUnauthorized:
			return 0, "", errorSolicitud(http.StatusUnauthorized, msgAutenticacionRequerida, err)
		case http.StatusForbidden:
			return 0, "", errorSolicitud(http.StatusForbidden, msgSinPermisoParametros, err)
		}
		return 0, "", errorSolicitud(http.StatusBadGateway, msgConsultarEstado, err)
	}
	return 0, "", errorSolicitud(http.StatusInternalServerError, msgServicioNoConfigurado, err)
}

// cargarVersionPorID recupera una versión por su Id y valida que esté activa y
// que su solicitud raíz también lo esté. No exige que sea la vigente. Devuelve
// también el Id de la raíz.
func (s *SolicitudService) cargarVersionPorID(
	ctx context.Context,
	versionID int,
) (histSolicitud, map[string]json.RawMessage, int, error) {
	filtros := url.Values{
		"query":  {fmt.Sprintf("Id:%d", versionID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"2"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointHistSolicitud, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return histSolicitud{}, nil, 0,
				errorSolicitud(http.StatusNotFound, msgVersionNoExiste, err)
		}
		return histSolicitud{}, nil, 0,
			errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	lista, err := decodeAPIListWithTotal[json.RawMessage](raw)
	if err != nil {
		return histSolicitud{}, nil, 0,
			errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if lista.Total == 0 || len(lista.Data) == 0 {
		return histSolicitud{}, nil, 0,
			errorSolicitud(http.StatusNotFound, msgVersionNoExiste, nil)
	}
	if lista.Total > 1 || len(lista.Data) > 1 {
		return histSolicitud{}, nil, 0,
			errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
				fmt.Errorf("el CRUD devolvió %d versiones para el Id %d", lista.Total, versionID))
	}
	var hist histSolicitud
	if err := json.Unmarshal(lista.Data[0], &hist); err != nil {
		return histSolicitud{}, nil, 0,
			errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if hist.Id != versionID {
		return histSolicitud{}, nil, 0,
			errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
				fmt.Errorf("el CRUD devolvió la versión %d al pedir la %d", hist.Id, versionID))
	}
	if !hist.Activo {
		return histSolicitud{}, nil, 0,
			errorSolicitud(http.StatusNotFound, msgVersionNoExiste, nil)
	}
	if hist.MstSolicitudCotizacionId == nil || hist.MstSolicitudCotizacionId.Id <= 0 {
		return histSolicitud{}, nil, 0,
			errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
				fmt.Errorf("la versión %d no tiene MstSolicitudCotizacionId", versionID))
	}
	mstID := hist.MstSolicitudCotizacionId.Id
	if err := verificarMaestroActivo(ctx, mstID); err != nil {
		return histSolicitud{}, nil, 0, err
	}
	var campos map[string]json.RawMessage
	if err := json.Unmarshal(lista.Data[0], &campos); err != nil {
		return histSolicitud{}, nil, 0,
			errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	return hist, campos, mstID, nil
}

// respuestaConData decodifica el bloque Data de una respuesta del CRUD.
type respuestaConData struct {
	Data json.RawMessage `json:"Data"`
}

// crearMaestro crea el registro padre y devuelve su Id.
func crearMaestro(ctx context.Context, usuarioID int) (int, error) {
	payload := map[string]any{"UsuarioCreacionId": usuarioID}
	var respuesta respuestaConData
	ok, _, err := PostCotizaciones(ctx, endpointMstSolicitud, payload, &respuesta)
	if !ok {
		return 0, errorSolicitud(http.StatusBadGateway, msgCrearSolicitud, err)
	}
	id, err := extraerId(respuesta.Data)
	if err != nil || id <= 0 {
		return 0, errorSolicitud(http.StatusBadGateway, msgCrearSolicitud,
			fmt.Errorf("el CRUD respondió sin el Id del maestro: %w", err))
	}
	return id, nil
}

// crearVersion crea la versión vigente y devuelve su Id y el registro devuelto.
func crearVersion(ctx context.Context, payload map[string]any) (int, map[string]any, error) {
	var respuesta respuestaConData
	ok, _, err := PostCotizaciones(ctx, endpointHistSolicitud, payload, &respuesta)
	if !ok {
		return 0, nil, errorSolicitud(http.StatusBadGateway, msgCrearSolicitud, err)
	}
	id, err := extraerId(respuesta.Data)
	if err != nil || id <= 0 {
		return 0, nil, errorSolicitud(http.StatusBadGateway, msgCrearSolicitud,
			fmt.Errorf("el CRUD respondió sin el Id de la versión: %w", err))
	}
	histMap, err := mapaDesdeRaw(respuesta.Data)
	if err != nil {
		return 0, nil, errorSolicitud(http.StatusBadGateway, msgCrearSolicitud, err)
	}
	if _, existe := histMap["Id"]; !existe {
		histMap["Id"] = id
	}
	return id, histMap, nil
}

// crearEstadoHist registra el estado inicial de la versión.
func crearEstadoHist(ctx context.Context, histID, estadoID, responsable, usuarioID int) error {
	return crearEstadoHistConJustificacion(ctx, histID, estadoID, responsable, usuarioID,
		"Registro inicial de la solicitud en estado Borrador")
}

// crearEstadoHistConJustificacion registra un evento de estado de la versión.
func crearEstadoHistConJustificacion(
	ctx context.Context,
	histID, estadoID, responsable, usuarioID int,
	justificacion string,
) error {
	payload := map[string]any{
		"HistMstSolicitudCotizacionId": map[string]any{"Id": histID},
		"EstadoHistId":                 estadoID,
		"ResponsableTerceroId":         responsable,
		"Justificacion":                justificacion,
		"UsuarioCreacionId":            usuarioID,
	}
	var respuesta respuestaConData
	ok, _, err := PostCotizaciones(ctx, endpointEstadoHistorial, payload, &respuesta)
	if !ok {
		return errorSolicitud(http.StatusBadGateway, msgCrearSolicitud, err)
	}
	return nil
}

// compensarMaestro hace la eliminación lógica del maestro huérfano.
func compensarMaestro(ctx context.Context, maestroID int) error {
	var respuesta respuestaConData
	ok, _, err := DeleteCotizaciones(ctx, endpointMaestro(maestroID), &respuesta)
	if !ok {
		return err
	}
	return nil
}

// verificarMaestroActivo comprueba que la solicitud exista y esté activa.
func verificarMaestroActivo(ctx context.Context, solicitudID int) error {
	var respuesta struct {
		Data *struct {
			Id     int  `json:"Id"`
			Activo bool `json:"Activo"`
		} `json:"Data"`
	}
	ok, status, err := GetOneCotizaciones(ctx, endpointMaestro(solicitudID), &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return errorSolicitud(http.StatusNotFound, msgSolicitudNoExiste, err)
		}
		return errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if respuesta.Data == nil || respuesta.Data.Id != solicitudID || !respuesta.Data.Activo {
		return errorSolicitud(http.StatusNotFound, msgSolicitudNoExiste, nil)
	}
	return nil
}

// construirPayloadVersion arma el cuerpo del POST de la versión vigente.
func construirPayloadVersion(
	maestroID int,
	entrada models.SolicitudCreacion,
	numero *float64,
	estadoID, usuarioID, responsable int,
) map[string]any {
	payload := map[string]any{
		"MstSolicitudCotizacionId": map[string]any{"Id": maestroID},
		"EstadoId":                 estadoID,
		"RegistroActual":           true,
		"UsuarioCreacionId":        usuarioID,
		"ResponsableTerceroId":     responsable,
	}
	if entrada.Vigencia != nil {
		payload["Vigencia"] = *entrada.Vigencia
	}
	if entrada.UnidadEjecutoraId != nil {
		payload["UnidadEjecutoraId"] = *entrada.UnidadEjecutoraId
	}
	if numero != nil {
		payload["NumeroNecesidad"] = *numero
	}
	agregarTexto(payload, "Titulo", entrada.Titulo)
	agregarTexto(payload, "FechaApertura", entrada.FechaApertura)
	agregarTexto(payload, "FechaCierre", entrada.FechaCierre)
	agregarTexto(payload, "Objetivo", entrada.Objetivo)
	agregarTexto(payload, "Requisitos", entrada.Requisitos)
	agregarTexto(payload, "Observaciones", entrada.Observaciones)
	agregarTexto(payload, "JustificacionSeleccion", entrada.JustificacionSeleccion)
	agregarTexto(payload, "PlanAccion", entrada.PlanAccion)
	agregarTexto(payload, "CriterioSeleccion", entrada.CriterioSeleccion)
	agregarTexto(payload, "PlazoEjecucion", entrada.PlazoEjecucion)
	agregarEntero(payload, "OrdenadorGastoId", entrada.OrdenadorGastoId)
	agregarEntero(payload, "DependenciaSolicitanteId", entrada.DependenciaSolicitanteId)
	agregarEntero(payload, "DependenciaDestinoId", entrada.DependenciaDestinoId)
	agregarEntero(payload, "MedioPagoId", entrada.MedioPagoId)
	agregarEntero(payload, "MetodoSeleccionId", entrada.MetodoSeleccionId)
	agregarEntero(payload, "TipoContratoId", entrada.TipoContratoId)
	return payload
}

func agregarTexto(payload map[string]any, clave string, valor *string) {
	if valor != nil {
		payload[clave] = *valor
	}
}

func agregarEntero(payload map[string]any, clave string, valor *int) {
	if valor != nil {
		payload[clave] = *valor
	}
}

// validarCreacion aplica las reglas del paso 1.
func validarCreacion(entrada models.SolicitudCreacion) error {
	if entrada.UsuarioCreacionId == nil || *entrada.UsuarioCreacionId <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgUsuarioCreacion, nil)
	}
	if entrada.ResponsableTerceroId != nil && *entrada.ResponsableTerceroId <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgResponsableInvalido, nil)
	}
	if entrada.Vigencia == nil || *entrada.Vigencia <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgVigenciaInvalida, nil)
	}
	if entrada.UnidadEjecutoraId == nil || *entrada.UnidadEjecutoraId <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgUnidadInvalida, nil)
	}
	if entrada.Titulo == nil || strings.TrimSpace(*entrada.Titulo) == "" {
		return errorSolicitud(http.StatusBadRequest, msgTituloObligatorio, nil)
	}
	if entrada.NumeroNecesidad == nil || strings.TrimSpace(*entrada.NumeroNecesidad) == "" {
		return errorSolicitud(http.StatusBadRequest, msgNumeroNecesidadObligatorio, nil)
	}
	return validarCamposOpcionales(entrada)
}

// validarCamposOpcionales valida los enteros y textos opcionales del contrato.
func validarCamposOpcionales(entrada models.SolicitudCreacion) error {
	enteros := map[string]*int{
		"OrdenadorGastoId":         entrada.OrdenadorGastoId,
		"DependenciaSolicitanteId": entrada.DependenciaSolicitanteId,
		"DependenciaDestinoId":     entrada.DependenciaDestinoId,
		"MedioPagoId":              entrada.MedioPagoId,
		"MetodoSeleccionId":        entrada.MetodoSeleccionId,
		"TipoContratoId":           entrada.TipoContratoId,
	}
	for nombre, valor := range enteros {
		if valor != nil && *valor <= 0 {
			return errorSolicitud(http.StatusBadRequest, nombre+" debe ser un entero positivo", nil)
		}
	}
	return nil
}

// validarActualizacion valida los campos enviados en un PUT parcial. El paso 1
// se puede corregir sobre la misma versión y el paso 2 se puede guardar campo a
// campo mientras se diligencia el borrador: no se exige el paso completo. Las
// reglas de formato y la relación apertura/cierre se aplican sobre la versión
// fusionada cuando ambos valores están presentes.
func validarActualizacion(
	entrada models.SolicitudActualizacion,
	campos map[string]json.RawMessage,
	hist histSolicitud,
) error {
	if _, presente := campos["Vigencia"]; presente {
		if entrada.Vigencia == nil || *entrada.Vigencia <= 0 {
			return errorSolicitud(http.StatusBadRequest, msgVigenciaInvalida, nil)
		}
	}
	if _, presente := campos["UnidadEjecutoraId"]; presente {
		if entrada.UnidadEjecutoraId == nil || *entrada.UnidadEjecutoraId <= 0 {
			return errorSolicitud(http.StatusBadRequest, msgUnidadInvalida, nil)
		}
	}
	if _, presente := campos["Titulo"]; presente {
		if entrada.Titulo == nil || strings.TrimSpace(*entrada.Titulo) == "" {
			return errorSolicitud(http.StatusBadRequest, msgTituloObligatorio, nil)
		}
	}
	if err := validarFechas(hist.FechaApertura, hist.FechaCierre); err != nil {
		return err
	}
	if err := validarIDsOpcionales(hist); err != nil {
		return err
	}
	return nil
}

// validarIDsOpcionales valida los IDs de pasos posteriores cuando llegan.
func validarIDsOpcionales(hist histSolicitud) error {
	campos := []struct {
		nombre string
		valor  *int
	}{
		{"ResponsableTerceroId", hist.ResponsableTerceroId},
		{"MedioPagoId", hist.MedioPagoId},
		{"MetodoSeleccionId", hist.MetodoSeleccionId},
		{"TipoContratoId", hist.TipoContratoId},
		{"OrdenadorGastoId", hist.OrdenadorGastoId},
		{"DependenciaSolicitanteId", hist.DependenciaSolicitanteId},
		{"DependenciaDestinoId", hist.DependenciaDestinoId},
	}
	for _, campo := range campos {
		if campo.valor != nil && *campo.valor <= 0 {
			return errorSolicitud(http.StatusBadRequest,
				campo.nombre+" debe ser un entero positivo", nil)
		}
	}
	return nil
}

// validarPaso2 exige los datos mínimos del paso 2 en la versión fusionada.
// Se conserva como apoyo para consumidores que necesiten validar el paso
// completo, pero el PUT parcial no la aplica.
func validarPaso2(hist histSolicitud) error {
	if hist.DependenciaSolicitanteId == nil || *hist.DependenciaSolicitanteId <= 0 ||
		hist.DependenciaDestinoId == nil || *hist.DependenciaDestinoId <= 0 ||
		hist.FechaApertura == nil || strings.TrimSpace(*hist.FechaApertura) == "" ||
		hist.FechaCierre == nil || strings.TrimSpace(*hist.FechaCierre) == "" ||
		hist.CriterioSeleccion == nil || strings.TrimSpace(*hist.CriterioSeleccion) == "" {
		return errorSolicitud(http.StatusBadRequest, msgPaso2Incompleto, nil)
	}
	if hist.OrdenadorGastoId == nil || *hist.OrdenadorGastoId <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgOrdenadorObligatorio, nil)
	}
	if hist.Vigencia != nil && *hist.Vigencia <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgVigenciaInvalida, nil)
	}
	if hist.UnidadEjecutoraId != nil && *hist.UnidadEjecutoraId <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgUnidadInvalida, nil)
	}
	if hist.Titulo != nil && strings.TrimSpace(*hist.Titulo) == "" {
		return errorSolicitud(http.StatusBadRequest, msgTituloObligatorio, nil)
	}
	return nil
}

// normalizarNumeroNecesidad acepta "412" o "NEC-2026-00412". Un puntero a
// cadena vacía se interpreta como limpieza (nil).
func normalizarNumeroNecesidad(valor *string) (*float64, error) {
	if valor == nil {
		return nil, nil
	}
	texto := strings.TrimSpace(*valor)
	if texto == "" {
		return nil, nil
	}
	if coincidencia := patronNumeroNecesidad.FindStringSubmatch(strings.ToUpper(texto)); coincidencia != nil {
		texto = coincidencia[1]
	}
	numero, err := strconv.ParseInt(texto, 10, 64)
	if err != nil || numero < 0 {
		return nil, errorSolicitud(http.StatusBadRequest, msgNumeroNecesidad, err)
	}
	flotante := float64(numero)
	return &flotante, nil
}

// validarFechas valida el formato y el orden de las fechas.
func validarFechas(apertura, cierre *string) error {
	aperturaTexto, err := normalizarFecha(apertura)
	if err != nil {
		return err
	}
	cierreTexto, err := normalizarFecha(cierre)
	if err != nil {
		return err
	}
	if aperturaTexto != "" && cierreTexto != "" {
		fechaApertura, _ := time.Parse("2006-01-02", aperturaTexto)
		fechaCierre, _ := time.Parse("2006-01-02", cierreTexto)
		if !fechaCierre.After(fechaApertura) {
			return errorSolicitud(http.StatusBadRequest, msgCierreMenor, nil)
		}
	}
	return nil
}

func normalizarFecha(valor *string) (string, error) {
	if valor == nil {
		return "", nil
	}
	texto := strings.TrimSpace(*valor)
	if texto == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", texto); err != nil {
		return "", errorSolicitud(http.StatusBadRequest, msgFechaInvalida, err)
	}
	return texto, nil
}

// asegurarFinJSON comprueba que no haya un segundo objeto JSON.
func asegurarFinJSON(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	return errors.New("contenido adicional")
}

// extraerId obtiene el Id de un bloque Data.
func extraerId(data json.RawMessage) (int, error) {
	if len(data) == 0 {
		return 0, errors.New("respuesta sin Data")
	}
	var directo struct {
		Id int `json:"Id"`
	}
	if err := json.Unmarshal(data, &directo); err == nil && directo.Id > 0 {
		return directo.Id, nil
	}
	var mapa map[string]any
	if err := json.Unmarshal(data, &mapa); err != nil {
		return 0, err
	}
	if valor, existe := mapa["Id"]; existe {
		return numeroEntero(valor)
	}
	return 0, errors.New("respuesta sin Id")
}

func numeroEntero(valor any) (int, error) {
	switch v := valor.(type) {
	case float64:
		return int(v), nil
	case int:
		return v, nil
	case json.Number:
		n, err := v.Int64()
		return int(n), err
	default:
		return 0, fmt.Errorf("Id con tipo inesperado %T", valor)
	}
}

func mapaDesdeRaw(data json.RawMessage) (map[string]any, error) {
	if len(data) == 0 {
		return map[string]any{}, nil
	}
	var mapa map[string]any
	if err := json.Unmarshal(data, &mapa); err != nil {
		return nil, err
	}
	return mapa, nil
}

func mapaDesdeRawMapa(data map[string]json.RawMessage) (map[string]any, error) {
	bytes, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return mapaDesdeRaw(bytes)
}

// normalizarSolicitudMap reemplaza la FK expandida del CRUD por su Id. El POST
// devuelve un eco del objeto enviado (con Activo=false y fechas cero) y el GET
// devuelve el padre expandido completo; el contrato del MID expone solo el Id.
func normalizarSolicitudMap(mapa map[string]any, maestroID int) map[string]any {
	if mapa == nil {
		mapa = map[string]any{}
	}
	mapa["MstSolicitudCotizacionId"] = map[string]any{"Id": maestroID}
	return mapa
}

func endpointMaestro(id int) string {
	return fmt.Sprintf("%s/%d", endpointMstSolicitud, id)
}

func endpointHistorial(id int) string {
	return fmt.Sprintf("%s/%d", endpointHistSolicitud, id)
}

func rawInt(valor int) json.RawMessage {
	return json.RawMessage(strconv.Itoa(valor))
}

func rawObjectId(id int) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"Id":%d}`, id))
}

func rawString(valor string) json.RawMessage {
	bytes, _ := json.Marshal(valor)
	return bytes
}

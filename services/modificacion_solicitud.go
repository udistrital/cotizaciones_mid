package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Mensajes públicos de la apertura de una modificación. No revelan host, puerto ni URL.
const (
	msgIDSolicitudInvalido              = "El identificador de la solicitud debe ser un entero positivo"
	msgVersionVigenteNoExiste           = "La solicitud de cotización no tiene una versión vigente"
	msgVigenteEnBorrador                = "La versión vigente de la solicitud está en Borrador: se edita directamente, sin modificación"
	msgModificacionAbierta              = "La solicitud de cotización ya tiene una modificación abierta"
	msgModificacionIntegridad           = "La solicitud tiene varias versiones activas en estados prioritarios; no se puede abrir otra modificación"
	msgAbrirModificacion                = "No fue posible abrir la modificación de la solicitud de cotización"
	msgResultadoModificacionDesconocido = "No se pudo confirmar la apertura; la modificación pudo quedar creada. Verifique la solicitud antes de volver a intentar"
	msgModificacionSinRevertir          = "La modificación no se pudo completar ni revertir: puede quedar abierta y requiere revisión manual"
)

// CodigosEstadoModificacion identifican los estados que bloquean otra apertura.
const (
	codigoEstadoModificando     = "MODIFICANDO_SOL_COT"
	codigoEstadoEnRevisionOrden = "EN_REVISION_ORD_COT"
)

// limiteModificacionesAbiertas basta para detectar duplicados de cada estado.
const limiteModificacionesAbiertas = 2

// ModificacionSolicitudService abre modificaciones sobre solicitudes de cotización.
type ModificacionSolicitudService struct {
	solicitud *SolicitudService
	detalle   *DetalleSolicitudService
}

// NewModificacionSolicitudService crea el servicio de modificaciones.
func NewModificacionSolicitudService(solicitud *SolicitudService, detalle *DetalleSolicitudService) *ModificacionSolicitudService {
	return &ModificacionSolicitudService{solicitud: solicitud, detalle: detalle}
}

// Abrir valida la petición y las reglas de la solicitud antes de crear una
// modificación.
//
// Secuencia: exige un identificador de solicitud positivo y un usuario en el
// cuerpo; comprueba que el maestro esté activo; lee la versión vigente; rechaza
// si la vigente está en Borrador o si ya hay una versión abierta en Modificando
// o En revisión; luego crea la versión y su historial en Modificando.
//
// Devuelve 400 si el identificador o el cuerpo no cumplen, 404 si el maestro
// está inactivo o no tiene versión vigente, 409 si la vigente está en Borrador o
// ya existe una versión prioritaria abierta, y 502 si el CRUD falla. Si se pierde
// la respuesta del POST inicial, el resultado remoto puede ser desconocido.
func (m *ModificacionSolicitudService) Abrir(ctx context.Context, idMst int, cuerpo []byte) (SolicitudResultado, error) {
	if idMst <= 0 {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest, msgIDSolicitudInvalido, nil)
	}
	var entrada models.SolicitudModificacion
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
	if entrada.UsuarioCreacionId == nil || *entrada.UsuarioCreacionId <= 0 {
		return SolicitudResultado{}, errorSolicitud(http.StatusBadRequest, msgUsuarioCreacion, nil)
	}

	if err := verificarMaestroActivo(ctx, idMst); err != nil {
		return SolicitudResultado{}, err
	}
	vigente, campos, err := m.leerVersionVigente(ctx, idMst)
	if err != nil {
		return SolicitudResultado{}, err
	}
	estadoBorradorID, _, err := m.solicitud.resolverBorrador(ctx)
	if err != nil {
		return SolicitudResultado{}, err
	}
	if vigente.EstadoId == estadoBorradorID {
		return SolicitudResultado{}, errorSolicitud(http.StatusConflict, msgVigenteEnBorrador, nil)
	}
	estadoModificandoID, estadoModificandoCodigo, err := m.solicitud.resolverEstadoSolicitud(ctx, codigoEstadoModificando)
	if err != nil {
		return SolicitudResultado{}, err
	}
	estadoRevisionID, _, err := m.solicitud.resolverEstadoSolicitud(ctx, codigoEstadoEnRevisionOrden)
	if err != nil {
		return SolicitudResultado{}, err
	}
	if err := m.verificarSinModificacionAbierta(ctx, idMst, estadoModificandoID, estadoRevisionID); err != nil {
		return SolicitudResultado{}, err
	}

	if m.detalle == nil || m.detalle.clasificacion == nil {
		return SolicitudResultado{}, errorSolicitud(http.StatusInternalServerError, msgClasificacionNoConfigurada,
			fmt.Errorf("resolvedor de clasificación no configurado"))
	}
	// Los ids de clasificación se resuelven antes de escribir: si Parámetros falla,
	// no queda una versión a medias.
	ids, err := m.detalle.clasificacion.Resolver(ctx)
	if err != nil {
		return SolicitudResultado{}, err
	}
	relaciones, err := leerRelacionesVigente(ctx, vigente.Id)
	if err != nil {
		return SolicitudResultado{}, err
	}
	return m.crearModificacion(ctx, idMst, vigente, campos, relaciones, ids, estadoModificandoID, estadoModificandoCodigo, *entrada.UsuarioCreacionId)
}

// leerRelacionesVigente devuelve las relaciones activas de la versión vigente con
// sus ítems. Se lee antes de cualquier escritura para no dejar una modificación a
// medias si el CRUD no responde.
func leerRelacionesVigente(ctx context.Context, versionID int) ([]relacionDetalle, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("MaestroId.Id:%d,Activo:true", versionID)},
		"limit": {strconv.Itoa(limiteItemsClasificacion)},
	}
	return listarRelacionesActivas(ctx, filtros)
}

// crearModificacion crea la versión de modificación en Modificando con los datos
// de negocio de la vigente y registra su historial con el mismo estado.
func (m *ModificacionSolicitudService) crearModificacion(
	ctx context.Context,
	idMst int,
	vigente histSolicitud,
	campos map[string]json.RawMessage,
	relaciones []relacionDetalle,
	ids ClasificacionIDs,
	estadoBorradorID int,
	estadoBorradorCodigo string,
	usuarioID int,
) (SolicitudResultado, error) {
	payload := construirPayloadModificacion(idMst, vigente.Id, estadoBorradorID, usuarioID, campos)
	nuevoID, histMap, err := crearVersionModificacion(ctx, payload)
	if err != nil {
		return SolicitudResultado{}, err
	}

	responsable := usuarioID
	if vigente.ResponsableTerceroId != nil {
		responsable = *vigente.ResponsableTerceroId
	}
	if err := crearEstadoHistConJustificacion(ctx, nuevoID, estadoBorradorID, responsable, usuarioID,
		"Apertura de modificación de la solicitud"); err != nil {
		return SolicitudResultado{}, compensarVersionModificacion(ctx, nuevoID, err)
	}
	if err := copiarRelaciones(ctx, nuevoID, relaciones, usuarioID); err != nil {
		return SolicitudResultado{}, compensarVersionModificacion(ctx, nuevoID, err)
	}
	if err := m.detalle.recalcularClasificacion(ctx, nuevoID, ids); err != nil {
		return SolicitudResultado{}, compensarVersionModificacion(ctx, nuevoID, err)
	}

	// La respuesta muestra la versión tal como quedó guardada, con la clasificación
	// recalculada. Si la lectura falla, se usa el eco del POST: la versión ya existe
	// y responder con error la dejaría abierta sin que el consumidor lo sepa.
	if campos, _, err := leerVersionRaw(ctx, nuevoID); err == nil {
		if guardada, err := mapaDesdeRawMapa(campos); err == nil {
			histMap = guardada
		}
	}
	histMap["AnteriorId"] = map[string]any{"Id": vigente.Id}

	return SolicitudResultado{
		Data: models.SolicitudData{
			Id:          nuevoID,
			SolicitudId: idMst,
			VersionId:   &nuevoID,
			EstadoId:    estadoBorradorID,
			Estado:      estadoBorradorCodigo,
			Solicitud:   normalizarSolicitudMap(histMap, idMst),
		},
	}, nil
}

// copiarRelaciones crea una relación activa entre la versión nueva y cada ítem de
// la vigente. No crea ítems. Devuelve el primer fallo; las relaciones ya creadas
// las borra la compensación al abrir la versión.
func copiarRelaciones(ctx context.Context, versionID int, relaciones []relacionDetalle, usuarioID int) error {
	for _, relacion := range relaciones {
		if !relacion.Activo {
			continue
		}
		if relacion.DetalleId == nil || relacion.DetalleId.Id <= 0 {
			return errorSolicitud(http.StatusBadGateway, msgConsultarItems,
				fmt.Errorf("la relación %d no tiene DetalleId", relacion.Id))
		}
		if err := crearRelacionItem(ctx, versionID, relacion.DetalleId.Id, usuarioID); err != nil {
			return err
		}
	}
	return nil
}

// compensarVersionModificacion borra lógicamente la versión que quedó a medias, de
// modo que deje de contar como modificación abierta. Devuelve 502 con el mensaje
// de apertura fallida. Si el borrado también falla, el mensaje indica que la
// modificación puede quedar abierta.
func compensarVersionModificacion(ctx context.Context, versionID int, causa error) error {
	var respuesta respuestaConData
	ok, _, err := DeleteCotizaciones(ctx, endpointHistorial(versionID), &respuesta)
	if !ok {
		return errorSolicitud(http.StatusBadGateway, msgModificacionSinRevertir,
			fmt.Errorf("apertura fallida: %v; borrado lógico fallido: %w", causa, err))
	}
	return errorSolicitud(http.StatusBadGateway, msgAbrirModificacion, causa)
}

// camposNoCopiadosModificacion son los campos de la vigente que la versión de
// modificación no hereda: identidad, estado, vínculo con la vigente, clasificación
// (se recalcula) y auditoría.
var camposNoCopiadosModificacion = map[string]bool{
	"Id":                       true,
	"MstSolicitudCotizacionId": true,
	"EstadoId":                 true,
	"RegistroActual":           true,
	"AnteriorId":               true,
	"Activo":                   true,
	"FechaCreacion":            true,
	"UsuarioCreacionId":        true,
	"FechaModificacion":        true,
	"UsuarioModificacionId":    true,
	"TipoBienServicioId":       true,
}

// construirPayloadModificacion arma el POST de la versión de modificación. Copia
// los campos de negocio de la vigente y fija el estado recibido, RegistroActual
// en false, AnteriorId con la vigente y el usuario del cuerpo. La clasificación
// queda en null.
func construirPayloadModificacion(
	idMst, vigenteID, estadoID, usuarioID int,
	campos map[string]json.RawMessage,
) map[string]any {
	payload := make(map[string]any, len(campos)+6)
	for clave, valor := range campos {
		if !camposNoCopiadosModificacion[clave] {
			payload[clave] = valor
		}
	}
	payload["MstSolicitudCotizacionId"] = map[string]any{"Id": idMst}
	payload["EstadoId"] = estadoID
	payload["RegistroActual"] = false
	payload["AnteriorId"] = map[string]any{"Id": vigenteID}
	payload["UsuarioCreacionId"] = usuarioID
	payload["TipoBienServicioId"] = nil
	return payload
}

// crearVersionModificacion hace una sola petición POST y devuelve el Id y el
// registro cuando el CRUD confirma la creación. Ante una respuesta perdida,
// devuelve 502 sin reintentar ni compensar porque aún no conoce el Id.
func crearVersionModificacion(ctx context.Context, payload map[string]any) (int, map[string]any, error) {
	var respuesta respuestaConData
	ok, status, err := PostCotizaciones(ctx, endpointHistSolicitud, payload, &respuesta)
	if !ok {
		mensaje := msgAbrirModificacion
		if resultadoPostInicialDesconocido(status, err) {
			mensaje = msgResultadoModificacionDesconocido
		}
		return 0, nil, errorSolicitud(http.StatusBadGateway, mensaje, err)
	}
	id, err := extraerId(respuesta.Data)
	if err != nil {
		return 0, nil, errorSolicitud(http.StatusBadGateway, msgResultadoModificacionDesconocido,
			fmt.Errorf("el CRUD respondió sin el Id de la versión: %w", err))
	}
	if id <= 0 {
		return 0, nil, errorSolicitud(http.StatusBadGateway, msgResultadoModificacionDesconocido,
			errors.New("el CRUD respondió con un Id de versión no positivo"))
	}
	histMap, err := mapaDesdeRaw(respuesta.Data)
	if err != nil {
		return 0, nil, errorSolicitud(http.StatusBadGateway, msgResultadoModificacionDesconocido, err)
	}
	return id, histMap, nil
}

// resultadoPostInicialDesconocido indica si el fallo puede ocultar una creación
// ya confirmada por el CRUD.
func resultadoPostInicialDesconocido(status int, err error) bool {
	if status >= http.StatusOK && status <= 226 {
		return true
	}
	if status < http.StatusInternalServerError {
		return false
	}
	var publico *errPublico
	return !errors.As(err, &publico) || publico.msg != msgConfiguracionCotizaciones
}

// leerVersionVigente obtiene la versión activa con RegistroActual en true del
// maestro, junto con todos sus campos tal como los devuelve el CRUD. Devuelve 404
// si no hay ninguna y 502 si el CRUD devuelve más de una.
func (m *ModificacionSolicitudService) leerVersionVigente(
	ctx context.Context,
	idMst int,
) (histSolicitud, map[string]json.RawMessage, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,RegistroActual:true,Activo:true", idMst)},
		"limit": {"2"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointHistSolicitud, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return histSolicitud{}, nil, errorSolicitud(http.StatusNotFound, msgVersionVigenteNoExiste, err)
		}
		return histSolicitud{}, nil, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	lista, err := decodeAPIListWithTotal[json.RawMessage](raw)
	if err != nil {
		return histSolicitud{}, nil, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if lista.Total == 0 || len(lista.Data) == 0 {
		return histSolicitud{}, nil, errorSolicitud(http.StatusNotFound, msgVersionVigenteNoExiste, nil)
	}
	if lista.Total > 1 || len(lista.Data) > 1 {
		return histSolicitud{}, nil, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
			fmt.Errorf("el CRUD devolvió %d versiones vigentes para el maestro %d", lista.Total, idMst))
	}
	var vigente histSolicitud
	if err := json.Unmarshal(lista.Data[0], &vigente); err != nil {
		return histSolicitud{}, nil, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	var campos map[string]json.RawMessage
	if err := json.Unmarshal(lista.Data[0], &campos); err != nil {
		return histSolicitud{}, nil, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if vigente.Id <= 0 || !vigente.RegistroActual || !vigente.Activo {
		return histSolicitud{}, nil, errorSolicitud(http.StatusNotFound, msgVersionVigenteNoExiste, nil)
	}
	return vigente, campos, nil
}

// verificarSinModificacionAbierta responde 409 si existe una versión activa no
// vigente en Modificando o En revisión. Si encuentra más de una, informa un
// conflicto de integridad en lugar de escoger una versión.
func (m *ModificacionSolicitudService) verificarSinModificacionAbierta(
	ctx context.Context,
	idMst, estadoModificandoID, estadoRevisionID int,
) error {
	abiertas := 0
	for _, estadoID := range []int{estadoModificandoID, estadoRevisionID} {
		filtros := url.Values{
			"query": {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,RegistroActual:false,Activo:true,EstadoId:%d", idMst, estadoID)},
			"limit": {fmt.Sprintf("%d", limiteModificacionesAbiertas)},
		}
		var raw json.RawMessage
		ok, _, err := GetAllCotizaciones(ctx, endpointHistSolicitud, filtros, &raw)
		if !ok {
			return errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
		}
		lista, err := decodeAPIListWithTotal[histSolicitud](raw)
		if err != nil {
			return errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
		}
		if lista.Total > 1 || len(lista.Data) > 1 {
			return errorSolicitud(http.StatusConflict, msgModificacionIntegridad, nil)
		}
		if lista.Total == 0 {
			continue
		}
		if len(lista.Data) != 1 {
			return errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
				fmt.Errorf("el CRUD indicó una modificación en estado %d sin devolverla", estadoID))
		}
		version := lista.Data[0]
		if version.Id <= 0 || !version.Activo || version.RegistroActual || version.EstadoId != estadoID {
			return errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
				fmt.Errorf("el CRUD devolvió una versión inválida para el estado %d", estadoID))
		}
		abiertas++
	}
	if abiertas > 1 {
		return errorSolicitud(http.StatusConflict, msgModificacionIntegridad, nil)
	}
	if abiertas == 1 {
		return errorSolicitud(http.StatusConflict, msgModificacionAbierta, nil)
	}
	return nil
}

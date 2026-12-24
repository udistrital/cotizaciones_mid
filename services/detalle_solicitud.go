package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Endpoints del CRUD de ítems de la solicitud.
const (
	endpointRelacionDetalle = "rel_hist_mst_det_solicitud_cotizacion"
	endpointDetalle         = "hist_det_solicitud_cotizacion"
)

// Mensajes públicos del servicio de ítems. No revelan host, puerto ni URL.
const (
	msgDetalleIDInvalido = "El identificador del ítem debe ser un entero positivo"
	msgItemNoExiste      = "El ítem no existe en la versión de la solicitud de cotización"
	msgItemDuplicado     = "La versión tiene dos ítems activos con el mismo identificador"
	msgConsultarItems    = "No fue posible consultar los ítems de la solicitud de cotización"
)

// relacionDetalle es la relación de una versión con un ítem, tal como la
// devuelve el CRUD.
type relacionDetalle struct {
	Id        int         `json:"Id"`
	MaestroId *referencia `json:"MaestroId"`
	DetalleId *referencia `json:"DetalleId"`
	Activo    bool        `json:"Activo"`
}

// versionDetalle es la versión de la solicitud leída para operar sus ítems.
// raw conserva el objeto completo del CRUD para reenviarlo en un PUT.
type versionDetalle struct {
	hist  histSolicitud
	raw   map[string]json.RawMessage
	mstID int
}

// DetalleSolicitudService opera los ítems de una versión de solicitud. Usa el
// SolicitudService para resolver los estados editables y validar el maestro activo.
type DetalleSolicitudService struct {
	solicitud     *SolicitudService
	clasificacion *ResolvedorClasificacion
}

// NewDetalleSolicitudService crea el servicio de ítems.
// el valor de tipo_registro que recibe cada ítem creado a mano.
func NewDetalleSolicitudService(solicitud *SolicitudService, clasificacion *ResolvedorClasificacion) *DetalleSolicitudService {
	return &DetalleSolicitudService{
		solicitud:     solicitud,
		clasificacion: clasificacion,
	}
}

// resolverVersion carga la versión y valida que esté activa y que su maestro
// también lo esté. No exige RegistroActual, porque las lecturas aceptan
// cualquier versión activa.
//
// Devuelve 400 si versionID no es positivo, 404 si la versión o el maestro no
// existen o están inactivos, y 502 si el CRUD falla.
func (s *DetalleSolicitudService) resolverVersion(ctx context.Context, versionID int) (versionDetalle, error) {
	if versionID <= 0 {
		return versionDetalle{}, errorSolicitud(http.StatusBadRequest, msgIDInvalido, nil)
	}
	raw, hist, err := leerVersionRaw(ctx, versionID)
	if err != nil {
		return versionDetalle{}, err
	}
	if !hist.Activo {
		return versionDetalle{}, errorSolicitud(http.StatusNotFound, msgVersionNoExiste, nil)
	}
	if hist.MstSolicitudCotizacionId == nil || hist.MstSolicitudCotizacionId.Id <= 0 {
		return versionDetalle{}, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
			fmt.Errorf("la versión %d no tiene MstSolicitudCotizacionId", versionID))
	}
	mstID := hist.MstSolicitudCotizacionId.Id
	if err := verificarMaestroActivo(ctx, mstID); err != nil {
		return versionDetalle{}, err
	}
	return versionDetalle{hist: hist, raw: raw, mstID: mstID}, nil
}

// resolverVersionEscribible resuelve la versión y permite escribir en Borrador
// o en una modificación activa no vigente. Devuelve 409 para los demás estados.
func (s *DetalleSolicitudService) resolverVersionEscribible(ctx context.Context, versionID int) (versionDetalle, error) {
	version, err := s.resolverVersion(ctx, versionID)
	if err != nil {
		return versionDetalle{}, err
	}
	estadoID, _, err := s.solicitud.resolverBorrador(ctx)
	if err != nil {
		return versionDetalle{}, err
	}
	if version.hist.EstadoId == estadoID {
		return version, nil
	}
	estadoModificandoID, _, err := s.solicitud.resolverEstadoSolicitud(ctx, codigoEstadoModificando)
	if err != nil {
		return versionDetalle{}, err
	}
	if version.hist.EstadoId != estadoModificandoID || version.hist.RegistroActual {
		return versionDetalle{}, errorSolicitud(http.StatusConflict, msgSolicitudNoBorrador, nil)
	}
	return version, nil
}

// buscarRelActivo devuelve la relación activa entre la versión y el ítem.
// Devuelve 404 si no existe y 502 si el CRUD devuelve más de una.
func (s *DetalleSolicitudService) buscarRelActivo(ctx context.Context, versionID, detalleID int) (relacionDetalle, error) {
	if versionID <= 0 || detalleID <= 0 {
		return relacionDetalle{}, errorSolicitud(http.StatusBadRequest, msgDetalleIDInvalido, nil)
	}
	filtros := url.Values{
		"query": {fmt.Sprintf("MaestroId.Id:%d,DetalleId.Id:%d,Activo:true", versionID, detalleID)},
		"limit": {"2"},
	}
	var raw json.RawMessage
	ok, _, err := GetAllCotizaciones(ctx, endpointRelacionDetalle, filtros, &raw)
	if !ok {
		return relacionDetalle{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems, err)
	}
	lista, err := decodeAPIListWithTotal[relacionDetalle](raw)
	if err != nil {
		return relacionDetalle{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems, err)
	}
	if lista.Total == 0 || len(lista.Data) == 0 {
		return relacionDetalle{}, errorSolicitud(http.StatusNotFound, msgItemNoExiste, nil)
	}
	if lista.Total > 1 || len(lista.Data) > 1 {
		return relacionDetalle{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems,
			fmt.Errorf("el CRUD devolvió %d relaciones para la versión %d y el ítem %d", lista.Total, versionID, detalleID))
	}
	return lista.Data[0], nil
}

// leerVersionRaw lee una versión por su Id y devuelve el objeto completo del
// CRUD junto con su forma tipada. Devuelve 404 si no existe.
func leerVersionRaw(ctx context.Context, versionID int) (map[string]json.RawMessage, histSolicitud, error) {
	var respuesta respuestaConData
	ok, status, err := GetOneCotizaciones(ctx, endpointHistorial(versionID), &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return nil, histSolicitud{}, errorSolicitud(http.StatusNotFound, msgVersionNoExiste, err)
		}
		return nil, histSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if len(respuesta.Data) == 0 || string(respuesta.Data) == "null" {
		return nil, histSolicitud{}, errorSolicitud(http.StatusNotFound, msgVersionNoExiste, nil)
	}
	var hist histSolicitud
	if err := json.Unmarshal(respuesta.Data, &hist); err != nil {
		return nil, histSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if hist.Id != versionID {
		return nil, histSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
			fmt.Errorf("el CRUD devolvió la versión %d al pedir la %d", hist.Id, versionID))
	}
	var campos map[string]json.RawMessage
	if err := json.Unmarshal(respuesta.Data, &campos); err != nil {
		return nil, histSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	return campos, hist, nil
}

// listarRelacionesActivas devuelve las relaciones que cumplen el filtro. Si el
// CRUD indica más registros de los que devuelve, responde 502 para no clasificar
// con datos incompletos.
func listarRelacionesActivas(ctx context.Context, filtros url.Values) ([]relacionDetalle, error) {
	var raw json.RawMessage
	ok, _, err := GetAllCotizaciones(ctx, endpointRelacionDetalle, filtros, &raw)
	if !ok {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarItems, err)
	}
	lista, err := decodeAPIListWithTotal[relacionDetalle](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarItems, err)
	}
	if lista.Total > len(lista.Data) {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarItems,
			fmt.Errorf("el CRUD indicó %d relaciones y devolvió %d", lista.Total, len(lista.Data)))
	}
	// El CRUD responde [{}] cuando no hay registros: se descartan los vacíos.
	relaciones := make([]relacionDetalle, 0, len(lista.Data))
	for _, rel := range lista.Data {
		if rel.Id > 0 {
			relaciones = append(relaciones, rel)
		}
	}
	return relaciones, nil
}

// leerDetalleRaw lee un ítem por su Id y devuelve el objeto completo del CRUD
// junto con su forma tipada. Un ítem que el CRUD no encuentra indica una
// relación sin ítem, por eso responde 502.
func leerDetalleRaw(ctx context.Context, detalleID int) (map[string]json.RawMessage, models.DetalleSolicitud, error) {
	var respuesta respuestaConData
	ok, _, err := GetOneCotizaciones(ctx, fmt.Sprintf("%s/%d", endpointDetalle, detalleID), &respuesta)
	if !ok {
		return nil, models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems, err)
	}
	var item models.DetalleSolicitud
	if err := json.Unmarshal(respuesta.Data, &item); err != nil {
		return nil, models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems, err)
	}
	if item.Id != detalleID {
		return nil, models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems,
			fmt.Errorf("el CRUD devolvió el ítem %d al pedir el %d", item.Id, detalleID))
	}
	var campos map[string]json.RawMessage
	if err := json.Unmarshal(respuesta.Data, &campos); err != nil {
		return nil, models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems, err)
	}
	return campos, item, nil
}

// leerDetalle lee un ítem por su Id. Ver leerDetalleRaw.
func leerDetalle(ctx context.Context, detalleID int) (models.DetalleSolicitud, error) {
	_, item, err := leerDetalleRaw(ctx, detalleID)
	return item, err
}

// itemVersion es una relación activa de la versión junto con el ítem que
// relaciona. La relación se necesita para inactivarla al reemplazar el ítem.
type itemVersion struct {
	relacion relacionDetalle
	item     models.DetalleSolicitud
}

// itemsActivos devuelve los ítems activos relacionados con la versión, cada uno
// con su relación. Recorre las relaciones activas, lee cada ítem y omite los
// inactivos. Devuelve 502 si el CRUD falla o si una relación no tiene ítem.
func (s *DetalleSolicitudService) itemsActivos(ctx context.Context, versionID int) ([]itemVersion, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("MaestroId.Id:%d,Activo:true", versionID)},
		"limit": {strconv.Itoa(limiteItemsClasificacion)},
	}
	relaciones, err := listarRelacionesActivas(ctx, filtros)
	if err != nil {
		return nil, err
	}
	items := make([]itemVersion, 0, len(relaciones))
	for _, rel := range relaciones {
		if !rel.Activo {
			continue
		}
		if rel.DetalleId == nil || rel.DetalleId.Id <= 0 {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarItems,
				fmt.Errorf("la relación %d no tiene DetalleId", rel.Id))
		}
		item, err := leerDetalle(ctx, rel.DetalleId.Id)
		if err != nil {
			return nil, err
		}
		if !item.Activo {
			continue
		}
		items = append(items, itemVersion{relacion: rel, item: item})
	}
	return items, nil
}

// Listar devuelve los ítems activos de la versión, sea o no la vigente y sin
// exigir Borrador. Devuelve una lista vacía, no nil, si la versión no tiene
// ítems.
//
// Devuelve 400 si versionID no es positivo, 404 si la versión o su maestro no
// existen o están inactivos, 409 si dos ítems activos comparten
// DetSolicitudCotizacionId, y 502 si el CRUD falla.
func (s *DetalleSolicitudService) Listar(ctx context.Context, versionID int) ([]models.DetalleSolicitud, error) {
	if _, err := s.resolverVersion(ctx, versionID); err != nil {
		return nil, err
	}
	activos, err := s.itemsActivos(ctx, versionID)
	if err != nil {
		return nil, err
	}
	if err := verificarItemsUnicos(activos); err != nil {
		return nil, err
	}
	items := make([]models.DetalleSolicitud, 0, len(activos))
	for _, activo := range activos {
		items = append(items, activo.item)
	}
	return items, nil
}

// verificarItemsUnicos devuelve 409 si dos ítems activos de la versión tienen el
// mismo DetSolicitudCotizacionId. La versión no debe tener dos ítems con el mismo
// identificador de negocio.
func verificarItemsUnicos(activos []itemVersion) error {
	vistos := make(map[int]int, len(activos))
	for _, activo := range activos {
		id := activo.item.DetSolicitudCotizacionId
		if otro, existe := vistos[id]; existe {
			return errorSolicitud(http.StatusConflict, msgItemDuplicado,
				fmt.Errorf("los ítems %d y %d tienen el DetSolicitudCotizacionId %d",
					otro, activo.item.Id, id))
		}
		vistos[id] = activo.item.Id
	}
	return nil
}

// Mensajes públicos de la validación de ítems. No revelan host, puerto ni URL.
const (
	msgCuerpoItemInvalido     = "La petición no es un JSON válido o contiene campos no permitidos"
	msgNombreObligatorio      = "Nombre es obligatorio"
	msgDescripcionObligatoria = "Descripcion es obligatoria"
	msgDetSolicitudInvalido   = "DetSolicitudCotizacionId debe ser un entero positivo"
	msgTipoItemInvalido       = "TipoBienServicioId debe ser el Id del tipo de bien o del tipo de servicio"
	msgCantidadInvalida       = "Cantidad debe ser mayor que cero, con hasta 12 dígitos enteros y 2 decimales"
	msgUnidadMedidaInvalida   = "UnidadMedidaId debe ser una unidad de medida activa"
	msgConsultarUnidad        = "No fue posible consultar la unidad de medida en Parámetros"
)

// patronCantidad acepta solo números decimales en notación normal, sin signo,
// sin notación exponencial y sin comillas.
var patronCantidad = regexp.MustCompile(`^\d+(\.\d+)?$`)

// Límites de Cantidad: dígitos enteros y decimales que acepta el CRUD.
const (
	maxDigitosEnterosCantidad = 12
	maxDecimalesCantidad      = 2
)

// parametroUnidad es la parte de una unidad de medida de Parámetros que
// usa la validación.
type parametroUnidad struct {
	Id     int  `json:"Id"`
	Activo bool `json:"Activo"`
}

// decodificarItem lee el cuerpo JSON de un ítem en destino. Rechaza campos
// desconocidos y más de un objeto. Devuelve 400 si el cuerpo no cumple.
func decodificarItem(cuerpo []byte, destino any) error {
	dec := json.NewDecoder(bytes.NewReader(cuerpo))
	dec.DisallowUnknownFields()
	if err := dec.Decode(destino); err != nil {
		return errorSolicitud(http.StatusBadRequest, msgCuerpoItemInvalido, err)
	}
	if err := asegurarFinJSON(dec); err != nil {
		return errorSolicitud(http.StatusBadRequest, msgCuerpoItemInvalido, err)
	}
	return nil
}

// validarRegistro valida el cuerpo de POST de un ítem y devuelve sus campos.
// DetSolicitudCotizacionId y UsuarioCreacionId son obligatorios y positivos; el
// resto se valida con validarCamposItem.
//
// No escribe en el CRUD. Devuelve 400 si un campo no cumple, y 502 si
// Parámetros no responde al validar la unidad de medida.
func (s *DetalleSolicitudService) validarRegistro(ctx context.Context, cuerpo []byte) (models.DetalleSolicitudRegistro, error) {
	var entrada models.DetalleSolicitudRegistro
	if err := decodificarItem(cuerpo, &entrada); err != nil {
		return models.DetalleSolicitudRegistro{}, err
	}
	if entrada.DetSolicitudCotizacionId == nil || *entrada.DetSolicitudCotizacionId <= 0 {
		return models.DetalleSolicitudRegistro{}, errorSolicitud(http.StatusBadRequest, msgDetSolicitudInvalido, nil)
	}
	if entrada.UsuarioCreacionId == nil || *entrada.UsuarioCreacionId <= 0 {
		return models.DetalleSolicitudRegistro{}, errorSolicitud(http.StatusBadRequest, msgUsuarioCreacion, nil)
	}
	if err := s.validarCamposItem(ctx, entrada.CamposDetalleSolicitud); err != nil {
		return models.DetalleSolicitudRegistro{}, err
	}
	return entrada, nil
}

// validarEdicion valida el cuerpo de PUT de un ítem y devuelve sus campos.
// El cuerpo no admite DetSolicitudCotizacionId: el ítem se identifica por la ruta.
// UsuarioModificacionId es obligatorio y positivo.
//
// No escribe en el CRUD. Devuelve 400 si un campo no cumple, y 502 si
// Parámetros no responde al validar la unidad de medida.
func (s *DetalleSolicitudService) validarEdicion(ctx context.Context, cuerpo []byte) (models.DetalleSolicitudEdicion, error) {
	var entrada models.DetalleSolicitudEdicion
	if err := decodificarItem(cuerpo, &entrada); err != nil {
		return models.DetalleSolicitudEdicion{}, err
	}
	if entrada.UsuarioModificacionId == nil || *entrada.UsuarioModificacionId <= 0 {
		return models.DetalleSolicitudEdicion{}, errorSolicitud(http.StatusBadRequest, msgUsuarioModificacion, nil)
	}
	if err := s.validarCamposItem(ctx, entrada.CamposDetalleSolicitud); err != nil {
		return models.DetalleSolicitudEdicion{}, err
	}
	return entrada, nil
}

// validarCamposItem aplica las reglas de los campos comunes de un ítem. Las
// comprobaciones locales van primero, así que una cantidad o un identificador
// inválidos no consultan Parámetros.
//
// El tipo debe ser el Id de bien o el de servicio: el de mixta solo existe
// para la clasificación de la versión y no para un ítem.
func (s *DetalleSolicitudService) validarCamposItem(ctx context.Context, campos models.CamposDetalleSolicitud) error {
	if campos.Nombre == nil || strings.TrimSpace(*campos.Nombre) == "" {
		return errorSolicitud(http.StatusBadRequest, msgNombreObligatorio, nil)
	}
	if campos.Descripcion == nil || strings.TrimSpace(*campos.Descripcion) == "" {
		return errorSolicitud(http.StatusBadRequest, msgDescripcionObligatoria, nil)
	}
	if campos.TipoBienServicioId == nil || *campos.TipoBienServicioId <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgTipoItemInvalido, nil)
	}
	if campos.UnidadMedidaId == nil || *campos.UnidadMedidaId <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgUnidadMedidaInvalida, nil)
	}
	if err := validarCantidad(campos.Cantidad); err != nil {
		return err
	}
	if s.clasificacion == nil {
		return errorSolicitud(http.StatusInternalServerError, msgClasificacionNoConfigurada,
			fmt.Errorf("resolvedor de clasificación no configurado"))
	}
	ids, err := s.clasificacion.Resolver(ctx)
	if err != nil {
		return err
	}
	if *campos.TipoBienServicioId != ids.Bien && *campos.TipoBienServicioId != ids.Servicio {
		return errorSolicitud(http.StatusBadRequest, msgTipoItemInvalido, nil)
	}
	return verificarUnidadMedida(ctx, *campos.UnidadMedidaId)
}

// validarCantidad exige un número mayor que cero, con hasta 12 dígitos enteros
// y 2 decimales. Recibe el JSON crudo para rechazar cadenas y notación
// exponencial, que cambiarían el valor que llega al CRUD.
func validarCantidad(cantidad json.RawMessage) error {
	texto := string(cantidad)
	if !patronCantidad.MatchString(texto) {
		return errorSolicitud(http.StatusBadRequest, msgCantidadInvalida, nil)
	}
	partes := strings.SplitN(texto, ".", 2)
	if len(strings.TrimLeft(partes[0], "0")) > maxDigitosEnterosCantidad {
		return errorSolicitud(http.StatusBadRequest, msgCantidadInvalida, nil)
	}
	if len(partes) == 2 && len(partes[1]) > maxDecimalesCantidad {
		return errorSolicitud(http.StatusBadRequest, msgCantidadInvalida, nil)
	}
	valor, err := strconv.ParseFloat(texto, 64)
	if err != nil || valor <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgCantidadInvalida, err)
	}
	return nil
}

// verificarUnidadMedida comprueba en Parámetros que la unidad exista y esté
// activa. Devuelve 400 si no existe o está inactiva, y 502 si Parámetros falla.
func verificarUnidadMedida(ctx context.Context, unidadID int) error {
	var respuesta respuestaConData
	ok, status, err := GetOneParametros(ctx, fmt.Sprintf("parametro/%d", unidadID), &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return errorSolicitud(http.StatusBadRequest, msgUnidadMedidaInvalida, err)
		}
		return errorSolicitud(http.StatusBadGateway, msgConsultarUnidad, err)
	}
	if len(respuesta.Data) == 0 || string(respuesta.Data) == "null" {
		return errorSolicitud(http.StatusBadRequest, msgUnidadMedidaInvalida, nil)
	}
	var unidad parametroUnidad
	if err := json.Unmarshal(respuesta.Data, &unidad); err != nil {
		return errorSolicitud(http.StatusBadGateway, msgConsultarUnidad, err)
	}
	if unidad.Id != unidadID {
		return errorSolicitud(http.StatusBadGateway, msgConsultarUnidad,
			fmt.Errorf("Parámetros devolvió la unidad %d al pedir la %d", unidad.Id, unidadID))
	}
	if !unidad.Activo {
		return errorSolicitud(http.StatusBadRequest, msgUnidadMedidaInvalida, nil)
	}
	return nil
}

// Mensajes públicos del registro de ítems.
const (
	msgCrearItem      = "No fue posible registrar el ítem de la solicitud de cotización"
	msgRelacionarItem = "No fue posible relacionar el ítem con la versión de la solicitud de cotización"
	msgReemplazarItem = "No fue posible reemplazar el ítem anterior de la versión de la solicitud de cotización"
)

// Crear registra un ítem en una versión en Borrador o en una modificación activa
// no vigente. Si ya hay un ítem activo con el mismo DetSolicitudCotizacionId,
// inactiva solo su relación con la versión; el ítem anterior no se modifica.
//
// Secuencia: valida el identificador y el cuerpo; exige un estado editable;
// inactiva la relación anterior; crea el ítem manual, crea su relación y recalcula
// la clasificación. Las escrituras no se revierten si una falla.
//
// Devuelve 400 si el identificador o el cuerpo no cumplen, 409 si la versión no
// está en un estado editable o si ya tiene ítems duplicados, y 502 si el CRUD
// falla en una escritura o en el recálculo.
func (s *DetalleSolicitudService) Crear(ctx context.Context, versionID int, cuerpo []byte) (models.DetalleSolicitud, error) {
	if versionID <= 0 {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadRequest, msgIDInvalido, nil)
	}
	entrada, err := s.validarRegistro(ctx, cuerpo)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	version, err := s.resolverVersionEscribible(ctx, versionID)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	activos, err := s.itemsActivos(ctx, versionID)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	if err := verificarItemsUnicos(activos); err != nil {
		return models.DetalleSolicitud{}, err
	}
	item, err := s.altaItem(ctx, versionID, version, activos, entrada, models.TipoRegistroManual)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	// validarRegistro ya comprobó que el resolvedor de clasificación existe.
	ids, err := s.clasificacion.Resolver(ctx)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	if err := s.recalcularClasificacion(ctx, versionID, ids); err != nil {
		return models.DetalleSolicitud{}, err
	}
	return item, nil
}

// altaItem inactiva la relación anterior del mismo DetSolicitudCotizacionId,
// crea el ítem con el tipo de registro recibido y lo relaciona con la versión.
// No recalcula la clasificación: el llamador decide cuándo hacerlo, para que un
// lote la recalcule una sola vez al terminar.
func (s *DetalleSolicitudService) altaItem(ctx context.Context, versionID int, version versionDetalle,
	activos []itemVersion, entrada models.DetalleSolicitudRegistro, tipoRegistro string) (models.DetalleSolicitud, error) {
	if err := s.inactivarRelacionAnterior(ctx, activos, *entrada.DetSolicitudCotizacionId); err != nil {
		return models.DetalleSolicitud{}, err
	}
	item, err := s.crearItem(ctx, version.mstID, entrada, tipoRegistro)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	if err := crearRelacionItem(ctx, versionID, item.Id, *entrada.UsuarioCreacionId); err != nil {
		return models.DetalleSolicitud{}, err
	}
	return item, nil
}

// inactivarRelacionAnterior inactiva con el borrado lógico del CRUD la relación
// activa de un ítem con el mismo DetSolicitudCotizacionId. Recibe los ítems
// activos ya verificados, así que hay como máximo una coincidencia.
func (s *DetalleSolicitudService) inactivarRelacionAnterior(ctx context.Context, activos []itemVersion, detSolicitudID int) error {
	for _, activo := range activos {
		if activo.item.DetSolicitudCotizacionId != detSolicitudID {
			continue
		}
		var respuesta respuestaConData
		ok, _, err := DeleteCotizaciones(ctx,
			fmt.Sprintf("%s/%d", endpointRelacionDetalle, activo.relacion.Id), &respuesta)
		if !ok {
			return errorSolicitud(http.StatusBadGateway, msgReemplazarItem, err)
		}
		return nil
	}
	return nil
}

// crearItem crea el ítem en el CRUD con registro_actual=true, el tipo de registro
// recibido y el usuario de creación del cuerpo. tipo_registro se envía como texto
// porque así lo declara el CRUD.
func (s *DetalleSolicitudService) crearItem(ctx context.Context, mstID int, entrada models.DetalleSolicitudRegistro, tipoRegistro string) (models.DetalleSolicitud, error) {
	// tipo_registro se envía como texto porque el CRUD declara TipoRegistro como
	// string. Un cambio de tipo en el CRUD exige ajustar este envío.
	cuerpo := map[string]any{
		"DetSolicitudCotizacionId": *entrada.DetSolicitudCotizacionId,
		"UsuarioCreacionId":        *entrada.UsuarioCreacionId,
		// mst_solicitud_cotizacion_id es NOT NULL en hist_det y el CRUD lo recibe como objeto {"Id"}.
		"MstSolicitudCotizacionId": map[string]any{"Id": mstID},
		"Nombre":                   *entrada.Nombre,
		"Descripcion":              *entrada.Descripcion,
		"TipoBienServicioId":       *entrada.TipoBienServicioId,
		"UnidadMedidaId":           *entrada.UnidadMedidaId,
		"Cantidad":                 entrada.Cantidad,
		"RegistroActual":           true,
		"TipoRegistro":             tipoRegistro,
		"Activo":                   true,
	}
	var respuesta respuestaConData
	ok, _, err := PostCotizaciones(ctx, endpointDetalle, cuerpo, &respuesta)
	if !ok {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgCrearItem, err)
	}
	var item models.DetalleSolicitud
	if err := json.Unmarshal(respuesta.Data, &item); err != nil || item.Id <= 0 {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgCrearItem,
			fmt.Errorf("el CRUD no devolvió el ítem creado: %v", err))
	}
	return item, nil
}

// crearRelacionItem crea la relación activa entre la versión y el ítem, con el
// usuario de creación recibido. El CRUD asigna Activo y FechaCreacion al crear
// la relación.
func crearRelacionItem(ctx context.Context, versionID, itemID, usuarioID int) error {
	cuerpo := map[string]any{
		"MaestroId":         map[string]any{"Id": versionID},
		"DetalleId":         map[string]any{"Id": itemID},
		"UsuarioCreacionId": usuarioID,
	}
	var respuesta respuestaConData
	ok, _, err := PostCotizaciones(ctx, endpointRelacionDetalle, cuerpo, &respuesta)
	if !ok {
		return errorSolicitud(http.StatusBadGateway, msgRelacionarItem, err)
	}
	return nil
}

// textoOVacio devuelve el texto apuntado o cadena vacía si el puntero es nil.
func textoOVacio(valor *string) string {
	if valor == nil {
		return ""
	}
	return *valor
}

// Mensajes públicos de la edición de ítems.
const (
	msgItemOtraVersion    = "El ítem tiene una relación activa con otra versión de la solicitud; para registrar un ítem nuevo use POST"
	msgActualizarItem     = "No fue posible actualizar el ítem de la solicitud de cotización"
	msgItemFueraDeVersion = "El ítem puede haber quedado fuera de la versión"
)

// relacionesDelItem devuelve las relaciones activas de un ítem con cualquier
// versión. Sirve para saber si el ítem pertenece a la versión y si lo usa otra.
func relacionesDelItem(ctx context.Context, detalleID int) ([]relacionDetalle, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("DetalleId.Id:%d,Activo:true", detalleID)},
		"limit": {strconv.Itoa(limiteItemsClasificacion)},
	}
	return listarRelacionesActivas(ctx, filtros)
}

// relacionDeVersion devuelve la relación activa del ítem con la versión. El
// segundo valor es false si no existe.
func relacionDeVersion(relaciones []relacionDetalle, versionID int) (relacionDetalle, bool) {
	for _, rel := range relaciones {
		if rel.Activo && rel.MaestroId != nil && rel.MaestroId.Id == versionID {
			return rel, true
		}
	}
	return relacionDetalle{}, false
}

// tieneOtraVersionActiva indica si el ítem tiene una relación activa con una
// versión distinta de la indicada.
func tieneOtraVersionActiva(relaciones []relacionDetalle, versionID int) bool {
	for _, rel := range relaciones {
		if rel.Activo && rel.MaestroId != nil && rel.MaestroId.Id != versionID {
			return true
		}
	}
	return false
}

// Actualizar edita un ítem de la versión. Si otras versiones usan el ítem,
// reemplaza la relación local por una copia manual y conserva el original.
// Después recalcula la clasificación.
//
// Devuelve 400 si un identificador o el cuerpo no cumplen, 404 si el ítem no
// está relacionado con la versión o está inactivo, 409 si la versión no está en
// un estado editable y 502 si el CRUD falla o no puede restaurar la relación original.
func (s *DetalleSolicitudService) Actualizar(ctx context.Context, versionID, detalleID int, cuerpo []byte) (models.DetalleSolicitud, error) {
	if versionID <= 0 {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadRequest, msgIDInvalido, nil)
	}
	if detalleID <= 0 {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadRequest, msgDetalleIDInvalido, nil)
	}
	entrada, err := s.validarEdicion(ctx, cuerpo)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	version, err := s.resolverVersionEscribible(ctx, versionID)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	relaciones, err := relacionesDelItem(ctx, detalleID)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	relacionOriginal, ok := relacionDeVersion(relaciones, versionID)
	if !ok {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusNotFound, msgItemNoExiste, nil)
	}
	campos, leido, err := leerDetalleRaw(ctx, detalleID)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	if !leido.Activo {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusNotFound, msgItemNoExiste, nil)
	}
	if tieneOtraVersionActiva(relaciones, versionID) {
		actualizado, err := s.editarItemCompartido(ctx, version, relacionOriginal, leido, entrada)
		if err != nil {
			return models.DetalleSolicitud{}, err
		}
		ids, err := s.clasificacion.Resolver(ctx)
		if err != nil {
			return models.DetalleSolicitud{}, err
		}
		if err := s.recalcularClasificacion(ctx, versionID, ids); err != nil {
			return models.DetalleSolicitud{}, err
		}
		return actualizado, nil
	}
	actualizado, err := actualizarItemCRUD(ctx, detalleID, campos, entrada)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	// validarEdicion ya comprobó que el resolvedor de clasificación existe.
	ids, err := s.clasificacion.Resolver(ctx)
	if err != nil {
		return models.DetalleSolicitud{}, err
	}
	if err := s.recalcularClasificacion(ctx, versionID, ids); err != nil {
		return models.DetalleSolicitud{}, err
	}
	return actualizado, nil
}

// editarItemCompartido reemplaza la relación local con el ítem original por una
// copia manual y compensa los errores para dejar una relación restaurada cuando
// sea posible. El original y las relaciones de otras versiones no se modifican.
func (s *DetalleSolicitudService) editarItemCompartido(
	ctx context.Context,
	version versionDetalle,
	relacionOriginal relacionDetalle,
	original models.DetalleSolicitud,
	entrada models.DetalleSolicitudEdicion,
) (models.DetalleSolicitud, error) {
	var respuesta respuestaConData
	ok, _, err := DeleteCotizaciones(ctx,
		fmt.Sprintf("%s/%d", endpointRelacionDetalle, relacionOriginal.Id), &respuesta)
	if !ok {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgActualizarItem, err)
	}

	usuarioCreacion := *entrada.UsuarioModificacionId
	detSolicitudID := original.DetSolicitudCotizacionId
	if detSolicitudID <= 0 {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgActualizarItem,
			fmt.Errorf("el ítem %d no tiene DetSolicitudCotizacionId", original.Id))
	}
	copiaEntrada := models.DetalleSolicitudRegistro{
		DetSolicitudCotizacionId: &detSolicitudID,
		UsuarioCreacionId:        &usuarioCreacion,
		CamposDetalleSolicitud:   entrada.CamposDetalleSolicitud,
	}

	copia, err := s.crearItem(ctx, version.mstID, copiaEntrada, models.TipoRegistroManual)
	if err != nil {
		if restaurarErr := crearRelacionItem(ctx, version.hist.Id, original.Id, usuarioCreacion); restaurarErr != nil {
			return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgItemFueraDeVersion, restaurarErr)
		}
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgActualizarItem, err)
	}

	if err := crearRelacionItem(ctx, version.hist.Id, copia.Id, usuarioCreacion); err != nil {
		_, _, _ = DeleteCotizaciones(ctx,
			fmt.Sprintf("%s/%d", endpointDetalle, copia.Id), &respuesta)
		if restaurarErr := crearRelacionItem(ctx, version.hist.Id, original.Id, usuarioCreacion); restaurarErr != nil {
			return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgItemFueraDeVersion, restaurarErr)
		}
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgActualizarItem, err)
	}
	return copia, nil
}

// actualizarItemCRUD envía el objeto completo del ítem con los campos editados
// y con el usuario de modificación recibido, que reemplaza el valor leído. Los
// demás campos conservan el valor leído, incluido tipo_registro, y por eso
// editar no lo cambia.
func actualizarItemCRUD(ctx context.Context, detalleID int, campos map[string]json.RawMessage, entrada models.DetalleSolicitudEdicion) (models.DetalleSolicitud, error) {
	campos["Nombre"] = rawString(*entrada.Nombre)
	campos["Descripcion"] = rawString(*entrada.Descripcion)
	campos["TipoBienServicioId"] = rawInt(*entrada.TipoBienServicioId)
	campos["UnidadMedidaId"] = rawInt(*entrada.UnidadMedidaId)
	campos["Cantidad"] = entrada.Cantidad
	campos["UsuarioModificacionId"] = rawInt(*entrada.UsuarioModificacionId)

	var respuesta respuestaConData
	ok, _, err := PutCotizaciones(ctx, fmt.Sprintf("%s/%d", endpointDetalle, detalleID), campos, &respuesta)
	if !ok {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgActualizarItem, err)
	}
	var item models.DetalleSolicitud
	if err := json.Unmarshal(respuesta.Data, &item); err != nil {
		return models.DetalleSolicitud{}, errorSolicitud(http.StatusBadGateway, msgActualizarItem, err)
	}
	return item, nil
}

// Mensaje público del borrado de ítems.
const msgEliminarItem = "No fue posible eliminar el ítem de la solicitud de cotización"

// Eliminar retira un ítem de una versión en Borrador o de una modificación
// activa no vigente. Inactiva la relación con la versión. Si la versión es
// vigente, también inactiva el ítem cuando ninguna otra versión activa lo usa.
// Una modificación conserva el ítem.
//
// Si la baja del ítem o el recálculo falla, lo ya aplicado no se revierte. Un
// reintento responde 404, porque la relación ya no está activa.
//
// Devuelve 400 si un identificador no es positivo, 404 si el ítem no está
// relacionado con la versión, 409 si la versión no está en un estado editable,
// y 502 si el CRUD falla.
func (s *DetalleSolicitudService) Eliminar(ctx context.Context, versionID, detalleID int) error {
	if versionID <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgIDInvalido, nil)
	}
	if detalleID <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgDetalleIDInvalido, nil)
	}
	if s.clasificacion == nil {
		return errorSolicitud(http.StatusInternalServerError, msgClasificacionNoConfigurada,
			fmt.Errorf("resolvedor de clasificación no configurado"))
	}
	version, err := s.resolverVersionEscribible(ctx, versionID)
	if err != nil {
		return err
	}
	relaciones, err := relacionesDelItem(ctx, detalleID)
	if err != nil {
		return err
	}
	relacion, ok := relacionDeVersion(relaciones, versionID)
	if !ok {
		return errorSolicitud(http.StatusNotFound, msgItemNoExiste, nil)
	}
	if err := borrarLogico(ctx, endpointRelacionDetalle, relacion.Id); err != nil {
		return err
	}
	if version.hist.RegistroActual && !tieneOtraVersionActiva(relaciones, versionID) {
		if err := borrarLogico(ctx, endpointDetalle, detalleID); err != nil {
			return err
		}
	}
	ids, err := s.clasificacion.Resolver(ctx)
	if err != nil {
		return err
	}
	return s.recalcularClasificacion(ctx, versionID, ids)
}

// borrarLogico inactiva un registro del CRUD con su DELETE. Devuelve 502 si el
// CRUD falla.
func borrarLogico(ctx context.Context, endpoint string, id int) error {
	var respuesta respuestaConData
	ok, _, err := DeleteCotizaciones(ctx, fmt.Sprintf("%s/%d", endpoint, id), &respuesta)
	if !ok {
		return errorSolicitud(http.StatusBadGateway, msgEliminarItem, err)
	}
	return nil
}

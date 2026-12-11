package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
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
	msgConsultarItems    = "No fue posible consultar los ítems de la solicitud de cotización"
)

// relacionDetalle es la relación de una versión con un ítem, tal como la
// devuelve el CRUD.
type relacionDetalle struct {
	Id        int         `json:"Id"`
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
// SolicitudService de #92 para resolver el estado Borrador y el maestro activo,
// sin modificar su comportamiento.
type DetalleSolicitudService struct {
	solicitud     *SolicitudService
	clasificacion *ResolvedorClasificacion
}

// NewDetalleSolicitudService crea el servicio de ítems.
func NewDetalleSolicitudService(solicitud *SolicitudService, clasificacion *ResolvedorClasificacion) *DetalleSolicitudService {
	return &DetalleSolicitudService{solicitud: solicitud, clasificacion: clasificacion}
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

// resolverVersionEscribible resuelve la versión y exige que esté en estado
// Borrador, sea o no la vigente. Devuelve 409 si no lo está.
func (s *DetalleSolicitudService) resolverVersionEscribible(ctx context.Context, versionID int) (versionDetalle, error) {
	version, err := s.resolverVersion(ctx, versionID)
	if err != nil {
		return versionDetalle{}, err
	}
	estadoID, _, err := s.solicitud.resolverBorrador(ctx)
	if err != nil {
		return versionDetalle{}, err
	}
	if version.hist.EstadoId != estadoID {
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

// detalleItem es la parte de un ítem que usa la clasificación.
type detalleItem struct {
	Id                 int  `json:"Id"`
	TipoBienServicioId int  `json:"TipoBienServicioId"`
	Activo             bool `json:"Activo"`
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

// leerDetalle lee un ítem por su Id. Un ítem que el CRUD no encuentra indica una
// relación sin ítem, por eso responde 502.
func leerDetalle(ctx context.Context, detalleID int) (detalleItem, error) {
	var respuesta respuestaConData
	ok, _, err := GetOneCotizaciones(ctx, fmt.Sprintf("%s/%d", endpointDetalle, detalleID), &respuesta)
	if !ok {
		return detalleItem{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems, err)
	}
	var item detalleItem
	if err := json.Unmarshal(respuesta.Data, &item); err != nil {
		return detalleItem{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems, err)
	}
	if item.Id != detalleID {
		return detalleItem{}, errorSolicitud(http.StatusBadGateway, msgConsultarItems,
			fmt.Errorf("el CRUD devolvió el ítem %d al pedir el %d", item.Id, detalleID))
	}
	return item, nil
}

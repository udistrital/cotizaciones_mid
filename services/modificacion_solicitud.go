package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Mensajes públicos de la apertura de una modificación. No revelan host, puerto ni URL.
const (
	msgIDSolicitudInvalido    = "El identificador de la solicitud debe ser un entero positivo"
	msgVersionVigenteNoExiste = "La solicitud de cotización no tiene una versión vigente"
	msgVigenteEnBorrador      = "La versión vigente de la solicitud está en Borrador: se edita directamente, sin modificación"
	msgModificacionAbierta    = "La solicitud de cotización ya tiene una modificación abierta en Borrador"
	msgAperturaNoDisponible   = "La apertura de la modificación todavía no está disponible"
)

// limiteModificacionesAbiertas es el número máximo de modificaciones que se leen
// para decidir si hay una abierta. Si el CRUD devuelve más, la lectura se detiene.
const limiteModificacionesAbiertas = 10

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
// si la vigente está en Borrador; rechaza si ya hay una modificación abierta en
// Borrador.
//
// Devuelve 400 si el identificador o el cuerpo no cumplen, 404 si el maestro
// está inactivo o no tiene versión vigente, 409 si la vigente está en Borrador o
// ya hay una modificación abierta en Borrador, y 502 si el CRUD falla.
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
	vigente, err := m.leerVersionVigente(ctx, idMst)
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
	if err := m.verificarSinModificacionAbierta(ctx, idMst, estadoBorradorID); err != nil {
		return SolicitudResultado{}, err
	}

	return SolicitudResultado{}, errorSolicitud(http.StatusNotImplemented, msgAperturaNoDisponible, nil)
}

// leerVersionVigente obtiene la versión activa con RegistroActual en true del
// maestro. Devuelve 404 si no hay ninguna y 502 si el CRUD devuelve más de una.
func (m *ModificacionSolicitudService) leerVersionVigente(ctx context.Context, idMst int) (histSolicitud, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,RegistroActual:true,Activo:true", idMst)},
		"limit": {"2"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointHistSolicitud, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return histSolicitud{}, errorSolicitud(http.StatusNotFound, msgVersionVigenteNoExiste, err)
		}
		return histSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	lista, err := decodeAPIListWithTotal[histSolicitud](raw)
	if err != nil {
		return histSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if lista.Total == 0 || len(lista.Data) == 0 {
		return histSolicitud{}, errorSolicitud(http.StatusNotFound, msgVersionVigenteNoExiste, nil)
	}
	if lista.Total > 1 || len(lista.Data) > 1 {
		return histSolicitud{}, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
			fmt.Errorf("el CRUD devolvió %d versiones vigentes para el maestro %d", lista.Total, idMst))
	}
	vigente := lista.Data[0]
	if vigente.Id <= 0 || !vigente.RegistroActual || !vigente.Activo {
		return histSolicitud{}, errorSolicitud(http.StatusNotFound, msgVersionVigenteNoExiste, nil)
	}
	return vigente, nil
}

// verificarSinModificacionAbierta responde 409 si el maestro tiene una versión
// activa con RegistroActual en false y estado Borrador. Las modificaciones en
// otros estados no bloquean la apertura.
func (m *ModificacionSolicitudService) verificarSinModificacionAbierta(ctx context.Context, idMst, estadoBorradorID int) error {
	filtros := url.Values{
		"query": {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,RegistroActual:false,Activo:true,EstadoId:%d", idMst, estadoBorradorID)},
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
	if lista.Total > len(lista.Data) {
		return errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
			fmt.Errorf("el CRUD indicó %d modificaciones y devolvió %d", lista.Total, len(lista.Data)))
	}
	// El CRUD responde [{}] cuando no hay registros, así que se descartan los vacíos.
	for _, version := range lista.Data {
		if version.Id > 0 && version.Activo && !version.RegistroActual && version.EstadoId == estadoBorradorID {
			return errorSolicitud(http.StatusConflict, msgModificacionAbierta, nil)
		}
	}
	return nil
}

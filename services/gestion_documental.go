package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/udistrital/utils_oas/v2/request"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	claveHostGestorDocumental            = "GestorDocumentalMidHost"
	claveTipoDocumentoGestorCotizaciones = "GestorTipoDocumentoCotizacionesId"
	endpointRelacionSolicitudDocumento   = "rel_mst_solicitud_cotizacion_documento"
	endpointDocumentoCotizaciones        = "documento"
	endpointGestorCarga                  = "document/uploadAnyFormat"
	endpointGestorDocumento              = "document/"
	nombreOriginalNoDisponible           = "Nombre original no disponible"
)

type documentoGestionDocumentalCRUD struct {
	Id            int       `json:"Id"`
	TipoDocumento int       `json:"TipoDocumentoId"`
	Nombre        *string   `json:"Nombre"`
	Enlace        string    `json:"Enlace"`
	Activo        bool      `json:"Activo"`
	FechaCreacion time.Time `json:"FechaCreacion"`
}

type solicitudGestionDocumentalCRUD struct {
	Id     int  `json:"Id"`
	Activo bool `json:"Activo"`
}

type relacionSolicitudDocumentoCRUD struct {
	Id                       int                             `json:"Id"`
	MstSolicitudCotizacionId *solicitudGestionDocumentalCRUD `json:"MstSolicitudCotizacionId"`
	DocumentoId              *documentoGestionDocumentalCRUD `json:"DocumentoId"`
	Activo                   bool                            `json:"Activo"`
	FechaCreacion            time.Time                       `json:"FechaCreacion"`
}

type respuestaCRUDGestionDocumental[T any] struct {
	Success *bool `json:"Success"`
	Data    *T    `json:"Data"`
}

type respuestaGestorCarga struct {
	Status string `json:"Status"`
	Res    *struct {
		Enlace string `json:"Enlace"`
	} `json:"res"`
}

type respuestaGestorContenido struct {
	File string `json:"file"`
}

// GestionDocumentalError conserva el estado técnico y el resultado parcial de
// una operación distribuida sin imponer mensajes funcionales a sus consumidores.
type GestionDocumentalError struct {
	StatusCode       int
	Cause            error
	ResultadoParcial bool
	Etapa            string
	EstadoGestor     string
	EstadoOperacion  string
	EstadoReferencia string
	EstadoAsociacion string
}

type rechazoCRUDConfirmadoError struct {
	causa error
}

func (e *rechazoCRUDConfirmadoError) Error() string { return e.causa.Error() }
func (e *rechazoCRUDConfirmadoError) Unwrap() error { return e.causa }

func (e *GestionDocumentalError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "Error de Gestión Documental"
}

func (e *GestionDocumentalError) Unwrap() error { return e.Cause }

func errorGestionDocumental(status int, causa error) *GestionDocumentalError {
	return &GestionDocumentalError{StatusCode: status, Cause: causa}
}

func errorParcialGestionDocumental(
	etapa, estadoGestor, estadoReferencia, estadoAsociacion string,
	causa error,
) *GestionDocumentalError {
	return &GestionDocumentalError{
		StatusCode:       http.StatusBadGateway,
		Cause:            causa,
		ResultadoParcial: true,
		Etapa:            etapa,
		EstadoGestor:     estadoGestor,
		EstadoReferencia: estadoReferencia,
		EstadoAsociacion: estadoAsociacion,
	}
}

// GestionDocumentalService contiene las operaciones técnicas compartidas con
// Gestor Documental y Cotizaciones. Las reglas de tipo permitido son del flujo
// funcional que lo consume.
type GestionDocumentalService struct{}

func NewGestionDocumentalService() *GestionDocumentalService {
	return &GestionDocumentalService{}
}

func (s *GestionDocumentalService) VerificarSolicitudActiva(
	ctx context.Context,
	solicitudID int,
) (int, error) {
	if solicitudID <= 0 {
		return http.StatusBadRequest, fmt.Errorf("el identificador de solicitud no es positivo")
	}
	var respuesta struct {
		Data *solicitudGestionDocumentalCRUD `json:"Data"`
	}
	ok, status, err := GetOneCotizaciones(
		ctx, fmt.Sprintf("%s/%d", endpointMstSolicitud, solicitudID), &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return http.StatusNotFound, err
		}
		return http.StatusBadGateway, err
	}
	if respuesta.Data == nil || respuesta.Data.Id != solicitudID || !respuesta.Data.Activo {
		return http.StatusNotFound, nil
	}
	return http.StatusOK, nil
}

func (s *GestionDocumentalService) CargarEnGestor(
	ctx context.Context,
	entrada models.GestionDocumentalEntrada,
	descripcion string,
	metadatos map[string]string,
) (string, error) {
	tipoDocumentoGestorID, err := tipoDocumentoGestorCotizacionesConfigurado()
	if err != nil {
		return "", errorGestionDocumental(http.StatusInternalServerError, err)
	}
	host, _ := beego.AppConfig.String(claveHostGestorDocumental)
	urlGestor, err := construirURL(host, endpointGestorCarga, nil)
	if err != nil {
		return "", errorGestionDocumental(http.StatusInternalServerError, err)
	}
	if metadatos == nil {
		metadatos = map[string]string{}
	}
	payload := []map[string]any{{
		"IdTipoDocumento": tipoDocumentoGestorID,
		"nombre":          entrada.Nombre,
		"descripcion":     descripcion,
		"metadatos":       metadatos,
		"file":            entrada.File,
	}}
	var respuesta respuestaGestorCarga
	status, requestErr := request.PostWithContext(ctx, urlGestor, payload, &respuesta)
	ok, _, err := traducir(ctx, "gestor_documental", "Cargar", http.MethodPost,
		urlGestor, status, requestErr, "No fue posible conectar con el gestor documental",
		"No fue posible procesar la respuesta del gestor documental")
	if !ok {
		estado := "desconocido"
		if rechazoGestorConfirmado(status, requestErr, respuesta) {
			estado = "fallida"
		}
		return "", errorParcialGestionDocumental(
			"carga_gestor", estado, "no_creada", "no_creada", err)
	}
	if respuesta.Status != "200" || respuesta.Res == nil ||
		strings.TrimSpace(respuesta.Res.Enlace) == "" {
		causa := fmt.Errorf("el Gestor no confirmó una referencia documental válida (HTTP %d)", status)
		estado := "desconocido"
		if rechazoGestorConfirmado(status, requestErr, respuesta) {
			estado = "fallida"
		}
		return "", errorParcialGestionDocumental(
			"carga_gestor", estado, "no_creada", "no_creada", causa)
	}
	return respuesta.Res.Enlace, nil
}

func rechazoGestorConfirmado(
	httpStatus int,
	requestErr error,
	respuesta respuestaGestorCarga,
) bool {
	enlace := ""
	if respuesta.Res != nil {
		enlace = strings.TrimSpace(respuesta.Res.Enlace)
	}
	if httpStatus >= http.StatusBadRequest && httpStatus < http.StatusInternalServerError {
		return enlace == ""
	}
	if requestErr != nil || httpStatus < http.StatusOK || httpStatus > 226 || enlace != "" {
		return false
	}
	statusGestor, err := strconv.Atoi(strings.TrimSpace(respuesta.Status))
	return err == nil &&
		statusGestor >= http.StatusBadRequest &&
		statusGestor < http.StatusInternalServerError
}

func estadoEscrituraCRUD(status int, err error, success *bool) string {
	var rechazo *rechazoCRUDConfirmadoError
	if errors.As(err, &rechazo) ||
		status >= http.StatusBadRequest && status < http.StatusInternalServerError {
		return "fallida"
	}
	if status >= http.StatusOK && status <= 226 &&
		err == nil && success != nil && !*success {
		return "fallida"
	}
	return "desconocida"
}

func tipoDocumentoGestorCotizacionesConfigurado() (int, error) {
	valor, err := beego.AppConfig.String(claveTipoDocumentoGestorCotizaciones)
	if err != nil {
		return 0, fmt.Errorf("no se pudo leer %s: %w", claveTipoDocumentoGestorCotizaciones, err)
	}
	id, err := strconv.Atoi(strings.TrimSpace(valor))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%s debe ser un entero positivo", claveTipoDocumentoGestorCotizaciones)
	}
	return id, nil
}

func (s *GestionDocumentalService) CrearReferencia(
	ctx context.Context,
	tipoDocumentoCotizacionesID int,
	nombre, enlace string,
) (documentoGestionDocumentalCRUD, int, error) {
	if tipoDocumentoCotizacionesID <= 0 || strings.TrimSpace(nombre) == "" {
		return documentoGestionDocumentalCRUD{}, http.StatusBadRequest,
			fmt.Errorf("el tipo documental o el nombre de la referencia no es válido")
	}
	payload := map[string]any{
		"TipoDocumentoId": tipoDocumentoCotizacionesID,
		"Nombre":          nombre,
		"Enlace":          enlace,
	}
	var respuesta respuestaCRUDGestionDocumental[documentoGestionDocumentalCRUD]
	ok, status, err := PostCotizaciones(ctx, endpointDocumentoCotizaciones, payload, &respuesta)
	if !ok {
		return documentoGestionDocumentalCRUD{}, status, &GestionDocumentalError{
			StatusCode:      status,
			Cause:           err,
			EstadoOperacion: estadoEscrituraCRUD(status, err, nil),
		}
	}
	if respuesta.Success != nil && !*respuesta.Success {
		return documentoGestionDocumentalCRUD{}, status,
			&rechazoCRUDConfirmadoError{
				causa: fmt.Errorf("Cotizaciones rechazó la creación de la referencia documental"),
			}
	}
	if respuesta.Success == nil || respuesta.Data == nil || respuesta.Data.Id <= 0 ||
		respuesta.Data.TipoDocumento != tipoDocumentoCotizacionesID ||
		respuesta.Data.Enlace != enlace || !respuesta.Data.Activo ||
		respuesta.Data.Nombre == nil || *respuesta.Data.Nombre != nombre {
		return documentoGestionDocumentalCRUD{}, http.StatusBadGateway,
			fmt.Errorf("Cotizaciones devolvió una referencia documental distinta a la creada")
	}
	id := respuesta.Data.Id
	var verificacion respuestaCRUDGestionDocumental[documentoGestionDocumentalCRUD]
	ok, _, err = GetOneCotizaciones(
		ctx, fmt.Sprintf("%s/%d", endpointDocumentoCotizaciones, id), &verificacion)
	if !ok {
		return documentoGestionDocumentalCRUD{}, http.StatusBadGateway, err
	}
	if verificacion.Success == nil || !*verificacion.Success ||
		verificacion.Data == nil || verificacion.Data.Id != id ||
		verificacion.Data.TipoDocumento != tipoDocumentoCotizacionesID ||
		verificacion.Data.Enlace != enlace || !verificacion.Data.Activo ||
		verificacion.Data.Nombre == nil || *verificacion.Data.Nombre != nombre {
		return documentoGestionDocumentalCRUD{}, http.StatusBadGateway,
			fmt.Errorf("Cotizaciones no confirmó la referencia documental persistida")
	}
	return *verificacion.Data, status, nil
}

func (s *GestionDocumentalService) AsociarDocumento(
	ctx context.Context,
	solicitudID, documentoID int,
) (relacionSolicitudDocumentoCRUD, int, error) {
	payload := map[string]any{
		"MstSolicitudCotizacionId": map[string]int{"Id": solicitudID},
		"DocumentoId":              map[string]int{"Id": documentoID},
	}
	var respuesta respuestaCRUDGestionDocumental[relacionSolicitudDocumentoCRUD]
	ok, status, err := PostCotizaciones(
		ctx, endpointRelacionSolicitudDocumento, payload, &respuesta)
	if !ok {
		return relacionSolicitudDocumentoCRUD{}, status, err
	}
	relacion := respuesta.Data
	if respuesta.Success == nil || !*respuesta.Success ||
		relacion == nil || relacion.Id <= 0 || !relacion.Activo ||
		relacion.MstSolicitudCotizacionId == nil ||
		relacion.MstSolicitudCotizacionId.Id != solicitudID ||
		relacion.DocumentoId == nil || relacion.DocumentoId.Id != documentoID {
		return relacionSolicitudDocumentoCRUD{}, http.StatusBadGateway,
			fmt.Errorf("Cotizaciones no confirmó la asociación documental solicitada")
	}
	return *relacion, status, nil
}

func (s *GestionDocumentalService) ListarAsociacionesActivas(
	ctx context.Context,
	solicitudID int,
) ([]relacionSolicitudDocumentoCRUD, error) {
	filtros := url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	}
	var raw json.RawMessage
	ok, _, err := GetAllCotizaciones(
		ctx, endpointRelacionSolicitudDocumento, filtros, &raw)
	if !ok {
		return nil, errorGestionDocumental(http.StatusBadGateway, err)
	}
	relaciones, err := decodeAPIList[relacionSolicitudDocumentoCRUD](raw)
	if err != nil {
		return nil, errorGestionDocumental(http.StatusBadGateway, err)
	}
	activas := make([]relacionSolicitudDocumentoCRUD, 0, len(relaciones))
	for _, relacion := range relaciones {
		if !relacion.Activo || relacion.MstSolicitudCotizacionId == nil ||
			relacion.MstSolicitudCotizacionId.Id != solicitudID {
			continue
		}
		if relacion.DocumentoId == nil {
			return nil, errorGestionDocumental(http.StatusBadGateway,
				fmt.Errorf("la asociación %d no incluye su referencia documental", relacion.Id))
		}
		activas = append(activas, relacion)
	}
	return activas, nil
}

func (s *GestionDocumentalService) ObtenerAsociacionActiva(
	ctx context.Context,
	solicitudID, documentoID, tipoDocumentoID int,
) (relacionSolicitudDocumentoCRUD, error) {
	if documentoID <= 0 || tipoDocumentoID <= 0 {
		return relacionSolicitudDocumentoCRUD{}, errorGestionDocumental(
			http.StatusBadRequest, fmt.Errorf("los identificadores documentales deben ser positivos"))
	}
	relaciones, err := s.ListarAsociacionesActivas(ctx, solicitudID)
	if err != nil {
		return relacionSolicitudDocumentoCRUD{}, err
	}
	var encontrada *relacionSolicitudDocumentoCRUD
	for indice := range relaciones {
		relacion := &relaciones[indice]
		if relacion.DocumentoId == nil || !relacion.DocumentoId.Activo ||
			relacion.DocumentoId.TipoDocumento != tipoDocumentoID ||
			relacion.DocumentoId.Id != documentoID {
			continue
		}
		if encontrada != nil {
			return relacionSolicitudDocumentoCRUD{}, errorGestionDocumental(
				http.StatusConflict,
				fmt.Errorf("la solicitud tiene asociaciones duplicadas para el documento %d", documentoID))
		}
		encontrada = relacion
	}
	if encontrada == nil {
		return relacionSolicitudDocumentoCRUD{}, errorGestionDocumental(
			http.StatusNotFound, fmt.Errorf("el documento no está asociado activamente a la solicitud"))
	}
	return *encontrada, nil
}

func (s *GestionDocumentalService) ObtenerContenido(
	ctx context.Context,
	enlace string,
) (string, error) {
	if strings.TrimSpace(enlace) == "" {
		return "", errorGestionDocumental(
			http.StatusBadGateway, fmt.Errorf("la referencia documental no conserva enlace"))
	}
	host, _ := beego.AppConfig.String(claveHostGestorDocumental)
	urlGestor, err := construirURL(
		host, endpointGestorDocumento+url.PathEscape(enlace), nil)
	if err != nil {
		return "", errorGestionDocumental(http.StatusInternalServerError, err)
	}
	var respuesta respuestaGestorContenido
	status, requestErr := request.GetWithContext(ctx, urlGestor, &respuesta)
	ok, _, err := traducir(ctx, "gestor_documental", "Consultar", http.MethodGet,
		urlGestor, status, requestErr, "No fue posible conectar con el gestor documental",
		"No fue posible procesar la respuesta del gestor documental")
	if !ok {
		return "", errorGestionDocumental(http.StatusBadGateway, err)
	}
	if respuesta.File == "" {
		return "", errorGestionDocumental(
			http.StatusBadGateway, fmt.Errorf("el Gestor respondió sin el contenido del archivo"))
	}
	if _, err := base64.StdEncoding.DecodeString(respuesta.File); err != nil {
		return "", errorGestionDocumental(http.StatusBadGateway, err)
	}
	return respuesta.File, nil
}

func (s *GestionDocumentalService) RetirarAsociacion(
	ctx context.Context,
	relacionID int,
) (int, error) {
	if relacionID <= 0 {
		return http.StatusBadRequest, fmt.Errorf("el ID de asociación no es positivo")
	}
	var respuesta respuestaCRUDGestionDocumental[relacionSolicitudDocumentoCRUD]
	ok, status, err := DeleteCotizaciones(ctx,
		fmt.Sprintf("%s/%d", endpointRelacionSolicitudDocumento, relacionID), &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return http.StatusNotFound, err
		}
		return http.StatusBadGateway, err
	}
	if respuesta.Data == nil || respuesta.Data.Id != relacionID || respuesta.Data.Activo {
		return http.StatusBadGateway,
			fmt.Errorf("Cotizaciones no confirmó la desactivación de la asociación %d", relacionID)
	}
	return http.StatusOK, nil
}

func proyectarReferenciaGestionDocumental(
	relacion relacionSolicitudDocumentoCRUD,
) (models.ReferenciaGestionDocumental, error) {
	nombre, err := nombreReferenciaGestionDocumental(relacion)
	if err != nil {
		return models.ReferenciaGestionDocumental{}, err
	}
	resultado := models.ReferenciaGestionDocumental{
		Id:     relacion.DocumentoId.Id,
		Nombre: nombre,
	}
	if !relacion.FechaCreacion.IsZero() {
		resultado.FechaCreacion = relacion.FechaCreacion.Format(time.RFC3339)
	}
	return resultado, nil
}

func nombreReferenciaGestionDocumental(
	relacion relacionSolicitudDocumentoCRUD,
) (string, error) {
	if relacion.DocumentoId == nil {
		return "", fmt.Errorf("la asociación %d no incluye su referencia documental", relacion.Id)
	}
	if strings.TrimSpace(relacion.DocumentoId.Enlace) == "" {
		return "", fmt.Errorf("la referencia documental %d no conserva enlace",
			relacion.DocumentoId.Id)
	}
	if relacion.DocumentoId.Nombre == nil ||
		strings.TrimSpace(*relacion.DocumentoId.Nombre) == "" {
		return nombreOriginalNoDisponible, nil
	}
	return *relacion.DocumentoId.Nombre, nil
}

func mimeTypeGestionDocumental(nombre string) string {
	switch strings.ToLower(filepath.Ext(nombre)) {
	case ".pdf":
		return "application/pdf"
	case ".png":
		return "image/png"
	case ".jpg":
		return "image/jpeg"
	case ".html":
		return "text/html"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	default:
		return "application/octet-stream"
	}
}

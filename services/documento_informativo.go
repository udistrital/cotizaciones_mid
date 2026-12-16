package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/udistrital/utils_oas/v2/request"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	claveHostGestorDocumental     = "GestorDocumentalMidHost"
	endpointDocumentoInformativo  = "rel_mst_solicitud_cotizacion_documento"
	endpointDocumentoCotizaciones = "documento"
	endpointGestorCarga           = "document/uploadAnyFormat"
	endpointGestorDocumento       = "document/"
	tipoDocumentoGestorDocumental = 208
	nombreOriginalNoDisponible    = "Nombre original no disponible"
)

const (
	msgSolicitudInformativaInvalida  = "El identificador de la solicitud debe ser un entero positivo"
	msgSolicitudInformativaNoExiste  = "La solicitud de cotización no existe o está inactiva"
	msgDocumentoInformativoInvalido  = "El documento informativo no es válido"
	msgConsultarDocumentosInfo       = "No fue posible consultar los documentos informativos de la solicitud"
	msgConsultarDocumentoInfo        = "No fue posible recuperar el documento informativo"
	msgRetirarDocumentoInfo          = "No fue posible retirar la asociación del documento informativo"
	msgGestorDocumentalNoConfigurado = "El gestor documental no está configurado correctamente"
	msgAsociacionInformativaFallida  = "El archivo se cargó en el gestor documental, pero no se pudo confirmar su referencia o asociación con la solicitud. Puede haber quedado sin vínculo; no se reintentó ni eliminó automáticamente."
	msgCargaGestorNoConfirmada       = "No fue posible confirmar la respuesta del gestor documental. El archivo pudo haberse recibido; no se reintentó ni eliminó automáticamente."
)

// DocumentoInformativoError describe el fallo y, si hubo escrituras anteriores,
// informa al MF de la etapa que no se pudo confirmar.
type DocumentoInformativoError struct {
	StatusCode       int
	Message          string
	Cause            error
	ResultadoParcial bool
	Etapa            string
	EstadoGestor     string
	EstadoReferencia string
	EstadoAsociacion string
}

func (e *DocumentoInformativoError) Error() string { return e.Message }

func (e *DocumentoInformativoError) Unwrap() error { return e.Cause }

func errorDocumentoInformativo(status int, mensaje string, causa error) *DocumentoInformativoError {
	return &DocumentoInformativoError{StatusCode: status, Message: mensaje, Cause: causa}
}

func errorParcialDocumentoInformativo(
	etapa, estadoGestor, estadoReferencia, estadoAsociacion string,
	causa error,
) *DocumentoInformativoError {
	return &DocumentoInformativoError{
		StatusCode:       http.StatusBadGateway,
		Message:          msgAsociacionInformativaFallida,
		Cause:            causa,
		ResultadoParcial: true,
		Etapa:            etapa,
		EstadoGestor:     estadoGestor,
		EstadoReferencia: estadoReferencia,
		EstadoAsociacion: estadoAsociacion,
	}
}

// DocumentoInformativoService integra el gestor documental con las entidades
// documento y rel_mst_solicitud_cotizacion_documento del CRUD de Cotizaciones.
type DocumentoInformativoService struct{}

// NewDocumentoInformativoService crea el servicio de documentación informativa.
func NewDocumentoInformativoService() *DocumentoInformativoService {
	return &DocumentoInformativoService{}
}

type solicitudInformativaCRUD struct {
	Id     int  `json:"Id"`
	Activo bool `json:"Activo"`
}

type documentoInformativoCRUD struct {
	Id            int       `json:"Id"`
	TipoDocumento int       `json:"TipoDocumentoId"`
	Nombre        *string   `json:"Nombre"`
	Enlace        string    `json:"Enlace"`
	Activo        bool      `json:"Activo"`
	FechaCreacion time.Time `json:"FechaCreacion"`
}

type relacionDocumentoInformativoCRUD struct {
	Id                       int                       `json:"Id"`
	MstSolicitudCotizacionId *solicitudInformativaCRUD `json:"MstSolicitudCotizacionId"`
	DocumentoId              *documentoInformativoCRUD `json:"DocumentoId"`
	Activo                   bool                      `json:"Activo"`
	FechaCreacion            time.Time                 `json:"FechaCreacion"`
}

type respuestaCRUDDocumentoInformativo[T any] struct {
	Data *T `json:"Data"`
}

type respuestaGestorCargaInformativa struct {
	Status string `json:"Status"`
	Res    *struct {
		Enlace string `json:"Enlace"`
	} `json:"res"`
}

type respuestaGestorContenidoInformativo struct {
	File string `json:"file"`
}

// Listar devuelve los documentos informativos activos vinculados a la solicitud.
func (s *DocumentoInformativoService) Listar(
	ctx context.Context,
	solicitudID, tipoDocumentoCotizacionesID int,
) ([]models.DocumentoInformativo, error) {
	if err := validarTipoDocumentoCotizaciones(tipoDocumentoCotizacionesID); err != nil {
		return nil, err
	}
	relaciones, err := s.relacionesActivas(ctx, solicitudID)
	if err != nil {
		return nil, err
	}

	documentos := make([]models.DocumentoInformativo, 0, len(relaciones))
	for _, relacion := range relaciones {
		if !esDocumentoInformativo(relacion, tipoDocumentoCotizacionesID) {
			continue
		}
		documento, err := proyectarDocumentoInformativo(relacion)
		if err != nil {
			return nil, errorDocumentoInformativo(http.StatusBadGateway,
				msgConsultarDocumentosInfo, err)
		}
		documentos = append(documentos, documento)
	}
	return documentos, nil
}

// Cargar almacena primero el archivo en el gestor, registra su referencia en
// Cotizaciones y por último crea la relación con la solicitud. Estas escrituras
// no son atómicas; si una posterior falla, no se ejecuta compensación.
func (s *DocumentoInformativoService) Cargar(
	ctx context.Context,
	solicitudID int,
	tipoDocumentoCotizacionesID int,
	entrada models.DocumentoInformativoEntrada,
) (models.DocumentoInformativo, error) {
	if solicitudID <= 0 {
		return models.DocumentoInformativo{}, errorDocumentoInformativo(
			http.StatusBadRequest, msgSolicitudInformativaInvalida, nil)
	}
	if err := validarTipoDocumentoCotizaciones(tipoDocumentoCotizacionesID); err != nil {
		return models.DocumentoInformativo{}, err
	}
	if strings.TrimSpace(entrada.Nombre) == "" || len(entrada.File) < 1000 {
		return models.DocumentoInformativo{}, errorDocumentoInformativo(
			http.StatusBadRequest, msgDocumentoInformativoInvalido, nil)
	}
	if _, err := base64.StdEncoding.DecodeString(entrada.File); err != nil {
		return models.DocumentoInformativo{}, errorDocumentoInformativo(
			http.StatusBadRequest, msgDocumentoInformativoInvalido, err)
	}
	if err := verificarSolicitudInformativa(ctx, solicitudID); err != nil {
		return models.DocumentoInformativo{}, err
	}

	host, _ := beego.AppConfig.String(claveHostGestorDocumental)
	urlGestor, err := construirURL(host, endpointGestorCarga, nil)
	if err != nil {
		return models.DocumentoInformativo{}, errorDocumentoInformativo(
			http.StatusInternalServerError, msgGestorDocumentalNoConfigurado, err)
	}

	payloadGestor := []map[string]any{{
		"IdTipoDocumento": tipoDocumentoGestorDocumental,
		"nombre":          entrada.Nombre,
		"descripcion":     "Documentación informativa de solicitud de cotización",
		"metadatos":       map[string]string{},
		"file":            entrada.File,
	}}
	var respuestaGestor respuestaGestorCargaInformativa
	status, requestErr := request.PostWithContext(ctx, urlGestor, payloadGestor, &respuestaGestor)
	ok, status, err := traducir(ctx, "gestor_documental", "Cargar", http.MethodPost,
		urlGestor, status, requestErr, "No fue posible conectar con el gestor documental",
		"No fue posible procesar la respuesta del gestor documental")
	if !ok {
		return models.DocumentoInformativo{}, &DocumentoInformativoError{
			StatusCode:       http.StatusBadGateway,
			Message:          msgCargaGestorNoConfirmada,
			Cause:            err,
			ResultadoParcial: true,
			Etapa:            "carga_gestor",
			EstadoGestor:     "desconocido",
			EstadoReferencia: "no_creada",
			EstadoAsociacion: "no_creada",
		}
	}
	if respuestaGestor.Status != "200" || respuestaGestor.Res == nil ||
		strings.TrimSpace(respuestaGestor.Res.Enlace) == "" {
		causa := fmt.Errorf("el gestor respondió sin una referencia documental válida (HTTP %d)", status)
		return models.DocumentoInformativo{}, &DocumentoInformativoError{
			StatusCode:       http.StatusBadGateway,
			Message:          msgCargaGestorNoConfirmada,
			Cause:            causa,
			ResultadoParcial: true,
			Etapa:            "carga_gestor",
			EstadoGestor:     "desconocido",
			EstadoReferencia: "no_creada",
			EstadoAsociacion: "no_creada",
		}
	}

	nombre := entrada.Nombre
	payloadDocumento := map[string]any{
		"TipoDocumentoId": tipoDocumentoCotizacionesID,
		"Nombre":          nombre,
		"Enlace":          respuestaGestor.Res.Enlace,
	}
	var respuestaDocumento respuestaCRUDDocumentoInformativo[documentoInformativoCRUD]
	ok, _, err = PostCotizaciones(ctx, endpointDocumentoCotizaciones,
		payloadDocumento, &respuestaDocumento)
	if !ok || respuestaDocumento.Data == nil || respuestaDocumento.Data.Id <= 0 {
		if err == nil {
			err = fmt.Errorf("Cotizaciones no confirmó el Id de la referencia documental")
		}
		return models.DocumentoInformativo{}, errorParcialDocumentoInformativo(
			"referencia_cotizaciones", "confirmada", "desconocida", "no_creada", err)
	}
	if respuestaDocumento.Data.TipoDocumento != tipoDocumentoCotizacionesID ||
		respuestaDocumento.Data.Enlace != respuestaGestor.Res.Enlace {
		err = fmt.Errorf("Cotizaciones devolvió una referencia documental distinta a la creada")
		return models.DocumentoInformativo{}, errorParcialDocumentoInformativo(
			"referencia_cotizaciones", "confirmada", "desconocida", "no_creada", err)
	}

	payloadRelacion := map[string]any{
		"MstSolicitudCotizacionId": map[string]int{"Id": solicitudID},
		"DocumentoId":              map[string]int{"Id": respuestaDocumento.Data.Id},
	}
	var respuestaRelacion respuestaCRUDDocumentoInformativo[relacionDocumentoInformativoCRUD]
	ok, _, err = PostCotizaciones(ctx, endpointDocumentoInformativo,
		payloadRelacion, &respuestaRelacion)
	if !ok || respuestaRelacion.Data == nil ||
		respuestaRelacion.Data.Id <= 0 || !respuestaRelacion.Data.Activo {
		if err == nil {
			err = fmt.Errorf("Cotizaciones no confirmó la asociación documental con la solicitud")
		}
		return models.DocumentoInformativo{}, errorParcialDocumentoInformativo(
			"asociacion_solicitud", "confirmada", "confirmada", "desconocida", err)
	}
	if respuestaRelacion.Data.MstSolicitudCotizacionId == nil ||
		respuestaRelacion.Data.MstSolicitudCotizacionId.Id != solicitudID ||
		respuestaRelacion.Data.DocumentoId == nil ||
		respuestaRelacion.Data.DocumentoId.Id != respuestaDocumento.Data.Id {
		err = fmt.Errorf("Cotizaciones devolvió una asociación documental distinta a la solicitada")
		return models.DocumentoInformativo{}, errorParcialDocumentoInformativo(
			"asociacion_solicitud", "confirmada", "confirmada", "desconocida", err)
	}

	resultado := models.DocumentoInformativo{
		Id:     respuestaDocumento.Data.Id,
		Nombre: nombre,
	}
	if !respuestaRelacion.Data.FechaCreacion.IsZero() {
		resultado.FechaCreacion = respuestaRelacion.Data.FechaCreacion.Format(time.RFC3339)
	}
	return resultado, nil
}

// Contenido recupera el archivo únicamente si sigue asociado activamente a la
// solicitud indicada.
func (s *DocumentoInformativoService) Contenido(
	ctx context.Context,
	solicitudID, documentoID, tipoDocumentoCotizacionesID int,
) (models.ArchivoInformativo, error) {
	relacion, err := s.relacionDocumentoActivo(ctx, solicitudID, documentoID, tipoDocumentoCotizacionesID)
	if err != nil {
		return models.ArchivoInformativo{}, err
	}
	documento := relacion.DocumentoId
	host, _ := beego.AppConfig.String(claveHostGestorDocumental)
	endpoint := endpointGestorDocumento + url.PathEscape(documento.Enlace)
	urlGestor, err := construirURL(host, endpoint, nil)
	if err != nil {
		return models.ArchivoInformativo{}, errorDocumentoInformativo(
			http.StatusInternalServerError, msgGestorDocumentalNoConfigurado, err)
	}
	var respuesta respuestaGestorContenidoInformativo
	status, requestErr := request.GetWithContext(ctx, urlGestor, &respuesta)
	ok, _, err := traducir(ctx, "gestor_documental", "Consultar", http.MethodGet,
		urlGestor, status, requestErr, "No fue posible conectar con el gestor documental",
		"No fue posible procesar la respuesta del gestor documental")
	if !ok {
		return models.ArchivoInformativo{}, errorDocumentoInformativo(
			http.StatusBadGateway, msgConsultarDocumentoInfo, err)
	}
	if respuesta.File == "" {
		return models.ArchivoInformativo{}, errorDocumentoInformativo(
			http.StatusBadGateway, msgConsultarDocumentoInfo,
			fmt.Errorf("el gestor respondió sin el contenido del archivo"))
	}
	if _, err := base64.StdEncoding.DecodeString(respuesta.File); err != nil {
		return models.ArchivoInformativo{}, errorDocumentoInformativo(
			http.StatusBadGateway, msgConsultarDocumentoInfo, err)
	}
	nombre, err := nombreDocumento(relacion)
	if err != nil {
		return models.ArchivoInformativo{}, errorDocumentoInformativo(
			http.StatusBadGateway, msgConsultarDocumentoInfo, err)
	}
	return models.ArchivoInformativo{
		Nombre:   nombre,
		MimeType: mimeTypeDocumento(nombre),
		File:     respuesta.File,
	}, nil
}

// Retirar desactiva únicamente la relación entre el documento y la solicitud.
// No elimina el registro documental ni el archivo almacenado en el gestor.
func (s *DocumentoInformativoService) Retirar(
	ctx context.Context,
	solicitudID, documentoID, tipoDocumentoCotizacionesID int,
) error {
	relacion, err := s.relacionDocumentoActivo(ctx, solicitudID, documentoID, tipoDocumentoCotizacionesID)
	if err != nil {
		return err
	}
	var respuesta respuestaCRUDDocumentoInformativo[relacionDocumentoInformativoCRUD]
	ok, status, err := DeleteCotizaciones(ctx,
		fmt.Sprintf("%s/%d", endpointDocumentoInformativo, relacion.Id), &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return errorDocumentoInformativo(http.StatusNotFound,
				msgRetirarDocumentoInfo, err)
		}
		return errorDocumentoInformativo(http.StatusBadGateway,
			msgRetirarDocumentoInfo, err)
	}
	if respuesta.Data == nil || respuesta.Data.Id != relacion.Id || respuesta.Data.Activo {
		return errorDocumentoInformativo(http.StatusBadGateway,
			msgRetirarDocumentoInfo,
			fmt.Errorf("Cotizaciones no confirmó la desactivación de la asociación %d", relacion.Id))
	}
	return nil
}

func verificarSolicitudInformativa(ctx context.Context, solicitudID int) error {
	if solicitudID <= 0 {
		return errorDocumentoInformativo(http.StatusBadRequest,
			msgSolicitudInformativaInvalida, nil)
	}
	var respuesta struct {
		Data *solicitudInformativaCRUD `json:"Data"`
	}
	endpoint := fmt.Sprintf("%s/%d", endpointMstSolicitud, solicitudID)
	ok, status, err := GetOneCotizaciones(ctx, endpoint, &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return errorDocumentoInformativo(http.StatusNotFound,
				msgSolicitudInformativaNoExiste, err)
		}
		return errorDocumentoInformativo(http.StatusBadGateway,
			msgConsultarSolicitud, err)
	}
	if respuesta.Data == nil || respuesta.Data.Id != solicitudID || !respuesta.Data.Activo {
		return errorDocumentoInformativo(http.StatusNotFound,
			msgSolicitudInformativaNoExiste, nil)
	}
	return nil
}

func (s *DocumentoInformativoService) relacionesActivas(
	ctx context.Context,
	solicitudID int,
) ([]relacionDocumentoInformativoCRUD, error) {
	if err := verificarSolicitudInformativa(ctx, solicitudID); err != nil {
		return nil, err
	}
	filtros := url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	}
	var raw json.RawMessage
	ok, _, err := GetAllCotizaciones(ctx, endpointDocumentoInformativo, filtros, &raw)
	if !ok {
		return nil, errorDocumentoInformativo(http.StatusBadGateway,
			msgConsultarDocumentosInfo, err)
	}
	relaciones, err := decodeAPIList[relacionDocumentoInformativoCRUD](raw)
	if err != nil {
		return nil, errorDocumentoInformativo(http.StatusBadGateway,
			msgConsultarDocumentosInfo, err)
	}
	activas := make([]relacionDocumentoInformativoCRUD, 0, len(relaciones))
	for _, relacion := range relaciones {
		if !relacion.Activo || relacion.MstSolicitudCotizacionId == nil ||
			relacion.MstSolicitudCotizacionId.Id != solicitudID {
			continue
		}
		if relacion.DocumentoId == nil {
			return nil, errorDocumentoInformativo(http.StatusBadGateway,
				msgConsultarDocumentosInfo,
				fmt.Errorf("la asociación %d no incluye su referencia documental", relacion.Id))
		}
		activas = append(activas, relacion)
	}
	return activas, nil
}

func (s *DocumentoInformativoService) relacionDocumentoActivo(
	ctx context.Context,
	solicitudID, documentoID, tipoDocumentoCotizacionesID int,
) (relacionDocumentoInformativoCRUD, error) {
	if err := validarTipoDocumentoCotizaciones(tipoDocumentoCotizacionesID); err != nil {
		return relacionDocumentoInformativoCRUD{}, err
	}
	if documentoID <= 0 {
		return relacionDocumentoInformativoCRUD{}, errorDocumentoInformativo(
			http.StatusBadRequest, msgDocumentoInformativoInvalido, nil)
	}
	relaciones, err := s.relacionesActivas(ctx, solicitudID)
	if err != nil {
		return relacionDocumentoInformativoCRUD{}, err
	}
	var encontrada *relacionDocumentoInformativoCRUD
	for indice := range relaciones {
		if !esDocumentoInformativo(relaciones[indice], tipoDocumentoCotizacionesID) ||
			relaciones[indice].DocumentoId.Id != documentoID {
			continue
		}
		if encontrada != nil {
			return relacionDocumentoInformativoCRUD{}, errorDocumentoInformativo(
				http.StatusConflict, msgConsultarDocumentoInfo,
				fmt.Errorf("la solicitud tiene asociaciones duplicadas para el documento %d", documentoID))
		}
		encontrada = &relaciones[indice]
	}
	if encontrada == nil {
		return relacionDocumentoInformativoCRUD{}, errorDocumentoInformativo(
			http.StatusNotFound, msgConsultarDocumentoInfo, nil)
	}
	return *encontrada, nil
}

func esDocumentoInformativo(
	relacion relacionDocumentoInformativoCRUD,
	tipoDocumentoCotizacionesID int,
) bool {
	return relacion.DocumentoId != nil && relacion.DocumentoId.Activo &&
		relacion.DocumentoId.TipoDocumento == tipoDocumentoCotizacionesID
}

func validarTipoDocumentoCotizaciones(id int) error {
	if id <= 0 {
		return errorDocumentoInformativo(http.StatusBadRequest,
			"El identificador del tipo documental debe ser un entero positivo", nil)
	}
	return nil
}

func proyectarDocumentoInformativo(
	relacion relacionDocumentoInformativoCRUD,
) (models.DocumentoInformativo, error) {
	nombre, err := nombreDocumento(relacion)
	if err != nil {
		return models.DocumentoInformativo{}, err
	}
	resultado := models.DocumentoInformativo{
		Id:     relacion.DocumentoId.Id,
		Nombre: nombre,
	}
	if !relacion.FechaCreacion.IsZero() {
		resultado.FechaCreacion = relacion.FechaCreacion.Format(time.RFC3339)
	}
	return resultado, nil
}

func nombreDocumento(relacion relacionDocumentoInformativoCRUD) (string, error) {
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

func mimeTypeDocumento(nombre string) string {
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

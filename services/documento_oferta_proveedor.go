package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	msgDocumentosOfertaNoConfigurado      = "El servicio de documentos de la oferta no está configurado"
	msgConsultarDocumentosOferta          = "No fue posible consultar los documentos de la oferta"
	msgDocumentoOfertaNoExiste            = "El documento de la oferta no existe"
	msgProveedorOfertaNoAutorizado        = "El proveedor autenticado no está autorizado para consultar esta oferta"
	msgCotizacionIDInvalido               = "El identificador de la cotización debe ser un entero positivo"
	msgDocumentoCotizacionIDInvalido      = "El identificador del documento de la cotización debe ser un entero positivo"
	msgDocumentoRequeridoOfertaInvalido   = "El identificador del documento requerido debe ser un entero positivo"
	msgArchivoOfertaInvalido              = "El archivo de la oferta no es válido"
	msgGestorOfertaNoConfigurado          = "No está disponible la carga de documentos de la oferta"
	msgEstadoSolicitudNoAdmiteDocumentos  = "El estado actual de la solicitud no permite recibir documentos de oferta"
	msgPlazoOfertaVencido                 = "El plazo de respuesta de la solicitud ha vencido"
	msgPlazoOfertaNoVerificable           = "No es posible verificar que el plazo de respuesta siga vigente; la carga documental está bloqueada"
	msgEstadoSolicitudNoVerificable       = "No es posible verificar el estado de la solicitud; la carga documental está bloqueada"
	msgClasificacionDocumentoIncompatible = "La clasificación del requisito no coincide con su obligatoriedad"
)

// DocumentoOfertaProveedorConfig reúne los grupos de roles y la configuración
// del estado de solicitud.
type DocumentoOfertaProveedorConfig struct {
	Roles                        map[GrupoRol][]string
	TipoParametroEstadoSolicitud string
	Ahora                        func() time.Time
}

// DocumentoOfertaProveedorService consulta documentos y valida la autorización
// funcional antes de iniciar una carga asociada a una oferta.
type DocumentoOfertaProveedorService struct {
	config     DocumentoOfertaProveedorConfig
	parametros ResolvedorParametros
	sesion     ResolvedorSesion
	gestion    *GestionDocumentalService
}

// NewDocumentoOfertaProveedorService crea el servicio documental de ofertas.
func NewDocumentoOfertaProveedorService(
	config DocumentoOfertaProveedorConfig,
	parametros ResolvedorParametros,
	sesion ResolvedorSesion,
) *DocumentoOfertaProveedorService {
	return &DocumentoOfertaProveedorService{
		config:     config,
		parametros: parametros,
		sesion:     sesion,
		gestion:    NewGestionDocumentalService(),
	}
}

type proveedorDocumentoOfertaCRUD struct {
	Id        int  `json:"Id"`
	TerceroId *int `json:"TerceroId"`
	Activo    bool `json:"Activo"`
}

type relacionDocumentoOfertaCRUD struct {
	Id                   int       `json:"Id"`
	CotizacionId         *idCRUD   `json:"CotizacionId"`
	DocumentoRequeridoId *idCRUD   `json:"DocumentoRequeridoId"`
	DocumentoId          *idCRUD   `json:"DocumentoId"`
	Activo               bool      `json:"Activo"`
	FechaCreacion        time.Time `json:"FechaCreacion"`
}

// DocumentoOfertaProveedorError conserva el estado parcial de una carga
// distribuida para que el controller pueda informar el fallo externo o el
// resultado desconocido sin anunciar éxito.
type DocumentoOfertaProveedorError struct {
	StatusCode       int
	Message          string
	Cause            error
	ResultadoParcial bool
	Etapa            string
	EstadoGestor     string
	EstadoReferencia string
	EstadoAsociacion string
	DocumentoId      int
}

func (e *DocumentoOfertaProveedorError) Error() string { return e.Message }
func (e *DocumentoOfertaProveedorError) Unwrap() error { return e.Cause }

func errorDocumentoOferta(
	status int,
	message string,
	cause error,
) *DocumentoOfertaProveedorError {
	return &DocumentoOfertaProveedorError{
		StatusCode: status,
		Message:    message,
		Cause:      cause,
	}
}

func errorParcialDocumentoOferta(
	etapa, estadoGestor, estadoReferencia, estadoAsociacion string,
	documentoID int,
	cause error,
) *DocumentoOfertaProveedorError {
	mensaje := "La carga documental no se completó."
	switch etapa {
	case "carga_gestor":
		if estadoGestor == "fallida" {
			mensaje = "Gestor rechazó el archivo y no se creó una referencia en Cotizaciones."
		} else {
			mensaje = "No se pudo confirmar si Gestor almacenó el archivo."
		}
	case "referencia_cotizaciones":
		if estadoReferencia == "fallida" {
			mensaje = "Gestor almacenó el archivo, pero Cotizaciones rechazó la referencia; el archivo puede quedar huérfano."
		} else {
			mensaje = "Gestor almacenó el archivo, pero no se confirmó la referencia en Cotizaciones."
		}
	case "asociacion_cotizacion":
		if estadoAsociacion == "fallida" {
			mensaje = "El archivo y su referencia están confirmados, pero Cotizaciones rechazó la asociación al requisito."
		} else {
			mensaje = "El archivo y su referencia están confirmados, pero no se pudo confirmar la asociación al requisito."
		}
	}
	return &DocumentoOfertaProveedorError{
		StatusCode:       http.StatusBadGateway,
		Message:          mensaje,
		Cause:            cause,
		ResultadoParcial: true,
		Etapa:            etapa,
		EstadoGestor:     estadoGestor,
		EstadoReferencia: estadoReferencia,
		EstadoAsociacion: estadoAsociacion,
		DocumentoId:      documentoID,
	}
}

// Listar devuelve los documentos activos de la cotización del proveedor
// autenticado.
func (s *DocumentoOfertaProveedorService) Listar(
	ctx context.Context,
	solicitudID, proveedorID, cotizacionID int,
) ([]models.DocumentoOfertaProveedor, error) {
	if err := s.validarAcceso(ctx, solicitudID, proveedorID, cotizacionID); err != nil {
		return nil, err
	}
	return s.listarDocumentos(ctx, solicitudID, cotizacionID)
}

// Contenido recupera un documento solo si su asociación activa pertenece a la
// cotización autorizada.
func (s *DocumentoOfertaProveedorService) Contenido(
	ctx context.Context,
	solicitudID, proveedorID, cotizacionID, documentoCotizacionID int,
) (models.ArchivoOfertaProveedor, error) {
	if documentoCotizacionID <= 0 {
		return models.ArchivoOfertaProveedor{}, errorSolicitud(
			http.StatusBadRequest, msgDocumentoCotizacionIDInvalido, nil)
	}
	if err := s.validarAcceso(ctx, solicitudID, proveedorID, cotizacionID); err != nil {
		return models.ArchivoOfertaProveedor{}, err
	}
	documentos, err := s.listarDocumentos(ctx, solicitudID, cotizacionID)
	if err != nil {
		return models.ArchivoOfertaProveedor{}, err
	}
	for _, documento := range documentos {
		if documento.DocumentoCotizacionId != documentoCotizacionID {
			continue
		}
		var respuesta respuestaCRUDGestionDocumental[documentoGestionDocumentalCRUD]
		ok, _, err := GetOneCotizaciones(
			ctx, fmt.Sprintf("%s/%d", endpointDocumentoCotizaciones, documento.DocumentoId), &respuesta)
		if !ok || respuesta.Success == nil || !*respuesta.Success ||
			respuesta.Data == nil || respuesta.Data.Id != documento.DocumentoId ||
			!respuesta.Data.Activo || strings.TrimSpace(respuesta.Data.Enlace) == "" {
			return models.ArchivoOfertaProveedor{}, errorSolicitud(
				http.StatusBadGateway, msgConsultarDocumentosOferta, err)
		}
		contenido, err := s.gestion.ObtenerContenido(ctx, respuesta.Data.Enlace)
		if err != nil {
			status := http.StatusBadGateway
			var gestionErr *GestionDocumentalError
			if errors.As(err, &gestionErr) {
				status = gestionErr.StatusCode
			}
			return models.ArchivoOfertaProveedor{}, errorSolicitud(
				status, msgConsultarDocumentosOferta, err)
		}
		return models.ArchivoOfertaProveedor{
			Nombre:   documento.Nombre,
			MimeType: documento.MimeType,
			File:     contenido,
		}, nil
	}
	return models.ArchivoOfertaProveedor{}, errorSolicitud(
		http.StatusNotFound, msgDocumentoOfertaNoExiste, nil)
}

// Cargar valida la pertenencia, el estado y el plazo antes de iniciar escrituras
// documentales externas.
func (s *DocumentoOfertaProveedorService) Cargar(
	ctx context.Context,
	solicitudID, proveedorID, cotizacionID int,
	entrada models.DocumentoOfertaProveedorEntrada,
) (models.DocumentoOfertaProveedor, error) {
	if err := s.validarAcceso(ctx, solicitudID, proveedorID, cotizacionID); err != nil {
		return models.DocumentoOfertaProveedor{}, err
	}
	if err := s.validarAutorizacionFuncional(ctx, solicitudID); err != nil {
		return models.DocumentoOfertaProveedor{}, err
	}
	archivo, err := validarEntradaDocumentoOferta(entrada)
	if err != nil {
		return models.DocumentoOfertaProveedor{}, err
	}

	requerido, err := consultarDocumentoActivo(ctx, solicitudID, entrada.DocumentoRequeridoId)
	if err != nil {
		var requeridoErr *DocumentoRequeridoError
		if errors.As(err, &requeridoErr) &&
			requeridoErr.StatusCode == http.StatusNotFound {
			return models.DocumentoOfertaProveedor{}, errorSolicitud(
				http.StatusNotFound,
				"El documento requerido no pertenece a la solicitud",
				nil,
			)
		}
		return models.DocumentoOfertaProveedor{}, errorSolicitud(
			http.StatusBadGateway, msgConsultarDocumentosOferta, err)
	}
	codigoTipo := "DOC_REQ"
	if !requerido.Obligatorio {
		codigoTipo = "DOC_COMP"
	}
	tipoID, err := s.parametros.ResolverPorCodigoEnArea(
		ctx, "TIP_DOC_COT", codigoTipo, "COTIZACIONES")
	if err != nil || tipoID <= 0 {
		return models.DocumentoOfertaProveedor{}, errorSolicitud(
			http.StatusBadGateway, msgConsultarDocumentosOferta, err)
	}
	if requerido.TipoDocumentoId != tipoID {
		return models.DocumentoOfertaProveedor{}, errorSolicitud(
			http.StatusUnprocessableEntity, msgClasificacionDocumentoIncompatible, nil)
	}

	filtros := url.Values{
		"query": {fmt.Sprintf(
			"CotizacionId.Id:%d,DocumentoRequeridoId.Id:%d,Activo:true",
			cotizacionID, requerido.Id)},
		"limit": {"2"},
	}
	activas, err := listarCRUD[relacionDocumentoOfertaCRUD](
		ctx, endpointDocumentoOferta, filtros)
	if err != nil {
		return models.DocumentoOfertaProveedor{}, err
	}
	if len(activas) > 0 {
		return models.DocumentoOfertaProveedor{}, errorSolicitud(
			http.StatusConflict, msgConsultarDocumentosOferta,
			fmt.Errorf("la cotización %d ya tiene una asociación activa para el requisito %d",
				cotizacionID, requerido.Id))
	}

	enlace, err := s.gestion.CargarEnGestor(
		ctx, archivo, "Documentación de oferta de cotización",
		map[string]string{
			"dato_a": strconv.Itoa(cotizacionID),
			"dato_b": strconv.Itoa(requerido.Id),
		})
	if err != nil {
		estadoGestor := "desconocida"
		var gestionErr *GestionDocumentalError
		if errors.As(err, &gestionErr) {
			if !gestionErr.ResultadoParcial {
				return models.DocumentoOfertaProveedor{}, errorDocumentoOferta(
					gestionErr.StatusCode, msgGestorOfertaNoConfigurado, err)
			}
			if gestionErr.EstadoGestor != "" {
				estadoGestor = gestionErr.EstadoGestor
				if estadoGestor == "desconocido" {
					estadoGestor = "desconocida"
				}
			}
		}
		return models.DocumentoOfertaProveedor{}, errorParcialDocumentoOferta(
			"carga_gestor", estadoGestor, "no_creada", "no_creada", 0, err)
	}
	documento, status, err := s.gestion.CrearReferencia(
		ctx, tipoID, archivo.Nombre, enlace)
	if err != nil {
		estadoReferencia := estadoEscrituraCRUD(status, err, nil)
		var gestionErr *GestionDocumentalError
		if errors.As(err, &gestionErr) && gestionErr.EstadoOperacion != "" {
			estadoReferencia = gestionErr.EstadoOperacion
		}
		return models.DocumentoOfertaProveedor{}, errorParcialDocumentoOferta(
			"referencia_cotizaciones", "confirmada",
			estadoReferencia, "no_creada", 0, err)
	}

	payload := map[string]any{
		"CotizacionId":         map[string]int{"Id": cotizacionID},
		"DocumentoRequeridoId": map[string]int{"Id": requerido.Id},
		"DocumentoId":          map[string]int{"Id": documento.Id},
	}
	activasAntesDeCrear, err := listarCRUD[relacionDocumentoOfertaCRUD](
		ctx, endpointDocumentoOferta, filtros)
	if err != nil {
		return models.DocumentoOfertaProveedor{}, errorParcialDocumentoOferta(
			"asociacion_cotizacion", "confirmada", "confirmada", "desconocida", documento.Id, err)
	}
	if len(activasAntesDeCrear) > 0 {
		return models.DocumentoOfertaProveedor{}, errorParcialDocumentoOferta(
			"asociacion_cotizacion", "confirmada", "confirmada", "fallida",
			documento.Id,
			fmt.Errorf("ya existe una asociación activa para el requisito; el documento nuevo no se asoció"))
	}
	var respuesta respuestaCRUDGestionDocumental[relacionDocumentoOfertaCRUD]
	ok, status, err := PostCotizaciones(ctx, endpointDocumentoOferta, payload, &respuesta)
	if !ok || respuesta.Success == nil || !*respuesta.Success ||
		respuesta.Data == nil || respuesta.Data.Id <= 0 ||
		respuesta.Data.CotizacionId == nil || respuesta.Data.CotizacionId.Id != cotizacionID ||
		respuesta.Data.DocumentoRequeridoId == nil ||
		respuesta.Data.DocumentoRequeridoId.Id != requerido.Id ||
		respuesta.Data.DocumentoId == nil || respuesta.Data.DocumentoId.Id != documento.Id ||
		!respuesta.Data.Activo {
		estadoAsociacion := estadoEscrituraCRUD(status, err, respuesta.Success)
		return models.DocumentoOfertaProveedor{}, errorParcialDocumentoOferta(
			"asociacion_cotizacion", "confirmada", "confirmada",
			estadoAsociacion, documento.Id, err)
	}
	var confirmada respuestaCRUDGestionDocumental[relacionDocumentoOfertaCRUD]
	ok, _, err = GetOneCotizaciones(
		ctx, fmt.Sprintf("%s/%d", endpointDocumentoOferta, respuesta.Data.Id), &confirmada)
	if !ok || confirmada.Success == nil || !*confirmada.Success ||
		confirmada.Data == nil || confirmada.Data.Id != respuesta.Data.Id ||
		!confirmada.Data.Activo ||
		confirmada.Data.CotizacionId == nil ||
		confirmada.Data.CotizacionId.Id != cotizacionID ||
		confirmada.Data.DocumentoRequeridoId == nil ||
		confirmada.Data.DocumentoRequeridoId.Id != requerido.Id ||
		confirmada.Data.DocumentoId == nil ||
		confirmada.Data.DocumentoId.Id != documento.Id {
		return models.DocumentoOfertaProveedor{}, errorParcialDocumentoOferta(
			"asociacion_cotizacion", "confirmada", "confirmada", "desconocida", documento.Id, err)
	}

	nombrePersistido := archivo.Nombre
	if documento.Nombre != nil && strings.TrimSpace(*documento.Nombre) != "" {
		nombrePersistido = *documento.Nombre
	}
	fechaCreacion := ""
	if !confirmada.Data.FechaCreacion.IsZero() {
		fechaCreacion = confirmada.Data.FechaCreacion.Format(time.RFC3339)
	}
	return models.DocumentoOfertaProveedor{
		DocumentoCotizacionId: confirmada.Data.Id,
		DocumentoId:           documento.Id,
		DocumentoRequeridoId:  requerido.Id,
		TipoDocumentoCodigo:   codigoTipo,
		Nombre:                nombrePersistido,
		MimeType:              mimeTypeGestionDocumental(archivo.Nombre),
		FechaCreacion:         fechaCreacion,
	}, nil
}

func (s *DocumentoOfertaProveedorService) validarAutorizacionFuncional(
	ctx context.Context,
	solicitudID int,
) error {
	if strings.TrimSpace(s.config.TipoParametroEstadoSolicitud) == "" {
		return errorSolicitud(http.StatusInternalServerError,
			msgEstadoSolicitudNoVerificable, errors.New("falta configurar el tipo de estado de solicitud"))
	}
	cabecera, err := consultarCabeceraOferta(ctx, solicitudID)
	if err != nil {
		return err
	}
	estados, err := resolverEstadosSolicitud(
		ctx, s.parametros, s.config.TipoParametroEstadoSolicitud)
	if err != nil {
		return err
	}
	codigo, encontrado := codigoDeEstado(estados, cabecera.EstadoId)
	if !encontrado || !estadoPermiteRespuestaProveedor(codigo) {
		return errorSolicitud(http.StatusForbidden, msgEstadoSolicitudNoAdmiteDocumentos, nil)
	}
	vigente, verificable := fechaCierreOfertaVigente(cabecera.FechaCierre, s.ahora())
	if !verificable {
		return errorSolicitud(http.StatusServiceUnavailable,
			msgPlazoOfertaNoVerificable, errors.New("FechaCierre no está disponible o no es válida"))
	}
	if !vigente {
		return errorSolicitud(http.StatusForbidden, msgPlazoOfertaVencido, nil)
	}

	// Este endpoint solo adjunta documentos a una cotización persistida. La
	// regla de adenda gobierna la actualización de la respuesta y no constituye
	// una condición documental adicional en los contratos disponibles.
	return nil
}

func estadoPermiteRespuestaProveedor(codigo string) bool {
	switch codigo {
	case EstadoEnviada, EstadoModificandoSolicitud,
		EstadoModificacionRechazada, EstadoEnviadaModificada:
		return true
	default:
		return false
	}
}

func fechaCierreOfertaVigente(fechaCierre *string, ahora time.Time) (bool, bool) {
	if fechaCierre == nil {
		return false, false
	}
	valor := strings.TrimSpace(*fechaCierre)
	dia, err := time.ParseInLocation("2006-01-02", valor, zonaColombia)
	if err != nil || dia.Format("2006-01-02") != valor {
		return false, false
	}
	return ahora.Before(dia.AddDate(0, 0, 1)), true
}

func (s *DocumentoOfertaProveedorService) ahora() time.Time {
	if s.config.Ahora != nil {
		return s.config.Ahora()
	}
	return time.Now()
}

// validarEntradaDocumentoOferta prepara la validación independiente de la
// autorización y persistencia que requerirá la futura carga.
func validarEntradaDocumentoOferta(
	entrada models.DocumentoOfertaProveedorEntrada,
) (models.GestionDocumentalEntrada, error) {
	if entrada.DocumentoRequeridoId <= 0 {
		return models.GestionDocumentalEntrada{}, errorSolicitud(
			http.StatusBadRequest, msgDocumentoRequeridoOfertaInvalido, nil)
	}
	archivo := models.GestionDocumentalEntrada{
		Nombre:   entrada.Nombre,
		MimeType: entrada.MimeType,
		File:     entrada.File,
	}
	if _, err := validarArchivoGestionDocumental(archivo); err != nil {
		return models.GestionDocumentalEntrada{}, errorSolicitud(
			http.StatusBadRequest, msgArchivoOfertaInvalido, err)
	}
	return archivo, nil
}

func (s *DocumentoOfertaProveedorService) validarAcceso(
	ctx context.Context,
	solicitudID, proveedorID, cotizacionID int,
) error {
	switch {
	case solicitudID <= 0:
		return errorSolicitud(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	case proveedorID <= 0:
		return errorSolicitud(http.StatusBadRequest, msgProveedorIDInvalido, nil)
	case cotizacionID <= 0:
		return errorSolicitud(http.StatusBadRequest, msgCotizacionIDInvalido, nil)
	case s.parametros == nil || s.sesion == nil:
		return errorSolicitud(http.StatusInternalServerError,
			msgDocumentosOfertaNoConfigurado, nil)
	}
	sesion, err := s.sesion.Resolver(ctx)
	if err != nil {
		return err
	}
	if sesion.TerceroId <= 0 ||
		!rolEnGrupos(s.config.Roles, sesion.Roles, []GrupoRol{GrupoProveedor}) {
		return errorSolicitud(http.StatusForbidden, msgProveedorOfertaNoAutorizado, nil)
	}
	proveedorAutenticado, err := proveedorPorTercero(ctx, sesion.TerceroId)
	if err != nil {
		return err
	}
	if proveedorAutenticado != proveedorID {
		return errorSolicitud(http.StatusForbidden, msgProveedorOfertaNoAutorizado, nil)
	}
	if err := verificarMaestroActivo(ctx, solicitudID); err != nil {
		return err
	}
	invitacion, err := consultarInvitacionProveedor(ctx, solicitudID, proveedorAutenticado)
	if err != nil {
		return err
	}
	filtros := url.Values{
		"query": {fmt.Sprintf(
			"Id:%d,RelSolicitudCotizacionProveedorId.Id:%d,Activo:true",
			cotizacionID, invitacion.Id)},
		"limit": {"2"},
	}
	cotizaciones, err := listarCRUD[ofertaCRUD](ctx, endpointOferta, filtros)
	if err != nil {
		return err
	}
	encontradas := 0
	for _, cotizacion := range cotizaciones {
		if cotizacion.Id == cotizacionID && cotizacion.Activo &&
			cotizacion.RelSolicitudCotizacionProveedorId != nil &&
			cotizacion.RelSolicitudCotizacionProveedorId.Id == invitacion.Id {
			encontradas++
		}
	}
	switch encontradas {
	case 0:
		return errorSolicitud(http.StatusNotFound, msgProveedorSinOferta, nil)
	case 1:
		return nil
	default:
		return errorSolicitud(http.StatusConflict, msgConsultarDocumentosOferta,
			fmt.Errorf("la cotización %d se devolvió más de una vez", cotizacionID))
	}
}

func proveedorPorTercero(ctx context.Context, terceroID int) (int, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("TerceroId:%d,Activo:true", terceroID)},
		"limit": {"2"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllProveedores(ctx, endpointProveedorIdentidad, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return 0, errorSolicitud(http.StatusForbidden, msgProveedorOfertaNoAutorizado, nil)
		}
		return 0, errorSolicitud(http.StatusBadGateway, msgProveedorOfertaNoAutorizado, err)
	}
	proveedores, err := decodeAPIList[proveedorDocumentoOfertaCRUD](raw)
	if err != nil {
		return 0, errorSolicitud(http.StatusBadGateway, msgProveedorOfertaNoAutorizado, err)
	}
	if len(proveedores) != 1 || proveedores[0].Id <= 0 || !proveedores[0].Activo ||
		proveedores[0].TerceroId == nil || *proveedores[0].TerceroId != terceroID {
		return 0, errorSolicitud(http.StatusForbidden, msgProveedorOfertaNoAutorizado, nil)
	}
	return proveedores[0].Id, nil
}

func (s *DocumentoOfertaProveedorService) listarDocumentos(
	ctx context.Context,
	solicitudID, cotizacionID int,
) ([]models.DocumentoOfertaProveedor, error) {
	filtros := url.Values{
		"query":  {fmt.Sprintf("CotizacionId.Id:%d,Activo:true", cotizacionID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	}
	documentosCRUD, err := listarCRUD[documentoOfertaCRUD](ctx, endpointDocumentoOferta, filtros)
	if err != nil {
		return nil, err
	}
	documentos := make([]models.DocumentoOfertaProveedor, 0, len(documentosCRUD))
	requisitosVistos := make(map[int]struct{}, len(documentosCRUD))
	for _, relacion := range documentosCRUD {
		if !relacion.Activo {
			continue
		}
		if relacion.Id <= 0 || relacion.CotizacionId == nil ||
			relacion.CotizacionId.Id != cotizacionID ||
			relacion.DocumentoRequeridoId == nil || relacion.DocumentoRequeridoId.Id <= 0 ||
			relacion.DocumentoId == nil || relacion.DocumentoId.Id <= 0 {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDocumentosOferta,
				fmt.Errorf("cotizaciones_crud devolvió una asociación documental incompleta"))
		}
		requeridoID := relacion.DocumentoRequeridoId.Id
		if _, repetido := requisitosVistos[requeridoID]; repetido {
			return nil, errorSolicitud(http.StatusConflict, msgConsultarDocumentosOferta,
				fmt.Errorf("la cotización %d tiene más de un documento activo para el requisito %d",
					cotizacionID, requeridoID))
		}
		requisitosVistos[requeridoID] = struct{}{}

		requerido, err := consultarDocumentoActivo(ctx, solicitudID, requeridoID)
		if err != nil {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDocumentosOferta, err)
		}
		codigoTipo := "DOC_REQ"
		if !requerido.Obligatorio {
			codigoTipo = "DOC_COMP"
		}
		if s.parametros == nil {
			return nil, errorSolicitud(http.StatusInternalServerError,
				msgDocumentosOfertaNoConfigurado, nil)
		}
		tipoID, err := s.parametros.ResolverPorCodigoEnArea(
			ctx, "TIP_DOC_COT", codigoTipo, "COTIZACIONES")
		if err != nil {
			status := http.StatusBadGateway
			if errors.Is(err, errParametroNoEncontrado) ||
				errors.Is(err, errParametroCatalogoAmbiguo) {
				status = http.StatusInternalServerError
			}
			return nil, errorSolicitud(status, msgConsultarDocumentosOferta, err)
		}
		if tipoID <= 0 || requerido.TipoDocumentoId != tipoID {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDocumentosOferta,
				fmt.Errorf("el requisito %d no coincide con %s", requeridoID, codigoTipo))
		}
		var respuesta respuestaCRUDGestionDocumental[documentoGestionDocumentalCRUD]
		ok, _, err := GetOneCotizaciones(
			ctx, fmt.Sprintf("%s/%d", endpointDocumentoCotizaciones, relacion.DocumentoId.Id),
			&respuesta)
		if !ok || respuesta.Success == nil || !*respuesta.Success ||
			respuesta.Data == nil || respuesta.Data.Id != relacion.DocumentoId.Id ||
			!respuesta.Data.Activo || respuesta.Data.TipoDocumento != tipoID ||
			strings.TrimSpace(respuesta.Data.Enlace) == "" {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDocumentosOferta, err)
		}
		nombre := nombreOriginalNoDisponible
		if respuesta.Data.Nombre != nil && strings.TrimSpace(*respuesta.Data.Nombre) != "" {
			nombre = *respuesta.Data.Nombre
		}
		documentos = append(documentos, models.DocumentoOfertaProveedor{
			DocumentoCotizacionId: relacion.Id,
			DocumentoId:           respuesta.Data.Id,
			DocumentoRequeridoId:  requeridoID,
			TipoDocumentoCodigo:   codigoTipo,
			Nombre:                nombre,
			MimeType:              mimeTypeGestionDocumental(nombre),
			FechaCreacion:         relacion.FechaCreacion,
		})
	}
	sort.SliceStable(documentos, func(i, j int) bool {
		if documentos[i].DocumentoRequeridoId != documentos[j].DocumentoRequeridoId {
			return documentos[i].DocumentoRequeridoId < documentos[j].DocumentoRequeridoId
		}
		return documentos[i].DocumentoCotizacionId < documentos[j].DocumentoCotizacionId
	})
	return documentos, nil
}

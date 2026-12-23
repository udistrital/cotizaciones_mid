package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/beego/beego/v2/core/logs"
	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

const (
	// El 208 pertenece al catálogo del Gestor, no a TIP_DOC_COT. Se conserva
	// por el contrato externo vigente de la carga informativa.
	tipoDocumentoGestorDocumental = 208
)

const (
	msgSolicitudInformativaInvalida  = "El identificador de la solicitud debe ser un entero positivo"
	msgSolicitudInformativaNoExiste  = "La solicitud de cotización no existe o está inactiva"
	msgEstadoSolicitudNoConfigurado  = "El estado editable de la solicitud no está configurado correctamente"
	msgDocumentoInformativoInvalido  = "El documento informativo no es válido"
	msgTipoDocumentoInformativo      = "El identificador del tipo documental no corresponde a DOC_INFOR"
	msgCatalogoDocumentoInformativo  = "No fue posible validar DOC_INFOR en el catálogo de Cotizaciones"
	msgConsultarDocumentosInfo       = "No fue posible consultar los documentos informativos de la solicitud"
	msgConsultarDocumentoInfo        = "No fue posible recuperar el documento informativo"
	msgRetirarDocumentoInfo          = "No fue posible retirar la asociación del documento informativo"
	msgGestorDocumentalNoConfigurado = "El gestor documental no está configurado correctamente"
	msgAsociacionInformativaFallida  = "El archivo se cargó en el gestor documental, pero no se pudo confirmar su referencia o asociación con la solicitud. Puede haber quedado sin vínculo; no se reintentó ni eliminó automáticamente."
	msgCargaGestorNoConfirmada       = "No fue posible confirmar la respuesta del gestor documental. El archivo pudo haberse recibido; no se reintentó ni eliminó automáticamente."
)

// DocumentoInformativoError conserva el mensaje funcional y, si hubo escrituras
// anteriores, informa al MF de la etapa que no se pudo confirmar.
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
	errorGestion := errorParcialGestionDocumental(
		etapa, estadoGestor, estadoReferencia, estadoAsociacion, causa)
	return &DocumentoInformativoError{
		StatusCode:       errorGestion.StatusCode,
		Message:          msgAsociacionInformativaFallida,
		Cause:            errorGestion.Cause,
		ResultadoParcial: errorGestion.ResultadoParcial,
		Etapa:            errorGestion.Etapa,
		EstadoGestor:     errorGestion.EstadoGestor,
		EstadoReferencia: errorGestion.EstadoReferencia,
		EstadoAsociacion: errorGestion.EstadoAsociacion,
	}
}

// DocumentoInformativoService integra el gestor documental con las entidades
// documento y rel_mst_solicitud_cotizacion_documento del CRUD de Cotizaciones.
type DocumentoInformativoService struct {
	resolvedor       ResolvedorTipoDocumentoInformativo
	configEstado     SolicitudEditabilidadConfig
	parametrosEstado ResolvedorEstadoSolicitud
	gestion          *GestionDocumentalService
}

// ResolvedorTipoDocumentoInformativo verifica el tipo documental contra el
// catálogo autoritativo y su área.
type ResolvedorTipoDocumentoInformativo interface {
	ResolverPorCodigoEnArea(ctx context.Context, tipo, codigo, area string) (int, error)
}

// NewDocumentoInformativoService crea el servicio de documentación informativa.
func NewDocumentoInformativoService(
	resolvedor ResolvedorTipoDocumentoInformativo,
	configEstado SolicitudEditabilidadConfig,
	parametrosEstado ResolvedorEstadoSolicitud,
) *DocumentoInformativoService {
	return &DocumentoInformativoService{
		resolvedor:       resolvedor,
		configEstado:     configEstado,
		parametrosEstado: parametrosEstado,
		gestion:          NewGestionDocumentalService(),
	}
}

type solicitudInformativaCRUD = solicitudGestionDocumentalCRUD
type documentoInformativoCRUD = documentoGestionDocumentalCRUD
type relacionDocumentoInformativoCRUD = relacionSolicitudDocumentoCRUD

// Listar devuelve los documentos informativos activos vinculados a la solicitud.
func (s *DocumentoInformativoService) Listar(
	ctx context.Context,
	solicitudID, tipoDocumentoCotizacionesID int,
) ([]models.DocumentoInformativo, error) {
	if err := s.validarTipoDocumentoInformativo(ctx, tipoDocumentoCotizacionesID); err != nil {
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
	if entrada.OperacionID == "" {
		var err error
		entrada.OperacionID, err = utils.NuevoIDOperacionDocumental()
		if err != nil {
			return models.DocumentoInformativo{}, errorDocumentoInformativo(
				http.StatusInternalServerError, "No fue posible identificar la operación documental", err)
		}
	}
	if !utils.EsIDOperacionDocumental(entrada.OperacionID) {
		return models.DocumentoInformativo{}, errorDocumentoInformativo(
			http.StatusBadRequest, "El identificador de operación documental no es válido", nil)
	}
	registrarOperacionDocumental(entrada.OperacionID, solicitudID, "validacion", "iniciada", "", 0, 0)
	if solicitudID <= 0 {
		registrarOperacionDocumental(entrada.OperacionID, solicitudID, "validacion", "fallida", "", 0, 0)
		return models.DocumentoInformativo{}, errorDocumentoInformativo(
			http.StatusBadRequest, msgSolicitudInformativaInvalida, nil)
	}
	if err := s.validarTipoDocumentoInformativo(ctx, tipoDocumentoCotizacionesID); err != nil {
		registrarOperacionDocumental(entrada.OperacionID, solicitudID, "validacion", "fallida", "", 0, 0)
		return models.DocumentoInformativo{}, err
	}
	if _, err := validarArchivoGestionDocumental(entrada); err != nil {
		registrarOperacionDocumental(entrada.OperacionID, solicitudID, "validacion", "fallida", "", 0, 0)
		return models.DocumentoInformativo{}, errorDocumentoInformativo(
			http.StatusBadRequest, msgDocumentoInformativoInvalido, err)
	}
	// La comprobación y las escrituras externas posteriores no son atómicas:
	// el estado podría cambiar después de validarse y antes de cargar el archivo.
	if err := s.validarSolicitudEditable(ctx, solicitudID); err != nil {
		registrarOperacionDocumental(entrada.OperacionID, solicitudID, "validacion", "fallida", "", 0, 0)
		return models.DocumentoInformativo{}, err
	}

	registrarOperacionDocumental(entrada.OperacionID, solicitudID, "carga_gestor", "iniciada", "", 0, 0)
	enlaceGestor, err := s.gestion.CargarEnGestor(
		ctx,
		tipoDocumentoGestorDocumental,
		entrada,
		"Documentación informativa de solicitud de cotización",
		map[string]string{"dato_a": entrada.OperacionID, "dato_b": strconv.Itoa(solicitudID)},
	)
	if err != nil {
		errorCarga := errorCargaGestorInformativo(err)
		estado := "fallida"
		if errorCarga.ResultadoParcial {
			estado = "desconocido"
		}
		registrarOperacionDocumental(entrada.OperacionID, solicitudID, "carga_gestor", estado, "", 0, 0)
		return models.DocumentoInformativo{}, errorCarga
	}

	registrarOperacionDocumental(entrada.OperacionID, solicitudID, "carga_gestor", "confirmada", enlaceGestor, 0, 0)
	nombre := entrada.Nombre
	registrarOperacionDocumental(entrada.OperacionID, solicitudID, "referencia_cotizaciones", "iniciada", enlaceGestor, 0, 0)
	documento, _, err := s.gestion.CrearReferencia(
		ctx, tipoDocumentoCotizacionesID, nombre, enlaceGestor)
	if err != nil {
		registrarOperacionDocumental(entrada.OperacionID, solicitudID, "referencia_cotizaciones", "desconocida", enlaceGestor, 0, 0)
		return models.DocumentoInformativo{}, errorParcialDocumentoInformativo(
			"referencia_cotizaciones", "confirmada", "desconocida", "no_creada", err)
	}
	registrarOperacionDocumental(entrada.OperacionID, solicitudID, "referencia_cotizaciones", "confirmada", enlaceGestor, documento.Id, 0)
	registrarOperacionDocumental(entrada.OperacionID, solicitudID, "asociacion_solicitud", "iniciada", enlaceGestor, documento.Id, 0)
	relacion, _, err := s.gestion.AsociarDocumento(ctx, solicitudID, documento.Id)
	if err != nil {
		registrarOperacionDocumental(entrada.OperacionID, solicitudID, "asociacion_solicitud", "desconocida", enlaceGestor, documento.Id, 0)
		return models.DocumentoInformativo{}, errorParcialDocumentoInformativo(
			"asociacion_solicitud", "confirmada", "confirmada", "desconocida", err)
	}
	registrarOperacionDocumental(entrada.OperacionID, solicitudID, "asociacion_solicitud", "confirmada", enlaceGestor, documento.Id, relacion.Id)

	resultado := models.DocumentoInformativo{
		Id:     documento.Id,
		Nombre: nombre,
	}
	if !relacion.FechaCreacion.IsZero() {
		resultado.FechaCreacion = relacion.FechaCreacion.Format(time.RFC3339)
	}
	return resultado, nil
}

func registrarOperacionDocumental(operacionID string, solicitudID int, etapa, estado, uid string, documentoID, relacionID int) {
	if uid == "" {
		uid = "no_disponible"
	} else if !utils.EsUUIDCanonico(uid) {
		uid = "no_verificable"
	}
	logs.Info("documento_operacion operacion_id=%s solicitud_id=%d etapa=%s estado=%s gestor_uid=%s documento_id=%d relacion_id=%d",
		operacionID, solicitudID, etapa, estado, uid, documentoID, relacionID)
}

func errorCargaGestorInformativo(err error) *DocumentoInformativoError {
	var gestionErr *GestionDocumentalError
	if errors.As(err, &gestionErr) {
		if gestionErr.ResultadoParcial {
			return &DocumentoInformativoError{
				StatusCode:       gestionErr.StatusCode,
				Message:          msgCargaGestorNoConfirmada,
				Cause:            gestionErr.Cause,
				ResultadoParcial: gestionErr.ResultadoParcial,
				Etapa:            gestionErr.Etapa,
				EstadoGestor:     gestionErr.EstadoGestor,
				EstadoReferencia: gestionErr.EstadoReferencia,
				EstadoAsociacion: gestionErr.EstadoAsociacion,
			}
		}
		return errorDocumentoInformativo(
			gestionErr.StatusCode, msgGestorDocumentalNoConfigurado, gestionErr.Cause)
	}
	return &DocumentoInformativoError{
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
	contenido, err := s.gestion.ObtenerContenido(ctx, documento.Enlace)
	if err != nil {
		var gestionErr *GestionDocumentalError
		if errors.As(err, &gestionErr) {
			mensaje := msgConsultarDocumentoInfo
			if gestionErr.StatusCode == http.StatusInternalServerError {
				mensaje = msgGestorDocumentalNoConfigurado
			}
			return models.ArchivoInformativo{}, errorDocumentoInformativo(
				gestionErr.StatusCode, mensaje, gestionErr.Cause)
		}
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
		MimeType: mimeTypeGestionDocumental(nombre),
		File:     contenido,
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
	// Esta comprobación y el retiro externo no son atómicos; no se introduce
	// bloqueo, por lo que la versión puede cambiar antes de completar el retiro.
	if err := s.validarVersionEditable(ctx, solicitudID); err != nil {
		return err
	}
	status, err := s.gestion.RetirarAsociacion(ctx, relacion.Id)
	if err != nil {
		if status == http.StatusNotFound {
			return errorDocumentoInformativo(http.StatusNotFound,
				msgRetirarDocumentoInfo, err)
		}
		return errorDocumentoInformativo(http.StatusBadGateway,
			msgRetirarDocumentoInfo, err)
	}
	return nil
}

func (s *DocumentoInformativoService) validarSolicitudEditable(
	ctx context.Context,
	solicitudID int,
) error {
	return adaptarErrorEditabilidadDocumentoInformativo(validarSolicitudEditable(
		ctx,
		solicitudID,
		s.configEstado,
		s.parametrosEstado,
	))
}

func (s *DocumentoInformativoService) validarVersionEditable(
	ctx context.Context,
	solicitudID int,
) error {
	return adaptarErrorEditabilidadDocumentoInformativo(validarVersionSolicitudEditable(
		ctx,
		solicitudID,
		s.configEstado,
		s.parametrosEstado,
	))
}

func adaptarErrorEditabilidadDocumentoInformativo(err error) error {
	if err == nil {
		return nil
	}
	var editableErr *errorSolicitudEditable
	if !errors.As(err, &editableErr) {
		return err
	}
	mensaje := ""
	switch editableErr.Codigo {
	case errorEditabilidadIDInvalido:
		mensaje = msgSolicitudInformativaInvalida
	case errorEditabilidadSolicitudNoExiste:
		mensaje = msgSolicitudInformativaNoExiste
	case errorEditabilidadConsultarSolicitud:
		mensaje = msgConsultarSolicitud
	case errorEditabilidadSinVersion:
		mensaje = msgSolicitudSinVersion
	case errorEditabilidadVariasVersiones:
		mensaje = msgSolicitudVariasVersion
	case errorEditabilidadEstadoNoEditable:
		mensaje = msgSolicitudNoBorrador
	case errorEditabilidadConfiguracion:
		mensaje = msgEstadoSolicitudNoConfigurado
	case errorEditabilidadAutenticacion:
		mensaje = msgAutenticacionRequerida
	case errorEditabilidadPermiso:
		mensaje = msgSinPermisoParametros
	case errorEditabilidadConsultarEstado:
		mensaje = msgConsultarEstado
	default:
		mensaje = msgConsultarSolicitud
	}
	return errorDocumentoInformativo(editableErr.StatusCode, mensaje, editableErr.Cause)
}

func (s *DocumentoInformativoService) verificarSolicitudInformativa(
	ctx context.Context,
	solicitudID int,
) error {
	status, err := s.gestion.VerificarSolicitudActiva(ctx, solicitudID)
	switch status {
	case http.StatusBadRequest:
		return errorDocumentoInformativo(http.StatusBadRequest,
			msgSolicitudInformativaInvalida, err)
	case http.StatusNotFound:
		return errorDocumentoInformativo(http.StatusNotFound,
			msgSolicitudInformativaNoExiste, err)
	}
	if err != nil {
		return errorDocumentoInformativo(http.StatusBadGateway,
			msgConsultarSolicitud, err)
	}
	return nil
}

func (s *DocumentoInformativoService) relacionesActivas(
	ctx context.Context,
	solicitudID int,
) ([]relacionDocumentoInformativoCRUD, error) {
	if err := s.verificarSolicitudInformativa(ctx, solicitudID); err != nil {
		return nil, err
	}
	relaciones, err := s.gestion.ListarAsociacionesActivas(ctx, solicitudID)
	if err != nil {
		var gestionErr *GestionDocumentalError
		if errors.As(err, &gestionErr) {
			return nil, errorDocumentoInformativo(
				gestionErr.StatusCode, msgConsultarDocumentosInfo, gestionErr.Cause)
		}
		return nil, errorDocumentoInformativo(
			http.StatusBadGateway, msgConsultarDocumentosInfo, err)
	}
	return relaciones, nil
}

func (s *DocumentoInformativoService) relacionDocumentoActivo(
	ctx context.Context,
	solicitudID, documentoID, tipoDocumentoCotizacionesID int,
) (relacionDocumentoInformativoCRUD, error) {
	if err := s.validarTipoDocumentoInformativo(ctx, tipoDocumentoCotizacionesID); err != nil {
		return relacionDocumentoInformativoCRUD{}, err
	}
	if documentoID <= 0 {
		return relacionDocumentoInformativoCRUD{}, errorDocumentoInformativo(
			http.StatusBadRequest, msgDocumentoInformativoInvalido, nil)
	}
	if err := s.verificarSolicitudInformativa(ctx, solicitudID); err != nil {
		return relacionDocumentoInformativoCRUD{}, err
	}
	relacion, err := s.gestion.ObtenerAsociacionActiva(
		ctx, solicitudID, documentoID, tipoDocumentoCotizacionesID)
	if err != nil {
		var gestionErr *GestionDocumentalError
		if errors.As(err, &gestionErr) {
			return relacionDocumentoInformativoCRUD{}, errorDocumentoInformativo(
				gestionErr.StatusCode, msgConsultarDocumentoInfo, gestionErr.Cause)
		}
		return relacionDocumentoInformativoCRUD{}, errorDocumentoInformativo(
			http.StatusBadGateway, msgConsultarDocumentoInfo, err)
	}
	return relacion, nil
}

func esDocumentoInformativo(
	relacion relacionDocumentoInformativoCRUD,
	tipoDocumentoCotizacionesID int,
) bool {
	return relacion.DocumentoId != nil && relacion.DocumentoId.Activo &&
		relacion.DocumentoId.TipoDocumento == tipoDocumentoCotizacionesID
}

func (s *DocumentoInformativoService) validarTipoDocumentoInformativo(
	ctx context.Context,
	id int,
) error {
	if id <= 0 {
		return errorDocumentoInformativo(http.StatusBadRequest,
			"El identificador del tipo documental debe ser un entero positivo", nil)
	}
	if s.resolvedor == nil {
		return errorDocumentoInformativo(http.StatusInternalServerError,
			msgCatalogoDocumentoInformativo, fmt.Errorf("el resolvedor de parámetros no está configurado"))
	}
	idAutorizado, err := s.resolvedor.ResolverPorCodigoEnArea(
		ctx, "TIP_DOC_COT", "DOC_INFOR", "COTIZACIONES")
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, errParametroNoEncontrado) {
			status = http.StatusInternalServerError
		}
		return errorDocumentoInformativo(status, msgCatalogoDocumentoInformativo, err)
	}
	if idAutorizado <= 0 {
		return errorDocumentoInformativo(http.StatusBadGateway,
			msgCatalogoDocumentoInformativo, fmt.Errorf("el catálogo devolvió un ID no positivo"))
	}
	if id != idAutorizado {
		return errorDocumentoInformativo(http.StatusBadRequest, msgTipoDocumentoInformativo, nil)
	}
	return nil
}

func proyectarDocumentoInformativo(
	relacion relacionDocumentoInformativoCRUD,
) (models.DocumentoInformativo, error) {
	resultado, err := proyectarReferenciaGestionDocumental(relacion)
	if err != nil {
		return models.DocumentoInformativo{}, err
	}
	return resultado, nil
}

func nombreDocumento(relacion relacionDocumentoInformativoCRUD) (string, error) {
	return nombreReferenciaGestionDocumental(relacion)
}

func mimeTypeDocumento(nombre string) string {
	return mimeTypeGestionDocumental(nombre)
}

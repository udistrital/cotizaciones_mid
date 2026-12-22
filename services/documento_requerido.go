package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Endpoints del CRUD de cotizaciones usados por los documentos requeridos.
const (
	endpointSolicitudCotizacion = "mst_solicitud_cotizacion"
	endpointCabeceraSolicitud   = "hist_mst_solicitud_cotizacion"
	endpointDocumentoRequerido  = "documento_requerido"
)

// Mensajes públicos del dominio de documentos requeridos.
const (
	msgRegistrarDocumento             = "No fue posible registrar el documento requerido"
	msgTipoDocumentoInvalido          = "TipoDocumentoId debe ser un entero positivo"
	msgTipoDocumentoNoCorresponde     = "TipoDocumentoId no corresponde a la clasificación del documento"
	msgCatalogoDocumentoNoConfigurado = "El catálogo de tipos documentales de Cotizaciones no está configurado correctamente"
	msgConsultarCatalogoDocumento     = "No fue posible consultar el catálogo de tipos documentales de Cotizaciones"
	msgObligatorioObligatorio         = "Obligatorio es obligatorio y debe ser true o false"
	msgSolicitudIDInvalido            = "El identificador de la solicitud debe ser un entero positivo"
	msgSolicitudSinVersion            = "La solicitud de cotización no tiene una versión vigente"
	msgSolicitudVariasVersion         = "La solicitud de cotización tiene más de una versión vigente"
	msgDocumentoNoConfigurado         = "El servicio de documentos requeridos no está configurado correctamente"
	msgDocumentoIDInvalido            = "El identificador del documento requerido debe ser un entero positivo"
	msgDocumentoNoExiste              = "El documento requerido no existe"
	msgConsultarDocumento             = "No fue posible consultar el documento requerido"
	msgActualizarDocumento            = "No fue posible actualizar el documento requerido"
	msgEliminarDocumento              = "No fue posible eliminar el documento requerido"
	msgConsultarDocumentos            = "No fue posible consultar los documentos requeridos"
)

// DocumentoRequeridoError describe un fallo del dominio con el código HTTP que
// debe recibir el consumidor. Message es público; Cause solo va al log.
type DocumentoRequeridoError struct {
	StatusCode int
	Message    string
	Cause      error
}

func (e *DocumentoRequeridoError) Error() string { return e.Message }

func (e *DocumentoRequeridoError) Unwrap() error { return e.Cause }

func errorDocumento(status int, mensaje string, causa error) *DocumentoRequeridoError {
	return &DocumentoRequeridoError{StatusCode: status, Message: mensaje, Cause: causa}
}

// ResolvedorParametros obtiene el Id de un parámetro por su código y el código
// de su tipo. Lo implementa ParametroResolver; es una interfaz para las pruebas.
type ResolvedorParametros interface {
	ResolverPorCodigo(ctx context.Context, tipo, codigo string) (int, error)
	ResolverPorCodigoEnArea(ctx context.Context, tipo, codigo, area string) (int, error)
}

// DocumentoRequeridoConfig reúne los valores que dependen del ambiente. Son
// códigos de Parámetros, no Ids: los Ids cambian entre ambientes.
type DocumentoRequeridoConfig struct {
	// TipoParametroEstadoSolicitud es el código del tipo de parámetro de los
	// estados de la solicitud de cotización (EST_SOL_COT).
	TipoParametroEstadoSolicitud string
	// CodigoEstadoBorrador es el código del estado Borrador (BORRADOR_COT).
	CodigoEstadoBorrador string
}

// DocumentoRequeridoService implementa el registro, la actualización y la
// eliminación lógica de los documentos requeridos de una solicitud de
// cotización sobre el CRUD de cotizaciones.
type DocumentoRequeridoService struct {
	config     DocumentoRequeridoConfig
	parametros ResolvedorParametros
}

// NewDocumentoRequeridoService crea el service de documentos requeridos.
func NewDocumentoRequeridoService(config DocumentoRequeridoConfig, parametros ResolvedorParametros) *DocumentoRequeridoService {
	return &DocumentoRequeridoService{config: config, parametros: parametros}
}

// solicitudCRUD es la porción de mst_solicitud_cotizacion que usa el MID.
type solicitudCRUD struct {
	Id     int  `json:"Id"`
	Activo bool `json:"Activo"`
}

// cabeceraSolicitudCRUD es la porción de hist_mst_solicitud_cotizacion (la
// versión de la cabecera de la solicitud) que usa el MID.
type cabeceraSolicitudCRUD struct {
	Id       int `json:"Id"`
	EstadoId int `json:"EstadoId"`
}

// documentoRequeridoCRUD es el registro documento_requerido tal como lo
// devuelve el CRUD, con la solicitud anidada.
type documentoRequeridoCRUD struct {
	Id                    int            `json:"Id"`
	SolicitudCotizacionId *solicitudCRUD `json:"SolicitudCotizacionId"`
	TipoDocumentoId       int            `json:"TipoDocumentoId"`
	Descripcion           string         `json:"Descripcion"`
	Obligatorio           bool           `json:"Obligatorio"`
	Activo                bool           `json:"Activo"`
}

// Registrar valida la entrada, verifica que la solicitud exista y esté activa,
// y crea el documento requerido en el CRUD. Devuelve el registro creado.
func (s *DocumentoRequeridoService) Registrar(
	ctx context.Context,
	solicitudID int,
	entrada models.DocumentoRequeridoEntrada,
) (models.DocumentoRequerido, error) {
	if solicitudID <= 0 {
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	entrada.Descripcion = strings.TrimSpace(entrada.Descripcion)
	if err := validarEntradaDocumento(entrada); err != nil {
		return models.DocumentoRequerido{}, err
	}
	if err := s.verificarSolicitudEditable(ctx, solicitudID); err != nil {
		return models.DocumentoRequerido{}, err
	}
	if err := s.validarTipoDocumento(ctx, entrada); err != nil {
		return models.DocumentoRequerido{}, err
	}

	// Solo se envían los datos que decide el MID; Id, Activo, fechas y
	// usuarios los completa el CRUD.
	payload := map[string]any{
		"SolicitudCotizacionId": map[string]any{"Id": solicitudID},
		"TipoDocumentoId":       entrada.TipoDocumentoId,
		"Descripcion":           entrada.Descripcion,
		"Obligatorio":           *entrada.Obligatorio,
	}
	var respuesta struct {
		Data documentoRequeridoCRUD `json:"Data"`
	}
	ok, _, err := PostCotizaciones(ctx, endpointDocumentoRequerido, payload, &respuesta)
	if !ok {
		// Si el CRUD no respondió (timeout o conexión) el registro pudo quedar
		// creado; el MF debe consultar los documentos activos antes de reintentar.
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadGateway, msgRegistrarDocumento, err)
	}
	if respuesta.Data.Id <= 0 ||
		respuesta.Data.TipoDocumentoId != entrada.TipoDocumentoId ||
		respuesta.Data.Descripcion != entrada.Descripcion ||
		respuesta.Data.Obligatorio != *entrada.Obligatorio {
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadGateway, msgRegistrarDocumento,
			fmt.Errorf("el CRUD no confirmó los datos del documento requerido creado"))
	}
	return aDocumentoRequerido(respuesta.Data, solicitudID), nil
}

// Actualizar reemplaza TipoDocumentoId, Descripcion y Obligatorio de un
// documento requerido activo de la solicitud. La solicitud debe estar en
// Borrador. Un documento inexistente, eliminado o de otra solicitud se responde
// como inexistente (404).
func (s *DocumentoRequeridoService) Actualizar(
	ctx context.Context,
	solicitudID int,
	documentoID int,
	entrada models.DocumentoRequeridoEntrada,
) (models.DocumentoRequerido, error) {
	if solicitudID <= 0 {
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	if documentoID <= 0 {
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadRequest, msgDocumentoIDInvalido, nil)
	}
	entrada.Descripcion = strings.TrimSpace(entrada.Descripcion)
	if err := validarEntradaDocumento(entrada); err != nil {
		return models.DocumentoRequerido{}, err
	}
	if err := s.verificarSolicitudEditable(ctx, solicitudID); err != nil {
		return models.DocumentoRequerido{}, err
	}
	if _, err := consultarDocumentoActivo(ctx, solicitudID, documentoID); err != nil {
		return models.DocumentoRequerido{}, err
	}
	if err := s.validarTipoDocumento(ctx, entrada); err != nil {
		return models.DocumentoRequerido{}, err
	}

	// Solo los campos editables: el PUT del CRUD conserva lo que no se envía
	// (solicitud, Activo, fecha de creación), así que el documento no puede
	// cambiar de solicitud ni reactivarse desde aquí.
	payload := map[string]any{
		"TipoDocumentoId": entrada.TipoDocumentoId,
		"Descripcion":     entrada.Descripcion,
		"Obligatorio":     *entrada.Obligatorio,
	}
	var respuesta struct {
		Data documentoRequeridoCRUD `json:"Data"`
	}
	ok, status, err := PutCotizaciones(ctx, endpointDocumento(documentoID), payload, &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return models.DocumentoRequerido{}, errorDocumento(http.StatusNotFound, msgDocumentoNoExiste, err)
		}
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadGateway, msgActualizarDocumento, err)
	}
	if respuesta.Data.Id != documentoID ||
		respuesta.Data.TipoDocumentoId != entrada.TipoDocumentoId ||
		respuesta.Data.Descripcion != entrada.Descripcion ||
		respuesta.Data.Obligatorio != *entrada.Obligatorio {
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadGateway, msgActualizarDocumento,
			fmt.Errorf("el CRUD no confirmó los datos del documento requerido %d", documentoID))
	}
	return aDocumentoRequerido(respuesta.Data, solicitudID), nil
}

// Eliminar hace la eliminación lógica de un documento requerido activo de la
// solicitud (el CRUD lo marca Activo=false). La solicitud debe estar en
// Borrador. Devuelve el documento eliminado. Un documento inexistente, ya
// eliminado o de otra solicitud se responde como inexistente (404).
func (s *DocumentoRequeridoService) Eliminar(
	ctx context.Context,
	solicitudID int,
	documentoID int,
) (models.DocumentoRequerido, error) {
	if solicitudID <= 0 {
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	if documentoID <= 0 {
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadRequest, msgDocumentoIDInvalido, nil)
	}
	if err := s.verificarSolicitudEditable(ctx, solicitudID); err != nil {
		return models.DocumentoRequerido{}, err
	}
	if _, err := consultarDocumentoActivo(ctx, solicitudID, documentoID); err != nil {
		return models.DocumentoRequerido{}, err
	}

	var respuesta struct {
		Data documentoRequeridoCRUD `json:"Data"`
	}
	ok, status, err := DeleteCotizaciones(ctx, endpointDocumento(documentoID), &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return models.DocumentoRequerido{}, errorDocumento(http.StatusNotFound, msgDocumentoNoExiste, err)
		}
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadGateway, msgEliminarDocumento, err)
	}
	if respuesta.Data.Id != documentoID || respuesta.Data.Activo {
		return models.DocumentoRequerido{}, errorDocumento(http.StatusBadGateway, msgEliminarDocumento,
			fmt.Errorf("el CRUD no confirmó la eliminación del documento %d (Id=%d, Activo=%v)",
				documentoID, respuesta.Data.Id, respuesta.Data.Activo))
	}
	return aDocumentoRequerido(respuesta.Data, solicitudID), nil
}

// ListarActivos devuelve los documentos requeridos activos de la solicitud,
// ordenados por Id. Consultar no exige estado Borrador. Si la solicitud no
// tiene documentos activos devuelve una lista vacía.
func (s *DocumentoRequeridoService) ListarActivos(
	ctx context.Context,
	solicitudID int,
) ([]models.DocumentoRequerido, error) {
	if solicitudID <= 0 {
		return nil, errorDocumento(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	if err := verificarSolicitudActiva(ctx, solicitudID); err != nil {
		return nil, err
	}

	filtros := url.Values{
		"query":  {fmt.Sprintf("SolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"}, // sin límite: se devuelven todos los activos
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointDocumentoRequerido, filtros, &raw)
	if !ok {
		// Versiones anteriores del CRUD responden 404 cuando no hay registros.
		if status == http.StatusNotFound {
			return []models.DocumentoRequerido{}, nil
		}
		return nil, errorDocumento(http.StatusBadGateway, msgConsultarDocumentos, err)
	}
	lista, err := decodeAPIList[documentoRequeridoCRUD](raw)
	if err != nil {
		return nil, errorDocumento(http.StatusBadGateway, msgConsultarDocumentos, err)
	}

	documentos := make([]models.DocumentoRequerido, 0, len(lista))
	for _, doc := range lista {
		// Defensa ante un filtro no aplicado por el CRUD: solo los activos de
		// esta solicitud.
		if !doc.Activo || doc.SolicitudCotizacionId == nil || doc.SolicitudCotizacionId.Id != solicitudID {
			continue
		}
		documentos = append(documentos, aDocumentoRequerido(doc, solicitudID))
	}
	return documentos, nil
}

// endpointDocumento arma la ruta del CRUD de un documento requerido.
func endpointDocumento(documentoID int) string {
	return fmt.Sprintf("%s/%d", endpointDocumentoRequerido, documentoID)
}

// consultarDocumentoActivo obtiene el documento requerido del CRUD y verifica
// que exista, pertenezca a la solicitud y esté activo. En cualquier otro caso
// responde que el documento no existe, sin revelar si está en otra solicitud.
func consultarDocumentoActivo(ctx context.Context, solicitudID, documentoID int) (documentoRequeridoCRUD, error) {
	var respuesta struct {
		Data *documentoRequeridoCRUD `json:"Data"`
	}
	ok, status, err := GetOneCotizaciones(ctx, endpointDocumento(documentoID), &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return documentoRequeridoCRUD{}, errorDocumento(http.StatusNotFound, msgDocumentoNoExiste, err)
		}
		return documentoRequeridoCRUD{}, errorDocumento(http.StatusBadGateway, msgConsultarDocumento, err)
	}
	doc := respuesta.Data
	if doc == nil || doc.Id != documentoID || !doc.Activo ||
		doc.SolicitudCotizacionId == nil || doc.SolicitudCotizacionId.Id != solicitudID {
		return documentoRequeridoCRUD{}, errorDocumento(http.StatusNotFound, msgDocumentoNoExiste, nil)
	}
	return *doc, nil
}

// validarEntradaDocumento aplica las reglas de los campos que envía el MF.
func validarEntradaDocumento(entrada models.DocumentoRequeridoEntrada) error {
	if entrada.TipoDocumentoId <= 0 {
		return errorDocumento(http.StatusBadRequest, msgTipoDocumentoInvalido, nil)
	}
	if entrada.Descripcion == "" {
		return errorDocumento(http.StatusBadRequest, msgDescripcionObligatoria, nil)
	}
	if entrada.Obligatorio == nil {
		return errorDocumento(http.StatusBadRequest, msgObligatorioObligatorio, nil)
	}
	return nil
}

func (s *DocumentoRequeridoService) validarTipoDocumento(
	ctx context.Context,
	entrada models.DocumentoRequeridoEntrada,
) error {
	if s.parametros == nil {
		return errorDocumento(http.StatusInternalServerError,
			msgCatalogoDocumentoNoConfigurado, fmt.Errorf("el resolvedor de Parámetros no está configurado"))
	}
	codigo := "DOC_REQ"
	if !*entrada.Obligatorio {
		codigo = "DOC_COMP"
	}
	idAutorizado, err := s.parametros.ResolverPorCodigoEnArea(
		ctx, "TIP_DOC_COT", codigo, "COTIZACIONES")
	if err != nil {
		status := http.StatusBadGateway
		mensaje := msgConsultarCatalogoDocumento
		if errors.Is(err, errParametroNoEncontrado) || errors.Is(err, errParametroCatalogoAmbiguo) {
			status = http.StatusInternalServerError
			mensaje = msgCatalogoDocumentoNoConfigurado
		} else {
			var consulta *errorConsultaParametro
			if errors.As(err, &consulta) {
				switch consulta.status {
				case http.StatusUnauthorized:
					status = http.StatusUnauthorized
					mensaje = msgAutenticacionRequerida
				case http.StatusForbidden:
					status = http.StatusForbidden
					mensaje = msgSinPermisoParametros
				}
			}
		}
		return errorDocumento(status, mensaje, err)
	}
	if idAutorizado <= 0 {
		return errorDocumento(http.StatusInternalServerError,
			msgCatalogoDocumentoNoConfigurado, fmt.Errorf("el catálogo devolvió un Id no válido"))
	}
	if entrada.TipoDocumentoId != idAutorizado {
		return errorDocumento(http.StatusBadRequest, msgTipoDocumentoNoCorresponde, nil)
	}
	return nil
}

// verificarSolicitudActiva consulta la solicitud en el CRUD. Una solicitud
// inexistente o inactiva se responde como 404; cualquier otro fallo del CRUD,
// como 502.
func verificarSolicitudActiva(ctx context.Context, solicitudID int) error {
	var respuesta struct {
		Data *solicitudCRUD `json:"Data"`
	}
	endpoint := fmt.Sprintf("%s/%d", endpointSolicitudCotizacion, solicitudID)
	ok, status, err := GetOneCotizaciones(ctx, endpoint, &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return errorDocumento(http.StatusNotFound, msgSolicitudNoExiste, err)
		}
		return errorDocumento(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if respuesta.Data == nil || respuesta.Data.Id != solicitudID || !respuesta.Data.Activo {
		return errorDocumento(http.StatusNotFound, msgSolicitudNoExiste, nil)
	}
	return nil
}

// verificarSolicitudEditable comprueba que la solicitud exista, esté activa y
// que su versión vigente esté en estado Borrador: solo en ese estado se pueden
// gestionar sus documentos requeridos.
func (s *DocumentoRequeridoService) verificarSolicitudEditable(ctx context.Context, solicitudID int) error {
	if s.parametros == nil || s.config.TipoParametroEstadoSolicitud == "" || s.config.CodigoEstadoBorrador == "" {
		return errorDocumento(http.StatusInternalServerError, msgDocumentoNoConfigurado,
			fmt.Errorf("estado Borrador no configurado (tipo=%q, código=%q)",
				s.config.TipoParametroEstadoSolicitud, s.config.CodigoEstadoBorrador))
	}
	if err := verificarSolicitudActiva(ctx, solicitudID); err != nil {
		return err
	}
	cabecera, err := consultarCabeceraVigente(ctx, solicitudID)
	if err != nil {
		return err
	}
	estadoBorradorID, err := s.resolverEstado(ctx, s.config.CodigoEstadoBorrador)
	if err != nil {
		return err
	}
	if cabecera.EstadoId != estadoBorradorID {
		return errorDocumento(http.StatusConflict, msgSolicitudNoBorrador, nil)
	}
	return nil
}

// resolverEstado obtiene de Parámetros el Id del estado de solicitud con el
// código dado (por ejemplo BORRADOR_COT). Si Parámetros rechaza el token responde
// 401/403 para que el MF lo renueve; si el estado no existe es un error de
// configuración (500).
func (s *DocumentoRequeridoService) resolverEstado(ctx context.Context, codigo string) (int, error) {
	id, err := s.parametros.ResolverPorCodigo(ctx, s.config.TipoParametroEstadoSolicitud, codigo)
	if err == nil {
		return id, nil
	}
	if errors.Is(err, errParametroNoEncontrado) {
		return 0, errorDocumento(http.StatusInternalServerError, msgDocumentoNoConfigurado,
			fmt.Errorf("no existe en Parámetros el estado %s del tipo %s",
				codigo, s.config.TipoParametroEstadoSolicitud))
	}
	var consulta *errorConsultaParametro
	if errors.As(err, &consulta) {
		switch consulta.status {
		case http.StatusUnauthorized:
			return 0, errorDocumento(http.StatusUnauthorized, msgAutenticacionRequerida, err)
		case http.StatusForbidden:
			return 0, errorDocumento(http.StatusForbidden, msgSinPermisoParametros, err)
		}
		return 0, errorDocumento(http.StatusBadGateway, msgConsultarEstado, err)
	}
	return 0, errorDocumento(http.StatusInternalServerError, msgDocumentoNoConfigurado, err)
}

// consultarCabeceraVigente obtiene la versión vigente (RegistroActual) de la
// cabecera de la solicitud. Sin versión vigente, o con más de una, la
// solicitud no se puede gestionar (409).
func consultarCabeceraVigente(ctx context.Context, solicitudID int) (cabeceraSolicitudCRUD, error) {
	filtros := url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,RegistroActual:true,Activo:true", solicitudID)},
		"fields": {"Id,EstadoId"},
		"limit":  {"2"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointCabeceraSolicitud, filtros, &raw)
	if !ok {
		// El CRUD responde 404 cuando el filtro no encuentra registros.
		if status == http.StatusNotFound {
			return cabeceraSolicitudCRUD{}, errorDocumento(http.StatusConflict, msgSolicitudSinVersion, err)
		}
		return cabeceraSolicitudCRUD{}, errorDocumento(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	lista, err := decodeAPIListWithTotal[cabeceraSolicitudCRUD](raw)
	if err != nil {
		return cabeceraSolicitudCRUD{}, errorDocumento(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	switch {
	case lista.Total == 0 || len(lista.Data) == 0:
		return cabeceraSolicitudCRUD{}, errorDocumento(http.StatusConflict, msgSolicitudSinVersion, nil)
	case lista.Total > 1 || len(lista.Data) > 1:
		return cabeceraSolicitudCRUD{}, errorDocumento(http.StatusConflict, msgSolicitudVariasVersion,
			fmt.Errorf("la solicitud %d tiene %d versiones vigentes", solicitudID, lista.Total))
	}
	return lista.Data[0], nil
}

// aDocumentoRequerido aplana el registro del CRUD al formato del MID. La
// solicitud se toma del Id validado: el objeto anidado que devuelve el POST del
// CRUD es un eco de lo enviado y no trae sus datos reales.
func aDocumentoRequerido(registro documentoRequeridoCRUD, solicitudID int) models.DocumentoRequerido {
	return models.DocumentoRequerido{
		Id:                    registro.Id,
		SolicitudCotizacionId: solicitudID,
		TipoDocumentoId:       registro.TipoDocumentoId,
		Descripcion:           registro.Descripcion,
		Obligatorio:           registro.Obligatorio,
		Activo:                registro.Activo,
	}
}

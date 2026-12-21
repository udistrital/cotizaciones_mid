package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/beego/beego/v2/core/logs"
	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	endpointFormaPagoDetalle          = "forma_pago"
	endpointActividadEconomicaDetalle = "solicitud_cotizacion_actividad_economica"
	endpointNucleoBasico       = "solicitud_cotizacion_nucleo_basico"
	endpointRelacionDocumento  = "rel_mst_solicitud_cotizacion_documento"
	endpointRecursoDocumento   = "documento"
)

// Mensajes públicos de la consulta ensamblada.
const (
	msgDetalleConsultar         = "No fue posible consultar el detalle de la solicitud de cotización"
	msgDetalleTerceroInvalido   = "El parámetro terceroId debe ser un entero positivo"
	msgDetalleSinPermiso        = "No tiene permisos para consultar esta solicitud de cotización"
	msgDetalleCatalogoConfig    = "Los catálogos de la solicitud no están configurados correctamente"
	msgDetalleConsultarCatalogo = "No fue posible consultar los catálogos de la solicitud"
)

// resolvedorParametrosDetalle es la operación de Parámetros que necesita el
// ensamblado del detalle. La implementa ParametroResolver; se usa una interfaz
// para no acoplar los servicios a la implementación concreta.
type resolvedorParametrosDetalle interface {
	ResolverPorId(ctx context.Context, id int) (ParametroResumen, error)
}

// resolvedorParametrosDetalleHistorico extiende al resolvedor con la lectura de
// parámetros inactivos para etiquetas históricas. Los resolvedores mínimos de
// pruebas pueden implementar solo la interfaz anterior.
type resolvedorParametrosDetalleHistorico interface {
	ResolverPorIdHistorico(ctx context.Context, id int) (ParametroResumen, error)
}

// listarRelacionDetalle consulta una colección del CRUD y devuelve sus filas.
// Un 404 del CRUD se interpreta como colección vacía, porque algunos recursos
// responden así cuando no hay registros.
func listarRelacionDetalle[T any](ctx context.Context, endpoint string, filtros url.Values) ([]T, error) {
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpoint, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return []T{}, nil
		}
		return nil, errorSolicitud(http.StatusBadGateway, msgDetalleConsultar, err)
	}
	lista, err := decodeAPIListWithTotal[T](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgDetalleConsultar, err)
	}
	if lista.Total > len(lista.Data) {
		return nil, errorSolicitud(http.StatusBadGateway, msgDetalleConsultar,
			fmt.Errorf("el CRUD indicó %d registros de %s y devolvió %d", lista.Total, endpoint, len(lista.Data)))
	}
	return lista.Data, nil
}

// traducirErrorCatalogoDetalle traduce los errores de Parámetros al error de
// dominio del MID.
func traducirErrorCatalogoDetalle(err error) error {
	var consulta *errorConsultaParametro
	if errors.As(err, &consulta) {
		switch consulta.status {
		case http.StatusUnauthorized:
			return errorSolicitud(http.StatusUnauthorized, msgAutenticacionRequerida, err)
		case http.StatusForbidden:
			return errorSolicitud(http.StatusForbidden, msgSinPermisoParametros, err)
		}
		return errorSolicitud(http.StatusBadGateway, msgDetalleConsultarCatalogo, err)
	}
	return errorSolicitud(http.StatusInternalServerError, msgDetalleCatalogoConfig, err)
}

// resolverParametroDetalle devuelve el código y nombre de un parámetro por Id.
// Un parámetro inexistente o inactivo deja los textos vacíos; un fallo real de
// Parámetros se propaga como error de dominio.
func resolverParametroDetalle(ctx context.Context, s *SolicitudService, id int) (string, string, error) {
	if id <= 0 || s == nil {
		return "", "", nil
	}
	resolvedor, ok := s.parametros.(resolvedorParametrosDetalle)
	if !ok {
		return "", "", nil
	}
	var parametro ParametroResumen
	var err error
	if historico, ok := resolvedor.(resolvedorParametrosDetalleHistorico); ok {
		parametro, err = historico.ResolverPorIdHistorico(ctx, id)
	} else {
		parametro, err = resolvedor.ResolverPorId(ctx, id)
	}
	if err == nil {
		return strings.TrimSpace(parametro.CodigoAbreviacion), strings.TrimSpace(parametro.Nombre), nil
	}
	if errors.Is(err, errParametroNoEncontrado) {
		return "", "", nil
	}
	return "", "", traducirErrorCatalogoDetalle(err)
}

func resolverParametroDetalleOpcional(ctx context.Context, s *SolicitudService, id *int) (string, string, error) {
	if id == nil {
		return "", "", nil
	}
	return resolverParametroDetalle(ctx, s, *id)
}

// resolverNombreTercero consulta el nombre de un tercero. Es best-effort: la
// identidad no es obligatoria para mostrar el detalle y un fallo de Terceros no
// debe impedir la visualización; el MF recibe el Id y muestra "No disponible".
func resolverNombreTercero(ctx context.Context, id *int) string {
	if id == nil || *id <= 0 || strings.TrimSpace(hostTerceros()) == "" {
		return ""
	}
	var raw json.RawMessage
	ok, _, err := GetOneTerceros(ctx, fmt.Sprintf("tercero/%d", *id), &raw)
	if !ok {
		if err != nil {
			logs.Warning("detalle solicitud: no se pudo resolver el tercero %d: %v", *id, err)
		}
		return ""
	}
	type terceroJSON struct {
		Id              int    `json:"Id"`
		NombreCompleto  string `json:"NombreCompleto"`
		PrimerNombre    string `json:"PrimerNombre"`
		SegundoNombre   string `json:"SegundoNombre"`
		PrimerApellido  string `json:"PrimerApellido"`
		SegundoApellido string `json:"SegundoApellido"`
	}
	var tercero terceroJSON
	if err := json.Unmarshal(raw, &tercero); err != nil {
		var envelope struct {
			Data terceroJSON `json:"Data"`
		}
		if err2 := json.Unmarshal(raw, &envelope); err2 != nil {
			return ""
		}
		tercero = envelope.Data
	}
	if strings.TrimSpace(tercero.NombreCompleto) != "" {
		return strings.TrimSpace(tercero.NombreCompleto)
	}
	partes := []string{tercero.PrimerNombre, tercero.SegundoNombre, tercero.PrimerApellido, tercero.SegundoApellido}
	nombre := strings.TrimSpace(strings.Join(partes, " "))
	return nombre
}

// construirDetalle arma la sección Detalle de la respuesta de getOne. Solo
// realiza lecturas (GET) al CRUD, Parámetros y Terceros.
func (s *SolicitudService) construirDetalle(
	ctx context.Context,
	hist histSolicitud,
	mstID int,
	terceroID *int,
) (*models.SolicitudDetalleData, error) {
	if terceroID != nil {
		if *terceroID <= 0 {
			return nil, errorSolicitud(http.StatusBadRequest, msgDetalleTerceroInvalido, nil)
		}
		esCreador := hist.UsuarioCreacionId != nil && *hist.UsuarioCreacionId == *terceroID
		esOrdenador := hist.OrdenadorGastoId != nil && *hist.OrdenadorGastoId == *terceroID
		if !esCreador && !esOrdenador {
			return nil, errorSolicitud(http.StatusForbidden, msgDetalleSinPermiso, nil)
		}
	}

	detalle := &models.SolicitudDetalleData{
		Id:                       hist.Id,
		SolicitudId:              mstID,
		VersionId:                hist.Id,
		NumeroSolicitud:          hist.NumeroSolicitud,
		Vigencia:                 hist.Vigencia,
		Consecutivo:              hist.Consecutivo,
		FechaProcesamiento:       hist.FechaProcesamiento,
		EstadoId:                 hist.EstadoId,
		UnidadEjecutoraId:        hist.UnidadEjecutoraId,
		TipoBienServicioId:       hist.TipoBienServicioId,
		Titulo:                   hist.Titulo,
		FechaApertura:            hist.FechaApertura,
		FechaCierre:              hist.FechaCierre,
		Objetivo:                 hist.Objetivo,
		Requisitos:               hist.Requisitos,
		Observaciones:            hist.Observaciones,
		OrdenadorGastoId:         hist.OrdenadorGastoId,
		DependenciaSolicitanteId: hist.DependenciaSolicitanteId,
		DependenciaDestinoId:     hist.DependenciaDestinoId,
		JustificacionSeleccion:   hist.JustificacionSeleccion,
		MedioPagoId:              hist.MedioPagoId,
		PlanAccion:               hist.PlanAccion,
		ResponsableTerceroId:     hist.ResponsableTerceroId,
		MetodoSeleccionId:        hist.MetodoSeleccionId,
		NumeroNecesidad:          hist.NumeroNecesidad,
		TipoContratoId:           hist.TipoContratoId,
		CriterioSeleccion:        hist.CriterioSeleccion,
		PlazoEjecucion:           hist.PlazoEjecucion,
		RegistroActual:           hist.RegistroActual,
		Activo:                   hist.Activo,
		FechaCreacion:            hist.FechaCreacion,
		UsuarioCreacionId:        hist.UsuarioCreacionId,
		FechaModificacion:        hist.FechaModificacion,
		UsuarioModificacionId:    hist.UsuarioModificacionId,
		Items:                    []models.ItemSolicitudDetalle{},
		FormasPago:               []models.FormaPagoSolicitud{},
		ActividadesEconomicas:    []models.ActividadEconomicaSolicitud{},
		NucleosBasicos:           []models.NucleoBasicoSolicitud{},
		DocumentosRequeridos:     []models.DocumentoRequeridoSolicitud{},
		Documentos:               []models.DocumentoSolicitudReferencia{},
		Historial:                []models.EventoEstadoSolicitud{},
	}
	if hist.AnteriorId != nil {
		anterior := hist.AnteriorId.Id
		detalle.AnteriorId = &anterior
	}

	estado, estadoNombre, err := resolverParametroDetalle(ctx, s, hist.EstadoId)
	if err != nil {
		return nil, err
	}
	if estado == "" {
		// Compatibilidad con resolvedores mínimos de pruebas antiguas: si no
		// hay resolución por Id, se conserva el comportamiento de Borrador.
		if _, ok := s.parametros.(resolvedorParametrosDetalle); !ok {
			if idBorrador, codigo, errBorrador := s.resolverBorrador(ctx); errBorrador == nil && idBorrador == hist.EstadoId {
				estado = codigo
			}
		}
	}
	detalle.Estado = estado
	detalle.EstadoNombre = estadoNombre

	tipo, tipoNombre, err := resolverParametroDetalleOpcional(ctx, s, hist.TipoBienServicioId)
	if err != nil {
		return nil, err
	}
	detalle.Tipo = tipo
	detalle.TipoNombre = tipoNombre

	_, detalle.UnidadEjecutoraNombre, err = resolverParametroDetalleOpcional(ctx, s, hist.UnidadEjecutoraId)
	if err != nil {
		return nil, err
	}
	detalle.MedioPago, detalle.MedioPagoNombre, err = resolverParametroDetalleOpcional(ctx, s, hist.MedioPagoId)
	if err != nil {
		return nil, err
	}
	detalle.MetodoSeleccion, detalle.MetodoSeleccionNombre, err = resolverParametroDetalleOpcional(ctx, s, hist.MetodoSeleccionId)
	if err != nil {
		return nil, err
	}
	detalle.TipoContrato, detalle.TipoContratoNombre, err = resolverParametroDetalleOpcional(ctx, s, hist.TipoContratoId)
	if err != nil {
		return nil, err
	}

	detalle.UsuarioCreacionNombre = resolverNombreTercero(ctx, hist.UsuarioCreacionId)
	detalle.UsuarioModificacionNombre = resolverNombreTercero(ctx, hist.UsuarioModificacionId)
	detalle.ResponsableTerceroNombre = resolverNombreTercero(ctx, hist.ResponsableTerceroId)
	detalle.OrdenadorGastoNombre = resolverNombreTercero(ctx, hist.OrdenadorGastoId)

	if err := s.completarDetalleRelaciones(ctx, detalle, hist.Id, mstID); err != nil {
		return nil, err
	}
	return detalle, nil
}

func (s *SolicitudService) completarDetalleRelaciones(
	ctx context.Context,
	detalle *models.SolicitudDetalleData,
	versionID, mstID int,
) error {
	// Ítems activos de la versión.
	relaciones, err := listarRelacionDetalle[relacionDetalle](ctx, endpointRelacionDetalle, url.Values{
		"query":  {fmt.Sprintf("MaestroId.Id:%d,Activo:true", versionID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {fmt.Sprintf("%d", limiteItemsClasificacion)},
	})
	if err != nil {
		return err
	}
	for _, rel := range relaciones {
		if rel.Id <= 0 || !rel.Activo || rel.DetalleId == nil || rel.DetalleId.Id <= 0 {
			continue
		}
		var respuesta respuestaConData
		ok, status, err := GetOneCotizaciones(ctx, fmt.Sprintf("%s/%d", endpointDetalle, rel.DetalleId.Id), &respuesta)
		if !ok {
			if status == http.StatusNotFound {
				continue
			}
			return errorSolicitud(http.StatusBadGateway, msgDetalleConsultar, err)
		}
		var item models.DetalleSolicitud
		if err := json.Unmarshal(respuesta.Data, &item); err != nil {
			return errorSolicitud(http.StatusBadGateway, msgDetalleConsultar, err)
		}
		if !item.Activo {
			continue
		}
		tipo, tipoNombre, err := resolverParametroDetalle(ctx, s, item.TipoBienServicioId)
		if err != nil {
			return err
		}
		unidad, unidadNombre, err := resolverParametroDetalle(ctx, s, item.UnidadMedidaId)
		if err != nil {
			return err
		}
		detalle.Items = append(detalle.Items, models.ItemSolicitudDetalle{
			Id:                       item.Id,
			DetSolicitudCotizacionId: item.DetSolicitudCotizacionId,
			Nombre:                   item.Nombre,
			Descripcion:              item.Descripcion,
			TipoBienServicioId:       item.TipoBienServicioId,
			Tipo:                     tipo,
			TipoNombre:               tipoNombre,
			UnidadMedidaId:           item.UnidadMedidaId,
			UnidadMedida:             unidad,
			UnidadMedidaNombre:       unidadNombre,
			Cantidad:                 item.Cantidad,
			RegistroActual:           item.RegistroActual,
			TipoRegistro:             item.TipoRegistro,
			Activo:                   item.Activo,
		})
	}

	// Plan de pagos.
	type formaPagoCRUD struct {
		Id              int     `json:"Id"`
		TipoFormaPagoId int     `json:"TipoFormaPagoId"`
		Condicion       string  `json:"Condicion"`
		PorcentajePago  float64 `json:"PorcentajePago"`
		Activo          bool    `json:"Activo"`
	}
	formas, err := listarRelacionDetalle[formaPagoCRUD](ctx, endpointFormaPagoDetalle, url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", mstID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	})
	if err != nil {
		return err
	}
	for _, forma := range formas {
		if forma.Id <= 0 {
			continue
		}
		tipo, tipoNombre, err := resolverParametroDetalle(ctx, s, forma.TipoFormaPagoId)
		if err != nil {
			return err
		}
		detalle.FormasPago = append(detalle.FormasPago, models.FormaPagoSolicitud{
			Id:                  forma.Id,
			TipoFormaPagoId:     forma.TipoFormaPagoId,
			TipoFormaPago:       tipo,
			TipoFormaPagoNombre: tipoNombre,
			Condicion:           forma.Condicion,
			PorcentajePago:      forma.PorcentajePago,
			Activo:              forma.Activo,
		})
	}

	// Segmentación CIIU.
	type actividadCRUD struct {
		Id                   int  `json:"Id"`
		ActividadEconomicaId int  `json:"ActividadEconomicaId"`
		Activo               bool `json:"Activo"`
	}
	actividades, err := listarRelacionDetalle[actividadCRUD](ctx, endpointActividadEconomicaDetalle, url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", mstID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	})
	if err != nil {
		return err
	}
	for _, actividad := range actividades {
		if actividad.Id <= 0 {
			continue
		}
		codigo, nombre, err := resolverParametroDetalle(ctx, s, actividad.ActividadEconomicaId)
		if err != nil {
			return err
		}
		detalle.ActividadesEconomicas = append(detalle.ActividadesEconomicas, models.ActividadEconomicaSolicitud{
			Id:                   actividad.Id,
			ActividadEconomicaId: actividad.ActividadEconomicaId,
			Codigo:               codigo,
			Nombre:               nombre,
			Activo:               actividad.Activo,
		})
	}

	// Segmentación SNIES.
	type nucleoCRUD struct {
		Id             int  `json:"Id"`
		NucleoBasicoId int  `json:"NucleoBasicoId"`
		Activo         bool `json:"Activo"`
	}
	nucleos, err := listarRelacionDetalle[nucleoCRUD](ctx, endpointNucleoBasico, url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", mstID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	})
	if err != nil {
		return err
	}
	for _, nucleo := range nucleos {
		if nucleo.Id <= 0 {
			continue
		}
		codigo, nombre, err := resolverParametroDetalle(ctx, s, nucleo.NucleoBasicoId)
		if err != nil {
			return err
		}
		detalle.NucleosBasicos = append(detalle.NucleosBasicos, models.NucleoBasicoSolicitud{
			Id:             nucleo.Id,
			NucleoBasicoId: nucleo.NucleoBasicoId,
			Codigo:         codigo,
			Nombre:         nombre,
			Activo:         nucleo.Activo,
		})
	}

	// Documentos requeridos activos.
	documentosRequeridos, err := (&DocumentoRequeridoService{}).ListarActivos(ctx, mstID)
	if err != nil {
		var docErr *DocumentoRequeridoError
		if errors.As(err, &docErr) {
			return errorSolicitud(docErr.StatusCode, docErr.Message, docErr.Cause)
		}
		return err
	}
	for _, doc := range documentosRequeridos {
		tipo, tipoNombre, err := resolverParametroDetalle(ctx, s, doc.TipoDocumentoId)
		if err != nil {
			return err
		}
		detalle.DocumentosRequeridos = append(detalle.DocumentosRequeridos, models.DocumentoRequeridoSolicitud{
			Id:                  doc.Id,
			TipoDocumentoId:     doc.TipoDocumentoId,
			TipoDocumento:       tipo,
			TipoDocumentoNombre: tipoNombre,
			Descripcion:         doc.Descripcion,
			Obligatorio:         doc.Obligatorio,
			Activo:              doc.Activo,
		})
	}

	// Referencias documentales de la solicitud raíz.
	type relDocumentoCRUD struct {
		Id          int         `json:"Id"`
		DocumentoId *referencia `json:"DocumentoId"`
		Activo      bool        `json:"Activo"`
	}
	relacionesDoc, err := listarRelacionDetalle[relDocumentoCRUD](ctx, endpointRelacionDocumento, url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", mstID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	})
	if err != nil {
		return err
	}
	for _, rel := range relacionesDoc {
		if rel.Id <= 0 || !rel.Activo || rel.DocumentoId == nil || rel.DocumentoId.Id <= 0 {
			continue
		}
		var respuesta respuestaConData
		ok, status, err := GetOneCotizaciones(ctx, fmt.Sprintf("%s/%d", endpointRecursoDocumento, rel.DocumentoId.Id), &respuesta)
		if !ok {
			if status == http.StatusNotFound {
				continue
			}
			return errorSolicitud(http.StatusBadGateway, msgDetalleConsultar, err)
		}
		var documento struct {
			Id                int     `json:"Id"`
			TipoDocumentoId   int     `json:"TipoDocumentoId"`
			Nombre            *string `json:"Nombre"`
			Enlace            string  `json:"Enlace"`
			Activo            bool    `json:"Activo"`
			FechaCreacion     *string `json:"FechaCreacion"`
			UsuarioCreacionId *int    `json:"UsuarioCreacionId"`
		}
		if err := json.Unmarshal(respuesta.Data, &documento); err != nil {
			return errorSolicitud(http.StatusBadGateway, msgDetalleConsultar, err)
		}
		tipo, tipoNombre, err := resolverParametroDetalle(ctx, s, documento.TipoDocumentoId)
		if err != nil {
			return err
		}
		detalle.Documentos = append(detalle.Documentos, models.DocumentoSolicitudReferencia{
			Id:                  rel.Id,
			DocumentoId:         documento.Id,
			Nombre:              documento.Nombre,
			Enlace:              documento.Enlace,
			TipoDocumentoId:     documento.TipoDocumentoId,
			TipoDocumento:       tipo,
			TipoDocumentoNombre: tipoNombre,
			FechaCreacion:       documento.FechaCreacion,
			UsuarioCreacionId:   documento.UsuarioCreacionId,
			Activo:              documento.Activo,
		})
	}

	// Historial de estados de la versión.
	type estadoHistCRUD struct {
		Id                           int         `json:"Id"`
		ResponsableTerceroId         int         `json:"ResponsableTerceroId"`
		Justificacion                string      `json:"Justificacion"`
		EstadoHistId                 int         `json:"EstadoHistId"`
		HistMstSolicitudCotizacionId *referencia `json:"HistMstSolicitudCotizacionId"`
		Activo                       bool        `json:"Activo"`
		FechaCreacion                *string     `json:"FechaCreacion"`
		UsuarioCreacionId            *int        `json:"UsuarioCreacionId"`
	}
	historial, err := listarRelacionDetalle[estadoHistCRUD](ctx, endpointEstadoHistorial, url.Values{
		"query":  {fmt.Sprintf("HistMstSolicitudCotizacionId.Id:%d,Activo:true", versionID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	})
	if err != nil {
		return err
	}
	for _, evento := range historial {
		if evento.Id <= 0 || !evento.Activo {
			continue
		}
		if evento.HistMstSolicitudCotizacionId != nil &&
			evento.HistMstSolicitudCotizacionId.Id > 0 &&
			evento.HistMstSolicitudCotizacionId.Id != versionID {
			continue
		}
		estado, nombre, err := resolverParametroDetalle(ctx, s, evento.EstadoHistId)
		if err != nil {
			return err
		}
		responsableId := evento.ResponsableTerceroId
		detalle.Historial = append(detalle.Historial, models.EventoEstadoSolicitud{
			Id:                       evento.Id,
			EstadoHistId:             evento.EstadoHistId,
			EstadoHist:               estado,
			EstadoHistNombre:         nombre,
			ResponsableTerceroId:     responsableId,
			ResponsableTerceroNombre: resolverNombreTercero(ctx, &responsableId),
			Justificacion:            evento.Justificacion,
			FechaCreacion:            evento.FechaCreacion,
			UsuarioCreacionId:        evento.UsuarioCreacionId,
			Activo:                   evento.Activo,
		})
	}
	return nil
}

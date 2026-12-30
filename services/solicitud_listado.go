package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Campos de visibilidad del listado de solicitudes.
const (
	campoVisibilidadSolicitante = "UsuarioCreacionId"
	campoVisibilidadEncargado   = "OrdenadorGastoId"
)

// Límites de la paginación del listado.
const (
	tamanioListadoPorDefecto = 10
	tamanioListadoMaximo     = 100
)

// Mensajes públicos del listado de solicitudes. No revelan host, puerto ni URL.
const (
	msgListadoTerceroInvalido       = "El identificador del tercero debe ser un entero positivo"
	msgListadoVigenciaInvalida      = "El parámetro vigencia debe ser un entero positivo"
	msgListadoUnidadInvalida        = "El parámetro unidadEjecutora debe ser un entero positivo"
	msgListadoEstadoInvalido        = "El parámetro estado debe ser un entero positivo"
	msgListadoTipoInvalido          = "El parámetro tipo debe ser BIEN, SERVICIO o BIENES_SERVICIOS"
	msgListadoPaginaInvalida        = "El parámetro pagina debe ser un entero no negativo"
	msgListadoTamanioInvalido       = "El parámetro tamanio debe ser un entero entre 1 y 100"
	msgListadoBusquedaInvalida      = "La búsqueda no puede contener comas"
	msgListadoConsultar             = "No fue posible consultar las solicitudes de cotización"
	msgListadoConsultarCatalogo     = "No fue posible consultar los catálogos de la solicitud"
	msgListadoCatalogoNoConfigurado = "Los catálogos de la solicitud no están configurados correctamente"
)

// ResolvedorCatalogo resuelve parámetros por código y el catálogo completo de
// un tipo. Lo implementa ParametroResolver.
type ResolvedorCatalogo interface {
	ResolverPorCodigo(ctx context.Context, tipo, codigo string) (int, error)
	ResolverCatalogo(ctx context.Context, tipo string) (map[int]string, error)
}

// SolicitudListadoConfig reúne el tipo de Parámetros del estado de solicitud y
// la configuración del listado del proveedor.
type SolicitudListadoConfig struct {
	TipoParametroEstadoSolicitud     string
	TipoParametroEstadoPostulacion   string
	DiasObservacionNoAdjudicada      int
	DiasHabilesObservacionAdjudicada int
	CalendarioFestivosURL            string
	// Ahora devuelve la hora actual. Si es nil se usa time.Now; las pruebas lo
	// fijan para controlar el cierre de la solicitud y los plazos.
	Ahora func() time.Time
}

// SolicitudListadoFiltros contiene los filtros y la paginación ya normalizados
// que el controller recibe de la consulta HTTP.
type SolicitudListadoFiltros struct {
	Vigencia        *int
	UnidadEjecutora *int
	Estado          *int
	Tipo            string
	Busqueda        string
	Pagina          int
	Tamanio         int
}

// SolicitudListadoService consulta el listado de solicitudes de cotización
// sobre el CRUD y resuelve los códigos de los catálogos en Parámetros.
type SolicitudListadoService struct {
	config     SolicitudListadoConfig
	parametros ResolvedorCatalogo
}

// NewSolicitudListadoService crea el service del listado.
func NewSolicitudListadoService(config SolicitudListadoConfig, parametros ResolvedorCatalogo) *SolicitudListadoService {
	return &SolicitudListadoService{config: config, parametros: parametros}
}

// ListarSolicitante lista las versiones vigentes creadas por el tercero.
func (s *SolicitudListadoService) ListarSolicitante(ctx context.Context, terceroID int, filtros SolicitudListadoFiltros) (models.SolicitudListadoData, error) {
	return s.listar(ctx, campoVisibilidadSolicitante, terceroID, filtros)
}

// ListarEncargado lista las versiones vigentes asignadas al tercero como
// ordenador del gasto encargado.
func (s *SolicitudListadoService) ListarEncargado(ctx context.Context, terceroID int, filtros SolicitudListadoFiltros) (models.SolicitudListadoData, error) {
	return s.listar(ctx, campoVisibilidadEncargado, terceroID, filtros)
}

func (s *SolicitudListadoService) listar(ctx context.Context, campoVisibilidad string, terceroID int, filtros SolicitudListadoFiltros) (models.SolicitudListadoData, error) {
	if terceroID <= 0 {
		return models.SolicitudListadoData{}, errorSolicitud(http.StatusBadRequest, msgListadoTerceroInvalido, nil)
	}
	filtros.Tipo = strings.TrimSpace(strings.ToUpper(filtros.Tipo))
	filtros.Busqueda = strings.TrimSpace(filtros.Busqueda)
	if err := s.validarFiltros(filtros); err != nil {
		return models.SolicitudListadoData{}, err
	}
	if filtros.Tamanio == 0 {
		filtros.Tamanio = tamanioListadoPorDefecto
	}

	tipoID, err := s.resolverTipoFiltro(ctx, filtros.Tipo)
	if err != nil {
		return models.SolicitudListadoData{}, err
	}

	query := []string{
		fmt.Sprintf("%s:%d", campoVisibilidad, terceroID),
		"RegistroActual:true",
		"Activo:true",
		"MstSolicitudCotizacionId__Activo:true",
	}
	if filtros.Vigencia != nil {
		query = append(query, fmt.Sprintf("Vigencia:%d", *filtros.Vigencia))
	}
	if filtros.UnidadEjecutora != nil {
		query = append(query, fmt.Sprintf("UnidadEjecutoraId:%d", *filtros.UnidadEjecutora))
	}
	if filtros.Estado != nil {
		query = append(query, fmt.Sprintf("EstadoId:%d", *filtros.Estado))
	}
	if tipoID > 0 {
		query = append(query, fmt.Sprintf("TipoBienServicioId:%d", tipoID))
	}
	if filtros.Busqueda != "" {
		// El parser de query del CRUD separa condiciones por comas y usa | como
		// alternativa dentro de __icontains. Se rechaza la coma y se escapa el |
		// para buscar el texto de forma literal.
		if strings.Contains(filtros.Busqueda, ",") {
			return models.SolicitudListadoData{}, errorSolicitud(http.StatusBadRequest, msgListadoBusquedaInvalida, nil)
		}
		texto := strings.ReplaceAll(filtros.Busqueda, "|", `\|`)
		query = append(query, fmt.Sprintf("Titulo__icontains:%s", texto))
	}

	parametrosCRUD := url.Values{
		"query":  {strings.Join(query, ",")},
		"sortby": {"Id"},
		"order":  {"desc"},
		"limit":  {strconv.Itoa(filtros.Tamanio)},
		"offset": {strconv.Itoa(filtros.Pagina * filtros.Tamanio)},
	}
	var raw json.RawMessage
	ok, _, err := GetAllCotizaciones(ctx, endpointHistSolicitud, parametrosCRUD, &raw)
	if !ok {
		return models.SolicitudListadoData{}, errorSolicitud(http.StatusBadGateway, msgListadoConsultar, err)
	}
	lista, err := decodeAPIListWithTotal[histSolicitud](raw)
	if err != nil {
		return models.SolicitudListadoData{}, errorSolicitud(http.StatusBadGateway, msgListadoConsultar, err)
	}

	resultado := models.SolicitudListadoData{
		Total:         int64(lista.Total),
		Pagina:        filtros.Pagina,
		TamanioPagina: filtros.Tamanio,
		Data:          make([]models.SolicitudListadoItem, 0, len(lista.Data)),
	}
	if len(lista.Data) == 0 {
		return resultado, nil
	}

	estados, err := s.resolverCatalogo(ctx, strings.TrimSpace(s.config.TipoParametroEstadoSolicitud))
	if err != nil {
		return models.SolicitudListadoData{}, err
	}
	tipos, err := s.resolverCatalogo(ctx, tipoCatalogoClasificacion)
	if err != nil {
		return models.SolicitudListadoData{}, err
	}

	for _, hist := range lista.Data {
		solicitudID := 0
		if hist.MstSolicitudCotizacionId != nil {
			solicitudID = hist.MstSolicitudCotizacionId.Id
		}
		item := models.SolicitudListadoItem{
			Id:                       hist.Id,
			SolicitudId:              solicitudID,
			NumeroSolicitud:          hist.NumeroSolicitud,
			Vigencia:                 hist.Vigencia,
			UnidadEjecutoraId:        hist.UnidadEjecutoraId,
			Titulo:                   hist.Titulo,
			FechaApertura:            hist.FechaApertura,
			FechaCierre:              hist.FechaCierre,
			DependenciaSolicitanteId: hist.DependenciaSolicitanteId,
			TipoBienServicioId:       hist.TipoBienServicioId,
			Tipo:                     tipoDeCatalogo(tipos, hist.TipoBienServicioId),
			EstadoId:                 hist.EstadoId,
			Estado:                   estados[hist.EstadoId],
			FechaModificacion:        hist.FechaModificacion,
		}
		resultado.Data = append(resultado.Data, item)
	}
	if err := completarVersionesListado(ctx, resultado.Data); err != nil {
		return models.SolicitudListadoData{}, err
	}
	return resultado, nil
}

// completarVersionesListado consulta en un solo lote las versiones activas de
// las solicitudes de la página y completa número y cantidad de versiones.
func completarVersionesListado(ctx context.Context, filas []models.SolicitudListadoItem) error {
	raices := make([]int, 0, len(filas))
	for _, fila := range filas {
		raices = append(raices, fila.SolicitudId)
	}
	versiones, _, err := consultarVersionesRaices(ctx, raices)
	if err != nil {
		return errorSolicitud(http.StatusBadGateway, msgListadoConsultar, err)
	}
	resumenes := numerarVersionesPorRaiz(versiones)
	for i := range filas {
		resumen, ok := resumenes[filas[i].SolicitudId]
		if !ok {
			continue
		}
		filas[i].NumeroVersion = resumen.Numeros[filas[i].Id]
		filas[i].CantidadVersiones = resumen.Total
	}
	return nil
}

func (s *SolicitudListadoService) validarFiltros(filtros SolicitudListadoFiltros) error {
	if filtros.Vigencia != nil && *filtros.Vigencia <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgListadoVigenciaInvalida, nil)
	}
	if filtros.UnidadEjecutora != nil && *filtros.UnidadEjecutora <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgListadoUnidadInvalida, nil)
	}
	if filtros.Estado != nil && *filtros.Estado <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgListadoEstadoInvalido, nil)
	}
	if filtros.Tipo != "" && filtros.Tipo != codigoClasificacionBien &&
		filtros.Tipo != codigoClasificacionServicio && filtros.Tipo != codigoClasificacionMixta {
		return errorSolicitud(http.StatusBadRequest, msgListadoTipoInvalido, nil)
	}
	if filtros.Pagina < 0 {
		return errorSolicitud(http.StatusBadRequest, msgListadoPaginaInvalida, nil)
	}
	if filtros.Tamanio < 0 || filtros.Tamanio > tamanioListadoMaximo {
		return errorSolicitud(http.StatusBadRequest, msgListadoTamanioInvalido, nil)
	}
	if strings.Contains(filtros.Busqueda, ",") {
		return errorSolicitud(http.StatusBadRequest, msgListadoBusquedaInvalida, nil)
	}
	return nil
}

func (s *SolicitudListadoService) resolverTipoFiltro(ctx context.Context, tipo string) (int, error) {
	if tipo == "" {
		return 0, nil
	}
	if s.parametros == nil {
		return 0, errorSolicitud(http.StatusInternalServerError, msgListadoCatalogoNoConfigurado,
			errors.New("resolvedor de Parámetros no configurado"))
	}
	id, err := s.parametros.ResolverPorCodigo(ctx, tipoCatalogoClasificacion, tipo)
	if err == nil {
		return id, nil
	}
	if errors.Is(err, errParametroNoEncontrado) {
		return 0, errorSolicitud(http.StatusInternalServerError, msgListadoCatalogoNoConfigurado, err)
	}
	return 0, traducirErrorParametro(err, msgListadoConsultarCatalogo, msgListadoCatalogoNoConfigurado)
}

func (s *SolicitudListadoService) resolverCatalogo(ctx context.Context, tipo string) (map[int]string, error) {
	if s.parametros == nil || tipo == "" {
		return nil, errorSolicitud(http.StatusInternalServerError, msgListadoCatalogoNoConfigurado,
			errors.New("resolvedor de Parámetros no configurado"))
	}
	var valores map[int]string
	var err error
	if historico, ok := s.parametros.(interface {
		ResolverCatalogoHistorico(context.Context, string) (map[int]string, error)
	}); ok {
		valores, err = historico.ResolverCatalogoHistorico(ctx, tipo)
	} else {
		valores, err = s.parametros.ResolverCatalogo(ctx, tipo)
	}
	if err == nil {
		return valores, nil
	}
	if errors.Is(err, errParametroNoEncontrado) {
		return nil, errorSolicitud(http.StatusInternalServerError, msgListadoCatalogoNoConfigurado, err)
	}
	return nil, traducirErrorParametro(err, msgListadoConsultarCatalogo, msgListadoCatalogoNoConfigurado)
}

func traducirErrorParametro(err error, msgConsulta, msgConfiguracion string) error {
	var consulta *errorConsultaParametro
	if errors.As(err, &consulta) {
		switch consulta.status {
		case http.StatusUnauthorized:
			return errorSolicitud(http.StatusUnauthorized, msgAutenticacionRequerida, err)
		case http.StatusForbidden:
			return errorSolicitud(http.StatusForbidden, msgSinPermisoParametros, err)
		}
		return errorSolicitud(http.StatusBadGateway, msgConsulta, err)
	}
	return errorSolicitud(http.StatusInternalServerError, msgConfiguracion, err)
}

func tipoDeCatalogo(tipos map[int]string, tipoID *int) string {
	if tipoID == nil {
		return ""
	}
	return tipos[*tipoID]
}

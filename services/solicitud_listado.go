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

// Parámetros de visibilidad y ruta del listado especializado del CRUD.
const (
	visibilidadSolicitante   = "solicitante"
	visibilidadEncargado     = "encargado"
	endpointListadoVersiones = "solicitudes-cotizacion/listado-versiones"
)

// Límites de la paginación del listado.
const (
	tamanioListadoPorDefecto = 10
	tamanioListadoMaximo     = 100
	maximoIDListado          = 1<<31 - 1
	maximoVigenciaListado    = 1<<15 - 1
)

// Mensajes públicos del listado de solicitudes. No revelan host, puerto ni URL.
const (
	msgListadoTerceroInvalido       = "El identificador del tercero debe ser un entero positivo de 32 bits"
	msgListadoVigenciaInvalida      = "El parámetro vigencia debe ser un entero entre 1 y 32767"
	msgListadoUnidadInvalida        = "El parámetro unidadEjecutora debe ser un entero positivo de 32 bits"
	msgListadoEstadosInvalidos      = "El parámetro estados debe contener IDs positivos de 32 bits y distintos"
	msgListadoTipoInvalido          = "El parámetro tipo debe ser BIEN, SERVICIO o BIENES_SERVICIOS"
	msgListadoPaginaInvalida        = "El parámetro pagina debe ser un entero no negativo"
	msgListadoTamanioInvalido       = "El parámetro tamanio debe ser un entero entre 1 y 100"
	msgListadoBusquedaInvalida      = "La búsqueda no puede contener comas"
	msgListadoConsultar             = "No fue posible consultar las solicitudes de cotización"
	msgListadoIntegridad            = "No fue posible listar las solicitudes por un conflicto de integridad de versiones"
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

// SolicitudListadoFiltros contiene los filtros y la paginación normalizados
// para solicitar una selección prioritaria o todas las versiones de estados.
type SolicitudListadoFiltros struct {
	Vigencia        *int
	UnidadEjecutora *int
	// Estados contiene IDs positivos distintos; nil selecciona el modo prioritario.
	Estados  []int
	Tipo     string
	Busqueda string
	Pagina   int
	Tamanio  int
}

// versionSolicitudListado representa una fila del endpoint especializado del
// CRUD, cuyo identificador de maestro se entrega como entero y no como objeto.
type versionSolicitudListado struct {
	Id                       int     `json:"Id"`
	MstSolicitudCotizacionId int     `json:"MstSolicitudCotizacionId"`
	EstadoId                 int     `json:"EstadoId"`
	NumeroSolicitud          *string `json:"NumeroSolicitud"`
	Vigencia                 *int16  `json:"Vigencia"`
	UnidadEjecutoraId        *int    `json:"UnidadEjecutoraId"`
	TipoBienServicioId       *int    `json:"TipoBienServicioId"`
	Titulo                   *string `json:"Titulo"`
	FechaApertura            *string `json:"FechaApertura"`
	FechaCierre              *string `json:"FechaCierre"`
	FechaModificacion        *string `json:"FechaModificacion"`
	DependenciaSolicitanteId *int    `json:"DependenciaSolicitanteId"`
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

// ListarSolicitante lista las versiones seleccionadas para las solicitudes
// cuyo maestro fue creado por el tercero.
func (s *SolicitudListadoService) ListarSolicitante(ctx context.Context, terceroID int, filtros SolicitudListadoFiltros) (models.SolicitudListadoData, error) {
	return s.listar(ctx, visibilidadSolicitante, terceroID, filtros)
}

// ListarEncargado lista las versiones seleccionadas para las solicitudes
// asignadas al tercero como ordenador del gasto.
func (s *SolicitudListadoService) ListarEncargado(ctx context.Context, terceroID int, filtros SolicitudListadoFiltros) (models.SolicitudListadoData, error) {
	return s.listar(ctx, visibilidadEncargado, terceroID, filtros)
}

// listar consulta el endpoint especializado con filtros tipados y adapta sus
// filas al modelo público del MID.
func (s *SolicitudListadoService) listar(ctx context.Context, visibilidad string, terceroID int, filtros SolicitudListadoFiltros) (models.SolicitudListadoData, error) {
	if terceroID <= 0 || terceroID > maximoIDListado {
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

	modo := "prioritaria"
	parametrosCRUD := url.Values{
		"modo":        {modo},
		"visibilidad": {visibilidad},
		"terceroId":   {strconv.Itoa(terceroID)},
		"pagina":      {strconv.Itoa(filtros.Pagina)},
		"tamanio":     {strconv.Itoa(filtros.Tamanio)},
	}
	if filtros.Estados != nil {
		modo = "estados"
		ids := make([]string, len(filtros.Estados))
		for i, id := range filtros.Estados {
			ids[i] = strconv.Itoa(id)
		}
		parametrosCRUD.Set("modo", modo)
		parametrosCRUD.Set("estados", strings.Join(ids, "|"))
	} else {
		estadoModificando, err := s.resolverEstadoPrioritario(ctx, codigoEstadoModificando)
		if err != nil {
			return models.SolicitudListadoData{}, err
		}
		estadoRevision, err := s.resolverEstadoPrioritario(ctx, codigoEstadoEnRevisionOrden)
		if err != nil {
			return models.SolicitudListadoData{}, err
		}
		parametrosCRUD.Set("estadoModificandoId", strconv.Itoa(estadoModificando))
		parametrosCRUD.Set("estadoRevisionId", strconv.Itoa(estadoRevision))
	}
	if filtros.Vigencia != nil {
		parametrosCRUD.Set("vigencia", strconv.Itoa(*filtros.Vigencia))
	}
	if filtros.UnidadEjecutora != nil {
		parametrosCRUD.Set("unidadEjecutoraId", strconv.Itoa(*filtros.UnidadEjecutora))
	}
	if tipoID > 0 {
		parametrosCRUD.Set("tipoBienServicioId", strconv.Itoa(tipoID))
	}
	if filtros.Busqueda != "" {
		parametrosCRUD.Set("busqueda", filtros.Busqueda)
	}

	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointListadoVersiones, parametrosCRUD, &raw)
	if !ok {
		if status == http.StatusConflict {
			return models.SolicitudListadoData{}, errorSolicitud(http.StatusBadGateway, msgListadoIntegridad, err)
		}
		return models.SolicitudListadoData{}, errorSolicitud(http.StatusBadGateway, msgListadoConsultar, err)
	}
	lista, err := decodeAPIListWithTotal[versionSolicitudListado](raw)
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

	for _, version := range lista.Data {
		item := models.SolicitudListadoItem{
			Id:                       version.Id,
			SolicitudId:              version.MstSolicitudCotizacionId,
			NumeroSolicitud:          version.NumeroSolicitud,
			Vigencia:                 version.Vigencia,
			UnidadEjecutoraId:        version.UnidadEjecutoraId,
			Titulo:                   version.Titulo,
			FechaApertura:            version.FechaApertura,
			FechaCierre:              version.FechaCierre,
			DependenciaSolicitanteId: version.DependenciaSolicitanteId,
			TipoBienServicioId:       version.TipoBienServicioId,
			Tipo:                     tipoDeCatalogo(tipos, version.TipoBienServicioId),
			EstadoId:                 version.EstadoId,
			Estado:                   estados[version.EstadoId],
			FechaModificacion:        version.FechaModificacion, // TODO: el CRUD aún puede omitir esta fecha.
		}
		resultado.Data = append(resultado.Data, item)
	}
	if err := completarVersionesListado(ctx, resultado.Data); err != nil {
		return models.SolicitudListadoData{}, err
	}
	return resultado, nil
}

// resolverEstadoPrioritario obtiene el ID de un estado usado por el modo
// prioritario y traduce errores de Parámetros a errores públicos del listado.
func (s *SolicitudListadoService) resolverEstadoPrioritario(ctx context.Context, codigo string) (int, error) {
	tipo := strings.TrimSpace(s.config.TipoParametroEstadoSolicitud)
	if s.parametros == nil || tipo == "" {
		return 0, errorSolicitud(http.StatusInternalServerError, msgListadoCatalogoNoConfigurado,
			errors.New("resolvedor de Parámetros no configurado"))
	}
	id, err := s.parametros.ResolverPorCodigo(ctx, tipo, codigo)
	if err == nil {
		if id > 0 {
			return id, nil
		}
		return 0, errorSolicitud(http.StatusInternalServerError, msgListadoCatalogoNoConfigurado,
			fmt.Errorf("Parámetros devolvió un ID no positivo para %s", codigo))
	}
	if errors.Is(err, errParametroNoEncontrado) {
		return 0, errorSolicitud(http.StatusInternalServerError, msgListadoCatalogoNoConfigurado, err)
	}
	return 0, traducirErrorParametro(err, msgListadoConsultarCatalogo, msgListadoCatalogoNoConfigurado)
}

// validarFiltros valida los filtros normalizados antes de resolver catálogos o
// realizar la petición al CRUD.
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
	if filtros.Vigencia != nil && (*filtros.Vigencia <= 0 || *filtros.Vigencia > maximoVigenciaListado) {
		return errorSolicitud(http.StatusBadRequest, msgListadoVigenciaInvalida, nil)
	}
	if filtros.UnidadEjecutora != nil && (*filtros.UnidadEjecutora <= 0 || *filtros.UnidadEjecutora > maximoIDListado) {
		return errorSolicitud(http.StatusBadRequest, msgListadoUnidadInvalida, nil)
	}
	if filtros.Estados != nil {
		if len(filtros.Estados) == 0 {
			return errorSolicitud(http.StatusBadRequest, msgListadoEstadosInvalidos, nil)
		}
		vistos := make(map[int]struct{}, len(filtros.Estados))
		for _, id := range filtros.Estados {
			if id <= 0 || id > maximoIDListado {
				return errorSolicitud(http.StatusBadRequest, msgListadoEstadosInvalidos, nil)
			}
			if _, repetido := vistos[id]; repetido {
				return errorSolicitud(http.StatusBadRequest, msgListadoEstadosInvalidos, nil)
			}
			vistos[id] = struct{}{}
		}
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

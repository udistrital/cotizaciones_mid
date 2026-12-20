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

	"github.com/beego/beego/v2/core/logs"
	"github.com/udistrital/utils_oas/v2/request"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Códigos provisionales de la máquina de estados de participación del
// proveedor. Se usan como fallback mientras el catálogo EST_POST_COT no
// contenga estos valores en Parámetros. Cuando el catálogo exista, el código
// resuelto desde su Id tiene prioridad sobre la derivación.
const (
	EstadoPostulacionBorrador            = "BORRADOR"
	EstadoPostulacionVencida             = "VENCIDA"
	EstadoPostulacionOfertaEnviada       = "OFERTA_ENVIADA"
	EstadoPostulacionPendienteAjuste     = "PENDIENTE_AJUSTE"
	EstadoPostulacionAjusteConfirmado    = "AJUSTE_CONFIRMADO"
	EstadoPostulacionSinAjusteConfirmado = "SIN_AJUSTE_CONFIRMADO"
	EstadoPostulacionEnEvaluacion        = "EN_EVALUACION"
	EstadoPostulacionNoAdjudicada        = "NO_ADJUDICADA"
	EstadoPostulacionAdjudicada          = "ADJUDICADA"
	EstadoPostulacionNoAdjudicadaConf    = "NO_ADJUDICADA_CONFIRMADA"
	EstadoPostulacionAdjudicadaConf      = "ADJUDICADA_CONFIRMADA"
)

// Grupos de filtros rápidos de la bandeja del proveedor.
const (
	GrupoProveedorTodas             = "todas"
	GrupoProveedorPorResponder      = "por-responder"
	GrupoProveedorRespondidas       = "respondidas"
	GrupoProveedorConModificaciones = "con-modificaciones"
	GrupoProveedorCerradas          = "cerradas"
)

// Mensajes públicos adicionales del listado del proveedor.
const (
	msgListadoEstadoProveedorInvalido = "El parámetro estado debe ser un código válido del catálogo de postulación"
	msgListadoGrupoProveedorInvalido  = "El parámetro grupo no es válido"
	msgListadoOrdenProveedorInvalido  = "El parámetro orden debe ser asc o desc"
	msgListadoDependenciaInvalida     = "El parámetro dependencia debe ser un entero positivo"
	msgListadoProveedorConsultar      = "No fue posible consultar las solicitudes del proveedor"
	msgListadoProveedorConfig         = "El servicio de consulta de proveedores no está configurado correctamente"
)

// Estados de postulación que pertenecen a la máquina de estados acordada.
var estadosPostulacionProveedor = map[string]bool{
	EstadoPostulacionBorrador:            true,
	EstadoPostulacionVencida:             true,
	EstadoPostulacionOfertaEnviada:       true,
	EstadoPostulacionPendienteAjuste:     true,
	EstadoPostulacionAjusteConfirmado:    true,
	EstadoPostulacionSinAjusteConfirmado: true,
	EstadoPostulacionEnEvaluacion:        true,
	EstadoPostulacionNoAdjudicada:        true,
	EstadoPostulacionAdjudicada:          true,
	EstadoPostulacionNoAdjudicadaConf:    true,
	EstadoPostulacionAdjudicadaConf:      true,
}

var gruposEstadoPostulacionProveedor = map[string]map[string]bool{
	GrupoProveedorTodas:             {},
	GrupoProveedorPorResponder:      {EstadoPostulacionBorrador: true},
	GrupoProveedorConModificaciones: {EstadoPostulacionPendienteAjuste: true},
	GrupoProveedorRespondidas: {
		EstadoPostulacionOfertaEnviada:       true,
		EstadoPostulacionAjusteConfirmado:    true,
		EstadoPostulacionSinAjusteConfirmado: true,
		EstadoPostulacionEnEvaluacion:        true,
	},
	GrupoProveedorCerradas: {
		EstadoPostulacionVencida:          true,
		EstadoPostulacionNoAdjudicada:     true,
		EstadoPostulacionAdjudicada:       true,
		EstadoPostulacionNoAdjudicadaConf: true,
		EstadoPostulacionAdjudicadaConf:   true,
	},
}

// SolicitudProveedorFiltros contiene los filtros y la paginación del listado
// del proveedor ya normalizados desde el controller.
type SolicitudProveedorFiltros struct {
	Vigencia        *int
	UnidadEjecutora *int
	Dependencia     *int
	Estado          string
	Tipo            string
	Busqueda        string
	Grupo           string
	Orden           string
	Pagina          int
	Tamanio         int
}

// ListarProveedor consulta las invitaciones activas de los proveedores
// asociados al tercero y devuelve la versión vigente de cada solicitud con el
// estado de postulación derivado para ese proveedor.
func (s *SolicitudListadoService) ListarProveedor(ctx context.Context, terceroID int, filtros SolicitudProveedorFiltros) (models.SolicitudListadoProveedorData, error) {
	if terceroID <= 0 {
		return models.SolicitudListadoProveedorData{}, errorSolicitud(http.StatusBadRequest, msgListadoTerceroInvalido, nil)
	}
	if err := s.validarFiltrosProveedor(filtros); err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}
	if filtros.Tamanio == 0 {
		filtros.Tamanio = tamanioListadoPorDefecto
	}
	filtros.Tipo = strings.TrimSpace(strings.ToUpper(filtros.Tipo))
	filtros.Busqueda = strings.TrimSpace(filtros.Busqueda)
	filtros.Estado = strings.TrimSpace(strings.ToUpper(filtros.Estado))
	filtros.Grupo = strings.TrimSpace(strings.ToLower(filtros.Grupo))
	filtros.Orden = strings.TrimSpace(strings.ToLower(filtros.Orden))

	resultado := models.SolicitudListadoProveedorData{
		Pagina:        filtros.Pagina,
		TamanioPagina: filtros.Tamanio,
		Conteos:       conteosProveedorVacios(),
		Data:          []models.SolicitudListadoProveedorItem{},
	}

	proveedorIDs, err := listarProveedoresActivosPorTercero(ctx, terceroID)
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}
	if len(proveedorIDs) == 0 {
		return resultado, nil
	}

	invitacionesProveedor, err := listarInvitacionesDeProveedores(ctx, proveedorIDs)
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}
	if len(invitacionesProveedor) == 0 {
		return resultado, nil
	}
	raicesProveedor := make([]int, 0, len(invitacionesProveedor))
	raizAInvitacion := make(map[int]invitacionProveedorCRUD, len(invitacionesProveedor))
	for _, inv := range invitacionesProveedor {
		if inv.MstSolicitudCotizacionId == nil || inv.MstSolicitudCotizacionId.Id <= 0 {
			continue
		}
		raizID := inv.MstSolicitudCotizacionId.Id
		raicesProveedor = append(raicesProveedor, raizID)
		// Ordenadas por Id ascendente: si hay más de una relación activa se
		// conserva la más reciente para la misma raíz.
		raizAInvitacion[raizID] = inv
	}
	if len(raicesProveedor) == 0 {
		return resultado, nil
	}

	tipoID, err := s.resolverTipoFiltro(ctx, filtros.Tipo)
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}

	versiones, err := listarVersionesVigentesDeRaices(ctx, raicesProveedor, filtros, tipoID)
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}
	if len(versiones) == 0 {
		return resultado, nil
	}

	estadosSolicitud, err := s.resolverCatalogo(ctx, strings.TrimSpace(s.config.TipoParametroEstadoSolicitud))
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}
	tipos, err := s.resolverCatalogo(ctx, tipoCatalogoClasificacion)
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}
	estadosPostulacion, estadoPostulacionIDPorCodigo := s.resolverCatalogoPostulacionOpcional(ctx)

	versionesRaiz := make([]int, 0, len(versiones))
	for _, v := range versiones {
		if v.MstSolicitudCotizacionId != nil && v.MstSolicitudCotizacionId.Id > 0 {
			versionesRaiz = append(versionesRaiz, v.MstSolicitudCotizacionId.Id)
		}
	}
	relacionesRaiz, err := listarRelacionesDeRaices(ctx, versionesRaiz)
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}
	ofertasPorInvitacion, versionesOfertaPorOferta, err := listarOfertasYVersiones(ctx, relacionesRaiz)
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}
	decisionesPorInvitacion, err := listarDecisiones(ctx, relacionesRaiz)
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}
	fechasAdjudicacion, err := listarFechasAdjudicacion(ctx, versiones, estadosSolicitud)
	if err != nil {
		return models.SolicitudListadoProveedorData{}, err
	}

	festivos := s.festivosParaFechas(ctx, fechasAdjudicacion)
	ahora := s.ahora()

	type filaDerivada struct {
		item   models.SolicitudListadoProveedorItem
		raizID int
	}
	filas := make([]filaDerivada, 0, len(versiones))
	for _, hist := range versiones {
		if hist.Id <= 0 || hist.MstSolicitudCotizacionId == nil || hist.MstSolicitudCotizacionId.Id <= 0 {
			continue
		}
		raizID := hist.MstSolicitudCotizacionId.Id
		inv, ok := raizAInvitacion[raizID]
		if !ok {
			continue
		}
		estadoSolicitud := estadosSolicitud[hist.EstadoId]
		if !estadoSolicitudVisibleProveedor(estadoSolicitud) {
			continue
		}

		invitacionesDeRaiz := relacionesRaiz[raizID]
		var ofertaID int
		var versionOferta *versionOfertaProveedorCRUD
		for _, rel := range invitacionesDeRaiz {
			if rel.Id != inv.Id {
				continue
			}
			if id, existe := ofertasPorInvitacion[rel.Id]; existe {
				ofertaID = id
				versionOferta = versionesOfertaPorOferta[id]
			}
			break
		}
		if ofertaID == 0 {
			if id, existe := ofertasPorInvitacion[inv.Id]; existe {
				ofertaID = id
				versionOferta = versionesOfertaPorOferta[id]
			}
		}

		estadoPostulacion, baseAdjudicacion := derivarEstadoPostulacion(
			estadoSolicitud,
			hist.FechaCierre,
			ofertaID > 0 && versionOferta != nil,
			estadoPostulacionPersistido(versionOferta, estadosPostulacion),
			hayDecisionParaInvitacion(decisionesPorInvitacion, inv.Id),
			hayDecisionEnRaiz(decisionesPorInvitacion, invitacionesDeRaiz),
			ahora,
		)
		if filtros.Estado != "" && estadoPostulacion != filtros.Estado {
			continue
		}
		resultado.Conteos[GrupoProveedorTodas]++
		resultado.Conteos[grupoDeEstadoPostulacion(estadoPostulacion)]++
		if !cumpleGrupoProveedor(filtros.Grupo, estadoPostulacion) {
			continue
		}

		fechaAdjudicacion := fechasAdjudicacion[hist.Id]
		var fechaLimite *string
		if baseAdjudicacion && fechaAdjudicacion != nil {
			if estadoPostulacion == EstadoPostulacionNoAdjudicada &&
				s.config.DiasObservacionNoAdjudicada > 0 {
				fechaLimite = calcularLimiteCalendario(*fechaAdjudicacion,
					s.config.DiasObservacionNoAdjudicada)
			}
			if estadoPostulacion == EstadoPostulacionAdjudicada &&
				s.config.DiasHabilesObservacionAdjudicada > 0 {
				fechaLimite = calcularLimiteHabiles(*fechaAdjudicacion,
					s.config.DiasHabilesObservacionAdjudicada, festivos)
			}
		}

		item := models.SolicitudListadoProveedorItem{
			Id:                       hist.Id,
			SolicitudId:              raizID,
			InvitacionId:             inv.Id,
			ProveedorId:              inv.ProveedorId,
			NumeroSolicitud:          hist.NumeroSolicitud,
			Vigencia:                 hist.Vigencia,
			UnidadEjecutoraId:        hist.UnidadEjecutoraId,
			Titulo:                   hist.Titulo,
			FechaApertura:            hist.FechaApertura,
			FechaCierre:              hist.FechaCierre,
			DependenciaSolicitanteId: hist.DependenciaSolicitanteId,
			OrdenadorGastoId:         hist.OrdenadorGastoId,
			TipoBienServicioId:       hist.TipoBienServicioId,
			Tipo:                     tipoDeCatalogo(tipos, hist.TipoBienServicioId),
			EstadoId:                 hist.EstadoId,
			Estado:                   estadoSolicitud,
			EstadoPostulacionId:      estadoPostulacionIDPorCodigo[estadoPostulacion],
			EstadoPostulacion:        estadoPostulacion,
			FechaAdjudicacion:        fechaAdjudicacion,
			FechaLimiteObservaciones: fechaLimite,
			FechaModificacion:        hist.FechaModificacion,
		}
		filas = append(filas, filaDerivada{item: item, raizID: raizID})
	}

	ordenAscendente := filtros.Orden == "asc"
	sort.SliceStable(filas, func(i, j int) bool {
		if filas[i].raizID != filas[j].raizID {
			if ordenAscendente {
				return filas[i].raizID < filas[j].raizID
			}
			return filas[i].raizID > filas[j].raizID
		}
		if ordenAscendente {
			return filas[i].item.Id < filas[j].item.Id
		}
		return filas[i].item.Id > filas[j].item.Id
	})

	resultado.Total = int64(len(filas))
	inicio := filtros.Pagina * filtros.Tamanio
	if inicio >= len(filas) {
		return resultado, nil
	}
	fin := inicio + filtros.Tamanio
	if fin > len(filas) {
		fin = len(filas)
	}
	for _, fila := range filas[inicio:fin] {
		resultado.Data = append(resultado.Data, fila.item)
	}
	return resultado, nil
}

func (s *SolicitudListadoService) validarFiltrosProveedor(filtros SolicitudProveedorFiltros) error {
	if filtros.Vigencia != nil && *filtros.Vigencia <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgListadoVigenciaInvalida, nil)
	}
	if filtros.UnidadEjecutora != nil && *filtros.UnidadEjecutora <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgListadoUnidadInvalida, nil)
	}
	if filtros.Dependencia != nil && *filtros.Dependencia <= 0 {
		return errorSolicitud(http.StatusBadRequest, msgListadoDependenciaInvalida, nil)
	}
	estado := strings.TrimSpace(strings.ToUpper(filtros.Estado))
	if estado != "" && !estadosPostulacionProveedor[estado] {
		return errorSolicitud(http.StatusBadRequest, msgListadoEstadoProveedorInvalido, nil)
	}
	tipo := strings.TrimSpace(strings.ToUpper(filtros.Tipo))
	if tipo != "" && tipo != codigoClasificacionBien &&
		tipo != codigoClasificacionServicio && tipo != codigoClasificacionMixta {
		return errorSolicitud(http.StatusBadRequest, msgListadoTipoInvalido, nil)
	}
	grupo := strings.TrimSpace(strings.ToLower(filtros.Grupo))
	if grupo != "" {
		if _, ok := gruposEstadoPostulacionProveedor[grupo]; !ok {
			return errorSolicitud(http.StatusBadRequest, msgListadoGrupoProveedorInvalido, nil)
		}
	}
	orden := strings.TrimSpace(strings.ToLower(filtros.Orden))
	if orden != "" && orden != "asc" && orden != "desc" {
		return errorSolicitud(http.StatusBadRequest, msgListadoOrdenProveedorInvalido, nil)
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

func (s *SolicitudListadoService) ahora() time.Time {
	if s.config.Ahora != nil {
		return s.config.Ahora()
	}
	return time.Now()
}

func (s *SolicitudListadoService) resolverCatalogoPostulacionOpcional(ctx context.Context) (map[int]string, map[string]int) {
	tipo := strings.TrimSpace(s.config.TipoParametroEstadoPostulacion)
	porID := map[int]string{}
	porCodigo := map[string]int{}
	if tipo == "" || s.parametros == nil {
		return porID, porCodigo
	}
	valores, err := s.parametros.ResolverCatalogo(ctx, tipo)
	if err != nil {
		if !errors.Is(err, errParametroNoEncontrado) {
			logs.Warning("listado proveedor: no se pudo consultar el catálogo opcional %s: %v", tipo, err)
		}
		return porID, porCodigo
	}
	for id, codigo := range valores {
		codigo = strings.ToUpper(strings.TrimSpace(codigo))
		if id <= 0 || !estadosPostulacionProveedor[codigo] {
			continue
		}
		porID[id] = codigo
		if _, existe := porCodigo[codigo]; !existe {
			porCodigo[codigo] = id
		}
	}
	return porID, porCodigo
}

// ── Formas del CRUD utilizadas por el listado del proveedor ─────────────────

type proveedorActivoCRUD struct {
	Id        int  `json:"Id"`
	TerceroId *int `json:"TerceroId"`
	Activo    bool `json:"Activo"`
}

type invitacionProveedorCRUD struct {
	Id                       int         `json:"Id"`
	MstSolicitudCotizacionId *referencia `json:"MstSolicitudCotizacionId"`
	ProveedorId              int         `json:"ProveedorId"`
	Activo                   bool        `json:"Activo"`
}

type ofertaProveedorCRUD struct {
	Id                                int         `json:"Id"`
	RelSolicitudCotizacionProveedorId *referencia `json:"RelSolicitudCotizacionProveedorId"`
	Activo                            bool        `json:"Activo"`
}

type versionOfertaProveedorCRUD struct {
	Id              int         `json:"Id"`
	MstCotizacionId *referencia `json:"MstCotizacionId"`
	EstadoId        int         `json:"EstadoId"`
	FechaEnvio      *string     `json:"FechaEnvio"`
	RegistroActual  bool        `json:"RegistroActual"`
	Activo          bool        `json:"Activo"`
}

type decisionProveedorCRUD struct {
	Id                                int         `json:"Id"`
	RelSolicitudCotizacionProveedorId *referencia `json:"RelSolicitudCotizacionProveedorId"`
	ResultadoId                       int         `json:"ResultadoId"`
	FechaCreacion                     *string     `json:"FechaCreacion"`
	Activo                            bool        `json:"Activo"`
}

type eventoEstadoSolicitudProveedorCRUD struct {
	Id                           int         `json:"Id"`
	EstadoHistId                 int         `json:"EstadoHistId"`
	HistMstSolicitudCotizacionId *referencia `json:"HistMstSolicitudCotizacionId"`
	FechaCreacion                *string     `json:"FechaCreacion"`
	Activo                       bool        `json:"Activo"`
}

func listarProveedoresActivosPorTercero(ctx context.Context, terceroID int) ([]int, error) {
	var raw json.RawMessage
	filtros := url.Values{
		"query":  {fmt.Sprintf("TerceroId:%d,Activo:true", terceroID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	}
	ok, status, err := GetAllProveedores(ctx, "proveedor", filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return []int{}, nil
		}
		return nil, errorSolicitud(http.StatusBadGateway, msgListadoProveedorConsultar, err)
	}
	lista, err := decodeAPIListWithTotal[proveedorActivoCRUD](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgListadoProveedorConsultar, err)
	}
	ids := make([]int, 0, len(lista.Data))
	for _, p := range lista.Data {
		if p.Id <= 0 || !p.Activo || (p.TerceroId != nil && *p.TerceroId != terceroID) {
			continue
		}
		ids = append(ids, p.Id)
	}
	return ids, nil
}

func listarInvitacionesDeProveedores(ctx context.Context, proveedorIDs []int) ([]invitacionProveedorCRUD, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("ProveedorId__in:%s,Activo:true,MstSolicitudCotizacionId__Activo:true",
			unirIDs(proveedorIDs))},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	}
	lista, err := listarCRUDProveedor[invitacionProveedorCRUD](ctx, "rel_solicitud_cotizacion_proveedor", filtros)
	if err != nil {
		return nil, err
	}
	return lista, nil
}

func listarVersionesVigentesDeRaices(ctx context.Context, raices []int, filtros SolicitudProveedorFiltros, tipoID int) ([]histSolicitud, error) {
	queryBase := "RegistroActual:true,Activo:true,MstSolicitudCotizacionId__Activo:true"
	if filtros.Vigencia != nil {
		queryBase += fmt.Sprintf(",Vigencia:%d", *filtros.Vigencia)
	}
	if filtros.UnidadEjecutora != nil {
		queryBase += fmt.Sprintf(",UnidadEjecutoraId:%d", *filtros.UnidadEjecutora)
	}
	if filtros.Dependencia != nil {
		queryBase += fmt.Sprintf(",DependenciaSolicitanteId:%d", *filtros.Dependencia)
	}
	if tipoID > 0 {
		queryBase += fmt.Sprintf(",TipoBienServicioId:%d", tipoID)
	}
	if filtros.Busqueda != "" {
		texto := strings.ReplaceAll(filtros.Busqueda, "|", `\|`)
		queryBase += ",Titulo__icontains:" + texto
	}

	var resultado []histSolicitud
	for _, lote := range dividirEnLotes(raices, tamanoLoteIDsProveedor) {
		query := fmt.Sprintf("MstSolicitudCotizacionId__Id__in:%s,%s", unirIDs(lote), queryBase)
		parametros := url.Values{
			"query":  {query},
			"sortby": {"Id"},
			"order":  {"desc"},
			"limit":  {"0"},
		}
		lista, err := listarCRUDProveedor[histSolicitud](ctx, endpointHistSolicitud, parametros)
		if err != nil {
			return nil, err
		}
		for _, h := range lista {
			if h.Id <= 0 || h.MstSolicitudCotizacionId == nil || h.MstSolicitudCotizacionId.Id <= 0 {
				continue
			}
			resultado = append(resultado, h)
		}
	}
	return resultado, nil
}

func listarRelacionesDeRaices(ctx context.Context, raices []int) (map[int][]invitacionProveedorCRUD, error) {
	resultado := map[int][]invitacionProveedorCRUD{}
	if len(raices) == 0 {
		return resultado, nil
	}
	ids := idsUnicos(raices)
	for _, lote := range dividirEnLotes(ids, tamanoLoteIDsProveedor) {
		filtros := url.Values{
			"query":  {fmt.Sprintf("MstSolicitudCotizacionId__Id__in:%s,Activo:true", unirIDs(lote))},
			"sortby": {"Id"},
			"order":  {"asc"},
			"limit":  {"0"},
		}
		lista, err := listarCRUDProveedor[invitacionProveedorCRUD](ctx, "rel_solicitud_cotizacion_proveedor", filtros)
		if err != nil {
			return nil, err
		}
		for _, inv := range lista {
			if inv.Id <= 0 || !inv.Activo || inv.MstSolicitudCotizacionId == nil || inv.MstSolicitudCotizacionId.Id <= 0 {
				continue
			}
			raizID := inv.MstSolicitudCotizacionId.Id
			resultado[raizID] = append(resultado[raizID], inv)
		}
	}
	return resultado, nil
}

func listarOfertasYVersiones(ctx context.Context, relaciones map[int][]invitacionProveedorCRUD) (map[int]int, map[int]*versionOfertaProveedorCRUD, error) {
	ofertasPorInvitacion := map[int]int{}
	versionesPorOferta := map[int]*versionOfertaProveedorCRUD{}
	invitacionIDs := []int{}
	for _, lista := range relaciones {
		for _, inv := range lista {
			invitacionIDs = append(invitacionIDs, inv.Id)
		}
	}
	invitacionIDs = idsUnicos(invitacionIDs)
	if len(invitacionIDs) == 0 {
		return ofertasPorInvitacion, versionesPorOferta, nil
	}

	ofertaIDs := []int{}
	for _, lote := range dividirEnLotes(invitacionIDs, tamanoLoteIDsProveedor) {
		filtros := url.Values{
			"query":  {fmt.Sprintf("RelSolicitudCotizacionProveedorId__Id__in:%s,Activo:true", unirIDs(lote))},
			"sortby": {"Id"},
			"order":  {"asc"},
			"limit":  {"0"},
		}
		lista, err := listarCRUDProveedor[ofertaProveedorCRUD](ctx, "mst_cotizacion", filtros)
		if err != nil {
			return nil, nil, err
		}
		for _, oferta := range lista {
			if oferta.Id <= 0 || !oferta.Activo || oferta.RelSolicitudCotizacionProveedorId == nil ||
				oferta.RelSolicitudCotizacionProveedorId.Id <= 0 {
				continue
			}
			invID := oferta.RelSolicitudCotizacionProveedorId.Id
			if _, existe := ofertasPorInvitacion[invID]; !existe {
				ofertasPorInvitacion[invID] = oferta.Id
				ofertaIDs = append(ofertaIDs, oferta.Id)
			}
		}
	}
	ofertaIDs = idsUnicos(ofertaIDs)
	if len(ofertaIDs) == 0 {
		return ofertasPorInvitacion, versionesPorOferta, nil
	}

	for _, lote := range dividirEnLotes(ofertaIDs, tamanoLoteIDsProveedor) {
		filtros := url.Values{
			"query":  {fmt.Sprintf("MstCotizacionId__Id__in:%s,RegistroActual:true,Activo:true", unirIDs(lote))},
			"sortby": {"Id"},
			"order":  {"desc"},
			"limit":  {"0"},
		}
		lista, err := listarCRUDProveedor[versionOfertaProveedorCRUD](ctx, "hist_mst_cotizacion", filtros)
		if err != nil {
			return nil, nil, err
		}
		for i := range lista {
			v := lista[i]
			if v.Id <= 0 || !v.Activo || !v.RegistroActual ||
				v.MstCotizacionId == nil || v.MstCotizacionId.Id <= 0 {
				continue
			}
			// Se ordena por Id descendente: se conserva la versión vigente más reciente.
			if _, existe := versionesPorOferta[v.MstCotizacionId.Id]; !existe {
				copia := v
				versionesPorOferta[v.MstCotizacionId.Id] = &copia
			}
		}
	}
	return ofertasPorInvitacion, versionesPorOferta, nil
}

func listarDecisiones(ctx context.Context, relaciones map[int][]invitacionProveedorCRUD) (map[int]decisionProveedorCRUD, error) {
	resultado := map[int]decisionProveedorCRUD{}
	invitacionIDs := []int{}
	for _, lista := range relaciones {
		for _, inv := range lista {
			invitacionIDs = append(invitacionIDs, inv.Id)
		}
	}
	invitacionIDs = idsUnicos(invitacionIDs)
	if len(invitacionIDs) == 0 {
		return resultado, nil
	}
	for _, lote := range dividirEnLotes(invitacionIDs, tamanoLoteIDsProveedor) {
		filtros := url.Values{
			"query":  {fmt.Sprintf("RelSolicitudCotizacionProveedorId__Id__in:%s,Activo:true", unirIDs(lote))},
			"sortby": {"Id"},
			"order":  {"asc"},
			"limit":  {"0"},
		}
		lista, err := listarCRUDProveedor[decisionProveedorCRUD](ctx, "decision_solicitante", filtros)
		if err != nil {
			return nil, err
		}
		for _, decision := range lista {
			if decision.Id <= 0 || !decision.Activo ||
				decision.RelSolicitudCotizacionProveedorId == nil ||
				decision.RelSolicitudCotizacionProveedorId.Id <= 0 {
				continue
			}
			invID := decision.RelSolicitudCotizacionProveedorId.Id
			resultado[invID] = decision
		}
	}
	return resultado, nil
}

func listarFechasAdjudicacion(ctx context.Context, versiones []histSolicitud, estadosSolicitud map[int]string) (map[int]*string, error) {
	resultado := map[int]*string{}
	versionIDs := make([]int, 0, len(versiones))
	for _, v := range versiones {
		if v.Id > 0 {
			versionIDs = append(versionIDs, v.Id)
		}
	}
	versionIDs = idsUnicos(versionIDs)
	if len(versionIDs) == 0 {
		return resultado, nil
	}
	for _, lote := range dividirEnLotes(versionIDs, tamanoLoteIDsProveedor) {
		filtros := url.Values{
			"query":  {fmt.Sprintf("HistMstSolicitudCotizacionId__Id__in:%s,Activo:true", unirIDs(lote))},
			"sortby": {"Id"},
			"order":  {"asc"},
			"limit":  {"0"},
		}
		lista, err := listarCRUDProveedor[eventoEstadoSolicitudProveedorCRUD](ctx, endpointEstadoHistorial, filtros)
		if err != nil {
			return nil, err
		}
		for _, evento := range lista {
			if evento.Id <= 0 || !evento.Activo || evento.FechaCreacion == nil ||
				evento.HistMstSolicitudCotizacionId == nil ||
				evento.HistMstSolicitudCotizacionId.Id <= 0 {
				continue
			}
			codigo := strings.ToUpper(strings.TrimSpace(estadosSolicitud[evento.EstadoHistId]))
			if codigo != "ADJUDICADA_COT" && codigo != "VALIDADA" {
				continue
			}
			versionID := evento.HistMstSolicitudCotizacionId.Id
			fecha := *evento.FechaCreacion
			resultado[versionID] = &fecha
		}
	}
	return resultado, nil
}

func listarCRUDProveedor[T any](ctx context.Context, endpoint string, filtros url.Values) ([]T, error) {
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpoint, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return []T{}, nil
		}
		return nil, errorSolicitud(http.StatusBadGateway, msgListadoProveedorConsultar, err)
	}
	lista, err := decodeAPIListWithTotal[T](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgListadoProveedorConsultar, err)
	}
	return lista.Data, nil
}

const tamanoLoteIDsProveedor = 50

func dividirEnLotes(ids []int, tamano int) [][]int {
	if len(ids) == 0 {
		return nil
	}
	lotes := make([][]int, 0, (len(ids)+tamano-1)/tamano)
	for inicio := 0; inicio < len(ids); inicio += tamano {
		fin := inicio + tamano
		if fin > len(ids) {
			fin = len(ids)
		}
		lotes = append(lotes, ids[inicio:fin])
	}
	return lotes
}

func idsUnicos(ids []int) []int {
	vistos := map[int]bool{}
	resultado := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || vistos[id] {
			continue
		}
		vistos[id] = true
		resultado = append(resultado, id)
	}
	return resultado
}

func unirIDs(ids []int) string {
	partes := make([]string, 0, len(ids))
	for _, id := range ids {
		partes = append(partes, strconv.Itoa(id))
	}
	return strings.Join(partes, "|")
}

func estadoPostulacionPersistido(version *versionOfertaProveedorCRUD, catalogo map[int]string) string {
	if version == nil || version.EstadoId <= 0 {
		return ""
	}
	codigo := strings.ToUpper(strings.TrimSpace(catalogo[version.EstadoId]))
	if estadosPostulacionProveedor[codigo] {
		return codigo
	}
	return ""
}

func hayDecisionParaInvitacion(decisiones map[int]decisionProveedorCRUD, invitacionID int) bool {
	_, ok := decisiones[invitacionID]
	return ok
}

func hayDecisionEnRaiz(decisiones map[int]decisionProveedorCRUD, invitaciones []invitacionProveedorCRUD) bool {
	for _, inv := range invitaciones {
		if _, ok := decisiones[inv.Id]; ok {
			return true
		}
	}
	return false
}

func estadoSolicitudVisibleProveedor(codigo string) bool {
	switch strings.ToUpper(strings.TrimSpace(codigo)) {
	case "BORRADOR", "BORRADOR_COT", "CANCELADA", "CANCELADA_COT":
		return false
	default:
		return true
	}
}

func derivarEstadoPostulacion(
	estadoSolicitud string,
	fechaCierre *string,
	tieneOferta bool,
	estadoPersistido string,
	decisionProveedor bool,
	decisionEnRaiz bool,
	ahora time.Time,
) (estado string, baseAdjudicacion bool) {
	codigo := strings.ToUpper(strings.TrimSpace(estadoSolicitud))
	abierta := esEstadoRecepcionProveedor(codigo) && !fechaCierreVencida(fechaCierre, ahora)

	if estadoPersistido != "" {
		return estadoPersistido, esEstadoPostAdjudicacion(estadoPersistido)
	}
	if !tieneOferta {
		if abierta {
			return EstadoPostulacionBorrador, false
		}
		return EstadoPostulacionVencida, false
	}
	if abierta {
		return EstadoPostulacionOfertaEnviada, false
	}
	if esEstadoAdjudicacionProveedor(codigo) {
		if decisionProveedor {
			return EstadoPostulacionAdjudicada, true
		}
		if decisionEnRaiz {
			return EstadoPostulacionNoAdjudicada, true
		}
		return EstadoPostulacionEnEvaluacion, false
	}
	if esEstadoConfirmadoProveedor(codigo) {
		if decisionProveedor {
			return EstadoPostulacionAdjudicadaConf, true
		}
		if decisionEnRaiz {
			return EstadoPostulacionNoAdjudicadaConf, true
		}
		return EstadoPostulacionEnEvaluacion, false
	}
	if esEstadoDesiertoProveedor(codigo) {
		return EstadoPostulacionNoAdjudicadaConf, true
	}
	if esEstadoEvaluacionProveedor(codigo) || esEstadoRecepcionProveedor(codigo) {
		return EstadoPostulacionEnEvaluacion, false
	}
	return EstadoPostulacionEnEvaluacion, false
}

func esEstadoRecepcionProveedor(codigo string) bool {
	switch codigo {
	case "ENVIADA_PROV_COT", "ENVIADA_PROV_MOD_COT", "MODIFICANDO_SOL_COT",
		"EN_REVISION_ORD_COT", "MODIF_RECHAZADA_COT", "PUBLICADA", "ABIERTA":
		return true
	default:
		return false
	}
}

func esEstadoEvaluacionProveedor(codigo string) bool {
	switch codigo {
	case "EN_EVALUACION_COT", "APROBACION_ORD_COT", "EN_EVALUACION", "CERRADA":
		return true
	default:
		return false
	}
}

func esEstadoAdjudicacionProveedor(codigo string) bool {
	switch codigo {
	case "ADJUDICADA_COT", "OBS_ADJUDICACION_COT", "SELECCIONADA", "VALIDADA":
		return true
	default:
		return false
	}
}

func esEstadoConfirmadoProveedor(codigo string) bool {
	return codigo == "ADJUDICADA_CONF_COT"
}

func esEstadoDesiertoProveedor(codigo string) bool {
	return codigo == "DESIERTA_COT" || codigo == "DESIERTA"
}

func esEstadoPostAdjudicacion(codigo string) bool {
	switch codigo {
	case EstadoPostulacionNoAdjudicada, EstadoPostulacionAdjudicada,
		EstadoPostulacionNoAdjudicadaConf, EstadoPostulacionAdjudicadaConf:
		return true
	default:
		return false
	}
}

func cumpleGrupoProveedor(grupo, estado string) bool {
	if grupo == "" || grupo == GrupoProveedorTodas {
		return true
	}
	permitidos, ok := gruposEstadoPostulacionProveedor[grupo]
	return ok && permitidos[estado]
}

func grupoDeEstadoPostulacion(estado string) string {
	for grupo, permitidos := range gruposEstadoPostulacionProveedor {
		if grupo == GrupoProveedorTodas {
			continue
		}
		if permitidos[estado] {
			return grupo
		}
	}
	return GrupoProveedorCerradas
}

func conteosProveedorVacios() map[string]int64 {
	return map[string]int64{
		GrupoProveedorTodas:             0,
		GrupoProveedorPorResponder:      0,
		GrupoProveedorRespondidas:       0,
		GrupoProveedorConModificaciones: 0,
		GrupoProveedorCerradas:          0,
	}
}

var zonaColombiaProveedor = func() *time.Location {
	if z, err := time.LoadLocation("America/Bogota"); err == nil {
		return z
	}
	return time.FixedZone("COT", -5*60*60)
}()

func fechaCierreVencida(fecha *string, ahora time.Time) bool {
	if fecha == nil {
		return false
	}
	texto := strings.TrimSpace(*fecha)
	if len(texto) < 10 {
		return false
	}
	dia, err := time.ParseInLocation("2006-01-02", texto[:10], zonaColombiaProveedor)
	if err != nil {
		return false
	}
	return !ahora.In(zonaColombiaProveedor).Before(dia.AddDate(0, 0, 1))
}

func parseFechaProveedor(texto string) (time.Time, bool) {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		var (
			fecha time.Time
			err   error
		)
		if strings.Contains(layout, "Z07") {
			fecha, err = time.Parse(layout, texto)
		} else {
			fecha, err = time.ParseInLocation(layout, texto, zonaColombiaProveedor)
		}
		if err == nil {
			return fecha.In(zonaColombiaProveedor), true
		}
	}
	return time.Time{}, false
}

func formatearFechaLimite(fecha time.Time) string {
	finDia := time.Date(fecha.Year(), fecha.Month(), fecha.Day(), 23, 59, 59, 0, zonaColombiaProveedor)
	return finDia.Format(time.RFC3339)
}

func calcularLimiteCalendario(fechaBase string, dias int) *string {
	base, ok := parseFechaProveedor(fechaBase)
	if !ok || dias <= 0 {
		return nil
	}
	limite := formatearFechaLimite(base.AddDate(0, 0, dias))
	return &limite
}

func calcularLimiteHabiles(fechaBase string, dias int, festivos map[string]bool) *string {
	base, ok := parseFechaProveedor(fechaBase)
	if !ok || dias <= 0 {
		return nil
	}
	actual := time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, zonaColombiaProveedor)
	restantes := dias
	for restantes > 0 {
		actual = actual.AddDate(0, 0, 1)
		if actual.Weekday() == time.Saturday || actual.Weekday() == time.Sunday {
			continue
		}
		if festivos != nil && festivos[actual.Format("2006-01-02")] {
			continue
		}
		restantes--
	}
	limite := formatearFechaLimite(actual)
	return &limite
}

func (s *SolicitudListadoService) festivosParaFechas(ctx context.Context, fechas map[int]*string) map[string]bool {
	if s.config.DiasHabilesObservacionAdjudicada <= 0 ||
		strings.TrimSpace(s.config.CalendarioFestivosURL) == "" {
		return nil
	}
	anios := map[int]bool{}
	for _, fecha := range fechas {
		if fecha == nil {
			continue
		}
		if base, ok := parseFechaProveedor(*fecha); ok {
			anios[base.Year()] = true
			anios[base.AddDate(0, 0, 40).Year()] = true
		}
	}
	if len(anios) == 0 {
		return nil
	}
	festivos := map[string]bool{}
	for anio := range anios {
		urlFestivos := strings.TrimRight(strings.TrimSpace(s.config.CalendarioFestivosURL), "/") +
			"/" + strconv.Itoa(anio) + "/CO"
		var respuesta []struct {
			Date string `json:"date"`
		}
		status, err := request.GetWithContext(ctx, urlFestivos, &respuesta)
		if err != nil {
			logs.Warning("listado proveedor: no se pudo consultar el calendario de festivos %d (status=%d): %v",
				anio, status, err)
			continue
		}
		for _, festivo := range respuesta {
			if festivo.Date != "" {
				festivos[festivo.Date] = true
			}
		}
	}
	return festivos
}

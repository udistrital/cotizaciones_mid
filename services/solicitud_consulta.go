package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Límites de la paginación del listado.
const (
	LimiteSolicitudesPorDefecto = 10
	LimiteSolicitudesMaximo     = 100
	largoMaximoBusqueda         = 100
)

// patronNumeroSolicitud limita el filtro numero a caracteres que no alteran
// la sintaxis de query del CRUD (la coma, los dos puntos y | sí la alteran).
var patronNumeroSolicitud = regexp.MustCompile(`^[A-Za-z0-9_-]{1,50}$`)

// Mensajes públicos del listado de solicitudes.
const (
	msgListarSolicitudes       = "No fue posible consultar las solicitudes de cotización"
	msgLimiteInvalido          = "limit debe ser un entero entre 1 y 100"
	msgOffsetInvalido          = "offset debe ser un entero mayor o igual a 0"
	msgVigenciaListadoInvalida = "vigencia debe ser un año válido"
	msgEstadoFiltroInvalido    = "estado no es un código de estado válido"
	msgBusquedaMuyLarga        = "busqueda no puede superar 100 caracteres"
	msgSolicitudIDFiltro       = "solicitudId debe ser un entero positivo"
	msgNumeroFiltroInvalido    = "numero solo admite letras, dígitos, guiones y guiones bajos (máximo 50)"
	msgListadoSinParametros    = "faltan Parámetros o el tipo de parámetro del estado"
	consultaVersionesVigente   = "RegistroActual:true,Activo:true,MstSolicitudCotizacionId.Activo:true"
)

// SolicitudConsultaService lista las solicitudes de cotización (su versión
// vigente) con el código de su estado.
type SolicitudConsultaService struct {
	tipoParametroEstado string
	parametros          ResolvedorParametros
}

// NewSolicitudConsultaService crea el service del listado. tipoParametroEstado
// es el código del tipo de parámetro de los estados (EST_SOL_COT).
func NewSolicitudConsultaService(tipoParametroEstado string, parametros ResolvedorParametros) *SolicitudConsultaService {
	return &SolicitudConsultaService{tipoParametroEstado: tipoParametroEstado, parametros: parametros}
}

// versionListadoCRUD es la porción de hist_mst_solicitud_cotizacion que usa
// el listado.
type versionListadoCRUD struct {
	Id                       int `json:"Id"`
	MstSolicitudCotizacionId *struct {
		Id     int  `json:"Id"`
		Activo bool `json:"Activo"`
	} `json:"MstSolicitudCotizacionId"`
	NumeroSolicitud          *string `json:"NumeroSolicitud"`
	Vigencia                 *int    `json:"Vigencia"`
	Titulo                   *string `json:"Titulo"`
	FechaApertura            *string `json:"FechaApertura"`
	FechaCierre              *string `json:"FechaCierre"`
	EstadoId                 int     `json:"EstadoId"`
	UnidadEjecutoraId        *int    `json:"UnidadEjecutoraId"`
	DependenciaSolicitanteId *int    `json:"DependenciaSolicitanteId"`
	OrdenadorGastoId         *int    `json:"OrdenadorGastoId"`
	RegistroActual           bool    `json:"RegistroActual"`
	Activo                   bool    `json:"Activo"`
	FechaModificacion        string  `json:"FechaModificacion"`
}

// Listar devuelve una página de solicitudes activas (su versión vigente),
// de la más reciente a la más antigua, con el código de su estado.
func (s *SolicitudConsultaService) Listar(ctx context.Context, filtro models.FiltroSolicitudes) (models.ListadoSolicitudes, error) {
	filtro.Estado = strings.ToUpper(strings.TrimSpace(filtro.Estado))
	filtro.Busqueda = strings.TrimSpace(filtro.Busqueda)
	filtro.Numero = strings.TrimSpace(filtro.Numero)
	if err := validarFiltroSolicitudes(&filtro); err != nil {
		return models.ListadoSolicitudes{}, err
	}
	if s.parametros == nil || s.tipoParametroEstado == "" {
		return models.ListadoSolicitudes{}, errorSolicitud(http.StatusInternalServerError, msgSolicitudNoConfigurada,
			errors.New(msgListadoSinParametros))
	}

	estados, err := resolverEstadosSolicitud(ctx, s.parametros, s.tipoParametroEstado)
	if err != nil {
		return models.ListadoSolicitudes{}, err
	}

	condiciones := []string{consultaVersionesVigente}
	if filtro.Vigencia > 0 {
		condiciones = append(condiciones, fmt.Sprintf("Vigencia:%d", filtro.Vigencia))
	}
	if filtro.Estado != "" {
		estadoID, ok := estados[filtro.Estado]
		if !ok {
			return models.ListadoSolicitudes{}, errorSolicitud(http.StatusBadRequest, msgEstadoFiltroInvalido, nil)
		}
		condiciones = append(condiciones, fmt.Sprintf("EstadoId:%d", estadoID))
	} else {
		// Solo estados de la documentación (#34) que existen en Parámetros: las
		// solicitudes en otros estados (ABIERTA, CERRADA...) no se listan.
		condiciones = append(condiciones, "EstadoId__in:"+idsEstadosOrdenados(estados))
	}
	if texto := textoBusquedaCRUD(filtro.Busqueda); texto != "" {
		condiciones = append(condiciones, "Titulo__icontains:"+texto)
	}
	if filtro.SolicitudId > 0 {
		condiciones = append(condiciones, fmt.Sprintf("MstSolicitudCotizacionId.Id:%d", filtro.SolicitudId))
	}
	if filtro.Numero != "" {
		condiciones = append(condiciones, "NumeroSolicitud:"+filtro.Numero)
	}

	consulta := url.Values{
		"query":  {strings.Join(condiciones, ",")},
		"sortby": {"FechaModificacion,Id"},
		"order":  {"desc,desc"},
		"limit":  {strconv.Itoa(filtro.Limit)},
		"offset": {strconv.Itoa(filtro.Offset)},
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointCabeceraSolicitud, consulta, &raw)
	if !ok {
		// Versiones anteriores del CRUD responden 404 cuando no hay registros.
		if status == http.StatusNotFound {
			return models.ListadoSolicitudes{Solicitudes: []models.SolicitudResumen{}}, nil
		}
		return models.ListadoSolicitudes{}, errorSolicitud(http.StatusBadGateway, msgListarSolicitudes, err)
	}
	lista, err := decodeAPIListWithTotal[versionListadoCRUD](raw)
	if err != nil {
		return models.ListadoSolicitudes{}, errorSolicitud(http.StatusBadGateway, msgListarSolicitudes, err)
	}

	solicitudes := make([]models.SolicitudResumen, 0, len(lista.Data))
	for _, v := range lista.Data {
		// Defensa ante un filtro no aplicado por el CRUD: solo versiones
		// vigentes de solicitudes activas.
		if !v.RegistroActual || !v.Activo || v.MstSolicitudCotizacionId == nil ||
			v.MstSolicitudCotizacionId.Id <= 0 || !v.MstSolicitudCotizacionId.Activo {
			continue
		}
		codigo, conocido := codigoDeEstado(estados, v.EstadoId)
		if !conocido {
			continue
		}
		solicitudes = append(solicitudes, models.SolicitudResumen{
			SolicitudId:              v.MstSolicitudCotizacionId.Id,
			VersionId:                v.Id,
			NumeroSolicitud:          v.NumeroSolicitud,
			Vigencia:                 v.Vigencia,
			Titulo:                   v.Titulo,
			FechaApertura:            v.FechaApertura,
			FechaCierre:              v.FechaCierre,
			EstadoId:                 v.EstadoId,
			EstadoCodigo:             codigo,
			UnidadEjecutoraId:        v.UnidadEjecutoraId,
			DependenciaSolicitanteId: v.DependenciaSolicitanteId,
			OrdenadorGastoId:         v.OrdenadorGastoId,
			FechaModificacion:        v.FechaModificacion,
		})
	}
	if len(solicitudes) > 0 {
		if err := completarNumerosVersion(ctx, solicitudes); err != nil {
			return models.ListadoSolicitudes{}, err
		}
	}
	return models.ListadoSolicitudes{Solicitudes: solicitudes, Total: lista.Total}, nil
}

// completarNumerosVersion consulta en un solo lote las versiones activas de
// las solicitudes de la página y asigna a cada fila vigente su número dentro
// del historial y el total de versiones.
func completarNumerosVersion(ctx context.Context, solicitudes []models.SolicitudResumen) error {
	raices := make([]int, 0, len(solicitudes))
	for _, s := range solicitudes {
		raices = append(raices, s.SolicitudId)
	}
	raices = idsUnicos(raices)
	if len(raices) == 0 {
		return nil
	}
	filtros := url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id__in:%s,Activo:true", unirIDs(raices))},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointCabeceraSolicitud, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return nil
		}
		return errorSolicitud(http.StatusBadGateway, msgListarSolicitudes, err)
	}
	lista, err := decodeAPIListWithTotal[histSolicitud](raw)
	if err != nil {
		return errorSolicitud(http.StatusBadGateway, msgListarSolicitudes, err)
	}
	resumenes := numerarVersionesPorRaiz(lista.Data)
	for i := range solicitudes {
		resumen, ok := resumenes[solicitudes[i].SolicitudId]
		if !ok {
			continue
		}
		solicitudes[i].NumeroVersion = resumen.Numeros[solicitudes[i].VersionId]
		solicitudes[i].CantidadVersiones = resumen.Total
	}
	return nil
}

// validarFiltroSolicitudes aplica los valores por defecto y los límites.
func validarFiltroSolicitudes(filtro *models.FiltroSolicitudes) error {
	if filtro.Limit == 0 {
		filtro.Limit = LimiteSolicitudesPorDefecto
	}
	if filtro.Limit < 1 || filtro.Limit > LimiteSolicitudesMaximo {
		return errorSolicitud(http.StatusBadRequest, msgLimiteInvalido, nil)
	}
	if filtro.Offset < 0 {
		return errorSolicitud(http.StatusBadRequest, msgOffsetInvalido, nil)
	}
	if filtro.Vigencia < 0 || (filtro.Vigencia > 0 && (filtro.Vigencia < 1900 || filtro.Vigencia > 9999)) {
		return errorSolicitud(http.StatusBadRequest, msgVigenciaListadoInvalida, nil)
	}
	if len([]rune(filtro.Busqueda)) > largoMaximoBusqueda {
		return errorSolicitud(http.StatusBadRequest, msgBusquedaMuyLarga, nil)
	}
	if filtro.SolicitudId < 0 {
		return errorSolicitud(http.StatusBadRequest, msgSolicitudIDFiltro, nil)
	}
	if filtro.Numero != "" && !patronNumeroSolicitud.MatchString(filtro.Numero) {
		return errorSolicitud(http.StatusBadRequest, msgNumeroFiltroInvalido, nil)
	}
	return nil
}

// textoBusquedaCRUD adapta el texto a la sintaxis de query del CRUD: la coma
// separa condiciones (se cambia por espacio) y | separa valores (se escapa).
func textoBusquedaCRUD(texto string) string {
	texto = strings.ReplaceAll(texto, ",", " ")
	texto = strings.ReplaceAll(texto, "|", `\|`)
	return strings.Join(strings.Fields(texto), " ")
}

// idsEstadosOrdenados arma la lista de Ids para el filtro EstadoId__in del
// CRUD (separados por |), en orden para que la consulta sea estable.
func idsEstadosOrdenados(estados map[string]int) string {
	ids := make([]int, 0, len(estados))
	for _, id := range estados {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	partes := make([]string, len(ids))
	for i, id := range ids {
		partes[i] = strconv.Itoa(id)
	}
	return strings.Join(partes, "|")
}

package controllers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

const (
	msgListadoPaginaInvalida  = "El parámetro pagina debe ser un entero no negativo"
	msgListadoTamanioInvalido = "El parámetro tamanio debe ser un entero entre 1 y 100"
	msgListadoEstadosInvalido = "El parámetro estados debe contener IDs positivos y distintos separados por |"
)

// SolicitudListadoServicio es lo que el controller de listado necesita de la
// capa de servicios. Es una interfaz para poder probarlo con un fake.
type SolicitudListadoServicio interface {
	ListarSolicitante(ctx context.Context, terceroID int, filtros services.SolicitudListadoFiltros) (models.SolicitudListadoData, error)
	ListarEncargado(ctx context.Context, terceroID int, filtros services.SolicitudListadoFiltros) (models.SolicitudListadoData, error)
	ListarProveedor(ctx context.Context, terceroID int, filtros services.SolicitudProveedorFiltros) (models.SolicitudListadoProveedorData, error)
}

var solicitudListadoServicio SolicitudListadoServicio

// ConfigurarSolicitudListadoService inyecta el service de listado desde main.go.
func ConfigurarSolicitudListadoService(servicio SolicitudListadoServicio) {
	solicitudListadoServicio = servicio
}

// SolicitudListadoController gestiona la consulta paginada de solicitudes de
// cotización por creador o por encargado.
type SolicitudListadoController struct {
	beego.Controller
}

// URLMapping registra los métodos del controlador para NSInclude.
func (c *SolicitudListadoController) URLMapping() {
	c.Mapping("GetAllSolicitante", c.GetAllSolicitante)
	c.Mapping("GetAllEncargado", c.GetAllEncargado)
	c.Mapping("GetAllProveedor", c.GetAllProveedor)
}

// GetAllSolicitante lista las versiones de solicitud creadas por el tercero,
// aplicando filtros y paginación sobre el conjunto elegido por el CRUD.
// @Title GetAll Solicitante
// @Description Lista versiones de solicitudes de cotización creadas por el tercero, con filtros y paginación base 0
// @Description Sin estados, el CRUD prioriza una versión en modificación, revisión y luego la versión vigente; la paginación y Total cuentan versiones seleccionadas.
// @Description Con estados, devuelve todas las versiones activas coincidentes, sin fallback a la versión vigente. El parámetro legado estado se ignora.
// @Param terceroId path int true "Id positivo de 32 bits del tercero creador"
// @Param vigencia query int false "Vigencia entre 1 y 32767"
// @Param unidadEjecutora query int false "Id positivo de 32 bits de la unidad ejecutora en Parámetros"
// @Param estados query string false "IDs positivos de 32 bits y distintos de EST_SOL_COT separados por |; se filtran directamente"
// @Param tipo query string false "Código de clasificación: BIEN, SERVICIO o BIENES_SERVICIOS"
// @Param busqueda query string false "Texto a buscar en el título"
// @Param pagina query int false "Página base 0 (default 0)"
// @Param tamanio query int false "Tamaño de página entre 1 y 100 (default 10)"
// @Success 200 {object} models.SolicitudListadoData
// @Failure 400 parámetro inválido
// @Failure 401 Parámetros rechazó el token
// @Failure 403 sin permiso para consultar Parámetros
// @Failure 500 configuración incompleta
// @Failure 502 cotizaciones_crud o Parámetros no disponibles, o conflicto de integridad en versiones prioritarias
// @router /solicitudes-cotizacion/solicitante/:terceroId [get]
func (c *SolicitudListadoController) GetAllSolicitante() {
	c.listar("solicitante")
}

// GetAllEncargado lista las versiones asignadas al tercero como ordenador del
// gasto, aplicando filtros y paginación sobre el conjunto elegido por el CRUD.
// @Title GetAll Encargado
// @Description Lista versiones de solicitudes de cotización asignadas al tercero como encargado, con filtros y paginación base 0
// @Description Sin estados, el CRUD prioriza una versión en modificación, revisión y luego la versión vigente; la paginación y Total cuentan versiones seleccionadas.
// @Description Con estados, devuelve todas las versiones activas coincidentes, sin fallback a la versión vigente. El parámetro legado estado se ignora.
// @Param terceroId path int true "Id positivo de 32 bits del tercero encargado"
// @Param vigencia query int false "Vigencia entre 1 y 32767"
// @Param unidadEjecutora query int false "Id positivo de 32 bits de la unidad ejecutora en Parámetros"
// @Param estados query string false "IDs positivos de 32 bits y distintos de EST_SOL_COT separados por |; se filtran directamente"
// @Param tipo query string false "Código de clasificación: BIEN, SERVICIO o BIENES_SERVICIOS"
// @Param busqueda query string false "Texto a buscar en el título"
// @Param pagina query int false "Página base 0 (default 0)"
// @Param tamanio query int false "Tamaño de página entre 1 y 100 (default 10)"
// @Success 200 {object} models.SolicitudListadoData
// @Failure 400 parámetro inválido
// @Failure 401 Parámetros rechazó el token
// @Failure 403 sin permiso para consultar Parámetros
// @Failure 500 configuración incompleta
// @Failure 502 cotizaciones_crud o Parámetros no disponibles, o conflicto de integridad en versiones prioritarias
// @router /solicitudes-cotizacion/encargado/:terceroId [get]
func (c *SolicitudListadoController) GetAllEncargado() {
	c.listar("encargado")
}

// GetAllProveedor lista las invitaciones activas de los proveedores asociados
// al tercero, con la versión vigente de cada solicitud y el estado de
// participación derivado para ese proveedor.
// @Title GetAll Proveedor
// @Description Lista las solicitudes de cotización invitadas a los proveedores del tercero, con filtros y paginación base 0
// @Param terceroId path int true "Id del tercero proveedor"
// @Param vigencia query int false "Vigencia"
// @Param unidadEjecutora query int false "Id de la unidad ejecutora en Parámetros"
// @Param dependencia query int false "Id de la dependencia solicitante en OIKOS"
// @Param estado query string false "Código del estado de postulación del proveedor"
// @Param tipo query string false "Código de clasificación: BIEN, SERVICIO o BIENES_SERVICIOS"
// @Param busqueda query string false "Texto a buscar en el título"
// @Param grupo query string false "Grupo rápido: todas, por-responder, respondidas, con-modificaciones o cerradas"
// @Param orden query string false "Orden por número de solicitud: asc o desc (default desc)"
// @Param pagina query int false "Página base 0 (default 0)"
// @Param tamanio query int false "Tamaño de página entre 1 y 100 (default 10)"
// @Success 200 {object} models.SolicitudListadoProveedorData
// @Failure 400 parámetro inválido
// @Failure 500 configuración incompleta
// @Failure 502 cotizaciones_crud, gestion_proveedores_crud o Parámetros no disponibles
// @router /solicitudes-cotizacion/proveedor/:terceroId [get]
func (c *SolicitudListadoController) GetAllProveedor() {
	terceroID, ok := leerIDRuta(&c.Controller, ":terceroId",
		"El identificador del tercero debe ser un entero positivo")
	if !ok {
		return
	}
	filtros, ok := leerFiltrosListadoProveedor(&c.Controller)
	if !ok {
		return
	}
	if solicitudListadoServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de listado de solicitudes no está configurado", nil)
		return
	}
	resultado, err := solicitudListadoServicio.ListarProveedor(
		c.Ctx.Request.Context(), terceroID, filtros)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Solicitudes de cotización del proveedor consultadas", resultado)
}

func leerFiltrosListadoProveedor(c *beego.Controller) (services.SolicitudProveedorFiltros, bool) {
	filtros := services.SolicitudProveedorFiltros{}

	vigencia, ok := leerEnteroPositivoOpcional(c, "vigencia",
		"El parámetro vigencia debe ser un entero positivo")
	if !ok {
		return filtros, false
	}
	filtros.Vigencia = vigencia

	unidad, ok := leerEnteroPositivoOpcional(c, "unidadEjecutora",
		"El parámetro unidadEjecutora debe ser un entero positivo")
	if !ok {
		return filtros, false
	}
	filtros.UnidadEjecutora = unidad

	dependencia, ok := leerEnteroPositivoOpcional(c, "dependencia",
		"El parámetro dependencia debe ser un entero positivo")
	if !ok {
		return filtros, false
	}
	filtros.Dependencia = dependencia

	filtros.Estado = strings.TrimSpace(c.GetString("estado"))
	filtros.Tipo = strings.TrimSpace(c.GetString("tipo"))
	filtros.Busqueda = strings.TrimSpace(c.GetString("busqueda"))
	filtros.Grupo = strings.TrimSpace(c.GetString("grupo"))
	filtros.Orden = strings.TrimSpace(c.GetString("orden"))

	pagina := 0
	if texto := strings.TrimSpace(c.GetString("pagina")); texto != "" {
		valor, err := strconv.Atoi(texto)
		if err != nil || valor < 0 {
			utils.WriteError(c, http.StatusBadRequest, msgListadoPaginaInvalida, nil)
			return filtros, false
		}
		pagina = valor
	}
	filtros.Pagina = pagina

	tamanio := 10
	if texto := strings.TrimSpace(c.GetString("tamanio")); texto != "" {
		valor, err := strconv.Atoi(texto)
		if err != nil || valor < 1 || valor > 100 {
			utils.WriteError(c, http.StatusBadRequest, msgListadoTamanioInvalido, nil)
			return filtros, false
		}
		tamanio = valor
	}
	filtros.Tamanio = tamanio
	return filtros, true
}

func (c *SolicitudListadoController) listar(tipoListado string) {
	terceroID, ok := leerIDRuta(&c.Controller, ":terceroId",
		"El identificador del tercero debe ser un entero positivo")
	if !ok {
		return
	}
	filtros, ok := leerFiltrosListado(&c.Controller)
	if !ok {
		return
	}
	if solicitudListadoServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de listado de solicitudes no está configurado", nil)
		return
	}

	var (
		resultado models.SolicitudListadoData
		err       error
	)
	if tipoListado == "encargado" {
		resultado, err = solicitudListadoServicio.ListarEncargado(
			c.Ctx.Request.Context(), terceroID, filtros)
	} else {
		resultado, err = solicitudListadoServicio.ListarSolicitante(
			c.Ctx.Request.Context(), terceroID, filtros)
	}
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Solicitudes de cotización consultadas", resultado)
}

// leerFiltrosListado lee y valida los parámetros de consulta del listado. Si
// alguno es inválido, escribe una respuesta 400 y devuelve false.
func leerFiltrosListado(c *beego.Controller) (services.SolicitudListadoFiltros, bool) {
	filtros := services.SolicitudListadoFiltros{}

	vigencia, ok := leerEnteroPositivoOpcional(c, "vigencia",
		"El parámetro vigencia debe ser un entero positivo")
	if !ok {
		return filtros, false
	}
	filtros.Vigencia = vigencia

	unidad, ok := leerEnteroPositivoOpcional(c, "unidadEjecutora",
		"El parámetro unidadEjecutora debe ser un entero positivo")
	if !ok {
		return filtros, false
	}
	filtros.UnidadEjecutora = unidad

	if valores, presente := c.Ctx.Request.URL.Query()["estados"]; presente {
		estados, valido := parsearEstadosListado(valores)
		if !valido {
			utils.WriteError(c, http.StatusBadRequest, msgListadoEstadosInvalido, nil)
			return filtros, false
		}
		filtros.Estados = estados
	}

	filtros.Tipo = strings.TrimSpace(c.GetString("tipo"))
	filtros.Busqueda = strings.TrimSpace(c.GetString("busqueda"))

	pagina := 0
	if texto := strings.TrimSpace(c.GetString("pagina")); texto != "" {
		valor, err := strconv.Atoi(texto)
		if err != nil || valor < 0 {
			utils.WriteError(c, http.StatusBadRequest, msgListadoPaginaInvalida, nil)
			return filtros, false
		}
		pagina = valor
	}
	filtros.Pagina = pagina

	tamanio := 10
	if texto := strings.TrimSpace(c.GetString("tamanio")); texto != "" {
		valor, err := strconv.Atoi(texto)
		if err != nil || valor < 1 || valor > 100 {
			utils.WriteError(c, http.StatusBadRequest, msgListadoTamanioInvalido, nil)
			return filtros, false
		}
		tamanio = valor
	}
	filtros.Tamanio = tamanio
	return filtros, true
}

// parsearEstadosListado convierte un único parámetro estados en IDs positivos
// de 32 bits distintos. Devuelve false para listas vacías, inválidas o repetidas.
func parsearEstadosListado(valores []string) ([]int, bool) {
	if len(valores) != 1 || strings.TrimSpace(valores[0]) == "" {
		return nil, false
	}
	partes := strings.Split(valores[0], "|")
	estados := make([]int, 0, len(partes))
	vistos := make(map[int]struct{}, len(partes))
	for _, parte := range partes {
		valor, err := strconv.ParseInt(strings.TrimSpace(parte), 10, 32)
		if err != nil || valor <= 0 {
			return nil, false
		}
		id := int(valor)
		if _, repetido := vistos[id]; repetido {
			return nil, false
		}
		vistos[id] = struct{}{}
		estados = append(estados, id)
	}
	return estados, true
}

func leerEnteroPositivoOpcional(c *beego.Controller, nombre, mensaje string) (*int, bool) {
	texto := strings.TrimSpace(c.GetString(nombre))
	if texto == "" {
		return nil, true
	}
	valor, err := strconv.Atoi(texto)
	if err != nil || valor <= 0 {
		utils.WriteError(c, http.StatusBadRequest, mensaje, nil)
		return nil, false
	}
	return &valor, true
}

package controllers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// SolicitudConsultaServicio es lo que el controller necesita de la capa de
// servicios. Es una interfaz para poder probar el controller con un fake.
type SolicitudConsultaServicio interface {
	Listar(ctx context.Context, filtro models.FiltroSolicitudes) (models.ListadoSolicitudes, error)
}

var solicitudConsultaServicio SolicitudConsultaServicio

// ConfigurarSolicitudConsultaService inyecta el service desde main.go.
func ConfigurarSolicitudConsultaService(servicio SolicitudConsultaServicio) {
	solicitudConsultaServicio = servicio
}

// SolicitudConsultaController lista las solicitudes de cotización.
type SolicitudConsultaController struct {
	beego.Controller
}

// GetAll lista la versión vigente de las solicitudes activas, de la más
// reciente a la más antigua, con el código de su estado.
// @Title GetAll
// @Description Lista las solicitudes de cotización (versión vigente) con su estado
// @Param	vigencia	query	int		false	"Año de la vigencia"
// @Param	estado		query	string	false	"Código del estado en Parámetros (BORRADOR_COT, ENVIADA_PROV_COT, EN_EVALUACION_COT...)"
// @Param	busqueda	query	string	false	"Texto contenido en el título"
// @Param	solicitudId	query	int		false	"Id de la solicitud (mst_solicitud_cotizacion.id)"
// @Param	numero		query	string	false	"Número exacto de la solicitud (SOL-2026-0042)"
// @Param	limit		query	int		false	"Tamaño de la página (1 a 100, por defecto 10)"
// @Param	offset		query	int		false	"Registros que se saltan (por defecto 0)"
// @Success 200 {object} models.ListadoSolicitudes
// @Failure 400 filtros inválidos
// @Failure 401 Parámetros rechazó el token (falta o venció el Authorization)
// @Failure 403 el token no tiene permiso para consultar Parámetros
// @Failure 502 el CRUD de cotizaciones o Parámetros no respondieron correctamente
// @router /solicitud [get]
func (c *SolicitudConsultaController) GetAll() {
	var filtro models.FiltroSolicitudes
	var ok bool
	if filtro.Vigencia, ok = leerEnteroConsulta(&c.Controller, "vigencia", "vigencia debe ser un año válido"); !ok {
		return
	}
	if filtro.Limit, ok = leerEnteroConsulta(&c.Controller, "limit", "limit debe ser un entero entre 1 y 100"); !ok {
		return
	}
	if filtro.Offset, ok = leerEnteroConsulta(&c.Controller, "offset", "offset debe ser un entero mayor o igual a 0"); !ok {
		return
	}
	if filtro.SolicitudId, ok = leerEnteroConsulta(&c.Controller, "solicitudId", "solicitudId debe ser un entero positivo"); !ok {
		return
	}
	filtro.Estado = c.GetString("estado")
	filtro.Busqueda = c.GetString("busqueda")
	filtro.Numero = c.GetString("numero")

	if solicitudConsultaServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de solicitudes no está configurado", nil)
		return
	}
	listado, err := solicitudConsultaServicio.Listar(c.Ctx.Request.Context(), filtro)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, "Solicitudes consultadas", listado)
}

// leerEnteroConsulta lee un parámetro de consulta entero opcional (vacío = 0).
// Si no es un entero, escribe la respuesta 400 y devuelve false.
func leerEnteroConsulta(c *beego.Controller, nombre, mensaje string) (int, bool) {
	valor := strings.TrimSpace(c.GetString(nombre))
	if valor == "" {
		return 0, true
	}
	n, err := strconv.Atoi(valor)
	if err != nil {
		utils.WriteError(c, http.StatusBadRequest, mensaje, nil)
		return 0, false
	}
	return n, true
}

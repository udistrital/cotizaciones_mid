package controllers

import (
	"context"
	"net/http"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

type OferentesSolicitudServicio interface {
	Listar(ctx context.Context, solicitudID int) (models.OferentesSolicitudData, error)
}

var oferentesSolicitudServicio OferentesSolicitudServicio

func ConfigurarOferentesSolicitudService(servicio OferentesSolicitudServicio) {
	oferentesSolicitudServicio = servicio
}

// OferentesSolicitudController consulta las asociaciones actuales de
// proveedores de una solicitud raíz.
type OferentesSolicitudController struct {
	beego.Controller
}

func (c *OferentesSolicitudController) URLMapping() {
	c.Mapping("GetAll", c.GetAll)
}

// GetAll lista proveedores activos asociados y su identidad disponible para
// la solicitud raíz indicada.
// @Title Get All Oferentes de Solicitud
// @Description Consulta proveedores asociados a la solicitud raíz. Una solicitud activa sin asociaciones devuelve HTTP 200 con Data.Proveedores y Data.IdentidadProveedores vacíos; una solicitud inexistente o inactiva responde HTTP 404. El envelope completo es utils.APIResponse; Data contiene SolicitudId, Proveedores e IdentidadProveedores. La asociación no acredita la presentación de una cotización. Ver openspec/specs/consulta-oferentes-solicitud/spec.md.
// @Param solicitudId path int true "Id raíz de mst_solicitud_cotizacion"
// @Success 200 {object} models.OferentesSolicitudAPIResponse "Envelope estándar con Data tipado como models.OferentesSolicitudData"
// @Failure 400 {object} utils.APIResponse "Identificador inválido; Data es null"
// @Failure 404 {object} utils.APIResponse "Solicitud no encontrada o inactiva; Data es null"
// @Failure 500 {object} utils.APIResponse "Servicio no configurado; Data es null"
// @Failure 502 {object} utils.APIResponse "Dependencia no disponible o respuesta inconsistente; Data es null"
// @router /solicitudes-cotizacion/oferentes/:solicitudId [get]
func (c *OferentesSolicitudController) GetAll() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":solicitudId",
		"El identificador raíz de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	if oferentesSolicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de consulta de oferentes no está configurado", nil)
		return
	}

	resultado, err := oferentesSolicitudServicio.Listar(
		c.Ctx.Request.Context(),
		solicitudID,
	)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Proveedores asociados a la solicitud consultados", resultado)
}

var _ OferentesSolicitudServicio = (*services.OferentesSolicitudService)(nil)

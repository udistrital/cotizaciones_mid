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
// @Description Consulta proveedores asociados a la solicitud raíz. Si está activa y no tiene asociaciones devuelve listas vacías; si no existe o está inactiva responde 404. La asociación no acredita la presentación de una cotización.
// @Param solicitudId path int true "Id raíz de mst_solicitud_cotizacion"
// @Success 200 {object} models.OferentesSolicitudData
// @Failure 400 identificador inválido
// @Failure 404 solicitud de cotización no encontrada o inactiva
// @Failure 500 servicio no configurado
// @Failure 502 CRUD de dependencia no disponible o respuesta inconsistente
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

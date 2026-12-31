package controllers

import (
	"context"
	"net/http"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// ModificacionServicio es lo que el controlador de modificaciones necesita de la capa de servicios.
type ModificacionServicio interface {
	Abrir(ctx context.Context, idMst int, cuerpo []byte) (services.SolicitudResultado, error)
}

var modificacionServicio ModificacionServicio

// ConfigurarModificacionService inyecta el service desde main.go.
func ConfigurarModificacionService(servicio ModificacionServicio) {
	modificacionServicio = servicio
}

// ModificacionSolicitudController abre modificaciones sobre solicitudes de cotización.
type ModificacionSolicitudController struct {
	beego.Controller
}

// Post abre una modificación de una solicitud que ya no está en Borrador.
// @Title Abrir modificación
// @Description Crea una versión activa no vigente en MODIFICANDO_SOL_COT sobre la solicitud de cotización
// @Param idMst path int true "Id del maestro de la solicitud de cotización"
// @Param body body models.SolicitudModificacion true "usuario que abre la modificación"
// @Success 201 {object} models.SolicitudData
// @Failure 400 petición inválida
// @Failure 404 la solicitud no existe, está inactiva o no tiene versión vigente
// @Failure 409 la versión vigente está en Borrador, hay una versión abierta o existe un conflicto de integridad
// @Failure 500 servicio no configurado
// @Failure 502 cotizaciones_crud no disponible o resultado del POST inicial desconocido
// @router /solicitud/modificar/:idMst [post]
func (c *ModificacionSolicitudController) Post() {
	idMst, ok := leerIDRuta(&c.Controller, ":idMst", msgIDSolicitudMst)
	if !ok {
		return
	}
	cuerpo, ok := leerCuerpo(&c.Controller)
	if !ok {
		return
	}
	if modificacionServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de modificaciones no está configurado", nil)
		return
	}

	resultado, err := modificacionServicio.Abrir(c.Ctx.Request.Context(), idMst, cuerpo)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	responderResultadoSolicitud(&c.Controller, resultado, http.StatusCreated,
		"Modificación de solicitud de cotización abierta en Modificando")
}

// msgIDSolicitudMst es el mensaje de un identificador de maestro inválido.
const msgIDSolicitudMst = "El identificador de la solicitud debe ser un entero positivo"

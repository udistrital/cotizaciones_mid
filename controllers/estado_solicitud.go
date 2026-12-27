package controllers

import (
	"context"
	"net/http"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// EstadoSolicitudServicio es lo que el controller necesita de la capa de
// servicios. Es una interfaz para poder probar el controller con un fake.
type EstadoSolicitudServicio interface {
	CambiarEstado(ctx context.Context, solicitudID int, entrada models.CambioEstadoEntrada) (models.CambioEstado, error)
}

var estadoSolicitudServicio EstadoSolicitudServicio

// ConfigurarEstadoSolicitudService inyecta el service desde main.go.
func ConfigurarEstadoSolicitudService(servicio EstadoSolicitudServicio) {
	estadoSolicitudServicio = servicio
}

// EstadoSolicitudController ejecuta los cambios de estado de una solicitud de
// cotización.
type EstadoSolicitudController struct {
	beego.Controller
}

// Post ejecuta una acción (ENVIAR, DECLARAR_DESIERTA o CANCELAR) sobre la
// solicitud de la ruta.
// @Title CambiarEstado
// @Description Cambia el estado de una solicitud de cotización según la acción, el estado actual y el rol del usuario, y registra el historial
// @Param	idSolicitud	path	int							true	"Id de la solicitud de cotización (mst_solicitud_cotizacion.id, no el de la versión)"
// @Param	body		body	models.CambioEstadoEntrada	true	"Accion, EstadoActualId (el que ve el usuario) y Justificacion"
// @Success 200 {object} models.CambioEstado
// @Failure 400 datos inválidos o falta la justificación
// @Failure 401 falta el token o no es válido
// @Failure 403 el rol del usuario no puede ejecutar la acción o el usuario no está en Terceros
// @Failure 404 la solicitud no existe o está inactiva
// @Failure 409 el estado cambió, la acción no está permitida desde el estado actual o la solicitud no tiene una versión vigente
// @Failure 502 el CRUD, Parámetros, Terceros o el autenticador no respondieron correctamente; si falló la actualización del estado, consulte la solicitud antes de reintentar
// @router /solicitud/estado/:idSolicitud [post]
func (c *EstadoSolicitudController) Post() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	var entrada models.CambioEstadoEntrada
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if estadoSolicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de cambio de estado no está configurado", nil)
		return
	}

	cambio, err := estadoSolicitudServicio.CambiarEstado(c.Ctx.Request.Context(), solicitudID, entrada)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, "Estado de la solicitud actualizado", cambio)
}

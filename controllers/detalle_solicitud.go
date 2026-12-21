package controllers

import (
	"context"
	"net/http"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// Mensajes públicos de identificadores de ruta que no son enteros positivos.
const (
	msgIDVersionInvalido     = "El identificador de la versión de la solicitud debe ser un entero positivo"
	msgDetalleIDRutaInvalido = "El identificador del ítem debe ser un entero positivo"
)

// DetalleSolicitudServicio es lo que el controller de ítems necesita de la capa
// de servicios. Es una interfaz para poder probar el controller con un fake.
type DetalleSolicitudServicio interface {
	Listar(ctx context.Context, versionID int) ([]models.DetalleSolicitud, error)
	Crear(ctx context.Context, versionID int, cuerpo []byte) (models.DetalleSolicitud, error)
	Actualizar(ctx context.Context, versionID, detalleID int, cuerpo []byte) (models.DetalleSolicitud, error)
	Eliminar(ctx context.Context, versionID, detalleID int) error
	CargueMasivo(ctx context.Context, versionID int, contenido []byte, enlace string, usuarioID int) (services.ResultadoCargue, error)
}

var detalleSolicitudServicio DetalleSolicitudServicio

// ConfigurarDetalleSolicitudService inyecta el service de ítems desde main.go.
func ConfigurarDetalleSolicitudService(servicio DetalleSolicitudServicio) {
	detalleSolicitudServicio = servicio
}

// DetalleSolicitudController gestiona los ítems de una versión de la solicitud
// de cotización.
type DetalleSolicitudController struct {
	beego.Controller
}

// URLMapping registra los métodos del controlador para NSInclude.
func (c *DetalleSolicitudController) URLMapping() {
	c.Mapping("GetAll", c.GetAll)
	c.Mapping("Post", c.Post)
	c.Mapping("Put", c.Put)
	c.Mapping("Delete", c.Delete)
	c.Mapping("CargueMasivo", c.CargueMasivo)
}

// Post registra un ítem nuevo en la versión de la solicitud, que debe estar en
// Borrador. El ítem se relaciona con la versión y la clasificación se recalcula.
// @Title Post
// @Description Registra un ítem en la versión de la solicitud de cotización en Borrador
// @Param id path int true "Id de la versión de la solicitud de cotización"
// @Param body body models.DetalleSolicitudRegistro true "datos del ítem"
// @Success 201 {object} models.DetalleSolicitud
// @Failure 400 el identificador o el cuerpo no cumplen las reglas del ítem
// @Failure 404 la versión o su solicitud no existen o están inactivas
// @Failure 409 la versión no está en Borrador o tiene ítems duplicados
// @Failure 502 cotizaciones_crud o Parámetros no disponibles, o respuesta inválida
// @router /solicitud/detalle/:id [post]
func (c *DetalleSolicitudController) Post() {
	id, ok := leerIDRuta(&c.Controller, ":id", msgIDVersionInvalido)
	if !ok {
		return
	}
	cuerpo, ok := leerCuerpo(&c.Controller)
	if !ok {
		return
	}
	if detalleSolicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de ítems de solicitudes no está configurado", nil)
		return
	}

	item, err := detalleSolicitudServicio.Crear(c.Ctx.Request.Context(), id, cuerpo)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusCreated,
		"Ítem registrado en la solicitud de cotización", item)
}

// GetAll lista los ítems activos de una versión de la solicitud. La versión
// puede ser o no la vigente, y no necesita estar en Borrador.
// @Title GetAll
// @Description Lista los ítems activos de la versión de la solicitud de cotización
// @Param id path int true "Id de la versión de la solicitud de cotización"
// @Success 200 {array} models.DetalleSolicitud
// @Failure 400 el identificador de la versión no es un entero positivo
// @Failure 404 la versión o su solicitud no existen o están inactivas
// @Failure 409 dos ítems activos comparten el identificador de ítem
// @Failure 502 cotizaciones_crud no disponible o con respuesta inválida
// @router /solicitud/detalle/:id [get]
func (c *DetalleSolicitudController) GetAll() {
	id, ok := leerIDRuta(&c.Controller, ":id", msgIDVersionInvalido)
	if !ok {
		return
	}
	if detalleSolicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de ítems de solicitudes no está configurado", nil)
		return
	}

	items, err := detalleSolicitudServicio.Listar(c.Ctx.Request.Context(), id)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Ítems activos de la solicitud de cotización", items)
}

// Put edita un ítem de la versión de la solicitud, que debe estar en Borrador.
// El ítem se edita en su lugar: no se crean ítems ni relaciones y tipo_registro
// no cambia.
// @Title Put
// @Description Actualiza un ítem de la versión de la solicitud de cotización en Borrador
// @Param id path int true "Id de la versión de la solicitud de cotización"
// @Param detalleId path int true "Id del ítem (hist_det_solicitud_cotizacion.id)"
// @Param body body models.DetalleSolicitudEdicion true "campos editables del ítem"
// @Success 200 {object} models.DetalleSolicitud
// @Failure 400 un identificador o el cuerpo no cumplen las reglas del ítem
// @Failure 404 el ítem no está relacionado con la versión o está inactivo
// @Failure 409 la versión no está en Borrador o otra versión activa usa el ítem
// @Failure 502 cotizaciones_crud o Parámetros no disponibles, o respuesta inválida
// @router /solicitud/detalle/:id/:detalleId [put]
func (c *DetalleSolicitudController) Put() {
	id, ok := leerIDRuta(&c.Controller, ":id", msgIDVersionInvalido)
	if !ok {
		return
	}
	detalleID, ok := leerIDRuta(&c.Controller, ":detalleId", msgDetalleIDRutaInvalido)
	if !ok {
		return
	}
	cuerpo, ok := leerCuerpo(&c.Controller)
	if !ok {
		return
	}
	if detalleSolicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de ítems de solicitudes no está configurado", nil)
		return
	}

	item, err := detalleSolicitudServicio.Actualizar(c.Ctx.Request.Context(), id, detalleID, cuerpo)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Ítem actualizado en la solicitud de cotización", item)
}

// Delete retira un ítem de la versión de la solicitud, que debe estar en
// Borrador. Inactiva la relación con la versión y, si ninguna otra versión lo
// usa, el ítem. Recalcula la clasificación.
// @Title Delete
// @Description Retira un ítem de la versión de la solicitud de cotización en Borrador
// @Param id path int true "Id de la versión de la solicitud de cotización"
// @Param detalleId path int true "Id del ítem (hist_det_solicitud_cotizacion.id)"
// @Success 200 {object} string "ítem retirado"
// @Failure 400 un identificador no es un entero positivo
// @Failure 404 el ítem no está relacionado con la versión, por ejemplo en un reintento
// @Failure 409 la versión no está en Borrador
// @Failure 502 cotizaciones_crud no disponible o respuesta inválida
// @router /solicitud/detalle/:id/:detalleId [delete]
func (c *DetalleSolicitudController) Delete() {
	id, ok := leerIDRuta(&c.Controller, ":id", msgIDVersionInvalido)
	if !ok {
		return
	}
	detalleID, ok := leerIDRuta(&c.Controller, ":detalleId", msgDetalleIDRutaInvalido)
	if !ok {
		return
	}
	if detalleSolicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de ítems de solicitudes no está configurado", nil)
		return
	}

	if err := detalleSolicitudServicio.Eliminar(c.Ctx.Request.Context(), id, detalleID); err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Ítem retirado de la solicitud de cotización", nil)
}

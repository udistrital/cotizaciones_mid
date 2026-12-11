package controllers

import (
	"context"
	"net/http"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// Mensaje público de un identificador de versión que no es entero positivo.
const msgIDVersionInvalido = "El identificador de la versión de la solicitud debe ser un entero positivo"

// DetalleSolicitudServicio es lo que el controller de ítems necesita de la capa
// de servicios. Es una interfaz para poder probar el controller con un fake.
type DetalleSolicitudServicio interface {
	Listar(ctx context.Context, versionID int) ([]models.DetalleSolicitud, error)
	Crear(ctx context.Context, versionID int, cuerpo []byte) (models.DetalleSolicitud, error)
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
// @router /solicitud/:id/detalle [post]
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
// @router /solicitud/:id/detalle [get]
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

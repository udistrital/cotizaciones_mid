package controllers

import (
	"context"
	"net/http"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// OfertaServicio es lo que el controller necesita de la capa de servicios. Es
// una interfaz para poder probar el controller con un fake.
type OfertaServicio interface {
	Listar(ctx context.Context, solicitudID int) (models.ListadoOfertas, error)
	Obtener(ctx context.Context, solicitudID, proveedorID, versionID int) (models.OfertaDetalle, error)
}

var ofertaServicio OfertaServicio

// ConfigurarOfertaService inyecta el service desde main.go.
func ConfigurarOfertaService(servicio OfertaServicio) {
	ofertaServicio = servicio
}

// OfertaController consulta, sin escribir, las ofertas que los proveedores
// enviaron a una solicitud de cotización.
type OfertaController struct {
	beego.Controller
}

// GetAll lista los proveedores invitados a la solicitud y, si la enviaron, el
// resumen de la versión vigente de su oferta.
// @Title GetAll
// @Description Lista las invitaciones de la solicitud y el resumen de la oferta de cada proveedor. Antes del cierre (RN-29) no incluye datos de oferta.
// @Param	idSolicitud	path	int	true	"Id de la solicitud (mst_solicitud_cotizacion.id)"
// @Success 200 {object} models.ListadoOfertas
// @Failure 400 identificador inválido
// @Failure 401 sin sesión o token rechazado
// @Failure 403 rol no autorizado, o solicitud en Borrador o Cancelada
// @Failure 404 la solicitud no existe
// @Failure 502 el CRUD de cotizaciones, Parámetros o el autenticador no respondieron correctamente
// @router /solicitud/oferta/:idSolicitud [get]
func (c *OfertaController) GetAll() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	if ofertaServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de ofertas no está configurado", nil)
		return
	}
	listado, err := ofertaServicio.Listar(c.Ctx.Request.Context(), solicitudID)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, "Ofertas consultadas", listado)
}

// GetOne devuelve la oferta del proveedor en la solicitud, de solo lectura:
// la versión vigente o la indicada en ?version=.
// @Title GetOne
// @Description Consulta la oferta de un proveedor en la solicitud: versión, ítems con totales, documentos y lista de versiones. No está disponible antes del cierre (RN-29).
// @Param	idSolicitud	path	int	true	"Id de la solicitud (mst_solicitud_cotizacion.id)"
// @Param	idProveedor	path	int	true	"Id del proveedor invitado"
// @Param	version		query	int	false	"Id de la versión (hist_mst_cotizacion.id); por defecto la vigente"
// @Success 200 {object} models.OfertaDetalle
// @Failure 400 identificador inválido
// @Failure 401 sin sesión o token rechazado
// @Failure 403 rol no autorizado, solicitud en Borrador o Cancelada, o antes del cierre
// @Failure 404 la solicitud no existe, el proveedor no está invitado, no envió oferta o la versión no es de la oferta
// @Failure 502 el CRUD de cotizaciones, Parámetros o el autenticador no respondieron correctamente
// @router /solicitud/oferta/:idSolicitud/:idProveedor [get]
func (c *OfertaController) GetOne() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	proveedorID, ok := leerIDRuta(&c.Controller, ":idProveedor",
		"El identificador del proveedor debe ser un entero positivo")
	if !ok {
		return
	}
	versionID, ok := leerEnteroConsulta(&c.Controller, "version", "version debe ser un entero positivo")
	if !ok {
		return
	}
	if ofertaServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de ofertas no está configurado", nil)
		return
	}
	oferta, err := ofertaServicio.Obtener(c.Ctx.Request.Context(), solicitudID, proveedorID, versionID)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, "Oferta consultada", oferta)
}

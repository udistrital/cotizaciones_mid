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
	Registrar(ctx context.Context, solicitudID int, entrada models.OfertaRegistro) (models.OfertaDetalle, error)
	Actualizar(ctx context.Context, solicitudID int, entrada models.OfertaActualizacion) (models.OfertaDetalle, error)
}

var ofertaServicio OfertaServicio

// ConfigurarOfertaService inyecta el service desde main.go.
func ConfigurarOfertaService(servicio OfertaServicio) {
	ofertaServicio = servicio
}

// OfertaController consulta las ofertas que los proveedores enviaron a una
// solicitud de cotización, y registra y actualiza la oferta del proveedor de
// la sesión.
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

// Post registra la oferta del proveedor de la sesión en la solicitud. El
// proveedor no viaja en la ruta ni en el cuerpo: se toma del token.
// @Title Post
// @Description Registra la oferta del proveedor invitado: primera versión, ítems cotizados (puede ser parcial) y referencias a los documentos requeridos. Solo mientras la solicitud está Enviada a proveedores y antes de la fecha de cierre.
// @Param	idSolicitud	path	int						true	"Id de la solicitud (mst_solicitud_cotizacion.id)"
// @Param	body		body	models.OfertaRegistro	true	"Datos de la oferta, ítems cotizados y documentos"
// @Success 201 {object} models.OfertaDetalle
// @Failure 400 identificador o cuerpo inválido, ítem o documento que no es de la solicitud, o falta un documento obligatorio
// @Failure 401 sin sesión o token rechazado
// @Failure 403 rol no autorizado, el usuario no es proveedor o no está invitado a la solicitud
// @Failure 404 la solicitud no existe
// @Failure 409 la solicitud no recibe ofertas en su estado, la fecha de cierre pasó o el proveedor ya registró su oferta
// @Failure 502 el CRUD de cotizaciones, Gestión de Proveedores, Parámetros o el autenticador no respondieron correctamente; no queda nada registrado
// @router /solicitud/oferta/:idSolicitud [post]
func (c *OfertaController) Post() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	var entrada models.OfertaRegistro
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if ofertaServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de ofertas no está configurado", nil)
		return
	}
	oferta, err := ofertaServicio.Registrar(c.Ctx.Request.Context(), solicitudID, entrada)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusCreated, "Oferta registrada", oferta)
}

// Put ajusta la oferta del proveedor de la sesión después de una modificación
// aprobada de la solicitud: crea una versión nueva con la oferta enviada o,
// con Reconfirmar, con los datos de la versión vigente.
// @Title Put
// @Description Ajusta o reconfirma la oferta del proveedor invitado. Solo con la solicitud en Enviada con modificaciones, antes de la fecha de cierre y una vez por cada modificación aprobada. La versión anterior queda en el historial.
// @Param	idSolicitud	path	int							true	"Id de la solicitud (mst_solicitud_cotizacion.id)"
// @Param	body		body	models.OfertaActualizacion	true	"Reconfirmar: true, o la oferta completa (Documentos opcional)"
// @Success 200 {object} models.OfertaDetalle
// @Failure 400 identificador o cuerpo inválido, ítem o documento que no es de la solicitud, o falta un documento obligatorio
// @Failure 401 sin sesión o token rechazado
// @Failure 403 rol no autorizado, el usuario no es proveedor o no está invitado a la solicitud
// @Failure 404 la solicitud no existe
// @Failure 409 la solicitud no está en Enviada con modificaciones, la fecha de cierre pasó, el proveedor no tiene oferta, ya ajustó después de la última modificación, o al reconfirmar la validez de la oferta venció
// @Failure 502 el CRUD de cotizaciones, Gestión de Proveedores, Parámetros o el autenticador no respondieron correctamente; no queda nada cambiado
// @router /solicitud/oferta/:idSolicitud [put]
func (c *OfertaController) Put() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	var entrada models.OfertaActualizacion
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if ofertaServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de ofertas no está configurado", nil)
		return
	}
	oferta, err := ofertaServicio.Actualizar(c.Ctx.Request.Context(), solicitudID, entrada)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	mensaje := "Oferta actualizada"
	if entrada.Reconfirmar {
		mensaje = "Oferta reconfirmada"
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, mensaje, oferta)
}

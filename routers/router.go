// @APIVersion 1.0.0
// @Title cotizaciones_mid API
// @Description Middleware de cotizaciones de la OAS
// @Contact soporte_oas@udistrital.edu.co
// @TermsOfServiceUrl http://beego.me/
// @License Apache 2.0
// @LicenseUrl http://www.apache.org/licenses/LICENSE-2.0.html
package routers

import (
	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/controllers"
)

func init() {
	ns := beego.NewNamespace("/v1",
		beego.NSInclude(&controllers.SolicitudController{}),
		beego.NSRouter("/solicitud/id/:numeroSolicitud", &controllers.SolicitudController{}, "get:GetIdByNumeroSolicitud"),
		beego.NSRouter("/solicitud/versiones/:idVersion", &controllers.SolicitudVersionesController{}, "get:GetAll"),
		beego.NSRouter("/forma_pago/solicitud/:id", &controllers.FormaPagoController{}, "get:GetBySolicitud"),
		beego.NSRouter("/forma_pago/", &controllers.FormaPagoController{}, "post:Create"),
		beego.NSRouter("/forma_pago/:id", &controllers.FormaPagoController{}, "put:Update;delete:Delete"),
		beego.NSInclude(&controllers.DetalleSolicitudController{}),
		beego.NSRouter("/solicitudes/documentos/contenido/:idSolicitud/:idDocumento", &controllers.DocumentoInformativoController{}, "get:GetContent"),
		beego.NSRouter("/solicitudes/documentos/:idSolicitud/:idDocumento", &controllers.DocumentoInformativoController{}, "delete:Delete"),
		beego.NSRouter("/solicitudes/documentos/:idSolicitud", &controllers.DocumentoInformativoController{}, "get:GetAll;post:Post"),
		beego.NSRouter("/documento/solicitud/:idSolicitud", &controllers.DocumentoRequeridoController{}, "get:GetAll;post:Post"),
		beego.NSRouter("/actividad_economica/solicitud/:idSolicitud", &controllers.ActividadEconomicaController{}, "get:GetAll;post:Post"),
		beego.NSRouter("/proveedores/actividad_economica/solicitud/:idSolicitud", &controllers.BusquedaProveedoresController{}, "get:GetAll"),
		beego.NSRouter("/proveedores/actividad_economica/solicitud/archivo/:idSolicitud", &controllers.BusquedaProveedoresController{}, "get:GetArchivo"),
		beego.NSRouter("/documento/solicitud/:idSolicitud/:idDocumento", &controllers.DocumentoRequeridoController{}, "put:Put;delete:Delete"),
		beego.NSRouter("/observaciones/relacion/:relacionId/:versionId", &controllers.ObservacionesController{}, "get:GetAll;post:Post"),
		beego.NSRouter("/observaciones/version/:versionId", &controllers.ObservacionesController{}, "get:GetAllVersion"),
		beego.NSRouter("/observaciones/respuestas/:observacionId", &controllers.ObservacionesController{}, "get:GetRespuestas;post:PostRespuesta;put:PutRespuesta"),
		beego.NSInclude(&controllers.SolicitudListadoController{}),
		beego.NSRouter("/solicitudes-cotizacion/oferentes/:solicitudId", &controllers.OferentesSolicitudController{}, "get:GetAll"),
		beego.NSRouter("/solicitud", &controllers.SolicitudConsultaController{}, "get:GetAll"),
		beego.NSRouter("/solicitud/estado/:idSolicitud", &controllers.EstadoSolicitudController{}, "post:Post"),
		beego.NSRouter("/solicitud/oferta/estado/:idSolicitud", &controllers.OfertaController{}, "post:CambiarEstado"),
		beego.NSRouter("/solicitud/oferta/proveedor/:idSolicitud", &controllers.OfertaController{}, "get:GetPropia"),
		beego.NSRouter("/solicitud/oferta/:idSolicitud", &controllers.OfertaController{}, "get:GetAll;post:Post;put:Put"),
		beego.NSRouter("/solicitud/oferta/:idSolicitud/:idProveedor", &controllers.OfertaController{}, "get:GetOne"),
	)
	beego.AddNamespace(ns)
}

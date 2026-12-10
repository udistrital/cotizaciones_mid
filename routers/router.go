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
	// El controller conserva el cierre seguro mientras no haya autorización
	// institucional verificable para estas operaciones.
	beego.AddNamespace(beego.NewNamespace("/v1",
		beego.NSRouter(
			"/solicitudes/documentos/:numeroSolicitud",
			&controllers.DocumentoSolicitudController{},
			"post:Cargar;get:Listar",
		),
		beego.NSRouter(
			"/solicitudes/documentos/contenido/:numeroSolicitud/:documentoId",
			&controllers.DocumentoSolicitudController{},
			"get:Descargar",
		),
		beego.NSRouter(
			"/solicitudes/documentos/:numeroSolicitud/:documentoId",
			&controllers.DocumentoSolicitudController{},
			"delete:Eliminar",
		),
	))
}

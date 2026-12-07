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
		beego.NSRouter("/solicitud/:id/documento_requerido", &controllers.DocumentoRequeridoController{}, "get:GetAll;post:Post"),
		beego.NSRouter("/solicitud/:id/documento_requerido/:documentoId", &controllers.DocumentoRequeridoController{}, "put:Put;delete:Delete"),
	)
	beego.AddNamespace(ns)
}

package routers

import (
	beego "github.com/beego/beego/v2/server/web"
	"github.com/beego/beego/v2/server/web/context/param"
)

func init() {

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoOfertaProveedorController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoOfertaProveedorController"],
		beego.ControllerComments{
			Method:           "GetContent",
			Router:           `/solicitud/oferta/documentos/contenido/:idSolicitud/:idProveedor/:idCotizacion/:idDocumentoCotizacion`,
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoOfertaProveedorController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoOfertaProveedorController"],
		beego.ControllerComments{
			Method:           "GetAll",
			Router:           `/solicitud/oferta/documentos/:idSolicitud/:idProveedor/:idCotizacion`,
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoOfertaProveedorController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoOfertaProveedorController"],
		beego.ControllerComments{
			Method:           "Post",
			Router:           `/solicitud/oferta/documentos/:idSolicitud/:idProveedor/:idCotizacion`,
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"],
		beego.ControllerComments{
			Method:           "Post",
			Router:           `/solicitud/detalle/:id`,
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"],
		beego.ControllerComments{
			Method:           "GetAll",
			Router:           `/solicitud/detalle/:id`,
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"],
		beego.ControllerComments{
			Method:           "Put",
			Router:           `/solicitud/detalle/:id/:detalleId`,
			AllowHTTPMethods: []string{"put"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"],
		beego.ControllerComments{
			Method:           "Delete",
			Router:           `/solicitud/detalle/:id/:detalleId`,
			AllowHTTPMethods: []string{"delete"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DetalleSolicitudController"],
		beego.ControllerComments{
			Method:           "CargueMasivo",
			Router:           `/solicitud/detalle/cargue-masivo/:id`,
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoRequeridoController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoRequeridoController"],
		beego.ControllerComments{
			Method:           "GetAll",
			Router:           `/documento/solicitud/:idSolicitud`,
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoRequeridoController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoRequeridoController"],
		beego.ControllerComments{
			Method:           "Post",
			Router:           `/documento/solicitud/:idSolicitud`,
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoRequeridoController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoRequeridoController"],
		beego.ControllerComments{
			Method:           "Put",
			Router:           `/documento/solicitud/:idSolicitud/:idDocumento`,
			AllowHTTPMethods: []string{"put"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoRequeridoController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:DocumentoRequeridoController"],
		beego.ControllerComments{
			Method:           "Delete",
			Router:           `/documento/solicitud/:idSolicitud/:idDocumento`,
			AllowHTTPMethods: []string{"delete"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudController"],
		beego.ControllerComments{
			Method:           "Post",
			Router:           `/solicitud`,
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudController"],
		beego.ControllerComments{
			Method:           "Put",
			Router:           `/solicitud/:id`,
			AllowHTTPMethods: []string{"put"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudController"],
		beego.ControllerComments{
			Method:           "GetOne",
			Router:           `/solicitud/:id`,
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudController"],
		beego.ControllerComments{
			Method:           "Cancelar",
			Router:           `/solicitud/cancelar/:id`,
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudListadoController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudListadoController"],
		beego.ControllerComments{
			Method:           "GetAllEncargado",
			Router:           `/solicitudes-cotizacion/encargado/:terceroId`,
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudListadoController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudListadoController"],
		beego.ControllerComments{
			Method:           "GetAllProveedor",
			Router:           `/solicitudes-cotizacion/proveedor/:terceroId`,
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudListadoController"] = append(beego.GlobalControllerRouter["github.com/udistrital/cotizaciones_mid/controllers:SolicitudListadoController"],
		beego.ControllerComments{
			Method:           "GetAllSolicitante",
			Router:           `/solicitudes-cotizacion/solicitante/:terceroId`,
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

}

package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/beego/beego/v2/server/web/filter/cors"
	apistatus "github.com/udistrital/utils_oas/v2/apiStatusLib"
	"github.com/udistrital/utils_oas/v2/customerror"
	"github.com/udistrital/utils_oas/v2/security"

	"github.com/udistrital/cotizaciones_mid/config"
	"github.com/udistrital/cotizaciones_mid/controllers"
	_ "github.com/udistrital/cotizaciones_mid/routers"
	"github.com/udistrital/cotizaciones_mid/services"
)

func main() {
	if definidas, err := config.CargarDotEnv(".env"); err != nil {
		log.Printf("config: no se pudo cargar .env: %v", err)
	} else if definidas > 0 {
		log.Printf("config: .env cargado (%d variables)", definidas)
	}

	// Beego lee conf/app.conf durante la inicialización del paquete, antes de
	// main. Se recarga aquí para que las variables cargadas desde .env también
	// apliquen a httpport, runmode y a los hosts de los CRUD.
	if err := beego.LoadAppConfig("ini", "conf/app.conf"); err != nil {
		log.Printf("config: no se pudo recargar conf/app.conf: %v", err)
	}

	parametros := services.NewParametroResolver()
	solicitud := services.NewSolicitudService(
		configuracionSolicitud(),
		parametros,
	)
	controllers.ConfigurarSolicitudService(solicitud)
	controllers.ConfigurarSolicitudVersionesService(
		services.NewSolicitudVersionesService(solicitud),
	)
	controllers.ConfigurarDetalleSolicitudService(services.NewDetalleSolicitudService(
		solicitud,
		services.NewResolvedorClasificacion(parametros),
	))
	configEstadoSolicitud := configuracionDocumentoRequerido()
	controllers.ConfigurarDocumentoRequeridoService(services.NewDocumentoRequeridoService(
		configEstadoSolicitud,
		parametros,
	))

	controllers.ConfigurarDocumentoInformativoService(
		services.NewDocumentoInformativoService(
			parametros,
			configuracionEditabilidadSolicitud(),
			parametros,
		),
	)

	controllers.ConfigurarSolicitudListadoService(services.NewSolicitudListadoService(
		configuracionListadoSolicitudes(),
		parametros,
	))
	controllers.ConfigurarOferentesSolicitudService(
		services.NewOferentesSolicitudService(parametros),
	)

	tipoEstadoSolicitud := textoEnvODefecto(
		"COTIZACIONES_TIPO_PARAMETRO_ESTADO_SOLICITUD", "EST_SOL_COT",
	)

	// Los grupos de rol y la sesión son compartidos por el cambio de estado
	// y las ofertas (consulta y registro).
	roles := map[services.GrupoRol][]string{
		services.GrupoSolicitante: listaEnvODefecto(
			"COTIZACIONES_ROLES_SOLICITANTE", "JEFE_DEPENDENCIA,ORDENADOR_DEL_GASTO"),
		services.GrupoOrdenador: listaEnvODefecto(
			"COTIZACIONES_ROLES_ORDENADOR", "ORDENADOR_DEL_GASTO"),
		services.GrupoProveedor: listaEnvODefecto(
			"COTIZACIONES_ROLES_PROVEEDOR", "PROVEEDOR"),
	}

	sesion := services.NewSesionOAS(textoEnvODefecto(
		"USERINFO_SERVICE",
		"https://autenticacion.portaloas.udistrital.edu.co/oauth2/userinfo",
	))

	controllers.ConfigurarEstadoSolicitudService(
		services.NewEstadoSolicitudService(
			services.EstadoSolicitudConfig{
				TipoParametroEstadoSolicitud: tipoEstadoSolicitud,
				Roles:                        roles,
			},
			parametros,
			sesion,
			services.NewValidacionEnvioService(parametros),
		),
	)

	controllers.ConfigurarSolicitudConsultaService(
		services.NewSolicitudConsultaService(
			tipoEstadoSolicitud,
			parametros,
		),
	)

	controllers.ConfigurarOfertaService(
		services.NewOfertaService(
			services.OfertaConfig{
				TipoParametroEstadoSolicitud: tipoEstadoSolicitud,
				TipoParametroEstadoPostulacion: textoEnvODefecto(
					"COTIZACIONES_TIPO_PARAMETRO_ESTADO_POSTULACION", "EST_POST_COT"),
				Roles: roles,
			},
			parametros,
			sesion,
		),
	)
	actividadEconomica := services.NewActividadEconomicaService(configEstadoSolicitud, parametros)
	controllers.ConfigurarActividadEconomicaService(actividadEconomica)
	controllers.ConfigurarBusquedaProveedoresService(
		services.NewBusquedaProveedoresService(actividadEconomica),
	)
	controllers.ConfigurarNucleoBasicoService(
		services.NewNucleoBasicoService(configEstadoSolicitud, parametros),
	)

	if beego.BConfig.RunMode == "dev" {
		beego.BConfig.WebConfig.DirectoryIndex = true
		beego.BConfig.WebConfig.StaticDir["/swagger"] = "swagger"
	}

	beego.InsertFilter("*", beego.BeforeStatic, controllers.LimitarCuerpoCargaDocumentoInformativo)
	configurarCORS()
	configurarPropagacionAuthorization()
	apistatus.Init()
	security.SetSecurityHeaders()
	beego.ErrorController(&customerror.CustomErrorController{})
	beego.Run()
}

// configurarCORS registra el filtro que responde los preflight OPTIONS y
// agrega los encabezados CORS a las respuestas del MID. No se habilita PATCH:
// las actualizaciones del dominio usan PUT.
func configurarCORS() {
	opciones := opcionesCORS(beego.BConfig.RunMode)
	if len(opciones.AllowOrigins) == 0 {
		log.Printf("config: CORS sin orígenes permitidos; el acceso cross-origin queda deshabilitado")
	}
	beego.InsertFilter("*", beego.BeforeRouter, cors.Allow(opciones))
}

func opcionesCORS(runMode string) *cors.Options {
	origenes := config.CORSAllowedOrigins(runMode)
	return &cors.Options{
		AllowOrigins: origenes,
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{
			"Origin",
			"Accept",
			"Content-Type",
			"Authorization",
			"User-Agent",
			"X-Requested-With",
			"X-CSRFToken",
			"X-XSRF-TOKEN",
			"X-Amzn-Trace-Id",
			"X-Operacion-Id",
		},
		ExposeHeaders:    []string{"Content-Length", "X-Operacion-Id"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}
}

// configurarPropagacionAuthorization registra el contexto compartido que
// permite a los clientes HTTP reenviar el encabezado recibido por el MID.
func configurarPropagacionAuthorization() {
	beego.InsertFilter("*", beego.BeforeExec, func(ctx *beecontext.Context) {
		authorization := ctx.Request.Header.Get("Authorization")
		if strings.TrimSpace(authorization) == "" {
			return
		}

		requestContext := context.WithValue(
			ctx.Request.Context(),
			"Authorization",
			authorization,
		)
		ctx.Request = ctx.Request.WithContext(requestContext)
	})
}

func configuracionSolicitud() services.SolicitudConfig {
	return services.SolicitudConfig{
		TipoParametroEstadoSolicitud: textoEnvODefecto(
			"COTIZACIONES_TIPO_PARAMETRO_ESTADO_SOLICITUD", "EST_SOL_COT"),
		CodigoEstadoBorrador: textoEnvODefecto(
			"COTIZACIONES_CODIGO_ESTADO_BORRADOR", "BORRADOR_COT"),
		CodigoEstadoCancelada: textoEnvODefecto(
			"COTIZACIONES_CODIGO_ESTADO_CANCELADA", "CANCELADA_COT"),
	}
}

func configuracionDocumentoRequerido() services.DocumentoRequeridoConfig {
	return services.DocumentoRequeridoConfig{
		TipoParametroEstadoSolicitud: textoEnvODefecto(
			"COTIZACIONES_TIPO_PARAMETRO_ESTADO_SOLICITUD", "EST_SOL_COT"),
		CodigoEstadoBorrador: textoEnvODefecto(
			"COTIZACIONES_CODIGO_ESTADO_BORRADOR", "BORRADOR_COT"),
	}
}

func configuracionEditabilidadSolicitud() services.SolicitudEditabilidadConfig {
	config := configuracionDocumentoRequerido()
	return services.SolicitudEditabilidadConfig{
		TipoParametroEstadoSolicitud: config.TipoParametroEstadoSolicitud,
		CodigoEstadoEditable:         config.CodigoEstadoBorrador,
	}
}

func configuracionListadoSolicitudes() services.SolicitudListadoConfig {
	return services.SolicitudListadoConfig{
		TipoParametroEstadoSolicitud: textoEnvODefecto(
			"COTIZACIONES_TIPO_PARAMETRO_ESTADO_SOLICITUD", "EST_SOL_COT"),
		TipoParametroEstadoPostulacion: textoEnvODefecto(
			"COTIZACIONES_TIPO_PARAMETRO_ESTADO_POSTULACION", "EST_POST_COT"),
		DiasObservacionNoAdjudicada: enteroEnvODefecto(
			"COTIZACIONES_DIAS_OBSERVACION_NO_ADJUDICADA", 0),
		DiasHabilesObservacionAdjudicada: enteroEnvODefecto(
			"COTIZACIONES_DIAS_HABILES_OBSERVACION_ADJUDICADA", 0),
		CalendarioFestivosURL: textoEnvODefecto(
			"CALENDARIO_FESTIVOS_URL", ""),
	}
}

// enteroEnvODefecto lee una variable de entorno entera no negativa. Si no
// existe o no es válida usa el valor por defecto.
func enteroEnvODefecto(nombre string, defecto int) int {
	texto := strings.TrimSpace(os.Getenv(nombre))
	if texto == "" {
		return defecto
	}
	valor, err := strconv.Atoi(texto)
	if err != nil || valor < 0 {
		return defecto
	}
	return valor
}

// textoEnvODefecto lee una variable de entorno de texto y usa el valor por
// defecto cuando no está definida.
func textoEnvODefecto(nombre, defecto string) string {
	valor := strings.TrimSpace(os.Getenv(nombre))
	if valor == "" {
		return defecto
	}
	return valor
}

// listaEnvODefecto lee una variable de entorno con valores separados por
// comas (por ejemplo, roles) y usa el valor por defecto si no está definida.
func listaEnvODefecto(nombre, defecto string) []string {
	var valores []string
	for _, v := range strings.Split(textoEnvODefecto(nombre, defecto), ",") {
		if v = strings.TrimSpace(v); v != "" {
			valores = append(valores, v)
		}
	}
	if len(valores) == 0 {
		log.Fatalf("la variable de entorno %s debe tener al menos un valor", nombre)
	}
	return valores
}

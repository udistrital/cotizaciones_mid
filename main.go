package main

import (
	"context"
	"log"
	"os"
	"strings"

	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/beego/beego/v2/server/web/filter/cors"

	"github.com/udistrital/cotizaciones_mid/controllers"
	_ "github.com/udistrital/cotizaciones_mid/routers"
	"github.com/udistrital/cotizaciones_mid/services"
)

func main() {
	allowedOrigins := []string{"*.udistrital.edu.co"}
	if beego.BConfig.RunMode == beego.DEV {
		allowedOrigins = []string{"*"}
		beego.BConfig.WebConfig.DirectoryIndex = true
		beego.BConfig.WebConfig.StaticDir["/swagger"] = "swagger"
	}

	beego.InsertFilter("*", beego.BeforeRouter, cors.Allow(&cors.Options{
		AllowOrigins: allowedOrigins,
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{
			"Accept",
			"Authorization",
			"Content-Type",
			"User-Agent"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	configurarPropagacionAuthorization()

	controllers.ConfigurarDocumentoRequeridoService(services.NewDocumentoRequeridoService(
		services.DocumentoRequeridoConfig{
			TipoParametroEstadoSolicitud: textoObligatorioEnv("COTIZACIONES_TIPO_PARAMETRO_ESTADO_SOLICITUD"),
			CodigoEstadoBorrador:         textoObligatorioEnv("COTIZACIONES_CODIGO_ESTADO_BORRADOR"),
		},
		services.NewParametroResolver(),
	))

	beego.Run()
}

// configurarPropagacionAuthorization copia el header Authorization de la
// petición al contexto. utils_oas/request lo reenvía desde ahí a las APIs
// externas (Parámetros exige el token del usuario).
func configurarPropagacionAuthorization() {
	beego.InsertFilter("*", beego.BeforeExec, func(ctx *beecontext.Context) {
		authorization := ctx.Request.Header.Get("Authorization")
		if strings.TrimSpace(authorization) == "" {
			return
		}
		//lint:ignore SA1029 utils_oas/request lee la llave "Authorization" como string.
		requestContext := context.WithValue(ctx.Request.Context(), "Authorization", authorization) //nolint:staticcheck
		ctx.Request = ctx.Request.WithContext(requestContext)
	})
}

// textoObligatorioEnv lee una variable de entorno obligatoria. Si falta, el
// MID no arranca: es preferible a operar con una configuración incompleta.
func textoObligatorioEnv(nombre string) string {
	valor := strings.TrimSpace(os.Getenv(nombre))
	if valor == "" {
		log.Fatalf("la variable de entorno %s es obligatoria", nombre)
	}
	return valor
}

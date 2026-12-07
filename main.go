package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/beego/beego/v2/server/web/filter/cors"

	"github.com/udistrital/cotizaciones_mid/config"
	"github.com/udistrital/cotizaciones_mid/controllers"
	_ "github.com/udistrital/cotizaciones_mid/routers"
	"github.com/udistrital/cotizaciones_mid/services"
)

func main() {
	if beego.BConfig.RunMode == "dev" {
		beego.BConfig.WebConfig.DirectoryIndex = true
		beego.BConfig.WebConfig.StaticDir["/swagger"] = "swagger"
	}

	controllers.ConfigurarDocumentoRequeridoService(services.NewDocumentoRequeridoService(
		services.DocumentoRequeridoConfig{
			EstadoBorradorId: enteroPositivoEnv("COTIZACIONES_ESTADO_BORRADOR_ID"),
		},
	))

	configurarCORS()
	beego.Run()
}

// configurarCORS registra el filtro que responde los preflight OPTIONS y
// agrega los encabezados CORS a las respuestas del MID. Debe ejecutarse antes
// del router para que un OPTIONS no termine en 404. Tomado de agora_mid.
func configurarCORS() {
	beego.InsertFilter("*", beego.BeforeRouter, cors.Allow(&cors.Options{
		AllowOrigins: config.CORSAllowedOrigins(beego.BConfig.RunMode),
		AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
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
		},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))
}

// enteroPositivoEnv lee una variable de entorno obligatoria que debe ser un
// entero positivo. Si falta o es inválida, el MID no arranca: es preferible a
// operar con un Id incorrecto.
func enteroPositivoEnv(nombre string) int {
	valor := strings.TrimSpace(os.Getenv(nombre))
	id, err := strconv.Atoi(valor)
	if err != nil || id <= 0 {
		log.Fatalf("%s debe ser un entero positivo (valor actual: %q)", nombre, valor)
	}
	return id
}

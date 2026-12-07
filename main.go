package main

import (
	"log"
	"os"
	"strconv"
	"strings"

	beego "github.com/beego/beego/v2/server/web"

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

	beego.Run()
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

// Package services — service de parámetros. Consume la API de parámetros
// leyendo su URL base desde la configuración `ParametrosHost` y reutilizando
// las utilidades HTTP compartidas en http_utils.go.
package services

import (
	"context"
	"net/http"
	"net/url"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/udistrital/utils_oas/v2/request"
)

// claveHostParametros es la clave de configuración (conf/app.conf) con la URL
// base de la API de parámetros, de la forma http://host:puerto/v1.
const claveHostParametros = "ParametrosHost"

// servicioParametros identifica este service en los logs.
const servicioParametros = "parametros"

// Mensajes públicos neutros del service de parámetros. No revelan host,
// puerto ni URL interna.
const (
	msgConexionParametros      = "No fue posible conectar con el servicio de parámetros"
	msgProcesarParametros      = "No fue posible procesar la respuesta del servicio de parámetros"
	msgConfiguracionParametros = "El servicio de parámetros no está configurado correctamente"
)

// hostParametros lee la URL base de la API de parámetros desde la configuración.
func hostParametros() string {
	v, _ := beego.AppConfig.String(claveHostParametros)
	return v
}

// GetAllParametros lista recursos de la API de parámetros en el `endpoint`
// indicado y decodifica la respuesta en `target`. Los parámetros de consulta
// son opcionales; con nil o vacíos conserva la consulta original del endpoint.
// El llamador consume `target` solo cuando ok es true.
func GetAllParametros(ctx context.Context, endpoint string, queryParams url.Values, target any) (ok bool, statusCode int, err error) {
	u, perr := construirURL(hostParametros(), endpoint, queryParams)
	if perr != nil {
		registrarLogs(servicioParametros, "GetAll", http.MethodGet, "construir-url", "", 0, perr)
		return false, http.StatusInternalServerError, &errPublico{msgConfiguracionParametros}
	}
	status, rerr := request.GetWithContext(ctx, u, target)
	return traducir(ctx, servicioParametros, "GetAll", http.MethodGet, u, status, rerr, msgConexionParametros, msgProcesarParametros)
}

// GetOneParametros obtiene un único recurso de la API de parámetros en el
// `endpoint` del recurso individual (por ejemplo "parametro/15") y lo
// decodifica en `target`.
func GetOneParametros(ctx context.Context, endpoint string, target any) (ok bool, statusCode int, err error) {
	u, perr := construirURL(hostParametros(), endpoint, nil)
	if perr != nil {
		registrarLogs(servicioParametros, "GetOne", http.MethodGet, "construir-url", "", 0, perr)
		return false, http.StatusInternalServerError, &errPublico{msgConfiguracionParametros}
	}
	status, rerr := request.GetWithContext(ctx, u, target)
	return traducir(ctx, servicioParametros, "GetOne", http.MethodGet, u, status, rerr, msgConexionParametros, msgProcesarParametros)
}

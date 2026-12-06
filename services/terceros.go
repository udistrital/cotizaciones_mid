// Package services — service de terceros. Consume el CRUD de terceros leyendo
// su URL base desde la configuración `TercerosCrudHost` y reutilizando las
// utilidades HTTP compartidas en http_utils.go. Expone únicamente las
// operaciones de lectura (GetAll y GetOne).
package services

import (
	"context"
	"net/http"
	"net/url"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/udistrital/utils_oas/v2/request"
)

// claveHostTerceros es la clave de configuración (conf/app.conf) con la URL
// base del CRUD de terceros, de la forma http://host:puerto/v1.
const claveHostTerceros = "TercerosCrudHost"

// servicioTerceros identifica este service en los logs.
const servicioTerceros = "terceros"

// Mensajes públicos neutros del service de terceros. No revelan host, puerto
// ni URL interna.
const (
	msgConexionTerceros      = "No fue posible conectar con el servicio de terceros"
	msgProcesarTerceros      = "No fue posible procesar la respuesta del servicio de terceros"
	msgConfiguracionTerceros = "El servicio de terceros no está configurado correctamente"
)

// hostTerceros lee la URL base del CRUD de terceros desde la configuración.
func hostTerceros() string {
	v, _ := beego.AppConfig.String(claveHostTerceros)
	return v
}

// GetAllTerceros lista recursos del CRUD de terceros en el `endpoint` indicado
// y decodifica la respuesta en `target` (puntero provisto por el llamador). Los
// parámetros de consulta son opcionales: con nil o vacíos conserva la consulta
// original del endpoint. El llamador consume `target` solo cuando ok es true.
func GetAllTerceros(ctx context.Context, endpoint string, queryParams url.Values, target any) (ok bool, statusCode int, err error) {
	u, perr := construirURL(hostTerceros(), endpoint, queryParams)
	if perr != nil {
		registrarLogs(servicioTerceros, "GetAll", http.MethodGet, "construir-url", "", 0, perr)
		return false, http.StatusInternalServerError, &errPublico{msgConfiguracionTerceros}
	}
	status, rerr := request.GetWithContext(ctx, u, target)
	return traducir(ctx, servicioTerceros, "GetAll", http.MethodGet, u, status, rerr, msgConexionTerceros, msgProcesarTerceros)
}

// GetOneTerceros obtiene un único recurso del CRUD de terceros en el `endpoint`
// del recurso individual (por ejemplo "tercero/15") y lo decodifica en `target`.
func GetOneTerceros(ctx context.Context, endpoint string, target any) (ok bool, statusCode int, err error) {
	u, perr := construirURL(hostTerceros(), endpoint, nil)
	if perr != nil {
		registrarLogs(servicioTerceros, "GetOne", http.MethodGet, "construir-url", "", 0, perr)
		return false, http.StatusInternalServerError, &errPublico{msgConfiguracionTerceros}
	}
	status, rerr := request.GetWithContext(ctx, u, target)
	return traducir(ctx, servicioTerceros, "GetOne", http.MethodGet, u, status, rerr, msgConexionTerceros, msgProcesarTerceros)
}

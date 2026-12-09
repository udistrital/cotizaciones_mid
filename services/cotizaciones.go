// Package services expone la capa de servicios que consume por HTTP los CRUD
// externos de la OAS. El service de cotizaciones consume el CRUD de
// cotizaciones leyendo su URL base desde la configuración `CotizacionesCrudHost`
// y delegando la ejecución HTTP en github.com/udistrital/utils_oas/v2/request.
// Las utilidades HTTP compartidas con otros services viven en http_utils.go.
package services

import (
	"context"
	"net/http"
	"net/url"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/udistrital/utils_oas/v2/request"
)

// claveHostCotizaciones es la clave de configuración (conf/app.conf) con la URL
// base del CRUD de cotizaciones, de la forma http://host:puerto/v1.
const claveHostCotizaciones = "CotizacionesCrudHost"

// servicioCotizaciones identifica este service en los logs.
const servicioCotizaciones = "cotizaciones"

// Mensajes públicos neutros del service de cotizaciones. No revelan host,
// puerto ni URL interna.
const (
	msgConexionCotizaciones      = "No fue posible conectar con el servicio de cotizaciones"
	msgProcesarCotizaciones      = "No fue posible procesar la respuesta del servicio de cotizaciones"
	msgConfiguracionCotizaciones = "El servicio de cotizaciones no está configurado correctamente"
)

// hostCotizaciones lee la URL base del CRUD de cotizaciones desde la configuración.
func hostCotizaciones() string {
	v, _ := beego.AppConfig.String(claveHostCotizaciones)
	return v
}

// GetAllCotizaciones lista recursos del CRUD de cotizaciones en el `endpoint`
// indicado y decodifica la respuesta en `target`. Los parámetros de consulta
// son opcionales; con nil o vacíos conserva la consulta original del endpoint.
// El llamador consume `target` solo cuando ok es true.
func GetAllCotizaciones(ctx context.Context, endpoint string, queryParams url.Values, target any) (ok bool, statusCode int, err error) {
	u, perr := construirURL(hostCotizaciones(), endpoint, queryParams)
	if perr != nil {
		registrarLogs(servicioCotizaciones, "GetAll", http.MethodGet, "construir-url", "", 0, perr)
		return false, http.StatusInternalServerError, &errPublico{msgConfiguracionCotizaciones}
	}
	status, rerr := request.GetWithContext(ctx, u, target)
	return traducir(ctx, servicioCotizaciones, "GetAll", http.MethodGet, u, status, rerr, msgConexionCotizaciones, msgProcesarCotizaciones)
}

// GetOneCotizaciones obtiene un único recurso del CRUD de cotizaciones en el
// `endpoint` del recurso individual (por ejemplo "solicitud_cotizacion/15") y
// lo decodifica en `target`.
func GetOneCotizaciones(ctx context.Context, endpoint string, target any) (ok bool, statusCode int, err error) {
	u, perr := construirURL(hostCotizaciones(), endpoint, nil)
	if perr != nil {
		registrarLogs(servicioCotizaciones, "GetOne", http.MethodGet, "construir-url", "", 0, perr)
		return false, http.StatusInternalServerError, &errPublico{msgConfiguracionCotizaciones}
	}
	status, rerr := request.GetWithContext(ctx, u, target)
	return traducir(ctx, servicioCotizaciones, "GetOne", http.MethodGet, u, status, rerr, msgConexionCotizaciones, msgProcesarCotizaciones)
}

// PostCotizaciones crea un recurso en el CRUD de cotizaciones enviando `payload`
// como JSON y decodifica la respuesta en `target`.
func PostCotizaciones(ctx context.Context, endpoint string, payload any, target any) (ok bool, statusCode int, err error) {
	u, perr := construirURL(hostCotizaciones(), endpoint, nil)
	if perr != nil {
		registrarLogs(servicioCotizaciones, "Post", http.MethodPost, "construir-url", "", 0, perr)
		return false, http.StatusInternalServerError, &errPublico{msgConfiguracionCotizaciones}
	}
	status, rerr := request.PostWithContext(ctx, u, payload, target)
	return traducir(ctx, servicioCotizaciones, "Post", http.MethodPost, u, status, rerr, msgConexionCotizaciones, msgProcesarCotizaciones)
}

// PutCotizaciones actualiza un recurso en el CRUD de cotizaciones enviando
// `payload` como JSON y decodifica la respuesta en `target`.
func PutCotizaciones(ctx context.Context, endpoint string, payload any, target any) (ok bool, statusCode int, err error) {
	u, perr := construirURL(hostCotizaciones(), endpoint, nil)
	if perr != nil {
		registrarLogs(servicioCotizaciones, "Put", http.MethodPut, "construir-url", "", 0, perr)
		return false, http.StatusInternalServerError, &errPublico{msgConfiguracionCotizaciones}
	}
	status, rerr := request.PutWithContext(ctx, u, payload, target)
	return traducir(ctx, servicioCotizaciones, "Put", http.MethodPut, u, status, rerr, msgConexionCotizaciones, msgProcesarCotizaciones)
}

// DeleteCotizaciones elimina un recurso en el CRUD de cotizaciones. Los CRUD de
// la OAS hacen eliminación lógica y decodifican la respuesta en `target`.
func DeleteCotizaciones(ctx context.Context, endpoint string, target any) (ok bool, statusCode int, err error) {
	u, perr := construirURL(hostCotizaciones(), endpoint, nil)
	if perr != nil {
		registrarLogs(servicioCotizaciones, "Delete", http.MethodDelete, "construir-url", "", 0, perr)
		return false, http.StatusInternalServerError, &errPublico{msgConfiguracionCotizaciones}
	}
	status, rerr := request.DeleteWithContext(ctx, u, target)
	return traducir(ctx, servicioCotizaciones, "Delete", http.MethodDelete, u, status, rerr, msgConexionCotizaciones, msgProcesarCotizaciones)
}

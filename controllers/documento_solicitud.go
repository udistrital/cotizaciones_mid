package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/udistrital/cotizaciones_mid/services"
)

const maximoBodyDocumentoSolicitud = 7_000_000

type DocumentoSolicitudController struct {
	beego.Controller
}

func (c *DocumentoSolicitudController) URLMapping() {
	c.Mapping("Cargar", c.Cargar)
	c.Mapping("Listar", c.Listar)
	c.Mapping("Descargar", c.Descargar)
	c.Mapping("Eliminar", c.Eliminar)
}

func (c *DocumentoSolicitudController) Cargar() {
	ctx, ok := c.contextoDocumento()
	if !ok {
		return
	}
	body := c.Ctx.Input.RequestBody
	if len(body) > maximoBodyDocumentoSolicitud {
		c.responderError(http.StatusRequestEntityTooLarge, "El archivo supera el tamaño máximo permitido", nil)
		return
	}
	var entrada services.EntradaDocumentoSolicitud
	if err := json.Unmarshal(body, &entrada); err != nil {
		c.responderError(http.StatusBadRequest, "El cuerpo de la solicitud no es válido", nil)
		return
	}
	documento, err := (services.DocumentosSolicitudService{}).Cargar(ctx, c.numeroSolicitud(), entrada)
	if err != nil {
		c.responderErrorDesdeServicio(err)
		return
	}
	c.responder(http.StatusCreated, true, "Anexo asociado a la solicitud", documento)
}

func (c *DocumentoSolicitudController) Listar() {
	ctx, ok := c.contextoDocumento()
	if !ok {
		return
	}
	documentos, err := (services.DocumentosSolicitudService{}).Listar(ctx, c.numeroSolicitud())
	if err != nil {
		c.responderErrorDesdeServicio(err)
		return
	}
	c.responder(http.StatusOK, true, "Anexos consultados", documentos)
}

func (c *DocumentoSolicitudController) Descargar() {
	ctx, ok := c.contextoDocumento()
	if !ok {
		return
	}
	documentoID, err := strconv.Atoi(c.Ctx.Input.Param(":documentoId"))
	if err != nil || documentoID <= 0 {
		c.responderError(http.StatusBadRequest, "El identificador documental no es válido", nil)
		return
	}
	contenido, err := (services.DocumentosSolicitudService{}).Descargar(ctx, c.numeroSolicitud(), documentoID)
	if err != nil {
		c.responderErrorDesdeServicio(err)
		return
	}
	c.responder(http.StatusOK, true, "Contenido documental consultado", contenido)
}

func (c *DocumentoSolicitudController) Eliminar() {
	ctx, ok := c.contextoAutorizado()
	if !ok {
		return
	}
	documentoID, err := strconv.Atoi(c.Ctx.Input.Param(":documentoId"))
	if err != nil || documentoID <= 0 {
		c.responderError(http.StatusBadRequest, "El identificador documental no es válido", nil)
		return
	}
	if err := (services.DocumentosSolicitudService{}).Eliminar(ctx, c.numeroSolicitud(), documentoID); err != nil {
		c.responderErrorDesdeServicio(err)
		return
	}
	c.responder(http.StatusOK, true, "Asociación documental retirada", nil)
}

// contextoDocumento valida el formato del encabezado y lo propaga a los servicios
// descendentes; no valida el token ni concede autorización sobre el documento.
func (c *DocumentoSolicitudController) contextoDocumento() (context.Context, bool) {
	ctx, ok := contextoConBearer(c.Ctx.Request)
	if !ok {
		c.responderError(http.StatusUnauthorized, "Se requiere un token Bearer", nil)
		return nil, false
	}
	return ctx, true
}

func (c *DocumentoSolicitudController) contextoAutorizado() (context.Context, bool) {
	authorization := strings.TrimSpace(c.Ctx.Request.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(authorization), "bearer ") || len(strings.TrimSpace(authorization[7:])) == 0 {
		c.responderError(http.StatusUnauthorized, "Se requiere un token Bearer", nil)
		return nil, false
	}
	c.responderError(http.StatusServiceUnavailable, "La validación del token y la autorización contextual aún no están configuradas", nil)
	return nil, false
}

func contextoConBearer(request *http.Request) (context.Context, bool) {
	authorization := strings.TrimSpace(request.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(authorization), "bearer ") || len(strings.TrimSpace(authorization[7:])) == 0 {
		return nil, false
	}
	return context.WithValue(request.Context(), "Authorization", authorization), true
}

func (c *DocumentoSolicitudController) numeroSolicitud() string {
	return c.Ctx.Input.Param(":numeroSolicitud")
}

func (c *DocumentoSolicitudController) responder(status int, success bool, message string, data any) {
	c.Ctx.Output.SetStatus(status)
	c.Ctx.Output.Header("Content-Type", "application/json; charset=utf-8")
	_ = c.Ctx.Output.JSON(map[string]any{
		"Success": success,
		"Status":  strconv.Itoa(status),
		"Message": message,
		"Data":    data,
	}, false, false)
}

func (c *DocumentoSolicitudController) responderError(status int, message string, data any) {
	c.responder(status, false, message, data)
}

func (c *DocumentoSolicitudController) responderErrorDesdeServicio(err error) {
	var serviceError *services.ErrorDocumentoSolicitud
	if errors.As(err, &serviceError) {
		var data any
		if serviceError.OperacionID != "" {
			data = map[string]any{
				"OperacionId": serviceError.OperacionID,
				"Reconciliar": serviceError.Reconciliar,
			}
		}
		c.responderError(serviceError.StatusCode, serviceError.Message, data)
		return
	}
	c.responderError(http.StatusInternalServerError, "No fue posible procesar la operación documental", nil)
}

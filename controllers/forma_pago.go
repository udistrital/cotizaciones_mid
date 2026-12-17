package controllers

import (
	"fmt"
	"net/http"
	"net/url"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// FormaPagoController gestiona las formas de pago asociadas a una solicitud.
type FormaPagoController struct {
	beego.Controller
}

// responderResultadoFormaPago conserva el envelope estándar del MID.
func responderResultadoFormaPago(
	c *beego.Controller,
	ok bool,
	status int,
	response *utils.APIResponse,
	err error,
	mensaje string,
) {
	if !ok {
		if status < 400 || status > 599 {
			status = http.StatusBadGateway
		}
		if err != nil {
			mensaje = err.Error()
		}
		utils.WriteError(c, status, mensaje, nil)
		return
	}

	if response == nil {
		utils.WriteError(c, http.StatusBadGateway,
			"El servicio de formas de pago devolvió una respuesta vacía", nil)
		return
	}

	if response.Message != "" {
		mensaje = response.Message
	}
	utils.WriteSuccess(c, status, mensaje, response.Data)
}

// GetBySolicitud consulta las formas de pago activas de una solicitud.
func (c *FormaPagoController) GetBySolicitud() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":id",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}

	filtros := url.Values{
		"query": {fmt.Sprintf("Activo:true,MstSolicitudCotizacionId.Id:%d", solicitudID)},
		"limit": {"0"},
	}

	response := &utils.APIResponse{}
	ok, status, err := services.GetAllFormaPago(
		c.Ctx.Request.Context(), filtros, response,
	)
	responderResultadoFormaPago(&c.Controller, ok, status, response, err,
		"Formas de pago consultadas correctamente")
}

// Create registra una forma de pago.
func (c *FormaPagoController) Create() {
	var payload map[string]any
	if !decodificarCuerpo(&c.Controller, &payload) {
		return
	}
	if len(payload) == 0 {
		utils.WriteError(&c.Controller, http.StatusBadRequest,
			"El cuerpo debe contener los datos de la forma de pago", nil)
		return
	}

	response := &utils.APIResponse{}
	ok, status, err := services.PostFormaPago(
		c.Ctx.Request.Context(), payload, response,
	)
	responderResultadoFormaPago(&c.Controller, ok, status, response, err,
		"Forma de pago registrada correctamente")
}

// Update actualiza una forma de pago existente.
func (c *FormaPagoController) Update() {
	id, ok := leerIDRuta(&c.Controller, ":id",
		"El identificador de la forma de pago debe ser un entero positivo")
	if !ok {
		return
	}

	var payload map[string]any
	if !decodificarCuerpo(&c.Controller, &payload) {
		return
	}
	if len(payload) == 0 {
		utils.WriteError(&c.Controller, http.StatusBadRequest,
			"El cuerpo debe contener los datos que se van a actualizar", nil)
		return
	}

	response := &utils.APIResponse{}
	ok, status, err := services.PutFormaPago(
		c.Ctx.Request.Context(), id, payload, response,
	)
	responderResultadoFormaPago(&c.Controller, ok, status, response, err,
		"Forma de pago actualizada correctamente")
}

// Delete realiza la eliminación lógica de una forma de pago.
func (c *FormaPagoController) Delete() {
	id, ok := leerIDRuta(&c.Controller, ":id",
		"El identificador de la forma de pago debe ser un entero positivo")
	if !ok {
		return
	}

	response := &utils.APIResponse{}
	ok, status, err := services.DeleteFormaPago(
		c.Ctx.Request.Context(), id, response,
	)
	responderResultadoFormaPago(&c.Controller, ok, status, response, err,
		"Forma de pago eliminada correctamente")
}

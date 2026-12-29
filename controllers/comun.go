// Package controllers recibe las peticiones HTTP del MID, delega en la capa de
// servicios y escribe la respuesta estándar. No contiene lógica de negocio.
package controllers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/utils"
)

// maxCuerpoPeticion limita el tamaño del JSON que acepta el MID.
const maxCuerpoPeticion = 128 * 1024

// decodificarCuerpo lee el cuerpo JSON de la petición en destino. Rechaza un
// Content-Type distinto de JSON, cuerpos demasiado grandes, campos desconocidos
// y más de un objeto. Si falla, ya escribió la respuesta 400 y devuelve false.
func decodificarCuerpo(c *beego.Controller, destino any) bool {
	cuerpo, ok := leerCuerpo(c)
	if !ok {
		return false
	}

	dec := json.NewDecoder(bytes.NewReader(cuerpo))
	dec.DisallowUnknownFields()
	if err := dec.Decode(destino); err != nil {
		utils.WriteError(c, http.StatusBadRequest,
			"La petición no es un JSON válido o contiene campos no permitidos", nil)
		return false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		utils.WriteError(c, http.StatusBadRequest,
			"La petición debe contener un único objeto JSON", nil)
		return false
	}
	return true
}

// leerCuerpo valida el Content-Type y el tamaño y devuelve el cuerpo crudo.
// Si falla, ya escribió la respuesta 400 y devuelve false.
func leerCuerpo(c *beego.Controller) ([]byte, bool) {
	return leerCuerpoConLimite(
		c,
		maxCuerpoPeticion,
		"El cuerpo de la petición supera el tamaño máximo permitido",
		"El cuerpo de la petición es obligatorio",
	)
}

func leerCuerpoConLimite(
	c *beego.Controller,
	limite int,
	mensajeExceso, mensajeVacio string,
) ([]byte, bool) {
	tipoContenido := strings.TrimSpace(c.Ctx.Input.Header("Content-Type"))
	if tipoContenido != "" && !strings.HasPrefix(strings.ToLower(tipoContenido), "application/json") {
		utils.WriteError(c, http.StatusBadRequest, "El Content-Type debe ser application/json", nil)
		return nil, false
	}

	cuerpo := c.Ctx.Input.RequestBody
	if len(cuerpo) == 0 && c.Ctx.Request.Body != nil {
		cuerpo, _ = io.ReadAll(io.LimitReader(c.Ctx.Request.Body, int64(limite)+1))
	}
	if len(cuerpo) > limite {
		utils.WriteError(c, http.StatusBadRequest, mensajeExceso, nil)
		return nil, false
	}
	if len(cuerpo) == 0 {
		utils.WriteError(c, http.StatusBadRequest, mensajeVacio, nil)
		return nil, false
	}
	return cuerpo, true
}

// leerIDRuta lee el parámetro de ruta indicado (por ejemplo ":id") como entero
// positivo. Si no lo es, escribe la respuesta 400 con mensaje y devuelve false.
func leerIDRuta(c *beego.Controller, parametro, mensaje string) (int, bool) {
	valor := strings.TrimSpace(c.Ctx.Input.Param(parametro))
	id, err := strconv.Atoi(valor)
	if err != nil || id <= 0 {
		utils.WriteError(c, http.StatusBadRequest, mensaje, nil)
		return 0, false
	}
	return id, true
}

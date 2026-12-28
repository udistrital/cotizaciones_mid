package controllers

import (
	"net/http"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// ObservacionesController gestiona las observaciones y sus respuestas.
type ObservacionesController struct {
	beego.Controller
}

type contenidoObservacionEntrada struct {
	Texto string `json:"Texto"`
}

// responderResultadoObservaciones conserva el envelope estándar del MID.
func responderResultadoObservaciones(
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
			"El servicio de observaciones devolvió una respuesta vacía", nil)
		return
	}

	if response.Message != "" {
		mensaje = response.Message
	}
	utils.WriteSuccess(c, status, mensaje, response.Data)
}

// GetAll lista las observaciones de una relación proveedor-solicitud y versión.
// @Title GetAll
// @Param relacionId path int true "Identificador de la relación proveedor-solicitud"
// @Param versionId path int true "Identificador de la versión histórica"
// @Success 200
// @Failure 400 identificadores inválidos
// @Failure 401 token ausente o inválido
// @Failure 403 proveedor no autorizado
// @Failure 502 error al consultar el CRUD
// @router /observaciones/relacion/:relacionId/version/:versionId [get]
func (c *ObservacionesController) GetAll() {
	relacionID, ok := leerIDRuta(&c.Controller, ":relacionId",
		"El identificador de la relación debe ser un entero positivo")
	if !ok {
		return
	}

	versionID, ok := leerIDRuta(&c.Controller, ":versionId",
		"El identificador de la versión debe ser un entero positivo")
	if !ok {
		return
	}

	response := &utils.APIResponse{}
	ok, status, err := services.ListarObservaciones(
		c.Ctx.Request.Context(), int64(relacionID), int64(versionID), response,
	)
	responderResultadoObservaciones(&c.Controller, ok, status, response, err,
		"Observaciones consultadas correctamente")
}

// Post registra una observación para una relación proveedor-solicitud y versión.
// @Title Post
// @Param relacionId path int true "Identificador de la relación proveedor-solicitud"
// @Param versionId path int true "Identificador de la versión histórica"
// @Param body body contenidoObservacionEntrada true "Contenido de la observación"
// @Success 201
// @Failure 400 datos inválidos
// @Failure 401 token ausente o inválido
// @Failure 403 proveedor no autorizado
// @Failure 502 error al registrar en el CRUD
// @router /observaciones/relacion/:relacionId/version/:versionId [post]
func (c *ObservacionesController) Post() {
	relacionID, ok := leerIDRuta(&c.Controller, ":relacionId",
		"El identificador de la relación debe ser un entero positivo")
	if !ok {
		return
	}

	versionID, ok := leerIDRuta(&c.Controller, ":versionId",
		"El identificador de la versión debe ser un entero positivo")
	if !ok {
		return
	}

	var entrada contenidoObservacionEntrada
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}

	response := &utils.APIResponse{}
	ok, status, err := services.RegistrarObservacion(
		c.Ctx.Request.Context(),
		int64(relacionID),
		int64(versionID),
		entrada.Texto,
		response,
	)
	responderResultadoObservaciones(&c.Controller, ok, status, response, err,
		"Observación registrada correctamente")
}

// GetRespuestas lista las respuestas activas de una observación.
// @Title GetRespuestas
// @Param observacionId path int true "Identificador de la observación"
// @Success 200
// @Failure 400 identificador inválido
// @Failure 401 token ausente o inválido
// @Failure 403 usuario no autorizado
// @Failure 502 error al consultar el CRUD
// @router /observaciones/:observacionId/respuestas [get]
func (c *ObservacionesController) GetRespuestas() {
	observacionID, ok := leerIDRuta(&c.Controller, ":observacionId",
		"El identificador de la observación debe ser un entero positivo")
	if !ok {
		return
	}

	response := &utils.APIResponse{}
	ok, status, err := services.ListarRespuestasObservacion(
		c.Ctx.Request.Context(), int64(observacionID), response,
	)
	responderResultadoObservaciones(&c.Controller, ok, status, response, err,
		"Respuestas consultadas correctamente")
}

// PostRespuesta registra una respuesta del solicitante a una observación.
// @Title PostRespuesta
// @Param observacionId path int true "Identificador de la observación"
// @Param body body contenidoObservacionEntrada true "Contenido de la respuesta"
// @Success 201
// @Failure 400 datos inválidos
// @Failure 401 token ausente o inválido
// @Failure 403 usuario no autorizado
// @Failure 502 error al registrar en el CRUD
// @router /observaciones/:observacionId/respuestas [post]
func (c *ObservacionesController) PostRespuesta() {
	observacionID, ok := leerIDRuta(&c.Controller, ":observacionId",
		"El identificador de la observación debe ser un entero positivo")
	if !ok {
		return
	}

	var entrada contenidoObservacionEntrada
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}

	response := &utils.APIResponse{}
	ok, status, err := services.RegistrarRespuestaObservacion(
		c.Ctx.Request.Context(), int64(observacionID), entrada.Texto, response,
	)
	responderResultadoObservaciones(&c.Controller, ok, status, response, err,
		"Respuesta registrada correctamente")
}

// PutRespuesta edita la respuesta activa de una observación.
// @Title PutRespuesta
// @Param observacionId path int true "Identificador de la observación"
// @Param body body contenidoObservacionEntrada true "Contenido actualizado de la respuesta"
// @Success 200
// @Failure 400 datos inválidos
// @Failure 401 token ausente o inválido
// @Failure 403 usuario no autorizado
// @Failure 404 respuesta activa inexistente
// @Failure 409 respuestas activas duplicadas
// @Failure 502 error al actualizar en el CRUD
// @router /observaciones/:observacionId/respuestas [put]
func (c *ObservacionesController) PutRespuesta() {
	observacionID, ok := leerIDRuta(&c.Controller, ":observacionId",
		"El identificador de la observación debe ser un entero positivo")
	if !ok {
		return
	}

	var entrada contenidoObservacionEntrada
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}

	response := &utils.APIResponse{}
	ok, status, err := services.EditarRespuestaObservacion(
		c.Ctx.Request.Context(), int64(observacionID), entrada.Texto, response,
	)
	responderResultadoObservaciones(&c.Controller, ok, status, response, err,
		"Respuesta actualizada correctamente")
}

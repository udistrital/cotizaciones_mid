package controllers

import (
	"context"
	"errors"
	"net/http"

	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// NucleoBasicoServicio es lo que el controller necesita de la capa de
// servicios. Es una interfaz para poder probar el controller con un fake.
type NucleoBasicoServicio interface {
	Registrar(ctx context.Context, solicitudID int, entrada models.NucleoBasicoEntrada) (models.NucleoBasico, error)
	ListarActivos(ctx context.Context, solicitudID int) ([]models.NucleoBasico, error)
	Eliminar(ctx context.Context, solicitudID, nucleoID int) (models.NucleoBasico, error)
}

var nucleoBasicoServicio NucleoBasicoServicio

// ConfigurarNucleoBasicoService inyecta el servicio desde main.go.
func ConfigurarNucleoBasicoService(servicio NucleoBasicoServicio) {
	nucleoBasicoServicio = servicio
}

// NucleoBasicoController gestiona los núcleos básicos SNIES de una solicitud.
type NucleoBasicoController struct {
	beego.Controller
}

// GetAll consulta los núcleos básicos SNIES activos asociados a una solicitud.
// @Title GetAll
// @Description Consulta los núcleos básicos de conocimiento SNIES de una solicitud de cotización
// @Param idSolicitud path int true "Identificador de la solicitud"
// @Success 200 {object} []models.NucleoBasico
// @Failure 400 identificador inválido
// @Failure 404 solicitud inexistente o inactiva
// @Failure 502 error consultando el CRUD
// @router /nucleo_basico/solicitud/:idSolicitud [get]
func (c *NucleoBasicoController) GetAll() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	if nucleoBasicoServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de núcleos básicos no está configurado", nil)
		return
	}

	nucleos, err := nucleoBasicoServicio.ListarActivos(
		c.Ctx.Request.Context(), solicitudID,
	)
	if err != nil {
		responderErrorNucleoBasico(&c.Controller, err)
		return
	}

	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Núcleos básicos de conocimiento consultados", nucleos)
}

// Post registra un núcleo básico SNIES en la solicitud indicada.
// @Title Post
// @Description Registra un núcleo básico de conocimiento SNIES en una solicitud de cotización
// @Param idSolicitud path int true "Identificador de la solicitud"
// @Param body body models.NucleoBasicoEntrada true "Identificador del núcleo básico de conocimiento"
// @Success 201 {object} models.NucleoBasico
// @Failure 400 datos inválidos
// @Failure 404 solicitud inexistente
// @Failure 409 solicitud no editable o núcleo básico ya asociado
// @Failure 502 error consultando Parámetros o el CRUD
// @router /nucleo_basico/solicitud/:idSolicitud [post]
func (c *NucleoBasicoController) Post() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}

	var entrada models.NucleoBasicoEntrada
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if nucleoBasicoServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de núcleos básicos no está configurado", nil)
		return
	}

	nucleo, err := nucleoBasicoServicio.Registrar(
		c.Ctx.Request.Context(), solicitudID, entrada,
	)
	if err != nil {
		responderErrorNucleoBasico(&c.Controller, err)
		return
	}

	utils.WriteSuccess(&c.Controller, http.StatusCreated,
		"Núcleo básico de conocimiento registrado", nucleo)
}

// Delete retira lógicamente un núcleo básico SNIES de la solicitud.
// @Title Delete
// @Description Retira un núcleo básico de conocimiento SNIES de una solicitud de cotización
// @Param idSolicitud path int true "Identificador de la solicitud"
// @Param idNucleo path int true "Identificador del registro de núcleo básico en la solicitud"
// @Success 200 {object} models.NucleoBasico
// @Failure 400 identificadores inválidos
// @Failure 404 solicitud o núcleo básico inexistente
// @Failure 409 solicitud no editable
// @Failure 502 error consultando el CRUD
// @router /nucleo_basico/solicitud/:idSolicitud/:idNucleo [delete]
func (c *NucleoBasicoController) Delete() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	nucleoID, ok := leerIDRuta(&c.Controller, ":idNucleo",
		"El identificador del núcleo básico debe ser un entero positivo")
	if !ok {
		return
	}
	if nucleoBasicoServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de núcleos básicos no está configurado", nil)
		return
	}

	nucleo, err := nucleoBasicoServicio.Eliminar(
		c.Ctx.Request.Context(), solicitudID, nucleoID,
	)
	if err != nil {
		responderErrorNucleoBasico(&c.Controller, err)
		return
	}

	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Núcleo básico de conocimiento retirado", nucleo)
}

func responderErrorNucleoBasico(c *beego.Controller, err error) {
	var nucleoErr *services.NucleoBasicoError
	if errors.As(err, &nucleoErr) {
		if nucleoErr.Cause != nil {
			logs.Error("nucleo_basico: status=%d mensaje=%s causa=%v",
				nucleoErr.StatusCode, nucleoErr.Message, nucleoErr.Cause)
		}
		utils.WriteError(c, nucleoErr.StatusCode, nucleoErr.Message, nil)
		return
	}

	var documentoErr *services.DocumentoRequeridoError
	if errors.As(err, &documentoErr) {
		if documentoErr.Cause != nil {
			logs.Error("nucleo_basico: validación de solicitud: %v", documentoErr.Cause)
		}
		utils.WriteError(c, documentoErr.StatusCode, documentoErr.Message, nil)
		return
	}

	logs.Error("nucleo_basico: error inesperado: %v", err)
	utils.WriteError(c, http.StatusInternalServerError,
		"Error interno al procesar los núcleos básicos de conocimiento", nil)
}

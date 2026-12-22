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

type ActividadEconomicaServicio interface {
	Registrar(ctx context.Context, solicitudID int, entrada models.ActividadEconomicaEntrada) (models.ActividadEconomica, error)
	ListarActivos(ctx context.Context, solicitudID int) ([]models.ActividadEconomica, error)
}

var actividadEconomicaServicio ActividadEconomicaServicio

// ConfigurarActividadEconomicaService inyecta el servicio desde main.go.
func ConfigurarActividadEconomicaService(servicio ActividadEconomicaServicio) {
	actividadEconomicaServicio = servicio
}

// ActividadEconomicaController gestiona las actividades económicas de una solicitud.
type ActividadEconomicaController struct {
	beego.Controller
}

// GetAll consulta las actividades económicas activas asociadas a una solicitud.
// @Title GetAll
// @Description Consulta las actividades económicas de una solicitud de cotización
// @Param idSolicitud path int true "Identificador de la solicitud"
// @Success 200 {object} []models.ActividadEconomica
// @Failure 400 identificador inválido
// @Failure 404 solicitud inexistente o inactiva
// @Failure 502 error consultando el CRUD
// @router /actividad_economica/solicitud/:idSolicitud [get]
func (c *ActividadEconomicaController) GetAll() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}

	if actividadEconomicaServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de actividades económicas no está configurado", nil)
		return
	}

	actividades, err := actividadEconomicaServicio.ListarActivos(
		c.Ctx.Request.Context(), solicitudID,
	)
	if err != nil {
		responderErrorActividadEconomica(&c.Controller, err)
		return
	}

	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Actividades económicas consultadas", actividades)
}

// Post registra una actividad económica en la solicitud indicada.
// @Title Post
// @Description Registra una actividad económica CIIU en una solicitud de cotización
// @Param idSolicitud path int true "Identificador de la solicitud"
// @Param body body models.ActividadEconomicaEntrada true "Identificador de la actividad económica"
// @Success 201 {object} models.ActividadEconomica
// @Failure 400 datos inválidos
// @Failure 404 solicitud inexistente
// @Failure 409 solicitud no editable o actividad ya asociada
// @Failure 502 error consultando Parámetros o el CRUD
// @router /actividad_economica/solicitud/:idSolicitud [post]
func (c *ActividadEconomicaController) Post() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}

	var entrada models.ActividadEconomicaEntrada
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}

	if actividadEconomicaServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de actividades económicas no está configurado", nil)
		return
	}

	actividad, err := actividadEconomicaServicio.Registrar(
		c.Ctx.Request.Context(), solicitudID, entrada,
	)
	if err != nil {
		responderErrorActividadEconomica(&c.Controller, err)
		return
	}

	utils.WriteSuccess(&c.Controller, http.StatusCreated,
		"Actividad económica registrada", actividad)
}

// responderErrorActividadEconomica traduce los errores de servicio a respuestas HTTP.
func responderErrorActividadEconomica(c *beego.Controller, err error) {
	var actividadErr *services.ActividadEconomicaError
	if errors.As(err, &actividadErr) {
		if actividadErr.Cause != nil {
			logs.Error("actividad_economica: status=%d mensaje=%s causa=%v",
				actividadErr.StatusCode, actividadErr.Message, actividadErr.Cause)
		}
		utils.WriteError(c, actividadErr.StatusCode, actividadErr.Message, nil)
		return
	}

	var documentoErr *services.DocumentoRequeridoError
	if errors.As(err, &documentoErr) {
		if documentoErr.Cause != nil {
			logs.Error("actividad_economica: validación de solicitud: %v",
				documentoErr.Cause)
		}
		utils.WriteError(c, documentoErr.StatusCode, documentoErr.Message, nil)
		return
	}

	logs.Error("actividad_economica: error inesperado: %v", err)
	utils.WriteError(c, http.StatusInternalServerError,
		"Error interno al procesar las actividades económicas", nil)
}

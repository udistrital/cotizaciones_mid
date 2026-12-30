package controllers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// SolicitudVersionesServicio es lo que el controller necesita de la capa de
// servicios para listar las versiones de una solicitud.
type SolicitudVersionesServicio interface {
	Listar(ctx context.Context, versionID int, terceroID *int) (models.SolicitudVersiones, error)
}

var solicitudVersionesServicio SolicitudVersionesServicio

// ConfigurarSolicitudVersionesService inyecta el service desde main.go.
func ConfigurarSolicitudVersionesService(servicio SolicitudVersionesServicio) {
	solicitudVersionesServicio = servicio
}

// SolicitudVersionesController consulta el historial de versiones de una
// solicitud de cotización.
type SolicitudVersionesController struct {
	beego.Controller
}

// GetAll lista todas las versiones activas de la solicitud a la que
// pertenece la versión de la ruta.
// @Title GetAll
// @Description Lista las versiones activas de una solicitud de cotización a partir de una versión vigente o histórica
// @Param idVersion path int true "Id de cualquier versión activa de la solicitud"
// @Param terceroId query int false "Id del tercero de la sesión para validar visibilidad (creador u ordenador del gasto)"
// @Success 200 {object} models.SolicitudVersiones
// @Failure 400 identificador o tercero inválido
// @Failure 401 Parámetros rechazó el token
// @Failure 403 sin permiso para consultar Parámetros o la solicitud
// @Failure 404 la versión de la solicitud no existe
// @Failure 500 servicio no configurado
// @Failure 502 cotizaciones_crud o Parámetros no respondieron correctamente
// @router /solicitud/versiones/:idVersion [get]
func (c *SolicitudVersionesController) GetAll() {
	versionID, ok := leerIDRuta(&c.Controller, ":idVersion",
		"El identificador de la versión de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	var terceroID *int
	if valor := strings.TrimSpace(c.GetString("terceroId")); valor != "" {
		tercero, err := strconv.Atoi(valor)
		if err != nil || tercero <= 0 {
			utils.WriteError(&c.Controller, http.StatusBadRequest,
				"El parámetro terceroId debe ser un entero positivo", nil)
			return
		}
		terceroID = &tercero
	}
	if solicitudVersionesServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de versiones de la solicitud no está configurado", nil)
		return
	}

	resultado, err := solicitudVersionesServicio.Listar(
		c.Ctx.Request.Context(), versionID, terceroID)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Versiones de la solicitud consultadas", resultado)
}

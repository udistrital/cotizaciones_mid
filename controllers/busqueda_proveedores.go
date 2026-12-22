package controllers

import (
	"context"
	"net/http"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

type BusquedaProveedoresServicio interface {
	Buscar(ctx context.Context, solicitudID int) ([]models.ProveedorCoincidente, error)
}

var busquedaProveedoresServicio BusquedaProveedoresServicio

// ConfigurarBusquedaProveedoresService inyecta el servicio desde main.go.
func ConfigurarBusquedaProveedoresService(servicio BusquedaProveedoresServicio) {
	busquedaProveedoresServicio = servicio
}

// BusquedaProveedoresController consulta proveedores por actividades económicas.
type BusquedaProveedoresController struct {
	beego.Controller
}

// GetAll consulta proveedores activos que coinciden con al menos una actividad
// económica asociada a la solicitud.
// @Title GetAll
// @Description Busca proveedores activos por actividades económicas de una solicitud
// @Param idSolicitud path int true "Identificador de la solicitud"
// @Success 200 {object} []models.ProveedorCoincidente
// @Failure 400 identificador inválido
// @Failure 404 solicitud inexistente o inactiva
// @Failure 502 error consultando los CRUD
// @router /proveedores/actividad_economica/solicitud/:idSolicitud [get]
func (c *BusquedaProveedoresController) GetAll() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}

	if busquedaProveedoresServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de búsqueda de proveedores no está configurado", nil)
		return
	}

	proveedores, err := busquedaProveedoresServicio.Buscar(
		c.Ctx.Request.Context(), solicitudID,
	)
	if err != nil {
		responderErrorActividadEconomica(&c.Controller, err)
		return
	}

	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Proveedores coincidentes consultados", proveedores)
}

// GetArchivo genera un Excel con los proveedores coincidentes de la solicitud.
// @Title GetArchivo
// @Description Genera un archivo XLSX codificado en Base64 con los proveedores coincidentes
// @Param idSolicitud path int true "Identificador de la solicitud"
// @Success 200 {object} models.ArchivoBase64
// @Failure 400 identificador inválido
// @Failure 404 solicitud inexistente o inactiva
// @Failure 502 error consultando los CRUD
// @router /proveedores/actividad_economica/solicitud/:idSolicitud/archivo [get]
func (c *BusquedaProveedoresController) GetArchivo() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}

	if busquedaProveedoresServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de búsqueda de proveedores no está configurado", nil)
		return
	}

	proveedores, err := busquedaProveedoresServicio.Buscar(
		c.Ctx.Request.Context(), solicitudID,
	)
	if err != nil {
		responderErrorActividadEconomica(&c.Controller, err)
		return
	}

	archivo, err := services.GenerarArchivoProveedores(solicitudID, proveedores)
	if err != nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"No fue posible generar el archivo de proveedores", nil)
		return
	}

	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Archivo de proveedores generado correctamente", archivo)
}

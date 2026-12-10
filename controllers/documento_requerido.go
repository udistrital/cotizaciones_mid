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

// DocumentoRequeridoServicio es lo que el controller necesita de la capa de
// servicios. Es una interfaz para poder probar el controller con un fake.
type DocumentoRequeridoServicio interface {
	Registrar(ctx context.Context, solicitudID int, entrada models.DocumentoRequeridoEntrada) (models.DocumentoRequerido, error)
	Actualizar(ctx context.Context, solicitudID, documentoID int, entrada models.DocumentoRequeridoEntrada) (models.DocumentoRequerido, error)
	Eliminar(ctx context.Context, solicitudID, documentoID int) (models.DocumentoRequerido, error)
	ListarActivos(ctx context.Context, solicitudID int) ([]models.DocumentoRequerido, error)
}

var documentoRequeridoServicio DocumentoRequeridoServicio

// ConfigurarDocumentoRequeridoService inyecta el service desde main.go.
func ConfigurarDocumentoRequeridoService(servicio DocumentoRequeridoServicio) {
	documentoRequeridoServicio = servicio
}

// DocumentoRequeridoController gestiona los documentos requeridos de una
// solicitud de cotización.
type DocumentoRequeridoController struct {
	beego.Controller
}

// GetAll lista los documentos requeridos activos de la solicitud de la ruta.
// @Title GetAll
// @Description Lista los documentos requeridos activos de una solicitud de cotización
// @Param	idSolicitud	path	int	true	"Id de la solicitud de cotización (mst_solicitud_cotizacion.id, no el de la versión)"
// @Success 200 {object} []models.DocumentoRequerido
// @Failure 400 identificador inválido
// @Failure 404 la solicitud no existe o está inactiva
// @Failure 502 el CRUD de cotizaciones no respondió correctamente
// @router /documento/solicitud/:idSolicitud [get]
func (c *DocumentoRequeridoController) GetAll() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	if documentoRequeridoServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de documentos requeridos no está configurado", nil)
		return
	}

	documentos, err := documentoRequeridoServicio.ListarActivos(c.Ctx.Request.Context(), solicitudID)
	if err != nil {
		responderErrorDocumento(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, "Documentos requeridos consultados", documentos)
}

// Post registra un documento requerido en la solicitud de la ruta.
// @Title Post
// @Description Registra un documento requerido de una solicitud de cotización
// @Param	idSolicitud	path	int									true	"Id de la solicitud de cotización (mst_solicitud_cotizacion.id, no el de la versión)"
// @Param	body	body	models.DocumentoRequeridoEntrada	true	"TipoDocumentoId, Descripcion y Obligatorio"
// @Success 201 {object} models.DocumentoRequerido
// @Failure 400 datos inválidos
// @Failure 401 Parámetros rechazó el token (falta o venció el Authorization)
// @Failure 403 el token no tiene permiso para consultar Parámetros
// @Failure 404 la solicitud no existe o está inactiva
// @Failure 409 la solicitud no está en estado Borrador o no tiene una versión vigente
// @Failure 502 el CRUD de cotizaciones o Parámetros no respondió correctamente
// @router /documento/solicitud/:idSolicitud [post]
func (c *DocumentoRequeridoController) Post() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	var entrada models.DocumentoRequeridoEntrada
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if documentoRequeridoServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de documentos requeridos no está configurado", nil)
		return
	}

	documento, err := documentoRequeridoServicio.Registrar(c.Ctx.Request.Context(), solicitudID, entrada)
	if err != nil {
		responderErrorDocumento(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusCreated, "Documento requerido registrado", documento)
}

// Put actualiza un documento requerido de la solicitud de la ruta. Se deben
// enviar los tres campos editables.
// @Title Put
// @Description Actualiza un documento requerido de una solicitud de cotización
// @Param	idSolicitud	path	int									true	"Id de la solicitud de cotización (mst_solicitud_cotizacion.id, no el de la versión)"
// @Param	idDocumento	path	int									true	"Id del documento requerido"
// @Param	body		body	models.DocumentoRequeridoEntrada	true	"TipoDocumentoId, Descripcion y Obligatorio"
// @Success 200 {object} models.DocumentoRequerido
// @Failure 400 datos inválidos
// @Failure 401 Parámetros rechazó el token (falta o venció el Authorization)
// @Failure 403 el token no tiene permiso para consultar Parámetros
// @Failure 404 la solicitud o el documento no existen
// @Failure 409 la solicitud no está en estado Borrador o no tiene una versión vigente
// @Failure 502 el CRUD de cotizaciones o Parámetros no respondió correctamente
// @router /documento/solicitud/:idSolicitud/:idDocumento [put]
func (c *DocumentoRequeridoController) Put() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	documentoID, ok := leerIDRuta(&c.Controller, ":idDocumento",
		"El identificador del documento requerido debe ser un entero positivo")
	if !ok {
		return
	}
	var entrada models.DocumentoRequeridoEntrada
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if documentoRequeridoServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de documentos requeridos no está configurado", nil)
		return
	}

	documento, err := documentoRequeridoServicio.Actualizar(
		c.Ctx.Request.Context(), solicitudID, documentoID, entrada)
	if err != nil {
		responderErrorDocumento(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, "Documento requerido actualizado", documento)
}

// Delete hace la eliminación lógica de un documento requerido de la solicitud
// de la ruta. No recibe cuerpo. Responde el documento eliminado (Activo=false).
// @Title Delete
// @Description Elimina lógicamente un documento requerido de una solicitud de cotización
// @Param	idSolicitud	path	int	true	"Id de la solicitud de cotización (mst_solicitud_cotizacion.id, no el de la versión)"
// @Param	idDocumento	path	int	true	"Id del documento requerido"
// @Success 200 {object} models.DocumentoRequerido
// @Failure 400 identificadores inválidos
// @Failure 401 Parámetros rechazó el token (falta o venció el Authorization)
// @Failure 403 el token no tiene permiso para consultar Parámetros
// @Failure 404 la solicitud o el documento no existen
// @Failure 409 la solicitud no está en estado Borrador o no tiene una versión vigente
// @Failure 502 el CRUD de cotizaciones o Parámetros no respondió correctamente
// @router /documento/solicitud/:idSolicitud/:idDocumento [delete]
func (c *DocumentoRequeridoController) Delete() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	documentoID, ok := leerIDRuta(&c.Controller, ":idDocumento",
		"El identificador del documento requerido debe ser un entero positivo")
	if !ok {
		return
	}
	if documentoRequeridoServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de documentos requeridos no está configurado", nil)
		return
	}

	documento, err := documentoRequeridoServicio.Eliminar(c.Ctx.Request.Context(), solicitudID, documentoID)
	if err != nil {
		responderErrorDocumento(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, "Documento requerido eliminado", documento)
}

// responderErrorDocumento traduce el error del service a la respuesta HTTP.
// La causa técnica solo se registra en el log.
func responderErrorDocumento(c *beego.Controller, err error) {
	var docErr *services.DocumentoRequeridoError
	if !errors.As(err, &docErr) {
		logs.Error("documento_requerido: error inesperado: %v", err)
		utils.WriteError(c, http.StatusInternalServerError,
			"Error interno al procesar el documento requerido", nil)
		return
	}
	if docErr.Cause != nil {
		logs.Error("documento_requerido: status=%d mensaje=%s causa=%v",
			docErr.StatusCode, docErr.Message, docErr.Cause)
	}
	utils.WriteError(c, docErr.StatusCode, docErr.Message, nil)
}

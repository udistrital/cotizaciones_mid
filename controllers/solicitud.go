package controllers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// SolicitudServicio es lo que el controller necesita de la capa de servicios.
// Es una interfaz para poder probar el controller con un fake.
type SolicitudServicio interface {
	Crear(ctx context.Context, entrada models.SolicitudCreacion) (services.SolicitudResultado, error)
	Actualizar(ctx context.Context, id int, cuerpo []byte) (services.SolicitudResultado, error)
	Obtener(ctx context.Context, id int) (services.SolicitudResultado, error)
	ObtenerPorNumero(ctx context.Context, numero string) (int, error)
}

var solicitudServicio SolicitudServicio

// ConfigurarSolicitudService inyecta el service desde main.go.
func ConfigurarSolicitudService(servicio SolicitudServicio) {
	solicitudServicio = servicio
}

// SolicitudController gestiona el registro, la actualización y la consulta de
// solicitudes de cotización.
type SolicitudController struct {
	beego.Controller
}

// URLMapping registra los métodos del controlador para NSInclude.
func (c *SolicitudController) URLMapping() {
	c.Mapping("Post", c.Post)
	c.Mapping("Put", c.Put)
	c.Mapping("GetOne", c.GetOne)
	c.Mapping("GetIdByNumeroSolicitud", c.GetIdByNumeroSolicitud)
}

// Post registra la solicitud base del paso 1 en estado Borrador.
// @Title Post
// @Description Registra la solicitud base de cotización en estado Borrador
// @Param body body models.SolicitudCreacion true "datos de la necesidad (paso 1)"
// @Success 201 {object} models.SolicitudData
// @Success 206 {object} models.SolicitudData
// @Failure 400 petición inválida
// @Failure 401 Parámetros rechazó el token
// @Failure 403 sin permiso para consultar Parámetros
// @Failure 500 configuración incompleta
// @Failure 502 cotizaciones_crud no disponible
// @router /solicitud [post]
func (c *SolicitudController) Post() {
	var entrada models.SolicitudCreacion
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if solicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de solicitudes no está configurado", nil)
		return
	}

	resultado, err := solicitudServicio.Crear(c.Ctx.Request.Context(), entrada)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	responderResultadoSolicitud(&c.Controller, resultado, http.StatusCreated,
		"Solicitud de cotización registrada en Borrador")
}

// Put actualiza parcialmente la versión vigente: corrige el paso 1 o completa
// el paso 2 sobre la misma solicitud.
// @Title Put
// @Description Actualiza parcialmente la versión vigente de la solicitud de cotización
// @Param id path int true "Id de la versión de la solicitud de cotización"
// @Param body body models.SolicitudActualizacion true "campos editables del paso 1 y del paso 2"
// @Success 200 {object} models.SolicitudData
// @Success 206 {object} models.SolicitudData
// @Failure 400 petición inválida
// @Failure 401 Parámetros rechazó el token
// @Failure 403 sin permiso para consultar Parámetros
// @Failure 404 la versión de la solicitud no existe
// @Failure 409 la versión no está en Borrador o cambió durante la actualización
// @Failure 500 configuración incompleta
// @Failure 502 cotizaciones_crud no disponible
// @router /solicitud/:id [put]
func (c *SolicitudController) Put() {
	id, ok := leerIDRuta(&c.Controller, ":id",
		"El identificador de la versión de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	cuerpo, ok := leerCuerpo(&c.Controller)
	if !ok {
		return
	}
	if solicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de solicitudes no está configurado", nil)
		return
	}

	resultado, err := solicitudServicio.Actualizar(c.Ctx.Request.Context(), id, cuerpo)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	responderResultadoSolicitud(&c.Controller, resultado, http.StatusOK,
		"Solicitud de cotización actualizada")
}

// GetOne devuelve una versión activa de la solicitud.
// @Title Get One
// @Description Consulta una versión activa de una solicitud de cotización, sea o no la vigente. Data.MaxDetSolicitudCotizacionId es el mayor DetSolicitudCotizacionId de sus ítems, o 0 si no tiene
// @Param id path int true "Id de la versión de la solicitud de cotización"
// @Success 200 {object} models.SolicitudData
// @Failure 400 identificador inválido
// @Failure 401 Parámetros rechazó el token
// @Failure 403 sin permiso para consultar Parámetros
// @Failure 404 la versión de la solicitud no existe
// @Failure 500 configuración incompleta
// @Failure 502 cotizaciones_crud no disponible
// @router /solicitud/:id [get]
func (c *SolicitudController) GetOne() {
	id, ok := leerIDRuta(&c.Controller, ":id",
		"El identificador de la versión de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	if solicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de solicitudes no está configurado", nil)
		return
	}

	resultado, err := solicitudServicio.Obtener(c.Ctx.Request.Context(), id)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	responderResultadoSolicitud(&c.Controller, resultado, http.StatusOK,
		"Solicitud de cotización consultada")
}

// GetIdByNumeroSolicitud resuelve el Id raíz de una solicitud a partir
// de su número visible.
// @Title Resolver ID por número de solicitud
// @Description Obtiene el identificador raíz de una solicitud vigente a partir de su número
// @Param numeroSolicitud path string true "Número de solicitud"
// @Success 200 {object} map[string]int
// @Failure 400 número de solicitud inválido
// @Failure 404 solicitud no encontrada
// @Failure 409 varias solicitudes vigentes con el mismo número
// @Failure 500 servicio no configurado
// @Failure 502 error al consultar cotizaciones_crud
// @router /solicitud/id/:numeroSolicitud [get]
func (c *SolicitudController) GetIdByNumeroSolicitud() {
	numero := strings.TrimSpace(c.Ctx.Input.Param(":numeroSolicitud"))
	if numero == "" {
		utils.WriteError(&c.Controller, http.StatusBadRequest,
			"El número de solicitud es obligatorio", nil)
		return
	}
	if solicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de solicitudes no está configurado", nil)
		return
	}

	id, err := solicitudServicio.ObtenerPorNumero(
		c.Ctx.Request.Context(), numero,
	)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}

	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Solicitud consultada correctamente",
		map[string]int{"SolicitudId": id})
}

// responderResultadoSolicitud escribe el envelope estándar. Un resultado
// parcial se publica con 206 y los avisos en MetaData.Errors.
func responderResultadoSolicitud(
	c *beego.Controller,
	resultado services.SolicitudResultado,
	status int,
	mensaje string,
) {
	if resultado.Parcial {
		utils.WritePartial(c, "Registro parcial de la solicitud de cotización",
			resultado.Data, resultado.Avisos)
		return
	}
	utils.WriteSuccess(c, status, mensaje, resultado.Data)
}

// responderErrorSolicitud traduce el error del service a la respuesta HTTP.
// La causa técnica solo se registra en el log.
func responderErrorSolicitud(c *beego.Controller, err error) {
	var solicitudErr *services.SolicitudError
	if !errors.As(err, &solicitudErr) {
		logs.Error("solicitud: error inesperado: %v", err)
		utils.WriteError(c, http.StatusInternalServerError,
			"Error interno al procesar la solicitud de cotización", nil)
		return
	}
	if solicitudErr.Cause != nil {
		logs.Error("solicitud: status=%d mensaje=%s causa=%v",
			solicitudErr.StatusCode, solicitudErr.Message, solicitudErr.Cause)
	}
	utils.WriteError(c, solicitudErr.StatusCode, solicitudErr.Message, nil)
}

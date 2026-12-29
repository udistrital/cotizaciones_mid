package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

type DocumentoOfertaProveedorServicio interface {
	Listar(
		ctx context.Context,
		solicitudID, proveedorID, cotizacionID int,
	) ([]models.DocumentoOfertaProveedor, error)
	Contenido(
		ctx context.Context,
		solicitudID, proveedorID, cotizacionID, documentoCotizacionID int,
	) (models.ArchivoOfertaProveedor, error)
}

type cargadorDocumentoOfertaProveedor interface {
	Cargar(
		ctx context.Context,
		solicitudID, proveedorID, cotizacionID int,
		entrada models.DocumentoOfertaProveedorEntrada,
	) (models.DocumentoOfertaProveedor, error)
}

var documentoOfertaProveedorServicio DocumentoOfertaProveedorServicio

func ConfigurarDocumentoOfertaProveedorService(servicio DocumentoOfertaProveedorServicio) {
	documentoOfertaProveedorServicio = servicio
}

// DocumentoOfertaProveedorController expone lecturas de documentos y valida
// las cargas de la oferta para el proveedor autenticado.
type DocumentoOfertaProveedorController struct {
	beego.Controller
}

// GetAll lista los documentos de una oferta que pertenece al proveedor autenticado.
// @Title GetAll
// @Description Lista los documentos activos de una oferta propia. No autoriza modificaciones.
// @Param idSolicitud path int true "Id de mst_solicitud_cotizacion"
// @Param idProveedor path int true "Id del proveedor asociado a la sesión"
// @Param idCotizacion path int true "Id persistido de mst_cotizacion"
// @Success 200 {array} models.DocumentoOfertaProveedor
// @Failure 400 identificador inválido
// @Failure 401 sin sesión o token rechazado
// @Failure 403 el usuario no es el proveedor de la oferta
// @Failure 404 la solicitud, invitación u oferta no existe
// @Failure 502 el CRUD o Gestor Documental no respondió correctamente
// @router /solicitud/oferta/documentos/:idSolicitud/:idProveedor/:idCotizacion [get]
func (c *DocumentoOfertaProveedorController) GetAll() {
	solicitudID, proveedorID, cotizacionID, ok := c.leerIdentificadoresOferta()
	if !ok {
		return
	}
	if !c.servicioDisponible() {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de documentos de la oferta no está configurado", nil)
		return
	}
	documentos, err := documentoOfertaProveedorServicio.Listar(
		c.Ctx.Request.Context(), solicitudID, proveedorID, cotizacionID)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, "Documentos de la oferta consultados", documentos)
}

// Post carga un documento autorizado de la oferta del proveedor.
// @Failure 403 el estado de la solicitud o el plazo no permite recibir documentos
// @Failure 404 el requisito no existe, está inactivo o no pertenece a la solicitud
// @Failure 422 la clasificación del requisito no corresponde a su obligatoriedad
// @Failure 502 falló una dependencia o una operación documental externa
// @Failure 503 no es posible verificar el estado o el plazo de la solicitud
// @router /solicitud/oferta/documentos/:idSolicitud/:idProveedor/:idCotizacion [post]
func (c *DocumentoOfertaProveedorController) Post() {
	solicitudID, proveedorID, cotizacionID, ok := c.leerIdentificadoresOferta()
	if !ok {
		return
	}
	cuerpo, ok := leerCuerpoConLimite(
		&c.Controller,
		maxCuerpoCargaOferta,
		"El cuerpo de la carga documental supera el límite permitido",
		"El cuerpo de la carga documental es obligatorio",
	)
	if !ok {
		return
	}
	var entrada models.DocumentoOfertaProveedorEntrada
	decodificador := json.NewDecoder(bytes.NewReader(cuerpo))
	decodificador.DisallowUnknownFields()
	if err := decodificador.Decode(&entrada); err != nil {
		utils.WriteError(&c.Controller, http.StatusBadRequest,
			"La petición documental no es válida", nil)
		return
	}
	var extra any
	if err := decodificador.Decode(&extra); err != io.EOF {
		utils.WriteError(&c.Controller, http.StatusBadRequest,
			"La petición debe contener un único objeto JSON", nil)
		return
	}
	if !c.servicioDisponible() {
		return
	}
	cargador, ok := documentoOfertaProveedorServicio.(cargadorDocumentoOfertaProveedor)
	if !ok {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"La carga documental de la oferta no está configurada", nil)
		return
	}
	documento, err := cargador.Cargar(
		c.Ctx.Request.Context(), solicitudID, proveedorID, cotizacionID, entrada)
	if err != nil {
		var ofertaErr *services.DocumentoOfertaProveedorError
		if errors.As(err, &ofertaErr) && ofertaErr.ResultadoParcial {
			utils.WriteError(&c.Controller,
				ofertaErr.StatusCode,
				ofertaErr.Message,
				models.ResultadoParcialDocumentoOferta{
					ResultadoParcial: true,
					Etapa:            models.EtapaDocumentoOferta(ofertaErr.Etapa),
					EstadoGestor:     models.EstadoDocumentoOferta(ofertaErr.EstadoGestor),
					EstadoReferencia: models.EstadoDocumentoOferta(ofertaErr.EstadoReferencia),
					EstadoAsociacion: models.EstadoDocumentoOferta(ofertaErr.EstadoAsociacion),
					DocumentoId:      ofertaErr.DocumentoId,
				})
			return
		}
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusCreated,
		"Documento asociado a la oferta", documento)
}

// GetContent descarga un archivo a partir de su asociación con la oferta.
// @Title GetContent
// @Description Descarga un documento activo de la oferta del proveedor autenticado.
// @Param idSolicitud path int true "Id de mst_solicitud_cotizacion"
// @Param idProveedor path int true "Id del proveedor asociado a la sesión"
// @Param idCotizacion path int true "Id persistido de mst_cotizacion"
// @Param idDocumentoCotizacion path int true "Id de documento_cotizacion"
// @Success 200 {object} models.ArchivoOfertaProveedor
// @Failure 400 identificador inválido
// @Failure 401 sin sesión o token rechazado
// @Failure 403 el usuario no es el proveedor de la oferta
// @Failure 404 la asociación no existe o no está activa
// @Failure 502 el CRUD o Gestor Documental no respondió correctamente
// @router /solicitud/oferta/documentos/contenido/:idSolicitud/:idProveedor/:idCotizacion/:idDocumentoCotizacion [get]
func (c *DocumentoOfertaProveedorController) GetContent() {
	solicitudID, proveedorID, cotizacionID, ok := c.leerIdentificadoresOferta()
	if !ok {
		return
	}
	documentoCotizacionID, ok := leerIDRuta(
		&c.Controller, ":idDocumentoCotizacion", "El identificador del documento de la cotización debe ser un entero positivo")
	if !ok {
		return
	}
	if !c.servicioDisponible() {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de documentos de la oferta no está configurado", nil)
		return
	}
	archivo, err := documentoOfertaProveedorServicio.Contenido(
		c.Ctx.Request.Context(), solicitudID, proveedorID, cotizacionID, documentoCotizacionID)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK, "Documento de la oferta consultado", archivo)
}

func (c *DocumentoOfertaProveedorController) leerIdentificadoresOferta() (int, int, int, bool) {
	solicitudID, ok := leerIDRuta(
		&c.Controller, ":idSolicitud", "El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return 0, 0, 0, false
	}
	proveedorID, ok := leerIDRuta(
		&c.Controller, ":idProveedor", "El identificador del proveedor debe ser un entero positivo")
	if !ok {
		return 0, 0, 0, false
	}
	cotizacionID, ok := leerIDRuta(
		&c.Controller, ":idCotizacion", "El identificador de la cotización debe ser un entero positivo")
	if !ok {
		return 0, 0, 0, false
	}
	return solicitudID, proveedorID, cotizacionID, true
}

func (c *DocumentoOfertaProveedorController) servicioDisponible() bool {
	return documentoOfertaProveedorServicio != nil
}

package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

const maxCuerpoCargaInformativa = 8 * 1024 * 1024
const encabezadoOperacionDocumental = "X-Operacion-Id"

// DocumentoInformativoServicio es la interfaz usada por el controller.
type DocumentoInformativoServicio interface {
	Listar(ctx context.Context, solicitudID, tipoDocumentoID int) ([]models.DocumentoInformativo, error)
	Cargar(ctx context.Context, solicitudID, tipoDocumentoID int, entrada models.DocumentoInformativoEntrada) (models.DocumentoInformativo, error)
	Contenido(ctx context.Context, solicitudID, documentoID, tipoDocumentoID int) (models.ArchivoInformativo, error)
	Retirar(ctx context.Context, solicitudID, documentoID, tipoDocumentoID int) error
}

var documentoInformativoServicio DocumentoInformativoServicio

// ConfigurarDocumentoInformativoService inyecta el servicio documental.
func ConfigurarDocumentoInformativoService(servicio DocumentoInformativoServicio) {
	documentoInformativoServicio = servicio
}

// LimitarCuerpoCargaDocumentoInformativo acota el cuerpo antes de que Beego lo
// copie en memoria para el endpoint de carga.
func LimitarCuerpoCargaDocumentoInformativo(ctx *beecontext.Context) {
	if ctx.Request == nil || ctx.Request.Method != http.MethodPost ||
		!strings.HasPrefix(ctx.Request.URL.Path, "/v1/solicitudes/documentos/") ||
		ctx.Request.Body == nil {
		return
	}
	ctx.Request.Body = http.MaxBytesReader(
		ctx.ResponseWriter,
		ctx.Request.Body,
		maxCuerpoCargaInformativa+1,
	)
}

// DocumentoInformativoController gestiona los archivos informativos del solicitante.
type DocumentoInformativoController struct {
	beego.Controller
}

func (c *DocumentoInformativoController) GetAll() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	tipoDocumentoID, ok := leerTipoDocumentoInformativo(&c.Controller)
	if !ok {
		return
	}
	if !c.servicioDisponible() {
		return
	}
	documentos, err := documentoInformativoServicio.Listar(
		c.Ctx.Request.Context(), solicitudID, tipoDocumentoID)
	if err != nil {
		responderErrorDocumentoInformativo(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Documentos informativos consultados", documentos)
}

func (c *DocumentoInformativoController) Post() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	operacionID, ok := leerOperacionDocumental(&c.Controller)
	if !ok {
		return
	}
	c.Ctx.Output.Header(encabezadoOperacionDocumental, operacionID)
	logs.Info("documento_operacion operacion_id=%s solicitud_id=%d etapa=solicitud estado=recibida", operacionID, solicitudID)
	defer func() {
		logs.Info("documento_operacion operacion_id=%s solicitud_id=%d etapa=respuesta status=%d",
			operacionID, solicitudID, c.Ctx.ResponseWriter.Status)
	}()
	tipoDocumentoID, ok := leerTipoDocumentoInformativo(&c.Controller)
	if !ok {
		return
	}
	cuerpo, ok := leerCuerpoCargaInformativa(&c.Controller)
	if !ok {
		return
	}
	var entrada models.DocumentoInformativoEntrada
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
	entrada.OperacionID = operacionID
	if !c.servicioDisponible() {
		return
	}
	documento, err := documentoInformativoServicio.Cargar(
		c.Ctx.Request.Context(), solicitudID, tipoDocumentoID, entrada)
	if err != nil {
		responderErrorDocumentoInformativo(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusCreated,
		"Documento informativo asociado a la solicitud", documento)
}

func leerOperacionDocumental(c *beego.Controller) (string, bool) {
	valores := c.Ctx.Request.Header.Values(encabezadoOperacionDocumental)
	if len(valores) == 0 {
		id, err := utils.NuevoIDOperacionDocumental()
		if err != nil {
			logs.Error("documento_operacion: no se pudo generar identificador: %v", err)
			utils.WriteError(c, http.StatusInternalServerError,
				"No fue posible identificar la operación documental", nil)
			return "", false
		}
		return id, true
	}
	if len(valores) != 1 || !utils.EsIDOperacionDocumental(valores[0]) {
		utils.WriteError(c, http.StatusBadRequest,
			"El identificador de operación documental debe ser un UUID v4 válido", nil)
		return "", false
	}
	return valores[0], true
}

func (c *DocumentoInformativoController) GetContent() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	documentoID, ok := leerIDRuta(&c.Controller, ":idDocumento",
		"El identificador del documento debe ser un entero positivo")
	if !ok {
		return
	}
	tipoDocumentoID, ok := leerTipoDocumentoInformativo(&c.Controller)
	if !ok {
		return
	}
	if !c.servicioDisponible() {
		return
	}
	archivo, err := documentoInformativoServicio.Contenido(
		c.Ctx.Request.Context(), solicitudID, documentoID, tipoDocumentoID)
	if err != nil {
		responderErrorDocumentoInformativo(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Contenido del documento informativo consultado", archivo)
}

func (c *DocumentoInformativoController) Delete() {
	solicitudID, ok := leerIDRuta(&c.Controller, ":idSolicitud",
		"El identificador de la solicitud debe ser un entero positivo")
	if !ok {
		return
	}
	documentoID, ok := leerIDRuta(&c.Controller, ":idDocumento",
		"El identificador del documento debe ser un entero positivo")
	if !ok {
		return
	}
	tipoDocumentoID, ok := leerTipoDocumentoInformativo(&c.Controller)
	if !ok {
		return
	}
	if !c.servicioDisponible() {
		return
	}
	if err := documentoInformativoServicio.Retirar(
		c.Ctx.Request.Context(), solicitudID, documentoID, tipoDocumentoID); err != nil {
		responderErrorDocumentoInformativo(&c.Controller, err)
		return
	}
	utils.WriteSuccess(&c.Controller, http.StatusOK,
		"Asociación del documento informativo retirada", nil)
}

func leerTipoDocumentoInformativo(c *beego.Controller) (int, bool) {
	valor := strings.TrimSpace(c.GetString("tipoDocumentoId"))
	id, err := strconv.Atoi(valor)
	if err != nil || id <= 0 {
		utils.WriteError(c, http.StatusBadRequest,
			"El identificador del tipo documental debe ser un entero positivo", nil)
		return 0, false
	}
	return id, true
}

func (c *DocumentoInformativoController) servicioDisponible() bool {
	if documentoInformativoServicio != nil {
		return true
	}
	utils.WriteError(&c.Controller, http.StatusInternalServerError,
		"El servicio de documentos informativos no está configurado", nil)
	return false
}

func leerCuerpoCargaInformativa(c *beego.Controller) ([]byte, bool) {
	contentType := strings.TrimSpace(c.Ctx.Input.Header("Content-Type"))
	if contentType != "" && !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		utils.WriteError(c, http.StatusBadRequest,
			"El Content-Type debe ser application/json", nil)
		return nil, false
	}
	cuerpo := c.Ctx.Input.RequestBody
	if len(cuerpo) == 0 && c.Ctx.Request.Body != nil {
		cuerpo, _ = io.ReadAll(io.LimitReader(c.Ctx.Request.Body, maxCuerpoCargaInformativa+1))
	}
	if len(cuerpo) > maxCuerpoCargaInformativa {
		utils.WriteError(c, http.StatusBadRequest,
			"El cuerpo de la carga documental supera el límite permitido", nil)
		return nil, false
	}
	if len(cuerpo) == 0 {
		utils.WriteError(c, http.StatusBadRequest,
			"El cuerpo de la carga documental es obligatorio", nil)
		return nil, false
	}
	return cuerpo, true
}

func responderErrorDocumentoInformativo(c *beego.Controller, err error) {
	var documentoErr *services.DocumentoInformativoError
	if !errors.As(err, &documentoErr) {
		utils.AbortWithError(c, http.StatusInternalServerError,
			"Error interno al procesar el documento informativo", err)
		return
	}
	data := any(nil)
	if documentoErr.ResultadoParcial {
		data = map[string]any{
			"ResultadoParcial": true,
			"Etapa":            documentoErr.Etapa,
			"EstadoGestor":     documentoErr.EstadoGestor,
			"EstadoReferencia": documentoErr.EstadoReferencia,
			"EstadoAsociacion": documentoErr.EstadoAsociacion,
		}
	}
	if documentoErr.Cause != nil {
		logs.Error("documento_informativo: operacion_id=%s status=%d etapa=%s mensaje=%s causa=%v",
			c.Ctx.ResponseWriter.Header().Get(encabezadoOperacionDocumental),
			documentoErr.StatusCode, documentoErr.Etapa,
			documentoErr.Message, documentoErr.Cause)
	}
	utils.WriteError(c, documentoErr.StatusCode, documentoErr.Message, data)
}

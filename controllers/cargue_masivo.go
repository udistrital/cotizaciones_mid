package controllers

import (
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/udistrital/cotizaciones_mid/utils"
)

// Mensajes públicos del cargue masivo. No revelan host, puerto ni URL.
const (
	msgArchivoAusente     = "base64data es obligatorio"
	msgArchivoNoBase64    = "base64data no es base64 válido"
	msgEnlaceAusente      = "enlace_plantilla es obligatorio"
	msgUsuarioCargue      = "UsuarioCreacionId debe ser un entero positivo"
	msgCargueCreado       = "Ítems cargados desde la plantilla"
	msgCargueConRechazos  = "Cargue procesado con filas rechazadas"
	msgCargueSinRegistrar = "El cargue se procesó, pero su resultado no quedó registrado. Revise el resumen en Data"
)

// cuerpoCargueMasivo es el cuerpo de POST /v1/solicitud/detalle/cargue-masivo/{id}.
// Los punteros distinguen un campo ausente de uno vacío o cero.
type cuerpoCargueMasivo struct {
	Base64Data        *string `json:"base64data"`
	EnlacePlantilla   *string `json:"enlace_plantilla"`
	UsuarioCreacionId *int    `json:"UsuarioCreacionId"`
}

// CargueMasivo crea los ítems de una versión en Borrador a partir de una plantilla
// en base64, y registra el resultado en cargue_masivo.
// @Title CargueMasivo
// @Description Carga un lote de ítems desde la plantilla en la versión de la solicitud en Borrador
// @Param id path int true "Id de la versión de la solicitud de cotización"
// @Param body body cuerpoCargueMasivo true "archivo en base64, enlace de la plantilla y usuario"
// @Success 201 los ítems se crearon y el resultado quedó registrado
// @Success 206 el lote se procesó con filas rechazadas, y el resultado quedó registrado. Erróneos tiene una entrada por cada error, con Columna (letra de la columna en el archivo, "" en un motivo de lote) y Valor (texto de la celda, o null si no se muestra)
// @Failure 400 el identificador, el archivo, el enlace o el usuario no cumplen, o la plantilla no se puede leer
// @Failure 404 la versión o su solicitud no existen o están inactivas
// @Failure 409 la versión no está en Borrador
// @Failure 502 Parámetros o cotizaciones_crud no disponibles, o el resultado no quedó registrado
// @router /solicitud/detalle/cargue-masivo/:id [post]
func (c *DetalleSolicitudController) CargueMasivo() {
	id, ok := leerIDRuta(&c.Controller, ":id", msgIDVersionInvalido)
	if !ok {
		return
	}
	var entrada cuerpoCargueMasivo
	if !decodificarCuerpo(&c.Controller, &entrada) {
		return
	}
	if entrada.Base64Data == nil || strings.TrimSpace(*entrada.Base64Data) == "" {
		utils.WriteError(&c.Controller, http.StatusBadRequest, msgArchivoAusente, nil)
		return
	}
	contenido, err := base64.StdEncoding.DecodeString(*entrada.Base64Data)
	if err != nil {
		utils.WriteError(&c.Controller, http.StatusBadRequest, msgArchivoNoBase64, nil)
		return
	}
	if entrada.EnlacePlantilla == nil || strings.TrimSpace(*entrada.EnlacePlantilla) == "" {
		utils.WriteError(&c.Controller, http.StatusBadRequest, msgEnlaceAusente, nil)
		return
	}
	if entrada.UsuarioCreacionId == nil || *entrada.UsuarioCreacionId <= 0 {
		utils.WriteError(&c.Controller, http.StatusBadRequest, msgUsuarioCargue, nil)
		return
	}
	if detalleSolicitudServicio == nil {
		utils.WriteError(&c.Controller, http.StatusInternalServerError,
			"El servicio de ítems de solicitudes no está configurado", nil)
		return
	}

	resultado, err := detalleSolicitudServicio.CargueMasivo(c.Ctx.Request.Context(), id, contenido,
		*entrada.EnlacePlantilla, *entrada.UsuarioCreacionId)
	if err != nil {
		responderErrorSolicitud(&c.Controller, err)
		return
	}
	switch {
	case resultado.Estado == http.StatusCreated && resultado.Registrado:
		utils.WriteSuccess(&c.Controller, http.StatusCreated, msgCargueCreado, resultado.Lote)
	case resultado.Estado == http.StatusPartialContent && resultado.Registrado:
		utils.WritePartial(&c.Controller, msgCargueConRechazos, resultado.Lote, nil)
	default:
		utils.WriteError(&c.Controller, http.StatusBadGateway, msgCargueSinRegistrar, resultado.Lote)
	}
}

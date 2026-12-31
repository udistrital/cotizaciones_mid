package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const endpointRespuestaObservacion = "solicitud_cotizacion_observacion_proveedor_respuesta/"

type RespuestaObservacionProveedor struct {
	Id                int64  `json:"Id,omitempty"`
	Activo            bool   `json:"Activo"`
	Texto             string `json:"Texto"`
	UsuarioCreacionId int64  `json:"UsuarioCreacionId,omitempty"`
	ObservacionId     struct {
		Id int64 `json:"Id"`
	} `json:"ObservacionId"`
}

// ListarRespuestasObservacion obtiene las respuestas activas de una observación.
func ListarRespuestasObservacion(ctx context.Context, observacionID int64, target any) (bool, int, error) {
	if observacionID <= 0 {
		return false, 400, errors.New("el ID de la observación debe ser mayor que cero")
	}

	if _, status, err := autorizarConsultaRespuestas(ctx, observacionID); err != nil {
		return false, status, err
	}

	filtros := url.Values{}
	filtros.Set("query", fmt.Sprintf("ObservacionId.Id:%d,Activo:true", observacionID))
	filtros.Set("sortby", "FechaCreacion")
	filtros.Set("order", "asc")
	filtros.Set("limit", "0")

	return GetAllCotizaciones(ctx, endpointRespuestaObservacion, filtros, target)
}

// RegistrarRespuestaObservacion crea una respuesta asociada a una observación.
// Impide registrar una segunda respuesta activa para la misma observación.
func RegistrarRespuestaObservacion(ctx context.Context, observacionID int64, contenido string, target any) (bool, int, error) {
	if observacionID <= 0 {
		return false, 400, errors.New("el ID de la observación debe ser mayor que cero")
	}

	contenido = politicaObservaciones.Sanitize(contenido)
	if strings.TrimSpace(contenido) == "" {
		return false, 400, errors.New("el contenido de la respuesta está vacío")
	}

	terceroID, _, status, err := validarSolicitanteObservacion(ctx, observacionID)
	if err != nil {
		return false, status, err
	}

	filtros := url.Values{}
	filtros.Set("query", fmt.Sprintf("ObservacionId.Id:%d,Activo:true", observacionID))
	filtros.Set("limit", "2")

	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointRespuestaObservacion, filtros, &raw)
	if err != nil || !ok {
		return ok, status, err
	}

	resultado, err := decodeAPIListWithTotal[RespuestaObservacionProveedor](raw)
	if err != nil {
		return false, 502, err
	}

	if len(resultado.Data) > 0 {
		return false, 409, errors.New("la observación ya tiene una respuesta activa; utilice la operación de edición")
	}

	payload := RespuestaObservacionProveedor{
		Activo:            true,
		Texto:             contenido,
		UsuarioCreacionId: terceroID,
	}
	payload.ObservacionId.Id = observacionID

	return PostCotizaciones(ctx, endpointRespuestaObservacion, payload, target)
}

// EditarRespuestaObservacion actualiza la respuesta activa de una observación.
// El ID de la respuesta se obtiene desde el CRUD porque el frontend no lo envía.
func EditarRespuestaObservacion(ctx context.Context, observacionID int64, contenido string, target any) (bool, int, error) {
	if observacionID <= 0 {
		return false, 400, errors.New("el ID de la observación debe ser mayor que cero")
	}

	contenido = politicaObservaciones.Sanitize(contenido)
	if strings.TrimSpace(contenido) == "" {
		return false, 400, errors.New("el contenido de la respuesta está vacío")
	}

	_, _, status, err := validarSolicitanteObservacion(ctx, observacionID)
	if err != nil {
		return false, status, err
	}

	filtros := url.Values{}
	filtros.Set("query", fmt.Sprintf("ObservacionId.Id:%d,Activo:true", observacionID))
	filtros.Set("limit", "2")

	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointRespuestaObservacion, filtros, &raw)
	if err != nil || !ok {
		return ok, status, err
	}

	resultado, err := decodeAPIListWithTotal[RespuestaObservacionProveedor](raw)
	if err != nil {
		return false, 502, err
	}

	if len(resultado.Data) == 0 {
		return false, 404, errors.New("no existe una respuesta activa para la observación")
	}
	if len(resultado.Data) > 1 {
		return false, 409, errors.New("existe más de una respuesta activa para la observación")
	}

	respuestaID := resultado.Data[0].Id
	if respuestaID <= 0 {
		return false, 502, errors.New("el CRUD devolvió una respuesta sin un ID válido")
	}

	payload := map[string]any{
		"Texto": contenido,
	}

	endpoint := fmt.Sprintf("%s%d", endpointRespuestaObservacion, respuestaID)
	return PutCotizaciones(ctx, endpoint, payload, target)
}

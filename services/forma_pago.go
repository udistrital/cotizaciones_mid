package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

const endpointFormaPago = "forma_pago"

// GetAllFormaPago valida la solicitud y consulta sus formas de pago activas.
func GetAllFormaPago(ctx context.Context, solicitudID int, target any) (bool, int, error) {
	if solicitudID <= 0 {
		return false, http.StatusBadRequest,
			errorDocumento(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}

	if err := verificarSolicitudActiva(ctx, solicitudID); err != nil {
		var docErr *DocumentoRequeridoError
		if errors.As(err, &docErr) {
			return false, docErr.StatusCode, err
		}
		return false, http.StatusBadGateway, err
	}

	filtros := url.Values{
		"query": {"Activo:true,MstSolicitudCotizacionId.Id:" + fmt.Sprint(solicitudID)},
		"limit": {"0"},
	}

	return GetAllCotizaciones(ctx, endpointFormaPago+"/", filtros, target)
}

// PostFormaPago registra una forma de pago.
func PostFormaPago(ctx context.Context, payload any, target any) (bool, int, error) {
	return PostCotizaciones(ctx, endpointFormaPago+"/", payload, target)
}

// PutFormaPago actualiza una forma de pago existente.
func PutFormaPago(ctx context.Context, id int, payload any, target any) (bool, int, error) {
	endpoint := fmt.Sprintf("%s/%d", endpointFormaPago, id)
	return PutCotizaciones(ctx, endpoint, payload, target)
}

// DeleteFormaPago realiza la eliminación lógica de una forma de pago.
func DeleteFormaPago(ctx context.Context, id int, target any) (bool, int, error) {
	endpoint := fmt.Sprintf("%s/%d", endpointFormaPago, id)
	return DeleteCotizaciones(ctx, endpoint, target)
}

package services

import (
	"context"
	"fmt"
	"net/url"
)

const endpointFormaPago = "forma_pago/"

// GetAllFormaPago consulta formas de pago con los filtros recibidos.
func GetAllFormaPago(ctx context.Context, filtros url.Values, target any) (bool, int, error) {
	return GetAllCotizaciones(ctx, endpointFormaPago, filtros, target)
}

// PostFormaPago registra una forma de pago.
func PostFormaPago(ctx context.Context, payload any, target any) (bool, int, error) {
	return PostCotizaciones(ctx, endpointFormaPago, payload, target)
}

// PutFormaPago actualiza una forma de pago existente.
func PutFormaPago(ctx context.Context, id int, payload any, target any) (bool, int, error) {
	endpoint := fmt.Sprintf("%s%d", endpointFormaPago, id)
	return PutCotizaciones(ctx, endpoint, payload, target)
}

// DeleteFormaPago realiza la eliminación lógica de una forma de pago.
func DeleteFormaPago(ctx context.Context, id int, target any) (bool, int, error) {
	endpoint := fmt.Sprintf("%s%d", endpointFormaPago, id)
	return DeleteCotizaciones(ctx, endpoint, target)
}

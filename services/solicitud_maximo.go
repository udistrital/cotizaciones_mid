package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// limiteConsultaMaximo es el número máximo de hist_det que se piden al CRUD
// para calcular el máximo. Si la solicitud tiene más, la consulta falla.
const limiteConsultaMaximo = 1000

// registroDetalleMaximo es la parte de un hist_det que usa el cálculo del máximo.
type registroDetalleMaximo struct {
	Id                       int `json:"Id"`
	DetSolicitudCotizacionId int `json:"DetSolicitudCotizacionId"`
}

// maximoDetSolicitudCotizacionId devuelve el mayor DetSolicitudCotizacionId de
// los ítems de la solicitud raíz mstID. Cuenta los ítems activos e inactivos y
// los de todas sus versiones, para que un identificador ya usado no se asigne
// de nuevo. Devuelve 0 si la solicitud no tiene ítems.
//
// Devuelve 502 si el CRUD falla o si indica más ítems de los que devuelve, porque
// el máximo podría estar entre los que faltan.
func maximoDetSolicitudCotizacionId(ctx context.Context, mstID int) (int, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d", mstID)},
		"limit": {strconv.Itoa(limiteConsultaMaximo)},
	}
	var raw json.RawMessage
	ok, _, err := GetAllCotizaciones(ctx, endpointDetalle, filtros, &raw)
	if !ok {
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	lista, err := decodeAPIListWithTotal[registroDetalleMaximo](raw)
	if err != nil {
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud, err)
	}
	if lista.Total > len(lista.Data) {
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarSolicitud,
			fmt.Errorf("el CRUD indicó %d ítems y devolvió %d", lista.Total, len(lista.Data)))
	}
	maximo := 0
	for _, registro := range lista.Data {
		// El CRUD responde [{}] cuando no hay registros: los vacíos se descartan.
		if registro.Id > 0 && registro.DetSolicitudCotizacionId > maximo {
			maximo = registro.DetSolicitudCotizacionId
		}
	}
	return maximo, nil
}

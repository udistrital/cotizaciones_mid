package services

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

// Ids de la copia de un ítem compartido. El ítem 101 (DetSolicitudCotizacionId 7)
// lo usan la versión 5, que se edita, y la versión 6, que no cambia.
const (
	idCopiaItemPrueba           = 150
	idRelacionCopiaPrueba       = 9301
	idRelacionOtraVersionPrueba = 9102
	usuarioEdicionCompartido    = 6635
)

// prepararCopiaItem arma la versión 5 en el estado indicado, con el ítem 101
// compartido con la versión 6. Por defecto usa Borrador vigente.
func prepararCopiaItem(t *testing.T, estados ...int) *crudRutasFalso {
	t.Helper()
	estado := estadoBorradorPrueba
	registroActual := true
	if len(estados) > 0 {
		estado = estados[0]
		registroActual = estado != estadoModificandoPrueba
	}
	crud, _ := prepararItemEditable(t, estado, registroActual)
	crud.ResponderConsulta("GET /v1/rel_hist_mst_det_solicitud_cotizacion", "DetalleId.Id:101",
		http.StatusOK, listaRelacionesCRUD(
			relacionJSON(9101, 5, 101, true),
			relacionJSON(idRelacionOtraVersionPrueba, 6, 101, true),
		))
	crud.Responder("DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101", http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":9101,"Activo":false}}`)
	crud.Responder("DELETE /v1/hist_det_solicitud_cotizacion/150", http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":150,"Activo":false}}`)
	crud.Responder("POST /v1/hist_det_solicitud_cotizacion", http.StatusCreated,
		`{"Success":true,"Status":"201","Data":{"Id":150,"DetSolicitudCotizacionId":7,"Nombre":"Resma de papel","Activo":true,"TipoRegistro":"REGISTRO_MANUAL"}}`)
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusCreated,
		`{"Success":true,"Status":"201","Data":{"Id":9301}}`)
	return crud
}

// Escrituras de la copia exitosa: se inactiva la relación original antes de crear
// la copia, para que la versión nunca tenga dos relaciones activas con el mismo
// DetSolicitudCotizacionId.
var escriturasCopiaItem = []string{
	"DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101",
	"POST /v1/hist_det_solicitud_cotizacion",
	"POST /v1/rel_hist_mst_det_solicitud_cotizacion",
	"PUT /v1/hist_mst_solicitud_cotizacion/5",
}

func TestActualizarItemCompartidoCreaCopiaConRelacionNuevaYSinTocarElOriginal(t *testing.T) {
	crud := prepararCopiaItem(t)

	item, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(map[string]string{
		"Nombre":                `"Resma reemplazo"`,
		"UsuarioModificacionId": "6635",
	}))
	if err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if item.Id != idCopiaItemPrueba {
		t.Fatalf("Id = %d, se esperaba la copia %d", item.Id, idCopiaItemPrueba)
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, escriturasCopiaItem) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, escriturasCopiaItem)
	}

	copia := crud.Cuerpo("POST /v1/hist_det_solicitud_cotizacion")
	comprobarCampoEnviado(t, copia, "DetSolicitudCotizacionId", float64(7))
	comprobarCampoEnviado(t, copia, "TipoRegistro", "REGISTRO_MANUAL")
	comprobarCampoEnviado(t, copia, "UsuarioCreacionId", float64(usuarioEdicionCompartido))
	comprobarCampoEnviado(t, copia, "Nombre", "Resma reemplazo")
	comprobarCampoEnviado(t, copia, "MstSolicitudCotizacionId", map[string]any{"Id": float64(10)})

	relacion := crud.Cuerpo("POST /v1/rel_hist_mst_det_solicitud_cotizacion")
	comprobarCampoEnviado(t, relacion, "MaestroId", map[string]any{"Id": float64(5)})
	comprobarCampoEnviado(t, relacion, "DetalleId", map[string]any{"Id": float64(idCopiaItemPrueba)})
}

func TestActualizarItemCompartidoEnModificacionConservaLaOtraVersion(t *testing.T) {
	crud := prepararCopiaItem(t, estadoModificandoPrueba)

	item, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(map[string]string{
		"Nombre":                `"Resma reemplazo"`,
		"UsuarioModificacionId": "6635",
	}))
	if err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if item.Id != idCopiaItemPrueba {
		t.Fatalf("Id = %d, se esperaba la copia %d", item.Id, idCopiaItemPrueba)
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, escriturasCopiaItem) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, escriturasCopiaItem)
	}
	version := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5")
	if version["EstadoId"] != float64(estadoModificandoPrueba) || version["RegistroActual"] != false {
		t.Fatalf("la versión modificada cambió su estado o vigencia: %v", version)
	}
}

func TestActualizarItemCompartidoFalloAlInactivarOriginalResponde502SinCrearNada(t *testing.T) {
	crud := prepararCopiaItem(t)
	crud.Responder("DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101", http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgActualizarItem)
	esperadas := []string{"DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101"}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v: sin inactivar el original no hay copia", escrituras, esperadas)
	}
}

func TestActualizarItemCompartidoFalloAlCrearCopiaRestauraLaRelacionOriginal(t *testing.T) {
	crud := prepararCopiaItem(t)
	crud.Responder("POST /v1/hist_det_solicitud_cotizacion", http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgActualizarItem)

	esperadas := []string{
		"DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101",
		"POST /v1/hist_det_solicitud_cotizacion",
		"POST /v1/rel_hist_mst_det_solicitud_cotizacion",
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, esperadas)
	}
	restauracion := crud.Cuerpo("POST /v1/rel_hist_mst_det_solicitud_cotizacion")
	comprobarCampoEnviado(t, restauracion, "MaestroId", map[string]any{"Id": float64(5)})
	comprobarCampoEnviado(t, restauracion, "DetalleId", map[string]any{"Id": float64(101)})
}

func TestActualizarItemCompartidoFalloAlRelacionarCopiaBorraCopiaYRestauraOriginal(t *testing.T) {
	crud := prepararCopiaItem(t)
	crud.SecuenciaEstados("POST /v1/rel_hist_mst_det_solicitud_cotizacion",
		[]int{http.StatusInternalServerError, http.StatusCreated},
		[]string{`{"Success":false}`, `{"Success":true,"Status":"201","Data":{"Id":9302}}`})

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgActualizarItem)

	esperadas := []string{
		"DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101",
		"POST /v1/hist_det_solicitud_cotizacion",
		"POST /v1/rel_hist_mst_det_solicitud_cotizacion",
		"DELETE /v1/hist_det_solicitud_cotizacion/150",
		"POST /v1/rel_hist_mst_det_solicitud_cotizacion",
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, esperadas)
	}
	restauracion := crud.CuerposDe("POST /v1/rel_hist_mst_det_solicitud_cotizacion")[1]
	comprobarCampoEnviado(t, restauracion, "DetalleId", map[string]any{"Id": float64(101)})
}

func TestActualizarItemCompartidoRestauracionFallidaIndicaItemFueraDeVersion(t *testing.T) {
	crud := prepararCopiaItem(t)
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	esperarErrorSolicitud(t, err, http.StatusBadGateway, "El ítem puede haber quedado fuera de la versión")
	if escrituras := crud.Escrituras(); len(escrituras) != 5 {
		t.Fatalf("escrituras = %v: se esperaban la copia, su borrado y dos intentos de relación", escrituras)
	}
}

package services

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

// prepararEliminacion arma el CRUD de la versión 5 (maestro 10) con el estado
// indicado y el valor opcional de RegistroActual, que por defecto es true.
func prepararEliminacion(t *testing.T, estadoVersion int, registroActual ...bool) *crudRutasFalso {
	t.Helper()
	esVigente := true
	if len(registroActual) > 0 {
		esVigente = registroActual[0]
	}
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoVersion, true, esVigente, "2026-12-10 10:00:00"))
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/101", http.StatusOK, detalleTipoRegistroJSON(101, 7, idBienPrueba, true, "1"))
	crud.Responder("DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101", http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":9101,"Activo":false}}`)
	crud.Responder("DELETE /v1/hist_det_solicitud_cotizacion/101", http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":101,"Activo":false}}`)
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoVersion, true, true, "2026-12-10 10:00:01"))
	nuevoCRUDRutas(t, crud)
	return crud
}

func TestEliminarInactivaRelacionEItemSinOtraVersion(t *testing.T) {
	crud := prepararEliminacion(t, estadoBorradorPrueba)
	// Primera lectura: el ítem solo tiene la relación con la versión 5.
	// Segunda lectura (recálculo): la versión ya no tiene ítems.
	crud.Secuencia("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		listaRelacionesCRUD(relacionJSON(9101, 5, 101, true)),
		listaRelacionesCRUD())

	if err := servicioItemsCodigos().Eliminar(context.Background(), 5, 101); err != nil {
		t.Fatalf("Eliminar devolvió error: %v", err)
	}
	esperadas := []string{
		"DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101",
		"DELETE /v1/hist_det_solicitud_cotizacion/101",
		"PUT /v1/hist_mst_solicitud_cotizacion/5",
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, esperadas)
	}
	if version := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5"); version["TipoBienServicioId"] != nil {
		t.Fatalf("TipoBienServicioId = %v, se esperaba NULL: la versión quedó sin ítems", version["TipoBienServicioId"])
	}
}

func TestEliminarItemCompartidoQuedaActivo(t *testing.T) {
	crud := prepararEliminacion(t, estadoBorradorPrueba)
	// El ítem también tiene una relación activa con la versión 6: no se inactiva.
	crud.Secuencia("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		listaRelacionesCRUD(relacionJSON(9101, 5, 101, true), relacionJSON(9102, 6, 101, true)),
		listaRelacionesCRUD())

	if err := servicioItemsCodigos().Eliminar(context.Background(), 5, 101); err != nil {
		t.Fatalf("Eliminar devolvió error: %v", err)
	}
	esperadas := []string{
		"DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101",
		"PUT /v1/hist_mst_solicitud_cotizacion/5",
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v: el ítem compartido debe quedar activo", escrituras, esperadas)
	}
}

func TestEliminarEnModificacionSoloInactivaRelacionAunqueElItemNoTengaOtrasVersiones(t *testing.T) {
	crud := prepararEliminacion(t, estadoModificandoPrueba, false)
	crud.Secuencia("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		listaRelacionesCRUD(relacionJSON(9101, 5, 101, true)),
		listaRelacionesCRUD())

	if err := servicioItemsCodigos().Eliminar(context.Background(), 5, 101); err != nil {
		t.Fatalf("Eliminar devolvió error: %v", err)
	}
	esperadas := []string{
		"DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101",
		"PUT /v1/hist_mst_solicitud_cotizacion/5",
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v: en una modificación solo se inactiva la relación", escrituras, esperadas)
	}
}

func TestEliminarItemRechazaVersionEnRevision(t *testing.T) {
	crud := prepararEliminacion(t, estadoRevisionPrueba, false)
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK,
		listaRelacionesCRUD(relacionJSON(9101, 5, 101, true)))

	err := servicioItemsCodigos().Eliminar(context.Background(), 5, 101)
	comprobarStatus(t, err, http.StatusConflict)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras para una versión en revisión: %v", escrituras)
	}
}

func TestEliminarRecalculaClasificacionConItemsRestantes(t *testing.T) {
	crud := prepararEliminacion(t, estadoBorradorPrueba)
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/103", http.StatusOK, detalleTipoRegistroJSON(103, 9, idBienPrueba, true, "1"))
	crud.Secuencia("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		listaRelacionesCRUD(relacionJSON(9101, 5, 101, true)),
		listaRelacionesCRUD(relacionJSON(9103, 5, 103, true)))

	if err := servicioItemsCodigos().Eliminar(context.Background(), 5, 101); err != nil {
		t.Fatalf("Eliminar devolvió error: %v", err)
	}
	if version := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5"); version["TipoBienServicioId"] != float64(idBienPrueba) {
		t.Fatalf("TipoBienServicioId = %v, se esperaba el de bien: queda solo el ítem 103 de bien", version["TipoBienServicioId"])
	}
}

func TestEliminarSinRelacionActivaResponde404SinEscribir(t *testing.T) {
	crud := prepararEliminacion(t, estadoBorradorPrueba)
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, listaRelacionesCRUD(relacionJSON(9102, 6, 101, true)))

	err := servicioItemsCodigos().Eliminar(context.Background(), 5, 101)
	comprobarStatus(t, err, http.StatusNotFound)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras sin relación con la versión: %v", escrituras)
	}
}

func TestEliminarFueraDeBorradorResponde409SinEscribir(t *testing.T) {
	crud := prepararEliminacion(t, 8195)

	err := servicioItemsCodigos().Eliminar(context.Background(), 5, 101)
	comprobarStatus(t, err, http.StatusConflict)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con la versión fuera de Borrador: %v", escrituras)
	}
}

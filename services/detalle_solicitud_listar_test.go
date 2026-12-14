package services

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

// detalleCompletoJSON arma la respuesta GET de un ítem con todos sus campos.
func detalleCompletoJSON(id, detSolicitud, tipo int, activo bool) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":{"Id":%d,"DetSolicitudCotizacionId":%d,"Nombre":"Ítem %d","Descripcion":"Descripción %d","TipoBienServicioId":%d,"UnidadMedidaId":77,"Cantidad":12.5,"RegistroActual":true,"TipoRegistro":"1","Activo":%t}}`,
		id, detSolicitud, id, id, tipo, activo)
}

// idsDetalles devuelve los Id de una lista de ítems, en orden.
func idsDetalles(items []models.DetalleSolicitud) []int {
	ids := make([]int, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Id)
	}
	return ids
}

// comprobarIDs verifica que la lista de ítems tenga exactamente los Id esperados.
func comprobarIDs(t *testing.T, items []models.DetalleSolicitud, esperados ...int) {
	t.Helper()
	obtenidos := idsDetalles(items)
	if len(obtenidos) != len(esperados) {
		t.Fatalf("ítems = %v, se esperaban %v", obtenidos, esperados)
	}
	for i := range esperados {
		if obtenidos[i] != esperados[i] {
			t.Fatalf("ítems = %v, se esperaban %v", obtenidos, esperados)
		}
	}
}

// versionBorradorListaCRUD prepara un CRUD con la versión 5 de la solicitud 10
// en Borrador y el maestro activo.
func versionBorradorListaCRUD(t *testing.T) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoBorradorPrueba, true, true, "2026-12-10 10:00:00"))
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	nuevoCRUDRutas(t, crud)
	return crud
}

func TestListarDosItemsActivosResponde200(t *testing.T) {
	crud := versionBorradorListaCRUD(t)
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, listaRelacionesJSON(101, 102))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/101", http.StatusOK, detalleCompletoJSON(101, 7, idBienPrueba, true))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/102", http.StatusOK, detalleCompletoJSON(102, 8, idServicioPrueba, true))

	items, err := servicioItemsCodigos().Listar(context.Background(), 5)
	if err != nil {
		t.Fatalf("Listar devolvió error: %v", err)
	}
	comprobarIDs(t, items, 101, 102)
	if items[0].Nombre != "Ítem 101" || items[0].DetSolicitudCotizacionId != 7 || items[0].TipoBienServicioId != idBienPrueba {
		t.Fatalf("primer ítem = %+v, no conserva los campos del CRUD", items[0])
	}
}

func TestListarSinItemsDevuelveListaVacia(t *testing.T) {
	crud := versionBorradorListaCRUD(t)
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)

	items, err := servicioItemsCodigos().Listar(context.Background(), 5)
	if err != nil {
		t.Fatalf("Listar devolvió error sin ítems: %v", err)
	}
	if items == nil {
		t.Fatalf("la lista sin ítems es nil; se serializaría como null y se espera []")
	}
	comprobarIDs(t, items)
}

func TestListarOmiteItemsConRelacionOItemInactivos(t *testing.T) {
	crud := versionBorradorListaCRUD(t)
	// El CRUD puede devolver relaciones inactivas: la consulta no las muestra.
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[`+
			`{"Id":9101,"DetalleId":{"Id":101},"Activo":true},`+
			`{"Id":9102,"DetalleId":{"Id":102},"Activo":false},`+
			`{"Id":9103,"DetalleId":{"Id":103},"Activo":true}],"Total":3}`)
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/101", http.StatusOK, detalleCompletoJSON(101, 7, idBienPrueba, true))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/103", http.StatusOK, detalleCompletoJSON(103, 9, idBienPrueba, false))

	items, err := servicioItemsCodigos().Listar(context.Background(), 5)
	if err != nil {
		t.Fatalf("Listar devolvió error: %v", err)
	}
	comprobarIDs(t, items, 101)
}

func TestListarVersionActivaNoVigenteYNoBorradorResponde200(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, 8195, true, false, "2026-12-10 10:00:00"))
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, listaRelacionesJSON(101))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/101", http.StatusOK, detalleCompletoJSON(101, 7, idBienPrueba, true))
	nuevoCRUDRutas(t, crud)

	items, err := servicioItemsCodigos().Listar(context.Background(), 5)
	if err != nil {
		t.Fatalf("una versión activa no vigente debe poder leerse: %v", err)
	}
	comprobarIDs(t, items, 101)
}

func TestListarDosItemsConMismoDetSolicitudResponde409(t *testing.T) {
	crud := versionBorradorListaCRUD(t)
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, listaRelacionesJSON(101, 102))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/101", http.StatusOK, detalleCompletoJSON(101, 7, idBienPrueba, true))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/102", http.StatusOK, detalleCompletoJSON(102, 7, idBienPrueba, true))

	_, err := servicioItemsCodigos().Listar(context.Background(), 5)
	comprobarStatus(t, err, http.StatusConflict)
}

func TestListarVersionInexistenteResponde404(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusNotFound, `{"Success":false}`)
	nuevoCRUDRutas(t, crud)

	_, err := servicioItemsCodigos().Listar(context.Background(), 5)
	comprobarStatus(t, err, http.StatusNotFound)
}

func TestListarRelacionesCRUDCaidoResponde502(t *testing.T) {
	crud := versionBorradorListaCRUD(t)
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioItemsCodigos().Listar(context.Background(), 5)
	comprobarStatus(t, err, http.StatusBadGateway)
}

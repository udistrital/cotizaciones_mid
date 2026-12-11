package services

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestReintentoDePostFallidoDejaUnaRelacionActiva(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoBorradorPrueba)
	// El primer intento crea el ítem 201 y falla al crear su relación. El
	// reintento ve la versión sin ítems activos y crea el ítem 202 con su relación.
	crud.Secuencia("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		listaRelacionesCRUD(),
		listaRelacionesCRUD(),
		listaRelacionesCRUD(relacionJSON(9202, 5, 202, true)))
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusInternalServerError, `{"Success":false}`)
	servicio := servicioItemsCodigos()
	cuerpo := registroValidoJSON(nil)

	_, err := servicio.Crear(context.Background(), 5, cuerpo)
	comprobarStatus(t, err, http.StatusBadGateway)
	primer := []string{"POST /v1/hist_det_solicitud_cotizacion", "POST /v1/rel_hist_mst_det_solicitud_cotizacion"}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, primer) {
		t.Fatalf("escrituras del primer intento = %v, se esperaban %v: no hay reintento automático en el MID", escrituras, primer)
	}

	// El MF reintenta con el mismo DetSolicitudCotizacionId.
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusCreated, `{"Success":true,"Status":"201","Data":{"Id":9202,"Activo":true}}`)
	crud.Responder("POST /v1/hist_det_solicitud_cotizacion", http.StatusCreated, detalleCompletoJSON(202, 7, idBienPrueba, true))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/202", http.StatusOK, detalleCompletoJSON(202, 7, idBienPrueba, true))

	item, err := servicio.Crear(context.Background(), 5, cuerpo)
	if err != nil {
		t.Fatalf("el reintento devolvió error: %v", err)
	}
	if item.Id != 202 {
		t.Fatalf("Id del ítem del reintento = %d, se esperaba 202", item.Id)
	}
	todas := crud.Escrituras()
	for _, w := range todas {
		if strings.HasPrefix(w, "DELETE ") {
			t.Fatalf("el reintento no debe borrar nada: %v", todas)
		}
	}
	esperadas := append(primer, "POST /v1/hist_det_solicitud_cotizacion", "POST /v1/rel_hist_mst_det_solicitud_cotizacion", "PUT /v1/hist_mst_solicitud_cotizacion/5")
	if !reflect.DeepEqual(todas, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v", todas, esperadas)
	}
}

func TestReintentoDeDeleteResponde404SinEscribir(t *testing.T) {
	crud := prepararEliminacion(t, estadoBorradorPrueba)
	// Primer DELETE: el ítem tiene una relación con la versión y el recálculo ve
	// la versión sin ítems. El segundo DELETE ya no encuentra relación activa.
	crud.Secuencia("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		listaRelacionesCRUD(relacionJSON(9101, 5, 101, true)),
		listaRelacionesCRUD(),
		listaRelacionesCRUD())
	servicio := servicioItemsCodigos()

	if err := servicio.Eliminar(context.Background(), 5, 101); err != nil {
		t.Fatalf("el primer DELETE devolvió error: %v", err)
	}
	primer := crud.Escrituras()

	err := servicio.Eliminar(context.Background(), 5, 101)
	comprobarStatus(t, err, http.StatusNotFound)
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, primer) {
		t.Fatalf("el reintento escribió: %v, antes había %v", escrituras, primer)
	}
}

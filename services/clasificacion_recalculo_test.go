package services

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// idsClasificacionPrueba son los Ids usados en las pruebas de clasificación.
var idsClasificacionPrueba = ClasificacionIDs{Bien: 8213, Servicio: 8214, Mixta: 8215}

func TestCalcularClasificacionSinItemsEsNula(t *testing.T) {
	valor, err := calcularClasificacion(nil, idsClasificacionPrueba)
	if err != nil || valor != nil {
		t.Fatalf("valor = %v, err = %v; se esperaba NULL sin error", valor, err)
	}
}

func TestCalcularClasificacionSoloBienUsaIdBien(t *testing.T) {
	valor, err := calcularClasificacion([]int{8213, 8213}, idsClasificacionPrueba)
	if err != nil || valor == nil || *valor != 8213 {
		t.Fatalf("valor = %v, err = %v; se esperaba 8213", valor, err)
	}
}

func TestCalcularClasificacionSoloServicioUsaIdServicio(t *testing.T) {
	valor, err := calcularClasificacion([]int{8214}, idsClasificacionPrueba)
	if err != nil || valor == nil || *valor != 8214 {
		t.Fatalf("valor = %v, err = %v; se esperaba 8214", valor, err)
	}
}

func TestCalcularClasificacionMezclaUsaIdMixta(t *testing.T) {
	valor, err := calcularClasificacion([]int{8213, 8214}, idsClasificacionPrueba)
	if err != nil || valor == nil || *valor != 8215 {
		t.Fatalf("valor = %v, err = %v; se esperaba 8215", valor, err)
	}
}

func TestCalcularClasificacionTipoAjenoFalla(t *testing.T) {
	if _, err := calcularClasificacion([]int{9999}, idsClasificacionPrueba); err == nil {
		t.Fatalf("un tipo fuera de la clasificación debía devolver error")
	}
}

// configurarRecalculo arma el CRUD simulado para recalcular la clasificación de
// la versión 5 con los ítems dados. fechas son las FechaModificacion leídas en
// cada GET de la versión, en orden.
func configurarRecalculo(crud *crudRutasFalso, fechas []string, items map[int]string) {
	cuerpos := make([]string, len(fechas))
	for i, f := range fechas {
		cuerpos[i] = histJSON(5, 10, estadoBorradorPrueba, true, false, f)
	}
	crud.Secuencia("GET /v1/hist_mst_solicitud_cotizacion/5", cuerpos...)
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":5}}`)

	ids := []int{}
	for id, cuerpo := range items {
		ids = append(ids, id)
		crud.Responder("GET /v1/hist_det_solicitud_cotizacion/"+fmt.Sprintf("%d", id), http.StatusOK, cuerpo)
	}
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, listaRelacionesJSON(ids...))
}

func TestRecalcularClasificacionEscribeElValorDeMezcla(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	configurarRecalculo(crud, []string{"F1"}, map[int]string{
		101: detalleJSON(101, 8213, true),
		102: detalleJSON(102, 8214, true),
	})
	nuevoCRUDRutas(t, crud)

	if err := servicioItemsPrueba().recalcularClasificacion(context.Background(), 5, idsClasificacionPrueba); err != nil {
		t.Fatalf("recalcularClasificacion devolvió error: %v", err)
	}
	cuerpo := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5")
	if cuerpo == nil || cuerpo["TipoBienServicioId"] != float64(8215) {
		t.Fatalf("PUT = %v, se esperaba TipoBienServicioId 8215", cuerpo)
	}
	if cuerpo["Titulo"] != "Titulo de prueba" {
		t.Fatalf("el PUT no envió el objeto completo: %v", cuerpo)
	}
}

func TestRecalcularClasificacionIgnoraItemsInactivos(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	configurarRecalculo(crud, []string{"F1"}, map[int]string{
		101: detalleJSON(101, 8213, false),
		102: detalleJSON(102, 8214, true),
	})
	nuevoCRUDRutas(t, crud)

	if err := servicioItemsPrueba().recalcularClasificacion(context.Background(), 5, idsClasificacionPrueba); err != nil {
		t.Fatalf("recalcularClasificacion devolvió error: %v", err)
	}
	cuerpo := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5")
	if cuerpo["TipoBienServicioId"] != float64(8214) {
		t.Fatalf("PUT = %v, se esperaba 8214 porque el bien está inactivo", cuerpo)
	}
}

func TestRecalcularClasificacionSinItemsEscribeNull(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	configurarRecalculo(crud, []string{"F1"}, map[int]string{})
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
	nuevoCRUDRutas(t, crud)

	if err := servicioItemsPrueba().recalcularClasificacion(context.Background(), 5, idsClasificacionPrueba); err != nil {
		t.Fatalf("recalcularClasificacion devolvió error: %v", err)
	}
	cuerpo := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5")
	if cuerpo == nil {
		t.Fatalf("no hubo PUT de la clasificación")
	}
	if valor, existe := cuerpo["TipoBienServicioId"]; !existe || valor != nil {
		t.Fatalf("TipoBienServicioId = %v, existe = %v; se esperaba NULL", valor, existe)
	}
}

func TestRecalcularClasificacionPUTFallidoResponde502(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	configurarRecalculo(crud, []string{"F1"}, map[int]string{101: detalleJSON(101, 8213, true)})
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/5", http.StatusInternalServerError, `{"Success":false}`)
	nuevoCRUDRutas(t, crud)

	err := servicioItemsPrueba().recalcularClasificacion(context.Background(), 5, idsClasificacionPrueba)
	comprobarStatus(t, err, http.StatusBadGateway)
}

func TestRecalcularClasificacionCambioConcurrenteSeResuelveEnElReintento(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	configurarRecalculo(crud, []string{"F1", "F2", "F2"}, map[int]string{101: detalleJSON(101, 8213, true)})
	nuevoCRUDRutas(t, crud)

	if err := servicioItemsPrueba().recalcularClasificacion(context.Background(), 5, idsClasificacionPrueba); err != nil {
		t.Fatalf("recalcularClasificacion devolvió error: %v", err)
	}
	if escrituras := crud.Escrituras(); len(escrituras) != 1 {
		t.Fatalf("escrituras = %v, se esperaba una sola", escrituras)
	}
}

func TestRecalcularClasificacionCambioRepetidoResponde409SinEscribir(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	configurarRecalculo(crud, []string{"F1", "F2", "F3", "F4"}, map[int]string{101: detalleJSON(101, 8213, true)})
	nuevoCRUDRutas(t, crud)

	err := servicioItemsPrueba().recalcularClasificacion(context.Background(), 5, idsClasificacionPrueba)
	comprobarStatus(t, err, http.StatusConflict)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con conflicto repetido: %v", escrituras)
	}
}

func TestRecalcularClasificacionCancelacionNoEscribe(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	configurarRecalculo(crud, []string{"F1"}, map[int]string{101: detalleJSON(101, 8213, true)})
	crud.Bloquear("GET /v1/rel_hist_mst_det_solicitud_cotizacion")
	nuevoCRUDRutas(t, crud)

	ctx, cancelar := context.WithCancel(context.Background())
	resultado := make(chan error, 1)
	go func() {
		resultado <- servicioItemsPrueba().recalcularClasificacion(ctx, 5, idsClasificacionPrueba)
	}()
	esperarVisita(t, crud, "GET /v1/rel_hist_mst_det_solicitud_cotizacion")
	cancelar()

	select {
	case err := <-resultado:
		if err == nil {
			t.Fatalf("el recálculo cancelado devolvió éxito")
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("el recálculo no terminó después de cancelar")
	}
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras después de cancelar: %v", escrituras)
	}
}

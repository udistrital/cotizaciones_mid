package services

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// relacionJSON arma una relación de un ítem con una versión, como la devuelve el CRUD.
func relacionJSON(relID, versionID, detalleID int, activo bool) string {
	return fmt.Sprintf(`{"Id":%d,"MaestroId":{"Id":%d},"DetalleId":{"Id":%d},"Activo":%t}`, relID, versionID, detalleID, activo)
}

// listaRelacionesCRUD arma la respuesta de una lista de relaciones. Sin entradas
// devuelve la forma [{}] que usa el CRUD cuando no hay registros.
func listaRelacionesCRUD(entradas ...string) string {
	if len(entradas) == 0 {
		return `{"Success":true,"Status":"200","Data":[{}],"Total":0}`
	}
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":[%s],"Total":%d}`, strings.Join(entradas, ","), len(entradas))
}

// detalleTipoRegistroJSON arma la respuesta GET de un ítem con tipo_registro explícito.
func detalleTipoRegistroJSON(id, detSolicitud, tipo int, activo bool, tipoRegistro string) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":{"Id":%d,"DetSolicitudCotizacionId":%d,"MstSolicitudCotizacionId":{"Id":10},"Nombre":"Ítem %d","Descripcion":"Descripción %d","TipoBienServicioId":%d,"UnidadMedidaId":77,"Cantidad":12.5,"RegistroActual":true,"TipoRegistro":%q,"Activo":%t}}`,
		id, detSolicitud, id, id, tipo, tipoRegistro, activo)
}

// prepararItemEditable arma el CRUD de la versión 5 (maestro 10) con el estado
// indicado y el valor opcional de RegistroActual, que por defecto es true.
func prepararItemEditable(t *testing.T, estadoVersion int, registroActual ...bool) (*crudRutasFalso, *crudRutasFalso) {
	t.Helper()
	esVigente := true
	if len(registroActual) > 0 {
		esVigente = registroActual[0]
	}
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoVersion, true, esVigente, "2026-12-10 10:00:00"))
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, listaRelacionesCRUD(relacionJSON(9101, 5, 101, true)))
	crud.Secuencia("GET /v1/hist_det_solicitud_cotizacion/101",
		detalleTipoRegistroJSON(101, 7, idBienPrueba, true, "2"),
		detalleTipoRegistroJSON(101, 7, idServicioPrueba, true, "2"))
	crud.Responder("PUT /v1/hist_det_solicitud_cotizacion/101", http.StatusOK, detalleTipoRegistroJSON(101, 7, idServicioPrueba, true, "2"))
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoVersion, true, esVigente, "2026-12-10 10:00:01"))
	nuevoCRUDRutas(t, crud)

	parametros := nuevoCRUDRutasFalso()
	parametros.Responder("GET /v1/parametro/77", http.StatusOK, unidadJSON(idUnidadPrueba, true))
	apuntarParametrosPrueba(t, parametros)
	return crud, parametros
}

func TestActualizarEditaItemEnSuLugarSinCrearNada(t *testing.T) {
	crud, _ := prepararItemEditable(t, estadoBorradorPrueba)
	cuerpo := edicionValidaJSON(map[string]string{
		"Nombre":             `"Resma reemplazo"`,
		"TipoBienServicioId": "8214",
		"Cantidad":           "3",
	})

	if _, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, cuerpo); err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	esperadas := []string{
		"PUT /v1/hist_det_solicitud_cotizacion/101",
		"PUT /v1/hist_mst_solicitud_cotizacion/5",
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v: editar no crea ítems ni relaciones", escrituras, esperadas)
	}

	item := crud.Cuerpo("PUT /v1/hist_det_solicitud_cotizacion/101")
	if item["Nombre"] != "Resma reemplazo" || item["Cantidad"] != float64(3) {
		t.Fatalf("el ítem enviado no tiene los campos editados: %v", item)
	}
	if item["TipoRegistro"] != "2" {
		t.Fatalf("TipoRegistro = %v, se esperaba \"2\": editar no cambia tipo_registro", item["TipoRegistro"])
	}
	if item["DetSolicitudCotizacionId"] != float64(7) || item["Id"] != float64(101) {
		t.Fatalf("el ítem enviado cambió su identificador: %v", item)
	}
	version := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5")
	if version["TipoBienServicioId"] != float64(idServicioPrueba) {
		t.Fatalf("TipoBienServicioId = %v, se esperaba el de servicio tras el recálculo", version["TipoBienServicioId"])
	}
}

func TestActualizarItemSinRelacionConLaVersionResponde404(t *testing.T) {
	crud, _ := prepararItemEditable(t, estadoBorradorPrueba)
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, listaRelacionesCRUD(relacionJSON(9102, 6, 101, true)))

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	comprobarStatus(t, err, http.StatusNotFound)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras sin relación con la versión: %v", escrituras)
	}
}

func TestActualizarFueraDeBorradorResponde409SinEscribir(t *testing.T) {
	crud, _ := prepararItemEditable(t, 8195)

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	comprobarStatus(t, err, http.StatusConflict)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con la versión fuera de Borrador: %v", escrituras)
	}
}

func TestActualizarItemEnModificacionNoVigenteEnSuLugar(t *testing.T) {
	crud, _ := prepararItemEditable(t, estadoModificandoPrueba, false)

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	if err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	esperadas := []string{
		"PUT /v1/hist_det_solicitud_cotizacion/101",
		"PUT /v1/hist_mst_solicitud_cotizacion/5",
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, esperadas)
	}
	version := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5")
	if version["EstadoId"] != float64(estadoModificandoPrueba) || version["RegistroActual"] != false {
		t.Fatalf("la actualización cambió el estado o la vigencia: %v", version)
	}
}

func TestActualizarItemRechazaVersionEnRevision(t *testing.T) {
	crud, _ := prepararItemEditable(t, estadoRevisionPrueba, false)

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	comprobarStatus(t, err, http.StatusConflict)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras para una versión en revisión: %v", escrituras)
	}
}

func TestActualizarItemInactivoResponde404SinEscribir(t *testing.T) {
	crud, _ := prepararItemEditable(t, estadoBorradorPrueba)
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/101", http.StatusOK, detalleTipoRegistroJSON(101, 7, idBienPrueba, false, "2"))

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	comprobarStatus(t, err, http.StatusNotFound)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con el ítem inactivo: %v", escrituras)
	}
}

func TestActualizarFalloDelPUTResponde502SinRecalcular(t *testing.T) {
	crud, _ := prepararItemEditable(t, estadoBorradorPrueba)
	crud.Responder("PUT /v1/hist_det_solicitud_cotizacion/101", http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(nil))
	comprobarStatus(t, err, http.StatusBadGateway)
	esperadas := []string{"PUT /v1/hist_det_solicitud_cotizacion/101"}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaba solo el PUT fallido: no hay recálculo", escrituras)
	}
}

func TestActualizarCuerpoInvalidoNoEscribe(t *testing.T) {
	crud, _ := prepararItemEditable(t, estadoBorradorPrueba)
	servicio := servicioItemsCodigos()

	_, err := servicio.Actualizar(context.Background(), 5, 101, edicionValidaJSON(map[string]string{"Nombre": `""`}))
	comprobarStatus(t, err, http.StatusBadRequest)
	_, err = servicio.Actualizar(context.Background(), 5, 101, edicionValidaJSON(map[string]string{"DetSolicitudCotizacionId": "7"}))
	comprobarStatus(t, err, http.StatusBadRequest)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con un cuerpo inválido: %v", escrituras)
	}
}

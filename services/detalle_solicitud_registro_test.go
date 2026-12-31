package services

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

// prepararRegistro arma el CRUD de una versión 5 con el estado indicado y el
// valor opcional de RegistroActual, que por defecto es true.
func prepararRegistro(t *testing.T, estadoVersion int, registroActual ...bool) (*crudRutasFalso, *crudRutasFalso) {
	t.Helper()
	esVigente := true
	if len(registroActual) > 0 {
		esVigente = registroActual[0]
	}
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoVersion, true, esVigente, "2026-12-10 10:00:00"))
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Secuencia("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		`{"Success":true,"Status":"200","Data":[{}],"Total":0}`,
		listaRelacionesJSON(201))
	crud.Responder("POST /v1/hist_det_solicitud_cotizacion", http.StatusCreated, detalleCompletoJSON(201, 7, idBienPrueba, true))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/201", http.StatusOK, detalleCompletoJSON(201, 7, idBienPrueba, true))
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusCreated, `{"Success":true,"Status":"201","Data":{"Id":9201,"Activo":true}}`)
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoVersion, true, esVigente, "2026-12-10 10:00:01"))
	nuevoCRUDRutas(t, crud)

	parametros := nuevoCRUDRutasFalso()
	parametros.Responder("GET /v1/parametro/77", http.StatusOK, unidadJSON(idUnidadPrueba, true))
	apuntarParametrosPrueba(t, parametros)
	return crud, parametros
}

// escrituraEsperada es la lista de escrituras de un registro exitoso sin ítems
// previos: el ítem, su relación y la recalculación de la versión.
var escrituraEsperada = []string{
	"POST /v1/hist_det_solicitud_cotizacion",
	"POST /v1/rel_hist_mst_det_solicitud_cotizacion",
	"PUT /v1/hist_mst_solicitud_cotizacion/5",
}

func TestCrearRegistraItemConRelacionYRecalculaClasificacion(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoBorradorPrueba)

	item, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(nil))
	if err != nil {
		t.Fatalf("Crear devolvió error: %v", err)
	}
	if item.Id != 201 {
		t.Fatalf("Id del ítem = %d, se esperaba 201", item.Id)
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, escrituraEsperada) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, escrituraEsperada)
	}

	cuerpoItem := crud.Cuerpo("POST /v1/hist_det_solicitud_cotizacion")
	if cuerpoItem["RegistroActual"] != true || cuerpoItem["Activo"] != true {
		t.Fatalf("el ítem nuevo no quedó activo y vigente: %v", cuerpoItem)
	}
	if cuerpoItem["TipoRegistro"] != "REGISTRO_MANUAL" {
		t.Fatalf("TipoRegistro = %v, se esperaba el texto \"REGISTRO_MANUAL\"", cuerpoItem["TipoRegistro"])
	}
	// El CRUD exige mst_solicitud_cotizacion_id (NOT NULL) en hist_det, como objeto {"Id"}: el maestro de la versión.
	if mst, _ := cuerpoItem["MstSolicitudCotizacionId"].(map[string]any); mst["Id"] != float64(10) {
		t.Fatalf("MstSolicitudCotizacionId = %v, se esperaba el objeto {\"Id\": 10} del maestro de la versión", cuerpoItem["MstSolicitudCotizacionId"])
	}
	if cuerpoItem["DetSolicitudCotizacionId"] != float64(7) || cuerpoItem["TipoBienServicioId"] != float64(idBienPrueba) || cuerpoItem["Cantidad"] != 12.5 {
		t.Fatalf("el ítem enviado al CRUD no conserva los campos del cuerpo: %v", cuerpoItem)
	}

	relacion := crud.Cuerpo("POST /v1/rel_hist_mst_det_solicitud_cotizacion")
	if !relacionApunta(relacion, 5, 201) {
		t.Fatalf("la relación = %v, se esperaba la versión 5 con el ítem 201", relacion)
	}

	version := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5")
	if version["TipoBienServicioId"] != float64(idBienPrueba) {
		t.Fatalf("TipoBienServicioId de la versión = %v, se esperaba el de bien %d", version["TipoBienServicioId"], idBienPrueba)
	}
}

// relacionApunta indica si la relación del CRUD apunta a la versión y al ítem dados.
func relacionApunta(relacion map[string]any, versionID, itemID int) bool {
	maestro, _ := relacion["MaestroId"].(map[string]any)
	detalle, _ := relacion["DetalleId"].(map[string]any)
	return maestro["Id"] == float64(versionID) && detalle["Id"] == float64(itemID)
}

func TestCrearReemplazaRelacionAnteriorSinModificarElItem(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoBorradorPrueba)
	crud.Secuencia("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		listaRelacionesJSON(101),
		listaRelacionesJSON(201))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/101", http.StatusOK, detalleCompletoJSON(101, 7, idBienPrueba, true))
	crud.Responder("DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101", http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":9101,"Activo":false}}`)

	if _, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(nil)); err != nil {
		t.Fatalf("Crear devolvió error: %v", err)
	}
	esperadas := []string{
		"DELETE /v1/rel_hist_mst_det_solicitud_cotizacion/9101",
		"POST /v1/hist_det_solicitud_cotizacion",
		"POST /v1/rel_hist_mst_det_solicitud_cotizacion",
		"PUT /v1/hist_mst_solicitud_cotizacion/5",
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v: el ítem anterior no debe modificarse", escrituras, esperadas)
	}
}

func TestCrearMismoIdentificadorEnOtraSolicitudSeAcepta(t *testing.T) {
	// La lista de la versión no trae ítems: el identificador de otra solicitud no
	// cuenta para esta versión y no se toca.
	crud, _ := prepararRegistro(t, estadoBorradorPrueba)

	if _, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(nil)); err != nil {
		t.Fatalf("un identificador usado en otra solicitud debe aceptarse: %v", err)
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, escrituraEsperada) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, escrituraEsperada)
	}
}

func TestCrearFueraDeBorradorResponde409SinEscribir(t *testing.T) {
	crud, _ := prepararRegistro(t, 8195)

	_, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(nil))
	comprobarStatus(t, err, http.StatusConflict)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con la versión fuera de Borrador: %v", escrituras)
	}
}

func TestCrearRegistraItemEnModificacionNoVigente(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoModificandoPrueba, false)

	item, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(nil))
	if err != nil {
		t.Fatalf("Crear devolvió error: %v", err)
	}
	if item.Id != 201 {
		t.Fatalf("Id del ítem = %d, se esperaba 201", item.Id)
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, escrituraEsperada) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, escrituraEsperada)
	}
	version := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/5")
	if version["EstadoId"] != float64(estadoModificandoPrueba) || version["RegistroActual"] != false {
		t.Fatalf("la versión recalculada cambió su estado o vigencia: %v", version)
	}
}

func TestCrearRechazaVersionEnRevision(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoRevisionPrueba, false)

	_, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(nil))
	comprobarStatus(t, err, http.StatusConflict)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras para una versión en revisión: %v", escrituras)
	}
}

func TestCrearFalloAlCrearRelacionResponde502SinRevertir(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoBorradorPrueba)
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(nil))
	comprobarStatus(t, err, http.StatusBadGateway)
	esperadas := []string{
		"POST /v1/hist_det_solicitud_cotizacion",
		"POST /v1/rel_hist_mst_det_solicitud_cotizacion",
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v: el ítem creado no se revierte y la versión no se recalcula", escrituras, esperadas)
	}
}

func TestCrearCuerpoInvalidoNoEscribe(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoBorradorPrueba)

	_, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(map[string]string{"DetSolicitudCotizacionId": ""}))
	comprobarStatus(t, err, http.StatusBadRequest)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con un cuerpo inválido: %v", escrituras)
	}
}

func TestCrearTipoRegistroEsREGISTRO_MANUAL(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoBorradorPrueba)
	servicio := servicioItemsCodigos()

	if _, err := servicio.Crear(context.Background(), 5, registroValidoJSON(nil)); err != nil {
		t.Fatalf("Crear devolvió error: %v", err)
	}
	if tipo := crud.Cuerpo("POST /v1/hist_det_solicitud_cotizacion")["TipoRegistro"]; tipo != "REGISTRO_MANUAL" {
		t.Fatalf("TipoRegistro = %v, se esperaba \"REGISTRO_MANUAL\"", tipo)
	}
}

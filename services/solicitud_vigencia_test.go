package services

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// cuerpoActualizacionVersion es un PUT parcial que cambia solo el título.
const cuerpoActualizacionVersion = `{"UsuarioModificacionId":100,"Titulo":"Titulo nuevo"}`

// versionCRUD arma el objeto de una versión tal como lo devuelve el CRUD.
func versionCRUD(id, estado int, registro, activo bool, fecha, observaciones string) string {
	return fmt.Sprintf(`{"Id":%d,"MstSolicitudCotizacionId":{"Id":10},"Vigencia":2026,"EstadoId":%d,"Titulo":"Titulo de prueba","Observaciones":%q,"RegistroActual":%t,"Activo":%t,"UsuarioCreacionId":100,"FechaCreacion":"2026-12-01 10:00:00","FechaModificacion":%q}`,
		id, estado, observaciones, registro, activo, fecha)
}

// listaVersionCRUD envuelve un objeto de versión en la lista que devuelve la
// consulta por Id del CRUD.
func listaVersionCRUD(objeto string) string {
	return `{"Success":true,"Status":"200","Message":"Request successful","Data":[` + objeto + `],"Total":1}`
}

// objetoVersionCRUD envuelve un objeto de versión en la respuesta de lectura
// por Id del CRUD.
func objetoVersionCRUD(objeto string) string {
	return `{"Success":true,"Status":"200","Message":"Request successful","Data":` + objeto + `}`
}

// nuevoCRUDVersion prepara el CRUD simulado con el maestro activo de la
// solicitud 10 y la lista de versiones de la consulta por Id.
func nuevoCRUDVersion(t *testing.T, lista ...string) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	// GET calcula el máximo de identificadores; sin ítems la consulta responde [{}].
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
	if len(lista) == 1 {
		crud.Responder("GET /v1/hist_mst_solicitud_cotizacion", http.StatusOK, lista[0])
	} else {
		crud.Secuencia("GET /v1/hist_mst_solicitud_cotizacion", lista...)
	}
	nuevoCRUDRutas(t, crud)
	return crud
}

func TestObtenerVersionNoVigenteResponde200(t *testing.T) {
	nuevoCRUDVersion(t, listaVersionCRUD(versionCRUD(20, estadoBorradorPrueba, false, true, "F0", "obs")))

	resultado, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	if err != nil {
		t.Fatalf("una versión activa no vigente debe leerse: %v", err)
	}
	if resultado.Data.Id != 20 {
		t.Fatalf("Data.Id = %d, se esperaba 20", resultado.Data.Id)
	}
}

func TestObtenerVersionInactivaResponde404(t *testing.T) {
	nuevoCRUDVersion(t, listaVersionCRUD(versionCRUD(20, estadoBorradorPrueba, true, false, "F0", "obs")))

	_, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgVersionNoExiste)
}

func TestActualizarVersionNoVigenteBorradorConservaRegistroActualFalso(t *testing.T) {
	objeto := versionCRUD(20, estadoBorradorPrueba, false, true, "F0", "obs")
	crud := nuevoCRUDVersion(t, listaVersionCRUD(objeto))
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/20", http.StatusOK, objetoVersionCRUD(objeto))
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/20", http.StatusOK, objetoVersionCRUD(objeto))

	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpoActualizacionVersion)); err != nil {
		t.Fatalf("una versión en Borrador no vigente debe actualizarse: %v", err)
	}
	cuerpo := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/20")
	if registro, ok := cuerpo["RegistroActual"].(bool); !ok || registro {
		t.Fatalf("RegistroActual enviado = %v, se esperaba false conservado del registro", cuerpo["RegistroActual"])
	}
}

// TestActualizarVersionModificandoNoVigenteConservaEstado valida la edición en sitio de una modificación abierta.
func TestActualizarVersionModificandoNoVigenteConservaEstado(t *testing.T) {
	objeto := versionCRUD(20, estadoModificandoPrueba, false, true, "F0", "obs")
	crud := nuevoCRUDVersion(t, listaVersionCRUD(objeto))
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/20", http.StatusOK, objetoVersionCRUD(objeto))
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/20", http.StatusOK, objetoVersionCRUD(objeto))

	resultado, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpoActualizacionVersion))
	if err != nil {
		t.Fatalf("la versión activa no vigente en Modificando debe actualizarse: %v", err)
	}
	cuerpo := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/20")
	if cuerpo["EstadoId"] != float64(estadoModificandoPrueba) {
		t.Fatalf("EstadoId enviado = %v, se esperaba conservar %d", cuerpo["EstadoId"], estadoModificandoPrueba)
	}
	if registro, ok := cuerpo["RegistroActual"].(bool); !ok || registro {
		t.Fatalf("RegistroActual enviado = %v, se esperaba false conservado", cuerpo["RegistroActual"])
	}
	if resultado.Data.EstadoId != estadoModificandoPrueba || resultado.Data.Estado != "MODIFICANDO_SOL_COT" {
		t.Fatalf("estado de respuesta = (%d, %q)", resultado.Data.EstadoId, resultado.Data.Estado)
	}
}

// TestActualizarVersionModificandoVigenteResponde409 verifica que solo las modificaciones no vigentes son editables.
func TestActualizarVersionModificandoVigenteResponde409(t *testing.T) {
	objeto := versionCRUD(20, estadoModificandoPrueba, true, true, "F0", "obs")
	crud := nuevoCRUDVersion(t, listaVersionCRUD(objeto))

	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpoActualizacionVersion))
	esperarErrorSolicitud(t, err, http.StatusConflict, "La versión en Modificando debe ser no vigente para editarse")
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("escrituras = %v, se esperaba ninguna", escrituras)
	}
}

func TestActualizarVersionInactivaResponde404SinEscribir(t *testing.T) {
	crud := nuevoCRUDVersion(t, listaVersionCRUD(versionCRUD(20, estadoBorradorPrueba, true, false, "F0", "obs")))

	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpoActualizacionVersion))
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgVersionNoExiste)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("escrituras = %v, se esperaba ninguna", escrituras)
	}
}

func TestActualizarVersionNoVigenteNoBorradorResponde409SinEscribir(t *testing.T) {
	crud := nuevoCRUDVersion(t, listaVersionCRUD(versionCRUD(20, 8195, false, true, "F0", "obs")))

	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpoActualizacionVersion))
	esperarErrorSolicitud(t, err, http.StatusConflict, msgSolicitudNoBorrador)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("escrituras = %v, se esperaba ninguna", escrituras)
	}
}

func TestActualizarSinCambioConcurrenteEscribeUnaVez(t *testing.T) {
	objeto := versionCRUD(20, estadoBorradorPrueba, true, true, "F0", "obs")
	crud := nuevoCRUDVersion(t, listaVersionCRUD(objeto))
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/20", http.StatusOK, objetoVersionCRUD(objeto))
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/20", http.StatusOK, objetoVersionCRUD(objeto))

	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpoActualizacionVersion)); err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if escrituras := crud.Escrituras(); len(escrituras) != 1 {
		t.Fatalf("escrituras = %v, se esperaba una", escrituras)
	}
	if visitas := crud.Visitas("GET /v1/hist_mst_solicitud_cotizacion/20"); visitas != 1 {
		t.Fatalf("lecturas de comparación = %d, se esperaba 1", visitas)
	}
}

func TestActualizarCambioConcurrenteSeResuelveEnElReintento(t *testing.T) {
	antes := versionCRUD(20, estadoBorradorPrueba, true, true, "F0", "observación antigua")
	despues := versionCRUD(20, estadoBorradorPrueba, true, true, "F1", "observación nueva")
	crud := nuevoCRUDVersion(t, listaVersionCRUD(antes), listaVersionCRUD(despues))
	crud.Secuencia("GET /v1/hist_mst_solicitud_cotizacion/20", objetoVersionCRUD(despues), objetoVersionCRUD(despues))
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/20", http.StatusOK, objetoVersionCRUD(despues))

	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpoActualizacionVersion)); err != nil {
		t.Fatalf("un cambio concurrente resuelto en el reintento no debe fallar: %v", err)
	}
	escrituras := crud.Escrituras()
	if len(escrituras) != 1 {
		t.Fatalf("escrituras = %v, se esperaba una", escrituras)
	}
	cuerpo := crud.Cuerpo("PUT /v1/hist_mst_solicitud_cotizacion/20")
	if cuerpo["Observaciones"] != "observación nueva" {
		t.Fatalf("Observaciones escritas = %v, se esperaba el valor de la nueva lectura", cuerpo["Observaciones"])
	}
}

func TestActualizarCambioConcurrenteRepetidoResponde409SinEscribir(t *testing.T) {
	antes := versionCRUD(20, estadoBorradorPrueba, true, true, "F0", "observación antigua")
	despues := versionCRUD(20, estadoBorradorPrueba, true, true, "F1", "observación nueva")
	otra := versionCRUD(20, estadoBorradorPrueba, true, true, "F2", "observación de otro cambio")
	crud := nuevoCRUDVersion(t, listaVersionCRUD(antes), listaVersionCRUD(despues))
	crud.Secuencia("GET /v1/hist_mst_solicitud_cotizacion/20", objetoVersionCRUD(despues), objetoVersionCRUD(otra))
	crud.Responder("PUT /v1/hist_mst_solicitud_cotizacion/20", http.StatusOK, objetoVersionCRUD(otra))

	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpoActualizacionVersion))
	comprobarStatus(t, err, http.StatusConflict)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("escrituras = %v, se esperaba ninguna", escrituras)
	}
}

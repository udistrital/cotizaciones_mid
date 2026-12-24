package services

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

// Escrituras que una apertura sin clasificación ni compensación puede hacer. Las
// pruebas de relaciones comprueban que no aparezcan otras, como escrituras de ítems
// o borrados de relaciones de la vigente.
var escriturasPermitidasApertura = map[string]bool{
	"POST /v1/hist_mst_solicitud_cotizacion":             true,
	"POST /v1/hist_mst_solicitud_cotizacion_estado_hist": true,
	"POST /v1/rel_hist_mst_det_solicitud_cotizacion":     true,
	"PUT /v1/hist_mst_solicitud_cotizacion/30":           true,
}

// comprobarSoloEscriturasPermitidas falla si la apertura escribió algo que no
// corresponde a crear la versión, su historial, sus relaciones o su clasificación.
func comprobarSoloEscriturasPermitidas(t *testing.T, escrituras []string) {
	t.Helper()
	for _, escritura := range escrituras {
		if !escriturasPermitidasApertura[escritura] {
			t.Fatalf("escritura inesperada %q en la apertura: %v", escritura, escrituras)
		}
	}
}

// comprobarRelacionCopiada verifica el cuerpo de una relación creada por la copia.
func comprobarRelacionCopiada(t *testing.T, cuerpo map[string]any, detalleID float64) {
	t.Helper()
	comprobarCampoEnviado(t, cuerpo, "MaestroId", map[string]any{"Id": float64(idAbiertaModificacionPrueba)})
	comprobarCampoEnviado(t, cuerpo, "DetalleId", map[string]any{"Id": detalleID})
	comprobarCampoEnviado(t, cuerpo, "UsuarioCreacionId", float64(77))
}

// --- Copia de relaciones (subgrupo 2.3) ---

func TestAbrirCopiaUnaRelacionPorCadaRelacionActivaDeLaVigente(t *testing.T) {
	crud := prepararCreacion(t,
		relacionJSON(9101, idVigenteModificacionPrueba, 101, true),
		relacionJSON(9102, idVigenteModificacionPrueba, 102, true),
	)

	if _, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba); err != nil {
		t.Fatalf("Abrir devolvió error: %v", err)
	}

	relaciones := crud.CuerposDe("POST /v1/rel_hist_mst_det_solicitud_cotizacion")
	if len(relaciones) != 2 {
		t.Fatalf("se crearon %d relaciones, se esperaban 2 (una por cada relación activa de la vigente)", len(relaciones))
	}
	comprobarRelacionCopiada(t, relaciones[0], 101)
	comprobarRelacionCopiada(t, relaciones[1], 102)
	comprobarSoloEscriturasPermitidas(t, crud.Escrituras())
}

func TestAbrirVersionVigenteSinRelacionesNoCreaRelaciones(t *testing.T) {
	crud := prepararCreacion(t)

	if _, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba); err != nil {
		t.Fatalf("Abrir devolvió error: %v", err)
	}

	if relaciones := crud.CuerposDe("POST /v1/rel_hist_mst_det_solicitud_cotizacion"); len(relaciones) != 0 {
		t.Fatalf("se crearon %d relaciones con una vigente sin ítems", len(relaciones))
	}
}

func TestAbrirFalloDeLecturaDeRelacionesDeLaVigenteResponde502SinEscribir(t *testing.T) {
	crud := prepararCreacion(t)
	crud.ResponderConsulta("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		fmt.Sprintf("MaestroId.Id:%d,Activo:true", idVigenteModificacionPrueba),
		http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgConsultarItems)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras sin leer las relaciones de la vigente: %v", escrituras)
	}
}

// --- Compensación (subgrupo 2.3) ---

func TestAbrirFalloAlCrearRelacionResponde502YBorraLogicamenteLaVersion(t *testing.T) {
	crud := prepararCreacion(t, relacionJSON(9101, idVigenteModificacionPrueba, 101, true))
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgAbrirModificacion)

	esperadas := []string{
		"POST /v1/hist_mst_solicitud_cotizacion",
		"POST /v1/hist_mst_solicitud_cotizacion_estado_hist",
		"POST /v1/rel_hist_mst_det_solicitud_cotizacion",
		fmt.Sprintf("DELETE /v1/hist_mst_solicitud_cotizacion/%d", idAbiertaModificacionPrueba),
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, esperadas)
	}
}

func TestAbrirFalloDelBorradoResponde502YUnaNuevaAperturaResponde409(t *testing.T) {
	crud := prepararCreacion(t, relacionJSON(9101, idVigenteModificacionPrueba, 101, true))
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusInternalServerError, `{"Success":false}`)
	crud.Responder(fmt.Sprintf("DELETE /v1/hist_mst_solicitud_cotizacion/%d", idAbiertaModificacionPrueba),
		http.StatusInternalServerError, `{"Success":false}`)

	servicio := servicioModificacionPrueba()
	_, err := servicio.Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgModificacionSinRevertir)

	// La versión quedó activa en Modificando: la siguiente apertura debe rechazarse.
	abierta := versionModificacionJSON(idAbiertaModificacionPrueba, idMstModificacionPrueba, estadoModificandoPrueba, false, true)
	crud.ResponderConsulta("GET /v1/hist_mst_solicitud_cotizacion", fmt.Sprintf("EstadoId:%d", estadoModificandoPrueba),
		http.StatusOK, listaModificacionJSON(abierta))
	escriturasAntes := len(crud.Escrituras())

	_, err = servicio.Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusConflict, msgModificacionAbierta)
	if escrituras := crud.Escrituras(); len(escrituras) != escriturasAntes {
		t.Fatalf("la apertura rechazada escribió: %v", escrituras[escriturasAntes:])
	}
}

func TestAbrirFalloDelHistorialResponde502YBorraLogicamenteLaVersion(t *testing.T) {
	crud := prepararCreacion(t)
	crud.Responder("POST /v1/hist_mst_solicitud_cotizacion_estado_hist", http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgAbrirModificacion)

	esperadas := []string{
		"POST /v1/hist_mst_solicitud_cotizacion",
		"POST /v1/hist_mst_solicitud_cotizacion_estado_hist",
		fmt.Sprintf("DELETE /v1/hist_mst_solicitud_cotizacion/%d", idAbiertaModificacionPrueba),
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras = %v, se esperaban %v", escrituras, esperadas)
	}
}

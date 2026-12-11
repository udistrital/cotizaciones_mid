package services

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

// servicioItemsPrueba crea el servicio de ítems con Borrador resuelto como
// estadoBorradorPrueba.
func servicioItemsPrueba() *DetalleSolicitudService {
	solicitud := NewSolicitudService(
		SolicitudConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT", CodigoEstadoBorrador: "BORRADOR"},
		&resolvedorFalso{id: estadoBorradorPrueba},
	)
	return NewDetalleSolicitudService(solicitud, nil, valorManualPrueba)
}

// comprobarStatus verifica que err sea un SolicitudError con el status dado.
func comprobarStatus(t *testing.T, err error, status int) {
	t.Helper()
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) {
		t.Fatalf("err = %v, se esperaba SolicitudError con status %d", err, status)
	}
	if solicitudErr.StatusCode != status {
		t.Fatalf("status = %d, se esperaba %d (mensaje: %s)", solicitudErr.StatusCode, status, solicitudErr.Message)
	}
}

func TestResolverVersionInexistenteResponde404(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusNotFound, `{"Success":false}`)
	nuevoCRUDRutas(t, crud)

	_, err := servicioItemsPrueba().resolverVersion(context.Background(), 5)
	comprobarStatus(t, err, http.StatusNotFound)
}

func TestResolverVersionInactivaResponde404(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoBorradorPrueba, false, true, "2026-12-10 10:00:00"))
	nuevoCRUDRutas(t, crud)

	_, err := servicioItemsPrueba().resolverVersion(context.Background(), 5)
	comprobarStatus(t, err, http.StatusNotFound)
}

func TestResolverVersionMaestroInactivoResponde404(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoBorradorPrueba, true, true, "2026-12-10 10:00:00"))
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, false))
	nuevoCRUDRutas(t, crud)

	_, err := servicioItemsPrueba().resolverVersion(context.Background(), 5)
	comprobarStatus(t, err, http.StatusNotFound)
}

func TestResolverVersionIdNoPositivoResponde400SinConsultar(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)

	for _, id := range []int{0, -3} {
		_, err := servicioItemsPrueba().resolverVersion(context.Background(), id)
		comprobarStatus(t, err, http.StatusBadRequest)
	}
	if crud.Visitas("GET /v1/hist_mst_solicitud_cotizacion/0") != 0 {
		t.Fatalf("se consultó el CRUD con un identificador no positivo")
	}
}

func TestResolverVersionCRUDCaidoResponde502(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusInternalServerError, `{"Success":false}`)
	nuevoCRUDRutas(t, crud)

	_, err := servicioItemsPrueba().resolverVersion(context.Background(), 5)
	comprobarStatus(t, err, http.StatusBadGateway)
}

func TestResolverVersionAceptaVersionNoVigenteParaLectura(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, 8195, true, false, "2026-12-10 10:00:00"))
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	nuevoCRUDRutas(t, crud)

	version, err := servicioItemsPrueba().resolverVersion(context.Background(), 5)
	if err != nil {
		t.Fatalf("resolverVersion devolvió error: %v", err)
	}
	if version.mstID != 10 || version.hist.Id != 5 {
		t.Fatalf("versión = %+v, se esperaba la 5 de la solicitud 10", version)
	}
}

func TestResolverVersionEscribibleAceptaModificacionEnBorrador(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, estadoBorradorPrueba, true, false, "2026-12-10 10:00:00"))
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	nuevoCRUDRutas(t, crud)

	version, err := servicioItemsPrueba().resolverVersionEscribible(context.Background(), 5)
	if err != nil {
		t.Fatalf("una modificación en Borrador debe ser escribible: %v", err)
	}
	if version.mstID != 10 || version.hist.Id != 5 || version.hist.RegistroActual {
		t.Fatalf("versión = %+v, se esperaba la modificación 5 de la solicitud 10 sin RegistroActual", version)
	}
}

func TestResolverVersionEscribibleFueraDeBorradorResponde409(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/5", http.StatusOK, histJSON(5, 10, 8195, true, true, "2026-12-10 10:00:00"))
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	nuevoCRUDRutas(t, crud)

	_, err := servicioItemsPrueba().resolverVersionEscribible(context.Background(), 5)
	comprobarStatus(t, err, http.StatusConflict)
}

func TestBuscarRelActivoSinRelacionResponde404(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
	nuevoCRUDRutas(t, crud)

	_, err := servicioItemsPrueba().buscarRelActivo(context.Background(), 5, 101)
	comprobarStatus(t, err, http.StatusNotFound)
}

func TestBuscarRelActivoDevuelveLaRelacion(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, listaRelacionesJSON(101))
	nuevoCRUDRutas(t, crud)

	rel, err := servicioItemsPrueba().buscarRelActivo(context.Background(), 5, 101)
	if err != nil {
		t.Fatalf("buscarRelActivo devolvió error: %v", err)
	}
	if rel.DetalleId == nil || rel.DetalleId.Id != 101 {
		t.Fatalf("relación = %+v, se esperaba el ítem 101", rel)
	}
}

// esperarVisita espera hasta que el CRUD simulado reciba una llamada a la clave dada.
func esperarVisita(t *testing.T, crud *crudRutasFalso, clave string) {
	t.Helper()
	limite := time.Now().Add(2 * time.Second)
	for crud.Visitas(clave) == 0 {
		if time.Now().After(limite) {
			t.Fatalf("el CRUD no recibió la llamada %s", clave)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Si el cliente cancela mientras el CRUD responde, el servicio devuelve error
// sin escribir nada.
func TestCancelacionDuranteLecturaNoEscribe(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Bloquear("GET /v1/hist_mst_solicitud_cotizacion/5")
	nuevoCRUDRutas(t, crud)

	ctx, cancelar := context.WithCancel(context.Background())
	resultado := make(chan error, 1)
	go func() {
		_, err := servicioItemsPrueba().resolverVersionEscribible(ctx, 5)
		resultado <- err
	}()
	esperarVisita(t, crud, "GET /v1/hist_mst_solicitud_cotizacion/5")
	cancelar()

	select {
	case err := <-resultado:
		if err == nil {
			t.Fatalf("la lectura cancelada devolvió éxito")
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("la lectura no terminó después de cancelar")
	}
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras después de cancelar: %v", escrituras)
	}
}

package services

import (
	"context"
	"net/http"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	estadoOtroPrueba   = 8195 // distinto de Borrador
	rutaVersionLote    = "GET /v1/hist_mst_solicitud_cotizacion/5"
	rutaItemsLote      = "GET /v1/rel_hist_mst_det_solicitud_cotizacion"
	rutaMaximoLote     = "GET /v1/hist_det_solicitud_cotizacion"
	rutaPostItemLote   = "POST /v1/hist_det_solicitud_cotizacion"
	rutaPutVersionLote = "PUT /v1/hist_mst_solicitud_cotizacion/5"
	listaVaciaLoteJSON = `{"Success":true,"Status":"200","Data":[{}],"Total":0}`
	usuarioCargueLote  = 6635
)

// prepararLote arma el CRUD de la versión 5. La versión responde los estados de
// la secuencia en orden, y el último se repite. Los ítems creados reciben los Id
// 201 y 202.
func prepararLote(t *testing.T, estados ...int) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	versiones := make([]string, len(estados))
	for i, estado := range estados {
		versiones[i] = histJSON(5, 10, estado, true, true, "2026-12-10 10:00:00")
	}
	crud.Secuencia(rutaVersionLote, versiones...)
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Responder(rutaItemsLote, http.StatusOK, listaVaciaLoteJSON)
	crud.Responder(rutaMaximoLote, http.StatusOK, listaVaciaLoteJSON)
	crud.Secuencia(rutaPostItemLote,
		detalleCompletoJSON(201, 1, idBienPrueba, true),
		detalleCompletoJSON(202, 2, idBienPrueba, true))
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusCreated,
		`{"Success":true,"Status":"201","Data":{"Id":9201,"Activo":true}}`)
	crud.Responder(rutaPutVersionLote, http.StatusOK,
		histJSON(5, 10, estados[len(estados)-1], true, true, "2026-12-10 10:00:01"))
	nuevoCRUDRutas(t, crud)
	return crud
}

// cuentaEscrituras cuenta cuántas veces aparece una clave en las escrituras.
func cuentaEscrituras(crud *crudRutasFalso, clave string) int {
	n := 0
	for _, e := range crud.Escrituras() {
		if e == clave {
			n++
		}
	}
	return n
}

// ejecutarLote corre el cargue sobre la versión 5 con los catálogos de prueba.
func ejecutarLote(filas ...filaCargue) (resultadoLote, error) {
	return servicioItemsCodigos().cargarItemsLote(context.Background(), 5, filas, usuarioCargueLote, catalogoCarguePrueba())
}

func TestCargueLoteCreaItemsConIdentificadorConsecutivoYRecalculaUnaVez(t *testing.T) {
	crud := prepararLote(t, estadoBorradorPrueba)

	res, err := ejecutarLote(
		filaCarguePrueba(func(f *filaCargue) { f.Idx = 3 }),
		filaCarguePrueba(func(f *filaCargue) { f.Idx, f.Nombre = 4, "Bien 2" }),
	)
	if err != nil {
		t.Fatalf("cargarItemsLote err = %v", err)
	}
	if len(res.Erroneos) != 0 || len(res.Correctos) != 2 {
		t.Fatalf("resultado = %+v, se esperaban 2 correctos y ningún error", res)
	}
	if res.Correctos[0].DetSolicitudCotizacionId != 1 || res.Correctos[0].HistDetSolicitudCotizacionId != 201 {
		t.Fatalf("primer ítem = %+v", res.Correctos[0])
	}
	if res.Correctos[1].DetSolicitudCotizacionId != 2 || res.Correctos[1].HistDetSolicitudCotizacionId != 202 {
		t.Fatalf("segundo ítem = %+v", res.Correctos[1])
	}
	if tipo := crud.Cuerpo(rutaPostItemLote)["TipoRegistro"]; tipo != models.TipoRegistroCargueMasivo {
		t.Fatalf("TipoRegistro = %v, se esperaba %s", tipo, models.TipoRegistroCargueMasivo)
	}
	if n := cuentaEscrituras(crud, rutaPutVersionLote); n != 1 {
		t.Fatalf("recálculos de la versión = %d, se esperaba 1 al terminar el lote", n)
	}
}

func TestCargueLoteFilaRechazadaNoDetieneLasDemas(t *testing.T) {
	prepararLote(t, estadoBorradorPrueba)

	res, err := ejecutarLote(
		filaCarguePrueba(func(f *filaCargue) { f.Idx, f.Tipo = 3, "Bienes y servicios" }),
		filaCarguePrueba(func(f *filaCargue) { f.Idx = 4 }),
	)
	if err != nil {
		t.Fatalf("cargarItemsLote err = %v", err)
	}
	if len(res.Correctos) != 1 || res.Correctos[0].Idx != 4 || res.Correctos[0].DetSolicitudCotizacionId != 1 {
		t.Fatalf("correctos = %+v, se esperaba la fila 4 con identificador 1", res.Correctos)
	}
	if len(res.Erroneos) != 1 || res.Erroneos[0].Idx != 3 || res.Erroneos[0].Error != motivoTipoNoPermitido {
		t.Fatalf("erróneos = %+v, se esperaba la fila 3 por tipo", res.Erroneos)
	}
}

func TestCargueLoteVersionFueraDeBorradorALaMitadRechazaLasRestantes(t *testing.T) {
	crud := prepararLote(t, estadoBorradorPrueba, estadoBorradorPrueba, estadoOtroPrueba)

	res, err := ejecutarLote(
		filaCarguePrueba(func(f *filaCargue) { f.Idx = 3 }),
		filaCarguePrueba(func(f *filaCargue) { f.Idx = 4 }),
		filaCarguePrueba(func(f *filaCargue) { f.Idx = 5 }),
	)
	if err != nil {
		t.Fatalf("cargarItemsLote err = %v", err)
	}
	if len(res.Correctos) != 1 || res.Correctos[0].Idx != 3 {
		t.Fatalf("correctos = %+v, se esperaba solo la fila 3", res.Correctos)
	}
	if len(res.Erroneos) != 2 {
		t.Fatalf("erróneos = %+v, se esperaban las filas 4 y 5", res.Erroneos)
	}
	for _, e := range res.Erroneos {
		if e.Error != motivoVersionNoBorrador {
			t.Fatalf("motivo de la fila %d = %q, se esperaba %q", e.Idx, e.Error, motivoVersionNoBorrador)
		}
	}
	if n := cuentaEscrituras(crud, rutaPostItemLote); n != 1 {
		t.Fatalf("ítems creados en el CRUD = %d, se esperaba 1", n)
	}
}

func TestCargueLoteFueraDeBorradorAlInicioResponde409SinEscribir(t *testing.T) {
	crud := prepararLote(t, estadoOtroPrueba)

	_, err := ejecutarLote(filaCarguePrueba(nil))
	comprobarStatus(t, err, http.StatusConflict)
	if n := len(crud.Escrituras()); n != 0 {
		t.Fatalf("escrituras = %d, se esperaban 0", n)
	}
}

func TestEstadoRespuestaLote(t *testing.T) {
	casos := []struct {
		nombre     string
		aceptados  int
		rechazados int
		estado     int
	}{
		{"todas las filas aceptadas", 2, 0, http.StatusCreated},
		{"filas aceptadas y rechazadas", 1, 1, http.StatusPartialContent},
		{"ninguna fila aceptada", 0, 2, http.StatusPartialContent},
	}
	for _, c := range casos {
		res := resultadoLote{
			Correctos: make([]resultadoCreado, c.aceptados),
			Erroneos:  make([]resultadoRechazado, c.rechazados),
		}
		if estado := estadoRespuestaLote(res); estado != c.estado {
			t.Fatalf("%s: estado = %d, se esperaba %d", c.nombre, estado, c.estado)
		}
	}
}

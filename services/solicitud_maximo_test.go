package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
)

// itemFixture es un hist_det que el CRUD simulado puede devolver para la
// consulta de identificadores de una solicitud.
type itemFixture struct {
	id     int
	det    int
	mst    int
	activo bool
}

// crudMaximoFalso simula cotizaciones_crud para GET /v1/solicitud/{id}. Filtra
// los hist_det por el Id de MstSolicitudCotizacionId indicado en la consulta,
// como lo hace el CRUD real, y registra la consulta recibida.
type crudMaximoFalso struct {
	mu       sync.Mutex
	items    []itemFixture
	consulta string
	// statusDet es el estado de la consulta de hist_det. Cero equivale a 200.
	statusDet int
	// totalForzado reemplaza el Total devuelto, para simular una lista truncada.
	totalForzado int
}

var patronFiltroMst = regexp.MustCompile(`MstSolicitudCotizacionId\.Id:(\d+)`)

func (f *crudMaximoFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, versionJSON(20, estadoBorradorPrueba))
	case r.Method == http.MethodGet && r.URL.Path == "/v1/mst_solicitud_cotizacion/10":
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, maestroActivo())
	case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_det_solicitud_cotizacion":
		f.consulta = r.URL.Query().Get("query")
		if f.statusDet != 0 && f.statusDet != http.StatusOK {
			w.WriteHeader(f.statusDet)
			_, _ = io.WriteString(w, `{"Success":false,"Status":"500","Data":null}`)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, f.listaFiltrada())
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"Success":false,"Status":"404","Data":null}`)
	}
}

// listaFiltrada arma la respuesta de hist_det con los fixtures de la solicitud
// indicada en la consulta. Sin coincidencias responde [{}] con Total 0, como
// el CRUD real.
func (f *crudMaximoFalso) listaFiltrada() string {
	mst := 0
	if coincidencia := patronFiltroMst.FindStringSubmatch(f.consulta); coincidencia != nil {
		mst, _ = strconv.Atoi(coincidencia[1])
	}
	var registros []string
	for _, item := range f.items {
		if item.mst != mst {
			continue
		}
		registros = append(registros, fmt.Sprintf(
			`{"Id":%d,"DetSolicitudCotizacionId":%d,"MstSolicitudCotizacionId":{"Id":%d},"Activo":%t}`,
			item.id, item.det, item.mst, item.activo))
	}
	if len(registros) == 0 {
		return `{"Success":true,"Status":"200","Data":[{}],"Total":0}`
	}
	total := len(registros)
	if f.totalForzado > 0 {
		total = f.totalForzado
	}
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":[%s],"Total":%d}`,
		strings.Join(registros, ","), total)
}

// Consulta devuelve la última consulta de hist_det recibida.
func (f *crudMaximoFalso) Consulta() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.consulta
}

// nuevoCRUDMaximo levanta el simulado y apunta CotizacionesCrudHost a él.
func nuevoCRUDMaximo(t *testing.T, f *crudMaximoFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String("CotizacionesCrudHost")
	if err := beego.AppConfig.Set("CotizacionesCrudHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar CotizacionesCrudHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("CotizacionesCrudHost", anterior) })
}

// maximoDeDatos lee MaxDetSolicitudCotizacionId del JSON de Data, tal como lo
// recibe el consumidor. El segundo valor indica si el campo está presente.
func maximoDeDatos(t *testing.T, datos models.SolicitudData) (int, bool) {
	t.Helper()
	crudo, err := json.Marshal(datos)
	if err != nil {
		t.Fatalf("no se pudo serializar Data: %v", err)
	}
	var campos map[string]json.RawMessage
	if err := json.Unmarshal(crudo, &campos); err != nil {
		t.Fatalf("Data no es un objeto JSON: %v", err)
	}
	valor, existe := campos["MaxDetSolicitudCotizacionId"]
	if !existe {
		return 0, false
	}
	var maximo int
	if err := json.Unmarshal(valor, &maximo); err != nil {
		t.Fatalf("MaxDetSolicitudCotizacionId no es un entero: %s", valor)
	}
	return maximo, true
}

func TestObtenerIncluyeMaximoDetSolicitudCotizacionId(t *testing.T) {
	crud := &crudMaximoFalso{items: []itemFixture{
		{id: 101, det: 3, mst: 10, activo: true},
		{id: 102, det: 7, mst: 10, activo: false},
		{id: 103, det: 5, mst: 10, activo: true},
	}}
	nuevoCRUDMaximo(t, crud)

	resultado, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	if err != nil {
		t.Fatalf("Obtener devolvió error: %v", err)
	}
	maximo, existe := maximoDeDatos(t, resultado.Data)
	if !existe {
		t.Fatalf("Data no incluye MaxDetSolicitudCotizacionId")
	}
	if maximo != 7 {
		t.Fatalf("MaxDetSolicitudCotizacionId = %d, se esperaba 7 (el máximo incluye el ítem inactivo)", maximo)
	}
	consulta := crud.Consulta()
	if !strings.Contains(consulta, "MstSolicitudCotizacionId.Id:10") {
		t.Fatalf("la consulta %q no filtra por el maestro de la versión", consulta)
	}
	if strings.Contains(consulta, "Activo") {
		t.Fatalf("la consulta %q filtra por estado activo y debe contar todos los ítems", consulta)
	}
}

func TestObtenerMaximoCuentaItemsDeOtraVersionDeLaSolicitud(t *testing.T) {
	crud := &crudMaximoFalso{items: []itemFixture{
		{id: 101, det: 4, mst: 10, activo: true},
		{id: 102, det: 9, mst: 10, activo: true},
	}}
	nuevoCRUDMaximo(t, crud)

	resultado, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	if err != nil {
		t.Fatalf("Obtener devolvió error: %v", err)
	}
	maximo, existe := maximoDeDatos(t, resultado.Data)
	if !existe || maximo != 9 {
		t.Fatalf("MaxDetSolicitudCotizacionId = %d (presente %t), se esperaba 9", maximo, existe)
	}
}

func TestObtenerMaximoIgnoraItemsDeOtraSolicitud(t *testing.T) {
	crud := &crudMaximoFalso{items: []itemFixture{
		{id: 201, det: 20, mst: 11, activo: true},
		{id: 202, det: 4, mst: 10, activo: true},
	}}
	nuevoCRUDMaximo(t, crud)

	resultado, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	if err != nil {
		t.Fatalf("Obtener devolvió error: %v", err)
	}
	maximo, existe := maximoDeDatos(t, resultado.Data)
	if !existe || maximo != 4 {
		t.Fatalf("MaxDetSolicitudCotizacionId = %d (presente %t), se esperaba 4: el ítem 20 es de otra solicitud", maximo, existe)
	}
}

func TestObtenerMaximoSinItemsEsCero(t *testing.T) {
	crud := &crudMaximoFalso{}
	nuevoCRUDMaximo(t, crud)

	resultado, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	if err != nil {
		t.Fatalf("Obtener devolvió error: %v", err)
	}
	maximo, existe := maximoDeDatos(t, resultado.Data)
	if !existe {
		t.Fatalf("Data no incluye MaxDetSolicitudCotizacionId sin ítems")
	}
	if maximo != 0 {
		t.Fatalf("MaxDetSolicitudCotizacionId = %d, se esperaba 0", maximo)
	}
}

func TestObtenerMaximoCRUDCaidoResponde502(t *testing.T) {
	crud := &crudMaximoFalso{
		items:     []itemFixture{{id: 101, det: 3, mst: 10, activo: true}},
		statusDet: http.StatusInternalServerError,
	}
	nuevoCRUDMaximo(t, crud)

	_, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgConsultarSolicitud)
}

func TestObtenerMaximoListaTruncadaResponde502(t *testing.T) {
	// El CRUD indica más registros de los que devuelve: el máximo podría estar
	// en los que faltan, así que no se responde con un valor incompleto.
	crud := &crudMaximoFalso{
		items:        []itemFixture{{id: 101, det: 3, mst: 10, activo: true}},
		totalForzado: 1500,
	}
	nuevoCRUDMaximo(t, crud)

	_, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgConsultarSolicitud)
}

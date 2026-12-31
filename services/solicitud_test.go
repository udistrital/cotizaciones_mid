package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	estadoBorradorPrueba    = 8194
	estadoModificandoPrueba = 8461
	estadoRevisionPrueba    = 8462
	estadoCanceladaPrueba   = 8196
)

// crudFalso simula cotizaciones_crud y registra lo que recibe.
type crudFalso struct {
	mu sync.Mutex

	statusMaestro int
	cuerpoMaestro string

	statusHist int
	cuerpoHist string
	histID     int

	statusPostMaestro int
	cuerpoPostMaestro string
	statusPostHist    int
	cuerpoPostHist    string
	statusPostEstado  int
	cuerpoPostEstado  string

	statusPut    int
	cuerpoPut    string
	statusDelete int
	cuerpoDelete string

	postMaestro         map[string]any
	postHist            map[string]any
	postEstado          map[string]any
	putHist             map[string]any
	rutaPut             string
	queryHist           string
	llamadasPostMaestro int
	llamadasPostHist    int
	llamadasPostEstado  int
	llamadasPut         int
	llamadasDelete      int
}

func (f *crudFalso) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.postMaestro = nil
	f.postHist = nil
	f.postEstado = nil
	f.putHist = nil
	f.rutaPut = ""
	f.queryHist = ""
	f.llamadasPostMaestro = 0
	f.llamadasPostHist = 0
	f.llamadasPostEstado = 0
	f.llamadasPut = 0
	f.llamadasDelete = 0
}

func (f *crudFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/mst_solicitud_cotizacion/"):
		w.WriteHeader(f.statusMaestro)
		_, _ = io.WriteString(w, f.cuerpoMaestro)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
		f.queryHist = r.URL.Query().Get("query")
		// Cuando la prueba registra una versión concreta, la lista solo la
		// devuelve si el filtro Id coincide. Así se distingue la versión de
		// la raíz en los casos en que no coinciden.
		if f.histID > 0 && !strings.Contains(f.queryHist, fmt.Sprintf("Id:%d", f.histID)) {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"Success":true,"Status":"200","Data":[],"Total":0}`)
			return
		}
		w.WriteHeader(f.statusHist)
		_, _ = io.WriteString(w, f.cuerpoHist)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_det_solicitud_cotizacion":
		// Sin ítems: el cálculo del máximo recibe una lista vacía, como el CRUD real.
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/hist_mst_solicitud_cotizacion/"):
		// Lectura por Id: devuelve el primer objeto de cuerpoHist en forma de objeto.
		w.WriteHeader(f.statusHist)
		_, _ = io.WriteString(w, objetoDesdeLista(f.cuerpoHist))
	case r.Method == http.MethodPost && r.URL.Path == "/v1/mst_solicitud_cotizacion":
		f.llamadasPostMaestro++
		_ = json.NewDecoder(r.Body).Decode(&f.postMaestro)
		w.WriteHeader(f.statusPostMaestro)
		_, _ = io.WriteString(w, f.cuerpoPostMaestro)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
		f.llamadasPostHist++
		_ = json.NewDecoder(r.Body).Decode(&f.postHist)
		w.WriteHeader(f.statusPostHist)
		_, _ = io.WriteString(w, f.cuerpoPostHist)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion_estado_hist":
		f.llamadasPostEstado++
		_ = json.NewDecoder(r.Body).Decode(&f.postEstado)
		w.WriteHeader(f.statusPostEstado)
		_, _ = io.WriteString(w, f.cuerpoPostEstado)
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/hist_mst_solicitud_cotizacion/"):
		f.llamadasPut++
		f.rutaPut = r.URL.Path
		cuerpo, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(cuerpo, &f.putHist)
		if f.statusPut == 0 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"Success":true,"Status":"200","Data":` + string(cuerpo) + `}`))
			return
		}
		w.WriteHeader(f.statusPut)
		_, _ = io.WriteString(w, f.cuerpoPut)
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/mst_solicitud_cotizacion/"):
		f.llamadasDelete++
		w.WriteHeader(f.statusDelete)
		_, _ = io.WriteString(w, f.cuerpoDelete)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"Success":false,"Status":"404","Data":null}`)
	}
}

func nuevoCRUDFalso(t *testing.T, f *crudFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)

	anterior, _ := beego.AppConfig.String("CotizacionesCrudHost")
	if err := beego.AppConfig.Set("CotizacionesCrudHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar CotizacionesCrudHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("CotizacionesCrudHost", anterior) })
}

type resolvedorFalso struct {
	id        int
	porCodigo map[string]int
	err       error
}

func (r *resolvedorFalso) ResolverPorCodigo(_ context.Context, _, codigo string) (int, error) {
	if r.porCodigo != nil {
		if valor, ok := r.porCodigo[codigo]; ok {
			return valor, nil
		}
	}
	return r.id, r.err
}

func nuevoServicioPrueba() *SolicitudService {
	return NewSolicitudService(
		SolicitudConfig{
			TipoParametroEstadoSolicitud: "EST_SOL_COT",
			CodigoEstadoBorrador:         "BORRADOR_COT",
			CodigoEstadoCancelada:        "CANCELADA_COT",
		},
		&resolvedorFalso{
			id: estadoBorradorPrueba,
			porCodigo: map[string]int{
				"BORRADOR_COT":        estadoBorradorPrueba,
				"MODIFICANDO_SOL_COT": estadoModificandoPrueba,
				"CANCELADA_COT":       estadoCanceladaPrueba,
			},
		},
	)
}

func ptrInt(valor int) *int         { return &valor }
func ptrInt16(valor int16) *int16   { return &valor }
func ptrTexto(valor string) *string { return &valor }

func creacionValida() models.SolicitudCreacion {
	return models.SolicitudCreacion{
		UsuarioCreacionId: ptrInt(100),
		Vigencia:          ptrInt16(2026),
		UnidadEjecutoraId: ptrInt(1),
		NumeroNecesidad:   ptrTexto("NEC-2026-00412"),
		Titulo:            ptrTexto("Adquisición de servidores y componentes de red"),
		Objetivo:          ptrTexto("Objetivo del paso 1"),
		Requisitos:        ptrTexto("Requisitos del paso 1"),
		Observaciones:     ptrTexto("Observaciones del paso 1"),
		PlazoEjecucion:    ptrTexto("45 días calendario"),
	}
}

func maestroActivo() string {
	return `{"Success":true,"Status":"200","Message":"Request successful","Data":{"Id":10,"Activo":true}}`
}

func versionJSON(histID, estadoID int) string {
	return versionJSONConOrdenador(histID, estadoID, "292829")
}

func versionJSONSinOrdenador(histID, estadoID int) string {
	return versionJSONConOrdenador(histID, estadoID, "null")
}

func versionJSONConOrdenador(histID, estadoID int, ordenador string) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Message":"Request successful","Data":[{
		"Id":%d,
		"MstSolicitudCotizacionId":{"Id":10,"Activo":true},
		"Vigencia":2026,
		"EstadoId":%d,
		"UnidadEjecutoraId":1,
		"NumeroNecesidad":412,
		"Titulo":"Titulo",
		"FechaApertura":null,
		"FechaCierre":null,
		"Objetivo":"Objetivo viejo",
		"Requisitos":"Req",
		"Observaciones":"Obs",
		"OrdenadorGastoId":%s,
		"DependenciaSolicitanteId":null,
		"DependenciaDestinoId":null,
		"CriterioSeleccion":null,
		"PlanAccion":null,
		"RegistroActual":true,
		"Activo":true,
		"FechaCreacion":"2026-01-01T00:00:00-05:00",
		"UsuarioCreacionId":100
	}],"Total":1}`, histID, estadoID, ordenador)
}

// versionJSONConFlags permite probar versiones históricas o inactivas.
// objetoDesdeLista toma el primer objeto de una respuesta de lista del CRUD y lo
// devuelve como respuesta de lectura por Id. Sin objetos responde 404.
func objetoDesdeLista(lista string) string {
	var respuesta struct {
		Data []json.RawMessage `json:"Data"`
	}
	if err := json.Unmarshal([]byte(lista), &respuesta); err != nil || len(respuesta.Data) == 0 {
		return `{"Success":false,"Status":"404","Data":null}`
	}
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":%s}`, respuesta.Data[0])
}

func versionJSONConFlags(histID, estadoID int, registroActual, activo bool) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Message":"Request successful","Data":[{
		"Id":%d,
		"MstSolicitudCotizacionId":{"Id":10,"Activo":true},
		"Vigencia":2026,
		"EstadoId":%d,
		"UnidadEjecutoraId":1,
		"NumeroNecesidad":412,
		"Titulo":"Titulo",
		"FechaApertura":null,
		"FechaCierre":null,
		"Objetivo":"Objetivo viejo",
		"Requisitos":"Req",
		"Observaciones":"Obs",
		"OrdenadorGastoId":292829,
		"DependenciaSolicitanteId":null,
		"DependenciaDestinoId":null,
		"CriterioSeleccion":null,
		"PlanAccion":null,
		"RegistroActual":%t,
		"Activo":%t,
		"FechaCreacion":"2026-01-01T00:00:00-05:00",
		"UsuarioCreacionId":100
	}],"Total":1}`, histID, estadoID, registroActual, activo)
}

func crudCreacionExitosa() *crudFalso {
	return &crudFalso{
		statusMaestro:     http.StatusOK,
		cuerpoMaestro:     maestroActivo(),
		statusPostMaestro: http.StatusCreated,
		cuerpoPostMaestro: `{"Success":true,"Status":"201","Data":{"Id":10,"Activo":true}}`,
		statusPostHist:    http.StatusCreated,
		cuerpoPostHist:    `{"Success":true,"Status":"201","Data":{"Id":20,"MstSolicitudCotizacionId":{"Id":10},"Vigencia":2026,"EstadoId":8194,"RegistroActual":true,"Activo":true,"Titulo":"Titulo"}}`,
		statusPostEstado:  http.StatusCreated,
		cuerpoPostEstado:  `{"Success":true,"Status":"201","Data":{"Id":30}}`,
		statusDelete:      http.StatusOK,
		cuerpoDelete:      `{"Success":true,"Status":"200","Data":{"Id":10,"Activo":false}}`,
	}
}

func esperarErrorSolicitud(t *testing.T, err error, status int, mensaje string) {
	t.Helper()
	if err == nil {
		t.Fatalf("se esperaba error (%d, %q)", status, mensaje)
	}
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) {
		t.Fatalf("se esperaba *SolicitudError, se obtuvo %T: %v", err, err)
	}
	if solicitudErr.StatusCode != status || solicitudErr.Message != mensaje {
		t.Fatalf("error = (%d, %q), se esperaba (%d, %q)",
			solicitudErr.StatusCode, solicitudErr.Message, status, mensaje)
	}
}

func TestCrearSolicitudExitosa(t *testing.T) {
	crud := crudCreacionExitosa()
	nuevoCRUDFalso(t, crud)

	resultado, err := nuevoServicioPrueba().Crear(context.Background(), creacionValida())
	if err != nil {
		t.Fatalf("Crear devolvió error: %v", err)
	}
	if resultado.Parcial {
		t.Fatal("no se esperaba una operación parcial")
	}
	if resultado.Data.Id != 20 || resultado.Data.SolicitudId != 10 ||
		resultado.Data.VersionId == nil || *resultado.Data.VersionId != 20 {
		t.Fatalf("Data = %+v, se esperaban Id=20, SolicitudId=10 y VersionId=20", resultado.Data)
	}
	if resultado.Data.EstadoId != estadoBorradorPrueba || resultado.Data.Estado != "BORRADOR_COT" {
		t.Fatalf("estado = (%d, %q)", resultado.Data.EstadoId, resultado.Data.Estado)
	}
	if crud.llamadasPostMaestro != 1 || crud.llamadasPostHist != 1 || crud.llamadasPostEstado != 1 {
		t.Fatalf("llamadas = maestro %d, hist %d, estado %d",
			crud.llamadasPostMaestro, crud.llamadasPostHist, crud.llamadasPostEstado)
	}
	if crud.postHist["EstadoId"] != float64(estadoBorradorPrueba) ||
		crud.postHist["RegistroActual"] != true ||
		crud.postHist["UsuarioCreacionId"] != float64(100) {
		t.Fatalf("payload de versión inesperado: %v", crud.postHist)
	}
	if crud.postHist["NumeroNecesidad"] != float64(412) {
		t.Fatalf("NumeroNecesidad = %v, se esperaba 412", crud.postHist["NumeroNecesidad"])
	}
	fk, ok := crud.postHist["MstSolicitudCotizacionId"].(map[string]any)
	if !ok || fk["Id"] != float64(10) {
		t.Fatalf("MstSolicitudCotizacionId = %v", crud.postHist["MstSolicitudCotizacionId"])
	}
	if crud.postEstado["EstadoHistId"] != float64(estadoBorradorPrueba) ||
		crud.postEstado["ResponsableTerceroId"] != float64(100) {
		t.Fatalf("payload de estado inesperado: %v", crud.postEstado)
	}
}

func TestCrearSolicitudCompensaSinVersion(t *testing.T) {
	crud := crudCreacionExitosa()
	crud.statusPostHist = http.StatusInternalServerError
	crud.cuerpoPostHist = `{"Success":false,"Status":"500","Data":null}`
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().Crear(context.Background(), creacionValida())
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgCrearSolicitud)
	if crud.llamadasDelete != 1 {
		t.Fatalf("llamadasDelete = %d, se esperaba 1", crud.llamadasDelete)
	}
}

func TestCrearSolicitudParcialSinVersion(t *testing.T) {
	crud := crudCreacionExitosa()
	crud.statusPostHist = http.StatusInternalServerError
	crud.cuerpoPostHist = `{"Success":false,"Status":"500","Data":null}`
	crud.statusDelete = http.StatusInternalServerError
	crud.cuerpoDelete = `{"Success":false,"Status":"500","Data":null}`
	nuevoCRUDFalso(t, crud)

	resultado, err := nuevoServicioPrueba().Crear(context.Background(), creacionValida())
	if err != nil {
		t.Fatalf("Crear devolvió error: %v", err)
	}
	if !resultado.Parcial || resultado.Data.Id != 0 || resultado.Data.SolicitudId != 10 ||
		resultado.Data.VersionId != nil {
		t.Fatalf("resultado parcial inesperado: %+v", resultado)
	}
	if len(resultado.Avisos) != 1 || resultado.Avisos[0].Kind != "partial_creation" {
		t.Fatalf("avisos inesperados: %+v", resultado.Avisos)
	}
}

func TestCrearSolicitudParcialSinEstado(t *testing.T) {
	crud := crudCreacionExitosa()
	crud.statusPostEstado = http.StatusInternalServerError
	crud.cuerpoPostEstado = `{"Success":false,"Status":"500","Data":null}`
	nuevoCRUDFalso(t, crud)

	resultado, err := nuevoServicioPrueba().Crear(context.Background(), creacionValida())
	if err != nil {
		t.Fatalf("Crear devolvió error: %v", err)
	}
	if !resultado.Parcial || resultado.Data.Id != 20 || resultado.Data.SolicitudId != 10 ||
		resultado.Data.VersionId == nil || *resultado.Data.VersionId != 20 {
		t.Fatalf("resultado parcial inesperado: %+v", resultado)
	}
	if len(resultado.Avisos) != 1 || resultado.Avisos[0].Kind != "partial_creation" {
		t.Fatalf("avisos inesperados: %+v", resultado.Avisos)
	}
}

func TestCrearSolicitudSinNumeroNecesidad(t *testing.T) {
	casos := []struct {
		nombre string
		numero *string
	}{
		{"nulo", nil},
		{"vacío", ptrTexto("   ")},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudCreacionExitosa()
			nuevoCRUDFalso(t, crud)

			entrada := creacionValida()
			entrada.NumeroNecesidad = c.numero
			_, err := nuevoServicioPrueba().Crear(context.Background(), entrada)
			esperarErrorSolicitud(t, err, http.StatusBadRequest, msgNumeroNecesidadObligatorio)
			if crud.llamadasPostMaestro != 0 {
				t.Fatalf("no se esperaban escrituras, se hicieron %d", crud.llamadasPostMaestro)
			}
		})
	}
}

func TestCrearSolicitudNumeroNecesidadInvalido(t *testing.T) {
	crud := crudCreacionExitosa()
	nuevoCRUDFalso(t, crud)

	entrada := creacionValida()
	entrada.NumeroNecesidad = ptrTexto("NO-ES-NUMERO")
	_, err := nuevoServicioPrueba().Crear(context.Background(), entrada)
	esperarErrorSolicitud(t, err, http.StatusBadRequest, msgNumeroNecesidad)
	if crud.llamadasPostMaestro != 0 {
		t.Fatalf("no se esperaban escrituras, se hicieron %d", crud.llamadasPostMaestro)
	}
}

func cuerpoPaso2() []byte {
	return []byte(`{
		"UsuarioModificacionId": 200,
		"DependenciaSolicitanteId": 11,
		"DependenciaDestinoId": 12,
		"FechaApertura": "2026-03-02",
		"FechaCierre": "2026-03-23",
		"CriterioSeleccion": "<p>criterio suficiente</p>",
		"PlanAccion": "<p>plan de acción suficiente</p>",
		"OrdenadorGastoId": 292829
	}`)
}

func cuerpoPaso2SinOrdenador() []byte {
	return []byte(`{
		"UsuarioModificacionId": 200,
		"DependenciaSolicitanteId": 11,
		"DependenciaDestinoId": 12,
		"FechaApertura": "2026-03-02",
		"FechaCierre": "2026-03-23",
		"CriterioSeleccion": "<p>criterio suficiente</p>",
		"PlanAccion": "<p>plan de acción suficiente</p>"
	}`)
}

func TestActualizarSolicitudExitosa(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	resultado, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpoPaso2())
	if err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if resultado.Data.Id != 20 || resultado.Data.SolicitudId != 10 ||
		resultado.Data.VersionId == nil || *resultado.Data.VersionId != 20 {
		t.Fatalf("Data = %+v, se esperaban Id=20, SolicitudId=10 y VersionId=20", resultado.Data)
	}
	if crud.rutaPut != "/v1/hist_mst_solicitud_cotizacion/20" {
		t.Fatalf("rutaPut = %q", crud.rutaPut)
	}
	if crud.putHist["Id"] != float64(20) ||
		crud.putHist["EstadoId"] != float64(estadoBorradorPrueba) ||
		crud.putHist["RegistroActual"] != true ||
		crud.putHist["Activo"] != true {
		t.Fatalf("payload PUT inesperado: %v", crud.putHist)
	}
	if crud.putHist["UsuarioCreacionId"] != float64(100) ||
		crud.putHist["FechaCreacion"] != "2026-01-01T00:00:00-05:00" {
		t.Fatalf("auditoría no preservada: %v", crud.putHist)
	}
	if crud.putHist["UsuarioModificacionId"] != float64(200) {
		t.Fatalf("UsuarioModificacionId = %v", crud.putHist["UsuarioModificacionId"])
	}
	if crud.putHist["Objetivo"] != "Objetivo viejo" {
		t.Fatalf("Objetivo omitido no se conservó: %v", crud.putHist["Objetivo"])
	}
	if crud.putHist["DependenciaSolicitanteId"] != float64(11) ||
		crud.putHist["DependenciaDestinoId"] != float64(12) {
		t.Fatalf("dependencias no persistidas: %v", crud.putHist)
	}
	fk, ok := crud.putHist["MstSolicitudCotizacionId"].(map[string]any)
	if !ok || fk["Id"] != float64(10) {
		t.Fatalf("MstSolicitudCotizacionId = %v", crud.putHist["MstSolicitudCotizacionId"])
	}
	if !strings.Contains(crud.queryHist, "Id:20") ||
		strings.Contains(crud.queryHist, "MstSolicitudCotizacionId") {
		t.Fatalf("query de versión inesperada: %s", crud.queryHist)
	}
}

func TestActualizarSolicitudNullLimpia(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{
		"UsuarioModificacionId": 200,
		"DependenciaSolicitanteId": 11,
		"DependenciaDestinoId": 12,
		"FechaApertura": "2026-03-02",
		"FechaCierre": "2026-03-23",
		"CriterioSeleccion": "<p>criterio suficiente</p>",
		"PlanAccion": "<p>plan de acción suficiente</p>",
		"Objetivo": null
	}`)
	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpo); err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if valor, existe := crud.putHist["Objetivo"]; !existe || valor != nil {
		t.Fatalf("Objetivo = %v (existe=%v), se esperaba null", valor, existe)
	}
}

func TestActualizarSolicitudPaso2ParcialSinOrdenador(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSONSinOrdenador(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	// El paso 2 parcial se puede guardar aunque aún no tenga ordenador del
	// gasto: la exigencia completa se evaluará al radicar/avanzar en el MF.
	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpoPaso2SinOrdenador()); err != nil {
		t.Fatalf("Actualizar parcial devolvió error: %v", err)
	}
	if crud.llamadasPut != 1 {
		t.Fatalf("se esperaba un PUT, se hicieron %d", crud.llamadasPut)
	}
}

func TestActualizarSolicitudConOrdenador(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSONSinOrdenador(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpoPaso2()); err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if crud.putHist["OrdenadorGastoId"] != float64(292829) {
		t.Fatalf("OrdenadorGastoId = %v, se esperaba 292829", crud.putHist["OrdenadorGastoId"])
	}
}

func TestActualizarSolicitudConservaOrdenador(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpoPaso2SinOrdenador()); err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if crud.putHist["OrdenadorGastoId"] != float64(292829) {
		t.Fatalf("OrdenadorGastoId = %v, se esperaba conservar 292829", crud.putHist["OrdenadorGastoId"])
	}
}

func TestActualizarSolicitudEditaPaso1(t *testing.T) {
	casos := []struct {
		nombre string
		cuerpo string
		campo  string
		valor  any
	}{
		{
			"Vigencia",
			`{"UsuarioModificacionId":200,"Vigencia":2027}`,
			"Vigencia", float64(2027),
		},
		{
			"UnidadEjecutoraId",
			`{"UsuarioModificacionId":200,"UnidadEjecutoraId":8455}`,
			"UnidadEjecutoraId", float64(8455),
		},
		{
			"NumeroNecesidad",
			`{"UsuarioModificacionId":200,"NumeroNecesidad":"NEC-2026-99999"}`,
			"NumeroNecesidad", float64(99999),
		},
		{
			"Titulo",
			`{"UsuarioModificacionId":200,"Titulo":"Otro título"}`,
			"Titulo", "Otro título",
		},
		{
			"Objetivo",
			`{"UsuarioModificacionId":200,"Objetivo":"Nuevo objetivo"}`,
			"Objetivo", "Nuevo objetivo",
		},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := &crudFalso{
				statusMaestro: http.StatusOK,
				cuerpoMaestro: maestroActivo(),
				statusHist:    http.StatusOK,
				cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
			}
			nuevoCRUDFalso(t, crud)

			if _, err := nuevoServicioPrueba().Actualizar(
				context.Background(), 20, []byte(c.cuerpo)); err != nil {
				t.Fatalf("Actualizar devolvió error: %v", err)
			}
			if crud.llamadasPut != 1 {
				t.Fatalf("se esperaba un PUT, se hicieron %d", crud.llamadasPut)
			}
			if crud.putHist[c.campo] != c.valor {
				t.Fatalf("%s = %v, se esperaba %v", c.campo, crud.putHist[c.campo], c.valor)
			}
		})
	}
}

func TestActualizarSolicitudVigenciaNula(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{"UsuarioModificacionId":200,"Vigencia":null}`)
	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpo)
	esperarErrorSolicitud(t, err, http.StatusBadRequest, msgVigenciaInvalida)
	if crud.llamadasPut != 0 {
		t.Fatalf("no se esperaba PUT, se hicieron %d", crud.llamadasPut)
	}
}

func TestActualizarSolicitudPaso1ParcialSinPaso2(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{"UsuarioModificacionId":200,"Titulo":"Titulo parcial"}`)
	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpo); err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if crud.llamadasPut != 1 {
		t.Fatalf("se esperaba un PUT, se hicieron %d", crud.llamadasPut)
	}
	if crud.putHist["Titulo"] != "Titulo parcial" {
		t.Fatalf("Titulo = %v", crud.putHist["Titulo"])
	}
}

func TestActualizarSolicitudPaso2ActualizaPaso1(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{
		"UsuarioModificacionId": 200,
		"DependenciaSolicitanteId": 11,
		"DependenciaDestinoId": 12,
		"FechaApertura": "2026-03-02",
		"FechaCierre": "2026-03-23",
		"CriterioSeleccion": "<p>criterio suficiente</p>",
		"PlanAccion": "<p>plan de acción suficiente</p>",
		"OrdenadorGastoId": 292830,
		"Vigencia": 2027,
		"UnidadEjecutoraId": 8455,
		"NumeroNecesidad": "NEC-2026-99999",
		"Titulo": "Titulo corregido"
	}`)
	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpo); err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if crud.putHist["Vigencia"] != float64(2027) ||
		crud.putHist["UnidadEjecutoraId"] != float64(8455) ||
		crud.putHist["NumeroNecesidad"] != float64(99999) ||
		crud.putHist["Titulo"] != "Titulo corregido" {
		t.Fatalf("paso 1 no actualizado: %v", crud.putHist)
	}
}

func TestActualizarSolicitudSinPlanAccion(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{
		"UsuarioModificacionId": 200,
		"DependenciaSolicitanteId": 11,
		"DependenciaDestinoId": 12,
		"FechaApertura": "2026-03-02",
		"FechaCierre": "2026-03-23",
		"CriterioSeleccion": "<p>criterio suficiente</p>",
		"OrdenadorGastoId": 292829
	}`)
	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpo); err != nil {
		t.Fatalf("Actualizar devolvió error sin plan de acción: %v", err)
	}
	if crud.llamadasPut != 1 {
		t.Fatalf("se esperaba un PUT, se hicieron %d", crud.llamadasPut)
	}
}

func TestActualizarSolicitudIDsOpcionalesInvalidos(t *testing.T) {
	casos := []struct {
		campo string
		valor int
	}{
		{"ResponsableTerceroId", -1},
		{"MedioPagoId", 0},
		{"MetodoSeleccionId", -2},
		{"TipoContratoId", -1},
	}
	for _, c := range casos {
		t.Run(c.campo, func(t *testing.T) {
			crud := &crudFalso{
				statusMaestro: http.StatusOK,
				cuerpoMaestro: maestroActivo(),
				statusHist:    http.StatusOK,
				cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
			}
			nuevoCRUDFalso(t, crud)

			cuerpo := strings.Replace(
				string(cuerpoPaso2()),
				"}",
				fmt.Sprintf(",%q:%d}", c.campo, c.valor),
				1,
			)
			_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpo))
			esperarErrorSolicitud(t, err, http.StatusBadRequest,
				c.campo+" debe ser un entero positivo")
			if crud.llamadasPut != 0 {
				t.Fatalf("no se esperaba PUT, se hicieron %d", crud.llamadasPut)
			}
		})
	}
}

func TestActualizarSolicitudNoBorrador(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, 9999),
	}
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpoPaso2())
	esperarErrorSolicitud(t, err, http.StatusConflict, msgSolicitudNoBorrador)
	if crud.llamadasPut != 0 {
		t.Fatalf("no se esperaba PUT, se hicieron %d", crud.llamadasPut)
	}
}

func TestActualizarSolicitudVersionNoExiste(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    `{"Success":true,"Status":"200","Data":[],"Total":0}`,
	}
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpoPaso2())
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgVersionNoExiste)
}

func TestActualizarSolicitudVersionNoVigenteBorrador(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSONConFlags(20, estadoBorradorPrueba, false, true),
	}
	nuevoCRUDFalso(t, crud)

	if _, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpoPaso2()); err != nil {
		t.Fatalf("una versión en Borrador no vigente debe actualizarse: %v", err)
	}
	if registro, ok := crud.putHist["RegistroActual"].(bool); !ok || registro {
		t.Fatalf("RegistroActual enviado = %v, se esperaba false conservado", crud.putHist["RegistroActual"])
	}
}

func TestActualizarSolicitudInactiva(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSONConFlags(20, estadoBorradorPrueba, true, false),
	}
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpoPaso2())
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgVersionNoExiste)
}

func TestActualizarSolicitudNoAceptaRaiz(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
		histID:        20,
	}
	nuevoCRUDFalso(t, crud)

	// La raíz (10) no es una versión: el path debe usar el Id 20.
	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 10, cuerpoPaso2())
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgVersionNoExiste)
	if crud.llamadasPut != 0 {
		t.Fatalf("no se esperaba PUT, se hicieron %d", crud.llamadasPut)
	}
}

func TestActualizarSolicitudFechaInvalida(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{
		"UsuarioModificacionId": 200,
		"DependenciaSolicitanteId": 11,
		"DependenciaDestinoId": 12,
		"FechaApertura": "2026-13-02",
		"FechaCierre": "2026-03-23",
		"CriterioSeleccion": "<p>criterio suficiente</p>",
		"PlanAccion": "<p>plan de acción suficiente</p>"
	}`)
	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpo)
	esperarErrorSolicitud(t, err, http.StatusBadRequest, msgFechaInvalida)
	if crud.llamadasPut != 0 {
		t.Fatalf("no se esperaba PUT, se hicieron %d", crud.llamadasPut)
	}
}

func TestActualizarSolicitudCierreAnterior(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{
		"UsuarioModificacionId": 200,
		"DependenciaSolicitanteId": 11,
		"DependenciaDestinoId": 12,
		"FechaApertura": "2026-03-23",
		"FechaCierre": "2026-03-02",
		"CriterioSeleccion": "<p>criterio suficiente</p>",
		"PlanAccion": "<p>plan de acción suficiente</p>"
	}`)
	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpo)
	esperarErrorSolicitud(t, err, http.StatusBadRequest, msgCierreMenor)
}

func TestActualizarSolicitudCampoDesconocido(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{
		"UsuarioModificacionId": 200,
		"UsuarioCreacionId": 100,
		"DependenciaSolicitanteId": 11,
		"DependenciaDestinoId": 12,
		"FechaApertura": "2026-03-02",
		"FechaCierre": "2026-03-23",
		"CriterioSeleccion": "<p>criterio suficiente</p>",
		"PlanAccion": "<p>plan de acción suficiente</p>"
	}`)
	_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpo)
	esperarErrorSolicitud(t, err, http.StatusBadRequest,
		"La petición no es un JSON válido o contiene campos no permitidos")
	if crud.llamadasPut != 0 {
		t.Fatalf("no se esperaba PUT, se hicieron %d", crud.llamadasPut)
	}
}

// La clasificación de la solicitud vive en el CRUD y la gestiona el MID al
// administrar ítems (#90/#93). No es un campo de entrada de los pasos 1 y 2.
func TestActualizarSolicitudRechazaClasificacionBienServicio(t *testing.T) {
	for _, campo := range []string{"TipoBienServicioId", "TipoNecesidadId"} {
		t.Run(campo, func(t *testing.T) {
			crud := &crudFalso{
				statusMaestro: http.StatusOK,
				cuerpoMaestro: maestroActivo(),
				statusHist:    http.StatusOK,
				cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
			}
			nuevoCRUDFalso(t, crud)

			cuerpo := fmt.Sprintf(`{
				"UsuarioModificacionId": 200,
				"DependenciaSolicitanteId": 11,
				"DependenciaDestinoId": 12,
				"FechaApertura": "2026-03-02",
				"FechaCierre": "2026-03-23",
				"CriterioSeleccion": "<p>criterio suficiente</p>",
				"PlanAccion": "<p>plan de acción suficiente</p>",
				"OrdenadorGastoId": 292829,
				"%s": 8213
			}`, campo)
			_, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, []byte(cuerpo))
			esperarErrorSolicitud(t, err, http.StatusBadRequest,
				"La petición no es un JSON válido o contiene campos no permitidos")
			if crud.llamadasPut != 0 {
				t.Fatalf("no se esperaba PUT, se hicieron %d", crud.llamadasPut)
			}
		})
	}
}

func TestActualizarSolicitudPaso2ParcialPermitido(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	// El PUT parcial guarda un solo campo del paso 2 sin exigir que el paso
	// esté completo, porque el borrador se diligencia campo a campo.
	cuerpo := []byte(`{"UsuarioModificacionId": 200, "DependenciaSolicitanteId": 11}`)
	resultado, err := nuevoServicioPrueba().Actualizar(context.Background(), 20, cuerpo)
	if err != nil {
		t.Fatalf("Actualizar parcial devolvió error: %v", err)
	}
	if resultado.Data.Estado != "BORRADOR_COT" {
		t.Fatalf("Estado = %q", resultado.Data.Estado)
	}
	if crud.llamadasPut != 1 {
		t.Fatalf("llamadasPut = %d, se esperaba 1", crud.llamadasPut)
	}
	if crud.putHist["DependenciaSolicitanteId"] != float64(11) {
		t.Fatalf("DependenciaSolicitanteId = %v", crud.putHist["DependenciaSolicitanteId"])
	}
	if crud.putHist["Titulo"] != "Titulo" {
		t.Fatalf("Titulo se perdió en la fusión parcial: %v", crud.putHist["Titulo"])
	}
}

func TestCancelarSolicitudExitosa(t *testing.T) {
	crud := &crudFalso{
		statusMaestro:    http.StatusOK,
		cuerpoMaestro:    maestroActivo(),
		statusHist:       http.StatusOK,
		cuerpoHist:       versionJSON(20, estadoBorradorPrueba),
		statusPostEstado: http.StatusCreated,
		cuerpoPostEstado: `{"Success":true,"Status":"201","Data":{"Id":30}}`,
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{"UsuarioModificacionId":100,"Justificacion":"Ya no se requiere"}`)
	resultado, err := nuevoServicioPrueba().Cancelar(context.Background(), 20, cuerpo)
	if err != nil {
		t.Fatalf("Cancelar devolvió error: %v", err)
	}
	if resultado.Parcial {
		t.Fatal("no se esperaba una operación parcial")
	}
	if resultado.Data.Id != 20 || resultado.Data.SolicitudId != 10 ||
		resultado.Data.EstadoId != estadoCanceladaPrueba ||
		resultado.Data.Estado != "CANCELADA_COT" {
		t.Fatalf("Data = %+v", resultado.Data)
	}
	if crud.llamadasPut != 1 || crud.rutaPut != "/v1/hist_mst_solicitud_cotizacion/20" {
		t.Fatalf("PUT = (%d, %q)", crud.llamadasPut, crud.rutaPut)
	}
	if crud.putHist["EstadoId"] != float64(estadoCanceladaPrueba) ||
		crud.putHist["UsuarioModificacionId"] != float64(100) {
		t.Fatalf("payload del PUT = %v", crud.putHist)
	}
	if crud.llamadasPostEstado != 1 ||
		crud.postEstado["EstadoHistId"] != float64(estadoCanceladaPrueba) ||
		crud.postEstado["Justificacion"] != "Ya no se requiere" {
		t.Fatalf("evento de estado = %v", crud.postEstado)
	}
}

func TestCancelarSolicitudPorOrdenador(t *testing.T) {
	crud := &crudFalso{
		statusMaestro:    http.StatusOK,
		cuerpoMaestro:    maestroActivo(),
		statusHist:       http.StatusOK,
		cuerpoHist:       versionJSON(20, estadoBorradorPrueba),
		statusPostEstado: http.StatusCreated,
		cuerpoPostEstado: `{"Success":true,"Status":"201","Data":{"Id":31}}`,
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{"UsuarioModificacionId":292829,"Justificacion":"Cancelación solicitada"}`)
	resultado, err := nuevoServicioPrueba().Cancelar(context.Background(), 20, cuerpo)
	if err != nil {
		t.Fatalf("Cancelar devolvió error: %v", err)
	}
	if resultado.Data.Estado != "CANCELADA_COT" {
		t.Fatalf("Estado = %q", resultado.Data.Estado)
	}
}

func TestCancelarSolicitudSinPermiso(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{"UsuarioModificacionId":999,"Justificacion":"No autorizado"}`)
	_, err := nuevoServicioPrueba().Cancelar(context.Background(), 20, cuerpo)
	esperarErrorSolicitud(t, err, http.StatusForbidden, msgSinPermisoCancelar)
	if crud.llamadasPut != 0 || crud.llamadasPostEstado != 0 {
		t.Fatal("no se debía escribir al rechazar por permisos")
	}
}

func TestCancelarSolicitudNoBorrador(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, 9999),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{"UsuarioModificacionId":100,"Justificacion":"Intento inválido"}`)
	_, err := nuevoServicioPrueba().Cancelar(context.Background(), 20, cuerpo)
	esperarErrorSolicitud(t, err, http.StatusConflict, msgSolicitudNoBorrador)
}

func TestCancelarSolicitudSinJustificacion(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	cuerpo := []byte(`{"UsuarioModificacionId":100,"Justificacion":"   "}`)
	_, err := nuevoServicioPrueba().Cancelar(context.Background(), 20, cuerpo)
	esperarErrorSolicitud(t, err, http.StatusBadRequest, msgJustificacionCancelacion)
}

func TestObtenerSolicitud(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	resultado, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	if err != nil {
		t.Fatalf("Obtener devolvió error: %v", err)
	}
	if resultado.Data.Id != 20 || resultado.Data.SolicitudId != 10 ||
		resultado.Data.VersionId == nil || *resultado.Data.VersionId != 20 {
		t.Fatalf("Data = %+v, se esperaban Id=20, SolicitudId=10 y VersionId=20", resultado.Data)
	}
	if resultado.Data.Estado != "BORRADOR_COT" {
		t.Fatalf("Estado = %q", resultado.Data.Estado)
	}
}

func registroVersionPorNumeroJSON(histID int, numero string, registroActual, activo bool, maestroID int) string {
	return fmt.Sprintf(`{
		"Id":%d,
		"NumeroSolicitud":%q,
		"MstSolicitudCotizacionId":{"Id":%d},
		"RegistroActual":%t,
		"Activo":%t,
		"EstadoId":%d
	}`, histID, numero, maestroID, registroActual, activo, estadoBorradorPrueba)
}

func respuestaListaHistorialJSON(registros ...string) string {
	return fmt.Sprintf(
		`{"Success":true,"Status":"200","Data":[%s],"Total":%d}`,
		strings.Join(registros, ","),
		len(registros),
	)
}

func TestObtenerSolicitudPorNumero(t *testing.T) {
	const numero = "SOL-2026-001"
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist: respuestaListaHistorialJSON(
			registroVersionPorNumeroJSON(20, numero, true, true, 10),
		),
	}
	nuevoCRUDFalso(t, crud)

	id, err := nuevoServicioPrueba().ObtenerPorNumero(context.Background(), numero)
	if err != nil {
		t.Fatalf("ObtenerPorNumero devolvió error: %v", err)
	}
	if id != 10 {
		t.Fatalf("Id raíz = %d, se esperaba 10", id)
	}
	if crud.queryHist != "NumeroSolicitud:"+numero+",RegistroActual:true,Activo:true" {
		t.Fatalf("filtro enviado al CRUD = %q", crud.queryHist)
	}
}

func TestObtenerSolicitudPorNumeroNoExiste(t *testing.T) {
	crud := &crudFalso{
		statusHist: http.StatusOK,
		cuerpoHist: `{"Success":true,"Status":"200","Data":[],"Total":0}`,
	}
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().ObtenerPorNumero(context.Background(), "SOL-2026-999")
	esperarErrorSolicitud(t, err, http.StatusNotFound,
		"No se encontró una solicitud vigente con ese número")
}

func TestObtenerSolicitudPorNumeroDuplicado(t *testing.T) {
	const numero = "SOL-2026-001"
	registro := registroVersionPorNumeroJSON(20, numero, true, true, 10)
	crud := &crudFalso{
		statusHist: http.StatusOK,
		cuerpoHist: respuestaListaHistorialJSON(registro, registro),
	}
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().ObtenerPorNumero(context.Background(), numero)
	esperarErrorSolicitud(t, err, http.StatusConflict,
		"Se encontraron varios registros vigentes para el número de solicitud")
}

func TestObtenerSolicitudPorNumeroMaestroInactivo(t *testing.T) {
	const numero = "SOL-2026-001"
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: `{"Success":true,"Status":"200","Data":{"Id":10,"Activo":false}}`,
		statusHist:    http.StatusOK,
		cuerpoHist: respuestaListaHistorialJSON(
			registroVersionPorNumeroJSON(20, numero, true, true, 10),
		),
	}
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().ObtenerPorNumero(context.Background(), numero)
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgSolicitudNoExiste)
}

func TestObtenerSolicitudPorNumeroVacio(t *testing.T) {
	_, err := nuevoServicioPrueba().ObtenerPorNumero(context.Background(), "  ")
	esperarErrorSolicitud(t, err, http.StatusBadRequest,
		"El número de solicitud es obligatorio")
}

func TestNormalizarNumeroNecesidad(t *testing.T) {
	casos := []struct {
		entrada  string
		esperado *float64
		error    bool
	}{
		{"NEC-2026-00412", ptrFloat(412), false},
		{"412", ptrFloat(412), false},
		{"", nil, false},
		{"NO-ES-NUMERO", nil, true},
	}
	for _, c := range casos {
		valor := c.entrada
		obtenido, err := normalizarNumeroNecesidad(&valor)
		if c.error {
			if err == nil {
				t.Errorf("%q: se esperaba error", c.entrada)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: error inesperado: %v", c.entrada, err)
			continue
		}
		if c.esperado == nil {
			if obtenido != nil {
				t.Errorf("%q: se esperaba nil, se obtuvo %v", c.entrada, *obtenido)
			}
			continue
		}
		if obtenido == nil || *obtenido != *c.esperado {
			t.Errorf("%q: se esperaba %v", c.entrada, *c.esperado)
		}
	}
}

func ptrFloat(valor float64) *float64 { return &valor }

func TestObtenerSolicitudNoExiste(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusNotFound,
		cuerpoMaestro: `{"Success":false,"Status":"404","Data":null}`,
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
	}
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgSolicitudNoExiste)
}

func TestObtenerSolicitudVersionNoExiste(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusNotFound,
		cuerpoHist:    `{"Success":false,"Status":"404","Data":null}`,
	}
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgVersionNoExiste)
}

func TestObtenerSolicitudVersionInactiva(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSONConFlags(20, estadoBorradorPrueba, true, false),
	}
	nuevoCRUDFalso(t, crud)

	_, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgVersionNoExiste)
}

func TestObtenerSolicitudVersionNoVigenteSeLee(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSONConFlags(20, estadoBorradorPrueba, false, true),
	}
	nuevoCRUDFalso(t, crud)

	resultado, err := nuevoServicioPrueba().Obtener(context.Background(), 20, nil)
	if err != nil {
		t.Fatalf("una versión activa no vigente debe leerse: %v", err)
	}
	if resultado.Data.Id != 20 {
		t.Fatalf("Data.Id = %d, se esperaba 20", resultado.Data.Id)
	}
}

func TestObtenerSolicitudNoAceptaRaiz(t *testing.T) {
	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    versionJSON(20, estadoBorradorPrueba),
		histID:        20,
	}
	nuevoCRUDFalso(t, crud)

	// La raíz (10) no es una versión: el path debe usar el Id 20.
	_, err := nuevoServicioPrueba().Obtener(context.Background(), 10, nil)
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgVersionNoExiste)
}

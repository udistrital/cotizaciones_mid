package services

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

// listadoCRUDFalso captura las peticiones del listado y devuelve una respuesta
// configurable para las pruebas del servicio.
type listadoCRUDFalso struct {
	mu            sync.Mutex
	status        int
	body          string
	bodyVersiones string
	llamadas      int
	ruta          string
	parametros    url.Values
}

// ServeHTTP records the listing request and writes the configured CRUD
// response. The batch query for versions (`MstSolicitudCotizacionId.Id__in`)
// is answered with bodyVersiones and does not overwrite the recorded listing.
func (f *listadoCRUDFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	consulta := r.URL.Query()
	w.Header().Set("Content-Type", "application/json")
	if strings.Contains(consulta.Get("query"), "MstSolicitudCotizacionId.Id__in:") {
		cuerpo := f.bodyVersiones
		if cuerpo == "" {
			cuerpo = `{"Success":true,"Status":"200","Data":[],"Total":0}`
		}
		_, _ = w.Write([]byte(cuerpo))
		return
	}
	f.llamadas++
	f.ruta = r.URL.Path
	f.parametros = consulta
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(f.body))
}

func nuevoListadoCRUDFalso(t *testing.T, f *listadoCRUDFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String("CotizacionesCrudHost")
	if err := beego.AppConfig.Set("CotizacionesCrudHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar CotizacionesCrudHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("CotizacionesCrudHost", anterior) })
}

// resolvedorListadoFalso simulates Parámetros codes and catalog responses.
type resolvedorListadoFalso struct {
	mu               sync.Mutex
	porCodigo        map[string]int
	catalogos        map[string]map[int]string
	errCodigo        error
	errCatalogo      error
	llamadasCodigo   int
	llamadasCatalogo int
}

// ResolverPorCodigo simula la resolución de códigos por ambiente.
func (r *resolvedorListadoFalso) ResolverPorCodigo(_ context.Context, tipo, codigo string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.llamadasCodigo++
	if r.errCodigo != nil {
		return 0, r.errCodigo
	}
	if id, ok := r.porCodigo[tipo+"|"+codigo]; ok {
		return id, nil
	}
	if tipo == "EST_SOL_COT" && codigo == "MODIFICANDO_SOL_COT" {
		return 8461, nil
	}
	if tipo == "EST_SOL_COT" && codigo == "EN_REVISION_ORD_COT" {
		return 8462, nil
	}
	return 0, errParametroNoEncontrado
}

func (r *resolvedorListadoFalso) ResolverCatalogo(_ context.Context, tipo string) (map[int]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.llamadasCatalogo++
	if r.errCatalogo != nil {
		return nil, r.errCatalogo
	}
	if valores, ok := r.catalogos[tipo]; ok {
		return valores, nil
	}
	return nil, errParametroNoEncontrado
}

func (r *resolvedorListadoFalso) ResolverCatalogoHistorico(ctx context.Context, tipo string) (map[int]string, error) {
	return r.ResolverCatalogo(ctx, tipo)
}

func nuevoServicioListadoFalso(parametros ResolvedorCatalogo) *SolicitudListadoService {
	return NewSolicitudListadoService(SolicitudListadoConfig{
		TipoParametroEstadoSolicitud: "EST_SOL_COT",
	}, parametros)
}

func entero(v int) *int { return &v }

// TestListarSolicitanteConstruyeFiltrosYPaginacion verifies typed CRUD filters,
// version pagination, totals, and public row mapping.
func TestListarSolicitanteConstruyeFiltrosYPaginacion(t *testing.T) {
	crud := &listadoCRUDFalso{
		body: `{
		"Success":true,"Status":"200","Total":42,"Data":[{
			"Id":15,
			"MstSolicitudCotizacionId":10,
			"NumeroSolicitud":null,
			"Vigencia":2026,
			"UnidadEjecutoraId":8454,
			"Titulo":"Equipos de red",
			"FechaApertura":"2026-03-02",
			"FechaCierre":"2026-03-23",
			"DependenciaSolicitanteId":10,
			"TipoBienServicioId":8213,
			"EstadoId":8194,
			"FechaModificacion":"2026-02-18T11:40:00-05:00"
		}]}`,
		bodyVersiones: `{"Success":true,"Status":"200","Data":[
			{"Id":14,"MstSolicitudCotizacionId":{"Id":10},"EstadoId":8194,"Activo":true,"RegistroActual":false,"FechaCreacion":"2026-02-01T09:00:00-05:00","AnteriorId":null},
			{"Id":15,"MstSolicitudCotizacionId":{"Id":10},"EstadoId":8194,"Activo":true,"RegistroActual":true,"FechaCreacion":"2026-02-18T11:40:00-05:00","AnteriorId":{"Id":14}}
		],"Total":2}`,
	}
	nuevoListadoCRUDFalso(t, crud)
	resolvedor := &resolvedorListadoFalso{
		porCodigo: map[string]int{"TIP_NEC_COT|BIEN": 8213},
		catalogos: map[string]map[int]string{
			"EST_SOL_COT": {8194: "BORRADOR_COT"},
			"TIP_NEC_COT": {8213: "BIEN"},
		},
	}
	servicio := nuevoServicioListadoFalso(resolvedor)

	resultado, err := servicio.ListarSolicitante(context.Background(), 100, SolicitudListadoFiltros{
		Vigencia:        entero(2026),
		UnidadEjecutora: entero(8454),
		Estados:         []int{8194, 8195},
		Tipo:            " bien ",
		Busqueda:        " equipos, | red ",
		Pagina:          2,
		Tamanio:         25,
	})
	if err != nil {
		t.Fatalf("ListarSolicitante devolvió error: %v", err)
	}

	if crud.ruta != "/v1/solicitudes-cotizacion/listado-versiones" {
		t.Fatalf("ruta = %q", crud.ruta)
	}
	for nombre, esperado := range map[string]string{
		"modo":               "estados",
		"visibilidad":        "solicitante",
		"terceroId":          "100",
		"estados":            "8194|8195",
		"vigencia":           "2026",
		"unidadEjecutoraId":  "8454",
		"tipoBienServicioId": "8213",
		"busqueda":           "equipos, | red",
		"pagina":             "2",
		"tamanio":            "25",
	} {
		if valor := crud.parametros.Get(nombre); valor != esperado {
			t.Errorf("parámetro %s = %q, se esperaba %q", nombre, valor, esperado)
		}
	}
	if crud.parametros.Has("query") || crud.parametros.Has("estado") ||
		crud.parametros.Has("estadoModificandoId") || crud.parametros.Has("estadoRevisionId") {
		t.Fatalf("el modo estados envió filtros ajenos: %v", crud.parametros)
	}
	if resultado.Total != 42 || resultado.Pagina != 2 || resultado.TamanioPagina != 25 {
		t.Fatalf("resultado = %+v", resultado)
	}
	if len(resultado.Data) != 1 {
		t.Fatalf("filas = %d", len(resultado.Data))
	}
	fila := resultado.Data[0]
	if fila.Id != 15 || fila.SolicitudId != 10 || fila.NumeroVersion != 2 || fila.CantidadVersiones != 2 ||
		fila.Tipo != "BIEN" || fila.Estado != "BORRADOR_COT" ||
		fila.EstadoId != 8194 || fila.TipoBienServicioId == nil || *fila.TipoBienServicioId != 8213 ||
		fila.Titulo == nil || *fila.Titulo != "Equipos de red" ||
		fila.FechaApertura == nil || *fila.FechaApertura != "2026-03-02" ||
		fila.NumeroSolicitud != nil {
		t.Fatalf("fila = %+v", fila)
	}
}

// TestListarSolicitanteUsaEndpointEspecializadoPrioritario verifies the typed
// CRUD contract and the mapping of its scalar master identifier.
func TestListarSolicitanteUsaEndpointEspecializadoPrioritario(t *testing.T) {
	var requestPath string
	var requestParams url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// El MID complementa la página con las versiones activas en lote.
		if r.URL.Path == "/v1/hist_mst_solicitud_cotizacion" {
			_, _ = w.Write([]byte(`{
				"Success":true,"Status":"200","Total":2,"Data":[
					{"Id":14,"MstSolicitudCotizacionId":{"Id":10},"EstadoId":8194,"Activo":true,"RegistroActual":false,"FechaCreacion":"2026-02-01T09:00:00-05:00","AnteriorId":null},
					{"Id":15,"MstSolicitudCotizacionId":{"Id":10},"EstadoId":8194,"Activo":true,"RegistroActual":true,"FechaCreacion":"2026-02-18T11:40:00-05:00","AnteriorId":{"Id":14}}
				]
			}`))
			return
		}
		requestPath = r.URL.Path
		requestParams = r.URL.Query()
		_, _ = w.Write([]byte(`{
			"Success":true,"Status":"200","Message":"Request successful","Total":42,
			"Data":[{
				"Id":15,"MstSolicitudCotizacionId":10,"EstadoId":8194,
				"NumeroSolicitud":"COT-2026-001","Vigencia":2026,
				"UnidadEjecutoraId":8454,"TipoBienServicioId":8213,
				"Titulo":"Equipos de red","FechaApertura":"2026-03-02",
				"FechaCierre":"2026-03-23","DependenciaSolicitanteId":20,
				"FechaModificacion":"2026-02-18T11:40:00-05:00"
			}]
		}`))
	}))
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String("CotizacionesCrudHost")
	if err := beego.AppConfig.Set("CotizacionesCrudHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar CotizacionesCrudHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("CotizacionesCrudHost", anterior) })

	resolvedor := &resolvedorListadoFalso{
		porCodigo: map[string]int{
			"EST_SOL_COT|MODIFICANDO_SOL_COT": 8461,
			"EST_SOL_COT|EN_REVISION_ORD_COT": 8462,
			"TIP_NEC_COT|BIEN":                8213,
		},
		catalogos: map[string]map[int]string{
			"EST_SOL_COT": {8194: "BORRADOR_COT"},
			"TIP_NEC_COT": {8213: "BIEN"},
		},
	}
	servicio := nuevoServicioListadoFalso(resolvedor)
	resultado, err := servicio.ListarSolicitante(context.Background(), 100, SolicitudListadoFiltros{
		Vigencia:        entero(2026),
		UnidadEjecutora: entero(8454),
		Tipo:            "BIEN",
		Busqueda:        "Equipos",
		Pagina:          2,
		Tamanio:         25,
	})
	if err != nil {
		t.Fatalf("ListarSolicitante devolvió error: %v", err)
	}

	if requestPath != "/v1/solicitudes-cotizacion/listado-versiones" {
		t.Fatalf("ruta CRUD = %q", requestPath)
	}
	for nombre, esperado := range map[string]string{
		"modo":                "prioritaria",
		"visibilidad":         "solicitante",
		"terceroId":           "100",
		"estadoModificandoId": "8461",
		"estadoRevisionId":    "8462",
		"vigencia":            "2026",
		"unidadEjecutoraId":   "8454",
		"tipoBienServicioId":  "8213",
		"busqueda":            "Equipos",
		"pagina":              "2",
		"tamanio":             "25",
	} {
		if valor := requestParams.Get(nombre); valor != esperado {
			t.Errorf("parámetro %s = %q, se esperaba %q", nombre, valor, esperado)
		}
	}
	if requestParams.Has("query") || requestParams.Has("estado") || requestParams.Has("estados") {
		t.Fatalf("el modo prioritario envió filtros libres o de estados: %v", requestParams)
	}
	if resultado.Total != 42 || resultado.Pagina != 2 || resultado.TamanioPagina != 25 ||
		len(resultado.Data) != 1 {
		t.Fatalf("resultado = %+v", resultado)
	}
	fila := resultado.Data[0]
	if fila.Id != 15 || fila.SolicitudId != 10 || fila.EstadoId != 8194 ||
		fila.Estado != "BORRADOR_COT" || fila.Tipo != "BIEN" ||
		fila.NumeroSolicitud == nil || *fila.NumeroSolicitud != "COT-2026-001" ||
		fila.FechaModificacion == nil || *fila.FechaModificacion != "2026-02-18T11:40:00-05:00" {
		t.Fatalf("fila = %+v", fila)
	}
}

// TestListarSolicitanteEstadosNoDeduplicaNiAplicaFallback verifies all matching
// versions are returned as-is in estados mode.
func TestListarSolicitanteEstadosNoDeduplicaNiAplicaFallback(t *testing.T) {
	crud := &listadoCRUDFalso{body: `{
		"Success":true,"Status":"200","Total":2,"Data":[
			{"Id":20,"MstSolicitudCotizacionId":10,"EstadoId":8461},
			{"Id":21,"MstSolicitudCotizacionId":10,"EstadoId":8462}
		]
	}`}
	nuevoListadoCRUDFalso(t, crud)
	resolvedor := &resolvedorListadoFalso{
		catalogos: map[string]map[int]string{
			"EST_SOL_COT": {8461: "MODIFICANDO_SOL_COT", 8462: "EN_REVISION_ORD_COT"},
			"TIP_NEC_COT": {},
		},
	}

	resultado, err := nuevoServicioListadoFalso(resolvedor).ListarSolicitante(
		context.Background(), 100, SolicitudListadoFiltros{Estados: []int{8461, 8462}, Tamanio: 10})
	if err != nil {
		t.Fatalf("ListarSolicitante devolvió error: %v", err)
	}
	if crud.parametros.Get("modo") != "estados" || crud.parametros.Get("estados") != "8461|8462" ||
		crud.parametros.Has("estadoModificandoId") || crud.parametros.Has("estadoRevisionId") {
		t.Fatalf("parámetros = %v", crud.parametros)
	}
	if resultado.Total != 2 || len(resultado.Data) != 2 ||
		resultado.Data[0].SolicitudId != resultado.Data[1].SolicitudId {
		t.Fatalf("el listado deduplicó o aplicó fallback: %+v", resultado)
	}
	if resolvedor.llamadasCodigo != 0 {
		t.Fatalf("los IDs explícitos no deben resolverse por código (llamadas=%d)", resolvedor.llamadasCodigo)
	}
}

// TestListarSolicitanteEstadosSinCoincidenciasDevuelveVacio verifies a missing
// state ID is a successful empty result rather than a fallback to the current version.
func TestListarSolicitanteEstadosSinCoincidenciasDevuelveVacio(t *testing.T) {
	crud := &listadoCRUDFalso{body: `{"Success":true,"Status":"200","Total":0,"Data":[]}`}
	nuevoListadoCRUDFalso(t, crud)
	resolvedor := &resolvedorListadoFalso{}

	resultado, err := nuevoServicioListadoFalso(resolvedor).ListarSolicitante(
		context.Background(), 100, SolicitudListadoFiltros{Estados: []int{999999}, Tamanio: 10})
	if err != nil {
		t.Fatalf("ListarSolicitante devolvió error: %v", err)
	}
	if crud.parametros.Get("modo") != "estados" || crud.parametros.Get("estados") != "999999" ||
		resultado.Total != 0 || resultado.Data == nil || len(resultado.Data) != 0 {
		t.Fatalf("parámetros/resultado = %v %+v", crud.parametros, resultado)
	}
	if resolvedor.llamadasCatalogo != 0 {
		t.Fatalf("una lista vacía no debe consultar catálogos (llamadas=%d)", resolvedor.llamadasCatalogo)
	}
}

// TestListarSolicitanteTraduceEstadoHistoricoInactivo verifies explicit IDs are
// sent directly and state names are added only to the public response.
func TestListarSolicitanteTraduceEstadoHistoricoInactivo(t *testing.T) {
	crud := &listadoCRUDFalso{body: `{"Success":true,"Status":"200","Total":1,"Data":[{
		"Id":16,
		"MstSolicitudCotizacionId":11,
		"Vigencia":2026,
		"UnidadEjecutoraId":8454,
		"Titulo":"Registro histórico",
		"TipoBienServicioId":8213,
		"EstadoId":8196
	}]}`}
	nuevoListadoCRUDFalso(t, crud)
	resolvedor := &resolvedorListadoFalso{
		porCodigo: map[string]int{"TIP_NEC_COT|BIEN": 8213},
		catalogos: map[string]map[int]string{
			"EST_SOL_COT": {8196: "ABIERTA"},
			"TIP_NEC_COT": {8213: "BIEN"},
		},
	}
	servicio := nuevoServicioListadoFalso(resolvedor)

	resultado, err := servicio.ListarSolicitante(context.Background(), 100, SolicitudListadoFiltros{
		Estados: []int{8196}, Pagina: 0, Tamanio: 10,
	})
	if err != nil {
		t.Fatalf("ListarSolicitante devolvió error: %v", err)
	}
	if len(resultado.Data) != 1 || resultado.Data[0].EstadoId != 8196 ||
		resultado.Data[0].Estado != "ABIERTA" {
		t.Fatalf("resultado = %+v", resultado.Data)
	}
	if crud.parametros.Get("modo") != "estados" || crud.parametros.Get("estados") != "8196" {
		t.Fatalf("parámetros = %v", crud.parametros)
	}
}

// TestListarEncargadoFiltraPorOrdenadorGasto verifies the visibility contract.
func TestListarEncargadoFiltraPorOrdenadorGasto(t *testing.T) {
	crud := &listadoCRUDFalso{body: `{"Success":true,"Status":"200","Total":0,"Data":[]}`}
	nuevoListadoCRUDFalso(t, crud)
	resolvedor := &resolvedorListadoFalso{}
	servicio := nuevoServicioListadoFalso(resolvedor)

	resultado, err := servicio.ListarEncargado(context.Background(), 292829, SolicitudListadoFiltros{
		Pagina:  0,
		Tamanio: 10,
	})
	if err != nil {
		t.Fatalf("ListarEncargado devolvió error: %v", err)
	}
	if crud.ruta != "/v1/solicitudes-cotizacion/listado-versiones" ||
		crud.parametros.Get("modo") != "prioritaria" ||
		crud.parametros.Get("visibilidad") != "encargado" ||
		crud.parametros.Get("terceroId") != "292829" {
		t.Fatalf("ruta/parámetros = %q %v", crud.ruta, crud.parametros)
	}
	if resultado.Total != 0 || resultado.Data == nil || len(resultado.Data) != 0 {
		t.Fatalf("resultado = %+v", resultado)
	}
	if resolvedor.llamadasCatalogo != 0 {
		t.Fatalf("una lista vacía no debe consultar catálogos (llamadas=%d)", resolvedor.llamadasCatalogo)
	}
}

// TestListarSolicitanteValidaParametros verifies invalid inputs are rejected
// before the CRUD is contacted.
func TestListarSolicitanteValidaParametros(t *testing.T) {
	casos := []struct {
		nombre  string
		tercero int
		filtros SolicitudListadoFiltros
	}{
		{"tercero inválido", 0, SolicitudListadoFiltros{Tamanio: 10}},
		{"tercero fuera de rango", 1 << 31, SolicitudListadoFiltros{Tamanio: 10}},
		{"vigencia cero", 100, SolicitudListadoFiltros{Vigencia: entero(0), Tamanio: 10}},
		{"vigencia fuera de rango", 100, SolicitudListadoFiltros{Vigencia: entero(32768), Tamanio: 10}},
		{"unidad negativa", 100, SolicitudListadoFiltros{UnidadEjecutora: entero(-1), Tamanio: 10}},
		{"unidad fuera de rango", 100, SolicitudListadoFiltros{UnidadEjecutora: entero(1 << 31), Tamanio: 10}},
		{"estado cero", 100, SolicitudListadoFiltros{Estados: []int{0}, Tamanio: 10}},
		{"estados vacío", 100, SolicitudListadoFiltros{Estados: []int{}, Tamanio: 10}},
		{"estados repetidos", 100, SolicitudListadoFiltros{Estados: []int{8194, 8194}, Tamanio: 10}},
		{"estado fuera de rango", 100, SolicitudListadoFiltros{Estados: []int{1 << 31}, Tamanio: 10}},
		{"tipo inválido", 100, SolicitudListadoFiltros{Tipo: "OTRO", Tamanio: 10}},
		{"página negativa", 100, SolicitudListadoFiltros{Pagina: -1, Tamanio: 10}},
		{"tamaño excesivo", 100, SolicitudListadoFiltros{Tamanio: 101}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := &listadoCRUDFalso{body: `{"Success":true,"Status":"200","Total":0,"Data":[]}`}
			nuevoListadoCRUDFalso(t, crud)
			servicio := nuevoServicioListadoFalso(&resolvedorListadoFalso{})
			_, err := servicio.ListarSolicitante(context.Background(), c.tercero, c.filtros)
			if err == nil {
				t.Fatal("se esperaba error")
			}
			var solicitudErr *SolicitudError
			if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadRequest {
				t.Fatalf("error = %#v, se esperaba 400", err)
			}
			if crud.llamadas != 0 {
				t.Fatalf("no se debía consultar el CRUD (llamadas=%d)", crud.llamadas)
			}
		})
	}
}

func TestListarSolicitanteTraduceFalloDelCRUD(t *testing.T) {
	crud := &listadoCRUDFalso{status: http.StatusInternalServerError, body: `{"Success":false,"Status":"500","Data":null}`}
	nuevoListadoCRUDFalso(t, crud)
	servicio := nuevoServicioListadoFalso(&resolvedorListadoFalso{})

	_, err := servicio.ListarSolicitante(context.Background(), 100, SolicitudListadoFiltros{Tamanio: 10})
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadGateway ||
		solicitudErr.Message != msgListadoConsultar {
		t.Fatalf("error = %#v", err)
	}
}

// TestListarSolicitanteTraduceConflictoDeIntegridad verifies the CRUD priority
// conflict is exposed as an explicit gateway integrity error.
func TestListarSolicitanteTraduceConflictoDeIntegridad(t *testing.T) {
	crud := &listadoCRUDFalso{
		status: http.StatusConflict,
		body:   `{"Success":false,"Status":"409","Message":"integrity conflict","Data":null}`,
	}
	nuevoListadoCRUDFalso(t, crud)

	_, err := nuevoServicioListadoFalso(&resolvedorListadoFalso{}).ListarSolicitante(
		context.Background(), 100, SolicitudListadoFiltros{Tamanio: 10})
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadGateway ||
		solicitudErr.Message != "No fue posible listar las solicitudes por un conflicto de integridad de versiones" {
		t.Fatalf("error = %#v", err)
	}
}

// TestListarSolicitanteTraduceFalloDeTransporte verifies a failed CRUD connection
// remains a gateway error without returning a success-shaped result.
func TestListarSolicitanteTraduceFalloDeTransporte(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	anterior, _ := beego.AppConfig.String("CotizacionesCrudHost")
	if err := beego.AppConfig.Set("CotizacionesCrudHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar CotizacionesCrudHost: %v", err)
	}
	srv.Close()
	t.Cleanup(func() { _ = beego.AppConfig.Set("CotizacionesCrudHost", anterior) })

	_, err := nuevoServicioListadoFalso(&resolvedorListadoFalso{}).ListarSolicitante(
		context.Background(), 100, SolicitudListadoFiltros{Tamanio: 10})
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadGateway ||
		solicitudErr.Message != msgListadoConsultar {
		t.Fatalf("error = %#v", err)
	}
}

func TestListarSolicitanteTraduceFalloDeCatalogo(t *testing.T) {
	crud := &listadoCRUDFalso{body: `{"Success":true,"Status":"200","Total":1,"Data":[{
		"Id":15,"MstSolicitudCotizacionId":10,"EstadoId":8194
	}]}`}
	nuevoListadoCRUDFalso(t, crud)

	casos := []struct {
		nombre  string
		err     error
		status  int
		mensaje string
	}{
		{"catálogo no encontrado", errParametroNoEncontrado, http.StatusInternalServerError, msgListadoCatalogoNoConfigurado},
		{"parámetros caído", &errorConsultaParametro{status: http.StatusInternalServerError, causa: errors.New("boom")}, http.StatusBadGateway, msgListadoConsultarCatalogo},
		{"parámetros 401", &errorConsultaParametro{status: http.StatusUnauthorized, causa: errors.New("auth")}, http.StatusUnauthorized, msgAutenticacionRequerida},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			servicio := nuevoServicioListadoFalso(&resolvedorListadoFalso{errCatalogo: c.err})
			_, err := servicio.ListarSolicitante(context.Background(), 100, SolicitudListadoFiltros{Tamanio: 10})
			var solicitudErr *SolicitudError
			if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != c.status ||
				solicitudErr.Message != c.mensaje {
				t.Fatalf("error = %#v, se esperaba %d %q", err, c.status, c.mensaje)
			}
		})
	}
}

func TestListarSolicitanteTipoSinConfigurar(t *testing.T) {
	crud := &listadoCRUDFalso{body: `{"Success":true,"Status":"200","Total":0,"Data":[]}`}
	nuevoListadoCRUDFalso(t, crud)
	servicio := nuevoServicioListadoFalso(&resolvedorListadoFalso{})
	_, err := servicio.ListarSolicitante(context.Background(), 100, SolicitudListadoFiltros{
		Tipo: "BIEN", Tamanio: 10,
	})
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusInternalServerError ||
		solicitudErr.Message != msgListadoCatalogoNoConfigurado {
		t.Fatalf("error = %#v", err)
	}
	if crud.llamadas != 0 {
		t.Fatalf("no se debía consultar el CRUD (llamadas=%d)", crud.llamadas)
	}
}

func TestListarSolicitanteRespuestaInvalida(t *testing.T) {
	crud := &listadoCRUDFalso{body: `no es json`}
	nuevoListadoCRUDFalso(t, crud)
	servicio := nuevoServicioListadoFalso(&resolvedorListadoFalso{})
	_, err := servicio.ListarSolicitante(context.Background(), 100, SolicitudListadoFiltros{Tamanio: 10})
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("error = %#v", err)
	}
}

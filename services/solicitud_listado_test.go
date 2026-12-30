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

type listadoCRUDFalso struct {
	mu            sync.Mutex
	status        int
	body          string
	bodyVersiones string
	llamadas      int
	parametros    url.Values
}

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

type resolvedorListadoFalso struct {
	mu               sync.Mutex
	porCodigo        map[string]int
	catalogos        map[string]map[int]string
	errCodigo        error
	errCatalogo      error
	llamadasCodigo   int
	llamadasCatalogo int
}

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

func TestListarSolicitanteConstruyeFiltrosYPaginacion(t *testing.T) {
	crud := &listadoCRUDFalso{
		body: `{
		"Success":true,"Status":"200","Total":42,"Data":[{
			"Id":15,
			"MstSolicitudCotizacionId":{"Id":10},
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
		Estado:          entero(8194),
		Tipo:            " bien ",
		Busqueda:        " equipos | red ",
		Pagina:          2,
		Tamanio:         25,
	})
	if err != nil {
		t.Fatalf("ListarSolicitante devolvió error: %v", err)
	}

	query := crud.parametros.Get("query")
	for _, esperado := range []string{
		"UsuarioCreacionId:100",
		"RegistroActual:true",
		"Activo:true",
		"MstSolicitudCotizacionId__Activo:true",
		"Vigencia:2026",
		"UnidadEjecutoraId:8454",
		"EstadoId:8194",
		"TipoBienServicioId:8213",
		`Titulo__icontains:equipos \| red`,
	} {
		if !strings.Contains(query, esperado) {
			t.Fatalf("query = %q, no contiene %q", query, esperado)
		}
	}
	if strings.Contains(query, "OrdenadorGastoId") {
		t.Fatalf("la consulta de solicitante no debe filtrar por OrdenadorGastoId: %q", query)
	}
	if crud.parametros.Get("sortby") != "Id" || crud.parametros.Get("order") != "desc" {
		t.Fatalf("orden = %q %q", crud.parametros.Get("sortby"), crud.parametros.Get("order"))
	}
	if crud.parametros.Get("limit") != "25" || crud.parametros.Get("offset") != "50" {
		t.Fatalf("paginación = limit %q offset %q", crud.parametros.Get("limit"), crud.parametros.Get("offset"))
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

func TestListarSolicitanteTraduceEstadoHistoricoInactivo(t *testing.T) {
	crud := &listadoCRUDFalso{body: `{"Success":true,"Status":"200","Total":1,"Data":[{
		"Id":16,
		"MstSolicitudCotizacionId":{"Id":11},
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
		Estado: entero(8196), Pagina: 0, Tamanio: 10,
	})
	if err != nil {
		t.Fatalf("ListarSolicitante devolvió error: %v", err)
	}
	if len(resultado.Data) != 1 || resultado.Data[0].EstadoId != 8196 ||
		resultado.Data[0].Estado != "ABIERTA" {
		t.Fatalf("resultado = %+v", resultado.Data)
	}
	if !strings.Contains(crud.parametros.Get("query"), "EstadoId:8196") {
		t.Fatalf("query = %q", crud.parametros.Get("query"))
	}
}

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
	query := crud.parametros.Get("query")
	if !strings.Contains(query, "OrdenadorGastoId:292829") {
		t.Fatalf("query = %q", query)
	}
	if strings.Contains(query, "UsuarioCreacionId") {
		t.Fatalf("la consulta de encargado no debe filtrar por UsuarioCreacionId: %q", query)
	}
	if resultado.Total != 0 || resultado.Data == nil || len(resultado.Data) != 0 {
		t.Fatalf("resultado = %+v", resultado)
	}
	if resolvedor.llamadasCatalogo != 0 {
		t.Fatalf("una lista vacía no debe consultar catálogos (llamadas=%d)", resolvedor.llamadasCatalogo)
	}
}

func TestListarSolicitanteValidaParametros(t *testing.T) {
	casos := []struct {
		nombre  string
		tercero int
		filtros SolicitudListadoFiltros
	}{
		{"tercero inválido", 0, SolicitudListadoFiltros{Tamanio: 10}},
		{"vigencia cero", 100, SolicitudListadoFiltros{Vigencia: entero(0), Tamanio: 10}},
		{"unidad negativa", 100, SolicitudListadoFiltros{UnidadEjecutora: entero(-1), Tamanio: 10}},
		{"estado cero", 100, SolicitudListadoFiltros{Estado: entero(0), Tamanio: 10}},
		{"tipo inválido", 100, SolicitudListadoFiltros{Tipo: "OTRO", Tamanio: 10}},
		{"página negativa", 100, SolicitudListadoFiltros{Pagina: -1, Tamanio: 10}},
		{"tamaño excesivo", 100, SolicitudListadoFiltros{Tamanio: 101}},
		{"búsqueda con coma", 100, SolicitudListadoFiltros{Busqueda: "equipos,red", Tamanio: 10}},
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

func TestListarSolicitanteTraduceFalloDeCatalogo(t *testing.T) {
	crud := &listadoCRUDFalso{body: `{"Success":true,"Status":"200","Total":1,"Data":[{
		"Id":15,"MstSolicitudCotizacionId":{"Id":10},"EstadoId":8194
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

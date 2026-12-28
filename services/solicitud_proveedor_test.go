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
	"time"

	beego "github.com/beego/beego/v2/server/web"
)

type crudProveedorFalso struct {
	mu        sync.Mutex
	consultas map[string][]url.Values
	fixtures  map[string]string
}

func (f *crudProveedorFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.consultas[r.URL.Path] = append(f.consultas[r.URL.Path], r.URL.Query())
	f.mu.Unlock()
	recurso := strings.TrimPrefix(r.URL.Path, "/v1/")
	recurso = strings.Trim(recurso, "/")
	body, ok := f.fixtures[recurso]
	if !ok {
		body = `{"Success":true,"Status":"200","Total":0,"Data":[]}`
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

func nuevoProveedorCRUDFalso(t *testing.T, f *crudProveedorFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	for _, clave := range []string{"CotizacionesCrudHost", "GestionProveedoresCrudHost"} {
		anterior, _ := beego.AppConfig.String(clave)
		if err := beego.AppConfig.Set(clave, srv.URL+"/v1"); err != nil {
			t.Fatalf("no se pudo configurar %s: %v", clave, err)
		}
		t.Cleanup(func() { _ = beego.AppConfig.Set(clave, anterior) })
	}
}

func servicioProveedorPrueba(parametros ResolvedorCatalogo) *SolicitudListadoService {
	return NewSolicitudListadoService(SolicitudListadoConfig{
		TipoParametroEstadoSolicitud:     "EST_SOL_COT",
		TipoParametroEstadoPostulacion:   "EST_POST_COT",
		DiasObservacionNoAdjudicada:      3,
		DiasHabilesObservacionAdjudicada: 5,
		Ahora: func() time.Time {
			return time.Date(2026, 12, 20, 12, 0, 0, 0, zonaColombiaProveedor)
		},
	}, parametros)
}

func catalogosProveedorPrueba() *resolvedorListadoFalso {
	return &resolvedorListadoFalso{
		porCodigo: map[string]int{"TIP_NEC_COT|BIEN": 8213},
		catalogos: map[string]map[int]string{
			"EST_SOL_COT": {
				8194: "BORRADOR_COT",
				8195: "ENVIADA_PROV_COT",
				8198: "EN_EVALUACION_COT",
				8199: "ADJUDICADA_COT",
			},
			"EST_POST_COT": {
				8541: "APLICANDO_POST",
				8542: "OFERTA_ENVIADA_POST",
				8543: "PEND_AJUSTE_POST",
				8544: "AJUSTE_CONF_POST",
				8545: "EN_EVALUACION_POST",
				8546: "ADJUDICADA_POST",
				8547: "NO_ADJUDICADA_POST",
				8548: "ADJUDICADA_CONF_POST",
				8549: "NO_ADJUDIC_CONF_POST",
				8550: "VENCIDA_POST",
			},
			"TIP_NEC_COT": {8213: "BIEN"},
		},
	}
}

func fixturesProveedorPrueba() map[string]string {
	return map[string]string{
		"proveedor": `{"Success":true,"Status":"200","Total":1,"Data":[{"Id":500,"TerceroId":100,"Activo":true}]}`,
		"rel_solicitud_cotizacion_proveedor": `{"Success":true,"Status":"200","Data":[
			{"Id":1,"MstSolicitudCotizacionId":{"Id":10},"ProveedorId":500,"Activo":true},
			{"Id":3,"MstSolicitudCotizacionId":{"Id":11},"ProveedorId":500,"Activo":true},
			{"Id":4,"MstSolicitudCotizacionId":{"Id":12},"ProveedorId":500,"Activo":true}
		]}`,
		"hist_mst_solicitud_cotizacion": `{"Success":true,"Status":"200","Data":[
			{"Id":100,"MstSolicitudCotizacionId":{"Id":10},"NumeroSolicitud":"SOL-10","Vigencia":2026,"Titulo":"Equipos","FechaCierre":"2026-12-31","DependenciaSolicitanteId":77,"TipoBienServicioId":8213,"EstadoId":8195,"FechaModificacion":"2026-12-10T10:00:00-05:00"},
			{"Id":101,"MstSolicitudCotizacionId":{"Id":11},"NumeroSolicitud":"SOL-11","Vigencia":2026,"Titulo":"Vencida","FechaCierre":"2026-12-01","TipoBienServicioId":8213,"EstadoId":8195},
			{"Id":102,"MstSolicitudCotizacionId":{"Id":12},"NumeroSolicitud":"SOL-12","Vigencia":2026,"Titulo":"Adjudicada","FechaCierre":"2026-12-01","TipoBienServicioId":8213,"EstadoId":8199},
			{"Id":105,"MstSolicitudCotizacionId":{"Id":15},"NumeroSolicitud":"SOL-15","Vigencia":2026,"Titulo":"Borrador","EstadoId":8194}
		]}`,
		"mst_cotizacion": `{"Success":true,"Status":"200","Data":[
			{"Id":200,"RelSolicitudCotizacionProveedorId":{"Id":1},"Activo":true},
			{"Id":202,"RelSolicitudCotizacionProveedorId":{"Id":4},"Activo":true}
		]}`,
		"hist_mst_cotizacion": `{"Success":true,"Status":"200","Data":[
			{"Id":300,"MstCotizacionId":{"Id":200},"EstadoId":8543,"FechaEnvio":"2026-12-03","RegistroActual":true,"Activo":true},
			{"Id":302,"MstCotizacionId":{"Id":202},"EstadoId":0,"FechaEnvio":"2026-11-30","RegistroActual":true,"Activo":true}
		]}`,
		"decision_solicitante": `{"Success":true,"Status":"200","Data":[{"Id":400,"RelSolicitudCotizacionProveedorId":{"Id":4},"ResultadoId":1,"Activo":true}]}`,
		"hist_mst_solicitud_cotizacion_estado_hist": `{"Success":true,"Status":"200","Data":[
			{"Id":500,"EstadoHistId":8199,"HistMstSolicitudCotizacionId":{"Id":102},"FechaCreacion":"2026-12-01T10:00:00-05:00","Activo":true}
		]}`,
	}
}

func TestListarProveedorDerivaEstadosYVisibilidad(t *testing.T) {
	crud := &crudProveedorFalso{fixtures: fixturesProveedorPrueba(), consultas: map[string][]url.Values{}}
	nuevoProveedorCRUDFalso(t, crud)
	servicio := servicioProveedorPrueba(catalogosProveedorPrueba())

	resultado, err := servicio.ListarProveedor(context.Background(), 100, SolicitudProveedorFiltros{
		Pagina: 0, Tamanio: 10,
	})
	if err != nil {
		t.Fatalf("ListarProveedor devolvió error: %v", err)
	}
	if resultado.Total != 3 || len(resultado.Data) != 3 {
		t.Fatalf("resultado = %+v", resultado)
	}

	porRaiz := map[int]struct {
		estado string
		limite string
	}{}
	for _, fila := range resultado.Data {
		limite := ""
		if fila.FechaLimiteObservaciones != nil {
			limite = *fila.FechaLimiteObservaciones
		}
		porRaiz[fila.SolicitudId] = struct {
			estado string
			limite string
		}{fila.EstadoPostulacion, limite}
	}
	if porRaiz[10].estado != EstadoPostulacionPendienteAjuste {
		t.Fatalf("raíz 10 estado = %q", porRaiz[10].estado)
	}
	for _, fila := range resultado.Data {
		if fila.SolicitudId == 10 && fila.EstadoPostulacionId != 8543 {
			t.Fatalf("raíz 10 EstadoPostulacionId = %d, se esperaba 8543", fila.EstadoPostulacionId)
		}
	}
	if porRaiz[11].estado != EstadoPostulacionVencida {
		t.Fatalf("raíz 11 estado = %q", porRaiz[11].estado)
	}
	if porRaiz[12].estado != EstadoPostulacionAdjudicada ||
		porRaiz[12].limite != "2026-12-08T23:59:59-05:00" {
		t.Fatalf("raíz 12 = %+v", porRaiz[12])
	}

	if len(crud.consultas["/v1/rel_solicitud_cotizacion_proveedor"]) == 0 ||
		!strings.Contains(crud.consultas["/v1/rel_solicitud_cotizacion_proveedor"][0].Get("query"), "ProveedorId__in:500") {
		t.Fatalf("consultas invitación = %+v", crud.consultas["/v1/rel_solicitud_cotizacion_proveedor"])
	}
	if len(crud.consultas["/v1/hist_mst_solicitud_cotizacion"]) == 0 ||
		!strings.Contains(crud.consultas["/v1/hist_mst_solicitud_cotizacion"][0].Get("query"), "MstSolicitudCotizacionId__Id__in:") {
		t.Fatalf("consultas historial = %+v", crud.consultas["/v1/hist_mst_solicitud_cotizacion"])
	}
}

func TestListarProveedorFiltraPorEstadoGrupoDependenciaYPagina(t *testing.T) {
	crud := &crudProveedorFalso{fixtures: fixturesProveedorPrueba(), consultas: map[string][]url.Values{}}
	nuevoProveedorCRUDFalso(t, crud)
	servicio := servicioProveedorPrueba(catalogosProveedorPrueba())

	dependencia := 77
	resultado, err := servicio.ListarProveedor(context.Background(), 100, SolicitudProveedorFiltros{
		Dependencia: &dependencia,
		Estado:      EstadoPostulacionAdjudicada,
		Orden:       "asc",
		Pagina:      0,
		Tamanio:     10,
	})
	if err != nil {
		t.Fatalf("ListarProveedor devolvió error: %v", err)
	}
	// El filtro de dependencia se aplica en el CRUD; el fixture no lo aplica,
	// así que se verifica que el query lo incluya y que el estado filtre a una fila.
	if resultado.Total != 1 || len(resultado.Data) != 1 ||
		resultado.Data[0].EstadoPostulacion != EstadoPostulacionAdjudicada {
		t.Fatalf("resultado = %+v", resultado)
	}
	if !strings.Contains(crud.consultas["/v1/hist_mst_solicitud_cotizacion"][0].Get("query"),
		"DependenciaSolicitanteId:77") {
		t.Fatalf("query = %q", crud.consultas["/v1/hist_mst_solicitud_cotizacion"][0].Get("query"))
	}

	grupo, err := servicio.ListarProveedor(context.Background(), 100, SolicitudProveedorFiltros{
		Grupo: GrupoProveedorCerradas, Pagina: 0, Tamanio: 10,
	})
	if err != nil {
		t.Fatalf("ListarProveedor grupo devolvió error: %v", err)
	}
	if grupo.Total != 2 {
		t.Fatalf("grupo cerradas total = %d, data = %+v", grupo.Total, grupo.Data)
	}

	pagina, err := servicio.ListarProveedor(context.Background(), 100, SolicitudProveedorFiltros{
		Orden: "asc", Pagina: 1, Tamanio: 2,
	})
	if err != nil {
		t.Fatalf("ListarProveedor página devolvió error: %v", err)
	}
	if pagina.Total != 3 || len(pagina.Data) != 1 || pagina.Data[0].SolicitudId != 12 {
		t.Fatalf("página = %+v", pagina)
	}
}

func TestListarProveedorSinProveedorActivoDevuelveVacio(t *testing.T) {
	crud := &crudProveedorFalso{
		fixtures:  map[string]string{"proveedor": `{"Success":true,"Status":"200","Total":0,"Data":[]}`},
		consultas: map[string][]url.Values{},
	}
	nuevoProveedorCRUDFalso(t, crud)
	servicio := servicioProveedorPrueba(catalogosProveedorPrueba())

	resultado, err := servicio.ListarProveedor(context.Background(), 100, SolicitudProveedorFiltros{Tamanio: 10})
	if err != nil {
		t.Fatalf("ListarProveedor devolvió error: %v", err)
	}
	if resultado.Total != 0 || resultado.Data == nil || len(resultado.Data) != 0 {
		t.Fatalf("resultado = %+v", resultado)
	}
	if len(crud.consultas["/v1/rel_solicitud_cotizacion_proveedor"]) != 0 {
		t.Fatalf("no se debía consultar invitaciones: %+v", crud.consultas)
	}
}

func TestListarProveedorValidaFiltros(t *testing.T) {
	casos := []struct {
		nombre  string
		tercero int
		filtros SolicitudProveedorFiltros
	}{
		{"tercero inválido", 0, SolicitudProveedorFiltros{Tamanio: 10}},
		{"estado desconocido", 100, SolicitudProveedorFiltros{Estado: "NO_EXISTE", Tamanio: 10}},
		{"grupo inválido", 100, SolicitudProveedorFiltros{Grupo: "otro", Tamanio: 10}},
		{"orden inválido", 100, SolicitudProveedorFiltros{Orden: "vertical", Tamanio: 10}},
		{"dependencia inválida", 100, SolicitudProveedorFiltros{Dependencia: entero(0), Tamanio: 10}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			servicio := servicioProveedorPrueba(&resolvedorListadoFalso{})
			_, err := servicio.ListarProveedor(context.Background(), c.tercero, c.filtros)
			var solicitudErr *SolicitudError
			if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadRequest {
				t.Fatalf("error = %#v, se esperaba 400", err)
			}
		})
	}
}

func TestDerivarEstadoPostulacionMaquinaEstados(t *testing.T) {
	ahora := time.Date(2026, 12, 20, 12, 0, 0, 0, zonaColombiaProveedor)
	abierta := "2026-12-31"
	cerrada := "2026-12-01"
	casos := []struct {
		nombre       string
		estadoGlobal string
		cierre       string
		oferta       bool
		persistido   string
		decision     bool
		decisionRaiz bool
		esperado     string
	}{
		{"borrador abierto sin oferta", "ENVIADA_PROV_COT", abierta, false, "", false, false, EstadoPostulacionAplicando},
		{"vencida cerrada sin oferta", "ENVIADA_PROV_COT", cerrada, false, "", false, false, EstadoPostulacionVencida},
		{"oferta enviada en recepción", "ENVIADA_PROV_COT", abierta, true, "", false, false, EstadoPostulacionOfertaEnviada},
		{"pendiente ajuste persistido", "EN_EVALUACION_COT", cerrada, true, EstadoPostulacionPendienteAjuste, false, false, EstadoPostulacionPendienteAjuste},
		{"ajuste confirmado persistido", "EN_EVALUACION_COT", cerrada, true, EstadoPostulacionAjusteConfirmado, false, false, EstadoPostulacionAjusteConfirmado},
		{"en evaluación", "EN_EVALUACION_COT", cerrada, true, "", false, false, EstadoPostulacionEnEvaluacion},
		{"adjudicada", "ADJUDICADA_COT", cerrada, true, "", true, true, EstadoPostulacionAdjudicada},
		{"no adjudicada", "ADJUDICADA_COT", cerrada, true, "", false, true, EstadoPostulacionNoAdjudicada},
		{"adjudicada confirmada", "ADJUDICADA_CONF_COT", cerrada, true, "", true, true, EstadoPostulacionAdjudicadaConf},
		{"no adjudicada confirmada", "ADJUDICADA_CONF_COT", cerrada, true, "", false, true, EstadoPostulacionNoAdjudicadaConf},
		{"desierta", "DESIERTA_COT", cerrada, true, "", false, false, EstadoPostulacionNoAdjudicadaConf},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			var cierre *string
			if c.cierre != "" {
				cierre = &c.cierre
			}
			estado, _ := derivarEstadoPostulacion(c.estadoGlobal, cierre, c.oferta, c.persistido,
				c.decision, c.decisionRaiz, ahora)
			if estado != c.esperado {
				t.Fatalf("estado = %q, se esperaba %q", estado, c.esperado)
			}
		})
	}
}

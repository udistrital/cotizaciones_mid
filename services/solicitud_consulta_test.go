package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
)

// crudListadoFalso simula el GET de hist_mst_solicitud_cotizacion y guarda
// la consulta recibida.
type crudListadoFalso struct {
	mu               sync.Mutex
	status           int // 0 = 200
	cuerpo           string
	cuerpoVersiones  string
	consulta         url.Values
	consultasVersion []url.Values
	llamadas         int
}

func (f *crudListadoFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodGet || r.URL.Path != "/v1/hist_mst_solicitud_cotizacion" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	f.llamadas++
	consulta := r.URL.Query()
	if strings.Contains(consulta.Get("query"), "MstSolicitudCotizacionId.Id__in:") {
		f.consultasVersion = append(f.consultasVersion, consulta)
		cuerpo := f.cuerpoVersiones
		if cuerpo == "" {
			cuerpo = `{"Success":true,"Data":[],"Total":0}`
		}
		_, _ = io.WriteString(w, cuerpo)
		return
	}
	f.consulta = consulta
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	_, _ = io.WriteString(w, f.cuerpo)
}

func nuevoCRUDListadoFalso(t *testing.T, f *crudListadoFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	if err := beego.AppConfig.Set(claveHostCotizaciones, srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar el host del CRUD: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set(claveHostCotizaciones, anterior) })
}

// filaVersion arma una versión como la devuelve el CRUD.
func filaVersion(versionID, mstID, estadoID int, vigente, activa, mstActiva bool) string {
	return fmt.Sprintf(`{"Id":%d,"MstSolicitudCotizacionId":{"Id":%d,"Activo":%v},"NumeroSolicitud":"SOL-%d",`+
		`"Vigencia":2026,"Titulo":"Compra %d","FechaApertura":"2026-12-01","FechaCierre":null,"EstadoId":%d,`+
		`"UnidadEjecutoraId":null,"DependenciaSolicitanteId":7,"OrdenadorGastoId":null,`+
		`"RegistroActual":%v,"Activo":%v,"FechaModificacion":"2026-12-13T10:00:00-05:00"}`,
		versionID, mstID, mstActiva, mstID, mstID, estadoID, vigente, activa)
}

func nuevoListado() *SolicitudConsultaService {
	return NewSolicitudConsultaService("EST_SOL_COT", &parametrosEstadoFalso{})
}

func TestListarSolicitudesDevuelveVigentesConCodigo(t *testing.T) {
	crud := &crudListadoFalso{cuerpo: fmt.Sprintf(`{"Success":true,"Data":[%s,%s,%s],"Total":12}`,
		filaVersion(30, 3, idsEstadoPrueba[EstadoBorrador], true, true, true),
		filaVersion(31, 4, 2, true, true, true),                               // estado desconocido
		filaVersion(32, 5, idsEstadoPrueba[EstadoEnviada], false, true, true), // versión no vigente
	)}
	nuevoCRUDListadoFalso(t, crud)

	listado, err := nuevoListado().Listar(context.Background(), models.FiltroSolicitudes{})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if listado.Total != 12 || len(listado.Solicitudes) != 1 {
		t.Fatalf("listado inesperado: total=%d filas=%d", listado.Total, len(listado.Solicitudes))
	}
	primera := listado.Solicitudes[0]
	if primera.SolicitudId != 3 || primera.VersionId != 30 || primera.EstadoCodigo != EstadoBorrador ||
		primera.EstadoId != idsEstadoPrueba[EstadoBorrador] || *primera.Titulo != "Compra 3" ||
		*primera.FechaApertura != "2026-12-01" || primera.FechaCierre != nil || *primera.DependenciaSolicitanteId != 7 {
		t.Fatalf("fila inesperada: %+v", primera)
	}

	q := crud.consulta
	if q.Get("query") != consultaVersionesVigente+",EstadoId__in:101|102|103|104|105|106|107|108|109|110|111|112|113" || q.Get("limit") != "10" || q.Get("offset") != "0" ||
		q.Get("sortby") != "FechaModificacion,Id" || q.Get("order") != "desc,desc" {
		t.Fatalf("consulta inesperada al CRUD: %v", q)
	}
}

func TestListarSolicitudesIncluyeNumeroYCantidadDeVersiones(t *testing.T) {
	crud := &crudListadoFalso{
		cuerpo: fmt.Sprintf(`{"Success":true,"Data":[%s],"Total":1}`,
			filaVersion(30, 3, idsEstadoPrueba[EstadoEnviada], true, true, true)),
		cuerpoVersiones: fmt.Sprintf(`{"Success":true,"Data":[%s,%s],"Total":2}`,
			versionHistorialJSON(20, 3, idsEstadoPrueba[EstadoEnviada], false, 0, "2026-12-01T09:00:00-05:00", 100),
			versionHistorialJSON(30, 3, idsEstadoPrueba[EstadoEnviada], true, 20, "2026-12-10T09:00:00-05:00", 100),
		),
	}
	nuevoCRUDListadoFalso(t, crud)

	listado, err := nuevoListado().Listar(context.Background(), models.FiltroSolicitudes{})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(listado.Solicitudes) != 1 || listado.Solicitudes[0].NumeroVersion != 2 ||
		listado.Solicitudes[0].CantidadVersiones != 2 {
		t.Fatalf("versión de la fila inesperada: %+v", listado.Solicitudes)
	}
	if len(crud.consultasVersion) != 1 ||
		crud.consultasVersion[0].Get("query") != "MstSolicitudCotizacionId.Id__in:3,Activo:true" {
		t.Fatalf("consulta de versiones inesperada: %+v", crud.consultasVersion)
	}
}

func TestListarSolicitudesAplicaFiltros(t *testing.T) {
	crud := &crudListadoFalso{cuerpo: `{"Success":true,"Data":[],"Total":0}`}
	nuevoCRUDListadoFalso(t, crud)

	listado, err := nuevoListado().Listar(context.Background(), models.FiltroSolicitudes{
		Vigencia: 2026, Estado: " en_evaluacion_cot ", Busqueda: "  papel, tinta|toner ", Limit: 25, Offset: 50,
	})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if listado.Solicitudes == nil || len(listado.Solicitudes) != 0 {
		t.Fatalf("se esperaba una lista vacía, no nil: %+v", listado)
	}
	espera := fmt.Sprintf(`%s,Vigencia:2026,EstadoId:%d,Titulo__icontains:papel tinta\|toner`,
		consultaVersionesVigente, idsEstadoPrueba[EstadoEnEvaluacion])
	if got := crud.consulta.Get("query"); got != espera {
		t.Fatalf("query=%q\nespera=%q", got, espera)
	}
	if crud.consulta.Get("limit") != "25" || crud.consulta.Get("offset") != "50" {
		t.Fatalf("paginación inesperada: %v", crud.consulta)
	}
}

func TestListarSolicitudesFiltraPorSolicitudYNumero(t *testing.T) {
	crud := &crudListadoFalso{cuerpo: fmt.Sprintf(`{"Success":true,"Data":[%s],"Total":1}`,
		filaVersion(30, 3, idsEstadoPrueba[EstadoBorrador], true, true, true))}
	nuevoCRUDListadoFalso(t, crud)

	listado, err := nuevoListado().Listar(context.Background(), models.FiltroSolicitudes{
		SolicitudId: 3, Numero: " SOL-3 ", Limit: 1,
	})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(listado.Solicitudes) != 1 || listado.Solicitudes[0].SolicitudId != 3 {
		t.Fatalf("listado inesperado: %+v", listado)
	}
	espera := consultaVersionesVigente + ",EstadoId__in:101|102|103|104|105|106|107|108|109|110|111|112|113,MstSolicitudCotizacionId.Id:3,NumeroSolicitud:SOL-3"
	if got := crud.consulta.Get("query"); got != espera {
		t.Fatalf("query=%q\nespera=%q", got, espera)
	}
}

func TestListarSolicitudesFiltrosInvalidos(t *testing.T) {
	casos := map[string]models.FiltroSolicitudes{
		"limit negativo":        {Limit: -1},
		"limit muy grande":      {Limit: 101},
		"offset negativo":       {Offset: -5},
		"vigencia inválida":     {Vigencia: 26},
		"estado inexistente":    {Estado: "VALIDADA"},
		"búsqueda muy larga":    {Busqueda: string(make([]rune, 101))},
		"solicitudId negativo":  {SolicitudId: -3},
		"número con coma":       {Numero: "SOL-1,Activo:false"},
		"número con dos puntos": {Numero: "SOL:1"},
	}
	for nombre, filtro := range casos {
		t.Run(nombre, func(t *testing.T) {
			crud := &crudListadoFalso{cuerpo: `{"Success":true,"Data":[],"Total":0}`}
			nuevoCRUDListadoFalso(t, crud)
			_, err := nuevoListado().Listar(context.Background(), filtro)
			if got := statusDe(t, err); got != http.StatusBadRequest {
				t.Fatalf("status=%d (%v)", got, err)
			}
			if crud.llamadas != 0 {
				t.Fatalf("no debía consultar el CRUD")
			}
		})
	}
}

func TestListarSolicitudesErrores(t *testing.T) {
	t.Run("el CRUD falla", func(t *testing.T) {
		nuevoCRUDListadoFalso(t, &crudListadoFalso{status: http.StatusInternalServerError, cuerpo: `{}`})
		_, err := nuevoListado().Listar(context.Background(), models.FiltroSolicitudes{})
		if got := statusDe(t, err); got != http.StatusBadGateway {
			t.Fatalf("status=%d", got)
		}
	})
	t.Run("el CRUD responde 404 sin registros", func(t *testing.T) {
		nuevoCRUDListadoFalso(t, &crudListadoFalso{status: http.StatusNotFound, cuerpo: `{}`})
		listado, err := nuevoListado().Listar(context.Background(), models.FiltroSolicitudes{})
		if err != nil || len(listado.Solicitudes) != 0 || listado.Total != 0 {
			t.Fatalf("se esperaba lista vacía: %+v %v", listado, err)
		}
	})
	t.Run("Parámetros rechaza el token", func(t *testing.T) {
		nuevoCRUDListadoFalso(t, &crudListadoFalso{cuerpo: `{"Data":[],"Total":0}`})
		s := NewSolicitudConsultaService("EST_SOL_COT",
			&parametrosEstadoFalso{err: &errorConsultaParametro{status: http.StatusUnauthorized}})
		_, err := s.Listar(context.Background(), models.FiltroSolicitudes{})
		if got := statusDe(t, err); got != http.StatusUnauthorized {
			t.Fatalf("status=%d", got)
		}
	})
	t.Run("sin configurar", func(t *testing.T) {
		_, err := NewSolicitudConsultaService("", nil).Listar(context.Background(), models.FiltroSolicitudes{})
		var e *SolicitudError
		if !errors.As(err, &e) || e.StatusCode != http.StatusInternalServerError {
			t.Fatalf("error inesperado: %v", err)
		}
	})
}

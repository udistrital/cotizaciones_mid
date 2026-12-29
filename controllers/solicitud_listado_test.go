package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

type servicioListadoFalso struct {
	resultado          models.SolicitudListadoData
	resultadoProveedor models.SolicitudListadoProveedorData
	err                error
	llamado            bool
	metodo             string
	tercero            int
	filtros            services.SolicitudListadoFiltros
	filtrosProveedor   services.SolicitudProveedorFiltros
}

func (f *servicioListadoFalso) ListarSolicitante(_ context.Context, terceroID int, filtros services.SolicitudListadoFiltros) (models.SolicitudListadoData, error) {
	f.llamado = true
	f.metodo = "solicitante"
	f.tercero = terceroID
	f.filtros = filtros
	return f.resultado, f.err
}

func (f *servicioListadoFalso) ListarEncargado(_ context.Context, terceroID int, filtros services.SolicitudListadoFiltros) (models.SolicitudListadoData, error) {
	f.llamado = true
	f.metodo = "encargado"
	f.tercero = terceroID
	f.filtros = filtros
	return f.resultado, f.err
}

func (f *servicioListadoFalso) ListarProveedor(_ context.Context, terceroID int, filtros services.SolicitudProveedorFiltros) (models.SolicitudListadoProveedorData, error) {
	f.llamado = true
	f.metodo = "proveedor"
	f.tercero = terceroID
	f.filtrosProveedor = filtros
	return f.resultadoProveedor, f.err
}

func ejecutarListado(
	t *testing.T,
	servicio SolicitudListadoServicio,
	accion string,
	terceroID string,
	query string,
) *httptest.ResponseRecorder {
	t.Helper()
	anterior := solicitudListadoServicio
	ConfigurarSolicitudListadoService(servicio)
	t.Cleanup(func() { ConfigurarSolicitudListadoService(anterior) })

	url := "/v1/solicitudes-cotizacion/solicitante/1"
	if accion == "GetAllEncargado" {
		url = "/v1/solicitudes-cotizacion/encargado/1"
	}
	if accion == "GetAllProveedor" {
		url = "/v1/solicitudes-cotizacion/proveedor/1"
	}
	if query != "" {
		url += "?" + query
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(strings.ToUpper("GET"), url, nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":terceroId", terceroID)

	c := &SolicitudListadoController{}
	c.Init(ctx, "SolicitudListadoController", accion, c)
	switch accion {
	case "GetAllSolicitante":
		c.GetAllSolicitante()
	case "GetAllEncargado":
		c.GetAllEncargado()
	case "GetAllProveedor":
		c.GetAllProveedor()
	default:
		t.Fatalf("acción no soportada: %s", accion)
	}
	return rec
}

func leerRespuestaListado(t *testing.T, rec *httptest.ResponseRecorder) utils.APIResponse {
	t.Helper()
	var resp utils.APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("respuesta no es JSON válido: %v\n%s", err, rec.Body.String())
	}
	return resp
}

// TestGetAllSolicitanteExitoso verifies filters and pagination reach the service.
func TestGetAllSolicitanteExitoso(t *testing.T) {
	servicio := &servicioListadoFalso{resultado: models.SolicitudListadoData{
		Total: 1, Pagina: 2, TamanioPagina: 25,
		Data: []models.SolicitudListadoItem{{Id: 15, Titulo: strPtr("Equipos")}},
	}}
	rec := ejecutarListado(t, servicio, "GetAllSolicitante", "100",
		"vigencia=2026&unidadEjecutora=8454&estados=8194|8195&tipo=BIEN&busqueda=equipos&pagina=2&tamanio=25")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuestaListado(t, rec)
	if !resp.Success || resp.Status != "200" {
		t.Fatalf("envelope = %+v", resp)
	}
	if !servicio.llamado || servicio.metodo != "solicitante" || servicio.tercero != 100 {
		t.Fatalf("servicio = %+v", servicio)
	}
	filtros := servicio.filtros
	if filtros.Vigencia == nil || *filtros.Vigencia != 2026 ||
		filtros.UnidadEjecutora == nil || *filtros.UnidadEjecutora != 8454 ||
		len(filtros.Estados) != 2 || filtros.Estados[0] != 8194 || filtros.Estados[1] != 8195 ||
		filtros.Tipo != "BIEN" || filtros.Busqueda != "equipos" ||
		filtros.Pagina != 2 || filtros.Tamanio != 25 {
		t.Fatalf("filtros = %+v", filtros)
	}
	data, _ := json.Marshal(resp.Data)
	if !strings.Contains(string(data), `"Total":1`) || !strings.Contains(string(data), `"Pagina":2`) ||
		!strings.Contains(string(data), `"TamanioPagina":25`) {
		t.Fatalf("Data = %s", data)
	}
}

// TestGetAllListadoRechazaEstadosInvalidos verifies invalid state lists do not
// reach the listing service.
func TestGetAllListadoRechazaEstadosInvalidos(t *testing.T) {
	casos := []struct {
		nombre  string
		estados string
	}{
		{"vacío", ""},
		{"no numérico", "abc"},
		{"cero", "8194|0"},
		{"negativo", "-1"},
		{"segmento vacío", "8194|"},
		{"segmento no numérico", "8194|abc"},
		{"repetido", "8194|8194"},
		{"fuera de rango", "2147483648"},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			servicio := &servicioListadoFalso{}
			rec := ejecutarListado(t, servicio, "GetAllSolicitante", "100",
				"estados="+caso.estados)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
			}
			if servicio.llamado {
				t.Fatal("no se debía llamar al service")
			}
		})
	}
}

// TestGetAllListadoRechazaEstadosEnParametrosRepetidos verifies estados is
// accepted as one delimited query value only.
func TestGetAllListadoRechazaEstadosEnParametrosRepetidos(t *testing.T) {
	servicio := &servicioListadoFalso{}
	rec := ejecutarListado(t, servicio, "GetAllSolicitante", "100",
		"estados=8194&estados=8195")
	if rec.Code != http.StatusBadRequest || servicio.llamado {
		t.Fatalf("código = %d, service llamado = %v, respuesta = %s",
			rec.Code, servicio.llamado, rec.Body.String())
	}
}

// TestGetAllListadoIgnoraEstadoLegado verifies the singular legacy parameter
// no longer filters or rejects the request.
func TestGetAllListadoIgnoraEstadoLegado(t *testing.T) {
	servicio := &servicioListadoFalso{}
	rec := ejecutarListado(t, servicio, "GetAllSolicitante", "100", "estado=no-numérico")
	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	if !servicio.llamado || len(servicio.filtros.Estados) != 0 {
		t.Fatalf("servicio = %+v", servicio)
	}
}

// TestGetAllEncargadoExitosoYDefaults verifies encargado defaults and routing.
func TestGetAllEncargadoExitosoYDefaults(t *testing.T) {
	servicio := &servicioListadoFalso{resultado: models.SolicitudListadoData{
		Total: 0, Pagina: 0, TamanioPagina: 10, Data: []models.SolicitudListadoItem{},
	}}
	rec := ejecutarListado(t, servicio, "GetAllEncargado", "292829", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	if servicio.metodo != "encargado" || servicio.tercero != 292829 {
		t.Fatalf("servicio = %+v", servicio)
	}
	if servicio.filtros.Pagina != 0 || servicio.filtros.Tamanio != 10 ||
		servicio.filtros.Vigencia != nil || servicio.filtros.UnidadEjecutora != nil ||
		len(servicio.filtros.Estados) != 0 || servicio.filtros.Tipo != "" || servicio.filtros.Busqueda != "" {
		t.Fatalf("filtros = %+v", servicio.filtros)
	}
}

func TestGetAllListadoParametrosInvalidos(t *testing.T) {
	casos := []struct {
		nombre  string
		tercero string
		query   string
	}{
		{"tercero no numérico", "abc", ""},
		{"tercero cero", "0", ""},
		{"vigencia no numérica", "100", "vigencia=abc"},
		{"vigencia cero", "100", "vigencia=0"},
		{"unidad cero", "100", "unidadEjecutora=0"},
		{"página negativa", "100", "pagina=-1"},
		{"página no numérica", "100", "pagina=abc"},
		{"tamaño cero", "100", "tamanio=0"},
		{"tamaño excesivo", "100", "tamanio=101"},
		{"tamaño no numérico", "100", "tamanio=abc"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			servicio := &servicioListadoFalso{}
			rec := ejecutarListado(t, servicio, "GetAllSolicitante", c.tercero, c.query)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
			}
			if servicio.llamado {
				t.Fatal("no se debía llamar al service")
			}
		})
	}
}

func TestGetAllListadoTraduceErroresDelService(t *testing.T) {
	casos := []struct {
		nombre  string
		err     error
		status  int
		mensaje string
	}{
		{"validación", &services.SolicitudError{StatusCode: 400, Message: "Parámetro inválido"}, 400, "Parámetro inválido"},
		{"CRUD caído", &services.SolicitudError{StatusCode: 502, Message: "No fue posible consultar las solicitudes de cotización", Cause: context.DeadlineExceeded}, 502, "No fue posible consultar las solicitudes de cotización"},
		{"inesperado", context.Canceled, 500, "Error interno al procesar la solicitud de cotización"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			rec := ejecutarListado(t, &servicioListadoFalso{err: c.err}, "GetAllSolicitante", "100", "")
			if rec.Code != c.status {
				t.Fatalf("código = %d, se esperaba %d\n%s", rec.Code, c.status, rec.Body.String())
			}
			resp := leerRespuestaListado(t, rec)
			if resp.Success || resp.Message != c.mensaje {
				t.Fatalf("envelope = %+v", resp)
			}
		})
	}
}

func TestGetAllListadoSinServicioConfigurado(t *testing.T) {
	anterior := solicitudListadoServicio
	ConfigurarSolicitudListadoService(nil)
	t.Cleanup(func() { ConfigurarSolicitudListadoService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/solicitudes-cotizacion/solicitante/100", nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":terceroId", "100")
	c := &SolicitudListadoController{}
	c.Init(ctx, "SolicitudListadoController", "GetAllSolicitante", c)
	c.GetAllSolicitante()
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("código = %d, se esperaba 500", rec.Code)
	}
}

func TestGetAllProveedorExitosoYFiltros(t *testing.T) {
	servicio := &servicioListadoFalso{resultadoProveedor: models.SolicitudListadoProveedorData{
		Total: 1, Pagina: 1, TamanioPagina: 20,
		Data: []models.SolicitudListadoProveedorItem{{Id: 15, EstadoPostulacion: "ADJUDICADA_POST"}},
	}}
	rec := ejecutarListado(t, servicio, "GetAllProveedor", "100",
		"vigencia=2026&unidadEjecutora=8454&dependencia=77&estado=ADJUDICADA_POST&tipo=BIEN&busqueda=equipos&grupo=cerradas&orden=asc&pagina=1&tamanio=20")
	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	if servicio.metodo != "proveedor" || servicio.tercero != 100 {
		t.Fatalf("servicio = %+v", servicio)
	}
	filtros := servicio.filtrosProveedor
	if filtros.Vigencia == nil || *filtros.Vigencia != 2026 ||
		filtros.UnidadEjecutora == nil || *filtros.UnidadEjecutora != 8454 ||
		filtros.Dependencia == nil || *filtros.Dependencia != 77 ||
		filtros.Estado != "ADJUDICADA_POST" || filtros.Tipo != "BIEN" ||
		filtros.Busqueda != "equipos" || filtros.Grupo != "cerradas" ||
		filtros.Orden != "asc" || filtros.Pagina != 1 || filtros.Tamanio != 20 {
		t.Fatalf("filtros = %+v", filtros)
	}
}

func TestGetAllProveedorParametrosInvalidos(t *testing.T) {
	casos := []struct {
		nombre  string
		tercero string
		query   string
	}{
		{"tercero inválido", "0", ""},
		{"dependencia inválida", "100", "dependencia=0"},
		{"página negativa", "100", "pagina=-1"},
		{"tamaño excesivo", "100", "tamanio=101"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			servicio := &servicioListadoFalso{}
			rec := ejecutarListado(t, servicio, "GetAllProveedor", c.tercero, c.query)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
			}
			if servicio.llamado {
				t.Fatal("no se debía llamar al service")
			}
		})
	}
}

func strPtr(s string) *string { return &s }

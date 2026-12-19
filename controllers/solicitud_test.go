package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

type servicioSolicitudFalso struct {
	resultado services.SolicitudResultado
	err       error
	llamado   bool
	metodo    string
	id        int
	numero    string
	entrada   models.SolicitudCreacion
	cuerpo    []byte
	terceroID *int
}

func (f *servicioSolicitudFalso) Crear(_ context.Context, entrada models.SolicitudCreacion) (services.SolicitudResultado, error) {
	f.llamado = true
	f.metodo = "Crear"
	f.entrada = entrada
	return f.resultado, f.err
}

func (f *servicioSolicitudFalso) Actualizar(_ context.Context, id int, cuerpo []byte) (services.SolicitudResultado, error) {
	f.llamado = true
	f.metodo = "Actualizar"
	f.id = id
	f.cuerpo = cuerpo
	return f.resultado, f.err
}

func (f *servicioSolicitudFalso) Obtener(_ context.Context, id int, terceroID *int) (services.SolicitudResultado, error) {
	f.llamado = true
	f.metodo = "Obtener"
	f.id = id
	f.terceroID = terceroID
	return f.resultado, f.err
}

func (f *servicioSolicitudFalso) Cancelar(_ context.Context, id int, cuerpo []byte) (services.SolicitudResultado, error) {
	f.llamado = true
	f.metodo = "Cancelar"
	f.id = id
	f.cuerpo = cuerpo
	return f.resultado, f.err
}

func (f *servicioSolicitudFalso) ObtenerPorNumero(_ context.Context, numero string) (int, error) {
	f.llamado = true
	f.metodo = "ObtenerPorNumero"
	f.numero = numero
	return f.id, f.err
}

func ejecutarSolicitud(
	t *testing.T,
	servicio SolicitudServicio,
	accion string,
	params map[string]string,
	cuerpo, contentType string,
) *httptest.ResponseRecorder {
	t.Helper()
	anterior := solicitudServicio
	ConfigurarSolicitudService(servicio)
	t.Cleanup(func() { ConfigurarSolicitudService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(strings.ToUpper(accion), "/v1/solicitud", strings.NewReader(cuerpo))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	for clave, valor := range params {
		ctx.Input.SetParam(clave, valor)
	}
	ctx.Input.RequestBody = []byte(cuerpo)

	c := &SolicitudController{}
	c.Init(ctx, "SolicitudController", accion, c)
	switch accion {
	case "Post":
		c.Post()
	case "Put":
		c.Put()
	case "GetOne":
		c.GetOne()
	case "GetIdByNumeroSolicitud":
		c.GetIdByNumeroSolicitud()
	case "Cancelar":
		c.Cancelar()
	default:
		t.Fatalf("acción no soportada: %s", accion)
	}
	return rec
}

func leerRespuestaSolicitud(t *testing.T, rec *httptest.ResponseRecorder) utils.APIResponse {
	t.Helper()
	var resp utils.APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("respuesta no es JSON válido: %v\n%s", err, rec.Body.String())
	}
	return resp
}

const cuerpoCreacionValido = `{
	"UsuarioCreacionId": 100,
	"Vigencia": 2026,
	"UnidadEjecutoraId": 1,
	"NumeroNecesidad": "NEC-2026-00412",
	"Titulo": "Adquisición de servidores"
}`

func resultadoExitoso() services.SolicitudResultado {
	versionID := 20
	return services.SolicitudResultado{
		Data: models.SolicitudData{
			Id:          20,
			SolicitudId: 10,
			VersionId:   &versionID,
			EstadoId:    8194,
			Estado:      "BORRADOR_COT",
			Solicitud:   map[string]any{"Id": 20, "Titulo": "Adquisición de servidores"},
		},
	}
}

func TestPostSolicitudExitosa(t *testing.T) {
	servicio := &servicioSolicitudFalso{resultado: resultadoExitoso()}
	rec := ejecutarSolicitud(t, servicio, "Post", nil, cuerpoCreacionValido, "application/json")

	if rec.Code != http.StatusCreated {
		t.Fatalf("código = %d, se esperaba 201\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuestaSolicitud(t, rec)
	if !resp.Success || resp.Status != "201" || resp.Message != "Solicitud de cotización registrada en Borrador" {
		t.Fatalf("envelope = %+v", resp)
	}
	data, _ := json.Marshal(resp.Data)
	if !bytes.Contains(data, []byte(`"Id":20`)) ||
		!bytes.Contains(data, []byte(`"SolicitudId":10`)) ||
		!bytes.Contains(data, []byte(`"VersionId":20`)) {
		t.Fatalf("Data = %s", data)
	}
	if !servicio.llamado || servicio.metodo != "Crear" ||
		servicio.entrada.UsuarioCreacionId == nil || *servicio.entrada.UsuarioCreacionId != 100 ||
		servicio.entrada.Titulo == nil || *servicio.entrada.Titulo != "Adquisición de servidores" {
		t.Fatalf("el service recibió %+v", servicio.entrada)
	}
}

func TestPostSolicitudParcial(t *testing.T) {
	versionID := 20
	servicio := &servicioSolicitudFalso{resultado: services.SolicitudResultado{
		Data: models.SolicitudData{
			Id:          20,
			SolicitudId: 10,
			VersionId:   &versionID,
			EstadoId:    8194,
			Estado:      "BORRADOR_COT",
		},
		Avisos:  []utils.Aviso{{Path: "hist", Service: "cotizaciones", Message: "sin estado", Kind: "partial_creation"}},
		Parcial: true,
	}}
	rec := ejecutarSolicitud(t, servicio, "Post", nil, cuerpoCreacionValido, "application/json")

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("código = %d, se esperaba 206\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuestaSolicitud(t, rec)
	if resp.Success || resp.Status != "206" || resp.MetaData == nil || len(resp.MetaData.Errors) != 1 {
		t.Fatalf("envelope = %+v", resp)
	}
}

func TestPostSolicitudPeticionInvalida(t *testing.T) {
	casos := []struct {
		nombre, cuerpo, contentType string
	}{
		{"JSON inválido", `{"UsuarioCreacionId":`, "application/json"},
		{"campo desconocido", `{"UsuarioCreacionId":100,"Vigencia":2026,"UnidadEjecutoraId":1,"Titulo":"x","Activo":true}`, "application/json"},
		{"dos objetos", cuerpoCreacionValido + cuerpoCreacionValido, "application/json"},
		{"content-type no JSON", cuerpoCreacionValido, "text/plain"},
		{"cuerpo vacío", "", "application/json"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			servicio := &servicioSolicitudFalso{}
			rec := ejecutarSolicitud(t, servicio, "Post", nil, c.cuerpo, c.contentType)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
			}
			if resp := leerRespuestaSolicitud(t, rec); resp.Success || resp.Status != "400" {
				t.Fatalf("envelope = %+v", resp)
			}
			if servicio.llamado {
				t.Fatal("no se debía llamar al service")
			}
		})
	}
}

func TestPostSolicitudTraduceErroresDelService(t *testing.T) {
	casos := []struct {
		nombre  string
		err     error
		status  int
		mensaje string
	}{
		{"validación", &services.SolicitudError{StatusCode: 400, Message: "Titulo es obligatorio"}, 400, "Titulo es obligatorio"},
		{"conflicto", &services.SolicitudError{StatusCode: 409, Message: "La solicitud de cotización no está en estado Borrador"}, 409, "La solicitud de cotización no está en estado Borrador"},
		{"CRUD caído", &services.SolicitudError{StatusCode: 502, Message: "No fue posible registrar la solicitud de cotización", Cause: errors.New("dial tcp")}, 502, "No fue posible registrar la solicitud de cotización"},
		{"error inesperado", errors.New("algo raro"), 500, "Error interno al procesar la solicitud de cotización"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			rec := ejecutarSolicitud(t, &servicioSolicitudFalso{err: c.err}, "Post", nil, cuerpoCreacionValido, "application/json")
			if rec.Code != c.status {
				t.Fatalf("código = %d, se esperaba %d\n%s", rec.Code, c.status, rec.Body.String())
			}
			resp := leerRespuestaSolicitud(t, rec)
			if resp.Success || resp.Message != c.mensaje {
				t.Fatalf("envelope = %+v", resp)
			}
		})
	}
}

func TestGetIdByNumeroSolicitudExitosa(t *testing.T) {
	servicio := &servicioSolicitudFalso{id: 123}
	numero := "COT-2026-00125"

	rec := ejecutarSolicitud(t, servicio, "GetIdByNumeroSolicitud",
		map[string]string{":numeroSolicitud": "  " + numero + "  "}, "", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}

	resp := leerRespuestaSolicitud(t, rec)
	if !resp.Success || resp.Status != "200" ||
		resp.Message != "Solicitud consultada correctamente" {
		t.Fatalf("envelope = %+v", resp)
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		t.Fatalf("no se pudo serializar Data: %v", err)
	}
	var resultado map[string]int
	if err := json.Unmarshal(data, &resultado); err != nil {
		t.Fatalf("Data no tiene la estructura esperada: %s; error: %v", data, err)
	}
	if resultado["SolicitudId"] != 123 {
		t.Fatalf("SolicitudId = %d, se esperaba 123", resultado["SolicitudId"])
	}

	if !servicio.llamado || servicio.metodo != "ObtenerPorNumero" ||
		servicio.numero != numero {
		t.Fatalf("el service recibió método=%s, número=%q", servicio.metodo, servicio.numero)
	}
}

func TestGetIdByNumeroSolicitudVacio(t *testing.T) {
	servicio := &servicioSolicitudFalso{}
	rec := ejecutarSolicitud(t, servicio, "GetIdByNumeroSolicitud",
		map[string]string{":numeroSolicitud": "   "}, "", "")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
	}
	if servicio.llamado {
		t.Fatal("no se debía llamar al service")
	}
}

func TestGetIdByNumeroSolicitudTraduceErrorDelService(t *testing.T) {
	servicio := &servicioSolicitudFalso{
		err: &services.SolicitudError{
			StatusCode: http.StatusNotFound,
			Message:    "No se encontró una solicitud vigente con ese número",
		},
	}

	rec := ejecutarSolicitud(t, servicio, "GetIdByNumeroSolicitud",
		map[string]string{":numeroSolicitud": "COT-2026-00125"}, "", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("código = %d, se esperaba 404\n%s", rec.Code, rec.Body.String())
	}

	resp := leerRespuestaSolicitud(t, rec)
	if resp.Success || resp.Message != "No se encontró una solicitud vigente con ese número" {
		t.Fatalf("envelope = %+v", resp)
	}
	if !servicio.llamado || servicio.metodo != "ObtenerPorNumero" {
		t.Fatal("se esperaba invocar ObtenerPorNumero")
	}
}

func TestPutSolicitudExitosa(t *testing.T) {
	servicio := &servicioSolicitudFalso{resultado: resultadoExitoso()}
	cuerpo := `{"UsuarioModificacionId":200}`
	rec := ejecutarSolicitud(t, servicio, "Put", map[string]string{":id": "20"}, cuerpo, "application/json")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuestaSolicitud(t, rec)
	if !resp.Success || resp.Status != "200" {
		t.Fatalf("envelope = %+v", resp)
	}
	if !servicio.llamado || servicio.metodo != "Actualizar" || servicio.id != 20 || string(servicio.cuerpo) != cuerpo {
		t.Fatalf("el service recibió id=%d cuerpo=%s", servicio.id, servicio.cuerpo)
	}
}

func TestPutSolicitudIDInvalido(t *testing.T) {
	for _, id := range []string{"abc", "0", "-5"} {
		servicio := &servicioSolicitudFalso{}
		rec := ejecutarSolicitud(t, servicio, "Put", map[string]string{":id": id}, `{"UsuarioModificacionId":200}`, "application/json")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("id %q: código = %d, se esperaba 400", id, rec.Code)
		}
		if servicio.llamado {
			t.Fatalf("id %q: no se debía llamar al service", id)
		}
	}
}

func TestGetOneSolicitudExitosa(t *testing.T) {
	servicio := &servicioSolicitudFalso{resultado: resultadoExitoso()}
	rec := ejecutarSolicitud(t, servicio, "GetOne", map[string]string{":id": "20"}, "", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuestaSolicitud(t, rec)
	if !resp.Success || resp.Status != "200" {
		t.Fatalf("envelope = %+v", resp)
	}
	if !servicio.llamado || servicio.metodo != "Obtener" || servicio.id != 20 {
		t.Fatalf("el service recibió id=%d", servicio.id)
	}
}

func TestCancelarSolicitudExitosa(t *testing.T) {
	servicio := &servicioSolicitudFalso{resultado: resultadoExitoso()}
	cuerpo := `{"UsuarioModificacionId":100,"Justificacion":"Ya no se requiere"}`
	rec := ejecutarSolicitud(t, servicio, "Cancelar", map[string]string{":id": "20"}, cuerpo, "application/json")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuestaSolicitud(t, rec)
	if !resp.Success || resp.Status != "200" || resp.Message != "Solicitud de cotización cancelada" {
		t.Fatalf("envelope = %+v", resp)
	}
	if !servicio.llamado || servicio.metodo != "Cancelar" || servicio.id != 20 || string(servicio.cuerpo) != cuerpo {
		t.Fatalf("el service recibió id=%d cuerpo=%s", servicio.id, servicio.cuerpo)
	}
}

func TestCancelarSolicitudIDInvalido(t *testing.T) {
	servicio := &servicioSolicitudFalso{}
	rec := ejecutarSolicitud(t, servicio, "Cancelar", map[string]string{":id": "abc"}, `{"UsuarioModificacionId":100,"Justificacion":"x"}`, "application/json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("código = %d, se esperaba 400", rec.Code)
	}
	if servicio.llamado {
		t.Fatal("no se debía llamar al service")
	}
}

func TestGetOneSolicitudIDInvalido(t *testing.T) {
	servicio := &servicioSolicitudFalso{}
	rec := ejecutarSolicitud(t, servicio, "GetOne", map[string]string{":id": "x"}, "", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("código = %d, se esperaba 400", rec.Code)
	}
	if servicio.llamado {
		t.Fatal("no se debía llamar al service")
	}
}

func ejecutarGetOneConQuery(
	t *testing.T,
	servicio SolicitudServicio,
	id, query string,
) *httptest.ResponseRecorder {
	t.Helper()
	anterior := solicitudServicio
	ConfigurarSolicitudService(servicio)
	t.Cleanup(func() { ConfigurarSolicitudService(anterior) })

	rec := httptest.NewRecorder()
	url := "/v1/solicitud/" + id
	if query != "" {
		url += "?" + query
	}
	req := httptest.NewRequest(http.MethodGet, url, nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":id", id)
	c := &SolicitudController{}
	c.Init(ctx, "SolicitudController", "GetOne", c)
	c.GetOne()
	return rec
}

func TestGetOneSolicitudConTerceroValido(t *testing.T) {
	servicio := &servicioSolicitudFalso{resultado: resultadoExitoso()}
	rec := ejecutarGetOneConQuery(t, servicio, "20", "terceroId=100")
	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	if servicio.terceroID == nil || *servicio.terceroID != 100 {
		t.Fatalf("terceroID = %v, se esperaba 100", servicio.terceroID)
	}
}

func TestGetOneSolicitudTerceroInvalido(t *testing.T) {
	for _, valor := range []string{"0", "-1", "abc"} {
		servicio := &servicioSolicitudFalso{}
		rec := ejecutarGetOneConQuery(t, servicio, "20", "terceroId="+valor)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("terceroId %q: código = %d, se esperaba 400", valor, rec.Code)
		}
		if servicio.llamado {
			t.Fatalf("terceroId %q: no se debía llamar al service", valor)
		}
	}
}

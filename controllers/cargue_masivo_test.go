package controllers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
)

// servicioCargueFalso reemplaza al service de ítems y registra cómo lo llamaron.
type servicioCargueFalso struct {
	llamado   bool
	contenido []byte
	enlace    string
	usuario   int
	versionID int
	resultado services.ResultadoCargue
	err       error
}

func (f *servicioCargueFalso) CargueMasivo(_ context.Context, versionID int, contenido []byte,
	enlace string, usuarioID int) (services.ResultadoCargue, error) {
	f.llamado = true
	f.versionID = versionID
	f.contenido = contenido
	f.enlace = enlace
	f.usuario = usuarioID
	return f.resultado, f.err
}

func (f *servicioCargueFalso) Listar(context.Context, int) ([]models.DetalleSolicitud, error) {
	return nil, nil
}

func (f *servicioCargueFalso) Crear(context.Context, int, []byte) (models.DetalleSolicitud, error) {
	return models.DetalleSolicitud{}, nil
}

func (f *servicioCargueFalso) Actualizar(context.Context, int, int, []byte) (models.DetalleSolicitud, error) {
	return models.DetalleSolicitud{}, nil
}

func (f *servicioCargueFalso) Eliminar(context.Context, int, int) error { return nil }

// ejecutarCargue llama al método CargueMasivo del controlador con los parámetros
// de ruta y el cuerpo dados, y devuelve la respuesta grabada.
func ejecutarCargue(t *testing.T, servicio *servicioCargueFalso, params map[string]string, cuerpo string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := detalleSolicitudServicio
	ConfigurarDetalleSolicitudService(servicio)
	t.Cleanup(func() { ConfigurarDetalleSolicitudService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/solicitud/detalle/cargue-masivo/5", strings.NewReader(cuerpo))
	req.Header.Set("Content-Type", "application/json")

	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	for clave, valor := range params {
		ctx.Input.SetParam(clave, valor)
	}
	ctx.Input.RequestBody = []byte(cuerpo)

	c := &DetalleSolicitudController{}
	c.Init(ctx, "DetalleSolicitudController", "CargueMasivo", c)
	c.CargueMasivo()
	return rec
}

// cuerpoCargueValido es el cuerpo de un cargue con un archivo base64 de prueba.
const cuerpoCargueValido = `{"base64data":"UEsDBA==","enlace_plantilla":"https://plantilla.example/x.xlsx","UsuarioCreacionId":6635}`

func TestCargueMasivoIDInvalidoResponde400SinLlamar(t *testing.T) {
	servicio := &servicioCargueFalso{}
	rec := ejecutarCargue(t, servicio, map[string]string{":id": "0"}, cuerpoCargueValido)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, se esperaba 400", rec.Code)
	}
	if servicio.llamado {
		t.Fatal("el servicio se llamó con un identificador inválido")
	}
}

func TestCargueMasivoCuerpoInvalidoResponde400SinLeerElArchivo(t *testing.T) {
	casos := map[string]string{
		"base64data ausente":        `{"enlace_plantilla":"https://x","UsuarioCreacionId":6635}`,
		"base64data vacío":          `{"base64data":"","enlace_plantilla":"https://x","UsuarioCreacionId":6635}`,
		"base64data no es base64":   `{"base64data":"%%%","enlace_plantilla":"https://x","UsuarioCreacionId":6635}`,
		"enlace_plantilla ausente":  `{"base64data":"UEsDBA==","UsuarioCreacionId":6635}`,
		"enlace_plantilla vacío":    `{"base64data":"UEsDBA==","enlace_plantilla":"  ","UsuarioCreacionId":6635}`,
		"UsuarioCreacionId ausente": `{"base64data":"UEsDBA==","enlace_plantilla":"https://x"}`,
		"UsuarioCreacionId cero":    `{"base64data":"UEsDBA==","enlace_plantilla":"https://x","UsuarioCreacionId":0}`,
	}
	for nombre, cuerpo := range casos {
		t.Run(nombre, func(t *testing.T) {
			servicio := &servicioCargueFalso{}
			rec := ejecutarCargue(t, servicio, map[string]string{":id": "5"}, cuerpo)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, se esperaba 400", rec.Code)
			}
			if servicio.llamado {
				t.Fatal("el servicio se llamó con un cuerpo inválido")
			}
		})
	}
}

func TestCargueMasivoPasaArchivoDecodificadoYDatosAlServicio(t *testing.T) {
	servicio := &servicioCargueFalso{resultado: services.ResultadoCargue{Estado: http.StatusCreated, Registrado: true}}
	ejecutarCargue(t, servicio, map[string]string{":id": "5"}, cuerpoCargueValido)

	esperado, _ := base64.StdEncoding.DecodeString("UEsDBA==")
	if string(servicio.contenido) != string(esperado) {
		t.Fatalf("contenido = %q, se esperaba el archivo decodificado", servicio.contenido)
	}
	if servicio.versionID != 5 || servicio.enlace != "https://plantilla.example/x.xlsx" || servicio.usuario != 6635 {
		t.Fatalf("argumentos = versión %d enlace %q usuario %d", servicio.versionID, servicio.enlace, servicio.usuario)
	}
}

func TestCargueMasivoRespondeSegunElEstadoDelLote(t *testing.T) {
	casos := []struct {
		nombre     string
		resultado  services.ResultadoCargue
		estadoHTTP int
		success    bool
	}{
		{"todas creadas", services.ResultadoCargue{Estado: 201, Registrado: true}, 201, true},
		{"con rechazos", services.ResultadoCargue{Estado: 206, Registrado: true}, 206, false},
		{"registro no confirmado", services.ResultadoCargue{Estado: 502, Registrado: false}, 502, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			servicio := &servicioCargueFalso{resultado: c.resultado}
			rec := ejecutarCargue(t, servicio, map[string]string{":id": "5"}, cuerpoCargueValido)
			if rec.Code != c.estadoHTTP {
				t.Fatalf("status = %d, se esperaba %d", rec.Code, c.estadoHTTP)
			}
			var cuerpo map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
				t.Fatalf("respuesta no es JSON: %v", err)
			}
			if cuerpo["Success"] != c.success {
				t.Fatalf("Success = %v, se esperaba %v", cuerpo["Success"], c.success)
			}
			if _, ok := cuerpo["Data"]; !ok {
				t.Fatal("la respuesta no incluye Data con el resumen del lote")
			}
		})
	}
}

func TestCargueMasivoErrorDelServicioSeResponde(t *testing.T) {
	servicio := &servicioCargueFalso{err: &services.SolicitudError{StatusCode: http.StatusConflict, Message: "la versión no está en Borrador"}}
	rec := ejecutarCargue(t, servicio, map[string]string{":id": "5"}, cuerpoCargueValido)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, se esperaba 409", rec.Code)
	}
}

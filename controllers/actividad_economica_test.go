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

type servicioActividadEconomicaPrueba struct {
	actividad   models.ActividadEconomica
	actividades []models.ActividadEconomica
	err         error
	llamado     bool
	solicitudID int
	entrada     models.ActividadEconomicaEntrada
}

func (f *servicioActividadEconomicaPrueba) Registrar(
	_ context.Context,
	solicitudID int,
	entrada models.ActividadEconomicaEntrada,
) (models.ActividadEconomica, error) {
	f.llamado = true
	f.solicitudID = solicitudID
	f.entrada = entrada
	return f.actividad, f.err
}

func (f *servicioActividadEconomicaPrueba) ListarActivos(
	_ context.Context,
	solicitudID int,
) ([]models.ActividadEconomica, error) {
	f.llamado = true
	f.solicitudID = solicitudID
	return f.actividades, f.err
}

func ejecutarActividadEconomicaPrueba(
	t *testing.T,
	servicio ActividadEconomicaServicio,
	accion, id, cuerpo, contentType string,
) *httptest.ResponseRecorder {
	t.Helper()

	anterior := actividadEconomicaServicio
	ConfigurarActividadEconomicaService(servicio)
	t.Cleanup(func() {
		ConfigurarActividadEconomicaService(anterior)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		strings.ToUpper(accion),
		"/v1/actividad_economica/solicitud/"+id,
		strings.NewReader(cuerpo),
	)

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", id)
	ctx.Input.RequestBody = []byte(cuerpo)

	controller := &ActividadEconomicaController{}
	controller.Init(ctx, "ActividadEconomicaController", accion, controller)

	switch accion {
	case "GetAll":
		controller.GetAll()
	case "Post":
		controller.Post()
	default:
		t.Fatalf("acción no soportada: %s", accion)
	}

	return rec
}

func TestGetAllActividadesEconomicasExitoso(t *testing.T) {
	servicio := &servicioActividadEconomicaPrueba{
		actividades: []models.ActividadEconomica{
			{
				Id:                    10,
				SolicitudCotizacionId: 9428,
				ActividadEconomicaId:  123,
				Activo:                true,
			},
		},
	}

	rec := ejecutarActividadEconomicaPrueba(
		t, servicio, "GetAll", "9428", "", "",
	)

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}

	var respuesta struct {
		utils.APIResponse
		Data []models.ActividadEconomica `json:"Data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &respuesta); err != nil {
		t.Fatalf("respuesta JSON inválida: %v", err)
	}

	if !respuesta.Success || respuesta.Status != "200" {
		t.Fatalf("envelope inesperado: %+v", respuesta.APIResponse)
	}
	if len(respuesta.Data) != 1 {
		t.Fatalf("se recibieron %d actividades; se esperaba 1", len(respuesta.Data))
	}

	actividad := respuesta.Data[0]
	if actividad.Id != 10 ||
		actividad.SolicitudCotizacionId != 9428 ||
		actividad.ActividadEconomicaId != 123 ||
		!actividad.Activo {
		t.Fatalf("actividad devuelta inesperada: %+v", actividad)
	}

	if !servicio.llamado || servicio.solicitudID != 9428 {
		t.Fatalf("el servicio no recibió la solicitud esperada: %+v", servicio)
	}
}

func TestPostActividadEconomicaExitoso(t *testing.T) {
	servicio := &servicioActividadEconomicaPrueba{
		actividad: models.ActividadEconomica{
			Id:                    10,
			SolicitudCotizacionId: 9428,
			ActividadEconomicaId:  123,
			Activo:                true,
		},
	}

	rec := ejecutarActividadEconomicaPrueba(
		t,
		servicio,
		"Post",
		"9428",
		`{"ActividadEconomicaId":123}`,
		"application/json",
	)

	if rec.Code != http.StatusCreated {
		t.Fatalf("código = %d, se esperaba 201\n%s", rec.Code, rec.Body.String())
	}

	if !servicio.llamado ||
		servicio.solicitudID != 9428 ||
		servicio.entrada.ActividadEconomicaId != 123 {
		t.Fatalf("el servicio recibió datos inesperados: %+v", servicio)
	}
}

func TestPostActividadEconomicaPeticionInvalida(t *testing.T) {
	casos := []struct {
		nombre, id, cuerpo, contentType string
	}{
		{"ID no numérico", "abc", `{"ActividadEconomicaId":123}`, "application/json"},
		{"ID cero", "0", `{"ActividadEconomicaId":123}`, "application/json"},
		{"ID negativo", "-5", `{"ActividadEconomicaId":123}`, "application/json"},
		{"JSON inválido", "9428", `{"ActividadEconomicaId":`, "application/json"},
		{"campo desconocido", "9428", `{"ActividadEconomicaId":123,"Activo":true}`, "application/json"},
		{"Content-Type inválido", "9428", `{"ActividadEconomicaId":123}`, "text/plain"},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			servicio := &servicioActividadEconomicaPrueba{}

			rec := ejecutarActividadEconomicaPrueba(
				t, servicio, "Post", caso.id, caso.cuerpo, caso.contentType,
			)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
			}

			if servicio.llamado {
				t.Fatal("no se debía invocar el servicio con una petición inválida")
			}
		})
	}
}

func TestGetAllActividadEconomicaIdInvalido(t *testing.T) {
	servicio := &servicioActividadEconomicaPrueba{}

	rec := ejecutarActividadEconomicaPrueba(
		t, servicio, "GetAll", "abc", "", "",
	)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
	}

	if servicio.llamado {
		t.Fatal("no se debía invocar el servicio con un ID inválido")
	}
}

func TestActividadEconomicaSinServicioConfigurado(t *testing.T) {
	casos := []struct {
		nombre string
		accion string
	}{
		{"GET", "GetAll"},
		{"POST", "Post"},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			rec := ejecutarActividadEconomicaPrueba(
				t,
				nil,
				caso.accion,
				"9428",
				`{"ActividadEconomicaId":123}`,
				"application/json",
			)

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("código = %d, se esperaba 500\n%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPostActividadEconomicaTraduceErroresDelServicio(t *testing.T) {
	casos := []struct {
		nombre  string
		err     error
		status  int
		mensaje string
	}{
		{
			nombre:  "actividad inválida",
			err:     &services.ActividadEconomicaError{StatusCode: 400, Message: "Actividad económica inválida"},
			status:  http.StatusBadRequest,
			mensaje: "Actividad económica inválida",
		},
		{
			nombre:  "solicitud inexistente",
			err:     &services.ActividadEconomicaError{StatusCode: 404, Message: "La solicitud no existe"},
			status:  http.StatusNotFound,
			mensaje: "La solicitud no existe",
		},
		{
			nombre:  "actividad duplicada",
			err:     &services.ActividadEconomicaError{StatusCode: 409, Message: "La actividad ya está asociada"},
			status:  http.StatusConflict,
			mensaje: "La actividad ya está asociada",
		},
		{
			nombre:  "CRUD no disponible",
			err:     &services.ActividadEconomicaError{StatusCode: 502, Message: "No fue posible registrar la actividad"},
			status:  http.StatusBadGateway,
			mensaje: "No fue posible registrar la actividad",
		},
		{
			nombre:  "error inesperado",
			err:     context.DeadlineExceeded,
			status:  http.StatusInternalServerError,
			mensaje: "Error interno al procesar las actividades económicas",
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			servicio := &servicioActividadEconomicaPrueba{err: caso.err}

			rec := ejecutarActividadEconomicaPrueba(
				t,
				servicio,
				"Post",
				"9428",
				`{"ActividadEconomicaId":123}`,
				"application/json",
			)

			if rec.Code != caso.status {
				t.Fatalf("código = %d, se esperaba %d\n%s", rec.Code, caso.status, rec.Body.String())
			}

			if !servicio.llamado {
				t.Fatal("el servicio debía ser invocado")
			}
		})
	}
}

package controllers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"
)

func TestListadoYDescargaNoBloqueanBearerValidoCon503(t *testing.T) {
	tests := []struct {
		name        string
		action      string
		numero      string
		documentoID string
	}{
		{
			name:   "listado",
			action: "Listar",
			numero: "numero invalido",
		},
		{
			name:        "contenido",
			action:      "Descargar",
			numero:      "SOL-1",
			documentoID: "id invalido",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/solicitudes/documentos", nil)
			request.Header.Set("Authorization", "Bearer token-de-prueba")
			recorder := httptest.NewRecorder()
			ctx := beecontext.NewContext()
			ctx.Reset(recorder, request)
			ctx.Input.SetParam(":numeroSolicitud", test.numero)
			if test.documentoID != "" {
				ctx.Input.SetParam(":documentoId", test.documentoID)
			}

			controller := &DocumentoSolicitudController{}
			controller.Init(ctx, "DocumentoSolicitudController", test.action, nil)
			switch test.action {
			case "Listar":
				controller.Listar()
			case "Descargar":
				controller.Descargar()
			default:
				t.Fatalf("acción de prueba no soportada: %s", test.action)
			}

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, se esperaba 400 por parámetros inválidos; respuesta=%s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestContextoConBearerPropagaAuthorization(t *testing.T) {
	request := httptest.NewRequest("POST", "/v1/solicitudes/documentos/SOL-1", nil)
	request.Header.Set("Authorization", "Bearer token-de-prueba")

	ctx, ok := contextoConBearer(request)
	if !ok {
		t.Fatal("contextoConBearer() rechazó un Bearer no vacío")
	}
	if got := ctx.Value("Authorization"); got != "Bearer token-de-prueba" {
		t.Fatalf("Authorization en contexto = %v, want Bearer token-de-prueba", got)
	}
}

func TestContextoConBearerRechazaEncabezadosAusentesOVacios(t *testing.T) {
	tests := []struct {
		name          string
		authorization string
	}{
		{name: "missing", authorization: ""},
		{name: "wrong scheme", authorization: "Basic token"},
		{name: "empty bearer", authorization: "Bearer   "},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/v1/solicitudes/documentos/SOL-1", nil)
			request.Header.Set("Authorization", test.authorization)

			if _, ok := contextoConBearer(request); ok {
				t.Fatalf("contextoConBearer(%q) aceptó un encabezado inválido", test.authorization)
			}
		})
	}
}

package utils

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
)

// nuevoControllerPrueba arma un controller Beego con un ResponseRecorder para
// inspeccionar el status y el cuerpo que escriben los helpers.
func nuevoControllerPrueba() (*beego.Controller, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)

	c := &beego.Controller{}
	c.Init(ctx, "PruebaController", "Get", nil)
	return c, rec
}

func decodificarAPIResponse(t *testing.T, rec *httptest.ResponseRecorder) APIResponse {
	t.Helper()
	var resp APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("la respuesta no es un APIResponse válido: %v\ncuerpo: %s", err, rec.Body.String())
	}
	return resp
}

func TestWriteSuccessEscribeEnvelopeConStatusTexto(t *testing.T) {
	c, rec := nuevoControllerPrueba()

	WriteSuccess(c, http.StatusCreated, "Registro exitoso", map[string]int{"Id": 5})

	if rec.Code != http.StatusCreated {
		t.Fatalf("código HTTP = %d, se esperaba 201", rec.Code)
	}
	resp := decodificarAPIResponse(t, rec)
	if !resp.Success || resp.Status != "201" || resp.Message != "Registro exitoso" {
		t.Fatalf("envelope = %+v", resp)
	}
	data, ok := resp.Data.(map[string]any)
	if !ok || data["Id"] != float64(5) {
		t.Fatalf("Data = %#v", resp.Data)
	}
}

func TestWriteErrorEscribeEnvelopeFallido(t *testing.T) {
	c, rec := nuevoControllerPrueba()

	WriteError(c, http.StatusBadRequest, "La solicitud no es válida", nil)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("código HTTP = %d, se esperaba 400", rec.Code)
	}
	resp := decodificarAPIResponse(t, rec)
	if resp.Success || resp.Status != "400" || resp.Message != "La solicitud no es válida" || resp.Data != nil {
		t.Fatalf("envelope = %+v", resp)
	}
}

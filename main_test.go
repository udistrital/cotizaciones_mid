package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

func TestPropagacionAuthorization(t *testing.T) {
	const ruta = "/__test_authorization_propagation"
	const token = "Bearer token-ficticio-prueba"

	var authorization any

	configurarPropagacionAuthorization()

	beego.Handler(ruta, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Context().Value("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, ruta, nil)
	req.Header.Set("Authorization", token)
	rec := httptest.NewRecorder()

	beego.BeeApp.Handlers.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d; se esperaba %d", rec.Code, http.StatusNoContent)
	}

	if authorization != token {
		t.Fatalf("Authorization en contexto = %v; se esperaba %q", authorization, token)
	}
}

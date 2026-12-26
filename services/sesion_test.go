package services

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

// servidorSesion simula el userinfo y el CRUD de Terceros.
func servidorSesion(t *testing.T, statusUserInfo int, userInfo, terceros string) *SesionOAS {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer prueba" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(statusUserInfo)
		_, _ = io.WriteString(w, userInfo)
	})
	mux.HandleFunc("/v1/datos_identificacion", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") != "Numero:123,Activo:true" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, terceros)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	anterior, _ := beego.AppConfig.String(claveHostTerceros)
	_ = beego.AppConfig.Set(claveHostTerceros, srv.URL+"/v1")
	t.Cleanup(func() { _ = beego.AppConfig.Set(claveHostTerceros, anterior) })
	return NewSesionOAS(srv.URL + "/oauth2/userinfo")
}

func ctxSesionPrueba() context.Context {
	//nolint:staticcheck // utils_oas/request lee la llave "Authorization" como string.
	return context.WithValue(context.Background(), "Authorization", "Bearer prueba")
}

func TestSesionOASResuelveTerceroYRoles(t *testing.T) {
	s := servidorSesion(t, http.StatusOK,
		`{"documento":"123","role":"JEFE_DEPENDENCIA,Internal/everyone"}`,
		`[{"TerceroId":{"Id":45}}]`)
	sesion, err := s.Resolver(ctxSesionPrueba())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if sesion.TerceroId != 45 || len(sesion.Roles) != 2 || sesion.Roles[0] != "JEFE_DEPENDENCIA" {
		t.Fatalf("sesión inesperada: %+v", sesion)
	}
}

func TestSesionOASErrores(t *testing.T) {
	t.Run("sin token", func(t *testing.T) {
		s := servidorSesion(t, http.StatusOK, `{}`, `[]`)
		_, err := s.Resolver(context.Background())
		if got := statusDe(t, err); got != http.StatusUnauthorized {
			t.Fatalf("status=%d", got)
		}
	})
	t.Run("token rechazado", func(t *testing.T) {
		s := servidorSesion(t, http.StatusUnauthorized, `{}`, `[]`)
		_, err := s.Resolver(ctxSesionPrueba())
		if got := statusDe(t, err); got != http.StatusUnauthorized {
			t.Fatalf("status=%d", got)
		}
	})
	t.Run("usuario sin tercero", func(t *testing.T) {
		s := servidorSesion(t, http.StatusOK, `{"documento":"123","role":"JEFE_DEPENDENCIA"}`, `[{}]`)
		_, err := s.Resolver(ctxSesionPrueba())
		if got := statusDe(t, err); got != http.StatusForbidden {
			t.Fatalf("status=%d", got)
		}
	})
}

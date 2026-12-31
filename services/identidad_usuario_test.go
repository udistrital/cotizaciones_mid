package services

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

func prepararTercerosIdentidad(t *testing.T, respuesta string) {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/tercero" {
			t.Errorf("ruta inesperada: %s", r.URL.Path)
		}

		if got := r.URL.Query().Get("query"); got != "UsuarioWSO2:sub-prueba,Activo:true" {
			t.Errorf("filtro inesperado: %s", got)
		}

		if got := r.URL.Query().Get("limit"); got != "2" {
			t.Errorf("límite inesperado: %s", got)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, respuesta)
	}))
	t.Cleanup(srv.Close)

	anterior, _ := beego.AppConfig.String("TercerosCrudHost")
	if err := beego.AppConfig.Set("TercerosCrudHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar TercerosCrudHost: %v", err)
	}
	t.Cleanup(func() {
		_ = beego.AppConfig.Set("TercerosCrudHost", anterior)
	})
}

func TestResolverTerceroPorUsuarioWSO2(t *testing.T) {
	tests := []struct {
		nombre    string
		respuesta string
		esperado  int64
		error     error
	}{
		{
			nombre:    "tercero encontrado",
			respuesta: `[{"Id":25,"Activo":true,"UsuarioWSO2":"sub-prueba"}]`,
			esperado:  25,
		},
		{
			nombre:    "tercero no encontrado",
			respuesta: `[{}]`,
			error:     ErrIdentidadNoEncontrada,
		},
		{
			nombre: "identidad ambigua",
			respuesta: `[
				{"Id":25,"Activo":true,"UsuarioWSO2":"sub-prueba"},
				{"Id":26,"Activo":true,"UsuarioWSO2":"sub-prueba"}
			]`,
			error: ErrIdentidadAmbigua,
		},
	}

	for _, tt := range tests {
		t.Run(tt.nombre, func(t *testing.T) {
			prepararTercerosIdentidad(t, tt.respuesta)

			id, err := ResolverTerceroPorUsuarioWSO2(context.Background(), "sub-prueba")

			if tt.error != nil {
				if err != tt.error {
					t.Fatalf("error esperado %v; recibido %v", tt.error, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if id != tt.esperado {
				t.Fatalf("Id esperado %d; recibido %d", tt.esperado, id)
			}
		})
	}
}

func TestResolverTerceroPorUsuarioWSO2RechazaSubInvalido(t *testing.T) {
	_, err := ResolverTerceroPorUsuarioWSO2(context.Background(), "sub,invalido")
	if err == nil {
		t.Fatal("se esperaba error para un sub inválido")
	}
}

func TestObtenerURLUserInfo(t *testing.T) {
	t.Run("usa USERINFO_SERVICE cuando está configurada", func(t *testing.T) {
		t.Setenv("USERINFO_SERVICE", "https://wso2-pruebas.example.com/userinfo")

		got := obtenerURLUserInfo()
		esperado := "https://wso2-pruebas.example.com/userinfo"

		if got != esperado {
			t.Fatalf("URL esperada %q; recibida %q", esperado, got)
		}
	})

	t.Run("usa URL predeterminada cuando la variable está vacía", func(t *testing.T) {
		t.Setenv("USERINFO_SERVICE", "")

		got := obtenerURLUserInfo()
		if got != urlUserInfoWSO2Default {
			t.Fatalf("URL esperada %q; recibida %q", urlUserInfoWSO2Default, got)
		}
	})

	t.Run("elimina espacios de la variable configurada", func(t *testing.T) {
		t.Setenv("USERINFO_SERVICE", "  https://wso2-pruebas.example.com/userinfo  ")

		got := obtenerURLUserInfo()
		esperado := "https://wso2-pruebas.example.com/userinfo"

		if got != esperado {
			t.Fatalf("URL esperada %q; recibida %q", esperado, got)
		}
	})
}

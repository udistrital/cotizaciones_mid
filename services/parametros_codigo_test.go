package services

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	beego "github.com/beego/beego/v2/server/web"
)

// parametrosFalso simula la API de Parámetros: responde siempre status/cuerpo
// y guarda lo que recibió.
type parametrosFalso struct {
	mu            sync.Mutex
	status        int
	cuerpo        string
	llamadas      int
	ruta          string
	query         map[string]string
	authorization string
}

func (f *parametrosFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.llamadas++
	f.ruta = r.URL.Path
	f.query = map[string]string{}
	for k := range r.URL.Query() {
		f.query[k] = r.URL.Query().Get(k)
	}
	f.authorization = r.Header.Get("Authorization")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(f.status)
	_, _ = w.Write([]byte(f.cuerpo))
}

func nuevoParametrosFalso(t *testing.T, f *parametrosFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)

	anterior, _ := beego.AppConfig.String(claveHostParametros)
	if err := beego.AppConfig.Set(claveHostParametros, srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar el host de Parámetros: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set(claveHostParametros, anterior) })
}

const parametroBorrador = `{"Success":true,"Status":"200","Message":"Request successful","Data":[` +
	`{"Id":8194,"Nombre":"Borrador","CodigoAbreviacion":"BORRADOR","Activo":true,` +
	`"TipoParametroId":{"Id":218,"CodigoAbreviacion":"EST_SOL_COT"}}]}`

// ctxConToken simula lo que hace el filtro de main.go con el header.
func ctxConToken() context.Context {
	//lint:ignore SA1029 utils_oas/request lee la llave "Authorization" como string.
	return context.WithValue(context.Background(), "Authorization", "Bearer token-prueba") //nolint:staticcheck
}

func TestResolverPorCodigoEncuentraElParametro(t *testing.T) {
	p := &parametrosFalso{status: http.StatusOK, cuerpo: parametroBorrador}
	nuevoParametrosFalso(t, p)

	id, err := NewParametroResolver().ResolverPorCodigo(ctxConToken(), "EST_SOL_COT", "BORRADOR")
	if err != nil || id != 8194 {
		t.Fatalf("id=%d err=%v, se esperaba 8194", id, err)
	}
	if p.ruta != "/v1/parametro" {
		t.Fatalf("ruta = %q", p.ruta)
	}
	if q := p.query["query"]; q != "CodigoAbreviacion:BORRADOR,TipoParametroId.CodigoAbreviacion:EST_SOL_COT,Activo:true" {
		t.Fatalf("query = %q", q)
	}
	if p.authorization != "Bearer token-prueba" {
		t.Fatalf("Authorization reenviado = %q", p.authorization)
	}
}

func TestResolverPorCodigoUsaLaCache(t *testing.T) {
	p := &parametrosFalso{status: http.StatusOK, cuerpo: parametroBorrador}
	nuevoParametrosFalso(t, p)
	r := NewParametroResolver()
	ahora := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	r.ahora = func() time.Time { return ahora }

	for i := 0; i < 3; i++ {
		if id, err := r.ResolverPorCodigo(ctxConToken(), "EST_SOL_COT", "BORRADOR"); err != nil || id != 8194 {
			t.Fatalf("id=%d err=%v", id, err)
		}
	}
	if p.llamadas != 1 {
		t.Fatalf("llamadas a Parámetros = %d, se esperaba 1", p.llamadas)
	}

	ahora = ahora.Add(ttlParametroPositivo)
	if _, err := r.ResolverPorCodigo(ctxConToken(), "EST_SOL_COT", "BORRADOR"); err != nil {
		t.Fatal(err)
	}
	if p.llamadas != 2 {
		t.Fatalf("al vencer la caché se debía consultar de nuevo (llamadas=%d)", p.llamadas)
	}
}

func TestResolverPorCodigoNoEncontrado(t *testing.T) {
	casos := map[string]struct {
		status int
		cuerpo string
	}{
		"lista vacía":       {http.StatusOK, `{"Success":true,"Status":"200","Data":[]}`},
		"registro vacío":    {http.StatusOK, `{"Success":true,"Status":"200","Data":[{}]}`},
		"otro tipo":         {http.StatusOK, `{"Success":true,"Status":"200","Data":[{"Id":5,"CodigoAbreviacion":"BORRADOR","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"OTRO"}}]}`},
		"404 de Parámetros": {http.StatusNotFound, `{"Success":false,"Status":"404"}`},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			p := &parametrosFalso{status: c.status, cuerpo: c.cuerpo}
			nuevoParametrosFalso(t, p)
			r := NewParametroResolver()
			ahora := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
			r.ahora = func() time.Time { return ahora }

			for i := 0; i < 2; i++ {
				if _, err := r.ResolverPorCodigo(ctxConToken(), "EST_SOL_COT", "BORRADOR"); !errors.Is(err, errParametroNoEncontrado) {
					t.Fatalf("err = %v, se esperaba errParametroNoEncontrado", err)
				}
			}
			if p.llamadas != 1 {
				t.Fatalf("la ausencia se debía guardar en caché (llamadas=%d)", p.llamadas)
			}
			ahora = ahora.Add(ttlParametroNegativo)
			_, _ = r.ResolverPorCodigo(ctxConToken(), "EST_SOL_COT", "BORRADOR")
			if p.llamadas != 2 {
				t.Fatalf("la caché negativa debía vencer (llamadas=%d)", p.llamadas)
			}
		})
	}
}

func TestResolverPorCodigoVariasCoincidenciasUsaElMenorId(t *testing.T) {
	p := &parametrosFalso{status: http.StatusOK, cuerpo: `{"Success":true,"Status":"200","Data":[` +
		`{"Id":9000,"CodigoAbreviacion":"BORRADOR","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},` +
		`{"Id":8194,"CodigoAbreviacion":"BORRADOR","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}}]}`}
	nuevoParametrosFalso(t, p)

	id, err := NewParametroResolver().ResolverPorCodigo(ctxConToken(), "EST_SOL_COT", "BORRADOR")
	if err != nil || id != 8194 {
		t.Fatalf("id=%d err=%v, se esperaba 8194", id, err)
	}
}

func TestResolverPorCodigoErroresDeConsultaNoSeGuardan(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			p := &parametrosFalso{status: status, cuerpo: `{"Success":false}`}
			nuevoParametrosFalso(t, p)
			r := NewParametroResolver()

			for i := 0; i < 2; i++ {
				_, err := r.ResolverPorCodigo(ctxConToken(), "EST_SOL_COT", "BORRADOR")
				var consulta *errorConsultaParametro
				if !errors.As(err, &consulta) || consulta.status != status {
					t.Fatalf("err = %v, se esperaba errorConsultaParametro con status %d", err, status)
				}
			}
			if p.llamadas != 2 {
				t.Fatalf("los errores no se deben guardar en caché (llamadas=%d)", p.llamadas)
			}
		})
	}
}

func TestResolverPorCodigoCodigosInvalidos(t *testing.T) {
	p := &parametrosFalso{status: http.StatusOK, cuerpo: parametroBorrador}
	nuevoParametrosFalso(t, p)
	r := NewParametroResolver()

	casos := [][2]string{{"", "BORRADOR"}, {"EST_SOL_COT", " "}, {"EST_SOL_COT", "BORRADOR,Activo:false"}, {"A|B", "BORRADOR"}}
	for _, c := range casos {
		if _, err := r.ResolverPorCodigo(context.Background(), c[0], c[1]); err == nil {
			t.Fatalf("tipo=%q código=%q: se esperaba error", c[0], c[1])
		}
	}
	if p.llamadas != 0 {
		t.Fatal("no se debía consultar Parámetros con códigos inválidos")
	}
}

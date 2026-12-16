package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

// parametrosFalso simula la API de Parámetros y cuenta las consultas.
type parametrosFalso struct {
	mu       sync.Mutex
	llamadas int
	status   int
	cuerpo   string
	query    string
}

func (f *parametrosFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.llamadas++
	f.query = r.URL.Query().Get("query")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(f.status)
	_, _ = io.WriteString(w, f.cuerpo)
}

func nuevoParametrosFalso(t *testing.T, f *parametrosFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)

	anterior, _ := beego.AppConfig.String("ParametrosHost")
	if err := beego.AppConfig.Set("ParametrosHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar ParametrosHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("ParametrosHost", anterior) })
}

func TestResolverPorCodigoEligeElMenorId(t *testing.T) {
	falso := &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[
			{"Id":8195,"CodigoAbreviacion":"BORRADOR","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8194,"CodigoAbreviacion":"BORRADOR","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8193,"CodigoAbreviacion":"BORRADOR","Activo":false,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}}
		],"Total":3}`,
	}
	nuevoParametrosFalso(t, falso)

	resolvedor := NewParametroResolver()
	id, err := resolvedor.ResolverPorCodigo(context.Background(), "EST_SOL_COT", "BORRADOR")
	if err != nil {
		t.Fatalf("ResolverPorCodigo devolvió error: %v", err)
	}
	if id != 8194 {
		t.Fatalf("id = %d, se esperaba 8194", id)
	}
	if !strings.Contains(falso.query, "CodigoAbreviacion:BORRADOR") ||
		!strings.Contains(falso.query, "TipoParametroId.CodigoAbreviacion:EST_SOL_COT") ||
		!strings.Contains(falso.query, "Activo:true") {
		t.Fatalf("query inesperada: %s", falso.query)
	}
}

func TestResolverPorCodigoCacheaPositivo(t *testing.T) {
	falso := &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[
			{"Id":8194,"CodigoAbreviacion":"BORRADOR","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}}
		],"Total":1}`,
	}
	nuevoParametrosFalso(t, falso)

	resolvedor := NewParametroResolver()
	for i := 0; i < 3; i++ {
		if _, err := resolvedor.ResolverPorCodigo(context.Background(), "EST_SOL_COT", "BORRADOR"); err != nil {
			t.Fatalf("llamada %d: %v", i+1, err)
		}
	}
	if falso.llamadas != 1 {
		t.Fatalf("llamadas = %d, se esperaba 1 por caché", falso.llamadas)
	}
}

func TestResolverPorCodigoCacheaNegativo(t *testing.T) {
	falso := &parametrosFalso{
		status: http.StatusNotFound,
		cuerpo: `{"Success":false,"Status":"404","Data":null}`,
	}
	nuevoParametrosFalso(t, falso)

	resolvedor := NewParametroResolver()
	for i := 0; i < 2; i++ {
		if _, err := resolvedor.ResolverPorCodigo(context.Background(), "EST_SOL_COT", "BORRADOR"); err == nil {
			t.Fatal("se esperaba error de parámetro no encontrado")
		}
	}
	if falso.llamadas != 1 {
		t.Fatalf("llamadas = %d, se esperaba 1 por caché negativa", falso.llamadas)
	}
}

func TestResolverCatalogoDevuelveActivosYCacea(t *testing.T) {
	falso := &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[
			{"Id":8194,"CodigoAbreviacion":"BORRADOR","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8195,"CodigoAbreviacion":"PUBLICADA","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8196,"CodigoAbreviacion":"INACTIVO","Activo":false,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":9000,"CodigoAbreviacion":"BIEN","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"TIP_NEC_COT"}}
		],"Total":4}`,
	}
	nuevoParametrosFalso(t, falso)

	resolvedor := NewParametroResolver()
	valores, err := resolvedor.ResolverCatalogo(context.Background(), "EST_SOL_COT")
	if err != nil {
		t.Fatalf("ResolverCatalogo devolvió error: %v", err)
	}
	if len(valores) != 2 || valores[8194] != "BORRADOR" || valores[8195] != "PUBLICADA" {
		t.Fatalf("catálogo = %+v", valores)
	}
	if falso.query != "TipoParametroId.CodigoAbreviacion:EST_SOL_COT,Activo:true" {
		t.Fatalf("query inesperada: %s", falso.query)
	}
	for i := 0; i < 2; i++ {
		if _, err := resolvedor.ResolverCatalogo(context.Background(), "EST_SOL_COT"); err != nil {
			t.Fatalf("llamada %d: %v", i+1, err)
		}
	}
	if falso.llamadas != 1 {
		t.Fatalf("llamadas = %d, se esperaba 1 por caché", falso.llamadas)
	}
}

func TestResolverCatalogoSinParametros(t *testing.T) {
	falso := &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[],"Total":0}`,
	}
	nuevoParametrosFalso(t, falso)
	resolvedor := NewParametroResolver()
	_, err := resolvedor.ResolverCatalogo(context.Background(), "EST_SOL_COT")
	if !errors.Is(err, errParametroNoEncontrado) {
		t.Fatalf("error = %v, se esperaba errParametroNoEncontrado", err)
	}
}

func TestResolverPorCodigoPropagaStatus(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		falso := &parametrosFalso{
			status: status,
			cuerpo: `{"Success":false,"Status":"401","Data":null}`,
		}
		nuevoParametrosFalso(t, falso)

		resolvedor := NewParametroResolver()
		_, err := resolvedor.ResolverPorCodigo(context.Background(), "EST_SOL_COT", "BORRADOR")
		if err == nil {
			t.Fatalf("status %d: se esperaba error", status)
		}
		var consulta *errorConsultaParametro
		if !errors.As(err, &consulta) {
			t.Fatalf("status %d: se esperaba *errorConsultaParametro, se obtuvo %T", status, err)
		}
		if consulta.status != status {
			t.Fatalf("status = %d, se esperaba %d", consulta.status, status)
		}
	}
}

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
			{"Id":8195,"CodigoAbreviacion":"BORRADOR_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8194,"CodigoAbreviacion":"BORRADOR_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8193,"CodigoAbreviacion":"BORRADOR_COT","Activo":false,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}}
		],"Total":3}`,
	}
	nuevoParametrosFalso(t, falso)

	resolvedor := NewParametroResolver()
	id, err := resolvedor.ResolverPorCodigo(context.Background(), "EST_SOL_COT", "BORRADOR_COT")
	if err != nil {
		t.Fatalf("ResolverPorCodigo devolvió error: %v", err)
	}
	if id != 8194 {
		t.Fatalf("id = %d, se esperaba 8194", id)
	}
	if !strings.Contains(falso.query, "CodigoAbreviacion:BORRADOR_COT") ||
		!strings.Contains(falso.query, "TipoParametroId.CodigoAbreviacion:EST_SOL_COT") ||
		!strings.Contains(falso.query, "Activo:true") {
		t.Fatalf("query inesperada: %s", falso.query)
	}
}

func TestResolverPorCodigoCacheaPositivo(t *testing.T) {
	falso := &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[
			{"Id":8194,"CodigoAbreviacion":"BORRADOR_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}}
		],"Total":1}`,
	}
	nuevoParametrosFalso(t, falso)

	resolvedor := NewParametroResolver()
	for i := 0; i < 3; i++ {
		if _, err := resolvedor.ResolverPorCodigo(context.Background(), "EST_SOL_COT", "BORRADOR_COT"); err != nil {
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
		if _, err := resolvedor.ResolverPorCodigo(context.Background(), "EST_SOL_COT", "BORRADOR_COT"); err == nil {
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
			{"Id":8194,"CodigoAbreviacion":"BORRADOR_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8195,"CodigoAbreviacion":"ENVIADA_PROV_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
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
	if len(valores) != 2 || valores[8194] != "BORRADOR_COT" || valores[8195] != "ENVIADA_PROV_COT" {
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

func TestResolverPorCodigoResuelveLosTreceEstadosVigentes(t *testing.T) {
	falso := &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[
			{"Id":8194,"CodigoAbreviacion":"BORRADOR_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8195,"CodigoAbreviacion":"ENVIADA_PROV_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8461,"CodigoAbreviacion":"MODIFICANDO_SOL_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8462,"CodigoAbreviacion":"EN_REVISION_ORD_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8463,"CodigoAbreviacion":"MODIF_RECHAZADA_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8464,"CodigoAbreviacion":"ENVIADA_PROV_MOD_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8198,"CodigoAbreviacion":"EN_EVALUACION_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8199,"CodigoAbreviacion":"APROBACION_ORD_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8200,"CodigoAbreviacion":"ADJUDICADA_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8465,"CodigoAbreviacion":"OBS_ADJUDICACION_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8466,"CodigoAbreviacion":"ADJUDICADA_CONF_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8201,"CodigoAbreviacion":"DESIERTA_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8202,"CodigoAbreviacion":"CANCELADA_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}}
		],"Total":13}`,
	}
	nuevoParametrosFalso(t, falso)
	resolvedor := NewParametroResolver()
	casos := map[string]int{
		"BORRADOR_COT":         8194,
		"ENVIADA_PROV_COT":     8195,
		"MODIFICANDO_SOL_COT":  8461,
		"EN_REVISION_ORD_COT":  8462,
		"MODIF_RECHAZADA_COT":  8463,
		"ENVIADA_PROV_MOD_COT": 8464,
		"EN_EVALUACION_COT":    8198,
		"APROBACION_ORD_COT":   8199,
		"ADJUDICADA_COT":       8200,
		"OBS_ADJUDICACION_COT": 8465,
		"ADJUDICADA_CONF_COT":  8466,
		"DESIERTA_COT":         8201,
		"CANCELADA_COT":        8202,
	}
	for codigo, esperado := range casos {
		id, err := resolvedor.ResolverPorCodigo(context.Background(), "EST_SOL_COT", codigo)
		if err != nil || id != esperado {
			t.Fatalf("ResolverPorCodigo(%s) = %d, %v; se esperaba %d", codigo, id, err, esperado)
		}
	}
}

func TestResolverCatalogoHistoricoIncluyeInactivosSinMezclarCache(t *testing.T) {
	falso := &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[
			{"Id":8194,"CodigoAbreviacion":"BORRADOR_COT","Activo":true,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8196,"CodigoAbreviacion":"ABIERTA","Activo":false,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}},
			{"Id":8197,"CodigoAbreviacion":"CERRADA","Activo":false,"TipoParametroId":{"CodigoAbreviacion":"EST_SOL_COT"}}
		],"Total":3}`,
	}
	nuevoParametrosFalso(t, falso)
	resolvedor := NewParametroResolver()

	activos, err := resolvedor.ResolverCatalogo(context.Background(), "EST_SOL_COT")
	if err != nil {
		t.Fatalf("ResolverCatalogo devolvió error: %v", err)
	}
	if len(activos) != 1 || activos[8194] != "BORRADOR_COT" {
		t.Fatalf("activos = %+v", activos)
	}
	historicos, err := resolvedor.ResolverCatalogoHistorico(context.Background(), "EST_SOL_COT")
	if err != nil {
		t.Fatalf("ResolverCatalogoHistorico devolvió error: %v", err)
	}
	if len(historicos) != 3 || historicos[8194] != "BORRADOR_COT" ||
		historicos[8196] != "ABIERTA" || historicos[8197] != "CERRADA" {
		t.Fatalf("históricos = %+v", historicos)
	}
	if strings.Contains(falso.query, "Activo") {
		t.Fatalf("la consulta histórica no debe filtrar Activo: %s", falso.query)
	}
	if falso.llamadas != 2 {
		t.Fatalf("llamadas = %d, se esperaban dos cachés separadas", falso.llamadas)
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
		_, err := resolvedor.ResolverPorCodigo(context.Background(), "EST_SOL_COT", "BORRADOR_COT")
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

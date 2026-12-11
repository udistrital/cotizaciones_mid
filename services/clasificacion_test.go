package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

// patronCodigoClasificacion extrae el código pedido de la query del CRUD de
// Parámetros, por ejemplo "CodigoAbreviacion:BIEN,".
var patronCodigoClasificacion = regexp.MustCompile(`CodigoAbreviacion:([A-Z_]+),`)

// parametrosClasificacionFalso simula Parámetros para los códigos de
// clasificación. Cada código tiene su Id; un código ausente responde Data vacío.
type parametrosClasificacionFalso struct {
	mu        sync.Mutex
	ids       map[string]int
	status    int
	tipoQuery string
}

func (f *parametrosClasificacionFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if f.status != http.StatusOK {
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, `{"Success":false,"Status":"500","Message":"caído"}`)
		return
	}
	query := r.URL.Query().Get("query")
	f.tipoQuery = query
	coincidencia := patronCodigoClasificacion.FindStringSubmatch(query + ",")
	codigo := ""
	if coincidencia != nil {
		codigo = coincidencia[1]
	}
	id, existe := f.ids[codigo]
	if !existe {
		_, _ = io.WriteString(w, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
		return
	}
	cuerpo := fmt.Sprintf(`{"Success":true,"Status":"200","Data":[{"Id":%d,"CodigoAbreviacion":%q,"Activo":true,"TipoParametroId":{"CodigoAbreviacion":"TIP_NEC_COT"}}],"Total":1}`, id, codigo)
	_, _ = io.WriteString(w, cuerpo)
}

func nuevoParametrosClasificacionFalso(t *testing.T, f *parametrosClasificacionFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String("ParametrosHost")
	if err := beego.AppConfig.Set("ParametrosHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar ParametrosHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("ParametrosHost", anterior) })
}

// TestResolverClasificacionUsaIdsDeParametros verifica que los Ids salen de
// Parámetros y no de constantes del código.
func TestResolverClasificacionUsaIdsDeParametros(t *testing.T) {
	falso := &parametrosClasificacionFalso{
		status: http.StatusOK,
		ids: map[string]int{
			codigoClasificacionBien:     1013,
			codigoClasificacionServicio: 1014,
			codigoClasificacionMixta:    1015,
		},
	}
	nuevoParametrosClasificacionFalso(t, falso)

	resolvedor := NewResolvedorClasificacion(NewParametroResolver())
	ids, err := resolvedor.Resolver(context.Background())
	if err != nil {
		t.Fatalf("Resolver devolvió error: %v", err)
	}
	if ids.Bien != 1013 || ids.Servicio != 1014 || ids.Mixta != 1015 {
		t.Fatalf("ids = %+v, se esperaban Bien=1013 Servicio=1014 Mixta=1015", ids)
	}
	if falso.tipoQuery == "" {
		t.Fatalf("Parámetros no recibió consulta")
	}
}

// TestResolverClasificacionConsultaElTipoTIPNECCOT verifica el tipo de la
// consulta a Parámetros.
func TestResolverClasificacionConsultaElTipoTIPNECCOT(t *testing.T) {
	falso := &parametrosClasificacionFalso{
		status: http.StatusOK,
		ids: map[string]int{
			codigoClasificacionBien:     1,
			codigoClasificacionServicio: 2,
			codigoClasificacionMixta:    3,
		},
	}
	nuevoParametrosClasificacionFalso(t, falso)

	resolvedor := NewResolvedorClasificacion(NewParametroResolver())
	if _, err := resolvedor.Resolver(context.Background()); err != nil {
		t.Fatalf("Resolver devolvió error: %v", err)
	}
	if !regexp.MustCompile(`TipoParametroId\.CodigoAbreviacion:TIP_NEC_COT`).MatchString(falso.tipoQuery) {
		t.Fatalf("la consulta no filtra por TIP_NEC_COT: %s", falso.tipoQuery)
	}
}

// TestResolverClasificacionCodigoAusenteResponde500 verifica el error cuando
// Parámetros no tiene uno de los códigos.
func TestResolverClasificacionCodigoAusenteResponde500(t *testing.T) {
	falso := &parametrosClasificacionFalso{
		status: http.StatusOK,
		ids: map[string]int{
			codigoClasificacionBien:  1,
			codigoClasificacionMixta: 3,
		},
	}
	nuevoParametrosClasificacionFalso(t, falso)

	resolvedor := NewResolvedorClasificacion(NewParametroResolver())
	_, err := resolvedor.Resolver(context.Background())
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("err = %v, se esperaba SolicitudError con status 500", err)
	}
}

// TestResolverClasificacionParametrosCaidoResponde502 verifica el error cuando
// Parámetros no responde.
func TestResolverClasificacionParametrosCaidoResponde502(t *testing.T) {
	falso := &parametrosClasificacionFalso{status: http.StatusInternalServerError}
	nuevoParametrosClasificacionFalso(t, falso)

	resolvedor := NewResolvedorClasificacion(NewParametroResolver())
	_, err := resolvedor.Resolver(context.Background())
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("err = %v, se esperaba SolicitudError con status 502", err)
	}
}

package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

func configurarServidorParametrosPorRuta(
	t *testing.T,
	handler http.Handler,
) *httptest.Server {
	t.Helper()
	servidor := httptest.NewServer(handler)
	t.Cleanup(servidor.Close)
	anterior, _ := beego.AppConfig.String("ParametrosHost")
	if err := beego.AppConfig.Set("ParametrosHost", servidor.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar ParametrosHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("ParametrosHost", anterior) })
	return servidor
}

func TestResolverPorCodigoEnAreaVinculaAreaTipoYParametro(t *testing.T) {
	var consultas int
	servidor := configurarServidorParametrosPorRuta(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		consultas++
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("offset") != "0" {
			_, _ = io.WriteString(w, `{"Success":true,"Data":[{}]}`)
			return
		}
		switch r.URL.Path {
		case "/v1/area_tipo":
			_, _ = io.WriteString(w, `{"Success":true,"Data":[
				{"Id":5,"CodigoAbreviacion":"OTRA_AREA","Activo":true},
				{"Id":9,"CodigoAbreviacion":"COTIZACIONES","Activo":true}
			]}`)
		case "/v1/tipo_parametro":
			_, _ = io.WriteString(w, `{"Success":true,"Data":[
				{"Id":20,"CodigoAbreviacion":"TIP_DOC_COT","AreaTipoId":{"Id":5},"Activo":true},
				{"Id":21,"CodigoAbreviacion":"TIP_DOC_COT","AreaTipoId":{"Id":9},"Activo":true}
			]}`)
		case "/v1/parametro":
			_, _ = io.WriteString(w, `{"Success":true,"Data":[
				{"Id":73,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":20},"Activo":true},
				{"Id":74,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21},"Activo":true},
				{"Id":75,"CodigoAbreviacion":"OTRO","TipoParametroId":{"Id":21},"Activo":true}
			]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer servidor.Close()

	resolvedor := NewParametroResolver()
	id, err := resolvedor.ResolverPorCodigoEnArea(
		context.Background(), "TIP_DOC_COT", "DOC_INFOR", "COTIZACIONES")
	if err != nil {
		t.Fatalf("ResolverPorCodigoEnArea devolvió error: %v", err)
	}
	if id != 74 {
		t.Fatalf("ID resuelto = %d; se esperaba el tipo asociado a COTIZACIONES (74)", id)
	}
	if consultas != 6 {
		t.Fatalf("consultas = %d; se esperaban tres consultas y tres páginas finales", consultas)
	}
}

func TestResolverPorCodigoEnAreaFallaCerrado(t *testing.T) {
	for _, caso := range []struct {
		nombre        string
		parametros    string
		errorEsperado error
	}{
		{
			nombre:        "sin DOC_INFOR",
			parametros:    `{"Success":true,"Data":[]}`,
			errorEsperado: errParametroNoEncontrado,
		},
		{
			nombre:        "DOC_INFOR ambiguo",
			parametros:    `{"Success":true,"Data":[{"Id":74,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21},"Activo":true},{"Id":75,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21},"Activo":true}]}`,
			errorEsperado: errParametroCatalogoAmbiguo,
		},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			servidor := configurarServidorParametrosPorRuta(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Query().Get("offset") != "0" {
					_, _ = io.WriteString(w, `{"Success":true,"Data":[{}]}`)
					return
				}
				switch r.URL.Path {
				case "/v1/area_tipo":
					_, _ = io.WriteString(w, `{"Success":true,"Data":[{"Id":9,"CodigoAbreviacion":"COTIZACIONES","Activo":true}]}`)
				case "/v1/tipo_parametro":
					_, _ = io.WriteString(w, `{"Success":true,"Data":[{"Id":21,"CodigoAbreviacion":"TIP_DOC_COT","AreaTipoId":{"Id":9},"Activo":true}]}`)
				case "/v1/parametro":
					_, _ = io.WriteString(w, caso.parametros)
				default:
					http.NotFound(w, r)
				}
			}))
			defer servidor.Close()

			_, err := NewParametroResolver().ResolverPorCodigoEnArea(
				context.Background(), "TIP_DOC_COT", "DOC_INFOR", "COTIZACIONES")
			if !errors.Is(err, caso.errorEsperado) {
				t.Fatalf("error = %v; se esperaba %v", err, caso.errorEsperado)
			}
		})
	}
}

func TestResolverPorCodigoEnAreaPropagaErrorDelCatalogo(t *testing.T) {
	configurarServidorParametrosPorRuta(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/area_tipo" {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))

	_, err := NewParametroResolver().ResolverPorCodigoEnArea(
		context.Background(), "TIP_DOC_COT", "DOC_INFOR", "COTIZACIONES")
	var consulta *errorConsultaParametro
	if !errors.As(err, &consulta) || consulta.status != http.StatusServiceUnavailable {
		t.Fatalf("error = %v; se esperaba propagar el status 503 del catálogo", err)
	}
}

func TestResolverPorCodigoEnAreaValidaCodigosAntesDeConsultar(t *testing.T) {
	var llamadas int
	configurarServidorParametrosPorRuta(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadas++
		http.Error(w, fmt.Sprint("unexpected call"), http.StatusInternalServerError)
	}))

	_, err := NewParametroResolver().ResolverPorCodigoEnArea(
		context.Background(), "TIP_DOC_COT", "DOC_INFOR,OTRO", "COTIZACIONES")
	if err == nil || !strings.Contains(err.Error(), "válidos") {
		t.Fatalf("error = %v; se esperaba rechazar códigos no válidos", err)
	}
	if llamadas != 0 {
		t.Fatalf("se hicieron %d consultas con códigos inválidos", llamadas)
	}
}

func TestResolverPorCodigoEnAreaPaginaYValidaTodasLasCoincidencias(t *testing.T) {
	const activo = `{"Id":74,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21},"Activo":true}`
	const otroActivo = `{"Id":75,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21},"Activo":true}`
	const inactivo = `{"Id":73,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21},"Activo":false}`
	const vacio = `{"Success":true,"Data":[{}]}`
	casos := []struct {
		nombre        string
		paginas       map[string]string
		statusOffset  string
		idEsperado    int
		errorEsperado error
		falla         bool
	}{
		{"único primera página", map[string]string{"0": `{"Success":true,"Data":[` + activo + `]}`, "1": vacio}, "", 74, nil, false},
		{"único página posterior", map[string]string{"0": `{"Success":true,"Data":[` + inactivo + `]}`, "1": `{"Success":true,"Data":[` + activo + `]}`, "2": `{"Success":true,"Data":[]}`}, "", 74, nil, false},
		{"duplicados en páginas distintas", map[string]string{"0": `{"Success":true,"Data":[` + activo + `]}`, "1": `{"Success":true,"Data":[` + otroActivo + `]}`, "2": vacio}, "", 0, errParametroCatalogoAmbiguo, true},
		{"ausencia", map[string]string{"0": vacio}, "", 0, errParametroNoEncontrado, true},
		{"solo inactivos", map[string]string{"0": `{"Success":true,"Data":[` + inactivo + `]}`, "1": vacio}, "", 0, errParametroNoEncontrado, true},
		{"error en página intermedia", map[string]string{"0": `{"Success":true,"Data":[` + activo + `]}`}, "1", 0, nil, true},
		{"página repetida", map[string]string{"0": `{"Success":true,"Data":[` + activo + `]}`, "1": `{"Success":true,"Data":[` + activo + `]}`}, "", 0, nil, true},
		{"respuesta incompleta", map[string]string{"0": `{"Success":true,"Data":[{"Id":74,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21}}]}`}, "", 0, nil, true},
		{"tipo ausente", map[string]string{"0": `{"Success":true,"Data":[{"Id":74,"CodigoAbreviacion":"DOC_INFOR","Activo":true}]}`}, "", 0, nil, true},
		{"identificador inválido", map[string]string{"0": `{"Success":true,"Data":[{"Id":0,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21},"Activo":true}]}`}, "", 0, nil, true},
		{"respuesta fallida", map[string]string{"0": `{"Success":false,"Data":[]}`}, "", 0, nil, true},
		{"total incompleto", map[string]string{"0": `{"Success":true,"Total":2,"Data":[` + activo + `]}`, "1": `{"Success":true,"Total":2,"Data":[]}`}, "", 0, nil, true},
	}

	probarLimite := func(t *testing.T) {
		for _, duplicado := range []bool{false, true} {
			t.Run(fmt.Sprintf("duplicado=%t", duplicado), func(t *testing.T) {
				consultoPaginaPosterior := false
				configurarServidorParametrosPorRuta(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					offset := r.URL.Query().Get("offset")
					switch r.URL.Path {
					case "/v1/area_tipo":
						if offset == "0" {
							_, _ = io.WriteString(w, `{"Success":true,"Data":[{"Id":9,"CodigoAbreviacion":"COTIZACIONES","Activo":true}]}`)
							return
						}
					case "/v1/tipo_parametro":
						if offset == "0" {
							_, _ = io.WriteString(w, `{"Success":true,"Data":[{"Id":21,"CodigoAbreviacion":"TIP_DOC_COT","AreaTipoId":{"Id":9},"Activo":true}]}`)
							return
						}
					case "/v1/parametro":
						if offset == "0" {
							_, _ = io.WriteString(w, `{"Success":true,"Data":[`)
							for id := 1; id <= 500; id++ {
								if id > 1 {
									_, _ = io.WriteString(w, ",")
								}
								_, _ = fmt.Fprintf(w, `{"Id":%d,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21},"Activo":%t}`, id, duplicado && id == 500)
							}
							_, _ = io.WriteString(w, `]}`)
							return
						}
						if offset == "500" {
							consultoPaginaPosterior = true
							_, _ = io.WriteString(w, `{"Success":true,"Data":[{"Id":501,"CodigoAbreviacion":"DOC_INFOR","TipoParametroId":{"Id":21},"Activo":true}]}`)
							return
						}
						if offset != "501" {
							t.Errorf("offset inesperado: %s", offset)
							http.Error(w, "offset inesperado", http.StatusInternalServerError)
							return
						}
					default:
						http.NotFound(w, r)
						return
					}
					_, _ = io.WriteString(w, `{"Success":true,"Data":[{}]}`)
				}))

				id, err := NewParametroResolver().ResolverPorCodigoEnArea(
					context.Background(), "TIP_DOC_COT", "DOC_INFOR", "COTIZACIONES")
				if !consultoPaginaPosterior {
					t.Fatal("no se consultó la página posterior a los primeros 500 registros")
				}
				if duplicado {
					if !errors.Is(err, errParametroCatalogoAmbiguo) {
						t.Fatalf("error=%v; se esperaba ambigüedad", err)
					}
				} else if err != nil || id != 501 {
					t.Fatalf("id=%d error=%v; se esperaba el ID 501", id, err)
				}
			})
		}
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			configurarServidorParametrosPorRuta(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if q.Get("limit") != "500" || q.Get("sortby") != "Id" || q.Get("order") != "asc" {
					t.Errorf("paginación inesperada: %s", r.URL.RawQuery)
				}
				w.Header().Set("Content-Type", "application/json")
				offset := q.Get("offset")
				switch r.URL.Path {
				case "/v1/area_tipo":
					if offset == "0" {
						_, _ = io.WriteString(w, `{"Success":true,"Data":[{"Id":9,"CodigoAbreviacion":"COTIZACIONES","Activo":true}]}`)
					} else {
						_, _ = io.WriteString(w, vacio)
					}
				case "/v1/tipo_parametro":
					if offset == "0" {
						_, _ = io.WriteString(w, `{"Success":true,"Data":[{"Id":21,"CodigoAbreviacion":"TIP_DOC_COT","AreaTipoId":{"Id":9},"Activo":true}]}`)
					} else {
						_, _ = io.WriteString(w, vacio)
					}
				case "/v1/parametro":
					if caso.statusOffset != "" && offset == caso.statusOffset {
						http.Error(w, "unavailable", http.StatusServiceUnavailable)
						return
					}
					pagina, existe := caso.paginas[offset]
					if !existe {
						t.Errorf("offset inesperado: %s", offset)
						http.Error(w, "offset inesperado", http.StatusInternalServerError)
						return
					}
					_, _ = io.WriteString(w, pagina)
				default:
					http.NotFound(w, r)
				}
			}))

			id, err := NewParametroResolver().ResolverPorCodigoEnArea(
				context.Background(), "TIP_DOC_COT", "DOC_INFOR", "COTIZACIONES")
			if (err != nil) != caso.falla || (!caso.falla && id != caso.idEsperado) {
				t.Fatalf("id=%d error=%v", id, err)
			}
			if caso.errorEsperado != nil && !errors.Is(err, caso.errorEsperado) {
				t.Fatalf("error=%v; se esperaba %v", err, caso.errorEsperado)
			}
		})
	}
	t.Run("más de quinientos registros", probarLimite)
}

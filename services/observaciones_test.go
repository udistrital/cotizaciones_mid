package services

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func prepararAutorizacionObservaciones(t *testing.T, relacionMstID int, versionMstID int) *crudRutasFalso {
	t.Helper()

	falso := nuevoCRUDRutasFalso()

	falso.Responder(
		"GET /v1/tercero",
		http.StatusOK,
		`[{"Id":25,"Activo":true,"UsuarioWSO2":"sub-prueba"}]`,
	)

	falso.Responder(
		"GET /v1/proveedor",
		http.StatusOK,
		`[{"Id":80,"TerceroId":25,"Activo":true}]`,
	)

	relacionMst := "null"
	if relacionMstID > 0 {
		relacionMst = fmt.Sprintf(`{"Id":%d}`, relacionMstID)
	}

	falso.Responder(
		"GET /v1/rel_solicitud_cotizacion_proveedor/700",
		http.StatusOK,
		fmt.Sprintf(
			`{"Success":true,"Status":"200","Data":{"Id":700,"ProveedorId":80,"Activo":true,"MstSolicitudCotizacionId":%s}}`,
			relacionMst,
		),
	)

	falso.Responder(
		"GET /v1/rel_solicitud_cotizacion_proveedor",
		http.StatusOK,
		fmt.Sprintf(
			`{"Success":true,"Status":"200","Data":[{"Id":700,"ProveedorId":80,"Activo":true,"MstSolicitudCotizacionId":%s}],"Total":1}`,
			relacionMst,
		),
	)

	falso.Responder(
		"GET /v1/hist_mst_solicitud_cotizacion/900",
		http.StatusOK,
		fmt.Sprintf(
			`{"Success":true,"Status":"200","Data":{"Id":900,"MstSolicitudCotizacionId":{"Id":%d}}}`,
			versionMstID,
		),
	)

	falso.Responder(
		"GET /v1/hist_mst_solicitud_cotizacion",
		http.StatusOK,
		fmt.Sprintf(
			`{"Success":true,"Status":"200","Data":[{"Id":900,"MstSolicitudCotizacionId":{"Id":%d},"FechaCierre":"2099-12-31","ResponsableTerceroId":25,"RegistroActual":true,"Activo":true}],"Total":1}`,
			versionMstID,
		),
	)

	falso.Responder(
		fmt.Sprintf("GET /v1/mst_solicitud_cotizacion/%d", versionMstID),
		http.StatusOK,
		fmt.Sprintf(
			`{"Success":true,"Status":"200","Data":{"Id":%d,"Activo":true}}`,
			versionMstID,
		),
	)

	srv := newTestCRUDServer(t, falso)

	for _, clave := range []string{
		claveHostTerceros,
		claveHostProveedores,
		claveHostCotizaciones,
	} {
		anterior, _ := beego.AppConfig.String(clave)
		if err := beego.AppConfig.Set(clave, srv+"/v1"); err != nil {
			t.Fatalf("no se pudo configurar %s: %v", clave, err)
		}
		claveActual := clave
		valorAnterior := anterior
		t.Cleanup(func() {
			_ = beego.AppConfig.Set(claveActual, valorAnterior)
		})
	}

	anteriorTransport := clienteUserInfo.Transport
	clienteUserInfo.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "Bearer token-prueba-112" {
			t.Errorf("Authorization inesperado en WSO2: %q", req.Header.Get("Authorization"))
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"sub":"sub-prueba"}`)),
			Request:    req,
		}, nil
	})
	t.Cleanup(func() {
		clienteUserInfo.Transport = anteriorTransport
	})

	return falso
}

func newTestCRUDServer(t *testing.T, falso *crudRutasFalso) string {
	t.Helper()

	srv := httptest.NewServer(falso)
	t.Cleanup(srv.Close)

	return srv.URL
}

func TestValidarRelacionProveedorAutenticadoVersion(t *testing.T) {
	tests := []struct {
		nombre         string
		relacionMstID  int
		versionMstID   int
		statusEsperado int
		debeError      bool
	}{
		{
			nombre:         "proveedor autorizado y versión correspondiente",
			relacionMstID:  500,
			versionMstID:   500,
			statusEsperado: http.StatusOK,
		},
		{
			nombre:         "versión de otra solicitud",
			relacionMstID:  500,
			versionMstID:   501,
			statusEsperado: http.StatusForbidden,
			debeError:      true,
		},
		{
			nombre:         "relación sin solicitud maestra",
			relacionMstID:  0,
			versionMstID:   500,
			statusEsperado: http.StatusBadGateway,
			debeError:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.nombre, func(t *testing.T) {
			prepararAutorizacionObservaciones(t, tt.relacionMstID, tt.versionMstID)

			ctx := context.WithValue(
				context.Background(),
				"Authorization",
				"Bearer token-prueba-112",
			)

			terceroID, status, err := validarRelacionProveedorAutenticado(ctx, 700, 900)

			if status != tt.statusEsperado {
				t.Fatalf("status esperado %d; recibido %d; error: %v", tt.statusEsperado, status, err)
			}

			if tt.debeError && err == nil {
				t.Fatal("se esperaba un error de autorización")
			}

			if !tt.debeError {
				if err != nil {
					t.Fatalf("error inesperado: %v", err)
				}
				if terceroID != 25 {
					t.Fatalf("tercero esperado 25; recibido %d", terceroID)
				}
			}
		})
	}
}

func TestRegistrarObservacionAutenticada(t *testing.T) {
	falso := prepararAutorizacionObservaciones(t, 500, 500)

	falso.Responder(
		"POST /v1/solicitud_cotizacion_observacion_proveedor/",
		http.StatusOK,
		`{"Id":901,"Activo":true}`,
	)

	ctx := context.WithValue(
		context.Background(),
		"Authorization",
		"Bearer token-prueba-112",
	)

	var respuesta map[string]any
	ok, status, err := RegistrarObservacion(
		ctx,
		700,
		900,
		`<script>alert("x")</script><p>Observación de prueba</p>`,
		&respuesta,
	)

	if err != nil {
		t.Fatalf("error inesperado al registrar observación: %v", err)
	}
	if !ok || status != http.StatusOK {
		t.Fatalf("resultado inesperado: ok=%v status=%d", ok, status)
	}

	if falso.Visitas("POST /v1/solicitud_cotizacion_observacion_proveedor/") != 1 {
		t.Fatal("se esperaba exactamente una petición POST")
	}

	payload := falso.Cuerpo("POST /v1/solicitud_cotizacion_observacion_proveedor/")
	if payload == nil {
		t.Fatal("no se recibió el payload de la observación")
	}

	if payload["UsuarioCreacionId"] != float64(25) {
		t.Errorf("UsuarioCreacionId esperado 25; recibido %v", payload["UsuarioCreacionId"])
	}
	if payload["Activo"] != true {
		t.Errorf("Activo debería ser true; recibido %v", payload["Activo"])
	}
	if payload["VistoSolicitante"] != false {
		t.Errorf("VistoSolicitante debería ser false; recibido %v", payload["VistoSolicitante"])
	}

	relacion, okRelacion := payload["RelSolicitudCotizacionProveedorId"].(map[string]any)
	if !okRelacion || relacion["Id"] != float64(700) {
		t.Errorf("relación proveedor-solicitud inesperada: %v", payload["RelSolicitudCotizacionProveedorId"])
	}

	texto, okTexto := payload["Texto"].(string)
	if !okTexto {
		t.Fatal("el campo Texto no llegó como cadena")
	}
	if strings.Contains(strings.ToLower(texto), "<script") {
		t.Errorf("el contenido no fue sanitizado: %s", texto)
	}
	if !strings.Contains(texto, "Observación de prueba") {
		t.Errorf("se perdió el contenido válido: %s", texto)
	}
}

func TestRegistrarObservacionRechazaPlazoInvalido(t *testing.T) {
	pruebas := []struct {
		nombre         string
		fecha          string
		statusEsperado int
	}{
		{
			nombre:         "plazo vencido",
			fecha:          `"2000-01-01"`,
			statusEsperado: http.StatusConflict,
		},
		{
			nombre:         "fecha nula",
			fecha:          `null`,
			statusEsperado: http.StatusConflict,
		},
		{
			nombre:         "fecha vacía",
			fecha:          `""`,
			statusEsperado: http.StatusConflict,
		},
		{
			nombre:         "fecha inválida",
			fecha:          `"fecha-invalida"`,
			statusEsperado: http.StatusBadGateway,
		},
	}

	for _, tt := range pruebas {
		t.Run(tt.nombre, func(t *testing.T) {
			falso := prepararAutorizacionObservaciones(t, 500, 500)

			falso.Responder(
				"GET /v1/hist_mst_solicitud_cotizacion",
				http.StatusOK,
				fmt.Sprintf(
					`{"Success":true,"Status":"200","Data":[{"Id":900,"MstSolicitudCotizacionId":{"Id":500},"FechaCierre":%s,"Activo":true}],"Total":1}`,
					tt.fecha,
				),
			)

			ctx := context.WithValue(
				context.Background(),
				"Authorization",
				"Bearer token-prueba-112",
			)

			var respuesta map[string]any
			ok, status, err := RegistrarObservacion(
				ctx,
				700,
				900,
				"Observación de prueba",
				&respuesta,
			)

			if err == nil {
				t.Fatal("se esperaba un error por el plazo de observaciones")
			}
			if ok {
				t.Fatal("no se esperaba una operación exitosa")
			}
			if status != tt.statusEsperado {
				t.Fatalf(
					"status esperado %d; recibido %d; error: %v",
					tt.statusEsperado,
					status,
					err,
				)
			}

			if visitas := falso.Visitas("POST /v1/solicitud_cotizacion_observacion_proveedor/"); visitas != 0 {
				t.Fatalf("no debía ejecutarse POST; se recibieron %d peticiones", visitas)
			}
		})
	}
}

func TestListarObservacionesFiltraPorRelacionVersionYEstado(t *testing.T) {
	falso := prepararAutorizacionObservaciones(t, 500, 500)

	falso.Responder(
		"GET /v1/solicitud_cotizacion_observacion_proveedor/",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":901,"Activo":true,"Texto":"Observación de prueba","UsuarioCreacionId":25}]}`,
	)

	ctx := context.WithValue(
		context.Background(),
		"Authorization",
		"Bearer token-prueba-112",
	)

	var respuesta struct {
		Data []ObservacionProveedor `json:"Data"`
	}

	ok, status, err := ListarObservaciones(ctx, 700, 900, &respuesta)
	if err != nil {
		t.Fatalf("error inesperado al listar observaciones: %v", err)
	}
	if !ok || status != http.StatusOK {
		t.Fatalf("resultado inesperado: ok=%v status=%d", ok, status)
	}
	if len(respuesta.Data) != 1 || respuesta.Data[0].Id != 901 {
		t.Fatalf("respuesta inesperada: %+v", respuesta.Data)
	}

	consulta := falso.Consulta("GET /v1/solicitud_cotizacion_observacion_proveedor/")
	if consulta == nil {
		t.Fatal("no se registraron los parámetros de consulta")
	}

	queryEsperado := "Activo:true,RelSolicitudCotizacionProveedorId.Id__in:700"
	if got := consulta.Get("query"); got != queryEsperado {
		t.Errorf("query esperado %q; recibido %q", queryEsperado, got)
	}
	if got := consulta.Get("sortby"); got != "FechaCreacion" {
		t.Errorf("sortby esperado FechaCreacion; recibido %q", got)
	}
	if got := consulta.Get("order"); got != "asc" {
		t.Errorf("order esperado asc; recibido %q", got)
	}
	if got := consulta.Get("limit"); got != "0" {
		t.Errorf("limit esperado 0; recibido %q", got)
	}
}

// prepararResponsableListado configura una versión con un responsable específico.
func prepararResponsableListado(t *testing.T, responsableID int) *crudRutasFalso {
	t.Helper()

	falso := prepararAutorizacionObservaciones(t, 500, 500)

	falso.Responder(
		"GET /v1/hist_mst_solicitud_cotizacion/900",
		http.StatusOK,
		fmt.Sprintf(
			`{"Success":true,"Status":"200","Data":{"Id":900,"MstSolicitudCotizacionId":{"Id":500},"ResponsableTerceroId":%d,"RegistroActual":true,"Activo":true}}`,
			responsableID,
		),
	)

	falso.Responder(
		"GET /v1/hist_mst_solicitud_cotizacion",
		http.StatusOK,
		fmt.Sprintf(
			`{"Success":true,"Status":"200","Data":[{"Id":900,"MstSolicitudCotizacionId":{"Id":500},"ResponsableTerceroId":%d,"RegistroActual":true,"Activo":true,"FechaCierre":"2099-12-31"}],"Total":1}`,
			responsableID,
		),
	)

	return falso
}

func TestListarObservacionesResponsableAutorizado(t *testing.T) {
	falso := prepararResponsableListado(t, 25)

	clave := "GET /v1/solicitud_cotizacion_observacion_proveedor/"
	falso.Responder(
		clave,
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":901,"Activo":true,"Texto":"Observación de prueba","UsuarioCreacionId":80,"HistMstSolicitudCotizacionId":{"Id":900}}],"Total":1}`,
	)

	var respuesta struct {
		Data []ObservacionProveedor `json:"Data"`
	}

	ok, status, err := ListarObservacionesResponsable(
		contextoRespuestaObservacion(),
		900,
		&respuesta,
	)
	if err != nil {
		t.Fatalf("error inesperado al listar observaciones: %v", err)
	}
	if !ok || status != http.StatusOK {
		t.Fatalf("resultado inesperado: ok=%v status=%d", ok, status)
	}
	if len(respuesta.Data) != 1 || respuesta.Data[0].Id != 901 {
		t.Fatalf("observaciones inesperadas: %+v", respuesta.Data)
	}

	consulta := falso.Consulta(clave)
	if consulta == nil {
		t.Fatal("no se registraron los parámetros de consulta")
	}

	if got := consulta.Get("query"); got != "Activo:true,RelSolicitudCotizacionProveedorId.Id__in:700" {
		t.Errorf("query inesperado: %q", got)
	}
	if got := consulta.Get("sortby"); got != "FechaCreacion" {
		t.Errorf("sortby inesperado: %q", got)
	}
	if got := consulta.Get("order"); got != "asc" {
		t.Errorf("order inesperado: %q", got)
	}
	if got := consulta.Get("limit"); got != "0" {
		t.Errorf("limit inesperado: %q", got)
	}
}

func TestListarObservacionesResponsableNoAutorizado(t *testing.T) {
	falso := prepararResponsableListado(t, 26)

	clave := "GET /v1/solicitud_cotizacion_observacion_proveedor/"

	var respuesta struct {
		Data []ObservacionProveedor `json:"Data"`
	}

	ok, status, err := ListarObservacionesResponsable(
		contextoRespuestaObservacion(),
		900,
		&respuesta,
	)

	if err == nil {
		t.Fatal("se esperaba un error de autorización")
	}
	if ok || status != http.StatusForbidden {
		t.Fatalf("resultado inesperado: ok=%v status=%d error=%v", ok, status, err)
	}
	if falso.Visitas(clave) != 0 {
		t.Fatal("se consultaron observaciones sin autorización del responsable")
	}
}

package main

import (
	"net/http/httptest"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"
)

func TestConfiguracionPorDefectoUsaCodigosNuevos(t *testing.T) {
	for _, clave := range []string{
		"COTIZACIONES_TIPO_PARAMETRO_ESTADO_SOLICITUD",
		"COTIZACIONES_CODIGO_ESTADO_BORRADOR",
		"COTIZACIONES_CODIGO_ESTADO_CANCELADA",
	} {
		t.Setenv(clave, "")
	}

	solicitud := configuracionSolicitud()
	if solicitud.TipoParametroEstadoSolicitud != "EST_SOL_COT" ||
		solicitud.CodigoEstadoBorrador != "BORRADOR_COT" ||
		solicitud.CodigoEstadoCancelada != "CANCELADA_COT" {
		t.Fatalf("configuracionSolicitud = %+v", solicitud)
	}
	documento := configuracionDocumentoRequerido()
	if documento.TipoParametroEstadoSolicitud != "EST_SOL_COT" ||
		documento.CodigoEstadoBorrador != "BORRADOR_COT" {
		t.Fatalf("configuracionDocumentoRequerido = %+v", documento)
	}
}

func TestConfiguracionRespetaVariablesDeEntorno(t *testing.T) {
	t.Setenv("COTIZACIONES_TIPO_PARAMETRO_ESTADO_SOLICITUD", "EST_SOL_COT")
	t.Setenv("COTIZACIONES_CODIGO_ESTADO_BORRADOR", "BORRADOR_PERSONALIZADO")
	t.Setenv("COTIZACIONES_CODIGO_ESTADO_CANCELADA", "CANCELADA_PERSONALIZADA")

	solicitud := configuracionSolicitud()
	if solicitud.CodigoEstadoBorrador != "BORRADOR_PERSONALIZADO" ||
		solicitud.CodigoEstadoCancelada != "CANCELADA_PERSONALIZADA" {
		t.Fatalf("configuracionSolicitud = %+v", solicitud)
	}
	documento := configuracionDocumentoRequerido()
	if documento.CodigoEstadoBorrador != "BORRADOR_PERSONALIZADO" {
		t.Fatalf("configuracionDocumentoRequerido = %+v", documento)
	}
}

func TestPropagarAuthorization(t *testing.T) {
	casos := []struct {
		nombre        string
		authorization string
		esperado      string
	}{
		{
			nombre:        "propaga token Bearer",
			authorization: "Bearer token-prueba-112",
			esperado:      "Bearer token-prueba-112",
		},
		{
			nombre:   "no propaga encabezado ausente",
			esperado: "",
		},
		{
			nombre:        "no propaga encabezado con espacios",
			authorization: "   ",
			esperado:      "",
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/v1/test", nil)
			if caso.authorization != "" {
				request.Header.Set("Authorization", caso.authorization)
			}

			ctx := beecontext.NewContext()
			ctx.Reset(httptest.NewRecorder(), request)

			propagarAuthorization(ctx)

			valor := ctx.Request.Context().Value("Authorization")
			obtenido, _ := valor.(string)

			if obtenido != caso.esperado {
				t.Fatalf(
					"Authorization = %q, se esperaba %q",
					obtenido,
					caso.esperado,
				)
			}
		})
	}
}

func TestConfiguracionListadoProveedorPorDefectoYEntorno(t *testing.T) {
	claves := []string{
		"COTIZACIONES_TIPO_PARAMETRO_ESTADO_POSTULACION",
		"COTIZACIONES_DIAS_OBSERVACION_NO_ADJUDICADA",
		"COTIZACIONES_DIAS_HABILES_OBSERVACION_ADJUDICADA",
		"CALENDARIO_FESTIVOS_URL",
	}
	for _, clave := range claves {
		t.Setenv(clave, "")
	}

	porDefecto := configuracionListadoSolicitudes()
	if porDefecto.TipoParametroEstadoPostulacion != "EST_POST_COT" ||
		porDefecto.DiasObservacionNoAdjudicada != 0 ||
		porDefecto.DiasHabilesObservacionAdjudicada != 0 {
		t.Fatalf("configuración por defecto = %+v", porDefecto)
	}

	t.Setenv("COTIZACIONES_TIPO_PARAMETRO_ESTADO_POSTULACION", "EST_POST_COT_ALT")
	t.Setenv("COTIZACIONES_DIAS_OBSERVACION_NO_ADJUDICADA", "4")
	t.Setenv("COTIZACIONES_DIAS_HABILES_OBSERVACION_ADJUDICADA", "7")
	t.Setenv("CALENDARIO_FESTIVOS_URL", "https://calendario.example/api/v3/PublicHolidays")

	personalizada := configuracionListadoSolicitudes()
	if personalizada.TipoParametroEstadoPostulacion != "EST_POST_COT_ALT" ||
		personalizada.DiasObservacionNoAdjudicada != 4 ||
		personalizada.DiasHabilesObservacionAdjudicada != 7 ||
		personalizada.CalendarioFestivosURL != "https://calendario.example/api/v3/PublicHolidays" {
		t.Fatalf("configuración personalizada = %+v", personalizada)
	}
}
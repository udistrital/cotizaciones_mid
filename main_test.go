package main

import "testing"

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

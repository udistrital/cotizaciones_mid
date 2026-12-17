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

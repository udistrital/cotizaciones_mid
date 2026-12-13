package models

import "testing"

// TestCodigosTipoRegistro fija los dos códigos de tipo_registro que el MID guarda
// como texto en hist_det_solicitud_cotizacion.
func TestCodigosTipoRegistro(t *testing.T) {
	if TipoRegistroManual != "REGISTRO_MANUAL" {
		t.Fatalf("TipoRegistroManual = %q, se esperaba REGISTRO_MANUAL", TipoRegistroManual)
	}
	if TipoRegistroCargueMasivo != "CARGUE_MASIVO" {
		t.Fatalf("TipoRegistroCargueMasivo = %q, se esperaba CARGUE_MASIVO", TipoRegistroCargueMasivo)
	}
}

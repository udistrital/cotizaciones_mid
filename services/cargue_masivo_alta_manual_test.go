package services

import (
	"context"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

// El alta manual conserva su tipo de registro después de extraer la lógica
// que comparte con el cargue masivo.
func TestCrearManualMantieneTipoRegistroManual(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoBorradorPrueba)

	if _, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(nil)); err != nil {
		t.Fatalf("Crear devolvió error: %v", err)
	}
	cuerpo := crud.Cuerpo("POST /v1/hist_det_solicitud_cotizacion")
	if cuerpo["TipoRegistro"] != models.TipoRegistroManual {
		t.Fatalf("TipoRegistro = %v, se esperaba %s", cuerpo["TipoRegistro"], models.TipoRegistroManual)
	}
}

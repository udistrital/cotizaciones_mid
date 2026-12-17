package utils

import "testing"

func TestIDOperacionDocumentalEsUUIDv4(t *testing.T) {
	primero, err := NuevoIDOperacionDocumental()
	if err != nil {
		t.Fatal(err)
	}
	segundo, err := NuevoIDOperacionDocumental()
	if err != nil {
		t.Fatal(err)
	}
	if !EsIDOperacionDocumental(primero) || !EsIDOperacionDocumental(segundo) || primero == segundo {
		t.Fatalf("identificadores no válidos o repetidos: %q, %q", primero, segundo)
	}
	for _, invalido := range []string{"", "no-es-uuid", "e72a6e9a-b951-1e51-95bd-68e47f30f308", "e72a6e9a-b951-4e51-05bd-68e47f30f308"} {
		if EsIDOperacionDocumental(invalido) {
			t.Errorf("se aceptó el identificador inválido %q", invalido)
		}
	}
}

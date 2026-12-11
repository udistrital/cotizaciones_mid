package config

import (
	"testing"
)

// leerDesde devuelve un lector de configuración con los valores dados.
func leerDesde(valores map[string]string) func(string) string {
	return func(clave string) string { return valores[clave] }
}

func TestValoresRegistroSinVariablesUsanProvisionales(t *testing.T) {
	manual, cargue, err := ValoresRegistroDesde(leerDesde(map[string]string{}))
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if manual != 1 || cargue != 2 {
		t.Fatalf("manual=%d cargue=%d, se esperaban 1 y 2", manual, cargue)
	}
}

func TestValoresRegistroLeeValoresDefinidos(t *testing.T) {
	manual, cargue, err := ValoresRegistroDesde(leerDesde(map[string]string{
		ClaveRegistroManual:       "7",
		ClaveRegistroCargueMasivo: "9",
	}))
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if manual != 7 || cargue != 9 {
		t.Fatalf("manual=%d cargue=%d, se esperaban 7 y 9", manual, cargue)
	}
}

func TestValoresRegistroRechazaValoresNoPositivos(t *testing.T) {
	for _, valor := range []string{"0", "-1", "abc"} {
		_, _, err := ValoresRegistroDesde(leerDesde(map[string]string{
			ClaveRegistroManual: valor,
		}))
		if err == nil {
			t.Fatalf("RegistroManual=%q debía impedir el arranque y no devolvió error", valor)
		}
	}
}

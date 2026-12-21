package services

import "testing"

func TestNormalizarCatalogoIgnoraMayusculasTildesYEspacios(t *testing.T) {
	casos := []struct {
		a, b    string
		iguales bool
	}{
		{"MéTRo", "METRO", true},
		{"QUILO", "KILO", false},
		{"PALÉ/ESTIBA", "PALÉ / ESTIBA", true},
		{"PALE-ESTIBA", "PALE / ESTIBA", false},
		{"dÍa de servicio", "DÍA DE SERVICIO", true},
		{"Hora  de Servicio", "HORA DE SERVICIO", true},
		{"HORA-DE-SERVICIO", "HORA DE SERVICIO", false},
	}
	for _, c := range casos {
		igual := normalizarCatalogo(c.a) == normalizarCatalogo(c.b)
		if igual != c.iguales {
			t.Fatalf("normalizarCatalogo(%q) == normalizarCatalogo(%q) = %v, se esperaba %v",
				c.a, c.b, igual, c.iguales)
		}
	}
}

func TestTablaCatalogoConNombresDistintosNoFalla(t *testing.T) {
	tabla, err := tablaCatalogo([]string{"METRO", "KILO"})
	if err != nil {
		t.Fatalf("err = %v, se esperaba nil", err)
	}
	if tabla[normalizarCatalogo("métro")] != "METRO" {
		t.Fatalf("la tabla no resuelve METRO: %v", tabla)
	}
}

func TestTablaCatalogoColisionResponde502(t *testing.T) {
	_, err := tablaCatalogo([]string{"PALÉ / ESTIBA", "PALE/ESTIBA"})
	comprobarStatus(t, err, 502)
}

package services

import (
	"net/http"
	"testing"
)

func TestParsearCantidadCargueAceptaFormatosDeLaSpec(t *testing.T) {
	casos := []struct {
		texto    string
		numerica bool
		esperado string
	}{
		{"100 000", false, "100000"},
		{"10 0000", false, "100000"},
		{"454,00", false, "454"},
		{"100,000", false, "100"},
		{"454,005", false, "454.01"},
		{"123456789012", false, "123456789012"},
		{"456465.45", true, "456465.45"},
	}
	for _, c := range casos {
		raw, err := parsearCantidadCargue(c.texto, c.numerica)
		if err != nil {
			t.Fatalf("parsearCantidadCargue(%q) err = %v, se esperaba valor %s", c.texto, err, c.esperado)
		}
		if string(raw) != c.esperado {
			t.Fatalf("parsearCantidadCargue(%q) = %s, se esperaba %s", c.texto, raw, c.esperado)
		}
	}
}

func TestParsearCantidadCargueRechazaValoresInvalidos(t *testing.T) {
	invalidos := []string{
		"1.234,50", // dos separadores decimales
		"0,001",    // redondea a cero
		"0",        // cero
		"-5",       // negativo
		"-0,5",     // negativo con decimal
		" -5",      // negativo con espacio inicial
		"diez",     // letras
		"",         // celda vacía
		"12,3,4",   // tres separadores
	}
	for _, texto := range invalidos {
		if _, err := parsearCantidadCargue(texto, false); err == nil {
			t.Fatalf("parsearCantidadCargue(%q) no rechazó el valor", texto)
		}
	}
}

func TestParsearCantidadCargueTreceDigitosSeRechazaConValidador(t *testing.T) {
	raw, err := parsearCantidadCargue("1234567890123", false)
	if err != nil {
		t.Fatalf("parsearCantidadCargue err = %v, se esperaba valor para validar después", err)
	}
	comprobarStatus(t, validarCantidad(raw), http.StatusBadRequest)
}

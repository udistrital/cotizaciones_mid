package config

import (
	"reflect"
	"testing"
)

func TestCORSAllowedOriginsDesdeEntorno(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:4200, http://localhost:4203")
	obtenidos := CORSAllowedOrigins("prod")
	esperados := []string{"http://localhost:4200", "http://localhost:4203"}
	if !reflect.DeepEqual(obtenidos, esperados) {
		t.Fatalf("orígenes = %v, se esperaban %v", obtenidos, esperados)
	}
}

func TestCORSAllowedOriginsDevPorDefecto(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	obtenidos := CORSAllowedOrigins("dev")
	if len(obtenidos) != 4 {
		t.Fatalf("se esperaban 4 orígenes locales, se obtuvieron %d: %v", len(obtenidos), obtenidos)
	}
	if obtenidos[0] != "http://localhost:4200" || obtenidos[2] != "http://localhost:4203" {
		t.Fatalf("orígenes locales inesperados: %v", obtenidos)
	}
}

func TestCORSAllowedOriginsFueraDeDev(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	obtenidos := CORSAllowedOrigins("prod")
	esperados := []string{"*.udistrital.edu.co"}
	if !reflect.DeepEqual(obtenidos, esperados) {
		t.Fatalf("orígenes = %v, se esperaban %v", obtenidos, esperados)
	}
}

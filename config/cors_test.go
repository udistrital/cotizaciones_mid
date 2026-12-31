package config

import (
	"reflect"
	"testing"
)

func TestCORSAllowedOriginsDesdeEntorno(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:4200, http://localhost:4204")
	obtenidos := CORSAllowedOrigins("prod")
	esperados := []string{"http://localhost:4200", "http://localhost:4204"}
	if !reflect.DeepEqual(obtenidos, esperados) {
		t.Fatalf("orígenes = %v, se esperaban %v", obtenidos, esperados)
	}
}

func TestCORSAllowedOriginsDevPorDefecto(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	obtenidos := CORSAllowedOrigins("dev")
	esperados := []string{
		"http://localhost:4200",
		"http://127.0.0.1:4200",
		"http://localhost:4204",
		"http://127.0.0.1:4204",
	}
	if !reflect.DeepEqual(obtenidos, esperados) {
		t.Fatalf("orígenes locales = %v, se esperaban %v", obtenidos, esperados)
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
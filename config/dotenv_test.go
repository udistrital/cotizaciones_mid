package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCargarDotEnvDefinirVariables(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, ".env")
	contenido := `# comentario
COTIZACIONES_TEST_UNO=valor
export COTIZACIONES_TEST_DOS="valor con espacios"
COTIZACIONES_TEST_TRES='valor entre comillas simples'

COTIZACIONES_TEST_CUATRO = sin-espacios
`
	if err := os.WriteFile(ruta, []byte(contenido), 0o600); err != nil {
		t.Fatalf("no se pudo escribir el .env: %v", err)
	}

	for _, clave := range []string{
		"COTIZACIONES_TEST_UNO",
		"COTIZACIONES_TEST_DOS",
		"COTIZACIONES_TEST_TRES",
		"COTIZACIONES_TEST_CUATRO",
	} {
		t.Setenv(clave, "")
		_ = os.Unsetenv(clave)
	}

	definidas, err := CargarDotEnv(ruta)
	if err != nil {
		t.Fatalf("CargarDotEnv devolvió error: %v", err)
	}
	if definidas != 4 {
		t.Fatalf("definidas = %d, se esperaban 4", definidas)
	}

	casos := map[string]string{
		"COTIZACIONES_TEST_UNO":    "valor",
		"COTIZACIONES_TEST_DOS":    "valor con espacios",
		"COTIZACIONES_TEST_TRES":   "valor entre comillas simples",
		"COTIZACIONES_TEST_CUATRO": "sin-espacios",
	}
	for clave, esperado := range casos {
		if obtenido := os.Getenv(clave); obtenido != esperado {
			t.Errorf("%s = %q, se esperaba %q", clave, obtenido, esperado)
		}
	}
}

func TestCargarDotEnvNoSobrescribeElEntorno(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, ".env")
	if err := os.WriteFile(ruta, []byte("COTIZACIONES_TEST_EXISTE=archivo\n"), 0o600); err != nil {
		t.Fatalf("no se pudo escribir el .env: %v", err)
	}
	t.Setenv("COTIZACIONES_TEST_EXISTE", "proceso")

	definidas, err := CargarDotEnv(ruta)
	if err != nil {
		t.Fatalf("CargarDotEnv devolvió error: %v", err)
	}
	if definidas != 0 {
		t.Fatalf("definidas = %d, se esperaban 0", definidas)
	}
	if obtenido := os.Getenv("COTIZACIONES_TEST_EXISTE"); obtenido != "proceso" {
		t.Errorf("valor = %q, se esperaba %q", obtenido, "proceso")
	}
}

func TestCargarDotEnvArchivoInexistente(t *testing.T) {
	definidas, err := CargarDotEnv(filepath.Join(t.TempDir(), "no-existe.env"))
	if err != nil {
		t.Fatalf("un archivo inexistente no debe ser error: %v", err)
	}
	if definidas != 0 {
		t.Fatalf("definidas = %d, se esperaban 0", definidas)
	}
}

func TestInterpretarLineaDotEnvInvalida(t *testing.T) {
	casos := []string{
		"sin-igual",
		"=valor",
		"CLAVE CON ESPACIO=valor",
	}
	for _, caso := range casos {
		if _, _, ok, err := interpretarLineaDotEnv(caso); ok || err == nil {
			t.Errorf("la línea %q debía ser inválida (ok=%v, err=%v)", caso, ok, err)
		}
	}
}

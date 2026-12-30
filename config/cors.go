package config

import (
	"os"
	"strings"
)

// CORSAllowedOrigins devuelve los orígenes permitidos por el filtro CORS.
//
// Prioridad:
//  1. CORS_ALLOWED_ORIGINS, separada por comas. El valor "*" permite todos.
//  2. En desarrollo, los orígenes locales del ROOT y del MF Cotizaciones.
//  3. En otros entornos, los subdominios institucionales.
func CORSAllowedOrigins(runMode string) []string {
	if raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); raw != "" {
		origenes := make([]string, 0)
		for _, parte := range strings.Split(raw, ",") {
			if origen := strings.TrimSpace(parte); origen != "" {
				origenes = append(origenes, origen)
			}
		}
		if len(origenes) > 0 {
			return origenes
		}
	}

	if runMode == "dev" {
		return []string{
			"http://localhost:4200",
			"http://127.0.0.1:4200",
			"http://localhost:4204",
			"http://127.0.0.1:4204",
		}
	}

	return []string{"*.udistrital.edu.co"}
}
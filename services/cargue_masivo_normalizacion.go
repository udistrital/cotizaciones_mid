package services

import (
	"net/http"
	"strings"
	"unicode"
)

const msgCatalogoInconsistente = "Catálogo inconsistente: dos valores de Parámetros coinciden al normalizar"

// reemplazoTildes quita las tildes del español. La letra Ñ no cambia.
var reemplazoTildes = strings.NewReplacer(
	"Á", "A", "É", "E", "Í", "I", "Ó", "O", "Ú", "U", "Ü", "U",
)

// normalizarCatalogo prepara un valor de catálogo para compararlo: mayúsculas,
// sin tildes y sin espacios. Ningún otro signo cambia.
func normalizarCatalogo(valor string) string {
	sinTildes := reemplazoTildes.Replace(strings.ToUpper(valor))
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, sinTildes)
}

// tablaCatalogo indexa los nombres de catálogo por su forma normalizada.
// Dos nombres distintos que normalizan igual impiden decidir el valor correcto,
// así que responde 502.
func tablaCatalogo(nombres []string) (map[string]string, error) {
	tabla := make(map[string]string, len(nombres))
	for _, nombre := range nombres {
		clave := normalizarCatalogo(nombre)
		if previo, ok := tabla[clave]; ok && previo != nombre {
			return nil, errorSolicitud(http.StatusBadGateway, msgCatalogoInconsistente, nil)
		}
		tabla[clave] = nombre
	}
	return tabla, nil
}

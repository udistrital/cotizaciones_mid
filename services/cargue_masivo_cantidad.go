package services

import (
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
)

// patronNumeroCargue acepta dígitos con un punto decimal opcional, sin signo.
var patronNumeroCargue = regexp.MustCompile(`^(\d+\.?\d*|\.\d+)$`)

// parsearCantidadCargue convierte la celda Cantidad en un número JSON listo
// para validarCantidad. Una celda numérica se toma tal como está. El texto
// elimina espacios y guiones, admite un solo separador decimal (punto o coma)
// y redondea a dos decimales con mitad hacia arriba. La aritmética usa
// racionales, así que no hay error de flotantes.
func parsearCantidadCargue(texto string, numerica bool) (json.RawMessage, error) {
	if numerica {
		return json.RawMessage(strings.TrimSpace(texto)), nil
	}
	limpio := strings.TrimSpace(texto)
	if strings.HasPrefix(limpio, "-") {
		return nil, errorSolicitud(http.StatusBadRequest, msgCantidadInvalida, nil)
	}
	limpio = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\u00a0' || r == '-' {
			return -1
		}
		return r
	}, limpio)
	if strings.Count(limpio, ".")+strings.Count(limpio, ",") > 1 {
		return nil, errorSolicitud(http.StatusBadRequest, msgCantidadInvalida, nil)
	}
	limpio = strings.Replace(limpio, ",", ".", 1)
	if !patronNumeroCargue.MatchString(limpio) {
		return nil, errorSolicitud(http.StatusBadRequest, msgCantidadInvalida, nil)
	}
	racional, ok := new(big.Rat).SetString(limpio)
	if !ok {
		return nil, errorSolicitud(http.StatusBadRequest, msgCantidadInvalida, nil)
	}
	// Redondeo a centésimos con mitad hacia arriba: floor(100·r + 1/2).
	x := new(big.Int).Mul(racional.Num(), big.NewInt(200))
	x.Add(x, racional.Denom())
	y := new(big.Int).Mul(racional.Denom(), big.NewInt(2))
	centesimos := new(big.Int).Quo(x, y)
	if centesimos.Sign() == 0 {
		return nil, errorSolicitud(http.StatusBadRequest, msgCantidadInvalida, nil)
	}
	return json.RawMessage(formatearCentesimos(centesimos)), nil
}

// formatearCentesimos escribe 45401 como "454.01" y 45450 como "454.5".
func formatearCentesimos(centesimos *big.Int) string {
	entero := new(big.Int).Quo(centesimos, big.NewInt(100)).String()
	fraccion := new(big.Int).Rem(centesimos, big.NewInt(100)).Int64()
	switch {
	case fraccion == 0:
		return entero
	case fraccion%10 == 0:
		return fmt.Sprintf("%s.%d", entero, fraccion/10)
	default:
		return fmt.Sprintf("%s.%02d", entero, fraccion)
	}
}

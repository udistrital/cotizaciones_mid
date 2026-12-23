package utils

import (
	"crypto/rand"
	"fmt"
	"regexp"
)

var uuidCanonico = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func EsUUIDCanonico(valor string) bool {
	return uuidCanonico.MatchString(valor)
}

func EsIDOperacionDocumental(valor string) bool {
	return EsUUIDCanonico(valor) && valor[14] == '4' &&
		(valor[19] == '8' || valor[19] == '9' || valor[19] == 'a' || valor[19] == 'b')
}

func NuevoIDOperacionDocumental() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", fmt.Errorf("no fue posible generar el identificador de operación: %w", err)
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", bytes[:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:]), nil
}

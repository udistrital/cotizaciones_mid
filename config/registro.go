package config

import (
	"fmt"
	"strconv"
	"strings"

	beego "github.com/beego/beego/v2/server/web"
)

// Claves de app.conf con los valores provisionales de tipo_registro.
const (
	ClaveRegistroManual       = "RegistroManual"
	ClaveRegistroCargueMasivo = "RegistroCargueMasivo"
)

// Valores provisionales de tipo_registro. Se usan cuando la variable de entorno
// correspondiente está vacía. Son provisionales hasta la migración a valores
// reales.
const (
	ValorProvisionalRegistroManual       = 1
	ValorProvisionalRegistroCargueMasivo = 2
)

// ValoresRegistro devuelve los valores provisionales de tipo_registro leídos de
// app.conf. Ver ValoresRegistroDesde.
func ValoresRegistro() (int, int, error) {
	return ValoresRegistroDesde(func(clave string) string {
		valor, _ := beego.AppConfig.String(clave)
		return valor
	})
}

// ValoresRegistroDesde devuelve el valor de RegistroManual y de
// RegistroCargueMasivo que entrega leer. Un valor vacío usa el provisional del
// tipo. Devuelve error si un valor no es un entero positivo; el arranque del
// MID debe fallar en ese caso.
func ValoresRegistroDesde(leer func(clave string) string) (int, int, error) {
	manual, err := valorRegistro(leer, ClaveRegistroManual, ValorProvisionalRegistroManual)
	if err != nil {
		return 0, 0, err
	}
	cargue, err := valorRegistro(leer, ClaveRegistroCargueMasivo, ValorProvisionalRegistroCargueMasivo)
	if err != nil {
		return 0, 0, err
	}
	return manual, cargue, nil
}

// valorRegistro interpreta una clave de registro. Un valor vacío devuelve el
// provisional del tipo.
func valorRegistro(leer func(clave string) string, clave string, provisional int) (int, error) {
	texto := strings.TrimSpace(leer(clave))
	if texto == "" {
		return provisional, nil
	}
	valor, err := strconv.Atoi(texto)
	if err != nil || valor <= 0 {
		return 0, fmt.Errorf("configuración %s: se esperaba un entero positivo, se obtuvo %q", clave, texto)
	}
	return valor, nil
}

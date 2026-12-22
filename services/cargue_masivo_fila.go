package services

import (
	"strings"
	"unicode/utf8"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Motivos de rechazo de una fila. Son el texto que ve el usuario en Erróneos.
const (
	motivoTipoNoPermitido    = "tipo no permitido para un ítem"
	motivoNombreObligatorio  = "nombre obligatorio"
	motivoNombreLargo        = "nombre de más de 300 caracteres"
	motivoDescripcionCorta   = "descripción de al menos 15 caracteres"
	motivoUnidadNoEncontrada = "valor no encontrado en el catálogo"
	motivoCantidadNoValida   = "cantidad no válida"
)

// Límites de nombre y descripción del cargue.
const (
	maxCaracteresNombreCargue      = 300
	minCaracteresDescripcionCargue = 15
	// maxCaracteresValorError es el largo máximo del texto de una celda en un error.
	maxCaracteresValorError = 50
)

// valorCampo devuelve el texto original de una celda para mostrarlo en un error.
// Una celda vacía o con solo espacios devuelve "". Un texto de más de
// maxCaracteresValorError caracteres se recorta y termina en "…".
func valorCampo(texto string) *string {
	if strings.TrimSpace(texto) == "" {
		vacio := ""
		return &vacio
	}
	if runas := []rune(texto); len(runas) > maxCaracteresValorError {
		recortado := string(runas[:maxCaracteresValorError]) + "…"
		return &recortado
	}
	return &texto
}

// errorCampo es un campo de la fila que no cumple su regla.
type errorCampo struct {
	// Campo es el nombre del encabezado de la columna, como "Unidad".
	Campo string
	// Motivo es el texto que ve el usuario.
	Motivo string
	// Valor es el texto de la celda para mostrar. Nil si no se muestra.
	Valor *string
}

// validarFilaCargue aplica las reglas de todos los campos de una fila con los
// catálogos ya cargados. Devuelve los campos del ítem solo si la fila no tiene
// errores; si los tiene, devuelve un error por campo en el orden de las columnas.
// No consulta Parámetros ni el CRUD.
func validarFilaCargue(fila filaCargue, cat catalogosCargue) (models.CamposDetalleSolicitud, []errorCampo) {
	var errores []errorCampo
	agregar := func(campo, motivo string, valor *string) {
		errores = append(errores, errorCampo{Campo: campo, Motivo: motivo, Valor: valor})
	}

	tipo, ok := tipoCargue(fila.Tipo, cat.tipos)
	if !ok {
		agregar("Tipo", motivoTipoNoPermitido, valorCampo(fila.Tipo))
	}
	nombre := strings.TrimSpace(fila.Nombre)
	switch {
	case nombre == "":
		agregar("Nombre", motivoNombreObligatorio, valorCampo(fila.Nombre))
	case utf8.RuneCountInString(nombre) > maxCaracteresNombreCargue:
		// El nombre largo no muestra su texto, solo el motivo con la longitud.
		agregar("Nombre", motivoNombreLargo, nil)
	}
	descripcion := strings.TrimSpace(fila.Descripcion)
	if utf8.RuneCountInString(descripcion) < minCaracteresDescripcionCargue {
		agregar("Descripción", motivoDescripcionCorta, valorCampo(fila.Descripcion))
	}
	unidad, ok := cat.unidades[normalizarCatalogo(fila.Unidad)]
	if !ok {
		agregar("Unidad", motivoUnidadNoEncontrada, valorCampo(fila.Unidad))
	}
	cantidad, err := parsearCantidadCargue(fila.Cantidad, fila.CantidadNumerica)
	if err == nil {
		err = validarCantidad(cantidad)
	}
	if err != nil {
		agregar("Cantidad", motivoCantidadNoValida, valorCampo(fila.Cantidad))
	}

	if len(errores) > 0 {
		return models.CamposDetalleSolicitud{}, errores
	}
	return models.CamposDetalleSolicitud{
		Nombre:             &nombre,
		Descripcion:        &descripcion,
		TipoBienServicioId: &tipo,
		UnidadMedidaId:     &unidad,
		Cantidad:           cantidad,
	}, nil
}

// tipoCargue traduce la columna Tipo al Id de TIP_NEC_COT. Solo BIEN y SERVICIO
// son válidos para un ítem; la mixta no se acepta.
func tipoCargue(texto string, tipos ClasificacionIDs) (int, bool) {
	switch normalizarCatalogo(texto) {
	case codigoClasificacionBien:
		return tipos.Bien, true
	case codigoClasificacionServicio:
		return tipos.Servicio, true
	}
	return 0, false
}

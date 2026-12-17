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
)

// validarFilaCargue aplica las reglas de una fila con los catálogos ya cargados.
// Devuelve los campos del ítem, o el motivo del primer campo que no cumple.
// No consulta Parámetros ni el CRUD.
func validarFilaCargue(fila filaCargue, cat catalogosCargue) (models.CamposDetalleSolicitud, string) {
	tipo, ok := tipoCargue(fila.Tipo, cat.tipos)
	if !ok {
		return models.CamposDetalleSolicitud{}, motivoTipoNoPermitido
	}
	nombre := strings.TrimSpace(fila.Nombre)
	if nombre == "" {
		return models.CamposDetalleSolicitud{}, motivoNombreObligatorio
	}
	if utf8.RuneCountInString(nombre) > maxCaracteresNombreCargue {
		return models.CamposDetalleSolicitud{}, motivoNombreLargo
	}
	descripcion := strings.TrimSpace(fila.Descripcion)
	if utf8.RuneCountInString(descripcion) < minCaracteresDescripcionCargue {
		return models.CamposDetalleSolicitud{}, motivoDescripcionCorta
	}
	unidad, ok := cat.unidades[normalizarCatalogo(fila.Unidad)]
	if !ok {
		return models.CamposDetalleSolicitud{}, motivoUnidadNoEncontrada
	}
	cantidad, err := parsearCantidadCargue(fila.Cantidad, fila.CantidadNumerica)
	if err != nil {
		return models.CamposDetalleSolicitud{}, motivoCantidadNoValida
	}
	if err := validarCantidad(cantidad); err != nil {
		return models.CamposDetalleSolicitud{}, motivoCantidadNoValida
	}
	return models.CamposDetalleSolicitud{
		Nombre:             &nombre,
		Descripcion:        &descripcion,
		TipoBienServicioId: &tipo,
		UnidadMedidaId:     &unidad,
		Cantidad:           cantidad,
	}, ""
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

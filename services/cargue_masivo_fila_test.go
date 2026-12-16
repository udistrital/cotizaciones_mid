package services

import (
	"strings"
	"testing"
)

// catalogoCarguePrueba arma los catálogos de una lote sin consultar Parámetros.
func catalogoCarguePrueba() catalogosCargue {
	return catalogosCargue{
		unidades: map[string]int{
			normalizarCatalogo("UNIDAD"):           8216,
			normalizarCatalogo("HORA DE SERVICIO"): 8237,
			normalizarCatalogo("MES DE SERVICIO"):  8240,
		},
		tipos: ClasificacionIDs{Bien: idBienPrueba, Servicio: idServicioPrueba, Mixta: idMixtaPrueba},
	}
}

// filaCarguePrueba es una fila válida de bien que la función de prueba puede cambiar.
func filaCarguePrueba(cambiar func(*filaCargue)) filaCargue {
	fila := filaCargue{
		Idx:         3,
		Tipo:        "Bien",
		Nombre:      "Bien 1",
		Descripcion: descripcionValidaPrueba,
		Unidad:      "UNIDAD",
		Cantidad:    "454,00",
	}
	if cambiar != nil {
		cambiar(&fila)
	}
	return fila
}

func TestValidarFilaCargueMotivos(t *testing.T) {
	casos := []struct {
		nombre string
		fila   filaCargue
		motivo string
	}{
		{"bien válido", filaCarguePrueba(nil), ""},
		{"tipo en minúsculas", filaCarguePrueba(func(f *filaCargue) { f.Tipo = "bien" }), ""},
		{"servicio con unidad de tiempo", filaCarguePrueba(func(f *filaCargue) {
			f.Tipo, f.Unidad = "Servicio", "HORA DE SERVICIO"
		}), ""},
		{"tipo mixto", filaCarguePrueba(func(f *filaCargue) { f.Tipo = "Bienes y servicios" }), motivoTipoNoPermitido},
		{"nombre vacío", filaCarguePrueba(func(f *filaCargue) { f.Nombre = "" }), motivoNombreObligatorio},
		{"nombre con solo espacios", filaCarguePrueba(func(f *filaCargue) { f.Nombre = "   " }), motivoNombreObligatorio},
		{"nombre de 300 caracteres", filaCarguePrueba(func(f *filaCargue) { f.Nombre = strings.Repeat("N", 300) }), ""},
		{"nombre de 301 caracteres", filaCarguePrueba(func(f *filaCargue) { f.Nombre = strings.Repeat("N", 301) }), motivoNombreLargo},
		{"nombre fuera de catálogo", filaCarguePrueba(func(f *filaCargue) { f.Nombre = "Monitor 27 IPS" }), ""},
		{"descripción de 14", filaCarguePrueba(func(f *filaCargue) { f.Descripcion = "ABCDEFGHIJKLMN" }), motivoDescripcionCorta},
		{"descripción de 15", filaCarguePrueba(func(f *filaCargue) { f.Descripcion = "ABCDEFGHIJKLMNO" }), ""},
		{"unidad fuera de catálogo", filaCarguePrueba(func(f *filaCargue) { f.Unidad = "QUILO" }), motivoUnidadNoEncontrada},
		{"unidad con espacios extra", filaCarguePrueba(func(f *filaCargue) { f.Unidad = "Hora  de Servicio" }), ""},
		{"cantidad con dos separadores", filaCarguePrueba(func(f *filaCargue) { f.Cantidad = "1.234,50" }), motivoCantidadNoValida},
		{"cantidad de 13 dígitos", filaCarguePrueba(func(f *filaCargue) { f.Cantidad = "1234567890123" }), motivoCantidadNoValida},
		{"cantidad vacía", filaCarguePrueba(func(f *filaCargue) { f.Cantidad = "" }), motivoCantidadNoValida},
		{"cantidad numérica", filaCarguePrueba(func(f *filaCargue) { f.Cantidad, f.CantidadNumerica = "456465.45", true }), ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			_, motivo := validarFilaCargue(c.fila, catalogoCarguePrueba())
			if motivo != c.motivo {
				t.Fatalf("motivo = %q, se esperaba %q", motivo, c.motivo)
			}
		})
	}
}

func TestValidarFilaCargueResuelveIdsDeTipoYUnidad(t *testing.T) {
	campos, motivo := validarFilaCargue(filaCarguePrueba(func(f *filaCargue) {
		f.Tipo, f.Unidad, f.Cantidad = "Servicio", "HORA DE SERVICIO", "12,5"
	}), catalogoCarguePrueba())
	if motivo != "" {
		t.Fatalf("motivo = %q, se esperaba válida", motivo)
	}
	if *campos.TipoBienServicioId != idServicioPrueba || *campos.UnidadMedidaId != 8237 {
		t.Fatalf("ids = tipo %d unidad %d", *campos.TipoBienServicioId, *campos.UnidadMedidaId)
	}
	if string(campos.Cantidad) != "12.5" {
		t.Fatalf("cantidad = %s, se esperaba 12.5", campos.Cantidad)
	}
}

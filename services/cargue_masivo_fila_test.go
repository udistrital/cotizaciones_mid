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
		Columnas:    map[string]string{"Tipo": "C", "Nombre": "D", "Descripción": "E", "Unidad": "F", "Cantidad": "G"},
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
			_, errores := validarFilaCargue(c.fila, catalogoCarguePrueba())
			if motivo := motivoPrimero(errores); motivo != c.motivo {
				t.Fatalf("motivo = %q, se esperaba %q", motivo, c.motivo)
			}
		})
	}
}

// motivoPrimero devuelve el motivo del primer error, o "" si la lista está vacía.
func motivoPrimero(errores []errorCampo) string {
	if len(errores) == 0 {
		return ""
	}
	return errores[0].Motivo
}

func TestValidarFilaCargueReportaTodosLosErrores(t *testing.T) {
	fila := filaCarguePrueba(func(f *filaCargue) {
		f.Tipo, f.Unidad = "Bienes y servicios", "QUILO"
	})

	_, errores := validarFilaCargue(fila, catalogoCarguePrueba())
	if len(errores) != 2 {
		t.Fatalf("errores = %d, se esperaban 2", len(errores))
	}
	if errores[0].Campo != "Tipo" || errores[0].Motivo != motivoTipoNoPermitido {
		t.Fatalf("primer error = %+v, se esperaba Tipo con %q", errores[0], motivoTipoNoPermitido)
	}
	if errores[1].Campo != "Unidad" || errores[1].Motivo != motivoUnidadNoEncontrada {
		t.Fatalf("segundo error = %+v, se esperaba Unidad con %q", errores[1], motivoUnidadNoEncontrada)
	}
}

func TestValidarFilaCargueResuelveIdsDeTipoYUnidad(t *testing.T) {
	campos, errores := validarFilaCargue(filaCarguePrueba(func(f *filaCargue) {
		f.Tipo, f.Unidad, f.Cantidad = "Servicio", "HORA DE SERVICIO", "12,5"
	}), catalogoCarguePrueba())
	if len(errores) != 0 {
		t.Fatalf("errores = %+v, se esperaba válida", errores)
	}
	if *campos.TipoBienServicioId != idServicioPrueba || *campos.UnidadMedidaId != 8237 {
		t.Fatalf("ids = tipo %d unidad %d", *campos.TipoBienServicioId, *campos.UnidadMedidaId)
	}
	if string(campos.Cantidad) != "12.5" {
		t.Fatalf("cantidad = %s, se esperaba 12.5", campos.Cantidad)
	}
}

func TestValidarFilaCargueCincoErroresEnOrdenDeColumnas(t *testing.T) {
	fila := filaCarguePrueba(func(f *filaCargue) {
		f.Tipo, f.Nombre, f.Descripcion, f.Unidad, f.Cantidad = "Mixto", "", "corta", "QUILO", "diez"
	})

	_, errores := validarFilaCargue(fila, catalogoCarguePrueba())
	esperados := []string{"Tipo", "Nombre", "Descripción", "Unidad", "Cantidad"}
	if len(errores) != len(esperados) {
		t.Fatalf("errores = %d, se esperaban %d", len(errores), len(esperados))
	}
	for i, campo := range esperados {
		if errores[i].Campo != campo {
			t.Fatalf("error %d en %q, se esperaba %q", i, errores[i].Campo, campo)
		}
	}
}

// errorDePrueba devuelve el error del campo indicado, o falla la prueba si no existe.
func errorDePrueba(t *testing.T, errores []errorCampo, campo string) errorCampo {
	t.Helper()
	for _, e := range errores {
		if e.Campo == campo {
			return e
		}
	}
	t.Fatalf("no hay error para el campo %q en %+v", campo, errores)
	return errorCampo{}
}

func TestValidarFilaCargueValorDelError(t *testing.T) {
	cincuenta := strings.Repeat("U", 50)
	ochenta := strings.Repeat("U", 80)
	conAcentos := strings.Repeat("ñ", 60)

	casos := []struct {
		nombre   string
		fila     filaCargue
		campo    string
		esperado *string
	}{
		{"texto de 80 caracteres se recorta a 50 con puntos suspensivos",
			filaCarguePrueba(func(f *filaCargue) { f.Unidad = ochenta }), "Unidad", ptrPrueba(cincuenta + "…")},
		{"texto de exactamente 50 caracteres no se recorta",
			filaCarguePrueba(func(f *filaCargue) { f.Unidad = cincuenta }), "Unidad", ptrPrueba(cincuenta)},
		{"acentos se recortan por caracteres y no por bytes",
			filaCarguePrueba(func(f *filaCargue) { f.Unidad = conAcentos }), "Unidad",
			ptrPrueba(strings.Repeat("ñ", 50) + "…")},
		{"el texto original no se normaliza",
			filaCarguePrueba(func(f *filaCargue) { f.Unidad = "  quilo " }), "Unidad", ptrPrueba("  quilo ")},
		{"tipo mixto muestra el texto de la celda",
			filaCarguePrueba(func(f *filaCargue) { f.Tipo = "Mixto" }), "Tipo", ptrPrueba("Mixto")},
		{"cantidad vacía muestra valor vacío",
			filaCarguePrueba(func(f *filaCargue) { f.Cantidad = "" }), "Cantidad", ptrPrueba("")},
		{"cantidad con solo espacios muestra valor vacío",
			filaCarguePrueba(func(f *filaCargue) { f.Cantidad = "   " }), "Cantidad", ptrPrueba("")},
		{"nombre vacío muestra valor vacío",
			filaCarguePrueba(func(f *filaCargue) { f.Nombre = "  " }), "Nombre", ptrPrueba("")},
		{"nombre de 301 caracteres no muestra valor",
			filaCarguePrueba(func(f *filaCargue) { f.Nombre = strings.Repeat("N", 301) }), "Nombre", nil},
		{"cantidad numérica muestra su texto",
			filaCarguePrueba(func(f *filaCargue) {
				f.Cantidad, f.CantidadNumerica = "-5", true
			}), "Cantidad", ptrPrueba("-5")},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			_, errores := validarFilaCargue(c.fila, catalogoCarguePrueba())
			e := errorDePrueba(t, errores, c.campo)
			if c.esperado == nil {
				if e.Valor != nil {
					t.Fatalf("valor = %q, se esperaba nil", *e.Valor)
				}
				return
			}
			if e.Valor == nil || *e.Valor != *c.esperado {
				t.Fatalf("valor = %v, se esperaba %q", e.Valor, *c.esperado)
			}
		})
	}
}

// ptrPrueba devuelve un puntero al texto dado, para los valores esperados.
func ptrPrueba(texto string) *string {
	return &texto
}

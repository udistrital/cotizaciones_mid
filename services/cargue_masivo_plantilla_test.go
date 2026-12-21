package services

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

const descripcionValidaPrueba = "ABCDEFGHIJKLMNO"

// crearXlsxPrueba escribe la primera hoja con las celdas dadas. La clave es la
// celda (por ejemplo "A2") y el valor se guarda como número si es float64 o como
// texto si es string.
func crearXlsxPrueba(t *testing.T, celdas map[string]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	hoja := f.GetSheetName(0)
	for celda, valor := range celdas {
		if err := f.SetCellValue(hoja, celda, valor); err != nil {
			t.Fatalf("SetCellValue(%s): %v", celda, err)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("escribir xlsx de prueba: %v", err)
	}
	return buf.Bytes()
}

// encabezadoCargue devuelve las celdas de un encabezado con las cinco columnas
// en la fila dada.
func encabezadoCargue(fila string, columnas ...string) map[string]any {
	celdas := map[string]any{}
	letras := []string{"A", "B", "C", "D", "E"}
	for i, c := range columnas {
		celdas[letras[i]+fila] = c
	}
	return celdas
}

func TestLeerPlantillaCargueEncabezadoDebajoDeTituloIgnoraFilasVacias(t *testing.T) {
	celdas := map[string]any{"A1": "Carga de ítems de solicitud"}
	for k, v := range encabezadoCargue("2", "Tipo", "Nombre", "Descripción", "Unidad", "Cantidad") {
		celdas[k] = v
	}
	celdas["A3"], celdas["B3"], celdas["C3"], celdas["D3"], celdas["E3"] =
		"Bien", "Bien 1", descripcionValidaPrueba, "UNIDAD", "454,00"
	// Fila 4 vacía.
	celdas["A5"], celdas["B5"], celdas["C5"], celdas["D5"], celdas["E5"] =
		"Servicio", "Servicio 1", descripcionValidaPrueba, "HORA DE SERVICIO", 456465.45

	filas, err := leerPlantillaCargue(crearXlsxPrueba(t, celdas))
	if err != nil {
		t.Fatalf("leerPlantillaCargue err = %v", err)
	}
	if len(filas) != 2 {
		t.Fatalf("filas = %d, se esperaban 2 (la fila vacía no cuenta)", len(filas))
	}
	if filas[0].Idx != 3 || filas[0].Tipo != "Bien" || filas[0].Unidad != "UNIDAD" {
		t.Fatalf("primera fila = %+v", filas[0])
	}
	if filas[0].Cantidad != "454,00" || filas[0].CantidadNumerica {
		t.Fatalf("cantidad de texto = %q numérica=%v", filas[0].Cantidad, filas[0].CantidadNumerica)
	}
	if filas[1].Idx != 5 || filas[1].Cantidad != "456465.45" || !filas[1].CantidadNumerica {
		t.Fatalf("segunda fila = %+v, se esperaba Idx 5 con cantidad numérica 456465.45", filas[1])
	}
}

func TestLeerPlantillaCargueEncabezadoEnFila3(t *testing.T) {
	celdas := encabezadoCargue("3", "Tipo", "Nombre", "Descripción", "Unidad", "Cantidad")
	celdas["A4"], celdas["B4"], celdas["C4"], celdas["D4"], celdas["E4"] =
		"Bien", "Bien 1", descripcionValidaPrueba, "UNIDAD", "2"

	filas, err := leerPlantillaCargue(crearXlsxPrueba(t, celdas))
	if err != nil {
		t.Fatalf("leerPlantillaCargue err = %v", err)
	}
	if len(filas) != 1 || filas[0].Idx != 4 {
		t.Fatalf("filas = %+v, se esperaba una fila con Idx 4", filas)
	}
}

func TestLeerPlantillaCargueColumnaFaltanteResponde400(t *testing.T) {
	celdas := encabezadoCargue("2", "Tipo", "Nombre", "Descripción", "Cantidad")
	celdas["A3"], celdas["B3"], celdas["C3"], celdas["D3"] =
		"Bien", "Bien 1", descripcionValidaPrueba, "2"

	_, err := leerPlantillaCargue(crearXlsxPrueba(t, celdas))
	comprobarStatus(t, err, http.StatusBadRequest)
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) || !strings.Contains(solicitudErr.Message, "Unidad") {
		t.Fatalf("el mensaje no nombra la columna faltante Unidad: %v", err)
	}
}

func TestLeerPlantillaCargueSinFilasDeDatosResponde400(t *testing.T) {
	celdas := encabezadoCargue("2", "Tipo", "Nombre", "Descripción", "Unidad", "Cantidad")

	_, err := leerPlantillaCargue(crearXlsxPrueba(t, celdas))
	comprobarStatus(t, err, http.StatusBadRequest)
}

func TestLeerPlantillaCargueNoXlsxResponde400(t *testing.T) {
	_, err := leerPlantillaCargue([]byte("Tipo,Nombre,Descripción,Unidad,Cantidad\n"))
	comprobarStatus(t, err, http.StatusBadRequest)
}

func TestLeerPlantillaCargueLetraDeCadaColumna(t *testing.T) {
	// Encabezado en las columnas C a G, para que la letra no coincida con la posición base.
	celdas := map[string]any{
		"C2": "Tipo", "D2": "Nombre", "E2": "Descripción", "F2": "Unidad", "G2": "Cantidad",
		"C3": "Bien", "D3": "Bien 1", "E3": descripcionValidaPrueba, "F3": "UNIDAD", "G3": "2",
	}

	filas, err := leerPlantillaCargue(crearXlsxPrueba(t, celdas))
	if err != nil {
		t.Fatalf("leerPlantillaCargue err = %v", err)
	}
	esperadas := map[string]string{
		"Tipo": "C", "Nombre": "D", "Descripción": "E", "Unidad": "F", "Cantidad": "G",
	}
	for columna, letra := range esperadas {
		if filas[0].Columnas[columna] != letra {
			t.Fatalf("letra de %s = %q, se esperaba %q", columna, filas[0].Columnas[columna], letra)
		}
	}
}

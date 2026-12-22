package services

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"

	"github.com/xuri/excelize/v2"
)

const (
	msgPlantillaNoLegible    = "El archivo no es una plantilla de Excel legible"
	msgColumnasFaltantesCarg = "Faltan columnas en la plantilla: %s"
	msgSinFilasCargue        = "La plantilla no tiene filas de datos"
	maxFilasEncabezadoCargue = 50
)

// columnasCargue son las columnas que el encabezado debe tener, en orden.
var columnasCargue = []string{"Tipo", "Nombre", "Descripción", "Unidad", "Cantidad"}

// filaCargue es una fila de datos tal como viene de la plantilla, sin validar.
// Idx es el número de fila en la hoja, contando título y encabezado.
type filaCargue struct {
	Idx              int
	Tipo             string
	Nombre           string
	Descripcion      string
	Unidad           string
	Cantidad         string
	CantidadNumerica bool
	// Columnas es la letra del archivo de cada columna de columnasCargue, por su
	// nombre de encabezado.
	Columnas map[string]string
}

// leerPlantillaCargue lee la primera hoja del libro, busca el encabezado en las
// primeras 50 filas y devuelve las filas de datos que no están vacías.
func leerPlantillaCargue(contenido []byte) ([]filaCargue, error) {
	libro, err := excelize.OpenReader(bytes.NewReader(contenido))
	if err != nil {
		return nil, errorSolicitud(http.StatusBadRequest, msgPlantillaNoLegible, err)
	}
	defer libro.Close()

	hoja := libro.GetSheetName(0)
	matriz, err := libro.GetRows(hoja, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, errorSolicitud(http.StatusBadRequest, msgPlantillaNoLegible, err)
	}

	numeroEncabezado, posiciones, err := ubicarEncabezadoCargue(matriz)
	if err != nil {
		return nil, err
	}
	letras, err := letrasColumnasCargue(posiciones)
	if err != nil {
		return nil, err
	}

	var filas []filaCargue
	for i := numeroEncabezado; i < len(matriz); i++ {
		numeroFila := i + 1
		celda := func(columna string) string {
			j := posiciones[columna]
			if j < len(matriz[i]) {
				return matriz[i][j]
			}
			return ""
		}
		fila := filaCargue{
			Idx:         numeroFila,
			Tipo:        celda("Tipo"),
			Nombre:      celda("Nombre"),
			Descripcion: celda("Descripción"),
			Unidad:      celda("Unidad"),
			Cantidad:    celda("Cantidad"),
			Columnas:    letras,
		}
		if strings.TrimSpace(fila.Tipo+fila.Nombre+fila.Descripcion+fila.Unidad+fila.Cantidad) == "" {
			continue
		}
		referencia, err := excelize.CoordinatesToCellName(posiciones["Cantidad"]+1, numeroFila)
		if err != nil {
			return nil, errorSolicitud(http.StatusBadRequest, msgPlantillaNoLegible, err)
		}
		tipoCelda, err := libro.GetCellType(hoja, referencia)
		if err != nil {
			return nil, errorSolicitud(http.StatusBadRequest, msgPlantillaNoLegible, err)
		}
		// Sin atributo de tipo, OOXML trata la celda como número. El texto siempre
		// se guarda con tipo, así que una celda sin tipo y con valor es numérica.
		fila.CantidadNumerica = tipoCelda == excelize.CellTypeNumber ||
			(tipoCelda == excelize.CellTypeUnset && strings.TrimSpace(fila.Cantidad) != "")
		filas = append(filas, fila)
	}
	if len(filas) == 0 {
		return nil, errorSolicitud(http.StatusBadRequest, msgSinFilasCargue, nil)
	}
	return filas, nil
}

// letrasColumnasCargue devuelve la letra del archivo de cada columna obligatoria,
// a partir de su posición base cero en la fila del encabezado.
func letrasColumnasCargue(posiciones map[string]int) (map[string]string, error) {
	letras := make(map[string]string, len(columnasCargue))
	for _, columna := range columnasCargue {
		letra, err := excelize.ColumnNumberToName(posiciones[columna] + 1)
		if err != nil {
			return nil, errorSolicitud(http.StatusBadRequest, msgPlantillaNoLegible, err)
		}
		letras[columna] = letra
	}
	return letras, nil
}

// ubicarEncabezadoCargue busca la fila que contiene las cinco columnas en las
// primeras 50 filas. Devuelve el número de fila (desde 1) y la posición de cada
// columna. Si ninguna fila las tiene todas, nombra las faltantes de la fila
// con más coincidencias.
func ubicarEncabezadoCargue(matriz [][]string) (int, map[string]int, error) {
	var mejorPosiciones map[string]int
	for i := 0; i < len(matriz) && i < maxFilasEncabezadoCargue; i++ {
		posiciones := map[string]int{}
		for j, valor := range matriz[i] {
			for _, columna := range columnasCargue {
				if _, ya := posiciones[columna]; !ya && normalizarCatalogo(valor) == normalizarCatalogo(columna) {
					posiciones[columna] = j
				}
			}
		}
		if len(posiciones) == len(columnasCargue) {
			return i + 1, posiciones, nil
		}
		if len(posiciones) > len(mejorPosiciones) {
			mejorPosiciones = posiciones
		}
	}
	var faltantes []string
	for _, columna := range columnasCargue {
		if _, ok := mejorPosiciones[columna]; !ok {
			faltantes = append(faltantes, columna)
		}
	}
	return 0, nil, errorSolicitud(http.StatusBadRequest,
		fmt.Sprintf(msgColumnasFaltantesCarg, strings.Join(faltantes, ", ")), nil)
}

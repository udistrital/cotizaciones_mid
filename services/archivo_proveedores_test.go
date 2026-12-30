package services

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/xuri/excelize/v2"
)

func TestGenerarArchivoProveedores(t *testing.T) {
	proveedores := []models.ProveedorCoincidente{
		{
			ProveedorId:           10,
			TerceroId:             20,
			NombreCompleto:        "Proveedor de prueba",
			TipoDocumento:         "NIT",
			NumeroDocumento:       "900123456",
			ActividadesEconomicas: []int{123, 456},
		},
	}

	resultado, err := GenerarArchivoProveedores(9428, proveedores)
	if err != nil {
		t.Fatalf("error generando archivo: %v", err)
	}

	if resultado.NombreArchivo != "proveedores_coincidentes_solicitud_9428.xlsx" {
		t.Fatalf("nombre inesperado: %s", resultado.NombreArchivo)
	}

	if resultado.TipoArchivo != tipoMimeXLSX {
		t.Fatalf("tipo MIME inesperado: %s", resultado.TipoArchivo)
	}

	contenido, err := base64.StdEncoding.DecodeString(resultado.ContenidoBase64)
	if err != nil {
		t.Fatalf("Base64 inválido: %v", err)
	}

	libro, err := excelize.OpenReader(bytes.NewReader(contenido))
	if err != nil {
		t.Fatalf("el contenido no es un XLSX válido: %v", err)
	}
	defer libro.Close()

	casos := map[string]string{
		"A1": "ID proveedor",
		"C2": "Proveedor de prueba",
		"E2": "900123456",
		"F2": "123 | 456",
	}

	for celda, esperado := range casos {
		actual, err := libro.GetCellValue("Proveedores coincidentes", celda)
		if err != nil {
			t.Fatalf("error leyendo %s: %v", celda, err)
		}
		if actual != esperado {
			t.Errorf("%s = %q; se esperaba %q", celda, actual, esperado)
		}
	}
}

func TestGenerarArchivoProveedoresSinResultados(t *testing.T) {
	resultado, err := GenerarArchivoProveedores(9428, []models.ProveedorCoincidente{})
	if err != nil {
		t.Fatalf("error generando archivo vacío: %v", err)
	}

	if resultado.NombreArchivo != "proveedores_coincidentes_solicitud_9428.xlsx" {
		t.Fatalf("nombre inesperado: %s", resultado.NombreArchivo)
	}

	contenido, err := base64.StdEncoding.DecodeString(resultado.ContenidoBase64)
	if err != nil {
		t.Fatalf("Base64 inválido: %v", err)
	}

	libro, err := excelize.OpenReader(bytes.NewReader(contenido))
	if err != nil {
		t.Fatalf("el contenido no es un XLSX válido: %v", err)
	}
	defer libro.Close()

	encabezados := []string{
		"ID proveedor",
		"ID tercero",
		"Razón social",
		"Tipo documento",
		"Número documento",
		"Actividades económicas coincidentes",
	}

	for i, esperado := range encabezados {
		celda, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			t.Fatal(err)
		}

		actual, err := libro.GetCellValue("Proveedores coincidentes", celda)
		if err != nil {
			t.Fatalf("error leyendo %s: %v", celda, err)
		}
		if actual != esperado {
			t.Errorf("%s = %q; se esperaba %q", celda, actual, esperado)
		}
	}

	fila, err := libro.GetCellValue("Proveedores coincidentes", "A2")
	if err != nil {
		t.Fatal(err)
	}
	if fila != "" {
		t.Errorf("se esperaba una fila de datos vacía, se obtuvo %q", fila)
	}
}

func TestGenerarArchivoProveedoresMultiples(t *testing.T) {
	proveedores := []models.ProveedorCoincidente{
		{
			ProveedorId:           10,
			TerceroId:             20,
			NombreCompleto:        "Proveedor Uno SAS",
			TipoDocumento:         "NIT",
			NumeroDocumento:       "900123456",
			ActividadesEconomicas: []int{123, 456},
		},
		{
			ProveedorId:           30,
			TerceroId:             40,
			NombreCompleto:        "Proveedor Dos LTDA",
			TipoDocumento:         "CC",
			NumeroDocumento:       "1020304050",
			ActividadesEconomicas: []int{789},
		},
	}

	resultado, err := GenerarArchivoProveedores(9428, proveedores)
	if err != nil {
		t.Fatalf("error generando archivo: %v", err)
	}

	contenido, err := base64.StdEncoding.DecodeString(resultado.ContenidoBase64)
	if err != nil {
		t.Fatalf("Base64 inválido: %v", err)
	}

	libro, err := excelize.OpenReader(bytes.NewReader(contenido))
	if err != nil {
		t.Fatalf("XLSX inválido: %v", err)
	}
	defer libro.Close()

	casos := map[string]string{
		"A1": "ID proveedor",
		"B1": "ID tercero",
		"C1": "Razón social",
		"D1": "Tipo documento",
		"E1": "Número documento",
		"F1": "Actividades económicas coincidentes",
		"A2": "10",
		"B2": "20",
		"C2": "Proveedor Uno SAS",
		"D2": "NIT",
		"E2": "900123456",
		"F2": "123 | 456",
		"A3": "30",
		"B3": "40",
		"C3": "Proveedor Dos LTDA",
		"D3": "CC",
		"E3": "1020304050",
		"F3": "789",
	}

	for celda, esperado := range casos {
		actual, err := libro.GetCellValue("Proveedores coincidentes", celda)
		if err != nil {
			t.Fatalf("error leyendo %s: %v", celda, err)
		}
		if actual != esperado {
			t.Errorf("%s = %q; se esperaba %q", celda, actual, esperado)
		}
	}
}

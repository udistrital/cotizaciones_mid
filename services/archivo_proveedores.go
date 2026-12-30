package services

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/xuri/excelize/v2"
)

const tipoMimeXLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

func GenerarArchivoProveedores(
	solicitudID int,
	proveedores []models.ProveedorCoincidente,
) (models.ArchivoBase64, error) {
	libro := excelize.NewFile()
	defer libro.Close()

	const hoja = "Proveedores coincidentes"

	if err := libro.SetSheetName("Sheet1", hoja); err != nil {
		return models.ArchivoBase64{}, err
	}

	encabezados := []interface{}{
		"ID proveedor",
		"ID tercero",
		"Razón social",
		"Tipo documento",
		"Número documento",
		"Actividades económicas coincidentes",
	}

	if err := libro.SetSheetRow(hoja, "A1", &encabezados); err != nil {
		return models.ArchivoBase64{}, err
	}

	for i, proveedor := range proveedores {
		actividades := make([]string, len(proveedor.ActividadesEconomicas))
		for j, id := range proveedor.ActividadesEconomicas {
			actividades[j] = fmt.Sprintf("%d", id)
		}

		fila := []interface{}{
			proveedor.ProveedorId,
			proveedor.TerceroId,
			proveedor.NombreCompleto,
			proveedor.TipoDocumento,
			proveedor.NumeroDocumento,
			strings.Join(actividades, " | "),
		}

		celda := fmt.Sprintf("A%d", i+2)
		if err := libro.SetSheetRow(hoja, celda, &fila); err != nil {
			return models.ArchivoBase64{}, err
		}
	}

	buffer, err := libro.WriteToBuffer()
	if err != nil {
		return models.ArchivoBase64{}, err
	}

	nombre := fmt.Sprintf("proveedores_coincidentes_solicitud_%d.xlsx", solicitudID)

	return models.ArchivoBase64{
		NombreArchivo:   nombre,
		TipoArchivo:     tipoMimeXLSX,
		ContenidoBase64: base64.StdEncoding.EncodeToString(buffer.Bytes()),
	}, nil
}

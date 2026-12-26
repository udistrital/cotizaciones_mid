package services

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

func TestValidarArchivoGestionDocumentalAceptaFormatosPermitidos(t *testing.T) {
	casos := []struct {
		nombre string
		mime   string
		datos  []byte
	}{
		{"anexo.pdf", "application/pdf", pdfGestionDocumentalDePrueba()},
		{"xref-separado.pdf", "application/pdf", pdfGestionDocumentalXRefStreamDePrueba(" ", "XRef", "", "")},
		{"xref-sin-separador.pdf", "application/pdf", pdfGestionDocumentalXRefStreamDePrueba("", "XRef", "", "")},
		{"anexo.html", "text/html", htmlGestionDocumentalDePrueba()},
		{"anexo.png", "image/png", imagenGestionDocumentalDePrueba(t, "png")},
		{"anexo.jpg", "image/jpeg", imagenGestionDocumentalDePrueba(t, "jpeg")},
		{"anexo.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", xlsxGestionDocumentalDePrueba(t)},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			entrada := models.GestionDocumentalEntrada{
				Nombre:   caso.nombre,
				MimeType: caso.mime,
				File:     base64.StdEncoding.EncodeToString(caso.datos),
			}
			if len(entrada.File) < minimoBase64GestorDocumental {
				t.Fatalf("fixture demasiado pequeño para el contrato del Gestor: %d caracteres", len(entrada.File))
			}
			if _, err := validarArchivoGestionDocumental(entrada); err != nil {
				t.Fatalf("archivo válido rechazado: %v", err)
			}
		})
	}
}

func TestValidarArchivoGestionDocumentalAplicaLimitesYConsistencia(t *testing.T) {
	pdf := pdfGestionDocumentalDePrueba()
	html := htmlGestionDocumentalDePrueba()
	casos := []struct {
		nombre  string
		entrada models.GestionDocumentalEntrada
	}{
		{
			nombre: "nombre vacío",
			entrada: models.GestionDocumentalEntrada{
				MimeType: "application/pdf",
				File:     base64.StdEncoding.EncodeToString(pdf),
			},
		},
		{
			nombre: "nombre de espacios",
			entrada: models.GestionDocumentalEntrada{
				Nombre:   " \t ",
				MimeType: "application/pdf",
				File:     base64.StdEncoding.EncodeToString(pdf),
			},
		},
		{
			nombre: "archivo ausente",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.pdf", MimeType: "application/pdf",
			},
		},
		{
			nombre: "base64 malformado",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.pdf", MimeType: "application/pdf", File: "%%%not-base64%%%",
			},
		},
		{
			nombre: "archivo vacío decodificado",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.pdf", MimeType: "application/pdf", File: "",
			},
		},
		{
			nombre: "extensión no permitida",
			entrada: models.GestionDocumentalEntrada{
				Nombre:   "anexo.docx",
				MimeType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
				File:     base64.StdEncoding.EncodeToString(pdf),
			},
		},
		{
			nombre: "MIME ausente",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.pdf", File: base64.StdEncoding.EncodeToString(pdf),
			},
		},
		{
			nombre: "MIME inválido",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.pdf", MimeType: "not-a-mime", File: base64.StdEncoding.EncodeToString(pdf),
			},
		},
		{
			nombre: "MIME incompatible",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.pdf", MimeType: "image/png", File: base64.StdEncoding.EncodeToString(pdf),
			},
		},
		{
			nombre: "contenido incompatible",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.pdf", MimeType: "application/pdf", File: base64.StdEncoding.EncodeToString(html),
			},
		},
		{
			nombre: "contenido malformado",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.html", MimeType: "text/html",
				File: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("x"), 800)),
			},
		},
		{
			nombre: "imagen malformada",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.png", MimeType: "image/png",
				File: base64.StdEncoding.EncodeToString(
					append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte("x"), 800)...),
				),
			},
		},
		{
			nombre: "paquete XLSX malformado",
			entrada: models.GestionDocumentalEntrada{
				Nombre: "anexo.xlsx", MimeType: "application/zip",
				File: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("x"), 800)),
			},
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			if _, err := validarArchivoGestionDocumental(caso.entrada); err == nil {
				t.Fatal("se esperaba rechazar el archivo")
			}
		})
	}

	entrada := models.GestionDocumentalEntrada{
		Nombre:   "Cotización Ñandú.PDF",
		MimeType: "application/pdf; charset=binary",
		File:     base64.StdEncoding.EncodeToString(pdf),
	}
	if _, err := validarArchivoGestionDocumental(entrada); err != nil {
		t.Fatalf("se rechazó un MIME con parámetros o un nombre Unicode: %v", err)
	}
	entrada.MimeType = "application/x-pdf"
	if _, err := validarArchivoGestionDocumental(entrada); err != nil {
		t.Fatalf("se rechazó un alias MIME permitido: %v", err)
	}
}

func TestValidarArchivoGestionDocumentalRespetaUmbralBase64DelGestor(t *testing.T) {
	const htmlBase = "<html><body>ok</body></html>"
	casos := []struct {
		nombre         string
		tamano         int
		longitudBase64 int
		debeRechazar   bool
	}{
		{nombre: "debajo del umbral", tamano: 747, longitudBase64: 996, debeRechazar: true},
		{nombre: "umbral exacto", tamano: 748, longitudBase64: 1000},
		{nombre: "encima del umbral", tamano: 751, longitudBase64: 1004},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			contenido := []byte(htmlBase)
			contenido = append(contenido, bytes.Repeat([]byte(" "), caso.tamano-len(contenido))...)
			codificado := base64.StdEncoding.EncodeToString(contenido)
			if len(codificado) != caso.longitudBase64 {
				t.Fatalf("Base64 tiene %d caracteres; se esperaban %d", len(codificado), caso.longitudBase64)
			}

			decodificado, err := validarArchivoGestionDocumental(models.GestionDocumentalEntrada{
				Nombre:   "anexo.html",
				MimeType: "text/html",
				File:     codificado,
			})
			if caso.debeRechazar {
				if err == nil || !strings.Contains(err.Error(), "al menos 1.000 caracteres Base64") {
					t.Fatalf("se esperaba rechazo por el umbral mínimo; error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("se rechazó Base64 de %d caracteres: %v", caso.longitudBase64, err)
			}
			if !bytes.Equal(decodificado, contenido) {
				t.Fatal("el contenido decodificado no conserva exactamente los bytes originales")
			}
		})
	}
}

func TestValidarArchivoGestionDocumentalRespetaLimiteDeCincoMiB(t *testing.T) {
	crearEntrada := func(tamano int) models.GestionDocumentalEntrada {
		contenido := append([]byte(nil), htmlGestionDocumentalDePrueba()...)
		contenido = append(contenido, bytes.Repeat([]byte(" "), tamano-len(contenido))...)
		return models.GestionDocumentalEntrada{
			Nombre:   "anexo.html",
			MimeType: "text/html",
			File:     base64.StdEncoding.EncodeToString(contenido),
		}
	}

	if _, err := validarArchivoGestionDocumental(crearEntrada(tamanoMaximoArchivoDocumental)); err != nil {
		t.Fatalf("se rechazó un archivo exactamente de 5 MiB: %v", err)
	}
	if _, err := validarArchivoGestionDocumental(crearEntrada(tamanoMaximoArchivoDocumental + 1)); err == nil {
		t.Fatal("se aceptó un archivo superior a 5 MiB")
	}
}

func TestValidarArchivoGestionDocumentalAceptaMIMEAlternativosVerificados(t *testing.T) {
	casos := []struct {
		nombre string
		mime   string
		datos  []byte
	}{
		{"anexo.xlsx", "application/zip", xlsxGestionDocumentalDePrueba(t)},
		{"anexo.jpg", "image/pjpeg", imagenGestionDocumentalDePrueba(t, "jpeg")},
	}
	for _, caso := range casos {
		entrada := models.GestionDocumentalEntrada{
			Nombre:   caso.nombre,
			MimeType: caso.mime,
			File:     base64.StdEncoding.EncodeToString(caso.datos),
		}
		if _, err := validarArchivoGestionDocumental(entrada); err != nil {
			t.Errorf("%s con MIME %s fue rechazado: %v", caso.nombre, caso.mime, err)
		}
	}
}

func TestTieneEstructuraPDFReconoceSeparadoresValidosEnXRefStream(t *testing.T) {
	casos := []struct {
		nombre    string
		separador string
	}{
		{nombre: "/Type /XRef", separador: " "},
		{nombre: "/Type/XRef", separador: ""},
		{nombre: "tabulador", separador: "\t"},
		{nombre: "salto de línea", separador: "\n"},
		{nombre: "comentario", separador: "% comentario\n"},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			pdf := pdfGestionDocumentalXRefStreamDePrueba(caso.separador, "XRef", "", "")
			if !tieneEstructuraPDF(pdf) {
				t.Fatal("se rechazó un XRef stream con separadores PDF válidos")
			}
		})
	}
}

func TestTieneEstructuraPDFExigeXRefEnElDiccionarioReferenciado(t *testing.T) {
	casos := []struct {
		nombre           string
		contenidoPrevio  string
		extraDiccionario string
	}{
		{
			nombre:           "nombre dentro de una cadena",
			extraDiccionario: " /Nota (/Type /XRef)",
		},
		{
			nombre:           "nombre dentro de un comentario",
			extraDiccionario: " % /Type /XRef\n",
		},
		{
			nombre:          "nombre anterior a la sección indicada por startxref",
			contenidoPrevio: "% /Type /XRef\n",
		},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			pdf := pdfGestionDocumentalXRefStreamDePrueba(
				" ", "Catalog", caso.contenidoPrevio, caso.extraDiccionario)
			if tieneEstructuraPDF(pdf) {
				t.Fatal("se aceptó /XRef fuera del valor /Type del diccionario XRef")
			}
		})
	}
}

func pdfGestionDocumentalDePrueba() []byte {
	var documento bytes.Buffer
	documento.WriteString("%PDF-1.4\n")
	offsetCatalogo := documento.Len()
	documento.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	offsetPaginas := documento.Len()
	documento.WriteString("2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n")
	offsetXRef := documento.Len()
	fmt.Fprintf(&documento,
		"xref\n0 3\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \n",
		offsetCatalogo, offsetPaginas)
	fmt.Fprintf(&documento,
		"trailer\n<< /Size 3 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		offsetXRef)
	if documento.Len() < 800 {
		documento.Write(bytes.Repeat([]byte(" "), 800-documento.Len()))
	}
	return documento.Bytes()
}

func pdfGestionDocumentalXRefStreamDePrueba(
	separador, tipo, contenidoPrevio, extraDiccionario string,
) []byte {
	var documento bytes.Buffer
	documento.WriteString("%PDF-1.5\n")
	documento.WriteString(contenidoPrevio)

	offsetCatalogo := documento.Len()
	documento.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	offsetPaginas := documento.Len()
	documento.WriteString("2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n")
	offsetXRef := documento.Len()

	entradaXRef := func(tipo byte, offset int, generacion uint16) []byte {
		return []byte{
			tipo,
			byte(offset >> 24), byte(offset >> 16), byte(offset >> 8), byte(offset),
			byte(generacion >> 8), byte(generacion),
		}
	}
	datosXRef := []byte{0, 0, 0, 0, 0, 255, 255}
	datosXRef = append(datosXRef, entradaXRef(1, offsetCatalogo, 0)...)
	datosXRef = append(datosXRef, entradaXRef(1, offsetPaginas, 0)...)
	datosXRef = append(datosXRef, entradaXRef(1, offsetXRef, 0)...)

	fmt.Fprintf(&documento,
		"3 0 obj\n<< /Type%s/%s /Size 4 /Root 1 0 R /W [1 4 2] /Length %d%s >>\nstream\n",
		separador, tipo, len(datosXRef), extraDiccionario)
	documento.Write(datosXRef)
	documento.WriteString("\nendstream\nendobj\nstartxref\n")
	fmt.Fprintf(&documento, "%d\n%%%%EOF\n", offsetXRef)
	if documento.Len() < 800 {
		documento.Write(bytes.Repeat([]byte(" "), 800-documento.Len()))
	}
	return documento.Bytes()
}

func htmlGestionDocumentalDePrueba() []byte {
	html := []byte("<!doctype html><html><head><title>Documento</title></head><body>Contenido</body></html>")
	if len(html) < 800 {
		html = append(html, bytes.Repeat([]byte(" "), 800-len(html))...)
	}
	return html
}

func imagenGestionDocumentalDePrueba(t *testing.T, formato string) []byte {
	t.Helper()
	imagenRGBA := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			imagenRGBA.Set(x, y, color.RGBA{
				R: uint8(x * 3),
				G: uint8(y * 3),
				B: uint8((x*y + x + y) % 256),
				A: 255,
			})
		}
	}
	var contenido bytes.Buffer
	var err error
	if formato == "png" {
		err = png.Encode(&contenido, imagenRGBA)
	} else {
		err = jpeg.Encode(&contenido, imagenRGBA, &jpeg.Options{Quality: 90})
	}
	if err != nil {
		t.Fatalf("no se pudo crear fixture %s: %v", formato, err)
	}
	return contenido.Bytes()
}

func xlsxGestionDocumentalDePrueba(t *testing.T) []byte {
	t.Helper()
	var contenido bytes.Buffer
	archivo := zip.NewWriter(&contenido)
	partes := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/></Types>`,
		"xl/workbook.xml":     `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheets><sheet name="Hoja1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
	}
	var hoja strings.Builder
	hoja.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for fila := 1; fila <= 120; fila++ {
		fmt.Fprintf(&hoja, `<row r="%d"><c r="A%d" t="inlineStr"><is><t>celda-%03d-valida</t></is></c></row>`, fila, fila, fila)
	}
	hoja.WriteString("</sheetData></worksheet>")
	partes["xl/worksheets/sheet1.xml"] = hoja.String()

	for nombre, datos := range partes {
		cabecera := &zip.FileHeader{Name: nombre, Method: zip.Store}
		escritor, err := archivo.CreateHeader(cabecera)
		if err != nil {
			t.Fatalf("no se pudo crear parte XLSX %s: %v", nombre, err)
		}
		if _, err := escritor.Write([]byte(datos)); err != nil {
			t.Fatalf("no se pudo escribir parte XLSX %s: %v", nombre, err)
		}
	}
	if err := archivo.Close(); err != nil {
		t.Fatalf("no se pudo cerrar el fixture XLSX: %v", err)
	}
	return contenido.Bytes()
}

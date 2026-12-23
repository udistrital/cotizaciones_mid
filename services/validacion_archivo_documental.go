package services

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"path"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	tamanoMaximoArchivoDocumental = 5 * 1024 * 1024
	minimoBase64GestorDocumental  = 1000
	maximoPixelesImagenDocumental = int64(16_000_000)
	maximoParteXLSXDocumental     = 2 * 1024 * 1024
)

// application/zip solo se acepta si el paquete XLSX pasa la validación OOXML;
// image/pjpeg y application/x-pdf son alias heredados de sus tipos canónicos.
var mimesPorExtensionDocumental = map[string]map[string]struct{}{
	"pdf": {
		"application/pdf":   {},
		"application/x-pdf": {},
	},
	"html": {
		"text/html": {},
	},
	"png": {
		"image/png": {},
	},
	"jpg": {
		"image/jpeg":  {},
		"image/pjpeg": {},
	},
	"xlsx": {
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": {},
		"application/zip": {},
	},
}

func validarArchivoGestionDocumental(
	entrada models.GestionDocumentalEntrada,
) ([]byte, error) {
	if strings.TrimSpace(entrada.Nombre) == "" {
		return nil, fmt.Errorf("el nombre del archivo está vacío")
	}
	if entrada.File == "" {
		return nil, fmt.Errorf("el contenido del archivo está vacío")
	}

	contenido, err := base64.StdEncoding.Strict().DecodeString(entrada.File)
	if err != nil || base64.StdEncoding.EncodeToString(contenido) != entrada.File {
		return nil, fmt.Errorf("el contenido Base64 no es válido")
	}
	if len(contenido) == 0 {
		return nil, fmt.Errorf("el archivo decodificado está vacío")
	}
	if len(contenido) > tamanoMaximoArchivoDocumental {
		return nil, fmt.Errorf("el archivo supera el máximo de 5 MiB")
	}
	if len(entrada.File) < minimoBase64GestorDocumental {
		return nil, fmt.Errorf("el Gestor Documental requiere al menos 1.000 caracteres Base64")
	}

	nombreBase := entrada.Nombre[strings.LastIndexAny(entrada.Nombre, `/\`)+1:]
	extension := strings.TrimPrefix(strings.ToLower(path.Ext(nombreBase)), ".")
	if _, permitida := mimesPorExtensionDocumental[extension]; !permitida {
		return nil, fmt.Errorf("la extensión del archivo no está permitida")
	}
	tipoMIME, _, err := mime.ParseMediaType(strings.TrimSpace(entrada.MimeType))
	if err != nil {
		return nil, fmt.Errorf("el MIME declarado está ausente o no es válido")
	}
	tipoMIME = strings.ToLower(tipoMIME)
	if _, compatible := mimesPorExtensionDocumental[extension][tipoMIME]; !compatible {
		return nil, fmt.Errorf("el MIME declarado no corresponde a la extensión")
	}

	if err := validarContenidoGestionDocumental(extension, contenido); err != nil {
		return nil, err
	}
	return contenido, nil
}

func validarContenidoGestionDocumental(extension string, contenido []byte) error {
	switch extension {
	case "pdf":
		if !tieneEstructuraPDF(contenido) {
			return fmt.Errorf("el contenido no tiene una estructura PDF válida")
		}
	case "html":
		if !pareceHTML(contenido) {
			return fmt.Errorf("el contenido no tiene una estructura HTML válida")
		}
	case "png", "jpg":
		formatoEsperado := extension
		if extension == "jpg" {
			formatoEsperado = "jpeg"
		}
		if err := decodificarImagenAcotada(contenido, formatoEsperado); err != nil {
			return err
		}
	case "xlsx":
		if err := validarEstructuraXLSX(contenido); err != nil {
			return err
		}
	default:
		return fmt.Errorf("la extensión del archivo no está permitida")
	}
	return nil
}

func decodificarImagenAcotada(contenido []byte, formatoEsperado string) error {
	config, formato, err := image.DecodeConfig(bytes.NewReader(contenido))
	if err != nil {
		return fmt.Errorf("la imagen está dañada o no se puede interpretar")
	}
	if formato != formatoEsperado {
		return fmt.Errorf("el contenido de imagen no corresponde a la extensión")
	}
	if config.Width <= 0 || config.Height <= 0 ||
		int64(config.Width)*int64(config.Height) > maximoPixelesImagenDocumental {
		return fmt.Errorf("las dimensiones de la imagen exceden el límite de validación")
	}
	_, formatoDecodificado, err := image.Decode(bytes.NewReader(contenido))
	if err != nil || formatoDecodificado != formatoEsperado {
		return fmt.Errorf("la imagen está dañada o no se puede interpretar")
	}
	return nil
}

func pareceHTML(contenido []byte) bool {
	tokenizador := xhtml.NewTokenizer(bytes.NewReader(contenido))
	encontroElemento := false
	for {
		token := tokenizador.Next()
		switch token {
		case xhtml.ErrorToken:
			return tokenizador.Err() == io.EOF && encontroElemento
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			encontroElemento = true
		}
	}
}

// La verificación estructural de PDF comprueba el encabezado, xref/tráiler y
// EOF, pero no sustituye un parser PDF completo ni un análisis antimalware.
func tieneEstructuraPDF(contenido []byte) bool {
	if !bytes.HasPrefix(contenido, []byte("%PDF-")) || len(contenido) < 16 {
		return false
	}
	version := string(contenido[5:8])
	if version[0] != '1' && version != "2.0" {
		return false
	}
	if version[0] == '1' && (version[1] != '.' || version[2] < '0' || version[2] > '7') {
		return false
	}

	sinEspaciosFinales := bytes.TrimRight(contenido, " \t\r\n")
	if !bytes.HasSuffix(sinEspaciosFinales, []byte("%%EOF")) {
		return false
	}
	antesDeEOF := sinEspaciosFinales[:len(sinEspaciosFinales)-len("%%EOF")]
	indiceInicioXRef := bytes.LastIndex(antesDeEOF, []byte("startxref"))
	if indiceInicioXRef < 0 {
		return false
	}
	valorOffset := strings.TrimSpace(string(antesDeEOF[indiceInicioXRef+len("startxref"):]))
	offset, err := strconv.Atoi(valorOffset)
	if err != nil || offset < 0 || offset >= indiceInicioXRef {
		return false
	}

	seccionXRef := bytes.TrimSpace(contenido[offset:indiceInicioXRef])
	if bytes.HasPrefix(seccionXRef, []byte("xref")) {
		return bytes.Contains(seccionXRef, []byte("trailer")) &&
			bytes.Contains(seccionXRef, []byte("/Root"))
	}
	return tieneEstructuraXRefStreamPDF(seccionXRef)
}

func tieneEstructuraXRefStreamPDF(seccion []byte) bool {
	indice := 0
	omitirEspaciosYComentariosPDF(seccion, &indice)
	for i := 0; i < 2; i++ {
		if !leerEnteroPDF(seccion, &indice) {
			return false
		}
		omitirEspaciosYComentariosPDF(seccion, &indice)
	}
	obj, ok := leerTokenPDF(seccion, &indice)
	if !ok || obj != "obj" {
		return false
	}
	omitirEspaciosYComentariosPDF(seccion, &indice)
	if indice+1 >= len(seccion) || seccion[indice] != '<' || seccion[indice+1] != '<' {
		return false
	}
	indice += 2

	tipoVisto := false
	tipoXRef := false
	raizVisto := false
	for {
		omitirEspaciosYComentariosPDF(seccion, &indice)
		if indice+1 < len(seccion) && seccion[indice] == '>' && seccion[indice+1] == '>' {
			indice += 2
			break
		}
		clave, ok := leerNombrePDF(seccion, &indice)
		if !ok {
			return false
		}
		omitirEspaciosYComentariosPDF(seccion, &indice)

		switch clave {
		case "Type":
			if tipoVisto {
				return false
			}
			tipoVisto = true
			nombre, ok := leerNombrePDF(seccion, &indice)
			if ok {
				tipoXRef = nombre == "XRef"
			} else if !saltarValorPDF(seccion, &indice) {
				return false
			}
		case "Root":
			if raizVisto || !leerReferenciaPDF(seccion, &indice) {
				return false
			}
			raizVisto = true
		default:
			if !saltarValorPDF(seccion, &indice) {
				return false
			}
		}
	}
	if !tipoXRef || !raizVisto {
		return false
	}

	omitirEspaciosYComentariosPDF(seccion, &indice)
	stream, ok := leerTokenPDF(seccion, &indice)
	return ok && stream == "stream" && indice < len(seccion) &&
		(seccion[indice] == '\r' || seccion[indice] == '\n')
}

func leerEnteroPDF(datos []byte, indice *int) bool {
	token, ok := leerTokenPDF(datos, indice)
	if !ok {
		return false
	}
	numero, err := strconv.Atoi(token)
	return err == nil && numero >= 0
}

func leerReferenciaPDF(datos []byte, indice *int) bool {
	if !leerEnteroPDF(datos, indice) {
		return false
	}
	omitirEspaciosYComentariosPDF(datos, indice)
	if !leerEnteroPDF(datos, indice) {
		return false
	}
	omitirEspaciosYComentariosPDF(datos, indice)
	referencia, ok := leerTokenPDF(datos, indice)
	return ok && referencia == "R"
}

func leerNombrePDF(datos []byte, indice *int) (string, bool) {
	if *indice >= len(datos) || datos[*indice] != '/' {
		return "", false
	}
	*indice++
	inicio := *indice
	for *indice < len(datos) &&
		!esEspacioPDF(datos[*indice]) && !esDelimitadorPDF(datos[*indice]) {
		*indice++
	}
	return string(datos[inicio:*indice]), true
}

func leerTokenPDF(datos []byte, indice *int) (string, bool) {
	if *indice >= len(datos) ||
		esEspacioPDF(datos[*indice]) || esDelimitadorPDF(datos[*indice]) {
		return "", false
	}
	inicio := *indice
	for *indice < len(datos) &&
		!esEspacioPDF(datos[*indice]) && !esDelimitadorPDF(datos[*indice]) {
		*indice++
	}
	return string(datos[inicio:*indice]), true
}

func omitirEspaciosYComentariosPDF(datos []byte, indice *int) {
	for *indice < len(datos) {
		if esEspacioPDF(datos[*indice]) {
			*indice++
			continue
		}
		if datos[*indice] == '%' {
			for *indice < len(datos) && datos[*indice] != '\r' && datos[*indice] != '\n' {
				*indice++
			}
			continue
		}
		return
	}
}

func esEspacioPDF(caracter byte) bool {
	switch caracter {
	case 0, '\t', '\n', '\f', '\r', ' ':
		return true
	default:
		return false
	}
}

func esDelimitadorPDF(caracter byte) bool {
	switch caracter {
	case '(', ')', '<', '>', '[', ']', '/', '%':
		return true
	default:
		return false
	}
}

func saltarValorPDF(datos []byte, indice *int) bool {
	omitirEspaciosYComentariosPDF(datos, indice)
	if *indice >= len(datos) {
		return false
	}

	switch datos[*indice] {
	case '/':
		_, ok := leerNombrePDF(datos, indice)
		return ok
	case '(':
		return saltarCadenaLiteralPDF(datos, indice)
	case '[':
		return saltarValorCompuestoPDF(datos, indice, '[')
	case '<':
		if *indice+1 < len(datos) && datos[*indice+1] == '<' {
			return saltarValorCompuestoPDF(datos, indice, '<')
		}
		*indice++
		for *indice < len(datos) && datos[*indice] != '>' {
			*indice++
		}
		if *indice >= len(datos) {
			return false
		}
		*indice++
		return true
	default:
		token, ok := leerTokenPDF(datos, indice)
		if !ok {
			return false
		}
		if _, err := strconv.Atoi(token); err == nil {
			despuesDelPrimerEntero := *indice
			omitirEspaciosYComentariosPDF(datos, indice)
			if leerEnteroPDF(datos, indice) {
				omitirEspaciosYComentariosPDF(datos, indice)
				referencia, ok := leerTokenPDF(datos, indice)
				if ok && referencia == "R" {
					return true
				}
			}
			*indice = despuesDelPrimerEntero
		}
		return true
	}
}

func saltarCadenaLiteralPDF(datos []byte, indice *int) bool {
	*indice++
	profundidad := 1
	for *indice < len(datos) {
		switch datos[*indice] {
		case '\\':
			*indice++
			if *indice < len(datos) {
				if datos[*indice] == '\r' && *indice+1 < len(datos) && datos[*indice+1] == '\n' {
					*indice += 2
					continue
				}
				*indice++
			}
		case '(':
			profundidad++
			*indice++
		case ')':
			profundidad--
			*indice++
			if profundidad == 0 {
				return true
			}
		default:
			*indice++
		}
	}
	return false
}

func saltarValorCompuestoPDF(datos []byte, indice *int, apertura byte) bool {
	pila := []byte{apertura}
	*indice++
	if apertura == '<' {
		*indice++
	}
	for len(pila) > 0 {
		omitirEspaciosYComentariosPDF(datos, indice)
		if *indice >= len(datos) {
			return false
		}

		switch datos[*indice] {
		case '(':
			if !saltarCadenaLiteralPDF(datos, indice) {
				return false
			}
		case '[':
			pila = append(pila, '[')
			*indice++
		case ']':
			if pila[len(pila)-1] != '[' {
				return false
			}
			pila = pila[:len(pila)-1]
			*indice++
		case '<':
			if *indice+1 < len(datos) && datos[*indice+1] == '<' {
				pila = append(pila, '<')
				*indice += 2
				continue
			}
			*indice++
			for *indice < len(datos) && datos[*indice] != '>' {
				*indice++
			}
			if *indice >= len(datos) {
				return false
			}
			*indice++
		case '>':
			if *indice+1 >= len(datos) || datos[*indice+1] != '>' ||
				pila[len(pila)-1] != '<' {
				return false
			}
			pila = pila[:len(pila)-1]
			*indice += 2
		case '/':
			if _, ok := leerNombrePDF(datos, indice); !ok {
				return false
			}
		default:
			if _, ok := leerTokenPDF(datos, indice); !ok {
				return false
			}
		}
	}
	return true
}

func validarEstructuraXLSX(contenido []byte) error {
	archivoZIP, err := zip.NewReader(bytes.NewReader(contenido), int64(len(contenido)))
	if err != nil {
		return fmt.Errorf("el contenido no es un archivo XLSX")
	}
	partes := make(map[string]*zip.File, len(archivoZIP.File))
	hojas := make([]*zip.File, 0)
	for _, parte := range archivoZIP.File {
		nombre := path.Clean(parte.Name)
		if nombre == "." || strings.HasPrefix(nombre, "../") {
			return fmt.Errorf("el paquete XLSX contiene rutas inválidas")
		}
		if _, duplicada := partes[nombre]; duplicada {
			return fmt.Errorf("el paquete XLSX contiene partes duplicadas")
		}
		partes[nombre] = parte
		if strings.HasPrefix(nombre, "xl/worksheets/") &&
			path.Ext(nombre) == ".xml" && !strings.Contains(strings.TrimPrefix(nombre, "xl/worksheets/"), "/") {
			hojas = append(hojas, parte)
		}
	}

	tipos, err := leerParteXLSX(partes["[Content_Types].xml"])
	if err != nil {
		return fmt.Errorf("el paquete XLSX no contiene sus tipos de contenido")
	}
	if !tieneTipoContenidoLibro(tipos) {
		return fmt.Errorf("el paquete no declara un libro XLSX")
	}
	libro, err := leerParteXLSX(partes["xl/workbook.xml"])
	if err != nil || !tieneHojaLibro(libro) || len(hojas) == 0 {
		return fmt.Errorf("el paquete no contiene un libro XLSX interpretable")
	}
	for _, hoja := range hojas {
		contenidoHoja, err := leerParteXLSX(hoja)
		if err != nil || !tieneRaizXML(contenidoHoja, "worksheet") {
			return fmt.Errorf("el paquete XLSX contiene una hoja ilegible")
		}
	}
	return nil
}

func leerParteXLSX(parte *zip.File) ([]byte, error) {
	if parte == nil {
		return nil, fmt.Errorf("falta una parte requerida del paquete")
	}
	if parte.UncompressedSize64 > maximoParteXLSXDocumental {
		return nil, fmt.Errorf("la parte XLSX supera el límite de validación")
	}
	lector, err := parte.Open()
	if err != nil {
		return nil, err
	}
	defer lector.Close()
	contenido, err := io.ReadAll(io.LimitReader(lector, maximoParteXLSXDocumental+1))
	if err != nil || len(contenido) > maximoParteXLSXDocumental {
		return nil, fmt.Errorf("no se pudo leer la parte XLSX")
	}
	return contenido, nil
}

func tieneTipoContenidoLibro(contenido []byte) bool {
	var documento struct {
		XMLName   xml.Name `xml:"Types"`
		Overrides []struct {
			PartName    string `xml:"PartName,attr"`
			ContentType string `xml:"ContentType,attr"`
		} `xml:"Override"`
	}
	if xml.Unmarshal(contenido, &documento) != nil || documento.XMLName.Local != "Types" {
		return false
	}
	for _, override := range documento.Overrides {
		if override.PartName == "/xl/workbook.xml" &&
			override.ContentType == "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml" {
			return true
		}
	}
	return false
}

func tieneHojaLibro(contenido []byte) bool {
	decodificador := xml.NewDecoder(bytes.NewReader(contenido))
	cantidadHojas := 0
	var pila []string
	for {
		token, err := decodificador.Token()
		if err == io.EOF {
			return len(pila) == 0 && cantidadHojas > 0
		}
		if err != nil {
			return false
		}
		switch elemento := token.(type) {
		case xml.StartElement:
			if len(pila) == 0 && elemento.Name.Local != "workbook" {
				return false
			}
			if len(pila) == 2 && pila[0] == "workbook" &&
				pila[1] == "sheets" && elemento.Name.Local == "sheet" {
				cantidadHojas++
			}
			pila = append(pila, elemento.Name.Local)
		case xml.EndElement:
			if len(pila) == 0 || pila[len(pila)-1] != elemento.Name.Local {
				return false
			}
			pila = pila[:len(pila)-1]
		}
	}
}

func tieneRaizXML(contenido []byte, raiz string) bool {
	decodificador := xml.NewDecoder(bytes.NewReader(contenido))
	encontroRaiz := false
	for {
		token, err := decodificador.Token()
		if err == io.EOF {
			return encontroRaiz
		}
		if err != nil {
			return false
		}
		elemento, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if !encontroRaiz {
			encontroRaiz = elemento.Name.Local == raiz
			if !encontroRaiz {
				return false
			}
		}
	}
}

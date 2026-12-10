package services

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	beego "github.com/beego/beego/v2/server/web"
)

const (
	tipoDocumentoAnexoSolicitud = 208
	maximoBytesAnexoSolicitud   = 5 * 1024 * 1024
	minimoBase64Gestor          = 1_000
)

var (
	numeroSolicitudPermitido  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
	operacionUUIDPermitida    = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	extensionesAnexoSolicitud = map[string]bool{
		".xlsx": true,
		".html": true,
		".png":  true,
		".jpg":  true,
		".pdf":  true,
	}
)

type ErrorDocumentoSolicitud struct {
	StatusCode  int
	Message     string
	OperacionID string
	Reconciliar bool
}

type errorHTTPGestor struct {
	StatusCode int
}

func (e *errorHTTPGestor) Error() string {
	return fmt.Sprintf("el gestor documental respondió HTTP %d", e.StatusCode)
}

func (e *ErrorDocumentoSolicitud) Error() string {
	return e.Message
}

type EntradaDocumentoSolicitud struct {
	Nombre      string `json:"Nombre"`
	MimeType    string `json:"MimeType"`
	File        string `json:"File"`
	OperacionID string `json:"OperacionId"`
	Reconciliar bool   `json:"Reconciliar"`
}

type DocumentoSolicitud struct {
	ID            int    `json:"Id"`
	Nombre        string `json:"Nombre"`
	TamanoBytes   int64  `json:"TamanoBytes,omitempty"`
	FechaCreacion string `json:"FechaCreacion,omitempty"`
	OperacionID   string `json:"OperacionId,omitempty"`
}

type DescargaDocumentoSolicitud struct {
	Nombre   string `json:"Nombre"`
	MimeType string `json:"MimeType"`
	File     string `json:"File"`
}

type respuestaCRUD struct {
	Data json.RawMessage `json:"Data"`
}

type solicitudHistorica struct {
	NumeroSolicitud          string `json:"NumeroSolicitud"`
	RegistroActual           bool   `json:"RegistroActual"`
	Activo                   bool   `json:"Activo"`
	MstSolicitudCotizacionId struct {
		ID int `json:"Id"`
	} `json:"MstSolicitudCotizacionId"`
}

type documentoCRUD struct {
	ID            int    `json:"Id"`
	Enlace        string `json:"Enlace"`
	TipoDocumento int    `json:"TipoDocumentoId"`
	Activo        bool   `json:"Activo"`
	FechaCreacion string `json:"FechaCreacion"`
}

type relacionDocumentoCRUD struct {
	ID                       int  `json:"Id"`
	Activo                   bool `json:"Activo"`
	MstSolicitudCotizacionId struct {
		ID int `json:"Id"`
	} `json:"MstSolicitudCotizacionId"`
	DocumentoId struct {
		ID int `json:"Id"`
	} `json:"DocumentoId"`
}

type DocumentosSolicitudService struct {
	HTTPClient *http.Client
}

var bloqueosOperaciones = struct {
	sync.Mutex
	entradas map[string]*entradaBloqueoOperacion
}{entradas: make(map[string]*entradaBloqueoOperacion)}

type entradaBloqueoOperacion struct {
	mutex       sync.Mutex
	referencias int
}

func (s DocumentosSolicitudService) Cargar(ctx context.Context, numero string, entrada EntradaDocumentoSolicitud) (DocumentoSolicitud, error) {
	var resultado DocumentoSolicitud
	numero, err := validarNumeroSolicitud(numero)
	if err != nil {
		return resultado, err
	}
	operacionID := strings.TrimSpace(entrada.OperacionID)
	if !operacionUUIDPermitida.MatchString(operacionID) {
		return resultado, errorDocumento(http.StatusBadRequest, "El identificador de operación no es válido", "", false)
	}

	requestID, err := resolverSolicitudID(ctx, numero)
	if err != nil {
		return resultado, err
	}

	var contenido []byte
	if entrada.File != "" {
		contenido, err = base64.StdEncoding.DecodeString(entrada.File)
		if err != nil {
			return resultado, errorDocumento(http.StatusBadRequest, "El archivo no contiene Base64 válido", operacionID, false)
		}
		if err := validarArchivoAnexo(entrada.Nombre, contenido); err != nil {
			return resultado, errorDocumento(http.StatusBadRequest, err.Error(), operacionID, false)
		}
	} else if !entrada.Reconciliar {
		return resultado, errorDocumento(http.StatusBadRequest, "El archivo es obligatorio", operacionID, false)
	}

	desbloquear := bloquearOperacion(numero + ":" + operacionID)
	defer desbloquear()

	uid, encontrado, err := s.buscarUID(ctx, numero, operacionID)
	if err != nil {
		var serviceError *ErrorDocumentoSolicitud
		if errors.As(err, &serviceError) {
			return resultado, serviceError
		}
		return resultado, errorDocumento(http.StatusBadGateway, "No fue posible verificar el estado del archivo en el gestor documental", operacionID, false)
	}
	if !encontrado {
		if entrada.Reconciliar {
			return resultado, errorDocumento(http.StatusConflict, "No se encontró una carga previa para conciliar; no se inició otra carga", operacionID, true)
		}
		uid, err = s.subirAlGestor(ctx, numero, operacionID, entrada, contenido)
		if err != nil {
			var serviceError *ErrorDocumentoSolicitud
			if errors.As(err, &serviceError) && !serviceError.Reconciliar {
				return resultado, serviceError
			}
			// Una respuesta perdida puede ocultar un archivo ya almacenado. Solo
			// continuamos si la consulta por el mismo identificador lo recupera.
			recuperado, existe, buscarErr := s.buscarUID(ctx, numero, operacionID)
			if buscarErr == nil && existe {
				uid = recuperado
			} else {
				return resultado, errorDocumento(http.StatusBadGateway, "No fue posible confirmar la carga. Reintente conciliando esta misma operación", operacionID, true)
			}
		}
	}

	query := url.Values{"query": {fmt.Sprintf("Enlace:%s,TipoDocumentoId:%d,Activo:true", uid, tipoDocumentoAnexoSolicitud)}}
	raw := respuestaCRUD{}
	ok, _, crudErr := GetAllCotizaciones(ctx, "documento", query, &raw)
	var documentos []documentoCRUD
	if crudErr != nil || !ok || json.Unmarshal(raw.Data, &documentos) != nil {
		return resultado, errorDocumento(http.StatusBadGateway, "El archivo se recibió, pero no fue posible consultar su registro documental", operacionID, true)
	}
	if len(documentos) > 1 {
		return resultado, errorDocumento(http.StatusConflict, "Hay registros documentales duplicados para esta carga", operacionID, true)
	}
	if len(documentos) == 1 {
		resultado = resumenDocumento(documentos[0], entrada.Nombre)
	} else {
		payload := map[string]any{
			"TipoDocumentoId": tipoDocumentoAnexoSolicitud,
			"Enlace":          uid,
			"Activo":          true,
		}
		var creado respuestaCRUD
		ok, _, crudErr = PostCotizaciones(ctx, "documento", payload, &creado)
		var doc documentoCRUD
		if crudErr != nil || !ok || json.Unmarshal(creado.Data, &doc) != nil || doc.ID <= 0 {
			return resultado, errorDocumento(http.StatusBadGateway, "El archivo se recibió, pero no fue posible crear su registro documental", operacionID, true)
		}
		resultado = resumenDocumento(doc, entrada.Nombre)
	}

	_, encontrada, err := buscarRelacionDocumento(ctx, requestID, resultado.ID)
	if err != nil {
		return resultado, errorDocumento(http.StatusBadGateway, "El archivo se registró, pero no fue posible verificar su asociación con la solicitud", operacionID, true)
	}
	if !encontrada {
		payload := map[string]any{
			"MstSolicitudCotizacionId": map[string]int{"Id": requestID},
			"DocumentoId":              map[string]int{"Id": resultado.ID},
			"Activo":                   true,
		}
		var creada respuestaCRUD
		ok, _, crudErr = PostCotizaciones(ctx, "rel_mst_solicitud_cotizacion_documento", payload, &creada)
		var rel relacionDocumentoCRUD
		if crudErr != nil || !ok || json.Unmarshal(creada.Data, &rel) != nil || rel.ID <= 0 {
			return resultado, errorDocumento(http.StatusBadGateway, "El archivo se registró, pero no fue posible asociarlo con la solicitud", operacionID, true)
		}
	}

	resultado.OperacionID = operacionID
	resultado.TamanoBytes = int64(len(contenido))
	return resultado, nil
}

func (s DocumentosSolicitudService) Listar(ctx context.Context, numero string) ([]DocumentoSolicitud, error) {
	requestID, err := resolverSolicitudID(ctx, numero)
	if err != nil {
		return nil, err
	}
	relaciones, err := listarRelacionesDocumento(ctx, requestID)
	if err != nil {
		return nil, errorDocumento(http.StatusBadGateway, "No fue posible consultar los anexos de la solicitud", "", false)
	}

	resultados := make([]DocumentoSolicitud, 0, len(relaciones))
	for _, rel := range relaciones {
		var raw respuestaCRUD
		ok, _, crudErr := GetOneCotizaciones(ctx, "documento/"+strconv.Itoa(rel.DocumentoId.ID), &raw)
		var doc documentoCRUD
		if crudErr != nil || !ok || json.Unmarshal(raw.Data, &doc) != nil {
			return nil, errorDocumento(http.StatusBadGateway, "No fue posible consultar un registro documental asociado", "", false)
		}
		if doc.Activo && doc.TipoDocumento == tipoDocumentoAnexoSolicitud {
			resultados = append(resultados, resumenDocumento(doc, ""))
		}
	}
	return resultados, nil
}

func (s DocumentosSolicitudService) Descargar(ctx context.Context, numero string, documentoID int) (DescargaDocumentoSolicitud, error) {
	var descarga DescargaDocumentoSolicitud
	if documentoID <= 0 {
		return descarga, errorDocumento(http.StatusBadRequest, "El identificador documental no es válido", "", false)
	}
	requestID, err := resolverSolicitudID(ctx, numero)
	if err != nil {
		return descarga, err
	}
	relacion, encontrada, err := buscarRelacionDocumento(ctx, requestID, documentoID)
	if err != nil {
		return descarga, errorDocumento(http.StatusBadGateway, "No fue posible verificar la asociación del anexo", "", false)
	}
	if !encontrada || !relacion.Activo {
		return descarga, errorDocumento(http.StatusNotFound, "El anexo no está asociado a esta solicitud", "", false)
	}

	var raw respuestaCRUD
	ok, _, crudErr := GetOneCotizaciones(ctx, "documento/"+strconv.Itoa(documentoID), &raw)
	var doc documentoCRUD
	if crudErr != nil || !ok || json.Unmarshal(raw.Data, &doc) != nil || !doc.Activo || doc.TipoDocumento != tipoDocumentoAnexoSolicitud {
		return descarga, errorDocumento(http.StatusNotFound, "No se encontró el anexo solicitado", "", false)
	}
	if strings.TrimSpace(doc.Enlace) == "" {
		return descarga, errorDocumento(http.StatusBadGateway, "El registro documental no tiene un enlace válido", "", false)
	}
	return s.descargarDelGestor(ctx, doc.Enlace)
}

func (s DocumentosSolicitudService) Eliminar(ctx context.Context, numero string, documentoID int) error {
	if documentoID <= 0 {
		return errorDocumento(http.StatusBadRequest, "El identificador documental no es válido", "", false)
	}
	requestID, err := resolverSolicitudID(ctx, numero)
	if err != nil {
		return err
	}
	relacion, encontrada, err := buscarRelacionDocumento(ctx, requestID, documentoID)
	if err != nil {
		return errorDocumento(http.StatusBadGateway, "No fue posible verificar la asociación del anexo", "", false)
	}
	if !encontrada {
		return nil
	}
	if !relacion.Activo {
		return nil
	}

	var respuesta respuestaCRUD
	ok, _, crudErr := PutCotizaciones(ctx, "rel_mst_solicitud_cotizacion_documento/"+strconv.Itoa(relacion.ID), map[string]any{"Activo": false}, &respuesta)
	if crudErr != nil || !ok {
		return errorDocumento(http.StatusBadGateway, "No fue posible retirar la asociación del anexo", "", false)
	}
	return nil
}

func bloquearOperacion(clave string) func() {
	bloqueosOperaciones.Lock()
	entrada := bloqueosOperaciones.entradas[clave]
	if entrada == nil {
		entrada = &entradaBloqueoOperacion{}
		bloqueosOperaciones.entradas[clave] = entrada
	}
	entrada.referencias++
	bloqueosOperaciones.Unlock()

	entrada.mutex.Lock()
	return func() {
		entrada.mutex.Unlock()
		bloqueosOperaciones.Lock()
		entrada.referencias--
		if entrada.referencias == 0 {
			delete(bloqueosOperaciones.entradas, clave)
		}
		bloqueosOperaciones.Unlock()
	}
}

func resolverSolicitudID(ctx context.Context, numero string) (int, error) {
	numero, err := validarNumeroSolicitud(numero)
	if err != nil {
		return 0, err
	}
	query := url.Values{"query": {fmt.Sprintf("NumeroSolicitud:%s,RegistroActual:true,Activo:true", numero)}}
	var raw respuestaCRUD
	ok, _, crudErr := GetAllCotizaciones(ctx, "hist_mst_solicitud_cotizacion", query, &raw)
	if crudErr != nil || !ok {
		return 0, errorDocumento(http.StatusBadGateway, "No fue posible resolver la solicitud en el sistema", "", false)
	}
	var historial []solicitudHistorica
	if err := json.Unmarshal(raw.Data, &historial); err != nil {
		return 0, errorDocumento(http.StatusBadGateway, "La respuesta del sistema no contiene una solicitud válida", "", false)
	}
	switch len(historial) {
	case 0:
		return 0, errorDocumento(http.StatusNotFound, "No existe una solicitud activa con ese número", "", false)
	case 1:
		if historial[0].MstSolicitudCotizacionId.ID <= 0 {
			return 0, errorDocumento(http.StatusBadGateway, "La solicitud no tiene una relación válida", "", false)
		}
		return historial[0].MstSolicitudCotizacionId.ID, nil
	default:
		return 0, errorDocumento(http.StatusConflict, "El número de solicitud tiene más de un registro vigente", "", false)
	}
}

func buscarRelacionDocumento(ctx context.Context, requestID, documentoID int) (relacionDocumentoCRUD, bool, error) {
	var resultado relacionDocumentoCRUD
	query := url.Values{"query": {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,DocumentoId.Id:%d,Activo:true", requestID, documentoID)}}
	var raw respuestaCRUD
	ok, _, err := GetAllCotizaciones(ctx, "rel_mst_solicitud_cotizacion_documento", query, &raw)
	if err != nil || !ok {
		return resultado, false, errors.New("no fue posible consultar la asociación")
	}
	var relaciones []relacionDocumentoCRUD
	if err := json.Unmarshal(raw.Data, &relaciones); err != nil {
		return resultado, false, err
	}
	if len(relaciones) > 1 {
		return resultado, false, errorDocumento(http.StatusConflict, "El anexo tiene asociaciones duplicadas", "", false)
	}
	if len(relaciones) == 0 {
		return resultado, false, nil
	}
	return relaciones[0], true, nil
}

func listarRelacionesDocumento(ctx context.Context, requestID int) ([]relacionDocumentoCRUD, error) {
	query := url.Values{"query": {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", requestID)}}
	var raw respuestaCRUD
	ok, _, err := GetAllCotizaciones(ctx, "rel_mst_solicitud_cotizacion_documento", query, &raw)
	if err != nil || !ok {
		return nil, errors.New("no fue posible consultar las asociaciones")
	}
	var relaciones []relacionDocumentoCRUD
	if err := json.Unmarshal(raw.Data, &relaciones); err != nil {
		return nil, err
	}
	return relaciones, nil
}

func validarNumeroSolicitud(numero string) (string, error) {
	numero = strings.TrimSpace(numero)
	if !numeroSolicitudPermitido.MatchString(numero) {
		return "", errorDocumento(http.StatusBadRequest, "El número de solicitud no es válido", "", false)
	}
	return numero, nil
}

func validarArchivoAnexo(nombre string, contenido []byte) error {
	nombre = nombreSeguro(nombre)
	if nombre == "" || len(nombre) > 255 {
		return errors.New("El nombre del archivo no es válido")
	}
	extension := strings.ToLower(path.Ext(nombre))
	if !extensionesAnexoSolicitud[extension] {
		return errors.New("El formato del archivo no está permitido")
	}
	if len(contenido) == 0 || len(contenido) > maximoBytesAnexoSolicitud {
		return errors.New("El archivo debe tener contenido y no superar 5 MiB")
	}
	if base64.StdEncoding.EncodedLen(len(contenido)) < minimoBase64Gestor {
		return errors.New("El Gestor Documental no acepta archivos cuyo contenido Base64 tenga menos de 1.000 caracteres")
	}
	switch extension {
	case ".pdf":
		if len(contenido) < 5 || !bytes.HasPrefix(contenido, []byte("%PDF-")) {
			return errors.New("El contenido no corresponde a un PDF válido")
		}
	case ".png":
		if !bytes.HasPrefix(contenido, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
			return errors.New("El contenido no corresponde a una imagen PNG válida")
		}
	case ".jpg":
		if len(contenido) < 3 || contenido[0] != 0xff || contenido[1] != 0xd8 || contenido[2] != 0xff {
			return errors.New("El contenido no corresponde a una imagen JPG válida")
		}
	case ".xlsx":
		if len(contenido) < 4 || !bytes.Equal(contenido[:4], []byte{'P', 'K', 0x03, 0x04}) {
			return errors.New("El contenido no corresponde a un archivo XLSX válido")
		}
		archivoZip, err := zip.NewReader(bytes.NewReader(contenido), int64(len(contenido)))
		if err != nil {
			return errors.New("El contenido no corresponde a un archivo XLSX válido")
		}
		elementos := make(map[string]bool, len(archivoZip.File))
		for _, elemento := range archivoZip.File {
			elementos[elemento.Name] = true
		}
		if !elementos["[Content_Types].xml"] || !elementos["xl/workbook.xml"] {
			return errors.New("El archivo ZIP no contiene una estructura XLSX válida")
		}
	case ".html":
		if !utf8.Valid(contenido) || bytes.IndexByte(contenido, 0) >= 0 {
			return errors.New("El contenido del archivo HTML no es texto UTF-8 válido")
		}
	}
	return nil
}

func (s DocumentosSolicitudService) buscarUID(ctx context.Context, numero, operacionID string) (string, bool, error) {
	query := url.Values{
		"query": {fmt.Sprintf("Metadatos__icontains:%s,Metadatos__icontains:%s", operacionID, numero)},
		"limit": {"2"},
	}
	var respuesta json.RawMessage
	status, err := s.solicitudGestor(ctx, http.MethodGet, "document", query, nil, &respuesta)
	if status == http.StatusNotFound {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var cuerpo any
	if len(respuesta) > 0 {
		if err := json.Unmarshal(respuesta, &cuerpo); err != nil {
			return "", false, err
		}
	}
	if respuestaGestorParcial(status, cuerpo) {
		return "", false, errorDocumento(http.StatusBadGateway, "La conciliación encontró una referencia documental cuyo contenido físico no pudo verificarse", operacionID, true)
	}
	uidEncontrados := buscarUIDsEnRespuesta(cuerpo)
	if len(uidEncontrados) > 1 {
		return "", false, errorDocumento(http.StatusConflict, "Se encontraron varias cargas para el mismo identificador de operación", operacionID, true)
	}
	if len(uidEncontrados) == 0 {
		return "", false, nil
	}
	return uidEncontrados[0], true, nil
}

func (s DocumentosSolicitudService) subirAlGestor(ctx context.Context, numero, operacionID string, entrada EntradaDocumentoSolicitud, contenido []byte) (string, error) {
	metadata, err := json.Marshal(map[string]string{
		"dato_a": "cotizaciones-operacion-" + operacionID,
		"dato_b": "numero-solicitud-" + numero,
		"dato_n": "tamano-bytes-" + strconv.Itoa(len(contenido)),
	})
	if err != nil {
		return "", err
	}
	payload := []map[string]any{{
		"IdTipoDocumento": tipoDocumentoAnexoSolicitud,
		"nombre":          nombreSeguro(entrada.Nombre),
		"descripcion":     "Anexo informativo de solicitud de cotización",
		"metadatos":       string(metadata),
		"file":            base64.StdEncoding.EncodeToString(contenido),
	}}
	var respuesta json.RawMessage
	status, err := s.solicitudGestor(ctx, http.MethodPost, "document/uploadAnyFormat", nil, payload, &respuesta)
	if err != nil {
		if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
			return "", errorDocumento(http.StatusBadGateway, "El gestor documental rechazó el archivo antes de confirmar su almacenamiento; verifique el formato y el contenido", operacionID, false)
		}
		return "", err
	}
	var data any
	if json.Unmarshal(respuesta, &data) != nil {
		return "", errors.New("respuesta no válida del gestor")
	}
	if respuestaGestorParcial(status, data) {
		return "", errorDocumento(http.StatusBadGateway, "El gestor documental devolvió una respuesta parcial; se requiere conciliar la operación antes de registrar el documento", operacionID, true)
	}
	uid := buscarUIDEnRespuesta(data)
	if uid == "" {
		return "", errors.New("el gestor no devolvió un identificador documental")
	}
	return uid, nil
}

func (s DocumentosSolicitudService) descargarDelGestor(ctx context.Context, uid string) (DescargaDocumentoSolicitud, error) {
	var resultado DescargaDocumentoSolicitud
	var raw json.RawMessage
	status, err := s.solicitudGestor(ctx, http.MethodGet, "document/"+url.PathEscape(uid), nil, nil, &raw)
	if err != nil {
		if status == http.StatusNotFound {
			return resultado, errorDocumento(http.StatusNotFound, "El archivo físico no se encontró en el gestor documental", "", false)
		}
		return resultado, errorDocumento(http.StatusBadGateway, "No fue posible recuperar el archivo del gestor documental", "", false)
	}
	var data any
	if json.Unmarshal(raw, &data) != nil {
		return resultado, errorDocumento(http.StatusBadGateway, "El gestor documental devolvió una respuesta no válida", "", false)
	}
	resultado.File = buscarCadenaEnRespuesta(data, "file")
	if resultado.File == "" {
		return resultado, errorDocumento(http.StatusBadGateway, "El gestor documental no devolvió el contenido del archivo", "", false)
	}
	if _, err := base64.StdEncoding.DecodeString(resultado.File); err != nil {
		return resultado, errorDocumento(http.StatusBadGateway, "El gestor documental devolvió contenido no válido", "", false)
	}
	resultado.Nombre = nombreSeguro(buscarCadenaEnRespuesta(data, "dc:title"))
	if resultado.Nombre == "" {
		resultado.Nombre = "anexo"
	}
	resultado.MimeType = buscarCadenaEnRespuesta(data, "mime-type")
	if resultado.MimeType == "" {
		resultado.MimeType = "application/octet-stream"
	}
	return resultado, nil
}

func (s DocumentosSolicitudService) solicitudGestor(ctx context.Context, metodo, endpoint string, query url.Values, payload any, target any) (int, error) {
	base, _ := beego.AppConfig.String("GestorDocumentalHost")
	baseURL, err := url.Parse(strings.TrimRight(strings.TrimSpace(base), "/") + "/" + strings.TrimLeft(endpoint, "/"))
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" {
		return http.StatusInternalServerError, errors.New("el gestor documental no está configurado")
	}
	if query != nil {
		baseURL.RawQuery = query.Encode()
	}
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return http.StatusInternalServerError, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, metodo, baseURL.String(), body)
	if err != nil {
		return http.StatusInternalServerError, err
	}
	authorization, _ := ctx.Value("Authorization").(string)
	if strings.TrimSpace(authorization) == "" {
		return http.StatusUnauthorized, errors.New("falta el token de autorización")
	}
	request.Header.Set("Authorization", authorization)
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	client := s.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return http.StatusBadGateway, err
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return response.StatusCode, err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return response.StatusCode, fmt.Errorf("el gestor documental respondió HTTP %d", response.StatusCode)
	}
	if target != nil && len(responseBody) > 0 {
		if err := json.Unmarshal(responseBody, target); err != nil {
			return response.StatusCode, err
		}
	}
	if response.StatusCode == http.StatusOK {
		var generic map[string]any
		if json.Unmarshal(responseBody, &generic) == nil {
			if statusValue, ok := generic["Status"].(string); ok && statusValue != "" && statusValue != "200" {
				code := codigoRespuestaGestor(generic)
				if code != 0 {
					return code, &errorHTTPGestor{StatusCode: code}
				}
				return response.StatusCode, fmt.Errorf("el gestor documental informó estado %s", statusValue)
			}
			if statusValue, ok := generic["Status"].(float64); ok && statusValue != 200 {
				code := codigoRespuestaGestor(generic)
				if code == 0 {
					code = int(statusValue)
				}
				return code, &errorHTTPGestor{StatusCode: code}
			}
			if code := codigoRespuestaGestor(generic); code >= http.StatusBadRequest {
				return code, &errorHTTPGestor{StatusCode: code}
			}
		}
	}
	return response.StatusCode, nil
}

func codigoRespuestaGestor(body map[string]any) int {
	switch value := body["Code"].(type) {
	case string:
		code, _ := strconv.Atoi(value)
		return code
	case float64:
		return int(value)
	default:
		return 0
	}
}

func respuestaGestorParcial(status int, body any) bool {
	if status == http.StatusPartialContent {
		return true
	}
	switch respuesta := body.(type) {
	case map[string]any:
		for key, value := range respuesta {
			switch strings.ToLower(key) {
			case "code":
				if codigoRespuestaGestor(map[string]any{"Code": value}) == http.StatusPartialContent {
					return true
				}
			case "status":
				switch estado := value.(type) {
				case string:
					estado = strings.TrimSpace(estado)
					if estado == strconv.Itoa(http.StatusPartialContent) ||
						strings.Contains(strings.ToLower(estado), "partially successful") {
						return true
					}
				case float64:
					if int(estado) == http.StatusPartialContent {
						return true
					}
				}
			}
			if respuestaGestorParcial(http.StatusOK, value) {
				return true
			}
		}
	case []any:
		for _, elemento := range respuesta {
			if respuestaGestorParcial(http.StatusOK, elemento) {
				return true
			}
		}
	}
	return false
}

func buscarUIDEnRespuesta(value any) string {
	uids := buscarUIDsEnRespuesta(value)
	if len(uids) == 0 {
		return ""
	}
	return uids[0]
}

func buscarUIDsEnRespuesta(value any) []string {
	switch typed := value.(type) {
	case map[string]any:
		var encontrados []string
		for _, key := range []string{"Enlace", "uid", "UID"} {
			if candidate, ok := typed[key].(string); ok && strings.TrimSpace(candidate) != "" {
				encontrados = append(encontrados, strings.TrimSpace(candidate))
				break
			}
		}
		for _, key := range []string{"Data", "data", "res", "Res", "Body"} {
			if nested, ok := typed[key]; ok {
				encontrados = append(encontrados, buscarUIDsEnRespuesta(nested)...)
			}
		}
		return encontrados
	case []any:
		var encontrados []string
		for _, item := range typed {
			encontrados = append(encontrados, buscarUIDsEnRespuesta(item)...)
		}
		return encontrados
	}
	return nil
}

func buscarCadenaEnRespuesta(value any, buscado string) string {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if strings.EqualFold(key, buscado) {
				if candidate, ok := item.(string); ok {
					return candidate
				}
			}
		}
		for _, item := range typed {
			if result := buscarCadenaEnRespuesta(item, buscado); result != "" {
				return result
			}
		}
	case []any:
		for _, item := range typed {
			if result := buscarCadenaEnRespuesta(item, buscado); result != "" {
				return result
			}
		}
	}
	return ""
}

func resumenDocumento(doc documentoCRUD, nombre string) DocumentoSolicitud {
	if strings.TrimSpace(nombre) == "" {
		nombre = fmt.Sprintf("Anexo %d", doc.ID)
	}
	return DocumentoSolicitud{
		ID:            doc.ID,
		Nombre:        nombreSeguro(nombre),
		FechaCreacion: doc.FechaCreacion,
	}
}

func nombreSeguro(nombre string) string {
	nombre = strings.ReplaceAll(strings.TrimSpace(nombre), `\`, "/")
	nombre = path.Base(nombre)
	if nombre == "." || nombre == "/" {
		return ""
	}
	return nombre
}

func errorDocumento(status int, mensaje, operacionID string, reconciliar bool) *ErrorDocumentoSolicitud {
	return &ErrorDocumentoSolicitud{
		StatusCode:  status,
		Message:     mensaje,
		OperacionID: operacionID,
		Reconciliar: reconciliar,
	}
}

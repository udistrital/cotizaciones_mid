package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

// servicioDocumentoFalso reemplaza al service real y registra cómo lo llamaron.
type servicioDocumentoFalso struct {
	documento   models.DocumentoRequerido
	documentos  []models.DocumentoRequerido
	err         error
	llamado     bool
	metodo      string
	solicitudID int
	documentoID int
	entrada     models.DocumentoRequeridoEntrada
}

func (f *servicioDocumentoFalso) Registrar(
	_ context.Context,
	solicitudID int,
	entrada models.DocumentoRequeridoEntrada,
) (models.DocumentoRequerido, error) {
	f.llamado = true
	f.metodo = "Registrar"
	f.solicitudID = solicitudID
	f.entrada = entrada
	return f.documento, f.err
}

func (f *servicioDocumentoFalso) Actualizar(
	_ context.Context,
	solicitudID int,
	documentoID int,
	entrada models.DocumentoRequeridoEntrada,
) (models.DocumentoRequerido, error) {
	f.llamado = true
	f.metodo = "Actualizar"
	f.solicitudID = solicitudID
	f.documentoID = documentoID
	f.entrada = entrada
	return f.documento, f.err
}

func (f *servicioDocumentoFalso) Eliminar(
	_ context.Context,
	solicitudID int,
	documentoID int,
) (models.DocumentoRequerido, error) {
	f.llamado = true
	f.metodo = "Eliminar"
	f.solicitudID = solicitudID
	f.documentoID = documentoID
	return f.documento, f.err
}

func (f *servicioDocumentoFalso) ListarActivos(
	_ context.Context,
	solicitudID int,
) ([]models.DocumentoRequerido, error) {
	f.llamado = true
	f.metodo = "ListarActivos"
	f.solicitudID = solicitudID
	return f.documentos, f.err
}

// ejecutar arma un DocumentoRequeridoController con los parámetros de ruta,
// el cuerpo y el Content-Type dados, ejecuta la acción indicada ("Post" o
// "Put") y devuelve la respuesta grabada.
func ejecutar(
	t *testing.T,
	servicio DocumentoRequeridoServicio,
	accion string,
	params map[string]string,
	cuerpo, contentType string,
) *httptest.ResponseRecorder {
	t.Helper()
	anterior := documentoRequeridoServicio
	ConfigurarDocumentoRequeridoService(servicio)
	t.Cleanup(func() { ConfigurarDocumentoRequeridoService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(strings.ToUpper(accion), "/v1/solicitud/x/documento_requerido", strings.NewReader(cuerpo))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	for clave, valor := range params {
		ctx.Input.SetParam(clave, valor)
	}
	ctx.Input.RequestBody = []byte(cuerpo)

	c := &DocumentoRequeridoController{}
	c.Init(ctx, "DocumentoRequeridoController", accion, c)
	switch accion {
	case "Post":
		c.Post()
	case "Put":
		c.Put()
	case "Delete":
		c.Delete()
	case "GetAll":
		c.GetAll()
	default:
		t.Fatalf("acción no soportada: %s", accion)
	}
	return rec
}

// ejecutarPost ejecuta Post con la solicitud :idSolicitud dada.
func ejecutarPost(t *testing.T, servicio DocumentoRequeridoServicio, id, cuerpo, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	return ejecutar(t, servicio, "Post", map[string]string{":idSolicitud": id}, cuerpo, contentType)
}

// ejecutarPut ejecuta Put con la solicitud :idSolicitud y el documento :idDocumento dados.
func ejecutarPut(t *testing.T, servicio DocumentoRequeridoServicio, id, documentoID, cuerpo, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	return ejecutar(t, servicio, "Put", map[string]string{":idSolicitud": id, ":idDocumento": documentoID}, cuerpo, contentType)
}

func leerRespuesta(t *testing.T, rec *httptest.ResponseRecorder) utils.APIResponse {
	t.Helper()
	var resp utils.APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("respuesta no es JSON válido: %v\n%s", err, rec.Body.String())
	}
	return resp
}

const cuerpoValido = `{"TipoDocumentoId":3,"Descripcion":"RUT actualizado","Obligatorio":true}`

func TestPostDocumentoRequeridoExitoso(t *testing.T) {
	servicio := &servicioDocumentoFalso{documento: models.DocumentoRequerido{
		Id: 31, SolicitudCotizacionId: 9428, TipoDocumentoId: 3,
		Descripcion: "RUT actualizado", Obligatorio: true, Activo: true,
	}}

	rec := ejecutarPost(t, servicio, "9428", cuerpoValido, "application/json")

	if rec.Code != http.StatusCreated {
		t.Fatalf("código = %d, se esperaba 201\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuesta(t, rec)
	if !resp.Success || resp.Status != "201" || resp.Message != "Documento requerido registrado" {
		t.Fatalf("envelope = %+v", resp)
	}
	data, _ := json.Marshal(resp.Data)
	if !bytes.Contains(data, []byte(`"Id":31`)) || !bytes.Contains(data, []byte(`"SolicitudCotizacionId":9428`)) {
		t.Fatalf("Data = %s", data)
	}
	if servicio.solicitudID != 9428 || servicio.entrada.TipoDocumentoId != 3 ||
		servicio.entrada.Descripcion != "RUT actualizado" ||
		servicio.entrada.Obligatorio == nil || !*servicio.entrada.Obligatorio {
		t.Fatalf("el service recibió solicitud=%d entrada=%+v", servicio.solicitudID, servicio.entrada)
	}
}

func TestPostDocumentoRequeridoPeticionInvalida(t *testing.T) {
	casos := []struct {
		nombre, id, cuerpo, contentType string
	}{
		{"id no numérico", "abc", cuerpoValido, "application/json"},
		{"id cero", "0", cuerpoValido, "application/json"},
		{"id negativo", "-5", cuerpoValido, "application/json"},
		{"JSON inválido", "9428", `{"TipoDocumentoId":`, "application/json"},
		{"tipo como texto", "9428", `{"TipoDocumentoId":"tres","Descripcion":"x","Obligatorio":true}`, "application/json"},
		{"campo del CRUD no permitido", "9428", `{"TipoDocumentoId":3,"Descripcion":"x","Obligatorio":true,"Activo":true}`, "application/json"},
		{"dos objetos", "9428", cuerpoValido + cuerpoValido, "application/json"},
		{"content-type no JSON", "9428", cuerpoValido, "text/plain"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			servicio := &servicioDocumentoFalso{}
			rec := ejecutarPost(t, servicio, c.id, c.cuerpo, c.contentType)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
			}
			if resp := leerRespuesta(t, rec); resp.Success || resp.Status != "400" {
				t.Fatalf("envelope = %+v", resp)
			}
			if servicio.llamado {
				t.Fatal("no se debía llamar al service")
			}
		})
	}
}

func TestPostDocumentoRequeridoTraduceErroresDelService(t *testing.T) {
	casos := []struct {
		nombre  string
		err     error
		status  int
		mensaje string
	}{
		{"validación", &services.DocumentoRequeridoError{StatusCode: 400, Message: "Descripcion es obligatoria"}, 400, "Descripcion es obligatoria"},
		{"solicitud no existe", &services.DocumentoRequeridoError{StatusCode: 404, Message: "La solicitud de cotización no existe"}, 404, "La solicitud de cotización no existe"},
		{"CRUD caído", &services.DocumentoRequeridoError{StatusCode: 502, Message: "No fue posible registrar el documento requerido", Cause: errors.New("dial tcp: connection refused")}, 502, "No fue posible registrar el documento requerido"},
		{"error inesperado", errors.New("algo raro"), 500, "Error interno al procesar el documento requerido"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			rec := ejecutarPost(t, &servicioDocumentoFalso{err: c.err}, "9428", cuerpoValido, "application/json")

			if rec.Code != c.status {
				t.Fatalf("código = %d, se esperaba %d", rec.Code, c.status)
			}
			resp := leerRespuesta(t, rec)
			if resp.Success || resp.Message != c.mensaje || resp.Data != nil {
				t.Fatalf("envelope = %+v", resp)
			}
			// La causa técnica nunca se expone al consumidor.
			if strings.Contains(rec.Body.String(), "dial tcp") {
				t.Fatalf("la respuesta expone la causa técnica: %s", rec.Body.String())
			}
		})
	}
}

func TestPostDocumentoRequeridoSinServiceConfigurado(t *testing.T) {
	rec := ejecutarPost(t, nil, "9428", cuerpoValido, "application/json")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("código = %d, se esperaba 500", rec.Code)
	}
}

func TestPutDocumentoRequeridoExitoso(t *testing.T) {
	servicio := &servicioDocumentoFalso{documento: models.DocumentoRequerido{
		Id: 31, SolicitudCotizacionId: 9428, TipoDocumentoId: 4,
		Descripcion: "RUT con fecha reciente", Obligatorio: false, Activo: true,
	}}
	cuerpo := `{"TipoDocumentoId":4,"Descripcion":"RUT con fecha reciente","Obligatorio":false}`

	rec := ejecutarPut(t, servicio, "9428", "31", cuerpo, "application/json")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuesta(t, rec)
	if !resp.Success || resp.Status != "200" || resp.Message != "Documento requerido actualizado" {
		t.Fatalf("envelope = %+v", resp)
	}
	data, _ := json.Marshal(resp.Data)
	if !bytes.Contains(data, []byte(`"Id":31`)) || !bytes.Contains(data, []byte(`"Obligatorio":false`)) {
		t.Fatalf("Data = %s", data)
	}
	if servicio.metodo != "Actualizar" || servicio.solicitudID != 9428 || servicio.documentoID != 31 ||
		servicio.entrada.TipoDocumentoId != 4 || servicio.entrada.Obligatorio == nil || *servicio.entrada.Obligatorio {
		t.Fatalf("el service recibió metodo=%s solicitud=%d documento=%d entrada=%+v",
			servicio.metodo, servicio.solicitudID, servicio.documentoID, servicio.entrada)
	}
}

func TestPutDocumentoRequeridoPeticionInvalida(t *testing.T) {
	casos := []struct {
		nombre, id, documentoID, cuerpo, contentType, mensaje string
	}{
		{"solicitud no numérica", "abc", "31", cuerpoValido, "application/json",
			"El identificador de la solicitud debe ser un entero positivo"},
		{"documento no numérico", "9428", "abc", cuerpoValido, "application/json",
			"El identificador del documento requerido debe ser un entero positivo"},
		{"documento cero", "9428", "0", cuerpoValido, "application/json",
			"El identificador del documento requerido debe ser un entero positivo"},
		{"JSON inválido", "9428", "31", `{"Descripcion":`, "application/json",
			"La petición no es un JSON válido o contiene campos no permitidos"},
		{"campo del CRUD no permitido", "9428", "31",
			`{"TipoDocumentoId":3,"Descripcion":"x","Obligatorio":true,"SolicitudCotizacionId":{"Id":2}}`, "application/json",
			"La petición no es un JSON válido o contiene campos no permitidos"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			servicio := &servicioDocumentoFalso{}
			rec := ejecutarPut(t, servicio, c.id, c.documentoID, c.cuerpo, c.contentType)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
			}
			if resp := leerRespuesta(t, rec); resp.Message != c.mensaje {
				t.Fatalf("mensaje = %q, se esperaba %q", resp.Message, c.mensaje)
			}
			if servicio.llamado {
				t.Fatal("no se debía llamar al service")
			}
		})
	}
}

func TestPutDocumentoRequeridoTraduceErroresDelService(t *testing.T) {
	casos := []struct {
		nombre string
		err    error
		status int
	}{
		{"documento no existe", &services.DocumentoRequeridoError{StatusCode: 404, Message: "El documento requerido no existe"}, 404},
		{"no está en Borrador", &services.DocumentoRequeridoError{StatusCode: 409, Message: "La solicitud de cotización no está en estado Borrador"}, 409},
		{"CRUD caído", &services.DocumentoRequeridoError{StatusCode: 502, Message: "No fue posible actualizar el documento requerido"}, 502},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			rec := ejecutarPut(t, &servicioDocumentoFalso{err: c.err}, "9428", "31", cuerpoValido, "application/json")
			if rec.Code != c.status {
				t.Fatalf("código = %d, se esperaba %d", rec.Code, c.status)
			}
			if resp := leerRespuesta(t, rec); resp.Success || resp.Status == "" {
				t.Fatalf("envelope = %+v", resp)
			}
		})
	}
}

// ejecutarDelete ejecuta Delete con la solicitud :idSolicitud y el documento :idDocumento dados.
func ejecutarDelete(t *testing.T, servicio DocumentoRequeridoServicio, id, documentoID string) *httptest.ResponseRecorder {
	t.Helper()
	return ejecutar(t, servicio, "Delete", map[string]string{":idSolicitud": id, ":idDocumento": documentoID}, "", "")
}

func TestDeleteDocumentoRequeridoExitoso(t *testing.T) {
	servicio := &servicioDocumentoFalso{documento: models.DocumentoRequerido{
		Id: 31, SolicitudCotizacionId: 9428, TipoDocumentoId: 3,
		Descripcion: "RUT actualizado", Obligatorio: true, Activo: false,
	}}

	rec := ejecutarDelete(t, servicio, "9428", "31")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuesta(t, rec)
	if !resp.Success || resp.Status != "200" || resp.Message != "Documento requerido eliminado" {
		t.Fatalf("envelope = %+v", resp)
	}
	data, _ := json.Marshal(resp.Data)
	if !bytes.Contains(data, []byte(`"Id":31`)) || !bytes.Contains(data, []byte(`"Activo":false`)) {
		t.Fatalf("Data = %s", data)
	}
	if servicio.metodo != "Eliminar" || servicio.solicitudID != 9428 || servicio.documentoID != 31 {
		t.Fatalf("el service recibió metodo=%s solicitud=%d documento=%d",
			servicio.metodo, servicio.solicitudID, servicio.documentoID)
	}
}

func TestDeleteDocumentoRequeridoIdsInvalidos(t *testing.T) {
	casos := []struct{ nombre, id, documentoID, mensaje string }{
		{"solicitud no numérica", "abc", "31", "El identificador de la solicitud debe ser un entero positivo"},
		{"documento no numérico", "9428", "abc", "El identificador del documento requerido debe ser un entero positivo"},
		{"documento negativo", "9428", "-1", "El identificador del documento requerido debe ser un entero positivo"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			servicio := &servicioDocumentoFalso{}
			rec := ejecutarDelete(t, servicio, c.id, c.documentoID)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400", rec.Code)
			}
			if resp := leerRespuesta(t, rec); resp.Message != c.mensaje {
				t.Fatalf("mensaje = %q, se esperaba %q", resp.Message, c.mensaje)
			}
			if servicio.llamado {
				t.Fatal("no se debía llamar al service")
			}
		})
	}
}

func TestDeleteDocumentoRequeridoTraduceErroresDelService(t *testing.T) {
	casos := []struct {
		nombre string
		err    error
		status int
	}{
		{"documento no existe", &services.DocumentoRequeridoError{StatusCode: 404, Message: "El documento requerido no existe"}, 404},
		{"no está en Borrador", &services.DocumentoRequeridoError{StatusCode: 409, Message: "La solicitud de cotización no está en estado Borrador"}, 409},
		{"CRUD caído", &services.DocumentoRequeridoError{StatusCode: 502, Message: "No fue posible eliminar el documento requerido"}, 502},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			rec := ejecutarDelete(t, &servicioDocumentoFalso{err: c.err}, "9428", "31")
			if rec.Code != c.status {
				t.Fatalf("código = %d, se esperaba %d", rec.Code, c.status)
			}
			if resp := leerRespuesta(t, rec); resp.Success {
				t.Fatalf("envelope = %+v", resp)
			}
		})
	}
}

// ejecutarGetAll ejecuta GetAll con la solicitud :idSolicitud dada.
func ejecutarGetAll(t *testing.T, servicio DocumentoRequeridoServicio, id string) *httptest.ResponseRecorder {
	t.Helper()
	return ejecutar(t, servicio, "GetAll", map[string]string{":idSolicitud": id}, "", "")
}

func TestGetAllDocumentosRequeridosExitoso(t *testing.T) {
	servicio := &servicioDocumentoFalso{documentos: []models.DocumentoRequerido{
		{Id: 31, SolicitudCotizacionId: 9428, TipoDocumentoId: 3, Descripcion: "RUT", Obligatorio: true, Activo: true},
		{Id: 32, SolicitudCotizacionId: 9428, TipoDocumentoId: 5, Descripcion: "Experiencia", Obligatorio: false, Activo: true},
	}}

	rec := ejecutarGetAll(t, servicio, "9428")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	resp := leerRespuesta(t, rec)
	if !resp.Success || resp.Status != "200" || resp.Message != "Documentos requeridos consultados" {
		t.Fatalf("envelope = %+v", resp)
	}
	lista, ok := resp.Data.([]any)
	if !ok || len(lista) != 2 {
		t.Fatalf("Data = %#v, se esperaba una lista de 2", resp.Data)
	}
	if servicio.metodo != "ListarActivos" || servicio.solicitudID != 9428 {
		t.Fatalf("el service recibió metodo=%s solicitud=%d", servicio.metodo, servicio.solicitudID)
	}
}

func TestGetAllDocumentosRequeridosListaVaciaEsArreglo(t *testing.T) {
	rec := ejecutarGetAll(t, &servicioDocumentoFalso{documentos: []models.DocumentoRequerido{}}, "9428")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200", rec.Code)
	}
	// El MF recibe [] y no null cuando no hay documentos.
	if !strings.Contains(rec.Body.String(), `"Data": []`) && !strings.Contains(rec.Body.String(), `"Data":[]`) {
		t.Fatalf("se esperaba Data como lista vacía: %s", rec.Body.String())
	}
}

func TestGetAllDocumentosRequeridosIdInvalido(t *testing.T) {
	servicio := &servicioDocumentoFalso{}
	rec := ejecutarGetAll(t, servicio, "abc")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("código = %d, se esperaba 400", rec.Code)
	}
	if servicio.llamado {
		t.Fatal("no se debía llamar al service")
	}
}

func TestGetAllDocumentosRequeridosTraduceErrores(t *testing.T) {
	casos := []struct {
		nombre string
		err    error
		status int
	}{
		{"solicitud no existe", &services.DocumentoRequeridoError{StatusCode: 404, Message: "La solicitud de cotización no existe"}, 404},
		{"CRUD caído", &services.DocumentoRequeridoError{StatusCode: 502, Message: "No fue posible consultar los documentos requeridos"}, 502},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			rec := ejecutarGetAll(t, &servicioDocumentoFalso{err: c.err}, "9428")
			if rec.Code != c.status {
				t.Fatalf("código = %d, se esperaba %d", rec.Code, c.status)
			}
		})
	}
}

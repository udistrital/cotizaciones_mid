package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
)

type servicioDocumentoOfertaProveedorFalso struct {
	listarLlamado    bool
	contenidoLlamado bool
	cargarLlamado    bool
	ids              []int
	entrada          models.DocumentoOfertaProveedorEntrada
	errorCarga       error
}

func (f *servicioDocumentoOfertaProveedorFalso) Listar(
	_ context.Context,
	solicitudID, proveedorID, cotizacionID int,
) ([]models.DocumentoOfertaProveedor, error) {
	f.listarLlamado = true
	f.ids = []int{solicitudID, proveedorID, cotizacionID}
	return []models.DocumentoOfertaProveedor{}, nil
}

func (f *servicioDocumentoOfertaProveedorFalso) Contenido(
	_ context.Context,
	solicitudID, proveedorID, cotizacionID, documentoCotizacionID int,
) (models.ArchivoOfertaProveedor, error) {
	f.contenidoLlamado = true
	f.ids = []int{solicitudID, proveedorID, cotizacionID, documentoCotizacionID}
	return models.ArchivoOfertaProveedor{
		Nombre: "archivo.pdf", MimeType: "application/pdf", File: "ZmlsZQ==",
	}, nil
}

func (f *servicioDocumentoOfertaProveedorFalso) Cargar(
	_ context.Context,
	solicitudID, proveedorID, cotizacionID int,
	entrada models.DocumentoOfertaProveedorEntrada,
) (models.DocumentoOfertaProveedor, error) {
	f.cargarLlamado = true
	f.ids = []int{solicitudID, proveedorID, cotizacionID}
	f.entrada = entrada
	if f.errorCarga != nil {
		return models.DocumentoOfertaProveedor{}, f.errorCarga
	}
	return models.DocumentoOfertaProveedor{
		DocumentoCotizacionId: 88,
		DocumentoId:           70,
		DocumentoRequeridoId:  entrada.DocumentoRequeridoId,
		Nombre:                entrada.Nombre,
	}, nil
}

func ejecutarDocumentoOfertaProveedor(
	t *testing.T,
	servicio DocumentoOfertaProveedorServicio,
	metodo, idSolicitud, idProveedor, idCotizacion, idDocumento string,
) *httptest.ResponseRecorder {
	t.Helper()
	anterior := documentoOfertaProveedorServicio
	ConfigurarDocumentoOfertaProveedorService(servicio)
	t.Cleanup(func() { ConfigurarDocumentoOfertaProveedorService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(metodo, "/v1/solicitud/oferta/documentos", nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", idSolicitud)
	ctx.Input.SetParam(":idProveedor", idProveedor)
	ctx.Input.SetParam(":idCotizacion", idCotizacion)
	ctx.Input.SetParam(":idDocumentoCotizacion", idDocumento)
	controller := &DocumentoOfertaProveedorController{}
	if idDocumento != "" {
		controller.Init(ctx, "DocumentoOfertaProveedorController", "GetContent", controller)
		controller.GetContent()
	} else {
		controller.Init(ctx, "DocumentoOfertaProveedorController", "GetAll", controller)
		controller.GetAll()
	}
	return rec
}

func TestGetAllDocumentosOfertaPasaIDsPersistidosAlServicio(t *testing.T) {
	servicio := &servicioDocumentoOfertaProveedorFalso{}
	rec := ejecutarDocumentoOfertaProveedor(
		t, servicio, http.MethodGet, "35", "3", "77", "")

	if rec.Code != http.StatusOK || !servicio.listarLlamado ||
		len(servicio.ids) != 3 || servicio.ids[0] != 35 ||
		servicio.ids[1] != 3 || servicio.ids[2] != 77 {
		t.Fatalf("código=%d, llamado=%v, ids=%v, cuerpo=%s",
			rec.Code, servicio.listarLlamado, servicio.ids, rec.Body.String())
	}
}

func TestGetContentDocumentoOfertaPasaIDDeAsociacion(t *testing.T) {
	servicio := &servicioDocumentoOfertaProveedorFalso{}
	rec := ejecutarDocumentoOfertaProveedor(
		t, servicio, http.MethodGet, "35", "3", "77", "88")

	if rec.Code != http.StatusOK || !servicio.contenidoLlamado ||
		len(servicio.ids) != 4 || servicio.ids[3] != 88 {
		t.Fatalf("código=%d, llamado=%v, ids=%v, cuerpo=%s",
			rec.Code, servicio.contenidoLlamado, servicio.ids, rec.Body.String())
	}
}

func TestGetDocumentosOfertaRechazaCotizacionIdInvalido(t *testing.T) {
	servicio := &servicioDocumentoOfertaProveedorFalso{}
	rec := ejecutarDocumentoOfertaProveedor(
		t, servicio, http.MethodGet, "35", "3", "0", "")

	if rec.Code != http.StatusBadRequest || servicio.listarLlamado {
		t.Fatalf("código=%d, llamado=%v, cuerpo=%s",
			rec.Code, servicio.listarLlamado, rec.Body.String())
	}
}

func TestPostDocumentosOfertaPasaNombreYIDs(t *testing.T) {
	servicio := &servicioDocumentoOfertaProveedorFalso{}
	anterior := documentoOfertaProveedorServicio
	ConfigurarDocumentoOfertaProveedorService(servicio)
	t.Cleanup(func() { ConfigurarDocumentoOfertaProveedorService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost,
		"/v1/solicitud/oferta/documentos/35/3/77",
		strings.NewReader(`{"DocumentoRequeridoId":5,"Nombre":"Certificado_Experiencia_2026.pdf","MimeType":"application/pdf","File":"dGVzdA=="}`))
	req.Header.Set("Content-Type", "application/json")
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", "35")
	ctx.Input.SetParam(":idProveedor", "3")
	ctx.Input.SetParam(":idCotizacion", "77")
	controller := &DocumentoOfertaProveedorController{}
	controller.Init(ctx, "DocumentoOfertaProveedorController", "Post", controller)
	controller.Post()

	if rec.Code != http.StatusCreated || !servicio.cargarLlamado ||
		len(servicio.ids) != 3 || servicio.ids[0] != 35 ||
		servicio.ids[1] != 3 || servicio.ids[2] != 77 ||
		servicio.entrada.Nombre != "Certificado_Experiencia_2026.pdf" {
		t.Fatalf("código=%d, llamado=%v, ids=%v, entrada=%+v, cuerpo=%s",
			rec.Code, servicio.cargarLlamado, servicio.ids, servicio.entrada, rec.Body.String())
	}
}

func TestPostDocumentosOfertaDevuelveRechazoFuncionalEspecifico(t *testing.T) {
	const mensaje = "La clasificación del requisito no coincide con su obligatoriedad"
	servicio := &servicioDocumentoOfertaProveedorFalso{
		errorCarga: &services.SolicitudError{
			StatusCode: http.StatusUnprocessableEntity,
			Message:    mensaje,
		},
	}
	anterior := documentoOfertaProveedorServicio
	ConfigurarDocumentoOfertaProveedorService(servicio)
	t.Cleanup(func() { ConfigurarDocumentoOfertaProveedorService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost,
		"/v1/solicitud/oferta/documentos/35/3/77",
		strings.NewReader(`{"DocumentoRequeridoId":5,"Nombre":"rut.pdf","MimeType":"application/pdf","File":"dGVzdA=="}`))
	req.Header.Set("Content-Type", "application/json")
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", "35")
	ctx.Input.SetParam(":idProveedor", "3")
	ctx.Input.SetParam(":idCotizacion", "77")
	controller := &DocumentoOfertaProveedorController{}
	controller.Init(ctx, "DocumentoOfertaProveedorController", "Post", controller)
	controller.Post()

	var respuesta struct {
		Success bool   `json:"Success"`
		Message string `json:"Message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &respuesta); err != nil {
		t.Fatalf("respuesta de error inválida: %v (%s)", err, rec.Body.String())
	}
	if rec.Code != http.StatusUnprocessableEntity || respuesta.Success ||
		respuesta.Message != mensaje {
		t.Fatalf("rechazo funcional inesperado: status=%d respuesta=%+v cuerpo=%s",
			rec.Code, respuesta, rec.Body.String())
	}
}

func TestPostDocumentosOfertaAdmiteCuerpoMayorAlLimiteJSONGeneral(t *testing.T) {
	servicio := &servicioDocumentoOfertaProveedorFalso{}
	anterior := documentoOfertaProveedorServicio
	ConfigurarDocumentoOfertaProveedorService(servicio)
	t.Cleanup(func() { ConfigurarDocumentoOfertaProveedorService(anterior) })

	entrada := models.DocumentoOfertaProveedorEntrada{
		DocumentoRequeridoId: 5,
		Nombre:               "anexo.pdf",
		MimeType:             "application/pdf",
		File:                 strings.Repeat("A", 200*1024),
	}
	cuerpo, err := json.Marshal(entrada)
	if err != nil {
		t.Fatalf("no se pudo serializar la carga: %v", err)
	}
	if len(cuerpo) <= maxCuerpoPeticion || len(cuerpo) > maxCuerpoCargaOferta {
		t.Fatalf("tamaño de cuerpo no representativo: %d", len(cuerpo))
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost,
		"/v1/solicitud/oferta/documentos/35/3/77", bytes.NewReader(cuerpo))
	req.Header.Set("Content-Type", "application/json")
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.RequestBody = cuerpo
	ctx.Input.SetParam(":idSolicitud", "35")
	ctx.Input.SetParam(":idProveedor", "3")
	ctx.Input.SetParam(":idCotizacion", "77")
	controller := &DocumentoOfertaProveedorController{}
	controller.Init(ctx, "DocumentoOfertaProveedorController", "Post", controller)
	controller.Post()

	if rec.Code != http.StatusCreated || !servicio.cargarLlamado ||
		len(servicio.entrada.File) != len(entrada.File) {
		t.Fatalf("status=%d, llamado=%v, archivo=%d bytes, cuerpo=%s",
			rec.Code, servicio.cargarLlamado, len(servicio.entrada.File), rec.Body.String())
	}
}

func TestLeerCuerpoJSONGeneralConservaLimiteDe128KiB(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/otra/operacion", nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.RequestBody = bytes.Repeat([]byte("x"), maxCuerpoPeticion+1)
	controller := &DocumentoOfertaProveedorController{}
	controller.Init(ctx, "DocumentoOfertaProveedorController", "Post", controller)

	if _, ok := leerCuerpo(&controller.Controller); ok {
		t.Fatal("se aceptó un cuerpo que excede el límite JSON general")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, se esperaba 400: %s", rec.Code, rec.Body.String())
	}
}

func TestPostDocumentosOfertaEntregaResultadoParcial502(t *testing.T) {
	servicio := &servicioDocumentoOfertaProveedorFalso{
		errorCarga: &services.DocumentoOfertaProveedorError{
			StatusCode:       http.StatusBadGateway,
			Message:          "La asociación no pudo confirmarse.",
			ResultadoParcial: true,
			Etapa:            "asociacion_cotizacion",
			EstadoGestor:     "confirmada",
			EstadoReferencia: "confirmada",
			EstadoAsociacion: "desconocida",
			DocumentoId:      70,
		},
	}
	anterior := documentoOfertaProveedorServicio
	ConfigurarDocumentoOfertaProveedorService(servicio)
	t.Cleanup(func() { ConfigurarDocumentoOfertaProveedorService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost,
		"/v1/solicitud/oferta/documentos/35/3/77",
		strings.NewReader(`{"DocumentoRequeridoId":5,"Nombre":"Certificado_Experiencia_2026.pdf","MimeType":"application/pdf","File":"dGVzdA=="}`))
	req.Header.Set("Content-Type", "application/json")
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", "35")
	ctx.Input.SetParam(":idProveedor", "3")
	ctx.Input.SetParam(":idCotizacion", "77")
	controller := &DocumentoOfertaProveedorController{}
	controller.Init(ctx, "DocumentoOfertaProveedorController", "Post", controller)
	controller.Post()

	if rec.Code != http.StatusBadGateway ||
		!strings.Contains(rec.Body.String(), `"ResultadoParcial":true`) ||
		!strings.Contains(rec.Body.String(), `"EstadoAsociacion":"desconocida"`) {
		t.Fatalf("respuesta parcial inesperada: código=%d cuerpo=%s", rec.Code, rec.Body.String())
	}
}

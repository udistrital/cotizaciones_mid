package controllers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

type servicioDocumentoInformativoFalso struct {
	llamado         bool
	tipoDocumentoID int
	operacionID     string
}

func (f *servicioDocumentoInformativoFalso) Listar(
	_ context.Context,
	_ int,
	tipoDocumentoID int,
) ([]models.DocumentoInformativo, error) {
	f.llamado = true
	f.tipoDocumentoID = tipoDocumentoID
	return []models.DocumentoInformativo{}, nil
}

func (f *servicioDocumentoInformativoFalso) Cargar(
	_ context.Context,
	_ int,
	tipoDocumentoID int,
	entrada models.DocumentoInformativoEntrada,
) (models.DocumentoInformativo, error) {
	f.llamado = true
	f.tipoDocumentoID = tipoDocumentoID
	f.operacionID = entrada.OperacionID
	return models.DocumentoInformativo{}, nil
}

func (f *servicioDocumentoInformativoFalso) Contenido(
	_ context.Context,
	_, _ int,
	tipoDocumentoID int,
) (models.ArchivoInformativo, error) {
	f.llamado = true
	f.tipoDocumentoID = tipoDocumentoID
	return models.ArchivoInformativo{}, nil
}

func (f *servicioDocumentoInformativoFalso) Retirar(
	_ context.Context,
	_, _ int,
	tipoDocumentoID int,
) error {
	f.llamado = true
	f.tipoDocumentoID = tipoDocumentoID
	return nil
}

func ejecutarDocumentoInformativoController(
	t *testing.T,
	servicio DocumentoInformativoServicio,
	query string,
) *httptest.ResponseRecorder {
	t.Helper()
	anterior := documentoInformativoServicio
	ConfigurarDocumentoInformativoService(servicio)
	t.Cleanup(func() { ConfigurarDocumentoInformativoService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/v1/solicitudes/documentos/12"+query, nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", "12")

	controller := &DocumentoInformativoController{}
	controller.Init(ctx, "DocumentoInformativoController", "GetAll", controller)
	controller.GetAll()
	return rec
}

func TestGetDocumentosInformativosRequiereTipoDocumentoValido(t *testing.T) {
	for _, query := range []string{"", "?tipoDocumentoId=0", "?tipoDocumentoId=abc"} {
		t.Run(query, func(t *testing.T) {
			servicio := &servicioDocumentoInformativoFalso{}
			rec := ejecutarDocumentoInformativoController(t, servicio, query)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
			}
			if servicio.llamado {
				t.Fatal("el service fue llamado con un tipo documental ausente o inválido")
			}
		})
	}
}

func TestGetDocumentosInformativosPasaElTipoDocumentoRecibido(t *testing.T) {
	const tipoDocumentoID = 73
	servicio := &servicioDocumentoInformativoFalso{}
	rec := ejecutarDocumentoInformativoController(
		t, servicio, "?tipoDocumentoId=73")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	if !servicio.llamado || servicio.tipoDocumentoID != tipoDocumentoID {
		t.Fatalf("service llamado=%t tipoDocumentoID=%d", servicio.llamado, servicio.tipoDocumentoID)
	}
}

func TestPostDocumentoPropagaOperacionYRechazaIdentificadoresInvalidos(t *testing.T) {
	const id = "e72a6e9a-b951-4e51-95bd-68e47f30f308"
	casos := []struct {
		nombre  string
		valores []string
		status  int
	}{
		{"id enviado", []string{id}, http.StatusCreated},
		{"cliente anterior sin encabezado", nil, http.StatusCreated},
		{"id inválido", []string{"no-es-uuid"}, http.StatusBadRequest},
		{"id repetido en encabezados", []string{id, id}, http.StatusBadRequest},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			servicio := &servicioDocumentoInformativoFalso{}
			anterior := documentoInformativoServicio
			ConfigurarDocumentoInformativoService(servicio)
			t.Cleanup(func() { ConfigurarDocumentoInformativoService(anterior) })
			cuerpo := []byte(`{"Nombre":"anexo.pdf","MimeType":"application/pdf","File":"AA=="}`)
			req := httptest.NewRequest(http.MethodPost,
				"/v1/solicitudes/documentos/12?tipoDocumentoId=73", bytes.NewReader(cuerpo))
			req.Header.Set("Content-Type", "application/json")
			for _, valor := range caso.valores {
				req.Header.Add(encabezadoOperacionDocumental, valor)
			}
			rec := httptest.NewRecorder()
			ctx := beecontext.NewContext()
			ctx.Reset(rec, req)
			ctx.Input.SetParam(":idSolicitud", "12")
			ctx.Input.RequestBody = cuerpo
			controller := &DocumentoInformativoController{}
			controller.Init(ctx, "DocumentoInformativoController", "Post", controller)
			controller.Post()
			if rec.Code != caso.status {
				t.Fatalf("status=%d, esperado=%d: %s", rec.Code, caso.status, rec.Body.String())
			}
			if caso.status == http.StatusCreated {
				recibido := rec.Header().Get(encabezadoOperacionDocumental)
				if !utils.EsIDOperacionDocumental(recibido) || recibido != servicio.operacionID {
					t.Fatalf("id de respuesta=%q, id de servicio=%q", recibido, servicio.operacionID)
				}
				if len(caso.valores) > 0 && recibido != id {
					t.Fatalf("se cambió el identificador enviado: %q", recibido)
				}
			} else if servicio.llamado {
				t.Fatal("se llamó al servicio con un identificador inválido")
			}
		})
	}
}

func TestCuerpoCargaPermiteUnArchivoDeCincoMiBEnBase64(t *testing.T) {
	entrada := models.DocumentoInformativoEntrada{
		Nombre:   "anexo.pdf",
		MimeType: "application/pdf",
		File:     base64.StdEncoding.EncodeToString(make([]byte, 5*1024*1024)),
	}
	cuerpo, err := json.Marshal(entrada)
	if err != nil {
		t.Fatalf("no se pudo serializar la carga: %v", err)
	}
	if len(cuerpo) > maxCuerpoCargaInformativa {
		t.Fatalf("el cuerpo JSON válido ocupa %d bytes y excede el límite %d",
			len(cuerpo), maxCuerpoCargaInformativa)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/solicitudes/documentos/12", bytes.NewReader(cuerpo))
	req.Header.Set("Content-Type", "application/json")
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.RequestBody = cuerpo
	controller := &DocumentoInformativoController{}
	controller.Init(ctx, "DocumentoInformativoController", "Post", controller)

	if _, ok := leerCuerpoCargaInformativa(&controller.Controller); !ok {
		t.Fatalf("se rechazó el cuerpo válido de 5 MiB: %s", rec.Body.String())
	}
}

func TestLimitePrevioDeCargaAcotaCuerpoAntesDeCopiarlo(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/solicitudes/documentos/12",
		strings.NewReader(strings.Repeat("x", maxCuerpoCargaInformativa+100)))
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)

	LimitarCuerpoCargaDocumentoInformativo(ctx)
	cuerpo, err := io.ReadAll(ctx.Request.Body)
	if err == nil {
		t.Fatal("se esperaba un error al alcanzar el límite del cuerpo")
	}
	if len(cuerpo) != maxCuerpoCargaInformativa+1 {
		t.Fatalf("se leyeron %d bytes; se esperaban como máximo %d",
			len(cuerpo), maxCuerpoCargaInformativa+1)
	}
}

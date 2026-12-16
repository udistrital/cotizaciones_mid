package controllers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
)

type servicioDocumentoInformativoFalso struct {
	llamado         bool
	tipoDocumentoID int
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
	_ models.DocumentoInformativoEntrada,
) (models.DocumentoInformativo, error) {
	f.llamado = true
	f.tipoDocumentoID = tipoDocumentoID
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

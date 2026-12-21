package controllers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
)

type servicioConsultaFalso struct {
	listado models.ListadoSolicitudes
	err     error
	llamado bool
	filtro  models.FiltroSolicitudes
}

func (f *servicioConsultaFalso) Listar(_ context.Context, filtro models.FiltroSolicitudes) (models.ListadoSolicitudes, error) {
	f.llamado = true
	f.filtro = filtro
	return f.listado, f.err
}

func ejecutarConsulta(t *testing.T, servicio SolicitudConsultaServicio, consulta string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := solicitudConsultaServicio
	ConfigurarSolicitudConsultaService(servicio)
	t.Cleanup(func() { ConfigurarSolicitudConsultaService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/solicitud?"+consulta, nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	c := &SolicitudConsultaController{}
	c.Init(ctx, "SolicitudConsultaController", "GetAll", c)
	c.GetAll()
	return rec
}

func TestListadoLeeFiltros(t *testing.T) {
	f := &servicioConsultaFalso{listado: models.ListadoSolicitudes{Solicitudes: []models.SolicitudResumen{{SolicitudId: 3}}, Total: 1}}
	rec := ejecutarConsulta(t, f, "vigencia=2026&estado=BORRADOR&busqueda=papel&limit=20&offset=40")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d cuerpo=%s", rec.Code, rec.Body.String())
	}
	espera := models.FiltroSolicitudes{Vigencia: 2026, Estado: "BORRADOR", Busqueda: "papel", Limit: 20, Offset: 40}
	if f.filtro != espera {
		t.Fatalf("filtro=%+v", f.filtro)
	}
	resp := leerRespuesta(t, rec)
	if !resp.Success || resp.Status != "200" {
		t.Fatalf("respuesta inesperada: %+v", resp)
	}
}

func TestListadoRechazaEnterosInvalidos(t *testing.T) {
	for _, consulta := range []string{"limit=diez", "offset=-x", "vigencia=2026a"} {
		f := &servicioConsultaFalso{}
		rec := ejecutarConsulta(t, f, consulta)
		if rec.Code != http.StatusBadRequest || f.llamado {
			t.Fatalf("%s: status=%d llamado=%v", consulta, rec.Code, f.llamado)
		}
	}
}

func TestListadoPropagaErrorDelServicio(t *testing.T) {
	f := &servicioConsultaFalso{err: &services.SolicitudError{StatusCode: http.StatusBadGateway, Message: "No fue posible"}}
	rec := ejecutarConsulta(t, f, "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status=%d", rec.Code)
	}
}

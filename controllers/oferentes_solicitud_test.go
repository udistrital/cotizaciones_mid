package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

type servicioOferentesSolicitudFalso struct {
	solicitudID int
	llamado     bool
}

func (f *servicioOferentesSolicitudFalso) Listar(_ context.Context, solicitudID int) (models.OferentesSolicitudData, error) {
	f.llamado = true
	f.solicitudID = solicitudID
	return models.OferentesSolicitudData{
		SolicitudId: solicitudID,
		Proveedores: []int{7, 12},
	}, nil
}

func ejecutarConsultaOferentes(t *testing.T, servicio OferentesSolicitudServicio, id string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := oferentesSolicitudServicio
	ConfigurarOferentesSolicitudService(servicio)
	t.Cleanup(func() { ConfigurarOferentesSolicitudService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/solicitudes-cotizacion/"+id+"/oferentes", nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":solicitudId", id)

	c := &OferentesSolicitudController{}
	c.Init(ctx, "OferentesSolicitudController", "GetAll", c)
	c.GetAll()
	return rec
}

func TestGetAllOferentesSolicitudUsaIdRaiz(t *testing.T) {
	servicio := &servicioOferentesSolicitudFalso{}
	rec := ejecutarConsultaOferentes(t, servicio, "42")
	if rec.Code != http.StatusOK || !servicio.llamado || servicio.solicitudID != 42 {
		t.Fatalf("status=%d servicio=%+v body=%s", rec.Code, servicio, rec.Body.String())
	}
	var respuesta utils.APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &respuesta); err != nil {
		t.Fatalf("respuesta inválida: %v", err)
	}
	if !respuesta.Success || respuesta.Status != "200" {
		t.Fatalf("envelope = %+v", respuesta)
	}
}

func TestGetAllOferentesSolicitudRechazaIdInvalido(t *testing.T) {
	servicio := &servicioOferentesSolicitudFalso{}
	rec := ejecutarConsultaOferentes(t, servicio, "version")
	if rec.Code != http.StatusBadRequest || servicio.llamado {
		t.Fatalf("status=%d servicio=%+v body=%s", rec.Code, servicio, rec.Body.String())
	}
}

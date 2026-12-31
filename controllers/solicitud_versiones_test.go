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

type servicioVersionesFalso struct {
	resultado models.SolicitudVersiones
	err       error
	llamado   bool
	versionID int
	terceroID *int
}

func (f *servicioVersionesFalso) Listar(
	_ context.Context,
	versionID int,
	terceroID *int,
) (models.SolicitudVersiones, error) {
	f.llamado = true
	f.versionID = versionID
	f.terceroID = terceroID
	return f.resultado, f.err
}

func ejecutarVersiones(
	t *testing.T,
	servicio SolicitudVersionesServicio,
	versionRuta string,
	tercero string,
) *httptest.ResponseRecorder {
	t.Helper()
	anterior := solicitudVersionesServicio
	ConfigurarSolicitudVersionesService(servicio)
	t.Cleanup(func() { ConfigurarSolicitudVersionesService(anterior) })

	url := "/v1/solicitud/versiones/" + versionRuta
	if tercero != "" {
		url += "?terceroId=" + tercero
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, url, nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idVersion", versionRuta)
	c := &SolicitudVersionesController{}
	c.Init(ctx, "SolicitudVersionesController", "GetAll", c)
	c.GetAll()
	return rec
}

func TestVersionesControllerDelegaYValidaParametros(t *testing.T) {
	falso := &servicioVersionesFalso{resultado: models.SolicitudVersiones{
		SolicitudId: 10, VersionActualId: 30, Total: 2,
		Versiones: []models.VersionSolicitudResumen{
			{VersionId: 30, Numero: 2, Vigente: true},
			{VersionId: 20, Numero: 1},
		},
	}}
	rec := ejecutarVersiones(t, falso, "30", "100")
	if rec.Code != http.StatusOK || !falso.llamado || falso.versionID != 30 ||
		falso.terceroID == nil || *falso.terceroID != 100 {
		t.Fatalf("status=%d llamado=%v version=%d tercero=%v cuerpo=%s",
			rec.Code, falso.llamado, falso.versionID, falso.terceroID, rec.Body.String())
	}
	resp := leerRespuesta(t, rec)
	if !resp.Success || resp.Status != "200" {
		t.Fatalf("respuesta inesperada: %+v", resp)
	}

	for _, caso := range []struct {
		version string
		tercero string
	}{
		{"0", ""}, {"abc", ""}, {"30", "0"}, {"30", "-2"},
	} {
		f := &servicioVersionesFalso{}
		rec := ejecutarVersiones(t, f, caso.version, caso.tercero)
		if rec.Code != http.StatusBadRequest || f.llamado {
			t.Fatalf("%v: status=%d llamado=%v", caso, rec.Code, f.llamado)
		}
	}
}

func TestVersionesControllerPropagaError(t *testing.T) {
	falso := &servicioVersionesFalso{err: &services.SolicitudError{
		StatusCode: http.StatusForbidden,
		Message:    "No tiene permisos para consultar esta solicitud de cotización",
	}}
	rec := ejecutarVersiones(t, falso, "30", "100")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d cuerpo=%s", rec.Code, rec.Body.String())
	}
}

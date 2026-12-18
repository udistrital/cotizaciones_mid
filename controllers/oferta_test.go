package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
)

type servicioOfertaFalso struct {
	listado     models.ListadoOfertas
	detalle     models.OfertaDetalle
	err         error
	llamado     bool
	solicitudID int
	proveedorID int
	versionID   int
}

func (f *servicioOfertaFalso) Obtener(_ context.Context, solicitudID, proveedorID, versionID int) (models.OfertaDetalle, error) {
	f.llamado = true
	f.solicitudID, f.proveedorID, f.versionID = solicitudID, proveedorID, versionID
	return f.detalle, f.err
}

func (f *servicioOfertaFalso) Listar(_ context.Context, solicitudID int) (models.ListadoOfertas, error) {
	f.llamado = true
	f.solicitudID = solicitudID
	return f.listado, f.err
}

func ejecutarListadoOfertas(t *testing.T, servicio OfertaServicio, idSolicitud string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := ofertaServicio
	ConfigurarOfertaService(servicio)
	t.Cleanup(func() { ConfigurarOfertaService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/solicitud/"+idSolicitud+"/oferta", nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", idSolicitud)
	c := &OfertaController{}
	c.Init(ctx, "OfertaController", "GetAll", c)
	c.GetAll()
	return rec
}

func TestListadoOfertasRespondeElListado(t *testing.T) {
	con, sin := 1, 0
	tiene := true
	f := &servicioOfertaFalso{listado: models.ListadoOfertas{
		SolicitudId:     35,
		OfertasVisibles: true,
		Conteos:         models.ConteosOfertas{Invitados: 1, ConOferta: &con, SinOferta: &sin},
		Invitaciones: []models.InvitacionOferta{{
			InvitacionId: 1, ProveedorId: 1001, TieneOferta: &tiene,
			Oferta: &models.ResumenOferta{Id: 1, VersionId: 2, Totales: models.TotalesOferta{Total: 43792000}},
		}},
	}}
	rec := ejecutarListadoOfertas(t, f, "35")
	if rec.Code != http.StatusOK || f.solicitudID != 35 {
		t.Fatalf("status=%d solicitud=%d cuerpo=%s", rec.Code, f.solicitudID, rec.Body.String())
	}
	var cuerpo struct {
		Success bool
		Message string
		Data    models.ListadoOfertas
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatalf("cuerpo inválido: %v", err)
	}
	if !cuerpo.Success || cuerpo.Message != "Ofertas consultadas" || cuerpo.Data.Invitaciones[0].Oferta.Totales.Total != 43792000 {
		t.Fatalf("respuesta inesperada: %s", rec.Body.String())
	}
}

func TestListadoOfertasAntesDelCierreSerializaNulos(t *testing.T) {
	f := &servicioOfertaFalso{listado: models.ListadoOfertas{
		SolicitudId:  36,
		Conteos:      models.ConteosOfertas{Invitados: 1},
		Invitaciones: []models.InvitacionOferta{{InvitacionId: 4, ProveedorId: 1002}},
	}}
	rec := ejecutarListadoOfertas(t, f, "36")
	var cuerpo struct {
		Data map[string]any
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatalf("cuerpo inválido: %v", err)
	}
	conteos := cuerpo.Data["Conteos"].(map[string]any)
	fila := cuerpo.Data["Invitaciones"].([]any)[0].(map[string]any)
	for nombre, valor := range map[string]any{
		"Conteos.ConOferta": conteos["ConOferta"], "Conteos.SinOferta": conteos["SinOferta"],
		"TieneOferta": fila["TieneOferta"], "Oferta": fila["Oferta"],
	} {
		if valor != nil {
			t.Errorf("%s debe ser null antes del cierre, llegó %v", nombre, valor)
		}
	}
	if _, existe := fila["TieneOferta"]; !existe {
		t.Error("TieneOferta debe estar presente aunque sea null")
	}
}

func TestListadoOfertasRechazaIdInvalido(t *testing.T) {
	for _, id := range []string{"0", "-3", "abc"} {
		f := &servicioOfertaFalso{}
		rec := ejecutarListadoOfertas(t, f, id)
		if rec.Code != http.StatusBadRequest || f.llamado {
			t.Fatalf("%s: status=%d llamado=%v", id, rec.Code, f.llamado)
		}
	}
}

func TestListadoOfertasPropagaErroresDelServicio(t *testing.T) {
	for _, estado := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusBadGateway} {
		f := &servicioOfertaFalso{err: &services.SolicitudError{StatusCode: estado, Message: "mensaje"}}
		rec := ejecutarListadoOfertas(t, f, "35")
		if rec.Code != estado {
			t.Fatalf("se esperaba %d, llegó %d", estado, rec.Code)
		}
	}
}

func ejecutarDetalleOferta(t *testing.T, servicio OfertaServicio, idSolicitud, idProveedor, consulta string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := ofertaServicio
	ConfigurarOfertaService(servicio)
	t.Cleanup(func() { ConfigurarOfertaService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/solicitud/"+idSolicitud+"/oferta/"+idProveedor+"?"+consulta, nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", idSolicitud)
	ctx.Input.SetParam(":idProveedor", idProveedor)
	c := &OfertaController{}
	c.Init(ctx, "OfertaController", "GetOne", c)
	c.GetOne()
	return rec
}

func TestDetalleOfertaLeeRutaYVersion(t *testing.T) {
	f := &servicioOfertaFalso{detalle: models.OfertaDetalle{Id: 1, ProveedorId: 1001, Totales: models.TotalesOferta{Total: 46767000}}}
	rec := ejecutarDetalleOferta(t, f, "35", "1001", "version=1")
	if rec.Code != http.StatusOK || f.solicitudID != 35 || f.proveedorID != 1001 || f.versionID != 1 {
		t.Fatalf("status=%d llamada=(%d,%d,%d) cuerpo=%s", rec.Code, f.solicitudID, f.proveedorID, f.versionID, rec.Body.String())
	}
	var cuerpo struct {
		Message string
		Data    models.OfertaDetalle
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil || cuerpo.Message != "Oferta consultada" || cuerpo.Data.Totales.Total != 46767000 {
		t.Fatalf("respuesta inesperada: %s", rec.Body.String())
	}

	sinVersion := &servicioOfertaFalso{}
	ejecutarDetalleOferta(t, sinVersion, "35", "1001", "")
	if sinVersion.versionID != 0 {
		t.Fatalf("sin ?version= se pide la vigente (0), llegó %d", sinVersion.versionID)
	}
}

func TestDetalleOfertaRechazaIdsInvalidos(t *testing.T) {
	for _, c := range []struct{ solicitud, proveedor, consulta string }{
		{"0", "1001", ""}, {"abc", "1001", ""}, {"35", "0", ""}, {"35", "x", ""}, {"35", "1001", "version=uno"},
	} {
		f := &servicioOfertaFalso{}
		rec := ejecutarDetalleOferta(t, f, c.solicitud, c.proveedor, c.consulta)
		if rec.Code != http.StatusBadRequest || f.llamado {
			t.Fatalf("%+v: status=%d llamado=%v", c, rec.Code, f.llamado)
		}
	}
}

func TestDetalleOfertaPropagaErroresDelServicio(t *testing.T) {
	for _, estado := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusBadGateway} {
		f := &servicioOfertaFalso{err: &services.SolicitudError{StatusCode: estado, Message: "mensaje"}}
		if rec := ejecutarDetalleOferta(t, f, "35", "1001", ""); rec.Code != estado {
			t.Fatalf("se esperaba %d, llegó %d", estado, rec.Code)
		}
	}
}

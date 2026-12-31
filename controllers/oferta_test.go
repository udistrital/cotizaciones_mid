package controllers

import (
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

type servicioOfertaFalso struct {
	listado     models.ListadoOfertas
	detalle     models.OfertaDetalle
	err         error
	llamado     bool
	solicitudID int
	proveedorID int
	versionID   int
	registro    models.OfertaRegistro
	ajuste      models.OfertaActualizacion
	cambio      models.CambioEstadoOferta
	accion      models.CambioEstadoOfertaEntrada
}

func (f *servicioOfertaFalso) CambiarEstado(_ context.Context, solicitudID int, entrada models.CambioEstadoOfertaEntrada) (models.CambioEstadoOferta, error) {
	f.llamado = true
	f.solicitudID, f.accion = solicitudID, entrada
	return f.cambio, f.err
}

func (f *servicioOfertaFalso) Actualizar(_ context.Context, solicitudID int, entrada models.OfertaActualizacion) (models.OfertaDetalle, error) {
	f.llamado = true
	f.solicitudID, f.ajuste = solicitudID, entrada
	return f.detalle, f.err
}

func (f *servicioOfertaFalso) Registrar(_ context.Context, solicitudID int, entrada models.OfertaRegistro) (models.OfertaDetalle, error) {
	f.llamado = true
	f.solicitudID, f.registro = solicitudID, entrada
	return f.detalle, f.err
}

func (f *servicioOfertaFalso) Obtener(_ context.Context, solicitudID, proveedorID, versionID int) (models.OfertaDetalle, error) {
	f.llamado = true
	f.solicitudID, f.proveedorID, f.versionID = solicitudID, proveedorID, versionID
	return f.detalle, f.err
}

func (f *servicioOfertaFalso) ObtenerPropia(_ context.Context, solicitudID, versionID int) (models.OfertaDetalle, error) {
	f.llamado = true
	f.solicitudID, f.versionID = solicitudID, versionID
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
	req := httptest.NewRequest(http.MethodGet, "/v1/solicitud/oferta/"+idSolicitud, nil)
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
	req := httptest.NewRequest(http.MethodGet, "/v1/solicitud/oferta/"+idSolicitud+"/"+idProveedor+"?"+consulta, nil)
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

func ejecutarOfertaPropia(t *testing.T, servicio OfertaServicio, idSolicitud, consulta string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := ofertaServicio
	ConfigurarOfertaService(servicio)
	t.Cleanup(func() { ConfigurarOfertaService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/solicitud/oferta/proveedor/"+idSolicitud+"?"+consulta, nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", idSolicitud)
	c := &OfertaController{}
	c.Init(ctx, "OfertaController", "GetPropia", c)
	c.GetPropia()
	return rec
}

func TestOfertaPropiaLeeRutaYVersion(t *testing.T) {
	f := &servicioOfertaFalso{detalle: models.OfertaDetalle{Id: 500, ProveedorId: 1001}}
	rec := ejecutarOfertaPropia(t, f, "35", "version=600")
	if rec.Code != http.StatusOK || f.solicitudID != 35 || f.versionID != 600 {
		t.Fatalf("status=%d llamada=(%d,%d) cuerpo=%s", rec.Code, f.solicitudID, f.versionID, rec.Body.String())
	}
	var cuerpo struct {
		Message string
		Data    models.OfertaDetalle
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil || cuerpo.Message != "Oferta consultada" || cuerpo.Data.Id != 500 {
		t.Fatalf("respuesta inesperada: %s", rec.Body.String())
	}

	sinVersion := &servicioOfertaFalso{}
	ejecutarOfertaPropia(t, sinVersion, "35", "")
	if sinVersion.versionID != 0 {
		t.Fatalf("sin ?version= se pide la vigente (0), llegó %d", sinVersion.versionID)
	}
}

func TestOfertaPropiaRechazaIdsInvalidos(t *testing.T) {
	for _, c := range []struct{ solicitud, consulta string }{
		{"0", ""}, {"abc", ""}, {"35", "version=uno"},
	} {
		f := &servicioOfertaFalso{}
		rec := ejecutarOfertaPropia(t, f, c.solicitud, c.consulta)
		if rec.Code != http.StatusBadRequest || f.llamado {
			t.Fatalf("%+v: status=%d llamado=%v", c, rec.Code, f.llamado)
		}
	}
}

func TestOfertaPropiaPropagaErroresDelServicio(t *testing.T) {
	for _, estado := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusBadGateway} {
		f := &servicioOfertaFalso{err: &services.SolicitudError{StatusCode: estado, Message: "mensaje"}}
		if rec := ejecutarOfertaPropia(t, f, "35", ""); rec.Code != estado {
			t.Fatalf("se esperaba %d, llegó %d", estado, rec.Code)
		}
	}
}

func ejecutarRegistroOferta(t *testing.T, servicio OfertaServicio, idSolicitud, contentType, cuerpo string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := ofertaServicio
	ConfigurarOfertaService(servicio)
	t.Cleanup(func() { ConfigurarOfertaService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/solicitud/oferta/"+idSolicitud, strings.NewReader(cuerpo))
	req.Header.Set("Content-Type", contentType)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", idSolicitud)
	ctx.Input.RequestBody = []byte(cuerpo)
	c := &OfertaController{}
	c.Init(ctx, "OfertaController", "Post", c)
	c.Post()
	return rec
}

const cuerpoOfertaPrueba = `{"FechaVencimiento":"2027-01-31","SoporteCotizacion":"6f1c0000-0000-4000-8000-000000000001",` +
	`"Items":[{"DetSolicitudCotizacionId":1,"ValorUnitario":1000,"Iva":0.19,"FichaTecnica":"Ficha"}],` +
	`"Documentos":[{"DocumentoRequeridoId":3,"Enlace":"gestor/abc","Nombre":"rut.pdf"}]}`

func TestRegistroOfertaRespondeCreado(t *testing.T) {
	f := &servicioOfertaFalso{detalle: models.OfertaDetalle{Id: 7, SolicitudId: 35}}
	rec := ejecutarRegistroOferta(t, f, "35", "application/json", cuerpoOfertaPrueba)
	if rec.Code != http.StatusCreated {
		t.Fatalf("se esperaba 201, llegó %d: %s", rec.Code, rec.Body.String())
	}
	if f.solicitudID != 35 || len(f.registro.Items) != 1 || *f.registro.Items[0].DetSolicitudCotizacionId != 1 ||
		len(f.registro.Documentos) != 1 || *f.registro.Documentos[0].DocumentoRequeridoId != 3 ||
		f.registro.Documentos[0].Nombre == nil || *f.registro.Documentos[0].Nombre != "rut.pdf" {
		t.Fatalf("el servicio no recibió la ruta y el cuerpo: %d %+v", f.solicitudID, f.registro)
	}
	if !strings.Contains(rec.Body.String(), `"Id":7`) {
		t.Fatalf("la respuesta no trae la oferta: %s", rec.Body.String())
	}
}

func TestRegistroOfertaRechazaEntradaInvalida(t *testing.T) {
	casos := map[string]struct{ id, tipo, cuerpo string }{
		"id no numérico":   {"abc", "application/json", cuerpoOfertaPrueba},
		"id cero":          {"0", "application/json", cuerpoOfertaPrueba},
		"JSON inválido":    {"35", "application/json", `{"Items":`},
		"campo no válido":  {"35", "application/json", `{"ProveedorId":1001}`},
		"no es JSON":       {"35", "text/plain", cuerpoOfertaPrueba},
		"dos objetos JSON": {"35", "application/json", `{} {}`},
	}
	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			f := &servicioOfertaFalso{}
			rec := ejecutarRegistroOferta(t, f, caso.id, caso.tipo, caso.cuerpo)
			if rec.Code != http.StatusBadRequest || f.llamado {
				t.Fatalf("se esperaba 400 sin llamar al servicio, llegó %d (llamado=%t)", rec.Code, f.llamado)
			}
		})
	}
}

func TestRegistroOfertaPropagaErroresDelServicio(t *testing.T) {
	for _, estado := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden,
		http.StatusNotFound, http.StatusConflict, http.StatusBadGateway} {
		f := &servicioOfertaFalso{err: &services.SolicitudError{StatusCode: estado, Message: "mensaje"}}
		rec := ejecutarRegistroOferta(t, f, "35", "application/json", cuerpoOfertaPrueba)
		if rec.Code != estado {
			t.Fatalf("se esperaba %d, llegó %d", estado, rec.Code)
		}
	}
}

func ejecutarAjusteOferta(t *testing.T, servicio OfertaServicio, idSolicitud, cuerpo string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := ofertaServicio
	ConfigurarOfertaService(servicio)
	t.Cleanup(func() { ConfigurarOfertaService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/v1/solicitud/oferta/"+idSolicitud, strings.NewReader(cuerpo))
	req.Header.Set("Content-Type", "application/json")
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", idSolicitud)
	ctx.Input.RequestBody = []byte(cuerpo)
	c := &OfertaController{}
	c.Init(ctx, "OfertaController", "Put", c)
	c.Put()
	return rec
}

func TestAjusteOfertaRespondeLaVersionNueva(t *testing.T) {
	casos := map[string]struct {
		cuerpo, mensaje string
		reconfirmar     bool
		items           int
	}{
		"oferta completa": {cuerpoOfertaPrueba, "Oferta actualizada", false, 1},
		"reconfirmación":  {`{"Reconfirmar":true}`, "Oferta reconfirmada", true, 0},
	}
	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			f := &servicioOfertaFalso{detalle: models.OfertaDetalle{Id: 7, SolicitudId: 35}}
			rec := ejecutarAjusteOferta(t, f, "35", caso.cuerpo)
			if rec.Code != http.StatusOK {
				t.Fatalf("se esperaba 200, llegó %d: %s", rec.Code, rec.Body.String())
			}
			if f.solicitudID != 35 || f.ajuste.Reconfirmar != caso.reconfirmar || len(f.ajuste.Items) != caso.items {
				t.Fatalf("el servicio no recibió la ruta y el cuerpo: %d %+v", f.solicitudID, f.ajuste)
			}
			if !strings.Contains(rec.Body.String(), caso.mensaje) || !strings.Contains(rec.Body.String(), `"Id":7`) {
				t.Fatalf("respuesta: %s", rec.Body.String())
			}
		})
	}
}

func TestAjusteOfertaRechazaEntradaInvalida(t *testing.T) {
	casos := map[string]struct{ id, cuerpo string }{
		"id no numérico":  {"abc", cuerpoOfertaPrueba},
		"id cero":         {"0", cuerpoOfertaPrueba},
		"JSON inválido":   {"35", `{"Reconfirmar":`},
		"campo no válido": {"35", `{"Reconfirmar":true,"ProveedorId":1001}`},
	}
	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			f := &servicioOfertaFalso{}
			rec := ejecutarAjusteOferta(t, f, caso.id, caso.cuerpo)
			if rec.Code != http.StatusBadRequest || f.llamado {
				t.Fatalf("se esperaba 400 sin llamar al servicio, llegó %d (llamado=%t)", rec.Code, f.llamado)
			}
		})
	}
}

func TestAjusteOfertaPropagaErroresDelServicio(t *testing.T) {
	f := &servicioOfertaFalso{err: &services.SolicitudError{StatusCode: http.StatusConflict, Message: "La oferta ya se ajustó"}}
	rec := ejecutarAjusteOferta(t, f, "35", `{"Reconfirmar":true}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "La oferta ya se ajustó") {
		t.Fatalf("se esperaba 409 con el mensaje, llegó %d: %s", rec.Code, rec.Body.String())
	}
}

func ejecutarEnvioOferta(t *testing.T, servicio OfertaServicio, idSolicitud, cuerpo string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := ofertaServicio
	ConfigurarOfertaService(servicio)
	t.Cleanup(func() { ConfigurarOfertaService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/solicitud/oferta/estado/"+idSolicitud, strings.NewReader(cuerpo))
	req.Header.Set("Content-Type", "application/json")
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", idSolicitud)
	ctx.Input.RequestBody = []byte(cuerpo)
	c := &OfertaController{}
	c.Init(ctx, "OfertaController", "CambiarEstado", c)
	c.CambiarEstado()
	return rec
}

func TestEnvioOfertaRespondeElCambio(t *testing.T) {
	f := &servicioOfertaFalso{cambio: models.CambioEstadoOferta{
		SolicitudId: 35, OfertaId: 500, VersionId: 600, Accion: "ENVIAR",
		EstadoNuevo: models.EstadoOferta{Id: 202, Codigo: "OFERTA_ENVIADA_POST"},
	}}
	rec := ejecutarEnvioOferta(t, f, "35", `{"Accion":"ENVIAR","Justificacion":"Lista"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("se esperaba 200, llegó %d: %s", rec.Code, rec.Body.String())
	}
	if f.solicitudID != 35 || f.accion.Accion != "ENVIAR" || f.accion.Justificacion != "Lista" {
		t.Fatalf("el servicio no recibió la ruta y el cuerpo: %d %+v", f.solicitudID, f.accion)
	}
	if !strings.Contains(rec.Body.String(), "Oferta enviada") || !strings.Contains(rec.Body.String(), "OFERTA_ENVIADA_POST") {
		t.Fatalf("respuesta: %s", rec.Body.String())
	}
}

func TestEnvioOfertaRechazaEntradaInvalida(t *testing.T) {
	casos := map[string]struct{ id, cuerpo string }{
		"id no numérico":  {"abc", `{"Accion":"ENVIAR"}`},
		"id cero":         {"0", `{"Accion":"ENVIAR"}`},
		"JSON inválido":   {"35", `{"Accion":`},
		"campo no válido": {"35", `{"Accion":"ENVIAR","EstadoId":3}`},
	}
	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			f := &servicioOfertaFalso{}
			rec := ejecutarEnvioOferta(t, f, caso.id, caso.cuerpo)
			if rec.Code != http.StatusBadRequest || f.llamado {
				t.Fatalf("se esperaba 400 sin llamar al servicio, llegó %d (llamado=%t)", rec.Code, f.llamado)
			}
		})
	}
}

func TestEnvioOfertaPropagaErroresDelServicio(t *testing.T) {
	f := &servicioOfertaFalso{err: &services.SolicitudError{StatusCode: http.StatusConflict, Message: "La oferta ya fue enviada"}}
	rec := ejecutarEnvioOferta(t, f, "35", `{"Accion":"ENVIAR"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "La oferta ya fue enviada") {
		t.Fatalf("se esperaba 409 con el mensaje, llegó %d: %s", rec.Code, rec.Body.String())
	}
}

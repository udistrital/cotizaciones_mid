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

// servicioModificacionFalso registra la llamada y devuelve el resultado fijado.
type servicioModificacionFalso struct {
	resultado services.SolicitudResultado
	err       error
	llamado   bool
	idMst     int
	cuerpo    []byte
}

func (f *servicioModificacionFalso) Abrir(_ context.Context, idMst int, cuerpo []byte) (services.SolicitudResultado, error) {
	f.llamado = true
	f.idMst = idMst
	f.cuerpo = cuerpo
	return f.resultado, f.err
}

// ejecutarModificacion monta el controlador con el servicio falso y la ruta indicada.
func ejecutarModificacion(t *testing.T, servicio ModificacionServicio, idMst, cuerpo string) *httptest.ResponseRecorder {
	t.Helper()
	anterior := modificacionServicio
	ConfigurarModificacionService(servicio)
	t.Cleanup(func() { ConfigurarModificacionService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/solicitud/modificar/"+idMst, strings.NewReader(cuerpo))
	req.Header.Set("Content-Type", "application/json")

	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idMst", idMst)
	ctx.Input.RequestBody = []byte(cuerpo)

	c := &ModificacionSolicitudController{}
	c.Init(ctx, "ModificacionSolicitudController", "Post", c)
	c.Post()
	return rec
}

func TestPostModificacionExitosaResponde201(t *testing.T) {
	versionID := 30
	servicio := &servicioModificacionFalso{resultado: services.SolicitudResultado{
		Data: models.SolicitudData{
			Id:          versionID,
			SolicitudId: 10,
			EstadoId:    8461,
			Estado:      "MODIFICANDO_SOL_COT",
		},
	}}

	rec := ejecutarModificacion(t, servicio, "10", `{"UsuarioCreacionId":77}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("código = %d, se esperaba 201\n%s", rec.Code, rec.Body.String())
	}
	if !servicio.llamado || servicio.idMst != 10 || string(servicio.cuerpo) != `{"UsuarioCreacionId":77}` {
		t.Fatalf("el servicio recibió idMst=%d cuerpo=%s", servicio.idMst, servicio.cuerpo)
	}
	var resp struct {
		Success bool `json:"Success"`
		Data    struct {
			Id          int    `json:"Id"`
			SolicitudId int    `json:"SolicitudId"`
			EstadoId    int    `json:"EstadoId"`
			Estado      string `json:"Estado"`
		} `json:"Data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("respuesta no es JSON válido: %v", err)
	}
	if !resp.Success || resp.Data.Id != versionID || resp.Data.SolicitudId != 10 ||
		resp.Data.EstadoId != 8461 || resp.Data.Estado != "MODIFICANDO_SOL_COT" {
		t.Fatalf("respuesta = %s", rec.Body.String())
	}
}

func TestPostModificacionIdNoNumericoResponde400SinLlamarServicio(t *testing.T) {
	for _, id := range []string{"abc", "0", "-2"} {
		servicio := &servicioModificacionFalso{}
		rec := ejecutarModificacion(t, servicio, id, `{"UsuarioCreacionId":77}`)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("id %q: código = %d, se esperaba 400", id, rec.Code)
		}
		if servicio.llamado {
			t.Fatalf("id %q: el servicio fue llamado con un identificador inválido", id)
		}
	}
}

func TestPostModificacionErrorDeServicioSeTraduceAlCodigo(t *testing.T) {
	servicio := &servicioModificacionFalso{err: &services.SolicitudError{
		StatusCode: http.StatusConflict,
		Message:    "La solicitud de cotización ya tiene una modificación abierta",
	}}

	rec := ejecutarModificacion(t, servicio, "10", `{"UsuarioCreacionId":77}`)

	if rec.Code != http.StatusConflict {
		t.Fatalf("código = %d, se esperaba 409", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "ya tiene una modificación abierta") {
		t.Fatalf("el mensaje del servicio no llegó a la respuesta: %s", rec.Body.String())
	}
}

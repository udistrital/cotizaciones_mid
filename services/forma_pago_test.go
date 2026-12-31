package services

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/utils"
)

type formaPagoTestCRUD struct {
	statusSolicitud   int
	cuerpoSolicitud   string
	statusLista       int
	cuerpoLista       string
	llamadasSolicitud int
	llamadasLista     int
	queryLista        string
}

func (f *formaPagoTestCRUD) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.Method == http.MethodGet &&
		strings.HasPrefix(r.URL.Path, "/v1/mst_solicitud_cotizacion/"):
		f.llamadasSolicitud++
		w.WriteHeader(f.statusSolicitud)
		_, _ = io.WriteString(w, f.cuerpoSolicitud)

	case r.Method == http.MethodGet && strings.TrimSuffix(r.URL.Path, "/") == "/v1/forma_pago":
		f.llamadasLista++
		f.queryLista = r.URL.Query().Get("query")
		w.WriteHeader(f.statusLista)
		_, _ = io.WriteString(w, f.cuerpoLista)

	default:
		http.NotFound(w, r)
	}
}

func nuevoFormaPagoTestCRUD(t *testing.T, crud *formaPagoTestCRUD) {
	t.Helper()

	srv := httptest.NewServer(crud)
	t.Cleanup(srv.Close)

	anterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	if err := beego.AppConfig.Set(claveHostCotizaciones, srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar el host del CRUD: %v", err)
	}
	t.Cleanup(func() {
		_ = beego.AppConfig.Set(claveHostCotizaciones, anterior)
	})
}

func TestGetAllFormaPagoSolicitudActiva(t *testing.T) {
	crud := &formaPagoTestCRUD{
		statusSolicitud: http.StatusOK,
		cuerpoSolicitud: `{"Success":true,"Status":"200","Data":{"Id":9428,"Activo":true}}`,
		statusLista:     http.StatusOK,
		cuerpoLista:     `{"Success":true,"Status":"200","Message":"Request successful","Data":[],"Total":0}`,
	}
	nuevoFormaPagoTestCRUD(t, crud)

	response := &utils.APIResponse{}
	ok, status, err := GetAllFormaPago(context.Background(), 9428, response)

	if !ok || err != nil || status != http.StatusOK {
		t.Fatalf("resultado = ok:%v status:%d err:%v", ok, status, err)
	}
	if crud.llamadasSolicitud != 1 || crud.llamadasLista != 1 {
		t.Fatalf("llamadas solicitud=%d lista=%d; se esperaba 1 y 1",
			crud.llamadasSolicitud, crud.llamadasLista)
	}
	esperada := "Activo:true,MstSolicitudCotizacionId.Id:9428"
	if crud.queryLista != esperada {
		t.Fatalf("query = %q; se esperaba %q", crud.queryLista, esperada)
	}
}

func TestGetAllFormaPagoNoConsultaSiSolicitudNoExisteOInactiva(t *testing.T) {
	casos := []struct {
		nombre string
		status int
		cuerpo string
	}{
		{
			nombre: "inexistente",
			status: http.StatusNotFound,
			cuerpo: `{"Success":false,"Status":"404","Data":null}`,
		},
		{
			nombre: "inactiva",
			status: http.StatusOK,
			cuerpo: `{"Success":true,"Status":"200","Data":{"Id":9428,"Activo":false}}`,
		},
		{
			nombre: "sin Data",
			status: http.StatusOK,
			cuerpo: `{"Success":true,"Status":"200","Data":null}`,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			crud := &formaPagoTestCRUD{
				statusSolicitud: caso.status,
				cuerpoSolicitud: caso.cuerpo,
			}
			nuevoFormaPagoTestCRUD(t, crud)

			ok, status, err := GetAllFormaPago(context.Background(), 9428, &utils.APIResponse{})
			if ok || err == nil || status != http.StatusNotFound {
				t.Fatalf("resultado = ok:%v status:%d err:%v; se esperaba error 404",
					ok, status, err)
			}
			if crud.llamadasLista != 0 {
				t.Fatalf("se consultó forma_pago %d veces; no debía consultarse", crud.llamadasLista)
			}
		})
	}
}

func TestGetAllFormaPagoFallaAlConsultarSolicitud(t *testing.T) {
	crud := &formaPagoTestCRUD{
		statusSolicitud: http.StatusInternalServerError,
		cuerpoSolicitud: `{"Success":false,"Status":"500","Data":null}`,
	}
	nuevoFormaPagoTestCRUD(t, crud)

	ok, status, err := GetAllFormaPago(context.Background(), 9428, &utils.APIResponse{})
	if ok || err == nil || status != http.StatusBadGateway {
		t.Fatalf("resultado = ok:%v status:%d err:%v; se esperaba error 502",
			ok, status, err)
	}
	if crud.llamadasLista != 0 {
		t.Fatalf("se consultó forma_pago %d veces; no debía consultarse", crud.llamadasLista)
	}
}

func TestGetAllFormaPagoRechazaSolicitudIDInvalido(t *testing.T) {
	casos := []int{0, -1}

	for _, id := range casos {
		t.Run(strconv.Itoa(id), func(t *testing.T) {
			_, status, err := GetAllFormaPago(context.Background(), id, &utils.APIResponse{})
			if err == nil || status != http.StatusBadRequest {
				t.Fatalf("status=%d err=%v; se esperaba error 400", status, err)
			}
		})
	}
}

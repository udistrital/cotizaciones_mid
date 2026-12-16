package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
)

func TestNombreDocumentoConservaNombreOriginal(t *testing.T) {
	nombre := "  Cotización Ñandú.pdf  "
	relacion := relacionDocumentoInformativoCRUD{
		Id: 1,
		DocumentoId: &documentoInformativoCRUD{
			Nombre: &nombre,
			Enlace: "uid-documento",
		},
	}

	got, err := nombreDocumento(relacion)
	if err != nil {
		t.Fatalf("nombreDocumento devolvió error: %v", err)
	}
	if got != nombre {
		t.Fatalf("nombreDocumento = %q; se esperaba preservar %q", got, nombre)
	}
}

func TestNombreDocumentoUsaFallbackParaHistoricos(t *testing.T) {
	nombres := []*string{nil, stringPtr(""), stringPtr(" \t ")}
	for _, nombre := range nombres {
		relacion := relacionDocumentoInformativoCRUD{
			Id: 1,
			DocumentoId: &documentoInformativoCRUD{
				Nombre: nombre,
				Enlace: "uid-documento",
			},
		}

		got, err := nombreDocumento(relacion)
		if err != nil {
			t.Fatalf("nombreDocumento devolvió error para nombre histórico %v: %v", nombre, err)
		}
		if got != nombreOriginalNoDisponible {
			t.Fatalf("nombreDocumento = %q; se esperaba %q", got, nombreOriginalNoDisponible)
		}
	}
}

func TestNombreDocumentoRechazaReferenciaSinEnlace(t *testing.T) {
	nombre := "anexo.pdf"
	relacion := relacionDocumentoInformativoCRUD{
		Id: 1,
		DocumentoId: &documentoInformativoCRUD{
			Nombre: &nombre,
		},
	}

	if _, err := nombreDocumento(relacion); err == nil {
		t.Fatal("nombreDocumento debía rechazar una referencia sin enlace")
	}
}

func stringPtr(value string) *string {
	return &value
}

func configurarHostsDocumentoInformativo(
	t *testing.T,
	crudHandler http.Handler,
	gestorHandler http.Handler,
) {
	t.Helper()
	crud := httptest.NewServer(crudHandler)
	gestor := httptest.NewServer(gestorHandler)
	t.Cleanup(crud.Close)
	t.Cleanup(gestor.Close)

	hostCRUDAnterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	hostGestorAnterior, _ := beego.AppConfig.String(claveHostGestorDocumental)
	if err := beego.AppConfig.Set(claveHostCotizaciones, crud.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar Cotizaciones: %v", err)
	}
	if err := beego.AppConfig.Set(claveHostGestorDocumental, gestor.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar el Gestor Documental: %v", err)
	}
	t.Cleanup(func() {
		_ = beego.AppConfig.Set(claveHostCotizaciones, hostCRUDAnterior)
		_ = beego.AppConfig.Set(claveHostGestorDocumental, hostGestorAnterior)
	})
}

func TestCargarSeparaTipoCotizacionesDelTipoGestor(t *testing.T) {
	const tipoCotizaciones = 73
	var tipoPersistido int
	var tipoGestor int

	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/mst_solicitud_cotizacion/12":
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/documento":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("no se pudo decodificar el documento: %v", err)
			}
			tipoPersistido = int(body["TipoDocumentoId"].(float64))
			_, _ = fmt.Fprintf(w,
				`{"Success":true,"Status":"201","Data":{"Id":21,"TipoDocumentoId":%d,"Nombre":"anexo.pdf","Enlace":"uid-21","Activo":true}}`,
				tipoCotizaciones)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/rel_mst_solicitud_cotizacion_documento":
			_, _ = io.WriteString(w, `{"Success":true,"Status":"201","Data":{"Id":31,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":21},"Activo":true}}`)
		default:
			http.NotFound(w, r)
		}
	})
	gestor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/document/uploadAnyFormat" {
			http.NotFound(w, r)
			return
		}
		var body []map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("no se pudo decodificar el payload del Gestor: %v", err)
			return
		}
		tipoGestor = int(body[0]["IdTipoDocumento"].(float64))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"Status":"200","res":{"Enlace":"uid-21"}}`)
	})
	configurarHostsDocumentoInformativo(t, crud, gestor)

	_, err := NewDocumentoInformativoService().Cargar(
		context.Background(),
		12,
		tipoCotizaciones,
		models.DocumentoInformativoEntrada{
			Nombre: "anexo.pdf",
			File:   strings.Repeat("A", 1000),
		},
	)
	if err != nil {
		t.Fatalf("Cargar devolvió error: %v", err)
	}
	if tipoPersistido != tipoCotizaciones {
		t.Fatalf("TipoDocumentoId persistido = %d, se esperaba %d", tipoPersistido, tipoCotizaciones)
	}
	if tipoGestor != tipoDocumentoGestorDocumental {
		t.Fatalf("IdTipoDocumento del Gestor = %d, se esperaba %d", tipoGestor, tipoDocumentoGestorDocumental)
	}
}

func TestListarFiltraConElTipoDinámicoDeCotizaciones(t *testing.T) {
	const tipoCotizaciones = 73
	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/mst_solicitud_cotizacion/12":
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
		case "/v1/rel_mst_solicitud_cotizacion_documento":
			_, _ = io.WriteString(w, `{"Success":true,"Data":[
				{"Id":1,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":41,"TipoDocumentoId":73,"Nombre":"informativo.pdf","Enlace":"uid-41","Activo":true},"Activo":true},
				{"Id":2,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":42,"TipoDocumentoId":208,"Nombre":"otro.pdf","Enlace":"uid-42","Activo":true},"Activo":true}
			]}`)
		default:
			http.NotFound(w, r)
		}
	})
	configurarHostsDocumentoInformativo(t, crud, http.NotFoundHandler())

	documentos, err := NewDocumentoInformativoService().Listar(
		context.Background(), 12, tipoCotizaciones)
	if err != nil {
		t.Fatalf("Listar devolvió error: %v", err)
	}
	if len(documentos) != 1 || documentos[0].Id != 41 {
		t.Fatalf("documentos = %#v; se esperaba solo el registro de tipo %d", documentos, tipoCotizaciones)
	}
}

func TestContenidoValidaTipoCotizacionesAntesDeConsultarGestor(t *testing.T) {
	const tipoCotizaciones = 73
	var llamadasGestor atomic.Int32
	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/mst_solicitud_cotizacion/12":
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
		case "/v1/rel_mst_solicitud_cotizacion_documento":
			_, _ = io.WriteString(w, `{"Success":true,"Data":[
				{"Id":1,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":41,"TipoDocumentoId":73,"Nombre":"anexo.pdf","Enlace":"uid-41","Activo":true},"Activo":true}
			]}`)
		default:
			http.NotFound(w, r)
		}
	})
	gestor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadasGestor.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"file":"YQ=="}`)
	})
	configurarHostsDocumentoInformativo(t, crud, gestor)

	archivo, err := NewDocumentoInformativoService().Contenido(
		context.Background(), 12, 41, tipoCotizaciones)
	if err != nil {
		t.Fatalf("Contenido del tipo correcto devolvió error: %v", err)
	}
	if archivo.Nombre != "anexo.pdf" || archivo.File != "YQ==" || llamadasGestor.Load() != 1 {
		t.Fatalf("archivo=%#v, llamadasGestor=%d", archivo, llamadasGestor.Load())
	}

	_, err = NewDocumentoInformativoService().Contenido(context.Background(), 12, 41, 74)
	var documentoErr *DocumentoInformativoError
	if !errors.As(err, &documentoErr) || documentoErr.StatusCode != http.StatusNotFound {
		t.Fatalf("tipo distinto produjo error %v; se esperaba 404", err)
	}
	if llamadasGestor.Load() != 1 {
		t.Fatalf("el Gestor fue consultado con tipo incorrecto; llamadas=%d", llamadasGestor.Load())
	}
}

func TestOperacionesRechazanTipoCotizacionesInvalidoSinLlamarServicios(t *testing.T) {
	var llamadas atomic.Int32
	servicio := NewDocumentoInformativoService()
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadas.Add(1)
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	}))
	defer servidor.Close()
	anterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	if err := beego.AppConfig.Set(claveHostCotizaciones, servidor.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar Cotizaciones: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set(claveHostCotizaciones, anterior) })

	_, listarErr := servicio.Listar(context.Background(), 12, 0)
	_, cargarErr := servicio.Cargar(context.Background(), 12, -1, models.DocumentoInformativoEntrada{})
	_, contenidoErr := servicio.Contenido(context.Background(), 12, 41, 0)
	retirarErr := servicio.Retirar(context.Background(), 12, 41, -1)
	for _, err := range []error{listarErr, cargarErr, contenidoErr, retirarErr} {
		var documentoErr *DocumentoInformativoError
		if !errors.As(err, &documentoErr) || documentoErr.StatusCode != http.StatusBadRequest {
			t.Fatalf("error de tipo inválido = %v; se esperaba 400", err)
		}
	}
	if llamadas.Load() != 0 {
		t.Fatalf("se hicieron %d llamadas externas con tipo inválido", llamadas.Load())
	}
}

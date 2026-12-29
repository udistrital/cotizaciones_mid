package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/udistrital/cotizaciones_mid/models"
)

func TestGestionDocumentalCargaUsaElTipoDelGestorConfigurado(t *testing.T) {
	const tipoDocumentoGestor = 8501
	var tipoRecibido int
	var descripcionRecibida string
	gestor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/document/uploadAnyFormat" {
			http.NotFound(w, r)
			return
		}
		var payload []map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("no se pudo decodificar la carga: %v", err)
			return
		}
		tipoRecibido = int(payload[0]["IdTipoDocumento"].(float64))
		descripcionRecibida = payload[0]["descripcion"].(string)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"Status":"200","res":{"Enlace":"uid-8501"}}`)
	})
	configurarHostsGestionDocumental(t, http.NotFoundHandler(), gestor)
	if err := beego.AppConfig.Set(claveTipoDocumentoGestorCotizaciones, "8501"); err != nil {
		t.Fatalf("no se pudo configurar el tipo documental del Gestor: %v", err)
	}

	enlace, err := NewGestionDocumentalService().CargarEnGestor(
		context.Background(),
		models.GestionDocumentalEntrada{
			Nombre:   "archivo.pdf",
			MimeType: "application/pdf",
			File:     "base64",
		},
		"Descripción del consumidor",
		nil,
	)
	if err != nil {
		t.Fatalf("CargarEnGestor devolvió error: %v", err)
	}
	if enlace != "uid-8501" || tipoRecibido != tipoDocumentoGestor ||
		descripcionRecibida != "Descripción del consumidor" {
		t.Fatalf("enlace=%q, tipo=%d, descripción=%q",
			enlace, tipoRecibido, descripcionRecibida)
	}
}

func TestTipoDocumentoGestorCotizacionesRequiereEnteroPositivo(t *testing.T) {
	anterior, _ := beego.AppConfig.String(claveTipoDocumentoGestorCotizaciones)
	t.Cleanup(func() {
		_ = beego.AppConfig.Set(claveTipoDocumentoGestorCotizaciones, anterior)
	})

	for _, caso := range []struct {
		nombre string
		valor  string
		valido bool
	}{
		{nombre: "configurado", valor: "208", valido: true},
		{nombre: "ausente", valor: "", valido: false},
		{nombre: "no numérico", valor: "abc", valido: false},
		{nombre: "cero", valor: "0", valido: false},
		{nombre: "negativo", valor: "-1", valido: false},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			if err := beego.AppConfig.Set(claveTipoDocumentoGestorCotizaciones, caso.valor); err != nil {
				t.Fatalf("no se pudo configurar el tipo documental del Gestor: %v", err)
			}
			id, err := tipoDocumentoGestorCotizacionesConfigurado()
			if (err == nil) != caso.valido {
				t.Fatalf("validez esperada=%v; id=%d; error=%v", caso.valido, id, err)
			}
			if caso.valido && id != 208 {
				t.Fatalf("id=%d; se esperaba 208", id)
			}
		})
	}
}

func TestGestionDocumentalBuscaAsociacionPorTipoRecibido(t *testing.T) {
	const tipoDocumento = 8501
	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/rel_mst_solicitud_cotizacion_documento" {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"Success":true,"Data":[
			{"Id":1,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":40,"TipoDocumentoId":73,"Nombre":"informativo.pdf","Enlace":"uid-40","Activo":true},"Activo":true},
			{"Id":2,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":41,"TipoDocumentoId":8501,"Nombre":"otro.pdf","Enlace":"uid-41","Activo":true},"Activo":true}
		]}`)
	})
	configurarHostsGestionDocumental(t, crud, http.NotFoundHandler())

	relacion, err := NewGestionDocumentalService().ObtenerAsociacionActiva(
		context.Background(), 12, 41, tipoDocumento)
	if err != nil {
		t.Fatalf("ObtenerAsociacionActiva devolvió error: %v", err)
	}
	if relacion.DocumentoId.Id != 41 ||
		relacion.DocumentoId.TipoDocumento != tipoDocumento {
		t.Fatalf("se devolvió una asociación inesperada: %+v", relacion)
	}
}

func TestCrearReferenciaConfirmaNombrePersistido(t *testing.T) {
	const completo = `{"Success":true,"Data":{"Id":21,"TipoDocumentoId":73,"Nombre":" Anexo Ñandú.pdf ","Enlace":"uid-21","Activo":true}}`
	casos := []struct {
		nombre        string
		post          string
		get           string
		getStatus     int
		exito         bool
		esperaLectura bool
	}{
		{"coincidente exacto", completo, completo, http.StatusOK, true, true},
		{"nombre distinto en POST", `{"Success":true,"Data":{"Id":21,"TipoDocumentoId":73,"Nombre":"otro.pdf","Enlace":"uid-21","Activo":true}}`, completo, http.StatusOK, false, false},
		{"nombre vacío en POST", `{"Success":true,"Data":{"Id":21,"TipoDocumentoId":73,"Nombre":"","Enlace":"uid-21","Activo":true}}`, completo, http.StatusOK, false, false},
		{"nombre ausente en POST", `{"Success":true,"Data":{"Id":21,"TipoDocumentoId":73,"Enlace":"uid-21","Activo":true}}`, completo, http.StatusOK, false, false},
		{"POST incompleto", `{"Success":true,"Data":null}`, completo, http.StatusOK, false, false},
		{"POST sin confirmación", `{"Data":{"Id":21,"TipoDocumentoId":73,"Nombre":" Anexo Ñandú.pdf ","Enlace":"uid-21","Activo":true}}`, completo, http.StatusOK, false, false},
		{"persistencia distinta", completo, `{"Success":true,"Data":{"Id":21,"TipoDocumentoId":73,"Nombre":"otro.pdf","Enlace":"uid-21","Activo":true}}`, http.StatusOK, false, true},
		{"persistencia sin nombre", completo, `{"Success":true,"Data":{"Id":21,"TipoDocumentoId":73,"Enlace":"uid-21","Activo":true}}`, http.StatusOK, false, true},
		{"persistencia vacía", completo, `{"Success":true,"Data":{"Id":21,"TipoDocumentoId":73,"Nombre":"","Enlace":"uid-21","Activo":true}}`, http.StatusOK, false, true},
		{"lectura incompleta", completo, `{"Success":true,"Data":null}`, http.StatusOK, false, true},
		{"lectura sin confirmación", completo, `{"Data":{"Id":21,"TipoDocumentoId":73,"Nombre":" Anexo Ñandú.pdf ","Enlace":"uid-21","Activo":true}}`, http.StatusOK, false, true},
		{"lectura fallida", completo, `{}`, http.StatusInternalServerError, false, true},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			lecturas := 0
			crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/v1/documento":
					_, _ = io.WriteString(w, caso.post)
				case r.Method == http.MethodGet && r.URL.Path == "/v1/documento/21":
					lecturas++
					w.WriteHeader(caso.getStatus)
					_, _ = io.WriteString(w, caso.get)
				default:
					http.NotFound(w, r)
				}
			})
			configurarHostsGestionDocumental(t, crud, http.NotFoundHandler())
			documento, _, err := NewGestionDocumentalService().CrearReferencia(
				context.Background(), 73, " Anexo Ñandú.pdf ", "uid-21")
			if (err == nil) != caso.exito {
				t.Fatalf("éxito esperado=%v, error=%v", caso.exito, err)
			}
			if (lecturas == 1) != caso.esperaLectura {
				t.Fatalf("lecturas=%d, esperaba lectura=%v", lecturas, caso.esperaLectura)
			}
			if caso.exito && (documento.Nombre == nil || *documento.Nombre != " Anexo Ñandú.pdf ") {
				t.Fatalf("nombre persistido inesperado: %+v", documento.Nombre)
			}
		})
	}
}

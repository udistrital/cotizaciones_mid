package services

import (
	"context"
	"net/http"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

func obtenerPropia(solicitud, version int, roles ...string) (models.OfertaDetalle, error) {
	if len(roles) == 0 {
		roles = []string{"PROVEEDOR"}
	}
	return nuevoServicioRegistro(roles...).ObtenerPropia(context.Background(), solicitud, version)
}

func TestObtenerPropiaIncluyeElBorrador(t *testing.T) {
	crud := crudBorradorOferta(t)

	oferta, err := obtenerPropia(35, 0)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if oferta.Id != 500 || oferta.SolicitudId != 35 || oferta.ProveedorId != proveedorDeLaSesion || oferta.InvitacionId != 1 {
		t.Fatalf("asociación inesperada: %+v", oferta)
	}
	if oferta.Version.Id != 600 || oferta.Version.Numero != 1 || !oferta.Version.Vigente ||
		oferta.Version.EstadoCodigo != EstadoPostAplicando ||
		oferta.Version.SoporteCotizacion != "6f1c0000-0000-4000-8000-000000000600" {
		t.Fatalf("versión inesperada: %+v", oferta.Version)
	}
	if len(oferta.Items) != 3 || oferta.Items[0].Id != 701 || len(oferta.Documentos) != 1 || oferta.Documentos[0].Id != 31 {
		t.Fatalf("oferta inesperada: %+v", oferta)
	}
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("la consulta no debe escribir, hizo: %v", escrituras)
	}
}

func TestObtenerPropiaOfertaEnviadaAntesDelCierre(t *testing.T) {
	// RN-29 reserva las ofertas frente al solicitante, no frente a su autor:
	// con la recepción abierta el proveedor ve su oferta enviada.
	crudAjusteOferta(t)

	oferta, err := obtenerPropia(35, 0)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if oferta.Version.Id != 600 || oferta.Version.EstadoCodigo != EstadoPostOfertaEnviada {
		t.Fatalf("versión inesperada: %+v", oferta.Version)
	}
}

func TestObtenerPropiaRechaza(t *testing.T) {
	casos := []struct {
		nombre     string
		solicitud  int
		version    int
		roles      []string
		ajustar    func(*crudRutasFalso)
		estado     int
		mensaje    string
		sinConsult bool
	}{
		{nombre: "solicitud inválida", solicitud: 0, estado: http.StatusBadRequest, mensaje: msgSolicitudIDInvalido, sinConsult: true},
		{nombre: "versión negativa", solicitud: 35, version: -1, estado: http.StatusBadRequest, mensaje: msgVersionIDInvalido, sinConsult: true},
		{nombre: "rol solicitante", solicitud: 35, roles: []string{"JEFE_DEPENDENCIA"},
			estado: http.StatusForbidden, mensaje: msgRolNoAutorizado},
		{nombre: "proveedor no invitado", solicitud: 35, ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaInvitaciones, http.StatusOK, lista())
		}, estado: http.StatusForbidden, mensaje: msgRegistroNoInvitado},
		{nombre: "sin oferta registrada", solicitud: 35, ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaOfertas, http.StatusOK, lista())
		}, estado: http.StatusNotFound, mensaje: msgProveedorSinOfertaRegistrada},
		{nombre: "versión de otra oferta", solicitud: 35, version: 99,
			estado: http.StatusNotFound, mensaje: msgVersionNoEncontrada},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudBorradorOferta(t)
			if c.ajustar != nil {
				c.ajustar(crud)
			}
			_, err := obtenerPropia(c.solicitud, c.version, c.roles...)
			if estadoHTTP(err) != c.estado || mensajeError(err) != c.mensaje {
				t.Fatalf("se esperaba %d %q, llegó %v", c.estado, c.mensaje, err)
			}
			if c.sinConsult && crud.Visitas(rutaCabecera) != 0 {
				t.Fatal("un id inválido no debe consultar el CRUD")
			}
			if escrituras := crud.Escrituras(); len(escrituras) != 0 {
				t.Fatalf("la consulta no debe escribir, hizo: %v", escrituras)
			}
		})
	}
}

func TestObtenerOfertaOcultaElBorradorAlSolicitante(t *testing.T) {
	// Regresión del refactor de armarDetalleOferta: la vista del solicitante
	// sigue tratando el borrador como una oferta no presentada.
	crud := crudBorradorOferta(t)
	crud.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10"))

	_, err := nuevoServicioRegistro("JEFE_DEPENDENCIA").Obtener(context.Background(), 35, proveedorDeLaSesion, 0)
	if estadoHTTP(err) != http.StatusNotFound || mensajeError(err) != msgProveedorSinOferta {
		t.Fatalf("se esperaba 404 %q, llegó %v", msgProveedorSinOferta, err)
	}
}

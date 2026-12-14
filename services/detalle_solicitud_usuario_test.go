package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// comprobarMensajeSolicitud verifica que err sea un SolicitudError con el
// mensaje público indicado. Así la prueba distingue la validación del usuario
// de otros rechazos con el mismo status.
func comprobarMensajeSolicitud(t *testing.T, err error, mensaje string) {
	t.Helper()
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) {
		t.Fatalf("err = %v, se esperaba SolicitudError con mensaje %q", err, mensaje)
	}
	if solicitudErr.Message != mensaje {
		t.Fatalf("mensaje = %q, se esperaba %q", solicitudErr.Message, mensaje)
	}
}

func TestCrearSinUsuarioCreacionResponde400SinConsultarCRUD(t *testing.T) {
	crud, parametros := prepararRegistro(t, estadoBorradorPrueba)

	_, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(map[string]string{"UsuarioCreacionId": ""}))
	comprobarStatus(t, err, http.StatusBadRequest)
	comprobarMensajeSolicitud(t, err, msgUsuarioCreacion)
	if n := visitasTotales(crud) + visitasTotales(parametros); n != 0 {
		t.Fatalf("hubo %d llamadas a los servicios con un cuerpo sin usuario, se esperaban 0", n)
	}
}

func TestCrearUsuarioCreacionNoPositivoResponde400SinConsultarCRUD(t *testing.T) {
	for _, usuario := range []string{"0", "-3"} {
		t.Run("usuario "+usuario, func(t *testing.T) {
			crud, parametros := prepararRegistro(t, estadoBorradorPrueba)

			_, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(map[string]string{"UsuarioCreacionId": usuario}))
			comprobarStatus(t, err, http.StatusBadRequest)
			comprobarMensajeSolicitud(t, err, msgUsuarioCreacion)
			if n := visitasTotales(crud) + visitasTotales(parametros); n != 0 {
				t.Fatalf("hubo %d llamadas a los servicios con un usuario no positivo, se esperaban 0", n)
			}
		})
	}
}

func TestCrearConUsuarioCreacionValidoAceptaElCuerpo(t *testing.T) {
	prepararRegistro(t, estadoBorradorPrueba)

	if _, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(map[string]string{"UsuarioCreacionId": "6635"})); err != nil {
		t.Fatalf("Crear devolvió error con un usuario válido: %v", err)
	}
}

func TestActualizarSinUsuarioModificacionResponde400SinConsultarCRUD(t *testing.T) {
	crud, parametros := prepararItemEditable(t, estadoBorradorPrueba)

	_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(map[string]string{"UsuarioModificacionId": ""}))
	comprobarStatus(t, err, http.StatusBadRequest)
	comprobarMensajeSolicitud(t, err, msgUsuarioModificacion)
	if n := visitasTotales(crud) + visitasTotales(parametros); n != 0 {
		t.Fatalf("hubo %d llamadas a los servicios con un cuerpo sin usuario, se esperaban 0", n)
	}
}

func TestActualizarUsuarioModificacionNoPositivoResponde400SinConsultarCRUD(t *testing.T) {
	for _, usuario := range []string{"0", "-3"} {
		t.Run("usuario "+usuario, func(t *testing.T) {
			crud, parametros := prepararItemEditable(t, estadoBorradorPrueba)

			_, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(map[string]string{"UsuarioModificacionId": usuario}))
			comprobarStatus(t, err, http.StatusBadRequest)
			comprobarMensajeSolicitud(t, err, msgUsuarioModificacion)
			if n := visitasTotales(crud) + visitasTotales(parametros); n != 0 {
				t.Fatalf("hubo %d llamadas a los servicios con un usuario no positivo, se esperaban 0", n)
			}
		})
	}
}

// conUsuarioModificacion agrega UsuarioModificacionId al objeto de ítem del
// CRUD simulado, para probar que la edición reemplaza el valor leído.
func conUsuarioModificacion(itemJSON string, usuario int) string {
	return strings.Replace(itemJSON, `"Activo":true}`, fmt.Sprintf(`"Activo":true,"UsuarioModificacionId":%d}`, usuario), 1)
}

func TestCrearEnviaUsuarioAlItemYALaRelacion(t *testing.T) {
	crud, _ := prepararRegistro(t, estadoBorradorPrueba)

	if _, err := servicioItemsCodigos().Crear(context.Background(), 5, registroValidoJSON(map[string]string{"UsuarioCreacionId": "4417"})); err != nil {
		t.Fatalf("Crear devolvió error: %v", err)
	}
	if usuario := crud.Cuerpo("POST /v1/hist_det_solicitud_cotizacion")["UsuarioCreacionId"]; usuario != float64(4417) {
		t.Fatalf("UsuarioCreacionId del ítem = %v, se esperaba 4417", usuario)
	}
	if usuario := crud.Cuerpo("POST /v1/rel_hist_mst_det_solicitud_cotizacion")["UsuarioCreacionId"]; usuario != float64(4417) {
		t.Fatalf("UsuarioCreacionId de la relación = %v, se esperaba 4417", usuario)
	}
}

func TestActualizarEnviaUsuarioModificacionReemplazandoElLeido(t *testing.T) {
	crud, _ := prepararItemEditable(t, estadoBorradorPrueba)
	crud.Secuencia("GET /v1/hist_det_solicitud_cotizacion/101",
		conUsuarioModificacion(detalleTipoRegistroJSON(101, 7, idBienPrueba, true, "2"), 1111),
		conUsuarioModificacion(detalleTipoRegistroJSON(101, 7, idServicioPrueba, true, "2"), 1111))

	if _, err := servicioItemsCodigos().Actualizar(context.Background(), 5, 101, edicionValidaJSON(map[string]string{"UsuarioModificacionId": "4417"})); err != nil {
		t.Fatalf("Actualizar devolvió error: %v", err)
	}
	if usuario := crud.Cuerpo("PUT /v1/hist_det_solicitud_cotizacion/101")["UsuarioModificacionId"]; usuario != float64(4417) {
		t.Fatalf("UsuarioModificacionId del ítem = %v, se esperaba 4417 en lugar del valor leído 1111", usuario)
	}
}

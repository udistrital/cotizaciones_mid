package services

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func prepararSolicitanteRespuesta(t *testing.T) *crudRutasFalso {
	t.Helper()

	falso := prepararAutorizacionObservaciones(t, 500, 500)

	falso.Responder(
		"GET /v1/solicitud_cotizacion_observacion_proveedor/901",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":901,"Activo":true,"Texto":"Observación de prueba","RelSolicitudCotizacionProveedorId":{"Id":700},"HistMstSolicitudCotizacionId":{"Id":900}}}`,
	)

	falso.Responder(
		"GET /v1/hist_mst_solicitud_cotizacion/900",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":900,"MstSolicitudCotizacionId":{"Id":500},"ResponsableTerceroId":25}}`,
	)

	return falso
}

func contextoRespuestaObservacion() context.Context {
	return context.WithValue(
		context.Background(),
		"Authorization",
		"Bearer token-prueba-112",
	)
}

func TestRegistrarRespuestaObservacionAutenticada(t *testing.T) {
	falso := prepararSolicitanteRespuesta(t)

	falso.Responder(
		"GET /v1/solicitud_cotizacion_observacion_proveedor_respuesta/",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[],"Total":0}`,
	)

	falso.Responder(
		"POST /v1/solicitud_cotizacion_observacion_proveedor_respuesta/",
		http.StatusOK,
		`{"Id":902,"Activo":true}`,
	)

	var respuesta map[string]any

	ok, status, err := RegistrarRespuestaObservacion(
		contextoRespuestaObservacion(),
		901,
		`<script>alert("x")</script><p>Respuesta de prueba</p>`,
		&respuesta,
	)

	if err != nil {
		t.Fatalf("error inesperado al registrar respuesta: %v", err)
	}
	if !ok || status != http.StatusOK {
		t.Fatalf("resultado inesperado: ok=%v status=%d", ok, status)
	}

	clave := "POST /v1/solicitud_cotizacion_observacion_proveedor_respuesta/"
	if falso.Visitas(clave) != 1 {
		t.Fatalf("se esperaba una petición POST; recibidas: %d", falso.Visitas(clave))
	}

	payload := falso.Cuerpo(clave)
	if payload == nil {
		t.Fatal("no se recibió el payload de la respuesta")
	}

	if payload["Activo"] != true {
		t.Errorf("Activo debería ser true; recibido %v", payload["Activo"])
	}
	if payload["UsuarioCreacionId"] != float64(25) {
		t.Errorf("UsuarioCreacionId esperado 25; recibido %v", payload["UsuarioCreacionId"])
	}

	observacion, okObservacion := payload["ObservacionId"].(map[string]any)
	if !okObservacion || observacion["Id"] != float64(901) {
		t.Errorf("ObservacionId inesperado: %v", payload["ObservacionId"])
	}

	texto, okTexto := payload["Texto"].(string)
	if !okTexto {
		t.Fatal("el campo Texto no llegó como cadena")
	}
	if strings.Contains(strings.ToLower(texto), "<script") {
		t.Errorf("el contenido no fue sanitizado: %s", texto)
	}
	if !strings.Contains(texto, "Respuesta de prueba") {
		t.Errorf("se perdió el contenido válido: %s", texto)
	}
}

func TestRegistrarRespuestaObservacionRechazaDuplicada(t *testing.T) {
	falso := prepararSolicitanteRespuesta(t)

	claveConsulta := "GET /v1/solicitud_cotizacion_observacion_proveedor_respuesta/"
	falso.Responder(
		claveConsulta,
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":902,"Activo":true,"Texto":"Respuesta existente","ObservacionId":{"Id":901}}],"Total":1}`,
	)

	clavePost := "POST /v1/solicitud_cotizacion_observacion_proveedor_respuesta/"
	var respuesta map[string]any

	ok, status, err := RegistrarRespuestaObservacion(
		contextoRespuestaObservacion(),
		901,
		"Segunda respuesta",
		&respuesta,
	)

	if ok {
		t.Fatal("no debería permitir registrar una segunda respuesta activa")
	}
	if status != http.StatusConflict {
		t.Fatalf("status esperado 409; recibido %d; error: %v", status, err)
	}
	if err == nil {
		t.Fatal("se esperaba un error por respuesta duplicada")
	}
	if falso.Visitas(claveConsulta) != 1 {
		t.Errorf("se esperaba una consulta GET; recibidas: %d", falso.Visitas(claveConsulta))
	}
	if falso.Visitas(clavePost) != 0 {
		t.Errorf("no debería ejecutarse POST; recibidas: %d", falso.Visitas(clavePost))
	}
}

func TestListarRespuestasObservacionFiltraActivas(t *testing.T) {
	falso := prepararSolicitanteRespuesta(t)

	clave := "GET /v1/solicitud_cotizacion_observacion_proveedor_respuesta/"
	falso.Responder(
		clave,
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":902,"Activo":true,"Texto":"Respuesta de prueba","UsuarioCreacionId":25,"ObservacionId":{"Id":901}}]}`,
	)

	var respuesta struct {
		Data []RespuestaObservacionProveedor `json:"Data"`
	}

	ok, status, err := ListarRespuestasObservacion(
		contextoRespuestaObservacion(),
		901,
		&respuesta,
	)
	if err != nil {
		t.Fatalf("error inesperado al listar respuestas: %v", err)
	}
	if !ok || status != http.StatusOK {
		t.Fatalf("resultado inesperado: ok=%v status=%d", ok, status)
	}
	if len(respuesta.Data) != 1 || respuesta.Data[0].Id != 902 {
		t.Fatalf("respuestas inesperadas: %+v", respuesta.Data)
	}

	consulta := falso.Consulta(clave)
	if consulta == nil {
		t.Fatal("no se registraron los parámetros de consulta")
	}

	if got := consulta.Get("query"); got != "ObservacionId.Id:901,Activo:true" {
		t.Errorf("query inesperado: %q", got)
	}
	if got := consulta.Get("sortby"); got != "FechaCreacion" {
		t.Errorf("sortby inesperado: %q", got)
	}
	if got := consulta.Get("order"); got != "asc" {
		t.Errorf("order inesperado: %q", got)
	}
	if got := consulta.Get("limit"); got != "0" {
		t.Errorf("limit inesperado: %q", got)
	}
}

func TestEditarRespuestaObservacionActualizaRespuestaActiva(t *testing.T) {
	falso := prepararSolicitanteRespuesta(t)

	claveConsulta := "GET /v1/solicitud_cotizacion_observacion_proveedor_respuesta/"
	falso.Responder(
		claveConsulta,
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":902,"Activo":true,"Texto":"Respuesta anterior","UsuarioCreacionId":25,"ObservacionId":{"Id":901}}],"Total":1}`,
	)

	clavePut := "PUT /v1/solicitud_cotizacion_observacion_proveedor_respuesta/902"
	falso.Responder(
		clavePut,
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":902,"Activo":true,"Texto":"Respuesta actualizada"}}`,
	)

	var respuesta map[string]any

	ok, status, err := EditarRespuestaObservacion(
		contextoRespuestaObservacion(),
		901,
		`<p>Respuesta actualizada</p>`,
		&respuesta,
	)
	if err != nil {
		t.Fatalf("error inesperado al editar respuesta: %v", err)
	}
	if !ok || status != http.StatusOK {
		t.Fatalf("resultado inesperado: ok=%v status=%d", ok, status)
	}

	if falso.Visitas(claveConsulta) != 1 {
		t.Errorf("se esperaba una consulta GET; recibidas: %d", falso.Visitas(claveConsulta))
	}
	if falso.Visitas(clavePut) != 1 {
		t.Errorf("se esperaba una petición PUT; recibidas: %d", falso.Visitas(clavePut))
	}

	payload := falso.Cuerpo(clavePut)
	if payload == nil {
		t.Fatal("no se recibió el payload de actualización")
	}

	texto, okTexto := payload["Texto"].(string)
	if !okTexto {
		t.Fatal("el campo Texto no llegó como cadena")
	}
	if !strings.Contains(texto, "Respuesta actualizada") {
		t.Errorf("se perdió el contenido actualizado: %s", texto)
	}
	if strings.Contains(strings.ToLower(texto), "<script") {
		t.Errorf("el contenido no fue sanitizado: %s", texto)
	}
}

func TestEditarRespuestaObservacionSinRespuestaActiva(t *testing.T) {
	falso := prepararSolicitanteRespuesta(t)

	falso.Responder(
		"GET /v1/solicitud_cotizacion_observacion_proveedor_respuesta/",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[],"Total":0}`,
	)

	var respuesta map[string]any

	ok, status, err := EditarRespuestaObservacion(
		contextoRespuestaObservacion(),
		901,
		"Respuesta actualizada",
		&respuesta,
	)

	if ok {
		t.Fatal("no debería permitir editar una respuesta inexistente")
	}
	if status != http.StatusNotFound {
		t.Fatalf("status esperado 404; recibido %d; error: %v", status, err)
	}
	if err == nil {
		t.Fatal("se esperaba un error por ausencia de respuesta activa")
	}
}

func TestEditarRespuestaObservacionConRespuestasDuplicadas(t *testing.T) {
	falso := prepararSolicitanteRespuesta(t)

	falso.Responder(
		"GET /v1/solicitud_cotizacion_observacion_proveedor_respuesta/",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":902,"Activo":true,"Texto":"Primera respuesta","ObservacionId":{"Id":901}},{"Id":903,"Activo":true,"Texto":"Segunda respuesta","ObservacionId":{"Id":901}}],"Total":2}`,
	)

	var respuesta map[string]any

	ok, status, err := EditarRespuestaObservacion(
		contextoRespuestaObservacion(),
		901,
		"Respuesta actualizada",
		&respuesta,
	)

	if ok {
		t.Fatal("no debería permitir editar cuando existen respuestas duplicadas")
	}
	if status != http.StatusConflict {
		t.Fatalf("status esperado 409; recibido %d; error: %v", status, err)
	}
	if err == nil {
		t.Fatal("se esperaba un error por respuestas duplicadas")
	}

	if falso.Visitas("PUT /v1/solicitud_cotizacion_observacion_proveedor_respuesta/902") != 0 {
		t.Fatal("no debería ejecutarse PUT cuando existen respuestas duplicadas")
	}
}

func TestRegistrarRespuestaObservacionUsuarioNoAutorizado(t *testing.T) {
	falso := prepararSolicitanteRespuesta(t)

	falso.Responder(
		"GET /v1/tercero",
		http.StatusOK,
		`[{"Id":26,"Activo":true,"UsuarioWSO2":"sub-prueba"}]`,
	)

	clavePost := "POST /v1/solicitud_cotizacion_observacion_proveedor_respuesta/"

	var respuesta map[string]any

	ok, status, err := RegistrarRespuestaObservacion(
		contextoRespuestaObservacion(),
		901,
		"Respuesta no autorizada",
		&respuesta,
	)

	if ok {
		t.Fatal("no debería permitir registrar respuestas a un tercero no autorizado")
	}
	if status != http.StatusForbidden {
		t.Fatalf("status esperado 403; recibido %d; error: %v", status, err)
	}
	if err == nil {
		t.Fatal("se esperaba un error de autorización")
	}
	if falso.Visitas(clavePost) != 0 {
		t.Fatal("no debería ejecutarse POST para un usuario no autorizado")
	}
}

func TestEditarRespuestaObservacionSolicitanteDistintoDelAutor(t *testing.T) {
	falso := prepararSolicitanteRespuesta(t)

	claveConsulta := "GET /v1/solicitud_cotizacion_observacion_proveedor_respuesta/"
	falso.Responder(
		claveConsulta,
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":902,"Activo":true,"Texto":"Respuesta original","UsuarioCreacionId":26,"ObservacionId":{"Id":901}}],"Total":1}`,
	)

	clavePut := "PUT /v1/solicitud_cotizacion_observacion_proveedor_respuesta/902"
	falso.Responder(
		clavePut,
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":902,"Activo":true,"Texto":"Respuesta editada"}}`,
	)

	var respuesta map[string]any

	ok, status, err := EditarRespuestaObservacion(
		contextoRespuestaObservacion(),
		901,
		"Respuesta editada por el solicitante",
		&respuesta,
	)

	if err != nil {
		t.Fatalf("no debería rechazarse la edición: %v", err)
	}
	if !ok || status != http.StatusOK {
		t.Fatalf("se esperaba edición permitida; ok=%v status=%d", ok, status)
	}
	if falso.Visitas(clavePut) != 1 {
		t.Fatalf("se esperaba una petición PUT; recibidas: %d", falso.Visitas(clavePut))
	}
}

func TestRegistrarRespuestaObservacionRechazaContenidoVacio(t *testing.T) {
	falso := prepararSolicitanteRespuesta(t)

	casos := []struct {
		nombre    string
		contenido string
	}{
		{
			nombre:    "solo espacios",
			contenido: "   ",
		},
		{
			nombre:    "contenido eliminado por sanitización",
			contenido: `<script>alert("x")</script>`,
		},
	}

	clavePost := "POST /v1/solicitud_cotizacion_observacion_proveedor_respuesta/"

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			ok, status, err := RegistrarRespuestaObservacion(
				contextoRespuestaObservacion(),
				901,
				caso.contenido,
				nil,
			)

			if ok {
				t.Fatal("no debería permitirse registrar contenido vacío")
			}
			if status != http.StatusBadRequest {
				t.Fatalf("status esperado 400; recibido %d; error: %v", status, err)
			}
			if err == nil {
				t.Fatal("se esperaba un error por contenido vacío")
			}
		})
	}

	if falso.Visitas(clavePost) != 0 {
		t.Fatal("no debería ejecutarse POST para contenido vacío")
	}
}

package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

func TestRegistrarActividadEconomicaExitosa(t *testing.T) {
	crud := nuevoCRUDRutasFalso()

	crud.Responder(
		"GET /v1/mst_solicitud_cotizacion/9428",
		http.StatusOK,
		mstJSON(9428, true),
	)

	crud.Responder(
		"GET /v1/hist_mst_solicitud_cotizacion",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":100,"EstadoId":1}],"Total":1}`,
	)

	crud.Responder(
		"GET /v1/solicitud_cotizacion_actividad_economica",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[],"Total":0}`,
	)

	crud.Responder(
		"POST /v1/solicitud_cotizacion_actividad_economica",
		http.StatusCreated,
		`{"Success":true,"Status":"201","Data":{"Id":55,"ActividadEconomicaId":123,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true}}`,
	)

	nuevoCRUDRutas(t, crud)

	parametros := &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":{"Id":123,"Activo":true,"TipoParametroId":{"CodigoAbreviacion":"CIIU"}}}`,
	}
	nuevoParametrosFalso(t, parametros)

	servicio := NewActividadEconomicaService(
		configPrueba(),
		&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
	)

	resultado, err := servicio.Registrar(
		context.Background(),
		9428,
		models.ActividadEconomicaEntrada{ActividadEconomicaId: 123},
	)
	if err != nil {
		t.Fatalf("Registrar devolvió un error inesperado: %v", err)
	}

	esperado := models.ActividadEconomica{
		Id:                    55,
		SolicitudCotizacionId: 9428,
		ActividadEconomicaId:  123,
		Activo:                true,
	}

	if resultado != esperado {
		t.Fatalf("resultado = %+v; se esperaba %+v", resultado, esperado)
	}

	payload := crud.Cuerpo("POST /v1/solicitud_cotizacion_actividad_economica")
	if payload["ActividadEconomicaId"] != float64(123) {
		t.Fatalf("ActividadEconomicaId enviado incorrectamente: %v", payload)
	}

	relacion, ok := payload["MstSolicitudCotizacionId"].(map[string]any)
	if !ok || relacion["Id"] != float64(9428) {
		t.Fatalf("MstSolicitudCotizacionId incorrecto: %v", payload)
	}

	if payload["Activo"] != true {
		t.Fatalf("Activo enviado incorrectamente: %v", payload)
	}

	if len(crud.Escrituras()) != 1 {
		t.Fatalf("se esperaban 1 escritura; se recibieron %d", len(crud.Escrituras()))
	}

	// Verifica que la consulta individual del parámetro haya ocurrido.
	if parametros.llamadas != 1 {
		t.Fatalf("consultas a Parámetros = %d; se esperaba 1", parametros.llamadas)
	}

	// Comprueba que el payload sea serializable.
	if _, err := json.Marshal(payload); err != nil {
		t.Fatalf("payload no serializable: %v", err)
	}
}

func TestRegistrarActividadEconomicaDuplicada(t *testing.T) {
	crud := nuevoCRUDRutasFalso()

	crud.Responder(
		"GET /v1/mst_solicitud_cotizacion/9428",
		http.StatusOK,
		mstJSON(9428, true),
	)
	crud.Responder(
		"GET /v1/hist_mst_solicitud_cotizacion",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":100,"EstadoId":1}],"Total":1}`,
	)
	crud.Responder(
		"GET /v1/solicitud_cotizacion_actividad_economica",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":55,"ActividadEconomicaId":123,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true}],"Total":1}`,
	)

	nuevoCRUDRutas(t, crud)

	parametros := &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":{"Id":123,"Activo":true,"TipoParametroId":{"CodigoAbreviacion":"CIIU"}}}`,
	}
	nuevoParametrosFalso(t, parametros)

	servicio := NewActividadEconomicaService(
		configPrueba(),
		&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
	)

	_, err := servicio.Registrar(
		context.Background(),
		9428,
		models.ActividadEconomicaEntrada{ActividadEconomicaId: 123},
	)

	var actividadErr *ActividadEconomicaError
	if !errors.As(err, &actividadErr) {
		t.Fatalf("se esperaba ActividadEconomicaError; se obtuvo %T: %v", err, err)
	}

	if actividadErr.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d; se esperaba %d", actividadErr.StatusCode, http.StatusConflict)
	}

	if actividadErr.Message != "La actividad económica ya está asociada a la solicitud" {
		t.Fatalf("mensaje inesperado: %s", actividadErr.Message)
	}

	if len(crud.Escrituras()) != 0 {
		t.Fatalf("no debía realizar escrituras; se recibieron: %v", crud.Escrituras())
	}
}

func TestListarActividadesEconomicasActivas(t *testing.T) {
	crud := nuevoCRUDRutasFalso()

	crud.Responder(
		"GET /v1/mst_solicitud_cotizacion/9428",
		http.StatusOK,
		mstJSON(9428, true),
	)
	crud.Responder(
		"GET /v1/solicitud_cotizacion_actividad_economica",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[
			{"Id":55,"ActividadEconomicaId":123,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true},
			{"Id":56,"ActividadEconomicaId":456,"MstSolicitudCotizacionId":{"Id":9428},"Activo":false},
			{"Id":57,"ActividadEconomicaId":789,"MstSolicitudCotizacionId":{"Id":9999},"Activo":true}
		],"Total":3}`,
	)

	nuevoCRUDRutas(t, crud)

	servicio := NewActividadEconomicaService(
		configPrueba(),
		&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
	)

	resultado, err := servicio.ListarActivos(context.Background(), 9428)
	if err != nil {
		t.Fatalf("ListarActivos devolvió un error inesperado: %v", err)
	}

	if len(resultado) != 1 {
		t.Fatalf("se recibieron %d actividades; se esperaba 1: %+v", len(resultado), resultado)
	}

	esperado := models.ActividadEconomica{
		Id:                    55,
		SolicitudCotizacionId: 9428,
		ActividadEconomicaId:  123,
		Activo:                true,
	}

	if resultado[0] != esperado {
		t.Fatalf("resultado = %+v; se esperaba %+v", resultado[0], esperado)
	}
}

func TestRegistrarRechazaParametroQueNoEsCIIUActivo(t *testing.T) {
	casos := []struct {
		nombre string
		cuerpo string
	}{
		{
			nombre: "actividad inactiva",
			cuerpo: `{"Success":true,"Status":"200","Data":{"Id":123,"Activo":false,"TipoParametroId":{"CodigoAbreviacion":"CIIU"}}}`,
		},
		{
			nombre: "tipo diferente de CIIU",
			cuerpo: `{"Success":true,"Status":"200","Data":{"Id":123,"Activo":true,"TipoParametroId":{"CodigoAbreviacion":"OTRO"}}}`,
		},
		{
			nombre: "tipo de parámetro ausente",
			cuerpo: `{"Success":true,"Status":"200","Data":{"Id":123,"Activo":true,"TipoParametroId":null}}`,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			crud := nuevoCRUDRutasFalso()
			crud.Responder(
				"GET /v1/mst_solicitud_cotizacion/9428",
				http.StatusOK,
				mstJSON(9428, true),
			)
			crud.Responder(
				"GET /v1/hist_mst_solicitud_cotizacion",
				http.StatusOK,
				`{"Success":true,"Status":"200","Data":[{"Id":100,"EstadoId":1}],"Total":1}`,
			)

			nuevoCRUDRutas(t, crud)

			parametros := &parametrosFalso{
				status: http.StatusOK,
				cuerpo: caso.cuerpo,
			}
			nuevoParametrosFalso(t, parametros)

			servicio := NewActividadEconomicaService(
				configPrueba(),
				&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
			)

			_, err := servicio.Registrar(
				context.Background(),
				9428,
				models.ActividadEconomicaEntrada{ActividadEconomicaId: 123},
			)

			var actividadErr *ActividadEconomicaError
			if !errors.As(err, &actividadErr) {
				t.Fatalf("se esperaba ActividadEconomicaError; se obtuvo %T: %v", err, err)
			}
			if actividadErr.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d; se esperaba %d", actividadErr.StatusCode, http.StatusBadRequest)
			}
			if len(crud.Escrituras()) != 0 {
				t.Fatalf("no debía registrar la actividad: %v", crud.Escrituras())
			}
		})
	}
}

func TestRegistrarActividadEconomicaRechazaIdentificadoresInvalidos(t *testing.T) {
	casos := []struct {
		nombre      string
		solicitudID int
		actividadID int
	}{
		{"solicitud cero", 0, 123},
		{"solicitud negativa", -1, 123},
		{"actividad cero", 9428, 0},
		{"actividad negativa", 9428, -1},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			crud := nuevoCRUDRutasFalso()
			nuevoCRUDRutas(t, crud)

			servicio := NewActividadEconomicaService(
				configPrueba(),
				&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
			)

			_, err := servicio.Registrar(
				context.Background(),
				caso.solicitudID,
				models.ActividadEconomicaEntrada{
					ActividadEconomicaId: caso.actividadID,
				},
			)

			var actividadErr *ActividadEconomicaError
			if !errors.As(err, &actividadErr) {
				t.Fatalf("se esperaba ActividadEconomicaError; se obtuvo %T: %v", err, err)
			}

			if actividadErr.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d; se esperaba %d",
					actividadErr.StatusCode, http.StatusBadRequest)
			}

			if len(crud.Escrituras()) != 0 {
				t.Fatalf("no debía realizar escrituras: %v", crud.Escrituras())
			}

			if crud.Visitas("GET /v1/mst_solicitud_cotizacion/9428") != 0 {
				t.Fatal("no se debía consultar el CRUD con identificadores inválidos")
			}
		})
	}
}

func TestRegistrarActividadEconomicaRechazaSolicitudInexistenteOInactiva(t *testing.T) {
	casos := []struct {
		nombre string
		estado int
		cuerpo string
	}{
		{
			nombre: "solicitud inexistente",
			estado: http.StatusNotFound,
		},
		{
			nombre: "solicitud inactiva",
			estado: http.StatusOK,
			cuerpo: mstJSON(9428, false),
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			crud := nuevoCRUDRutasFalso()
			crud.Responder(
				"GET /v1/mst_solicitud_cotizacion/9428",
				caso.estado,
				caso.cuerpo,
			)
			nuevoCRUDRutas(t, crud)

			parametros := &parametrosFalso{
				status: http.StatusOK,
				cuerpo: `{"Success":true,"Status":"200","Data":{"Id":123,"Activo":true,"TipoParametroId":{"CodigoAbreviacion":"CIIU"}}}`,
			}
			nuevoParametrosFalso(t, parametros)

			servicio := NewActividadEconomicaService(
				configPrueba(),
				&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
			)

			_, err := servicio.Registrar(
				context.Background(),
				9428,
				models.ActividadEconomicaEntrada{
					ActividadEconomicaId: 123,
				},
			)

			var documentoErr *DocumentoRequeridoError
			if !errors.As(err, &documentoErr) {
				t.Fatalf("se esperaba DocumentoRequeridoError; se obtuvo %T: %v", err, err)
			}

			if documentoErr.StatusCode != http.StatusNotFound {
				t.Fatalf("status = %d; se esperaba %d",
					documentoErr.StatusCode, http.StatusNotFound)
			}

			if len(crud.Escrituras()) != 0 {
				t.Fatalf("no debía realizar escrituras: %v", crud.Escrituras())
			}

			if crud.Visitas("GET /v1/hist_mst_solicitud_cotizacion") != 0 {
				t.Fatal("no debía consultar el historial de la solicitud")
			}

			if parametros.llamadas != 0 {
				t.Fatalf("no debía consultar parámetros; llamadas = %d", parametros.llamadas)
			}
		})
	}
}

func TestRegistrarActividadEconomicaRechazaRespuestaCRUDInconsistente(t *testing.T) {
	casos := []struct {
		nombre    string
		respuesta string
	}{
		{
			nombre:    "actividad económica diferente",
			respuesta: `{"Success":true,"Status":"201","Data":{"Id":55,"ActividadEconomicaId":456,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true}}`,
		},
		{
			nombre:    "solicitud diferente",
			respuesta: `{"Success":true,"Status":"201","Data":{"Id":55,"ActividadEconomicaId":123,"MstSolicitudCotizacionId":{"Id":9999},"Activo":true}}`,
		},
		{
			nombre:    "registro inactivo",
			respuesta: `{"Success":true,"Status":"201","Data":{"Id":55,"ActividadEconomicaId":123,"MstSolicitudCotizacionId":{"Id":9428},"Activo":false}}`,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			crud := nuevoCRUDRutasFalso()
			crud.Responder(
				"GET /v1/mst_solicitud_cotizacion/9428",
				http.StatusOK,
				mstJSON(9428, true),
			)
			crud.Responder(
				"GET /v1/hist_mst_solicitud_cotizacion",
				http.StatusOK,
				`{"Success":true,"Status":"200","Data":[{"Id":100,"EstadoId":1}],"Total":1}`,
			)
			crud.Responder(
				"GET /v1/solicitud_cotizacion_actividad_economica",
				http.StatusOK,
				`{"Success":true,"Status":"200","Data":[],"Total":0}`,
			)
			crud.Responder(
				"POST /v1/solicitud_cotizacion_actividad_economica",
				http.StatusCreated,
				caso.respuesta,
			)

			nuevoCRUDRutas(t, crud)

			parametros := &parametrosFalso{
				status: http.StatusOK,
				cuerpo: `{"Success":true,"Status":"200","Data":{"Id":123,"Activo":true,"TipoParametroId":{"CodigoAbreviacion":"CIIU"}}}`,
			}
			nuevoParametrosFalso(t, parametros)

			servicio := NewActividadEconomicaService(
				configPrueba(),
				&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
			)

			_, err := servicio.Registrar(
				context.Background(),
				9428,
				models.ActividadEconomicaEntrada{ActividadEconomicaId: 123},
			)

			var actividadErr *ActividadEconomicaError
			if !errors.As(err, &actividadErr) {
				t.Fatalf("se esperaba ActividadEconomicaError; se obtuvo %T: %v", err, err)
			}
			if actividadErr.StatusCode != http.StatusBadGateway {
				t.Fatalf("status = %d; se esperaba %d",
					actividadErr.StatusCode, http.StatusBadGateway)
			}
			if len(crud.Escrituras()) != 1 {
				t.Fatalf("se esperaba una escritura al CRUD; se recibieron %d", len(crud.Escrituras()))
			}
		})
	}
}

package services

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

func parametroSNIESFalso() *parametrosFalso {
	return &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":{"Id":8321,"Activo":true,"TipoParametroId":{"CodigoAbreviacion":"AGRO_VET_AFINES","AreaTipoId":{"CodigoAbreviacion":"SNIES"}}}}`,
	}
}

func rutasSolicitudEditable(crud *crudRutasFalso, solicitudID int) {
	crud.Responder(
		"GET /v1/mst_solicitud_cotizacion/"+itoa(solicitudID),
		http.StatusOK,
		mstJSON(solicitudID, true),
	)
	crud.Responder(
		"GET /v1/hist_mst_solicitud_cotizacion",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":100,"EstadoId":1}],"Total":1}`,
	)
}

func TestRegistrarNucleoBasicoExitoso(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	rutasSolicitudEditable(crud, 9428)
	crud.Responder(
		"GET /v1/solicitud_cotizacion_nucleo_basico",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[],"Total":0}`,
	)
	crud.Responder(
		"POST /v1/solicitud_cotizacion_nucleo_basico",
		http.StatusCreated,
		`{"Success":true,"Status":"201","Data":{"Id":55,"NucleoBasicoId":8321,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true}}`,
	)
	nuevoCRUDRutas(t, crud)

	parametros := parametroSNIESFalso()
	nuevoParametrosFalso(t, parametros)

	servicio := NewNucleoBasicoService(
		configPrueba(),
		&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
	)

	resultado, err := servicio.Registrar(
		context.Background(),
		9428,
		models.NucleoBasicoEntrada{NucleoBasicoId: 8321},
	)
	if err != nil {
		t.Fatalf("Registrar devolvió error inesperado: %v", err)
	}
	esperado := models.NucleoBasico{
		Id:                    55,
		SolicitudCotizacionId: 9428,
		NucleoBasicoId:        8321,
		Activo:                true,
	}
	if resultado != esperado {
		t.Fatalf("resultado = %+v; se esperaba %+v", resultado, esperado)
	}
	payload := crud.Cuerpo("POST /v1/solicitud_cotizacion_nucleo_basico")
	if payload["NucleoBasicoId"] != float64(8321) {
		t.Fatalf("NucleoBasicoId incorrecto: %v", payload)
	}
	relacion, ok := payload["MstSolicitudCotizacionId"].(map[string]any)
	if !ok || relacion["Id"] != float64(9428) || payload["Activo"] != true {
		t.Fatalf("payload incorrecto: %v", payload)
	}
	if len(crud.Escrituras()) != 1 {
		t.Fatalf("escrituras = %d; se esperaba 1", len(crud.Escrituras()))
	}
}

func TestRegistrarNucleoBasicoDuplicado(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	rutasSolicitudEditable(crud, 9428)
	crud.Responder(
		"GET /v1/solicitud_cotizacion_nucleo_basico",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":55,"NucleoBasicoId":8321,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true}],"Total":1}`,
	)
	nuevoCRUDRutas(t, crud)
	nuevoParametrosFalso(t, parametroSNIESFalso())

	servicio := NewNucleoBasicoService(
		configPrueba(),
		&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
	)
	_, err := servicio.Registrar(
		context.Background(), 9428, models.NucleoBasicoEntrada{NucleoBasicoId: 8321},
	)
	var nucleoErr *NucleoBasicoError
	if !errors.As(err, &nucleoErr) || nucleoErr.StatusCode != http.StatusConflict {
		t.Fatalf("se esperaba conflicto 409; se obtuvo %T: %v", err, err)
	}
	if len(crud.Escrituras()) != 0 {
		t.Fatalf("no debía escribir; escrituras: %v", crud.Escrituras())
	}
}

func TestRegistrarNucleoRechazaParametroNoSNIES(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	rutasSolicitudEditable(crud, 9428)
	nuevoCRUDRutas(t, crud)
	nuevoParametrosFalso(t, &parametrosFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":{"Id":123,"Activo":true,"TipoParametroId":{"CodigoAbreviacion":"CIIU","AreaTipoId":{"CodigoAbreviacion":"P_TIPO_PARAMETRO"}}}}`,
	})

	servicio := NewNucleoBasicoService(
		configPrueba(),
		&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
	)
	_, err := servicio.Registrar(
		context.Background(), 9428, models.NucleoBasicoEntrada{NucleoBasicoId: 123},
	)
	var nucleoErr *NucleoBasicoError
	if !errors.As(err, &nucleoErr) || nucleoErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("se esperaba 400; se obtuvo %T: %v", err, err)
	}
}

func TestListarNucleosBasicosActivosFiltraInactivosYAjenos(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/mst_solicitud_cotizacion/9428", http.StatusOK, mstJSON(9428, true))
	crud.Responder("GET /v1/solicitud_cotizacion_nucleo_basico", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[
			{"Id":55,"NucleoBasicoId":8321,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true},
			{"Id":56,"NucleoBasicoId":8322,"MstSolicitudCotizacionId":{"Id":9428},"Activo":false},
			{"Id":57,"NucleoBasicoId":8323,"MstSolicitudCotizacionId":{"Id":9999},"Activo":true}
		],"Total":3}`)
	nuevoCRUDRutas(t, crud)

	servicio := NewNucleoBasicoService(
		configPrueba(),
		&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
	)
	resultado, err := servicio.ListarActivos(context.Background(), 9428)
	if err != nil {
		t.Fatalf("ListarActivos devolvió error: %v", err)
	}
	if len(resultado) != 1 || resultado[0].Id != 55 || resultado[0].NucleoBasicoId != 8321 {
		t.Fatalf("resultado inesperado: %+v", resultado)
	}
}

func TestEliminarNucleoBasicoExitoso(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	rutasSolicitudEditable(crud, 9428)
	crud.Responder("GET /v1/solicitud_cotizacion_nucleo_basico/55", http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":55,"NucleoBasicoId":8321,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true}}`)
	crud.Responder("DELETE /v1/solicitud_cotizacion_nucleo_basico/55", http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":55,"NucleoBasicoId":8321,"MstSolicitudCotizacionId":{"Id":9428},"Activo":false}}`)
	nuevoCRUDRutas(t, crud)

	servicio := NewNucleoBasicoService(
		configPrueba(),
		&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
	)
	resultado, err := servicio.Eliminar(context.Background(), 9428, 55)
	if err != nil {
		t.Fatalf("Eliminar devolvió error: %v", err)
	}
	if resultado.Id != 55 || resultado.Activo {
		t.Fatalf("resultado inesperado: %+v", resultado)
	}
}

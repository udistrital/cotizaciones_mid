package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

func nuevoHostCRUDBusqueda(t *testing.T, clave string, crud *crudRutasFalso) {
	t.Helper()

	srv := httptest.NewServer(crud)
	t.Cleanup(srv.Close)

	anterior, _ := beego.AppConfig.String(clave)
	if err := beego.AppConfig.Set(clave, srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar %s: %v", clave, err)
	}
	t.Cleanup(func() {
		_ = beego.AppConfig.Set(clave, anterior)
	})
}

func TestBuscarProveedoresCoincidentesSinDuplicados(t *testing.T) {
	cotizaciones := nuevoCRUDRutasFalso()
	cotizaciones.Responder(
		"GET /v1/mst_solicitud_cotizacion/9428",
		http.StatusOK,
		mstJSON(9428, true),
	)
	cotizaciones.Responder(
		"GET /v1/solicitud_cotizacion_actividad_economica",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[
			{"Id":55,"ActividadEconomicaId":123,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true},
			{"Id":56,"ActividadEconomicaId":456,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true}
		],"Total":2}`,
	)
	nuevoCRUDRutas(t, cotizaciones)

	proveedores := nuevoCRUDRutasFalso()
	proveedores.Responder(
		"GET /v1/actividad_economica_proveedor",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":[
			{"Id":1,"ActividadEconomicaId":123,"ProveedorId":{"Id":10},"Activo":true},
			{"Id":2,"ActividadEconomicaId":123,"ProveedorId":{"Id":20},"Activo":true},
			{"Id":3,"ActividadEconomicaId":456,"ProveedorId":{"Id":10},"Activo":true},
			{"Id":4,"ActividadEconomicaId":456,"ProveedorId":{"Id":20},"Activo":true}
		],"Total":4}`,
	)
	proveedores.Responder(
		"GET /v1/proveedor/10",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":10,"Activo":true,"TerceroId":{"Id":30}}}`,
	)
	proveedores.Responder(
		"GET /v1/proveedor/20",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":20,"Activo":false,"TerceroId":{"Id":40}}}`,
	)
	nuevoHostCRUDBusqueda(t, "GestionProveedoresCrudHost", proveedores)

	terceros := nuevoCRUDRutasFalso()
	terceros.Responder(
		"GET /v1/tercero/30",
		http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":30,"NombreCompleto":"Proveedor de prueba"}}`,
	)
	terceros.Responder(
		"GET /v1/tercero/identificacion/30",
		http.StatusOK,
		`{"Tercero":{"Id":30,"NombreCompleto":"Proveedor de prueba"},
                  "Identificacion":{"Numero":"123456789",
                  "TipoDocumentoId":{"CodigoAbreviacion":"CC"}}}`,
	)
	nuevoHostCRUDBusqueda(t, "TercerosCrudHost", terceros)

	actividadService := NewActividadEconomicaService(
		configPrueba(),
		&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
	)
	servicio := NewBusquedaProveedoresService(actividadService)

	resultado, err := servicio.Buscar(context.Background(), 9428)
	if err != nil {
		t.Fatalf("Buscar devolvió un error inesperado: %v", err)
	}

	if len(resultado) != 1 {
		t.Fatalf("se esperaban 1 proveedor activo sin duplicados; se recibieron %d: %+v",
			len(resultado), resultado)
	}

	esperado := ProveedorCoincidenteEsperado()
	if resultado[0].ProveedorId != esperado.ProveedorId ||
		resultado[0].TerceroId != esperado.TerceroId ||
		resultado[0].NombreCompleto != esperado.NombreCompleto ||
		resultado[0].NumeroDocumento != esperado.NumeroDocumento ||
		resultado[0].TipoDocumento != esperado.TipoDocumento ||
		!reflect.DeepEqual(resultado[0].ActividadesEconomicas, esperado.ActividadesEconomicas) {
		t.Fatalf("resultado = %+v; se esperaba %+v", resultado[0], esperado)
	}

	if proveedores.Visitas("GET /v1/proveedor/10") != 1 {
		t.Fatalf("el proveedor 10 debía consultarse una sola vez")
	}
	if proveedores.Visitas("GET /v1/proveedor/20") != 1 {
		t.Fatalf("el proveedor 20 debía consultarse una sola vez")
	}
	if terceros.Visitas("GET /v1/tercero/30") != 1 {
		t.Fatalf("el tercero debía consultarse una sola vez")
	}
}

func ProveedorCoincidenteEsperado() struct {
	ProveedorId           int
	TerceroId             int
	NombreCompleto        string
	NumeroDocumento       string
	TipoDocumento         string
	ActividadesEconomicas []int
} {
	return struct {
		ProveedorId           int
		TerceroId             int
		NombreCompleto        string
		NumeroDocumento       string
		TipoDocumento         string
		ActividadesEconomicas []int
	}{
		ProveedorId:           10,
		TerceroId:             30,
		NombreCompleto:        "Proveedor de prueba",
		NumeroDocumento:       "123456789",
		TipoDocumento:         "CC",
		ActividadesEconomicas: []int{123, 456},
	}
}

func TestConsultarIdentificacionActiva(t *testing.T) {
	casos := []struct {
		nombre          string
		respuesta       string
		numeroEsperado  string
		tipoEsperado    string
		esperaResultado bool
	}{
		{
			nombre: "identificacion activa",
			respuesta: `{"Tercero":{"Id":30},
                                "Identificacion":{"Numero":"123456789",
                                "TipoDocumentoId":{"CodigoAbreviacion":"CC"}}}`,
			numeroEsperado:  "123456789",
			tipoEsperado:    "CC",
			esperaResultado: true,
		},
		{
			nombre: "identificacion sin tipo documental",
			respuesta: `{"Tercero":{"Id":30},
                                "Identificacion":{"Numero":"987654321",
                                "TipoDocumentoId":null}}`,
			numeroEsperado:  "987654321",
			esperaResultado: true,
		},
		{
			nombre: "tercero sin identificacion",
			respuesta: `{"Tercero":{"Id":30},
                                "Identificacion":{"Numero":"",
                                "TipoDocumentoId":null}}`,
			esperaResultado: false,
		},
		{
			nombre: "tercero no encontrado",
			respuesta: `{"Tercero":{"Id":0},
                                "Identificacion":{"Numero":"",
                                "TipoDocumentoId":null}}`,
			esperaResultado: false,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			terceros := nuevoCRUDRutasFalso()
			terceros.Responder(
				"GET /v1/tercero/identificacion/30",
				http.StatusOK,
				caso.respuesta,
			)
			nuevoHostCRUDBusqueda(t, "TercerosCrudHost", terceros)

			resultado, err := consultarIdentificacionActiva(
				context.Background(), 30,
			)
			if err != nil {
				t.Fatalf("consulta devolvio error inesperado: %v", err)
			}

			if !caso.esperaResultado {
				if resultado != nil {
					t.Fatalf("se esperaba resultado nil; se recibio %+v", resultado)
				}
			} else {
				if resultado == nil {
					t.Fatal("se esperaba una identificacion")
				}
				if resultado.NumeroDocumento != caso.numeroEsperado {
					t.Errorf("NumeroDocumento = %q; esperado %q",
						resultado.NumeroDocumento, caso.numeroEsperado)
				}
				if resultado.TipoDocumento != caso.tipoEsperado {
					t.Errorf("TipoDocumento = %q; esperado %q",
						resultado.TipoDocumento, caso.tipoEsperado)
				}
			}

			if terceros.Visitas("GET /v1/tercero/identificacion/30") != 1 {
				t.Error("se esperaba una unica consulta al CRUD")
			}
		})
	}
}

func TestConsultarIdentificacionActivaErrores(t *testing.T) {
	casos := []struct {
		nombre      string
		estado      int
		respuesta   string
		esperaError bool
	}{
		{
			nombre:    "CRUD responde 404",
			estado:    http.StatusNotFound,
			respuesta: `{"error":"no encontrado"}`,
		},
		{
			nombre:      "CRUD responde 500",
			estado:      http.StatusInternalServerError,
			respuesta:   `{"error":"error interno"}`,
			esperaError: true,
		},
		{
			nombre:      "JSON de respuesta invalido",
			estado:      http.StatusOK,
			respuesta:   `{"Tercero":`,
			esperaError: true,
		},
		{
			nombre: "codigo de tipo documental invalido",
			estado: http.StatusOK,
			respuesta: `{"Tercero":{"Id":30},
                                "Identificacion":{"Numero":"123456",
                                "TipoDocumentoId":{"CodigoAbreviacion":123}}}`,
			esperaError: true,
		},
		{
			nombre: "tercero diferente al solicitado",
			estado: http.StatusOK,
			respuesta: `{"Tercero":{"Id":99},
                                "Identificacion":{"Numero":"123456",
                                "TipoDocumentoId":{"CodigoAbreviacion":"CC"}}}`,
			esperaError: true,
		},
		{
			nombre: "tercero diferente con numero vacio",
			estado: http.StatusOK,
			respuesta: `{"Tercero":{"Id":99},
                                "Identificacion":{"Numero":"",
                                "TipoDocumentoId":{"CodigoAbreviacion":"CC"}}}`,
			esperaError: true,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			terceros := nuevoCRUDRutasFalso()
			terceros.Responder(
				"GET /v1/tercero/identificacion/30",
				caso.estado,
				caso.respuesta,
			)
			nuevoHostCRUDBusqueda(t, "TercerosCrudHost", terceros)

			resultado, err := consultarIdentificacionActiva(
				context.Background(), 30,
			)

			if caso.esperaError {
				if err == nil {
					t.Fatal("se esperaba un error y no se recibio")
				}
				if resultado != nil {
					t.Fatalf("se esperaba resultado nil; recibido %+v", resultado)
				}
				return
			}

			if err != nil {
				t.Fatalf("no se esperaba error: %v", err)
			}
			if resultado != nil {
				t.Fatalf("se esperaba resultado nil; recibido %+v", resultado)
			}
		})
	}
}

func TestExtraerIDRelacion(t *testing.T) {
	tests := []struct {
		nombre   string
		entrada  string
		esperado int
		error    bool
	}{
		{"JSON vacío", "", 0, false},
		{"null", "null", 0, false},
		{"ID numérico", "123", 123, false},
		{"ID como objeto", `{"Id":456}`, 456, false},
		{"objeto sin Id", `{}`, 0, false},
		{"Id null", `{"Id":null}`, 0, false},
		{"texto JSON", `"123"`, 0, true},
		{"booleano", `true`, 0, true},
		{"arreglo", `[]`, 0, true},
		{"JSON malformado", `{"Id":`, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.nombre, func(t *testing.T) {
			id, err := extraerIDRelacion(json.RawMessage(tt.entrada))

			if tt.error {
				if err == nil {
					t.Fatal("se esperaba un error y no se obtuvo")
				}
				return
			}

			if err != nil {
				t.Fatalf("no se esperaba error: %v", err)
			}

			if id != tt.esperado {
				t.Errorf("ID obtenido = %d; esperado = %d", id, tt.esperado)
			}
		})
	}
}

func TestConsultarProveedorCoincidenteErrores(t *testing.T) {
	casos := []struct {
		nombre          string
		estadoProveedor int
		respuestaProv   string
		estadoTercero   int
		respuestaTerc   string
		estadoIdent     int
		respuestaIdent  string
		esperaError     bool
		esperaResultado bool
	}{
		{
			nombre:          "proveedor no encontrado",
			estadoProveedor: http.StatusNotFound,
			respuestaProv:   `{"Success":false,"Status":"404","Data":null}`,
		},
		{
			nombre:          "error consultando proveedor",
			estadoProveedor: http.StatusInternalServerError,
			respuestaProv:   `{"Success":false,"Status":"500","Data":null}`,
			esperaError:     true,
		},
		{
			nombre:          "JSON de proveedor invalido",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":[`,
			esperaError:     true,
		},
		{
			nombre:          "proveedor inactivo",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":10,"Activo":false,"TerceroId":{"Id":30}}}`,
		},
		{
			nombre:          "proveedor con ID diferente",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":99,"Activo":true,"TerceroId":{"Id":30}}}`,
		},
		{
			nombre:          "referencia al tercero invalida",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":10,"Activo":true,"TerceroId":"invalido"}}`,
			esperaError:     true,
		},
		{
			nombre:          "proveedor sin tercero asociado",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":10,"Activo":true,"TerceroId":null}}`,
			esperaError:     true,
		},
		{
			nombre:          "tercero no encontrado",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":10,"Activo":true,"TerceroId":{"Id":30}}}`,
			estadoTercero:   http.StatusNotFound,
			respuestaTerc:   `{"Success":false,"Status":"404","Data":null}`,
			esperaError:     true,
		},
		{
			nombre:          "error consultando tercero",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":10,"Activo":true,"TerceroId":{"Id":30}}}`,
			estadoTercero:   http.StatusInternalServerError,
			respuestaTerc:   `{"Success":false,"Status":"500","Data":null}`,
			esperaError:     true,
		},
		{
			nombre:          "JSON de tercero invalido",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":10,"Activo":true,"TerceroId":{"Id":30}}}`,
			estadoTercero:   http.StatusOK,
			respuestaTerc:   `{"Success":true,"Data":[`,
			esperaError:     true,
		},
		{
			nombre:          "tercero con ID diferente",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":10,"Activo":true,"TerceroId":{"Id":30}}}`,
			estadoTercero:   http.StatusOK,
			respuestaTerc:   `{"Success":true,"Data":{"Id":31,"NombreCompleto":"Tercero prueba"}}`,
			esperaError:     true,
		},
		{
			nombre:          "identificacion no encontrada",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":10,"Activo":true,"TerceroId":{"Id":30}}}`,
			estadoTercero:   http.StatusOK,
			respuestaTerc:   `{"Success":true,"Data":{"Id":30,"NombreCompleto":"Tercero prueba"}}`,
			estadoIdent:     http.StatusNotFound,
			respuestaIdent:  `{"Success":false,"Status":"404","Data":null}`,
			esperaResultado: true,
		},
		{
			nombre:          "error consultando identificacion",
			estadoProveedor: http.StatusOK,
			respuestaProv:   `{"Success":true,"Data":{"Id":10,"Activo":true,"TerceroId":{"Id":30}}}`,
			estadoTercero:   http.StatusOK,
			respuestaTerc:   `{"Success":true,"Data":{"Id":30,"NombreCompleto":"Tercero prueba"}}`,
			estadoIdent:     http.StatusInternalServerError,
			respuestaIdent:  `{"Success":false,"Status":"500","Data":null}`,
			esperaError:     true,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			proveedores := nuevoCRUDRutasFalso()
			proveedores.Responder(
				"GET /v1/proveedor/10",
				caso.estadoProveedor,
				caso.respuestaProv,
			)
			nuevoHostCRUDBusqueda(t, "GestionProveedoresCrudHost", proveedores)

			terceros := nuevoCRUDRutasFalso()

			if caso.estadoTercero != 0 {
				terceros.Responder(
					"GET /v1/tercero/30",
					caso.estadoTercero,
					caso.respuestaTerc,
				)
			}

			if caso.estadoIdent != 0 {
				terceros.Responder(
					"GET /v1/tercero/identificacion/30",
					caso.estadoIdent,
					caso.respuestaIdent,
				)
			}

			nuevoHostCRUDBusqueda(t, "TercerosCrudHost", terceros)

			resultado, err := consultarProveedorCoincidente(
				context.Background(),
				10,
			)

			if caso.esperaError {
				if err == nil {
					t.Fatal("se esperaba un error y no se obtuvo")
				}
				if resultado != nil {
					t.Fatalf("se esperaba resultado nil; se recibió %+v", resultado)
				}
				return
			}

			if err != nil {
				t.Fatalf("no se esperaba error: %v", err)
			}

			if caso.esperaResultado {
				if resultado == nil {
					t.Fatal("se esperaba un proveedor coincidente")
				}
				if resultado.ProveedorId != 10 || resultado.TerceroId != 30 {
					t.Fatalf("resultado inesperado: %+v", resultado)
				}
				if resultado.NombreCompleto != "Tercero prueba" {
					t.Errorf("NombreCompleto = %q; esperado %q",
						resultado.NombreCompleto, "Tercero prueba")
				}
				if resultado.NumeroDocumento != "" || resultado.TipoDocumento != "" {
					t.Errorf("no se esperaba identificación: %+v", resultado)
				}
				return
			}

			if resultado != nil {
				t.Fatalf("se esperaba resultado nil; se recibió %+v", resultado)
			}
		})
	}
}

func TestBuscarValidacionesYSinActividades(t *testing.T) {
	t.Run("solicitud con ID cero", func(t *testing.T) {
		servicio := NewBusquedaProveedoresService(nil)

		resultado, err := servicio.Buscar(context.Background(), 0)

		if err == nil {
			t.Fatal("se esperaba error para solicitud con ID cero")
		}
		if resultado != nil {
			t.Fatalf("se esperaba resultado nil; recibido %+v", resultado)
		}
	})

	t.Run("solicitud con ID negativo", func(t *testing.T) {
		servicio := NewBusquedaProveedoresService(nil)

		resultado, err := servicio.Buscar(context.Background(), -1)

		if err == nil {
			t.Fatal("se esperaba error para solicitud con ID negativo")
		}
		if resultado != nil {
			t.Fatalf("se esperaba resultado nil; recibido %+v", resultado)
		}
	})

	t.Run("solicitud sin actividades económicas", func(t *testing.T) {
		cotizaciones := nuevoCRUDRutasFalso()
		cotizaciones.Responder(
			"GET /v1/mst_solicitud_cotizacion/9428",
			http.StatusOK,
			mstJSON(9428, true),
		)
		cotizaciones.Responder(
			"GET /v1/solicitud_cotizacion_actividad_economica",
			http.StatusOK,
			`{"Success":true,"Status":"200","Data":[],"Total":0}`,
		)
		nuevoCRUDRutas(t, cotizaciones)

		actividadService := NewActividadEconomicaService(
			configPrueba(),
			&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
		)
		servicio := NewBusquedaProveedoresService(actividadService)

		resultado, err := servicio.Buscar(context.Background(), 9428)

		if err != nil {
			t.Fatalf("no se esperaba error: %v", err)
		}
		if resultado == nil {
			t.Fatal("se esperaba una lista vacía, no nil")
		}
		if len(resultado) != 0 {
			t.Fatalf("se esperaban cero proveedores; recibidos %d", len(resultado))
		}
	})
}

func TestBuscarErroresListarActividades(t *testing.T) {
	casos := []struct {
		nombre    string
		estado    int
		respuesta string
	}{
		{
			nombre:    "solicitud no encontrada",
			estado:    http.StatusNotFound,
			respuesta: `{"Success":false,"Status":"404","Data":null}`,
		},
		{
			nombre:    "error consultando solicitud",
			estado:    http.StatusInternalServerError,
			respuesta: `{"Success":false,"Status":"500","Data":null}`,
		},
		{
			nombre:    "respuesta JSON invalida",
			estado:    http.StatusOK,
			respuesta: `{"Success":true,"Data":[`,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			cotizaciones := nuevoCRUDRutasFalso()
			cotizaciones.Responder(
				"GET /v1/mst_solicitud_cotizacion/9428",
				caso.estado,
				caso.respuesta,
			)
			nuevoCRUDRutas(t, cotizaciones)

			actividadService := NewActividadEconomicaService(
				configPrueba(),
				&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
			)
			servicio := NewBusquedaProveedoresService(actividadService)

			resultado, err := servicio.Buscar(context.Background(), 9428)

			if err == nil {
				t.Fatal("se esperaba un error y no se obtuvo")
			}
			if resultado != nil {
				t.Fatalf("se esperaba resultado nil; recibido %+v", resultado)
			}
		})
	}
}

func TestBuscarErroresRelacionesProveedores(t *testing.T) {
	casos := []struct {
		nombre          string
		estado          int
		respuesta       string
		esperaError     bool
		esperaResultado bool
	}{
		{
			nombre:    "relaciones no encontradas",
			estado:    http.StatusNotFound,
			respuesta: `{"Success":false,"Status":"404","Data":null}`,
		},
		{
			nombre:      "error consultando relaciones",
			estado:      http.StatusInternalServerError,
			respuesta:   `{"Success":false,"Status":"500","Data":null}`,
			esperaError: true,
		},
		{
			nombre:      "JSON de relaciones invalido",
			estado:      http.StatusOK,
			respuesta:   `{"Success":true,"Data":[`,
			esperaError: true,
		},
		{
			nombre:      "referencia de proveedor invalida",
			estado:      http.StatusOK,
			respuesta:   `{"Success":true,"Status":"200","Data":[{"Id":1,"ActividadEconomicaId":123,"ProveedorId":"invalido","Activo":true}],"Total":1}`,
			esperaError: true,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			cotizaciones := nuevoCRUDRutasFalso()
			cotizaciones.Responder(
				"GET /v1/mst_solicitud_cotizacion/9428",
				http.StatusOK,
				mstJSON(9428, true),
			)
			cotizaciones.Responder(
				"GET /v1/solicitud_cotizacion_actividad_economica",
				http.StatusOK,
				`{"Success":true,"Status":"200","Data":[{"Id":55,"ActividadEconomicaId":123,"MstSolicitudCotizacionId":{"Id":9428},"Activo":true}],"Total":1}`,
			)
			nuevoCRUDRutas(t, cotizaciones)

			proveedores := nuevoCRUDRutasFalso()
			proveedores.Responder(
				"GET /v1/actividad_economica_proveedor",
				caso.estado,
				caso.respuesta,
			)
			nuevoHostCRUDBusqueda(
				t,
				"GestionProveedoresCrudHost",
				proveedores,
			)

			actividadService := NewActividadEconomicaService(
				configPrueba(),
				&resolvedorDocumentoFalso{id: estadoBorradorDocumento},
			)
			servicio := NewBusquedaProveedoresService(actividadService)

			resultado, err := servicio.Buscar(context.Background(), 9428)

			if caso.esperaError {
				if err == nil {
					t.Fatal("se esperaba un error y no se obtuvo")
				}
				if resultado != nil {
					t.Fatalf("se esperaba resultado nil; recibido %+v", resultado)
				}
				return
			}

			if err != nil {
				t.Fatalf("no se esperaba error: %v", err)
			}
			if resultado == nil {
				t.Fatal("se esperaba una lista vacía, no nil")
			}
			if len(resultado) != 0 {
				t.Fatalf("se esperaban cero proveedores; recibidos %d", len(resultado))
			}
		})
	}
}

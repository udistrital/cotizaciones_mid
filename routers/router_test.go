package routers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	web "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/controllers"
	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
)

// servirRuta envía una petición al enrutador global de Beego y devuelve la respuesta grabada.
func servirRuta(metodo, ruta, cuerpo string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
	web.BeeApp.Handlers.ServeHTTP(rec, req)
	return rec
}

type servicioConsultaSolicitudRutaFalso struct {
	llamadas int
	filtro   models.FiltroSolicitudes
	listado  models.ListadoSolicitudes
	err      error
}

func (f *servicioConsultaSolicitudRutaFalso) Listar(
	_ context.Context,
	filtro models.FiltroSolicitudes,
) (models.ListadoSolicitudes, error) {
	f.llamadas++
	f.filtro = filtro
	return f.listado, f.err
}

type servicioEstadoSolicitudRutaFalso struct {
	llamadas    int
	solicitudID int
	entrada     models.CambioEstadoEntrada
	cambio      models.CambioEstado
	err         error
}

func (f *servicioEstadoSolicitudRutaFalso) CambiarEstado(
	_ context.Context,
	solicitudID int,
	entrada models.CambioEstadoEntrada,
) (models.CambioEstado, error) {
	f.llamadas++
	f.solicitudID = solicitudID
	f.entrada = entrada
	return f.cambio, f.err
}

type servicioOfertaRutaFalso struct {
	llamadasListar  int
	llamadasObtener int
	solicitudID     int
	proveedorID     int
	versionID       int
	listado         models.ListadoOfertas
	detalle         models.OfertaDetalle
	err             error
}

func (f *servicioOfertaRutaFalso) Listar(
	_ context.Context,
	solicitudID int,
) (models.ListadoOfertas, error) {
	f.llamadasListar++
	f.solicitudID = solicitudID
	return f.listado, f.err
}

func (f *servicioOfertaRutaFalso) Obtener(
	_ context.Context,
	solicitudID, proveedorID, versionID int,
) (models.OfertaDetalle, error) {
	f.llamadasObtener++
	f.solicitudID = solicitudID
	f.proveedorID = proveedorID
	f.versionID = versionID
	return f.detalle, f.err
}

func (f *servicioOfertaRutaFalso) ObtenerPropia(
	context.Context, int, int,
) (models.OfertaDetalle, error) {
	return f.detalle, f.err
}

func (f *servicioOfertaRutaFalso) Registrar(
	context.Context, int, models.OfertaRegistro,
) (models.OfertaDetalle, error) {
	return f.detalle, f.err
}

func (f *servicioOfertaRutaFalso) Actualizar(
	context.Context, int, models.OfertaActualizacion,
) (models.OfertaDetalle, error) {
	return f.detalle, f.err
}

func (f *servicioOfertaRutaFalso) CambiarEstado(
	context.Context, int, models.CambioEstadoOfertaEntrada,
) (models.CambioEstadoOferta, error) {
	return models.CambioEstadoOferta{}, f.err
}

func configurarServiciosRutasRecuperadas(
	t *testing.T,
	consulta *servicioConsultaSolicitudRutaFalso,
	estado *servicioEstadoSolicitudRutaFalso,
	oferta *servicioOfertaRutaFalso,
) {
	t.Helper()
	controllers.ConfigurarSolicitudConsultaService(consulta)
	controllers.ConfigurarEstadoSolicitudService(estado)
	controllers.ConfigurarOfertaService(oferta)
	t.Cleanup(func() {
		controllers.ConfigurarSolicitudConsultaService(nil)
		controllers.ConfigurarEstadoSolicitudService(nil)
		controllers.ConfigurarOfertaService(nil)
	})
}

// registroServicioDetalle reemplaza el servicio de ítems y guarda la operación y los
// identificadores que recibe desde el enrutador.
type registroServicioDetalle struct {
	operacion string
	versionID int
	detalleID int
	enlace    string
	usuario   int
}

func (r *registroServicioDetalle) Listar(_ context.Context, versionID int) ([]models.DetalleSolicitud, error) {
	r.operacion, r.versionID = "Listar", versionID
	return nil, nil
}

func (r *registroServicioDetalle) Crear(_ context.Context, versionID int, _ []byte) (models.DetalleSolicitud, error) {
	r.operacion, r.versionID = "Crear", versionID
	return models.DetalleSolicitud{}, nil
}

func (r *registroServicioDetalle) Actualizar(_ context.Context, versionID, detalleID int, _ []byte) (models.DetalleSolicitud, error) {
	r.operacion, r.versionID, r.detalleID = "Actualizar", versionID, detalleID
	return models.DetalleSolicitud{}, nil
}

func (r *registroServicioDetalle) Eliminar(_ context.Context, versionID, detalleID int) error {
	r.operacion, r.versionID, r.detalleID = "Eliminar", versionID, detalleID
	return nil
}

func (r *registroServicioDetalle) CargueMasivo(_ context.Context, versionID int, _ []byte, enlace string, usuarioID int) (services.ResultadoCargue, error) {
	r.operacion, r.versionID, r.enlace, r.usuario = "CargueMasivo", versionID, enlace, usuarioID
	return services.ResultadoCargue{Estado: http.StatusCreated, Registrado: true}, nil
}

// configurarRegistro instala un registroServicioDetalle en el controlador y lo retira al terminar la prueba.
func configurarRegistro(t *testing.T) *registroServicioDetalle {
	t.Helper()
	registro := &registroServicioDetalle{}
	controllers.ConfigurarDetalleSolicitudService(registro)
	t.Cleanup(func() { controllers.ConfigurarDetalleSolicitudService(nil) })
	return registro
}

// TestRutasNuevasValidanIdentificadorAntesDelCRUD comprueba que cada ruta nueva existe con su método y
// rechaza el identificador 0 con 400, antes de consultar el CRUD.
func TestRutasNuevasValidanIdentificadorAntesDelCRUD(t *testing.T) {
	casos := []struct {
		metodo string
		ruta   string
	}{
		{http.MethodGet, "/v1/solicitud/detalle/0"},
		{http.MethodPost, "/v1/solicitud/detalle/0"},
		{http.MethodPut, "/v1/solicitud/detalle/0/1"},
		{http.MethodDelete, "/v1/solicitud/detalle/0/1"},
		{http.MethodPost, "/v1/solicitud/detalle/cargue-masivo/0"},
		{http.MethodPost, "/v1/solicitud/cancelar/0"},
		{http.MethodGet, "/v1/solicitudes-cotizacion/oferentes/0"},
		{http.MethodGet, "/v1/solicitud/versiones/0"},
		{http.MethodGet, "/v1/solicitudes-cotizacion/proveedor/0"},
	}
	for _, caso := range casos {
		t.Run(caso.metodo+" "+caso.ruta, func(t *testing.T) {
			rec := servirRuta(caso.metodo, caso.ruta, "")
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("respuesta %d, se esperaba %d", rec.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestRutasSolicitudYConsultaOferentesConservadas(t *testing.T) {
	casos := []struct {
		metodo string
		ruta   string
		cuerpo string
	}{
		{http.MethodPost, "/v1/solicitud", ""},
		{http.MethodGet, "/v1/solicitud/0", ""},
		{http.MethodPut, "/v1/solicitud/0", ""},
		{http.MethodPost, "/v1/solicitud/cancelar/0", ""},
		{http.MethodGet, "/v1/solicitudes-cotizacion/oferentes/0", ""},
	}
	for _, caso := range casos {
		t.Run(caso.metodo+" "+caso.ruta, func(t *testing.T) {
			rec := servirRuta(caso.metodo, caso.ruta, caso.cuerpo)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("respuesta %d, se esperaba %d para una ruta conservada",
					rec.Code, http.StatusBadRequest)
			}
		})
	}
}

// TestRutasAnterioresNoExisten comprueba que las rutas con parámetros en medio responden 404.
// Usa el identificador 0 para que, mientras la ruta anterior exista, la petición se rechace antes del CRUD.
func TestRutasAnterioresNoExisten(t *testing.T) {
	casos := []struct {
		metodo string
		ruta   string
	}{
		{http.MethodGet, "/v1/solicitud/0/detalle"},
		{http.MethodPost, "/v1/solicitud/0/detalle"},
		{http.MethodPut, "/v1/solicitud/0/detalle/1"},
		{http.MethodDelete, "/v1/solicitud/0/detalle/1"},
		{http.MethodPost, "/v1/solicitud/0/detalle/cargue-masivo"},
		{http.MethodPost, "/v1/solicitud/0/cancelar"},
		{http.MethodGet, "/v1/solicitudes-cotizacion/0/oferentes"},
	}
	for _, caso := range casos {
		t.Run(caso.metodo+" "+caso.ruta, func(t *testing.T) {
			rec := servirRuta(caso.metodo, caso.ruta, "")
			if rec.Code != http.StatusNotFound {
				t.Fatalf("respuesta %d, se esperaba %d", rec.Code, http.StatusNotFound)
			}
		})
	}
}

// TestCargueMasivoSinIdentificadorNoLlegaAlCRUD comprueba que la ruta de cargue sin {id} no se
// confunde con la ruta de registro de ítems y responde 400.
func TestCargueMasivoSinIdentificadorNoLlegaAlCRUD(t *testing.T) {
	rec := servirRuta(http.MethodPost, "/v1/solicitud/detalle/cargue-masivo", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("respuesta %d, se esperaba %d", rec.Code, http.StatusBadRequest)
	}
}

// TestRutasNuevasPasanParametrosAlServicio comprueba que cada ruta nueva entrega al servicio los
// identificadores en el orden de la ruta: versión primero y, cuando existe, ítem después.
func TestRutasNuevasPasanParametrosAlServicio(t *testing.T) {
	const cuerpoItem = `{"Nombre":"Monitor","Descripcion":"Panel UHD","UsuarioCreacionId":1,"UsuarioModificacionId":1}`
	casos := []struct {
		nombre    string
		metodo    string
		ruta      string
		cuerpo    string
		operacion string
		versionID int
		detalleID int
	}{
		{"listar", http.MethodGet, "/v1/solicitud/detalle/7", "", "Listar", 7, 0},
		{"registrar", http.MethodPost, "/v1/solicitud/detalle/7", cuerpoItem, "Crear", 7, 0},
		{"editar", http.MethodPut, "/v1/solicitud/detalle/7/9", cuerpoItem, "Actualizar", 7, 9},
		{"eliminar", http.MethodDelete, "/v1/solicitud/detalle/7/9", "", "Eliminar", 7, 9},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			registro := configurarRegistro(t)
			rec := servirRuta(caso.metodo, caso.ruta, caso.cuerpo)
			if rec.Code >= http.StatusMultipleChoices {
				t.Fatalf("respuesta %d, se esperaba éxito", rec.Code)
			}
			if registro.operacion != caso.operacion || registro.versionID != caso.versionID ||
				registro.detalleID != caso.detalleID {
				t.Fatalf("servicio recibió %s versión=%d ítem=%d, se esperaba %s versión=%d ítem=%d",
					registro.operacion, registro.versionID, registro.detalleID,
					caso.operacion, caso.versionID, caso.detalleID)
			}
		})
	}
}

// TestCargueMasivoNuevaRutaPasaVersionAlServicio comprueba que el cargue recibe la versión del
// segmento {id} y el enlace y el usuario del cuerpo.
func TestCargueMasivoNuevaRutaPasaVersionAlServicio(t *testing.T) {
	registro := configurarRegistro(t)
	cuerpo := `{"base64data":"aGk=","enlace_plantilla":"https://plantilla.example/x.xlsx","UsuarioCreacionId":3}`
	rec := servirRuta(http.MethodPost, "/v1/solicitud/detalle/cargue-masivo/7", cuerpo)
	if rec.Code >= http.StatusMultipleChoices {
		t.Fatalf("respuesta %d, se esperaba éxito", rec.Code)
	}
	if registro.operacion != "CargueMasivo" || registro.versionID != 7 ||
		registro.enlace != "https://plantilla.example/x.xlsx" || registro.usuario != 3 {
		t.Fatalf("servicio recibió %+v", *registro)
	}
}

// TestRutasObservacionesValidanIdentificadores comprueba que las cinco
// operaciones HTTP están registradas y rechazan identificadores inválidos.
func TestRutasObservacionesValidanIdentificadores(t *testing.T) {
	casos := []struct {
		nombre string
		metodo string
		ruta   string
	}{
		{"listar observaciones relacion invalida", http.MethodGet, "/v1/observaciones/relacion/0/7"},
		{"registrar observacion relacion invalida", http.MethodPost, "/v1/observaciones/relacion/0/7"},
		{"listar respuestas", http.MethodGet, "/v1/observaciones/respuestas/0"},
		{"registrar respuesta", http.MethodPost, "/v1/observaciones/respuestas/0"},
		{"editar respuesta", http.MethodPut, "/v1/observaciones/respuestas/0"},
		{"listar observaciones version invalida", http.MethodGet, "/v1/observaciones/relacion/7/0"},
		{"listar observaciones version responsable invalida", http.MethodGet, "/v1/observaciones/version/0"},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			rec := servirRuta(caso.metodo, caso.ruta, "")
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("respuesta %d, se esperaba %d; cuerpo: %s",
					rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
} 
// ofertaPropiaFalsa registra a qué método del servicio de ofertas llegó la
// petición, para distinguir la oferta propia del detalle por proveedor.
type ofertaPropiaFalsa struct {
	metodo      string
	solicitudID int
	proveedorID int
}

func (o *ofertaPropiaFalsa) Listar(context.Context, int) (models.ListadoOfertas, error) {
	o.metodo = "Listar"
	return models.ListadoOfertas{}, nil
}

func (o *ofertaPropiaFalsa) Obtener(_ context.Context, solicitudID, proveedorID, _ int) (models.OfertaDetalle, error) {
	o.metodo, o.solicitudID, o.proveedorID = "Obtener", solicitudID, proveedorID
	return models.OfertaDetalle{}, nil
}

func (o *ofertaPropiaFalsa) ObtenerPropia(_ context.Context, solicitudID, _ int) (models.OfertaDetalle, error) {
	o.metodo, o.solicitudID = "ObtenerPropia", solicitudID
	return models.OfertaDetalle{}, nil
}

func (o *ofertaPropiaFalsa) Registrar(context.Context, int, models.OfertaRegistro) (models.OfertaDetalle, error) {
	o.metodo = "Registrar"
	return models.OfertaDetalle{}, nil
}

func (o *ofertaPropiaFalsa) Actualizar(context.Context, int, models.OfertaActualizacion) (models.OfertaDetalle, error) {
	o.metodo = "Actualizar"
	return models.OfertaDetalle{}, nil
}

func (o *ofertaPropiaFalsa) CambiarEstado(context.Context, int, models.CambioEstadoOfertaEntrada) (models.CambioEstadoOferta, error) {
	o.metodo = "CambiarEstado"
	return models.CambioEstadoOferta{}, nil
}

// La ruta fija /proveedor/ comparte forma con /:idSolicitud/:idProveedor: el
// segmento fijo debe ganar, y la otra ruta seguir llegando al detalle.
func TestRutaOfertaPropiaNoSeConfundeConElDetalle(t *testing.T) {
	falso := &ofertaPropiaFalsa{}
	controllers.ConfigurarOfertaService(falso)
	t.Cleanup(func() { controllers.ConfigurarOfertaService(nil) })

	if rec := servirRuta(http.MethodGet, "/v1/solicitud/oferta/proveedor/35", ""); rec.Code != http.StatusOK ||
		falso.metodo != "ObtenerPropia" || falso.solicitudID != 35 {
		t.Fatalf("oferta propia: status=%d método=%q solicitud=%d", rec.Code, falso.metodo, falso.solicitudID)
	}
	if rec := servirRuta(http.MethodGet, "/v1/solicitud/oferta/35/1001", ""); rec.Code != http.StatusOK ||
		falso.metodo != "Obtener" || falso.solicitudID != 35 || falso.proveedorID != 1001 {
		t.Fatalf("detalle: status=%d método=%q solicitud=%d proveedor=%d", rec.Code, falso.metodo, falso.solicitudID, falso.proveedorID)
	}
}

func TestRutasSolicitudRecuperadasDespachanAlServicioCorrecto(t *testing.T) {
	t.Run("GET /solicitud", func(t *testing.T) {
		consulta := &servicioConsultaSolicitudRutaFalso{
			listado: models.ListadoSolicitudes{Solicitudes: []models.SolicitudResumen{}, Total: 0},
		}
		configurarServiciosRutasRecuperadas(
			t, consulta, &servicioEstadoSolicitudRutaFalso{}, &servicioOfertaRutaFalso{})

		rec := servirRuta(
			http.MethodGet,
			"/v1/solicitud?vigencia=2026&estado=BORRADOR&busqueda=papel&solicitudId=42&numero=SOL-2026-0042&limit=20&offset=40",
			"",
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("respuesta %d, se esperaba 200: %s", rec.Code, rec.Body.String())
		}
		esperado := models.FiltroSolicitudes{
			Vigencia: 2026, Estado: "BORRADOR", Busqueda: "papel",
			SolicitudId: 42, Numero: "SOL-2026-0042", Limit: 20, Offset: 40,
		}
		if consulta.llamadas != 1 || consulta.filtro != esperado {
			t.Fatalf("servicio llamado %d veces con filtro %+v; se esperaba una vez con %+v",
				consulta.llamadas, consulta.filtro, esperado)
		}
	})

	t.Run("POST /solicitud/estado/:idSolicitud", func(t *testing.T) {
		estado := &servicioEstadoSolicitudRutaFalso{
			cambio: models.CambioEstado{SolicitudId: 42, VersionId: 77, Accion: "ENVIAR"},
		}
		configurarServiciosRutasRecuperadas(
			t, &servicioConsultaSolicitudRutaFalso{}, estado, &servicioOfertaRutaFalso{})

		cuerpo := `{"Accion":"ENVIAR","EstadoActualId":3,"Justificacion":"Motivo de prueba"}`
		rec := servirRuta(http.MethodPost, "/v1/solicitud/estado/42", cuerpo)
		if rec.Code != http.StatusOK {
			t.Fatalf("respuesta %d, se esperaba 200: %s", rec.Code, rec.Body.String())
		}
		esperado := models.CambioEstadoEntrada{
			Accion: "ENVIAR", EstadoActualId: 3, Justificacion: "Motivo de prueba",
		}
		if estado.llamadas != 1 || estado.solicitudID != 42 || estado.entrada != esperado {
			t.Fatalf("servicio recibió llamadas=%d solicitud=%d entrada=%+v",
				estado.llamadas, estado.solicitudID, estado.entrada)
		}
	})

	t.Run("GET /solicitud/oferta/:idSolicitud", func(t *testing.T) {
		oferta := &servicioOfertaRutaFalso{
			listado: models.ListadoOfertas{SolicitudId: 42, Invitaciones: []models.InvitacionOferta{}},
		}
		configurarServiciosRutasRecuperadas(
			t, &servicioConsultaSolicitudRutaFalso{}, &servicioEstadoSolicitudRutaFalso{}, oferta)

		rec := servirRuta(http.MethodGet, "/v1/solicitud/oferta/42", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("respuesta %d, se esperaba 200: %s", rec.Code, rec.Body.String())
		}
		if oferta.llamadasListar != 1 || oferta.solicitudID != 42 {
			t.Fatalf("Listar recibió llamadas=%d solicitud=%d",
				oferta.llamadasListar, oferta.solicitudID)
		}
	})

	t.Run("GET /solicitud/oferta/:idSolicitud/:idProveedor", func(t *testing.T) {
		oferta := &servicioOfertaRutaFalso{
			detalle: models.OfertaDetalle{SolicitudId: 42, ProveedorId: 7},
		}
		configurarServiciosRutasRecuperadas(
			t, &servicioConsultaSolicitudRutaFalso{}, &servicioEstadoSolicitudRutaFalso{}, oferta)

		rec := servirRuta(http.MethodGet, "/v1/solicitud/oferta/42/7?version=9", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("respuesta %d, se esperaba 200: %s", rec.Code, rec.Body.String())
		}
		if oferta.llamadasObtener != 1 || oferta.solicitudID != 42 ||
			oferta.proveedorID != 7 || oferta.versionID != 9 {
			t.Fatalf("Obtener recibió llamadas=%d solicitud=%d proveedor=%d versión=%d",
				oferta.llamadasObtener, oferta.solicitudID, oferta.proveedorID, oferta.versionID)
		}
	})
}

func TestRutasSolicitudRecuperadasValidanParametrosAntesDelServicio(t *testing.T) {
	consulta := &servicioConsultaSolicitudRutaFalso{}
	estado := &servicioEstadoSolicitudRutaFalso{}
	oferta := &servicioOfertaRutaFalso{}
	configurarServiciosRutasRecuperadas(t, consulta, estado, oferta)

	casos := []struct {
		metodo string
		ruta   string
		cuerpo string
	}{
		{http.MethodGet, "/v1/solicitud?limit=no-es-entero", ""},
		{http.MethodGet, "/v1/solicitud?solicitudId=no-es-entero", ""},
		{http.MethodPost, "/v1/solicitud/estado/0", `{"Accion":"ENVIAR","EstadoActualId":1}`},
		{http.MethodPost, "/v1/solicitud/estado/no-es-entero", `{"Accion":"ENVIAR","EstadoActualId":1}`},
		{http.MethodGet, "/v1/solicitud/oferta/0", ""},
		{http.MethodGet, "/v1/solicitud/oferta/42/no-es-entero", ""},
		{http.MethodGet, "/v1/solicitud/oferta/42/0", ""},
		{http.MethodGet, "/v1/solicitud/oferta/42/7?version=no-es-entero", ""},
	}
	for _, caso := range casos {
		t.Run(caso.metodo+" "+caso.ruta, func(t *testing.T) {
			rec := servirRuta(caso.metodo, caso.ruta, caso.cuerpo)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("respuesta %d, se esperaba 400: %s", rec.Code, rec.Body.String())
			}
		})
	}
	if consulta.llamadas != 0 || estado.llamadas != 0 ||
		oferta.llamadasListar != 0 || oferta.llamadasObtener != 0 {
		t.Fatalf("un servicio recibió parámetros inválidos: consulta=%d estado=%d ofertas=%d/%d",
			consulta.llamadas, estado.llamadas, oferta.llamadasListar, oferta.llamadasObtener)
	}
}

func TestRutasSolicitudRecuperadasRechazanMetodosYRutasIncorrectas(t *testing.T) {
	consulta := &servicioConsultaSolicitudRutaFalso{}
	estado := &servicioEstadoSolicitudRutaFalso{}
	oferta := &servicioOfertaRutaFalso{}
	configurarServiciosRutasRecuperadas(t, consulta, estado, oferta)

	casos := []struct {
		metodo string
		ruta   string
		cuerpo string
	}{
		{http.MethodPut, "/v1/solicitud", ""},
		{http.MethodGet, "/v1/solicitud/estado/42", ""},
		{http.MethodDelete, "/v1/solicitud/estado/42", ""},
		// POST /solicitud/oferta/:id es el registro de la oferta (issue 116).
		{http.MethodPost, "/v1/solicitud/oferta/42/7", ""},
		{http.MethodGet, "/v1/solicitud/estado/42/extra", ""},
		{http.MethodGet, "/v1/solicitud/oferta/42/7/extra", ""},
	}
	for _, caso := range casos {
		t.Run(caso.metodo+" "+caso.ruta, func(t *testing.T) {
			rec := servirRuta(caso.metodo, caso.ruta, caso.cuerpo)
			if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("respuesta %d, se esperaba rechazo 404/405: %s",
					rec.Code, rec.Body.String())
			}
		})
	}
	if consulta.llamadas != 0 || estado.llamadas != 0 ||
		oferta.llamadasListar != 0 || oferta.llamadasObtener != 0 {
		t.Fatalf("un servicio fue llamado para método/ruta incorrectos: consulta=%d estado=%d ofertas=%d/%d",
			consulta.llamadas, estado.llamadas, oferta.llamadasListar, oferta.llamadasObtener)
	}
}

func TestRutasSolicitudRecuperadasPropaganErrorDeAutenticacion(t *testing.T) {
	errAutenticacion := &services.SolicitudError{
		StatusCode: http.StatusUnauthorized,
		Message:    "Se requiere un token de autenticación válido",
	}
	consulta := &servicioConsultaSolicitudRutaFalso{err: errAutenticacion}
	estado := &servicioEstadoSolicitudRutaFalso{err: errAutenticacion}
	oferta := &servicioOfertaRutaFalso{err: errAutenticacion}
	configurarServiciosRutasRecuperadas(t, consulta, estado, oferta)

	casos := []struct {
		metodo string
		ruta   string
		cuerpo string
	}{
		{http.MethodGet, "/v1/solicitud", ""},
		{http.MethodPost, "/v1/solicitud/estado/42", `{"Accion":"ENVIAR","EstadoActualId":3}`},
		{http.MethodGet, "/v1/solicitud/oferta/42", ""},
		{http.MethodGet, "/v1/solicitud/oferta/42/7", ""},
	}
	for _, caso := range casos {
		t.Run(caso.metodo+" "+caso.ruta, func(t *testing.T) {
			rec := servirRuta(caso.metodo, caso.ruta, caso.cuerpo)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("respuesta %d, se esperaba 401: %s", rec.Code, rec.Body.String())
			}
		})
	}
	if consulta.llamadas != 1 || estado.llamadas != 1 ||
		oferta.llamadasListar != 1 || oferta.llamadasObtener != 1 {
		t.Fatalf("no todas las rutas llegaron al servicio: consulta=%d estado=%d ofertas=%d/%d",
			consulta.llamadas, estado.llamadas, oferta.llamadasListar, oferta.llamadasObtener)
	}
}

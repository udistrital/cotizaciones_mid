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

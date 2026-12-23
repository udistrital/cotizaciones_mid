package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
)

// crudDocumentoFalso simula el CRUD de cotizaciones. Responde la solicitud y el POST de
// documento_requerido según la configuración, y guarda lo que recibió.
type crudDocumentoFalso struct {
	mu sync.Mutex

	statusSolicitud int
	cuerpoSolicitud string
	statusPost      int
	cuerpoPost      string
	// statusCabecera 0 significa: responder la versión vigente en Borrador.
	statusCabecera int
	cuerpoCabecera string

	statusDocumento int
	cuerpoDocumento string
	statusPut       int
	cuerpoPut       string
	statusDelete    int
	cuerpoDelete    string
	statusLista     int
	cuerpoLista     string

	postRecibido   map[string]any
	llamadasPost   int
	putRecibido    map[string]any
	rutaPut        string
	llamadasPut    int
	rutaDelete     string
	consultaLista  map[string]string
	llamadasDelete int
	queryCabecera  string
	fieldsCabecera string
}

func (f *crudDocumentoFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/mst_solicitud_cotizacion/"):
		w.WriteHeader(f.statusSolicitud)
		_, _ = io.WriteString(w, f.cuerpoSolicitud)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
		f.queryCabecera = r.URL.Query().Get("query")
		f.fieldsCabecera = r.URL.Query().Get("fields")
		if f.statusCabecera == 0 {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, cabeceraBorrador)
			return
		}
		w.WriteHeader(f.statusCabecera)
		_, _ = io.WriteString(w, f.cuerpoCabecera)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/documento_requerido":
		f.llamadasPost++
		_ = json.NewDecoder(r.Body).Decode(&f.postRecibido)
		w.WriteHeader(f.statusPost)
		_, _ = io.WriteString(w, f.cuerpoPost)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/documento_requerido":
		f.consultaLista = map[string]string{}
		for clave := range r.URL.Query() {
			f.consultaLista[clave] = r.URL.Query().Get(clave)
		}
		w.WriteHeader(f.statusLista)
		_, _ = io.WriteString(w, f.cuerpoLista)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/documento_requerido/"):
		w.WriteHeader(f.statusDocumento)
		_, _ = io.WriteString(w, f.cuerpoDocumento)
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/documento_requerido/"):
		f.llamadasPut++
		f.rutaPut = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&f.putRecibido)
		w.WriteHeader(f.statusPut)
		_, _ = io.WriteString(w, f.cuerpoPut)
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/documento_requerido/"):
		f.llamadasDelete++
		f.rutaDelete = r.URL.Path
		w.WriteHeader(f.statusDelete)
		_, _ = io.WriteString(w, f.cuerpoDelete)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"Success":false,"Status":"404","Data":null}`)
	}
}

const (
	solicitudActiva          = `{"Success":true,"Status":"200","Message":"Request successful","Data":{"Id":9428,"Activo":true}}`
	solicitudInactiva        = `{"Success":true,"Status":"200","Message":"Request successful","Data":{"Id":9428,"Activo":false}}`
	solicitud404             = `{"Success":false,"Status":"404","Message":"Error service GetOne","Data":null}`
	cabeceraBorrador         = `{"Success":true,"Status":"200","Message":"Request successful","Data":[{"Id":1,"EstadoId":1}],"Total":1}`
	postCreado               = `{"Success":true,"Status":"201","Message":"Registration successful","Data":{"Id":31,"TipoDocumentoId":3,"SolicitudCotizacionId":{"Id":9428,"Activo":false},"Descripcion":"RUT actualizado","Obligatorio":true,"Activo":true,"FechaCreacion":"2026-12-06T18:00:00-05:00"}}`
	postComplementarioCreado = `{"Success":true,"Status":"201","Message":"Registration successful","Data":{"Id":31,"TipoDocumentoId":4,"SolicitudCotizacionId":{"Id":9428,"Activo":false},"Descripcion":"RUT actualizado","Obligatorio":false,"Activo":true,"FechaCreacion":"2026-12-06T18:00:00-05:00"}}`
)

// nuevoCRUDDocumentoFalso levanta el CRUD simulado y apunta la configuración del MID a él.
func nuevoCRUDDocumentoFalso(t *testing.T, f *crudDocumentoFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)

	anterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	if err := beego.AppConfig.Set(claveHostCotizaciones, srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar el host del CRUD: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set(claveHostCotizaciones, anterior) })
}

func ptrBool(v bool) *bool { return &v }

// estadoBorradorDocumento es el Id de "Borrador" que devuelve el resolvedor
// falso de Parámetros en las pruebas.
const estadoBorradorDocumento = 1

// resolvedorDocumentoFalso simula Parámetros: devuelve id o err y guarda lo pedido.
type resolvedorDocumentoFalso struct {
	id                  int
	err                 error
	llamado             int
	tipo                string
	codigo              string
	tipoDocumentoCodigo string
	tipoDocumentoArea   string
	tipoDocumentoTipo   string
	tipoDocumentoErr    error
}

func (r *resolvedorDocumentoFalso) ResolverPorCodigo(_ context.Context, tipo, codigo string) (int, error) {
	r.llamado++
	r.tipo, r.codigo = tipo, codigo
	return r.id, r.err
}

func (r *resolvedorDocumentoFalso) ResolverPorCodigoEnArea(
	_ context.Context,
	tipo, codigo, area string,
) (int, error) {
	r.tipoDocumentoTipo = tipo
	r.tipoDocumentoCodigo = codigo
	r.tipoDocumentoArea = area
	if r.tipoDocumentoErr != nil {
		return 0, r.tipoDocumentoErr
	}
	switch codigo {
	case "DOC_REQ":
		return 3, nil
	case "DOC_COMP":
		return 4, nil
	default:
		return 0, errParametroNoEncontrado
	}
}

func configPrueba() DocumentoRequeridoConfig {
	return DocumentoRequeridoConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT", CodigoEstadoBorrador: "BORRADOR_COT"}
}

func nuevoServicio() *DocumentoRequeridoService {
	return NewDocumentoRequeridoService(configPrueba(), &resolvedorDocumentoFalso{id: estadoBorradorDocumento})
}

func entradaValida() models.DocumentoRequeridoEntrada {
	return models.DocumentoRequeridoEntrada{
		TipoDocumentoId: 3,
		Descripcion:     "  RUT actualizado  ",
		Obligatorio:     ptrBool(true),
	}
}

// esperarErrorDocumento verifica que err sea un DocumentoRequeridoError con el
// código HTTP y el mensaje esperados.
func esperarErrorDocumento(t *testing.T, err error, status int, mensaje string) {
	t.Helper()
	var docErr *DocumentoRequeridoError
	if !errors.As(err, &docErr) {
		t.Fatalf("se esperaba DocumentoRequeridoError, se obtuvo %T: %v", err, err)
	}
	if docErr.StatusCode != status || docErr.Message != mensaje {
		t.Fatalf("error = (%d, %q), se esperaba (%d, %q)", docErr.StatusCode, docErr.Message, status, mensaje)
	}
}

func TestRegistrarDocumentoRequeridoExitoso(t *testing.T) {
	crud := &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusPost: http.StatusCreated, cuerpoPost: postCreado,
	}
	nuevoCRUDDocumentoFalso(t, crud)

	doc, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}

	esperado := models.DocumentoRequerido{
		Id: 31, SolicitudCotizacionId: 9428, TipoDocumentoId: 3,
		Descripcion: "RUT actualizado", Obligatorio: true, Activo: true,
	}
	if doc != esperado {
		t.Fatalf("documento = %+v, se esperaba %+v", doc, esperado)
	}
}

func TestRegistrarEnviaAlCRUDSoloLosDatosDelMID(t *testing.T) {
	crud := &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusPost: http.StatusCreated, cuerpoPost: postCreado,
	}
	nuevoCRUDDocumentoFalso(t, crud)

	if _, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida()); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}

	// Ni Id, ni Activo, ni fechas, ni usuarios: esos los completa el CRUD.
	esperado := map[string]any{
		"SolicitudCotizacionId": map[string]any{"Id": float64(9428)},
		"TipoDocumentoId":       float64(3),
		"Descripcion":           "RUT actualizado",
		"Obligatorio":           true,
	}
	recibido, _ := json.Marshal(crud.postRecibido)
	quiere, _ := json.Marshal(esperado)
	if string(recibido) != string(quiere) {
		t.Fatalf("payload al CRUD = %s, se esperaba %s", recibido, quiere)
	}
}

func TestRegistrarConObligatorioFalseLoEnvia(t *testing.T) {
	entrada := entradaValida()
	entrada.Obligatorio = ptrBool(false)
	entrada.TipoDocumentoId = 4
	crud := &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusPost: http.StatusCreated, cuerpoPost: postComplementarioCreado,
	}
	nuevoCRUDDocumentoFalso(t, crud)
	if _, err := nuevoServicio().Registrar(context.Background(), 9428, entrada); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if v, ok := crud.postRecibido["Obligatorio"]; !ok || v != false {
		t.Fatalf("Obligatorio enviado = %v (presente=%v), se esperaba false", v, ok)
	}
	if v := crud.postRecibido["TipoDocumentoId"]; v != float64(4) {
		t.Fatalf("TipoDocumentoId enviado = %v, se esperaba DOC_COMP (4)", v)
	}
}

func TestRegistrarRechazaTipoDocumentalCruzado(t *testing.T) {
	casos := []struct {
		nombre      string
		tipoID      int
		obligatorio bool
		codigo      string
	}{
		{"DOC_COMP marcado como obligatorio", 4, true, "DOC_REQ"},
		{"DOC_REQ marcado como complementario", 3, false, "DOC_COMP"},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			crud := &crudDocumentoFalso{
				statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
			}
			nuevoCRUDDocumentoFalso(t, crud)
			resolvedor := &resolvedorDocumentoFalso{id: estadoBorradorDocumento}
			servicio := NewDocumentoRequeridoService(configPrueba(), resolvedor)
			entrada := entradaValida()
			entrada.TipoDocumentoId = caso.tipoID
			entrada.Obligatorio = ptrBool(caso.obligatorio)

			_, err := servicio.Registrar(context.Background(), 9428, entrada)
			esperarErrorDocumento(t, err, http.StatusBadRequest, msgTipoDocumentoNoCorresponde)
			if resolvedor.tipoDocumentoCodigo != caso.codigo ||
				resolvedor.tipoDocumentoTipo != "TIP_DOC_COT" ||
				resolvedor.tipoDocumentoArea != "COTIZACIONES" {
				t.Fatalf("se resolvió tipo=%q código=%q área=%q",
					resolvedor.tipoDocumentoTipo, resolvedor.tipoDocumentoCodigo,
					resolvedor.tipoDocumentoArea)
			}
			if crud.llamadasPost != 0 {
				t.Fatal("no se debía enviar un tipo documental cruzado al CRUD")
			}
		})
	}
}

func TestRegistrarValidaLaEntradaSinLlamarAlCRUD(t *testing.T) {
	casos := []struct {
		nombre  string
		mutar   func(*models.DocumentoRequeridoEntrada)
		mensaje string
	}{
		{"tipo cero", func(e *models.DocumentoRequeridoEntrada) { e.TipoDocumentoId = 0 }, msgTipoDocumentoInvalido},
		{"tipo negativo", func(e *models.DocumentoRequeridoEntrada) { e.TipoDocumentoId = -2 }, msgTipoDocumentoInvalido},
		{"descripción vacía", func(e *models.DocumentoRequeridoEntrada) { e.Descripcion = "" }, msgDescripcionObligatoria},
		{"descripción solo espacios", func(e *models.DocumentoRequeridoEntrada) { e.Descripcion = "   " }, msgDescripcionObligatoria},
		{"obligatorio ausente", func(e *models.DocumentoRequeridoEntrada) { e.Obligatorio = nil }, msgObligatorioObligatorio},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := &crudDocumentoFalso{statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva}
			nuevoCRUDDocumentoFalso(t, crud)

			entrada := entradaValida()
			c.mutar(&entrada)
			_, err := nuevoServicio().Registrar(context.Background(), 9428, entrada)
			esperarErrorDocumento(t, err, http.StatusBadRequest, c.mensaje)
			if crud.llamadasPost != 0 {
				t.Fatal("no se debía llamar al POST del CRUD")
			}
		})
	}
}

func TestRegistrarSolicitudIDInvalido(t *testing.T) {
	_, err := nuevoServicio().Registrar(context.Background(), 0, entradaValida())
	esperarErrorDocumento(t, err, http.StatusBadRequest, msgSolicitudIDInvalido)
}

func TestRegistrarSolicitudInexistenteOInactiva(t *testing.T) {
	casos := []struct {
		nombre string
		status int
		cuerpo string
	}{
		{"no existe", http.StatusNotFound, solicitud404},
		{"inactiva", http.StatusOK, solicitudInactiva},
		{"sin Data", http.StatusOK, `{"Success":true,"Status":"200","Data":null}`},
		{"otro Id", http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":1,"Activo":true}}`},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := &crudDocumentoFalso{statusSolicitud: c.status, cuerpoSolicitud: c.cuerpo}
			nuevoCRUDDocumentoFalso(t, crud)

			_, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida())
			esperarErrorDocumento(t, err, http.StatusNotFound, msgSolicitudNoExiste)
			if crud.llamadasPost != 0 {
				t.Fatal("no se debía llamar al POST del CRUD")
			}
		})
	}
}

func TestRegistrarFallaConsultandoSolicitud(t *testing.T) {
	crud := &crudDocumentoFalso{statusSolicitud: http.StatusInternalServerError, cuerpoSolicitud: `{"Success":false}`}
	nuevoCRUDDocumentoFalso(t, crud)

	_, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida())
	esperarErrorDocumento(t, err, http.StatusBadGateway, msgConsultarSolicitud)
}

func TestRegistrarCRUDNoDisponible(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nadie escucha en esa dirección

	anterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	_ = beego.AppConfig.Set(claveHostCotizaciones, url+"/v1")
	t.Cleanup(func() { _ = beego.AppConfig.Set(claveHostCotizaciones, anterior) })

	_, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida())
	esperarErrorDocumento(t, err, http.StatusBadGateway, msgConsultarSolicitud)
}

func TestRegistrarCRUDRechazaElPost(t *testing.T) {
	crud := &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusPost: http.StatusBadRequest, cuerpoPost: `{"Success":false,"Status":"400","Data":null}`,
	}
	nuevoCRUDDocumentoFalso(t, crud)

	_, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida())
	esperarErrorDocumento(t, err, http.StatusBadGateway, msgRegistrarDocumento)
}

func TestRegistrarCRUDRespondeSinId(t *testing.T) {
	crud := &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusPost: http.StatusCreated, cuerpoPost: `{"Success":true,"Status":"201","Data":{}}`,
	}
	nuevoCRUDDocumentoFalso(t, crud)

	_, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida())
	esperarErrorDocumento(t, err, http.StatusBadGateway, msgRegistrarDocumento)
}

func TestRegistrarConsultaLaVersionVigenteDeLaSolicitud(t *testing.T) {
	crud := &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusPost: http.StatusCreated, cuerpoPost: postCreado,
	}
	nuevoCRUDDocumentoFalso(t, crud)

	if _, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida()); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if crud.queryCabecera != "MstSolicitudCotizacionId.Id:9428,RegistroActual:true,Activo:true" {
		t.Fatalf("query a hist_mst_solicitud_cotizacion = %q", crud.queryCabecera)
	}
	if crud.fieldsCabecera != "Id,EstadoId" {
		t.Fatalf("fields = %q", crud.fieldsCabecera)
	}
}

func TestRegistrarRechazaSolicitudFueraDeBorrador(t *testing.T) {
	casos := []struct {
		nombre  string
		status  int
		cuerpo  string
		mensaje string
	}{
		{"otro estado", http.StatusOK,
			`{"Success":true,"Status":"200","Data":[{"Id":2,"EstadoId":2}],"Total":1}`, msgSolicitudNoBorrador},
		{"estado ausente", http.StatusOK,
			`{"Success":true,"Status":"200","Data":[{"Id":2,"EstadoId":0}],"Total":1}`, msgSolicitudNoBorrador},
		{"sin versión vigente", http.StatusOK,
			`{"Success":true,"Status":"200","Data":[],"Total":0}`, msgSolicitudSinVersion},
		{"sin versión vigente (CRUD responde 404)", http.StatusNotFound,
			`{"Success":false,"Status":"404","Data":null}`, msgSolicitudSinVersion},
		{"varias versiones vigentes", http.StatusOK,
			`{"Success":true,"Status":"200","Data":[{"Id":1,"EstadoId":1},{"Id":3,"EstadoId":1}],"Total":2}`, msgSolicitudVariasVersion},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := &crudDocumentoFalso{
				statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
				statusCabecera: c.status, cuerpoCabecera: c.cuerpo,
			}
			nuevoCRUDDocumentoFalso(t, crud)

			_, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida())
			esperarErrorDocumento(t, err, http.StatusConflict, c.mensaje)
			if crud.llamadasPost != 0 {
				t.Fatal("no se debía llamar al POST del CRUD")
			}
		})
	}
}

func TestRegistrarFallaConsultandoCabecera(t *testing.T) {
	casos := []struct {
		nombre, cuerpo string
		status         int
	}{
		{"CRUD responde 500", `{"Success":false}`, http.StatusInternalServerError},
		{"respuesta sin Data", `{"Success":true,"Status":"200"}`, http.StatusOK},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := &crudDocumentoFalso{
				statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
				statusCabecera: c.status, cuerpoCabecera: c.cuerpo,
			}
			nuevoCRUDDocumentoFalso(t, crud)

			_, err := nuevoServicio().Registrar(context.Background(), 9428, entradaValida())
			esperarErrorDocumento(t, err, http.StatusBadGateway, msgConsultarSolicitud)
			if crud.llamadasPost != 0 {
				t.Fatal("no se debía llamar al POST del CRUD")
			}
		})
	}
}

// Respuestas del CRUD para el documento 31 de la solicitud 9428.
const (
	documentoActivo    = `{"Success":true,"Status":"200","Data":{"Id":31,"TipoDocumentoId":3,"SolicitudCotizacionId":{"Id":9428,"Activo":true},"Descripcion":"RUT actualizado","Obligatorio":true,"Activo":true}}`
	documentoEliminado = `{"Success":true,"Status":"200","Data":{"Id":31,"TipoDocumentoId":3,"SolicitudCotizacionId":{"Id":9428,"Activo":true},"Descripcion":"RUT actualizado","Obligatorio":true,"Activo":false}}`
	documentoDeOtra    = `{"Success":true,"Status":"200","Data":{"Id":31,"TipoDocumentoId":3,"SolicitudCotizacionId":{"Id":7,"Activo":true},"Descripcion":"RUT actualizado","Obligatorio":true,"Activo":true}}`
	documento404       = `{"Success":false,"Status":"404","Data":null}`
	putActualizado     = `{"Success":true,"Status":"200","Message":"Update successful","Data":{"Id":31,"TipoDocumentoId":4,"SolicitudCotizacionId":{"Id":9428,"Activo":true},"Descripcion":"RUT con fecha reciente","Obligatorio":false,"Activo":true}}`
)

func entradaEdicion() models.DocumentoRequeridoEntrada {
	return models.DocumentoRequeridoEntrada{
		TipoDocumentoId: 4,
		Descripcion:     "  RUT con fecha reciente ",
		Obligatorio:     ptrBool(false),
	}
}

// crudParaEditar arma un CRUD falso con la solicitud en Borrador, el
// documento dado y un PUT exitoso.
func crudParaEditar(statusDoc int, cuerpoDoc string) *crudDocumentoFalso {
	return &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusDocumento: statusDoc, cuerpoDocumento: cuerpoDoc,
		statusPut: http.StatusOK, cuerpoPut: putActualizado,
	}
}

func TestActualizarDocumentoRequeridoExitoso(t *testing.T) {
	crud := crudParaEditar(http.StatusOK, documentoActivo)
	nuevoCRUDDocumentoFalso(t, crud)

	doc, err := nuevoServicio().Actualizar(context.Background(), 9428, 31, entradaEdicion())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	esperado := models.DocumentoRequerido{
		Id: 31, SolicitudCotizacionId: 9428, TipoDocumentoId: 4,
		Descripcion: "RUT con fecha reciente", Obligatorio: false, Activo: true,
	}
	if doc != esperado {
		t.Fatalf("documento = %+v, se esperaba %+v", doc, esperado)
	}
	if crud.rutaPut != "/v1/documento_requerido/31" {
		t.Fatalf("PUT a %q", crud.rutaPut)
	}
}

func TestActualizarEnviaSoloLosCamposEditables(t *testing.T) {
	crud := crudParaEditar(http.StatusOK, documentoActivo)
	nuevoCRUDDocumentoFalso(t, crud)

	if _, err := nuevoServicio().Actualizar(context.Background(), 9428, 31, entradaEdicion()); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	// Sin SolicitudCotizacionId ni Activo: el documento no puede cambiar de
	// solicitud ni reactivarse desde el MID.
	esperado := map[string]any{
		"TipoDocumentoId": float64(4),
		"Descripcion":     "RUT con fecha reciente",
		"Obligatorio":     false,
	}
	recibido, _ := json.Marshal(crud.putRecibido)
	quiere, _ := json.Marshal(esperado)
	if string(recibido) != string(quiere) {
		t.Fatalf("payload al CRUD = %s, se esperaba %s", recibido, quiere)
	}
}

func TestActualizarDocumentoInexistenteEliminadoODeOtraSolicitud(t *testing.T) {
	casos := []struct {
		nombre string
		status int
		cuerpo string
	}{
		{"no existe", http.StatusNotFound, documento404},
		{"eliminado", http.StatusOK, documentoEliminado},
		{"de otra solicitud", http.StatusOK, documentoDeOtra},
		{"sin Data", http.StatusOK, `{"Success":true,"Status":"200","Data":null}`},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudParaEditar(c.status, c.cuerpo)
			nuevoCRUDDocumentoFalso(t, crud)

			_, err := nuevoServicio().Actualizar(context.Background(), 9428, 31, entradaEdicion())
			esperarErrorDocumento(t, err, http.StatusNotFound, msgDocumentoNoExiste)
			if crud.llamadasPut != 0 {
				t.Fatal("no se debía llamar al PUT del CRUD")
			}
		})
	}
}

func TestActualizarValidaAntesDeConsultar(t *testing.T) {
	casos := []struct {
		nombre                   string
		solicitudID, documentoID int
		mutar                    func(*models.DocumentoRequeridoEntrada)
		mensaje                  string
	}{
		{"solicitud inválida", 0, 31, func(*models.DocumentoRequeridoEntrada) {}, msgSolicitudIDInvalido},
		{"documento inválido", 9428, -1, func(*models.DocumentoRequeridoEntrada) {}, msgDocumentoIDInvalido},
		{"sin descripción", 9428, 31, func(e *models.DocumentoRequeridoEntrada) { e.Descripcion = " " }, msgDescripcionObligatoria},
		{"sin obligatorio", 9428, 31, func(e *models.DocumentoRequeridoEntrada) { e.Obligatorio = nil }, msgObligatorioObligatorio},
		{"tipo inválido", 9428, 31, func(e *models.DocumentoRequeridoEntrada) { e.TipoDocumentoId = 0 }, msgTipoDocumentoInvalido},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudParaEditar(http.StatusOK, documentoActivo)
			nuevoCRUDDocumentoFalso(t, crud)

			entrada := entradaEdicion()
			c.mutar(&entrada)
			_, err := nuevoServicio().Actualizar(context.Background(), c.solicitudID, c.documentoID, entrada)
			esperarErrorDocumento(t, err, http.StatusBadRequest, c.mensaje)
			if crud.llamadasPut != 0 {
				t.Fatal("no se debía llamar al PUT del CRUD")
			}
		})
	}
}

func TestActualizarSolicitudFueraDeBorrador(t *testing.T) {
	crud := crudParaEditar(http.StatusOK, documentoActivo)
	crud.statusCabecera = http.StatusOK
	crud.cuerpoCabecera = `{"Success":true,"Status":"200","Data":[{"Id":2,"EstadoId":2}],"Total":1}`
	nuevoCRUDDocumentoFalso(t, crud)

	_, err := nuevoServicio().Actualizar(context.Background(), 9428, 31, entradaEdicion())
	esperarErrorDocumento(t, err, http.StatusConflict, msgSolicitudNoBorrador)
	if crud.llamadasPut != 0 {
		t.Fatal("no se debía llamar al PUT del CRUD")
	}
}

func TestActualizarFallaConsultandoDocumento(t *testing.T) {
	crud := crudParaEditar(http.StatusInternalServerError, `{"Success":false}`)
	nuevoCRUDDocumentoFalso(t, crud)

	_, err := nuevoServicio().Actualizar(context.Background(), 9428, 31, entradaEdicion())
	esperarErrorDocumento(t, err, http.StatusBadGateway, msgConsultarDocumento)
}

func TestActualizarCRUDFallaEnElPut(t *testing.T) {
	casos := []struct {
		nombre  string
		status  int
		cuerpo  string
		esperar int
		mensaje string
	}{
		{"documento eliminado entre la consulta y el PUT", http.StatusNotFound, documento404, http.StatusNotFound, msgDocumentoNoExiste},
		{"CRUD rechaza", http.StatusBadRequest, `{"Success":false,"Status":"400"}`, http.StatusBadGateway, msgActualizarDocumento},
		{"CRUD responde otro Id", http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":99}}`, http.StatusBadGateway, msgActualizarDocumento},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudParaEditar(http.StatusOK, documentoActivo)
			crud.statusPut, crud.cuerpoPut = c.status, c.cuerpo
			nuevoCRUDDocumentoFalso(t, crud)

			_, err := nuevoServicio().Actualizar(context.Background(), 9428, 31, entradaEdicion())
			esperarErrorDocumento(t, err, c.esperar, c.mensaje)
		})
	}
}

// deleteConfirmado es la respuesta del DELETE lógico del CRUD.
const deleteConfirmado = `{"Success":true,"Status":"200","Message":"Update successful","Data":{"Id":31,"TipoDocumentoId":3,"SolicitudCotizacionId":{"Id":9428,"Activo":true},"Descripcion":"RUT actualizado","Obligatorio":true,"Activo":false}}`

// crudParaEliminar arma un CRUD falso con la solicitud en Borrador, el
// documento dado y un DELETE exitoso.
func crudParaEliminar(statusDoc int, cuerpoDoc string) *crudDocumentoFalso {
	return &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusDocumento: statusDoc, cuerpoDocumento: cuerpoDoc,
		statusDelete: http.StatusOK, cuerpoDelete: deleteConfirmado,
	}
}

func TestEliminarDocumentoRequeridoExitoso(t *testing.T) {
	crud := crudParaEliminar(http.StatusOK, documentoActivo)
	nuevoCRUDDocumentoFalso(t, crud)

	doc, err := nuevoServicio().Eliminar(context.Background(), 9428, 31)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	esperado := models.DocumentoRequerido{
		Id: 31, SolicitudCotizacionId: 9428, TipoDocumentoId: 3,
		Descripcion: "RUT actualizado", Obligatorio: true, Activo: false,
	}
	if doc != esperado {
		t.Fatalf("documento = %+v, se esperaba %+v", doc, esperado)
	}
	if crud.llamadasDelete != 1 || crud.rutaDelete != "/v1/documento_requerido/31" {
		t.Fatalf("DELETE llamado %d veces a %q", crud.llamadasDelete, crud.rutaDelete)
	}
}

func TestEliminarDocumentoInexistenteYaEliminadoODeOtraSolicitud(t *testing.T) {
	casos := []struct {
		nombre string
		status int
		cuerpo string
	}{
		{"no existe", http.StatusNotFound, documento404},
		{"ya eliminado", http.StatusOK, documentoEliminado},
		{"de otra solicitud", http.StatusOK, documentoDeOtra},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudParaEliminar(c.status, c.cuerpo)
			nuevoCRUDDocumentoFalso(t, crud)

			_, err := nuevoServicio().Eliminar(context.Background(), 9428, 31)
			esperarErrorDocumento(t, err, http.StatusNotFound, msgDocumentoNoExiste)
			if crud.llamadasDelete != 0 {
				t.Fatal("no se debía llamar al DELETE del CRUD")
			}
		})
	}
}

func TestEliminarValidaIdsSinLlamarAlCRUD(t *testing.T) {
	casos := []struct {
		nombre                   string
		solicitudID, documentoID int
		mensaje                  string
	}{
		{"solicitud inválida", 0, 31, msgSolicitudIDInvalido},
		{"documento inválido", 9428, 0, msgDocumentoIDInvalido},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudParaEliminar(http.StatusOK, documentoActivo)
			nuevoCRUDDocumentoFalso(t, crud)

			_, err := nuevoServicio().Eliminar(context.Background(), c.solicitudID, c.documentoID)
			esperarErrorDocumento(t, err, http.StatusBadRequest, c.mensaje)
			if crud.llamadasDelete != 0 {
				t.Fatal("no se debía llamar al DELETE del CRUD")
			}
		})
	}
}

func TestEliminarSolicitudFueraDeBorrador(t *testing.T) {
	crud := crudParaEliminar(http.StatusOK, documentoActivo)
	crud.statusCabecera = http.StatusOK
	crud.cuerpoCabecera = `{"Success":true,"Status":"200","Data":[{"Id":2,"EstadoId":2}],"Total":1}`
	nuevoCRUDDocumentoFalso(t, crud)

	_, err := nuevoServicio().Eliminar(context.Background(), 9428, 31)
	esperarErrorDocumento(t, err, http.StatusConflict, msgSolicitudNoBorrador)
	if crud.llamadasDelete != 0 {
		t.Fatal("no se debía llamar al DELETE del CRUD")
	}
}

func TestEliminarCRUDFallaEnElDelete(t *testing.T) {
	casos := []struct {
		nombre  string
		status  int
		cuerpo  string
		esperar int
		mensaje string
	}{
		{"documento eliminado entre la consulta y el DELETE", http.StatusNotFound, documento404, http.StatusNotFound, msgDocumentoNoExiste},
		{"CRUD rechaza", http.StatusBadRequest, `{"Success":false,"Status":"400"}`, http.StatusBadGateway, msgEliminarDocumento},
		{"CRUD no confirma Activo=false", http.StatusOK, documentoActivo, http.StatusBadGateway, msgEliminarDocumento},
		{"CRUD responde otro Id", http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":99,"Activo":false}}`, http.StatusBadGateway, msgEliminarDocumento},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudParaEliminar(http.StatusOK, documentoActivo)
			crud.statusDelete, crud.cuerpoDelete = c.status, c.cuerpo
			nuevoCRUDDocumentoFalso(t, crud)

			_, err := nuevoServicio().Eliminar(context.Background(), 9428, 31)
			esperarErrorDocumento(t, err, c.esperar, c.mensaje)
		})
	}
}

// listaDosActivos es la respuesta del GetAll del CRUD con dos documentos.
const listaDosActivos = `{"Success":true,"Status":"200","Message":"Request successful","Total":2,"Data":[` +
	`{"Id":31,"TipoDocumentoId":3,"SolicitudCotizacionId":{"Id":9428,"Activo":true},"Descripcion":"RUT","Obligatorio":true,"Activo":true},` +
	`{"Id":32,"TipoDocumentoId":5,"SolicitudCotizacionId":{"Id":9428,"Activo":true},"Descripcion":"Experiencia","Obligatorio":false,"Activo":true}]}`

func crudParaListar(status int, cuerpo string) *crudDocumentoFalso {
	return &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusLista: status, cuerpoLista: cuerpo,
	}
}

func TestListarActivosExitoso(t *testing.T) {
	crud := crudParaListar(http.StatusOK, listaDosActivos)
	nuevoCRUDDocumentoFalso(t, crud)

	docs, err := nuevoServicio().ListarActivos(context.Background(), 9428)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	esperado := []models.DocumentoRequerido{
		{Id: 31, SolicitudCotizacionId: 9428, TipoDocumentoId: 3, Descripcion: "RUT", Obligatorio: true, Activo: true},
		{Id: 32, SolicitudCotizacionId: 9428, TipoDocumentoId: 5, Descripcion: "Experiencia", Obligatorio: false, Activo: true},
	}
	if len(docs) != len(esperado) || docs[0] != esperado[0] || docs[1] != esperado[1] {
		t.Fatalf("documentos = %+v, se esperaba %+v", docs, esperado)
	}
}

func TestListarActivosPideAlCRUDSoloLosActivosSinLimite(t *testing.T) {
	crud := crudParaListar(http.StatusOK, listaDosActivos)
	nuevoCRUDDocumentoFalso(t, crud)

	if _, err := nuevoServicio().ListarActivos(context.Background(), 9428); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	esperado := map[string]string{
		"query":  "SolicitudCotizacionId.Id:9428,Activo:true",
		"sortby": "Id",
		"order":  "asc",
		"limit":  "0",
	}
	for clave, valor := range esperado {
		if crud.consultaLista[clave] != valor {
			t.Fatalf("%s = %q, se esperaba %q (consulta: %v)", clave, crud.consultaLista[clave], valor, crud.consultaLista)
		}
	}
}

func TestListarActivosNoExigeBorrador(t *testing.T) {
	crud := crudParaListar(http.StatusOK, listaDosActivos)
	crud.statusCabecera = http.StatusOK
	crud.cuerpoCabecera = `{"Success":true,"Status":"200","Data":[{"Id":2,"EstadoId":2}],"Total":1}`
	nuevoCRUDDocumentoFalso(t, crud)

	resolvedor := &resolvedorDocumentoFalso{err: errors.New("no debía llamarse")}
	servicio := NewDocumentoRequeridoService(configPrueba(), resolvedor)
	docs, err := servicio.ListarActivos(context.Background(), 9428)
	if err != nil || len(docs) != 2 {
		t.Fatalf("docs=%d err=%v: consultar se permite en cualquier estado", len(docs), err)
	}
	if crud.queryCabecera != "" {
		t.Fatal("no se debía consultar el estado de la solicitud")
	}
	if resolvedor.llamado != 0 {
		t.Fatal("no se debía consultar Parámetros")
	}
}

func TestListarActivosSinDocumentosDevuelveListaVacia(t *testing.T) {
	casos := []struct {
		nombre string
		status int
		cuerpo string
	}{
		{"CRUD responde lista vacía", http.StatusOK, `{"Success":true,"Status":"200","Data":[],"Total":0}`},
		{"CRUD responde 404 sin registros", http.StatusNotFound, `{"Success":false,"Status":"404","Data":null}`},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			nuevoCRUDDocumentoFalso(t, crudParaListar(c.status, c.cuerpo))

			docs, err := nuevoServicio().ListarActivos(context.Background(), 9428)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if docs == nil || len(docs) != 0 {
				t.Fatalf("documentos = %#v, se esperaba una lista vacía no nil", docs)
			}
		})
	}
}

func TestListarActivosDescartaInactivosODeOtraSolicitud(t *testing.T) {
	cuerpo := `{"Success":true,"Status":"200","Total":3,"Data":[` +
		`{"Id":31,"SolicitudCotizacionId":{"Id":9428},"TipoDocumentoId":3,"Descripcion":"ok","Obligatorio":true,"Activo":true},` +
		`{"Id":33,"SolicitudCotizacionId":{"Id":9428},"TipoDocumentoId":3,"Descripcion":"inactivo","Obligatorio":true,"Activo":false},` +
		`{"Id":34,"SolicitudCotizacionId":{"Id":7},"TipoDocumentoId":3,"Descripcion":"otra","Obligatorio":true,"Activo":true}]}`
	nuevoCRUDDocumentoFalso(t, crudParaListar(http.StatusOK, cuerpo))

	docs, err := nuevoServicio().ListarActivos(context.Background(), 9428)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(docs) != 1 || docs[0].Id != 31 {
		t.Fatalf("documentos = %+v, se esperaba solo el 31", docs)
	}
}

func TestListarActivosErrores(t *testing.T) {
	t.Run("solicitud inválida", func(t *testing.T) {
		_, err := nuevoServicio().ListarActivos(context.Background(), 0)
		esperarErrorDocumento(t, err, http.StatusBadRequest, msgSolicitudIDInvalido)
	})
	t.Run("solicitud no existe", func(t *testing.T) {
		crud := crudParaListar(http.StatusOK, listaDosActivos)
		crud.statusSolicitud, crud.cuerpoSolicitud = http.StatusNotFound, solicitud404
		nuevoCRUDDocumentoFalso(t, crud)

		_, err := nuevoServicio().ListarActivos(context.Background(), 9428)
		esperarErrorDocumento(t, err, http.StatusNotFound, msgSolicitudNoExiste)
	})
	t.Run("CRUD falla en la lista", func(t *testing.T) {
		nuevoCRUDDocumentoFalso(t, crudParaListar(http.StatusInternalServerError, `{"Success":false}`))

		_, err := nuevoServicio().ListarActivos(context.Background(), 9428)
		esperarErrorDocumento(t, err, http.StatusBadGateway, msgConsultarDocumentos)
	})
	t.Run("respuesta sin Data", func(t *testing.T) {
		nuevoCRUDDocumentoFalso(t, crudParaListar(http.StatusOK, `{"Success":true,"Status":"200"}`))

		_, err := nuevoServicio().ListarActivos(context.Background(), 9428)
		esperarErrorDocumento(t, err, http.StatusBadGateway, msgConsultarDocumentos)
	})
}

func TestRegistrarConsultaElEstadoBorradorPorCodigo(t *testing.T) {
	nuevoCRUDDocumentoFalso(t, &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusPost: http.StatusCreated, cuerpoPost: postCreado,
	})
	resolvedor := &resolvedorDocumentoFalso{id: estadoBorradorDocumento}
	servicio := NewDocumentoRequeridoService(configPrueba(), resolvedor)

	if _, err := servicio.Registrar(context.Background(), 9428, entradaValida()); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if resolvedor.tipo != "EST_SOL_COT" || resolvedor.codigo != "BORRADOR_COT" {
		t.Fatalf("se consultó tipo=%q código=%q", resolvedor.tipo, resolvedor.codigo)
	}
}

func TestRegistrarErroresDeParametros(t *testing.T) {
	casos := []struct {
		nombre  string
		err     error
		status  int
		mensaje string
	}{
		{"estado no existe", errParametroNoEncontrado, http.StatusInternalServerError, msgDocumentoNoConfigurado},
		{"token rechazado", &errorConsultaParametro{status: http.StatusUnauthorized, causa: errors.New("401")},
			http.StatusUnauthorized, msgAutenticacionRequerida},
		{"sin permiso", &errorConsultaParametro{status: http.StatusForbidden, causa: errors.New("403")},
			http.StatusForbidden, msgSinPermisoParametros},
		{"parametros caído", &errorConsultaParametro{status: http.StatusInternalServerError, causa: errors.New("500")},
			http.StatusBadGateway, msgConsultarEstado},
		{"sin respuesta", &errorConsultaParametro{status: 0, causa: errors.New("timeout")},
			http.StatusBadGateway, msgConsultarEstado},
		{"código inválido", errors.New("código inválido"), http.StatusInternalServerError, msgDocumentoNoConfigurado},
	}

	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := &crudDocumentoFalso{
				statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
				statusPost: http.StatusCreated, cuerpoPost: postCreado,
			}
			nuevoCRUDDocumentoFalso(t, crud)
			servicio := NewDocumentoRequeridoService(configPrueba(), &resolvedorDocumentoFalso{err: c.err})

			_, err := servicio.Registrar(context.Background(), 9428, entradaValida())
			esperarErrorDocumento(t, err, c.status, c.mensaje)
			if crud.llamadasPost != 0 {
				t.Fatal("no se debía registrar el documento")
			}
		})
	}
}

func TestRegistrarRechazaIdDeEstadoBorradorNoPositivo(t *testing.T) {
	crud := &crudDocumentoFalso{
		statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
		statusPost: http.StatusCreated, cuerpoPost: postCreado,
	}
	nuevoCRUDDocumentoFalso(t, crud)
	servicio := NewDocumentoRequeridoService(configPrueba(), &resolvedorDocumentoFalso{})

	_, err := servicio.Registrar(context.Background(), 9428, entradaValida())
	esperarErrorDocumento(t, err, http.StatusInternalServerError, msgDocumentoNoConfigurado)
	if crud.llamadasPost != 0 {
		t.Fatal("no se debía registrar el documento con un Id de estado no positivo")
	}
}

func TestRegistrarSinConfiguracionDeParametros(t *testing.T) {
	casos := map[string]*DocumentoRequeridoService{
		"sin resolvedor": NewDocumentoRequeridoService(configPrueba(), nil),
		"sin tipo": NewDocumentoRequeridoService(DocumentoRequeridoConfig{CodigoEstadoBorrador: "BORRADOR_COT"},
			&resolvedorDocumentoFalso{id: 1}),
		"sin código": NewDocumentoRequeridoService(DocumentoRequeridoConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT"},
			&resolvedorDocumentoFalso{id: 1}),
	}
	for nombre, servicio := range casos {
		t.Run(nombre, func(t *testing.T) {
			nuevoCRUDDocumentoFalso(t, &crudDocumentoFalso{
				statusSolicitud: http.StatusOK, cuerpoSolicitud: solicitudActiva,
				statusPost: http.StatusCreated, cuerpoPost: postCreado,
			})
			_, err := servicio.Registrar(context.Background(), 9428, entradaValida())
			esperarErrorDocumento(t, err, http.StatusInternalServerError, msgDocumentoNoConfigurado)
		})
	}
}

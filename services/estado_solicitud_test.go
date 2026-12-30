package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
)

type parametrosEstadoFalso struct {
	err                   error
	llamadasPorCodigo     int
	llamadasPorCodigoArea int
}

func (p *parametrosEstadoFalso) ResolverPorCodigo(
	_ context.Context,
	_, codigo string,
) (int, error) {
	p.llamadasPorCodigo++
	if p.err != nil {
		return 0, p.err
	}
	id, ok := idsEstadoPrueba[codigo]
	if !ok {
		return 0, errParametroNoEncontrado
	}
	return id, nil
}

func (p *parametrosEstadoFalso) ResolverPorCodigoEnArea(
	_ context.Context,
	_, _, _ string,
) (int, error) {
	p.llamadasPorCodigoArea++
	return 0, errors.New("no se esperaba consultar Parámetros")
}

var _ ResolvedorParametros = (*parametrosEstadoFalso)(nil)

type sesionEstadoFalsa struct{}

func (sesionEstadoFalsa) Resolver(context.Context) (Sesion, error) {
	return Sesion{TerceroId: 7}, nil
}

func nuevoEstadoSolicitudServicioPrueba(
	t *testing.T,
	cuerpoCabecera string,
) (*EstadoSolicitudService, *parametrosEstadoFalso, *crudFalso) {
	t.Helper()

	crud := &crudFalso{
		statusMaestro: http.StatusOK,
		cuerpoMaestro: maestroActivo(),
		statusHist:    http.StatusOK,
		cuerpoHist:    cuerpoCabecera,
	}
	nuevoCRUDFalso(t, crud)

	parametros := &parametrosEstadoFalso{}
	servicio := NewEstadoSolicitudService(
		EstadoSolicitudConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT"},
		parametros,
		sesionEstadoFalsa{},
	)
	return servicio, parametros, crud
}

func comprobarConflictoPorVersionVigente(
	t *testing.T,
	cuerpoCabecera string,
	mensajeEsperado string,
) {
	t.Helper()

	servicio, parametros, crud := nuevoEstadoSolicitudServicioPrueba(t, cuerpoCabecera)
	_, err := servicio.CambiarEstado(
		context.Background(),
		10,
		models.CambioEstadoEntrada{
			Accion:         AccionEnviar,
			EstadoActualId: 1,
		},
	)
	esperarErrorSolicitud(t, err, http.StatusConflict, mensajeEsperado)

	if crud.queryHist == "" {
		t.Fatal("CambiarEstado no consultó las versiones vigentes")
	}
	if parametros.llamadasPorCodigo != 0 || parametros.llamadasPorCodigoArea != 0 {
		t.Fatalf("se consultó Parámetros antes de rechazar la solicitud: %+v", parametros)
	}
}

func TestEstadoSolicitudServicioSinVersionVigenteDevuelve409(t *testing.T) {
	comprobarConflictoPorVersionVigente(
		t,
		`{"Success":true,"Status":"200","Data":[],"Total":0}`,
		msgSolicitudSinVersion,
	)
}

func TestEstadoSolicitudServicioConVariasVersionesVigentesDevuelve409(t *testing.T) {
	comprobarConflictoPorVersionVigente(
		t,
		`{"Success":true,"Status":"200","Data":[{"Id":20,"EstadoId":1},{"Id":21,"EstadoId":1}],"Total":2}`,
		msgSolicitudVariasVersion,
	)
}

// Ids de prueba de los estados (los reales salen de Parámetros).
var idsEstadoPrueba = map[string]int{
	EstadoBorrador: 101, EstadoEnviada: 102, EstadoModificandoSolicitud: 103,
	EstadoEnRevisionOrdenador: 104, EstadoEnEvaluacion: 105, EstadoModificacionRechazada: 106,
	EstadoEnviadaModificada: 107, EstadoDesierta: 108, EstadoCancelada: 109,
	EstadoAprobacionOrdenador: 110, EstadoAdjudicada: 111, EstadoObservacionesAdjudicacion: 112,
	EstadoAdjudicacionConfirmada: 113,
	// Postulación del oferente (EST_POST_COT).
	EstadoPostAplicando: 201, EstadoPostOfertaEnviada: 202, EstadoPostPendienteAjuste: 203,
	EstadoPostAjusteConfirmado: 204, EstadoPostEnEvaluacion: 205, EstadoPostAdjudicada: 206,
	EstadoPostNoAdjudicada: 207, EstadoPostAdjudicadaConfirmada: 208, EstadoPostNoAdjudicadaConfirmada: 209,
	EstadoPostVencida: 210,
}

type sesionFalsa struct {
	sesion Sesion
	err    error
}

func (s sesionFalsa) Resolver(context.Context) (Sesion, error) { return s.sesion, s.err }

// crudEstadoFalso simula el CRUD de cotizaciones para el cambio de estado:
// guarda el estado de la versión y los PUT y POST que recibe.
type crudEstadoFalso struct {
	mu sync.Mutex

	estado        int
	statusPut     []int // status de cada PUT en orden; vacío = 200
	statusPost    int   // 0 = 201
	puts          []map[string]any
	posts         []map[string]any
	versionesVig  int // 0 = 1
	solicitudCode int // 0 = 200
}

func (f *crudEstadoFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/mst_solicitud_cotizacion/"):
		if f.solicitudCode == http.StatusNotFound {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, solicitud404)
			return
		}
		_, _ = io.WriteString(w, solicitudActiva)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
		n := f.versionesVig
		if n == 0 {
			n = 1
		}
		var filas []string
		for i := 0; i < n; i++ {
			filas = append(filas, fmt.Sprintf(`{"Id":%d,"EstadoId":%d}`, 77+i, f.estado))
		}
		_, _ = fmt.Fprintf(w, `{"Success":true,"Data":[%s],"Total":%d}`, strings.Join(filas, ","), n)
	case r.Method == http.MethodPut && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion/77":
		var cuerpo map[string]any
		_ = json.NewDecoder(r.Body).Decode(&cuerpo)
		f.puts = append(f.puts, cuerpo)
		status := http.StatusOK
		if i := len(f.puts) - 1; i < len(f.statusPut) {
			status = f.statusPut[i]
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"Success":false}`)
			return
		}
		f.estado = int(cuerpo["EstadoId"].(float64))
		_, _ = fmt.Fprintf(w, `{"Success":true,"Data":{"Id":77,"EstadoId":%d}}`, f.estado)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion_estado_hist":
		var cuerpo map[string]any
		_ = json.NewDecoder(r.Body).Decode(&cuerpo)
		f.posts = append(f.posts, cuerpo)
		if f.statusPost != 0 && f.statusPost != http.StatusCreated {
			w.WriteHeader(f.statusPost)
			_, _ = io.WriteString(w, `{"Success":false}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":500,"FechaCreacion":"2026-12-13T10:00:00-05:00"}}`)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"Success":false,"Data":null}`)
	}
}

func nuevoCRUDEstadoFalso(t *testing.T, f *crudEstadoFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	if err := beego.AppConfig.Set(claveHostCotizaciones, srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar el host del CRUD: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set(claveHostCotizaciones, anterior) })
}

var rolesPrueba = map[GrupoRol][]string{
	GrupoSolicitante: {"JEFE_DEPENDENCIA", "ORDENADOR_DEL_GASTO"},
	GrupoOrdenador:   {"ORDENADOR_DEL_GASTO"},
}

func nuevoServicioEstado(roles ...string) *EstadoSolicitudService {
	return NewEstadoSolicitudService(
		EstadoSolicitudConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT", Roles: rolesPrueba},
		&parametrosEstadoFalso{},
		sesionFalsa{sesion: Sesion{TerceroId: 9001, Roles: roles}},
	)
}

func statusDe(t *testing.T, err error) int {
	t.Helper()
	var e *SolicitudError
	if !errors.As(err, &e) {
		t.Fatalf("se esperaba SolicitudError, llegó %T: %v", err, err)
	}
	return e.StatusCode
}

func TestCambiarEstadoTransicionesValidas(t *testing.T) {
	casos := []struct {
		origen, accion, destino, rol, motivo string
	}{
		{EstadoBorrador, AccionEnviar, EstadoEnviada, "JEFE_DEPENDENCIA", ""},
		{EstadoBorrador, AccionCancelar, EstadoCancelada, "JEFE_DEPENDENCIA", "La compra ya no se requiere este año"},
		{EstadoEnviada, AccionSolicitarModificacion, EstadoModificandoSolicitud, "JEFE_DEPENDENCIA", "Se ajustan las cantidades del ítem 2"},
		{EstadoEnviadaModificada, AccionSolicitarModificacion, EstadoModificandoSolicitud, "ORDENADOR_DEL_GASTO", "Se corrige la fecha de entrega"},
		{EstadoModificandoSolicitud, AccionEnviarRevision, EstadoEnRevisionOrdenador, "JEFE_DEPENDENCIA", ""},
		{EstadoEnRevisionOrdenador, AccionAprobarModificacion, EstadoEnviadaModificada, "ORDENADOR_DEL_GASTO", ""},
		{EstadoEnRevisionOrdenador, AccionRechazarModificacion, EstadoModificacionRechazada, "ORDENADOR_DEL_GASTO", "El cambio altera el objeto de la compra"},
		{EstadoEnEvaluacion, AccionEnviarSugerencia, EstadoAprobacionOrdenador, "JEFE_DEPENDENCIA", ""},
		{EstadoAprobacionOrdenador, AccionAdjudicar, EstadoAdjudicada, "ORDENADOR_DEL_GASTO", "Se confirma el oferente sugerido por el jefe"},
		{EstadoObservacionesAdjudicacion, AccionRatificarAdjudicacion, EstadoAdjudicacionConfirmada, "ORDENADOR_DEL_GASTO", "Las observaciones no cambian la decisión"},
		{EstadoObservacionesAdjudicacion, AccionRevertirAdjudicacion, EstadoEnEvaluacion, "ORDENADOR_DEL_GASTO", "La observación demuestra un error en la evaluación"},
	}
	for _, c := range casos {
		t.Run(c.accion+"_desde_"+c.origen, func(t *testing.T) {
			crud := &crudEstadoFalso{estado: idsEstadoPrueba[c.origen]}
			nuevoCRUDEstadoFalso(t, crud)

			cambio, err := nuevoServicioEstado(c.rol).CambiarEstado(context.Background(), 9428, models.CambioEstadoEntrada{
				Accion: strings.ToLower(c.accion), EstadoActualId: idsEstadoPrueba[c.origen], Justificacion: c.motivo,
			})
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if cambio.EstadoAnterior.Codigo != c.origen || cambio.EstadoNuevo.Codigo != c.destino ||
				cambio.EstadoNuevo.Id != idsEstadoPrueba[c.destino] {
				t.Fatalf("cambio inesperado: %+v", cambio)
			}
			if cambio.ResponsableTerceroId != 9001 || cambio.VersionId != 77 || cambio.Fecha == "" || cambio.Justificacion == "" {
				t.Fatalf("trazabilidad incompleta: %+v", cambio)
			}
			if crud.estado != idsEstadoPrueba[c.destino] || len(crud.puts) != 1 || len(crud.posts) != 1 {
				t.Fatalf("CRUD: estado=%d puts=%d posts=%d", crud.estado, len(crud.puts), len(crud.posts))
			}
			post := crud.posts[0]
			if post["EstadoHistId"].(float64) != float64(idsEstadoPrueba[c.destino]) ||
				post["ResponsableTerceroId"].(float64) != 9001 ||
				post["HistMstSolicitudCotizacionId"].(map[string]any)["Id"].(float64) != 77 {
				t.Fatalf("historial inesperado: %v", post)
			}
		})
	}
}

func TestCambiarEstadoEnviarSinMotivoUsaElPorDefecto(t *testing.T) {
	crud := &crudEstadoFalso{estado: idsEstadoPrueba[EstadoBorrador]}
	nuevoCRUDEstadoFalso(t, crud)
	_, err := nuevoServicioEstado("JEFE_DEPENDENCIA").CambiarEstado(context.Background(), 9428,
		models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: idsEstadoPrueba[EstadoBorrador]})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if crud.posts[0]["Justificacion"] != "Envío de la solicitud a proveedores" {
		t.Fatalf("justificación por defecto no registrada: %v", crud.posts[0])
	}
}

func TestCambiarEstadoRechazos(t *testing.T) {
	casos := []struct {
		nombre       string
		solicitudID  int
		estadoBD     string
		entrada      models.CambioEstadoEntrada
		rol          string
		statusEspera int
	}{
		{"solicitud inválida", 0, EstadoBorrador, models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101}, "JEFE_DEPENDENCIA", 400},
		{"acción desconocida", 9428, EstadoBorrador, models.CambioEstadoEntrada{Accion: "BORRAR", EstadoActualId: 101}, "JEFE_DEPENDENCIA", 400},
		{"sin estado actual", 9428, EstadoBorrador, models.CambioEstadoEntrada{Accion: AccionEnviar}, "JEFE_DEPENDENCIA", 400},
		{"estado desactualizado", 9428, EstadoEnviada, models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101}, "JEFE_DEPENDENCIA", 409},
		{"transición no permitida", 9428, EstadoCancelada, models.CambioEstadoEntrada{Accion: AccionCancelar, EstadoActualId: 109, Justificacion: "Justificación suficientemente larga"}, "JEFE_DEPENDENCIA", 409},
		{"desierta desde Enviada", 9428, EstadoEnviada, models.CambioEstadoEntrada{Accion: AccionDeclararDesierta, EstadoActualId: 102, Justificacion: "Justificación suficientemente larga"}, "JEFE_DEPENDENCIA", 409},
		{"acción retirada (APROBAR)", 9428, EstadoEnEvaluacion, models.CambioEstadoEntrada{Accion: "APROBAR", EstadoActualId: 105, Justificacion: "Justificación suficientemente larga"}, "ORDENADOR_DEL_GASTO", 400},
		{"cancelar desde Enviada", 9428, EstadoEnviada, models.CambioEstadoEntrada{Accion: AccionCancelar, EstadoActualId: 102, Justificacion: "Justificación suficientemente larga"}, "JEFE_DEPENDENCIA", 409},
		{"cancelar desde En Evaluación", 9428, EstadoEnEvaluacion, models.CambioEstadoEntrada{Accion: AccionCancelar, EstadoActualId: 105, Justificacion: "Justificación suficientemente larga"}, "ORDENADOR_DEL_GASTO", 409},
		{"desierta desde En Evaluación", 9428, EstadoEnEvaluacion, models.CambioEstadoEntrada{Accion: AccionDeclararDesierta, EstadoActualId: 105, Justificacion: "Justificación suficientemente larga"}, "ORDENADOR_DEL_GASTO", 409},
		{"desierta por el ordenador (la hace un job)", 9428, EstadoAprobacionOrdenador, models.CambioEstadoEntrada{Accion: AccionDeclararDesierta, EstadoActualId: 110, Justificacion: "Justificación suficientemente larga"}, "ORDENADOR_DEL_GASTO", 409},
		{"adjudicar por el jefe", 9428, EstadoAprobacionOrdenador, models.CambioEstadoEntrada{Accion: AccionAdjudicar, EstadoActualId: 110, Justificacion: "Justificación suficientemente larga"}, "JEFE_DEPENDENCIA", 403},
		{"aprobar modificación por el jefe", 9428, EstadoEnRevisionOrdenador, models.CambioEstadoEntrada{Accion: AccionAprobarModificacion, EstadoActualId: 104}, "JEFE_DEPENDENCIA", 403},
		{"adjudicar sin motivo", 9428, EstadoAprobacionOrdenador, models.CambioEstadoEntrada{Accion: AccionAdjudicar, EstadoActualId: 110}, "ORDENADOR_DEL_GASTO", 400},
		{"cierre por plazo (sistema)", 9428, EstadoEnviada, models.CambioEstadoEntrada{Accion: AccionCerrarRecepcion, EstadoActualId: 102}, "ORDENADOR_DEL_GASTO", 409},
		{"restablecer versión (sistema)", 9428, EstadoModificacionRechazada, models.CambioEstadoEntrada{Accion: AccionRestablecerVersion, EstadoActualId: 106}, "ORDENADOR_DEL_GASTO", 409},
		{"registrar observaciones (sistema)", 9428, EstadoAdjudicada, models.CambioEstadoEntrada{Accion: AccionRegistrarObservaciones, EstadoActualId: 111}, "ORDENADOR_DEL_GASTO", 409},
		{"confirmar adjudicación (sistema)", 9428, EstadoAdjudicada, models.CambioEstadoEntrada{Accion: AccionConfirmarAdjudicacion, EstadoActualId: 111}, "ORDENADOR_DEL_GASTO", 409},
		{"rol desconocido", 9428, EstadoBorrador, models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101}, "PROVEEDOR", 403},
		{"cancelar sin motivo", 9428, EstadoBorrador, models.CambioEstadoEntrada{Accion: AccionCancelar, EstadoActualId: 101, Justificacion: "  "}, "JEFE_DEPENDENCIA", 400},
		{"cancelar con motivo corto", 9428, EstadoBorrador, models.CambioEstadoEntrada{Accion: AccionCancelar, EstadoActualId: 101, Justificacion: "  Muy corto, sí  "}, "JEFE_DEPENDENCIA", 400},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := &crudEstadoFalso{estado: idsEstadoPrueba[c.estadoBD]}
			nuevoCRUDEstadoFalso(t, crud)
			_, err := nuevoServicioEstado(c.rol).CambiarEstado(context.Background(), c.solicitudID, c.entrada)
			if got := statusDe(t, err); got != c.statusEspera {
				t.Fatalf("status=%d, se esperaba %d (%v)", got, c.statusEspera, err)
			}
			if len(crud.puts) != 0 || len(crud.posts) != 0 {
				t.Fatalf("no debía escribir en el CRUD: puts=%d posts=%d", len(crud.puts), len(crud.posts))
			}
		})
	}
}

func TestCambiarEstadoSolicitudYVersion(t *testing.T) {
	t.Run("solicitud inexistente", func(t *testing.T) {
		nuevoCRUDEstadoFalso(t, &crudEstadoFalso{solicitudCode: http.StatusNotFound})
		_, err := nuevoServicioEstado("JEFE_DEPENDENCIA").CambiarEstado(context.Background(), 9428,
			models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101})
		if got := statusDe(t, err); got != http.StatusNotFound {
			t.Fatalf("status=%d", got)
		}
	})
	t.Run("varias versiones vigentes", func(t *testing.T) {
		nuevoCRUDEstadoFalso(t, &crudEstadoFalso{estado: 101, versionesVig: 2})
		_, err := nuevoServicioEstado("JEFE_DEPENDENCIA").CambiarEstado(context.Background(), 9428,
			models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101})
		if got := statusDe(t, err); got != http.StatusConflict {
			t.Fatalf("status=%d", got)
		}
	})
}

func TestCambiarEstadoSinSesion(t *testing.T) {
	crud := &crudEstadoFalso{estado: 101}
	nuevoCRUDEstadoFalso(t, crud)
	s := NewEstadoSolicitudService(
		EstadoSolicitudConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT", Roles: rolesPrueba},
		&parametrosEstadoFalso{},
		sesionFalsa{err: errorSolicitud(http.StatusUnauthorized, msgSesionInvalida, nil)},
	)
	_, err := s.CambiarEstado(context.Background(), 9428, models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101})
	if got := statusDe(t, err); got != http.StatusUnauthorized {
		t.Fatalf("status=%d", got)
	}
}

func TestCambiarEstadoParametrosRechazaToken(t *testing.T) {
	nuevoCRUDEstadoFalso(t, &crudEstadoFalso{estado: 101})
	s := NewEstadoSolicitudService(
		EstadoSolicitudConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT", Roles: rolesPrueba},
		&parametrosEstadoFalso{err: &errorConsultaParametro{status: http.StatusUnauthorized}},
		sesionFalsa{sesion: Sesion{TerceroId: 1, Roles: []string{"JEFE_DEPENDENCIA"}}},
	)
	_, err := s.CambiarEstado(context.Background(), 9428, models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101})
	if got := statusDe(t, err); got != http.StatusUnauthorized {
		t.Fatalf("status=%d", got)
	}
}

func TestCambiarEstadoFallaPersistencia(t *testing.T) {
	t.Run("falla el PUT: no se registra historial", func(t *testing.T) {
		crud := &crudEstadoFalso{estado: 101, statusPut: []int{http.StatusInternalServerError}}
		nuevoCRUDEstadoFalso(t, crud)
		_, err := nuevoServicioEstado("JEFE_DEPENDENCIA").CambiarEstado(context.Background(), 9428,
			models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101})
		if got := statusDe(t, err); got != http.StatusBadGateway {
			t.Fatalf("status=%d", got)
		}
		if crud.estado != 101 || len(crud.posts) != 0 {
			t.Fatalf("estado=%d posts=%d", crud.estado, len(crud.posts))
		}
	})
	t.Run("falla el historial: se devuelve el estado", func(t *testing.T) {
		crud := &crudEstadoFalso{estado: 101, statusPost: http.StatusBadRequest}
		nuevoCRUDEstadoFalso(t, crud)
		_, err := nuevoServicioEstado("JEFE_DEPENDENCIA").CambiarEstado(context.Background(), 9428,
			models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101})
		var e *SolicitudError
		if !errors.As(err, &e) || e.StatusCode != http.StatusBadGateway || e.Message != msgRegistrarHistorial {
			t.Fatalf("error inesperado: %v", err)
		}
		if crud.estado != 101 || len(crud.puts) != 2 {
			t.Fatalf("no se revirtió: estado=%d puts=%d", crud.estado, len(crud.puts))
		}
	})
	t.Run("falla el historial y la reversa: se avisa la inconsistencia", func(t *testing.T) {
		crud := &crudEstadoFalso{estado: 101, statusPost: http.StatusBadRequest,
			statusPut: []int{http.StatusOK, http.StatusInternalServerError}}
		nuevoCRUDEstadoFalso(t, crud)
		_, err := nuevoServicioEstado("JEFE_DEPENDENCIA").CambiarEstado(context.Background(), 9428,
			models.CambioEstadoEntrada{Accion: AccionEnviar, EstadoActualId: 101})
		var e *SolicitudError
		if !errors.As(err, &e) || e.Message != msgEstadoInconsistente {
			t.Fatalf("error inesperado: %v", err)
		}
	})
}

func TestLeerRoles(t *testing.T) {
	casos := map[string][]string{
		`"JEFE_DEPENDENCIA, ORDENADOR_DEL_GASTO"`: {"JEFE_DEPENDENCIA", "ORDENADOR_DEL_GASTO"},
		`["PROVEEDOR"," Internal/everyone "]`:     {"PROVEEDOR", "Internal/everyone"},
		`null`:                                    {},
		`""`:                                      {},
	}
	for raw, espera := range casos {
		got := leerRoles(json.RawMessage(raw))
		if strings.Join(got, "|") != strings.Join(espera, "|") {
			t.Errorf("leerRoles(%s)=%v, se esperaba %v", raw, got, espera)
		}
	}
}

func TestTransicionesSoloDesdeEstadosDeLaTabla(t *testing.T) {
	for _, final := range []string{EstadoDesierta, EstadoCancelada} {
		for _, accion := range []string{AccionEnviar, AccionDeclararDesierta, AccionCancelar} {
			if _, ok := buscarTransicion(final, accion); ok {
				t.Errorf("el estado final %s no debería admitir %s", final, accion)
			}
		}
	}
}

func TestCambiarEstadoDesdeEstadoFueraDeLaDocumentacion(t *testing.T) {
	// Un estado de Parámetros que no está en #34 (por ejemplo VALIDADA, 8200)
	// no admite acciones.
	crud := &crudEstadoFalso{estado: 8200}
	nuevoCRUDEstadoFalso(t, crud)
	_, err := nuevoServicioEstado("JEFE_DEPENDENCIA").CambiarEstado(context.Background(), 9428,
		models.CambioEstadoEntrada{Accion: AccionCancelar, EstadoActualId: 8200, Justificacion: "Justificación suficientemente larga"})
	var e *SolicitudError
	if !errors.As(err, &e) || e.StatusCode != http.StatusConflict || e.Message != msgEstadoSinAcciones {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(crud.puts) != 0 || len(crud.posts) != 0 {
		t.Fatalf("no debía escribir en el CRUD")
	}
}

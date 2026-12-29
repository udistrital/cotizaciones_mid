package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
)

type resolvedorDocumentoInformativoFalso struct {
	id             int
	err            error
	llamadas       int
	tipo           string
	codigo         string
	area           string
	estadoID       int
	estadoErr      error
	estadoLlamadas int
	estadoTipo     string
	estadoCodigo   string
}

type capturaLogOperacion struct {
	mu       sync.Mutex
	mensajes []string
}

func (*capturaLogOperacion) Init(string) error              { return nil }
func (*capturaLogOperacion) Destroy()                       {}
func (*capturaLogOperacion) Flush()                         {}
func (*capturaLogOperacion) SetFormatter(logs.LogFormatter) {}
func (c *capturaLogOperacion) WriteMsg(msg *logs.LogMsg) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mensajes = append(c.mensajes, msg.OldStyleFormat())
	return nil
}

var capturaOperacion = &capturaLogOperacion{}
var registrarCapturaOperacion sync.Once

func capturarLogsOperacion(t *testing.T) *capturaLogOperacion {
	t.Helper()
	registrarCapturaOperacion.Do(func() {
		logs.Register("captura_operacion_documental_test", func() logs.Logger {
			return capturaOperacion
		})
	})
	capturaOperacion.mu.Lock()
	capturaOperacion.mensajes = nil
	capturaOperacion.mu.Unlock()
	logger := logs.GetBeeLogger()
	nivel := logger.GetLevel()
	logger.SetLevel(logs.LevelDebug)
	if err := logger.SetLogger("captura_operacion_documental_test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := logger.DelLogger("captura_operacion_documental_test"); err != nil {
			t.Errorf("no se pudo retirar el capturador de logs: %v", err)
		}
		logger.SetLevel(nivel)
	})
	return capturaOperacion
}

func (f *resolvedorDocumentoInformativoFalso) ResolverPorCodigoEnArea(
	_ context.Context,
	tipo, codigo, area string,
) (int, error) {
	f.llamadas++
	f.tipo = tipo
	f.codigo = codigo
	f.area = area
	return f.id, f.err
}

func (f *resolvedorDocumentoInformativoFalso) ResolverPorCodigo(
	_ context.Context,
	tipo, codigo string,
) (int, error) {
	f.estadoLlamadas++
	f.estadoTipo = tipo
	f.estadoCodigo = codigo
	return f.estadoID, f.estadoErr
}

func nuevoServicioDocumentoInformativo(id int) *DocumentoInformativoService {
	resolvedor := &resolvedorDocumentoInformativoFalso{id: id, estadoID: estadoBorradorDocumento}
	return NewDocumentoInformativoService(resolvedor, configEditabilidadPrueba(), resolvedor)
}

func configEditabilidadPrueba() SolicitudEditabilidadConfig {
	config := configPrueba()
	return SolicitudEditabilidadConfig{
		TipoParametroEstadoSolicitud: config.TipoParametroEstadoSolicitud,
		CodigoEstadoEditable:         config.CodigoEstadoBorrador,
	}
}

func TestNombreDocumentoConservaNombreOriginal(t *testing.T) {
	nombre := "  Cotización Ñandú.pdf  "
	relacion := relacionDocumentoInformativoCRUD{
		Id: 1,
		DocumentoId: &documentoInformativoCRUD{
			Nombre: &nombre,
			Enlace: "uid-documento",
		},
	}

	got, err := nombreDocumento(relacion)
	if err != nil {
		t.Fatalf("nombreDocumento devolvió error: %v", err)
	}
	if got != nombre {
		t.Fatalf("nombreDocumento = %q; se esperaba preservar %q", got, nombre)
	}
}

func TestNombreDocumentoUsaFallbackParaHistoricos(t *testing.T) {
	nombres := []*string{nil, stringPtr(""), stringPtr(" \t ")}
	for _, nombre := range nombres {
		relacion := relacionDocumentoInformativoCRUD{
			Id: 1,
			DocumentoId: &documentoInformativoCRUD{
				Nombre: nombre,
				Enlace: "uid-documento",
			},
		}

		got, err := nombreDocumento(relacion)
		if err != nil {
			t.Fatalf("nombreDocumento devolvió error para nombre histórico %v: %v", nombre, err)
		}
		if got != nombreOriginalNoDisponible {
			t.Fatalf("nombreDocumento = %q; se esperaba %q", got, nombreOriginalNoDisponible)
		}
	}
}

func TestNombreDocumentoRechazaReferenciaSinEnlace(t *testing.T) {
	nombre := "anexo.pdf"
	relacion := relacionDocumentoInformativoCRUD{
		Id: 1,
		DocumentoId: &documentoInformativoCRUD{
			Nombre: &nombre,
		},
	}

	if _, err := nombreDocumento(relacion); err == nil {
		t.Fatal("nombreDocumento debía rechazar una referencia sin enlace")
	}
}

func stringPtr(value string) *string {
	return &value
}

func configurarHostsGestionDocumental(
	t *testing.T,
	crudHandler http.Handler,
	gestorHandler http.Handler,
) {
	t.Helper()
	crud := httptest.NewServer(crudHandler)
	gestor := httptest.NewServer(gestorHandler)
	t.Cleanup(crud.Close)
	t.Cleanup(gestor.Close)

	hostCRUDAnterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	hostGestorAnterior, _ := beego.AppConfig.String(claveHostGestorDocumental)
	tipoGestorAnterior, _ := beego.AppConfig.String(claveTipoDocumentoGestorCotizaciones)
	if err := beego.AppConfig.Set(claveHostCotizaciones, crud.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar Cotizaciones: %v", err)
	}
	if err := beego.AppConfig.Set(claveHostGestorDocumental, gestor.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar el Gestor Documental: %v", err)
	}
	if err := beego.AppConfig.Set(claveTipoDocumentoGestorCotizaciones, "208"); err != nil {
		t.Fatalf("no se pudo configurar el tipo documental del Gestor: %v", err)
	}
	t.Cleanup(func() {
		_ = beego.AppConfig.Set(claveHostCotizaciones, hostCRUDAnterior)
		_ = beego.AppConfig.Set(claveHostGestorDocumental, hostGestorAnterior)
		_ = beego.AppConfig.Set(claveTipoDocumentoGestorCotizaciones, tipoGestorAnterior)
	})
}

func TestCargarSeparaTipoCotizacionesDelTipoGestor(t *testing.T) {
	const tipoCotizaciones = 73
	const operacionID = "e72a6e9a-b951-4e51-95bd-68e47f30f308"
	const uid = "6a9623b8-7655-4d15-9d0b-a755f49aaa45"
	logsCapturados := capturarLogsOperacion(t)
	var tipoPersistido int
	var tipoGestor int
	var contenidoEnviado string

	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/mst_solicitud_cotizacion/12":
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
			_, _ = io.WriteString(w, cabeceraBorrador)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/documento":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("no se pudo decodificar el documento: %v", err)
			}
			tipoPersistido = int(body["TipoDocumentoId"].(float64))
			_, _ = fmt.Fprintf(w,
				`{"Success":true,"Status":"201","Data":{"Id":21,"TipoDocumentoId":%d,"Nombre":"Anexo Ñandú.pdf","Enlace":%q,"Activo":true}}`,
				tipoCotizaciones, uid)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/documento/21":
			_, _ = fmt.Fprintf(w,
				`{"Success":true,"Data":{"Id":21,"TipoDocumentoId":%d,"Nombre":"Anexo Ñandú.pdf","Enlace":%q,"Activo":true}}`,
				tipoCotizaciones, uid)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/rel_mst_solicitud_cotizacion_documento":
			_, _ = io.WriteString(w, `{"Success":true,"Status":"201","Data":{"Id":31,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":21},"Activo":true}}`)
		default:
			http.NotFound(w, r)
		}
	})
	gestor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/document/uploadAnyFormat" {
			http.NotFound(w, r)
			return
		}
		var body []map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("no se pudo decodificar el payload del Gestor: %v", err)
			return
		}
		tipoGestor = int(body[0]["IdTipoDocumento"].(float64))
		if body[0]["nombre"] != "Anexo Ñandú.pdf" {
			t.Errorf("el gestor recibió un nombre distinto al original: %v", body[0]["nombre"])
		}
		contenidoEnviado, _ = body[0]["file"].(string)
		metadatos, ok := body[0]["metadatos"].(map[string]any)
		if !ok || metadatos["dato_a"] != operacionID || metadatos["dato_b"] != "12" {
			t.Errorf("metadatos de operación incorrectos: %v", body[0]["metadatos"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"Status":"200","res":{"Enlace":%q}}`, uid)
	})
	configurarHostsGestionDocumental(t, crud, gestor)

	nombre := "Anexo Ñandú.pdf"
	contenidoOriginal := base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba())
	documento, err := nuevoServicioDocumentoInformativo(tipoCotizaciones).Cargar(
		context.Background(),
		12,
		tipoCotizaciones,
		models.DocumentoInformativoEntrada{
			Nombre:      nombre,
			MimeType:    "application/pdf",
			File:        contenidoOriginal,
			OperacionID: operacionID,
		},
	)
	if err != nil {
		t.Fatalf("Cargar devolvió error: %v", err)
	}
	if documento.Nombre != "Anexo Ñandú.pdf" {
		t.Fatalf("Nombre devuelto = %q; se esperaba preservar el original", documento.Nombre)
	}
	if tipoPersistido != tipoCotizaciones {
		t.Fatalf("TipoDocumentoId persistido = %d, se esperaba %d", tipoPersistido, tipoCotizaciones)
	}
	if tipoGestor != 208 {
		t.Fatalf("IdTipoDocumento del Gestor = %d, se esperaba el valor configurado 208", tipoGestor)
	}
	if contenidoEnviado != contenidoOriginal {
		t.Fatal("el MID modificó la representación Base64 antes de enviarla al Gestor")
	}
	logsCapturados.mu.Lock()
	eventos := strings.Join(logsCapturados.mensajes, "\n")
	logsCapturados.mu.Unlock()
	for _, esperado := range []string{
		"operacion_id=" + operacionID, "solicitud_id=12",
		"etapa=carga_gestor estado=confirmada gestor_uid=" + uid,
		"etapa=referencia_cotizaciones estado=confirmada",
		"documento_id=21", "etapa=asociacion_solicitud estado=confirmada",
		"relacion_id=31",
	} {
		if !strings.Contains(eventos, esperado) {
			t.Errorf("falta la trazabilidad %q en los logs", esperado)
		}
	}
	if strings.Contains(eventos, contenidoOriginal) || strings.Contains(eventos, nombre) {
		t.Fatal("los logs de operación no deben contener el archivo ni su nombre")
	}
}

func TestLogOperacionNoExponeUIDNoVerificable(t *testing.T) {
	captura := capturarLogsOperacion(t)
	registrarOperacionDocumental(
		"e72a6e9a-b951-4e51-95bd-68e47f30f308", 12,
		"carga_gestor", "confirmada", "contenido-inesperado", 0, 0)
	captura.mu.Lock()
	eventos := strings.Join(captura.mensajes, "\n")
	captura.mu.Unlock()
	if !strings.Contains(eventos, "gestor_uid=no_verificable") ||
		strings.Contains(eventos, "contenido-inesperado") {
		t.Fatal("el UID inesperado debe indicarse sin exponer su contenido")
	}
}

func TestCargarRechazaOperacionInvalidaAntesDelGestor(t *testing.T) {
	var llamadas atomic.Int32
	gestor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadas.Add(1)
		http.Error(w, "no esperado", http.StatusInternalServerError)
	})
	configurarHostsGestionDocumental(t, http.NotFoundHandler(), gestor)
	_, err := nuevoServicioDocumentoInformativo(73).Cargar(
		context.Background(), 12, 73,
		models.DocumentoInformativoEntrada{OperacionID: "inválido"},
	)
	var documentoErr *DocumentoInformativoError
	if !errors.As(err, &documentoErr) || documentoErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("se esperaba rechazar el UUID inválido: %v", err)
	}
	if llamadas.Load() != 0 {
		t.Fatal("se llamó al Gestor con una operación inválida")
	}
}

func TestCargarRechazaSolicitudNoEditableSinEscrituras(t *testing.T) {
	casos := []struct {
		nombre          string
		statusSolicitud int
		cuerpoSolicitud string
		statusCabecera  int
		cuerpoCabecera  string
		estadoID        int
		estadoErr       error
		configInvalida  bool
		statusEsperado  int
		mensajeEsperado string
	}{
		{
			nombre: "solicitud inexistente", statusSolicitud: http.StatusNotFound,
			cuerpoSolicitud: solicitud404, estadoID: estadoBorradorDocumento,
			statusEsperado: http.StatusNotFound, mensajeEsperado: msgSolicitudInformativaNoExiste,
		},
		{
			nombre: "solicitud inactiva", statusSolicitud: http.StatusOK,
			cuerpoSolicitud: solicitudInactiva, estadoID: estadoBorradorDocumento,
			statusEsperado: http.StatusNotFound, mensajeEsperado: msgSolicitudInformativaNoExiste,
		},
		{
			nombre: "sin versión vigente", statusCabecera: http.StatusOK,
			cuerpoCabecera: `{"Success":true,"Status":"200","Data":[],"Total":0}`,
			estadoID:       estadoBorradorDocumento, statusEsperado: http.StatusConflict,
			mensajeEsperado: msgSolicitudSinVersion,
		},
		{
			nombre: "varias versiones vigentes", statusCabecera: http.StatusOK,
			cuerpoCabecera: `{"Success":true,"Status":"200","Data":[{"Id":1,"EstadoId":1},{"Id":2,"EstadoId":1}],"Total":2}`,
			estadoID:       estadoBorradorDocumento, statusEsperado: http.StatusConflict,
			mensajeEsperado: msgSolicitudVariasVersion,
		},
		{
			nombre: "estado distinto", statusCabecera: http.StatusOK,
			cuerpoCabecera: `{"Success":true,"Status":"200","Data":[{"Id":1,"EstadoId":2}],"Total":1}`,
			estadoID:       estadoBorradorDocumento, statusEsperado: http.StatusConflict,
			mensajeEsperado: msgSolicitudNoBorrador,
		},
		{
			nombre: "estado vigente ausente", statusCabecera: http.StatusOK,
			cuerpoCabecera: `{"Success":true,"Status":"200","Data":[{"Id":1,"EstadoId":0}],"Total":1}`,
			estadoID:       estadoBorradorDocumento, statusEsperado: http.StatusConflict,
			mensajeEsperado: msgSolicitudNoBorrador,
		},
		{
			nombre: "Id de estado no positivo", estadoID: 0,
			statusEsperado: http.StatusInternalServerError, mensajeEsperado: msgEstadoSolicitudNoConfigurado,
		},
		{
			nombre: "estado editable no configurado", estadoID: estadoBorradorDocumento,
			configInvalida: true, statusEsperado: http.StatusInternalServerError,
			mensajeEsperado: msgEstadoSolicitudNoConfigurado,
		},
		{
			nombre: "estado no resoluble", estadoErr: errParametroNoEncontrado,
			statusEsperado: http.StatusInternalServerError, mensajeEsperado: msgEstadoSolicitudNoConfigurado,
		},
		{
			nombre:         "error al resolver estado",
			estadoErr:      &errorConsultaParametro{status: http.StatusServiceUnavailable, causa: errors.New("parámetros no disponible")},
			statusEsperado: http.StatusBadGateway, mensajeEsperado: msgConsultarEstado,
		},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			var escriturasCRUD, escriturasGestor atomic.Int32
			crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/v1/mst_solicitud_cotizacion/12":
					status := caso.statusSolicitud
					if status == 0 {
						status = http.StatusOK
					}
					w.WriteHeader(status)
					if caso.cuerpoSolicitud != "" {
						_, _ = io.WriteString(w, caso.cuerpoSolicitud)
					} else {
						_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
					}
				case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
					status := caso.statusCabecera
					if status == 0 {
						status = http.StatusOK
					}
					w.WriteHeader(status)
					if caso.cuerpoCabecera != "" {
						_, _ = io.WriteString(w, caso.cuerpoCabecera)
					} else {
						_, _ = io.WriteString(w, cabeceraBorrador)
					}
				case r.Method == http.MethodPost:
					escriturasCRUD.Add(1)
					http.Error(w, "unexpected write", http.StatusInternalServerError)
				default:
					http.NotFound(w, r)
				}
			})
			gestor := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				escriturasGestor.Add(1)
				http.Error(w, "unexpected write", http.StatusInternalServerError)
			})
			configurarHostsGestionDocumental(t, crud, gestor)

			resolvedor := &resolvedorDocumentoInformativoFalso{
				id: 73, estadoID: caso.estadoID, estadoErr: caso.estadoErr,
			}
			config := configEditabilidadPrueba()
			if caso.configInvalida {
				config.CodigoEstadoEditable = ""
			}
			servicio := NewDocumentoInformativoService(resolvedor, config, resolvedor)
			_, err := servicio.Cargar(
				context.Background(), 12, 73,
				models.DocumentoInformativoEntrada{
					Nombre: "anexo.pdf", MimeType: "application/pdf",
					File:        base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba()),
					OperacionID: "e72a6e9a-b951-4e51-95bd-68e47f30f308",
				},
			)
			var documentoErr *DocumentoInformativoError
			if !errors.As(err, &documentoErr) ||
				documentoErr.StatusCode != caso.statusEsperado ||
				documentoErr.Message != caso.mensajeEsperado {
				t.Fatalf("error=%v; se esperaba (%d, %q)", err, caso.statusEsperado, caso.mensajeEsperado)
			}
			if escriturasCRUD.Load() != 0 || escriturasGestor.Load() != 0 {
				t.Fatalf("hubo escrituras externas: CRUD=%d Gestor=%d",
					escriturasCRUD.Load(), escriturasGestor.Load())
			}
		})
	}
}

func TestCargarInformaEstadosParcialesSinReintentar(t *testing.T) {
	casos := []struct {
		fallo, etapa, gestor, referencia, asociacion string
		post, get, asociar                           int32
	}{
		{"gestor", "carga_gestor", "desconocido", "no_creada", "no_creada", 0, 0, 0},
		{"gestor_rechazado", "carga_gestor", "fallida", "no_creada", "no_creada", 0, 0, 0},
		{"post", "referencia_cotizaciones", "confirmada", "desconocida", "no_creada", 1, 0, 0},
		{"get", "referencia_cotizaciones", "confirmada", "desconocida", "no_creada", 1, 1, 0},
		{"asociar", "asociacion_solicitud", "confirmada", "confirmada", "desconocida", 1, 1, 1},
		{"asociar_negado", "asociacion_solicitud", "confirmada", "confirmada", "desconocida", 1, 1, 1},
		{"asociar_sin_estado", "asociacion_solicitud", "confirmada", "confirmada", "desconocida", 1, 1, 1},
		{"asociar_respuesta_perdida", "asociacion_solicitud", "confirmada", "confirmada", "desconocida", 1, 1, 1},
	}
	for _, caso := range casos {
		t.Run(caso.fallo, func(t *testing.T) {
			var llamadasGestor, post, get, asociar atomic.Int32
			crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/v1/mst_solicitud_cotizacion/12":
					_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
				case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
					_, _ = io.WriteString(w, cabeceraBorrador)
				case r.Method == http.MethodPost && r.URL.Path == "/v1/documento":
					post.Add(1)
					if caso.fallo == "post" {
						http.Error(w, "fallo", http.StatusBadGateway)
						return
					}
					_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":21,"TipoDocumentoId":73,"Nombre":"anexo.pdf","Enlace":"uid-21","Activo":true}}`)
				case r.Method == http.MethodGet && r.URL.Path == "/v1/documento/21":
					get.Add(1)
					if caso.fallo == "get" {
						http.Error(w, "fallo", http.StatusBadGateway)
						return
					}
					_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":21,"TipoDocumentoId":73,"Nombre":"anexo.pdf","Enlace":"uid-21","Activo":true}}`)
				case r.Method == http.MethodPost && r.URL.Path == "/v1/rel_mst_solicitud_cotizacion_documento":
					asociar.Add(1)
					if caso.fallo == "asociar_negado" {
						_, _ = io.WriteString(w, `{"Success":false,"Data":{"Id":31,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":21},"Activo":true}}`)
						return
					}
					if caso.fallo == "asociar_sin_estado" {
						_, _ = io.WriteString(w, `{"Data":{"Id":31,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":21},"Activo":true}}`)
						return
					}
					if caso.fallo == "asociar_respuesta_perdida" {
						conexion, _, err := w.(http.Hijacker).Hijack()
						if err != nil {
							t.Errorf("no se pudo simular la pérdida de respuesta: %v", err)
							return
						}
						_ = conexion.Close()
						return
					}
					http.Error(w, "fallo", http.StatusBadGateway)
				default:
					http.NotFound(w, r)
				}
			})
			gestor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				llamadasGestor.Add(1)
				if caso.fallo == "gestor" || caso.fallo == "gestor_rechazado" {
					status := http.StatusBadGateway
					if caso.fallo == "gestor_rechazado" {
						status = http.StatusBadRequest
					}
					http.Error(w, "fallo", status)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"Status":"200","res":{"Enlace":"uid-21"}}`)
			})
			configurarHostsGestionDocumental(t, crud, gestor)
			_, err := nuevoServicioDocumentoInformativo(73).Cargar(
				context.Background(), 12, 73,
				models.DocumentoInformativoEntrada{
					Nombre: "anexo.pdf", MimeType: "application/pdf",
					File: base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba()),
				},
			)
			var parcial *DocumentoInformativoError
			if !errors.As(err, &parcial) || !parcial.ResultadoParcial ||
				parcial.Etapa != caso.etapa || parcial.EstadoGestor != caso.gestor ||
				parcial.EstadoReferencia != caso.referencia || parcial.EstadoAsociacion != caso.asociacion {
				t.Fatalf("estado parcial inesperado: %+v, error=%v", parcial, err)
			}
			if llamadasGestor.Load() != 1 || post.Load() != caso.post ||
				get.Load() != caso.get || asociar.Load() != caso.asociar {
				t.Fatalf("llamadas gestor=%d post=%d get=%d asociar=%d",
					llamadasGestor.Load(), post.Load(), get.Load(), asociar.Load())
			}
		})
	}
}

func TestListarFiltraConElTipoDinámicoDeCotizaciones(t *testing.T) {
	const tipoCotizaciones = 73
	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/mst_solicitud_cotizacion/12":
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
		case "/v1/rel_mst_solicitud_cotizacion_documento":
			_, _ = io.WriteString(w, `{"Success":true,"Data":[
				{"Id":1,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":41,"TipoDocumentoId":73,"Nombre":"informativo.pdf","Enlace":"uid-41","Activo":true},"Activo":true},
				{"Id":2,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":42,"TipoDocumentoId":8501,"Nombre":"otro.pdf","Enlace":"uid-42","Activo":true},"Activo":true}
			]}`)
		default:
			http.NotFound(w, r)
		}
	})
	configurarHostsGestionDocumental(t, crud, http.NotFoundHandler())

	documentos, err := nuevoServicioDocumentoInformativo(tipoCotizaciones).Listar(
		context.Background(), 12, tipoCotizaciones)
	if err != nil {
		t.Fatalf("Listar devolvió error: %v", err)
	}
	if len(documentos) != 1 || documentos[0].Id != 41 {
		t.Fatalf("documentos = %#v; se esperaba solo el registro de tipo %d", documentos, tipoCotizaciones)
	}
}

func TestRetirarRechazaEstadoNoEditableSinDesactivarAsociacion(t *testing.T) {
	var llamadasSolicitud atomic.Int32
	var llamadasRetiro atomic.Int32
	var llamadasGestor atomic.Int32
	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/mst_solicitud_cotizacion/12":
			llamadasSolicitud.Add(1)
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/rel_mst_solicitud_cotizacion_documento":
			_, _ = io.WriteString(w, `{"Success":true,"Data":[
				{"Id":31,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":41,"TipoDocumentoId":73,"Nombre":"anexo.pdf","Enlace":"uid-41","Activo":true},"Activo":true}
			]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
			_, _ = io.WriteString(w, `{"Success":true,"Status":"200","Data":[{"Id":1,"EstadoId":2}],"Total":1}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/rel_mst_solicitud_cotizacion_documento/31":
			llamadasRetiro.Add(1)
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":31,"Activo":false}}`)
		default:
			http.NotFound(w, r)
		}
	})
	gestor := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadasGestor.Add(1)
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	})
	configurarHostsGestionDocumental(t, crud, gestor)

	err := nuevoServicioDocumentoInformativo(73).Retirar(context.Background(), 12, 41, 73)
	var documentoErr *DocumentoInformativoError
	if !errors.As(err, &documentoErr) ||
		documentoErr.StatusCode != http.StatusConflict ||
		documentoErr.Message != msgSolicitudNoBorrador {
		t.Fatalf("Retirar produjo error %v; se esperaba 409 por estado no editable", err)
	}
	if llamadasRetiro.Load() != 0 || llamadasGestor.Load() != 0 {
		t.Fatalf("se intentó retirar/escribir: retiros=%d Gestor=%d",
			llamadasRetiro.Load(), llamadasGestor.Load())
	}
	if llamadasSolicitud.Load() != 1 {
		t.Fatalf("el maestro se consultó %d veces; se esperaba una consulta", llamadasSolicitud.Load())
	}
}

func TestRetirarRechazaSolicitudInexistenteSinEscrituras(t *testing.T) {
	var llamadasCRUD atomic.Int32
	var llamadasGestor atomic.Int32
	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadasCRUD.Add(1)
		if r.Method == http.MethodGet && r.URL.Path == "/v1/mst_solicitud_cotizacion/12" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, solicitud404)
			return
		}
		http.NotFound(w, r)
	})
	gestor := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadasGestor.Add(1)
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	})
	configurarHostsGestionDocumental(t, crud, gestor)

	err := nuevoServicioDocumentoInformativo(73).Retirar(context.Background(), 12, 41, 73)
	var documentoErr *DocumentoInformativoError
	if !errors.As(err, &documentoErr) ||
		documentoErr.StatusCode != http.StatusNotFound ||
		documentoErr.Message != msgSolicitudInformativaNoExiste {
		t.Fatalf("Retirar produjo error %v; se esperaba 404 por solicitud inexistente", err)
	}
	if llamadasCRUD.Load() != 1 || llamadasGestor.Load() != 0 {
		t.Fatalf("se hicieron llamadas externas inesperadas: CRUD=%d Gestor=%d",
			llamadasCRUD.Load(), llamadasGestor.Load())
	}
}

func TestContenidoValidaTipoCotizacionesAntesDeConsultarGestor(t *testing.T) {
	const tipoCotizaciones = 73
	var llamadasGestor atomic.Int32
	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/mst_solicitud_cotizacion/12":
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
		case "/v1/rel_mst_solicitud_cotizacion_documento":
			_, _ = io.WriteString(w, `{"Success":true,"Data":[
				{"Id":1,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":41,"TipoDocumentoId":73,"Nombre":"anexo.pdf","Enlace":"uid-41","Activo":true},"Activo":true}
			]}`)
		default:
			http.NotFound(w, r)
		}
	})
	gestor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadasGestor.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"file":"YQ=="}`)
	})
	configurarHostsGestionDocumental(t, crud, gestor)

	archivo, err := nuevoServicioDocumentoInformativo(tipoCotizaciones).Contenido(
		context.Background(), 12, 41, tipoCotizaciones)
	if err != nil {
		t.Fatalf("Contenido del tipo correcto devolvió error: %v", err)
	}
	if archivo.Nombre != "anexo.pdf" || archivo.File != "YQ==" || llamadasGestor.Load() != 1 {
		t.Fatalf("archivo=%#v, llamadasGestor=%d", archivo, llamadasGestor.Load())
	}

	_, err = nuevoServicioDocumentoInformativo(tipoCotizaciones).Contenido(context.Background(), 12, 41, 74)
	var documentoErr *DocumentoInformativoError
	if !errors.As(err, &documentoErr) || documentoErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("tipo distinto produjo error %v; se esperaba 400", err)
	}
	if llamadasGestor.Load() != 1 {
		t.Fatalf("el Gestor fue consultado con tipo incorrecto; llamadas=%d", llamadasGestor.Load())
	}
}

func TestRetirarDesactivaSoloLaAsociacionDocumentoInformativo(t *testing.T) {
	const tipoCotizaciones = 73
	const nombre = "anexo.pdf"
	contenidoOriginal := base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba())
	asociacionActiva := false
	var tipoPersistido int
	var tipoGestor int
	var contenidoCargado string
	var llamadasRetiro int
	var llamadasCargaGestor int
	var llamadasContenidoGestor int
	var llamadasEliminarGestor int

	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/mst_solicitud_cotizacion/12":
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":12,"Activo":true}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/hist_mst_solicitud_cotizacion":
			_, _ = io.WriteString(w, cabeceraBorrador)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/documento":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("no se pudo decodificar la referencia: %v", err)
				return
			}
			tipoPersistido = int(body["TipoDocumentoId"].(float64))
			_, _ = fmt.Fprintf(w,
				`{"Success":true,"Data":{"Id":41,"TipoDocumentoId":%d,"Nombre":%q,"Enlace":"uid-41","Activo":true}}`,
				tipoCotizaciones, nombre)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/documento/41":
			_, _ = fmt.Fprintf(w,
				`{"Success":true,"Data":{"Id":41,"TipoDocumentoId":%d,"Nombre":%q,"Enlace":"uid-41","Activo":true}}`,
				tipoCotizaciones, nombre)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/rel_mst_solicitud_cotizacion_documento":
			asociacionActiva = true
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":31,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":41},"Activo":true}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/rel_mst_solicitud_cotizacion_documento":
			if asociacionActiva {
				_, _ = io.WriteString(w, `{"Success":true,"Data":[
					{"Id":31,"MstSolicitudCotizacionId":{"Id":12},"DocumentoId":{"Id":41,"TipoDocumentoId":73,"Nombre":"anexo.pdf","Enlace":"uid-41","Activo":true},"Activo":true}
				]}`)
			} else {
				_, _ = io.WriteString(w, `{"Success":true,"Data":[]}`)
			}
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/rel_mst_solicitud_cotizacion_documento/31":
			llamadasRetiro++
			asociacionActiva = false
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":31,"Activo":false}}`)
		default:
			http.NotFound(w, r)
		}
	})
	gestor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/document/uploadAnyFormat":
			llamadasCargaGestor++
			var body []map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("no se pudo decodificar la carga del Gestor: %v", err)
				return
			}
			tipoGestor = int(body[0]["IdTipoDocumento"].(float64))
			contenidoCargado, _ = body[0]["file"].(string)
			_, _ = io.WriteString(w, `{"Status":"200","res":{"Enlace":"uid-41"}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/document/uid-41":
			llamadasContenidoGestor++
			_, _ = fmt.Fprintf(w, `{"file":%q}`, contenidoOriginal)
		case r.Method == http.MethodDelete:
			llamadasEliminarGestor++
			http.Error(w, "no se debe eliminar el binario", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	})
	configurarHostsGestionDocumental(t, crud, gestor)

	servicio := nuevoServicioDocumentoInformativo(tipoCotizaciones)
	documento, err := servicio.Cargar(context.Background(), 12, tipoCotizaciones,
		models.DocumentoInformativoEntrada{
			Nombre: nombre, MimeType: "application/pdf", File: contenidoOriginal,
			OperacionID: "e72a6e9a-b951-4e51-95bd-68e47f30f308",
		})
	if err != nil {
		t.Fatalf("Cargar devolvió error: %v", err)
	}
	if documento.Id != 41 || documento.Nombre != nombre ||
		tipoPersistido != tipoCotizaciones || tipoGestor != 208 ||
		contenidoCargado != contenidoOriginal || llamadasCargaGestor != 1 {
		t.Fatalf("resultado de carga inesperado: documento=%+v tipoPersistido=%d tipoGestor=%d",
			documento, tipoPersistido, tipoGestor)
	}

	documentos, err := servicio.Listar(context.Background(), 12, tipoCotizaciones)
	if err != nil {
		t.Fatalf("Listar devolvió error: %v", err)
	}
	if len(documentos) != 1 || documentos[0].Id != documento.Id {
		t.Fatalf("listado después de la carga = %#v; se esperaba el documento creado", documentos)
	}

	archivo, err := servicio.Contenido(context.Background(), 12, documento.Id, tipoCotizaciones)
	if err != nil {
		t.Fatalf("Contenido devolvió error: %v", err)
	}
	if archivo.Nombre != nombre || archivo.File != contenidoOriginal || llamadasContenidoGestor != 1 {
		t.Fatalf("contenido inesperado: archivo=%+v llamadasGestor=%d", archivo, llamadasContenidoGestor)
	}

	if err := servicio.Retirar(context.Background(), 12, 41, tipoCotizaciones); err != nil {
		t.Fatalf("Retirar devolvió error: %v", err)
	}
	if llamadasRetiro != 1 {
		t.Fatalf("llamadas de retiro = %d; se esperaba una", llamadasRetiro)
	}

	documentos, err = servicio.Listar(context.Background(), 12, tipoCotizaciones)
	if err != nil {
		t.Fatalf("Listar después del retiro devolvió error: %v", err)
	}
	if len(documentos) != 0 {
		t.Fatalf("documentos activos después del retiro = %#v; se esperaba una lista vacía", documentos)
	}
	if llamadasEliminarGestor != 0 {
		t.Fatalf("se intentó eliminar el binario del Gestor %d veces", llamadasEliminarGestor)
	}
}

func TestOperacionesRechazanTipoCotizacionesInvalidoSinLlamarServicios(t *testing.T) {
	var llamadas atomic.Int32
	servicio := nuevoServicioDocumentoInformativo(73)
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadas.Add(1)
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	}))
	defer servidor.Close()
	anterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	if err := beego.AppConfig.Set(claveHostCotizaciones, servidor.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar Cotizaciones: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set(claveHostCotizaciones, anterior) })

	_, listarErr := servicio.Listar(context.Background(), 12, 0)
	_, cargarErr := servicio.Cargar(context.Background(), 12, -1, models.DocumentoInformativoEntrada{})
	_, contenidoErr := servicio.Contenido(context.Background(), 12, 41, 0)
	retirarErr := servicio.Retirar(context.Background(), 12, 41, -1)
	for _, err := range []error{listarErr, cargarErr, contenidoErr, retirarErr} {
		var documentoErr *DocumentoInformativoError
		if !errors.As(err, &documentoErr) || documentoErr.StatusCode != http.StatusBadRequest {
			t.Fatalf("error de tipo inválido = %v; se esperaba 400", err)
		}
	}
	if llamadas.Load() != 0 {
		t.Fatalf("se hicieron %d llamadas externas con tipo inválido", llamadas.Load())
	}
}

func TestTodasLasOperacionesRechazanUnTipoDistintoDeDOCINFOR(t *testing.T) {
	resolvedor := &resolvedorDocumentoInformativoFalso{id: 73}
	servicio := NewDocumentoInformativoService(resolvedor, configEditabilidadPrueba(), resolvedor)
	var llamadasCRUD atomic.Int32
	var llamadasGestor atomic.Int32
	crud := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadasCRUD.Add(1)
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	})
	gestor := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadasGestor.Add(1)
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	})
	configurarHostsGestionDocumental(t, crud, gestor)

	_, listarErr := servicio.Listar(context.Background(), 12, 74)
	_, cargarErr := servicio.Cargar(context.Background(), 12, 74, models.DocumentoInformativoEntrada{})
	_, contenidoErr := servicio.Contenido(context.Background(), 12, 41, 74)
	retirarErr := servicio.Retirar(context.Background(), 12, 41, 74)
	for _, err := range []error{listarErr, cargarErr, contenidoErr, retirarErr} {
		var documentoErr *DocumentoInformativoError
		if !errors.As(err, &documentoErr) || documentoErr.StatusCode != http.StatusBadRequest {
			t.Fatalf("tipo distinto produjo error %v; se esperaba 400", err)
		}
	}
	if resolvedor.llamadas != 4 ||
		resolvedor.tipo != "TIP_DOC_COT" ||
		resolvedor.codigo != "DOC_INFOR" ||
		resolvedor.area != "COTIZACIONES" {
		t.Fatalf("consultas autoritativas inesperadas: %+v", resolvedor)
	}
	if llamadasCRUD.Load() != 0 || llamadasGestor.Load() != 0 {
		t.Fatalf("se invocaron servicios externos: CRUD=%d Gestor=%d",
			llamadasCRUD.Load(), llamadasGestor.Load())
	}
}

func TestFalloDelCatalogoImpideTodasLasOperaciones(t *testing.T) {
	resolvedor := &resolvedorDocumentoInformativoFalso{err: errors.New("catálogo inaccesible")}
	servicio := NewDocumentoInformativoService(resolvedor, configEditabilidadPrueba(), resolvedor)
	var llamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadas.Add(1)
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	}))
	defer servidor.Close()
	anterior, _ := beego.AppConfig.String(claveHostCotizaciones)
	if err := beego.AppConfig.Set(claveHostCotizaciones, servidor.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar Cotizaciones: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set(claveHostCotizaciones, anterior) })

	_, listarErr := servicio.Listar(context.Background(), 12, 73)
	_, cargarErr := servicio.Cargar(context.Background(), 12, 73, models.DocumentoInformativoEntrada{})
	_, contenidoErr := servicio.Contenido(context.Background(), 12, 41, 73)
	retirarErr := servicio.Retirar(context.Background(), 12, 41, 73)
	for _, err := range []error{listarErr, cargarErr, contenidoErr, retirarErr} {
		var documentoErr *DocumentoInformativoError
		if !errors.As(err, &documentoErr) || documentoErr.StatusCode != http.StatusBadGateway {
			t.Fatalf("fallo de catálogo produjo error %v; se esperaba 502", err)
		}
	}
	if resolvedor.llamadas != 4 || llamadas.Load() != 0 {
		t.Fatalf("resolver=%d llamadas externas=%d", resolvedor.llamadas, llamadas.Load())
	}
}

func TestCargaRechazaContenidoAntesDeInvocarServicios(t *testing.T) {
	var llamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadas.Add(1)
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	}))
	defer servidor.Close()
	anteriorCRUD, _ := beego.AppConfig.String(claveHostCotizaciones)
	anteriorGestor, _ := beego.AppConfig.String(claveHostGestorDocumental)
	if err := beego.AppConfig.Set(claveHostCotizaciones, servidor.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar Cotizaciones: %v", err)
	}
	if err := beego.AppConfig.Set(claveHostGestorDocumental, servidor.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar el Gestor Documental: %v", err)
	}
	t.Cleanup(func() {
		_ = beego.AppConfig.Set(claveHostCotizaciones, anteriorCRUD)
		_ = beego.AppConfig.Set(claveHostGestorDocumental, anteriorGestor)
	})

	_, err := nuevoServicioDocumentoInformativo(73).Cargar(
		context.Background(),
		12,
		73,
		models.DocumentoInformativoEntrada{
			Nombre:   "falso.pdf",
			MimeType: "application/pdf",
			File:     base64.StdEncoding.EncodeToString(htmlGestionDocumentalDePrueba()),
		},
	)
	var documentoErr *DocumentoInformativoError
	if !errors.As(err, &documentoErr) || documentoErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("contenido incompatible produjo error %v; se esperaba 400", err)
	}
	if llamadas.Load() != 0 {
		t.Fatalf("la carga inválida invocó servicios %d veces", llamadas.Load())
	}
}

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
	"testing"
	"time"

	"github.com/udistrital/cotizaciones_mid/models"
)

type cabeceraOfertaDocumentoPrueba struct {
	estadoID                      int
	fechaCierre                   string
	cargasGestor                  *int
	gestorStatus                  int
	gestorBody                    string
	gestorSinRespuesta            bool
	gestorDemorarRespuesta        bool
	documentoPostStatus           int
	documentoPostBody             string
	documentoRequeridoTipoID      int
	documentoRequeridoSolicitudID int
	documentoRequeridoObligatorio bool
	documentoRequeridoActivo      bool
	documentoRequeridoNoExiste    bool
	documentoRequeridoStatus      int
	asociacionPostStatus          int
	asociacionPostBody            string
	asociacionGetStatus           int
	asociacionGetBody             string
	relacionesOfertaSegunda       string
	consultasRelacionesOferta     int
}

type resolvedorEstadoOfertaDocumentoPrueba struct {
	estados map[string]int
	tipos   map[string]int
	err     error
	errTipo error
}

func (r *resolvedorEstadoOfertaDocumentoPrueba) ResolverPorCodigo(
	_ context.Context,
	_, codigo string,
) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	id, ok := r.estados[codigo]
	if !ok {
		return 0, fmt.Errorf("estado %s no configurado en la prueba", codigo)
	}
	return id, nil
}

func (r *resolvedorEstadoOfertaDocumentoPrueba) ResolverPorCodigoEnArea(
	_ context.Context,
	_, codigo, _ string,
) (int, error) {
	if r.errTipo != nil {
		return 0, r.errTipo
	}
	if id, ok := r.tipos[codigo]; ok {
		return id, nil
	}
	return 4, nil
}

func nuevoServicioDocumentoOfertaProveedorPrueba(
	t *testing.T,
	relacionesOferta string,
	invitacionOferta ...int,
) (*DocumentoOfertaProveedorService, *[]string, *cabeceraOfertaDocumentoPrueba) {
	t.Helper()
	invitacionID := 21
	if len(invitacionOferta) > 0 {
		invitacionID = invitacionOferta[0]
	}
	var rutasCRUD []string
	cabecera := &cabeceraOfertaDocumentoPrueba{
		fechaCierre:                   "2026-12-14",
		documentoRequeridoTipoID:      4,
		documentoRequeridoSolicitudID: 35,
		documentoRequeridoObligatorio: true,
		documentoRequeridoActivo:      true,
	}
	idsEstados := make(map[string]int)
	for i, codigo := range codigosEstadoSolicitud() {
		idsEstados[codigo] = i + 1
	}
	cabecera.estadoID = idsEstados[EstadoEnviada]
	parametros := &resolvedorEstadoOfertaDocumentoPrueba{estados: idsEstados}
	cargasGestor := 0
	cabecera.cargasGestor = &cargasGestor
	nombreDocumento := "rut.pdf"
	crud := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rutasCRUD = append(rutasCRUD, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/mst_solicitud_cotizacion/35":
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":35,"Activo":true}}`)
		case "/v1/rel_solicitud_cotizacion_proveedor":
			_, _ = io.WriteString(w, `{"Success":true,"Data":[{"Id":21,"MstSolicitudCotizacionId":{"Id":35},"ProveedorId":3,"Activo":true}]}`)
		case "/v1/mst_cotizacion":
			_, _ = fmt.Fprintf(w, `{"Success":true,"Data":[{"Id":77,"RelSolicitudCotizacionProveedorId":{"Id":%d},"Activo":true}]}`, invitacionID)
		case "/v1/hist_mst_solicitud_cotizacion":
			_, _ = fmt.Fprintf(w, `{"Success":true,"Data":[{"Id":46,"EstadoId":%d,"FechaCierre":%q}],"Total":1}`,
				cabecera.estadoID, cabecera.fechaCierre)
		case "/v1/documento_cotizacion":
			if r.Method == http.MethodGet {
				cabecera.consultasRelacionesOferta++
				if cabecera.consultasRelacionesOferta > 1 &&
					cabecera.relacionesOfertaSegunda != "" {
					_, _ = fmt.Fprintf(w, `{"Success":true,"Data":[%s]}`,
						cabecera.relacionesOfertaSegunda)
					return
				}
			}
			if r.Method == http.MethodPost {
				if cabecera.asociacionPostStatus != 0 {
					w.WriteHeader(cabecera.asociacionPostStatus)
					_, _ = io.WriteString(w, cabecera.asociacionPostBody)
					return
				}
				_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":88,"CotizacionId":{"Id":77},"DocumentoRequeridoId":{"Id":5},"DocumentoId":{"Id":70},"Activo":true,"FechaCreacion":"2026-12-08T10:30:00-05:00"}}`)
				return
			}
			_, _ = fmt.Fprintf(w, `{"Success":true,"Data":[%s]}`, relacionesOferta)
		case "/v1/documento_cotizacion/88":
			if cabecera.asociacionGetStatus != 0 {
				w.WriteHeader(cabecera.asociacionGetStatus)
				_, _ = io.WriteString(w, cabecera.asociacionGetBody)
				return
			}
			_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":88,"CotizacionId":{"Id":77},"DocumentoRequeridoId":{"Id":5},"DocumentoId":{"Id":70},"Activo":true,"FechaCreacion":"2026-12-08T10:30:00-05:00"}}`)
		case "/v1/documento":
			if r.Method == http.MethodPost {
				if cabecera.documentoPostStatus != 0 {
					w.WriteHeader(cabecera.documentoPostStatus)
					_, _ = io.WriteString(w, cabecera.documentoPostBody)
					return
				}
				nombreDocumento = "Certificado_Experiencia_2026.pdf"
				_, _ = io.WriteString(w, `{"Success":true,"Data":{"Id":70,"TipoDocumentoId":4,"Nombre":"Certificado_Experiencia_2026.pdf","Enlace":"uid-70","Activo":true}}`)
				return
			}
			http.NotFound(w, r)
		case "/v1/documento_requerido/5":
			if cabecera.documentoRequeridoNoExiste {
				http.NotFound(w, r)
				return
			}
			if cabecera.documentoRequeridoStatus != 0 {
				w.WriteHeader(cabecera.documentoRequeridoStatus)
				return
			}
			_, _ = fmt.Fprintf(
				w,
				`{"Success":true,"Data":{"Id":5,"SolicitudCotizacionId":{"Id":%d},"TipoDocumentoId":%d,"Descripcion":"RUT","Obligatorio":%t,"Activo":%t}}`,
				cabecera.documentoRequeridoSolicitudID,
				cabecera.documentoRequeridoTipoID,
				cabecera.documentoRequeridoObligatorio,
				cabecera.documentoRequeridoActivo,
			)
		case "/v1/documento/70":
			_, _ = fmt.Fprintf(w, `{"Success":true,"Data":{"Id":70,"TipoDocumentoId":4,"Nombre":"%s","Enlace":"uid-70","Activo":true}}`, nombreDocumento)
		default:
			http.NotFound(w, r)
		}
	})
	gestor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/document/uploadAnyFormat" {
			cargasGestor++
			if cabecera.gestorDemorarRespuesta {
				time.Sleep(1500 * time.Millisecond)
				return
			}
			if cabecera.gestorSinRespuesta {
				conexion, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Errorf("no se pudo simular la pérdida de respuesta de Gestor: %v", err)
					return
				}
				_ = conexion.Close()
				return
			}
			if cabecera.gestorStatus != 0 {
				w.WriteHeader(cabecera.gestorStatus)
				_, _ = io.WriteString(w, cabecera.gestorBody)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"Status":"200","res":{"Enlace":"uid-70"}}`)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/v1/document/uid-70" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"file":"dGVzdA=="}`)
	})
	configurarHostsGestionDocumental(t, crud, gestor)

	proveedor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/proveedor/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"Success":true,"Data":[{"Id":3,"TerceroId":9,"Activo":true}]}`)
	}))
	t.Cleanup(proveedor.Close)
	configurarHostCRUDOferentesSolicitud(t, claveHostProveedores, proveedor.URL)

	return NewDocumentoOfertaProveedorService(
		DocumentoOfertaProveedorConfig{
			Roles:                        map[GrupoRol][]string{GrupoProveedor: {"PROVEEDOR"}},
			TipoParametroEstadoSolicitud: "EST_SOL_COT",
			Ahora: func() time.Time {
				return time.Date(2026, time.December, 8, 12, 0, 0, 0, zonaColombia)
			},
		},
		parametros,
		sesionFalsa{sesion: Sesion{TerceroId: 9, Roles: []string{"PROVEEDOR"}}},
	), &rutasCRUD, cabecera
}

func asociacionDocumentoOfertaPrueba(id int) string {
	return asociacionDocumentoOfertaCotizacionPrueba(id, 77)
}

func assertSinEscriturasDocumentoOferta(
	t *testing.T,
	operaciones []string,
	cabecera *cabeceraOfertaDocumentoPrueba,
) {
	t.Helper()
	for _, operacion := range operaciones {
		if strings.HasPrefix(operacion, http.MethodPost+" ") {
			t.Fatalf("se intentó una escritura CRUD antes del rechazo: %s", operacion)
		}
	}
	if *cabecera.cargasGestor != 0 {
		t.Fatalf("se intentó cargar en Gestor antes del rechazo: %d", *cabecera.cargasGestor)
	}
}

func asociacionDocumentoOfertaCotizacionPrueba(id, cotizacionID int) string {
	return fmt.Sprintf(
		`{"Id":%d,"CotizacionId":{"Id":%d},"DocumentoRequeridoId":{"Id":5,"TipoDocumentoId":4,"Descripcion":"RUT","Obligatorio":true},"DocumentoId":{"Id":70},"Activo":true,"FechaCreacion":"2026-12-08T10:30:00-05:00"}`,
		id, cotizacionID,
	)
}

func TestValidarEntradaDocumentoOfertaValidaArchivoSinEscribirServicios(t *testing.T) {
	entrada := models.DocumentoOfertaProveedorEntrada{
		DocumentoRequeridoId: 5,
		Nombre:               "rut.pdf",
		MimeType:             "application/pdf",
		File:                 base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba()),
	}
	archivo, err := validarEntradaDocumentoOferta(entrada)
	if err != nil {
		t.Fatalf("entrada válida rechazada: %v", err)
	}
	if archivo.Nombre != entrada.Nombre || archivo.MimeType != entrada.MimeType ||
		archivo.File != entrada.File {
		t.Fatalf("la entrada preparada difiere del archivo original: %+v", archivo)
	}
}

func TestCargarDocumentoOfertaConfirmaAsociacionConCotizacionPersistida(t *testing.T) {
	servicio, operaciones, cabecera := nuevoServicioDocumentoOfertaProveedorPrueba(t, "")
	documento, err := servicio.Cargar(
		context.Background(),
		35,
		3,
		77,
		models.DocumentoOfertaProveedorEntrada{
			DocumentoRequeridoId: 5,
			Nombre:               "Certificado_Experiencia_2026.pdf",
			MimeType:             "application/pdf",
			File:                 base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba()),
		},
	)
	if err != nil {
		t.Fatalf("la carga autorizada no fue confirmada: %v", err)
	}
	if documento.DocumentoCotizacionId != 88 ||
		documento.DocumentoId != 70 ||
		documento.DocumentoRequeridoId != 5 ||
		documento.Nombre != "Certificado_Experiencia_2026.pdf" {
		t.Fatalf("la asociación confirmada no conserva sus identificadores/nombre: %+v", documento)
	}
	var escriturasCRUD []string
	for _, operacion := range *operaciones {
		if strings.HasPrefix(operacion, http.MethodPost+" ") {
			escriturasCRUD = append(escriturasCRUD, operacion)
		}
	}
	if len(escriturasCRUD) != 2 ||
		escriturasCRUD[0] != "POST /v1/documento" ||
		escriturasCRUD[1] != "POST /v1/documento_cotizacion" {
		t.Fatalf("secuencia de escrituras CRUD inesperada: %v", escriturasCRUD)
	}
	if *cabecera.cargasGestor != 1 {
		t.Fatalf("cargas en Gestor=%d; se esperaba una carga confirmada", *cabecera.cargasGestor)
	}
}

func TestCargarDocumentoOfertaRechazaClasificacionIncompatibleAntesDeEscribir(t *testing.T) {
	casos := []struct {
		nombre        string
		obligatorio   bool
		tipoID        int
		tiposCatalogo map[string]int
	}{
		{
			nombre:        "obligatorio con tipo complementario",
			obligatorio:   true,
			tipoID:        5,
			tiposCatalogo: map[string]int{"DOC_REQ": 4, "DOC_COMP": 5},
		},
		{
			nombre:        "complementario con tipo obligatorio",
			obligatorio:   false,
			tipoID:        4,
			tiposCatalogo: map[string]int{"DOC_REQ": 4, "DOC_COMP": 5},
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			servicio, operaciones, cabecera :=
				nuevoServicioDocumentoOfertaProveedorPrueba(t, "")
			cabecera.documentoRequeridoObligatorio = caso.obligatorio
			cabecera.documentoRequeridoTipoID = caso.tipoID
			servicio.parametros.(*resolvedorEstadoOfertaDocumentoPrueba).tipos =
				caso.tiposCatalogo

			_, err := servicio.Cargar(
				context.Background(), 35, 3, 77,
				models.DocumentoOfertaProveedorEntrada{
					DocumentoRequeridoId: 5,
					Nombre:               "rut.pdf",
					MimeType:             "application/pdf",
					File:                 base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba()),
				},
			)

			if estadoHTTP(err) != http.StatusUnprocessableEntity ||
				mensajeError(err) != msgClasificacionDocumentoIncompatible {
				t.Fatalf("rechazo de clasificación = %v; se esperaba 422 %q",
					err, msgClasificacionDocumentoIncompatible)
			}
			assertSinEscriturasDocumentoOferta(t, *operaciones, cabecera)
		})
	}
}

func TestCargarDocumentoOfertaRechazaRequisitosNoAplicablesAntesDeEscribir(t *testing.T) {
	casos := []struct {
		nombre     string
		configurar func(*cabeceraOfertaDocumentoPrueba)
	}{
		{
			nombre: "requisito inexistente",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.documentoRequeridoNoExiste = true
			},
		},
		{
			nombre: "requisito inactivo",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.documentoRequeridoActivo = false
			},
		},
		{
			nombre: "requisito de otra solicitud",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.documentoRequeridoSolicitudID = 36
			},
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			servicio, operaciones, cabecera :=
				nuevoServicioDocumentoOfertaProveedorPrueba(t, "")
			caso.configurar(cabecera)

			_, err := servicio.Cargar(
				context.Background(), 35, 3, 77,
				models.DocumentoOfertaProveedorEntrada{
					DocumentoRequeridoId: 5,
					Nombre:               "rut.pdf",
					MimeType:             "application/pdf",
					File:                 base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba()),
				},
			)

			if estadoHTTP(err) != http.StatusNotFound ||
				mensajeError(err) != "El documento requerido no pertenece a la solicitud" {
				t.Fatalf("requisito no aplicable = %v; se esperaba 404", err)
			}
			assertSinEscriturasDocumentoOferta(t, *operaciones, cabecera)
		})
	}
}

func TestCargarDocumentoOfertaDistingueFallosDeDependenciasAntesDeEscribir(t *testing.T) {
	casos := []struct {
		nombre     string
		configurar func(*DocumentoOfertaProveedorService, *cabeceraOfertaDocumentoPrueba)
	}{
		{
			nombre: "CRUD no responde al consultar el requisito",
			configurar: func(_ *DocumentoOfertaProveedorService, c *cabeceraOfertaDocumentoPrueba) {
				c.documentoRequeridoStatus = http.StatusServiceUnavailable
			},
		},
		{
			nombre: "catálogo no responde",
			configurar: func(s *DocumentoOfertaProveedorService, _ *cabeceraOfertaDocumentoPrueba) {
				s.parametros.(*resolvedorEstadoOfertaDocumentoPrueba).errTipo =
					errors.New("parámetros no disponible")
			},
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			servicio, operaciones, cabecera :=
				nuevoServicioDocumentoOfertaProveedorPrueba(t, "")
			caso.configurar(servicio, cabecera)

			_, err := servicio.Cargar(
				context.Background(), 35, 3, 77,
				models.DocumentoOfertaProveedorEntrada{
					DocumentoRequeridoId: 5,
					Nombre:               "rut.pdf",
					MimeType:             "application/pdf",
					File:                 base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba()),
				},
			)

			if estadoHTTP(err) != http.StatusBadGateway ||
				mensajeError(err) != msgConsultarDocumentosOferta {
				t.Fatalf("fallo de dependencia = %v; se esperaba 502 %q",
					err, msgConsultarDocumentosOferta)
			}
			assertSinEscriturasDocumentoOferta(t, *operaciones, cabecera)
		})
	}
}

func TestCargarDocumentoOfertaClasificaResultadosParciales(t *testing.T) {
	casos := []struct {
		nombre, etapa, gestor, referencia, asociacion string
		configurar                                    func(*cabeceraOfertaDocumentoPrueba)
		documentoID                                   int
		timeout                                       bool
	}{
		{
			nombre: "rechazo HTTP confirmado por Gestor",
			etapa:  "carga_gestor", gestor: "fallida",
			referencia: "no_creada", asociacion: "no_creada",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.gestorStatus = http.StatusBadRequest
				c.gestorBody = `{"Message":"archivo rechazado"}`
			},
		},
		{
			nombre: "rechazo explícito en respuesta de Gestor",
			etapa:  "carga_gestor", gestor: "fallida",
			referencia: "no_creada", asociacion: "no_creada",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.gestorStatus = http.StatusOK
				c.gestorBody = `{"Status":"400","res":null}`
			},
		},
		{
			nombre: "respuesta perdida de Gestor",
			etapa:  "carga_gestor", gestor: "desconocida",
			referencia: "no_creada", asociacion: "no_creada",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.gestorSinRespuesta = true
			},
		},
		{
			nombre: "error 5xx de Gestor",
			etapa:  "carga_gestor", gestor: "desconocida",
			referencia: "no_creada", asociacion: "no_creada",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.gestorStatus = http.StatusBadGateway
				c.gestorBody = `{"Message":"fallo temporal"}`
			},
		},
		{
			nombre: "timeout de Gestor",
			etapa:  "carga_gestor", gestor: "desconocida",
			referencia: "no_creada", asociacion: "no_creada",
			timeout: true,
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.gestorDemorarRespuesta = true
			},
		},
		{
			nombre: "rechazo HTTP al crear referencia",
			etapa:  "referencia_cotizaciones", gestor: "confirmada",
			referencia: "fallida", asociacion: "no_creada",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.documentoPostStatus = http.StatusBadRequest
				c.documentoPostBody = `{"Success":false}`
			},
		},
		{
			nombre: "rechazo explícito al crear referencia",
			etapa:  "referencia_cotizaciones", gestor: "confirmada",
			referencia: "fallida", asociacion: "no_creada",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.documentoPostStatus = http.StatusCreated
				c.documentoPostBody = `{"Success":false}`
			},
		},
		{
			nombre: "respuesta incierta al crear referencia",
			etapa:  "referencia_cotizaciones", gestor: "confirmada",
			referencia: "desconocida", asociacion: "no_creada",
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.documentoPostStatus = http.StatusBadGateway
				c.documentoPostBody = `{"Message":"fallo temporal"}`
			},
		},
		{
			nombre: "rechazo HTTP al asociar requisito",
			etapa:  "asociacion_cotizacion", gestor: "confirmada",
			referencia: "confirmada", asociacion: "fallida",
			documentoID: 70,
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.asociacionPostStatus = http.StatusBadRequest
				c.asociacionPostBody = `{"Success":false}`
			},
		},
		{
			nombre: "rechazo explícito al asociar requisito",
			etapa:  "asociacion_cotizacion", gestor: "confirmada",
			referencia: "confirmada", asociacion: "fallida",
			documentoID: 70,
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.asociacionPostStatus = http.StatusCreated
				c.asociacionPostBody = `{"Success":false}`
			},
		},
		{
			nombre: "respuesta incierta al asociar requisito",
			etapa:  "asociacion_cotizacion", gestor: "confirmada",
			referencia: "confirmada", asociacion: "desconocida",
			documentoID: 70,
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.asociacionPostStatus = http.StatusBadGateway
				c.asociacionPostBody = `{"Message":"fallo temporal"}`
			},
		},
		{
			nombre: "confirmación posterior no disponible",
			etapa:  "asociacion_cotizacion", gestor: "confirmada",
			referencia: "confirmada", asociacion: "desconocida",
			documentoID: 70,
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.asociacionGetStatus = http.StatusBadGateway
				c.asociacionGetBody = `{"Message":"fallo temporal"}`
			},
		},
		{
			nombre: "asociación concurrente después de crear la referencia",
			etapa:  "asociacion_cotizacion", gestor: "confirmada",
			referencia: "confirmada", asociacion: "fallida",
			documentoID: 70,
			configurar: func(c *cabeceraOfertaDocumentoPrueba) {
				c.relacionesOfertaSegunda = asociacionDocumentoOfertaPrueba(99)
			},
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			servicio, _, cabecera := nuevoServicioDocumentoOfertaProveedorPrueba(t, "")
			caso.configurar(cabecera)

			ctx := context.Background()
			if caso.timeout {
				var cancelar context.CancelFunc
				ctx, cancelar = context.WithTimeout(ctx, time.Second)
				defer cancelar()
			}
			_, err := servicio.Cargar(
				ctx, 35, 3, 77,
				models.DocumentoOfertaProveedorEntrada{
					DocumentoRequeridoId: 5,
					Nombre:               "Certificado_Experiencia_2026.pdf",
					MimeType:             "application/pdf",
					File:                 base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba()),
				},
			)
			var parcial *DocumentoOfertaProveedorError
			if !errors.As(err, &parcial) {
				t.Fatalf("se esperaba un error parcial, error=%v", err)
			}
			if !parcial.ResultadoParcial || parcial.Etapa != caso.etapa ||
				parcial.EstadoGestor != caso.gestor ||
				parcial.EstadoReferencia != caso.referencia ||
				parcial.EstadoAsociacion != caso.asociacion ||
				parcial.DocumentoId != caso.documentoID {
				t.Fatalf("resultado parcial inesperado: etapa=%q gestor=%q referencia=%q asociacion=%q documento=%d; esperado %q/%q/%q/%q/%d",
					parcial.Etapa, parcial.EstadoGestor, parcial.EstadoReferencia,
					parcial.EstadoAsociacion, parcial.DocumentoId,
					caso.etapa, caso.gestor, caso.referencia, caso.asociacion,
					caso.documentoID)
			}
			resultado := models.ResultadoParcialDocumentoOferta{
				ResultadoParcial: true,
				Etapa:            models.EtapaDocumentoOferta(parcial.Etapa),
				EstadoGestor:     models.EstadoDocumentoOferta(parcial.EstadoGestor),
				EstadoReferencia: models.EstadoDocumentoOferta(parcial.EstadoReferencia),
				EstadoAsociacion: models.EstadoDocumentoOferta(parcial.EstadoAsociacion),
				DocumentoId:      parcial.DocumentoId,
			}
			if err := resultado.Validar(); err != nil {
				t.Fatalf("el resultado no satisface el contrato de respuesta: %v", err)
			}
		})
	}
}

func TestCargarDocumentoOfertaRechazaEstadoNoHabilitadoAntesDeEscribir(t *testing.T) {
	servicio, operaciones, cabecera := nuevoServicioDocumentoOfertaProveedorPrueba(t, "")
	idsEstados := servicio.parametros.(*resolvedorEstadoOfertaDocumentoPrueba).estados
	cabecera.estadoID = idsEstados[EstadoBorrador]

	_, err := servicio.Cargar(context.Background(), 35, 3, 77, models.DocumentoOfertaProveedorEntrada{})
	if estadoHTTP(err) != http.StatusForbidden ||
		mensajeError(err) != msgEstadoSolicitudNoAdmiteDocumentos {
		t.Fatalf("estado no habilitado = %v; se esperaba 403 %q",
			err, msgEstadoSolicitudNoAdmiteDocumentos)
	}
	for _, operacion := range *operaciones {
		if strings.HasPrefix(operacion, http.MethodPost+" ") {
			t.Fatalf("se intentó una escritura antes de rechazar el estado: %s", operacion)
		}
	}
	if *cabecera.cargasGestor != 0 {
		t.Fatal("se intentó cargar en Gestor antes de rechazar el estado")
	}
}

func TestCargarDocumentoOfertaRechazaPlazoVencidoAntesDeEscribir(t *testing.T) {
	servicio, operaciones, cabecera := nuevoServicioDocumentoOfertaProveedorPrueba(t, "")
	cabecera.fechaCierre = "2026-12-07"

	_, err := servicio.Cargar(context.Background(), 35, 3, 77, models.DocumentoOfertaProveedorEntrada{})
	if estadoHTTP(err) != http.StatusForbidden ||
		mensajeError(err) != msgPlazoOfertaVencido {
		t.Fatalf("plazo vencido = %v; se esperaba 403 %q", err, msgPlazoOfertaVencido)
	}
	for _, operacion := range *operaciones {
		if strings.HasPrefix(operacion, http.MethodPost+" ") {
			t.Fatalf("se intentó una escritura antes de rechazar el plazo: %s", operacion)
		}
	}
	if *cabecera.cargasGestor != 0 {
		t.Fatal("se intentó cargar en Gestor antes de rechazar el plazo")
	}
}

func TestCargarDocumentoOfertaRechazaCotizacionDeOtraInvitacion(t *testing.T) {
	servicio, operaciones, cabecera := nuevoServicioDocumentoOfertaProveedorPrueba(t, "", 90)

	_, err := servicio.Cargar(context.Background(), 35, 3, 77, models.DocumentoOfertaProveedorEntrada{})
	if estadoHTTP(err) != http.StatusNotFound ||
		mensajeError(err) != msgProveedorSinOferta {
		t.Fatalf("cotización de otra invitación = %v; se esperaba 404 %q",
			err, msgProveedorSinOferta)
	}
	for _, operacion := range *operaciones {
		if strings.HasPrefix(operacion, http.MethodPost+" ") {
			t.Fatalf("se intentó una escritura para una cotización ajena: %s", operacion)
		}
	}
	if *cabecera.cargasGestor != 0 {
		t.Fatal("se intentó cargar en Gestor para una cotización ajena")
	}
}

func TestCargarDocumentoOfertaFallaCerradoSiNoPuedeVerificarElPlazo(t *testing.T) {
	servicio, operaciones, cabecera := nuevoServicioDocumentoOfertaProveedorPrueba(t, "")
	cabecera.fechaCierre = ""

	_, err := servicio.Cargar(context.Background(), 35, 3, 77, models.DocumentoOfertaProveedorEntrada{})
	if estadoHTTP(err) != http.StatusServiceUnavailable ||
		mensajeError(err) != msgPlazoOfertaNoVerificable {
		t.Fatalf("plazo no verificable = %v; se esperaba 503 %q",
			err, msgPlazoOfertaNoVerificable)
	}
	for _, operacion := range *operaciones {
		if strings.HasPrefix(operacion, http.MethodPost+" ") {
			t.Fatalf("se intentó una escritura con el plazo no verificable: %s", operacion)
		}
	}
	if *cabecera.cargasGestor != 0 {
		t.Fatal("se intentó cargar en Gestor con el plazo no verificable")
	}
}

func TestCargarDocumentoOfertaFallaCerradoSiNoConsultaElEstado(t *testing.T) {
	servicio, operaciones, cabecera := nuevoServicioDocumentoOfertaProveedorPrueba(t, "")
	servicio.parametros.(*resolvedorEstadoOfertaDocumentoPrueba).err =
		errors.New("servicio de Parámetros no disponible")

	_, err := servicio.Cargar(context.Background(), 35, 3, 77, models.DocumentoOfertaProveedorEntrada{})
	if err == nil {
		t.Fatal("la carga debía fallar si no se pudo consultar la autorización")
	}
	for _, operacion := range *operaciones {
		if strings.HasPrefix(operacion, http.MethodPost+" ") {
			t.Fatalf("se intentó una escritura tras fallar la consulta de autorización: %s", operacion)
		}
	}
	if *cabecera.cargasGestor != 0 {
		t.Fatal("se intentó cargar en Gestor tras fallar la consulta de autorización")
	}
}

func TestValidarEntradaDocumentoOfertaRechazaRequisitoInvalido(t *testing.T) {
	for _, id := range []int{0, -1} {
		_, err := validarEntradaDocumentoOferta(models.DocumentoOfertaProveedorEntrada{
			DocumentoRequeridoId: id,
		})
		if estadoHTTP(err) != http.StatusBadRequest ||
			mensajeError(err) != msgDocumentoRequeridoOfertaInvalido {
			t.Fatalf("requisito %d = %v; se esperaba 400 por identificador inválido", id, err)
		}
	}
}

func TestValidarEntradaDocumentoOfertaUsaValidadorCompartido(t *testing.T) {
	entrada := models.DocumentoOfertaProveedorEntrada{
		DocumentoRequeridoId: 5,
		Nombre:               "rut.docx",
		MimeType:             "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		File:                 base64.StdEncoding.EncodeToString(pdfGestionDocumentalDePrueba()),
	}
	_, err := validarEntradaDocumentoOferta(entrada)
	if estadoHTTP(err) != http.StatusBadRequest ||
		mensajeError(err) != msgArchivoOfertaInvalido {
		t.Fatalf("archivo fuera de los formatos permitidos = %v; se esperaba 400", err)
	}
}

func TestResultadoParcialDocumentoOfertaConservaContratoJSON(t *testing.T) {
	resultado := models.ResultadoParcialDocumentoOferta{
		ResultadoParcial: true,
		Etapa:            models.EtapaDocumentoOfertaAsociacionCotizacion,
		EstadoGestor:     models.EstadoDocumentoOfertaConfirmada,
		EstadoReferencia: models.EstadoDocumentoOfertaConfirmada,
		EstadoAsociacion: models.EstadoDocumentoOfertaDesconocida,
		DocumentoId:      70,
	}
	if err := resultado.Validar(); err != nil {
		t.Fatalf("se rechazó un resultado parcial coherente: %v", err)
	}
	contenido, err := json.Marshal(resultado)
	if err != nil {
		t.Fatalf("no se pudo serializar el resultado parcial: %v", err)
	}
	var campos map[string]any
	if err := json.Unmarshal(contenido, &campos); err != nil {
		t.Fatalf("no se pudo decodificar el resultado parcial: %v", err)
	}
	if campos["ResultadoParcial"] != true ||
		campos["Etapa"] != "asociacion_cotizacion" ||
		campos["EstadoGestor"] != "confirmada" ||
		campos["EstadoReferencia"] != "confirmada" ||
		campos["EstadoAsociacion"] != "desconocida" ||
		campos["DocumentoId"] != float64(70) {
		t.Fatalf("campos del resultado parcial inesperados: %s", contenido)
	}
	if _, existe := campos["DocumentoCotizacionId"]; existe {
		t.Fatalf("se incluyó un ID de asociación no confirmado: %s", contenido)
	}
}

func TestResultadoParcialDocumentoOfertaValidaEstadosPorEtapa(t *testing.T) {
	casosValidos := []models.ResultadoParcialDocumentoOferta{
		{
			ResultadoParcial: true,
			Etapa:            models.EtapaDocumentoOfertaCargaGestor,
			EstadoGestor:     models.EstadoDocumentoOfertaDesconocida,
			EstadoReferencia: models.EstadoDocumentoOfertaNoCreada,
			EstadoAsociacion: models.EstadoDocumentoOfertaNoCreada,
		},
		{
			ResultadoParcial: true,
			Etapa:            models.EtapaDocumentoOfertaReferenciaCotizaciones,
			EstadoGestor:     models.EstadoDocumentoOfertaConfirmada,
			EstadoReferencia: models.EstadoDocumentoOfertaDesconocida,
			EstadoAsociacion: models.EstadoDocumentoOfertaNoCreada,
		},
		{
			ResultadoParcial: true,
			Etapa:            models.EtapaDocumentoOfertaAsociacionCotizacion,
			EstadoGestor:     models.EstadoDocumentoOfertaConfirmada,
			EstadoReferencia: models.EstadoDocumentoOfertaConfirmada,
			EstadoAsociacion: models.EstadoDocumentoOfertaDesconocida,
			DocumentoId:      70,
		},
	}
	for _, resultado := range casosValidos {
		if err := resultado.Validar(); err != nil {
			t.Errorf("se rechazó el estado válido %+v: %v", resultado, err)
		}
	}
}

func TestResultadoParcialDocumentoOfertaRechazaEstadosIncoherentes(t *testing.T) {
	base := models.ResultadoParcialDocumentoOferta{
		ResultadoParcial: true,
		Etapa:            models.EtapaDocumentoOfertaAsociacionCotizacion,
		EstadoGestor:     models.EstadoDocumentoOfertaConfirmada,
		EstadoReferencia: models.EstadoDocumentoOfertaConfirmada,
		EstadoAsociacion: models.EstadoDocumentoOfertaDesconocida,
		DocumentoId:      70,
	}
	casosInvalidos := []struct {
		nombre    string
		resultado models.ResultadoParcialDocumentoOferta
	}{
		{
			nombre: "no parcial",
			resultado: func() models.ResultadoParcialDocumentoOferta {
				r := base
				r.ResultadoParcial = false
				return r
			}(),
		},
		{
			nombre: "etapa desconocida",
			resultado: func() models.ResultadoParcialDocumentoOferta {
				r := base
				r.Etapa = "otra_etapa"
				return r
			}(),
		},
		{
			nombre: "estado desconocido",
			resultado: func() models.ResultadoParcialDocumentoOferta {
				r := base
				r.EstadoGestor = "fallido"
				return r
			}(),
		},
		{
			nombre: "falta documento confirmado",
			resultado: func() models.ResultadoParcialDocumentoOferta {
				r := base
				r.DocumentoId = 0
				return r
			}(),
		},
		{
			nombre: "asociación sin confirmar con ID",
			resultado: func() models.ResultadoParcialDocumentoOferta {
				r := base
				r.DocumentoCotizacionId = 88
				return r
			}(),
		},
		{
			nombre: "referencia no confirmada con documento",
			resultado: models.ResultadoParcialDocumentoOferta{
				ResultadoParcial: true,
				Etapa:            models.EtapaDocumentoOfertaReferenciaCotizaciones,
				EstadoGestor:     models.EstadoDocumentoOfertaConfirmada,
				EstadoReferencia: models.EstadoDocumentoOfertaDesconocida,
				EstadoAsociacion: models.EstadoDocumentoOfertaNoCreada,
				DocumentoId:      70,
			},
		},
		{
			nombre: "asociación confirmada reportada como parcial",
			resultado: func() models.ResultadoParcialDocumentoOferta {
				r := base
				r.EstadoAsociacion = models.EstadoDocumentoOfertaConfirmada
				r.DocumentoCotizacionId = 88
				return r
			}(),
		},
	}
	for _, caso := range casosInvalidos {
		t.Run(caso.nombre, func(t *testing.T) {
			if err := caso.resultado.Validar(); err == nil {
				t.Fatalf("se aceptó un resultado incoherente: %+v", caso.resultado)
			}
		})
	}
}

func TestListarDocumentosOfertaProveedorAutorizaCadenaCompleta(t *testing.T) {
	servicio, rutasCRUD, _ := nuevoServicioDocumentoOfertaProveedorPrueba(
		t, asociacionDocumentoOfertaPrueba(88))

	documentos, err := servicio.Listar(context.Background(), 35, 3, 77)
	if err != nil {
		t.Fatalf("Listar devolvió error: %v", err)
	}
	if len(documentos) != 1 {
		t.Fatalf("documentos = %+v; se esperaba un documento", documentos)
	}
	documento := documentos[0]
	if documento.DocumentoCotizacionId != 88 || documento.DocumentoId != 70 ||
		documento.DocumentoRequeridoId != 5 || documento.TipoDocumentoCodigo != "DOC_REQ" ||
		documento.Nombre != "rut.pdf" || documento.MimeType != "application/pdf" {
		t.Fatalf("proyección documental inesperada: %+v", documento)
	}
	for _, ruta := range *rutasCRUD {
		if !strings.HasPrefix(ruta, http.MethodGet+" ") {
			t.Fatalf("el endpoint de consulta intentó modificar el CRUD: %s", ruta)
		}
	}
}

func TestDescargarDocumentoOfertaRequiereAsociacionAutorizada(t *testing.T) {
	servicio, _, _ := nuevoServicioDocumentoOfertaProveedorPrueba(
		t, asociacionDocumentoOfertaPrueba(88))

	archivo, err := servicio.Contenido(context.Background(), 35, 3, 77, 88)
	if err != nil {
		t.Fatalf("Contenido devolvió error: %v", err)
	}
	if archivo.Nombre != "rut.pdf" || archivo.MimeType != "application/pdf" ||
		archivo.File != "dGVzdA==" {
		t.Fatalf("archivo inesperado: %+v", archivo)
	}

	_, err = servicio.Contenido(context.Background(), 35, 3, 77, 89)
	if estadoHTTP(err) != http.StatusNotFound {
		t.Fatalf("asociación ajena = %v; se esperaba 404", err)
	}
}

func TestListarDocumentosOfertaRechazaProveedorDeRutaDistintoALaSesion(t *testing.T) {
	servicio, rutasCRUD, _ := nuevoServicioDocumentoOfertaProveedorPrueba(
		t, asociacionDocumentoOfertaPrueba(88))

	_, err := servicio.Listar(context.Background(), 35, 4, 77)
	if estadoHTTP(err) != http.StatusForbidden {
		t.Fatalf("proveedor distinto = %v; se esperaba 403", err)
	}
	if len(*rutasCRUD) != 0 {
		t.Fatalf("se consultó información de la oferta antes de autorizar: %v", *rutasCRUD)
	}
}

func TestListarDocumentosOfertaRechazaRolNoProveedorAntesDeConsultarDatos(t *testing.T) {
	servicio, rutasCRUD, _ := nuevoServicioDocumentoOfertaProveedorPrueba(
		t, asociacionDocumentoOfertaPrueba(88))
	servicio.sesion = sesionFalsa{
		sesion: Sesion{TerceroId: 9, Roles: []string{"JEFE_DEPENDENCIA"}},
	}

	_, err := servicio.Listar(context.Background(), 35, 3, 77)
	if estadoHTTP(err) != http.StatusForbidden {
		t.Fatalf("rol no proveedor = %v; se esperaba 403", err)
	}
	if len(*rutasCRUD) != 0 {
		t.Fatalf("se consultaron datos de la oferta sin rol de proveedor: %v", *rutasCRUD)
	}
}

func TestListarDocumentosOfertaRechazaCotizacionDeOtraInvitacion(t *testing.T) {
	servicio, rutasCRUD, _ := nuevoServicioDocumentoOfertaProveedorPrueba(
		t, asociacionDocumentoOfertaPrueba(88), 90)

	_, err := servicio.Listar(context.Background(), 35, 3, 77)
	if estadoHTTP(err) != http.StatusNotFound || mensajeError(err) != msgProveedorSinOferta {
		t.Fatalf("cotización de otra invitación = %v; se esperaba 404 %q",
			err, msgProveedorSinOferta)
	}
	for _, ruta := range *rutasCRUD {
		if ruta == "GET /v1/documento_cotizacion" {
			t.Fatalf("se consultaron documentos para una cotización ajena: %v", *rutasCRUD)
		}
	}
}

func TestListarDocumentosOfertaRechazaAsociacionDeOtraCotizacion(t *testing.T) {
	servicio, _, _ := nuevoServicioDocumentoOfertaProveedorPrueba(
		t, asociacionDocumentoOfertaCotizacionPrueba(88, 76))

	_, err := servicio.Listar(context.Background(), 35, 3, 77)
	if estadoHTTP(err) != http.StatusBadGateway {
		t.Fatalf("asociación de otra cotización = %v; se esperaba 502", err)
	}
}

func TestListarDocumentosOfertaRechazaDosDocumentosActivosPorRequisito(t *testing.T) {
	servicio, _, _ := nuevoServicioDocumentoOfertaProveedorPrueba(
		t, asociacionDocumentoOfertaPrueba(88)+","+asociacionDocumentoOfertaPrueba(89))

	_, err := servicio.Listar(context.Background(), 35, 3, 77)
	if estadoHTTP(err) != http.StatusConflict {
		t.Fatalf("duplicados activos = %v; se esperaba 409", err)
	}
}

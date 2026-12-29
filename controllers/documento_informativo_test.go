package controllers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/utils"
)

func filtroCargaDocumentalHTTPPrueba(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := beecontext.NewContext()
		ctx.Reset(w, r)
		LimitarCuerpoCargaDocumental(ctx)
		ctx.Input.CopyBody(64 * 1024 * 1024)
		next.ServeHTTP(w, ctx.Request)
	})
}

func manejadorCargaDocumentalHTTPPrueba(procesados *atomic.Int32) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v1/solicitudes/documentos/") &&
			!strings.HasPrefix(r.URL.Path, "/v1/solicitud/oferta/documentos/") {
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				http.Error(w, "falló la lectura de la ruta ajena", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}

		cuerpo, err := io.ReadAll(r.Body)
		if err != nil {
			var errorTamano *http.MaxBytesError
			if errors.As(err, &errorTamano) {
				http.Error(w, "cuerpo demasiado grande", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "cuerpo ilegible", http.StatusBadRequest)
			return
		}
		if len(cuerpo) > maxCuerpoCargaInformativa {
			http.Error(w, "cuerpo demasiado grande", http.StatusRequestEntityTooLarge)
			return
		}

		var entrada struct {
			File string `json:"File"`
		}
		if err := json.Unmarshal(cuerpo, &entrada); err != nil {
			http.Error(w, "JSON inválido", http.StatusBadRequest)
			return
		}
		archivo, err := base64.StdEncoding.DecodeString(entrada.File)
		if err != nil {
			http.Error(w, "archivo Base64 inválido", http.StatusBadRequest)
			return
		}

		procesados.Add(1)
		digest := sha256.Sum256(archivo)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"SHA256": hex.EncodeToString(digest[:]),
		})
	})
}

type servicioDocumentoInformativoFalso struct {
	llamado         bool
	tipoDocumentoID int
	operacionID     string
}

func (f *servicioDocumentoInformativoFalso) Listar(
	_ context.Context,
	_ int,
	tipoDocumentoID int,
) ([]models.DocumentoInformativo, error) {
	f.llamado = true
	f.tipoDocumentoID = tipoDocumentoID
	return []models.DocumentoInformativo{}, nil
}

func (f *servicioDocumentoInformativoFalso) Cargar(
	_ context.Context,
	_ int,
	tipoDocumentoID int,
	entrada models.DocumentoInformativoEntrada,
) (models.DocumentoInformativo, error) {
	f.llamado = true
	f.tipoDocumentoID = tipoDocumentoID
	f.operacionID = entrada.OperacionID
	return models.DocumentoInformativo{}, nil
}

func (f *servicioDocumentoInformativoFalso) Contenido(
	_ context.Context,
	_, _ int,
	tipoDocumentoID int,
) (models.ArchivoInformativo, error) {
	f.llamado = true
	f.tipoDocumentoID = tipoDocumentoID
	return models.ArchivoInformativo{}, nil
}

func (f *servicioDocumentoInformativoFalso) Retirar(
	_ context.Context,
	_, _ int,
	tipoDocumentoID int,
) error {
	f.llamado = true
	f.tipoDocumentoID = tipoDocumentoID
	return nil
}

func ejecutarDocumentoInformativoController(
	t *testing.T,
	servicio DocumentoInformativoServicio,
	query string,
) *httptest.ResponseRecorder {
	t.Helper()
	anterior := documentoInformativoServicio
	ConfigurarDocumentoInformativoService(servicio)
	t.Cleanup(func() { ConfigurarDocumentoInformativoService(anterior) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/v1/solicitudes/documentos/12"+query, nil)
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", "12")

	controller := &DocumentoInformativoController{}
	controller.Init(ctx, "DocumentoInformativoController", "GetAll", controller)
	controller.GetAll()
	return rec
}

func TestGetDocumentosInformativosRequiereTipoDocumentoValido(t *testing.T) {
	for _, query := range []string{"", "?tipoDocumentoId=0", "?tipoDocumentoId=abc"} {
		t.Run(query, func(t *testing.T) {
			servicio := &servicioDocumentoInformativoFalso{}
			rec := ejecutarDocumentoInformativoController(t, servicio, query)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
			}
			if servicio.llamado {
				t.Fatal("el service fue llamado con un tipo documental ausente o inválido")
			}
		})
	}
}

func TestGetDocumentosInformativosPasaElTipoDocumentoRecibido(t *testing.T) {
	const tipoDocumentoID = 73
	servicio := &servicioDocumentoInformativoFalso{}
	rec := ejecutarDocumentoInformativoController(
		t, servicio, "?tipoDocumentoId=73")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}
	if !servicio.llamado || servicio.tipoDocumentoID != tipoDocumentoID {
		t.Fatalf("service llamado=%t tipoDocumentoID=%d", servicio.llamado, servicio.tipoDocumentoID)
	}
}

func TestPostDocumentoPropagaOperacionYRechazaIdentificadoresInvalidos(t *testing.T) {
	const id = "e72a6e9a-b951-4e51-95bd-68e47f30f308"
	casos := []struct {
		nombre  string
		valores []string
		status  int
	}{
		{"id enviado", []string{id}, http.StatusCreated},
		{"cliente anterior sin encabezado", nil, http.StatusCreated},
		{"id inválido", []string{"no-es-uuid"}, http.StatusBadRequest},
		{"id repetido en encabezados", []string{id, id}, http.StatusBadRequest},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			servicio := &servicioDocumentoInformativoFalso{}
			anterior := documentoInformativoServicio
			ConfigurarDocumentoInformativoService(servicio)
			t.Cleanup(func() { ConfigurarDocumentoInformativoService(anterior) })
			cuerpo := []byte(`{"Nombre":"anexo.pdf","MimeType":"application/pdf","File":"AA=="}`)
			req := httptest.NewRequest(http.MethodPost,
				"/v1/solicitudes/documentos/12?tipoDocumentoId=73", bytes.NewReader(cuerpo))
			req.Header.Set("Content-Type", "application/json")
			for _, valor := range caso.valores {
				req.Header.Add(encabezadoOperacionDocumental, valor)
			}
			rec := httptest.NewRecorder()
			ctx := beecontext.NewContext()
			ctx.Reset(rec, req)
			ctx.Input.SetParam(":idSolicitud", "12")
			ctx.Input.RequestBody = cuerpo
			controller := &DocumentoInformativoController{}
			controller.Init(ctx, "DocumentoInformativoController", "Post", controller)
			controller.Post()
			if rec.Code != caso.status {
				t.Fatalf("status=%d, esperado=%d: %s", rec.Code, caso.status, rec.Body.String())
			}
			if caso.status == http.StatusCreated {
				recibido := rec.Header().Get(encabezadoOperacionDocumental)
				if !utils.EsIDOperacionDocumental(recibido) || recibido != servicio.operacionID {
					t.Fatalf("id de respuesta=%q, id de servicio=%q", recibido, servicio.operacionID)
				}
				if len(caso.valores) > 0 && recibido != id {
					t.Fatalf("se cambió el identificador enviado: %q", recibido)
				}
			} else if servicio.llamado {
				t.Fatal("se llamó al servicio con un identificador inválido")
			}
		})
	}
}

func TestCuerpoCargaPermiteUnArchivoDeCincoMiBEnBase64(t *testing.T) {
	entrada := models.DocumentoInformativoEntrada{
		Nombre:   "anexo.pdf",
		MimeType: "application/pdf",
		File:     base64.StdEncoding.EncodeToString(make([]byte, 5*1024*1024)),
	}
	cuerpo, err := json.Marshal(entrada)
	if err != nil {
		t.Fatalf("no se pudo serializar la carga: %v", err)
	}
	if len(cuerpo) > maxCuerpoCargaInformativa {
		t.Fatalf("el cuerpo JSON válido ocupa %d bytes y excede el límite %d",
			len(cuerpo), maxCuerpoCargaInformativa)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/solicitudes/documentos/12", bytes.NewReader(cuerpo))
	req.Header.Set("Content-Type", "application/json")
	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.RequestBody = cuerpo
	controller := &DocumentoInformativoController{}
	controller.Init(ctx, "DocumentoInformativoController", "Post", controller)

	if _, ok := leerCuerpoCargaInformativa(&controller.Controller); !ok {
		t.Fatalf("se rechazó el cuerpo válido de 5 MiB: %s", rec.Body.String())
	}
}

func TestCargaDocumentalHTTPEntregaIntegroArchivoDeCincoMiB(t *testing.T) {
	archivo := make([]byte, 5*1024*1024)
	for i := range archivo {
		archivo[i] = byte((i * 31) % 251)
	}
	digestEsperado := sha256.Sum256(archivo)
	archivoBase64 := base64.StdEncoding.EncodeToString(archivo)

	casos := []struct {
		ruta    string
		entrada any
	}{
		{
			ruta: "/v1/solicitud/oferta/documentos/12/3/77",
			entrada: models.DocumentoOfertaProveedorEntrada{
				DocumentoRequeridoId: 5,
				Nombre:               "anexo.pdf",
				MimeType:             "application/pdf",
				File:                 archivoBase64,
			},
		},
		{
			ruta: "/v1/solicitudes/documentos/12",
			entrada: models.DocumentoInformativoEntrada{
				Nombre:   "anexo.pdf",
				MimeType: "application/pdf",
				File:     archivoBase64,
			},
		},
	}

	var procesados atomic.Int32
	servidor := httptest.NewServer(filtroCargaDocumentalHTTPPrueba(
		manejadorCargaDocumentalHTTPPrueba(&procesados),
	))
	defer servidor.Close()

	for _, caso := range casos {
		t.Run(caso.ruta, func(t *testing.T) {
			cuerpo, err := json.Marshal(caso.entrada)
			if err != nil {
				t.Fatalf("no se pudo serializar la carga: %v", err)
			}
			if len(cuerpo) > maxCuerpoCargaInformativa {
				t.Fatalf("el cuerpo de %d bytes excede el límite %d",
					len(cuerpo), maxCuerpoCargaInformativa)
			}
			respuesta, err := servidor.Client().Post(
				servidor.URL+caso.ruta, "application/json", bytes.NewReader(cuerpo))
			if err != nil {
				t.Fatalf("falló la solicitud HTTP de prueba: %v", err)
			}
			defer respuesta.Body.Close()
			if respuesta.StatusCode != http.StatusOK {
				contenido, _ := io.ReadAll(respuesta.Body)
				t.Fatalf("status=%d, se esperaba 200: %s",
					respuesta.StatusCode, contenido)
			}
			var resultado struct {
				SHA256 string
			}
			if err := json.NewDecoder(respuesta.Body).Decode(&resultado); err != nil {
				t.Fatalf("no se pudo leer la respuesta: %v", err)
			}
			if resultado.SHA256 != hex.EncodeToString(digestEsperado[:]) {
				t.Fatal("el handler recibió contenido distinto al archivo enviado")
			}
		})
	}
	if procesados.Load() != int32(len(casos)) {
		t.Fatalf("se procesaron %d cargas; se esperaban %d",
			procesados.Load(), len(casos))
	}
}

func TestCargaDocumentalHTTPRechazaExcesoSinProcesarCuerpoTruncado(t *testing.T) {
	cuerpo := []byte(`{"File":"` +
		strings.Repeat("A", maxCuerpoCargaOferta+100) + `"}`)
	for _, ruta := range []string{
		"/v1/solicitud/oferta/documentos/12/3/77",
		"/v1/solicitudes/documentos/12",
	} {
		t.Run(ruta, func(t *testing.T) {
			var procesados atomic.Int32
			servidor := httptest.NewServer(filtroCargaDocumentalHTTPPrueba(
				manejadorCargaDocumentalHTTPPrueba(&procesados),
			))
			defer servidor.Close()

			respuesta, err := servidor.Client().Post(
				servidor.URL+ruta, "application/json", bytes.NewReader(cuerpo))
			if err != nil {
				t.Fatalf("falló la solicitud HTTP de prueba: %v", err)
			}
			defer respuesta.Body.Close()
			if respuesta.StatusCode != http.StatusRequestEntityTooLarge {
				contenido, _ := io.ReadAll(respuesta.Body)
				t.Fatalf("status=%d, se esperaba 413: %s",
					respuesta.StatusCode, contenido)
			}
			if procesados.Load() != 0 {
				t.Fatal("se procesó un cuerpo excedido o truncado")
			}
		})
	}
}

func TestCargaDocumentalHTTPNoLimitaRutasAjenaAlFlujo(t *testing.T) {
	cuerpo := strings.NewReader(strings.Repeat("x", maxCuerpoCargaOferta+100))
	var procesados atomic.Int32
	servidor := httptest.NewServer(filtroCargaDocumentalHTTPPrueba(
		manejadorCargaDocumentalHTTPPrueba(&procesados),
	))
	defer servidor.Close()

	respuesta, err := servidor.Client().Post(
		servidor.URL+"/v1/otra/operacion", "application/json", cuerpo)
	if err != nil {
		t.Fatalf("falló la solicitud HTTP de prueba: %v", err)
	}
	defer respuesta.Body.Close()
	if respuesta.StatusCode != http.StatusNoContent {
		contenido, _ := io.ReadAll(respuesta.Body)
		t.Fatalf("status=%d, se esperaba 204: %s", respuesta.StatusCode, contenido)
	}
	if procesados.Load() != 0 {
		t.Fatal("una ruta ajena al flujo fue procesada como carga documental")
	}
}

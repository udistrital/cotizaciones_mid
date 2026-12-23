package services

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	rutaDeleteItem701 = "DELETE /v1/hist_det_cotizacion/701"
	rutaDeleteItem703 = "DELETE /v1/hist_det_cotizacion/703"
	rutaDeleteRel701  = "DELETE /v1/rel_hist_mst_det_cotizacion/1601"
	rutaDeleteRel703  = "DELETE /v1/rel_hist_mst_det_cotizacion/1603"
	rutaPutRel701     = "PUT /v1/rel_hist_mst_det_cotizacion/1601"
	rutaPutRel703     = "PUT /v1/rel_hist_mst_det_cotizacion/1603"
)

// crudBorradorOferta es crudAjusteOferta con la solicitud Enviada y la
// versión 600 sin enviar (APLICANDO_POST).
func crudBorradorOferta(t *testing.T) *crudRutasFalso {
	t.Helper()
	crud := crudAjusteOferta(t)
	crud.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnviada], "2026-12-20"))
	crud.Responder(rutaVersiones, http.StatusOK, lista(versionEnEstado(600, true, creacionVersionPrevi, EstadoPostAplicando)))
	for _, ruta := range []string{
		rutaDeleteItem701, rutaDeleteItem703, rutaDeleteRel701, rutaDeleteRel703,
		rutaPutRel701, rutaPutRel703,
	} {
		crud.Responder(ruta, http.StatusOK, respuestaOK(1))
	}
	return crud
}

func TestActualizarBorradorCorrigeLaMismaVersion(t *testing.T) {
	crud := crudBorradorOferta(t)

	oferta, err := actualizar(entradaAjuste())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}

	// Sin versión nueva ni historial: el ítem 1 cambió (se crea el nuevo y se
	// quita el anterior), el 3 ya no se cotiza y el 2 queda igual.
	esperadas := []string{
		rutaPostItem, rutaPostRelItem,
		rutaPostDocumento, rutaPostDocOferta, rutaDeleteDocumento,
		rutaDeleteRel701, rutaDeleteItem701, rutaDeleteRel703, rutaDeleteItem703,
		rutaPutVersion600,
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras:\n%v\nse esperaba:\n%v", escrituras, esperadas)
	}
	if rel := crud.Cuerpo(rutaPostRelItem); rel["MaestroId"].(map[string]any)["Id"] != 600.0 ||
		rel["DetalleId"].(map[string]any)["Id"] != 711.0 {
		t.Fatalf("relación del ítem nuevo: %v", rel)
	}
	version := crud.Cuerpo(rutaPutVersion600)
	if version["EstadoId"] != float64(idsEstadoPrueba[EstadoPostAplicando]) || version["RegistroActual"] != true ||
		version["FechaEnvio"] != "2026-12-15T10:00:00-05:00" || version["FechaVencimiento"] != "2027-02-15T00:00:00-05:00" ||
		version["Descripcion"] != "Oferta ajustada" || version["InformacionEntrega"] != nil ||
		version["SoporteCotizacion"] != "6f1c0000-0000-4000-8000-000000000610" {
		t.Fatalf("cuerpo de la versión: %v", version)
	}
	if oferta.Version.Id != 600 || oferta.Version.Numero != 1 || oferta.Version.AnteriorId != nil ||
		oferta.Version.EstadoCodigo != EstadoPostAplicando || len(oferta.Versiones) != 1 ||
		!oferta.Versiones[0].Vigente || oferta.Versiones[0].FechaEnvio != "2026-12-15T10:00:00-05:00" {
		t.Fatalf("versión: %+v %+v", oferta.Version, oferta.Versiones)
	}
	if len(oferta.Items) != 2 || oferta.Items[0].Id != 711 || oferta.Items[1].Id != 702 ||
		len(oferta.Documentos) != 1 || oferta.Documentos[0].Id != 961 {
		t.Fatalf("oferta: %+v", oferta)
	}
	if crud.Visitas(rutaEstadoHistSol) != 0 {
		t.Fatal("el borrador no depende de las modificaciones de la solicitud")
	}
}

func TestActualizarBorradorRevierteSiUnaEscrituraFalla(t *testing.T) {
	crud := crudBorradorOferta(t)
	crud.Responder(rutaPutVersion600, http.StatusInternalServerError, `{"Success":false,"Status":"500"}`)
	for _, ruta := range []string{
		"PUT /v1/hist_det_cotizacion/701", "PUT /v1/hist_det_cotizacion/703",
		"DELETE /v1/documento/911", "DELETE /v1/documento_cotizacion/961",
		"DELETE /v1/rel_hist_mst_det_cotizacion/811", "DELETE /v1/hist_det_cotizacion/711",
	} {
		crud.Responder(ruta, http.StatusOK, respuestaOK(1))
	}

	_, err := actualizar(entradaAjuste())
	if estado := estadoDeError(t, err); estado != http.StatusBadGateway || err.Error() != msgActualizarOferta {
		t.Fatalf("se esperaba 502 %q, llegó %d %q", msgActualizarOferta, estado, err.Error())
	}
	escrituras := crud.Escrituras()
	inicio := len(escrituras)
	for i, e := range escrituras {
		if e == rutaPutVersion600 {
			inicio = i + 1
		}
	}
	esperada := []string{
		"PUT /v1/hist_det_cotizacion/703", rutaPutRel703, "PUT /v1/hist_det_cotizacion/701", rutaPutRel701,
		rutaPutDocumento31, "DELETE /v1/documento_cotizacion/961", "DELETE /v1/documento/911",
		"DELETE /v1/rel_hist_mst_det_cotizacion/811", "DELETE /v1/hist_det_cotizacion/711",
	}
	if reversa := escrituras[inicio:]; !reflect.DeepEqual(reversa, esperada) {
		t.Fatalf("reversa:\n%v\nse esperaba:\n%v", reversa, esperada)
	}
	if c := crud.Cuerpo("PUT /v1/hist_det_cotizacion/703"); c["Activo"] != true || c["RegistroActual"] != true ||
		c["DetCotizacionId"] != 3.0 {
		t.Fatalf("el ítem 703 debía reactivarse: %v", c)
	}
	if c := crud.Cuerpo(rutaPutRel703); c["Activo"] != true {
		t.Fatalf("la relación del ítem 703 debía reactivarse: %v", c)
	}
}

func TestActualizarOfertaSegunElEstado(t *testing.T) {
	enviada := idsEstadoPrueba[EstadoEnviada]
	casos := []struct {
		nombre  string
		version string
		estado  int
		entrada models.OfertaActualizacion
		mensaje string
		ajustar func(*crudRutasFalso)
	}{
		{nombre: "borrador no se reconfirma", version: EstadoPostAplicando,
			entrada: models.OfertaActualizacion{Reconfirmar: true}, mensaje: msgReconfirmarBorrador},
		{nombre: "borrador con la solicitud en Enviada con modificaciones", version: EstadoPostAplicando,
			entrada: entradaAjuste(), mensaje: msgSolicitudNoRecibeOfertas},
		{nombre: "borrador con el cierre vencido", version: EstadoPostAplicando, entrada: entradaAjuste(),
			mensaje: msgCierreVencido, ajustar: func(c *crudRutasFalso) {
				c.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(enviada, "2026-12-14"))
			}},
		{nombre: "en evaluación", version: EstadoPostEnEvaluacion, entrada: entradaAjuste(), mensaje: msgOfertaNoModificable},
		{nombre: "vencida sin enviar", version: EstadoPostVencida, entrada: entradaAjuste(), mensaje: msgOfertaNoModificable},
		{nombre: "adjudicada", version: EstadoPostAdjudicada, entrada: models.OfertaActualizacion{Reconfirmar: true},
			mensaje: msgOfertaNoModificable},
		{nombre: "ajuste confirmado después de la aprobación", version: EstadoPostAjusteConfirmado, entrada: entradaAjuste(),
			mensaje: msgAjusteYaRealizado, ajustar: func(c *crudRutasFalso) {
				c.Responder(rutaVersiones, http.StatusOK, lista(versionEnEstado(600, true, "2026-12-13T08:00:00-05:00", EstadoPostAjusteConfirmado)))
			}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudAjusteOferta(t)
			crud.Responder(rutaVersiones, http.StatusOK, lista(versionEnEstado(600, true, creacionVersionPrevi, c.version)))
			if c.ajustar != nil {
				c.ajustar(crud)
			}
			_, err := actualizar(c.entrada)
			if estado := estadoDeError(t, err); estado != http.StatusConflict || err.Error() != c.mensaje {
				t.Fatalf("se esperaba 409 %q, llegó %d %q", c.mensaje, estado, err.Error())
			}
			if escrituras := crud.Escrituras(); len(escrituras) != 0 {
				t.Fatalf("no debía escribir: %v", escrituras)
			}
		})
	}
}

func TestActualizarOfertaPendienteDeAjuste(t *testing.T) {
	// En PEND_AJUSTE_POST el estado ya dice que falta el ajuste: no se mira la
	// fecha de la aprobación, aunque la versión sea posterior.
	crud := crudAjusteOferta(t)
	crud.Responder(rutaVersiones, http.StatusOK, lista(versionEnEstado(600, true, "2026-12-13T08:00:00-05:00", EstadoPostPendienteAjuste)))

	oferta, err := actualizar(models.OfertaActualizacion{Reconfirmar: true})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if crud.Visitas(rutaEstadoHistSol) != 0 {
		t.Fatal("no debía consultar el historial de la solicitud")
	}
	if oferta.Version.Id != 610 || oferta.Version.EstadoCodigo != EstadoPostAjusteConfirmado {
		t.Fatalf("versión: %+v", oferta.Version)
	}
	if retiro := crud.Cuerpo(rutaPutVersion600); retiro["EstadoId"] != float64(idsEstadoPrueba[EstadoPostPendienteAjuste]) {
		t.Fatalf("la versión anterior debía conservar su estado: %v", retiro)
	}
}

// ── Envío ───────────────────────────────────────────────────────────────────

func enviar(entrada models.CambioEstadoOfertaEntrada, roles ...string) (models.CambioEstadoOferta, error) {
	if len(roles) == 0 {
		roles = []string{"PROVEEDOR"}
	}
	return nuevoServicioRegistro(roles...).CambiarEstado(context.Background(), 35, entrada)
}

func TestEnviarOferta(t *testing.T) {
	crud := crudBorradorOferta(t)

	cambio, err := enviar(models.CambioEstadoOfertaEntrada{Accion: " enviar "})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	esperadas := []string{rutaPutVersion600, rutaPostEstadoOf}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras:\n%v\nse esperaba:\n%v", escrituras, esperadas)
	}
	// Se conservan los datos (con la hora guardada) y cambian estado y envío.
	version := crud.Cuerpo(rutaPutVersion600)
	if version["EstadoId"] != float64(idsEstadoPrueba[EstadoPostOfertaEnviada]) || version["RegistroActual"] != true ||
		version["FechaEnvio"] != "2026-12-15T10:00:00-05:00" || version["FechaVencimiento"] != "2027-01-31T00:00:00-05:00" ||
		version["Descripcion"] != "Oferta inicial" || version["Observaciones"] != "Versión 600" ||
		version["SoporteCotizacion"] != "6f1c0000-0000-4000-8000-000000000600" || version["UsuarioModificacionId"] != 9001.0 {
		t.Fatalf("cuerpo de la versión: %v", version)
	}
	if h := crud.Cuerpo(rutaPostEstadoOf); h["HistMstCotizacionId"].(map[string]any)["Id"] != 600.0 ||
		h["EstadoHistId"] != float64(idsEstadoPrueba[EstadoPostOfertaEnviada]) || h["Justificacion"] != motivoEnvioOferta ||
		h["ResponsableTerceroId"] != 9001.0 {
		t.Fatalf("historial de estados: %v", h)
	}
	esperado := models.CambioEstadoOferta{
		SolicitudId: 35, OfertaId: 500, VersionId: 600, Accion: AccionEnviarOferta,
		EstadoAnterior:       models.EstadoOferta{Id: idsEstadoPrueba[EstadoPostAplicando], Codigo: EstadoPostAplicando},
		EstadoNuevo:          models.EstadoOferta{Id: idsEstadoPrueba[EstadoPostOfertaEnviada], Codigo: EstadoPostOfertaEnviada},
		ResponsableTerceroId: 9001, Justificacion: motivoEnvioOferta, FechaEnvio: "2026-12-15T10:00:00-05:00",
	}
	if cambio != esperado {
		t.Fatalf("cambio:\n%+v\nse esperaba:\n%+v", cambio, esperado)
	}
}

func TestEnviarOfertaConJustificacion(t *testing.T) {
	crud := crudBorradorOferta(t)
	if _, err := enviar(models.CambioEstadoOfertaEntrada{Accion: "ENVIAR", Justificacion: "  Oferta final  "}); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if h := crud.Cuerpo(rutaPostEstadoOf); h["Justificacion"] != "Oferta final" {
		t.Fatalf("historial de estados: %v", h)
	}
}

func TestEnviarOfertaRechazaSinEscribir(t *testing.T) {
	modificada := idsEstadoPrueba[EstadoEnviadaModificada]
	casos := []struct {
		nombre  string
		entrada models.CambioEstadoOfertaEntrada
		roles   []string
		ajustar func(*crudRutasFalso)
		estado  int
		mensaje string
	}{
		{nombre: "acción vacía", estado: http.StatusBadRequest, mensaje: msgAccionOfertaInvalida},
		{nombre: "acción desconocida", entrada: models.CambioEstadoOfertaEntrada{Accion: "CANCELAR"},
			estado: http.StatusBadRequest, mensaje: msgAccionOfertaInvalida},
		{nombre: "rol solicitante", roles: []string{"JEFE_DEPENDENCIA"},
			estado: http.StatusForbidden, mensaje: msgRolNoAutorizado},
		{nombre: "proveedor no invitado", ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaInvitaciones, http.StatusOK, lista())
		}, estado: http.StatusForbidden, mensaje: msgRegistroNoInvitado},
		{nombre: "sin oferta registrada", ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaOfertas, http.StatusOK, lista())
		}, estado: http.StatusConflict, mensaje: msgSinOfertaParaAjustar},
		{nombre: "ya enviada", ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaVersiones, http.StatusOK, lista(versionAjuste(600, true, creacionVersionPrevi)))
		}, estado: http.StatusConflict, mensaje: msgOfertaNoEnviable},
		{nombre: "vencida sin enviar", ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaVersiones, http.StatusOK, lista(versionEnEstado(600, true, creacionVersionPrevi, EstadoPostVencida)))
		}, estado: http.StatusConflict, mensaje: msgOfertaNoEnviable},
		{nombre: "solicitud en Enviada con modificaciones", ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(modificada, "2026-12-20"))
		}, estado: http.StatusConflict, mensaje: msgSolicitudNoRecibeOfertas},
		{nombre: "cierre vencido", ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnviada], "2026-12-14"))
		}, estado: http.StatusConflict, mensaje: msgCierreVencido},
		{nombre: "sin ítems", ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaItemsVersion, http.StatusOK, lista())
		}, estado: http.StatusConflict, mensaje: msgEnvioSinItems},
		{nombre: "ítem que ya no está en la solicitud", ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaItemsSol, http.StatusOK, lista(itemSolicitud(1, 10), itemSolicitud(2, 10)))
		}, estado: http.StatusConflict, mensaje: msgEnvioItemNoVigente},
		{nombre: "falta un documento obligatorio", ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaRequeridos, http.StatusOK, lista(requerido(51, 35, true), requerido(53, 35, true)))
		}, estado: http.StatusConflict, mensaje: msgDocumentoObligatorioFalta},
		{nombre: "validez vencida", ajustar: func(c *crudRutasFalso) {
			v := versionEnEstado(600, true, creacionVersionPrevi, EstadoPostAplicando)
			c.Responder(rutaVersiones, http.StatusOK, lista(strings.Replace(v,
				`"FechaVencimiento":"2027-01-30T19:00:00-05:00"`, `"FechaVencimiento":"2026-12-13T19:00:00-05:00"`, 1)))
		}, estado: http.StatusConflict, mensaje: msgValidezOfertaVencida},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudBorradorOferta(t)
			if c.ajustar != nil {
				c.ajustar(crud)
			}
			entrada := c.entrada
			if c.nombre != "acción vacía" && entrada.Accion == "" {
				entrada.Accion = AccionEnviarOferta
			}
			_, err := enviar(entrada, c.roles...)
			if estado := estadoDeError(t, err); estado != c.estado || err.Error() != c.mensaje {
				t.Fatalf("se esperaba %d %q, llegó %d %q", c.estado, c.mensaje, estado, err.Error())
			}
			if escrituras := crud.Escrituras(); len(escrituras) != 0 {
				t.Fatalf("no debía escribir: %v", escrituras)
			}
		})
	}
}

func TestEnviarOfertaRevierteSiFallaElHistorial(t *testing.T) {
	crud := crudBorradorOferta(t)
	crud.Responder(rutaPostEstadoOf, http.StatusBadRequest, `{"Success":false,"Status":"400"}`)

	_, err := enviar(models.CambioEstadoOfertaEntrada{Accion: AccionEnviarOferta})
	if estado := estadoDeError(t, err); estado != http.StatusBadGateway || err.Error() != msgEnviarOferta {
		t.Fatalf("se esperaba 502 %q, llegó %d %q", msgEnviarOferta, estado, err.Error())
	}
	esperadas := []string{rutaPutVersion600, rutaPostEstadoOf, rutaPutVersion600}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras:\n%v\nse esperaba:\n%v", escrituras, esperadas)
	}
	// El último PUT devuelve la versión a APLICANDO_POST con su fecha de envío.
	if c := crud.Cuerpo(rutaPutVersion600); c["EstadoId"] != float64(idsEstadoPrueba[EstadoPostAplicando]) ||
		c["FechaEnvio"] != "2026-12-10T10:00:00-05:00" {
		t.Fatalf("restauración de la versión: %v", c)
	}
}

func TestEnviarOfertaRechazaIdInvalido(t *testing.T) {
	_, err := nuevoServicioRegistro("PROVEEDOR").CambiarEstado(context.Background(), 0,
		models.CambioEstadoOfertaEntrada{Accion: AccionEnviarOferta})
	if estado := estadoDeError(t, err); estado != http.StatusBadRequest {
		t.Fatalf("se esperaba 400, llegó %d", estado)
	}
}

// ── Consulta ────────────────────────────────────────────────────────────────

// conEstado agrega EstadoId a una versión armada con versionOferta.
func conEstado(version, estado string) string {
	return strings.Replace(version, `"Activo":true}`, fmt.Sprintf(`"EstadoId":%d,"Activo":true}`, idsEstadoPrueba[estado]), 1)
}

func TestConsultaOcultaLaOfertaNoEnviada(t *testing.T) {
	for _, estado := range []string{EstadoPostAplicando, EstadoPostVencida} {
		t.Run(estado, func(t *testing.T) {
			crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
			// La única versión de 1003 no se envió.
			crud.Responder(rutaVersiones, http.StatusOK, lista(
				conEstado(versionOfertaAnterior(2, 1, "2026-12-08T10:30:00-05:00", true, 1), EstadoPostOfertaEnviada),
				conEstado(versionOferta(1, 1, "2026-12-05T09:00:00-05:00", false), EstadoPostOfertaEnviada),
				conEstado(versionOferta(3, 2, "2026-12-09T16:45:00-05:00", true), estado)))

			listado, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if c := listado.Conteos; c.ConOferta == nil || *c.ConOferta != 1 || c.SinOferta == nil || *c.SinOferta != 2 {
				t.Fatalf("conteos: %+v", c)
			}
			for _, inv := range listado.Invitaciones {
				switch inv.ProveedorId {
				case 1003:
					if inv.Oferta != nil {
						t.Fatalf("la oferta no enviada de 1003 no debía mostrarse: %+v", inv.Oferta)
					}
				case 1001:
					if inv.Oferta == nil || inv.Oferta.EstadoCodigo != EstadoPostOfertaEnviada {
						t.Fatalf("oferta de 1001: %+v", inv.Oferta)
					}
				}
			}

			_, err = nuevoServicioOferta("JEFE_DEPENDENCIA").Obtener(context.Background(), 35, 1003, 0)
			if estadoHTTP(err) != http.StatusNotFound {
				t.Fatalf("se esperaba 404 para la oferta no enviada, llegó %v", err)
			}
			detalle, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Obtener(context.Background(), 35, 1001, 0)
			if err != nil || detalle.Version.EstadoCodigo != EstadoPostOfertaEnviada {
				t.Fatalf("detalle de 1001: %+v %v", detalle.Version, err)
			}
		})
	}
}

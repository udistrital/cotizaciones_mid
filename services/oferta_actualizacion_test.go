package services

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	rutaEstadoHistSol    = "GET /v1/hist_mst_solicitud_cotizacion_estado_hist"
	rutaPutVersion600    = "PUT /v1/hist_mst_cotizacion/600"
	rutaPutItem701       = "PUT /v1/hist_det_cotizacion/701"
	rutaPutItem703       = "PUT /v1/hist_det_cotizacion/703"
	rutaDeleteDocumento  = "DELETE /v1/documento_cotizacion/31"
	rutaPutDocumento31   = "PUT /v1/documento_cotizacion/31"
	aprobacionPrueba     = "2026-12-12T09:00:00-05:00"
	creacionVersionPrevi = "2026-12-10T05:00:00-05:00"
)

// versionAjuste arma una versión enviada (OFERTA_ENVIADA_POST) de la oferta
// 500 como la devuelve el CRUD: con las fechas 5 horas antes de las guardadas
// (envío guardado 2026-12-10 10:00 y vencimiento guardado 2027-01-31 00:00).
func versionAjuste(id int, vigente bool, creacion string) string {
	return versionEnEstado(id, vigente, creacion, EstadoPostOfertaEnviada)
}

// versionEnEstado es versionAjuste en el estado de postulación indicado.
func versionEnEstado(id int, vigente bool, creacion, estado string) string {
	return fmt.Sprintf(`{"Id":%d,"MstCotizacionId":{"Id":500},"FechaEnvio":"2026-12-10T05:00:00-05:00",`+
		`"FechaVencimiento":"2027-01-30T19:00:00-05:00","Descripcion":"Oferta inicial","InformacionEntrega":"Entrega en 10 días",`+
		`"Descuentos":null,"Observaciones":"Versión %d","SoporteCotizacion":"6f1c0000-0000-4000-8000-000000000600",`+
		`"AnteriorId":null,"RegistroActual":%t,"EstadoId":%d,"Activo":true,"FechaCreacion":%q}`,
		id, id, vigente, idsEstadoPrueba[estado], creacion)
}

func aprobacionModificacion(fecha string) string {
	return fmt.Sprintf(`{"Id":44,"HistMstSolicitudCotizacionId":{"Id":70},"EstadoHistId":%d,"Activo":true,"FechaCreacion":%q}`,
		idsEstadoPrueba[EstadoEnviadaModificada], fecha)
}

func respuestaOK(id int) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":{"Id":%d}}`, id)
}

// crudAjusteOferta simula la solicitud 35 en Enviada con modificaciones
// (aprobada el 12 de diciembre), con cierre el 20, y la oferta 500 del
// proveedor 1001 con una versión (600) enviada antes de la aprobación: ítems
// 701 (ítem 1), 702 (ítem 2) y 703 (ítem 3), y el documento 31 para el
// requerido obligatorio 51.
func crudAjusteOferta(t *testing.T, itemsSolicitud ...string) *crudRutasFalso {
	t.Helper()
	crud := crudRegistroOferta(t)
	crud.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnviadaModificada], "2026-12-20"))
	crud.Responder(rutaOfertas, http.StatusOK, lista(oferta(500, 1)))
	crud.Responder(rutaVersiones, http.StatusOK, lista(versionAjuste(600, true, creacionVersionPrevi)))
	crud.Responder(rutaItemsVersion, http.StatusOK, lista(
		itemDeVersionOferta(600, 701, 1, "3000000", 0),
		itemDeVersionOferta(600, 702, 2, "650000", 0.19),
		itemDeVersionOferta(600, 703, 3, "800000", 0.19)))
	if len(itemsSolicitud) == 0 {
		itemsSolicitud = []string{itemSolicitud(1, 10), itemSolicitud(2, 10), itemSolicitud(3, 1)}
	}
	crud.Responder(rutaItemsSol, http.StatusOK, lista(itemsSolicitud...))
	crud.Responder(rutaDocumentos, http.StatusOK, lista(documentoOfertaRequerido(31, 500, 51)))
	crud.Responder(rutaEstadoHistSol, http.StatusOK, lista(aprobacionModificacion(aprobacionPrueba)))
	responderCreados(crud, rutaPostVersion, 610)
	responderCreados(crud, rutaPostEstadoOf, 660)
	responderCreados(crud, rutaPostItem, 711)
	responderCreados(crud, rutaPostRelItem, 811, 812, 813)
	responderCreados(crud, rutaPostDocumento, 911)
	responderCreados(crud, rutaPostDocOferta, 961)
	for ruta, id := range map[string]int{
		rutaPutVersion600: 600, rutaPutItem701: 701, rutaPutItem703: 703,
		rutaDeleteDocumento: 31, rutaPutDocumento31: 31,
	} {
		crud.Responder(ruta, http.StatusOK, respuestaOK(id))
	}
	return crud
}

// entradaAjuste mantiene el ítem 2 igual, cambia el valor del 1, deja de
// cotizar el 3 y cambia el documento obligatorio.
func entradaAjuste() models.OfertaActualizacion {
	return models.OfertaActualizacion{OfertaRegistro: models.OfertaRegistro{
		FechaVencimiento:  ptr("2027-02-15"),
		Descripcion:       ptr("Oferta ajustada"),
		SoporteCotizacion: ptr("6f1c0000-0000-4000-8000-000000000610"),
		Items: []models.ItemOfertaRegistro{
			{DetSolicitudCotizacionId: ptr(2), ValorUnitario: ptr(650000.0), Iva: ptr(0.19), FichaTecnica: ptr("Ficha 702")},
			{DetSolicitudCotizacionId: ptr(1), ValorUnitario: ptr(2900000.0), Iva: ptr(0.0), FichaTecnica: ptr("Ficha 701")},
		},
		Documentos: []models.DocumentoOfertaRegistro{
			{DocumentoRequeridoId: ptr(51), Enlace: ptr("gestor/rut-nuevo")},
		},
	}}
}

func actualizar(entrada models.OfertaActualizacion, roles ...string) (models.OfertaDetalle, error) {
	if len(roles) == 0 {
		roles = []string{"PROVEEDOR"}
	}
	return nuevoServicioRegistro(roles...).Actualizar(context.Background(), 35, entrada)
}

func TestActualizarOfertaCreaUnaVersionNueva(t *testing.T) {
	crud := crudAjusteOferta(t)

	oferta, err := actualizar(entradaAjuste())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}

	// Primero lo nuevo; al final se retira la versión anterior.
	esperadas := []string{
		rutaPostVersion, rutaPostEstadoOf,
		rutaPostRelItem,               // ítem 702, sin cambios
		rutaPostItem, rutaPostRelItem, // ítem 1 con el valor nuevo
		rutaPostDocumento, rutaPostDocOferta, rutaDeleteDocumento,
		rutaPutItem701, rutaPutItem703, rutaPutVersion600,
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras:\n%v\nse esperaba:\n%v", escrituras, esperadas)
	}

	version := crud.Cuerpo(rutaPostVersion)
	if version["MstCotizacionId"].(map[string]any)["Id"] != 500.0 || version["AnteriorId"].(map[string]any)["Id"] != 600.0 ||
		version["RegistroActual"] != true || version["EstadoId"] != float64(idsEstadoPrueba[EstadoPostAjusteConfirmado]) ||
		version["FechaEnvio"] != "2026-12-15T10:00:00-05:00" || version["FechaVencimiento"] != "2027-02-15T00:00:00-05:00" ||
		version["Descripcion"] != "Oferta ajustada" || version["InformacionEntrega"] != nil ||
		version["SoporteCotizacion"] != "6f1c0000-0000-4000-8000-000000000610" {
		t.Fatalf("cuerpo de la versión: %v", version)
	}
	if item := crud.Cuerpo(rutaPostItem); item["DetCotizacionId"] != 1.0 || item["ValorUnitario"] != 2900000.0 ||
		item["MstCotizacionId"].(map[string]any)["Id"] != 500.0 || item["RegistroActual"] != true {
		t.Fatalf("cuerpo del ítem nuevo: %v", item)
	}
	if rel := crud.Cuerpo(rutaPostRelItem); rel["MaestroId"].(map[string]any)["Id"] != 610.0 ||
		rel["DetalleId"].(map[string]any)["Id"] != 711.0 {
		t.Fatalf("cuerpo de la última relación: %v", rel)
	}
	if q := crud.Consultas(rutaPostRelItem); len(q) != 2 {
		t.Fatalf("se esperaban 2 relaciones, hubo %d", len(q))
	}
	if retiro := crud.Cuerpo(rutaPutItem703); retiro["RegistroActual"] != false || retiro["DetCotizacionId"] != 3.0 ||
		retiro["FichaTecnica"] != "Ficha 703" || retiro["UsuarioModificacionId"] != 9001.0 {
		t.Fatalf("retiro del ítem 703: %v", retiro)
	}
	// La versión anterior se reescribe con la hora guardada, no con la que
	// devuelve el CRUD.
	// La versión nueva queda en AJUSTE_CONF_POST y en el historial de estados.
	if h := crud.Cuerpo(rutaPostEstadoOf); h["HistMstCotizacionId"].(map[string]any)["Id"] != 610.0 ||
		h["EstadoHistId"] != float64(idsEstadoPrueba[EstadoPostAjusteConfirmado]) || h["Justificacion"] != motivoAjusteOferta {
		t.Fatalf("historial de estados: %v", h)
	}
	// La anterior conserva su estado.
	if retiro := crud.Cuerpo(rutaPutVersion600); retiro["RegistroActual"] != false ||
		retiro["EstadoId"] != float64(idsEstadoPrueba[EstadoPostOfertaEnviada]) ||
		retiro["FechaEnvio"] != "2026-12-10T10:00:00-05:00" || retiro["FechaVencimiento"] != "2027-01-31T00:00:00-05:00" ||
		retiro["SoporteCotizacion"] != "6f1c0000-0000-4000-8000-000000000600" {
		t.Fatalf("retiro de la versión 600: %v", retiro)
	}

	if oferta.Id != 500 || oferta.Version.Id != 610 || oferta.Version.Numero != 2 || !oferta.Version.Vigente ||
		oferta.Version.AnteriorId == nil || *oferta.Version.AnteriorId != 600 ||
		oferta.Version.EstadoCodigo != EstadoPostAjusteConfirmado {
		t.Fatalf("versión: %+v", oferta.Version)
	}
	if len(oferta.Versiones) != 2 || oferta.Versiones[0].Vigente || !oferta.Versiones[1].Vigente || oferta.Versiones[1].Id != 610 {
		t.Fatalf("versiones: %+v", oferta.Versiones)
	}
	// 1 = 2.900.000 × 10 sin IVA; 2 = 650.000 × 10 + 19 %.
	if len(oferta.Items) != 2 || oferta.Items[0].Id != 711 || oferta.Items[1].Id != 702 {
		t.Fatalf("ítems: %+v", oferta.Items)
	}
	if oferta.Totales != (models.TotalesOferta{Subtotal: 35500000, Iva: 1235000, Total: 36735000}) {
		t.Fatalf("totales: %+v", oferta.Totales)
	}
	if len(oferta.Documentos) != 1 || oferta.Documentos[0].Id != 961 || oferta.Documentos[0].Enlace != "gestor/rut-nuevo" ||
		oferta.Documentos[0].Nombre != nil {
		t.Fatalf("documentos: %+v", oferta.Documentos)
	}
	// Sin Nombre no se envía el campo: el CRUD guarda null.
	if doc := crud.Cuerpo(rutaPostDocumento); doc["Enlace"] != "gestor/rut-nuevo" {
		t.Fatalf("cuerpo del documento: %v", doc)
	} else if _, existe := doc["Nombre"]; existe {
		t.Fatalf("no debía enviar Nombre: %v", doc)
	}
	if q := crud.Consultas(rutaEstadoHistSol); len(q) != 1 ||
		q[0].Get("query") != fmt.Sprintf("HistMstSolicitudCotizacionId.Id:70,EstadoHistId:%d,Activo:true", idsEstadoPrueba[EstadoEnviadaModificada]) {
		t.Fatalf("consulta del historial: %v", q)
	}
}

func TestActualizarOfertaSinCambiosEnDocumentos(t *testing.T) {
	casos := map[string][]models.DocumentoOfertaRegistro{
		"sin Documentos":      nil,
		"con el mismo enlace": {{DocumentoRequeridoId: ptr(51), Enlace: ptr("semilla/31.pdf")}},
	}
	for nombre, documentos := range casos {
		t.Run(nombre, func(t *testing.T) {
			crud := crudAjusteOferta(t)
			entrada := entradaAjuste()
			entrada.Documentos = documentos

			oferta, err := actualizar(entrada)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if crud.Visitas(rutaPostDocumento) != 0 || crud.Visitas(rutaDeleteDocumento) != 0 {
				t.Fatalf("no debía cambiar documentos: %v", crud.Escrituras())
			}
			if len(oferta.Documentos) != 1 || oferta.Documentos[0].Id != 31 {
				t.Fatalf("documentos: %+v", oferta.Documentos)
			}
		})
	}
}

func TestReconfirmarOferta(t *testing.T) {
	// La modificación quitó el ítem 3 y agregó el 4.
	crud := crudAjusteOferta(t, itemSolicitud(1, 10), itemSolicitud(2, 10), itemSolicitud(4, 2))

	oferta, err := actualizar(models.OfertaActualizacion{Reconfirmar: true})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}

	esperadas := []string{rutaPostVersion, rutaPostEstadoOf, rutaPostRelItem, rutaPostRelItem, rutaPutItem703, rutaPutVersion600}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras:\n%v\nse esperaba:\n%v", escrituras, esperadas)
	}
	version := crud.Cuerpo(rutaPostVersion)
	if version["AnteriorId"].(map[string]any)["Id"] != 600.0 || version["Descripcion"] != "Oferta inicial" ||
		version["Observaciones"] != "Versión 600" || version["SoporteCotizacion"] != "6f1c0000-0000-4000-8000-000000000600" ||
		version["FechaVencimiento"] != "2027-01-31T00:00:00-05:00" || version["FechaEnvio"] != "2026-12-15T10:00:00-05:00" {
		t.Fatalf("cuerpo de la versión: %v", version)
	}
	if h := crud.Cuerpo(rutaPostEstadoOf); h["Justificacion"] != motivoReconfirmacion {
		t.Fatalf("historial de estados: %v", h)
	}
	if len(oferta.Items) != 2 || oferta.Items[0].Id != 701 || oferta.Items[1].Id != 702 ||
		oferta.Version.Numero != 2 || len(oferta.Documentos) != 1 || oferta.Documentos[0].Id != 31 {
		t.Fatalf("oferta: %+v", oferta)
	}
}

func TestActualizarOfertaRechazaSinEscribir(t *testing.T) {
	enviada := idsEstadoPrueba[EstadoEnviada]
	modificada := idsEstadoPrueba[EstadoEnviadaModificada]
	casos := []struct {
		nombre  string
		entrada models.OfertaActualizacion
		roles   []string
		ajustar func(*crudRutasFalso)
		estado  int
		mensaje string
	}{
		{nombre: "reconfirmar con datos", entrada: func() models.OfertaActualizacion {
			e := entradaAjuste()
			e.Reconfirmar = true
			return e
		}(), estado: http.StatusBadRequest, mensaje: msgReconfirmarConDatos},
		{nombre: "cuerpo inválido", entrada: func() models.OfertaActualizacion {
			e := entradaAjuste()
			e.Items = nil
			return e
		}(), estado: http.StatusBadRequest, mensaje: msgSinItems},
		{nombre: "rol solicitante", entrada: entradaAjuste(), roles: []string{"JEFE_DEPENDENCIA"},
			estado: http.StatusForbidden, mensaje: msgRolNoAutorizado},
		{nombre: "proveedor no invitado", entrada: entradaAjuste(), ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaInvitaciones, http.StatusOK, lista())
		}, estado: http.StatusForbidden, mensaje: msgRegistroNoInvitado},
		{nombre: "solicitud Enviada sin modificación", entrada: entradaAjuste(), ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(enviada, "2026-12-20"))
		}, estado: http.StatusConflict, mensaje: msgAjusteNoPermitido},
		{nombre: "cierre vencido", entrada: entradaAjuste(), ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(modificada, "2026-12-14"))
		}, estado: http.StatusConflict, mensaje: msgCierreVencido},
		{nombre: "sin oferta registrada", entrada: entradaAjuste(), ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaOfertas, http.StatusOK, lista())
		}, estado: http.StatusConflict, mensaje: msgSinOfertaParaAjustar},
		{nombre: "ya ajustó después de la aprobación", entrada: entradaAjuste(), ajustar: func(c *crudRutasFalso) {
			c.Responder(rutaVersiones, http.StatusOK, lista(versionAjuste(600, true, "2026-12-13T08:00:00-05:00")))
		}, estado: http.StatusConflict, mensaje: msgAjusteYaRealizado},
		{nombre: "ítem que no es de la solicitud", entrada: func() models.OfertaActualizacion {
			e := entradaAjuste()
			e.Items[0].DetSolicitudCotizacionId = ptr(99)
			return e
		}(), estado: http.StatusBadRequest, mensaje: msgItemNoEsDeLaSolicitud},
		{nombre: "falta un obligatorio agregado en la modificación", entrada: models.OfertaActualizacion{Reconfirmar: true},
			ajustar: func(c *crudRutasFalso) {
				c.Responder(rutaRequeridos, http.StatusOK, lista(requerido(51, 35, true), requerido(53, 35, true)))
			}, estado: http.StatusBadRequest, mensaje: msgDocumentoObligatorioFalta},
		{nombre: "reconfirmar sin ítems vigentes", entrada: models.OfertaActualizacion{Reconfirmar: true},
			ajustar: func(c *crudRutasFalso) {
				c.Responder(rutaItemsSol, http.StatusOK, lista(itemSolicitud(4, 1)))
			}, estado: http.StatusConflict, mensaje: msgReconfirmarSinItems},
		{nombre: "reconfirmar con la validez vencida", entrada: models.OfertaActualizacion{Reconfirmar: true},
			ajustar: func(c *crudRutasFalso) {
				c.Responder(rutaVersiones, http.StatusOK, lista(fmt.Sprintf(
					`{"Id":600,"MstCotizacionId":{"Id":500},"FechaEnvio":"2026-12-10T05:00:00-05:00","FechaVencimiento":"2026-12-13T19:00:00-05:00",`+
						`"SoporteCotizacion":"6f1c0000-0000-4000-8000-000000000600","RegistroActual":true,"EstadoId":%d,"Activo":true,"FechaCreacion":%q}`,
					idsEstadoPrueba[EstadoPostOfertaEnviada], creacionVersionPrevi)))
			}, estado: http.StatusConflict, mensaje: msgValidezOfertaVencida},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudAjusteOferta(t)
			if c.ajustar != nil {
				c.ajustar(crud)
			}
			_, err := actualizar(c.entrada, c.roles...)
			if estado := estadoDeError(t, err); estado != c.estado || err.Error() != c.mensaje {
				t.Fatalf("se esperaba %d %q, llegó %d %q", c.estado, c.mensaje, estado, err.Error())
			}
			if escrituras := crud.Escrituras(); len(escrituras) != 0 {
				t.Fatalf("no debía escribir: %v", escrituras)
			}
		})
	}
}

func TestActualizarOfertaSinRegistroDeAprobacion(t *testing.T) {
	crud := crudAjusteOferta(t)
	crud.Responder(rutaEstadoHistSol, http.StatusOK, lista())

	if _, err := actualizar(entradaAjuste()); err != nil {
		t.Fatalf("sin registro de la aprobación se permite el ajuste: %v", err)
	}
	if crud.Visitas(rutaPutVersion600) != 1 {
		t.Fatal("se esperaba la nueva versión")
	}
}

func TestActualizarOfertaRevierteSiUnaEscrituraFalla(t *testing.T) {
	crud := crudAjusteOferta(t)
	// Falla el último paso: retirar la versión anterior.
	crud.Responder(rutaPutVersion600, http.StatusInternalServerError, `{"Success":false,"Status":"500"}`)
	for _, ruta := range []string{
		"DELETE /v1/documento/911", "DELETE /v1/documento_cotizacion/961",
		"DELETE /v1/rel_hist_mst_det_cotizacion/811", "DELETE /v1/rel_hist_mst_det_cotizacion/812",
		"DELETE /v1/hist_det_cotizacion/711", "DELETE /v1/hist_mst_cotizacion_estado_hist/660",
		"DELETE /v1/hist_mst_cotizacion/610",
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
	reversa := escrituras[inicio:]
	esperada := []string{
		rutaPutItem703, rutaPutItem701, rutaPutDocumento31,
		"DELETE /v1/documento_cotizacion/961", "DELETE /v1/documento/911",
		"DELETE /v1/rel_hist_mst_det_cotizacion/812", "DELETE /v1/hist_det_cotizacion/711",
		"DELETE /v1/rel_hist_mst_det_cotizacion/811", "DELETE /v1/hist_mst_cotizacion_estado_hist/660",
		"DELETE /v1/hist_mst_cotizacion/610",
	}
	if !reflect.DeepEqual(reversa, esperada) {
		t.Fatalf("reversa:\n%v\nse esperaba:\n%v", reversa, esperada)
	}
	if c := crud.Cuerpo(rutaPutItem703); c["RegistroActual"] != true {
		t.Fatalf("el ítem 703 debía volver a ser el registro actual: %v", c)
	}
	if c := crud.Cuerpo(rutaPutDocumento31); c["Activo"] != true {
		t.Fatalf("el documento 31 debía reactivarse: %v", c)
	}
}

func TestActualizarOfertaRechazaIdInvalido(t *testing.T) {
	_, err := nuevoServicioRegistro("PROVEEDOR").Actualizar(context.Background(), 0, entradaAjuste())
	if estado := estadoDeError(t, err); estado != http.StatusBadRequest {
		t.Fatalf("se esperaba 400, llegó %d", estado)
	}
}

func TestHoraGuardadaCRUD(t *testing.T) {
	casos := map[string]string{
		"2026-12-10T05:00:00-05:00":        "2026-12-10T10:00:00-05:00",
		"2027-01-30T19:00:00-05:00":        "2027-01-31T00:00:00-05:00",
		"2026-12-15T11:59:59.705078-05:00": "2026-12-15T16:59:59.705078-05:00",
	}
	for leida, guardada := range casos {
		h, err := horaGuardadaCRUD(leida)
		if err != nil || h.Format(time.RFC3339Nano) != guardada {
			t.Fatalf("%s: se esperaba %s, llegó %s (%v)", leida, guardada, h.Format(time.RFC3339Nano), err)
		}
	}
	if _, err := horaGuardadaCRUD("10/12/2026"); err == nil {
		t.Fatal("se esperaba error con una fecha en otro formato")
	}
}

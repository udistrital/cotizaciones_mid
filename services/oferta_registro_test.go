package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Rutas del CRUD simulado que usa el registro de la oferta.
const (
	rutaProveedor       = "GET /v1/proveedor"
	rutaRequeridos      = "GET /v1/documento_requerido"
	rutaPostOferta      = "POST /v1/mst_cotizacion"
	rutaPostVersion     = "POST /v1/hist_mst_cotizacion"
	rutaPostItem        = "POST /v1/hist_det_cotizacion"
	rutaPostRelItem     = "POST /v1/rel_hist_mst_det_cotizacion"
	rutaPostDocumento   = "POST /v1/documento"
	rutaPostDocOferta   = "POST /v1/documento_cotizacion"
	rutaPostEstadoOf    = "POST /v1/hist_mst_cotizacion_estado_hist"
	proveedorDeLaSesion = 1001
)

func nuevoServicioRegistro(roles ...string) *OfertaService {
	return NewOfertaService(
		OfertaConfig{
			TipoParametroEstadoSolicitud:   "EST_SOL_COT",
			TipoParametroEstadoPostulacion: "EST_POST_COT",
			Roles:                          rolesRegistroPrueba,
			Ahora:                          func() time.Time { return ahoraPrueba },
		},
		&parametrosEstadoFalso{},
		sesionFalsa{sesion: Sesion{TerceroId: 9001, Roles: roles}},
	)
}

var rolesRegistroPrueba = map[GrupoRol][]string{
	GrupoSolicitante: {"JEFE_DEPENDENCIA", "ORDENADOR_DEL_GASTO"},
	GrupoOrdenador:   {"ORDENADOR_DEL_GASTO"},
	GrupoProveedor:   {"PROVEEDOR"},
}

// creado arma la respuesta de un POST del CRUD con el Id asignado.
func creado(id int) string {
	return fmt.Sprintf(`{"Success":true,"Status":"201","Message":"Registration successful","Data":{"Id":%d}}`, id)
}

// responderCreados fija los Ids que devuelven los POST sucesivos de una ruta.
func responderCreados(f *crudRutasFalso, clave string, ids ...int) {
	ruta := &respuestaRuta{}
	for _, id := range ids {
		ruta.estados = append(ruta.estados, http.StatusCreated)
		ruta.cuerpos = append(ruta.cuerpos, creado(id))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rutas[clave] = ruta
}

func requerido(id, solicitud int, obligatorio bool) string {
	return fmt.Sprintf(`{"Id":%d,"SolicitudCotizacionId":{"Id":%d},"TipoDocumentoId":4,"Descripcion":"Requisito %d","Obligatorio":%t,"Activo":true}`,
		id, solicitud, id, obligatorio)
}

func proveedorPersona(id, tercero int) string {
	return fmt.Sprintf(`{"Id":%d,"TerceroId":%d,"Activo":true}`, id, tercero)
}

// crudRegistroOferta simula una solicitud 35 Enviada, con cierre el 20 de
// diciembre, tres ítems, dos documentos requeridos (51 obligatorio) y el
// proveedor 1001 invitado sin oferta. El mismo servidor atiende el CRUD de
// cotizaciones y el de proveedores.
func crudRegistroOferta(t *testing.T) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	crud.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnviada], "2026-12-20"))
	crud.Responder(rutaProveedor, http.StatusOK, lista(proveedorPersona(proveedorDeLaSesion, 9001)))
	crud.Responder(rutaInvitaciones, http.StatusOK, lista(invitacion(1, 35, proveedorDeLaSesion)))
	crud.Responder(rutaOfertas, http.StatusOK, lista())
	crud.Responder(rutaItemsSol, http.StatusOK, lista(
		itemSolicitud(1, 10), itemSolicitud(2, 10), itemSolicitud(3, 1)))
	crud.Responder(rutaRequeridos, http.StatusOK, lista(requerido(51, 35, true), requerido(52, 35, false)))
	responderCreados(crud, rutaPostOferta, 500)
	responderCreados(crud, rutaPostVersion, 600)
	responderCreados(crud, rutaPostEstadoOf, 650)
	responderCreados(crud, rutaPostItem, 701, 702)
	responderCreados(crud, rutaPostRelItem, 801, 802)
	responderCreados(crud, rutaPostDocumento, 901)
	responderCreados(crud, rutaPostDocOferta, 951)

	srv := httptest.NewServer(crud)
	t.Cleanup(srv.Close)
	for _, clave := range []string{"CotizacionesCrudHost", claveHostProveedores} {
		anterior, _ := beego.AppConfig.String(clave)
		if err := beego.AppConfig.Set(clave, srv.URL+"/v1"); err != nil {
			t.Fatalf("no se pudo configurar %s: %v", clave, err)
		}
		t.Cleanup(func() { _ = beego.AppConfig.Set(clave, anterior) })
	}
	return crud
}

func ptr[T any](v T) *T { return &v }

// entradaOferta cotiza los ítems 1 y 2 (oferta parcial: el 3 no se cotiza) y
// adjunta el documento obligatorio 51.
func entradaOferta() models.OfertaRegistro {
	return models.OfertaRegistro{
		FechaVencimiento:   ptr("2027-01-31"),
		Descripcion:        ptr("Oferta de prueba"),
		InformacionEntrega: ptr("Entrega en 10 días"),
		SoporteCotizacion:  ptr("6f1c0000-0000-4000-8000-000000000001"),
		Items: []models.ItemOfertaRegistro{
			{DetSolicitudCotizacionId: ptr(2), ValorUnitario: ptr(650000.0), Iva: ptr(0.19), FichaTecnica: ptr("Ficha 2")},
			{DetSolicitudCotizacionId: ptr(1), ValorUnitario: ptr(3000000.0), Iva: ptr(0.0), FichaTecnica: ptr("Ficha 1")},
		},
		Documentos: []models.DocumentoOfertaRegistro{
			{DocumentoRequeridoId: ptr(51), Enlace: ptr("gestor/abc"), Nombre: ptr("  rut.pdf ")},
		},
	}
}

func estadoDeError(t *testing.T, err error) int {
	t.Helper()
	var se *SolicitudError
	if !errors.As(err, &se) {
		t.Fatalf("se esperaba un SolicitudError, llegó %v", err)
	}
	return se.StatusCode
}

func TestRegistrarOfertaCreaLosRegistrosEnOrden(t *testing.T) {
	crud := crudRegistroOferta(t)

	oferta, err := nuevoServicioRegistro("PROVEEDOR").Registrar(context.Background(), 35, entradaOferta())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}

	esperadas := []string{
		rutaPostOferta, rutaPostVersion, rutaPostEstadoOf,
		rutaPostItem, rutaPostRelItem, rutaPostItem, rutaPostRelItem,
		rutaPostDocumento, rutaPostDocOferta,
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, esperadas) {
		t.Fatalf("escrituras:\n%v\nse esperaba:\n%v", escrituras, esperadas)
	}

	if c := crud.Cuerpo(rutaPostOferta); c["RelSolicitudCotizacionProveedorId"].(map[string]any)["Id"] != 1.0 ||
		c["UsuarioCreacionId"] != 9001.0 {
		t.Fatalf("cuerpo de la oferta: %v", c)
	}
	version := crud.Cuerpo(rutaPostVersion)
	if version["MstCotizacionId"].(map[string]any)["Id"] != 500.0 || version["RegistroActual"] != true ||
		version["FechaEnvio"] != "2026-12-15T10:00:00-05:00" || version["FechaVencimiento"] != "2027-01-31T00:00:00-05:00" ||
		version["SoporteCotizacion"] != "6f1c0000-0000-4000-8000-000000000001" || version["Descuentos"] != nil ||
		version["EstadoId"] != float64(idsEstadoPrueba[EstadoPostAplicando]) {
		t.Fatalf("cuerpo de la versión: %v", version)
	}
	// La oferta nace en APLICANDO_POST (borrador) y queda en su historial.
	if h := crud.Cuerpo(rutaPostEstadoOf); h["HistMstCotizacionId"].(map[string]any)["Id"] != 600.0 ||
		h["EstadoHistId"] != float64(idsEstadoPrueba[EstadoPostAplicando]) || h["ResponsableTerceroId"] != 9001.0 ||
		h["Justificacion"] != motivoRegistroOferta {
		t.Fatalf("cuerpo del historial de estados: %v", h)
	}
	// El último ítem enviado es el 1.
	item := crud.Cuerpo(rutaPostItem)
	if item["DetCotizacionId"] != 1.0 || item["DetSolicitudCotizacionId"] != 1.0 ||
		item["MstCotizacionId"].(map[string]any)["Id"] != 500.0 || item["ValorUnitario"] != 3000000.0 ||
		item["Iva"] != 0.0 || item["FichaTecnica"] != "Ficha 1" || item["RegistroActual"] != true {
		t.Fatalf("cuerpo del ítem: %v", item)
	}
	if rel := crud.Cuerpo(rutaPostRelItem); rel["MaestroId"].(map[string]any)["Id"] != 600.0 ||
		rel["DetalleId"].(map[string]any)["Id"] != 702.0 {
		t.Fatalf("cuerpo de la relación: %v", rel)
	}
	if doc := crud.Cuerpo(rutaPostDocumento); doc["TipoDocumentoId"] != 4.0 || doc["Enlace"] != "gestor/abc" ||
		doc["Nombre"] != "rut.pdf" {
		t.Fatalf("cuerpo del documento: %v", doc)
	}
	if rel := crud.Cuerpo(rutaPostDocOferta); rel["DocumentoRequeridoId"].(map[string]any)["Id"] != 51.0 ||
		rel["CotizacionId"].(map[string]any)["Id"] != 500.0 || rel["DocumentoId"].(map[string]any)["Id"] != 901.0 {
		t.Fatalf("cuerpo del documento de la oferta: %v", rel)
	}

	if oferta.Id != 500 || oferta.SolicitudId != 35 || oferta.ProveedorId != proveedorDeLaSesion ||
		oferta.InvitacionId != 1 || oferta.Version.Id != 600 || !oferta.Version.Vigente || oferta.Version.Numero != 1 ||
		len(oferta.Versiones) != 1 || oferta.Version.EstadoCodigo != EstadoPostAplicando {
		t.Fatalf("oferta: %+v", oferta)
	}
	// Ítems ordenados como en la solicitud: 1 = 3.000.000 × 10 sin IVA;
	// 2 = 650.000 × 10 + 19 %.
	if len(oferta.Items) != 2 || oferta.Items[0].DetSolicitudCotizacionId != 1 || oferta.Items[0].Id != 702 ||
		oferta.Items[1].Total != 7735000 {
		t.Fatalf("ítems: %+v", oferta.Items)
	}
	if oferta.Totales != (models.TotalesOferta{Subtotal: 36500000, Iva: 1235000, Total: 37735000}) {
		t.Fatalf("totales: %+v", oferta.Totales)
	}
	if len(oferta.Documentos) != 1 || oferta.Documentos[0].Id != 951 || oferta.Documentos[0].DocumentoId != 901 ||
		!oferta.Documentos[0].Obligatorio || oferta.Documentos[0].Nombre == nil || *oferta.Documentos[0].Nombre != "rut.pdf" {
		t.Fatalf("documentos: %+v", oferta.Documentos)
	}
	// La consulta del proveedor filtra por el tercero de la sesión.
	if q := crud.Consultas(rutaProveedor); len(q) != 1 || q[0].Get("query") != "TerceroId:9001,Activo:true" {
		t.Fatalf("consulta del proveedor: %v", q)
	}
}

func TestRegistrarOfertaRechazaCuerpoInvalidoSinConsultarElCRUD(t *testing.T) {
	casos := map[string]func(*models.OfertaRegistro){
		"sin fecha de vencimiento": func(e *models.OfertaRegistro) { e.FechaVencimiento = nil },
		"fecha con otro formato":   func(e *models.OfertaRegistro) { e.FechaVencimiento = ptr("31/01/2027") },
		"vencimiento ya pasado":    func(e *models.OfertaRegistro) { e.FechaVencimiento = ptr("2026-12-14") },
		"soporte que no es UUID":   func(e *models.OfertaRegistro) { e.SoporteCotizacion = ptr("archivo.pdf") },
		"sin soporte":              func(e *models.OfertaRegistro) { e.SoporteCotizacion = nil },
		"sin ítems":                func(e *models.OfertaRegistro) { e.Items = nil },
		"ítem sin identificador":   func(e *models.OfertaRegistro) { e.Items[0].DetSolicitudCotizacionId = nil },
		"ítem repetido":            func(e *models.OfertaRegistro) { e.Items[1].DetSolicitudCotizacionId = ptr(2) },
		"valor negativo":           func(e *models.OfertaRegistro) { e.Items[0].ValorUnitario = ptr(-1.0) },
		"sin valor":                func(e *models.OfertaRegistro) { e.Items[0].ValorUnitario = nil },
		"IVA mayor que 1":          func(e *models.OfertaRegistro) { e.Items[0].Iva = ptr(19.0) },
		"sin IVA":                  func(e *models.OfertaRegistro) { e.Items[0].Iva = nil },
		"ficha técnica vacía":      func(e *models.OfertaRegistro) { e.Items[0].FichaTecnica = ptr("  ") },
		"documento sin enlace":     func(e *models.OfertaRegistro) { e.Documentos[0].Enlace = nil },
		"documento sin requerido":  func(e *models.OfertaRegistro) { e.Documentos[0].DocumentoRequeridoId = nil },
		"documento repetido": func(e *models.OfertaRegistro) {
			e.Documentos = append(e.Documentos, models.DocumentoOfertaRegistro{DocumentoRequeridoId: ptr(51), Enlace: ptr("otro")})
		},
	}
	for nombre, modificar := range casos {
		t.Run(nombre, func(t *testing.T) {
			crud := crudRegistroOferta(t)
			entrada := entradaOferta()
			modificar(&entrada)
			_, err := nuevoServicioRegistro("PROVEEDOR").Registrar(context.Background(), 35, entrada)
			if estado := estadoDeError(t, err); estado != http.StatusBadRequest {
				t.Fatalf("se esperaba 400, llegó %d", estado)
			}
			if crud.Visitas(rutaCabecera) != 0 || len(crud.Escrituras()) != 0 {
				t.Fatal("no debía consultar ni escribir en el CRUD")
			}
		})
	}
}

func TestRegistrarOfertaRechazaSinEscribir(t *testing.T) {
	casos := []struct {
		nombre   string
		roles    []string
		preparar func(*crudRutasFalso)
		entrada  func(*models.OfertaRegistro)
		estado   int
		mensaje  string
	}{
		{nombre: "rol que no es proveedor", roles: []string{"JEFE_DEPENDENCIA"},
			estado: http.StatusForbidden, mensaje: msgRolNoAutorizado},
		{nombre: "solicitud inexistente", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaCabecera, http.StatusOK, lista())
		}, estado: http.StatusNotFound, mensaje: msgSolicitudNoEncontrada},
		{nombre: "usuario sin registro de proveedor", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaProveedor, http.StatusNotFound, `{"Success":false,"Status":"404","Data":null}`)
		}, estado: http.StatusForbidden, mensaje: msgProveedorNoRegistrado},
		{nombre: "usuario con dos proveedores activos", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaProveedor, http.StatusOK, lista(proveedorPersona(1001, 9001), proveedorPersona(1002, 9001)))
		}, estado: http.StatusConflict, mensaje: msgProveedorDuplicado},
		{nombre: "CRUD de proveedores caído", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaProveedor, http.StatusInternalServerError, `{}`)
		}, estado: http.StatusBadGateway, mensaje: msgConsultarProveedor},
		{nombre: "proveedor no invitado", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaInvitaciones, http.StatusOK, lista(invitacion(1, 35, 2002)))
		}, estado: http.StatusForbidden, mensaje: msgRegistroNoInvitado},
		{nombre: "solicitud en Borrador", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoBorrador], "2026-12-20"))
		}, estado: http.StatusConflict, mensaje: msgSolicitudNoRecibeOfertas},
		{nombre: "solicitud Enviada modificada", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnviadaModificada], "2026-12-20"))
		}, estado: http.StatusConflict, mensaje: msgSolicitudNoRecibeOfertas},
		{nombre: "solicitud en evaluación", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-20"))
		}, estado: http.StatusConflict, mensaje: msgSolicitudNoRecibeOfertas},
		{nombre: "fecha de cierre vencida", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnviada], "2026-12-14"))
		}, estado: http.StatusConflict, mensaje: msgCierreVencido},
		{nombre: "oferta ya registrada", preparar: func(c *crudRutasFalso) {
			c.Responder(rutaOfertas, http.StatusOK, lista(oferta(9, 1)))
		}, estado: http.StatusConflict, mensaje: msgOfertaYaRegistrada},
		{nombre: "ítem que no es de la solicitud", entrada: func(e *models.OfertaRegistro) {
			e.Items[0].DetSolicitudCotizacionId = ptr(99)
		}, estado: http.StatusBadRequest, mensaje: msgItemNoEsDeLaSolicitud},
		{nombre: "documento que no es de la solicitud", entrada: func(e *models.OfertaRegistro) {
			e.Documentos = append(e.Documentos, models.DocumentoOfertaRegistro{DocumentoRequeridoId: ptr(77), Enlace: ptr("x")})
		}, estado: http.StatusBadRequest, mensaje: msgDocumentoNoEsDeLaSolicitud},
		{nombre: "falta el documento obligatorio", entrada: func(e *models.OfertaRegistro) {
			e.Documentos = []models.DocumentoOfertaRegistro{{DocumentoRequeridoId: ptr(52), Enlace: ptr("x")}}
		}, estado: http.StatusBadRequest, mensaje: msgDocumentoObligatorioFalta},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			crud := crudRegistroOferta(t)
			if caso.preparar != nil {
				caso.preparar(crud)
			}
			entrada := entradaOferta()
			if caso.entrada != nil {
				caso.entrada(&entrada)
			}
			roles := caso.roles
			if roles == nil {
				roles = []string{"PROVEEDOR"}
			}
			_, err := nuevoServicioRegistro(roles...).Registrar(context.Background(), 35, entrada)
			if estado := estadoDeError(t, err); estado != caso.estado || err.Error() != caso.mensaje {
				t.Fatalf("se esperaba %d %q, llegó %d %q", caso.estado, caso.mensaje, estado, err.Error())
			}
			if escrituras := crud.Escrituras(); len(escrituras) != 0 {
				t.Fatalf("no debía escribir en el CRUD: %v", escrituras)
			}
		})
	}
}

func TestRegistrarOfertaSinDocumentosRequeridos(t *testing.T) {
	crud := crudRegistroOferta(t)
	crud.Responder(rutaRequeridos, http.StatusNotFound, `{"Success":false,"Status":"404","Data":null}`)
	entrada := entradaOferta()
	entrada.Documentos = nil

	oferta, err := nuevoServicioRegistro("PROVEEDOR").Registrar(context.Background(), 35, entrada)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(oferta.Documentos) != 0 || crud.Visitas(rutaPostDocumento) != 0 {
		t.Fatalf("no debía registrar documentos: %+v", oferta.Documentos)
	}
}

func TestRegistrarOfertaRevierteSiUnaEscrituraFalla(t *testing.T) {
	crud := crudRegistroOferta(t)
	// Falla la relación del segundo ítem.
	crud.mu.Lock()
	crud.rutas[rutaPostRelItem] = &respuestaRuta{
		estados: []int{http.StatusCreated, http.StatusBadRequest},
		cuerpos: []string{creado(801), `{"Success":false,"Status":"400"}`},
	}
	crud.mu.Unlock()
	for _, ruta := range []string{
		"DELETE /v1/rel_hist_mst_det_cotizacion/801", "DELETE /v1/hist_det_cotizacion/701",
		"DELETE /v1/hist_det_cotizacion/702", "DELETE /v1/hist_mst_cotizacion_estado_hist/650",
		"DELETE /v1/hist_mst_cotizacion/600", "DELETE /v1/mst_cotizacion/500",
	} {
		crud.Responder(ruta, http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":1}}`)
	}

	_, err := nuevoServicioRegistro("PROVEEDOR").Registrar(context.Background(), 35, entradaOferta())
	if estado := estadoDeError(t, err); estado != http.StatusBadGateway || err.Error() != msgRegistrarOferta {
		t.Fatalf("se esperaba 502 %q, llegó %d %q", msgRegistrarOferta, estado, err.Error())
	}

	var borrados []string
	for _, e := range crud.Escrituras() {
		if strings.HasPrefix(e, "DELETE ") {
			borrados = append(borrados, e)
		}
	}
	esperados := []string{
		"DELETE /v1/hist_det_cotizacion/702",
		"DELETE /v1/rel_hist_mst_det_cotizacion/801",
		"DELETE /v1/hist_det_cotizacion/701",
		"DELETE /v1/hist_mst_cotizacion_estado_hist/650",
		"DELETE /v1/hist_mst_cotizacion/600",
		"DELETE /v1/mst_cotizacion/500",
	}
	if !reflect.DeepEqual(borrados, esperados) {
		t.Fatalf("borrados:\n%v\nse esperaba:\n%v", borrados, esperados)
	}
	if crud.Visitas(rutaPostDocumento) != 0 {
		t.Fatal("no debía seguir escribiendo después del fallo")
	}
}

func TestRegistrarOfertaRechazaIdInvalido(t *testing.T) {
	_, err := nuevoServicioRegistro("PROVEEDOR").Registrar(context.Background(), 0, entradaOferta())
	if estado := estadoDeError(t, err); estado != http.StatusBadRequest {
		t.Fatalf("se esperaba 400, llegó %d", estado)
	}
}

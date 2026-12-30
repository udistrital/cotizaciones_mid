package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Rutas del CRUD simulado que usa la consulta de ofertas.
const (
	rutaCabecera     = "GET /v1/hist_mst_solicitud_cotizacion"
	rutaInvitaciones = "GET /v1/rel_solicitud_cotizacion_proveedor"
	rutaOfertas      = "GET /v1/mst_cotizacion"
	rutaVersiones    = "GET /v1/hist_mst_cotizacion"
	rutaItemsVersion = "GET /v1/rel_hist_mst_det_cotizacion"
	rutaItemsSol     = "GET /v1/hist_det_solicitud_cotizacion"
	rutaDocumentos   = "GET /v1/documento_cotizacion"
)

// ahoraPrueba es el 15 de diciembre de 2026, 10:00 en Colombia.
var ahoraPrueba = time.Date(2026, 12, 15, 10, 0, 0, 0, zonaColombia)

func nuevoServicioOferta(roles ...string) *OfertaService {
	return NewOfertaService(
		OfertaConfig{
			TipoParametroEstadoSolicitud:   "EST_SOL_COT",
			TipoParametroEstadoPostulacion: "EST_POST_COT",
			Roles:                          rolesPrueba,
			Ahora:                          func() time.Time { return ahoraPrueba },
		},
		&parametrosEstadoFalso{},
		sesionFalsa{sesion: Sesion{TerceroId: 9001, Roles: roles}},
	)
}

// lista envuelve registros como una respuesta de colección del CRUD.
func lista(registros ...string) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Message":"Request successful","Data":[%s],"Total":%d}`,
		strings.Join(registros, ","), len(registros))
}

func cabeceraOferta(estado int, cierre string) string {
	fecha := "null"
	if cierre != "" {
		fecha = fmt.Sprintf("%q", cierre)
	}
	return lista(fmt.Sprintf(`{"Id":70,"EstadoId":%d,"FechaCierre":%s}`, estado, fecha))
}

func invitacion(id, solicitud, proveedor int) string {
	return fmt.Sprintf(`{"Id":%d,"MstSolicitudCotizacionId":{"Id":%d},"ProveedorId":%d,"Activo":true,"FechaCreacion":"2026-12-01T08:00:00-05:00"}`,
		id, solicitud, proveedor)
}

func oferta(id, invitacion int) string {
	return fmt.Sprintf(`{"Id":%d,"RelSolicitudCotizacionProveedorId":{"Id":%d},"Activo":true}`, id, invitacion)
}

func versionOferta(id, oferta int, envio string, vigente bool) string {
	return versionOfertaAnterior(id, oferta, envio, vigente, 0)
}

// versionOfertaAnterior es versionOferta con AnteriorId (0 = sin anterior).
func versionOfertaAnterior(id, oferta int, envio string, vigente bool, anterior int) string {
	previa := "null"
	if anterior > 0 {
		previa = fmt.Sprintf(`{"Id":%d}`, anterior)
	}
	return fmt.Sprintf(`{"Id":%d,"MstCotizacionId":{"Id":%d},"FechaEnvio":%q,"FechaVencimiento":"2027-01-31T00:00:00-05:00",`+
		`"Descripcion":"Oferta %d","InformacionEntrega":"Entrega en 10 días","Descuentos":null,"Observaciones":"Versión %d",`+
		`"SoporteCotizacion":"6f1c0000-0000-4000-8000-%012d","AnteriorId":%s,"RegistroActual":%t,"Activo":true}`,
		id, oferta, envio, oferta, id, id, previa, vigente)
}

// itemVersion arma una relación versión-ítem con el ítem expandido. valor
// vacío significa ValorUnitario nulo.
func itemDeVersionOferta(version, item, detSolicitud int, valor string, iva float64) string {
	if valor == "" {
		valor = "null"
	}
	// DetCotizacionId toma el mismo valor que el ítem de la solicitud, como en
	// la semilla.
	return fmt.Sprintf(`{"Id":%d,"MaestroId":{"Id":%d},"DetalleId":{"Id":%d,"DetCotizacionId":%d,"DetSolicitudCotizacionId":%d,`+
		`"ValorUnitario":%s,"Iva":%g,"FichaTecnica":"Ficha %d","Activo":true},"Activo":true}`,
		900+item, version, item, detSolicitud, detSolicitud, valor, iva, item)
}

func itemSolicitud(det int, cantidad float64) string {
	return fmt.Sprintf(`{"DetSolicitudCotizacionId":%d,"Nombre":"Ítem %d","Descripcion":"Detalle %d","UnidadMedidaId":1,`+
		`"Cantidad":%g,"RegistroActual":true,"Activo":true}`, det, det, det, cantidad)
}

// documentoOferta arma un documento de la oferta con el documento requerido
// y el documento expandidos.
func documentoOferta(id, oferta int) string {
	return documentoOfertaRequerido(id, oferta, 50+id)
}

func documentoOfertaRequerido(id, oferta, requerido int) string {
	return fmt.Sprintf(`{"Id":%d,"CotizacionId":{"Id":%d},`+
		`"DocumentoRequeridoId":{"Id":%d,"TipoDocumentoId":4,"Descripcion":"Requisito %d","Obligatorio":true},`+
		`"DocumentoId":{"Id":%d,"TipoDocumentoId":4,"Nombre":%s,"Enlace":"semilla/%d.pdf"},"Activo":true,"FechaCreacion":"2026-12-08T10:30:00-05:00"}`,
		id, oferta, requerido, requerido, 70+id, nombreSemilla(id), id)
}

// nombreSemilla da nombre original solo al documento 1: los demás son
// anteriores a documento.nombre (#109) y lo tienen en null.
func nombreSemilla(id int) string {
	if id == 1 {
		return `"Cámara de comercio.pdf"`
	}
	return "null"
}

// crudSolicitudConOfertas reproduce la semilla de #115: tres invitados, dos
// con oferta (1001 con dos versiones, 1003 con un ítem sin valor) y uno sin
// oferta (1004).
func crudSolicitudConOfertas(t *testing.T, estado int, cierre string) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	// Las consultas de ofertas son de solo lectura: cualquier escritura falla.
	t.Cleanup(func() {
		if escrituras := crud.Escrituras(); len(escrituras) != 0 {
			t.Errorf("la consulta escribió en el CRUD: %v", escrituras)
		}
	})
	crud.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(estado, cierre))
	crud.Responder(rutaInvitaciones, http.StatusOK, lista(
		invitacion(3, 35, 1004), invitacion(1, 35, 1001), invitacion(2, 35, 1003)))
	crud.Responder(rutaOfertas, http.StatusOK, lista(oferta(1, 1), oferta(2, 2)))
	// La versión vigente de 1001 se envió antes que la única de 1003.
	crud.Responder(rutaVersiones, http.StatusOK, lista(
		versionOfertaAnterior(2, 1, "2026-12-08T10:30:00-05:00", true, 1),
		versionOferta(1, 1, "2026-12-05T09:00:00-05:00", false),
		versionOferta(3, 2, "2026-12-09T16:45:00-05:00", true)))
	// La versión 1 de 1001 tenía el portátil más caro; los ítems 12 y 13 no
	// cambiaron y quedan enlazados a las dos versiones.
	crud.Responder(rutaItemsVersion, http.StatusOK, lista(
		itemDeVersionOferta(1, 10, 1, "3200000", 0.19), itemDeVersionOferta(1, 12, 2, "650000", 0.19), itemDeVersionOferta(1, 13, 3, "800000", 0.19),
		itemDeVersionOferta(2, 11, 1, "2950000", 0.19), itemDeVersionOferta(2, 12, 2, "650000", 0.19), itemDeVersionOferta(2, 13, 3, "800000", 0.19),
		itemDeVersionOferta(3, 21, 1, "3100000", 0.05), itemDeVersionOferta(3, 22, 2, "600000", 0), itemDeVersionOferta(3, 23, 3, "", 0.19)))
	crud.Responder(rutaItemsSol, http.StatusOK, lista(
		itemSolicitud(1, 10), itemSolicitud(2, 10), itemSolicitud(3, 1)))
	crud.Responder(rutaDocumentos, http.StatusOK, lista(
		documentoOferta(1, 1), documentoOferta(2, 1), documentoOferta(3, 2)))
	nuevoCRUDRutas(t, crud)
	return crud
}

// porLotes parte los registros como lo hace listarPorIds y arma una
// respuesta por lote.
func porLotes(registros []string) []string {
	var cuerpos []string
	for inicio := 0; inicio < len(registros); inicio += tamanoLoteIds {
		cuerpos = append(cuerpos, lista(registros[inicio:min(inicio+tamanoLoteIds, len(registros))]...))
	}
	return cuerpos
}

// estadoHTTP devuelve el código de un SolicitudError, o 0.
func estadoHTTP(err error) int {
	var se *SolicitudError
	if errors.As(err, &se) {
		return se.StatusCode
	}
	return 0
}

func TestListarOfertasSolicitudCerrada(t *testing.T) {
	crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")

	listado, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if listado.SolicitudId != 35 || !listado.OfertasVisibles {
		t.Fatalf("cabecera inesperada: %+v", listado)
	}
	c := listado.Conteos
	if c.Invitados != 3 || c.ConOferta == nil || *c.ConOferta != 2 || c.SinOferta == nil || *c.SinOferta != 1 {
		t.Fatalf("conteos inesperados: %+v", c)
	}

	// Orden: con oferta por fecha de envío de la versión vigente, luego sin oferta.
	var orden []int
	for _, fila := range listado.Invitaciones {
		orden = append(orden, fila.ProveedorId)
	}
	if fmt.Sprint(orden) != "[1001 1003 1004]" {
		t.Fatalf("orden inesperado: %v", orden)
	}

	p1001 := listado.Invitaciones[0]
	if p1001.TieneOferta == nil || !*p1001.TieneOferta || p1001.Oferta == nil || p1001.InvitacionId != 1 {
		t.Fatalf("fila 1001 inesperada: %+v", p1001)
	}
	o := *p1001.Oferta
	if o.Id != 1 || o.VersionId != 2 || o.NumeroVersion != 2 || o.CantidadVersiones != 2 ||
		o.ItemsCotizados != 3 || o.ItemsSolicitud != 3 || o.Documentos != 2 {
		t.Fatalf("resumen 1001 inesperado: %+v", o)
	}
	if o.Totales.Subtotal != 36800000 || o.Totales.Iva != 6992000 || o.Totales.Total != 43792000 {
		t.Fatalf("totales 1001 inesperados: %+v", o.Totales)
	}

	o3 := listado.Invitaciones[1].Oferta
	if o3 == nil || o3.NumeroVersion != 1 || o3.CantidadVersiones != 1 || o3.ItemsCotizados != 2 || o3.Documentos != 1 {
		t.Fatalf("resumen 1003 inesperado: %+v", o3)
	}
	if o3.Totales.Subtotal != 37000000 || o3.Totales.Iva != 1550000 || o3.Totales.Total != 38550000 {
		t.Fatalf("totales 1003 inesperados: %+v", o3.Totales)
	}

	p1004 := listado.Invitaciones[2]
	if p1004.TieneOferta == nil || *p1004.TieneOferta || p1004.Oferta != nil {
		t.Fatalf("fila 1004 inesperada: %+v", p1004)
	}

	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("la consulta no debe escribir, hizo: %v", escrituras)
	}
}

func TestListarOfertasUsaFiltrosPorLote(t *testing.T) {
	crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")

	if _, err := nuevoServicioOferta("ORDENADOR_DEL_GASTO").Listar(context.Background(), 35); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	esperadas := map[string]string{
		rutaInvitaciones: "MstSolicitudCotizacionId.Id:35,Activo:true",
		rutaOfertas:      "RelSolicitudCotizacionProveedorId.Id__in:1|2|3,Activo:true",
		rutaVersiones:    "MstCotizacionId.Id__in:1|2,Activo:true",
		rutaItemsVersion: "MaestroId.Id__in:2|3,Activo:true",
		rutaItemsSol:     "MstSolicitudCotizacionId.Id:35,RegistroActual:true,Activo:true",
		rutaDocumentos:   "CotizacionId.Id__in:1|2,Activo:true",
	}
	for ruta, query := range esperadas {
		consultas := crud.Consultas(ruta)
		if len(consultas) != 1 {
			t.Fatalf("%s: se esperaba 1 llamada, hubo %d", ruta, len(consultas))
		}
		if got := consultas[0].Get("query"); got != query {
			t.Errorf("%s: query = %q, se esperaba %q", ruta, got, query)
		}
	}
}

func TestListarOfertasNumeroFijoDeLecturas(t *testing.T) {
	for _, c := range []struct {
		invitados, lotes int
	}{{1, 1}, {20, 1}, {120, 3}} {
		t.Run(fmt.Sprintf("%d invitados", c.invitados), func(t *testing.T) {
			crud := nuevoCRUDRutasFalso()
			crud.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10"))
			var invitaciones, ofertas, versiones []string
			for i := 1; i <= c.invitados; i++ {
				invitaciones = append(invitaciones, invitacion(i, 35, 1000+i))
				ofertas = append(ofertas, oferta(i, i))
				versiones = append(versiones, versionOferta(i, i, "2026-12-08T10:30:00-05:00", true))
			}
			crud.Responder(rutaInvitaciones, http.StatusOK, lista(invitaciones...))
			// Cada lote del filtro __in recibe solo sus registros.
			crud.Secuencia(rutaOfertas, porLotes(ofertas)...)
			crud.Secuencia(rutaVersiones, porLotes(versiones)...)
			crud.Responder(rutaItemsVersion, http.StatusOK, lista())
			crud.Responder(rutaItemsSol, http.StatusOK, lista())
			crud.Responder(rutaDocumentos, http.StatusOK, lista())
			nuevoCRUDRutas(t, crud)

			listado, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if *listado.Conteos.ConOferta != c.invitados {
				t.Fatalf("ConOferta = %d, se esperaba %d", *listado.Conteos.ConOferta, c.invitados)
			}
			for _, ruta := range []string{rutaOfertas, rutaVersiones, rutaItemsVersion, rutaDocumentos} {
				if v := crud.Visitas(ruta); v != c.lotes {
					t.Errorf("%s: %d llamadas, se esperaban %d", ruta, v, c.lotes)
				}
			}
			for _, ruta := range []string{rutaCabecera, rutaInvitaciones, rutaItemsSol} {
				if v := crud.Visitas(ruta); v != 1 {
					t.Errorf("%s: %d llamadas, se esperaba 1", ruta, v)
				}
			}
		})
	}
}

func TestListarOfertasAntesDelCierre(t *testing.T) {
	for _, c := range []struct{ nombre, cierre string }{
		{"cierre futuro", "2027-01-31"},
		{"cierre hoy", "2026-12-15"},
		{"sin fecha de cierre", ""},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnviada], c.cierre)

			listado, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if listado.OfertasVisibles || listado.Conteos.Invitados != 3 ||
				listado.Conteos.ConOferta != nil || listado.Conteos.SinOferta != nil {
				t.Fatalf("listado inesperado: %+v", listado)
			}
			for _, fila := range listado.Invitaciones {
				if fila.TieneOferta != nil || fila.Oferta != nil {
					t.Fatalf("la fila %d revela la oferta antes del cierre: %+v", fila.ProveedorId, fila)
				}
			}
			for _, ruta := range []string{rutaOfertas, rutaVersiones, rutaItemsVersion, rutaItemsSol, rutaDocumentos} {
				if v := crud.Visitas(ruta); v != 0 {
					t.Errorf("antes del cierre no se debe consultar %s (%d llamadas)", ruta, v)
				}
			}
		})
	}
}

func TestListarOfertasEstadosVisibles(t *testing.T) {
	for _, c := range []struct {
		nombre string
		estado int
		cierre string
	}{
		{"publicada con cierre vencido", idsEstadoPrueba[EstadoEnviada], "2026-12-14"},
		{"en evaluación", idsEstadoPrueba[EstadoEnEvaluacion], ""},
		{"desierta", idsEstadoPrueba[EstadoDesierta], "2026-12-10"},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			crudSolicitudConOfertas(t, c.estado, c.cierre)
			listado, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if !listado.OfertasVisibles || *listado.Conteos.ConOferta != 2 {
				t.Fatalf("listado inesperado: %+v", listado)
			}
		})
	}
}

// TestListarOfertasCadaEstadoDeLaMaquina clasifica todos los estados de la
// tabla de transiciones. Un estado nuevo sin clasificar hace fallar la prueba.
func TestListarOfertasCadaEstadoDeLaMaquina(t *testing.T) {
	const (
		siempre   = "visibles"           // la recepción ya cerró
		alCierre  = "visibles al cierre" // recepción abierta: depende de la fecha
		prohibido = "403"                // la solicitud nunca recibió ofertas
	)
	esperado := map[string]string{
		EstadoBorrador:                  prohibido,
		EstadoCancelada:                 prohibido,
		EstadoEnviada:                   alCierre,
		EstadoEnviadaModificada:         alCierre,
		EstadoModificandoSolicitud:      alCierre,
		EstadoEnRevisionOrdenador:       alCierre,
		EstadoModificacionRechazada:     alCierre,
		EstadoEnEvaluacion:              siempre,
		EstadoAprobacionOrdenador:       siempre,
		EstadoAdjudicada:                siempre,
		EstadoObservacionesAdjudicacion: siempre,
		EstadoAdjudicacionConfirmada:    siempre,
		EstadoDesierta:                  siempre,
	}
	codigos := codigosEstadoSolicitud()
	if len(codigos) != len(esperado) {
		t.Fatalf("la tabla tiene %d estados y la prueba clasifica %d: %v", len(codigos), len(esperado), codigos)
	}
	for _, codigo := range codigos {
		clase, ok := esperado[codigo]
		if !ok {
			t.Fatalf("estado %q sin clasificar para la consulta de ofertas", codigo)
		}
		for _, cierre := range []struct {
			nombre, fecha string
			vencido       bool
		}{{"cierre vencido", "2026-12-10", true}, {"antes del cierre", "2027-01-31", false}} {
			t.Run(codigo+"/"+cierre.nombre, func(t *testing.T) {
				crudSolicitudConOfertas(t, idsEstadoPrueba[codigo], cierre.fecha)
				listado, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
				if clase == prohibido {
					if estadoHTTP(err) != http.StatusForbidden {
						t.Fatalf("se esperaba 403, llegó %v", err)
					}
					return
				}
				if err != nil {
					t.Fatalf("error inesperado: %v", err)
				}
				visibles := clase == siempre || cierre.vencido
				if listado.OfertasVisibles != visibles {
					t.Fatalf("OfertasVisibles = %v, se esperaba %v", listado.OfertasVisibles, visibles)
				}
			})
		}
	}
}

func TestListarOfertasEstadoNoPermitido(t *testing.T) {
	for _, c := range []struct {
		nombre string
		estado int
	}{
		{"borrador", idsEstadoPrueba[EstadoBorrador]},
		{"cancelada", idsEstadoPrueba[EstadoCancelada]},
		{"estado fuera de la tabla", 2},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			crud := crudSolicitudConOfertas(t, c.estado, "2026-12-10")
			_, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
			if estadoHTTP(err) != http.StatusForbidden {
				t.Fatalf("se esperaba 403, llegó %v", err)
			}
			if v := crud.Visitas(rutaInvitaciones); v != 0 {
				t.Fatalf("no se deben consultar las invitaciones (%d llamadas)", v)
			}
		})
	}
}

func TestListarOfertasSinInvitaciones(t *testing.T) {
	for _, c := range []struct {
		nombre string
		estado int
		cuerpo string
	}{
		{"lista vacía", http.StatusOK, lista()},
		{"404 del CRUD", http.StatusNotFound, `{"Success":false,"Status":"404","Data":null}`},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			crud := nuevoCRUDRutasFalso()
			crud.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10"))
			crud.Responder(rutaInvitaciones, c.estado, c.cuerpo)
			nuevoCRUDRutas(t, crud)

			listado, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if listado.Invitaciones == nil || len(listado.Invitaciones) != 0 || listado.Conteos.Invitados != 0 ||
				*listado.Conteos.ConOferta != 0 || *listado.Conteos.SinOferta != 0 {
				t.Fatalf("listado inesperado: %+v", listado)
			}
			if v := crud.Visitas(rutaOfertas); v != 0 {
				t.Fatalf("sin invitaciones no se consultan ofertas (%d llamadas)", v)
			}
		})
	}
}

func TestListarOfertasOfertaSinVersionesNoCuenta(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder(rutaCabecera, http.StatusOK, cabeceraOferta(idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10"))
	crud.Responder(rutaInvitaciones, http.StatusOK, lista(invitacion(1, 35, 1001)))
	crud.Responder(rutaOfertas, http.StatusOK, lista(oferta(1, 1)))
	crud.Responder(rutaVersiones, http.StatusOK, lista())
	nuevoCRUDRutas(t, crud)

	listado, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	fila := listado.Invitaciones[0]
	if *fila.TieneOferta || fila.Oferta != nil || *listado.Conteos.SinOferta != 1 {
		t.Fatalf("una oferta sin versiones no es una oferta enviada: %+v", listado)
	}
}

func TestListarOfertasAcceso(t *testing.T) {
	t.Run("identificador inválido", func(t *testing.T) {
		crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
		_, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 0)
		if estadoHTTP(err) != http.StatusBadRequest || crud.Visitas(rutaCabecera) != 0 {
			t.Fatalf("se esperaba 400 sin consultar el CRUD, llegó %v", err)
		}
	})
	t.Run("sin sesión", func(t *testing.T) {
		crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
		servicio := nuevoServicioOferta()
		servicio.sesion = sesionFalsa{err: errorSolicitud(http.StatusUnauthorized, msgSesionInvalida, nil)}
		_, err := servicio.Listar(context.Background(), 35)
		if estadoHTTP(err) != http.StatusUnauthorized || crud.Visitas(rutaCabecera) != 0 {
			t.Fatalf("se esperaba 401 sin consultar el CRUD, llegó %v", err)
		}
	})
	t.Run("rol no autorizado", func(t *testing.T) {
		crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
		_, err := nuevoServicioOferta("PROVEEDOR").Listar(context.Background(), 35)
		if estadoHTTP(err) != http.StatusForbidden || crud.Visitas(rutaInvitaciones) != 0 {
			t.Fatalf("se esperaba 403 sin consultar invitaciones, llegó %v", err)
		}
	})
	t.Run("solicitud inexistente", func(t *testing.T) {
		crud := nuevoCRUDRutasFalso()
		crud.Responder(rutaCabecera, http.StatusOK, lista())
		nuevoCRUDRutas(t, crud)
		_, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
		if estadoHTTP(err) != http.StatusNotFound || crud.Visitas(rutaInvitaciones) != 0 {
			t.Fatalf("se esperaba 404, llegó %v", err)
		}
	})
	t.Run("la solicitud se valida antes que el rol", func(t *testing.T) {
		crud := nuevoCRUDRutasFalso()
		crud.Responder(rutaCabecera, http.StatusNotFound, `{"Success":false,"Status":"404","Data":null}`)
		nuevoCRUDRutas(t, crud)
		_, err := nuevoServicioOferta("PROVEEDOR").Listar(context.Background(), 35)
		if estadoHTTP(err) != http.StatusNotFound {
			t.Fatalf("se esperaba 404, llegó %v", err)
		}
	})
}

func TestListarOfertasFallaDelCRUD(t *testing.T) {
	for _, ruta := range []string{rutaCabecera, rutaInvitaciones, rutaOfertas, rutaVersiones, rutaItemsVersion, rutaItemsSol, rutaDocumentos} {
		for _, falla := range []struct {
			nombre string
			estado int
			cuerpo string
		}{
			{"500", http.StatusInternalServerError, `{"Success":false}`},
			{"cuerpo inválido", http.StatusOK, `{"Data":"no es una lista"}`},
		} {
			t.Run(ruta+" "+falla.nombre, func(t *testing.T) {
				crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
				crud.Responder(ruta, falla.estado, falla.cuerpo)
				_, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Listar(context.Background(), 35)
				if estadoHTTP(err) != http.StatusBadGateway {
					t.Fatalf("se esperaba 502, llegó %v", err)
				}
			})
		}
	}
}

func TestCierreVencido(t *testing.T) {
	fecha := func(s string) *string { return &s }
	for _, c := range []struct {
		cierre *string
		ahora  time.Time
		espera bool
	}{
		{nil, ahoraPrueba, false},
		{fecha("2026-12-15"), ahoraPrueba, false},
		{fecha("2026-12-15"), time.Date(2026, 12, 15, 23, 59, 59, 0, zonaColombia), false},
		{fecha("2026-12-15"), time.Date(2026, 12, 16, 0, 0, 0, 0, zonaColombia), true},
		{fecha("2026-12-14"), ahoraPrueba, true},
		{fecha("2026-12-14T00:00:00Z"), ahoraPrueba, true},
		{fecha("no es fecha"), ahoraPrueba, false},
	} {
		if got := cierreVencido(c.cierre, c.ahora); got != c.espera {
			cierre := "<nil>"
			if c.cierre != nil {
				cierre = *c.cierre
			}
			t.Errorf("cierreVencido(%s, %s) = %v, se esperaba %v", cierre, c.ahora, got, c.espera)
		}
	}
}

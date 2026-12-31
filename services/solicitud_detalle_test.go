package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

type parametrosPorIdFalso struct {
	mu       sync.Mutex
	valores  map[int]string
	llamadas map[int]int
}

func (f *parametrosPorIdFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := 0
	_, _ = fmt.Sscanf(r.URL.Path, "/v1/parametro/%d", &id)
	f.mu.Lock()
	if f.llamadas == nil {
		f.llamadas = map[int]int{}
	}
	f.llamadas[id]++
	cuerpo, ok := f.valores[id]
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"Success":false,"Status":"404","Data":null}`)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, cuerpo)
}

func nuevoParametrosPorId(t *testing.T, valores map[int]string) *parametrosPorIdFalso {
	t.Helper()
	falso := &parametrosPorIdFalso{valores: valores}
	srv := httptest.NewServer(falso)
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String("ParametrosHost")
	if err := beego.AppConfig.Set("ParametrosHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar ParametrosHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("ParametrosHost", anterior) })
	return falso
}

func parametroRespuesta(id int, nombre, codigo, tipo string) string {
	return parametroRespuestaConActivo(id, nombre, codigo, tipo, true)
}

func parametroRespuestaConActivo(id int, nombre, codigo, tipo string, activo bool) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Message":"Request successful","Data":{"Id":%d,"Nombre":%q,"CodigoAbreviacion":%q,"Activo":%t,"TipoParametroId":{"CodigoAbreviacion":%q}}}`,
		id, nombre, codigo, activo, tipo)
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func nuevoTercerosFalso(t *testing.T, nombres map[int]string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var id int
		_, _ = fmt.Sscanf(r.URL.Path, "/v1/tercero/%d", &id)
		nombre, ok := nombres[id]
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"Success":false,"Status":404,"Data":null}`)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"Id":`+itoa(id)+`,"NombreCompleto":"`+nombre+`","Activo":true}`)
	}))
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String("TercerosCrudHost")
	if err := beego.AppConfig.Set("TercerosCrudHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar TercerosCrudHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("TercerosCrudHost", anterior) })
}

func versionDetalleJSON() string {
	return `{"Success":true,"Status":"200","Message":"Request successful","Data":[{
		"Id":20,
		"MstSolicitudCotizacionId":{"Id":10,"Activo":true},
		"NumeroSolicitud":"SOL-2026-0015",
		"Vigencia":2026,
		"Consecutivo":15,
		"EstadoId":8195,
		"UnidadEjecutoraId":8454,
		"TipoBienServicioId":8213,
		"Titulo":"Equipos de red",
		"FechaApertura":"2026-03-02",
		"FechaCierre":"2026-03-23",
		"Objetivo":"Objetivo persistido",
		"Requisitos":"Requisitos persistidos",
		"Observaciones":"Observaciones persistidas",
		"OrdenadorGastoId":292829,
		"DependenciaSolicitanteId":10,
		"DependenciaDestinoId":20,
		"JustificacionSeleccion":"Justificación persistida",
		"MedioPagoId":8301,
		"PlanAccion":"Plan de acción persistido",
		"ResponsableTerceroId":100,
		"MetodoSeleccionId":8302,
		"NumeroNecesidad":412,
		"TipoContratoId":8303,
		"CriterioSeleccion":"Criterio persistido",
		"PlazoEjecucion":"45 días",
		"RegistroActual":true,
		"Activo":true,
		"FechaCreacion":"2026-12-01 10:00:00",
		"UsuarioCreacionId":100,
		"FechaModificacion":"2026-12-02 11:00:00",
		"UsuarioModificacionId":200
	}],"Total":1}`
}

func prepararCRUDDetalle(t *testing.T) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion", http.StatusOK, versionDetalleJSON())
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{"Id":1,"DetalleId":{"Id":501},"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/501", http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":501,"DetSolicitudCotizacionId":7,"Nombre":"Monitor 27 IPS","Descripcion":"Panel UHD","TipoBienServicioId":8213,"UnidadMedidaId":8216,"Cantidad":12.5,"RegistroActual":true,"TipoRegistro":"REGISTRO_MANUAL","Activo":true}}`)
	crud.Responder("GET /v1/forma_pago/", http.StatusOK, `{"Success":true,"Status":"200","Data":[{"Id":1,"TipoFormaPagoId":8304,"Condicion":"Entrega parcial","PorcentajePago":50,"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/solicitud_cotizacion_actividad_economica", http.StatusOK, `{"Success":true,"Status":"200","Data":[{"Id":1,"ActividadEconomicaId":8401,"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/solicitud_cotizacion_nucleo_basico", http.StatusOK, `{"Success":true,"Status":"200","Data":[{"Id":1,"NucleoBasicoId":8402,"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/documento_requerido", http.StatusOK, `{"Success":true,"Status":"200","Data":[{"Id":1,"SolicitudCotizacionId":{"Id":10},"TipoDocumentoId":8501,"Descripcion":"RUT actualizado","Obligatorio":true,"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/rel_mst_solicitud_cotizacion_documento", http.StatusOK, `{"Success":true,"Status":"200","Data":[{"Id":1,"DocumentoId":{"Id":21},"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/documento/21", http.StatusOK, `{"Success":true,"Status":"200","Data":{"Id":21,"TipoDocumentoId":8501,"Nombre":"Anexo técnico.pdf","Enlace":"uuid-21","Activo":true,"FechaCreacion":"2026-12-03 09:00:00","UsuarioCreacionId":100}}`)
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion_estado_hist", http.StatusOK, `{"Success":true,"Status":"200","Data":[{"Id":1,"EstadoHistId":8194,"ResponsableTerceroId":100,"Justificacion":"Registro inicial","HistMstSolicitudCotizacionId":{"Id":20},"Activo":true,"FechaCreacion":"2026-12-01 10:00:00","UsuarioCreacionId":100},{"Id":2,"EstadoHistId":8195,"ResponsableTerceroId":292829,"Justificacion":"Publicación","HistMstSolicitudCotizacionId":{"Id":20},"Activo":true,"FechaCreacion":"2026-12-02 11:00:00","UsuarioCreacionId":100}],"Total":2}`)
	nuevoCRUDRutas(t, crud)
	return crud
}

func nuevoServicioDetallePrueba(t *testing.T) *SolicitudService {
	t.Helper()
	parametros := map[int]string{
		8194: parametroRespuesta(8194, "Borrador", "BORRADOR_COT", "EST_SOL_COT"),
		8195: parametroRespuesta(8195, "Enviada a proveedores", "ENVIADA_PROV_COT", "EST_SOL_COT"),
		8196: parametroRespuestaConActivo(8196, "Abierta", "ABIERTA", "EST_SOL_COT", false),
		8213: parametroRespuesta(8213, "Bien", "BIEN", "TIP_NEC_COT"),
		8216: parametroRespuesta(8216, "Unidad", "UND", "UND_MED_COT"),
		8454: parametroRespuesta(8454, "Rectoría", "RECTORIA", "UND_EJEC_COT"),
		8301: parametroRespuesta(8301, "Transferencia", "TRANS", "MPA"),
		8302: parametroRespuesta(8302, "Convocatoria", "CONV", "TIP_FOR_PAG_COT"),
		8303: parametroRespuesta(8303, "Suministro", "SUM", "TIP_FOR_PAG_COT"),
		8304: parametroRespuesta(8304, "Parcial", "PARCIAL", "TIP_FOR_PAG_COT"),
		8401: parametroRespuesta(8401, "Desarrollo de software", "6201", "CIIU"),
		8402: parametroRespuesta(8402, "Ingeniería de sistemas", "SISTEMAS", "SNIES"),
		8501: parametroRespuesta(8501, "RUT", "RUT", "TIPO_DOC"),
		200:  parametroRespuesta(200, "Usuario modificador", "UM", "OTRO"),
	}
	nuevoParametrosPorId(t, parametros)
	nuevoTercerosFalso(t, map[int]string{
		100:    "Ana Creadora",
		200:    "Luis Modificador",
		292829: "Ordenador de Prueba",
	})
	return NewSolicitudService(
		SolicitudConfig{
			TipoParametroEstadoSolicitud: "EST_SOL_COT",
			CodigoEstadoBorrador:         "BORRADOR_COT",
		},
		NewParametroResolver(),
	)
}

func TestObtenerDetalleCompletoYSinEscrituras(t *testing.T) {
	crud := prepararCRUDDetalle(t)
	servicio := nuevoServicioDetallePrueba(t)
	tercero := 100

	resultado, err := servicio.Obtener(context.Background(), 20, &tercero)
	if err != nil {
		t.Fatalf("Obtener detalle devolvió error: %v", err)
	}
	if len(crud.Escrituras()) != 0 {
		t.Fatalf("la consulta no debe escribir: %v", crud.Escrituras())
	}
	detalle := resultado.Data.Detalle
	if detalle == nil {
		t.Fatal("Data.Detalle es nil")
	}
	if detalle.Id != 20 || detalle.SolicitudId != 10 || detalle.VersionId != 20 {
		t.Fatalf("identificadores inesperados: %+v", detalle)
	}
	if detalle.Estado != "ENVIADA_PROV_COT" || detalle.EstadoNombre != "Enviada a proveedores" {
		t.Fatalf("estado = %q/%q", detalle.Estado, detalle.EstadoNombre)
	}
	if detalle.Tipo != "BIEN" || detalle.TipoNombre != "Bien" {
		t.Fatalf("tipo = %q/%q", detalle.Tipo, detalle.TipoNombre)
	}
	if detalle.UnidadEjecutoraNombre != "Rectoría" {
		t.Fatalf("unidad = %q", detalle.UnidadEjecutoraNombre)
	}
	if detalle.ResponsableTerceroNombre != "Ana Creadora" ||
		detalle.OrdenadorGastoNombre != "Ordenador de Prueba" {
		t.Fatalf("terceros = %q / %q", detalle.ResponsableTerceroNombre, detalle.OrdenadorGastoNombre)
	}
	if len(detalle.Items) != 1 || detalle.Items[0].Tipo != "BIEN" ||
		detalle.Items[0].UnidadMedidaNombre != "Unidad" {
		t.Fatalf("items = %+v", detalle.Items)
	}
	if len(detalle.FormasPago) != 1 || detalle.FormasPago[0].TipoFormaPagoNombre != "Parcial" ||
		detalle.FormasPago[0].PorcentajePago != 50 {
		t.Fatalf("formas de pago = %+v", detalle.FormasPago)
	}
	if len(detalle.ActividadesEconomicas) != 1 || detalle.ActividadesEconomicas[0].Codigo != "6201" {
		t.Fatalf("actividades = %+v", detalle.ActividadesEconomicas)
	}
	if len(detalle.NucleosBasicos) != 1 || detalle.NucleosBasicos[0].Nombre != "Ingeniería de sistemas" {
		t.Fatalf("nucleos = %+v", detalle.NucleosBasicos)
	}
	if len(detalle.DocumentosRequeridos) != 1 || detalle.DocumentosRequeridos[0].TipoDocumentoNombre != "RUT" {
		t.Fatalf("documentos requeridos = %+v", detalle.DocumentosRequeridos)
	}
	if len(detalle.Documentos) != 1 || detalle.Documentos[0].Nombre == nil ||
		*detalle.Documentos[0].Nombre != "Anexo técnico.pdf" {
		t.Fatalf("referencias documentales = %+v", detalle.Documentos)
	}
	if len(detalle.Historial) != 2 || detalle.Historial[1].EstadoHistNombre != "Enviada a proveedores" ||
		detalle.Historial[1].ResponsableTerceroNombre != "Ordenador de Prueba" {
		t.Fatalf("historial = %+v", detalle.Historial)
	}
}

func TestObtenerDetalleEtiquetaEstadoHistoricoInactivo(t *testing.T) {
	crud := prepararCRUDDetalle(t)
	version := strings.Replace(versionDetalleJSON(), `"EstadoId":8195`, `"EstadoId":8196`, 1)
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion", http.StatusOK, version)
	servicio := nuevoServicioDetallePrueba(t)

	resultado, err := servicio.Obtener(context.Background(), 20, nil)
	if err != nil {
		t.Fatalf("Obtener devolvió error: %v", err)
	}
	detalle := resultado.Data.Detalle
	if detalle == nil || detalle.Estado != "ABIERTA" || detalle.EstadoNombre != "Abierta" {
		t.Fatalf("detalle = %+v", detalle)
	}
	if len(crud.Escrituras()) != 0 {
		t.Fatalf("una consulta histórica no debe escribir: %v", crud.Escrituras())
	}
}

func TestObtenerDetalleListasVaciasNoSonNil(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion", http.StatusOK, versionDetalleJSON())
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
	for _, ruta := range []string{
		"/v1/rel_hist_mst_det_solicitud_cotizacion",
		"/v1/forma_pago",
		"/v1/solicitud_cotizacion_actividad_economica",
		"/v1/solicitud_cotizacion_nucleo_basico",
		"/v1/documento_requerido",
		"/v1/rel_mst_solicitud_cotizacion_documento",
		"/v1/hist_mst_solicitud_cotizacion_estado_hist",
	} {
		crud.Responder("GET "+ruta, http.StatusOK, `{"Success":true,"Status":"200","Data":[],"Total":0}`)
	}
	nuevoCRUDRutas(t, crud)
	servicio := nuevoServicioDetallePrueba(t)

	resultado, err := servicio.Obtener(context.Background(), 20, nil)
	if err != nil {
		t.Fatalf("Obtener detalle vacío devolvió error: %v", err)
	}
	detalle := resultado.Data.Detalle
	if detalle.Items == nil || detalle.FormasPago == nil || detalle.ActividadesEconomicas == nil ||
		detalle.NucleosBasicos == nil || detalle.DocumentosRequeridos == nil ||
		detalle.Documentos == nil || detalle.Historial == nil {
		t.Fatalf("las listas vacías deben ser [] y no nil: %+v", detalle)
	}
	if len(crud.Escrituras()) != 0 {
		t.Fatalf("la consulta no debe escribir: %v", crud.Escrituras())
	}
}

func TestObtenerDetalleVisibilidad(t *testing.T) {
	prepararCRUDDetalle(t)
	servicio := nuevoServicioDetallePrueba(t)

	for _, tercero := range []int{100, 292829} {
		terceroID := tercero
		if _, err := servicio.Obtener(context.Background(), 20, &terceroID); err != nil {
			t.Fatalf("tercero %d debería tener acceso: %v", tercero, err)
		}
	}
	ajeno := 999
	_, err := servicio.Obtener(context.Background(), 20, &ajeno)
	comprobarStatus(t, err, http.StatusForbidden)

	invalido := 0
	_, err = servicio.Obtener(context.Background(), 20, &invalido)
	comprobarStatus(t, err, http.StatusBadRequest)
}

func TestObtenerDetalleErrorCRUDRelacion(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion", http.StatusOK, versionDetalleJSON())
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
	crud.Responder("GET /v1/forma_pago/", http.StatusInternalServerError, `{"Success":false,"Status":"500","Data":null}`)
	nuevoCRUDRutas(t, crud)
	servicio := nuevoServicioDetallePrueba(t)

	_, err := servicio.Obtener(context.Background(), 20, nil)
	// La primera relación que se consulta es la de ítems; si responde 500 el
	// detalle falla con 502. El simulado no tiene la ruta de relación.
	comprobarStatus(t, err, http.StatusBadGateway)
}

func TestResolverPorIdCacheaYPropagaErrores(t *testing.T) {
	falso := nuevoParametrosPorId(t, map[int]string{
		8194: parametroRespuesta(8194, "Borrador", "BORRADOR_COT", "EST_SOL_COT"),
	})
	resolvedor := NewParametroResolver()
	for i := 0; i < 2; i++ {
		p, err := resolvedor.ResolverPorId(context.Background(), 8194)
		if err != nil || p.Nombre != "Borrador" || p.CodigoAbreviacion != "BORRADOR_COT" {
			t.Fatalf("llamada %d: p=%+v err=%v", i+1, p, err)
		}
	}
	if falso.llamadas[8194] != 1 {
		t.Fatalf("llamadas = %d, se esperaba 1 por caché", falso.llamadas[8194])
	}
	if _, err := resolvedor.ResolverPorId(context.Background(), 9999); err == nil {
		t.Fatal("se esperaba errParametroNoEncontrado")
	}
}

func TestResolverPorIdHistoricoPermiteInactivo(t *testing.T) {
	nuevoParametrosPorId(t, map[int]string{
		8196: parametroRespuestaConActivo(8196, "Abierta", "ABIERTA", "EST_SOL_COT", false),
	})
	resolvedor := NewParametroResolver()
	if _, err := resolvedor.ResolverPorId(context.Background(), 8196); !errors.Is(err, errParametroNoEncontrado) {
		t.Fatalf("ResolverPorId debía rechazar el inactivo: %v", err)
	}
	p, err := resolvedor.ResolverPorIdHistorico(context.Background(), 8196)
	if err != nil || p.CodigoAbreviacion != "ABIERTA" || p.Nombre != "Abierta" {
		t.Fatalf("ResolverPorIdHistorico = %+v, err=%v", p, err)
	}
}

// asegura que las respuestas de error del detalle no terminen escribiendo en el CRUD.
func TestObtenerDetalleInactivaNoEscribe(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion", http.StatusOK, `{"Success":true,"Status":"200","Data":[{}],"Total":0}`)
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion", http.StatusOK,
		strings.Replace(versionDetalleJSON(), `"Activo":true,`+"\n", `"Activo":false,`+"\n", 1))
	nuevoCRUDRutas(t, crud)
	servicio := nuevoServicioDetallePrueba(t)

	_, err := servicio.Obtener(context.Background(), 20, nil)
	comprobarStatus(t, err, http.StatusNotFound)
	if len(crud.Escrituras()) != 0 {
		t.Fatalf("no debía escribir: %v", crud.Escrituras())
	}
}

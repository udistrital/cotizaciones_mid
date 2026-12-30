package services

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

type parametrosValidacionFalso struct {
	codigos map[int]string
}

func (p *parametrosValidacionFalso) ResolverPorCodigo(context.Context, string, string) (int, error) {
	return 0, errParametroNoEncontrado
}

func (p *parametrosValidacionFalso) ResolverPorCodigoEnArea(context.Context, string, string, string) (int, error) {
	return 0, errParametroNoEncontrado
}

func (p *parametrosValidacionFalso) ResolverPorId(_ context.Context, id int) (ParametroResumen, error) {
	codigo, ok := p.codigos[id]
	if !ok {
		return ParametroResumen{}, errParametroNoEncontrado
	}
	return ParametroResumen{Id: id, CodigoAbreviacion: codigo}, nil
}

func histCompletoValidacion(tipoID int) string {
	return `{"Success":true,"Status":"200","Data":{
		"Id":7,"MstSolicitudCotizacionId":{"Id":10},"EstadoId":1,"Activo":true,"RegistroActual":true,
		"Vigencia":2026,"UnidadEjecutoraId":8454,"NumeroNecesidad":412,"Titulo":"Equipos de cómputo",
		"OrdenadorGastoId":292829,"DependenciaSolicitanteId":1,"DependenciaDestinoId":2,
		"FechaApertura":"2026-12-01","FechaCierre":"2026-12-31","CriterioSeleccion":"Menor precio",
		"MedioPagoId":8473,"TipoContratoId":8211,"TipoBienServicioId":` +
		itoa(tipoID) + `}}`
}

func prepararCrudValidacion(t *testing.T, tipoID int) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/7", http.StatusOK, histCompletoValidacion(tipoID))
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":9001,"MaestroId":{"Id":7},"DetalleId":{"Id":501},"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/501", http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":501,"Activo":true}}`)
	crud.Responder("GET /v1/forma_pago/", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":20,"TipoFormaPagoId":8211,"Condicion":"Contra entrega","PorcentajePago":100,"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/solicitud_cotizacion_actividad_economica", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":30,"ActividadEconomicaId":6201,"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/solicitud_cotizacion_nucleo_basico", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":40,"NucleoBasicoId":8321,"Activo":true}],"Total":1}`)
	nuevoCRUDRutas(t, crud)
	return crud
}

func TestValidarEnvioCompletoYSinSniesCuandoEsBien(t *testing.T) {
	prepararCrudValidacion(t, 8214) // SERVICIO
	servicio := NewValidacionEnvioService(&parametrosValidacionFalso{
		codigos: map[int]string{8214: "SERVICIO"},
	})
	faltantes, err := servicio.ValidarEnvio(context.Background(), 10, 7)
	if err != nil {
		t.Fatalf("ValidarEnvio devolvió error: %v", err)
	}
	if len(faltantes) != 0 {
		t.Fatalf("faltantes inesperados: %+v", faltantes)
	}

	// BIEN no exige SNIES aunque no exista ningún núcleo persistido.
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/7", http.StatusOK, histCompletoValidacion(8213))
	crud.Responder("GET /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":9001,"DetalleId":{"Id":501},"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/hist_det_solicitud_cotizacion/501", http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":501,"Activo":true}}`)
	crud.Responder("GET /v1/forma_pago/", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":20,"Condicion":"Contra entrega","PorcentajePago":100,"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/solicitud_cotizacion_actividad_economica", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[{"Id":30,"ActividadEconomicaId":6201,"Activo":true}],"Total":1}`)
	crud.Responder("GET /v1/solicitud_cotizacion_nucleo_basico", http.StatusOK,
		`{"Success":true,"Status":"200","Data":[],"Total":0}`)
	nuevoCRUDRutas(t, crud)

	servicioBien := NewValidacionEnvioService(&parametrosValidacionFalso{
		codigos: map[int]string{8213: "BIEN"},
	})
	faltantes, err = servicioBien.ValidarEnvio(context.Background(), 10, 7)
	if err != nil {
		t.Fatalf("ValidarEnvio (bien) devolvió error: %v", err)
	}
	if len(faltantes) != 0 {
		t.Fatalf("un bien no debe exigir SNIES: %+v", faltantes)
	}
}

func TestValidarEnvioDetectaFaltantes(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion/7", http.StatusOK,
		`{"Success":true,"Status":"200","Data":{"Id":7,"MstSolicitudCotizacionId":{"Id":10},"EstadoId":1,"Activo":true,"RegistroActual":true,"TipoBienServicioId":8214}}`)
	nuevoCRUDRutas(t, crud)

	servicio := NewValidacionEnvioService(&parametrosValidacionFalso{
		codigos: map[int]string{8214: "SERVICIO"},
	})
	faltantes, err := servicio.ValidarEnvio(context.Background(), 10, 7)
	if err != nil {
		t.Fatalf("ValidarEnvio devolvió error: %v", err)
	}
	campos := map[string]bool{}
	for _, faltante := range faltantes {
		campos[faltante.Campo] = true
	}
	for _, esperado := range []string{
		"Vigencia", "Titulo", "Items", "TipoContratoId", "MedioPagoId",
		"FormasPago", "ActividadesEconomicas", "NucleosBasicos",
	} {
		if !campos[esperado] {
			t.Errorf("se esperaba faltante de %s; recibidos: %+v", esperado, faltantes)
		}
	}
}

type validadorEnvioFalso struct {
	faltantes []FaltanteEnvio
	err       error
	llamadas  int
}

func (v *validadorEnvioFalso) ValidarEnvio(context.Context, int, int) ([]FaltanteEnvio, error) {
	v.llamadas++
	return v.faltantes, v.err
}

func TestEnviarRechazaSolicitudIncompletaAntesDeCambiarEstado(t *testing.T) {
	crud := &crudEstadoFalso{estado: idsEstadoPrueba[EstadoBorrador]}
	nuevoCRUDEstadoFalso(t, crud)
	validador := &validadorEnvioFalso{
		faltantes: []FaltanteEnvio{{Paso: 4, Campo: "FormasPago", Mensaje: "Registre al menos una forma de pago."}},
	}
	servicio := NewEstadoSolicitudService(
		EstadoSolicitudConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT", Roles: rolesPrueba},
		&parametrosEstadoFalso{},
		sesionFalsa{sesion: Sesion{TerceroId: 9001, Roles: []string{"JEFE_DEPENDENCIA"}}},
		validador,
	)
	_, err := servicio.CambiarEstado(context.Background(), 9428, models.CambioEstadoEntrada{
		Accion:         AccionEnviar,
		EstadoActualId: idsEstadoPrueba[EstadoBorrador],
	})
	if statusDe(t, err) != http.StatusConflict {
		t.Fatalf("se esperaba 409; err=%v", err)
	}
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) ||
		!strings.Contains(solicitudErr.Message, "incompleta") {
		t.Fatalf("mensaje inesperado: %v", err)
	}
	if validador.llamadas != 1 {
		t.Fatalf("validador llamado %d veces; se esperaba 1", validador.llamadas)
	}
	if len(crud.puts) != 0 || len(crud.posts) != 0 {
		t.Fatalf("no debía escribir estado/historial: puts=%v posts=%v", crud.puts, crud.posts)
	}
}

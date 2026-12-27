package services

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/udistrital/cotizaciones_mid/models"
)

type parametrosEstadoFalso struct {
	llamadasPorCodigo     int
	llamadasPorCodigoArea int
}

func (p *parametrosEstadoFalso) ResolverPorCodigo(
	_ context.Context,
	_, _ string,
) (int, error) {
	p.llamadasPorCodigo++
	return 0, errors.New("no se esperaba consultar Parámetros")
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

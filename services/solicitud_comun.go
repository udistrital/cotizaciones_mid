package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// aErrorSolicitud convierte los errores de las consultas compartidas con
// documentos requeridos (solicitud y versión vigente) a SolicitudError.
func aErrorSolicitud(err error) error {
	var doc *DocumentoRequeridoError
	if errors.As(err, &doc) {
		return errorSolicitud(doc.StatusCode, doc.Message, doc.Cause)
	}
	return err
}

// resolverEstadosSolicitud obtiene de Parámetros el Id de cada estado de la
// tabla de transiciones, por código. ParametroResolver guarda los resultados
// en caché.
func resolverEstadosSolicitud(ctx context.Context, parametros ResolvedorParametros, tipo string) (map[string]int, error) {
	return resolverCodigosEstado(ctx, parametros, tipo, codigosEstadoSolicitud())
}

// resolverCodigosEstado obtiene de Parámetros el Id de cada código del tipo
// indicado.
func resolverCodigosEstado(ctx context.Context, parametros ResolvedorParametros, tipo string, codigos []string) (map[string]int, error) {
	estados := map[string]int{}
	for _, codigo := range codigos {
		id, err := parametros.ResolverPorCodigo(ctx, tipo, codigo)
		if err != nil {
			return nil, errorParametroEstado(tipo, codigo, err)
		}
		estados[codigo] = id
	}
	return estados, nil
}

// errorParametroEstado traduce un fallo de Parámetros: token rechazado
// (401/403), estado inexistente (500, configuración) o fallo de la consulta
// (502).
func errorParametroEstado(tipo, codigo string, err error) error {
	if errors.Is(err, errParametroNoEncontrado) {
		return errorSolicitud(http.StatusInternalServerError, msgSolicitudNoConfigurada,
			fmt.Errorf("no existe en Parámetros el estado %s del tipo %s", codigo, tipo))
	}
	var consulta *errorConsultaParametro
	if errors.As(err, &consulta) {
		switch consulta.status {
		case http.StatusUnauthorized:
			return errorSolicitud(http.StatusUnauthorized, msgAutenticacionRequerida, err)
		case http.StatusForbidden:
			return errorSolicitud(http.StatusForbidden, msgSinPermisoParametros, err)
		}
		return errorSolicitud(http.StatusBadGateway, msgConsultarEstado, err)
	}
	return errorSolicitud(http.StatusInternalServerError, msgSolicitudNoConfigurada, err)
}

// codigoDeEstado busca el código que corresponde al Id del estado.
func codigoDeEstado(estados map[string]int, id int) (string, bool) {
	for codigo, estadoID := range estados {
		if estadoID == id {
			return codigo, true
		}
	}
	return "", false
}

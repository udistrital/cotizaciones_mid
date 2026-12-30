package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

const (
	endpointSolicitudCotizacion = "mst_solicitud_cotizacion"
	endpointCabeceraSolicitud   = "hist_mst_solicitud_cotizacion"

	msgSolicitudSinVersion    = "La solicitud de cotización no tiene una versión vigente"
	msgSolicitudVariasVersion = "La solicitud de cotización tiene más de una versión vigente"
)

type solicitudCRUD struct {
	Id     int  `json:"Id"`
	Activo bool `json:"Activo"`
}

type cabeceraSolicitudCRUD struct {
	Id       int `json:"Id"`
	EstadoId int `json:"EstadoId"`
}

// SolicitudEditabilidadConfig identifica el tipo de parámetro y el estado
// requerido para permitir cambios sobre una solicitud.
type SolicitudEditabilidadConfig struct {
	TipoParametroEstadoSolicitud string
	CodigoEstadoEditable         string
}

// ResolvedorEstadoSolicitud obtiene el Id del estado editable por su código.
type ResolvedorEstadoSolicitud interface {
	ResolverPorCodigo(ctx context.Context, tipo, codigo string) (int, error)
}

type codigoErrorEditabilidad uint8

const (
	errorEditabilidadIDInvalido codigoErrorEditabilidad = iota + 1
	errorEditabilidadSolicitudNoExiste
	errorEditabilidadConsultarSolicitud
	errorEditabilidadSinVersion
	errorEditabilidadVariasVersiones
	errorEditabilidadEstadoNoEditable
	errorEditabilidadConfiguracion
	errorEditabilidadAutenticacion
	errorEditabilidadPermiso
	errorEditabilidadConsultarEstado
)

type errorSolicitudEditable struct {
	Codigo     codigoErrorEditabilidad
	StatusCode int
	Cause      error
}

func (e *errorSolicitudEditable) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "la solicitud no cumple las condiciones de editabilidad"
}

func (e *errorSolicitudEditable) Unwrap() error { return e.Cause }

func nuevoErrorEditabilidad(codigo codigoErrorEditabilidad, status int, causa error) error {
	return &errorSolicitudEditable{Codigo: codigo, StatusCode: status, Cause: causa}
}

// validarSolicitudEditable valida el maestro activo, la versión vigente única
// y el estado editable antes de una operación que escriba sobre la solicitud.
func validarSolicitudEditable(
	ctx context.Context,
	solicitudID int,
	config SolicitudEditabilidadConfig,
	parametros ResolvedorEstadoSolicitud,
) error {
	return validarSolicitudEditableConConsultaCabecera(
		ctx, solicitudID, config, parametros, consultarCabeceraVigenteCompartida)
}

func validarSolicitudEditableConConsultaCabecera(
	ctx context.Context,
	solicitudID int,
	config SolicitudEditabilidadConfig,
	parametros ResolvedorEstadoSolicitud,
	consultarCabecera func(context.Context, int) (cabeceraSolicitudCRUD, error),
) error {
	if solicitudID <= 0 {
		return nuevoErrorEditabilidad(errorEditabilidadIDInvalido, http.StatusBadRequest, nil)
	}
	if err := validarConfiguracionEditabilidad(config, parametros); err != nil {
		return err
	}
	if err := consultarSolicitudActiva(ctx, solicitudID); err != nil {
		return err
	}
	return validarVersionSolicitudEditableConConsultaCabecera(
		ctx, solicitudID, config, parametros, consultarCabecera)
}

// validarVersionSolicitudEditable permite validar la versión después de que
// otro flujo ya comprobó el maestro, evitando repetir esa consulta.
func validarVersionSolicitudEditable(
	ctx context.Context,
	solicitudID int,
	config SolicitudEditabilidadConfig,
	parametros ResolvedorEstadoSolicitud,
) error {
	return validarVersionSolicitudEditableConConsultaCabecera(
		ctx, solicitudID, config, parametros, consultarCabeceraVigenteCompartida)
}

func validarVersionSolicitudEditableConConsultaCabecera(
	ctx context.Context,
	solicitudID int,
	config SolicitudEditabilidadConfig,
	parametros ResolvedorEstadoSolicitud,
	consultarCabecera func(context.Context, int) (cabeceraSolicitudCRUD, error),
) error {
	if solicitudID <= 0 {
		return nuevoErrorEditabilidad(errorEditabilidadIDInvalido, http.StatusBadRequest, nil)
	}
	if err := validarConfiguracionEditabilidad(config, parametros); err != nil {
		return err
	}

	cabecera, err := consultarCabecera(ctx, solicitudID)
	if err != nil {
		return err
	}
	estadoEditableID, err := parametros.ResolverPorCodigo(
		ctx, config.TipoParametroEstadoSolicitud, config.CodigoEstadoEditable)
	if err != nil {
		if errors.Is(err, errParametroNoEncontrado) {
			return nuevoErrorEditabilidad(errorEditabilidadConfiguracion, http.StatusInternalServerError,
				fmt.Errorf("no existe en Parámetros el estado %s del tipo %s",
					config.CodigoEstadoEditable, config.TipoParametroEstadoSolicitud))
		}
		var consulta *errorConsultaParametro
		if errors.As(err, &consulta) {
			switch consulta.status {
			case http.StatusUnauthorized:
				return nuevoErrorEditabilidad(errorEditabilidadAutenticacion, http.StatusUnauthorized, err)
			case http.StatusForbidden:
				return nuevoErrorEditabilidad(errorEditabilidadPermiso, http.StatusForbidden, err)
			default:
				return nuevoErrorEditabilidad(errorEditabilidadConsultarEstado, http.StatusBadGateway, err)
			}
		}
		return nuevoErrorEditabilidad(errorEditabilidadConfiguracion, http.StatusInternalServerError, err)
	}
	if estadoEditableID <= 0 {
		return nuevoErrorEditabilidad(errorEditabilidadConfiguracion, http.StatusInternalServerError,
			fmt.Errorf("Parámetros devolvió un Id no positivo para el estado %s", config.CodigoEstadoEditable))
	}
	if cabecera.EstadoId <= 0 || cabecera.EstadoId != estadoEditableID {
		return nuevoErrorEditabilidad(errorEditabilidadEstadoNoEditable, http.StatusConflict,
			fmt.Errorf("la versión vigente tiene EstadoId=%d; se esperaba %d",
				cabecera.EstadoId, estadoEditableID))
	}
	return nil
}

func validarConfiguracionEditabilidad(
	config SolicitudEditabilidadConfig,
	parametros ResolvedorEstadoSolicitud,
) error {
	if parametros == nil ||
		config.TipoParametroEstadoSolicitud == "" ||
		config.CodigoEstadoEditable == "" {
		return nuevoErrorEditabilidad(errorEditabilidadConfiguracion, http.StatusInternalServerError,
			fmt.Errorf("estado editable no configurado (tipo=%q, código=%q)",
				config.TipoParametroEstadoSolicitud, config.CodigoEstadoEditable))
	}
	return nil
}

func consultarSolicitudActiva(ctx context.Context, solicitudID int) error {
	var respuesta struct {
		Data *solicitudCRUD `json:"Data"`
	}
	endpoint := fmt.Sprintf("%s/%d", endpointSolicitudCotizacion, solicitudID)
	ok, status, err := GetOneCotizaciones(ctx, endpoint, &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return nuevoErrorEditabilidad(errorEditabilidadSolicitudNoExiste, http.StatusNotFound, err)
		}
		return nuevoErrorEditabilidad(errorEditabilidadConsultarSolicitud, http.StatusBadGateway, err)
	}
	if respuesta.Data == nil || respuesta.Data.Id != solicitudID || !respuesta.Data.Activo {
		return nuevoErrorEditabilidad(errorEditabilidadSolicitudNoExiste, http.StatusNotFound, nil)
	}
	return nil
}

func consultarCabeceraVigenteCompartida(
	ctx context.Context,
	solicitudID int,
) (cabeceraSolicitudCRUD, error) {
	filtros := url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,RegistroActual:true,Activo:true", solicitudID)},
		"fields": {"Id,EstadoId"},
		"limit":  {"2"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointCabeceraSolicitud, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return cabeceraSolicitudCRUD{}, nuevoErrorEditabilidad(
				errorEditabilidadSinVersion, http.StatusConflict, err)
		}
		return cabeceraSolicitudCRUD{}, nuevoErrorEditabilidad(
			errorEditabilidadConsultarSolicitud, http.StatusBadGateway, err)
	}
	lista, err := decodeAPIListWithTotal[cabeceraSolicitudCRUD](raw)
	if err != nil {
		return cabeceraSolicitudCRUD{}, nuevoErrorEditabilidad(
			errorEditabilidadConsultarSolicitud, http.StatusBadGateway, err)
	}
	switch {
	case lista.Total == 0 || len(lista.Data) == 0:
		return cabeceraSolicitudCRUD{}, nuevoErrorEditabilidad(
			errorEditabilidadSinVersion, http.StatusConflict, nil)
	case lista.Total > 1 || len(lista.Data) > 1:
		return cabeceraSolicitudCRUD{}, nuevoErrorEditabilidad(
			errorEditabilidadVariasVersiones, http.StatusConflict,
			fmt.Errorf("la solicitud %d tiene %d versiones vigentes", solicitudID, lista.Total))
	}
	return lista.Data[0], nil
}

func consultarCabeceraVigente(
	ctx context.Context,
	solicitudID int,
) (cabeceraSolicitudCRUD, error) {
	cabecera, err := consultarCabeceraVigenteCompartida(ctx, solicitudID)
	if err != nil {
		return cabeceraSolicitudCRUD{}, adaptarErrorEditabilidadDocumentoRequerido(err)
	}
	return cabecera, nil
}

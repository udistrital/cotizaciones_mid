package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	endpointActividadEconomica = "solicitud_cotizacion_actividad_economica"
	tipoParametroCIIU          = "CIIU"
)

type ActividadEconomicaError struct {
	StatusCode int
	Message    string
	Cause      error
}

func (e *ActividadEconomicaError) Error() string {
	return e.Message
}

func (e *ActividadEconomicaError) Unwrap() error {
	return e.Cause
}

func errorActividad(status int, message string, cause error) *ActividadEconomicaError {
	return &ActividadEconomicaError{
		StatusCode: status,
		Message:    message,
		Cause:      cause,
	}
}

type actividadEconomicaCRUD struct {
	Id                     int `json:"Id"`
	ActividadEconomicaId   int `json:"ActividadEconomicaId"`
	MstSolicitudCotizacion *struct {
		Id int `json:"Id"`
	} `json:"MstSolicitudCotizacionId"`
	Activo bool `json:"Activo"`
}

type parametroActividadCRUD struct {
	Id              int  `json:"Id"`
	Activo          bool `json:"Activo"`
	TipoParametroId *struct {
		CodigoAbreviacion string `json:"CodigoAbreviacion"`
	} `json:"TipoParametroId"`
}

type ActividadEconomicaService struct {
	documentos *DocumentoRequeridoService
}

func NewActividadEconomicaService(
	config DocumentoRequeridoConfig,
	parametros ResolvedorParametros,
) *ActividadEconomicaService {
	return &ActividadEconomicaService{
		documentos: NewDocumentoRequeridoService(config, parametros),
	}
}

func (s *ActividadEconomicaService) Registrar(
	ctx context.Context,
	solicitudID int,
	entrada models.ActividadEconomicaEntrada,
) (models.ActividadEconomica, error) {
	if solicitudID <= 0 || entrada.ActividadEconomicaId <= 0 {
		return models.ActividadEconomica{}, errorActividad(
			http.StatusBadRequest,
			"Los identificadores de solicitud y actividad económica deben ser positivos",
			nil,
		)
	}

	if err := s.documentos.verificarSolicitudEditable(ctx, solicitudID); err != nil {
		return models.ActividadEconomica{}, err
	}

	var parametro struct {
		Data *parametroActividadCRUD `json:"Data"`
	}
	ok, status, err := GetOneParametros(
		ctx,
		fmt.Sprintf("parametro/%d", entrada.ActividadEconomicaId),
		&parametro,
	)
	if !ok {
		if status == http.StatusNotFound {
			return models.ActividadEconomica{}, errorActividad(
				http.StatusBadRequest, "La actividad económica no existe", err,
			)
		}
		return models.ActividadEconomica{}, errorActividad(
			http.StatusBadGateway, "No fue posible validar la actividad económica", err,
		)
	}
	if parametro.Data == nil ||
		parametro.Data.Id != entrada.ActividadEconomicaId ||
		!parametro.Data.Activo ||
		parametro.Data.TipoParametroId == nil ||
		parametro.Data.TipoParametroId.CodigoAbreviacion != tipoParametroCIIU {
		return models.ActividadEconomica{}, errorActividad(
			http.StatusBadRequest, "La actividad económica debe ser un parámetro CIIU activo",
			nil,
		)
	}

	existentes, err := s.ListarActivos(ctx, solicitudID)
	if err != nil {
		return models.ActividadEconomica{}, err
	}
	for _, actividad := range existentes {
		if actividad.ActividadEconomicaId == entrada.ActividadEconomicaId {
			return models.ActividadEconomica{}, errorActividad(
				http.StatusConflict, "La actividad económica ya está asociada a la solicitud",
				nil,
			)
		}
	}

	payload := map[string]any{
		"ActividadEconomicaId": entrada.ActividadEconomicaId,
		"MstSolicitudCotizacionId": map[string]any{
			"Id": solicitudID,
		},
		"Activo": true,
	}

	var respuesta struct {
		Data actividadEconomicaCRUD `json:"Data"`
	}
	ok, _, err = PostCotizaciones(
		ctx, endpointActividadEconomica, payload, &respuesta,
	)
	if !ok {
		return models.ActividadEconomica{}, errorActividad(
			http.StatusBadGateway, "No fue posible registrar la actividad económica", err,
		)
	}
	if respuesta.Data.Id <= 0 ||
		respuesta.Data.ActividadEconomicaId != entrada.ActividadEconomicaId ||
		respuesta.Data.MstSolicitudCotizacion == nil ||
		respuesta.Data.MstSolicitudCotizacion.Id != solicitudID ||
		!respuesta.Data.Activo {
		return models.ActividadEconomica{}, errorActividad(
			http.StatusBadGateway, "El CRUD no confirmó correctamente el registro de la actividad económica", nil,
		)
	}

	return convertirActividadEconomica(respuesta.Data, solicitudID), nil
}

func (s *ActividadEconomicaService) ListarActivos(
	ctx context.Context,
	solicitudID int,
) ([]models.ActividadEconomica, error) {
	if solicitudID <= 0 {
		return nil, errorActividad(
			http.StatusBadRequest, "El identificador de la solicitud debe ser positivo", nil,
		)
	}
	if err := verificarSolicitudActiva(ctx, solicitudID); err != nil {
		return nil, err
	}

	filtros := url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	}

	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(
		ctx, endpointActividadEconomica, filtros, &raw,
	)
	if !ok {
		if status == http.StatusNotFound {
			return []models.ActividadEconomica{}, nil
		}
		return nil, errorActividad(
			http.StatusBadGateway, "No fue posible consultar las actividades económicas", err,
		)
	}

	registros, err := decodeAPIList[actividadEconomicaCRUD](raw)
	if err != nil {
		return nil, errorActividad(
			http.StatusBadGateway, "La respuesta de actividades económicas no es válida", err,
		)
	}

	resultado := make([]models.ActividadEconomica, 0, len(registros))
	for _, registro := range registros {
		if !registro.Activo ||
			registro.MstSolicitudCotizacion == nil ||
			registro.MstSolicitudCotizacion.Id != solicitudID {
			continue
		}
		resultado = append(resultado, convertirActividadEconomica(registro, solicitudID))
	}
	return resultado, nil
}

func convertirActividadEconomica(
	registro actividadEconomicaCRUD,
	solicitudID int,
) models.ActividadEconomica {
	return models.ActividadEconomica{
		Id:                    registro.Id,
		SolicitudCotizacionId: solicitudID,
		ActividadEconomicaId:  registro.ActividadEconomicaId,
		Activo:                registro.Activo,
	}
}

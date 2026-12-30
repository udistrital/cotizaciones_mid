package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/udistrital/cotizaciones_mid/models"
)

const areaTipoSNIES = "SNIES"

// NucleoBasicoError describe un fallo del dominio de núcleos básicos SNIES.
type NucleoBasicoError struct {
	StatusCode int
	Message    string
	Cause      error
}

func (e *NucleoBasicoError) Error() string { return e.Message }

func (e *NucleoBasicoError) Unwrap() error { return e.Cause }

func errorNucleoBasico(status int, message string, cause error) *NucleoBasicoError {
	return &NucleoBasicoError{StatusCode: status, Message: message, Cause: cause}
}

type nucleoBasicoCRUD struct {
	Id                     int `json:"Id"`
	NucleoBasicoId         int `json:"NucleoBasicoId"`
	MstSolicitudCotizacion *struct {
		Id int `json:"Id"`
	} `json:"MstSolicitudCotizacionId"`
	Activo bool `json:"Activo"`
}

type parametroNucleoCRUD struct {
	Id              int  `json:"Id"`
	Activo          bool `json:"Activo"`
	TipoParametroId *struct {
		CodigoAbreviacion string `json:"CodigoAbreviacion"`
		AreaTipoId        *struct {
			CodigoAbreviacion string `json:"CodigoAbreviacion"`
		} `json:"AreaTipoId"`
	} `json:"TipoParametroId"`
}

// NucleoBasicoService registra, consulta y retira los núcleos básicos de
// conocimiento SNIES asociados a una solicitud de cotización.
type NucleoBasicoService struct {
	documentos *DocumentoRequeridoService
}

// NewNucleoBasicoService crea el servicio de núcleos básicos SNIES.
func NewNucleoBasicoService(
	config DocumentoRequeridoConfig,
	parametros ResolvedorParametros,
) *NucleoBasicoService {
	return &NucleoBasicoService{
		documentos: NewDocumentoRequeridoService(config, parametros),
	}
}

// Registrar asocia un núcleo básico SNIES activo a la solicitud indicada.
func (s *NucleoBasicoService) Registrar(
	ctx context.Context,
	solicitudID int,
	entrada models.NucleoBasicoEntrada,
) (models.NucleoBasico, error) {
	if solicitudID <= 0 || entrada.NucleoBasicoId <= 0 {
		return models.NucleoBasico{}, errorNucleoBasico(
			http.StatusBadRequest,
			"Los identificadores de solicitud y núcleo básico deben ser positivos",
			nil,
		)
	}

	if err := s.documentos.verificarSolicitudEditable(ctx, solicitudID); err != nil {
		return models.NucleoBasico{}, err
	}

	data, status, err := obtenerParametroConTipo(ctx, entrada.NucleoBasicoId)
	if err != nil {
		if status == http.StatusNotFound {
			return models.NucleoBasico{}, errorNucleoBasico(
				http.StatusBadRequest, "El núcleo básico de conocimiento no existe", err,
			)
		}
		return models.NucleoBasico{}, errorNucleoBasico(
			http.StatusBadGateway, "No fue posible validar el núcleo básico de conocimiento", err,
		)
	}
	if data == nil ||
		data.Id != entrada.NucleoBasicoId ||
		!data.Activo ||
		data.TipoParametroId == nil ||
		data.TipoParametroId.AreaTipoId == nil ||
		!strings.EqualFold(strings.TrimSpace(data.TipoParametroId.AreaTipoId.CodigoAbreviacion), areaTipoSNIES) {
		return models.NucleoBasico{}, errorNucleoBasico(
			http.StatusBadRequest,
			"El núcleo básico de conocimiento debe ser un parámetro SNIES activo",
			nil,
		)
	}

	existentes, err := s.ListarActivos(ctx, solicitudID)
	if err != nil {
		return models.NucleoBasico{}, err
	}
	for _, nucleo := range existentes {
		if nucleo.NucleoBasicoId == entrada.NucleoBasicoId {
			return models.NucleoBasico{}, errorNucleoBasico(
				http.StatusConflict, "El núcleo básico de conocimiento ya está asociado a la solicitud",
				nil,
			)
		}
	}

	payload := map[string]any{
		"NucleoBasicoId": entrada.NucleoBasicoId,
		"MstSolicitudCotizacionId": map[string]any{
			"Id": solicitudID,
		},
		"Activo": true,
	}

	var respuesta struct {
		Data nucleoBasicoCRUD `json:"Data"`
	}
	ok, _, err := PostCotizaciones(
		ctx, endpointNucleoBasico, payload, &respuesta,
	)
	if !ok {
		return models.NucleoBasico{}, errorNucleoBasico(
			http.StatusBadGateway, "No fue posible registrar el núcleo básico de conocimiento", err,
		)
	}
	if respuesta.Data.Id <= 0 ||
		respuesta.Data.NucleoBasicoId != entrada.NucleoBasicoId ||
		respuesta.Data.MstSolicitudCotizacion == nil ||
		respuesta.Data.MstSolicitudCotizacion.Id != solicitudID ||
		!respuesta.Data.Activo {
		return models.NucleoBasico{}, errorNucleoBasico(
			http.StatusBadGateway,
			"El CRUD no confirmó correctamente el registro del núcleo básico de conocimiento",
			nil,
		)
	}

	return convertirNucleoBasico(respuesta.Data, solicitudID), nil
}

// ListarActivos devuelve los núcleos básicos SNIES activos de la solicitud.
func (s *NucleoBasicoService) ListarActivos(
	ctx context.Context,
	solicitudID int,
) ([]models.NucleoBasico, error) {
	if solicitudID <= 0 {
		return nil, errorNucleoBasico(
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
	ok, status, err := GetAllCotizaciones(ctx, endpointNucleoBasico, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return []models.NucleoBasico{}, nil
		}
		return nil, errorNucleoBasico(
			http.StatusBadGateway, "No fue posible consultar los núcleos básicos de conocimiento", err,
		)
	}

	registros, err := decodeAPIList[nucleoBasicoCRUD](raw)
	if err != nil {
		return nil, errorNucleoBasico(
			http.StatusBadGateway, "La respuesta de núcleos básicos de conocimiento no es válida", err,
		)
	}

	resultado := make([]models.NucleoBasico, 0, len(registros))
	for _, registro := range registros {
		if !registro.Activo ||
			registro.MstSolicitudCotizacion == nil ||
			registro.MstSolicitudCotizacion.Id != solicitudID {
			continue
		}
		resultado = append(resultado, convertirNucleoBasico(registro, solicitudID))
	}
	return resultado, nil
}

// Eliminar retira (eliminación lógica) un núcleo básico activo de la
// solicitud. Devuelve el registro inactivado. Un registro inexistente, ya
// eliminado o de otra solicitud se responde como inexistente (404).
func (s *NucleoBasicoService) Eliminar(
	ctx context.Context,
	solicitudID, nucleoID int,
) (models.NucleoBasico, error) {
	if solicitudID <= 0 || nucleoID <= 0 {
		return models.NucleoBasico{}, errorNucleoBasico(
			http.StatusBadRequest,
			"Los identificadores de solicitud y núcleo básico deben ser positivos",
			nil,
		)
	}
	if err := s.documentos.verificarSolicitudEditable(ctx, solicitudID); err != nil {
		return models.NucleoBasico{}, err
	}

	activo, err := consultarNucleoActivo(ctx, solicitudID, nucleoID)
	if err != nil {
		return models.NucleoBasico{}, err
	}

	var respuesta struct {
		Data nucleoBasicoCRUD `json:"Data"`
	}
	ok, status, err := DeleteCotizaciones(
		ctx, fmt.Sprintf("%s/%d", endpointNucleoBasico, nucleoID), &respuesta,
	)
	if !ok {
		if status == http.StatusNotFound {
			return models.NucleoBasico{}, errorNucleoBasico(
				http.StatusNotFound, "El núcleo básico de conocimiento no existe", err,
			)
		}
		return models.NucleoBasico{}, errorNucleoBasico(
			http.StatusBadGateway, "No fue posible retirar el núcleo básico de conocimiento", err,
		)
	}
	if respuesta.Data.Id != nucleoID || respuesta.Data.Activo ||
		respuesta.Data.NucleoBasicoId != activo.NucleoBasicoId {
		return models.NucleoBasico{}, errorNucleoBasico(
			http.StatusBadGateway,
			"El CRUD no confirmó la eliminación del núcleo básico de conocimiento",
			nil,
		)
	}
	return convertirNucleoBasico(respuesta.Data, solicitudID), nil
}

func consultarNucleoActivo(
	ctx context.Context,
	solicitudID, nucleoID int,
) (nucleoBasicoCRUD, error) {
	var respuesta struct {
		Data *nucleoBasicoCRUD `json:"Data"`
	}
	ok, status, err := GetOneCotizaciones(
		ctx, fmt.Sprintf("%s/%d", endpointNucleoBasico, nucleoID), &respuesta,
	)
	if !ok {
		if status == http.StatusNotFound {
			return nucleoBasicoCRUD{}, errorNucleoBasico(
				http.StatusNotFound, "El núcleo básico de conocimiento no existe", err,
			)
		}
		return nucleoBasicoCRUD{}, errorNucleoBasico(
			http.StatusBadGateway, "No fue posible consultar el núcleo básico de conocimiento", err,
		)
	}
	data := respuesta.Data
	if data == nil ||
		data.Id != nucleoID ||
		!data.Activo ||
		data.MstSolicitudCotizacion == nil ||
		data.MstSolicitudCotizacion.Id != solicitudID {
		return nucleoBasicoCRUD{}, errorNucleoBasico(
			http.StatusNotFound, "El núcleo básico de conocimiento no existe", nil,
		)
	}
	return *data, nil
}

func convertirNucleoBasico(
	registro nucleoBasicoCRUD,
	solicitudID int,
) models.NucleoBasico {
	return models.NucleoBasico{
		Id:                    registro.Id,
		SolicitudCotizacionId: solicitudID,
		NucleoBasicoId:        registro.NucleoBasicoId,
		Activo:                registro.Activo,
	}
}

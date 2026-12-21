package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"

	"github.com/udistrital/cotizaciones_mid/models"
)

const endpointActividadEconomicaProveedor = "actividad_economica_proveedor"

type BusquedaProveedoresService struct {
	actividades *ActividadEconomicaService
}

func NewBusquedaProveedoresService(
	actividades *ActividadEconomicaService,
) *BusquedaProveedoresService {
	return &BusquedaProveedoresService{actividades: actividades}
}

type actividadProveedorCRUD struct {
	ActividadEconomicaId int             `json:"ActividadEconomicaId"`
	Activo               bool            `json:"Activo"`
	ProveedorId          json.RawMessage `json:"ProveedorId"`
}

type proveedorBusquedaCRUD struct {
	Id        int             `json:"Id"`
	Activo    bool            `json:"Activo"`
	TerceroId json.RawMessage `json:"TerceroId"`
}

type terceroBusquedaCRUD struct {
	Id             int    `json:"Id"`
	NombreCompleto string `json:"NombreCompleto"`
}

type identificacionTerceroCRUD struct {
	Tercero struct {
		Id int `json:"Id"`
	} `json:"Tercero"`
	Identificacion struct {
		Numero          string `json:"Numero"`
		TipoDocumentoId struct {
			CodigoAbreviacion string `json:"CodigoAbreviacion"`
		} `json:"TipoDocumentoId"`
	} `json:"Identificacion"`
}

func (s *BusquedaProveedoresService) Buscar(
	ctx context.Context,
	solicitudID int,
) ([]models.ProveedorCoincidente, error) {
	if solicitudID <= 0 {
		return nil, errorActividad(
			http.StatusBadRequest,
			"El identificador de la solicitud debe ser positivo",
			nil,
		)
	}

	actividades, err := s.actividades.ListarActivos(ctx, solicitudID)
	if err != nil {
		return nil, err
	}
	if len(actividades) == 0 {
		return []models.ProveedorCoincidente{}, nil
	}

	actividadesPorProveedor := make(map[int]map[int]bool)

	for _, actividad := range actividades {
		filtros := url.Values{
			"query":  {fmt.Sprintf("ActividadEconomicaId:%d,Activo:true", actividad.ActividadEconomicaId)},
			"sortby": {"Id"},
			"order":  {"asc"},
			"limit":  {"0"},
		}

		var raw json.RawMessage
		ok, status, consultaErr := GetAllProveedores(
			ctx, endpointActividadEconomicaProveedor, filtros, &raw,
		)
		if !ok {
			if status == http.StatusNotFound {
				continue
			}
			return nil, errorActividad(
				http.StatusBadGateway,
				"No fue posible consultar las relaciones entre proveedores y actividades económicas",
				consultaErr,
			)
		}

		relaciones, decodeErr := decodeAPIList[actividadProveedorCRUD](raw)
		if decodeErr != nil {
			return nil, errorActividad(
				http.StatusBadGateway,
				"La respuesta de relaciones entre proveedores y actividades económicas no es válida",
				decodeErr,
			)
		}

		for _, relacion := range relaciones {
			if !relacion.Activo || relacion.ActividadEconomicaId != actividad.ActividadEconomicaId {
				continue
			}

			proveedorID, idErr := extraerIDRelacion(relacion.ProveedorId)
			if idErr != nil {
				return nil, errorActividad(
					http.StatusBadGateway,
					"La respuesta contiene una relación de proveedor inválida",
					idErr,
				)
			}
			if proveedorID <= 0 {
				continue
			}

			if actividadesPorProveedor[proveedorID] == nil {
				actividadesPorProveedor[proveedorID] = make(map[int]bool)
			}
			actividadesPorProveedor[proveedorID][actividad.ActividadEconomicaId] = true
		}
	}

	ids := make([]int, 0, len(actividadesPorProveedor))
	for proveedorID := range actividadesPorProveedor {
		ids = append(ids, proveedorID)
	}
	sort.Ints(ids)

	resultado := make([]models.ProveedorCoincidente, 0, len(ids))

	for _, proveedorID := range ids {
		proveedor, err := consultarProveedorCoincidente(ctx, proveedorID)
		if err != nil {
			return nil, err
		}
		if proveedor == nil {
			continue
		}

		coincidencias := make([]int, 0, len(actividadesPorProveedor[proveedorID]))
		for actividadID := range actividadesPorProveedor[proveedorID] {
			coincidencias = append(coincidencias, actividadID)
		}
		sort.Ints(coincidencias)

		proveedor.ActividadesEconomicas = coincidencias
		resultado = append(resultado, *proveedor)
	}

	return resultado, nil
}

func consultarProveedorCoincidente(
	ctx context.Context,
	proveedorID int,
) (*models.ProveedorCoincidente, error) {
	var rawProveedor json.RawMessage
	ok, status, err := GetOneProveedores(
		ctx, fmt.Sprintf("proveedor/%d", proveedorID), &rawProveedor,
	)
	if !ok {
		if status == http.StatusNotFound {
			return nil, nil
		}
		return nil, errorActividad(
			http.StatusBadGateway,
			"No fue posible consultar la información de un proveedor coincidente",
			err,
		)
	}

	var respuestaProveedor struct {
		Data proveedorBusquedaCRUD `json:"Data"`
	}
	if err := json.Unmarshal(rawProveedor, &respuestaProveedor); err != nil {
		return nil, errorActividad(
			http.StatusBadGateway,
			"La respuesta de información del proveedor no es válida",
			err,
		)
	}

	proveedor := respuestaProveedor.Data
	if proveedor.Id != proveedorID || !proveedor.Activo {
		return nil, nil
	}

	terceroID, err := extraerIDRelacion(proveedor.TerceroId)
	if err != nil {
		return nil, errorActividad(
			http.StatusBadGateway,
			"La referencia al tercero del proveedor no es válida",
			err,
		)
	}
	if terceroID <= 0 {
		return nil, errorActividad(
			http.StatusBadGateway,
			"El proveedor no tiene un tercero asociado válido",
			nil,
		)
	}

	var rawTercero json.RawMessage
	ok, status, err = GetOneTerceros(
		ctx, fmt.Sprintf("tercero/%d", terceroID), &rawTercero,
	)
	if !ok {
		if status == http.StatusNotFound {
			return nil, errorActividad(
				http.StatusBadGateway,
				"No se encontró el tercero asociado al proveedor",
				err,
			)
		}
		return nil, errorActividad(
			http.StatusBadGateway,
			"No fue posible consultar los datos del tercero",
			err,
		)
	}

	var respuestaTercero struct {
		Data terceroBusquedaCRUD `json:"Data"`
	}
	if err := json.Unmarshal(rawTercero, &respuestaTercero); err != nil {
		return nil, errorActividad(
			http.StatusBadGateway,
			"La respuesta de información del tercero no es válida",
			err,
		)
	}
	if respuestaTercero.Data.Id != terceroID {
		return nil, errorActividad(
			http.StatusBadGateway,
			"El CRUD no devolvió el tercero solicitado",
			nil,
		)
	}

	resultado := &models.ProveedorCoincidente{
		ProveedorId:    proveedorID,
		TerceroId:      terceroID,
		NombreCompleto: respuestaTercero.Data.NombreCompleto,
	}

	identificacion, err := consultarIdentificacionActiva(ctx, terceroID)
	if err != nil {
		return nil, err
	}
	if identificacion != nil {
		resultado.NumeroDocumento = identificacion.NumeroDocumento
		resultado.TipoDocumento = identificacion.TipoDocumento
	}

	return resultado, nil
}

type datosDocumento struct {
	NumeroDocumento string
	TipoDocumento   string
}

func consultarIdentificacionActiva(
	ctx context.Context,
	terceroID int,
) (*datosDocumento, error) {
	var respuesta identificacionTerceroCRUD

	ok, status, err := GetOneTerceros(
		ctx,
		fmt.Sprintf("tercero/identificacion/%d", terceroID),
		&respuesta,
	)
	if !ok {
		if status == http.StatusNotFound {
			return nil, nil
		}
		return nil, errorActividad(
			http.StatusBadGateway,
			"No fue posible consultar la identificación del tercero",
			err,
		)
	}

	if respuesta.Tercero.Id == 0 {
		return nil, nil
	}

	if respuesta.Tercero.Id != terceroID {
		return nil, errorActividad(
			http.StatusBadGateway,
			"El CRUD no devolvió la identificación del tercero solicitado",
			nil,
		)
	}

	if respuesta.Identificacion.Numero == "" {
		return nil, nil
	}

	return &datosDocumento{
		NumeroDocumento: respuesta.Identificacion.Numero,
		TipoDocumento:   respuesta.Identificacion.TipoDocumentoId.CodigoAbreviacion,
	}, nil
}

func extraerIDRelacion(raw json.RawMessage) (int, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}

	var id int
	if err := json.Unmarshal(raw, &id); err == nil {
		return id, nil
	}

	var referencia struct {
		Id int `json:"Id"`
	}
	if err := json.Unmarshal(raw, &referencia); err != nil {
		return 0, err
	}
	return referencia.Id, nil
}

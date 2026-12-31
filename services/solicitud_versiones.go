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
	msgVersionesConsultar       = "No fue posible consultar las versiones de la solicitud de cotización"
	msgVersionSolicitudInvalida = "El identificador de la versión de la solicitud debe ser un entero positivo"
)

// SolicitudVersionesService consulta el historial de versiones de una
// solicitud de cotización. Reutiliza la resolución y validación de visibilidad
// del servicio de solicitudes.
type SolicitudVersionesService struct {
	solicitud *SolicitudService
}

func NewSolicitudVersionesService(solicitud *SolicitudService) *SolicitudVersionesService {
	return &SolicitudVersionesService{solicitud: solicitud}
}

// Listar devuelve todas las versiones activas de la solicitud a la que
// pertenece versionID, de la más reciente a la más antigua.
func (s *SolicitudVersionesService) Listar(
	ctx context.Context,
	versionID int,
	terceroID *int,
) (models.SolicitudVersiones, error) {
	if versionID <= 0 {
		return models.SolicitudVersiones{}, errorSolicitud(http.StatusBadRequest, msgVersionSolicitudInvalida, nil)
	}
	if s.solicitud == nil {
		return models.SolicitudVersiones{}, errorSolicitud(http.StatusInternalServerError, msgServicioNoConfigurado, nil)
	}
	referencia, _, solicitudID, err := s.solicitud.cargarVersionPorID(ctx, versionID)
	if err != nil {
		return models.SolicitudVersiones{}, err
	}
	if terceroID != nil {
		if *terceroID <= 0 {
			return models.SolicitudVersiones{}, errorSolicitud(http.StatusBadRequest, msgDetalleTerceroInvalido, nil)
		}
		esCreador := referencia.UsuarioCreacionId != nil && *referencia.UsuarioCreacionId == *terceroID
		esOrdenador := referencia.OrdenadorGastoId != nil && *referencia.OrdenadorGastoId == *terceroID
		if !esCreador && !esOrdenador {
			return models.SolicitudVersiones{}, errorSolicitud(http.StatusForbidden, msgDetalleSinPermiso, nil)
		}
	}

	versiones, err := listarVersionesActivasSolicitud(ctx, solicitudID)
	if err != nil {
		return models.SolicitudVersiones{}, err
	}
	numeradas := versionesNumeradas(versiones)
	resultado := models.SolicitudVersiones{
		SolicitudId: solicitudID,
		Total:       len(numeradas),
		Versiones:   make([]models.VersionSolicitudResumen, 0, len(numeradas)),
	}
	nombresUsuarios := map[int]string{}
	for i := len(numeradas) - 1; i >= 0; i-- {
		item := numeradas[i]
		v := item.Version
		estado, estadoNombre, err := resolverParametroDetalle(ctx, s.solicitud, v.EstadoId)
		if err != nil {
			return models.SolicitudVersiones{}, err
		}
		usuarioNombre := ""
		if v.UsuarioCreacionId != nil {
			if nombre, ok := nombresUsuarios[*v.UsuarioCreacionId]; ok {
				usuarioNombre = nombre
			} else {
				usuarioNombre = resolverNombreTercero(ctx, v.UsuarioCreacionId)
				nombresUsuarios[*v.UsuarioCreacionId] = usuarioNombre
			}
		}
		var anteriorID *int
		if v.AnteriorId != nil && v.AnteriorId.Id > 0 {
			id := v.AnteriorId.Id
			anteriorID = &id
		}
		if v.RegistroActual {
			resultado.VersionActualId = v.Id
		}
		resultado.Versiones = append(resultado.Versiones, models.VersionSolicitudResumen{
			VersionId:         v.Id,
			Numero:            item.Numero,
			EstadoId:          v.EstadoId,
			Estado:            estado,
			EstadoNombre:      estadoNombre,
			Vigente:           v.RegistroActual,
			AnteriorId:        anteriorID,
			FechaCreacion:     v.FechaCreacion,
			FechaModificacion: v.FechaModificacion,
			UsuarioCreacionId: v.UsuarioCreacionId,
			UsuarioNombre:     usuarioNombre,
		})
	}
	return resultado, nil
}

// listarVersionesActivasSolicitud lee todas las versiones activas de una
// solicitud raíz. Incluye las históricas y el eventual borrador de modificación
// que aún no sea la versión vigente.
func listarVersionesActivasSolicitud(ctx context.Context, solicitudID int) ([]histSolicitud, error) {
	filtros := url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointHistSolicitud, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return []histSolicitud{}, nil
		}
		return nil, errorSolicitud(http.StatusBadGateway, msgVersionesConsultar, err)
	}
	lista, err := decodeAPIListWithTotal[histSolicitud](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgVersionesConsultar, err)
	}
	versiones := make([]histSolicitud, 0, len(lista.Data))
	for _, v := range lista.Data {
		if v.Id > 0 && v.Activo && v.MstSolicitudCotizacionId != nil &&
			v.MstSolicitudCotizacionId.Id == solicitudID {
			versiones = append(versiones, v)
		}
	}
	return versiones, nil
}

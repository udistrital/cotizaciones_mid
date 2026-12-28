package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

const endpointRelacionProveedor = "rel_solicitud_cotizacion_proveedor/"

type proveedorIdentidad struct {
	Id        int64  `json:"Id"`
	TerceroId *int64 `json:"TerceroId"`
	Activo    bool   `json:"Activo"`
}

type relacionProveedorIdentidad struct {
	Id                       int64       `json:"Id"`
	ProveedorId              int64       `json:"ProveedorId"`
	MstSolicitudCotizacionId *referencia `json:"MstSolicitudCotizacionId"`
	Activo                   bool        `json:"Activo"`
}

// ValidarRelacionProveedorAutenticado comprueba que la relación de invitación
// pertenece al proveedor asociado al tercero autenticado mediante WSO2.
func ValidarRelacionProveedorAutenticado(ctx context.Context, relacionID int64) (bool, int, error) {
	_, status, err := validarRelacionProveedorAutenticado(ctx, relacionID)
	return err == nil, status, err
}

func validarRelacionProveedorAutenticado(ctx context.Context, relacionID int64, versionID ...int64) (int64, int, error) {
	if relacionID <= 0 {
		return 0, http.StatusBadRequest, errors.New("el identificador de la relación proveedor-solicitud no es válido")
	}

	terceroID, err := ResolverIdentidadAutenticada(ctx)
	if err != nil {
		switch {
		case errors.Is(err, ErrUsuarioNoAutenticado):
			return 0, http.StatusUnauthorized, err
		case errors.Is(err, ErrIdentidadNoEncontrada):
			return 0, http.StatusForbidden, err
		case errors.Is(err, ErrIdentidadAmbigua):
			return 0, http.StatusConflict, err
		default:
			return 0, http.StatusBadGateway, fmt.Errorf("no fue posible resolver la identidad del proveedor: %w", err)
		}
	}

	filtros := url.Values{}
	filtros.Set("query", fmt.Sprintf("TerceroId:%d,Activo:true", terceroID))
	filtros.Set("limit", "2")

	var raw json.RawMessage
	ok, status, err := GetAllProveedores(ctx, "proveedor", filtros, &raw)
	if !ok {
		return 0, http.StatusBadGateway, fmt.Errorf("no fue posible consultar el proveedor autenticado: status=%d: %w", status, err)
	}

	proveedores, err := decodeAPIListWithTotal[proveedorIdentidad](raw)
	if err != nil {
		return 0, http.StatusBadGateway, fmt.Errorf("respuesta inválida del CRUD de proveedores: %w", err)
	}

	if len(proveedores.Data) == 0 {
		return 0, http.StatusForbidden, errors.New("el usuario autenticado no tiene un proveedor activo asociado")
	}
	if len(proveedores.Data) > 1 {
		return 0, http.StatusConflict, errors.New("el usuario autenticado tiene varios proveedores activos asociados")
	}

	proveedor := proveedores.Data[0]
	if proveedor.Id <= 0 || proveedor.TerceroId == nil ||
		*proveedor.TerceroId != terceroID || !proveedor.Activo {
		return 0, http.StatusForbidden, errors.New("el proveedor asociado a la identidad autenticada no es válido")
	}

	var respuesta struct {
		Data *relacionProveedorIdentidad `json:"Data"`
	}

	endpoint := fmt.Sprintf("%s%d", endpointRelacionProveedor, relacionID)
	ok, status, err = GetOneCotizaciones(ctx, endpoint, &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return 0, http.StatusNotFound, errors.New("la relación proveedor-solicitud no existe")
		}
		return 0, http.StatusBadGateway, fmt.Errorf("no fue posible consultar la relación proveedor-solicitud: status=%d: %w", status, err)
	}

	relacion := respuesta.Data
	if relacion == nil || relacion.Id != relacionID {
		return 0, http.StatusBadGateway, errors.New("el CRUD devolvió una relación proveedor-solicitud inválida")
	}
	if !relacion.Activo || relacion.ProveedorId != proveedor.Id {
		return 0, http.StatusForbidden, errors.New("el usuario autenticado no está autorizado para acceder a esta relación proveedor-solicitud")
	}

	if len(versionID) > 0 {
		if versionID[0] <= 0 {
			return 0, http.StatusBadRequest, errors.New("el identificador de la versión histórica no es válido")
		}
		if relacion.MstSolicitudCotizacionId == nil || relacion.MstSolicitudCotizacionId.Id <= 0 {
			return 0, http.StatusBadGateway, errors.New("la relación proveedor-solicitud no contiene una solicitud maestra válida")
		}

		_, version, err := leerVersionRaw(ctx, int(versionID[0]))
		if err != nil {
			var solicitudErr *SolicitudError
			if errors.As(err, &solicitudErr) {
				return 0, solicitudErr.StatusCode, err
			}
			return 0, http.StatusBadGateway, err
		}

		if version.MstSolicitudCotizacionId == nil || version.MstSolicitudCotizacionId.Id <= 0 {
			return 0, http.StatusBadGateway, errors.New("la versión histórica no contiene una solicitud maestra válida")
		}
		if version.MstSolicitudCotizacionId.Id != relacion.MstSolicitudCotizacionId.Id {
			return 0, http.StatusForbidden, errors.New("la versión histórica no pertenece a la solicitud asociada al proveedor")
		}
	}

	return terceroID, http.StatusOK, nil
}

// validarSolicitanteObservacion comprueba que el tercero autenticado sea el
// responsable de la versión histórica a la que pertenece la observación.
func validarSolicitanteObservacion(ctx context.Context, observacionID int64) (int64, ObservacionProveedor, int, error) {
	if observacionID <= 0 {
		return 0, ObservacionProveedor{}, http.StatusBadRequest,
			errors.New("el identificador de la observación no es válido")
	}

	var respuesta struct {
		Data *ObservacionProveedor `json:"Data"`
	}

	endpoint := fmt.Sprintf("%s%d", endpointObservacionProveedor, observacionID)
	ok, status, err := GetOneCotizaciones(ctx, endpoint, &respuesta)
	if !ok {
		if status == http.StatusNotFound {
			return 0, ObservacionProveedor{}, http.StatusNotFound,
				errors.New("la observación no existe")
		}
		return 0, ObservacionProveedor{}, http.StatusBadGateway,
			fmt.Errorf("no fue posible consultar la observación: %w", err)
	}

	observacion := respuesta.Data
	if observacion == nil || observacion.Id != observacionID {
		return 0, ObservacionProveedor{}, http.StatusBadGateway,
			errors.New("el CRUD devolvió una observación inválida")
	}
	if !observacion.Activo {
		return 0, ObservacionProveedor{}, http.StatusNotFound,
			errors.New("la observación no está activa")
	}
	if observacion.HistMstSolicitudCotizacionId.Id <= 0 ||
		observacion.RelSolicitudCotizacionProveedorId.Id <= 0 {
		return 0, ObservacionProveedor{}, http.StatusBadGateway,
			errors.New("la observación no tiene relaciones válidas")
	}

	terceroID, err := ResolverIdentidadAutenticada(ctx)
	if err != nil {
		switch {
		case errors.Is(err, ErrUsuarioNoAutenticado):
			return 0, ObservacionProveedor{}, http.StatusUnauthorized, err
		case errors.Is(err, ErrIdentidadNoEncontrada):
			return 0, ObservacionProveedor{}, http.StatusForbidden, err
		case errors.Is(err, ErrIdentidadAmbigua):
			return 0, ObservacionProveedor{}, http.StatusConflict, err
		default:
			return 0, ObservacionProveedor{}, http.StatusBadGateway,
				fmt.Errorf("no fue posible resolver la identidad autenticada: %w", err)
		}
	}

	_, version, err := leerVersionRaw(ctx, int(observacion.HistMstSolicitudCotizacionId.Id))
	if err != nil {
		var solicitudErr *SolicitudError
		if errors.As(err, &solicitudErr) {
			return 0, ObservacionProveedor{}, solicitudErr.StatusCode, err
		}
		return 0, ObservacionProveedor{}, http.StatusBadGateway, err
	}

	if version.ResponsableTerceroId == nil || *version.ResponsableTerceroId <= 0 {
		return terceroID, *observacion, http.StatusForbidden,
			errors.New("la versión no tiene un responsable tercero definido")
	}

	if int64(*version.ResponsableTerceroId) != terceroID {
		return terceroID, *observacion, http.StatusForbidden,
			errors.New("el usuario autenticado no es el responsable de esta versión")
	}

	return terceroID, *observacion, http.StatusOK, nil
}

// autorizarConsultaRespuestas permite consultar respuestas al responsable de
// la versión o al proveedor propietario de la invitación de la observación.
func autorizarConsultaRespuestas(ctx context.Context, observacionID int64) (bool, int, error) {
	terceroID, observacion, status, err := validarSolicitanteObservacion(ctx, observacionID)
	if err == nil {
		return true, http.StatusOK, nil
	}

	// Solo un rechazo de autorización permite intentar el perfil de proveedor.
	// Los errores de autenticación, consulta o infraestructura se conservan.
	if status != http.StatusForbidden || terceroID <= 0 {
		return false, status, err
	}

	proveedorTerceroID, proveedorStatus, proveedorErr :=
		validarRelacionProveedorAutenticado(
			ctx,
			observacion.RelSolicitudCotizacionProveedorId.Id,
			observacion.HistMstSolicitudCotizacionId.Id,
		)

	if proveedorErr != nil {
		return false, proveedorStatus, proveedorErr
	}

	if proveedorTerceroID != terceroID {
		return false, http.StatusForbidden,
			errors.New("la identidad autenticada no corresponde al propietario de la observación")
	}

	return true, http.StatusOK, nil
}

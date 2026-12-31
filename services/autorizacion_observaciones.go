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

// validarResponsableMaestroVigente comprueba que el tercero autenticado
// sea el responsable de la única versión vigente y activa del maestro.
func validarResponsableMaestroVigente(ctx context.Context, maestroID int) (int64, int, error) {
	if maestroID <= 0 {
		return 0, http.StatusBadRequest,
			errors.New("el identificador de la solicitud maestra no es válido")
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
			return 0, http.StatusBadGateway,
				fmt.Errorf("no fue posible resolver la identidad autenticada: %w", err)
		}
	}

	filtros := url.Values{}
	filtros.Set("query", fmt.Sprintf(
		"MstSolicitudCotizacionId.Id:%d,RegistroActual:true,Activo:true",
		maestroID,
	))
	filtros.Set("limit", "2")

	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointHistSolicitud, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return terceroID, http.StatusConflict,
				errors.New("la solicitud no tiene una versión vigente")
		}
		return terceroID, http.StatusBadGateway,
			fmt.Errorf("no fue posible consultar la versión vigente: %w", err)
	}

	versiones, err := decodeAPIListWithTotal[histSolicitud](raw)
	if err != nil {
		return terceroID, http.StatusBadGateway,
			fmt.Errorf("respuesta inválida al consultar la versión vigente: %w", err)
	}

	if versiones.Total == 0 || len(versiones.Data) == 0 {
		return terceroID, http.StatusConflict,
			errors.New("la solicitud no tiene una versión vigente")
	}
	if versiones.Total > 1 || len(versiones.Data) > 1 {
		return terceroID, http.StatusConflict,
			errors.New("la solicitud tiene más de una versión vigente")
	}

	version := versiones.Data[0]
	if version.Id <= 0 || !version.Activo || !version.RegistroActual ||
		version.MstSolicitudCotizacionId == nil ||
		version.MstSolicitudCotizacionId.Id != maestroID {
		return terceroID, http.StatusBadGateway,
			errors.New("el CRUD devolvió una versión vigente inválida")
	}

	if version.ResponsableTerceroId == nil || *version.ResponsableTerceroId <= 0 {
		return terceroID, http.StatusForbidden,
			errors.New("la versión vigente no tiene un responsable tercero definido")
	}

	if int64(*version.ResponsableTerceroId) != terceroID {
		return terceroID, http.StatusForbidden,
			errors.New("el usuario autenticado no es el responsable de la versión vigente")
	}

	return terceroID, http.StatusOK, nil
}

// validarResponsableVersion comprueba que el tercero autenticado sea
// el responsable de la versión histórica indicada.
func validarResponsableVersion(ctx context.Context, versionID int64) (int64, int, error) {
	if versionID <= 0 {
		return 0, http.StatusBadRequest,
			errors.New("el identificador de la versión histórica no es válido")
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
			return 0, http.StatusBadGateway,
				fmt.Errorf("no fue posible resolver la identidad autenticada: %w", err)
		}
	}

	_, version, err := leerVersionRaw(ctx, int(versionID))
	if err != nil {
		var solicitudErr *SolicitudError
		if errors.As(err, &solicitudErr) {
			return 0, solicitudErr.StatusCode, err
		}
		return 0, http.StatusBadGateway, err
	}

	if version.ResponsableTerceroId == nil || *version.ResponsableTerceroId <= 0 {
		return terceroID, http.StatusForbidden,
			errors.New("la versión no tiene un responsable tercero definido")
	}

	if int64(*version.ResponsableTerceroId) != terceroID {
		return terceroID, http.StatusForbidden,
			errors.New("el usuario autenticado no es el responsable de esta versión")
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
	if observacion.RelSolicitudCotizacionProveedorId.Id <= 0 {
		return 0, ObservacionProveedor{}, http.StatusBadGateway,
			errors.New("la observación no tiene una relación proveedor-solicitud válida")
	}

	var relacionRespuesta struct {
		Data *relacionProveedorIdentidad `json:"Data"`
	}
	endpointRelacion := fmt.Sprintf("%s%d",
		endpointRelacionProveedor,
		observacion.RelSolicitudCotizacionProveedorId.Id,
	)
	ok, status, err = GetOneCotizaciones(ctx, endpointRelacion, &relacionRespuesta)
	if !ok {
		if status == http.StatusNotFound {
			return 0, ObservacionProveedor{}, http.StatusBadGateway,
				errors.New("la relación proveedor-solicitud de la observación no existe")
		}
		return 0, ObservacionProveedor{}, http.StatusBadGateway,
			fmt.Errorf("no fue posible consultar la relación proveedor-solicitud: %w", err)
	}

	relacion := relacionRespuesta.Data
	if relacion == nil ||
		relacion.Id != observacion.RelSolicitudCotizacionProveedorId.Id ||
		!relacion.Activo ||
		relacion.MstSolicitudCotizacionId == nil ||
		relacion.MstSolicitudCotizacionId.Id <= 0 {
		return 0, ObservacionProveedor{}, http.StatusBadGateway,
			errors.New("la relación proveedor-solicitud de la observación no es válida")
	}

	terceroID, status, err := validarResponsableMaestroVigente(
		ctx,
		relacion.MstSolicitudCotizacionId.Id,
	)
	if err != nil {
		return terceroID, *observacion, status, err
	}

	return terceroID, *observacion, http.StatusOK, nil
}

// autorizarConsultaRespuestas permite consultar respuestas al solicitante
// vigente o a cualquier proveedor con una relación activa con el maestro.
func autorizarConsultaRespuestas(ctx context.Context, observacionID int64) (bool, int, error) {
	terceroID, observacion, status, err :=
		validarSolicitanteObservacion(ctx, observacionID)
	if err == nil {
		return true, http.StatusOK, nil
	}

	if status != http.StatusForbidden {
		return false, status, err
	}

	relacionID := observacion.RelSolicitudCotizacionProveedorId.Id
	if relacionID <= 0 {
		return false, http.StatusBadGateway,
			errors.New("la observación no tiene una relación proveedor-solicitud válida")
	}

	var relacionRespuesta struct {
		Data *relacionProveedorIdentidad `json:"Data"`
	}
	endpoint := fmt.Sprintf("%s%d", endpointRelacionProveedor, relacionID)
	ok, status, err := GetOneCotizaciones(ctx, endpoint, &relacionRespuesta)
	if !ok {
		return false, http.StatusBadGateway,
			fmt.Errorf("no fue posible consultar la relación de la observación: %w", err)
	}

	relacion := relacionRespuesta.Data
	if relacion == nil ||
		relacion.Id != relacionID ||
		!relacion.Activo ||
		relacion.MstSolicitudCotizacionId == nil ||
		relacion.MstSolicitudCotizacionId.Id <= 0 {
		return false, http.StatusBadGateway,
			errors.New("la relación de la observación no es válida")
	}

	if terceroID <= 0 {
		terceroID, err = ResolverIdentidadAutenticada(ctx)
		if err != nil {
			return false, http.StatusUnauthorized, err
		}
	}

	filtrosProveedor := url.Values{}
	filtrosProveedor.Set("query", fmt.Sprintf("TerceroId:%d,Activo:true", terceroID))
	filtrosProveedor.Set("limit", "2")

	var rawProveedor json.RawMessage
	ok, status, err = GetAllProveedores(ctx, "proveedor", filtrosProveedor, &rawProveedor)
	if !ok {
		return false, http.StatusBadGateway,
			fmt.Errorf("no fue posible consultar el proveedor autenticado: %w", err)
	}

	proveedores, err := decodeAPIListWithTotal[proveedorIdentidad](rawProveedor)
	if err != nil {
		return false, http.StatusBadGateway,
			fmt.Errorf("respuesta inválida del CRUD de proveedores: %w", err)
	}
	if len(proveedores.Data) == 0 {
		return false, http.StatusForbidden,
			errors.New("el usuario autenticado no tiene un proveedor activo asociado")
	}
	if len(proveedores.Data) > 1 {
		return false, http.StatusConflict,
			errors.New("el usuario autenticado tiene varios proveedores activos asociados")
	}

	proveedor := proveedores.Data[0]
	if proveedor.Id <= 0 || proveedor.TerceroId == nil ||
		*proveedor.TerceroId != terceroID || !proveedor.Activo {
		return false, http.StatusForbidden,
			errors.New("el proveedor asociado a la identidad autenticada no es válido")
	}

	filtrosRelacion := url.Values{}
	filtrosRelacion.Set("query", fmt.Sprintf(
		"MstSolicitudCotizacionId.Id:%d,ProveedorId:%d,Activo:true",
		relacion.MstSolicitudCotizacionId.Id,
		proveedor.Id,
	))
	filtrosRelacion.Set("limit", "1")

	var rawRelacion json.RawMessage
	ok, status, err = GetAllCotizaciones(
		ctx,
		endpointRelacionProveedor,
		filtrosRelacion,
		&rawRelacion,
	)
	if !ok {
		if status == http.StatusNotFound {
			return false, http.StatusForbidden,
				errors.New("el proveedor no participa en esta solicitud")
		}
		return false, http.StatusBadGateway,
			fmt.Errorf("no fue posible validar la participación del proveedor: %w", err)
	}

	relaciones, err := decodeAPIListWithTotal[relacionProveedorIdentidad](rawRelacion)
	if err != nil {
		return false, http.StatusBadGateway,
			fmt.Errorf("respuesta inválida de relaciones proveedor-solicitud: %w", err)
	}
	if len(relaciones.Data) == 0 {
		return false, http.StatusForbidden,
			errors.New("el proveedor no participa en esta solicitud")
	}

	return true, http.StatusOK, nil
}

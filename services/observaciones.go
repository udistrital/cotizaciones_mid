package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/microcosm-cc/bluemonday"
)

const endpointObservacionProveedor = "solicitud_cotizacion_observacion_proveedor/"

var politicaObservaciones = bluemonday.UGCPolicy()

type ObservacionProveedor struct {
	Id                                int64  `json:"Id,omitempty"`
	Activo                            bool   `json:"Activo"`
	VistoSolicitante                  bool   `json:"VistoSolicitante"`
	Texto                             string `json:"Texto"`
	UsuarioCreacionId                 int64  `json:"UsuarioCreacionId"`
	RelSolicitudCotizacionProveedorId struct {
		Id int64 `json:"Id"`
	} `json:"RelSolicitudCotizacionProveedorId"`
}

// listarObservacionesMaestro consulta las observaciones de todas las
// relaciones activas de proveedores asociadas al mismo maestro.
func listarObservacionesMaestro(ctx context.Context, maestroID int, target any) (bool, int, error) {
	if maestroID <= 0 {
		return false, http.StatusBadRequest,
			errors.New("el identificador de la solicitud maestra no es válido")
	}

	relaciones, err := listarRelacionesDeRaices(ctx, []int{maestroID})
	if err != nil {
		return false, http.StatusBadGateway,
			fmt.Errorf("no fue posible consultar las relaciones de proveedores: %w", err)
	}

	ids := make([]string, 0)
	for _, relacion := range relaciones[maestroID] {
		if relacion.Id > 0 && relacion.Activo {
			ids = append(ids, fmt.Sprintf("%d", relacion.Id))
		}
	}

	if len(ids) == 0 {
		if err := json.Unmarshal([]byte(`{"Data":[]}`), target); err != nil {
			return false, http.StatusInternalServerError,
				fmt.Errorf("no fue posible inicializar la respuesta vacía de observaciones: %w", err)
		}
		return true, http.StatusOK, nil
	}

	filtros := url.Values{}
	filtros.Set("query", fmt.Sprintf(
		"Activo:true,RelSolicitudCotizacionProveedorId.Id__in:%s",
		strings.Join(ids, "|"),
	))
	filtros.Set("sortby", "FechaCreacion")
	filtros.Set("order", "asc")
	filtros.Set("limit", "0")

	return GetAllCotizaciones(ctx, endpointObservacionProveedor, filtros, target)
}

// ListarObservaciones consulta el foro compartido de la solicitud maestra.
func ListarObservaciones(ctx context.Context, proveedorID, versionID int64, target any) (bool, int, error) {
	if proveedorID <= 0 || versionID <= 0 {
		return false, http.StatusBadRequest,
			errors.New("proveedor y versión histórica son obligatorios")
	}

	if _, status, err := validarRelacionProveedorAutenticado(ctx, proveedorID, versionID); err != nil {
		return false, status, err
	}

	var respuesta struct {
		Data *relacionProveedorIdentidad `json:"Data"`
	}
	endpoint := fmt.Sprintf("%s%d", endpointRelacionProveedor, proveedorID)
	ok, status, err := GetOneCotizaciones(ctx, endpoint, &respuesta)
	if !ok {
		return false, status,
			fmt.Errorf("no fue posible consultar la relación proveedor-solicitud: %w", err)
	}

	if respuesta.Data == nil ||
		respuesta.Data.Id != proveedorID ||
		!respuesta.Data.Activo ||
		respuesta.Data.MstSolicitudCotizacionId == nil ||
		respuesta.Data.MstSolicitudCotizacionId.Id <= 0 {
		return false, http.StatusBadGateway,
			errors.New("la relación no contiene una solicitud maestra válida")
	}

	return listarObservacionesMaestro(ctx, respuesta.Data.MstSolicitudCotizacionId.Id, target)
}

// ListarObservacionesResponsable consulta el foro compartido después de
// validar al responsable de la versión vigente del maestro.
func ListarObservacionesResponsable(ctx context.Context, versionID int64, target any) (bool, int, error) {
	if versionID <= 0 {
		return false, http.StatusBadRequest,
			errors.New("el identificador de la versión histórica no es válido")
	}

	_, _, maestroID, err := cargarVersionPorID(ctx, int(versionID))
	if err != nil {
		var solicitudErr *SolicitudError
		if errors.As(err, &solicitudErr) {
			return false, solicitudErr.StatusCode, err
		}
		return false, http.StatusBadGateway, err
	}

	if _, status, err := validarResponsableMaestroVigente(ctx, maestroID); err != nil {
		return false, status, err
	}

	return listarObservacionesMaestro(ctx, maestroID, target)
}

// validarPlazoObservaciones verifica el plazo utilizando la FechaCierre
// de la versión histórica y la regla horaria existente para Colombia.
func validarPlazoObservaciones(ctx context.Context, versionID int64) (int, error) {
	hist, _, _, err := cargarVersionPorID(ctx, int(versionID))
	if err != nil {
		var solicitudErr *SolicitudError
		if errors.As(err, &solicitudErr) {
			return solicitudErr.StatusCode, err
		}
		return http.StatusBadGateway, err
	}

	if hist.FechaCierre == nil || strings.TrimSpace(*hist.FechaCierre) == "" {
		return http.StatusConflict, errors.New("la versión no tiene fecha de cierre definida")
	}

	fechaCierre := strings.TrimSpace(*hist.FechaCierre)
	if _, err := time.Parse("2006-01-02", fechaCierre); err != nil {
		return http.StatusBadGateway, fmt.Errorf("fecha de cierre inválida en la versión %d: %w", versionID, err)
	}

	if fechaCierreVencida(hist.FechaCierre, time.Now()) {
		return http.StatusConflict, errors.New("el plazo para registrar observaciones ha vencido")
	}

	return http.StatusOK, nil
}

// RegistrarObservacion registra una observación atribuyéndola al tercero
// obtenido desde la identidad autenticada de WSO2.
func RegistrarObservacion(ctx context.Context, proveedorID, versionID int64, contenido string, target any) (bool, int, error) {
	if proveedorID <= 0 || versionID <= 0 {
		return false, http.StatusBadRequest, errors.New("proveedor y versión histórica son obligatorios")
	}
	contenido = politicaObservaciones.Sanitize(contenido)
	if strings.TrimSpace(contenido) == "" {
		return false, http.StatusBadRequest, errors.New("el contenido de la observación es obligatorio")
	}

	terceroID, status, err := validarRelacionProveedorAutenticado(ctx, proveedorID, versionID)
	if err != nil {
		return false, status, err
	}

	if status, err := validarPlazoObservaciones(ctx, versionID); err != nil {
		return false, status, err
	}

	payload := ObservacionProveedor{
		Activo:            true,
		VistoSolicitante:  false,
		Texto:             contenido,
		UsuarioCreacionId: terceroID,
	}
	payload.RelSolicitudCotizacionProveedorId.Id = proveedorID
	var respuesta json.RawMessage
	ok, status, err := PostCotizaciones(ctx, endpointObservacionProveedor, payload, &respuesta)
	if !ok {
		return false, status, err
	}

	if target != nil {
		if err := json.Unmarshal(respuesta, target); err != nil {
			return false, http.StatusBadGateway, fmt.Errorf("respuesta inválida al registrar observación: %w", err)
		}
	}
	return true, status, nil
}

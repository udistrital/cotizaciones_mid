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
	HistMstSolicitudCotizacionId struct {
		Id int64 `json:"Id"`
	} `json:"HistMstSolicitudCotizacionId"`
}

// ListarObservaciones consulta las observaciones activas de un proveedor
// asociadas a una versión histórica concreta.
func ListarObservaciones(ctx context.Context, proveedorID, versionID int64, target any) (bool, int, error) {
	if proveedorID <= 0 || versionID <= 0 {
		return false, http.StatusBadRequest, errors.New("proveedor y versión histórica son obligatorios")
	}

	if _, status, err := validarRelacionProveedorAutenticado(ctx, proveedorID, versionID); err != nil {
		return false, status, err
	}

	filtros := url.Values{
		"query": {
			fmt.Sprintf(
				"Activo:true,RelSolicitudCotizacionProveedorId.Id:%d,HistMstSolicitudCotizacionId.Id:%d",
				proveedorID, versionID,
			),
		},
		"sortby": {"FechaCreacion"},
		"order":  {"asc"},
		"limit":  {"0"},
	}

	return GetAllCotizaciones(ctx, endpointObservacionProveedor, filtros, target)
}

// RegistrarObservacion registra una observación atribuyéndola al tercero
// obtenido desde la identidad autenticada de WSO2.
// validarPlazoObservaciones verifica el plazo explícito de una versión histórica.
func validarPlazoObservaciones(ctx context.Context, versionID int64) (int, error) {
	hist, _, _, err := cargarVersionPorID(ctx, int(versionID))
	if err != nil {
		var solicitudErr *SolicitudError
		if errors.As(err, &solicitudErr) {
			return solicitudErr.StatusCode, err
		}
		return http.StatusBadGateway, err
	}

	if hist.FechaLimiteObservaciones == nil || strings.TrimSpace(*hist.FechaLimiteObservaciones) == "" {
		return http.StatusConflict, errors.New("la versión no tiene un plazo de observaciones definido")
	}

	limite, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(*hist.FechaLimiteObservaciones))
	if err != nil {
		return http.StatusBadGateway, fmt.Errorf("fecha límite de observaciones inválida en la versión %d: %w", versionID, err)
	}

	if !time.Now().Before(limite) {
		return http.StatusConflict, errors.New("el plazo para registrar observaciones ha vencido")
	}

	return http.StatusOK, nil
}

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
	payload.HistMstSolicitudCotizacionId.Id = versionID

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

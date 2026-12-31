package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const urlUserInfoWSO2Default = "https://autenticacion.portaloas.udistrital.edu.co/oauth2/userinfo"

func obtenerURLUserInfo() string {
	url := strings.TrimSpace(os.Getenv("USERINFO_SERVICE"))
	if url == "" {
		return urlUserInfoWSO2Default
	}
	return url
}

var (
	ErrIdentidadNoEncontrada = errors.New("no existe un tercero asociado al usuario autenticado")
	ErrIdentidadAmbigua      = errors.New("el usuario autenticado está asociado a varios terceros")
	ErrUsuarioNoAutenticado  = errors.New("no existe una identidad autenticada válida")
	clienteUserInfo          = &http.Client{Timeout: 10 * time.Second}
)

type terceroIdentidad struct {
	Id          int64  `json:"Id"`
	Activo      bool   `json:"Activo"`
	UsuarioWSO2 string `json:"UsuarioWSO2"`
}

type respuestaUserInfo struct {
	Sub  string          `json:"sub"`
	Role json.RawMessage `json:"role"`
}

// consultarUserInfoAutenticado consulta WSO2 y devuelve la identidad completa.
// El campo Role es opcional para conservar compatibilidad con el foro.
func consultarUserInfoAutenticado(ctx context.Context) (respuestaUserInfo, error) {
	authorization, _ := ctx.Value("Authorization").(string)
	authorization = strings.TrimSpace(authorization)

	partes := strings.Fields(authorization)
	if len(partes) != 2 || !strings.EqualFold(partes[0], "Bearer") || partes[1] == "" {
		return respuestaUserInfo{}, ErrUsuarioNoAutenticado
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, obtenerURLUserInfo(), nil)
	if err != nil {
		return respuestaUserInfo{}, fmt.Errorf("no fue posible construir la consulta de identidad: %w", err)
	}

	req.Header.Set("Authorization", authorization)
	req.Header.Set("Accept", "application/json")

	resp, err := clienteUserInfo.Do(req)
	if err != nil {
		return respuestaUserInfo{}, fmt.Errorf("no fue posible consultar la identidad WSO2: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return respuestaUserInfo{}, ErrUsuarioNoAutenticado
	}

	if resp.StatusCode != http.StatusOK {
		return respuestaUserInfo{}, fmt.Errorf("WSO2 userinfo respondió con HTTP %d", resp.StatusCode)
	}

	var identidad respuestaUserInfo
	if err := json.NewDecoder(resp.Body).Decode(&identidad); err != nil {
		return respuestaUserInfo{}, fmt.Errorf("respuesta inválida de WSO2 userinfo: %w", err)
	}

	if strings.TrimSpace(identidad.Sub) == "" {
		return respuestaUserInfo{}, ErrUsuarioNoAutenticado
	}

	return identidad, nil
}

// ResolverIdentidadAutenticada obtiene la identidad WSO2 desde el contexto
// HTTP y devuelve el Id del tercero asociado.
func ResolverIdentidadAutenticada(ctx context.Context) (int64, error) {
	identidad, err := consultarUserInfoAutenticado(ctx)
	if err != nil {
		return 0, err
	}

	return ResolverTerceroPorUsuarioWSO2(ctx, identidad.Sub)
}

// ResolverTerceroPorUsuarioWSO2 obtiene el Id del tercero asociado al sub.
func ResolverTerceroPorUsuarioWSO2(ctx context.Context, sub string) (int64, error) {
	sub = strings.TrimSpace(sub)
	if sub == "" || strings.ContainsAny(sub, ",:|") {
		return 0, errors.New("identificador WSO2 inválido")
	}

	filtros := url.Values{
		"query": {"UsuarioWSO2:" + sub + ",Activo:true"},
		"limit": {"2"},
	}

	var raw json.RawMessage
	ok, status, err := GetAllTerceros(ctx, "tercero", filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return 0, ErrIdentidadNoEncontrada
		}
		return 0, fmt.Errorf("no fue posible consultar la identidad en terceros: status=%d: %w", status, err)
	}

	registros, err := decodeAPIList[terceroIdentidad](raw)
	if err != nil {
		return 0, fmt.Errorf("respuesta inválida del servicio de terceros: %w", err)
	}

	var terceroID int64
	coincidencias := 0

	for _, tercero := range registros {
		if tercero.Id <= 0 || !tercero.Activo ||
			strings.TrimSpace(tercero.UsuarioWSO2) != sub {
			continue
		}
		terceroID = tercero.Id
		coincidencias++
	}

	switch coincidencias {
	case 0:
		return 0, ErrIdentidadNoEncontrada
	case 1:
		return terceroID, nil
	default:
		return 0, ErrIdentidadAmbigua
	}
}

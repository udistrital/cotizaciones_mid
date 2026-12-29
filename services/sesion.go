package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/udistrital/utils_oas/v2/request"
)

// Mensajes públicos de la identificación del usuario.
const (
	msgSesionInvalida        = "Se requiere un token de autenticación válido"
	msgConsultarSesion       = "No fue posible validar la sesión del usuario"
	msgUsuarioSinDocumento   = "La sesión no tiene el documento del usuario"
	msgUsuarioSinTercero     = "El usuario no está registrado en Terceros"
	msgConsultarTercero      = "No fue posible consultar el tercero del usuario"
	endpointDatosIdentificac = "datos_identificacion"
)

// Sesion es quien ejecuta la acción: su tercero (para el historial) y sus
// roles (para los permisos).
type Sesion struct {
	TerceroId int
	Documento string
	Roles     []string
}

// ResolvedorSesion identifica al usuario a partir del token de la petición. Es
// una interfaz para poder probar el service con un fake.
type ResolvedorSesion interface {
	Resolver(ctx context.Context) (Sesion, error)
}

// SesionOAS identifica al usuario con el userinfo del autenticador de la OAS
// (el mismo que usa utils_oas/auditoria) y busca su tercero por documento en
// el CRUD de Terceros.
type SesionOAS struct {
	userInfoURL string
}

// NewSesionOAS crea el resolvedor. userInfoURL es la URL completa del
// endpoint userinfo, por ejemplo
// https://autenticacion.portaloas.udistrital.edu.co/oauth2/userinfo.
func NewSesionOAS(userInfoURL string) *SesionOAS {
	return &SesionOAS{userInfoURL: userInfoURL}
}

// userInfoOAS es la respuesta del userinfo. role puede llegar como texto
// ("A,B") o como lista (["A","B"]).
type userInfoOAS struct {
	Documento string          `json:"documento"`
	Role      json.RawMessage `json:"role"`
}

// datosIdentificacionCRUD es la porción de datos_identificacion que se usa
// para llegar al tercero.
type datosIdentificacionCRUD struct {
	TerceroId *struct {
		Id int `json:"Id"`
	} `json:"TerceroId"`
}

// Resolver consulta el userinfo con el token de la petición y luego el tercero
// del usuario.
func (s *SesionOAS) Resolver(ctx context.Context) (Sesion, error) {
	if token, _ := ctx.Value("Authorization").(string); strings.TrimSpace(token) == "" {
		return Sesion{}, errorSolicitud(http.StatusUnauthorized, msgSesionInvalida, nil)
	}

	var info userInfoOAS
	status, err := request.GetWithContext(ctx, s.userInfoURL, &info)
	if err != nil {
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return Sesion{}, errorSolicitud(http.StatusUnauthorized, msgSesionInvalida, err)
		}
		registrarLogs("userinfo", "Resolver", http.MethodGet, "consulta", s.userInfoURL, status, err)
		return Sesion{}, errorSolicitud(http.StatusBadGateway, msgConsultarSesion, err)
	}
	documento := strings.TrimSpace(info.Documento)
	if documento == "" {
		return Sesion{}, errorSolicitud(http.StatusForbidden, msgUsuarioSinDocumento, nil)
	}

	terceroID, err := consultarTerceroPorDocumento(ctx, documento)
	if err != nil {
		return Sesion{}, err
	}
	return Sesion{TerceroId: terceroID, Documento: documento, Roles: leerRoles(info.Role)}, nil
}

// consultarTerceroPorDocumento busca el tercero activo con el número de
// documento dado.
func consultarTerceroPorDocumento(ctx context.Context, documento string) (int, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("Numero:%s,Activo:true", documento)},
		"limit": {"1"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllTerceros(ctx, endpointDatosIdentificac, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return 0, errorSolicitud(http.StatusForbidden, msgUsuarioSinTercero, err)
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return 0, errorSolicitud(http.StatusUnauthorized, msgSesionInvalida, err)
		}
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarTercero, err)
	}
	lista, err := decodeAPIList[datosIdentificacionCRUD](raw)
	if err != nil {
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarTercero, err)
	}
	// Las versiones antiguas del CRUD responden [{}] cuando no hay registros.
	if len(lista) == 0 || lista[0].TerceroId == nil || lista[0].TerceroId.Id <= 0 {
		return 0, errorSolicitud(http.StatusForbidden, msgUsuarioSinTercero, nil)
	}
	return lista[0].TerceroId.Id, nil
}

// leerRoles acepta role como texto separado por comas o como lista.
func leerRoles(raw json.RawMessage) []string {
	var lista []string
	if err := json.Unmarshal(raw, &lista); err != nil {
		var texto string
		if err := json.Unmarshal(raw, &texto); err != nil {
			return nil
		}
		lista = strings.Split(texto, ",")
	}
	roles := make([]string, 0, len(lista))
	for _, r := range lista {
		if r = strings.TrimSpace(r); r != "" {
			roles = append(roles, r)
		}
	}
	return roles
}

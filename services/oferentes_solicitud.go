package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/udistrital/cotizaciones_mid/models"
)

const (
	endpointRelacionSolicitudProveedor = "rel_solicitud_cotizacion_proveedor"
	endpointProveedorIdentidad         = "proveedor/"
	endpointProveedorNatural           = "proveedor_natural/"
	endpointProveedorJuridico          = "proveedor_juridico/"
	endpointTerceroIdentidad           = "tercero/"
	endpointDatosIdentificacion        = "datos_identificacion/"
	endpointInfoComplementariaTercero  = "info_complementaria_tercero/"
	endpointContacto                   = "contacto/"
	limitePaginaIdentificaciones       = 100
	limitePaginaDatosOferentes         = 100
	tipoParametroCanalContacto         = "MED_COMUNICACION"
	msgSolicitudIDOferentesInvalido    = "El identificador raíz de la solicitud debe ser un entero positivo"
	msgConsultarOferentesSolicitud     = "No fue posible consultar los proveedores asociados a la solicitud"
	msgConsultarIdentidadOferentes     = "No fue posible consultar la identidad de los proveedores asociados a la solicitud"
	msgConsultarDireccionOferentes     = "No fue posible consultar la dirección registrada de los proveedores asociados a la solicitud"
	msgConsultarCorreoOferentes        = "No fue posible consultar el correo de notificaciones de los proveedores asociados a la solicitud"
)

var codigosCanalEmailOferentes = []string{"EMAIL", "CORREO", "CORREO_ELECTRONICO"}

type relacionSolicitudProveedor struct {
	MstSolicitudCotizacionId *referencia `json:"MstSolicitudCotizacionId"`
	ProveedorId              int         `json:"ProveedorId"`
	Activo                   bool        `json:"Activo"`
}

type proveedorIdentidadCRUD struct {
	Id        int  `json:"Id"`
	TerceroId *int `json:"TerceroId"`
}

type perfilProveedorCRUD struct {
	Id int `json:"Id"`
}

type terceroIdentidadCRUD struct {
	Id             int    `json:"Id"`
	NombreCompleto string `json:"NombreCompleto"`
}

type referenciaIdentidadCRUD struct {
	Id int `json:"Id"`
}

type tipoDocumentoIdentidadCRUD struct {
	CodigoAbreviacion string `json:"CodigoAbreviacion"`
}

type identificacionProveedorCRUD struct {
	Id                 int                         `json:"Id"`
	TerceroId          *referenciaIdentidadCRUD    `json:"TerceroId"`
	TipoDocumentoId    *tipoDocumentoIdentidadCRUD `json:"TipoDocumentoId"`
	Numero             string                      `json:"Numero"`
	DigitoVerificacion *float64                    `json:"DigitoVerificacion"`
	Activo             bool                        `json:"Activo"`
}

type grupoInfoComplementariaCRUD struct {
	CodigoAbreviacion string `json:"CodigoAbreviacion"`
}

type catalogoInfoComplementariaCRUD struct {
	CodigoAbreviacion         string                       `json:"CodigoAbreviacion"`
	GrupoInfoComplementariaId *grupoInfoComplementariaCRUD `json:"GrupoInfoComplementariaId"`
}

type infoComplementariaTerceroCRUD struct {
	Id                   int                             `json:"Id"`
	TerceroId            *referenciaIdentidadCRUD        `json:"TerceroId"`
	InfoComplementariaId *catalogoInfoComplementariaCRUD `json:"InfoComplementariaId"`
	Dato                 json.RawMessage                 `json:"Dato"`
	Activo               bool                            `json:"Activo"`
}

type contactoProveedorCRUD struct {
	Id                  int                      `json:"Id"`
	ProveedorId         *referenciaIdentidadCRUD `json:"ProveedorId"`
	TipoCanalContactoId int                      `json:"TipoCanalContactoId"`
	Proposito           string                   `json:"Proposito"`
	ValorEspecifico     json.RawMessage          `json:"ValorEspecifico"`
	Activo              bool                     `json:"Activo"`
}

type resolverParametroOferentes interface {
	ResolverPorCodigo(ctx context.Context, tipo, codigo string) (int, error)
}

// OferentesSolicitudService consulta las asociaciones de proveedor de una
// solicitud raíz mediante las operaciones existentes del CRUD.
type OferentesSolicitudService struct {
	parametros resolverParametroOferentes
}

func NewOferentesSolicitudService(resolvedores ...resolverParametroOferentes) *OferentesSolicitudService {
	var parametros resolverParametroOferentes
	if len(resolvedores) > 0 {
		parametros = resolvedores[0]
	}
	if parametros == nil {
		parametros = NewParametroResolver()
	}
	return &OferentesSolicitudService{parametros: parametros}
}

// Listar devuelve proveedores asociados activos y la identidad disponible por
// proveedor. No interpreta esa asociación como evidencia de una cotización presentada.
func (s *OferentesSolicitudService) Listar(
	ctx context.Context,
	solicitudID int,
) (models.OferentesSolicitudData, error) {
	if solicitudID <= 0 {
		return models.OferentesSolicitudData{},
			errorSolicitud(http.StatusBadRequest, msgSolicitudIDOferentesInvalido, nil)
	}
	if err := verificarMaestroActivo(ctx, solicitudID); err != nil {
		return models.OferentesSolicitudData{}, err
	}

	filtros := url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"sortby": {"ProveedorId"},
		"order":  {"asc"},
		"limit":  {"0"},
	}
	var raw json.RawMessage
	ok, _, err := GetAllCotizaciones(ctx, endpointRelacionSolicitudProveedor, filtros, &raw)
	if !ok {
		return models.OferentesSolicitudData{},
			errorSolicitud(http.StatusBadGateway, msgConsultarOferentesSolicitud, err)
	}

	lista, err := decodeAPIListWithTotal[relacionSolicitudProveedor](raw)
	if err != nil {
		return models.OferentesSolicitudData{},
			errorSolicitud(http.StatusBadGateway, msgConsultarOferentesSolicitud, err)
	}
	if lista.Total != len(lista.Data) {
		return models.OferentesSolicitudData{},
			errorSolicitud(http.StatusBadGateway, msgConsultarOferentesSolicitud,
				fmt.Errorf("el CRUD informó %d asociaciones y devolvió %d", lista.Total, len(lista.Data)))
	}

	proveedores := make(map[int]struct{}, len(lista.Data))
	for _, relacion := range lista.Data {
		if !relacion.Activo ||
			relacion.MstSolicitudCotizacionId == nil ||
			relacion.MstSolicitudCotizacionId.Id != solicitudID ||
			relacion.ProveedorId <= 0 {
			return models.OferentesSolicitudData{},
				errorSolicitud(http.StatusBadGateway, msgConsultarOferentesSolicitud,
					errors.New("el CRUD devolvió una asociación que no corresponde a la solicitud consultada"))
		}
		proveedores[relacion.ProveedorId] = struct{}{}
	}

	ids := make([]int, 0, len(proveedores))
	for proveedorID := range proveedores {
		ids = append(ids, proveedorID)
	}
	sort.Ints(ids)

	resultado := models.OferentesSolicitudData{
		SolicitudId:          solicitudID,
		Proveedores:          ids,
		IdentidadProveedores: make([]models.IdentidadProveedor, 0, len(ids)),
	}
	if len(ids) == 0 {
		return resultado, nil
	}

	proveedoresCRUD, err := s.consultarProveedores(ctx, ids)
	if err != nil {
		return models.OferentesSolicitudData{}, err
	}
	perfilesNaturales, err := s.consultarPerfiles(ctx, endpointProveedorNatural, ids)
	if err != nil {
		return models.OferentesSolicitudData{}, err
	}
	perfilesJuridicos, err := s.consultarPerfiles(ctx, endpointProveedorJuridico, ids)
	if err != nil {
		return models.OferentesSolicitudData{}, err
	}

	terceroIDs := make([]int, 0, len(proveedoresCRUD))
	terceroIDVistos := make(map[int]struct{}, len(proveedoresCRUD))
	for _, proveedor := range proveedoresCRUD {
		if proveedor.TerceroId == nil || *proveedor.TerceroId <= 0 {
			continue
		}
		if _, existe := terceroIDVistos[*proveedor.TerceroId]; !existe {
			terceroIDVistos[*proveedor.TerceroId] = struct{}{}
			terceroIDs = append(terceroIDs, *proveedor.TerceroId)
		}
	}
	sort.Ints(terceroIDs)

	terceros, err := s.consultarTerceros(ctx, terceroIDs)
	if err != nil {
		return models.OferentesSolicitudData{}, err
	}
	identificaciones, err := s.consultarIdentificaciones(ctx, terceroIDs)
	if err != nil {
		return models.OferentesSolicitudData{}, err
	}
	direcciones, err := s.consultarDirecciones(ctx, terceroIDs)
	if err != nil {
		return models.OferentesSolicitudData{}, err
	}
	correos, err := s.consultarCorreosNotificaciones(ctx, ids)
	if err != nil {
		return models.OferentesSolicitudData{}, err
	}

	for _, proveedorID := range ids {
		identidad := models.IdentidadProveedor{
			ProveedorId: proveedorID,
			Documento: models.DocumentoIdentidadProveedor{
				Estado: models.EstadoDatoNoDisponible,
			},
			NombreCompleto: models.CampoIdentidadProveedor{
				Estado: models.EstadoDatoNoDisponible,
			},
			TipoPersona: models.CampoIdentidadProveedor{
				Estado: models.EstadoDatoNoDisponible,
			},
			DireccionRegistrada: models.CampoDireccionRegistradaProveedor{
				Estado: models.EstadoDatoNoDisponible,
				Valor:  json.RawMessage("null"),
			},
			CorreoNotificaciones: models.CampoIdentidadProveedor{
				Estado: models.EstadoDatoNoDisponible,
			},
		}

		_, perfilNatural := perfilesNaturales[proveedorID]
		_, perfilJuridico := perfilesJuridicos[proveedorID]
		switch {
		case perfilNatural && !perfilJuridico:
			identidad.TipoPersona = campoIdentidadDisponible("natural")
		case perfilJuridico && !perfilNatural:
			identidad.TipoPersona = campoIdentidadDisponible("juridica")
		case perfilNatural && perfilJuridico:
			identidad.TipoPersona.Estado = models.EstadoDatoAmbiguo
		}

		proveedor, existeProveedor := proveedoresCRUD[proveedorID]
		if existeProveedor && proveedor.TerceroId != nil && *proveedor.TerceroId > 0 {
			terceroID := *proveedor.TerceroId
			if nombre, existeTercero := terceros[terceroID]; existeTercero && nombre != "" {
				identidad.NombreCompleto = campoIdentidadDisponible(nombre)
			}
			if direccion, existeDireccion := direcciones[terceroID]; existeDireccion {
				identidad.DireccionRegistrada = direccion
			}

			documentos := identificaciones[terceroID]
			switch len(documentos) {
			case 1:
				numero := documentos[0].Numero
				if strings.TrimSpace(numero) != "" {
					identidad.Documento = models.DocumentoIdentidadProveedor{
						Estado:             models.EstadoDatoDisponible,
						Numero:             &numero,
						DigitoVerificacion: documentos[0].DigitoVerificacion,
					}
				}
			case 2:
				identidad.Documento.Estado = models.EstadoDatoAmbiguo
			default:
				if len(documentos) > 1 {
					identidad.Documento.Estado = models.EstadoDatoAmbiguo
				}
			}
		}
		if correo, existeCorreo := correos[proveedorID]; existeCorreo {
			identidad.CorreoNotificaciones = correo
		}
		resultado.IdentidadProveedores = append(resultado.IdentidadProveedores, identidad)
	}

	return resultado, nil
}

func campoIdentidadDisponible(valor string) models.CampoIdentidadProveedor {
	return models.CampoIdentidadProveedor{
		Estado: models.EstadoDatoDisponible,
		Valor:  &valor,
	}
}

func (s *OferentesSolicitudService) consultarDirecciones(
	ctx context.Context,
	terceroIDs []int,
) (map[int]models.CampoDireccionRegistradaProveedor, error) {
	resultado := make(map[int]models.CampoDireccionRegistradaProveedor, len(terceroIDs))
	if len(terceroIDs) == 0 {
		return resultado, nil
	}

	esperados := conjuntoIDs(terceroIDs)
	query := fmt.Sprintf("TerceroId.Id__in:%s,Activo:true", unirIDs(terceroIDs))
	type agregadoDireccion struct {
		valores  map[string]json.RawMessage
		invalido bool
	}
	direcciones := make(map[int]*agregadoDireccion)
	registrosVistos := make(map[int]struct{})
	for offset := 0; ; offset += limitePaginaDatosOferentes {
		filtros := url.Values{
			"query":  {query},
			"sortby": {"Id"},
			"order":  {"asc"},
			"limit":  {strconv.Itoa(limitePaginaDatosOferentes)},
			"offset": {strconv.Itoa(offset)},
		}
		var raw json.RawMessage
		ok, _, err := GetAllTerceros(ctx, endpointInfoComplementariaTercero, filtros, &raw)
		if !ok {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDireccionOferentes, err)
		}
		registros, err := decodificarListaIdentidad[infoComplementariaTerceroCRUD](raw)
		if err != nil {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDireccionOferentes, err)
		}
		if len(registros) > limitePaginaDatosOferentes {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDireccionOferentes,
				errors.New("el CRUD devolvió más registros de dirección que el límite solicitado"))
		}

		registrosNuevos := make([]infoComplementariaTerceroCRUD, 0, len(registros))
		idsPagina := make(map[int]struct{}, len(registros))
		for _, registro := range registros {
			if registro.Id <= 0 {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDireccionOferentes,
					errors.New("el CRUD devolvió un registro de información complementaria sin identificador válido"))
			}
			if _, duplicado := idsPagina[registro.Id]; duplicado {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDireccionOferentes,
					errors.New("el CRUD devolvió registros duplicados dentro de una página de direcciones"))
			}
			idsPagina[registro.Id] = struct{}{}
			if registro.TerceroId == nil || registro.TerceroId.Id <= 0 ||
				registro.InfoComplementariaId == nil ||
				registro.InfoComplementariaId.GrupoInfoComplementariaId == nil {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDireccionOferentes,
					errors.New("el CRUD devolvió un registro de información complementaria incompleto"))
			}
			terceroID := registro.TerceroId.Id
			if _, esperado := esperados[terceroID]; !esperado || !registro.Activo {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDireccionOferentes,
					errors.New("el CRUD devolvió información complementaria que no cumple los filtros solicitados"))
			}
			if _, repetido := registrosVistos[registro.Id]; repetido {
				continue
			}
			registrosVistos[registro.Id] = struct{}{}
			registrosNuevos = append(registrosNuevos, registro)
		}

		if len(registros) > 0 && len(registrosNuevos) == 0 {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarDireccionOferentes,
				errors.New("el CRUD repitió registros y no avanzó en la paginación de direcciones"))
		}

		for _, registro := range registrosNuevos {
			if registro.InfoComplementariaId.CodigoAbreviacion != "" &&
				strings.EqualFold(registro.InfoComplementariaId.CodigoAbreviacion, "DIRECCIÓN") &&
				strings.EqualFold(
					registro.InfoComplementariaId.GrupoInfoComplementariaId.CodigoAbreviacion,
					"Grupo_10",
				) {
				dato, err := normalizarDatoDireccion(registro.Dato)
				if err != nil {
					if direcciones[registro.TerceroId.Id] == nil {
						direcciones[registro.TerceroId.Id] = &agregadoDireccion{
							valores: make(map[string]json.RawMessage),
						}
					}
					direcciones[registro.TerceroId.Id].invalido = true
					continue
				}
				if direcciones[registro.TerceroId.Id] == nil {
					direcciones[registro.TerceroId.Id] = &agregadoDireccion{
						valores: make(map[string]json.RawMessage),
					}
				}
				direcciones[registro.TerceroId.Id].valores[string(dato)] = dato
			}
		}

		if len(registros) < limitePaginaDatosOferentes {
			break
		}
	}

	for terceroID := range esperados {
		agregado := direcciones[terceroID]
		if agregado == nil {
			resultado[terceroID] = models.CampoDireccionRegistradaProveedor{
				Estado: models.EstadoDatoNoDisponible,
				Valor:  json.RawMessage("null"),
			}
			continue
		}
		estado := estadoDatoAgregado(len(agregado.valores), agregado.invalido)
		switch estado {
		case models.EstadoDatoDisponible:
			var valor json.RawMessage
			for _, direccion := range agregado.valores {
				valor = direccion
			}
			resultado[terceroID] = models.CampoDireccionRegistradaProveedor{
				Estado: estado,
				Valor:  valor,
			}
		default:
			resultado[terceroID] = models.CampoDireccionRegistradaProveedor{
				Estado: estado,
				Valor:  json.RawMessage("null"),
			}
		}
	}
	return resultado, nil
}

func normalizarDatoDireccion(dato json.RawMessage) (json.RawMessage, error) {
	valor := bytes.TrimSpace(dato)
	var serializado string
	if err := json.Unmarshal(valor, &serializado); err == nil {
		valor = bytes.TrimSpace([]byte(serializado))
	}

	if len(valor) == 0 {
		return nil, errors.New("el CRUD devolvió el dato de dirección con formato inválido")
	}
	decoder := json.NewDecoder(bytes.NewReader(valor))
	decoder.UseNumber()
	var contenido any
	if err := decoder.Decode(&contenido); err != nil {
		return nil, errors.New("el CRUD devolvió el dato de dirección con formato inválido")
	}
	var contenidoAdicional any
	if err := decoder.Decode(&contenidoAdicional); !errors.Is(err, io.EOF) {
		return nil, errors.New("el CRUD devolvió el dato de dirección con formato inválido")
	}
	objeto, ok := contenido.(map[string]any)
	if !ok || objeto == nil {
		return nil, errors.New("el CRUD devolvió el dato de dirección con formato inválido")
	}
	direccion, ok := objeto["Direccion"].(string)
	direccion = strings.TrimSpace(direccion)
	if !ok || direccion == "" {
		return nil, errors.New("el CRUD devolvió una dirección sin el campo Direccion")
	}
	objeto["Direccion"] = direccion
	normalizado, err := json.Marshal(objeto)
	if err != nil {
		return nil, errors.New("el CRUD devolvió el dato de dirección con formato inválido")
	}
	return json.RawMessage(normalizado), nil
}

func (s *OferentesSolicitudService) consultarCorreosNotificaciones(
	ctx context.Context,
	proveedorIDs []int,
) (map[int]models.CampoIdentidadProveedor, error) {
	resultado := make(map[int]models.CampoIdentidadProveedor, len(proveedorIDs))
	if len(proveedorIDs) == 0 {
		return resultado, nil
	}

	canalEmailID, err := s.resolverCanalEmail(ctx)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarCorreoOferentes, err)
	}
	esperados := conjuntoIDs(proveedorIDs)
	query := fmt.Sprintf(
		"ProveedorId.Id__in:%s,Activo:true,TipoCanalContactoId:%d,Proposito:NOTIFICACIONES",
		unirIDs(proveedorIDs),
		canalEmailID,
	)
	type agregadoCorreo struct {
		valores  map[string]struct{}
		invalido bool
	}
	correos := make(map[int]*agregadoCorreo)
	vistos := make(map[int]struct{})
	totalEsperado := -1
	for offset := 0; ; offset += limitePaginaDatosOferentes {
		filtros := url.Values{
			"query":  {query},
			"sortby": {"Id"},
			"order":  {"asc"},
			"limit":  {strconv.Itoa(limitePaginaDatosOferentes)},
			"offset": {strconv.Itoa(offset)},
		}
		var raw json.RawMessage
		ok, _, err := GetAllProveedores(ctx, endpointContacto, filtros, &raw)
		if !ok {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarCorreoOferentes, err)
		}
		pagina, err := decodeAPIListWithTotal[contactoProveedorCRUD](raw)
		if err != nil {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarCorreoOferentes, err)
		}
		if totalEsperado == -1 {
			totalEsperado = pagina.Total
		} else if totalEsperado != pagina.Total {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarCorreoOferentes,
				errors.New("el CRUD informó totales inconsistentes entre páginas de contactos"))
		}
		if pagina.Total < 0 || len(pagina.Data) > limitePaginaDatosOferentes ||
			offset+len(pagina.Data) > pagina.Total {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarCorreoOferentes,
				errors.New("el CRUD devolvió una paginación de contactos inconsistente"))
		}

		for _, contacto := range pagina.Data {
			if contacto.Id <= 0 || contacto.ProveedorId == nil || contacto.ProveedorId.Id <= 0 ||
				contacto.TipoCanalContactoId <= 0 ||
				strings.TrimSpace(contacto.Proposito) == "" {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarCorreoOferentes,
					errors.New("el CRUD devolvió un contacto incompleto"))
			}
			proveedorID := contacto.ProveedorId.Id
			if _, esperado := esperados[proveedorID]; !esperado ||
				!contacto.Activo ||
				contacto.TipoCanalContactoId != canalEmailID ||
				!strings.EqualFold(strings.TrimSpace(contacto.Proposito), "NOTIFICACIONES") {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarCorreoOferentes,
					errors.New("el CRUD devolvió un contacto que no cumple los filtros solicitados"))
			}
			if _, duplicado := vistos[contacto.Id]; duplicado {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarCorreoOferentes,
					errors.New("el CRUD devolvió contactos repetidos entre páginas"))
			}
			vistos[contacto.Id] = struct{}{}
			correo, valido := normalizarCorreoNotificaciones(contacto.ValorEspecifico)
			if correos[proveedorID] == nil {
				correos[proveedorID] = &agregadoCorreo{
					valores: make(map[string]struct{}),
				}
			}
			if !valido {
				correos[proveedorID].invalido = true
				continue
			}
			correos[proveedorID].valores[correo] = struct{}{}
		}

		if offset+len(pagina.Data) >= pagina.Total {
			break
		}
		if len(pagina.Data) < limitePaginaDatosOferentes {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarCorreoOferentes,
				errors.New("el CRUD devolvió menos contactos que los indicados por el total"))
		}
	}

	for _, proveedorID := range proveedorIDs {
		agregado := correos[proveedorID]
		if agregado == nil {
			resultado[proveedorID] = models.CampoIdentidadProveedor{
				Estado: models.EstadoDatoNoDisponible,
			}
			continue
		}
		estado := estadoDatoAgregado(len(agregado.valores), agregado.invalido)
		campo := models.CampoIdentidadProveedor{Estado: estado}
		if estado == models.EstadoDatoDisponible {
			for correo := range agregado.valores {
				campo.Valor = &correo
			}
		}
		resultado[proveedorID] = campo
	}
	return resultado, nil
}

func normalizarCorreoNotificaciones(valor json.RawMessage) (string, bool) {
	var texto string
	if len(bytes.TrimSpace(valor)) == 0 || json.Unmarshal(valor, &texto) != nil {
		return "", false
	}
	correo := strings.TrimSpace(texto)
	if correo == "" {
		return "", false
	}
	direccion, err := mail.ParseAddress(correo)
	if err != nil || direccion.Name != "" || direccion.Address != correo {
		return "", false
	}
	return correo, true
}

func estadoDatoAgregado(valoresValidos int, hayInvalidos bool) models.EstadoDatoIdentidad {
	if hayInvalidos {
		if valoresValidos > 0 {
			return models.EstadoDatoAmbiguo
		}
		return models.EstadoDatoNoDisponible
	}
	switch valoresValidos {
	case 0:
		return models.EstadoDatoNoDisponible
	case 1:
		return models.EstadoDatoDisponible
	default:
		return models.EstadoDatoAmbiguo
	}
}

func (s *OferentesSolicitudService) resolverCanalEmail(ctx context.Context) (int, error) {
	for _, codigo := range codigosCanalEmailOferentes {
		id, err := s.parametros.ResolverPorCodigo(ctx, tipoParametroCanalContacto, codigo)
		if err == nil {
			if id <= 0 {
				return 0, errors.New("el catálogo devolvió un identificador de canal de email inválido")
			}
			return id, nil
		}
		if !errors.Is(err, errParametroNoEncontrado) {
			return 0, err
		}
	}
	return 0, fmt.Errorf("no existe un canal de email activo en %s", tipoParametroCanalContacto)
}

func (s *OferentesSolicitudService) consultarProveedores(
	ctx context.Context,
	proveedorIDs []int,
) (map[int]proveedorIdentidadCRUD, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("Id__in:%s", unirIDs(proveedorIDs))},
		"limit": {"0"},
	}
	var raw json.RawMessage
	ok, _, err := GetAllProveedores(ctx, endpointProveedorIdentidad, filtros, &raw)
	if !ok {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes, err)
	}

	lista, err := decodeAPIListWithTotal[proveedorIdentidadCRUD](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes, err)
	}
	if lista.Total != len(lista.Data) {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
			fmt.Errorf("el CRUD informó %d proveedores y devolvió %d", lista.Total, len(lista.Data)))
	}

	esperados := conjuntoIDs(proveedorIDs)
	resultado := make(map[int]proveedorIdentidadCRUD, len(lista.Data))
	for _, proveedor := range lista.Data {
		if proveedor.Id <= 0 {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió un proveedor sin identificador válido"))
		}
		if _, esperado := esperados[proveedor.Id]; !esperado {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió un proveedor que no fue solicitado"))
		}
		if _, duplicado := resultado[proveedor.Id]; duplicado {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió proveedores duplicados"))
		}
		resultado[proveedor.Id] = proveedor
	}
	return resultado, nil
}

func (s *OferentesSolicitudService) consultarPerfiles(
	ctx context.Context,
	endpoint string,
	proveedorIDs []int,
) (map[int]struct{}, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("Id__in:%s", unirIDs(proveedorIDs))},
		"limit": {"0"},
	}
	var raw json.RawMessage
	ok, _, err := GetAllProveedores(ctx, endpoint, filtros, &raw)
	if !ok {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes, err)
	}

	lista, err := decodeAPIListWithTotal[perfilProveedorCRUD](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes, err)
	}
	if lista.Total != len(lista.Data) {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
			fmt.Errorf("el CRUD informó %d perfiles y devolvió %d", lista.Total, len(lista.Data)))
	}

	esperados := conjuntoIDs(proveedorIDs)
	resultado := make(map[int]struct{}, len(lista.Data))
	for _, perfil := range lista.Data {
		if perfil.Id <= 0 {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió un perfil sin identificador válido"))
		}
		if _, esperado := esperados[perfil.Id]; !esperado {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió un perfil que no fue solicitado"))
		}
		if _, duplicado := resultado[perfil.Id]; duplicado {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió perfiles duplicados"))
		}
		resultado[perfil.Id] = struct{}{}
	}
	return resultado, nil
}

func (s *OferentesSolicitudService) consultarTerceros(
	ctx context.Context,
	terceroIDs []int,
) (map[int]string, error) {
	resultado := make(map[int]string, len(terceroIDs))
	if len(terceroIDs) == 0 {
		return resultado, nil
	}

	filtros := url.Values{
		"query":  {fmt.Sprintf("Id__in:%s", unirIDs(terceroIDs))},
		"limit":  {strconv.Itoa(len(terceroIDs))},
		"offset": {"0"},
	}
	var raw json.RawMessage
	ok, _, err := GetAllTerceros(ctx, endpointTerceroIdentidad, filtros, &raw)
	if !ok {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes, err)
	}

	registros, err := decodificarListaIdentidad[terceroIdentidadCRUD](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes, err)
	}
	esperados := conjuntoIDs(terceroIDs)
	for _, tercero := range registros {
		if tercero.Id <= 0 {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió un tercero sin identificador válido"))
		}
		if _, esperado := esperados[tercero.Id]; !esperado {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió un tercero que no fue solicitado"))
		}
		if _, duplicado := resultado[tercero.Id]; duplicado {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió terceros duplicados"))
		}
		resultado[tercero.Id] = strings.TrimSpace(tercero.NombreCompleto)
	}
	return resultado, nil
}

func (s *OferentesSolicitudService) consultarIdentificaciones(
	ctx context.Context,
	terceroIDs []int,
) (map[int][]identificacionProveedorCRUD, error) {
	resultado := make(map[int][]identificacionProveedorCRUD, len(terceroIDs))
	if len(terceroIDs) == 0 {
		return resultado, nil
	}

	esperados := conjuntoIDs(terceroIDs)
	query := fmt.Sprintf(
		"TerceroId.Id__in:%s,Activo:true,TipoDocumentoId.CodigoAbreviacion:NIT",
		unirIDs(terceroIDs),
	)
	vistos := make(map[int]struct{})
	for offset := 0; ; offset += limitePaginaIdentificaciones {
		filtros := url.Values{
			"query":  {query},
			"sortby": {"Id"},
			"order":  {"asc"},
			"limit":  {strconv.Itoa(limitePaginaIdentificaciones)},
			"offset": {strconv.Itoa(offset)},
		}
		var raw json.RawMessage
		ok, _, err := GetAllTerceros(ctx, endpointDatosIdentificacion, filtros, &raw)
		if !ok {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes, err)
		}

		registros, err := decodificarListaIdentidad[identificacionProveedorCRUD](raw)
		if err != nil {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes, err)
		}
		if len(registros) > limitePaginaIdentificaciones {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
				errors.New("el CRUD devolvió más identificaciones que el límite solicitado"))
		}

		for _, identificacion := range registros {
			if identificacion.Id <= 0 || identificacion.TerceroId == nil ||
				identificacion.TerceroId.Id <= 0 || identificacion.TipoDocumentoId == nil {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
					errors.New("el CRUD devolvió una identificación incompleta"))
			}
			if _, esperado := esperados[identificacion.TerceroId.Id]; !esperado {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
					errors.New("el CRUD devolvió una identificación de un tercero no solicitado"))
			}
			if !identificacion.Activo || identificacion.TipoDocumentoId.CodigoAbreviacion != "NIT" {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
					errors.New("el CRUD devolvió una identificación que no cumple los filtros solicitados"))
			}
			if _, duplicado := vistos[identificacion.Id]; duplicado {
				return nil, errorSolicitud(http.StatusBadGateway, msgConsultarIdentidadOferentes,
					errors.New("el CRUD devolvió identificaciones repetidas entre páginas"))
			}
			vistos[identificacion.Id] = struct{}{}
			resultado[identificacion.TerceroId.Id] = append(
				resultado[identificacion.TerceroId.Id],
				identificacion,
			)
		}

		if len(registros) < limitePaginaIdentificaciones {
			break
		}
	}
	return resultado, nil
}

func decodificarListaIdentidad[T any](raw json.RawMessage) ([]T, error) {
	if esRespuestaListaVacia(raw) {
		return []T{}, nil
	}
	return decodeAPIList[T](raw)
}

func esRespuestaListaVacia(raw json.RawMessage) bool {
	var lista []json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(raw), &lista); err == nil {
		return listaContieneSoloObjetoVacio(lista)
	}

	var envoltorio struct {
		Data []json.RawMessage `json:"Data"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(raw), &envoltorio); err == nil {
		return listaContieneSoloObjetoVacio(envoltorio.Data)
	}
	return false
}

func listaContieneSoloObjetoVacio(lista []json.RawMessage) bool {
	if len(lista) != 1 {
		return false
	}
	var objeto map[string]json.RawMessage
	if err := json.Unmarshal(lista[0], &objeto); err != nil || objeto == nil {
		return false
	}
	return len(objeto) == 0
}

func unirIDs(ids []int) string {
	partes := make([]string, len(ids))
	for i, id := range ids {
		partes[i] = strconv.Itoa(id)
	}
	return strings.Join(partes, "|")
}

func conjuntoIDs(ids []int) map[int]struct{} {
	resultado := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		resultado[id] = struct{}{}
	}
	return resultado
}

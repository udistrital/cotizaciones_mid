package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

var errParametroCatalogoAmbiguo = errors.New("parámetro de catálogo ambiguo")

const (
	tamanoPaginaParametro = 500
	maxPaginasParametro   = 1000
)

type registroAreaParametro struct {
	Id                int    `json:"Id"`
	CodigoAbreviacion string `json:"CodigoAbreviacion"`
	Activo            *bool  `json:"Activo"`
}

type registroTipoParametroArea struct {
	Id                int    `json:"Id"`
	CodigoAbreviacion string `json:"CodigoAbreviacion"`
	Activo            *bool  `json:"Activo"`
	AreaTipoId        *struct {
		Id int `json:"Id"`
	} `json:"AreaTipoId"`
}

type registroParametroArea struct {
	Id                int    `json:"Id"`
	CodigoAbreviacion string `json:"CodigoAbreviacion"`
	Activo            *bool  `json:"Activo"`
	TipoParametroId   *struct {
		Id int `json:"Id"`
	} `json:"TipoParametroId"`
}

// ResolverPorCodigoEnArea devuelve el ID del único parámetro activo asociado
// al tipo activo que pertenece al área indicada. No reutiliza el ID recibido
// por el cliente ni acepta catálogos ambiguos.
func (r *ParametroResolver) ResolverPorCodigoEnArea(
	ctx context.Context,
	tipo, codigo, area string,
) (int, error) {
	tipo = strings.TrimSpace(tipo)
	codigo = strings.TrimSpace(codigo)
	area = strings.TrimSpace(area)
	if tipo == "" || codigo == "" || area == "" ||
		strings.ContainsAny(tipo+codigo+area, ",:|") {
		return 0, fmt.Errorf("los códigos del área, tipo y parámetro deben ser válidos")
	}

	areas, err := consultarRegistrosParametro[registroAreaParametro](
		ctx, "area_tipo", "CodigoAbreviacion:"+area+",Activo:true", nil)
	if err != nil {
		return 0, err
	}
	idArea, err := unicoIDCatalogo(
		areas,
		func(registro registroAreaParametro) int { return registro.Id },
		func(registro registroAreaParametro) bool {
			return *registro.Activo && registro.CodigoAbreviacion == area
		},
	)
	if err != nil {
		return 0, err
	}

	tipos, err := consultarRegistrosParametro[registroTipoParametroArea](
		ctx, "tipo_parametro", "CodigoAbreviacion:"+tipo+",Activo:true",
		func(registro registroTipoParametroArea) error {
			if registro.AreaTipoId == nil || registro.AreaTipoId.Id <= 0 {
				return errors.New("tipo de parámetro sin área válida")
			}
			return nil
		})
	if err != nil {
		return 0, err
	}
	idTipo, err := unicoIDCatalogo(
		tipos,
		func(registro registroTipoParametroArea) int { return registro.Id },
		func(registro registroTipoParametroArea) bool {
			return *registro.Activo && registro.CodigoAbreviacion == tipo &&
				registro.AreaTipoId.Id == idArea
		},
	)
	if err != nil {
		return 0, err
	}

	parametros, err := consultarRegistrosParametro[registroParametroArea](
		ctx, "parametro",
		"CodigoAbreviacion:"+codigo+
			",TipoParametroId.CodigoAbreviacion:"+tipo+
			",Activo:true",
		func(registro registroParametroArea) error {
			if registro.TipoParametroId == nil || registro.TipoParametroId.Id <= 0 {
				return errors.New("parámetro sin tipo válido")
			}
			return nil
		})
	if err != nil {
		return 0, err
	}
	return unicoIDCatalogo(
		parametros,
		func(registro registroParametroArea) int { return registro.Id },
		func(registro registroParametroArea) bool {
			return *registro.Activo && registro.CodigoAbreviacion == codigo &&
				registro.TipoParametroId.Id == idTipo
		},
	)
}

func consultarRegistrosParametro[T any](
	ctx context.Context,
	endpoint, query string,
	validar func(T) error,
) ([]T, error) {
	filtros := url.Values{
		"query":  {query},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {strconv.Itoa(tamanoPaginaParametro)},
	}

	var registros []T
	var totalEsperado *int
	ultimoID := 0
	for pagina, offset := 0, 0; pagina < maxPaginasParametro; pagina++ {
		filtros.Set("offset", strconv.Itoa(offset))
		var raw json.RawMessage
		ok, status, err := GetAllParametros(ctx, endpoint, filtros, &raw)
		if !ok {
			return nil, &errorConsultaParametro{status: status, causa: err}
		}
		fallar := func(err error) ([]T, error) {
			return nil, &errorConsultaParametro{status: status, causa: err}
		}
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			return fallar(errors.New("respuesta de parámetros vacía"))
		}
		if raw[0] == '{' {
			var envoltura struct {
				Success *bool `json:"Success"`
				Total   *int  `json:"Total"`
			}
			if err := json.Unmarshal(raw, &envoltura); err != nil ||
				envoltura.Success == nil || !*envoltura.Success {
				return fallar(errors.New("respuesta de parámetros incompleta o fallida"))
			}
			if envoltura.Total != nil {
				if *envoltura.Total < 0 || (totalEsperado != nil && *envoltura.Total != *totalEsperado) {
					return fallar(errors.New("total de parámetros inconsistente"))
				}
				totalEsperado = envoltura.Total
			} else if totalEsperado != nil {
				return fallar(errors.New("falta el total de parámetros en una página"))
			}
		}
		paginaRaw, err := decodeAPIList[json.RawMessage](raw)
		if err != nil {
			return fallar(err)
		}
		if len(paginaRaw) == 1 {
			elemento := bytes.TrimSpace(paginaRaw[0])
			if len(elemento) > 0 && elemento[0] == '{' {
				var campos map[string]json.RawMessage
				if json.Unmarshal(elemento, &campos) == nil && len(campos) == 0 {
					paginaRaw = nil
				}
			}
		}
		if len(paginaRaw) == 0 {
			if totalEsperado != nil && offset != *totalEsperado {
				return fallar(errors.New("la paginación terminó antes del total informado"))
			}
			return registros, nil
		}
		if len(paginaRaw) > tamanoPaginaParametro {
			return fallar(errors.New("la página excede el límite solicitado"))
		}
		for _, elemento := range paginaRaw {
			var campos struct {
				Id                *int    `json:"Id"`
				CodigoAbreviacion *string `json:"CodigoAbreviacion"`
				Activo            *bool   `json:"Activo"`
			}
			if err := json.Unmarshal(elemento, &campos); err != nil {
				return fallar(err)
			}
			if campos.Id == nil || *campos.Id <= ultimoID ||
				campos.CodigoAbreviacion == nil || strings.TrimSpace(*campos.CodigoAbreviacion) == "" ||
				campos.Activo == nil {
				return fallar(errors.New("registro de parámetro incompleto, inválido o fuera de orden"))
			}
			var registro T
			if err := json.Unmarshal(elemento, &registro); err != nil {
				return fallar(err)
			}
			if validar != nil {
				if err := validar(registro); err != nil {
					return fallar(err)
				}
			}
			ultimoID = *campos.Id
			registros = append(registros, registro)
		}
		offset += len(paginaRaw)
		if totalEsperado != nil && offset > *totalEsperado {
			return fallar(errors.New("la página supera el total de parámetros informado"))
		}
	}
	return nil, &errorConsultaParametro{causa: errors.New("se superó el máximo de páginas de parámetros")}
}

func unicoIDCatalogo[T any](
	registros []T,
	idRegistro func(T) int,
	coincide func(T) bool,
) (int, error) {
	id := 0
	for _, registro := range registros {
		if !coincide(registro) {
			continue
		}
		idCoincidente := idRegistro(registro)
		if idCoincidente <= 0 {
			return 0, errors.New("el identificador del parámetro no es válido")
		}
		if id != 0 {
			return 0, errParametroCatalogoAmbiguo
		}
		id = idCoincidente
	}
	if id == 0 {
		return 0, errParametroNoEncontrado
	}
	return id, nil
}

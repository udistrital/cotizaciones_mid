package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// tipoCatalogoUnidadesCargue es el catálogo de unidades que valida la columna Unidad.
const tipoCatalogoUnidadesCargue = "UND_MED_COT"

// catalogosCargue contiene los catálogos que usa un lote. Se cargan una vez por lote.
// unidades va de nombre normalizado al Id del parámetro de UND_MED_COT.
type catalogosCargue struct {
	unidades map[string]int
	tipos    ClasificacionIDs
}

// parametroUnidadCargue es la parte de una unidad de UND_MED_COT que usa el cargue.
type parametroUnidadCargue struct {
	Id     int    `json:"Id"`
	Nombre string `json:"Nombre"`
	Activo bool   `json:"Activo"`
}

// cargarCatalogosCargue carga UND_MED_COT y los Ids de TIP_NEC_COT para Bien y
// Servicio. Responde 502 si Parámetros falla, y 502 si dos unidades activas
// coinciden al normalizarse, porque no hay forma de elegir la correcta.
func (s *DetalleSolicitudService) cargarCatalogosCargue(ctx context.Context) (catalogosCargue, error) {
	if s.clasificacion == nil {
		return catalogosCargue{}, errorSolicitud(http.StatusInternalServerError, msgClasificacionNoConfigurada,
			fmt.Errorf("resolvedor de clasificación no configurado"))
	}
	tipos, err := s.clasificacion.Resolver(ctx)
	if err != nil {
		return catalogosCargue{}, err
	}
	unidades, err := listarUnidadesCargue(ctx)
	if err != nil {
		return catalogosCargue{}, err
	}
	nombres := make([]string, 0, len(unidades))
	idPorNombre := make(map[string]int, len(unidades))
	for _, unidad := range unidades {
		if !unidad.Activo {
			continue
		}
		nombres = append(nombres, unidad.Nombre)
		idPorNombre[unidad.Nombre] = unidad.Id
	}
	tabla, err := tablaCatalogo(nombres)
	if err != nil {
		return catalogosCargue{}, err
	}
	porClave := make(map[string]int, len(tabla))
	for clave, nombre := range tabla {
		porClave[clave] = idPorNombre[nombre]
	}
	return catalogosCargue{unidades: porClave, tipos: tipos}, nil
}

// listarUnidadesCargue lee las unidades activas de UND_MED_COT en una sola
// consulta. Devuelve 502 si Parámetros no responde o si la respuesta no se lee.
func listarUnidadesCargue(ctx context.Context) ([]parametroUnidadCargue, error) {
	filtros := url.Values{
		"query": {"TipoParametroId.CodigoAbreviacion:" + tipoCatalogoUnidadesCargue + ",Activo:true"},
		"limit": {"-1"},
	}
	var respuesta respuestaConData
	ok, _, err := GetAllParametros(ctx, "parametro", filtros, &respuesta)
	if !ok {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarUnidad, err)
	}
	var unidades []parametroUnidadCargue
	if len(respuesta.Data) == 0 || string(respuesta.Data) == "null" {
		return unidades, nil
	}
	if err := json.Unmarshal(respuesta.Data, &unidades); err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarUnidad, err)
	}
	return unidades, nil
}

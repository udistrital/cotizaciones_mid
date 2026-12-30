package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// parametroValidacion es el subconjunto de Parámetros necesario para validar
// actividades CIIU y núcleos SNIES, incluido el tipo y su área.
type parametroValidacion struct {
	Id                int    `json:"Id"`
	Activo            bool   `json:"Activo"`
	CodigoAbreviacion string `json:"CodigoAbreviacion"`
	TipoParametroId   *struct {
		CodigoAbreviacion string `json:"CodigoAbreviacion"`
		AreaTipoId        *struct {
			CodigoAbreviacion string `json:"CodigoAbreviacion"`
		} `json:"AreaTipoId"`
	} `json:"TipoParametroId"`
}

func (p *parametroValidacion) tipoDesplegado() bool {
	return p != nil && p.TipoParametroId != nil &&
		(strings.TrimSpace(p.TipoParametroId.CodigoAbreviacion) != "" ||
			p.TipoParametroId.AreaTipoId != nil)
}

// obtenerParametroConTipo lee un parámetro con su tipo y área expandidos.
//
// El endpoint individual del CRUD de Parámetros devuelve `TipoParametroId` con
// el Id pero sin expandir; en ese caso se consulta el listado filtrando por
// `Id`, que sí expande la relación. Las pruebas con respuestas individuales ya
// expandidas conservan el atajo de una sola llamada.
func obtenerParametroConTipo(
	ctx context.Context,
	id int,
) (*parametroValidacion, int, error) {
	var individual struct {
		Data *parametroValidacion `json:"Data"`
	}
	ok, status, err := GetOneParametros(
		ctx, fmt.Sprintf("parametro/%d", id), &individual,
	)
	if !ok {
		if status == http.StatusNotFound {
			return nil, http.StatusNotFound, err
		}
		return nil, status, err
	}
	if individual.Data != nil && individual.Data.Id == id &&
		(individual.Data.TipoParametroId == nil || individual.Data.tipoDesplegado()) {
		return individual.Data, http.StatusOK, nil
	}

	filtros := url.Values{
		"query": {fmt.Sprintf("Id:%d", id)},
		"limit": {"2"},
	}
	var raw json.RawMessage
	ok, status, err = GetAllParametros(ctx, "parametro", filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return nil, http.StatusNotFound, err
		}
		return nil, status, err
	}
	registros, err := decodeAPIList[parametroValidacion](raw)
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	for i := range registros {
		if registros[i].Id == id {
			return &registros[i], http.StatusOK, nil
		}
	}
	return nil, http.StatusNotFound, errParametroNoEncontrado
}

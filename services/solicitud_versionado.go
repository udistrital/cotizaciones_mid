package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
)

type versionNumerada struct {
	Version histSolicitud
	Numero  int
}

type resumenVersionesRaiz struct {
	Total           int
	VersionActualId int
	Numeros         map[int]int
}

// ordenarVersionesSolicitud devuelve las versiones activas de una solicitud
// ordenadas de la original a la más reciente. Usa la cadena AnteriorId cuando
// forma una secuencia completa y, si no es posible, cae al orden cronológico
// por FechaCreacion e Id.
func ordenarVersionesSolicitud(versiones []histSolicitud) []histSolicitud {
	activas := make([]histSolicitud, 0, len(versiones))
	for _, v := range versiones {
		if v.Id > 0 && v.Activo {
			activas = append(activas, v)
		}
	}
	sort.SliceStable(activas, func(i, j int) bool {
		fi := textoFechaOrden(activas[i].FechaCreacion)
		fj := textoFechaOrden(activas[j].FechaCreacion)
		if fi != fj {
			return fi < fj
		}
		return activas[i].Id < activas[j].Id
	})
	if len(activas) < 2 {
		return activas
	}

	porID := make(map[int]histSolicitud, len(activas))
	hijos := make(map[int][]int)
	raices := make([]int, 0, 1)
	for _, v := range activas {
		porID[v.Id] = v
	}
	for _, v := range activas {
		if v.AnteriorId != nil && v.AnteriorId.Id > 0 {
			if _, existe := porID[v.AnteriorId.Id]; existe {
				hijos[v.AnteriorId.Id] = append(hijos[v.AnteriorId.Id], v.Id)
				continue
			}
		}
		raices = append(raices, v.Id)
	}
	if len(raices) != 1 {
		return activas
	}

	orden := make([]histSolicitud, 0, len(activas))
	vistos := make(map[int]bool, len(activas))
	actual := raices[0]
	for {
		if vistos[actual] {
			return activas
		}
		v, existe := porID[actual]
		if !existe {
			return activas
		}
		orden = append(orden, v)
		vistos[actual] = true
		siguientes := hijos[actual]
		if len(siguientes) == 0 {
			break
		}
		if len(siguientes) > 1 {
			return activas
		}
		actual = siguientes[0]
	}
	if len(orden) != len(activas) {
		return activas
	}
	return orden
}

// numerarVersionesPorRaiz calcula, para cada solicitud raíz, el número de cada
// versión y cuál es la vigente. Se usa tanto en el listado como en el endpoint
// de versiones para que ambos compartan la misma numeración.
func numerarVersionesPorRaiz(versiones []histSolicitud) map[int]resumenVersionesRaiz {
	porRaiz := map[int][]histSolicitud{}
	for _, v := range versiones {
		if v.Activo && v.MstSolicitudCotizacionId != nil && v.MstSolicitudCotizacionId.Id > 0 {
			raiz := v.MstSolicitudCotizacionId.Id
			porRaiz[raiz] = append(porRaiz[raiz], v)
		}
	}
	resultado := make(map[int]resumenVersionesRaiz, len(porRaiz))
	for raiz, lista := range porRaiz {
		ordenadas := ordenarVersionesSolicitud(lista)
		numeros := make(map[int]int, len(ordenadas))
		actualID := 0
		for i, v := range ordenadas {
			numeros[v.Id] = i + 1
			if v.RegistroActual {
				actualID = v.Id
			}
		}
		resultado[raiz] = resumenVersionesRaiz{
			Total:           len(ordenadas),
			VersionActualId: actualID,
			Numeros:         numeros,
		}
	}
	return resultado
}

// consultarVersionesRaices lee en un solo lote todas las versiones activas de
// las solicitudes raíz indicadas. Devuelve el status HTTP del CRUD cuando falla
// para que cada listado traduzca el error con su propio mensaje público.
func consultarVersionesRaices(ctx context.Context, raices []int) ([]histSolicitud, int, error) {
	ids := idsUnicos(raices)
	if len(ids) == 0 {
		return nil, http.StatusOK, nil
	}
	filtros := url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id__in:%s,Activo:true", unirIDs(ids))},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointCabeceraSolicitud, filtros, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return nil, http.StatusOK, nil
		}
		return nil, status, err
	}
	lista, err := decodeAPIListWithTotal[histSolicitud](raw)
	if err != nil {
		return nil, status, err
	}
	return lista.Data, status, nil
}

func textoFechaOrden(fecha *string) string {
	if fecha == nil {
		return ""
	}
	return *fecha
}

func versionesNumeradas(versiones []histSolicitud) []versionNumerada {
	ordenadas := ordenarVersionesSolicitud(versiones)
	resultado := make([]versionNumerada, len(ordenadas))
	for i, v := range ordenadas {
		resultado[i] = versionNumerada{Version: v, Numero: i + 1}
	}
	return resultado
}

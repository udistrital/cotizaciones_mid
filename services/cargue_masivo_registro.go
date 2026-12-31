package services

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// endpointCargueMasivo es el recurso de cargue_masivo en cotizaciones_crud.
const endpointCargueMasivo = "cargue_masivo"

// intentosRegistroCargue es el número total de escrituras de cargue_masivo.
const intentosRegistroCargue = 3

const (
	msgRegistrarCargue = "No fue posible registrar el resultado del cargue en cotizaciones_crud"
	msgEnlaceInvalido  = "enlace_plantilla es obligatorio"
)

// filasRechazadas cuenta las filas distintas que tienen al menos un error en
// Erróneos. Una fila con varios errores cuenta una sola vez.
func filasRechazadas(lote ResultadoLote) int {
	filas := make(map[int]struct{}, len(lote.Erroneos))
	for _, e := range lote.Erroneos {
		filas[e.Idx] = struct{}{}
	}
	return len(filas)
}

// registrarCargue guarda el resumen del lote en cargue_masivo. El resumen va en
// el campo Respuesta como texto JSON. Intenta hasta intentosRegistroCargue veces
// y devuelve 502 si todas fallan.
func registrarCargue(ctx context.Context, versionID int, enlace string, usuarioID int, lote ResultadoLote) error {
	resumen, err := json.Marshal(lote)
	if err != nil {
		return errorSolicitud(http.StatusInternalServerError, msgRegistrarCargue, err)
	}
	cuerpo := map[string]any{
		"HistMstSolicitudCotizacionId": map[string]any{"Id": versionID},
		"EnlacePlantilla":              enlace,
		"CargadoPorTerceroId":          usuarioID,
		"TotalRegistros":               len(lote.Correctos) + filasRechazadas(lote),
		"Aceptados":                    len(lote.Correctos),
		"Rechazados":                   filasRechazadas(lote),
		"Respuesta":                    string(resumen),
		"Activo":                       true,
		"UsuarioCreacionId":            usuarioID,
	}
	var ultimo error
	for intento := 0; intento < intentosRegistroCargue; intento++ {
		var respuesta respuestaConData
		ok, _, err := PostCotizaciones(ctx, endpointCargueMasivo, cuerpo, &respuesta)
		if ok {
			return nil
		}
		ultimo = err
	}
	return errorSolicitud(http.StatusBadGateway, msgRegistrarCargue, ultimo)
}

// ResultadoCargue es lo que devuelve CargueMasivo. Estado es el código HTTP del
// cargue: 201 si todas las filas se crearon, 206 si alguna se rechazó y 502 si el
// registro no se confirmó. Registrado indica si el resumen quedó en cargue_masivo.
type ResultadoCargue struct {
	Estado     int
	Lote       ResultadoLote
	Registrado bool
}

// CargueMasivo rechaza una modificación antes de leer la plantilla y procesa
// únicamente la versión vigente en Borrador. Después registra el resumen en
// cargue_masivo.
//
// Los errores de validación, de versión (404 y 409) y de catálogos (502) se
// devuelven como error, sin crear ítems. Si el registro falla después de crear
// ítems, el resultado trae Estado 502 con el resumen completo y Registrado en
// falso.
func (s *DetalleSolicitudService) CargueMasivo(ctx context.Context, versionID int, contenido []byte,
	enlace string, usuarioID int) (ResultadoCargue, error) {
	if versionID <= 0 {
		return ResultadoCargue{}, errorSolicitud(http.StatusBadRequest, msgIDInvalido, nil)
	}
	if strings.TrimSpace(enlace) == "" {
		return ResultadoCargue{}, errorSolicitud(http.StatusBadRequest, msgEnlaceInvalido, nil)
	}
	if usuarioID <= 0 {
		return ResultadoCargue{}, errorSolicitud(http.StatusBadRequest, msgUsuarioCreacion, nil)
	}
	version, err := s.resolverVersionEscribible(ctx, versionID)
	if err != nil {
		return ResultadoCargue{}, err
	}
	if !version.hist.RegistroActual {
		return ResultadoCargue{}, errorSolicitud(http.StatusConflict, msgSolicitudNoBorrador, nil)
	}
	filas, err := leerPlantillaCargue(contenido)
	if err != nil {
		return ResultadoCargue{}, err
	}
	cat, err := s.cargarCatalogosCargue(ctx)
	if err != nil {
		return ResultadoCargue{}, err
	}
	lote, err := s.cargarItemsLote(ctx, versionID, filas, usuarioID, cat)
	if err != nil {
		if len(lote.Correctos) > 0 {
			// Se intenta registrar lo que sí se creó; el error original se devuelve.
			_ = registrarCargue(ctx, versionID, enlace, usuarioID, lote)
		}
		return ResultadoCargue{}, err
	}
	if err := registrarCargue(ctx, versionID, enlace, usuarioID, lote); err != nil {
		return ResultadoCargue{Estado: http.StatusBadGateway, Lote: lote, Registrado: false}, nil
	}
	return ResultadoCargue{Estado: estadoRespuestaLote(lote), Lote: lote, Registrado: true}, nil
}

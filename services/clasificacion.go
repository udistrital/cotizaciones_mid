package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Códigos del catálogo de clasificación de la solicitud. El tipo y los códigos
// vienen de la issue #90 (TIP_NEC_COT).
const (
	tipoCatalogoClasificacion   = "TIP_NEC_COT"
	codigoClasificacionBien     = "BIEN"
	codigoClasificacionServicio = "SERVICIO"
	codigoClasificacionMixta    = "BIENES_SERVICIOS"
)

// Mensajes públicos de la clasificación. No revelan host, puerto ni URL.
const (
	msgClasificacionNoConfigurada = "La clasificación de la solicitud no está configurada en Parámetros"
	msgConsultarClasificacion     = "No fue posible consultar la clasificación de la solicitud en Parámetros"
	msgActualizarClasificacion    = "No fue posible actualizar la clasificación de la solicitud de cotización"
	msgClasificacionConflicto     = "La solicitud de cotización cambió durante la actualización de su clasificación"
)

// intentosClasificacion es el número de lecturas completas que hace el recálculo
// antes de responder un conflicto de concurrencia.
const intentosClasificacion = 2

// limiteItemsClasificacion es el número máximo de relaciones que se leen para
// clasificar una versión. Si el CRUD devuelve más, el recálculo se detiene.
const limiteItemsClasificacion = 1000

// ClasificacionIDs contiene los Ids de Parámetros de la clasificación de la
// solicitud. Se resuelven por código y no se fijan en el código del MID.
type ClasificacionIDs struct {
	Bien     int
	Servicio int
	Mixta    int
}

// ResolvedorClasificacion obtiene los Ids de clasificación desde Parámetros.
type ResolvedorClasificacion struct {
	parametros ResolvedorEstado
}

// NewResolvedorClasificacion crea el resolvedor con el resolvedor de Parámetros
// que se comparte con el resto del MID.
func NewResolvedorClasificacion(parametros ResolvedorEstado) *ResolvedorClasificacion {
	return &ResolvedorClasificacion{parametros: parametros}
}

// Resolver devuelve los Ids de bien, servicio y mixta consultados por código
// dentro de TIP_NEC_COT.
//
// Devuelve un *SolicitudError con 500 si Parámetros no tiene alguno de los
// códigos, y con 502 si la consulta a Parámetros falla. No escribe en el CRUD.
func (r *ResolvedorClasificacion) Resolver(ctx context.Context) (ClasificacionIDs, error) {
	bien, err := r.resolverCodigo(ctx, codigoClasificacionBien)
	if err != nil {
		return ClasificacionIDs{}, err
	}
	servicio, err := r.resolverCodigo(ctx, codigoClasificacionServicio)
	if err != nil {
		return ClasificacionIDs{}, err
	}
	mixta, err := r.resolverCodigo(ctx, codigoClasificacionMixta)
	if err != nil {
		return ClasificacionIDs{}, err
	}
	return ClasificacionIDs{Bien: bien, Servicio: servicio, Mixta: mixta}, nil
}

// resolverCodigo traduce el fallo de Parámetros al error de dominio.
func (r *ResolvedorClasificacion) resolverCodigo(ctx context.Context, codigo string) (int, error) {
	if r.parametros == nil {
		return 0, errorSolicitud(http.StatusInternalServerError, msgClasificacionNoConfigurada,
			errors.New("resolvedor de Parámetros no configurado"))
	}
	id, err := r.parametros.ResolverPorCodigo(ctx, tipoCatalogoClasificacion, codigo)
	if err == nil {
		return id, nil
	}
	if errors.Is(err, errParametroNoEncontrado) {
		return 0, errorSolicitud(http.StatusInternalServerError, msgClasificacionNoConfigurada, err)
	}
	var consulta *errorConsultaParametro
	if errors.As(err, &consulta) {
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarClasificacion, err)
	}
	return 0, errorSolicitud(http.StatusInternalServerError, msgClasificacionNoConfigurada, err)
}

// calcularClasificacion aplica la regla de la clasificación a los tipos de los
// ítems activos de una versión.
//
// Sin ítems devuelve nil (NULL). Si todos los ítems son de bien devuelve el Id
// de bien; si todos son de servicio, el de servicio; si hay de ambos, el de
// mixta. Un tipo que no sea bien ni servicio devuelve error, porque la regla no
// lo puede clasificar.
func calcularClasificacion(tipos []int, ids ClasificacionIDs) (*int, error) {
	if len(tipos) == 0 {
		return nil, nil
	}
	bienes, servicios := 0, 0
	for _, tipo := range tipos {
		switch tipo {
		case ids.Bien:
			bienes++
		case ids.Servicio:
			servicios++
		default:
			return nil, fmt.Errorf("tipo de ítem %d fuera de la clasificación", tipo)
		}
	}
	var valor int
	switch {
	case servicios == 0:
		valor = ids.Bien
	case bienes == 0:
		valor = ids.Servicio
	default:
		valor = ids.Mixta
	}
	return &valor, nil
}

// recalcularClasificacion escribe en tipo_bien_servicio_id de la versión la
// clasificación de sus ítems activos.
//
// Cada intento lee la versión, lee los ítems activos, calcula la regla y vuelve
// a leer la versión. Si FechaModificacion cambió entre las dos lecturas de la
// versión, el intento se repite una vez. Si vuelve a cambiar, responde 409 sin
// escribir. El PUT envía el objeto completo de la versión leída.
//
// Devuelve 502 si el CRUD falla al leer o al escribir, y 502 también si el
// contexto se cancela antes del PUT. No revierte escrituras de ítems previas.
func (s *DetalleSolicitudService) recalcularClasificacion(ctx context.Context, versionID int, ids ClasificacionIDs) error {
	for intento := 1; intento <= intentosClasificacion; intento++ {
		antes, _, err := leerVersionRaw(ctx, versionID)
		if err != nil {
			return err
		}
		tipos, err := s.tiposItemsActivos(ctx, versionID)
		if err != nil {
			return err
		}
		valor, err := calcularClasificacion(tipos, ids)
		if err != nil {
			return errorSolicitud(http.StatusInternalServerError, msgActualizarClasificacion, err)
		}
		despues, _, err := leerVersionRaw(ctx, versionID)
		if err != nil {
			return err
		}
		if fechaModificacion(antes) != fechaModificacion(despues) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return errorSolicitud(http.StatusBadGateway, msgActualizarClasificacion, err)
		}
		antes["TipoBienServicioId"] = valorClasificacionJSON(valor)
		var respuesta respuestaConData
		ok, _, err := PutCotizaciones(ctx, endpointHistorial(versionID), antes, &respuesta)
		if !ok {
			return errorSolicitud(http.StatusBadGateway, msgActualizarClasificacion, err)
		}
		return nil
	}
	return errorSolicitud(http.StatusConflict, msgClasificacionConflicto, nil)
}

// tiposItemsActivos devuelve el tipo de cada ítem activo relacionado con la
// versión. Lee la relación activa y luego el ítem; un ítem inactivo se omite.
func (s *DetalleSolicitudService) tiposItemsActivos(ctx context.Context, versionID int) ([]int, error) {
	filtros := url.Values{
		"query": {fmt.Sprintf("MaestroId.Id:%d,Activo:true", versionID)},
		"limit": {strconv.Itoa(limiteItemsClasificacion)},
	}
	relaciones, err := listarRelacionesActivas(ctx, filtros)
	if err != nil {
		return nil, err
	}
	tipos := make([]int, 0, len(relaciones))
	for _, rel := range relaciones {
		if rel.DetalleId == nil || rel.DetalleId.Id <= 0 {
			return nil, errorSolicitud(http.StatusBadGateway, msgConsultarItems,
				fmt.Errorf("la relación %d no tiene DetalleId", rel.Id))
		}
		item, err := leerDetalle(ctx, rel.DetalleId.Id)
		if err != nil {
			return nil, err
		}
		if !item.Activo {
			continue
		}
		tipos = append(tipos, item.TipoBienServicioId)
	}
	return tipos, nil
}

// fechaModificacion devuelve el valor de FechaModificacion del objeto de la
// versión, o cadena vacía si no lo trae.
func fechaModificacion(campos map[string]json.RawMessage) string {
	return strings.TrimSpace(string(campos["FechaModificacion"]))
}

// valorClasificacionJSON convierte la clasificación en JSON: un número o null.
func valorClasificacionJSON(valor *int) json.RawMessage {
	if valor == nil {
		return json.RawMessage("null")
	}
	return json.RawMessage(strconv.Itoa(*valor))
}

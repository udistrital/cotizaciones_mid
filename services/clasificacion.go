package services

import (
	"context"
	"errors"
	"net/http"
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
)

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

package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/udistrital/cotizaciones_mid/models"
)

// motivoVersionNoBorrador es el motivo de las filas que no se crean porque la
// versión dejó de estar en Borrador durante el lote.
const motivoVersionNoBorrador = "la versión no está en Borrador"

// resultadoCreado es una fila aceptada. DetSolicitudCotizacionId es el
// identificador que ve el usuario; HistDetSolicitudCotizacionId es el del sistema.
type resultadoCreado struct {
	Idx                          int
	DetSolicitudCotizacionId     int
	HistDetSolicitudCotizacionId int
}

// resultadoRechazado es una fila que no se creó, con el motivo.
type resultadoRechazado struct {
	Idx   int
	Error string
}

// resultadoLote es el resumen de un lote: las filas creadas y las rechazadas.
type resultadoLote struct {
	Correctos []resultadoCreado
	Erroneos  []resultadoRechazado
}

// estadoRespuestaLote devuelve 201 si todas las filas se crearon, y 206 si alguna
// se rechazó, incluido el caso en que no se creó ninguna.
func estadoRespuestaLote(res resultadoLote) int {
	if len(res.Erroneos) == 0 {
		return http.StatusCreated
	}
	return http.StatusPartialContent
}

// cargarItemsLote crea las filas válidas como ítems de la versión en Borrador.
//
// La versión y los ítems activos se leen una vez. Cada fila válida recibe el
// siguiente DetSolicitudCotizacionId, a partir del máximo de la solicitud. Antes
// de cada alta se vuelve a comprobar el estado de la versión: si ya no está en
// Borrador, esa fila y las siguientes se rechazan. La clasificación se recalcula
// una sola vez al terminar, si se creó algún ítem.
//
// Las filas rechazadas no detienen el lote. Un fallo del CRUD devuelve el error
// junto con el resultado de las filas que ya se procesaron.
func (s *DetalleSolicitudService) cargarItemsLote(ctx context.Context, versionID int,
	filas []filaCargue, usuarioID int, cat catalogosCargue) (resultadoLote, error) {
	var res resultadoLote
	version, err := s.resolverVersionEscribible(ctx, versionID)
	if err != nil {
		return res, err
	}
	activos, err := s.itemsActivos(ctx, versionID)
	if err != nil {
		return res, err
	}
	if err := verificarItemsUnicos(activos); err != nil {
		return res, err
	}
	maximo, err := maximoDetSolicitudCotizacionId(ctx, version.mstID)
	if err != nil {
		return res, err
	}
	siguiente := maximo + 1
	fueraDeBorrador := false

	for _, fila := range filas {
		campos, motivo := validarFilaCargue(fila, cat)
		if motivo != "" {
			res.Erroneos = append(res.Erroneos, resultadoRechazado{Idx: fila.Idx, Error: motivo})
			continue
		}
		if !fueraDeBorrador {
			version, err = s.resolverVersionEscribible(ctx, versionID)
			switch {
			case err == nil:
			case codigoErrorSolicitud(err) == http.StatusConflict:
				fueraDeBorrador = true
			default:
				return res, err
			}
		}
		if fueraDeBorrador {
			res.Erroneos = append(res.Erroneos, resultadoRechazado{Idx: fila.Idx, Error: motivoVersionNoBorrador})
			continue
		}

		id := siguiente
		entrada := models.DetalleSolicitudRegistro{
			DetSolicitudCotizacionId: &id,
			UsuarioCreacionId:        &usuarioID,
			CamposDetalleSolicitud:   campos,
		}
		item, err := s.altaItem(ctx, versionID, version, activos, entrada, models.TipoRegistroCargueMasivo)
		if err != nil {
			return res, err
		}
		activos = append(activos, itemVersion{item: item})
		res.Correctos = append(res.Correctos, resultadoCreado{
			Idx:                          fila.Idx,
			DetSolicitudCotizacionId:     id,
			HistDetSolicitudCotizacionId: item.Id,
		})
		siguiente++
	}

	if len(res.Correctos) == 0 {
		return res, nil
	}
	if s.clasificacion == nil {
		return res, errorSolicitud(http.StatusInternalServerError, msgClasificacionNoConfigurada,
			fmt.Errorf("resolvedor de clasificación no configurado"))
	}
	ids, err := s.clasificacion.Resolver(ctx)
	if err != nil {
		return res, err
	}
	if err := s.recalcularClasificacion(ctx, versionID, ids); err != nil {
		return res, err
	}
	return res, nil
}

// codigoErrorSolicitud devuelve el código HTTP de un SolicitudError, o 0 si el
// error no lo es.
func codigoErrorSolicitud(err error) int {
	var solicitudErr *SolicitudError
	if errors.As(err, &solicitudErr) {
		return solicitudErr.StatusCode
	}
	return 0
}

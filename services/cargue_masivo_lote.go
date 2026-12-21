package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Motivos de las filas que no se crean por un fallo del CRUD. Son el texto que
// ve el usuario en Erróneos.
const (
	motivoVersionNoBorrador = "la versión no está en Borrador"
	motivoNoRegistrarItem   = "no fue posible registrar el ítem"
	motivoNoRelacionarItem  = "no fue posible relacionar el ítem con la versión"
	intentosRelacionItem    = 3
)

// ResultadoCreado es una fila aceptada. DetSolicitudCotizacionId es el
// identificador que ve el usuario; HistDetSolicitudCotizacionId es el del sistema.
type ResultadoCreado struct {
	Idx                          int `json:"Idx"`
	DetSolicitudCotizacionId     int `json:"DetSolicitudCotizacionId"`
	HistDetSolicitudCotizacionId int `json:"HistDetSolicitudCotizacionId"`
}

// ResultadoRechazado es una entrada de Erróneos: un error de una fila que no se
// creó. Columna es la letra del archivo, o "" en un motivo de lote. Valor es el
// texto de la celda, o nil si no se muestra.
type ResultadoRechazado struct {
	Idx     int     `json:"Idx"`
	Columna string  `json:"Columna"`
	Valor   *string `json:"Valor"`
	Error   string  `json:"Error"`
}

// ResultadoLote es el resumen de un lote. Su forma JSON es la que se guarda en
// cargue_masivo.respuesta y se devuelve en Data.
type ResultadoLote struct {
	Correctos []ResultadoCreado    `json:"Correctos"`
	Erroneos  []ResultadoRechazado `json:"Erróneos"`
}

// estadoRespuestaLote devuelve 201 si todas las filas se crearon, y 206 si alguna
// se rechazó, incluido el caso en que no se creó ninguna.
func estadoRespuestaLote(res ResultadoLote) int {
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
// Una fila cuyo ítem no se escribe va a Erróneos sin reintento. Una fila cuyo ítem
// se escribió pero cuya relación no se confirma va a Erróneos después de los
// reintentos de la relación. Ninguno de estos fallos detiene el lote. El error que
// devuelve la función es solo de lectura de la versión o de la clasificación.
func (s *DetalleSolicitudService) cargarItemsLote(ctx context.Context, versionID int,
	filas []filaCargue, usuarioID int, cat catalogosCargue) (ResultadoLote, error) {
	res := ResultadoLote{Correctos: []ResultadoCreado{}, Erroneos: []ResultadoRechazado{}}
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
		campos, errores := validarFilaCargue(fila, cat)
		if len(errores) > 0 {
			for _, e := range errores {
				res.Erroneos = append(res.Erroneos, ResultadoRechazado{
					Idx:     fila.Idx,
					Columna: fila.Columnas[e.Campo],
					Valor:   e.Valor,
					Error:   e.Motivo,
				})
			}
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
			res.Erroneos = append(res.Erroneos, ResultadoRechazado{Idx: fila.Idx, Error: motivoVersionNoBorrador})
			continue
		}

		id := siguiente
		entrada := models.DetalleSolicitudRegistro{
			DetSolicitudCotizacionId: &id,
			UsuarioCreacionId:        &usuarioID,
			CamposDetalleSolicitud:   campos,
		}
		item, err := s.crearItem(ctx, version.mstID, entrada, models.TipoRegistroCargueMasivo)
		if err != nil {
			res.Erroneos = append(res.Erroneos, ResultadoRechazado{Idx: fila.Idx, Error: motivoNoRegistrarItem})
			continue
		}
		siguiente++
		if err := relacionarItemConReintentos(ctx, versionID, item.Id, usuarioID); err != nil {
			res.Erroneos = append(res.Erroneos, ResultadoRechazado{Idx: fila.Idx, Error: motivoNoRelacionarItem})
			continue
		}
		res.Correctos = append(res.Correctos, ResultadoCreado{
			Idx:                          fila.Idx,
			DetSolicitudCotizacionId:     id,
			HistDetSolicitudCotizacionId: item.Id,
		})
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

// relacionarItemConReintentos relaciona el ítem con la versión, hasta
// intentosRelacionItem intentos en total. Antes de cada reintento consulta si la
// relación activa ya existe; si existe, la trata como creada, para no duplicarla
// cuando se pierde la respuesta del CRUD. Un intento cuya consulta falla cuenta
// como fallido y no escribe.
func relacionarItemConReintentos(ctx context.Context, versionID, itemID, usuarioID int) error {
	var ultimo error
	for intento := 1; intento <= intentosRelacionItem; intento++ {
		if intento > 1 {
			relaciones, err := relacionesDelItem(ctx, itemID)
			if err != nil {
				ultimo = err
				continue
			}
			if _, ok := relacionDeVersion(relaciones, versionID); ok {
				return nil
			}
		}
		err := crearRelacionItem(ctx, versionID, itemID, usuarioID)
		if err == nil {
			return nil
		}
		ultimo = err
	}
	return ultimo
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

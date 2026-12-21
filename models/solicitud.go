// Package models define los cuerpos que el MID recibe y devuelve. No son
// tablas: los registros pertenecen a los CRUD externos.
package models

// SolicitudCreacion es el cuerpo de POST /v1/solicitud. El paso 1 envía los
// datos de la necesidad; los campos del paso 2 son opcionales y se pueden
// enviar si el MF ya los tiene.
type SolicitudCreacion struct {
	UsuarioCreacionId        *int    `json:"UsuarioCreacionId"`
	ResponsableTerceroId     *int    `json:"ResponsableTerceroId"`
	Vigencia                 *int16  `json:"Vigencia"`
	UnidadEjecutoraId        *int    `json:"UnidadEjecutoraId"`
	NumeroNecesidad          *string `json:"NumeroNecesidad"`
	Titulo                   *string `json:"Titulo"`
	FechaApertura            *string `json:"FechaApertura"`
	FechaCierre              *string `json:"FechaCierre"`
	Objetivo                 *string `json:"Objetivo"`
	Requisitos               *string `json:"Requisitos"`
	Observaciones            *string `json:"Observaciones"`
	OrdenadorGastoId         *int    `json:"OrdenadorGastoId"`
	DependenciaSolicitanteId *int    `json:"DependenciaSolicitanteId"`
	JustificacionSeleccion   *string `json:"JustificacionSeleccion"`
	MedioPagoId              *int    `json:"MedioPagoId"`
	PlanAccion               *string `json:"PlanAccion"`
	MetodoSeleccionId        *int    `json:"MetodoSeleccionId"`
	DependenciaDestinoId     *int    `json:"DependenciaDestinoId"`
	TipoContratoId           *int    `json:"TipoContratoId"`
	CriterioSeleccion        *string `json:"CriterioSeleccion"`
	PlazoEjecucion           *string `json:"PlazoEjecucion"`
}

// SolicitudActualizacion es el cuerpo de PUT /v1/solicitud/{id}. Incluye los
// campos editables del paso 1 y del paso 2; los de solo lectura (Id,
// MstSolicitudCotizacionId, EstadoId, RegistroActual, Activo, FechaCreacion y
// UsuarioCreacionId) se conservan desde el registro almacenado o desde la ruta.
// El PUT es parcial: los campos omitidos conservan su valor.
type SolicitudActualizacion struct {
	UsuarioModificacionId    *int    `json:"UsuarioModificacionId"`
	ResponsableTerceroId     *int    `json:"ResponsableTerceroId"`
	Vigencia                 *int16  `json:"Vigencia"`
	UnidadEjecutoraId        *int    `json:"UnidadEjecutoraId"`
	NumeroNecesidad          *string `json:"NumeroNecesidad"`
	Titulo                   *string `json:"Titulo"`
	FechaApertura            *string `json:"FechaApertura"`
	FechaCierre              *string `json:"FechaCierre"`
	Objetivo                 *string `json:"Objetivo"`
	Requisitos               *string `json:"Requisitos"`
	Observaciones            *string `json:"Observaciones"`
	OrdenadorGastoId         *int    `json:"OrdenadorGastoId"`
	DependenciaSolicitanteId *int    `json:"DependenciaSolicitanteId"`
	JustificacionSeleccion   *string `json:"JustificacionSeleccion"`
	MedioPagoId              *int    `json:"MedioPagoId"`
	PlanAccion               *string `json:"PlanAccion"`
	MetodoSeleccionId        *int    `json:"MetodoSeleccionId"`
	DependenciaDestinoId     *int    `json:"DependenciaDestinoId"`
	TipoContratoId           *int    `json:"TipoContratoId"`
	CriterioSeleccion        *string `json:"CriterioSeleccion"`
	PlazoEjecucion           *string `json:"PlazoEjecucion"`
}

// SolicitudCancelacion es el cuerpo de POST /v1/solicitud/cancelar/{id}.
// Cancela una versión en estado Borrador y registra la justificación en el
// historial de estados.
// SolicitudModificacion es el cuerpo de POST /v1/solicitud/modificar/{idMst}.
// UsuarioCreacionId es el usuario que abre la modificación y es obligatorio.
type SolicitudModificacion struct {
	UsuarioCreacionId *int `json:"UsuarioCreacionId"`
}

type SolicitudCancelacion struct {
	UsuarioModificacionId *int    `json:"UsuarioModificacionId"`
	Justificacion         *string `json:"Justificacion"`
}

// SolicitudData es el contenido de Data en las respuestas del MID.
// Id es el identificador de la versión (hist_mst_solicitud_cotizacion.id) y
// SolicitudId el de la raíz (mst_solicitud_cotizacion.id). VersionId se
// conserva como alias de Id para no romper consumidores anteriores.
// MaxDetSolicitudCotizacionId solo aparece en la recarga de una versión: es el
// mayor DetSolicitudCotizacionId de los ítems de la solicitud, y 0 si no tiene.
type SolicitudData struct {
	Id                          int                   `json:"Id"`
	SolicitudId                 int                   `json:"SolicitudId"`
	VersionId                   *int                  `json:"VersionId"`
	EstadoId                    int                   `json:"EstadoId"`
	Estado                      string                `json:"Estado"`
	Solicitud                   map[string]any        `json:"Solicitud,omitempty"`
	MaxDetSolicitudCotizacionId *int                  `json:"MaxDetSolicitudCotizacionId,omitempty"`
	Detalle                     *SolicitudDetalleData `json:"Detalle,omitempty"`
}

package models

// CambioEstadoEntrada es el cuerpo que el MF envía para cambiar el estado de
// una solicitud de cotización.
type CambioEstadoEntrada struct {
	// Accion es la decisión que se ejecuta: ENVIAR, CANCELAR,
	// SOLICITAR_MODIFICACION, ENVIAR_A_REVISION, APROBAR_MODIFICACION,
	// RECHAZAR_MODIFICACION, ENVIAR_SUGERENCIA, ADJUDICAR,
	// RATIFICAR_ADJUDICACION o REVERTIR_ADJUDICACION. Las del sistema
	// (CERRAR_RECEPCION, DECLARAR_DESIERTA...) se rechazan.
	Accion string `json:"Accion"`
	// EstadoActualId es el estado que el usuario ve en pantalla. Si en la base
	// ya es otro, el cambio se rechaza: evita decisiones duplicadas o tomadas
	// sobre información desactualizada.
	EstadoActualId int `json:"EstadoActualId"`
	// Justificacion es el motivo de la decisión. Es obligatorio en las
	// transiciones que así lo definen.
	Justificacion string `json:"Justificacion"`
}

// EstadoSolicitud identifica un estado de la solicitud por su Id y su código
// en Parámetros (EST_SOL_COT).
type EstadoSolicitud struct {
	Id     int    `json:"Id"`
	Codigo string `json:"Codigo"`
}

// CambioEstado es la trazabilidad del cambio que el MID devuelve al MF.
type CambioEstado struct {
	// SolicitudId es el Id de mst_solicitud_cotizacion.
	SolicitudId int `json:"SolicitudId"`
	// VersionId es el Id de la versión (hist_mst_solicitud_cotizacion) cuyo
	// estado cambió.
	VersionId            int             `json:"VersionId"`
	Accion               string          `json:"Accion"`
	EstadoAnterior       EstadoSolicitud `json:"EstadoAnterior"`
	EstadoNuevo          EstadoSolicitud `json:"EstadoNuevo"`
	ResponsableTerceroId int             `json:"ResponsableTerceroId"`
	Justificacion        string          `json:"Justificacion"`
	// Fecha es la fecha del registro en el historial de estados, tal como la
	// devuelve el CRUD.
	Fecha string `json:"Fecha"`
}

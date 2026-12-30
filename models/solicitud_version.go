package models

// VersionSolicitudResumen identifica una versión activa de una solicitud de
// cotización dentro del historial de versiones.
type VersionSolicitudResumen struct {
	// VersionId es el Id de hist_mst_solicitud_cotizacion.
	VersionId int `json:"VersionId"`
	// Numero es la posición cronológica de la versión dentro de la solicitud,
	// empezando en 1 para la versión original.
	Numero       int    `json:"Numero"`
	EstadoId     int    `json:"EstadoId"`
	Estado       string `json:"Estado"`
	EstadoNombre string `json:"EstadoNombre"`
	// Vigente indica si la versión es la registrada como actual (RegistroActual).
	Vigente           bool    `json:"Vigente"`
	AnteriorId        *int    `json:"AnteriorId"`
	FechaCreacion     *string `json:"FechaCreacion"`
	FechaModificacion *string `json:"FechaModificacion"`
	UsuarioCreacionId *int    `json:"UsuarioCreacionId"`
	UsuarioNombre     string  `json:"UsuarioNombre"`
}

// SolicitudVersiones es la respuesta del listado de versiones de una
// solicitud de cotización.
type SolicitudVersiones struct {
	SolicitudId     int                       `json:"SolicitudId"`
	VersionActualId int                       `json:"VersionActualId"`
	Total           int                       `json:"Total"`
	Versiones       []VersionSolicitudResumen `json:"Versiones"`
}

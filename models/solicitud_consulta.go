package models

// FiltroSolicitudes son los filtros opcionales del listado de solicitudes.
type FiltroSolicitudes struct {
	// Vigencia filtra por año (0 = todas).
	Vigencia int
	// Estado filtra por código del estado en Parámetros, por ejemplo
	// BORRADOR ("" = todos).
	Estado string
	// Busqueda filtra por texto contenido en el título ("" = sin filtro).
	Busqueda string
	// SolicitudId filtra por el Id de mst_solicitud_cotizacion (0 = todas).
	// Lo usa el detalle del MF para cargar una sola solicitud.
	SolicitudId int
	// Numero filtra por el número exacto de la solicitud, por ejemplo
	// SOL-2026-0042 ("" = sin filtro).
	Numero string
	// Limit es el tamaño de la página y Offset el número de registros que se
	// saltan.
	Limit  int
	Offset int
}

// SolicitudResumen es una fila del listado: la versión vigente de una
// solicitud de cotización.
type SolicitudResumen struct {
	// SolicitudId es el Id de mst_solicitud_cotizacion: el que usa el cambio
	// de estado y los documentos requeridos.
	SolicitudId int `json:"SolicitudId"`
	// VersionId es el Id de la versión vigente (hist_mst_solicitud_cotizacion):
	// el que usan los endpoints de la solicitud y de sus ítems.
	VersionId int `json:"VersionId"`
	// NumeroVersion es la posición cronológica de la versión vigente dentro
	// de la solicitud (1 = original).
	NumeroVersion int `json:"NumeroVersion"`
	// CantidadVersiones es el total de versiones activas de la solicitud.
	CantidadVersiones int     `json:"CantidadVersiones"`
	NumeroSolicitud   *string `json:"NumeroSolicitud"`
	Vigencia          *int    `json:"Vigencia"`
	Titulo            *string `json:"Titulo"`
	// FechaApertura y FechaCierre tienen el formato AAAA-MM-DD; null si aún
	// no se definen.
	FechaApertura *string `json:"FechaApertura"`
	FechaCierre   *string `json:"FechaCierre"`
	// EstadoId es el Id del estado en Parámetros y EstadoCodigo su código
	// (BORRADOR_COT, ENVIADA_PROV_COT...). Solo se listan los estados de la
	// máquina de estados.
	EstadoId                 int    `json:"EstadoId"`
	EstadoCodigo             string `json:"EstadoCodigo"`
	UnidadEjecutoraId        *int   `json:"UnidadEjecutoraId"`
	DependenciaSolicitanteId *int   `json:"DependenciaSolicitanteId"`
	OrdenadorGastoId         *int   `json:"OrdenadorGastoId"`
	// FechaModificacion es la última modificación de la versión, tal como la
	// devuelve el CRUD.
	FechaModificacion string `json:"FechaModificacion"`
}

// ListadoSolicitudes es una página del listado y el total de solicitudes que
// cumplen los filtros (antes de paginar).
type ListadoSolicitudes struct {
	Solicitudes []SolicitudResumen `json:"Solicitudes"`
	Total       int                `json:"Total"`
}

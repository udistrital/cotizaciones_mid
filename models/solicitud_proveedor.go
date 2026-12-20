package models

// SolicitudListadoProveedorItem es una fila de la bandeja del proveedor.
// Id es el de la versión vigente de la solicitud y SolicitudId el de la raíz.
// EstadoId/Estado corresponden a la solicitud (EST_SOL_COT); EstadoPostulacionId
// y EstadoPostulacion corresponden al estado de participación del proveedor,
// con el catálogo EST_POST_COT cuando esté disponible o con el código
// provisional de la máquina de estados.
type SolicitudListadoProveedorItem struct {
	Id                       int     `json:"Id"`
	SolicitudId              int     `json:"SolicitudId"`
	InvitacionId             int     `json:"InvitacionId"`
	ProveedorId              int     `json:"ProveedorId"`
	NumeroSolicitud          *string `json:"NumeroSolicitud"`
	Vigencia                 *int16  `json:"Vigencia"`
	UnidadEjecutoraId        *int    `json:"UnidadEjecutoraId"`
	Titulo                   *string `json:"Titulo"`
	FechaApertura            *string `json:"FechaApertura"`
	FechaCierre              *string `json:"FechaCierre"`
	DependenciaSolicitanteId *int    `json:"DependenciaSolicitanteId"`
	OrdenadorGastoId         *int    `json:"OrdenadorGastoId"`
	TipoBienServicioId       *int    `json:"TipoBienServicioId"`
	Tipo                     string  `json:"Tipo"`
	EstadoId                 int     `json:"EstadoId"`
	Estado                   string  `json:"Estado"`
	EstadoPostulacionId      int     `json:"EstadoPostulacionId"`
	EstadoPostulacion        string  `json:"EstadoPostulacion"`
	FechaAdjudicacion        *string `json:"FechaAdjudicacion,omitempty"`
	FechaLimiteObservaciones *string `json:"FechaLimiteObservaciones,omitempty"`
	FechaModificacion        *string `json:"FechaModificacion,omitempty"`
}

// SolicitudListadoProveedorData es el contenido de Data en la respuesta del
// listado paginado del proveedor.
type SolicitudListadoProveedorData struct {
	Total         int64                           `json:"Total"`
	Pagina        int                             `json:"Pagina"`
	TamanioPagina int                             `json:"TamanioPagina"`
	Conteos       map[string]int64                `json:"Conteos"`
	Data          []SolicitudListadoProveedorItem `json:"Data"`
}

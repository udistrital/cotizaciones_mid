package models

// SolicitudListadoItem es una fila del listado de solicitudes de cotización.
// Id es el identificador de la versión (hist_mst_solicitud_cotizacion.id) y
// SolicitudId el de la raíz (mst_solicitud_cotizacion.id). Tipo y Estado son
// los códigos de los catálogos TIP_NEC_COT y EST_SOL_COT; se incluyen también
// los Ids crudos para que el MF pueda resolver etiquetas con su copia del
// catálogo.
type SolicitudListadoItem struct {
	Id          int `json:"Id"`
	SolicitudId int `json:"SolicitudId"`
	// NumeroVersion es la posición cronológica de la versión vigente dentro
	// de la solicitud (1 = original).
	NumeroVersion int `json:"NumeroVersion"`
	// CantidadVersiones es el total de versiones activas de la solicitud.
	CantidadVersiones        int     `json:"CantidadVersiones"`
	NumeroSolicitud          *string `json:"NumeroSolicitud"`
	Vigencia                 *int16  `json:"Vigencia"`
	UnidadEjecutoraId        *int    `json:"UnidadEjecutoraId"`
	Titulo                   *string `json:"Titulo"`
	FechaApertura            *string `json:"FechaApertura"`
	FechaCierre              *string `json:"FechaCierre"`
	DependenciaSolicitanteId *int    `json:"DependenciaSolicitanteId"`
	TipoBienServicioId       *int    `json:"TipoBienServicioId"`
	Tipo                     string  `json:"Tipo"`
	EstadoId                 int     `json:"EstadoId"`
	Estado                   string  `json:"Estado"`
	FechaModificacion        *string `json:"FechaModificacion,omitempty"`
}

// SolicitudListadoData es el contenido de Data en la respuesta del listado.
// Data contiene solo la página solicitada; Total es el número de versiones que
// cumplen la visibilidad y los filtros antes de paginar.
type SolicitudListadoData struct {
	Total         int64                  `json:"Total"`
	Pagina        int                    `json:"Pagina"`
	TamanioPagina int                    `json:"TamanioPagina"`
	Data          []SolicitudListadoItem `json:"Data"`
}

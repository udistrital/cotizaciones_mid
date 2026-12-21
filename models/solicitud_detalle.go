package models

// SolicitudDetalleData es el contenido ensamblado de la consulta getOne de una
// versión de solicitud. Reúne la cabecera funcional, las relaciones persistidas
// y los nombres/códigos resueltos desde Parámetros y Terceros. Es de solo
// lectura.
type SolicitudDetalleData struct {
	Id                        int                            `json:"Id"`
	SolicitudId               int                            `json:"SolicitudId"`
	VersionId                 int                            `json:"VersionId"`
	NumeroSolicitud           *string                        `json:"NumeroSolicitud"`
	Vigencia                  *int16                         `json:"Vigencia"`
	Consecutivo               *int                           `json:"Consecutivo"`
	FechaProcesamiento        *string                        `json:"FechaProcesamiento"`
	EstadoId                  int                            `json:"EstadoId"`
	Estado                    string                         `json:"Estado"`
	EstadoNombre              string                         `json:"EstadoNombre"`
	UnidadEjecutoraId         *int                           `json:"UnidadEjecutoraId"`
	UnidadEjecutoraNombre     string                         `json:"UnidadEjecutoraNombre"`
	TipoBienServicioId        *int                           `json:"TipoBienServicioId"`
	Tipo                      string                         `json:"Tipo"`
	TipoNombre                string                         `json:"TipoNombre"`
	Titulo                    *string                        `json:"Titulo"`
	FechaApertura             *string                        `json:"FechaApertura"`
	FechaCierre               *string                        `json:"FechaCierre"`
	Objetivo                  *string                        `json:"Objetivo"`
	Requisitos                *string                        `json:"Requisitos"`
	Observaciones             *string                        `json:"Observaciones"`
	OrdenadorGastoId          *int                           `json:"OrdenadorGastoId"`
	OrdenadorGastoNombre      string                         `json:"OrdenadorGastoNombre"`
	DependenciaSolicitanteId  *int                           `json:"DependenciaSolicitanteId"`
	DependenciaDestinoId      *int                           `json:"DependenciaDestinoId"`
	JustificacionSeleccion    *string                        `json:"JustificacionSeleccion"`
	MedioPagoId               *int                           `json:"MedioPagoId"`
	MedioPago                 string                         `json:"MedioPago"`
	MedioPagoNombre           string                         `json:"MedioPagoNombre"`
	PlanAccion                *string                        `json:"PlanAccion"`
	ResponsableTerceroId      *int                           `json:"ResponsableTerceroId"`
	ResponsableTerceroNombre  string                         `json:"ResponsableTerceroNombre"`
	MetodoSeleccionId         *int                           `json:"MetodoSeleccionId"`
	MetodoSeleccion           string                         `json:"MetodoSeleccion"`
	MetodoSeleccionNombre     string                         `json:"MetodoSeleccionNombre"`
	NumeroNecesidad           *float64                       `json:"NumeroNecesidad"`
	TipoContratoId            *int                           `json:"TipoContratoId"`
	TipoContrato              string                         `json:"TipoContrato"`
	TipoContratoNombre        string                         `json:"TipoContratoNombre"`
	CriterioSeleccion         *string                        `json:"CriterioSeleccion"`
	PlazoEjecucion            *string                        `json:"PlazoEjecucion"`
	RegistroActual            bool                           `json:"RegistroActual"`
	AnteriorId                *int                           `json:"AnteriorId"`
	Activo                    bool                           `json:"Activo"`
	FechaCreacion             *string                        `json:"FechaCreacion"`
	UsuarioCreacionId         *int                           `json:"UsuarioCreacionId"`
	UsuarioCreacionNombre     string                         `json:"UsuarioCreacionNombre"`
	FechaModificacion         *string                        `json:"FechaModificacion"`
	UsuarioModificacionId     *int                           `json:"UsuarioModificacionId"`
	UsuarioModificacionNombre string                         `json:"UsuarioModificacionNombre"`
	Items                     []ItemSolicitudDetalle         `json:"Items"`
	FormasPago                []FormaPagoSolicitud           `json:"FormasPago"`
	ActividadesEconomicas     []ActividadEconomicaSolicitud  `json:"ActividadesEconomicas"`
	NucleosBasicos            []NucleoBasicoSolicitud        `json:"NucleosBasicos"`
	DocumentosRequeridos      []DocumentoRequeridoSolicitud  `json:"DocumentosRequeridos"`
	Documentos                []DocumentoSolicitudReferencia `json:"Documentos"`
	Historial                 []EventoEstadoSolicitud        `json:"Historial"`
}

// ItemSolicitudDetalle es un ítem activo de la versión con su tipo y unidad
// resueltos desde Parámetros.
type ItemSolicitudDetalle struct {
	Id                       int     `json:"Id"`
	DetSolicitudCotizacionId int     `json:"DetSolicitudCotizacionId"`
	Nombre                   string  `json:"Nombre"`
	Descripcion              string  `json:"Descripcion"`
	TipoBienServicioId       int     `json:"TipoBienServicioId"`
	Tipo                     string  `json:"Tipo"`
	TipoNombre               string  `json:"TipoNombre"`
	UnidadMedidaId           int     `json:"UnidadMedidaId"`
	UnidadMedida             string  `json:"UnidadMedida"`
	UnidadMedidaNombre       string  `json:"UnidadMedidaNombre"`
	Cantidad                 float64 `json:"Cantidad"`
	RegistroActual           bool    `json:"RegistroActual"`
	TipoRegistro             string  `json:"TipoRegistro"`
	Activo                   bool    `json:"Activo"`
}

// FormaPagoSolicitud es una fila activa del plan de pagos de la solicitud.
type FormaPagoSolicitud struct {
	Id                  int     `json:"Id"`
	TipoFormaPagoId     int     `json:"TipoFormaPagoId"`
	TipoFormaPago       string  `json:"TipoFormaPago"`
	TipoFormaPagoNombre string  `json:"TipoFormaPagoNombre"`
	Condicion           string  `json:"Condicion"`
	PorcentajePago      float64 `json:"PorcentajePago"`
	Activo              bool    `json:"Activo"`
}

// ActividadEconomicaSolicitud es una actividad CIIU vinculada a la solicitud.
type ActividadEconomicaSolicitud struct {
	Id                   int    `json:"Id"`
	ActividadEconomicaId int    `json:"ActividadEconomicaId"`
	Codigo               string `json:"Codigo"`
	Nombre               string `json:"Nombre"`
	Activo               bool   `json:"Activo"`
}

// NucleoBasicoSolicitud es un núcleo básico de conocimiento SNIES vinculado.
type NucleoBasicoSolicitud struct {
	Id             int    `json:"Id"`
	NucleoBasicoId int    `json:"NucleoBasicoId"`
	Codigo         string `json:"Codigo"`
	Nombre         string `json:"Nombre"`
	Activo         bool   `json:"Activo"`
}

// DocumentoRequeridoSolicitud es un documento requerido activo de la solicitud
// con su tipo documental enriquecido.
type DocumentoRequeridoSolicitud struct {
	Id                  int    `json:"Id"`
	TipoDocumentoId     int    `json:"TipoDocumentoId"`
	TipoDocumento       string `json:"TipoDocumento"`
	TipoDocumentoNombre string `json:"TipoDocumentoNombre"`
	Descripcion         string `json:"Descripcion"`
	Obligatorio         bool   `json:"Obligatorio"`
	Activo              bool   `json:"Activo"`
}

// DocumentoSolicitudReferencia es una referencia documental asociada a la
// solicitud raíz. No incluye el binario; el nombre y tipo vienen del CRUD.
type DocumentoSolicitudReferencia struct {
	Id                  int     `json:"Id"`
	DocumentoId         int     `json:"DocumentoId"`
	Nombre              *string `json:"Nombre"`
	Enlace              string  `json:"Enlace"`
	TipoDocumentoId     int     `json:"TipoDocumentoId"`
	TipoDocumento       string  `json:"TipoDocumento"`
	TipoDocumentoNombre string  `json:"TipoDocumentoNombre"`
	FechaCreacion       *string `json:"FechaCreacion"`
	UsuarioCreacionId   *int    `json:"UsuarioCreacionId"`
	Activo              bool    `json:"Activo"`
}

// EventoEstadoSolicitud es una fila del historial de estados de la versión.
type EventoEstadoSolicitud struct {
	Id                       int     `json:"Id"`
	EstadoHistId             int     `json:"EstadoHistId"`
	EstadoHist               string  `json:"EstadoHist"`
	EstadoHistNombre         string  `json:"EstadoHistNombre"`
	ResponsableTerceroId     int     `json:"ResponsableTerceroId"`
	ResponsableTerceroNombre string  `json:"ResponsableTerceroNombre"`
	Justificacion            string  `json:"Justificacion"`
	FechaCreacion            *string `json:"FechaCreacion"`
	UsuarioCreacionId        *int    `json:"UsuarioCreacionId"`
	Activo                   bool    `json:"Activo"`
}

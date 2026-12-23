package models

// TotalesOferta son los valores de una versión de la oferta. Los calcula el
// MID a partir de los ítems cotizados y de las cantidades de la solicitud.
type TotalesOferta struct {
	Subtotal float64 `json:"Subtotal"`
	Iva      float64 `json:"Iva"`
	Total    float64 `json:"Total"`
}

// ResumenOferta resume la versión vigente de la oferta de un proveedor, para
// el tablero de oferentes.
type ResumenOferta struct {
	// Id es el de mst_cotizacion.
	Id int `json:"Id"`
	// VersionId es el de la versión vigente (hist_mst_cotizacion).
	VersionId int `json:"VersionId"`
	// NumeroVersion es la posición de la versión vigente al ordenar las
	// versiones por fecha de envío (1, 2, …).
	NumeroVersion     int           `json:"NumeroVersion"`
	CantidadVersiones int           `json:"CantidadVersiones"`
	FechaEnvio        string        `json:"FechaEnvio"`
	FechaVencimiento  string        `json:"FechaVencimiento"`
	ItemsCotizados    int           `json:"ItemsCotizados"`
	ItemsSolicitud    int           `json:"ItemsSolicitud"`
	Documentos        int           `json:"Documentos"`
	Totales           TotalesOferta `json:"Totales"`
	// EstadoId y EstadoCodigo son el estado de la postulación (EST_POST_COT)
	// de la versión vigente.
	EstadoId     int    `json:"EstadoId"`
	EstadoCodigo string `json:"EstadoCodigo"`
}

// InvitacionOferta es una fila del listado: un proveedor invitado a la
// solicitud y, si la envió, su oferta. Antes del cierre (RN-29) TieneOferta y
// Oferta van en null.
type InvitacionOferta struct {
	// InvitacionId es el de rel_solicitud_cotizacion_proveedor.
	InvitacionId    int            `json:"InvitacionId"`
	ProveedorId     int            `json:"ProveedorId"`
	FechaInvitacion string         `json:"FechaInvitacion"`
	TieneOferta     *bool          `json:"TieneOferta"`
	Oferta          *ResumenOferta `json:"Oferta"`
}

// ConteosOfertas resume el listado. ConOferta y SinOferta van en null antes
// del cierre, porque revelan quién respondió.
type ConteosOfertas struct {
	Invitados int  `json:"Invitados"`
	ConOferta *int `json:"ConOferta"`
	SinOferta *int `json:"SinOferta"`
}

// ListadoOfertas es la respuesta de GET /v1/solicitud/oferta/:idSolicitud.
type ListadoOfertas struct {
	SolicitudId int `json:"SolicitudId"`
	// OfertasVisibles es false antes del cierre de la solicitud (RN-29).
	OfertasVisibles bool               `json:"OfertasVisibles"`
	Conteos         ConteosOfertas     `json:"Conteos"`
	Invitaciones    []InvitacionOferta `json:"Invitaciones"`
}

// VersionOferta es una versión de la oferta (hist_mst_cotizacion).
type VersionOferta struct {
	Id int `json:"Id"`
	// Numero es la posición de la versión al ordenarlas por fecha de envío.
	Numero             int     `json:"Numero"`
	Vigente            bool    `json:"Vigente"`
	AnteriorId         *int    `json:"AnteriorId"`
	FechaEnvio         string  `json:"FechaEnvio"`
	FechaVencimiento   string  `json:"FechaVencimiento"`
	Descripcion        *string `json:"Descripcion"`
	InformacionEntrega *string `json:"InformacionEntrega"`
	Descuentos         *string `json:"Descuentos"`
	Observaciones      *string `json:"Observaciones"`
	SoporteCotizacion  string  `json:"SoporteCotizacion"`
	// EstadoId y EstadoCodigo son el estado de la postulación (EST_POST_COT)
	// de la versión. EstadoCodigo va vacío si el Id no está en el catálogo.
	EstadoId     int    `json:"EstadoId"`
	EstadoCodigo string `json:"EstadoCodigo"`
}

// VersionResumen identifica una versión en la lista de versiones.
type VersionResumen struct {
	Id         int    `json:"Id"`
	Numero     int    `json:"Numero"`
	FechaEnvio string `json:"FechaEnvio"`
	Vigente    bool   `json:"Vigente"`
}

// ItemOferta es un ítem cotizado, con el nombre y la cantidad del ítem de la
// solicitud. Cotizado es false cuando el proveedor no le puso valor.
type ItemOferta struct {
	Id                       int      `json:"Id"`
	DetCotizacionId          int      `json:"DetCotizacionId"`
	DetSolicitudCotizacionId int      `json:"DetSolicitudCotizacionId"`
	Nombre                   string   `json:"Nombre"`
	Descripcion              string   `json:"Descripcion"`
	Cantidad                 float64  `json:"Cantidad"`
	UnidadMedidaId           int      `json:"UnidadMedidaId"`
	ValorUnitario            *float64 `json:"ValorUnitario"`
	Iva                      float64  `json:"Iva"`
	FichaTecnica             string   `json:"FichaTecnica"`
	Cotizado                 bool     `json:"Cotizado"`
	Subtotal                 float64  `json:"Subtotal"`
	ValorIva                 float64  `json:"ValorIva"`
	Total                    float64  `json:"Total"`
}

// DocumentoOferta es un documento aportado con la oferta, con los datos del
// documento requerido al que responde.
type DocumentoOferta struct {
	Id                   int    `json:"Id"`
	DocumentoRequeridoId int    `json:"DocumentoRequeridoId"`
	Descripcion          string `json:"Descripcion"`
	Obligatorio          bool   `json:"Obligatorio"`
	DocumentoId          int    `json:"DocumentoId"`
	TipoDocumentoId      int    `json:"TipoDocumentoId"`
	// Nombre es el nombre original del archivo (documento.nombre, #109);
	// null si no se guardó.
	Nombre        *string `json:"Nombre"`
	Enlace        string  `json:"Enlace"`
	FechaCreacion string  `json:"FechaCreacion"`
}

// OfertaDetalle es la respuesta de
// GET /v1/solicitud/oferta/:idSolicitud/:idProveedor.
type OfertaDetalle struct {
	// Id es el de mst_cotizacion.
	Id           int               `json:"Id"`
	SolicitudId  int               `json:"SolicitudId"`
	ProveedorId  int               `json:"ProveedorId"`
	InvitacionId int               `json:"InvitacionId"`
	Version      VersionOferta     `json:"Version"`
	Versiones    []VersionResumen  `json:"Versiones"`
	Items        []ItemOferta      `json:"Items"`
	Totales      TotalesOferta     `json:"Totales"`
	Documentos   []DocumentoOferta `json:"Documentos"`
}

// OfertaRegistro es el cuerpo de POST /v1/solicitud/oferta/:idSolicitud. El
// proveedor no viaja en el cuerpo: se toma de la sesión. Los campos son
// punteros para distinguir "no enviado" de un valor vacío.
type OfertaRegistro struct {
	// FechaVencimiento es el último día de validez de la oferta (AAAA-MM-DD).
	FechaVencimiento   *string `json:"FechaVencimiento"`
	Descripcion        *string `json:"Descripcion"`
	InformacionEntrega *string `json:"InformacionEntrega"`
	Descuentos         *string `json:"Descuentos"`
	Observaciones      *string `json:"Observaciones"`
	// SoporteCotizacion es el uuid del documento de soporte, ya cargado en el
	// gestor documental.
	SoporteCotizacion *string `json:"SoporteCotizacion"`
	// Items son los ítems cotizados. Los ítems de la solicitud que no vienen
	// quedan sin cotizar (oferta parcial).
	Items []ItemOfertaRegistro `json:"Items"`
	// Documentos son las referencias a los documentos requeridos, ya cargados
	// en el gestor documental.
	Documentos []DocumentoOfertaRegistro `json:"Documentos"`
}

// ItemOfertaRegistro es un ítem cotizado de la oferta.
type ItemOfertaRegistro struct {
	// DetSolicitudCotizacionId es el ítem de la solicitud que se cotiza.
	DetSolicitudCotizacionId *int     `json:"DetSolicitudCotizacionId"`
	ValorUnitario            *float64 `json:"ValorUnitario"`
	// Iva es la tasa entre 0 y 1 (0.19 = 19 %).
	Iva          *float64 `json:"Iva"`
	FichaTecnica *string  `json:"FichaTecnica"`
}

// DocumentoOfertaRegistro es la referencia a un documento que responde a un
// documento requerido de la solicitud. El archivo se carga aparte; aquí solo
// se guarda su enlace.
type DocumentoOfertaRegistro struct {
	DocumentoRequeridoId *int    `json:"DocumentoRequeridoId"`
	Enlace               *string `json:"Enlace"`
	// Nombre es opcional: el nombre original del archivo (documento.nombre).
	Nombre *string `json:"Nombre"`
}

// OfertaActualizacion es el cuerpo de PUT /v1/solicitud/oferta/:idSolicitud:
// el ajuste de la oferta después de una modificación aprobada de la solicitud
// (PENDIENTE_AJUSTE → AJUSTE_CONFIRMADO en la máquina de postulación). Crea
// una versión nueva de la oferta; la anterior queda en el historial.
//
// Hay dos formas:
//   - Reconfirmar: true y ningún otro campo. La nueva versión mantiene los
//     datos, los ítems todavía vigentes en la solicitud y los documentos.
//   - Los mismos campos del registro, con la oferta completa. Documentos es
//     opcional: si no viene se conservan los documentos de la oferta; si
//     viene, reemplaza los documentos de los requeridos que incluye.
type OfertaActualizacion struct {
	Reconfirmar bool `json:"Reconfirmar"`
	OfertaRegistro
}

// CambioEstadoOfertaEntrada es el cuerpo de
// POST /v1/solicitud/oferta/estado/:idSolicitud. El proveedor se toma de la
// sesión.
type CambioEstadoOfertaEntrada struct {
	// Accion es la acción que se ejecuta. Por ahora solo ENVIAR: pasa la
	// oferta de APLICANDO_POST a OFERTA_ENVIADA_POST.
	Accion string `json:"Accion"`
	// Justificacion es opcional; si no viene se registra un motivo por
	// defecto en el historial de estados de la oferta.
	Justificacion string `json:"Justificacion"`
}

// EstadoOferta es un estado de la postulación: su Id en Parámetros y su
// código.
type EstadoOferta struct {
	Id     int    `json:"Id"`
	Codigo string `json:"Codigo"`
}

// CambioEstadoOferta es la respuesta del cambio de estado de la oferta.
type CambioEstadoOferta struct {
	SolicitudId int `json:"SolicitudId"`
	// OfertaId es el de mst_cotizacion y VersionId el de la versión
	// (hist_mst_cotizacion) cuyo estado cambió.
	OfertaId             int          `json:"OfertaId"`
	VersionId            int          `json:"VersionId"`
	Accion               string       `json:"Accion"`
	EstadoAnterior       EstadoOferta `json:"EstadoAnterior"`
	EstadoNuevo          EstadoOferta `json:"EstadoNuevo"`
	ResponsableTerceroId int          `json:"ResponsableTerceroId"`
	Justificacion        string       `json:"Justificacion"`
	// FechaEnvio es la nueva fecha de envío de la versión.
	FechaEnvio string `json:"FechaEnvio"`
}

package models

import "encoding/json"

// CamposDetalleSolicitud son los campos editables de un ítem de la solicitud,
// comunes al registro (POST) y a la edición (PUT). Los punteros distinguen un
// campo omitido de un valor cero. Nombre y Descripcion son obligatorios y no
// pueden quedar vacíos ni solo con espacios, como exige el CRUD.
type CamposDetalleSolicitud struct {
	Nombre             *string         `json:"Nombre"`
	Descripcion        *string         `json:"Descripcion"`
	TipoBienServicioId *int            `json:"TipoBienServicioId"`
	UnidadMedidaId     *int            `json:"UnidadMedidaId"`
	Cantidad           json.RawMessage `json:"Cantidad"`
}

// DetalleSolicitudRegistro es el cuerpo de POST /v1/solicitud/detalle/{id}.
// DetSolicitudCotizacionId identifica el ítem dentro de la versión y es
// obligatorio. UsuarioCreacionId es el usuario de auditoría que se registra en
// el ítem y en su relación con la versión; es obligatorio y debe ser positivo.
type DetalleSolicitudRegistro struct {
	DetSolicitudCotizacionId *int `json:"DetSolicitudCotizacionId"`
	UsuarioCreacionId        *int `json:"UsuarioCreacionId"`
	CamposDetalleSolicitud
}

// DetalleSolicitudEdicion es el cuerpo de PUT /v1/solicitud/detalle/{id}/{detalleId}.
// No incluye DetSolicitudCotizacionId: el ítem se identifica por la ruta.
// UsuarioModificacionId es el usuario de auditoría de la edición; es obligatorio
// y debe ser positivo.
type DetalleSolicitudEdicion struct {
	UsuarioModificacionId *int `json:"UsuarioModificacionId"`
	CamposDetalleSolicitud
}

// DetalleSolicitud es un ítem de la solicitud tal como lo devuelve el MID.
type DetalleSolicitud struct {
	Id                       int     `json:"Id"`
	DetSolicitudCotizacionId int     `json:"DetSolicitudCotizacionId"`
	Nombre                   string  `json:"Nombre"`
	Descripcion              string  `json:"Descripcion"`
	TipoBienServicioId       int     `json:"TipoBienServicioId"`
	UnidadMedidaId           int     `json:"UnidadMedidaId"`
	Cantidad                 float64 `json:"Cantidad"`
	RegistroActual           bool    `json:"RegistroActual"`
	TipoRegistro             string  `json:"TipoRegistro"` // Texto: el CRUD declara la columna como string.
	Activo                   bool    `json:"Activo"`
}

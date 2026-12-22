package models

import "encoding/json"

type EstadoDatoIdentidad string

const (
	EstadoDatoDisponible   EstadoDatoIdentidad = "disponible"
	EstadoDatoNoDisponible EstadoDatoIdentidad = "no_disponible"
	EstadoDatoAmbiguo      EstadoDatoIdentidad = "ambiguo"
)

type CampoIdentidadProveedor struct {
	Estado EstadoDatoIdentidad `json:"Estado"`
	Valor  *string             `json:"Valor"`
}

type DocumentoIdentidadProveedor struct {
	Estado             EstadoDatoIdentidad `json:"Estado"`
	Numero             *string             `json:"Numero"`
	DigitoVerificacion *float64            `json:"DigitoVerificacion"`
}

type CampoDireccionRegistradaProveedor struct {
	Estado EstadoDatoIdentidad `json:"Estado"`
	Valor  json.RawMessage     `json:"Valor"`
}

type IdentidadProveedor struct {
	ProveedorId          int                               `json:"ProveedorId"`
	Documento            DocumentoIdentidadProveedor       `json:"Documento"`
	NombreCompleto       CampoIdentidadProveedor           `json:"NombreCompleto"`
	TipoPersona          CampoIdentidadProveedor           `json:"TipoPersona"`
	DireccionRegistrada  CampoDireccionRegistradaProveedor `json:"DireccionRegistrada"`
	CorreoNotificaciones CampoIdentidadProveedor           `json:"CorreoNotificaciones"`
}

// OferentesSolicitudData contiene los proveedores actualmente asociados a la
// solicitud raíz y la identidad disponible para cada proveedor. La asociación
// no acredita que se haya presentado una cotización.
type OferentesSolicitudData struct {
	SolicitudId          int                  `json:"SolicitudId"`
	Proveedores          []int                `json:"Proveedores"`
	IdentidadProveedores []IdentidadProveedor `json:"IdentidadProveedores"`
}

// OferentesSolicitudAPIResponse documenta el envelope exitoso tipado para
// Swagger. La respuesta HTTP real se serializa mediante utils.APIResponse.
type OferentesSolicitudAPIResponse struct {
	Success bool                   `json:"Success"`
	Status  string                 `json:"Status"`
	Message string                 `json:"Message"`
	Data    OferentesSolicitudData `json:"Data"`
}

// Package models define los cuerpos que el MID recibe y devuelve. No son
// tablas: los registros pertenecen a los CRUD externos.
package models

// DocumentoRequeridoEntrada es el cuerpo que el MF envía para registrar un
// documento requerido de una solicitud de cotización. La solicitud viaja en la
// ruta; Id, Activo, fechas y usuarios los completa el CRUD.
type DocumentoRequeridoEntrada struct {
	TipoDocumentoId int    `json:"TipoDocumentoId"`
	Descripcion     string `json:"Descripcion"`
	// Obligatorio es puntero para distinguir "no enviado" de false: el CRUD
	// exige el campo y el MID no debe asumir un valor por defecto.
	Obligatorio *bool `json:"Obligatorio"`
}

// DocumentoRequerido es la representación que el MID devuelve al MF. La
// solicitud se expone como un Id plano en lugar del objeto anidado del CRUD.
type DocumentoRequerido struct {
	Id                    int    `json:"Id"`
	SolicitudCotizacionId int    `json:"SolicitudCotizacionId"`
	TipoDocumentoId       int    `json:"TipoDocumentoId"`
	Descripcion           string `json:"Descripcion"`
	Obligatorio           bool   `json:"Obligatorio"`
	Activo                bool   `json:"Activo"`
}

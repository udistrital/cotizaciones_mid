package models

// GestionDocumentalEntrada es el contenido de un archivo enviado al MID.
type GestionDocumentalEntrada struct {
	Nombre      string `json:"Nombre"`
	MimeType    string `json:"MimeType"`
	File        string `json:"File"`
	OperacionID string `json:"-"`
}

// ReferenciaGestionDocumental representa un documento persistido en Cotizaciones.
type ReferenciaGestionDocumental struct {
	Id            int    `json:"Id"`
	Nombre        string `json:"Nombre"`
	FechaCreacion string `json:"FechaCreacion,omitempty"`
}

// ArchivoGestionDocumental contiene el archivo recuperado desde el Gestor.
type ArchivoGestionDocumental struct {
	Nombre   string `json:"Nombre"`
	MimeType string `json:"MimeType"`
	File     string `json:"File"`
}

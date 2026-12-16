package models

// DocumentoInformativoEntrada es el archivo informativo que adjunta el
// solicitante. El identificador de solicitud viaja en la ruta.
type DocumentoInformativoEntrada struct {
	// Nombre se conserva literalmente; no hay longitud máxima contractual definida.
	Nombre   string `json:"Nombre"`
	MimeType string `json:"MimeType"`
	File     string `json:"File"`
}

// DocumentoInformativo es la referencia documental asociada a una solicitud.
type DocumentoInformativo struct {
	Id            int    `json:"Id"`
	Nombre        string `json:"Nombre"`
	FechaCreacion string `json:"FechaCreacion,omitempty"`
}

// ArchivoInformativo contiene el archivo recuperado desde el gestor documental.
type ArchivoInformativo struct {
	Nombre   string `json:"Nombre"`
	MimeType string `json:"MimeType"`
	File     string `json:"File"`
}

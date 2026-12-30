package models

type ArchivoBase64 struct {
	NombreArchivo   string `json:"nombreArchivo"`
	TipoArchivo     string `json:"tipoArchivo"`
	ContenidoBase64 string `json:"contenidoBase64"`
}

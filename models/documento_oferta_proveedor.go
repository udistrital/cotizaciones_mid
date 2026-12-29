package models

import "errors"

// DocumentoOfertaProveedor es la proyección de solo lectura de un documento
// asociado a la oferta del proveedor autenticado.
type DocumentoOfertaProveedor struct {
	DocumentoCotizacionId int    `json:"DocumentoCotizacionId"`
	DocumentoId           int    `json:"DocumentoId"`
	DocumentoRequeridoId  int    `json:"DocumentoRequeridoId"`
	TipoDocumentoCodigo   string `json:"TipoDocumentoCodigo"`
	Nombre                string `json:"Nombre"`
	MimeType              string `json:"MimeType"`
	FechaCreacion         string `json:"FechaCreacion"`
}

// ArchivoOfertaProveedor contiene el archivo solicitado por asociación.
type ArchivoOfertaProveedor struct {
	Nombre   string `json:"Nombre"`
	MimeType string `json:"MimeType"`
	File     string `json:"File"`
}

// DocumentoOfertaProveedorEntrada define el cuerpo preparado para una futura
// carga. Los identificadores de solicitud, proveedor y cotización van en ruta.
type DocumentoOfertaProveedorEntrada struct {
	DocumentoRequeridoId int    `json:"DocumentoRequeridoId"`
	Nombre               string `json:"Nombre"`
	MimeType             string `json:"MimeType"`
	File                 string `json:"File"`
}

// EtapaDocumentoOferta identifica la última escritura que requiere reconciliación.
type EtapaDocumentoOferta string

const (
	EtapaDocumentoOfertaCargaGestor            EtapaDocumentoOferta = "carga_gestor"
	EtapaDocumentoOfertaReferenciaCotizaciones EtapaDocumentoOferta = "referencia_cotizaciones"
	EtapaDocumentoOfertaAsociacionCotizacion   EtapaDocumentoOferta = "asociacion_cotizacion"
)

// EstadoDocumentoOferta representa un resultado confirmado, fallido, no creado
// o desconocido.
type EstadoDocumentoOferta string

const (
	EstadoDocumentoOfertaConfirmada  EstadoDocumentoOferta = "confirmada"
	EstadoDocumentoOfertaDesconocida EstadoDocumentoOferta = "desconocida"
	EstadoDocumentoOfertaNoCreada    EstadoDocumentoOferta = "no_creada"
	EstadoDocumentoOfertaFallida     EstadoDocumentoOferta = "fallida"
)

// ResultadoParcialDocumentoOferta describe una escritura distribuida que no
// debe presentarse como exitosa mientras la asociación no esté confirmada.
type ResultadoParcialDocumentoOferta struct {
	ResultadoParcial      bool                  `json:"ResultadoParcial"`
	Etapa                 EtapaDocumentoOferta  `json:"Etapa"`
	EstadoGestor          EstadoDocumentoOferta `json:"EstadoGestor"`
	EstadoReferencia      EstadoDocumentoOferta `json:"EstadoReferencia"`
	EstadoAsociacion      EstadoDocumentoOferta `json:"EstadoAsociacion"`
	DocumentoId           int                   `json:"DocumentoId,omitempty"`
	DocumentoCotizacionId int                   `json:"DocumentoCotizacionId,omitempty"`
}

// Validar comprueba que etapa, estados e identificadores describan un resultado
// parcial posible sin presentar referencias no confirmadas como persistidas.
func (r ResultadoParcialDocumentoOferta) Validar() error {
	if !r.ResultadoParcial {
		return errors.New("el resultado debe estar marcado como parcial")
	}
	switch r.Etapa {
	case EtapaDocumentoOfertaCargaGestor:
		if r.EstadoGestor != EstadoDocumentoOfertaDesconocida &&
			r.EstadoGestor != EstadoDocumentoOfertaFallida ||
			r.EstadoReferencia != EstadoDocumentoOfertaNoCreada ||
			r.EstadoAsociacion != EstadoDocumentoOfertaNoCreada ||
			r.DocumentoId != 0 || r.DocumentoCotizacionId != 0 {
			return errors.New("estado incompatible con la etapa de carga en Gestor")
		}
	case EtapaDocumentoOfertaReferenciaCotizaciones:
		if r.EstadoGestor != EstadoDocumentoOfertaConfirmada ||
			r.EstadoReferencia != EstadoDocumentoOfertaDesconocida &&
				r.EstadoReferencia != EstadoDocumentoOfertaFallida ||
			r.EstadoAsociacion != EstadoDocumentoOfertaNoCreada ||
			r.DocumentoId != 0 || r.DocumentoCotizacionId != 0 {
			return errors.New("estado incompatible con la etapa de referencia en Cotizaciones")
		}
	case EtapaDocumentoOfertaAsociacionCotizacion:
		if r.EstadoGestor != EstadoDocumentoOfertaConfirmada ||
			r.EstadoReferencia != EstadoDocumentoOfertaConfirmada ||
			r.EstadoAsociacion != EstadoDocumentoOfertaDesconocida &&
				r.EstadoAsociacion != EstadoDocumentoOfertaFallida ||
			r.DocumentoId <= 0 || r.DocumentoCotizacionId != 0 {
			return errors.New("estado incompatible con la etapa de asociación")
		}
	default:
		return errors.New("etapa de resultado parcial desconocida")
	}
	return nil
}

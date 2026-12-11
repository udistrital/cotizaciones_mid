package models

// Códigos de tipo_registro que el MID guarda en hist_det_solicitud_cotizacion.
// La columna es un texto libre del CRUD; estos valores no son parámetros de
// Parámetros ni se leen de configuración.
const (
	// TipoRegistroManual marca los ítems creados a mano en el formulario.
	TipoRegistroManual = "REGISTRO_MANUAL"
	// TipoRegistroCargueMasivo marca los ítems creados por cargue masivo.
	TipoRegistroCargueMasivo = "CARGUE_MASIVO"
)

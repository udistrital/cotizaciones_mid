package models

// ActividadEconomicaEntrada representa una actividad CIIU que se asociará
// a una solicitud de cotización. El identificador de la solicitud se recibe
// por la ruta del endpoint.
type ActividadEconomicaEntrada struct {
	ActividadEconomicaId int `json:"ActividadEconomicaId"`
}

// ActividadEconomica representa la asociación entre una solicitud de
// cotización y una actividad económica registrada en el CRUD.
type ActividadEconomica struct {
	Id                    int  `json:"Id"`
	SolicitudCotizacionId int  `json:"SolicitudCotizacionId"`
	ActividadEconomicaId  int  `json:"ActividadEconomicaId"`
	Activo                bool `json:"Activo"`
}

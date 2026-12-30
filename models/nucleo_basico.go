package models

// NucleoBasicoEntrada representa un núcleo básico de conocimiento SNIES que se
// asociará a una solicitud de cotización. El identificador de la solicitud se
// recibe por la ruta del endpoint.
type NucleoBasicoEntrada struct {
	NucleoBasicoId int `json:"NucleoBasicoId"`
}

// NucleoBasico representa la asociación entre una solicitud de cotización y un
// núcleo básico de conocimiento registrado en Parámetros.
type NucleoBasico struct {
	Id                    int  `json:"Id"`
	SolicitudCotizacionId int  `json:"SolicitudCotizacionId"`
	NucleoBasicoId        int  `json:"NucleoBasicoId"`
	Activo                bool `json:"Activo"`
}

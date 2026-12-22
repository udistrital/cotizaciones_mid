package models

type ProveedorCoincidente struct {
	ProveedorId           int    `json:"ProveedorId"`
	TerceroId             int    `json:"TerceroId"`
	NombreCompleto        string `json:"NombreCompleto"`
	NumeroDocumento       string `json:"NumeroDocumento"`
	TipoDocumento         string `json:"TipoDocumento"`
	ActividadesEconomicas []int  `json:"ActividadesEconomicas"`
}

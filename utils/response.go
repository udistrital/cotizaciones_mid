// Package utils reúne componentes compartidos por la capa de servicios:
// el formato de respuesta estándar de la OAS y el cliente HTTP reutilizable
// para consumir los CRUD externos.
package utils

import (
	"strconv"

	beego "github.com/beego/beego/v2/server/web"
)

// Response es el formato de respuesta estándar de la OAS que devuelven los
// CRUD externos. La capa de servicios entrega este tipo a sus consumidores.
type Response struct {
	Success  bool        `json:"Success"`
	Status   int         `json:"Status"`
	Message  string      `json:"Message"`
	Data     interface{} `json:"Data"`
	Metadata *Metadata   `json:"Metadata,omitempty"`
}

// Metadata es la paginación que el CRUD devuelve en el listado (GetAll). En
// las respuestas de GetOne, Post y Put queda nil y se omite por omitempty.
type Metadata struct {
	Total           int64 `json:"total"`
	Limit           int64 `json:"limit"`
	Offset          int64 `json:"offset"`
	CurrentPage     int64 `json:"currentPage"`
	TotalPages      int64 `json:"totalPages"`
	HasNextPage     bool  `json:"hasNextPage"`
	HasPreviousPage bool  `json:"hasPreviousPage"`
}

// APIResponse es el envelope estándar que el MID devuelve a sus consumidores:
// Success, Status como texto (igual que los CRUD de la OAS), Message y Data.
// Tomado de agora_mid; el bloque MetaData de avisos se incorporará cuando
// algún endpoint lo necesite.
type APIResponse struct {
	Success bool   `json:"Success"`
	Status  string `json:"Status"`
	Message string `json:"Message"`
	Data    any    `json:"Data"`
}

// WriteSuccess escribe una respuesta exitosa con el envelope del MID.
func WriteSuccess(c *beego.Controller, status int, message string, data any) {
	c.Ctx.Output.SetStatus(status)
	c.Data["json"] = APIResponse{
		Success: true,
		Status:  strconv.Itoa(status),
		Message: message,
		Data:    data,
	}
	_ = c.ServeJSON()
}

// WriteError escribe una respuesta de error con el envelope del MID. El
// mensaje debe ser público: sin hosts, URLs internas ni causas técnicas.
func WriteError(c *beego.Controller, status int, message string, data any) {
	c.Ctx.Output.SetStatus(status)
	c.Data["json"] = APIResponse{
		Success: false,
		Status:  strconv.Itoa(status),
		Message: message,
		Data:    data,
	}
	_ = c.ServeJSON()
}

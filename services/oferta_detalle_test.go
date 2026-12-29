package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/udistrital/cotizaciones_mid/models"
)

// mensajeError devuelve el mensaje público de un SolicitudError.
func mensajeError(err error) string {
	var se *SolicitudError
	if errors.As(err, &se) {
		return se.Message
	}
	return ""
}

func obtenerOferta(t *testing.T, proveedor, version int) (models.OfertaDetalle, error) {
	t.Helper()
	return nuevoServicioOferta("JEFE_DEPENDENCIA").Obtener(context.Background(), 35, proveedor, version)
}

func nuevoServicioOfertaProveedorPrueba(t *testing.T, visitas *int) *OfertaService {
	t.Helper()
	nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/proveedor/" {
			http.NotFound(w, r)
			return
		}
		(*visitas)++
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"Success":true,"Data":[{"Id":1001,"TerceroId":9001,"Activo":true}]}`)
	})
	return NewOfertaService(
		OfertaConfig{
			TipoParametroEstadoSolicitud: "EST_SOL_COT",
			Roles:                        map[GrupoRol][]string{GrupoProveedor: {"PROVEEDOR"}},
			Ahora:                        func() time.Time { return ahoraPrueba },
		},
		&parametrosEstadoFalso{},
		sesionFalsa{sesion: Sesion{TerceroId: 9001, Roles: []string{"PROVEEDOR"}}},
	)
}

func TestObtenerOfertaVersionVigente(t *testing.T) {
	crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")

	oferta, err := obtenerOferta(t, 1001, 0)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if oferta.Id != 1 || oferta.SolicitudId != 35 || oferta.ProveedorId != 1001 || oferta.InvitacionId != 1 {
		t.Fatalf("asociación inesperada: %+v", oferta)
	}
	v := oferta.Version
	if v.Id != 2 || v.Numero != 2 || !v.Vigente || v.AnteriorId == nil || *v.AnteriorId != 1 ||
		v.Descripcion == nil || *v.Descripcion != "Oferta 1" || v.Descuentos != nil {
		t.Fatalf("versión inesperada: %+v", v)
	}
	if fmt.Sprint(oferta.Versiones) != "[{1 1 2026-12-05T09:00:00-05:00 false} {2 2 2026-12-08T10:30:00-05:00 true}]" {
		t.Fatalf("versiones inesperadas: %v", oferta.Versiones)
	}
	if len(oferta.Items) != 3 {
		t.Fatalf("se esperaban los 3 ítems de la versión 2, llegaron %+v", oferta.Items)
	}
	portatil := oferta.Items[0]
	if portatil.Id != 11 || portatil.DetSolicitudCotizacionId != 1 || portatil.Nombre != "Ítem 1" || portatil.Cantidad != 10 ||
		*portatil.ValorUnitario != 2950000 || !portatil.Cotizado || portatil.Subtotal != 29500000 ||
		portatil.ValorIva != 5605000 || portatil.Total != 35105000 || portatil.FichaTecnica != "Ficha 11" {
		t.Fatalf("ítem inesperado: %+v", portatil)
	}
	if oferta.Totales.Subtotal != 36800000 || oferta.Totales.Iva != 6992000 || oferta.Totales.Total != 43792000 {
		t.Fatalf("totales inesperados: %+v", oferta.Totales)
	}
	if len(oferta.Documentos) != 2 || oferta.Documentos[0].Descripcion != "Requisito 51" ||
		!oferta.Documentos[0].Obligatorio || oferta.Documentos[0].Enlace != "semilla/1.pdf" || oferta.Documentos[0].DocumentoId != 71 {
		t.Fatalf("documentos inesperados: %+v", oferta.Documentos)
	}
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("la consulta no debe escribir, hizo: %v", escrituras)
	}
}

func TestObtenerOfertaConsultasAlCRUD(t *testing.T) {
	crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
	if _, err := obtenerOferta(t, 1001, 0); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	esperadas := map[string]string{
		rutaInvitaciones: "MstSolicitudCotizacionId.Id:35,ProveedorId:1001,Activo:true",
		rutaOfertas:      "RelSolicitudCotizacionProveedorId.Id__in:1,Activo:true",
		rutaVersiones:    "MstCotizacionId.Id__in:1,Activo:true",
		rutaItemsVersion: "MaestroId.Id__in:2,Activo:true",
		rutaItemsSol:     "MstSolicitudCotizacionId.Id:35,RegistroActual:true,Activo:true",
		rutaDocumentos:   "CotizacionId.Id__in:1,Activo:true",
	}
	for ruta, query := range esperadas {
		consultas := crud.Consultas(ruta)
		if len(consultas) != 1 || consultas[0].Get("query") != query {
			t.Errorf("%s: consultas %v, se esperaba una con query %q", ruta, consultas, query)
		}
	}
}

func TestObtenerOfertaVersionAnterior(t *testing.T) {
	crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")

	oferta, err := obtenerOferta(t, 1001, 1)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if oferta.Version.Id != 1 || oferta.Version.Numero != 1 || oferta.Version.Vigente || oferta.Version.AnteriorId != nil {
		t.Fatalf("versión inesperada: %+v", oferta.Version)
	}
	if len(oferta.Items) != 3 || oferta.Items[0].Id != 10 || *oferta.Items[0].ValorUnitario != 3200000 {
		t.Fatalf("ítems de la versión 1 inesperados: %+v", oferta.Items)
	}
	if oferta.Totales.Total != 46767000 {
		t.Fatalf("total de la versión 1 = %v, se esperaba 46767000", oferta.Totales.Total)
	}
	if len(oferta.Versiones) != 2 || !oferta.Versiones[1].Vigente {
		t.Fatalf("la lista de versiones debe marcar la vigente: %+v", oferta.Versiones)
	}
}

func TestObtenerOfertaItemSinValor(t *testing.T) {
	crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")

	oferta, err := obtenerOferta(t, 1003, 0)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	instalacion := oferta.Items[2]
	if instalacion.Cotizado || instalacion.ValorUnitario != nil || instalacion.Total != 0 || instalacion.Nombre != "Ítem 3" {
		t.Fatalf("ítem sin valor inesperado: %+v", instalacion)
	}
	if oferta.Totales.Subtotal != 37000000 || oferta.Totales.Iva != 1550000 || oferta.Totales.Total != 38550000 {
		t.Fatalf("totales inesperados: %+v", oferta.Totales)
	}
}

func TestObtenerOfertaNoEncontrada(t *testing.T) {
	for _, c := range []struct {
		nombre             string
		proveedor, version int
		mensaje            string
	}{
		{"proveedor no invitado", 1002, 0, msgProveedorNoInvitado},
		{"invitado sin oferta", 1004, 0, msgProveedorSinOferta},
		{"versión de otra oferta", 1001, 3, msgVersionNoEncontrada},
		{"versión inexistente", 1001, 99, msgVersionNoEncontrada},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
			_, err := obtenerOferta(t, c.proveedor, c.version)
			if estadoHTTP(err) != http.StatusNotFound || mensajeError(err) != c.mensaje {
				t.Fatalf("se esperaba 404 %q, llegó %v", c.mensaje, err)
			}
		})
	}
	t.Run("oferta sin versiones", func(t *testing.T) {
		crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
		crud.Responder(rutaVersiones, http.StatusOK, lista())
		_, err := obtenerOferta(t, 1001, 0)
		if estadoHTTP(err) != http.StatusNotFound || mensajeError(err) != msgProveedorSinOferta {
			t.Fatalf("se esperaba 404 %q, llegó %v", msgProveedorSinOferta, err)
		}
	})
	t.Run("solicitud inexistente", func(t *testing.T) {
		crud := nuevoCRUDRutasFalso()
		crud.Responder(rutaCabecera, http.StatusOK, lista())
		nuevoCRUDRutas(t, crud)
		_, err := obtenerOferta(t, 1001, 0)
		if estadoHTTP(err) != http.StatusNotFound || mensajeError(err) != msgSolicitudNoEncontrada {
			t.Fatalf("se esperaba 404 %q, llegó %v", msgSolicitudNoEncontrada, err)
		}
	})
}

func TestObtenerOfertaAcceso(t *testing.T) {
	t.Run("antes del cierre", func(t *testing.T) {
		crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnviada], "2027-01-31")
		_, err := obtenerOferta(t, 1001, 0)
		if estadoHTTP(err) != http.StatusForbidden || mensajeError(err) != msgOfertaAntesDelCierre {
			t.Fatalf("se esperaba 403 %q, llegó %v", msgOfertaAntesDelCierre, err)
		}
		if v := crud.Visitas(rutaInvitaciones) + crud.Visitas(rutaOfertas); v != 0 {
			t.Fatalf("antes del cierre no se consulta la invitación ni la oferta (%d llamadas)", v)
		}
	})
	t.Run("proveedor con oferta propia antes del cierre", func(t *testing.T) {
		crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnviada], "2027-01-31")
		crud.Responder("GET /v1/"+endpointMaestro(35), http.StatusOK,
			`{"Data":{"Id":35,"Activo":true}}`)
		visitasProveedor := 0
		servicio := nuevoServicioOfertaProveedorPrueba(t, &visitasProveedor)

		_, err := servicio.Obtener(context.Background(), 35, 1001, 0)
		if estadoHTTP(err) != http.StatusForbidden || mensajeError(err) != msgOfertaAntesDelCierre {
			t.Fatalf("se esperaba 403 %q, llegó %v", msgOfertaAntesDelCierre, err)
		}
		if visitasProveedor != 1 {
			t.Fatalf("se debía verificar la identidad del proveedor autenticado, hubo %d consultas", visitasProveedor)
		}
		if v := crud.Visitas(rutaInvitaciones) + crud.Visitas(rutaOfertas); v != 0 {
			t.Fatalf("antes del cierre no se consulta la invitación ni la oferta (%d llamadas)", v)
		}
	})
	t.Run("proveedor con oferta propia después del cierre", func(t *testing.T) {
		crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
		crud.Responder("GET /v1/"+endpointMaestro(35), http.StatusOK,
			`{"Data":{"Id":35,"Activo":true}}`)
		visitasProveedor := 0
		servicio := nuevoServicioOfertaProveedorPrueba(t, &visitasProveedor)

		oferta, err := servicio.Obtener(context.Background(), 35, 1001, 0)
		if err != nil {
			t.Fatalf("error inesperado para el proveedor autenticado tras el cierre: %v", err)
		}
		if oferta.Id != 1 || oferta.ProveedorId != 1001 || visitasProveedor != 1 {
			t.Fatalf("oferta propia inesperada: %+v; consultas de identidad: %d", oferta, visitasProveedor)
		}
	})
	t.Run("publicada con cierre vencido", func(t *testing.T) {
		crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnviada], "2026-12-14")
		if _, err := obtenerOferta(t, 1001, 0); err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
	})
	for _, estado := range []string{EstadoBorrador, EstadoCancelada} {
		t.Run(estado, func(t *testing.T) {
			crudSolicitudConOfertas(t, idsEstadoPrueba[estado], "2026-12-10")
			if _, err := obtenerOferta(t, 1001, 0); estadoHTTP(err) != http.StatusForbidden {
				t.Fatalf("se esperaba 403, llegó %v", err)
			}
		})
	}
	t.Run("rol no autorizado", func(t *testing.T) {
		crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
		_, err := nuevoServicioOferta("PROVEEDOR").Obtener(context.Background(), 35, 1001, 0)
		if estadoHTTP(err) != http.StatusForbidden || crud.Visitas(rutaInvitaciones) != 0 {
			t.Fatalf("se esperaba 403 sin consultar la invitación, llegó %v", err)
		}
	})
	t.Run("sin sesión", func(t *testing.T) {
		crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
		servicio := nuevoServicioOferta()
		servicio.sesion = sesionFalsa{err: errorSolicitud(http.StatusUnauthorized, msgSesionInvalida, nil)}
		_, err := servicio.Obtener(context.Background(), 35, 1001, 0)
		if estadoHTTP(err) != http.StatusUnauthorized || crud.Visitas(rutaCabecera) != 0 {
			t.Fatalf("se esperaba 401 sin consultar el CRUD, llegó %v", err)
		}
	})
	for _, c := range []struct {
		nombre                        string
		solicitud, proveedor, version int
	}{{"solicitud", 0, 1001, 0}, {"proveedor", 35, 0, 0}, {"versión negativa", 35, 1001, -1}} {
		t.Run("id inválido: "+c.nombre, func(t *testing.T) {
			crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
			_, err := nuevoServicioOferta("JEFE_DEPENDENCIA").Obtener(context.Background(), c.solicitud, c.proveedor, c.version)
			if estadoHTTP(err) != http.StatusBadRequest || crud.Visitas(rutaCabecera) != 0 {
				t.Fatalf("se esperaba 400 sin consultar el CRUD, llegó %v", err)
			}
		})
	}
}

func TestObtenerOfertaFallaDelCRUD(t *testing.T) {
	for _, ruta := range []string{rutaCabecera, rutaInvitaciones, rutaOfertas, rutaVersiones, rutaItemsVersion, rutaItemsSol, rutaDocumentos} {
		t.Run(ruta, func(t *testing.T) {
			crud := crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
			crud.Responder(ruta, http.StatusInternalServerError, `{"Success":false}`)
			if _, err := obtenerOferta(t, 1001, 0); estadoHTTP(err) != http.StatusBadGateway {
				t.Fatalf("se esperaba 502, llegó %v", err)
			}
		})
	}
}

// El listado y el detalle deben describir la misma oferta y la misma versión.
func TestListadoYDetalleCoinciden(t *testing.T) {
	crudSolicitudConOfertas(t, idsEstadoPrueba[EstadoEnEvaluacion], "2026-12-10")
	servicio := nuevoServicioOferta("JEFE_DEPENDENCIA")

	listado, err := servicio.Listar(context.Background(), 35)
	if err != nil {
		t.Fatalf("error en el listado: %v", err)
	}
	for _, fila := range listado.Invitaciones {
		if fila.Oferta == nil {
			continue
		}
		detalle, err := servicio.Obtener(context.Background(), 35, fila.ProveedorId, 0)
		if err != nil {
			t.Fatalf("proveedor %d: error en el detalle: %v", fila.ProveedorId, err)
		}
		if detalle.ProveedorId != fila.ProveedorId || detalle.InvitacionId != fila.InvitacionId ||
			detalle.Id != fila.Oferta.Id || detalle.Version.Id != fila.Oferta.VersionId ||
			detalle.Version.Numero != fila.Oferta.NumeroVersion || detalle.Totales != fila.Oferta.Totales ||
			len(detalle.Documentos) != fila.Oferta.Documentos {
			t.Fatalf("proveedor %d: el detalle %+v no coincide con el listado %+v", fila.ProveedorId, detalle, *fila.Oferta)
		}
	}
}

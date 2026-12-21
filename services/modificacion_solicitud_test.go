package services

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// Ids de la apertura de modificación. El maestro 10 tiene la versión vigente 20 y
// la modificación abierta 30 cuando existe.
const (
	idMstModificacionPrueba     = 10
	idVigenteModificacionPrueba = 20
	idAbiertaModificacionPrueba = 30
	estadoEnviadaPrueba         = 8195
)

// cuerpoModificacionPrueba es un cuerpo válido de apertura.
var cuerpoModificacionPrueba = []byte(`{"UsuarioCreacionId":77}`)

// versionModificacionJSON arma una versión de solicitud tal como la devuelve el CRUD.
func versionModificacionJSON(id, mstID, estado int, registroActual, activo bool) string {
	return fmt.Sprintf(`{"Id":%d,"MstSolicitudCotizacionId":{"Id":%d},"EstadoId":%d,"RegistroActual":%t,"Activo":%t,"Titulo":"Titulo de prueba","ResponsableTerceroId":55,"UsuarioCreacionId":100,"FechaCreacion":"2026-12-01 10:00:00","FechaModificacion":"2026-12-10 10:00:00"}`,
		id, mstID, estado, registroActual, activo)
}

// listaModificacionJSON arma la lista de una consulta del CRUD. Sin entradas
// devuelve la forma [{}] con Total 0 que usa el CRUD cuando no hay registros.
func listaModificacionJSON(entradas ...string) string {
	if len(entradas) == 0 {
		return `{"Success":true,"Status":"200","Data":[{}],"Total":0}`
	}
	datos := ""
	for i, entrada := range entradas {
		if i > 0 {
			datos += ","
		}
		datos += entrada
	}
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":[%s],"Total":%d}`, datos, len(entradas))
}

// servicioModificacionPrueba crea el servicio de apertura con los Ids de catálogo
// de las pruebas.
func servicioModificacionPrueba() *ModificacionSolicitudService {
	resolvedor := &resolvedorCodigosItems{ids: map[string]int{
		"BORRADOR_COT":     estadoBorradorPrueba,
		"BIEN":             idBienPrueba,
		"SERVICIO":         idServicioPrueba,
		"BIENES_SERVICIOS": idMixtaPrueba,
	}}
	solicitud := NewSolicitudService(
		SolicitudConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT", CodigoEstadoBorrador: "BORRADOR_COT"},
		resolvedor,
	)
	detalle := NewDetalleSolicitudService(solicitud, NewResolvedorClasificacion(resolvedor))
	return NewModificacionSolicitudService(solicitud, detalle)
}

// prepararApertura levanta el CRUD simulado con el maestro activo, la versión
// vigente y las modificaciones abiertas que se pasan. Sin modificaciones abiertas
// la consulta responde Total 0.
func prepararApertura(t *testing.T, mstActivo bool, vigentes []string, abiertas ...string) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	crud.Responder(fmt.Sprintf("GET /v1/mst_solicitud_cotizacion/%d", idMstModificacionPrueba),
		http.StatusOK, mstJSON(idMstModificacionPrueba, mstActivo))
	crud.ResponderConsulta("GET /v1/hist_mst_solicitud_cotizacion", "RegistroActual:true",
		http.StatusOK, listaModificacionJSON(vigentes...))
	crud.ResponderConsulta("GET /v1/hist_mst_solicitud_cotizacion", "RegistroActual:false",
		http.StatusOK, listaModificacionJSON(abiertas...))
	nuevoCRUDRutas(t, crud)
	return crud
}

// --- Validaciones de entrada: no consultan el CRUD ---

func TestAbrirIdNoPositivoResponde400SinConsultarCRUD(t *testing.T) {
	for _, id := range []int{0, -3} {
		crud := prepararApertura(t, true, nil)

		_, err := servicioModificacionPrueba().Abrir(context.Background(), id, cuerpoModificacionPrueba)
		esperarErrorSolicitud(t, err, http.StatusBadRequest, msgIDSolicitudInvalido)
		if visitas := visitasTotales(crud); visitas != 0 {
			t.Fatalf("id %d: el CRUD recibió %d consultas con un id inválido", id, visitas)
		}
	}
}

func TestAbrirSinUsuarioPositivoResponde400SinConsultarCRUD(t *testing.T) {
	for _, cuerpo := range []string{`{}`, `{"UsuarioCreacionId":0}`, `{"UsuarioCreacionId":-1}`, `{"UsuarioCreacionId":null}`} {
		crud := prepararApertura(t, true, nil)

		_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, []byte(cuerpo))
		esperarErrorSolicitud(t, err, http.StatusBadRequest, msgUsuarioCreacion)
		if visitas := visitasTotales(crud); visitas != 0 {
			t.Fatalf("cuerpo %s: el CRUD recibió %d consultas", cuerpo, visitas)
		}
	}
}

func TestAbrirCuerpoConCampoDesconocidoResponde400SinConsultarCRUD(t *testing.T) {
	crud := prepararApertura(t, true, nil)

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba,
		[]byte(`{"UsuarioCreacionId":77,"EstadoId":8194}`))
	esperarErrorSolicitud(t, err, http.StatusBadRequest,
		"La petición no es un JSON válido o contiene campos no permitidos")
	if visitas := visitasTotales(crud); visitas != 0 {
		t.Fatalf("el CRUD recibió %d consultas con un campo no permitido", visitas)
	}
}

// --- Reglas de la solicitud: 404 y 409 ---

func TestAbrirMaestroInexistenteResponde404(t *testing.T) {
	// Sin ruta para el maestro, el CRUD simulado responde 404.
	nuevoCRUDRutas(t, nuevoCRUDRutasFalso())

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgSolicitudNoExiste)
}

func TestAbrirMaestroInactivoResponde404SinEscribir(t *testing.T) {
	crud := prepararApertura(t, false, nil)

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgSolicitudNoExiste)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con el maestro inactivo: %v", escrituras)
	}
}

func TestAbrirSinVersionVigenteResponde404SinEscribir(t *testing.T) {
	crud := prepararApertura(t, true, nil)

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusNotFound, msgVersionVigenteNoExiste)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras sin versión vigente: %v", escrituras)
	}
}

func TestAbrirVersionVigenteEnBorradorResponde409SinEscribir(t *testing.T) {
	vigente := versionModificacionJSON(idVigenteModificacionPrueba, idMstModificacionPrueba, estadoBorradorPrueba, true, true)
	crud := prepararApertura(t, true, []string{vigente})

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusConflict, msgVigenteEnBorrador)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con la vigente en Borrador: %v", escrituras)
	}
}

func TestAbrirConModificacionAbiertaEnBorradorResponde409SinEscribir(t *testing.T) {
	vigente := versionModificacionJSON(idVigenteModificacionPrueba, idMstModificacionPrueba, estadoEnviadaPrueba, true, true)
	abierta := versionModificacionJSON(idAbiertaModificacionPrueba, idMstModificacionPrueba, estadoBorradorPrueba, false, true)
	crud := prepararApertura(t, true, []string{vigente}, abierta)

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusConflict, msgModificacionAbierta)
	if escrituras := crud.Escrituras(); len(escrituras) != 0 {
		t.Fatalf("hubo escrituras con una modificación abierta: %v", escrituras)
	}
}

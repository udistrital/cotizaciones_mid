package services

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

// Ids que usan las pruebas de la versión de modificación.
const (
	idHistorialModificacionPrueba = 40
	idCopiaRelacionPrueba         = 9201
)

// vigenteCompletaJSON arma la versión vigente con todos los campos de negocio y
// de auditoría que el CRUD devuelve. La apertura debe copiar los de negocio y
// dejar fuera los de identidad, estado y auditoría.
func vigenteCompletaJSON(id, mstID, estado int) string {
	return fmt.Sprintf(`{"Id":%d,"MstSolicitudCotizacionId":{"Id":%d},"EstadoId":%d,"RegistroActual":true,"Activo":true,"Vigencia":2026,"Titulo":"Titulo de prueba","ResponsableTerceroId":55,"TipoBienServicioId":8213,"AnteriorId":null,"UsuarioCreacionId":100,"FechaCreacion":"2026-12-01 10:00:00","UsuarioModificacionId":100,"FechaModificacion":"2026-12-10 10:00:00"}`,
		id, mstID, estado)
}

// versionCreadaJSON arma la respuesta del CRUD al crear una versión.
func versionCreadaJSON(id, mstID, estado int) string {
	// El eco trae AnteriorId expandido, como lo devuelve el CRUD real.
	return fmt.Sprintf(`{"Success":true,"Status":"201","Data":{"Id":%d,"MstSolicitudCotizacionId":{"Id":%d},"AnteriorId":{"Id":20,"Activo":true,"EstadoId":8195,"Titulo":"Titulo de prueba"},"EstadoId":%d,"RegistroActual":false,"Activo":true,"Titulo":"Titulo de prueba","TipoBienServicioId":null}}`,
		id, mstID, estado)
}

// prepararCreacion levanta el CRUD simulado para una apertura sin modificaciones
// abiertas. Las relaciones de la vigente son las que se pasan. Las escrituras
// responden con los ids de la versión 30, el historial 40 y la relación 9201.
func prepararCreacion(t *testing.T, relacionesVigente ...string) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	crud.Responder(fmt.Sprintf("GET /v1/mst_solicitud_cotizacion/%d", idMstModificacionPrueba),
		http.StatusOK, mstJSON(idMstModificacionPrueba, true))
	crud.ResponderConsulta("GET /v1/hist_mst_solicitud_cotizacion", "RegistroActual:true",
		http.StatusOK, listaModificacionJSON(vigenteCompletaJSON(idVigenteModificacionPrueba, idMstModificacionPrueba, estadoEnviadaPrueba)))
	crud.ResponderConsulta("GET /v1/hist_mst_solicitud_cotizacion", fmt.Sprintf("EstadoId:%d", estadoModificandoPrueba),
		http.StatusOK, listaModificacionJSON())
	crud.ResponderConsulta("GET /v1/hist_mst_solicitud_cotizacion", fmt.Sprintf("EstadoId:%d", estadoRevisionPrueba),
		http.StatusOK, listaModificacionJSON())
	crud.ResponderConsulta("GET /v1/hist_mst_solicitud_cotizacion", fmt.Sprintf("EstadoId:%d", estadoBorradorPrueba),
		http.StatusOK, listaModificacionJSON())
	crud.ResponderConsulta("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		fmt.Sprintf("MaestroId.Id:%d,Activo:true", idVigenteModificacionPrueba),
		http.StatusOK, listaRelacionesCRUD(relacionesVigente...))
	crud.Responder("POST /v1/hist_mst_solicitud_cotizacion", http.StatusCreated,
		versionCreadaJSON(idAbiertaModificacionPrueba, idMstModificacionPrueba, estadoModificandoPrueba))
	crud.Responder("POST /v1/hist_mst_solicitud_cotizacion_estado_hist", http.StatusCreated,
		fmt.Sprintf(`{"Success":true,"Status":"201","Data":{"Id":%d}}`, idHistorialModificacionPrueba))
	crud.Responder("POST /v1/rel_hist_mst_det_solicitud_cotizacion", http.StatusCreated,
		fmt.Sprintf(`{"Success":true,"Status":"201","Data":{"Id":%d}}`, idCopiaRelacionPrueba))
	// Lecturas y escritura de la clasificación de la versión nueva.
	crud.Responder(fmt.Sprintf("GET /v1/hist_mst_solicitud_cotizacion/%d", idAbiertaModificacionPrueba),
		http.StatusOK, objetoVersionCRUD(versionModificacionJSON(idAbiertaModificacionPrueba, idMstModificacionPrueba, estadoModificandoPrueba, false, true)))
	crud.ResponderConsulta("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		fmt.Sprintf("MaestroId.Id:%d,Activo:true", idAbiertaModificacionPrueba),
		http.StatusOK, listaRelacionesCRUD())
	crud.Responder(fmt.Sprintf("PUT /v1/hist_mst_solicitud_cotizacion/%d", idAbiertaModificacionPrueba),
		http.StatusOK, objetoVersionCRUD(versionModificacionJSON(idAbiertaModificacionPrueba, idMstModificacionPrueba, estadoModificandoPrueba, false, true)))
	crud.Responder(fmt.Sprintf("DELETE /v1/hist_mst_solicitud_cotizacion/%d", idAbiertaModificacionPrueba),
		http.StatusOK, fmt.Sprintf(`{"Success":true,"Status":"200","Data":{"Id":%d,"Activo":false}}`, idAbiertaModificacionPrueba))
	nuevoCRUDRutas(t, crud)
	return crud
}

// comprobarCampoEnviado verifica el valor que llegó al CRUD en un campo del cuerpo.
// Los literales usan float64 porque así decodifica JSON el simulado.
func comprobarCampoEnviado(t *testing.T, cuerpo map[string]any, clave string, esperado any) {
	t.Helper()
	valor, existe := cuerpo[clave]
	if !existe {
		t.Fatalf("el cuerpo no tiene %s: %v", clave, cuerpo)
	}
	if !reflect.DeepEqual(valor, esperado) {
		t.Fatalf("%s = %v (%T), se esperaba %v (%T)", clave, valor, valor, esperado, esperado)
	}
}

// comprobarCampoAusente verifica que un campo no llegó al CRUD.
func comprobarCampoAusente(t *testing.T, cuerpo map[string]any, clave string) {
	t.Helper()
	if valor, existe := cuerpo[clave]; existe {
		t.Fatalf("el cuerpo no debía traer %s, trae %v", clave, valor)
	}
}

// --- Creación de la versión de modificación (subgrupo 2.1) ---

func TestAbrirCreaVersionDeModificacionConDatosDeNegocio(t *testing.T) {
	crud := prepararCreacion(t)

	resultado, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	if err != nil {
		t.Fatalf("Abrir devolvió error: %v", err)
	}

	cuerpo := crud.Cuerpo("POST /v1/hist_mst_solicitud_cotizacion")
	comprobarCampoEnviado(t, cuerpo, "MstSolicitudCotizacionId", map[string]any{"Id": float64(10)})
	comprobarCampoEnviado(t, cuerpo, "EstadoId", float64(estadoModificandoPrueba))
	comprobarCampoEnviado(t, cuerpo, "RegistroActual", false)
	comprobarCampoEnviado(t, cuerpo, "AnteriorId", map[string]any{"Id": float64(20)})
	// El usuario de creación viene del cuerpo de la petición (77), no de la vigente (100).
	comprobarCampoEnviado(t, cuerpo, "UsuarioCreacionId", float64(77))
	// Datos de negocio copiados de la vigente.
	comprobarCampoEnviado(t, cuerpo, "Vigencia", float64(2026))
	comprobarCampoEnviado(t, cuerpo, "Titulo", "Titulo de prueba")
	comprobarCampoEnviado(t, cuerpo, "ResponsableTerceroId", float64(55))
	// La clasificación se deja en NULL; el recálculo la llena con los ítems copiados.
	if valor, existe := cuerpo["TipoBienServicioId"]; !existe || valor != nil {
		t.Fatalf("TipoBienServicioId = %v (presente %t), se esperaba null", valor, existe)
	}
	// Campos de identidad, estado y auditoría de la vigente no se copian.
	for _, clave := range []string{"Id", "FechaCreacion", "FechaModificacion", "UsuarioModificacionId", "Activo"} {
		comprobarCampoAusente(t, cuerpo, clave)
	}

	if resultado.Data.Id != idAbiertaModificacionPrueba || resultado.Data.SolicitudId != idMstModificacionPrueba ||
		resultado.Data.VersionId == nil || *resultado.Data.VersionId != idAbiertaModificacionPrueba {
		t.Fatalf("Data = %+v, se esperaba Id=%d y SolicitudId=%d", resultado.Data, idAbiertaModificacionPrueba, idMstModificacionPrueba)
	}
	// La respuesta expone AnteriorId como referencia, no como el objeto expandido.
	if anterior := resultado.Data.Solicitud["AnteriorId"]; !reflect.DeepEqual(anterior, map[string]any{"Id": idVigenteModificacionPrueba}) {
		t.Fatalf("Solicitud.AnteriorId = %v, se esperaba {Id: %d}", anterior, idVigenteModificacionPrueba)
	}
	if resultado.Data.EstadoId != estadoModificandoPrueba || resultado.Data.Estado != "MODIFICANDO_SOL_COT" {
		t.Fatalf("estado = (%d, %q), se esperaba (%d, MODIFICANDO_SOL_COT)", resultado.Data.EstadoId, resultado.Data.Estado, estadoModificandoPrueba)
	}
}

// TestAbrirRegistraHistorialModificandoDeLaVersionNueva mantiene el estado de versión e historial sincronizados.
func TestAbrirRegistraHistorialModificandoDeLaVersionNueva(t *testing.T) {
	crud := prepararCreacion(t)

	if _, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba); err != nil {
		t.Fatalf("Abrir devolvió error: %v", err)
	}

	historial := crud.Cuerpo("POST /v1/hist_mst_solicitud_cotizacion_estado_hist")
	comprobarCampoEnviado(t, historial, "HistMstSolicitudCotizacionId", map[string]any{"Id": float64(idAbiertaModificacionPrueba)})
	comprobarCampoEnviado(t, historial, "EstadoHistId", float64(estadoModificandoPrueba))
	comprobarCampoEnviado(t, historial, "ResponsableTerceroId", float64(55))
	comprobarCampoEnviado(t, historial, "UsuarioCreacionId", float64(77))
	if justificacion, _ := historial["Justificacion"].(string); justificacion == "" {
		t.Fatalf("el historial no lleva justificación: %v", historial)
	}
}

// TestAbrirResultadoRemotoDesconocidoNoReintentaNiCompensa valida que una respuesta
// perdida del CRUD no provoque otra escritura y que un intento posterior detecte la versión creada.
func TestAbrirResultadoRemotoDesconocidoNoReintentaNiCompensa(t *testing.T) {
	crud := prepararCreacion(t)
	rutaPost := "POST /v1/hist_mst_solicitud_cotizacion"
	crud.Desconectar(rutaPost)
	servicio := servicioModificacionPrueba()

	_, err := servicio.Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgResultadoModificacionDesconocido)
	if visitas := crud.Visitas(rutaPost); visitas != 1 {
		t.Fatalf("POST de versión = %d llamadas, se esperaba una", visitas)
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, []string{rutaPost}) {
		t.Fatalf("escrituras = %v, no se debía reintentar ni compensar", escrituras)
	}

	abierta := versionModificacionJSON(idAbiertaModificacionPrueba, idMstModificacionPrueba, estadoModificandoPrueba, false, true)
	crud.ResponderConsulta("GET /v1/hist_mst_solicitud_cotizacion", fmt.Sprintf("EstadoId:%d", estadoModificandoPrueba),
		http.StatusOK, listaModificacionJSON(abierta))
	_, err = servicio.Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusConflict, msgModificacionAbierta)
	if visitas := crud.Visitas(rutaPost); visitas != 1 {
		t.Fatalf("el nuevo intento volvió a ejecutar el POST (%d llamadas)", visitas)
	}
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, []string{rutaPost}) {
		t.Fatalf("el nuevo intento escribió después de detectar la versión abierta: %v", escrituras)
	}
}

// TestAbrirFalloDelPOSTResponde502SinEscribirMas evita escrituras posteriores a un POST fallido.
func TestAbrirFalloDelPOSTResponde502SinEscribirMas(t *testing.T) {
	crud := prepararCreacion(t)
	crud.Responder("POST /v1/hist_mst_solicitud_cotizacion", http.StatusInternalServerError, `{"Success":false}`)

	_, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	esperarErrorSolicitud(t, err, http.StatusBadGateway, msgResultadoModificacionDesconocido)
	if escrituras := crud.Escrituras(); !reflect.DeepEqual(escrituras, []string{"POST /v1/hist_mst_solicitud_cotizacion"}) {
		t.Fatalf("escrituras = %v: si no se crea la versión no debe haber más escrituras ni borrados", escrituras)
	}
}

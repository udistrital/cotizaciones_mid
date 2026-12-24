package services

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// itemClasificacion es un ítem que la versión de modificación recibe por copia.
type itemClasificacion struct {
	id   int
	tipo int
}

// prepararClasificacion levanta la apertura con una vigente que tiene un ítem por
// cada entrada, y una versión de modificación cuyas relaciones activas son esas
// mismas copias. Cada ítem queda con su tipo de bien o de servicio.
func prepararClasificacion(t *testing.T, items ...itemClasificacion) *crudRutasFalso {
	t.Helper()
	relacionesVigente := make([]string, 0, len(items))
	relacionesNueva := make([]string, 0, len(items))
	for _, item := range items {
		relacionesVigente = append(relacionesVigente, relacionJSON(9000+item.id, idVigenteModificacionPrueba, item.id, true))
		relacionesNueva = append(relacionesNueva, relacionJSON(9200+item.id, idAbiertaModificacionPrueba, item.id, true))
	}
	crud := prepararCreacion(t, relacionesVigente...)
	crud.ResponderConsulta("GET /v1/rel_hist_mst_det_solicitud_cotizacion",
		fmt.Sprintf("MaestroId.Id:%d,Activo:true", idAbiertaModificacionPrueba),
		http.StatusOK, listaRelacionesCRUD(relacionesNueva...))
	for _, item := range items {
		crud.Responder(fmt.Sprintf("GET /v1/hist_det_solicitud_cotizacion/%d", item.id),
			http.StatusOK, detalleTipoRegistroJSON(item.id, 7, item.tipo, true, "REGISTRO_MANUAL"))
	}
	return crud
}

// clasificacionEscrita devuelve el TipoBienServicioId del último PUT de la versión
// de modificación. El valor nil significa NULL en el CRUD.
func clasificacionEscrita(t *testing.T, crud *crudRutasFalso) any {
	t.Helper()
	cuerpo := crud.Cuerpo(fmt.Sprintf("PUT /v1/hist_mst_solicitud_cotizacion/%d", idAbiertaModificacionPrueba))
	if cuerpo == nil {
		t.Fatalf("la versión de modificación no se escribió al recalcular la clasificación")
	}
	valor, existe := cuerpo["TipoBienServicioId"]
	if !existe {
		t.Fatalf("el cuerpo del PUT no trae TipoBienServicioId")
	}
	return valor
}

// --- Clasificación al abrir (subgrupo 2.5) ---

func TestAbrirClasificaConItemsDeBienComoBien(t *testing.T) {
	crud := prepararClasificacion(t, itemClasificacion{id: 101, tipo: idBienPrueba})

	if _, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba); err != nil {
		t.Fatalf("Abrir devolvió error: %v", err)
	}
	if valor := clasificacionEscrita(t, crud); valor != float64(idBienPrueba) {
		t.Fatalf("TipoBienServicioId = %v, se esperaba %d (bien)", valor, idBienPrueba)
	}
}

func TestAbrirClasificaConItemsDeServicioComoServicio(t *testing.T) {
	crud := prepararClasificacion(t, itemClasificacion{id: 102, tipo: idServicioPrueba})

	if _, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba); err != nil {
		t.Fatalf("Abrir devolvió error: %v", err)
	}
	if valor := clasificacionEscrita(t, crud); valor != float64(idServicioPrueba) {
		t.Fatalf("TipoBienServicioId = %v, se esperaba %d (servicio)", valor, idServicioPrueba)
	}
}

func TestAbrirClasificaConBienYServicioComoMixta(t *testing.T) {
	crud := prepararClasificacion(t,
		itemClasificacion{id: 101, tipo: idBienPrueba},
		itemClasificacion{id: 102, tipo: idServicioPrueba},
	)

	if _, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba); err != nil {
		t.Fatalf("Abrir devolvió error: %v", err)
	}
	if valor := clasificacionEscrita(t, crud); valor != float64(idMixtaPrueba) {
		t.Fatalf("TipoBienServicioId = %v, se esperaba %d (mixta)", valor, idMixtaPrueba)
	}
}

func TestAbrirSinItemsDejaClasificacionNulaAunqueLaVigenteTengaUna(t *testing.T) {
	// La vigente del fixture trae TipoBienServicioId 8213; sin ítems copiados la
	// modificación no debe heredarlo.
	crud := prepararClasificacion(t)

	if _, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba); err != nil {
		t.Fatalf("Abrir devolvió error: %v", err)
	}
	if valor := clasificacionEscrita(t, crud); valor != nil {
		t.Fatalf("TipoBienServicioId = %v, se esperaba null sin ítems", valor)
	}
}

func TestAbrirRespuestaMuestraLaClasificacionGuardada(t *testing.T) {
	crud := prepararClasificacion(t,
		itemClasificacion{id: 101, tipo: idBienPrueba},
		itemClasificacion{id: 102, tipo: idServicioPrueba},
	)
	// Tras el recálculo, el CRUD devuelve la versión con la clasificación escrita.
	crud.Responder(fmt.Sprintf("GET /v1/hist_mst_solicitud_cotizacion/%d", idAbiertaModificacionPrueba),
		http.StatusOK, objetoVersionCRUD(fmt.Sprintf(
			`{"Id":%d,"MstSolicitudCotizacionId":{"Id":%d},"EstadoId":%d,"RegistroActual":false,"Activo":true,"TipoBienServicioId":%d}`,
			idAbiertaModificacionPrueba, idMstModificacionPrueba, estadoModificandoPrueba, idMixtaPrueba)))

	resultado, err := servicioModificacionPrueba().Abrir(context.Background(), idMstModificacionPrueba, cuerpoModificacionPrueba)
	if err != nil {
		t.Fatalf("Abrir devolvió error: %v", err)
	}
	if valor := resultado.Data.Solicitud["TipoBienServicioId"]; valor != float64(idMixtaPrueba) {
		t.Fatalf("Solicitud.TipoBienServicioId = %v, se esperaba la clasificación guardada %d", valor, idMixtaPrueba)
	}
}

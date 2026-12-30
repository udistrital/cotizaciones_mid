package services

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func versionHistorialJSON(id, mstID, estadoID int, vigente bool, anterior int, fechaCreacion string, usuarioID int) string {
	anteriorJSON := "null"
	if anterior > 0 {
		anteriorJSON = fmt.Sprintf(`{"Id":%d}`, anterior)
	}
	return fmt.Sprintf(`{"Id":%d,"MstSolicitudCotizacionId":{"Id":%d},"EstadoId":%d,"RegistroActual":%t,"AnteriorId":%s,`+
		`"Activo":true,"FechaCreacion":%q,"FechaModificacion":%q,"UsuarioCreacionId":%d}`,
		id, mstID, estadoID, vigente, anteriorJSON, fechaCreacion, fechaCreacion, usuarioID)
}

func listaHistorialJSON(versiones ...string) string {
	datos := "["
	for i, v := range versiones {
		if i > 0 {
			datos += ","
		}
		datos += v
	}
	datos += "]"
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":%s,"Total":%d}`, datos, len(versiones))
}

func nuevoServicioVersiones() *SolicitudVersionesService {
	return NewSolicitudVersionesService(NewSolicitudService(
		SolicitudConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT"},
		NewParametroResolver(),
	))
}

func TestListarVersionesOrdenaYNumera(t *testing.T) {
	nuevoParametrosPorId(t, map[int]string{
		8194: parametroRespuesta(8194, "Borrador", "BORRADOR_COT", "EST_SOL_COT"),
		8195: parametroRespuesta(8195, "Enviada a proveedores", "ENVIADA_PROV_COT", "EST_SOL_COT"),
		8196: parametroRespuesta(8196, "Modificando solicitud", "MODIFICANDO_SOL_COT", "EST_SOL_COT"),
	})
	nuevoTercerosFalso(t, map[int]string{100: "Ana Solicitante", 101: "Luis Modificador"})
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Secuencia("GET /v1/hist_mst_solicitud_cotizacion",
		listaHistorialJSON(
			versionHistorialJSON(30, 10, 8196, true, 10, "2026-12-12T10:00:00-05:00", 100),
		),
		listaHistorialJSON(
			versionHistorialJSON(10, 10, 8195, false, 0, "2026-12-01T09:00:00-05:00", 100),
			versionHistorialJSON(30, 10, 8196, true, 10, "2026-12-12T10:00:00-05:00", 100),
			versionHistorialJSON(20, 10, 8194, false, 10, "2026-12-05T09:00:00-05:00", 101),
		),
	)

	tercero := 100
	resultado, err := nuevoServicioVersiones().Listar(context.Background(), 30, &tercero)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if resultado.SolicitudId != 10 || resultado.VersionActualId != 30 || resultado.Total != 3 {
		t.Fatalf("resumen inesperado: %+v", resultado)
	}
	if len(resultado.Versiones) != 3 {
		t.Fatalf("se esperaban 3 versiones: %+v", resultado.Versiones)
	}
	// La respuesta se ordena de la más reciente a la más antigua, pero el
	// número se asigna desde la original.
	if resultado.Versiones[0].VersionId != 30 || resultado.Versiones[0].Numero != 3 ||
		!resultado.Versiones[0].Vigente || resultado.Versiones[0].EstadoNombre != "Modificando solicitud" {
		t.Fatalf("primera versión inesperada: %+v", resultado.Versiones[0])
	}
	if resultado.Versiones[2].VersionId != 10 || resultado.Versiones[2].Numero != 1 ||
		resultado.Versiones[2].Vigente || resultado.Versiones[2].AnteriorId != nil {
		t.Fatalf("versión original inesperada: %+v", resultado.Versiones[2])
	}
	if resultado.Versiones[1].VersionId != 20 || resultado.Versiones[1].Numero != 2 ||
		resultado.Versiones[1].AnteriorId == nil || *resultado.Versiones[1].AnteriorId != 10 {
		t.Fatalf("versión intermedia inesperada: %+v", resultado.Versiones[1])
	}
	if resultado.Versiones[0].UsuarioNombre != "Ana Solicitante" {
		t.Fatalf("usuario no resuelto: %+v", resultado.Versiones[0])
	}
	q := crud.Consultas("GET /v1/hist_mst_solicitud_cotizacion")
	if len(q) != 2 || q[1].Get("query") != "MstSolicitudCotizacionId.Id:10,Activo:true" ||
		q[1].Get("limit") != "0" {
		t.Fatalf("consulta de versiones inesperada: %+v", q)
	}
}

func TestListarVersionesRechazaTerceroAjeno(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	crud.Responder("GET /v1/mst_solicitud_cotizacion/10", http.StatusOK, mstJSON(10, true))
	crud.Responder("GET /v1/hist_mst_solicitud_cotizacion", http.StatusOK,
		listaHistorialJSON(versionHistorialJSON(20, 10, 8195, true, 0, "2026-12-10T10:00:00-05:00", 100)))

	tercero := 999
	_, err := nuevoServicioVersiones().Listar(context.Background(), 20, &tercero)
	if statusDe(t, err) != http.StatusForbidden {
		t.Fatalf("status inesperado: %v", err)
	}
	if visitas := crud.Visitas("GET /v1/hist_mst_solicitud_cotizacion"); visitas != 1 {
		t.Fatalf("no se debía listar versiones con tercero ajeno: %d", visitas)
	}
}

func TestNumeracionCaeAlOrdenCronologicoSiNoHayCadenaCompleta(t *testing.T) {
	versiones := []histSolicitud{
		{Id: 5, Activo: true, FechaCreacion: ptr("2026-12-03"), MstSolicitudCotizacionId: &referencia{Id: 1}},
		{Id: 3, Activo: true, FechaCreacion: ptr("2026-12-01"), MstSolicitudCotizacionId: &referencia{Id: 1}},
		{Id: 4, Activo: false, FechaCreacion: ptr("2026-12-02"), MstSolicitudCotizacionId: &referencia{Id: 1}},
	}
	ordenadas := versionesNumeradas(versiones)
	if len(ordenadas) != 2 || ordenadas[0].Version.Id != 3 || ordenadas[0].Numero != 1 ||
		ordenadas[1].Version.Id != 5 || ordenadas[1].Numero != 2 {
		t.Fatalf("orden inesperado: %+v", ordenadas)
	}
}

func ptr(valor string) *string { return &valor }

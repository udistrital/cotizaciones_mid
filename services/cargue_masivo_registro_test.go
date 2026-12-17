package services

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

const rutaCargueMasivoCRUD = "POST /v1/cargue_masivo"

// loteRegistroPrueba es un resumen con una fila creada y una rechazada.
func loteRegistroPrueba() ResultadoLote {
	return ResultadoLote{
		Correctos: []ResultadoCreado{{Idx: 3, DetSolicitudCotizacionId: 1, HistDetSolicitudCotizacionId: 201}},
		Erroneos:  []ResultadoRechazado{{Idx: 4, Columna: "G", Valor: ptrPrueba("0,001"), Error: motivoCantidadNoValida}},
	}
}

// crudRegistroPrueba simula el CRUD con la escritura de cargue_masivo respondida
// con la secuencia de estados dada.
func crudRegistroPrueba(t *testing.T, estados []int, cuerpos []string) *crudRutasFalso {
	t.Helper()
	crud := nuevoCRUDRutasFalso()
	respuestasRuta(crud, rutaCargueMasivoCRUD, estados, cuerpos)
	nuevoCRUDRutas(t, crud)
	return crud
}

func TestRegistroCargueEnviaCamposYResumenComoRespuesta(t *testing.T) {
	crud := crudRegistroPrueba(t, []int{http.StatusCreated},
		[]string{`{"Success":true,"Status":"201","Data":{"Id":77}}`})

	enlace := "https://plantilla.example/cargue.xlsx"
	if err := registrarCargue(context.Background(), 5, enlace, 6635, loteRegistroPrueba()); err != nil {
		t.Fatalf("registrarCargue err = %v", err)
	}
	if n := crud.Visitas(rutaCargueMasivoCRUD); n != 1 {
		t.Fatalf("escrituras de cargue_masivo = %d, se esperaba 1 sin fallos", n)
	}
	cuerpo := crud.Cuerpo(rutaCargueMasivoCRUD)
	if cuerpo["CargadoPorTerceroId"] != float64(6635) || cuerpo["EnlacePlantilla"] != enlace {
		t.Fatalf("CargadoPorTerceroId/EnlacePlantilla = %v/%v", cuerpo["CargadoPorTerceroId"], cuerpo["EnlacePlantilla"])
	}
	if cuerpo["TotalRegistros"] != float64(2) || cuerpo["Aceptados"] != float64(1) || cuerpo["Rechazados"] != float64(1) {
		t.Fatalf("totales = %v/%v/%v, se esperaban 2/1/1", cuerpo["TotalRegistros"], cuerpo["Aceptados"], cuerpo["Rechazados"])
	}
	if cuerpo["Activo"] != true {
		t.Fatalf("Activo = %v, se esperaba true", cuerpo["Activo"])
	}
	if hist, ok := cuerpo["HistMstSolicitudCotizacionId"].(map[string]any); !ok || hist["Id"] != float64(5) {
		t.Fatalf("HistMstSolicitudCotizacionId = %v, se esperaba {Id: 5}", cuerpo["HistMstSolicitudCotizacionId"])
	}

	respuesta, ok := cuerpo["Respuesta"].(string)
	if !ok {
		t.Fatalf("Respuesta = %T, se esperaba texto JSON", cuerpo["Respuesta"])
	}
	var resumen map[string][]map[string]any
	if err := json.Unmarshal([]byte(respuesta), &resumen); err != nil {
		t.Fatalf("Respuesta no es JSON válido: %v", err)
	}
	correcto := resumen["Correctos"]
	if len(correcto) != 1 || correcto[0]["Idx"] != float64(3) ||
		correcto[0]["DetSolicitudCotizacionId"] != float64(1) || correcto[0]["HistDetSolicitudCotizacionId"] != float64(201) {
		t.Fatalf("Correctos = %v", correcto)
	}
	erroneo := resumen["Erróneos"]
	if len(erroneo) != 1 || erroneo[0]["Idx"] != float64(4) || erroneo[0]["Error"] != motivoCantidadNoValida ||
		erroneo[0]["Columna"] != "G" || erroneo[0]["Valor"] != "0,001" {
		t.Fatalf("Erróneos = %v", erroneo)
	}
}

func TestRegistroCargueFallaTresVecesResponde502(t *testing.T) {
	crud := crudRegistroPrueba(t, []int{http.StatusInternalServerError}, []string{`{"Success":false}`})

	if err := registrarCargue(context.Background(), 5, "https://x", 6635, loteRegistroPrueba()); err == nil {
		t.Fatal("registrarCargue no devolvió error con tres intentos fallidos")
	}
	if n := crud.Visitas(rutaCargueMasivoCRUD); n != 3 {
		t.Fatalf("intentos de registro = %d, se esperaban 3", n)
	}
}

func TestRegistroCargueReintentoExitosoConfirma(t *testing.T) {
	crud := crudRegistroPrueba(t,
		[]int{http.StatusInternalServerError, http.StatusCreated},
		[]string{`{"Success":false}`, `{"Success":true,"Status":"201","Data":{"Id":77}}`})

	if err := registrarCargue(context.Background(), 5, "https://x", 6635, loteRegistroPrueba()); err != nil {
		t.Fatalf("registrarCargue err = %v, se esperaba éxito en el segundo intento", err)
	}
	if n := crud.Visitas(rutaCargueMasivoCRUD); n != 2 {
		t.Fatalf("intentos de registro = %d, se esperaban 2", n)
	}
}

// contenidoCargueValido es una plantilla de una hoja con una fila de bien válida.
func contenidoCargueValido(t *testing.T) []byte {
	t.Helper()
	celdas := map[string]any{"A1": "Carga de ítems de solicitud"}
	for k, v := range encabezadoCargue("2", "Tipo", "Nombre", "Descripción", "Unidad", "Cantidad") {
		celdas[k] = v
	}
	celdas["A3"], celdas["B3"], celdas["C3"], celdas["D3"], celdas["E3"] =
		"Bien", "Bien 1", descripcionValidaPrueba, "UNIDAD", "2"
	return crearXlsxPrueba(t, celdas)
}

// contenidoCargueSinFilasValidas tiene una sola fila, con un tipo no permitido.
func contenidoCargueSinFilasValidas(t *testing.T) []byte {
	t.Helper()
	celdas := map[string]any{"A1": "Carga de ítems de solicitud"}
	for k, v := range encabezadoCargue("2", "Tipo", "Nombre", "Descripción", "Unidad", "Cantidad") {
		celdas[k] = v
	}
	celdas["A3"], celdas["B3"], celdas["C3"], celdas["D3"], celdas["E3"] =
		"Bienes y servicios", "Bien 1", descripcionValidaPrueba, "UNIDAD", "2"
	return crearXlsxPrueba(t, celdas)
}

func TestCargueMasivoFalloDeRegistroResponde502ConResumen(t *testing.T) {
	crud := prepararLote(t, estadoBorradorPrueba)
	respuestasRuta(crud, rutaCargueMasivoCRUD, []int{http.StatusInternalServerError}, []string{`{"Success":false}`})
	nuevoParametrosFalso(t, &parametrosFalso{status: http.StatusOK, cuerpo: cuerpoUnidadesPrueba})

	res, err := servicioItemsCodigos().CargueMasivo(context.Background(), 5, contenidoCargueValido(t), "https://x", 6635)
	if err != nil {
		t.Fatalf("CargueMasivo err = %v, el fallo de registro se responde con Estado 502", err)
	}
	if res.Estado != http.StatusBadGateway || res.Registrado || len(res.Lote.Correctos) != 1 {
		t.Fatalf("resultado = estado %d registrado %v correctos %d, se esperaba 502 sin registro con 1 correcto",
			res.Estado, res.Registrado, len(res.Lote.Correctos))
	}
	if n := crud.Visitas(rutaCargueMasivoCRUD); n != 3 {
		t.Fatalf("intentos de registro = %d, se esperaban 3", n)
	}
}

func TestCargueMasivoRegistraYResponde201(t *testing.T) {
	crud := prepararLote(t, estadoBorradorPrueba)
	respuestasRuta(crud, rutaCargueMasivoCRUD, []int{http.StatusCreated}, []string{`{"Success":true,"Status":"201","Data":{"Id":77}}`})
	nuevoParametrosFalso(t, &parametrosFalso{status: http.StatusOK, cuerpo: cuerpoUnidadesPrueba})

	res, err := servicioItemsCodigos().CargueMasivo(context.Background(), 5, contenidoCargueValido(t), "https://x", 6635)
	if err != nil {
		t.Fatalf("CargueMasivo err = %v", err)
	}
	if res.Estado != http.StatusCreated || !res.Registrado {
		t.Fatalf("resultado = estado %d registrado %v, se esperaba 201 registrado", res.Estado, res.Registrado)
	}
	if n := crud.Visitas(rutaCargueMasivoCRUD); n != 1 {
		t.Fatalf("escrituras de cargue_masivo = %d, se esperaba 1", n)
	}
}

func TestCargueMasivoSinFilasAceptadasRegistraAceptadosEnCeroYResponde206(t *testing.T) {
	crud := prepararLote(t, estadoBorradorPrueba)
	respuestasRuta(crud, rutaCargueMasivoCRUD, []int{http.StatusCreated}, []string{`{"Success":true,"Status":"201","Data":{"Id":77}}`})
	nuevoParametrosFalso(t, &parametrosFalso{status: http.StatusOK, cuerpo: cuerpoUnidadesPrueba})

	res, err := servicioItemsCodigos().CargueMasivo(context.Background(), 5, contenidoCargueSinFilasValidas(t), "https://x", 6635)
	if err != nil {
		t.Fatalf("CargueMasivo err = %v", err)
	}
	if res.Estado != http.StatusPartialContent || !res.Registrado {
		t.Fatalf("resultado = estado %d registrado %v, se esperaba 206 registrado", res.Estado, res.Registrado)
	}
	if aceptados := crud.Cuerpo(rutaCargueMasivoCRUD)["Aceptados"]; aceptados != float64(0) {
		t.Fatalf("Aceptados = %v, se esperaba 0", aceptados)
	}
	if n := crud.Visitas(rutaPostItemLote); n != 0 {
		t.Fatalf("ítems escritos = %d, se esperaban 0", n)
	}
}

func TestCargueMasivoEnlaceVacioResponde400SinConsultar(t *testing.T) {
	crud := prepararLote(t, estadoBorradorPrueba)

	_, err := servicioItemsCodigos().CargueMasivo(context.Background(), 5, contenidoCargueValido(t), "  ", 6635)
	comprobarStatus(t, err, http.StatusBadRequest)
	if n := len(crud.Escrituras()); n != 0 {
		t.Fatalf("escrituras = %d, se esperaban 0", n)
	}
}

func TestCargueMasivoVersionInexistenteResponde404SinCrear(t *testing.T) {
	crud := prepararLote(t, estadoBorradorPrueba)
	respuestasRuta(crud, rutaVersionLote, []int{http.StatusNotFound}, []string{`{"Success":false}`})
	nuevoParametrosFalso(t, &parametrosFalso{status: http.StatusOK, cuerpo: cuerpoUnidadesPrueba})

	_, err := servicioItemsCodigos().CargueMasivo(context.Background(), 5, contenidoCargueValido(t), "https://x", 6635)
	comprobarStatus(t, err, http.StatusNotFound)
	if n := crud.Visitas(rutaPostItemLote); n != 0 {
		t.Fatalf("ítems escritos = %d, se esperaban 0", n)
	}
}

func TestRegistroCargueRechazadosCuentaFilasDistintas(t *testing.T) {
	crud := crudRegistroPrueba(t, []int{http.StatusCreated}, []string{`{"Success":true,"Status":"201","Data":{"Id":77}}`})
	lote := ResultadoLote{
		Correctos: []ResultadoCreado{{Idx: 3, DetSolicitudCotizacionId: 1, HistDetSolicitudCotizacionId: 201}},
		Erroneos: []ResultadoRechazado{
			{Idx: 4, Error: motivoTipoNoPermitido},
			{Idx: 4, Error: motivoUnidadNoEncontrada},
		},
	}

	if err := registrarCargue(context.Background(), 5, "https://x", 6635, lote); err != nil {
		t.Fatalf("registrarCargue err = %v", err)
	}
	cuerpo := crud.Cuerpo(rutaCargueMasivoCRUD)
	if cuerpo["Rechazados"] != float64(1) {
		t.Fatalf("Rechazados = %v, se esperaba 1 fila rechazada con dos errores", cuerpo["Rechazados"])
	}
	if cuerpo["TotalRegistros"] != float64(2) {
		t.Fatalf("TotalRegistros = %v, se esperaban 2 filas", cuerpo["TotalRegistros"])
	}
}

func TestRegistroCargueErroneosConColumnaYValorEnElResumen(t *testing.T) {
	crud := crudRegistroPrueba(t, []int{http.StatusCreated}, []string{`{"Success":true,"Status":"201","Data":{"Id":77}}`})
	valor := "QUILO"
	lote := ResultadoLote{
		Correctos: []ResultadoCreado{},
		Erroneos:  []ResultadoRechazado{{Idx: 4, Columna: "F", Valor: &valor, Error: motivoUnidadNoEncontrada}},
	}

	if err := registrarCargue(context.Background(), 5, "https://x", 6635, lote); err != nil {
		t.Fatalf("registrarCargue err = %v", err)
	}
	respuesta, _ := crud.Cuerpo(rutaCargueMasivoCRUD)["Respuesta"].(string)
	var resumen map[string][]map[string]any
	if err := json.Unmarshal([]byte(respuesta), &resumen); err != nil {
		t.Fatalf("Respuesta no es JSON válido: %v", err)
	}
	erroneo := resumen["Erróneos"]
	if len(erroneo) != 1 || erroneo[0]["Columna"] != "F" || erroneo[0]["Valor"] != "QUILO" {
		t.Fatalf("Erróneos = %v, se esperaban Columna F y Valor QUILO", erroneo)
	}
}

func TestResultadoRechazadoJSONConColumnaYValorONulo(t *testing.T) {
	valor := "QUILO"
	conValor, err := json.Marshal(ResultadoRechazado{Idx: 4, Columna: "F", Valor: &valor, Error: motivoUnidadNoEncontrada})
	if err != nil {
		t.Fatalf("Marshal err = %v", err)
	}
	var a map[string]any
	if err := json.Unmarshal(conValor, &a); err != nil {
		t.Fatalf("Unmarshal err = %v", err)
	}
	if a["Idx"] != float64(4) || a["Columna"] != "F" || a["Valor"] != "QUILO" || a["Error"] != motivoUnidadNoEncontrada {
		t.Fatalf("entrada con valor = %v", a)
	}

	sinValor, err := json.Marshal(ResultadoRechazado{Idx: 3, Error: motivoNoRegistrarItem})
	if err != nil {
		t.Fatalf("Marshal err = %v", err)
	}
	var b map[string]any
	if err := json.Unmarshal(sinValor, &b); err != nil {
		t.Fatalf("Unmarshal err = %v", err)
	}
	valorPresente, existe := b["Valor"]
	if !existe || valorPresente != nil || b["Columna"] != "" {
		t.Fatalf("motivo de lote = %v, se esperaban Columna vacía y Valor null presente", b)
	}
}

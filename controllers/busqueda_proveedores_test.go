package controllers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/xuri/excelize/v2"

	"github.com/udistrital/cotizaciones_mid/models"
	"github.com/udistrital/cotizaciones_mid/services"
	"github.com/udistrital/cotizaciones_mid/utils"
)

type servicioBusquedaArchivoPrueba struct {
	proveedores []models.ProveedorCoincidente
	err         error
	llamado     bool
}

func (f *servicioBusquedaArchivoPrueba) Buscar(
	_ context.Context,
	_ int,
) ([]models.ProveedorCoincidente, error) {
	f.llamado = true
	return f.proveedores, f.err
}

func ejecutarGetArchivoPrueba(
	t *testing.T,
	servicio BusquedaProveedoresServicio,
	id string,
) *httptest.ResponseRecorder {
	t.Helper()

	anterior := busquedaProveedoresServicio
	ConfigurarBusquedaProveedoresService(servicio)
	t.Cleanup(func() {
		ConfigurarBusquedaProveedoresService(anterior)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/proveedores/actividad_economica/solicitud/"+id+"/archivo", nil)

	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", id)

	controller := &BusquedaProveedoresController{}
	controller.Init(ctx, "BusquedaProveedoresController", "GetArchivo", controller)
	controller.GetArchivo()

	return rec
}

func TestGetArchivoProveedoresExitoso(t *testing.T) {
	servicio := &servicioBusquedaArchivoPrueba{
		proveedores: []models.ProveedorCoincidente{
			{
				ProveedorId:           10,
				TerceroId:             20,
				NombreCompleto:        "Proveedor de prueba",
				TipoDocumento:         "NIT",
				NumeroDocumento:       "900123456",
				ActividadesEconomicas: []int{123, 456},
			},
		},
	}

	rec := ejecutarGetArchivoPrueba(t, servicio, "9428")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}

	var respuesta struct {
		utils.APIResponse
		Data models.ArchivoBase64 `json:"Data"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &respuesta); err != nil {
		t.Fatalf("respuesta JSON inválida: %v", err)
	}

	if !respuesta.Success || respuesta.Status != "200" {
		t.Fatalf("envelope inesperado: %+v", respuesta.APIResponse)
	}

	if respuesta.Data.NombreArchivo != "proveedores_coincidentes_solicitud_9428.xlsx" {
		t.Fatalf("nombre inesperado: %s", respuesta.Data.NombreArchivo)
	}

	if respuesta.Data.TipoArchivo != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("MIME inesperado: %s", respuesta.Data.TipoArchivo)
	}

	contenido, err := base64.StdEncoding.DecodeString(respuesta.Data.ContenidoBase64)
	if err != nil {
		t.Fatalf("Base64 inválido: %v", err)
	}

	libro, err := excelize.OpenReader(bytes.NewReader(contenido))
	if err != nil {
		t.Fatalf("el contenido no es un XLSX válido: %v", err)
	}
	defer libro.Close()

	nombre, err := libro.GetCellValue("Proveedores coincidentes", "C2")
	if err != nil {
		t.Fatal(err)
	}
	if nombre != "Proveedor de prueba" {
		t.Fatalf("nombre en Excel = %q", nombre)
	}

	if !servicio.llamado {
		t.Fatal("el servicio de búsqueda no fue invocado")
	}
}

func TestGetArchivoProveedoresIdInvalido(t *testing.T) {
	servicio := &servicioBusquedaArchivoPrueba{}

	rec := ejecutarGetArchivoPrueba(t, servicio, "abc")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
	}

	if servicio.llamado {
		t.Fatal("no se debía invocar el servicio con un ID inválido")
	}
}

func TestGetArchivoProveedoresErrorBusqueda(t *testing.T) {
	servicio := &servicioBusquedaArchivoPrueba{
		err: &services.ActividadEconomicaError{
			StatusCode: http.StatusBadGateway,
			Message:    "Error consultando proveedores",
		},
	}

	rec := ejecutarGetArchivoPrueba(t, servicio, "9428")

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("código = %d, se esperaba 502\\n%s", rec.Code, rec.Body.String())
	}

	if !servicio.llamado {
		t.Fatal("el servicio de búsqueda debía ser invocado")
	}
}

func ejecutarGetAllBusquedaPrueba(
	t *testing.T,
	servicio BusquedaProveedoresServicio,
	id string,
) *httptest.ResponseRecorder {
	t.Helper()

	anterior := busquedaProveedoresServicio
	ConfigurarBusquedaProveedoresService(servicio)
	t.Cleanup(func() {
		ConfigurarBusquedaProveedoresService(anterior)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodGet,
		"/v1/proveedores/actividad_economica/solicitud/"+id,
		nil,
	)

	ctx := beecontext.NewContext()
	ctx.Reset(rec, req)
	ctx.Input.SetParam(":idSolicitud", id)

	controller := &BusquedaProveedoresController{}
	controller.Init(ctx, "BusquedaProveedoresController", "GetAll", controller)
	controller.GetAll()

	return rec
}

func TestGetAllProveedoresExitoso(t *testing.T) {
	servicio := &servicioBusquedaArchivoPrueba{
		proveedores: []models.ProveedorCoincidente{
			{
				ProveedorId:           10,
				TerceroId:             20,
				NombreCompleto:        "Proveedor de prueba",
				TipoDocumento:         "NIT",
				NumeroDocumento:       "900123456",
				ActividadesEconomicas: []int{123, 456},
			},
		},
	}

	rec := ejecutarGetAllBusquedaPrueba(t, servicio, "9428")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}

	var respuesta struct {
		utils.APIResponse
		Data []models.ProveedorCoincidente `json:"Data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &respuesta); err != nil {
		t.Fatalf("respuesta JSON inválida: %v", err)
	}

	if !respuesta.Success || respuesta.Status != "200" {
		t.Fatalf("envelope inesperado: %+v", respuesta.APIResponse)
	}
	if len(respuesta.Data) != 1 {
		t.Fatalf("se recibieron %d proveedores; se esperaba 1", len(respuesta.Data))
	}
	if respuesta.Data[0].ProveedorId != 10 || respuesta.Data[0].TerceroId != 20 {
		t.Fatalf("proveedor inesperado: %+v", respuesta.Data[0])
	}
	if !servicio.llamado {
		t.Fatal("el servicio de búsqueda no fue invocado")
	}
}

func TestGetAllProveedoresIdInvalido(t *testing.T) {
	servicio := &servicioBusquedaArchivoPrueba{}

	rec := ejecutarGetAllBusquedaPrueba(t, servicio, "abc")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("código = %d, se esperaba 400\n%s", rec.Code, rec.Body.String())
	}
	if servicio.llamado {
		t.Fatal("no se debía invocar el servicio con un ID inválido")
	}
}

func TestGetAllProveedoresErrorBusqueda(t *testing.T) {
	servicio := &servicioBusquedaArchivoPrueba{
		err: &services.ActividadEconomicaError{
			StatusCode: http.StatusBadGateway,
			Message:    "Error consultando proveedores",
		},
	}

	rec := ejecutarGetAllBusquedaPrueba(t, servicio, "9428")

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("código = %d, se esperaba 502\n%s", rec.Code, rec.Body.String())
	}
	if !servicio.llamado {
		t.Fatal("el servicio de búsqueda debía ser invocado")
	}
}

func TestBusquedaProveedoresServicioNoConfigurado(t *testing.T) {
	rec := ejecutarGetAllBusquedaPrueba(t, nil, "9428")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("GetAll: código = %d, se esperaba 500\n%s", rec.Code, rec.Body.String())
	}

	recArchivo := ejecutarGetArchivoPrueba(t, nil, "9428")
	if recArchivo.Code != http.StatusInternalServerError {
		t.Fatalf("GetArchivo: código = %d, se esperaba 500\n%s",
			recArchivo.Code, recArchivo.Body.String())
	}
}

func TestGetArchivoProveedoresSinResultados(t *testing.T) {
	servicio := &servicioBusquedaArchivoPrueba{
		proveedores: []models.ProveedorCoincidente{},
	}

	rec := ejecutarGetArchivoPrueba(t, servicio, "9428")

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d, se esperaba 200\n%s", rec.Code, rec.Body.String())
	}

	var respuesta struct {
		utils.APIResponse
		Data models.ArchivoBase64 `json:"Data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &respuesta); err != nil {
		t.Fatalf("respuesta JSON inválida: %v", err)
	}

	if !respuesta.Success || respuesta.Status != "200" {
		t.Fatalf("envelope inesperado: %+v", respuesta.APIResponse)
	}

	contenido, err := base64.StdEncoding.DecodeString(respuesta.Data.ContenidoBase64)
	if err != nil {
		t.Fatalf("Base64 inválido: %v", err)
	}

	libro, err := excelize.OpenReader(bytes.NewReader(contenido))
	if err != nil {
		t.Fatalf("el contenido no es un XLSX válido: %v", err)
	}
	defer libro.Close()

	encabezadosEsperados := []string{
		"ID proveedor",
		"ID tercero",
		"Razón social",
		"Tipo documento",
		"Número documento",
		"Actividades económicas coincidentes",
	}

	for i, esperado := range encabezadosEsperados {
		celda, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			t.Fatal(err)
		}
		valor, err := libro.GetCellValue("Proveedores coincidentes", celda)
		if err != nil {
			t.Fatal(err)
		}
		if valor != esperado {
			t.Fatalf("encabezado %s = %q; se esperaba %q", celda, valor, esperado)
		}
	}

	if !servicio.llamado {
		t.Fatal("el servicio de búsqueda no fue invocado")
	}
}

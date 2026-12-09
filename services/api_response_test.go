package services

import (
	"encoding/json"
	"testing"
)

type registroPrueba struct {
	Id int `json:"Id"`
}

func TestDecodeAPIListWithTotalEnvoltorioDelCRUD(t *testing.T) {
	raw := json.RawMessage(`{"Success":true,"Status":"200","Message":"Request successful","Data":[{"Id":1},{"Id":2}],"Total":7}`)

	resultado, err := decodeAPIListWithTotal[registroPrueba](raw)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(resultado.Data) != 2 || resultado.Data[0].Id != 1 || resultado.Data[1].Id != 2 {
		t.Fatalf("Data = %+v", resultado.Data)
	}
	if resultado.Total != 7 {
		t.Fatalf("Total = %d, se esperaba 7", resultado.Total)
	}
}

func TestDecodeAPIListWithTotalSinTotalUsaTamanoDeData(t *testing.T) {
	raw := json.RawMessage(`{"Success":true,"Status":"200","Data":[{"Id":3}]}`)

	resultado, err := decodeAPIListWithTotal[registroPrueba](raw)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if resultado.Total != 1 {
		t.Fatalf("Total = %d, se esperaba 1", resultado.Total)
	}
}

func TestDecodeAPIListWithTotalListaDirecta(t *testing.T) {
	raw := json.RawMessage(`[{"Id":4},{"Id":5}]`)

	resultado, err := decodeAPIListWithTotal[registroPrueba](raw)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(resultado.Data) != 2 || resultado.Total != 2 {
		t.Fatalf("resultado = %+v", resultado)
	}
}

func TestDecodeAPIListWithTotalDataVaciaEsValida(t *testing.T) {
	raw := json.RawMessage(`{"Success":true,"Status":"200","Data":[],"Total":0}`)

	resultado, err := decodeAPIListWithTotal[registroPrueba](raw)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(resultado.Data) != 0 || resultado.Total != 0 {
		t.Fatalf("resultado = %+v", resultado)
	}
}

func TestDecodeAPIListWithTotalSinDataEsError(t *testing.T) {
	raw := json.RawMessage(`{"Success":false,"Status":"404","Message":"not found"}`)

	if _, err := decodeAPIListWithTotal[registroPrueba](raw); err == nil {
		t.Fatal("se esperaba error cuando la respuesta no trae Data")
	}
}

func TestDecodeAPIListWithTotalJSONInvalidoEsError(t *testing.T) {
	if _, err := decodeAPIListWithTotal[registroPrueba](json.RawMessage(`{no es json`)); err == nil {
		t.Fatal("se esperaba error con JSON inválido")
	}
}

func TestDecodeAPIListDevuelveSoloData(t *testing.T) {
	raw := json.RawMessage(`{"Data":[{"Id":9}],"Total":1}`)

	lista, err := decodeAPIList[registroPrueba](raw)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(lista) != 1 || lista[0].Id != 9 {
		t.Fatalf("lista = %+v", lista)
	}
}

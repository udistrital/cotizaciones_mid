package services

import (
	"context"
	"net/http"
	"testing"
)

const cuerpoUnidadesPrueba = `{"Success":true,"Status":"200","Data":[{"Id":8216,"Nombre":"UNIDAD","Activo":true},{"Id":8229,"Nombre":"PALÉ / ESTIBA","Activo":true}],"Total":2}`

func TestCargarCatalogosCargueConsultaUnidadesUnaSolaVez(t *testing.T) {
	falso := &parametrosFalso{status: http.StatusOK, cuerpo: cuerpoUnidadesPrueba}
	nuevoParametrosFalso(t, falso)

	cat, err := servicioItemsCodigos().cargarCatalogosCargue(context.Background())
	if err != nil {
		t.Fatalf("cargarCatalogosCargue err = %v", err)
	}
	if falso.llamadas != 1 {
		t.Fatalf("consultas a Parámetros = %d, se esperaba 1 para UND_MED_COT", falso.llamadas)
	}
	if id := cat.unidades[normalizarCatalogo("palé/estiba")]; id != 8229 {
		t.Fatalf("Id de PALÉ / ESTIBA = %d, se esperaba 8229", id)
	}
	if cat.tipos.Bien != idBienPrueba || cat.tipos.Servicio != idServicioPrueba {
		t.Fatalf("tipos = %+v, se esperaban los de TIP_NEC_COT", cat.tipos)
	}
}

func TestCargarCatalogosCargueParametrosCaidoResponde502(t *testing.T) {
	nuevoParametrosFalso(t, &parametrosFalso{status: http.StatusInternalServerError, cuerpo: `{}`})

	_, err := servicioItemsCodigos().cargarCatalogosCargue(context.Background())
	comprobarStatus(t, err, http.StatusBadGateway)
}

func TestCargarCatalogosCargueUnidadesQueNormalizanIgualResponde502(t *testing.T) {
	nuevoParametrosFalso(t, &parametrosFalso{status: http.StatusOK, cuerpo: `{"Success":true,"Status":"200","Data":[{"Id":1,"Nombre":"PALÉ / ESTIBA","Activo":true},{"Id":2,"Nombre":"PALE/ESTIBA","Activo":true}],"Total":2}`})

	_, err := servicioItemsCodigos().cargarCatalogosCargue(context.Background())
	comprobarStatus(t, err, http.StatusBadGateway)
}

package services

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

// Ids de catálogo y de unidad que usan las pruebas de validación de ítems.
const (
	idBienPrueba     = 8213
	idServicioPrueba = 8214
	idMixtaPrueba    = 8215
	idUnidadPrueba   = 77
)

// resolvedorCodigosItems resuelve por código los parámetros que usa el servicio
// de ítems. Un código ausente devuelve errParametroNoEncontrado.
type resolvedorCodigosItems struct {
	ids map[string]int
}

func (r *resolvedorCodigosItems) ResolverPorCodigo(_ context.Context, _, codigo string) (int, error) {
	if id, ok := r.ids[codigo]; ok {
		return id, nil
	}
	return 0, errParametroNoEncontrado
}

// servicioItemsCodigos crea el servicio de ítems con los estados editables y la
// clasificación resueltos por código.
func servicioItemsCodigos() *DetalleSolicitudService {
	resolvedor := &resolvedorCodigosItems{ids: map[string]int{
		"BORRADOR_COT":        estadoBorradorPrueba,
		"MODIFICANDO_SOL_COT": estadoModificandoPrueba,
		"EN_REVISION_ORD_COT": estadoRevisionPrueba,
		"BIEN":                idBienPrueba,
		"SERVICIO":            idServicioPrueba,
		"BIENES_SERVICIOS":    idMixtaPrueba,
	}}
	solicitud := NewSolicitudService(
		SolicitudConfig{TipoParametroEstadoSolicitud: "EST_SOL_COT", CodigoEstadoBorrador: "BORRADOR_COT"},
		resolvedor,
	)
	return NewDetalleSolicitudService(solicitud, NewResolvedorClasificacion(resolvedor))
}

// apuntarParametrosPrueba levanta el simulado como ParametrosHost, para las
// consultas de unidades de medida.
func apuntarParametrosPrueba(t *testing.T, f *crudRutasFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String("ParametrosHost")
	if err := beego.AppConfig.Set("ParametrosHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar ParametrosHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("ParametrosHost", anterior) })
}

// visitasTotales suma las llamadas recibidas por el simulado.
func visitasTotales(f *crudRutasFalso) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	total := 0
	for _, n := range f.visitas {
		total += n
	}
	return total
}

// unidadJSON arma la respuesta de Parámetros para una unidad de medida.
func unidadJSON(id int, activo bool) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":{"Id":%d,"Activo":%t,"CodigoAbreviacion":"UN"}}`, id, activo)
}

// registroValidoJSON es un POST válido. Cada prueba cambia un campo para
// probar un solo fallo.
func registroValidoJSON(reemplazo map[string]string) []byte {
	campos := map[string]string{
		"DetSolicitudCotizacionId": "7",
		"UsuarioCreacionId":        "6635",
		"Nombre":                   `"Resma de papel"`,
		"Descripcion":              `"Carta, 75 gramos"`,
		"TipoBienServicioId":       "8213",
		"UnidadMedidaId":           "77",
		"Cantidad":                 "12.5",
	}
	return armarCuerpo(campos, reemplazo)
}

// edicionValidaJSON es un PUT válido: no lleva DetSolicitudCotizacionId.
func edicionValidaJSON(reemplazo map[string]string) []byte {
	campos := map[string]string{
		"UsuarioModificacionId": "6635",
		"Nombre":                `"Resma de papel"`,
		"Descripcion":           `"Carta, 75 gramos"`,
		"TipoBienServicioId":    "8213",
		"UnidadMedidaId":        "77",
		"Cantidad":              "12.5",
	}
	return armarCuerpo(campos, reemplazo)
}

// armarCuerpo arma un objeto JSON con los campos base. Un valor vacío en
// reemplazo quita el campo; los demás reemplazan o agregan.
func armarCuerpo(base, reemplazo map[string]string) []byte {
	mezcla := map[string]string{}
	for k, v := range base {
		mezcla[k] = v
	}
	for k, v := range reemplazo {
		if v == "" {
			delete(mezcla, k)
			continue
		}
		mezcla[k] = v
	}
	cuerpo := "{"
	primero := true
	for _, k := range []string{"DetSolicitudCotizacionId", "Nombre", "Descripcion", "TipoBienServicioId", "UnidadMedidaId", "Cantidad", "UsuarioCreacionId", "UsuarioModificacionId", "Estado", "Foo"} {
		v, ok := mezcla[k]
		if !ok {
			continue
		}
		if !primero {
			cuerpo += ","
		}
		primero = false
		cuerpo += fmt.Sprintf(`%q:%s`, k, v)
	}
	return []byte(cuerpo + "}")
}

func TestValidarRegistroTipoAjenoResponde400SinConsultar(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	apuntarParametrosPrueba(t, parametros)

	casos := map[string]map[string]string{
		"mixta":   {"TipoBienServicioId": "8215"},
		"ausente": {"TipoBienServicioId": ""},
		"cero":    {"TipoBienServicioId": "0"},
		"otro":    {"TipoBienServicioId": "9999"},
	}
	for nombre, reemplazo := range casos {
		t.Run(nombre, func(t *testing.T) {
			_, err := servicioItemsCodigos().validarRegistro(context.Background(), registroValidoJSON(reemplazo))
			comprobarStatus(t, err, http.StatusBadRequest)
		})
	}
	if visitas := visitasTotales(crud) + visitasTotales(parametros); visitas != 0 {
		t.Fatalf("se consultaron servicios con un tipo ajeno: %d llamadas", visitas)
	}
}

func TestValidarRegistroCantidadInvalidaResponde400SinConsultar(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	apuntarParametrosPrueba(t, parametros)

	casos := map[string]string{
		"cero":                 "0",
		"cero con decimales":   "0.00",
		"negativa":             "-1",
		"13 enteros":           "1000000000000",
		"tres decimales":       "1.234",
		"texto":                `"5"`,
		"notacion exponencial": "1e3",
		"nula":                 "null",
	}
	for nombre, valor := range casos {
		t.Run(nombre, func(t *testing.T) {
			cuerpo := registroValidoJSON(map[string]string{"Cantidad": valor})
			_, err := servicioItemsCodigos().validarRegistro(context.Background(), cuerpo)
			comprobarStatus(t, err, http.StatusBadRequest)
		})
	}
	t.Run("ausente", func(t *testing.T) {
		cuerpo := registroValidoJSON(map[string]string{"Cantidad": ""})
		_, err := servicioItemsCodigos().validarRegistro(context.Background(), cuerpo)
		comprobarStatus(t, err, http.StatusBadRequest)
	})
	if visitas := visitasTotales(crud) + visitasTotales(parametros); visitas != 0 {
		t.Fatalf("se consultaron servicios con una cantidad inválida: %d llamadas", visitas)
	}
}

func TestValidarRegistroCantidadLimiteAceptada(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	parametros.Responder("GET /v1/parametro/77", http.StatusOK, unidadJSON(idUnidadPrueba, true))
	apuntarParametrosPrueba(t, parametros)

	for _, valor := range []string{"1", "0.01", "12.5", "999999999999", "999999999999.99"} {
		t.Run(valor, func(t *testing.T) {
			cuerpo := registroValidoJSON(map[string]string{"Cantidad": valor})
			registro, err := servicioItemsCodigos().validarRegistro(context.Background(), cuerpo)
			if err != nil {
				t.Fatalf("la cantidad %s debe aceptarse: %v", valor, err)
			}
			if string(registro.Cantidad) != valor {
				t.Fatalf("Cantidad = %s, se esperaba %s sin cambios", registro.Cantidad, valor)
			}
		})
	}
}

func TestValidarRegistroUnidadInexistenteResponde400(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	parametros.Responder("GET /v1/parametro/77", http.StatusNotFound, `{"Success":false,"Status":"404","Data":null}`)
	apuntarParametrosPrueba(t, parametros)

	_, err := servicioItemsCodigos().validarRegistro(context.Background(), registroValidoJSON(nil))
	comprobarStatus(t, err, http.StatusBadRequest)
	if visitas := visitasTotales(crud); visitas != 0 {
		t.Fatalf("se escribió o consultó el CRUD de ítems con una unidad inexistente: %d llamadas", visitas)
	}
}

func TestValidarRegistroUnidadInactivaResponde400(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	parametros.Responder("GET /v1/parametro/77", http.StatusOK, unidadJSON(idUnidadPrueba, false))
	apuntarParametrosPrueba(t, parametros)

	_, err := servicioItemsCodigos().validarRegistro(context.Background(), registroValidoJSON(nil))
	comprobarStatus(t, err, http.StatusBadRequest)
}

func TestValidarRegistroParametrosCaidoResponde502(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	parametros.Responder("GET /v1/parametro/77", http.StatusInternalServerError, `{"Success":false}`)
	apuntarParametrosPrueba(t, parametros)

	_, err := servicioItemsCodigos().validarRegistro(context.Background(), registroValidoJSON(nil))
	comprobarStatus(t, err, http.StatusBadGateway)
}

func TestValidarRegistroSinDetSolicitudCotizacionIdResponde400SinConsultar(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	apuntarParametrosPrueba(t, parametros)

	casos := map[string]string{"ausente": "", "cero": "0", "negativo": "-2"}
	for nombre, valor := range casos {
		t.Run(nombre, func(t *testing.T) {
			cuerpo := registroValidoJSON(map[string]string{"DetSolicitudCotizacionId": valor})
			_, err := servicioItemsCodigos().validarRegistro(context.Background(), cuerpo)
			comprobarStatus(t, err, http.StatusBadRequest)
		})
	}
	if visitas := visitasTotales(crud) + visitasTotales(parametros); visitas != 0 {
		t.Fatalf("se consultaron servicios sin DetSolicitudCotizacionId: %d llamadas", visitas)
	}
}

func TestValidarCuerpoCampoDesconocidoResponde400(t *testing.T) {
	servicio := servicioItemsCodigos()
	ctx := context.Background()

	if _, err := servicio.validarRegistro(ctx, registroValidoJSON(map[string]string{"Estado": "1"})); err == nil {
		t.Fatalf("el POST con un campo desconocido fue aceptado")
	} else {
		comprobarStatus(t, err, http.StatusBadRequest)
	}
	if _, err := servicio.validarEdicion(ctx, edicionValidaJSON(map[string]string{"Foo": "1"})); err == nil {
		t.Fatalf("el PUT con un campo desconocido fue aceptado")
	} else {
		comprobarStatus(t, err, http.StatusBadRequest)
	}
	if _, err := servicio.validarEdicion(ctx, edicionValidaJSON(map[string]string{"DetSolicitudCotizacionId": "7"})); err == nil {
		t.Fatalf("el PUT con DetSolicitudCotizacionId fue aceptado; ese campo solo va en el POST")
	} else {
		comprobarStatus(t, err, http.StatusBadRequest)
	}
}

func TestValidarEdicionTipoAjenoYCantidadInvalidaResponden400SinConsultar(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	apuntarParametrosPrueba(t, parametros)
	servicio := servicioItemsCodigos()

	if _, err := servicio.validarEdicion(context.Background(), edicionValidaJSON(map[string]string{"TipoBienServicioId": "8215"})); err == nil {
		t.Fatalf("el PUT con tipo mixto fue aceptado")
	} else {
		comprobarStatus(t, err, http.StatusBadRequest)
	}
	if _, err := servicio.validarEdicion(context.Background(), edicionValidaJSON(map[string]string{"Cantidad": "0"})); err == nil {
		t.Fatalf("el PUT con cantidad cero fue aceptado")
	} else {
		comprobarStatus(t, err, http.StatusBadRequest)
	}
	if visitas := visitasTotales(crud) + visitasTotales(parametros); visitas != 0 {
		t.Fatalf("se consultaron servicios con un PUT inválido: %d llamadas", visitas)
	}
}

func TestValidarRegistroYEdicionDevuelvenLosCamposDelCuerpo(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	parametros.Responder("GET /v1/parametro/77", http.StatusOK, unidadJSON(idUnidadPrueba, true))
	apuntarParametrosPrueba(t, parametros)
	servicio := servicioItemsCodigos()

	registro, err := servicio.validarRegistro(context.Background(), registroValidoJSON(nil))
	if err != nil {
		t.Fatalf("un POST válido fue rechazado: %v", err)
	}
	if registro.DetSolicitudCotizacionId == nil || *registro.DetSolicitudCotizacionId != 7 {
		t.Fatalf("DetSolicitudCotizacionId = %v, se esperaba 7", registro.DetSolicitudCotizacionId)
	}
	if registro.TipoBienServicioId == nil || *registro.TipoBienServicioId != idBienPrueba {
		t.Fatalf("TipoBienServicioId = %v, se esperaba %d", registro.TipoBienServicioId, idBienPrueba)
	}
	if string(registro.Cantidad) != "12.5" {
		t.Fatalf("Cantidad = %s, se esperaba 12.5 sin cambios", registro.Cantidad)
	}

	edicion, err := servicio.validarEdicion(context.Background(), edicionValidaJSON(nil))
	if err != nil {
		t.Fatalf("un PUT válido fue rechazado: %v", err)
	}
	if edicion.UnidadMedidaId == nil || *edicion.UnidadMedidaId != idUnidadPrueba {
		t.Fatalf("UnidadMedidaId = %v, se esperaba %d", edicion.UnidadMedidaId, idUnidadPrueba)
	}
	if edicion.Nombre == nil || *edicion.Nombre != "Resma de papel" {
		t.Fatalf("Nombre = %v, se esperaba el del cuerpo", edicion.Nombre)
	}
}

func TestValidarNombreObligatorioResponde400SinConsultar(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	// Unidad activa: así un cuerpo con nombre válido sí pasaría la validación.
	parametros.Responder("GET /v1/parametro/77", http.StatusOK, unidadJSON(idUnidadPrueba, true))
	apuntarParametrosPrueba(t, parametros)
	servicio := servicioItemsCodigos()

	for nombre, valor := range map[string]string{"ausente": "", "vacio": `""`, "espacios": `"   "`, "nulo": "null"} {
		t.Run("POST "+nombre, func(t *testing.T) {
			_, err := servicio.validarRegistro(context.Background(), registroValidoJSON(map[string]string{"Nombre": valor}))
			comprobarStatus(t, err, http.StatusBadRequest)
		})
		t.Run("PUT "+nombre, func(t *testing.T) {
			_, err := servicio.validarEdicion(context.Background(), edicionValidaJSON(map[string]string{"Nombre": valor}))
			comprobarStatus(t, err, http.StatusBadRequest)
		})
	}
	if visitas := visitasTotales(crud) + visitasTotales(parametros); visitas != 0 {
		t.Fatalf("se consultaron servicios con un nombre vacío: %d llamadas", visitas)
	}
}

func TestValidarDescripcionObligatoriaResponde400SinConsultar(t *testing.T) {
	crud := nuevoCRUDRutasFalso()
	nuevoCRUDRutas(t, crud)
	parametros := nuevoCRUDRutasFalso()
	parametros.Responder("GET /v1/parametro/77", http.StatusOK, unidadJSON(idUnidadPrueba, true))
	apuntarParametrosPrueba(t, parametros)
	servicio := servicioItemsCodigos()

	for nombre, valor := range map[string]string{"ausente": "", "vacio": `""`, "espacios": `"  "`, "nulo": "null"} {
		t.Run("POST "+nombre, func(t *testing.T) {
			_, err := servicio.validarRegistro(context.Background(), registroValidoJSON(map[string]string{"Descripcion": valor}))
			comprobarStatus(t, err, http.StatusBadRequest)
		})
		t.Run("PUT "+nombre, func(t *testing.T) {
			_, err := servicio.validarEdicion(context.Background(), edicionValidaJSON(map[string]string{"Descripcion": valor}))
			comprobarStatus(t, err, http.StatusBadRequest)
		})
	}
	if visitas := visitasTotales(crud) + visitasTotales(parametros); visitas != 0 {
		t.Fatalf("se consultaron servicios con una descripción vacía: %d llamadas", visitas)
	}
}

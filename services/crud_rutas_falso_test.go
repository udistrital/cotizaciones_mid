package services

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
)

// respuestaRuta describe las respuestas de una ruta del CRUD simulado. Si hay
// varias, se devuelven en orden y la última se repite.
type respuestaRuta struct {
	estados []int
	cuerpos []string
	// bloquea hace que la ruta espere a que el cliente cancele la petición.
	bloquea bool
}

// crudRutasFalso simula cotizaciones_crud por método y ruta, y registra las
// escrituras recibidas.
type crudRutasFalso struct {
	mu         sync.Mutex
	rutas      map[string]*respuestaRuta
	visitas    map[string]int
	escrituras []string
	// desconecta simula escrituras recibidas cuyo resultado no llega al cliente.
	desconecta map[string]bool
	cuerpos    map[string]map[string]any
	consultas  map[string][]url.Values
	// consultas responde GET según un fragmento del parámetro query. Tiene
	// prioridad sobre rutas.
	respuestas []consultaFiltro
	// cuerposTodos guarda cada cuerpo de escritura, en orden, por clave.
	cuerposTodos map[string][]map[string]any
}

// consultaFiltro es una respuesta de GET condicionada a un fragmento del query.
type consultaFiltro struct {
	clave     string
	fragmento string
	estado    int
	cuerpo    string
}

// nuevoCRUDRutasFalso crea el simulado con respuestas vacías.
func nuevoCRUDRutasFalso() *crudRutasFalso {
	return &crudRutasFalso{
		rutas:        map[string]*respuestaRuta{},
		visitas:      map[string]int{},
		desconecta:   map[string]bool{},
		cuerpos:      map[string]map[string]any{},
		cuerposTodos: map[string][]map[string]any{},
		consultas:    map[string][]url.Values{},
	}
}

// Consultas devuelve los parámetros de consulta de cada llamada a una ruta,
// en orden.
func (f *crudRutasFalso) Consultas(clave string) []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]url.Values(nil), f.consultas[clave]...)
}

// Responder fija la respuesta de una ruta. La clave es "METODO /ruta".
func (f *crudRutasFalso) Responder(clave string, estado int, cuerpo string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rutas[clave] = &respuestaRuta{estados: []int{estado}, cuerpos: []string{cuerpo}}
}

// Desconectar cierra la conexión después de recibir la petición sin enviar respuesta.
func (f *crudRutasFalso) Desconectar(clave string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.desconecta[clave] = true
}

// ResponderConsulta fija la respuesta de un GET cuyo parámetro query contiene
// fragmento. La clave es "GET /ruta". Si varias coinciden, gana la primera fijada.
func (f *crudRutasFalso) ResponderConsulta(clave, fragmento string, estado int, cuerpo string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	nueva := consultaFiltro{clave: clave, fragmento: fragmento, estado: estado, cuerpo: cuerpo}
	for i, existente := range f.respuestas {
		if existente.clave == clave && existente.fragmento == fragmento {
			f.respuestas[i] = nueva
			return
		}
	}
	f.respuestas = append(f.respuestas, nueva)
}

// CuerposDe devuelve todos los cuerpos recibidos en una escritura, en orden.
func (f *crudRutasFalso) CuerposDe(clave string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.cuerposTodos[clave]...)
}

// Secuencia fija una secuencia de cuerpos para una ruta GET, con estado 200.
func (f *crudRutasFalso) Secuencia(clave string, cuerpos ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	estados := make([]int, len(cuerpos))
	for i := range estados {
		estados[i] = http.StatusOK
	}
	f.rutas[clave] = &respuestaRuta{estados: estados, cuerpos: cuerpos}
}

// SecuenciaEstados fija, para una ruta, una secuencia de estados HTTP con su
// cuerpo. Cada llamada usa la siguiente posición; la última se repite.
func (f *crudRutasFalso) SecuenciaEstados(clave string, estados []int, cuerpos []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rutas[clave] = &respuestaRuta{estados: estados, cuerpos: cuerpos}
}

// Bloquear hace que una ruta espere hasta que el cliente cancele.
func (f *crudRutasFalso) Bloquear(clave string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rutas[clave] = &respuestaRuta{bloquea: true}
}

// Visitas devuelve cuántas veces se llamó a una ruta.
func (f *crudRutasFalso) Visitas(clave string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.visitas[clave]
}

// Escrituras devuelve las claves de los PUT y POST recibidos, en orden.
func (f *crudRutasFalso) Escrituras() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.escrituras...)
}

// Cuerpo devuelve el último cuerpo recibido en una escritura.
func (f *crudRutasFalso) Cuerpo(clave string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cuerpos[clave]
}

func (f *crudRutasFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	clave := r.Method + " " + r.URL.Path
	f.mu.Lock()
	ruta, existe := f.rutas[clave]
	desconecta := f.desconecta[clave]
	indice := f.visitas[clave]
	f.visitas[clave]++
	f.consultas[clave] = append(f.consultas[clave], r.URL.Query())
	if r.Method != http.MethodGet {
		f.escrituras = append(f.escrituras, clave)
		var cuerpo map[string]any
		_ = json.NewDecoder(r.Body).Decode(&cuerpo)
		f.cuerpos[clave] = cuerpo
		f.cuerposTodos[clave] = append(f.cuerposTodos[clave], cuerpo)
	}
	for _, respuesta := range f.respuestas {
		if respuesta.clave == clave && strings.Contains(r.URL.Query().Get("query"), respuesta.fragmento) {
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(respuesta.estado)
			_, _ = io.WriteString(w, respuesta.cuerpo)
			return
		}
	}
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if desconecta {
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		conn, _, err := hijacker.Hijack()
		if err == nil {
			_ = conn.Close()
		}
		return
	}
	if !existe {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"Success":false,"Status":"404","Data":null}`)
		return
	}
	if ruta.bloquea {
		<-r.Context().Done()
		return
	}
	if indice >= len(ruta.estados) {
		indice = len(ruta.estados) - 1
	}
	w.WriteHeader(ruta.estados[indice])
	_, _ = io.WriteString(w, ruta.cuerpos[indice])
}

// nuevoCRUDRutas levanta el simulado y apunta CotizacionesCrudHost a él.
func nuevoCRUDRutas(t *testing.T, f *crudRutasFalso) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	anterior, _ := beego.AppConfig.String("CotizacionesCrudHost")
	if err := beego.AppConfig.Set("CotizacionesCrudHost", srv.URL+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar CotizacionesCrudHost: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set("CotizacionesCrudHost", anterior) })
}

// histJSON arma la respuesta GET de una versión de solicitud.
func histJSON(id, mstID, estadoID int, activo, registroActual bool, fechaModificacion string) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":{"Id":%d,"MstSolicitudCotizacionId":{"Id":%d},"EstadoId":%d,"Activo":%t,"RegistroActual":%t,"Titulo":"Titulo de prueba","FechaModificacion":%q}}`,
		id, mstID, estadoID, activo, registroActual, fechaModificacion)
}

// mstJSON arma la respuesta GET de un maestro de solicitud.
func mstJSON(id int, activo bool) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":{"Id":%d,"Activo":%t}}`, id, activo)
}

// listaRelacionesJSON arma la lista de relaciones activas de una versión.
func listaRelacionesJSON(detalles ...int) string {
	datos := "["
	for i, d := range detalles {
		if i > 0 {
			datos += ","
		}
		datos += fmt.Sprintf(`{"Id":%d,"DetalleId":{"Id":%d},"Activo":true}`, 9000+d, d)
	}
	datos += "]"
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":%s,"Total":%d}`, datos, len(detalles))
}

// detalleJSON arma la respuesta GET de un ítem.
func detalleJSON(id, tipoBienServicio int, activo bool) string {
	return fmt.Sprintf(`{"Success":true,"Status":"200","Data":{"Id":%d,"TipoBienServicioId":%d,"Activo":%t,"Nombre":"Ítem de prueba"}}`,
		id, tipoBienServicio, activo)
}

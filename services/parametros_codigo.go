package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/beego/beego/v2/core/logs"
)

// Tiempo durante el que se reutiliza un parámetro resuelto (o la ausencia de
// uno) antes de volver a consultar Parámetros.
const (
	ttlParametroPositivo = 5 * time.Minute
	ttlParametroNegativo = 30 * time.Second
)

// errParametroNoEncontrado indica que no existe un parámetro activo con el
// código y el tipo pedidos.
var errParametroNoEncontrado = errors.New("parámetro no encontrado")

// errorConsultaParametro describe un fallo al consultar Parámetros, con el
// código HTTP que respondió (0 si no hubo respuesta).
type errorConsultaParametro struct {
	status int
	causa  error
}

func (e *errorConsultaParametro) Error() string {
	return fmt.Sprintf("consulta a Parámetros falló (status=%d): %v", e.status, e.causa)
}

func (e *errorConsultaParametro) Unwrap() error { return e.causa }

// parametroCodigoCRUD es la porción de un parámetro que se usa para resolverlo
// por código.
type parametroCodigoCRUD struct {
	Id                int    `json:"Id"`
	Nombre            string `json:"Nombre"`
	CodigoAbreviacion string `json:"CodigoAbreviacion"`
	Activo            bool   `json:"Activo"`
	TipoParametroId   *struct {
		CodigoAbreviacion string `json:"CodigoAbreviacion"`
	} `json:"TipoParametroId"`
}

// ParametroResumen es la información mínima de un parámetro que necesita el
// ensamblado del detalle de una solicitud.
type ParametroResumen struct {
	Id                  int
	Nombre              string
	CodigoAbreviacion   string
	TipoParametroCodigo string
}

type entradaCacheParametroId struct {
	valor  ParametroResumen
	existe bool
	expira time.Time
}

type entradaCacheParametro struct {
	id     int
	existe bool
	expira time.Time
}

type entradaCacheCatalogo struct {
	valores map[int]string
	expira  time.Time
}

// ParametroResolver obtiene el Id de un parámetro a partir de su código y el
// código de su tipo, que son estables entre ambientes (el Id no lo es), y el
// catálogo completo de un tipo para traducir Ids a códigos. Guarda en caché los
// resultados; los errores de consulta no se guardan.
type ParametroResolver struct {
	mu             sync.Mutex
	cache          map[string]entradaCacheParametro
	catalogos      map[string]entradaCacheCatalogo
	porId          map[int]entradaCacheParametroId
	porIdHistorico map[int]entradaCacheParametroId
	ttlPositivo    time.Duration
	ttlNegativo    time.Duration
	ahora          func() time.Time
}

// NewParametroResolver crea el resolvedor con caché.
func NewParametroResolver() *ParametroResolver {
	return &ParametroResolver{
		cache:          map[string]entradaCacheParametro{},
		catalogos:      map[string]entradaCacheCatalogo{},
		porId:          map[int]entradaCacheParametroId{},
		porIdHistorico: map[int]entradaCacheParametroId{},
		ttlPositivo:    ttlParametroPositivo,
		ttlNegativo:    ttlParametroNegativo,
		ahora:          time.Now,
	}
}

// ResolverPorCodigo devuelve el Id del parámetro activo con el código dado
// dentro del tipo dado. Devuelve errParametroNoEncontrado si no existe y
// *errorConsultaParametro si Parámetros falla. Si hay más de una
// coincidencia, usa la de menor Id y lo registra en el log.
// La consulta reenvía el Authorization que trae ctx.
func (r *ParametroResolver) ResolverPorCodigo(ctx context.Context, tipo, codigo string) (int, error) {
	tipo = strings.TrimSpace(tipo)
	codigo = strings.TrimSpace(codigo)
	if tipo == "" || codigo == "" {
		return 0, fmt.Errorf("el código del parámetro y el de su tipo son obligatorios")
	}
	// Separadores del filtro query de los CRUD: no pueden ir dentro del valor.
	if strings.ContainsAny(tipo+codigo, ",:|") {
		return 0, fmt.Errorf("el código del parámetro o de su tipo no es válido")
	}

	clave := tipo + "|" + codigo
	if entrada, ok := r.leerCache(clave); ok {
		if !entrada.existe {
			return 0, errParametroNoEncontrado
		}
		return entrada.id, nil
	}

	filtros := url.Values{
		"query":  {fmt.Sprintf("CodigoAbreviacion:%s,TipoParametroId.CodigoAbreviacion:%s,Activo:true", codigo, tipo)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"10"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllParametros(ctx, "parametro", filtros, &raw)
	if !ok && status == http.StatusNotFound {
		r.guardarCache(clave, entradaCacheParametro{existe: false, expira: r.ahora().Add(r.ttlNegativo)})
		return 0, errParametroNoEncontrado
	}
	if !ok {
		return 0, &errorConsultaParametro{status: status, causa: err}
	}
	registros, err := decodeAPIList[parametroCodigoCRUD](raw)
	if err != nil {
		return 0, &errorConsultaParametro{status: status, causa: err}
	}

	elegido, coincidencias := 0, 0
	for _, p := range registros {
		// Los CRUD de la OAS responden [{}] cuando no hay registros: se
		// descartan los vacíos y los que no coinciden exactamente.
		if p.Id <= 0 || !p.Activo || p.CodigoAbreviacion != codigo ||
			p.TipoParametroId == nil || !strings.EqualFold(strings.TrimSpace(p.TipoParametroId.CodigoAbreviacion), tipo) {
			continue
		}
		coincidencias++
		if elegido == 0 || p.Id < elegido {
			elegido = p.Id
		}
	}
	if coincidencias == 0 {
		r.guardarCache(clave, entradaCacheParametro{existe: false, expira: r.ahora().Add(r.ttlNegativo)})
		return 0, errParametroNoEncontrado
	}
	if coincidencias > 1 {
		logs.Warning("parametros: %d parámetros activos con código %s y tipo %s; se usa el Id %d",
			coincidencias, codigo, tipo, elegido)
	}
	r.guardarCache(clave, entradaCacheParametro{id: elegido, existe: true, expira: r.ahora().Add(r.ttlPositivo)})
	return elegido, nil
}

// ResolverCatalogo devuelve el mapa Id -> CodigoAbreviacion de los parámetros
// activos del tipo indicado. Devuelve errParametroNoEncontrado si el catálogo
// no tiene parámetros activos y *errorConsultaParametro si Parámetros falla.
// La consulta reenvía el Authorization que trae ctx.
func (r *ParametroResolver) ResolverCatalogo(ctx context.Context, tipo string) (map[int]string, error) {
	return r.resolverCatalogo(ctx, tipo, false)
}

// ResolverCatalogoHistorico devuelve todos los parámetros del tipo, incluidos
// los inactivos, para traducir registros históricos en lecturas. No se usa para
// resolver escrituras ni para construir opciones de filtros.
func (r *ParametroResolver) ResolverCatalogoHistorico(ctx context.Context, tipo string) (map[int]string, error) {
	return r.resolverCatalogo(ctx, tipo, true)
}

func (r *ParametroResolver) resolverCatalogo(ctx context.Context, tipo string, incluirInactivos bool) (map[int]string, error) {
	tipo = strings.TrimSpace(tipo)
	if tipo == "" {
		return nil, fmt.Errorf("el código del tipo de parámetro es obligatorio")
	}
	if strings.ContainsAny(tipo, ",:|") {
		return nil, fmt.Errorf("el código del tipo de parámetro no es válido")
	}
	claveCatalogo := tipo
	if incluirInactivos {
		claveCatalogo = "historico:" + tipo
	}
	if valores, ok := r.leerCacheCatalogo(claveCatalogo); ok {
		return valores, nil
	}

	filtro := fmt.Sprintf("TipoParametroId.CodigoAbreviacion:%s", tipo)
	if !incluirInactivos {
		filtro += ",Activo:true"
	}
	filtros := url.Values{
		"query":  {filtro},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"500"},
	}
	var raw json.RawMessage
	ok, status, err := GetAllParametros(ctx, "parametro", filtros, &raw)
	if !ok && status == http.StatusNotFound {
		return nil, errParametroNoEncontrado
	}
	if !ok {
		return nil, &errorConsultaParametro{status: status, causa: err}
	}
	registros, err := decodeAPIList[parametroCodigoCRUD](raw)
	if err != nil {
		return nil, &errorConsultaParametro{status: status, causa: err}
	}

	valores := map[int]string{}
	for _, p := range registros {
		if p.Id <= 0 || (!incluirInactivos && !p.Activo) ||
			strings.TrimSpace(p.CodigoAbreviacion) == "" ||
			p.TipoParametroId == nil ||
			!strings.EqualFold(strings.TrimSpace(p.TipoParametroId.CodigoAbreviacion), tipo) {
			continue
		}
		valores[p.Id] = p.CodigoAbreviacion
	}
	if len(valores) == 0 {
		return nil, errParametroNoEncontrado
	}
	r.guardarCacheCatalogo(claveCatalogo, valores)
	return valores, nil
}

func (r *ParametroResolver) leerCacheCatalogo(tipo string) (map[int]string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entrada, ok := r.catalogos[tipo]
	if !ok {
		return nil, false
	}
	if !r.ahora().Before(entrada.expira) {
		delete(r.catalogos, tipo)
		return nil, false
	}
	return entrada.valores, true
}

func (r *ParametroResolver) guardarCacheCatalogo(tipo string, valores map[int]string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.catalogos[tipo] = entradaCacheCatalogo{
		valores: valores,
		expira:  r.ahora().Add(r.ttlPositivo),
	}
}

// ResolverPorId obtiene la información básica de un parámetro activo por su
// Id. Devuelve errParametroNoEncontrado si no existe o está inactivo, y
// *errorConsultaParametro si Parámetros falla. La consulta reenvía el
// Authorization que trae ctx.
func (r *ParametroResolver) ResolverPorId(ctx context.Context, id int) (ParametroResumen, error) {
	return r.resolverPorId(ctx, id, false)
}

// ResolverPorIdHistorico resuelve un parámetro por Id aunque esté inactivo.
// Se usa únicamente para mostrar etiquetas de registros históricos en lecturas.
func (r *ParametroResolver) ResolverPorIdHistorico(ctx context.Context, id int) (ParametroResumen, error) {
	return r.resolverPorId(ctx, id, true)
}

func (r *ParametroResolver) resolverPorId(ctx context.Context, id int, incluirInactivos bool) (ParametroResumen, error) {
	if id <= 0 {
		return ParametroResumen{}, fmt.Errorf("el Id del parámetro debe ser positivo")
	}
	if valor, existe, ok := r.leerCachePorId(id, incluirInactivos); ok {
		if !existe {
			return ParametroResumen{}, errParametroNoEncontrado
		}
		return valor, nil
	}

	var respuesta respuestaConData
	ok, status, err := GetOneParametros(ctx, fmt.Sprintf("parametro/%d", id), &respuesta)
	if !ok && status == http.StatusNotFound {
		r.guardarCachePorId(id, incluirInactivos,
			entradaCacheParametroId{existe: false, expira: r.ahora().Add(r.ttlNegativo)})
		return ParametroResumen{}, errParametroNoEncontrado
	}
	if !ok {
		return ParametroResumen{}, &errorConsultaParametro{status: status, causa: err}
	}
	if len(respuesta.Data) == 0 || string(respuesta.Data) == "null" {
		r.guardarCachePorId(id, incluirInactivos,
			entradaCacheParametroId{existe: false, expira: r.ahora().Add(r.ttlNegativo)})
		return ParametroResumen{}, errParametroNoEncontrado
	}
	var parametro parametroCodigoCRUD
	if err := json.Unmarshal(respuesta.Data, &parametro); err != nil {
		return ParametroResumen{}, &errorConsultaParametro{status: status, causa: err}
	}
	if parametro.Id != id {
		return ParametroResumen{}, &errorConsultaParametro{status: status,
			causa: fmt.Errorf("Parámetros devolvió el parámetro %d al pedir el %d", parametro.Id, id)}
	}
	if !incluirInactivos && !parametro.Activo {
		r.guardarCachePorId(id, false,
			entradaCacheParametroId{existe: false, expira: r.ahora().Add(r.ttlNegativo)})
		return ParametroResumen{}, errParametroNoEncontrado
	}
	tipo := ""
	if parametro.TipoParametroId != nil {
		tipo = strings.TrimSpace(parametro.TipoParametroId.CodigoAbreviacion)
	}
	valor := ParametroResumen{
		Id:                  parametro.Id,
		Nombre:              parametro.Nombre,
		CodigoAbreviacion:   parametro.CodigoAbreviacion,
		TipoParametroCodigo: tipo,
	}
	r.guardarCachePorId(id, incluirInactivos, entradaCacheParametroId{
		valor: valor, existe: true, expira: r.ahora().Add(r.ttlPositivo),
	})
	return valor, nil
}

func (r *ParametroResolver) leerCachePorId(id int, incluirInactivos bool) (ParametroResumen, bool, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cache := r.porId
	if incluirInactivos {
		cache = r.porIdHistorico
	}
	entrada, ok := cache[id]
	if !ok {
		return ParametroResumen{}, false, false
	}
	if !r.ahora().Before(entrada.expira) {
		delete(cache, id)
		return ParametroResumen{}, false, false
	}
	return entrada.valor, entrada.existe, true
}

func (r *ParametroResolver) guardarCachePorId(id int, incluirInactivos bool, entrada entradaCacheParametroId) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if incluirInactivos {
		r.porIdHistorico[id] = entrada
		return
	}
	r.porId[id] = entrada
}

func (r *ParametroResolver) leerCache(clave string) (entradaCacheParametro, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entrada, ok := r.cache[clave]
	if !ok {
		return entradaCacheParametro{}, false
	}
	if !r.ahora().Before(entrada.expira) {
		delete(r.cache, clave)
		return entradaCacheParametro{}, false
	}
	return entrada, true
}

func (r *ParametroResolver) guardarCache(clave string, entrada entradaCacheParametro) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cache[clave] = entrada
}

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
// uno) antes de volver a consultar Parámetros. Mismos valores que agora_mid.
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
	CodigoAbreviacion string `json:"CodigoAbreviacion"`
	Activo            bool   `json:"Activo"`
	TipoParametroId   *struct {
		CodigoAbreviacion string `json:"CodigoAbreviacion"`
	} `json:"TipoParametroId"`
}

type entradaCacheParametro struct {
	id     int
	existe bool
	expira time.Time
}

// ParametroResolver obtiene el Id de un parámetro a partir de su código y el
// código de su tipo, que son estables entre ambientes (el Id no lo es).
// Guarda en caché los resultados; los errores de consulta no se guardan.
// Adaptado de agora_mid (ParametrosService.ResolverParametroPorCodigo).
type ParametroResolver struct {
	mu          sync.Mutex
	cache       map[string]entradaCacheParametro
	ttlPositivo time.Duration
	ttlNegativo time.Duration
	ahora       func() time.Time
}

// NewParametroResolver crea el resolvedor con caché.
func NewParametroResolver() *ParametroResolver {
	return &ParametroResolver{
		cache:       map[string]entradaCacheParametro{},
		ttlPositivo: ttlParametroPositivo,
		ttlNegativo: ttlParametroNegativo,
		ahora:       time.Now,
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

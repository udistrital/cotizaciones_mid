package services

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
)

// FaltanteEnvio describe un requisito persistido que impide enviar la
// solicitud a proveedores.
type FaltanteEnvio struct {
	Paso    int    `json:"Paso"`
	Campo   string `json:"Campo"`
	Mensaje string `json:"Mensaje"`
}

// ValidadorCompletitudEnvio verifica que el expediente persistido esté completo
// antes de ejecutar la transición ENVIAR.
type ValidadorCompletitudEnvio interface {
	ValidarEnvio(ctx context.Context, solicitudID, versionID int) ([]FaltanteEnvio, error)
}

type resolvedorParametroPorID interface {
	ResolverPorId(ctx context.Context, id int) (ParametroResumen, error)
}

// ValidacionEnvioService valida la completitud del expediente usando los datos
// persistidos en cotizaciones_crud.
type ValidacionEnvioService struct {
	parametros ResolvedorParametros
}

// NewValidacionEnvioService crea el validador de completitud de envío.
func NewValidacionEnvioService(parametros ResolvedorParametros) *ValidacionEnvioService {
	return &ValidacionEnvioService{parametros: parametros}
}

type formaPagoValidacion struct {
	Id              int     `json:"Id"`
	TipoFormaPagoId int     `json:"TipoFormaPagoId"`
	Condicion       string  `json:"Condicion"`
	PorcentajePago  float64 `json:"PorcentajePago"`
	Activo          bool    `json:"Activo"`
}

type actividadValidacion struct {
	Id                   int  `json:"Id"`
	ActividadEconomicaId int  `json:"ActividadEconomicaId"`
	Activo               bool `json:"Activo"`
}

type nucleoValidacion struct {
	Id             int  `json:"Id"`
	NucleoBasicoId int  `json:"NucleoBasicoId"`
	Activo         bool `json:"Activo"`
}

// ValidarEnvio devuelve la lista de faltantes persistidos. Un error solo se
// devuelve cuando no fue posible consultar una dependencia para validar.
func (s *ValidacionEnvioService) ValidarEnvio(
	ctx context.Context,
	solicitudID, versionID int,
) ([]FaltanteEnvio, error) {
	_, hist, err := leerVersionRaw(ctx, versionID)
	if err != nil {
		return nil, errorValidacionEnvio(err)
	}
	if hist.MstSolicitudCotizacionId == nil || hist.MstSolicitudCotizacionId.Id != solicitudID {
		return nil, errorSolicitud(http.StatusBadGateway,
			"La versión no pertenece a la solicitud indicada", nil)
	}

	faltantes := make([]FaltanteEnvio, 0)

	// Paso 1: necesidad y presupuesto persistido.
	if hist.Vigencia == nil || *hist.Vigencia <= 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 1, Campo: "Vigencia", Mensaje: "Registre la vigencia de la solicitud."})
	}
	if hist.UnidadEjecutoraId == nil || *hist.UnidadEjecutoraId <= 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 1, Campo: "UnidadEjecutoraId", Mensaje: "Seleccione la unidad ejecutora."})
	}
	if hist.NumeroNecesidad == nil {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 1, Campo: "NumeroNecesidad", Mensaje: "Registre el número de necesidad."})
	}
	if hist.Titulo == nil || strings.TrimSpace(*hist.Titulo) == "" {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 1, Campo: "Titulo", Mensaje: "Registre el título de la solicitud."})
	}
	if hist.OrdenadorGastoId == nil || *hist.OrdenadorGastoId <= 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 1, Campo: "OrdenadorGastoId", Mensaje: "Registre el ordenador del gasto."})
	}

	// Paso 2: datos generales y cronograma.
	if hist.DependenciaSolicitanteId == nil || *hist.DependenciaSolicitanteId <= 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 2, Campo: "DependenciaSolicitanteId", Mensaje: "Seleccione la dependencia solicitante."})
	}
	if hist.DependenciaDestinoId == nil || *hist.DependenciaDestinoId <= 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 2, Campo: "DependenciaDestinoId", Mensaje: "Seleccione la dependencia destino."})
	}
	if hist.FechaApertura == nil || strings.TrimSpace(*hist.FechaApertura) == "" {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 2, Campo: "FechaApertura", Mensaje: "Registre la fecha de apertura."})
	}
	if hist.FechaCierre == nil || strings.TrimSpace(*hist.FechaCierre) == "" {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 2, Campo: "FechaCierre", Mensaje: "Registre la fecha de cierre."})
	}
	if (hist.FechaApertura != nil && strings.TrimSpace(*hist.FechaApertura) != "") ||
		(hist.FechaCierre != nil && strings.TrimSpace(*hist.FechaCierre) != "") {
		if err := validarFechas(hist.FechaApertura, hist.FechaCierre); err != nil {
			mensaje := "Revise las fechas de apertura y cierre."
			if errSol, ok := err.(*SolicitudError); ok && errSol.Message != "" {
				mensaje = errSol.Message
			}
			faltantes = append(faltantes, FaltanteEnvio{Paso: 2, Campo: "FechaCierre", Mensaje: mensaje})
		}
	}
	if hist.CriterioSeleccion == nil || strings.TrimSpace(*hist.CriterioSeleccion) == "" {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 2, Campo: "CriterioSeleccion", Mensaje: "Registre el criterio de selección."})
	}

	// Paso 3: al menos un ítem activo.
	relaciones, err := listarRelacionDetalle[relacionDetalle](ctx, endpointRelacionDetalle, url.Values{
		"query":  {fmt.Sprintf("MaestroId.Id:%d,Activo:true", versionID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	})
	if err != nil {
		return nil, errorValidacionEnvio(err)
	}
	itemsActivos := 0
	for _, rel := range relaciones {
		if !rel.Activo || rel.DetalleId == nil || rel.DetalleId.Id <= 0 {
			continue
		}
		item, err := leerDetalle(ctx, rel.DetalleId.Id)
		if err != nil {
			return nil, errorValidacionEnvio(err)
		}
		if item.Activo {
			itemsActivos++
		}
	}
	if itemsActivos == 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 3, Campo: "Items", Mensaje: "Registre al menos un ítem en la solicitud."})
	}

	// Paso 4: contratación, medio de pago y distribución de pagos.
	if hist.TipoContratoId == nil || *hist.TipoContratoId <= 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 4, Campo: "TipoContratoId", Mensaje: "Seleccione el tipo de contrato."})
	}
	if hist.MedioPagoId == nil || *hist.MedioPagoId <= 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 4, Campo: "MedioPagoId", Mensaje: "Seleccione el medio de pago."})
	}
	pagos, err := listarRelacionDetalle[formaPagoValidacion](ctx, endpointFormaPago+"/", url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	})
	if err != nil {
		return nil, errorValidacionEnvio(err)
	}
	totalPagos := 0.0
	pagosActivos := 0
	for _, pago := range pagos {
		if !pago.Activo || pago.Id <= 0 {
			continue
		}
		if strings.TrimSpace(pago.Condicion) == "" || pago.PorcentajePago <= 0 {
			faltantes = append(faltantes, FaltanteEnvio{Paso: 4, Campo: "FormaPago", Mensaje: "Complete la condición y el porcentaje de cada forma de pago."})
			continue
		}
		// El CRUD almacena la fracción (1 = 100 %). Se acepta también el valor
		// legado en escala 0-100 para no rechazar registros históricos.
		porcentaje := pago.PorcentajePago
		if porcentaje > 1 {
			porcentaje /= 100
		}
		totalPagos += porcentaje
		pagosActivos++
	}
	if pagosActivos == 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 4, Campo: "FormasPago", Mensaje: "Registre al menos una forma de pago."})
	} else if math.Abs(totalPagos-1) > 0.0001 {
		faltantes = append(faltantes, FaltanteEnvio{
			Paso:    4,
			Campo:   "FormasPago",
			Mensaje: fmt.Sprintf("Los porcentajes de pago deben sumar 100 %% (actual: %.2f %%).", totalPagos*100),
		})
	}

	// Paso 5: segmentación CIIU y, cuando aplica, SNIES.
	actividades, err := listarRelacionDetalle[actividadValidacion](ctx, endpointActividadEconomica, url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	})
	if err != nil {
		return nil, errorValidacionEnvio(err)
	}
	actividadesActivas := 0
	for _, actividad := range actividades {
		if actividad.Activo && actividad.Id > 0 && actividad.ActividadEconomicaId > 0 {
			actividadesActivas++
		}
	}
	if actividadesActivas == 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 5, Campo: "ActividadesEconomicas", Mensaje: "Registre al menos una actividad económica CIIU."})
	}

	nucleos, err := listarRelacionDetalle[nucleoValidacion](ctx, endpointNucleoBasico, url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"sortby": {"Id"},
		"order":  {"asc"},
		"limit":  {"0"},
	})
	if err != nil {
		return nil, errorValidacionEnvio(err)
	}
	nucleosActivos := 0
	for _, nucleo := range nucleos {
		if nucleo.Activo && nucleo.Id > 0 && nucleo.NucleoBasicoId > 0 {
			nucleosActivos++
		}
	}
	if s.requiereSnies(ctx, hist.TipoBienServicioId) && nucleosActivos == 0 {
		faltantes = append(faltantes, FaltanteEnvio{Paso: 5, Campo: "NucleosBasicos", Mensaje: "Registre el núcleo básico de conocimiento SNIES requerido para la solicitud."})
	}

	return faltantes, nil
}

// requiereSnies indica si el tipo de bien/servicio persistido exige idoneidad
// técnica certificada (servicios o bienes y servicios).
func (s *ValidacionEnvioService) requiereSnies(ctx context.Context, tipoID *int) bool {
	if tipoID == nil || *tipoID <= 0 {
		return false
	}
	resolvedor, ok := s.parametros.(resolvedorParametroPorID)
	if !ok {
		return false
	}
	parametro, err := resolvedor.ResolverPorId(ctx, *tipoID)
	if err != nil {
		return false
	}
	codigo := strings.ToUpper(strings.TrimSpace(parametro.CodigoAbreviacion))
	return codigo == "SERVICIO" || codigo == "BIENES_SERVICIOS" || codigo == "BIEN_Y_SERVICIO"
}

func errorValidacionEnvio(err error) error {
	if _, ok := err.(*SolicitudError); ok {
		return err
	}
	return errorSolicitud(http.StatusBadGateway,
		"No fue posible validar la completitud de la solicitud de cotización", err)
}

// validarEnvioPersistido ejecuta la validación antes de ENVIAR y compone el
// error 409 con el resumen de faltantes.
func validarEnvioPersistido(
	ctx context.Context,
	validador ValidadorCompletitudEnvio,
	solicitudID, versionID int,
) error {
	if validador == nil {
		return nil
	}
	faltantes, err := validador.ValidarEnvio(ctx, solicitudID, versionID)
	if err != nil {
		return aErrorSolicitud(err)
	}
	if len(faltantes) == 0 {
		return nil
	}
	partes := make([]string, 0, len(faltantes))
	for _, faltante := range faltantes {
		partes = append(partes, faltante.Mensaje)
	}
	return errorSolicitud(http.StatusConflict,
		"La solicitud está incompleta para enviar: "+strings.Join(partes, " "), nil)
}

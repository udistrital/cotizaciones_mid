package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/beego/beego/v2/core/logs"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Recursos del CRUD de cotizaciones que lee la consulta de ofertas.
const (
	endpointInvitacionProveedor = "rel_solicitud_cotizacion_proveedor"
	endpointOferta              = "mst_cotizacion"
	endpointVersionOferta       = "hist_mst_cotizacion"
	endpointItemsVersionOferta  = "rel_hist_mst_det_cotizacion"
	endpointItemSolicitud       = "hist_det_solicitud_cotizacion"
	endpointDocumentoOferta     = "documento_cotizacion"
)

// Mensajes públicos de la consulta de ofertas.
const (
	msgOfertaNoConfigurada   = "El servicio de ofertas no está configurado correctamente"
	msgSolicitudNoEncontrada = "Solicitud no encontrada"
	msgOfertasNoDisponibles  = "Las ofertas no están disponibles en el estado actual de la solicitud"
	msgConsultarOfertas      = "No fue posible consultar las ofertas de la solicitud"
	msgOfertaAntesDelCierre  = "La oferta no está disponible antes del cierre de la solicitud"
	msgProveedorNoInvitado   = "El proveedor no está invitado a la solicitud"
	msgProveedorSinOferta    = "El proveedor no ha enviado oferta"
	// msgProveedorSinOfertaRegistrada es para el propio proveedor: incluye el
	// borrador, así que lo que falta es el registro, no el envío.
	msgProveedorSinOfertaRegistrada = "El proveedor no ha registrado oferta en esta solicitud"
	msgVersionNoEncontrada          = "Versión de la oferta no encontrada"
	msgProveedorIDInvalido          = "El identificador del proveedor debe ser un entero positivo"
	msgVersionIDInvalido            = "version debe ser un entero positivo"
)

// tamanoLoteIds limita cuántos ids viajan en un filtro __in, para no armar
// URLs demasiado largas.
const tamanoLoteIds = 50

// zonaColombia es la zona en la que se interpreta la fecha de cierre (RN-29).
var zonaColombia = func() *time.Location {
	if z, err := time.LoadLocation("America/Bogota"); err == nil {
		return z
	}
	return time.FixedZone("COT", -5*60*60)
}()

// OfertaConfig reúne los valores que dependen del ambiente.
type OfertaConfig struct {
	// TipoParametroEstadoSolicitud es el código del tipo de parámetro de los
	// estados de la solicitud (EST_SOL_COT).
	TipoParametroEstadoSolicitud string
	// TipoParametroEstadoPostulacion es el código del tipo de parámetro de los
	// estados de la postulación del oferente (EST_POST_COT).
	TipoParametroEstadoPostulacion string
	// Roles son los roles del autenticador que pertenecen a cada grupo.
	Roles map[GrupoRol][]string
	// Ahora devuelve la hora actual. Si es nil se usa time.Now; las pruebas lo
	// fijan para controlar RN-29.
	Ahora func() time.Time
}

// OfertaService consulta, sin escribir, las ofertas que los proveedores
// enviaron a una solicitud de cotización.
type OfertaService struct {
	config     OfertaConfig
	parametros ResolvedorParametros
	sesion     ResolvedorSesion
}

// NewOfertaService crea el service de ofertas.
func NewOfertaService(config OfertaConfig, parametros ResolvedorParametros, sesion ResolvedorSesion) *OfertaService {
	return &OfertaService{config: config, parametros: parametros, sesion: sesion}
}

// verificarConfiguracion responde 500 si falta algo de lo que dependen las
// ofertas.
func (s *OfertaService) verificarConfiguracion() error {
	if s.parametros == nil || s.sesion == nil || s.config.TipoParametroEstadoSolicitud == "" ||
		s.config.TipoParametroEstadoPostulacion == "" {
		return errorSolicitud(http.StatusInternalServerError, msgOfertaNoConfigurada,
			errors.New("faltan Parámetros, la sesión o los tipos de parámetro de los estados"))
	}
	return nil
}

// gruposConsultaOfertas son los grupos de rol que pueden ver las ofertas.
var gruposConsultaOfertas = []GrupoRol{GrupoSolicitante, GrupoOrdenador}

// ── Formas del CRUD ─────────────────────────────────────────────────────────

type idCRUD struct {
	Id int `json:"Id"`
}

type cabeceraOfertaCRUD struct {
	Id          int     `json:"Id"`
	EstadoId    int     `json:"EstadoId"`
	FechaCierre *string `json:"FechaCierre"`
}

type invitacionCRUD struct {
	Id                       int     `json:"Id"`
	MstSolicitudCotizacionId *idCRUD `json:"MstSolicitudCotizacionId"`
	ProveedorId              int     `json:"ProveedorId"`
	Activo                   bool    `json:"Activo"`
	FechaCreacion            string  `json:"FechaCreacion"`
}

type ofertaCRUD struct {
	Id                                int     `json:"Id"`
	RelSolicitudCotizacionProveedorId *idCRUD `json:"RelSolicitudCotizacionProveedorId"`
	Activo                            bool    `json:"Activo"`
}

type versionOfertaCRUD struct {
	Id                 int     `json:"Id"`
	MstCotizacionId    *idCRUD `json:"MstCotizacionId"`
	FechaEnvio         string  `json:"FechaEnvio"`
	FechaVencimiento   string  `json:"FechaVencimiento"`
	Descripcion        *string `json:"Descripcion"`
	InformacionEntrega *string `json:"InformacionEntrega"`
	Descuentos         *string `json:"Descuentos"`
	Observaciones      *string `json:"Observaciones"`
	SoporteCotizacion  string  `json:"SoporteCotizacion"`
	AnteriorId         *idCRUD `json:"AnteriorId"`
	RegistroActual     bool    `json:"RegistroActual"`
	EstadoId           int     `json:"EstadoId"`
	Activo             bool    `json:"Activo"`
	FechaCreacion      string  `json:"FechaCreacion"`
}

type itemOfertaCRUD struct {
	Id                       int      `json:"Id"`
	DetCotizacionId          int      `json:"DetCotizacionId"`
	DetSolicitudCotizacionId int      `json:"DetSolicitudCotizacionId"`
	ValorUnitario            *float64 `json:"ValorUnitario"`
	Iva                      float64  `json:"Iva"`
	FichaTecnica             string   `json:"FichaTecnica"`
	Activo                   bool     `json:"Activo"`
}

type relItemOfertaCRUD struct {
	Id        int             `json:"Id"`
	MaestroId *idCRUD         `json:"MaestroId"`
	DetalleId *itemOfertaCRUD `json:"DetalleId"`
	Activo    bool            `json:"Activo"`
}

type itemSolicitudCRUD struct {
	DetSolicitudCotizacionId int     `json:"DetSolicitudCotizacionId"`
	Nombre                   string  `json:"Nombre"`
	Descripcion              string  `json:"Descripcion"`
	UnidadMedidaId           int     `json:"UnidadMedidaId"`
	Cantidad                 float64 `json:"Cantidad"`
	RegistroActual           bool    `json:"RegistroActual"`
	Activo                   bool    `json:"Activo"`
}

type documentoOfertaCRUD struct {
	Id                   int     `json:"Id"`
	CotizacionId         *idCRUD `json:"CotizacionId"`
	DocumentoRequeridoId *struct {
		Id              int    `json:"Id"`
		TipoDocumentoId int    `json:"TipoDocumentoId"`
		Descripcion     string `json:"Descripcion"`
		Obligatorio     bool   `json:"Obligatorio"`
	} `json:"DocumentoRequeridoId"`
	DocumentoId *struct {
		Id              int     `json:"Id"`
		TipoDocumentoId int     `json:"TipoDocumentoId"`
		Nombre          *string `json:"Nombre"`
		Enlace          string  `json:"Enlace"`
	} `json:"DocumentoId"`
	Activo        bool   `json:"Activo"`
	FechaCreacion string `json:"FechaCreacion"`
}

// ── Listado ─────────────────────────────────────────────────────────────────

// Listar devuelve una fila por cada proveedor invitado a la solicitud y, si
// la envió, el resumen de la versión vigente de su oferta.
//
// Orden de validación: id (400), sesión (401), solicitud (404), rol (403) y
// estado (403 en Borrador o Cancelada). Antes del cierre (RN-29) devuelve las
// invitaciones sin datos de oferta y no lee ninguna oferta. Hace un número de
// lecturas al CRUD que no depende del número de invitaciones.
func (s *OfertaService) Listar(ctx context.Context, solicitudID int) (models.ListadoOfertas, error) {
	if solicitudID <= 0 {
		return models.ListadoOfertas{}, errorSolicitud(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	visibles, err := s.autorizar(ctx, solicitudID)
	if err != nil {
		return models.ListadoOfertas{}, err
	}

	invitaciones, err := consultarInvitaciones(ctx, solicitudID)
	if err != nil {
		return models.ListadoOfertas{}, err
	}
	listado := models.ListadoOfertas{
		SolicitudId:     solicitudID,
		OfertasVisibles: visibles,
		Conteos:         models.ConteosOfertas{Invitados: len(invitaciones)},
		Invitaciones:    make([]models.InvitacionOferta, 0, len(invitaciones)),
	}
	if !visibles {
		for _, inv := range invitaciones {
			listado.Invitaciones = append(listado.Invitaciones, filaInvitacion(inv, nil, false))
		}
		ordenarInvitaciones(listado.Invitaciones)
		return listado, nil
	}

	estadosOferta, err := resolverEstadosPostulacion(ctx, s.parametros, s.config.TipoParametroEstadoPostulacion)
	if err != nil {
		return models.ListadoOfertas{}, err
	}
	resumenes, err := resumirOfertas(ctx, solicitudID, invitaciones, estadosOferta)
	if err != nil {
		return models.ListadoOfertas{}, err
	}
	conOferta := 0
	for _, inv := range invitaciones {
		resumen := resumenes[inv.Id]
		if resumen != nil {
			conOferta++
		}
		listado.Invitaciones = append(listado.Invitaciones, filaInvitacion(inv, resumen, true))
	}
	sinOferta := len(invitaciones) - conOferta
	listado.Conteos.ConOferta = &conOferta
	listado.Conteos.SinOferta = &sinOferta
	ordenarInvitaciones(listado.Invitaciones)
	return listado, nil
}

// autorizar valida la sesión, la solicitud, el rol y el estado. Devuelve si
// las ofertas ya se pueden mostrar (RN-29).
func (s *OfertaService) autorizar(ctx context.Context, solicitudID int) (bool, error) {
	if err := s.verificarConfiguracion(); err != nil {
		return false, err
	}
	sesion, err := s.sesion.Resolver(ctx)
	if err != nil {
		return false, err
	}
	cabecera, err := consultarCabeceraOferta(ctx, solicitudID)
	if err != nil {
		return false, err
	}
	if !rolEnGrupos(s.config.Roles, sesion.Roles, gruposConsultaOfertas) {
		return false, errorSolicitud(http.StatusForbidden, msgRolNoAutorizado, nil)
	}
	estados, err := resolverEstadosSolicitud(ctx, s.parametros, s.config.TipoParametroEstadoSolicitud)
	if err != nil {
		return false, err
	}
	codigo, _ := codigoDeEstado(estados, cabecera.EstadoId)
	switch codigo {
	case EstadoEnEvaluacion, EstadoAprobacionOrdenador, EstadoAdjudicada,
		EstadoObservacionesAdjudicacion, EstadoAdjudicacionConfirmada, EstadoDesierta:
		// La recepción ya cerró: las ofertas se ven para evaluar y adjudicar.
		return true, nil
	case EstadoEnviada, EstadoEnviadaModificada, EstadoModificandoSolicitud,
		EstadoEnRevisionOrdenador, EstadoModificacionRechazada:
		// Recepción abierta, con o sin modificación en curso: RN-29 decide por
		// la fecha de cierre (el cierre lo hace un job y puede no haber corrido).
		return cierreVencido(cabecera.FechaCierre, s.ahora()), nil
	default:
		// Borrador, Cancelada o un estado fuera de la tabla de transiciones.
		return false, errorSolicitud(http.StatusForbidden, msgOfertasNoDisponibles,
			fmt.Errorf("la solicitud %d está en el estado %d (%q)", solicitudID, cabecera.EstadoId, codigo))
	}
}

func (s *OfertaService) ahora() time.Time {
	if s.config.Ahora != nil {
		return s.config.Ahora()
	}
	return time.Now()
}

// cierreVencido indica si la fecha de cierre ya pasó: el periodo de
// cotización termina al final del día de cierre, en hora de Colombia, igual
// que en el MF. Sin fecha de cierre no se considera vencido.
func cierreVencido(fechaCierre *string, ahora time.Time) bool {
	if fechaCierre == nil || len(*fechaCierre) < len("2006-01-02") {
		return false
	}
	dia, err := time.ParseInLocation("2006-01-02", (*fechaCierre)[:len("2006-01-02")], zonaColombia)
	if err != nil {
		return false
	}
	return !ahora.Before(dia.AddDate(0, 0, 1))
}

// consultarCabeceraOferta lee la versión vigente de una solicitud activa. Si
// no existe responde 404.
func consultarCabeceraOferta(ctx context.Context, solicitudID int) (cabeceraOfertaCRUD, error) {
	consulta := fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,%s", solicitudID, consultaVersionesVigente)
	lista, err := listarCRUD[cabeceraOfertaCRUD](ctx, endpointCabeceraSolicitud, url.Values{
		"query":  {consulta},
		"fields": {"Id,EstadoId,FechaCierre"},
		"limit":  {"2"},
	})
	if err != nil {
		return cabeceraOfertaCRUD{}, err
	}
	switch {
	case len(lista) == 0:
		return cabeceraOfertaCRUD{}, errorSolicitud(http.StatusNotFound, msgSolicitudNoEncontrada, nil)
	case len(lista) > 1:
		return cabeceraOfertaCRUD{}, errorSolicitud(http.StatusConflict, msgSolicitudVariasVersion,
			fmt.Errorf("la solicitud %d tiene %d versiones vigentes", solicitudID, len(lista)))
	}
	return lista[0], nil
}

// consultarInvitaciones lee las invitaciones activas de la solicitud.
func consultarInvitaciones(ctx context.Context, solicitudID int) ([]invitacionCRUD, error) {
	lista, err := listarCRUD[invitacionCRUD](ctx, endpointInvitacionProveedor, url.Values{
		"query": {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"limit": {"0"},
	})
	if err != nil {
		return nil, err
	}
	invitaciones := lista[:0]
	for _, inv := range lista {
		// Defensa ante un filtro no aplicado por el CRUD.
		if inv.Activo && inv.Id > 0 && inv.MstSolicitudCotizacionId != nil &&
			inv.MstSolicitudCotizacionId.Id == solicitudID {
			invitaciones = append(invitaciones, inv)
		}
	}
	return invitaciones, nil
}

// resumirOfertas arma el resumen de la versión vigente de la oferta de cada
// invitación. La clave del mapa es el id de la invitación; las invitaciones
// sin oferta no aparecen.
func resumirOfertas(ctx context.Context, solicitudID int, invitaciones []invitacionCRUD, estadosOferta map[string]int) (map[int]*models.ResumenOferta, error) {
	resumenes := map[int]*models.ResumenOferta{}
	if len(invitaciones) == 0 {
		return resumenes, nil
	}

	// L3: ofertas de las invitaciones. Si una invitación tuviera más de una
	// oferta activa, se toma la más reciente.
	idsInvitacion := make([]int, 0, len(invitaciones))
	for _, inv := range invitaciones {
		idsInvitacion = append(idsInvitacion, inv.Id)
	}
	sort.Ints(idsInvitacion)
	ofertas, err := listarPorIds[ofertaCRUD](ctx, endpointOferta, "RelSolicitudCotizacionProveedorId.Id", idsInvitacion, "Activo:true")
	if err != nil {
		return nil, err
	}
	ofertaDeInvitacion := map[int]int{}
	for _, o := range ofertas {
		if !o.Activo || o.RelSolicitudCotizacionProveedorId == nil {
			continue
		}
		inv := o.RelSolicitudCotizacionProveedorId.Id
		if previa, existe := ofertaDeInvitacion[inv]; existe {
			logs.Warning("la invitación %d tiene más de una oferta activa (%d y %d); se usa la más reciente", inv, previa, o.Id)
			if previa > o.Id {
				continue
			}
		}
		ofertaDeInvitacion[inv] = o.Id
	}
	if len(ofertaDeInvitacion) == 0 {
		return resumenes, nil
	}
	idsOferta := valoresOrdenados(ofertaDeInvitacion)

	// L4: versiones de las ofertas.
	versiones, err := listarPorIds[versionOfertaCRUD](ctx, endpointVersionOferta, "MstCotizacionId.Id", idsOferta, "Activo:true")
	if err != nil {
		return nil, err
	}
	versionesDeOferta := map[int][]versionOfertaCRUD{}
	for _, v := range versiones {
		if v.Activo && v.MstCotizacionId != nil {
			versionesDeOferta[v.MstCotizacionId.Id] = append(versionesDeOferta[v.MstCotizacionId.Id], v)
		}
	}
	vigentes := map[int]versionOfertaCRUD{} // por oferta
	numeros := map[int]int{}
	idsVigentes := make([]int, 0, len(versionesDeOferta))
	for ofertaID, lista := range versionesDeOferta {
		ordenarVersiones(lista)
		indice := indiceVigente(lista)
		vigentes[ofertaID] = lista[indice]
		numeros[ofertaID] = indice + 1
		idsVigentes = append(idsVigentes, lista[indice].Id)
	}
	if len(idsVigentes) == 0 {
		return resumenes, nil
	}
	sort.Ints(idsVigentes)

	// L5: ítems de las versiones vigentes.
	relaciones, err := listarPorIds[relItemOfertaCRUD](ctx, endpointItemsVersionOferta, "MaestroId.Id", idsVigentes, "Activo:true")
	if err != nil {
		return nil, err
	}
	itemsDeVersion := map[int][]itemOfertaCRUD{}
	for _, r := range relaciones {
		if r.Activo && r.MaestroId != nil && r.DetalleId != nil && r.DetalleId.Activo {
			itemsDeVersion[r.MaestroId.Id] = append(itemsDeVersion[r.MaestroId.Id], *r.DetalleId)
		}
	}

	// L6: cantidades de los ítems de la solicitud.
	itemsSolicitud, err := consultarItemsSolicitud(ctx, solicitudID)
	if err != nil {
		return nil, err
	}

	// L7: documentos de las ofertas (solo se cuentan).
	documentos, err := listarPorIds[documentoOfertaCRUD](ctx, endpointDocumentoOferta, "CotizacionId.Id", idsOferta, "Activo:true")
	if err != nil {
		return nil, err
	}
	documentosDeOferta := map[int]int{}
	for _, d := range documentos {
		if d.Activo && d.CotizacionId != nil {
			documentosDeOferta[d.CotizacionId.Id]++
		}
	}

	noEnviados := estadosNoEnviados(estadosOferta)
	for invitacionID, ofertaID := range ofertaDeInvitacion {
		vigente, tieneVersion := vigentes[ofertaID]
		if !tieneVersion || noEnviados[vigente.EstadoId] {
			// Una oferta sin versiones activas, en borrador o vencida sin
			// enviar no es una oferta enviada.
			continue
		}
		_, totales, cotizados := armarItems(itemsDeVersion[vigente.Id], itemsSolicitud, vigente.Id)
		resumenes[invitacionID] = &models.ResumenOferta{
			Id:                ofertaID,
			VersionId:         vigente.Id,
			NumeroVersion:     numeros[ofertaID],
			CantidadVersiones: len(versionesDeOferta[ofertaID]),
			FechaEnvio:        vigente.FechaEnvio,
			FechaVencimiento:  vigente.FechaVencimiento,
			ItemsCotizados:    cotizados,
			ItemsSolicitud:    len(itemsSolicitud),
			Documentos:        documentosDeOferta[ofertaID],
			Totales:           totales,
			EstadoId:          vigente.EstadoId,
			EstadoCodigo:      codigoEstadoOferta(estadosOferta, vigente.EstadoId),
		}
	}
	return resumenes, nil
}

// consultarItemsSolicitud devuelve los ítems vigentes de la solicitud, por
// det_solicitud_cotizacion_id.
func consultarItemsSolicitud(ctx context.Context, solicitudID int) (map[int]itemSolicitudCRUD, error) {
	lista, err := listarCRUD[itemSolicitudCRUD](ctx, endpointItemSolicitud, url.Values{
		"query":  {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,RegistroActual:true,Activo:true", solicitudID)},
		"fields": {"DetSolicitudCotizacionId,Nombre,Descripcion,UnidadMedidaId,Cantidad,RegistroActual,Activo"},
		"limit":  {"0"},
	})
	if err != nil {
		return nil, err
	}
	items := map[int]itemSolicitudCRUD{}
	for _, it := range lista {
		if it.RegistroActual && it.Activo && it.DetSolicitudCotizacionId > 0 {
			items[it.DetSolicitudCotizacionId] = it
		}
	}
	return items, nil
}

// armarItems arma los ítems de una versión de la oferta con el nombre y la
// cantidad del ítem de la solicitud, y suma los totales: subtotal = valor ×
// cantidad, IVA = subtotal × tasa. Un ítem sin valor no está cotizado y no
// suma. Un ítem que no está vigente en la solicitud se devuelve sin cantidad,
// no suma y se registra en el log. Los ítems quedan ordenados como en la
// solicitud.
func armarItems(items []itemOfertaCRUD, solicitud map[int]itemSolicitudCRUD, versionID int) ([]models.ItemOferta, models.TotalesOferta, int) {
	var totales models.TotalesOferta
	cotizados := 0
	salida := make([]models.ItemOferta, 0, len(items))
	for _, it := range items {
		item := models.ItemOferta{
			Id:                       it.Id,
			DetCotizacionId:          it.DetCotizacionId,
			DetSolicitudCotizacionId: it.DetSolicitudCotizacionId,
			ValorUnitario:            it.ValorUnitario,
			Iva:                      it.Iva,
			FichaTecnica:             it.FichaTecnica,
		}
		base, enSolicitud := solicitud[it.DetSolicitudCotizacionId]
		if enSolicitud {
			item.Nombre = base.Nombre
			item.Descripcion = base.Descripcion
			item.UnidadMedidaId = base.UnidadMedidaId
			item.Cantidad = base.Cantidad
		} else {
			logs.Warning("la versión de oferta %d cotiza el ítem %d, que no está vigente en la solicitud",
				versionID, it.DetSolicitudCotizacionId)
		}
		if it.ValorUnitario != nil && enSolicitud {
			subtotal := *it.ValorUnitario * base.Cantidad
			item.Cotizado = true
			item.Subtotal = redondear(subtotal)
			item.ValorIva = redondear(subtotal * it.Iva)
			item.Total = redondear(item.Subtotal + item.ValorIva)
			totales.Subtotal += subtotal
			totales.Iva += subtotal * it.Iva
			cotizados++
		}
		salida = append(salida, item)
	}
	sort.SliceStable(salida, func(i, j int) bool {
		return salida[i].DetSolicitudCotizacionId < salida[j].DetSolicitudCotizacionId
	})
	totales.Subtotal = redondear(totales.Subtotal)
	totales.Iva = redondear(totales.Iva)
	totales.Total = redondear(totales.Subtotal + totales.Iva)
	return salida, totales, cotizados
}

// redondear deja dos decimales.
func redondear(v float64) float64 { return math.Round(v*100) / 100 }

// ordenarVersiones ordena por fecha de envío y, a igual fecha, por id.
func ordenarVersiones(lista []versionOfertaCRUD) {
	sort.SliceStable(lista, func(i, j int) bool {
		if lista[i].FechaEnvio != lista[j].FechaEnvio {
			return fechaAnterior(lista[i].FechaEnvio, lista[j].FechaEnvio)
		}
		return lista[i].Id < lista[j].Id
	})
}

// indiceVigente devuelve la posición de la versión con registro_actual. Si no
// hay ninguna marcada, toma la última enviada; si hay varias, la última de
// ellas.
func indiceVigente(lista []versionOfertaCRUD) int {
	indice := len(lista) - 1
	marcadas := 0
	for i, v := range lista {
		if v.RegistroActual {
			indice = i
			marcadas++
		}
	}
	if marcadas != 1 && len(lista) > 0 && lista[0].MstCotizacionId != nil {
		logs.Warning("la oferta %d tiene %d versiones vigentes; se usa la versión %d",
			lista[0].MstCotizacionId.Id, marcadas, lista[indice].Id)
	}
	return indice
}

// fechaAnterior compara fechas del CRUD. Si alguna no se puede leer, compara
// el texto.
func fechaAnterior(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339Nano, a)
	tb, errB := time.Parse(time.RFC3339Nano, b)
	if errA != nil || errB != nil {
		return a < b
	}
	return ta.Before(tb)
}

// filaInvitacion arma una fila del listado. Si las ofertas no son visibles
// (RN-29), TieneOferta y Oferta quedan en null.
func filaInvitacion(inv invitacionCRUD, resumen *models.ResumenOferta, visibles bool) models.InvitacionOferta {
	fila := models.InvitacionOferta{
		InvitacionId:    inv.Id,
		ProveedorId:     inv.ProveedorId,
		FechaInvitacion: inv.FechaCreacion,
	}
	if visibles {
		tiene := resumen != nil
		fila.TieneOferta = &tiene
		fila.Oferta = resumen
	}
	return fila
}

// ordenarInvitaciones deja primero las filas con oferta, por fecha de envío,
// y después las demás, por proveedor.
func ordenarInvitaciones(filas []models.InvitacionOferta) {
	sort.SliceStable(filas, func(i, j int) bool {
		a, b := filas[i].Oferta, filas[j].Oferta
		switch {
		case a != nil && b != nil:
			if a.FechaEnvio != b.FechaEnvio {
				return fechaAnterior(a.FechaEnvio, b.FechaEnvio)
			}
			return filas[i].ProveedorId < filas[j].ProveedorId
		case a != nil:
			return true
		case b != nil:
			return false
		}
		return filas[i].ProveedorId < filas[j].ProveedorId
	})
}

// valoresOrdenados devuelve los valores distintos del mapa, en orden.
func valoresOrdenados(m map[int]int) []int {
	vistos := map[int]bool{}
	ids := make([]int, 0, len(m))
	for _, v := range m {
		if !vistos[v] {
			vistos[v] = true
			ids = append(ids, v)
		}
	}
	sort.Ints(ids)
	return ids
}

// ── Detalle ─────────────────────────────────────────────────────────────────

// Obtener devuelve la oferta del proveedor en la solicitud: la versión
// vigente, o la indicada en versionID (0 = vigente), con sus ítems, sus
// totales, sus documentos y la lista de versiones.
//
// Orden de validación: ids (400), sesión (401), solicitud (404), rol (403),
// estado y RN-29 (403), invitación, oferta y versión (404). Así, un usuario
// sin permiso no puede saber si un proveedor está invitado.
func (s *OfertaService) Obtener(ctx context.Context, solicitudID, proveedorID, versionID int) (models.OfertaDetalle, error) {
	switch {
	case solicitudID <= 0:
		return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	case proveedorID <= 0:
		return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgProveedorIDInvalido, nil)
	case versionID < 0:
		return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgVersionIDInvalido, nil)
	}
	visibles, err := s.autorizar(ctx, solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	if !visibles {
		return models.OfertaDetalle{}, errorSolicitud(http.StatusForbidden, msgOfertaAntesDelCierre, nil)
	}

	invitacion, err := consultarInvitacionProveedor(ctx, solicitudID, proveedorID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	return s.armarDetalleOferta(ctx, solicitudID, proveedorID, invitacion.Id, versionID, false)
}

// ObtenerPropia devuelve la oferta del proveedor de la sesión en la solicitud,
// incluida la que todavía no envió (APLICANDO_POST) o venció sin enviarse: el
// proveedor necesita recuperarla para corregirla, enviarla o ajustarla. No
// aplica RN-29: la reserva de las ofertas es frente al solicitante, no frente
// a su autor.
//
// Orden de validación: ids (400), sesión (401), rol (403), solicitud (404),
// proveedor del usuario e invitación (403), oferta y versión (404).
func (s *OfertaService) ObtenerPropia(ctx context.Context, solicitudID, versionID int) (models.OfertaDetalle, error) {
	switch {
	case solicitudID <= 0:
		return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	case versionID < 0:
		return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgVersionIDInvalido, nil)
	}
	if err := s.verificarConfiguracion(); err != nil {
		return models.OfertaDetalle{}, err
	}
	p, err := s.participacionProveedor(ctx, solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	return s.armarDetalleOferta(ctx, solicitudID, p.proveedorID, p.invitacionID, versionID, true)
}

// armarDetalleOferta lee la oferta activa de la invitación y arma su detalle:
// la versión vigente, o la indicada en versionID (0 = vigente), con sus ítems,
// totales, documentos y la lista de versiones. Con incluirNoEnviadas en false
// (vista del solicitante) una oferta en borrador o vencida sin enviar responde
// 404, como si no existiera.
func (s *OfertaService) armarDetalleOferta(ctx context.Context, solicitudID, proveedorID, invitacionID, versionID int,
	incluirNoEnviadas bool) (models.OfertaDetalle, error) {
	msgSinOferta := msgProveedorSinOferta
	if incluirNoEnviadas {
		msgSinOferta = msgProveedorSinOfertaRegistrada
	}
	ofertas, err := listarPorIds[ofertaCRUD](ctx, endpointOferta, "RelSolicitudCotizacionProveedorId.Id", []int{invitacionID}, "Activo:true")
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	ofertaID := 0
	for _, o := range ofertas {
		if o.Activo && o.RelSolicitudCotizacionProveedorId != nil &&
			o.RelSolicitudCotizacionProveedorId.Id == invitacionID && o.Id > ofertaID {
			ofertaID = o.Id
		}
	}
	if ofertaID == 0 {
		return models.OfertaDetalle{}, errorSolicitud(http.StatusNotFound, msgSinOferta, nil)
	}

	todas, err := listarPorIds[versionOfertaCRUD](ctx, endpointVersionOferta, "MstCotizacionId.Id", []int{ofertaID}, "Activo:true")
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	versiones := make([]versionOfertaCRUD, 0, len(todas))
	for _, v := range todas {
		if v.Activo && v.MstCotizacionId != nil && v.MstCotizacionId.Id == ofertaID {
			versiones = append(versiones, v)
		}
	}
	if len(versiones) == 0 {
		return models.OfertaDetalle{}, errorSolicitud(http.StatusNotFound, msgSinOferta, nil)
	}
	ordenarVersiones(versiones)
	vigente := indiceVigente(versiones)
	estadosOferta, err := resolverEstadosPostulacion(ctx, s.parametros, s.config.TipoParametroEstadoPostulacion)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	if !incluirNoEnviadas && estadosNoEnviados(estadosOferta)[versiones[vigente].EstadoId] {
		// La oferta está en borrador o venció sin enviarse: para el
		// solicitante el proveedor no presentó oferta.
		return models.OfertaDetalle{}, errorSolicitud(http.StatusNotFound, msgSinOferta, nil)
	}
	elegida := vigente
	if versionID > 0 {
		elegida = -1
		for i, v := range versiones {
			if v.Id == versionID {
				elegida = i
			}
		}
		if elegida < 0 {
			return models.OfertaDetalle{}, errorSolicitud(http.StatusNotFound, msgVersionNoEncontrada, nil)
		}
	}
	version := versiones[elegida]

	relaciones, err := listarPorIds[relItemOfertaCRUD](ctx, endpointItemsVersionOferta, "MaestroId.Id", []int{version.Id}, "Activo:true")
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	var itemsVersion []itemOfertaCRUD
	for _, r := range relaciones {
		if r.Activo && r.MaestroId != nil && r.MaestroId.Id == version.Id && r.DetalleId != nil && r.DetalleId.Activo {
			itemsVersion = append(itemsVersion, *r.DetalleId)
		}
	}
	itemsSolicitud, err := consultarItemsSolicitud(ctx, solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	items, totales, _ := armarItems(itemsVersion, itemsSolicitud, version.Id)

	documentos, err := consultarDocumentosOferta(ctx, ofertaID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}

	resumen := make([]models.VersionResumen, len(versiones))
	for i, v := range versiones {
		resumen[i] = models.VersionResumen{Id: v.Id, Numero: i + 1, FechaEnvio: v.FechaEnvio, Vigente: i == vigente}
	}
	var anterior *int
	if version.AnteriorId != nil && version.AnteriorId.Id > 0 {
		id := version.AnteriorId.Id
		anterior = &id
	}
	return models.OfertaDetalle{
		Id:           ofertaID,
		SolicitudId:  solicitudID,
		ProveedorId:  proveedorID,
		InvitacionId: invitacionID,
		Version: models.VersionOferta{
			Id:                 version.Id,
			Numero:             elegida + 1,
			Vigente:            elegida == vigente,
			AnteriorId:         anterior,
			FechaEnvio:         version.FechaEnvio,
			FechaVencimiento:   version.FechaVencimiento,
			Descripcion:        version.Descripcion,
			InformacionEntrega: version.InformacionEntrega,
			Descuentos:         version.Descuentos,
			Observaciones:      version.Observaciones,
			SoporteCotizacion:  version.SoporteCotizacion,
			EstadoId:           version.EstadoId,
			EstadoCodigo:       codigoEstadoOferta(estadosOferta, version.EstadoId),
		},
		Versiones:  resumen,
		Items:      items,
		Totales:    totales,
		Documentos: documentos,
	}, nil
}

// consultarInvitacionProveedor lee la invitación activa del proveedor en la
// solicitud. Si no existe responde 404.
func consultarInvitacionProveedor(ctx context.Context, solicitudID, proveedorID int) (invitacionCRUD, error) {
	lista, err := listarCRUD[invitacionCRUD](ctx, endpointInvitacionProveedor, url.Values{
		"query": {fmt.Sprintf("MstSolicitudCotizacionId.Id:%d,ProveedorId:%d,Activo:true", solicitudID, proveedorID)},
		"limit": {"0"},
	})
	if err != nil {
		return invitacionCRUD{}, err
	}
	elegida := invitacionCRUD{}
	for _, inv := range lista {
		// Defensa ante un filtro no aplicado por el CRUD. Si hubiera varias
		// invitaciones activas, se toma la más reciente.
		if inv.Activo && inv.ProveedorId == proveedorID && inv.MstSolicitudCotizacionId != nil &&
			inv.MstSolicitudCotizacionId.Id == solicitudID && inv.Id > elegida.Id {
			elegida = inv
		}
	}
	if elegida.Id == 0 {
		return invitacionCRUD{}, errorSolicitud(http.StatusNotFound, msgProveedorNoInvitado, nil)
	}
	return elegida, nil
}

// consultarDocumentosOferta lee los documentos activos de la oferta, con el
// documento requerido y el documento expandidos, ordenados por documento
// requerido.
func consultarDocumentosOferta(ctx context.Context, ofertaID int) ([]models.DocumentoOferta, error) {
	lista, err := listarPorIds[documentoOfertaCRUD](ctx, endpointDocumentoOferta, "CotizacionId.Id", []int{ofertaID}, "Activo:true")
	if err != nil {
		return nil, err
	}
	documentos := make([]models.DocumentoOferta, 0, len(lista))
	for _, d := range lista {
		if !d.Activo || d.CotizacionId == nil || d.CotizacionId.Id != ofertaID {
			continue
		}
		doc := models.DocumentoOferta{Id: d.Id, FechaCreacion: d.FechaCreacion}
		if r := d.DocumentoRequeridoId; r != nil {
			doc.DocumentoRequeridoId = r.Id
			doc.Descripcion = r.Descripcion
			doc.Obligatorio = r.Obligatorio
		}
		if f := d.DocumentoId; f != nil {
			doc.DocumentoId = f.Id
			doc.TipoDocumentoId = f.TipoDocumentoId
			doc.Nombre = f.Nombre
			doc.Enlace = f.Enlace
		}
		documentos = append(documentos, doc)
	}
	ordenarDocumentosOferta(documentos)
	return documentos, nil
}

// ordenarDocumentosOferta ordena por documento requerido y, dentro de cada
// uno, por id.
func ordenarDocumentosOferta(documentos []models.DocumentoOferta) {
	sort.SliceStable(documentos, func(i, j int) bool {
		if documentos[i].DocumentoRequeridoId != documentos[j].DocumentoRequeridoId {
			return documentos[i].DocumentoRequeridoId < documentos[j].DocumentoRequeridoId
		}
		return documentos[i].Id < documentos[j].Id
	})
}

// ── Lecturas genéricas al CRUD ─────────────────────────────────────────────

// listarCRUD hace un GET de colección al CRUD de cotizaciones. Un 404 se toma
// como lista vacía (versiones anteriores del CRUD responden así cuando el
// filtro no encuentra registros); cualquier otro fallo responde 502.
func listarCRUD[T any](ctx context.Context, endpoint string, consulta url.Values) ([]T, error) {
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpoint, consulta, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return []T{}, nil
		}
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarOfertas, err)
	}
	lista, err := decodeAPIList[T](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarOfertas,
			fmt.Errorf("%s: %w", endpoint, err))
	}
	return lista, nil
}

// listarPorIds lee los registros cuyo campo está en ids, en lotes de
// tamanoLoteIds, con el filtro extra indicado.
func listarPorIds[T any](ctx context.Context, endpoint, campo string, ids []int, extra string) ([]T, error) {
	var todos []T
	for inicio := 0; inicio < len(ids); inicio += tamanoLoteIds {
		fin := min(inicio+tamanoLoteIds, len(ids))
		partes := make([]string, 0, fin-inicio)
		for _, id := range ids[inicio:fin] {
			partes = append(partes, strconv.Itoa(id))
		}
		condiciones := campo + "__in:" + strings.Join(partes, "|")
		if extra != "" {
			condiciones += "," + extra
		}
		lote, err := listarCRUD[T](ctx, endpoint, url.Values{"query": {condiciones}, "limit": {"0"}})
		if err != nil {
			return nil, err
		}
		todos = append(todos, lote...)
	}
	return todos, nil
}

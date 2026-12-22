package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Mensajes públicos de la actualización de la oferta.
const (
	msgReconfirmarConDatos  = "Para reconfirmar la oferta no envíe otros datos; para cambiarla envíe la oferta completa sin Reconfirmar"
	msgAjusteNoPermitido    = "La oferta solo se puede ajustar cuando la solicitud tiene una modificación aprobada (Enviada con modificaciones)"
	msgSinOfertaParaAjustar = "El proveedor no ha registrado oferta en esta solicitud; use el registro"
	msgAjusteYaRealizado    = "La oferta ya se ajustó o reconfirmó después de la última modificación aprobada de la solicitud"
	msgValidezOfertaVencida = "La validez de la oferta vigente ya venció; para mantenerla actualícela con una nueva FechaVencimiento"
	msgReconfirmarSinItems  = "Ningún ítem de la oferta sigue vigente en la solicitud; actualice la oferta"
	msgActualizarOferta     = "No fue posible actualizar la oferta"
)

// estadosAjusteOferta son los estados de la solicitud en los que el proveedor
// puede ajustar o reconfirmar su oferta: después de una modificación aprobada
// por el ordenador (diagrama de postulación: PENDIENTE_AJUSTE).
var estadosAjusteOferta = []string{EstadoEnviadaModificada}

type estadoHistSolicitudCRUD struct {
	Id                           int     `json:"Id"`
	HistMstSolicitudCotizacionId *idCRUD `json:"HistMstSolicitudCotizacionId"`
	EstadoHistId                 int     `json:"EstadoHistId"`
	Activo                       bool    `json:"Activo"`
	FechaCreacion                string  `json:"FechaCreacion"`
}

// ofertaActual es la oferta registrada del proveedor: sus versiones ordenadas
// por envío, la vigente y los ítems de la vigente.
type ofertaActual struct {
	ofertaID  int
	versiones []versionOfertaCRUD
	vigente   versionOfertaCRUD
	items     []itemOfertaCRUD
}

// planAjuste es lo que se escribe para crear la nueva versión. Se arma antes
// de escribir para validar todo primero.
type planAjuste struct {
	vencimiento        time.Time
	descripcion        *string
	informacionEntrega *string
	descuentos         *string
	observaciones      *string
	soporte            string
	// itemsReusados se enlazan a la nueva versión sin cambios; itemsNuevos se
	// crean; itemsRetirados dejan de ser el registro actual de su ítem.
	itemsReusados  []itemOfertaCRUD
	itemsNuevos    []models.ItemOfertaRegistro
	itemsRetirados []itemOfertaCRUD
	// documentosNuevos se crean; documentosRetirados se borran (borrado
	// lógico); documentosConservados siguen igual.
	documentosNuevos      []models.DocumentoOfertaRegistro
	documentosRetirados   []models.DocumentoOferta
	documentosConservados []models.DocumentoOferta
	// retiroVersion y restauracionVersion son los PUT que dejan la versión
	// anterior fuera del registro actual y que la devuelven si algo falla.
	retiroVersion       map[string]any
	restauracionVersion map[string]any
}

// Actualizar crea una nueva versión de la oferta del proveedor de la sesión:
// con los datos enviados o, si Reconfirmar es true, con los de la versión
// vigente. La versión anterior queda en el historial.
//
// Sigue el diagrama de postulación: solo se ajusta con la solicitud en
// Enviada con modificaciones, antes del cierre, y una sola vez por cada
// modificación aprobada.
//
// Orden de validación: id y cuerpo (400), sesión (401), rol (403), solicitud
// (404), proveedor del usuario e invitación (403), estado y fecha de cierre
// (409), oferta registrada (409), ajuste ya hecho (409), ítems y documentos
// contra la solicitud (400) y, al reconfirmar, validez de la oferta (409).
//
// El CRUD no tiene transacciones: si una escritura falla se deshacen, en
// orden inverso, las ya hechas y se responde 502.
func (s *OfertaService) Actualizar(ctx context.Context, solicitudID int, entrada models.OfertaActualizacion) (models.OfertaDetalle, error) {
	if solicitudID <= 0 {
		return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	if s.parametros == nil || s.sesion == nil || s.config.TipoParametroEstadoSolicitud == "" {
		return models.OfertaDetalle{}, errorSolicitud(http.StatusInternalServerError, msgOfertaNoConfigurada,
			errors.New("faltan Parámetros, la sesión o el tipo de parámetro del estado"))
	}
	ahora := s.ahora().In(zonaColombia)
	var vencimiento time.Time
	if entrada.Reconfirmar {
		if traeDatosDeOferta(entrada.OfertaRegistro) {
			return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgReconfirmarConDatos, nil)
		}
	} else {
		v, err := validarRegistroOferta(entrada.OfertaRegistro, ahora)
		if err != nil {
			return models.OfertaDetalle{}, err
		}
		vencimiento = v
	}

	sesion, err := s.sesion.Resolver(ctx)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	if !rolEnGrupos(s.config.Roles, sesion.Roles, gruposRegistroOferta) {
		return models.OfertaDetalle{}, errorSolicitud(http.StatusForbidden, msgRolNoAutorizado, nil)
	}
	cabecera, err := consultarCabeceraOferta(ctx, solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	proveedorID, err := consultarProveedorPorTercero(ctx, sesion.TerceroId)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	invitacion, err := consultarInvitacionProveedor(ctx, solicitudID, proveedorID)
	if err != nil {
		var se *SolicitudError
		if errors.As(err, &se) && se.StatusCode == http.StatusNotFound {
			return models.OfertaDetalle{}, errorSolicitud(http.StatusForbidden, msgRegistroNoInvitado, nil)
		}
		return models.OfertaDetalle{}, err
	}
	estados, err := s.verificarEstadoYCierre(ctx, solicitudID, cabecera, ahora, estadosAjusteOferta, msgAjusteNoPermitido)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	actual, err := consultarOfertaActual(ctx, invitacion.Id)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	aprobacion, err := ultimaAprobacionModificacion(ctx, cabecera.Id, estados[EstadoEnviadaModificada])
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	// Las dos fechas las pone el CRUD al crear cada registro, con el mismo
	// reloj: son comparables. Sin registro de la aprobación no hay cómo saber
	// si ya se ajustó, y se permite.
	if aprobacion != "" && !fechaAnterior(actual.vigente.FechaCreacion, aprobacion) {
		return models.OfertaDetalle{}, errorSolicitud(http.StatusConflict, msgAjusteYaRealizado,
			fmt.Errorf("la versión %d de la oferta (%s) es posterior a la aprobación (%s)",
				actual.vigente.Id, actual.vigente.FechaCreacion, aprobacion))
	}

	itemsSolicitud, err := consultarItemsSolicitud(ctx, solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	requeridos, err := consultarRequeridos(ctx, solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	documentos, err := consultarDocumentosOferta(ctx, actual.ofertaID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	var plan planAjuste
	if entrada.Reconfirmar {
		plan, err = planearReconfirmacion(actual, itemsSolicitud, requeridos, documentos, ahora)
	} else {
		plan, err = planearActualizacion(entrada.OfertaRegistro, vencimiento, actual, itemsSolicitud, requeridos, documentos)
	}
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	if plan.retiroVersion, plan.restauracionVersion, err = cuerposRetiroVersion(actual.vigente, sesion.TerceroId); err != nil {
		return models.OfertaDetalle{}, err
	}

	escritor := &escritorOferta{usuarioID: sesion.TerceroId, mensaje: msgActualizarOferta}
	escrita, err := escritor.ajustar(ctx, actual, plan, ahora, requeridos)
	if err != nil {
		escritor.revertir(ctx)
		return models.OfertaDetalle{}, err
	}

	items, totales, _ := armarItems(escrita.items, itemsSolicitud, escrita.version.Id)
	versiones := make([]models.VersionResumen, 0, len(actual.versiones)+1)
	for i, v := range actual.versiones {
		versiones = append(versiones, models.VersionResumen{Id: v.Id, Numero: i + 1, FechaEnvio: v.FechaEnvio})
	}
	versiones = append(versiones, models.VersionResumen{
		Id: escrita.version.Id, Numero: escrita.version.Numero, FechaEnvio: escrita.version.FechaEnvio, Vigente: true,
	})
	return models.OfertaDetalle{
		Id:           actual.ofertaID,
		SolicitudId:  solicitudID,
		ProveedorId:  proveedorID,
		InvitacionId: invitacion.Id,
		Version:      escrita.version,
		Versiones:    versiones,
		Items:        items,
		Totales:      totales,
		Documentos:   escrita.documentos,
	}, nil
}

// traeDatosDeOferta indica si el cuerpo trae algún dato de la oferta además
// de Reconfirmar.
func traeDatosDeOferta(e models.OfertaRegistro) bool {
	return e.FechaVencimiento != nil || e.Descripcion != nil || e.InformacionEntrega != nil ||
		e.Descuentos != nil || e.Observaciones != nil || e.SoporteCotizacion != nil ||
		e.Items != nil || e.Documentos != nil
}

// consultarOfertaActual lee la oferta activa de la invitación, sus versiones
// y los ítems de la vigente. Sin oferta responde 409.
func consultarOfertaActual(ctx context.Context, invitacionID int) (ofertaActual, error) {
	ofertas, err := listarPorIds[ofertaCRUD](ctx, endpointOferta, "RelSolicitudCotizacionProveedorId.Id", []int{invitacionID}, "Activo:true")
	if err != nil {
		return ofertaActual{}, err
	}
	ofertaID := 0
	for _, o := range ofertas {
		if o.Activo && o.RelSolicitudCotizacionProveedorId != nil &&
			o.RelSolicitudCotizacionProveedorId.Id == invitacionID && o.Id > ofertaID {
			ofertaID = o.Id
		}
	}
	if ofertaID == 0 {
		return ofertaActual{}, errorSolicitud(http.StatusConflict, msgSinOfertaParaAjustar, nil)
	}
	todas, err := listarPorIds[versionOfertaCRUD](ctx, endpointVersionOferta, "MstCotizacionId.Id", []int{ofertaID}, "Activo:true")
	if err != nil {
		return ofertaActual{}, err
	}
	versiones := make([]versionOfertaCRUD, 0, len(todas))
	for _, v := range todas {
		if v.Activo && v.MstCotizacionId != nil && v.MstCotizacionId.Id == ofertaID {
			versiones = append(versiones, v)
		}
	}
	if len(versiones) == 0 {
		return ofertaActual{}, errorSolicitud(http.StatusConflict, msgSinOfertaParaAjustar,
			fmt.Errorf("la oferta %d no tiene versiones activas", ofertaID))
	}
	ordenarVersiones(versiones)
	vigente := versiones[indiceVigente(versiones)]

	relaciones, err := listarPorIds[relItemOfertaCRUD](ctx, endpointItemsVersionOferta, "MaestroId.Id", []int{vigente.Id}, "Activo:true")
	if err != nil {
		return ofertaActual{}, err
	}
	var items []itemOfertaCRUD
	for _, r := range relaciones {
		if r.Activo && r.MaestroId != nil && r.MaestroId.Id == vigente.Id && r.DetalleId != nil && r.DetalleId.Activo {
			items = append(items, *r.DetalleId)
		}
	}
	return ofertaActual{ofertaID: ofertaID, versiones: versiones, vigente: vigente, items: items}, nil
}

// ultimaAprobacionModificacion devuelve la fecha del último registro de
// historial que dejó la versión vigente de la solicitud en Enviada con
// modificaciones, o "" si no hay ninguno.
func ultimaAprobacionModificacion(ctx context.Context, versionSolicitudID, estadoID int) (string, error) {
	lista, err := listarCRUD[estadoHistSolicitudCRUD](ctx, endpointEstadoHistSolicitud, url.Values{
		"query": {fmt.Sprintf("HistMstSolicitudCotizacionId.Id:%d,EstadoHistId:%d,Activo:true", versionSolicitudID, estadoID)},
		"limit": {"0"},
	})
	if err != nil {
		return "", err
	}
	ultima := ""
	for _, h := range lista {
		// Defensa ante un filtro no aplicado por el CRUD.
		if !h.Activo || h.EstadoHistId != estadoID || h.HistMstSolicitudCotizacionId == nil ||
			h.HistMstSolicitudCotizacionId.Id != versionSolicitudID || h.FechaCreacion == "" {
			continue
		}
		if ultima == "" || fechaAnterior(ultima, h.FechaCreacion) {
			ultima = h.FechaCreacion
		}
	}
	return ultima, nil
}

// planearReconfirmacion mantiene los datos de la versión vigente, los ítems
// todavía vigentes en la solicitud y los documentos.
func planearReconfirmacion(actual ofertaActual, itemsSolicitud map[int]itemSolicitudCRUD,
	requeridos map[int]requeridoCRUD, documentos []models.DocumentoOferta, ahora time.Time) (planAjuste, error) {
	vencimiento, err := horaGuardadaCRUD(actual.vigente.FechaVencimiento)
	if err != nil {
		return planAjuste{}, errorSolicitud(http.StatusBadGateway, msgActualizarOferta,
			fmt.Errorf("FechaVencimiento de la versión %d: %w", actual.vigente.Id, err))
	}
	hoy := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 0, 0, 0, 0, zonaColombia)
	if vencimiento.Before(hoy) {
		return planAjuste{}, errorSolicitud(http.StatusConflict, msgValidezOfertaVencida, nil)
	}
	plan := planAjuste{
		vencimiento:           vencimiento,
		descripcion:           actual.vigente.Descripcion,
		informacionEntrega:    actual.vigente.InformacionEntrega,
		descuentos:            actual.vigente.Descuentos,
		observaciones:         actual.vigente.Observaciones,
		soporte:               actual.vigente.SoporteCotizacion,
		documentosConservados: documentos,
	}
	for _, it := range actual.items {
		if _, vigente := itemsSolicitud[it.DetSolicitudCotizacionId]; vigente {
			plan.itemsReusados = append(plan.itemsReusados, it)
		} else {
			plan.itemsRetirados = append(plan.itemsRetirados, it)
		}
	}
	if len(plan.itemsReusados) == 0 {
		return planAjuste{}, errorSolicitud(http.StatusConflict, msgReconfirmarSinItems, nil)
	}
	if err := verificarObligatorios(plan.documentosConservados, nil, requeridos); err != nil {
		return planAjuste{}, err
	}
	return plan, nil
}

// planearActualizacion arma la nueva versión con los datos enviados. Un ítem
// que no cambió se enlaza sin crear otro registro; uno que cambió o es nuevo
// se crea, y el anterior deja de ser el registro actual. Los ítems de la
// versión vigente que no vienen dejan de cotizarse.
func planearActualizacion(entrada models.OfertaRegistro, vencimiento time.Time, actual ofertaActual,
	itemsSolicitud map[int]itemSolicitudCRUD, requeridos map[int]requeridoCRUD,
	documentos []models.DocumentoOferta) (planAjuste, error) {
	for _, it := range entrada.Items {
		if _, existe := itemsSolicitud[*it.DetSolicitudCotizacionId]; !existe {
			return planAjuste{}, errorSolicitud(http.StatusBadRequest, msgItemNoEsDeLaSolicitud,
				fmt.Errorf("el ítem %d no está vigente en la solicitud", *it.DetSolicitudCotizacionId))
		}
	}
	plan := planAjuste{
		vencimiento:        vencimiento,
		descripcion:        entrada.Descripcion,
		informacionEntrega: entrada.InformacionEntrega,
		descuentos:         entrada.Descuentos,
		observaciones:      entrada.Observaciones,
		soporte:            strings.TrimSpace(*entrada.SoporteCotizacion),
	}

	actuales := map[int]itemOfertaCRUD{}
	for _, it := range actual.items {
		if previo, existe := actuales[it.DetSolicitudCotizacionId]; !existe || it.Id > previo.Id {
			actuales[it.DetSolicitudCotizacionId] = it
		}
	}
	enviados := map[int]bool{}
	for _, it := range entrada.Items {
		det := *it.DetSolicitudCotizacionId
		enviados[det] = true
		previo, existe := actuales[det]
		switch {
		case existe && mismoItem(previo, it):
			plan.itemsReusados = append(plan.itemsReusados, previo)
		case existe:
			plan.itemsNuevos = append(plan.itemsNuevos, it)
			plan.itemsRetirados = append(plan.itemsRetirados, previo)
		default:
			plan.itemsNuevos = append(plan.itemsNuevos, it)
		}
	}
	for _, it := range actual.items {
		if !enviados[it.DetSolicitudCotizacionId] {
			plan.itemsRetirados = append(plan.itemsRetirados, it)
		}
	}

	if entrada.Documentos == nil {
		plan.documentosConservados = documentos
	} else {
		reemplazados := map[int]bool{}
		for _, d := range entrada.Documentos {
			requerido := *d.DocumentoRequeridoId
			if _, existe := requeridos[requerido]; !existe {
				return planAjuste{}, errorSolicitud(http.StatusBadRequest, msgDocumentoNoEsDeLaSolicitud, nil)
			}
			reemplazados[requerido] = true
			enlace := strings.TrimSpace(*d.Enlace)
			conservado := false
			for _, previo := range documentos {
				if previo.DocumentoRequeridoId != requerido {
					continue
				}
				if !conservado && previo.Enlace == enlace {
					plan.documentosConservados = append(plan.documentosConservados, previo)
					conservado = true
				} else {
					plan.documentosRetirados = append(plan.documentosRetirados, previo)
				}
			}
			if !conservado {
				plan.documentosNuevos = append(plan.documentosNuevos, d)
			}
		}
		for _, previo := range documentos {
			if !reemplazados[previo.DocumentoRequeridoId] {
				plan.documentosConservados = append(plan.documentosConservados, previo)
			}
		}
	}
	if err := verificarObligatorios(plan.documentosConservados, plan.documentosNuevos, requeridos); err != nil {
		return planAjuste{}, err
	}
	return plan, nil
}

// mismoItem indica si el ítem enviado tiene los mismos datos que el registro
// actual.
func mismoItem(previo itemOfertaCRUD, it models.ItemOfertaRegistro) bool {
	return previo.ValorUnitario != nil && *previo.ValorUnitario == *it.ValorUnitario &&
		previo.Iva == *it.Iva && strings.TrimSpace(previo.FichaTecnica) == strings.TrimSpace(*it.FichaTecnica)
}

// verificarObligatorios exige que, entre los documentos que quedan y los
// nuevos, estén todos los requeridos obligatorios de la solicitud. Cubre el
// caso de una modificación que agregó un documento obligatorio.
func verificarObligatorios(conservados []models.DocumentoOferta, nuevos []models.DocumentoOfertaRegistro,
	requeridos map[int]requeridoCRUD) error {
	presentes := map[int]bool{}
	for _, d := range conservados {
		presentes[d.DocumentoRequeridoId] = true
	}
	for _, d := range nuevos {
		presentes[*d.DocumentoRequeridoId] = true
	}
	for id, r := range requeridos {
		if r.Obligatorio && !presentes[id] {
			return errorSolicitud(http.StatusBadRequest, msgDocumentoObligatorioFalta,
				fmt.Errorf("falta el documento requerido %d", id))
		}
	}
	return nil
}

// cuerposRetiroVersion arma el PUT que deja la versión fuera del registro
// actual y el que la restaura. El CRUD exige en el PUT las fechas, que se
// reenvían con la hora guardada (ver horaGuardadaCRUD).
func cuerposRetiroVersion(v versionOfertaCRUD, usuarioID int) (map[string]any, map[string]any, error) {
	envio, err := horaGuardadaCRUD(v.FechaEnvio)
	if err != nil {
		return nil, nil, errorSolicitud(http.StatusBadGateway, msgActualizarOferta,
			fmt.Errorf("FechaEnvio de la versión %d: %w", v.Id, err))
	}
	vencimiento, err := horaGuardadaCRUD(v.FechaVencimiento)
	if err != nil {
		return nil, nil, errorSolicitud(http.StatusBadGateway, msgActualizarOferta,
			fmt.Errorf("FechaVencimiento de la versión %d: %w", v.Id, err))
	}
	cuerpo := func(actual bool) map[string]any {
		return map[string]any{
			"EstadoId":              v.EstadoId,
			"FechaEnvio":            envio.Format(time.RFC3339Nano),
			"FechaVencimiento":      vencimiento.Format(time.RFC3339Nano),
			"SoporteCotizacion":     v.SoporteCotizacion,
			"RegistroActual":        actual,
			"UsuarioModificacionId": usuarioID,
		}
	}
	return cuerpo(false), cuerpo(true), nil
}

// cuerpoItemOferta arma el PUT que cambia registro_actual de un ítem. El CRUD
// exige en el PUT estos campos; ValorUnitario, que no viene, conserva su valor.
func cuerpoItemOferta(it itemOfertaCRUD, actual bool, usuarioID int) map[string]any {
	return map[string]any{
		"DetCotizacionId":          it.DetCotizacionId,
		"DetSolicitudCotizacionId": it.DetSolicitudCotizacionId,
		"Iva":                      it.Iva,
		"FichaTecnica":             it.FichaTecnica,
		"RegistroActual":           actual,
		"UsuarioModificacionId":    usuarioID,
	}
}

// horaGuardadaCRUD recupera la hora que el CRUD tiene guardada en una columna
// timestamp. El CRUD guarda la hora de Colombia que recibe, pero al leerla la
// toma como UTC: la fecha llega 5 horas antes (pendiente del CRUD anotado en
// #115). Se toma el reloj UTC de la fecha leída y se interpreta en Colombia.
// Cuando se corrija el CRUD, esta función debe devolver la fecha tal cual.
func horaGuardadaCRUD(texto string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, texto)
	if err != nil {
		return time.Time{}, err
	}
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), u.Hour(), u.Minute(), u.Second(), u.Nanosecond(), zonaColombia), nil
}

// ── Escritura ───────────────────────────────────────────────────────────────

type ajusteEscrito struct {
	version    models.VersionOferta
	items      []itemOfertaCRUD
	documentos []models.DocumentoOferta
}

// ajustar escribe la nueva versión. Primero crea lo nuevo y al final retira
// la versión anterior, para que la oferta nunca quede sin versión vigente.
func (e *escritorOferta) ajustar(ctx context.Context, actual ofertaActual, plan planAjuste, ahora time.Time,
	requeridos map[int]requeridoCRUD) (ajusteEscrito, error) {
	fechaEnvio := ahora.Format(time.RFC3339)
	fechaVencimiento := plan.vencimiento.Format(time.RFC3339)
	versionID, err := e.crear(ctx, endpointVersionOferta, map[string]any{
		"MstCotizacionId":    map[string]any{"Id": actual.ofertaID},
		"AnteriorId":         map[string]any{"Id": actual.vigente.Id},
		"FechaEnvio":         fechaEnvio,
		"FechaVencimiento":   fechaVencimiento,
		"Descripcion":        plan.descripcion,
		"InformacionEntrega": plan.informacionEntrega,
		"Descuentos":         plan.descuentos,
		"Observaciones":      plan.observaciones,
		"SoporteCotizacion":  plan.soporte,
		"RegistroActual":     true,
		"EstadoId":           estadoOfertaSinDefinir,
		"UsuarioCreacionId":  e.usuarioID,
	})
	if err != nil {
		return ajusteEscrito{}, err
	}

	items := make([]itemOfertaCRUD, 0, len(plan.itemsReusados)+len(plan.itemsNuevos))
	enlazar := func(itemID int) error {
		_, err := e.crear(ctx, endpointItemsVersionOferta, map[string]any{
			"MaestroId":         map[string]any{"Id": versionID},
			"DetalleId":         map[string]any{"Id": itemID},
			"UsuarioCreacionId": e.usuarioID,
		})
		return err
	}
	for _, it := range plan.itemsReusados {
		if err := enlazar(it.Id); err != nil {
			return ajusteEscrito{}, err
		}
		items = append(items, it)
	}
	for _, it := range plan.itemsNuevos {
		det := *it.DetSolicitudCotizacionId
		ficha := strings.TrimSpace(*it.FichaTecnica)
		itemID, err := e.crear(ctx, endpointItemOferta, map[string]any{
			"DetCotizacionId":          det,
			"MstCotizacionId":          map[string]any{"Id": actual.ofertaID},
			"DetSolicitudCotizacionId": det,
			"ValorUnitario":            *it.ValorUnitario,
			"Iva":                      *it.Iva,
			"FichaTecnica":             ficha,
			"RegistroActual":           true,
			"UsuarioCreacionId":        e.usuarioID,
		})
		if err != nil {
			return ajusteEscrito{}, err
		}
		if err := enlazar(itemID); err != nil {
			return ajusteEscrito{}, err
		}
		valor := *it.ValorUnitario
		items = append(items, itemOfertaCRUD{
			Id: itemID, DetCotizacionId: det, DetSolicitudCotizacionId: det,
			ValorUnitario: &valor, Iva: *it.Iva, FichaTecnica: ficha, Activo: true,
		})
	}

	documentos := append([]models.DocumentoOferta(nil), plan.documentosConservados...)
	for _, d := range plan.documentosNuevos {
		requerido := requeridos[*d.DocumentoRequeridoId]
		enlace := strings.TrimSpace(*d.Enlace)
		documentoID, err := e.crear(ctx, endpointRecursoDocumento, map[string]any{
			"TipoDocumentoId":   requerido.TipoDocumentoId,
			"Enlace":            enlace,
			"UsuarioCreacionId": e.usuarioID,
		})
		if err != nil {
			return ajusteEscrito{}, err
		}
		relacionID, err := e.crear(ctx, endpointDocumentoOferta, map[string]any{
			"DocumentoRequeridoId": map[string]any{"Id": requerido.Id},
			"CotizacionId":         map[string]any{"Id": actual.ofertaID},
			"DocumentoId":          map[string]any{"Id": documentoID},
			"UsuarioCreacionId":    e.usuarioID,
		})
		if err != nil {
			return ajusteEscrito{}, err
		}
		documentos = append(documentos, models.DocumentoOferta{
			Id:                   relacionID,
			DocumentoRequeridoId: requerido.Id,
			Descripcion:          requerido.Descripcion,
			Obligatorio:          requerido.Obligatorio,
			DocumentoId:          documentoID,
			TipoDocumentoId:      requerido.TipoDocumentoId,
			Enlace:               enlace,
			FechaCreacion:        fechaEnvio,
		})
	}
	for _, d := range plan.documentosRetirados {
		if err := e.modificar(ctx, endpointDocumentoOferta, d.Id, nil,
			map[string]any{"Activo": true, "UsuarioModificacionId": e.usuarioID}, msgActualizarOferta); err != nil {
			return ajusteEscrito{}, err
		}
	}
	for _, it := range plan.itemsRetirados {
		if err := e.modificar(ctx, endpointItemOferta, it.Id, cuerpoItemOferta(it, false, e.usuarioID),
			cuerpoItemOferta(it, true, e.usuarioID), msgActualizarOferta); err != nil {
			return ajusteEscrito{}, err
		}
	}
	if err := e.modificar(ctx, endpointVersionOferta, actual.vigente.Id, plan.retiroVersion,
		plan.restauracionVersion, msgActualizarOferta); err != nil {
		return ajusteEscrito{}, err
	}

	ordenarDocumentosOferta(documentos)
	anterior := actual.vigente.Id
	return ajusteEscrito{
		version: models.VersionOferta{
			Id:                 versionID,
			Numero:             len(actual.versiones) + 1,
			Vigente:            true,
			AnteriorId:         &anterior,
			FechaEnvio:         fechaEnvio,
			FechaVencimiento:   fechaVencimiento,
			Descripcion:        plan.descripcion,
			InformacionEntrega: plan.informacionEntrega,
			Descuentos:         plan.descuentos,
			Observaciones:      plan.observaciones,
			SoporteCotizacion:  plan.soporte,
		},
		items:      items,
		documentos: documentos,
	}, nil
}

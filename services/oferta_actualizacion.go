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
	msgReconfirmarBorrador  = "La oferta todavía no se ha enviado; no hay nada que reconfirmar"
	msgOfertaNoModificable  = "La oferta no se puede modificar en su estado actual"
	msgAccionOfertaInvalida = "Accion no es válida; la acción disponible es ENVIAR"
	msgOfertaNoEnviable     = "La oferta ya fue enviada o no se puede enviar en su estado actual"
	msgEnvioSinItems        = "La oferta no cotiza ningún ítem; actualícela antes de enviarla"
	msgEnvioItemNoVigente   = "La oferta cotiza un ítem que ya no está vigente en la solicitud; actualícela antes de enviarla"
	msgEnviarOferta         = "No fue posible enviar la oferta"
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
	// relaciones da, por Id del ítem, el Id de su relación con la vigente.
	relaciones map[int]int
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

// Actualizar cambia la oferta del proveedor de la sesión según el estado de
// su postulación (EST_POST_COT):
//
//   - APLICANDO_POST (borrador, todavía no enviada): se corrige la misma
//     versión, sin crear historial. Solo con la solicitud Enviada y antes del
//     cierre. No admite Reconfirmar.
//   - PEND_AJUSTE_POST, OFERTA_ENVIADA_POST o AJUSTE_CONF_POST: se crea una
//     versión nueva (en AJUSTE_CONF_POST) con los datos enviados o, si
//     Reconfirmar es true, con los de la versión vigente. Solo con la
//     solicitud en Enviada con modificaciones y antes del cierre. Mientras no
//     esté definido quién deja la oferta en PEND_AJUSTE_POST, en los otros dos
//     estados se permite un ajuste por cada modificación aprobada, comparando
//     fechas con el historial de la solicitud.
//   - Cualquier otro estado: 409.
//
// Las ofertas registradas antes del catálogo (estado que no está en
// EST_POST_COT) se tratan como enviadas.
//
// Orden de validación: id y cuerpo (400), sesión (401), rol (403), solicitud
// (404), proveedor del usuario e invitación (403), oferta registrada (409),
// estado de la oferta (409), estado y fecha de cierre de la solicitud (409),
// ajuste ya hecho (409), ítems y documentos contra la solicitud (400) y, al
// reconfirmar, validez de la oferta (409).
//
// El CRUD no tiene transacciones: si una escritura falla se deshacen, en
// orden inverso, las ya hechas y se responde 502.
func (s *OfertaService) Actualizar(ctx context.Context, solicitudID int, entrada models.OfertaActualizacion) (models.OfertaDetalle, error) {
	if solicitudID <= 0 {
		return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	if err := s.verificarConfiguracion(); err != nil {
		return models.OfertaDetalle{}, err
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

	p, err := s.participacionProveedor(ctx, solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	actual, err := consultarOfertaActual(ctx, p.invitacionID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	estadosOferta, err := resolverEstadosPostulacion(ctx, s.parametros, s.config.TipoParametroEstadoPostulacion)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	codigo := codigoEstadoOferta(estadosOferta, actual.vigente.EstadoId)
	switch codigo {
	case EstadoPostAplicando:
		if entrada.Reconfirmar {
			return models.OfertaDetalle{}, errorSolicitud(http.StatusConflict, msgReconfirmarBorrador, nil)
		}
		return s.corregirBorrador(ctx, p, actual, entrada.OfertaRegistro, vencimiento, ahora,
			models.EstadoOferta{Id: actual.vigente.EstadoId, Codigo: codigo})
	case EstadoPostPendienteAjuste, EstadoPostOfertaEnviada, EstadoPostAjusteConfirmado, "":
	default:
		return models.OfertaDetalle{}, errorSolicitud(http.StatusConflict, msgOfertaNoModificable,
			fmt.Errorf("la versión %d de la oferta está en %q", actual.vigente.Id, codigo))
	}

	estados, err := s.verificarEstadoYCierre(ctx, solicitudID, p.cabecera, ahora, estadosAjusteOferta, msgAjusteNoPermitido)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	// En PEND_AJUSTE_POST el estado ya dice que falta el ajuste. En los demás
	// se usa la regla provisional: las dos fechas las pone el CRUD al crear
	// cada registro, con el mismo reloj, y son comparables. Sin registro de la
	// aprobación no hay cómo saber si ya se ajustó, y se permite.
	if codigo != EstadoPostPendienteAjuste {
		aprobacion, err := ultimaAprobacionModificacion(ctx, p.cabecera.Id, estados[EstadoEnviadaModificada])
		if err != nil {
			return models.OfertaDetalle{}, err
		}
		if aprobacion != "" && !fechaAnterior(actual.vigente.FechaCreacion, aprobacion) {
			return models.OfertaDetalle{}, errorSolicitud(http.StatusConflict, msgAjusteYaRealizado,
				fmt.Errorf("la versión %d de la oferta (%s) es posterior a la aprobación (%s)",
					actual.vigente.Id, actual.vigente.FechaCreacion, aprobacion))
		}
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
	motivo := motivoAjusteOferta
	if entrada.Reconfirmar {
		plan, err = planearReconfirmacion(actual, itemsSolicitud, requeridos, documentos, ahora)
		motivo = motivoReconfirmacion
	} else {
		plan, err = planearActualizacion(entrada.OfertaRegistro, vencimiento, actual, itemsSolicitud, requeridos, documentos)
	}
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	if plan.retiroVersion, plan.restauracionVersion, err = cuerposRetiroVersion(actual.vigente, p.usuarioID); err != nil {
		return models.OfertaDetalle{}, err
	}

	escritor := &escritorOferta{usuarioID: p.usuarioID, mensaje: msgActualizarOferta}
	estadoNuevo := models.EstadoOferta{Id: estadosOferta[EstadoPostAjusteConfirmado], Codigo: EstadoPostAjusteConfirmado}
	escrita, err := escritor.ajustar(ctx, actual, plan, ahora, requeridos, estadoNuevo, motivo)
	if err != nil {
		escritor.revertir(ctx)
		return models.OfertaDetalle{}, err
	}

	versiones := make([]models.VersionResumen, 0, len(actual.versiones)+1)
	for i, v := range actual.versiones {
		versiones = append(versiones, models.VersionResumen{Id: v.Id, Numero: i + 1, FechaEnvio: v.FechaEnvio})
	}
	versiones = append(versiones, models.VersionResumen{
		Id: escrita.version.Id, Numero: escrita.version.Numero, FechaEnvio: escrita.version.FechaEnvio, Vigente: true,
	})
	return detalleOfertaEscrita(solicitudID, p, actual.ofertaID, escrita, versiones, itemsSolicitud), nil
}

// participacion es el proveedor de la sesión en la solicitud: quién es, la
// solicitud y su invitación.
type participacion struct {
	solicitudID  int
	usuarioID    int
	cabecera     cabeceraOfertaCRUD
	proveedorID  int
	invitacionID int
}

// participacionProveedor valida la sesión, el rol de proveedor, la solicitud
// y la invitación del proveedor de la sesión: 401, 403, 404 y 403.
func (s *OfertaService) participacionProveedor(ctx context.Context, solicitudID int) (participacion, error) {
	sesion, err := s.sesion.Resolver(ctx)
	if err != nil {
		return participacion{}, err
	}
	if !rolEnGrupos(s.config.Roles, sesion.Roles, gruposRegistroOferta) {
		return participacion{}, errorSolicitud(http.StatusForbidden, msgRolNoAutorizado, nil)
	}
	cabecera, err := consultarCabeceraOferta(ctx, solicitudID)
	if err != nil {
		return participacion{}, err
	}
	proveedorID, err := consultarProveedorPorTercero(ctx, sesion.TerceroId)
	if err != nil {
		return participacion{}, err
	}
	invitacion, err := consultarInvitacionProveedor(ctx, solicitudID, proveedorID)
	if err != nil {
		var se *SolicitudError
		if errors.As(err, &se) && se.StatusCode == http.StatusNotFound {
			return participacion{}, errorSolicitud(http.StatusForbidden, msgRegistroNoInvitado, nil)
		}
		return participacion{}, err
	}
	return participacion{
		solicitudID: solicitudID, usuarioID: sesion.TerceroId, cabecera: cabecera,
		proveedorID: proveedorID, invitacionID: invitacion.Id,
	}, nil
}

// detalleOfertaEscrita arma la respuesta con lo que quedó escrito.
func detalleOfertaEscrita(solicitudID int, p participacion, ofertaID int, escrita ajusteEscrito,
	versiones []models.VersionResumen, itemsSolicitud map[int]itemSolicitudCRUD) models.OfertaDetalle {
	items, totales, _ := armarItems(escrita.items, itemsSolicitud, escrita.version.Id)
	return models.OfertaDetalle{
		Id:           ofertaID,
		SolicitudId:  solicitudID,
		ProveedorId:  p.proveedorID,
		InvitacionId: p.invitacionID,
		Version:      escrita.version,
		Versiones:    versiones,
		Items:        items,
		Totales:      totales,
		Documentos:   escrita.documentos,
	}
}

// corregirBorrador reemplaza los datos de la oferta que todavía no se envió
// (APLICANDO_POST) en la misma versión: no deja historial porque el
// solicitante nunca la vio.
func (s *OfertaService) corregirBorrador(ctx context.Context, p participacion, actual ofertaActual,
	entrada models.OfertaRegistro, vencimiento, ahora time.Time, estado models.EstadoOferta) (models.OfertaDetalle, error) {
	if err := s.verificarRecepcionAbierta(ctx, p.solicitudID, p.cabecera, ahora); err != nil {
		return models.OfertaDetalle{}, err
	}
	itemsSolicitud, err := consultarItemsSolicitud(ctx, p.solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	requeridos, err := consultarRequeridos(ctx, p.solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	documentos, err := consultarDocumentosOferta(ctx, actual.ofertaID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	plan, err := planearActualizacion(entrada, vencimiento, actual, itemsSolicitud, requeridos, documentos)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	restauracion, err := cuerpoVersionGuardada(actual.vigente, actual.vigente.EstadoId, "", p.usuarioID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}

	escritor := &escritorOferta{usuarioID: p.usuarioID, mensaje: msgActualizarOferta}
	escrita, err := escritor.corregir(ctx, actual, plan, ahora, requeridos, estado, restauracion)
	if err != nil {
		escritor.revertir(ctx)
		return models.OfertaDetalle{}, err
	}
	versiones := make([]models.VersionResumen, 0, len(actual.versiones))
	for i, v := range actual.versiones {
		r := models.VersionResumen{Id: v.Id, Numero: i + 1, FechaEnvio: v.FechaEnvio}
		if v.Id == actual.vigente.Id {
			r.FechaEnvio, r.Vigente = escrita.version.FechaEnvio, true
		}
		versiones = append(versiones, r)
	}
	return detalleOfertaEscrita(p.solicitudID, p, actual.ofertaID, escrita, versiones, itemsSolicitud), nil
}

// CambiarEstado ejecuta una acción del proveedor de la sesión sobre su
// oferta. Por ahora la única es ENVIAR: pasa la oferta de APLICANDO_POST a
// OFERTA_ENVIADA_POST, con la fecha de envío de ese momento, y la registra en
// el historial de estados de la oferta. Desde ahí el solicitante la ve.
//
// Orden de validación: id y acción (400), sesión (401), rol (403), solicitud
// (404), proveedor del usuario e invitación (403), oferta registrada (409),
// oferta en APLICANDO_POST (409), solicitud Enviada y antes del cierre (409),
// oferta completa: ítems vigentes en la solicitud, documentos obligatorios y
// validez (409).
func (s *OfertaService) CambiarEstado(ctx context.Context, solicitudID int, entrada models.CambioEstadoOfertaEntrada) (models.CambioEstadoOferta, error) {
	if solicitudID <= 0 {
		return models.CambioEstadoOferta{}, errorSolicitud(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	accion := strings.ToUpper(strings.TrimSpace(entrada.Accion))
	if accion != AccionEnviarOferta {
		return models.CambioEstadoOferta{}, errorSolicitud(http.StatusBadRequest, msgAccionOfertaInvalida, nil)
	}
	justificacion := strings.TrimSpace(entrada.Justificacion)
	if justificacion == "" {
		justificacion = motivoEnvioOferta
	}
	if err := s.verificarConfiguracion(); err != nil {
		return models.CambioEstadoOferta{}, err
	}
	ahora := s.ahora().In(zonaColombia)

	p, err := s.participacionProveedor(ctx, solicitudID)
	if err != nil {
		return models.CambioEstadoOferta{}, err
	}
	actual, err := consultarOfertaActual(ctx, p.invitacionID)
	if err != nil {
		return models.CambioEstadoOferta{}, err
	}
	estadosOferta, err := resolverEstadosPostulacion(ctx, s.parametros, s.config.TipoParametroEstadoPostulacion)
	if err != nil {
		return models.CambioEstadoOferta{}, err
	}
	anterior := models.EstadoOferta{Id: actual.vigente.EstadoId, Codigo: codigoEstadoOferta(estadosOferta, actual.vigente.EstadoId)}
	if anterior.Codigo != EstadoPostAplicando {
		return models.CambioEstadoOferta{}, errorSolicitud(http.StatusConflict, msgOfertaNoEnviable,
			fmt.Errorf("la versión %d de la oferta está en %q", actual.vigente.Id, anterior.Codigo))
	}
	if err := s.verificarRecepcionAbierta(ctx, solicitudID, p.cabecera, ahora); err != nil {
		return models.CambioEstadoOferta{}, err
	}

	itemsSolicitud, err := consultarItemsSolicitud(ctx, solicitudID)
	if err != nil {
		return models.CambioEstadoOferta{}, err
	}
	requeridos, err := consultarRequeridos(ctx, solicitudID)
	if err != nil {
		return models.CambioEstadoOferta{}, err
	}
	documentos, err := consultarDocumentosOferta(ctx, actual.ofertaID)
	if err != nil {
		return models.CambioEstadoOferta{}, err
	}
	if len(actual.items) == 0 {
		return models.CambioEstadoOferta{}, errorSolicitud(http.StatusConflict, msgEnvioSinItems, nil)
	}
	for _, it := range actual.items {
		if _, vigente := itemsSolicitud[it.DetSolicitudCotizacionId]; !vigente {
			return models.CambioEstadoOferta{}, errorSolicitud(http.StatusConflict, msgEnvioItemNoVigente,
				fmt.Errorf("el ítem %d de la solicitud ya no está vigente", it.DetSolicitudCotizacionId))
		}
	}
	if err := verificarObligatorios(documentos, nil, requeridos); err != nil {
		var se *SolicitudError
		if errors.As(err, &se) {
			return models.CambioEstadoOferta{}, errorSolicitud(http.StatusConflict, se.Message, se.Cause)
		}
		return models.CambioEstadoOferta{}, err
	}
	vencimiento, err := horaGuardadaCRUD(actual.vigente.FechaVencimiento)
	if err != nil {
		return models.CambioEstadoOferta{}, errorSolicitud(http.StatusBadGateway, msgEnviarOferta,
			fmt.Errorf("FechaVencimiento de la versión %d: %w", actual.vigente.Id, err))
	}
	if vencimiento.Before(time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 0, 0, 0, 0, zonaColombia)) {
		return models.CambioEstadoOferta{}, errorSolicitud(http.StatusConflict, msgValidezOfertaVencida, nil)
	}

	nuevo := models.EstadoOferta{Id: estadosOferta[EstadoPostOfertaEnviada], Codigo: EstadoPostOfertaEnviada}
	fechaEnvio := ahora.Format(time.RFC3339)
	cuerpo, err := cuerpoVersionGuardada(actual.vigente, nuevo.Id, fechaEnvio, p.usuarioID)
	if err != nil {
		return models.CambioEstadoOferta{}, err
	}
	restauracion, err := cuerpoVersionGuardada(actual.vigente, anterior.Id, "", p.usuarioID)
	if err != nil {
		return models.CambioEstadoOferta{}, err
	}
	escritor := &escritorOferta{usuarioID: p.usuarioID, mensaje: msgEnviarOferta}
	err = escritor.modificar(ctx, endpointVersionOferta, actual.vigente.Id, cuerpo, restauracion, msgEnviarOferta)
	if err == nil {
		err = escritor.registrarEstado(ctx, actual.vigente.Id, nuevo.Id, justificacion)
	}
	if err != nil {
		escritor.revertir(ctx)
		return models.CambioEstadoOferta{}, err
	}
	return models.CambioEstadoOferta{
		SolicitudId:          solicitudID,
		OfertaId:             actual.ofertaID,
		VersionId:            actual.vigente.Id,
		Accion:               accion,
		EstadoAnterior:       anterior,
		EstadoNuevo:          nuevo,
		ResponsableTerceroId: p.usuarioID,
		Justificacion:        justificacion,
		FechaEnvio:           fechaEnvio,
	}, nil
}

// cuerpoVersionGuardada arma el PUT de la versión con sus datos actuales, el
// estado indicado y, si fechaEnvio no está vacía, esa fecha de envío. Las
// fechas guardadas se reenvían con la hora guardada (ver horaGuardadaCRUD).
func cuerpoVersionGuardada(v versionOfertaCRUD, estadoID int, fechaEnvio string, usuarioID int) (map[string]any, error) {
	if fechaEnvio == "" {
		envio, err := horaGuardadaCRUD(v.FechaEnvio)
		if err != nil {
			return nil, errorSolicitud(http.StatusBadGateway, msgActualizarOferta,
				fmt.Errorf("FechaEnvio de la versión %d: %w", v.Id, err))
		}
		fechaEnvio = envio.Format(time.RFC3339)
	}
	vencimiento, err := horaGuardadaCRUD(v.FechaVencimiento)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgActualizarOferta,
			fmt.Errorf("FechaVencimiento de la versión %d: %w", v.Id, err))
	}
	return map[string]any{
		"EstadoId":              estadoID,
		"FechaEnvio":            fechaEnvio,
		"FechaVencimiento":      vencimiento.Format(time.RFC3339),
		"Descripcion":           v.Descripcion,
		"InformacionEntrega":    v.InformacionEntrega,
		"Descuentos":            v.Descuentos,
		"Observaciones":         v.Observaciones,
		"SoporteCotizacion":     v.SoporteCotizacion,
		"RegistroActual":        v.RegistroActual,
		"UsuarioModificacionId": usuarioID,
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
	enlaces := map[int]int{}
	for _, r := range relaciones {
		if r.Activo && r.MaestroId != nil && r.MaestroId.Id == vigente.Id && r.DetalleId != nil && r.DetalleId.Activo {
			items = append(items, *r.DetalleId)
			enlaces[r.DetalleId.Id] = r.Id
		}
	}
	return ofertaActual{ofertaID: ofertaID, versiones: versiones, vigente: vigente, items: items, relaciones: enlaces}, nil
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

// ajustar escribe la nueva versión, en el estado indicado, y la registra en
// el historial de estados. Primero crea lo nuevo y al final retira la versión
// anterior, para que la oferta nunca quede sin versión vigente.
func (e *escritorOferta) ajustar(ctx context.Context, actual ofertaActual, plan planAjuste, ahora time.Time,
	requeridos map[int]requeridoCRUD, estado models.EstadoOferta, motivo string) (ajusteEscrito, error) {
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
		"EstadoId":           estado.Id,
		"UsuarioCreacionId":  e.usuarioID,
	})
	if err != nil {
		return ajusteEscrito{}, err
	}
	if err := e.registrarEstado(ctx, versionID, estado.Id, motivo); err != nil {
		return ajusteEscrito{}, err
	}

	items := make([]itemOfertaCRUD, 0, len(plan.itemsReusados)+len(plan.itemsNuevos))
	for _, it := range plan.itemsReusados {
		if err := e.enlazarItem(ctx, versionID, it.Id); err != nil {
			return ajusteEscrito{}, err
		}
		items = append(items, it)
	}
	nuevos, documentos, err := e.escribirNuevos(ctx, actual.ofertaID, versionID, plan, fechaEnvio, requeridos)
	if err != nil {
		return ajusteEscrito{}, err
	}
	items = append(items, nuevos...)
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
			EstadoId:           estado.Id,
			EstadoCodigo:       estado.Codigo,
		},
		items:      items,
		documentos: documentos,
	}, nil
}

// corregir reemplaza los datos del borrador en la misma versión: crea los
// ítems nuevos o cambiados, quita (borrado lógico) los retirados con su
// relación con la versión y al final actualiza la versión.
func (e *escritorOferta) corregir(ctx context.Context, actual ofertaActual, plan planAjuste, ahora time.Time,
	requeridos map[int]requeridoCRUD, estado models.EstadoOferta, restauracion map[string]any) (ajusteEscrito, error) {
	versionID := actual.vigente.Id
	fechaEnvio := ahora.Format(time.RFC3339)
	fechaVencimiento := plan.vencimiento.Format(time.RFC3339)

	items := append([]itemOfertaCRUD(nil), plan.itemsReusados...)
	nuevos, documentos, err := e.escribirNuevos(ctx, actual.ofertaID, versionID, plan, fechaEnvio, requeridos)
	if err != nil {
		return ajusteEscrito{}, err
	}
	items = append(items, nuevos...)
	for _, it := range plan.itemsRetirados {
		if relacionID := actual.relaciones[it.Id]; relacionID > 0 {
			if err := e.modificar(ctx, endpointItemsVersionOferta, relacionID, nil,
				map[string]any{"Activo": true, "UsuarioModificacionId": e.usuarioID}, msgActualizarOferta); err != nil {
				return ajusteEscrito{}, err
			}
		}
		restaurar := cuerpoItemOferta(it, true, e.usuarioID)
		restaurar["Activo"] = true
		if err := e.modificar(ctx, endpointItemOferta, it.Id, nil, restaurar, msgActualizarOferta); err != nil {
			return ajusteEscrito{}, err
		}
	}
	if err := e.modificar(ctx, endpointVersionOferta, versionID, map[string]any{
		"EstadoId":              estado.Id,
		"FechaEnvio":            fechaEnvio,
		"FechaVencimiento":      fechaVencimiento,
		"Descripcion":           plan.descripcion,
		"InformacionEntrega":    plan.informacionEntrega,
		"Descuentos":            plan.descuentos,
		"Observaciones":         plan.observaciones,
		"SoporteCotizacion":     plan.soporte,
		"RegistroActual":        true,
		"UsuarioModificacionId": e.usuarioID,
	}, restauracion, msgActualizarOferta); err != nil {
		return ajusteEscrito{}, err
	}

	numero := len(actual.versiones)
	for i, v := range actual.versiones {
		if v.Id == versionID {
			numero = i + 1
		}
	}
	var anterior *int
	if actual.vigente.AnteriorId != nil && actual.vigente.AnteriorId.Id > 0 {
		id := actual.vigente.AnteriorId.Id
		anterior = &id
	}
	return ajusteEscrito{
		version: models.VersionOferta{
			Id:                 versionID,
			Numero:             numero,
			Vigente:            true,
			AnteriorId:         anterior,
			FechaEnvio:         fechaEnvio,
			FechaVencimiento:   fechaVencimiento,
			Descripcion:        plan.descripcion,
			InformacionEntrega: plan.informacionEntrega,
			Descuentos:         plan.descuentos,
			Observaciones:      plan.observaciones,
			SoporteCotizacion:  plan.soporte,
			EstadoId:           estado.Id,
			EstadoCodigo:       estado.Codigo,
		},
		items:      items,
		documentos: documentos,
	}, nil
}

// enlazarItem relaciona un ítem de la oferta con la versión.
func (e *escritorOferta) enlazarItem(ctx context.Context, versionID, itemID int) error {
	_, err := e.crear(ctx, endpointItemsVersionOferta, map[string]any{
		"MaestroId":         map[string]any{"Id": versionID},
		"DetalleId":         map[string]any{"Id": itemID},
		"UsuarioCreacionId": e.usuarioID,
	})
	return err
}

// escribirNuevos crea los ítems nuevos del plan, enlazados a la versión, y
// los documentos nuevos, y borra (borrado lógico) los documentos retirados.
// Devuelve los ítems creados y los documentos que quedan.
func (e *escritorOferta) escribirNuevos(ctx context.Context, ofertaID, versionID int, plan planAjuste,
	fechaEnvio string, requeridos map[int]requeridoCRUD) ([]itemOfertaCRUD, []models.DocumentoOferta, error) {
	items := make([]itemOfertaCRUD, 0, len(plan.itemsNuevos))
	for _, it := range plan.itemsNuevos {
		det := *it.DetSolicitudCotizacionId
		ficha := strings.TrimSpace(*it.FichaTecnica)
		itemID, err := e.crear(ctx, endpointItemOferta, map[string]any{
			"DetCotizacionId":          det,
			"MstCotizacionId":          map[string]any{"Id": ofertaID},
			"DetSolicitudCotizacionId": det,
			"ValorUnitario":            *it.ValorUnitario,
			"Iva":                      *it.Iva,
			"FichaTecnica":             ficha,
			"RegistroActual":           true,
			"UsuarioCreacionId":        e.usuarioID,
		})
		if err != nil {
			return nil, nil, err
		}
		if err := e.enlazarItem(ctx, versionID, itemID); err != nil {
			return nil, nil, err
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
		nombre := nombreDocumentoOferta(d)
		cuerpoDocumento := map[string]any{
			"TipoDocumentoId":   requerido.TipoDocumentoId,
			"Enlace":            enlace,
			"UsuarioCreacionId": e.usuarioID,
		}
		if nombre != nil {
			cuerpoDocumento["Nombre"] = *nombre
		}
		documentoID, err := e.crear(ctx, endpointRecursoDocumento, cuerpoDocumento)
		if err != nil {
			return nil, nil, err
		}
		relacionID, err := e.crear(ctx, endpointDocumentoOferta, map[string]any{
			"DocumentoRequeridoId": map[string]any{"Id": requerido.Id},
			"CotizacionId":         map[string]any{"Id": ofertaID},
			"DocumentoId":          map[string]any{"Id": documentoID},
			"UsuarioCreacionId":    e.usuarioID,
		})
		if err != nil {
			return nil, nil, err
		}
		documentos = append(documentos, models.DocumentoOferta{
			Id:                   relacionID,
			DocumentoRequeridoId: requerido.Id,
			Descripcion:          requerido.Descripcion,
			Obligatorio:          requerido.Obligatorio,
			DocumentoId:          documentoID,
			TipoDocumentoId:      requerido.TipoDocumentoId,
			Nombre:               nombre,
			Enlace:               enlace,
			FechaCreacion:        fechaEnvio,
		})
	}
	for _, d := range plan.documentosRetirados {
		if err := e.modificar(ctx, endpointDocumentoOferta, d.Id, nil,
			map[string]any{"Activo": true, "UsuarioModificacionId": e.usuarioID}, msgActualizarOferta); err != nil {
			return nil, nil, err
		}
	}
	ordenarDocumentosOferta(documentos)
	return items, documentos, nil
}

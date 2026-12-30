package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/beego/beego/v2/core/logs"

	"github.com/udistrital/cotizaciones_mid/models"
)

// Recursos que escribe el registro de la oferta. El resto (invitación,
// oferta, versión, relación de ítems y documentos de la oferta) está
// declarado en oferta.go.
const (
	endpointItemOferta       = "hist_det_cotizacion"
	endpointProveedorPersona = "proveedor"
)

// Mensajes públicos del registro de la oferta.
const (
	msgRegistroCuerpoInvalido     = "El cuerpo de la oferta no es válido"
	msgProveedorNoRegistrado      = "El usuario no está registrado como proveedor"
	msgProveedorDuplicado         = "El usuario tiene más de un registro de proveedor activo"
	msgConsultarProveedor         = "No fue posible consultar el proveedor del usuario"
	msgRegistroNoInvitado         = "El proveedor no está invitado a la solicitud"
	msgSolicitudNoRecibeOfertas   = "La solicitud no recibe ofertas en su estado actual"
	msgCierreVencido              = "La fecha de cierre de la solicitud ya pasó; no se reciben ofertas"
	msgOfertaYaRegistrada         = "El proveedor ya registró una oferta para esta solicitud; para cambiarla use la actualización"
	msgRegistrarOferta            = "No fue posible registrar la oferta"
	msgFechaVencimientoInvalida   = "FechaVencimiento es obligatoria, con formato AAAA-MM-DD, y no puede ser anterior a hoy"
	msgSoporteInvalido            = "SoporteCotizacion es obligatorio y debe ser un UUID"
	msgSinItems                   = "La oferta debe cotizar al menos un ítem"
	msgItemSinIdentificador       = "Cada ítem debe indicar DetSolicitudCotizacionId"
	msgItemRepetido               = "Un ítem de la solicitud está cotizado más de una vez"
	msgItemNoEsDeLaSolicitud      = "Un ítem cotizado no pertenece a la solicitud"
	msgItemValorInvalido          = "Cada ítem debe tener ValorUnitario mayor o igual a 0"
	msgItemIvaInvalido            = "Cada ítem debe tener Iva entre 0 y 1"
	msgItemSinFichaTecnica        = "Cada ítem debe tener FichaTecnica"
	msgDocumentoSinRequerido      = "Cada documento debe indicar DocumentoRequeridoId y Enlace"
	msgDocumentoRepetido          = "Un documento requerido viene más de una vez"
	msgDocumentoNoEsDeLaSolicitud = "Un documento no responde a un documento requerido de la solicitud"
	msgDocumentoObligatorioFalta  = "Falta un documento obligatorio de la solicitud"
	msgConsultarRequeridos        = "No fue posible consultar los documentos requeridos de la solicitud"
)

// gruposRegistroOferta son los grupos de rol que pueden registrar una oferta.
var gruposRegistroOferta = []GrupoRol{GrupoProveedor}

// estadosRecepcionOfertas son los estados en los que la solicitud recibe
// ofertas.
var estadosRecepcionOfertas = []string{EstadoEnviada}

// endpointEstadoHistOferta es el historial de estados de la oferta (#124).
const endpointEstadoHistOferta = "hist_mst_cotizacion_estado_hist"

// Motivos que se registran en el historial de estados de la oferta.
const (
	motivoRegistroOferta = "Registro de la oferta"
	motivoEnvioOferta    = "Envío de la oferta"
	motivoAjusteOferta   = "Ajuste de la oferta después de una modificación de la solicitud"
	motivoReconfirmacion = "Reconfirmación de la oferta después de una modificación de la solicitud"
)

// patronUUID valida el formato de SoporteCotizacion (columna uuid).
var patronUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type proveedorPersonaCRUD struct {
	Id        int  `json:"Id"`
	TerceroId int  `json:"TerceroId"`
	Activo    bool `json:"Activo"`
}

type requeridoCRUD struct {
	Id                    int     `json:"Id"`
	SolicitudCotizacionId *idCRUD `json:"SolicitudCotizacionId"`
	TipoDocumentoId       int     `json:"TipoDocumentoId"`
	Descripcion           string  `json:"Descripcion"`
	Obligatorio           bool    `json:"Obligatorio"`
	Activo                bool    `json:"Activo"`
}

// registroCreado es un registro escrito en el CRUD, para revertirlo si un
// paso posterior falla. Si restaurar es nil el registro se creó y se revierte
// borrándolo; si no, se modificó y se revierte con un PUT de restaurar.
type registroCreado struct {
	endpoint  string
	id        int
	restaurar map[string]any
}

// Registrar crea la oferta del proveedor de la sesión en la solicitud: el
// maestro (mst_cotizacion), la primera versión (hist_mst_cotizacion), los
// ítems cotizados con su relación con la versión y las referencias a los
// documentos.
//
// Orden de validación: id y cuerpo (400), sesión (401), rol (403), solicitud
// (404), proveedor del usuario e invitación (403), estado y fecha de cierre
// (409), oferta previa (409), ítems y documentos contra la solicitud (400).
//
// El CRUD no tiene transacciones: si una escritura falla se borran, en orden
// inverso, los registros ya creados y se responde 502.
func (s *OfertaService) Registrar(ctx context.Context, solicitudID int, entrada models.OfertaRegistro) (models.OfertaDetalle, error) {
	if solicitudID <= 0 {
		return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgSolicitudIDInvalido, nil)
	}
	if err := s.verificarConfiguracion(); err != nil {
		return models.OfertaDetalle{}, err
	}
	ahora := s.ahora().In(zonaColombia)
	vencimiento, err := validarRegistroOferta(entrada, ahora)
	if err != nil {
		return models.OfertaDetalle{}, err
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
	if err := s.verificarRecepcionAbierta(ctx, solicitudID, cabecera, ahora); err != nil {
		return models.OfertaDetalle{}, err
	}
	if err := verificarSinOferta(ctx, invitacion.Id); err != nil {
		return models.OfertaDetalle{}, err
	}

	itemsSolicitud, err := consultarItemsSolicitud(ctx, solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	for _, it := range entrada.Items {
		if _, existe := itemsSolicitud[*it.DetSolicitudCotizacionId]; !existe {
			return models.OfertaDetalle{}, errorSolicitud(http.StatusBadRequest, msgItemNoEsDeLaSolicitud,
				fmt.Errorf("el ítem %d no está vigente en la solicitud %d", *it.DetSolicitudCotizacionId, solicitudID))
		}
	}
	requeridos, err := consultarRequeridos(ctx, solicitudID)
	if err != nil {
		return models.OfertaDetalle{}, err
	}
	if err := validarDocumentosContraRequeridos(entrada.Documentos, requeridos); err != nil {
		return models.OfertaDetalle{}, err
	}

	estadosOferta, err := resolverEstadosPostulacion(ctx, s.parametros, s.config.TipoParametroEstadoPostulacion)
	if err != nil {
		return models.OfertaDetalle{}, err
	}

	escritor := &escritorOferta{usuarioID: sesion.TerceroId}
	detalle, err := escritor.escribir(ctx, invitacion.Id, entrada, vencimiento, ahora, requeridos,
		models.EstadoOferta{Id: estadosOferta[EstadoPostAplicando], Codigo: EstadoPostAplicando})
	if err != nil {
		escritor.revertir(ctx)
		return models.OfertaDetalle{}, err
	}
	items, totales, _ := armarItems(detalle.items, itemsSolicitud, detalle.version.Id)
	return models.OfertaDetalle{
		Id:           detalle.ofertaID,
		SolicitudId:  solicitudID,
		ProveedorId:  proveedorID,
		InvitacionId: invitacion.Id,
		Version:      detalle.version,
		Versiones: []models.VersionResumen{{
			Id: detalle.version.Id, Numero: 1, FechaEnvio: detalle.version.FechaEnvio, Vigente: true,
		}},
		Items:      items,
		Totales:    totales,
		Documentos: detalle.documentos,
	}, nil
}

// validarRegistroOferta revisa el cuerpo sin consultar el CRUD y devuelve la
// fecha de vencimiento interpretada.
func validarRegistroOferta(entrada models.OfertaRegistro, ahora time.Time) (time.Time, error) {
	if entrada.FechaVencimiento == nil {
		return time.Time{}, errorSolicitud(http.StatusBadRequest, msgFechaVencimientoInvalida, nil)
	}
	vencimiento, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(*entrada.FechaVencimiento), zonaColombia)
	hoy := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 0, 0, 0, 0, zonaColombia)
	if err != nil || vencimiento.Before(hoy) {
		return time.Time{}, errorSolicitud(http.StatusBadRequest, msgFechaVencimientoInvalida, err)
	}
	if entrada.SoporteCotizacion == nil || !patronUUID.MatchString(strings.TrimSpace(*entrada.SoporteCotizacion)) {
		return time.Time{}, errorSolicitud(http.StatusBadRequest, msgSoporteInvalido, nil)
	}
	if len(entrada.Items) == 0 {
		return time.Time{}, errorSolicitud(http.StatusBadRequest, msgSinItems, nil)
	}
	vistos := map[int]bool{}
	for _, it := range entrada.Items {
		switch {
		case it.DetSolicitudCotizacionId == nil || *it.DetSolicitudCotizacionId <= 0:
			return time.Time{}, errorSolicitud(http.StatusBadRequest, msgItemSinIdentificador, nil)
		case vistos[*it.DetSolicitudCotizacionId]:
			return time.Time{}, errorSolicitud(http.StatusBadRequest, msgItemRepetido, nil)
		case it.ValorUnitario == nil || *it.ValorUnitario < 0 || math.IsNaN(*it.ValorUnitario) || math.IsInf(*it.ValorUnitario, 0):
			return time.Time{}, errorSolicitud(http.StatusBadRequest, msgItemValorInvalido, nil)
		case it.Iva == nil || *it.Iva < 0 || *it.Iva > 1 || math.IsNaN(*it.Iva):
			return time.Time{}, errorSolicitud(http.StatusBadRequest, msgItemIvaInvalido, nil)
		case it.FichaTecnica == nil || strings.TrimSpace(*it.FichaTecnica) == "":
			return time.Time{}, errorSolicitud(http.StatusBadRequest, msgItemSinFichaTecnica, nil)
		}
		vistos[*it.DetSolicitudCotizacionId] = true
	}
	requeridos := map[int]bool{}
	for _, d := range entrada.Documentos {
		if d.DocumentoRequeridoId == nil || *d.DocumentoRequeridoId <= 0 ||
			d.Enlace == nil || strings.TrimSpace(*d.Enlace) == "" {
			return time.Time{}, errorSolicitud(http.StatusBadRequest, msgDocumentoSinRequerido, nil)
		}
		if requeridos[*d.DocumentoRequeridoId] {
			return time.Time{}, errorSolicitud(http.StatusBadRequest, msgDocumentoRepetido, nil)
		}
		requeridos[*d.DocumentoRequeridoId] = true
	}
	return vencimiento, nil
}

// verificarRecepcionAbierta exige que la solicitud esté en un estado que
// recibe ofertas y que la fecha de cierre no haya pasado. Responde 409.
func (s *OfertaService) verificarRecepcionAbierta(ctx context.Context, solicitudID int, cabecera cabeceraOfertaCRUD, ahora time.Time) error {
	_, err := s.verificarEstadoYCierre(ctx, solicitudID, cabecera, ahora, estadosRecepcionOfertas, msgSolicitudNoRecibeOfertas)
	return err
}

// verificarEstadoYCierre exige que la solicitud esté en uno de los estados
// permitidos (si no, 409 con mensaje) y que la fecha de cierre no haya pasado
// (409). Devuelve los Ids de los estados por código.
func (s *OfertaService) verificarEstadoYCierre(ctx context.Context, solicitudID int, cabecera cabeceraOfertaCRUD,
	ahora time.Time, permitidos []string, mensaje string) (map[string]int, error) {
	estados, err := resolverEstadosSolicitud(ctx, s.parametros, s.config.TipoParametroEstadoSolicitud)
	if err != nil {
		return nil, err
	}
	codigo, _ := codigoDeEstado(estados, cabecera.EstadoId)
	if !slices.Contains(permitidos, codigo) {
		return nil, errorSolicitud(http.StatusConflict, mensaje,
			fmt.Errorf("la solicitud %d está en el estado %d (%q)", solicitudID, cabecera.EstadoId, codigo))
	}
	if cierreVencido(cabecera.FechaCierre, ahora) {
		return nil, errorSolicitud(http.StatusConflict, msgCierreVencido, nil)
	}
	return estados, nil
}

// consultarProveedorPorTercero busca en Gestión de Proveedores el proveedor
// activo del tercero de la sesión. Sin registro responde 403.
func consultarProveedorPorTercero(ctx context.Context, terceroID int) (int, error) {
	if terceroID <= 0 {
		return 0, errorSolicitud(http.StatusForbidden, msgProveedorNoRegistrado, nil)
	}
	var raw json.RawMessage
	ok, status, err := GetAllProveedores(ctx, endpointProveedorPersona, url.Values{
		"query":  {fmt.Sprintf("TerceroId:%d,Activo:true", terceroID)},
		"fields": {"Id,TerceroId,Activo"},
		"limit":  {"0"},
	}, &raw)
	if !ok {
		// El CRUD de proveedores responde 404 cuando el filtro no encuentra nada.
		if status == http.StatusNotFound {
			return 0, errorSolicitud(http.StatusForbidden, msgProveedorNoRegistrado, nil)
		}
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarProveedor, err)
	}
	lista, err := decodeAPIList[proveedorPersonaCRUD](raw)
	if err != nil {
		return 0, errorSolicitud(http.StatusBadGateway, msgConsultarProveedor, err)
	}
	ids := []int{}
	for _, p := range lista {
		// Defensa ante un filtro no aplicado por el CRUD.
		if p.Activo && p.Id > 0 && p.TerceroId == terceroID {
			ids = append(ids, p.Id)
		}
	}
	switch len(ids) {
	case 0:
		return 0, errorSolicitud(http.StatusForbidden, msgProveedorNoRegistrado, nil)
	case 1:
		return ids[0], nil
	default:
		return 0, errorSolicitud(http.StatusConflict, msgProveedorDuplicado,
			fmt.Errorf("el tercero %d tiene los proveedores activos %v", terceroID, ids))
	}
}

// verificarSinOferta responde 409 si la invitación ya tiene una oferta activa.
func verificarSinOferta(ctx context.Context, invitacionID int) error {
	ofertas, err := listarPorIds[ofertaCRUD](ctx, endpointOferta, "RelSolicitudCotizacionProveedorId.Id", []int{invitacionID}, "Activo:true")
	if err != nil {
		return err
	}
	for _, o := range ofertas {
		if o.Activo && o.RelSolicitudCotizacionProveedorId != nil && o.RelSolicitudCotizacionProveedorId.Id == invitacionID {
			return errorSolicitud(http.StatusConflict, msgOfertaYaRegistrada, nil)
		}
	}
	return nil
}

// consultarRequeridos devuelve los documentos requeridos activos de la
// solicitud, por id.
func consultarRequeridos(ctx context.Context, solicitudID int) (map[int]requeridoCRUD, error) {
	var raw json.RawMessage
	ok, status, err := GetAllCotizaciones(ctx, endpointDocumentoRequerido, url.Values{
		"query": {fmt.Sprintf("SolicitudCotizacionId.Id:%d,Activo:true", solicitudID)},
		"limit": {"0"},
	}, &raw)
	if !ok {
		if status == http.StatusNotFound {
			return map[int]requeridoCRUD{}, nil
		}
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarRequeridos, err)
	}
	lista, err := decodeAPIList[requeridoCRUD](raw)
	if err != nil {
		return nil, errorSolicitud(http.StatusBadGateway, msgConsultarRequeridos, err)
	}
	requeridos := map[int]requeridoCRUD{}
	for _, r := range lista {
		if r.Activo && r.Id > 0 && r.SolicitudCotizacionId != nil && r.SolicitudCotizacionId.Id == solicitudID {
			requeridos[r.Id] = r
		}
	}
	return requeridos, nil
}

// validarDocumentosContraRequeridos exige que cada documento responda a un
// requerido de la solicitud y que estén todos los obligatorios.
func validarDocumentosContraRequeridos(documentos []models.DocumentoOfertaRegistro, requeridos map[int]requeridoCRUD) error {
	enviados := map[int]bool{}
	for _, d := range documentos {
		if _, existe := requeridos[*d.DocumentoRequeridoId]; !existe {
			return errorSolicitud(http.StatusBadRequest, msgDocumentoNoEsDeLaSolicitud, nil)
		}
		enviados[*d.DocumentoRequeridoId] = true
	}
	for id, r := range requeridos {
		if r.Obligatorio && !enviados[id] {
			return errorSolicitud(http.StatusBadRequest, msgDocumentoObligatorioFalta,
				fmt.Errorf("falta el documento requerido %d", id))
		}
	}
	return nil
}

// ── Escritura ───────────────────────────────────────────────────────────────

// escritorOferta crea los registros de la oferta y recuerda cuáles creó para
// revertirlos.
type escritorOferta struct {
	usuarioID int
	creados   []registroCreado
	// mensaje es el mensaje público si una escritura falla (por defecto, el
	// del registro).
	mensaje string
}

func (e *escritorOferta) mensajeError() string {
	if e.mensaje != "" {
		return e.mensaje
	}
	return msgRegistrarOferta
}

type ofertaEscrita struct {
	ofertaID   int
	version    models.VersionOferta
	items      []itemOfertaCRUD
	documentos []models.DocumentoOferta
}

func (e *escritorOferta) escribir(ctx context.Context, invitacionID int, entrada models.OfertaRegistro,
	vencimiento, ahora time.Time, requeridos map[int]requeridoCRUD, estado models.EstadoOferta) (ofertaEscrita, error) {
	ofertaID, err := e.crear(ctx, endpointOferta, map[string]any{
		"RelSolicitudCotizacionProveedorId": map[string]any{"Id": invitacionID},
		"UsuarioCreacionId":                 e.usuarioID,
	})
	if err != nil {
		return ofertaEscrita{}, err
	}

	fechaEnvio := ahora.Format(time.RFC3339)
	fechaVencimiento := vencimiento.Format(time.RFC3339)
	soporte := strings.TrimSpace(*entrada.SoporteCotizacion)
	versionID, err := e.crear(ctx, endpointVersionOferta, map[string]any{
		"MstCotizacionId":    map[string]any{"Id": ofertaID},
		"FechaEnvio":         fechaEnvio,
		"FechaVencimiento":   fechaVencimiento,
		"Descripcion":        entrada.Descripcion,
		"InformacionEntrega": entrada.InformacionEntrega,
		"Descuentos":         entrada.Descuentos,
		"Observaciones":      entrada.Observaciones,
		"SoporteCotizacion":  soporte,
		"RegistroActual":     true,
		"EstadoId":           estado.Id,
		"UsuarioCreacionId":  e.usuarioID,
	})
	if err != nil {
		return ofertaEscrita{}, err
	}
	if err := e.registrarEstado(ctx, versionID, estado.Id, motivoRegistroOferta); err != nil {
		return ofertaEscrita{}, err
	}

	items := make([]itemOfertaCRUD, 0, len(entrada.Items))
	for _, it := range entrada.Items {
		det := *it.DetSolicitudCotizacionId
		ficha := strings.TrimSpace(*it.FichaTecnica)
		// DetCotizacionId identifica el ítem de la oferta entre versiones. Como
		// una oferta cotiza cada ítem de la solicitud una sola vez, toma el
		// mismo valor que DetSolicitudCotizacionId.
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
			return ofertaEscrita{}, err
		}
		if _, err := e.crear(ctx, endpointItemsVersionOferta, map[string]any{
			"MaestroId":         map[string]any{"Id": versionID},
			"DetalleId":         map[string]any{"Id": itemID},
			"UsuarioCreacionId": e.usuarioID,
		}); err != nil {
			return ofertaEscrita{}, err
		}
		valor := *it.ValorUnitario
		items = append(items, itemOfertaCRUD{
			Id: itemID, DetCotizacionId: det, DetSolicitudCotizacionId: det,
			ValorUnitario: &valor, Iva: *it.Iva, FichaTecnica: ficha, Activo: true,
		})
	}

	documentos := make([]models.DocumentoOferta, 0, len(entrada.Documentos))
	for _, d := range entrada.Documentos {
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
			return ofertaEscrita{}, err
		}
		relacionID, err := e.crear(ctx, endpointDocumentoOferta, map[string]any{
			"DocumentoRequeridoId": map[string]any{"Id": requerido.Id},
			"CotizacionId":         map[string]any{"Id": ofertaID},
			"DocumentoId":          map[string]any{"Id": documentoID},
			"UsuarioCreacionId":    e.usuarioID,
		})
		if err != nil {
			return ofertaEscrita{}, err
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

	return ofertaEscrita{
		ofertaID: ofertaID,
		version: models.VersionOferta{
			Id:                 versionID,
			Numero:             1,
			Vigente:            true,
			FechaEnvio:         fechaEnvio,
			FechaVencimiento:   fechaVencimiento,
			Descripcion:        entrada.Descripcion,
			InformacionEntrega: entrada.InformacionEntrega,
			Descuentos:         entrada.Descuentos,
			Observaciones:      entrada.Observaciones,
			SoporteCotizacion:  soporte,
			EstadoId:           estado.Id,
			EstadoCodigo:       estado.Codigo,
		},
		items:      items,
		documentos: documentos,
	}, nil
}

// nombreDocumentoOferta devuelve el nombre original del archivo, sin espacios a los
// lados, o nil si no viene.
func nombreDocumentoOferta(d models.DocumentoOfertaRegistro) *string {
	if d.Nombre == nil || strings.TrimSpace(*d.Nombre) == "" {
		return nil
	}
	nombre := strings.TrimSpace(*d.Nombre)
	return &nombre
}

// registrarEstado agrega al historial de estados de la oferta el estado de la
// versión.
func (e *escritorOferta) registrarEstado(ctx context.Context, versionID, estadoID int, motivo string) error {
	_, err := e.crear(ctx, endpointEstadoHistOferta, map[string]any{
		"HistMstCotizacionId":  map[string]any{"Id": versionID},
		"EstadoHistId":         estadoID,
		"ResponsableTerceroId": e.usuarioID,
		"Justificacion":        motivo,
		"UsuarioCreacionId":    e.usuarioID,
	})
	return err
}

// crear hace el POST al CRUD de cotizaciones y anota el registro creado.
func (e *escritorOferta) crear(ctx context.Context, endpoint string, cuerpo map[string]any) (int, error) {
	var respuesta respuestaConData
	ok, _, err := PostCotizaciones(ctx, endpoint, cuerpo, &respuesta)
	if !ok {
		return 0, errorSolicitud(http.StatusBadGateway, e.mensajeError(), fmt.Errorf("%s: %w", endpoint, err))
	}
	id, err := extraerId(respuesta.Data)
	if err != nil || id <= 0 {
		return 0, errorSolicitud(http.StatusBadGateway, e.mensajeError(),
			fmt.Errorf("%s: el CRUD respondió sin el Id del registro: %v", endpoint, err))
	}
	e.creados = append(e.creados, registroCreado{endpoint: endpoint, id: id})
	return id, nil
}

// modificar hace un PUT (o, sin cuerpo, el borrado lógico) de un registro
// existente y anota cómo restaurarlo.
func (e *escritorOferta) modificar(ctx context.Context, endpoint string, id int, cuerpo, restaurar map[string]any, mensaje string) error {
	var respuesta respuestaConData
	ruta := fmt.Sprintf("%s/%d", endpoint, id)
	var ok bool
	var err error
	if cuerpo == nil {
		ok, _, err = DeleteCotizaciones(ctx, ruta, &respuesta)
	} else {
		ok, _, err = PutCotizaciones(ctx, ruta, cuerpo, &respuesta)
	}
	if !ok {
		return errorSolicitud(http.StatusBadGateway, mensaje, fmt.Errorf("%s: %w", ruta, err))
	}
	e.creados = append(e.creados, registroCreado{endpoint: endpoint, id: id, restaurar: restaurar})
	return nil
}

// revertir deshace, en orden inverso, las escrituras hechas: borra (borrado
// lógico del CRUD) los registros creados y restaura los modificados. Si una
// reversa falla la registra en el log y sigue con las demás.
func (e *escritorOferta) revertir(ctx context.Context) {
	// La petición original pudo cancelarse: se revierte con un contexto propio.
	ctx = context.WithoutCancel(ctx)
	for i := len(e.creados) - 1; i >= 0; i-- {
		r := e.creados[i]
		var respuesta respuestaConData
		ruta := fmt.Sprintf("%s/%d", r.endpoint, r.id)
		var ok bool
		var err error
		if r.restaurar == nil {
			ok, _, err = DeleteCotizaciones(ctx, ruta, &respuesta)
		} else {
			ok, _, err = PutCotizaciones(ctx, ruta, r.restaurar, &respuesta)
		}
		if !ok {
			logs.Error("no se pudo revertir %s al fallar la escritura de la oferta: %v", ruta, err)
		}
	}
}

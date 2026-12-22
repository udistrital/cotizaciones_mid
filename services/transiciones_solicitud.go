package services

import "strings"

// Estados de la solicitud según la máquina de estados aprobada (versión del
// 16/12/2026). Los códigos son los de Parámetros (tipo EST_SOL_COT), según la
// propuesta de cargue: terminan en _COT y tienen como máximo 20 caracteres.
//
// IMPORTANTE: el listado y el cambio de estado resuelven en Parámetros TODOS
// los códigos que aparecen en la tabla de transiciones. Si alguno no existe,
// ambos responden 500 (configuración incompleta).
const (
	EstadoBorrador                  = "BORRADOR_COT"
	EstadoEnviada                   = "ENVIADA_PROV_COT"
	EstadoModificandoSolicitud      = "MODIFICANDO_SOL_COT"
	EstadoEnRevisionOrdenador       = "EN_REVISION_ORD_COT"
	EstadoModificacionRechazada     = "MODIF_RECHAZADA_COT"
	EstadoEnviadaModificada         = "ENVIADA_PROV_MOD_COT"
	EstadoEnEvaluacion              = "EN_EVALUACION_COT"
	EstadoAprobacionOrdenador       = "APROBACION_ORD_COT"
	EstadoAdjudicada                = "ADJUDICADA_COT"
	EstadoObservacionesAdjudicacion = "OBS_ADJUDICACION_COT"
	EstadoAdjudicacionConfirmada    = "ADJUDICADA_CONF_COT"
	EstadoDesierta                  = "DESIERTA_COT"
	EstadoCancelada                 = "CANCELADA_COT"
)

// Acciones que ejecuta una persona desde el MF.
const (
	AccionEnviar                = "ENVIAR"
	AccionCancelar              = "CANCELAR"
	AccionSolicitarModificacion = "SOLICITAR_MODIFICACION"
	AccionEnviarRevision        = "ENVIAR_A_REVISION"
	AccionAprobarModificacion   = "APROBAR_MODIFICACION"
	AccionRechazarModificacion  = "RECHAZAR_MODIFICACION"
	AccionEnviarSugerencia      = "ENVIAR_SUGERENCIA"
	AccionAdjudicar             = "ADJUDICAR"
	AccionRatificarAdjudicacion = "RATIFICAR_ADJUDICACION"
	AccionRevertirAdjudicacion  = "REVERTIR_ADJUDICACION"
)

// Acciones que ejecuta el sistema o la funcionalidad dueña del evento. El
// endpoint de cambio de estado las rechaza (409).
const (
	AccionCerrarRecepcion        = "CERRAR_RECEPCION"
	AccionDeclararDesierta       = "DECLARAR_DESIERTA"
	AccionRestablecerVersion     = "RESTABLECER_VERSION"
	AccionRegistrarObservaciones = "REGISTRAR_OBSERVACIONES"
	AccionConfirmarAdjudicacion  = "CONFIRMAR_ADJUDICACION"
)

// GrupoRol agrupa los roles que pueden ejecutar una transición. Los literales
// de cada grupo se configuran (EstadoSolicitudConfig) para no depender de cómo
// los entregue el proveedor de identidad.
type GrupoRol string

const (
	// GrupoSolicitante son quienes crean y gestionan la solicitud: jefe de
	// dependencia y ordenador del gasto.
	GrupoSolicitante GrupoRol = "SOLICITANTE"
	// GrupoOrdenador es el ordenador del gasto: aprueba o rechaza las
	// modificaciones, adjudica y responde observaciones.
	GrupoOrdenador GrupoRol = "ORDENADOR"
	// GrupoProveedor es el proveedor invitado: registra y actualiza su oferta.
	// No ejecuta transiciones de la solicitud.
	GrupoProveedor GrupoRol = "PROVEEDOR"
)

// Transicion es una fila de la tabla: desde qué estados se puede ejecutar la
// acción, a qué estado lleva, qué grupos de roles pueden hacerlo y si exige
// motivo.
type Transicion struct {
	Origenes          []string
	Accion            string
	Destino           string
	Grupos            []GrupoRol
	MotivoObligatorio bool
	// MotivoPorDefecto se registra en el historial cuando la transición no
	// exige motivo y el MF no envía uno (el historial no admite texto vacío).
	MotivoPorDefecto string
	// Sistema indica que la transición no la pide una persona desde el MF:
	// la ejecuta el sistema (vencimiento de plazos) o la funcionalidad dueña
	// del evento. El endpoint de cambio de estado la rechaza.
	Sistema bool
}

// transicionesSolicitud es la tabla completa de la máquina de estados.
//
// Alcance de #111: cada transición solo cambia el estado de la versión vigente
// y deja el historial. Lo que algunas deben hacer además queda en su propio
// issue, que reutilizará esta tabla y llamará al cambio de estado:
//   - SOLICITAR_MODIFICACION / APROBAR_MODIFICACION: crear y consolidar la
//     versión con los cambios; pasar las ofertas a PENDIENTE_AJUSTE.
//   - RECHAZAR_MODIFICACION + RESTABLECER_VERSION: descartar el borrador de
//     cambio y volver a la versión vigente anterior.
//   - ENVIAR_SUGERENCIA / ADJUDICAR: guardar el oferente sugerido o
//     adjudicado. Cuando exista, hay que exigirlo antes del cambio de estado.
//   - REGISTRAR_OBSERVACIONES: la radica un oferente.
//   - CERRAR_RECEPCION / CONFIRMAR_ADJUDICACION: vencimiento de plazos (los
//     días hábiles de observaciones aún no están definidos).
//   - DECLARAR_DESIERTA: la ejecuta un job, no un rol (acordado en reunión).
//     Según el diagrama sale de Aprobación del Ordenador cuando no se cumplen
//     las condiciones; el criterio exacto del job está por definir.
var transicionesSolicitud = []Transicion{
	// Borrador
	{
		Origenes:         []string{EstadoBorrador},
		Accion:           AccionEnviar,
		Destino:          EstadoEnviada,
		Grupos:           []GrupoRol{GrupoSolicitante},
		MotivoPorDefecto: "Envío de la solicitud a proveedores",
	},
	{
		Origenes:          []string{EstadoBorrador},
		Accion:            AccionCancelar,
		Destino:           EstadoCancelada,
		Grupos:            []GrupoRol{GrupoSolicitante},
		MotivoObligatorio: true,
	},
	// Modificación de la solicitud publicada
	{
		Origenes:          []string{EstadoEnviada, EstadoEnviadaModificada},
		Accion:            AccionSolicitarModificacion,
		Destino:           EstadoModificandoSolicitud,
		Grupos:            []GrupoRol{GrupoSolicitante},
		MotivoObligatorio: true,
	},
	{
		Origenes:         []string{EstadoModificandoSolicitud},
		Accion:           AccionEnviarRevision,
		Destino:          EstadoEnRevisionOrdenador,
		Grupos:           []GrupoRol{GrupoSolicitante},
		MotivoPorDefecto: "Envío de la modificación a revisión del ordenador del gasto",
	},
	{
		Origenes:         []string{EstadoEnRevisionOrdenador},
		Accion:           AccionAprobarModificacion,
		Destino:          EstadoEnviadaModificada,
		Grupos:           []GrupoRol{GrupoOrdenador},
		MotivoPorDefecto: "Modificación aprobada por el ordenador del gasto",
	},
	{
		Origenes:          []string{EstadoEnRevisionOrdenador},
		Accion:            AccionRechazarModificacion,
		Destino:           EstadoModificacionRechazada,
		Grupos:            []GrupoRol{GrupoOrdenador},
		MotivoObligatorio: true,
	},
	{
		Origenes:         []string{EstadoModificacionRechazada},
		Accion:           AccionRestablecerVersion,
		Destino:          EstadoEnviada,
		MotivoPorDefecto: "Se restablece la versión vigente anterior",
		Sistema:          true,
	},
	// Cierre de la recepción de ofertas
	{
		Origenes:         []string{EstadoEnviada, EstadoEnviadaModificada},
		Accion:           AccionCerrarRecepcion,
		Destino:          EstadoEnEvaluacion,
		MotivoPorDefecto: "Vence el plazo de recepción de ofertas",
		Sistema:          true,
	},
	// Evaluación y decisión
	{
		Origenes:         []string{EstadoEnEvaluacion},
		Accion:           AccionEnviarSugerencia,
		Destino:          EstadoAprobacionOrdenador,
		Grupos:           []GrupoRol{GrupoSolicitante},
		MotivoPorDefecto: "Envío de la sugerencia al ordenador del gasto",
	},
	{
		Origenes:         []string{EstadoAprobacionOrdenador},
		Accion:           AccionDeclararDesierta,
		Destino:          EstadoDesierta,
		MotivoPorDefecto: "La solicitud no cumple las condiciones para adjudicarse",
		Sistema:          true,
	},
	{
		Origenes:          []string{EstadoAprobacionOrdenador},
		Accion:            AccionAdjudicar,
		Destino:           EstadoAdjudicada,
		Grupos:            []GrupoRol{GrupoOrdenador},
		MotivoObligatorio: true,
	},
	// Observaciones a la adjudicación
	{
		Origenes:         []string{EstadoAdjudicada},
		Accion:           AccionRegistrarObservaciones,
		Destino:          EstadoObservacionesAdjudicacion,
		MotivoPorDefecto: "Se radican observaciones a la adjudicación",
		Sistema:          true,
	},
	{
		Origenes:         []string{EstadoAdjudicada},
		Accion:           AccionConfirmarAdjudicacion,
		Destino:          EstadoAdjudicacionConfirmada,
		MotivoPorDefecto: "Vence el plazo de observaciones sin observaciones",
		Sistema:          true,
	},
	{
		Origenes:          []string{EstadoObservacionesAdjudicacion},
		Accion:            AccionRatificarAdjudicacion,
		Destino:           EstadoAdjudicacionConfirmada,
		Grupos:            []GrupoRol{GrupoOrdenador},
		MotivoObligatorio: true,
	},
	{
		Origenes:          []string{EstadoObservacionesAdjudicacion},
		Accion:            AccionRevertirAdjudicacion,
		Destino:           EstadoEnEvaluacion,
		Grupos:            []GrupoRol{GrupoOrdenador},
		MotivoObligatorio: true,
	},
}

// normalizarAccion deja la acción en mayúsculas y sin espacios alrededor.
func normalizarAccion(accion string) string {
	return strings.ToUpper(strings.TrimSpace(accion))
}

// accionConocida indica si la acción existe en la tabla, sin importar el
// estado de origen.
func accionConocida(accion string) bool {
	for _, t := range transicionesSolicitud {
		if t.Accion == accion {
			return true
		}
	}
	return false
}

// buscarTransicion devuelve la transición de la acción desde el estado dado.
func buscarTransicion(origen, accion string) (Transicion, bool) {
	for _, t := range transicionesSolicitud {
		if t.Accion != accion {
			continue
		}
		for _, o := range t.Origenes {
			if o == origen {
				return t, true
			}
		}
	}
	return Transicion{}, false
}

// codigosEstadoSolicitud lista, sin repetir, todos los estados que aparecen en
// la tabla (orígenes y destinos).
func codigosEstadoSolicitud() []string {
	vistos := map[string]bool{}
	var codigos []string
	agregar := func(c string) {
		if !vistos[c] {
			vistos[c] = true
			codigos = append(codigos, c)
		}
	}
	for _, t := range transicionesSolicitud {
		for _, o := range t.Origenes {
			agregar(o)
		}
		agregar(t.Destino)
	}
	return codigos
}

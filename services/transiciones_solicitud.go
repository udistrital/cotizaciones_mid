package services

import "strings"

// Estados de la solicitud: solo los que existen a la vez en la documentación
// (agora_documentacion#34, sección 1) y en Parámetros (tipo EST_SOL_COT).
//
//	#34                                        Parámetros
//	Borrador                                →  BORRADOR
//	Enviada a Proveedores                   →  PUBLICADA (mismo significado, otro nombre)
//	En Evaluación de Ofertas                →  EN_EVALUACION
//	Desierta                                →  DESIERTA
//	Cancelada                               →  CANCELADA
//
// PENDIENTES: estados de #34 que aún no existen en Parámetros. Cuando se
// creen, se agregan aquí y en la tabla de transiciones:
//
//	En Aprobación                           →  (sin código; se propone EN_APROBACION)
//	Enviada a Proveedores con Modificaciones →  (sin código; se propone ENVIADA_MODIFICACIONES)
//	Adjudicada                              →  (sin código; se propone ADJUDICADA)
//
// NO SE USAN: códigos de Parámetros que no están en #34 (ABIERTA, CERRADA,
// SELECCIONADA, VALIDADA). Una solicitud en uno de ellos no admite acciones y
// el listado la devuelve sin código de estado.
const (
	EstadoBorrador     = "BORRADOR"
	EstadoEnviada      = "PUBLICADA"
	EstadoEnEvaluacion = "EN_EVALUACION"
	EstadoDesierta     = "DESIERTA"
	EstadoCancelada    = "CANCELADA"
)

// Acciones que el MF puede solicitar sobre una solicitud.
const (
	AccionEnviar           = "ENVIAR"
	AccionDeclararDesierta = "DECLARAR_DESIERTA"
	AccionCancelar         = "CANCELAR"
)

// GrupoRol agrupa los roles que pueden ejecutar una transición. Los literales
// de cada grupo se configuran (EstadoSolicitudConfig) para no depender de cómo
// los entregue el proveedor de identidad.
type GrupoRol string

const (
	// GrupoSolicitante son quienes crean y gestionan la solicitud: jefe de
	// dependencia y ordenador del gasto.
	GrupoSolicitante GrupoRol = "SOLICITANTE"
	// GrupoOrdenador es el ordenador del gasto. Lo usará la transición
	// ADJUDICAR (pendiente: falta el estado Adjudicada en Parámetros).
	GrupoOrdenador GrupoRol = "ORDENADOR"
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
}

// transicionesSolicitud es la tabla de transiciones que ejecuta una persona,
// según #34 (sección 20), limitada a los estados que existen en Parámetros.
//
// PENDIENTES (faltan estados en Parámetros):
//   - ADJUDICAR: En Evaluación → Adjudicada. Solo el Ordenador del Gasto
//     (Fase 4: el JD u OG propone la oferta y el OG aprueba; si no la
//     aprueba, la solicitud sigue En Evaluación, sin cambio de estado).
//   - CANCELAR también desde En Aprobación y Enviada con Modificaciones.
//
// FUERA DE ALCANCE de #111:
//   - Modificaciones: Enviada / Enviada con Modificaciones → En Aprobación →
//     Enviada con Modificaciones o estado anterior. Crean una versión nueva.
//   - Ampliación de plazo: En Evaluación → Enviada con Modificaciones.
//   - Cierre por fecha (Enviada → En Evaluación): lo hace el sistema, no una
//     persona.
var transicionesSolicitud = []Transicion{
	{
		Origenes:         []string{EstadoBorrador},
		Accion:           AccionEnviar,
		Destino:          EstadoEnviada,
		Grupos:           []GrupoRol{GrupoSolicitante},
		MotivoPorDefecto: "Envío de la solicitud a proveedores",
	},
	{
		Origenes:          []string{EstadoEnEvaluacion},
		Accion:            AccionDeclararDesierta,
		Destino:           EstadoDesierta,
		Grupos:            []GrupoRol{GrupoSolicitante},
		MotivoObligatorio: true,
	},
	{
		Origenes:          []string{EstadoBorrador, EstadoEnviada, EstadoEnEvaluacion},
		Accion:            AccionCancelar,
		Destino:           EstadoCancelada,
		Grupos:            []GrupoRol{GrupoSolicitante},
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

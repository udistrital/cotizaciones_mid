package services

import "context"

// Estados de la postulación del oferente (catálogo EST_POST_COT, #122). Se
// buscan por código en Parámetros: el Id cambia entre ambientes.
const (
	EstadoPostAplicando              = "APLICANDO_POST"
	EstadoPostOfertaEnviada          = "OFERTA_ENVIADA_POST"
	EstadoPostPendienteAjuste        = "PEND_AJUSTE_POST"
	EstadoPostAjusteConfirmado       = "AJUSTE_CONF_POST"
	EstadoPostEnEvaluacion           = "EN_EVALUACION_POST"
	EstadoPostAdjudicada             = "ADJUDICADA_POST"
	EstadoPostNoAdjudicada           = "NO_ADJUDICADA_POST"
	EstadoPostAdjudicadaConfirmada   = "ADJUDICADA_CONF_POST"
	EstadoPostNoAdjudicadaConfirmada = "NO_ADJUDIC_CONF_POST"
	EstadoPostVencida                = "VENCIDA_POST"
)

// AccionEnviarOferta pasa la oferta de APLICANDO_POST a OFERTA_ENVIADA_POST.
// Es la única acción de la postulación que ejecuta el proveedor; las demás
// (cierre de la recepción, adjudicación, vencimiento) las ejecutan el sistema
// o la solicitud.
const AccionEnviarOferta = "ENVIAR"

// codigosEstadoPostulacion son los estados del catálogo EST_POST_COT.
func codigosEstadoPostulacion() []string {
	return []string{
		EstadoPostAplicando, EstadoPostOfertaEnviada, EstadoPostPendienteAjuste, EstadoPostAjusteConfirmado,
		EstadoPostEnEvaluacion, EstadoPostAdjudicada, EstadoPostNoAdjudicada, EstadoPostAdjudicadaConfirmada,
		EstadoPostNoAdjudicadaConfirmada, EstadoPostVencida,
	}
}

// resolverEstadosPostulacion obtiene de Parámetros el Id de cada estado de la
// postulación, por código.
func resolverEstadosPostulacion(ctx context.Context, parametros ResolvedorParametros, tipo string) (map[string]int, error) {
	return resolverCodigosEstado(ctx, parametros, tipo, codigosEstadoPostulacion())
}

// estadosNoEnviados son los Ids de los estados en los que la oferta no se
// envió: el borrador (APLICANDO_POST) y la vencida sin enviar (VENCIDA_POST).
// Esas ofertas no se muestran al solicitante.
func estadosNoEnviados(estados map[string]int) map[int]bool {
	return map[int]bool{estados[EstadoPostAplicando]: true, estados[EstadoPostVencida]: true}
}

// codigoEstadoOferta devuelve el código del estado, o "" si el Id no está en
// el catálogo (por ejemplo, ofertas guardadas antes de que existiera).
func codigoEstadoOferta(estados map[string]int, id int) string {
	codigo, _ := codigoDeEstado(estados, id)
	return codigo
}

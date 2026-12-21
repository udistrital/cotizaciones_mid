# Proposal

## Why

Una solicitud de cotización que ya fue enviada solo se puede cambiar creando una nueva versión. Hoy el MID no tiene una operación que cree esa versión: `POST /v1/solicitud` crea siempre una solicitud nueva con su primera versión vigente. Además, la primera edición de un ítem compartido entre versiones responde `409`, porque la edición se hace en su lugar. Sin una copia del ítem, la modificación no puede cambiar datos de un ítem que otra versión también usa.

La issue 107 pide reutilizar los endpoints de versión cuando sea compatible. Aquí no lo son, porque crear una modificación no equivale a crear una solicitud.

## What Changes

- Nuevo endpoint `POST /v1/solicitud/modificar/{idMst}`, donde `{idMst}` es `mst_solicitud_cotizacion.id`. Crea una versión de modificación en estado Borrador con `RegistroActual=false`, su historial de estado `BORRADOR_COT` y su vínculo `anterior_id` con la versión vigente.
- Al crear la modificación, se copian las relaciones activas de la versión vigente hacia la nueva versión. No se copian los ítems.
- No se puede abrir una modificación si la solicitud está en estado Borrador. La solicitud debe haber superado ese estado.
- Solo puede haber una modificación abierta a la vez. Mientras una modificación esté enviada a aprobación, no se abre otra. La aprobación y el rechazo quedan fuera de este cambio.
- **BREAKING** La edición de un ítem compartido en una versión que no es la vigente ya no responde `409`. Si otra versión activa usa el ítem, el MID crea una copia del ítem con `tipo_registro=REGISTRO_MANUAL` y la relaciona con la versión. La relación anterior de esa versión queda inactiva. El ítem original no cambia.
- La edición de un ítem que solo usa esa versión sigue siendo en su lugar.
- **BREAKING** La eliminación de un ítem dentro de una modificación solo inactiva la relación con esa versión. No inactiva el ítem, aunque no tenga otras relaciones.
- **BREAKING** El cargue masivo responde `409` cuando la versión no es la vigente. El cargue sigue permitido en la edición del primer Borrador, que es la versión vigente.

## Capabilities

### New Capabilities

- `modificacion-solicitud-cotizacion`: apertura de una modificación sobre una solicitud enviada, con la versión de modificación, la copia de relaciones y la regla de una sola modificación abierta.

### Modified Capabilities

- `items-solicitud-cotizacion`: la edición de un ítem compartido crea su copia dentro de la modificación. La eliminación dentro de una modificación solo inactiva la relación.
- `cargue-masivo-items-solicitud`: el cargue solo se acepta en la versión vigente en Borrador.

## Impact

- **MID (`cotizaciones_mid`)**: rutas y servicios de solicitud y de ítems. El servicio de ítems (`services/detalle_solicitud.go`) cambia la edición y la eliminación. El cargue (`services/cargue_masivo_lote.go`) cambia su precondición de versión.
- **CRUD (`cotizaciones_crud`)**: sin cambio de esquema. Se usan `registro_actual` y `anterior_id` de `hist_mst_solicitud_cotizacion`, y `registro_actual` de `hist_det_solicitud_cotizacion`.
- **MF (`gestion_cotizaciones_mf`)**: documentado en `docs/integracion-mid/plans/issue-107/`, fuera de este cambio de OpenSpec. Conecta "Solicitar modificación" con el nuevo endpoint y oculta el cargue en modo restringido.
- **Dependencias**: la rama base incluye el commit `9c13e82` de la declaración duplicada de `forma_pago`. Ese commit todavía no está en `develop`.

# modificacion-solicitud-cotizacion Specification

## Purpose

Permite abrir una modificación sobre una solicitud de cotización que ya superó el estado Borrador. La modificación es una versión nueva en Borrador, que no es la vigente hasta que se apruebe, y solo puede haber una abierta a la vez.

## Requirements

### Requirement: Apertura de una modificación

El sistema SHALL exponer `POST /v1/solicitud/modificar/{idMst}`, donde `{idMst}` es `mst_solicitud_cotizacion.id`. El sistema SHALL crear una versión nueva de `hist_mst_solicitud_cotizacion` con estado `MODIFICANDO_SOL_COT`, `RegistroActual=false`, `anterior_id` igual al `id` de la versión vigente, y un registro en `hist_mst_solicitud_cotizacion_estado_hist` con estado `MODIFICANDO_SOL_COT`. El cuerpo SHALL incluir `UsuarioCreacionId` como entero positivo.

#### Scenario: Apertura exitosa

- **WHEN** llega `POST /v1/solicitud/modificar/{idMst}` con `UsuarioCreacionId` válido para una solicitud cuya versión vigente está en un estado posterior a Borrador, y no hay otra versión activa en `MODIFICANDO_SOL_COT` ni `EN_REVISION_ORD_COT`
- **THEN** el MID crea la versión nueva con `RegistroActual=false`, estado `MODIFICANDO_SOL_COT` y `anterior_id` igual a la versión vigente
- **AND** crea su registro de historial de estado `MODIFICANDO_SOL_COT`
- **AND** responde `201` con `Data.Id` (versión nueva), `Data.SolicitudId` (`{idMst}`) y `Data.EstadoId`

#### Scenario: Usuario ausente o no positivo

- **WHEN** el cuerpo no incluye `UsuarioCreacionId` positivo
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Identificador de solicitud no positivo

- **WHEN** `{idMst}` es cero, negativo o no numérico
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Solicitud inexistente o inactiva

- **WHEN** `{idMst}` no corresponde a un maestro activo
- **THEN** el MID responde `404` sin escribir en el CRUD

#### Scenario: Solicitud en Borrador

- **WHEN** la versión vigente de la solicitud está en estado `BORRADOR_COT`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Copia de los datos de la versión vigente

- **WHEN** la apertura se completa
- **THEN** la versión de modificación conserva los datos de negocio de la versión vigente, sin `Id` y sin campos de auditoría de creación
- **AND** `tipo_bien_servicio_id` se calcula con los ítems copiados, o queda en NULL si no tiene ítems

### Requirement: Copia de relaciones al abrir una modificación

Al crear la versión de modificación, el sistema SHALL crear una relación activa hacia cada ítem que tenga una relación activa con la versión vigente. El sistema SHALL NOT crear ítems nuevos al abrir la modificación.

#### Scenario: Versión vigente con ítems

- **WHEN** la versión vigente tiene dos relaciones activas con ítems
- **THEN** la versión de modificación queda con dos relaciones activas hacia los mismos dos ítems
- **AND** los ítems originales no cambian

#### Scenario: Versión vigente sin ítems

- **WHEN** la versión vigente no tiene relaciones activas
- **THEN** la versión de modificación se crea sin relaciones

### Requirement: Una sola modificación abierta

El sistema SHALL responder `409` sin crear una versión cuando la solicitud ya tiene una versión activa no vigente en estado `MODIFICANDO_SOL_COT` o `EN_REVISION_ORD_COT`.

#### Scenario: Modificación abierta existente

- **WHEN** la solicitud ya tiene una versión activa con `RegistroActual=false` en estado `MODIFICANDO_SOL_COT`
- **THEN** el MID responde `409` sin crear otra versión

#### Scenario: Modificación en revisión existente

- **WHEN** la solicitud ya tiene una versión activa con `RegistroActual=false` en estado `EN_REVISION_ORD_COT`
- **THEN** el MID responde `409` sin crear otra versión

#### Scenario: Datos incumplen unicidad de estados prioritarios

- **WHEN** la solicitud tiene más de una versión activa en `MODIFICANDO_SOL_COT` o `EN_REVISION_ORD_COT`
- **THEN** el MID responde `409` con un error explícito de integridad
- **AND** no crea otra versión

#### Scenario: Modificación anterior ya cerrada

- **WHEN** la solicitud tiene una versión anterior activa con `RegistroActual=false` en otro estado, distinto de `MODIFICANDO_SOL_COT` y `EN_REVISION_ORD_COT`
- **THEN** el MID permite abrir una modificación nueva

### Requirement: Fallo al copiar las relaciones

Si una relación de la copia no se puede crear, el sistema SHALL borrar lógicamente la versión de modificación, de modo que deje de contar como abierta, y SHALL responder `502`.

#### Scenario: Falla la copia de una relación

- **WHEN** el CRUD no confirma la creación de una relación de la copia
- **THEN** el MID marca la versión de modificación como inactiva con el borrado lógico del CRUD y responde `502`
- **AND** un nuevo intento de apertura puede crear una modificación sin que quede una versión duplicada activa

#### Scenario: Falla el borrado lógico de la versión

- **WHEN** la copia falla y el borrado lógico de la versión de modificación tampoco se confirma
- **THEN** el MID responde `502` indicando que la versión de modificación puede haber quedado abierta
- **AND** la versión queda como modificación abierta hasta que se resuelva, y las nuevas aperturas responden `409`

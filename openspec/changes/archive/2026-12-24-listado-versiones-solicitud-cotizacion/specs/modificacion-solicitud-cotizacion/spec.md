# Spec Delta

## MODIFIED Requirements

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


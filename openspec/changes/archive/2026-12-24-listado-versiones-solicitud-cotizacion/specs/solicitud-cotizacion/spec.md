# Spec Delta

## MODIFIED Requirements

### Requirement: Actualización de la solicitud existente

El sistema SHALL exponer `PUT /v1/solicitud/{id}`, donde `{id}` es `hist_mst_solicitud_cotizacion.id`, y SHALL actualizar en sitio la versión en estado `BORRADOR_COT`, sea o no la vigente, sin crear otro maestro ni otra versión. También SHALL permitir actualizar una versión activa no vigente en estado `MODIFICANDO_SOL_COT`. En ambos casos SHALL conservar el estado almacenado y el valor de `RegistroActual`.

#### Scenario: Actualización del paso 2

- **WHEN** llega un `PUT /v1/solicitud/{id}` con dependencias, fechas, criterio, plan de acción opcional y `UsuarioModificacionId` para una versión `BORRADOR_COT`
- **THEN** el MID actualiza la versión identificada por `{id}`
- **AND** conserva `MstSolicitudCotizacionId`, `UsuarioCreacionId` y `FechaCreacion`
- **AND** responde `200` con `Data.Id` (versión) y `Data.SolicitudId` (raíz)

#### Scenario: Actualización parcial del paso 1

- **WHEN** llega un `PUT /v1/solicitud/{id}` que solo incluye campos del paso 1 para una versión `BORRADOR_COT`
- **THEN** el MID los aplica sobre la misma versión
- **AND** no exige que el paso 2 esté completo

#### Scenario: Estado distinto de Borrador
- **WHEN** la versión identificada por `{id}` no está en `BORRADOR_COT` ni en `MODIFICANDO_SOL_COT`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión inexistente

- **WHEN** el `{id}` no corresponde a una versión de solicitud
- **THEN** el MID responde `404`

#### Scenario: Versión no vigente
- **WHEN** la versión identificada por `{id}` tiene `RegistroActual=false` y no está en `BORRADOR_COT` ni en `MODIFICANDO_SOL_COT`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión en Borrador que no es la vigente

- **WHEN** la versión está en `BORRADOR_COT`, activa, con `RegistroActual=false`
- **THEN** el MID la actualiza en sitio
- **AND** envía al CRUD `RegistroActual=false`
- **AND** responde `200`

#### Scenario: Edición de una versión en Modificando

- **WHEN** la versión está activa, con `RegistroActual=false` y en estado `MODIFICANDO_SOL_COT`, y llega un `PUT` válido
- **THEN** el MID actualiza esa misma versión
- **AND** conserva `EstadoId` de `MODIFICANDO_SOL_COT` y `RegistroActual=false`
- **AND** responde `200`

#### Scenario: Modificando vigente

- **WHEN** una versión en `MODIFICANDO_SOL_COT` tiene `RegistroActual=true`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión inactiva

- **WHEN** la versión identificada por `{id}` tiene `Activo=false`
- **THEN** el MID responde `404` sin escribir en el CRUD

#### Scenario: Raíz inactiva

- **WHEN** la versión está activa, pero su `mst_solicitud_cotizacion` está inactiva
- **THEN** el MID responde `404`

## ADDED Requirements

### Requirement: Listado de una versión prioritaria por solicitud

Los endpoints de listado de solicitante y encargado SHALL devolver una sola versión activa por solicitud cuando no se envía `estados`. La selección SHALL priorizar `MODIFICANDO_SOL_COT`, luego `EN_REVISION_ORD_COT` y después `RegistroActual=true`.

#### Scenario: Modificación en curso

- **WHEN** una solicitud tiene una versión activa en `MODIFICANDO_SOL_COT`
- **THEN** el listado devuelve esa versión en lugar de la versión con `RegistroActual=true`

#### Scenario: Modificación en revisión

- **WHEN** una solicitud no tiene una versión en `MODIFICANDO_SOL_COT` y tiene una versión activa en `EN_REVISION_ORD_COT`
- **THEN** el listado devuelve la versión en `EN_REVISION_ORD_COT` en lugar de la versión con `RegistroActual=true`

#### Scenario: Sin modificación abierta

- **WHEN** una solicitud no tiene una versión activa en los estados prioritarios
- **THEN** el listado devuelve su versión activa con `RegistroActual=true`

#### Scenario: Datos incumplen unicidad de estados prioritarios

- **WHEN** el CRUD detecta más de una versión activa elegible en los estados prioritarios para una solicitud
- **THEN** el MID responde `502` con un error explícito de integridad
- **AND** no devuelve una de las versiones arbitrariamente

#### Scenario: Paginación después de seleccionar versiones

- **WHEN** se solicita una página del listado sin `estados`
- **THEN** el CRUD selecciona una versión por solicitud antes de aplicar orden y paginación
- **AND** `Total` cuenta las versiones seleccionadas antes del offset y el límite

### Requirement: Filtro de listado por IDs de estado

El parámetro `estados` SHALL aceptar uno o más IDs numéricos de `EST_SOL_COT` separados por `|`. El MID SHALL enviar esos IDs al CRUD sin resolverlos como códigos de texto, y SHALL devolver todas las versiones activas coincidentes sin aplicar la selección prioritaria ni el fallback.

#### Scenario: Varios estados solicitados

- **WHEN** la petición incluye `estados=8461|8462`
- **THEN** el MID consulta el CRUD por esos IDs
- **AND** devuelve todas las versiones activas coincidentes, incluidas varias versiones de una solicitud
- **AND** `Total` y la paginación cuentan versiones coincidentes

#### Scenario: ID de estado válido sin coincidencias

- **WHEN** `estados` contiene un ID numérico positivo sin versiones coincidentes
- **THEN** el MID responde `200` con `Total=0` y una lista vacía

#### Scenario: Lista de estados inválida

- **WHEN** `estados` está vacío, contiene un valor no numérico o un ID no positivo
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Estado legado

- **WHEN** la petición incluye el parámetro legado `estado` en lugar de `estados`
- **THEN** el MID no usa ese parámetro para filtrar versiones

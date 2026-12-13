# Spec Delta

## MODIFIED Requirements

### Requirement: Actualización de la solicitud existente

El sistema SHALL exponer `PUT /v1/solicitud/{id}`, donde `{id}` es `hist_mst_solicitud_cotizacion.id`, y SHALL actualizar en sitio la versión en estado `BORRADOR`, sea o no la vigente, sin crear otro maestro ni otra versión. El `PUT` SHALL conservar el valor almacenado de `RegistroActual` y SHALL NOT forzarlo a `true`.

#### Scenario: Actualización del paso 2

- **WHEN** llega un `PUT /v1/solicitud/{id}` con dependencias, fechas, criterio, plan de acción opcional y `UsuarioModificacionId`
- **THEN** el MID actualiza la versión identificada por `{id}`
- **AND** conserva `MstSolicitudCotizacionId`, `UsuarioCreacionId` y `FechaCreacion`
- **AND** responde `200` con `Data.Id` (versión) y `Data.SolicitudId` (raíz)

#### Scenario: Actualización parcial del paso 1

- **WHEN** llega un `PUT /v1/solicitud/{id}` que solo incluye campos del paso 1
- **THEN** el MID los aplica sobre la misma versión
- **AND** no exige que el paso 2 esté completo

#### Scenario: Estado distinto de Borrador

- **WHEN** la versión identificada por `{id}` no está en estado `BORRADOR`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión inexistente

- **WHEN** el `{id}` no corresponde a una versión de solicitud
- **THEN** el MID responde `404`

#### Scenario: Versión no vigente

- **WHEN** la versión identificada por `{id}` tiene `RegistroActual=false` y no está en estado `BORRADOR`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión en Borrador que no es la vigente

- **WHEN** la versión está en `BORRADOR`, activa, con `RegistroActual=false` (una modificación propuesta)
- **THEN** el MID la actualiza en sitio
- **AND** envía al CRUD `RegistroActual=false`
- **AND** responde `200`

#### Scenario: Versión inactiva

- **WHEN** la versión identificada por `{id}` tiene `Activo=false`
- **THEN** el MID responde `404` sin escribir en el CRUD

#### Scenario: Raíz inactiva

- **WHEN** la versión está activa, pero su `mst_solicitud_cotizacion` está inactiva
- **THEN** el MID responde `404`

### Requirement: Recarga de la solicitud

El sistema SHALL exponer `GET /v1/solicitud/{id}`, donde `{id}` es `hist_mst_solicitud_cotizacion.id`, y SHALL devolver la versión identificada por `{id}`, sea o no la vigente, siempre que esté activa. La respuesta SHALL incluir `Data.MaxDetSolicitudCotizacionId`: el máximo de `det_solicitud_cotizacion_id` de todos los `hist_det_solicitud_cotizacion` cuyo `mst_solicitud_cotizacion_id` coincide con el del maestro de la versión, sin filtrar por relaciones activas, por estado del ítem ni por versión. Si la solicitud no tiene ítems, el valor es `0`.

#### Scenario: Recarga exitosa

- **WHEN** existe una versión activa y su maestro está activo
- **THEN** el MID responde `200` con `Data.Id` (versión), `Data.SolicitudId` (raíz) y `Data.Solicitud`

#### Scenario: Recarga inexistente

- **WHEN** el `{id}` no corresponde a una versión de solicitud
- **THEN** el MID responde `404`

#### Scenario: Versión no vigente

- **WHEN** la versión está activa, pero tiene `RegistroActual=false`
- **THEN** el MID responde `200` con esa versión

#### Scenario: Versión inactiva

- **WHEN** la versión identificada por `{id}` tiene `Activo=false`
- **THEN** el MID responde `404`

#### Scenario: Raíz inactiva

- **WHEN** la versión está activa, pero su `mst_solicitud_cotizacion` está inactiva
- **THEN** el MID responde `404`

#### Scenario: Máximo con ítems activos e inactivos

- **WHEN** la solicitud tiene `hist_det` con `det_solicitud_cotizacion_id` 3, 7 y 5, y algunas de sus relaciones con esta versión están inactivas
- **THEN** el MID responde `200` con `Data.MaxDetSolicitudCotizacionId` igual a 7

#### Scenario: Máximo incluye ítems de otras versiones

- **WHEN** otra versión de la misma solicitud tiene un `hist_det` con `det_solicitud_cotizacion_id` 9 que no está relacionado con la versión consultada
- **THEN** el MID responde `200` con `Data.MaxDetSolicitudCotizacionId` igual a 9

#### Scenario: Solicitud sin ítems

- **WHEN** la solicitud no tiene ningún `hist_det`
- **THEN** el MID responde `200` con `Data.MaxDetSolicitudCotizacionId` igual a 0

#### Scenario: Ítems de otra solicitud no cuentan

- **WHEN** otra solicitud tiene un `hist_det` con `det_solicitud_cotizacion_id` 20
- **THEN** ese valor no afecta `Data.MaxDetSolicitudCotizacionId` de esta solicitud

## ADDED Requirements

### Requirement: Control de concurrencia en escrituras de la versión

El sistema SHALL comparar `FechaModificacion` de la versión antes de escribirla en el CRUD, en toda escritura de `hist_mst_solicitud_cotizacion`, incluida la de la clasificación. Si la fecha cambió desde la lectura inicial, SHALL releer la versión y repetir la escritura una vez.

#### Scenario: Sin cambio concurrente

- **WHEN** `FechaModificacion` no cambió entre la lectura y la escritura
- **THEN** el MID escribe la versión sin releerla

#### Scenario: Cambio concurrente resuelto en el reintento

- **WHEN** `FechaModificacion` cambió y en la nueva lectura no vuelve a cambiar
- **THEN** el MID escribe la versión con los datos de la nueva lectura

#### Scenario: Cambio concurrente repetido

- **WHEN** `FechaModificacion` vuelve a cambiar durante el reintento
- **THEN** el MID responde `409` sin escribir la versión

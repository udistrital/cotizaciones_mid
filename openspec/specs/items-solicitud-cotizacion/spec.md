# items-solicitud-cotizacion Specification

## Purpose
Gestiona los ítems de una versión de solicitud de cotización: consulta, alta, edición y eliminación, con las relaciones entre cada ítem y las versiones que lo usan. Las escrituras solo aplican a versiones en estado Borrador.

## Requirements

### Requirement: Identificadores de la ruta de ítems

El sistema SHALL exponer las rutas `/v1/solicitud/detalle/{id}` y `/v1/solicitud/detalle/{id}/{detalleId}`, donde `{id}` es `hist_mst_solicitud_cotizacion.id` y `{detalleId}` es `hist_det_solicitud_cotizacion.id`. Los parámetros de ruta SHALL ir al final de cada ruta. Un identificador que no sea un entero positivo SHALL responder `400` sin consultar el CRUD.

#### Scenario: Identificador de versión no positivo

- **WHEN** `{id}` o `{detalleId}` es `0`, negativo o no numérico
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Versión inexistente o inactiva

- **WHEN** `{id}` no corresponde a una versión activa de solicitud, o su maestro `mst_solicitud_cotizacion` está inactivo
- **THEN** el MID responde `404` en cualquier ruta de ítems

#### Scenario: Ruta anterior sin uso

- **WHEN** el cliente llama a `/v1/solicitud/{id}/detalle` o a `/v1/solicitud/{id}/detalle/{detalleId}`
- **THEN** el MID responde `404` porque esas rutas ya no existen

### Requirement: Consulta de ítems de una versión

El sistema SHALL listar los ítems activos de la versión `{id}`, a través de sus relaciones activas con esa versión. La consulta SHALL aceptar cualquier versión activa, sea o no la vigente, y SHALL NOT exigir estado Borrador.

#### Scenario: Versión con ítems activos

- **WHEN** la versión tiene dos relaciones activas hacia ítems activos
- **THEN** el MID responde `200` con los dos ítems

#### Scenario: Versión sin ítems

- **WHEN** la versión no tiene relaciones activas
- **THEN** el MID responde `200` con una lista vacía

#### Scenario: Ítem inactivo

- **WHEN** un ítem tiene su relación con la versión inactiva
- **THEN** el ítem no aparece en la lista

#### Scenario: Versión no vigente

- **WHEN** la versión está activa, pero no es la vigente, y no está en Borrador
- **THEN** el MID responde `200` con sus ítems activos

#### Scenario: Dos relaciones activas con el mismo identificador

- **WHEN** la versión tiene dos relaciones activas con ítems de igual `DetSolicitudCotizacionId`
- **THEN** el MID responde `409`

### Requirement: Registro de un ítem en una versión en Borrador

El sistema SHALL crear un ítem y su relación con la versión `{id}` cuando la versión está en estado Borrador. El ítem SHALL tomar `tipo_registro` con el valor `REGISTRO_MANUAL`, como texto libre del CRUD (`design.md`, decisión 1). El ítem y la relación SHALL registrar como `UsuarioCreacionId` el valor del cuerpo del `POST`.

#### Scenario: Registro exitoso

- **WHEN** el `POST` envía campos válidos, `DetSolicitudCotizacionId` y `UsuarioCreacionId` para una versión en Borrador
- **THEN** el MID crea el ítem con `registro_actual=true` y su relación activa con la versión
- **AND** el ítem y la relación quedan con `usuario_creacion_id` igual a `UsuarioCreacionId`
- **AND** responde `201` con el ítem creado

#### Scenario: Reemplazo del ítem con el mismo identificador

- **WHEN** la versión ya tiene una relación activa con un ítem de igual `DetSolicitudCotizacionId`, y llega un `POST` con ese identificador
- **THEN** el MID inactiva solo la relación anterior con la versión
- **AND** no modifica el ítem anterior
- **AND** crea el nuevo ítem y su relación con `UsuarioCreacionId`

#### Scenario: Mismo identificador en otra solicitud

- **WHEN** otra solicitud tiene un ítem con el mismo `DetSolicitudCotizacionId`
- **THEN** el registro se acepta, porque la unicidad solo aplica dentro de una versión

#### Scenario: Versión fuera de Borrador

- **WHEN** la versión `{id}` no está en estado Borrador
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Falla al crear la relación

- **WHEN** el CRUD no responde al crear la relación después de crear el ítem
- **THEN** el MID responde `502` sin revertir el ítem creado

### Requirement: Edición de un ítem sin historial

El sistema SHALL actualizar en su lugar el ítem `{detalleId}` cuando la versión `{id}` está en Borrador y el ítem está relacionado con esa versión. La edición SHALL NOT crear ítems, relaciones ni historial, y SHALL NOT cambiar `tipo_registro`. El `PUT` SHALL registrar como `UsuarioModificacionId` el valor del cuerpo.

#### Scenario: Edición en Borrador

- **WHEN** el `PUT` envía campos válidos y `UsuarioModificacionId` para un ítem de una versión en Borrador
- **THEN** el MID actualiza el ítem con `usuario_modificacion_id` igual a `UsuarioModificacionId` y responde `200`
- **AND** no crea ningún ítem ni relación

#### Scenario: Ítem usado por otra versión activa

- **WHEN** el ítem tiene una relación activa con otra versión
- **THEN** el MID responde `409` sin escribir y pide usar `POST`

#### Scenario: Ítem sin relación con la versión

- **WHEN** no existe una relación activa entre `{id}` y `{detalleId}`
- **THEN** el MID responde `404` sin escribir

#### Scenario: Versión fuera de Borrador

- **WHEN** la versión `{id}` no está en estado Borrador
- **THEN** el MID responde `409` sin escribir en el CRUD

### Requirement: Eliminación de un ítem de una versión

El sistema SHALL inactivar la relación entre la versión `{id}` y el ítem `{detalleId}`. El ítem SHALL inactivarse solo si ninguna otra versión activa lo usa.

#### Scenario: Eliminación con ítem sin otras versiones

- **WHEN** el `DELETE` se hace sobre un ítem que solo usa esa versión
- **THEN** el MID inactiva la relación y el ítem
- **AND** responde `200`

#### Scenario: Eliminación con ítem compartido

- **WHEN** el ítem tiene otra relación activa con una versión distinta
- **THEN** el MID inactiva solo la relación de `{id}`
- **AND** el ítem queda activo

#### Scenario: Ítem eliminado no aparece en la consulta

- **WHEN** la eliminación fue exitosa
- **THEN** la consulta de ítems de `{id}` ya no lo lista

#### Scenario: Versión fuera de Borrador

- **WHEN** la versión `{id}` no está en estado Borrador
- **THEN** el MID responde `409` sin escribir en el CRUD

### Requirement: Validación del cuerpo de un ítem

El sistema SHALL validar el cuerpo de `POST` y `PUT` antes de consultar el CRUD. Un campo desconocido SHALL responder `400`. `Nombre` y `Descripcion` son obligatorios: ausentes, nulos, vacíos o con solo espacios SHALL responder `400`. `UsuarioCreacionId` es obligatorio en `POST` y `UsuarioModificacionId` es obligatorio en `PUT`: ausentes, nulos o no positivos SHALL responder `400`.

#### Scenario: Nombre o Descripcion ausente o vacío

- **WHEN** el cuerpo de `POST` o `PUT` no incluye `Nombre` o `Descripcion`, o lo envía vacío o solo con espacios
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Usuario de auditoría ausente o no positivo

- **WHEN** el `POST` no incluye `UsuarioCreacionId` positivo, o el `PUT` no incluye `UsuarioModificacionId` positivo
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Tipo de bien o servicio fuera de los valores de un ítem

- **WHEN** `TipoBienServicioId` no es el Id del parámetro de bien ni el del de servicio
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Cantidad no válida

- **WHEN** `Cantidad` es cero, negativa, o tiene más de 12 dígitos enteros o más de 2 decimales
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Unidad de medida inexistente

- **WHEN** `UnidadMedidaId` no existe en Parámetros
- **THEN** el MID responde `400` sin escribir en el CRUD

#### Scenario: Identificador de ítem ausente en el registro

- **WHEN** el `POST` no incluye `DetSolicitudCotizacionId` positivo
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Campo desconocido

- **WHEN** el cuerpo incluye un campo que no está en el contrato
- **THEN** el MID responde `400` sin consultar el CRUD

### Requirement: Reintento seguro de escrituras de ítems

El sistema SHALL tratar un fallo sin respuesta del CRUD como resultado desconocido. El cliente SHALL poder reintentar la operación completa sin crear datos duplicados que queden activos.

#### Scenario: Reintento de un registro

- **WHEN** un `POST` falló sin respuesta y el cliente lo repite con el mismo `DetSolicitudCotizacionId`
- **THEN** la versión termina con una sola relación activa para ese identificador

#### Scenario: Reintento de una eliminación

- **WHEN** un `DELETE` ya se aplicó y el cliente lo repite
- **THEN** el MID responde `404` porque no hay relación activa, y la versión no queda con el ítem activo

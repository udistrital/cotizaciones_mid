# Spec Delta

## MODIFIED Requirements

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

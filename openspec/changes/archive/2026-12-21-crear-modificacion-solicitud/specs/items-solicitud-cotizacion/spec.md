# Spec Delta

## MODIFIED Requirements

### Requirement: Edición de un ítem sin historial

El sistema SHALL actualizar en su lugar el ítem `{detalleId}` cuando la versión `{id}` está en Borrador, el ítem está relacionado con esa versión y ninguna otra versión activa lo usa. Si otra versión activa usa el ítem, el sistema SHALL inactivar primero la relación anterior de `{id}` con el ítem original, crear una copia del ítem con `tipo_registro` igual a `REGISTRO_MANUAL`, relacionarla con `{id}`, y dejar el ítem original y las relaciones de las demás versiones sin cambios. Una versión SHALL NOT tener dos relaciones activas con ítems de igual `DetSolicitudCotizacionId`. La edición en su lugar SHALL NOT cambiar `tipo_registro`. El `PUT` SHALL registrar como `UsuarioModificacionId` el valor del cuerpo.

#### Scenario: Edición en Borrador

- **WHEN** el `PUT` envía campos válidos y `UsuarioModificacionId` para un ítem que solo tiene relación activa con la versión `{id}`, en Borrador
- **THEN** el MID actualiza el ítem con `usuario_modificacion_id` igual a `UsuarioModificacionId` y responde `200`
- **AND** no crea ningún ítem ni relación

#### Scenario: Ítem usado por otra versión activa

- **WHEN** el `PUT` se hace sobre un ítem que tiene una relación activa con otra versión activa, y la versión `{id}` está en Borrador
- **THEN** el MID inactiva la relación anterior entre `{id}` y el ítem original
- **AND** crea una copia del ítem con los campos editados, `tipo_registro` igual a `REGISTRO_MANUAL` y `UsuarioModificacionId` como usuario de creación
- **AND** crea la relación activa entre `{id}` y la copia
- **AND** responde `200` con la copia

#### Scenario: Ítem original sin cambios tras la copia

- **WHEN** se crea la copia de un ítem compartido
- **THEN** el ítem original conserva sus campos y su `tipo_registro`
- **AND** la relación de la otra versión con el ítem original sigue activa

#### Scenario: Falla al inactivar la relación original

- **WHEN** el CRUD no confirma la inactivación de la relación anterior
- **THEN** el MID responde `502` sin crear la copia ni modificar el ítem original

#### Scenario: Falla al crear la copia

- **WHEN** el CRUD no confirma la creación de la copia del ítem compartido
- **THEN** el MID vuelve a crear la relación activa con el ítem original y responde `502` sin modificar el ítem original

#### Scenario: Falla al crear la relación de la copia

- **WHEN** el CRUD no confirma la relación entre `{id}` y la copia
- **THEN** el MID inactiva la copia con borrado lógico, vuelve a crear la relación activa con el ítem original y responde `502`

#### Scenario: Falla al restaurar la relación original

- **WHEN** la compensación no logra volver a crear la relación con el ítem original
- **THEN** el MID responde `502` indicando que el ítem puede quedar fuera de la versión y requiere revisión manual

#### Scenario: Ítem sin relación con la versión

- **WHEN** no existe una relación activa entre `{id}` y `{detalleId}`
- **THEN** el MID responde `404` sin escribir

#### Scenario: Versión fuera de Borrador

- **WHEN** la versión `{id}` no está en estado Borrador
- **THEN** el MID responde `409` sin escribir en el CRUD

### Requirement: Eliminación de un ítem de una versión

El sistema SHALL inactivar la relación entre la versión `{id}` y el ítem `{detalleId}`. Si la versión `{id}` es la vigente, el ítem SHALL inactivarse solo si ninguna otra versión activa lo usa. Si la versión `{id}` no es la vigente, el sistema SHALL inactivar solo la relación y SHALL NOT inactivar el ítem.

#### Scenario: Eliminación con ítem sin otras versiones

- **WHEN** el `DELETE` se hace sobre un ítem de la versión vigente `{id}` que solo usa esa versión
- **THEN** el MID inactiva la relación y el ítem
- **AND** responde `200`

#### Scenario: Eliminación con ítem compartido

- **WHEN** el `DELETE` se hace sobre un ítem de la versión vigente que tiene otra relación activa con una versión distinta
- **THEN** el MID inactiva solo la relación de `{id}`
- **AND** el ítem queda activo

#### Scenario: Eliminación en una modificación

- **WHEN** el `DELETE` se hace sobre un ítem de una versión no vigente en Borrador, aunque el ítem no tenga otras relaciones activas
- **THEN** el MID inactiva solo la relación de `{id}`
- **AND** el ítem queda activo
- **AND** responde `200`

#### Scenario: Ítem eliminado no aparece en la consulta

- **WHEN** la eliminación fue exitosa
- **THEN** la consulta de ítems de `{id}` ya no lo lista

#### Scenario: Versión fuera de Borrador

- **WHEN** la versión `{id}` no está en estado Borrador
- **THEN** el MID responde `409` sin escribir en el CRUD

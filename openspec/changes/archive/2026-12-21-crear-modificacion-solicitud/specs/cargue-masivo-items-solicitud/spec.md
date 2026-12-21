# Spec Delta

## MODIFIED Requirements

### Requirement: Estado de la versión

El sistema SHALL aceptar el cargue solo cuando la versión `{id}` está activa, su maestro está activo, la versión está en estado Borrador y es la versión vigente (`RegistroActual=true`). Una versión de modificación en Borrador (`RegistroActual=false`) SHALL rechazarse con `409` sin crear ítems ni registrar un cargue.

#### Scenario: Versión inexistente o inactiva

- **WHEN** la versión no existe, está inactiva o su maestro está inactivo
- **THEN** el MID responde `404` sin crear ítems

#### Scenario: Versión fuera de Borrador

- **WHEN** la versión existe y está activa, pero no está en Borrador
- **THEN** el MID responde `409` sin crear ítems y sin registrar un cargue

#### Scenario: Modificación en Borrador

- **WHEN** la versión está en Borrador, activa, con `RegistroActual=false`
- **THEN** el MID responde `409` sin crear ítems y sin registrar un cargue

#### Scenario: Primer Borrador

- **WHEN** la versión está en Borrador, activa y con `RegistroActual=true`
- **THEN** el MID procesa el cargue

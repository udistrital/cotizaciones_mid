# Spec Delta

## MODIFIED Requirements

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

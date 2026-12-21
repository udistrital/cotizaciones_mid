# Spec Delta

## MODIFIED Requirements

### Requirement: Identificadores y precondiciones del cargue

El sistema SHALL exponer `POST /v1/solicitud/detalle/cargue-masivo/{id}`, donde `{id}` es `hist_mst_solicitud_cotizacion.id`. Un `{id}` que no sea entero positivo SHALL responder `400` sin consultar el CRUD. El cuerpo SHALL incluir `base64data` (texto no vacío), `enlace_plantilla` (texto no vacío) y `UsuarioCreacionId` (entero positivo). El `enlace_plantilla` SHALL guardarse tal como llega, sin validarlo contra la plantilla oficial (decisión del 16 de diciembre).

#### Scenario: Identificador de versión no positivo

- **WHEN** `{id}` es `0`, negativo o no numérico
- **THEN** el MID responde `400` sin leer el archivo

#### Scenario: Archivo ausente

- **WHEN** `base64data` está vacío, es nulo o no es texto
- **THEN** el MID responde `400` sin leer el archivo

#### Scenario: Usuario ausente o no positivo

- **WHEN** `UsuarioCreacionId` es nulo, cero o negativo
- **THEN** el MID responde `400` sin leer el archivo

#### Scenario: Ruta anterior sin uso

- **WHEN** el cliente llama a `POST /v1/solicitud/{id}/detalle/cargue-masivo`
- **THEN** el MID responde `404` porque esa ruta ya no existe

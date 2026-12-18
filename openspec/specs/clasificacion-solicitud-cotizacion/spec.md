# clasificacion-solicitud-cotizacion Specification

## Purpose
Mantiene la clasificación de una versión de solicitud de cotización (bien, servicio o mixta) como resultado de sus ítems activos. El cliente no envía este valor: el MID lo calcula y lo escribe en `tipo_bien_servicio_id` de la versión.

## Requirements

### Requirement: Clasificación según los ítems activos

El sistema SHALL calcular `tipo_bien_servicio_id` de una versión a partir de los ítems activos relacionados con ella. Los valores SHALL ser el de bien, el de servicio, el de mixta o NULL, según la regla de los escenarios.

#### Scenario: Sin ítems activos

- **WHEN** la versión no tiene ítems activos
- **THEN** `tipo_bien_servicio_id` queda en NULL

#### Scenario: Solo ítems de bien

- **WHEN** todos los ítems activos son de bien
- **THEN** `tipo_bien_servicio_id` toma el Id del parámetro `BIEN`

#### Scenario: Solo ítems de servicio

- **WHEN** todos los ítems activos son de servicio
- **THEN** `tipo_bien_servicio_id` toma el Id del parámetro `SERVICIO`

#### Scenario: Mezcla de bien y servicio

- **WHEN** la versión tiene ítems activos de bien y de servicio
- **THEN** `tipo_bien_servicio_id` toma el Id del parámetro `BIENES_SERVICIOS`

### Requirement: Resolución de los valores de clasificación por código

El sistema SHALL resolver los Ids de `BIEN`, `SERVICIO` y `BIENES_SERVICIOS` por `CodigoAbreviacion` en Parámetros, dentro del tipo `TIP_NEC_COT`, con el mismo patrón que el estado `BORRADOR_COT`. No SHALL usar Ids fijos en el código (`design.md`, decisión 1; catálogo confirmado en #90).

#### Scenario: Resolución exitosa

- **WHEN** Parámetros devuelve el parámetro con el código de bien, de servicio o de mixta dentro de `TIP_NEC_COT`
- **THEN** el MID usa su Id como valor de `tipo_bien_servicio_id`

#### Scenario: Código no existe en Parámetros

- **WHEN** Parámetros no contiene el código de clasificación
- **THEN** el MID responde `500` y no escribe en el CRUD

#### Scenario: Parámetros no disponible

- **WHEN** Parámetros no responde o devuelve una respuesta inválida
- **THEN** el MID responde `502` y no escribe en el CRUD

### Requirement: Recálculo después de cada escritura de ítems

El sistema SHALL recalcular la clasificación después de cada `POST`, `PUT` o `DELETE` de ítems que se aplique con éxito.

#### Scenario: Recálculo tras el registro

- **WHEN** un `POST` de ítem termina con éxito
- **THEN** el MID recalcula y guarda la clasificación de la versión antes de responder

#### Scenario: Falla del recálculo

- **WHEN** la escritura de `tipo_bien_servicio_id` falla en el CRUD
- **THEN** el MID responde `502` y la clasificación de la versión puede quedar desactualizada hasta la siguiente escritura de ítems
- **AND** los cambios de ítems ya aplicados no se revierten

### Requirement: Clasificación con control de concurrencia

El sistema SHALL escribir la clasificación con el mismo control de concurrencia que las demás escrituras de la versión. Si la versión cambió entre la lectura y la escritura, SHALL releer y repetir el cálculo una vez.

#### Scenario: Cambio concurrente resuelto en el reintento

- **WHEN** `FechaModificacion` cambia entre la lectura y la escritura, y en la nueva lectura no vuelve a cambiar
- **THEN** el MID escribe la clasificación calculada con la lectura nueva y responde con el código de la operación de ítems

#### Scenario: Cambio concurrente repetido

- **WHEN** `FechaModificacion` vuelve a cambiar durante el reintento
- **THEN** el MID responde `409` y no escribe la clasificación

### Requirement: Clasificación de una versión nueva

El sistema SHALL crear la versión de una modificación con `tipo_bien_servicio_id` en NULL. La clasificación de esa versión SHALL calcularse al escribir su primer ítem.

#### Scenario: Versión nueva sin ítems

- **WHEN** se crea una versión de modificación sin ítems
- **THEN** `tipo_bien_servicio_id` es NULL

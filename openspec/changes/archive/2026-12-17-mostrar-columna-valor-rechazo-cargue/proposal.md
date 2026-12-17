# Proposal

## Why

Cada fila rechazada del cargue masivo sale con un motivo genérico, como "valor no encontrado en el catálogo", sin decir en qué columna está el error ni cuál es el valor que lo causa. El usuario debe buscar el problema en la plantilla a mano. Además, el MID solo reporta el primer campo que falla en una fila, así que el usuario corrige un error, vuelve a cargar y puede encontrar otro en la misma fila.

## What Changes

- Cada entrada de `Erróneos` incluye la letra de la columna del archivo (`Columna`, por ejemplo `D`) y el texto original de la celda (`Valor`).
- `Valor` se muestra sin normalizar y se recorta a 50 caracteres. Si se recorta, termina en "…". Una celda vacía o con solo espacios tiene `Valor` igual a `""`.
- Para `Nombre` con más de 300 caracteres, `Valor` es `null` y el motivo indica la longitud. No se devuelve el texto completo.
- Los motivos de cada campo siguen siendo los mismos textos de la especificación vigente.
- `Erróneos` contiene una entrada por cada error. Una fila con varios errores aparece varias veces con el mismo `Idx`. Se validan todos los campos de la fila, no solo el primero.
- `Rechazados` sigue contando filas, no errores. Por eso `Aceptados + Rechazados` sigue igual al total de filas del lote.
- Los motivos de lote (versión fuera de Borrador, fallo al registrar o al relacionar el ítem) no pertenecen a una columna. Llevan `Columna` vacía y `Valor` en `null`.
- **BREAKING**: la forma de `Erróneos` cambia. Puede haber más de una entrada con el mismo `Idx`, y cada entrada tiene campos nuevos. El MF consume esta forma, por lo que su cambio se planea en `agora_documentacion/docs/integracion-mid/plans/issue-110/mostrar-columna-valor-rechazo-mf/`.
- Los registros ya guardados en `cargue_masivo.respuesta` mantienen su forma anterior. El cambio no los migra.

## Capabilities

### New Capabilities

Ninguna.

### Modified Capabilities

- `cargue-masivo-items-solicitud`: cambian los requisitos de motivo y forma de las filas rechazadas, la validación de cada campo, el conteo de rechazos y la forma de la respuesta del lote.

## Impact

- `services/cargue_masivo_fila.go`: la validación devuelve todos los errores de una fila, cada uno con su campo y su motivo.
- `services/cargue_masivo_lote.go`: el lote agrega las entradas de `Erróneos` por error, y mantiene el conteo de filas rechazadas.
- `services/cargue_masivo_plantilla.go`: la letra de columna sale de la posición que ya calcula `ubicarEncabezadoCargue` (`excelize.ColumnNumberToName`). No requiere lectura adicional.
- `services/cargue_masivo_registro.go`: el conteo `Rechazados` cambia a filas distintas.
- `controllers/cargue_masivo.go`: la anotación de respuesta documenta los campos nuevos.
- Pruebas unitarias de fila, lote y registro, y la verificación en vivo con las plantillas de prueba.
- Sin cambios en el CRUD ni en Parámetros.

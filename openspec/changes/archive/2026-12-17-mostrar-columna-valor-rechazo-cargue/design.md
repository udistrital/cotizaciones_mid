# Design

## Context

El parser `leerPlantillaCargue` (`services/cargue_masivo_plantilla.go`) ya conoce la posición de cada encabezado dentro de la fila. `ubicarEncabezadoCargue` devuelve esa posición en base cero. La validación `validarFilaCargue` (`services/cargue_masivo_fila.go`) se detiene en el primer campo que falla y devuelve un único motivo. El lote (`cargarItemsLote`, `services/cargue_masivo_lote.go`) convierte ese motivo en una entrada de `Erróneos`, y el registro (`services/cargue_masivo_registro.go`) calcula `Rechazados` como `len(Erroneos)`. Ver la proposal para el motivo del cambio.

## Goals / Non-Goals

**Goals:**
- Obtener la letra de columna y el texto de la celda sin una lectura adicional de la hoja.
- Validar todos los campos de cada fila y reportar cada error con su campo.
- Mantener los textos de motivo de la especificación vigente.

**Non-Goals:**
- No cambiar el orden de procesamiento de filas, las reglas de catálogo ni la normalización.
- No migrar los registros ya guardados en `cargue_masivo.respuesta`.
- No cambiar el MF en este cambio. Su plan está en `agora_documentacion/docs/integracion-mid/plans/issue-110/mostrar-columna-valor-rechazo-mf/`.

## Decisions

**Letra de columna calculada desde el encabezado.** `leerPlantillaCargue` calcula para cada columna obligatoria la letra con `excelize.ColumnNumberToName(posicion + 1)` y la guarda en `filaCargue`. La letra sale de la misma posición que ya se usa para leer la celda, así que no hay lectura extra. Alternativa descartada: leer el atributo `r` de cada celda del XML. Agrega trabajo sin beneficio, porque la columna del encabezado es la que usa el parser.

**Errores como lista estructurada, no como texto.** `validarFilaCargue` devuelve, además de los campos válidos, una lista de `errorCampo` con `Campo`, `Motivo` y `Valor` (`*string`). `Valor` es `nil` solo para `Nombre` demasiado largo. El lote convierte cada `errorCampo` en una entrada de `Erróneos` con la letra del campo. Alternativa descartada: incluir el valor dentro del texto de `Error`. Obliga al MF a interpretar texto y no permite mostrar la columna y el valor como campos separados.

**Orden fijo de errores.** Los errores de una fila salen en el orden de las columnas de la plantilla: `Tipo`, `Nombre`, `Descripción`, `Unidad`, `Cantidad`. Los motivos de lote van después de los de campo de su fila. Esto permite que el MF muestre siempre el mismo orden.

**Valor recortado por caracteres.** `Valor` se recorta por runas a 50 y se agrega "…" cuando el texto supera el límite. Se usa el conteo por runas, como ya hace la validación de longitud del nombre, para no cortar caracteres multibyte.

**Conteo de filas rechazadas por `Idx`.** `Rechazados` cuenta los `Idx` distintos de `Erróneos`. Así `Aceptados + Rechazados` sigue igual a `TotalRegistros` cuando una fila tiene varios errores.

**Campo ausente en registros anteriores.** El MID no lee registros anteriores. Quien lea `Erróneos` de un registro viejo debe tratar `Columna` ausente como `""` y `Valor` ausente como `null`.

## Risks / Trade-offs

- **[Consumidor del JSON]** El MF asume hoy un `Idx` por fila rechazada. → El plan del MF se ejecuta con este cambio y su prueba de contrato cubre varias entradas con el mismo `Idx`.
- **[Texto del usuario en la respuesta]** `Valor` repite contenido de la plantilla en la respuesta y en `cargue_masivo.respuesta`. → Se recorta a 50 caracteres. El contenido ya estaba en la plantilla del usuario, y el registro guarda el mismo tipo de datos del lote.
- **[Mapeo de columnas]** Si `GetRows` no devuelve celdas desde la columna A, la letra sería incorrecta. → Un caso de prueba con el encabezado en la columna C fija el comportamiento. La especificación lo cubre en el escenario "Letra de columna según el archivo".
- **[Número de errores]** Una fila con todos los campos inválidos genera cinco entradas. → Es el comportamiento pedido, con un máximo fijo de cinco errores de campo por fila.

## Migration Plan

- No hay migración de base de datos. `cargue_masivo.respuesta` es un JSON y acepta los campos nuevos.
- Despliegue: el MID y el MF se publican en la misma ventana. Un MF anterior con el MID nuevo cuenta errores como filas en el balance, por eso no se publican por separado. El plan del MF está en `agora_documentacion/docs/integracion-mid/plans/issue-110/mostrar-columna-valor-rechazo-mf/`.
- Reversión: revertir el MID. Los registros con los campos nuevos quedan con campos adicionales, que el código anterior ignora.

## Open Questions

Ninguna.

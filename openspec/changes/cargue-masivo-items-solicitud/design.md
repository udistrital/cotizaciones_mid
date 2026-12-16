# Design

## Context

La plantilla institucional tiene un título encima del encabezado. El serverless `cargue_archivo_mid_serverless` lee el archivo con `pd.read_excel` sin desplazamiento, toma la primera fila como encabezado y falla antes de procesar filas si no encuentra las columnas. Cambiar la plantilla quedó descartado por ahora. El serverless tampoco puede comparar nombres de catálogo con normalización, ni devolver el motivo de cada fila rechazada, ni los identificadores de los ítems creados. Por eso el procesamiento se hace en el MID.

El MID ya tiene la lógica de alta de un ítem en `services/detalle_solicitud.go` (`Crear`): valida los campos, resuelve la versión en Borrador, inactiva la relación anterior si el identificador coincide, crea el ítem en el CRUD, crea la relación con la versión y recalcula la clasificación. Ver `proposal.md` para el alcance y `specs/cargue-masivo-items-solicitud/spec.md` para los requisitos.

El MID consulta Parámetros con `ParametrosService` (`services/parametros.go`). El catálogo `U_COMERCIO` tiene 63 valores activos. `TIP_NEC_COT` tiene tres: `Bien` (8213), `Servicio` (8214) y `Bienes y servicios` (8215). Los ítems solo aceptan 8213 y 8214.

## Goals / Non-Goals

**Goals:**
- Leer la plantilla tal como la entrega el MF, con el encabezado debajo de un título.
- Validar cada fila con las reglas de la spec, con un motivo por fila rechazada.
- Reutilizar la lógica de alta de `Crear` sin duplicarla.
- Devolver el resultado del lote en la misma petición y registrarlo en el CRUD.

**Non-Goals:**
- Cambiar el serverless, la plantilla o el CRUD.
- Procesar bienes y servicios en hojas separadas.
- Un estado intermedio del lote o un endpoint de fila.
- Generar reportes descargables de los cargues. El resultado se muestra en el portal. Si en el futuro hay un menú de consulta de cargues, tampoco habrá descargas.
- Validar el `enlace_plantilla` contra la plantilla oficial. Se guarda tal como llega (decisión del 16 de diciembre).
- Validar la unidad por tipo. El MF tampoco lo hace.
- Validar el nombre contra un catálogo. El MF lo recomienda, pero no lo exige en el cargue.

## Decisions

**D1. Procesamiento local en el MID.** El MID lee la plantilla, valida y crea los ítems dentro de la petición. Las razones se suman. (a) La plantilla tiene un título sobre el encabezado, y el serverless exige el encabezado en la primera fila. (b) El serverless mapea cada columna por separado: no ve el valor de `Tipo` al validar `Unidad` ni `Nombre`, así que no puede validar catálogos por tipo ni normalizar nombres. (c) El serverless descarta el cuerpo de error de cada fila (`raise_for_status`), así que el motivo no llega, y no devuelve los identificadores de los ítems creados. (d) El serverless no interpreta cantidades con coma decimal; el MID sí. (e) Cada fila del serverless es una llamada HTTP adicional, y la cadena tiene sus propios límites de 60 s en la función y de 29 s en API Gateway. (f) El endpoint de fila del serverless queda expuesto a cualquier origen en la VPN. Alternativa descartada: serverless con cambio de plantilla, que quedó fuera por decisión del usuario.

**D2. Biblioteca de lectura de xlsx.** Se usa `github.com/xuri/excelize/v2` en la versión v2.11.1, licencia BSD-3-Clause. Es compatible con GPLv3, la licencia de los programas de la oficina. Sus dependencias son BSD-3-Clause, MIT, ISC y Apache-2.0, todas compatibles con GPLv3. Alternativa: leer el xlsx con la biblioteca estándar (`archive/zip` y `encoding/xml`). Se descartó porque obliga a implementar y probar la lectura de cadenas compartidas, celdas en línea y variantes de Excel, LibreOffice y Google Sheets, que excelize ya cubre y usan unos 2.800 módulos. Para leer valores crudos no hace falta implementar estilos: el valor almacenado está en la celda y el formato solo afecta a la presentación. Tampoco se usa tealeg/xlsx, cuyo mantenimiento es lento según una comparación de terceros.

**D3. Búsqueda del encabezado.** El MID busca la fila que contiene las cinco columnas, en las primeras 50 filas. Eso cubre el título de la plantilla y deja un límite para archivos sin encabezado. Alternativa: buscar en todas las filas. Se descartó para acotar el costo de lectura.

**D4. Normalización.** Se pasa a mayúsculas, se quitan tildes con descomposición Unicode, y se eliminan todos los espacios. Ningún otro carácter cambia. La comparación se hace contra una tabla en memoria, construida una vez por lote con los nombres de `U_COMERCIO` y `TIP_NEC_COT`. Si dos nombres normalizados coinciden, el lote se rechaza con 502 y un mensaje de catálogo inconsistente, porque no hay forma de decidir cuál es el correcto.

**D5. Cantidad con aritmética decimal exacta.** Las celdas numéricas se leen con la opción `RawCellValue` de excelize, que devuelve el valor almacenado y no el texto con formato. Las celdas de texto se interpretan como texto. El texto se convierte con aritmética decimal, sin flotantes, para que el redondeo sea exacto. El redondeo es mitad hacia arriba a dos decimales. La validación de dígitos enteros (12) y de signo se hace después del redondeo. El MID acepta el valor redondeado como número, así que `validarCantidad` no cambia.

**D6. Alta por lote en lugar de HTTP por fila.** Se extrae de `Crear` una función interna (`altaItem`) que recibe la versión ya resuelta, el maestro, el identificador asignado y el tipo de registro. Solo `Crear` la usa. El cargue llama a `crearItem` y a `relacionarItemConReintentos` por separado, porque cada fallo tiene tratamiento propio (ver D9). El alta manual no cambia su contrato HTTP. El cargue resuelve la versión una sola vez por lote.

**D7. Identificador de ítem en el servidor.** Cada fila recibe `DetSolicitudCotizacionId` como el máximo de la solicitud más uno, calculado con `maximoDetSolicitudCotizacionId` de `services/solicitud_maximo.go`, que se actualiza después de cada alta dentro del lote.

**D8. Recálculo de clasificación una vez por lote.** `Crear` recalcula la clasificación en cada alta. El lote lo hace una vez al terminar, con los ítems activos de la versión. Así se evita un costo por fila que el serverless obligaba a pagar.

**D9. Filas independientes.** Una fila rechazada no detiene el lote. Tampoco lo detiene una fila cuya escritura falla: el ítem no se reintenta y la fila va a `Erróneos` con el motivo "no fue posible registrar el ítem". La relación con la versión se reintenta hasta tres intentos en total, consultando antes de cada reintento si la relación activa ya existe; si los tres fallan, la fila va a `Erróneos` con el motivo "no fue posible relacionar el ítem con la versión". No hay transacción entre filas, así que un ítem creado cuya relación falla queda sin relación. El registro en `cargue_masivo` se reintenta hasta tres intentos en total; si los tres fallan, el MID responde `502` con el resumen completo.

**D10. Registro del resultado.** El registro en `cargue_masivo` se escribe al terminar el lote, con `CargadoPorTerceroId = persona_id`, los totales y `respuesta` con la forma descrita en D14. `persona_id` equivale a `cargado_por_tercero_id`, según confirmó el usuario.

**D11. Respuestas.** 201 si todas las filas se crearon. 206 si alguna fila se rechazó. 400 si el archivo no se pudo leer o no tiene encabezado o filas de datos, sin crear ítems ni registro. 404 y 409 según la spec. 502 si Parámetros o el CRUD fallan antes de crear ítems, o si el registro falla después de crearlos.

**D12. Duración.** La llamada es síncrona. Su duración depende del número de filas, del tiempo de cada alta en el CRUD y del tiempo de lectura del archivo. El tope de filas que valida el MF se fija después de medir el procesamiento local (tarea 10.3). Se asume el límite por defecto de 29 s de API Gateway en la ruta MF→MID. Ese supuesto no está verificado: la prueba dedicada en EC2 queda fuera de alcance por ahora. Para dejar margen, la meta es que un lote termine en menos de 25 s, y el tope de filas se fija para cumplirla con la medición de la tarea 10.3.

**D13. Enlace de la plantilla.** El cuerpo del cargue incluye `enlace_plantilla`, el enlace de la plantilla descargada por el MF. El MID lo exige como texto no vacío y lo guarda en `cargue_masivo.enlace_plantilla` (`text`, nullable en el CRUD), sin descargar la plantilla ni validarla. Si el cargue pasa el procedimiento, se asume que el enlace corresponde a la plantilla usada (decisión del 16 de diciembre). El MID no descarga la plantilla, porque la descarga es responsabilidad del MF.

**D14. Forma de la respuesta del lote.** El MID devuelve y guarda en `cargue_masivo.respuesta` la misma forma, dentro de `Data`:

```
"Correctos": [{ "Idx": 1, "DetSolicitudCotizacionId": 7, "HistDetSolicitudCotizacionId": 301 }],
"Erróneos":  [{ "Idx": 3, "Error": "Unidad de medida no encontrada en U_COMERCIO" }]
```

- `Idx` es el número de fila de la hoja tal como la ve el usuario en Excel, contando título y encabezado. No es el índice de datos de pandas, que usa el serverless de Sísifo.
- `DetSolicitudCotizacionId` es el identificador que el MF muestra en pantalla. Lo asigna el MID como máximo de la solicitud más uno (D7).
- `HistDetSolicitudCotizacionId` es el identificador del ítem en el sistema.

La forma de `Correctos` y `Erróneos` sigue el consumo de Sísifo en `plan_anual_auditoria_mf`, con esta diferencia: en Sísifo `Correctos` es una lista de números de fila, y aquí es una lista de objetos para llevar los identificadores.

## Risks / Trade-offs

- **[Ítems creados sin registro]** Si el MID falla después de crear ítems y antes de escribir `cargue_masivo`, quedan ítems sin registro. → Se responde 502 cuando el registro falla. Si el proceso cae, no hay respaldo. Se acepta por la falta de transacciones del CRUD.
- **[Lote lento]** Un archivo grande puede superar el tiempo que la ruta MF→MID tolera. Se asume el límite de 29 s de API Gateway, sin verificar. → El tope de filas se fija para que un lote termine en menos de 25 s, según la medición de la tarea 10.3.
- **[Ítem creado con respuesta perdida]** Si el CRUD confirma la escritura del ítem y la respuesta se pierde, el MID reporta la fila como fallida con el motivo "no fue posible registrar el ítem", pero el ítem queda activo y no aparece en `Correctos`. El ítem no se reintenta, así que no hay verificación. Riesgo documentado, sin tratamiento por ahora.
- **[Colisión de nombres normalizados]** Dos valores de catálogo podrían coincidir después de normalizar. → Se detecta al cargar la tabla y se responde 502. Hoy no hay colisiones en `U_COMERCIO` ni en `TIP_NEC_COT`, verificado el 16 de diciembre.
- **[Texto libre en Nombre]** El cargue acepta nombres fuera de catálogo. → Decisión del usuario. El MF muestra esos valores en la lista y en el combo de edición.
- **[Cantidad ambigua]** `100,000` se interpreta como 100. → Decisión del usuario. Se documenta en la spec y en la guía de la plantilla.
- **[Cancelación por cierre de la conexión]** Los controladores pasan `c.Ctx.Request.Context()` a todas las llamadas del CRUD, y el MID no configura timeouts propios. Si la conexión se cierra antes de terminar el lote (por ejemplo, por el corte de 29 s asumido), las llamadas pendientes se cancelan. Resultado posible: ítems creados a medias, sin registro en `cargue_masivo` y sin respuesta al MF. → Decisión pendiente (ver Open Questions).
- **[Biblioteca de xlsx]** Dependencia nueva. Su licencia (BSD-3-Clause) y las de sus dependencias son compatibles con GPLv3 (D2). Su versión se fija en `go.mod`.

## Migration Plan

1. Quitar `COTIZACIONES_REGISTRO_CARGUE_MASIVO` de `.env` y verificar que no queda referencia.
2. Agregar `github.com/xuri/excelize/v2` v2.11.1 y verificar que `go build ./...` pasa.
3. Desplegar el MID. Ningún cliente existente cambia.
4. Desplegar el MF con el cargue habilitado. Antes de su despliegue, el MF conserva la simulación.
5. Rollback: revertir el MID. Los ítems creados por cargue se conservan y se identifican por `tipo_registro = CARGUE_MASIVO`.

## Open Questions

- Biblioteca de xlsx: resuelta (D2), excelize v2.11.1.
- **Política ante el corte de tiempo (pendiente de decisión).** Opciones: (1) limitar filas hasta que el lote quede por debajo de 25 s, según la medición, y ejecutar el lote con un contexto propio, de modo que termine aunque el cliente se desconecte; (2) además, un tope de tiempo en el MID que detenga el lote con margen, marque las filas no procesadas y responda `206`. La opción 2 no depende de la medición, pero cambia la spec con un resultado parcial por tiempo.
- Tope de filas (D12), después de medir.
- Tiempo máximo entre MF y MID (D12). Límite supuesto de 29 s de API Gateway, sin verificar (ver la sección siguiente).
- **Respaldo en logs si el registro del lote falla (pendiente).** Si el registro en `cargue_masivo` falla después de crear ítems, el MID escribiría el resumen completo en su log de error. Esto solo es respaldo si los logs se conservan fuera del contenedor. Falta confirmar con el equipo de infraestructura si eso aplica.

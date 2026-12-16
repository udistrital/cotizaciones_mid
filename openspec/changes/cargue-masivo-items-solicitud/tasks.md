# Tasks

Cada grupo escribe primero sus pruebas y confirma que fallan por ausencia de la función. Las pruebas nuevas llevan el comentario marcador de prueba pendiente, y ese comentario se retira cuando la prueba pasa.

## 1. Configuración y dependencias

- [x] 1.1 Quitar `COTIZACIONES_REGISTRO_CARGUE_MASIVO` de `.env` y verificar con `grep` que no queda referencia en `conf/`, `.env.example` ni en el código (design: Migration Plan, paso 1).
- [x] 1.2 Agregar `github.com/xuri/excelize/v2` v2.11.1 a `go.mod` (design: D2), verificar con `go list -m -json` que la licencia es BSD-3-Clause y confirmar que `go build ./...` pasa.

## 2. Normalización y cantidad

- [x] 2.1 Escribir pruebas de normalización de nombres: `MéTRo` coincide con `METRO`, `QUILO` no coincide con `KILO`, `PALÉ/ESTIBA` coincide con `PALÉ / ESTIBA`, `PALE-ESTIBA` no coincide con `PALE / ESTIBA` (spec: Normalización de los valores de catálogo). Confirmar que fallan.
- [x] 2.2 Implementar la normalización (design: D4) y verificar que 2.1 pasa.
- [x] 2.3 Escribir pruebas de cantidad con los ejemplos de la spec: `100 000`, `10 0000`, `454,00`, `100,000`, `454,005`, `1.234,50`, `0,001`, `0`, `-5`, `diez`, celda vacía, número en celda, `1234567890123` (rechazado) y más de 12 dígitos enteros. Confirmar que fallan.
- [x] 2.4 Implementar el parseo de cantidad con aritmética decimal exacta (design: D5) y verificar que 2.3 pasa.
- [x] 2.5 Escribir prueba de detección de colisión: dos valores que normalizan igual producen 502 (design: D4). Confirmar que falla, implementar y verificar que pasa.

## 3. Lectura de la plantilla

- [x] 3.1 Escribir pruebas de lectura con un xlsx de título más encabezado en la fila 2, datos debajo, filas vacías ignoradas (spec: Lectura de la plantilla). Confirmar que fallan.
- [x] 3.2 Escribir pruebas de error: columnas faltantes dentro de las primeras 50 filas, archivo sin filas de datos y contenido que no es xlsx. Cada caso responde `400` y no crea ítems. Confirmar que fallan.
- [x] 3.3 Implementar la lectura y la búsqueda del encabezado (design: D3) y verificar que 3.1 y 3.2 pasan.

## 4. Catálogos

- [x] 4.1 Escribir pruebas del catálogo de Parámetros: `U_COMERCIO` y `TIP_NEC_COT` se cargan una vez por lote, `Bienes y servicios` no es válido para un ítem, y si Parámetros falla el lote responde `502` sin crear ítems (spec: Validación del tipo y de la unidad). Confirmar que fallan.
- [x] 4.2 Implementar la carga de catálogos con `ParametrosService` y verificar que 4.1 pasa.

## 5. Validación de filas

- [x] 5.1 Escribir pruebas de validación de `Nombre` (texto libre no nulo, vacío o solo con espacios rechazado, más de 300 caracteres rechazado, `Monitor 27 IPS` aceptado fuera de catálogo) y de `Descripción` (14 caracteres rechazados). Confirmar que fallan (spec: Validación del nombre y de la descripción).
- [x] 5.2 Implementar la validación de filas que reúna las reglas de los grupos 2 a 5 y verificar que 5.1 pasa, con un motivo por fila rechazada.

## 6. Alta de ítems por lote

- [x] 6.1 Escribir una prueba que verifica que el alta manual de `Crear` sigue igual después de extraer la función interna (design: D6). Confirmar que pasa antes de la extracción y que sigue pasando después.
- [x] 6.2 Extraer la función interna de alta de `Crear` sin cambiar su comportamiento, y verificar que las pruebas existentes de `services/detalle_solicitud_*_test.go` siguen en verde.
- [x] 6.3 Escribir pruebas del alta por lote: `tipo_registro` es `CARGUE_MASIVO`, `DetSolicitudCotizacionId` es el máximo más uno y crece dentro del lote, la clasificación se recalcula una vez al terminar, y una fila rechazada no detiene las demás (spec: Alta de los ítems válidos, design: D7, D8, D9). Confirmar que fallan.
- [x] 6.4 Implementar el alta por lote sobre la función interna y verificar que 6.3 pasa.
- [ ] 6.6 Escribir prueba de fila con fallo de escritura del ítem: la fila va a `Erróneos` con el motivo "no fue posible registrar el ítem", el ítem no se reintenta y el lote sigue (spec: Fallo al escribir el ítem). Confirmar que falla, implementar y verificar que pasa.
- [ ] 6.7 Escribir prueba de relación con fallo: consulta antes de cada reintento si la relación activa ya existe, reintenta hasta tres intentos en total; si los tres fallan, la fila va a `Erróneos` con el motivo "no fue posible relacionar el ítem con la versión" (spec: Fallo al relacionar el ítem). Confirmar que falla, implementar y verificar que pasa.
- [x] 6.5 Escribir pruebas de respuesta: lote completo responde `201`, lote con filas rechazadas responde `206`, y versión fuera de Borrador a mitad del lote rechaza las filas restantes (spec: Alta de los ítems válidos). Confirmar que fallan, implementar y verificar que pasan.

## 7. Registro del resultado

- [ ] 7.1 Escribir pruebas del registro en `cargue_masivo`: `CargadoPorTerceroId` es `persona_id`, `enlace_plantilla` se guarda tal como llega, `respuesta` tiene la forma de D14 (`Correctos` con `Idx`, `DetSolicitudCotizacionId` y `HistDetSolicitudCotizacionId`; `Erróneos` con `Idx` y `Error`), y se escribe una sola vez (spec: Registro del resultado, Enlace de la plantilla). Confirmar que fallan.
- [ ] 7.2 Escribir prueba de fallo del registro después de crear ítems: tres intentos fallidos en `cargue_masivo` responden `502` con el resumen completo y el aviso de no registrado (spec: Fallo al registrar). Confirmar que falla.
- [ ] 7.3 Implementar el registro con hasta tres intentos y verificar que 7.1 y 7.2 pasan.
- [ ] 7.4 Escribir prueba de reintento exitoso: si el segundo intento confirma, el lote responde según su resultado y el registro queda escrito una sola vez (spec: Reintento del registro). Confirmar que falla, implementar y verificar que pasa.

## 8. Endpoint y documentación

- [ ] 8.1 Escribir pruebas del controlador: `{id}` no positivo responde `400`, `base64data` ausente responde `400`, `enlace_plantilla` ausente o vacío responde `400`, `UsuarioCreacionId` no positivo responde `400`, versión inexistente responde `404`, y versión fuera de Borrador responde `409` (spec: Identificadores y precondiciones, Enlace de la plantilla, Estado de la versión). Confirmar que fallan.
- [ ] 8.2 Implementar el controlador, registrar `POST /v1/solicitud/:id/detalle/cargue-masivo` en `routers/router.go` y verificar que 8.1 pasa.
- [ ] 8.3 Documentar el endpoint con anotaciones de Swagger y regenerar `routers/commentsRouter.go`. Verificar que aparece la ruta nueva.

## 9. Verificación

- [ ] 9.1 Ejecutar `go test ./...`, `go vet ./...` y `go build ./...` en `cotizaciones_mid` y verificar que todo pasa sin advertencias.
- [ ] 9.2 Ejecutar `openspec validate cargue-masivo-items-solicitud --strict` y verificar que pasa.

## 10. Verificación en vivo

- [ ] 10.1 Con el CRUD local en 8085 y Parámetros de pruebas, cargar los archivos `test_01` a `test_11` de `agora_documentacion:docs/integracion-mid/commentarios/verificacion/verificacion_16-12-2026-01/` contra el MID. Comparar cada respuesta con `casos.json` de esa carpeta (código HTTP, `Correctos`, `Erróneos` y motivos). Verificar que los ítems válidos y el registro en `cargue_masivo` existen. Registrar el resultado en `agora_documentacion:docs/integracion-mid/commentarios/verificacion/`.
- [ ] 10.2 Restaurar los registros creados durante la verificación en vivo y anotar la restauración en el mismo registro (política de datos de la documentación).
- [ ] 10.3 Medir el tiempo de un lote de 50 filas válidas y el tiempo por fila. Registrar los valores en el registro de verificación para fijar el tope de filas del MF (design: D12).

## Workflow follow-up

- Archivar el change después de la revisión del equipo.

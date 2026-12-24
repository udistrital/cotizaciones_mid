# Tasks

Precondición satisfecha: el CRUD tiene implementado y verificado
`GET /v1/solicitudes-cotizacion/listado-versiones`, con modos `prioritaria` y
`estados`, envelope, filtros, paginación y errores documentados. Ver
`agora_documentacion:docs/integracion-mid/commentarios/verificacion/verificacion_24-12-2026-01.md`.
Las tareas siguientes implementan y validan el consumo desde el MID; siguen
pendientes.

## 1. Listado de versiones

- [x] 1.1 Reemplazar la lectura de `estado` por el parsing de `estados` como IDs positivos separados por `|`; añadir pruebas del controlador para varios IDs, valores vacíos/no numéricos/no positivos y ausencia de llamada al servicio ante entrada inválida.
- [x] 1.2 Implementar en el servicio la resolución de `MODIFICANDO_SOL_COT` y `EN_REVISION_ORD_COT`, y consumir el endpoint especializado del CRUD con filtros tipados; verificar con pruebas del servicio los parámetros enviados, el mapeo de filas y el total/página recibidos.
- [x] 1.3 Añadir pruebas del intercambio HTTP con el CRUD para modo prioritario, filtro `estados` directo, ID sin coincidencias, respuesta de integridad por más de una versión prioritaria, errores de transporte/decodificación y ausencia de fallback en modo `estados`.
- [x] 1.4 Actualizar la documentación de los endpoints de solicitante y encargado para documentar `estados`, los IDs numéricos, la paginación por versiones y el comportamiento del parámetro legado; verificar que la especificación API generada o documentada coincide con el contrato.

## 2. Estado y actualización de modificaciones

- [x] 2.1 Crear versiones de modificación e historial en `MODIFICANDO_SOL_COT`, y detectar como abiertas las versiones activas no vigentes en `MODIFICANDO_SOL_COT` o `EN_REVISION_ORD_COT`; añadir pruebas de apertura, conflicto por cada estado y datos duplicados.
- [x] 2.2 Permitir el `PUT` de una versión activa no vigente en `MODIFICANDO_SOL_COT` conservando su estado y `RegistroActual`; probar edición exitosa, rechazo de versión vigente en Modificando y rechazo de estados no editables, sin regresiones en Borrador.
- [x] 2.3 Cubrir el resultado remoto desconocido del `POST` inicial de modificación: comprobar que se devuelve `502`, no se reintenta a ciegas ni se hace una compensación sin ID, y que un intento posterior detecta la modificación abierta si el CRUD sí la creó.

## 3. Operaciones individuales de ítems

- [x] 3.1 Permitir crear, actualizar y eliminar ítems en versiones activas no vigentes en `MODIFICANDO_SOL_COT`, manteniendo las reglas de relaciones compartidas; añadir pruebas de las tres operaciones y de rechazo en `EN_REVISION_ORD_COT`.
- [x] 3.2 Verificar que el cargue masivo continúa rechazando modificaciones antes de leer o procesar el archivo, y mantener sus pruebas de regresión.

## 4. Integración y validación

- [x] 4.1 Verificar el contrato conjunto con `cotizaciones_crud` —ruta, nombres de parámetros, envelope, total, selección antes de paginar y código de integridad— usando pruebas de integración o un servidor HTTP de prueba; confirmar filtros de solicitante por creador del maestro y de encargado después de seleccionar la versión.
- [x] 4.2 Ejecutar `go test ./services ./controllers` y validar el cambio con `openspec validate --change "listado-versiones-solicitud-cotizacion"`; resolver cualquier fallo antes de considerar el cambio listo.

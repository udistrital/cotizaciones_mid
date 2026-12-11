# Tasks

Cada grupo sigue el mismo orden: escribir primero las pruebas del comportamiento del grupo, confirmar que fallan por la razón esperada, implementar lo mínimo para que pasen, y ejecutar la suite completa. Las pruebas de intercambio HTTP usan un CRUD simulado con `httptest`, según `specs/`. Verificar cada grupo antes de avanzar.

## 1. Catálogo de clasificación por código

- [x] 1.1 Escribir pruebas de resolución por código dentro de `TIP_NEC_COT`, con el mismo patrón de `BORRADOR`: `BIEN`, `SERVICIO` y `BIENES_SERVICIOS` devuelven su Id; un código inexistente responde `500` sin escribir en el CRUD; Parámetros no disponible responde `502` sin escribir. Verificar: fallan antes de implementar. (Verificado: 4 pruebas fallaron por aserción antes de implementar.)
- [x] 1.2 Implementar la resolución de los tres códigos con `ParametroResolver.ResolverPorCodigo`, sin Ids fijos en el código. Verificar: las pruebas de 1.1 pasan y `go test ./services/...` pasa. (Verificado: `go test ./services/... -count=1` en verde.)

## 2. Valor provisional de `tipo_registro`

- [x] 2.1 Escribir pruebas de configuración: sin variables, `RegistroManual` es 1 y `RegistroCargueMasivo` es 2; una variable con valor cero o negativo impide el arranque. Verificar: fallan antes de implementar. (Verificado: 3 pruebas fallaron por aserción antes de implementar.)
- [x] 2.2 Implementar la carga de los dos valores provisionales: variables en `.env.example` marcadas como `PROVISIONAL`, claves en `conf/app.conf` con `${VAR}`, valores por defecto en código y validación de arranque. Verificar: las pruebas de 2.1 pasan y `go test ./config/...` pasa. (Verificado: arranque con `COTIZACIONES_REGISTRO_MANUAL=0` termina con código 1 y mensaje de configuración; sin variables el servidor sigue en ejecución.)

## 3. Resolución de la versión y del ítem en el servicio de ítems

- [x] 3.1 Escribir pruebas con CRUD simulado: `{id}` inexistente responde `404`; una versión inactiva responde `404`; un maestro inactivo responde `404`; una versión activa con `RegistroActual=false` se acepta para lectura; una versión activa con `RegistroActual=false` en Borrador se acepta para escritura; una versión activa fuera de Borrador responde `409` en escritura; un `{detalleId}` sin relación activa desde `{id}` responde `404`; un identificador no positivo responde `400`; un CRUD que no responde responde `502`. Verificar: fallan antes de implementar.
- [x] 3.2 Implementar `resolverVersion` y `buscarRelActivo` en `services/detalle_solicitud.go`. Reutilizar `resolverBorrador` y `verificarMaestroActivo` de #92 sin modificarlos, y no llamar a `cargarVersionPorID`. Verificar: las pruebas de 3.1 pasan y `go test ./services/...` pasa.

## 4. Cancelación de llamadas al CRUD

- [x] 4.1 Escribir pruebas con CRUD simulado: si el cliente cancela la petición mientras la llamada está en curso, el MID no escribe después de la cancelación y no responde al cliente cancelado. Verificar: fallan antes de implementar.
- [x] 4.2 Implementar la propagación del contexto de la petición a todas las llamadas de los services nuevos. Verificar: las pruebas de 4.1 pasan.

## 5. Clasificación de la versión

- [x] 5.1 Escribir pruebas de la regla de clasificación: sin ítems, NULL; solo bien, Id de `BIEN`; solo servicio, Id de `SERVICIO`; mezcla, Id de `BIENES_SERVICIOS`. Verificar: fallan antes de implementar.
- [x] 5.2 Implementar la regla como función pura sobre la lista de ítems activos, con los Ids resueltos en 1.2. Documentarla según la skill `inline-documentation`. Verificar: las pruebas de 5.1 pasan.
- [x] 5.3 Escribir pruebas del recálculo con CRUD simulado: lee los ítems activos, lee la versión, escribe `TipoBienServicioId` con el objeto completo; un fallo del `PUT` responde `502`; un cambio de `FechaModificacion` entre lectura y escritura repite la lectura una vez y, si vuelve a cambiar, responde `409` sin escribir. Verificar: fallan antes de implementar.
- [x] 5.4 Implementar `services/clasificacion.go` con el recálculo y el control de concurrencia de `design.md`, decisión 5. Documentarlo. Verificar: las pruebas de 5.3 pasan.

## 6. Validación del cuerpo de los ítems

- [x] 6.1 Escribir pruebas de validación del `POST` y del `PUT`: `TipoBienServicioId` distinto del Id de `BIEN` o de `SERVICIO` responde `400` sin consultar el CRUD; `Cantidad` cero, negativa o con más de 12 dígitos enteros o 2 decimales responde `400`; `UnidadMedidaId` inexistente en Parámetros responde `400`; `DetSolicitudCotizacionId` ausente o no positivo responde `400` en el `POST`; un campo desconocido responde `400`. Verificar: fallan antes de implementar. (Verificado: 9 de 10 pruebas fallaron por aserción antes de implementar. La de límite de cantidad pasó con el stub hasta que se le agregó la comprobación del valor; no se volvió a correr contra el stub.)
- [x] 6.2 Implementar `models/detalle_solicitud.go` y la validación en `services/detalle_solicitud.go`. Documentarlos. Verificar: las pruebas de 6.1 pasan. (Verificado: `go test ./services/ -run Validar -count=1` en verde, 10 funciones de prueba con sus subpruebas.)

## 7. Consulta de ítems (GET)

- [x] 7.1 Escribir pruebas de la consulta con CRUD simulado: una versión con dos ítems activos responde `200` con los dos; sin ítems responde lista vacía; un ítem con relación inactiva no aparece; una versión activa no vigente y no Borrador responde `200`; dos relaciones activas con el mismo identificador responden `409`; una versión inexistente responde `404`. Verificar: fallan antes de implementar. (Verificado: las 7 pruebas fallaron por aserción antes de implementar; la de lista vacía pasó hasta que se le exigió `[]` en vez de `nil`. La de CRUD caído cubre el 502 de la documentación.)
- [x] 7.2 Implementar `Listar`, `DetalleSolicitudController.GetAll` con `@router /solicitud/:id/detalle [get]`, y el registro en `routers/router.go` con `NSInclude`. Documentar con anotaciones Swagger los códigos 200, 400, 404, 409 y 502. Verificar: las pruebas de 7.1 pasan y `go vet ./...` pasa. (Verificado: `go vet ./...` y `go test ./... -count=1` en verde; con el binario levantado, `GET /v1/solicitud/abc/detalle` responde 400 y `GET /v1/solicitud/5/detalle` con el CRUD caído responde 502. Las rutas se regeneraron con `bee generate routers`.)

## 8. Registro de un ítem (POST)

- [x] 8.1 Escribir pruebas del `POST` con CRUD simulado: el registro crea el ítem con `registro_actual=true`, `tipo_registro` igual al valor provisional de `RegistroManual`, y la relación con la versión; un identificador ya activo en la versión inactiva solo la relación anterior y no modifica el ítem anterior; el mismo identificador en otra solicitud se acepta; una versión fuera de Borrador responde `409` sin escribir; un fallo al crear la relación responde `502`; después de la escritura se recalcula la clasificación. Verificar: fallan antes de implementar. (Verificado: las 7 pruebas fallaron por aserción antes de implementar.)
- [x] 8.2 Implementar `Crear` y `DetalleSolicitudController.Post` con `@router /solicitud/:id/detalle [post]`, con la secuencia de la decisión 8 de `design.md`. Documentar y anotar los códigos Swagger. Verificar: las pruebas de 8.1 pasan. (Verificado: `go test ./services/... -count=1` y `go vet ./...` en verde; con el binario levantado, el POST responde 400 para un cuerpo inválido y 502 con Parámetros caído.)

## 9. Edición de un ítem (PUT)

- [x] 9.1 Escribir pruebas del `PUT` con CRUD simulado: actualiza el ítem en su lugar, sin crear ítems ni relaciones; no cambia `tipo_registro`; un ítem con relación activa con otra versión responde `409` sin escribir; sin relación con la versión responde `404`; una versión fuera de Borrador responde `409`; la clasificación se recalcula. Verificar: fallan antes de implementar. (Verificado: las 7 pruebas fallaron por aserción antes de implementar.)
- [x] 9.2 Implementar `Actualizar` y `DetalleSolicitudController.Put` con `@router /solicitud/:id/detalle/:detalleId [put]`. Documentar y anotar los códigos Swagger. Verificar: las pruebas de 9.1 pasan. (Verificado: `go test ./... -count=1` y `go vet ./...` en verde; la ruta `PUT /solicitud/:id/detalle/:detalleId` quedó en `routers/commentsRouter.go` tras `bee generate routers`.)

## 10. Eliminación de un ítem (DELETE)

- [x] 10.1 Escribir pruebas del `DELETE` con CRUD simulado: inactiva la relación; inactiva el ítem solo si ninguna otra versión activa lo usa; un ítem compartido queda activo; un `DELETE` sin relación activa responde `404` sin escribir; una versión fuera de Borrador responde `409`; la clasificación se recalcula. Verificar: fallan antes de implementar. (Verificado: las 5 pruebas fallaron por aserción antes de implementar.)
- [x] 10.2 Implementar `Eliminar` y `DetalleSolicitudController.Delete` con `@router /solicitud/:id/detalle/:detalleId [delete]`. Documentar y anotar los códigos Swagger. Verificar: las pruebas de 10.1 pasan. (Verificado: `go test ./... -count=1` en verde; la ruta `DELETE /solicitud/:id/detalle/:detalleId` quedó en `routers/commentsRouter.go`.)

## 11. Reintentos tras resultado desconocido

- [x] 11.1 Escribir pruebas con CRUD simulado que no responde en la escritura: un `POST` que falló después de crear el ítem y se repite con el mismo identificador deja una sola relación activa; un `DELETE` repetido responde `404`. Verificar: fallan antes de implementar. (Verificado: las 2 pruebas pasaron sin cambios de código, porque la conducta sale del diseño actual. Una mutación temporal que agrega un reintento automático en `Crear` hace fallar la prueba del POST, y al revertirla vuelve a pasar. El criterio de fallar antes de implementar no se cumple y queda informado.)
- [x] 11.2 Implementar lo que haga falta para que las pruebas de 11.1 pasan, sin reintentos automáticos dentro del MID. Verificar: las pruebas pasan. (Verificado: no se necesitó código nuevo. Las pruebas de 11.1 pasan y el MID no reintenta escrituras automáticamente.)

## 12. Integración y verificación final

- [x] 12.1 Ejecutar `go build ./...`, `go vet ./...` y `go test ./... -count=1` en `cotizaciones_mid`. Verificar: todo pasa, y cualquier fallo ajeno se informa por nombre. (Verificado: `go build ./...`, `go vet ./...`, `gofmt -l .` sin salida y `go test ./... -count=1` en verde, sin fallos ajenos.)
- [x] 12.2 Verificación en vivo contra el CRUD local, en el puerto que confirme el usuario (`.env.example` del HEAD define 8082; el usuario indicó 8085). Con datos propios: crear un ítem, editarlo sin crear historial, reemplazarlo con el mismo `DetSolicitudCotizacionId`, eliminarlo, cambiar la clasificación entre bien, servicio y mixta, probar `404` con un `hist_mst` inexistente y escribir sobre una modificación en Borrador. Verificar: los resultados se registran en `agora_documentacion:docs/integracion-mid/commentarios/verificacion/` con fecha nueva. (Verificado en vivo el 11 de diciembre contra el CRUD en `localhost:8085`: registro, edición sin historial, reemplazo, eliminación, consulta, clasificación bien/servicio/mixta/NULL, 404 con versión inexistente y escritura sobre una modificación en Borrador. Registro en `commentarios/verificacion/verificacion_11-12-2026.md`.)
- [x] 12.3 Restaurar los registros modificados durante la verificación y anotar cada restauración, según la regla de datos de `ENTRYPOINT.md`. Verificar: el conteo de filas de las tablas tocadas coincide con la línea base registrada antes de la prueba. (Verificado: los registros de la verificación se borraron por id y los conteos de las cinco tablas volvieron a 0, igual que la línea base. Anotado en `verificacion_11-12-2026.md`.)

## 13. Máximo de identificadores de ítem en la recarga de la solicitud

- [x] 13.1 Escribir pruebas con CRUD simulado de `GET /v1/solicitud/{id}`: `Data.MaxDetSolicitudCotizacionId` es el mayor `det_solicitud_cotizacion_id` de la solicitud, incluidos los ítems con relación inactiva y los de otras versiones; sin ítems vale `0`; los ítems de otra solicitud no cuentan; un CRUD que no responde a la consulta de identificadores responde `502`. Verificar: fallan antes de implementar. (Verificado: 6 pruebas fallaron por aserción antes de implementar: campo ausente o ausencia de error.)
- [x] 13.2 Implementar el cálculo en la recarga: lectura de los `hist_det` por `mst_solicitud_cotizacion_id` del maestro de la versión y máximo de `det_solicitud_cotizacion_id`. Incluir el valor en `Data`. Documentar con `inline-documentation` y anotar la respuesta en Swagger. Verificar: las pruebas de 13.1 pasan, y `go vet ./...` y `go test ./... -count=1` pasan. Visto bueno de los encargados de #92 registrado en la decisión 10 de `design.md`. (Verificado: `go vet ./...` y `go test ./... -count=1` en verde; las 6 pruebas de 13.1 pasan y ninguna prueba de #92 cambió.)
- [x] 13.3 Verificación en vivo contra el CRUD local (`localhost:8085`): una solicitud de prueba con ítems registrados, uno de ellos eliminado; `GET /v1/solicitud/{hist_mst_id}` devuelve el máximo esperado. Verificación: resultados en `agora_documentacion:docs/integracion-mid/commentarios/verificacion/` con fecha nueva; registros restaurados y conteos contra la línea base. (Verificado el 11 de diciembre en `commentarios/verificacion/verificacion_11-12-2026-02.md`: máximo 3 con ítem eliminado, ítem de otra solicitud no cuenta, conteos restaurados a 0.)

## 14. Corrección de #92 (condicionada; no iniciar sin verificación con encargados)

Esta etapa cambia código que pertenece a otro desarrollador. No se inicia hasta que los encargados de #92 confirmen el comportamiento de `specs/solicitud-cotizacion/spec.md` (requisitos MODIFIED y ADDED).

- [x] 14.1 Confirmar con los encargados de #92 el comportamiento de versiones no vigentes, de `RegistroActual` y del control de concurrencia. Verificación: visto bueno registrado el 11 de diciembre de 2026 en `design.md`, decisión 9, con responsable RANDRESS23. Si el comportamiento cambia, revisar la spec antes de continuar.
- [x] 14.2 Escribir pruebas de los escenarios MODIFIED y ADDED de `solicitud-cotizacion` para `GET`, `PUT` y control de concurrencia. Verificar: fallan antes de implementar. (Verificado: 8 pruebas en `services/solicitud_vigencia_test.go` fallaron por aserción antes de implementar.)
- [x] 14.3 Implementar la corrección en `cargarVersionPorID` y `Actualizar`, y el control de concurrencia de `design.md`, decisión 5. Actualizar las pruebas de #92 que fijaban el comportamiento anterior, y anotar cada una en el mensaje del commit. Verificar: las pruebas de 14.2 pasan, `go test ./services/... ./controllers/...` pasa y la verificación de 12.2 se repite para `GET` y `PUT` de la versión. (Verificado el 11 de diciembre en `commentarios/verificacion/verificacion_11-12-2026-02.md`: GET 200 y PUT 200 en versión no vigente con `RegistroActual` conservado; GET y PUT 404 en versión inactiva. La concurrencia se verifica con las pruebas de `services/solicitud_vigencia_test.go`.)

## 15. `tipo_registro` como valor libre (último grupo, después de la validación final)

- [x] 15.1 Confirmar con el usuario los valores reales de `tipo_registro` para registro manual y cargue masivo, y la forma en que se guardan (código de Parámetros o valor derivado). Verificar: decisión 1 de `design.md` actualizada con esos datos. (Verificado el 11 de diciembre: el usuario confirmó los códigos `REGISTRO_MANUAL` y `CARGUE_MASIVO`, guardados directo como texto; decisión 1 de `design.md` actualizada.)
- [x] 15.2 Escribir pruebas: el POST envía `TipoRegistro` con el valor `REGISTRO_MANUAL` sin consultar Parámetros, y el arranque no exige claves de `tipo_registro`. Verificar: fallan antes de implementar. (Verificado: la prueba `TestCrearTipoRegistroEsREGISTRO_MANUAL` falló por aserción (`TipoRegistro = 3`) y `TestCodigosTipoRegistro` falló por constantes ausentes, antes de implementar.)
- [x] 15.3 Implementar `REGISTRO_MANUAL` como constante en el POST. Quitar `RegistroManual`, `RegistroCargueMasivo` de `conf/app.conf`, las variables de `.env.example` y la validación de arranque de esos valores. Verificar: las pruebas de 15.2 pasan, `go test ./... -count=1` pasa, y la verificación en vivo de 12.2 se repite solo para el registro de un ítem nuevo. (Verificado el 11 de diciembre: `go vet` y `go test ./...` en verde; el MID arranca sin variables de registro; un ítem nuevo se guarda con `REGISTRO_MANUAL` en `hist_det_solicitud_cotizacion.tipo_registro`; registros restaurados, conteos en 0.)

## Workflow follow-up

- Confirmar con el usuario dos veces, en mensajes separados, cada operación de Git (rama, commit, PR). Kiro no ejecuta esas operaciones sin esas dos confirmaciones (`git-safety.md`).
- Actualizar `agora_documentacion:docs/integracion-mid/README.md` con el estado de #93 y el enlace a este change.
- Antes de archivar, confirmar que el grupo 14 está completo o que la spec de `solicitud-cotizacion` se mantiene como comportamiento pendiente con los encargados de #92.
- Archivar el change cuando la revisión del proyecto esté completa.

## Trabajo futuro (fuera de este change)

- Límite de tiempo por llamada al CRUD, con su valor, alcance y efecto sobre escrituras con resultado desconocido. Ver `design.md`, "Trabajo futuro".

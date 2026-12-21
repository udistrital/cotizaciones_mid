# Tasks

Cada tarea de implementación cita el escenario de spec que verifica. Las pruebas se escriben antes de cambiar las rutas, y deben fallar con el código actual.

## 1. Pruebas

- [x] 1.1 Prueba de enrutamiento que confirma que `GET /v1/solicitud/detalle/{id}`, `POST /v1/solicitud/detalle/{id}`, `PUT` y `DELETE /v1/solicitud/detalle/{id}/{detalleId}`, `POST /v1/solicitud/detalle/cargue-masivo/{id}` y `POST /v1/solicitud/cancelar/{id}` existen con su método y responden `400` con identificador 0. Cubre "Identificadores de la ruta de ítems" y "Identificadores y precondiciones del cargue". Archivo: `routers/router_test.go`, `TestRutasNuevasValidanIdentificadorAntesDelCRUD`.
- [x] 1.2 Pruebas de que `/v1/solicitud/{id}/detalle`, `/v1/solicitud/{id}/detalle/{detalleId}`, `/v1/solicitud/{id}/detalle/cargue-masivo` y `/v1/solicitud/{id}/cancelar` responden `404`. Cubre los escenarios "Ruta anterior sin uso". Archivo: `routers/router_test.go`, `TestRutasAnterioresNoExisten`.
- [x] 1.3 La prueba de cargue usa la URL nueva en la petición simulada. Archivo: `controllers/cargue_masivo_test.go`. Esa prueba llama al método del controlador directamente, así que pasa antes y después del cambio. La migración solo alinea la URL con la ruta vigente.
- [x] 1.4 Corregido. No existen `controllers/detalle_solicitud*_test.go`. Las pruebas de cancelación de `controllers/solicitud_test.go` usan el parámetro `:id`, que no cambia, así que no requieren migración. Los escenarios de identificador no positivo de detalle quedan cubiertos por 1.1.
- [x] 1.5 Prueba de conflicto: `POST /v1/solicitud/detalle/cargue-masivo` sin `{id}` responde `400` y no llega al CRUD. Archivo: `routers/router_test.go`, `TestCargueMasivoSinIdentificadorNoLlegaAlCRUD`.
- [x] 1.6 Tarea agregada. Prueba de que los parámetros llegan al servicio en el orden de la ruta, para las cuatro rutas de detalle y la de cargue. Archivo: `routers/router_test.go`, `TestRutasNuevasPasanParametrosAlServicio` y `TestCargueMasivoNuevaRutaPasaVersionAlServicio`. Se escribió después de implementar las rutas. Se comprobó con una mutación temporal: al invertir `:id` y `:detalleId` en `routers/commentsRouter.go`, la prueba falló; al restaurar el archivo volvió a pasar.

## 2. Implementación

- [x] 2.1 Anotaciones `@router` de `controllers/detalle_solicitud.go` (GET, POST, PUT, DELETE) cambiadas a las rutas nuevas. Comentarios de `models/detalle_solicitud.go` actualizados.
- [x] 2.2 Anotación de `controllers/cargue_masivo.go` cambiada. Comentario de `cuerpoCargueMasivo` actualizado.
- [x] 2.3 Anotación de cancelación de `controllers/solicitud.go` cambiada. Comentario de `models/solicitud.go` actualizado.
- [x] 2.4 `routers/router.go` no requiere cambios. Monta los controladores con `NSInclude`, y las rutas salen de las anotaciones.
- [x] 2.5 `bee generate routers` regeneró `routers/commentsRouter.go`. La salida de `bee` usa espacios y reordena dos entradas de `SolicitudListadoController`. Se aplicó `gofmt` y se restauró el orden original, para que el diff contenga solo las 10 líneas de rutas.

## 3. Verificación

- [x] 3.1 `go test ./...` pasa en todos los paquetes. `go vet ./...` no reporta problemas. El resultado está en el registro de verificación.
- [x] 3.2 Verificación en vivo en una instancia nueva en el puerto 8086, con comparación contra la versión anterior en el puerto 8087. Incluye rechazos y escrituras exitosas por las rutas nuevas: registrar, editar, eliminar y cargue masivo. Ambas instancias se detuvieron al terminar. El registro está en `agora_documentacion/docs/integracion-mid/commentarios/verificacion/verificacion_19-12-2026-02.md`.
- [x] 3.3 `POST /v1/solicitud/detalle/cargue-masivo/0` responde `400` con el mensaje de identificador no positivo, sin leer el archivo.

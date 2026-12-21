# Tasks

La verificación en vivo de cada grupo (tareas 2.7 y 3.5) se ejecuta al terminar ese grupo y antes de su commit. No se espera al final del change.

## 1. Apertura de la modificación: entrada y precondiciones

- [x] 1.1 Escribir pruebas con CRUD simulado de `POST /v1/solicitud/modificar/{idMst}`: `UsuarioCreacionId` ausente o no positivo responde `400`; `{idMst}` no positivo responde `400`; maestro inexistente o inactivo responde `404`; versión vigente en Borrador responde `409`; ya existe una versión activa con `RegistroActual=false` en Borrador responde `409`. Verificar que fallan antes de implementar.
- [x] 1.2 Implementar la ruta en el router, el controlador y el servicio de solicitud, con las validaciones de 1.1. Verificar que las pruebas de 1.1 pasan.

## 2. Creación de la versión de modificación

- [x] 2.1 Escribir pruebas con CRUD simulado de la versión: se crea activa con `RegistroActual=false`, `EstadoId` de `BORRADOR_COT` y `anterior_id` igual a la vigente; no envía el `Id` ni campos de auditoría de creación de la vigente; se crea el historial `BORRADOR_COT`. Verificar que fallan antes de implementar.
- [x] 2.2 Implementar la creación de la versión, su historial y la copia de los datos de negocio. Verificar que las pruebas de 2.1 pasan.
- [x] 2.3 Escribir pruebas de la copia de relaciones: una relación activa por cada relación activa de la vigente, sin ítems nuevos y con los ítems originales intactos; versión vigente sin ítems no crea relaciones; falla al crear una relación responde `502` y borra lógicamente la versión con `DELETE`, de modo que un nuevo intento no responde `409`; si el borrado lógico también falla, responde `502` indicando modificación abierta y las nuevas aperturas responden `409`. Verificar que fallan antes de implementar.
- [x] 2.4 Implementar la copia de relaciones y la compensación con borrado lógico. Verificar que las pruebas de 2.3 pasan.
- [x] 2.5 Escribir pruebas de la clasificación al crear una modificación: con ítems copiados, `tipo_bien_servicio_id` se calcula con esos ítems; sin ítems queda en NULL. Verificar que fallan antes de implementar.
- [x] 2.6 Implementar el cálculo de la clasificación en la apertura. Verificar que las pruebas de 2.5 pasan y que `go test ./services/...` sigue en verde.
- [x] 2.7 Verificación en vivo contra el CRUD local y el MID en su puerto de desarrollo: abrir una modificación sobre una solicitud enviada; comprobar que la rechaza en Borrador y cuando ya hay una abierta. Registrar los resultados en `docs/integracion-mid/commentarios/verificacion/` y restaurar los registros creados durante la prueba, anotando cada restauración.

## 3. Edición y eliminación de ítems en una modificación

- [x] 3.1 Escribir pruebas de `Actualizar` con CRUD simulado: ítem con relación solo con la versión se edita en su lugar; ítem con otra relación activa inactiva primero la relación original, crea una copia con `tipo_registro=REGISTRO_MANUAL` y crea su relación con la versión; el ítem original no cambia; falla al inactivar la relación original responde `502` sin cambios; falla al crear la copia responde `502` y vuelve a crear la relación original; falla al crear la relación de la copia inactiva la copia con borrado lógico, vuelve a crear la relación original y responde `502`; si esa restauración falla, responde `502` indicando que el ítem puede quedar fuera de la versión; versión fuera de Borrador responde `409`; sin relación responde `404`. Verificar que fallan antes de implementar.
- [x] 3.2 Implementar la copia en `Actualizar` y retirar la respuesta `409` por ítem compartido. Verificar que las pruebas de 3.1 pasan.
- [x] 3.3 Escribir pruebas de `Eliminar`: en una versión no vigente solo se inactiva la relación, aunque el ítem no tenga otras relaciones; en la versión vigente se mantiene el comportamiento anterior. Verificar que fallan antes de implementar.
- [x] 3.4 Implementar la condición de `Eliminar` según la versión sea o no la vigente. Verificar que las pruebas de 3.3 pasan.
- [x] 3.5 Verificación en vivo: editar un ítem compartido dentro de una modificación, confirmar que el original y la versión vigente no cambian, y eliminar un ítem de la modificación sin inactivar el ítem. Restaurar los registros creados y anotarlo.

## 4. Cargue masivo solo en el primer Borrador

- [ ] 4.1 Escribir pruebas de `CargueMasivo`: una versión en Borrador con `RegistroActual=false` responde `409` sin leer el archivo ni crear ítems ni registrar cargue; una versión en Borrador con `RegistroActual=true` sigue procesándose. Verificar que fallan antes de implementar.
- [ ] 4.2 Implementar la precondición en `CargueMasivo`, antes de leer el archivo, sin cambiar `Crear`. Verificar que las pruebas de 4.1 pasan.

## 5. Integración y documentación

- [ ] 5.1 Documentar la ruta nueva y los códigos de respuesta en los comentarios de Swagger del controlador, siguiendo el formato de los endpoints existentes. Verificar que los comentarios siguen el formato del resto del controlador.
- [ ] 5.2 Ejecutar `go build ./...`, `go vet ./...` y `go test ./... -count=1`. Verificar que los tres salen con código 0.

## Workflow follow-up

- Verificar que la PR #12 (flujo de aprobación) no cambia `modificacion-solicitud-cotizacion` antes de integrarla. La regla de modificación abierta debe revisarse cuando se integre.
- Archivar el cambio después de la revisión del proyecto.

# Tasks

Cada grupo sigue el mismo orden: escribir primero las pruebas del comportamiento del grupo, confirmar que fallan por la razón esperada, implementar lo mínimo para que pasen, y ejecutar la suite. Las pruebas de intercambio HTTP usan un CRUD simulado con `httptest`, según `specs/`. Verificar cada grupo antes de avanzar.

## 1. Contrato de usuario en el cuerpo

- [x] 1.1 Escribir pruebas de validación: un `POST` sin `UsuarioCreacionId` o con cero o negativo responde `400` sin consultar el CRUD (el CRUD simulado cuenta sus llamadas); un `PUT` sin `UsuarioModificacionId` o no positivo responde `400` sin consultar el CRUD; un `POST` con `UsuarioCreacionId` válido no responde `400` por ese campo; un campo desconocido sigue respondiendo `400`. Verificar: fallan antes de implementar, por la razón esperada.
- [x] 1.2 Declarar los campos en `models/detalle_solicitud.go` (cuerpos de registro y de edición) y validarlos en `validarRegistro` y `validarEdicion` antes de consultar el CRUD. Verificar: las pruebas de 1.1 pasan y `go test ./services/... ./models/...` pasa. (Verificado: 6 pruebas fallaron antes de implementar, por la razón esperada. Además se agregaron los campos de usuario a `armarCuerpo` y a los helpers base de `registroValidoJSON` y `edicionValidaJSON`, porque el helper descartaba en silencio las claves fuera de su lista; el cambio de 2.3 quedó hecho aquí.)

## 2. Escritura del usuario en el CRUD

- [x] 2.1 Escribir pruebas con CRUD simulado: el alta del ítem envía `UsuarioCreacionId` al endpoint de detalle; el alta de la relación envía `UsuarioCreacionId`; la edición envía `UsuarioModificacionId` y reemplaza el valor leído del CRUD; un fallo del CRUD en el alta de la relación responde `502` como antes. Verificar: fallan antes de implementar. (Verificado: 2 pruebas fallaron antes de implementar: el ítem no recibía el usuario y la edición conservaba el valor leído 1111.)
- [x] 2.2 Pasar el usuario desde `Crear` y `Actualizar` hasta `crearItem`, `crearRelacionItem` y `actualizarItemCRUD`, sin cambiar `Eliminar` ni `inactivarRelacionAnterior`. Documentar los cambios de funciones según la skill `inline-documentation`. Verificar: las pruebas de 2.1 pasan.
- [x] 2.3 Actualizar los cuerpos de prueba existentes de registro, edición y reintentos para enviar el usuario, sin cambiar sus aserciones. Verificar: esas pruebas pasan con los mismos resultados.

## 3. Verificación

- [x] 3.1 Ejecutar la suite completa con `go test ./... -count=1`. Verificar: sin fallos nuevos. Si hay fallos previos no relacionados, nombrarlos en el reporte. (Verificado: `go test ./... -count=1` en verde en config, controllers, models y services; `go build ./...` y `go vet ./...` sin salida.)
- [x] 3.2 Probar contra el CRUD local: un alta y una edición de ítem con usuario, y comprobar `usuario_creacion_id` y `usuario_modificacion_id` en la base. Restaurar los datos de prueba y anotar el resultado en el comentario de avance de la issue. (Verificado el 14 de diciembre con un MID de este build en el puerto 8184, sobre la versión 277 en Borrador: alta con usuario 4417 registró `usuario_creacion_id` 4417 en el ítem 108 y en la relación 71; edición con 5531 registró `usuario_modificacion_id` 5531 y conservó 4417; alta sin usuario, con 0, y edición sin usuario respondieron 400 con su mensaje, sin filas nuevas. Restauración: se borraron el ítem 108 y la relación 71, y se devolvió `fecha_modificacion` de la versión a su valor previo; las filas 104 a 107, las relaciones 67 a 70 y la versión quedaron iguales a la copia tomada antes de la prueba. Las secuencias de ID avanzaron. El MID de 8084 no se tocó.)

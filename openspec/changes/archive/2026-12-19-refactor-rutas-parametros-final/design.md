# Design

## Context

Las rutas se declaran con anotaciones `@router` en `controllers/` y `routers/router.go` las monta con `NSInclude`. Beego genera `routers/commentsRouter.go` a partir de esas anotaciones con `bee generate routers`. Los controladores leen los parámetros con `leerIDRuta(&c.Controller, ":id", ...)` y `leerIDRuta(&c.Controller, ":detalleId", ...)`, así que el nombre del parámetro en la ruta debe coincidir con el nombre que lee el controlador.

No hay carpeta `swagger/` en el repositorio. La documentación de la API se publica desde otro lugar, y ese paso no se verificó en este cambio.

Los cambios de comportamiento de las escrituras (registro, edición, eliminación, cargue y cancelación) quedan fuera de este cambio. Ver `proposal.md`.

## Goals / Non-Goals

**Goals:**
- Que todas las rutas afectadas tengan sus parámetros al final, según la opción A de `proposal.md`.
- Que los parámetros sigan llamándose `:id` y `:detalleId`, para no cambiar `leerIDRuta` ni los mensajes de error.
- Que las rutas anteriores ya no respondan.

**Non-Goals:**
- Cambiar el comportamiento de ninguna capacidad, salvo la ruta documentada.
- Agregar requirement de cancelación. Ninguna spec vigente lo describe.
- Mantener alias de las rutas anteriores.
- Cambiar la configuración de Beego, los timeouts ni el cliente del CRUD.

## Decisions

**1. Forma de las rutas.** Se usa la tabla de rutas de `proposal.md`: segmentos fijos primero y parámetros al final.

**2. Nombres de los parámetros.** Se mantienen `:id` y `:detalleId`. Renombrarlos obligaría a cambiar `leerIDRuta` y los helpers de prueba (`ejecutarSolicitud`, `ejecutarCargue`, `ejecutarPost`) sin cambio de comportamiento.

**3. Sin alias.** Las rutas anteriores se eliminan de las anotaciones. Un alias dejaría rutas con parámetros en medio en la documentación de la API, que es lo que la convención quiere eliminar.

**4. Cancelación.** `controllers/solicitud.go` (anotación `@router /solicitud/:id/cancelar [post]`) cambia a `/solicitud/cancelar/:id`. La spec no describe esta ruta, así que el cambio no agrega requirement. La ruta queda registrada solo en la anotación y en `commentsRouter.go`.

**5. Conflictos de enrutamiento.** Algunas rutas nuevas comparten prefijo con rutas existentes:
- `GET /v1/solicitud/detalle/{id}` y `GET /v1/solicitud/{id}`.
- `POST /v1/solicitud/detalle/cargue-masivo/{id}` y `POST /v1/solicitud/detalle/{id}`.

Con la solicitud `POST /v1/solicitud/detalle/cargue-masivo` (sin `{id}`), la ruta `POST /v1/solicitud/detalle/{id}` puede capturar `cargue-masivo` como valor de `:id`. El controlador respondería `400` por `leerIDRuta`, sin consultar el CRUD. Este comportamiento se verifica con una prueba de enrutamiento antes de dar el cambio por terminado. No se asume de antemano.

**6. Regeneración de `commentsRouter.go`.** Se regenera con `bee generate routers` después de cambiar las anotaciones, y no se edita a mano.

## Configuración, timeout y errores

- No hay configuración nueva. Las variables de entorno no cambian.
- El timeout del cliente del CRUD y de Parámetros no cambia.
- Una ruta anterior que llegue al MID responde `404` del enrutador. No se consulta el CRUD, así que no hay escritura.
- Los errores de identificador (`400`), de versión inexistente (`404`) y de versión fuera de Borrador (`409`) se mantienen como están en las specs.

## Escrituras y resultado remoto desconocido

El cambio no modifica ninguna escritura. Sus reglas de resultado desconocido, reintento y registro de `cargue_masivo` siguen las specs de `items-solicitud-cotizacion` y `cargue-masivo-items-solicitud`.

Si el front llama a una ruta anterior después de desplegar el MID, el enrutador responde `404` antes de llegar al controlador. Por eso ese caso no deja escrituras en el CRUD ni estado remoto desconocido.

## Pruebas

- Las pruebas de controlador que simulan parámetros con `:id` y `:detalleId` (`controllers/solicitud_test.go`, `controllers/cargue_masivo_test.go`, `controllers/documento_requerido_test.go`) se revisan para usar las rutas nuevas. `cargue_masivo_test.go` construye la petición con la URL anterior `/v1/solicitud/5/detalle/cargue-masivo` y debe cambiarse.
- Se agrega una prueba de enrutamiento que confirme que cada ruta nueva responde a su método y que las anteriores responden `404`. Cubre el caso de la decisión 5.

## Riesgos

- **Desfase de despliegue.** Si el front se despliega antes o después del MID, sus llamadas fallan con `404`. Mitigación: desplegar ambos en el mismo despliegue, según `proposal.md`.
- **Documentación de la API.** Como no hay `swagger/` en el repositorio, el cambio de anotaciones no basta para actualizar lo que ve el API Store. Queda como pendiente confirmar cómo se publica la documentación.
- **Regeneración manual.** Si `bee generate routers` no se ejecuta, `commentsRouter.go` queda con las rutas anteriores. La tarea de verificación lo revisa.

## Dudas abiertas

- **Fecha del despliegue conjunto.** Falta acordar con el equipo del front la fecha en que se despliegan el MID y el front con las rutas nuevas. Mientras no se acuerde, el riesgo de desfase de despliegue descrito arriba sigue vigente.
- **Publicación de la documentación de la API.** El repositorio no tiene `swagger/`. Falta confirmar cómo se publica la documentación hacia el API Store, para saber si el cambio de anotaciones basta para que el API Store vea las rutas nuevas.

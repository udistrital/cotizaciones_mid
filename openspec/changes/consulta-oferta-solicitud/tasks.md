# Tasks

Cada grupo sigue el mismo orden: escribir primero las pruebas del comportamiento del grupo, confirmar que fallan por la razón esperada, implementar lo mínimo para que pasen y ejecutar la suite. Las pruebas de intercambio HTTP usan un CRUD simulado con `httptest`, según `specs/`. Verificar cada grupo antes de avanzar.

## 0. Preparación

- [x] 0.1 Resolver P1 (dependencia de #111) y ajustar la base de la rama. (Hecho el 15 de diciembre: fast-forward de `feature/115-vista-oferta` a `fa0521b` de `feature/111-flujo-aprobacion-solicitud`; `go build ./...` sin errores.)
- [x] 0.2 Sembrar datos de prueba en el CRUD local (`semilla_ofertas_115.sql`). Verificar: con las consultas de verificación del script aparecen dos ofertas en la solicitud en evaluación, una invitación sin oferta y una oferta en una solicitud no cerrada.

## 1. Modelo y lectura de la oferta

- [x] 1.1 Pruebas del servicio con CRUD simulado: consulta exitosa de la versión vigente, `?version=` anterior, versión ajena (`404`), ítems solo de la versión pedida y totales (escenarios de "Consulta de la oferta de un proveedor"). Verificar: fallan antes de implementar. (Hecho el 16 de diciembre en `services/oferta_detalle_test.go`. Igual que en 3.2, las pruebas se escribieron después del servicio; se verificó que fallan con errores inyectados: sin RN-29, cualquier versión aceptada e ítems de otras versiones mezclados.)
- [x] 1.2 `models/oferta.go` y `services/oferta.go`: lecturas 1 a 7 del diseño, armado de versiones, ítems, totales y documentos. Verificar: pasan las pruebas de 1.1. (Hecho el 16 de diciembre: `Obtener` en `services/oferta.go`.)
- [x] 1.3 Pruebas de que la consulta no escribe: el CRUD simulado falla la prueba si recibe un método distinto de `GET`. (`crudSolicitudConOfertas` falla la prueba si el CRUD simulado recibe un PUT o POST; se comprobó inyectando un PUT en `Obtener`.)

## 2. Acceso e inexistentes

- [x] 2.1 Pruebas: `401`, `403` por rol, `403` por RN-29 (Borrador, Publicada sin cierre vencido, Cancelada), Publicada con cierre vencido permitida, y `404` para solicitud, invitación, oferta y versión. Además, el CRUD simulado cuenta las llamadas para comprobar que un `403` no consulta la invitación ni la oferta. (Cubiertas en `TestObtenerOfertaAcceso` y `TestListarOfertasAcceso`.)
- [x] 2.2 Implementar el orden de validación de la decisión 5. Verificar: pasan las pruebas de 2.1.
- [x] 2.3 Pruebas e implementación de `502` ante fallos del CRUD en cada lectura. (`TestObtenerOfertaFallaDelCRUD` y `TestListarOfertasFallaDelCRUD`.)

## 3. Listado

- [x] 3.1 Pruebas del servicio con CRUD simulado: solicitud cerrada con ofertas (conteos, orden, fila sin oferta), resumen de la versión vigente, sin invitaciones, RN-29 sin lecturas de oferta (el CRUD simulado cuenta las llamadas por recurso), `403` en Borrador y Cancelada, y número fijo de lecturas con 1 y con 20 invitaciones. Verificar: fallan antes de implementar.
- [x] 3.2 Implementar el listado con las lecturas L1 a L7 y reutilizar el cálculo de totales del detalle. Verificar: pasan las pruebas de 3.1 y el escenario "Listado y detalle no se mezclan". (Hecho el 16 de diciembre: `services/oferta.go` y `services/oferta_listado_test.go`. El servicio se escribió antes que las pruebas; para compensar, se verificó que las pruebas fallan con tres errores inyectados: RN-29 siempre vencido, sin validar rol e IVA sin sumar. El escenario "Listado y detalle no se mezclan" queda pendiente hasta que exista el detalle.)

## 4. Controladores y rutas

- [x] 4.1 Pruebas de los controladores con un servicio falso (listado hecho): `400` por ids inválidos, propagación de códigos y forma de la respuesta, para el listado y el detalle.
- [x] 4.2 `controllers/oferta.go`, rutas en `routers/router.go`, cableado en `main.go` con la sesión y los grupos de #111, y anotaciones de Swagger. Verificar: `go test ./... -count=1`, `go build ./...` y `go vet ./...`. (Listado hecho el 16 de diciembre: `GET /v1/solicitud/:idSolicitud/oferta`, `controllers/oferta_test.go`; `main.go` comparte roles y sesión con el cambio de estado. Suite, build y vet en verde. Detalle hecho el mismo día: `GET /v1/solicitud/:idSolicitud/oferta/:idProveedor[?version=]`.)

## 5. Integración con el MF (gestion_cotizaciones_mf)

- [x] 5.0 Cliente del MID para el listado en `OferentesService.listar` (tablero S-07). Cuando `OfertasVisibles=false`, las filas no muestran datos de oferta. (Hecho el 16 de diciembre: `services/ofertas-mid.service.ts`, `services/oferentes-mid.service.ts` y `models/oferta-mid.model.ts`; el módulo provee `OferentesServiceMid`. El comparador S-09, S-11 y el reporte de elegibles siguen simulados.)
- [x] 5.1 Cliente del MID para el detalle y mapeo de la respuesta a `DetalleProveedorOferta` en `OferentesService.obtenerDetalleProveedor`, sin acciones de edición. (Los ítems llegan con la oferta en `DetalleProveedorOferta.itemsSolicitud`, porque la solicitud del MID no los trae. Un invitado sin oferta o una solicitud antes del cierre no consultan el detalle.)
- [x] 5.2 Estados de carga, error y datos no disponibles. Además, al cambiar de `:proveedorId` se limpia la oferta anterior antes de pintar la nueva. (La pantalla ya limpiaba el detalle y cancelaba la carga anterior al cambiar de proveedor; la prueba "no mezcla datos entre dos ofertas consultadas seguidas" lo cubre en el servicio. 20 pruebas nuevas en `oferentes-mid.service.spec.ts`; suite completa 186/186 y `ng build` sin errores.)

## 6. Pruebas funcionales

- [x] 6.1 Contra el CRUD local con la semilla: listado de la solicitud A (cerrada) y de la B (antes del cierre); consulta de cada oferta, de una versión anterior, del invitado sin oferta, del no invitado, de la solicitud no cerrada y de una solicitud inexistente. Comprobar con SQL que las tablas no cambiaron (conteos y `fecha_modificacion`). Anotar el resultado en el comentario de avance de la issue. (Ver el registro abajo. Falta anotarlo en la issue.)

## Registro de pruebas funcionales

- 16 de diciembre, listado: MID de esta rama en el puerto 8184, CRUD local en 8186 (instancias aparte) y `~/evidencias_115/oas_falso.py` como userinfo, Terceros y Parámetros, con los ids reales de estado. Respuestas en `~/evidencias_115/pruebas_listado/`. Solicitud 35 con JD y con OG: `200`, 3 invitados, 2 con oferta y 1 sin oferta; totales 43.792.000 (v2/2) y 38.550.000, iguales a la verificación SQL de la semilla. Solicitud 36, antes del cierre: `200` sin datos de oferta. Rol PROVEEDOR: `403`; sin token o token inválido: `401`; solicitud inexistente: `404`; Borrador y Cancelada: `403`; id inválido: `400`; Desierta sin invitaciones: `200` vacío. La huella de la base (`foto_bd.sql`) fue idéntica antes y después.
- Hallazgo fuera de alcance: el CRUD devuelve los `timestamp without time zone` (guardados en hora de Bogotá) como si fueran UTC, así que todas las fechas llegan 5 horas antes (`2027-01-31 00:00` → `2027-01-30T19:00:00-05:00`). Afecta también a #111. Pendiente de reportar en el CRUD.
- 16 de diciembre, detalle: mismas instancias. Respuestas en `~/evidencias_115/pruebas_detalle/`. Solicitud 35: proveedor 1001 con JD y con OG `200`, v2 vigente (anterior v1), 3 ítems, total 43.792.000 y 2 documentos; `?version=1` `200` con total 46.767.000; proveedor 1003 `200` con 2 de 3 ítems cotizados y total 38.550.000; proveedor 1004 (invitado sin oferta) `404`; proveedor 1002 (no invitado) `404`; versión de otra oferta `404`. Solicitud 36 antes del cierre `403`; rol PROVEEDOR `403`; sin token `401`; solicitud inexistente `404`; Borrador `403`; proveedor o versión no numéricos `400`. La huella de la base fue idéntica antes y después.
- 16 de diciembre, MF en navegador: Chromium sin interfaz (Playwright) sobre el MF del usuario en :4200, con un usuario JEFE_DEPENDENCIA simulado y las llamadas a :8080 redirigidas al MID de pruebas (:8184). Guion en `~/evidencias_115/pruebas_mf.py`; capturas y `resultados.json` en `~/evidencias_115/pruebas_mf/`. Pasan 36 de 37 verificaciones: tablero de PRUEBA-115-A con los 3 invitados, totales y estados; menú por fila (cotización solo para quien ofertó); detalle del 1001 abierto desde el menú, con ítems, totales, documentos y versiones v2/v1; navegación 1001 → 1004 (sin oferta, sin datos residuales y sin pedir su detalle) → 1001 → 1003 (sin datos residuales); proveedor no invitado; PRUEBA-115-B bloqueada por RN-29 en tablero y detalle, sin consultar ofertas; esqueletos de carga; errores sin conexión, 403 y 502 con el mensaje del MID y botón de reintento; solo peticiones GET. La que falla es una observación previa de la pantalla: tras ver un proveedor sin oferta, el siguiente abre en la pestaña "Persona" en vez de "Cotización".
- 18 de diciembre, alineación con #111: la rama se actualizó con los últimos commits de la 111 (máquina de estados aprobada, códigos `*_COT`). La regla de visibilidad se amplió a los 13 estados: los posteriores al cierre (evaluación, aprobación del ordenador, adjudicación y sus observaciones, desierta) muestran ofertas; los de recepción abierta (enviada, enviada con modificaciones y los de modificación) dependen del cierre; borrador y cancelada responden `403`. `TestListarOfertasCadaEstadoDeLaMaquina` recorre la tabla de transiciones y falló en los 8 estados nuevos antes del ajuste. En el MF, la 111 se fusionó en la 115 sin conflictos; tsc, Jest (187) y `ng build` pasan. Pendiente: la semilla usa los ids de estado viejos (8198, 8195); si en Parámetros los códigos `*_COT` tienen otros ids, hay que actualizar el `estado_id` de las solicitudes 35 y 36.

# Design

## Context

El MID no accede a PostgreSQL. Todas las lecturas y escrituras pasan por `cotizaciones_crud` mediante `services/cotizaciones.go`, que usa `request.*WithContext` de `utils_oas` y traduce el resultado con `traducir` (`services/http_utils.go`). Ese traductor distingue timeout, cancelación y transporte, pero solo para el log.

El `SolicitudService` de #92 (`services/solicitud.go`) es la base de este cambio. Ya tiene `resolverBorrador`, `verificarMaestroActivo`, `cargarVersionPorID`, `SolicitudError` y el envelope OAS. El código de #92 pertenece a otro desarrollador y este change no lo modifica. El comportamiento que #92 debe tener queda definido en `specs/solicitud-cotizacion/spec.md`, con su implementación pendiente (decisión 9).

El CRUD no tiene control de concurrencia en `hist_mst_solicitud_cotizacion`. Sí asigna `FechaModificacion` en el servidor en cada `PUT` (`cotizaciones_crud:controllers/hist_mst_solicitud_cotizacion.go`), y ese valor es la única señal disponible para detectar cambios.

Los catálogos del proyecto se resuelven por `CodigoAbreviacion` en Parámetros, con `ParametroResolver.ResolverPorCodigo` y caché de cinco minutos (`services/parametros_codigo.go`). El estado `BORRADOR` ya sigue ese patrón.

## Goals / Non-Goals

**Goals:**

- Las escrituras de ítems y de clasificación nunca dejan una versión con relaciones activas hacia ítems inactivos, ni dejan un ítem activo fuera de su versión.
- Un reintento tras un resultado desconocido no duplica relaciones activas.
- Las llamadas al CRUD se cancelan si el cliente cierra la conexión.
- La clasificación usa el catálogo final desde el inicio.

**Non-Goals:**

- Límite de tiempo por llamada al CRUD. Queda como trabajo futuro (ver sección "Trabajo futuro").
- Transacciones distribuidas o compensación automática entre escrituras (ver D11 del plan de #93 en `agora_documentacion`).
- Bloqueos en la base de datos. El MID no tiene acceso directo a PostgreSQL.
- Limpieza de registros huérfanos. Los `hist_det` sin relación activa quedan ocultos, no se borran.
- Creación de la versión de una modificación y la copia de sus relaciones.
- Cambios al código de #92. La corrección de `RegistroActual` y el control de concurrencia de #92 se definen como comportamiento, pero no se implementan en este change (decisión 9).

## Decisions

**1. Clasificación con catálogo final; `tipo_registro` como valor libre.**

- **Clasificación.** Se resuelve desde el inicio por `CodigoAbreviacion` en Parámetros, con el tipo `TIP_NEC_COT` (Tipo de necesidad, área `COTIZACIONES`) y los códigos `BIEN` (8213), `SERVICIO` (8214) y `BIENES_SERVICIOS` (8215). Los códigos están confirmados en la issue #90 (comentario del 9 de diciembre, `agora_documentacion#90`, 7551663908). No hay valores provisionales para clasificación.
- **`tipo_registro`.** Es un valor libre (texto) en el CRUD, no un parámetro de Parámetros. El registro manual guarda `REGISTRO_MANUAL` y el cargue masivo guarda `CARGUE_MASIVO`. Los valores son constantes del código: no se leen de configuración ni de Parámetros. Decisión del 11 de diciembre, confirmada por el usuario. Reemplaza el plan anterior de valores provisionales 1 y 2 con migración a resolución por código, que partía de un error de planeación.

**2. Cancelación.**
Todas las llamadas al CRUD reciben el contexto de la petición de Beego. Si el cliente cierra la conexión, la llamada en curso se cancela. Una cancelación durante una escritura deja el resultado desconocido (decisión 5). El MID no responde al cliente cancelado.

**3. Tratamiento de errores del CRUD.**

- Sin respuesta (cancelación o transporte): `502` para el MF con mensaje neutro. El detalle va al log con el método, la operación, host y puerto.
- `404` del CRUD en una lectura de la versión o del ítem: `404` para el MF.
- Cualquier otro rechazo HTTP o respuesta no decodificable: `502` para el MF.
- Nunca se reintenta una escritura de forma automática dentro del MID. El reintento lo decide el MF.

**4. Escrituras con resultado remoto desconocido.**
Si una escritura no tiene respuesta, el MID no sabe si el CRUD la aplicó. Por cada operación:

- **POST de ítem:** si el `hist_det` se creó pero la relación no, queda un `hist_det` sin relación activa, que la consulta no muestra. Si se creó todo, el reintento del MF con el mismo `DetSolicitudCotizacionId` inactiva la relación anterior y crea una nueva. La versión queda con una sola relación activa para ese identificador, y el `hist_det` anterior queda huérfano y oculto. Esto cumple el requisito de reintento seguro de la spec.
- **PUT de ítem:** es idempotente, porque envía el objeto completo. Un reintento reescribe los mismos valores.
- **DELETE de ítem:** el reintento de un borrado ya aplicado devuelve `404`, porque no hay relación activa. El MF lo trata como eliminado.
- **PUT de clasificación (`hist_mst`):** es idempotente, porque el cálculo sale de los ítems activos leídos de nuevo. Un reintento del MF recalcula.

**5. Control de concurrencia por `FechaModificacion` con un reintento.**
Antes de escribir `hist_mst`, el MID compara `FechaModificacion` con la lectura inicial. Si cambió, relee y repite la escritura una vez. Si vuelve a cambiar, responde `409`.
Alternativas descartadas:

- Bloqueo en el MID por solicitud. No protege contra otras instancias del MID ni contra escrituras directas al CRUD.
- Condición en el CRUD. El CRUD no la soporta hoy, y su código no es parte de este cambio.

Limitación: entre la comparación y el `PUT` hay una ventana pequeña. Un cambio en esa ventana no se detecta. Ver riesgos.

**6. Recálculo de la clasificación después de cada escritura de ítems.**
El recálculo se hace en el mismo flujo que la escritura, después de ella. La clasificación se calcula a partir de los ítems activos leídos de nuevo, no a partir de un valor previo. Si el recálculo falla, la escritura del ítem ya ocurrió y no se revierte; el MID responde `502` y la clasificación puede quedar desactualizada hasta la siguiente escritura.

**7. Estructura de código.**
Se sigue la de #92: `models/detalle_solicitud.go` (cuerpos y representación), `services/detalle_solicitud.go` (operaciones de ítems), `services/clasificacion.go` (cálculo y recálculo), `controllers/detalle_solicitud.go` (rutas `NSInclude`), `routers/router.go` y `main.go` (inyección del mismo `SolicitudService` y del mismo `ParametroResolver`).

**8. Secuencia de escritura de ítems.** Todas las escrituras validan los identificadores y el cuerpo, resuelven la versión y exigen estado Borrador antes de tocar el CRUD. Después de cada escritura de ítems, se recalcula la clasificación (decisión 6).

**9. Alcance sobre #92.** El servicio de ítems resuelve la versión con su propia lectura, sin llamar a `cargarVersionPorID` de #92. Esa lectura aplica la regla de este change: la versión debe estar activa, su maestro debe estar activo y el estado decide si se escribe. No depende de `RegistroActual`.
La corrección de #92 (quitar la exigencia de `RegistroActual` en `cargarVersionPorID`, dejar de forzarlo en `Actualizar` y aplicar el control de concurrencia de la decisión 5) se define en `specs/solicitud-cotizacion/spec.md`, pero no se implementa aquí. Pertenece a otro desarrollador. Se implementa en una etapa avanzada, solo después de verificar el comportamiento con los encargados de #92. Mientras tanto, el comportamiento de `GET` y `PUT` de #92 sigue el código actual, hasta la implementación del grupo 14. Visto bueno de los encargados de #92 a los grupos 13 y 14 registrado el 11 de diciembre de 2026, con responsable RANDRESS23.

- **POST:** (1) busca en la versión una relación activa con el mismo `DetSolicitudCotizacionId` y la inactiva; (2) crea el ítem con `registro_actual=true` y el valor `REGISTRO_MANUAL` de `tipo_registro` (decisión 1); (3) crea la relación activa con la versión.
- **PUT:** (1) verifica la relación activa entre la versión y el ítem; (2) rechaza con `409` si el ítem tiene otra relación activa; (3) lee el ítem, aplica los campos editables y lo envía completo.
- **DELETE:** (1) verifica la relación activa; (2) inactiva la relación; (3) inactiva el ítem solo si ninguna otra versión activa lo usa.
- **GET:** lee las relaciones activas y los ítems activos, y devuelve `409` si hay dos relaciones activas con el mismo identificador.

**10. Máximo de identificadores de ítem en la recarga de la solicitud.**
`GET /v1/solicitud/{id}` incluye `Data.MaxDetSolicitudCotizacionId`, el máximo de `det_solicitud_cotizacion_id` de todos los `hist_det` de la solicitud raíz (`mst_solicitud_cotizacion_id` del maestro de la versión), sin filtrar por relaciones activas ni por versión. El MF lo usa para asignar `DetSolicitudCotizacionId` a un ítem nuevo como máximo más uno. Razón: el MF solo ve los ítems activos de una versión, y los identificadores inactivos o de otras versiones deben quedar fuera de la reutilización.

Excepción a la decisión 9: el campo se agrega en el handler de `GET /v1/solicitud/{id}`, que pertenece al código de #92. Los encargados de #92 dieron visto bueno el 11 de diciembre de 2026 a los grupos 13 y 14 de este change. El cambio en ese handler se coordina con el grupo 14.

## Trabajo futuro

Queda fuera de este cambio, por decisión del usuario el 10 de diciembre:

- **Límite de tiempo por llamada al CRUD.** El MID no define timeout hoy. Cuando se aborde, debe quedar documentado con su valor, su alcance (por llamada o por operación) y su efecto sobre las escrituras con resultado desconocido (decisión 4). Hasta entonces, una llamada lenta se cancela solo si el cliente cierra la conexión.

## Risks / Trade-offs

- **[Ventana entre la comparación de `FechaModificacion` y el `PUT`]** → Un cambio en esa ventana se pierde en silencio. Mitigación: la ventana es de milisegundos. Si el volumen de cambios concurrentes lo exige, la condición debe ir en el CRUD (fuera de este cambio).
- **[Ítems huérfanos por reintentos]** → Un `hist_det` sin relación activa queda oculto y no afecta a los conteos del MID. Mitigación: la consulta solo lista ítems con relación activa. Una limpieza periódica queda para un cambio posterior.
- **[Ítem anterior retirado si falla la creación del nuevo]** (riesgo conocido, aceptado por el usuario el 10 de diciembre). El `POST` con un `DetSolicitudCotizacionId` ya presente inactiva primero la relación anterior (decisión 8, paso 1). Si después falla la creación del ítem nuevo, la versión queda sin ese ítem hasta que el MF reintente el `POST`. El reintento completa la operación, porque la versión no tiene relación activa para ese identificador.
- **[`tipo_registro` como texto]** El CRUD declara `TipoRegistro` como `string`, así que el MID envía el código como texto (`"REGISTRO_MANUAL"`). Un cambio de tipo en el CRUD o en el MF requiere ajustar este envío y las pruebas de `services/detalle_solicitud_registro_test.go`.
- **[Clasificación desactualizada tras un `502`]** → El MF ve el error y reintenta la operación. Mitigación: el reintento recalcula. Si el MF no reintenta, la clasificación queda vieja hasta la siguiente escritura.
- **[Llamada lenta sin límite de tiempo]** → Sin timeout, una llamada al CRUD puede tardar sin límite mientras el cliente siga conectado. Mitigación: es el mismo comportamiento que #92 hoy, y el trabajo futuro lo cubre.
- **[Registros con `tipo_registro` = `1`]** → Los registros creados con el valor provisional `1` existen solo en el entorno local, que es descartable. Antes de desplegar, confirmar que no existen en otro ambiente.
- **[Comportamiento de #92 sin corregir]** → Hasta la etapa avanzada, `GET` y `PUT` de #92 siguen rechazando versiones no vigentes, y la spec de `solicitud-cotizacion` describe un comportamiento aún no implementado. Mitigación: el servicio de ítems no depende de esa lectura, y la etapa avanzada se ejecuta solo tras verificar con los encargados de #92. Antes de archivar el change, esa verificación debe estar hecha.

## Migration Plan

- Sin migración de base de datos.
- Desplegar el MID. Los códigos de `tipo_registro` son constantes del código y no requieren variables de entorno. El MF se integra en la misma entrega.
- Sin migración de datos. El grupo 15 reemplaza el valor provisional `1` por `REGISTRO_MANUAL` en el código.
- Rollback: revertir el despliegue. Los ítems y las clasificaciones escritas quedan en la base como cualquier escritura del MID. Este change no modifica el comportamiento de #92, así que revertirlo no afecta a #92.

## Open Questions

- **`tipo_registro` (resuelta el 11 de diciembre).** Valor libre en el CRUD: `REGISTRO_MANUAL` para el registro manual y `CARGUE_MASIVO` para el cargue masivo. Sin pregunta abierta.

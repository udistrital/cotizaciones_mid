# Design

## Context

El CRUD de cotizaciones separa la solicitud en tres registros:

- `mst_solicitud_cotizacion`: padre estable con auditoría.
- `hist_mst_solicitud_cotizacion`: versión con los datos de la solicitud. La
  versión vigente tiene `RegistroActual=true` y `Activo=true`.
- `hist_mst_solicitud_cotizacion_estado_hist`: historial de cambios de estado.

El MID no accede a PostgreSQL: orquesta los endpoints del CRUD por HTTP. Por eso
la creación requiere tres escrituras y no existe una transacción distribuida.

El MF conserva SICAPITAL mockeado. El MID no consulta SICAPITAL: recibe los
datos que el formulario ya obtuvo del mock.

Los datos de SICAPITAL que no tienen columna en el CRUD (CDP, rubros, sede,
justificación de la necesidad, responsable y acuerdo marco) no se persisten en
esta entrega. El MF los mantiene en el `ResultadoCruce` de la sesión y los
reconsulta con `numero_necesidad` + `vigencia` + `unidad_ejecutora_id` cuando
recarga el formulario o abre el detalle.

## Goals / Non-Goals

**Goals:**

- `POST /v1/solicitud` crea el maestro, la versión vigente y el estado inicial
  `BORRADOR`.
- `PUT /v1/solicitud/{id}` actualiza la versión vigente, donde `{id}` es
  `hist_mst_solicitud_cotizacion.id`.
- `GET /v1/solicitud/{id}` devuelve la versión activa identificada por `{id}`,
  donde `{id}` es `hist_mst_solicitud_cotizacion.id`.
- Resolver `BORRADOR` por `EST_SOL_COT` + `BORRADOR` en Parámetros.
- Conservar el usuario creador y la fecha de creación en la actualización.
- Distinguir éxito, error y operación parcial.
- Cargar `.env` al iniciar con `bee run`.
- Generar contrato Swagger 2.0.

**Non-Goals:**

- Pasos 3 a 7: ítems, contratación, proveedores, documentos y revisión.
- Integración real con SICAPITAL.
- Cambios de esquema en `cotizaciones_crud`.
- Autenticación y ownership.
- Integración del MF con el MID.
- `PATCH` y `DELETE` de solicitudes.

## Decisions

### Actualización en sitio de la versión vigente

El `PUT` actualiza la fila vigente de `hist_mst_solicitud_cotizacion` en lugar
de crear una nueva versión. La solicitud no se duplica (`mst` estable) y el
paso 2 sigue siendo parte del mismo borrador. El versionado con `anterior_id`
queda reservado para modificaciones posteriores a la publicación.

### Versiones históricas e inactivas

`GET` devuelve cualquier versión activa identificada por `{id}`, sea vigente o
histórica. El `PUT` solo modifica la versión vigente en `BORRADOR`: una versión
histórica activa responde `409` y una inactiva (`Activo=false`) responde `404`,
igual que un registro inexistente. El versionado con `AnteriorId` sigue fuera de
este alcance.

### Identificador de ruta y O3

El `{id}` de `GET` y `PUT /v1/solicitud/{id}` es
`hist_mst_solicitud_cotizacion.id`, no `mst_solicitud_cotizacion.id`. Los ítems
se enlazan a la versión con
`rel_hist_mst_det_solicitud_cotizacion.maestro_id`; usar la raíz en la ruta
haría que `/v1/solicitud/{id}/detalle` tuviera dos significados. `POST` devuelve
`Data.Id` (versión), `Data.SolicitudId` (raíz) y `Data.VersionId` como alias de
`Id`. Esta decisión se toma antes de #93 y no requiere cambios de esquema.

### Sin número de solicitud en borrador

`NumeroSolicitud`, `Consecutivo` y `FechaProcesamiento` quedan `NULL`. La
respuesta devuelve `Id` (versión), `SolicitudId` (raíz) y `VersionId` (alias).
El número definitivo se asigna cuando la solicitud se publica, fuera de este
alcance.

### Normalización de `NumeroNecesidad`

El contrato acepta `412` o `NEC-2026-00412`. El MID usa el último grupo
numérico y guarda el consecutivo en la columna `numeric(15,0)`. Si el valor no
se puede interpretar, responde `400`.

### Identidad

El MF envía `UsuarioCreacionId`, obtenido de la sesión. `ResponsableTerceroId`
es opcional y, si no llega, toma el mismo valor. El `PUT` conserva el
`UsuarioCreacionId` almacenado y exige `UsuarioModificacionId`.

### Mezcla del `PUT`

El MID recupera la versión vigente, aplica el cuerpo sobre ella y envía al CRUD
el objeto fusionado. Los campos omitidos conservan su valor; los enviados como
`null` se limpian. Los campos de solo lectura (`Id`, `MstSolicitudCotizacionId`,
`EstadoId`, `RegistroActual`, `Activo`, `FechaCreacion`, `UsuarioCreacionId`) se
fuerzan desde el registro almacenado o desde la ruta.

El cuerpo del `PUT` se valida con `DisallowUnknownFields`; un campo fuera del
contrato responde `400`.

### Estado `BORRADOR`

`main.go` lee `COTIZACIONES_TIPO_PARAMETRO_ESTADO_SOLICITUD` (por defecto
`EST_SOL_COT`) y `COTIZACIONES_CODIGO_ESTADO_BORRADOR` (por defecto
`BORRADOR`). El resolvedor consulta Parámetros por `CodigoAbreviacion` y cachea
resultados positivos 5 minutos y negativos 30 segundos. Un `401`/`403` de
Parámetros se propaga como `401`/`403`; un estado inexistente es `500`.

### Datos de SICAPITAL no persistidos

El esquema de `hist_mst_solicitud_cotizacion` no tiene columnas para el CDP, los
rubros, la sede, el `controlPresupuestal`, la justificación de la necesidad ni
el acuerdo marco. En esta entrega se decidió no modificar `cotizaciones_crud` y
usar SICAPITAL en vivo:

- El MID guarda la identificación de la necesidad (`NumeroNecesidad`,
  `Vigencia`, `UnidadEjecutoraId`) y los textos técnicos que sí tienen columna.
- El MF reconsulta SICAPITAL al recargar y en el detalle.
- El `ResultadoCruce` completo se conserva en el borrador local durante la
  sesión.

Cuando se pueda editar el CRUD, la ampliación recomendada es una columna
`snapshot_sicapital JSONB` en `hist_mst_solicitud_cotizacion` (o una tabla
hija). El MID recibiría y devolvería el snapshot sin cambiar los campos
actuales.

### Mapeo de campos de SICAPITAL

- `Objetivo` se toma de `caracteristicas.objetivo`.
- `PlazoEjecucion` se toma de `caracteristicas.plazoEjecucion`.
- `solicitud.objeto` y `solicitud.plazo` quedan como datos de SICAPITAL para
  visualización o reconsulta; no se persisten en columnas separadas.
- La justificación de la necesidad no se persiste y no se mapea a
  `JustificacionSeleccion`, porque ese campo pertenece a la selección de la
  oferta (paso 11).
- `OrdenadorGastoId` se envía con el tercero real que tiene el rol
  `ORDENADOR_DEL_GASTO` (`292829` en el entorno de pruebas) y es obligatorio en
  el `PUT` que completa el paso 2. Si SICAPITAL falla, el MF lo busca por
  nombre en Terceros con debounce; el MID solo recibe el Id.

### Campos obligatorios y editables

- `NumeroNecesidad` es obligatorio en el `POST`.
- `OrdenadorGastoId` es obligatorio cuando el `PUT` incluye el paso 2. Si ya
  está almacenado, se conserva cuando el `PUT` lo omite.
- `Vigencia`, `UnidadEjecutoraId`, `NumeroNecesidad`, `Titulo`, `Objetivo`,
  `Requisitos`, `Observaciones` y `PlazoEjecucion` se pueden corregir sobre la
  misma versión. Si se omiten se conservan; si llegan `null` o vacíos cuando
  son obligatorios, responden `400`.
- Un `PUT` que solo incluye campos del paso 1 se aplica de forma parcial, sin
  exigir el paso 2. Si el cuerpo incluye algún campo del paso 2, se validan
  dependencias, fechas, criterio y `OrdenadorGastoId`.
- El plan de acción es opcional.
- Los IDs opcionales de pasos posteriores (`ResponsableTerceroId`,
  `MedioPagoId`, `MetodoSeleccionId`, `TipoContratoId`) se validan `> 0`
  cuando llegan.
- `TipoBienServicioId` es la clasificación de la solicitud (#90/#93) y no
  forma parte de los pasos 1 y 2. No se acepta en `POST` ni en `PUT`; si llega,
  responde `400` como campo no permitido. El MID la calculará al gestionar
  ítems.
- La regla de 3 días hábiles y la longitud mínima del criterio de selección se
  validan en el MF, no en el MID. El plan de acción es opcional.

### Catálogo de unidades ejecutoras

El catálogo propio de Cotizaciones vive en Parámetros:

| Elemento | Valor |
|---|---|
| Área | `COTIZACIONES` — Gestión de Cotizaciones |
| Tipo | `UND_EJEC_COT` — Unidad Ejecutora de Cotización |
| Valores | `RECTORIA` — Rectoría; `IDEXUD` — IDEXUD |

El MID no expone el catálogo: el MF lo consulta por `CodigoAbreviacion` y envía
el `Id` seleccionado como `UnidadEjecutoraId`. Los scripts de inserción,
rollback y verificación están en
`agora_documentacion/docs/unidad-ejecutora-cotizacion/`.

### Creación y operación parcial

Secuencia:

1. `POST mst_solicitud_cotizacion`.
2. `POST hist_mst_solicitud_cotizacion`.
3. `POST hist_mst_solicitud_cotizacion_estado_hist`.

Si falla el maestro, responde `502` sin datos. Si falla la versión, intenta
eliminar lógicamente el maestro y responde `502` si la compensación funciona;
si la compensación falla o hay timeout, responde `206` con `Data.Id = 0`,
`Data.SolicitudId` (raíz) y `Data.VersionId = null`.
Si falla el historial de estado, responde `206` con `Id` (versión),
`SolicitudId` (raíz) y `VersionId` (alias). Los avisos viajan en
`MetaData.Errors` con `path`, `service`, `message` y `kind`.

### Configuración y arranque

`main.go` carga `.env` con `config.CargarDotEnv` antes de recargar
`conf/app.conf` con `beego.LoadAppConfig`. Las variables ya exportadas en el
proceso tienen prioridad sobre el archivo. Se configura CORS con
`CORS_ALLOWED_ORIGINS`, se propaga `Authorization` al contexto y se registran
`apistatus`, `security` y `customerror`.

El puerto local propuesto es `8084` para no chocar con Agora MID (`8080`). La
ruta es `/v1/solicitud` para alinearse con `/solicitud/:id/documento_requerido`.

### Rutas y documentación

Las rutas se generan desde las anotaciones `@router` de los controladores con
`bee generate routers`, que escribe `routers/commentsRouter.go`. `router.go`
solo declara el namespace y adjunta el controlador con `NSInclude`. El contrato
Swagger 2.0 se genera con `bee run -gendoc=true -downdoc=true`. Si se agrega o
cambia una ruta, se deben regenerar ambos artefactos.

### Respuesta

Envelope estándar:

```json
{
  "Success": true,
  "Status": "201",
  "Message": "Solicitud de cotización registrada en Borrador",
  "Data": {
    "Id": 20,
    "SolicitudId": 10,
    "VersionId": 20,
    "EstadoId": 8194,
    "Estado": "BORRADOR",
    "Solicitud": {}
  }
}
```

`Data.Id` es la versión (`hist_mst_solicitud_cotizacion.id`), `Data.SolicitudId`
la raíz (`mst_solicitud_cotizacion.id`), `Data.VersionId` un alias de `Data.Id`
y `Data.Solicitud` el registro del CRUD. `206` usa `MetaData.Errors`.

## Risks / Trade-offs

- **Cambio de identificador público:** `GET`/`PUT` reciben la versión y `POST`
  devuelve `Id` de versión con `SolicitudId` de raíz. El MF debe guardar
  `Data.Id` y usar `SolicitudId` cuando necesite la raíz. No hay integración
  previa, así que se hace corte limpio.
- **Sin transacción distribuida:** un fallo intermedio deja registros parciales;
  se mitiga con compensación y `206`.
- **Datos de SICAPITAL en vivo:** `Sede`, `CDP`, rubros, `ControlPresupuestal`,
  justificación, responsable y acuerdo marco no se persisten. El detalle depende
  de que SICAPITAL esté disponible; el snapshot JSONB queda como ampliación
  futura.
- **Ordenador del gasto:** es obligatorio en el `PUT` del paso 2. El MF envía
  el tercero real con rol `ORDENADOR_DEL_GASTO` (`292829` en pruebas). Si
  SICAPITAL falla, el MF lo busca por nombre en Terceros; el MID no valida el
  rol ni busca personas.
- **Catálogo de unidades ejecutoras:** se crea `UND_EJEC_COT` en Parámetros con
  `RECTORIA` e `IDEXUD`; el MF debe reemplazar el mock `1..4` por esos Ids.
- **Plan de acción estructurado:** el formulario solo captura el texto HTML; el
  detalle que espera código, eje y aprobación no tiene fuente en esta entrega.
- **Divergencia con la rama 96:** se reutilizan patrones
  (`parametros_codigo.go`, `controllers/comun.go`, envelope), pero no se fusiona
  la rama porque está incompleta. La integración de documentos requeridos queda
  para esa rama.
- **Concurrencia:** dos `POST` simultáneos pueden crear dos borradores para la
  misma necesidad. No se implementa idempotencia en esta entrega.

## Open Questions

No hay preguntas abiertas para los pasos 1 y 2. La decisión O3 quedó resuelta:
`Id` es la versión y `SolicitudId` la raíz. Quedan pendientes para alcances
posteriores:

- Snapshot `JSONB` de SICAPITAL cuando se pueda modificar `cotizaciones_crud`.
- Fuente estructurada del plan de acción (código, eje, aprobación).
- Idempotencia o deduplicación de borradores.
- Versionado de la solicitud después de la publicación.
- Validación del rol `ORDENADOR_DEL_GASTO` en el MID o en el proveedor de
  identidad.

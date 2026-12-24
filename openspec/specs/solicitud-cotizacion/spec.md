# solicitud-cotizacion Specification

## Purpose

Expone el registro base, la actualización del paso 2 y la recarga de una
solicitud de cotización en estado `BORRADOR_COT`. El MID orquesta
`cotizaciones_crud` y resuelve el estado en Parámetros; no accede directamente
a PostgreSQL.

```text
POST /v1/solicitud
PUT  /v1/solicitud/{id}
GET  /v1/solicitud/{id}
```

El `{id}` de `PUT` y `GET` es `hist_mst_solicitud_cotizacion.id` (la versión).
`POST` devuelve `Data.Id` (versión), `Data.SolicitudId`
(`mst_solicitud_cotizacion.id`) y `Data.VersionId` (alias de `Id`).

## Alcance

| Incluido | Detalle |
|---|---|
| Registro base | Crea `mst_solicitud_cotizacion`, la versión vigente y el estado `BORRADOR_COT`. |
| Actualización del paso 2 | Actualiza la misma versión vigente con dependencias, fechas, criterio y plan opcional. |
| Corrección del paso 1 | Permite editar la necesidad, vigencia, unidad y textos sobre la misma versión. |
| Recarga | Devuelve la versión activa identificada por `{id}` para hidratar el formulario. |
| Estado Borrador | Se resuelve por `EST_SOL_COT` + `BORRADOR_COT` en Parámetros. |
| Unidad ejecutora | Catálogo `UND_EJEC_COT` con `RECTORIA` e `IDEXUD`; el MF envía el Id. |
| Datos de SICAPITAL | CDP, rubros, sede, justificación, responsable y acuerdo se reconsultan en vivo. |
| Operación parcial | `206` con `MetaData.Errors` e IDs materializados. |
| Identificador de ruta | `{id}` es la versión (`hist_mst_solicitud_cotizacion.id`); la raíz viaja en `SolicitudId`. |
| Auditoría | Conserva `UsuarioCreacionId` y `FechaCreacion`; actualiza `UsuarioModificacionId` y `FechaModificacion`. |
| Contrato | Swagger/OAS 2, envelope estándar y solo `PUT` para actualizar. |

| Excluido | Motivo |
|---|---|
| Pasos 3 a 7 | Ítems, contratación, proveedores, documentos y revisión. |
| SICAPITAL real | El MF mantiene el mock. |
| Documentos requeridos | Los trabaja la rama 96. |
| Cambios de esquema | No se modifican tablas del CRUD. |
| Autenticación y ownership | Fase posterior. |
| `PATCH` | No se usa. |

## Payload de referencia

### Creación (paso 1)

```json
{
  "UsuarioCreacionId": 6635,
  "ResponsableTerceroId": 6635,
  "Vigencia": 2026,
  "UnidadEjecutoraId": 1,
  "NumeroNecesidad": "NEC-2026-00412",
  "Titulo": "Adquisición de servidores y componentes de red",
  "Objetivo": "Adquisición, instalación y puesta en marcha...",
  "Requisitos": "Soporte mínimo de 36 meses...",
  "Observaciones": "Condiciones ambientales TIER II...",
  "PlazoEjecucion": "45 días calendario"
}
```

Obligatorios: `UsuarioCreacionId`, `Vigencia`, `UnidadEjecutoraId`,
`NumeroNecesidad` y `Titulo`. `ResponsableTerceroId` es opcional y por defecto
toma el valor de `UsuarioCreacionId`.

### Actualización (paso 2)

```json
{
  "UsuarioModificacionId": 6635,
  "DependenciaSolicitanteId": 10,
  "DependenciaDestinoId": 20,
  "FechaApertura": "2026-03-02",
  "FechaCierre": "2026-03-23",
  "CriterioSeleccion": "<p>...</p>",
  "PlanAccion": "<p>...</p>",
  "OrdenadorGastoId": 292829
}
```

Los campos omitidos conservan su valor. Los enviados como `null` se limpian. Los
campos de solo lectura (`Id`, `MstSolicitudCotizacionId`, `EstadoId`,
`RegistroActual`, `Activo`, `FechaCreacion`, `UsuarioCreacionId`) no forman
parte del contrato y su envío responde `400`.

El `PUT` del paso 2 exige `OrdenadorGastoId` si la versión vigente aún no lo
tiene. Si ya está almacenado, se conserva cuando el cuerpo lo omite.

## Respuesta de referencia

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
    "Estado": "BORRADOR_COT",
    "Solicitud": {
      "Id": 20,
      "MstSolicitudCotizacionId": { "Id": 10 },
      "Vigencia": 2026,
      "EstadoId": 8194,
      "RegistroActual": true,
      "Titulo": "Adquisición de servidores y componentes de red"
    }
  }
}
```

`Data.Id` es la versión (`hist_mst_solicitud_cotizacion.id`), `Data.SolicitudId`
es la raíz (`mst_solicitud_cotizacion.id`), `Data.VersionId` es un alias de
`Data.Id` y `Data.Solicitud` es el registro del CRUD.

## Catálogos

| Catálogo | Código del tipo | Valores | Fuente |
|---|---|---|---|
| Estado de solicitud | `EST_SOL_COT` | `BORRADOR_COT` | Parámetros |
| Unidad ejecutora de cotización | `UND_EJEC_COT` | `RECTORIA`, `IDEXUD` | Parámetros |

El MID resuelve `BORRADOR_COT` por código. El catálogo de unidades ejecutoras lo
consume el MF; el MID solo almacena el `UnidadEjecutoraId` que recibe.

## Datos de SICAPITAL

El MID persiste la identificación de la necesidad (`NumeroNecesidad`,
`Vigencia`, `UnidadEjecutoraId`) y los textos técnicos que tienen columna. Los
datos sin columna (CDP, rubros, sede, `controlPresupuestal`, justificación de la
necesidad, responsable y acuerdo marco) se reconsultan en SICAPITAL con la
identificación de la necesidad. El `snapshot_sicapital JSONB` queda como
ampliación futura cuando se pueda modificar `cotizaciones_crud`.

## Campos obligatorios y editables

| Campo | `POST` | `PUT` |
|---|---|---|
| `NumeroNecesidad` | Obligatorio | Editable; si llega, obligatorio |
| `OrdenadorGastoId` | Opcional, `> 0` | Obligatorio si el `PUT` incluye el paso 2 |
| `Vigencia` | Obligatorio | Editable; si llega, obligatorio y `> 0` |
| `UnidadEjecutoraId` | Obligatorio | Editable; si llega, obligatorio y `> 0` |
| `Titulo` | Obligatorio | Editable; si llega, obligatorio |
| `DependenciaSolicitanteId`, `DependenciaDestinoId`, fechas y criterio | Opcional | Obligatorio cuando el `PUT` incluye el paso 2 |
| `PlanAccion` | Opcional | Opcional |
| `ResponsableTerceroId`, `MedioPagoId`, `MetodoSeleccionId`, `TipoContratoId` | Opcional, `> 0` | Opcional, `> 0` |

`TipoBienServicioId` (columna `hist_mst_solicitud_cotizacion.tipo_bien_servicio_id`)
es la clasificación de la solicitud y pertenece a la gestión de ítems
(#90/#93). No forma parte del contrato de los pasos 1 y 2: no se acepta en
`POST` ni en `PUT` y, si llega, responde `400` como campo no permitido. El MID
la calculará al gestionar los ítems.

La regla de 3 días hábiles y la longitud mínima del criterio de selección se
validan en el MF, no en el MID. El plan de acción es opcional.

## Requirements

### Requirement: Registro base en estado Borrador

El sistema SHALL exponer `POST /v1/solicitud`. El controlador SHALL leer y
validar el cuerpo, propagar el `context.Context` al servicio y construir la
respuesta estándar. El servicio SHALL crear el maestro
`mst_solicitud_cotizacion`, la versión vigente
`hist_mst_solicitud_cotizacion` con `EstadoId` del estado `BORRADOR_COT` y
`RegistroActual=true`, y el registro inicial en
`hist_mst_solicitud_cotizacion_estado_hist`.

La respuesta SHALL incluir `Data.Id` (versión), `Data.SolicitudId` (maestro),
`Data.VersionId` (alias de `Data.Id`), `Data.EstadoId`, `Data.Estado` y
`Data.Solicitud` con el registro persistido.

#### Scenario: Registro exitoso

- **WHEN** llega un `POST /v1/solicitud` con `UsuarioCreacionId`, `Vigencia`,
  `UnidadEjecutoraId` y `Titulo`
- **THEN** el MID crea el maestro, la versión vigente y el historial de estado
- **AND** la versión queda con `EstadoId` de `BORRADOR_COT`, `RegistroActual=true` y
  `Activo=true`
- **AND** responde `201` con `Data.Id` (versión), `Data.SolicitudId` (raíz) y
  `Data.VersionId` (alias de `Id`)

#### Scenario: Falta un obligatorio

- **WHEN** falta `UsuarioCreacionId`, `Vigencia`, `UnidadEjecutoraId` o `Titulo`
- **THEN** el MID responde `400` sin escribir en el CRUD

#### Scenario: Responsable por defecto

- **WHEN** no llega `ResponsableTerceroId`
- **THEN** el MID usa `UsuarioCreacionId` como responsable del estado inicial

#### Scenario: Número de necesidad compuesto

- **WHEN** `NumeroNecesidad` llega como `NEC-2026-00412`
- **THEN** el MID guarda el consecutivo numérico `412`

#### Scenario: Número de necesidad entero

- **WHEN** `NumeroNecesidad` llega como `412`
- **THEN** el MID guarda `412`

#### Scenario: Número de necesidad inválido

- **WHEN** `NumeroNecesidad` no es un entero ni un código `NEC-AAAA-NNNN`
- **THEN** el MID responde `400` sin escribir en el CRUD

### Requirement: Número de necesidad obligatorio

El `POST /v1/solicitud` SHALL exigir `NumeroNecesidad`. Si falta o llega vacío,
SHALL responder `400` sin escribir en el CRUD.

#### Scenario: Número de necesidad ausente

- **WHEN** el `POST` no incluye `NumeroNecesidad` o lo envía vacío
- **THEN** el MID responde `400` con un mensaje que indica que es obligatorio

#### Scenario: Número de necesidad válido

- **WHEN** el `POST` incluye `NumeroNecesidad`
- **THEN** el MID normaliza el valor y continúa con el registro

### Requirement: Ordenador del gasto obligatorio en el paso 2

El `PUT /v1/solicitud/{id}` SHALL exigir `OrdenadorGastoId` cuando la versión
vigente aún no lo tenga. Si ya está almacenado, SHALL conservarlo cuando el
cuerpo lo omita.

#### Scenario: Ordenador ausente sin valor almacenado

- **WHEN** la versión vigente no tiene `OrdenadorGastoId` y el `PUT` lo omite,
  envía `null` o envía `0`
- **THEN** el MID responde `400` sin escribir en el CRUD

#### Scenario: Ordenador enviado

- **WHEN** el `PUT` incluye un `OrdenadorGastoId` positivo
- **THEN** el MID lo guarda en la versión vigente

#### Scenario: Ordenador ya almacenado

- **WHEN** la versión vigente ya tiene `OrdenadorGastoId` y el `PUT` lo omite
- **THEN** el MID conserva el valor almacenado y responde `200`

### Requirement: Paso 1 editable sobre la misma versión

El `PUT /v1/solicitud/{id}` SHALL permitir corregir `Vigencia`,
`UnidadEjecutoraId`, `NumeroNecesidad`, `Titulo`, `Objetivo`, `Requisitos`,
`Observaciones`, `PlazoEjecucion` y `OrdenadorGastoId` sobre la misma versión.
Si el campo se omite, SHALL
conservar el valor almacenado. Si el campo llega `null` o vacío cuando es
obligatorio, SHALL responder `400`.

#### Scenario: Corrección de la necesidad

- **WHEN** el `PUT` envía una `Vigencia`, `UnidadEjecutoraId`,
  `NumeroNecesidad` o `Titulo` nuevo
- **THEN** el MID actualiza la misma versión identificada por `{id}`
- **AND** no crea otra solicitud ni otra versión
- **AND** responde `200`

#### Scenario: Vigencia nula

- **WHEN** el `PUT` envía `Vigencia` como `null`
- **THEN** el MID responde `400` sin escribir en el CRUD

### Requirement: IDs opcionales positivos

El `PUT` SHALL validar que los IDs opcionales de pasos posteriores sean
positivos cuando lleguen.

#### Scenario: ID opcional inválido

- **WHEN** el `PUT` envía `ResponsableTerceroId`, `MedioPagoId`,
  `MetodoSeleccionId` o `TipoContratoId` con valor `0` o negativo
- **THEN** el MID responde `400` sin escribir en el CRUD

`TipoBienServicioId` es la clasificación de la solicitud (#90/#93) y no forma
parte de los pasos 1 y 2. No se acepta en `POST` ni en `PUT`; si llega,
responde `400` como campo no permitido.

### Requirement: Actualización de la solicitud existente

El sistema SHALL exponer `PUT /v1/solicitud/{id}`, donde `{id}` es `hist_mst_solicitud_cotizacion.id`, y SHALL actualizar en sitio la versión en estado `BORRADOR_COT`, sea o no la vigente, sin crear otro maestro ni otra versión. También SHALL permitir actualizar una versión activa no vigente en estado `MODIFICANDO_SOL_COT`. En ambos casos SHALL conservar el estado almacenado y el valor de `RegistroActual`.

#### Scenario: Actualización del paso 2

- **WHEN** llega un `PUT /v1/solicitud/{id}` con dependencias, fechas, criterio, plan de acción opcional y `UsuarioModificacionId` para una versión `BORRADOR_COT`
- **THEN** el MID actualiza la versión identificada por `{id}`
- **AND** conserva `MstSolicitudCotizacionId`, `UsuarioCreacionId` y `FechaCreacion`
- **AND** responde `200` con `Data.Id` (versión) y `Data.SolicitudId` (raíz)

#### Scenario: Actualización parcial del paso 1

- **WHEN** llega un `PUT /v1/solicitud/{id}` que solo incluye campos del paso 1 para una versión `BORRADOR_COT`
- **THEN** el MID los aplica sobre la misma versión
- **AND** no exige que el paso 2 esté completo

#### Scenario: Estado distinto de Borrador

- **WHEN** la versión identificada por `{id}` no está en `BORRADOR_COT` ni en `MODIFICANDO_SOL_COT`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión inexistente

- **WHEN** el `{id}` no corresponde a una versión de solicitud
- **THEN** el MID responde `404`

#### Scenario: Versión no vigente

- **WHEN** la versión identificada por `{id}` tiene `RegistroActual=false` y no está en `BORRADOR_COT` ni en `MODIFICANDO_SOL_COT`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión en Borrador que no es la vigente

- **WHEN** la versión está en `BORRADOR_COT`, activa, con `RegistroActual=false`
- **THEN** el MID la actualiza en sitio
- **AND** envía al CRUD `RegistroActual=false`
- **AND** responde `200`

#### Scenario: Edición de una versión en Modificando

- **WHEN** la versión está activa, con `RegistroActual=false` y en estado `MODIFICANDO_SOL_COT`, y llega un `PUT` válido
- **THEN** el MID actualiza esa misma versión
- **AND** conserva `EstadoId` de `MODIFICANDO_SOL_COT` y `RegistroActual=false`
- **AND** responde `200`

#### Scenario: Modificando vigente

- **WHEN** una versión en `MODIFICANDO_SOL_COT` tiene `RegistroActual=true`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión inactiva

- **WHEN** la versión identificada por `{id}` tiene `Activo=false`
- **THEN** el MID responde `404` sin escribir en el CRUD

#### Scenario: Raíz inactiva

- **WHEN** la versión está activa, pero su `mst_solicitud_cotizacion` está inactiva
- **THEN** el MID responde `404`

### Requirement: Mezcla del cuerpo de actualización

El `PUT` SHALL aceptar el objeto completo de actualización. Los campos omitidos
SHALL conservar su valor almacenado. Los campos enviados como `null` SHALL
limpiar el valor. Los campos de solo lectura SHALL conservarse desde el registro
almacenado o desde la ruta. Un campo desconocido SHALL responder `400`.

#### Scenario: Campo omitido

- **WHEN** el cuerpo omite `Objetivo`
- **THEN** el `Objetivo` almacenado se conserva

#### Scenario: Campo nulo

- **WHEN** el cuerpo envía `"Objetivo": null`
- **THEN** el `Objetivo` se limpia en la versión vigente

#### Scenario: Campo desconocido

- **WHEN** el cuerpo incluye un campo fuera del contrato
- **THEN** el MID responde `400` sin escribir en el CRUD

#### Scenario: Intento de cambiar el creador

- **WHEN** el cuerpo incluye `UsuarioCreacionId`
- **THEN** el MID responde `400` porque es un campo de solo lectura

### Requirement: Recarga de la solicitud

El sistema SHALL exponer `GET /v1/solicitud/{id}`, donde `{id}` es `hist_mst_solicitud_cotizacion.id`, y SHALL devolver la versión identificada por `{id}`, sea o no la vigente, siempre que esté activa. La respuesta SHALL incluir `Data.MaxDetSolicitudCotizacionId`: el máximo de `det_solicitud_cotizacion_id` de todos los `hist_det_solicitud_cotizacion` cuyo `mst_solicitud_cotizacion_id` coincide con el del maestro de la versión, sin filtrar por relaciones activas, por estado del ítem ni por versión. Si la solicitud no tiene ítems, el valor es `0`.

#### Scenario: Recarga exitosa

- **WHEN** existe una versión activa y su maestro está activo
- **THEN** el MID responde `200` con `Data.Id` (versión), `Data.SolicitudId` (raíz) y `Data.Solicitud`

#### Scenario: Recarga inexistente

- **WHEN** el `{id}` no corresponde a una versión de solicitud
- **THEN** el MID responde `404`

#### Scenario: Versión no vigente

- **WHEN** la versión está activa, pero tiene `RegistroActual=false`
- **THEN** el MID responde `200` con esa versión

#### Scenario: Versión inactiva

- **WHEN** la versión identificada por `{id}` tiene `Activo=false`
- **THEN** el MID responde `404`

#### Scenario: Raíz inactiva

- **WHEN** la versión está activa, pero su `mst_solicitud_cotizacion` está inactiva
- **THEN** el MID responde `404`

#### Scenario: Máximo con ítems activos e inactivos

- **WHEN** la solicitud tiene `hist_det` con `det_solicitud_cotizacion_id` 3, 7 y 5, y algunas de sus relaciones con esta versión están inactivas
- **THEN** el MID responde `200` con `Data.MaxDetSolicitudCotizacionId` igual a 7

#### Scenario: Máximo incluye ítems de otras versiones

- **WHEN** otra versión de la misma solicitud tiene un `hist_det` con `det_solicitud_cotizacion_id` 9 que no está relacionado con la versión consultada
- **THEN** el MID responde `200` con `Data.MaxDetSolicitudCotizacionId` igual a 9

#### Scenario: Solicitud sin ítems

- **WHEN** la solicitud no tiene ningún `hist_det`
- **THEN** el MID responde `200` con `Data.MaxDetSolicitudCotizacionId` igual a 0

#### Scenario: Ítems de otra solicitud no cuentan

- **WHEN** otra solicitud tiene un `hist_det` con `det_solicitud_cotizacion_id` 20
- **THEN** ese valor no afecta `Data.MaxDetSolicitudCotizacionId` de esta solicitud

### Requirement: Estado Borrador por catálogo

El sistema SHALL resolver el Id de `BORRADOR_COT` consultando Parámetros por
`CodigoAbreviacion` con el tipo `EST_SOL_COT`. No SHALL depender de un Id fijo.

#### Scenario: Resolución exitosa

- **WHEN** Parámetros devuelve el parámetro `BORRADOR_COT` del tipo `EST_SOL_COT`
- **THEN** el MID usa ese Id en la versión y en el historial de estado

#### Scenario: Parámetros no disponible

- **WHEN** Parámetros no responde o devuelve una respuesta inválida
- **THEN** el MID responde `502` y no escribe en el CRUD

#### Scenario: Token rechazado

- **WHEN** Parámetros responde `401` o `403`
- **THEN** el MID responde `401` o `403` para que el MF renueve el token

#### Scenario: Estado inexistente

- **WHEN** Parámetros no contiene `BORRADOR_COT` en `EST_SOL_COT`
- **THEN** el MID responde `500` por configuración incompleta

### Requirement: Unidad ejecutora desde catálogo

El MID SHALL recibir `UnidadEjecutoraId` como entero y SHALL almacenarlo. El MF
SHALL resolver el catálogo `UND_EJEC_COT` en Parámetros y enviar el Id
seleccionado. El MID no SHALL exponer ni hardcodear los Ids del catálogo.

#### Scenario: Rectoría

- **WHEN** el MF resuelve el valor `RECTORIA` del tipo `UND_EJEC_COT`
- **THEN** envía su Id como `UnidadEjecutoraId`

#### Scenario: IDEXUD

- **WHEN** el MF resuelve el valor `IDEXUD` del tipo `UND_EJEC_COT`
- **THEN** envía su Id como `UnidadEjecutoraId`

#### Scenario: Catálogo no disponible

- **WHEN** el MF no puede consultar `UND_EJEC_COT`
- **THEN** bloquea el avance y no envía un Id inventado

### Requirement: Datos de SICAPITAL no persistidos

El MID SHALL persistir la identificación de la necesidad (`NumeroNecesidad`,
`Vigencia`, `UnidadEjecutoraId`) y los textos técnicos que tienen columna. Los
datos de SICAPITAL sin columna (CDP, rubros, sede, justificación, responsable y
acuerdo marco) SHALL reconsultarse en SICAPITAL por el MF.

#### Scenario: Recarga de la solicitud

- **WHEN** el MF recarga una solicitud guardada
- **THEN** reconsulta SICAPITAL con `NumeroNecesidad`, `Vigencia` y
  `UnidadEjecutoraId`
- **AND** reconstruye las tarjetas de presupuesto, sede, justificación,
  responsable y acuerdo marco

#### Scenario: SICAPITAL no disponible

- **WHEN** el MF no puede reconsultar SICAPITAL
- **THEN** muestra las secciones dependientes como no disponibles, sin inventar
  datos

### Requirement: Operación parcial

La creación SHALL reportar `206` cuando alguna de las escrituras posteriores al
maestro falle, conservando los identificadores ya materializados y publicando
los avisos en `MetaData.Errors`.

#### Scenario: Falla la versión vigente

- **WHEN** se crea el maestro pero falla `hist_mst_solicitud_cotizacion`
- **THEN** el MID intenta eliminar lógicamente el maestro
- **AND** responde `502` si la compensación funciona; si falla, `206` con
  `Data.Id = 0`, `Data.SolicitudId` (raíz) y `Data.VersionId = null`

#### Scenario: Falla el historial de estado

- **WHEN** se crean el maestro y la versión pero falla
  `hist_mst_solicitud_cotizacion_estado_hist`
- **THEN** el MID responde `206` con `Data.Id` (versión) y
  `Data.SolicitudId` (raíz)
- **AND** publica el aviso en `MetaData.Errors`

### Requirement: Validación de fechas

El sistema SHALL validar que `FechaApertura` y `FechaCierre` tengan formato
`YYYY-MM-DD` y que el cierre sea posterior a la apertura cuando ambos estén
presentes.

#### Scenario: Fecha inválida

- **WHEN** una fecha no tiene formato `YYYY-MM-DD`
- **THEN** el MID responde `400` sin escribir en el CRUD

#### Scenario: Cierre anterior a la apertura

- **WHEN** `FechaCierre` es anterior o igual a `FechaApertura`
- **THEN** el MID responde `400` sin escribir en el CRUD

### Requirement: Contrato de respuesta y errores

El sistema SHALL responder con el envelope estándar `Success`, `Status` string,
`Message`, `Data` y `MetaData` opcional. Los errores SHALL usar los códigos
`400`, `401`, `403`, `404`, `409`, `500`, `502` y `206`.

#### Scenario: Error de validación

- **WHEN** la petición no cumple el contrato
- **THEN** el MID responde `400` con `Success=false`

#### Scenario: Error del CRUD

- **WHEN** `cotizaciones_crud` no responde o devuelve una respuesta inválida
- **THEN** el MID responde `502` con `Success=false`

### Requirement: Sin PATCH

El sistema SHALL actualizar solicitudes únicamente con `PUT`. No SHALL exponer
ni aceptar `PATCH`.

#### Scenario: Actualización

- **WHEN** el MF actualiza una solicitud
- **THEN** usa `PUT /v1/solicitud/{id}`

### Requirement: Control de concurrencia en escrituras de la versión

El sistema SHALL comparar `FechaModificacion` de la versión antes de escribirla en el CRUD, en toda escritura de `hist_mst_solicitud_cotizacion`, incluida la de la clasificación. Si la fecha cambió desde la lectura inicial, SHALL releer la versión y repetir la escritura una vez.

#### Scenario: Sin cambio concurrente

- **WHEN** `FechaModificacion` no cambió entre la lectura y la escritura
- **THEN** el MID escribe la versión sin releerla

#### Scenario: Cambio concurrente resuelto en el reintento

- **WHEN** `FechaModificacion` cambió y en la nueva lectura no vuelve a cambiar
- **THEN** el MID escribe la versión con los datos de la nueva lectura

#### Scenario: Cambio concurrente repetido

- **WHEN** `FechaModificacion` vuelve a cambiar durante el reintento
- **THEN** el MID responde `409` sin escribir la versión

### Requirement: Listado de una versión prioritaria por solicitud

Los endpoints de listado de solicitante y encargado SHALL devolver una sola versión activa por solicitud cuando no se envía `estados`. La selección SHALL priorizar `MODIFICANDO_SOL_COT`, luego `EN_REVISION_ORD_COT` y después `RegistroActual=true`.

#### Scenario: Modificación en curso

- **WHEN** una solicitud tiene una versión activa en `MODIFICANDO_SOL_COT`
- **THEN** el listado devuelve esa versión en lugar de la versión con `RegistroActual=true`

#### Scenario: Modificación en revisión

- **WHEN** una solicitud no tiene una versión en `MODIFICANDO_SOL_COT` y tiene una versión activa en `EN_REVISION_ORD_COT`
- **THEN** el listado devuelve la versión en `EN_REVISION_ORD_COT` en lugar de la versión con `RegistroActual=true`

#### Scenario: Sin modificación abierta

- **WHEN** una solicitud no tiene una versión activa en los estados prioritarios
- **THEN** el listado devuelve su versión activa con `RegistroActual=true`

#### Scenario: Datos incumplen unicidad de estados prioritarios

- **WHEN** el CRUD detecta más de una versión activa elegible en los estados prioritarios para una solicitud
- **THEN** el MID responde `502` con un error explícito de integridad
- **AND** no devuelve una de las versiones arbitrariamente

#### Scenario: Paginación después de seleccionar versiones

- **WHEN** se solicita una página del listado sin `estados`
- **THEN** el CRUD selecciona una versión por solicitud antes de aplicar orden y paginación
- **AND** `Total` cuenta las versiones seleccionadas antes del offset y el límite

### Requirement: Filtro de listado por IDs de estado

El parámetro `estados` SHALL aceptar uno o más IDs numéricos de `EST_SOL_COT` separados por `|`. El MID SHALL enviar esos IDs al CRUD sin resolverlos como códigos de texto, y SHALL devolver todas las versiones activas coincidentes sin aplicar la selección prioritaria ni el fallback.

#### Scenario: Varios estados solicitados

- **WHEN** la petición incluye `estados=8461|8462`
- **THEN** el MID consulta el CRUD por esos IDs
- **AND** devuelve todas las versiones activas coincidentes, incluidas varias versiones de una solicitud
- **AND** `Total` y la paginación cuentan versiones coincidentes

#### Scenario: ID de estado válido sin coincidencias

- **WHEN** `estados` contiene un ID numérico positivo sin versiones coincidentes
- **THEN** el MID responde `200` con `Total=0` y una lista vacía

#### Scenario: Lista de estados inválida

- **WHEN** `estados` está vacío, contiene un valor no numérico o un ID no positivo
- **THEN** el MID responde `400` sin consultar el CRUD

#### Scenario: Estado legado

- **WHEN** la petición incluye el parámetro legado `estado` en lugar de `estados`
- **THEN** el MID no usa ese parámetro para filtrar versiones

## Fuera de alcance

- Pasos 3 a 7 de la solicitud.
- Integración real con SICAPITAL.
- Documentos requeridos.
- Cambios de esquema en `cotizaciones_crud`.
- Autenticación y ownership.
- Idempotencia o deduplicación de borradores.
- Versionado posterior a la publicación.
- Snapshot `JSONB` de SICAPITAL mientras no se pueda modificar `cotizaciones_crud`.
- Fuente estructurada del plan de acción (código, eje, aprobación).

# solicitud-cotizacion Specification

## Purpose

Expone el registro base, la actualización del paso 2 y la recarga de una
solicitud de cotización en estado `BORRADOR`. El MID orquesta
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
| Registro base | Crea `mst_solicitud_cotizacion`, la versión vigente y el estado `BORRADOR`. |
| Actualización del paso 2 | Actualiza la misma versión vigente con dependencias, fechas, criterio y plan opcional. |
| Corrección del paso 1 | Permite editar la necesidad, vigencia, unidad y textos sobre la misma versión. |
| Recarga | Devuelve la versión activa identificada por `{id}` para hidratar el formulario. |
| Estado Borrador | Se resuelve por `EST_SOL_COT` + `BORRADOR` en Parámetros. |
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
    "Estado": "BORRADOR",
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
| Estado de solicitud | `EST_SOL_COT` | `BORRADOR` | Parámetros |
| Unidad ejecutora de cotización | `UND_EJEC_COT` | `RECTORIA`, `IDEXUD` | Parámetros |

El MID resuelve `BORRADOR` por código. El catálogo de unidades ejecutoras lo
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

El sistema SHALL exponer `POST /v1/solicitud` y SHALL crear el maestro, la
versión vigente y el historial de estado inicial.

#### Scenario: Registro exitoso

- **WHEN** llega un `POST /v1/solicitud` con los campos obligatorios
- **THEN** el MID crea `mst_solicitud_cotizacion`, `hist_mst_solicitud_cotizacion` e
  `hist_mst_solicitud_cotizacion_estado_hist`
- **AND** la versión queda con `EstadoId` de `BORRADOR`, `RegistroActual=true` y
  `Activo=true`
- **AND** responde `201` con `Data.Id` (versión), `Data.SolicitudId` (raíz) y
  `Data.VersionId` (alias de `Id`)

#### Scenario: Falta un obligatorio

- **WHEN** falta `UsuarioCreacionId`, `Vigencia`, `UnidadEjecutoraId` o `Titulo`
- **THEN** el MID responde `400` sin escribir en el CRUD

#### Scenario: Número de necesidad

- **WHEN** `NumeroNecesidad` llega como `NEC-2026-00412` o `412`
- **THEN** el MID guarda el consecutivo numérico `412`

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

### Requirement: Actualización de la solicitud existente

El sistema SHALL exponer `PUT /v1/solicitud/{id}`, donde `{id}` es
`hist_mst_solicitud_cotizacion.id`, y SHALL actualizar en sitio la versión
vigente en estado `BORRADOR`, sin crear otro maestro ni otra versión.

#### Scenario: Actualización del paso 2

- **WHEN** llega un `PUT /v1/solicitud/{id}` con dependencias, fechas, criterio,
  plan de acción opcional y `UsuarioModificacionId`
- **THEN** el MID actualiza la versión identificada por `{id}`
- **AND** conserva `MstSolicitudCotizacionId`, `UsuarioCreacionId` y
  `FechaCreacion`
- **AND** responde `200` con `Data.Id` (versión) y `Data.SolicitudId` (raíz)

#### Scenario: Actualización parcial del paso 1

- **WHEN** llega un `PUT /v1/solicitud/{id}` que solo incluye campos del paso 1
- **THEN** el MID los aplica sobre la misma versión
- **AND** no exige que el paso 2 esté completo

#### Scenario: Estado distinto de Borrador

- **WHEN** la versión identificada por `{id}` no está en estado `BORRADOR`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión inexistente

- **WHEN** el `{id}` no corresponde a una versión de solicitud
- **THEN** el MID responde `404`

#### Scenario: Versión no vigente

- **WHEN** la versión existe, está activa pero tiene `RegistroActual=false`
- **THEN** el MID responde `409` sin escribir en el CRUD

#### Scenario: Versión inactiva

- **WHEN** la versión existe pero tiene `Activo=false`
- **THEN** el MID responde `404`

#### Scenario: Raíz inactiva

- **WHEN** la versión es vigente pero su `mst_solicitud_cotizacion` está inactiva
- **THEN** el MID responde `404`

### Requirement: Mezcla del cuerpo de actualización

El `PUT` SHALL conservar los campos omitidos, limpiar los enviados como `null` y
rechazar los campos desconocidos.

#### Scenario: Campo omitido

- **WHEN** el cuerpo omite `Objetivo`
- **THEN** el `Objetivo` almacenado se conserva

#### Scenario: Campo nulo

- **WHEN** el cuerpo envía `"Objetivo": null`
- **THEN** el `Objetivo` se limpia en la versión vigente

#### Scenario: Campo desconocido

- **WHEN** el cuerpo incluye un campo fuera del contrato
- **THEN** el MID responde `400` sin escribir en el CRUD

### Requirement: Recarga de la solicitud

El sistema SHALL exponer `GET /v1/solicitud/{id}`, donde `{id}` es
`hist_mst_solicitud_cotizacion.id`, y SHALL devolver la versión activa
identificada por `{id}`, sea vigente o histórica.

#### Scenario: Recarga exitosa

- **WHEN** existe una versión activa y su maestro está activo
- **THEN** el MID responde `200` con `Data.Id` (versión), `Data.SolicitudId`
  (raíz) y `Data.Solicitud`

#### Scenario: Recarga inexistente

- **WHEN** el `{id}` no corresponde a una versión de solicitud
- **THEN** el MID responde `404`

#### Scenario: Versión no vigente

- **WHEN** la versión existe, está activa pero tiene `RegistroActual=false`
- **THEN** el MID responde `200` con los datos de esa versión histórica

#### Scenario: Versión inactiva

- **WHEN** la versión existe pero tiene `Activo=false`
- **THEN** el MID responde `404`

#### Scenario: Raíz inactiva

- **WHEN** la versión es vigente pero su `mst_solicitud_cotizacion` está inactiva
- **THEN** el MID responde `404`

### Requirement: Estado Borrador por catálogo

El sistema SHALL resolver `BORRADOR` por `CodigoAbreviacion` en Parámetros.

#### Scenario: Resolución exitosa

- **WHEN** Parámetros devuelve el parámetro `BORRADOR` del tipo `EST_SOL_COT`
- **THEN** el MID usa ese Id en la versión y el historial de estado

#### Scenario: Parámetros no disponible

- **WHEN** Parámetros no responde o devuelve una respuesta inválida
- **THEN** el MID responde `502` y no escribe en el CRUD

#### Scenario: Token rechazado

- **WHEN** Parámetros responde `401` o `403`
- **THEN** el MID responde `401` o `403`

#### Scenario: Estado inexistente

- **WHEN** Parámetros no contiene `BORRADOR` en `EST_SOL_COT`
- **THEN** el MID responde `500`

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

El MID SHALL persistir la identificación de la necesidad y los textos técnicos
con columna. Los datos de SICAPITAL sin columna SHALL reconsultarse en SICAPITAL
por el MF.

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

La creación SHALL reportar `206` cuando falle una escritura posterior al
maestro, conservando los IDs materializados y publicando avisos.

#### Scenario: Falla la versión vigente

- **WHEN** se crea el maestro pero falla la versión
- **THEN** el MID intenta eliminar lógicamente el maestro
- **AND** responde `502` si la compensación funciona; si falla, `206` con
  `Data.Id = 0`, `Data.SolicitudId` (raíz) y `Data.VersionId = null`

#### Scenario: Falla el historial de estado

- **WHEN** se crean el maestro y la versión pero falla el historial de estado
- **THEN** el MID responde `206` con `Data.Id` (versión) y `Data.SolicitudId`
  (raíz)
- **AND** publica el aviso en `MetaData.Errors`

### Requirement: Validación de fechas

El sistema SHALL validar el formato `YYYY-MM-DD` y que el cierre sea posterior a
la apertura.

#### Scenario: Fecha inválida

- **WHEN** una fecha no tiene formato `YYYY-MM-DD`
- **THEN** el MID responde `400`

#### Scenario: Cierre anterior a la apertura

- **WHEN** `FechaCierre` es anterior o igual a `FechaApertura`
- **THEN** el MID responde `400`

### Requirement: Contrato de respuesta y errores

El sistema SHALL responder con el envelope `Success`, `Status` string,
`Message`, `Data` y `MetaData` opcional.

#### Scenario: Error de validación

- **WHEN** la petición no cumple el contrato
- **THEN** el MID responde `400` con `Success=false`

#### Scenario: Error del CRUD

- **WHEN** `cotizaciones_crud` no responde o devuelve una respuesta inválida
- **THEN** el MID responde `502` con `Success=false`

### Requirement: Sin PATCH

El sistema SHALL actualizar solicitudes únicamente con `PUT`.

#### Scenario: Actualización

- **WHEN** el MF actualiza una solicitud
- **THEN** usa `PUT /v1/solicitud/{id}`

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

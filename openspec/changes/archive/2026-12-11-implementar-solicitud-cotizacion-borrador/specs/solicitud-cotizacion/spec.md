# Spec Delta

## Purpose

Expone el registro base, la actualización del paso 2 y la recarga de una
solicitud de cotización en estado `BORRADOR`, orquestando `cotizaciones_crud` y
resolviendo el estado en Parámetros. El MID no accede directamente a
PostgreSQL.

```text
POST /v1/solicitud
PUT  /v1/solicitud/{id}
GET  /v1/solicitud/{id}
```

El `{id}` de `PUT` y `GET` es `hist_mst_solicitud_cotizacion.id` (la versión).
`POST` devuelve `Data.Id` (versión), `Data.SolicitudId`
(`mst_solicitud_cotizacion.id`) y `Data.VersionId` (alias de `Id`).

## ADDED Requirements

### Requirement: Registro base en estado Borrador

El sistema SHALL exponer `POST /v1/solicitud`. El controlador SHALL leer y
validar el cuerpo, propagar el `context.Context` al servicio y construir la
respuesta estándar. El servicio SHALL crear el maestro
`mst_solicitud_cotizacion`, la versión vigente
`hist_mst_solicitud_cotizacion` con `EstadoId` del estado `BORRADOR` y
`RegistroActual=true`, y el registro inicial en
`hist_mst_solicitud_cotizacion_estado_hist`.

La respuesta SHALL incluir `Data.Id` (versión), `Data.SolicitudId` (maestro),
`Data.VersionId` (alias de `Data.Id`), `Data.EstadoId`, `Data.Estado` y
`Data.Solicitud` con el registro persistido.

#### Scenario: Registro exitoso

- **WHEN** llega un `POST /v1/solicitud` con `UsuarioCreacionId`, `Vigencia`,
  `UnidadEjecutoraId` y `Titulo`
- **THEN** el MID crea el maestro, la versión vigente y el historial de estado
- **AND** la versión queda con `EstadoId` de `BORRADOR`, `RegistroActual=true` y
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

El sistema SHALL exponer `PUT /v1/solicitud/{id}`, donde `{id}` es
`hist_mst_solicitud_cotizacion.id`. El servicio SHALL exigir que la versión
identificada por `{id}` esté vigente y en estado `BORRADOR`, SHALL conservar
`MstSolicitudCotizacionId`, `UsuarioCreacionId` y `FechaCreacion` almacenados y
SHALL actualizar en sitio la misma fila de
`hist_mst_solicitud_cotizacion`. No SHALL crear otro maestro ni otra versión.

#### Scenario: Actualización del paso 2

- **WHEN** llega un `PUT /v1/solicitud/{id}` con dependencias, fechas, criterio
  de selección, plan de acción opcional y `UsuarioModificacionId`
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

El sistema SHALL exponer `GET /v1/solicitud/{id}`, donde `{id}` es
`hist_mst_solicitud_cotizacion.id`. El servicio SHALL consultar la versión
activa identificada por `{id}`, sea vigente o histórica, y su maestro activo, y
devolver `Data.Id` (versión), `Data.SolicitudId` (raíz), `Data.VersionId`
(alias), `Data.EstadoId`, `Data.Estado` y `Data.Solicitud`.

#### Scenario: Recarga exitosa

- **WHEN** existe una versión activa y su maestro está activo
- **THEN** el MID responde `200` con `Data.Id` (versión) y `Data.SolicitudId`
  (raíz)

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

El sistema SHALL resolver el Id de `BORRADOR` consultando Parámetros por
`CodigoAbreviacion` con el tipo `EST_SOL_COT`. No SHALL depender de un Id fijo.

#### Scenario: Resolución exitosa

- **WHEN** Parámetros devuelve el parámetro `BORRADOR` del tipo `EST_SOL_COT`
- **THEN** el MID usa ese Id en la versión y en el historial de estado

#### Scenario: Parámetros no disponible

- **WHEN** Parámetros no responde o devuelve una respuesta inválida
- **THEN** el MID responde `502` y no escribe en el CRUD

#### Scenario: Token rechazado

- **WHEN** Parámetros responde `401` o `403`
- **THEN** el MID responde `401` o `403` para que el MF renueve el token

#### Scenario: Estado inexistente

- **WHEN** Parámetros no contiene `BORRADOR` en `EST_SOL_COT`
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

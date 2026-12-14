# Proposal

## Why

El asistente de creación de solicitudes de cotización del MF hoy solo guarda el
avance en `localStorage`. No existe un endpoint del MID que registre la
solicitud, asigne el estado `BORRADOR` ni devuelva los identificadores que el
formulario necesita para continuar su edición.

Sin ese registro, el paso 2 no puede actualizar una solicitud existente y el
formulario no puede recuperar los datos persistidos al recargar. Tampoco existe
un contrato que distinga un registro exitoso, un fallo y una operación parcial.

## What Changes

- Se expone `POST /v1/solicitud` para crear la solicitud base del paso 1 en
  estado `BORRADOR`.
- Se expone `PUT /v1/solicitud/{id}` para actualizar la versión vigente con los
  datos complementarios del paso 2. El `{id}` es
  `hist_mst_solicitud_cotizacion.id`.
- Se expone `GET /v1/solicitud/{id}` para recuperar la versión vigente y
  recargar el formulario. El `{id}` es
  `hist_mst_solicitud_cotizacion.id`.
- La respuesta de `POST` devuelve `Data.Id` (versión), `Data.SolicitudId`
  (`mst_solicitud_cotizacion.id`) y `Data.VersionId` como alias de `Id`.
- La creación escribe el maestro, la versión vigente y el historial de estado
  inicial en `cotizaciones_crud`.
- El estado `BORRADOR` se resuelve por `CodigoAbreviacion` en Parámetros
  (`EST_SOL_COT`), no por Id fijo.
- Se agrega el catálogo `UND_EJEC_COT` en Parámetros con los valores
  `RECTORIA` e `IDEXUD`; el MF envía el Id seleccionado.
- Los datos de SICAPITAL sin columna (CDP, rubros, sede, justificación,
  responsable y acuerdo marco) se reconsultan en vivo. El snapshot `JSONB`
  queda como ampliación futura cuando se pueda modificar `cotizaciones_crud`.
- La actualización mezcla el cuerpo sobre la versión vigente: los campos
  omitidos se conservan y los enviados como `null` se limpian.
- El `POST` exige `NumeroNecesidad` y el `PUT` exige `OrdenadorGastoId` cuando
  incluye el paso 2 y aún no está almacenado.
- `Vigencia`, `UnidadEjecutoraId`, `NumeroNecesidad`, `Titulo` y los textos del
  paso 1 se pueden corregir sobre la misma versión; el `PUT` parcial del paso 1
  no exige el paso 2 completo.
- El plan de acción del paso 2 es opcional.
- La operación parcial se reporta con `206` e `MetaData.Errors`, conservando los
  identificadores ya materializados.
- `main.go` carga `.env` automáticamente al iniciar con `bee run` y recarga
  `conf/app.conf` después de definir las variables.
- Se documenta el contrato con anotaciones Swagger/OAS 2 y se genera
  `swagger/swagger.yml`.
- Se agrega la estructura OpenSpec del proyecto y la spec de la capacidad.

Fuera de alcance: pasos 3 a 7, integración real con SICAPITAL, documentos
requeridos, cambios de esquema, autenticación y ownership, e integración del
MF con el MID.

## Capabilities

### New Capabilities

- `solicitud-cotizacion`: registro base en `BORRADOR`, actualización del paso 2,
  recarga y operación parcial de la solicitud de cotización.

### Modified Capabilities

Ninguna capacidad existente cambia.

## Impact

- **Código nuevo:** `config/dotenv.go`, `config/cors.go`, `controllers/comun.go`,
  `controllers/solicitud.go`, `models/solicitud.go`, `services/api_response.go`,
  `services/parametros_codigo.go` y `services/solicitud.go`.
- **Código modificado:** `main.go`, `routers/router.go`, `utils/response.go`,
  `services/cotizaciones.go`, `.env.example`, `README.md`.
- **OpenSpec:** `openspec/config.yaml`, el cambio
  `implementar-solicitud-cotizacion-borrador` y la spec vigente.
- **Parámetros:** scripts SQL del catálogo `UND_EJEC_COT` en
  `agora_documentacion/docs/unidad-ejecutora-cotizacion/`.
- **Pruebas:** servicio con CRUD simulado, controlador con servicio fake,
  resolución de Parámetros y verificación E2E contra PostgreSQL local.
- **Configuración:** puerto local `8084`, `PARAMETROS_SERVICE` con `/v1/`,
  `COTIZACIONES_TIPO_PARAMETRO_ESTADO_SOLICITUD=EST_SOL_COT` y
  `COTIZACIONES_CODIGO_ESTADO_BORRADOR=BORRADOR`.

# Proposal

## Why

El listado actual devuelve solo versiones con `RegistroActual=true`, por lo que
el MF no puede encontrar una modificación abierta; traer todas las versiones al
MID para seleccionar y paginar tampoco ofrece un `Total` consistente ni escala.
Además, una modificación se crea hoy como `BORRADOR_COT`, lo que confunde un
borrador inicial con una versión que está en edición restringida.

## Estado de la dependencia CRUD

El endpoint especializado ya está implementado, documentado en OpenAPI y
verificado en `cotizaciones_crud`. La ruta acordada es
`GET /v1/solicitudes-cotizacion/listado-versiones`; su contrato detallado está
en `agora_documentacion:docs/integracion-mid/cotizaciones/plan-endpoints-mid.md`
y en el plan CRUD
`agora_documentacion:docs/integracion-mid/plans/issue-107/listado-versiones-solicitud-crud/`.
Este cambio OpenSpec cubre únicamente el consumo desde el MID y los cambios de
negocio indicados abajo.

## What Changes

- **BREAKING**: reemplazar el filtro numérico singular `estado` por
  `estados`, una lista de IDs numéricos separados por `|`. Los IDs se consultan
  directamente; un ID sin coincidencias produce un resultado vacío. El parámetro
  legado `estado` deja de aplicarse.
- Sin `estados`, devolver una versión por solicitud: primero
  `MODIFICANDO_SOL_COT`, luego `EN_REVISION_ORD_COT` y, si no hay una versión en
  esos estados, la versión con `RegistroActual=true`.
- Con `estados`, devolver todas las versiones activas coincidentes, sin fallback
  a la versión actual. La paginación y `Total` cuentan versiones.
- Abrir las versiones de modificación en `MODIFICANDO_SOL_COT`, incluido su
  historial de estado, y tratar `MODIFICANDO_SOL_COT` o
  `EN_REVISION_ORD_COT` como modificación abierta al impedir aperturas duplicadas.
- Mantener editable una versión no vigente en `MODIFICANDO_SOL_COT` mediante la
  actualización de solicitud y las operaciones individuales de ítems. Las
  versiones en `EN_REVISION_ORD_COT` no se editan; el cargue masivo no se habilita
  para modificaciones.
- Consumir el endpoint especializado del CRUD para filtrar, seleccionar,
  ordenar, contar y paginar en la base de datos. Un conjunto con más de una
  versión activa en los estados prioritarios es un error de integridad; el MID
  no escogerá una fila arbitraria.
- No corregir en este cambio la ruta del editor del MF.

## Capabilities

### New Capabilities

Ninguna.

### Modified Capabilities

- `solicitud-cotizacion`: selección y paginación del listado; actualización de
  una versión no vigente en `MODIFICANDO_SOL_COT`.
- `modificacion-solicitud-cotizacion`: estado e historial de apertura y
  definición de modificación abierta.
- `items-solicitud-cotizacion`: permitir operaciones individuales de escritura
  en una versión activa no vigente en `MODIFICANDO_SOL_COT`.

## Impact

- Controlador y servicio del listado de solicitudes, resolución de estados,
  integración HTTP con el endpoint CRUD y sus pruebas.
- Apertura de modificaciones y validación de modificaciones ya abiertas.
- Actualización de solicitud y operaciones individuales de ítems para el estado
  `MODIFICANDO_SOL_COT`; el cargue masivo continúa fuera de ese flujo.
- Especificaciones de `solicitud-cotizacion`,
  `modificacion-solicitud-cotizacion` e `items-solicitud-cotizacion`.
- Consumo del contrato ya implementado y documentado en
  `agora_documentacion:docs/integracion-mid/plans/issue-107/listado-versiones-solicitud-crud/`.

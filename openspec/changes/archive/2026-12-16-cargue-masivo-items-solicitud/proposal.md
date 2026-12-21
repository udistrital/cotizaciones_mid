# Proposal

## Why

El paso 3 del asistente de solicitud permite registrar ítems uno a uno, pero no cargar un lote desde la plantilla institucional. La issue 110 de agora_documentacion pide integrar ese cargue en la creación de solicitudes. Hoy la vista masiva del MF es una simulación, y el MID no tiene un endpoint que procese el archivo ni registre su resultado.

La plantilla conserva un título encima del encabezado, y el serverless de cargue (`cargue_archivo_mid_serverless`) exige el encabezado en la primera fila. Además, el serverless mapea cada columna por separado, así que no puede validar `Unidad` según el `Tipo` ni normalizar nombres de catálogo; descarta el motivo de cada fila rechazada y los identificadores de los ítems creados; no interpreta la coma decimal; añade una llamada HTTP por fila dentro de una cadena con límites propios; y expone un endpoint de fila a toda la VPN. Por estas razones, el MID lee el archivo localmente y no usa el serverless.

## What Changes

- Nuevo endpoint `POST /v1/solicitud/{id}/detalle/cargue-masivo`, donde `{id}` es `hist_mst_solicitud_cotizacion.id`. Recibe el archivo en base64 y el `UsuarioCreacionId` (el `persona_id` de la sesión). Responde de forma síncrona con el resultado del lote.
- El MID localiza el encabezado de la plantilla por nombre de columna, valida cada fila contra Parámetros (`U_COMERCIO` para la unidad, `TIP_NEC_COT` para el tipo) y crea los ítems de la versión en Borrador con la misma lógica interna que el alta manual.
- Las reglas de texto y de cantidad están en la spec.
- Al terminar el lote, el MID escribe un registro en `cargue_masivo` del CRUD con totales, `respuesta` y el `enlace_plantilla` recibido. La `respuesta` tiene la forma `Correctos` y `Erróneos` de D14, con `Idx`, `DetSolicitudCotizacionId` y `HistDetSolicitudCotizacionId` para las filas aceptadas, y `Idx` y `Error` para las rechazadas. Si el archivo no es válido, no se escribe registro.
- No hay cambios en el CRUD ni en el serverless. No hay endpoint de fila ni estado intermedio.

**BREAKING**: ninguno. Los endpoints de ítems existentes no cambian.

## Capabilities

### New Capabilities

- `cargue-masivo-items-solicitud`: carga por lote de ítems en una versión de solicitud en Borrador, con lectura local de la plantilla, validación contra Parámetros y registro del resultado.

### Modified Capabilities

Ninguna. Las rutas y reglas de `items-solicitud-cotizacion` no cambian. El cargue reutiliza su lógica interna sin alterar su contrato HTTP.

## Impact

- Código del MID: `cotizaciones_mid:controllers/detalle_solicitud.go` (método de cargue), `cotizaciones_mid:services/` (lectura de la plantilla, normalización, catálogos, alta por lote y registro en el CRUD), `cotizaciones_mid:routers/router.go` (ruta) y `cotizaciones_mid:models/` (modelos del lote).
- Dependencia nueva: `github.com/xuri/excelize/v2` v2.11.1 (BSD-3-Clause) para leer el xlsx en Go.
- Configuración: se retira `COTIZACIONES_REGISTRO_CARGUE_MASIVO` de `.env`. No se agrega configuración de serverless.
- Dependencias existentes: Parámetros (`U_COMERCIO` y `TIP_NEC_COT`) y `cotizaciones_crud` (ítems y `cargue_masivo`), sin cambios.
- Frontera con el MF: el MF implementa la vista, el conteo de filas antes de enviar y el spinner, en el plan sin spec `agora_documentacion:docs/integracion-mid/plans/issue-110/cargue-masivo-mf/`.
- Límite de tiempo: la llamada es síncrona y su duración depende del número de filas. El tope de filas se fija con una medición en el procesamiento local.

# Proposal

## Why

El MF necesita registrar, editar y eliminar los ítems de una solicitud de cotización en estado Borrador, y ver esos cambios al recargar la solicitud. Los ítems se guardan en `hist_det_solicitud_cotizacion` y se ligan a una versión de `hist_mst_solicitud_cotizacion` mediante `rel_hist_mst_det_solicitud_cotizacion`. Sin estos endpoints, el paso de ítems del asistente no puede avanzar contra el backend.

La clasificación de la solicitud (bien, servicio o mixta) depende de sus ítems. Por eso este cambio también calcula `tipo_bien_servicio_id` de la versión después de cada escritura de ítems.

Este cambio sigue al de registro y actualización de solicitudes (#92), que ya está en la base. La corrección de #92 sobre `RegistroActual` y el control de concurrencia se incluyen aquí porque las nuevas escrituras dependen de ellas.

## What Changes

- **Consultar ítems.** `GET /v1/solicitud/{id}/detalle` lista los ítems activos de la versión `{id}` a través de sus relaciones activas. Acepta cualquier versión activa, y no exige estado Borrador.
- **Registrar un ítem.** `POST /v1/solicitud/{id}/detalle` crea el ítem y su relación con la versión. Si la versión ya tiene un ítem activo con el mismo `DetSolicitudCotizacionId`, ese ítem se reemplaza en la versión sin modificar el registro anterior.
- **Actualizar un ítem sin historial.** `PUT /v1/solicitud/{id}/detalle/{detalleId}` modifica el ítem en su lugar y no crea registros.
- **Eliminar un ítem de la versión.** `DELETE /v1/solicitud/{id}/detalle/{detalleId}` inactiva la relación con la versión. Inactiva el ítem solo si ninguna otra versión activa lo usa.
- **Escrituras solo en Borrador.** Las escrituras de ítems se aceptan para cualquier versión en estado Borrador, incluida una modificación propuesta (`RegistroActual=false`). Si la versión no está en Borrador, responden `409` sin escribir.
- **Clasificación automática.** Después de cada escritura de ítems, el MID recalcula `tipo_bien_servicio_id` de la versión: bien, servicio, mixta o NULL si no quedan ítems activos. Los valores salen de la configuración.
- **Configuración de valores.** `RegistroManual`, `RegistroCargueMasivo`, `TipoBienServicioBien`, `TipoBienServicioServicio` y `TipoBienServicioMixta` se definen en `.env.example` y se cargan desde `conf/app.conf`, con valores por defecto.
- **Corrección de RegistroActual en #92.** Las lecturas y escrituras de la versión dejan de exigir `RegistroActual=true`. `PUT` deja de forzar ese valor en la versión.
- **Control de concurrencia en escrituras de la versión.** Antes de escribir `hist_mst`, el MID compara `FechaModificacion` con la leída al inicio. Si cambió, relee y reintenta una vez. Si vuelve a cambiar, responde `409`.
- **BREAKING**: ninguno para clientes existentes. Los endpoints de ítems son nuevos. La corrección de #92 amplía el acceso a versiones en Borrador no vigentes, y el MF no depende del rechazo anterior.

## Capabilities

### New Capabilities

- `items-solicitud-cotizacion`: alta, consulta, edición y eliminación de los ítems de una versión de solicitud en estado Borrador, con sus reglas de relación y de identificadores.
- `clasificacion-solicitud-cotizacion`: cálculo de la clasificación bien, servicio o mixta de una versión a partir de sus ítems activos, con los valores de configuración.

### Modified Capabilities

- `solicitud-cotizacion`: las lecturas aceptan cualquier versión activa; las actualizaciones aceptan cualquier versión en Borrador, sin exigir `RegistroActual`; `PUT` no fuerza `RegistroActual=true`; se agrega el control de concurrencia por `FechaModificacion`.

## Impact

- **Código del MID:** `models/detalle_solicitud.go`, `services/detalle_solicitud.go`, `services/clasificacion.go`, `controllers/detalle_solicitud.go`, `routers/router.go`, `main.go`, `conf/app.conf`, `.env.example`, y ajustes en `services/solicitud.go`, `models/solicitud.go` y sus pruebas.
- **APIs:** cuatro rutas nuevas bajo `/v1/solicitud/{id}/detalle`. Las rutas de #92 conservan su forma y cambian su criterio de aceptación de versiones.
- **CRUD de cotizaciones:** sin cambios de esquema ni de endpoints. Se usan `hist_det_solicitud_cotizacion`, `rel_hist_mst_det_solicitud_cotizacion` y `hist_mst_solicitud_cotizacion`.
- **Configuración:** nuevas variables de entorno en `.env.example`, cargadas por `conf/app.conf`.
- **Cliente MF:** debe integrar las rutas nuevas y enviar `DetSolicitudCotizacionId` en el `POST`.
- **Fuera de alcance:** creación de la `hist_mst` de una modificación y la copia de sus relaciones, documentos requeridos (#96), cargue masivo, cotizaciones de proveedores.

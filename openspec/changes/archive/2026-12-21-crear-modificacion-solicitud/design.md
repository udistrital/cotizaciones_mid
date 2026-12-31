# Design

## Context

El MID orquesta `cotizaciones_crud` por HTTP. No hay transacciones entre llamadas al CRUD. Una solicitud tiene un maestro (`mst_solicitud_cotizacion`), versiones (`hist_mst_solicitud_cotizacion`) con `RegistroActual` y `Activo`, ítems (`hist_det_solicitud_cotizacion`) y relaciones versión-ítem (`rel_hist_mst_det_solicitud_cotizacion`). Ver `proposal.md` para el motivo.

Hoy, `services/detalle_solicitud.go` edita un ítem en su lugar y responde `409` si otra versión activa lo usa. `services/solicitud.go` solo crea solicitudes nuevas, con `RegistroActual=true`. `services/cargue_masivo_lote.go` acepta cualquier versión en Borrador. Las relaciones y el historial de estado ya existen en el esquema del CRUD, así que no hay cambios de esquema.

El CRUD no permite crear un registro inactivo. `POST` de `hist_mst_solicitud_cotizacion` asigna `Activo=true` sin leer el cuerpo (`cotizaciones_crud:controllers/hist_mst_solicitud_cotizacion.go`, línea 54, en `develop` y en la rama actual). Para inactivar un registro existe el borrado lógico, que asigna `Activo=false` y actualiza la fila (línea 268).

## Goals / Non-Goals

**Goals:**

- Crear una modificación que sea una versión en Borrador, `RegistroActual=false`, y que pueda deshacerse si su copia falla.
- Permitir la primera edición de un ítem compartido sin alterar al original ni a las demás versiones.
- Impedir el cargue masivo en modificaciones, sin cambiar el cargue del primer Borrador.

**Non-Goals:**

- La aprobación, el rechazo y el paso de `RegistroActual` a la modificación aprobada.
- El MF. Su plan está en `docs/integracion-mid/plans/issue-107/crear-modificacion-solicitud/`.
- Cambios en `cotizaciones_crud`.

## Decisions

### D1. Ruta `POST /v1/solicitud/modificar/{idMst}`

`{idMst}` es `mst_solicitud_cotizacion.id`. La versión base se toma de la raíz: la activa con `RegistroActual=true`. La ruta sigue la convención de parámetros al final.

Alternativa descartada: reutilizar `POST /v1/solicitud`. Crea un maestro nuevo, así que no sirve.

### D2. Detección de modificación abierta

Una modificación está abierta si existe una versión activa con `RegistroActual=false` y estado `BORRADOR_COT`. Consulta: `MstSolicitudCotizacionId.Id:{idMst},RegistroActual:false,Activo:true`.

Alternativa descartada por ahora: usar el estado de la solicitud (`MODIFICANDO_SOL_COT`, `ENVIADA_PROV_MOD_COT`) de la PR #12. Esa PR no está en `develop` y la aprobación queda fuera de este cambio. Cuando se integre el flujo de aprobación, esta regla debe revisarse (ver Open Questions).

### D3. Estado de la solicitud

Se lee la versión vigente y se compara su `EstadoId` con el de `BORRADOR_COT`, resuelto por `ResolvedorEstado` como en `solicitud.go`. Si es Borrador, responde `409`.

### D4. Secuencia de escritura y compensación

1. Leer la versión vigente.
2. Verificar que no haya modificación abierta.
3. Crear la versión de modificación activa (`Activo=true`), con `RegistroActual=false`, `EstadoId` de `BORRADOR_COT`, `anterior_id` igual al `id` de la vigente y los datos de negocio copiados.
4. Crear el historial de estado `BORRADOR_COT`.
5. Crear una relación activa por cada relación activa de la vigente.

Si el paso 3 o el 4 falla, el MID responde `502`. Si el paso 5 falla, el MID borra lógicamente la versión (`DELETE`, que asigna `Activo=false`) y responde `502`. Una versión borrada no cuenta como modificación abierta, así que un reintento puede abrir otra.

Mientras la copia está en curso, la versión ya cuenta como modificación abierta. La versión queda visible en el CRUD con sus relaciones incompletas durante ese tiempo; el MID no la lista como vigente.

Si el borrado lógico del paso de compensación falla, la versión queda abierta y bloquea nuevas aperturas (`409`). El MID responde `502` indicando ese estado. Recuperarla requiere revisión manual del registro. Se acepta este riesgo y se documenta en Risks.

Alternativa descartada: crear la versión inactiva y activarla al final. El CRUD no permite crearla inactiva (ver Context).

### D5. Datos de la copia de la versión

La versión de modificación copia los campos de negocio de la vigente. No copia `Id`, `MstSolicitudCotizacionId`, `FechaCreacion` ni `UsuarioCreacionId`, que toma del cuerpo. `tipo_bien_servicio_id` se recalcula con los ítems copiados. Si no hay ítems, queda en NULL, como dice la spec de clasificación.

### D6. Copia de ítems en la primera edición

En `Actualizar`, si el ítem tiene una relación activa con otra versión, el MID:

1. Inactiva la relación activa entre la versión y el ítem original (`DELETE` lógico de `rel_hist_mst_det_solicitud_cotizacion`).
2. Crea la copia del ítem (`POST /v1/hist_det_solicitud_cotizacion`) con los campos editados, `DetSolicitudCotizacionId` igual al original, `tipo_registro=REGISTRO_MANUAL` y `UsuarioCreacionId` igual al `UsuarioModificacionId` del cuerpo.
3. Crea la relación activa entre la versión y la copia.
4. Recalcula la clasificación, como hoy.

El orden importa: la versión nunca puede tener dos relaciones activas con ítems de igual `DetSolicitudCotizacionId`, y `Listar`, `Crear` y `Actualizar` responden `409` si lo encuentran. Crear primero la relación de la copia produciría ese estado.

Fallos:

- Si el paso 1 falla, responde `502` sin cambios.
- Si el paso 2 falla, vuelve a crear la relación con el original y responde `502`.
- Si el paso 3 falla, inactiva la copia (`DELETE` lógico), vuelve a crear la relación con el original y responde `502`.
- Si la nueva relación con el original también falla, responde `502` indicando que el ítem puede quedar fuera de la versión. Se acepta el riesgo, igual que en el reemplazo de `Crear`, y requiere revisión manual.

Si el ítem solo tiene relación con la versión, se edita en su lugar como hoy.

### D7. Eliminación dentro de una modificación

Si la versión no es la vigente, `Eliminar` solo inactiva la relación. Si es la vigente, se mantiene la lógica actual.

### D8. Cargue masivo

`CargueMasivo` rechaza con `409` si la versión tiene `RegistroActual=false`, antes de leer el archivo. El alta manual (`Crear`) no cambia.

### D9. Clasificación de la modificación

La versión de modificación calcula `tipo_bien_servicio_id` con sus ítems copiados. Si no tiene ítems, queda en NULL, como dice la spec de clasificación. Confirmado el 21 de diciembre de 2026.

## Risks / Trade-offs

- **Versión abierta si falla el borrado lógico de compensación.** Una modificación incompleta queda abierta y bloquea nuevas aperturas. → El MID informa el estado en la respuesta `502` y la recuperación requiere revisión manual. Se acepta por ser un fallo doble poco probable.
- **Resultado desconocido en la creación de la versión.** Si el CRUD crea la versión pero no responde, el reintento verá una modificación abierta y responderá `409`. → Recuperación manual, igual que el caso anterior.
- **Resultado desconocido en la copia de un ítem.** Si el CRUD crea la copia pero no responde, la copia queda activa sin relación, así que no es visible. → Se acepta. Un reintento crea otra copia; la primera queda sin relación.
- **Ítem fuera de la versión durante la copia.** Entre el paso 1 y el paso 3 de D6 la versión no tiene relación activa con el ítem. Si el MID cae en ese intervalo, el ítem queda fuera de la versión hasta que se restaure la relación. → Compensación en el mismo proceso. Si la compensación también falla, se requiere revisión manual.
- **Edición concurrente.** Dos ediciones simultáneas de la misma modificación pueden crear dos copias del mismo ítem. → Se asume un solo editor por solicitud (decisión del 2 de diciembre, confirmada el 21 de diciembre).
- **Clasificación con ítems copiados.** Se recalcula al crear la versión, lo que requiere leer los ítems activos de la vigente. → Confirmado.

## Migration Plan

- No hay migración de datos. Las solicitudes existentes no tienen versiones de modificación.
- Orden de despliegue: el MID se despliega antes que el MF, porque el MF llama a la ruta nueva y deja de depender del `409` de la edición.
- Rollback: revertir el MID. Las versiones y los ítems ya creados por modificaciones se conservan. Un MF anterior sigue funcionando sin la ruta nueva.

## Open Questions

- **Cuándo se considera abierta una modificación.** Hoy solo cuenta el Borrador. Cuando se integre la aprobación (PR #12), debe contar también la versión enviada a aprobación hasta su resolución. Esto cambia `modificacion-solicitud-cotizacion` y debe resolverse antes de integrar la aprobación.
- **Solicitudes en estados posteriores no contemplados.** La spec permite abrir modificación cuando la vigente no está en Borrador. Si una solicitud cancelada o desierta debe poder modificarse, la regla de D3 debe excluir esos estados. Pendiente de decisión; se mantiene abierta hasta confirmarlo.

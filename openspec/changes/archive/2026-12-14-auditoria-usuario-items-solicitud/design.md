# Design

## Context

Ver proposal.md, sección Why. El MID escribe ítems y relaciones en el CRUD de cotizaciones. El CRUD de ítems (`hist_det_solicitud_cotizacion`) y el de relaciones (`rel_hist_mst_det_solicitud_cotizacion`) aceptan `UsuarioCreacionId` en el alta, y `UsuarioModificacionId` en la actualización. Los `DELETE` del CRUD no reciben cuerpo con usuario.

Hoy el MID valida el cuerpo con `DisallowUnknownFields` (`services/detalle_solicitud.go`, `decodificarItem`), así que el contrato debe declarar los campos antes de aceptarlos.

El MF envía `persona_id` del almacenamiento local, descifrado, como usuario. Es la misma fuente que usan las operaciones de solicitud. El MID no tiene forma de verificar ese valor contra un tercero.

## Goals / Non-Goals

**Goals:**
- Registrar el usuario de creación en el ítem y en su relación, en el alta.
- Registrar el usuario de modificación en el ítem, en la edición.
- Rechazar con `400` cualquier alta o edición sin usuario válido, antes de consultar el CRUD.

**Non-Goals:**
- Usuario en `DELETE` de ítems y de relaciones. El CRUD no lo recibe en ese método. Queda como pendiente, igual que la decisión sobre la baja.
- Verificar el usuario contra Terceros, o tomarlo de la sesión o del token.
- Cambios en el CRUD.
- Cambios en las operaciones de solicitud, que ya envían el usuario.

## Decisions

**1. El usuario viaja en el cuerpo, como en las operaciones de solicitud.**
Alternativa: tomarlo de un token o de un encabezado. Se descarta porque el MID no tiene autenticación de usuario, y crear un mecanismo nuevo para ítems iría más allá de este cambio.

**2. Los campos son obligatorios y positivos en el contrato.**
`UsuarioCreacionId` en `POST`, `UsuarioModificacionId` en `PUT`. Un campo ausente cae en `400` y no en un valor por defecto. Alternativa: aceptar nulos y dejar la columna vacía, que es el estado actual. Se descarta porque mantiene la brecha de auditoría que motiva el cambio.

**3. Cada escritura del CRUD recibe el usuario que la origina.**
- `POST` del ítem: `UsuarioCreacionId`.
- `POST` de la relación: `UsuarioCreacionId`.
- `PUT` del ítem: `UsuarioModificacionId`. El `PUT` envía el objeto completo leído del CRUD, así que el campo se sobrescribe en el mapa de campos antes del envío.

**4. Las inactivaciones por `DELETE` no cambian.**
`Eliminar` y el reemplazo de relaciones en `Crear` (`inactivarRelacionAnterior`) usan `DELETE`, así que siguen sin usuario. Alternativa: cambiar el `DELETE` del CRUD. Se pospone porque fuera de alcance, por decisión del usuario.

## Risks / Trade-offs

- **[Brecha por DELETE]** Las inactivaciones siguen sin usuario. → Se documenta en el README de la issue como pendiente. La decisión sobre la baja la resuelve un cambio posterior.
- **[Valor no verificado]** El MID confía en el `persona_id` del MF. Un cliente podría enviar otro identificador. → Se acepta por decisión existente. Sin verificación contra Terceros, la auditoría indica el usuario declarado.
- **[Cambio de contrato]** Los clientes que no envían el campo recibirán `400`. → El MF es el único consumidor documentado y se actualiza en el mismo cambio, en `agora_documentacion/docs/integracion-mid/plans/`.
- **[Respuesta desconocida]** Un fallo de red después del alta deja el ítem creado sin relación o con relación sin usuario en `PUT`. → Sin cambio: la spec de reintento ya cubre el caso y el campo se repite en el reintento.

## Migration Plan

1. Desplegar el MID con los campos obligatorios.
2. Desplegar el MF que envía `persona_id` en `UsuarioCreacionId` y `UsuarioModificacionId`.
3. Rollback: revertir el MID. El MF nuevo enviaría campos extra, y el MID anterior los rechazaría con `400`, así que el MF debe revertirse junto con el MID.

## Open Questions

Ninguna que cambie specs, enfoque o tareas. La baja queda fuera de este cambio por decisión del usuario.

# Proposal

## Why

Las escrituras de ítems de una solicitud no registran el usuario que hizo el cambio. El cuerpo de `POST` y `PUT` del MID no tiene campos de usuario, y las columnas `usuario_creacion_id` y `usuario_modificacion_id` de ítems y relaciones quedan vacías en el CRUD. Las operaciones de solicitud sí envían el usuario, así que la auditoría de ítems queda incompleta.

## What Changes

- El `POST` de ítems acepta `UsuarioCreacionId`, obligatorio y positivo. El MID lo envía al CRUD al crear el ítem y la relación con la versión.
- El `PUT` de ítems acepta `UsuarioModificacionId`, obligatorio y positivo. El MID lo envía al CRUD al actualizar el ítem.
- El cuerpo de `POST` y `PUT` declara los dos campos. Un campo ausente o no positivo responde `400` sin consultar el CRUD, como cualquier otro campo del contrato.
- El valor lo envía el MF. El MID no lo toma de sesión ni de token, en línea con la decisión existente para las solicitudes.
- Sin cambios en `DELETE`: la baja de ítems y la inactivación de relaciones no reciben usuario, porque el CRUD no lo acepta en ese método. La decisión sobre la baja queda pendiente.

## Capabilities

### New Capabilities

Ninguna.

### Modified Capabilities

- `items-solicitud-cotizacion`: el registro y la edición de ítems exigen el usuario de auditoría en el cuerpo, y lo escriben en el CRUD. La validación del cuerpo incluye los dos campos.

## Impact

- `services/detalle_solicitud.go`: el alta del ítem y de la relación, y la edición del ítem, envían el usuario al CRUD.
- `models/detalle_solicitud.go`: los cuerpos de registro y edición declaran `UsuarioCreacionId` y `UsuarioModificacionId`.
- Pruebas del servicio y del intercambio HTTP con el CRUD de `items-solicitud-cotizacion`.
- Sin cambios en el CRUD. Sus POST y PUT ya aceptan los campos de usuario en ítems y relaciones.
- Consumidor: `gestion_cotizaciones_mf`, que debe enviar `persona_id` en los dos campos. Se registra en `agora_documentacion/docs/integracion-mid/plans/`.

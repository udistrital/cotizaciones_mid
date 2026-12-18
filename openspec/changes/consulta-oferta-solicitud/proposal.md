# Proposal

## Why

La vista S-10 del MF ("Detalle del proveedor y su oferta") muestra la oferta de un proveedor para una solicitud de cotización. Hoy esos datos son simulados en `OferentesService`: el MID no expone ninguna consulta de ofertas, aunque el CRUD ya persiste la oferta (`mst_cotizacion`), sus versiones (`hist_mst_cotizacion`), sus ítems cotizados (`hist_det_cotizacion`) y sus documentos (`documento_cotizacion`). Issue: udistrital/agora_documentacion#115.

El flujo del JD o del OG es: abrir una solicitud propia, ver qué proveedores invitados respondieron (tablero S-07) y abrir la oferta de uno de ellos (S-10). Para hacerlo con datos reales, el MID necesita dos consultas: el listado de ofertas de la solicitud y el detalle de una oferta.

## What Changes

- Nuevo endpoint de solo lectura `GET /v1/solicitud/:idSolicitud/oferta`. Devuelve todas las invitaciones de la solicitud. Para cada una indica si el proveedor envió oferta y, si la envió, un resumen de la versión vigente: número de versión, fecha de envío, ítems cotizados, totales y cantidad de documentos.
- Nuevo endpoint de solo lectura `GET /v1/solicitud/:idSolicitud/oferta/:idProveedor`. Devuelve la oferta del proveedor en la solicitud: la versión vigente, o la indicada con `?version=`, junto con sus ítems, sus totales, sus documentos y la lista de versiones.
- El MID valida la sesión y el rol del usuario con el mismo mecanismo de #111 (`userinfo` + Terceros). También aplica RN-29: no expone ofertas antes del cierre de la solicitud.
- Respuestas controladas: `401` sin sesión; `403` sin rol, o en el detalle antes del cierre; `404` si la solicitud no existe, si el proveedor no está invitado o si no envió oferta; y `502` si falla un CRUD. Antes del cierre, el listado responde `200` con las invitaciones pero sin datos de oferta.
- El acceso se valida solo por rol, igual que en #111. No se valida que la solicitud sea de la dependencia del usuario.
- Los endpoints no escriben en ningún CRUD.

## Capabilities

### New Capabilities

- `oferta-solicitud-cotizacion`: listado de las ofertas de una solicitud y consulta de solo lectura de la oferta de un proveedor.

### Modified Capabilities

Ninguna.

## Impact

- Nuevos: `controllers/oferta.go`, `services/oferta.go`, `models/oferta.go` y sus pruebas. Ruta en `routers/router.go`.
- Reutiliza `services/sesion.go`, los grupos de rol y la resolución de estados por código de #111. La rama `feature/115-vista-oferta` parte de `feature/111-flujo-aprobacion-solicitud`, así que su PR depende de que #111 se fusione antes.
- Sin cambios en el CRUD: todos los recursos necesarios ya existen y aceptan filtros por relación (`query=MaestroId.Id:N`).
- Consumidor: `gestion_cotizaciones_mf`. El tablero S-07 (`OferentesService.listar`) consume el listado. La vista S-10 (`OferentesService.obtenerDetalleProveedor`) consume el detalle y mapea la respuesta a `DetalleProveedorOferta`.

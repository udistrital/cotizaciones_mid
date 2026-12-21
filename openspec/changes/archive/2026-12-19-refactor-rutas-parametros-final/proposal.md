# Proposal

## Why

En la review de PR #10 (`udistrital/cotizaciones_mid#10`) se pidió que los parámetros de ruta vayan al final del endpoint, por la forma en que WSO2 publica el Swagger en el API Store. El equipo confirmó que la convención aplica a todas las rutas y que el cambio se hace bajo la issue 110. Incluye las rutas ya publicadas por la issue 93 y la ruta de cargue masivo de la issue 110.

## What Changes

Se aplica la opción A: segmentos fijos primero y parámetros consecutivos al final.

- **BREAKING** `GET /v1/solicitud/{id}/detalle` pasa a `GET /v1/solicitud/detalle/{id}`.
- **BREAKING** `POST /v1/solicitud/{id}/detalle` pasa a `POST /v1/solicitud/detalle/{id}`.
- **BREAKING** `PUT /v1/solicitud/{id}/detalle/{detalleId}` pasa a `PUT /v1/solicitud/detalle/{id}/{detalleId}`.
- **BREAKING** `DELETE /v1/solicitud/{id}/detalle/{detalleId}` pasa a `DELETE /v1/solicitud/detalle/{id}/{detalleId}`.
- **BREAKING** `POST /v1/solicitud/{id}/detalle/cargue-masivo` pasa a `POST /v1/solicitud/detalle/cargue-masivo/{id}`.
- **BREAKING** `POST /v1/solicitud/{id}/cancelar` pasa a `POST /v1/solicitud/cancelar/{id}`. Ninguna spec vigente documenta esta ruta; ver Impact.
- No se mantienen las rutas anteriores como alias. El front y el MID se despliegan juntos.
- Las rutas `/v1/solicitud`, `/v1/solicitud/{id}` (GET y PUT) y `/v1/documento/solicitud/...` no cambian, porque ya cumplen la convención.
- Se regenera `routers/commentsRouter.go` con `bee generate routers`. El repositorio no tiene carpeta `swagger/`.

## Capabilities

### New Capabilities

Ninguna.

### Modified Capabilities

- `items-solicitud-cotizacion`: la requirement "Identificadores de la ruta de ítems" y las que describen consulta, registro, edición y eliminación de ítems cambian la ruta documentada de `/v1/solicitud/{id}/detalle` y `/v1/solicitud/{id}/detalle/{detalleId}`.
- `cargue-masivo-items-solicitud`: la requirement "Identificadores y precondiciones del cargue" cambia la ruta `POST /v1/solicitud/{id}/detalle/cargue-masivo`.

## Impact

- **cotizaciones_mid**: rutas en `controllers/detalle_solicitud.go`, `controllers/cargue_masivo.go` y `controllers/solicitud.go`; registro en `routers/router.go`; `routers/commentsRouter.go`; pruebas que simulan parámetros con `:id` y `:detalleId` (`controllers/*_test.go`).
- **cotizaciones_mid, specs**: las dos capacidades modificadas.
- **gestion_cotizaciones_mf** y, si sigue vigente, **gestion_proveedores_cotizaciones_mf**: servicios HTTP que llaman a estas rutas. Su cambio se planea en `agora_documentacion/docs/integracion-mid/plans/issue-110/refactor-rutas-parametros-final/`.
- **Cancelación**: ninguna capacidad vigente describe `POST /cancelar`. Este cambio solo actualiza su ruta en `design.md` y `tasks.md`. No agrega requirement nuevo, porque el comportamiento de cancelación no se ha especificado y no se debe inventar aquí.
- **Sin dependencias nuevas.**

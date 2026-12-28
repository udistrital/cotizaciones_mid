# Design

## Context

Ver proposal.md, sección Why.

### Modelo persistido (CRUD de cotizaciones)

```
mst_solicitud_cotizacion (S)
 └─ hist_mst_solicitud_cotizacion (versión vigente: registro_actual=true; estado_id, fecha_cierre)
 └─ hist_det_solicitud_cotizacion (ítems de la solicitud; det_solicitud_cotizacion_id)
 └─ documento_requerido (matriz de documentos de la solicitud)
 └─ rel_solicitud_cotizacion_proveedor (invitación: S + proveedor_id)        ← "asociación con el proveedor y la solicitud"
     └─ mst_cotizacion (la oferta; una por invitación)
         ├─ hist_mst_cotizacion (versiones; registro_actual, anterior_id)     ← "versión correspondiente"
         │   └─ rel_hist_mst_det_cotizacion (maestro_id → versión, detalle_id → ítem cotizado)
         │       └─ hist_det_cotizacion (valor_unitario, iva, ficha_tecnica; det_solicitud_cotizacion_id)
         └─ documento_cotizacion (documento_requerido_id + documento_id → documento.enlace)
```

- `hist_det_cotizacion.det_cotizacion_id` es el identificador lógico del ítem cotizado. Se conserva entre versiones, igual que `det_solicitud_cotizacion_id` en la solicitud. Un ítem que no cambió entre versiones puede quedar enlazado a las dos.
- `hist_det_cotizacion` no guarda la cantidad. La cantidad se lee del ítem de la solicitud con el mismo `det_solicitud_cotizacion_id`.
- `documento_cotizacion` cuelga de la oferta (`mst_cotizacion`), no de una versión. Los documentos son los mismos para todas las versiones.
- `iva` es una tasa (`numeric(5,4)`, por ejemplo `0.1900`). `descuentos` es texto libre.

### Lecturas al CRUD del detalle (en orden)

| # | Recurso | Filtro | Uso |
|---|---|---|---|
| 1 | `hist_mst_solicitud_cotizacion` | `MstSolicitudCotizacionId.Id:S,RegistroActual:true,Activo:true` | existencia, estado, fecha de cierre (RN-29) |
| 2 | `rel_solicitud_cotizacion_proveedor` | `MstSolicitudCotizacionId.Id:S,ProveedorId:P,Activo:true` | invitación |
| 3 | `mst_cotizacion` | `RelSolicitudCotizacionProveedorId.Id:R,Activo:true` | oferta |
| 4 | `hist_mst_cotizacion` | `MstCotizacionId.Id:C,Activo:true`, `sortby=FechaEnvio&order=asc` | versiones |
| 5 | `rel_hist_mst_det_cotizacion` | `MaestroId.Id:V,Activo:true` | ítems de la versión (expande `DetalleId`) |
| 6 | `hist_det_solicitud_cotizacion` | `MstSolicitudCotizacionId:S,RegistroActual:true,Activo:true` | nombre, cantidad y unidad de cada ítem |
| 7 | `documento_cotizacion` | `CotizacionId.Id:C,Activo:true` | documentos (expande `DocumentoRequeridoId` y `DocumentoId`) |

Las lecturas 1 a 4 son secuenciales, porque cada una necesita el resultado de la anterior. Las lecturas 5 a 7 son independientes y se pueden hacer en paralelo. Todas usan `limit=0` y el `context` de la petición, para que se cancelen si el MF corta la conexión.

El `estado_id` de la lectura 1 se traduce a código (`EN_EVALUACION_COT`, `ENVIADA_PROV_COT`, …) con el `ResolvedorParametros` de #111, igual que en el cambio de estado. El MID no compara ids numéricos de Parámetros.

### Lecturas al CRUD del listado

El listado usa un número fijo de lecturas, sin importar cuántos proveedores haya. El CRUD acepta `__in` sobre relaciones (verificado en local: `MstCotizacionId.Id__in:1|2`).

| # | Recurso | Filtro | Uso |
|---|---|---|---|
| L1 | `hist_mst_solicitud_cotizacion` | igual que la lectura 1 | existencia, estado, RN-29 |
| L2 | `rel_solicitud_cotizacion_proveedor` | `MstSolicitudCotizacionId.Id:S,Activo:true` | invitaciones |
| L3 | `mst_cotizacion` | `RelSolicitudCotizacionProveedorId.Id__in:R1\|R2…,Activo:true` | ofertas |
| L4 | `hist_mst_cotizacion` | `MstCotizacionId.Id__in:C1\|C2…,Activo:true` | versiones: la vigente y el conteo |
| L5 | `rel_hist_mst_det_cotizacion` | `MaestroId.Id__in:V1\|V2…,Activo:true` | ítems de las versiones vigentes |
| L6 | `hist_det_solicitud_cotizacion` | igual que la lectura 6 | cantidades para los totales |
| L7 | `documento_cotizacion` | `CotizacionId.Id__in:C1\|C2…,Activo:true`, `fields=Id,CotizacionId` | conteo de documentos |

Antes del cierre (RN-29), el listado se detiene en L2: no lee ninguna oferta. Si no hay invitaciones u ofertas, se omiten las lecturas siguientes. Si los ids no caben en una URL razonable, se parten en lotes de 50.

## Goals / Non-Goals

**Goals:**
- Devolver la oferta persistida del proveedor, con su asociación a la solicitud, al proveedor y a la versión.
- Validar el acceso (sesión, rol y RN-29) antes de leer la oferta.
- Responder de forma distinguible cuando la solicitud, la invitación o la oferta no existen.
- No hacer escrituras.

**Non-Goals:**
- Comparativo (S-09): matriz por ítem y ranking entre ofertas. El listado da los totales; la comparación la arma el MF o un endpoint posterior.
- Filtros, búsqueda y paginación del listado en el MID. Una solicitud tiene pocas invitaciones y el MF ya filtra en el cliente.
- Validar que la solicitud sea de la dependencia del usuario. Por ahora basta el rol, como en #111.
- Datos del proveedor (razón social, NIT, contacto) desde `gestion_proveedores_crud`. Ver el pendiente P3.
- Descarga del archivo de los documentos. El MID devuelve el `Enlace` persistido; la descarga es del gestor documental (#98/#109).
- Preselección y decisión (S-11).

## Decisions

**1. La oferta se identifica por solicitud y proveedor, no por `mst_cotizacion.id`.**
La ruta del MF ya es `/solicitudes/:id/evaluacion/proveedores/:proveedorId`, y el par solicitud-proveedor determina la invitación y su única oferta. Además, así el MID comprueba siempre que la oferta pertenece a la solicitud de la URL: no se puede pedir una oferta de otra solicitud cambiando solo un id. Alternativa: `/oferta/:idOferta`. Se descarta porque obliga al MF a conocer un id que hoy no tiene y deja la pertenencia como una comprobación adicional.

**2. Versión vigente por defecto; `?version=` para consultar una anterior.**
La vista muestra `versionVigente` y `versionAnterior`. Si `version` no pertenece a la oferta, responde `404`. La respuesta siempre incluye la lista `Versiones` (id, número, fecha de envío y si es la vigente), para que el MF pueda navegar entre ellas sin otra consulta.

**3. El número de versión se calcula, no se persiste.**
Es la posición de la versión en la lista ordenada por `FechaEnvio` (1, 2, …). El CRUD no tiene una columna de número.

**4. Los totales se calculan en el MID.**
Por ítem: `Subtotal = ValorUnitario × Cantidad`, `ValorIva = Subtotal × Iva`, `Total = Subtotal + ValorIva`. Se agregan en `Totales`. El descuento no se aplica porque `descuentos` es texto libre (pendiente P4). Un ítem con `ValorUnitario` nulo se reporta con `Cotizado=false` y no suma.

**5. Acceso: sesión de #111, grupos SOLICITANTE u ORDENADOR, y RN-29.**
- Sin token o token inválido: `401`.
- Sin un rol de los grupos `SOLICITANTE` u `ORDENADOR` (configurados en `COTIZACIONES_ROLES_SOLICITANTE` y `COTIZACIONES_ROLES_ORDENADOR`): `403`.
- RN-29: la solicitud debe estar en un estado posterior al cierre de la recepción (`EN_EVALUACION_COT`, `APROBACION_ORD_COT`, `ADJUDICADA_COT`, `OBS_ADJUDICACION_COT`, `ADJUDICADA_CONF_COT` o `DESIERTA_COT`), o en un estado con la recepción abierta (`ENVIADA_PROV_COT`, `ENVIADA_PROV_MOD_COT`, `MODIFICANDO_SOL_COT`, `EN_REVISION_ORD_COT` o `MODIF_RECHAZADA_COT`) con `fecha_cierre` anterior a hoy (zona `America/Bogota`). Los estados de modificación ocurren durante la recepción, así que siguen la misma regla que `ENVIADA_PROV_COT`. (Ajustado el 18 de diciembre a la máquina de estados aprobada en #111; `TestListarOfertasCadaEstadoDeLaMaquina` falla si la tabla de transiciones gana un estado sin clasificar.) En otro caso: `403` con un mensaje propio ("La oferta no está disponible antes del cierre de la solicitud").
- El orden es sesión, solicitud (`404`), rol, RN-29, invitación y oferta. Así, un usuario sin permiso no puede saber si un proveedor está invitado.

**6. `404` con mensajes distintos.**
"Solicitud no encontrada", "El proveedor no está invitado a la solicitud", "El proveedor no ha enviado oferta" y "Versión de la oferta no encontrada". El MF usa el mensaje para el estado "datos no disponibles" y la forma de error del MID (`utils.WriteError`) no cambia.

**7. El listado devuelve invitaciones, no solo ofertas.**
El tablero S-07 separa a los invitados con oferta de los que no respondieron, así que cada fila es una invitación con `TieneOferta` y `Oferta` (resumen o `null`). Orden: primero los que tienen oferta, por `FechaEnvio` de la versión vigente ascendente; después los que no tienen, por `ProveedorId`. `Conteos` resume invitados, con oferta y sin oferta.

**8. RN-29 en el listado: `200` sin datos de oferta.**
Antes del cierre, el tablero sí se puede abrir (el MF lo permite desde `enviada-proveedores`), pero no debe revelar ofertas. El listado responde `200` con `OfertasVisibles=false` y las invitaciones con `TieneOferta=null` y `Oferta=null`. `Conteos.ConOferta` y `Conteos.SinOferta` también van en `null`, porque revelan quién respondió. Alternativa: `403`, como en el detalle. Se descarta porque dejaría el tablero vacío durante la recepción. `BORRADOR_COT` y `CANCELADA_COT` siguen respondiendo `403`.

**9. Errores y tiempos.**
Cualquier fallo o respuesta inválida de un CRUD responde `502` con el mensaje público de `traducir`. El timeout es el del cliente `request` de `utils_oas`, igual que en el resto del MID. No hay escrituras, así que un resultado remoto desconocido no deja nada a medias.

## Contrato del listado

`GET /v1/solicitud/oferta/:idSolicitud`

Encabezado `Authorization: Bearer …` (lo reenvía el MF).

`200` (después del cierre):

```json
{
  "Success": true, "Status": 200, "Message": "Ofertas consultadas",
  "Data": {
    "SolicitudId": 35,
    "OfertasVisibles": true,
    "Conteos": { "Invitados": 3, "ConOferta": 2, "SinOferta": 1 },
    "Invitaciones": [
      {
        "InvitacionId": 1, "ProveedorId": 1001, "FechaInvitacion": "…",
        "TieneOferta": true,
        "Oferta": {
          "Id": 1, "VersionId": 2, "NumeroVersion": 2, "CantidadVersiones": 2,
          "FechaEnvio": "2026-12-08T10:30:00-05:00",
          "FechaVencimiento": "2027-01-31T00:00:00-05:00",
          "ItemsCotizados": 3, "ItemsSolicitud": 3, "Documentos": 2,
          "Totales": { "Subtotal": 36800000, "Iva": 6992000, "Total": 43792000 }
        }
      },
      { "InvitacionId": 3, "ProveedorId": 1004, "FechaInvitacion": "…", "TieneOferta": false, "Oferta": null }
    ]
  }
}
```

Antes del cierre: `OfertasVisibles=false`, `Conteos.ConOferta` y `Conteos.SinOferta` en `null`, y cada invitación con `TieneOferta=null` y `Oferta=null`.

Errores: `400` (id no positivo), `401`, `403` (rol, `BORRADOR_COT` o `CANCELADA_COT`), `404` (solicitud) y `502`.

## Contrato del detalle

`GET /v1/solicitud/oferta/:idSolicitud/:idProveedor[?version=:idVersion]`

Encabezado `Authorization: Bearer …` (lo reenvía el MF).

`200`:

```json
{
  "Success": true, "Status": 200, "Message": "Oferta consultada",
  "Data": {
    "Id": 1,
    "SolicitudId": 12,
    "ProveedorId": 1001,
    "InvitacionId": 1,
    "Version": {
      "Id": 2, "Numero": 2, "Vigente": true, "AnteriorId": 1,
      "FechaEnvio": "2026-12-08T10:30:00-05:00",
      "FechaVencimiento": "2027-01-31T00:00:00-05:00",
      "Descripcion": "…", "InformacionEntrega": "…",
      "Descuentos": "…", "Observaciones": "…",
      "SoporteCotizacion": "6f1c…"
    },
    "Versiones": [
      { "Id": 1, "Numero": 1, "FechaEnvio": "2026-12-05T09:00:00-05:00", "Vigente": false },
      { "Id": 2, "Numero": 2, "FechaEnvio": "2026-12-08T10:30:00-05:00", "Vigente": true }
    ],
    "Items": [
      {
        "Id": 4, "DetCotizacionId": 1, "DetSolicitudCotizacionId": 2,
        "Nombre": "…", "Descripcion": "…", "Cantidad": 10, "UnidadMedidaId": 1,
        "ValorUnitario": 950000, "Iva": 0.19, "FichaTecnica": "…",
        "Cotizado": true, "Subtotal": 9500000, "ValorIva": 1805000, "Total": 11305000
      }
    ],
    "Totales": { "Subtotal": 0, "Iva": 0, "Total": 0 },
    "Documentos": [
      {
        "Id": 1, "DocumentoRequeridoId": 5, "Descripcion": "RUT con fecha reciente",
        "Obligatorio": true, "DocumentoId": 3, "TipoDocumentoId": 4,
        "Enlace": "…", "FechaCreacion": "…"
      }
    ]
  }
}
```

Errores: `400` (id no positivo), `401`, `403`, `404` y `502`, con la forma de `utils.WriteError`.

## Pendientes

- **P1 (resuelto 2026-12-15).** Dependencia de #111: la rama parte de `feature/111-flujo-aprobacion-solicitud` (fast-forward). El PR de #115 se abre después de fusionar #111.
- **P2 (decidido 2026-12-15).** Acceso solo por rol, como en #111. Validar la dependencia del usuario queda para un cambio posterior.
- **P3.** Datos del proveedor para la cabecera de S-10. `gestion_proveedores_crud` (`/proveedor/:id`) no corre en el entorno local. Se propone enriquecerlos en un cambio posterior. Por ahora se devuelve `ProveedorId`.
- **P4.** `descuentos` es texto libre y el MF espera `descuentoPorcentaje`. Además, `iva` es una tasa: no distingue `exento` de `excluido`, que el MF sí distingue. Ambos puntos requieren decisión de modelo de datos.
- **P5.** Un estado con la recepción abierta y el cierre vencido se trata como "cerrado": el paso a `EN_EVALUACION_COT` lo hace un job (`CERRAR_RECEPCION`) que puede no haber corrido todavía.

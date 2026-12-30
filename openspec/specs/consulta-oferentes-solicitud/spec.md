# consulta-oferentes-solicitud Specification

## Purpose

Define el contrato que expone el MID para consultar los proveedores asociados
a una solicitud de cotización raíz y los datos de identidad que pudo resolver.
Una asociación activa no demuestra que el proveedor haya presentado una
cotización.

## Endpoint

```text
GET /v1/solicitudes-cotizacion/oferentes/{solicitudId}
```

`solicitudId` es un entero positivo: el ID de `mst_solicitud_cotizacion`, no el
ID de una versión. El endpoint no recibe cuerpo ni parámetros de consulta.

El MID comprueba primero que la solicitud raíz exista y esté activa. Luego
consulta las asociaciones activas de `rel_solicitud_cotizacion_proveedor` y
resuelve la identidad de cada proveedor asociado.

## Envelope

Las respuestas usan el envelope estándar del MID. `Status` es una cadena con el
código HTTP. `MetaData` se omite en este endpoint.

### Éxito

HTTP `200 OK`, `Success: true`:

```json
{
  "Success": true,
  "Status": "200",
  "Message": "Proveedores asociados a la solicitud consultados",
  "Data": {
    "SolicitudId": 42,
    "Proveedores": [],
    "IdentidadProveedores": []
  }
}
```

`Data` contiene:

- `SolicitudId`: ID raíz consultado.
- `Proveedores`: IDs numéricos positivos, únicos y ordenados de los proveedores
  con asociaciones activas.
- `IdentidadProveedores`: una identidad por proveedor, correlacionada por
  `ProveedorId` y en el mismo orden que `Proveedores`.

Cada identidad tiene `Documento`, `NombreCompleto`, `TipoPersona`,
`DireccionRegistrada` y `CorreoNotificaciones`. Cada campo informa su
disponibilidad mediante `disponible`, `no_disponible` o `ambiguo`. Los valores
que no están disponibles o son ambiguos son `null`, de acuerdo con el modelo
[`OferentesSolicitudData`](../../../models/oferentes_solicitud.go).

### Errores

Los errores usan HTTP status, `Success: false`, `Status` como cadena, un mensaje
funcional y `Data: null`. Por ejemplo:

```json
{
  "Success": false,
  "Status": "404",
  "Message": "La solicitud de cotización no existe",
  "Data": null
}
```

| HTTP | Condición |
| ---: | --- |
| `400` | `solicitudId` no es un entero positivo. |
| `404` | La solicitud raíz no existe, está inactiva o la respuesta no identifica una solicitud activa con ese ID. |
| `500` | El servicio MID de consulta no está configurado. |
| `502` | Una dependencia no está disponible o su respuesta es inválida o inconsistente. |

## Requirements

### Requirement: Validar la existencia y actividad de la solicitud raíz

El sistema SHALL validar que `{solicitudId}` identifique una solicitud raíz
existente y activa antes de consultar sus asociaciones. Si no existe o está
inactiva, el MID SHALL devolver HTTP `404` con el envelope de error y SHALL NOT
devolver HTTP `200` con colecciones vacías.

#### Scenario: Solicitud inexistente

- **WHEN** el cliente consulta un ID raíz inexistente
- **THEN** el MID responde HTTP `404`, `Success: false` y `Data: null`
- **AND** el MID no consulta las asociaciones de proveedores

#### Scenario: Solicitud inactiva

- **WHEN** el cliente consulta una solicitud raíz inactiva
- **THEN** el MID responde HTTP `404`, `Success: false` y `Data: null`
- **AND** el MID no consulta las asociaciones de proveedores

#### Scenario: Identificador inválido

- **WHEN** `solicitudId` no es un entero positivo
- **THEN** el MID responde HTTP `400` con el envelope de error

### Requirement: Diferenciar una solicitud sin asociaciones

El sistema SHALL responder HTTP `200` para una solicitud raíz existente y
activa aunque no tenga asociaciones activas. En ese caso, `Data.SolicitudId`
SHALL ser el ID solicitado y `Data.Proveedores` y
`Data.IdentidadProveedores` SHALL ser colecciones vacías, no `null`.

#### Scenario: Solicitud activa sin oferentes

- **WHEN** el cliente consulta una solicitud activa sin asociaciones activas
- **THEN** el MID responde HTTP `200`, `Success: true` y `Status: "200"`
- **AND** `Data.Proveedores` y `Data.IdentidadProveedores` son `[]`
- **AND** no se interpreta la solicitud como inexistente

### Requirement: Devolver asociaciones activas y su identidad

El sistema SHALL devolver únicamente proveedores con asociaciones activas a la
solicitud raíz consultada, sin duplicar IDs. La ausencia o ambigüedad de un dato
de identidad SHALL representarse con el estado correspondiente, sin cambiar la
forma del envelope.

#### Scenario: Solicitud activa con oferentes

- **WHEN** el cliente consulta una solicitud activa con asociaciones activas
- **THEN** el MID responde HTTP `200` con IDs únicos en `Proveedores`
- **AND** devuelve una identidad correlacionada por `ProveedorId` para cada ID
- **AND** la asociación no se presenta como evidencia de una cotización enviada

### Requirement: Mantener errores de dependencias distinguibles

El sistema SHALL responder HTTP `502` con `Success: false` y `Data: null` si no
puede obtener datos confiables de sus dependencias. No SHALL convertir esos
errores en una lista vacía.

#### Scenario: Dependencia no disponible o respuesta inconsistente

- **WHEN** una dependencia falla o devuelve datos inválidos para la consulta
- **THEN** el MID responde HTTP `502` con el envelope de error

### Requirement: El MF conserva la diferencia entre error y resultado vacío

El MF SHALL consumir la ruta con el ID raíz y validar la forma y correlación de
la respuesta. Una respuesta `200` con las dos colecciones vacías SHALL ser un
resultado válido y mostrarse como estado sin oferentes. Una respuesta HTTP
`404` SHALL permanecer como error de consulta y no convertirse en un resultado
vacío.

#### Scenario: MF recibe una lista vacía válida

- **WHEN** el MID responde `200` para una solicitud existente sin asociaciones
- **THEN** el MF muestra el estado sin oferentes

#### Scenario: MF recibe una solicitud no encontrada

- **WHEN** el MID responde `404`
- **THEN** el MF conserva el error y muestra su estado de error
- **AND** no muestra la consulta como exitosa ni como una lista vacía

## Dependencias y fuente del contrato

El MID obtiene el estado de la solicitud y las asociaciones mediante las
operaciones existentes de Cotizaciones CRUD. El contrato de esas operaciones
está en
[`docs/contratos/cotizaciones_crud/swagger.yml`](../../../docs/contratos/cotizaciones_crud/swagger.yml);
la distinción entre solicitud inexistente y existente sin asociaciones es una
regla de este endpoint del MID, no del CRUD.


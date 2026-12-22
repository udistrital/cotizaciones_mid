# cotizaciones_mid

Middleware (MID) de cotizaciones de la OAS. Expone una API Beego que consume por
HTTP los CRUD externos de la plataforma. La base del proyecto sigue el mismo
patrón de capa de servicios de `agora_mid`.

## Servicios consumidos

La capa `services/` encapsula el consumo de cada CRUD externo. Cada service lee
su URL base desde `conf/app.conf` y delega la ejecución HTTP en
`github.com/udistrital/utils_oas/v2/request`, reutilizando las utilidades
compartidas de `services/http_utils.go`.

| Service               | Clave de configuración       | Operaciones                       |
| --------------------- | ---------------------------- | --------------------------------- |
| `cotizaciones`        | `CotizacionesCrudHost`       | GetAll, GetOne, Post, Put, Delete |
| `gestion_proveedores` | `GestionProveedoresCrudHost` | GetAll, GetOne, Post, Put         |
| `parametros`          | `ParametrosHost`             | GetAll, GetOne                    |
| `terceros`            | `TercerosCrudHost`           | GetAll, GetOne                    |

## Contratos

Los contratos de los CRUD consumidos están en `docs/contratos/`:

- `cotizaciones_crud/swagger.yml`
- `gestion_proveedores_crud/swagger.yml`
- `terceros_crud/swagger.yml`

## Consulta de proveedores asociados (S-07)

`GET /v1/solicitudes-cotizacion/oferentes/{solicitudId}` consulta, por el
identificador raíz de `mst_solicitud_cotizacion`, las asociaciones activas de
`rel_solicitud_cotizacion_proveedor`. La respuesta `Data` contiene ese
`SolicitudId`, una lista `Proveedores` de identificadores numéricos únicos y
`IdentidadProveedores`, con documento NIT, nombre completo y tipo de persona
vinculados por `ProveedorId`. Los datos ausentes o ambiguos se indican mediante
un estado explícito. La asociación no demuestra que se haya presentado una
cotización. Una solicitud activa sin asociaciones responde `200 OK` con listas
vacías; una solicitud inexistente o inactiva responde `404 Not Found`.

## Configuración

Las URL base de los CRUD se resuelven desde variables de entorno (ver
`.env.example`) e se inyectan en `conf/app.conf`.

## Ejecución

```bash
go mod download
go run main.go
```

El servicio queda disponible en el puerto definido por `httpport` (por defecto
`8080`).

## Pruebas

```bash
go test ./...
```

# Tasks

## 1. Configuración y arranque

- [x] 1.1 Crear `config/dotenv.go` con carga de `.env` sin sobrescribir variables ya exportadas.
- [x] 1.2 Crear `config/dotenv_test.go` con los casos de comentarios, comillas y prioridad.
- [x] 1.3 Crear `config/cors.go` con `CORSAllowedOrigins` y defaults locales.
- [x] 1.4 Crear `config/cors_test.go`.
- [x] 1.5 Ajustar `main.go` para cargar `.env`, recargar `conf/app.conf`, inyectar el servicio y registrar CORS, `Authorization`, `apistatus`, `security` y `customerror`.
- [x] 1.6 Corregir `.env.example` y `.env`: puerto `8084`, `PARAMETROS_SERVICE` con `/v1/` y variables de estado.

## 2. Envelope y utilidades HTTP

- [x] 2.1 Extender `utils/response.go` con `APIResponse`, `MetaData`, `Aviso`, `WriteSuccess`, `WriteSuccessWithWarnings`, `WritePartial`, `WriteError` y `AbortWithError`.
- [x] 2.2 Crear `controllers/comun.go` con decodificación estricta, límite de cuerpo y lectura de IDs.
- [x] 2.3 Crear `services/api_response.go` con decodificación de listas y `Total`.

## 3. Resolución de catálogos

- [x] 3.1 Crear `services/parametros_codigo.go` con resolución por `CodigoAbreviacion` y caché.
- [x] 3.2 Crear `services/parametros_codigo_test.go` con caché, duplicados, 401/403 y no encontrado.
- [x] 3.3 Resolver `BORRADOR` desde `main.go` con `EST_SOL_COT` y `BORRADOR`.

## 4. Servicio de solicitud

- [x] 4.1 Crear `models/solicitud.go` con los DTOs de creación, actualización y respuesta.
- [x] 4.2 Implementar `Crear`: maestro, versión vigente e historial de estado.
- [x] 4.3 Implementar la compensación y los avisos de operación parcial.
- [x] 4.4 Implementar `Actualizar`: estado `BORRADOR`, versión vigente única, mezcla y preservación de auditoría.
- [x] 4.5 Implementar `Obtener`: maestro activo y versión activa (vigente o histórica).
- [x] 4.6 Normalizar `NumeroNecesidad` y validar fechas.
- [x] 4.7 Traducir los errores del CRUD y de Parámetros a `400/401/403/404/409/500/502`.
- [x] 4.8 Crear `services/solicitud_test.go` con CRUD simulado para éxito, parcial, merge, `null`, creador inmutable y errores.

## 5. Controllers y rutas

- [x] 5.1 Crear `controllers/solicitud.go` con `Post`, `Put` y `GetOne`.
- [x] 5.2 Añadir anotaciones Swagger 2.0 a los tres endpoints.
- [x] 5.3 Mapear el resultado parcial a `206` con `MetaData.Errors`.
- [x] 5.4 Crear `controllers/solicitud_test.go` con servicio fake.
- [x] 5.5 Registrar `POST /v1/solicitud`, `PUT /v1/solicitud/{id}` y `GET /v1/solicitud/{id}` en `routers/router.go`.

## 6. Pruebas y verificación

- [x] 6.1 Ejecutar `gofmt` y `go vet ./...`.
- [x] 6.2 Ejecutar `go test ./...`.
- [x] 6.3 Ejecutar `go build ./...`.
- [x] 6.4 Levantar `cotizaciones_crud` en `8082` y el MID en `8084`.
- [x] 6.5 Probar `POST`, `PUT` y `GET` con `curl`.
- [x] 6.6 Verificar en PostgreSQL: mismo `mst.id`, mismo `hist.id`, creador y fecha de creación intactos, estado `8194` y `registro_actual=true`.
- [x] 6.7 Probar errores: obligatorios, fechas, estado distinto de `BORRADOR`, solicitud inexistente y payload incompleto.

## 7. OpenSpec y documentación

- [x] 7.1 Crear `openspec/config.yaml`, el cambio y la spec delta.
- [x] 7.2 Crear la spec vigente `openspec/specs/solicitud-cotizacion/spec.md`.
- [x] 7.3 Actualizar `README.md` con endpoints, variables y ejecución con `bee run`.
- [x] 7.4 Generar `swagger/swagger.yml` y `swagger/swagger.json`.
- [x] 7.5 Marcar las tareas completadas. El cambio queda activo hasta integrar la PR; luego se archiva en `openspec/changes/archive/`.
- [x] 7.6 Crear el catálogo `UND_EJEC_COT` (`RECTORIA`/`IDEXUD`) y sus scripts SQL en `agora_documentacion/docs/unidad-ejecutora-cotizacion/`.
- [x] 7.7 Documentar que los datos de SICAPITAL sin columna se reconsultan en vivo y que el snapshot `JSONB` queda como ampliación futura.

## 8. Obligatoriedad y edición del paso 1

- [x] 8.1 Exigir `NumeroNecesidad` en el `POST`.
- [x] 8.2 Exigir `OrdenadorGastoId` en el `PUT` que incluye el paso 2 cuando no esté almacenado.
- [x] 8.3 Permitir corregir `Vigencia`, `UnidadEjecutoraId`, `NumeroNecesidad`, `Titulo` y los textos del paso 1 sobre la misma versión.
- [x] 8.4 Validar `> 0` los IDs opcionales de pasos posteriores en el `PUT`.
- [x] 8.5 Actualizar pruebas, OpenSpec y README.

## 9. Identificador de versión en la ruta

- [x] 9.1 Cambiar `GET/PUT /v1/solicitud/{id}` para recibir `hist_mst_solicitud_cotizacion.id`.
- [x] 9.2 Devolver `Data.Id` (versión), `Data.SolicitudId` (raíz) y `Data.VersionId` (alias) en `POST`.
- [x] 9.3 Validar versión vigente, raíz activa y estado `BORRADOR` en `PUT`.
- [x] 9.4 Actualizar pruebas de servicio y controlador con raíz distinta de versión.
- [x] 9.5 Actualizar OpenSpec y documentar el cambio en `avance3.md`.

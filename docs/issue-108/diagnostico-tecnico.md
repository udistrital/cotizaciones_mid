# Issue #108 – Diagnóstico técnico

**Issue:** Implementación e integración de consulta de proveedores por actividad económica  
**Repositorio:** cotizaciones_mid  
**Rama de trabajo:** feature/issue-108-proveedores-actividad-economica  
**Estado:** Diagnóstico técnico; implementación funcional pendiente.

## 1. Objetivo

Documentar los componentes y contratos involucrados en el flujo de selección de actividades económicas de una solicitud de cotización y su utilización para consultar proveedores coincidentes.

El alcance contempla:

- Registrar y recuperar las actividades económicas asociadas a una solicitud.
- Consultar proveedores a partir de las actividades seleccionadas.
- Generar un archivo con los proveedores coincidentes y retornar su contenido en Base64.
- Verificar persistencia, búsqueda, resultados vacíos y generación del archivo.

## 2. Componentes analizados

### 2.1. Microfrontend de Cotizaciones

Repositorio: `gestion_cotizaciones_mf`

Se revisó el paso 5 del asistente de solicitud, correspondiente a proveedores objetivo.

Hallazgos:

- El formulario consulta el catálogo CIIU mediante el servicio de parámetros.
- Permite seleccionar actividades económicas y conservarlas en el estado del formulario.
- La información puede recuperarse desde los mecanismos locales de edición y borrador.
- La búsqueda de proveedores existente utiliza información de prueba.
- No se identificó integración efectiva con un endpoint de búsqueda de proveedores por actividad económica.
- La selección conserva un identificador local, por lo que debe verificarse la correspondencia con el identificador institucional antes de persistirla.

### 2.2. Microfrontend de registro de proveedores

Repositorio: `agora_gestion_personas_mf`

Se revisaron los formularios de persona natural y persona jurídica, sus modelos de payload y los mapeadores de integración con el MID.

Hallazgos:

- Ambos formularios permiten capturar actividades económicas CIIU.
- Se identificaron los campos `actividadesCiiu` y `actividadCiiuPrincipalId`.
- Los payloads actuales de registro no incorporan la relación de actividades económicas.
- El modelo `PersonaJuridicaCatalogosPayload` contempla una estructura `actividad_economica_proveedor`, pero no se encontró evidencia de que esté integrada en el flujo efectivo de registro.
- Es necesario definir cómo se persistirán las actividades económicas junto con el proveedor.

### 2.3. Contrato de Gestión de Proveedores CRUD

Archivo revisado: `docs/contratos/gestion_proveedores_crud/swagger.yml`

Se identificó el recurso `ActividadEconomicaProveedor`, con operaciones de consulta, creación, actualización y eliminación.

El modelo contempla, entre otros, los campos:

- `ActividadEconomicaId`
- `ProveedorId`
- `Activo`
- `UsuarioModificacionId`

Este recurso representa la relación entre un proveedor y una actividad económica.

### 2.4. Contrato de Cotizaciones CRUD

Archivo revisado: `docs/contratos/cotizaciones_crud/swagger.yml`

Se identificó el recurso `SolicitudCotizacionActividadEconomica`, que contempla:

- `ActividadEconomicaId`
- `MstSolicitudCotizacionId`
- `Activo`
- `UsuarioCreacionId`
- `UsuarioModificacionId`

Este recurso permite asociar actividades económicas con una solicitud de cotización.

La relación entre el identificador utilizado por el catálogo CIIU y `ActividadEconomicaId` todavía debe verificarse.

### 2.5. Terceros CRUD

Se revisó el contrato de Terceros CRUD y la relación entre el tercero y el proveedor.

Se identificó que el proveedor referencia al tercero mediante `TerceroId`. No se encontró en este contrato evidencia de que el CRUD de terceros sea el responsable de administrar el catálogo CIIU.

## 3. Análisis del MID

Se identificó en el repositorio `agora_mid` la implementación del servicio de proveedores.

Componentes localizados:

- `controllers/proveedor.go`: controlador para consulta, consulta de listas y escritura de proveedores.
- `services/proveedor.go`: servicios de lectura y consulta.
- `services/proveedor_write.go`: orquestación de escritura y materialización del proveedor.
- `services/write_resolvers_nucleo.go`: registro de resolvers de escritura.
- `config/relaciones_proveedor.yaml`: configuración declarativa de las relaciones del proveedor.

La configuración revisada contempla relaciones con tercero, proveedor natural, proveedor jurídico, contacto y cuenta bancaria.

No se identificó en dicha configuración una relación declarada para `ActividadEconomicaProveedor`.

Por tanto, se debe estudiar la incorporación de esta relación siguiendo el mecanismo de materialización existente, sin asumir todavía el diseño definitivo.

## 4. Brechas técnicas identificadas

1. Las actividades económicas seleccionadas en el registro de proveedores no están incorporadas en los payloads efectivos de registro revisados.
2. La selección CIIU del microfrontend de Cotizaciones todavía no está conectada a una persistencia remota verificada.
3. No está confirmada la correspondencia entre el identificador del catálogo de Parámetros y `ActividadEconomicaId`.
4. La configuración de relaciones de escritura del MID no contempla actualmente la relación de actividades económicas del proveedor.
5. La búsqueda de proveedores del paso 5 todavía utiliza información de prueba.
6. No se ha implementado ni verificado la generación del archivo de resultados en Base64.

## 5. Decisiones funcionales pendientes

Antes de implementar la búsqueda deben definirse o confirmarse:

- Regla de coincidencia entre actividades económicas: ANY o ALL.
- Criterios de elegibilidad del proveedor.
- Tratamiento de actividades inactivas.
- Comportamiento cuando no se seleccionan actividades.
- Estrategia de eliminación de duplicados.
- Formato de exportación: XLSX o CSV.
- Columnas y alcance de los resultados exportados.
- Si el archivo incluirá todos los resultados o únicamente los de la página consultada.
- Identificador de usuario requerido para auditoría.
- Alcance de la persistencia para solicitudes nuevas y existentes.

Estas reglas no se consideran aprobadas ni implementadas en este diagnóstico.

## 6. Próximas actividades técnicas

1. Revisar los resolvers y el mecanismo de escritura del MID.
2. Confirmar la estructura y las relaciones físicas del CRUD de Gestión de Proveedores.
3. Verificar la correspondencia de identificadores del catálogo CIIU.
4. Definir el contrato de persistencia y recuperación de actividades económicas de la solicitud.
5. Diseñar la consulta de proveedores por actividades económicas.
6. Implementar la integración entre MID y microfrontend.
7. Implementar la generación del archivo y la respuesta Base64 con nombre y tipo MIME.
8. Ejecutar pruebas de persistencia, búsqueda, resultados vacíos, deduplicación, elegibilidad y decodificación del archivo.

## 7. Estado del avance

| Componente | Estado |
|---|---|
| Diagnóstico de microfrontends | Revisado |
| Contratos de Cotizaciones CRUD y Gestión de Proveedores CRUD | Revisados |
| Contrato de Terceros CRUD | Revisado |
| Controladores y servicios de proveedores en `agora_mid` | Identificados |
| Configuración declarativa de relaciones | Revisada |
| Correspondencia de identificadores CIIU | Pendiente |
| Reglas funcionales de coincidencia | Pendientes |
| Persistencia de actividades económicas | Pendiente |
| Endpoint de búsqueda | Pendiente |
| Exportación Base64 | Pendiente |
| Pruebas funcionales | Pendientes |

**Conclusión:** se completó una primera fase de diagnóstico técnico y se identificaron las principales brechas de integración entre la selección CIIU, la persistencia de actividades económicas y la consulta de proveedores. La implementación funcional queda pendiente de cerrar las verificaciones y decisiones descritas en este documento.

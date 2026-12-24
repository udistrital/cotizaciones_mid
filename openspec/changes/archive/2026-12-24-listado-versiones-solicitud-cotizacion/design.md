# Design

## Context

El listado actual arma la consulta genérica de versiones en
`services/solicitud_listado.go`; el controlador solo lee `estado` singular.
El MID no consulta PostgreSQL directamente: realiza llamadas HTTP al CRUD con
el contexto de la petición. La actualización existente de una solicitud exige
`BORRADOR_COT` y fuerza ese estado en el `PUT`; las operaciones individuales de
ítems también exigen Borrador. El cargue masivo ya rechaza versiones no vigentes.

La edición restringida del MF solo permite cambiar fecha de cierre e ítems.
`OrdenadorGastoId` se presenta como dato de solo lectura y no forma parte de los
campos editables de esa modalidad. La selección de versión y los filtros deben
seguir el contrato CRUD ya implementado y verificado, documentado en
`agora_documentacion:docs/integracion-mid/cotizaciones/plan-endpoints-mid.md`
y
`agora_documentacion:docs/integracion-mid/plans/issue-107/listado-versiones-solicitud-crud/`.

## Goals / Non-Goals

**Goals:**

- Mantener en el MID la resolución de códigos de estado prioritarios y la
  adaptación de las respuestas CRUD al modelo público existente.
- Enviar filtros tipados al endpoint especializado y evitar traer el catálogo
  completo de versiones para seleccionar y paginar en memoria.
- Aplicar la misma visibilidad y orden de selección acordados con CRUD.
- Asegurar que la versión de modificación siga editable en el MF sin convertirla
  en vigente ni habilitar el cargue masivo.

**Non-Goals:**

- Modificar el GET genérico del CRUD, el esquema de base de datos o el MF.
- Resolver la ruta del editor del MF.
- Corregir datos históricos que incumplan la unicidad; se reportan como error.

## Decisions

### Integración con el listado del CRUD

Usar `GET /v1/solicitudes-cotizacion/listado-versiones` con parámetros explícitos
de visibilidad, identificador del tercero, modo, filtros, página y tamaño. El
MID no enviará una expresión libre `query`. En modo predeterminado enviará los
IDs de prioridad resueltos por código mediante Parámetros; en modo `estados`
enviará sin reinterpretación la lista de IDs numéricos proporcionada por el
cliente. La ruta, nombres de parámetros, modos, filtros, envelope y códigos de
respuesta ya están implementados y documentados por el CRUD; el MID debe
consumir ese contrato y cubrirlo con las pruebas de integración de este cambio.

Se conservan los filtros existentes de vigencia, unidad ejecutora, tipo y
búsqueda. En modo predeterminado, `vigencia` se aplica antes de seleccionar
porque la regla del dominio garantiza una vigencia única entre versiones. La
selección precede a la visibilidad del encargado y a filtros que pueden variar
entre versiones, para no hacer aparecer versiones históricas solo porque
coinciden con el filtro. La visibilidad del solicitante usa el creador del
maestro; la del encargado filtra la versión seleccionada por
`OrdenadorGastoId`, sin fallback a otra versión. En modo `estados`, los filtros
se aplican a cada versión coincidente y no hay selección ni fallback.

El CRUD aplica orden, conteo y paginación al conjunto final. El MID transforma
las filas al modelo `SolicitudListadoItem` como hoy, y preserva el total,
página y tamaño de respuesta. Los catálogos de estado y clasificación se siguen
resolviendo para presentar los nombres legibles en la respuesta; los IDs
explícitos de `estados` no requieren resolución.

Alternativa descartada: pedir `limit=0` al GET genérico y agrupar en el MID.
Eso transfiere todas las versiones, aumenta memoria/latencia y obliga a
reimplementar el conteo y la paginación con semántica que el CRUD debe garantizar.

### Validación del filtro `estados`

El controlador interpreta `estados` como una secuencia no vacía de enteros
positivos separados por `|`, rechaza valores vacíos, no numéricos o no
positivos con `400`, y no llama al CRUD ante entrada inválida. El MID pasa los
IDs directamente; no comprueba su pertenencia al catálogo. Un ID válido sin
coincidencias produce una respuesta vacía `200`. El parámetro legado `estado`
no filtra resultados.

### Errores de consulta e integridad

Los fallos de transporte, cancelación, timeout, decodificación o respuesta
inesperada del CRUD se registran con el mecanismo HTTP existente y se traducen
al error público neutro del listado. El CRUD debe identificar el conflicto por
duplicidad de versiones en estados prioritarios; el MID lo expone como `502`
con mensaje explícito de integridad, no como una lista parcial o una selección
arbitraria. Los errores de Parámetros se traducen con las reglas existentes.

Las llamadas siguen usando el `context.Context` recibido; no se añade un
timeout independiente ni una configuración nueva en el MID. La cancelación y
los timeouts del contexto se propagan al cliente HTTP y se registran como tales.

### Estado y edición de modificaciones

Resolver `MODIFICANDO_SOL_COT` desde Parámetros antes de crear la versión.
Persistir ese ID tanto en la versión como en su historial de estado. Para
detectar una modificación abierta, consultar las versiones activas no vigentes
en `MODIFICANDO_SOL_COT` o `EN_REVISION_ORD_COT`; la presencia de cualquiera
bloquea una nueva apertura.

Las validaciones de edición de solicitud e ítems aceptan `MODIFICANDO_SOL_COT`
solo si la versión está activa y `RegistroActual=false`. El `PUT` conserva el
estado persistido y el valor de `RegistroActual`. La revisión sigue bloqueada
para escritura. El cargue masivo conserva la regla actual: solo se procesa la
versión vigente en Borrador.

Alternativa descartada: dejar la modificación en Borrador y distinguirla solo
por `RegistroActual=false`. Eso no permite que el listado identifique el estado
de trabajo ni diferencia un borrador inicial de una modificación abierta.

### Resultado remoto desconocido en escrituras

No reintentar a ciegas las escrituras HTTP. Si el CRUD confirma la creación de
la versión, pero falla una escritura posterior de historial o relaciones, se
mantiene la compensación existente mediante borrado lógico; si falla la
compensación, responder `502` indicando que puede quedar una modificación
abierta. Si no se conoce el resultado del `POST` inicial, no hay un ID seguro
para compensar: responder `502`, registrar la causa y advertir que el resultado
puede haber creado una versión; un nuevo intento detectará la modificación
abierta en lugar de crear otra. Los `PUT` son actualización en sitio y no deben
alterar el estado ni el marcador de vigencia al reintentarse.

## Risks / Trade-offs

- **El contrato CRUD puede evolucionar de forma independiente** → mantener
  sincronizados el contrato del plan CRUD y la implementación del MID; probar
  contra la misma ruta, nombres de parámetros, envelope y códigos de error.
- **Datos existentes con varias versiones prioritarias** → devolver error
  explícito, registrar el detalle técnico sin exponerlo al cliente y corregir
  esos datos por un proceso separado.
- **Fallo después de una escritura remota** → compensar cuando se conozca el ID;
  ante resultado desconocido, no repetir ni borrar arbitrariamente y dejar
  explícita la posibilidad de una modificación abierta.
- **Paginación entre peticiones concurrentes** → el CRUD garantiza conteo y
  página consistentes por respuesta; cambios entre distintas peticiones pueden
  desplazar resultados, como con cualquier paginación por offset.

## Migration Plan

1. El endpoint CRUD especializado queda implementado y documentado; verificar
   su despliegue en el ambiente destino antes de activar el MID.
2. Desplegar el MID que consume ese endpoint y reemplaza el parámetro `estado`
   por `estados`; coordinar el cambio con sus consumidores.
3. Desplegar la creación y edición de modificaciones con el nuevo estado,
   manteniendo el cargue masivo restringido.
4. Ante una regresión, revertir el MID antes que retirar el endpoint CRUD. No
   se requiere migración de esquema; las versiones existentes mantienen su
   estado y no se reinterpretan automáticamente.

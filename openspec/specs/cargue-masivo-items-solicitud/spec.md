# cargue-masivo-items-solicitud Specification

## Purpose

Permite registrar un lote de ítems en una versión de solicitud de cotización en Borrador, a partir de un archivo de la plantilla institucional. El MID lee el archivo, valida cada fila contra los catálogos de Parámetros, crea los ítems válidos y guarda el resultado del lote en el CRUD.

## Requirements

### Requirement: Identificadores y precondiciones del cargue

El sistema SHALL exponer `POST /v1/solicitud/detalle/cargue-masivo/{id}`, donde `{id}` es `hist_mst_solicitud_cotizacion.id`. Un `{id}` que no sea entero positivo SHALL responder `400` sin consultar el CRUD. El cuerpo SHALL incluir `base64data` (texto no vacío), `enlace_plantilla` (texto no vacío) y `UsuarioCreacionId` (entero positivo). El `enlace_plantilla` SHALL guardarse tal como llega, sin validarlo contra la plantilla oficial (decisión del 16 de diciembre).

#### Scenario: Identificador de versión no positivo

- **WHEN** `{id}` es `0`, negativo o no numérico
- **THEN** el MID responde `400` sin leer el archivo

#### Scenario: Archivo ausente

- **WHEN** `base64data` está vacío, es nulo o no es texto
- **THEN** el MID responde `400` sin leer el archivo

#### Scenario: Usuario ausente o no positivo

- **WHEN** `UsuarioCreacionId` es nulo, cero o negativo
- **THEN** el MID responde `400` sin leer el archivo

#### Scenario: Ruta anterior sin uso

- **WHEN** el cliente llama a `POST /v1/solicitud/{id}/detalle/cargue-masivo`
- **THEN** el MID responde `404` porque esa ruta ya no existe

### Requirement: Estado de la versión

El sistema SHALL aceptar el cargue solo cuando la versión `{id}` está activa, su maestro está activo, la versión está en estado Borrador y es la versión vigente (`RegistroActual=true`). Una versión de modificación en Borrador (`RegistroActual=false`) SHALL rechazarse con `409` sin crear ítems ni registrar un cargue.

#### Scenario: Versión inexistente o inactiva

- **WHEN** la versión no existe, está inactiva o su maestro está inactivo
- **THEN** el MID responde `404` sin crear ítems

#### Scenario: Versión fuera de Borrador

- **WHEN** la versión existe y está activa, pero no está en Borrador
- **THEN** el MID responde `409` sin crear ítems y sin registrar un cargue

#### Scenario: Modificación en Borrador

- **WHEN** la versión está en Borrador, activa, con `RegistroActual=false`
- **THEN** el MID responde `409` sin crear ítems y sin registrar un cargue

#### Scenario: Primer Borrador

- **WHEN** la versión está en Borrador, activa y con `RegistroActual=true`
- **THEN** el MID procesa el cargue

### Requirement: Enlace de la plantilla

El sistema SHALL responder `400` sin leer el archivo cuando `enlace_plantilla` esté ausente, nulo o vacío. El sistema SHALL guardar el enlace recibido en `cargue_masivo.enlace_plantilla` sin validarlo contra la plantilla oficial.

#### Scenario: Enlace ausente

- **WHEN** el cuerpo no incluye `enlace_plantilla`
- **THEN** el MID responde `400` sin leer el archivo ni crear ítems

#### Scenario: Enlace recibido

- **WHEN** el cuerpo incluye un `enlace_plantilla` no vacío y el archivo es válido
- **THEN** el registro en `cargue_masivo` guarda el enlace tal como llegó

### Requirement: Lectura de la plantilla

El sistema SHALL leer la primera hoja del archivo y SHALL localizar el encabezado buscando la fila que contiene las columnas `Tipo`, `Nombre`, `Descripción`, `Unidad` y `Cantidad`. Las filas anteriores al encabezado, como un título, SHALL ignorarse. Las filas totalmente vacías SHALL ignorarse.

#### Scenario: Encabezado debajo de un título

- **WHEN** la fila 1 es un título y la fila 2 contiene las cinco columnas
- **THEN** el MID procesa las filas posteriores a la fila 2 como datos

#### Scenario: Columnas faltantes

- **WHEN** el archivo no contiene alguna de las cinco columnas en las primeras 50 filas
- **THEN** el MID responde `400` indicando las columnas faltantes, sin crear ítems y sin registrar un cargue

#### Scenario: Archivo sin filas de datos

- **WHEN** el archivo tiene encabezado pero ninguna fila con datos debajo
- **THEN** el MID responde `400` sin crear ítems y sin registrar un cargue

#### Scenario: Archivo que no es un xlsx legible

- **WHEN** el contenido decodificado no es un libro de Excel legible
- **THEN** el MID responde `400` sin crear ítems y sin registrar un cargue

### Requirement: Normalización de los valores de catálogo

El sistema SHALL comparar `Tipo` y `Unidad` con los nombres del catálogo sin distinguir mayúsculas ni tildes, y SHALL eliminar todos los espacios antes de comparar. Ningún otro signo de puntuación SHALL normalizarse.

#### Scenario: Mayúsculas y tildes

- **WHEN** la celda `Unidad` contiene `MéTRo` y el catálogo tiene `METRO`
- **THEN** la fila se valida con `METRO`

#### Scenario: Letra distinta

- **WHEN** la celda `Unidad` contiene `QUILO` y el catálogo no tiene un valor equivalente a `QUILO`
- **THEN** la fila se rechaza con el motivo "valor no encontrado en el catálogo"

#### Scenario: Espacios

- **WHEN** la celda `Unidad` contiene `PALÉ/ESTIBA` y el catálogo tiene `PALÉ / ESTIBA`
- **THEN** la fila se valida con `PALÉ / ESTIBA`

#### Scenario: Guion en lugar de espacio

- **WHEN** la celda `Unidad` contiene `PALE-ESTIBA`
- **THEN** la fila se rechaza con el motivo "valor no encontrado en el catálogo"

### Requirement: Validación del tipo y de la unidad

El sistema SHALL validar `Tipo` contra `TIP_NEC_COT` de Parámetros y SHALL aceptar solo `Bien` (8213) o `Servicio` (8214). El sistema SHALL validar `Unidad` contra `UND_MED_COT` de Parámetros, sin restringirla por tipo.

#### Scenario: Tipo válido

- **WHEN** la celda `Tipo` contiene `bien`
- **THEN** la fila se crea con `TipoBienServicioId` igual a 8213

#### Scenario: Tipo mixto

- **WHEN** la celda `Tipo` contiene `Bienes y servicios`
- **THEN** la fila se rechaza con el motivo "tipo no permitido para un ítem"

#### Scenario: Unidad de otro tipo

- **WHEN** un ítem de tipo `Bien` tiene la unidad `HORA DE SERVICIO`
- **THEN** la fila se crea, porque la unidad no se restringe por tipo

#### Scenario: Parámetros no disponible

- **WHEN** Parámetros no responde al cargar un catálogo
- **THEN** el MID responde `502` sin crear ítems y sin registrar un cargue

### Requirement: Validación del nombre y de la descripción

El sistema SHALL aceptar `Nombre` como texto libre no nulo, sin validar contra catálogo, y de hasta 300 caracteres. `Nombre` SHALL rechazarse si está vacío tras recortar sus espacios de los extremos, o si supera 300 caracteres. `Descripción` SHALL tener al menos 15 caracteres.

#### Scenario: Nombre fuera de catálogo

- **WHEN** la celda `Nombre` contiene `Monitor 27 IPS`
- **THEN** la fila se crea, aunque el texto no esté en el catálogo

#### Scenario: Nombre vacío

- **WHEN** la celda `Nombre` está vacía o solo tiene espacios
- **THEN** la fila se rechaza con el motivo "nombre obligatorio"

#### Scenario: Nombre de más de 300 caracteres

- **WHEN** la celda `Nombre` tiene 301 caracteres
- **THEN** la fila se rechaza con el motivo "nombre de más de 300 caracteres"

#### Scenario: Descripción corta

- **WHEN** la celda `Descripción` tiene 14 caracteres
- **THEN** la fila se rechaza con el motivo "descripción de al menos 15 caracteres"

### Requirement: Interpretación de la cantidad

El sistema SHALL interpretar `Cantidad` así: una celda numérica se acepta tal como está. En texto, el sistema SHALL eliminar los espacios y los guiones, SHALL tratar el punto y la coma como separadores decimales, y SHALL redondear a dos decimales con mitad hacia arriba. El sistema SHALL rechazar el texto que contenga letras, que tenga dos separadores decimales, o cuyo valor redondeado sea cero o negativo. Una celda vacía SHALL rechazarse. Un valor de más de 12 dígitos enteros SHALL rechazarse.

#### Scenario: Espacios como separador de miles

- **WHEN** la celda contiene `100 000` o `10 0000`
- **THEN** la cantidad es 100000

#### Scenario: Coma como decimal

- **WHEN** la celda contiene `454,00`
- **THEN** la cantidad es 454

#### Scenario: Punto con tres dígitos

- **WHEN** la celda contiene `100,000`
- **THEN** la cantidad es 100

#### Scenario: Redondeo

- **WHEN** la celda contiene `454,005`
- **THEN** la cantidad es 454,01

#### Scenario: Dos separadores decimales

- **WHEN** la celda contiene `1.234,50`
- **THEN** la fila se rechaza con el motivo "cantidad no válida"

#### Scenario: Valor que queda en cero

- **WHEN** la celda contiene `0,001`
- **THEN** la fila se rechaza con el motivo "cantidad no válida" porque redondea a cero

#### Scenario: Valor negativo o cero

- **WHEN** la celda contiene `-5` o `0`
- **THEN** la fila se rechaza con el motivo "cantidad no válida"

#### Scenario: Celda vacía

- **WHEN** la celda `Cantidad` está vacía
- **THEN** la fila se rechaza con el motivo "cantidad no válida"

#### Scenario: Trece dígitos enteros

- **WHEN** la celda contiene `1234567890123`
- **THEN** la fila se rechaza con el motivo "cantidad no válida"

#### Scenario: Letras

- **WHEN** la celda contiene `diez`
- **THEN** la fila se rechaza con el motivo "cantidad no válida"

### Requirement: Alta de los ítems válidos

El sistema SHALL crear cada fila válida como ítem de la versión, con `tipo_registro` igual a `CARGUE_MASIVO`, con `DetSolicitudCotizacionId` asignado en el servidor como el máximo de la solicitud más uno, y con `UsuarioCreacionId` del cuerpo. Cada fila SHALL procesarse de forma independiente: una fila rechazada, o cuya escritura falle, no impide crear las demás. Cada error de una fila rechazada SHALL aparecer en `Erróneos`.

#### Scenario: Lote con todas las filas válidas

- **WHEN** todas las filas son válidas
- **THEN** el MID crea un ítem por fila, con identificadores consecutivos, y responde `201`

#### Scenario: Lote con filas rechazadas

- **WHEN** algunas filas son válidas y otras no
- **THEN** el MID crea los ítems válidos, lista cada error de cada fila rechazada con su `Columna`, `Valor` y motivo, y responde `206`

#### Scenario: Fallo al escribir el ítem

- **WHEN** el CRUD no confirma la escritura del ítem de una fila válida
- **THEN** el MID registra la fila en `Erróneos` con el motivo "no fue posible registrar el ítem", sin repetir la escritura, y continúa con las filas siguientes

#### Scenario: Versión fuera de Borrador durante el lote

- **WHEN** la versión deja de estar en Borrador antes de terminar el lote
- **THEN** las filas restantes se rechazan con el motivo "la versión no está en Borrador"

### Requirement: Reintento de la relación del ítem

La escritura de la relación del ítem con la versión SHALL repetirse hasta completar tres intentos en total, sin esperas entre ellos. Antes de cada reintento, el MID SHALL consultar si la relación activa ya existe, y si existe SHALL tratarla como creada. La escritura del ítem no SHALL repetirse.

#### Scenario: Fallo al relacionar el ítem

- **WHEN** la escritura de la relación del ítem con la versión falla
- **THEN** el MID consulta si la relación activa ya existe; si existe, la fila se acepta. Si no existe, repite la escritura, hasta tres intentos en total. Si la consulta falla, cuenta como un intento fallido. Si los tres intentos fallan, registra la fila en `Erróneos` con el motivo "no fue posible relacionar el ítem con la versión" y continúa con las filas siguientes

### Requirement: Registro del resultado

El sistema SHALL registrar el resultado de cada lote procesado en `cargue_masivo` del CRUD, con los totales de filas, aceptadas y rechazadas, el `persona_id` como tercero que carga, el `enlace_plantilla` recibido y la `respuesta` con la forma del requisito "Forma de la respuesta del lote". `Rechazados` SHALL contar filas rechazadas, no errores. El registro SHALL escribirse al terminar el lote. Si la escritura falla, el MID SHALL repetirla hasta completar tres intentos en total, sin esperas entre ellos.

#### Scenario: Respuesta con filas aceptadas y rechazadas

- **WHEN** el lote tiene filas aceptadas y filas rechazadas
- **THEN** `Correctos` lista cada fila aceptada con `Idx`, `DetSolicitudCotizacionId` y `HistDetSolicitudCotizacionId`, y `Erróneos` lista cada error de cada fila rechazada con `Idx`, `Columna`, `Valor` y `Error`

#### Scenario: Registro con ítems creados

- **WHEN** el lote termina con filas aceptadas
- **THEN** el MID escribe un registro con los totales y `respuesta` que incluye los identificadores de los ítems creados

#### Scenario: Registro de un lote sin filas aceptadas

- **WHEN** el lote termina con todas las filas rechazadas
- **THEN** el MID escribe el registro con `aceptados = 0` y responde `206`

#### Scenario: Lote no procesado

- **WHEN** el archivo no pasa la lectura de plantilla
- **THEN** no se escribe registro en `cargue_masivo`

#### Scenario: Reintento del registro

- **WHEN** la escritura en `cargue_masivo` falla
- **THEN** el MID repite la escritura, hasta tres intentos en total

#### Scenario: Fallo al registrar

- **WHEN** los ítems se crearon y los tres intentos de escritura en `cargue_masivo` fallan
- **THEN** el MID responde `502` con el resumen completo del lote en `Data` (`Correctos` y `Erróneos`) y el aviso de que el resultado no quedó registrado

### Requirement: Forma de la respuesta del lote

El sistema SHALL devolver en `Data` la misma forma que guarda en `cargue_masivo.respuesta`: `Correctos` con una entrada por fila aceptada, y `Erróneos` con una entrada por cada error de cada fila rechazada.

#### Scenario: Entrada de fila aceptada

- **WHEN** una fila se crea como ítem
- **THEN** su entrada en `Correctos` incluye `Idx`, `DetSolicitudCotizacionId` (el que ve el usuario en pantalla) y `HistDetSolicitudCotizacionId` (el identificador del sistema)

#### Scenario: Entrada de fila rechazada

- **WHEN** una fila tiene un error de campo o un motivo de lote
- **THEN** la entrada en `Erróneos` incluye `Idx`, `Columna`, `Valor` y `Error` con el motivo

#### Scenario: Índice de fila en Excel

- **WHEN** la plantilla tiene un título en la fila 1 y el encabezado en la fila 2
- **THEN** la primera fila de datos tiene `Idx` igual a 3

### Requirement: Reporte de errores por campo

El sistema SHALL reportar cada error de una fila rechazada como una entrada de `Erróneos` con `Idx`, `Columna`, `Valor` y `Error`. `Columna` SHALL ser la letra de la columna del archivo donde está la celda con el error. Los errores de una misma fila SHALL validarse todos, no solo el primero.

#### Scenario: Fila con dos errores de campo

- **WHEN** la fila 5 tiene `Tipo` igual a `Mixto` y `Unidad` igual a `QUILO`
- **THEN** `Erróneos` contiene dos entradas con `Idx` igual a 5: una con `Columna` igual a la letra de `Tipo` y `Error` "tipo no permitido para un ítem", y otra con `Columna` igual a la letra de `Unidad` y `Error` "valor no encontrado en el catálogo"

#### Scenario: Conteo de filas con varios errores

- **WHEN** un lote tiene una fila con dos errores y una fila válida
- **THEN** `Rechazados` es 1, `Aceptados` es 1 y `TotalRegistros` es 2

#### Scenario: Letra de columna según el archivo

- **WHEN** el encabezado de la plantilla está en las columnas C a G y `Unidad` está en la columna F
- **THEN** la entrada del error de `Unidad` tiene `Columna` igual a "F"

#### Scenario: Motivo de lote

- **WHEN** una fila válida no se crea por un fallo del CRUD
- **THEN** la entrada en `Erróneos` tiene `Columna` igual a `""` y `Valor` igual a `null`

### Requirement: Valor mostrado en los errores

El sistema SHALL informar en `Valor` el texto original de la celda, sin normalizar, recortado a 50 caracteres. Si el texto se recorta, SHALL terminar en "…". Una celda vacía o con solo espacios SHALL tener `Valor` igual a `""`. Para un error de `Nombre` con más de 300 caracteres, `Valor` SHALL ser `null` y el motivo SHALL indicar la longitud.

#### Scenario: Valor recortado

- **WHEN** la celda `Unidad` tiene 80 caracteres y no existe en el catálogo
- **THEN** `Valor` contiene los primeros 50 caracteres seguidos de "…"

#### Scenario: Celda vacía

- **WHEN** la celda `Cantidad` está vacía
- **THEN** la entrada tiene `Valor` igual a `""` y `Error` "cantidad no válida"

#### Scenario: Nombre demasiado largo

- **WHEN** la celda `Nombre` tiene 301 caracteres
- **THEN** la entrada tiene `Columna` igual a la letra de `Nombre`, `Valor` igual a `null` y `Error` "nombre de más de 300 caracteres"

#### Scenario: Cantidad numérica

- **WHEN** la celda `Cantidad` es un número negativo, con valor -5
- **THEN** la entrada tiene `Valor` igual a "-5" y `Error` "cantidad no válida"

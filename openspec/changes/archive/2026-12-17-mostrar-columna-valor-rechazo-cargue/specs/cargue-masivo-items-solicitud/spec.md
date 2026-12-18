# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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

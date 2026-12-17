# Tasks

## 1. Letra de columna del encabezado

- [ ] 1.1 Escribir la prueba de `leerPlantillaCargue` con el encabezado en las columnas C a G, y verificar que falla porque la fila no expone la letra de cada columna. Cubre el escenario "Letra de columna según el archivo".
- [ ] 1.2 Guardar en `filaCargue` la letra de cada columna obligatoria, calculada con `excelize.ColumnNumberToName(posición + 1)`, y verificar que la prueba de 1.1 pasa.
- [ ] 1.3 Verificar que las pruebas existentes de lectura de plantilla siguen pasando con el encabezado en la columna A.

## 2. Validación de todos los campos de la fila

- [ ] 2.1 Escribir la prueba de `validarFilaCargue` con `Tipo` inválido y `Unidad` inválida, y verificar que falla porque solo devuelve un motivo. Cubre el escenario "Fila con dos errores de campo".
- [ ] 2.2 Cambiar `validarFilaCargue` para devolver los campos válidos y una lista de errores por campo, en el orden Tipo, Nombre, Descripción, Unidad, Cantidad. Los campos solo se devuelven si la lista está vacía. Verificar que las pruebas de 2.1 y de la tabla de motivos existente pasan.

## 3. Valor mostrado y recorte

- [ ] 3.1 Escribir las pruebas de `Valor`: texto de 80 caracteres recortado a 50 más "…", texto de exactamente 50 sin recorte, texto con acentos recortado por caracteres y no por bytes, celda vacía o con solo espacios igual a `""`, `Nombre` de 301 caracteres igual a `nil`, y cantidad numérica -5 igual a "-5". Verificar que fallan. Cubre los escenarios "Valor recortado", "Celda vacía", "Nombre demasiado largo" y "Cantidad numérica".
- [ ] 3.2 Implementar la asignación de `Valor` por campo y el recorte por caracteres, y verificar que las pruebas de 3.1 pasan.

## 4. Lote y registro

- [ ] 4.1 Escribir las pruebas del lote: una fila con dos errores produce dos entradas en `Erróneos` con el mismo `Idx`; un motivo de lote produce `Columna` "" y `Valor` `nil`; `Rechazados` cuenta filas distintas. Verificar que fallan. Cubre los escenarios "Conteo de filas con varios errores" y "Motivo de lote".
- [ ] 4.2 Cambiar `cargarItemsLote` para agregar una entrada por error, y `registro` para contar filas distintas en `Rechazados`. Verificar que las pruebas de 4.1 pasan.
- [ ] 4.3 Actualizar `cargue_masivo_registro_test.go` para la nueva forma de `Erróneos` y verificar que pasa.
- [ ] 4.4 Escribir la prueba de la forma JSON de `Erróneos` (claves `Idx`, `Columna`, `Valor`, `Error`) y verificar que pasa con la implementación de 4.2.

## 5. Documentación del contrato

- [ ] 5.1 Actualizar la anotación de respuesta de `controllers/cargue_masivo.go` con los campos `Columna` y `Valor`, y el conteo de filas en `Rechazados`. Verificar con `go build ./...` que el proyecto compila.

## 6. Verificación

- [ ] 6.1 Ejecutar `go build ./...` y `go test -count=1 ./...` en `cotizaciones_mid`, y verificar que todo el proyecto pasa, no solo los paquetes del cambio.
- [ ] 6.2 Verificar en vivo con una plantilla que tenga una fila con dos errores, un `Nombre` de más de 300 caracteres y encabezado en una columna distinta de A. Comprobar la respuesta del MID contra el escenario de la especificación. Restaurar o anotar los registros creados en el CRUD local, según la regla de datos del entorno.

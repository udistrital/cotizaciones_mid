# Spec Delta

## ADDED Requirements

### Requirement: Listado de ofertas de una solicitud

El sistema SHALL exponer `GET /v1/solicitud/:idSolicitud/oferta`. SHALL devolver una fila por cada invitación activa de la solicitud (`rel_solicitud_cotizacion_proveedor`). Cada fila SHALL indicar si el proveedor envió oferta y, si la envió, el resumen de la versión vigente. La consulta SHALL ser de solo lectura y SHALL usar un número de lecturas al CRUD que no dependa del número de invitaciones.

#### Scenario: Solicitud cerrada con ofertas

- **WHEN** un usuario con rol del grupo SOLICITANTE consulta una solicitud en `EN_EVALUACION_COT` con tres invitados, dos con oferta y uno sin oferta
- **THEN** el MID responde `200` con `OfertasVisibles=true` y `Conteos` igual a `{Invitados: 3, ConOferta: 2, SinOferta: 1}`
- **AND** las dos filas con oferta van primero, ordenadas por `FechaEnvio` de su versión vigente
- **AND** la fila sin oferta tiene `TieneOferta=false` y `Oferta=null`

#### Scenario: Resumen de la versión vigente

- **WHEN** un proveedor tiene una oferta con dos versiones
- **THEN** su fila tiene `Oferta.VersionId` igual a la versión con `registro_actual=true`, `NumeroVersion=2` y `CantidadVersiones=2`
- **AND** `Oferta.Totales` coincide con los totales del detalle de esa misma versión

#### Scenario: Solicitud sin invitaciones

- **WHEN** la solicitud no tiene invitaciones activas
- **THEN** el MID responde `200` con `Invitaciones` vacío y todos los conteos en `0`, sin leer ofertas

#### Scenario: Antes del cierre (RN-29)

- **WHEN** la solicitud está en `ENVIADA_PROV_COT`, `ENVIADA_PROV_MOD_COT`, `MODIFICANDO_SOL_COT`, `EN_REVISION_ORD_COT` o `MODIF_RECHAZADA_COT` y su `fecha_cierre` es de hoy o futura, o no tiene fecha de cierre
- **THEN** el MID responde `200` con `OfertasVisibles=false`, con las invitaciones y con `TieneOferta=null` y `Oferta=null` en cada una
- **AND** `Conteos.ConOferta` y `Conteos.SinOferta` son `null`
- **AND** el MID no consulta `mst_cotizacion` ni las tablas que dependen de ella

#### Scenario: Borrador o cancelada

- **WHEN** la solicitud está en `BORRADOR_COT` o en `CANCELADA_COT`
- **THEN** el MID responde `403`

#### Scenario: Listado y detalle no se mezclan

- **WHEN** el MF consulta el listado y luego el detalle de un proveedor
- **THEN** `ProveedorId`, `Oferta.Id` y `Oferta.VersionId` del listado coinciden con `ProveedorId`, `Id` y `Version.Id` del detalle

### Requirement: Consulta de la oferta de un proveedor

El sistema SHALL exponer `GET /v1/solicitud/:idSolicitud/oferta/:idProveedor`. SHALL devolver la oferta (`mst_cotizacion`) asociada a la invitación activa del proveedor en la solicitud, con la versión vigente (`registro_actual=true`), sus ítems, sus totales, sus documentos y la lista de versiones. La consulta SHALL ser de solo lectura: no hace `POST`, `PUT` ni `DELETE` a ningún CRUD.

#### Scenario: Consulta exitosa de la versión vigente

- **WHEN** un usuario con rol del grupo SOLICITANTE consulta una solicitud en `EN_EVALUACION_COT` y un proveedor invitado que tiene oferta con dos versiones
- **THEN** el MID responde `200` con `Data.SolicitudId`, `Data.ProveedorId` y `Data.InvitacionId` iguales a los de la URL y la invitación
- **AND** `Data.Version` es la versión con `registro_actual=true`, con `Numero=2` y `Vigente=true`
- **AND** `Data.Versiones` lista las dos versiones ordenadas por `FechaEnvio`
- **AND** `Data.Items` contiene solo los ítems enlazados a esa versión

#### Scenario: Consulta de una versión anterior

- **WHEN** la petición incluye `?version=` con el id de la primera versión de la oferta
- **THEN** el MID responde `200` con esa versión en `Data.Version` (`Vigente=false`) y sus ítems

#### Scenario: Versión ajena a la oferta

- **WHEN** `?version=` es el id de una versión de otra oferta, o no existe
- **THEN** el MID responde `404` con "Versión de la oferta no encontrada"

#### Scenario: Cálculo de totales

- **WHEN** un ítem tiene `ValorUnitario=1000`, `Iva=0.19` y el ítem de la solicitud tiene `Cantidad=3`
- **THEN** el ítem devuelve `Subtotal=3000`, `ValorIva=570` y `Total=3570`
- **AND** `Data.Totales` es la suma de los ítems con `Cotizado=true`

#### Scenario: Ítem sin valor unitario

- **WHEN** un ítem de la versión tiene `ValorUnitario` nulo
- **THEN** el ítem devuelve `Cotizado=false` con subtotal, IVA y total en `0`, y no suma en `Totales`

#### Scenario: Documentos de la oferta

- **WHEN** la oferta tiene documentos activos en `documento_cotizacion`
- **THEN** `Data.Documentos` incluye para cada uno la descripción y la obligatoriedad del documento requerido, y el `Enlace` y el `TipoDocumentoId` del documento

### Requirement: Control de acceso a la oferta

El sistema SHALL validar, en este orden: la sesión, la existencia de la solicitud, el rol y RN-29. Solo después SHALL leer la invitación y la oferta. El acceso SHALL depender solo del rol: no se valida la dependencia del usuario. Los escenarios de sesión y rol aplican también al listado.

#### Scenario: Sin sesión

- **WHEN** la petición no trae `Authorization` o el autenticador lo rechaza
- **THEN** el MID responde `401` sin consultar el CRUD de cotizaciones

#### Scenario: Rol no autorizado

- **WHEN** el usuario no tiene un rol de los grupos SOLICITANTE u ORDENADOR
- **THEN** el MID responde `403` y no consulta la invitación ni la oferta

#### Scenario: Antes del cierre (RN-29)

- **WHEN** la solicitud está en `BORRADOR_COT`, o en `ENVIADA_PROV_COT`, `ENVIADA_PROV_MOD_COT`, `MODIFICANDO_SOL_COT`, `EN_REVISION_ORD_COT` o `MODIF_RECHAZADA_COT` con `fecha_cierre` de hoy o futura, o sin fecha de cierre
- **THEN** el MID responde `403` con "La oferta no está disponible antes del cierre de la solicitud" y no consulta la oferta

#### Scenario: Recepción abierta con cierre vencido

- **WHEN** la solicitud está en `ENVIADA_PROV_COT`, `ENVIADA_PROV_MOD_COT`, `MODIFICANDO_SOL_COT`, `EN_REVISION_ORD_COT` o `MODIF_RECHAZADA_COT` y su `fecha_cierre` es anterior a hoy (America/Bogota)
- **THEN** el MID continúa con la consulta de la oferta

#### Scenario: Recepción cerrada

- **WHEN** la solicitud está en `EN_EVALUACION_COT`, `APROBACION_ORD_COT`, `ADJUDICADA_COT`, `OBS_ADJUDICACION_COT`, `ADJUDICADA_CONF_COT` o `DESIERTA_COT`, sin importar su `fecha_cierre`
- **THEN** el MID continúa con la consulta de la oferta

#### Scenario: Solicitud cancelada

- **WHEN** la solicitud está en `CANCELADA_COT`
- **THEN** el MID responde `403`

### Requirement: Respuestas ante datos inexistentes

El sistema SHALL responder `404`, con un mensaje distinto para cada caso, cuando falte la solicitud, la invitación o la oferta.

#### Scenario: Solicitud inexistente o inactiva

- **WHEN** la solicitud no existe, su raíz está inactiva o no tiene versión vigente
- **THEN** el MID responde `404` con "Solicitud no encontrada"

#### Scenario: Proveedor no invitado

- **WHEN** no hay una invitación activa del proveedor en la solicitud, aunque el proveedor tenga ofertas en otras solicitudes
- **THEN** el MID responde `404` con "El proveedor no está invitado a la solicitud"

#### Scenario: Invitado sin oferta

- **WHEN** el proveedor está invitado pero no tiene `mst_cotizacion` activa, o la oferta no tiene versiones activas
- **THEN** el MID responde `404` con "El proveedor no ha enviado oferta"

#### Scenario: Identificadores inválidos

- **WHEN** `idSolicitud`, `idProveedor` o `version` no son enteros positivos
- **THEN** el MID responde `400` sin consultar ningún servicio

### Requirement: Fallos de los CRUD

#### Scenario: CRUD caído o respuesta inválida

- **WHEN** una lectura al CRUD falla por conexión, responde `5xx` o devuelve un cuerpo que no se puede decodificar
- **THEN** el MID responde `502` con el mensaje público del servicio y registra el detalle en el log

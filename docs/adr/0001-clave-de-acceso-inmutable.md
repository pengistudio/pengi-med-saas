# La clave de acceso de un comprobante es inmutable y no se reenvía mientras el SRI lo procesa

Cada comprobante electrónico recibe su clave de acceso una sola vez, en el primer intento de procesamiento, y todos los reintentos la reutilizan. Antes de la recepción el XML se puede regenerar y volver a firmar (P12 renovado, datos del tenant corregidos). Si se envió pero el SRI no respondió (timeout, caída), puede haberlo recibido: los reintentos preguntan primero por su autorización y, si el SRI no dice que lo tiene, reenvían exactamente el mismo XML firmado, no antes de 5 minutos del envío anterior (`ResendAfter`), hasta que responda; solo si lo devuelve se regenera con los datos corregidos. Una vez recibido, mientras el SRI lo procesa o se espera su autorización, no se vuelve a firmar ni a enviar: solo se consulta la autorización. Si el SRI lo declara No autorizado (NAT), se corrige la causa y se reenvía con la misma clave y el mismo secuencial, y solo cuando un usuario lo reintenta.

Esto sigue la ficha técnica del SRI (esquema offline). La decisión se tomó con la v2.26 (05/03/2024) y se revisó contra la **v2.34** (27/07/2026), la vigente: entre ambas no cambió la estructura base de factura, nota de crédito y nota de débito ni las reglas aquí citadas (los cambios son retenciones, ISD, RIDE, servicios web de consulta, anexos sectoriales y el Anexo 26), así que la decisión se mantiene. §5.10, §8.18 y la nota del error 70 se revisaron en la v2.34; §5.12 conserva la numeración de la v2.26 y no se volvió a verificar. Ver `docs/research/2026-12-15-facturacion-electronica-sri.md`.

- §5.10 y la nota 1 de la tabla de errores: un comprobante rechazado se reenvía con la misma clave de acceso y secuencial, sin generar nuevos.
- §5.12: un comprobante NAT debe corregirse y enviarse nuevamente.
- Nota 2 (error 70, "clave de acceso en procesamiento"): no se reenvía ni se genera otra clave mientras no haya una respuesta, por un máximo de 24 horas.
- §8.18: controlar que no haya duplicidad de secuencias ni de claves de acceso, y evitar reenvíos innecesarios.

La clave incluye un código numérico aleatorio. Si se regenerara en cada intento, un reenvío registraría el mismo secuencial con una segunda clave. Las respuestas "clave de acceso registrada" (ID 43) y "secuencial registrado" (ID 45) se tratan como recepción exitosa, y también "clave de acceso en procesamiento" (ID 70): el documento queda recibido y solo se consulta su autorización. Así los reintentos automáticos son idempotentes.

La clave también lleva el ambiente en que se generó (dígito 24). Con el ambiente por tenant (ADR 0006), cada documento guarda su ambiente y la recepción, la autorización y el RIDE usan el del documento, nunca el del tenant en ese momento.

## Considered Options

- **Regenerar la clave en cada intento**: era el comportamiento anterior. Descartado porque duplica claves para un mismo secuencial (§8.18).
- **Congelar también el XML firmado desde la primera firma**: descartado porque un comprobante que falló por un P12 vencido o por datos del emisor incorrectos nunca podría corregirse, y §5.10 exige corregir y reenviar.
- **Tratar el NAT como terminal y emitir un comprobante nuevo**: descartado porque contradice §5.10 y §5.12.

## Consequences

Confirmado contra la ficha v2.34 y cubierto por tests (con un SRI falso, `billing/handlers/sri_happy_path_test.go` y `sri-document/`):

- Clave y secuencial se fijan en el primer intento y no cambian en los reintentos, tampoco al reenviar un NAT corregido.
- Un envío sin respuesta se reintenta con el mismo XML. Si se regenerara y el SRI ya tuviera el primero, respondería 43 y Pengi mostraría, imprimiría y enviaría un comprador que el SRI no tiene. A cambio, corregir el cliente mientras el SRI no responde no cambia esa factura si el SRI termina autorizándola.
- El inicio de cada envío se guarda antes de enviar (`submitted_at`), así que la espera vale también para el reintento del usuario, `Sweep` y un reinicio de la API. Si la conexión no llegó a abrirse, el SRI no pudo recibirlo y se reintenta sin esperar.
- Que la consulta no devuelva ninguna autorización no prueba que el SRI no lo tenga: puede estar procesándolo. No se encontró documentación oficial que distinga los dos casos; por eso se espera. Un SRI que tarde más de 5 minutos en responder todavía puede recibir un reenvío solapado, con la misma clave y el mismo XML.
- 43, 45 y 70 en la recepción cuentan como recibido; un documento recibido no se vuelve a firmar ni a enviar.
- Si el SRI no responde la autorización en 24 h (nota 2), el documento sigue recibido, se avisa al usuario y se sigue consultando como máximo una vez por hora (`AuthorizationOverdueAfter`); nunca se reenvía ni se genera otra clave.
- Dos tareas pueden tratar el mismo documento a la vez (entregas repetidas, dos instancias): se reclama antes de leerlo, la clave solo se escribe si no hay una, los cambios de estado que podrían llegar tarde exigen el estado del que parten y un intento que pasó la mitad de `StuckThreshold` ya no envía (`concurrency_test.go`).
- No hay claves ni secuenciales duplicados: índices únicos en base de datos y un contador por ambiente (§8.18).

Pendiente de comprobar en `celcer` (ambiente de pruebas del SRI, Fase 8 del plan `docs/superpowers/plans/2026-12-15-facturacion-sri-hardening.md`): qué responde la recepción al reenviar una clave que quedó NAT. La ficha no lo dice. Si respondiera 43 o 45, el reenvío se trataría como "ya recibido" y solo se volvería a consultar la autorización, que seguiría en NAT: habría que emitir el comprobante corregido con otro secuencial y este ADR cambiaría.

# Facturación electrónica SRI: investigación y brecha contra Pengi (2026-12-15)

Objetivo: comprobar que el módulo de facturación electrónica funciona al 100% (emitir factura, nota de crédito y nota de débito sin fricción) y ver qué se puede simplificar. Solo lectura: no se cambió código, no se envió nada a los servicios del SRI, no se hizo commit.

Anexos (detalle con `path:line`): [auditoría backend](2026-12-15-facturacion-sri-anexo-backend.md), [auditoría de uso y simplificación](2026-12-15-facturacion-sri-anexo-ux.md). Base previa: `docs/flows/05-facturacion-caja-reportes.md` (hallazgos H1–H20), ADR 0001 y 0005.

## 1. Cómo se obtuvo cada dato

| Tipo | Qué es |
|---|---|
| **Primaria, leída** | Ficha técnica offline **v2.34** (SRI, 27/07/2026, 142 págs.), Reglamento de Comprobantes de Venta (29/12/2023), Resolución NAC-DGERCGC25-00000017 (29/07/2025), XSD oficiales de factura (v1.0.0 a 2.1.0), nota de crédito (v1.0.0, 1.1.0) y nota de débito (v1.0.0), todos de sri.gob.ec. Texto extraído en local con `pypdf`. |
| **Mecánica** | XML reales generados por el código (fixtures de `generate_test.go`) validados con `xmllint --schema` contra los XSD oficiales. Es la prueba más fuerte de este informe. Limitación: el esquema `xmldsig` se sustituyó por un stub (no afecta la estructura de los comprobantes) y los XML estaban sin firmar. |
| **Secundaria / sin confirmar** | Marcada «SIN CONFIRMAR» donde aparece. Los PDF de las resoluciones NAC-DGERCGC24-00000035 (plazo de envío), -14 completa (anulación) y NAC-DGERCGC26-00000027 (Anexo 26) **no se leyeron**. El SRI bloquea la lectura directa de varios PDF; algunos se bajaron con cabecera de navegador. |

El tercer investigador (retenciones, liquidación de compra, herramienta gratuita del SRI) se quedó sin turnos sin entregar informe; esos puntos están en «Pendientes».

## 2. Hechos confirmados del SRI (fuente primaria)

- **Ficha vigente: v2.34.** El repo (ADR 0001) cita v2.26 (05/03/2024). Entre ambas no cambió la estructura base de factura/NC/ND; los cambios son retenciones, ISD, RIDE (2.27), servicios web de consulta (2.31), anexos sectoriales (construcción, transporte, grandes contribuyentes) y **Anexo 26 (nuevo, 2.34)**.
- **IVA:** `codigo`=2. `codigoPorcentaje`: 0%→0, 12%→2, 14%→3, **15%→4**, 5%→5, no objeto→6, exento→7, diferenciado→8, 13%→10. El front ya los tiene bien (`web/src/lib/constants.ts:44-54`).
- **Identificación del comprador:** 04 RUC, 05 cédula, 06 pasaporte, 07 consumidor final (`9999999999999`), 08 exterior. En NC y ND no se puede usar 07: hay que identificar al receptor.
- **Consumidor final:** hasta 50 USD (Reglamento art. 19 y ficha 9.10). Sobre 50 USD, datos del adquirente obligatorios.
- **Formas de pago (tabla 24):** 01, 15, 16, 17, 18, 19, 20, 21.
- **Servicios web:** `celcer.sri.gob.ec` (pruebas) y `cel.sri.gob.ec` (producción), `RecepcionComprobantesOffline` y `AutorizacionComprobantesOffline`.
- **Errores relevantes:** 35 (no cumple XSD), 39 (firma), 43 (clave registrada), 45 (secuencial registrado), 52 (diferencias de cálculo), 56 (establecimiento cerrado), 63 (RUC clausurado), 65 (fecha de emisión extemporánea), 70 (en procesamiento, máx. 24 h sin reenviar).
- **Reenvío:** un comprobante rechazado se reenvía con la misma clave y secuencial (5.10). Consistente con ADR 0001.
- **RIDE:** el código de barras es opcional y la fecha/hora de autorización no es obligatoria en el RIDE del emisor (la clave de acceso es el número de autorización).
- **XML:** `&` debe ir como `&amp;`; factura 1.1.0 admite 6 decimales en cantidad y precio unitario; `infoAdicional` admite 15 campos de 300 caracteres.
- **Anulación (Res. -14 reformada por -17):** plazo del art. 3 baja de «el día 10» a «el día 7»; aplica a comprobantes emitidos desde 01/08/2025. Las NC solo se emiten en los casos del Reglamento (art. 15: anular operaciones, devoluciones, descuentos). El SRI puede anular de oficio comprobantes «consumidor final» en control.
- **Anexo 26 (v2.34, Res. NAC-DGERCGC26-00000027):** los emisores que usan un sistema de facturación de terceros deben incluir en `infoAdicional` un `campoAdicional nombre="RUC Proveedor"` con el RUC del proveedor del software. Obligatorio a los 60 días calendario de publicada la resolución en el Registro Oficial (**fecha de publicación sin confirmar**; la ficha es de 27/07/2026, así que el plazo probablemente ya venció o vence pronto).

## 3. Tabla de brecha (requisito → estado en Pengi)

Severidad: **crítica** = el SRI devuelve el comprobante o no se puede emitir; **alta** = falla en casos comunes; **media** = riesgo o fricción; **baja** = limpieza. «XSD» = confirmado con `xmllint` contra el XSD oficial. Rutas completas en los anexos.

### 3.1 Estructura del XML y validez ante el SRI

| # | Requisito | Fuente | Estado | Dónde | Sev |
|---|---|---|---|---|---|
| G1 | Nota de crédito válida contra XSD v1.1.0. Lista **completa** (se corrigió en una copia y se revalidó hasta pasar): (1) `obligadoContabilidad` va después de `identificacionComprador`; (2) `totalImpuesto` no admite `descuentoAdicional`; (3) tampoco `tarifa`; (4) `detalle` usa `codigoInterno`, no `codigoPrincipal`; (5) y `codigoAdicional`, no `codigoAuxiliar` | XSD NC | **wrong, confirmado**: 5 violaciones → toda NC sería devuelta con error 35 | `sri/credit-note.go:18-33`, `sri/additional-details.go:25-26`, `generate-credit-note.go` | **crítica** |
| G2 | Nota de débito válida contra XSD v1.0.0. Lista **completa** (corregida y revalidada hasta pasar): (1) `obligadoContabilidad` fuera de orden; (2) `<moneda>` no existe en el esquema. Con esos dos cambios valida | XSD ND | **wrong, confirmado** → toda ND devuelta con error 35 | `sri/debit-note.go:18-41`, `generate-debit-note.go:93-108` | **crítica** |
| G3 | `nombreComercial` y `unidadTiempo` vacíos violan `minLength 1`; deben omitirse | XSD factura | **wrong, confirmado**: tenant sin nombre comercial = error 35 en todo comprobante | `sri/tax-info.go:11`, `sri/invoice-info.go:95` | **alta** |
| G4 | Leyendas de régimen. Ficha v2.34 (Anexos 21 y 22): `agenteRetencion` = número de resolución, solo dígitos, máx. 8; `contribuyenteRimpe` = exactamente `CONTRIBUYENTE RÉGIMEN RIMPE` o `CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE`. Hoy son texto libre en Ajustes y `regimenMicroempresas` se llena con `"SI"` (la ficha no define contenido para ese campo y **no existe en ninguno de los XSD publicados**). Nota: el XSD publicado (feb. 2022) solo admite la primera leyenda RIMPE y la ficha admite las dos; el SRI valida con un esquema más nuevo que el publicado, así que esta discrepancia solo se resuelve probando en `celcer` | Ficha 2.34 + XSD | **wrong** para valores libres y para `regimenMicroempresas`; la lista de valores permitidos queda acotada, la aceptación de «Negocio Popular» sin confirmar | `tenants/handlers/tenant-handler.go:300-308` | **alta** |
| G5 | `infoAdicional` con «RUC Proveedor» (Anexo 26) | Ficha v2.34 | **gap**: ni el código ni las plantillas lo incluyen (0 resultados en `apps/`) | `sri/services/buyer-additional-info.go`, RIDE | **alta** (plazo regulatorio) |
| G6 | Cálculos sin diferencias (error 52): `precioUnitario` truncado a 2 decimales pero totales con precio sin redondear; `importeTotal` sin redondear | Ficha / error 52 | **gap** (inferido por lectura; sin XML que lo reproduzca aún) | `generate-invoice.go:128-159,213-273` | **alta** |
| G7 | Catálogo: `codigo` de impuesto vacío genera `<codigo></codigo>`; sin validar coherencia código/porcentaje; sin default | Ficha tablas 16/17 | **gap** | `catalog-item-handler.go:50-66` | **alta** |
| G8 | Factura sin `detalle` si un producto no se encuentra (no falla el build) | XSD | **wrong** | `generate-invoice.go:145-150` | media |
| G9 | `totalConImpuestos` en orden aleatorio (map) → XML distinto entre reintentos | n/a | **gap** | `generate-invoice.go:193-258` | media |
| G10 | `pagos`: `formaPago` sin validar contra tabla 24 | Tabla 24 | **gap** | `generate-invoice.go:172-179` | media |
| G11 | Textos sin trim ni tope de 300 (razón social, descripción, motivo) | XSD | **gap** | `generate-*.go`, `tenant-handler.go:295-299` | media |
| G12 | `fechaEmision` depende de `TZ`; a las 19:00 UTC cambia de día si falta | Ficha | **gap** (hoy mitigado por `.env`) | `generate-invoice.go:263`, `invoice-handler.go:60` | baja |

### 3.2 Reglas de negocio y datos

| # | Requisito | Estado | Dónde | Sev |
|---|---|---|---|---|
| R1 | Ambiente pruebas/producción **por tenant** (hoy global `SRI_ENV`); un tenant nuevo no puede probar mientras otros emiten en producción; cambiar `SRI_ENV` rompe claves/RIDE de documentos existentes | **gap** (A7/N3) | `sri/services/sri-env.go:11-17`, `lifecycle.go:158,180,206,287-288` | **alta** |
| R2 | Establecimiento y punto de emisión: se teclean en cada factura sin validar 3 dígitos; un error crea un contador nuevo desde 1 (→ error 45 → documento «recibido» para siempre) | **gap** (N2/N8) | `invoice-form.tsx:259-260,399-414`, `invoice-dto.go:15-16` | **alta** |
| R3 | Secuenciales: sin índice único en el contador ni en los documentos; carrera al crear el primer contador | **gap** | `models/invoice.go:114-170` | media |
| R4 | Límite de consumidor final (50 USD) no se re-verifica tras `refreshBuyerSnapshot` → error del SRI | **gap** | `kinds.go:249-267` | media |
| R5 | Documento del paciente sin validar (cédula inválida declarada como 05; con espacios pasa a pasaporte); RUC del emisor sin validar | **gap** | `buyer-identification.go`, `tenant-handler.go:295` | media |
| R6 | **H1** reverificado en alcance del informe previo: se puede eliminar una factura autorizada. Lo correcto ante el SRI es anulación (plazo día 7) o NC, no borrado | **wrong** (heredado de H1) | `invoice-handler.go:226-244` | **alta** |
| R7 | NC/ND sin validar contra la factura (tope, productos, tasa del cliente en ND) | **gap** (H8) | `credit-note-handler.go:66-115`, `debit-note-handler.go:65-79` | media |
| R8 | Servicios médicos: IVA 0% (LRTI art. 56 n.º 2, según texto reproducido en gob.ec y prensa; los procedimientos puramente estéticos tributan). El catálogo nuevo nace en 15% con ICE preseleccionado | **gap** de default (N7) | `catalog-item-form.tsx:114-118` | media |

### 3.3 Envío al SRI, errores y firma

| # | Requisito | Estado | Dónde | Sev |
|---|---|---|---|---|
| E1 | Errores del SRI sin acción: `error_code` genérico, texto crudo; no hay mapa de 35/39/52/56/65/69/70; si el SRI manda varios `mensaje` se lee mal (`SIN_IDENTIFICADOR`) | **gap** (A10/N19) | `gateway_http.go:44-58`, `errors.go:22-41`, lib del signer | media |
| E2 | Firma: la clave privada es `keyBags[0]` y el certificado se elige por «más extensiones»; con P12 de varias claves → error 39 | **gap** (inferido) | `sri-xml-signer/.../certificate.ts:172-196` | media |
| E3 | Errores del signer pierden el motivo (todo es `internal`); contraseña mala y P12 corrupto no se distinguen | **gap** | `error.middleware.ts:9-22`, `sri-client.go:108-116` | media |
| E4 | **H5/H6/H7** (documento `pending` sin mensaje; `connection_error` que agota reintentos; `validated` sin tope de 24 h) | **gap** (heredado, sin cambios) | `queue.go:53-65`, `sweep.go` | media |
| E5 | Sin pruebas de extremo a extremo del camino feliz crear→enviar→autorizado→RIDE→correo→NC; `e2e/invoices.spec.ts:81` afirma `|| true` | **gap** | `apps/web/e2e/` | alta (para «funciona al 100%») |

### 3.4 RIDE

El RIDE de factura usa una implementación antigua distinta de la de notas: le faltan «EMISIÓN: NORMAL» y las leyendas RIMPE/agente de retención, e imprime la forma de pago como código crudo («01»). Los RIDE se regeneran con el ambiente actual, no el del documento (R1). Ver anexo backend §6. Severidad media.

### 3.5 Lo que está bien (verificado)

- Los XML que se validaron son los mismos bytes que llegan al SRI: la API Go envía el XML de `encoding/xml` al firmador (`lifecycle.go:169`) y este lo firma tal cual (`signer.handler.ts:58-73`, `xmlBuf` → firma → XML firmado), sin reconstruirlo desde JSON. La firma solo agrega `ds:Signature`.
- Factura 1.1.0 **valida contra el XSD oficial** (v1.1.0 y v2.1.0) en el caso base.
- Clave de acceso de 49 dígitos y dígito verificador módulo 11 correctos; la fecha de la clave coincide con `fechaEmision`.
- XAdES-BES propio (RSA-SHA1, exc-c14n, 3 referencias, `IssuerSerial`): conforme a lo que pide la ficha.
- Ciclo de vida asíncrono, idempotencia con 43/45 y reintentos: coherente con la ficha 5.10 y ADR 0001. Códigos de IVA y escape XML correctos.
- Cobertura de tests Go sólida en `sri-document/` y handlers.

## 4. Fricción para emitir (resumen; detalle en el anexo UX)

Causa principal de «no se puede emitir fácilmente»: **crear y enviar son dos pasos separados y el segundo exige otro permiso**.

1. La recepcionista crea borradores que nunca puede enviar: el envío exige `MANAGE_SRI_SETTINGS` (el mismo permiso que cambia la firma P12) pero la UI muestra el botón con `CREATE_BILLING` (H2). Recibe 403.
2. Guardar una factura no la envía; el borrador no tiene acción por fila ni filtro (H3). Igual en NC/ND.
3. Sin chequeo de «listo para emitir» (firma, RUC, dirección, vencimiento): los fallos aparecen después de enviar.
4. Establecimiento/punto de emisión se escriben a mano en cada factura (R2) en vez de salir de la configuración del emisor.
5. No hay forma de facturar desde la cita o la consulta; «Nuevo paciente» saca al usuario del formulario y lo pierde.
6. NC: al elegir la factura no se cargan sus ítems; solo se ofrecen las 100 facturas más recientes (H4); no hay acción «nota de crédito» en la fila de la factura.
7. Las listas de NC/ND no se refrescan solas (H9); no hay página de detalle por comprobante.
8. Validaciones de cédula/RUC en el navegador no coinciden con el servidor (cliente: solo no vacío; paciente: 10 caracteres sin dígito verificador y bloquea pasaportes). El validador del portal es correcto y debería vivir en `@pengi/shared`.

## 5. Candidatos de simplificación (respaldados)

| # | Propuesta | Evidencia | Esfuerzo / riesgo |
|---|---|---|---|
| S1 | «Guardar y enviar» en un paso; separar el permiso de enviar del permiso de configurar la firma (p. ej. `SEND_SRI_DOCUMENT`) | H2, H3; requiere migración de permisos y baseline | M / medio |
| S2 | Establecimiento y punto de emisión desde la configuración del emisor (con selector si hay varios) | R2 | M / bajo |
| S3 | Una sola lista/columnas/servicio para NC y ND (los dos archivos de lista son idénticos salvo nombres) y hook de lista compartido (filtros, estilos, polling) | UX C1, C2, C6, C7 | S–M / bajo |
| S4 | Unificar la generación de XML: `taxInfo`, `groupTaxes`, `detail` y `nextSequential` una sola vez en vez de tres (y hacerlo **junto con** corregir G1/G2) | Backend §8 | M / medio |
| S5 | Unificar el RIDE de factura con el de notas (resuelve §3.4) | Backend §6 | M / bajo |
| S6 | Borrar código muerto: `retention.go`, `remission-guide.go`, `reimbursement.go`, `other-third-party-values.go`, `InvoiceInput`, `NegotiableType`, `FiscalMachine`, `AdditionalDetail(s)`, `Compensations`, `ParseDateFromDDMMYYYY`, `SignXMLMultipart`, ruta `/generate` del signer (H14), `billing-store.ts`, `DownloadRideButton` duplicado | Backend §8, UX C3/C4 | S / bajo |
| S7 | Quitar `codigoAuxiliar` aleatorio (cambia el XML en cada reintento y no aporta) | Backend §1 | S / bajo |
| S8 | Una validación de identificación compartida (`@pengi/shared`) en vez de tres copias | UX §B | S / bajo |
| S9 | Un solo contador por ambiente con función única y restricción única en base de datos | R1, R3 | M / medio |
| — | **No recomendado ahora:** lista única de comprobantes mezclando los tres tipos (L, poco beneficio); retenciones/guía de remisión/liquidación (el consultorio normalmente *recibe* retenciones, no las emite; ver Pendientes) | — | — |

## 6. Plan de arreglos priorizado (propuesto, nada ejecutado)

**P0. Que lo emitido sea aceptado por el SRI** (todo ello probado con XSD oficial en CI):
1. Corregir NC y ND (G1, G2) y añadir **prueba de contrato**: XML generado validado con `xmllint --schema` contra los XSD oficiales versionados en el repo (hoy ningún test los usa; por eso nadie vio el error). Recomendado hacerlo primero porque protege lo demás.
2. `omitempty` en `nombreComercial`, `unidadTiempo` y similares (G3); trim/tope de 300 (G11).
3. Redondeo consistente en centavos (G6) y coherencia/default de impuestos en el catálogo, con servicios médicos en IVA 0% (G7, R8).
4. Anexo 26: «RUC Proveedor» en el XML y el RIDE (G5). Antes: confirmar vigencia y si Pengi debe registrarse como proveedor (ver Pendientes); el RUC que iría es el de la empresa dueña de Pengi.
5. Leyendas de régimen con enumeraciones válidas (G4), verificando contra el XSD.
6. **Antes de mover nada a producción real:** probar factura, NC y ND en `celcer` (pruebas) con un tenant de ensayo. Requiere tu autorización: sería la primera vez que se envía al SRI desde este trabajo.

Fuentes secundarias consultadas por búsqueda web para el IVA 0% en salud (no sustituyen el texto de la ley): [Primicias, cirugías plásticas e IVA](https://primicias.ec/noticias/economia/cirugias-plasticas-medicos-iva-impuestos), [Expreso, casos en que la cirugía plástica paga IVA](https://www.expreso.ec/actualidad/economia/casos-cirugia-plastica-paga-iva-158336.html), [Primicias, veterinarios e IVA](https://primicias.ec/noticias/economia/veterinarios-iva-mascotas-evasion). Según esas notas, el SRI aplica 0% a los servicios de salud de personas (art. 56 n.º 2) y grava la cirugía y procedimientos estéticos salvo los consecuencia de enfermedad o accidente (art. 191 del Reglamento).

**P1. Que emitir sea fácil y no se rompa**
7. S1 + readiness checklist («Listo para emitir»: firma, RUC, dirección, establecimiento) y S2.
8. Ambiente por tenant (R1) con contadores separados; hasta entonces, no cambiar `SRI_ENV` con documentos vivos.
9. Mapa de errores SRI → acción para el usuario (E1) y errores del signer (E3).
10. Impedir borrar facturas autorizadas o cobradas (R6); ofrecer NC/anulación según plazo (H1).
11. Índices únicos de secuencial (R3), re-verificar límite de consumidor final (R4), validar documento del paciente y RUC del emisor (R5).

**P2. Calidad y simplificación**
12. Test del camino feliz con gateway falso en CI y arreglar `invoices.spec.ts` (E5).
13. S3–S8 (limpieza y unificación), después de P0 para no mover código sin red de seguridad.
14. Actualizar ADR 0001 a la ficha v2.34; corregir comentarios de modelos obsoletos.

## 7. Pendientes y no confirmado

- Plazo máximo de envío tras la emisión (error 65): la ficha no lo fija; lo fija la Res. NAC-DGERCGC24-00000035 (no leída). El SRI amplió temporalmente a 4 días hábiles en 2024 por emergencia eléctrica. Relevante para H18 (`IssueDate` se fija al crear el borrador).
- Anexo 26: además de la fecha de publicación y vigencia de la Res. NAC-DGERCGC26-00000027, la ficha lo liga a los proveedores «detallados en la resolución 2718» (nota al pie 18). Hay que averiguar si Pengi debe estar listado o registrado ante el SRI como proveedor de sistemas, no solo añadir el campo. G5 es más que «un campo más».
- Texto completo del art. 3 de la Res. -14 (plazo «día 7» de qué período) y la supuesta prohibición de NC a consumidor final desde 01/01/2026 (solo fuentes secundarias).
- Base legal literal del IVA 0% en salud (LRTI art. 56 n.º 2 y art. 191 del Reglamento para estética): solo extractos de gob.ec y prensa; confirmar en el texto consolidado.
- Qué comprobantes adicionales necesita un consultorio (retención, liquidación de compra, reembolso), cuándo es agente de retención, y la herramienta gratuita del SRI (según fuente secundaria, el facturador gratuito off-line llega hasta 31/12/2026 y lo reemplaza uno en línea): sin investigar por falta de turnos del investigador.
- Si hay NC/ND autorizadas en producción hoy (el auditor no encontró ninguna en `storage/`; con G1/G2 serían imposibles). Se puede comprobar por lectura de la base de producción si lo autorizas.
- Comportamiento del SRI al reenviar una clave NAT (ya anotado en ADR 0001) y si responde 43/45: solo se resuelve en `celcer`.

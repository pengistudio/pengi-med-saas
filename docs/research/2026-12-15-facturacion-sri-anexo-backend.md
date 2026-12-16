# Anexo: auditoría backend de facturación SRI (2026-12-15)

> Anexo de [2026-12-15-facturacion-electronica-sri.md](2026-12-15-facturacion-electronica-sri.md). Informe del auditor tal cual. Lo marcado «inferido» y luego confirmado con `xmllint` contra los XSD oficiales (A1 orden, `codigoInterno`, `descuentoAdicional`/`tarifa` de NC, `moneda` de ND, A3) está resuelto en el informe principal. Las rutas `/private/tmp/...` son temporales.

# Auditoría backend facturación electrónica SRI (solo lectura), 2026-12-15

Alcance: `apps/api/features/billing` (sri/, sri/services, sri-document, handlers, models, templates), `apps/api/core/utils/sri-client.go`, `apps/sri-xml-signer`, `apps/api/features/tenants` (datos SRI). No se editó nada del repo (git status idéntico al inicial). No hubo tráfico al SRI. Base: `docs/flows/05-facturacion-caja-reportes.md` (Hallazgos 1-20, no se repiten salvo que se toquen), ADR 0001/0005, CONTEXT.md.

Convención: **ok / gap / wrong**, severidad crítica/alta/media/baja. *(inferido)* = deducido de memoria de la ficha técnica/XSD del SRI sin tener el XSD en el repo; confirmar contra el XSD oficial o en celcer (pruebas). Rutas relativas a `apps/api/features/billing/` salvo indicación.

XML de ejemplo (sin firmar) generados: `/private/tmp/claude-501/s/455539197114/scratchpad/xml/{factura,nota-credito,nota-debito,factura-mixta-iva0-iva15}.xml` (ver §9).

---

## Resumen: hallazgos más graves

| # | Estado | Sev | Hallazgo | Ubicación |
|---|---|---|---|---|
| A1 | wrong *(inferido)* | crítica | **Nota de crédito no cumple el XSD notaCredito v1.1.0**: reutiliza las structs de factura. (a) `detalle` lleva `codigoPrincipal`/`codigoAuxiliar`; el XSD de NC usa `codigoInterno`/`codigoAdicional`. (b) `totalConImpuestos/totalImpuesto` lleva `descuentoAdicional` y `tarifa`, que el XSD de NC no tiene (solo codigo, codigoPorcentaje, baseImponible, valor, valorDevolucionIva). (c) `contribuyenteEspecial`/`obligadoContabilidad` van antes de los datos del comprador; en NC van después de `identificacionComprador`. Cualquiera de los tres = error 35 "ARCHIVO NO CUMPLE ESTRUCTURA XML": **toda NC sería DEVUELTA**. No hay NC autorizadas en `storage/` ni XSD en el repo para confirmarlo. | `sri/credit-note.go:18-42`; `sri/services/generate-credit-note.go:62-73,98-105,150-168`; `sri/additional-details.go:24-36`; muestra `xml/nota-credito.xml` |
| A2 | wrong *(inferido)* | alta | **Nota de débito**: emite `<moneda>`, que el XSD notaDebito v1.0.0 no define, y el mismo orden incorrecto de `contribuyenteEspecial`/`obligadoContabilidad`. Probable error 35 en toda ND. | `sri/debit-note.go:18-41`; `generate-debit-note.go:93-108`; `xml/nota-debito.xml` |
| A3 | wrong | alta | `nombreComercial` se emite vacío (`<nombreComercial></nombreComercial>`) si el tenant no tiene nombre comercial. El backend lo exige al guardar (`binding:"required"`), pero no se valida el trim y los tenants antiguos pueden tenerlo vacío; el XSD exige minLength 1 si el nodo está presente *(inferido)*. Debe ser `omitempty`. | `sri/tax-info.go:11`; demostrado en `xml/factura-mixta-iva0-iva15.xml` |
| A4 | wrong | alta | Leyendas de régimen en `infoTributaria` con valores no válidos: `regimenMicroempresas` se llena con `"SI"` (el XSD espera el texto "CONTRIBUYENTE RÉGIMEN MICROEMPRESAS" y el régimen está derogado desde 2022 *(inferido)*); `contribuyenteRimpe` es texto libre (el XSD tiene una enumeración fija: "CONTRIBUYENTE RÉGIMEN RIMPE" / "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE" *(inferido)*); `agenteRetencion` es texto libre (el XSD espera un número de resolución). Un tenant que marque la casilla o escriba la leyenda a mano produce error 35 en todo comprobante. | `features/tenants/handlers/tenant-handler.go:300-308`; `features/tenants/dto/sri-info-dto.go:10-13`; `web/src/sections/forms/billing/sri-info-form.tsx:15-17,135` |
| A5 | gap | alta | Riesgo de "ERROR EN DIFERENCIAS" (ID 52): `precioUnitario` se trunca a 2 decimales (`%.2f`), pero `precioTotalSinImpuesto`/subtotal se calculan con el precio sin redondear (p. ej. 3 × 33.333 = 100.00 vs 3 × 33.33 = 99.99). `importeTotal` es el float sin redondear de la suma, mientras los `valor` de `totalImpuesto` se redondean por grupo (con un round-trip `Sscanf`/`%.2f`), así que la suma puede descuadrar en 0.01. El descuento del DTO no se redondea. Factura v1.1.0 admite 6 decimales en cantidad y precioUnitario. | `sri/services/generate-invoice.go:128-130,156-159,213-222,272-273`; `handlers/invoice-handler.go:70-81` |
| A6 | gap | alta | El catálogo acepta `tax`, `tax_code` y `tax_percentage_code` sin coherencia ni defaults: un ítem con `TaxCode` vacío genera `<codigo></codigo>` en el detalle (error 35) y no entra a `totalConImpuestos`; nada impide código 4 con tarifa 0.12. El backend confía en la tarifa que calcula el front. | `handlers/catalog-item-handler.go:50-66`; `models/catalog-item.go:14-16`; `generate-invoice.go:124-131,198` |
| A7 | gap | media | `SRI_ENV` es global y se captura una vez al iniciar el Lifecycle; la clave persiste el ambiente del primer intento. Si se cambia `SRI_ENV`, un documento con clave de ambiente 1 sale con `<ambiente>2</ambiente>` y va al endpoint de producción (clave incoherente). Los RIDE que se re-renderizan al descargar usan el env actual, no el del documento: una factura de pruebas se imprime "PRODUCCIÓN" tras el cambio. No es posible un tenant en pruebas mientras otros están en producción (ver §4). | `sri/services/sri-env.go:11-17`; `sri-document/adapters.go:27`; `lifecycle.go:158,180,206,287-288`; `kinds.go:169,236,358,374,390`; `handlers/invoice-handler.go:325` |
| A8 | gap | media | Signer: la clave privada es `keyBags[0]` y el certificado se elige con la heurística "el que tiene más extensiones", sin emparejarlos por `localKeyId` ni por módulo. Con un P12 de varias claves (algunos de BCE/Security Data) se firmaría con una clave que no corresponde al certificado embebido → error 39 "FIRMA INVÁLIDA" *(inferido)*. | `apps/sri-xml-signer/src/services/xades-signer/certificate.ts:172-196` |
| A9 | gap | media | Contador de secuenciales: no hay índice único en `invoice_counters` (tenant, tipo, estab, ptoEmi) ni en los documentos (tenant, codDoc, estab, ptoEmi, secuencial). Si dos transacciones concurrentes crean el contador por primera vez, `FOR UPDATE` no bloquea una fila inexistente: ambas insertan → dos contadores → secuenciales duplicados. Además el secuencial se asigna al crear el borrador, así que un borrador borrado deja un hueco. | `models/invoice.go:114-170`; `models/credit-note.go:58-89`; `models/debit-note.go:48-79`; `handlers/invoice-handler.go:153-166` |
| A10 | gap | media | Los mensajes del SRI llegan al usuario sin traducir a acciones. `error_code` es genérico (`returned`/`not_authorized`) y `error_message` es el texto crudo "[SRI-ERROR] … (ID nn) - …". No hay un mapa por ID (35 estructura, 39 firma, 52 diferencias, 56 establecimiento clausurado, 65 fecha extemporánea). Si el SRI devuelve varios `mensaje` (array), la librería lee `mensaje.identificador` sobre el array y produce "SIN_IDENTIFICADOR / Mensaje no disponible"; un 43/45/70 dentro de un array no se reconoce. | `sri-document/gateway_http.go:44-58`; `errors.go:22-41`; lib `osodreamer-sri-xml-signer/dist/index.js:~2585-2600` (recepción), `~2540-2556` (autorización: solo `mensaje[0]`) |

---

## 1. Generación de XML (factura, NC, ND)

| Ítem | Estado | Sev | Detalle | Ubicación |
|---|---|---|---|---|
| `version` factura | ok | – | `factura version="1.1.0"`, `id="comprobante"`, xmlns ds/xsi. 1.1.0 admite 6 decimales; se usan 2 (ver A5). | `generate-invoice.go:301-308` |
| `version` NC | ok | – | `notaCredito version="1.1.0"`. | `generate-credit-note.go:189-198` |
| `version` ND | ok | – | `notaDebito version="1.0.0"`. | `generate-debit-note.go` (`GenerateDebitNote`) |
| Decimales | gap | alta | Todo con `%.2f`: cantidad, precioUnitario, descuento, base, valor. Ver A5. | `generate-invoice.go:128-159` |
| Orden infoTributaria | ok | – | ambiente, tipoEmision, razonSocial, nombreComercial, ruc, claveAcceso, codDoc, estab, ptoEmi, secuencial, dirMatriz y, al final, regimenMicroempresas/agenteRetencion/contribuyenteRimpe. El orden coincide con el XSD vigente salvo `regimenMicroempresas` (A4). | `sri/tax-info.go` |
| tipoEmision=1 | ok | – | Fijado en los handlers. | `invoice-handler.go:52`; `credit-note-handler.go:54`; `debit-note-handler.go:54` |
| razonSocial/ruc/dirMatriz | gap | media | Sin trim, sin límite de longitud (300) y sin validar el RUC (13 dígitos, termina en 001, verificador). Solo `binding:"required"`. Un RUC mal formado genera una clave de longitud ≠ 49 sin error explícito (falla al guardar en `size:49` o en el SRI). | `tenant-handler.go:295-299`; `generate-invoice.go:63-78` |
| nombreComercial | wrong | alta | Ver A3. | `sri/tax-info.go:11` |
| Leyendas de régimen | wrong | alta | Ver A4. | – |
| Orden infoFactura | ok | – | Coincide con el XSD de factura (fechaEmision … pagos). | `sri/invoice-info.go:3-49` |
| fechaEmision dd/mm/aaaa | ok | baja | `Format("02/01/2006")`. Depende de `TZ=America/Guayaquil` en el proceso (está en `.env.example:26` y `deploy/.env.prod.example:44`; `time/tzdata` embebido en `companies/models/subscription-term.go:6`). Si falta TZ, el proceso corre en UTC y desde las 19:00 la fecha es la del día siguiente. Recomendado: `In(America/Guayaquil)` explícito, como hacen caja y reportes. | `generate-invoice.go:263`; `invoice-handler.go:60` |
| dirEstablecimiento | ok | – | Es la dirección matriz del tenant, obligatoria (`requireAddress`). No hay dirección por establecimiento. | `kinds.go:297-309` |
| contribuyenteEspecial | gap | baja | Texto libre; el XSD exige 3-13 caracteres alfanuméricos *(inferido)*. | `tenant-handler.go:300` |
| obligadoContabilidad | ok | – | "SI"/"NO". | `generate-invoice.go:181-186` |
| Comprador (tipo/razón/id/dirección) | ok/gap | media | Tipo 04/05/06/07. `direccionComprador` = "S/N" si falta y se trunca a 300. `razonSocialComprador` del paciente sin trim ni truncado. Ver §5. | `buyer-identification.go`; `buyer-additional-info.go:65-70` |
| totalSinImpuestos/totalDescuento | ok | – | | `generate-invoice.go:272-277` |
| totalConImpuestos | gap | media | El orden de los `totalImpuesto` es aleatorio (sale de iterar un map); el XML no es determinista entre intentos. Acumulación mediante round-trip de strings. `descuentoAdicional` 0.00 (válido en factura). | `generate-invoice.go:193-258` |
| propina | gap | baja | No se emite. En factura 1.1.0 es minOccurs=0 *(inferido)*; muchas integraciones envían `<propina>0.00</propina>`. | `invoice-info.go:38` |
| importeTotal/moneda | gap | media | `importeTotal` sin redondear antes de formatear (A5). moneda "DOLAR" ok. | `generate-invoice.go:271-272` |
| pagos | gap | media | Un solo `pago` con `formaPago` del DTO, sin validar contra la tabla 24 (01, 15-21). `plazo` siempre "0"+ y `unidadTiempo` puede salir vacío (`<unidadTiempo></unidadTiempo>`, demostrado); mejor omitirlos si no hay plazo. | `generate-invoice.go:172-179`; `dto/invoice-dto.go:12-14`; `xml/factura-mixta…xml` |
| detalles | wrong | media | Si un producto no se encuentra, `reorderDetails` devuelve `Details{}` **sin error** → factura sin `detalle` (error 35) en vez de fallar el build. `codigoAuxiliar` es aleatorio en cada intento (`AUX-yymmdd-XXXX`): cambia el XML entre reintentos y no aporta. `descripcion` no se trunca a 300. | `generate-invoice.go:145-150`; `generate-credit-note.go:57-64` |
| infoAdicional | ok/gap | baja | XML: solo "Paciente" cuando el comprador es un tercero (≤300 caracteres, nil si vacío). RIDE: Email/Teléfono/Dirección/Paciente, tope de 15. El RIDE muestra campos que no están en el XML; no se envía el email del comprador en el XML (práctica habitual). | `buyer-additional-info.go:42-62` |
| NC: motivo, numDocModificado, fechaEmisionDocSustento, codDocModificado | ok | – | numDocModificado `estab-pto-secuencial` (001-001-000000042), codDoc 01 y fecha de la factura. `motivo` sin truncado a 300. | `generate-credit-note.go:147-168` |
| NC estructura | wrong | crítica | Ver A1. | – |
| ND motivos | ok | – | `motivos/motivo{razon, valor}`; impuestos agrupados en `infoNotaDebito/impuestos`. `razon` sin truncado. | `generate-debit-note.go` (`reorderDebitMotives`) |
| ND estructura | wrong | alta | Ver A2. ND no emite `pagos` (opcional *(inferido)*). | – |

## 2. Códigos de IVA

| Ítem | Estado | Sev | Detalle | Ubicación |
|---|---|---|---|---|
| Tabla de códigos | ok | – | El front ofrece 0, 2(12%), 3(14% histórico), 4(15%), 5(5%), 6 no objeto, 7 exento, 8 diferenciado, 10(13%). `codigo` de IVA = "2". 15% = 4, correcto. | `web/src/lib/constants.ts:44-54` |
| Decisión por ítem | gap | alta | Cada CatalogItem tiene `Tax` (fracción), `TaxCode` y `TaxPercentageCode`, que se congelan en la línea al facturar. **No hay default** (todo es opcional en el DTO) ni validación cruzada en el backend; la tarifa la calcula solo el front (`TaxAutoCalculator`). Ver A6. Para servicios médicos (IVA 0%, código 0) nada lo pre-selecciona. | `dto/catalog-item-dto.go:8-13`; `catalog-item-handler.go:50-66`; `web/.../catalog-item-form.tsx:56-80` |
| Comentarios erróneos | wrong | baja | `catalog-item.go:15` dice "0 = No objeto" (no objeto es codigoPorcentaje 6 con codigo 2); `invoice.go:105` dice "12 for 12%" pero es una fracción; los comentarios de `invoice-info.go:58-66` están desactualizados (no listan 4/5/10). El front trata `taxCode === "3"` como IVA, pero 3 es ICE. | `models/catalog-item.go:15`; `models/invoice.go:105`; `catalog-item-form.tsx:63` |
| ICE | wrong | baja | En el handler, `total` se calcula antes de sumar ICE a `taxTotal` (el `Total` de la línea excluye ICE). Irrelevante para clínicas. | `invoice-handler.go:79-85` |

## 3. Clave de acceso y secuencial

| Ítem | Estado | Sev | Detalle | Ubicación |
|---|---|---|---|---|
| Algoritmo de 49 dígitos | ok | – | ddmmaaaa + codDoc + RUC + ambiente + estab + ptoEmi + secuencial + código numérico de 8 dígitos (crypto/rand) + tipoEmisión + DV módulo 11 (factores 2-7, 11→0, 10→1). Verificado en las muestras. | `generate-invoice.go:20-78` |
| Longitud | gap | baja | No se valida que el resultado tenga 49 caracteres; estab/ptoEmi vienen del DTO sin validar formato `\d{3}` y el RUC no se valida. | `dto/invoice-dto.go:15-16`; `generate-invoice.go:74-77` |
| Fecha clave = fechaEmision XML | ok | – | Ambas salen de `IssueDate`, el mismo campo; la clave se genera una vez (ADR 0001). | `lifecycle.go:283-296`; `generate-invoice.go:263` |
| Cuándo se asigna el secuencial | gap | media | Al crear el borrador (transacción + `FOR UPDATE`), no al enviar. Borrar un borrador deja un hueco que nunca se reutiliza. La ficha solo prohíbe duplicados (§8.18), no exige secuencia sin huecos *(inferido)*. | `invoice-handler.go:153-166` |
| Concurrencia | gap | media | Ver A9 (primer contador sin índice único). Con el contador ya creado, el `FOR UPDATE` serializa correctamente. | `models/invoice.go:137-170` |
| Falla tras generar la clave | ok | – | La clave y el secuencial se conservan (ADR 0001); claim atómico por UPDATE condicional. | `lifecycle.go:270-279` |
| Duplicación de código | gap | baja | `GenerateSequential` está copiado 3 veces (factura/NC/ND). | `models/*.go` |

## 4. SRI_ENV global vs por tenant

Estado actual: **global**. `config.SRIEnv` → `ResolveSriEnv()` ("2"/"prod" → 2; cualquier otro valor → 1, sin avisar). Se resuelve una vez en `sri-document/adapters.go:27` (`Lifecycle.sriEnv`) y se usa para: ambiente de la clave (`lifecycle.go:287-288`), `<ambiente>` del XML (`lifecycle.go:158`), endpoint celcer/cel (`gateway_http.go:136-141` → `validate/{test|prod}`, `authorization/{test|prod}`), RIDE "PRUEBAS"/"PRODUCCIÓN" (`generate-invoice-ride.go:26-28`; `generate-note-ride.go:30-35`). Las rutas de descarga y el correo vuelven a llamar `ResolveSriEnv()` al momento.

- Un tenant nuevo **no puede** probar en pruebas mientras otros están en producción (gap, media para onboarding).
- Riesgos actuales: A7 (claves de un ambiente enviadas al otro tras un cambio; RIDE re-renderizado con el ambiente actual).

Para tener ambiente por tenant haría falta:
1. Campo `Tenant.SriEnvironment` ("1"/"2", default 1), editable solo por admin/backoffice, con una transición 1→2 explícita (y bloquear 2→1 si hay comprobantes autorizados en producción).
2. Persistir el ambiente en cada documento (columna `sri_environment`, o derivarlo del dígito 24 de la clave) en el primer intento, junto con la clave.
3. `ensureAccessKey`, `BuildXML`, `SubmitForReception` y `QueryAuthorization` deben leer el ambiente del documento, no `l.sriEnv`; `Sweep` igual.
4. El RIDE (generación y re-render en `kinds.go`/`invoice-handler.go:325`) debe tomar el ambiente del documento (o `auth.Environment`).
5. Contadores separados por ambiente (o reiniciar al pasar a producción): los secuenciales de pruebas no deben consumir la numeración real.
6. Excluir los documentos de pruebas de reportes, caja, portal y correo al paciente (o marcarlos).
7. El signer ya acepta `test|prod` por request, así que no requiere cambios.

## 5. Validación de emisor y comprador

| Ítem | Estado | Sev | Detalle | Ubicación |
|---|---|---|---|---|
| RUC del emisor | gap | media | Sin validar (formato, 001, verificador). Se compara con el RUC del P12 al subir la firma. | `tenant-handler.go:106-110,295` |
| Cédula/RUC del cliente (tercero) | ok | – | 10 dígitos → módulo 10 (`ecid.ValidCedula`); 13 → termina en 001 (sin verificador); otro → pasaporte ≤20 sin espacios. | `buyer-identification.go` (`ValidateCustomerIdentification`) |
| Documento del paciente | gap | media | Sin validar: 10 dígitos inválidos se declaran como cédula (05); sin trim (con espacios o guiones → 06 pasaporte); 13 dígitos sin 001 → 06. Nombre `FirstName+" "+LastName` sin trim ni truncado. | `buyer-identification.go` (`patientBuyer`); `clinical/models/patient.go:14` |
| Límite de consumidor final 50 USD | gap | media | `FinalConsumerMaxTotal = 50.0` (`models/invoice.go:16`), se verifica solo al crear (`invoice-handler.go:148-150`). `refreshBuyerSnapshot` recalcula el comprador antes de firmar (p. ej. un paciente al que se le borró el documento pasa a CF) **sin volver a verificar el límite** → error 69 del SRI. NC/ND heredan el comprador. | `kinds.go:249-267` |
| Email | gap | baja | Ni el email del cliente ni el del paciente se validan en el backend *(inferido para customer)*; solo afecta al envío por correo. | `customer-handler.go`; `buyer-identification.go` |
| Dirección | ok | – | Emisor obligatoria (`ErrMissingAddress`); comprador "S/N". | `kinds.go:303-309`; `buyer-additional-info.go:65` |
| Escape XML (&, <, tildes) | ok | – | `encoding/xml` escapa (`&amp;`, `&lt;`); UTF-8 correcto (demostrado en `factura-mixta…xml`). | – |
| Longitudes máximas | gap | media | Solo se truncan `direccionComprador` e infoAdicional (300). No se truncan `descripcion` (300), `razonSocialComprador` del paciente, `razonSocial`/`nombreComercial`/`dirMatriz`/`dirEstablecimiento` del tenant (300), `motivo` de NC ni `razon` de ND. El cliente tercero sí tiene `size:300`. | `generate-invoice.go:155`; `tenant-handler.go:295-299` |

## 6. RIDE

| Campo | Factura | NC/ND | Ubicación |
|---|---|---|---|
| RUC, razón social, nombre comercial, dirección matriz/establecimiento | ok | ok | `templates/*_ride_template.html` |
| Número estab-pto-sec | ok | ok | |
| Número de autorización (= clave) + fecha y hora de autorización | ok | ok | `invoice_ride_template.html:187-188` |
| Ambiente | ok (con A7) | ok (con A7) | `:186` |
| **Emisión (NORMAL)** | **gap, media**: falta | ok (`EMISIÓN: NORMAL`) | `credit_note_ride_template.html:193` |
| Clave de acceso + código de barras | ok (barcode PNG de la clave) | ok | `:190`; `sri/services/barcode.go` |
| Obligado a llevar contabilidad / contribuyente especial | ok | ok | `:179-180` |
| **Leyendas RIMPE / agente de retención** | **gap, media**: el RIDE de factura no las muestra | ok | NC `:182-183` |
| Leyenda de microempresas | gap, baja: ninguna plantilla (régimen obsoleto) | gap | – |
| Desglose de IVA | ok (TaxSummary) | ok | `generate-invoice-ride.go:64-71` |
| **Forma de pago** | **wrong, baja**: imprime el código crudo ("01") | ok (etiqueta de la tabla 24) | `generate-invoice-ride.go:116` vs `generate-note-ride.go:19-28,245-250` |
| Información adicional | ok (≤15) | ok | |

El RIDE de factura usa una implementación antigua y separada (`generate-invoice-ride.go`); la de notas (`generate-note-ride.go`) ya resuelve EMISIÓN, leyendas y etiquetas de pago. Unificarlas resolvería los gaps.

## 7. Gateway y signer

| Ítem | Estado | Sev | Detalle | Ubicación |
|---|---|---|---|---|
| XAdES-BES | ok | – | Implementación propia (`signXades`), no la de la librería: RSA-SHA1 + digest SHA1 (lo que pide la ficha), exc-c14n, 3 Reference (SignedProperties con Type, Certificate/KeyInfo, `#comprobante` enveloped), SigningTime -05:00, SigningCertificate con CertDigest + IssuerSerial, DataObjectFormat text/xml, certificado X509 hoja + RSAKeyValue. Verifica `id="comprobante"`. | `apps/sri-xml-signer/src/services/xades-signer/sign.ts`; `builders.ts:39-133` |
| Selección de clave/certificado | gap | media | Ver A8. Solo incluye el certificado hoja (el SRI lo acepta). | `certificate.ts:172-196` |
| Errores del signer | gap | media | Una excepción no capturada en /sign (p. ej. "Invalid P12 file or password") sale del middleware como `message:"Internal server error"` con la causa en `error`, pero el cliente Go solo lee `message` → se pierde el motivo; además todo fallo de Sign se registra como `ErrorCodeInternal` (contraseña incorrecta o P12 corrupto no se distinguen). | `apps/sri-xml-signer/src/middleware/error.middleware.ts:9-22`; `core/utils/sri-client.go:108-116`; `lifecycle.go:169-171` |
| Timeouts | ok/gap | baja | Cliente Go 30 s (`sri-client.go` `NewSriSignerClient`). Un timeout cuenta como transporte → `connection_error` → reintento con la misma clave (43/45 = recibido). El cliente SOAP del signer no tiene timeout propio y descarga el WSDL en cada llamada (2 round-trips extra, frágil ante la inestabilidad del SRI). | lib `index.js:~2437-2440` |
| Reintentos | ok | – | Escalera 10 s/1 min/5 min + Sweep (ver Hallazgos 5-7 del doc de flujos). | – |
| SOAP faults | ok | – | Recepción: "Error SOAP al validar…" no es veredicto → `ErrUnreachable` → reintento. | `gateway_http.go:44-58` |
| Respuesta ambigua de autorización | ok | – | Sin `<autorizacion>` o "EN PROCESAMIENTO" → `AuthorizationPending`, queda `validated`; cualquier texto con "AUTORIZACION" también se considera pendiente (benigno: mismo efecto que inalcanzable). | `gateway_http.go:60-80` |
| Error 70 en recepción | ok | – | El signer convierte "EN PROCESAMIENTO" en RECIBIDA (salvo si viene dentro de un array, A10). | `signer.handler.ts` (validateHandler catch) |
| 43/45 | ok | – | Recepción exitosa (ADR 0001). | `gateway_http.go:50-51` |
| 35/39/52/56 | gap | media | Quedan como `failed` + `returned` con el texto crudo; sin guía de acción (A10). | – |
| NAT | ok/gap | baja | Solo se muestra el primer mensaje (`mensaje[0]`). | lib `index.js:~2541-2556` |
| `SignXMLMultipart` | dead | baja | Sin uso. | `sri-client.go` |

## 8. Código muerto o duplicado

| Elemento | Estado | Ubicación |
|---|---|---|
| `Retentions`/`Retention`, `RemissionGuideSubstituteInfo`, `Reimbursements`, `OtherThirdPartyValues` | Solo se referencian como campos `nil` de `InvoiceSRI`; nunca se llenan. Eliminables (los campos `omitempty` también). | `sri/retention.go`, `sri/remission-guide.go`, `sri/reimbursement.go`, `sri/other-third-party-values.go`, `sri/invoice.go:14-19` |
| `InvoiceInput`, `NegotiableType`, `FiscalMachine` | Sin uso; `FiscalMachine.Brand` tiene el tag `xml:"brand"` (debería ser `marca`) e `InvoiceInput.AdditionalInfo` tiene `xml:"additionalInfo"`. | `sri/invoice.go:23-44` |
| `AdditionalDetail(s)` | Sin uso; tags `xml:"@nombre"`/`xml:"#"` (sintaxis de xml2js, inválida en encoding/xml). | `sri/additional-details.go:3-10` |
| `Compensations` | Sin uso. | `sri/invoice-info.go:81-89` |
| `ParseDateFromDDMMYYYY`, `ResolveBuyerInfo` (solo en tests), `SignXMLMultipart`, ruta `/generate` del signer (Hallazgo 14) | Muertos. | `generate-invoice.go:81-88`; `buyer-identification.go`; `sri-client.go`; `apps/sri-xml-signer/src/routes/index.ts:18` |
| `GenerateInvoice/CreditNote/DebitNote` devuelven `error` que nunca es no-nil | Simplificable; deberían devolver error real (p. ej. producto faltante). | `generate-*.go` |
| Duplicación factura/NC | `reorder*TaxInfo` ×3 idénticas; agrupación de impuestos ×2 con round-trip `Sscanf`; detalles ×2. Extraer `taxInfo(tenant, doc)`, `groupTaxes(lines)` (acumulando en float o centavos y redondeando al final) y `detail(line)`, una vez corregidas las diferencias de XSD de NC (A1). | `generate-invoice.go:91-280`; `generate-credit-note.go:13-170`; `generate-debit-note.go` |
| RIDE | Factura con implementación propia frente a la de notas, más completa (§6). | `generate-invoice-ride.go` vs `generate-note-ride.go` |
| `kinds.go` | Los tres `Kind` repiten load / AccessKey nil / RIDE / email; `RideName`/`InvoiceXMLName` son alias de `rideFile`/`signedXMLName`. `ResolveSriEnv()` se llama en 6 sitios en lugar de pasar el env del documento. | `sri-document/kinds.go` |
| `GenerateSequential` ×3 | Una función `nextSequential(tx, tenant, docType, estab, pto)`. | `models/*.go` |
| `generateCodigoAuxiliar` | Aleatorio y no aporta; omitir `codigoAuxiliar` (opcional). | `generate-invoice.go:43-58` |

## 9. XML de ejemplo (mecánico)

Programa Go **fuera del repo**: `/private/tmp/claude-501/s/455539197114/scratchpad/xmlgen/main.go` (módulo propio con `replace pengi-med-saas => apps/api`). Ejecutado con `go run .`, sin red al SRI. Fixtures de `sri/services/generate_test.go` (tenant "Consultorio Demo S.A.", paciente Juan Perez 1710000000, IVA 12% código 2) con estos agregados: fecha fija 15/12/2026 -05:00, `PaymentMethod "01"`, `Term "0"`, `TimeUnit "dias"` y factura original 3 días antes. Salidas sin firmar:

- `/private/tmp/claude-501/s/455539197114/scratchpad/xml/factura.xml`
- `/private/tmp/claude-501/s/455539197114/scratchpad/xml/nota-credito.xml`: muestra A1 (codigoPrincipal, descuentoAdicional/tarifa, orden).
- `/private/tmp/claude-501/s/455539197114/scratchpad/xml/nota-debito.xml`: muestra A2 (`moneda`, orden).
- `/private/tmp/claude-501/s/455539197114/scratchpad/xml/factura-mixta-iva0-iva15.xml` (extra): IVA 0% + 15% (código 4), comprador tercero con "&" y "<", tenant RIMPE sin nombre comercial. Muestra A3 (`<nombreComercial></nombreComercial>`), `<unidadTiempo></unidadTiempo>` vacío y el escape correcto.

Siguiente paso recomendado: validar estos XML con `xmllint --schema` contra los XSD oficiales (factura_V1.1.0.xsd, NotaCredito_V1.1.0.xsd, NotaDebito_V1.0.0.xsd), descargados a mano, para confirmar A1-A4 sin tocar el SRI.

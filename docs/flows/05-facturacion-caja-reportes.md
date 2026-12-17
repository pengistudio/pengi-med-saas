# 05 - Facturación electrónica, caja y reportes

Dominio: `apps/api/features/{billing,cash,reports}`, `apps/sri-xml-signer`, páginas `apps/web/src/pages/{billing,cash,reports}`.
Todas las rutas son relativas a la raíz del repo; `api/` = `apps/api/`, `web/` = `apps/web/src/`.
Convención: lo no trazado en código va marcado *(inferido)*.

## Mapa rápido de permisos y planes

| Área | Plan (Feature) | Permisos de ruta | Roles por defecto (`api/features/users/data/role-data.go:21-50`) |
|---|---|---|---|
| Facturas, notas, catálogo, clientes | `billing` | `READ/CREATE/UPDATE/DELETE_BILLING` (`api/routes/billing-routes.go:29-68`) | recepcionista: READ/CREATE/UPDATE; contador: + DELETE + `MANAGE_SRI_SETTINGS`; doctor: nada; admin: todo |
| Enviar al SRI (`*/sri/process`) | `billing` | `MANAGE_SRI_SETTINGS` (`billing-routes.go:48,49,57,65`) | solo contador y admin |
| Configurar firma P12 / datos SRI | `billing` | `MANAGE_SRI_SETTINGS` (`api/routes/tenant-routes.go:48,54`); `GET /tenants/sri/status` sin permiso (`tenant-routes.go:49`) | contador, admin |
| Caja | `cash` (plan top) | `READ_CASH`, `CREATE_PAYMENT`, `MANAGE_CASH_SESSION`, `VOID_PAYMENT` (`api/routes/cash-routes.go:23-38`) | recepcionista: READ, CREATE_PAYMENT, MANAGE_SESSION; contador: READ; admin: todo (anular, reembolsar y sacar efectivo solo admin) |
| Reportes | `reports` (plan top) | `READ_REPORTS` (`api/routes/reports-routes.go:25-28`) | solo admin *(inferido: no figura en `RolePermissionMatrix`)* |

Todos los grupos pasan por `AuthMiddleware` + `TenantMiddleware` + `SubscriptionMiddleware` (`billing-routes.go:25`, `cash-routes.go:20`, `reports-routes.go:20`).

---

## Flujo 1. Crear una factura (borrador)

1. **Actor y disparador.** Admin, contador o recepcionista (`CREATE_BILLING`). Entradas: nav "Documentos" `/billing` > botón "Nueva factura" (`web/src/pages/billing/invoice-list.tsx` ~210), acción rápida del nav (`web/src/config/nav-config.ts:312-322`), botón del home (`web/src/pages/home/home.tsx:115`).
2. **Cadena.**
   - Página `web/src/pages/billing/create-invoice.tsx` > `InvoiceForm` (`web/src/sections/forms/billing/invoice-form.tsx`) > `createInvoice` (`web/src/api/billing-service.ts:~224`) > `POST /billing/invoices`.
   - Middleware: `rp(db,"CREATE_BILLING")` + plan `billing` (`billing-routes.go:29`).
   - Handler `InvoiceHandler.CreateInvoice` (`api/features/billing/handlers/invoice-handler.go:38`).
   - Pasos: (a) resuelve comprador: cliente (`customer_id`), si no paciente, si no Consumidor Final (`invoice-handler.go:66-86`); (b) los precios, impuestos y totales se recalculan siempre en servidor desde `CatalogItem` (`:88-147`); (c) Consumidor Final con total mayor a 50 USD se rechaza (`:149-151`, constante `FinalConsumerMaxTotal` en `api/features/billing/models/invoice.go:16`); (d) secuencial en transacción (`:153-166`, `invoice.go:137`); (e) se calcula `payment_status` de caja (`:173-177`).
   - Modelos: `Invoice`, `InvoiceItem`, `InvoiceCounter` (`invoice.go`), `BuyerSnapshot` embebido (`invoice.go:51,58-65`).
3. **Estados.** Nace en `draft` (default de columna, `invoice.go:46`). No pasa nada asíncrono al crear: el envío al SRI es un paso aparte (Flujo 2).
4. **Entradas/salidas.** Tras crear, si el tenant tiene caja y el usuario `CREATE_PAYMENT`, se abre el `PaymentDialog` para cobrar de inmediato, con "Cobrar después" que navega a `/billing` (`invoice-form.tsx:213-240`); si no, navega a `/billing` (`:224`).
5. **Errores.** Cliente/paciente/producto inexistente (404, `invoice-handler.go:71,81,96`); límite de Consumidor Final (400, `:150`); fallo de transacción (500, `:170`). El `payment_status` es de mejor esfuerzo (solo `Warn`, `:174-176`).

Notas de negocio verificadas: no existe endpoint de edición de factura (solo POST/GET/DELETE, `billing-routes.go:29-31`). `IssueDate` se fija al crear (`invoice-handler.go:60`).

## Flujo 2. Enviar un comprobante al SRI (factura, NC, ND): ciclo de vida asíncrono

1. **Actor y disparador.** Usuario con `MANAGE_SRI_SETTINGS` (contador/admin). Disparadores en UI:
   - Fila de factura: insignia de estado `failed` / `rejected` / `connection_error` con "Reintentar" (`web/src/components/custom/billing/invoice-status-badge.tsx`, `onRetry` > `handleRetry` en `invoice-list.tsx`).
   - Selección múltiple + "Procesar seleccionadas" (`invoice-list.tsx:227,324`).
   - Tarjeta del dashboard (`web/src/sections/dashboard/recent-invoices-card.tsx:39`).
   - Notas de crédito/débito: reintento por fila y bulk (`web/src/pages/billing/credit-note-list.tsx:98,133,187`; análogo `debit-note-list.tsx`).
   - Un borrador (`draft`) solo se envía por la selección múltiple (la insignia `draft` no tiene acción: `invoice-status-badge.tsx:94`).
2. **Cadena.**

```mermaid
sequenceDiagram
  participant UI as invoice-list / notas
  participant API as POST /billing/{kind}/:id/sri/process
  participant L as sri_document.Lifecycle
  participant MQ as RabbitMQ (invoice_tasks, credit_note_tasks, debit_note_tasks)
  participant W as Consumer + Process
  participant SG as sri-xml-signer
  participant SRI as SRI (recepción/autorización)
  UI->>API: processInvoiceSRI(id)
  API->>L: Enqueue(tenantDB, kind, id)
  L->>L: valida firma vigente y dirección; draft/failed/rejected/connection_error -> pending
  L->>MQ: publish {invoice_id}
  MQ->>W: HandleTask -> Process
  W->>W: claim (pending|failed|connection_error -> processing)
  W->>W: ensureAccessKey (una sola vez), BuildXML
  W->>SG: POST /sign (P12 + clave descifrada)
  W->>SRI: POST /validate/:env (via signer) -> recepción
  W->>SRI: POST /authorization/:env -> autorización
  W->>W: authorized: guarda XML autorizado, RIDE, envía email
  UI-->>UI: polling 4 s, máx 2 min (solo facturas)
```

   - Handler común `enqueueSriDocument` (`api/features/billing/handlers/sri-document-processing.go:20`); bulk de facturas `MultipleSRIInvoiceProcessing` (`invoice-handler.go:254-282`).
   - `Enqueue` (`api/features/billing/sri-document/queue.go:23-66`): `authorized` > `ErrAlreadyAuthorized`; `validated` solo reencola la consulta de autorización (sin exigir firma); el resto exige firma no vencida (`ErrSignatureExpired`) y dirección del tenant (`ErrMissingAddress`); `draft/failed/connection_error/rejected` vuelven a `pending` y limpian el error (`:53-63`).
   - Colas y consumers: una cola por Kind (`api/features/billing/sri-document/kinds.go:26,102,177`), registradas en `api/cmd/main.go:92`; cada cola tiene escalera de reintentos 10 s / 1 min / 5 min + cola de muertos (`api/core/brokers/rabbitmq/rabbitmq.go:17-22`, `consumer.go:14-21`).
   - `Process` (`lifecycle.go:75-111`): si el documento está `validated` solo consulta autorización; si no, `claim` atómico a `processing` (`:270-279`).
   - `attempt` (`lifecycle.go:114-199`): comprueba P12 y clave cifrada (`:133-153`) > genera clave de acceso solo la primera vez (`:155`, `:283-296`) > `BuildXML` (para facturas también refresca el `BuyerSnapshot`, `kinds.go:249-273`) > lee `signature.p12` (`:165`) > firma vía signer (`:169`) > guarda XML firmado (`:173`) > `signed` (`:176`) > recepción (`:180`) > `validated` (`:187`) > `authorize` (`:197`).
   - `authorize` (`lifecycle.go:203-253`): `Authorized` > estado `authorized`, `authorized_at`, XML autorizado (`authorized_xml.go`), `OnAuthorized` (RIDE PDF, `kinds.go:~76`), email automático (`email.go:96`); `NotAuthorized` > `rejected` + elimina XML firmado (`:216-228`); pendiente o error de consulta > se queda `validated`.
   - Gateway HTTP: recepción trata los IDs SRI 43 (clave registrada) y 45 (secuencial registrado) como recibido (`gateway_http.go:47-48`, ADR 0001); un veredicto SRI es `Rejection` (DEVUELTA); transporte caído es `ErrUnreachable` (`:44-55`). Timeout 30 s al signer (`api/core/utils/sri-client.go:79`).
   - **Sweeper** (`sweep.go:19-39`, arrancado en `api/cmd/main.go:100`, cada 5 min): reencola `processing`/`signed` con más de 15 min (`StuckThreshold`, `lifecycle.go:36`) y `validated` con más de 2 min sin respuesta (`sweep.go:13`).
   - **Servicio `apps/sri-xml-signer`** (Express): `POST /sign` (XAdES-BES propio, `src/services/xades-signer/`), `POST /validate/:env`, `POST /authorization/:env`, `GET /health` (`apps/sri-xml-signer/src/routes/index.ts:16-30`). El Go solo usa `sign`, `validate/*`, `authorization/*` (`api/core/utils/sri-client.go:108,130,154`).
   - Ambiente SRI (pruebas/producción) por empresa y por comprobante (ADR 0006): la empresa nace en `SRI_ENV`, el administrador de la clínica la pasa a producción desde la configuración del SRI cuando cumple las condiciones (o el backoffice, que también puede devolverla a pruebas); cada comprobante conserva el suyo y tiene numeración propia por ambiente.
3. **Estados.**

```mermaid
stateDiagram-v2
  [*] --> draft: crear factura/NC/ND
  draft --> pending: Enqueue (usuario)
  pending --> processing: claim (consumer)
  processing --> signed: XML firmado
  signed --> validated: SRI recibe (recepción OK, o ID 43/45)
  processing --> failed: error local / DEVUELTA / firma
  signed --> failed: DEVUELTA o error
  processing --> connection_error: signer o SRI inalcanzable
  signed --> connection_error
  validated --> authorized: SRI AUTORIZADO
  validated --> rejected: SRI NO AUTORIZADO (NAT)
  validated --> validated: en procesamiento (sweep cada 2 min)
  failed --> pending: usuario reintenta
  connection_error --> pending: usuario reintenta
  rejected --> pending: usuario reintenta, misma clave
  processing --> processing: atascado >15 min, sweep reencola y re-claim
  signed --> processing: atascado >15 min
  authorized --> [*]
```

   - Estados definidos en `api/features/billing/models/invoice-status.go:3-13`. Reintento automático solo para errores transitorios (`ErrUnreachable`, `errTransient`, `errors.go:16-18`); si agota la escalera, el documento queda `connection_error` hasta que un usuario reintente.
   - Regla ADR 0001: la clave de acceso no cambia nunca (`lifecycle.go:283-296`) y un documento recibido no se vuelve a firmar ni enviar (`lifecycle.go:85-100`).
4. **Entradas/salidas.** Entradas: lista de facturas con filtro `?status=` (enlace del dashboard `web/src/sections/dashboard/attention-strip.tsx:222`). Salidas: descarga RIDE/XML, correo al comprador (Flujo 4), portal del paciente (Flujo 11).
5. **Errores.** 400 firma vencida (`sri-document-processing.go:35`), 400 sin dirección (`:37`), 400 ya autorizada (`:33`), 404 (`:31`), 500 al publicar en cola (`:40`). Códigos persistidos en `error_code` (`errors.go:22-38`) que la UI traduce en la insignia. Bulk: se ignoran `ErrNotFound` y `ErrAlreadyAuthorized`; devuelve `signature_expired` o `missing_address` si ocurrió en alguno (`invoice-handler.go:262-279`); otros errores solo se loguean y la respuesta sigue siendo éxito (`:270-272`).

## Flujo 3. Configurar firma electrónica y datos del emisor (prerrequisito SRI)

1. **Actor.** Contador/admin (`MANAGE_SRI_SETTINGS`). Entrada: Ajustes > "Facturación" > `/billing/settings` (`web/src/components/features/settings/admin-links.tsx:36-43`), también el bot de WhatsApp enlaza a esa ruta (`web/src/lib/whatsapp-bot.ts:18`).
2. **Cadena.** `web/src/pages/billing/sri-settings.tsx` (+ `sri-signature-form.tsx`, `sri-info-form.tsx`) > `tenant-service.ts` (`getSriStatus`, subida, `updateSriInfo` `web/src/api/tenant-service.ts:50,68`) > `PUT /tenants/sri/signature` y `PUT /tenants/sri/info` > `TenantHandler.UploadSignature` (`api/features/tenants/handlers/tenant-handler.go:45`).
   - Validaciones al subir: carga el P12 con la clave (`wrong_password`), vigencia (`expired` / `not_yet_valid`), RUC del certificado igual al del tenant (`:113`, solo si ambos se conocen), clave cifrada con `secretbox` (si falta `SIGNATURE_ENCRYPTION_KEY`, 503), archivo guardado vía `tenantfiles` como `signature.p12`, y se guarda `SriP12Path` + `SriCertExpiration` en `Tenant`.
   - `GetSriStatus`: `is_configured` = P12 + clave + no vencido (`tenant-handler.go:245`); la página muestra advertencia de vencimiento próximo.
3. **Efectos.** Sin firma válida: `Enqueue` rechaza (Flujo 2); un documento en curso falla con `missing_signature` / `signature_expired` (`lifecycle.go:133-142`).
4. **Errores.** Los de validación arriba; 404 tenant inexistente.

## Flujo 4. Descargar RIDE/XML y enviar por correo un comprobante autorizado

1. **Actor.** `READ_BILLING` para descargar, `UPDATE_BILLING` para enviar por correo (`billing-routes.go:50-52,58-60,66-68`). UI: columnas de acciones (`web/src/sections/columns/billing/invoice-columns.tsx:22-30,245-265`, análogas en `credit-note-columns.tsx`, `debit-note-columns.tsx`).
2. **Cadena.**
   - RIDE: `GET /billing/invoices/:id/ride` > `DownloadInvoiceRide` (`invoice-handler.go:288-342`): exige `authorized` + clave; lee el PDF guardado o lo genera al vuelo (y lo cachea); `?force=true` lo regenera (`:311`). El PDF pasa por `core/pdfrender` (plantilla del tenant o por defecto, `api/features/billing/templates/documents.go`). Notas: `serveNoteRide` (`sri-document-files.go`).
   - XML autorizado: `GET .../xml` > `serveAuthorizedXML` (`sri-document-files.go:~38-72`): si falta el archivo se reconstruye/consulta al SRI (`authorized_xml.go:34`); 503 si el SRI no responde.
   - Correo: `POST .../email` > `emailSriDocument` (`sri-document-email.go:45`) > `Lifecycle.SendEmail` (`email.go:89`). Destino = body.email o email del comprador. Cooldown de 60 s entre envíos manuales (`email.go:49`, `:130`). Reclamo atómico antes de enviar (`:171-192`) para evitar doble envío. Adjunta RIDE + XML autorizado, vía Resend (`mailer.NewMailer`, `adapters.go:~26`). Estado visible en la columna "Correo" (`emailed_at`, `emailed_to`, `email_error`; `invoice-columns.tsx:~236`).
   - Envío automático al autorizarse: `emailOnAuthorized` (`email.go:96-108`) si hay destinatario y no se envió antes; los fallos solo se registran en `email_error`.
3. **Errores.** No autorizado (400), sin destinatario (422), email inválido (400), muy pronto (429), adjuntos (500), envío fallido (502) (`sri-document-email.go:66-85`).

## Flujo 5. Nota de crédito y nota de débito

1. **Actor.** `CREATE_BILLING` para crear; `MANAGE_SRI_SETTINGS` para enviar. Entrada: pestañas "Documentos" (`web/src/components/features/billing/billing-documents-tabs.tsx`) > `/billing/credit-notes` o `/billing/debit-notes` > "Nueva nota" (`credit-note-list.tsx:122`).
2. **Cadena.** `credit-note-form.tsx` / `debit-note-form.tsx` > `createCreditNote` / `createDebitNote` (`billing-service.ts:~357,401`) > `POST /billing/credit-notes` / `debit-notes` > `CreateCreditNote` (`credit-note-handler.go:31`) / `CreateDebitNote` (`debit-note-handler.go:31`).
   - Ambas exigen que la factura exista y esté `authorized` (`credit-note-handler.go:48`, `debit-note-handler.go:~44`); heredan establecimiento, punto de emisión y comprador de la factura (el snapshot, `invoice.go:~55`).
   - NC: ítems del catálogo, totales recalculados en servidor (`credit-note-handler.go:66-115`). ND: "motivos" con valor y tasa enviados por el cliente (`debit-note-handler.go:66`).
   - Luego el mismo ciclo que Flujo 2 (Kinds `CreditNote`, `DebitNote`), RIDE y correo.
3. **Estados.** Los mismos de Flujo 2 (`draft` inicial).
4. **Errores.** Factura no encontrada (404), no autorizada (400), producto no encontrado (404), fallos de creación (500).
5. Limitación UI: las listas de NC/ND no hacen polling, así que el estado no se refresca solo (a diferencia de facturas, `invoice-list.tsx:41-44`).

## Flujo 6. Catálogo y clientes (soporte de facturación)

- **Catálogo** `/billing/catalog-items` (+ `/create`, `/:id/edit`): CRUD `api/features/billing/handlers/catalog-item-handler.go`, rutas `billing-routes.go:34-38`, servicio `billing-service.ts:435-474`, nav item (`nav-config.ts:199-205`). Borrado es suave; los comprobantes usan precio e impuesto congelados en la línea y el producto con `Unscoped` (`kinds.go:279-292`).
- **Clientes (terceros)** `/billing/customers`: CRUD `customer-handler.go`, rutas `billing-routes.go:41-45`, nav (`nav-config.ts:206-212`). Un cliente borrado sigue nombrado en sus facturas (`invoice-handler.go:212-213`, `customer-handler.go:245`).
- Selector de cliente en la factura: "Paciente / Otro cliente / Consumidor Final" (`invoice-form.tsx:72,329-340`).

## Flujo 7. Consumidor Final

- Disparador: en el formulario de factura se elige "Consumidor Final" (sin paciente ni cliente) (`invoice-form.tsx:297,329`); `patient_id` y `customer_id` quedan nulos.
- El backend resuelve el comprador con `ResolveLiveBuyer` (`api/features/billing/sri/services/buyer-identification.go`, usado en `invoice-handler.go:85`) y limita el total a 50 USD (`invoice-handler.go:149`).
- El XML/RIDE declara el comprador genérico (identificación tipo 07) vía `BuyerSnapshot` (`invoice.go:58-65`).
- Visualización: etiqueta `billing.invoice.final_consumer` en tarjetas (`recent-invoices-card.tsx:~62`).

## Flujo 8. Eliminar facturas

- Disparador: selección múltiple + botón eliminar (visible con `DELETE_BILLING`, contador/admin; `invoice-list.tsx:~230-240`, handler `:313`).
- Cadena: `deleteInvoice` > `DELETE /billing/invoices/:id` (`billing-routes.go:31`) > `DeleteInvoiceByID` (`invoice-handler.go:226-244`): `db.Delete` suave sin ninguna validación de estado.
- Ver Hallazgos: permite borrar facturas autorizadas por el SRI o con cobros.

## Flujo 9. Caja: abrir, cobrar, mover efectivo, cerrar (cierre ciego)

Actores: recepcionista/admin gestionan la sesión (`MANAGE_CASH_SESSION`); contador solo lee. Modelo: `CashSession`, `Payment`, `CashMovement` (`api/features/cash/models/cash.go:77,101,124`), todos auditables (`cash.go:95,120,136`). Sin borrado: ADR 0005.

### 9a. Abrir sesión
- Entrada: nav "Caja" `/cash` (`nav-config.ts:191-199`, ruta `web/src/routes/routes.tsx:482-486`, página `web/src/pages/cash/cash-page.tsx`).
- Cadena: `openSession` (`web/src/api/cash-service.ts:183`) > `POST /cash/sessions` (`cash-routes.go:26`) > `OpenSession` (`api/features/cash/handlers/session-handler.go:~38`). A lo sumo una abierta por tenant: chequeo + índice único parcial (`cash.go:79`).
- Errores: ya abierta (409), fondo negativo (400).

### 9b. Cobrar una factura
- Disparadores: botón "Cobrar" por fila (solo si `payment_status` es `unpaid`/`partial`, `invoice-columns.tsx:59`; requiere `CREATE_PAYMENT` y Feature `cash`, `invoice-list.tsx` ~ `canCharge`) o diálogo al terminar de crear la factura (`invoice-form.tsx:219`).
- Cadena: `PaymentDialog` (`web/src/components/features/cash/payment-dialog.tsx`) > `getInvoicePayments` (`GET /cash/payments?invoice_id=`, `payment-handler.go:135`) y `createPayment` (`POST /cash/payments`, `cash-routes.go:31`) > `CreatePayment` (`payment-handler.go:63-132`).
- Reglas: líneas con método mixto (efectivo, transferencia, tarjeta crédito/débito, cheque, otros; `cash.go:43-53`); requiere sesión abierta (409 `no_open`, `payment-handler.go:91`); sin sobrepago (422, `:100`); factura bloqueada con `FOR UPDATE` (`cash-handler.go:~51`, `lockInvoice` `:106`); se puede cobrar contra un borrador y no se toca el comprobante (ADR 0005). Solo mientras la factura sea `draft` se sincroniza `payment_method` (código SRI) con el método de mayor monto (`cash-handler.go:120-149`).
- Estado de cobro derivado, no almacenado: `unpaid`/`partial`/`paid` (`api/features/cash/services/invoice_status.go:37-46`); es `null` ("—") para facturas anteriores a la primera sesión (`:63-89`).
- Sin sesión abierta el diálogo avisa y enlaza a `/cash` (`payment-dialog.tsx:123,139`).

### 9c. Anular y reembolsar
- Anular (misma sesión abierta): `VoidPayment` (`payment-handler.go:169-229`), motivo obligatorio, solo en la sesión en que se hizo (409 `void_outside_session`, `:195`); requiere `VOID_PAYMENT`. UI: `void-payment-dialog.tsx` desde la página de caja.
- Reembolsar (sesión ya cerrada): `RefundPayment` (`:234-319`), crea cobro negativo en la sesión vigente vinculado al original, no más de lo cobrado (422 `refund_exceeds`, `:284`); si el original es de la sesión actual dice usar anular (409, `:273`). UI: `RefundPaymentDialog` en `/cash/sessions/:id` (`web/src/pages/cash/cash-session-detail.tsx:129`).
- No se emite nota de crédito automática (ADR 0005).

### 9d. Movimientos de efectivo
- `POST /cash/movements` (`cash-routes.go:38`, `movement-handler.go`): categorías gasto/retiro (salida), depósito (entrada), ajuste (ambos); motivo obligatorio. Entrada exige `MANAGE_CASH_SESSION`, salida `VOID_PAYMENT`, comprobado en el handler (`movement-handler.go:~28-34,59`).

### 9e. Cierre ciego
- UI: `CloseSessionDialog` (`web/src/components/features/cash/close-session-dialog.tsx`), el cajero cuenta antes de ver lo esperado. `POST /cash/sessions/:id/close` > `CloseSession` (`session-handler.go:~88-138`): esperado = fondo + efectivo cobrado - reembolsos en efectivo + entradas - salidas (`api/features/cash/services/summary.go`). Diferencia distinta de cero exige nota (422, E-CASH-005; la UI la pide al recibir ese código, `close-session-dialog.tsx:63`, `cash-service.ts:36`); la sesión queda inmutable.
- Historial: `/cash/history` (`cash-history.tsx:32`), detalle `/cash/sessions/:id`, PDF "cierre de caja" `GET /cash/sessions/:id/report` (solo sesión cerrada, 409 si no; `api/features/cash/handlers/report-handler.go`), plantilla `cash_session_report` registrada en `api/routes/documents.go:25`.

```mermaid
stateDiagram-v2
  [*] --> open: POST /cash/sessions
  open --> closed: POST /cash/sessions/:id/close (conteo + nota si hay diferencia)
  closed --> [*]: inmutable; corrección = reembolso en la sesión vigente
```

```mermaid
stateDiagram-v2
  state "Cobro de factura (derivado)" as P
  [*] --> unpaid
  unpaid --> partial: cobro < total
  unpaid --> paid: cobro = total
  partial --> paid
  paid --> partial: reembolso o anulación
  partial --> unpaid
```

## Flujo 10. Reportes

1. **Actor.** Admin (permiso `READ_REPORTS`, plan top). Entrada: nav "Reportes" `/reports` (`nav-config.ts:213-220`, ruta `routes.tsx:515-529`, oculto si `reports` es false).
2. **Cadena.** `reports-page.tsx` con 4 pestañas (Ingresos, Por cobrar, Citas, Clínico) y filtros rango + médico (`getDoctors`, `reports-page.tsx:44-50`) > `reports-service.ts` (`getRevenueReport` etc. `:156-180`, `downloadReport` `:185`) > `GET /reports/{revenue|receivables|appointments|clinical}?from&to&doctor_id&format` (`reports-routes.go:25-28`) > handlers en `api/features/reports/handlers/`. Todo bajo `tenantdb.For` (`reports-handler.go:147`).
   - Filtros: por defecto últimos 30 días; máximo 366 días; zona America/Guayaquil (`reports-handler.go:25-33,71-115`). Formato `csv` (BOM, `export.go:58`) o `pdf` (plantillas `reports_*` registradas en `documents.go:26-29`, Feature `reports`).
   - Ingresos (`revenue.go`): facturado = facturas no `draft` ni `rejected` por `issue_date` (`:15-24`); cobrado = pagos válidos por `created_at` (los reembolsos restan) (`:37-40`); por método y por médico, donde el médico es el del paciente (`:75,105`; `reports-dto.go:48-49`); serie diaria o mensual si el rango es mayor a 90 días (`reports-handler.go:29`).
   - Por cobrar (`receivables.go:14-31`): facturas con saldo, buckets 0-30/31-60/61+; excluye facturas sin cobros anteriores a la primera sesión de caja.
   - Citas y Clínico: agregaciones de citas, consultas, recetas y órdenes de examen (`appointments.go`, `clinical.go`).
3. **Estados.** Solo lectura, sin estado.
4. **Errores.** E-REPORTS-001/002/003: filtros, rango, formato (`reports-handler.go:82,101,143`); 500 `reports.error.internal`. La página maneja el error de carga por pestaña (`use-report.ts`).

## Flujo 11. Portal del paciente (consumo de comprobantes)

El portal lista las facturas autorizadas del paciente y descarga RIDE/XML con el mismo `sri_document.Documents` (`api/routes/portal_routes.go:62,121-123`; `api/features/portal/handlers/patient-handler.go:388-397,439-457`). El front `apps/portal/src/components/sections/invoices-section.tsx:45`. Es solo lectura del dominio de facturación.

---

## Entradas/salidas con otros dominios

**Salidas (este dominio llama a otros)**

| Destino | Llamada | Ubicación |
|---|---|---|
| Clínico (Patient) | carga de paciente para el comprador de la factura | `api/features/billing/handlers/invoice-handler.go:75-84`; `kinds.go:28-40` |
| Tenants | datos SRI, P12, dirección, logo (`tenant_models.Tenant`) | `lifecycle.go:328-334`; `invoice-handler.go:320` |
| Tenantfiles / pdfrender / Gotenberg | XML firmado, RIDE, P12, plantillas | `adapters.go:~22-27`; `lifecycle.go:165-173` |
| RabbitMQ | colas `invoice_tasks`, `credit_note_tasks`, `debit_note_tasks` | `kinds.go:26,102,177`; `queue.go:68-77`; `adapters.go:~45` |
| sri-xml-signer y SRI | sign / validate / authorization | `gateway_http.go:26-76`; `api/core/utils/sri-client.go:108,130,154` |
| Mailer (Resend) | correo de comprobante | `email.go:~190`; `adapters.go:~28` |
| Cash (desde billing) | estado de cobro de facturas | `invoice-handler.go:174,219` (`cash_services.ApplyPaymentStatus`) |
| Reportes a Clínico/Agenda/Doctores | citas, consultas, recetas, órdenes de examen, doctores | `api/features/reports/handlers/appointments.go:20`, `clinical.go:20,50,60`, `revenue.go:22,75` |
| Document-templates | los 7 `pdfrender.Document` del dominio | `api/routes/documents.go:22-29` |
| Web: doctores | filtro de médico en reportes | `web/src/pages/reports/reports-page.tsx:18,50` |

**Entradas (otros dominios llaman a este)**

| Origen | Llamada | Ubicación |
|---|---|---|
| Portal del paciente | lista facturas autorizadas, RIDE y XML | `api/features/portal/handlers/patient-handler.go:388-457`; `api/routes/portal_routes.go:62,121-123` |
| Dashboard (companies) | cuenta facturas `failed`/`rejected` para la franja de atención | `api/features/companies/handlers/dashboard-handler.go:244-245` |
| Dashboard web | tarjeta "facturas recientes" con reintento | `web/src/sections/dashboard/recent-invoices-card.tsx:39` |
| Permisos / planes | permisos billing/cash/reports y flags `billing`/`cash`/`reports` | `api/features/permissions/data/permission-data.go:164-188,377-411`; `api/features/companies/services/enabled-features-service.go:29-30` |
| Backoffice | catálogo de planes con los permisos de este dominio *(inferido)* | `api/routes/backoffice_routes.go` |
| Ajustes web | enlace a `/billing/settings`; bot de WhatsApp enlaza a la misma ruta | `web/src/components/features/settings/admin-links.tsx:39`; `web/src/lib/whatsapp-bot.ts:18` |

---

## Divergencias con specs/ADRs

| Doc | Divergencia | Ubicación |
|---|---|---|
| ADR 0001 | **Consistente**: clave generada una vez, 43/45 = recibido, NAT se reenvía con misma clave y solo por reintento del usuario. Queda abierto lo que el ADR ya declara: no se verificó qué responde la recepción a una clave NAT reenviada (si responde 43/45 se reconsulta autorización y puede volver a NAT sin que el usuario haya corregido nada). | `gateway_http.go:47-48`; `lifecycle.go:180-197` |
| ADR 0001 | El ADR dice que el XML no se regenera una vez recibido, pero `BuildXML` reescribe el `BuyerSnapshot` en cada intento, incluido un reenvío tras NAT; es coherente porque NAT no es "recibido", solo hay que saberlo. | `kinds.go:249-273` |
| ADR 0005 | Consistente: cobrar no toca el comprobante; la única escritura sobre `invoices` es `payment_method` y solo en `draft`. | `cash-handler.go:117-149` |
| ADR 0005 | El ADR dice que los reportes leen de `Payment` y no de `Invoice.payment_method`: cumple (`revenue.go:37-40`). Sin embargo "cobrado" incluye pagos de borradores que "facturado" excluye. | `revenue.go:15-24,37-40` |
| Plan 2026-08-04 consumidor final | Superado: ahora hay `CustomerID` (terceros) y `BuyerSnapshot`, y límite de 50 USD (ficha §8.10); el plan solo hablaba de paciente nulo. | `invoice.go:16,33-51` |
| Plan 2026-08-04 xades | Aplicado: módulo `apps/sri-xml-signer/src/services/xades-signer/` presente. No se verificó contra el SRI real *(inferido)*. | `apps/sri-xml-signer/src/services/xades-signer/` |
| Plan reportes 2026-11-11 | "Plan + rol", Feature `REPORTS`, endpoints y rango 366 d coinciden. El plan pide `READ_REPORTS` "admin por defecto": no aparece en `RolePermissionMatrix` (admin lo recibe por convención, `role-data.go:16-18`). El contrato final fija errores E-REPORTS-001..003 (cumplido). | `role-data.go:21-50`; `reports-handler.go:82-143` |
| Modelo `Invoice` | Comentario del modelo lista solo "draft...failed" y omite `rejected`/`connection_error`. | `api/features/billing/models/invoice.go:46` |
| CLAUDE.md (gating por plan y permiso por endpoint) | `GET /tenants/sri/status` no pide permiso ni plan; expone RUC, razón social y dirección a cualquier miembro. | `api/routes/tenant-routes.go:49`; `tenant-handler.go:245-262` |

---

## Hallazgos

| # | Sev | Descripción | Ubicación |
|---|---|---|---|
| 1 | alta | Se puede eliminar (soft delete) una factura `authorized` por el SRI o con cobros: no valida estado ni pagos. Los cobros quedan huérfanos y ya no se pueden anular ni reembolsar (`lockInvoice` no encuentra la factura borrada), pero siguen en los totales de caja *(inferido)*. Requiere `DELETE_BILLING` (`billing-routes.go:31`; lo tiene el contador). El reporte de ingresos no filtra `deleted_at` (`reports/handlers/revenue.go:37`, verificado). | `api/features/billing/handlers/invoice-handler.go:226-244`; `api/features/cash/handlers/cash-handler.go:106-115`; `payment-handler.go:197,287` |
| 2 | alta | Desajuste de permisos: la UI muestra "Procesar seleccionadas" con `CREATE_BILLING` pero el backend exige `MANAGE_SRI_SETTINGS`. La recepcionista (tiene CREATE_BILLING pero no MANAGE_SRI_SETTINGS) crea borradores que nunca puede enviar; recibe 403. El reintento por fila tampoco parece gateado en UI *(inferido: la insignia siempre recibe `onRetry`)*. Las listas de NC/ND sí usan MANAGE_SRI_SETTINGS (inconsistente entre pantallas). | `web/src/pages/billing/invoice-list.tsx:~217-228`; `credit-note-list.tsx:133`; `api/routes/billing-routes.go:48-49`; `role-data.go:36-44` |
| 3 | media | Borradores (`draft`) sin acción por fila ni filtro: solo se envían por selección múltiple; la insignia `draft` es solo texto y el filtro "pendientes" no incluye `draft`. Flujo "crear > enviar" no cierra para el usuario nuevo. | `invoice-status-badge.tsx:94`; `invoice-list.tsx:41-57` |
| 4 | media | Pantalla de NC/ND solo ofrece las facturas autorizadas entre las 100 más recientes (se piden 100 y se filtra en cliente): una factura autorizada más antigua no puede acreditarse ni debitarse desde la UI. Igual el catálogo del formulario de factura se limita a 100. | `credit-note-form.tsx:62-65`; `debit-note-form.tsx:49-52`; `invoice-form.tsx:184` |
| 5 | media | Documento `pending` sin mensaje en cola (broker caído al publicar, mensaje perdido) nunca se recupera: el sweeper solo mira `processing`/`signed`/`validated`. `Enqueue` ya lo dejó en `pending` antes de publicar y devuelve 500. | `queue.go:53-65`; `sweep.go:24-27` |
| 6 | media | `failed`/`connection_error` que agotan la escalera de reintentos (10 s, 1 min, 5 min) quedan sin reintento automático hasta que un usuario pulse reintentar; el dashboard solo cuenta `failed`+`rejected`, no `connection_error`. | `rabbitmq.go:20`; `errors.go:16-18`; `dashboard-handler.go:244-245` |
| 7 | media | `validated` se reconsulta cada 5 min (sweep) sin tope: el ADR 0001 menciona máximo 24 h para "en procesamiento", el código no lo cuenta ni alerta. Además el polling de UI se detiene a los 2 min sin aviso. | `sweep.go:13,19-39`; `invoice-list.tsx:41-43` |
| 8 | media | NC/ND no validan contra la factura: la NC acepta cualquier producto del catálogo y cantidad, sin tope por lo facturado ni por NC previas; la ND toma `TaxRate` y valores del cliente (el resto de documentos recalcula en servidor). | `credit-note-handler.go:66-115`; `debit-note-handler.go:65-79` |
| 9 | media | Las listas de NC/ND no refrescan estados `pending/processing/validated` (sin polling); el usuario ve estados viejos tras enviar. | `credit-note-list.tsx:89` (solo debounce); contraste `invoice-list.tsx:41-44` |
| 10 | media | Link "Facturación" en el hub de Ajustes se muestra con `READ_BILLING` pero la ruta `/billing/settings` exige `MANAGE_SRI_SETTINGS` (la recepcionista ve un enlace sin acceso). | `web/src/components/features/settings/admin-links.tsx:39`; `routes.tsx:~359-366` |
| 11 | baja | `GET /tenants/sri/status` sin permiso ni plan: expone RUC, razón social, dirección y estado de firma a cualquier usuario del tenant. | `api/routes/tenant-routes.go:49` |
| 12 | baja | Bulk de facturas: errores que no son firma/dirección/ya-autorizada solo se loguean y la respuesta es éxito ("encolado") aunque algunas no se encolaron. | `invoice-handler.go:270-281` |
| 13 | baja | Eliminación masiva de facturas se detiene en el primer fallo sin informar cuáles quedaron. | `invoice-list.tsx:313-316` |
| 14 | baja | Ruta del signer `POST /generate` sin llamador en el backend Go (huérfana). | `apps/sri-xml-signer/src/routes/index.ts:18`; `api/core/utils/sri-client.go:108,130,154` |
| 15 | baja | Cierre "ciego" solo en UI: `GET /cash/sessions/current` devuelve totales por método y todos los cobros, de modo que el esperado es derivable; compromiso documentado en el código. | `api/features/cash/handlers/cash-handler.go:158-163` |
| 16 | baja | "Cobrar" por fila depende de `payment_status` no nulo; un tenant que nunca abrió caja o facturas anteriores a la primera sesión no muestran el botón aunque el backend sí permite cobrar (ADR dice "—"). No hay indicación de que hay que abrir caja primero. | `invoice-columns.tsx:59`; `invoice_status.go:63-89` |
| 17 | baja | Cobrado vs facturado en Ingresos: los cobros de borradores y de facturas eliminadas siguen contando en "cobrado" pero la factura no está en "facturado". | `revenue.go:15-24,37-40` |
| 18 | baja | `IssueDate` se fija al crear el borrador; el XML y la clave de acceso toman esa fecha aunque se envíe días después *(inferido: no se verificó la tolerancia del SRI)*. | `invoice-handler.go:60`; `lifecycle.go:287-288` |
| 19 | baja | El contador no tiene `CREATE_PAYMENT` (no puede cobrar) ni `READ_REPORTS` (reportes solo admin): ¿intencional? Revisar con producto. | `role-data.go:46-50` |
| 20 | baja | Sin pantalla de gestión de la sesión de caja larga: una sesión puede quedar abierta indefinidamente (sin auto-cierre ni alerta) *(inferido: no hay worker de caja)*. | `api/features/cash` (sin `workers/`) |

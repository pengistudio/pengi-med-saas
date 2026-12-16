# Anexo: auditoría de uso y simplificación de facturación (2026-12-15)

> Anexo de [2026-12-15-facturacion-electronica-sri.md](2026-12-15-facturacion-electronica-sri.md). Informe del auditor tal cual (H = hallazgos previos de docs/flows/05, N = nuevos).

# Auditoría UX de emisión de comprobantes (solo lectura) — 2026-12-15

Alcance: apps/web billing (páginas, forms, columnas, componentes, servicios), onboarding SRI, permisos y tests. Base: docs/flows/05-facturacion-caja-reportes.md (H1-H20). "R" = reconfirmado de H#, "N" = nuevo. Rutas relativas a la raíz del repo (`apps/web/src/...` = W, `apps/api/...` = A).

---

## A. Recorrido de usuario nuevo (contador y recepcionista)

### A0. Roles (contexto que condiciona todo)
- `A/features/users/data/role-data.go:35-50`: recepcionista tiene READ/CREATE/UPDATE_BILLING + caja, **no** MANAGE_SRI_SETTINGS. Contador tiene MANAGE_SRI_SETTINGS pero no CREATE_PAYMENT ni CREATE_PATIENT. Doctor no tiene ningún permiso de billing.
- El envío al SRI exige MANAGE_SRI_SETTINGS (`A/routes/billing-routes.go:48-49` invoices, `:57` NC, `:65` ND) — el mismo permiso que editar la firma P12. Mezcla "configurar" con "operar".

### A1. Configurar emisor y firma P12 (`W/pages/billing/sri-settings.tsx`)
| # | Sev | Fricción | Evidencia |
|---|---|---|---|
| N1 | alta | **Sin checklist de readiness fuera de la página de ajustes.** `getSriStatus` solo lo consume `sri-settings.tsx:108`. El formulario de factura, la lista y el dashboard no avisan si falta firma, RUC, dirección o si la firma vence; el usuario lo descubre al enviar (fallo asíncrono). La alerta de vencimiento solo existe dentro de ajustes (`sri-settings.tsx:27-42`); el dashboard (`W/sections/dashboard/attention-strip.tsx:145-150`) no la muestra. | ver paths |
| N2 | alta | **Sin configuración de establecimiento / punto de emisión / secuencial inicial.** El contador del secuencial nace en 0 (`A/features/billing/models/credit-note.go:58-71`, mismo patrón en invoice.go y debit-note.go). Un consultorio que ya emitió con otro proveedor arranca en 000000001. El gateway trata "(ID 45) secuencial registrado" como recibido (`A/features/billing/sri-document/gateway_http.go:47-49`); luego la consulta de autorización de la clave nueva no encuentra `<autorizacion>` → `AuthorizationPending` (`gateway_http.go:70-72`) → el documento queda **"Recibido" para siempre** (`lifecycle.go:203-214`, sweep cada 5 min sin tope, H7). Agrava H7. *(Confirmado en el código; el texto exacto del SRI para ID 45 con una clave distinta es inferido.)* | ver paths |
| N3 | media | **Ambiente pruebas/producción es global del servidor** (`A/core/config/config.go:84` `SRI_ENV`, `A/features/billing/sri/services/sri-env.go:11-17`). El consultorio no puede hacer un piloto en pruebas ni ve en qué ambiente está; no hay indicador en la UI. | ver paths |
| N4 | media | RUC del emisor sin validación (13 dígitos, termina en 001, checksum) ni en cliente (`W/sections/forms/billing/sri-info-form.tsx:9` solo `min(1)`) ni en servidor (`A/features/tenants/dto/sri-info-dto.go:4` solo `required`). Un RUC mal escrito produce clave de acceso inválida y rechazo del SRI. | ver paths |
| N5 | baja | Solo existe "Dirección matriz"; no hay dirección de establecimiento (`dirEstablecimiento`), que el SRI pide cuando difiere de la matriz. "Régimen microempresas" (`sri-info-form.tsx:139-153`) está obsoleto desde RIMPE (2022); RIMPE es texto libre con un placeholder en vez de una opción (emprendedor / negocio popular) (`:130-137`). Placeholders en español sin clave i18n (`:68,74,86,135`). | ver paths |
| R(H10) | media | La única entrada a ajustes SRI es el hub de Ajustes, gateada con READ_BILLING (`W/components/features/settings/admin-links.tsx:39`), mientras la ruta exige MANAGE_SRI_SETTINGS (`W/routes/routes.tsx:359`). No hay enlace desde las pestañas de facturación (`W/components/features/billing/billing-documents-tabs.tsx:6-11`). | reconfirmado |
| N6 | baja | Firma y datos del emisor son dos formularios separados con su propio botón Guardar; "Información empresarial" solo aparece cuando ya cargó el estado (`sri-settings.tsx:156`). No hay un "paso 1/2/3" ni un estado "listo para emitir". | |

### A2. Crear la primera factura (`W/sections/forms/billing/invoice-form.tsx`)
| # | Sev | Fricción | Evidencia |
|---|---|---|---|
| N7 | alta | **El catálogo pone 15 % de IVA por defecto** (`W/sections/forms/billing/catalog-item-form.tsx:114-115`: `tax_code "2"`, `tax_percentage_code "4"`) y preselecciona ICE 3000 (`:117-118`). Los servicios de salud son tarifa 0 %: el primer servicio "Consulta" sale con IVA 15 % si el usuario no lo nota. | |
| N8 | media | Establecimiento y punto de emisión se escriben a mano en cada factura (defaults "001", `invoice-form.tsx:259-260`, inputs `:399-414`), sin validar 3 dígitos ni en cliente ni en servidor (`A/features/billing/dto/invoice-dto.go:15-16` solo `required`). Escribir "1" o "002" abre un contador nuevo desde 1 → colisión de secuencial (N2). Debería salir del tenant y ser de solo lectura. | |
| N9 | media | Forma de pago sin valor por defecto y con jerga SRI ("Sin utilización del sistema financiero"); etiquetas en español fijo, sin i18n (`W/lib/constants.ts:69-78`, usadas en `invoice-form.tsx:370-375`). La recepcionista tiene que saber que "efectivo" = código 01. | |
| N10 | media | "Nuevo paciente" navega a `/clinical/patients/create` y **pierde el formulario** (`invoice-form.tsx:465-472`); el cliente nuevo sí usa un diálogo (`:491-501`). Además el botón no se gatea por permiso: el contador no tiene CREATE_PATIENT (`role-data.go:46-50`). | |
| N11 | media | Catálogo vacío = callejón sin salida: el combobox solo dice "sin resultados" (`invoice-form.tsx:667-670`), sin "crear servicio" en línea. El precio está bloqueado (`:699`), así que no hay forma de facturar un concepto puntual. El catálogo se limita a 100 y se filtra en cliente (`:184`, R H4). | |
| N12 | media | Límite de Consumidor Final de $50 solo en el servidor (`A/features/billing/handlers/invoice-handler.go:149`); el formulario calcula el total pero el helper (`invoice-form.tsx:348-368`) no avisa. Un paciente sin documento se vuelve Consumidor Final en silencio (helper `patient_no_document`). | |
| N13 | baja | El select de IVA deshabilitado solo lista 0/12/15 (`invoice-form.tsx:717-721`); un ítem con código 5, 6, 7 o 10 (`constants.ts:33-54`) se ve en blanco. | |
| N14 | baja | El resumen no cuadra a la vista: "Subtotal" ya descuenta (`invoice-form.tsx:302-305`) y después se muestra "-Descuento" (`:770-774`), pero Total = subtotal + IVA. | |
| N15 | baja | Los ítems del catálogo se emparejan por nombre (`invoice-form.tsx:620-622`): con dos ítems del mismo nombre se toma el primero. | |
| N16 | media | **No se puede facturar desde la consulta ni desde la cita.** Ningún formulario de billing lee `useSearchParams` (solo `invoice-list.tsx:70` para el filtro). La agenda solo enlaza a la ficha clínica (`W/sections/dashboard/today-agenda.tsx:222`). El modelo Invoice no tiene appointment_id ni medical_record_id (`A/features/billing/models/invoice.go`). No hay prefill del paciente como comprador. | |

### A3. Enviar al SRI
| # | Sev | Fricción | Evidencia |
|---|---|---|---|
| R(H2) | **crítica para el objetivo** | La recepcionista crea y cobra, pero **no puede enviar**: el botón "Procesar seleccionadas" se gatea con CREATE_BILLING (`W/pages/billing/invoice-list.tsx:221-222`) y el backend exige MANAGE_SRI_SETTINGS (`billing-routes.go:48-49`) → 403. El reintento por fila siempre recibe `onRetry` (`W/sections/columns/billing/invoice-columns.tsx:211`). En NC/ND el botón sí usa MANAGE_SRI_SETTINGS (`credit-note-list.tsx:131-133`): es inconsistente. | reconfirmado |
| R(H3)+N17 | alta | **Crear ≠ enviar.** Al guardar se abre el diálogo de cobro o se vuelve a la lista (`invoice-form.tsx:215-226`); nunca se ofrece "Guardar y enviar al SRI". El borrador no tiene acción por fila (badge `outline` genérico, `W/components/custom/billing/invoice-status-badge.tsx:94-99`) y el filtro no incluye `draft` (`invoice-list.tsx:45-57`). Para enviar uno hay que marcar el checkbox y usar la acción masiva. | |
| N18 | baja | El envío masivo de NC/ND hace una llamada por documento, cada una con su toast (`W/pages/billing/credit-note-list.tsx:181-189`, idéntico en ND); facturas usan el endpoint batch (`invoice-list.tsx:319-330`). | |
| R(H12/H13) | baja | Batch: los errores parciales se reportan como éxito; el borrado masivo se corta en el primer fallo (`invoice-list.tsx:310-316`). | reconfirmado |

### A4. Ver estado
| # | Sev | Fricción | Evidencia |
|---|---|---|---|
| N19 | alta | **Errores del SRI no se traducen a una acción.** Las devoluciones y NO AUTORIZADO se guardan con un código genérico (`billing.sri_document.error.returned` / `not_authorized`, `A/features/billing/sri-document/errors.go:22-38`, `lifecycle.go:183,219`) y el motivo crudo del SRI se ve como texto secundario (`invoice-status-badge.tsx:147-155`). No hay un mapeo identificador → acción (p. ej. 35 estructura, 39 firma, 45 secuencial, 56 establecimiento cerrado, 65 fecha extemporánea, identificación del comprador inválida). Los mensajes dicen "en Configuración" sin enlace (`messages_es.json`: `billing.sri_document.error.missing_signature`, `billing.sri.error.missing_address`, `billing.sri.error.signature_expired`). `signature.error.unavailable` es un problema de ops que el usuario no puede resolver. | |
| N20 | baja | El texto `billing.sri_document.error.connection` promete "se reintentará automáticamente", pero la escalera se agota (R H6). Género inconsistente: "Autorizada" vs "No autorizado". "Fallido" y "Firmado" son estados técnicos que se exponen sin explicar. | |
| R(H7/H9) | media | El polling de facturas se detiene a los 2 min sin aviso (`invoice-list.tsx:41-43,146`); NC/ND no hacen polling (`credit-note-list.tsx`, solo debounce). | reconfirmado |
| N21 | media | **No hay vista de detalle** de factura, NC ni ND (no hay ruta `/billing/:id` en `W/routes/routes.tsx:335-460`): después de crear no se pueden ver los ítems, la clave de acceso ni la fecha de autorización, salvo descargando el RIDE. | |

### A5. RIDE / XML / correo
- Funciona solo en `authorized` (`W/components/custom/billing/sri-document-downloads.tsx:33`, `sri-document-email.tsx:41`). El correo se gatea con UPDATE_BILLING en UI (`sri-document-email.tsx:185-190`) y en el backend (`billing-routes.go:52`): es consistente.
- No hay envío automático de correo al autorizar visible para el usuario (la columna "Correo" indica estado, `invoice-columns.tsx:233-239`). *(No se verificó si el backend lo envía solo.)*

### A6. Nota de crédito
| # | Sev | Fricción | Evidencia |
|---|---|---|---|
| R(H4) | media | Solo se ofrecen las facturas autorizadas entre las 100 más recientes (`W/sections/forms/billing/credit-note-form.tsx:62-65`). | reconfirmado |
| N22 | media | Elegir la factura **no precarga sus ítems**: hay que volver a armar las líneas desde el catálogo (`credit-note-form.tsx:183-260`), sin tope (R H8). No hay acción "Emitir nota de crédito" en la fila de la factura ni prefill por `?invoice_id=`. | |
| N23 | baja | Después de crear una NC/ND vuelve a la lista (`credit-note-form.tsx:92`, `debit-note-form.tsx:78`) sin enviarla: el mismo problema crear≠enviar. | |

---

## B. Validación de cédula/RUC en el cliente vs. servidor

| Campo | Cliente | Servidor | ¿Coinciden? |
|---|---|---|---|
| Identificación del cliente (Customer) | `W/sections/forms/billing/customer-form.tsx:17-21`: solo `trim().min(1)` | `A/features/billing/sri/services/buyer-identification.go:175-201` (`ValidateCustomerIdentification`): 10 dígitos → `ecid.ValidCedula` (provincia 01-24/30, tercer dígito <6, módulo 10); 13 dígitos → termina en 001 (sin checksum); otro → ≤20 caracteres sin espacios; rechaza 9999999999999 | **No.** El cliente no valida nada; el error llega como toast del servidor. |
| Documento del paciente | `W/sections/forms/clinical/patient-create-form.tsx:39-42`: exactamente 10 caracteres, mensajes en español fijo (viola i18n), sin checksum; bloquea pasaportes | `A/features/clinical/dto/patient-dto.go:9`: solo `required` | **No.** Un documento de 10 caracteres inválido se guarda; en la factura se clasifica como cédula "05" sin checksum (`buyer-identification.go:40-45`) → rechazo del SRI *(inferido)*. Los pacientes extranjeros no se pueden registrar con pasaporte. |
| RUC del emisor | `sri-info-form.tsx:9`: `min(1)` | `sri-info-dto.go:4`: `required` | Coinciden en no validar nada (N4). |
| Portal (paciente nuevo) | `apps/portal/src/lib/new-patient-flow.ts:29-44` `isValidCedula` | `A/core/ecid/ecid.go:9-39` | **Sí**: misma regla, verificada línea por línea. |

Recomendación (sin duplicar): mover `isValidCedula` + `isValidPassport` + `normalizeDocument` de `apps/portal/src/lib/new-patient-flow.ts` a `@pengi/shared` (ya lo usarían dos apps), agregar `isValidRuc` (13 dígitos + 001 + cédula/sociedad de los primeros 10 si se quiere el checksum) que replique `ValidateCustomerIdentification`, y usarlas en customer-form, patient-create-form y sri-info-form. El servidor sigue siendo la fuente de verdad; ya existe `ecid_test.go` para usar como casos espejo.

---

## C. Candidatos de simplificación

| # | Candidato | Evidencia | Impacto | Riesgo | Esfuerzo |
|---|---|---|---|---|---|
| C1 | Página genérica `SriDocumentListPage` para NC/ND | `W/pages/billing/credit-note-list.tsx` y `debit-note-list.tsx` son **idénticos** tras sustituir el nombre (diff vacío); 194 líneas cada uno | Arreglar H9 (polling) y H2 una sola vez | bajo | S |
| C2 | Fábrica de columnas común para los 3 documentos | `credit-note-columns.tsx` vs `debit-note-columns.tsx`: ~15 líneas de diferencia (columna "motivo", fileBase); `invoice-columns.tsx` repite estado/correo/descargas | M | bajo | S-M |
| C3 | Quitar `DownloadRideButton` y pasar `downloadRide` a `SriDocumentDownloads` | `invoice-columns.tsx:22-47` duplica `sri-document-downloads.tsx:37-45`; `downloadInvoiceRide` tiene un `force` sin uso (`W/api/billing-service.ts:265-275`) y podría ser `downloadSriDocumentFile("invoices", id, "ride")` (`:280-288`) | S | bajo | S |
| C4 | Store muerto | `W/store/billing-store.ts` (`useBillingStore`, persistido en sessionStorage) no tiene ningún consumidor en web ni en backoffice (grep `useBillingStore\|cleanBilling\|billing-storage`) | limpieza | nulo | S |
| C5 | Editor de líneas compartido (factura/NC) | `invoice-form.tsx:300-315,576-790` vs `credit-note-form.tsx:150-170` + líneas: mismo grid `lg:grid-cols-[1fr_3fr_2fr_2fr_2fr_2fr_1fr]`, mismo combobox de catálogo, mismo resumen (y el mismo bug N14) | M (corrige N13/N14/N15 una vez) | medio (forms con RHF `any`) | M |
| C6 | Filtros de estado + `rowClassName` + polling como hook `useSriDocumentList` | `invoice-list.tsx:40-57,130-153,292-299`, duplicado en NC/ND | M | bajo | S-M |
| C7 | Servicios: `process*SRI`, `getAll*`, `send*Email` por documento | `billing-service.ts:239-251,339-419,323-331`: el patrón por `SriDocumentPath` ya existe para descargas (`:277-303`); extenderlo | S | bajo | S |
| C8 | Flujo "Guardar y enviar" | `invoice-form.tsx:215-226` + permiso separado "EMIT_SRI_DOCUMENT" (o mover process a CREATE_BILLING) en `billing-routes.go:48-49,57,65` | **alto** (cierra H2+H3) | medio (permisos/planes, catálogo baseline, migración) | M |
| C9 | Una sola lista "Comprobantes" con tipo como filtro | las 3 listas + `billing-documents-tabs.tsx` | M | medio (endpoints separados; requiere un endpoint unión o 3 fetch) | L — baja prioridad frente a C1/C6 |
| C10 | Establecimiento/punto de emisión desde la configuración del tenant | `invoice-form.tsx:388-417` se va del formulario | M (quita una tarjeta entera, evita N2/N8) | medio (modelo tenant + migración) | M |

---

## D. Tests existentes de billing

- **e2e** `apps/web/e2e/invoices.spec.ts` (85 líneas): 3 tests de humo con `if (visible)`; el de "crear" afirma `expect(isFormVisible || true)` (`:81`) → **siempre pasa, cobertura nula**.
- **e2e** `apps/web/e2e/cash.spec.ts:132-152`: crea una factura (paciente + efectivo + "Consulta") y la cobra; **no la envía al SRI**. Se salta sin E2E_USERNAME/PASSWORD/PATIENT_NAME (`:157-160`).
- **e2e** `multi-tenant.spec.ts` toca billing solo para aislamiento.
- **Vitest (web)**: ningún test de invoice-form, credit/debit-note-form, invoice-status-badge, sri-settings ni sri-document-downloads/email. Solo `app-shell.test.tsx:423-428` (acciones de nav por rol), `cash-payment-dialog.test.tsx`, `page-title.test.ts`, `reports-tabs.test.tsx`.
- **Go**: buena cobertura del backend (`sri-document/*_test.go`: lifecycle, gateway_http, kinds, buyer_snapshot, missing_address, signature_expiry, sri_password, authorized_xml, email; handlers invoice/credit/debit/customer/sri_document_*).

**Faltan (camino feliz de emisión):**
1. Vitest de `InvoiceStatusBadge`: draft/transitorio/error con `errorCode` traducido y reintento visible solo con permiso.
2. Vitest de `InvoiceForm`: catálogo prellena precio/IVA, Consumidor Final >$50, payload solo con product_id/qty/discount.
3. Test de permisos UI vs. backend (H2): "Procesar" oculto sin MANAGE_SRI_SETTINGS (o con el permiso nuevo).
4. e2e con el signer/SRI simulado: crear → enviar → polling a `authorized` → descargar RIDE/XML → enviar correo → NC sobre esa factura. Hoy requiere el SRI de pruebas real; conviene un modo fake del gateway (`sri-document` ya tiene la interfaz `Gateway`) para CI.
5. Vitest de `SriSettingsPage`: los estados de firma (sin configurar / por vencer / vencida) y el aviso de dirección faltante.

---

## Priorización sugerida (para "emitir fácil y al 100 %")
1. H2 + crear≠enviar (C8): permiso de emisión para la recepcionista + "Guardar y enviar" + acción por fila en borradores.
2. Readiness (N1, N2, N3, N4, N10/C10): checklist "Listo para facturar" (firma vigente, RUC válido, dirección, establecimiento/punto, secuencial inicial, ambiente) visible en la lista y el formulario; bloquear "enviar" con un enlace a ajustes.
3. IVA 0 % por defecto en el catálogo (N7) y forma de pago por defecto "Efectivo" con etiquetas i18n (N9).
4. Errores accionables (N19): mapear los identificadores del SRI → clave i18n + botón "Ir a configuración".
5. Facturar desde la cita/consulta con prefill (N16) y NC desde la fila de la factura con ítems precargados (N22).
6. Simplificación C1/C3/C4/C6 (S, riesgo bajo) antes de tocar las listas por H9.

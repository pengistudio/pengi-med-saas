# Revisión de copy 08: facturación, caja, reportes, suscripción y backoffice

> **Regla vigente:** Todo el texto en español usa usted (personal y pacientes), sin asumir género. Las plantillas registradas en Meta no se modifican. Las menciones a "tú" en este informe describen el estado previo a esa decisión.

Alcance: claves `billing`, `cash`, `reports`, `tax`, `backoffice`, `backoffice_user`, `privacy`, `plan`, `subscription` y códigos `E-BILL/CASH/REPORTS/BO/ANN/PLAN-*` de `messages_es.json`, más las plantillas RIDE (`apps/api/features/billing/templates/*.html`). Revisión solo lectura.

## Resumen

- Claves revisadas: 1190 (backoffice 411, billing 310, cash 189, reports 111, subscription 79, privacy 14, plan 4, backoffice_user 2, tax 1, más códigos E-*). Plantillas RIDE: 3.
- Hallazgos: 41 filas (alta 11, media 17, baja 13). Por tipo: tratamiento tú/usted 6, terminología 11, errores (jerga, culpa, sin acción) 9, ortografía/estilo (Title Case, anglicismos) 8, claridad 4, paridad/duplicados 3.
- Tratamiento dominante: **tú** en toda la UI del personal (`Selecciona`, `Tu suscripción`, `Ingresa`). El **usted** aparece en `billing` (formularios de catálogo y establecimiento) y en `privacy.section.legal.desc`. Las pantallas de caja, reportes y backoffice son consistentes en tú.
- Lo que lee el paciente en este alcance: solo el correo del comprobante (`billing.document.email.*`) y el RIDE/PDF. El correo va en tú; por la regla provisional debería ir en usted (ver hallazgos).
- Mensaje general: caja y reportes están bien redactados; el problema grande es el bloque `billing.invoice.error.*` heredado (jerga técnica) y el Title Case masivo en billing/backoffice/subscription.

## Glosario propuesto

| Canónico | Variantes encontradas (keys) |
|---|---|
| comprobante (electrónico) para el genérico; factura / nota de crédito / nota de débito para el tipo | "documento" (`billing.sri.status`, `billing.invoice.column.document`, `billing.status.failed.detail.unknown` "el documento", `billing.status.connection_error.detail.unknown`), "comprobante" (`billing.document.*`) |
| correo electrónico | "correo" (`billing.document.email.column`, `billing.customer.column.email`, `backoffice.company_users.col.email`), "email" (`billing.sri.*` en en), "correo electrónico" (formularios) |
| enlace | "link" (`backoffice.company_users.password_reset.*`, `backoffice.onboarding.access.*`, `backoffice.companies.register_link.*`, `backoffice.company.register_token.success`, `backoffice.user.password_reset_link.success`), "enlace" (`backoffice.companies.signup_link.*`, `backoffice.announcements.col.action_url`) |
| cliente = comprador al que se factura; paciente = persona atendida | `billing.invoice.column.name` ("Paciente" para una columna que puede ser cliente o consumidor final), `billing.invoice.client.title` "Cliente y Pago", `billing.invoice.final_consumer` vs `billing.invoice.bill_to.final` |
| Consumidor final (mayúscula solo inicial) | "Consumidor Final" (`billing.invoice.final_consumer`, `billing.invoice.bill_to.helper.*`, `billing.invoice.error.final_consumer_limit`), "Consumidor final" (`reports.final_consumer`, `billing.invoice.bill_to.final`) |
| forma de pago | "método de pago" (`billing.invoice.payment.method`, `cash.payment.method`, `cash.summary.by_method`, `reports.revenue.by_method`), "forma de pago" (`reports.col.method`, `reports.section.by_method`, `cash.payment.error.invalid_method`, RIDE) |
| Cobro / cobrar (dinero recibido) | "pago" (`subscription.payments.*`, `backoffice.payment.*` son pagos de suscripción: se mantiene, pero no mezclar con "cobro" en caja) |
| empresa (backoffice) / clínica | "Empresa" en backoffice, "Clínica" en `backoffice.dashboard.stat.total_companies`, `backoffice.ai.usage.clinic`, "Tenant" en `backoffice.companies.col.tenant`, "consultorio" en `reports.page.description` y `backoffice.plans.limits.max_offices`. Elegir "clínica" (cara al cliente) y evitar "tenant" |
| Funcionalidad / módulo | "Feature(s)" (`backoffice.nav.features`, `backoffice.features.*`, `backoffice.plans.col.features`, `backoffice.plans.col.enabled_features`), "funcionalidad" (`E-BO-005`, `subscription.error.feature_not_included`), "módulos" (`backoffice.plans.enabled_features.description`) |
| cita | "Agendada" (`reports.appointments.status.scheduled`) vs "Programada" (`reports.appt_status.scheduled`); "No asistió" vs "Tasa de inasistencia"/"Tasa de no asistencia" (`reports.appointments.no_show_rate` vs `reports.col.no_show_rate`) |
| N.º | "No." (RIDE), "N.º" (`billing.document.email.summary`, `cash.payment.reference.placeholder`), "Nº" (`billing.sri.info.special_contributor_number.label`, `...withholding_agent.label`), "N.°" (`privacy.section.legal.desc`) |
| Período | "Período" (`reports.col.period`) vs "Periodo" no aparece; ok. Mantener "Período" con tilde |
| Cobrado / Por cobrar | consistente en reportes; "Saldo pendiente" (`cash.payment.balance`) vs "Queda por cobrar" (`cash.payment.remaining`): unificar "Saldo pendiente" |

## Hallazgos

### Facturación: errores heredados (alta)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Alta | `billing.invoice.error.rabbitmq_failed` | Error de conexión con el broker de mensajes. | No se pudo enviar la factura a procesamiento. Inténtalo de nuevo en unos minutos. | Jerga técnica ("broker"), sin acción. |
| Alta | `billing.invoice.error.encode_failed` | Error al codificar el payload de la factura. | No se pudo preparar la factura para enviarla. Inténtalo de nuevo; si persiste, contacta a soporte. | "payload"/"codificar" visible al usuario. |
| Alta | `billing.invoice.error.enqueue_failed` | Error al encolar el trabajo de procesamiento. | No se pudo poner la factura en cola de procesamiento. Inténtalo de nuevo. | Jerga ("encolar", "trabajo"). |
| Alta | `billing.invoice.error.tenant_not_found` | No se encontró el contexto del tenant. | No se pudo identificar tu clínica. Cierra sesión, vuelve a entrar e inténtalo de nuevo. | "tenant"/"contexto" es jerga interna. |
| Alta | `billing.invoice.error.invalid_payload` | Datos de solicitud inválidos. | Revisa los datos de la factura e inténtalo de nuevo. | "payload"/"solicitud" y sin acción. |
| Alta | `E-BILL-001` | Solicitud de facturación inválida | Revisa los datos de la factura e inténtalo de nuevo. | Sin acción. |
| Alta | `E-BILL-004`, `billing.invoice.error.create_failed`, `E-BILL-007`, `billing.credit_note.error.create_failed`, `E-BILL-010`, `billing.debit_note.error.create_failed`, `billing.invoice.error.delete_failed`, `billing.invoices.error.fetch_failed`, `billing.credit_notes.error.fetch_failed`, `billing.debit_notes.error.fetch_failed`, `E-BILL-012`, `billing.invoice.error.ride_generate_failed`, `subscription.plans.fetch.error`, `backoffice.payment.fetch.error`, `backoffice.companies.signup_link.error`, `backoffice.company.users.*` | "Error al crear la factura", "Error al obtener las facturas", "Error al generar el PDF del RIDE", etc. | Patrón "No se pudo {acción}. Inténtalo de nuevo." (ej. "No se pudo crear la factura. Inténtalo de nuevo.") Ya usado en `E-BO-002`..`004`. | Prefijo "Error al…" redundante y sin acción; inconsistente con `E-BO-*` y `cash.*`. |
| Alta | `billing.invoice.error.invalid_id` | ID de factura inválido. | No se encontró la factura. Actualiza la página e inténtalo de nuevo. | "ID" visible. |
| Alta | `backoffice.webhook.body.read.error`, `backoffice.webhook.payload.invalid`, `backoffice.payment.request.invalid` | Error al leer el cuerpo de la solicitud / Payload del webhook inválido / Solicitud inválida | Solo los ve el proveedor de pagos, no una persona: dejar o marcar como técnico; si llegan a UI: "No se pudo procesar la notificación de pago." | Jerga ("payload", "webhook"); baja prioridad si no se muestran. |
| Alta | `billing.status.failed.detail.unknown` | El SRI rechazó el documento pero no se registró el motivo. | El SRI no devolvió el motivo. Reintenta; si se repite, revisa el comprobante en el portal del SRI. | Contradice la semántica de "rechazado" (en el SRI es NO AUTORIZADO / devuelto) y no dice qué hacer. |
| Alta | `E-PLAN-001`/`plan.limit.users` vs `plan.limit.patients` | "Has alcanzado..." vs "Alcanzaste..." (plan.limit.* usa "Has alcanzado el límite de usuarios permitidos en tu plan." sin acción; E-PLAN-* sí la tiene) | Unificar en: "Alcanzaste el límite de usuarios de tu plan. Mejora tu plan para agregar más." | Dos versiones del mismo mensaje; la de `plan.limit.*` carece de acción. (Voseo "Alcanzaste" es pretérito, correcto en es-EC.) |

### Terminología fiscal y RIDE (alta/media)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Alta | RIDE `credit_note_ride_template.html` y `debit_note_ride_template.html` | "NÚMERO DE AUTORIZACIÓN:" mostrando `.AccessKey` | Rotular "CLAVE DE ACCESO" o mostrar ambos (número de autorización y clave de acceso) como en el RIDE oficial. La factura dice "Clave de Acceso:" | Mismo dato con dos nombres entre RIDE; el SRI distingue número de autorización y clave de acceso (coinciden en autorización en línea, pero el RIDE debe rotular ambos). |
| Alta | RIDE `invoice_ride_template.html` | `<p>Obligado a llevar contabilidad</p>` fijo | `Obligado a llevar contabilidad: {{SI/NO}}` según `billing.sri.info.accounting_obliged` | Texto fijo afirma que el emisor siempre está obligado; es un dato fiscal incorrecto si no lo está. |
| Media | RIDE (3 plantillas) | "No. {{...}}", "Contribuyente Especial No. ...", "Fecha Autorización", "Fecha Emisión", "Cant.", "P. Unitario", "Datos del Cliente", "Información Adicional", "Razón Social / Nombres" | "N.º", "Contribuyente especial N.º", "Fecha de autorización", "Fecha de emisión", "Cant.", "P. unitario", "Datos del cliente", "Información adicional" (sentence case; mantener MAYÚSCULAS solo en el título FACTURA/NOTA DE CRÉDITO/NOTA DE DÉBITO) | Title Case y "No." vs "N.º". Los rótulos del RIDE oficial del SRI son aceptables; priorizar consistencia interna. |
| Media | RIDE | `alt="Barcode"`, `alt="Logo"` | `alt="Código de barras de la clave de acceso"`, `alt="Logo del emisor"` | Inglés en plantilla en español. |
| Media | `billing.status.rejected` / `billing.filter.failed` / `billing.status.failed` | "No autorizado" vs "Fallido(s)" y `billing.status.failed.detail.title` "Motivo del fallo"; `billing.status.rejected.detail.title` "Motivo del rechazo" | Mantener "No autorizado" (SRI) y "Motivo de no autorización"; "Fallido" solo para errores propios del sistema: "Con error" | "Rechazo/rechazó" no es el término del SRI (NO AUTORIZADO, devuelta). Alinear con `billing.sri_document.error.returned` ("El SRI devolvió el comprobante"). |
| Media | `billing.status.validated` | Validada | Recibida | En el SRI el estado intermedio es "RECIBIDA" (CLAUDE.md: validated = recibido). "Validada" no existe para el SRI. |
| Media | `billing.sri.status.unconfigured_desc` | Por favor, suba su archivo .p12 para poder facturar. | Sube tu archivo .p12 para poder facturar. | Usted + "Por favor" en una pantalla de tú. |
| Media | `billing.sri.info.tax_id.label` | RUC | RUC | OK; solo se anota que `billing.customer.form.identification` usa "cédula, RUC o pasaporte": falta "Cédula" con mayúscula inicial no necesaria; ok. |
| Media | `billing.sri.info.rimpe_taxpayer.label` / `billing.sri.info.microenterprise_regime.label` | Leyenda RIMPE / Acogido al régimen de microempresas | "Contribuyente RIMPE (leyenda en el RIDE)" / "Régimen de microempresas" | Claridad: el usuario no sabe qué se imprime. |
| Media | `billing.invoice.final_consumer.desc` | Generar factura sin datos (9999999999999) | Factura a consumidor final (identificación 9999999999999) | "sin datos" es impreciso; el consumidor final se identifica con ese RUC genérico. |
| Media | `billing.invoice.error.final_consumer_limit` | Una factura a Consumidor Final no puede superar los 50 USD. | Una factura a consumidor final no puede superar 50 USD. Elige un paciente o cliente para identificar al comprador. | Mayúsculas; y "Selecciona" vs `billing.invoice.bill_to.helper.final`. Alinear con "Elige/Selecciona" (usar Selecciona). |
| Media | `billing.credit_note.invoice` | Factura a corregir/anular | Factura que se modifica | El RIDE y el SRI usan "comprobante que se modifica"; "anular" no es un efecto exacto de una nota de crédito (puede ser parcial). |
| Media | `billing.sri.signature.description` | …emitir comprobantes autorizados. | …emitir comprobantes electrónicos. | Emites comprobantes; el SRI es quien los autoriza. |
| Baja | `billing.invoice.item.default.description` | Consulta Médica | Consulta médica | Title Case. |

### Tú/usted dentro de una misma pantalla (media)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `billing.invoice.establishment.desc` | Configure los datos de emisión para el SRI. | Configura los datos de emisión para el SRI. | Usted en pantalla de tú (vecinas: `billing.invoice.client.desc` "Seleccione"). |
| Media | `billing.invoice.client.desc` | Seleccione el paciente y las condiciones de crédito. | Selecciona el paciente y las condiciones de crédito. | Ídem. |
| Media | `billing.sri.company_info.description` | Configure los detalles de facturación como RUC y razón social. | Configura los datos de facturación, como el RUC y la razón social. | Ídem; "detalles" calco de details. |
| Media | `billing.catalog-item.form.create.description`, `billing.catalog-item.form.edit.description`, `billing.invoice.item.combobox.placeholder`, `billing.catalog-item.form.tax.code.placeholder`, `billing.catalog-item.form.tax.percentage.placeholder`, `billing.catalog-item.form.ice.tax.code.placeholder`, `billing.catalog-item.form.ice.tax.percentage.placeholder` | "Llene", "Modifique", "Escriba o seleccione...", "Seleccione impuesto/porcentaje/código" | "Completa", "Modifica", "Escribe o selecciona...", "Selecciona impuesto/porcentaje/código" | Usted en una zona de tú (`billing.credit_note.*`, `cash.*` usan tú). |
| Media | `backoffice.users.second_factor.description` | Si perdió su app de autenticación y sus códigos de recuperación, restablécelo para que configure uno nuevo. | Si perdió... → "Si esta persona perdió su app de autenticación y sus códigos de recuperación, restablécelo para que configure uno nuevo." | Mezcla 3.ª persona y tú; `backoffice.users.reset_two_factor.description` usa tercera persona ("Sin otro factor, deberá…") (correcto, describe a otro usuario). Aclarar el sujeto. |
| Baja | `privacy.section.legal.desc` | …puede contactarnos a… | Mantener usted (texto legal, lo lee el visitante) pero `privacy.section.contact.desc` usa tú ("puedes contactarnos"). Unificar: la política de privacidad pública va en usted completo. | Mezcla dentro de la misma página `privacy.*`. |
| Baja | `billing.document.email.intro`, `.attachments`, `.footer`, `.summary` | "te envía tu comprobante…", "consérvalo", "Puedes verificar" | "le envía su comprobante electrónico…", "consérvelo", "Puede verificar" | Lo lee el comprador (paciente o cliente externo): usted por la regla provisional. Los asuntos y `billing.document.email.error.*` (los lee el personal) quedan en tú. |

### Backoffice: anglicismos y estilo (media/baja)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | Patrón "Feature(s)" | `backoffice.nav.features`, `backoffice.features.title`, `.create` "Nuevo Feature", `.list.title`, `.empty` "No hay features registrados.", `.col.name.placeholder`, `.create.title`, `.edit.title`, `backoffice.feature.*.success` ("Feature creado exitosamente"), `backoffice.plans.col.features`, `backoffice.plans.col.enabled_features`, `backoffice.dashboard.stat.total_features` | "Funcionalidad(es)" ("Nueva funcionalidad", "Funcionalidades habilitadas") | Anglicismo, género inconsistente ("Nuevo Feature"); `E-BO-005` ya dice "Funcionalidad". |
| Media | Patrón "link" | `backoffice.company_users.password_reset.*`, `backoffice.companies.register_link.*`, `backoffice.onboarding.access.*`, `backoffice.company.register_token.success`, `backoffice.user.password_reset_link.success`, `backoffice.company.signup_token.success` ("Token de registro generado") | "enlace" y "Enlace de registro generado correctamente"; evitar "Token" | Anglicismo; "token" visible; coexiste "enlace" (`backoffice.companies.signup_link.*`). |
| Media | `backoffice.companies.col.tenant`, `backoffice.plans.col.tier`, `backoffice.plans.tier.hint` ("orden de upgrade y downgrade") | Tenant / Tier / upgrade y downgrade | "Clínica" (o "Espacio") / "Nivel" / "Define el orden para subir o bajar de plan." | Jerga interna; el operador del backoffice es de la empresa pero conviene español. |
| Media | `backoffice.ai.reasoning_effort`, `.hint` | Reasoning effort | "Esfuerzo de razonamiento" (o conservar el término del proveedor entre paréntesis) | Anglicismo; aceptable si el campo es el nombre del parámetro API: dejar entre comillas. |
| Media | `backoffice.ai.settings.encryption_key_missing`, `backoffice.ai.encryption_missing` | …falta AI_ENCRYPTION_KEY en el servidor | "No se puede guardar la clave: el servidor no tiene configurada la clave de cifrado. Avisa a soporte técnico." | Nombre de variable de entorno en copy; aceptable en backoffice interno (baja). |
| Media | `backoffice.announcements.col.action_url.description` | Ruta de la app (/billing) o enlace https:// que se abre al hacer clic. | Correcto ("clic"). Sin cambio. | (Se anota como bueno para evitar "click"; no cuenta como hallazgo.) |
| Baja | `subscription.plans.upgrade_btn` / `downgrade_btn` / `switch_btn` | Actualizar plan / Cambiar al renovar / Cambiar plan | "Mejorar plan" / "Cambiar al renovar" / "Cambiar de plan" | `E-PLAN-*` dice "Mejora tu plan"; unificar "Mejorar". |
| Baja | `backoffice.users.passkeys.count.*`, `backoffice.company_users.two_factor.badge`, `backoffice.users.two_factor.on/off` | 2FA activa / passkey(s) | "Verificación en dos pasos activa"/"inactiva"; passkey es aceptable si se mantiene en todo el producto; en los mensajes largos ya se usa "verificación en dos pasos" y "segundo factor": elegir "verificación en dos pasos" y usar 2FA solo en badges. | Tres términos (2FA, verificación en dos pasos, segundo factor) para lo mismo. |
| Baja | `backoffice.login.button` | Iniciar Sesión Segura | Iniciar sesión | Title Case; "segura" es publicitario. |
| Baja | `backoffice.login.username` | Usuario de red | Usuario | "de red" no corresponde (es usuario del backoffice). |
| Baja | `backoffice.login.subtitle` | Área de administración exclusiva para operadores de Gentoo. | Sin cambio (ok). | — |
| Baja | `backoffice.onboarding.access.title` | ¡Empresa creada! | Empresa creada | Exclamación innecesaria en un panel administrativo. |

### Suscripción y privacidad (media/baja)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `subscription.grace.banner` + `.days_remaining` | "Tu suscripción ha vencido. Período de gracia:" + "días restantes." | Una sola clave con placeholder `{count}` y `.one/.other`: "Tu suscripción venció. Te quedan {count} días de gracia." | Frase partida en dos claves: imposible concordar número ("1 días restantes") y rompe en inglés. |
| Media | `subscription.card.days_left` / `backoffice.dashboard.expiring.days` | "días restantes" / "días" | Usar `.one/.other` | Sin pluralización ("1 días"). |
| Media | `backoffice.linking.selected` | seleccionados | "{count} seleccionados" con `.one/.other` | Fragmento sin contexto. |
| Media | `backoffice.companies.signup_link.generating` / `subscription.card.paying` / `subscription.plans.upgrading` | Generando enlace... / Procesando... | "Generando enlace…" con la elipsis tipográfica o "..." consistente; hoy mezcla "..." y "…". | Puntuación consistente. |
| Media | `subscription.page.title`, `subscription.payments.title`, `backoffice.onboarding.company.title`, `backoffice.companies.col.trade_name`, etc. | "Mi Suscripción", "Historial de Pagos", "Datos de la Empresa", "Nombre Comercial", "Razón Social", "Panel de Control", "Mi Cuenta", "Cerrar Sesión", "Listado de Empresas", "Equipo Interno", "Items de Factura", "Agregar Item", "Guardar Factura", "Crear Producto/Servicio", "Tipo de Impuesto", "Fecha de Creación" | Estilo oración: "Mi suscripción", "Historial de pagos", "Datos de la empresa", "Nombre comercial", "Razón social", "Panel de control", "Mi cuenta", "Cerrar sesión", "Listado de empresas", "Equipo interno", "Ítems de factura", "Agregar ítem", ... | Title Case masivo en billing (~60), backoffice (~80) y subscription (~10); el catálogo mezcla con sentence case de cash y reports. Corregir también "Items"/"Item" → "Ítems"/"Ítem". |
| Media | `billing.invoice.item.description.placeholder` etc. | "Descripción del ítem..." junto a "Items de Factura" | "Ítem" con tilde en todo | Mezcla "Item"/"ítem". |
| Media | `privacy.section.processor.desc` | …eres redirigido al entorno seguro de dLocal… | …se te redirige al entorno seguro de dLocal… | Estilo: preferir pasiva refleja. (Baja.) |
| Baja | `privacy.page.subtitle` | Última actualización: mayo 2026 | Revisar: puede estar desactualizada (hoy es diciembre 2026). | Dato probablemente vencido. |
| Baja | `privacy.section.legal.desc` | Este sitio web es administrado por [nombre] identificado con cédula N.° 0951253269 | Revisar con el titular: expone una cédula personal en una política pública. Posible dato sensible; confirmar que es intencional. | Privacidad/dato personal en texto público. |
| Baja | `subscription.privacy.modal.encryption_title` | Cifrado de extremo a extremo | Cifrado en tránsito (TLS) | TLS no es cifrado de extremo a extremo: afirmación técnicamente imprecisa. |
| Baja | `subscription.privacy.trigger` | Pagos seguros · Política de privacidad | Pagos seguros y política de privacidad | Estilo. |

### Caja (baja/media)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `E-CASH-009`, `cash.payment.error.void_outside_session` | "Solo se pueden anular cobros de la sesión abierta: registra una devolución." vs "El cobro es de una caja ya cerrada: registra una devolución." | Usar la segunda en ambos | Mismo error, dos textos; "sesión" vs "caja". |
| Media | Sesión/caja | `E-CASH-001..004`, `cash.session.*` hablan de "sesión de caja"; UI dice "Caja abierta/cerrada" y "Cajas cerradas" | Canónico: "caja" para la UI, "sesión de caja" solo en errores técnicos | Dos términos para la misma entidad. |
| Media | `cash.payment.remaining` / `cash.payment.balance` | Queda por cobrar / Saldo pendiente | Saldo pendiente (antes) y "Saldo restante" (después) | Ver glosario. |
| Media | `E-CASH-015`, `cash.error.internal` | "Error interno de caja." / "No se pudo completar la operación de caja." | "No se pudo completar la operación de caja. Inténtalo de nuevo." | "Error interno" es jerga; falta acción. Igual `E-REPORTS-004`/`reports.error.internal`. |
| Media | `E-CASH-012` / `E-CASH-006` / `E-CASH-013` | Datos de caja inválidos. / Los cobros superan el total de la factura. / Factura no encontrada. | "Revisa los datos e inténtalo de nuevo." / "Los cobros superan el saldo de la factura." (como `cash.payment.error.overpayment`) / sin cambio | Mismo error con "total" en un lado y "saldo" en el otro. |
| Baja | `cash.summary.method_count.one/other` | {method} ({count} cobro) | OK | — |
| Baja | `cash.session.stale.badge` | Más de 24 h | Más de 24 horas | Abreviatura innecesaria. |
| Baja | `cash.method.other`, `reports.method.other` | Otros | Otro | Concordancia con "método/forma de pago" (singular). |
| Baja | Puntuación | `cash.*.success` terminan en punto; `cash.close.note.placeholder`, `cash.void.*.placeholder` terminan en "…" y "." mezclados con `Ej.:`; `billing.*.placeholder` usan "Ej:" sin punto | Unificar "Ej.:" con punto en todos los placeholders (`billing.credit_note.reason.placeholder`, `billing.debit_note.motive.reason.placeholder`, `backoffice.companies.col.*.placeholder`, `backoffice.features/plans/users.col.*.placeholder`) | Inconsistencia "Ej:" / "Ej." / "Ej.:" / "ej.". |

### Reportes (media/baja)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `E-REPORTS-001` | Filtros de reporte inválidos: usa from/to como AAAA-MM-DD y un doctor_id numérico. | Los filtros del reporte no son válidos. Revisa las fechas y el médico. | Nombres de parámetros API visibles ("from/to", "doctor_id"); además `reports.error.invalid_filters` ya tiene el texto correcto: el código E-REPORTS-001 debería igualarlo. |
| Media | `E-REPORTS-003` | Formato inválido: usa csv o pdf. | El formato solicitado no es válido. Elige CSV o PDF. | Igual que `reports.error.invalid_format`; sin acción. |
| Media | `reports.appointments.status.scheduled` / `reports.appt_status.scheduled` | Agendada / Programada | Programada | Dos textos para el mismo estado; duplicación de grupos `reports.appointments.status.*` y `reports.appt_status.*` (consolidar). |
| Media | `reports.appointments.no_show_rate` / `reports.col.no_show_rate` | Tasa de inasistencia / Tasa de no asistencia | Tasa de inasistencia | Dos versiones. |
| Media | `reports.page.description`, `reports.revenue.*` | "…de tu consultorio" | "…de tu clínica" | Glosario (clínica vs consultorio). |
| Baja | `reports.receivables.bucket.61_plus` vs `reports.bucket.61_plus` | Más de 60 días / 61 días o más | "Más de 60 días" en ambas | Duplicado con texto distinto. |
| Baja | `reports.error` | No se pudo cargar el reporte. Intenta de nuevo. | …Inténtalo de nuevo. | "Intenta" vs "Inténtalo" (el resto del catálogo usa "Inténtalo"). |
| Baja | `reports.col.code` | Código CIE-10 | OK (CIE-10 es el término correcto en Ecuador) | — |

### Paridad es/en

No se detectó contenido en inglés dentro de `messages_es.json` en este alcance, salvo: `backoffice.ai.reasoning_effort*`, `backoffice.plans.col.tier`, `backoffice.companies.col.tenant`, `Features`, `Passkey(s)`, `2FA`, `SKU` (aceptable), `Token` (`backoffice.company.signup_token.success`). No se compararon valores en/es (alcance es). Claves donde es y en podrían divergir y conviene revisar: `billing.status.rejected` ("No autorizado") vs el equivalente en inglés, y `billing.status.validated` ("Validada").

## Resumen de claves con duplicados exactos (candidatas a consolidar)

`E-BILL-008` = `billing.credit_note.error.invoice_not_authorized`; `E-BILL-011/012` = `billing.invoice.error.ride_*`; `E-BILL-013` = `billing.sri.error.signature_expired`; `E-BILL-014/015/016/017..021` = `billing.document.error.*` / `billing.document.email.error.*`; `billing.sri.invalid_file` = `E-BILL-005`; `E-CASH-*` = `cash.*.error.*`; `E-REPORTS-*` = `reports.error.*` (con las diferencias anotadas arriba); `E-PLAN-*` ≈ `plan.limit.*`; `E-BO-012`/`backoffice.users.cannot_reset_self`, `E-BO-014`/`backoffice.auth.already_enrolled`. Cuando el texto difiere entre código y clave, el usuario ve uno u otro según el camino: mantener uno solo.

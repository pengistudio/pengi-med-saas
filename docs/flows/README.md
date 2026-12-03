# Flujos del producto

Mapa de todos los flujos de Pengi Med (web, portal, backoffice, WhatsApp, API) y
revisión de si tienen sentido de punta a punta. Generado el 2026-12-02 leyendo el
código (no ejecutándolo); cada afirmación de los archivos de dominio cita
`path:line`, y lo no trazado está marcado *(inferido)*.

## Archivos

| Archivo | Qué contiene |
|---|---|
| [00-matriz.md](00-matriz.md) | Chequeo mecánico: 378 rutas API vs 376 llamadas del frontend, permisos UI vs backend, nav vs rutas, `PERMISSIONS` vs `permission-data.go` |
| [01-cuenta-y-suscripcion.md](01-cuenta-y-suscripcion.md) | Alta de clínica, verificación, login/2FA/passkeys, equipo, perfil, dashboard, ajustes, suscripción y pago, permisos y roles |
| [02-backoffice.md](02-backoffice.md) | Admins, wizard de empresa, catálogo de features/permisos/roles, planes, suscripciones, dLocal, anuncios, auditoría, IA |
| [03-agenda-y-portal.md](03-agenda-y-portal.md) | Citas (máquina de estados), horarios y bloqueos, portal del paciente, solicitudes, lista de espera, sala de espera, Google Calendar |
| [04-clinico.md](04-clinico.md) | Pacientes, consultas y borradores, seguimiento, informes/certificados/recetas, órdenes de examen, adjuntos, firma electrónica, plantillas PDF, IA (resumen, escriba) |
| [05-facturacion-caja-reportes.md](05-facturacion-caja-reportes.md) | Facturas, notas de crédito/débito, ciclo SRI, RIDE, caja, reportes |
| [06-whatsapp.md](06-whatsapp.md) | Conexión (Embedded Signup, coexistencia), plantillas, recordatorios, respuestas, inasistencia, ofertas de lista de espera, webhooks, tope mensual, pagos, bot IA |
| [07-notificaciones-kanban-otros.md](07-notificaciones-kanban-otros.md) | Notificaciones, kanban y auto-archivo, contacto, auditoría, health |
| [08-copy-*.md](.) | Revisión de textos (tono, tú/usted, terminología, errores, ortografía) por área |

## Recorrido completo (journey)

```mermaid
flowchart TD
    A[Landing: formulario de contacto] -->|email a Pengi, venta manual *inferido*| B[Backoffice: wizard de empresa + plan]
    B -->|link /register 72h| C[Admin de clínica se registra y verifica email]
    C --> D[Setup: equipo, médicos y horarios, SRI/P12, firma, WhatsApp, plantillas]
    D --> E1[Paciente reserva en portal]
    D --> E2[Recepción agenda la cita]
    D --> E3[Paciente escribe por WhatsApp: bot]
    E1 -->|solicitud: staff aprueba| F[Cita scheduled]
    E2 --> F
    E3 -->|link al portal| E1
    F -->|scheduler| G[Recordatorio WhatsApp: Confirmar/Cancelar]
    G --> H{Asiste?}
    H -->|no| I[No-show: mensaje + Reagendar / lista de espera]
    H -->|sí| J[Consulta: SOAP, diagnóstico, receta, órdenes de examen]
    J --> K[Seguimiento / resultados al portal]
    J --> L[Factura: borrador → SRI → autorizada → RIDE por email]
    L --> M[Caja: cobro en sesión abierta]
    M --> N[Reportes]
```

### Dónde el recorrido no cierra

1. **La cita nunca pasa a `completed` al crear la consulta.** Crear la consulta no
   la cierra; editarla sí, solo si el payload trae `appointment_id`
   (`record-handler.go:272-279`). El scheduler de no-show salta citas con consulta
   (`no-show-scheduler.go:134-172`), así que quedan `scheduled`/`confirmed`
   para siempre y ensucian agenda, dashboard y reportes. *(verificado)*
2. **La firma SRI no se puede guardar.** `PUT /tenants/sri/signature` y
   `/sri/info` usan `RequirePermission`, pero el grupo `/tenants` no tiene
   `SubscriptionMiddleware`, así que los permisos del plan nunca se cargan y la
   respuesta es 403 para todos (`tenant-routes.go:22,47-54`,
   `subscription-middleware.go:85-95`). El test inyecta los permisos a mano
   (`tenant_permissions_test.go:50-57`). Bloquea el paso "Setup → Factura". *(verificado)*
3. **Recepción ve "Procesar seleccionadas" pero recibe 403**: el botón pide
   `CREATE_BILLING`, la API `MANAGE_SRI_SETTINGS` (`invoice-list.tsx:221-232`,
   `billing-routes.go:48-49`). *(verificado)*
4. **"Cobrar" no aparece hasta que alguna vez se abrió caja**, y nada invita a
   abrirla (`invoice-columns.tsx:59`).
5. **Bloquear agenda no avisa a las citas afectadas** y reprogramar/cambiar médico
   no libera el horario para la lista de espera (`block-handler.go:219-223`,
   `appointment-handler.go:480-486`).
6. **"Lo quiero" en una oferta de lista de espera no reserva el horario**: solo
   manda el link del portal o avisa al staff (`slot-offer-reply.go:56-67`).
7. **Problemas de WhatsApp son invisibles**: avisos de Meta (violación, baneo,
   restricción) solo se guardan y loguean, sin UI ni notificación ni corte de
   envíos (`account-event.go:25-61`); `token_invalid`/`needs_payment` solo se ven
   en Ajustes mientras los recordatorios fallan en silencio. *(avisos de Meta:
   verificado; estados solo en Ajustes: confirmado por grep, solo
   `whatsapp-settings.tsx` los usa)*
8. **Revisar un examen es irreversible**: lo publica al portal y bloquea borrar el
   adjunto (`exam-order-results.go:321-364`). *(verificado)*

## Hallazgos verificados de severidad alta

Re-chequeados contra el código por un verificador independiente.

| # | Área | Hallazgo | Dónde |
|---|---|---|---|
| S1 | Seguridad / suscripción | `POST /companies/subscriptions/confirm-payment` marca pagado el último pago pendiente y extiende la suscripción **sin consultar a dLocal y sin permiso**: cualquier usuario autenticado de la clínica se activa el plan gratis | `company-payment-handler.go:324-349`, `company_routes.go:24-29` |
| S2 | Seguridad / pagos | Webhook dLocal: HMAC con `DLOCAL_SECRET`, que no es obligatorio en release → con secreto vacío se pueden forjar `PAID`. `ApplyPaidSubscription` no es idempotente: `PAID` repetido o confirm-payment + webhook extienden dos veces | `backoffice-payment-handler.go:160-199`, `config.go:120,192-210`, `subscription-payment-service.go:18-68` |
| S3 | Seguridad / integraciones | OAuth de Google: `state` = slug del tenant sin firma ni nonce → cualquiera que conozca un slug vincula su Google a esa clínica. `auth-url`/`status`/`disconnect` sin permiso | `calendar.go:237-244`, `google-handler.go:61-115`, `integration_routes.go:18-25` |
| S4 | Datos clínicos | `GET /companies/dashboard/stats` sin permiso ni suscripción: cualquier rol (y suscripción vencida) recibe nombres de pacientes, críticos y borradores | `company_routes.go:24`, `dashboard-handler.go:45-152` |
| F1 | SRI | Firma SRI devuelve 403 a todos (ver recorrido #2) | `tenant-routes.go:22,47-54` |
| F2 | Facturación | Se puede borrar (soft) cualquier factura, incluso autorizada o con pagos (requiere `DELETE_BILLING`); los pagos quedan huérfanos y el reporte de ingresos no excluye facturas borradas | `invoice-handler.go:226-244`, `revenue.go:37` |
| K1 | Kanban | Si `UISettings` es JSON no vacío sin `kanban.auto_archive_delay` (o valor desconocido), el delay es 0 y todas las tareas `done` se archivan en el siguiente tick de 5 min. Fix: usar `ParseUISettings` | `archive-scheduler.go:42-104`, `tenant-model.go:70-94` |

**Media, revisado a mano:** el RIDE de factura imprime "Obligado a llevar
contabilidad" como texto fijo, sin SÍ/NO, aunque el tenant tenga
`AccountingObliged=false` (`invoice_ride_template.html:180`). El XML firmado sí
usa el valor del tenant (`generate-invoice.go:182,270`), así que el comprobante
autorizado es correcto; el error es solo del PDF. Las notas de crédito/débito ya
muestran `{{.AccountingObliged}}`. Que rotulen la clave de acceso como "Número de
autorización" no es incorrecto en el esquema offline (son el mismo valor), pero
difiere del rótulo de la factura.

Los hallazgos medios y bajos están en la sección **Hallazgos** de cada archivo de
dominio (≈150 en total) y no fueron re-verificados uno a uno.

## Decisiones pendientes (producto)

1. **Tú o usted con el paciente** (portal, correos, WhatsApp, bot). Hoy todo en tú.
2. **Plantillas de WhatsApp**: cambiarlas implica re-enviarlas a Meta; esperar a
   cerrar la Prueba A de la investigación de bloqueos.
3. **CIE-10 vs CIE-11**: PDFs y órdenes dicen CIE-10, el buscador usa CIE-11.
4. **Política de privacidad**: publica una cédula personal y dice "mayo 2026".
5. **Marca**: "Pengi" vs "Gentoo" en textos visibles.
6. **Correo de contacto**: dirección Gmail en footer, legales y dashboard.
7. **Rol contador**: ¿debe tener `CREATE_PAYMENT` y `READ_REPORTS`?

## Temas que cruzan dominios

- **Permisos UI ≠ backend** (00-matriz H-01..H-11): la UI deja entrar y la API
  responde 403 en documentos médicos, recetas, kanban, órdenes de examen,
  reportes, médicos y ajustes SRI. Permisos definidos y nunca usados:
  `CREATE_TEAM`, `UPDATE_TEAM`, `DELETE_TEAM`, `DOWNLOAD_PATIENT_REPORT`.
- **Plan / período de gracia**: en los 3 días de gracia los límites pasan a
  ilimitados y la IA cae al presupuesto por defecto; el menú usa la suscripción más
  reciente sin mirar su estado (01, 02).
- **Contratos 0 rotos**: ninguna llamada del frontend apunta a una ruta
  inexistente; hay 6 rutas huérfanas reales (00-matriz H-08).
- **Docs desactualizados**: `docs/backend/permissions-system.md`,
  `docs/backend/whatsapp-integration.md`, `docs/backoffice/*` y `CONTEXT.md`
  (sin vocabulario de agenda, portal, WhatsApp).

## Copy (textos)

Resumen de los cuatro informes `08-copy-*.md`:

- **Tú/usted**: personal en *tú* (dominante). **Todo lo que lee el paciente está
  en tú**: portal (~190 claves), correos, las 9 plantillas de WhatsApp y el prompt
  del bot (`ai/services/bot.go:232` pide "tuteando"). Decisión pendiente; cambiar
  plantillas obliga a re-enviarlas a Meta.
- **Jerga técnica visible**: "broker", "payload", "tenant", "encolar", "ID",
  `AI_ENCRYPTION_KEY`, `from/to`, `doctor_id`.
- **Errores sin acción**: patrón "Error al crear…" → "No se pudo crear…
  Inténtalo de nuevo."
- **Terminología a unificar**: consulta / registro médico / historia clínica;
  receta / prescripción; cita / turno / horario; pedido / solicitud; email /
  correo; comprobante / documento; tenant / clínica / empresa; feature / módulo.
- **Estilo**: Title Case en ~150 claves; "Ej:" / "Ej.:" mezclados; "1 días".
- **Ejemplos de registro informal**: "quejas" (→ síntomas referidos), "Listo",
  "spam", "se piden primeras citas", "Algo salió mal".
- **Correos**: el email de documentos médicos al paciente (`core/mailer/mailer.go:182`)
  va en tú, sin saludo ni nombre de la clínica, con asunto en Title Case; las
  alertas de seguridad mezclan voces y llaman "llave de acceso" a las passkeys.
- **Marca y landing**: "Pengi" vs "Gentoo"; contacto con dirección Gmail en footer,
  privacidad, términos y dashboard; la FAQ del SRI dice que cumple y luego
  "fase beta"; la FAQ de seguridad ("Absolutamente…") hace una promesa vaga de
  cumplimiento.
- **Textos fuera del catálogo**: mensajes zod en español fijo en formularios de
  paciente/consulta ("No debe estar vacío"), placeholders "7 días", "Mi Tienda".
- **Revisar**: `privacy.section.legal.desc` publica una cédula personal; varios
  errores de auth revelan si un email está registrado.

# Flujos transversales: notificaciones, kanban, contacto, auditoría, health, error

Rutas relativas a `apps/api` (API) o `apps/web/src` (web) salvo indicación. Lo no trazado en código está marcado *(inferido)*.

---

## 1. Notificaciones (bandeja personal por usuario)

### 1.1 Modelo y reglas generales
- `Notification`: una fila por (tenant, usuario destinatario); `type`, `resource_type/resource_id`, `message_key` (clave i18n), `params` JSON, `action_url`, `level`, `read_at`, soft delete (`features/notifications/models/notification.go:10-22`). No auditable (`notification.go:24`).
- No hay canal push/email/WhatsApp: solo bandeja en BD + sondeo del frontend cada 30 s (`web hooks/use-notifications-poll.ts:6,32`).
- Rutas `/notifications` solo con `AuthMiddleware` + `TenantMiddleware`, sin permiso RBAC ni `SubscriptionMiddleware` (decisión explícita, `routes/notification-routes.go:14-22`).
- Todas las consultas filtran `user_id` del token: un usuario solo ve/borra lo suyo (`handlers/notification-handler.go:57-59`, `services/notification-service.go:69-96`).

### 1.2 Flujo: producir una notificación (quién las genera)

| Productor (dominio) | Tipo / clave | Destinatarios | Dedupe | Disparador | path:line |
|---|---|---|---|---|---|
| Clínico: borrador de historia clínica estancado | `clinical.draft.stale` | médico dueño del borrador | `CreateIfNotExists` (solo no leídas) | scheduler cada 10 min, borrador sin tocar > 60 min | `features/clinical/workers/stale-draft-scheduler.go:19,32,64-78` |
| Clínico: resultados de examen subidos | `clinical.exam_order.results` | médico que ordenó (si no es quien sube) | `CreateIfNotExists` | `UploadExamResult` | `features/clinical/handlers/exam-order-results.go:253,263-282` |
| WhatsApp: mensaje entrante | `whatsapp.message` | usuarios con `USE_WHATSAPP_INBOX` | upsert por conversación (contador `count`) | webhook de mensajes | `features/whatsapp/services/notifications.go:42-90`; llamado en `features/whatsapp/handlers/webhook-handler.go:177` |
| WhatsApp: cita confirmada/cancelada por el paciente | `whatsapp.appointment.confirmed/cancelled` | usuarios resueltos por permiso | ninguno (evento único) | respuesta del paciente a recordatorio | `features/whatsapp/handlers/webhook-handler.go:683-731` |
| WhatsApp: solicitud de reprogramación | `whatsapp.reschedule.requested` | `USE_WHATSAPP_INBOX` | uno por toque | botón de reprogramar | `features/whatsapp/services/notifications.go:133-155`; `features/whatsapp/handlers/reschedule-reply.go:58` |
| WhatsApp: traspaso del bot / emergencia | `whatsapp.bot.handoff` | `USE_WHATSAPP_INBOX` | uno por traspaso | `bot-reply` | `features/whatsapp/services/notifications.go:172-198`; `features/whatsapp/handlers/bot-reply.go:397` |
| WhatsApp: uso 80 % / 100 % del cupo | `whatsapp.usage.warning/reached` | `MANAGE_WHATSAPP` | 1 por tipo y período mensual | tras cada envío / no-show | `features/whatsapp/services/usage.go:117-175`; `sender.go:163,280`; `no-show.go:253` |
| Lista de espera: cupo liberado | `waitlist.slot_freed` | `MANAGE_APPOINTMENT` | ninguno | cancelación/liberación de turno | `features/waitlist/services/slots.go:113-150` |
| Lista de espera: paciente aceptó oferta | `waitlist.offer_accepted` | `USE_WHATSAPP_INBOX`/gestores | ninguno | respuesta a oferta por WhatsApp | `features/waitlist/services/slots.go:180-225`; llamado en `features/whatsapp/handlers/slot-offer-reply.go:67` |
| Portal: nueva solicitud / reserva / cancelación del paciente | `portal.booking.request/booked/appointment_cancelled` | `MANAGE_APPOINTMENT_REQUESTS` | ninguno | acciones del paciente en el portal | `features/portal/services/booking.go:204-224`; llamados `booking-handler.go:500,506,651`, `new-patient-handler.go:242` |
| Portal: presupuesto de códigos agotado | `portal.code_budget` | admins del portal | 1 por clínica y día (lock advisory) | login / alta de paciente nuevo del portal limitada | `features/portal/services/budget-notice.go:28-70`; `auth-handler.go:180`, `new-patient-handler.go:121` |
| Backoffice: anuncio | `announcement` | todos los usuarios activos (global) / empresa / usuario | transacción atómica por anuncio | `POST /backoffice/announcements` inmediato o scheduler cada minuto | `features/notifications/services/announcement-service.go:66-104`; `features/notifications/workers/announcement-scheduler.go:28-72` |

Tabla de entrega: ver sección 1.3. Mensajes de WhatsApp: nota que el mismo evento marca como leídas las notificaciones al abrir la conversación (`features/whatsapp/handlers/conversation-handler.go:214`).

### 1.3 Flujo: bandeja (campana + página)

```mermaid
flowchart LR
  P[dashboard-template: useNotificationsPoll 30s] -->|getNotifications unread=true| E1[GET /notifications]
  E1 --> M[Auth + Tenant] --> H[ListNotifications limit<=10]
  Bell[notification-bell.tsx] -->|clic| L[openNotificationLink action_url]
  Bell -->|Ver todas| Pg[/notifications NotificationsPage]
  Pg --> S1[PATCH /:id/read] & S2[POST /mark-all-read] & S3[DELETE /:id] & S4[DELETE /read]
```

1. Actor: cualquier usuario autenticado; disparador: montaje del layout (`sections/template/dashboard-template.tsx:89`) y cada 30 s.
2. Cadena: `getNotifications/markNotificationAsRead/markAllNotificationsAsRead/deleteNotification/deleteReadNotifications` (`api/notification-service.ts:39-89`) -> rutas (`routes/notification-routes.go:24-28`) -> handlers (`notification-handler.go:41-168`). Lectura y marcado son silenciosos (`notifyError:false`); borrado muestra toast.
3. Estados: `no leída (read_at NULL)` -> `leída` -> `eliminada (soft delete)`; no hay "desleer".
```mermaid
stateDiagram-v2
  [*] --> NoLeida: productor crea fila
  NoLeida --> Leida: PATCH /:id/read | mark-all-read | abrir conversación WhatsApp
  NoLeida --> Eliminada: DELETE /:id
  Leida --> Eliminada: DELETE /:id | DELETE /read
```
4. Entradas: campana en header, `/notifications` (sin permiso ni feature, `web routes/routes.tsx:632-635`), enlace `action_url` de cada notificación. Salidas: navegación al recurso (`web lib/notification-link` vía `openNotificationLink`, `pages/notifications/notifications-page.tsx:168`).
5. Errores: 401 sin usuario; 400 id inválido; 404 al borrar ajena/inexistente (`notification-handler.go:148-150`); 500 en BD. `MarkAsRead` sobre id inexistente/ajeno responde éxito (UPDATE sin comprobar filas, `notification-service.go:69-74`).
6. Paginación: tope 10 por página (`notification-handler.go:20-22,52`); la campana pide solo no leídas.

### 1.4 Flujo: anuncios de backoffice (productor especial)
- Actor: admin de backoffice. `POST /backoffice/announcements` (`routes/backoffice_routes.go:102-106`) -> si `scheduled_at` futuro queda `scheduled`, si no se envía ya (`features/backoffice/handlers/backoffice-announcement-handler.go:156-170`).
```mermaid
stateDiagram-v2
  [*] --> scheduled: scheduled_at futuro
  [*] --> failed: inmediato (hasta que Dispatch tiene éxito)
  failed --> sent: Dispatch OK (inmediato)
  scheduled --> sent: scheduler minuto a minuto
  scheduled --> cancelled: POST /:id/cancel
  scheduled --> failed: sin destinatarios / error
```
- Errores: sin destinatarios -> 400 (`backoffice-announcement-handler.go:~152`), cancelar no programado -> 409 `not_cancellable`.

---

## 2. Kanban (tareas del tenant)

1. Actor: usuario con permisos `READ/CREATE/UPDATE/DELETE_KANBAN`; plan incluye categoría KANBAN (`features/companies/services/enabled-features-service.go:24`). Entrada: nav `/tasks` (`web config/nav-config.ts:117-118`), tarjeta "tareas abiertas" del dashboard (`web sections/dashboard/open-tasks-card.tsx:60,74`).
2. Cadena: `KanbanPage` (`pages/kanban/kanban-page.tsx`) -> `kanban-service.ts` (`getTasks`, `createTask`, `updateTask`, `moveTask`, `deleteTask`, líneas 13-52) -> `GET/POST/PUT/PUT move/DELETE /kanban/tasks` con Auth+Tenant+Subscription+`RequirePermission` (`routes/kanban-routes.go:18-39`) -> `KanbanHandler` (`features/kanban/handlers/kanban-handler.go`) -> modelo `kanban_tasks` (`features/kanban/models/task-model.go:8-22`). Sin async salvo el archivado. Sin notificaciones ni auditoría (modelo no auditable). La asignación a usuarios no existe (solo `created_by_name`).
3. Estados de columna y archivado:
```mermaid
stateDiagram-v2
  [*] --> todo: crear (status por defecto)
  todo --> in_progress: move
  in_progress --> done: move
  done --> in_progress: move (cancela el archivado)
  done --> Archivada: scheduler 5 min, updated_at + retraso
  Archivada --> [*]: oculta (archived_at), sin UI para restaurar
```
   - Retraso por tenant en `UISettings.Kanban.AutoArchiveDelay` (`never|1_day|1_week|2_weeks|1_month`, `features/tenants/models/tenant-model.go:40-41`, defecto `never` línea 93). UI: `web sections/settings/kanban-settings.tsx`.
   - Scheduler: ticker 5 min (`features/kanban/workers/archive-scheduler.go:29`), arrancado en `cmd/main.go:104-111`. Usa `updated_at + delay` (líneas 75-79).
   - `GetTasks` excluye archivadas (`kanban-handler.go:71`); el dashboard cuenta tareas no `done` y no archivadas (`features/companies/handlers/dashboard-handler.go:249`).
4. Errores: 400 id/cuerpo/fecha inválidos; 404 tarea no encontrada (con código `ErrTenantNotFound`, `kanban-handler.go:175,224,295`); 500 en BD. El drag-and-drop refresca el tablero si falla `moveTask` (`kanban-page.tsx:158-164`).

---

## 3. Contacto (formulario de la landing)

1. Actor: visitante anónimo de la landing. Formulario `apps/landing/src/components/ContactForm.astro` (campo honeypot `website` línea 66; `fetch ${apiUrl}/contact` línea 110; maneja 200, 429 y excepción líneas 117-125).
2. Cadena: `POST /contact` sin auth (`routes/contact_routes.go:12-14`) -> `ContactHandler.SendContact` (`features/contact/handlers/contact-handler.go:106-137`) -> límite por IP en memoria 3/h (`CONTACT_RATE_LIMIT`, `core/config/config.go:115`; mapa en `contact-handler.go:33,69-88`) -> validación DTO (`features/contact/dto/contact-dto.go`) -> honeypot y heurística de nombre-bot devuelven éxito silencioso (líneas 117-126) -> `mailer.SendContactMessage` (Resend) a `CONTACT_EMAIL` (defecto `pengiservicios@gmail.com`, `config.go:114`; `core/mailer/mailer.go` `SendContactMessage`).
3. Sin estados persistentes (no se guarda en BD; solo correo + log).
4. Errores: 429 `contact.rate_limit`; 400 DTO inválido; 500 `contact.send_error` si Resend falla o `RESEND_API_KEY` vacía (`mailer.go:53-55`).

---

## 4. Auditoría (visor del tenant)

1. Actor: usuario con `READ_AUDIT_LOG` y plan que lo incluya. Entrada: Ajustes > administración (`web components/features/settings/admin-links.tsx:62-66`, `feature: "clinical"`); no está en la barra lateral. Ruta `/audit` (`web routes/routes.tsx:684-691`).
2. Cadena: `AuditLogPage` -> `getAuditLogs`/`getAuditUsers` (`api/audit-service.ts:69-81`) -> `GET /audit/logs`, `GET /audit/users` con Auth+Tenant+Subscription+`READ_AUDIT_LOG` (`routes/audit_routes.go:18-22`) -> `AuditLogHandler` (`features/audit/handlers/audit-handler.go:48,148`) -> tabla `audit.AuditLog` (`core/audit/models.go`). Filtros: usuario, paciente, tipo, id de entidad, acción, rango de fechas; paginación 20 (máx. 100). Enriquece nombres de usuario y paciente.
3. Cómo se escriben las filas (quién produce auditoría):

| Mecanismo | Qué registra | path:line |
|---|---|---|
| Callbacks GORM automáticos en create/update/delete de modelos con `IsAuditable()==true`, solo en handle ligado a un usuario HTTP (`audit_user_id`) | CREATE/UPDATE/DELETE con valores viejos/nuevos | registro en `core/database/connect.go:86`; lógica `core/audit/callbacks.go:42-140`; `audit_user_id` fijado en `core/tenantdb/tenantdb.go:129` y `features/tenants/middleware/tenant-middleware.go:80,93` |
| `audit.RecordAccess` (READ explícito) | lectura/exportación de paciente, historia, adjuntos, signos vitales, órdenes de examen, informes, certificados, IA | `features/clinical/handlers/patient-handler.go:430`, `record-handler.go:130,149`, `download-record-handler.go:77`, `patient-attachment-handler.go:492`, `vital-signs-handler.go:117`, `exam-order-handler.go:417,836`, `medical-document-handler.go:165,398`, `features/ai/handlers/ai-handler.go:104,125,144` |
| `RecordPortalAccess/Change/GuestChange` (actor paciente del portal) | lecturas y cambios hechos por el paciente | `features/portal/handlers/patient-handler.go:246,383,451,469`, `booking-handler.go:495,497,605,642`, `new-patient-handler.go:239` |
| `RecordBotAction` (actor `ai_bot`) | BOT_ANSWER/BOT_HANDOFF/BOT_SILENT | `features/whatsapp/handlers/bot-reply.go:409` |

   Modelos auditables: agenda (bloqueos, tipos de cita), caja (sesión, pago, movimiento), clínico (paciente, cita, historia, signos, receta, informe, certificado, adjunto, orden de examen y sus ítems), doctores, firmas, lista de espera, solicitudes del portal. No auditables: facturación/SRI, usuarios, kanban, notificaciones, pacientes-borrador (`IsAuditable() false`).
4. Salidas: ninguna (solo lectura). Detalle por fila en `web sections/views/audit/audit-log-detail-sheet.tsx`.
5. Errores: 400 parámetro inválido (`audit-handler.go:64,71,81,91,98`), 500 `audit.log.error.fetch_failed`; búsqueda de nombres es "best effort" (`audit-handler.go:166-176`).

---

## 5. Health

- `GET /health` (sin auth) -> `health.Health` responde `health.ok` (`cmd/main.go:193`, `features/health/health-handler.go:9-11`). No comprueba BD ni RabbitMQ (solo liveness). Ningún compose/deploy del repo lo referencia para el API (el healthcheck de `sri-xml-signer` es otro servicio, `apps/sri-xml-signer/src/routes/index.ts:16`) *(inferido: lo usa un monitor externo o Caddy)*.

## 6. Página de error (web)

- `ErrorPage` es el `errorElement` raíz del router (`web routes/routes.tsx:555`; `pages/error/error-page.tsx:41-97`). Distingue 404, mantenimiento, red y error genérico; botones "Reintentar" (`window.location.reload()`, línea 87) e "Ir al inicio" (`window.location.href="/"`, línea 94). No hay ruta `*` explícita: un 404 cae al errorElement (`isRouteErrorResponse`, línea 11).

---

## Entradas/salidas con otros dominios

**Salidas (este dominio -> otros)**
- Archivado kanban lee `tenant_models.Tenant`/`UISettings` (`features/kanban/workers/archive-scheduler.go:57-70`).
- Anuncios resuelven destinatarios con `environments`, `companies`, `users` (`announcement-service.go:33-37`).
- Auditoría lee `Patient`, `User`, `Environment`, `Company` para nombres (`audit-handler.go:172-199`).
- Contacto -> Resend vía `core/mailer` (`contact-handler.go:130`).
- Dashboard (companies) lee `kanban_models.Task` (`features/companies/handlers/dashboard-handler.go:249`).

**Entradas (otros dominios -> este)**
- Crean notificaciones: clínico (`stale-draft-scheduler.go:78`, `exam-order-results.go:271`), WhatsApp (tabla 1.2), waitlist (`slots.go:136,212`), portal (`booking.go:217`, `budget-notice.go:58`), backoffice (`backoffice-announcement-handler.go:146,170`).
- Escriben auditoría: clínico, IA, portal, bot WhatsApp, caja, agenda, doctores, firmas, waitlist (sección 4).
- WhatsApp marca notificaciones leídas al abrir conversación (`conversation-handler.go:214`).
- Landing llama `POST /contact` (`ContactForm.astro:110`).
- Ajustes del tenant (`web sections/settings/kanban-settings.tsx`) escriben el retraso de archivo.

---

## Divergencias con specs/ADRs

- Spec `docs/superpowers/specs/2026-04-10-kanban-task-auto-archive-design.md`: archivado = `updated_at + delay` (líneas 89,166) y "mover de vuelta cancela el temporizador"; el código cumple, pero `updated_at` se reinicia por efectos colaterales (hallazgo 2) y un `auto_archive_delay` vacío se trata como "archivar ya" (hallazgo 1), cosa que el spec no contempla. El spec dice "sin archivar/desarchivar manual en esta versión (el visor de auditoría vendrá después)": sigue sin existir UI de archivadas.
- ADR 0002 (aislamiento por tenant): scheduler de kanban y de borradores usan `tenantdb.System` (permitido para trabajo multi-tenant). El comentario de `stale-draft-scheduler.go:49-51` sigue hablando de "No TenantScope" (legado), sin efecto.
- ADR 0004 / `CLAUDE.md`: mensajes i18n como cadenas; los productores usan claves `notification.*` (verificadas por test de catálogo) *(inferido que existen todas)*.
- Comentario de ruta dice que una notificación puede ser "subscription warning" (`routes/notification-routes.go:17-18`), pero no existe ningún productor de avisos de suscripción en el código.
- El spec/plan de notificaciones y de auditoría en `docs/superpowers` no existe (solo kanban): comportamiento de notificaciones sin especificación escrita.

---

## Hallazgos

| # | Sev. | Descripción | path:line |
|---|---|---|---|
| 1 | alta | `AutoArchiveDelay` vacío o desconocido da `GetDelayDuration` = 0, y solo `"never"` se omite: un tenant con `ui_settings` JSON no vacío y sin `kanban.auto_archive_delay` (o con valor desconocido) archiva todas sus tareas `done` en el siguiente tick (5 min). Con `ui_settings` vacío o `{}` el default es "never" (verificado). Fix: usar `ParseUISettings` (`tenant-model.go:70-94`) en el scheduler | `features/kanban/workers/archive-scheduler.go:60-79,104` |
| 2 | media | Los reordenamientos usan `Update` masivo sobre otras tareas, que actualiza `updated_at` de las tareas `done` afectadas y reinicia su temporizador de archivo | `features/kanban/handlers/kanban-handler.go:233-248,255,264` |
| 3 | media | `MoveTask` hace 3 escrituras sin transacción: un fallo intermedio deja posiciones inconsistentes | `features/kanban/handlers/kanban-handler.go:207-279` |
| 4 | media | `status` de crear/actualizar/mover sin validar (solo `required`/libre): un valor arbitrario se guarda y se muestra en "todo", queda fuera de "done" y no se archiva | `features/kanban/handlers/kanban-handler.go:110,187,216`; `features/kanban/dto/task-dto.go:8,16,21` |
| 5 | media | Contacto: `name`, `email` y `message` se interpolan sin escapar en el HTML del correo (inyección HTML hacia el staff) | `core/mailer/mailer.go` (`SendContactMessage`, ~164-174) |
| 6 | media | Visor de auditoría no sabe mostrar acciones `BOT_*` ni actor `ai_bot`: la insignia da `*audit.action.bot_answer*` y la fila muestra `#0`; tampoco están en el filtro de acción/entidad (`whatsapp_conversations`, `ai_summary`, `ai_scribe`, `cash_*`, `waitlist_*`, `doctors`, etc.) | `web sections/columns/audit/audit-log-columns.tsx:28-31,68-71`; `web api/audit-service.ts:7-28`; `core/audit/models.go:34-37` |
| 7 | media | Borrador estancado: tras leer la notificación, el siguiente tick (10 min) crea otra mientras el borrador siga viejo (dedupe solo contra no leídas); además no se retira al borrar/guardar el borrador | `features/notifications/services/notification-service.go:34-37`; `features/clinical/workers/stale-draft-scheduler.go:32,78` |
| 8 | baja | `CreateIfNotExists` deduplica por tenant/tipo/recurso sin `user_id`: no sirve para varios destinatarios (ya documentado en el webhook de WhatsApp) | `features/notifications/services/notification-service.go:34-37`; `features/whatsapp/handlers/webhook-handler.go:728-730` |
| 9 | baja | `MarkAsRead` responde éxito aunque el id no exista o sea ajeno (no comprueba filas), a diferencia de `Delete` | `features/notifications/services/notification-service.go:69-74` |
| 10 | baja | Todos los productores usan `level=info` (también emergencia del bot y cupo WhatsApp agotado); la UI soporta `warning/critical` pero solo los anuncios pueden usarlos | `features/notifications/models/announcement.go:19`; `features/whatsapp/services/notifications.go:172-198`; `usage.go:163-168`; `web api/notification-service.ts:10` |
| 11 | baja | Comentario de ruta promete avisos de suscripción en la bandeja pero ningún código los genera | `routes/notification-routes.go:17-18` |
| 12 | baja | `/health` es solo liveness (no revisa BD/RabbitMQ) y no hay consumidor en el repo | `features/health/health-handler.go:9-11`; `cmd/main.go:193` |
| 13 | baja | Auditoría: facturación/SRI, usuarios y roles no son auditables; el visor solo cubre clínico/caja/agenda/portal | `features/billing/models` (sin `IsAuditable`); `core/audit/callbacks.go:74-96` |
| 14 | baja | Rate limit de contacto en memoria por instancia (se pierde al reiniciar y no se comparte entre réplicas); depende de IP de proxy confiable | `features/contact/handlers/contact-handler.go:33,69-88`; `cmd/main.go:149-150` |
| 15 | baja | Filtro `to` de auditoría usa `<= to + 24h`, incluye eventos de medianoche del día siguiente | `features/audit/handlers/audit-handler.go:100` |
| 16 | baja | Tareas archivadas no tienen UI ni endpoint para verlas/restaurarlas; página `/audit` accesible por URL sin `feature` (solo el enlace de ajustes lo exige) | `features/kanban/handlers/kanban-handler.go:71`; `web routes/routes.tsx:684-691` vs `admin-links.tsx:62-66` |
| 17 | baja | Anuncio inmediato fallido deja la fila `failed` y devuelve 500; un anuncio programado sin destinatarios al momento queda `failed` sin aviso al admin *(inferido)* | `features/backoffice/handlers/backoffice-announcement-handler.go:156-172`; `announcement-service.go:105-111` |

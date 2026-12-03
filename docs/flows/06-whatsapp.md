# Flujos de WhatsApp

Documento para que el dueño del producto revise que cada flujo "tiene sentido". Todo lo afirmado cita `ruta:línea` (rutas relativas a la raíz del repo; `api/` = `apps/api/`, `web/` = `apps/web/src/`). Lo que no se pudo trazar en código lleva *(inferido)*. Fuentes contrastadas: `docs/backend/whatsapp-integration.md` (en adelante "la guía"), `docs/research/whatsapp-bloqueos-plan-de-pruebas.md` (en adelante "el plan de bloqueos"), `CONTEXT.md` y los ADR.

## 0. Mapa del dominio

| Pieza | Dónde |
|---|---|
| Rutas de sesión (`/api/v1/whatsapp/*`) y webhook público | `api/routes/whatsapp_routes.go:19-76` |
| Cadena de middleware de sesión: Auth, Tenant, Subscription, luego `RequirePermission` por ruta (rol **y** plan) | `api/routes/whatsapp_routes.go:25-29`, `:40-70` |
| Permisos: `MANAGE_WHATSAPP` (ajustes, bot), `USE_WHATSAPP_INBOX` (bandeja), ambos en categoría `WHATSAPP` | `api/features/permissions/data/permission-data.go:302-310`, `:454` |
| Handlers | `api/features/whatsapp/handlers/` |
| Cliente Graph API (Meta) | `api/core/whatsapp/client.go` |
| Envío por cola RabbitMQ `whatsapp.send` | `api/features/whatsapp/services/sender.go:25`, consumer `:90`, registrado en `api/cmd/main.go:96-97` |
| Scheduler de recordatorios (cada 1 min) | `api/features/whatsapp/workers/reminder-scheduler.go:50-58`, arrancado en `api/cmd/main.go:125-127` |
| Modelos | `api/features/whatsapp/models/` (`WhatsAppAccount`, `Message`, `Conversation`, `Template`, `BotSettings`, `BotEvent`, `AccountEvent`; migrados en `api/migrations/migrate.go:96-102`) |
| UI: bandeja `/whatsapp` | `web/routes/routes.tsx:661-669`, item de menú `web/config/nav-config.ts:177-182` (permiso INBOX + feature `whatsapp`) |
| UI: ajustes `/settings/whatsapp` | `web/routes/routes.tsx:636-642` (permiso MANAGE + feature `whatsapp`) |
| Servicio web | `web/api/whatsapp-service.ts` (cubre todas las rutas del backend; ver Hallazgos para el filtro `appointment_id`) |

Catálogo de plantillas (10): recordatorio, continuar conversación (se declara MARKETING), resultados listos, reprogramar, control/seguimiento, código del portal (AUTHENTICATION, opcional), cita confirmada, cita no confirmada, no-asistió, turno disponible: `api/features/whatsapp/services/templates.go:65-118`; nombres en `api/features/whatsapp/models/template.go:7-24`.

Tipos de mensaje (`kind`): `reminder`, `test`, `reply`, `inbound`, `template`, `system`, `portal_code`, `booking_confirmed`, `booking_not_confirmed`, `no_show`, `slot_offer`, `bot`, `app`: `api/features/whatsapp/models/message.go:13-50`. Cuentan para el tope mensual los de `CountedKinds` (plantillas): `message.go:60`.

---

## F1. Conectar un número (Embedded Signup, Coexistence o manual)

**1. Actor y disparador.** Usuario con `MANAGE_WHATSAPP` en Ajustes → WhatsApp. Tres caminos: tarjeta "Conectar la app WhatsApp Business" (Coexistence), tarjeta "Conectar con la API en la nube", y botón "Conectar manualmente" (WABA ID + Phone Number ID + token): `web/sections/settings/whatsapp-settings.tsx:162-229`. Las dos primeras solo aparecen si `embedded_signup_available` (`:164`, `:228`).

**2. Cadena.**

```mermaid
sequenceDiagram
  participant U as Usuario
  participant UI as whatsapp-settings.tsx
  participant H as hooks/use-embedded-signup.ts
  participant FB as SDK Facebook (popup)
  participant API as POST /whatsapp/connect/embedded
  participant M as Meta Graph
  U->>UI: Conectar (confirmación previa)
  UI->>H: start({coexistence?})
  H->>FB: login(config_id, extras)
  FB-->>H: code + (waba_id, phone_number_id) por postMessage
  H->>API: connectWhatsAppEmbedded (web/api/whatsapp-service.ts:380)
  API->>API: phoneTaken (409 si es de otra clínica)
  API->>M: ExchangeCode, [ListPhoneNumbers], GetPhoneNumber, SubscribeApp
  API->>M: RegisterPhone con PIN aleatorio (solo si NO es Coexistence)
  API->>M: leer plantillas (Coexistence) o leer+crear faltantes (resto)
  API->>API: upsert WhatsAppAccount (token y PIN cifrados)
  API->>M: smb_app_data contactos, luego historial (solo Coexistence)
```

- Servicio: `connectWhatsAppEmbedded` `web/api/whatsapp-service.ts:380`; manual `:372`.
- Handler: `ConnectEmbedded` `api/features/whatsapp/handlers/whatsapp-handler.go:80`; `ConnectManual` `:176`. Middleware/permiso: `rp(db,"MANAGE_WHATSAPP")` `api/routes/whatsapp_routes.go:44-45`.
- Precondición: `META_APP_ID`, `META_APP_SECRET` y `META_ES_CONFIG_ID` configurados, si no 503 `E-WA-005` (`whatsapp-handler.go:99-101`). Cifrado disponible o `E-WA-006` (`:102-105`).
- Se verifica propiedad del número **antes** de gastar el code de un solo uso (`:107-112`); si Meta solo da la WABA se resuelve el phone id listando números (`:122-135`).
- Coexistence NO registra el número (Meta ya lo registró) (`:154-171`); el resto genera un PIN aleatorio, lo registra y lo guarda cifrado.
- Plantillas al conectar: `connectTemplates` (`:224-229`): Coexistence solo **lee** estados (Meta bloqueó números al crearles plantillas, ver `docs/research/whatsapp-bloqueos-plan-de-pruebas.md`, error 10); el resto **crea las faltantes**. Espera máx. 5 s (`templateWait`, `:215`); si Meta tarda, responde y termina en segundo plano (`:236-275`).
- `saveConnection` (`:278-350`): sella el token, hace upsert de la cuenta (en reconexión conserva ajustes de recordatorios, `:317-338`), estado `connected`, reinicia campos de sync de app data, guarda estados de plantillas.
- Solo Coexistence: tras guardar, `requestAppDataSync` pide a Meta contactos y luego historial (una sola vez cada uno, sin reintentos; un fallo no rompe la conexión; espera 3 s y sigue en segundo plano): `api/features/whatsapp/handlers/app-data-sync.go:16-65` (func `:23`, `:38`), llamado en `whatsapp-handler.go:163-169`.
- Cada intento (incluso fallido) deja una línea Info `whatsapp connect` con tiempos por paso, sin token ni code (`whatsapp-handler.go:85-98`).
- Frontend: la hoja espera hasta 45 s el mensaje del popup (`web/hooks/use-embedded-signup.ts:19`, `:128-139`); en Coexistence no se envían `extras.features`, en API en la nube se desactiva `whatsapp_business_app_onboarding` (`:148-160`).
- Conexión manual: valida credenciales con `GetPhoneNumber`, suscribe la app, no registra ni pide sync (`whatsapp-handler.go:176-218`).

**3. Estados.** Ver F12 (estado de cuenta).

**4. Entradas/salidas.** Entrada: menú Configuración → WhatsApp (`web/routes/routes.tsx:636`); en la bandeja, el enlace `WhatsAppSettingsLink` (`web/pages/whatsapp/whatsapp-page.tsx:76`). Salida: la tarjeta pasa a "Conectado", muestra estado de plantillas y barra de uso.

**5. Errores.** 400 `E-WA-002` payload inválido; 400 `E-WA-003` credenciales/code inválido (`:112-116` aprox., `:137-141`); 409 `E-WA-007` número de otra clínica (`:633-647`); 502/Graph `E-WA-004` vía `graphFailure` (`:665`); `E-WA-027` si no se resuelve el número (`:649-664`). En UI: timeout 45 s o SDK no cargable → toast (`use-embedded-signup.ts:115`, `:137`). Si el usuario sale de Ajustes a mitad, el servidor termina igual pero la UI no se refresca (guía §6, *(inferido)* del hook: `mounted` evita `setState`, `use-embedded-signup.ts:72-73`).

---

## F2. Plantillas: sincronizar, crear faltantes, revisión de Meta

**1. Actor y disparador.** `MANAGE_WHATSAPP`: botones "Sincronizar" y "Crear plantillas faltantes" del banner (`web/sections/settings/whatsapp-templates-banner.tsx:80`, `:142`; handlers `whatsapp-settings.tsx:97-112`). Automático: webhook `message_template_status_update`.

**2. Cadena.**
- `POST /whatsapp/template/sync` → `SyncTemplate` (`whatsapp-handler.go:379`): una lectura a Graph, nunca crea; guarda estados y refleja el del recordatorio en la cuenta (`storeTemplateStates` `:426-442`).
- `POST /whatsapp/template/create-missing` → `CreateMissingTemplates` (`:399`): lee, y si el listado es completo crea una por una las faltantes, parando en el primer error de Graph; el portal-code va al final y es opcional (`api/features/whatsapp/services/templates.go:294-345`). Error 10 de Graph → 422 `E-WA-029` (`whatsapp-handler.go:407-411`); listado incompleto → 422 `E-WA-030` (`:412-415`).
- Webhook: `processTemplateStatus` guarda la decisión de Meta para todas las cuentas de esa WABA (`webhook-handler.go:738-764`).
- También crean plantillas fuera de este dominio: `EnsurePortalTemplate` del portal (`api/features/portal/services/delivery.go:264-299`; en Coexistence solo lee) y una migración de código (`api/migrations/code-migrations/2026/add_whatsapp_templates_and_limit.go:68`).
- Resumen de preparación (`missing`/`rejected`/`pending`/`ready`, ignora las opcionales): `templates.go:426-450`; banner en `whatsapp-templates-banner.tsx:40-62`.

**3. Estados de plantilla** (valores de Meta; `""` = no creada o no leída).

```mermaid
stateDiagram-v2
  [*] --> SinCrear
  SinCrear --> PENDING: create-missing / conexion (no Coexistence)
  PENDING --> APPROVED: webhook status_update
  PENDING --> REJECTED
  APPROVED --> PAUSED
  APPROVED --> DISABLED
  PAUSED --> APPROVED
  REJECTED --> [*]: no hay forma de reenviar desde la app
```

Solo `APPROVED` permite enviar: se revisa en cada punto de envío y de nuevo en `sendTemplate` (fail closed) `sender.go:189-205`, `templates.go:402-406`.

**4.** Entrada: banner en Ajustes; salida: toasts por el servicio (`notifyError`).

**5. Errores.** Plantilla no aprobada → 409 `E-WA-021` / `E-WA-009`. `REJECTED` y `DISABLED` sin acción de reenvío en UI *(ver Hallazgos)*.

---

## F3. Ajustes de recordatorios y mensaje de no-asistencia

**1.** `MANAGE_WHATSAPP` en Ajustes: interruptor de recordatorios, hasta 3 antelaciones (48/24/12/2/1 h), interruptor "mensaje de no-asistencia" (`web/sections/settings/whatsapp-settings.tsx:379-480`; opciones `web/api/whatsapp-service.ts:316-318`).
**2.** `PUT /whatsapp/settings` → `UpdateSettings` (`whatsapp-handler.go:446`): valida 1–168 h, máx. 3, lista no vacía si activa (`schedule.go:75`); guarda `reminders_enabled`, `reminder_offsets`, `no_show_message_enabled`. 404 `E-WA-001` si no hay cuenta; 400 `E-WA-008` offsets inválidos.
**3.** Cada control se deshabilita si su plantilla no está `APPROVED` (`whatsapp-settings.tsx:152-153`, `:396`, `:461`). Una cuenta nueva empieza con recordatorios activos y offsets por defecto (`whatsapp-handler.go:26-27`, `:328-329`).
**5. Errores.** El botón "Enviar prueba" solo se bloquea con `token_invalid`, no con `app_disconnected` (`whatsapp-settings.tsx:478`; ver Hallazgos).

---

## F4. Recordatorios automáticos de cita

**1. Actor y disparador.** Sistema: el scheduler cada minuto (`reminder-scheduler.go:50-58`).

**2. Cadena.**

```mermaid
flowchart LR
  T[Tick cada 1 min] --> A[Cuentas connected + reminders_enabled + plantilla APPROVED]
  A --> Q[queueTenant: citas scheduled/confirmed de pacientes con opt-in]
  Q --> D{DueOffset}
  D -->|toca| I[INSERT WhatsAppMessage queued, unico appointment_id+offset]
  I --> P[Publish whatsapp.send]
  P --> C[Sender.Send consumer]
  C --> G[Graph SendTemplate]
  G --> S[sent -> webhook delivered/read/replied]
  T --> R[recoverStuckSending + republishStale + noShows.PublishDue]
```

- Selección: `reminder-scheduler.go:60-78`, `:80-124`. Una ventana `o` está vencida cuando el inicio cae en `(now, now+o]`; si varias lo están solo sale la menor (`api/features/whatsapp/services/schedule.go:47-72`). Idempotencia por índice único `(appointment_id, offset_hours)` (`reminder-scheduler.go:127-150`).
- Consumer `Sender.Send` (`sender.go:112-170`): reclama `queued→sending`; carga cuenta+token (`:313-326`); revalida cita aún `scheduled/confirmed` y futura, consentimiento, teléfono E.164 (`:328-366`); revalida plantilla aprobada; revisa tope mensual (falla abierta si el conteo falla `:150-153`); envía.
- Reintentos: error retryable (5xx, 429, códigos temporales, transporte) devuelve a `queued` y usa la escalera de reintentos de RabbitMQ (`sender.go:239-249`, `:90-97`). Recuperación: `sending` > 15 min vuelve a `queued`; `queued` > 15 min se republica (`reminder-scheduler.go:154-184`).
- Efectos: mensaje en el hilo de la conversación (`sender.go:211-229`), contador de uso y avisos 80/100 % (F11).

**3. Estados del mensaje saliente.**

```mermaid
stateDiagram-v2
  [*] --> queued
  queued --> sending: consumer reclama
  sending --> sent: Meta acepta
  sending --> queued: error retryable
  sending --> failed: error Meta / telefono / sin cuenta
  sending --> skipped: cita inactiva, sin opt-in, tope, plantilla no aprobada
  sent --> delivered
  delivered --> read
  sent --> replied: Confirmar/Cancelar
  delivered --> replied
  read --> replied
  sent --> failed: status failed del webhook
```

Orden y reglas de avance: `message.go:82-93`, `:185-204`.

**4.** Salida: hilo en la bandeja y pestaña "Envíos" (`web/sections/whatsapp/sent-messages.tsx`).

**5. Errores.** `not_connected`/`token_unusable` si la cuenta no está `connected` (`sender.go:313-326`); `invalid_phone`, `no_phone`, `appointment_inactive`, `no_opt_in`, `monthly_limit`, `template_not_approved` (`message.go:96-116`). Error de autenticación (190/10/200/401) marca la cuenta `token_invalid` (`sender.go:261-263`, `:373`; `core/whatsapp/client.go:107-111`). Nota: los recordatorios pueden salir de noche; solo el no-show respeta horario 08–20 (`schedule.go:106-125`; ver Hallazgos).

---

## F5. Respuesta del paciente al recordatorio (Confirmar / Cancelar) y baja (STOP)

**1. Actor y disparador.** Paciente toca un botón de la plantilla o escribe STOP/BAJA/etc. Llega por `POST /api/v1/webhooks/whatsapp` (`whatsapp_routes.go:32-33`).

**2. Cadena.**
- Webhook público: valida firma HMAC `X-Hub-Signature-256` (401 `E-WA-012`), tope 4 MB; con firma válida siempre responde 200 (`webhook-handler.go:101-121`). `GET` hace el handshake con `hub.verify_token` (`:90-97`).
- `processMessages` (`:153-205`): resuelve el tenant por `phone_number_id` (nunca por el payload), aplica estados (`applyStatus` `:509`), guarda el entrante en la conversación (`recordInbound` `:440`; ignora reintentos de Meta) y notifica a la bandeja (`NotifyInbound`).
- Botón `confirm:<id>`/`cancel:<id>` → `applyReply` → `answer` (valida: mensaje del mismo tenant, mismo teléfono, cita el mensaje correcto, no respondido antes; marca `replied` con UPDATE condicional) (`:565-630`) → `applyToAppointment` (`:661-689`): confirmar solo si `scheduled`; cancelar si `scheduled` o `confirmed`.
- Efectos al cambiar la cita: sincroniza Google Calendar (goroutine, `:679-681`), notificación in-app a todos los miembros de la clínica con enlace `/clinical/appointments` (`notify` `:691-736`), y al cancelar el hueco se ofrece a la lista de espera (`slotsFreed().AppointmentFreed` `:684-687`, definido en `slot-offer-reply.go:30-35`).
- STOP: `OptOutRequested` (palabras `STOP, BAJA, PARAR, DETENER, DARME DE BAJA, NO ENVIAR`; `core/whatsapp/webhook.go:259-265`) → `applyOptOut` quita consentimiento (origen `whatsapp_stop`) a todos los pacientes con ese número (`webhook-handler.go:631-659`).

**3.** Cita: `scheduled → confirmed`, `scheduled|confirmed → cancelled` (otros estados no se tocan).

**4.** Salida: notificación a la campana, "✓ Confirmó" en el hilo.

**5. Errores.** Respuesta de otro número, que cita otro mensaje o ya contestada: se ignora con log Warn (`webhook-handler.go:595-611`). Mensaje de test (sin cita): solo marca respondido (`:557-559` aprox., `applyReply`). *No se envía ningún acuse al paciente por Confirmar/Cancelar (inferido: no hay `sendSystem` en `applyReply`).*

---

## F6. Consentimiento por WhatsApp (pregunta "¿SÍ?")

**1.** Un paciente sin consentimiento escribe texto a la clínica. **2.** `handleConsent` (`consent-flow.go:21`): si ya se le preguntó y responde SÍ/SI/ACEPTO/OK → `acceptOptIn` marca `whatsapp_opt_in=true` (origen `whatsapp`) a todos los pacientes del número y confirma (`:75-110`); si no, `askOptIn` (`:36-73`) pregunta una sola vez por conversación (claim atómico por `opt_in_requested_at`). No pregunta si hubo STOP, si el número no coincide con ningún paciente, si todos ya consintieron o si los recordatorios no pueden enviarse (`CanSendReminders`, `models/account.go:153`). Mensajes `kind=system`: gratis, no cuentan (`message.go:20-23`). Un "SÍ" que responde a la pregunta no pasa al bot (`webhook-handler.go:190-198`).
**5. Errores.** Si el envío de la pregunta falla igual queda como "preguntada" y no se reintenta (guía §6).

---

## F7. Bandeja de conversaciones (recibir, responder, plantilla, vincular paciente)

**1.** Usuario con `USE_WHATSAPP_INBOX` abre `/whatsapp` (menú con contador de no leídos: sondeo cada 15 s `web/sections/template/dashboard-template.tsx:81`, `:174`). `?c=<id>` abre conversación, `?tab=sent` el log de envíos (`web/pages/whatsapp/whatsapp-page.tsx:36-39`).

**2. Cadena por acción** (todas bajo `rp(db,"USE_WHATSAPP_INBOX")`, `whatsapp_routes.go:57-69`):

| Acción UI | Servicio web | Endpoint → handler |
|---|---|---|
| Lista (sondeo 15 s, `conversation-list.tsx:12`) | `getWhatsAppConversations` `whatsapp-service.ts:447` | `GET /conversations` → `ListConversations` `conversation-handler.go:38` |
| Abrir hilo (sondeo 5 s, `conversation-thread.tsx:38`) | `getWhatsAppConversation/Thread` `:470`, `:479` | `GET /conversations/:id`, `/:id/messages` `:98`, `:108` |
| Marcar leído al abrir | `markWhatsAppConversationRead` `:503` | `POST /:id/read` `:202` (también marca notificaciones leídas `:214`) |
| Responder texto libre | `sendWhatsAppReply` `:493` | `POST /:id/messages` → `SendReply` `:151`; 409 `E-WA-017` si pasaron 24 h; 400 si >4096 |
| "Nuevo mensaje" / "Enviar plantilla" | `startWhatsAppConversation` `:551`, `sendWhatsAppTemplate` `:564` | `POST /conversations/start`, `/:id/template` → `template-handler.go:66`, `:103` |
| Vincular número desconocido a paciente | `linkWhatsAppConversationPatient` `:511` | `PUT /:id/patient` → `LinkPatient` `:223` |
| Crear paciente desde el chat | `createWhatsAppConversationPatient` `:528` | `POST /:id/patient` con `CREATE_PATIENT` extra → `:267` (respeta `max_patients`; consentimiento queda apagado) |
| Escribir desde ficha del paciente | `OpenChatButton` `web/pages/clincal/patient/medical-record-list.tsx:237` | abre la conversación o el diálogo con paciente preseleccionado |
| Avisos (toast+sonido) | `use-whatsapp-message-alerts.ts`, enganchado en `use-notifications-poll.ts:12` | polling de notificaciones |

- Envío de plantilla (`prepareTemplate` `template-handler.go:140`): orden de comprobaciones: consentimiento (409 `E-WA-020`), cuenta conectada, plantilla `APPROVED` (409 `E-WA-021`), cita del paciente si la plantilla la requiere (400 `E-WA-022`), tope mensual (403 `E-WA-023`). Registra el mensaje (`kind=template`, con usuario remitente) y lo envía en línea (`sendTemplate` `:191-228`).
- Entrantes: `NotifyInbound` crea/actualiza una notificación por usuario y conversación no leída (`notifications.go:42-89`); un botón "Reagendar" o "Lo quiero" también pasa por aquí.
- Eco y historial de Coexistence: ver F10.
- Respuesta libre no cuenta para el tope (`kind=reply`).

**3.** Ventana de 24 h: `WindowOpen` (`models/conversation.go:85-88`; `services/conversations.go:334`).

**5. Errores.** 404 `E-WA-015` conversación de otro tenant; 409 `E-WA-028` ya vinculada; 502 `E-WA-013` si Meta rechaza (el mensaje queda `failed` en el hilo).

---

## F8. Mensaje de no-asistencia y botón "Reagendar"

**1.** Disparador: una cita se marca `no_show` por recepción (handler de citas) o por el scheduler de no-show: `api/features/clinical/handlers/appointment-handler.go:535-537`, `api/features/clinical/workers/no-show-scheduler.go:144`.

**2. Cadena.** `NoShowMessages.Marked` (`services/no-show.go:58`): requiere cuenta `connected` con `no_show_message_enabled`, plantilla `pengi_cita_no_asistio` aprobada, paciente con opt-in y teléfono válido, y cupo; lo deja `queued` con `send_after` si cae fuera de 08–20 h (`schedule.go:106-125`); publica a `whatsapp.send`; `PublishDue` (cada tick) publica los diferidos (`no-show.go:171-200`). Un solo mensaje por cita, para siempre (índice único + offset especial). Si se corrige la marca antes de salir, `Corrected` lo retira (`:157`); volver a marcar lo revive (`:107-155`). `Sender.sendNoShow` revalida todo (`:216-283`).
Botón "Reagendar" (`reschedule:<id>`) → `applyReschedule` (`reschedule-reply.go:31`): marca respondido, si la clínica tiene reserva online contesta con el enlace del portal (`kind=system`, gratis); si no, o si ese texto falla, notifica a los usuarios con bandeja (`NotifyRescheduleRequest` `notifications.go:133`). **No toca la cita.**

**3.** Estados: igual que F4 más `skipped` con `no_show_corrected` / `no_show_disabled`.
**5. Errores.** Si la plantilla no estaba aprobada o el tope lleno en el momento de marcar, el mensaje **no** se crea y no se reintenta después (`no-show.go:58-90`; ver Hallazgos).

---

## F9. Oferta de turno de lista de espera por WhatsApp (envío y "Lo quiero")

Dominio dueño: lista de espera; aquí solo lo que cruza.
- Envío: `Offers.Offer` (`api/features/waitlist/services/offer.go`, `whatsAppAccount` `:58-85`, claim + envío `:150-246`): exige plan con WhatsApp, cuenta `connected`, plantilla `pengi_turno_disponible` aprobada, consentimiento, teléfono, cupo; registra `kind=slot_offer` en el hilo y lo envía con `DeliverTemplate`. Si falla, restaura la entrada (`restore` `:218-231`).
- "Lo quiero" (`slot_offer:<id>`) → `applySlotOffer` (`slot-offer-reply.go:37`): marca respondida, `OfferAccepted` en la entrada, contesta con enlace de reserva (system) o notifica a quienes tienen `MANAGE_APPOINTMENT`/`USE_WHATSAPP_INBOX` (`waitlist/services/slots.go:180-215`). No reserva ni retiene el hueco.
- Retroalimentación: una cancelación por botón del recordatorio libera el hueco hacia la lista de espera (F5).

---

## F10. Webhooks de cuenta, eco e historial (Coexistence)

**Cadena** (`Process`, `webhook-handler.go:124-151`):

| Campo de Meta | Qué hace | Línea |
|---|---|---|
| `account_update`, `account_review_update`, `account_alerts` | Se guarda **siempre primero**, sea cual sea su forma, en `whatsapp_account_events` (sin `tenant_id` a propósito, deduplicado por huella) y se loguea (Warn si es violación/baja/revisión no aprobada) | `account-event.go:25-61`; modelo `models/account-event.go` |
| `account_update` `PARTNER_REMOVED` | `connected → app_disconnected` (solo la cuenta nombrada; si no, las de esa WABA) | `webhook-handler.go:368-421` |
| `account_update` `ACCOUNT_RECONNECTED` | `app_disconnected → connected` (un `token_invalid` nunca se revive) | `:368-421` |
| Otros `account_update` (`ACCOUNT_VIOLATION`, `DISABLED_UPDATE`, `ACCOUNT_RESTRICTION`) | Solo se almacenan; **no cambian ninguna cuenta ni avisan a nadie** | `account-event.go:61`, `webhook-handler.go:396-405` |
| `smb_message_echoes` | Mensajes que la clínica escribió en la app WhatsApp Business: se guardan (`kind=app`, sin cobro) y silencian al bot 12 h | `:207-261`, `bot-reply.go:36`, `:225-232` |
| `history` | Importa chats previos en bloques: no cuentan como no leídos, el bot no responde, no se actúa sobre STOP/botones, nadie recibe notificación; un bloque con error 2593109 = la clínica no compartió | `:263-366` |
| `smb_app_state_sync` | Se ignora a propósito (contactos personales) | `:140-143` |
| `message_template_status_update` | F2 | `:738` |
| `messages.statuses` | `sent/delivered/read/failed`; guarda `error_code`/`error_detail`; rastrea pago (F12) | `:509-565` |

**Estados de cuenta.**

```mermaid
stateDiagram-v2
  [*] --> connected: conectar
  connected --> token_invalid: error 190/10/200/401 al enviar
  connected --> app_disconnected: PARTNER_REMOVED
  app_disconnected --> connected: ACCOUNT_RECONNECTED
  token_invalid --> connected: reconectar (nuevo token)
  connected --> [*]: Desconectar (borrado fisico)
  app_disconnected --> [*]: Desconectar
  token_invalid --> [*]: Desconectar
```

Definición: `models/account.go:19-31`. UI: etiqueta y pista por estado en `web/sections/settings/whatsapp-settings.tsx:234-240`, `:325-327`.

**5. Errores.** Payload ilegible → 200 y log (`webhook-handler.go:111-114`). Evento de número desconocido → log Info y se descarta (`:164-170`). La firma inválida es el único caso de 401.

---

## F11. Tope mensual por plan y avisos de uso

**1.** Cada envío de plantilla cuenta; la clínica tiene `max_whatsapp_messages` (-1 = ilimitado, sin plan/empresa = ilimitado: `services/usage.go:55-61`). **2.** `canSendTemplate` (`usage.go:100-112`) se consulta en recordatorios, no-show, plantillas de bandeja, prueba, oferta de lista de espera y avisos del portal. Al llegar: recordatorios y no-show quedan `skipped monthly_limit`; las acciones manuales responden 403 `E-WA-023`/`plan.limit.whatsapp_messages` (`template-handler.go:231`). Notificaciones al 80 % y 100 %, una vez por mes y tipo, a quienes tienen `MANAGE_WHATSAPP` (`usage.go:121-172`). `GET /whatsapp/usage` (MANAGE o INBOX; `whatsapp_routes.go:54`) alimenta la barra de Ajustes y el diálogo "Nuevo mensaje" (`web/sections/whatsapp/template-message-dialog.tsx:136`). El tope se edita en backoffice (`apps/backoffice/src/pages/plans/plan-limits-editor.tsx`, por la guía §5).

---

## F12. Estado de pago (error 131042)

**Cadena.** Meta rechaza el envío con 131042 (de forma síncrona en `deliver` `sender.go:263-269`, o asíncrona en un `status: failed` del webhook `webhook-handler.go:550-563`) → `payment_status = needs_payment` (`services/payment.go:10-15`). Un mensaje `delivered`/`read` lo devuelve a `ok`. UI: aviso "requiere pago en Meta" con enlace en Ajustes (`whatsapp-settings.tsx:140`, `:338-346`). El estado nunca bloquea envíos: solo informa. La guía dice que esto es "mejora pendiente" (§4) pero ya está implementado (ver Divergencias).
**Salud del número (quality rating).** `GetPhoneNumber` lee `quality_rating` pero nunca se guarda ni se muestra (`core/whatsapp/client.go:519-533`): **no existe chequeo de salud** (ver Hallazgos).

---

## F13. Asistente IA por WhatsApp (bot)

**1. Actor y disparador.** Configuración: `MANAGE_WHATSAPP` en Ajustes (`web/sections/settings/whatsapp-bot-settings.tsx`). Ejecución: cada mensaje entrante de un paciente (texto, o audio/imagen/documento) llega al webhook.

**2. Configuración.** `GET/PUT /whatsapp/bot`, `POST /whatsapp/bot/test` (`whatsapp_routes.go:48-50`; servicio `web/api/whatsapp-service.ts:629-647`). Activar exige todos los requisitos (plan con WhatsApp **y** IA, opt-in de IA de la clínica, proveedor configurado, WhatsApp conectado, horario, dirección, al menos una FAQ) o 422 `E-WA-024` con la primera clave faltante; desactivar siempre se permite (`bot-settings-handler.go:100-139`; requisitos `api/features/ai/services/bot_knowledge.go:154-172`). "Probar" no envía ni cuenta, con límite de frecuencia por tenant (429 `E-WA-026`) (`:141-168`). Se devuelve el porcentaje de presupuesto de IA, nunca dólares (`api/features/ai/services/budget.go:15-46`).

**3. Ejecución** (`queueBot` `bot-reply.go:82`, `runBot` `:132`, `decideBot` `:198`):

```mermaid
flowchart TD
  M[Mensaje entrante] --> C{Flujo de consentimiento?}
  C -->|pregunta enviada o respuesta SI| X[No hay bot, un solo mensaje automatico]
  C -->|no| Q[queueBot: 16 workers, goroutine]
  Q --> E{Bot activo y requisitos vigentes?}
  E -->|no| Z[Silencio]
  E -->|si| O{Es emergencia?}
  O -->|si| EM[Texto fijo 911 + marca humano, throttle 10 min, tope diario clinica]
  O -->|no| H{Dentro de horario y DuringOfficeHours=false?}
  H -->|si| Z
  H -->|no| W{Ventana 24h abierta, sin STOP, sin humano en 12h, sin handoff pendiente?}
  W -->|no| Z
  W -->|si| L{Limites: clinica 300/dia, chat 6/dia, no es texto}
  L -->|excede| HO[Handoff: texto fijo + marca humano + notifica]
  L -->|ok| P[BotPrecheck: pide persona, salud, muy largo, letras mixtas]
  P -->|match| HO
  P -->|no| AI[Modelo con solo FAQ/horario/direccion]
  AI --> G{Guarda de respuesta aprobada?}
  G -->|si| R[Responde + enlace de reserva si pide cita]
  G -->|no / cuota / proveedor / no en FAQ| HO
```

- Reclamo idempotente por `wam_id` (`WhatsAppBotEvent`) (`:149-160`); una lock por conversación, válida solo en un proceso (`:60-65`, `:130-...`).
- Handoff: marca `needs_human_at` y notifica a usuarios con bandeja (`flagForHuman` `:391`, `NotifyBotHandoff` `notifications.go:172`); el bot calla 24 h (`models/conversation.go:67`) o 12 h tras responder una persona o tras un eco de la app (`bot-reply.go:36`). El hilo muestra el aviso con la razón (`web/sections/whatsapp/conversation-thread.tsx:278-289`).
- Cuota/presupuesto: la unidad es la conversación, no el mensaje; presupuesto mensual USD por plan (`max_ai_budget_usd`, por defecto 10; -1 ilimitado). Agotado → `quota` → handoff, nunca error al paciente (`ai/services/bot.go:19-31`, `:89-135`, `:168-176`). Mensajes del bot son `kind=bot`, gratis y fuera del tope de WhatsApp (`message.go:60`).
- Auditoría: `BOT_<ACCION>` solo con códigos de acción/razón, nunca el texto (`bot-reply.go:421-429`).
- **Qué no hace:** no consulta citas, resultados ni datos del paciente; la IA solo ve el material de la clínica.

**5. Errores.** Fallo al enviar la respuesta → se convierte en handoff `send_failed` (`bot-reply.go:176-180`). Overload de workers → emergencias se responden en línea; el resto se marca para recepción (`:96-105`).

---

## F14. Enviar prueba y desconectar

- **Enviar prueba** (`POST /whatsapp/test` `whatsapp-handler.go:511`): MANAGE; plantilla del recordatorio aprobada y cupo; consume cupo; datos de ejemplo. UI: `send-test-dialog.tsx`.
- **Desconectar** (`DELETE /whatsapp/account` `:478`): borrado físico de la cuenta (para poder reconectar el mismo número) y de los estados de plantilla; el historial de mensajes y conversaciones se conserva; línea Info con tiempo conectado. **No** llama a Meta (no desuscribe la app ni da de baja el número) (`:478-507`). UI: diálogo de confirmación `whatsapp-settings.tsx:561-566`. Tras desconectar, los recordatorios en cola fallan `not_connected` (`sender.go:313-326`).

---

## F15. Mensajes que otros dominios mandan por este canal

Portal del paciente: código de acceso (`portal_code`, `portal/services/delivery.go:204-219`) y avisos de reserva confirmada/no confirmada (`portal/services/notices.go:126-189`); todos pasan por `Sender.DeliverTemplate` y por el tope mensual. Si la plantilla no está aprobada, el portal cae a correo (*(inferido)* por el comentario de `delivery.go:255-263`).

---

## Entradas/salidas con otros dominios

**Salidas (este dominio llama a otros):**
- Clínica: lee y actualiza citas (`webhook-handler.go:661-689`), pacientes y consentimiento (`:631-659`, `consent-flow.go:75-110`), crea pacientes (`conversation-handler.go:267`), consulta doctores (`services/no-show.go:272`).
- Google Calendar: `CalendarSync.SyncStatusChange` tras confirmar/cancelar (`webhook-handler.go:679-681`; implementa `clinical_handlers.AppointmentHandler`, cableado en `api/routes/whatsapp_routes.go:31`).
- Notificaciones in-app (inbox, resultado de cita, uso, handoff): `webhook-handler.go:691-736`, `services/notifications.go`, `services/usage.go:121-172`.
- Lista de espera: libera hueco al cancelar (`webhook-handler.go:684-687`), registra aceptación (`slot-offer-reply.go:48`), notifica (`slot-offer-reply.go:67`).
- Portal: enlace de reserva (`reschedule-reply.go:51-57`, `slot-offer-reply.go:59-65`).
- IA: `ai_services.BotIsEmergency`, `LoadBotContext`, `CheckBotReadiness`, `Decide`, `MonthlyBudget` (`bot-reply.go:140-148`, `:243-250`, `bot-settings-handler.go:182-186`).
- Auditoría: `audit.RecordBotAction` (`bot-reply.go:428`).
- Planes/permisos: `subscription_middleware.RequirePermission`, `GetPlanLimitForCompany` (`services/usage.go:55-62`).
- RabbitMQ: cola `whatsapp.send` (`sender.go:25-60`).

**Entradas (otros dominios llaman aquí):**
- Clínica → no-show: `NoShowMessages.Marked/Corrected` desde `api/features/clinical/handlers/appointment-handler.go:535-537` y `api/features/clinical/workers/no-show-scheduler.go:144`.
- Lista de espera → envío de ofertas: `waitlist/services/offer.go:58-246` (usa `TemplateRows`, `CanSendTemplate`, `NormalizePhone`, `EnsureConversation`, `RecordOutbound`).
- Portal → `Sender.DeliverTemplate` y catálogo: `portal/services/notices.go:186-189`, `portal/services/delivery.go:204-219`, `:271-299`.
- IA/portal/lista de espera reutilizan utilidades de este paquete: `ClinicLocation`, `AppointmentStart`, `UsersWithPermission` (`waitlist/services/waitlist.go:26`, `portal/services/booking.go:53`, `ai/services/bot_knowledge.go:82`, `ai/services/budget.go:62`).
- Pacientes: marcado en lote del consentimiento `POST /clinical/patients/whatsapp-opt-in` (`api/routes/clinical_routes.go:50`, `web/api/clinical-service.ts:132`).
- Backoffice: límite `max_whatsapp_messages` y presupuesto de IA por plan (guía §5; `ai/handlers/backoffice-ai-handler.go:96-105`).

---

## Divergencias con specs/ADRs

| Dónde | Divergencia |
|---|---|
| Guía §1 "Al conectar se crean 5 plantillas" (`docs/backend/whatsapp-integration.md`) | El catálogo tiene **10** plantillas (`services/templates.go:65-118`) y en Coexistence al conectar **no se crea ninguna** (solo se leen), la creación es explícita (`whatsapp-handler.go:215-229`). El plan de bloqueos ya lo asume ("nada crea plantillas solo"). |
| Guía §4 "Mejora pendiente: mapear el error de pago a 'requiere pago en Meta'" | Ya implementado (`models/account.go:36-45`, `services/payment.go`, `whatsapp-settings.tsx:334-346`). |
| Guía §5 lista cuatro `kind` y no menciona `no_show`, `slot_offer`, `bot`, `app`, `portal_code`, `booking_*` | Existen y cuentan (o no) para el tope (`message.go:13-60`). |
| Guía §5 endpoints | Faltan `POST /template/create-missing`, `/bot`, `/bot/test`, `POST /conversations/:id/patient` (`whatsapp_routes.go:48-50`, `:70`). |
| Guía §5 "Guardarlos [los avisos de Meta] no cambia el estado de ninguna cuenta" | Cierto para el guardado, pero `PARTNER_REMOVED`/`ACCOUNT_RECONNECTED` sí cambian el estado (`webhook-handler.go:368-421`). La guía no documenta `app_disconnected`. |
| `CONTEXT.md` | No define ningún término de WhatsApp (conversación, ventana de 24 h, opt-in, Coexistence, plantilla, handoff). Glosario ausente. |
| ADR 0004 (mensajes de respuesta sin tipar) / claves i18n | El catálogo de plantillas y los textos al paciente (`PatientText`, `services/consent.go:43`) viven fuera del catálogo i18n de UI; aceptable y documentado en `templates.go:43-50`. |
| CLAUDE.md "Handlers retornan `envelope.Response`" | `Verify` (handshake) escribe con `c.String` (excepción documentada `webhook-handler.go:86-97`). OK. |
| CLAUDE.md "TenantScope heredado" | No usado en este dominio; se usa `tenantdb` (`tenantdb.For/ForTenant/System`). OK. |

---

## Hallazgos

| # | Sev. | Descripción | Referencia |
|---|---|---|---|
| 1 | alta | Las notificaciones de Meta sobre la cuenta (violación, baja, restricción, revisión) solo se guardan y logean: no hay endpoint, pantalla ni notificación a la clínica ni a Pengi. Una cuenta bloqueada se entera la clínica por fallos de envío (`failed`), no por un aviso. | `account-event.go:25-61`, `webhook-handler.go:124-151` |
| 2 | alta | Aviso "requiere pago" y estados `token_invalid`/`app_disconnected` solo se ven si el usuario entra a Ajustes; sin notificación in-app proactiva ni banner en la bandeja. Los recordatorios fallan en silencio (`not_connected`) mientras tanto. | `whatsapp-settings.tsx:138-140`, `sender.go:313-326` |
| 3 | media | `trackPayment` limpia `needs_payment` con cualquier `delivered/read`, incluso de mensajes de texto libre gratuitos (bot, respuestas, sistema) dentro de la ventana de 24 h; el pago de plantillas puede seguir roto y la bandera se borra. | `webhook-handler.go:550-563` |
| 4 | media | No hay chequeo de salud/calidad del número: `quality_rating` se pide y se descarta. Pendiente reconocido en la guía ("avisar si baja la calidad"). | `core/whatsapp/client.go:519-533` |
| 5 | media | `connected()` (usado por respuesta libre, plantilla, prueba, sync) no verifica `account.Status`: con `app_disconnected` o `token_invalid` el envío se intenta igual y termina en 502, y el botón "Enviar prueba" solo se bloquea para `token_invalid`. | `whatsapp-handler.go:616-631`, `whatsapp-settings.tsx:478` |
| 6 | media | Error 10 de Graph se trata como error de autenticación: un rechazo de permiso al enviar marca la cuenta `token_invalid` (la UI pide reconectar), aunque no sea un token caducado. | `core/whatsapp/client.go:107-111`, `sender.go:261-263` |
| 7 | media | El mensaje de no-asistencia que no se pudo encolar al marcar (plantilla `PENDING`, tope, sin cuenta) se pierde para siempre; no hay reintento al aprobarse la plantilla. Además un `skipped monthly_limit` queda definitivo (un solo mensaje por cita). | `services/no-show.go:58-90`, `:107-155` |
| 8 | media | Los recordatorios no respetan horario de envío (solo el no-show usa 08–20 h): una cita a las 07:00 con aviso de 12 h manda de noche. | `schedule.go:106-125`, `reminder-scheduler.go:80-124` |
| 9 | media | El scheduler y el sender no comprueban que el plan siga incluyendo WhatsApp: tras un downgrade, una cuenta ya conectada sigue enviando recordatorios y consumiendo mensajes (solo las rutas HTTP tienen gating por plan). | `reminder-scheduler.go:60-78`, `sender.go:112-170`, `whatsapp_routes.go:40-70` *(inferido: no hay chequeo de plan en esas rutas de código)* |
| 10 | media | El historial importado por Coexistence se guarda como `direction=outbound, kind=app`; `ListMessages` filtra solo por `outbound`, así que el log "Envíos" puede llenarse con historial antiguo de la app (el filtro de tipo de la UI no incluye `app`). | `services/conversations.go:258-264`, `whatsapp-handler.go:572-588`, `web/sections/whatsapp/sent-messages.tsx:15-21` |
| 11 | media | Plantillas `REJECTED`/`PAUSED`/`DISABLED` no tienen acción en UI para corregir/reenviar; "Crear faltantes" solo crea las inexistentes y nunca toca las ya existentes (aunque rechazadas). | `services/templates.go:294-345`, `whatsapp-templates-banner.tsx:116-142` |
| 12 | media | Un `account_update` de violación/baja no cambia el estado ni corta envíos: se sigue intentando enviar con una WABA deshabilitada (falla en Meta). | `webhook-handler.go:368-405` |
| 13 | baja | Filtro `appointment_id` de `GET /whatsapp/messages` y su tipo en el servicio no tienen llamador en la web (no hay historial por cita). | `whatsapp-handler.go:586-588`, `web/api/whatsapp-service.ts:181`, `:293` |
| 14 | baja | El filtro de tipo de "Envíos" solo cubre `reminder/template/reply/test`; no se puede filtrar `no_show`, `slot_offer`, `bot`, `system`, `portal_code`, `booking_*`. | `web/sections/whatsapp/sent-messages.tsx:15-21`, `message.go:13-50` |
| 15 | baja | Desconectar no avisa a Meta (no desuscribe app ni da de baja número); siguen llegando webhooks de esa WABA hasta que se limpie manualmente y un número desconectado puede quedar suscrito. | `whatsapp-handler.go:478-507` |
| 16 | baja | La conversación de bot usa un lock en memoria (válido solo con una instancia de API); con varias, dos mensajes del mismo chat pueden decidirse a la vez (el claim por `wam_id` evita solo el doble-respuesta de un mismo mensaje). | `bot-reply.go:60-65` |
| 17 | baja | Confirmar/Cancelar no envía acuse al paciente por WhatsApp (solo notificación a la clínica). *(inferido: ausencia de `sendSystem` en `applyReply`)* | `webhook-handler.go:565-583`, `:661-689` |
| 18 | baja | Guía desactualizada en varios puntos (5 plantillas, pago pendiente, tipos de mensaje, endpoints del bot): ver Divergencias. `CONTEXT.md` sin vocabulario de WhatsApp. | `docs/backend/whatsapp-integration.md` §1, §4, §5 |
| 19 | baja | Un `smb_app_data` fallido no tiene reintento ni indicador en UI (solo queda `app_data_sync_error` en BD, `json:"-"`); Meta exige reintentar dando de baja al cliente en 24 h. | `app-data-sync.go:38-65`, `models/account.go:84-90` |
| 20 | baja | `Receive` procesa todo en línea dentro de la petición HTTP (incluidos bloques de historial de hasta 3 MB); riesgo de que Meta reintente por timeout *(inferido)*. | `webhook-handler.go:101-121`, `:263-366` |

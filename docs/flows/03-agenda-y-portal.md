# 03 - Agenda, reservas y portal del paciente

Alcance: citas (agenda y sala de espera), médicos, horarios y bloqueos, tipos de cita, lista de espera, Google Calendar y portal del paciente (`apps/portal`) con su bandeja de solicitudes. Todo afirmación cita `path:line`; lo no trazado en código va marcado *(inferido)*. Rutas relativas a la raíz del repo.

Convenciones de lectura: `API` = `apps/api`, `WEB` = `apps/web/src`, `PORTAL` = `apps/portal/src`. Los citas de citas (appointments) viven en `features/clinical` (no en `features/agenda`); `features/agenda` solo guarda horarios, bloqueos, tipos y disponibilidad (`API/features/agenda/models/agenda.go:15-70`).

Decisión de producto respetada: el color de una cita NO deriva del estado. Se pinta con el color del médico o con `color_id` manual (`WEB/components/features/appointments/appointment-utils.ts:217-234`); el estado solo cambia opacidad/tachado (`appointment-block.tsx:68`) y el color de los carriles de la sala de espera (`waiting-room.tsx:291`).

---

## Mapa de entradas (UI -> permiso)

| Entrada | Ruta web | Permiso / feature | Ref |
|---|---|---|---|
| Agenda (calendario) | `/clinical/appointments` | READ_APPOINTMENT | `WEB/routes/routes.tsx:303`, `WEB/config/nav-config.ts:135` |
| Sala de espera | `/clinical/waiting-room` | READ_APPOINTMENT | `routes.tsx:313`, `nav-config.ts:142` |
| Lista de espera | `/clinical/waitlist` | READ_APPOINTMENT (editar: MANAGE_APPOINTMENT) | `routes.tsx:323`, `API/routes/waitlist_routes.go:38-43` |
| Solicitudes de cita | `/appointment-requests` | MANAGE_APPOINTMENT_REQUESTS + feature `patient_portal` (solo nav) | `routes.tsx:694`, `nav-config.ts:149-156` |
| Ajustes de agenda | `/settings/agenda` | ver F6 | `routes.tsx:622` |
| Ajustes de portal | `/settings/portal` | MANAGE_PATIENT_PORTAL + feature `patient_portal` | `routes.tsx:647-655` |
| Médicos | `/doctors`, `/doctors/create`, `/doctors/edit/:id` | MANAGE_DOCTORS | `routes.tsx:469-479` |
| Google Calendar | `/settings` (botón conectar) | sin permiso explícito | `API/routes/integration_routes.go` (ver F8), `WEB/pages/settings/settings-page.tsx:129-156` |
| TV sala de espera | `/display/pair`, `/display/waiting-room?token=` | token público | `routes.tsx:729-735` |
| Portal paciente | `/:slug`, `/:slug/entrar`, `/:slug/citas/nueva`, `/:slug/primera-cita` | sesión portal / guest | `PORTAL/routes/routes.tsx:10-15` |

---

## F1. Staff crea una cita

1. **Actor y disparador**: recepción o médico con MANAGE_APPOINTMENT; botón en el calendario (`appointment-calendar.tsx`, abre `appointment-form-dialog.tsx`), o atajo `?new=1` (`appointment-calendar.tsx:616`, nav `nav-config.ts:293`).
2. **Cadena**: formulario -> `createAppointment` (`WEB/api/clinical-service.ts:720`) -> `POST /clinical/appointments` -> `RequirePermission(MANAGE_APPOINTMENT)` (`API/routes/clinical_routes.go:159`) -> `AppointmentHandler.CreateAppointment` (`API/features/clinical/handlers/appointment-handler.go:307`).
   - Valida paciente del tenant (`:314`), resuelve médico con `doctor_services.Resolve` (preferencia: enviado, médico de cabecera del paciente; obligatorio si hay varios) (`:318-325`, `API/features/doctors/services/resolve.go:54-60`), valida tipo de cita activo y que lo atienda ese médico (`:331-333`, `API/features/agenda/services/appointment_type.go:24`), choque de horario con `overlapQuery` (mismo médico, estado distinto de `cancelled`) -> 409 `appointments.overlap.error` (`:337-343`, `:103-110`).
   - Crea con estado `scheduled` (`:355`) y recarga con paciente/médico.
   - Async: `go h.syncCreate(...)` crea el evento en Google Calendar si el tenant lo conectó (`:372-375`, `:65-81`).
3. **Efectos**: evento Google; el `ReminderScheduler` (cada minuto) encola el recordatorio WhatsApp para citas próximas (`API/features/whatsapp/workers/reminder-scheduler.go:50-80`, saliente, ver "Entradas/salidas"). La entrada de lista de espera del paciente pasa a `booked` de forma perezosa (`API/features/waitlist/services/waitlist.go:97-105`). Auditoría: `Appointment.IsAuditable` (`API/features/clinical/models/appointment.go:53`).
4. **Salidas/errores**: 400 datos inválidos, 404 paciente, 409 choque, errores de doctor/tipo (`doctor-support.go:23-33`). El formulario muestra aviso no bloqueante de disponibilidad (`WEB/components/features/agenda/availability-warning.tsx` -> `GET /agenda/availability`, `API/features/agenda/handlers/availability-handler.go:20`): el backend NO impide agendar fuera de horario/bloqueo (ver Hallazgos).

## F2. Estados de una cita y cambios de estado

```mermaid
stateDiagram-v2
    [*] --> scheduled: staff crea / portal aprueba o autoconfirma
    scheduled --> confirmed: paciente responde Confirmar (WhatsApp)
    scheduled --> arrived: sala de espera (drag)
    confirmed --> arrived
    arrived --> in_consultation: sala de espera (drag)
    in_consultation --> completed
    arrived --> completed
    scheduled --> completed: boton Completar (detalle)
    scheduled --> cancelled: staff, paciente (portal), WhatsApp Cancelar
    confirmed --> cancelled
    scheduled --> no_show: staff (tras empezar) o scheduler
    confirmed --> no_show
    no_show --> scheduled: correccion
    no_show --> arrived
    no_show --> completed
```

- **Disparadores**: (a) detalle de cita `setStatus` (`WEB/components/features/appointments/appointment-detail-dialog.tsx:75`; Completar `:174`, Cancelar `:184`, No asistió `:196` solo si ya empezó, correcciones de no_show `:215-240`, eliminar en estados cerrados `:248-250`); (b) sala de espera drag&drop entre carriles (`WEB/pages/clincal/waiting-room/waiting-room.tsx:360-366`); ambos -> `updateAppointmentStatus` (`clinical-service.ts:757`) -> `PUT /clinical/appointments/:id/status` (MANAGE_APPOINTMENT, `clinical_routes.go:161`) -> `UpdateStatus` (`appointment-handler.go:490`).
- **Validación**: solo pertenece al conjunto `scheduled|confirmed|arrived|in_consultation|completed|cancelled|no_show` (`:503-513`); NO hay matriz de transiciones (cualquier estado -> cualquier otro). `arrived` e `in_consultation` no tienen constante en el modelo (`models/appointment.go:14-20`).
- **Efectos de `UpdateStatus`**:
  - `no_show` nuevo -> encola mensaje WhatsApp de reprogramación (`h.noShows.Marked`, `:534-535`); salir de `no_show` -> retira el mensaje (`Corrected`, `:536-537`).
  - `cancelled` desde estado abierto -> `slots.AppointmentFreed` (avisa a staff si hay lista de espera que calza) (`:540-542`, `API/features/waitlist/services/slots.go:64-67`).
  - Google: estado cerrado (completed/cancelled/no_show) borra el evento; reabrir lo recrea; otro cambio lo actualiza (`:544-558`, `models/appointment.go:25-27`).
- **Otros dos orígenes de cambio**: respuesta del paciente al recordatorio (Confirmar -> `confirmed`; Cancelar -> `cancelled` desde scheduled/confirmed) en `API/features/whatsapp/handlers/webhook-handler.go:662-689` (notifica a todo el equipo `:691`, libera slot a lista de espera `:684-686`, sincroniza Google `:679-681`); cancelación desde el portal (F11) y scheduler de no-show (F5).
- **Completar no es automático**: guardar una historia clínica no marca la cita completada (ningún código lo hace; `record-handler.go:160-200` solo lee la cita). Ver Hallazgos.

## F3. Editar, reprogramar y eliminar una cita

- Editar: formulario -> `updateAppointment` (`clinical-service.ts:729`) -> `PUT /clinical/appointments/:id` (`clinical_routes.go:160`) -> `UpdateAppointment` (`appointment-handler.go:382`): parches parciales, valida cambio de médico (`doctor_services.ValidateChange`, `:430-436`), tipo (`:446-451`), choque de horario excluyendo la propia cita (`:469-473`), sincroniza Google (`:482-483`). No notifica a lista de espera ni al paciente (ver Hallazgos). El detalle solo ofrece Editar en estados "próximos" `scheduled|confirmed` (`appointment-utils.ts:72-74`, `appointment-detail-dialog.tsx:160-170`).
- Arrastrar para reprogramar en calendario: usa la misma `updateAppointment` *(inferido: `dragGhost`, `appointment-calendar.tsx:263`)*.
- Eliminar: `DELETE /clinical/appointments/:id` (`:566`); permitido en `scheduled|confirmed` o estados cerrados, rechazado en `arrived|in_consultation` (`:577-579`); si no estaba cerrada libera slot a lista de espera (`:586-588`) y borra evento Google (`:592-595`). Borrado lógico (gorm.Model).

## F4. Sala de espera y TV pública

- **Sala de espera (staff)**: `/clinical/waiting-room` carga `getTodayAppointments` (`clinical-service.ts:768`) -> `GET /clinical/appointments/today` (READ_APPOINTMENT, `clinical_routes.go:155`). Carriles scheduled(+confirmed)/arrived/in_consultation/completed; mover una tarjeta llama `updateAppointmentStatus` con rollback optimista (`waiting-room.tsx:53-60`, `:360-380`). Sin MANAGE_APPOINTMENT la tarjeta no se mueve (`:91`). Triaje: `PUT/GET /clinical/appointments/:id/vital-signs` (RECORD_VITAL_SIGNS, `clinical_routes.go:145-146`) - dominio clínico, solo se lista aquí.
- **TV pública**: staff con MANAGE_TEAM_MEMBERS obtiene/rota el token (`API/routes/tenant-routes.go:28-32`, `WEB/api/clinical-service.ts:822-844`, popover `tv-screen-popover.tsx`); la TV abre `/display/pair` (pega enlace/token, `WEB/pages/display/pair.tsx:35-40`) -> `/display/waiting-room?token=` -> `GET /public/appointments/today?token=` (sin auth, 60 req/min, `tenant-routes.go:36-38`; handler `API/features/tenants/handlers/tenant-handler.go:370-398`), que devuelve solo hora, estado y nombre abreviado (`:401-413`).
- Errores: token inválido -> 404 `tenant.display_token.error.invalid` (`:370-376`).

## F5. No-show (manual y automático) y mensaje de reprogramación

1. **Manual**: botón "No asistió" del detalle, visible solo tras la hora de inicio (`appointment-detail-dialog.tsx:192-201`), o carril de la sala. Correcciones a `scheduled/arrived/completed` (`:215-240`). Historial de ausencias del paciente: `GET /clinical/appointments/patient/:id/no-shows` (`clinical_routes.go:158`, `WEB/components/features/appointments/no-show-history.tsx`).
2. **Automático**: la clínica activa `UISettings.Agenda.AutoNoShow` en `/settings/agenda` (pestaña no_show, `WEB/pages/settings/agenda-settings.tsx:86,120`); el servidor fija `AutoNoShowSince` (`API/features/tenants/models/tenant-model.go:51-60`). `NoShowScheduler` corre cada 5 min (`API/features/clinical/workers/no-show-scheduler.go:16,65-72`, arrancado en `API/cmd/main.go:116`): marca `no_show` citas `scheduled|confirmed` cuyo fin + gracia ya pasó, posterior a `AutoNoShowSince` y sin historia clínica ese día (`:99-150`, `attended` `:153-172`), con auditoría usuario 0 (`:103`).
3. **Efectos**: borra evento Google (`:141-143`); `NoShowMessages.Marked` encola plantilla WhatsApp de reprogramación (`API/features/whatsapp/services/no-show.go:56-58`); si el paciente toca "reagendar", el webhook responde con el enlace de reserva del portal (`API/features/whatsapp/handlers/reschedule-reply.go:47-58`) o, sin portal, notifica a staff (`:60-61`).
4. No libera la lista de espera (el slot ya pasó, `slots.go:64-67`).

## F6. Horarios del médico, bloqueos, tipos de cita y disponibilidad

| Acción | UI -> servicio | Endpoint / permiso | Handler |
|---|---|---|---|
| Ver/editar horario semanal propio | `weekly-schedule-editor.tsx` -> `getSchedule/replaceSchedule` (`WEB/api/agenda-service.ts:143-151`) | `GET/PUT /doctors/me/schedule` (sin permiso; usuario vinculado a un médico) `API/routes/agenda_routes.go:41-42` | `schedule-handler.go:35,55` |
| Horario de otro médico | idem | `GET /doctors/:id/schedule` (READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS), `PUT` (MANAGE_DOCTORS) `agenda_routes.go:49-50` | `schedule-handler.go:25,45` |
| Bloqueos (vacaciones, feriados) propio / médico / clínica | `schedule-blocks-list.tsx`, `schedule-block-form.tsx` -> `createBlock...` (`agenda-service.ts:164-196`) | `/doctors/me/blocks`, `/doctors/:id/blocks`, `/agenda/blocks` (`agenda_routes.go:43-60`; clínica = MANAGE_DOCTORS) | `block-handler.go` |
| Tipos de cita (duración, color, `portal_bookable`, médicos) | `appointment-type-form.tsx`, `/settings/agenda` -> `agenda-service.ts:211-236` | `/agenda/appointment-types` (`agenda_routes.go:63-66`) | `appointment-type-handler.go:104,240` |
| Disponibilidad de un slot / rango | `availability-warning.tsx`, `use-agenda-range.ts` (`agenda-service.ts:246,265`) | `GET /agenda/availability`, `/agenda/range` (`agenda_routes.go:69-70`) | `availability-handler.go:20,54` |

- Reglas: horas "HH:MM" en pasos de 5 min, hasta "24:00" (`API/features/agenda/models/agenda.go:11-14`); el horario se reemplaza completo en transacción (hard delete, `schedule-handler.go:111-133`); bloqueo gana sobre todo, médico sin horario = `no_schedule` (`API/features/agenda/services/availability.go:75-80`); el horario de la clínica es la unión de los horarios de médicos activos (`clinic-hours.go:12-16`).
- Crear/editar un bloqueo devuelve `AffectedAppointments` (citas abiertas dentro del bloqueo) y la UI las muestra en `affected-appointments-dialog.tsx` (`block-handler.go:219-223`, `availability.go:190-195`); el backend no cancela, reprograma ni avisa.
- Borrar tipo: soft delete, las citas conservan su tipo (`appointment-type-handler.go:238-253`).
- `FreeSlots` (usado por portal y bot): dentro de horario, fuera de bloqueos, sin choque con citas (cualquier estado salvo cancelled) ni solicitudes portal pendientes vigentes (`API/features/agenda/services/slots.go:55-62,166-168`).

## F7. Médicos

- **Alta por admin**: `/doctors/create` -> `createDoctor` (`WEB/api/doctors-service.ts:144`) -> `POST /doctors` (MANAGE_DOCTORS, `API/routes/doctor_routes.go:48`) -> `DoctorHandler.CreateDoctor` (`doctor-handler.go:261`). Puede vincularse a un usuario (único por tenant, 409 `user_already_linked`, `:60-62`) o quedar sin cuenta (se lista e imprime, no firma, `models/doctor.go:8-9`).
- **Onboarding "¿atiendes pacientes?"**: `GET /doctors/status` y `POST /doctors/me` (MANAGE_DOCTORS o CREATE_MEDICAL_RECORD) crean el perfil propio (`doctor_routes.go:37-39`, `my-doctor-handler.go:56,99`); `PUT /doctors/me` edita perfil sin cambiar activo/vínculo (`:79-80`).
- **Migrados**: `needs_review` y `PUT /doctors/review` (`doctor_routes.go:49`, `doctor-handler.go:385`).
- **Activar/desactivar/eliminar**: `PUT /:id/activate|deactivate` (`doctor-handler.go:335-358`); `DELETE` solo si nada lo referencia, si no 409 `doctors.error.in_use` (`:361-373`, `API/features/doctors/services/references.go`). Desactivar no toca citas futuras, solicitudes portal ni lista de espera (ver Hallazgos).
- **`portal_bookable`** del médico (opt-in) solo lo escribe admin (`doctor-handler.go:281-282`, `models/doctor.go:26-28`).

## F8. Google Calendar

1. Settings (`settings-page.tsx:129-156`) -> `getGoogleAuthUrl` (`WEB/api/integration-service.ts:11`) -> `GET /integrations/google/auth-url` (auth+tenant, **sin** RequirePermission, `API/routes/integration_routes.go`, handler `google-handler.go:34`), con `state = slug del tenant` (`:48`, `API/core/google/calendar.go:237`).
2. Google redirige a `GET /integrations/google/callback` (pública) -> `Callback` (`google-handler.go:53`): decodifica el slug (`calendar.go:242`), busca tenant, guarda tokens en `TenantIntegration` (`models/tenant-integration.go`) y redirige a `/settings?google=connected|error`.
3. Sincronización: `syncCreate/Update/Delete` en goroutines desde crear/editar/estado/eliminar cita (`appointment-handler.go:65-141,372,482,544-558,592`); `getValidToken` refresca el access token si venció (`:163-186`); también `SyncCreated`/`SyncStatusChange` expuestos a portal, WhatsApp y scheduler (`:145-160`). Título del evento = título de cita (+ paciente, `:86-100`).
4. `DELETE /integrations/google/disconnect` y `GET /status` (`integration_routes.go`, `google-handler.go:116,131`).
5. Errores: todo fallo solo se registra (`logger.Warn`), el usuario no se entera; no hay reintento ni backfill de citas creadas antes de conectar.

## F9. Lista de espera (waitlist)

```mermaid
stateDiagram-v2
    [*] --> waiting: staff (POST) o paciente portal (POST /portal/waitlist)
    waiting --> offered: staff ofrece slot (WhatsApp o telefono)
    offered --> offered: otro slot distinto
    waiting --> booked: paciente obtiene cita (Refresh perezoso)
    offered --> booked
    waiting --> removed: staff o paciente
    offered --> removed
    waiting --> expired: fin de rango o 30 dias
    offered --> expired
```

(Estados `API/features/waitlist/models/waitlist-entry.go:14-20`; expiración/booked `services/waitlist.go:78-105`, se ejecuta antes de cada lectura, sin worker: `services/waitlist.go:103-104`.)

1. **Alta por staff**: `waitlist-entry-form.tsx` -> `createWaitlistEntry` (`WEB/api/waitlist-service.ts:156`) -> `POST /agenda/waitlist` (MANAGE_APPOINTMENT, `waitlist_routes.go:40`) -> `WaitlistHandler.Create` (`handlers/waitlist-handler.go:122`); `apply` valida paciente/médico/tipo/cita propia futura/rango y duplicado activo (`:354-396`, 409 E-WL-003).
2. **Alta por paciente**: en el portal, cuando el selector de horarios no tiene cupos, botón "Avísame" (`PORTAL/components/booking/waitlist-button.tsx`, `booking-flow.tsx:293-362`) -> `joinWaitlist` (`PORTAL/api/portal-service.ts:328`) -> `POST /portal/waitlist` (sesión + booking on, 5/min, `API/routes/portal_routes.go:131-133`) -> `BookingHandler.JoinWaitlist` (`features/portal/handlers/waitlist-handler.go:48`); solo pacientes con ficha (no guest), sin rango de fechas (30 días, `:17-22`). Salir: `DELETE /portal/waitlist/:id` (`:113`).
3. **Se libera un cupo** (disparadores): cita cancelada/eliminada por staff (`appointment-handler.go:540,586`), cancelada por el paciente en portal (`portal/handlers/booking-handler.go:651`), cancelada por WhatsApp (`webhook-handler.go:684`), solicitud portal rechazada/cancelada/vencida (`booking-handler.go:82-84`, `workers/request-expiry-scheduler.go:79,95`). `Slots.Freed` solo cuenta futuros y notifica a usuarios con MANAGE_APPOINTMENT (notificación `waitlist.slot_freed`, link `/clinical/waitlist?date=...`) (`waitlist/services/slots.go:89-145`, `waitlist.go:59-76`). No se ofrece nada solo (semiautomático, `slots.go:42-46`).
4. **Ofrecer**: `freed-slot-panel.tsx` -> `getWaitlistCandidates` (`GET /agenda/waitlist/candidates`, READ, `waitlist-handler.go:202`) -> `offerWaitlistSlot` (`waitlist-service.ts:181`) -> `POST /agenda/waitlist/:id/offer` (MANAGE, `:241`). Canal `phone` solo registra; `whatsapp` envía la plantilla `slot_offer` (requiere plan con WHATSAPP, cuenta conectada y plantilla aprobada, consentimiento, tope mensual) (`services/offer.go:40-100,126-228`, `handler :246`). Un mismo slot no se ofrece dos veces a la misma entrada (índice único, `models/waitlist-entry.go:84-90`; 409 E-WL-005).
5. **Respuesta "Lo quiero"**: webhook `applySlotOffer` registra `offer_accepted_at` y responde con el enlace del portal si hay reserva online (`BookingLink`), si no notifica a staff (`API/features/whatsapp/handlers/slot-offer-reply.go:36-67`, `waitlist/services/slots.go:159-180`). El slot no se reserva para ese paciente.
6. Errores: 404 E-WL-002, 409 entrada no activa E-WL-004, slot no calza E-WL-006, plan sin WhatsApp E-WL-007 (`core/errors/codes.go:275-282`, `waitlist-handler.go:292-317`).

## F10. Configuración del portal (clínica)

- `/settings/portal` (feature `patient_portal`, MANAGE_PATIENT_PORTAL) -> `portal-settings-service.ts:66-74` -> `GET/PUT /portal-settings` (`API/routes/portal_routes.go:44-45`) -> `SettingsHandler` (`portal/handlers/settings-handler.go:54,67`): activar portal, secciones visibles (citas, resultados, documentos, facturas), reserva online (`PortalBooking`: elegir por médico/especialidad, autoconfirmación, expiración 12/24/48 h, aviso mínimo 0-72 h, días máx. 1-180, aviso de cancelación 0-168 h, intervalo de slots, nuevos pacientes) (`API/features/tenants/models/tenant-model.go:135-195`). Al activar se crean plantillas WhatsApp del portal (`delivery.EnsurePortalTemplate`, `portal_routes.go:38`, `services/delivery.go:262`; en cuentas Coexistencia solo lee estados).
- El portal responde solo si el plan incluye `PATIENT_PORTAL` y la clínica lo habilitó; si no 404 E-PORTAL-001 (`portal/services/access.go:18-70`, `portal_routes.go` comentario de gating).
- Marcar médicos (`portal_bookable`) y tipos (`portal_bookable`) para el portal: doctor-form (`WEB/sections/forms/doctors/doctor-form.tsx:40,68-89`), appointment-type-form. Un médico es reservable si está activo, marcado y con horario semanal (`portal/services/booking.go:86-95`).
- Entrada para el paciente: enlace `PORTAL_URL/<slug>` (`portal/handlers/settings-handler.go:33`, `notices.go:241`).

## F11. Paciente existente entra al portal (OTP)

```mermaid
sequenceDiagram
    participant P as Paciente (PORTAL /:slug/entrar)
    participant A as API /portal
    participant D as Delivery (WhatsApp o email)
    P->>A: GET /clinics/:slug (tarjeta clinica)
    P->>A: POST /clinics/:slug/login {documento, captcha}
    A-->>P: siempre "codigo enviado" (anti-enumeracion)
    A->>D: emite y envia codigo (background)
    P->>A: POST /clinics/:slug/verify {documento, codigo}
    A-->>P: access token + cookie portal_refresh
    P->>A: GET /me, /appointments, ...
```

1. **Cadena**: `sign-in-page.tsx` + `sign-in-form.tsx` (+ Turnstile `turnstile.tsx`) -> `requestCode/verifyCode` (`PORTAL/api/portal-service.ts:119,127`) -> `POST /portal/clinics/:slug/login` (5/min y 20/día por IP, `portal_routes.go:98`) -> `AuthHandler.Login` (`portal/handlers/auth-handler.go:139`): captcha (400 E-PORTAL-008 si falla o Cloudflare cae, fail closed), honeypot, y siempre la misma respuesta para documento desconocido, sin contacto o presupuesto agotado (`:132-138`). Código de 6 dígitos, TTL 10 min, 5 intentos, 3 por 15 min por paciente (`services/codes.go:21-31`), presupuestos por paciente/clínica/global (`:33-78`); guardado como HMAC con AUTH_KEY (`:106-113`).
2. **Entrega**: WhatsApp (plantilla `portal_code` aprobada, teléfono válido, tope mensual del plan) y si no email; sin canal no se emite (`services/delivery.go:43-47,97`). Cuando se agota el presupuesto de la clínica se notifica a admins del portal una vez al día (`services/budget-notice.go:23-28`).
3. **Verify**: `POST /clinics/:slug/verify` (10/min) -> sesión: access token en el cuerpo + refresh en cookie `portal_refresh`, rotación con gracia y detección de reuso que revoca la sesión (`auth-handler.go:194,240-295`, `services/sessions.go:17-122`). Cualquier fallo = 401 E-PORTAL-002.
4. **Sesión**: `usePortalSession` restaura vía `POST /portal/refresh` al recargar (`PORTAL/lib/use-portal-session.ts`); `RequirePortalSession` solo acepta tokens portal y revalida clínica/paciente (`portal/middleware/portal-auth.go:126-165`); `RequireSection` oculta secciones (404 E-PORTAL-001, `:167-176`). Logout: `POST /portal/logout` revoca (`auth-handler.go:297`). Purga de refresh tokens vencidos cada 5 min (`workers/request-expiry-scheduler.go:50-65`).
5. **Home**: `home-page.tsx` -> `home-content.tsx` muestra secciones citas/resultados/documentos/facturas (`GET /portal/me|appointments|results|documents|invoices`, `portal_routes.go:115-123`); resultados, documentos y facturas son de otros dominios (solo se citan aquí). Enlace "Nueva cita" a `/:slug/citas/nueva` si la reserva está activa (`home-content.tsx:123`, `appointments-section.tsx:338`).
6. **Salidas**: a reserva (F12), cancelar cita (F14), lista de espera (F9), descargas.
7. **Errores**: portal cerrado -> `UnavailablePage` (`message-page.tsx`); sesión expirada -> redirige a `/:slug/entrar` (`home-page.tsx`); 429 por límites IP.

## F12. Paciente existente reserva (solicitud de cita)

1. **Entrada**: `/:slug/citas/nueva` (`PORTAL/pages/booking-page.tsx`; redirige a home si la reserva o la sección citas están apagadas). Pasos: proveedor (médico o especialidad según `choose_by`) -> tipo -> cuándo -> revisar (`PORTAL/lib/booking-flow.ts:33`).
2. **Cadena**: `getBookingOptions` -> `GET /portal/booking/options`; `getBookingSlots` -> `GET /portal/booking/slots` (sesión o guest, `RequireBooking`, `portal_routes.go:106-108`; handler `booking-handler.go:185,256`: máx 14 días y dentro de la ventana de reserva); `createBookingRequest` -> `POST /portal/booking/requests` (5/min, 30/día por IP, `:127`) -> `BookingHandler.CreateRequest` (`:455-512`).
3. **Transacción** `placeRequest` (`:394-449`): límite 3 solicitudes pendientes por paciente (409 E-PORTAL-011, `services/booking.go:26-31`), bloqueo advisory por (tenant, médico, fecha), re-chequea el cupo con `FreeSlots`; en modo especialidad asigna el médico con menos citas ese día (`services/booking.go:113-138`); 409 E-PORTAL-010 si se ocupó.
4. **Resultado**: si `AutoConfirm` crea cita `scheduled` y solicitud `approved` (`:437-445`) con evento Google y aviso al paciente (`bookingSide.approved`, `:88-99`) y notificación staff `portal.booking.booked`; si no, solicitud `pending` que retiene el cupo hasta `ExpiresAt` y notificación staff `portal.booking.request` a quienes tengan MANAGE_APPOINTMENT_REQUESTS (`:497-509`, `services/booking.go:201-225`). Auditoría `audit.RecordPortalChange` (`:493-495`).
5. **Estados de la solicitud**:

```mermaid
stateDiagram-v2
    [*] --> pending: paciente / nuevo paciente
    [*] --> approved: autoconfirmacion (solo paciente existente)
    pending --> approved: staff aprueba
    pending --> rejected: staff rechaza (motivo opcional)
    pending --> cancelled: paciente cancela
    pending --> expired: worker cada 5 min
```

(`API/features/portal/models/appointment-request.go:9-16`.)
6. **Errores**: 404 E-PORTAL-009 reserva apagada, 400 E-PORTAL-005 datos, 409 cupo/límite, 429 por IP (`core/errors/codes.go:253-272`).

## F13. Persona sin ficha pide su primera cita

1. **Entrada**: enlace "primera cita" en `/:slug/entrar` solo si `booking.new_patients` (`PORTAL/pages/sign-in-page.tsx:60-72`); `/:slug/primera-cita` (`new-patient-page.tsx`, si no redirige a entrar).
2. **Cadena**: contacto (email o WhatsApp) -> `requestNewPatientCode` -> `POST /portal/clinics/:slug/new-patient/code` (5/min, 20/día, `portal_routes.go:100`; `FirstAppointmentHandler.RequestCode`, `portal/handlers/new-patient-handler.go:81`: siempre responde igual, WhatsApp solo si la clínica puede, 400 E-PORTAL-005/008) -> `verifyNewPatientCode` -> `POST .../new-patient/verify` -> token guest de 30 min (`:133`) -> catálogo (`/booking/options|slots` aceptan guest, `portal_routes.go:106`) -> datos personales validados (cédula con dígito verificador o pasaporte, nacimiento, teléfono E.164, el contacto verificado debe estar en el formulario; `services/new-patients.go:34-100`) -> `POST /portal/new-patient/requests` (guest, `portal_routes.go:110-111`; `CreateRequest` `:175`).
3. **Reglas**: siempre `pending` (nunca autoconfirma); una pendiente por contacto verificado y por documento (409 E-PORTAL-017), tope de pendientes por clínica (429 E-PORTAL-018) (`new-patient-handler.go:169-174`, `services/new-patients.go:21-30`). La ficha de paciente NO se crea hasta que staff aprueba (`new-patient-handler.go:25-29`).
4. **Aprobación**: ver F14; `ResolveNewPatient` vincula al paciente existente con el mismo documento (el más antiguo, solo rellena teléfono/email vacíos) o crea uno con el médico como cabecera y el consentimiento WhatsApp del formulario, origen portal (`services/new-patients.go:129-190`). El aviso final va al contacto verificado (`services/notices.go:47-57,254-276`).
5. **Dead end evaluado**: el guest no puede unirse a lista de espera ni ver citas (por diseño, `portal/handlers/waitlist-handler.go:17-22`).

## F14. Bandeja de solicitudes (staff) y cancelaciones del paciente

- **Listar/contar**: `appointment-request-list.tsx`, badge de nav vía store (`WEB/store/appointment-requests-store.ts`) -> `GET /appointment-requests?status=pending|all` y `/pending-count` (MANAGE_APPOINTMENT_REQUESTS + plan, `portal_routes.go:55-56`; `request-handler.go:79,105`). Para nuevos pacientes muestra el formulario y la ficha existente con el mismo documento (`:185-220`).
- **Aprobar**: `approveAppointmentRequest` (`appointment-request-service.ts:95`) -> `POST /appointment-requests/:id/approve` (`request-handler.go:258-317`): debe estar `pending` y vigente, transacción con bloqueo del slot, 409 E-CLIN-009 si staff ya agendó encima (`AppointmentOverlaps`), resuelve paciente si es nuevo, crea cita `scheduled` (`services/booking.go:160-182`), marca approved. Después: evento Google + aviso al paciente (WhatsApp si plantilla aprobada y consentimiento, si no email) (`booking-handler.go:88-99`, `services/notices.go:47-57`).
- **Rechazar**: `POST /appointment-requests/:id/reject {reason?}` (`:321-362`): marca rejected, avisa al paciente con el motivo, `released` revisa lista de espera.
- **Vencer**: `RequestExpiryScheduler.Tick` cada 5 min (arranque `API/cmd/main.go:133`; `workers/request-expiry-scheduler.go:68-96`): expira pendientes vencidas con update condicional, avisa al paciente y libera cupo a la lista de espera.
- **Paciente cancela solicitud pendiente**: `POST /portal/booking/requests/:id/cancel` (`booking-handler.go:579`).
- **Paciente cancela cita**: `appointments-section.tsx` -> `cancelAppointment` (`PORTAL/api/portal-service.ts:300`) -> `POST /portal/appointments/:id/cancel` (`booking-handler.go:613-660`): solo `scheduled|confirmed` y a más de `CancelNoticeHours` (`services/booking.go:227-232`); si no, 409 E-PORTAL-012 y el portal muestra "llama a la clínica" (`appointments-section.tsx:74-94`). Efectos: update directo de estado (no pasa por `UpdateStatus`), Google, notificación staff `portal.booking.appointment_cancelled`, libera cupo a la lista de espera (`:640-651`), auditoría (`:639`). El paciente no recibe aviso de confirmación de cancelación *(inferido)*.

## F15. Recordatorios y mensajes salientes de agenda (resumen)

Solo se listan; el envío es de otro dominio: recordatorio de cita (`reminder-scheduler.go:50-80`), mensaje de no-show (F5), oferta de cupo `slot_offer` (F9), código portal `portal_code` y avisos de solicitud (F11-F14), respuestas con enlace de reserva (`reschedule-reply.go:47`, `slot-offer-reply.go:56`). Entrante: botones Confirmar/Cancelar del recordatorio (`webhook-handler.go:662`).

---

## Entradas/salidas con otros dominios

**Salientes (este dominio llama a otros)**

| Destino | Llamada | Ref |
|---|---|---|
| WhatsApp (mensajes) | no-show `NoShowMessages.Marked/Corrected` | `API/features/clinical/handlers/appointment-handler.go:43,534-537` |
| WhatsApp | oferta de cupo (`slot_offer`) y plantillas del portal (`portal_code`, avisos) | `API/features/waitlist/services/offer.go:126-228`, `API/features/portal/services/delivery.go:97,160,262` |
| WhatsApp (zona horaria) | `ClinicLocation()` usada por agenda/portal/waitlist | `API/features/whatsapp/services/schedule.go:27` |
| Notificaciones | slot liberado, oferta aceptada, solicitudes portal, presupuesto de códigos | `API/features/waitlist/services/slots.go:21-37`, `API/features/portal/services/booking.go:38-47`, `budget-notice.go:28` |
| Email | códigos y avisos del portal (`mailer`) | `API/features/portal/services/delivery.go:22-34,230` |
| Auditoría | `audit.RecordPortalChange` | `API/features/portal/handlers/booking-handler.go:493,639` |
| Clínico (historia) | no-show scheduler consulta `MedicalRecord` para saber si asistió | `API/features/clinical/workers/no-show-scheduler.go:153-172` |
| Pacientes | ficha creada/vinculada al aprobar nuevo paciente | `API/features/portal/services/new-patients.go:129-190` |
| Tenants/planes | `UISettings.Agenda`, `PortalSettings`, feature `PATIENT_PORTAL` y WHATSAPP del plan | `API/features/tenants/models/tenant-model.go:51-195`, `API/features/portal/services/access.go:70`, `API/features/waitlist/services/offer.go:40` |
| Google | Calendar API (`core/google`) | `appointment-handler.go:65-141` |
| Facturación/resultados/documentos | secciones del portal (PDF RIDE/XML, resultados, documentos) | `API/routes/portal_routes.go:117-123` |

**Entrantes (otros dominios llaman a este)**

| Origen | Llamada | Ref |
|---|---|---|
| WhatsApp webhook | cambia estado de cita (confirmar/cancelar), libera cupo, `SyncStatusChange` | `API/features/whatsapp/handlers/webhook-handler.go:662-689` |
| WhatsApp webhook | "Lo quiero" -> `OfferAccepted`, `BookingLink` | `API/features/whatsapp/handlers/slot-offer-reply.go:44-67` |
| WhatsApp webhook | "reagendar" -> `BookingLink` | `API/features/whatsapp/handlers/reschedule-reply.go:47` |
| Bot IA | horario de la clínica y enlace de reserva | `API/features/ai/services/bot_knowledge.go:85,90` |
| Ficha del paciente / historia | `getPatientAppointments`, panel de seguimientos en agenda, `appointment_id` en historia | `WEB/sections/forms/waitlist/waitlist-entry-form.tsx`, `WEB/components/features/appointments/pending-follow-ups-panel.tsx:5-8`, `API/features/clinical/handlers/record-handler.go:160-170` |
| Reportes / dashboard / tenants | leen `Appointment` | `API/features/reports/handlers/appointments.go:19`, `API/features/companies/handlers/dashboard-handler.go:138-193`, `API/features/tenants/handlers/tenant-handler.go:386` |
| Doctores en otros dominios | `doctor_services.Resolve/ValidateChange/CanSign` en historia, exámenes, documentos | `API/features/clinical/handlers/record-handler.go:172`, `exam-order-handler.go:437` |

---

## Divergencias con specs/ADRs

- No existe spec/ADR ni entrada de `CONTEXT.md` para agenda, portal, lista de espera ni doctores (las únicas menciones en `docs/` son de WhatsApp y de otros dominios: `docs/backend/whatsapp-integration.md`). El comportamiento solo está en comentarios de código: deriva documental. `CONTEXT.md` define citas solo de pasada (`CONTEXT.md:3`).
- ADR 0002 (aislamiento por tenant): el dominio usa `tenantdb.For/ForTenant` de forma consistente; excepciones legítimas sin tenant: lookup de tenant por slug en el callback de Google (`google-handler.go:65-70`) y por display token (`tenant-handler.go:378`), ambas rutas públicas por diseño. Sin hallazgo de aislamiento en archivos revisados (revisión por grep de `h.db.` sin `tenantdb`).
- CLAUDE.md "Permissions": `RequirePermission` en todas las rutas de agenda/waitlist/portal-settings/requests salvo `/doctors/me*` y `/integrations/google/*`, que no tienen permiso (el primero es intencional, `agenda_routes.go:19-22`; el segundo es una brecha, ver Hallazgos).
- Comentario vs. código: `DeleteAppointment` dice "solo si scheduled" (`appointment-handler.go:565`) pero permite `confirmed` y cerrados (`:577`). `validStatuses` incluye `arrived`/`in_consultation` sin constante (`:503-511`, `models/appointment.go:14-20`).
- `AffectedAppointments` excluye completed/no_show (`availability.go:190`) pero `FreeSlots`/`overlapQuery` siguen contando esas citas como ocupadas (`slots.go:55-58`, `appointment-handler.go:105`): criterio distinto de "ocupado".
- Decisión de producto "color independiente del estado": cumplida (`appointment-utils.ts:217-234`); sin concepto de color por categoría de paciente aún (pendiente de producto, no es bug).
- Frente/espec de plan: nav item de solicitudes tiene `feature: patient_portal` pero la ruta no (`nav-config.ts:156` vs `routes.tsx:694`); la protección real es el plan en backend (`portal_routes.go:48-58`).

## Hallazgos

| # | Sev. | Descripción | Ref |
|---|---|---|---|
| 1 | alta | OAuth de Google usa el slug del tenant como `state` sin firmar: cualquiera puede completar el flujo con su cuenta Google y `state=<slug de otra clínica>` y reemplazar los tokens de la integración de esa clínica (sus citas, con nombre de paciente, irían al calendario del atacante). Además `auth-url`/`disconnect`/`status` no exigen permiso. `DecodeState` convierte `_` en espacio (slugs con `_` fallan). | `API/core/google/calendar.go:237-244`, `API/features/integrations/handlers/google-handler.go:34-50,53-115`, `API/routes/integration_routes.go` |
| 2 | media | `PUT /:id/status` no valida transiciones: se puede reabrir cancelled/completed/no_show a scheduled sin revisar choque de horario (otra cita pudo tomar el cupo) ni reponer recordatorios. La UI sí restringe, el API no. | `API/features/clinical/handlers/appointment-handler.go:503-523` |
| 3 | media | Reprogramar/cambiar de médico una cita no avisa a la lista de espera del cupo antiguo (sí lo hacen cancelar y eliminar). | `appointment-handler.go:480-486` vs `:540,586` |
| 4 | media | Crear/editar cita por staff ignora horario semanal, bloqueos y cupos retenidos por solicitudes portal pendientes (solo choque con citas); solo hay aviso en UI. La solicitud queda pendiente y su aprobación falla 409 sin aviso automático al paciente. | `appointment-handler.go:103-110,337-343`, `API/features/portal/handlers/request-handler.go:268-282` |
| 5 | media | Crear un bloqueo devuelve las citas afectadas pero nadie las cancela/reprograma/avisa; depende de que staff use el diálogo. Si lo hace por API/otra pantalla las citas quedan agendadas en un día bloqueado. | `API/features/agenda/handlers/block-handler.go:219-223`, `availability.go:190-195` |
| 6 | media | Crear la historia clínica no marca `completed`; editarla sí, solo si el payload trae `appointment_id` (`record-handler.go:272-279`, verificado); el no-show scheduler da por asistida la cita con historia y no la toca, así que citas atendidas pero no cerradas a mano quedan `scheduled/confirmed` para siempre (aparecen como pendientes en agenda y sala de espera, y siguen recibiendo recordatorios). | `API/features/clinical/workers/no-show-scheduler.go:153-172`, `API/features/clinical/handlers/record-handler.go:160-200` |
| 7 | media | TV pública calcula "hoy" con `time.Now()` del servidor, no con la zona de la clínica usada en el resto (`ClinicLocation`): si el servidor corre en UTC, después de las 19:00 hora Ecuador muestra la lista de mañana *(inferido, depende de TZ del contenedor)*. | `API/features/tenants/handlers/tenant-handler.go:383-384`, `API/features/whatsapp/services/schedule.go:27` |
| 8 | media | "Lo quiero" de la oferta de cupo solo envía el enlace de reserva del portal (o avisa a staff): el cupo no se reserva, otro paciente puede tomarlo, y el estado de la entrada queda `offered` hasta expirar. Sin portal queda 100 % manual. | `API/features/whatsapp/handlers/slot-offer-reply.go:56-67` |
| 9 | baja | Desactivar un médico no revisa citas futuras, solicitudes portal pendientes ni entradas de lista de espera asociadas; el portal deja de ofrecerlo pero las pendientes siguen su curso. | `API/features/doctors/handlers/doctor-handler.go:335-347`, `API/features/portal/services/booking.go:86-95` |
| 10 | baja | Sincronización Google es fire-and-forget (goroutines, solo log), sin reintento ni backfill; citas creadas antes de conectar o durante una caída nunca llegan. El usuario no ve el error. | `appointment-handler.go:77,372-375`, `core/google` |
| 11 | baja | Endpoint huérfano: `GET /clinical/appointments/:id` no tiene llamador en la web (ni portal). | `API/routes/clinical_routes.go:156`, `API/features/clinical/handlers/appointment-handler.go:291` |
| 12 | baja | Ruta web `/appointment-requests` sin guardia `feature="patient_portal"` (solo el nav lo oculta); un usuario sin portal en plan entra por URL y recibe errores del API. | `WEB/routes/routes.tsx:694`, `WEB/config/nav-config.ts:156` |
| 13 | baja | Si se reprograma una cita cuyo recordatorio ya se encoló, el recordatorio es único por (cita, offset) y no se reemplaza *(inferido; no trazado en `QueueReminder`)*. | `API/features/whatsapp/workers/reminder-scheduler.go:127` |
| 14 | baja | `GET /portal/appointments` devuelve todo el historial sin paginar. | `API/features/portal/handlers/patient-handler.go:132-136` |
| 15 | baja | Sin spec/ADR/glosario del dominio agenda-portal-waitlist (spec drift documental, ver Divergencias). | `CONTEXT.md:3`, `docs/` |

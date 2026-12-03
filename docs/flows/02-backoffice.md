# 02 - Backoffice (panel de administración de plataforma)

Alcance: `apps/backoffice`, `apps/api/features/backoffice`, `apps/api/routes/backoffice_routes.go`, y cómo lo que se cambia aquí llega a los tenants.
Convención: rutas relativas a `apps/api/` (API) y `apps/backoffice/src/` (UI) salvo que se indique. Lo no trazado en código está marcado *(inferido)*.

Rasgos globales
- Todas las rutas `/backoffice/*` cuelgan de un grupo con `BackofficeAuditMiddleware` (`routes/backoffice_routes.go:21`) y casi todas con `BackofficeAuthMiddleware` (`routes/backoffice_routes.go:22`). No llevan `X-Tenant-Slug`; los handlers usan `tenantdb.System(db)` (p.ej. `features/backoffice/handlers/backoffice-plan-handler.go:22`).
- No hay roles entre admins: cualquier `BackofficeUser` autenticado puede hacer todo (no hay `RequirePermission` en las rutas, `routes/backoffice_routes.go:34-159`).
- El token de acceso se acepta solo si el admin existe, tiene segundo factor y `token_version` coincide (`features/backoffice/middleware/backoffice-auth-middleware.go:40-48`).
- Menú lateral: Dashboard, Empresas (Empresas, Suscripciones, Planes, Features), Admins, Roles, Anuncios, IA, Seguridad, Auditoría (`config/nav-config.ts:23-88`). Todas las páginas bajo `<RequireSession>` (`routes/routes.tsx:49-80`).

---

## Flujo 1. Inicio de sesión de un admin (contraseña + segundo factor obligatorio)

1. Actor y disparador: admin de Pengi abre `/login` (`routes/routes.tsx:44-47`).
2. Cadena:
```mermaid
flowchart TD
  A[login-form.tsx] -->|POST /backoffice/auth/login| B[Login]
  B -->|password OK + tiene TOTP o passkey| C[mfa_token 5 min]
  B -->|password OK + sin factor| D[enrollment_token 15 min]
  C -->|POST /auth/login/2fa TOTP o recovery code| S[issueSession]
  C -->|passkey| PL[POST /auth/passkey/begin + /passkey/login] --> S
  D -->|enroll/totp begin+finish| S
  D -->|enroll/passkey begin+finish| S
  S --> R[access token + cookie refresh HttpOnly]
```
   - UI: `sections/forms/login/{login-form,two-factor-step,enrollment-step,passkey-login-button}.tsx`; máquina de pasos `lib/session/login-flow.ts:12-40`; llamadas en `lib/session/index.ts:46` y `api/auth-service.ts:49-118`.
   - Middleware: grupo `/backoffice/auth` con rate limiter 15/min por IP (`routes/backoffice_routes.go:67-82`) más limitador por usuario en memoria (`features/backoffice/handlers/backoffice-user-handler.go:212-215`).
   - Handler `Login` (`backoffice-user-handler.go:204-249`): rechaza la contraseña semilla `password` fuera de desarrollo local (`:233-238`), respeta `LockedUntil` (`:241-244`) y no abre sesión: responde `secondFactorChallenge` (`:254-287`).
   - `LoginTwoFactor` valida mfa token, que la contraseña no haya cambiado y que el TOTP siga activo (`features/backoffice/handlers/backoffice-two-factor.go:224-258`); los errores de código cuentan para el bloqueo por fila `adminLockout` (`backoffice-lockout.go:20-60`).
   - Passkey: `FinishPasskeyLogin` abre sesión sin contraseña ni TOTP, rechaza clone warning y cuenta bloqueada (`backoffice-passkey.go:443-510`).
   - Enrolamiento forzado: `EnrollTOTPFinish` entrega 10 códigos de recuperación y la UI retiene el token hasta que el admin confirme haberlos guardado (`backoffice-two-factor.go:395-418`; `lib/session/login-flow.ts:12-17`).
   - Modelos: `BackofficeUser` (`features/backoffice/models/backoffice-user.go:12-44`), `BackofficePasskey`, `BackofficeRecoveryCode`, `BackofficeWebAuthnChallenge` (`models/backoffice-mfa.go`).
   - Efectos: la sesión nueva registra auditoría con `SetAuditActor` (`backoffice-user-handler.go:319`). No hay email ni WhatsApp.
3. Estados (login en UI): ver `LoginStep` = password -> second_factor | enroll -> recovery_codes -> sesión.
```mermaid
stateDiagram-v2
  [*] --> password
  password --> second_factor: tiene TOTP/passkey
  password --> enroll: sin factor
  second_factor --> password: token expirado / atrás
  enroll --> recovery_codes: TOTP inscrito
  enroll --> sesion: passkey inscrita
  second_factor --> sesion: código o passkey OK
  recovery_codes --> sesion: confirma guardado
```
4. Entradas: `/login`, redirect de `RequireSession` (`lib/session/require-session.tsx`). Salida: `/` (Dashboard).
5. Errores: credenciales inválidas 401 genérico (`:211`); 429 por limitador (`:214`); cuenta bloqueada (`:243`); token mfa inválido/expirado -> UI vuelve a paso 1 (`api/auth-service.ts:46`); passkeys no disponibles si no hay relying party configurado (`backoffice-passkey.go:68-72`).

## Flujo 2. Sesión: refresh, rotación, revocación y logout

1. Actor: navegador del admin (carga de página, 401 de cualquier request, botón salir).
2. Cadena: `session.restore()` y el interceptor 401 llaman `POST /backoffice/auth/refresh` con la cookie (`lib/session/session.ts:60-118`, `lib/session/index.ts:53-62`) -> `RefreshAuthToken` (`backoffice-user-handler.go:335-406`).
   - Reglas: exige segundo factor vigente (`:349-354`); rota el refresh token y recuerda el anterior unos segundos para dos pestañas (`:356-397`, `features/backoffice/handlers/rotation-grace.go`); reutilización de un token rotado de la misma familia revoca la sesión y sube `token_version` (`:386-391`, `:419-427`); token de otro login es solo "stale" (`:393-394`).
   - El token de acceso refrescado no lleva `auth_time` (`core/auth/backoffice.go:36-39`), por lo que no es "fresco".
   - Logout: `POST /backoffice/auth/logout` limpia refresh y sube `token_version`, así el access token deja de servir de inmediato (`:432-446`).
   - `token_version` también se sube al cambiar contraseña (`:153-158`), resetear 2FA/passkeys de otro admin (`backoffice-two-factor.go:615-669`).
3. Estados:
```mermaid
stateDiagram-v2
  [*] --> restoring
  restoring --> authenticated: refresh OK
  restoring --> anonymous: sin cookie / inválida
  authenticated --> authenticated: 401 -> refresh compartido -> reintento
  authenticated --> anonymous: refresh falla (expired=true)
  authenticated --> anonymous: logout
```
   (`lib/session/session.ts:29-35,60-118`)
4. Salidas: `RequireSession` redirige a `/login`.
5. Errores: refresh sin cookie/ inválido 401 (`:336-344`); reuso `auth.refresh.reused` (`:391`); admin sin factor -> revoca y limpia cookie (`:349-354`).

## Flujo 3. Seguridad propia: TOTP, códigos de recuperación y passkeys

1. Actor: admin autenticado en `/security` (`pages/security/security-page.tsx`, componentes en `components/features/security/*`).
2. Cadena: `api/two-factor-service.ts` y `api/passkey-service.ts` -> `/backoffice/me/2fa/*` y `/backoffice/me/passkeys/*` (`routes/backoffice_routes.go:54-65`) -> `backoffice-two-factor.go:436-591`, `backoffice-passkey.go:334-418`.
   - Setup/enable/disable/regenerar exigen contraseña actual + código (`checkPasswordAndCode`, `backoffice-two-factor.go:511-537`).
   - Desactivar TOTP solo si queda una passkey (`:539-568`); borrar la última passkey se rechaza (`backoffice-passkey.go:393-418`).
   - Registrar una passkey nueva exige sesión "fresca" (login de hace < 5 min, `backoffice-passkey.go:43,321-332`); si no, la UI recibe `E-AUTH-027` (`api/passkey-service.ts:15`).
3. Estados: TOTP = sin secreto -> secreto pendiente (`two_factor_enabled=false`) -> activo (`models/backoffice-user.go:27-34`).
4. Entradas: nav "Seguridad". Salidas: ninguna.
5. Errores: contraseña/código erróneos 422 (`backoffice-two-factor.go:181-189`); último factor `E-BO-013` (`api/two-factor-service.ts:41`); bloqueo por intentos (`backoffice-lockout.go`).

## Flujo 4. Gestión de otros admins

1. Actor: cualquier admin en `/users` (`pages/users/*`, `routes/routes.tsx:72-74`).
2. Cadena: `api/user-service.ts:24-46` -> `/backoffice/users` CRUD + `/:id/2fa/reset` y `/:id/passkeys/reset` (`routes/backoffice_routes.go:41-51`) -> `BackofficeUserHandler` (`backoffice-user-handler.go:63-202`).
   - Crear: política de contraseña (`backoffice-password-policy.go:32-49`); el nuevo admin deberá inscribir factor en su primer login (flujo 1).
   - Editar contraseña: termina sus sesiones (`:153-158`).
   - Reset de 2FA/passkeys por otro admin: nunca sobre uno mismo (`backoffice-two-factor.go:593-608`), levanta bloqueo y termina sesiones (`:615-669`). UI: `admin-reset-actions.tsx:73-74`.
   - Auditoría: automática por método (flujo 12).
3. Estados: sin factor -> (reset) -> sin factor; ver flujo 1.
4. Errores: `cannot_reset_self` 403 (`:602`); contraseña corta/débil 400 (`backoffice-password-policy.go:33-47`).

## Flujo 5. Alta de empresa (wizard de 3 pasos) y links de alta

1. Actor: admin en `/companies/create` (`pages/companies/create-company.tsx`).
2. Cadena:
```mermaid
sequenceDiagram
  participant UI as create-company.tsx
  participant API as /backoffice/companies, /subscriptions
  UI->>API: POST /companies (trade_name, legal_name)
  API->>API: tx: Tenant(slug) + SeedExamCatalog + Company (plan_code vacío)
  UI->>API: POST /subscriptions (plan_code, status=active, expires_at)
  UI->>API: GET /companies/:id/signup-token
  UI-->>UI: muestra link /signup (72 h) para que el cliente cree su usuario
```
   - `CreateCompany` (`backoffice-company-handler.go:91-137`) crea Tenant con `slugify(TradeName)` (`:102-108`), siembra catálogo de exámenes (`:109`) y Company (`:114-122`). No crea suscripción.
   - Suscripción: `CreateSubscription` (`backoffice-subscription-handler.go:59-85`); `expires_at` se interpreta fin de día Ecuador (`features/companies/models/subscription-term.go:22-29`).
   - Link: `GenerateCompanySignupToken` (JWT 72 h, rol 0) (`backoffice-company-handler.go:193-214`; `core/auth/jwt.go:410-417`); consumido por `UserHandler.SignUpWithCompanyToken` (`features/users/handlers/user-handler.go:205-250`), que respeta `max_users` del plan (`:217-221`) y asigna rol `admin` si el token no trae rol.
   - Alternativa: token de registro de empresa nueva (`POST /companies/register-token`, `backoffice-company-handler.go:218-227`) consumido por `UserHandler.Register` (`user-handler.go:436-443`), que crea la empresa con plan `TRIAL` (`user-handler.go:489,530-532`, campo `PlanCode`). UI: `company-list.tsx:71,86`.
3. Estados de la empresa: creada (sin suscripción) -> con suscripción -> con usuario admin. Sin suscripción activa, los endpoints con plan responden 403 `subscription.error.inactive` (`features/companies/middleware/subscription-middleware.go:43-47`).
4. Entradas: nav Empresas > Empresas > crear. Salidas: copia de link; lista de empresas.
5. Errores: si el paso 2 falla, la empresa queda sin suscripción y el wizard no la limpia (`create-company.tsx:135-155`, hallazgo).

## Flujo 6. Administración de usuarios de una empresa

1. Actor: admin en `/companies/:id/users` (`pages/companies/company-users.tsx`).
2. Cadena: `api/company-service.ts:96-186` -> `/backoffice/companies/:id/users...` (`routes/backoffice_routes.go:93-99`) -> `backoffice-company-handler.go:230-510`.
   - Listar (`:230-300`), editar nombre/email/rol/`max_owned_companies` (`:303-361`), desbloquear (`:365-387`), reset 2FA/passkeys reutilizando `user_handlers.ResetTwoFactor/ResetPasskeys` (`:392-432`), link de reseteo de contraseña 24 h que se muestra al operador para enviarlo a mano (`:436-461`), eliminar usuario (`:474-510`, revoca sesiones y `ForgetUser`).
3. Estados: usuario bloqueado -> desbloqueado.
4. Errores: usuario no pertenece a la empresa 404 (`:321-324`). Observaciones en Hallazgos (eliminar borra TODOS los environments del usuario; link de reseteo sin validar empresa).

## Flujo 7. Catálogo de features, permisos y roles

1. Actor: admin en `/features` y `/roles`.
2. Cadena: `api/feature-service.ts`, `api/role-service.ts`, `api/permission-service.ts` -> `/backoffice/features`, `/roles`, `/permissions` (`routes/backoffice_routes.go:36,118-134`) -> `BackofficeFeatureHandler` (`backoffice-feature-handler.go:36-131`), `BackofficeRoleHandler` (`backoffice-role-handler.go:29-110`).
   - El catálogo de permisos es solo lectura (`backoffice-permission-handler.go:22-30`); se define en `features/permissions/data/permission-data.go`. `PermissionPicker` agrupa por categoría (`components/features/permission-picker.tsx`).
   - Feature = paquete de permisos; plan = conjunto de features.
   - Rol = conjunto de permisos, global para todos los tenants (`docs/backoffice/backoffice-domains-guide.md`, sección Roles).
3. Propagación: permisos efectivos = rol AND plan (ver Flujo 10).
4. Errores: ids de permiso inexistentes se ignoran sin avisar (`backoffice-feature-handler.go:132-138`, `backoffice-role-handler.go:112-118`).

## Flujo 8. Planes (features, precios, límites, cupo, presupuesto IA)

1. Actor: admin en `/plans` (`pages/plans/*`).
2. Cadena: `api/plan-service.ts` -> `/backoffice/plans` (`routes/backoffice_routes.go:136-143`) -> `BackofficePlanHandler` (`backoffice-plan-handler.go:125-278`).
   - Request: `feature_codes`, `pricings` (1/3/6/9/12 meses), `properties` (límites), `storage_quota_mb`, `tier`, `can_renew` (`:27-53`).
   - Límites (`plan-limits-editor.tsx:10-60`): `max_users`, `max_patients`, `max_offices`, `max_whatsapp_messages`, `max_ai_budget_usd` (default 10 USD; -1 = ilimitado; ausente = 10, nunca ilimitado: `features/ai/services/budget.go:14-27`). Enforzados por `GetPlanLimitForCompany` (`features/companies/middleware/plan-limit.go:12-60`) y `PlanBudget` (`features/ai/services/budget.go:68-95`).
   - Se guarda además un resumen `Properties["enabled_features"]` (`:150-159`) que la app no lee (la app lo calcula en vivo, `features/companies/services/enabled-features-service.go:34-56`).
3. Estados: plan existente -> eliminado (borrado lógico, sin comprobar suscripciones, `:262-278`).
4. Errores: error al asociar features solo se registra (`:182-188,246-252`).

## Flujo 9. Suscripciones y pagos

1. Actor: admin en `/subscriptions` (`pages/subscriptions/*`); cliente final paga desde la app web (fuera de este dominio).
2. Cadena backoffice: `api/subscription-service.ts` -> `/backoffice/subscriptions` CRUD (`routes/backoffice_routes.go:152-159`) -> `backoffice-subscription-handler.go:41-135`. Estado y plan son texto libre (`:26-37`); UI ofrece `active|...` (`edit-subscription.tsx:100-107`).
3. Pagos: `POST /backoffice/payments/generate` crea cobros dLocal de 1 mes por suscripción (`backoffice-payment-handler.go:79-143`) y `GET /backoffice/payments` los lista (`:145-158`). Ninguna pantalla del backoffice los llama (hallazgo).
4. Webhook dLocal `POST /webhooks/dlocal` (`routes/index.go:38`) -> `HandleDlocalWebhook` (`backoffice-payment-handler.go:160-201`): verifica HMAC, actualiza el pago y, si `PAID`, llama `ApplyPaidSubscription` (`features/companies/services/subscription-payment-service.go:15-80`), que extiende `expires_at`, activa y aplica/difiere el cambio de plan.
5. Estados de la suscripción:
```mermaid
stateDiagram-v2
  [*] --> active: backoffice/registro TRIAL
  active --> active: pago PAID (extiende)
  active --> expirada: expires_at pasa
  expirada --> active: pago PAID (reinicia hoy)
  expirada --> sin_acceso: > 3 días de gracia
  active --> cancelled_u_otro: edición manual de status
```
   Acceso: `status=active` y `expires_at > now - 3 días` (`features/companies/services/active-subscription.go:11-21`). El estado `cancelled_u_otro` es *(inferido)*: no hay lista cerrada de estados en backend.
6. Errores: `GeneratePayments` omite en silencio las suscripciones que fallan y responde éxito (`:90-95,102-104,123-126`).

## Flujo 10. Cómo un cambio del backoffice llega al tenant

| Cambio | Mecanismo | Cuándo se ve |
|---|---|---|
| Features de un plan / permisos de una feature | `SubscriptionMiddleware` precarga `Plan.Features.Permissions` en cada request y arma el set permitido (`features/companies/middleware/subscription-middleware.go:39-57`); `RequirePermission` lo cruza con el rol (`:85-95`) | Siguiente request, sin caché |
| Permisos de un rol | `callerRolePermissions` lee el rol de BD por request (`:155-166`) | Siguiente request |
| `enabled_features` (menú) | `EnabledFeaturesForCompany` se calcula al listar environments (`features/users/handlers/environment-handler.go:51-56`, `enabled-features-service.go:47-56`) | Al recargar entornos (login/refresh de página) |
| Límites de plan (`max_users`, etc.) | `GetPlanLimitForCompany` lee Properties en vivo (`plan-limit.go:12-60`) | Siguiente request |
| Presupuesto IA | `PlanBudget` lee `max_ai_budget_usd` de la suscripción activa (`features/ai/services/budget.go:68-95`) | Siguiente uso de IA |
| Cuota de adjuntos | `ActiveSubscriptionQuery` en `storage-quota-service.go:26` | Siguiente subida |
| Anuncio | `Dispatch` crea una `Notification` por usuario (`features/notifications/services/announcement-service.go:63-100`) | Inmediato o por scheduler |
| Rol de un usuario de empresa | `UpdateCompanyUser` cambia `environment.role_id` (`backoffice-company-handler.go:345-349`) | Siguiente request |

Un tenant sin suscripción activa: 403 `subscription.error.inactive` (`subscription-middleware.go:43-47`); presupuesto IA cae a 10 USD (`budget.go:73-84`); `enabled_features` toma la suscripción más reciente aunque esté vencida (`enabled-features-service.go:47-56`) o los defaults si no hay ninguna.

## Flujo 11. Anuncios

1. Actor: admin en `/announcements` y `/announcements/create` (`pages/announcements/*`).
2. Cadena: `api/announcement-service.ts` -> `/backoffice/announcements` (`routes/backoffice_routes.go:102-107`) -> `CreateAnnouncement` (`backoffice-announcement-handler.go:115-176`): valida `action_url` (`:117-119,196-212`), resuelve destinatarios y rechaza si no hay ninguno (`:143-149`); si `scheduled_at` es futuro queda `scheduled`, si no se despacha ya (`:151-170`). `AnnouncementScheduler` (cada minuto, `FOR UPDATE SKIP LOCKED`) envía los vencidos (`features/notifications/workers/announcement-scheduler.go:28-70`), arrancado en `cmd/main.go:120`.
3. Estados:
```mermaid
stateDiagram-v2
  [*] --> scheduled: scheduled_at futuro
  [*] --> sent: despacho inmediato OK
  [*] --> failed: despacho inmediato falló
  scheduled --> sent: scheduler
  scheduled --> failed: scheduler/Dispatch falla
  scheduled --> cancelled: POST /:id/cancel
```
   (`backoffice-announcement-handler.go:151-170,178-194`; `announcement-service.go:100-110`)
4. Efectos: una `Notification` de tipo `announcement` por usuario (inbox de la app web, dominio notificaciones). Sin email/WhatsApp.
5. Errores: cancelar algo no programado 409 (`:190-192`); `no_recipients` 400 (`:148`); no se puede editar ni reintentar un `failed` *(inferido: no hay endpoint)*.

## Flujo 12. Auditoría

1. Actor: admin en `/audit` (`pages/audit/audit-log-list.tsx`, `api/audit-service.ts:28-34`).
2. Cadena: escritura automática en `BackofficeAuditMiddleware` tras cada request no-GET con admin conocido (`middleware/backoffice-audit-middleware.go:54-81`): método, ruta registrada, path, status, IP, user agent. Lectura: `GET /backoffice/audit-logs` paginado de 100, filtro `before_id` y `user_id` (`backoffice-audit-handler.go:29-61`); la UI solo usa `before_id`.
3. Alcance: login, logout y acciones destructivas se registran (`SetAuditActor`, `backoffice-user-handler.go:319,441`). No se registran GET (incluye generar links de alta/reseteo, que son GET), logins fallidos ni cuerpo del cambio.
4. Errores: un fallo de escritura solo se loguea (`:77-80`).

## Flujo 13. IA (configuración de proveedor y consumo)

1. Actor: admin en `/ai` (`pages/ai/ai-page.tsx`).
2. Cadena: `api/ai-service.ts:62-82` -> `GET/PUT /backoffice/ai/settings`, `GET /backoffice/ai/usage?month=` (`routes/backoffice_routes.go:110-116`) -> `BackofficeAIHandler` (`features/ai/handlers/backoffice-ai-handler.go:31-110`). Por función (resumen, scribe, bot): base URL, modelo, esfuerzo de razonamiento, precios y API key (solo escritura, sellada). Los precios fijan el costo con el que el presupuesto del plan se consume (`features/ai/services/budget.go:60-62`).
3. Errores: sin clave de cifrado 400 `encryption_key_missing` (`backoffice-ai-handler.go:68-69`); guardado secuencial no atómico (`:49-59`).

## Flujo 14. Dashboard

`GET /backoffice/dashboard` (`backoffice-dashboard-handler.go:40-98`): totales de empresas, admins, planes, features, suscripciones activas, 5 empresas recientes y suscripciones por vencer en 30 días. UI `pages/home/home.tsx:65`. No hay acción desde las filas hacia renovar *(inferido)*.

---

## Entradas/salidas con otros dominios

Salidas (backoffice llama a otros dominios)
| A | Qué | path:line |
|---|---|---|
| clínico | `SeedExamCatalog` al crear empresa | `features/backoffice/handlers/backoffice-company-handler.go:109` |
| usuarios | `ResetTwoFactor`, `ResetPasskeys`, `RevokeUserSessions`, `ForgetUser` | `backoffice-company-handler.go:403,425,491,506` |
| auth core | tokens de signup/registro/reseteo | `backoffice-company-handler.go:202,219,445` |
| companies | `ApplyPaidSubscription`, `CalculateEnabledFeaturesFromFeatures` | `backoffice-payment-handler.go:197`, `backoffice-plan-handler.go:73` |
| notificaciones | `ResolveRecipients`, `Dispatch` | `backoffice-announcement-handler.go:143,170` |
| pagos externos | dLocal `CreatePayment` | `backoffice-payment-handler.go:90` |
| IA | handler propio montado en rutas backoffice | `routes/backoffice_routes.go:110-116` |

Entradas (otros dominios leen lo que el backoffice escribe)
| Desde | Qué | path:line |
|---|---|---|
| middleware de suscripción | plan/features/permisos | `features/companies/middleware/subscription-middleware.go:39-57` |
| signup/registro público | consume tokens emitidos por backoffice | `features/users/handlers/user-handler.go:205,443` |
| entornos (web) | `enabled_features` en vivo | `features/users/handlers/environment-handler.go:51` |
| IA | `max_ai_budget_usd` | `features/ai/services/budget.go:68-95` |
| límites | `max_users` etc. | `features/companies/middleware/plan-limit.go:12-60` |
| portal / waitlist / cuota | `ActiveSubscriptionQuery` | `features/portal/services/access.go:82`, `features/waitlist/services/offer.go:48`, `features/companies/services/storage-quota-service.go:26` |
| webhook | `/webhooks/dlocal` montado fuera del grupo backoffice | `routes/index.go:38` |
| pagos tenant | `ConfirmPayment` aplica el mismo `ApplyPaidSubscription` | `features/companies/handlers/company-payment-handler.go:324-348` |

## Divergencias con specs/ADRs

- `docs/backoffice/backoffice-domains-guide.md` (sección Users): describe `BackofficeUser {Name, UserName, Password}` y "login/refresh/logout"; el código añade 2FA obligatorio, passkeys, enrolamiento, bloqueo, `token_version` y auditoría (`models/backoffice-user.go:12-44`). La doc de arquitectura tampoco menciona seguridad, auditoría ni IA.
- Misma guía: `GET /backoffice/subscriptions/company/:id` y "pagos: lista y genera" en `/backoffice/payments`; la primera ruta fue eliminada (`routes/unused_routes_test.go:41`) y la segunda no tiene UI.
- Guía: límites `max_users`, `max_patients`, `max_offices`; el código usa además `max_whatsapp_messages` y `max_ai_budget_usd` (`pages/plans/plan-limits-editor.tsx:10-55`).
- Guía: "`Properties[enabled_features]` es un resumen"; coincide, pero el resumen omite `patient_portal`, `ai`, `whatsapp` (`backoffice-plan-handler.go:75-82`) y, sin features, omite `reports` (`:59-65`).
- Guía: roles canónicos y `Company.PlanCode` como parte del modelo; `PlanCode` de la empresa no lo lee nadie fuera de pagos (ver Hallazgos).
- ADR 0004/CLAUDE.md: mensajes como strings; el backoffice cumple. ADR 0002: handlers usan `tenantdb.System`, correcto (`backoffice-plan-handler.go:22`). Ningún ADR/spec de `docs/superpowers` cubre el backoffice.

## Hallazgos

| Sev | Descripción | path:line |
|---|---|---|
| Alta | `POST /companies/subscriptions/confirm-payment` marca como pagado el último pago pendiente y extiende/activa la suscripción sin verificar con dLocal y sin permiso alguno (solo Auth + Tenant); cualquier usuario autenticado puede activarse planes gratis | `features/companies/handlers/company-payment-handler.go:324-348`; `routes/company_routes.go:29` |
| Alta | Webhook dLocal: la firma se calcula con `DLocalSecret` sin exigir que esté definido (no está en las validaciones de release); con secreto vacío cualquiera puede firmar un `PAID`. Además no es idempotente: un `PAID` repetido extiende la suscripción otra vez | `features/backoffice/handlers/backoffice-payment-handler.go:160-198`; `core/config/config.go:120,192-210`; `subscription-payment-service.go:15-80` |
| Media | `DeleteCompanyUser` valida pertenencia a UNA empresa pero borra todos los `Environment` del usuario y el usuario en sí (pierde acceso a otras empresas) | `backoffice-company-handler.go:480-496` |
| Media | `GenerateUserPasswordResetLink` no verifica que el usuario pertenezca a la empresa de la URL (resto de acciones sí); un admin obtiene reset de cualquier usuario | `backoffice-company-handler.go:436-461` |
| Media | Acciones sensibles por GET no quedan en la auditoría: links de signup, de registro (POST, sí) y de reseteo de contraseña; tampoco logins fallidos | `middleware/backoffice-audit-middleware.go:59-62`; `routes/backoffice_routes.go:92,95` |
| Media | Admin puede borrarse a sí mismo o al último admin; sin guarda | `backoffice-user-handler.go:172-183` |
| Media | Nombre de usuario admin sin unicidad comprobada (crear/editar); `Login` usa `First` | `backoffice-user-handler.go:187-202,116-135`; `models/backoffice-user.go:15` |
| Media | Plan/features/roles se eliminan sin comprobar suscripciones, empresas o environments que los usan (el tenant queda sin permisos o sin plan) | `backoffice-plan-handler.go:262-278`; `backoffice-role-handler.go:101-110`; `backoffice-feature-handler.go:119-131` |
| Media | Endpoints de pago sin UI: `/backoffice/payments` (generar y listar) huérfanos; la doc los lista como sección | `routes/backoffice_routes.go:145-150`; `apps/backoffice/src/api` (sin servicio de pagos) |
| Media | `GeneratePayments` responde éxito aunque falle la mitad (se omiten con `continue`, sin error al cliente) y fija 1 mes | `backoffice-payment-handler.go:90-126` |
| Media | Eliminar una empresa solo hace borrado lógico de `Company`: Tenant, suscripciones y environments quedan; usuarios ven entornos sin empresa | `backoffice-company-handler.go:175-191`; `environment-handler.go:60-65` |
| Media | Wizard de alta: si falla la suscripción la empresa queda creada sin plan y sin reintento guiado | `pages/companies/create-company.tsx:135-155` |
| Media | Actualizar un plan con `feature_codes` pero sin `properties` reemplaza TODO `Properties` por solo `enabled_features` (borra límites y presupuesto IA); la UI siempre envía `properties`, la API no lo exige | `backoffice-plan-handler.go:226-240` |
| Baja | Durante el periodo de gracia (3 días) `GetPlanLimitForCompany` y `PlanBudget` usan `expires_at > now`: los límites se vuelven ilimitados (-1) y el presupuesto IA cae a 10 USD mientras el acceso sigue permitido | `plan-limit.go:14-19`; `budget.go:73-84`; `active-subscription.go:11-21` |
| Baja | `EnabledFeaturesForCompany` toma la suscripción más reciente sin mirar estado/vencimiento: el menú muestra módulos que la API rechaza con 403 | `enabled-features-service.go:47-56` |
| Baja | `Company.PlanCode` lo escribe el backoffice/registro/pagos pero ningún lector fuera de pagos lo usa; se desincroniza al crear suscripciones desde backoffice (empresa nace con `plan_code` vacío) | `backoffice-company-handler.go:114-119,153-162`; `subscription-payment-service.go:24,69` |
| Baja | Suscripción: `status`, `plan_code` y `company_id` no se validan contra catálogo/empresa (texto libre) | `backoffice-subscription-handler.go:26-37,59-85` |
| Baja | `UpdateCompanyUser` no valida que `role_id` exista | `backoffice-company-handler.go:345-349` |
| Baja | `BackofficeCompanyHandler.GetRoles` no está enrutado (código muerto; la UI usa `/backoffice/roles`) | `backoffice-company-handler.go:464-471`; `routes/backoffice_routes.go:118-125` |
| Baja | La UI de auditoría no expone el filtro `user_id` que soporta la API | `api/audit-service.ts:28-34`; `backoffice-audit-handler.go:41-47` |
| Baja | Links de signup/registro (72 h) son reutilizables y no atados a un email; quien los obtenga crea usuarios `admin` en la empresa hasta agotar `max_users` | `core/auth/jwt.go:410-417,445-450`; `user-handler.go:205-250` |
| Baja | Guardado de ajustes IA secuencial y no atómico: un fallo a mitad deja funciones guardadas parcialmente | `features/ai/handlers/backoffice-ai-handler.go:49-59` |
| Baja | Errores de asociación (features/permisos) en planes/features solo se registran y la API responde éxito | `backoffice-plan-handler.go:182-188`; `backoffice-feature-handler.go:62-67,92-97` |
| Baja | Docs desactualizadas respecto al código (2FA, auditoría, IA, rutas) | `docs/backoffice/backoffice-domains-guide.md`, `docs/backoffice/backoffice-architecture.md` |

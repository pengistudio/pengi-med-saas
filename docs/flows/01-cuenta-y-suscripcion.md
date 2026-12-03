# 01 - Cuenta, onboarding y suscripción

Flujos de usuario/negocio del dominio *cuenta*: alta de la clínica, acceso (login, 2FA, passkeys, refresh), equipo e invitaciones, perfil, home, ajustes, y suscripción/plan (límites, presupuesto IA). Toda afirmación cita `ruta:línea`; lo no trazado en código va marcado *(inferido)*.

Convenciones: rutas API relativas a `apps/api/`, rutas web relativas a `apps/web/src/`. Glosario según `CONTEXT.md:9-19` (Tenant = espacio de datos; Empresa = `Company`, dueña del plan; Miembro = `Environment`).

## Mapa de pantallas y rutas

| Ruta web | Página | Guarda | Entrada |
|---|---|---|---|
| `/login`, `/login/environments` | `sections/forms/login/login-form.tsx`, `pages/login/login-environments.tsx` | pública (`routes/routes.tsx:559-565`) | landing "Iniciar sesión" (`apps/landing/src/components/Navbar.astro:28`), email de reset/verify |
| `/register?token=` | `pages/register/register-page.tsx` | pública; exige token de backoffice | enlace enviado por ventas (*inferido*) |
| `/signup?token=` | `sections/forms/signup/signup-form.tsx` | pública; token de invitación | enlace copiado desde `/team` (`pages/team/team-page.tsx:348`) |
| `/verify-email?token=` | `pages/verify-email/verify-email-page.tsx` | pública | email de verificación |
| `/forgot-password`, `/reset-password?token=` | `sections/forms/forgot-password/*`, `reset-password/*` | públicas (`routes/routes.tsx:583-589`) | enlace "olvidé mi contraseña" (`login-form.tsx:112`), email |
| `/companies/new` | `pages/companies/create-company-page.tsx` | pública en el router (`routes/routes.tsx:567`) pero la API exige token | solo `login?intent=new_company` (`login-form.tsx:172`) |
| `/` | `pages/home/home.tsx` | `CheckAuth` (`contexts/check-auth.tsx`), sin permiso | nav-config ítem Inicio (`config/nav-config.ts:112`) |
| `/profile` | `pages/profile/profile.tsx` | `CheckAuth` | menú avatar (`sections/template/dashboard-template.tsx:283`) |
| `/settings` | `pages/settings/settings-page.tsx` | `CheckAuth` | nav inferior (`config/nav-config.ts:224`, `isBottom`) y menú avatar (`dashboard-template.tsx:286`) |
| `/team` | `pages/team/team-page.tsx` | `READ_TEAM` (`routes/routes.tsx:674-680`) | hub de ajustes (`components/features/settings/admin-links.tsx:52`) |
| `/subscription` | `pages/subscription/my-subscription-page.tsx` | solo `CheckAuth` (`routes/routes.tsx:718`) | hub de ajustes (`admin-links.tsx:101`), banner/pared de vencimiento (`dashboard-template.tsx:317`), `CheckPermission` plan (`components/custom/check-permission.tsx:50`) |
| `/privacy` | `pages/privacy/privacy-page.tsx` | `CheckAuth` | solo desde modal de `/subscription` (`my-subscription-page.tsx:106`) |
| `/dev/illustrations` | `pages/dev/illustration-gallery.tsx` | solo `isDev` (`routes/routes.tsx:540-552`) | manual |

Nav lateral (`config/nav-config.ts`): este dominio aporta Inicio (`/`, sin permiso) y Ajustes (`/settings`, bottom). Equipo, doctores, auditoría y suscripción NO están en el sidebar: viven en el hub de `/settings` (`admin-links.tsx:30-103`).

---

## Flujo 1 - Alta de una clínica nueva (onboarding)

1. **Actor y disparador.** Prospecto médico. Landing: no hay registro self-service; "Solicitar demo" va a `#contact` (`apps/landing/src/components/Navbar.astro:34`), el formulario hace `POST /contact` (`ContactForm.astro:110`, `routes/contact_routes.go:14`) que solo envía un email al equipo (`features/contact/handlers`, `SendContact` llama `mailer.SendContactMessage`). Un operador de ventas genera un token en backoffice (`POST` backoffice `/register-token`, `routes/backoffice_routes.go:89`; `features/backoffice/handlers/backoffice-company-handler.go:218`) y le entrega el enlace `/register?token=` *(inferido: no hay código que envíe el enlace)*.
2. **Cadena.**

```mermaid
sequenceDiagram
  actor P as Prospecto
  participant Web as /register (register-page.tsx)
  participant API as POST /auth/register
  participant DB
  participant Mail as mailer
  P->>Web: abre /register?token=
  Web->>Web: paso "choice": cuenta nueva | ya tengo cuenta
  Web->>API: register({token, company_name, username, email, password>=10})
  API->>API: ParseCompanyRegisterToken (72h, core/auth/jwt.go:453)
  API->>DB: tx: Tenant+seed exam catalog, Company(TRIAL), Role admin, User, owner, Environment, Subscription TRIAL 14d
  API-->>Mail: goroutine SendEmailVerification(/verify-email?token, 24h)
  API-->>Web: 201 auth.register.success
  Web->>P: pantalla "revisa tu correo" (register-page.tsx:125-150)
```

   - Servicio web `register` (`api/auth-service.ts:124`); handler `Register` (`features/users/handlers/user-handler.go:437-575`), rate limit 15/min/IP (`routes/user_routes.go:52`).
   - La transacción crea (en orden) `Tenant` con slug único y `DisplayToken` (`user-handler.go:472-479`), catálogo de exámenes (`:481`), `Company` plan `TRIAL` (`:486-491`), `User` con `EmailVerified=false` (`:504`), `owner_user_id` (`:514`), `Environment` con el rol canónico `admin` (`:519-525`) y `Subscription` activa de 14 días (`:530-535`).
   - Rama "ya tengo cuenta": `navigate("/login?intent=new_company")` (`register-page.tsx:244`) -> login normal -> `/companies/new` (`login-form.tsx:171-173`) -> `POST /companies` (`api/user-service.ts:27`; `routes/company_routes.go:35`; `CreateAdditionalCompany`, `company-handler.go:226-343`), con tope `User.MaxOwnedCompanies` (default 3, `features/users/models/user-model.go:19`; chequeo `company-handler.go:242-246`). Crea Tenant/Company/Environment admin/Subscription TRIAL igual que Register (no siembra el catálogo de exámenes: ver Hallazgos).
3. **Estados.** Ver *Máquina de estados de la cuenta de usuario* más abajo.
4. **Entradas/salidas.** Entrada: enlace de backoffice. Salida: `/verify-email` -> `/login`.
5. **Errores.** Token inválido/vencido 401 `auth.register.invalid_token` (`user-handler.go:445`); email/usuario tomado 409 (`:451`, `:455`); fallo de transacción 500 (`:545`). El token de registro NO se consume: sirve para múltiples altas durante 72h (ver Hallazgos). Si el envío del email falla solo se loguea (`:558`): el usuario queda sin verificar y sin forma de reenviar (Hallazgos).

## Flujo 2 - Verificación de email

1. **Actor/disparador.** Usuario recién registrado/invitado abre el enlace del email (`user-handler.go:554`).
2. **Cadena.** `/verify-email` -> `verifyEmail(token)` (`api/auth-service.ts:132`) -> `GET /auth/verify-email` (`routes/user_routes.go:50`) -> `VerifyEmail` (`user-handler.go:578-601`): valida JWT `email_verification` 24h (`core/auth/jwt.go:379-384`) y hace `UPDATE users SET email_verified=true, email_verified_at` (`:591`). UI con 3 estados loading/success/error (`pages/verify-email/verify-email-page.tsx:24-40`).
3. **Salidas.** Éxito -> botón a `/login` (`verify-email-page.tsx:64`). Error -> ilustración "link-expired" y botón a `/login`; no hay acción de reenvío (`:84`).
4. **Errores.** Token ausente 400, inválido 401 (`user-handler.go:581,587`); error de BD 500 (`:596`). El token es idempotente (reusable durante 24h).

## Flujo 3 - Login, 2FA, passkeys, selección de empresa

1. **Actor/disparador.** Usuario con cuenta verificada en `/login`.
2. **Cadena.**

```mermaid
sequenceDiagram
  actor U as Usuario
  participant L as LoginForm
  participant A as /auth/login
  participant E as /users/environments
  U->>L: usuario|email + password (min 6 en UI)
  L->>A: userLogin (auth-service.ts:12)
  A->>A: findUserByLogin, lockout, EmailVerified, 2FA?
  alt 2FA activo
    A-->>L: two_factor_required + mfa_token
    L->>A: POST /auth/login/2fa {mfa_token, code TOTP|recovery}
  end
  A-->>L: token (access) + exchange_token + cookie refresh_token
  L->>E: GET ?exchange_token (5 min)
  E-->>L: lista Environment+Company+permisos+enabled_features
  alt 1 empresa
    L->>U: setEnvironment + navigate("/")
  else 2+ empresas
    L->>U: pantalla de elección (login-environments.tsx:78-123)
  end
```

   - `Login` (`user-handler.go:62-119`): busca por usuario o email (`findUserByLogin`, `:767`), bloqueo por cuenta `AUTH_LOCKOUT_MAX_ATTEMPTS=5` / 15 min (`core/config/config.go:59-60`, `features/users/handlers/account-lockout.go:71-139`), exige `EmailVerified` (`:101`, 403 `E-AUTH-011` -> alerta roja en UI `login-form.tsx:129-131`), 2FA (`:107`) o `issueSession` (`:125-150`: access token con `auth_time`, familia de refresh con cookie, exchange token).
   - `LoginTwoFactor` (`two-factor.go:228-275`): valida `mfa_token`, `EmailVerified`, que la contraseña no cambió, y acepta TOTP o código de recuperación.
   - Passkeys: `POST /auth/passkey/begin|login` (`routes/user_routes.go:56-57`; `passkey.go:365,390`, comprueba `EmailVerified` en `:439`); un passkey omite el 2FA (comentario `routes/user_routes.go:34`). Botón en el login (`sections/forms/login/passkey-login-button.tsx`).
   - Entorno: `GetEnvironmentsFromUser` (`features/users/handlers/environment-handler.go:31-70`) recalcula `enabled_features` en vivo desde el plan (`:51`, `features/companies/services/enabled-features-service.go:47-56`). Con 1 entorno el frontend entra directo (`login-environments.tsx:39-43`).
   - **Sesión viva.** Token de acceso corto (`AUTH_EXP`), refresh con rotación y detección de reuso (`refresh-token-service.go:93-190`, `RefreshAuthToken` `user-handler.go:152-175`). Front: `CheckAuth` agenda refresh 60 s antes de expirar (`contexts/check-auth.tsx:31-72`) y `api/index.ts:127-148` reintenta un 401 una vez vía `/auth/refresh` y, si falla, `handleSessionExpired` (`:20-31`). Al arrancar, `refreshEnvironment` relee permisos/features (`dashboard-template.tsx:91-93`, `lib/refresh-environment.ts`).
   - **Middlewares por petición.** `AuthMiddleware` (token tipo `access_token`, no backoffice/portal, usuario vivo y no emitido antes del último cambio de contraseña: `features/users/middleware/auth-middleware.go:14-96`) -> `TenantMiddleware` (cabecera `X-Tenant-Slug`; exige un `Environment` del usuario en esa empresa; si `tenant.RequireMFA` y el usuario no tiene 2FA/passkey -> 403 `tenant.security.mfa_required`: `features/tenants/middleware/tenant-middleware.go:15-72`) -> `SubscriptionMiddleware` (suscripción activa con 3 días de gracia, carga permisos del plan: `subscription-middleware.go:22-60`) -> `RequirePermission`/`RequireRolePermission`.
3. **Salidas.** `navigate("/")` (home). Logout: `useAuth.logout` revoca la familia de refresh en background y limpia el estado (`hooks/use-auth.tsx:41-48`; `Logout` `user-handler.go:180-192`).
4. **Errores.** Credenciales inválidas 401; cuenta bloqueada 429 (`accountLockedResponse`); email sin verificar 403; refresh reusado/revocado 401 con mensajes `auth.refresh.reused|revoked` (`check-auth.tsx:43-56`); 403 con `E-PERM-002/003` dispara `refreshEnvironmentThrottled` (`api/index.ts:166-176`); 403 `E-BO-007` activa la pared de suscripción vencida (`:160-164`); 403 MFA requerido -> `MFARequiredGuard` (`:152-161`, `lib/mfa-required.ts:10` envía a `/profile`).

## Flujo 4 - Recuperar y cambiar contraseña

1. **Olvidé mi contraseña.** `/forgot-password` -> `forgotPassword(identifier)` (`api/auth-service.ts:89`) -> `POST /auth/forgot-password` -> `ForgotPassword` (`user-handler.go:731-762`): respuesta idéntica exista o no el usuario; envía en goroutine el email con token de un solo uso (huella de la contraseña actual) válido 1 h (`core/auth/jwt.go:324-328`; `/reset-password?token=` en `:751`). `/reset-password` -> `resetPassword` (`auth-service.ts:99`) -> `ResetPassword` (`:603-647`): valida token, hash, `storeNewPassword` (sella `password_changed_at`, limpia el lockout, `:711-721`), revoca todas las sesiones (`:640`) y manda alerta de seguridad por email (`:644`). Éxito -> `navigate("/login")` (`reset-password-form.tsx:123`). Mínimo 10 caracteres (`user-handler.go:606`).
2. **Cambiar contraseña (logueado).** Card en `/profile` (`components/features/profile/change-password-card.tsx`) -> `changePassword` (`auth-service.ts:49`) -> `POST /users/change-password` (`routes/user_routes.go:28`, rate limit) -> `ChangePassword` (`user-handler.go:652-702`): pide la actual (con lockout), rechaza igual a la anterior, revoca sesiones y alerta por email. La app cierra sesión y pide login de nuevo (comentario `:651`).
3. **Errores.** Token inválido/ya usado 401 `auth.reset_password.invalid_token` (`:615,626`); actual incorrecta 422 `auth.change_password.wrong_current` (`:676`). Un usuario sin email no recibe nada pero ve éxito (`:740-743`).

## Flujo 5 - Invitar a un miembro al equipo y alta por enlace

1. **Actor/disparador.** Admin (rol con `MANAGE_TEAM_MEMBERS`) en `/team` pulsa "Invitar".
2. **Cadena.**

```mermaid
flowchart LR
  A[team-page: elegir rol] -->|generateInviteLink| B[POST /companies/team/invite-link]
  B -->|RequireRolePermission MANAGE_TEAM_MEMBERS| C[GenerateInviteLink]
  C -->|JWT company_signup 72h company_id+role_id| D[enlace /signup?token=]
  D --> E[signup-form: paso email]
  E -->|GET /auth/signup/company/check-email| F{existe el email?}
  F -- no --> G[POST /auth/signup/company: crea User+Environment + email verificación]
  F -- si --> H[POST /auth/signup/company/join: password + crea Environment + sesion]
  G --> I[/login tras verificar/]
  H --> J[/login/environments]
```

   - `generateInviteLink` (`api/team-service.ts:27`) -> `routes/company_routes.go:53` -> `GenerateInviteLink` (`company-handler.go:116-147`): solo roles canónicos (`admin`, `doctor`, `recepcionista`, `contador`: `features/users/data/role-data.go:8-17`). El enlace se arma en el front con `window.location.origin` (`team-page.tsx:348`).
   - `/signup` (`signup-form.tsx:106-157`): `checkCompanySignupEmail` revela si el email existe (`user-handler.go:313-331`). Cuenta nueva -> `SignUpWithCompanyToken` (`:197-309`): valida límite `max_users` (`:221`), crea User + Environment en transacción (`:253-275`), manda email de verificación (`:284-298`). Cuenta existente -> `JoinCompanyWithExistingAccount` (`:337-432`): verifica contraseña con lockout (`:368`), rechaza duplicado `company.team.already_member` (`:385`), crea `Environment` (con nombre = razón social, `:405-410`) y abre sesión (con 2FA devuelve challenge, `:423`).
   - Otras acciones del equipo: listar `GET /companies/team` y `/roles` (`READ_TEAM`, `company_routes.go:51-52`), cambiar rol `PUT /companies/team/:environment_id/role` (`MANAGE_TEAM_MEMBERS`, `:54`; `UpdateTeamMemberRole` `company-handler.go:155-215`, impide dejar a la empresa sin admin `:188-198`). En UI el usuario no edita su propio rol (`team-page.tsx:146`).
3. **Entradas/salidas.** Entrada: botón Invitar (`team-page.tsx:401,424`). Salida: invitado va a `/login` o `/login/environments`.
4. **Errores.** Token inválido 401 `auth.signup.company.invalid_token` (`user-handler.go:208`); empresa no existe 404; límite de usuarios 403 `plan.limit.users` (`:222`); usuario/email duplicados 409 (`:228,231`); rol inexistente cae a `admin` silenciosamente (`:236-248`). NO existe endpoint ni UI para quitar a un miembro (Hallazgos).

## Flujo 6 - Perfil, 2FA y passkeys

1. **Actor/disparador.** Cualquier miembro en `/profile` (`pages/profile/profile.tsx`).
2. **Cadena.** `getProfile(environmentId)` / `updateProfile` (`api/user-service.ts:55-69`) -> `GET|PUT /users/profile` (`routes/user_routes.go:29-30`, solo `AuthMiddleware`) -> `ProfileHandler` (`profile-handler.go:57,102`). Cambiar el email exige contraseña actual (`:116`, `authorizeEmailChange :158`, lockout compartido); `changeEmail` solo actualiza `email` (`:196-221`): `email_verified` queda `true` y no se envía alerta (Hallazgos). 2FA: `/users/me/2fa/{setup,enable,disable,recovery-codes}` (`routes/user_routes.go:34-38`, `two-factor.go:366-561`; secreto TOTP sellado con `secretbox`, códigos de recuperación hash SHA-256 de un solo uso `:84-140`). Passkeys: `/users/me/passkeys*` (`user_routes.go:42-45`; registro exige contraseña y sesión fresca `passkey.go:61-77`). Cada evento (contraseña, 2FA on/off, recovery, passkey +/-) manda email de alerta (`security-alert.go:17-32`).
3. **Política de la clínica.** `PUT /tenants/security` `{require_mfa}` (`routes/tenant-routes.go:62`, `MANAGE_CLINIC_SETTINGS`, UI `sections/settings/security-settings.tsx:21`): se rechaza con 409 mientras el admin no tenga 2FA propio (`features/tenants/handlers/tenant-security.go:44-52`); desde entonces `TenantMiddleware` bloquea a quien no tenga 2FA/passkey y `MFARequiredGuard` lo manda a `/profile`.
4. **Errores.** Contraseña/código erróneo -> 422 (nunca 401 para no cerrar sesión, `routes/user_routes.go:32-33`); cuenta bloqueada 429.

## Flujo 7 - Home (dashboard)

1. **Actor/disparador.** Cualquier miembro autenticado al entrar a `/`.
2. **Cadena.** `getDashboardStats` (`api/clinical-service.ts:955`) -> `GET /companies/dashboard/stats` (`routes/company_routes.go:24`; solo Auth + Tenant, sin `SubscriptionMiddleware`, accesible con suscripción vencida) -> `GetDashboardStats` (`features/companies/handlers/dashboard-handler.go:112-327`) con `tenantdb.For`. Devuelve totales, agenda del día, pacientes críticos, borradores pendientes, facturas fallidas, tareas abiertas y bloque de suscripción con `enabled_features` de solo 6 banderas (`:296-303`).
3. **Frontend.** `Home` oculta tarjetas según plan (`features.x !== false`) y permisos (`home.tsx:61-80`), pero `AttentionStrip` recibe críticos/borradores solo filtrados por `clinicalOn` (`home.tsx:119-123`). Barra de presupuesto IA solo si plan IA y permiso `USE_AI_*` (`home.tsx:43-46`).
4. **Salidas.** Botones a `/clinical/create`, `/billing/create`, agenda; tarjeta de suscripción -> `/subscription` (`sections/dashboard/subscription-summary.tsx:56`, `attention-strip.tsx:243`).

## Flujo 8 - Ajustes de la clínica

1. **Actor/disparador.** Miembro en `/settings` (sin guarda de ruta; cada sección se muestra según permiso, `settings-page.tsx:98-114`).
2. **Cadena.** `getUISettings`/`updateUISettings` (`api/settings-service.ts:80,104-110`) -> `GET|PUT /tenants/settings` (`routes/tenant-routes.go:56-58`; PUT = `RequireRolePermission MANAGE_CLINIC_SETTINGS`, cualquier plan) -> `tenant-handler.go:319,416` (columnas de paciente, formulario de consulta, sistema CIE10/11, kanban auto-archivo, auto no-show de agenda, opt-in IA `ai.enabled`: `features/tenants/models/tenant-model.go:12-60`). Logo: `PUT /tenants/logo` (`MANAGE_CLINIC_BRANDING`, `tenant-routes.go:52`), `GET /tenants/logo` (sin handler envelope, descarga). SRI (firma e info del emisor): ver Hallazgos (alta) y dominio facturación. Token de la TV de sala de espera: `GET|POST /tenants/display-token` + `/qr` (`MANAGE_TEAM_MEMBERS`, `tenant-routes.go:28-31`) -> público `GET /public/appointments/today` (`:37-39`).
3. **Hub de enlaces.** `AdminLinks` agrupa Facturación, Equipo (Equipo/Doctores/Auditoría), Portal, WhatsApp, Plan (`admin-links.tsx:30-103`), cada uno filtrado por permiso + `enabled_features`.
4. **Errores.** 403 `permission.error.insufficient` o 403 plan `subscription.error.feature_not_included`; 409 `E-TEN-006` al exigir MFA sin 2FA propio.

## Flujo 9 - Suscripción: ver, renovar, cambiar de plan

1. **Actor/disparador.** Miembro en `/subscription` (cualquier rol: la ruta web no tiene `CheckPermission`, `routes/routes.tsx:718`; los endpoints tampoco, `company_routes.go:25-31`). Disparadores automáticos: banner de gracia / pared de vencimiento (`dashboard-template.tsx:254-347`), redirección si `days_left < -3` (`check-auth.tsx:95`), pantalla "no incluido en tu plan" (`check-permission.tsx:41-56`).
2. **Cadena.**

```mermaid
sequenceDiagram
  actor U as Miembro
  participant W as my-subscription-page
  participant API as /companies/subscriptions/*
  participant D as dLocal
  participant WH as POST /webhooks/dlocal
  W->>API: GET plans (can_renew=true) / me / payments
  U->>W: elige plan + meses
  W->>API: POST pay {plan_code, months}
  alt plan gratis (price 0) | prorrata < 1 USD
    API-->>W: free + immediate (cambia plan ya)
  else baja de plan estando activo y months<=0
    API-->>W: free + deferred (NextPlanCode/PlanChangeAt = vencimiento)
  else sube de plan (actual de pago)
    API->>D: CreatePayment(prorrata, months=0)
  else renovacion / sube desde trial
    API->>D: CreatePayment(precio, months)
  end
  API-->>W: checkout_url -> window.location
  D-->>WH: webhook firmado (HMAC) status PAID
  WH->>WH: ApplyPaidSubscription
  D-->>W: vuelve a /subscription?status=success
  W->>API: POST confirm-payment (sin verificar con dLocal)
```

   - Servicios: `api/subscription-service.ts:51-94`. Handlers: `features/companies/handlers/company-payment-handler.go` (`GetAvailablePlans :118`, `PaySubscription :148-322`, `ConfirmPayment :324-349`, `GetMySubscription :351-393`, `CancelPlanChange :395-420`, `GetSubscriptionPayments :422-439`).
   - Reglas de plan: gratis -> inmediato (`:178-192`); más barato y activo sin meses -> diferido (`:194-208`); más caro y plan actual de pago -> prorrata `(Δprecio * díasRestantes/30)` (`:210-273`); mismo precio/baja con meses/desde trial -> renovación (`:277-322`). `ApplyPaidSubscription` (`features/companies/services/subscription-payment-service.go:18-77`): upgrade inmediato sin extender; cambio con plan de pago activo se difiere al vencimiento y se suma el período; si estaba vencida reinicia hoy (calendario `America/Guayaquil`, fin de día: `models/subscription-term.go:11-46`).
   - Plan diferido: se aplica de forma perezosa cuando alguien consulta `GET /subscriptions/me` o `dashboard/stats` (`checkAndApplyPendingPlanChange :84-99`, llamadas `:363`, `dashboard-handler.go:272`); no hay scheduler.
   - Webhook (módulo backoffice): `routes/index.go:38`, `features/backoffice/handlers/backoffice-payment-handler.go:160-203` (HMAC `X-Signature`, marca pagado y aplica).
   - Pagos pendientes: un nuevo `pay` cancela los pendientes previos (`:245-247,294-296`); `GET payments` cancela los de más de 24 h (`:429-431`).
3. **Gating por plan (qué mira el backend).**

| Mecanismo | Dónde | Comportamiento |
|---|---|---|
| Permisos del plan | `SubscriptionMiddleware` (`subscription-middleware.go:22-60`) + `RequirePermission` (`:85-95`) | suscripción `active` y `expires_at > now-3d` (`services/active-subscription.go:13-21`); permiso debe estar en plan **y** rol |
| Solo rol (admin básico) | `RequireRolePermission` (`:103-105`) | equipo, logo, ajustes, token de TV: no depende del plan ni de la suscripción vencida |
| `enabled_features` | `enabled-features-service.go:12-32` | 9 banderas calculadas desde las categorías de permisos del plan (CLINICAL, BILLING, TEAM, KANBAN, WHATSAPP, PATIENT_PORTAL, AI, CASH, REPORTS); solo oculta UI |
| Límites numéricos | `plan-limit.go:14-64`: `max_users` (signup/join, `user-handler.go:221,358`), `max_patients` (`clinical/handlers/patient-handler.go:53`, `whatsapp/handlers/conversation-handler.go:294`), `max_whatsapp_messages` (`whatsapp/services/usage.go:21,60`) | -1/ausente = ilimitado; usa `expires_at > now` (sin gracia) |
| Cuota de adjuntos | `Plan.StorageQuotaMB` (`models/plan-model.go:21`), `services/storage-quota-service.go:16-35` | 0 = sin adjuntos |
| Presupuesto IA | `max_ai_budget_usd` (`features/ai/services/budget.go:20`), default 10 USD si falta; clínica solo ve % | doble llave: Feature IA del plan + `ai.enabled` de la clínica (`tenant-model.go:19-23`) |

   El plan `TRIAL` (14 días, `Price 0`, `can_renew=false`, features CLINICAL+KANBAN, `max_users 1`, `max_patients 15`) se siembra en `migrations/code-migrations/2026/seed_trial_plan.go:15-39` y `migrations/baseline.go:36-37`.
4. **Estados.** Ver *Máquina de estados de la suscripción*.
5. **Errores.** Plan inexistente 400 (`:169`); fallo de dLocal 500 `company.payment.create.error` (`:242,291`); `confirm-payment` sin pendiente 404 (`:334`); suscripción vencida más de 3 días -> toda ruta con `SubscriptionMiddleware` responde 403 `subscription.error.inactive` con `E-BO-007` y la UI muestra la pared (`subscription-middleware.go:45`, `api/index.ts:160-164`, `dashboard-template.tsx:327-347`).

## Flujo 10 - Permisos y roles (cómo se decide qué ve cada miembro)

1. Catálogo de permisos en `features/permissions/data/permission-data.go` (12 categorías), espejo en `lib/constants.ts` `PERMISSIONS`; paridad verificada (54 IDs backend, ninguno falta en el front).
2. Roles canónicos globales (compartidos por todos los tenants): `admin` (todos), `doctor`, `recepcionista`, `contador` (`role-data.go:8-61`). `GetTeamRoles` filtra por la lista canónica (`company-handler.go:101-108`).
3. Front: `<CheckPermission permissions feature>` (`components/custom/check-permission.tsx:25-80`): espera el refresco del entorno si los permisos persistidos pueden ser viejos, luego plan (`feature`) y luego rol; el nav aplica `filterNavItems` (`config/nav-config.ts:81-91`). Backend es la barrera real (`docs/backend/permissions-system.md:85-86`).

---

## Máquinas de estado

### Cuenta de usuario / sesión

```mermaid
stateDiagram-v2
  [*] --> SinVerificar: Register / SignUpWithCompanyToken
  SinVerificar --> Verificado: GET /auth/verify-email (token 24h)
  SinVerificar --> SinVerificar: login 403 E-AUTH-011 (sin reenvio)
  Verificado --> Bloqueado: 5 fallos de password/2FA (15 min)
  Bloqueado --> Verificado: pasa el tiempo / reset de password
  Verificado --> ChallengeMFA: password ok y 2FA activo
  ChallengeMFA --> SesionActiva: TOTP o recovery code
  Verificado --> SesionActiva: password ok / passkey
  SesionActiva --> SesionActiva: refresh rotativo
  SesionActiva --> Cerrada: logout, cambio/reset de password, reuso de refresh
  Cerrada --> Verificado
```

### Suscripción

`Subscription.Status` solo toma el valor `"active"` en todo el código (`user-handler.go:531`, `company-handler.go:306`, `subscription-payment-service.go:70`); el "vencimiento" se deriva de `ExpiresAt`.

```mermaid
stateDiagram-v2
  [*] --> TrialActivo: alta (14 dias, plan TRIAL)
  TrialActivo --> PagoActivo: pago dLocal (ConfirmPayment o webhook PAID)
  TrialActivo --> Gracia: ExpiresAt pasa
  PagoActivo --> PagoActivo: renovacion (+N meses)
  PagoActivo --> CambioPendiente: baja de plan (NextPlanCode/PlanChangeAt)
  CambioPendiente --> PagoActivo: aplicado al consultar /me o dashboard, o cancelado
  PagoActivo --> Gracia: ExpiresAt pasa
  Gracia --> PagoActivo: pago (reinicia hoy fin de dia)
  Gracia --> Vencida: pasan 3 dias
  Vencida --> PagoActivo: pago (solo /companies/subscriptions/* sigue accesible)
```

Pago (`SubscriptionPayment.Status`): `pending` -> `paid` (webhook o confirm-payment) | `cancelled` (nuevo pay o >24h) | otros estados de dLocal en minúscula (`backoffice-payment-handler.go:183`).

---

## Entradas/salidas con otros dominios

**Salidas (este dominio llama a otros):**

| A | Qué | Dónde |
|---|---|---|
| clinical | siembra catálogo de exámenes al registrar | `features/users/handlers/user-handler.go:481` (`clinical_services.SeedExamCatalog`) |
| clinical | límite `max_patients` usa `ExceedsPlanLimit` (inbound a este dominio, ver abajo) | `features/clinical/handlers/patient-handler.go:53` |
| clinical / agenda | dashboard consulta pacientes, citas, borradores, facturas fallidas, tareas | `features/companies/handlers/dashboard-handler.go:122-258` |
| notificaciones/email | `mailer.SendEmailVerification`, `SendPasswordReset`, alertas de seguridad | `user-handler.go:557,755`; `features/users/handlers/security-alert.go:36-65` |
| contacto | landing `POST /contact` | `apps/landing/src/components/ContactForm.astro:110` |
| backoffice | token de registro; webhook de pago comparte `ApplyPaidSubscription` | `features/backoffice/handlers/backoffice-company-handler.go:218`, `backoffice-payment-handler.go:160-203` |
| dLocal (externo) | crear pago de suscripción | `company-payment-handler.go:232,281` |
| agenda | TV pública de sala de espera | `features/tenants/handlers/tenant-handler.go:369` (`GetTodayAppointmentsPublic`) |
| front otros dominios | el servicio de dashboard/token de TV vive en `api/clinical-service.ts:825-864,955` | idem |

**Entradas (otros dominios llaman a este):**

| De | Qué | Dónde |
|---|---|---|
| todas las rutas con plan | `AuthMiddleware`, `TenantMiddleware`, `SubscriptionMiddleware`, `RequirePermission` | `routes/billing-routes.go:24`, `clinical_routes.go:36`, `audit_routes.go:18`, `cash-routes.go:22`, `reports-routes.go:23`, etc. |
| clinical / whatsapp | `ExceedsPlanLimit(max_patients)` | `clinical/handlers/patient-handler.go:53`, `whatsapp/handlers/conversation-handler.go:294` |
| whatsapp | `GetPlanLimitForCompany(max_whatsapp_messages)` | `features/whatsapp/services/usage.go:60` |
| ai | `PlanBudget` lee la suscripción; `enabled_features.ai` | `features/ai/services/budget.go:60-80` |
| clinical (adjuntos) | `StorageQuotaBytes` | `features/companies/services/storage-quota-service.go:16` |
| facturación | `/tenants/sri/*` (firma e info del emisor) vive en este router | `routes/tenant-routes.go:47-54` |
| doctores/agenda/portal/whatsapp/caja/reportes (web) | `CheckPermission feature=...`, `filterNavItems`, `isFeatureEnabled` | `components/custom/check-permission.tsx:25-56`, `config/nav-config.ts` |
| backoffice | crea/edita planes, features, suscripciones | `features/backoffice/handlers/backoffice-plan-handler.go`, `backoffice-subscription-handler.go:70` *(otro dominio)* |

## Divergencias con specs/ADRs

| Documento | Dice | Código |
|---|---|---|
| `docs/backend/permissions-system.md:91` | `EnabledFeatures {clinical, billing, team, kanban}` | 9 banderas (`enabled-features-service.go:20-31`) |
| `permissions-system.md:16-17` | categorías `CLINICAL, BILLING, TEAM, KANBAN, AUDIT` | 12 (`permission-data.go`: + AI, CASH, DOCUMENTS, PATIENT_PORTAL, REPORTS, SETTINGS, WHATSAPP) |
| `permissions-system.md:~98` | se entrega también en `GET /tenants/features` | esa ruta no existe (`routes/tenant-routes.go`; `routes/unused_routes_test.go:38` la lista entre las removidas) |
| `permissions-system.md:56-61` | ruta de equipo `/team` | real: `/companies/team` (`routes/company_routes.go:46`) |
| `permissions-system.md:94` | "Sin suscripción, todos quedan en `true`" | `DefaultEnabledFeatures` pone `true` solo clinical/billing/team/kanban/cash (`tenant-model.go:125-133`) |
| `docs/backend/permissions-system.md:108` / skill `create-feature` | "calculado en vivo, no se edita" | `GetAvailablePlans` muestra `Plan.Properties["enabled_features"]` guardado (`company-payment-handler.go:127-130`), fuente distinta del cálculo real (`plan_features`) |
| `CONTEXT.md:17-19` | evitar "environment/entorno" y "compañía" | se usan en rutas, pantallas y API (`/users/environments`, `pages/login/login-environments.tsx`, `/companies`) |
| `CONTEXT.md:13-14` | Empresa y tenant son uno a uno | `Register`/`CreateAdditionalCompany` crean un par por empresa; un usuario puede tener hasta 3 (`user-model.go:19`) cada una con su propio TRIAL de 14 días |
| ADR 0002 (aislamiento por tenant) | handlers acceden vía `tenantdb.For` | `CompanyHandler`, `CompanyPaymentHandler` y `TenantMiddleware` usan `h.db`/`db` sin atar (`company-handler.go:48,173`, `company-payment-handler.go:120,156`, `tenant-middleware.go:25`); funciona porque filtran por `company_id`/slug y las tablas implicadas son globales *(inferido)* |
| CLAUDE.md (toasts en servicio) | `notifySuccess`/`notifyError` en servicio | `confirmPayment` y varios servicios de auth sin flags; no contradice reglas *(sin divergencia relevante)* |

## Hallazgos

| # | Sev | Descripción | Ubicación |
|---|---|---|---|
| 1 | alta | `POST /companies/subscriptions/confirm-payment` marca como `paid` el último pago pendiente y extiende/cambia el plan SIN verificar con dLocal y sin permiso de rol: basta `pay` + llamar a `confirm-payment` (el front lo llama con solo `?status=success` en la URL). Cualquier miembro (incl. contador/recepcionista) puede activar planes gratis | `features/companies/handlers/company-payment-handler.go:324-349`; `routes/company_routes.go:27`; `pages/subscription/my-subscription-page.tsx:469-472` |
| 2 | alta | `PUT /tenants/sri/signature` y `/sri/info` usan `RequirePermission` pero el grupo `/tenants` no monta `SubscriptionMiddleware`: `allowed_permissions` nunca se carga y ambas rutas responden siempre 403 `feature_not_included`. El test inyecta los permisos a mano y lo oculta | `routes/tenant-routes.go:22,47-54`; `subscription-middleware.go:85-91`; `routes/tenant_permissions_test.go:50-57` |
| 3 | alta | `ApplyPaidSubscription` no es idempotente: si el pago ya se marcó `paid` por `confirm-payment` y luego llega el webhook `PAID` (o dLocal reenvía), se suma otro período (y el webhook no revisa estado previo) | `features/backoffice/handlers/backoffice-payment-handler.go:183-199`; `company-payment-handler.go:337-346`; `subscription-payment-service.go:18-77` |
| 4 | media | `GET /companies/dashboard/stats` sin permiso: cualquier rol (p. ej. contador) recibe nombres de pacientes críticos, agenda del día y borradores; el front solo filtra por plan, no por permiso (`AttentionStrip`) | `routes/company_routes.go:24`; `dashboard-handler.go:112-258`; `pages/home/home.tsx:119-123` |
| 5 | media | `PaySubscription`, `confirm-payment` y `plan-change` no exigen permiso (ni rol admin): cualquier miembro puede cambiar/bajar el plan de la clínica o cancelar un cambio. La ruta `/subscription` tampoco tiene `CheckPermission` | `routes/company_routes.go:25-31`; `routes/routes.tsx:718` |
| 6 | media | `PaySubscription` no valida `can_renew`: se puede pedir el plan `TRIAL` (precio 0) u otro plan no renovable y se aplica de inmediato como "cambio gratis" | `company-payment-handler.go:167-192` (vs filtro solo en listado `:120`) |
| 7 | media | No hay reenvío de email de verificación: token de 24 h, `Login` rechaza sin verificar y `forgot-password` no verifica el email; si el correo falla o caduca el usuario queda bloqueado (callejón sin salida) | `user-handler.go:101,284-298,557-562`; `pages/verify-email/verify-email-page.tsx:84`; `routes/user_routes.go:49-61` |
| 8 | media | `JoinCompanyWithExistingAccount` abre sesión sin comprobar `EmailVerified` (Login y passkey sí lo hacen), saltándose la verificación | `user-handler.go:337-431` vs `:101`, `passkey.go:439` |
| 9 | media | Cambio de email desde perfil deja `email_verified=true` sin re-verificar ni mandar alerta de seguridad al correo anterior | `profile-handler.go:196-221`; `security-alert.go:17-22` (sin evento de email) |
| 10 | media | Los tokens de invitación (72 h) y de registro (72 h) son JWT sin estado: no se consumen, no se pueden revocar y no están atados a un email; el de registro permite crear empresas ilimitadas durante 72 h | `core/auth/jwt.go:410-460`; `user-handler.go:443` |
| 11 | media | Límites de plan (`max_users`, `max_patients`, `max_whatsapp_messages`) y presupuesto IA leen `expires_at > now` sin gracia: durante los 3 días de gracia el límite desaparece (ilimitado) y la IA cae al default de 10 USD, mientras el middleware sí deja operar | `plan-limit.go:16-18`; `features/ai/services/budget.go:73-77` vs `services/active-subscription.go:13-21` |
| 12 | media | Trial con `max_users=1` permite generar enlaces de invitación en `/team`, pero el alta falla con `plan.limit.users`; el límite solo se comprueba al usar el enlace | `seed_trial_plan.go:28-31`; `company-handler.go:116-147` (sin chequeo); `user-handler.go:221` |
| 13 | media | Grace/vencida en el front usa `int(horas/24)` (trunca a 0): el banner de gracia no aparece el primer día y entre 72 h y 96 h el backend ya devuelve 403 pero `graceDaysLeft=-3` impide la pared y no redirige (redirige solo con `< -3`) | `contexts/check-auth.tsx:95-101`; `sections/template/dashboard-template.tsx:254-255,301-310`; `company-payment-handler.go:367` |
| 14 | media | No existe forma de quitar a un miembro ni de que se vaya: solo cambiar rol. Un ex empleado conserva acceso a la clínica | `routes/company_routes.go:50-55` (sin DELETE); `api/team-service.ts` |
| 15 | media | `/login/environments` con 0 entornos renderiza `null` para siempre (pantalla en blanco); "Cancelar" navega a `/login` sin cerrar la sesión (el token ya está guardado) | `pages/login/login-environments.tsx:63-65,53-55`; `login-form.tsx:171-175` |
| 16 | media | `CreateAdditionalCompany` no siembra el catálogo de exámenes (Register sí): una segunda clínica nace con catálogo vacío | `company-handler.go:261-318` vs `user-handler.go:481` |
| 17 | media | La verificación por email es la única puerta (sin captcha) y `check-email` de signup revela si un email existe a quien tenga cualquier token de invitación | `user-handler.go:313-331` |
| 18 | baja | Hub de ajustes muestra "Configuración SRI" con `READ_BILLING` pero la ruta exige `MANAGE_SRI_SETTINGS`: la recepcionista ve el enlace y cae en "sin acceso" | `components/features/settings/admin-links.tsx:36-41`; `routes/routes.tsx:356-362` |
| 19 | baja | Permisos huérfanos sin uso en rutas: `CREATE_TEAM`, `UPDATE_TEAM`, `DELETE_TEAM` (las rutas usan `MANAGE_TEAM_MEMBERS`); `DOWNLOAD_PATIENT_REPORT` solo en matriz de rol | `features/permissions/data/permission-data.go`; `routes/company_routes.go:51-54` |
| 20 | baja | Propiedades de plan no aplicadas: `trial_days` (el 14 está hardcodeado) y `max_offices` (editable en backoffice, ningún código lo lee) | `seed_trial_plan.go:30-31`; `user-handler.go:533`; `company-handler.go:308`; `apps/backoffice/src/pages/plans/plan-limits-editor.tsx:8` |
| 21 | baja | `/subscription` compara planes con `Plan.Properties.enabled_features` y solo 5 claves (`FEATURE_KEYS`), no con las 9 reales; el dashboard devuelve 6 | `company-payment-handler.go:127-130`; `pages/subscription/my-subscription-page.tsx:121`; `dashboard-handler.go:296-303` |
| 22 | baja | `ExchangeAuthMiddleware`: la condición `token=="" && POST || PUT || PATCH` tiene precedencia errónea (lee el body de todo PUT/PATCH aunque ya haya token); además el exchange token viaja en la query `?exchange_token=` | `features/users/middleware/auth-middleware.go:106`; `api/user-service.ts:11` |
| 23 | baja | `/companies/new` está fuera de `CheckAuth` y solo se alcanza desde `login?intent=new_company`; un usuario ya dentro no tiene UI para crear otra clínica ni para cambiar de empresa sin cerrar sesión | `routes/routes.tsx:567`; `grep` sin otros enlaces (`login-form.tsx:172`) |
| 24 | baja | `/privacy` solo accesible desde el modal de `/subscription`; no hay enlace en el sidebar ni en login/registro (aunque la landing tiene su propia política) | `pages/subscription/my-subscription-page.tsx:106`; `apps/landing/src/pages/privacy-policy.astro` |
| 25 | baja | Password del login valida `min(6)` en UI mientras alta/reset/cambio exigen 10 (`binding:min=10`); `SignUpWithCompanyToken` no valida formato de email | `sections/forms/login/login-form.tsx` (schema); `features/users/dto/user-dto.go:16-19` |
| 26 | baja | Docs desactualizadas respecto al código (ver Divergencias) | `docs/backend/permissions-system.md:16,56,91-98` |

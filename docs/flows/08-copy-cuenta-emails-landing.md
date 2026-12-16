# 08 - Revisión de copy: cuenta, emails, landing y textos fuera del catálogo

> **Regla vigente:** Todo el texto en español usa usted (personal y pacientes), sin asumir género. Las plantillas registradas en Meta no se modifican. Las menciones a "tú" en este informe describen el estado previo a esa decisión.

Alcance: catálogo `messages_es.json` (prefijos de cuenta/sesión/equipo/tareas/notificaciones/auditoría/navegación + códigos `E-AUTH/COMP/TEN/USR/TEAM/PERM/NOTIF/AUDIT`), correos en `apps/api/core/mailer` y asuntos hardcodeados, landing (`apps/landing/src`) y textos de `apps/web/src` que saltan `textGet`.

## Resumen

- Claves revisadas: 651 (es y en, paridad de claves completa; sin claves faltantes). Prefijo adicional no asignado a otro alcance: `error_page` (10 claves, revisado aquí).
- Fuera del catálogo: 1 archivo de mailer (6 plantillas HTML + 6 textos de alerta de seguridad en `features/users/handlers/security-alert.go`), 3 asuntos hardcodeados, 9 componentes de landing + 2 páginas legales, 9 strings hardcodeados en web.
- Hallazgos: 8 altos, unos 45 medios y unos 25 bajos (tablas abajo; algunas filas agrupan varias keys).
- Tratamiento dominante: **tú** (≈100% en pantallas de personal). Mezcla tú/usted dentro de una pantalla: solo 1 caso (`tasks.task.invalid.due_date` dice "Use"). El único contenido que lee un paciente en mi alcance es el correo de documentos médicos (`SendMedicalDocumentEmail`), que hoy usa tú y debe pasar a usted.
- Paridad es/en: sin valores en inglés dentro de `messages_es.json` ni viceversa. Valores idénticos legítimos (marcas, placeholders): `nav.item.whatsapp`, `profile.passkeys.title`, `register.email` ("Email" en es y en, ver glosario), `pengi.copywright` (la propia key tiene typo: "copywright").

## Glosario propuesto

| Canónico | Variantes encontradas (keys) | Nota |
|---|---|---|
| correo electrónico (corto: "correo") | "Email": `register.email`, `register.email.placeholder` (`tu@email.com`), `register.check_email.title/description`, `verify_email.*` (loading, success.title), `login.email_not_verified.title`, `auth.register.*`, `auth.verify_email.success`, `auth.login.email_not_verified`, `E-AUTH-009`, `E-AUTH-011`; "Correo electrónico": `signup.email`, `profile.email` | 15 keys ya usan "correo"; unificar a correo. Mailer: "Verifica tu email", "Verificar email". |
| enlace | "Link": `reset_password.invalid_link.title/description`; "enlace" en el resto | Cambiar "Link" por "enlace". |
| inicio de sesión | "login": `verify_email.go_to_login` ("Ir al login"), `login.environments.cancel` ("Cancelar e ir al login") | Usar "inicio de sesión". |
| empresa (la cuenta/tenant) | "compañía" `E-COMP-001`; "empresa" `company.*`, `dashboard.new_company.*`; "clínica" `tenant.security.mfa_required`, `E-AUTH-026`, `E-TEN-006`, `profile.mfa_required.*`; "consultorio" `team.description`, `register.choice.new_account.description`; "sucursal o clínica" `login.environments.subtitle`; "entorno" (`login.environments.title`, `E-USR-002`) vs "ambiente" (`profile.environment_info*`, `profile.environment_name`, `environment.list.success`) | Decidir: "empresa" para la cuenta/tenant en flujos de cuenta y administración; "clínica" solo en frases sobre el personal/ámbito clínico; "consultorio" solo en marketing. "Entorno" y "ambiente" -> una sola palabra para el selector de empresa (propuesta: "empresa"; "ambiente" también choca con "ambiente SRI"). |
| historia clínica | "historias sin terminar" `dashboard.attention.drafts.*`; "Historia clínica" `audit.entity.medical_records`; "expedientes ICD-11" `register.brand.*`; landing "Expedientes Clínicos" | Término legal en Ecuador: historia clínica. Evitar "expediente". |
| CIE-11 | "ICD-11" `register.brand.feature.patients` | Sigla en español: CIE-11 (el landing ya usa CIE-10/CIE-11). |
| cita | "turno" `notification.waitlist.slot_freed*`, `offer_accepted*` (28 usos en todo el catálogo vs 1 de "cupo"); "Citas pedidas" `nav.item.appointment_requests`; "pidió" `notification.portal.booking.*` | "Cita" para el evento; "cupo" para el hueco libre. "Solicitudes de cita" / "solicitó". |
| passkey | "llave de acceso" (correos de seguridad), "llave de seguridad" (`profile.passkeys.description`, 2 usos), "passkey" (UI) | Elegir uno. Propuesta: "llave de acceso (passkey)" la primera vez, "passkey" después; no mezclar en el mismo flujo. |
| Gentoo | "Pengi" `notification.page.description` (+7 en otros alcances); `pengi.copywright` | Marca del producto = Gentoo; "Pengi/pengistudio" solo como empresa en pie de página. |
| entorno de pantalla | "token de la pantalla" `E-TEN-002`, "enlace de la TV" `tenant.display_token.*` | Usar "enlace" para el usuario. |
| mensaje de éxito | "exitosamente" (25) vs "correctamente" (12) | Unificar a "correctamente" (más corto en toasts) o quitar el adverbio ("Usuario creado"). |
| Ej. | `Ej.:` (1), `Ej.` (1), `Ej:` (2) en placeholders | Unificar a "Ej.:". |

## Hallazgos

### Severidad alta

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Alta | Correo `SendMedicalDocumentEmail` (`apps/api/core/mailer/mailer.go:182`; llamadas en `features/clinical/handlers/medical-document-handler.go:208,441`, `exam-order-handler.go:874`) | Asunto "Informe Médico" / "Certificado Médico" / "Orden de exámenes 000123"; cuerpo: título + "Adjunto encontrarás el documento en formato PDF." | Asunto: "{Clínica}: informe médico" (sin nombre del paciente en el asunto). Cuerpo: "Estimado/a paciente: {Clínica} le envía adjunto su {informe médico} en formato PDF." + pie "Si no esperaba este mensaje, ignórelo y avise a la clínica." | Lo lee el paciente: tú -> usted; Title Case; sin remitente ni clínica; sin saludo; no se sabe quién lo envía. |
| Alta | `auth.refresh.reused` / `E-AUTH-013` | "Se detectó reutilización del token de refresco; la sesión fue revocada." | "Por seguridad cerramos tu sesión. Inicia sesión de nuevo." | Jerga técnica ("token de refresco") visible al usuario; no dice qué hacer. |
| Alta | `E-AUTH-004` / `E-AUTH-005` / `E-AUTH-012` / `E-AUTH-006` | "Error generando el token." / "Token de refresco inválido." / "Token de verificación inválido o expirado." / "ID de usuario inválido." | "No pudimos iniciar tu sesión. Inténtalo de nuevo." / "Tu sesión venció. Inicia sesión de nuevo." / "El enlace de verificación no es válido o venció. Solicita uno nuevo." / "No se pudo identificar tu cuenta. Inicia sesión de nuevo." | Jerga (token, ID), no dice qué hacer. |
| Alta | `E-TEN-001` | "Inquilino (Tenant) no encontrado." | "No encontramos esta empresa. Verifica la dirección o elige otra empresa." | Jerga técnica/anglicismo visible. |
| Alta | `tasks.task.invalid.due_date` | "Formato de fecha inválido. Use YYYY-MM-DD." | "La fecha no es válida. Elige una fecha del calendario." | Única mezcla usted/tú del alcance; formato técnico visible. |
| Alta | Landing `FAQ.astro` (pregunta SRI) | "Sí. Gentoo emite facturas... que cumplen con los requisitos del SRI. Esta funcionalidad está en fase beta - la seguimos puliendo activamente." | Decidir una sola postura: si es beta, decir "Sí, la emisión de comprobantes electrónicos se encuentra en fase beta con clientes piloto" y retirar el "Sí. ... cumplen" categórico; si ya es estable, quitar "beta" (Features.astro también marca "Beta"). | Afirmación contradictoria sobre cumplimiento tributario; riesgo reputacional/legal. |
| Alta | Landing `FAQ.astro` (seguridad) | "Absolutamente. ... Cumplimos con las normativas de protección de datos aplicables en Ecuador." | "Sí. Los datos se cifran en tránsito y en reposo, cada clínica tiene su espacio aislado y tratamos la información conforme a la Ley Orgánica de Protección de Datos Personales." | "Absolutamente" suena a venta; la afirmación de cumplimiento debe ser concreta y verificable. |
| Alta | Landing `Footer.astro`, `privacy-policy.astro:7`, `terms-of-service.astro` (6 apariciones), `dashboard.help.email.description` | `pengiservicios@gmail.com` | Correo con dominio propio (p. ej. soporte@ del dominio de Gentoo) | Para un SaaS que maneja datos de salud, un Gmail en la política de privacidad y las condiciones resta credibilidad (y el responsable de datos debe ser contactable en dominio propio). |

### Severidad media

#### Cuenta, sesión, errores (catálogo)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `E-TEN-002` | "El token de la pantalla no es válido. Vuelve a vincular la pantalla." | "El enlace de la pantalla no es válido. Genera uno nuevo y ábrelo en la TV." | "token"; alinear con `tenant.display_token.error.invalid`. |
| Media | `E-USR-002` | "Entorno no encontrado." | "No encontramos esa empresa. Elige otra desde el selector." | Término inconsistente (entorno/ambiente/empresa) y sin acción. |
| Media | `E-COMP-001` | "Compañía no encontrada." | "Empresa no encontrada." (igual que `company.not_found`) | Mismo concepto con dos nombres. |
| Media | `E-AUTH-002`, `E-AUTH-004`, `E-NOTIF-002/003/004`, `E-AUDIT-002`, `tasks.*.error` (6), `kanban.tasks.fetch.error`, `company.payment.create.error`, `company.payment.confirm.error`, `company.subscription.payments.fetch.error`, `notification.error.*_failed` (3), `audit.log.error.fetch_failed` | "Error al crear el usuario.", "Error al obtener las notificaciones.", "Error al cargar las tareas"... | Patrón: "No se pudo {crear/cargar/actualizar} {X}. Inténtalo de nuevo." (ej. "No se pudieron cargar las notificaciones. Inténtalo de nuevo.") | "Error al..." redundante y sin qué hacer. Listar las keys sin cambiar significado; ver también `tasks.task.invalid.request` ("Solicitud inválida") e `invalid.id` ("ID de tarea inválido") -> "No se pudo procesar la solicitud" / "No encontramos esa tarea". |
| Media | `E-AUTH-009`, `auth.register.email_taken`, `auth.signup.company.email_not_found` | "Este email ya está registrado." / "No encontramos una cuenta con ese correo" | Mensaje neutro ("No pudimos completar el registro con ese correo. Si ya tienes cuenta, inicia sesión.") | Además de "email" (glosario), confirma si un correo existe (enumeración de cuentas). Revisar con seguridad. |
| Media | `auth.register.invalid_token`, `E-AUTH-007` | "El enlace de registro no es válido o ha expirado. Solicita uno nuevo a nuestro equipo." | Igual, pero la clave `invalid_token` (nombre) no se ve; mantener. Aquí el texto está bien; sólo unificar "ha expirado"/"venció"/"expiró" (3 variantes en `auth.*`, `reset_password.*`, `session.expired`) a "venció". | Consistencia. |
| Media | `session.expired.title` / `session.expired` | "Sesión expirada" / "Tu sesión ha expirado, por favor inicia sesión de nuevo." | "Tu sesión venció" / "Por seguridad cerramos tu sesión. Inicia sesión de nuevo para continuar." | Registro consistente con `auth.login.two_factor_invalid_token`; "por favor" redundante. Además `apps/web/src/api/index.ts:24` tiene fallback hardcodeado "Sesión expirada". |
| Media | `auth.change_password.success` vs `profile.security.description` | "Contraseña actualizada. Inicia sesión de nuevo." | Mantener; solo aclarar "Por seguridad, inicia sesión de nuevo." | El usuario no sabe por qué lo sacaron. |
| Media | `verify_email.go_to_login`, `login.environments.cancel` | "Ir al login", "Cancelar e ir al login" | "Ir a iniciar sesión", "Cancelar y volver al inicio de sesión" | Anglicismo (glosario). |
| Media | `reset_password.invalid_link.title/description` | "Link inválido o expirado" / "Este link..." | "Enlace inválido o vencido" / "Este enlace..." | "Link" vs "enlace". |
| Media | `register.*` email keys | "Email", "tu@email.com", "Revisa tu email", "Verificando tu email..." | "Correo electrónico", "tu@correo.com", "Revisa tu correo", "Verificando tu correo..." | Glosario. Keys: `register.email`, `register.email.placeholder`, `register.check_email.title/description`, `verify_email.loading`, `verify_email.success.title/description`, `login.email_not_verified.title/description`, `auth.register.success`, `auth.verify_email.success`, `auth.login.email_not_verified`, `auth.register.email_taken`. |
| Media | `profile.environment_info`, `profile.environment_info.description`, `profile.environment_name`, `login.environments.title`, `environment.list.success` | "Información del Ambiente", "Selecciona tu entorno" | "Datos de la empresa", "Selecciona tu empresa" | Glosario (entorno/ambiente/empresa). |
| Media | `dashboard.subscription.days_left` | "días restantes" | Usar plural con `{count}` (`.one/.other`) o "Vence en {count} días" | Texto suelto sin cifra no pluraliza ("1 días restantes"); además `dashboard.attention.plan.*` ya cubre. |
| Media | `dashboard.tasks.due.overdue` | "Venció hace {count} d" | "Venció hace {count} días" (`.one/.other`) | Abreviatura "d" ilegible. |
| Media | `team.members.count` | "miembros" | Eliminar o reutilizar `team.members.total.*` | Duplicado sin plural. |
| Media | `dashboard.attention.none`, `dashboard.attention.drafts.*` | "historias sin terminar" | "historias clínicas sin terminar" / "{count} historia clínica sin terminar" | Glosario. |
| Media | `notification.waitlist.slot_freed*` (6), `offer_accepted*` (2) | "Se liberó un turno..." | "Se liberó una cita..." / "Se liberó un cupo..." | "turno" vs "cita" (glosario). |
| Media | `notification.portal.booking.request/booked/new_patient_request` | "{patient_name} pidió desde el portal una cita..." | "...solicitó desde el portal una cita..." | Registro; "pedir" coloquial (63 usos en el catálogo, revisar los de otros alcances). |
| Media | `nav.item.appointment_requests`, `appointment_requests.title` | "Citas pedidas" / "Citas pedidas en el portal" | "Solicitudes de cita" / "Solicitudes de cita del portal" | Registro y gramática. |
| Media | `notification.page.description` | "Avisos del sistema y anuncios del equipo de Pengi." | "...del equipo de Gentoo." | Marca. |
| Media | `profile.passkeys.*` vs correos de seguridad | "passkey" (UI) / "llave de acceso (passkey)" (correo) / "llave de seguridad" | Unificar (glosario) | Mismo concepto con 3 nombres. |
| Media | `auth.account_locked` | Mensaje de 3 frases (~190 caracteres) | "Tu cuenta está bloqueada por intentos fallidos. Espera unos minutos y vuelve a intentarlo, o contacta al administrador de tu clínica." | Largo para un toast/alerta de login. |
| Media | `tenant.security.require_mfa.own_mfa_missing`, `E-TEN-006` | Dos textos casi iguales | Una sola frase en ambos | Duplicado, redacción distinta. |

#### Correos (mailer)

| Sev | Key / archivo | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `mailer.go` `SendEmailVerification` | Asunto "Verifica tu email - Gentoo"; "Haz clic en el siguiente enlace para verificar tu email"; botón "Verificar email" | "Confirma tu correo electrónico - Gentoo"; "Haz clic..." -> "Pulsa el botón para confirmar tu correo y activar tu cuenta"; botón "Confirmar correo" | Glosario; texto redundante (enlace + botón). |
| Media | `mailer.go` `SendPasswordReset` | "Recibimos una solicitud para restablecer la contraseña del usuario X"; "Elegir nueva contraseña" | Está bien en tono; solo unificar con la UI ("Cambiar contraseña" en `reset_password.*` vs "Restablece/Elegir nueva" en correo) | Misma acción con tres nombres (restablecer, recuperar `forgot_password.title`, cambiar). Propuesta canónica: "restablecer contraseña". |
| Media | `security-alert.go` `securityAlertText` | "Tu contraseña fue cambiada" / "Activaste..." / "Desactivaste..." / "Se generaron..." / "Se agregó una llave de acceso" | Redactar todos en el mismo sujeto: "Cambiaron tu contraseña", "Se activó la verificación en dos pasos", "Se desactivó...", "Se generaron nuevos códigos de recuperación", "Se agregó una passkey"; y el cuerpo: "Si no fuiste tú, cambia tu contraseña..." (ya existe) | Mezcla de 2.ª persona ("Activaste") y pasiva; "llave de acceso (passkey)". El asunto es `Title + " - Gentoo"`. |
| Media | `mailer.go` `SecurityAlert` | "Dirección IP: desconocida" | "Dirección IP: no disponible" | "Desconocida" suena alarmante. |
| Media | `mailer.go` todas las plantillas | Cuerpos en español fijo, sin `lang`, sin pie con remitente | Si algún día hay en/es, pasar por catálogo (las de portal y facturación ya lo hacen) | Inconsistencia: portal/billing usan catálogo, cuenta/seguridad/documentos no. |

### Severidad baja

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Baja | Title Case en es: `dashboard.title` ("Panel de Control"), `dashboard.stat.critical_patients`, `dashboard.subscription.title`, `dashboard.upcoming.title`, `dashboard.chart.weekly_title`, `profile.title`, `profile.user_info*`, `profile.environment_info*`, `tasks.column.todo/in_progress` ("Por Hacer"/"En Progreso"), `tasks.task.create.title`, `tasks.task.edit.title`, `tasks.task.title`, `tasks.task.due_date`, `kanban.settings.title` | "Panel de Control", "Mi Perfil", "Nueva Tarea"... | "Panel de control", "Mi perfil", "Nueva tarea"... | Estilo oración en español. |
| Baja | `tasks.task.created_at`, `tasks.task.updated_at` | "Creado" / "Actualizado" | "Creada" / "Actualizada" (concordancia con "tarea") | Género. |
| Baja | `tasks.column.done` / `tasks.board.summary` | "Finalizado" / "{done} de {total} finalizadas" | "Hecha"/"Terminada" y plural consistente | `dashboard.tasks.complete` dice "Marcar como hecha"; tres verbos para lo mismo (finalizar, terminar, hacer). |
| Baja | `kanban.settings.archive_delay.label` | "Archivar tareas completadas después de:" | "Archivar tareas completadas después de" (sin dos puntos; las demás etiquetas no los llevan) | Puntuación. |
| Baja | `team.search.empty`, `team.search.clear` | «{query}» con comillas angulares | Comillas "{query}" como `profile.passkeys.delete.description` | Estilo. |
| Baja | `team.invite_dialog.copied` | "¡Enlace copiado al portapapeles!" | "Enlace copiado." | Exclamación; toast corto. |
| Baja | `profile.passkeys.name_placeholder` / `register.company_name.placeholder` / `register.username.placeholder` / `dashboard.new_company.dialog.placeholder` | "Ej.:", "Ej:", "Ej." | "Ej.:" en todos | Puntuación. |
| Baja | `register.brand.title` / `auth.tagline` | "Tu consultorio, completamente digital" / "Tu consultorio, en orden." | Mantener; "consultorio" es marketing (ver glosario) | Solo consistencia con "empresa". |
| Baja | `register.go_to_login`, `register.brand.trial` | "14 días gratis · Sin tarjeta de crédito" | Revisar que coincida con política real de prueba; ok en tono | Claim comercial a validar. |
| Baja | `pengi.copywright` | key con typo; valor "pengistudio" | Renombrar a `pengi.copyright` y valor "Pengi Studio" (marca en mayúscula) | Ortografía. |
| Baja | `dashboard.customers`, `dashboard.products`, `dashboard.users`, `dashboard.billing.customers` | "Clientes", "Productos" | Revisar si siguen en uso; en clínica son "Pacientes" | Posibles claves heredadas. |
| Baja | `dashboard.help.report.description` | "Algo no funciona como esperabas" | "Cuéntanos qué no funciona" | Más directo. |

## Landing (`apps/landing/src`)

| Sev | Archivo | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `layouts/main.astro` título | "Gentoo - Software Médico Inteligente" | "Gentoo - Software médico para clínicas y consultorios en Ecuador" | "Inteligente" es un adjetivo vacío; título SEO con la palabra clave real y estilo oración. |
| Media | `Hero.astro`, `Features.astro` títulos | "Software Médico para Ecuador", "Gestión de Pacientes", "Agenda de Citas", "Expedientes Clínicos", "Recetas, Certificados e Informes", "Órdenes de Exámenes", "Reservas en Línea y Portal del Paciente", "Asistente con IA", "Multi-Consultorio y Roles" | Estilo oración ("Gestión de pacientes", "Historia clínica", "Multiconsultorio y roles") | Title Case; "Expedientes" vs "historia clínica" (glosario). |
| Media | `FAQ.astro` cancelación | "...No hay letra pequeña." | Quitar la frase; ya se dice "sin penalizaciones" | Coloquial. |
| Media | `FAQ.astro`, `CTA.astro`, `ContactForm.astro` | "Te respondemos en menos de 24 horas" (x4) y "te responde en menos de 24 horas" (soporte) | Un solo compromiso: "Respondemos en un día hábil" | Plazo repetido; "24 horas" corridas es difícil de cumplir en fines de semana. |
| Media | `ContactForm.astro` mensajes JS | "¡Mensaje enviado! Te respondemos en menos de 24 horas." / "Error de conexión. Verifica tu internet e intenta de nuevo." | "Mensaje enviado. Te responderemos en un día hábil." / "No pudimos enviar el mensaje. Revisa tu conexión e inténtalo de nuevo." | Exclamación, "tu internet"; los textos duplican `contact.send.success` / `contact.rate_limit` del catálogo (se desincronizan). |
| Media | `WhatsAppButton.astro` tooltip | "Chatea con nosotros" | "Escríbenos por WhatsApp" | Anglicismo ("chatear"). |
| Media | `terms-of-service.astro`, `privacy-policy.astro` | Documentos legales en "tú" ("Eres responsable...", "Puedes cancelar...", "tus datos") con sujeto "Gentoo" en tercera persona | Pasar a "usted" ("Usted es responsable...") o dejar tú pero consistente; recomendado usted en contratos | Tono legal; hoy mezcla tú con voz institucional. Es una decisión de marca: si el producto es tú en todo, el landing puede ser tú, pero el documento contractual conviene usted. |
| Media | `terms-of-service.astro:238` | "Mi Suscripción" | "Suscripción" (nombre real de la sección: `subscription.nav.title`) o "Mi suscripción" | Nombre exacto de la pantalla; capitalización. |
| Media | `terms-of-service.astro` y `privacy-policy.astro` encabezados | "Planes y Precios", "Pagos y Facturación", "Descripción del Servicio", "Condiciones de Servicio" vs "Cuentas de usuario", "Uso aceptable" | Estilo oración en todos | Capitalización inconsistente. |
| Baja | `Hero.astro` | Badge "Software Médico para Ecuador" y "Demo personalizada para tu consulta" | "Software médico para Ecuador" | Title Case. |
| Baja | `Features.astro` | "✦ Principal" | "Destacado" o quitar el símbolo | Símbolo decorativo en texto; "Principal" ambiguo. |
| Baja | `Footer.astro` | "Software médico para consultorios y clínicas. Simple, seguro y eficiente." | "Software médico para consultorios y clínicas en Ecuador." | Adjetivos genéricos. |
| Baja | `FAQ.astro` | "...desde tu computadora, tablet o smartphone" | "desde su computador, tableta o celular" (Ecuador: "computadora" es válido; "smartphone" anglicismo) | Anglicismo. |
| Baja | Páginas legales: contenido | `terms-of-service.astro` no menciona IA ni portal del paciente (privacy sí menciona portal) | Revisar si debe actualizarse la fecha y secciones (`lastUpdated` 27-oct-2026 vs 7-oct-2026 en privacidad) | Consistencia de contenido (no es copy; revisar con quien redacta lo legal). |

## Textos hardcodeados en `apps/web/src` (saltan `textGet`)

| Sev | Archivo:línea | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `sections/forms/clinical/patient-create-form.tsx:46-47`, `patient-update-form.tsx:51-52` | `z.string().min(1, "No debe estar vacío")` (nombre y apellido) | Key i18n (p. ej. `form.validation.required`) | String visible sin i18n; en inglés se verá en español. |
| Media | `sections/forms/clinical/medical-record-create-form.tsx:146`, `medical-record-update-form.tsx:46` | `.max(100, "Máximo 100 caracteres")` | Key con `{max}` | Sin i18n. |
| Baja | `medical-record-create-form.tsx:1365` | `placeholder="7 días"` | Key i18n | Sin i18n. |
| Baja | `sections/forms/billing/sri-info-form.tsx:80` | `placeholder="Mi Tienda"` | Key i18n y nombre de ejemplo de clínica ("Clínica San Marcos"), no de tienda | Sin i18n; "tienda" no encaja con un consultorio. |
| Baja | `api/index.ts:24` | `messages["session.expired"] ?? "Sesión expirada"` | Quitar el fallback (la convención dice que las claves existen) | Fallback hardcodeado. |
| Baja | `pages/error/error-page.tsx:103` | "Detalle técnico (solo dev)" | Solo en modo dev; aceptable, mover a key si se mantiene | Menor: solo desarrollo. |
| Baja | `sections/settings/logo-upload-form.tsx:47`, `template/dashboard-template.tsx:273` | `alt="Logo"`, `alt="User"` | Key i18n para `alt` (accesibilidad) | `alt` en inglés/español mezclado. |
| Info | `lib/constants.ts:47,70-77`, `lib/ice_data.tsx` | Descripciones de formas de pago e ICE del SRI en español | No cambiar (catálogos SRI), pero ICE tiene "ICE Import. Bebidas...", "Exct.", "DE 30.000 USD" en mayúsculas inconsistentes | Datos de referencia con ortografía/mayúsculas descuidadas; sólo si se muestran al usuario. |

No se encontraron toasts con strings literales (solo `successToast("settings.integrations.google.connected")`, que es una key).

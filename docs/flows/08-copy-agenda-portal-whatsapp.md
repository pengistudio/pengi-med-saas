# Revisión de copy 08: agenda, portal, WhatsApp, lista de espera, configuración

> **Regla vigente:** Todo el texto en español usa usted (personal y pacientes), sin asumir género. Las plantillas registradas en Meta no se modifican. Las menciones a "tú" en este informe describen el estado previo a esa decisión.

Alcance: 1275 claves de `messages_es.json` (prefijos settings, whatsapp, portal, waitlist, appointment_requests, waiting_room, display, agenda, appointments, doctors, integrations; códigos E-WA, E-WL, E-PORTAL, E-AG, E-DR, E-INT, E-MES), más los textos fuera del catálogo: plantillas de WhatsApp (`apps/api/features/whatsapp/services/templates.go`), prompt del bot (`apps/api/features/ai/services/bot.go`) y el código de `apps/portal/src`.
Solo lectura; no se editó nada.

## Resumen

- Claves revisadas: 1275 (es), paridad es/en verificada: 0 claves faltantes en en, 0 valores en inglés dentro de es, 0 valores iguales a la key.
- Hallazgos: 10 filas de severidad alta, 21 media, 16 baja (filas agrupadas por patrón).
- Tratamiento dominante: **tú** (voseo no aparece). En todo el alcance solo hay "usted" en `appointments.form.select_patient` ("Seleccione"). Lo que lee el paciente (portal completo, `whatsapp.patient.*`, correos del portal, las 9 plantillas de WhatsApp, el prompt del bot) está **100 % en tú**. Con la regla "paciente = usted" son unas 190 claves + 9 plantillas por convertir.
- `apps/portal/src` no tiene español hardcodeado fuera de `textGet` (solo comentarios).
- Las plantillas de WhatsApp ya aprobadas por Meta no se pueden editar en su cuerpo: cambiar a usted implica crear plantillas nuevas (nombre/versión nueva) y reenviarlas a revisión. Tenerlo en cuenta antes de decidir.

## Glosario propuesto

| Canónico | Variantes encontradas | Notas |
|---|---|---|
| cita | turno (19 claves: `waitlist.*`, `whatsapp.patient.slot_offer.booking_link`, `whatsapp.template.name.pengi_turno_disponible`, `settings.whatsapp.log.kind.slot_offer`, E-WL-005/006/007), horario | Usar "cita" para lo agendado. "Horario" para la franja libre (slot). "Turno" solo si se decide como término de lista de espera; hoy mezcla ("Turno liberado", "Turno ofrecido") con "adelantar su cita". Recomendado: "horario liberado" / "horario disponible". |
| solicitud de cita | pedido (28 claves: `portal.booking.*`, `appointment_requests.*`, `portal.new_patient.error.*`), solicitud (17), "pedir cita" | Mezcla dentro del mismo flujo: E-PORTAL-011 "solicitudes", `portal.error.request_already_pending` "pedido", `portal.error.too_many_requests` "solicitud". Canónica: "solicitud" (sustantivo) y "solicitar cita" (verbo). "Pedido" suena a compra. |
| médico | doctor (solo `waitlist`/código; copy usa "médico"), Dr./Dra. en ejemplos | Consistente: mantener "médico". |
| historia clínica | historias, ficha, ficha médica, perfil médico (`doctors.member.*`, `doctors.my_profile.*`) | "Ficha médica" para el médico y "ficha" para el paciente (`portal.new_patient`: "Personas sin ficha") se confunden con "historia clínica". Canónica: "perfil de médico" (para el médico) y "historia clínica"/"paciente registrado" (para el paciente). |
| correo electrónico | correo, email (solo en códigos), "spam" | Elegir "correo electrónico" en etiquetas y "correo" en texto corrido. Cambiar "spam" por "correo no deseado". |
| asistente automático | Asistente IA, asistente de WhatsApp, asistente automático | Al paciente: "asistente automático". Al personal: "asistente de IA". Hoy `whatsapp.inbox.bot_label`/`settings.whatsapp.log.kind.bot` dicen "Asistente IA" y el mensaje al paciente "asistente automático": válido, pero fijarlo. |
| clic | "Haz clic" (1) | Correcto, sin cambios; no hay "click". |
| Estado de cita, género | "Cancelada" (`appointments.status.cancelled`) vs "Cancelado por el paciente" (`appointment_requests.status.cancelled`) | Correcto por concordancia (cita vs solicitud), solo asegurar que "solicitud" sea el sustantivo y diga "Cancelada". |
| consultorio / clínica | "tu consultorio" (`settings.document_templates.description`), "la clínica" | Fijar "clínica". |

## Hallazgos

### A. Trato al paciente: tú → usted (alta; patrón masivo)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Alta | Plantilla `pengi_cita_recordatorio` (templates.go:56) | "Hola {{1}}, te recordamos tu cita ... Por favor confirma tu asistencia o cancela si no podrás asistir." | "Hola {{1}}, le recordamos su cita en {{2}} el {{3}} a las {{4}}. Por favor confirme su asistencia o cancele si no podrá asistir." | Paciente = usted. Mensaje más leído por pacientes. Botones "Confirmar"/"Cancelar" están bien. |
| Alta | Plantillas `continuar_conversacion`, `resultados_listos`, `reprogramar_cita`, `control_seguimiento`, `cita_confirmada`, `cita_no_confirmada`, `cita_no_asistio`, `turno_disponible` (templates.go:72,83,94,106,126,141,157,173) | todas con "tu/te/puedes/responde/toca/estás" | Pasar a "su/le/puede/responda/toque/está" | Mismo motivo. Además `cita_no_asistio` y `turno_disponible` dicen "toca «Reagendar»/«Lo quiero»": usar "toque". |
| Alta | Plantilla de autenticación `portal_code` (templates.go:192) | "{{1}} es tu código de verificación. Por tu seguridad, no lo compartas." | "{{1}} es su código de verificación. Por su seguridad, no lo comparta." | Paciente = usted. |
| Alta | Fallbacks en templates.go:504, 512 | "la clínica", "tu médico" | "la clínica", "su médico" | Paciente = usted. |
| Alta | Prompt del bot, regla 7 (`ai/services/bot.go:232`) | "Responde en español, tuteando, amable y breve" | "Responde en español, tratando de usted, con amabilidad y brevedad" | El modelo genera respuestas libres al paciente en tú. Es el origen de todo el copy libre del bot. |
| Alta | `whatsapp.patient.opt_in.request` / `.confirmed` | "Para recibir recordatorios de tus citas por WhatsApp responde SÍ." / "Listo, te enviaremos recordatorios." | "Para recibir recordatorios de sus citas por WhatsApp, responda SÍ." / "Perfecto, le enviaremos recordatorios." | Paciente = usted. "Listo" es coloquial. |
| Alta | `whatsapp.patient.bot.disclosure`, `.handoff`, `.emergency`, `.non_text`, `.handoff_symptoms`, `.booking_link`; `whatsapp.patient.no_show.booking_link`; `whatsapp.patient.slot_offer.booking_link` | "Si quieres hablar con una persona, responde «persona»"; "pasé tu mensaje"; "Puedes agendar tu cita aquí"; "Puedes reservar el turno"; "¡Gracias!" | "Si desea hablar con una persona, responda «persona»"; "pasé su mensaje"; "Puede agendar su cita aquí: {url}"; "Puede reservar el horario aquí"; "Gracias." | Paciente = usted. Quitar exclamación y "turno" (ver B). En `.emergency` "Ya avisé a recepción" mejora a "Ya notifiqué a recepción". |
| Alta | Todo el portal paciente: `portal.*` (≈190 claves) incl. `portal.email.*`, `portal.signin.*`, `portal.booking.*`, `portal.new_patient.*`, `portal.waitlist.*`, `portal.appointments.*`, `portal.home.*`, `portal.landing.*`, `portal.documents.hint`, `portal.results.hint`, `portal.invoices.hint`, y errores `E-PORTAL-003, 008, 010-018` + `portal.error.*` | Ej.: "Tu sesión expiró. Vuelve a ingresar.", "Entra a tu portal de paciente", "Si tu cédula está registrada, te enviamos un código", "¿Con quién quieres tu cita?" | "Su sesión expiró. Vuelva a ingresar.", "Ingrese a su portal de paciente", "Si su cédula está registrada, le enviamos un código", "¿Con quién desea su cita?" | Paciente = usted. Reglas: tu→su, te→le, quieres→desea, imperativos tú→usted (Elige→Elija, Escribe→Escriba, Pide→Solicite, Revisa→Revise, Llama→Llame, Espera→Espere, Intenta→Intente, Prueba→Pruebe, Usa→Use, Pega→Pegue). Excepciones: botones/etiquetas neutros (Cédula, Continuar) se mantienen. |
| Alta | `portal.email.code.ignore`, `portal.email.booking.*`, `portal.email.new_patient_code.*` (correos al paciente) | "Si no lo solicitaste, puedes ignorar este mensaje."; "Hola {patient}, tu cita ... Puedes elegir otro horario" | "Si usted no lo solicitó, puede ignorar este mensaje."; "Hola {patient}, su cita ...; puede elegir otro horario" | Paciente = usted. |
| Alta | `portal.error.internal`, `E-PORTAL-006` | "Algo salió mal. Intenta más tarde." | "No pudimos completar la operación. Intente nuevamente en unos minutos." | "Algo salió mal" sin más es la fórmula que el brief pide evitar, y no dice qué hacer con precisión. |

### B. Terminología y consistencia (media)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `portal.booking.*` y `appointment_requests.*` (28 claves con "pedido"): `portal.booking.done.pending.title` "Pedido enviado", `portal.booking.cancel_request` "Cancelar pedido", `portal.booking.closed_title` "Pedidos no confirmados", `portal.booking.status.*`, `portal.booking.expires`, `portal.error.request_already_pending`, `portal.error.too_many_new_patient_requests`, `portal.new_patient.request.create.success`, `appointment_requests.description`, `.empty.pending`, `.reject.title`, `.reject.success`, `E-PORTAL-017`, `E-PORTAL-018` | "Pedido enviado", "Cancelar pedido", "Pedido rechazado" | "Solicitud enviada", "Cancelar solicitud", "Solicitud rechazada" | "Pedido" y "solicitud" conviven en el mismo flujo (la misma pantalla de portal usa ambos). `portal.booking.new` "Pedir cita" → "Solicitar cita"; `portal.booking.submit` "Pedir esta cita" → "Solicitar esta cita". |
| Media | `appointment_requests.title` "Citas pedidas en el portal" | | "Solicitudes de cita del portal" | Calco ("citas pedidas") y mismo problema anterior. |
| Media | "Turno": `waitlist.slot.title` "Turno liberado: {when}", `waitlist.status.offered` "Turno ofrecido", `waitlist.offer.whatsapp.success`, `waitlist.offer.phone.success`, `waitlist.error.already_offered`, `waitlist.error.slot_mismatch`, `waitlist.error.whatsapp_unavailable` (E-WL-005/006/007 equivalentes), `waitlist.description`, `portal.waitlist.*` ("Avísame si se libera un turno"), `whatsapp.template.name.pengi_turno_disponible`, `settings.whatsapp.log.kind.slot_offer` | "Turno liberado", "Avísame si se libera un turno" | "Horario liberado", "Avíseme si se libera un horario" (portal, usted) | El resto del producto dice "cita" y "horario"; "turno" aparece solo aquí y no se define. Decidir uno. |
| Media | `whatsapp.patient.slot_offer.booking_link` vs la plantilla `turno_disponible` | "reservar el turno" vs plantilla "se liberó un turno ... toca «Lo quiero»" | Unificar con "horario" | Mismo flujo, dos palabras. |
| Media | `doctors.member.*` ("Ficha médica", "Crear ficha", "Ficha sin cuenta"), `doctors.my_profile.*` ("Mi perfil médico"), `doctors.onboarding.*`, `doctors.link.*` | Tres nombres para el mismo registro (ficha médica / perfil médico / médico registrado) | "Perfil de médico" en todos | Terminología única para el registro del médico; "ficha" se usa también para el paciente (`portal.new_patient`, `appointment_requests.new_patient.*`, `settings.whatsapp.reminders.opt_in_hint`). |
| Media | `appointments.form.select_patient` | "Seleccione un paciente" | "Selecciona un paciente" | Único "usted" en pantallas del personal (el resto del alcance usa tú, p.ej. `doctors.select.placeholder` "Selecciona el médico"). |
| Media | `appointments.overlap.error`, `portal.booking.error.slot_taken`, `portal.new_patient.error.slot_taken` | "Por favor elige otro horario." / "Elige otro, por favor." | Staff: "Ya existe una cita en ese horario. Elige otro." Paciente: "Ese horario se acaba de ocupar. Elija otro." | "Por favor" aparece en 3 claves y en ninguna más; relleno innecesario y el orden es distinto entre ellas. Unificar sin "por favor". |
| Media | `appointments.*.success` (5 claves: get, create, update, status.update, delete) | "Cita creada exitosamente" | "Cita creada." | "Exitosamente" es redundante; el resto del catálogo usa "creada."/"guardado." y los dos estilos conviven. Además estas llevan sin punto final; en `doctors.*.success` hay "correctamente." con punto. Unificar. |
| Media | `doctors.list.success`, `.get.success`, `.create.success`, `.update.success`, `.specialties.success`, `.status.success`, `.me.fetch.success` | "... correctamente." | "Médico creado." (sin adverbio) | Mismo patrón que arriba. |
| Media | `portal.new_patient.not_accepted.title` | "Por ahora no se piden primeras citas en línea" | "Por ahora no se reciben solicitudes de primera cita en línea" | "Se piden" es poco profesional. |
| Media | Puntuación de ejemplos: `doctors.form.full_name.placeholder` "Ej. Dra. Ana Pérez" vs `agenda.types.field.name_placeholder` "Ej.: Primera consulta", `waitlist.form.notes.placeholder` "Ej.: solo por la mañana", `appointment_requests.reject.reason.placeholder` | "Ej." vs "Ej.:" | Elegir "Ej.: " en todos | Inconsistencia. |
| Media | `settings.whatsapp.log.reply.cancel`/`whatsapp.inbox.reply.cancel` "Canceló" y `settings.whatsapp.log.status.failed` "Falló" | | "Canceló la cita" opcional; "Falló" → "Fallido" | Estado de la tabla en participio como el resto ("Enviado", "Entregado"). |
| Media | `portal.new_patient.code_sent.email` | "Revisa también la carpeta de spam." | "Revise también la carpeta de correo no deseado." | Anglicismo; y usted. |
| Media | `portal.new_patient.whatsapp_opt_in` | "Quiero recibir recordatorios de mis citas por WhatsApp" | "Acepto recibir recordatorios de mis citas por WhatsApp" | Es el consentimiento (opt-in) legal; debe decir "Acepto". |

### C. Errores mal redactados o con jerga (media/baja)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `portal.error.not_found` / `E-PORTAL-004` | "No encontrado." | "No encontramos lo que busca." | No dice qué pasó ni qué hacer; seco. |
| Media | `portal.error.invalid_request` / `E-PORTAL-005` | "Solicitud inválida." | "No pudimos procesar su solicitud. Revise los datos e intente de nuevo." | Culpa implícita, sin acción. |
| Media | `whatsapp.error.webhook_signature`, `E-WA-012`, `whatsapp.error.webhook_verify`, `E-WA-014` | "Firma del webhook inválida." / "Firma inválida." / "Verificación fallida." | Es respuesta a Meta, no al usuario; aun así, "Firma de webhook no válida." con una sola forma (hay dos textos distintos para la misma key/código) | Jerga técnica y texto distinto entre código y clave. Baja prioridad (no se muestra). |
| Media | `whatsapp.message.error.token_unusable`, `whatsapp.message.error.190`, `whatsapp.error.invalid_credentials`, `settings.whatsapp.form.access_token*`, `settings.whatsapp.hint.*` | "No se pudo usar el token guardado..." "Revisa el token y los IDs" | "No se pudo usar la credencial guardada. Vuelva a conectar WhatsApp." | "Token" visible al usuario final. En la pantalla de conexión manual (administrador técnico) el término es aceptable; en errores del registro de mensajes no. |
| Media | `E-WA-008` | "Las horas de recordatorio deben estar entre 1 y 168, máximo 3." | usar el texto de `whatsapp.error.invalid_offsets` ("Elige entre 1 y 3 horarios de recordatorio, de 1 a 168 horas antes.") | Mismo error, dos textos; el del código es ambiguo ("máximo 3" de qué). |
| Media | `whatsapp.message.error.131049` | "Meta no entregó el mensaje para cuidar la experiencia del usuario." | "Meta no entregó el mensaje porque el paciente ya recibió otros mensajes de empresas. Intente más tarde." | Poco claro y sin acción. |
| Baja | `E-INT-001`, `E-WA-011`, `whatsapp.error.internal`, `E-WL-008`, `waitlist.error.internal` | "Error interno del servidor." / "Ocurrió un error con WhatsApp." | "No pudimos completar la operación. Intenta de nuevo en unos minutos." | "Error interno" sin acción. |
| Baja | `agenda.error.invalid_time` / `E-AG-002` | "formato HH:MM en pasos de 5 minutos" | "Revisa las horas: deben ir de 5 en 5 minutos y la final debe ser posterior a la inicial." (ya existe en `agenda.schedule.error.invalid_time`) | Jerga de formato. |
| Baja | `E-MES-001` | "Mensajes no encontrados." | "No se encontró el catálogo de mensajes." | Ambiguo (mensajes de qué). |
| Baja | `integrations.google.error.not_configured`, `whatsapp.error.encryption_unavailable`, `whatsapp.bot.error.provider` | "Contacta al soporte" / "Contacta a soporte" | Unificar: "Contacta a soporte." | Dos variantes (al soporte / a soporte). |

### D. Ortografía, mayúsculas, anglicismos (baja)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Baja | `appointments.title`, `appointments.new`, `appointments.edit`, `waiting_room.title` | "Agenda de Citas", "Nueva Cita", "Editar Cita", "Sala de Espera" | "Agenda de citas", "Nueva cita", "Editar cita", "Sala de espera" | Title Case; el catálogo usa estilo oración. |
| Baja | `appointments.colors.banana` | "Banana" | "Banano" (o "Plátano") | Es la única etiqueta de color que coincide con el inglés; las demás están traducidas. |
| Baja | `settings.integrations.google.tutorial.step1` | `Haz clic en "Conectar Google Calendar" — serás redirigido a Google` | `Haz clic en «Conectar Google Calendar». Te llevaremos a Google para autorizar el acceso.` | Comillas rectas y raya larga; el resto del catálogo usa «». |
| Baja | `waiting_room.vital_signs.description` | "Triaje de {name}. El médico los verá..." | "Triaje de {name}. El médico verá estos datos al abrir la consulta." | "los" sin antecedente (signos). |
| Baja | `doctors.notice.register.cta` | "Ir a Médicos" | "Ir a médicos" | Mayúscula innecesaria. |
| Baja | `agenda.blocks.field.reason_placeholder` | "Ej.: Congreso, vacaciones" | "Ej.: congreso, vacaciones" | Mayúscula inicial inconsistente dentro de la misma frase. |

### E. Registro y claridad (media/baja)

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `whatsapp.patient.bot.emergency` | "Ya avisé a recepción; para hablar con una persona, responde «persona»." | Usted + una oración menos: "Ya notifiqué a recepción. Si desea hablar con una persona, responda «persona»." | Mensaje de emergencia largo y con puntuación encadenada. |
| Baja | `whatsapp.patient.opt_in.confirmed` | "Listo, te enviaremos recordatorios." | "Perfecto, le enviaremos recordatorios." | "Listo" informal. |
| Baja | `settings.whatsapp.bot.faq.empty` | "Agrega las que más te hacen (precios, formas de pago, parqueadero, seguros...)" | "...las que más le hacen..." no, personal: "Agrega las preguntas más frecuentes (precios, formas de pago, parqueadero, seguros)." | "las que más te hacen" es coloquial; puntos suspensivos. |
| Baja | `settings.whatsapp.bot.test.hint` | "Escribe un mensaje como si fueras un paciente y mira qué respondería." | "Escribe un mensaje como lo haría un paciente y revisa la respuesta." | Más neutro. |
| Baja | `whatsapp.bot.reason.*` (22 claves) | "Se acabó el uso de IA del mes.", "Una persona respondió hace poco." | "Se agotó el cupo de IA del mes." | Coloquial en motivos que ve el personal. Resto aceptable. |
| Baja | `waitlist.offer.accepted` | "Lo quiere" | "Aceptó" | La etiqueta repite el botón "Lo quiero" de la plantilla; en la tabla del personal conviene el estado. |
| Baja | `doctors.form.professional_registry.placeholder` | "Registro Senescyt / MSP" | "Número de registro Senescyt o MSP" | Mayúsculas y barra. |

## Notas para el orquestador (no son hallazgos de copy)

- Origen real del copy libre al paciente: el prompt del bot (`bot.go:232`) fija "tuteando"; hay que cambiarlo junto a las claves.
- Las plantillas de `templates.go` no pasan por el catálogo i18n ni por el test de paridad, por eso no están cubiertas por ninguna verificación automática. Cambiarlas exige reenvío a Meta (ver Resumen).
- `portal` + `E-PORTAL-*` son los que más trabajo mecánico requieren; conviene un solo PR con la regla tú→usted para evitar mezclas intermedias dentro de una pantalla.

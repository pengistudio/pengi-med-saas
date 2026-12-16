# Revisión de copy 08: clínico y comunes

> **Regla vigente:** Todo el texto en español usa usted (personal y pacientes), sin asumir género. Las plantillas registradas en Meta no se modifican. Las menciones a "tú" en este informe describen el estado previo a esa decisión.

Alcance: prefijos `clinical`, `form`, `view`, `medical_document`, `signature`, `document_templates`, `ai`, `table`, `dialog`, `common`, `error`, `pagination`, `offline`, `shell`, `pwa`, `i18n`, más códigos `E-CLIN-*`, `E-SIGN-*`, `E-DOCTPL-*`, `E-AI-*`, y las plantillas PDF clínicas (`apps/api/features/clinical/templates/*.html`: receta, informe, certificado, orden de exámenes).

## Resumen

- Claves revisadas: 1015 (489 `clinical`, 160 `form`, 54 `dialog`, 52 `ai`, 40 `signature`, 37 `table`, 37 `view`, 27 `document_templates`, ~100 códigos de error y resto de prefijos menores) + 4 plantillas HTML.
- Hallazgos: 38 (alta 11, media 17, baja 10). Por tipo: registro/terminología 9, tú/usted 6, errores 9, ortografía/mayúsculas 8, spanglish 2, paridad 2, PDF 2.
- Tratamiento dominante: **tú** en pantallas de personal (ej. "Revisa", "Tu plan", "Elige"). Usted aparece solo en 5 claves, todas mezcladas con tú en el mismo flujo.
- No hay emojis, "ups", "chévere" ni exclamaciones. El catálogo de esta zona es mayormente profesional; los problemas son de consistencia, mayúsculas y errores técnicos visibles.
- Los textos que lee el paciente en esta zona: PDFs (receta, informe, certificado, orden) y el mensaje de WhatsApp de receta/orden (`clinical.prescription.whatsapp_message.*`, `clinical.exam_orders.whatsapp.*`). Esos usan formato neutro tipo etiqueta, sin tú ni usted: correcto, solo se marcan detalles de formato.

## Glosario propuesto

| Canónico | Variantes encontradas | Keys / nota |
|---|---|---|
| **consulta** (el acto y su registro) | "registro médico", "historia clínica", "historial", "historia" para referirse a una consulta | `clinical.medical_record.found`, `view.medical_record.title` ("Registro Médico"), `clinical.vital_signs.error.invalid_id`, `clinical.medical_record.delete.title/error/confirm/deleted.*` ("historia clínica" para una consulta), `clinical.medical_record.history_title` ("Historial de consultas"), `dialog.medical_report.consultations` |
| **historia clínica** (solo el expediente completo del paciente) | usada para una sola consulta | E-CLIN-005/006/007 se refieren a consulta, no a historia completa; reservar el término para la historia completa (`ai.summary.title`, `ai.error.no_history`) |
| **receta** | "prescripción" | `view.medical_record.prescription.description`, `dialog.prescription.description` |
| **médico** | "Médico Tratante", "Médico de cabecera", "Dr(a).", "doctor" (en `.doctor` de keys), "medic" | `form.edit_patient.medic`, `form.patient.doctor`, `clinical.patient.medic`, `table.column.medic`, `clinical.prescription.whatsapp_message.doctor`. Decidir: "Médico tratante" para paciente y "Médico" en tablas; unificar "de cabecera" |
| **correo electrónico** (corto: "correo") | "email" | `clinical.exam_orders.action.email` ("Enviar por email") frente a `dialog.*.send_email` ("Enviar al correo") |
| **informe médico** | "reporte" (reservar para reportes de gestión, `document_templates.doc.reports_*`) | OK; solo documentar la regla |
| **orden de exámenes** | "orden de laboratorio" (no aparece) | consistente |
| **cita** vs **consulta** | "Próxima Cita" (agenda) y "Próxima consulta estimada" (seguimiento) | `clinical.patient.next_appointment`, `clinical.patient.follow_up.next_visit`. Aceptable: cita = agenda, consulta = acto clínico; mantenerlo |
| **anular** (orden) vs **eliminar** (consulta, archivo) | `Eliminar` pero el dato "queda registrado y se puede restaurar" | `clinical.attachment.delete.*`, `clinical.medical_record.delete.*`: es borrado lógico; proponer "Archivar"/"Quitar" o dejar "Eliminar" y asumir la nota explicativa |
| **adjunto** vs **archivo** | ambos para lo mismo | `clinical.attachment.delete.title` ("Eliminar adjunto") vs `clinical.patient.files` ("Archivos"). Elegir **archivo** (más usado) |
| **antecedentes** | "Antecedentes Personales Patológicos" + sigla APP/APF/APQX | OK clínicamente; ver hallazgos de mayúsculas |

## Hallazgos

### Alta

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Alta | `form.create_medical_record.soap.subjective.description` | Síntomas y quejas reportados por el paciente. | Síntomas referidos por el paciente. | "quejas" es coloquial; término clínico: síntomas referidos / motivo de consulta |
| Alta | `form.create_medical_record.soap.subjective.placeholder` | Síntomas, quejas y descripción que refiere el paciente... | Síntomas referidos y descripción del paciente... | Mismo motivo |
| Alta | `error.unexpected.title` | Error Inesperado | Ocurrió un error inesperado | Title Case, vago; título y descripción deben decir qué pasó |
| Alta | `error.unexpected.description` | Ha ocurrido un error no controlado | No pudimos completar la acción. Intenta de nuevo o recarga la página; si persiste, contacta a soporte. | "no controlado" es jerga técnica y no dice qué hacer |
| Alta | `error.internal` | Error interno del servidor. | Ocurrió un problema de nuestra parte. Inténtalo de nuevo en unos minutos. | Jerga ("servidor"), sin acción |
| Alta | `error.unauthorized` | No autorizado. | Tu sesión expiró o no tienes acceso. Inicia sesión de nuevo. | Seco, sin acción |
| Alta | `error.not_found` | Recurso no encontrado. | No encontramos lo que buscas. | "Recurso" es jerga |
| Alta | `error.invalid_request`, `E-CLIN-010` | Solicitud inválida. / La solicitud no es válida. Revisa los datos e inténtalo de nuevo. | Unificar en: "No pudimos procesar los datos enviados. Revisa el formulario e inténtalo de nuevo." | Dos redacciones para el mismo error; la primera no dice qué hacer |
| Alta | `error.permission.description` | No tienes los permisos suficientes para acceder a esta ruta | No tienes permiso para ver esta sección. Consulta con el administrador de tu clínica. | "ruta" es jerga; sin acción |
| Alta | `E-AI-008` | Falta AI_ENCRYPTION_KEY en el servidor: no se puede guardar la clave de IA. | La clave de IA no se pudo guardar porque falta una configuración del servicio. Contacta a soporte. | Expone nombre de variable de entorno al usuario |
| Alta | `E-CLIN-002/003/004/006/007/008/011`, `E-SIGN-005`, `E-CLIN-041/044/050`, `clinical.vital_signs.error.fetch_failed/save_failed`, `clinical.medical_record.draft.error` | "Error al crear el paciente." etc. | "No se pudo crear el paciente. Inténtalo de nuevo." (patrón "No se pudo + infinitivo + acción") | Patrón "Error al…" no dice qué hacer y es inconsistente con E-CLIN-012/013/023 que sí usan "No se pudo… Inténtalo de nuevo" (aplicar a todos) |
| Alta | `clinical.vital_signs.error.invalid_id`, `clinical.medical_record.draft.invalid_patient`, `clinical.vital_signs.error.invalid_payload` | ID de registro médico inválido. / ID de paciente inválido. / Datos de signos vitales inválidos. | "No se pudo identificar la consulta. Recarga la página e inténtalo de nuevo." / "No se pudo identificar al paciente…" / "Revisa los signos vitales ingresados." | Muestra "ID" y "payload" conceptual al usuario |

### Media

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Media | `form.validation.check_following_fields` | Por favor, revise los siguientes campos | Revisa los siguientes campos | Usted en pantalla de personal; el resto del bloque usa tú (`form.validation.single_field_error`: "debes corregir") |
| Media | `error.rate_limit_exceeded` | Demasiadas solicitudes. Por favor espera un momento e intenta de nuevo. | Hiciste demasiadas solicitudes seguidas. Espera un momento e inténtalo de nuevo. | "intenta" -> "inténtalo" (resto del catálogo); quitar "Por favor" |
| Media | `E-CLIN-009` | Ya existe una cita en ese horario. Por favor elige otro horario. | Ya hay una cita en ese horario. Elige otro. | Quitar "Por favor"; el resto del catálogo no lo usa |
| Media | `clinical.attachment.delete.reason.required` | Indique el motivo de la eliminación. | Indica el motivo de la eliminación. | Usted aislado en flujo con tú (`clinical.attachment.no_read`: "tienes") |
| Media | `clinical.medical_record.delete.reason.required` | Indique el motivo de la eliminación. | Indica el motivo de la eliminación. | Igual |
| Media | `clinical.attachment.delete.reason.too_long` / `…error.reason_long` / `clinical.medical_record.delete.reason.too_long` / `…error.reason_long` / `clinical.exam_orders.void.error.reason_long` | El motivo no puede superar 500 caracteres. / El motivo es demasiado largo (máx. 500 caracteres). | Una sola redacción: "El motivo admite hasta 500 caracteres." | 5 claves duplicadas con 2 redacciones; además es la misma frase que ya usa `attachment.description.too_long` ("admite hasta 255") |
| Media | `clinical.exam_orders.action.email` | Enviar por email | Enviar por correo | "email" vs "correo" (el resto usa correo) |
| Media | `table.pagination.of`, `table.pagination.rows_selected`, `table.pagination.page` | " de ", " fila(s) seleccionadas.", "Página " | Mantener, pero mover el espacio al componente; "fila(s)" -> usar `.one/.other` | Espacios en blanco al borde y plural con paréntesis |
| Media | `pagination.of` vs `table.pagination.of` | duplicadas | Consolidar | Duplicado entre prefijos |
| Media | `common.no_results` ("Sin resultados") vs `table.no_results` ("Sin resultados.") | Punto final inconsistente | Unificar sin punto | Puntuación |
| Media | `clinical.attachment.form.error.file_required`, `…error.too_large`, `…error.type`, `…error.category`, `…error.description_long` | sin punto final | Poner punto final como en `attachment.file.required`, `attachment.too_large` | Mismo mensaje con y sin punto entre backend y formulario |
| Media | `clinical.attachment.upload.summary.partial` | {uploaded} subidos, {failed} con error | {uploaded} subidos, {failed} no se pudieron subir | "con error" es telegráfico |
| Media | `clinical.attachment.delete.title` / `confirm` | Eliminar adjunto | Eliminar archivo | Término: adjunto vs archivo |
| Media | `clinical.medical_record.delete.title` / `confirm` / `bulk.title` / `deleted.title` / `delete.error` / `restore.error` | Eliminar historia clínica, "Eliminar historia", "Historias clínicas eliminadas" | Eliminar consulta, "Consultas eliminadas" | Cada una elimina una consulta, no la historia clínica completa; riesgo médico-legal por confundir ambos |
| Media | `view.medical_record.title` / `clinical.medical_record.found` | Registro Médico / Registro médico encontrado | Consulta / Consulta encontrada | Término consulta; "registro médico" no se usa en otra parte |
| Media | `clinical.patient.whatsapp_opt_in.bulk.skipped_opted_out` y `form.patient.whatsapp_opt_in.description*` | "…respondiendo STOP o BAJA" | OK, pero explicar: "escribiendo STOP o BAJA" | Menor claridad; mantener palabras clave literales |
| Media | `clinical.exam_orders.filter.all_doctors` | Ver las de todos los médicos | Ver órdenes de todos los médicos | Anafórico ambiguo |
| Media | `form.create_medical_record.diagnoses.cie11_hint` | Escribe la palabra más completa posible (ej. 'neumonía')... | Escribe el término completo (por ejemplo, "neumonía") para obtener mejores resultados. | Comillas simples y "ej." |
| Media | `clinical.exam_orders.field.diagnoses` / `exam_orders.field.diagnoses` vs `form.create_medical_record.diagnoses.cie11_hint` | "(CIE-10)" en órdenes e informes y "CIE-11" en el buscador | Verificar versión usada; mostrar la misma | Inconsistencia clínica real (CIE-10 en PDF, CIE-11 en búsqueda): confirmar con producto |

### Baja

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Baja | Patrón Title Case en español (ver lista debajo) | "Nueva Consulta", "Generar Informe Médico", "Próxima Cita", "Ver Receta Médica", "Crear Paciente", "Médico Tratante", "Seguro Médico", "Fecha de Nacimiento", "Signos Vitales", "Presión Arterial", "Frecuencia Cardíaca", "Correo Electrónico", "Información General", "Registro Médico", "Guardar Cambios", "Agregar Medicamento" | Estilo oración: "Nueva consulta", "Generar informe médico"… | El resto del catálogo (p. ej. `clinical.medical_record.new_consultation` = "Nueva consulta") ya usa estilo oración; hoy hay ambas para lo mismo |
| Baja | `clinical.medical_record.new` vs `clinical.medical_record.new_consultation` | Nueva Consulta / Nueva consulta | Unificar | Duplicado con mayúsculas distintas |
| Baja | `form.create_medical_record.visit_type.followup` | Nueva Consulta | Consulta de control | "Nueva consulta" no distingue de "Primera vez"; es seguimiento |
| Baja | `clinical.patient_card.latest_prescription`, `.medical_history`, `.notes` | ÚLTIMA RECETA / ANTECEDENTES MÉDICOS / NOTAS | Estilo oración (aplicar mayúsculas por CSS si se desea) | Mayúsculas sostenidas en el texto en vez de en estilo |
| Baja | `clinical.patient_card.app`, `form.edit_patient.app`, `form.create_medical_record.app` | APP - Antecedentes Personales Patológicos | Antecedentes personales patológicos (APP) | Sigla al final, estilo oración |
| Baja | `clinical.patient_card.birth_date`, `.family_phone`, `.family_phone_2` | Fecha de Nac.: / Tel. Familiar: | Fecha de nacimiento: / Teléfono de un familiar: | Abreviaturas innecesarias |
| Baja | `clinical.patient_card.gender`, `form.edit_patient.gender` | Género | Sexo | En historia clínica el campo habitual es "sexo"; confirmar con producto (opciones Masculino/Femenino/Otro) |
| Baja | `form.edit_patient.medic.placeholder` | Dr. o Dra... | Nombre del médico | Placeholder poco claro |
| Baja | `form.patient.age.placeholder` | Ej: 45 | Ej.: 45 | Puntuación: el resto usa "Ej.:" |
| Baja | `ai.scribe.suggested_diagnoses` | Diagnósticos sugeridos (clic para agregar) | …(haz clic para agregar) | Ortografía correcta: "clic" ya está; solo completar la oración |
| Baja | `common.loading`, `common.saving`, `form.edit_patient.loading`, `view.medical_record.loading`, `ai.summary.generating` | "Cargando..." (tres puntos) vs "Generando…" (carácter …) | Usar el carácter … en todos | Mezcla de "..." y "…" |
| Baja | `dialog.title.absolutely.sure` | ¿Estás seguro? | ¿Seguro que quieres continuar? | Calco de "Are you absolutely sure?"; la clave sugiere traducción literal |
| Baja | `dialog.description.user.delete` | Se eliminará este paciente de la lista. | Se eliminará el paciente. ¿Quieres continuar? | Ambiguo (¿lógico o definitivo?) |

## PDFs clínicos (plantillas por defecto)

Estas salen al paciente (receta, informe, certificado, orden). Registro neutro, sin tú ni usted: bien. Hallazgos:

| Sev | Archivo | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Alta | `prescription_template.html` | "Indicaciones." (encabezado, con punto) | "Indicaciones" | Puntuación; el resto de encabezados no lleva punto |
| Alta | `prescription_template.html` | "Atención: {{.Phone}}" en el pie | "Teléfono: {{.Phone}}" (o "Citas:") | "Atención" es ambiguo y el teléfono ya aparece arriba como "Telf:" |
| Media | `prescription_template.html` | "Telf:" y "N°:" | "Teléfono:" y "N.º" | Abreviaturas inconsistentes; `exam_order_template.html` usa "N.º" y "Teléfono:", la receta "N°" y "Telf:" |
| Media | todas | "Dr(a). {{.DoctorName}}" | "Dr./Dra." según el género del médico, o solo el nombre | "Dr(a)." suena poco profesional en un documento oficial |
| Media | `medical_certificate_template.html` | Etiqueta "Nombre:" vs "Paciente:" en receta, orden e informe | "Paciente:" | Término inconsistente entre documentos |
| Baja | todas | "Este documento es confidencial y de uso exclusivo médico." | "Documento confidencial: contiene datos de salud del paciente." | El documento se entrega al paciente; "uso exclusivo médico" es incorrecto |
| Baja | `medical_report_template.html` | Etiquetas "Análisis" (SOAP) | "Evaluación" | La UI usa "Evaluación" (`form.create_medical_record.soap.assessment`), el PDF "Análisis" |
| Baja | `medical_report_template.html` | "Historial de consultas", "Observación" (singular) | "Consultas", "Observaciones" | La UI usa "Observaciones" |

## Paridad es/en

| Sev | Key | Texto actual | Propuesta | Motivo |
|---|---|---|---|---|
| Baja | `clinical.medical_record.contact_ws`, `form.create_medical_record.soap.plan(.title)`, `view.medical_record.soap.plan.title`, `dialog.medical_report.soap.plan`, `form.create_medical_record.app/apf/apqx.placeholder` | idénticos a es/en | Sin cambio | Marca (WhatsApp), "Plan" y siglas médicas válidas en ambos idiomas; falso positivo |
| Baja | `E-DOCTPL-005` / `document_templates.error.parse`, `E-DOCTPL-001` / `document_templates.error.not_found`, `E-CLIN-016` / `clinical.prescription.error.not_found`, `E-AI-002` / `ai.error.not_enabled` | texto duplicado entre código de error y clave de dominio | Mantener sincronizados | Duplicados con riesgo de deriva (E-DOCTPL-002 dice "No hay una plantilla personalizada para este documento." vs `document_templates.error.no_custom` "Este documento no tiene una plantilla personalizada."; E-AI-005 "aún no tiene historia clínica para resumir" vs `ai.error.no_history` "No hay historia clínica para resumir."; E-DOCTPL-003/`error.file_required` y E-DOCTPL-004/`error.too_large` también difieren) |

## Notas

- Tuteo/usted: dentro del alcance solo se detectaron 5 usos de usted (`form.validation.check_following_fields`, `clinical.attachment.delete.reason.required`, `clinical.medical_record.delete.reason.required`, `E-CLIN-009` mezcla "Por favor elige", `error.rate_limit_exceeded` mezcla). Todos en pantallas del personal: convertir a tú. No hay textos de paciente con tú dentro del alcance.
- `E-SIGN-009` ("no pertenece al RUC de la empresa"): para una clínica con RUC propio, preferible "la clínica"; verificar el término de dominio.
- `signature.description`: "validable en FirmaEC" es correcto como nombre del servicio estatal.
- `i18n.messages.fetch.success` / `i18n.reload.success`: "Mensajes obtenidos exitosamente" -> "Mensajes obtenidos"; "exitosamente" es calco y redundante en un mensaje de éxito (baja; probablemente nunca visible).
- `pwa.install.ios_steps`: usa comillas rectas ("Agregar a pantalla de inicio"); proponer comillas angulares «…» o tipográficas, y revisar que coincida con el texto del botón de iOS ("Añadir a pantalla de inicio" en iOS en español).

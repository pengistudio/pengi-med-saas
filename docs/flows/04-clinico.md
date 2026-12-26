# 04 - Dominio clínico: flujos de usuario y de negocio

Alcance: `apps/api/features/clinical` (pacientes, consultas, recetas, informes/certificados, órdenes de examen y catálogo, adjuntos), `features/signatures` (firma electrónica), `features/document-templates` (plantillas PDF), `features/ai` (resumen y escriba) y las páginas de `apps/web/src/pages/clincal` (sic) y componentes asociados. Citas en formato `ruta:línea`; lo no trazado en código va marcado *(inferido)*. Citas `routes/...` = `apps/api/routes/...`; `web/...` = `apps/web/src/...`; `clinical/...` = `apps/api/features/clinical/...`.

Fuera de este archivo (otros dominios): agenda/citas (`registerAppointmentRoutes`, `routes/clinical_routes.go:151`), sala de espera, lista de espera, facturación, WhatsApp Cloud API, portal del paciente (solo se anota lo que consume de clínico).

Middleware común de los grupos `/clinical`, `/signatures`, `/ai`, `/document-templates`: `AuthMiddleware` + `TenantMiddleware` + `SubscriptionMiddleware` (`routes/clinical_routes.go:36`, `routes/signature_routes.go:19`, `routes/ai_routes.go:21`, `routes/document_template_routes.go:21`). Cada ruta añade `RequirePermission` (rol **y** plan). Matriz de roles: `features/users/data/role-data.go:21` (doctor casi todo; recepcionista: pacientes sin borrar, subir adjuntos, ver órdenes/subir resultados; contador solo `READ_PATIENT`).

---

## Flujo 1. Alta y edición de paciente

1. **Actor y disparador.** Recepcionista/doctor/admin (`CREATE_PATIENT`/`UPDATE_PATIENT`). Entradas: botón "nuevo paciente" `web/pages/clincal/patient/patient-list.tsx:352` (`/clinical/create`), acceso rápido `web/config/nav-config.ts:283`.
2. **Cadena.** `create-patient.tsx` -> `patient-create-form.tsx` -> `createPatient` (`web/api/clinical-service.ts:305`) -> `POST /clinical/patients` (`routes/clinical_routes.go:48`, `CREATE_PATIENT`) -> `PatientHandler.CreatePatient` (`clinical/handlers/patient-handler.go:32`) -> modelo `Patient`. Pasos del handler: valida frecuencia de seguimiento (1/3/6/9/12 o ninguna) `:38`; límite de plan `max_patients` (403 `plan.limit.patients`) `:48-54`; resuelve médico de cabecera opcional (se autoasigna si la clínica tiene un solo doctor) `doctor_services.Resolve` `:58`; registra consentimiento WhatsApp si `whatsapp_opt_in` (origen `registration`) `:92`; crea en transacción y, si `follow_up_enabled=false`, lo escribe aparte porque el default de BD es true `:100-107`.
3. **Edición.** `edit-patient.tsx` -> `PUT /clinical/patients/:id` (`routes:49`) -> `UpdatePatient` (`patient-handler.go:120`); cambiar consentimiento WhatsApp lo marca origen `manual` `:149-153`.
4. **Marcar crítico.** `PUT /patients/:id/critical` y `/critical-revert` (`routes:51-52`, `UPDATE_PATIENT`); desde `medical-record-list.tsx` (`updateCritical`). Los pacientes críticos salen primero en la lista (`patient-follow-up.go` `listOrder`).
5. **Borrado masivo.** `POST /patients/delete-multiple` (`DELETE_PATIENT`, solo admin) -> soft delete uno a uno en transacción (`patient-handler.go:332`) y responde la lista restante. No existe ruta de restauración de pacientes.
6. **Consentimiento WhatsApp masivo.** `POST /patients/whatsapp-opt-in` (`routes:50`) -> `BulkWhatsAppOptIn` (`patient-handler.go:374`): no re-suscribe a quienes respondieron STOP (`whatsapp_stop`), informa `skipped_opted_out`. UI en `patient-list.tsx:335`.
7. **Salidas.** Tras crear: `/clinical` o, con "crear y atender", `/clinical/medical-records/create?patient_id=..&visit_type=first` (`web/sections/forms/clinical/patient-create-form.tsx:290-294`).
8. **Errores.** 400 request inválido / frecuencia inválida; 403 límite del plan; 404 paciente; 500 (`ErrClinicalPatientCreateError`). *(No hay validación de duplicado por documento: inferido, no se vio en el handler.)*

---

## Flujo 2. Lista de pacientes y seguimiento (commit 6659941)

1. **Actor.** Cualquier rol con `READ_PATIENT` (incluye contador). Entrada: nav "Pacientes" `/clinical` (`web/config/nav-config.ts:122`), ruta `web/routes/routes.tsx:196-204`.
2. **Cadena.** `patient-list.tsx` -> `getAllPatientsWithLastFollowUp` (`clinical-service.ts:90`) -> `GET /clinical/patients/follow-up` (`routes:54`, `READ_PATIENT`) -> `GetAllPatientsWithLastFollowUp` (`patient-handler.go:242`). Une cada paciente con su **última consulta no borrada** (`latestRecordIDSQL`, `patient-follow-up.go:37`), precarga esa consulta con su SOAP y las citas futuras (`scheduled`/`confirmed`), y rellena `follow_up_due_date` y `follow_up_state` con la misma definición SQL (`fill`, `:150`).
3. **Fecha de vencimiento** (`patient-follow-up.go:48-56`): fecha de próxima cita de la última consulta (salvo `not_required`) -> si no, fecha de la última consulta + frecuencia -> si no, alta del paciente + frecuencia.
4. **Orden de la lista:** críticos, luego "necesitan atención" (vencido o vence en <=7 días, por fecha), luego el orden pedido (`listOrder`, `:129`).
5. **Edición del seguimiento.** `FollowUpDialog` (`web/components/features/patients/follow-up-dialog.tsx`, abierto desde la fila `patient-columns.tsx:232` y desde `follow-up-summary.tsx:82` en la ficha) -> `updatePatientFollowUp` (`clinical-service.ts:503`) -> `PUT /patients/:id/follow-up` (`routes:53`, `UPDATE_PATIENT`) -> `UpdatePatientFollowUp` (`patient-follow-up.go:217`) body `{enabled, months}` (0 = sin frecuencia).
6. **Panel de pendientes en agenda** (consumidor entrante desde Agenda): `pending-follow-ups-panel.tsx` llama `getPendingFollowUps` (`clinical-service.ts`) -> `?pending_follow_up=true`; `pendingFollowUps` (`patient-follow-up.go`) filtra pacientes con seguimiento activo, última consulta con fecha sugerida, sin `not_required` y sin cita futura, y devuelve solo los campos que usan el panel y su formulario de cita (`PendingFollowUpDTO`), máximo 1000 sin paginar.
7. **Migración** `DB20261202_1`: pacientes con visitas, no dados de alta, reciben frecuencia de 1 mes (`migrations/code-migrations/2026/patient_follow_up_months.go`).
8. **Diagnóstico con respaldo** (frontend puro): se muestra el diagnóstico del paciente; si está vacío, los títulos CIE-10 de la última consulta; si no, el "Análisis" (A) del SOAP (`web/lib/patient-diagnosis.ts:14-33`). Además `AssessmentSuggestion` ofrece el análisis previo como sugerencia en el formulario SOAP (`web/components/features/patients/assessment-suggestion.tsx`) *(inferido del commit)*.

```mermaid
stateDiagram-v2
    [*] --> off: seguimiento desactivado o sin fecha ni frecuencia
    [*] --> discharged: última consulta next_appointment_status = not_required
    [*] --> scheduled: existe cita futura scheduled/confirmed
    [*] --> overdue: fecha < hoy (America/Guayaquil)
    [*] --> due_soon: fecha <= hoy + 7 días
    [*] --> ok: fecha posterior
```
(La evaluación es en cascada, "primer caso que cumple gana": `patient-follow-up.go:84-92`; constantes `clinical/models/patient.go:70-77`. No hay transición persistida: se recalcula en cada lectura.)

9. **Errores.** 400 frecuencia no válida (`normalizeFollowUpMonths`, `:196`); 404 paciente; 500 cálculo.

---

## Flujo 3. Consulta (historia clínica): crear, borrador, editar, borrar/restaurar

1. **Actor.** Doctor (`CREATE_MEDICAL_RECORD`, `UPDATE_MEDICAL_RECORD`, `DELETE_MEDICAL_RECORD`). Entradas a `/clinical/medical-records/create`: nav rápido `nav-config.ts:273`, fila del paciente `patient-columns.tsx:260`, agenda del día `web/sections/dashboard/today-agenda.tsx:222` (con `appointment_id`), lista de consultas `medical-record-list.tsx:581`, alta de paciente (arriba).
2. **Borrador (autoguardado).** `useSoapDraft` (`web/hooks/use-soap-draft.ts`) -> `GET/PUT/DELETE /clinical/records/draft/:patient_id` (`routes:90-92`) -> `MedicalRecordDraftHandler` (`medical-record-draft-handler.go:37,61,103`): upsert atómico por (tenant, usuario, paciente); al volver aparece diálogo "retomar / empezar nuevo" (`medical-record-create-form.tsx:457-474`). El borrador es **por usuario** (cada doctor su borrador del mismo paciente).
3. **Recordatorio de borrador viejo (async).** `StaleDraftScheduler` (arranca en `cmd/main.go:109-110`, tick cada 10 min, umbral 60 min `clinical/workers/stale-draft-scheduler.go`) -> `notifications_service.CreateIfNotExists` (tipo `clinical.draft.stale`, deduplicada por borrador). El enlace de la notificación apunta a `/clinical/medical-records/{patientID}` (lista), no a la pantalla de crear.
4. **Crear.** `medical-record-create-form.tsx` -> `createMedicalRecord` (`clinical-service.ts:565`) -> `POST /clinical/records` (`routes:77`) -> `CreateMedicalRecord` (`clinical/handlers/record-handler.go:154`): valida paciente y cita del tenant; resuelve doctor (explícito > cita > cabecera, obligatorio) `:172-177`; fuerza a `nil` la fecha de próxima cita si el estado es `pending` o `not_required` `:187-192`; crea consulta + SOAP + receta + diagnósticos CIE-10 en una sola inserción `:194-221`; enlaza signos vitales del triaje o guarda los enviados `:233`; si es visita `first`, copia APP/APF/APQX/alergias/diagnóstico al paciente `:242` (`:38-71`). Después el frontend vincula adjuntos pendientes (`linkPatientAttachment`), borra el borrador y navega a `/clinical/medical-records/:patientId` (`medical-record-create-form.tsx:385-403`).
5. **Escriba IA durante la consulta:** ver Flujo 9.
6. **Listar/ver.** `medical-record-list.tsx` -> `GET /records/patient/:id` (`READ_MEDICAL_RECORD`, audita acceso `record-handler.go:130`); `view-medical-record.tsx` -> `GET /records/:id` (audita `:149`); muestra adjuntos vinculados y órdenes de examen de la consulta (`web/sections/views/clinical/view-medical-record.tsx:558-563`).
7. **Editar.** `update-medical-record.tsx` -> `PUT /records/:id` (`routes:78`) -> `UpdateMedicalRecord` (`record-handler.go:248`): solo campos enviados; **al enlazar una cita la marca `completed`** `:277-279`; cambiar doctor lo propaga a la receta no firmada `:332-339`; SOAP y receta se actualizan solo con campos no vacíos (no se puede vaciar un campo) `:357-394`; si cambia el contenido de la receta se borra su firma `:386-389`.
8. **Receta.** Se edita como parte de la consulta o aparte con `PUT /records/:id/prescription` (`UPDATE_PRESCRIPTION`, `routes:86` -> `record-handler.go:431`, componente `edit-prescription-dialog.tsx`); descarga `GET /records/:id/prescription/download` (`download-record-handler.go:45`, audita `:77`); firma: Flujo 7; compartir por WhatsApp = enlace `wa.me` con texto (`web/sections/views/clinical/view-medical-record.tsx:53-72`).
9. **Borrar / restaurar.** `DELETE /records/:id` y `POST /records/bulk-delete` (máx. 100, todo o nada) con **motivo obligatorio** (`record-delete-handler.go:62,96`); soft delete con quién y por qué; la consulta, su SOAP, receta, signos y documentos quedan intactos. Papelera `GET /records/patient/:id/deleted` y `POST /records/:id/restore` (`routes:81-84`, `DELETE_MEDICAL_RECORD`).

```mermaid
stateDiagram-v2
    [*] --> Borrador: autoguardado por usuario+paciente
    Borrador --> Borrador: edición (upsert)
    Borrador --> Descartado: "empezar nuevo" / guardar consulta (DELETE hard)
    Borrador --> Recordado: >60 min sin tocar -> notificación (una vez)
    Descartado --> [*]
    [*] --> Consulta: POST /records
    Consulta --> Consulta: PUT /records/:id
    Consulta --> Eliminada: DELETE con motivo
    Eliminada --> Consulta: restore
```

10. **Errores.** 404 paciente/cita/doctor inválido; 400 payload (`ErrClinicalRecordCreateError`); signos vitales fallidos no abortan (solo se loguea `record-handler.go:233`); la actualización de la cita a `completed` ignora el error (`:279`).

---

## Flujo 4. Informes y certificados médicos

1. **Actor.** Doctor (`CREATE_MEDICAL_REPORT` / `CREATE_MEDICAL_CERTIFICATE`). Entrada: acción de la fila del paciente `patient-columns.tsx:319` -> `/clinical/medical-documents?...`; páginas `generate-medical-report.tsx` y `generate-medical-certificate.tsx` (`routes.tsx:275-297`).
2. **Cadena (crear).** `createMedicalReport` / `createMedicalCertificate` (`clinical-service.ts:212,247`) -> `POST /clinical/patients/:id/reports|certificates` (`routes:57,59`) -> `MedicalDocumentHandler.CreateMedicalReport` (`clinical/handlers/medical-document-handler.go:57`) / `CreateMedicalCertificate` (`:319`). El informe guarda una **copia congelada** de las consultas elegidas (JSON) `:79-100`; doctor = explícito > cabecera `:107`.
3. **Descargar.** `GET /clinical/reports|certificates/:id/download` (`routes:67,70`) -> `DownloadMedicalReport` (`:151`, audita `:165`): si está firmado devuelve el PDF almacenado, si no lo renderiza con `pdfrender.Render` + plantilla del tenant o por defecto (`storedOrRendered`, `document-signing.go:91`).
4. **Enviar por email.** `POST .../email` -> `EmailMedicalReport` (`:182`) -> `mailer.SendMedicalDocumentEmail` (PDF adjunto). Dirección libre en el body.
5. **Firmar:** Flujo 7. **Listar:** `medical-documents-list.tsx` -> `GET /patients/:id/reports|certificates` (el permiso exigido es el de *crear*, `routes:58,60`).
6. **No existe** edición ni borrado de informes/certificados (no hay rutas PUT/DELETE).
7. **Errores.** 404 paciente/documento; 400 fecha inválida; 500 PDF o email (`ErrClinicalMedicalReportError`, `ErrClinicalDocumentEmailError`).

---

## Flujo 5. Órdenes de examen y catálogo

1. **Actor.** Doctor crea/edita/anula/cierra/firma (`CREATE_EXAM_ORDER`), revisa (`REVIEW_EXAM_RESULTS`), gestiona catálogo (`MANAGE_EXAM_CATALOG`); recepcionista ve y sube resultados (`READ_EXAM_ORDER`, `UPLOAD_EXAM_RESULTS`). Entradas: nav "Exámenes" (`nav-config.ts:168`), acceso rápido nueva orden (`:303`), sección "Órdenes de examen" dentro de la consulta y de documentos del paciente (`ExamOrdersSection`, `view-medical-record.tsx:563`, `medical-documents-list.tsx:345`), enlace de la notificación de resultados (`/clinical/exam-orders/:id`), catálogo en `/settings/exam-catalog` (`routes.tsx:610`).
2. **Rutas web** propias fuera de `/clinical` para que no exijan `READ_PATIENT` (`routes.tsx:141-193`).
3. **Crear.** `exam-order-editor.tsx` -> `createExamOrder` (`web/api/exam-order-service.ts:273`) -> `POST /clinical/exam-orders` (`routes:112`) -> `CreateExamOrder` (`clinical/handlers/exam-order-handler.go:422`): valida paciente y consulta opcional del mismo paciente, resuelve doctor (explícito > doctor de la consulta > cabecera, obligatorio), copia nombre/categoría/subgrupo de cada examen (la orden no cambia si se edita el catálogo), número correlativo por tenant con contador atómico dentro de la transacción (`nextExamOrderNumber` `:335`, `ORD-000123`).
4. **Editar.** `PUT /exam-orders/:id` -> `UpdateExamOrder` (`:490`): sin resultados todo es editable; con algún resultado solo se pueden **agregar** exámenes (409 `locked` en otro caso); cualquier cambio borra la firma; revalida bajo `FOR UPDATE` (`lockExamOrder` `:98`); agregar exámenes reabre una orden cerrada a mano.
5. **Resultados.** `exam-order-results.tsx` -> `POST /exam-orders/:id/results` (multipart `file` + `item_ids`; `UPLOAD_EXAM_RESULTS`) -> `UploadExamResult` (`exam-order-results.go:170`): mismo camino que cualquier adjunto (15 MB, tipo por contenido, cuota del plan, duplicado por SHA-256, cifrado; ver Flujo 6); crea el adjunto vinculado (m2m) a los exámenes elegidos, recalcula estado y **notifica in-app** a `OrderedByID` salvo que él mismo suba (`notifyResultsUploaded` `:263`, tipo `clinical.exam_order.results`).
6. **Revisar.** `POST /exam-orders/:id/review` (`REVIEW_EXAM_RESULTS`) -> `ReviewExamResults` (`:337`): marca exámenes con resultado como revisados (quién/cuándo); 409 si alguno no tiene resultado. **No hay ruta para deshacer una revisión.** Un adjunto de examen revisado no se puede borrar (409) ni desde la orden ni desde adjuntos (`:33-66`, `patient-attachment-handler.go:522`).
7. **Borrar resultado.** `DELETE /exam-orders/:id/results/:attachmentId` exige `UPLOAD_EXAM_RESULTS` **y** `DELETE_PATIENT_ATTACHMENT` (`routes:121`); soft delete con motivo; restaurable desde adjuntos eliminados del paciente (recalcula estado).
8. **Anular / cerrar.** `POST /:id/void` (motivo obligatorio, la orden sigue visible) `:655`; `POST /:id/close` marca "resultados completos" a mano `:686` (no verifica estado distinto de anulada más allá de `VoidedAt`).
9. **PDF, email, firma.** `GET /:id/download` (audita), `POST /:id/email` (rechaza anuladas), `POST /:id/sign` (`CREATE_EXAM_ORDER` + `SIGN_MEDICAL_DOCUMENT`, rechaza anuladas) `:825-910`; WhatsApp = enlace `wa.me` con texto de la orden, sin PDF (`web/lib/exam-order-whatsapp.ts`, `exam-order-actions.tsx:145`).
10. **Lista.** `exam-order-list.tsx` con pestañas Pendientes de resultado / Por revisar (por defecto solo las propias, "todas" opcional) / Todas -> `GET /exam-orders` con filtros `status`, `pending_review`, `ordered_by=me`, `patient_id`, `record_id` (`exam-order-handler.go:351`).
11. **Catálogo.** `exam-catalog-settings.tsx` -> `/clinical/exam-catalog*` y `/exam-profiles*` (`routes:96-104`, lectura con `READ_EXAM_ORDER`, escritura `MANAGE_EXAM_CATALOG`); "restaurar catálogo inicial" reactiva/recrea los `IsDefault` (`exam-catalog.go:40`). Sembrado: al registrarse un tenant (`features/users/handlers/user-handler.go:481`), al crearlo desde backoffice (`features/backoffice/handlers/backoffice-company-handler.go:109`) y migración para existentes (`migrations/code-migrations/2026/seed_exam_catalog.go:25`).
12. **Estado de la orden** (derivado en servidor, el cliente nunca lo envía; `exam-order-handler.go:126`):

```mermaid
stateDiagram-v2
    [*] --> issued: crear
    issued --> partial_results: algún examen con resultado
    partial_results --> complete_results: todos con resultado
    issued --> complete_results: cerrar a mano
    partial_results --> complete_results: cerrar a mano
    complete_results --> partial_results: se borra un resultado / se agrega examen
    partial_results --> issued: se borran todos los resultados
    issued --> voided: anular con motivo
    partial_results --> voided: anular
    complete_results --> voided: anular
    voided --> [*]
```
(Revisión es dimensión aparte por examen: `reviewed_at`; anulada es terminal: update, results, close, sign y email la rechazan; `review` no la comprueba, ver Hallazgos.)

13. **Consumidor entrante: portal del paciente.** El portal lista exámenes **revisados** de órdenes no anuladas y sirve el archivo (`features/portal/handlers/patient-handler.go:170-232`, rutas `routes/portal_routes.go:117-118`). La *revisión* es por tanto el acto que publica el resultado al paciente.
14. **Errores.** 404 orden/paciente/consulta; 400 ítems inválidos; 409 bloqueada / anulada / resultado revisado; 403 cuota de almacenamiento; 500.

---

## Flujo 6. Adjuntos del paciente ("Archivos")

1. **Actor.** Doctor (leer/subir/borrar), recepcionista (solo subir, no ve archivos clínicos). Entradas: panel `PatientAttachmentsPanel` en `medical-documents-list.tsx:334`; `MedicalRecordAttachments` dentro de consulta (crear `medical-record-create-form.tsx:303`, editar `medical-record-update-form.tsx:396`, ver `view-medical-record.tsx:558`).
2. **Rutas** (`PatientAttachmentHandler.Mount`, `clinical/handlers/patient-attachment-handler.go:64-72`): `POST/GET /patients/:id/attachments`, `PUT .../:attachment_id` (metadatos y vincular a consulta), `GET .../download|view`, `DELETE`, `GET /attachments-deleted`, `POST .../restore`.
3. **Subida** (`UploadAttachment` `:126`): un archivo por petición; categoría fija (6 valores, `clinical/models/patient-attachment.go`); `taken_at` por defecto hoy; vínculo opcional a una consulta del mismo paciente; `checkAttachmentQuota` (403 `plan.limit.storage`, la cuota cuenta también los borrados `attachment-upload.go:86-100`); aviso no bloqueante de duplicado; guardado cifrado (`storeAttachment`).
4. **Ver/descargar** audita acceso (`:492`); **borrar** exige motivo y falla si el adjunto cubre un examen revisado (`:522-560`); **restaurar** (`:620`) recalcula órdenes afectadas.
5. **Errores.** 400 tipo/tamaño/categoría; 403 cuota; 409 resultado revisado; 503 si el almacén cifrado no está configurado (`unavailableAttachments` `:75`).

---

## Flujo 7. Firma electrónica de documentos clínicos

1. **Actor.** Doctor con `SIGN_MEDICAL_DOCUMENT` (en la matriz solo doctor/admin, `role-data.go:26`).
2. **Alta del certificado P12.** Perfil del usuario: `ElectronicSignatureCard` (`web/pages/profile/profile.tsx:294`) -> `signature-service.ts` (`getMySignature`, `uploadMySignature`, `deleteMySignature`) -> `GET/PUT/DELETE /signatures/me` (`routes/signature_routes.go:21-23`, `SIGN_MEDICAL_DOCUMENT`) -> `SignatureHandler.UploadMySignature` (`features/signatures/handlers/signature-handler.go:90`): valida el P12 con su clave y vigencia (`pdfsign.Load`, `ValidAt`), cifra la clave con `core/secretbox` (`SIGNATURE_ENCRYPTION_KEY`), guarda el P12 vía `tenantfiles` (`signatures/user-<id>.p12`) y la fila `UserSignature` (una por tenant+usuario). Borrar = hard delete del registro y archivo.
3. **Firmar.** Botones en `medical-documents-list.tsx:158` (informe/certificado), `view-medical-record.tsx` (receta), `exam-order-actions.tsx` (orden) -> `POST /clinical/reports/:id/sign`, `/certificates/:id/sign`, `/records/:id/prescription/sign`, `/exam-orders/:id/sign` (`routes:69,72,88,117`; exigen el permiso del documento **y** `SIGN_MEDICAL_DOCUMENT`) -> handler -> `doctor_services.CanSign` (el usuario debe ser el doctor del documento; si el doctor no tiene cuenta: `ErrSignNoAccount`) -> `signDocument` (`clinical/handlers/document-signing.go:46`) -> `Signer.Sign` (`features/signatures/services/signer.go:94`): carga/descifra el P12, valida vigencia, genera el sello QR, renderiza el PDF con `pdfrender` (plantilla con bloque `.Signature`), firma PAdES (`core/pdfsign`), escribe PDF firmado con nombre nuevo por intento y actualiza la fila **solo si sigue sin firmar** (`signed_file = ''`); si pierde la carrera borra su archivo y devuelve 409.
4. **Efecto.** Descarga y email sirven el PDF firmado tal cual (nunca re-renderizan). Editar el contenido de la receta o de la orden borra la firma (`clearedSignature`, `document-signing.go:24`); informes/certificados no son editables.

```mermaid
stateDiagram-v2
    [*] --> SinP12
    SinP12 --> ConP12: PUT /signatures/me (válido y vigente)
    ConP12 --> SinP12: DELETE /signatures/me
    ConP12 --> Vencido: pasa NotAfter (firmar da E-SIGNATURE expired)
    Vencido --> ConP12: subir nuevo P12
    state "Documento" as D {
        [*] --> SinFirma
        SinFirma --> Firmado: POST .../sign
        Firmado --> SinFirma: editar receta/orden (clearedSignature)
    }
```

5. **Errores** (`signer.go:121-138`): 400 no configurado / vencido / aún no válido / clave errónea / archivo inválido; 503 sin `SIGNATURE_ENCRYPTION_KEY`; 409 ya firmado; 403/400 de `doctorErrorResponse` si el usuario no es el doctor del documento.

---

## Flujo 8. Plantillas de documentos imprimibles

1. **Actor.** Admin (`MANAGE_DOCUMENT_TEMPLATES`, no está en la matriz de doctor). Entrada: Ajustes -> `DocumentTemplatesSettings` (`web/pages/settings/settings-page.tsx:323`, `web/sections/settings/document-templates-settings.tsx`).
2. **Cadena.** `document-template-service.ts` -> `GET /document-templates` (lista solo documentos de módulos incluidos en el plan, `features/document-templates/handlers/document-template-handler.go:51`), `GET /:doc/default` (descargar la base), `GET /:doc/custom`, `PUT /:doc` (subir; valida contra datos de ejemplo y que muestre los campos obligatorios, p. ej. firma), `DELETE /:doc` (volver a la por defecto), `POST /:doc/preview` (PDF de ejemplo sin guardar) (`routes/document_template_routes.go:29-34`). Catálogo registrado en `routes/documents.go` (receta, orden de examen, informe, certificado; más facturación, caja y reportes de otros dominios).
3. **Efecto.** `pdfrender.Render` usa la plantilla del tenant si existe, si no la embebida (`core/pdfrender/pdfrender.go:122`); documentos ya firmados no cambian (se sirven del almacén).
4. **Errores.** 404 documento no existe o de módulo no contratado; 413 archivo grande; 400 validación (plantilla sin firma, recursos externos); 500 renderizado.

---

## Flujo 9. IA clínica: resumen del paciente y escriba

1. **Actor.** Doctor (`USE_AI_SUMMARY`, `USE_AI_SCRIBE`, en el Feature "AI" del plan más alto; `features/permissions/data/permission-data.go:361-367`). Requisitos adicionales: el **tenant lo activa** (`ui_settings.ai.enabled`, interruptor en Ajustes visible solo si el plan trae IA, `settings-page.tsx:294-310`) y existe proveedor con clave.
2. **Estado/activación.** `getAIStatus` -> `GET /ai/status` (`routes/ai_routes.go:34`, cualquiera de los dos permisos) -> `AIHandler.GetStatus` (`features/ai/handlers/ai-handler.go:59`): `enabled`, presupuesto mensual, y `functions.{summary,scribe}` = proveedor configurado. Proveedor por función: ajustes de backoffice (clave cifrada con `AI_ENCRYPTION_KEY`), si no variables `AI_*` de entorno (`features/ai/services/settings.go:130-160`). **Sin clave la función no aparece**: `ai-summary-panel.tsx:77-80` y `ai-scribe-card.tsx:200` devuelven `null`; la API responde 503 `ai.error.not_configured`.
3. **Resumen.** Panel `AISummaryPanel` en la lista de consultas (`medical-record-list.tsx:304`) y en la pantalla de crear consulta (`create-medical-record.tsx:65`) -> `GET /ai/patients/:id/summary` (devuelve el resumen en caché si los datos no cambiaron, sin llamar al modelo ni gastar cuota) y `POST` (genera; cuenta un uso) -> `Summarizer` (`features/ai/services/summary.go:144`). Huella (`Fingerprint`) de consultas, órdenes, documentos y antecedentes decide si la caché sigue válida; un borrador de IA, nunca parte de la historia. Requiere además `READ_MEDICAL_RECORD` (`ai_routes.go:37`). Audita acceso (`ai-handler.go:125,144`).
4. **Escriba.** `AIScribeCard` en el formulario de consulta (crear `:957`, editar `:249`) -> `organizeNotesWithAI` -> `POST /ai/scribe` (`USE_AI_SCRIBE` + `CREATE_MEDICAL_RECORD`, `ai_routes.go:42`) -> `Scribe.Organize` (`features/ai/services/scribe.go:91+`): devuelve borrador SOAP + sugerencias CIE-10 resueltas contra el catálogo; las notas no se guardan ni se loguean; audita acceso (`ai-handler.go:104`). El médico debe aceptar el borrador *(inferido del componente)*.
5. **Cuota.** Presupuesto mensual por plan; `openFunction` corta con 429 `quota_exceeded` si se agotó (`features/ai/services/run.go:19-30`); solo se cuenta una llamada que el proveedor respondió, aunque el resultado resulte inútil (`run.go:49-61`). Barra de uso en Ajustes y Home (`ai-budget-bar.tsx`).
6. **Errores** (`ai-handler.go:166-190`): 403 no habilitado, 503 sin proveedor, 429 cuota, 422 sin historial, 502 proveedor, 404 paciente, 400 notas inválidas.

---

## Flujo 10. Signos vitales

Triaje en sala de espera guarda signos vitales en la **cita** (`PUT /clinical/appointments/:id/vital-signs`, `routes:145`, `RECORD_VITAL_SIGNS`; UI `triage-vital-signs-dialog.tsx`); al crear la consulta con esa cita se enlazan (`record-handler.go:505-532`). También pueden enviarse en el payload de creación de la consulta. Las rutas `PUT/GET /records/:id/vital-signs` (`routes:135-136`) existen pero no tienen llamador en el web (ver Hallazgos).

---

## Entradas/salidas con otros dominios

**Salidas (clínico llama a otros):**

| Destino | Qué | Dónde |
|---|---|---|
| Plataforma/suscripción | `RequirePermission`/`SubscriptionMiddleware`, `ExceedsPlanLimit(max_patients)` | `routes/clinical_routes.go:36`; `clinical/handlers/patient-handler.go:53` |
| Companies | cuota de almacenamiento del plan `StorageQuotaBytes` | `clinical/handlers/attachment-upload.go:92` |
| Doctores | `doctor_services.Resolve`, `ValidateChange`, `CanSign` | `record-handler.go:172,265`; `exam-order-handler.go:437`; `features/doctors/services/resolve.go:148` |
| Notificaciones | `CreateIfNotExists` (resultados subidos, borrador viejo) | `exam-order-results.go:271`; `clinical/workers/stale-draft-scheduler.go` |
| Auditoría | `audit.RecordAccess` y modelos `IsAuditable` | ver `clinical/models/*.go`; `patient-handler.go:430` |
| Email | `mailer.SendMedicalDocumentEmail` | `medical-document-handler.go:182`; `exam-order-handler.go:850` |
| Gotenberg/PDF | `pdfrender.Render` (`documentRenderer()`) | `routes/documents.go`; `core/pdfrender/pdfrender.go:122` |
| Citas/Agenda | marca cita `completed` al editar consulta; lee doctor y signos vitales de la cita | `record-handler.go:277-279`; `:164-170` |
| Tenants/UISettings | interruptor de IA del tenant | `features/ai/services/summary.go:132` |
| Backoffice | ajustes de IA y cuotas (proveedor, presupuesto) | `features/ai/handlers/backoffice-ai-handler.go:32,40,95` |
| WhatsApp | solo enlace `wa.me` desde el navegador (receta, orden); **no** Cloud API | `web/sections/views/clinical/view-medical-record.tsx:72`; `web/components/features/exam-orders/exam-order-actions.tsx:145` |
| Facturación/SRI | ninguna llamada | n/a |

**Entradas (otros llaman a clínico):**

| Origen | Qué | Dónde |
|---|---|---|
| Agenda (UI) | panel de seguimientos pendientes (`?pending_follow_up=true`) | `web/components/features/appointments/pending-follow-ups-panel.tsx`; `pendingFollowUps` en `patient-follow-up.go` |
| Agenda/Dashboard (UI) | "atender" cita -> crear consulta con `appointment_id` | `web/sections/dashboard/today-agenda.tsx:222` |
| Lista de espera / disponibilidad | leen `Appointment`/`Patient` | `features/waitlist/services/*.go`; `features/agenda/services/slots.go` |
| Portal del paciente | lista y descarga resultados revisados, recetas, informes y certificados firmados | `features/portal/handlers/patient-handler.go:170-232,275-330` |
| Portal (alta de pacientes) | crea/actualiza `Patient` con consentimiento `portal` | `features/portal/services/new-patients.go:145-184` |
| Alta de tenant (usuarios, backoffice, migración) | siembra catálogo de exámenes | `features/users/handlers/user-handler.go:481`; `backoffice-company-handler.go:109`; `seed_exam_catalog.go:25` |
| Auditoría | lee `Patient` para resolver nombres | `features/audit/handlers/audit-handler.go:198` |
| Tenants (público) | citas públicas | `features/tenants/handlers/tenant-handler.go:386` |
| Settings (web) | catálogo de plantillas incluye documentos de facturación/caja/reportes | `routes/documents.go` |

---

## Divergencias con specs/ADRs

| Spec/ADR | Dice | Código |
|---|---|---|
| Spec exámenes `2026-10-02-exam-orders-design.md` (Fuera de alcance v1) | Los resultados no se envían al paciente; sin portal | El portal ya publica resultados **revisados** (`features/portal/handlers/patient-handler.go:170`). La revisión pasó a significar publicación; ni el spec ni CONTEXT.md (`Revisión`) lo dicen |
| Spec exámenes (Revisión) | Se notifica "al médico que emitió la orden" | Se notifica a `OrderedByID` (usuario creador), no a `DoctorID` (`exam-order-results.go:274`; `models/exam-order.go` distingue ambos) |
| Spec exámenes (Envío) | Email y WhatsApp "mismo mecanismo que recetas" | WhatsApp es un enlace `wa.me` con texto sin PDF ni control de consentimiento (`exam-order-whatsapp.ts`) |
| Spec adjuntos | Subir "varios archivos a la vez" en una petición, devolver adjuntos creados | El endpoint acepta un solo `file` por petición (`patient-attachment-handler.go:126`, `attachment-upload.go:41`); *(el cliente puede iterar: inferido)* |
| Spec adjuntos | Historia clínica exportada lista los adjuntos no borrados | No se encontró ruta de exportación de historia (permiso `DOWNLOAD_PATIENT_REPORT` sin uso, ver Hallazgos) |
| Spec adjuntos | "Borrado físico y purga fuera de alcance" | Consistente; los borrados siguen sumando a la cuota (`attachment-upload.go:86`) y no hay purga: la cuota solo baja con acción manual de plan |
| Spec exámenes (Estados) | Orden anulada "sigue visible" | Consistente (`VoidExamOrder`); pero `review` y `close` no se bloquean del todo (ver Hallazgos) |
| CONTEXT.md `Documento imprimible` | "Un documento firmado no se vuelve a generar al cambiar la plantilla" | Consistente para firmados; informes/certificados/órdenes **sin firmar** se re-renderizan en cada descarga con la plantilla vigente (`storedOrRendered`, `document-signing.go:91`) |
| Comentario `permission-data.go:355` | "scribe: declarado, aún sin ruta" | La ruta `POST /ai/scribe` ya existe (`routes/ai_routes.go:42`); comentario obsoleto |
| ADR 0002 (tenantdb) | handlers con `tenantdb.For` | Cumplido en clínico; excepción: `ICD10Handler.Search` usa `h.db` sin ligar (`icd10-handler.go:29`), válido porque `cie10_codes` es global *(inferido: tabla sin `tenant_id`)* |

---

## Hallazgos

| # | Sev. | Descripción | Ref. |
|---|---|---|---|
| 1 | alta | La **revisión** de un examen es irreversible (sin "deshacer") y publica el resultado al paciente en el portal; además bloquea el borrado del adjunto (409). Una revisión por error o un archivo equivocado ya revisado no se pueden retirar. Spec y glosario no documentan el efecto sobre el portal | `exam-order-results.go:337-368`; `features/portal/handlers/patient-handler.go:170-232` |
| 2 | media | Crear una consulta con `appointment_id` **no** marca la cita `completed`; solo `UpdateMedicalRecord` lo hace. Flujo "atender desde agenda" deja la cita sin cerrar hasta editar la consulta o cambiar el estado a mano | `record-handler.go:154-246` vs `:277-279`; `web/sections/dashboard/today-agenda.tsx:222` |
| 3 | media | Notificación "resultados subidos" va a `OrderedByID` (quien creó), no al doctor de la orden (`DoctorID`); si un admin emite la orden a nombre de un doctor, este no se entera. La pestaña "Por revisar" por defecto filtra `ordered_by=me` y tampoco la mostraría | `exam-order-results.go:263-285`; `exam-order-handler.go:351-372` |
| 4 | media | `ReviewExamResults` no comprueba que la orden esté anulada (los demás endpoints de escritura sí); se puede revisar una orden anulada | `exam-order-results.go:337-368` (contraste `exam-order-handler.go:700-702`) |
| 5 | media | `UpdateMedicalRecord` no permite editar signos vitales (DTO sin campo) y las rutas `PUT/GET /records/:id/vital-signs` no tienen llamador web: signos de una consulta creada no son corregibles desde la UI | `dto/record-dto.go:56-71`; `routes/clinical_routes.go:135-136`; `web/api/clinical-service.ts` (solo rutas de cita) |
| 6 | media | Editar una consulta `first` no re-sincroniza APP/APF/APQX/alergias/diagnóstico al paciente (solo se hace al crear) | `record-handler.go:242` vs `:248-405` |
| 7 | media | La notificación de borrador viejo enlaza a la lista de consultas (`/clinical/medical-records/{id}`), no a la pantalla de crear donde está el diálogo "retomar borrador"; el flujo no cierra con un clic | `clinical/workers/stale-draft-scheduler.go` (ActionURL); `web/routes/routes.tsx:227,239` |
| 8 | media | SOAP y receta en `UpdateMedicalRecord` ignoran campos vacíos: no se puede borrar un texto ya guardado | `record-handler.go:357-394` |
| 9 | media | `GET /patients/:id/reports|certificates` exige `CREATE_MEDICAL_REPORT/CERTIFICATE`; la ruta web `medical-documents` no tiene `CheckPermission` (solo `READ_PATIENT` del padre), por lo que recepcionista/contador entran a la pantalla y ven errores 403 | `routes/clinical_routes.go:58,60`; `web/routes/routes.tsx:298-301` |
| 10 | media | Email de informe/certificado/orden: destinatario libre, sin auditoría de la divulgación (los `download` sí auditan) y asunto/título hardcodeados en español | `medical-document-handler.go:182-214`; `exam-order-handler.go:850-880` |
| 11 | media | Compartir por WhatsApp (receta/orden) es un enlace `wa.me` con texto: no adjunta el PDF, no consulta el consentimiento `whatsapp_opt_in` y no pasa por el canal WhatsApp de la clínica | `web/lib/exam-order-whatsapp.ts`; `view-medical-record.tsx:53-72` |
| 12 | baja | Permiso `DOWNLOAD_PATIENT_REPORT` definido y asignado a doctor pero ningún route lo usa; "historia exportada" del spec de adjuntos no existe | `features/users/data/role-data.go:25` (sin uso en `routes/`) |
| 13 | baja | Sin restauración de pacientes borrados (soft delete masivo solo admin); el borrado no avisa de consultas/citas asociadas | `patient-handler.go:332-370`; `routes/clinical_routes.go:56` |
| 14 | baja | Rutas ICD-10/ICD-11 sin `RequirePermission`: cualquier usuario autenticado del tenant, incluso sin módulo clínico en el plan, puede consultarlas (ICD-11 llama a API externa) | `routes/clinical_routes.go:40-41` |
| 15 | baja | `UpdateMedicalRecord` devuelve 500 (no 404) si la consulta no existe; el error al marcar la cita `completed` y al actualizar doctor de la receta se ignora | `record-handler.go:257-261,279,336` |
| 16 | baja | Los adjuntos borrados siguen contando contra la cuota y no hay purga, por lo que una clínica puede quedar bloqueada (403 `plan.limit.storage`) aun borrando archivos | `attachment-upload.go:86-110` |
| 17 | baja | Comentario obsoleto sobre el escriba "sin ruta" | `features/permissions/data/permission-data.go:355` |
| 18 | baja | `pending_follow_up` fija `limit=1000` y no pagina: clínicas con más pendientes truncan la lista del panel de agenda | `maxPendingFollowUps` en `patient-follow-up.go` |
| 19 | baja | Informes/certificados/orden sin firma se re-renderizan en cada descarga con la plantilla actual: el mismo documento puede verse distinto con el tiempo hasta firmarse (consistente con el glosario pero no obvio para el usuario) | `document-signing.go:91-96` |

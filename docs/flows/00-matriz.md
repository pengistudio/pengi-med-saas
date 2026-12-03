# Matriz de consistencia transversal (API / web / portal / backoffice)

Generada el 2026-12-02 de forma mecánica (scripts de parseo sobre `apps/api/routes/*.go`, servicios `src/api` de las 3 apps, `routes.tsx`, `nav-config.ts`, `constants.ts`, `permission-data.go`). Solo lectura: no se modificó código.

## 0. Método y límites

- **Rutas Go**: 378 (369 parseadas de `apps/api/routes/*.go` + 8 que registra `PatientAttachmentHandler.Mount` en `features/clinical/handlers/patient-attachment-handler.go:65-72` + `POST /webhooks/dlocal` en `routes/index.go:33`). El conteo coincide con el número de llamadas `.GET/.POST/.PUT/.PATCH/.DELETE("` por archivo.
- **Llamadas frontend**: 376 (web 278, backoffice 70, portal 27, shared 1) extraídas de `X.get|post|put|patch|delete|postForm|putForm(` en `apps/*/src` y `packages/shared/src`. URLs dinámicas resueltas a mano: `/billing/${path}/${id}/ride|xml|email` (3 tipos SRI), `/reports/${kind}` (4 tipos), `agenda-service.ts` (scope `me`/`:id`/`clinic`), portal `download(url)` (4 URLs), adjuntos `base(patientId)`, y `resource<T>` del backoffice (7 recursos × list/get/create/update/remove, `backoffice/src/lib/resource/http-resource.ts:17-24`).
- Notación de permiso: `X` = `RequirePermission` (rol y plan); `ROL:X` = `RequireRolePermission` (solo rol); `ANY(a/b)` = `RequireAnyPermission`; `A + B` = ambos. Sin permiso: `(solo auth)`, `(pública)`, `(bo-auth)`, `(portal-sesion)`. Abreviaturas de llamador: `w/` = `apps/web/src/api/`, `p/` = `apps/portal/src/api/`, `b/` = `apps/backoffice/src/api/`; `*` = vía `resource<T>`. `L` = línea de registro de la ruta en el archivo del encabezado (carpeta `apps/api/routes/` salvo indicación).
- Límite: "llamador" significa que existe una función de servicio que llama la ruta, no que la UI la use. La comparación de permisos por página (check 2) sigue imports transitivos (heurístico) y los casos reportados se verificaron a mano en el código.

## Resumen en cifras

| Verificación | Resultado |
|---|---|
| Llamadas frontend sin ruta backend (rotas) | 0 de 376 |
| Desajuste de método (misma ruta, otro verbo) | 0 |
| Rutas backend sin llamador FE | 12 (6 legítimas externas, 6 huérfanas reales) |
| Permisos: Go vs TS | 54 = 54, idénticos byte a byte; 0 solo-Go, 0 solo-TS; nombre de constante = `PERMISSION_<ID>` en las 54 |
| Permisos sin ningún chequeo (backend ni web) | 4 (`CREATE_TEAM`, `UPDATE_TEAM`, `DELETE_TEAM`, `DOWNLOAD_PATIENT_REPORT`) |
| IDs que usan las rutas y no existen en el catálogo | 0 |
| Claves `EnabledFeatures` TS vs struct Go | 9 = 9, coinciden |
| Items de nav a ruta inexistente | 0 |

## Check 1. Rutas API vs llamadas frontend

### 1.a Rutas backend con su llamador (columna `Llamador FE`; `—` = huérfana)

##### reports-routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /reports/revenue | READ_REPORTS | 27 | w/reports-service.ts:159 |
| GET | /reports/receivables | READ_REPORTS | 28 | w/reports-service.ts:166 |
| GET | /reports/appointments | READ_REPORTS | 29 | w/reports-service.ts:173 |
| GET | /reports/clinical | READ_REPORTS | 30 | w/reports-service.ts:180 |

##### document_template_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /document-templates | MANAGE_DOCUMENT_TEMPLATES | 29 | w/document-template-service.ts:23 |
| GET | /document-templates/:doc/default | MANAGE_DOCUMENT_TEMPLATES | 30 | w/document-template-service.ts:30 |
| GET | /document-templates/:doc/custom | MANAGE_DOCUMENT_TEMPLATES | 31 | w/document-template-service.ts:38 |
| PUT | /document-templates/:doc | MANAGE_DOCUMENT_TEMPLATES | 32 | w/document-template-service.ts:50 |
| DELETE | /document-templates/:doc | MANAGE_DOCUMENT_TEMPLATES | 33 | w/document-template-service.ts:61 |
| POST | /document-templates/:doc/preview | MANAGE_DOCUMENT_TEMPLATES | 34 | w/document-template-service.ts:70 |

##### clinical_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /clinical/icd11/search | (solo auth) | 40 | w/clinical-service.ts:663 |
| GET | /clinical/icd10/search | (solo auth) | 41 | w/clinical-service.ts:672 |
| POST | /clinical/patients | CREATE_PATIENT | 48 | w/clinical-service.ts:308 |
| PUT | /clinical/patients/:id | UPDATE_PATIENT | 49 | w/clinical-service.ts:326 |
| POST | /clinical/patients/whatsapp-opt-in | UPDATE_PATIENT | 50 | w/clinical-service.ts:131 |
| PUT | /clinical/patients/:id/critical | UPDATE_PATIENT | 51 | w/clinical-service.ts:496 |
| PUT | /clinical/patients/:id/critical-revert | UPDATE_PATIENT | 52 | w/clinical-service.ts:516 |
| PUT | /clinical/patients/:id/follow-up | UPDATE_PATIENT | 53 | w/clinical-service.ts:507 |
| GET | /clinical/patients/follow-up | READ_PATIENT | 54 | w/clinical-service.ts:101 |
| GET | /clinical/patients/:id | READ_PATIENT | 55 | w/clinical-service.ts:317 |
| POST | /clinical/patients/delete-multiple | DELETE_PATIENT | 56 | w/clinical-service.ts:111 |
| POST | /clinical/patients/:id/reports | CREATE_MEDICAL_REPORT | 57 | w/clinical-service.ts:220 |
| GET | /clinical/patients/:id/reports | CREATE_MEDICAL_REPORT | 58 | w/clinical-service.ts:197 |
| POST | /clinical/patients/:id/certificates | CREATE_MEDICAL_CERTIFICATE | 59 | w/clinical-service.ts:258 |
| GET | /clinical/patients/:id/certificates | CREATE_MEDICAL_CERTIFICATE | 60 | w/clinical-service.ts:206 |
| GET | /clinical/reports/:id/download | CREATE_MEDICAL_REPORT | 67 | w/clinical-service.ts:230 |
| POST | /clinical/reports/:id/email | CREATE_MEDICAL_REPORT | 68 | w/clinical-service.ts:240 |
| POST | /clinical/reports/:id/sign | CREATE_MEDICAL_REPORT + SIGN_MEDICAL_DOCUMENT | 69 | w/signature-service.ts:51 |
| GET | /clinical/certificates/:id/download | CREATE_MEDICAL_CERTIFICATE | 70 | w/clinical-service.ts:268 |
| POST | /clinical/certificates/:id/email | CREATE_MEDICAL_CERTIFICATE | 71 | w/clinical-service.ts:278 |
| POST | /clinical/certificates/:id/sign | CREATE_MEDICAL_CERTIFICATE + SIGN_MEDICAL_DOCUMENT | 72 | w/signature-service.ts:60 |
| POST | /clinical/records | CREATE_MEDICAL_RECORD | 77 | w/clinical-service.ts:568 |
| PUT | /clinical/records/:id | UPDATE_MEDICAL_RECORD | 78 | w/clinical-service.ts:631 |
| GET | /clinical/records/patient/:id | READ_MEDICAL_RECORD | 79 | w/clinical-service.ts:435 |
| DELETE | /clinical/records/:id | DELETE_MEDICAL_RECORD | 81 | w/clinical-service.ts:453 |
| POST | /clinical/records/bulk-delete | DELETE_MEDICAL_RECORD | 82 | w/clinical-service.ts:463 |
| GET | /clinical/records/patient/:id/deleted | DELETE_MEDICAL_RECORD | 83 | w/clinical-service.ts:472 |
| POST | /clinical/records/:id/restore | DELETE_MEDICAL_RECORD | 84 | w/clinical-service.ts:480 |
| GET | /clinical/records/:id | READ_MEDICAL_RECORD | 85 | w/clinical-service.ts:488 |
| PUT | /clinical/records/:id/prescription | UPDATE_PRESCRIPTION | 86 | w/clinical-service.ts:650 |
| GET | /clinical/records/:id/prescription/download | UPDATE_PRESCRIPTION | 87 | w/clinical-service.ts:872 |
| POST | /clinical/records/:id/prescription/sign | UPDATE_PRESCRIPTION + SIGN_MEDICAL_DOCUMENT | 88 | w/signature-service.ts:69 |
| GET | /clinical/records/draft/:patient_id | READ_MEDICAL_RECORD | 90 | w/clinical-service.ts:584 |
| PUT | /clinical/records/draft/:patient_id | CREATE_MEDICAL_RECORD | 91 | w/clinical-service.ts:594 |
| DELETE | /clinical/records/draft/:patient_id | CREATE_MEDICAL_RECORD | 92 | w/clinical-service.ts:604 |
| GET | /clinical/exam-catalog | READ_EXAM_ORDER | 96 | w/exam-order-service.ts:182 |
| POST | /clinical/exam-catalog | MANAGE_EXAM_CATALOG | 97 | w/exam-order-service.ts:189 |
| POST | /clinical/exam-catalog/restore-defaults | MANAGE_EXAM_CATALOG | 98 | w/exam-order-service.ts:217 |
| PUT | /clinical/exam-catalog/:id | MANAGE_EXAM_CATALOG | 99 | w/exam-order-service.ts:198 |
| DELETE | /clinical/exam-catalog/:id | MANAGE_EXAM_CATALOG | 100 | w/exam-order-service.ts:205 |
| GET | /clinical/exam-profiles | READ_EXAM_ORDER | 101 | w/exam-order-service.ts:231 |
| POST | /clinical/exam-profiles | MANAGE_EXAM_CATALOG | 102 | w/exam-order-service.ts:240 |
| PUT | /clinical/exam-profiles/:id | MANAGE_EXAM_CATALOG | 103 | w/exam-order-service.ts:249 |
| DELETE | /clinical/exam-profiles/:id | MANAGE_EXAM_CATALOG | 104 | w/exam-order-service.ts:255 |
| GET | /clinical/exam-orders | READ_EXAM_ORDER | 109 | w/exam-order-service.ts:265 |
| GET | /clinical/exam-orders/:id | READ_EXAM_ORDER | 110 | w/exam-order-service.ts:289 |
| GET | /clinical/exam-orders/:id/download | READ_EXAM_ORDER | 111 | w/exam-order-service.ts:326 |
| POST | /clinical/exam-orders | CREATE_EXAM_ORDER | 112 | w/exam-order-service.ts:294 |
| PUT | /clinical/exam-orders/:id | CREATE_EXAM_ORDER | 113 | w/exam-order-service.ts:303 |
| POST | /clinical/exam-orders/:id/void | CREATE_EXAM_ORDER | 114 | w/exam-order-service.ts:309 |
| POST | /clinical/exam-orders/:id/close | CREATE_EXAM_ORDER | 115 | w/exam-order-service.ts:317 |
| POST | /clinical/exam-orders/:id/email | CREATE_EXAM_ORDER | 116 | w/exam-order-service.ts:332 |
| POST | /clinical/exam-orders/:id/sign | CREATE_EXAM_ORDER + SIGN_MEDICAL_DOCUMENT | 117 | w/exam-order-service.ts:339 |
| POST | /clinical/exam-orders/:id/results | UPLOAD_EXAM_RESULTS | 120 | w/exam-order-service.ts:381 |
| DELETE | /clinical/exam-orders/:id/results/:attachmentId | UPLOAD_EXAM_RESULTS + DELETE_PATIENT_ATTACHMENT | 121 | w/exam-order-service.ts:401 |
| POST | /clinical/exam-orders/:id/review | REVIEW_EXAM_RESULTS | 122 | w/exam-order-service.ts:408 |
| PUT | /clinical/records/:id/vital-signs | ANY(UPDATE_MEDICAL_RECORD/RECORD_VITAL_SIGNS) | 135 | **—** |
| GET | /clinical/records/:id/vital-signs | ANY(READ_MEDICAL_RECORD/RECORD_VITAL_SIGNS) | 136 | **—** |
| PUT | /clinical/appointments/:id/vital-signs | RECORD_VITAL_SIGNS | 145 | w/clinical-service.ts:800 |
| GET | /clinical/appointments/:id/vital-signs | ANY(RECORD_VITAL_SIGNS/READ_MEDICAL_RECORD) | 146 | w/clinical-service.ts:791 |
| GET | /clinical/appointments | READ_APPOINTMENT | 154 | w/clinical-service.ts:704 |
| GET | /clinical/appointments/today | READ_APPOINTMENT | 155 | w/clinical-service.ts:771 |
| GET | /clinical/appointments/:id | READ_APPOINTMENT | 156 | **—** |
| GET | /clinical/appointments/patient/:id | READ_APPOINTMENT | 157 | w/clinical-service.ts:714 |
| GET | /clinical/appointments/patient/:id/no-shows | READ_APPOINTMENT | 158 | w/clinical-service.ts:751 |
| POST | /clinical/appointments | MANAGE_APPOINTMENT | 159 | w/clinical-service.ts:723 |
| PUT | /clinical/appointments/:id | MANAGE_APPOINTMENT | 160 | w/clinical-service.ts:733 |
| PUT | /clinical/appointments/:id/status | MANAGE_APPOINTMENT | 161 | w/clinical-service.ts:761 |
| DELETE | /clinical/appointments/:id | MANAGE_APPOINTMENT | 162 | w/clinical-service.ts:809 |

##### features/clinical/handlers/patient-attachment-handler.go (montado desde clinical_routes.go:63)
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| POST | /clinical/patients/:id/attachments | UPLOAD_PATIENT_ATTACHMENT | 65 | w/patient-attachment-service.ts:132 |
| PUT | /clinical/patients/:id/attachments/:attachment_id | UPLOAD_PATIENT_ATTACHMENT | 66 | w/patient-attachment-service.ts:159 |
| GET | /clinical/patients/:id/attachments | READ_PATIENT_ATTACHMENT | 67 | w/patient-attachment-service.ts:108 |
| GET | /clinical/patients/:id/attachments/:attachment_id/download | READ_PATIENT_ATTACHMENT | 68 | w/patient-attachment-service.ts:186 |
| GET | /clinical/patients/:id/attachments/:attachment_id/view | READ_PATIENT_ATTACHMENT | 69 | w/patient-attachment-service.ts:196 |
| DELETE | /clinical/patients/:id/attachments/:attachment_id | DELETE_PATIENT_ATTACHMENT | 70 | w/patient-attachment-service.ts:207 |
| GET | /clinical/patients/:id/attachments-deleted | DELETE_PATIENT_ATTACHMENT | 71 | w/patient-attachment-service.ts:216 |
| POST | /clinical/patients/:id/attachments/:attachment_id/restore | DELETE_PATIENT_ATTACHMENT | 72 | w/patient-attachment-service.ts:225 |

##### backoffice_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /backoffice/permissions | (bo-auth) | 36 | b/permission-service.ts:14 |
| GET | /backoffice/dashboard | (bo-auth) | 37 | b/dashboard-service.ts:31 |
| GET | /backoffice/audit-logs | (bo-auth) | 38 | b/audit-service.ts:31 |
| GET | /backoffice/users | (bo-auth) | 43 | b/user-service.ts* |
| GET | /backoffice/users/:id | (bo-auth) | 44 | b/user-service.ts* |
| POST | /backoffice/users | (bo-auth) | 45 | b/user-service.ts* |
| PUT | /backoffice/users/:id | (bo-auth) | 46 | b/user-service.ts* |
| DELETE | /backoffice/users/:id | (bo-auth) | 47 | b/user-service.ts* |
| POST | /backoffice/users/:id/2fa/reset | (bo-auth) | 49 | b/user-service.ts:36 |
| POST | /backoffice/users/:id/passkeys/reset | (bo-auth) | 50 | b/user-service.ts:45 |
| GET | /backoffice/me/2fa | (bo-auth) | 56 | b/two-factor-service.ts:20 |
| POST | /backoffice/me/2fa/setup | (bo-auth) | 57 | b/two-factor-service.ts:25 |
| POST | /backoffice/me/2fa/enable | (bo-auth) | 58 | b/two-factor-service.ts:34 |
| POST | /backoffice/me/2fa/disable | (bo-auth) | 59 | b/two-factor-service.ts:47 |
| POST | /backoffice/me/2fa/recovery-codes | (bo-auth) | 60 | b/two-factor-service.ts:57 |
| GET | /backoffice/me/passkeys | (bo-auth) | 61 | b/passkey-service.ts:20 |
| POST | /backoffice/me/passkeys/register/begin | (bo-auth) | 62 | b/passkey-service.ts:29 |
| POST | /backoffice/me/passkeys/register/finish | (bo-auth) | 63 | b/passkey-service.ts:40 |
| DELETE | /backoffice/me/passkeys/:id | (bo-auth) | 64 | b/passkey-service.ts:49 |
| POST | /backoffice/auth/login | (pública, rate-limit) | 70 | backoffice/src/lib/session/index.ts:45 |
| POST | /backoffice/auth/login/2fa | (pública, rate-limit) | 71 | b/auth-service.ts:53 |
| POST | /backoffice/auth/passkey/begin | (pública, rate-limit) | 72 | b/auth-service.ts:107 |
| POST | /backoffice/auth/passkey/login | (pública, rate-limit) | 73 | b/auth-service.ts:117 |
| POST | /backoffice/auth/enroll/totp/begin | (pública, rate-limit) | 76 | b/auth-service.ts:62 |
| POST | /backoffice/auth/enroll/totp/finish | (pública, rate-limit) | 77 | b/auth-service.ts:72 |
| POST | /backoffice/auth/enroll/passkey/begin | (pública, rate-limit) | 78 | b/auth-service.ts:81 |
| POST | /backoffice/auth/enroll/passkey/finish | (pública, rate-limit) | 79 | b/auth-service.ts:93 |
| POST | /backoffice/auth/refresh | (pública, rate-limit) | 80 | backoffice/src/lib/session/index.ts:54 |
| POST | /backoffice/auth/logout | (pública, rate-limit) | 81 | backoffice/src/lib/session/index.ts:62 |
| GET | /backoffice/companies | (bo-auth) | 86 | b/company-service.ts* |
| GET | /backoffice/companies/:id | (bo-auth) | 87 | b/company-service.ts* |
| POST | /backoffice/companies | (bo-auth) | 88 | b/company-service.ts* |
| POST | /backoffice/companies/register-token | (bo-auth) | 89 | b/company-service.ts:66 |
| PUT | /backoffice/companies/:id | (bo-auth) | 90 | b/company-service.ts* |
| DELETE | /backoffice/companies/:id | (bo-auth) | 91 | b/company-service.ts* |
| GET | /backoffice/companies/:id/signup-token | (bo-auth) | 92 | b/company-service.ts:57 |
| GET | /backoffice/companies/:id/users | (bo-auth) | 93 | b/company-service.ts:99 |
| PUT | /backoffice/companies/:id/users/:user_id | (bo-auth) | 94 | b/company-service.ts:110 |
| GET | /backoffice/companies/:id/users/:user_id/password-reset-link | (bo-auth) | 95 | b/company-service.ts:177 |
| POST | /backoffice/companies/:id/users/:user_id/unlock | (bo-auth) | 96 | b/company-service.ts:121 |
| POST | /backoffice/companies/:id/users/:user_id/2fa/reset | (bo-auth) | 97 | b/company-service.ts:133 |
| POST | /backoffice/companies/:id/users/:user_id/passkeys/reset | (bo-auth) | 98 | b/company-service.ts:145 |
| DELETE | /backoffice/companies/:id/users/:user_id | (bo-auth) | 99 | b/company-service.ts:167 |
| GET | /backoffice/announcements | (bo-auth) | 104 | b/announcement-service.ts* |
| POST | /backoffice/announcements | (bo-auth) | 105 | b/announcement-service.ts* |
| POST | /backoffice/announcements/:id/cancel | (bo-auth) | 106 | b/announcement-service.ts:60 |
| GET | /backoffice/ai/settings | (bo-auth) | 113 | b/ai-service.ts:65 |
| PUT | /backoffice/ai/settings | (bo-auth) | 114 | b/ai-service.ts:72 |
| GET | /backoffice/ai/usage | (bo-auth) | 115 | b/ai-service.ts:82 |
| GET | /backoffice/roles | (bo-auth) | 120 | b/role-service.ts*, b/company-service.ts:153 |
| GET | /backoffice/roles/:id | (bo-auth) | 121 | b/role-service.ts* |
| POST | /backoffice/roles | (bo-auth) | 122 | b/role-service.ts* |
| PUT | /backoffice/roles/:id | (bo-auth) | 123 | b/role-service.ts* |
| DELETE | /backoffice/roles/:id | (bo-auth) | 124 | b/role-service.ts* |
| GET | /backoffice/features | (bo-auth) | 129 | b/feature-service.ts* |
| GET | /backoffice/features/:id | (bo-auth) | 130 | b/feature-service.ts* |
| POST | /backoffice/features | (bo-auth) | 131 | b/feature-service.ts* |
| PUT | /backoffice/features/:id | (bo-auth) | 132 | b/feature-service.ts* |
| DELETE | /backoffice/features/:id | (bo-auth) | 133 | b/feature-service.ts* |
| GET | /backoffice/plans | (bo-auth) | 138 | b/plan-service.ts* |
| GET | /backoffice/plans/:id | (bo-auth) | 139 | b/plan-service.ts* |
| POST | /backoffice/plans | (bo-auth) | 140 | b/plan-service.ts* |
| PUT | /backoffice/plans/:id | (bo-auth) | 141 | b/plan-service.ts* |
| DELETE | /backoffice/plans/:id | (bo-auth) | 142 | b/plan-service.ts* |
| POST | /backoffice/payments/generate | (bo-auth) | 148 | **—** |
| GET | /backoffice/payments | (bo-auth) | 149 | **—** |
| GET | /backoffice/subscriptions | (bo-auth) | 154 | b/subscription-service.ts* |
| GET | /backoffice/subscriptions/:id | (bo-auth) | 155 | b/subscription-service.ts* |
| POST | /backoffice/subscriptions | (bo-auth) | 156 | b/subscription-service.ts* |
| PUT | /backoffice/subscriptions/:id | (bo-auth) | 157 | b/subscription-service.ts* |
| DELETE | /backoffice/subscriptions/:id | (bo-auth) | 158 | b/subscription-service.ts* |

##### audit_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /audit/logs | READ_AUDIT_LOG | 21 | w/audit-service.ts:72 |
| GET | /audit/users | READ_AUDIT_LOG | 22 | w/audit-service.ts:81 |

##### kanban-routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /kanban/tasks | READ_KANBAN | 27 | w/kanban-service.ts:14 |
| POST | /kanban/tasks | CREATE_KANBAN | 30 | w/kanban-service.ts:22 |
| PUT | /kanban/tasks/:id | UPDATE_KANBAN | 33 | w/kanban-service.ts:32 |
| PUT | /kanban/tasks/:id/move | UPDATE_KANBAN | 36 | w/kanban-service.ts:42 |
| DELETE | /kanban/tasks/:id | DELETE_KANBAN | 39 | w/kanban-service.ts:50 |

##### tenant-routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /tenants/display-token | ROL:MANAGE_TEAM_MEMBERS | 29 | w/clinical-service.ts:825 |
| POST | /tenants/display-token | ROL:MANAGE_TEAM_MEMBERS | 30 | w/clinical-service.ts:843 |
| GET | /tenants/display-token/qr | ROL:MANAGE_TEAM_MEMBERS | 32 | w/clinical-service.ts:832 |
| GET | /public/appointments/today | (pública, rate-limit) | 38 | w/clinical-service.ts:863 |
| PUT | /tenants/sri/signature | MANAGE_SRI_SETTINGS | 48 | w/tenant-service.ts:11 |
| GET | /tenants/sri/status | (solo auth) | 49 | w/tenant-service.ts:50 |
| PUT | /tenants/logo | ROL:MANAGE_CLINIC_BRANDING | 52 | w/tenant-service.ts:21 |
| GET | /tenants/logo | (solo auth) | 53 | w/tenant-service.ts:28 |
| PUT | /tenants/sri/info | MANAGE_SRI_SETTINGS | 54 | w/tenant-service.ts:68 |
| GET | /tenants/settings | (solo auth) | 55 | w/settings-service.ts:80 |
| PUT | /tenants/settings | ROL:MANAGE_CLINIC_SETTINGS | 58 | w/settings-service.ts:107 |
| PUT | /tenants/security | ROL:MANAGE_CLINIC_SETTINGS | 62 | w/settings-service.ts:98 |

##### signature_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /signatures/me | SIGN_MEDICAL_DOCUMENT | 21 | w/signature-service.ts:25 |
| PUT | /signatures/me | SIGN_MEDICAL_DOCUMENT | 22 | w/signature-service.ts:34 |
| DELETE | /signatures/me | SIGN_MEDICAL_DOCUMENT | 23 | w/signature-service.ts:43 |

##### contact_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| POST | /contact | (pública) | 14 | externo: apps/landing/src/components/ContactForm.astro:110 |

##### billing-routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| POST | /billing/invoices | CREATE_BILLING | 29 | w/billing-service.ts:224 |
| GET | /billing/invoices | READ_BILLING | 30 | w/billing-service.ts:215 |
| DELETE | /billing/invoices/:id | DELETE_BILLING | 31 | w/billing-service.ts:233 |
| POST | /billing/catalog-items | CREATE_BILLING | 34 | w/billing-service.ts:451 |
| GET | /billing/catalog-items | READ_BILLING | 35 | w/billing-service.ts:434 |
| GET | /billing/catalog-items/:id | READ_BILLING | 36 | w/billing-service.ts:443 |
| PUT | /billing/catalog-items/:id | UPDATE_BILLING | 37 | w/billing-service.ts:461 |
| DELETE | /billing/catalog-items/:id | DELETE_BILLING | 38 | w/billing-service.ts:474 |
| POST | /billing/customers | CREATE_BILLING | 41 | w/billing-service.ts:521 |
| GET | /billing/customers | READ_BILLING | 42 | w/billing-service.ts:504 |
| GET | /billing/customers/:id | READ_BILLING | 43 | w/billing-service.ts:513 |
| PUT | /billing/customers/:id | UPDATE_BILLING | 44 | w/billing-service.ts:531 |
| DELETE | /billing/customers/:id | DELETE_BILLING | 45 | w/billing-service.ts:540 |
| POST | /billing/invoices/:id/sri/process | MANAGE_SRI_SETTINGS | 48 | w/billing-service.ts:242 |
| POST | /billing/invoices/sri/process-batch | MANAGE_SRI_SETTINGS | 49 | w/billing-service.ts:255 |
| GET | /billing/invoices/:id/ride | READ_BILLING | 50 | w/billing-service.ts:270,285 |
| GET | /billing/invoices/:id/xml | READ_BILLING | 51 | w/billing-service.ts:285 |
| POST | /billing/invoices/:id/email | UPDATE_BILLING | 52 | w/billing-service.ts:317 |
| POST | /billing/credit-notes | CREATE_BILLING | 55 | w/billing-service.ts:357 |
| GET | /billing/credit-notes | READ_BILLING | 56 | w/billing-service.ts:348 |
| POST | /billing/credit-notes/:id/sri/process | MANAGE_SRI_SETTINGS | 57 | w/billing-service.ts:366 |
| GET | /billing/credit-notes/:id/ride | READ_BILLING | 58 | w/billing-service.ts:285 |
| GET | /billing/credit-notes/:id/xml | READ_BILLING | 59 | w/billing-service.ts:285 |
| POST | /billing/credit-notes/:id/email | UPDATE_BILLING | 60 | w/billing-service.ts:317 |
| POST | /billing/debit-notes | CREATE_BILLING | 63 | w/billing-service.ts:401 |
| GET | /billing/debit-notes | READ_BILLING | 64 | w/billing-service.ts:392 |
| POST | /billing/debit-notes/:id/sri/process | MANAGE_SRI_SETTINGS | 65 | w/billing-service.ts:410 |
| GET | /billing/debit-notes/:id/ride | READ_BILLING | 66 | w/billing-service.ts:285 |
| GET | /billing/debit-notes/:id/xml | READ_BILLING | 67 | w/billing-service.ts:285 |
| POST | /billing/debit-notes/:id/email | UPDATE_BILLING | 68 | w/billing-service.ts:317 |

##### user_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /users/environments | (solo auth) | 30 | w/user-service.ts:10 |
| GET | /users/me/environments | (solo auth) | 33 | w/user-service.ts:19 |
| POST | /users/change-password | (solo auth, rate-limit) | 34 | w/auth-service.ts:53 |
| GET | /users/profile | (solo auth) | 35 | w/user-service.ts:58 |
| PUT | /users/profile | (solo auth) | 36 | w/user-service.ts:68 |
| GET | /users/me/2fa | (solo auth) | 41 | w/two-factor-service.ts:32 |
| POST | /users/me/2fa/setup | (solo auth, rate-limit) | 42 | w/two-factor-service.ts:40 |
| POST | /users/me/2fa/enable | (solo auth, rate-limit) | 43 | w/two-factor-service.ts:55 |
| POST | /users/me/2fa/disable | (solo auth, rate-limit) | 44 | w/two-factor-service.ts:70 |
| POST | /users/me/2fa/recovery-codes | (solo auth, rate-limit) | 45 | w/two-factor-service.ts:81 |
| GET | /users/me/passkeys | (solo auth) | 49 | w/passkey-service.ts:40 |
| POST | /users/me/passkeys/register/begin | (solo auth, rate-limit) | 50 | w/passkey-service.ts:55 |
| POST | /users/me/passkeys/register/finish | (solo auth, rate-limit) | 51 | w/passkey-service.ts:77 |
| DELETE | /users/me/passkeys/:id | (solo auth) | 52 | w/passkey-service.ts:90 |
| POST | /auth/register | (pública, rate-limit) | 57 | w/auth-service.ts:127 |
| GET | /auth/verify-email | (pública, rate-limit) | 58 | w/auth-service.ts:135 |
| POST | /auth/signup/company | (pública, rate-limit) | 59 | w/auth-service.ts:146 |
| GET | /auth/signup/company/check-email | (pública, rate-limit) | 60 | w/auth-service.ts:160 |
| POST | /auth/signup/company/join | (pública, rate-limit) | 61 | w/auth-service.ts:177 |
| POST | /auth/login | (pública, rate-limit) | 62 | w/auth-service.ts:15 |
| POST | /auth/login/2fa | (pública, rate-limit) | 63 | w/auth-service.ts:30 |
| POST | /auth/passkey/begin | (pública, rate-limit) | 64 | w/passkey-service.ts:98 |
| POST | /auth/passkey/login | (pública, rate-limit) | 65 | w/passkey-service.ts:112 |
| POST | /auth/refresh | (pública, rate-limit) | 66 | w/index.ts:109, w/auth-service.ts:66 |
| POST | /auth/logout | (pública, rate-limit) | 67 | w/auth-service.ts:38 |
| POST | /auth/forgot-password | (pública, rate-limit) | 68 | w/auth-service.ts:92 |
| POST | /auth/reset-password | (pública, rate-limit) | 69 | w/auth-service.ts:103 |

##### notification-routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /notifications | (solo auth) | 24 | w/notification-service.ts:49 |
| PATCH | /notifications/:id/read | (solo auth) | 25 | w/notification-service.ts:58 |
| POST | /notifications/mark-all-read | (solo auth) | 26 | w/notification-service.ts:68 |
| DELETE | /notifications/read | (solo auth) | 27 | w/notification-service.ts:87 |
| DELETE | /notifications/:id | (solo auth) | 28 | w/notification-service.ts:78 |

##### company_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /companies/dashboard/stats | (solo auth) | 26 | w/clinical-service.ts:955 |
| GET | /companies/subscriptions/plans | (solo auth) | 27 | w/subscription-service.ts:54 |
| POST | /companies/subscriptions/pay | (solo auth) | 28 | w/subscription-service.ts:62 |
| POST | /companies/subscriptions/confirm-payment | (solo auth) | 29 | w/subscription-service.ts:87 |
| GET | /companies/subscriptions/me | (solo auth) | 30 | w/subscription-service.ts:74 |
| GET | /companies/subscriptions/payments | (solo auth) | 31 | w/subscription-service.ts:81 |
| DELETE | /companies/subscriptions/plan-change | (solo auth) | 32 | w/subscription-service.ts:94 |
| POST | /companies | (solo auth) | 42 | w/user-service.ts:30 |
| GET | /companies/team | ROL:READ_TEAM | 56 | w/team-service.ts:22 |
| GET | /companies/team/roles | ROL:READ_TEAM | 57 | w/team-service.ts:25 |
| POST | /companies/team/invite-link | ROL:MANAGE_TEAM_MEMBERS | 58 | w/team-service.ts:30 |
| PUT | /companies/team/:environment_id/role | ROL:MANAGE_TEAM_MEMBERS | 59 | w/team-service.ts:40 |

##### portal_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /portal-settings | MANAGE_PATIENT_PORTAL | 44 | w/portal-settings-service.ts:66 |
| PUT | /portal-settings | MANAGE_PATIENT_PORTAL | 45 | w/portal-settings-service.ts:73 |
| GET | /appointment-requests | MANAGE_APPOINTMENT_REQUESTS | 55 | w/appointment-request-service.ts:82 |
| GET | /appointment-requests/pending-count | MANAGE_APPOINTMENT_REQUESTS | 56 | w/appointment-request-service.ts:89 |
| POST | /appointment-requests/:id/approve | MANAGE_APPOINTMENT_REQUESTS | 57 | w/appointment-request-service.ts:98 |
| POST | /appointment-requests/:id/reject | MANAGE_APPOINTMENT_REQUESTS | 58 | w/appointment-request-service.ts:108 |
| GET | /portal/clinics/:slug | (pública, rate-limit) | 96 | p/portal-service.ts:104 |
| GET | /portal/clinics/:slug/logo | (pública, rate-limit) | 97 | externo: `<img src>` apps/portal/src/components/clinic-brand.tsx:25 |
| POST | /portal/clinics/:slug/login | (pública, rate-limit) | 98 | p/portal-service.ts:120 |
| POST | /portal/clinics/:slug/verify | (pública, rate-limit) | 99 | p/portal-service.ts:128 |
| POST | /portal/clinics/:slug/new-patient/code | (pública, rate-limit) | 100 | p/portal-service.ts:365 |
| POST | /portal/clinics/:slug/new-patient/verify | (pública, rate-limit) | 101 | p/portal-service.ts:375 |
| POST | /portal/refresh | (pública, rate-limit) | 102 | p/http-clients.ts:51 |
| POST | /portal/logout | (pública, cookie) | 103 | p/portal-service.ts:133 |
| GET | /portal/booking/options | (portal-sesion o invitado) | 107 | p/portal-service.ts:259 |
| GET | /portal/booking/slots | (portal-sesion o invitado) | 108 | p/portal-service.ts:273 |
| POST | /portal/new-patient/requests | (portal-invitado) | 111 | p/portal-service.ts:427 |
| GET | /portal/me | (portal-sesion) | 115 | p/portal-service.ts:135 |
| GET | /portal/appointments | (portal-sesion) | 116 | p/portal-service.ts:138 |
| GET | /portal/results | (portal-sesion) | 117 | p/portal-service.ts:140 |
| GET | /portal/results/files/:id | (portal-sesion) | 118 | p/portal-service.ts:149 |
| GET | /portal/documents | (portal-sesion) | 119 | p/portal-service.ts:143 |
| GET | /portal/documents/:type/:id/file | (portal-sesion) | 120 | p/portal-service.ts:149 |
| GET | /portal/invoices | (portal-sesion) | 121 | p/portal-service.ts:146 |
| GET | /portal/invoices/:id/ride | (portal-sesion) | 122 | p/portal-service.ts:149 |
| GET | /portal/invoices/:id/xml | (portal-sesion) | 123 | p/portal-service.ts:149 |
| GET | /portal/booking/requests | (portal-sesion) | 126 | p/portal-service.ts:291 |
| POST | /portal/booking/requests | (portal-sesion) | 127 | p/portal-service.ts:288 |
| POST | /portal/booking/requests/:id/cancel | (portal-sesion) | 128 | p/portal-service.ts:294 |
| POST | /portal/appointments/:id/cancel | (portal-sesion) | 129 | p/portal-service.ts:301 |
| GET | /portal/waitlist | (portal-sesion) | 131 | p/portal-service.ts:325 |
| POST | /portal/waitlist | (portal-sesion) | 132 | p/portal-service.ts:329 |
| DELETE | /portal/waitlist/:id | (portal-sesion) | 133 | p/portal-service.ts:336 |

##### i18n_routes.go, integration_routes.go, index.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /i18n/messages | (pública) | i18n_routes.go:16 | packages/shared/src/i18n/messages-service.ts:41 |
| GET | /integrations/google/callback | (pública) | integration_routes.go:18 | externo: redirect del navegador desde Google |
| GET | /integrations/google/auth-url | (solo auth) | integration_routes.go:23 | w/integration-service.ts:14 |
| GET | /integrations/google/status | (solo auth) | integration_routes.go:24 | w/integration-service.ts:23 |
| DELETE | /integrations/google/disconnect | (solo auth) | integration_routes.go:25 | w/integration-service.ts:29 |
| POST | /webhooks/dlocal | (pública, firma) | index.go:33 | externo: webhook dLocal |

##### cash-routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /cash/sessions/current | READ_CASH | 27 | w/cash-service.ts:152 |
| GET | /cash/sessions | READ_CASH | 28 | w/cash-service.ts:170 |
| GET | /cash/sessions/:id | READ_CASH | 29 | w/cash-service.ts:179 |
| GET | /cash/sessions/:id/report | READ_CASH | 30 | w/cash-service.ts:209 |
| POST | /cash/sessions | MANAGE_CASH_SESSION | 31 | w/cash-service.ts:186 |
| POST | /cash/sessions/:id/close | MANAGE_CASH_SESSION | 32 | w/cash-service.ts:200 |
| GET | /cash/payments | READ_CASH | 35 | w/cash-service.ts:220 |
| POST | /cash/payments | CREATE_PAYMENT | 36 | w/cash-service.ts:229 |
| POST | /cash/payments/:id/void | VOID_PAYMENT | 37 | w/cash-service.ts:240 |
| POST | /cash/payments/:id/refund | VOID_PAYMENT | 38 | w/cash-service.ts:251 |
| POST | /cash/movements | ANY(MANAGE_CASH_SESSION/VOID_PAYMENT) | 42 | w/cash-service.ts:261 |

##### whatsapp_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /webhooks/whatsapp | (pública, verificación Meta) | 33 | externo: webhook Meta |
| POST | /webhooks/whatsapp | (pública, firma Meta) | 34 | externo: webhook Meta |
| GET | /whatsapp/config | MANAGE_WHATSAPP | 42 | w/whatsapp-service.ts:363 |
| GET | /whatsapp/account | MANAGE_WHATSAPP | 43 | w/whatsapp-service.ts:368 |
| DELETE | /whatsapp/account | MANAGE_WHATSAPP | 44 | w/whatsapp-service.ts:416 |
| POST | /whatsapp/connect/embedded | MANAGE_WHATSAPP | 45 | w/whatsapp-service.ts:383 |
| POST | /whatsapp/connect/manual | MANAGE_WHATSAPP | 46 | w/whatsapp-service.ts:375 |
| POST | /whatsapp/template/sync | MANAGE_WHATSAPP | 47 | w/whatsapp-service.ts:391 |
| POST | /whatsapp/template/create-missing | MANAGE_WHATSAPP | 48 | w/whatsapp-service.ts:401 |
| PUT | /whatsapp/settings | MANAGE_WHATSAPP | 49 | w/whatsapp-service.ts:410 |
| POST | /whatsapp/test | MANAGE_WHATSAPP | 50 | w/whatsapp-service.ts:424 |
| GET | /whatsapp/bot | MANAGE_WHATSAPP | 52 | w/whatsapp-service.ts:632 |
| PUT | /whatsapp/bot | MANAGE_WHATSAPP | 53 | w/whatsapp-service.ts:639 |
| POST | /whatsapp/bot/test | MANAGE_WHATSAPP | 54 | w/whatsapp-service.ts:647 |
| GET | /whatsapp/usage | ANY(MANAGE_WHATSAPP/USE_WHATSAPP_INBOX) | 55 | w/whatsapp-service.ts:548 |
| GET | /whatsapp/messages | ANY(MANAGE_WHATSAPP/USE_WHATSAPP_INBOX) | 58 | w/whatsapp-service.ts:441 |
| GET | /whatsapp/templates | USE_WHATSAPP_INBOX | 61 | w/whatsapp-service.ts:541 |
| GET | /whatsapp/conversations | USE_WHATSAPP_INBOX | 62 | w/whatsapp-service.ts:457 |
| POST | /whatsapp/conversations/start | USE_WHATSAPP_INBOX | 63 | w/whatsapp-service.ts:554 |
| GET | /whatsapp/conversations/unread-count | USE_WHATSAPP_INBOX | 64 | w/whatsapp-service.ts:466 |
| GET | /whatsapp/conversations/:id | USE_WHATSAPP_INBOX | 65 | w/whatsapp-service.ts:474 |
| GET | /whatsapp/conversations/:id/messages | USE_WHATSAPP_INBOX | 66 | w/whatsapp-service.ts:486 |
| POST | /whatsapp/conversations/:id/messages | USE_WHATSAPP_INBOX | 67 | w/whatsapp-service.ts:497 |
| POST | /whatsapp/conversations/:id/template | USE_WHATSAPP_INBOX | 68 | w/whatsapp-service.ts:568 |
| POST | /whatsapp/conversations/:id/read | USE_WHATSAPP_INBOX | 69 | w/whatsapp-service.ts:506 |
| PUT | /whatsapp/conversations/:id/patient | USE_WHATSAPP_INBOX | 70 | w/whatsapp-service.ts:515 |
| POST | /whatsapp/conversations/:id/patient | USE_WHATSAPP_INBOX + CREATE_PATIENT | 71 | w/whatsapp-service.ts:532 |

##### doctor_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /doctors/status | (solo auth) | 37 | w/doctors-service.ts:119 |
| GET | /doctors/me | (solo auth) | 38 | **—** |
| POST | /doctors/me | ANY(MANAGE_DOCTORS/CREATE_MEDICAL_RECORD) | 39 | w/doctors-service.ts:126 |
| PUT | /doctors/me | (solo auth) | 40 | w/doctors-service.ts:134 |
| GET | /doctors/specialties | ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | 43 | w/doctors-service.ts:111 |
| GET | /doctors | ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | 44 | w/doctors-service.ts:100 |
| GET | /doctors/:id | ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | 45 | w/doctors-service.ts:108 |
| POST | /doctors | MANAGE_DOCTORS | 48 | w/doctors-service.ts:144 |
| PUT | /doctors/review | MANAGE_DOCTORS | 49 | w/doctors-service.ts:207 |
| PUT | /doctors/:id | MANAGE_DOCTORS | 50 | w/doctors-service.ts:153 |
| PUT | /doctors/:id/user | MANAGE_DOCTORS | 51 | w/doctors-service.ts:163 |
| PUT | /doctors/:id/activate | MANAGE_DOCTORS | 52 | w/doctors-service.ts:172 |
| PUT | /doctors/:id/deactivate | MANAGE_DOCTORS | 53 | w/doctors-service.ts:181 |
| DELETE | /doctors/:id | MANAGE_DOCTORS | 54 | w/doctors-service.ts:195 |

##### waitlist_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /agenda/waitlist | READ_APPOINTMENT | 38 | w/waitlist-service.ts:140 |
| GET | /agenda/waitlist/candidates | READ_APPOINTMENT | 39 | w/waitlist-service.ts:151 |
| POST | /agenda/waitlist | MANAGE_APPOINTMENT | 40 | w/waitlist-service.ts:159 |
| PUT | /agenda/waitlist/:id | MANAGE_APPOINTMENT | 41 | w/waitlist-service.ts:168 |
| DELETE | /agenda/waitlist/:id | MANAGE_APPOINTMENT | 42 | w/waitlist-service.ts:176 |
| POST | /agenda/waitlist/:id/offer | MANAGE_APPOINTMENT | 43 | w/waitlist-service.ts:186 |

##### ai_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /ai/status | ANY(USE_AI_SUMMARY/USE_AI_SCRIBE) | 34 | w/ai-service.ts:68 |
| GET | /ai/patients/:id/summary | USE_AI_SUMMARY + READ_MEDICAL_RECORD | 38 | w/ai-service.ts:74 |
| POST | /ai/patients/:id/summary | USE_AI_SUMMARY + READ_MEDICAL_RECORD | 39 | w/ai-service.ts:83 |
| POST | /ai/scribe | USE_AI_SCRIBE + CREATE_MEDICAL_RECORD | 42 | w/ai-service.ts:131 |

##### agenda_routes.go
| M | Ruta | Permiso | L | Llamador FE |
|--|--|--|--|--|
| GET | /doctors/me/schedule | (solo auth) | 41 | w/agenda-service.ts:146 |
| PUT | /doctors/me/schedule | (solo auth) | 42 | w/agenda-service.ts:155 |
| GET | /doctors/me/blocks | (solo auth) | 43 | w/agenda-service.ts:172 |
| POST | /doctors/me/blocks | (solo auth) | 44 | w/agenda-service.ts:181 |
| PUT | /doctors/me/blocks/:blockId | (solo auth) | 45 | w/agenda-service.ts:191 |
| DELETE | /doctors/me/blocks/:blockId | (solo auth) | 46 | w/agenda-service.ts:200 |
| GET | /doctors/:id/schedule | ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | 49 | w/agenda-service.ts:146 |
| PUT | /doctors/:id/schedule | MANAGE_DOCTORS | 50 | w/agenda-service.ts:155 |
| GET | /doctors/:id/blocks | ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | 51 | w/agenda-service.ts:172 |
| POST | /doctors/:id/blocks | MANAGE_DOCTORS | 52 | w/agenda-service.ts:181 |
| PUT | /doctors/:id/blocks/:blockId | MANAGE_DOCTORS | 53 | w/agenda-service.ts:191 |
| DELETE | /doctors/:id/blocks/:blockId | MANAGE_DOCTORS | 54 | w/agenda-service.ts:200 |
| GET | /agenda/blocks | ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | 57 | w/agenda-service.ts:172 |
| POST | /agenda/blocks | MANAGE_DOCTORS | 58 | w/agenda-service.ts:181 |
| PUT | /agenda/blocks/:id | MANAGE_DOCTORS | 59 | w/agenda-service.ts:191 |
| DELETE | /agenda/blocks/:id | MANAGE_DOCTORS | 60 | w/agenda-service.ts:200 |
| GET | /agenda/appointment-types | ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | 63 | w/agenda-service.ts:214 |
| POST | /agenda/appointment-types | MANAGE_DOCTORS | 64 | w/agenda-service.ts:221 |
| PUT | /agenda/appointment-types/:id | MANAGE_DOCTORS | 65 | w/agenda-service.ts:230 |
| DELETE | /agenda/appointment-types/:id | MANAGE_DOCTORS | 66 | w/agenda-service.ts:239 |
| GET | /agenda/availability | ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | 69 | w/agenda-service.ts:258 |
| GET | /agenda/range | ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | 70 | w/agenda-service.ts:272 |

### 1.b Llamadas frontend sin ruta backend (rotas, severidad alta)

Ninguna. Las 376 llamadas resuelven a al menos una ruta backend (método + path, con preferencia por el segmento literal sobre `:param`). Única observación: el genérico `resource<T>` del backoffice expone GET/PUT/DELETE `/backoffice/announcements/:id` (`backoffice/src/lib/resource/http-resource.ts:20-23`) que el backend no registra (`backoffice_routes.go:104-106` solo tiene list/create/cancel); la UI de anuncios solo usa list y create (`backoffice/src/pages/announcements/announcement-list.tsx:69`, `create-announcement.tsx:84`), así que no se dispara.

### 1.c Desajustes de método

Ninguno: no hay llamada cuyo path exista en backend solo con otro verbo.

### 1.d Rutas backend sin llamador frontend

| Método y ruta | Registro | Clasificación |
|---|---|---|
| POST /contact | contact_routes.go:14 | Legítima: la llama la landing (`apps/landing/src/components/ContactForm.astro:110`) |
| GET /integrations/google/callback | integration_routes.go:18 | Legítima: redirect de Google |
| GET /webhooks/whatsapp, POST /webhooks/whatsapp | whatsapp_routes.go:33-34 | Legítima: webhook Meta |
| POST /webhooks/dlocal | index.go:33 | Legítima: webhook dLocal |
| GET /portal/clinics/:slug/logo | portal_routes.go:97 | Legítima: se consume como `<img src>` (`apps/portal/src/components/clinic-brand.tsx:25`) |
| POST /backoffice/payments/generate, GET /backoffice/payments | backoffice_routes.go:148-149 | Huérfana: ningún servicio ni página del backoffice las llama |
| PUT /clinical/records/:id/vital-signs, GET /clinical/records/:id/vital-signs | clinical_routes.go:135-136 | Huérfana: la web solo usa las de cita (`clinical-service.ts:791,800`) |
| GET /clinical/appointments/:id | clinical_routes.go:156 | Huérfana: `clinical-service.ts` solo llama `/today`, `/patient/:id` y la lista |
| GET /doctors/me | doctor_routes.go:38 | Huérfana: la web llama `/doctors/status` (`doctors-service.ts:119`) y POST/PUT `/doctors/me` |

## Check 2. Permisos frontend (CheckPermission) vs backend

Página = ruta de `apps/web/src/routes/routes.tsx` (línea). Las rutas hijas heredan el gate del padre (p. ej. `/clinical` exige `READ_PATIENT`, `routes.tsx:196-199`). Columna "Backend" = permiso del endpoint principal de la página. Las discrepancias confirmadas a mano se detallan en Hallazgos.

| Ruta web | L | Gate UI (+feature) | Endpoint principal / permiso backend | Estado |
|---|---|---|---|---|
| /clinical/exam-orders | 153 | READ_EXAM_ORDER (+clinical) | GET exam-orders READ_EXAM_ORDER | OK |
| /clinical/exam-orders/new, /:id/edit | 163, 183 | CREATE_EXAM_ORDER | POST/PUT exam-orders CREATE_EXAM_ORDER; GET /clinical/patients/:id READ_PATIENT | Discrepancia (H-04) |
| /clinical/exam-orders/:id | 173 | READ_EXAM_ORDER | GET exam-orders/:id READ_EXAM_ORDER | OK |
| /clinical | 196 | READ_PATIENT (+clinical) | GET patients/follow-up READ_PATIENT | OK |
| /clinical/create | 206 | CREATE_PATIENT | POST patients CREATE_PATIENT | OK |
| /clinical/edit/:id | 216 | UPDATE_PATIENT | PUT patients/:id UPDATE_PATIENT | OK |
| /clinical/medical-records/create | 226 | CREATE_MEDICAL_RECORD | POST records CREATE_MEDICAL_RECORD | OK |
| /clinical/medical-records/:patientId | 238 | READ_MEDICAL_RECORD | GET records/patient/:id READ_MEDICAL_RECORD; prescription UPDATE_PRESCRIPTION | Discrepancia (H-02) |
| /clinical/medical-records/view/:id | 250 | READ_MEDICAL_RECORD | GET records/:id READ_MEDICAL_RECORD | OK |
| /clinical/medical-records/update/:id | 262 | UPDATE_MEDICAL_RECORD | PUT records/:id UPDATE_MEDICAL_RECORD; GET records/:id carga con READ_MEDICAL_RECORD | Discrepancia (H-06) |
| /clinical/medical-reports/create | 274 | CREATE_MEDICAL_REPORT | POST patients/:id/reports CREATE_MEDICAL_REPORT | OK |
| /clinical/medical-certificates/create | 286 | CREATE_MEDICAL_CERTIFICATE | POST patients/:id/certificates | OK |
| /clinical/medical-documents | 298 | (hereda READ_PATIENT) | GET patients/:id/reports y /certificates: CREATE_MEDICAL_REPORT / CERTIFICATE | Discrepancia (H-01) |
| /clinical/appointments | 302 | READ_APPOINTMENT | GET appointments READ_APPOINTMENT; escrituras MANAGE_APPOINTMENT gateadas en UI (`appointment-calendar.tsx:183`) | OK |
| /clinical/waiting-room | 312 | READ_APPOINTMENT | GET appointments/today READ_APPOINTMENT; display-token ROL:MANAGE_TEAM_MEMBERS gateado en UI (`waiting-room.tsx:322-324`) | OK |
| /clinical/waitlist | 322 | READ_APPOINTMENT | GET agenda/waitlist READ_APPOINTMENT | OK |
| /billing | 344 | READ_BILLING (+billing) | GET invoices READ_BILLING | OK |
| /billing/create | 345 | CREATE_BILLING | POST invoices CREATE_BILLING | OK |
| /billing/settings | 355 | MANAGE_SRI_SETTINGS | PUT tenants/sri/* MANAGE_SRI_SETTINGS | OK |
| /billing/credit-notes(+/create), /debit-notes(+/create) | 365-395 | READ_BILLING / CREATE_BILLING | notas READ/CREATE_BILLING | OK |
| /billing/catalog-items(+create, edit) | 405-425 | READ / CREATE / UPDATE_BILLING | idem | OK |
| /billing/customers(+create, edit) | 435-455 | READ / CREATE / UPDATE_BILLING | idem | OK |
| /doctors, /doctors/create, /doctors/edit/:id | 468-478 | MANAGE_DOCTORS | doctors MANAGE_DOCTORS; GET /companies/team ROL:READ_TEAM | Discrepancia (H-07) |
| /cash, /cash/history, /cash/sessions/:id | 487-503 | READ_CASH (+cash) | cash READ_CASH; escrituras gateadas en UI | OK |
| /reports | 519 | READ_REPORTS (+reports) | GET reports/* READ_REPORTS; GET /doctors ANY(READ_APPOINTMENT/READ_PATIENT/MANAGE_DOCTORS) | Discrepancia (H-05) |
| /settings/exam-catalog | 609 | MANAGE_EXAM_CATALOG | GET exam-catalog/profiles READ_EXAM_ORDER | Discrepancia (H-06b) |
| /settings/agenda | 621 | MANAGE_DOCTORS | agenda MANAGE_DOCTORS | OK |
| /settings/whatsapp | 635 | MANAGE_WHATSAPP (+whatsapp) | whatsapp/* MANAGE_WHATSAPP | OK |
| /settings/portal | 646 | MANAGE_PATIENT_PORTAL (+patient_portal, opt-in) | portal-settings MANAGE_PATIENT_PORTAL | OK |
| /whatsapp | 660 | USE_WHATSAPP_INBOX (+whatsapp) | whatsapp/conversations USE_WHATSAPP_INBOX | OK |
| /team | 673 | READ_TEAM | GET companies/team ROL:READ_TEAM | OK (sin gate `feature`, ver H-10) |
| /audit | 683 | READ_AUDIT_LOG | audit/* READ_AUDIT_LOG | OK (sin gate `feature`, ver H-10) |
| /appointment-requests | 693 | MANAGE_APPOINTMENT_REQUESTS | appointment-requests MANAGE_APPOINTMENT_REQUESTS | OK |
| /tasks | 706 | READ_KANBAN (+kanban) | GET kanban READ_KANBAN; POST/PUT/DELETE CREATE/UPDATE/DELETE_KANBAN sin gate UI | Discrepancia (H-03) |
| /, /profile, /settings, /notifications, /subscription, /privacy, /display/* | 597-731 | sin gate | endpoints solo auth o públicos (token de pantalla) | OK |

## Check 3. nav-config.ts vs routes.tsx

Items de `apps/web/src/config/nav-config.ts` (permiso = todos los listados; `feature` = clave de `EnabledFeatures`):

| Item (L nav-config) | href | Permiso / feature en nav | Ruta existe (L routes.tsx) | Gate de la ruta | Coherente |
|---|---|---|---|---|---|
| Dashboard (112) | / | — | 597 | — | Sí |
| Tareas (117) | /tasks | READ_KANBAN / kanban | 706 | READ_KANBAN / kanban | Sí |
| Pacientes (123) | /clinical | READ_PATIENT + CREATE_PATIENT / clinical | 196 | READ_PATIENT / clinical | Nav más estricto (intencional, comentario `nav-config.ts:126-127`) |
| Agenda (136) | /clinical/appointments | READ_APPOINTMENT / clinical (const `appointments`) | 302 | READ_APPOINTMENT | Sí |
| Sala de espera (143) | /clinical/waiting-room | idem | 312 | READ_APPOINTMENT | Sí |
| Solicitudes (150) | /appointment-requests | MANAGE_APPOINTMENT_REQUESTS / patient_portal (opt-in) | 693 | MANAGE_APPOINTMENT_REQUESTS (sin `feature`) | Ruta sin gate de plan |
| Lista de espera (161) | /clinical/waitlist | READ_APPOINTMENT / clinical | 322 | READ_APPOINTMENT | Sí |
| Exámenes (169) | /clinical/exam-orders | READ_EXAM_ORDER / clinical | 153 | READ_EXAM_ORDER / clinical | Sí |
| WhatsApp (178) | /whatsapp | USE_WHATSAPP_INBOX / whatsapp | 660 | idem | Sí |
| Documentos (186) | /billing | READ_BILLING / billing (const `billing`) | 344 | READ_BILLING / billing | Sí |
| Caja (193) | /cash | READ_CASH / cash | 487 | READ_CASH / cash | Sí |
| Catálogo (201) | /billing/catalog-items | READ_BILLING / billing | 405 | READ_BILLING | Sí |
| Clientes (208) | /billing/customers | READ_BILLING / billing | 435 | READ_BILLING | Sí |
| Reportes (215) | /reports | READ_REPORTS / reports | 519 | READ_REPORTS / reports | Sí |
| Configuración (224) | /settings | — | 605 | — | Sí |
| Acciones rápidas (273-314) | /clinical/medical-records/create, /clinical/create, /clinical/appointments?new=1, /clinical/exam-orders/new, /billing/create | read + create de cada ruta | 226, 206, 302, 163, 345 | coinciden con el gate de la ruta | Sí |

- Nav hacia ruta inexistente: ninguno.
- Rutas sin entrada de nav (alcanzables por enlace/botón): /billing/settings, /team, /doctors, /audit, /settings/portal, /settings/whatsapp, /subscription (todas desde `components/features/settings/admin-links.tsx:39-101`); /settings/exam-catalog y /settings/agenda (`pages/settings/settings-page.tsx:340,360`); /billing/credit-notes y /billing/debit-notes (desde la lista de documentos); /cash/history y /cash/sessions/:id (desde /cash); /clinical/medical-documents, /clinical/medical-records/*, /clinical/edit/:id (desde pacientes); /notifications, /profile, /privacy (menú de usuario); /display/waiting-room y /display/pair (pantalla TV por token); /login*, /signup, /register, /verify-email, /forgot-password, /reset-password, /companies/new (públicas).
- Claves `feature` usadas: clinical, billing, kanban, cash, reports, whatsapp, patient_portal (nav-config) y team (`admin-links.tsx:54`). `EnabledFeatures` TS (`nav-config.ts:55-69`: clinical, billing, team, kanban, cash, reports, whatsapp, patient_portal, ai) = struct Go (`apps/api/features/tenants/models/tenant-model.go:102-118`). `ai` no se usa como `feature` en nav ni rutas. `team` no se usa en `routes.tsx`.

## Check 4. PERMISSIONS (constants.ts) vs permission-data.go

- IDs: 54 en `apps/web/src/lib/constants.ts:80-166` y 54 en `apps/api/features/permissions/data/permission-data.go`. Conjuntos idénticos; cada constante es `PERMISSION_<ID>: "<ID>"`.
- Agrupación TS (MEDICAL_RECORD, APPOINTMENTS, BILLING, TEAM, KANBAN, DOCTORS, DOCUMENTS, WHATSAPP, PATIENT_PORTAL, AUDIT, AI, SETTINGS, EXAM_ORDERS, CASH, REPORTS) difiere de las categorías Go (CLINICAL, BILLING, ...): es solo organización, no afecta el valor.
- Permisos usados por rutas backend que no existen en el catálogo: ninguno.

| Permiso | Definido en Go | Definido en TS | Chequeo backend | Chequeo web |
|---|---|---|---|---|
| CREATE_TEAM | permission-data.go:203 | constants.ts:113 | no | no |
| UPDATE_TEAM | permission-data.go:209 | constants.ts:114 | no | no |
| DELETE_TEAM | permission-data.go:215 | constants.ts:115 | no | no |
| DOWNLOAD_PATIENT_REPORT | permission-data.go:64 | constants.ts:91 | no | no |
| UPDATE_PRESCRIPTION | permission-data.go:58 | constants.ts:90 | sí (clinical_routes.go:86-88) | no |
| DELETE_KANBAN | permission-data.go:289 | constants.ts:122 | sí (kanban-routes.go:39) | no |

Los 48 restantes tienen al menos un chequeo en rutas Go y una referencia en la web. El equipo se gobierna con `RequireRolePermission` sobre `READ_TEAM` y `MANAGE_TEAM_MEMBERS` (company_routes.go:56-59, tenant-routes.go:29-32).

## Check 5. Backoffice y portal

- Backoffice (`apps/backoffice/src/routes/routes.tsx:45-79`): 26 rutas (login + 25 bajo layout) sin `CheckPermission`; el backend tampoco tiene permisos por ruta, solo `BackofficeAuthMiddleware` (`backoffice_routes.go:22`) y rate-limit en `/backoffice/auth/*` (`:68`). Coherente (modelo de un solo nivel).
- Backoffice nav (`apps/backoffice/src/config/nav-config.ts:32-89`): dashboard, companies, subscriptions, plans, features, users, roles, announcements, ai, security, audit; todas tienen ruta (`routes.tsx:55-78`). Rutas sin nav (se llegan por enlace): `/*/create`, `/*/edit/:id`, `/companies/:id/users`.
- Backoffice: 70 llamadas, todas con ruta. Sin llamador: `/backoffice/payments*` (H-08).
- Portal (`apps/portal`): 27 llamadas, todas con ruta bajo `/portal` (`apps/portal/src/api/http-clients.ts:21` fija el prefijo). Sin llamadas rotas.

## Hallazgos

Severidad: alta = llamada rota o escalada de permisos; media = la UI deja entrar/mostrar y el backend rechaza (403) o la UI expone acciones sin su permiso; baja = código muerto, incoherencia de gating o riesgo menor.

| ID | Sev. | Descripción | Evidencia (path:línea) |
|---|---|---|---|
| H-01 | media | `/clinical/medical-documents` solo exige `READ_PATIENT` (heredado) pero carga informes y certificados siempre; el backend exige `CREATE_MEDICAL_REPORT`/`CREATE_MEDICAL_CERTIFICATE` incluso para listar y descargar: 403 para quien solo lee pacientes. | `apps/web/src/pages/clincal/patient/medical-documents-list.tsx:103-104` vs `apps/api/routes/clinical_routes.go:58,60,67,70` |
| H-02 | media | `UPDATE_PRESCRIPTION` protege editar, descargar y firmar receta en backend, pero la web nunca lo referencia: los botones se muestran a cualquiera con `READ_MEDICAL_RECORD`. | `apps/api/routes/clinical_routes.go:86-88`; `apps/web/src/api/clinical-service.ts:650,872`; `apps/web/src/pages/clincal/patient/medical-record-list.tsx:562` |
| H-03 | media | Kanban: la UI solo gatea la ruta con `READ_KANBAN`; crear, mover, editar y borrar tareas no se condicionan a `CREATE/UPDATE/DELETE_KANBAN` (`DELETE_KANBAN` no aparece en la web) y el backend responde 403. | `apps/web/src/routes/routes.tsx:706`; `apps/web/src/pages/kanban/kanban-page.tsx`; `apps/api/routes/kanban-routes.go:30-39` |
| H-04 | media | Las rutas de órdenes de examen están separadas para usuarios que solo tienen permisos de examen, pero el editor llama `getPatientById` (`READ_PATIENT`). | `apps/web/src/routes/routes.tsx:136-142,163-190`; `apps/web/src/pages/clincal/exam-orders/exam-order-editor.tsx:47`; `apps/api/routes/clinical_routes.go:55` |
| H-05 | baja | `/reports` carga el filtro de doctores con `GET /doctors` (exige `READ_APPOINTMENT`, `READ_PATIENT` o `MANAGE_DOCTORS`); con solo `READ_REPORTS` falla en silencio (`notifyError: false`) y el filtro queda vacío. | `apps/web/src/pages/reports/reports-page.tsx:50`; `apps/api/routes/doctor_routes.go:44` |
| H-06 | baja | `/clinical/medical-records/update/:id` se gatea con `UPDATE_MEDICAL_RECORD`, pero carga el registro con `GET /clinical/records/:id` que exige `READ_MEDICAL_RECORD`. | `apps/web/src/routes/routes.tsx:262`; `apps/web/src/api/clinical-service.ts:488`; `apps/api/routes/clinical_routes.go:85` |
| H-06b | baja | `/settings/exam-catalog` se gatea con `MANAGE_EXAM_CATALOG`, pero lista catálogo y perfiles con `GET` que exigen `READ_EXAM_ORDER`. | `apps/web/src/routes/routes.tsx:609`; `apps/api/routes/clinical_routes.go:96,101` |
| H-07 | baja | Páginas `/doctors*` (gate `MANAGE_DOCTORS`) usan `useTeamMembers`, que llama `GET /companies/team` con `RequireRolePermission(READ_TEAM)`. | `apps/web/src/routes/routes.tsx:468`; `apps/web/src/pages/doctors/doctor-list.tsx:29`; `apps/api/routes/company_routes.go:56` |
| H-08 | baja | Rutas backend sin ningún llamador y no externas: `POST /backoffice/payments/generate`, `GET /backoffice/payments`, `PUT/GET /clinical/records/:id/vital-signs`, `GET /clinical/appointments/:id`, `GET /doctors/me` (superficie de API sin uso). | `apps/api/routes/backoffice_routes.go:148-149`; `clinical_routes.go:135-136,156`; `doctor_routes.go:38` |
| H-09 | baja | Cuatro permisos definidos y espejados sin ningún chequeo (backend ni web): `CREATE_TEAM`, `UPDATE_TEAM`, `DELETE_TEAM`, `DOWNLOAD_PATIENT_REPORT`. | `apps/api/features/permissions/data/permission-data.go:203,209,215,64`; `apps/web/src/lib/constants.ts:113-115,91` |
| H-10 | baja | Gating de plan inconsistente: `admin-links.tsx` oculta `/team`, `/doctors`, `/audit` y `/billing/settings` por `feature`, pero las rutas no llevan `feature` (`/team` 673, `/doctors` 468, `/audit` 683, `/appointment-requests` 693 vs nav con `patient_portal`); el backend sigue protegiendo los datos. | `apps/web/src/components/features/settings/admin-links.tsx:39-65`; `apps/web/src/routes/routes.tsx:468,673,683,693` |
| H-11 | baja | El enlace a `/billing/settings` se muestra con `READ_BILLING`, pero la ruta exige `MANAGE_SRI_SETTINGS`: el usuario ve el enlace y recibe pantalla de acceso denegado. | `apps/web/src/components/features/settings/admin-links.tsx:39-41`; `apps/web/src/routes/routes.tsx:355` |
| H-12 | baja | `resource<T>` del backoffice expone GET/PUT/DELETE `/backoffice/announcements/:id` que el backend no registra (no se llaman hoy). | `apps/backoffice/src/lib/resource/http-resource.ts:19-23`; `apps/api/routes/backoffice_routes.go:104-106` |

Sin hallazgos de severidad alta: ninguna llamada frontend rota, ningún método desalineado y el catálogo de permisos coincide byte a byte entre backend y web.

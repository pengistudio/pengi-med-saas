# Tests que atraparon fallos

Tests con evidencia, entre el 2026-11-25 y el 2026-12-25, de haber detectado un error real o de cubrir uno que llegó a ocurrir. No los borre ni los recorte sin reemplazo.

La evidencia sale de los registros de CI y de las descripciones de los PR. El historial local de los agentes no se pudo revisar.

| Test | Evidencia |
|---|---|
| `apps/web/src/__tests__/exam-result-item.test.tsx` | CI, 9 dic (#149): falló porque el pool de hilos de Vitest ignoraba `TZ` |
| `TestTenantRoutes_*` (`apps/api/routes/tenant_permissions_test.go`) | #153: tres fallan con las rutas anteriores (403 en producción) |
| `TestContract_*` (`billing/sri/services/xsd_contract_test.go`) | #150: detectó XML que no cumplía los XSD del SRI |
| `medical-record-list-patient.test.tsx`, `create-medical-record-patient.test.tsx` | #171: siete fallan con la página anterior (mostraba otro paciente) |
| `signup-form.test.tsx` | #168: los dos fallan sin el arreglo |
| `auth_rate_limit_test.go` | #167: los de límites separados fallan con las rutas anteriores |
| `TestPrescriptionTemplate_LongTextIsNotCovered` | #173: falla con la plantilla anterior |
| `TestDocumentLetterhead_ReadsTheGivenTenant`, `TestLetterhead_AddressLine` | #172: el primero falla sin el filtro por clínica; el segundo cubre un error hallado al revisar |
| `TestDownloadPrescription_PrintsOfficeDataAndRecordDiagnosis`, `TestPrescriptionIndications` | #170: datos equivocados en la receta |
| `patient_follow_up_test.go` | #147: la lista cargaba una sola consulta por página, no por paciente |
| `TestWebhook_AccountEventsStored` | #144: los avisos de Meta se perdían |
| `settle_payment_test.go`, `company_payment_*_test.go`, `backoffice_dlocal_webhook_test.go` | #159: el pago se confirmaba sin consultar a la pasarela |
| `TestAccessChain_*` (`companies/middleware/access_chain_test.go`) | #164: fija las consultas por ruta en 4 (eran 13) |

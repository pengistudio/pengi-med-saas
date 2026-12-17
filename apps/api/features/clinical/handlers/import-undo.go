package clinical_handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	ai_models "pengi-med-saas/features/ai/models"
	billing_models "pengi-med-saas/features/billing/models"
	clinical_models "pengi-med-saas/features/clinical/models"
	portal_models "pengi-med-saas/features/portal/models"
	waitlist_models "pengi-med-saas/features/waitlist/models"
	whatsapp_models "pengi-med-saas/features/whatsapp/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// UndoImport soft-deletes what an import created and marks it undone (DELETE
// /clinical/imports/:id), only while nothing of it was used (see
// importedPatientsUsed and importedRecordsUsed). It runs under the clinic's
// import lock, so a confirm or another undo can't interleave with the check.
func (h *ImportHandler) UndoImport(c *gin.Context) envelope.Response {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}
	db := tenantdb.For(c, h.db)
	var batch clinical_models.ImportBatch
	errNotFound, errUndone, errBlocked := errors.New("not found"), errors.New("undone"), errors.New("in use")
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := lockImports(tx, tenantdb.TenantID(c)); err != nil {
			return err
		}
		if err := tx.First(&batch, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFound
			}
			return err
		}
		if batch.UndoneAt != nil {
			return errUndone
		}
		var used bool
		var err error
		if batch.Kind == clinical_models.ImportKindPatients {
			used, err = importedPatientsUsed(tx, batch.ID)
		} else {
			used, err = importedRecordsUsed(tx, batch)
		}
		if err != nil {
			return err
		}
		if used {
			return errBlocked
		}
		var model any = &clinical_models.MedicalRecord{}
		if batch.Kind == clinical_models.ImportKindPatients {
			model = &clinical_models.Patient{}
		}
		if err := tx.Where("import_id = ?", batch.ID).Delete(model).Error; err != nil {
			return err
		}
		now := time.Now()
		batch.UndoneAt = &now
		return tx.Model(&batch).Update("undone_at", now).Error
	})
	switch {
	case errors.Is(err, errNotFound):
		return envelope.ErrorResponse(http.StatusNotFound, "clinical.import.not_found", core_errors.ErrClinicalImportNotFound)
	case errors.Is(err, errUndone):
		return envelope.ErrorResponse(http.StatusConflict, "clinical.import.undo.already_undone", core_errors.ErrClinicalImportAlreadyUndone)
	case errors.Is(err, errBlocked):
		return envelope.ErrorResponse(http.StatusConflict, "clinical.import.undo.blocked", core_errors.ErrClinicalImportUndoBlocked)
	case err != nil:
		h.logger.Error("Failed to undo import", zap.Uint64("batch", id), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "clinical.import.undo.error", core_errors.ErrClinicalImportError)
	}
	return envelope.SuccessResponse(batch, "clinical.import.undo.success")
}

// exists runs q as a count and tells whether it found any row.
func exists(q *gorm.DB) (bool, error) {
	var n int64
	err := q.Count(&n).Error
	return n > 0, err
}

// anyExists is whether any of the queries finds a row.
func anyExists(queries ...*gorm.DB) (bool, error) {
	for _, q := range queries {
		if used, err := exists(q); used || err != nil {
			return used, err
		}
	}
	return false, nil
}

// patientLinkedModels are every tenant table with a patient_id: anything in
// one of them for an imported patient means the patient is in use. Audit
// logs are left out (viewing a patient is not using it). All are tenant
// models, so the tenant-bound tx scopes each query.
func patientLinkedModels() []any {
	return []any{
		&clinical_models.MedicalRecord{}, &clinical_models.MedicalRecordDraft{}, &clinical_models.Appointment{},
		&clinical_models.PatientAttachment{}, &clinical_models.ExamOrder{}, &clinical_models.MedicalReport{},
		&clinical_models.MedicalCertificate{}, &billing_models.Invoice{},
		&portal_models.AppointmentRequest{}, &portal_models.PortalLoginCode{}, &portal_models.PortalRefreshToken{},
		&waitlist_models.WaitlistEntry{}, &whatsapp_models.WhatsAppConversation{}, &whatsapp_models.WhatsAppMessage{},
		&ai_models.AISummary{},
	}
}

// importedPatientsUsed: a patient of the batch was edited, or a row of any
// patientLinkedModels table points to one of them.
func importedPatientsUsed(tx *gorm.DB, batchID uint) (bool, error) {
	ids := tx.Model(&clinical_models.Patient{}).Select("id").Where("import_id = ?", batchID)
	queries := []*gorm.DB{tx.Model(&clinical_models.Patient{}).Where("import_id = ? AND updated_at <> created_at", batchID)}
	for _, model := range patientLinkedModels() {
		queries = append(queries, tx.Model(model).Where("patient_id IN (?)", ids))
	}
	return anyExists(queries...)
}

// importedRecordsUsed: a consultation of the batch, its SOAP or its vital
// signs were edited; it got vital signs, a prescription, an attachment or an
// exam order the import didn't create (the import writes every row with the
// record's created_at, saveRecords); or a medical report of its patients was
// made after the import (reports snapshot the consultations).
func importedRecordsUsed(tx *gorm.DB, batch clinical_models.ImportBatch) (bool, error) {
	ids := tx.Model(&clinical_models.MedicalRecord{}).Select("id").Where("import_id = ?", batch.ID)
	soapIDs := tx.Model(&clinical_models.MedicalRecord{}).Select("soap_record_id").Where("import_id = ?", batch.ID)
	patientIDs := tx.Model(&clinical_models.MedicalRecord{}).Select("patient_id").Where("import_id = ?", batch.ID)
	return anyExists(
		tx.Model(&clinical_models.MedicalRecord{}).Where("import_id = ? AND (updated_at <> created_at OR prescription_id IS NOT NULL)", batch.ID),
		tx.Model(&clinical_models.SOAPRecord{}).Where("id IN (?) AND updated_at <> created_at", soapIDs),
		tx.Model(&clinical_models.VitalSigns{}).Where("medical_record_id IN (?)", ids).
			Where("(vital_signs.updated_at <> vital_signs.created_at OR vital_signs.created_at <> (SELECT mr.created_at FROM medical_records mr WHERE mr.id = vital_signs.medical_record_id))"),
		tx.Model(&clinical_models.Prescription{}).Where("medical_record_id IN (?)", ids),
		tx.Model(&clinical_models.PatientAttachment{}).Where("medical_record_id IN (?)", ids),
		tx.Model(&clinical_models.ExamOrder{}).Where("medical_record_id IN (?)", ids),
		tx.Model(&clinical_models.MedicalReport{}).Where("patient_id IN (?) AND created_at > ?", patientIDs, batch.CreatedAt),
	)
}

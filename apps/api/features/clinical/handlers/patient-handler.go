package clinical_handlers

import (
	"net/http"
	"pengi-med-saas/core/audit"
	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	clinical_dto "pengi-med-saas/features/clinical/dto"
	clinical_models "pengi-med-saas/features/clinical/models"
	subscription_middleware "pengi-med-saas/features/companies/middleware"
	company_models "pengi-med-saas/features/companies/models"
	doctor_services "pengi-med-saas/features/doctors/services"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PatientHandler struct {
	db     *gorm.DB
	logger *zap.Logger
}

func NewPatientHandler(db *gorm.DB, logger *zap.Logger) *PatientHandler {
	return &PatientHandler{db: db, logger: logger}
}

func (h *PatientHandler) CreatePatient(c *gin.Context) envelope.Response {
	var newPatient clinical_dto.CreatePatientDTO
	if err := c.ShouldBind(&newPatient); err != nil {
		h.logger.Error("Invalid create patient request", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}

	followUpMonths, ok := normalizeFollowUpMonths(newPatient.FollowUpMonths)
	if !ok {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}
	followUpEnabled := newPatient.FollowUpEnabled == nil || *newPatient.FollowUpEnabled

	tenantID, _ := c.Get("tenant_id")
	tid := tenantID.(uint)

	// Check max_patients plan limit
	var company company_models.Company
	if err := tenantdb.For(c, h.db).First(&company).Error; err == nil {
		var count int64
		tenantdb.For(c, h.db).Model(&clinical_models.Patient{}).Count(&count)
		if subscription_middleware.ExceedsPlanLimit(h.db, company.ID, "max_patients", count) {
			return envelope.ErrorResponse(http.StatusForbidden, "plan.limit.patients", core_errors.ErrPlanLimitPatients)
		}
	}

	// Médico de cabecera: optional, auto-assigned when the clinic has one doctor.
	doctorID, err := doctor_services.Resolve(c, tenantdb.For(c, h.db), doctor_services.Choice{
		Requested: newPatient.DoctorID, Policy: doctor_services.Optional,
	})
	if err != nil {
		return doctorErrorResponse(h.logger, err)
	}

	birthDate := time.Time{}
	if newPatient.BirthDate != nil {
		birthDate = *newPatient.BirthDate
	}

	fullName := newPatient.FirstName + " " + newPatient.LastName

	patient := &clinical_models.Patient{
		Document:  newPatient.Document,
		Phone:     newPatient.Phone,
		FirstName: newPatient.FirstName,
		LastName:  newPatient.LastName,
		FullName:  &fullName,
		BirthDate: birthDate,
		BirthDateEstimated: newPatient.BirthDate != nil &&
			newPatient.BirthDateEstimated != nil && *newPatient.BirthDateEstimated,
		Institution: newPatient.Institution,
		Gender:      newPatient.Gender,
		Notes:       newPatient.Notes,
		Insurance:   newPatient.Insurance,
		Medic:       newPatient.Medic,
		DoctorID:    doctorID,
		// follow_up_enabled has a DB default of true, so a false here would
		// be dropped by Create: it is written right after, below.
		FollowUpMonths:  followUpMonths,
		FollowUpEnabled: true,
	}

	patient.TenantID = tid
	if newPatient.WhatsAppOptIn {
		now := time.Now()
		patient.WhatsAppOptIn = true
		patient.WhatsAppOptInAt = &now
		patient.WhatsAppOptInSource = clinical_models.WhatsAppOptInSourceRegistration
	}

	if err := tenantdb.For(c, h.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(patient).Error; err != nil {
			return err
		}
		if !followUpEnabled {
			patient.FollowUpEnabled = false
			return tx.Model(patient).Update("follow_up_enabled", false).Error
		}
		return nil
	}); err != nil {
		h.logger.Error("Failed to create patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientCreateError)
	}

	h.logger.Info("Patient created successfully", zap.Uint("id", patient.ID))
	return envelope.SuccessResponse(patient, "clinical.patient.create.success")
}

func (h *PatientHandler) UpdatePatient(c *gin.Context) envelope.Response {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		h.logger.Error("Invalid patient ID", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}

	var updateData clinical_dto.UpdatePatientDTO
	if err := c.ShouldBind(&updateData); err != nil {
		h.logger.Error("Invalid update patient request", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}

	var patient clinical_models.Patient
	if err := tenantdb.For(c, h.db).First(&patient, id).Error; err != nil {
		h.logger.Error("Failed to find patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrClinicalPatientNotFound)
	}

	// Build update map
	updates := make(map[string]interface{})

	if updateData.Document != nil {
		updates["document"] = *updateData.Document
	}
	if updateData.Phone != nil {
		updates["phone"] = *updateData.Phone
	}
	if updateData.WhatsAppOptIn != nil && *updateData.WhatsAppOptIn != patient.WhatsAppOptIn {
		updates["whatsapp_opt_in"] = *updateData.WhatsAppOptIn
		updates["whatsapp_opt_in_at"] = time.Now()
		updates["whatsapp_opt_in_source"] = clinical_models.WhatsAppOptInSourceManual
	}
	if updateData.Email != nil {
		updates["email"] = *updateData.Email
	}
	if updateData.FirstName != nil {
		updates["first_name"] = *updateData.FirstName
	}
	if updateData.LastName != nil {
		updates["last_name"] = *updateData.LastName
	}
	if updateData.FirstName != nil || updateData.LastName != nil {
		firstName := patient.FirstName
		lastName := patient.LastName
		if updateData.FirstName != nil {
			firstName = *updateData.FirstName
		}
		if updateData.LastName != nil {
			lastName = *updateData.LastName
		}
		fullName := firstName + " " + lastName
		updates["full_name"] = fullName
	}
	if updateData.BirthDate != nil {
		updates["birth_date"] = *updateData.BirthDate
		updates["birth_date_estimated"] = updateData.BirthDateEstimated != nil && *updateData.BirthDateEstimated
	}
	if updateData.Institution != nil {
		updates["institution"] = *updateData.Institution
	}
	if updateData.Gender != nil {
		updates["gender"] = *updateData.Gender
	}
	if updateData.Notes != nil {
		updates["notes"] = *updateData.Notes
	}
	if updateData.Insurance != nil {
		updates["insurance"] = *updateData.Insurance
	}
	if updateData.Medic != nil {
		updates["medic"] = *updateData.Medic
	}
	if updateData.DoctorID != nil {
		if *updateData.DoctorID == 0 {
			updates["doctor_id"] = nil // 0 clears the cabecera
		} else {
			if err := doctor_services.ValidateChange(tenantdb.For(c, h.db), *updateData.DoctorID, patient.DoctorID); err != nil {
				return doctorErrorResponse(h.logger, err)
			}
			updates["doctor_id"] = *updateData.DoctorID
		}
	}

	if updateData.FollowUpMonths.Set {
		months, ok := normalizeFollowUpMonths(updateData.FollowUpMonths.Value)
		if !ok {
			return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
		}
		if months == nil {
			updates["follow_up_months"] = gorm.Expr("NULL")
		} else {
			updates["follow_up_months"] = *months
		}
	}
	if updateData.FollowUpEnabled != nil {
		updates["follow_up_enabled"] = *updateData.FollowUpEnabled
	}

	if err := tenantdb.For(c, h.db).Model(&patient).Updates(updates).Error; err != nil {
		h.logger.Error("Failed to update patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientUpdateError)
	}

	// Reload patient
	if err := tenantdb.For(c, h.db).First(&patient, id).Error; err != nil {
		h.logger.Error("Failed to fetch updated patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientNotFound)
	}

	h.logger.Info("Patient updated successfully", zap.Uint("id", patient.ID))
	return envelope.SuccessResponse(patient, "clinical.patient.update.success")
}

// GetAllPatientsWithLastFollowUp lists the tenant's patients, each with its
// latest medical record (medical_records: [latest]), its upcoming appointments
// and its follow-up (follow_up_due_date, follow_up_state; see
// patient-follow-up.go). Critical patients come first, then those needing
// follow-up (overdue or due within 7 days, earliest first), then the requested
// sort. pending_follow_up=true lists only patients whose latest record has a
// doctor-suggested date and no upcoming appointment, by that date.
func (h *PatientHandler) GetAllPatientsWithLastFollowUp(c *gin.Context) envelope.Response {
	// Pagination params
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	search := c.Query("search")
	pendingFollowUp := c.Query("pending_follow_up") == "true"
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	// Sorting params
	sortBy := c.DefaultQuery("sort_by", "created_at")
	sortOrder := c.DefaultQuery("sort_order", "desc")
	if sortBy != "last_name" && sortBy != "created_at" {
		sortBy = "created_at"
	}
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "desc"
	}

	db := tenantdb.For(c, h.db)
	fu := newFollowUpSQL(db, time.Now())

	baseQuery := fu.join(db.Model(&clinical_models.Patient{}))
	if search != "" {
		like := "%" + search + "%"
		baseQuery = baseQuery.Where(
			"patients.full_name ILIKE ? OR patients.document ILIKE ? OR patients.phone ILIKE ?",
			like, like, like,
		)
	}

	var order clause.Expr
	if pendingFollowUp {
		// The latest record has a doctor-suggested date and no upcoming
		// appointment hides it (same rule as the next appointment column).
		baseQuery = baseQuery.
			Where("patients.follow_up_enabled = ?", true).
			Where(latestRecordAlias+".next_appointment_date IS NOT NULL").
			Where("COALESCE("+latestRecordAlias+".next_appointment_status, '') <> ?", "not_required").
			Where(fu.notUpcoming())
		order = clause.Expr{SQL: latestRecordAlias + ".next_appointment_date ASC, patients.id DESC"}
		limit = 1000
		offset = 0
	} else {
		order = fu.listOrder("patients." + sortBy + " " + sortOrder)
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		h.logger.Error("Failed to count patients", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientNotFound)
	}

	var patients []clinical_models.Patient
	err := baseQuery.
		Select("patients.*").
		Order(clause.OrderBy{Expression: order}).
		Limit(limit).
		Offset(offset).
		Preload("MedicalRecords", func(db *gorm.DB) *gorm.DB {
			return db.Where("medical_records.id = " + latestRecordIDSQL("medical_records.patient_id"))
		}).
		Preload("MedicalRecords.SOAPRecord").
		Preload("Appointments", func(db *gorm.DB) *gorm.DB {
			return db.Where("status IN ? AND date >= ?", upcomingAppointmentStatuses, fu.now).Order("date ASC")
		}).
		Find(&patients).Error
	if err == nil {
		err = fu.fill(db, patients)
	}
	if err != nil {
		h.logger.Error("Failed to fetch patients with followup", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientNotFound)
	}

	return envelope.PagedSuccessResponse(patients, int(total), page, limit, "clinical.patient.followup.success")
}

// maxBulkPatientDelete caps the ids of one bulk delete.
const maxBulkPatientDelete = 1000

// DeleteMultiplePatients deletes the selected patients of the tenant (ids of
// another tenant are ignored by the tenant-bound handle) and responds with the
// remaining list. Each patient is deleted as its own loaded row so the audit
// callback records a DELETE per patient, with its values.
func (h *PatientHandler) DeleteMultiplePatients(c *gin.Context) envelope.Response {
	var deleteJSON clinical_dto.DeletePatientsDTO
	if err := c.ShouldBind(&deleteJSON); err != nil || len(deleteJSON.IdList) == 0 || len(deleteJSON.IdList) > maxBulkPatientDelete {
		h.logger.Error("Invalid delete multiple request", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}

	db := tenantdb.For(c, h.db)
	var patients []clinical_models.Patient
	if err := db.Where("id IN ?", deleteJSON.IdList).Find(&patients).Error; err != nil {
		h.logger.Error("Failed to load patients to delete", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientDeleteError)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		for i := range patients {
			if err := tx.Delete(&patients[i]).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		h.logger.Error("Failed to delete patients", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientDeleteError)
	}

	// The remaining list, with the delete message (shown as the toast).
	resp := h.GetAllPatientsWithLastFollowUp(c)
	if resp.Code == http.StatusOK {
		resp.Message = "clinical.patient.delete.success"
	}
	return resp
}

// maxBulkWhatsAppOptIn caps the ids of one bulk consent change.
const maxBulkWhatsAppOptIn = 1000

// BulkWhatsAppOptIn sets or clears WhatsApp consent on the selected patients
// (source "bulk"). Ids of another tenant (or unknown) are ignored by the
// tenant-bound handle; patients already at the value are left alone.
// Opting in skips patients who opted out by replying STOP (source
// "whatsapp_stop"): re-subscribing them must be a deliberate, one-by-one
// change on their record. Responds {updated, skipped_opted_out}.
func (h *PatientHandler) BulkWhatsAppOptIn(c *gin.Context) envelope.Response {
	var req clinical_dto.BulkWhatsAppOptInDTO
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 || len(req.IDs) > maxBulkWhatsAppOptIn {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}
	db := tenantdb.For(c, h.db)

	var skipped int64
	if *req.OptIn {
		if err := db.Model(&clinical_models.Patient{}).
			Where("id IN ? AND whatsapp_opt_in = ? AND whatsapp_opt_in_source = ?", req.IDs, false, clinical_models.WhatsAppOptInSourceStop).
			Count(&skipped).Error; err != nil {
			h.logger.Error("Failed to count opted-out patients", zap.Error(err))
			return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientUpdateError)
		}
	}

	q := db.Model(&clinical_models.Patient{}).Where("id IN ? AND whatsapp_opt_in <> ?", req.IDs, *req.OptIn)
	if *req.OptIn {
		q = q.Where("COALESCE(whatsapp_opt_in_source, '') <> ?", clinical_models.WhatsAppOptInSourceStop)
	}
	res := q.Updates(map[string]any{
		"whatsapp_opt_in":        *req.OptIn,
		"whatsapp_opt_in_at":     time.Now(),
		"whatsapp_opt_in_source": clinical_models.WhatsAppOptInSourceBulk,
	})
	if res.Error != nil {
		h.logger.Error("Failed to update patients' WhatsApp consent", zap.Error(res.Error))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientUpdateError)
	}
	msg := "clinical.patient.whatsapp_opt_in.bulk.success"
	if skipped > 0 {
		msg = "clinical.patient.whatsapp_opt_in.bulk.skipped_opted_out"
	}
	return envelope.SuccessResponse(clinical_dto.BulkWhatsAppOptInResponse{Updated: res.RowsAffected, SkippedOptedOut: skipped}, msg)
}

func (h *PatientHandler) GetPatientByID(c *gin.Context) envelope.Response {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		h.logger.Error("Invalid patient ID", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}

	var patient clinical_models.Patient
	if err := tenantdb.For(c, h.db).First(&patient, id).Error; err != nil {
		h.logger.Error("Failed to find patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrClinicalPatientNotFound)
	}

	if err := h.fillPatientFollowUp(tenantdb.For(c, h.db), &patient); err != nil {
		h.logger.Error("Failed to compute patient follow-up", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientNotFound)
	}

	audit.RecordAccess(h.db, c, "patients", patient.ID, &patient.ID)

	return envelope.SuccessResponse(patient, "clinical.patient.found")
}

func (h *PatientHandler) UpdatePatientCritical(c *gin.Context) envelope.Response {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		h.logger.Error("Invalid patient ID", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}

	var patient clinical_models.Patient
	if err := tenantdb.For(c, h.db).First(&patient, id).Error; err != nil {
		h.logger.Error("Failed to find patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrClinicalPatientNotFound)
	}

	if err := tenantdb.For(c, h.db).Model(&patient).Update("critical", true).Error; err != nil {
		h.logger.Error("Failed to update patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientUpdateError)
	}

	if err := tenantdb.For(c, h.db).First(&patient, id).Error; err != nil {
		h.logger.Error("Failed to fetch updated patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientNotFound)
	}

	h.logger.Info("Patient marked as critical",
		zap.Uint("patient_id", patient.ID),
		zap.String("patient_name", patient.FirstName+" "+patient.LastName),
	)

	return envelope.SuccessResponse(patient, "clinical.patient.critical.success")
}

func (h *PatientHandler) UpdatePatientCriticalRevert(c *gin.Context) envelope.Response {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		h.logger.Error("Invalid patient ID", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}

	var patient clinical_models.Patient
	if err := tenantdb.For(c, h.db).First(&patient, id).Error; err != nil {
		h.logger.Error("Failed to find patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrClinicalPatientNotFound)
	}

	if err := tenantdb.For(c, h.db).Model(&patient).Update("critical", false).Error; err != nil {
		h.logger.Error("Failed to update patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientUpdateError)
	}

	if err := tenantdb.For(c, h.db).First(&patient, id).Error; err != nil {
		h.logger.Error("Failed to fetch updated patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientNotFound)
	}

	h.logger.Info("Patient critical status reverted",
		zap.Uint("patient_id", patient.ID),
		zap.String("patient_name", patient.FirstName+" "+patient.LastName),
	)

	return envelope.SuccessResponse(patient, "clinical.patient.critical_revert.success")
}

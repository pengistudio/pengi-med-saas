package y2026

import (
	"fmt"
	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantdb"

	"gorm.io/gorm"
)

func init() {
	// Gives the patients already in the system a monthly visit frequency
	// (Patient.FollowUpMonths, added by AutoMigrate as NULL = none). With it,
	// a patient whose last visit was a month ago or more shows as needing
	// follow-up (yellow) in the patient list, and the rest turn yellow once a
	// month has passed since their last visit.
	//
	// Only patients with at least one visit get it: without a visit there is
	// nothing to follow up. Patients discharged on their last visit
	// (next_appointment_status = not_required) are left out. New patients get
	// whatever frequency is set when they are created. Runs once, like every
	// code migration; a fresh database has no patients.
	database.GlobalDBMap["DB20261202_1"] = database.DBExecute{
		ID: "DB20261202_1",
		Execute: func(db *gorm.DB) error {
			result := tenantdb.System(db).Exec(`
				UPDATE patients SET follow_up_months = 1
				WHERE follow_up_months IS NULL
				AND deleted_at IS NULL
				AND EXISTS (
					SELECT 1 FROM medical_records mr
					WHERE mr.id = (
						SELECT mr2.id FROM medical_records mr2
						WHERE mr2.patient_id = patients.id AND mr2.deleted_at IS NULL
						ORDER BY mr2.date DESC, mr2.id DESC
						LIMIT 1
					)
					AND COALESCE(mr.next_appointment_status, '') != 'not_required'
				)`)
			if result.Error != nil {
				return fmt.Errorf("failed to set the patients' follow-up frequency: %w", result.Error)
			}
			fmt.Printf("✅ Patients: follow-up frequency set to 1 month on %d\n", result.RowsAffected)
			return nil
		},
	}
}

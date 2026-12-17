package clinical_models

import (
	"time"

	"gorm.io/gorm"
)

// Kinds of ImportBatch.
const (
	ImportKindPatients = "patients"
	ImportKindRecords  = "records"
)

// ImportBatch is one confirmed import of patients or past consultations from
// an Excel/CSV file. The rows it created carry its id in import_id
// (Patient.ImportID, MedicalRecord.ImportID); undoing it soft-deletes them and
// sets UndoneAt, keeping the batch in the history.
type ImportBatch struct {
	gorm.Model
	TenantID uint   `json:"tenant_id" gorm:"index"`
	Kind     string `json:"kind"` // ImportKind* values
	FileName string `json:"file_name"`
	UserID   uint   `json:"user_id"`
	// UserName is who imported, as it was then (not joined to users).
	UserName string     `json:"user_name"`
	Imported int        `json:"imported"` // rows created
	Skipped  int        `json:"skipped"`  // rows with errors or duplicates
	UndoneAt *time.Time `json:"undone_at"`
}

func (ImportBatch) IsAuditable() bool { return true }

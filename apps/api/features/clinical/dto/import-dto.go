package dto

import (
	"pengi-med-saas/features/clinical/dataimport"
	clinical_models "pengi-med-saas/features/clinical/models"
)

// ImportDefaults are values for the whole file (multipart field "defaults",
// JSON): the institution of patients without one, and the doctor of the
// imported consultations.
type ImportDefaults struct {
	Institution string `json:"institution"`
	DoctorID    *uint  `json:"doctor_id"`
}

// ImportInspectResponse answers POST /clinical/imports/inspect.
type ImportInspectResponse struct {
	Headers   []string           `json:"headers"`
	Sample    [][]string         `json:"sample"`
	TotalRows int                `json:"total_rows"`
	Suggested dataimport.Mapping `json:"suggested"`
	Fields    []dataimport.Field `json:"fields"`
}

// Row statuses of ImportRowResult.
const (
	ImportRowError     = "error"
	ImportRowDuplicate = "duplicate"
	ImportRowWarning   = "warning"
)

// ImportRowResult is a row that is not imported as is: an error or a
// duplicate (skipped), or a warning (imported, with something ignored).
type ImportRowResult struct {
	Row      int      `json:"row"` // row number in the spreadsheet; the header is row 1
	Status   string   `json:"status"`
	Messages []string `json:"messages"` // i18n keys
}

// ImportPlan is the plan's patient quota against the import. For
// consultations there is no quota: Limit is -1.
type ImportPlan struct {
	Limit    int64 `json:"limit"` // -1 = no limit
	Current  int64 `json:"current"`
	Incoming int64 `json:"incoming"`
	Exceeded bool  `json:"exceeded"`
}

// ImportPreviewResponse answers POST /clinical/imports/preview. Valid counts
// the rows that would be imported, warnings included.
type ImportPreviewResponse struct {
	Total      int               `json:"total"`
	Valid      int               `json:"valid"`
	Duplicates int               `json:"duplicates"`
	Errors     int               `json:"errors"`
	Rows       []ImportRowResult `json:"rows"`
	Plan       ImportPlan        `json:"plan"`
}

// ImportConfirmResponse answers POST /clinical/imports: the batch created and
// the rows skipped (errors and duplicates).
type ImportConfirmResponse struct {
	Batch    clinical_models.ImportBatch `json:"batch"`
	Rejected []ImportRowResult           `json:"rejected"`
}

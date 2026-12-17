package clinical_handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	"pengi-med-saas/features/clinical/dataimport"
	clinical_dto "pengi-med-saas/features/clinical/dto"
	clinical_models "pengi-med-saas/features/clinical/models"
	auth_middleware "pengi-med-saas/features/users/middleware"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Import of patients and past consultations from Excel/CSV
// (docs/superpowers/plans/2026-12-16-importar-pacientes-consultas.md). Nothing
// is kept between steps: preview and confirm get the file and the mapping
// again and run the same validation (validateImport).

// importFormOverhead is room for the multipart form's other fields.
const importFormOverhead = 1 << 20

// importSampleRows is how many rows inspect returns.
const importSampleRows = 5

// importHistoryLimit is how many batches the history lists.
const importHistoryLimit = 200

type ImportHandler struct {
	db     *gorm.DB
	logger *zap.Logger
}

func NewImportHandler(db *gorm.DB, logger *zap.Logger) *ImportHandler {
	return &ImportHandler{db: db, logger: logger}
}

// importRequest is a parsed multipart import request.
type importRequest struct {
	kind     string
	fileName string
	table    *dataimport.Table
	mapping  dataimport.Mapping
	defaults clinical_dto.ImportDefaults
}

func validImportKind(kind string) bool {
	return kind == clinical_models.ImportKindPatients || kind == clinical_models.ImportKindRecords
}

// readImportRequest reads kind and the file (capped at dataimport.MaxFileSize)
// and, with withMapping, the mapping and defaults, checking the mapping
// against the file's columns.
func readImportRequest(c *gin.Context, withMapping bool) (*importRequest, *envelope.Response) {
	fail := func(status int, key string, code core_errors.AppError) (*importRequest, *envelope.Response) {
		resp := envelope.ErrorResponse(status, key, code)
		return nil, &resp
	}
	tooLarge := func() (*importRequest, *envelope.Response) {
		return fail(http.StatusRequestEntityTooLarge, "clinical.import.file.too_large", core_errors.ErrClinicalImportTooLarge)
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, dataimport.MaxFileSize+importFormOverhead)
	if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return tooLarge()
		}
		return fail(http.StatusBadRequest, "clinical.import.file.required", core_errors.ErrClinicalInvalidRequest)
	}
	defer c.Request.MultipartForm.RemoveAll()

	req := &importRequest{kind: c.PostForm("kind")}
	if !validImportKind(req.kind) {
		return fail(http.StatusBadRequest, "clinical.import.kind.invalid", core_errors.ErrClinicalInvalidRequest)
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		return fail(http.StatusBadRequest, "clinical.import.file.required", core_errors.ErrClinicalInvalidRequest)
	}
	defer file.Close()
	if header.Size > dataimport.MaxFileSize {
		return tooLarge()
	}
	data, err := io.ReadAll(io.LimitReader(file, dataimport.MaxFileSize+1))
	if err != nil {
		return fail(http.StatusBadRequest, "clinical.import.file.unreadable", core_errors.ErrClinicalImportInvalidFile)
	}
	if len(data) > dataimport.MaxFileSize {
		return tooLarge()
	}
	req.fileName = filepath.Base(header.Filename)
	req.table, err = dataimport.Read(req.fileName, data)
	switch {
	case errors.Is(err, dataimport.ErrTooManyRows):
		return fail(http.StatusBadRequest, "clinical.import.file.too_many_rows", core_errors.ErrClinicalImportTooManyRows)
	case errors.Is(err, dataimport.ErrTooManyColumns):
		return fail(http.StatusBadRequest, "clinical.import.file.too_many_columns", core_errors.ErrClinicalImportTooManyColumns)
	case errors.Is(err, dataimport.ErrEmpty):
		return fail(http.StatusBadRequest, "clinical.import.file.empty", core_errors.ErrClinicalImportEmpty)
	case err != nil:
		return fail(http.StatusBadRequest, "clinical.import.file.unreadable", core_errors.ErrClinicalImportInvalidFile)
	}

	if !withMapping {
		return req, nil
	}
	if err := json.Unmarshal([]byte(c.PostForm("mapping")), &req.mapping); err != nil || !validMapping(req.kind, req.mapping, len(req.table.Headers)) {
		return fail(http.StatusBadRequest, "clinical.import.mapping.invalid", core_errors.ErrClinicalImportInvalidMapping)
	}
	if raw := c.PostForm("defaults"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &req.defaults); err != nil {
			return fail(http.StatusBadRequest, "clinical.import.mapping.invalid", core_errors.ErrClinicalImportInvalidMapping)
		}
	}
	for _, f := range dataimport.Fields(req.kind) {
		if _, ok := req.mapping[f.Key]; f.Required && !ok {
			return fail(http.StatusBadRequest, "clinical.import.mapping.required_missing", core_errors.ErrClinicalImportInvalidMapping)
		}
	}
	return req, nil
}

// validMapping: known fields of kind, columns inside the file, no column used
// twice.
func validMapping(kind string, mapping dataimport.Mapping, columns int) bool {
	used := map[int]bool{}
	for key, col := range mapping {
		if !dataimport.HasField(kind, key) || col < 0 || col >= columns || used[col] {
			return false
		}
		used[col] = true
	}
	return true
}

// Inspect reads the file and proposes a column mapping (POST
// /clinical/imports/inspect: file, kind). Saves nothing.
func (h *ImportHandler) Inspect(c *gin.Context) envelope.Response {
	req, fail := readImportRequest(c, false)
	if fail != nil {
		return *fail
	}
	sample := make([][]string, 0, importSampleRows)
	for i := 0; i < len(req.table.Rows) && i < importSampleRows; i++ {
		sample = append(sample, req.table.Rows[i].Cells)
	}
	return envelope.SuccessResponse(clinical_dto.ImportInspectResponse{
		Headers:   req.table.Headers,
		Sample:    sample,
		TotalRows: len(req.table.Rows),
		Suggested: dataimport.Suggest(req.kind, req.table.Headers),
		Fields:    dataimport.Fields(req.kind),
	}, "clinical.import.inspect.success")
}

// Preview validates every row against the clinic's data (POST
// /clinical/imports/preview: file, kind, mapping, defaults). Saves nothing.
func (h *ImportHandler) Preview(c *gin.Context) envelope.Response {
	req, fail := readImportRequest(c, true)
	if fail != nil {
		return *fail
	}
	db := tenantdb.For(c, h.db)
	v, resp := h.validate(c, db, req)
	if resp != nil {
		return *resp
	}
	return envelope.SuccessResponse(v.preview(), "clinical.import.preview.success")
}

// Confirm validates the file again and saves its valid rows in one
// transaction (POST /clinical/imports, same fields as preview). Over the
// plan's patient limit nothing is saved.
func (h *ImportHandler) Confirm(c *gin.Context) envelope.Response {
	req, fail := readImportRequest(c, true)
	if fail != nil {
		return *fail
	}
	db := tenantdb.For(c, h.db)
	batch := clinical_models.ImportBatch{
		TenantID: tenantdb.TenantID(c),
		Kind:     req.kind,
		FileName: req.fileName,
	}
	if uid, username, ok := auth_middleware.GetUserFromContext(c); ok {
		batch.UserID = uint(uid)
		batch.UserName = username
	}

	// Validation, duplicates, quota and inserts run in one transaction under
	// the clinic's import lock, so two confirms of the same file (a double
	// click) can't both pass the duplicate check.
	var v *importValidation
	var refused *envelope.Response
	errRefused := errors.New("import refused")
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockImports(tx, batch.TenantID); err != nil {
			return err
		}
		var resp *envelope.Response
		if v, resp = h.validate(c, tx, req); resp != nil {
			refused = resp
			return errRefused
		}
		if v.valid() == 0 {
			r := envelope.ErrorResponse(http.StatusBadRequest, "clinical.import.nothing_to_import", core_errors.ErrClinicalImportNothingToImport)
			refused = &r
			return errRefused
		}
		if v.plan.Exceeded {
			r := envelope.ErrorResponse(http.StatusForbidden, "plan.limit.patients", core_errors.ErrPlanLimitPatients)
			refused = &r
			return errRefused
		}
		batch.Imported = v.valid()
		batch.Skipped = len(v.rejected())
		if err := tx.Create(&batch).Error; err != nil {
			return err
		}
		if req.kind == clinical_models.ImportKindPatients {
			return savePatients(tx, batch.ID, v.patients)
		}
		return saveRecords(tx, batch.ID, v.records)
	})
	if errors.Is(err, errRefused) {
		return *refused
	}
	if err != nil {
		h.logger.Error("Failed to save import", zap.String("kind", req.kind), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "clinical.import.save.error", core_errors.ErrClinicalImportError)
	}
	h.logger.Info("Import saved", zap.Uint("batch", batch.ID), zap.String("kind", req.kind), zap.Int("imported", batch.Imported))
	return envelope.SuccessResponse(clinical_dto.ImportConfirmResponse{Batch: batch, Rejected: v.rejected()}, "clinical.import.create.success")
}

// lockImports serializes the clinic's import confirms and undos until tx ends
// (Postgres advisory lock, as features/portal/services/booking.go; a no-op on
// other databases, which only run the tests).
func lockImports(tx *gorm.DB, tenantID uint) error {
	if tx.Dialector.Name() != "postgres" {
		return nil
	}
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "clinical-import:%d", tenantID)
	return tx.Exec("SELECT pg_advisory_xact_lock(?)", int64(h.Sum64())).Error
}

// importBatchSize is how many rows go in one INSERT.
const importBatchSize = 200

// savePatients creates the batch's patients. WhatsApp consent stays off
// (zero value) and no update follows the insert, so updated_at = created_at
// until someone edits them (what undo checks).
func savePatients(tx *gorm.DB, batchID uint, patients []clinical_models.Patient) error {
	for i := range patients {
		patients[i].ImportID = &batchID
		patients[i].WhatsAppOptIn = false
	}
	return tx.CreateInBatches(&patients, importBatchSize).Error
}

// saveRecords creates the batch's consultations (with their SOAP and vital
// signs). next_appointment_status has a column default ('pending') that an
// empty value doesn't override on insert, so it is cleared afterwards with
// UpdateColumn (which leaves updated_at alone): an imported consultation has
// no next-appointment state.
func saveRecords(tx *gorm.DB, batchID uint, records []clinical_models.MedicalRecord) error {
	// Every row the import writes (record, SOAP, vital signs) carries the same
	// created_at = updated_at, so undo can tell rows added or edited later.
	now := time.Now().Truncate(time.Microsecond)
	// Each row gets its SOAP even when empty: GORM skips saving an empty
	// associated struct, so they are created first and linked by id.
	soaps := make([]clinical_models.SOAPRecord, len(records))
	for i := range records {
		soaps[i] = records[i].SOAPRecord
		soaps[i].CreatedAt, soaps[i].UpdatedAt = now, now
		records[i].CreatedAt, records[i].UpdatedAt = now, now
		if vs := records[i].VitalSigns; vs != nil {
			vs.CreatedAt, vs.UpdatedAt = now, now
		}
	}
	if err := tx.CreateInBatches(&soaps, importBatchSize).Error; err != nil {
		return err
	}
	for i := range records {
		records[i].ImportID = &batchID
		records[i].SOAPRecord = soaps[i]
		records[i].SOAPRecordID = soaps[i].ID
	}
	if err := tx.Omit("SOAPRecord").CreateInBatches(&records, importBatchSize).Error; err != nil {
		return err
	}
	return tx.Model(&clinical_models.MedicalRecord{}).
		Where("import_id = ?", batchID).
		UpdateColumn("next_appointment_status", "").Error
}

// ListImports is the clinic's import history, newest first (GET
// /clinical/imports).
func (h *ImportHandler) ListImports(c *gin.Context) envelope.Response {
	var batches []clinical_models.ImportBatch
	if err := tenantdb.For(c, h.db).Order("id DESC").Limit(importHistoryLimit).Find(&batches).Error; err != nil {
		h.logger.Error("Failed to list imports", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}
	return envelope.SuccessResponse(batches, "clinical.import.list.success")
}

// importTranslator is the request's translator (set by the i18n middleware);
// without one keys come back as they are.
func importTranslator(c *gin.Context) func(string) string {
	if v, ok := c.Get("translator"); ok {
		if fn, ok := v.(func(string) string); ok {
			return fn
		}
	}
	return func(key string) string { return key }
}

// DownloadTemplate serves an empty .xlsx with one column per field of kind,
// named in the request's language (GET /clinical/imports/template?kind=). Not
// wrapped in envelope.Handle: it writes the file itself.
func (h *ImportHandler) DownloadTemplate(c *gin.Context) {
	kind := c.Query("kind")
	if !validImportKind(kind) {
		envelope.Write(c, envelope.ErrorResponse(http.StatusBadRequest, "clinical.import.kind.invalid", core_errors.ErrClinicalInvalidRequest))
		return
	}
	data, err := importTemplate(kind, importTranslator(c))
	if err != nil {
		h.logger.Error("Failed to build import template", zap.Error(err))
		envelope.Write(c, envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal))
		return
	}
	name := importTranslator(c)("clinical.import.template.file_name." + kind)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name+".xlsx"))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

func importTemplate(kind string, tr func(string) string) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	bold, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, err
	}
	text, err := f.NewStyle(&excelize.Style{NumFmt: 49}) // "@"
	if err != nil {
		return nil, err
	}
	for i, fl := range dataimport.Fields(kind) {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, err
		}
		if err := f.SetCellValue(sheet, cell, tr(fl.LabelKey)); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(sheet, cell, cell, bold); err != nil {
			return nil, err
		}
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheet, col, col, 22)
		if fl.Key == dataimport.FieldDocument {
			// Text, so Excel keeps a cédula's leading zero.
			_ = f.SetColStyle(sheet, col, text)
			_ = f.SetCellStyle(sheet, cell, cell, bold)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

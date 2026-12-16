package y2026

import (
	"fmt"
	"sort"
	"strconv"

	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantdb"
	billing_models "pengi-med-saas/features/billing/models"

	"gorm.io/gorm"
)

const uniqueSriDocumentNumbersID = "DB20261216_1"

// sriDocumentCodes is the counter document type of each comprobante table.
var sriDocumentCodes = map[string]string{
	"invoices":     "01",
	"credit_notes": billing_models.CreditNoteDocumentCode,
	"debit_notes":  billing_models.DebitNoteDocumentCode,
}

// A comprobante's number (establecimiento-punto-secuencial) and its access key
// identify it before the SRI, per tenant and ambiente: two live documents
// must never share them (R3). Each table holds one document type, so the
// type is the table. Partial unique indexes (live rows only, like
// idx_invoice_counters_scope), valid on Postgres and SQLite:
//
//   - idx_<table>_number: tenant, establecimiento, punto, secuencial, ambiente;
//   - idx_<table>_access_key: access key, when it has one.
//
// Duplicates already stored are resolved first where it is safe: a draft
// that was never signed (no access key) gets a fresh sequential from its
// counter, past every number used in its scope; the oldest live document of a
// number keeps it. Documents with an access key are never renumbered (ADR
// 0001): if such duplicates remain, that index is skipped with a warning
// instead of failing startup for every tenant, and the data needs a person.
func init() {
	database.GlobalDBMap[uniqueSriDocumentNumbersID] = database.DBExecute{
		ID: uniqueSriDocumentNumbersID,
		Execute: func(db *gorm.DB) error {
			sys := tenantdb.System(db)
			for _, table := range sriDocumentTables {
				if err := renumberDuplicateDrafts(sys, table); err != nil {
					return err
				}
				if err := createUniqueIndexUnlessDuplicated(sys, table, "number",
					"tenant_id, establishment_code, emission_point_code, sequential, sri_environment",
					"deleted_at IS NULL",
					`SELECT COUNT(*) FROM (SELECT 1 FROM %[1]s WHERE deleted_at IS NULL
						GROUP BY tenant_id, establishment_code, emission_point_code, sequential, sri_environment
						HAVING COUNT(*) > 1) d`); err != nil {
					return err
				}
				if err := createUniqueIndexUnlessDuplicated(sys, table, "access_key", "access_key",
					"deleted_at IS NULL AND access_key IS NOT NULL",
					`SELECT COUNT(*) FROM (SELECT 1 FROM %[1]s WHERE deleted_at IS NULL AND access_key IS NOT NULL
						GROUP BY access_key HAVING COUNT(*) > 1) d`); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// sriNumberedRow is a live document's number, as the dedupe reads it.
type sriNumberedRow struct {
	ID                uint
	TenantID          uint
	EstablishmentCode string
	EmissionPointCode string
	Sequential        string
	SriEnvironment    string
	Status            string
	AccessKey         *string
}

// renumberDuplicateDrafts gives every never-signed draft that shares its
// number with an older live document of table a new sequential.
func renumberDuplicateDrafts(db *gorm.DB, table string) error {
	var rows []sriNumberedRow
	if err := db.Table(table).Where("deleted_at IS NULL").Order("id").
		Select("id", "tenant_id", "establishment_code", "emission_point_code", "sequential", "sri_environment", "status", "access_key").
		Find(&rows).Error; err != nil {
		return fmt.Errorf("failed to read %s numbers: %w", table, err)
	}
	type number struct {
		tenant                    uint
		establishment, point, env string
		sequential                string
	}
	type scope struct {
		tenant                    uint
		establishment, point, env string
	}
	seen := map[number]bool{}
	highest := map[scope]int{}
	for _, r := range rows {
		n, _ := strconv.Atoi(r.Sequential)
		s := scope{r.TenantID, r.EstablishmentCode, r.EmissionPointCode, r.SriEnvironment}
		highest[s] = max(highest[s], n)
	}
	// Documents that may not be renumbered claim their number first, then the
	// oldest draft; later drafts on a taken number are renumbered.
	renumberable := func(r sriNumberedRow) bool {
		return r.AccessKey == nil && r.Status == billing_models.InvoiceStatusDraft
	}
	sort.SliceStable(rows, func(i, j int) bool { return !renumberable(rows[i]) && renumberable(rows[j]) })
	renumbered := 0
	for _, r := range rows {
		k := number{r.TenantID, r.EstablishmentCode, r.EmissionPointCode, r.SriEnvironment, r.Sequential}
		if !seen[k] {
			seen[k] = true
			continue
		}
		if !renumberable(r) {
			continue // sent or about to be: never renumbered (ADR 0001)
		}
		s := scope{r.TenantID, r.EstablishmentCode, r.EmissionPointCode, r.SriEnvironment}
		next, err := bumpCounter(db, sriDocumentCodes[table], r, highest[s])
		if err != nil {
			return fmt.Errorf("failed to renumber %s %d: %w", table, r.ID, err)
		}
		highest[s] = next
		seq := fmt.Sprintf("%09d", next)
		if err := db.Table(table).Where("id = ?", r.ID).Update("sequential", seq).Error; err != nil {
			return fmt.Errorf("failed to renumber %s %d: %w", table, r.ID, err)
		}
		seen[number{r.TenantID, r.EstablishmentCode, r.EmissionPointCode, r.SriEnvironment, seq}] = true
		renumbered++
	}
	if renumbered > 0 {
		fmt.Printf("✅ Renumbered %d duplicate draft %s.\n", renumbered, table)
	}
	return nil
}

// bumpCounter moves the counter of r's scope past both its own number and
// floor (the highest sequential already in the table) and returns the number
// it hands out.
func bumpCounter(db *gorm.DB, documentType string, r sriNumberedRow, floor int) (int, error) {
	var counter billing_models.InvoiceCounter
	err := db.Where(billing_models.InvoiceCounter{TenantID: r.TenantID, DocumentType: documentType,
		Establishment: r.EstablishmentCode, EmissionPoint: r.EmissionPointCode, SriEnvironment: r.SriEnvironment}).
		FirstOrCreate(&counter).Error
	if err != nil {
		return 0, err
	}
	next := max(counter.CurrentNumber, floor) + 1
	if err := db.Model(&counter).Update("current_number", next).Error; err != nil {
		return 0, err
	}
	return next, nil
}

// createUniqueIndexUnlessDuplicated creates idx_<table>_<name> unless
// duplicateQuery (formatted with the table) still finds duplicates.
func createUniqueIndexUnlessDuplicated(db *gorm.DB, table, name, columns, where, duplicateQuery string) error {
	var duplicates int64
	if err := db.Raw(fmt.Sprintf(duplicateQuery, table)).Scan(&duplicates).Error; err != nil {
		return fmt.Errorf("failed to look for duplicate %s %s: %w", table, name, err)
	}
	index := fmt.Sprintf("idx_%s_%s", table, name)
	if duplicates > 0 {
		fmt.Printf("⚠️  %s not created: %d duplicated %s among %s already sent; fix them by hand and create it.\n", index, duplicates, name, table)
		return nil
	}
	if err := db.Exec(fmt.Sprintf("CREATE UNIQUE INDEX IF NOT EXISTS %s ON %s (%s) WHERE %s", index, table, columns, where)).Error; err != nil {
		return fmt.Errorf("failed to create %s: %w", index, err)
	}
	return nil
}

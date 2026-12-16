package y2026

import (
	"fmt"

	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantdb"
	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"gorm.io/gorm"
)

const splitSriEnvironmentID = "DB20261215_3"

// sriDocumentTables are the comprobantes that carry an access key and, now, a
// sri_environment of their own.
var sriDocumentTables = []string{"invoices", "credit_notes", "debit_notes"}

// The SRI ambiente moves from the server (SRI_ENV) to each tenant and each
// document (docs/adr/0006-ambiente-sri-por-tenant.md). AutoMigrate already
// added tenants.sri_environment, the documents' sri_environment and
// invoice_counters.sri_environment, all defaulting to "test". This:
//
//  1. Marks as producción every document whose access key says so (digit 24
//     = "2"): its key, XML and RIDE must keep naming the ambiente it was
//     issued in. Documents without a key stay "test".
//  2. Moves to producción the tenants that have such documents, so their next
//     documents continue there. Every other tenant starts in pruebas; only the
//     backoffice moves it (production had no documents when this ran).
//  3. Gives each counter scope (tenant, document type, establecimiento, punto)
//     that already numbered producción documents a "prod" counter at the same
//     number, so neither ambiente ever reuses a sequential issued before the
//     split. Scopes that only tested get a clean producción counter.
//  4. Keeps one counter per scope and ambiente (the highest number; the rest
//     are soft-deleted) and adds the partial unique index that guarantees it.
//     Raw SQL instead of a struct tag: AutoMigrate runs first and would fail
//     on duplicates.
//
// Every step is idempotent; it also runs on a fresh database (baseline),
// where only the index does anything.
func init() {
	database.GlobalDBMap[splitSriEnvironmentID] = database.DBExecute{
		ID: splitSriEnvironmentID,
		Execute: func(db *gorm.DB) error {
			sys := tenantdb.System(db)
			for _, table := range sriDocumentTables {
				if err := sys.Exec(fmt.Sprintf(`UPDATE %s SET sri_environment = ?
					WHERE sri_environment <> ? AND access_key IS NOT NULL
					  AND LENGTH(access_key) = 49 AND SUBSTR(access_key, 24, 1) = '2'`, table),
					tenant_models.SriEnvironmentProd, tenant_models.SriEnvironmentProd).Error; err != nil {
					return fmt.Errorf("failed to mark producción %s: %w", table, err)
				}
				if err := sys.Exec(fmt.Sprintf(`UPDATE tenants SET sri_environment = ?
					WHERE sri_environment <> ? AND id IN (SELECT tenant_id FROM %s WHERE sri_environment = ?)`, table),
					tenant_models.SriEnvironmentProd, tenant_models.SriEnvironmentProd, tenant_models.SriEnvironmentProd).Error; err != nil {
					return fmt.Errorf("failed to move tenants with producción %s: %w", table, err)
				}
			}
			if err := seedProductionCounters(sys); err != nil {
				return err
			}
			if err := dedupeInvoiceCounters(sys); err != nil {
				return err
			}
			if err := sys.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_invoice_counters_scope
				ON invoice_counters (tenant_id, document_type, establishment, emission_point, sri_environment)
				WHERE deleted_at IS NULL`).Error; err != nil {
				return fmt.Errorf("failed to create idx_invoice_counters_scope: %w", err)
			}
			return nil
		},
	}
}

// counterScope is a counter's key without its ambiente.
type counterScope struct {
	TenantID      uint
	DocumentType  string
	Establishment string
	EmissionPoint string
}

// seedProductionCounters copies each pre-split counter whose scope numbered a
// producción document into a "prod" counter, unless one exists.
func seedProductionCounters(db *gorm.DB) error {
	var counters []billing_models.InvoiceCounter
	// Highest number first: a scope with duplicate counters (removed below) is
	// copied at its highest, never below a sequential already issued.
	if err := db.Where("sri_environment = ?", tenant_models.SriEnvironmentTest).
		Order("current_number DESC, id ASC").Find(&counters).Error; err != nil {
		return fmt.Errorf("failed to read invoice counters: %w", err)
	}
	documentTables := map[string]string{"01": "invoices", billing_models.CreditNoteDocumentCode: "credit_notes", billing_models.DebitNoteDocumentCode: "debit_notes"}
	for _, c := range counters {
		table, ok := documentTables[c.DocumentType]
		if !ok {
			continue
		}
		var prodDocs int64
		if err := db.Table(table).Where("tenant_id = ? AND establishment_code = ? AND emission_point_code = ? AND sri_environment = ?",
			c.TenantID, c.Establishment, c.EmissionPoint, tenant_models.SriEnvironmentProd).Count(&prodDocs).Error; err != nil {
			return fmt.Errorf("failed to count producción %s: %w", table, err)
		}
		if prodDocs == 0 {
			continue
		}
		var existing int64
		if err := db.Model(&billing_models.InvoiceCounter{}).Where("tenant_id = ? AND document_type = ? AND establishment = ? AND emission_point = ? AND sri_environment = ?",
			c.TenantID, c.DocumentType, c.Establishment, c.EmissionPoint, tenant_models.SriEnvironmentProd).Count(&existing).Error; err != nil {
			return fmt.Errorf("failed to read producción counters: %w", err)
		}
		if existing > 0 {
			continue
		}
		prod := billing_models.InvoiceCounter{TenantID: c.TenantID, DocumentType: c.DocumentType, Establishment: c.Establishment,
			EmissionPoint: c.EmissionPoint, SriEnvironment: tenant_models.SriEnvironmentProd, CurrentNumber: c.CurrentNumber}
		if err := db.Create(&prod).Error; err != nil {
			return fmt.Errorf("failed to create producción counter: %w", err)
		}
	}
	return nil
}

// dedupeInvoiceCounters keeps, per scope and ambiente, the counter with the
// highest number (lowest id on a tie) and soft-deletes the others, so no
// sequential already issued is handed out again.
func dedupeInvoiceCounters(db *gorm.DB) error {
	var counters []billing_models.InvoiceCounter
	if err := db.Order("current_number DESC, id ASC").Find(&counters).Error; err != nil {
		return fmt.Errorf("failed to read invoice counters: %w", err)
	}
	type key struct {
		counterScope
		env string
	}
	kept := map[key]bool{}
	var extra []uint
	for _, c := range counters {
		k := key{counterScope{c.TenantID, c.DocumentType, c.Establishment, c.EmissionPoint}, c.SriEnvironment}
		if kept[k] {
			extra = append(extra, c.ID)
			continue
		}
		kept[k] = true
	}
	if len(extra) == 0 {
		return nil
	}
	if err := db.Where("id IN ?", extra).Delete(&billing_models.InvoiceCounter{}).Error; err != nil {
		return fmt.Errorf("failed to remove duplicate invoice counters: %w", err)
	}
	fmt.Printf("✅ Removed %d duplicate invoice counters.\n", len(extra))
	return nil
}

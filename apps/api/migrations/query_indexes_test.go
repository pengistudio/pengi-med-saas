package migrations

import (
	"strings"
	"testing"

	"pengi-med-saas/core/audit"
	billing_models "pengi-med-saas/features/billing/models"
	clinical_models "pengi-med-saas/features/clinical/models"
	company_models "pengi-med-saas/features/companies/models"
	user_models "pengi-med-saas/features/users/models"
	"pengi-med-saas/testutils"
)

// AutoMigrate builds the query indexes declared in the model tags, with their
// column order, direction and predicate, on a new database and on one whose
// tables already exist without them.
func TestAutoMigrate_CreatesQueryIndexes(t *testing.T) {
	models := []any{
		&user_models.User{}, &user_models.Role{}, &user_models.Environment{},
		&company_models.Company{}, &company_models.Plan{}, &company_models.Subscription{},
		&clinical_models.Patient{}, &clinical_models.Appointment{}, &clinical_models.MedicalRecord{},
		&clinical_models.VitalSigns{}, &clinical_models.Prescription{}, &clinical_models.PrescriptionItem{},
		&clinical_models.MedicalReport{}, &clinical_models.MedicalCertificate{},
		&billing_models.Customer{}, &billing_models.Invoice{}, &billing_models.InvoiceItem{},
		&billing_models.CreditNote{}, &billing_models.CreditNoteItem{},
		&billing_models.DebitNote{}, &billing_models.DebitNoteMotive{},
		&audit.AuditLog{},
	}
	db := testutils.SetupTestDB(t, models...)
	t.Logf("dialect: %s", db.Dialector.Name())

	const live = " where deleted_at is null"
	indexes := []struct {
		model any
		name  string
		def   string // from the column list on, normalized by indexDef
	}{
		{&clinical_models.Patient{}, "idx_patients_tenant_document", "(tenant_id,document)" + live},
		{&clinical_models.MedicalRecord{}, "idx_medical_records_patient_latest", "(patient_id,date desc,id desc)" + live},
		{&clinical_models.MedicalRecord{}, "idx_medical_records_tenant_date", "(tenant_id,date)" + live},
		{&clinical_models.MedicalRecord{}, "idx_medical_records_appointment_id", "(appointment_id)"},
		{&clinical_models.Appointment{}, "idx_appointments_tenant_date", "(tenant_id,date)" + live},
		{&clinical_models.Appointment{}, "idx_appointments_patient_date", "(patient_id,date)" + live},
		{&clinical_models.VitalSigns{}, "idx_vital_signs_medical_record_id", "(medical_record_id)"},
		{&clinical_models.Prescription{}, "idx_prescriptions_medical_record_id", "(medical_record_id)"},
		{&clinical_models.PrescriptionItem{}, "idx_prescription_items_prescription_id", "(prescription_id)"},
		{&clinical_models.MedicalReport{}, "idx_medical_reports_patient_id", "(patient_id)"},
		{&clinical_models.MedicalCertificate{}, "idx_medical_certificates_patient_id", "(patient_id)"},
		{&user_models.Environment{}, "idx_environments_user_company", "(user_id,company_id)"},
		{&user_models.Environment{}, "idx_environments_company_id", "(company_id)"},
		{&company_models.Company{}, "idx_companies_tenant_id", "(tenant_id)"},
		{&company_models.Subscription{}, "idx_subscriptions_company_id", "(company_id)"},
		{&billing_models.Invoice{}, "idx_invoices_patient_id", "(patient_id)"},
		// The SRI lifecycle loads the lines Unscoped: these can't be partial.
		{&billing_models.InvoiceItem{}, "idx_invoice_items_invoice_id", "(invoice_id)"},
		{&billing_models.CreditNote{}, "idx_credit_notes_invoice_id", "(invoice_id)"},
		{&billing_models.CreditNoteItem{}, "idx_credit_note_items_credit_note_id", "(credit_note_id)"},
		{&billing_models.DebitNoteMotive{}, "idx_debit_note_motives_debit_note_id", "(debit_note_id)"},
		{&audit.AuditLog{}, "idx_audit_logs_tenant_created_user", "(tenant_id,created_at,user_id)"},
		{&audit.AuditLog{}, "idx_audit_logs_tenant_user_action", "(tenant_id,user_id,action)"},
	}

	indexDef := func(name string) string {
		query := "SELECT indexdef FROM pg_indexes WHERE schemaname = current_schema() AND indexname = ?"
		if db.Dialector.Name() == "sqlite" {
			query = "SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?"
		}
		var def string
		if err := db.Raw(query, name).Scan(&def).Error; err != nil {
			t.Fatal(err)
		}
		// Postgres adds parentheses around the predicate, SQLite keeps quotes.
		columns, predicate, partial := strings.Cut(strings.ToLower(strings.NewReplacer("`", "", `"`, "", ", ", ",").Replace(def)), " where ")
		if i := strings.Index(columns, "("); i >= 0 {
			columns = columns[i:]
		}
		if partial {
			return columns + " where " + strings.Trim(predicate, "()")
		}
		return columns
	}
	check := func(when string) {
		t.Helper()
		for _, idx := range indexes {
			if got := indexDef(idx.name); got != idx.def {
				t.Errorf("%s: %s = %q, want %q", when, idx.name, got, idx.def)
			}
		}
	}
	check("new database")

	for _, idx := range indexes {
		if err := db.Migrator().DropIndex(idx.model, idx.name); err != nil {
			t.Fatalf("drop %s: %v", idx.name, err)
		}
	}
	for range 2 { // the second run finds them and is a no-op
		if err := db.AutoMigrate(models...); err != nil {
			t.Fatalf("AutoMigrate on existing tables: %v", err)
		}
		check("existing database")
	}
}

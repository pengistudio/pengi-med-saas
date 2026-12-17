package tenant_services

import (
	"errors"
	"strings"
	"time"

	"pengi-med-saas/core/config"
	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"gorm.io/gorm"
)

// Moving a company from the SRI test environment to production
// (docs/adr/0006-ambiente-sri-por-tenant.md). Two paths share the rules
// here: the backoffice (any direction, confirmation only) and the clinic
// administrator (only test → prod, after the eligibility gates).

// Errors of the move to production. Each caller maps them to its own code.
var (
	ErrProductionInvalidRUC   = errors.New("the company has no valid RUC")
	ErrProductionConfirmation = errors.New("the typed RUC does not match the company's")
	ErrAlreadyProduction      = errors.New("the company already issues in production")
)

// Conditions the clinic must meet before moving itself to production.
// Stable: the web translates billing.readiness.production.missing.<code>.
const (
	ProductionMissingRUC               = "issuer_ruc"               // a valid RUC
	ProductionMissingSignature         = "signature"                // a P12 uploaded and not expired
	ProductionMissingAuthorizedTestDoc = "authorized_test_document" // one comprobante authorized in pruebas
)

// ProductionEligibility tells the clinic whether it may move itself to
// production and, if not, what is missing (ProductionMissing* codes).
type ProductionEligibility struct {
	Eligible bool     `json:"eligible"`
	Missing  []string `json:"missing"`
}

// ConfirmProduction checks what any move to production needs: the company
// has a valid RUC and confirm is that RUC typed exactly (surrounding spaces
// ignored), so it is never done by mistake.
func ConfirmProduction(t tenant_models.Tenant, confirm string) error {
	ruc := strings.TrimSpace(t.TaxID)
	if !config.ValidRUC(ruc) {
		return ErrProductionInvalidRUC
	}
	if strings.TrimSpace(confirm) != ruc {
		return ErrProductionConfirmation
	}
	return nil
}

// EvaluateProductionEligibility lists what stops the clinic from moving
// itself to production: a valid RUC, a usable signature and at least one
// comprobante authorized in pruebas (proof that signature, issuer data and
// XML work end to end). db must be bound to the tenant (tenantdb.For).
func EvaluateProductionEligibility(db *gorm.DB, t tenant_models.Tenant, now time.Time) (ProductionEligibility, error) {
	missing := []string{}
	if !config.ValidRUC(strings.TrimSpace(t.TaxID)) {
		missing = append(missing, ProductionMissingRUC)
	}
	if !SignatureConfigured(t, now) {
		missing = append(missing, ProductionMissingSignature)
	}
	ok, err := HasAuthorizedTestDocument(db, t.TaxID)
	if err != nil {
		return ProductionEligibility{}, err
	}
	if !ok {
		missing = append(missing, ProductionMissingAuthorizedTestDoc)
	}
	return ProductionEligibility{Eligible: len(missing) == 0, Missing: missing}, nil
}

// HasAuthorizedTestDocument reports whether the tenant db is bound to has an
// invoice, credit note or debit note authorized in the test environment and
// issued with ruc (positions 11-23 of its access key): a test made before the
// company changed its RUC proves nothing about the current one.
func HasAuthorizedTestDocument(db *gorm.DB, ruc string) (bool, error) {
	ruc = strings.TrimSpace(ruc)
	if !config.ValidRUC(ruc) {
		return false, nil
	}
	// The key opens with the date (8) and the document type (2), then the RUC.
	keyWithRUC := strings.Repeat("_", 10) + ruc + "%"
	for _, model := range []any{&billing_models.Invoice{}, &billing_models.CreditNote{}, &billing_models.DebitNote{}} {
		var count int64
		err := db.Model(model).
			Where("status = ? AND sri_environment = ?", billing_models.InvoiceStatusAuthorized, tenant_models.SriEnvironmentTest).
			Where("access_key LIKE ?", keyWithRUC).
			Count(&count).Error
		if err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, nil
}

// PromoteToProduction moves the tenant from test to production, only if it
// is still in test (a conditional update: two admins confirming at once move
// it once). ErrAlreadyProduction when it was not in test.
func PromoteToProduction(db *gorm.DB, tenantID uint) error {
	res := db.Model(&tenant_models.Tenant{}).
		Where("id = ? AND sri_environment = ?", tenantID, tenant_models.SriEnvironmentTest).
		Update("sri_environment", tenant_models.SriEnvironmentProd)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrAlreadyProduction
	}
	return nil
}

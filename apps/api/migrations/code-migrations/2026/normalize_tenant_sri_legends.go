package y2026

import (
	"fmt"
	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantdb"
	tenant_models "pengi-med-saas/features/tenants/models"

	"gorm.io/gorm"
)

// sriLegendsRow is the part of a tenant this migration reads and writes.
type sriLegendsRow struct {
	ID                    uint
	MicroenterpriseRegime *string
	WithholdingAgent      *string
	RimpeTaxpayer         *string
}

func init() {
	// Brings the tenants' SRI issuer legends to the closed values the settings
	// handler now accepts (ficha técnica v2.34, Anexos 21 and 22):
	//   - withholding_agent: digits, no leading zeros, ≤ 8; anything else → NULL.
	//   - rimpe_taxpayer: one of the two canonical legends (case, accents and
	//     short forms like "rimpe" / "negocio popular" are recognized); anything
	//     else → NULL.
	//   - microenterprise_regime → NULL: regimenMicroempresas is in no XSD and
	//     is no longer emitted (the column stays, deprecated).
	// Same rules as tenant_models.NormalizeWithholdingAgent / NormalizeRimpeTaxpayer.
	// The normalizers never fail, so only a database error stops it; rows that
	// are already normalized are left untouched (idempotent). Soft-deleted
	// tenants are included. A fresh database has no tenants: nothing for the
	// baseline to seed.
	database.GlobalDBMap["DB20261215_1"] = database.DBExecute{
		ID: "DB20261215_1",
		Execute: func(db *gorm.DB) error {
			sys := tenantdb.System(db)
			var rows []sriLegendsRow
			if err := sys.Unscoped().Model(&tenant_models.Tenant{}).
				Select("id", "microenterprise_regime", "withholding_agent", "rimpe_taxpayer").
				Find(&rows).Error; err != nil {
				return fmt.Errorf("failed to read the tenants' SRI legends: %w", err)
			}
			changed, blanked := 0, 0
			for _, row := range rows {
				updates := map[string]any{}
				if row.MicroenterpriseRegime != nil {
					updates["microenterprise_regime"] = nil
				}
				if row.WithholdingAgent != nil {
					v, ok := tenant_models.NormalizeWithholdingAgent(*row.WithholdingAgent)
					if !ok {
						blanked++
					}
					if v != *row.WithholdingAgent || v == "" { // "" is stored as NULL
						updates["withholding_agent"] = sriLegendOrNull(v)
					}
				}
				if row.RimpeTaxpayer != nil {
					v, ok := tenant_models.NormalizeRimpeTaxpayer(*row.RimpeTaxpayer)
					if !ok {
						blanked++
					}
					if v != *row.RimpeTaxpayer || v == "" {
						updates["rimpe_taxpayer"] = sriLegendOrNull(v)
					}
				}
				if len(updates) == 0 {
					continue
				}
				// UpdateColumns: no hooks, no updated_at.
				if err := sys.Unscoped().Model(&tenant_models.Tenant{}).Where("id = ?", row.ID).
					UpdateColumns(updates).Error; err != nil {
					return fmt.Errorf("failed to normalize the SRI legends of tenant %d: %w", row.ID, err)
				}
				changed++
			}
			fmt.Printf("✅ Tenants: SRI legends normalized on %d of %d (%d unrecognized values cleared)\n", changed, len(rows), blanked)
			return nil
		},
	}
}

// sriLegendOrNull stores "" as NULL, like the settings handler does.
func sriLegendOrNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

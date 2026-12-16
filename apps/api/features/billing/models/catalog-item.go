package billing_models

import (
	"gorm.io/gorm"
)

type CatalogItem struct {
	gorm.Model
	TenantID    uint    `gorm:"index" json:"tenant_id"`
	Name        string  `json:"name"`
	SKU         string  `json:"sku"`
	Description string  `json:"description"`
	UnitPrice   float64 `json:"unit_price"`
	// IVA, validated and derived on save (sri_services.ResolveItemTax). Without
	// a tax the item is IVA 0% ("2"/"0"), the rate of health services.
	Tax               float64 `json:"tax"`                 // tarifa as a fraction, derived from TaxPercentageCode (tabla 17): 0.15 for 15%
	TaxCode           string  `json:"tax_code"`            // SRI tax code (tabla 16): always "2" = IVA
	TaxPercentageCode string  `json:"tax_percentage_code"` // tabla 17: "0" 0%, "2" 12%, "3" 14%, "4" 15%, "5" 5%, "6" no objeto, "7" exento, "10" 13%
	// ICE, only when it applies; all empty/zero otherwise.
	IceTax               float64 `json:"ice_tax"`                 // ad valorem rate as a fraction
	IceTaxCode           string  `json:"ice_tax_code"`            // "3" = ICE
	IceTaxPercentageCode string  `json:"ice_tax_percentage_code"` // tabla 18, e.g. "3011"
}

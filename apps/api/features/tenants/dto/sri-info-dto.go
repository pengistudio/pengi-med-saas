package tenant_dto

type UpdateSriInfoDTO struct {
	TaxID string `json:"tax_id" binding:"required"`
	// Free text of every comprobante: XSD maxLength 300 (max counts characters).
	TradeName         string `json:"trade_name" binding:"required,max=300"`
	CorporateName     string `json:"corporate_name" binding:"required,max=300"`
	Address           string `json:"address" binding:"required,max=300"`
	AccountingObliged bool   `json:"accounting_obliged"`
	// Clasificación tributaria opcional del SRI — vacío/false = no aplica.
	SpecialContributorNumber string `json:"special_contributor_number"`
	// Deprecated: accepted so older clients keep working, but ignored —
	// regimenMicroempresas is never emitted and the column is always cleared.
	MicroenterpriseRegime bool `json:"microenterprise_regime"`
	// Número de resolución de agente de retención: solo dígitos; se guarda
	// sin ceros a la izquierda, máximo 8 (tenant_models.NormalizeWithholdingAgent).
	// Vacío = no es agente. Otro valor → 400 E-TEN-007.
	WithholdingAgent string `json:"withholding_agent"`
	// Leyenda RIMPE: "", "CONTRIBUYENTE RÉGIMEN RIMPE" o "CONTRIBUYENTE NEGOCIO
	// POPULAR - RÉGIMEN RIMPE". Se aceptan formas cercanas (mayúsculas, sin
	// tildes, "rimpe", "emprendedor", "negocio popular") y se guardan con el
	// texto canónico (tenant_models.NormalizeRimpeTaxpayer). Otro valor → 400 E-TEN-008.
	RimpeTaxpayer string `json:"rimpe_taxpayer"`
	// Establecimiento y punto de emisión por defecto de las facturas: tres
	// dígitos distintos de "000" (tenant_models.ValidSriEmissionCode), si no
	// 400 E-TEN-009. Opcionales: ausentes (nil) conservan el valor guardado.
	SriEstablishmentCode *string `json:"sri_establishment_code"`
	SriEmissionPoint     *string `json:"sri_emission_point"`
}

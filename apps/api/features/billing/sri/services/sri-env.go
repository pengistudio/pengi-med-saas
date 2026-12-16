package services

import (
	"pengi-med-saas/core/config"
	billing_models "pengi-med-saas/features/billing/models"
	tenant "pengi-med-saas/features/tenants/models"
)

// The ambiente of a document is its own SriIssue.SriEnvironment, never a
// server-wide setting (docs/adr/0006-ambiente-sri-por-tenant.md); SRI_ENV only
// seeds new tenants (tenant.DefaultSriEnvironment).

// IssueAmbiente is the SRI ambiente code ("1" pruebas, "2" producción) of a
// document: what its XML, access key and SRI endpoint use.
func IssueAmbiente(issue billing_models.SriIssue) string {
	return tenant.AmbienteCode(issue.SriEnvironment)
}

// rideEnvironment is the "AMBIENTE" a RIDE prints for a document.
func rideEnvironment(issue billing_models.SriIssue) string {
	if tenant.IsSriProduction(issue.SriEnvironment) {
		return "PRODUCCIÓN"
	}
	return "PRUEBAS"
}

// ProviderRUC is SRI_PROVIDER_RUC, the RUC of the invoicing-system provider
// (ficha técnica v2.34, Anexo 26), or "" when unset. config.Load already
// refuses an invalid value at startup; it is checked again so a bad value can
// never reach a comprobante.
func ProviderRUC() string {
	ruc := config.Get().SRIProviderRUC
	if !config.ValidRUC(ruc) {
		return ""
	}
	return ruc
}

// IssueProviderRUC is the "RUC Proveedor" of a document: the one recorded when
// it was last signed, else (documents signed before it was recorded) the
// current ProviderRUC.
func IssueProviderRUC(issue billing_models.SriIssue) string {
	if issue.ProviderRUC != nil {
		return *issue.ProviderRUC
	}
	return ProviderRUC()
}

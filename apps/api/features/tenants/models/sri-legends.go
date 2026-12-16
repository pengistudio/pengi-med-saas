package tenant_models

import (
	"strings"
)

// Legends of the issuer in infoTributaria (ficha técnica offline v2.34,
// Anexos 21 and 22). A tenant stores them already normalized: the settings
// handler, the XML/RIDE builders and migration DB20261215_1 all go through
// NormalizeWithholdingAgent / NormalizeRimpeTaxpayer.
//
// regimenMicroempresas is not here on purpose: no published XSD (factura
// V1.0.0–V2.1.0, notas) has the element, the ficha doesn't define its content
// and the régimen was repealed. It is never emitted (see Tenant.MicroenterpriseRegime).

// RimpeEntrepreneurLegend is the contribuyenteRimpe of a RIMPE emprendedor:
// 27 characters, the only value the published XSDs (Feb. 2022) accept.
const RimpeEntrepreneurLegend = "CONTRIBUYENTE RÉGIMEN RIMPE"

// RimpePopularBusinessLegend is the contribuyenteRimpe of a RIMPE negocio
// popular: 45 characters. Ficha v2.34 (Anexo 22) admits it, but the published
// XSDs predate it and reject it; the ficha wins (see testdata/xsd/README.md).
const RimpePopularBusinessLegend = "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE"

// MaxWithholdingAgentDigits is the agenteRetencion limit (XSD maxLength 8).
const MaxWithholdingAgentDigits = 8

// NormalizeWithholdingAgent turns what a user typed as the withholding agent
// resolution into agenteRetencion: digits only, leading zeros removed, at
// most 8 digits. Blank means "not an agent" and is valid (""). ok is false
// for anything else, including a number that is all zeros, and value is "".
func NormalizeWithholdingAgent(raw string) (value string, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", true
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	s = strings.TrimLeft(s, "0")
	if s == "" || len(s) > MaxWithholdingAgentDigits {
		return "", false
	}
	return s, true
}

// rimpeAliases maps a typed RIMPE legend, once folded by rimpeKey, to its
// canonical value. Exact matches only (no "contains"): "NO RIMPE" or "SI"
// must not become a legend.
var rimpeAliases = func() map[string]string {
	m := map[string]string{}
	for _, k := range []string{
		"CONTRIBUYENTE REGIMEN RIMPE", "CONTRIBUYENTE RIMPE", "REGIMEN RIMPE", "RIMPE",
		"EMPRENDEDOR", "EMPRENDEDORES", "RIMPE EMPRENDEDOR", "RIMPE EMPRENDEDORES",
		"REGIMEN RIMPE EMPRENDEDOR", "REGIMEN RIMPE EMPRENDEDORES",
		"CONTRIBUYENTE REGIMEN RIMPE EMPRENDEDOR", "CONTRIBUYENTE REGIMEN RIMPE EMPRENDEDORES",
	} {
		m[k] = RimpeEntrepreneurLegend
	}
	for _, k := range []string{
		"CONTRIBUYENTE NEGOCIO POPULAR REGIMEN RIMPE", "CONTRIBUYENTE NEGOCIO POPULAR",
		"NEGOCIO POPULAR", "NEGOCIOS POPULARES", "NEGOCIO POPULAR RIMPE", "NEGOCIO POPULAR REGIMEN RIMPE",
		"RIMPE NEGOCIO POPULAR", "RIMPE NEGOCIOS POPULARES",
		"REGIMEN RIMPE NEGOCIO POPULAR", "REGIMEN RIMPE NEGOCIOS POPULARES",
	} {
		m[k] = RimpePopularBusinessLegend
	}
	return m
}()

// rimpeFolder removes accents (precomposed and combining) and turns
// punctuation into spaces, so "Contribuyente régimen RIMPE",
// "contribuyente regimen rimpe" and "RIMPE – negocio popular" compare equal.
var rimpeFolder = strings.NewReplacer(
	"Á", "A", "É", "E", "Í", "I", "Ó", "O", "Ú", "U", "Ü", "U", "Ñ", "N",
	"́", "", "̈", "", "̃", "",
	"-", " ", "–", " ", "—", " ", "_", " ", ".", " ", ",", " ", ":", " ", ";", " ",
)

func rimpeKey(raw string) string {
	return strings.Join(strings.Fields(rimpeFolder.Replace(strings.ToUpper(raw))), " ")
}

// NormalizeRimpeTaxpayer turns what a user typed as the RIMPE legend into one
// of the two canonical contribuyenteRimpe values. It is tolerant of case,
// accents, punctuation and short forms ("rimpe", "emprendedor", "negocio
// popular"). Blank means "not RIMPE" and is valid (""). ok is false for
// anything it does not recognize, and value is "".
func NormalizeRimpeTaxpayer(raw string) (value string, ok bool) {
	key := rimpeKey(raw)
	if key == "" {
		return "", true
	}
	if v, found := rimpeAliases[key]; found {
		return v, true
	}
	return "", false
}

// SriWithholdingAgent is the tenant's agenteRetencion ready for the XML/RIDE;
// "" when it has none or the stored value is not valid.
func (t Tenant) SriWithholdingAgent() string {
	if t.WithholdingAgent == nil {
		return ""
	}
	v, _ := NormalizeWithholdingAgent(*t.WithholdingAgent)
	return v
}

// SriRimpeTaxpayer is the tenant's contribuyenteRimpe ready for the XML/RIDE;
// "" when it has none or the stored value is not valid.
func (t Tenant) SriRimpeTaxpayer() string {
	if t.RimpeTaxpayer == nil {
		return ""
	}
	v, _ := NormalizeRimpeTaxpayer(*t.RimpeTaxpayer)
	return v
}

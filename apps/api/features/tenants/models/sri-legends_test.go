package tenant_models

import (
	"testing"
	"unicode/utf8"
)

func TestRimpeLegendsAreTheFichaTexts(t *testing.T) {
	// Ficha técnica v2.34, Anexo 22: 27 and 45 characters including spaces.
	if n := utf8.RuneCountInString(RimpeEntrepreneurLegend); n != 27 {
		t.Errorf("RimpeEntrepreneurLegend has %d characters, want 27", n)
	}
	if n := utf8.RuneCountInString(RimpePopularBusinessLegend); n != 45 {
		t.Errorf("RimpePopularBusinessLegend has %d characters, want 45", n)
	}
}

func TestNormalizeWithholdingAgent(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"   ", "", true},
		{"1", "1", true},
		{"00000001", "1", true},
		{" 12345678 ", "12345678", true},
		{"0012345678", "12345678", true},
		{"123456789", "", false},
		{"0", "", false},
		{"000", "", false},
		{"12 34", "", false},
		{"NAC-DNCRASC20-00000001", "", false},
		{"١٢٣", "", false}, // non-ASCII digits
		{"SI", "", false},
	} {
		got, ok := NormalizeWithholdingAgent(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeWithholdingAgent(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNormalizeRimpeTaxpayer(t *testing.T) {
	const e, p = RimpeEntrepreneurLegend, RimpePopularBusinessLegend
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"  ", "", true},
		{e, e, true},
		{p, p, true},
		{"contribuyente régimen rimpe", e, true},
		{"CONTRIBUYENTE REGIMEN RIMPE", e, true},
		{"Contribuyente Régimen RIMPE", e, true}, // combining accent
		{"  rimpe ", e, true},
		{"RIMPE - Emprendedor", e, true},
		{"emprendedores", e, true},
		{"negocio popular", p, true},
		{"Negocios populares", p, true},
		{"RIMPE negocio popular", p, true},
		{"contribuyente negocio popular – régimen rimpe", p, true}, // en dash
		{"CONTRIBUYENTE NEGOCIO POPULAR-RÉGIMEN RIMPE", p, true},
		{"SI", "", false},
		{"NO RIMPE", "", false},
		{"régimen general", "", false},
		{"RIMPE RIMPE", "", false},
	} {
		got, ok := NormalizeRimpeTaxpayer(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeRimpeTaxpayer(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

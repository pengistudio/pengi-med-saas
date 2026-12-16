package ecid

import "testing"

func TestValidIssuerRUC(t *testing.T) {
	valid := []string{
		"1710034065001", // natural person: valid cédula + 001
		"3050000003001", // province 30 (Ecuadorians abroad)
		"1790011223001", // sociedad (third digit 9)
		"0968599020001", // sociedad, Guayas
		"1760001550001", // public entity (third digit 6)
	}
	for _, ruc := range valid {
		if !ValidIssuerRUC(ruc) {
			t.Errorf("%s should be valid", ruc)
		}
	}
	invalid := map[string]string{
		"empty":                 "",
		"12 digits":             "171003406500",
		"14 digits":             "17100340650011",
		"not ending in 001":     "1710034065002",
		"letters":               "17100340X5001",
		"natural, bad cédula":   "1710034066001",
		"province 25":           "2590011223001",
		"province 00":           "0090011223001",
		"third digit 7":         "1770011223001",
		"third digit 8":         "1780011223001",
		"untrimmed":             " 1710034065001",
		"shape only, no cédula": "1234567890001",
	}
	for name, ruc := range invalid {
		if ValidIssuerRUC(ruc) {
			t.Errorf("%s: %q should be invalid", name, ruc)
		}
	}
}

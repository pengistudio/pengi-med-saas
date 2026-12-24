package numwords

import (
	"testing"
	"time"
)

func TestCardinal(t *testing.T) {
	for n, want := range map[int]string{
		0: "cero", 1: "uno", 15: "quince", 16: "dieciséis", 20: "veinte", 21: "veintiuno", 22: "veintidós",
		23: "veintitrés", 26: "veintiséis", 30: "treinta", 31: "treinta y uno", 99: "noventa y nueve",
		100: "cien", 101: "ciento uno", 116: "ciento dieciséis", 200: "doscientos", 365: "trescientos sesenta y cinco",
		500: "quinientos", 700: "setecientos", 999: "novecientos noventa y nueve",
		1000: "mil", 1999: "mil novecientos noventa y nueve", 2000: "dos mil", 2001: "dos mil uno",
		2026: "dos mil veintiséis", 2031: "dos mil treinta y uno", 2100: "dos mil cien",
		21000: "veintiún mil", 31001: "treinta y un mil uno", 100000: "cien mil",
		-1: "-1", 1_000_000: "1000000",
	} {
		if got := Cardinal(n); got != want {
			t.Errorf("Cardinal(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestBeforeNoun(t *testing.T) {
	for n, want := range map[int]string{
		1: "un", 2: "dos", 11: "once", 21: "veintiún", 31: "treinta y un", 100: "cien", 101: "ciento un", 121: "ciento veintiún",
	} {
		if got := BeforeNoun(n); got != want {
			t.Errorf("BeforeNoun(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestDate(t *testing.T) {
	for want, d := range map[string]time.Time{
		"quince de septiembre de dos mil veintiséis":       time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC),
		"primero de enero de dos mil veintisiete":          time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		"treinta y uno de diciembre de dos mil veintiséis": time.Date(2026, 12, 31, 23, 59, 0, 0, time.FixedZone("ECT", -5*3600)),
	} {
		if got := Date(d); got != want {
			t.Errorf("Date(%v) = %q, want %q", d, got, want)
		}
	}
}

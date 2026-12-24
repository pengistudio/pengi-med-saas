// Package numwords writes numbers and dates in Spanish words, for documents
// that must state an amount in digits and in letters.
package numwords

import (
	"strconv"
	"strings"
	"time"
)

// upTo29 are the numbers Spanish writes as one word.
var upTo29 = [...]string{
	"cero", "uno", "dos", "tres", "cuatro", "cinco", "seis", "siete", "ocho", "nueve",
	"diez", "once", "doce", "trece", "catorce", "quince", "dieciséis", "diecisiete", "dieciocho", "diecinueve",
	"veinte", "veintiuno", "veintidós", "veintitrés", "veinticuatro", "veinticinco", "veintiséis", "veintisiete", "veintiocho", "veintinueve",
}

var tens = [...]string{3: "treinta", 4: "cuarenta", 5: "cincuenta", 6: "sesenta", 7: "setenta", 8: "ochenta", 9: "noventa"}

var hundreds = [...]string{
	1: "ciento", 2: "doscientos", 3: "trescientos", 4: "cuatrocientos", 5: "quinientos",
	6: "seiscientos", 7: "setecientos", 8: "ochocientos", 9: "novecientos",
}

var months = [...]string{
	time.January: "enero", time.February: "febrero", time.March: "marzo", time.April: "abril",
	time.May: "mayo", time.June: "junio", time.July: "julio", time.August: "agosto",
	time.September: "septiembre", time.October: "octubre", time.November: "noviembre", time.December: "diciembre",
}

// Cardinal is n in words ("veintiuno", "dos mil veintiséis"). It covers 0 to
// 999 999; any other number is returned in digits.
func Cardinal(n int) string {
	switch {
	case n < 0 || n > 999_999:
		return strconv.Itoa(n)
	case n < 30:
		return upTo29[n]
	case n < 100:
		if n%10 == 0 {
			return tens[n/10]
		}
		return tens[n/10] + " y " + upTo29[n%10]
	case n == 100:
		return "cien"
	case n < 1000:
		return join(hundreds[n/100], n%100)
	case n < 2000:
		return join("mil", n%1000)
	default:
		return join(BeforeNoun(n/1000)+" mil", n%1000)
	}
}

func join(head string, rest int) string {
	if rest == 0 {
		return head
	}
	return head + " " + Cardinal(rest)
}

// BeforeNoun is n in words as written before a masculine noun: "un" día,
// "veintiún" días, "treinta y un" días.
func BeforeNoun(n int) string {
	words := Cardinal(n)
	if strings.HasSuffix(words, "veintiuno") {
		return strings.TrimSuffix(words, "veintiuno") + "veintiún"
	}
	if strings.HasSuffix(words, "uno") {
		return strings.TrimSuffix(words, "o")
	}
	return words
}

// Date is t's calendar day in words, in t's own location: "quince de
// septiembre de dos mil veintiséis". The first of the month is "primero".
func Date(t time.Time) string {
	day := Cardinal(t.Day())
	if t.Day() == 1 {
		day = "primero"
	}
	return day + " de " + months[t.Month()] + " de " + Cardinal(t.Year())
}

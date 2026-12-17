package dataimport

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"pengi-med-saas/core/ecid"
)

// Location is the clinic-local zone imported dates are taken in.
var Location = func() *time.Location {
	loc, err := time.LoadLocation("America/Guayaquil")
	if err != nil {
		return time.FixedZone("ECT", -5*60*60) // Ecuador: UTC-5, no DST
	}
	return loc
}()

// excelEpoch is day 0 of Excel's 1900 date system (with its leap-year bug
// already absorbed: serial 60 and up count from here).
var excelEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

var (
	reDayFirst = regexp.MustCompile(`^(\d{1,2})[/.\-](\d{1,2})[/.\-](\d{2}|\d{4})$`)
	reISODate  = regexp.MustCompile(`^(\d{4})[/.\-](\d{1,2})[/.\-](\d{1,2})$`)
	reSerial   = regexp.MustCompile(`^\d{1,7}(\.\d+)?$`)
)

// ParseDate reads a calendar date: dd/mm/aaaa (also with - or . and a 2-digit
// year; mm/dd when the second part can't be a month), aaaa-mm-dd, ISO
// date-times (taken in Location) or an Excel serial number. Any time of day
// after a date is ignored. The result is that day at noon in Location, so it
// reads as the same day in UTC and in Ecuador (no day shift).
func ParseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		t = t.In(Location)
		return dateAt(t.Year(), int(t.Month()), t.Day())
	}
	if reSerial.MatchString(s) {
		serial, err := strconv.ParseFloat(s, 64)
		if err != nil || serial < 1 || serial > 2958465 { // 9999-12-31
			return time.Time{}, false
		}
		t := excelEpoch.AddDate(0, 0, int(serial))
		return dateAt(t.Year(), int(t.Month()), t.Day())
	}
	// Drop a time of day: "15/01/2024 10:30", "2024-01-15T10:30:00".
	if i := strings.IndexAny(s, " T"); i > 0 {
		s = s[:i]
	}
	if m := reISODate.FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		return dateAt(y, mo, d)
	}
	if m := reDayFirst.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		if len(m[3]) == 2 {
			y += 2000
			if y > time.Now().In(Location).Year() {
				y -= 100
			}
		}
		if mo > 12 && d <= 12 { // m/d/yyyy (Excel in English)
			d, mo = mo, d
		}
		return dateAt(y, mo, d)
	}
	return time.Time{}, false
}

// dateAt is y-m-d at noon in Location, if it is a real date after 1900.
func dateAt(y, m, d int) (time.Time, bool) {
	if y < 1900 || y > 9999 || m < 1 || m > 12 || d < 1 || d > 31 {
		return time.Time{}, false
	}
	t := time.Date(y, time.Month(m), d, 12, 0, 0, 0, Location)
	if t.Day() != d { // 31/02 rolled over
		return time.Time{}, false
	}
	return t, true
}

// DayKey is t's calendar day in Location, "YYYY-MM-DD".
func DayKey(t time.Time) string {
	return t.In(Location).Format(time.DateOnly)
}

// NormalizeDocument is the form a patient's document is stored and compared
// in: uppercase, without spaces, dots or dashes. A 9-digit number that is a
// valid cédula once its leading zero is put back (Excel drops it for
// provinces 01-09) gets it back.
func NormalizeDocument(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, ".0") // a number cell saved as 1712345678.0
	s = strings.NewReplacer(" ", "", ".", "", "-", "", "\t", "").Replace(s)
	if len(s) == 9 && isDigits(s) && ecid.ValidCedula("0"+s) {
		s = "0" + s
	}
	return s
}

// NormalizePhone puts back the leading zero Excel drops from an Ecuadorian
// mobile number (9 digits starting with 9).
func NormalizePhone(s string) string {
	s = strings.TrimSuffix(strings.TrimSpace(s), ".0")
	if len(s) == 9 && s[0] == '9' && isDigits(s) {
		return "0" + s
	}
	return s
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// ParseNumber reads a decimal number with . or , as the decimal separator.
func ParseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if strings.Contains(s, ",") && !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// ParseGender maps the usual spellings to the stored "M" / "F".
func ParseGender(s string) (string, bool) {
	switch normalizeHeader(s) {
	case "m", "masculino", "hombre", "h", "male", "man", "varon":
		return "M", true
	case "f", "femenino", "mujer", "female", "woman":
		return "F", true
	}
	return "", false
}

var reBloodPressure = regexp.MustCompile(`^(\d{2,3})\s*/\s*(\d{2,3})$`)

// ParseBloodPressure reads "120/80".
func ParseBloodPressure(s string) (string, bool) {
	m := reBloodPressure.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", false
	}
	return m[1] + "/" + m[2], true
}

// SplitList splits a cell holding several items (allergies) on , ; or
// newlines, dropping blanks and repeats.
func SplitList(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' })
	seen := map[string]bool{}
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && !seen[strings.ToLower(p)] {
			seen[strings.ToLower(p)] = true
			out = append(out, p)
		}
	}
	return out
}

// NormalizeText is the form free text is compared in (duplicate motives):
// lowercase, accents dropped, single spaces.
func NormalizeText(s string) string {
	return normalizeHeader(s)
}

var reICD10 = regexp.MustCompile(`^([A-Za-z])(\d{2})(?:\.?[0-9A-Za-z]{1,2})?\b`)

// ICD10Category is the 3-character CIE-10 category a diagnosis cell starts
// with ("J45.9 Asma" -> "J45"), or "" when it starts with none.
func ICD10Category(s string) string {
	m := reICD10.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return ""
	}
	return strings.ToUpper(m[1]) + m[2]
}

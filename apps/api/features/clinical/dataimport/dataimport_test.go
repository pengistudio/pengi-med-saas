package dataimport

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/ecid"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
)

// Cedula completes 9 digits with the cédula check digit.
func Cedula(first9 string) string {
	sum := 0
	for i := 0; i < 9; i++ {
		v := int(first9[i] - '0')
		if i%2 == 0 {
			v *= 2
			if v > 9 {
				v -= 9
			}
		}
		sum += v
	}
	return fmt.Sprintf("%s%d", first9, (10-sum%10)%10)
}

func TestParseDate(t *testing.T) {
	cases := []struct {
		in   string
		want string // YYYY-MM-DD, "" = invalid
	}{
		{"15/01/2024", "2024-01-15"},
		{"5/1/2024", "2024-01-05"},
		{"15-01-2024", "2024-01-15"},
		{"15.01.2024", "2024-01-15"},
		{"15/01/24", "2024-01-15"},
		{"15/01/85", "1985-01-15"},
		{"01/31/2024", "2024-01-31"}, // m/d when the second part can't be a month
		{"2024-01-15", "2024-01-15"},
		{"2024/01/15", "2024-01-15"},
		{"2024-01-15T10:30:00", "2024-01-15"},
		{"15/01/2024 23:59", "2024-01-15"},
		{"2024-01-16T02:00:00Z", "2024-01-15"}, // 21:00 of the 15th in Ecuador
		{"45306", "2024-01-15"},                // Excel serial
		{"45306.75", "2024-01-15"},             // serial with a time of day
		{"31/02/2024", ""},
		{"2024-13-01", ""},
		{"ayer", ""},
		{"", ""},
	}
	for _, tc := range cases {
		got, ok := ParseDate(tc.in)
		if tc.want == "" {
			if ok {
				t.Errorf("ParseDate(%q) = %v, want invalid", tc.in, got)
			}
			continue
		}
		if !ok {
			t.Errorf("ParseDate(%q) invalid, want %s", tc.in, tc.want)
			continue
		}
		// The same day in Ecuador and in UTC: no day shift either way.
		if DayKey(got) != tc.want || got.UTC().Format(time.DateOnly) != tc.want {
			t.Errorf("ParseDate(%q) = %s (UTC %s), want %s", tc.in, DayKey(got), got.UTC(), tc.want)
		}
	}
}

func TestNormalizeDocument(t *testing.T) {
	guayas := Cedula("091234567") // province 09: Excel drops its leading zero
	if !ecid.ValidCedula(guayas) {
		t.Fatalf("fixture %s is not a valid cédula", guayas)
	}
	cases := map[string]string{
		guayas[1:]:        guayas, // 9 digits as a number in Excel
		guayas[1:] + ".0": guayas,
		" " + guayas:      guayas,
		"171234567-8":     "1712345678",
		"ab 12.34":        "AB1234",
		"123456789":       "123456789", // 9 digits that are no cédula stay as they are
	}
	for in, want := range cases {
		if got := NormalizeDocument(in); got != want {
			t.Errorf("NormalizeDocument(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReadCSVSemicolonWindows1252(t *testing.T) {
	text := "Cédula;Nombres;Apellidos\r\n0912345678;María José;Peña Ñúñez\r\n\r\n1712345678;Andrés;Muñoz\r\n"
	data, err := charmap.Windows1252.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	table, err := Read("pacientes.csv", data)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if strings.Join(table.Headers, "|") != "Cédula|Nombres|Apellidos" {
		t.Fatalf("headers = %q", table.Headers)
	}
	if len(table.Rows) != 2 {
		t.Fatalf("rows = %d, want 2 (blank line skipped)", len(table.Rows))
	}
	if r := table.Rows[0]; r.Number != 2 || r.Cells[1] != "María José" || r.Cells[2] != "Peña Ñúñez" {
		t.Errorf("row 0 = %+v", r)
	}
	if r := table.Rows[1]; r.Number != 4 || r.Cells[2] != "Muñoz" {
		t.Errorf("row 1 = %+v, want spreadsheet row 4", r)
	}
}

func TestReadCSVCommaUTF8WithBOM(t *testing.T) {
	data := []byte("\xEF\xBB\xBFdocumento,fecha,motivo\n1712345678,15/01/2024,\"Dolor, cabeza\"\n1712345678,16/01/2024\n")
	table, err := Read("consultas.CSV", data)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if table.Headers[0] != "documento" {
		t.Errorf("BOM kept in the first header: %q", table.Headers[0])
	}
	if table.Rows[0].Cells[2] != "Dolor, cabeza" {
		t.Errorf("quoted cell = %q", table.Rows[0].Cells[2])
	}
	if len(table.Rows[1].Cells) != 3 || table.Rows[1].Cells[2] != "" {
		t.Errorf("short row not padded: %q", table.Rows[1].Cells)
	}
}

func TestReadXLSXRawValues(t *testing.T) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	guayas := Cedula("091234567")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.SetCellValue(sheet, "A1", "Cédula"))
	must(f.SetCellValue(sheet, "B1", "Fecha de nacimiento"))
	must(f.SetCellValue(sheet, "C1", "Peso"))
	must(f.SetCellValue(sheet, "A2", 91234567*10+int(guayas[9]-'0'))) // a number: no leading zero
	must(f.SetCellValue(sheet, "B2", time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)))
	must(f.SetCellValue(sheet, "C2", 70.5))
	var buf bytes.Buffer
	must(f.Write(&buf))

	table, err := Read("pacientes.xlsx", buf.Bytes())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	cells := table.Rows[0].Cells
	if NormalizeDocument(cells[0]) != guayas {
		t.Errorf("document %q normalizes to %q, want %q", cells[0], NormalizeDocument(cells[0]), guayas)
	}
	if d, ok := ParseDate(cells[1]); !ok || DayKey(d) != "2024-01-15" {
		t.Errorf("date cell %q = %v %v, want 2024-01-15", cells[1], d, ok)
	}
	if n, ok := ParseNumber(cells[2]); !ok || n != 70.5 {
		t.Errorf("number cell %q = %v", cells[2], n)
	}
}

func TestReadLimitsAndErrors(t *testing.T) {
	var b strings.Builder
	b.WriteString("documento\n")
	for i := 0; i <= MaxRows; i++ {
		fmt.Fprintf(&b, "%d\n", i)
	}
	if _, err := Read("big.csv", []byte(b.String())); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("%d rows: err = %v, want ErrTooManyRows", MaxRows+1, err)
	}
	if _, err := Read("only-header.csv", []byte("documento\n\n")); !errors.Is(err, ErrEmpty) {
		t.Errorf("header only: err = %v, want ErrEmpty", err)
	}
	if _, err := Read("old.xls", []byte("x")); !errors.Is(err, ErrUnsupported) {
		t.Errorf(".xls: err = %v, want ErrUnsupported", err)
	}
	if _, err := Read("fake.xlsx", []byte("not a zip")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("broken xlsx: err = %v, want ErrUnsupported", err)
	}
}

// xlsxWith builds a workbook whose first sheet has rows (1-based number ->
// cells).
func xlsxWith(t *testing.T, rows map[int][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	for n, cells := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, n)
		if err := f.SetSheetRow(sheet, cell, &cells); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadXLSXStreamsRowsWithTheirNumbers(t *testing.T) {
	table, err := Read("p.xlsx", xlsxWith(t, map[int][]any{1: {"documento", "nombres"}, 2: {"A1", "Ana"}, 5: {"A2", "Beto"}}))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(table.Rows) != 2 || table.Rows[0].Number != 2 || table.Rows[1].Number != 5 {
		t.Errorf("rows = %+v, want spreadsheet rows 2 and 5", table.Rows)
	}
}

func TestReadXLSXLimits(t *testing.T) {
	rows := map[int][]any{1: {"documento"}}
	for i := 2; i <= MaxRows+2; i++ {
		rows[i] = []any{i}
	}
	if _, err := Read("big.xlsx", xlsxWith(t, rows)); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("%d data rows: err = %v, want ErrTooManyRows", MaxRows+1, err)
	}
	// A stray cell far below the data: the reader doesn't walk to it.
	if _, err := Read("far.xlsx", xlsxWith(t, map[int][]any{1: {"documento"}, 2: {"A1"}, 900000: {"x"}})); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("row 900000: err = %v, want ErrTooManyRows", err)
	}
	wide := make([]any, MaxColumns+1)
	for i := range wide {
		wide[i] = fmt.Sprintf("c%d", i)
	}
	if _, err := Read("wide.xlsx", xlsxWith(t, map[int][]any{1: wide, 2: {"x"}})); !errors.Is(err, ErrTooManyColumns) {
		t.Errorf("%d columns: err = %v, want ErrTooManyColumns", MaxColumns+1, err)
	}
	if _, err := Read("ok.xlsx", xlsxWith(t, map[int][]any{1: wide[:MaxColumns], 2: {"x"}})); err != nil {
		t.Errorf("%d columns: err = %v, want none", MaxColumns, err)
	}
}

// A small .xlsx whose sheet inflates past the unzip limit is refused.
func TestReadXLSXZipBomb(t *testing.T) {
	base := xlsxWith(t, map[int][]any{1: {"documento"}, 2: {"A1"}})
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, file := range zr.File {
		w, err := zw.Create(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		if file.Name == "xl/worksheets/sheet1.xml" {
			// Valid XML padded with whitespace: tiny compressed, huge inflated.
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`))
			pad := bytes.Repeat([]byte(" "), 1<<20)
			for i := 0; i < maxUnzipSize>>20+1; i++ {
				_, _ = w.Write(pad)
			}
			_, _ = w.Write([]byte(`</sheetData></worksheet>`))
			continue
		}
		r, _ := file.Open()
		_, _ = io.Copy(w, r)
		r.Close()
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if buf.Len() > MaxFileSize {
		t.Fatalf("fixture is %d bytes, over the upload limit", buf.Len())
	}
	if _, err := Read("bomb.xlsx", buf.Bytes()); !errors.Is(err, ErrUnsupported) {
		t.Errorf("zip bomb: err = %v, want ErrUnsupported", err)
	}
}

func TestReadCSVColumnLimit(t *testing.T) {
	header := strings.Repeat("c,", MaxColumns) + "c\n"
	if _, err := Read("wide.csv", []byte(header+"x\n")); !errors.Is(err, ErrTooManyColumns) {
		t.Errorf("%d columns: err = %v, want ErrTooManyColumns", MaxColumns+1, err)
	}
}

func TestSuggest(t *testing.T) {
	headers := []string{"N°", "CÉDULA", "Nombres", "Apellidos", "Fecha Nac.", "Teléfono celular", "Correo", "Columna rara"}
	got := Suggest("patients", headers)
	want := Mapping{"document": 1, "first_name": 2, "last_name": 3, "phone": 5, "email": 6}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("suggested[%s] = %d, want %d (all: %v)", k, got[k], v, got)
		}
	}
	if _, ok := got["notes"]; ok {
		t.Errorf("an unknown column was suggested: %v", got)
	}

	records := Suggest("records", []string{"Cédula del paciente", "Fecha de la consulta", "Motivo de consulta", "Dx", "Presión arterial", "Peso (kg)"})
	for k, v := range map[string]int{"document": 0, "date": 1, "motive": 2, "diagnosis": 3, "blood_pressure": 4, "weight": 5} {
		if records[k] != v {
			t.Errorf("records suggested[%s] = %d, want %d (all: %v)", k, records[k], v, records)
		}
	}
}

func TestICD10Category(t *testing.T) {
	for in, want := range map[string]string{
		"J45.9 Asma":           "J45",
		"j00 - Rinofaringitis": "J00",
		"E119":                 "E11",
		"Asma bronquial":       "",
		"":                     "",
	} {
		if got := ICD10Category(in); got != want {
			t.Errorf("ICD10Category(%q) = %q, want %q", in, got, want)
		}
	}
}

// A value far to the right on every row must not keep 16 384 cells per row.
func TestReadRefusesAbsurdlyWideRows(t *testing.T) {
	far := make([]any, maxRowWidth+1)
	far[maxRowWidth] = "x"
	data := xlsxWith(t, map[int][]any{1: {"documento"}, 2: far})
	if _, err := Read("far-right.xlsx", data); !errors.Is(err, ErrTooManyColumns) {
		t.Errorf("err = %v, want ErrTooManyColumns", err)
	}
}

func TestCollectorCopiesTruncatedRows(t *testing.T) {
	wide := make([]string, maxRowWidth)
	for i := range wide {
		wide[i] = "x"
	}
	var c collector
	if err := c.add(1, wide); err != nil {
		t.Fatal(err)
	}
	if got := cap(c.rows[0].cells); got >= maxRowWidth {
		t.Errorf("cap = %d, the whole row is still retained", got)
	}
}

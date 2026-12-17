package dataimport

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
)

// Limits of an import file.
const (
	MaxFileSize = 5 << 20 // bytes
	MaxRows     = 5000    // data rows (header excluded)
	MaxColumns  = 100     // header columns
	// maxSheetRows caps the rows read from a sheet, blank ones included (a
	// stray cell far below the data must not make the reader walk a million
	// empty rows).
	maxSheetRows = 4 * MaxRows
	// maxRowWidth: a row with a value further right than this is not a table.
	maxRowWidth = 4 * MaxColumns
	// Unzipped size limits of an .xlsx: a 5 MB file that inflates past them
	// (a zip bomb) is refused instead of filling memory or disk.
	maxUnzipSize    = 64 << 20
	maxUnzipXMLSize = 16 << 20
)

var (
	// ErrUnsupported: not an .xlsx or .csv file, or it can't be read as one.
	ErrUnsupported = errors.New("dataimport: unsupported or unreadable file")
	// ErrEmpty: no header row or no data rows.
	ErrEmpty = errors.New("dataimport: the file has no data rows")
	// ErrTooManyRows: more than MaxRows data rows.
	ErrTooManyRows = errors.New("dataimport: too many rows")
	// ErrTooManyColumns: a header with more than MaxColumns columns.
	ErrTooManyColumns = errors.New("dataimport: too many columns")
)

// Row is one data row of the file.
type Row struct {
	// Number is the row's number in the spreadsheet (the header is row 1),
	// so users find it in their file.
	Number int
	Cells  []string // trimmed, one per header (padded)
}

// Table is a file's first sheet: the header row and the non-blank data rows.
type Table struct {
	Headers []string
	Rows    []Row
}

// Read parses an .xlsx (first sheet) or .csv file. The first row is the
// header; blank rows are skipped. Excel cells are read raw: dates come as
// serial numbers and numbers without their display format (ParseDate takes
// both), so a cédula keeps its digits. Reading stops as soon as a limit
// (MaxRows, MaxColumns) is passed.
func Read(fileName string, data []byte) (*Table, error) {
	var rows collector
	var err error
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".xlsx":
		err = readXLSX(data, &rows)
	case ".csv", ".txt":
		err = readCSV(data, &rows)
	default:
		return nil, ErrUnsupported
	}
	if err != nil {
		return nil, err
	}
	return newTable(rows.rows)
}

// rawRow is a non-blank row as read, with its number in the file (1-based).
type rawRow struct {
	number int
	cells  []string
}

// collector keeps the non-blank rows while they are read and fails once
// there are more than the header plus MaxRows of them. Cells past
// MaxColumns+1 are dropped (one more is kept so the header check sees it),
// and an absurdly wide row refuses the file.
type collector struct {
	rows []rawRow
}

func (c *collector) add(number int, cells []string) error {
	if blank(cells) {
		return nil
	}
	if len(c.rows) == MaxRows+1 {
		return ErrTooManyRows
	}
	// Empty cells to the right (leftover formatting) don't count.
	for cells[len(cells)-1] == "" {
		cells = cells[:len(cells)-1]
	}
	if len(cells) > maxRowWidth {
		return ErrTooManyColumns
	}
	// Copy: reslicing would keep the whole row (up to 16 384 cells in an
	// .xlsx) alive for every row kept.
	cells = slices.Clone(cells[:min(len(cells), MaxColumns+1)])
	c.rows = append(c.rows, rawRow{number: number, cells: cells})
	return nil
}

func readXLSX(data []byte, out *collector) error {
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		UnzipSizeLimit:    maxUnzipSize,
		UnzipXMLSizeLimit: maxUnzipXMLSize,
	})
	if err != nil {
		return ErrUnsupported
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return ErrEmpty
	}
	rows, err := f.Rows(sheets[0])
	if err != nil {
		return ErrUnsupported
	}
	defer rows.Close()
	// Next walks every row number, empty rows in between included, so the
	// count is the row number.
	for number := 1; rows.Next(); number++ {
		if number > maxSheetRows {
			return ErrTooManyRows
		}
		cells, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return ErrUnsupported
		}
		if err := out.add(number, cells); err != nil {
			return err
		}
	}
	if rows.Error() != nil {
		return ErrUnsupported
	}
	return nil
}

// readCSV reads UTF-8 (with or without BOM) or, when the bytes are not valid
// UTF-8, Windows-1252 (what Excel in Spanish saves as "CSV"). The delimiter
// is whichever of ; , or tab appears most in the first line.
func readCSV(data []byte, out *collector) error {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(data) {
		decoded, err := charmap.Windows1252.NewDecoder().Bytes(data)
		if err != nil {
			return ErrUnsupported
		}
		data = decoded
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = detectDelimiter(data)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	for {
		rec, err := r.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return ErrUnsupported
		}
		// The reader skips empty lines: take the line from the reader.
		line, _ := r.FieldPos(0)
		if err := out.add(line, rec); err != nil {
			return err
		}
	}
}

func detectDelimiter(data []byte) rune {
	line := data
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		line = data[:i]
	}
	best, bestCount := ',', -1
	for _, d := range []rune{';', ',', '\t'} {
		if n := strings.Count(string(line), string(d)); n > bestCount {
			best, bestCount = d, n
		}
	}
	return best
}

// newTable takes the first row as the header and the rest as data.
func newTable(records []rawRow) (*Table, error) {
	if len(records) == 0 {
		return nil, ErrEmpty
	}
	headers := trimAll(records[0].cells)
	for len(headers) > 0 && headers[len(headers)-1] == "" {
		headers = headers[:len(headers)-1]
	}
	if len(headers) > MaxColumns {
		return nil, ErrTooManyColumns
	}
	if len(headers) == 0 {
		return nil, ErrEmpty
	}
	t := &Table{Headers: headers}
	for _, rec := range records[1:] {
		cells := trimAll(rec.cells)
		if len(cells) < len(headers) {
			cells = append(cells, make([]string, len(headers)-len(cells))...)
		}
		t.Rows = append(t.Rows, Row{Number: rec.number, Cells: cells[:len(headers)]})
	}
	if len(t.Rows) == 0 {
		return nil, ErrEmpty
	}
	return t, nil
}

func blank(rec []string) bool {
	for _, v := range rec {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

func trimAll(rec []string) []string {
	out := make([]string, len(rec))
	for i, v := range rec {
		out[i] = strings.TrimSpace(strings.ReplaceAll(v, " ", " "))
	}
	return out
}

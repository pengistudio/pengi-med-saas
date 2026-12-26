package clinical_models

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// DATE(date) compared in a WHERE reads every appointment of the clinic on
// PostgreSQL. CI runs SQLite, where that works and nobody would notice, so the
// source is checked: the day filter is WhereDateBetween.
func TestAppointmentDayFilter_UsesWhereDateBetween(t *testing.T) {
	filter := regexp.MustCompile(`(?i)DATE\((appointments\.)?date\)\s*(=|<|>|BETWEEN|IN\b)`)
	files := 0
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files++
		n := len(filter.FindAll(src, -1))
		if filepath.Base(path) == "appointment.go" && n == 2 {
			return nil // WhereDateBetween itself, on SQLite
		}
		if n > 0 {
			t.Errorf("%s filters by DATE(date); use WhereDateBetween", path)
		}
		return nil
	})
	if err != nil || files < 100 {
		t.Fatalf("read %d files: %v", files, err)
	}
}

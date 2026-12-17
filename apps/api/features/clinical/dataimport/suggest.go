package dataimport

import (
	"strings"
	"unicode"
)

// Mapping sends a field key to the index of its column in the file.
type Mapping map[string]int

// Suggest proposes a mapping for kind from the file's headers, by header
// synonyms (Spanish and English, accents and punctuation ignored): exact
// matches first, then headers that contain a synonym. Each column and each
// field is used at most once. Kept apart from validation so a smarter
// suggester (phase 2) can replace it.
func Suggest(kind string, headers []string) Mapping {
	fields := Fields(kind)
	normalized := make([]string, len(headers))
	for i, h := range headers {
		normalized[i] = normalizeHeader(h)
	}
	mapping := Mapping{}
	used := map[int]bool{}
	assign := func(match func(header, synonym string) bool) {
		for _, f := range fields {
			if _, done := mapping[f.Key]; done {
				continue
			}
		columns:
			for i, h := range normalized {
				if used[i] || h == "" {
					continue
				}
				for _, s := range f.synonyms {
					if match(h, s) {
						mapping[f.Key] = i
						used[i] = true
						break columns
					}
				}
			}
		}
	}
	assign(func(h, s string) bool { return h == s })
	// Short synonyms ("ci", "pa", "fc") only count as the whole header.
	assign(func(h, s string) bool {
		return len(s) >= 4 && strings.Contains(" "+h+" ", " "+s+" ")
	})
	return mapping
}

// normalizeHeader lowercases h, drops accents and turns anything that is not
// a letter or digit into single spaces.
func normalizeHeader(h string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(h) {
		r = foldAccent(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
			continue
		}
		space = true
	}
	return b.String()
}

func foldAccent(r rune) rune {
	switch r {
	case 'á', 'à', 'ä', 'â':
		return 'a'
	case 'é', 'è', 'ë', 'ê':
		return 'e'
	case 'í', 'ì', 'ï', 'î':
		return 'i'
	case 'ó', 'ò', 'ö', 'ô':
		return 'o'
	case 'ú', 'ù', 'ü', 'û':
		return 'u'
	case 'ñ':
		return 'n'
	}
	return r
}

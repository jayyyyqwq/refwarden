// Package match scores how closely a citation resembles a candidate record.
package match

import (
	"strings"
	"unicode"
)

// Normalize lowercases s and reduces it to space-separated letters and digits.
func Normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Surnames extracts the surname of every author in a free-text author field.
//
// Names are separated by ";" or " and ". If neither appears, commas separate
// names. Use ";" together with "Last, First" ordering to avoid ambiguity.
// "et al" is ignored.
func Surnames(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	raw = strings.ReplaceAll(raw, " and ", ";")
	sep := ";"
	if !strings.Contains(raw, ";") {
		sep = ","
	}
	var out []string
	for _, part := range strings.Split(raw, sep) {
		if name := surnameOf(part); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func surnameOf(name string) string {
	if before, _, found := strings.Cut(name, ","); found {
		name = before
	}
	fields := strings.Fields(Normalize(name))
	if len(fields) == 0 || strings.Join(fields, " ") == "et al" {
		return ""
	}
	return fields[len(fields)-1]
}

// SurnamesOfFull returns the surnames of already-separated "Given Family" names.
func SurnamesOfFull(names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		fields := strings.Fields(Normalize(n))
		if len(fields) > 0 {
			out = append(out, fields[len(fields)-1])
		}
	}
	return out
}

// AuthorOverlap is the fraction of cited surnames found among the candidate's.
// Using the cited side as the denominator keeps "et al." citations fair.
func AuthorOverlap(cited, candidate []string) float64 {
	if len(cited) == 0 {
		return 0
	}
	have := make(map[string]struct{}, len(candidate))
	for _, s := range candidate {
		have[s] = struct{}{}
	}
	hit := 0
	for _, s := range cited {
		if _, ok := have[s]; ok {
			hit++
		}
	}
	return float64(hit) / float64(len(cited))
}

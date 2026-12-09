// Package benchmark scores refwarden's verdicts against a labelled citation set.
//
// The metric logic (per-class precision, recall and F1, macro and micro
// averages, a confusion matrix, and a "relaxed" mode that treats valid and
// partially_valid as the same) follows evaluate_verdicts.py from
// Citation-Hallucination-Detection by Vikranth Udandarao and Nipun Misra
// (MIT licence). It is rewritten in Go and matches cases by position instead of
// by fuzzy title lookup.
package benchmark

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/jayyyyqwq/refwarden/internal/model"
)

// Case is one labelled citation.
type Case struct {
	Citation model.Citation
	Want     model.Label
}

// Classes are the labels a benchmark can expect, in report order.
var Classes = []model.Label{model.Valid, model.PartiallyValid, model.Hallucinated}

// Load reads a CSV with the columns Author, Title, Year, Venue and Label
// (header names are case-insensitive; other columns are ignored).
func Load(path string) ([]Case, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true // the upstream files are not strictly RFC 4180
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("%s: read header: %w", path, err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))] = i
	}
	for _, need := range []string{"title", "label"} {
		if _, ok := col[need]; !ok {
			return nil, fmt.Errorf("%s: missing the %q column", path, need)
		}
	}

	var cases []Case
	for line := 2; ; line++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, line, err)
		}
		get := func(name string) string {
			if i, ok := col[name]; ok && i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		want, err := ParseLabel(get("label"))
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, line, err)
		}
		year, _ := strconv.Atoi(get("year"))
		cases = append(cases, Case{
			Citation: model.Citation{Author: get("author"), Title: get("title"), Year: year, Venue: get("venue")},
			Want:     want,
		})
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("%s has no cases", path)
	}
	return cases, nil
}

// ParseLabel accepts "Valid", "Partially Valid", "partially_valid", "Hallucinated", ...
func ParseLabel(s string) (model.Label, error) {
	norm := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), " ", "_")
	for _, c := range Classes {
		if string(c) == norm {
			return c, nil
		}
	}
	return "", fmt.Errorf("unknown label %q (want valid, partially_valid or hallucinated)", s)
}

// ClassScore holds precision, recall and F1 for one label.
type ClassScore struct {
	Precision, Recall, F1 float64
	Support               int
}

// Report is the outcome of scoring a set of verdicts.
type Report struct {
	N         int
	Relaxed   bool
	Confusion map[model.Label]map[model.Label]int // gold -> predicted
	PerClass  map[model.Label]ClassScore
	Accuracy  float64
	MacroF1   float64
}

// Score compares predictions with the expected labels, position by position.
// A prediction outside the three classes (such as "unverified") counts as wrong.
// In relaxed mode, valid and partially_valid are interchangeable.
func Score(cases []Case, got []model.Label, relaxed bool) (Report, error) {
	if len(cases) != len(got) {
		return Report{}, fmt.Errorf("%d cases but %d predictions", len(cases), len(got))
	}
	rep := Report{
		N:         len(cases),
		Relaxed:   relaxed,
		Confusion: map[model.Label]map[model.Label]int{},
		PerClass:  map[model.Label]ClassScore{},
	}
	for _, c := range Classes {
		rep.Confusion[c] = map[model.Label]int{}
	}

	correct := 0
	for i, c := range cases {
		pred := got[i]
		if relaxed && isValidish(c.Want) && isValidish(pred) {
			pred = c.Want
		}
		rep.Confusion[c.Want][pred]++
		if pred == c.Want {
			correct++
		}
	}
	if rep.N > 0 {
		rep.Accuracy = float64(correct) / float64(rep.N)
	}

	for _, c := range Classes {
		tp := rep.Confusion[c][c]
		fp, fn := 0, 0
		for _, g := range Classes {
			if g != c {
				fp += rep.Confusion[g][c]
			}
		}
		for pred, n := range rep.Confusion[c] {
			if pred != c {
				fn += n
			}
		}
		s := ClassScore{Support: tp + fn}
		s.Precision = ratio(tp, tp+fp)
		s.Recall = ratio(tp, tp+fn)
		if s.Precision+s.Recall > 0 {
			s.F1 = 2 * s.Precision * s.Recall / (s.Precision + s.Recall)
		}
		rep.PerClass[c] = s
		rep.MacroF1 += s.F1 / float64(len(Classes))
	}
	return rep, nil
}

func isValidish(l model.Label) bool { return l == model.Valid || l == model.PartiallyValid }

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// String renders the report as a plain-text table.
func (r Report) String() string {
	var b strings.Builder
	mode := "strict"
	if r.Relaxed {
		mode = "relaxed (valid and partially_valid interchangeable)"
	}
	fmt.Fprintf(&b, "%d cases, %s scoring\n\n", r.N, mode)
	fmt.Fprintf(&b, "%-16s %9s %9s %9s %8s\n", "class", "precision", "recall", "F1", "support")
	for _, c := range Classes {
		s := r.PerClass[c]
		fmt.Fprintf(&b, "%-16s %9.2f %9.2f %9.2f %8d\n", c, s.Precision, s.Recall, s.F1, s.Support)
	}
	fmt.Fprintf(&b, "\naccuracy %.1f%%   macro F1 %.2f\n\nconfusion (rows: expected, columns: predicted)\n", 100*r.Accuracy, r.MacroF1)
	cols := append(append([]model.Label{}, Classes...), model.Unverified)
	fmt.Fprintf(&b, "%-16s", "")
	for _, c := range cols {
		fmt.Fprintf(&b, " %15s", c)
	}
	b.WriteString("\n")
	for _, g := range Classes {
		fmt.Fprintf(&b, "%-16s", g)
		for _, c := range cols {
			fmt.Fprintf(&b, " %15d", r.Confusion[g][c])
		}
		b.WriteString("\n")
	}
	return b.String()
}

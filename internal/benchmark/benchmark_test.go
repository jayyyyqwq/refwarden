package benchmark

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jayyyyqwq/refwarden/internal/model"
)

func approx(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseLabel(t *testing.T) {
	for in, want := range map[string]model.Label{
		"Valid": model.Valid, "Partially Valid": model.PartiallyValid,
		"partially_valid": model.PartiallyValid, " HALLUCINATED ": model.Hallucinated,
	} {
		if got, err := ParseLabel(in); err != nil || got != want {
			t.Errorf("ParseLabel(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseLabel("maybe"); err == nil {
		t.Error("expected an error for an unknown label")
	}
}

func cases(wants ...model.Label) []Case {
	out := make([]Case, len(wants))
	for i, w := range wants {
		out[i] = Case{Want: w}
	}
	return out
}

func TestScoreStrict(t *testing.T) {
	cs := cases(model.Valid, model.Valid, model.PartiallyValid, model.Hallucinated)
	got := []model.Label{model.Valid, model.PartiallyValid, model.PartiallyValid, model.Unverified}
	rep, err := Score(cs, got, false)
	if err != nil {
		t.Fatal(err)
	}
	approx(t, rep.Accuracy, 0.5)
	v := rep.PerClass[model.Valid]
	approx(t, v.Precision, 1)
	approx(t, v.Recall, 0.5)
	p := rep.PerClass[model.PartiallyValid]
	approx(t, p.Precision, 0.5)
	approx(t, p.Recall, 1)
	h := rep.PerClass[model.Hallucinated]
	approx(t, h.Recall, 0)
	if rep.Confusion[model.Hallucinated][model.Unverified] != 1 {
		t.Error("an unverified prediction must show up in the confusion matrix")
	}
}

func TestScoreRelaxedTreatsValidAndPartialAsOne(t *testing.T) {
	cs := cases(model.Valid, model.PartiallyValid, model.Hallucinated)
	got := []model.Label{model.PartiallyValid, model.Valid, model.Hallucinated}
	strict, _ := Score(cs, got, false)
	relaxed, _ := Score(cs, got, true)
	approx(t, strict.Accuracy, 1.0/3)
	approx(t, relaxed.Accuracy, 1)
}

func TestScoreRejectsLengthMismatch(t *testing.T) {
	if _, err := Score(cases(model.Valid), nil, false); err == nil {
		t.Fatal("expected an error")
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.csv")
	body := "\ufeffID,Author,Title,Year,Venue,Label,DOI\n" +
		`1,"A. Smith, B. Jones","A Title, With Comma",2020,Venue,Valid,x` + "\n" +
		`2,C. Lee,Another,not-a-year,,Partially Valid,` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cs, err := Load(path)
	if err != nil || len(cs) != 2 {
		t.Fatalf("got %v, %v", cs, err)
	}
	if cs[0].Citation.Title != "A Title, With Comma" || cs[0].Citation.Year != 2020 || cs[0].Want != model.Valid {
		t.Errorf("unexpected first case %+v", cs[0])
	}
	if cs[1].Citation.Year != 0 || cs[1].Want != model.PartiallyValid {
		t.Errorf("unexpected second case %+v", cs[1])
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"no label col": "Title\nx\n",
		"bad label":    "Title,Label\nx,maybe\n",
		"no rows":      "Title,Label\n",
	} {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".csv")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if _, err := Load(filepath.Join(dir, "missing.csv")); err == nil {
		t.Error("expected an error for a missing file")
	}
}

func TestReportString(t *testing.T) {
	rep, _ := Score(cases(model.Valid), []model.Label{model.Valid}, false)
	out := rep.String()
	for _, want := range []string{"precision", "confusion", "unverified", "accuracy 100.0%"} {
		if !strings.Contains(out, want) {
			t.Errorf("report is missing %q", want)
		}
	}
}

func TestBundledBenchmarkLoads(t *testing.T) {
	cs, err := Load(filepath.Join("..", "..", "testdata", "benchmark.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) < 100 {
		t.Fatalf("expected the bundled benchmark to have 100+ cases, got %d", len(cs))
	}
}

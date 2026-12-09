package pipeline

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jayyyyqwq/refwarden/internal/model"
	"github.com/jayyyyqwq/refwarden/internal/sources"
)

type fakeSource struct {
	name  string
	cands []model.Candidate
	err   error
}

func (f fakeSource) Name() string { return f.name }
func (f fakeSource) Search(context.Context, string) ([]model.Candidate, error) {
	return f.cands, f.err
}

type fakeJudge struct {
	verdict model.Verdict
	err     error
	called  bool
}

func (f *fakeJudge) Judge(context.Context, model.Citation, []model.Ranked) (model.Verdict, error) {
	f.called = true
	return f.verdict, f.err
}

var resnet = model.Candidate{
	ID:      "10.1109/CVPR.2016.90",
	Source:  "crossref",
	Title:   "Deep Residual Learning for Image Recognition",
	Year:    2016,
	Authors: []string{"Kaiming He", "Xiangyu Zhang", "Shaoqing Ren", "Jian Sun"},
}

var resnetCitation = model.Citation{
	Author: "Kaiming He; Xiangyu Zhang",
	Title:  "Deep Residual Learning for Image Recognition",
	Year:   2016,
}

func TestCheck(t *testing.T) {
	down := errors.New("http 503")

	tests := []struct {
		name      string
		srcs      []sources.Source
		citation  model.Citation
		judge     *fakeJudge
		wantLabel model.Label
		wantJudge bool
	}{
		{
			name:      "exact match is valid without calling the judge",
			srcs:      []sources.Source{fakeSource{name: "crossref", cands: []model.Candidate{resnet}}},
			citation:  resnetCitation,
			judge:     &fakeJudge{},
			wantLabel: model.Valid,
		},
		{
			name: "unrelated pool means hallucinated",
			srcs: []sources.Source{fakeSource{name: "crossref", cands: []model.Candidate{resnet}}},
			citation: model.Citation{
				Author: "Jane Smith", Title: "Quantum Gradient Descent for Hallucination Free Transformers", Year: 2023,
			},
			judge:     &fakeJudge{},
			wantLabel: model.Hallucinated,
		},
		{
			name:      "every source failing is unverified, not hallucinated",
			srcs:      []sources.Source{fakeSource{name: "a", err: down}, fakeSource{name: "b", err: down}},
			citation:  resnetCitation,
			judge:     &fakeJudge{},
			wantLabel: model.Unverified,
		},
		{
			name:      "one failing source still lets another validate",
			srcs:      []sources.Source{fakeSource{name: "a", err: down}, fakeSource{name: "b", cands: []model.Candidate{resnet}}},
			citation:  resnetCitation,
			judge:     &fakeJudge{},
			wantLabel: model.Valid,
		},
		{
			name: "right title wrong authors goes to the judge",
			srcs: []sources.Source{fakeSource{name: "crossref", cands: []model.Candidate{resnet}}},
			citation: model.Citation{
				Author: "Jane Smith", Title: "Deep Residual Learning for Image Recognition", Year: 2016,
			},
			judge:     &fakeJudge{verdict: model.Verdict{Label: model.PartiallyValid, Confidence: 0.6}},
			wantLabel: model.PartiallyValid,
			wantJudge: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Pipeline{Sources: tt.srcs, Judge: tt.judge}
			got := p.Check(context.Background(), tt.citation)
			if got.Label != tt.wantLabel {
				t.Fatalf("label = %q, want %q (verdict %+v)", got.Label, tt.wantLabel, got)
			}
			if tt.judge.called != tt.wantJudge {
				t.Fatalf("judge called = %v, want %v", tt.judge.called, tt.wantJudge)
			}
		})
	}
}

func TestCheckRecordsSourceErrors(t *testing.T) {
	p := &Pipeline{Sources: []sources.Source{
		fakeSource{name: "a", err: errors.New("boom")},
		fakeSource{name: "b", cands: []model.Candidate{resnet}},
	}}
	got := p.Check(context.Background(), resnetCitation)
	if got.SourceErrors["a"] != "boom" {
		t.Fatalf("source error not recorded: %+v", got.SourceErrors)
	}
}

func TestPartialOutageLowersHallucinatedConfidence(t *testing.T) {
	p := &Pipeline{Sources: []sources.Source{
		fakeSource{name: "a", err: errors.New("boom")},
		fakeSource{name: "b"},
		fakeSource{name: "c"},
	}}
	got := p.Check(context.Background(), model.Citation{Author: "Jane Smith", Title: "A Paper That Does Not Exist", Year: 2024})
	if got.Label != model.Hallucinated || got.Confidence >= 0.9 {
		t.Fatalf("want hallucinated with reduced confidence, got %+v", got)
	}
}

func TestOneAnsweringSourceIsNotEnoughToCallACitationFabricated(t *testing.T) {
	p := &Pipeline{Sources: []sources.Source{
		fakeSource{name: "a", err: errors.New("http 429")},
		fakeSource{name: "b", err: errors.New("http 429")},
		fakeSource{name: "c"},
	}}
	got := p.Check(context.Background(), model.Citation{Author: "Jane Smith", Title: "A Paper That Does Not Exist", Year: 2024})
	if got.Label != model.Unverified {
		t.Fatalf("one answering source must give unverified, got %+v", got)
	}
	if !strings.Contains(got.Reason, "1 of 3") {
		t.Fatalf("reason should say how many sources answered: %q", got.Reason)
	}
}

func TestFallbackNamesTheDisagreeingFields(t *testing.T) {
	cand := resnet
	cand.Year = 2025
	p := &Pipeline{Sources: []sources.Source{fakeSource{name: "crossref", cands: []model.Candidate{cand}}}}
	got := p.Check(context.Background(), resnetCitation)
	if got.Label != model.PartiallyValid {
		t.Fatalf("label = %q, want partially_valid", got.Label)
	}
	if want := "closest record: year differs (cited 2016, record 2025)"; got.Reason != want {
		t.Fatalf("reason = %q, want %q", got.Reason, want)
	}
}

func TestJudgeErrorFallsBackToScore(t *testing.T) {
	cand := resnet
	cand.Authors = []string{"Somebody Else"}
	p := &Pipeline{
		Sources: []sources.Source{fakeSource{name: "crossref", cands: []model.Candidate{cand}}},
		Judge:   &fakeJudge{err: errors.New("llm down")},
	}
	got := p.Check(context.Background(), resnetCitation)
	if got.Label != model.PartiallyValid {
		t.Fatalf("label = %q, want partially_valid", got.Label)
	}
	if got.Reason == "" {
		t.Fatal("fallback should explain why the judge was skipped")
	}
}

package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jayyyyqwq/refwarden/internal/model"
	"github.com/jayyyyqwq/refwarden/internal/pipeline"
	"github.com/jayyyyqwq/refwarden/internal/sources"
)

type demoSource struct {
	name       string
	candidates []model.Candidate
	err        error
}

func (s demoSource) Name() string { return s.name }

func (s demoSource) Search(context.Context, string) ([]model.Candidate, error) {
	return s.candidates, s.err
}

func demo(out io.Writer) error {
	known := model.Citation{
		Title: "Deep Residual Learning for Image Recognition", Author: "Kaiming He", Year: 2016,
	}
	catalogue := []sources.Source{
		demoSource{name: "fixture-a", candidates: []model.Candidate{{
			Title: known.Title, Authors: []string{known.Author}, Year: known.Year,
			Source: "fixture-a", ID: "10.1109/CVPR.2016.90",
		}}},
		demoSource{name: "fixture-b"},
	}
	unavailable := errors.New("fixture provider unavailable")
	cases := []struct {
		name     string
		citation model.Citation
		sources  []sources.Source
	}{
		{"Matching record", known, catalogue},
		{"Missing record", model.Citation{Title: "Quantum Tuning of Imaginary Compilers"}, catalogue},
		{"Provider outage", known, []sources.Source{
			demoSource{name: "fixture-a", err: unavailable},
			demoSource{name: "fixture-b", err: unavailable},
		}},
	}
	for _, example := range cases {
		p := pipeline.Pipeline{Sources: example.sources}
		verdict := p.Check(context.Background(), example.citation)
		if _, err := fmt.Fprintf(out, "%-16s %-13s %s\n", example.name, verdict.Label, verdict.Reason); err != nil {
			return err
		}
	}
	return nil
}

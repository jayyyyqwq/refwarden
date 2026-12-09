// Package pipeline decides whether a citation points at a real publication.
package pipeline

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/jayyyyqwq/refwarden/internal/match"
	"github.com/jayyyyqwq/refwarden/internal/model"
	"github.com/jayyyyqwq/refwarden/internal/sources"
)

const (
	strictThreshold    = 0.92 // best strict score needed to call a citation valid outright
	candidateThreshold = 0.70 // minimum loose score to be shown to the judge
	fallbackValidAt    = 0.85 // without a judge, loose score at or above this is "valid"
	maxCandidates      = 5
	minAnswering       = 2 // sources that must respond before "no match" can mean hallucinated
)

// Judge picks among near-miss candidates, typically by asking an LLM.
type Judge interface {
	Judge(ctx context.Context, c model.Citation, candidates []model.Ranked) (model.Verdict, error)
}

type Pipeline struct {
	Sources []sources.Source
	Judge   Judge // optional; nil means a score-based fallback is used
}

// Check classifies one citation. It queries every source once, concurrently,
// and reuses that pool for both the strict and the loose pass.
func (p *Pipeline) Check(ctx context.Context, c model.Citation) model.Verdict {
	pool, errs := p.gather(ctx, c.Title)
	if len(p.Sources) > 0 && len(errs) == len(p.Sources) {
		return model.Verdict{
			Label:        model.Unverified,
			Reason:       "every source failed, nothing can be said about this citation",
			SourceErrors: errs,
		}
	}

	cited := match.Surnames(c.Author)

	if best, score, ok := bestStrict(c, cited, pool); ok {
		return model.Verdict{
			Label:         model.Valid,
			Confidence:    0.95,
			MatchedSource: best.Source,
			MatchedID:     best.ID,
			Reason:        fmt.Sprintf("strict match score %.2f", score),
			SourceErrors:  errs,
		}
	}

	ranked := rankLoose(c, cited, pool)
	if len(ranked) == 0 {
		// "Nothing found" only means something if enough databases actually looked.
		if answered := len(p.Sources) - len(errs); answered < min(minAnswering, len(p.Sources)) {
			return model.Verdict{
				Label:        model.Unverified,
				Reason:       fmt.Sprintf("no match, but only %d of %d sources answered: too few to call it fabricated", answered, len(p.Sources)),
				SourceErrors: errs,
			}
		}
		confidence := 0.9
		if len(errs) > 0 {
			confidence = 0.6 // some sources were down, so absence is weaker evidence
		}
		return model.Verdict{
			Label:        model.Hallucinated,
			Confidence:   confidence,
			Reason:       "no record resembles this citation",
			SourceErrors: errs,
		}
	}

	v := p.decide(ctx, c, cited, ranked)
	v.SourceErrors = errs
	return v
}

func (p *Pipeline) decide(ctx context.Context, c model.Citation, cited []string, ranked []model.Ranked) model.Verdict {
	if p.Judge == nil {
		return fallback(c, cited, ranked, "")
	}
	v, err := p.Judge.Judge(ctx, c, ranked)
	if err != nil {
		return fallback(c, cited, ranked, "judge failed: "+err.Error()+"; ")
	}
	return v
}

func fallback(c model.Citation, cited []string, ranked []model.Ranked, note string) model.Verdict {
	best := ranked[0]
	v := model.Verdict{
		Label:         model.PartiallyValid,
		Confidence:    best.Score,
		MatchedSource: best.Source,
		MatchedID:     best.ID,
		Reason:        note + explain(c, cited, best.Candidate),
	}
	if best.Score >= fallbackValidAt {
		v.Label = model.Valid
		v.Confidence = min(0.85, best.Score)
	}
	return v
}

// explain names the fields of the closest record that disagree with the citation.
func explain(c model.Citation, cited []string, cand model.Candidate) string {
	var diffs []string
	if match.TokenSetRatio(match.Normalize(c.Title), match.Normalize(cand.Title)) < 0.95 {
		diffs = append(diffs, "title differs")
	}
	if len(cited) > 0 && match.AuthorOverlap(cited, match.SurnamesOfFull(cand.Authors)) < 1 {
		diffs = append(diffs, "authors differ")
	}
	if c.Year != 0 && cand.Year != 0 && c.Year != cand.Year {
		diffs = append(diffs, fmt.Sprintf("year differs (cited %d, record %d)", c.Year, cand.Year))
	}
	if len(diffs) == 0 {
		return "closest record agrees on every checked field"
	}
	return "closest record: " + strings.Join(diffs, ", ")
}

// gather queries all sources in parallel. Results keep source order so runs
// are deterministic. Failed sources are reported in errs, not silently dropped.
func (p *Pipeline) gather(ctx context.Context, title string) ([]model.Candidate, map[string]string) {
	type result struct {
		cands []model.Candidate
		err   error
	}
	results := make([]result, len(p.Sources))
	var wg sync.WaitGroup
	for i, s := range p.Sources {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cands, err := s.Search(ctx, title)
			results[i] = result{cands, err}
		}()
	}
	wg.Wait()

	var pool []model.Candidate
	var errs map[string]string
	for i, r := range results {
		if r.err != nil {
			if errs == nil {
				errs = make(map[string]string)
			}
			errs[p.Sources[i].Name()] = r.err.Error()
			continue
		}
		pool = append(pool, r.cands...)
	}
	return pool, errs
}

func bestStrict(c model.Citation, cited []string, pool []model.Candidate) (model.Candidate, float64, bool) {
	var best model.Candidate
	bestScore := 0.0
	for _, cand := range pool {
		if s := match.StrictScore(c, cited, cand); s > bestScore {
			best, bestScore = cand, s
		}
	}
	return best, bestScore, bestScore >= strictThreshold
}

func rankLoose(c model.Citation, cited []string, pool []model.Candidate) []model.Ranked {
	var ranked []model.Ranked
	for _, cand := range pool {
		if s := match.LooseScore(c, cited, cand); s >= candidateThreshold {
			ranked = append(ranked, model.Ranked{Candidate: cand, Score: s})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Score > ranked[j].Score })
	if len(ranked) > maxCandidates {
		ranked = ranked[:maxCandidates]
	}
	return ranked
}

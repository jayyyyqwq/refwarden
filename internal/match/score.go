package match

import (
	"github.com/jayyyyqwq/refwarden/internal/model"
)

// StrictScore weighs a candidate for the high-precision first pass:
// title 60%, authors 30%, exact year 10%.
func StrictScore(c model.Citation, citedSurnames []string, cand model.Candidate) float64 {
	year := 0.0
	if c.Year != 0 && c.Year == cand.Year {
		year = 1
	}
	return 0.6*titleScore(c, cand) + 0.3*authorScore(citedSurnames, cand) + 0.1*year
}

// LooseScore weighs a candidate for the recall-oriented second pass:
// title 50%, authors 30%, year within one 20%.
func LooseScore(c model.Citation, citedSurnames []string, cand model.Candidate) float64 {
	year := 0.0
	if c.Year != 0 && cand.Year != 0 && abs(c.Year-cand.Year) <= 1 {
		year = 1
	}
	return 0.5*titleScore(c, cand) + 0.3*authorScore(citedSurnames, cand) + 0.2*year
}

// titleScore is the word-set similarity, discounted when one title is only a
// fragment of the other. Without the discount a short real title scores 1.0
// against any longer invented title that happens to contain its words.
func titleScore(c model.Citation, cand model.Candidate) float64 {
	a, b := Normalize(c.Title), Normalize(cand.Title)
	return TokenSetRatio(a, b) * (0.5 + 0.5*TokenCoverage(a, b))
}

func authorScore(citedSurnames []string, cand model.Candidate) float64 {
	return AuthorOverlap(citedSurnames, SurnamesOfFull(cand.Authors))
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

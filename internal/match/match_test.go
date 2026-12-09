package match

import (
	"math"
	"slices"
	"testing"

	"github.com/jayyyyqwq/refwarden/internal/model"
)

func approx(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNormalize(t *testing.T) {
	got := Normalize("  Attention Is All You Need: A–B  state-of-the-art!  ")
	if want := "attention is all you need a b state of the art"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSurnames(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"semicolon given-family", "Ashish Vaswani; Noam Shazeer", []string{"vaswani", "shazeer"}},
		{"semicolon family-given", "Vaswani, Ashish; Shazeer, Noam", []string{"vaswani", "shazeer"}},
		{"and", "Kaiming He and Xiangyu Zhang", []string{"he", "zhang"}},
		{"commas without semicolon", "Kaiming He, Xiangyu Zhang", []string{"he", "zhang"}},
		{"et al ignored", "Kaiming He, et al.", []string{"he"}},
		{"initials and dots", "A. Vaswani", []string{"vaswani"}},
		{"empty", "   ", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Surnames(tt.in); !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorOverlap(t *testing.T) {
	approx(t, AuthorOverlap([]string{"he"}, []string{"he", "zhang", "ren", "sun"}), 1)
	approx(t, AuthorOverlap([]string{"he", "lee"}, []string{"he"}), 0.5)
	approx(t, AuthorOverlap(nil, []string{"he"}), 0)
}

func TestRatio(t *testing.T) {
	approx(t, Ratio("abc", "abc"), 1)
	approx(t, Ratio("abc", "abd"), 2.0/3.0)
	approx(t, Ratio("", ""), 1)
	approx(t, Ratio("abc", ""), 0)
}

func TestTokenSetRatio(t *testing.T) {
	approx(t, TokenSetRatio("fuzzy wuzzy was a bear", "wuzzy fuzzy was a bear"), 1)
	approx(t, TokenSetRatio("deep residual learning", "deep residual learning for image recognition"), 1)
	approx(t, TokenSetRatio("", "anything"), 0)
	if got := TokenSetRatio("graph neural networks", "quantum gradient descent"); got > 0.5 {
		t.Fatalf("unrelated titles scored %v", got)
	}
}

func TestScores(t *testing.T) {
	c := model.Citation{Author: "Kaiming He", Title: "Deep Residual Learning for Image Recognition", Year: 2016}
	cited := Surnames(c.Author)
	real := model.Candidate{
		Title:   "Deep Residual Learning for Image Recognition",
		Year:    2016,
		Authors: []string{"Kaiming He", "Xiangyu Zhang", "Shaoqing Ren", "Jian Sun"},
	}
	approx(t, StrictScore(c, cited, real), 1)
	approx(t, LooseScore(c, cited, real), 1)

	wrongAuthor := real
	wrongAuthor.Authors = []string{"Someone Else"}
	approx(t, StrictScore(c, cited, wrongAuthor), 0.7)

	offByOne := real
	offByOne.Year = 2015
	approx(t, StrictScore(c, cited, offByOne), 0.9)
	approx(t, LooseScore(c, cited, offByOne), 1)
}

func TestTokenCoverage(t *testing.T) {
	approx(t, TokenCoverage("a b c", "a b c"), 1)
	approx(t, TokenCoverage("deep residual learning", "deep residual learning for image recognition"), 0.5)
	approx(t, TokenCoverage("", ""), 0)
}

func TestAShortRealTitleInsideALongInventedOneIsNotAFullMatch(t *testing.T) {
	c := model.Citation{Author: "Kaiming He", Title: "Deep Residual Learning", Year: 2016}
	cited := Surnames(c.Author)
	invented := model.Candidate{
		Title:   "Deep Residual Learning for Image Recognition",
		Year:    2016,
		Authors: []string{"Kaiming He"},
	}
	if got := StrictScore(c, cited, invented); got >= 0.92 {
		t.Fatalf("a shortened title must not be a strict match, scored %v", got)
	}
}

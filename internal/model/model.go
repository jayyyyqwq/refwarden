// Package model holds the plain data types shared by every other package.
package model

// Citation is one reference as written by the author of a paper.
type Citation struct {
	Author string `json:"author"`
	Title  string `json:"title"`
	Year   int    `json:"year,omitempty"`
	Venue  string `json:"venue,omitempty"`
}

// Candidate is a real bibliographic record returned by one of the sources.
type Candidate struct {
	ID      string   `json:"id"`
	Source  string   `json:"source"`
	Title   string   `json:"title"`
	Year    int      `json:"year,omitempty"`
	Venue   string   `json:"venue,omitempty"`
	Authors []string `json:"authors,omitempty"`
}

// Ranked is a Candidate together with its similarity to the citation.
type Ranked struct {
	Candidate
	Score float64 `json:"score"`
}

type Label string

const (
	Valid          Label = "valid"
	PartiallyValid Label = "partially_valid"
	Hallucinated   Label = "hallucinated"
	// Unverified means every source failed, so no claim can be made either way.
	Unverified Label = "unverified"
)

type Verdict struct {
	Label         Label             `json:"label"`
	Confidence    float64           `json:"confidence"`
	MatchedSource string            `json:"matched_source,omitempty"`
	MatchedID     string            `json:"matched_id,omitempty"`
	Reason        string            `json:"reason,omitempty"`
	SourceErrors  map[string]string `json:"source_errors,omitempty"`
}

// Record is one output line: the input citation plus its verdict.
type Record struct {
	Citation
	Verdict
}

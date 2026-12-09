package sources

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/jayyyyqwq/refwarden/internal/model"
)

// Crossref searches api.crossref.org. Setting Mailto opts into Crossref's
// "polite" pool, which has better rate limits.
type Crossref struct {
	HTTP    *http.Client
	BaseURL string
	Mailto  string
}

func NewCrossref(hc *http.Client, mailto string) *Crossref {
	return &Crossref{HTTP: hc, BaseURL: "https://api.crossref.org/works", Mailto: mailto}
}

func (*Crossref) Name() string { return "crossref" }

type crossrefResponse struct {
	Message struct {
		Items []struct {
			DOI    string   `json:"DOI"`
			Title  []string `json:"title"`
			Issued struct {
				DateParts [][]int `json:"date-parts"`
			} `json:"issued"`
			Author []struct {
				Given  string `json:"given"`
				Family string `json:"family"`
			} `json:"author"`
			ContainerTitle []string `json:"container-title"`
		} `json:"items"`
	} `json:"message"`
}

func (c *Crossref) Search(ctx context.Context, title string) ([]model.Candidate, error) {
	q := url.Values{"query.bibliographic": {title}, "rows": {"20"}}
	if c.Mailto != "" {
		q.Set("mailto", c.Mailto)
	}
	var body crossrefResponse
	if err := getJSON(ctx, c.HTTP, c.BaseURL+"?"+q.Encode(), nil, &body); err != nil {
		return nil, err
	}

	out := make([]model.Candidate, 0, len(body.Message.Items))
	for _, it := range body.Message.Items {
		cand := model.Candidate{
			ID:     it.DOI,
			Source: c.Name(),
			Title:  first(it.Title),
			Venue:  first(it.ContainerTitle),
		}
		if parts := it.Issued.DateParts; len(parts) > 0 && len(parts[0]) > 0 {
			cand.Year = parts[0][0]
		}
		for _, a := range it.Author {
			if name := strings.TrimSpace(a.Given + " " + a.Family); name != "" {
				cand.Authors = append(cand.Authors, name)
			}
		}
		out = append(out, cand)
	}
	return out, nil
}

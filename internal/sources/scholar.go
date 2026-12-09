package sources

import (
	"context"
	"net/http"
	"net/url"

	"github.com/jayyyyqwq/refwarden/internal/model"
)

// Scholar searches the Semantic Scholar Graph API. Without an API key the
// public rate limit is tight; a 429 is retried and then reported as an error.
type Scholar struct {
	HTTP    *http.Client
	BaseURL string
	APIKey  string
}

func NewScholar(hc *http.Client, apiKey string) *Scholar {
	return &Scholar{
		HTTP:    hc,
		BaseURL: "https://api.semanticscholar.org/graph/v1/paper/search",
		APIKey:  apiKey,
	}
}

func (*Scholar) Name() string { return "semanticscholar" }

type scholarResponse struct {
	Data []struct {
		PaperID string `json:"paperId"`
		Title   string `json:"title"`
		Year    int    `json:"year"`
		Venue   string `json:"venue"`
		Authors []struct {
			Name string `json:"name"`
		} `json:"authors"`
		ExternalIDs struct {
			DOI string `json:"DOI"`
		} `json:"externalIds"`
	} `json:"data"`
}

func (s *Scholar) Search(ctx context.Context, title string) ([]model.Candidate, error) {
	q := url.Values{
		"query":  {title},
		"limit":  {"20"},
		"fields": {"title,year,authors,venue,externalIds"},
	}
	header := http.Header{}
	if s.APIKey != "" {
		header.Set("x-api-key", s.APIKey)
	}
	var body scholarResponse
	if err := getJSON(ctx, s.HTTP, s.BaseURL+"?"+q.Encode(), header, &body); err != nil {
		return nil, err
	}

	out := make([]model.Candidate, 0, len(body.Data))
	for _, d := range body.Data {
		cand := model.Candidate{
			ID:     d.ExternalIDs.DOI,
			Source: s.Name(),
			Title:  d.Title,
			Year:   d.Year,
			Venue:  d.Venue,
		}
		if cand.ID == "" {
			cand.ID = d.PaperID
		}
		for _, a := range d.Authors {
			if a.Name != "" {
				cand.Authors = append(cand.Authors, a.Name)
			}
		}
		out = append(out, cand)
	}
	return out, nil
}

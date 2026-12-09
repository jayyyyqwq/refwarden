package sources

import (
	"context"
	"net/http"
	"net/url"

	"github.com/jayyyyqwq/refwarden/internal/model"
)

// OpenAlex searches api.openalex.org. Setting Mailto opts into its polite pool.
type OpenAlex struct {
	HTTP    *http.Client
	BaseURL string
	Mailto  string
	APIKey  string // optional; OpenAlex meters anonymous use by daily credits
}

func NewOpenAlex(hc *http.Client, mailto string) *OpenAlex {
	return &OpenAlex{HTTP: hc, BaseURL: "https://api.openalex.org/works", Mailto: mailto}
}

func (*OpenAlex) Name() string { return "openalex" }

type openAlexResponse struct {
	Results []struct {
		ID          string `json:"id"`
		DOI         string `json:"doi"`
		Title       string `json:"title"`
		Year        int    `json:"publication_year"`
		Authorships []struct {
			Author struct {
				DisplayName string `json:"display_name"`
			} `json:"author"`
		} `json:"authorships"`
		PrimaryLocation *struct {
			Source *struct {
				DisplayName string `json:"display_name"`
			} `json:"source"`
		} `json:"primary_location"`
	} `json:"results"`
}

func (o *OpenAlex) Search(ctx context.Context, title string) ([]model.Candidate, error) {
	q := url.Values{"search": {title}, "per_page": {"25"}}
	if o.Mailto != "" {
		q.Set("mailto", o.Mailto)
	}
	if o.APIKey != "" {
		q.Set("api_key", o.APIKey)
	}
	var body openAlexResponse
	if err := getJSON(ctx, o.HTTP, o.BaseURL+"?"+q.Encode(), nil, &body); err != nil {
		return nil, err
	}

	out := make([]model.Candidate, 0, len(body.Results))
	for _, r := range body.Results {
		cand := model.Candidate{ID: r.DOI, Source: o.Name(), Title: r.Title, Year: r.Year}
		if cand.ID == "" {
			cand.ID = r.ID
		}
		if loc := r.PrimaryLocation; loc != nil && loc.Source != nil {
			cand.Venue = loc.Source.DisplayName
		}
		for _, a := range r.Authorships {
			if a.Author.DisplayName != "" {
				cand.Authors = append(cand.Authors, a.Author.DisplayName)
			}
		}
		out = append(out, cand)
	}
	return out, nil
}

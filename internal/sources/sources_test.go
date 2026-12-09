package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func serve(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCrossref(t *testing.T) {
	srv := serve(t, `{"message":{"items":[{
		"DOI":"10.1/x","title":["Deep Residual Learning"],"container-title":["CVPR"],
		"issued":{"date-parts":[[2016,6]]},
		"author":[{"given":"Kaiming","family":"He"},{"family":"Sun"}]}]}}`)
	c := NewCrossref(srv.Client(), "")
	c.BaseURL = srv.URL

	got, err := c.Search(context.Background(), "deep residual learning")
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	r := got[0]
	if r.ID != "10.1/x" || r.Year != 2016 || r.Venue != "CVPR" || len(r.Authors) != 2 || r.Authors[0] != "Kaiming He" {
		t.Fatalf("unexpected candidate %+v", r)
	}
}

func TestCrossrefNullDateParts(t *testing.T) {
	srv := serve(t, `{"message":{"items":[{"DOI":"10.1/y","title":["T"],"issued":{"date-parts":[[null]]}}]}}`)
	c := NewCrossref(srv.Client(), "")
	c.BaseURL = srv.URL
	got, err := c.Search(context.Background(), "t")
	if err != nil || len(got) != 1 || got[0].Year != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestOpenAlex(t *testing.T) {
	srv := serve(t, `{"results":[{
		"id":"https://openalex.org/W1","doi":"https://doi.org/10.1/x","title":"Deep Residual Learning",
		"publication_year":2016,
		"authorships":[{"author":{"display_name":"Kaiming He"}}],
		"primary_location":{"source":{"display_name":"CVPR"}}},
		{"id":"https://openalex.org/W2","title":null,"primary_location":null}]}`)
	o := NewOpenAlex(srv.Client(), "")
	o.BaseURL = srv.URL

	got, err := o.Search(context.Background(), "x")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	if got[0].ID != "https://doi.org/10.1/x" || got[0].Venue != "CVPR" || got[0].Year != 2016 {
		t.Fatalf("unexpected candidate %+v", got[0])
	}
	if got[1].ID != "https://openalex.org/W2" || got[1].Title != "" {
		t.Fatalf("null fields mishandled: %+v", got[1])
	}
}

func TestScholarSendsAPIKey(t *testing.T) {
	var gotKey atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey.Store(r.Header.Get("x-api-key"))
		_, _ = w.Write([]byte(`{"data":[{"paperId":"abc","title":"T","year":2020,"authors":[{"name":"A B"}],"externalIds":null}]}`))
	}))
	t.Cleanup(srv.Close)
	s := NewScholar(srv.Client(), "secret")
	s.BaseURL = srv.URL

	got, err := s.Search(context.Background(), "t")
	if err != nil || len(got) != 1 || got[0].ID != "abc" {
		t.Fatalf("got %v, %v", got, err)
	}
	if gotKey.Load() != "secret" {
		t.Fatalf("api key header = %v", gotKey.Load())
	}
}

func TestRetriesOn429ThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(srv.Close)
	s := NewScholar(srv.Client(), "")
	s.BaseURL = srv.URL

	if _, err := s.Search(context.Background(), "t"); err != nil {
		t.Fatalf("expected success after retry, got %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}
}

func TestDoesNotRetryOn404(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	o := NewOpenAlex(srv.Client(), "")
	o.BaseURL = srv.URL

	if _, err := o.Search(context.Background(), "t"); err == nil {
		t.Fatal("expected an error")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestOpenAlexNetworkFailureKeepsCredentialsOutOfVerdictErrors(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	source := NewOpenAlex(server.Client(), "private@example.invalid")
	source.BaseURL, source.APIKey = server.URL, "synthetic-private-marker"
	_, err := source.Search(context.Background(), "test citation")
	if err == nil || strings.Contains(err.Error(), source.APIKey) || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), server.URL) {
		t.Fatal("expected a network error without URL or credentials")
	}
}

package judge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jayyyyqwq/refwarden/internal/model"
)

func chatServer(t *testing.T, content string) *LLM {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": content}}},
		})
	}))
	t.Cleanup(srv.Close)
	return &LLM{HTTP: srv.Client(), BaseURL: srv.URL, Model: "m", APIKey: "k"}
}

var ranked = []model.Ranked{
	{Candidate: model.Candidate{ID: "doi-0", Source: "crossref", Title: "A"}, Score: 0.9},
	{Candidate: model.Candidate{ID: "doi-1", Source: "openalex", Title: "B"}, Score: 0.8},
}

func TestJudgePicksCandidate(t *testing.T) {
	l := chatServer(t, "Sure! ```json\n{\"label\":\"valid\",\"confidence\":0.93,\"chosen_index\":1}\n```")
	got, err := l.Judge(context.Background(), model.Citation{Title: "B"}, ranked)
	if err != nil {
		t.Fatal(err)
	}
	if got.Label != model.Valid || got.MatchedID != "doi-1" || got.MatchedSource != "openalex" {
		t.Fatalf("unexpected verdict %+v", got)
	}
}

func TestJudgeHallucinatedNeedsNoIndex(t *testing.T) {
	l := chatServer(t, `{"label":"hallucinated","confidence":0.8,"chosen_index":-1}`)
	got, err := l.Judge(context.Background(), model.Citation{Title: "Z"}, ranked)
	if err != nil || got.Label != model.Hallucinated || got.MatchedID != "" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestJudgeRejectsBadOutput(t *testing.T) {
	tests := map[string]string{
		"no json":             "I think it is valid.",
		"unknown label":       `{"label":"maybe","confidence":0.5,"chosen_index":0}`,
		"valid without index": `{"label":"valid","confidence":0.9,"chosen_index":-1}`,
		"index out of range":  `{"label":"valid","confidence":0.9,"chosen_index":7}`,
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			l := chatServer(t, content)
			if _, err := l.Judge(context.Background(), model.Citation{Title: "B"}, ranked); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestJudgeClampsConfidence(t *testing.T) {
	l := chatServer(t, `{"label":"valid","confidence":7,"chosen_index":0}`)
	got, err := l.Judge(context.Background(), model.Citation{Title: "A"}, ranked)
	if err != nil || got.Confidence != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestJudgeNeedsAnExplicitIndexForANonHallucinatedLabel(t *testing.T) {
	l := chatServer(t, `{"label":"valid","confidence":0.9}`)
	if _, err := l.Judge(context.Background(), model.Citation{Title: "A"}, ranked); err == nil {
		t.Fatal("a missing chosen_index must not silently mean candidate 0")
	}
	h := chatServer(t, `{"label":"hallucinated","confidence":0.9}`)
	v, err := h.Judge(context.Background(), model.Citation{Title: "A"}, ranked)
	if err != nil || v.MatchedID != "" {
		t.Fatalf("got %+v, %v", v, err)
	}
}

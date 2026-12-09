// Package judge asks an OpenAI-compatible chat model to pick among candidates.
package judge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/jayyyyqwq/refwarden/internal/model"
)

// LLM talks to any server exposing POST {BaseURL}/chat/completions.
type LLM struct {
	HTTP    *http.Client
	BaseURL string
	Model   string
	APIKey  string
}

const maxResponseBytes = 1 << 20

const systemPrompt = `You compare one bibliographic citation against a numbered list of candidate records.
Reply with a single JSON object and nothing else:
{"label": "valid" | "partially_valid" | "hallucinated", "confidence": <0.0-1.0>, "chosen_index": <index or -1>}
Rules:
- Compare title and authors first, then year and venue.
- "valid": one candidate is clearly the cited work.
- "partially_valid": a candidate is plausibly the work but some field disagrees.
- "hallucinated": no candidate is the cited work. Use chosen_index -1.
- Never invent or edit candidate data.`

type promptCandidate struct {
	Index   int      `json:"index"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
	Year    int      `json:"year,omitempty"`
	Venue   string   `json:"venue,omitempty"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Temperature float64       `json:"temperature"`
	Messages    []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

type modelAnswer struct {
	Label       model.Label `json:"label"`
	Confidence  float64     `json:"confidence"`
	ChosenIndex *int        `json:"chosen_index"`
}

func (l *LLM) Judge(ctx context.Context, c model.Citation, ranked []model.Ranked) (model.Verdict, error) {
	cands := make([]promptCandidate, len(ranked))
	for i, r := range ranked {
		cands[i] = promptCandidate{Index: i, Title: r.Title, Authors: r.Authors, Year: r.Year, Venue: r.Venue}
	}
	candJSON, err := json.MarshalIndent(cands, "", "  ")
	if err != nil {
		return model.Verdict{}, err
	}
	user := fmt.Sprintf("Citation:\ntitle: %q\nauthors: %q\nyear: %d\nvenue: %q\n\nCandidates:\n%s",
		c.Title, c.Author, c.Year, c.Venue, candJSON)

	content, err := l.complete(ctx, user)
	if err != nil {
		return model.Verdict{}, err
	}
	ans, err := parseAnswer(content)
	if err != nil {
		return model.Verdict{}, err
	}

	v := model.Verdict{Label: ans.Label, Confidence: clamp01(ans.Confidence)}
	if idx := ans.ChosenIndex; idx != nil && *idx >= 0 && *idx < len(ranked) {
		v.MatchedSource = ranked[*idx].Source
		v.MatchedID = ranked[*idx].ID
	} else if ans.Label != model.Hallucinated {
		return model.Verdict{}, fmt.Errorf("label %q needs a chosen_index in range", ans.Label)
	}
	v.Reason = "llm verdict"
	return v, nil
}

func (l *LLM) complete(ctx context.Context, user string) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model: l.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: user},
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(l.BaseURL, "/")+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("invalid judge request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+l.APIKey)

	resp, err := l.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("judge network request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return "", fmt.Errorf("llm http %d", resp.StatusCode)
	}
	var body chatResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&body); err != nil {
		return "", fmt.Errorf("decode llm response: %w", err)
	}
	if len(body.Choices) == 0 {
		return "", errors.New("llm returned no choices")
	}
	return body.Choices[0].Message.Content, nil
}

// parseAnswer pulls the first {...} block out of text, since chat models often
// wrap JSON in prose or code fences, and validates the label.
func parseAnswer(text string) (modelAnswer, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return modelAnswer{}, errors.New("no JSON object in llm output")
	}
	var ans modelAnswer
	if err := json.Unmarshal([]byte(text[start:end+1]), &ans); err != nil {
		return modelAnswer{}, fmt.Errorf("parse llm output: %w", err)
	}
	switch ans.Label {
	case model.Valid, model.PartiallyValid, model.Hallucinated:
		return ans, nil
	}
	return modelAnswer{}, fmt.Errorf("unknown label %q", ans.Label)
}

func clamp01(f float64) float64 { return min(1, max(0, f)) }

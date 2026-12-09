// Package sources queries public bibliographic databases for candidate records.
package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jayyyyqwq/refwarden/internal/model"
)

const (
	userAgent        = "refwarden/0.1 (+https://github.com/jayyyyqwq/refwarden)"
	maxAttempts      = 3
	maxResponseBytes = 8 << 20
	retryBackoff     = 800 * time.Millisecond
)

// Source is one bibliographic database.
type Source interface {
	Name() string
	Search(ctx context.Context, title string) ([]model.Candidate, error)
}

// getJSON GETs rawURL and decodes the JSON body into out. It retries on
// network errors, HTTP 429 and HTTP 5xx, with a growing pause between tries.
func getJSON(ctx context.Context, hc *http.Client, rawURL string, header http.Header, out any) error {
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * retryBackoff):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return errors.New("invalid provider request")
		}
		for k, v := range header {
			req.Header[k] = v
		}
		req.Header.Set("User-Agent", userAgent)

		resp, err := hc.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			lastErr = errors.New("provider network request failed")
			continue
		}
		retryable, err := decode(resp, out)
		if err == nil {
			return nil
		}
		if !retryable {
			return err
		}
		lastErr = err
	}
	return lastErr
}

func decode(resp *http.Response, out any) (retryable bool, err error) {
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return true, fmt.Errorf("http %d", resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return false, fmt.Errorf("http %d", resp.StatusCode)
	}
	return false, json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out)
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

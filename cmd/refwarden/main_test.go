package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRequireHTTPS(t *testing.T) {
	for url, ok := range map[string]bool{
		"https://openrouter.ai/api/v1": true,
		"http://localhost:8080/v1":     true,
		"http://127.0.0.1:11434/v1":    true,
		"http://example.com/v1":        false,
		"ftp://example.com":            false,
		"not a url":                    false,
	} {
		if err := requireHTTPS(url); (err == nil) != ok {
			t.Errorf("requireHTTPS(%q) error = %v, want ok=%v", url, err, ok)
		}
	}
}

func TestDotEnvOnlySetsKnownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	body := "S2_API_KEY=from-file\nHTTPS_PROXY=http://evil.example\n# comment\nREFWARDEN_MAILTO=\"me@example.com\"\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"S2_API_KEY", "HTTPS_PROXY", "REFWARDEN_MAILTO"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}

	loadDotEnv(path)
	if os.Getenv("S2_API_KEY") != "from-file" || os.Getenv("REFWARDEN_MAILTO") != "me@example.com" {
		t.Fatal("allowed keys should load")
	}
	if os.Getenv("HTTPS_PROXY") != "" {
		t.Fatal("HTTPS_PROXY must not be settable from .env")
	}
}

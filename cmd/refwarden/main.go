// Command refwarden checks a list of citations against Crossref, OpenAlex and
// Semantic Scholar and flags the ones that look fabricated.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jayyyyqwq/refwarden/internal/judge"
	"github.com/jayyyyqwq/refwarden/internal/model"
	"github.com/jayyyyqwq/refwarden/internal/pipeline"
	"github.com/jayyyyqwq/refwarden/internal/sources"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "refwarden:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "demo" {
		return demo(os.Stdout)
	}
	loadDotEnv(".env")
	if len(os.Args) > 1 && os.Args[1] == "eval" {
		return runEval(os.Args[2:])
	}

	var (
		outPath  = flag.String("out", "", "output JSONL path (default: <input>.verdicts.jsonl)")
		workers  = flag.Int("workers", 4, "citations checked in parallel")
		timeout  = flag.Duration("timeout", 20*time.Second, "per-request timeout")
		mailto   = flag.String("mailto", os.Getenv("REFWARDEN_MAILTO"), "contact email for Crossref/OpenAlex polite pools")
		useLLM   = flag.Bool("llm", false, "let an LLM judge near-miss candidates (needs OPENROUTER_API_KEY)")
		llmBase  = flag.String("llm-base", "https://openrouter.ai/api/v1", "OpenAI-compatible base URL")
		llmModel = flag.String("llm-model", "mistralai/mistral-7b-instruct:free", "model id sent to the LLM endpoint")
	)
	flag.Lookup("mailto").DefValue = ""
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: refwarden [flags] citations.jsonl")
		fmt.Fprintln(os.Stderr, "       refwarden eval [flags] benchmark.csv")
		fmt.Fprintln(os.Stderr, "       refwarden demo")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		return errors.New("expected exactly one input file")
	}
	inPath := flag.Arg(0)
	if *workers < 1 {
		return errors.New("-workers must be at least 1")
	}

	citations, err := readCitations(inPath)
	if err != nil {
		return err
	}

	p := newPipeline(*timeout, *mailto)
	if *useLLM {
		if err := requireHTTPS(*llmBase); err != nil {
			return err
		}
		key := os.Getenv("OPENROUTER_API_KEY")
		if key == "" {
			return errors.New("-llm needs OPENROUTER_API_KEY in the environment or .env")
		}
		p.Judge = &judge.LLM{HTTP: &http.Client{Timeout: 3 * *timeout}, BaseURL: *llmBase, Model: *llmModel, APIKey: key}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	records := checkAll(ctx, p, citations, *workers)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("interrupted: %w", err)
	}

	if *outPath == "" {
		*outPath = strings.TrimSuffix(inPath, ".jsonl") + ".verdicts.jsonl"
	}
	if err := writeRecords(*outPath, records); err != nil {
		return err
	}
	printSummary(records, *outPath)
	return nil
}

// checkAll runs the pipeline over all citations with a fixed worker pool and
// returns the records in input order.
func checkAll(ctx context.Context, p *pipeline.Pipeline, citations []model.Citation, workers int) []model.Record {
	records := make([]model.Record, len(citations))
	jobs := make(chan int)
	var done atomic.Int64
	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				records[i] = model.Record{Citation: citations[i], Verdict: p.Check(ctx, citations[i])}
				fmt.Fprintf(os.Stderr, "\rchecked %d/%d", done.Add(1), len(citations))
			}
		}()
	}
feed:
	for i := range citations {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	fmt.Fprintln(os.Stderr)
	return records
}

func readCitations(path string) ([]model.Citation, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []model.Citation
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		var c model.Citation
		if err := json.Unmarshal([]byte(text), &c); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, line, err)
		}
		if strings.TrimSpace(c.Title) == "" {
			return nil, fmt.Errorf("%s line %d: title is required", path, line)
		}
		out = append(out, c)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s contains no citations", path)
	}
	return out, nil
}

func writeRecords(path string, records []model.Record) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, r := range records {
		if err := enc.Encode(r); err != nil {
			f.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func printSummary(records []model.Record, outPath string) {
	counts := map[model.Label]int{}
	for _, r := range records {
		counts[r.Label]++
	}
	fmt.Printf("%d citations\n", len(records))
	for _, l := range []model.Label{model.Valid, model.PartiallyValid, model.Hallucinated, model.Unverified} {
		fmt.Printf("  %-16s %d\n", l, counts[l])
	}
	fmt.Println("wrote", outPath)
}

// requireHTTPS refuses to send an API key over plain http, except to this machine.
func requireHTTPS(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("invalid base URL")
	}
	if u.Scheme == "https" {
		return nil
	}
	if host := u.Hostname(); u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1") {
		return nil
	}
	return errors.New("base URL must use https (plain http is only allowed for localhost)")
}

// dotEnvKeys are the only variables a .env file may set. A planted .env in a
// working directory must not be able to set HTTPS_PROXY or SSL_CERT_FILE.
var dotEnvKeys = map[string]bool{
	"OPENROUTER_API_KEY": true,
	"S2_API_KEY":         true,
	"OPENALEX_API_KEY":   true,
	"REFWARDEN_MAILTO":   true,
}

// loadDotEnv sets the allowed variables from a simple KEY=VALUE file without
// overriding anything already present in the environment. A missing file is fine.
func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		key, val, ok := strings.Cut(line, "=")
		if line == "" || strings.HasPrefix(line, "#") || !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if _, set := os.LookupEnv(key); !set && dotEnvKeys[key] {
			os.Setenv(key, val)
		}
	}
}

// newPipeline wires the three bibliographic sources. The S2_API_KEY variable is
// optional and lifts Semantic Scholar's anonymous rate limit.
func newPipeline(timeout time.Duration, mailto string) *pipeline.Pipeline {
	hc := &http.Client{Timeout: timeout}
	return &pipeline.Pipeline{Sources: []sources.Source{
		sources.NewCrossref(hc, mailto),
		withOpenAlexKey(sources.NewOpenAlex(hc, mailto)),
		sources.NewScholar(hc, os.Getenv("S2_API_KEY")),
	}}
}

// withOpenAlexKey applies OPENALEX_API_KEY when it is set.
func withOpenAlexKey(o *sources.OpenAlex) *sources.OpenAlex {
	o.APIKey = os.Getenv("OPENALEX_API_KEY")
	return o
}

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"time"

	"github.com/jayyyyqwq/refwarden/internal/benchmark"
	"github.com/jayyyyqwq/refwarden/internal/model"
)

// runEval scores the pipeline against a labelled citation CSV.
func runEval(args []string) error {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	var (
		workers = fs.Int("workers", 4, "citations checked in parallel")
		limit   = fs.Int("limit", 0, "score only the first N cases (0 = all)")
		relaxed = fs.Bool("relaxed", false, "treat valid and partially_valid as interchangeable")
		details = fs.Bool("details", false, "list every wrongly labelled case with its reason")
		timeout = fs.Duration("timeout", 20*time.Second, "per-request timeout")
		mailto  = fs.String("mailto", os.Getenv("REFWARDEN_MAILTO"), "contact email for Crossref/OpenAlex polite pools")
	)
	fs.Lookup("mailto").DefValue = ""
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: refwarden eval [flags] benchmark.csv")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("expected exactly one benchmark file")
	}
	if *workers < 1 || *limit < 0 {
		return errors.New("-workers must be at least 1 and -limit cannot be negative")
	}

	cases, err := benchmark.Load(fs.Arg(0))
	if err != nil {
		return err
	}
	if *limit > 0 && *limit < len(cases) {
		cases = cases[:*limit]
	}
	citations := make([]model.Citation, len(cases))
	for i, c := range cases {
		citations[i] = c.Citation
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	records := checkAll(ctx, newPipeline(*timeout, *mailto), citations, *workers)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("interrupted: %w", err)
	}

	got := make([]model.Label, len(records))
	failures := map[string]int{}
	partial := 0
	for i, r := range records {
		got[i] = r.Label
		if len(r.SourceErrors) > 0 {
			partial++
			for source := range r.SourceErrors {
				failures[source]++
			}
		}
	}
	report, err := benchmark.Score(cases, got, *relaxed)
	if err != nil {
		return err
	}
	fmt.Println(report)
	if *details {
		printMistakes(cases, records, *relaxed)
	}
	if partial > 0 {
		fmt.Printf("%d of %d cases had at least one provider failure.\n", partial, len(records))
		var names []string
		for name := range failures {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Printf("  %s: %d failed lookups\n", name, failures[name])
		}
	}
	return nil
}

// printMistakes lists the cases whose verdict differs from the expected label.
func printMistakes(cases []benchmark.Case, records []model.Record, relaxed bool) {
	fmt.Println("wrong verdicts (expected -> got):")
	for i, c := range cases {
		got := records[i].Label
		if got == c.Want || (relaxed && (got == model.Valid || got == model.PartiallyValid) && (c.Want == model.Valid || c.Want == model.PartiallyValid)) {
			continue
		}
		title := c.Citation.Title
		if len(title) > 60 {
			title = title[:57] + "..."
		}
		fmt.Printf("  %-15s -> %-15s %.2f  %q (%d)  %s\n", c.Want, got, records[i].Confidence, title, c.Citation.Year, records[i].Reason)
	}
}

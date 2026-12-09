# RefWarden

A citation metadata verifier backed by Crossref, OpenAlex, and Semantic Scholar.

The offline CLI runs the same verdict pipeline on three fixture cases. It verifies a matching citation, flags a missing record, and returns an unverified verdict when both fixture providers fail.

## Quickstart

See a matching citation, a missing record, and a provider outage using local fixtures. Pass a JSONL file to exercise the live provider path.

```sh
go run ./cmd/refwarden demo
```

Run `bash run.sh` for checks followed by the demo.

[Metadata matching and outage handling](internal/pipeline/pipeline.go) · [Provider fixture verdict tests](internal/pipeline/pipeline_test.go)

## Demo output

![Citation verdicts for a matching record, missing record, and simulated outage](docs/images/demo.png)

## The problem

Language models write references that look perfect: believable authors, a
real-sounding title, a venue that exists. Some of those papers do not.
Checking by hand means pasting each title into a search box.

`refwarden` does that for the whole list at once and says why it decided what
it decided.

## How it works

```mermaid
flowchart LR
    A[citations.jsonl] --> B[Parse and validate]
    B --> C[Worker pool]
    C --> D[Crossref]
    C --> E[OpenAlex]
    C --> F[Semantic Scholar]
    D --> G[Pool of candidate records]
    E --> G
    F --> G
    G --> H{Strict score >= 0.92?}
    H -- yes --> V[valid]
    H -- no --> I{Any loose score >= 0.70?}
    I -- no --> N{At least two providers answered?}
    N -- yes --> X[hallucinated]
    N -- no --> Z[unverified]
    Z --> O
    I -- yes --> J{LLM judge enabled?}
    J -- yes --> K[Model picks a candidate]
    J -- no --> L[Best score decides]
    K --> O[verdicts.jsonl]
    L --> O
    V --> O
    X --> O
```

Each source is asked once per citation, in parallel. "No match" only counts as
evidence when at least two sources actually answered; otherwise the verdict is
`unverified`, never `hallucinated`.

## Run it

Pick one.

**Scripts** (Go 1.24+, Git Bash on Windows)

```bash
bash run.sh
```

**Docker**

```bash
docker compose run --rm refwarden      # reads ./data/citations.jsonl
```

**Plain Go**

```bash
go run ./cmd/refwarden testdata/sample.jsonl
```

## Input and output

One citation per line. Only `title` is required.

```json
{"author": "Kaiming He; Xiangyu Zhang", "title": "Deep Residual Learning for Image Recognition", "year": 2019, "venue": "ICML"}
```

The same line comes back with a verdict attached:

```json
{"author": "Kaiming He; Xiangyu Zhang", "title": "Deep Residual Learning for Image Recognition", "year": 2019, "venue": "ICML", "label": "partially_valid", "confidence": 0.83, "matched_source": "openalex", "reason": "closest record: authors differ", "source_errors": {"semanticscholar": "http 429"}}
```

| Label | Meaning |
|---|---|
| `valid` | A record matches title, authors and year closely |
| `partially_valid` | A close record exists but a field disagrees. `reason` says which |
| `hallucinated` | No record in any source resembles it |
| `unverified` | Fewer than two sources answered, so "no match" proves nothing |

Authors: separate with `;` or ` and `. A plain comma list also works. Use
`Last, First` only together with `;`. `et al.` is ignored.

## Options

Flags go before the file name.

| Flag | Default | Purpose |
|---|---|---|
| `-out` | `<input>.verdicts.jsonl` | Output path |
| `-workers` | `4` | Citations checked in parallel |
| `-timeout` | `20s` | Per-request timeout |
| `-mailto` | `$REFWARDEN_MAILTO` | Email for Crossref and OpenAlex faster pools |
| `-llm` | off | Let an LLM judge near-miss candidates |
| `-llm-base` | `https://openrouter.ai/api/v1` | Any OpenAI-compatible endpoint |
| `-llm-model` | `mistralai/mistral-7b-instruct:free` | Model id |

Environment (see `.env.example`): `OPENROUTER_API_KEY` for `-llm`,
`S2_API_KEY` to lift Semantic Scholar's rate limit, `OPENALEX_API_KEY` for
OpenAlex's daily credit budget, `REFWARDEN_MAILTO`.

## Scoring

| Pass | Title | Authors | Year | Threshold |
|---|---|---|---|---|
| Strict | 60% | 30% | 10%, exact | 0.92 for `valid` |
| Loose | 50% | 30% | 20%, within one | 0.70 to reach the judge, top 5 kept |

Title similarity is a word-set Indel ratio, so word order does not matter.
Authors are compared by surname. Without `-llm`, a loose score of 0.85 or more
becomes `valid`, anything lower `partially_valid`.

## Layout

```
cmd/refwarden/      CLI, input parsing, worker pool
internal/sources/   Crossref, OpenAlex, Semantic Scholar clients, retries
internal/match/     normalising, surnames, fuzzy ratios, scores
internal/pipeline/  the decision flow above
internal/judge/     optional LLM verdict
internal/model/     shared types
setup.sh, run.sh    setup and demo entry points
```

## Known limits

- Provider failures affect both coverage and verdict quality. The benchmark below records the failures observed on a keyless run.
- Only the title is searched.
- A citation with no author cannot reach `valid` on its own (the strict score
  tops out at 0.7); it ends as `partially_valid`, or is decided by `-llm`.
- A shortened title scores lower than a full one on purpose: a short fragment
  that happens to sit inside a longer invented title is not a match.
- With exactly two of three sources answering, "no match" is `hallucinated` at
  reduced confidence. Check `source_errors` before trusting it.

## Benchmark

`testdata/benchmark.csv` holds 127 labelled citations (67 valid, 30 partially
valid, 30 hallucinated) from the Citation-Hallucination-Detection project.
`refwarden eval` runs the pipeline over them and prints per-class precision,
recall and F1 plus a confusion matrix:

```bash
go run ./cmd/refwarden eval -workers 1 -timeout 10s testdata/benchmark.csv
go run ./cmd/refwarden eval -workers 1 -relaxed -details testdata/benchmark.csv   # valid ~ partially_valid, list mistakes
```

On 8 December 2026 the CLI checked all 127 rows sequentially with a 10-second request timeout, strict scoring, and no provider keys or LLM. It classified 60 correctly (47.2% accuracy, macro F1 0.53). Unverified cases count as incorrect.

| Expected label | Cases | Precision | Recall | Predicted valid | Predicted partially valid | Predicted hallucinated | Unverified |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Valid | 67 | 0.77 | 0.25 | 17 | 22 | 11 | 17 |
| Partially valid | 30 | 0.44 | 0.57 | 5 | 17 | 6 | 2 |
| Hallucinated | 30 | 0.60 | 0.87 | 0 | 0 | 26 | 4 |

All three providers answered for 15 citations. Semantic Scholar failed on 112 lookups, OpenAlex on 30, and Crossref on one. Some failures overlapped. The verifier flagged 11 valid citations as hallucinated, so a flag warrants manual review. Accuracy with all providers available throughout the benchmark remains unmeasured.

## Tests

```bash
go test -cover ./...
```

Tests use `httptest` servers and fake sources, so they run offline.

## Credit

Reimplements the pipeline idea of
[Citation-Hallucination-Detection](https://github.com/Vikranth3140/Citation-Hallucination-Detection)
by Vikranth Udandarao and Nipun Misra (MIT). See [NOTICE.md](NOTICE.md).

Released under the [MIT licence](LICENSE).

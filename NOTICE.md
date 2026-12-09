# Attribution

refwarden is a Go reimplementation of the three-stage approach (exact lookup,
fuzzy retrieval, optional LLM verification) from
[Citation-Hallucination-Detection](https://github.com/Vikranth3140/Citation-Hallucination-Detection)
by Vikranth Udandarao and Nipun Misra, released under the MIT licence. That
project accompanies an AAAI 2026 abstract.

The original is Python. This version is a rewrite in a different language with
a different structure, but the pipeline idea and the scoring weights and
thresholds come from it, so the original copyright notice is kept in `LICENSE`.

## Bundled data and ported logic

- `testdata/benchmark.csv` is `Dataset/dataset.csv` from
  Citation-Hallucination-Detection, copied unchanged (MIT licence, copyright
  (c) 2025 Vikranth Udandarao).
- `internal/benchmark` ports the metric logic of that project's
  `evaluate_verdicts.py` to Go (per-class precision, recall and F1, the
  confusion matrix and the relaxed mode). It matches cases by position instead
  of fuzzy title lookup.

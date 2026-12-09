# Changelog

## 0.1.0

- First release: Go rewrite of the three-stage citation check (exact lookup,
  fuzzy retrieval, optional LLM judge).
- Parallel queries to Crossref, OpenAlex and Semantic Scholar with retries.
- `unverified` verdict when every source fails.
- `reason` and `source_errors` on every output line.

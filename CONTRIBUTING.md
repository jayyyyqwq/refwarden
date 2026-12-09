# Contributing

1. `./setup.sh`
2. Make the change and add a test next to it.
3. `./run.sh` runs vet, tests and the tool on the sample file.
4. Open a pull request. Commit messages use `feat:`, `fix:`, `docs:`, `test:`,
   `refactor:` or `chore:`.

Adding a source: implement the `Source` interface in `internal/sources`
(`Name` and `Search`), add a test with an `httptest` server, and register it in
`cmd/refwarden/main.go`.

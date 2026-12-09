#!/usr/bin/env bash
# One command to vet, test and run refwarden.
#
#   ./run.sh                         # local fixtures
#   ./run.sh my.jsonl -llm           # your file, extra flags after it
#   SKIP_CHECKS=1 ./run.sh my.jsonl  # skip vet and tests
set -euo pipefail
cd "$(dirname "$0")"

if [ "${SKIP_CHECKS:-0}" != "1" ]; then
  echo "== vet"
  go vet ./...
  echo "== test"
  go test ./...
fi

echo "== run"
if [ $# -eq 0 ]; then
  exec go run ./cmd/refwarden demo
fi
input="$1"
shift
exec go run ./cmd/refwarden "$@" "$input"

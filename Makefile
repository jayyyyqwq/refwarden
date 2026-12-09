.PHONY: build test vet fmt run docker

build:
	go build -o bin/refwarden ./cmd/refwarden

test:
	go test -cover ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

run:
	go run ./cmd/refwarden testdata/sample.jsonl

docker:
	docker build -t refwarden .

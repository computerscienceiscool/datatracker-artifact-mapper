.PHONY: test build

test:
	go test ./...

build:
	go build -o bin/dtmap ./cmd/dtmap

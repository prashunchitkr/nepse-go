all: build-examples

build-examples:
	go build -o build/cli ./examples/cli

run-cli:
	go run ./examples/cli

test:
	go test -race ./...

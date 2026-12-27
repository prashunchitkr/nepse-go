all: build-examples

build-examples:
	go build -o build/cli ./examples/cli
	go build -o build/webapi ./examples/webapi

run-cli:
	go run ./examples/cli

run-webapi:
	go run ./examples/webapi

test:
	go test -race ./...

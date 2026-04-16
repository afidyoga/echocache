.PHONY: build test lint clean benchmark

BINARY_NAME=$(shell basename $(CURDIR))
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_FLAGS=-ldflags "-X main.Version=$(VERSION) -s -w"

build:
	CGO_ENABLED=0 go build $(BUILD_FLAGS) -o bin/$(BINARY_NAME) ./...

test:
	go test ./... -v -race -coverprofile=coverage.out -covermode=atomic
	go tool cover -html=coverage.out -o coverage.html

benchmark:
	go test ./... -bench=. -benchmem -run=^$$

lint:
	golangci-lint run ./...

clean:
	rm -rf bin/ coverage.out coverage.html

tidy:
	go mod tidy

.DEFAULT_GOAL := build

.PHONY: build run test test-cover lint fmt vet tidy clean check

BINARY_NAME=telega_max
CMD_PATH=./cmd/telega_max
export PATH := $(shell go env GOPATH)/bin:$(PATH)

build:
	go build -o $(BINARY_NAME) $(CMD_PATH)

run: build
	./$(BINARY_NAME)

test:
	go test -v ./...

test-cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

lint:
	golangci-lint run ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -f $(BINARY_NAME) coverage.out coverage.html

check: fmt vet lint test

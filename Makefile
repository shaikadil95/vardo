BINARY_NAME := sentinel
MODULE := github.com/vardotech/sentinel
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
DATE := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS := -ldflags "-s -w -X $(MODULE)/internal/infra/cli.version=$(VERSION) -X $(MODULE)/internal/infra/cli.commit=$(COMMIT) -X $(MODULE)/internal/infra/cli.date=$(DATE)"

GO := go
GOFLAGS := -trimpath

.PHONY: all build test lint fmt vet clean install

all: lint test build

build:
	$(GO) build $(GOFLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME) ./cmd/sentinel

install:
	$(GO) install $(GOFLAGS) $(LDFLAGS) ./cmd/sentinel

test:
	$(GO) test -race -count=1 ./...

bench:
	$(GO) test -bench=. -benchmem ./...

lint:
	golangci-lint run ./...

fmt:
	$(GO) fmt ./...
	goimports -w .

vet:
	$(GO) vet ./...

clean:
	rm -rf bin/
	$(GO) clean -cache

tidy:
	$(GO) mod tidy

# Run sentinel locally
run:
	$(GO) run $(LDFLAGS) ./cmd/sentinel $(ARGS)

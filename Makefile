GOCACHE ?= /tmp/go-build
GOLANGCI_LINT ?= golangci-lint

export GOLANGCI_LINT_CACHE ?= /tmp/golangci-lint
export GOTOOLCHAIN ?= go1.27.1

GO_FILES := $(shell find . -type f -name '*.go')

.PHONY: run fmt fmt-check lint vet test build ci

run: ## Download the homework table and start the application
	GOCACHE=$(GOCACHE) go run ./cmd

fmt: ## Format Go files
	gofmt -w $(GO_FILES)

fmt-check: ## Check Go formatting
	test -z "$$(gofmt -l $(GO_FILES))"

lint: ## Run golangci-lint
	GOCACHE=$(GOCACHE) $(GOLANGCI_LINT) run ./...

vet: ## Run go vet
	GOCACHE=$(GOCACHE) go vet ./...

test: ## Run Go tests
	GOCACHE=$(GOCACHE) go test ./...

build: ## Build all packages
	GOCACHE=$(GOCACHE) go build ./...

ci: fmt-check lint vet test build ## Run all CI checks locally

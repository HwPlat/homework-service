GOCACHE ?= /tmp/go-build
GOLANGCI_LINT ?= golangci-lint
GOLANGCI_LINT_CACHE ?= /tmp/golangci-lint
GOTOOLCHAIN ?= go1.27.1
ENV_FILE ?= .env

-include $(ENV_FILE)

export GOLANGCI_LINT_CACHE GOTOOLCHAIN YANDEX_DISK_TOKEN

GO_FILES := $(shell find . -type f -name '*.go')

.PHONY: up fmt fmt-check lint vet test build ci

up: ## Download the homework table and start the application
	@test -n "$(YANDEX_DISK_TOKEN)" || (echo "YANDEX_DISK_TOKEN is required: export it or add it to $(ENV_FILE)"; exit 1)
	GOCACHE=$(GOCACHE) go run .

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

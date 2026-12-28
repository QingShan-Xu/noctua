.DEFAULT_GOAL := help
.PHONY: help build fmt test tidy vet

help: ## Show this help
	@awk -F ':.*## ' '/^[a-z]+:.*## / { printf "  %-6s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: ## Build ./zlib
	go build ./cmd/zlib

fmt: ## Format Go code
	go fmt ./...

test: ## Run the tests
	go test ./...

tidy: ## Tidy go.mod and go.sum
	go mod tidy

vet: ## Run go vet
	go vet ./...

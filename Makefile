.DEFAULT_GOAL := help
.PHONY: help fmt server test tidy vet

help: ## Show this help
	@awk -F ':.*## ' '/^[a-z]+:.*## / { printf "  %-6s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

fmt: ## Format Go code
	gofmt -w .

server: ## Build bin/noctua-server
	CGO_ENABLED=0 go build -o bin/noctua-server ./apps/server

test: ## Run Go and plugin tests
	go test ./...
	node --test plugins/noctua/examples.test.mjs

tidy: ## Tidy go.mod and go.sum
	go mod tidy

vet: ## Run go vet
	go vet ./...

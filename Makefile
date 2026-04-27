.PHONY: dev build test lint fmt vet tidy clean build-all install-tools help

BINARY      := gemini-grounding-mcp
PKG         := ./cmd/$(BINARY)
DIST        := dist
TMP         := tmp
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT      := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_TIME  := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
MODULE      := github.com/acoderacom/gemini-grounding-mcp-go
LDFLAGS     := -s -w \
	-X $(MODULE)/internal/version.Version=$(VERSION) \
	-X $(MODULE)/internal/version.GitCommit=$(COMMIT) \
	-X $(MODULE)/internal/version.BuildTime=$(BUILD_TIME)

dev: ## Run with live reload via air
	air

build: ## Build host binary into dist/
	@mkdir -p $(DIST)
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(DIST)/$(BINARY) $(PKG)

test: ## Run tests with race detector and coverage
	go test -race -coverprofile=coverage.out ./...

lint: ## Run golangci-lint
	golangci-lint run

vet: ## Run go vet
	go vet ./...

fmt: ## Format code (gofmt + goimports via go tool)
	gofmt -w .
	go tool goimports -w .

tidy: ## Tidy module
	go mod tidy

clean: ## Remove build artifacts
	rm -rf $(DIST) $(TMP) coverage.out

# Cross-compile matrix
PLATFORMS := linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64
build-all: ## Build for linux/darwin/windows × amd64/arm64
	@mkdir -p $(DIST)
	@for p in $(PLATFORMS); do \
		os=$${p%-*}; arch=$${p#*-}; \
		ext=""; [ "$$os" = "windows" ] && ext=".exe"; \
		echo ">> $$os/$$arch"; \
		GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 \
			go build -trimpath -ldflags '$(LDFLAGS)' \
			-o $(DIST)/$(BINARY)-$$os-$$arch$$ext $(PKG) || exit 1; \
	done

install-tools: ## Install dev tools (air, golangci-lint)
	go install github.com/air-verse/air@latest
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

# Variables
BINARY_NAME=search-service
MAIN_PATH=cmd/server/main.go
SDK_MODULE=github.com/neosenth/vihi-gen-go
# The gen-go MODULE PATH above is correct and must not change, but it is hosted
# in neosenth/pivot-vihi-gen-go (the un-prefixed neosenth/vihi-gen-go repo on
# GitHub is a STALE duplicate that stops at v0.0.189). SDK_GIT_REWRITE injects
# the rewrite per-invocation so `make update-sdk` never needs — or silently
# depends on — a machine-local `git config --global url.*.insteadOf`.
SDK_GIT_REWRITE=GIT_CONFIG_COUNT=1 \
  GIT_CONFIG_KEY_0=url.https://github.com/neosenth/pivot-vihi-gen-go.insteadOf \
  GIT_CONFIG_VALUE_0=https://github.com/neosenth/vihi-gen-go

.PHONY: all build run update-sdk tidy clean help test test-cover \
        dev deps fmt lint docker-build tag tag-patch tag-minor tag-major

# Default target: show help
all: help

build: ## Build the service binary
	@echo "Building $(BINARY_NAME)..."
	@mkdir -p bin
	go build -o bin/$(BINARY_NAME) $(MAIN_PATH)
	@echo "Build complete: bin/$(BINARY_NAME)"

run: ## Run the service locally using go run
	@echo "Starting $(BINARY_NAME)..."
	go run $(MAIN_PATH)

dev: ## Run with hot reload (requires air)
	@if command -v air > /dev/null; then \
		air; \
	else \
		echo "air not found. Install with: go install github.com/air-verse/air@latest"; \
		exit 1; \
	fi

update-sdk: ## Update the VIHI Gen-Go SDK to the latest version
	@echo "Updating SDK $(SDK_MODULE)..."
	$(SDK_GIT_REWRITE) go get -u $(SDK_MODULE)
	go mod tidy
	@echo "SDK updated successfully."

update-and-run: update-sdk run ## Update the SDK and then run the service

tidy: ## Tidy go modules
	go mod tidy

deps: ## Download dependencies
	@echo "Downloading dependencies..."
	go mod download

clean: ## Remove build artifacts
	@echo "Cleaning..."
	go clean
	rm -rf bin/
	rm -f coverage.out coverage.html

test: ## Run tests
	@echo "Running tests..."
	go test -v ./...

test-cover: ## Run tests with coverage
	@echo "Running tests with coverage..."
	go test -v -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

fmt: ## Format code
	@echo "Formatting code..."
	gofmt -s -w .

lint: ## Run linter (requires golangci-lint)
	@if command -v golangci-lint > /dev/null; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not found. Install from https://golangci-lint.run/usage/install/"; \
		exit 1; \
	fi

# ==================== Docker ====================

docker-build: ## Build Docker image
	@echo "Building Docker image..."
	docker build -t $(BINARY_NAME):latest .

# ==================== Help ====================

help: ## Show this help message
	@echo "Usage: make [target]"
	@echo ""
	@echo "Build & Run:"
	@grep -E '^(build|run|dev|update-sdk|update-and-run|tidy|deps|clean|test|test-cover|fmt|lint):.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'
	@echo ""
	@echo "Docker:"
	@grep -E '^docker-[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'
	@echo ""
	@echo "Examples:"
	@echo "  make build                         # Build the binary"
	@echo "  make run                           # Run the service"
	@echo "  make dev                           # Run with hot reload"
	@echo "  make docker-build                  # Build Docker image"

# ==================== Version Control ====================

tag: tag-patch ## Tag and push a new version (defaults to patch)

tag-patch: ## Increment patch version (v1.0.0 -> v1.0.1)
	@LATEST=$$(git describe --tags --abbrev=0 2>/dev/null); \
	if [ -n "$$LATEST" ]; then \
		COMMITS=$$(git rev-list $$LATEST..HEAD --count 2>/dev/null || echo "0"); \
		if [ "$$COMMITS" -eq 0 ]; then \
			echo "No new commits since $$LATEST; skipping tag."; \
			exit 0; \
		fi; \
	fi; \
	LATEST=$${LATEST:-v0.0.0}; \
	MAJOR=$$(echo $$LATEST | sed 's/v//' | cut -d. -f1); \
	MINOR=$$(echo $$LATEST | sed 's/v//' | cut -d. -f2); \
	PATCH=$$(echo $$LATEST | sed 's/v//' | cut -d. -f3); \
	NEW_PATCH=$$((PATCH + 1)); \
	NEW_TAG="v$$MAJOR.$$MINOR.$$NEW_PATCH"; \
	echo "📦 Bumping $$LATEST → $$NEW_TAG"; \
	git tag -a $$NEW_TAG HEAD -m "Release $$NEW_TAG"; \
	git push origin $$NEW_TAG

tag-minor: ## Increment minor version (v1.0.3 -> v1.1.0)
	@LATEST=$$(git describe --tags --abbrev=0 2>/dev/null); \
	if [ -n "$$LATEST" ]; then \
		COMMITS=$$(git rev-list $$LATEST..HEAD --count 2>/dev/null || echo "0"); \
		if [ "$$COMMITS" -eq 0 ]; then \
			echo "No new commits since $$LATEST; skipping tag."; \
			exit 0; \
		fi; \
	fi; \
	LATEST=$${LATEST:-v0.0.0}; \
	MAJOR=$$(echo $$LATEST | sed 's/v//' | cut -d. -f1); \
	MINOR=$$(echo $$LATEST | sed 's/v//' | cut -d. -f2); \
	NEW_MINOR=$$((MINOR + 1)); \
	NEW_TAG="v$$MAJOR.$$NEW_MINOR.0"; \
	echo "📦 Bumping $$LATEST → $$NEW_TAG"; \
	git tag -a $$NEW_TAG HEAD -m "Release $$NEW_TAG"; \
	git push origin $$NEW_TAG

tag-major: ## Increment major version (v1.2.3 -> v2.0.0)
	@LATEST=$$(git describe --tags --abbrev=0 2>/dev/null); \
	if [ -n "$$LATEST" ]; then \
		COMMITS=$$(git rev-list $$LATEST..HEAD --count 2>/dev/null || echo "0"); \
		if [ "$$COMMITS" -eq 0 ]; then \
			echo "No new commits since $$LATEST; skipping tag."; \
			exit 0; \
		fi; \
	fi; \
	LATEST=$${LATEST:-v0.0.0}; \
	MAJOR=$$(echo $$LATEST | sed 's/v//' | cut -d. -f1); \
	NEW_MAJOR=$$((MAJOR + 1)); \
	NEW_TAG="v$$NEW_MAJOR.0.0"; \
	echo "📦 Bumping $$LATEST → $$NEW_TAG"; \
	git tag -a $$NEW_TAG HEAD -m "Release $$NEW_TAG"; \
	git push origin $$NEW_TAG

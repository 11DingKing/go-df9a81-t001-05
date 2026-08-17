VERSION ?= 0.1.0
BINARY  := realloc
PKG     := ./...
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build fmt tidy verify list test vet clean docker docker-run help

all: build

build: ## Build the CLI binary into ./bin/$(BINARY)
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/$(BINARY) ./cmd/$(BINARY)

fmt: ## Format all Go sources
	go fmt $(PKG)

tidy: ## Tidy and verify module dependencies
	go mod tidy

verify: ## Verify module integrity
	go mod verify

list: ## List modules (read-only)
	go list -mod=readonly -m all

test: ## Run the full test suite
	go test -timeout=120s -count=1 $(PKG)

vet: ## Run go vet
	go vet $(PKG)

clean: ## Remove build artifacts
	rm -rf bin

docker: ## Build the container image for the host platform
	docker build -t $(BINARY):$(VERSION) .

docker-run: ## Run the planner inside the container (pass a local input file)
	docker run --rm -i $(BINARY):$(VERSION) plan \
		--target-year 2027 --from 2026-01-01 \
		--bev-ratio 0.35 --hybrid-ratio 0.25 \
		--demand 500000 --input - --output - < sample/bases.tsv

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN{FS":.*## "}{printf "%-12s %s\n", $$1, $$2}'

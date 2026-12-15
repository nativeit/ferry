# Ferry build tasks. Run `make help`.

BINARY   := ferry
PKG      := code.dev.nativeit.net/nativeit/ferry
VERSION  ?= $(shell scripts/version.sh describe)
COMMIT   ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE     ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS  := -s -w \
	-X $(PKG)/internal/version.Version=$(VERSION) \
	-X $(PKG)/internal/version.Commit=$(COMMIT) \
	-X $(PKG)/internal/version.Date=$(DATE)
GOFLAGS  ?= -trimpath
DIST     := dist
# Release targets. Windows/macOS compile but are not functional yet (Linux first).
PLATFORMS ?= linux/amd64 linux/arm64

export CGO_ENABLED := 0

.PHONY: help build install test race vet fmt lint cover dist checksums clean run fixtures version next-version docker-build docker-test docker-shell docker-debug

help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

build: ## Build ./bin/ferry for this machine
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/ferry

install: ## Install ferry into $GOBIN (default ~/go/bin)
	go install $(GOFLAGS) -ldflags "$(LDFLAGS)" ./cmd/ferry

test: ## Run unit tests
	go test ./...

race: ## Run tests with the race detector (needs cgo)
	CGO_ENABLED=1 go test -race ./...

vet: ## go vet
	go vet ./...

fmt: ## Format code
	gofmt -s -w .

lint: vet ## Check formatting and vet
	@out=$$(gofmt -s -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

cover: ## Test coverage summary
	go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -n1

dist: ## Cross-compile release archives into ./dist
	rm -rf ./$(DIST)
	mkdir -p $(DIST)
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		name=$(BINARY)_$(VERSION)_$${os}_$${arch}; \
		echo "building $$name"; \
		GOOS=$$os GOARCH=$$arch go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(DIST)/$$name/$(BINARY)$$ext ./cmd/ferry || exit 1; \
		cp README.md ROADMAP.md $(DIST)/$$name/; \
		tar -C $(DIST) -czf $(DIST)/$$name.tar.gz $$name || exit 1; \
		rm -r "$(DIST)/$$name"; \
	done
	@$(MAKE) --no-print-directory checksums

checksums:
	cd $(DIST) && sha256sum *.tar.gz > SHA256SUMS && cat SHA256SUMS

run: build ## Build and run (ARGS="status")
	./bin/$(BINARY) $(ARGS)

fixtures: ## Create fake browser profiles in ./tmp/fakehome for safe testing
	go run ./tools/fakeprofiles -home $(CURDIR)/tmp/fakehome
	@echo "Try: HOME=$(CURDIR)/tmp/fakehome XDG_CONFIG_HOME=$(CURDIR)/tmp/fakehome/.config ./bin/ferry browsers"

version: ## Print the build version
	@echo $(VERSION)

next-version: ## Print the next stable and rc versions
	@echo "bump: $$(scripts/version.sh bump)  stable: $$(scripts/version.sh next)  rc: $$(scripts/version.sh next-rc)"

clean: ## Remove build output
	rm -rf ./bin ./$(DIST) ./coverage.out

# --- Docker -----------------------------------------------------------------

docker-build: ## Build release archives inside Docker into ./dist
	docker compose run --rm build

docker-test: ## Run vet and tests inside Docker
	docker compose run --rm test

docker-shell: ## Shell in the dev container (Go, delve, sqlite3)
	docker compose run --rm dev bash

docker-debug: ## Run ferry under delve on :2345 against fake profiles (ARGS="status")
	FERRY_ARGS="$(ARGS)" docker compose up debug

# vibe — build, test and tidy the CLI.
#
# The binary resolves its bundle (defaults/, profiles/, config.yaml,
# settings.yaml) relative to its own location, so it is built into the repo
# root and must stay there. Put it on $PATH with a symlink, never a copy.

GO     ?= go
GOFMT  ?= gofmt
BINARY ?= vibe
PKG    := ./src/vibe

SOURCES := $(shell find . -name '*.go' -not -path './.git/*')
# What the formatting check covers: the Go files CI would see. tmp/ is git-ignored scratch.
FMT_SOURCES := $(shell find . -name '*.go' -not -path './.git/*' -not -path './tmp/*')
# Files pulled in by go:embed; editing them must trigger a rebuild too.
EMBEDDED := $(shell find internal/companion/ui -type f)

.DEFAULT_GOAL := build

.PHONY: build
build: $(BINARY) ## build the vibe binary

# The build date goes into vibe --version; Go doesn't record it itself.
$(BINARY): $(SOURCES) $(EMBEDDED) go.mod go.sum VERSION
	$(GO) build -ldflags "-X vibe.BuildDate=$$(date -u +%Y-%m-%dT%H:%M:%SZ)" -o $@ $(PKG)

.PHONY: test
test: ## run tests
	$(GO) test ./...

# What the page's tests need, which they fail without: jsdom (from the lockfile) and the Firefox that the Playwright
# pinned in package.json runs. Quick when both are there. Node (22.22 or later) is not installed by this.
.PHONY: test-deps
test-deps: ## install what the page's tests need: jsdom, and the Firefox for the pinned Playwright
	cd internal/companion/uitest && npm ci && npx playwright install firefox

.PHONY: vet
vet: ## run go vet
	$(GO) vet ./...

# Changes nothing: it lists the files gofmt would change, and fails if there are any.
.PHONY: fmt-check
fmt-check: ## check formatting (gofmt), changing nothing: fails if a file would change
	@unformatted=$$($(GOFMT) -l $(FMT_SOURCES)) || exit 1; \
	if [ -n "$$unformatted" ]; then \
	  echo "gofmt would change these files (gofmt -w <file> formats one):" >&2; \
	  echo "$$unformatted" >&2; \
	  exit 1; \
	fi

.PHONY: check
check: fmt-check vet test ## run the formatting check, vet and tests

# A release zip for GOOS/GOARCH (default: this machine) in dist/ — see
# make.sh, which does the packaging for both.
.PHONY: dist
dist: ## build a release zip file in dist/
	./make.sh dist

# The same for one platform, by name. Each is for the common machine of its kind (macOS: Apple silicon); GOARCH chooses another
# (make dist-macos GOARCH=amd64 for an Intel Mac).
.PHONY: dist-linux dist-windows dist-macos
dist-linux: ## build a release zip for Linux in dist/ (amd64, or GOARCH)
	./make.sh dist-linux
dist-windows: ## build a release zip for Windows in dist/ (amd64, or GOARCH)
	./make.sh dist-windows
dist-macos: ## build a release zip for macOS in dist/ (arm64: Apple silicon, or GOARCH)
	./make.sh dist-macos

.PHONY: clean
clean: ## remove vibe binary and dist/ folder
	rm -f $(BINARY)
	rm -rf dist

.PHONY: help
help: ## this help
	@grep -hE '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) \
	  | awk 'BEGIN {FS = ":.*?## "} {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

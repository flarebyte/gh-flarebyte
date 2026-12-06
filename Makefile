.DEFAULT_GOAL := help

.PHONY: help check-tools install-tools-help build-go test-race \
	test-dart-e2e test-python-e2e test-rust-e2e test-swift-e2e \
	test-typescript-e2e test-kotlin-e2e test-integrations test-repo-organisation \
	e2e-deps lint-e2e format-e2e sec reserve-check reserve-sync

GO := go
BUN := bun
ROOT_DIR := $(CURDIR)
TMP_DIR := $(ROOT_DIR)/tmp
GO_CACHE_DIR := $(ROOT_DIR)/.gocache
GO_MOD_CACHE_DIR := $(ROOT_DIR)/.gomodcache
E2E_BIN_DIR := $(ROOT_DIR)/.e2e-bin
CLI_BIN := $(E2E_BIN_DIR)/gh-flarebyte
GO_PACKAGES := ./...
GO_ENV := GOTOOLCHAIN=local GOCACHE="$(GO_CACHE_DIR)" GOMODCACHE="$(GO_MOD_CACHE_DIR)"
BUN_ENV := TMPDIR="$(TMP_DIR)"
BIOME := $(BUN_ENV) "$(ROOT_DIR)/node_modules/.bin/biome"
THOTH := thoth
FLYB := flyb
VERSION ?= dev
COMMIT ?= unknown
BUILD_DATE ?= unknown
GO_VERSION ?= $(shell $(GO) version | awk '{print $$3}')
# Query Go build metadata only for build recipes, so help/tool checks work without Go.
GO_LDFLAGS = -X github.com/flarebyte/gh-flarebyte/internal/buildinfo.Version=$(VERSION) -X github.com/flarebyte/gh-flarebyte/internal/buildinfo.CommitID=$(COMMIT) -X github.com/flarebyte/gh-flarebyte/internal/buildinfo.Date=$(BUILD_DATE) -X github.com/flarebyte/gh-flarebyte/internal/buildinfo.GoVersion=$(GO_VERSION)

# Bootstrap the current checkout for CI and fixture tests
build-go: ## Build the Go CLI into .e2e-bin/.
	mkdir -p "$(TMP_DIR)"
	mkdir -p "$(E2E_BIN_DIR)"
	$(GO_ENV) $(GO) build -ldflags "$(GO_LDFLAGS)" -o "$(CLI_BIN)" ./cmd/gh-flarebyte

# Tests and optional integrations
test-race: ## Run Go tests with the race detector.
	mkdir -p "$(TMP_DIR)"
	$(GO_ENV) $(GO) test -race $(GO_PACKAGES)

test-dart-e2e: build-go ## Run the Dart command fixture using a stub Dart executable.
	mkdir -p "$(TMP_DIR)"
	python3 -B -m unittest discover -s e2e -p 'test_dart.py'

test-integrations: test-python-e2e test-rust-e2e test-swift-e2e test-typescript-e2e test-kotlin-e2e ## Run all real language fixtures.

test-repo-organisation: ## Run shared repository organisation checks.
	python3 -B -m unittest discover -s e2e/repo_organisation -t e2e -p 'test_*.py'

test-python-e2e: build-go ## Run the real Python/uv integration fixture.
	mkdir -p "$(TMP_DIR)"
	GH_FLAREBYTE_PYTHON_E2E=1 python3 -B -m unittest discover -s e2e -p 'test_python.py'

test-rust-e2e: build-go ## Run the real Rust/Cargo integration fixture.
	mkdir -p "$(TMP_DIR)"
	GH_FLAREBYTE_RUST_E2E=1 python3 -B -m unittest discover -s e2e -p 'test_rust.py'

test-swift-e2e: build-go ## Run the real SwiftPM integration fixture.
	mkdir -p "$(TMP_DIR)"
	GH_FLAREBYTE_SWIFT_E2E=1 python3 -B -m unittest discover -s e2e -p 'test_swift.py'

test-typescript-e2e: build-go ## Run the real Bun TypeScript library and CLI fixture.
	mkdir -p "$(TMP_DIR)"
	GH_FLAREBYTE_TYPESCRIPT_E2E=1 python3 -B -m unittest discover -s e2e -p 'test_typescript.py'

test-kotlin-e2e: build-go ## Run the real Kotlin/JVM Gradle library and CLI fixture (JDK 21).
	mkdir -p "$(TMP_DIR)"
	GH_FLAREBYTE_KOTLIN_E2E=1 python3 -B -m unittest discover -s e2e -p 'test_kotlin.py'

# Biome tooling
e2e-deps: ## Install locked dependencies for Biome.
	mkdir -p "$(TMP_DIR)"
	$(BUN_ENV) $(BUN) install --frozen-lockfile

lint-e2e: e2e-deps ## Run locked local Biome checks.
	$(BIOME) check .

format-e2e: e2e-deps ## Format Biome-managed files using locked local tooling.
	$(BIOME) format --write .

# Security and Reserve maintenance
sec: ## Run Semgrep security scanning.
	semgrep scan --config auto

reserve-check: ## Check for drift in the files mapped to Baldrick Reserve.
	gh arrow sync check
	test -x ./ready.sh

reserve-sync: ## Sync the files mapped to Baldrick Reserve.
	mkdir -p e2e/repo_organisation
	gh arrow sync
	chmod 755 ./ready.sh

# Tool discovery and help
check-tools: ## Report command/local-tool availability as key=value pairs.
	@printf "gh-flarebyte=%s\n" "$$(gh flarebyte --version >/dev/null 2>&1 && printf true || printf false)"
	@printf "python3=%s\n" "$$(command -v python3 >/dev/null 2>&1 && printf true || printf false)"
	@printf "gh-arrow=%s\n" "$$(gh arrow --version >/dev/null 2>&1 && printf true || printf false)"
	@printf "biome=%s\n" "$$(test -x "$(ROOT_DIR)/node_modules/.bin/biome" && printf true || printf false)"
	@printf "java=%s\n" "$$(command -v java >/dev/null 2>&1 && printf true || printf false)"
	@printf "swift=%s\n" "$$(command -v swift >/dev/null 2>&1 && printf true || printf false)"
	@printf "cargo=%s\n" "$$(command -v cargo >/dev/null 2>&1 && printf true || printf false)"
	@printf "cargo-llvm-cov=%s\n" "$$(command -v cargo-llvm-cov >/dev/null 2>&1 && printf true || printf false)"
	@printf "uv=%s\n" "$$(command -v uv >/dev/null 2>&1 && printf true || printf false)"
	@printf "go=%s\n" "$$(command -v $(GO) >/dev/null 2>&1 && printf true || printf false)"
	@printf "bun=%s\n" "$$(command -v $(BUN) >/dev/null 2>&1 && printf true || printf false)"
	@printf "flyb=%s\n" "$$(command -v $(FLYB) >/dev/null 2>&1 && printf true || printf false)"
	@printf "thoth=%s\n" "$$(command -v $(THOTH) >/dev/null 2>&1 && printf true || printf false)"
	@printf "semgrep=%s\n" "$$(command -v semgrep >/dev/null 2>&1 && printf true || printf false)"
	@printf "scc=%s\n" "$$(command -v scc >/dev/null 2>&1 && printf true || printf false)"
	@printf "jscpd=%s\n" "$$(command -v jscpd >/dev/null 2>&1 && printf true || printf false)"

install-tools-help: ## Show core and optional tool installation guidance.
	@printf "  Python 3.11+: https://www.python.org/downloads/ (repository checks and release preflight)\n"
	@printf "  Flarebyte: gh extension install flarebyte/gh-flarebyte\n"
	@printf "  Arrow (Reserve maintenance): gh extension install flarebyte/gh-arrow\n"
	@printf "Core tools and optional workflow tools:\n"
	@printf "  Kotlin (optional integration): JDK 21; the committed Gradle wrapper downloads pinned tools and locked dependencies.\n"
	@printf "  Swift (optional integration): Swift 6+ via Xcode or https://www.swift.org/install/\n"
	@printf "  TypeScript (optional integration): Bun 1.3.6+; the fixture installs locked TypeScript and Biome tools.\n"
	@printf "  Rust (optional integration): https://rustup.rs; components rustfmt, clippy, llvm-tools-preview; cargo install cargo-llvm-cov --locked\n"
	@printf "  uv (optional Python integration): https://docs.astral.sh/uv/getting-started/installation/\n"
	@printf "  go: https://go.dev/doc/install\n"
	@printf "  bun: https://bun.sh/docs/installation\n"
	@printf "  biome: make e2e-deps installs the version pinned by bun.lock.\n"
	@printf "  flyb: install the flyb CLI used for doc generation.\n"
	@printf "  thoth: install the thoth CLI used for metadata pipelines.\n"
	@printf "  semgrep: https://semgrep.dev/docs/getting-started/cli\n"
	@printf "  scc: https://github.com/boyter/scc\n"
	@printf "  jscpd: brew install jscpd (macOS/Linux); https://github.com/kucherenko/jscpd\n"

help: ## Show available targets.
	@printf "Targets:\n"
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_.-]+:.*## / {printf "  %-22s %s\n", $$1, $$2}' "$(firstword $(MAKEFILE_LIST))"

SHELL := /usr/bin/env bash
.DEFAULT_GOAL := build

# Use the Go patch required by Cosmos SDK v0.55.1.
export GOTOOLCHAIN := go1.26.12

GO ?= go
APP := fluentumd
BUILD_DIR := build
TOOLS := tools
TOOL_BIN := $(CURDIR)/$(BUILD_DIR)/tools

COMMIT := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
VERSION := stage2
# PQ Step 2 ships as two binaries. Default is the Step 2a release, which
# registers only pq-step2-enable-pure. Build the Step 2b binary with
# UPGRADE_RELEASE=pq-step2b. See docs/pq-step2-upgrades.md.
UPGRADE_RELEASE ?= pq-step2a
VERSION_PKG := github.com/cosmos/cosmos-sdk/version
APP_PKG := github.com/fluentum-chain/fluentum/app
LD_VERSION := -X $(VERSION_PKG).Name=fluentum \
	-X $(VERSION_PKG).AppName=$(APP) \
	-X $(VERSION_PKG).Version=$(VERSION) \
	-X $(VERSION_PKG).Commit=$(COMMIT) \
	-X $(APP_PKG).UpgradeRelease=$(UPGRADE_RELEASE)

.PHONY: build test lint vet vuln proto localnet release gcp-binary secrets licence tools install-hooks clean guards signing-guard fuzz-smoke workflow-safety prepare

prepare:
	python3 scripts/prepare-hybrid-fork.py

build: prepare
	mkdir -p $(BUILD_DIR)
	$(GO) build -trimpath -ldflags "$(LD_VERSION)" -o $(BUILD_DIR)/$(APP) ./cmd/fluentumd

test: prepare
	$(GO) test -race -count=1 ./...

vet: prepare
	$(GO) vet ./...

guards:
	python3 -m unittest scripts/ci/guards_test.py

signing-guard:
	python3 scripts/ci/signing_guard.py

fuzz-smoke: prepare
	python3 scripts/ci/fuzz_smoke.py

workflow-safety:
	python3 scripts/ci/workflow_safety.py

# gitleaks v8.30.1 does not compile with Go 1.26.11. The official release
# binary is pinned by SHA-256 instead. See docs/ci.md.
GITLEAKS_VERSION := 8.30.1
GITLEAKS_SHA256 := 551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb

tools:
	mkdir -p $(TOOL_BIN)
	cd $(TOOLS) && GOBIN=$(TOOL_BIN) $(GO) install tool

$(TOOL_BIN)/gitleaks:
	mkdir -p $(TOOL_BIN)
	tmpdir="$$(mktemp -d)"; \
	trap 'rm -rf "$$tmpdir"' EXIT; \
	curl -fsSL -o "$$tmpdir/gitleaks.tar.gz" \
		"https://github.com/gitleaks/gitleaks/releases/download/v$(GITLEAKS_VERSION)/gitleaks_$(GITLEAKS_VERSION)_linux_x64.tar.gz"; \
	echo "$(GITLEAKS_SHA256)  $$tmpdir/gitleaks.tar.gz" | sha256sum -c -; \
	tar -C "$$tmpdir" -xzf "$$tmpdir/gitleaks.tar.gz"; \
	install -m 0755 "$$tmpdir/gitleaks" "$(TOOL_BIN)/gitleaks"

lint: tools prepare
	$(TOOL_BIN)/golangci-lint run --timeout 10m

vuln: tools prepare
	GOVULNCHECK=$(TOOL_BIN)/govulncheck bash scripts/govulncheck.sh source

vuln-binary: tools
	GOVULNCHECK=$(TOOL_BIN)/govulncheck bash scripts/govulncheck.sh binary $(BUILD_DIR)/release/$(APP)-linux-amd64

proto: tools
	$(TOOL_BIN)/buf lint
	@echo "buf breaking is not run. There is no protobuf baseline yet. See docs/ci.md."

localnet: build
	bash scripts/localnet.sh

release: prepare
	mkdir -p $(BUILD_DIR)/release
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -buildvcs=false \
		-ldflags "-buildid= $(LD_VERSION)" \
		-o $(BUILD_DIR)/release/$(APP)-linux-amd64 ./cmd/fluentumd
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -buildvcs=false \
		-ldflags "-buildid= $(LD_VERSION)" \
		-o $(BUILD_DIR)/release/$(APP)-linux-amd64.second ./cmd/fluentumd
	cmp $(BUILD_DIR)/release/$(APP)-linux-amd64 $(BUILD_DIR)/release/$(APP)-linux-amd64.second
	rm -f $(BUILD_DIR)/release/$(APP)-linux-amd64.second
	cd $(BUILD_DIR)/release && sha256sum $(APP)-linux-amd64 > checksums.txt
	cat $(BUILD_DIR)/release/checksums.txt

gcp-binary:
	bash scripts/gcp/build.sh

secrets: tools $(TOOL_BIN)/gitleaks
	GITLEAKS=$(TOOL_BIN)/gitleaks bash scripts/gitleaks-fixture.sh

licence: tools prepare
	bash scripts/check-licence.sh $(TOOL_BIN)/go-licenses

install-hooks:
	git config core.hooksPath scripts/hooks

clean:
	rm -rf $(BUILD_DIR)

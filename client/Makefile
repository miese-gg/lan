# If your user may not use Docker directly: make release-linux DOCKER="sudo docker"
DOCKER ?= docker
SPEC ?= ../spec
APP := src-tauri/target/debug/miesegg
export DOCKER

.DEFAULT_GOAL := help
.PHONY: help setup run dev web test test-interface test-app check build release-windows release-linux release-macos update-spec

help: ## Show this list
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{ printf "  make %-18s %s\n", $$1, $$2 }'

setup: ## Install the packages for the interface
	npm ci

run: build ## Build and start the client
	$(APP)

dev: ## Start the client and follow changes to the interface
	npm run app

web: ## Show only the interface in a browser, with sample data
	npm run dev

test: check test-interface test-app ## Run all tests that need no hub

test-interface:
	npm test

test-app:
	cd src-tauri && cargo test --locked

check: ## Check formatting, types, and code
	npm run check
	cd src-tauri && cargo fmt --check && cargo clippy --all-targets --locked -- -D warnings

build: ## Build the client for this computer, for trying things out
	npm run app:build -- --debug --no-bundle

release-windows: ## Build release/windows for the hub
	scripts/release.sh windows

release-linux: ## Build release/linux for the hub; needs Docker
	scripts/release.sh linux

release-macos: ## Build release/macos for the hub; only on a Mac
	scripts/release.sh macos

update-spec: ## Copy the committed API and test cases from the spec repository
	npm run protocol:update -- $(SPEC)
	npm run protocol:types

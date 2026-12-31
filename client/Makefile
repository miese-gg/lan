# If your user may not use Docker directly: make release-linux DOCKER="sudo docker"
DOCKER ?= docker
APP := src-tauri/target/debug/miesegg
# What "make install" installs
ARCHIVE ?= release/hub/linux.tar.gz
export DOCKER

.DEFAULT_GOAL := help
.PHONY: help setup run dev web test test-interface test-app test-with-hub check build release-windows release-linux release-macos install types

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

test-with-hub: ## Run also the tests that need a hub, with a temporary one
	scripts/test-with-hub.sh

check: ## Check formatting, types, and code
	npm run check
	cd src-tauri && cargo fmt --check && cargo clippy --all-targets --locked -- -D warnings

build: ## Build the client for this computer, for trying things out
	npm run app:build -- --debug --no-bundle

release-windows: ## Build the Windows client into release/hub
	scripts/release.sh windows

release-linux: ## Build the Linux client into release/hub; needs Docker
	scripts/release.sh linux

release-macos: ## Build the macOS client into release/hub; only on a Mac
	scripts/release.sh macos

install: ## Install the Linux client for your user, without sudo; ARCHIVE=<file> for a download
	scripts/install.sh "$(ARCHIVE)"

types: ## Generate the interface's types from the API in spec/ again
	npm run types

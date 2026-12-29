# Everything at once. Each folder also has its own Makefile with more targets.
.DEFAULT_GOAL := help
.PHONY: help setup test test-spec test-hub test-client test-together build build-hub build-client run-hub run-client \
	release release-windows release-linux up down licenses status

help: ## Show this list
	@grep -hE '^[a-z-]+:.*## ' $(firstword $(MAKEFILE_LIST)) | awk -F ':.*## ' '{ printf "  make %-18s %s\n", $$1, $$2 }'
	@echo
	@echo "More: make -C spec, make -C hub, make -C client"

setup: ## Install the packages for tests and interface
	$(MAKE) -C spec setup
	$(MAKE) -C client setup

test: test-spec test-hub test-client ## Run all tests; faster with -j3

test-spec: ## Check the rules and test cases
	$(MAKE) -C spec test

test-hub: ## Test the hub
	$(MAKE) -C hub test

test-client: ## Test the client
	$(MAKE) -C client test

test-together: ## Test the client with a real, temporary hub
	$(MAKE) -C client test-with-hub

build: build-hub build-client ## Build hub and client

build-hub: ## Build the hub
	$(MAKE) -C hub build

build-client: ## Build the client for this computer
	$(MAKE) -C client build

run-hub: ## Start the hub on this computer without Docker
	$(MAKE) -C hub run

run-client: ## Build and start the client
	$(MAKE) -C client run

up: ## Start the hub with Docker
	$(MAKE) -C hub up

down: ## Stop the hub in Docker
	$(MAKE) -C hub down

release: release-windows release-linux ## Build the client that the hub offers; macOS is built on the Mac

release-windows: ## Build the Windows client for the hub
	$(MAKE) -C client release-windows

release-linux: ## Build the Linux client for the hub; needs Docker
	$(MAKE) -C client release-linux

licenses: ## Collect the licenses of the hub's packages again
	$(MAKE) -C hub licenses

status: ## Show the last commit and uncommitted changes
	@git log --oneline -1
	@git status --short

# If your user may not use Docker directly: make up DOCKER="sudo docker"
DOCKER ?= docker
URL ?= http://localhost:8080
# The client that "make run" offers, if it has been built
CLIENT ?= ../client/release/hub
# The newest tag, such as 0.1.1. Later commits add their number and ID: 0.1.1-3-g1a2b3c4
VERSION := $(or $(patsubst v%,%,$(shell git describe --tags --match 'v*' --dirty 2>/dev/null)),0.0.0-dev)
LDFLAGS := -X main.version=$(VERSION)

.DEFAULT_GOAL := help
.PHONY: help run test check build admin kiosk image up down logs docker-admin docker-kiosk licenses

help: ## Show this list
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{ printf "  make %-18s %s\n", $$1, $$2 }'

run: ## Start the hub on this computer without Docker
	MIESE_PUBLIC_URL=$(URL) MIESE_CLIENT_DIR=$(CLIENT) go run -ldflags "$(LDFLAGS)" . serve

admin: ## Print an invite for an admin of that hub: make admin NAME=mia
	@test -n "$(NAME)" || { echo "Usage: make $@ NAME=<nickname>"; exit 1; }
	@MIESE_PUBLIC_URL=$(URL) go run . create-admin "$(NAME)"

kiosk: ## Print the link to the kiosk screen of that hub
	@MIESE_PUBLIC_URL=$(URL) go run . kiosk

test: check ## Run all tests
	go test -race ./...

check: ## Check formatting, code, and licenses
	@test -z "$$(gofmt -l .)" || { echo "Run gofmt -w on:"; gofmt -l .; exit 1; }
	go vet ./...
	go run ./licenses check

build: ## Build the program ./hub
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o hub .

image: ## Build the Docker image and tag it with the version
	$(DOCKER) compose build --build-arg VERSION=$(VERSION)
	$(DOCKER) tag miese-hub miese-hub:$(VERSION)

up: image ## Build and start the hub with Docker
	mkdir -p data/hub
	$(DOCKER) compose up -d

down: ## Stop the hub in Docker; its data stays
	$(DOCKER) compose down

logs: ## Follow the log of the hub in Docker
	$(DOCKER) compose logs -f

docker-admin: ## Print an invite for an admin of the hub in Docker: make docker-admin NAME=mia
	@test -n "$(NAME)" || { echo "Usage: make $@ NAME=<nickname>"; exit 1; }
	@$(DOCKER) compose exec hub hub create-admin "$(NAME)"

docker-kiosk: ## Print the link to the kiosk screen of the hub in Docker
	@$(DOCKER) compose exec hub hub kiosk

licenses: ## Collect the licenses of all packages again
	go run ./licenses

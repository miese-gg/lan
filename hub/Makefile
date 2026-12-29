# If your user may not use Docker directly: make up DOCKER="sudo docker"
DOCKER ?= docker
URL ?= http://localhost:8080
# The client that "make run" offers, if it has been built
CLIENT ?= ../client/release/hub

.DEFAULT_GOAL := help
.PHONY: help run test check build admin kiosk up down logs docker-admin docker-kiosk licenses

help: ## Show this list
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{ printf "  make %-18s %s\n", $$1, $$2 }'

run: ## Start the hub on this computer without Docker
	MIESE_PUBLIC_URL=$(URL) MIESE_CLIENT_DIR=$(CLIENT) go run . serve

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
	CGO_ENABLED=0 go build -o hub .

up: ## Build and start the hub with Docker
	mkdir -p data/hub
	$(DOCKER) compose up -d --build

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

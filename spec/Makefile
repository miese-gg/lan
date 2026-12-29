PYTHON := .venv/bin/python
CHECKS := $(notdir $(basename $(wildcard protocol/tools/validate_*.py)))

.DEFAULT_GOAL := help
.PHONY: help setup test vectors $(CHECKS)

help: ## Show this list
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{ printf "  make %-18s %s\n", $$1, $$2 }'

setup: ## Install the Python packages for the checks
	cd protocol && uv sync --frozen

test: $(CHECKS) ## Check all rules and test cases; faster with -j4

$(CHECKS):
	@test -x protocol/$(PYTHON) || { echo "Run make setup first."; exit 1; }
	@cd protocol && $(PYTHON) tools/$@.py >/dev/null && echo "ok  $@"

vectors: ## Write all test cases again after changing a rule
	@test -x protocol/$(PYTHON) || { echo "Run make setup first."; exit 1; }
	@cd protocol && for tool in tools/generate_*.py; do $(PYTHON) $$tool || exit 1; done

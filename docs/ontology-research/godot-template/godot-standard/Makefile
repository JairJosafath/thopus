# The quality contract of this repository. CI runs `make check`.
GODOT_VERSION := 4.5.1-stable
GODOT_HOME ?= $(HOME)/.cache/godot/$(GODOT_VERSION)
GODOT := $(GODOT_HOME)/godot
RUN := sh tools/godot.sh $(GODOT)
.DEFAULT_GOAL := help
.PHONY: help check import test build-check dist

help: ## List the targets.
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

check: import test build-check ## Everything CI checks.

import: ## Load every script and scene; fail on any error.
	$(RUN) --import

test: import ## Run the tests in tests/ without a screen.
	$(RUN) --script res://tools/run_tests.gd

build-check: dist ## Fail when the game does not build.
	test -s dist/index.wasm && test -s dist/index.pck

dist: import ## Build the game into dist/ for a release.
	mkdir -p dist
	$(RUN) --export-release Web dist/index.html

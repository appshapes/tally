# Makefile for this repository
# Conventions: lowercase variable names; per-target `.PHONY`; `##` doc-comments scraped by `help`.
# Ported from appshapes/telder and cut down. `check` is the whole gate: a step of the plan that adds a build, a
# test or a lint adds it to `check`, so that one target stays the whole gate.

# ========== Variables (alphabetical) ==========

required := .brigade.json .context/plans/tally-execution-log.md .context/plans/tally-plan.md AGENTS.md \
            CHANGELOG.md CLAUDE.md LICENSE README.md docs/agent/repository/conventions.md \
            docs/agent/repository/gates.md docs/agent/repository/invariants.md docs/decisions/0000-template.md \
            docs/decisions/README.md

# ========== Help ==========

.PHONY: help
help: ## Show this help message
	@grep -hE '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

# ========== The gate ==========

.PHONY: check
check: ## The gate: the rule files, the plan and the decisions are in place, every decision is in the index, no tracked file holds a conflict marker, the launcher passes sh -n and shellcheck, and go vet and go test -race pass
	@for f in $(required); do test -s "$$f" || { echo "check: $$f is missing or empty" >&2; exit 1; }; done
	@for f in docs/decisions/[0-9][0-9][0-9][0-9]-*.md; do b=$$(basename "$$f"); test "$$b" = 0000-template.md || grep -q "($$b)" docs/decisions/README.md || { echo "check: $$b is not listed in docs/decisions/README.md" >&2; exit 1; }; done
	@if git grep -n -E '^(<<<<<<<|>>>>>>>)( |$$)' -- . ':(exclude)Makefile' >&2; then echo "check: a conflict marker is left" >&2; exit 1; fi
	@command -v shellcheck >/dev/null 2>&1 || { echo "check: shellcheck is not on PATH; it checks the launcher" >&2; exit 1; }
	sh -n plugin/bin/tally
	shellcheck -s sh plugin/bin/tally
	go vet ./...
	go test -race ./...
	@echo "check: ok"

# ========== Build ==========

.PHONY: build
build: ## Build the command: bin/tally
	go build -o bin/tally ./cmd/tally

.PHONY: dev-on
dev-on: build ## Build bin/tally and point the plugin's launcher at it, for this machine's user
	@umask 077 && mkdir -p "$$HOME/.local/state/tally" && rm -f "$$HOME/.local/state/tally/dev-binary" && printf '%s\n' "$(CURDIR)/bin/tally" > "$$HOME/.local/state/tally/dev-binary" && chmod 0600 "$$HOME/.local/state/tally/dev-binary"
	@echo "dev-on: the launcher runs $(CURDIR)/bin/tally"

.PHONY: dev-off
dev-off: ## Take the launcher's pointer to a developer's binary away
	@rm -f "$$HOME/.local/state/tally/dev-binary"
	@echo "dev-off: the pointer is gone; the launcher runs the binary of a release, when there is one"

.PHONY: plugin-dev
plugin-dev: dev-on ## dev-on, then start Claude Code with the plugin of this checkout
	claude --plugin-dir plugin

# ========== Commit chain ==========

.PHONY: pull
pull: ## Merge origin into the current branch (plain merge, never a rebase; no editor)
	git pull --no-edit

.PHONY: commit
commit: pull check ## Pull, run the gate, stage, commit (usage: make commit message="<work item>: ...")
	@test -n "$(message)" || { echo 'usage: make commit message="<work item>: <Imperative summary>"' >&2; exit 1; }
	@printf '%s\n' "$(message)" | grep -Eq '^[0-9]+: [A-Z]' || { echo 'commit: the message must read "<work item>: <Imperative summary>", the work item by its number on the board' >&2; exit 1; }
	git add --verbose :/ .
	git commit -m "$(message)"

.PHONY: push
push: commit ## commit + push
	git push

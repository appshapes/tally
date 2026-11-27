# Makefile for this repository
# Conventions: lowercase variable names; per-target `.PHONY`; `##` doc-comments scraped by `help`.
# Ported from appshapes/telder and cut down to a repository that has no code yet. The commit that adds the
# first code adds its build, its tests and its lint to `check`, so that one target stays the whole gate.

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
check: ## The gate: the rule files, the plan and the decisions are in place, every decision is in the index, and no tracked file holds a conflict marker
	@for f in $(required); do test -s "$$f" || { echo "check: $$f is missing or empty" >&2; exit 1; }; done
	@for f in docs/decisions/[0-9][0-9][0-9][0-9]-*.md; do b=$$(basename "$$f"); test "$$b" = 0000-template.md || grep -q "($$b)" docs/decisions/README.md || { echo "check: $$b is not listed in docs/decisions/README.md" >&2; exit 1; }; done
	@if git grep -n -E '^(<<<<<<<|>>>>>>>)( |$$)' -- . ':(exclude)Makefile' >&2; then echo "check: a conflict marker is left" >&2; exit 1; fi
	@echo "check: ok"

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

# Makefile for this repository
# Conventions: lowercase variable names; per-target `.PHONY`; `##` doc-comments scraped by `help`.
# Ported from appshapes/telder and cut down. `check` is the whole gate: a step of the plan that adds a build, a
# test or a lint adds it to `check`, so that one target stays the whole gate.

# ========== Variables (alphabetical) ==========

# The release's build (the plan's point 47, "The binaries"): the bytes of a binary depend on the source and on
# the version alone. So the toolchain is the one of go.mod, forced, and no setting of this machine's user goes in.
# `override`: a value from the command line or from MAKEFLAGS does not take the place of one of the four
# variables of the build (go_build_env, go_build_flags, release_targets, sha256).
# GOENV=off: Go then reads no file of settings that `go env -w` wrote; an empty variable alone does not hide a
# value of that file. GOWORK=off: no go.work above the tree goes in.
override go_build_env := GOENV=off GOWORK=off GOTOOLCHAIN=go$(shell sed -n 's/^go //p' go.mod) CGO_ENABLED=0 GOFLAGS= GOEXPERIMENT= GOFIPS140=off GODEBUG= GOAMD64=v1 GOARM64=v8.0
override go_build_flags := -trimpath -buildvcs=false

# The limit `go test` gives each package's tests in `make check`. A test that hangs is ended by `go test`, which
# names it and prints its goroutines. Go's own limit of ten minutes is too near on a developer's machine that
# several sessions load at once: on 2026-12-24 the tests of cmd/tally, 152 seconds in CI, ran past it twice with
# no test failing (work item 595). CI passes a shorter one, under its job's limit (`.github/workflows/ci.yml`).
go_test_timeout := 20m

# The four files of a release, in the order of their names.
override release_targets := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64

required := .brigade.json .context/plans/tally-execution-log.md .context/plans/tally-plan.md AGENTS.md \
            CHANGELOG.md CLAUDE.md LICENSE README.md docs/agent/repository/conventions.md \
            docs/agent/repository/gates.md docs/agent/repository/invariants.md docs/decisions/0000-template.md \
            docs/decisions/README.md

override sha256 := $(if $(shell command -v sha256sum),sha256sum,shasum -a 256)

# The repository's own shell scripts: `make check` runs `sh -n` and shellcheck on each.
shell_scripts := scripts/checksums-check.sh scripts/marketplace.sh scripts/release-ci-check.sh scripts/release-lib.sh scripts/release-pin.sh scripts/release-version.sh scripts/release.sh

# ========== Help ==========

.PHONY: help
help: ## Show this help message
	@grep -hE '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

# ========== The gate ==========

.PHONY: check
check: ## The gate: the rule files, the plan and the decisions are in place, every decision is in the index, no tracked file holds a conflict marker, the launcher and the repository's shell scripts pass sh -n and shellcheck, the plugin's checksums are those of its version (make checksums-check), and go vet and go test -race pass
	@for f in $(required); do test -s "$$f" || { echo "check: $$f is missing or empty" >&2; exit 1; }; done
	@for f in docs/decisions/[0-9][0-9][0-9][0-9]-*.md; do b=$$(basename "$$f"); test "$$b" = 0000-template.md || grep -q "($$b)" docs/decisions/README.md || { echo "check: $$b is not listed in docs/decisions/README.md" >&2; exit 1; }; done
	@if git grep -n -E '^(<<<<<<<|>>>>>>>)( |$$)' -- . ':(exclude)Makefile' >&2; then echo "check: a conflict marker is left" >&2; exit 1; fi
	@command -v shellcheck >/dev/null 2>&1 || { echo "check: shellcheck is not on PATH; it checks the launcher" >&2; exit 1; }
	sh -n plugin/bin/tally
	shellcheck -s sh plugin/bin/tally
	@for f in $(shell_scripts); do sh -n "$$f" && shellcheck -x -s sh "$$f" || exit 1; done
	@sh scripts/checksums-check.sh
	go vet ./...
	go test -race -timeout $(go_test_timeout) ./...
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

# ========== Release ==========

.PHONY: cross
cross: ## Build the four binaries of a release and their checksums: dist/tally_<version>_<os>_<arch> and dist/checksums.txt (usage: make cross version=0.1.0)
	@printf '%s\n' '$(version)' | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$$' || { echo 'usage: make cross version=<n>.<n>.<n>' >&2; exit 1; }
	@mkdir -p dist && rm -f dist/tally_* dist/checksums.txt
	@for t in $(release_targets); do \
	  echo "cross: dist/tally_$(version)_$${t%/*}_$${t#*/}"; \
	  $(go_build_env) GOOS=$${t%/*} GOARCH=$${t#*/} go build $(go_build_flags) -ldflags '-s -w -X main.version=$(version)' \
	    -o dist/tally_$(version)_$${t%/*}_$${t#*/} ./cmd/tally || exit 1; \
	done
	@cd dist && for f in $(foreach t,$(release_targets),tally_$(version)_$(subst /,_,$(t))); do $(sha256) "$$f" || exit 1; done > checksums.txt
	@echo "cross: dist/checksums.txt"

.PHONY: checksums-check
checksums-check: ## Hold plugin/bin/VERSION, plugin.json, plugin/bin/checksums.txt and the marketplace file to one release: the tag's checksums, or a fresh build before the tag; and a marketplace file in the release's form at the commit of a release's tag
	@sh scripts/checksums-check.sh

.PHONY: release
release: ## The release's steps (usage: make release version=0.1.0 work_item=<n>; with DRY_RUN=1 it builds in a copy of the tree and prints the other steps)
	@test -n "$(version)" && test -n "$(work_item)" || { echo 'usage: make release version=<n>.<n>.<n> work_item=<n>' >&2; exit 1; }
	@work_item='$(work_item)' sh scripts/release.sh '$(version)'

.PHONY: release-pin
release-pin: ## Point the marketplace at the published release v<version>: the last step of `make release`, by itself after a release that stopped before it (usage: make release-pin version=0.1.0 work_item=<n>)
	@test -n "$(version)" && test -n "$(work_item)" || { echo 'usage: make release-pin version=<n>.<n>.<n> work_item=<n>' >&2; exit 1; }
	@work_item='$(work_item)' sh scripts/release-pin.sh '$(version)'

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

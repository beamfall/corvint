# BASE defaults to origin/main, the base every branch is cut from (ACX-V0-857, V1-3734).
BASE ?= origin/main
# ASD-V0-914 (V1-3796): the default cache sits under TMPDIR (trailing slash dropped), else /tmp, so a
# lane that points TMPDIR at a roomy scratch volume does not fill a small /tmp.
CORVINT_GOCACHE ?= $(patsubst %/,%,$(or $(TMPDIR),/tmp))/corvint-go-build-cache
CORVINT_BIN ?= corvint
# A bare `make` only lists the documented targets; `make gate` stays explicit (ACX-V0-857).
.DEFAULT_GOAL := help
# GO_TEST_TIMEOUT is the per-package hang detector, not a performance budget (decision 0082).
# cmd/corvint measured 596.0s and internal/tasks/store 1,304-1,448s (V1-1294) against Go's former
# implicit 10m package deadline. Frozen replay has a separate 9m context covering cold candidate
# build and replay; the 30m package deadline does not extend it.
GO_TEST_TIMEOUT ?= 30m
# GO_TEST_P is how many packages the gate's go-test step and the GO_TEST_COMMAND targets build and
# test at once (GOC-V0-093, V1-5815): `make gate GO_TEST_P=1` restores the serial run. Unset or
# empty it is max(1, CPUs/4), the CPU share the script/heavy.sh slots use. GATE_LEDGER hands it to
# the gate's steps; it enters no ledger key. Neither export it nor probe the host with `:=`: either
# makes every target a computed site (AFP-V0-3127). Measured: docs/agent-memory/optimizations.md.
GO_TEST_P ?=
ifeq ($(strip $(GO_TEST_P)),)
override GO_TEST_P = $(or $(filter-out 0,$(shell expr $$(getconf _NPROCESSORS_ONLN 2>/dev/null) / 4 2>/dev/null)),1)
endif

# GO_TEST_COMMAND is the go test invocation of the specindex, core-n1 and tasks targets; go-test
# instead runs the declaration .github/cishards/test-commands.json through tools/test-commands-run
# (STR-V0-006; test-commands-check keeps that rule to one line). GO_TEST_FLAGS is the invocation
# without -count=1: the ledger tier (GL-V0-004) adds it itself where a package's reads lack bounds.
# Its -p 1 is the declared value those two rules compare; GO_TEST_P replaces it when a command runs,
# here for GO_TEST_COMMAND and in tools/gate-ledger for ledger/go-test.
GO_TEST_FLAGS = -p 1 -timeout $(GO_TEST_TIMEOUT)
GO_TEST_COMMAND = $(HEAVY_NICE_PREFIX) env GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go test $(subst -p 1 ,-p $(GO_TEST_P) ,$(GO_TEST_FLAGS)) -count=1
# DOC_GATE_GO_TEST runs a doc gate's go test through script/heavy.sh, so doc-gates queues on the
# host test semaphore (and may offload) like every other Go test (ASD-V0-924, V1-3442).
DOC_GATE_GO_TEST = script/heavy.sh $(GO_TEST_COMMAND)
# ASD-V0-732 (NEW-B6): a doc gate that runs a few named tests admits through the light class
# (ASD-V0-731), so it never queues behind long test runs; inside doc-gates it nests on that slot.
DOC_GATE_LIGHT_GO_TEST = $(HEAVY_LIGHT_ENV) $(DOC_GATE_GO_TEST)


.PHONY: build
# help prints every target whose rule line carries a `## ` description, and the effective BASE.
.PHONY: help
# HELP_BASE carries BASE through the environment, so a quote in it cannot break the recipe.
help: export HELP_BASE = $(BASE)
help: ## List the documented targets and the effective BASE (the default goal; runs nothing)
	@printf 'usage: make <target> [BASE=<rev>]  (BASE=%s)\n\n' "$$HELP_BASE"
	@awk -F ':.*## ' '/^[A-Za-z0-9_.\/-]+:.*## / {printf "  %-26s %s\n", $$1, $$2}' $(firstword $(MAKEFILE_LIST))

build: go-version ## Build the corvint binaries
	$(HEAVY_ADMIT) env GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go build -trimpath -ldflags "-X main.build=$$(git rev-list --count --first-parent HEAD)" -o $(CORVINT_BIN) ./cmd/corvint

# gate is the reproducible verification gate: it must pass from a fresh clone with no private
# .corvint/ state.
# GATE_STEPS are the gate prerequisites after gate-receipt-clear.
# One step per line (V1-3470, STR-V0-920): the first four run first in this order; the rest
# stay sorted, so lanes adding different steps insert at different lines and merge cleanly.
GATE_STEPS = \
  go-version \
  go-test \
  go-vet \
  cross-vet \
  acceptance-log-audit-test \
  acceptance-plan-pin-check-test \
  adopter-ci-advisory-test \
  agent-preflight-test \
  agents-invariants-check-test \
  ai-coauthor-trailers-test \
  analyzer-schema-check \
  analyzer-schema-test \
  bash32-check \
  bash32-test \
  batch-assemble-test \
  batch-precheck-test \
  binary-blobs-check \
  capability-catalog-test \
  changed-checks-test \
  ci-least-privilege-check \
  ci-least-privilege-test \
  codex-review-test \
  conflict-markers-check \
  cutover-payloads-test \
  decision-numbers-check \
  decision-numbers-test \
  diagnostic-coverage-check \
  documentation-paths-check \
  documentation-paths-test \
  dogfood-merge-base-test \
  eol-policy-check \
  eol-policy-test \
  error-code-ownership-check \
  error-code-ownership-test \
  fixed-tmp-paths-test \
  gate-receipt-test \
  go-archive-gate \
  go-archive-gate-test \
  go-cache-trim-test \
  go-format-check \
  go-format-test \
  go-lint \
  go-lint-test \
  goos-filenames-check \
  goos-filenames-test \
  host-package-versions-check \
  host-package-versions-test \
  instruction-conflicts-test \
  interop-gate \
  lane-interrupted-test \
  legal-file-pins-check \
  license-headers-check \
  license-headers-test \
  line-citations-check \
  line-citations-test \
  long-lines-check-test \
  merge-drivers-test \
  mkfifo-build-tags-check \
  mkfifo-build-tags-test \
  no-python-runtime-dependency-test \
  openspec-validate-test \
  pre-push-windows-vet-test \
  register-shell-test-test \
  release-binaries-check \
  release-candidate-bytes-test \
  release-checklist-test \
  repin-test \
  requirement-definitions-check \
  requirement-definitions-test \
  review-head-check-test \
  rg-fallback-test \
  scratch-sweep-test \
  spec-claims-check \
  spec-claims-test \
  spec-requirements-check \
  spec-requirements-test \
  stray-backups-check \
  stray-backups-test \
  test-commands-check \
  test-exec-writes-check \
  test-read-scopes-check \
  test-run-pattern-test \
  ticket-gate-test \
  traceability-tests-check \
  traceability-tests-test \
  unbounded-readers-check \
  walk-skipdir-check \
  # end of GATE_STEPS: add a step above, in sorted order, ending its line with a backslash
# GATE_STATIC_STEPS are the gate steps that read or type-check the tree and run no test. GOC-V0-090:
# `make gate` runs them before every other step, go-test included, so a format, lint or
# specification fault stops the gate in minutes. It orders GATE_STEPS and adds no step: a name absent
# from GATE_STEPS is dropped. The format, vet and lint steps run first, because they find most faults,
# then the sorted *-check steps, then cross-vet. A new *-check gate step belongs in both lists.
GATE_STATIC_STEPS = \
  go-version \
  go-format-check \
  go-vet \
  go-lint \
  analyzer-schema-check \
  bash32-check \
  binary-blobs-check \
  ci-least-privilege-check \
  conflict-markers-check \
  decision-numbers-check \
  diagnostic-coverage-check \
  documentation-paths-check \
  eol-policy-check \
  error-code-ownership-check \
  goos-filenames-check \
  host-package-versions-check \
  legal-file-pins-check \
  license-headers-check \
  line-citations-check \
  mkfifo-build-tags-check \
  release-binaries-check \
  requirement-definitions-check \
  spec-claims-check \
  spec-requirements-check \
  stray-backups-check \
  test-commands-check \
  test-exec-writes-check \
  test-read-scopes-check \
  traceability-tests-check \
  unbounded-readers-check \
  walk-skipdir-check \
  cross-vet \
  # end of GATE_STATIC_STEPS
GATE_STATIC_RUN = $(filter $(GATE_STEPS),$(GATE_STATIC_STEPS))
GATE_LATER_RUN = $(filter-out $(GATE_STATIC_RUN),$(GATE_STEPS))
.PHONY: gate
# Mandatory even when a caller supplied an empty value; inherited by every sub-make.
gate gate-static: override CORVINT_REQUIRE_NODE = 1
# Recursive make otherwise replays a caller's empty command-line assignment.
gate gate-static: override MAKEOVERRIDES += CORVINT_REQUIRE_NODE=1
export CORVINT_REQUIRE_NODE
gate: gate-receipt-clear $(addprefix ledger/,$(GATE_STATIC_RUN) $(GATE_LATER_RUN)) ## Run the exhaustive repository gate (heavy)
	@command -v node >/dev/null 2>&1 || { echo "gate: required node is not on PATH" >&2; exit 1; }
	@script/gate-receipt record

# GOC-V0-010: when gate is a goal, every step waits for the clear to finish, so under `make -j`
# the receipt is removed and the start stamped before any step starts. A step run on its own
# does not clear the receipt.
ifneq ($(filter gate,$(or $(MAKECMDGOALS),gate)),)
$(GATE_STEPS) $(addprefix ledger/,$(GATE_STEPS)): | gate-receipt-clear
# GOC-V0-091: under `make -j` too, no other step starts until every static step has passed.
$(GATE_LATER_RUN) $(addprefix ledger/,$(GATE_LATER_RUN)): | $(addprefix ledger/,$(GATE_STATIC_RUN))
endif

# gate-static runs only the static steps, through the ledger and with the key inputs `gate` uses, so
# a step with a declared input scope that passes here is a hit in the next `make gate` (GOC-V0-092).
# It neither clears nor records the gate receipt.
.PHONY: gate-static
gate-static: $(addprefix ledger/,$(GATE_STATIC_RUN)) ## Run only the gate's static checks (format, vet, lint, specs)

# ledger/STEP runs STEP through tools/gate-ledger (docs/specs/gate-ledger-v0.md): the step is
# skipped only when a pass is recorded for byte-identical inputs, from any worktree of this
# user, and it records only after STEP exits zero. ledger/go-test splits `./...` into the
# resolved packages, each keyed on its proven bound (the go list test closure plus every path
# gate-affected-select -bounds attributes to it) so a pass hits from any worktree, and the
# unresolved packages, which run with -count=1 under a whole-tree key. Every step still runs
# unchanged on its own target, and CORVINT_GATE_LEDGER=off makes ledger/STEP exactly `make STEP`.
# The sub-make receives the same makefiles as this one so an overriding makefile
# (script/gate-receipt_test.sh) reaches it.
GATE_LEDGER = GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local GO_TEST_P=$(GO_TEST_P) go run ./tools/gate-ledger
SUB_MAKE = $(MAKE) $(addprefix -f ,$(MAKEFILE_LIST))
ifeq ($(CORVINT_GATE_LEDGER),off)
ledger/%:
	@$(SUB_MAKE) $*
else
ledger/go-test:
	@$(GATE_LEDGER) go-test -- go test $(GO_TEST_FLAGS)
ledger/%:
	@$(HEAVY_NICE_PREFIX) env $(GATE_LEDGER) run $* -- $(SUB_MAKE) $*
endif

.PHONY: go-version
go-version:
	test "$$(GOTOOLCHAIN=local go env GOVERSION)" = "go1.27.5"

.PHONY: go-test
go-test:
	go run ./tools/test-commands-run

# gate-affected is the fast tier: `corvint test` (STR-V0-012), built from this checkout by
# script/gate-affected-corvint.sh, runs the Go units the change reaches as test-commands.json
# declares, or FULL with the reason on stderr; then the cheap non-test checks run. BASE (default
# main) joins BASE..HEAD to the dirty worktree, `BASE=` tests the worktree alone, and a BASE that
# does not resolve is a usage error. Not the push gate: `make gate` stays that. Rollback:
# script/gate-affected.sh stays (docs/specs/session-test-runner-v0.md, Rollout).
.PHONY: gate-affected
gate-affected: go-version
	@script/gate-affected-corvint.sh "$(BASE)"
	@$(MAKE) go-vet go-format-check spec-requirements-check decision-numbers-check line-citations-check

.PHONY: gate-affected-test
gate-affected-test:
	@script/gate-affected_test.sh
	@script/gate-affected-corvint_test.sh

.PHONY: go-vet
go-vet:
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go vet ./...

# cross-vet catches cross-OS compile gaps that go-vet's native-host run cannot see
# (docs/agent-memory/tests.md, 2026-09-12): it type-checks the root module and interop/cem01-go
# for GOOS=windows and GOOS=linux, and for the unqualified Unix platforms freebsd, openbsd,
# netbsd and solaris (PRS-V1-019, V1-0393). CGO stays disabled so the check never depends on a
# cross-compiling C toolchain being installed.
CROSS_VET_UNQUALIFIED_GOOS = freebsd openbsd netbsd solaris
.PHONY: cross-vet
cross-vet:
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go vet ./...
	cd interop/cem01-go && GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
	cd interop/cem01-go && GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go vet ./...
	set -e; for goos in $(CROSS_VET_UNQUALIFIED_GOOS); do \
		GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local GOOS=$$goos GOARCH=amd64 CGO_ENABLED=0 go vet ./...; \
		(cd interop/cem01-go && GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local GOOS=$$goos GOARCH=amd64 CGO_ENABLED=0 go vet ./...); \
	done

# deadcode installs golang.org/x/tools/cmd/deadcode at DEADCODE_VERSION for the host into a scratch
# directory, runs it with -test for linux, darwin and windows on amd64 and arm64 one after another,
# and fails unless the functions all six runs report equal tools/deadcode-ratchet/baseline.json,
# which only shrinks (DCR-V0-001 to DCR-V0-005, docs/specs/deadcode-ratchet-v0.md). Each run's
# JSON stays under the git dir, never in the tracked tree. deadcode-baseline rewrites the baseline
# from the report; the count asserted in tools/deadcode-ratchet/baseline_test.go must change with it.
# Neither is a GATE_STEPS step: six whole-program loads take about a minute.
DEADCODE_VERSION := v0.52.0
DEADCODE_RUN = GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/deadcode-ratchet -version $(DEADCODE_VERSION) -out "$$(git rev-parse --absolute-git-dir)/deadcode"
.PHONY: deadcode
deadcode: ## Fail on an unreachable function the shrink-only dead-code baseline lacks, or a stale entry
	@$(DEADCODE_RUN)
.PHONY: deadcode-baseline
deadcode-baseline: ## Rewrite tools/deadcode-ratchet/baseline.json from the six-configuration report
	@$(DEADCODE_RUN) -write-baseline

.PHONY: go-archive-gate
go-archive-gate:
	@script/go-archive-gate

# go-archive-gate-test covers GAG-V0-007 on a fixture repository: `archive` records its witness
# best-effort, so the gate removes any pre-existing witness before building and a run whose witness
# write failed can no longer be satisfied by one an earlier run left behind.
.PHONY: go-archive-gate-test
go-archive-gate-test:
	@script/go-archive-gate_test.sh

# go-archive-gate-injection-test is GAG-V0-006 and GAG-V0-004 evidence against the real producer: one
# real five-target build in a clone of HEAD, then extra, missing and symlinked outputs injected before
# the unchanged gate's checks and a SIGINT during the real build. It needs the manifest's exact Go
# toolchain first on PATH and is not a `gate` prerequisite, because `go-archive-gate` already pays for
# one real build per `make gate` run. The interrupt test first proves an interrupted harness exits 130.
.PHONY: go-archive-gate-injection-test
go-archive-gate-injection-test:
	@script/go-archive-gate-injection-interrupt_test.sh
	@script/go-archive-gate-injection_test.sh

.PHONY: interop-gate
interop-gate:
	cd interop/cem01-go && GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go test -count=1 -timeout $(GO_TEST_TIMEOUT) ./... && GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go vet ./...

# cem-stable-regen adds one additive member to the sealed cem/1.0 stable result and re-binds every
# digest that seals it (CEM-V1-091). Capture the native values first, then regenerate:
#   make cem-stable-regen-capture CAPTURE=/tmp/member.jsonl
#   make cem-stable-regen MEMBER=<name> SCHEMA=<fragment.json> CAPTURE=/tmp/member.jsonl [VALUES=<overrides.json>] \
#     [CELL_VALUES=<cell-overrides.json>] NOTE="<driver>"
# cem-stable-regen-replace re-emits recorded values of existing members (CEM-V1-091, decision 0530):
#   make cem-stable-regen-replace MEMBER=<name[,name]> RECORD=<record.json> CAPTURE=/tmp/member.jsonl \
#     [VALUES=<overrides.json>] [CELL_VALUES=<cell-overrides.json>]
# cem-stable-regen-widen adds recorded values to one string const or enum of both RESULT.schema.json
# copies (CEM-V1-620): make cem-stable-regen-widen RECORD=<widen-record.json>
# cem-stable-regen-any-of adds one recorded anyOf alternative to one object-schema node of both
# RESULT.schema.json copies (CEM-V1-880): make cem-stable-regen-any-of RECORD=<any-of-record.json>
# cem-stable-regen-check verifies the sealed chain without writing.
AFTER ?= artifactChecks

.PHONY: cem-stable-regen-capture
cem-stable-regen-capture:
	@test -n "$(CAPTURE)" || { echo "set CAPTURE=<file.jsonl>" >&2; exit 2; }
	rm -f "$(abspath $(CAPTURE))"
	CEM_STABLE_REGEN_CAPTURE="$(abspath $(CAPTURE))" GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go test -count=1 ./internal/cem/verify -run '^TestStableS0EPublicCases$$'

.PHONY: cem-stable-regen
cem-stable-regen:
	@test -n "$(MEMBER)" && test -n "$(SCHEMA)" && test -n "$(NOTE)" || { echo "set MEMBER, SCHEMA, NOTE and CAPTURE or VALUES" >&2; exit 2; }
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/cem-stable-regen --member "$(MEMBER)" --schema "$(SCHEMA)" --after "$(AFTER)" $(if $(CAPTURE),--capture "$(CAPTURE)") $(if $(VALUES),--values "$(VALUES)") $(if $(CELL_VALUES),--cell-values "$(CELL_VALUES)") --note "$(NOTE)"

.PHONY: cem-stable-regen-replace
cem-stable-regen-replace:
	@test -n "$(MEMBER)" && test -n "$(RECORD)" || { echo "set MEMBER, RECORD and CAPTURE or VALUES" >&2; exit 2; }
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/cem-stable-regen --replace --member "$(MEMBER)" --record "$(RECORD)" $(if $(CAPTURE),--capture "$(CAPTURE)") $(if $(VALUES),--values "$(VALUES)") $(if $(CELL_VALUES),--cell-values "$(CELL_VALUES)")

.PHONY: cem-stable-regen-widen
cem-stable-regen-widen:
	@test -n "$(RECORD)" || { echo "set RECORD=<widen-record.json>" >&2; exit 2; }
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/cem-stable-regen --widen --record "$(RECORD)"

.PHONY: cem-stable-regen-any-of
cem-stable-regen-any-of:
	@test -n "$(RECORD)" || { echo "set RECORD=<any-of-record.json>" >&2; exit 2; }
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/cem-stable-regen --any-of --record "$(RECORD)"

.PHONY: cem-stable-regen-check
cem-stable-regen-check:
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/cem-stable-regen --check

# cem-release-suites runs the sealed protocol/cem-1.0 stable suites against two built release
# binaries and refuses unless both report the same clean commit, which the checkout must be at
# (CEM-V1-572, V1-2323):
#   make cem-release-suites CORVINT_RELEASE_BIN=<corvint> CEM01_RELEASE_BIN=<cem01-go>
# Build stamps are unauthenticated, so the tool reports the revision and each binary's SHA-256
# rather than proving provenance. Every input is read from that commit's Git objects, not the
# worktree. The tamper matrix, citation vectors, neutral criterion and receipt authentication run
# through both binaries. The repository-envelope cells are prose S0E recipes, so the tool runs
# them as source-level Go tests in the same committed tree; that is not a binary-level run.
.PHONY: cem-release-suites
cem-release-suites:
	@test -n "$(CORVINT_RELEASE_BIN)" && test -n "$(CEM01_RELEASE_BIN)" || { echo "set CORVINT_RELEASE_BIN and CEM01_RELEASE_BIN" >&2; exit 2; }
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/cem-release-suites --corvint "$(CORVINT_RELEASE_BIN)" --cem01 "$(CEM01_RELEASE_BIN)"

# cem-release-gate builds corvint and cem01-go from the clean committed HEAD into a private
# directory, runs the Node check of the committed readiness declaration, then the sealed suites
# with release readiness over both binaries (CEM-V1-600..605, V1-2323). Exit 3 is the readiness
# refusal: the committed declaration names rows one host cannot observe (binary-level repository
# envelope, the other release platform, external interoperability), so a pass on this host is
# never release support. It is opt-in, not a `make gate` step; CI wiring is owner .github work.
# CEM_RELEASE_RECORD=PATH writes this platform's cem-release-run/1 record and
# CEM_RELEASE_OUTCOME=PATH the cem-release-gate-outcome/1 verdict (CEM-V1-611, CEM-V1-613); both
# paths must not exist yet. `go run ./tools/cem-release-suites --aggregate --readiness PATH
# --outcome OUT RECORD...` judges the records of one revision from several hosts (CEM-V1-612).
.PHONY: cem-release-gate
cem-release-gate: go-version
	@test -z "$$(git status --porcelain)" || { echo "cem-release-gate: the checkout has changes or untracked files; release binaries are built from a clean HEAD" >&2; exit 2; }
	node --test tools/cem-release-suites/readiness.test.mjs
	@bin=$$(mktemp -d) && trap '/bin/rm -rf "$$bin"' EXIT INT TERM && \
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go build -trimpath -o "$$bin/corvint" ./cmd/corvint && \
	(cd interop/cem01-go && GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go build -trimpath -o "$$bin/cem01-go" .) && \
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/cem-release-suites --corvint "$$bin/corvint" --cem01 "$$bin/cem01-go" --readiness tools/cem-release-suites/READINESS.json $(if $(CEM_RELEASE_RECORD),--record "$(CEM_RELEASE_RECORD)") $(if $(CEM_RELEASE_OUTCOME),--outcome "$(CEM_RELEASE_OUTCOME)")

# spec-requirements regenerates docs/specs/REQUIREMENTS.tsv and projects the spec headers onto
# docs/specs/INDEX.json and the docs/specs/README.md table (SRG-V0-012). The generator reads the
# Git index, so stage the changed spec first: `--write` refuses an unstaged or untracked spec
# (SRG-V0-954). One generator pass builds all three (SRG-V0-018); nothing is copied unless all
# three regenerate.
.PHONY: merge-drivers
# DWC-V0-7703: only local Git config is written; no global config or attribute override.
merge-drivers: ## Install repository-local spec and registry merge drivers (idempotent)
	git config --local merge.specappend.driver 'GOTOOLCHAIN=local go run ./tools/merge-drivers append-union "%O" "%A" "%B" %L'
	git config --local merge.specgenerated.driver 'GOTOOLCHAIN=local go run ./tools/merge-drivers keep-ours "%O" "%A" "%B" %L'
	git config --local merge.registryunion.driver 'GOTOOLCHAIN=local go run ./tools/merge-drivers json-union "%O" "%A" "%B" %L'

# LVT-V0-010: run before staging a spec edit; reads worktree Claims, including new specs.
.PHONY: spec-claims-check
.PHONY: spec-claims-test
spec-claims-check: ## Check worktree digest Claims before staging (160 character limit)
	@script/check-spec-claims.sh

spec-claims-test:
	@script/check-spec-claims_test.sh

.PHONY: spec-requirements
# SRG-V0-922 (V1-3437): mid-merge, an unmerged generated file (or one staged with its conflict
# markers) is refused with one line naming spec-requirements-resolve, before the generator reads it.
spec-requirements: ## Regenerate docs/specs/REQUIREMENTS.tsv from the staged specs
	@u=$$(git diff --name-only --diff-filter=U -- docs/specs/REQUIREMENTS.tsv docs/specs/INDEX.json docs/specs/README.md; \
	  git grep -l --cached -e '^<<<<<<< ' -e '^>>>>>>> ' -- docs/specs/REQUIREMENTS.tsv docs/specs/INDEX.json docs/specs/README.md 2>/dev/null); \
	  test -z "$$u" || { echo "spec-requirements: generated file(s) unmerged or holding conflict markers: $$(printf '%s\n' $$u | sort -u | tr '\n' ' ')- run make spec-requirements-resolve" >&2; exit 2; }
	@SPEC_REQUIREMENTS_BASE="$(if $(filter command line environment environment override,$(origin BASE)),$(BASE),)" SPEC_CAPACITY_MARGIN="$(SPEC_CAPACITY_MARGIN)" script/gen-spec-requirements.sh --write

# SRG-V0-744: check staged specs before lane closeout and batch integration.
SPEC_CAPACITY_MARGIN ?= 8
.PHONY: spec-capacity-check
spec-capacity-check: ## Check staged spec capacity; SPEC_CAPACITY_MARGIN=8, optional BASE=<rev>
	@SPEC_REQUIREMENTS_BASE="$(if $(filter command line environment environment override,$(origin BASE)),$(BASE),)" SPEC_CAPACITY_MARGIN="$(SPEC_CAPACITY_MARGIN)" script/gen-spec-requirements.sh --capacity

.PHONY: spec-batch-capacity-check
spec-batch-capacity-check: ## Preflight combined lane obligations: BASE=origin/main LANES="REF..."
	@test -n "$(LANES)" || { echo 'spec-batch-capacity-check: pass LANES="REF..." and optional BASE=origin/main' >&2; exit 2; }
	@script/gen-spec-requirements.sh --batch-capacity "$(REPIN_BASE)" $(LANES)

.PHONY: spec-status-check
spec-status-check: ## Fail fast on staged digest/header status drift and doc target ordering
	@script/check-doc-gate-targets.sh
	@script/gen-spec-requirements.sh --status-check

.PHONY: spec-readme-check
spec-readme-check: ## Reject duplicate or missing unanchored spec README rows
	@script/check-spec-readme.sh

# spec-requirements-resolve finishes a merge whose only conflicts left are in the generated
# REQUIREMENTS.tsv, INDEX.json or README.md: it regenerates and stages them (SRG-V0-041).
.PHONY: spec-requirements-resolve
spec-requirements-resolve:
	@script/spec-requirements-resolve.sh

# repin performs every mechanical repin an output-neutral edit needs: the analyzer-schema bump, its
# pins staged, and the line-citation --repin (DCG-V0-801, V1-3384). The base is origin/main unless
# BASE is given on the command line or in the environment, so a file default never reaches it.
REPIN_BASE = $(if $(filter command line environment environment override,$(origin BASE)),$(BASE),origin/main)
.PHONY: repin
repin: ## Apply the mechanical repins an output-neutral edit needs
	@script/repin.sh --base "$(REPIN_BASE)"

# SRG-V0-800 (V1-3379): it also fails when an unstaged spec edit would change the generated files.
.PHONY: spec-requirements-check
spec-requirements-check: spec-readme-check
	@script/gen-spec-requirements.sh --check
	@script/spec-requirements-worktree-check.sh
	HEAVY_WHOLE_REASON='spec-requirements-check runs internal/specindex whole' $(DOC_GATE_GO_TEST) ./internal/specindex

# spec-requirements-test pins SRG-V0-001: the generator enumerates the Git index, so no
# untracked, deleted-from-the-worktree, or unstaged spec can change the index a fresh clone
# reproduces. It is the drift detector for a return to a worktree listing. It also pins the
# acceptance columns, the header projection and the audit (SRG-V0-009, -010, -012) and shows that
# two lanes adding requirements to one spec conflict only in its requirement list and the TSV
# rows (SRG-V0-013). It also pins the SRG-V0-800 worktree check.
.PHONY: spec-requirements-test
spec-requirements-test:
	@script/gen-spec-requirements_test.sh
	@script/spec-requirements-conflict_test.sh
	@script/spec-requirements-worktree-check_test.sh
	@script/requirement-id-collisions_test.sh
	@script/requirement-id-reservations_test.sh
	@script/requirement-next-id_test.sh

# spec-acceptance-audit lists the requirements of one acceptance mode by spec, standing by
# default, and reports a validated spec that holds a standing requirement as NOT_PROMOTABLE
# (SRG-V0-010). It is a report, not a gate step: ACCEPTANCE=owner or unrecorded lists the others.
# It then compares the acceptance log with the index and the plan (ACR-V1-006, ACR-V1-007).
ACCEPTANCE ?= standing
.PHONY: spec-acceptance-audit
spec-acceptance-audit:
	@script/spec-acceptance-audit.sh --acceptance $(ACCEPTANCE)
	@script/acceptance-log-audit.sh --strict
	@script/acceptance-plan-pin-check.sh

# requirement-definitions-check fails when a requirement id survives only as a table row.
# REQUIREMENTS.tsv is generated by an extractor that falls back to a table row when no clause
# body defines an id, so a deleted clause body otherwise leaves every gate green.
.PHONY: requirement-definitions-check
requirement-definitions-check:
	@script/check-requirement-definitions.sh

# requirement-definitions-test runs the gate's own fixture cases (V1-2311); before it existed no
# target ran script/check-requirement-definitions_test.sh.
.PHONY: requirement-definitions-test
requirement-definitions-test:
	@script/check-requirement-definitions_test.sh

# TRACE_RANGE=BASE..HEAD checks every commit's rows against the change head (TTG-V0-950); TRACE_RANGE_MERGE=1 first requires HEAD to be a merge (CIN-V0-5841).
.PHONY: traceability-tests-check
traceability-tests-check:
	@$(if $(TRACE_RANGE_MERGE),git rev-parse -q --verify 'HEAD^2^{commit}' >/dev/null || { echo 'traceability-tests-check: HEAD is not a merge commit with both parents present' >&2; exit 2; };) script/check-traceability-tests.sh $(if $(TRACE_RANGE),--range "$(TRACE_RANGE)")

.PHONY: traceability-tests-test
traceability-tests-test:
	@script/check-traceability-tests_test.sh

# decision-numbers-check grandfathers exactly the cross-lineage 0016 pair (decision 0048) and
# fails on any other collision, and fails when docs/decisions/README.md's index is missing a
# tracked decision file's row or cites the same file's row twice (V1-0265).
#
# It also runs analyzer-schema-check, the other numbered identifier concurrent pull requests can
# collide on: two branches that bump corvint-analyzer to the same number with different audit
# digests merge without a textual conflict on the number (V1-1732, IDX-SNAP-V0-061). CI's
# documentation step reaches it through this target until that step names it directly.
.PHONY: decision-numbers-check
decision-numbers-check: analyzer-schema-check
	@script/check-decision-numbers.sh

.PHONY: decision-numbers-test
decision-numbers-test:
	@script/check-decision-numbers_test.sh

# analyzer-schema-check refuses a branch that changed the analyzer pins while keeping a schema
# number origin/main already uses, and notes a changed analyzer input; `script/analyzer-schema.sh
# check --output` also runs the golden output test, and `bump` is the one-command recovery
# (V1-2130, V1-1732, IDX-SNAP-V0-060/061, IDX-SNAP-V0-890/891).
.PHONY: analyzer-schema-check
analyzer-schema-check:
	@script/analyzer-schema.sh check

.PHONY: analyzer-schema-test
analyzer-schema-test:
	@script/analyzer-schema_test.sh

# instruction-conflicts is a local, read-only doctor and never a gate step: it compares AGENTS.md and
# CLAUDE.md with the host files named in INSTRUCTION_HOST_FILES (hook settings, a memory directory,
# global instruction files) and reports CONFLICT, NO_CONFLICT_FOUND or UNKNOWN (V1-0721). Host files
# are not Git-pinned, so its findings are local and uncertain. instruction-conflicts-test runs its
# fixtures, which reproduce the two 2026-10-04 contradictions, and is a gate step.
# INSTRUCTION_HOST_FILES splits on spaces; call the script directly for a path containing one.
# Without it the target gives the repository-layer verdict and reports the host layer NOT_OBSERVED
# (--repository-only, V1-1756).
INSTRUCTION_HOST_FILES ?=
.PHONY: instruction-conflicts
instruction-conflicts:
	@script/check-instruction-conflicts.sh $(if $(strip $(INSTRUCTION_HOST_FILES)),$(addprefix --host ,$(INSTRUCTION_HOST_FILES)),--repository-only)

.PHONY: instruction-conflicts-test
instruction-conflicts-test:
	@script/check-instruction-conflicts_test.sh

# eol-policy-check fails when a tracked path stops reporting `attr/-text` or commits CRLF or
# mixed endings, exempting only the two intentional interop fixtures. Decision 0061 made
# .gitattributes repository-wide `* -text`, so Git normalises nothing and a CRLF-committing
# contributor is not corrected automatically; this is where that drift is caught.
.PHONY: eol-policy-check
eol-policy-check:
	@script/check-eol-policy.sh

.PHONY: eol-policy-test
eol-policy-test:
	@script/check-eol-policy_test.sh

# license-headers-check fails when a tracked non-Markdown file outside the historical records carries a
# former AGPL SPDX identifier, or a non-Markdown file under examples/ lacks
# `SPDX-License-Identifier: Apache-2.0` (decision 0586; LICENSING.md is the authority).
.PHONY: license-headers-check
license-headers-check:
	@script/check-license-headers.sh

.PHONY: license-headers-test
license-headers-test:
	@script/check-license-headers_test.sh

# go-format-check fails when a tracked Go file is not gofmt-clean, using the pinned toolchain's
# gofmt over `git ls-files`, so scratch trees and vendored Go are out of scope. go vet says
# nothing about formatting, which is how an unformatted file sat in the tree unnoticed.
.PHONY: go-format-check
go-format-check:
	@script/check-go-format.sh

.PHONY: go-format-test
go-format-test:
	@script/check-go-format_test.sh

# go-lint runs gosec through golangci-lint at GOLANGCI_LINT_VERSION over the root module's non-test
# code, configured by .golangci.yml, once for the host and once per GO_LINT_PLATFORMS entry, so files
# behind darwin, windows, linux and other-unix build constraints are linted on any host. `./...` skips
# directories whose names start with a dot, so tracked packages under such directories (.github/) are
# passed by path. Its new-from-rev baseline enforces every line changed after the adoption commit and
# leaves the older backlog to surface as those lines change. The pinned module is installed for the
# host rather than run with `go run`, which under a cross GOOS would build a binary this host cannot
# execute; it is built into a scratch directory and renamed into place, so a concurrent run never
# executes a half-written binary.
GOLANGCI_LINT_VERSION := v2.16.0
GO_LINT_PLATFORMS = darwin/arm64 windows/amd64 linux/amd64 linux/arm64 freebsd/amd64
GO_LINT_BIN_DIR = $(CORVINT_GOCACHE)-tools/golangci-lint-$(GOLANGCI_LINT_VERSION)
GO_LINT_ENV = GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local GOWORK=off GOFLAGS=
.PHONY: go-lint-install
# go-lint-install alone lets an offline (GOPROXY=off) job fetch the pinned module in one networked step.
# The binary is renamed into its version-named directory only once fully built, so an existing one is
# reused; `go install mod@version` looks the module up even when it is cached, which GOPROXY=off refuses.
go-lint-install: ## Build the pinned golangci-lint for the host into GO_LINT_BIN_DIR
	@set -e; test -x $(GO_LINT_BIN_DIR)/golangci-lint && exit 0; mkdir -p $(GO_LINT_BIN_DIR); tmp=$$(mktemp -d $(GO_LINT_BIN_DIR)/install.XXXXXX); \
		trap 'rmdir "$$tmp" 2>/dev/null || true' EXIT; \
		$(GO_LINT_ENV) GOOS= GOARCH= GOBIN="$$tmp" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION); \
		mv -f "$$tmp/golangci-lint" $(GO_LINT_BIN_DIR)/golangci-lint
.PHONY: go-lint
go-lint: go-lint-install ## Fail on a gosec finding in Go code changed since the .golangci.yml baseline, on every gated platform
	@set -e; pkgs="./... $$(git ls-files --cached --others --exclude-standard -- '*.go' | grep -E '(^|/)\.' | grep -v '_test\.go$$' | sed -e 's|/[^/]*$$||' -e 's|^|./|' | sort -u)"; \
		rc=0; echo "go-lint: host"; $(GO_LINT_ENV) GOOS= GOARCH= $(GO_LINT_BIN_DIR)/golangci-lint run $$pkgs || rc=1; \
		for p in $(GO_LINT_PLATFORMS); do \
			goos=$${p%/*}; goarch=$${p#*/}; echo "go-lint: GOOS=$$goos GOARCH=$$goarch"; \
			$(GO_LINT_ENV) GOOS=$$goos GOARCH=$$goarch CGO_ENABLED=0 $(GO_LINT_BIN_DIR)/golangci-lint run $$pkgs || rc=1; \
		done; \
		exit $$rc

# line-citations-check fails when a `path:line` citation in docs/specs or docs/agent-memory
# names a missing file, a line past its end, or a blank/bracket-only line. Specs cite a working
# tree and land in the same commit as the code, so this is where stale citations are caught.
# A citation pinned as `path:line@<hex>` also fails when the cited content itself changed;
# `script/check-line-citations.sh --hash <path:line>` prints the anchor to write.
.PHONY: line-citations-check
line-citations-check: ## Check the line citations against the index
	@script/check-line-citations.sh

.PHONY: line-citations-test
line-citations-test:
	@script/check-line-citations_test.sh

# live-test runs the live test tier (AFP-V0-2700, AFP-V0-2701): the tests that call
# testsupport.RequireLiveTier because they read the live repository or build release binaries. Every
# untagged run (go-test, local go test, corvint test) runs them too; only the CI go-product-shard
# test step skips them with CORVINT_SKIP_LIVE_TIER=1 (AFP-V0-2702). This target discovers them and
# runs each package's set with -tags live, for the merge-queue go-live job and batch-precheck, so it
# is not a GATE_STEPS entry (go-test already runs them there). `go run ./tools/live-test-run --list`
# prints the tier.
.PHONY: live-test
live-test:
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/live-test-run -timeout $(GO_TEST_TIMEOUT)

# ci-least-privilege-check fails when any tracked .github/workflows/*.yml workflow-level permissions
# stop being exactly `contents: read` (or a job-level block grants more) without a matching row in
# script/ci-least-privilege-exceptions.tsv, an actions/checkout step stops disabling persisted
# credentials, or any `uses:` reference stops being pinned to a full 40-character commit SHA
# (ARTIFACT-V0-008, docs/specs/release-artifact-integrity-v0.md).
.PHONY: ci-least-privilege-check
ci-least-privilege-check:
	@script/check-ci-least-privilege.sh

.PHONY: ci-least-privilege-test
ci-least-privilege-test:
	@script/check-ci-least-privilege_test.sh

# compatibility-table regenerates docs/COMPATIBILITY.md, the 1.x compatibility promise, from
# tools/compatibility-table/surfaces.json. compatibility-check fails, naming the row, when the page
# differs from the generated one, a stable row names a contract test that does not exist, a row's
# stability does not follow from its class and tests, or the list holds a surface CMP-V1-003 and
# CMP-V1-005 do not name or misses one they do (docs/specs/compatibility-promise-v1.md).
.PHONY: compatibility-table
compatibility-table: ## Regenerate docs/COMPATIBILITY.md from tools/compatibility-table/surfaces.json
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/compatibility-table --write

.PHONY: compatibility-check
compatibility-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/compatibility-table >/dev/null

# rcf-qualify is the owner's RCF-V1-008 docs-search qualification from a clean clone (V1-5689,
# docs/RELEASE-RUNBOOK.md): it checks out the pinned repositories and builds their corpus artifacts
# under RCF_QUALIFY_DIR, a new or empty directory outside this checkout or one an earlier run made
# (anything else is refused unchanged), then asks every pinned query and writes
# RCF_QUALIFY_DIR/report.json. It needs the network on a first run and is not a gate step.
RCF_QUALIFY_TEST = HEAVY_REMOTE=0 HEAVY_LOCAL_REASON='the qualification reads and writes RCF_QUALIFY_DIR on this host' $(DOC_GATE_GO_TEST) -v
.PHONY: rcf-qualify
rcf-qualify: ## Run the owner's docs-search qualification in RCF_QUALIFY_DIR (network, not a gate step)
	@case "$(RCF_QUALIFY_DIR)" in /*) ;; *) echo "usage: make rcf-qualify RCF_QUALIFY_DIR=/abs/dir (outside this checkout)" >&2; exit 2 ;; esac
	@CORVINT_RCF_PREPARE="$(RCF_QUALIFY_DIR)" $(RCF_QUALIFY_TEST) -run '^TestRCFV1008Prepare$$' ./cmd/corvint-docs
	@CORVINT_RCF_QUALIFY="$(RCF_QUALIFY_DIR)/config.json" $(RCF_QUALIFY_TEST) -run '^TestRCFV1008Qualification$$' ./cmd/corvint-docs

# spec-toolchain-conformance installs the OpenSpec and Spec Kit releases pinned in
# interop/spec-toolchains/versions.json with checksum verification, runs their validators, and
# asserts that Corvint's derived obligations equal upstream's own view (STA-V0-011,
# docs/specs/spec-toolchain-adapters-v0.md). It needs the npm registry, GitHub and PyPI, so it is
# not a gate step: the path-filtered spec-toolchain-conformance workflow runs it.
.PHONY: spec-toolchain-conformance
spec-toolchain-conformance:
	@script/spec-toolchain-conformance.sh

# spec-toolchain-latest-test checks script/spec-toolchain-latest.sh (STA-V0-012) offline against
# recorded registry answers; the script itself is operator-run and needs the network. Like
# spec-toolchain-conformance it is not a gate step (so not a shell-test prerequisite either): the
# spec-toolchain-conformance workflow runs it.
.PHONY: spec-toolchain-latest-test
spec-toolchain-latest-test:
	@script/spec-toolchain-latest_test.sh

# unbounded-readers-check fails unless the test packages selected on every change are exactly
# the units recorded in .corvint/unbounded-readers.json (AFP-V0-025,
# docs/specs/affected-plan-v0.md).
.PHONY: unbounded-readers-check
unbounded-readers-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/unbounded-readers >/dev/null

# test-read-scopes-check fails, naming the package and path, when a test file of a package declared
# in .corvint/test-read-scopes.json carries a literal naming a tracked repository path outside that
# package's entries, which the confined CI shard would deny (AFP-V0-051, docs/specs/affected-plan-v0.md).
.PHONY: test-read-scopes-check
test-read-scopes-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/test-read-scopes-check >/dev/null

# declaration-compat-check fails, naming the file, position, member and pin, when a closed-shape
# .corvint planner declaration holds a member the same file lacks at a CI planner pin in
# .github/workflows/ci.yml, which that planner would refuse (AFP-V0-710, docs/specs/affected-plan-v0.md).
.PHONY: declaration-compat-check
declaration-compat-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/declaration-compat-check >/dev/null

# test-commands-check reads this Makefile's text (not make's output) and fails unless the go-test
# rule is exactly `go-test:` + `go run ./tools/test-commands-run` (the runner of the declaration
# .github/cishards/test-commands.json), no line here or in an included file sets SHELL,
# .SHELLFLAGS or MAKEFLAGS or defines a target- or pattern-specific variable that could reach
# go-test, every declared language command that names a make target exists, and no GATE_STEPS
# recipe runs a suite of a language declared none (STR-V0-006, docs/specs/session-test-runner-v0.md).
.PHONY: test-commands-check
test-commands-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/test-commands-check >/dev/null

# capabilities-check fails when docs/CAPABILITIES.md or the README capability table drifts from the
# commands and cmd/ binaries in the code (CAP-V0-003, docs/specs/capability-catalog-v0.md).
# go test ./tools/capabilities-check runs the same check, so it is not a separate GATE_STEPS step.
# It is a doc gate (ASD-V0-846, V1-2432), so a new command or binary without a catalog row
# fails make doc-gates and batch-precheck before push, not only the full go test sweep in CI.
.PHONY: capabilities-check
capabilities-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/capabilities-check

# mcp-server-doc regenerates docs/MCP-SERVER.md from the MCP tool table in
# internal/capcatalog/mcp.go; mcp-server-doc-check, a doc gate, fails when the
# file differs from the generator output (MTT-V1-002).
.PHONY: mcp-server-doc
mcp-server-doc:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/mcp-server-doc

.PHONY: mcp-server-doc-check
mcp-server-doc-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/mcp-server-doc -check

# capability-catalog regenerates internal/capcatalog/catalog.json from the binary's own
# `corvint help --json`, and the command-tree snapshots under internal/capcatalog/trees from each
# binary's own `help --tree` / `help --json`; capability-catalog-check fails when a snapshot, the
# shipped agent guide or any node's help drifts from the code (CAP-V0-019, CAP-V0-040 to CAP-V0-048,
# docs/specs/capability-catalog-v0.md).
.PHONY: capability-catalog
# Each snapshot is generated into <file>.tmp and renamed onto <file> only when the generator
# succeeded, so a failed go run (ENOSPC, a compile error) leaves the committed snapshot
# byte-identical and the target exits nonzero (ASD-V0-918). CAPCATALOG_RUN is overridable so
# script/capability-catalog_test.sh can stand in a failing generator.
CAPCATALOG_RUN ?= GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run
capcatalog_write = mkdir -p $(dir $(2)) && $(CAPCATALOG_RUN) $(1) > $(2).tmp || { rm -f $(2).tmp; exit 1; }; mv -f $(2).tmp $(2)
capability-catalog: ## Regenerate the capability catalog after help usage changes
	$(call capcatalog_write,./tools/linecov help --json,tools/linecov/command-tree.json)
	$(call capcatalog_write,./cmd/corvint help --tree,internal/capcatalog/trees/corvint.json)
	$(call capcatalog_write,./cmd/corvint-docs help --json,internal/capcatalog/trees/corvint-docs.json)
	$(call capcatalog_write,./cmd/corvint-go-test-provider help --json,internal/capcatalog/trees/corvint-go-test-provider.json)
	$(call capcatalog_write,./cmd/corvint-js-test-provider help --json,internal/capcatalog/trees/corvint-js-test-provider.json)
	$(call capcatalog_write,./cmd/corvint-ruby-test-provider help --json,internal/capcatalog/trees/corvint-ruby-test-provider.json)
	$(call capcatalog_write,./cmd/corvint-update help --json,internal/capcatalog/trees/corvint-update.json)
	$(CAPCATALOG_RUN) ./tools/cli-discovery-gen
	$(call capcatalog_write,./cmd/corvint help --json,internal/capcatalog/catalog.json)
	$(CAPCATALOG_RUN) ./tools/cli-discovery-gen --docs

.PHONY: capability-catalog-test
capability-catalog-test:
	@script/capability-catalog_test.sh

.PHONY: capability-catalog-check
capability-catalog-check:
	$(GO_TEST_COMMAND) -run '^TestCAPV0(015|016|017|018|019|020|021|022|023|024|025|026|027|028|029|030|031|032|04[0-9])' ./cmd/corvint ./internal/capcatalog ./internal/clitree ./tools/capabilities-check

# host-package-versions-check fails when a host package manifest's version field (AHI-020,
# docs/specs/agent-harness-integration-v0.md) was last bumped in a commit older than the last
# commit that changed any other shipped file in that package. AHI-240: it also verifies that every
# version location of every package agrees, so a manifest-only bump fails here.
.PHONY: host-package-versions-check
host-package-versions-check:
	@script/check-host-package-versions.sh
	@script/host-package-version.sh verify >/dev/null

.PHONY: host-package-versions-test
host-package-versions-test:
	@script/check-host-package-versions_test.sh
	@script/host-package-version_test.sh

# documentation-paths regenerates .corvint/documentation-paths.json (the AFP-V0-160 declaration)
# from the staged top-level docs/*.md files; documentation-paths-check, a doc gate, refuses a
# stale one (ASD-V0-105, V1-3174).
# line-citations-selects names the pinned line citations into files changed since BASE, so a lane
# knows its change needs make line-citations-check (DCG-V0-921, V1-3323).
.PHONY: line-citations-selects
line-citations-selects:
	@test -n "$(BASE)" || { echo "usage: make line-citations-selects BASE=<rev>" >&2; exit 2; }
	@script/check-line-citations.sh --selects '$(BASE)'

.PHONY: documentation-paths
documentation-paths:
	@script/gen-documentation-paths.sh

.PHONY: documentation-paths-check
documentation-paths-check:
	@script/gen-documentation-paths.sh --check

.PHONY: documentation-paths-test
documentation-paths-test:
	@script/gen-documentation-paths_test.sh

# ASD-V0-750 (V1-3812): no Bash 4+ construct in a tracked shell script, since macOS /bin/bash is
# 3.2 and the Linux lane hosts run Bash 5. A doc gate, so CI and batch-precheck both run it.
.PHONY: bash32-check
bash32-check:
	@script/check-bash32.sh

.PHONY: bash32-test
bash32-test:
	@script/check-bash32_test.sh


# ASD-V0-582 (V1-3364): no binary blob outside a declared fixture path, and every tools/ main's
# root build output ignored. A doc gate, so CI and batch-precheck both run it.
.PHONY: binary-blobs-check
binary-blobs-check:
	@script/check-binary-blobs.sh

# ASD-V0-584 (V1-3374): a legal-file edit without its release-artifact manifest repin fails in
# doc-gates, before bind and seal, not only in batch-precheck.
.PHONY: legal-file-pins-check
legal-file-pins-check:
	@script/check-legal-file-pins.sh

# ASD-V0-583 (V1-3373): a Go file calling syscall.Mkfifo must exclude solaris and illumos.
.PHONY: mkfifo-build-tags-check
mkfifo-build-tags-check:
	@script/check-mkfifo-build-tags.sh

.PHONY: fixed-tmp-paths-check
fixed-tmp-paths-check:
	@script/check-fixed-tmp-paths.sh

# LVT-V0-006 (V1-4252): fixture tests of the two scans, including that each reads its files in one
# git batch, so its git spawn count does not grow with the number of files.
.PHONY: mkfifo-build-tags-test
.PHONY: fixed-tmp-paths-test
mkfifo-build-tags-test:
	@script/check-mkfifo-build-tags_test.sh

fixed-tmp-paths-test:
	@script/check-fixed-tmp-paths_test.sh

# ASD-V0-2370 (V1-4352): no tracked .bak or .orig leftover. A doc gate, so CI and batch-precheck
# both run it, and a static fail-fast gate of batch-precheck.
.PHONY: stray-backups-check
stray-backups-check:
	@script/check-stray-backups.sh

.PHONY: stray-backups-test
stray-backups-test:
	@script/check-stray-backups_test.sh

# ASD-V0-929 (V1-2587): a test file must write an executable it runs through execfile.WriteFile
# (Tasks: fixture.WriteExecutable), never os.WriteFile, which a forking parallel test can hold open.
.PHONY: test-exec-writes-check
test-exec-writes-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/test-exec-writes-check

# ASD-V0-2476 (V1-4511): a walk callback returns SkipDir only for a directory entry.
.PHONY: walk-skipdir-check
walk-skipdir-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/walk-skipdir-check

# AHI-173: bump every version location of one host package together (VERSION defaults to the next
# patch), or verify that every package's locations agree.
.PHONY: host-package-version-bump
host-package-version-bump:
	@test -n "$(PKG)" || { echo 'usage: make host-package-version-bump PKG=<package> [VERSION=X.Y.Z]' >&2; exit 2; }
	@script/host-package-version.sh bump $(PKG) $(VERSION)

.PHONY: host-package-version-verify
host-package-version-verify:
	@script/host-package-version.sh verify $(PKG)

.PHONY: release-checklist-test
release-checklist-test:
	@script/release-checklist_test.sh

# PRS-V1-1900 (V1-0374): the Release gates linux-core job binds its rebuilt archives to the
# dispatched candidate's SHA256SUMS digest with script/release-candidate-bytes.sh.
.PHONY: release-candidate-bytes-test
release-candidate-bytes-test:
	@script/release-candidate-bytes_test.sh

# release-binaries-check validates tools/release-binary/binaries.json, the per-binary release
# catalog (ARTIFACT-BIN-V0-001, -520, V1-5236): every cmd/ executable classified once as product,
# support or withheld, each entry citing its decision, version sets declared. It builds nothing.
.PHONY: release-binaries-check
release-binaries-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/release-binary check

# release-binary builds one product binary for every release target from a clean HEAD into
# RELEASE_OUT, with its archives, checksums and release entry (ARTIFACT-BIN-V0-002). It never
# tags, publishes or opens a network connection. Example:
#   make release-binary RELEASE_BINARY=corvint-docs RELEASE_VERSION=1.0.1 RELEASE_OUT=/tmp/rel
# RELEASE_HOST_ONLY=1 builds only the host target for a local dry run.
.PHONY: release-binary
release-binary: go-version
	@test -n "$(RELEASE_BINARY)" && test -n "$(RELEASE_VERSION)" && test -n "$(RELEASE_OUT)" || { echo "release-binary: pass RELEASE_BINARY=<name> RELEASE_VERSION=<X.Y.Z> RELEASE_OUT=<dir>" >&2; exit 2; }
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/release-binary build --binary "$(RELEASE_BINARY)" --version "$(RELEASE_VERSION)" --output "$(RELEASE_OUT)" $(if $(RELEASE_HOST_ONLY),--host-only)

# release-manifest merges RELEASE_OUT's release entries over the previous release manifest in
# RELEASE_BASE (optional) and refuses undeclared version skew (ARTIFACT-BIN-V0-003, -004).
# RELEASE_DECLARE_SKEW="core=reason" records a knowing skew.
.PHONY: release-manifest
release-manifest: go-version
	@test -n "$(RELEASE_OUT)" || { echo "release-manifest: pass RELEASE_OUT=<dir> [RELEASE_BASE=<release-manifest.json>] [RELEASE_DECLARE_SKEW=SET=REASON]" >&2; exit 2; }
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/release-binary manifest --output "$(RELEASE_OUT)" $(if $(RELEASE_BASE),--base "$(RELEASE_BASE)") $(if $(RELEASE_DECLARE_SKEW),--declare-skew "$(RELEASE_DECLARE_SKEW)")

# release-tag runs one release tag end to end into the absent or empty RELEASE_OUT: it selects
# the tag's binaries (vX.Y.Z, SET/vX.Y.Z or NAME/vX.Y.Z), builds each of them and no other, merges
# the release manifest over RELEASE_BASE (optional) and rechecks the output (ARTIFACT-BIN-V0-523,
# -524). A tag that builds corvint also needs RELEASE_CORE_GATE=<gate output dir at the same
# commit> (ARTIFACT-BIN-V0-525). It never tags, publishes or opens a network connection. Example:
#   make release-tag RELEASE_TAG=corvint-docs/v1.0.1 RELEASE_OUT=/tmp/rel-docs RELEASE_BASE=prev/release-manifest.json
.PHONY: release-tag
release-tag: go-version
	@test -n "$(RELEASE_TAG)" && test -n "$(RELEASE_OUT)" || { echo "release-tag: pass RELEASE_TAG=<tag> RELEASE_OUT=<dir> [RELEASE_BASE=<release-manifest.json>] [RELEASE_DECLARE_SKEW=SET=REASON] [RELEASE_CORE_GATE=<gate-dir>]" >&2; exit 2; }
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/release-binary release --tag "$(RELEASE_TAG)" --output "$(RELEASE_OUT)" $(if $(RELEASE_BASE),--base "$(RELEASE_BASE)") $(if $(RELEASE_DECLARE_SKEW),--declare-skew "$(RELEASE_DECLARE_SKEW)") $(if $(RELEASE_CORE_GATE),--core-gate "$(RELEASE_CORE_GATE)")

# tasks-integration-check compares every corvint-tasks command that tracked documentation, examples,
# integrations, skills, scripts and code start with the vendored supported-command list
# (TIN-V1-013).
.PHONY: tasks-integration-check
tasks-integration-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/tasks-contract callers

# tasks-pin-check compares the vendored contract files with the corvint-tasks commit that
# tools/tasks-contract/contract/pin.json names (TIN-V1-004). It reads a local checkout and opens no
# network connection. When the checkout does not hold that commit it prints NOT_RUN and fails. Example:
#   make tasks-pin-check TASKS_REPO=../corvint-tasks
.PHONY: tasks-pin-check
tasks-pin-check:
	@test -n "$(TASKS_REPO)" || { echo "tasks-pin-check: pass TASKS_REPO=<checkout of corvint-tasks>" >&2; exit 2; }
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/tasks-contract pin --tasks-repo "$(TASKS_REPO)"

# tasks-release-check refuses a Corvint release candidate without a passing corvint-tasks
# conformance record at the paired tag (TIN-V1-001 to 003). Run it before signing, in a checkout of
# the candidate's commit. No build or gate runs it. It reads local files and Git objects only. Example:
#   make tasks-release-check RELEASE_OUT=/tmp/rel TASKS_REPO=../corvint-tasks TASKS_RECORD=/tmp/record.json
.PHONY: tasks-release-check
tasks-release-check: go-version
	@test -n "$(RELEASE_OUT)" && test -n "$(TASKS_REPO)" && test -n "$(TASKS_RECORD)" || { echo "tasks-release-check: pass RELEASE_OUT=<dir> TASKS_REPO=<checkout of corvint-tasks> TASKS_RECORD=<conformance record>" >&2; exit 2; }
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/tasks-contract release-check --manifest "$(RELEASE_OUT)/release-manifest.json" --record "$(TASKS_RECORD)" --tasks-repo "$(TASKS_REPO)"

# no-python-runtime-dependency-test is the GOC-V0-008 falsifying assertion: no build, test, hook or
# packaging path names a Python interpreter.
.PHONY: no-python-runtime-dependency-test
no-python-runtime-dependency-test:
	@script/no-python-runtime-dependency_test.sh

# GOC-V0-010: the full-gate receipt is cleared before the first gate step and recorded only after the
# last one passed, bound to HEAD and the archive witness this run recorded.
.PHONY: gate-receipt-clear
gate-receipt-clear:
	@script/gate-receipt clear

.PHONY: gate-receipt-test
gate-receipt-test:
	@script/gate-receipt_test.sh

# The three optional artifact wrappers are not gate members; their tests drive each wrapper
# with a stub `go` (OACS-V0).
.PHONY: analyzer-python-offline-build-test
analyzer-python-offline-build-test:
	@script/check-analyzer-python-offline-build_test.sh

.PHONY: analyzer-python-ratchets-test
analyzer-python-ratchets-test:
	@script/check-analyzer-python-ratchets_test.sh

.PHONY: release-artifact-reproducibility-test
release-artifact-reproducibility-test:
	@script/check-release-artifact-reproducibility_test.sh

# error-code-ownership-check fails when an emitted kebab-case code in tracked non-test Go under
# cmd/ and internal/ is named by no docs/specs/*.md and is not in
# script/error-code-ownership.allowlist, or when a listed code has since been owned or retired, so
# the list only shrinks (ECO-V0, docs/specs/error-code-ownership-gate-v0.md).
# flow-guide-check fails when the lane flow guide (docs/LANE-ORCHESTRATION.md section 13) or the
# corvint-lane-flow skill names a command, flag, Makefile rule, script or refusal code that does not
# exist, or when a gated refusal names no recovery and is not listed in
# tools/flow-guide-check/unhinted-refusals.tsv, a list that only shrinks (ASD-V0-996, ASD-V0-997).
# `go run ./tools/flow-guide-check --audit` prints the refusal audit counts (ASD-V0-998).
# ASD-V0-573 (V1-3461): a tracked text file with a line over 4096 bytes must sit under a glob in
# .corvint/agent-grep-exclude, which script/agent-grep.sh keeps out of agent searches, or be listed
# in .corvint/long-line-allow.
# ASD-V0-576 (V1-3390): changed-checks runs line-citations-check, unbounded-readers-check and
# test-read-scopes-check only when the diff from BASE reaches their inputs, so a lane sees them
# while it iterates instead of at closeout. AGENTS.md's Verify section declares it, so
# `corvint affected` lists it.
.PHONY: changed-checks
changed-checks:
	@test -n "$(DOGFOOD_BASE)" || { echo "changed-checks: $(DOGFOOD_BASE_REFUSAL)" >&2; exit 2; }
	@script/changed-checks.sh "$(DOGFOOD_BASE)"

.PHONY: long-lines-check
long-lines-check:
	@script/long-lines-check.sh

# ASD-V0-574 (V1-2178): no tracked Python signal handler raises InterruptedError, which the code
# around an interrupted call can catch and retry; handlers raise SystemExit or KeyboardInterrupt.
.PHONY: py-signal-lint
py-signal-lint:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/py-signal-lint

.PHONY: flow-guide-check
flow-guide-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/flow-guide-check

# OSC-V1-011 (V1-5399): the Go check of the OpenSpec change folders, their propose, apply and archive
# stages, the one OpenSpec root and the spec Health: lines (docs/specs/openspec-check-v1.md). It needs
# full history: a shallow clone refuses with history-unavailable. OPENSPEC_BASE=<rev> also checks the
# commits of <rev>..HEAD that opt in to a change (OSC-V1-003, OSC-V1-004), which otherwise report
# NOT_RUN; a finding listed in tools/openspec-check/baseline.txt is reported only, and that file
# only shrinks.
.PHONY: openspec-check
openspec-check:
	@GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/openspec-check $(if $(OPENSPEC_BASE),--base "$(OPENSPEC_BASE)")

# OSC-V1-012 (V1-5399): openspec validate --all from docs/specs at the one pinned version of
# @fission-ai/openspec, telemetry off. A folder that fails validation fails the target; --strict
# warnings are printed and fail nothing. Without the command, or at another version, it prints
# NOT_RUN and exits 0 locally and fails in CI (CI=true). The pin moves only in a commit that shows
# openspec validate --all passing at the new version. No product binary calls the command.
OPENSPEC_VERSION := 1.17.0
.PHONY: openspec-validate
openspec-validate: ## Run openspec validate --all at the pinned OpenSpec version (NOT_RUN locally without it)
	@script/openspec-validate.sh "$(OPENSPEC_VERSION)"

# OSC-V1-011: the focused-docs release gate's checks (.github/workflows/release-gates.yml and the
# Tasks gate of the same name) plus openspec-check, for that gate to call as one target.
.PHONY: focused-docs
focused-docs: ## Run the focused-docs gate checks, including openspec-check
	@$(MAKE) --no-print-directory spec-requirements-check requirement-definitions-check traceability-tests-check decision-numbers-check line-citations-check openspec-check

.PHONY: error-code-ownership-check
error-code-ownership-check:
	@script/check-error-code-ownership.sh

.PHONY: error-code-ownership-test
error-code-ownership-test:
	@script/check-error-code-ownership_test.sh

# use-case-receipts-check fails, naming each receipt to repin, when a subject pinned by a receipt
# under conformance/use-cases-v0/receipts/ changed (V1-0268); script/repin-use-case-receipts.sh
# without --check does the repin.
.PHONY: use-case-receipts-check
use-case-receipts-check:
	@script/repin-use-case-receipts.sh --check

.PHONY: use-case-receipts-test
use-case-receipts-test:
	@script/repin-use-case-receipts_test.sh

# goos-filenames-check fails when a Go file under cmd/ or internal/ has a GOOS/GOARCH filename
# suffix outside darwin/linux/windows/amd64/arm64 (`foo_js.go` builds only for GOOS=js) and is
# not in script/goos-filename-allowlist.txt (ASD-V0-020, V1-1910).
.PHONY: goos-filenames-check
goos-filenames-check:
	@script/check-goos-filenames.sh

.PHONY: goos-filenames-test
goos-filenames-test:
	@script/check-goos-filenames_test.sh

# windows-main-check fails, in seconds and before `make windows-vet`, when a package main builds
# for GOOS=windows but no file selected there declares func main, as an untagged help.go beside
# a `//go:build darwin || linux` main.go does (ASD-V0-974, V1-3782). It lists packages only.
.PHONY: windows-main-check
windows-main-check:
	@script/check-windows-main.sh . && script/check-windows-main.sh interop/cem01-go

.PHONY: windows-main-test
windows-main-test:
	@script/check-windows-main_test.sh

# go-cache-trim bounds the Go build caches and removes stale go-build* work directories; it is a
# dry run unless APPLY=1 (ASD-V0-021, V1-0360). Extra options go in GO_CACHE_TRIM_ARGS.
.PHONY: go-cache-trim
go-cache-trim:
	@script/go-cache-trim.sh $(if $(filter 1,$(APPLY)),--apply) $(GO_CACHE_TRIM_ARGS)

.PHONY: go-cache-trim-test
go-cache-trim-test:
	@script/go-cache-trim_test.sh

# scratch-sweep prunes worktree registrations whose directory is gone and removes closed-session
# scratch older than 24 h, archiving unfinished Git work first; dry run unless APPLY=1 (ASD-V0-022,
# V1-1978). Pass --root/--repo/--keep/--archive in SCRATCH_SWEEP_ARGS.
.PHONY: scratch-sweep
scratch-sweep:
	@script/scratch-sweep.sh $(if $(filter 1,$(APPLY)),--apply) $(SCRATCH_SWEEP_ARGS)

.PHONY: scratch-sweep-test
scratch-sweep-test:
	@script/scratch-sweep_test.sh

# DCG-V0-801: make repin defaults its base to origin/main.
.PHONY: repin-test
repin-test:
	@script/repin_test.sh

# DCW-V0-811: the grep -P stand-in the shell tests use on a host without ripgrep.
.PHONY: rg-fallback-test
rg-fallback-test:
	@script/test-rg-fallback_test.sh

# pre-push-windows-vet-test pushes through script/pre-push-windows-vet.sh, the installable Git
# pre-push hook that runs make windows-vet when Go inputs change (ASD-V0-023, V1-1725).
.PHONY: pre-push-windows-vet-test
pre-push-windows-vet-test:
	@script/pre-push-windows-vet_test.sh

# batch-precheck runs, in a few minutes, every generated-artifact drift, catalog and import-direction
# check batch CI runs: the doc-gates steps it derives from ci.yml, after the mechanical repins; gofmt;
# the capability catalog; and the cross-lane drift tests as one offloaded go test. Independent steps
# run in parallel and it prints a PASS/FAIL table with per-step seconds; a full pass on a clean,
# unmoved checkout writes a receipt bound to HEAD (ASD-V0-029, V1-2551; ASD-V0-034 to 036,
# V1-2899/V1-2900). batch-regen regenerates every derived file in one commit (ASD-V0-033), and
# batch-push-check, run before `git push` of a claude/batch-* branch, refuses unless the receipt
# names REV (default HEAD; ASD-V0-035).
# With BASE=<sha> from the command line or environment, a failure the base already shows prints as
# a base-present WARN and only introduced ones fail (ASD-V0-032, V1-2895). A step whose command,
# environment and declared inputs are unchanged since a ledger pass prints REUSE instead of rerunning
# (ASD-V0-042, V1-2985; CORVINT_GATE_LEDGER=off reruns every step).
# batch-review-packet BASE=<sha> [HEAD=<rev>] prints the bounded, read-only batch reviewer input for
# the checked-out merged range: the reviewed revision, lane overlap and corvint impact
# (ASD-V0-043, V1-2986).
# ASD-V0-1991: public batch entry points clear inherited lane-closeout authority. Only the two
# closeout recipes below opt in inline, invoking the script directly rather than this target.
.PHONY: batch-precheck
batch-precheck:
	@BATCH_PRECHECK_LANE_CLOSEOUT=0 $(HEAVY_ADMIT) script/batch-precheck.sh $(if $(DOGFOOD_BASE),--base '$(DOGFOOD_BASE)')

.PHONY: batch-regen
batch-regen:
	@script/batch-regen.sh

.PHONY: batch-push-check
batch-push-check:
	@BATCH_PRECHECK_LANE_CLOSEOUT=0 script/batch-precheck.sh --verify-receipt $(or $(REV),HEAD)

# batch-assemble BRANCHES='claude/lane-a claude/lane-b' [DISPOSITIONS=FILE] merges lanes sealed at
# their own base into the checked-out batch branch in one pass, with batch-check's attribute-free
# derivation (ASD-V0-785..786, NEW-D1; docs/LANE-ORCHESTRATION.md section 16).
.PHONY: batch-assemble
batch-assemble:
	@test -n "$(BRANCHES)" || { echo "BRANCHES is required: make batch-assemble BRANCHES='claude/lane-a claude/lane-b'" >&2; exit 2; }
	@script/batch-assemble.sh $(if $(DISPOSITIONS),--dispositions '$(DISPOSITIONS)') $(BRANCHES)

.PHONY: batch-assemble-test
batch-assemble-test:
	@script/batch-assemble_test.sh

.PHONY: adopter-ci-advisory-test
adopter-ci-advisory-test:
	@script/adopter-ci-advisory_test.sh

.PHONY: batch-precheck-test
batch-precheck-test:
	@script/batch-precheck_test.sh

# ai-coauthor-trailers-check DOGFOOD_BASE=<sha> refuses, naming each commit, when base..HEAD has a
# Co-authored-by trailer for an AI agent; make batch-precheck runs the script as a step. script/check-ai-coauthor-trailers.sh --install-hook refuses one before the commit
# exists (ASD-V0-560, V1-3227).
# CIN-V0-006: the doc-gates job of ci.yml runs it on a pull request with BASE_SHA set to the pull
# request's base. A pull request without BASE_SHA fails; any other CI run without BASE_SHA (a
# merge-queue run or a push) or a tree without the check script says so and passes. With
# DOGFOOD_BASE set it checks DOGFOOD_BASE..HEAD; batch-precheck calls the script directly.
# V1-5621: author/committer identities use the same guard; the PR event supplies its exact head.
.PHONY: ai-coauthor-trailers-check
ai-coauthor-trailers-check:
	@if [ -n "$(DOGFOOD_BASE)" ]; then \
	  script/check-ai-coauthor-trailers.sh $(if $(DOGFOOD_BASE),'$(DOGFOOD_BASE)'); \
	elif [ -z "$${BASE_SHA-}" ] && [ "$${GITHUB_EVENT_NAME-}" = pull_request ]; then \
	  echo 'CIN-V0-006: a pull request run has no BASE_SHA; the trailer check cannot run' >&2; exit 1; \
	elif [ -z "$${BASE_SHA-}" ]; then \
	  echo 'CIN-V0-006: no BASE_SHA (not a pull request); the trailer check is skipped.'; \
	elif [ ! -f script/check-ai-coauthor-trailers.sh ]; then \
	  echo 'CIN-V0-006: this tree has no script/check-ai-coauthor-trailers.sh; the trailer check is skipped.'; \
	else head=HEAD; \
	  if [ "$${GITHUB_EVENT_NAME-}" = pull_request ] && [ -n "$${GITHUB_EVENT_PATH-}" ]; then \
	    head=$$(jq -er '.pull_request.head.sha | select(type == "string" and test("^[0-9a-f]{40}$$"))' "$$GITHUB_EVENT_PATH") || { \
	      echo 'CIN-V0-006: cannot read the pull request head SHA; the identity and trailer check cannot run' >&2; exit 1; }; \
	  fi; \
	  bash script/check-ai-coauthor-trailers.sh "$$BASE_SHA" "$$head"; fi

# selection-baseline-check (V1-2892) builds this tree's corvint and gate-affected-select, replays them
# over the fixed change set benchmarks/selection-baseline/changes.json (merged lane changes and the
# merged-branch commits whose CI failed) and fails when CI would narrow fewer merged changes than the
# recorded floor or a narrowed selection misses a package that failed in CI. It needs full history.
# SELECTION_BASELINE_OUT=FILE also writes the results JSON. Without it the binaries build with
# -trimpath -buildvcs=false, so identical Go inputs give identical bytes in any worktree and each
# change's recorded result is reused across runs (ASC-V0-778); with it they keep the commit stamp
# that the results' planner field names.
# Explicit BASE (or SELECTION_BASELINE_BASE), else the immutable CI event base,
# admits a skip only for a diff disjoint from compilation and reader inputs.
# Without SELECTION_BASELINE_OUT the same replay also asserts AFP-V0-9501's root-Go parity, so
# doc-gates replays the corpus once rather than twice concurrently (AFP-V0-9498).
.PHONY: selection-baseline-check
selection-baseline-check: ## Check the test-selection baseline
	@if [ "$${CORVINT_CI_CADENCE-}" = DEFER ]; then echo 'selection-baseline-check: NOT_RUN under CI cadence DEFER (CIN-V0-4753); the nightly release gates run it.'; exit 0; fi; \
	d=$$(mktemp -d) && trap 'rm -rf "$$d"' EXIT && \
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go build $(if $(SELECTION_BASELINE_OUT),,-trimpath -buildvcs=false) -o "$$d/selection-baseline" ./tools/selection-baseline && \
	decision=$$(GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local SELECTION_BASELINE_INPUTS_BASE='$(if $(SELECTION_BASELINE_BASE),$(SELECTION_BASELINE_BASE),$(if $(filter command line environment,$(origin BASE)),$(BASE)))' "$$d/selection-baseline") && \
	case "$$decision" in 'skip '*) echo "selection-baseline-check skipped: $${decision#skip }"; exit 0 ;; \
	*) echo "selection-baseline-check runs: $${decision#run }" ;; esac && \
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go build $(if $(SELECTION_BASELINE_OUT),,-trimpath -buildvcs=false) -o "$$d/" ./cmd/corvint ./tools/gate-affected-select && \
	$(if $(SELECTION_BASELINE_OUT),,SELECTION_CONTRACT_CHECK=1 )"$$d/selection-baseline" --check --corvint "$$d/corvint" --selector "$$d/gate-affected-select" $(if $(SELECTION_BASELINE_OUT),--out '$(SELECTION_BASELINE_OUT)')

.PHONY: selection-contract-check
selection-contract-check: ## Replay CI and local root-Go package parity (AFP-V0-9501)
	@$(HEAVY_ADMIT) env GOCACHE=$(CORVINT_GOCACHE) SELECTION_BASELINE_INPUTS_BASE='$(if $(SELECTION_BASELINE_BASE),$(SELECTION_BASELINE_BASE),$(if $(filter command line environment,$(origin BASE)),$(BASE)))' script/selection-contract-check.sh

# shell-test-affected runs only the shell-test steps the affected plan of BASE..worktree selects
# (AFP-V0-2401, V1-3489): it builds corvint and tools/shell-test-select from this checkout, plans
# with `corvint affected --base BASE` and runs the printed steps with --keep-going. A plan that
# cannot narrow them (unreadable, a dirty Makefile, an unknown outside the shell allowlist) runs
# every step and says why. Example: make shell-test-affected BASE=$$(git merge-base HEAD origin/main)
.PHONY: shell-test-affected
shell-test-affected: go-version ## Run the shell-test steps the affected plan selects (BASE=sha)
	@test -n "$(BASE)" || { echo "usage: make shell-test-affected BASE=FULL_SHA" >&2; exit 2; }
	@d=$$(mktemp -d) && trap 'rm -rf "$$d"' EXIT && \
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go build -o "$$d/" ./cmd/corvint ./tools/shell-test-select && \
	{ "$$d/corvint" affected --base "$(BASE)" > "$$d/plan.json" 2> "$$d/plan.err" || echo "shell-test-affected: corvint affected exited $$? ($$(head -c 200 "$$d/plan.err"))" >&2; } && \
	targets=$$("$$d/shell-test-select" --plan "$$d/plan.json" --makefile Makefile) && \
	if [ -n "$$targets" ]; then $(MAKE) --no-print-directory --keep-going $$targets; else echo "shell-test-affected: no shell-test step selected"; fi

.PHONY: ai-coauthor-trailers-test
ai-coauthor-trailers-test:
	@script/check-ai-coauthor-trailers_test.sh

.PHONY: batch-review-packet
batch-review-packet:
	@test -n "$(DOGFOOD_BASE)" || { echo "$(DOGFOOD_BASE_REFUSAL)" >&2; exit 2; }
	@script/batch-review-packet.sh '$(DOGFOOD_BASE)' '$(or $(HEAD),HEAD)'

# diagnostic-coverage-check fails when a diagnostic.Refusal literal lacks a subject, a registered
# fix list or terminal reason, when Go that imports internal/diagnostic parses a refusal message,
# or when the covered-site count differs from script/diagnostic-coverage.count (DRC-V0-011/012).
.PHONY: diagnostic-coverage-check
diagnostic-coverage-check:
	@script/check-diagnostic-coverage.sh

.PHONY: install-lifecycle-test
install-lifecycle-test:
	@script/check-install-lifecycle_test.sh
	@script/select-previous-release_test.sh
	@script/core-n1-source_test.sh
	@script/core-n1-replay-default_test.sh

.PHONY: hostile-regressions-check
hostile-regressions-check:
	@script/check-hostile-regressions.sh

.PHONY: hostile-regressions-test
hostile-regressions-test:
	@script/check-hostile-regressions_test.sh

# sql-native-ratchets is opt-in only and is NOT a `make gate` prerequisite: it builds
# cmd/corvint twice and runs 30 benchmark samples pinned to one local Go toolchain
# install (docs/specs/sql-native-ratchet-gate-v0.md, SNR-V0), far too slow for the gate. Invoke
# it directly when evaluating the experimental sql-native analyzer candidate.
.PHONY: sql-native-ratchets
sql-native-ratchets:
	@script/check-sql-native-ratchets.sh

# sql-native-ratchets-test exercises the gate's lock/lock-test-hold, source-byte-ceiling, Core-base
# export, and causal_parent presence-guard control flow with disposable fixtures; it is fast (no cmd/corvint
# build, no benchmarks) and is NOT part of `make gate`, matching its sibling ratchet-script tests.
.PHONY: sql-native-ratchets-test
sql-native-ratchets-test:
	@script/check-sql-native-ratchets_test.sh

# core-n1-replay is the opt-in CCF-V1-007 N-1 replay and is not a `make gate` prerequisite. It
# builds CORE_N1_TAG from `git archive` and runs every frozen Core mode under it beside this build
# (TestCoreVerbsEmitTheFrozenProfiles), then each Core verb's refusal under it
# (TestCoreRefusalsKeepTheFrozenEnvelope, CCF-V1-010). Left unset, the tag is the one
# script/select-previous-release.sh picks for HEAD, the same selector script/core-n1-source.sh uses,
# so pre-release tags count (V1-3203); when no release tag precedes HEAD it reports NOT_APPLICABLE
# FIRST_RELEASE and exits 0, and a selector refusal exits 2. An empty CORE_N1_TAG= is refused.
CORE_N1_TAG_GIVEN = $(if $(filter undefined,$(origin CORE_N1_TAG)),,1)

.PHONY: core-n1-replay
core-n1-replay:
	@tag='$(CORE_N1_TAG)'; \
	if [ -z '$(CORE_N1_TAG_GIVEN)' ]; then \
	  code=0; tag=$$(script/select-previous-release.sh "$$(git rev-parse HEAD)") || code=$$?; \
	  case $$code in \
	    0) echo "core-n1-replay: CORE_N1_TAG=$$tag, the newest release tag before HEAD" >&2 ;; \
	    3) echo "core-n1-replay: NOT_APPLICABLE FIRST_RELEASE: no release tag precedes HEAD; the N-1 checks are not applicable"; exit 0 ;; \
	    *) echo "core-n1-replay: previous release selection refused (exit $$code); pass CORE_N1_TAG=<tag>" >&2; exit 2 ;; \
	  esac; \
	elif [ -z "$$tag" ]; then echo "CORE_N1_TAG is required" >&2; exit 2; fi; \
	tmp=$$(mktemp -d) && trap 'rm -rf "$$tmp"' EXIT && mkdir "$$tmp/src" && \
	git archive -o "$$tmp/src.tar" "$$tag" && tar -x -C "$$tmp/src" -f "$$tmp/src.tar" && \
	(cd "$$tmp/src" && GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go build -trimpath -o "$$tmp/corvint" ./cmd/corvint) && \
	CORVINT_CORE_N1_BINARY="$$tmp/corvint" $(GO_TEST_COMMAND) -run '^(TestCoreVerbsEmitTheFrozenProfiles|TestCoreRefusalsKeepTheFrozenEnvelope)$$' ./cmd/corvint

# BASE-taking targets never use the file default `BASE ?= origin/main` (a moving ref, not a pinned sha):
# BASE must come from the command line or the environment, or the target refuses before any work
# (ASD-V0-019, V1-1755).
# DWC-V0-7601 (V1-4721): BASE=merge-forward is the merged mainline commit of the lane's newest
# merge-forward (script/dogfood-merge-base.sh), derived once. A refused lookup stops make before any
# target runs: an empty DOGFOOD_BASE reads as an omitted BASE, so the batch prechecks would run
# with no base. The helper prints only a SHA, so the
# empty output is the refusal (make 3.81 has no .SHELLSTATUS).
DOGFOOD_MERGE_FORWARD_BASE := $(if $(filter merge-forward,$(BASE)),$(shell script/dogfood-merge-base.sh))
ifneq ($(filter merge-forward,$(BASE)),)
ifeq ($(DOGFOOD_MERGE_FORWARD_BASE),)
$(error BASE=merge-forward refused: script/dogfood-merge-base.sh derived no BASE and printed its REFUSE and fix lines above; no target runs, so fix that or pass BASE=<full origin/main sha> (DWC-V0-7601))
endif
endif
DOGFOOD_BASE = $(if $(filter file,$(origin BASE)),,$(if $(filter merge-forward,$(BASE)),$(DOGFOOD_MERGE_FORWARD_BASE),$(BASE)))
DOGFOOD_BASE_REFUSAL = BASE is required: pass BASE=<full origin/main sha>; the Makefile default (origin/main) is not used by BASE-taking targets

# shell-foreign-callers-check runs the TSP-V0-005 declaration test alone, so a new mention of a
# declared script, such as heavy.sh in a message, fails in doc-gates instead of only inside the long
# internal/liveverify/affected/liverepo package (DCW-V0-812, V1-5201).
.PHONY: shell-foreign-callers-check
shell-foreign-callers-check:
	$(DOC_GATE_LIGHT_GO_TEST) -run '^TestRepositoryShellForeignCallersComplete_TSP_V0_005$$' ./internal/liveverify/affected/liverepo

# shell-test-register registers TEST=script/<name>_test.sh in its rule, GATE_STEPS and shell-test in one
# command (ASD-V0-569, V1-3319; docs/SHELL-TEST-REGISTRATION.md).
.PHONY: shell-test-register
shell-test-register:
	@test -n "$(TEST)" || { echo "TEST is required: make shell-test-register TEST=script/<name>_test.sh" >&2; exit 2; }
	@script/register-shell-test.sh "$(TEST)"

# shell-test-registration-check runs the STR-V0-004 shell-test list check and the ASD-V0-921
# executable-bit check alone, so a GATE_STEPS shell step missing from shell-test, or a script test
# committed without its executable bit, fails in doc-gates, not only in go test (DCW-V0-813).
.PHONY: shell-test-registration-check
shell-test-registration-check:
	$(DOC_GATE_LIGHT_GO_TEST) -run '^(TestSTRV0004ShellTestIsTheGateShellSteps|TestASDV0921ScriptTestsAreExecutable)$$' ./tools/test-commands-check

# ASD-V0-880 (V1-3882): every GOVERSION toolchain check in AGENTS.md, README.md, this Makefile and
# the workflows names the version go.mod pins.
.PHONY: go-version-pins-check
go-version-pins-check:
	$(DOC_GATE_LIGHT_GO_TEST) -run '^TestASDV0880' ./tools/capabilities-check

# V1-1894 / DCW-V0-349: CI and local closeout consume this same ordered list.
# ASD-V0-925 (V1-3469): the fast checks lanes most often fail (line citations, the spec index) run
# first in that order; the remaining one-target-per-line entries are unique and bytewise sorted
# (LC_ALL=C), so failures print within seconds, before the Go-test doc gates.
DOC_GATE_TARGETS := \
  line-citations-check \
  spec-requirements-check \
  bash32-check \
  binary-blobs-check \
  capabilities-check \
  ci-least-privilege-check \
  compatibility-check \
  conflict-markers-check \
  decision-numbers-check \
  declaration-compat-check \
  documentation-paths-check \
  error-code-ownership-check \
  fixed-tmp-paths-check \
  flow-guide-check \
  go-version-pins-check \
  host-package-versions-check \
  host-package-versions-test \
  legal-file-pins-check \
  license-headers-check \
  long-lines-check \
  mcp-server-doc-check \
  mkfifo-build-tags-check \
  no-python-runtime-dependency-test \
  openspec-check \
  py-signal-lint \
  requirement-definitions-check \
  selection-baseline-check \
  shell-foreign-callers-check \
  shell-test-registration-check \
  spec-claims-check \
  stray-backups-check \
  test-commands-check \
  test-exec-writes-check \
  test-read-scopes-check \
  traceability-tests-check \
  traceability-tests-test \
  tracked-ignored-check \
  unbounded-readers-check \
  use-case-receipts-check \
  use-case-receipts-test \
  walk-skipdir-check
# --keep-going: one run names every failing doc gate, and still exits non-zero (DCW-V0-813);
# script/doc-gates-summary.sh ends a failing run with the failed gates' names (ASD-V0-782).
# DTL-V0-006: independent gates share the enclosing admission and a bounded job pool.
DOC_GATE_JOBS ?= 4
.PHONY: doc-gate-force
doc-gate-force:
doc-gate/%: doc-gate-force
	+@script/doc-gate-timed.sh "$*" $(MAKE) --no-print-directory "$*"

.PHONY: tracked-ignored-check
tracked-ignored-check:
	@script/tracked-ignored-check.sh

.PHONY: doc-gates
doc-gates: spec-status-check ## Run the documentation gates
	@script/doc-gates-summary.sh $(HEAVY_ADMIT) $(MAKE) --no-print-directory --keep-going -j$(DOC_GATE_JOBS) $(addprefix doc-gate/,$(DOC_GATE_TARGETS))
	@$(HEAVY_ADMIT) env GOTOOLCHAIN=local go run ./conformance/use-cases-v0

.PHONY: dogfood-merge-base-test
dogfood-merge-base-test:
	@script/dogfood-merge-base_test.sh

# ASD-V0-960 (V1-3472): before a charter names a requirement-ID block, check it is free on origin/main,
# for example make requirement-ids-free PREFIX=DCW-V0 RANGE=960..979 (REF= names another commit);
# it then checks the block is free on every unmerged local branch, remote-tracking branch and
# worktree (ASD-V0-952, V1-3614, LVT-V0-002) and in the reservation ledger (LVT-V0-004; OWNER= skips
# the caller's own reservations). LO and HI are 0..9999 (LVT-V0-001, V1-4046).
# Without RANGE it checks PREFIX as a new family and names the next free one (ASD-V0-962, V1-3472).
.PHONY: requirement-ids-free
requirement-ids-free:
	@printf '%s\n' '$(RANGE)' | grep -Eqx '([0-9]+\.\.[0-9]+)?' || { echo "requirement-ids-free: REFUSE bad-range RANGE=$(RANGE): pass PREFIX=<prefix> [RANGE=<lo>..<hi>] [REF=<commit>] [OWNER=<lane>], for example PREFIX=DCW-V0 RANGE=960..979" >&2; exit 2; }
	@script/requirement-ids-free.sh "$(PREFIX)" $(if $(RANGE),"$(firstword $(subst .., ,$(RANGE)))" "$(lastword $(subst .., ,$(RANGE)))") $(if $(REF),"$(REF)")
	@script/requirement-id-collisions.sh $(if $(RANGE),--block "$(PREFIX)" "$(firstword $(subst .., ,$(RANGE)))" "$(lastword $(subst .., ,$(RANGE)))",--family "$(PREFIX)") $(if $(REF),--base "$(REF)")
	@script/requirement-id-reservations.sh check "$(PREFIX)" $(if $(RANGE),"$(firstword $(subst .., ,$(RANGE)))" "$(lastword $(subst .., ,$(RANGE)))") $(if $(OWNER),--owner "$(OWNER)")

# LVT-V0-003 (V1-4046): reserve a checked-free block (or, without RANGE, a whole new prefix) for one
# lane in the checkout's shared reservation ledger before a charter hands it out, for example
# make requirement-ids-reserve PREFIX=DCW-V0 RANGE=2200..2229 OWNER=lanetools; release it after the
# lane merges with make requirement-ids-release OWNER=lanetools [PREFIX=.. [RANGE=..]].
.PHONY: requirement-ids-reserve
requirement-ids-reserve: ## Reserve a checked-free requirement block for OWNER
	@printf '%s\n' '$(RANGE)' | grep -Eqx '([0-9]+\.\.[0-9]+)?' || { echo "requirement-ids-reserve: REFUSE bad-range RANGE=$(RANGE): pass PREFIX=<prefix> [RANGE=<lo>..<hi>] OWNER=<lane> [REF=<commit>]" >&2; exit 2; }
	@script/requirement-id-reservations.sh reserve "$(PREFIX)" $(if $(RANGE),"$(firstword $(subst .., ,$(RANGE)))" "$(lastword $(subst .., ,$(RANGE)))") "$(OWNER)" $(if $(REF),--base "$(REF)")

.PHONY: requirement-ids-next
requirement-ids-next: ## Find the lowest free SIZE-ID block across the base, open refs and reservations
	@script/requirement-id-reservations.sh next "$(PREFIX)" "$(SIZE)" $(if $(REF),--base "$(REF)") $(if $(OWNER),--owner "$(OWNER)")

.PHONY: requirement-ids-release
requirement-ids-release: ## Release only OWNER requirement reservations
	@printf '%s\n' '$(RANGE)' | grep -Eqx '([0-9]+\.\.[0-9]+)?' || { echo "requirement-ids-release: REFUSE bad-range RANGE=$(RANGE): pass OWNER=<lane> [PREFIX=<prefix> [RANGE=<lo>..<hi>]]" >&2; exit 2; }
	@script/requirement-id-reservations.sh release "$(OWNER)" $(if $(PREFIX),"$(PREFIX)" $(if $(RANGE),"$(firstword $(subst .., ,$(RANGE)))" "$(lastword $(subst .., ,$(RANGE)))"))

# SRG-V0-764 (V1-3389): the next free ID of PREFIX from the staged specs, and every definition that
# is out of order in its spec, for example make requirement-next-id PREFIX=ASD-V0.
.PHONY: requirement-next-id
requirement-next-id:
	@script/requirement-next-id.sh "$(PREFIX)"

# ASD-V0-950 (V1-2909, V1-1009): names each requirement ID this checkout's staged specs and another
# local branch or worktree not yet in origin/main (REF= names another base) define differently.
.PHONY: requirement-id-collisions
requirement-id-collisions:
	@script/requirement-id-collisions.sh $(if $(REF),--base "$(REF)")

# The lane procedure scripts (docs/LANE-ORCHESTRATION.md, ASD-V0-014..018) and the .github split
# check (ASD-V0-706); no Go build.
.PHONY: lane-scripts-test
lane-scripts-test: lane-screen-test
	@script/lane-scripts_test.sh
	@script/lane-host-tools_test.sh
	@script/github-split-check_test.sh

.PHONY: lane-screen-test
lane-screen-test:
	@perl script/lane-screen_test.pl

# ASD-V0-788 (NEW-D6): the interrupted-lane marker (docs/LANE-ORCHESTRATION.md section 17).
.PHONY: lane-interrupted-test
lane-interrupted-test:
	@script/lane-interrupted_test.sh

# ASD-V0-641 (V1-3745): every script a shell test or a Makefile recipe names exists.
.PHONY: test-script-refs-check
test-script-refs-check:
	@script/check-test-script-refs.sh

# ASD-V0-642 (V1-3764): no DR- number is defined twice in the divergence register.
.PHONY: dr-numbers-check
dr-numbers-check:
	@script/check-dr-numbers.sh

# ASD-V0-645 (V1-3768, V1-3770): screen lane ticket files before dispatch, e.g.
# make lane-dispatch-check BASE=$(git rev-parse origin/main) LANES="a=tickets-a.json b=tickets-b.json" WAIVE=V1-1
.PHONY: lane-dispatch-check
lane-dispatch-check:
	@script/lane-dispatch-check.sh $(if $(BASE),--base "$(BASE)") $(if $(ORPHANS),--orphans "$(ORPHANS)") $(foreach w,$(WAIVE),--waive $(w)) $(LANES)

# ASD-V0-942 (V1-2393): every script/*_test.sh has a target. These four are gate steps, so CI's
# shell command runs them.
.PHONY: agent-preflight-test
agent-preflight-test:
	@script/agent-preflight_test.sh

.PHONY: codex-review-test
codex-review-test:
	@script/codex-review_test.sh

.PHONY: review-head-check-test
review-head-check-test:
	@script/review-head-check_test.sh

.PHONY: test-run-pattern-test
test-run-pattern-test:
	@script/test-run-pattern_test.sh

# Outside the gate: vscode-check-install-test runs npm ci, which needs the npm registry on an empty
# cache; and seed-planning-store-test needs the atm binary and /private/tmp (ASD-V0-942).
.PHONY: seed-planning-store-test
seed-planning-store-test:
	@script/seed-planning-store_test.sh

.PHONY: vscode-check-install-test
vscode-check-install-test:
	@script/vscode-check-install_test.sh

# typescript-test runs the repository's TypeScript suite, the VS Code extension's tests. It installs
# the locked dependencies first when extensions/vscode/node_modules is absent. host-adapter-test is
# the name the declaration .github/cishards/test-commands.json still uses for the TypeScript family;
# it stays as an alias until that declaration names typescript-test.
.PHONY: typescript-test
typescript-test: interactive-alpha-test
	test -d extensions/vscode/node_modules || npm --prefix extensions/vscode ci --ignore-scripts --no-audit --no-fund
	npm --prefix extensions/vscode test
.PHONY: host-adapter-test
host-adapter-test: typescript-test

# interactive-alpha-test runs the interactive-alpha process harness's own node:test suite, the two
# node-test files of that directory the affected graph selects (V1-5200). It needs node and
# /usr/bin/python3, which its process-escape fixture forks; the browser cases skip without
# CORVINT_TEST_PLAYWRIGHT, and the installed proofs beside it are
# release-host qualification, declared as binary consumers in .corvint/test-binary-consumers.json.
.PHONY: interactive-alpha-test
interactive-alpha-test: ## Run the interactive-alpha process harness tests (node:test)
	node --test conformance/interactive-alpha/core-process.test.mjs conformance/interactive-alpha/retained-evidence.test.mjs

# Both installed drivers copy this tree. A fixture edit selects both qualification
# targets, including edits below a subdirectory or to a newly introduced fixture.
.PHONY: interactive-alpha-installed-core
interactive-alpha-installed-core: conformance/interactive-alpha/fixture/
	node conformance/interactive-alpha/core-provider-proof.mjs "$${CORVINT_PROVIDER_BIN_DIR:?}" "$(CURDIR)" "$${CORVINT_CORE_WORK:?}" "$${CORVINT_GO_AUTHORITY_BUNDLE:?}" "$${CORVINT_CORE_OUTPUT:?}" sessions

.PHONY: interactive-alpha-installed-editor
interactive-alpha-installed-editor: conformance/interactive-alpha/fixture/
	node extensions/vscode/test/installed/run.mjs

# test-shard runs shard SHARD of SHARDS of one slow Go test package through script/heavy.sh, so a
# package over the agent's 600 s foreground limit runs as bounded pieces that together cover every
# top-level test exactly once (ASD-V0-026, tools/test-shards). Reference splits:
# PKG=./cmd/corvint SHARDS=4, SHARD=0..SHARDS-1.
.PHONY: test-shard
test-shard: go-version
	@test -n "$(PKG)" && test -n "$(SHARDS)" && test -n "$(SHARD)" || { echo "usage: make test-shard PKG=./cmd/corvint SHARDS=4 SHARD=0" >&2; exit 2; }
	@sel=$$(script/heavy.sh env GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go run ./tools/test-shards -shards '$(SHARDS)' -shard '$(SHARD)' '$(PKG)') && \
	  flag=$${sel%% *} && pattern=$${sel#* } && \
	  HEAVY_WHOLE_REASON='make test-shard $(SHARD) of $(SHARDS) $(PKG)' script/heavy.sh env GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go test -count=1 -timeout $(GO_TEST_TIMEOUT) $(TEST_SHARD_FLAGS) "$$flag" "$$pattern" '$(PKG)'

# plugin-test tests one language plugin and its tooling apart from the rest of Corvint (LGP-V0-021):
# `go test` over each directory tools/plugin-dirs prints for PLUGIN, which reads the provider-free
# langplugin/decl table and so compiles no other language, then that plugin's langplugin manifest,
# conformance, dialect and isolation subtests. Only that last step builds the shared registry, and
# with it every provider. Example: make plugin-test PLUGIN=ruby.
.PHONY: plugin-test
plugin-test: go-version
	@test -n "$(PLUGIN)" || { echo "usage: make plugin-test PLUGIN=ruby" >&2; exit 2; }
	@dirs=$$(GOCACHE='$(CORVINT_GOCACHE)' GOTOOLCHAIN=local go run ./tools/plugin-dirs '$(PLUGIN)') || exit 2; \
	for dir in $$dirs; do \
	  HEAVY_WHOLE_REASON='make plugin-test $(PLUGIN) '"$$dir" script/heavy.sh env GOCACHE='$(CORVINT_GOCACHE)' GOTOOLCHAIN=local go test -count=1 -timeout $(GO_TEST_TIMEOUT) "./$$dir/..." || exit 1; \
	done; \
	HEAVY_WHOLE_REASON='make plugin-test $(PLUGIN) langplugin subtests' script/heavy.sh env GOCACHE='$(CORVINT_GOCACHE)' GOTOOLCHAIN=local go test -count=1 -timeout $(GO_TEST_TIMEOUT) -run '/^$(PLUGIN)$$' ./internal/langplugin

# shell-test is the shell full command .github/cishards/test-commands.json declares (STR-V0-004):
# exactly the GATE_STEPS steps whose recipe runs a script/*_test.sh, so it runs the shell suites
# make gate runs and no others. TestSTRV0004ShellTestIsTheGateShellSteps
# (tools/test-commands-check) keeps the two lists equal.
.PHONY: shell-test
shell-test: \
  acceptance-log-audit-test \
  acceptance-plan-pin-check-test \
  adopter-ci-advisory-test \
  agent-preflight-test \
  agents-invariants-check-test \
  ai-coauthor-trailers-test \
  analyzer-schema-test \
  bash32-test \
  batch-assemble-test \
  batch-precheck-test \
  capability-catalog-test \
  changed-checks-test \
  ci-least-privilege-test \
  codex-review-test \
  cutover-payloads-test \
  decision-numbers-test \
  documentation-paths-test \
  dogfood-merge-base-test \
  eol-policy-test \
  error-code-ownership-test \
  fixed-tmp-paths-test \
  gate-receipt-test \
  go-archive-gate-test \
  go-cache-trim-test \
  go-format-test \
  go-lint-test \
  goos-filenames-test \
  host-package-versions-test \
  instruction-conflicts-test \
  lane-interrupted-test \
  license-headers-test \
  line-citations-test \
  long-lines-check-test \
  merge-drivers-test \
  mkfifo-build-tags-test \
  no-python-runtime-dependency-test \
  openspec-validate-test \
  pre-push-windows-vet-test \
  register-shell-test-test \
  release-candidate-bytes-test \
  release-checklist-test \
  repin-test \
  requirement-definitions-test \
  review-head-check-test \
  rg-fallback-test \
  scratch-sweep-test \
  spec-claims-test \
  spec-requirements-test \
  stray-backups-test \
  test-run-pattern-test \
  ticket-gate-test \
  traceability-tests-test \
  # end of shell-test prerequisites: add one above, in sorted order, ending its line with a backslash

# windows-vet is the local twin of the go-static step "Windows vet including test files
# (AFP-V0-042)" in .github/workflows/ci.yml: the same GOOS, GOARCH, CGO_ENABLED, empty GOFLAGS (no
# build tags) and GOWORK=off as that job, over the same two modules, test files included, on the
# go1.27.5 CI pin (decision 0557; V1-5796). GOENV=off ignores settings saved by `go env -w`, which an empty
# GOFLAGS alone would fall back to; the CI runner has none. Run it
# before pushing a change that touches a .go, go.mod or go.sum file (AFP-V0-054,
# docs/specs/affected-plan-v0.md); TestAFPV0054 keeps the two in step.
# ASD-V0-061 (V1-2691): windows-vet is the Go step AGENTS.md has every lane run directly, outside
# heavy.sh, so on a host whose CORVINT_GOCACHE default directory is a RAM-backed tmpfs (WSL: a
# 16 GiB /tmp) it filled RAM. There it uses the home-disk cache heavy.sh uses; a CORVINT_GOCACHE
# the caller set, and any disk default, are kept. The `make gate` ledger's CORVINT_GOCACHE stays
# the static default STR-V0-908 resolves; GOCACHE selects no files, so the AFP-V0-054 parity holds.
# Recursive, not immediate (AFP-V0-3127): its stat then runs only when windows-vet expands it, so
# make reading this file runs no command and the other targets keep certified frontier claims.
ifndef WINDOWS_VET_GOCACHE
WINDOWS_VET_GOCACHE = $(if $(filter environment command line,$(origin CORVINT_GOCACHE)),$(CORVINT_GOCACHE),$(if $(filter tmpfs ramfs,$(shell stat -f -c %T $(patsubst %/,%,$(or $(TMPDIR),/tmp)) 2> /dev/null)),$(or $(XDG_CACHE_HOME),$(HOME)/.cache)/corvint-go-build-cache,$(CORVINT_GOCACHE)))
endif
WINDOWS_VET_ENV = GOCACHE=$(WINDOWS_VET_GOCACHE) GOENV=off GOTOOLCHAIN=local GOWORK=off GOFLAGS= CGO_ENABLED=0 GOOS=windows GOARCH=amd64
.PHONY: windows-vet
windows-vet: go-version ## Vet test files for GOOS=windows
	$(WINDOWS_VET_ENV) go vet ./...
	cd interop/cem01-go && $(WINDOWS_VET_ENV) go vet ./...

# Read-latency and memory budgets over a generated realistic-size fixture (PRB-V0-029,
# docs/specs/performance-profiling-and-read-budget-v0.md). It builds corvint, generates the
# fixture in a temporary directory (minutes, several GiB of memory) and measures its scenarios. The harness exits 1 when an enforced ceiling is exceeded or
# unknown (unless the run is NOT_JUDGED, below) and 2 when it cannot run; it is run as a built binary, not `go run`, so make's
# "Error 1" or "Error 2" line keeps the two apart. The #1598 and #1601 targets report as pending. PERF_BUDGET_ARGS passes options, for example
# --fixture DIR to reuse a fixture or --scale smoke. A contended host, or one without a load
# record, is NOT_JUDGED (PRB-V0-039..042): the target succeeds and says so on stderr, unless
# PERF_BUDGET_REQUIRE_JUDGEMENT=1, which makes it fail with "Error 3".
PERF_BUDGET_REQUIRE_JUDGEMENT ?=
.PHONY: perf-budget
perf-budget: go-version
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT INT TERM; \
	GOCACHE=$(CORVINT_GOCACHE) GOTOOLCHAIN=local go build -o "$$tmp/perf-budget" ./internal/perfbudget/cmd/perf-budget && \
	"$$tmp/perf-budget" $(if $(filter 1,$(PERF_BUDGET_REQUIRE_JUDGEMENT)),--require-judgement) $(PERF_BUDGET_ARGS)

# AHI-199 (V1-2440): heavy targets (GO_TEST_COMMAND, the ledger/% gate steps)
# run below interactive priority so hook adapters keep their CPU share under lane test load. The
# STR-V0-006-pinned go-test and ledger/go-test recipes stay unprefixed; script/heavy.sh lowers them.
# HEAVY_NICE=0 opts out; a host without nice(1) runs them unchanged.
HEAVY_NICE ?= 10
# ASD-V0-930 (V1-3626): the heavy non-test targets (build, doc-gates, batch-precheck)
# take a slot of the same host-wide
# script/heavy.sh queue as go test; steps they run through heavy.sh nest without a second slot
# (ASD-V0-931). --admit-only: a slot only, no offload or argument rules. Empty under CI, and
# HEAVY_ADMIT= opts out.
HEAVY_ADMIT ?= $(if $(CI),,script/heavy.sh --admit-only)
# ASD-V0-732 (NEW-B6): short, bounded targets (the doc gates that run a few named
# tests) admit on heavy.sh's light pool under its run-time cap (ASD-V0-731) instead of
# queueing behind long test runs. Empty under CI; HEAVY_CLASS=heavy make TARGET runs one as heavy.
HEAVY_LIGHT_ENV = $(if $(CI),,HEAVY_CLASS=$(or $(HEAVY_CLASS),light))
HEAVY_ADMIT_LIGHT ?= $(if $(strip $(HEAVY_ADMIT)),$(HEAVY_LIGHT_ENV) $(HEAVY_ADMIT))
HEAVY_NICE_PREFIX = $(if $(filter-out 0,$(HEAVY_NICE)),$(if $(shell command -v nice 2> /dev/null),nice -n $(HEAVY_NICE)))

# cce-live is retired with the E2E proof lab (decision 0593). It stays as a no-op only until
# the ci.yml cce-live job leaves in its own .github change (github-split-check, ASD-V0-706).
.PHONY: cce-live
cce-live:
	@echo 'cce-live: retired with the E2E proof lab (decision 0593)'

# SRG-V0-8202: the CI doc-gates job invokes this same target.
.PHONY: conflict-markers-check
conflict-markers-check:
	@$(HEAVY_ADMIT) env GOTOOLCHAIN=local go run ./tools/conflict-markers-check

.PHONY: register-shell-test-test
register-shell-test-test:
	@script/register-shell-test_test.sh

.PHONY: merge-drivers-test
merge-drivers-test:
	@script/merge-drivers_test.sh

.PHONY: long-lines-check-test
long-lines-check-test:
	@script/long-lines-check_test.sh

.PHONY: changed-checks-test
changed-checks-test:
	@script/changed-checks_test.sh

# TCL-V0-7703: install every shipped native companion from one source/build set.
LOCAL_BIN_DIR ?= $(HOME)/.local/bin
.PHONY: install-local
install-local: ## Build and install all native binaries; add LOCAL_BIN_DIR to PATH
	@work=$$(mktemp -d "$${TMPDIR:-/tmp}/corvint-install.XXXXXX") && \
	trap 'rm -rf "$$work"' EXIT && \
	$(HEAVY_ADMIT) env GOTOOLCHAIN=local go build -o "$$work/" ./cmd/... && \
	bash script/install-local-bin.sh --all "$$work" "$(LOCAL_BIN_DIR)"

.PHONY: acceptance-log-audit-test
acceptance-log-audit-test:
	@script/acceptance-log-audit_test.sh

.PHONY: acceptance-plan-pin-check-test
acceptance-plan-pin-check-test:
	@script/acceptance-plan-pin-check_test.sh

.PHONY: agents-invariants-check-test
agents-invariants-check-test:
	@script/agents-invariants-check_test.sh

.PHONY: ticket-gate-test
ticket-gate-test:
	@script/ticket-gate_test.sh

.PHONY: cutover-payloads-test
cutover-payloads-test:
	@script/cutover-payloads_test.sh

.PHONY: openspec-validate-test
openspec-validate-test:
	@script/openspec-validate_test.sh

.PHONY: go-lint-test
go-lint-test:
	@script/go-lint_test.sh

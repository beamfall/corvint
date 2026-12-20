# gosec lint gate V0

Owner: Russell Lewis
Date: 2026-12-19
Requirement prefix: `GSL-V0`
Intent status: accepted (owner instruction 2026-12-19)
Delivery status: implemented
Health: KEEP
Authoritative inputs: `../../AGENTS.md` invariant 8 and its Verify block, the owner ruling of
2026-09-07 that repository gate tooling is in scope for that invariant, and `go-format-gate-v0.md`
as the shape a gate spec takes here.

## Agent digest
- Claim: `make gate` fails on a gosec finding or unexplained suppression on any non-test Go line changed after the adoption commit, on five platforms.
- Status: accepted (owner instruction 2026-12-19) / implemented
- Exists: `.golangci.yml`, `script/go-lint_test.sh`, `make` targets `go-lint` and `go-lint-test` in `gate`, and the `go-lint` `tools/gate-ledger` scope.
- Blocked on: nothing. The pre-adoption backlog is not burned down by this slice.
- Read next: Requirements; Verified current state; Non-goals.

## Human intent and scope

An external SAST scan (Aikido, gosec rule G304) reported more than 1,000 findings across Corvint and
Core. Core already gates gosec on changed lines; Corvint ran no security linter, so a new unchecked
file read, command execution or weak hash could land without any local signal. This gate is that
signal, with the same adoption model Core uses: enforce every line changed from now on, and leave
the older backlog to surface as its lines are next touched.

Affected user: anyone changing Go in this repository. Measurable job: for one working tree, refuse
any gosec finding on a root-module non-test line that differs from the adoption commit, in every
build configuration the gate lints.

## Verified current state

At the adoption commit `8257696346a2`, gosec through golangci-lint v2.16.0 reports 1,285 findings in
the root module's non-test code. The largest rules are G304 file inclusion (376), G104 unchecked
errors (250), G115 integer conversion (238) and G204 subprocess arguments (144). With the baseline the
same run reports 0, so the gate is green from the commit that introduces it. A probe file adding
`os.ReadFile(p)` on a new line in `internal/linecov` made `make go-lint` fail naming that line. The same read in a
new `_windows.go` file passed the host run and failed the `GOOS=windows` run, and a bare
`//nolint:gosec` with no reason failed through nolintlint.

## Requirements

- `GSL-V0-001`: The gate MUST run gosec, plus nolintlint to police suppressions (GSL-V0-005) and no
  other linter, through golangci-lint at the version the Makefile pins as `GOLANGCI_LINT_VERSION`,
  built for the host with `go install` under `GOTOOLCHAIN=local` into a version-named directory. It
  MUST NOT use whichever golangci-lint appears on
  `PATH`, because findings change between releases. The install MUST be its own `go-lint-install`
  target, so an offline (`GOPROXY=off`) CI job fetches the pinned module in one networked step.
- `GSL-V0-002`: The gate MUST cover every package of the root module: `./...` plus, because `./...`
  skips directories whose names start with a dot, every tracked or untracked non-ignored package under
  such a directory (today `.github/`). It MUST exclude test files, which read and write their own
  fixtures, so file-path rules would flag nearly every one. golangci-lint loads only the files one
  GOOS/GOARCH selects, so the gate MUST run once for the host and once per `GO_LINT_PLATFORMS` entry
  (darwin/arm64, windows/amd64, linux/amd64, linux/arm64, freebsd/amd64), which together select the
  repository's `darwin`, `windows`, `linux`, `linux && amd64`, `!unix` and `!darwin && !linux` files
  on any host. Each run MUST ignore the caller's `GOWORK` and `GOFLAGS`, and files marked as generated
  MUST NOT be excluded.
- `GSL-V0-003`: `.golangci.yml` MUST pin `issues.new-from-rev` to the adoption commit. A finding on a
  line changed after that commit MUST fail the gate; a finding on an unchanged older line MUST NOT.
  The baseline revision MUST NOT be moved forward to silence a finding.
- `GSL-V0-004`: Every finding MUST be reported in one run, with no per-linter or same-issue cap.
- `GSL-V0-005`: A finding is cleared by fixing it or by a `//nolint:gosec // <reason>` comment that
  states why the input is trusted or bounded. nolintlint, with `require-specific` and
  `require-explanation`, MUST fail a changed line whose directive omits the linter name or the
  reason. gosec's own `#nosec` annotation, which nolintlint cannot police, MUST be ignored. A rule
  exclusion in `.golangci.yml` MUST NOT be used to clear a single finding.
- `GSL-V0-006`: The gate MUST be read-only and MUST be a member of the `gate` target. Its gate-ledger
  scope MUST be the `@go` input set (Go sources, modules and `go.work`) plus `.golangci.yml`, in addition to the ledger's tooling paths.
- `GSL-V0-007`: A fixture test MUST run the real `go-lint` recipe with this repository's `.golangci.yml`
  re-pinned to a fixture base commit, and MUST show the baseline, test-file exclusion, suppression,
  cross-platform and dot-directory behaviour of GSL-V0-002, GSL-V0-003 and GSL-V0-005. It MUST be a
  member of `gate`, with gate-ledger scope `.golangci.yml` and the test script itself.

## Non-goals and simpler baseline

The simpler baseline is what existed before: no security linter, with findings visible only in an
external scanner nobody gates on. This slice does not fix the 1,285 pre-adoption findings, does not
lint platforms outside `GO_LINT_PLATFORMS` (such as openbsd or 386), does not
lint `interop/cem01-go` or `benchmarks/snapshot-reader` (separate modules), and enables no other
golangci-lint linter; `go vet` stays the separate correctness check.

## Trust boundary, limits, and failure modes

The gate reads the working tree and git history back to the adoption commit, and downloads and builds
the pinned golangci-lint module on a host whose module cache lacks it.

| Failure | Behavior |
|---|---|
| A changed non-test line has a gosec finding | fail, listing every such finding (GSL-V0-003, GSL-V0-004) |
| An unchanged pre-adoption line has a finding | pass (GSL-V0-003) |
| The adoption commit is not in local history | golangci-lint fails ("can't prepare diff by revgrep"); in a shallow clone run `git fetch --unshallow` |
| A changed line suppresses with a bare or unexplained `//nolint` | fail through nolintlint (GSL-V0-005) |
| The pinned module cannot be downloaded | fail; the gate never falls back to a `PATH` binary (GSL-V0-001) |

## Acceptance criteria and testing matrix

| Requirement | Evidence |
|---|---|
| GSL-V0-001 | the `go-lint` recipe and `GOLANGCI_LINT_VERSION` in `Makefile` |
| GSL-V0-002 | `script/go-lint_test.sh` cases 2, 6 and 7; `run.tests: false` and the `GO_LINT_PLATFORMS` loop; the 1,285-finding count above excludes tests |
| GSL-V0-003 | `script/go-lint_test.sh` cases 1 and 3; 0 findings at adoption |
| GSL-V0-004 | `max-issues-per-linter: 0` and `max-same-issues: 0` in `.golangci.yml`; `go-lint` runs every platform before failing, `script/go-lint_test.sh` case 9 |
| GSL-V0-005 | `script/go-lint_test.sh` cases 4, 5 and 8; nolintlint settings in `.golangci.yml` |
| GSL-V0-006 | `go-lint` in `GATE_STEPS` and its `scopes` entry in `tools/gate-ledger/main.go`; `tools/gate-ledger` and `tools/test-commands-check` tests |
| GSL-V0-007 | `go-lint-test` in `GATE_STEPS`; dropping nolintlint, emptying `GO_LINT_PLATFORMS` or linting only `./...` fails cases 4, 6 and 7 |

## Rollout, rollback, and drift

Rollback is removing `.golangci.yml`, the `go-lint` target and its `GATE_STEPS` and ledger entries.
Drift rule: raising `GOLANGCI_LINT_VERSION` can add findings on already-changed lines; fix or annotate
them in the same change as the bump.

## Unresolved

Whether to burn down the pre-adoption backlog with a shrink-only count, as the dead-function ratchet
does, is not decided here.

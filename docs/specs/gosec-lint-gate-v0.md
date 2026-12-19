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
- Claim: `make gate` fails on any gosec finding on a non-test Go line in the root module that changed after the adoption commit, using a pinned golangci-lint.
- Status: accepted (owner instruction 2026-12-19) / implemented
- Exists: `.golangci.yml`, `make` target `go-lint` in `gate`, and its `tools/gate-ledger` scope.
- Blocked on: nothing. The pre-adoption backlog is not burned down by this slice.
- Read next: Requirements; Verified current state; Non-goals.

## Human intent and scope

An external SAST scan (Aikido, gosec rule G304) reported more than 1,000 findings across Corvint and
Core. Core already gates gosec on changed lines; Corvint ran no security linter, so a new unchecked
file read, command execution or weak hash could land without any local signal. This gate is that
signal, with the same adoption model Core uses: enforce every line changed from now on, and leave
the older backlog to surface as its lines are next touched.

Affected user: anyone changing Go in this repository. Measurable job: for one working tree, refuse
any gosec finding on a root-module non-test line that differs from the adoption commit.

## Verified current state

At the adoption commit `8257696346a2`, gosec through golangci-lint v2.16.0 reports 1,285 findings in
the root module's non-test code. The largest rules are G304 file inclusion (376), G104 unchecked
errors (250), G115 integer conversion (238) and G204 subprocess arguments (144). With the baseline the
same run reports 0, so the gate is green from the commit that introduces it. A probe file adding
`os.ReadFile(p)` on a new line in `internal/linecov` made `make go-lint` fail naming that line.

## Requirements

- `GSL-V0-001`: The gate MUST run gosec, and only gosec, through golangci-lint at the version the
  Makefile pins as `GOLANGCI_LINT_VERSION`, invoked with `go run` under `GOTOOLCHAIN=local`. It MUST
  NOT use whichever golangci-lint appears on `PATH`, because findings change between releases.
- `GSL-V0-002`: The gate MUST cover every package of the root module (`./...`) and MUST exclude test
  files. Tests read and write their own fixtures, so file-path rules would flag nearly every one.
- `GSL-V0-003`: `.golangci.yml` MUST pin `issues.new-from-rev` to the adoption commit. A finding on a
  line changed after that commit MUST fail the gate; a finding on an unchanged older line MUST NOT.
  The baseline revision MUST NOT be moved forward to silence a finding.
- `GSL-V0-004`: Every finding MUST be reported in one run, with no per-linter or same-issue cap.
- `GSL-V0-005`: A finding is cleared by fixing it or by a `//nolint:gosec // <reason>` comment that
  states why the input is trusted or bounded. A bare `//nolint` or a rule exclusion in
  `.golangci.yml` MUST NOT be used to clear a single finding.
- `GSL-V0-006`: The gate MUST be read-only and MUST be a member of the `gate` target. Its gate-ledger
  scope MUST include every `*.go` file and `.golangci.yml`, in addition to the ledger's tooling paths.

## Non-goals and simpler baseline

The simpler baseline is what existed before: no security linter, with findings visible only in an
external scanner nobody gates on. This slice does not fix the 1,285 pre-adoption findings, does not
lint `interop/cem01-go` or `benchmarks/snapshot-reader` (separate modules), and enables no other
golangci-lint linter; `go vet` stays the separate correctness check.

## Trust boundary, limits, and failure modes

The gate reads the working tree and git history back to the adoption commit, and downloads and builds
the pinned golangci-lint module on a host whose module cache lacks it.

| Failure | Behavior |
|---|---|
| A changed non-test line has a gosec finding | fail, listing every such finding (GSL-V0-003, GSL-V0-004) |
| An unchanged pre-adoption line has a finding | pass (GSL-V0-003) |
| The adoption commit is not in local history | golangci-lint fails; fetch `origin/main` |
| The pinned module cannot be downloaded | fail; the gate never falls back to a `PATH` binary (GSL-V0-001) |

## Acceptance criteria and testing matrix

| Requirement | Evidence |
|---|---|
| GSL-V0-001 | the `go-lint` recipe and `GOLANGCI_LINT_VERSION` in `Makefile` |
| GSL-V0-002 | `run.tests: false` in `.golangci.yml`; the 1,285-finding count above excludes tests |
| GSL-V0-003 | 0 findings at adoption, and the probe line failing `make go-lint` |
| GSL-V0-004 | `max-issues-per-linter: 0` and `max-same-issues: 0` in `.golangci.yml` |
| GSL-V0-005 | inspection in review |
| GSL-V0-006 | `go-lint` in `GATE_STEPS` and its `scopes` entry in `tools/gate-ledger/main.go`; `tools/gate-ledger` and `tools/test-commands-check` tests |

## Rollout, rollback, and drift

Rollback is removing `.golangci.yml`, the `go-lint` target and its `GATE_STEPS` and ledger entries.
Drift rule: raising `GOLANGCI_LINT_VERSION` can add findings on already-changed lines; fix or annotate
them in the same change as the bump.

## Unresolved

Whether to burn down the pre-adoption backlog with a shrink-only count, as the dead-function ratchet
does, is not decided here.

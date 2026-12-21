# linecov qualify: a run its group signalled has no result (V1-5696)

## What was wrong

`TestQualifyRunCannotSignalCaller` failed intermittently on hosted macOS (PR #234, #263 on
go1.27.4; PR #283 on go1.27.5): the fixture test sends `kill(0, SIGTERM)`, and `failingTests`
returned no error, so `go test -json` had reported a result for the package. `go` does not
catch SIGTERM, but the runtime's death-by-signal path gives `go`'s other threads a window: they
can reap the test binary the same signal killed and print its package `fail` event before `go`
itself dies. `failingTests` read that event, so the race decided whether a mutant that signals
its own group counted as `invalid` (`GLS-V0-056`) or as a package failure.

## Decision

`failingTests` reads nothing from a run whose `go` process a signal ended. The context and the
RSS watchdog, the two signals qualify sends itself, are ruled out before that check, so the
signal came from the run's own group (or from outside qualify); the package has no result and
the existing "no result" error follows. A test binary that crashes or times out leaves `go`
exiting normally, so crash and timeout classification (`GLS-V0-054`) is unchanged.

## Evidence

- `TestQualifySignalledRunReportsNoResult` fakes `go` with a script that prints a package `fail`
  event and then kills itself with SIGTERM: it fails at `origin/main` (`err=<nil>`, the CI
  symptom) and passes with the change, on Linux and Darwin.
- `TestQualifyRunCannotSignalCaller`, `TestQualifyInterruptKillsRunGroup`,
  `TestQualificationDeadline` and `TestQualifySuiteTimeoutCountsEveryTestFailing` pass.

## Consequence

`tools/linecov/qualify.go` is a qualified source (`GLS-V0-034`), so
`.github/linecov/qualification.json` no longer matches and line-selection plans stay SHADOW
until the record is regenerated, as after `2026-11-11-linecov-qualify-pgroup.md`. The record's
runner is go1.27.4, so the go1.27.5 pin (V1-5796) needs the same regeneration; one `.github/`
refresh after both land covers both.

Rollback: revert this change; the record regeneration then repeats.

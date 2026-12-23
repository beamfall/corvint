# 2026-12-22: an advisory macOS failure no longer fails `go-macos` (V1-5212)

Requirement: CIN-V0-5840, new and experimental. Status: PARTIAL until a hosted run shows it.

## Cause

`go-macos-shard` and `go-macos` both set `continue-on-error`. That keeps the workflow run green, but
each job's own check run still concludes from its steps. The last step of `go-macos` exited 1 when a
shard's `result.txt` was not `success`.

Run 51101161871 shows it: `go-macos-shard (2)` failed, the matrix result read by the aggregate was
`success`, all four artifacts arrived, the `go-macos` check run concluded `failure`, and the
workflow run concluded `success`. A monitor that reads check runs saw a red check.

## Change

The aggregate step reads each result and always finishes. A failed shard gets a warning annotation
and a summary line with its number. A result it cannot read, and a matrix that did not conclude as
success, are reported as `NOT_OBSERVED` and never as a pass. The artifact download may fail without
failing the job, because the next step then reports the missing results.

GitHub Actions gives a job no neutral conclusion. A neutral check run needs the
`checks: write` permission, which this pull-request workflow does not have, so the check
concludes `success` with warnings.

## Limits

- A failed shard's own check run, `go-macos-shard (N)`, still concludes `failure`. A monitor that
  reacts to any failed check run can still react to that one.
- The steps can fail for a reason that is not a shard outcome, for example a lost runner.
- The required checks and branch protection are unchanged.
- If the proposed `macos-required-shards` change makes `go-macos` required, CIN-V0-5840 must be
  withdrawn in that change, or a failed shard would pass a required check.

## Trust and rollback

The step needs no new permission. It compares artifact content and does not print it, so a pull
request cannot place workflow commands in the log through a result file. Rollback: revert the last
two steps of `go-macos`.

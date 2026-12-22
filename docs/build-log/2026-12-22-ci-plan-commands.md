# `corvint ci`: one plan for a CI pipeline (V1-5838)

Date: 2026-12-22

`corvint ci plan|manifest|summary|shadow-report` and `corvint test --runner NAME --plan-digest
DIGEST` are the binary half of GHA-V1. `internal/ciplan` holds the artifact, its reader and its
reports and does no I/O; `cmd/corvint/ci.go` binds them to the planner and the checkout.

## Decisions

- **The command is `corvint ci plan`**, the name the requirement proposed. The artifact is
  `corvint-ci-plan/0`; the line on stdout is `corvint-ci-plan-output/0` and adds `jobs`, because
  GitHub rejects an empty matrix and the run job needs a value for its `if:`.
- **The selection is `corvint test`'s own.** `ci plan` holds no selection rule. It builds the same
  shard manifest, then splits it by runner. `TestGHAV1004PlanEqualsAffected` compares it with
  `corvint test --dry-run` and with `corvint affected --base` on five fixture repositories.
- **Shards go to Go only.** `--go-shards N` gives at most one job for each selected package. Every
  other runner gets one job. A runner's shards are numbered from 0 of its own count.
- **A selection that cannot be proven is a full matrix.** A refused, incomplete, UNKNOWN or FULL
  selection plans everything with a one-line reason. When even the full set cannot be listed the
  command exits 2 with `ci-plan-incomplete` and writes nothing. An empty plan is never the answer.
- **A job trusts nothing it did not check.** It compares the digest before it reads a member, then
  the profile, the members, the base, the source identity, the declared commands and the kill
  switch. A plan made under the switch still runs in a job without it, because it is wider. A plan
  made without the switch is refused in a job that has it.
- **`corvint test verify-shards` is unchanged.** `ci manifest` extracts one runner's manifest for
  it, so the result job uses the existing check.
- **Totals and time saved are measured or `NOT_OBSERVED`.** Totals come from the Go package list or
  from a test inventory that is current at the tested commit. An estimate needs a recorded duration
  for every package of the universe.
- **A shadow report is complete only on a complete full run.** A missing, unreadable or foreign
  receipt makes it INCOMPLETE and exit 3. A failure that no receipt ties to a test is
  `undetermined`: it may be a miss, and the report says so.
- **The advisory script stays documented.** `script/adopter-ci-advisory.sh` still works and selects
  nothing, so its recipe is now a subsection of "Adopter CI recipe".

## Not built here

The action repository, its starter workflows, its fork and configuration rules, its own full run
after a plan crash, `mode: shadow`, the `.github` changes and every hosted run stay with V1-5829.
The workflow in `docs/AUTOMATION.md` has not run on a hosted runner.

Rollback: revert the commit. No other command reads the artifact, and `corvint test` without
`--runner` behaves as before.

## Open: two receipt readers wait for the owner

`TestSTRV0011ReceiptsHaveNoOtherReader` fails on this branch, on purpose. `STR-V0-011` says that a
new reader of `corvint-test-run/0` receipts needs its own accepted requirement. This work adds two:
`corvint ci shadow-report` (GHA-V1-020) and `tools/narrowing-measure` (NMS-V1-001, NMS-V1-002 and
NMS-V1-004). Both only write reports, and no selection path reads those reports. Both requirements
are still proposed, and their change folders say that only the owner can accept them, so the guard's
list and the `STR-V0-011` text are unchanged. After acceptance, the fix is to name the two readers
in `STR-V0-011` and to add their sites to the guard's list.

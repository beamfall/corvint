# 2026-12-22: CI runs the range form of the traceability gate (V1-5332)

Requirement: CIN-V0-5841, new and experimental. It applies TTG-V0-950 and TTG-V0-962 in CI.

The coordinator reported on 2026-12-22 that the owner approved the wording of TTG-V0-960 to
TTG-V0-963. The check script here is the one on the landing train. This change writes no owner row.
The train holds the row in `docs/specs/openspec/acceptance-log.tsv` (commit ef8000012), so this step
should land on top of that commit. The message of commit 3ca93163b, which says not to land before the
owner accepts, is superseded by it.

## Change

`doc-gates` gets one step after the AI co-author trailer check. It runs the range form on
`pull_request` and `merge_group`, with the range taken from the step environment. A REUSE run skips
the step.

On a pull request the range is `HEAD^1..HEAD` of the checked-out merge. The first form used the
event's base, which can be older: run 51153116140 had event base af6ae42ca and merged onto b222a9f59.
The check reads the rows of every first-parent commit in the range against the tests of `HEAD`, so a
row that a newer `main` commit had already corrected would fail a pull request that touched neither.
The fixture case "the older event base as the range" shows that failure.

`HEAD^1` also exists when `HEAD` is an ordinary commit, and then the range would cover one commit of
the branch. No revision expression means "the first parent, only of a merge", so `TRACE_RANGE_MERGE`
makes the make target refuse a `HEAD` whose second parent does not resolve. A checkout without the
parents fails there too. A merge queue entry keeps the event's base: in the 8 queue runs that were
read, it was the preceding entry.

The ticket wants the step skipped on a push by its `if:` condition.
`TestAFPV0670GatesWireExactTreeReuse` requires every `doc-gates` step to carry exactly the REUSE
condition, and that assertion was kept. So on a push the step runs with an empty `TRACE_RANGE`: the
range form does not run, and the index form, which `make doc-gates` already ran, repeats in about a
second.

The ticket writes the command as `make -s traceability-tests-check TRACE_RANGE="$BASE..HEAD"`. This
step sets `TRACE_RANGE` in the environment instead and runs the plain target, which make reads the
same way. `script/batch-precheck.sh --sync-check` (ASD-V0-036) refuses a `make` command with a
variable in a `doc-gates` step. Locally, batch-precheck therefore runs the index form of this check.

## Cost on past merges

Each of the last 20 first-parent merges of `main` up to 3e70c063821b was checked with
`script/check-traceability-tests.sh --range M^1..M` on Linux. All 20 passed (exit 0), so none would
have been stopped. They run from #281 (51a811d35) to #303 (3e70c0638), with 2,633 to 2,658
requirements cited at the base and 0 marked untested. This is the range a pull request now uses.

Twenty merges is a small sample. `2026-11-11-traceability-gate-upgrade.md` measured 50 commits and
found 516 lost citations, 494 of them in one deliberate cut (#176). A change like that one would
need its rows retired or marked `(untested: REASON)`.

## Limits

- On a pull request `HEAD` is the merge that GitHub makes of the head onto the base. A test that the
  branch adds and removes again before that is not seen.
- `TestCINV05841RangeStepWiring` pins the text of the expressions, not how Actions evaluates them.
- No hosted run has exercised the step: `NOT_OBSERVED`.

## Rollback

Delete the step and `TRACE_RANGE_MERGE` in the `Makefile`. No state migrates.

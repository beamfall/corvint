# 2026-12-22: CI runs the range form of the traceability gate (V1-5332)

Requirement: CIN-V0-5841, new and experimental. It applies TTG-V0-950 and TTG-V0-962 in CI.

The coordinator reported on 2026-12-22 that the owner approved the wording of TTG-V0-960 to
TTG-V0-963. The step applies that text: the spec delta, the canonical spec and the check script here
are the ones on the landing train. This change writes no owner row; the coordinator records it in
`docs/specs/openspec/acceptance-log.tsv`, and the row should land with or before this step.

## Change

`doc-gates` gets one step after the AI co-author trailer check. It runs the range form on
`pull_request` and `merge_group`, with the base taken from the event through the step environment.
A REUSE run skips the step.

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
requirements cited at the base and 0 marked untested.

Twenty merges is a small sample. `2026-11-11-traceability-gate-upgrade.md` measured 50 commits and
found 516 lost citations, 494 of them in one deliberate cut (#176). A change like that one would
need its rows retired or marked `(untested: REASON)`.

## Limits

- On a pull request `HEAD` is the merge that GitHub makes of the head onto the base. A test that the
  branch adds and removes again before that is not seen.
- If the event's base is older than that merge's first parent, the range also covers the newer
  commits of `main`, so a fault already on `main` can fail the pull request.
- No hosted run has exercised the step: `NOT_OBSERVED`.

## Rollback

Delete the step. No state migrates.

# 2026-12-22: why the advisory macOS shards kept running (V1-5197)

Requirements: CIN-V0-4750, CIN-V0-4754. No behaviour changes.

## Result

The cadence classifier works as specified. The pull requests whose macOS shards ran were not routine
under CIN-V0-4750, so FULL was the correct answer for them. The one completed pull request whose
whole change was routine skipped the shards.

## Evidence

Read on 2026-12-22 from the `Go macOS` workflow: 476 runs since 2026-11-06, 287 completed with
success and 189 cancelled. Of the 287, 286 have shard jobs and 1 skipped them.

- 275 of the 287 runs have a `cadence-plan` job, and every one succeeded with a base, a head and
  an empty `CI_CADENCE_FORCE`. Neither a missing input nor the rollback switch was the cause.
- `run.sh` writes its receipt to the step summary, which the API does not serve. The reasons below
  come from replaying the current `classify.sh` over each run's base and head.
- Replay of the 275: 271 FULL, 1 DEFER, 3 NOT_OBSERVED (their commits were not available locally).
  The FULL reasons are 270 `unclassified:<path>` and 1 `rename-or-copy`.

| Run | Files | Replayed reason |
| --- | --- | --- |
| 51197702630 | 2 | `unclassified:tools/flows-smoke/main.go` |
| 51187737825 | 228 | `unclassified:.corvint/record-entry-read-scopes.json` |
| 51142311964 | 8 | `unclassified:benchmarks/proof-repositories/heldout/pool-go.json` |
| 51101161871 | 169 | `unclassified:.github/linecov/qualification.json` |
| 43724024465 | 2 | `routine-change`: DEFER, no shard started, `go-macos` succeeded |

The ticket does not name its five runs. All 41 completed runs of 2026-11-08 and 2026-11-09 replay
FULL with at least one path outside the routine set.

Seven FULL runs changed only build-log or `_test.go` files. Each test file is in a place CIN-V0-4750
excludes on purpose: selection tooling, a platform suffix, or a file with a content or embed guard.

`TestCINV04750SampledMacOSRunsWereNotRoutine` holds these shapes. It passes on the unchanged
classifier, so it is a guard and not the proof of a fix.

## Cost, and the choice left to the owner

The 286 runs used 20,325 macOS minutes, a median of 61 each; 135 had at least one failed shard.

| Change | Runs | macOS minutes |
| --- | --- | --- |
| Production Go source | 179 | 13,283 |
| Other files | 69 | 4,708 |
| Documentation with retired record files | 11 | 713 |
| Tests or build log with retired record files | 8 | 344 |
| Markdown only | 6 | 243 |
| Not classified (no `cadence-plan` job, or commits not available) | 13 | 1,034 |

Widening the routine set to prose or tests would save little. The larger saving needs a placement
change: run the shards in the merge queue, nightly or on a label instead of on every push. That
changes CIN-V0-4625 and is an owner decision. The proposed change `macos-required-shards` points the
other way: MRS-V1-003 would stop DEFER from skipping the shards. The owner should decide both
together.

# Local plan latency (owner request, 2026-12-22)

## What was wrong

The owner asked that no everyday Corvint command slow the work down. On Beamfall Core a cache hit
of `corvint affected --base` still took about 2.1 s. The verified graph cache answered the plan,
and the verdict then built a second, uncached graph of every Go file to prove the plan's Go
selection. A cache miss took about 6.0 s: the language plugins observed the tree one after
another, the TypeScript plugin scanned its modules one after another, and the runner counts read
each selected package in turn.

## Decision

- A cached local plan's qualifying proof takes the Go observation from the plan's own graph
  (AFP-V0-9952, amending AFP-V0-9500 and AFP-V0-11134). `--no-cache`, the CI profile and
  `tools/gate-affected-select` keep the second read.
- Language plugins are observed beside each other, TypeScript modules are scanned beside each
  other, and runner entries are counted beside each other, each on a bounded number of workers
  and admitted in the serial order (AFP-V0-9951, 9953, 9954).
- Rejected: giving `affected` the scan memo `corvint test` keeps. It showed no clear gain on this
  repository and stored a second file per checkout in a cache bounded at 32 entries, which a
  repository with many worktrees already overflows.

## Evidence

Beamfall Core, `affected --base HEAD~1` over a documentation change, linux/amd64, 32 cores, load
average 2 to 9, base `3382aa4d8` and this change run in turn. Every run printed the same bytes
(one SHA-256 over all 26). Milliseconds:

| Case | Base | This change |
|---|---|---|
| Cache miss, 5 runs | 5812, 6009, 6011, 6043, 5918 | 2237, 2303, 2177, 2215, 2198 |
| Cache hit, 5 runs | 2131, 2179, 2088, 2023, 2222 | 865, 768, 764, 819, 852 |
| `--no-cache`, 3 runs | 5950, 5833, 5721 | 3268, 3210, 3163 |

One repository, one change and one host. Peak resident memory in MB over three runs each, sorted,
base then this change: miss 199, 206, 225 then 227, 239, 240; hit 171, 173, 185 then 178, 184, 191;
`--no-cache` 195, 198, 206 then 234, 236, 240. This change uses more memory in every case, least
on a hit.

`TestAFPV09952AffectedCachedPlanMatchesUncached` compares cold, warm and uncached stdout across
three edits; with a panic planted on the reuse path it fails, so it does reach that path.

## Consequence

A cached local plan's proof is no longer an independent second read of the tree: a stale entry
that the cache's stamps accept would mislead the plan and its proof together. After a cache
miss, a file that was already dirty and is edited again while the command runs is judged as the
plan first read it; the next plan sees the edit. Only the uncached and CI forms give the
independent read. More file bodies are held in memory at once during a
build, within the existing source limits.

Rollback: revert this change; no cache profile, plan or receipt format changed.

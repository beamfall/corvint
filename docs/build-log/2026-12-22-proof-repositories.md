# Proof repositories: tool, measured values and sealed pools (V1-5827, 2026-12-22)

## What was wrong

The 1.0 selection claims need public repositories that are pinned, measured against one rule and,
for the held-out part, chosen by nobody. None of that existed: no manifest, no measured value, no
pool and no gate on held-out runs (PRR-V1-001 to PRR-V1-011).

## Decision

- `tools/proof-repositories` checks manifests, fetches at a pin, seals pools, draws by seed and
  gates held-out runs. It executes no fetched content and writes to no remote.
- Three named repositories were swapped under PRR-V1-010 because the primary failed the green rate:

| Runner | Primary, successful of completed runs | Replacement |
|---|---|---|
| Go | prometheus/prometheus, 331 of 426 (77.7 percent) | jesseduffield/lazygit |
| Jest | prettier/prettier, 203 of 344 (59.0 percent) | react/react |
| pytest | pydantic/pydantic, 233 of 283 (82.3 percent) | python-poetry/poetry |

- cli/cli, the planned Go alternate, passes every value but is not untouched: the full ContextBench
  run of 2026-10-25 used 70 of its rows. PRR-V1-010 bars it as a swap.
- fastapi/fastapi is in no pool. Committed retrieval benchmarks ran Corvint on it, which
  PRR-V1-005 forbids. Owner decision R21 had expected it to be a candidate.
- The rule file is committed without a hash. PRR-V1-001 wants seven passing repositories first, and
  two are open, so `hash-rule` refuses. Lowering a threshold to get a hash was rejected.
- Cancelled runs count as completed, as PRR-V1-001 is written. This decides two results: without
  them prettier would be at 203 of 206 and freeCodeCamp at 352 of 362.
- Test counts are static declarations at the pin, except freeCodeCamp, whose CI log prints its
  count. Suite times are CI job durations with setup included. No suite was run for this record.
- The pools were sealed now, although the rule has no hash, because the draw accepts only pools
  that are already in the first candidate tag's commit.

## Evidence

Read-only GitHub API queries on 2026-12-22; each value carries its source in
`benchmarks/proof-repositories/named/`. The green-rate window is 2026-09-23 to 2026-12-21.

| Runner | Repository | Tests | Minutes | Green, percent | Merged PRs | Result |
|---|---|---|---|---|---|---|
| Go | jesseduffield/lazygit | 808 | 3.6 | 96.9 | 505 | passes |
| Vitest | vuejs/core | 4011 | 2.1 | 85.5 | 1394 | passes |
| Jest | react/react | 6350 | 6.4 | 93.1 | 673 | passes |
| Playwright | freeCodeCamp/freeCodeCamp | 275 | 8.0 | 75.5 | 3356 | fails tests and green rate |
| pytest | python-poetry/poetry | 1580 | 1.4 | 100.0 | 257 | passes |
| RSpec | rubocop/rubocop | 22599 | 2.3 | 98.9 | 1416 | passes |
| Minitest | rails/rails, `activesupport/` | 3652 | NOT_OBSERVED | NOT_OBSERVED | 2843 | unmeasured |

Rails tests on Buildkite, so the GitHub Actions formula has nothing to read.

Sealed pools, SHA-256 of each file:

| Family | Entries | SHA-256 |
|---|---|---|
| Go | 5 | `0b0dd7f5e6c166b7a4a1ba20eaac727831538ce1f04dd230f95cb1885ad7529e` |
| JS/TS | 5 | `f6ce060405a03b813f8cdf064afda4c6786fad7daeb374304894e99449df201e` |
| Python | 6 | `852591b50e1e6fcda7f1284e7ff99807f21c4cf593d5d671ece32c1bfb0db6bb` |
| Ruby | 5 | `3edff29e85c2147d2dc5e48ee1f0ee5a4ed7b043799b4e8a1248ff40c95f241b` |

The untouched search read the tracked files and every blob, commit message and tag in the object
store. Every match for a pool entry is planning text that names it as a candidate. The history before
2026-10-29 is in a private repository this login could not read: NOT_OBSERVED.

NOT_RUN: the real draw (`v1.0.0-rc.4` is not tagged), fault sets, replay lists and held-out
verdicts. NOT_OBSERVED: image digests, since no runner image was built. The only draw record is a
fixture under `tools/proof-repositories/testdata/`, and every later step refuses it as evidence.

## Consequence

The owner decides three things before the rule can be hashed: the Playwright repository; whether
Rails keeps its place with another green-rate source or gives way to Shopify/ruby-lsp, which passes
every value; and whether cancelled runs should count. The owner also creates the seven mirrors and
accepts the freeCodeCamp flows. The sealed pools must be in the commit tagged `v1.0.0-rc.4`;
otherwise the draw refuses with `pool-not-sealed-before-tag`.

## Rollback

Revert the commits. Nothing outside `tools/proof-repositories`, `benchmarks/proof-repositories`, the
specs and two `.corvint` lists changed.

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
- Cancelled runs count as completed, as PRR-V1-001 is written. That is the owner's decision and it
  decides two results. Without cancelled runs the same recorded counts give prettier 98.5 percent
  (203 of 206), prometheus 77.7 (331 of 426, none cancelled), pydantic 82.9 (233 of 281) and
  freeCodeCamp 97.2 (352 of 362). prettier would then need no swap; prometheus and pydantic would
  still fail, and freeCodeCamp would still fail on its test count.
- Test counts are static declarations at the pin, except freeCodeCamp, whose CI log prints its
  count. Suite times are CI job durations with setup included. No suite was run for this record.
- The pools were sealed now, although the rule has no hash, because the draw accepts only pools
  that are already in the first candidate tag's commit.

A review of the first version led to these decisions:

- An evidence field that is absent or null is refused with `evidence-missing`, for every field of
  the runs, gate record, list, draw record, checks and rule. An empty list has to be written out.
- A held-out run states its runner and its E2E inventory size. A run without E2E tests gives the
  reason, a Playwright run without any blocks, and so does a list shorter than the inventory.
- `verify-draw`, `freeze-list` and `gate-heldout` prove a real draw again: they read the commit of
  the pushed `v1.0.0-rc.4` tag, take the pools from that commit and recompute the slugs. The gate
  also rebuilds the list from its recorded checks, so a rehashed edit does not pass.
- A named repository that is not the primary of design.md needs its swap record before the rule can
  be hashed, and the swap's evidence must miss the criterion it names.
- A fixture verdict is `FIXTURE_PASS` or `FIXTURE_BLOCK` and exits 1, whatever its numbers are.
- The pools are sealed when the first candidate tag is pushed. `seal-pools` compares each pool with
  the one in the first `v1.0.0-rc.4`-or-later tag of the local clone or, before such a tag exists,
  on the main branch: `origin/main` if the clone has it, else `main`. A difference is refused, also
  after the hash file is deleted. Drafts on other branches do not count. A ref that cannot be read,
  and a candidate tag without sealed pools, are refused.
- carbon-design-system/carbon replaced backstage/backstage in the JS/TS pool before the first
  candidate tag. Backstage has no root Jest configuration that covers its suite: its test script
  runs `backstage-cli repo test`. All four pool hashes changed, because the note on what the
  untouched search covers was corrected in every entry.
- A toolchain version that is a range or a moving name is listed as open. Vitest 4.1.12, Jest 30.4.2
  and pytest 9.2.0 are now pinned from the lockfiles at the pins. Open are node for Vitest (`lts/*`)
  and Playwright (`26`), python for pytest (`>=3.11`), ruby for RSpec (`>= 2.7.0`) and Minitest
  (`>= 3.3.5`), and rspec (`~> 3.7`): the manifests record no exact version for them.

## Evidence

Read-only GitHub API queries on 2026-12-22; each value carries its source in
`benchmarks/proof-repositories/named/`. The green-rate window is 2026-09-23 to 2026-12-21,
both days included: 90 days, the range the recorded queries ask for.

| Runner | Repository | Tests | Minutes | Green, percent | Merged PRs | Result |
|---|---|---|---|---|---|---|
| Go | jesseduffield/lazygit | 808 | 3.6 | 96.9 | 505 | passes |
| Vitest | vuejs/core | 4011 | 2.1 | 85.5 | 1394 | passes |
| Jest | react/react | 6350 | 6.4 | 93.1 | 673 | passes |
| Playwright | freeCodeCamp/freeCodeCamp | 275 | 8.0 | 75.5 | 3356 | fails tests and green rate |
| pytest | python-poetry/poetry | 1580 | 1.4 | 100.0 | 257 | passes |
| RSpec | rubocop/rubocop | 22599 | 2.3 | 98.9 | 1416 | passes |
| Minitest | rails/rails, `activesupport/` | 3652 | NOT_OBSERVED | NOT_OBSERVED | 2843 | unmeasured |

The react/react suite time covers one variant only: the five shards of the experimental development
build, summed. Its workflow runs more variants, and their total was not measured.

Rails tests on Buildkite, so the GitHub Actions formula has nothing to read.

Sealed pools, SHA-256 of each file:

| Family | Entries | SHA-256 |
|---|---|---|
| Go | 5 | `d955d50f4205e2a43cfe74d5ee64e41954f42e9580f521bbebaa7a151a7ee1a2` |
| JS/TS | 5 | `7bdd4f6ba196e2183bbf6f0b7191ccb02bf81071f4d5672c554fa4f4646ed166` |
| Python | 6 | `47b5c20be2e8bc43eaefa52628d745b4e13818fecda7c25e177a6088775989e4` |
| Ruby | 5 | `b07722c22f8a5f613f4e624b8e5ebcdb02086363fe19d49fa863de811fb8a27e` |

The untouched search read the tracked files and every blob, commit message and tag in the local
Corvint object store, which includes unpublished development history from 2026-09-18. Every match
for a pool entry is planning text that names it as a candidate. History outside that store was not
read: NOT_OBSERVED.

NOT_RUN: the real draw (`v1.0.0-rc.4` is not tagged), fault sets, replay lists and held-out
verdicts. NOT_OBSERVED: image digests, since no runner image was built. The only draw record is a
fixture under `tools/proof-repositories/testdata/`. `verify-draw` and `freeze-list` accept a
fixture to rehearse the steps and say so in their output; the list stays marked, `gate-heldout`
refuses it, and a verdict on fixture runs never exits 0.

## Consequence

The owner decides three things before the rule can be hashed: the Playwright repository; whether
Rails keeps its place with another green-rate source or gives way to Shopify/ruby-lsp, which passes
every value; and whether cancelled runs should count. The owner also creates the seven mirrors and
accepts the freeCodeCamp flows. The sealed pools must be in the commit tagged `v1.0.0-rc.4`;
otherwise the draw refuses with `pool-not-sealed-before-tag`.

## Rollback

Revert the commits. Nothing outside `tools/proof-repositories`, `benchmarks/proof-repositories`, the
specs and two `.corvint` lists changed.

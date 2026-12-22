# Proof repositories: tool, measured values and sealed pools (V1-5827, 2026-12-22)

## What was wrong

The 1.0 selection claims need public repositories that are pinned, measured against one rule and,
for the held-out part, chosen by nobody. None of that existed: no manifest, no measured value, no
pool and no gate on held-out runs (PRR-V1-001 to PRR-V1-011).

## Decision

- `tools/proof-repositories` checks manifests, fetches at a pin, seals pools, draws by seed and
  gates held-out runs. It executes no fetched content and writes to no remote.
- Five named repositories were swapped under PRR-V1-010: three primaries failed the green rate, one
  failed the test count and the green rate, and one cannot be measured by the rule:

| Runner | Primary and what failed | Replacement |
|---|---|---|
| Go | prometheus/prometheus, 331 of 426 (77.7 percent) | jesseduffield/lazygit |
| Jest | prettier/prettier, 203 of 344 (59.0 percent) | react/react |
| pytest | pydantic/pydantic, 233 of 283 (82.3 percent) | python-poetry/poetry |
| Playwright | freeCodeCamp/freeCodeCamp, 275 of 500 tests; 352 of 466 (75.5 percent) | jupyterlab/jupyterlab |
| Minitest | rails/rails, cannot be measured by the rule | Shopify/ruby-lsp |

- jupyterlab/jupyterlab for freeCodeCamp is the owner's decision, because PRR-V1-010 sends that case
  to the owner. Asked "use JupyterLab as the Playwright proof repository, with the 30-minute limit
  measured as elapsed CI time?", the owner answered on 2026-12-22: "all three approved".
- The 30-minute limit is elapsed CI time for every runner: earliest start to latest end of the jobs
  in the workflow run that runs that runner's tests. The owner's answer covers "elapsed CI time".
  Two details are ours and marked proposed in PRR-V1-001: all jobs that ran count, lint and builds
  included, because that is the literal reading and never the smaller number; and the recorded run
  has one attempt, because a later re-run adds the idle time in between.
- Shopify/ruby-lsp for Rails is an orchestrator decision under PRR-V1-010. Only a second Rails
  component would go to the owner, and this is not one. No Rails workflow on GitHub Actions runs the
  framework's tests, so neither its green rate nor its suite time has the source the rule reads.
- PRR-V1-010 gained that case, for these two criteria only. The evidence is NOT_OBSERVED with a
  reason, a date and an https URL on github.com or api.github.com whose path starts with the
  replaced repository. `check-swap` prints "cannot be measured by the rule". The tool cannot check
  that the URL shows what the reason says; a reviewer has to. Counting the missing source as a
  failure was rejected, because nothing was measured.
- cli/cli, the planned Go alternate, passes every value but is not untouched: the full ContextBench
  run of 2026-10-25 used 70 of its rows. PRR-V1-010 bars it as a swap.
- fastapi/fastapi is in no pool. Committed retrieval benchmarks ran Corvint on it, which
  PRR-V1-005 forbids. Owner decision R21 had expected it to be a candidate.
- The rule file is committed without a hash. All seven repositories pass and `hash-rule` accepts the
  rule, but the spec's Limits section wants a reviewer to confirm the Rails source URL before the
  hash, and no reviewer has confirmed all 15 workflows. The reading below is the builder's own. A
  hash cannot be taken back once it is on main, so it was not committed.
- Cancelled runs count as completed, as PRR-V1-001 is written. This is an orchestrator decision.
  Without cancelled runs the same recorded counts give prettier 98.5 percent (203 of 206),
  prometheus 77.7 (331 of 426, none cancelled), pydantic 82.9 (233 of 281) and freeCodeCamp 97.2
  (352 of 362). prettier would then need no swap; prometheus and pydantic would still fail, and
  freeCodeCamp would still fail on its test count.
- Test counts are static declarations at the pin, except freeCodeCamp and JupyterLab, whose CI logs
  print them. Suite times include setup. No suite was run for this record.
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
  and Playwright (`>=20.0.0`), python for Playwright and pytest (`>=3.11`), ruby for RSpec
  (`>= 2.7.0`), and rspec (`~> 3.7`): the manifests record no exact version for them.
- Every command that reads the rule refuses one that was hashed differently before, also after the
  hash file is rewritten or deleted. It reads every version of the hash file in the history of main
  (`origin/main` if the clone has it) and of the first candidate tag, including a version that a
  merge dropped. The tag alone is not enough, because the rule may be hashed after it. A hash that
  only an unmerged branch holds is not seen, and neither is a rule file under another path. A
  shallow clone and a repository without main are refused.

## Evidence

Read-only GitHub API queries on 2026-12-22; each value carries its source in
`benchmarks/proof-repositories/named/`. The green-rate window is 2026-09-23 to 2026-12-21,
both days included: 90 days, the range the recorded queries ask for.

| Runner | Repository | Tests | Elapsed minutes | Green, percent | Merged PRs | Result |
|---|---|---|---|---|---|---|
| Go | jesseduffield/lazygit | 808 | 12.9 | 96.9 | 505 | passes |
| Vitest | vuejs/core | 4011 | 1.4 | 85.5 | 1394 | passes |
| Jest | react/react | 6350 | 3.3 | 93.1 | 673 | passes |
| Playwright | jupyterlab/jupyterlab | 950 | 14.2 | 87.5 | 1082 | passes |
| pytest | python-poetry/poetry | 1580 | 4.4 | 100.0 | 257 | passes |
| RSpec | rubocop/rubocop | 22599 | 15.4 | 98.9 | 1416 | passes |
| Minitest | Shopify/ruby-lsp | 1033 | 25.0 | 86.7 | 289 | passes |

The first version of this table mixed single jobs and sums. Its minutes were 3.6 for lazygit (two
jobs added), 2.1 for vuejs/core (two added), 6.4 for react/react (five shards of one variant added),
1.4 for poetry, 2.3 for rubocop and 7.9 for ruby-lsp (one job each). Every value is now elapsed CI
time, and more successful runs of the window were read to see how far the recorded run is typical:

| Runner | Recorded run | Elapsed | Its jobs summed | Runs read | Median | Maximum |
|---|---|---|---|---|---|---|
| Go | 50862414538 | 12.9 | 29.1 | 12 | 15.6 | 16.6 |
| Vitest | 50928659163 | 1.4 | 5.2 | 12 | 1.5 | 1.6 |
| Jest | 50903101658 | 3.3 | 254.6 | 6 | 3.4 | 4.9 |
| Playwright | 50808139092 | 14.2 | 145.4 | 20 | 14.8 | 16.9 |
| pytest | 50818052235 | 4.4 | 56.3 | 30 | 4.4 | 6.3 with one attempt |
| RSpec | 50846088878 | 15.4 | 72.9 | 30 | 16.3 | 36.6 |
| Minitest | 50712853390 | 25.0 | 127.1 | 13 | 24.3 | 26.8 |

- rubocop: 13 of the 30 runs were pushed within about 80 seconds on 2026-12-18 and waited for
  runners; 10 of them took more than 30 minutes. Outside that group the maximum is 16.7.
- poetry: two runs that were started again later show 56.0 and 448.3 minutes, idle time included.
- ruby-lsp is the closest to the limit; its slowest job is Windows with Ruby 4.0.
- react/react: one more run, outside the six, took 7.4.

A full replay costs the summed time, not the elapsed time. For JupyterLab the summed time of all
jobs had a median of 137.3 minutes and a maximum of 158.1 over the 20 runs; an earlier search over
17 runs gave a median of 137.6 for the test shards alone. So one full replay is about 138 machine
minutes. That is the real cost to plan for, although the rule only sees 14.2.

JupyterLab, measured on 2026-12-22 at `9ae268ffc733aba7470b60bcd877e68e35c68354`:

- 950 tests: the "Running N tests" lines of the Chromium jobs. The Firefox jobs repeat 804 of them.
- Green rate 293 of 335; 28 runs were cancelled and 14 failed. Without the cancelled runs it is 293
  of 307. One filtered count returned 262 once; two full listings gave 293.
- The UI Tests workflow starts JupyterLab and waits for `http://localhost:8888/lab` before
  Playwright.
- The documentation tests check out jupyterlab/jupyterlab-demo at a moving branch, so the pin does
  not fix them. The repository variable `CI_SAVE_RUNNER_TIME` can skip the jobs on a push.
- Neither the slug, the former name jupyter/jupyterlab nor the word "jupyter" occurs in the tracked
  files at `f18ae6eaa9eef4cdfa00d1e5083e7876a724f9e8`, in the held-out pools, or in the 132359
  blobs, commits and tags of the local object store.

The search for a Playwright candidate also found siemens/ix, which passed: 1921 component tests,
10.3 minutes median, 88.7 percent green and 422 merged pull requests. The owner chose JupyterLab.

The Shopify/ruby-lsp green rate rests on a sample of only 15 completed runs, 13 of them green. One
more failure, 13 of 16 or 81.3 percent, would fail the rule. Both failed runs failed only in the
macOS job for the VS Code extension; every Minitest job passed. The Ubuntu job
with Ruby 4.0, the version the pin names, took 7.9 minutes. An earlier note gave 1095 tests: that
count came from a text search that also found test source inside heredocs. The current count uses a
Ruby parser on the 65 files the Rakefile selects.

Of the 15 workflows of rails/rails, two test release tools, none runs the framework's suite, and
Rails tests on Buildkite. The builder read the nine workflow files on main on 2026-12-22: shell
checks, labels, stale issues, releases, two tool suites and two checks that generate a new
application. Lint and RuboCop are listed but have no file on main; at the branch commit of their one
recorded run they check documentation and style. The other four are "Ruby Gem", with no file and no
runs, and three Copilot entries that GitHub provides. At the pin measured first, `activesupport/`
had 3652 static test declarations and the repository 2843 merged pull requests; its green rate and
suite time are NOT_OBSERVED.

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

Before the rule is hashed, a reviewer opens the Rails source URL and confirms that no workflow runs
the framework's tests. The owner creates the seven mirrors and accepts the JupyterLab flows. The
sealed pools must be in the commit tagged `v1.0.0-rc.4`; otherwise the draw refuses with
`pool-not-sealed-before-tag`.

## Rollback

Revert the commits. Nothing outside `tools/proof-repositories`, `benchmarks/proof-repositories`, the
specs and two `.corvint` lists changed.

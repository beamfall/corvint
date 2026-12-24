# Narrowing measurement

Release-evidence tool for `docs/specs/narrowing-measurement-v1.md` (NMS-V1). For one runner at one
Corvint commit it measures how many replayed PRs were narrowed and what share of the full suite's
recorded test time the narrowed runs cost, and judges both against a bar frozen beforehand. It is
not a product command: it computes no plan, runs no test and changes no repository.

```sh
GOTOOLCHAIN=local go build -o /tmp/narrowing-measure ./tools/narrowing-measure
GOTOOLCHAIN=local go build -o /tmp/fault-harness ./tools/fault-harness
/tmp/narrowing-measure list --root REPO_DIR --repository OWNER/NAME --pin PIN_SHA \
  --out go.pulls.json
/tmp/narrowing-measure bar-check --bar bar.json --hash bar.json.sha256
/tmp/narrowing-measure measure --bar bar.json --hash bar.json.sha256 --runner go \
  --commit CORVINT_SHA --evidence REPO_DIR/.git/corvint/evidence --manifests MANIFEST_DIR \
  --fault-harness /tmp/fault-harness --preregistration go.prereg.json \
  --preregistration-hash go.prereg.json.sha256 --set go.faults.json --seal go.seal.json \
  --results go.results.json --record go.run.json --out go.narrowing.json
```

`COMMAND --help` prints the flags and an example. Exit 0 is PASS, PUBLISH-ONLY, an OK list or a
frozen bar; 1 is any other status or a refusal; 2 is an invocation error.

`replay.sh` records the run evidence, several repositories or several clones of one repository side
by side; `replay.sh --help` has its form. It checks out and cleans the clones it is given, so it
refuses one that holds modified, untracked or ignored files, and it locks each clone and each job
name. An output directory belongs to one clean Corvint build, and each job name in it to one PR
list: another list under the same name is refused. `--timings-only` is a rehearsal: it keeps wall
times and exit statuses, and deletes everything `measure` could read and `corvint/test-run.json`,
the last receipt of `corvint test`. It refuses a clone that already has either one. Pass each
clone's store as `--evidence` and each job's directory as `--manifests`; both flags repeat. The same
manifest given twice is refused.

Pass `--bar FILE --runner NAME` when the bar says the runner's `baselineForm` is `command-report`.
Every job of that call is then for that runner. The full run runs once, as before. Afterwards the
script keeps `PR.full.report/` beside the run's manifest: the report the command wrote, the suite
list, and `run.json`, which holds the SHA-256 of both and of the manifest, the head commit and the
clone's path. The suite list is the file `corvint inventory refresh --runner NAME` writes in the
clone at that head. The script adds the report path to the clone's `info/exclude`: `corvint test`
reads a new file that git does not ignore as a changed source and ends the run as incomplete. A
report path that exists before the full run is left alone and its report is refused. A command that
rewrites a tracked report changes a source file, so that run gives no evidence at all. A missing report or suite list is named and the exit is 1, and the PR keeps its other
evidence. A run that ended with anything but 0 or 1 gives no evidence, as before. A run is not
repeated for its report, so evidence recorded without `--bar` needs a new `--out`.

A run the host cut off leaves an `INCOMPLETE` receipt. Run the same manifest again to repair it: the
complete receipt counts and the report states the other as `run-evidence-superseded`. Two cases stay
refused as `run-evidence-partial` and need a new store: two complete runs of one manifest, and a
failure or timeout before the cut that the complete run does not show.

Limit: a run stopped by its total time budget records its units as `NOT_RUN`, so a failure seen before
the stop is not in the receipt. A complete rerun then replaces it, and `agreement` counts that pull
request. Only `agreement` is affected, never the release decision. Read the first run's log before
you rerun a budget stop.

After the measurement:

- `replay` writes the selection size of each PR (NMS-V1-010). It is not miss evidence and gives no
  over-selection figure: over-selection and misses are measured for each runner by its
  fault-injection set. No command computes the over-selection figure from that set yet. The selection
  share is `NOT_MEASURED` when a plan names a unit that the full run does not, as file units beside
  one declared command do. `replay` reads no bar file and so no command report.
- `agreement` compares the runner's own outcome in the plan run and in the forced full run of each PR
  (NMS-V1-011). A PR without a forced full run is excluded and counted. `narrowedPullRequests` says
  how many compared plans were narrowed; a plan that ran in full agrees by construction.
  `agreeingByFailingPullRequests` and the message say how many PRs agree because both runs failed.
- Both need the PR list as it was frozen: committed in its repository, or with its hash given as
  `--list-sha256`. `listBinding` in the report says which. Both record the list's SHA-256 and mode.
  When fewer PRs were compared or replayed than NMS-V1-010 sets (200 for Corvint, 50 for a held-out
  repository, 100 for any other), `countStatus` is `replay-source-too-small`, the message names the
  repository and both counts, and the exit is 1.
- `release` takes the seven `measure` reports at `--candidate-commit`, the seven at `--rc-commit` and
  the owner's demotion reasons (`{"profile":"narrowing-demotions/0","reasons":{"go":"..."}}`). Every
  report must be for its named commit, on one bar and on the same fault sets, and must agree with
  itself: `release` computes the totals and the status again from the PRs and the proof in the report,
  and refuses it as `release-report-invalid` when they differ. `findings` names
  everything that holds the release and `verdict` is the first of them:
  1. `blocking-miss`: a runner regressed at the RC. A demotion reason for it is refused.
  2. `release-slip`: fewer than four runners are selective.
  3. `NOT_RUN`: a report is missing or NOT_RUN, a runner that is not selective has no owner reason,
     or no RC reports were given.
  4. `SHIP`: none of these.

  Equal commits are refused. Results measured at the candidate stand for the RC only with a
  `--carry-forward` record (REL-V1-014):
  `{"profile":"narrowing-carry-forward/0","measuredCommit":"...","rcCommit":"...","diff":"..."}`.

## Inputs

- **Bar file** (`narrowing-bar/0`): status, thresholds, and per runner the repository, its pinned
  commit and its PR list with the list's SHA-256. A bar counts as frozen only with status
  `frozen`, a matching hash file, both committed, and no earlier commit that froze other bytes
  under this or another name in the same directory. A bar frozen in another directory is not found.
  Each runner also names its `baselineForm`, the source of its full-suite times (NMS-V1-002).
  `test-durations` takes them from the full run's receipt. `command-report` takes them from the
  report the declared full command writes, and needs `report` with the repository-relative `path` and
  the `format`: `vitest-json`, `jest-json` or `pytest-junit`. No format is read for the other
  runners. A missing or unknown form is refused.
  The thresholds may be stricter than the requirement, never looser. `bar.json` here is a
  **proposal** with no repositories; every command refuses it with `bar-file-proposed` until the
  owner fills it in and sets `frozen`.
- **PR list** (`narrowing-replay-source/0`): no PR number and no head commit may repeat. Written by
  `list` from the pinned repository's own first-parent history. It finds merge commits and squash
  commits that name their PR. A PR landed as several rebased commits is not found; `unnumbered`
  counts the commits that name no PR. `--held-out-draw` builds the 50 newest PRs instead, for a
  repository the committed draw record names. The record is the `proof-repositories-draw/1` file of
  `proof-repositories draw`; one marked `fixture` is refused.
- **Run evidence**: per PR, one `corvint test` run of the plan and one full run at the same head,
  both by a clean build of the measured commit, on unmodified sources. The full run is one under
  `CORVINT_SELECTION=full` or `full:RUNNER`. Keep each run's manifest in the `--manifests`
  directory. The tool recomputes each run's result from its manifest and receipts.
- **Command report**: the `PR.full.report/` directory `replay.sh` writes beside the full run's
  manifest. One time per test file, the sum of its tests' times, gives both sides of the ratio, and a
  file with any selected test is charged whole, once. The cost of the PR is `NOT_MEASURED`, with
  `costReason` in the report, in each of these cases:

  | `costReason` | Case |
  |---|---|
  | `report-missing` | no record or no report file |
  | `report-existed-before-run` | the report path existed before the full run |
  | `report-file-outside-suite` | the report names a file that is not in the suite list |
  | `report-lacks-selected-file` | the report does not name a file the plan selected |
  | `report-lacks-suite-file` | the report does not name another file of the suite |
  | `report-lacks-suite-test` | a pytest report does not name a test the suite list holds |
  | `suite-list-not-usable` | no list, a failed lister, another commit or no test of the runner |
  | `report-not-of-this-run` | the record is for another manifest, head, runner, path or format |
  | `report-hash-mismatch` | the report or the suite list is not the recorded one |
  | `report-over-limit` | over 64 MiB, 256 levels, 20,000 files or 200,000 tests |
  | `report-unreadable` | not the named format, or a run its own report calls broken |
  | `report-path-outside-repository` | an absolute path outside the clone, or one with `..` |
  | `report-file-repeated` | one file (Vitest, Jest) or one test (pytest) given twice |
  | `report-time-missing` | a test or a file without a time, or only times of 0 ms |
  | `report-time-invalid` | a negative time or one that is not a number |
- **Fault proof**: the six files of `fault-harness verdict`. The tool runs that command itself; it
  does not accept a verdict file.

## Status

The first line that applies decides:

1. FAIL `confirmed-miss`.
2. INVALID `excluded-share-over-cap`: more than 5 percent of a baseline's tests were excluded.
3. NOT_RUN `fault-proof-build-unbound` or `fault-proof-build-stale`: a zero-miss proof that does
   not name the measured commit. `fault-harness run` names it when `--corvint` is a clean build.
4. FAIL: the proof is missing, refused, for another repository, or not zero-miss.
5. NOT_RUN `evidence-incomplete`: an input is damaged, or a listed PR has a missing, partial, stale
   or self-reported run. Every such PR is listed with its reason.
6. INVALID `replay-source-too-small`: fewer than 100 PRs were measured.
7. PUBLISH-ONLY for Playwright, RSpec and Minitest.
8. FAIL `narrowing-rate-below-bar`, `cost-ratio-above-bar` or `cost-ratio-not-measured`; else PASS.

## Limits

- Run evidence is unkeyed. The checks refuse mistakes and stale files, not someone who writes a
  consistent forgery.
- `release` reads that a carry-forward record names both commits and a diff. It does not check that
  the diff leaves the declared input paths alone, or the 14-day and two-rebuild limits of REL-V1-014.
- `replay` and `agreement` do not read the frozen bar. A committed list can still be another list than
  the one the bar names, so compare `listSha256` with the bar or pass the bar's hash.
- A declared command that serves several runners has one result, which counts for each of them in
  `agreement`.
- Go times are only right when the measured repository's test command uses `-count=1`. A cached
  package reports the time of an earlier run. The tool does not check this.
- A Go package narrowed to some of its tests is charged at the whole package's time, so its cost is
  overstated; `slicesChargedWhole` counts them.
- A full run of a runner other than Go uses the declared command, whose receipt holds no per-test
  times. Its cost ratio is `NOT_MEASURED` and it cannot pass unless its bar entry says
  `command-report`.
- Vitest writes no time for a skipped test, so a suite with one gives `report-time-missing`. A file
  whose tests are all skipped is not in Corvint's list, so a report that names it gives
  `report-file-outside-suite`.
- pytest names the file of a test only with `junit_family=xunit1`. Several pytest instances with
  different roots are read as if the report's paths were relative to the repository. A pytest report
  that lacks a listed test is not measured.
- Report times are added up before rounding, and each sum (selected and full) is rounded once to the
  nearest millisecond.

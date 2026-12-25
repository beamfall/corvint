# Fault-injection harness

Private release-evidence tool for V1-5405, contract `docs/specs/fault-injection-harness-v1.md`
(FIH-V1). It proves, per blocking runner, that the selected run (the plan `corvint affected`
produced for a PR, executed by the runner) executes every test that kills a fault put into a line
the PR changed. It generalises `tools/affected-edit-oracle`, which stays unchanged; it is not a
product command and never changes the selector or writes a source repository.

```sh
GOTOOLCHAIN=local go build -o /tmp/fault-harness ./tools/fault-harness
/tmp/fault-harness check --preregistration go.prereg.json --hash go.prereg.json.sha256
/tmp/fault-harness observe-reverts --preregistration go.prereg.json --hash go.prereg.json.sha256 \
  --rule tools/fault-harness/revert-rule.json --facts go.prs.json --root REPO_DIR \
  --clones /tmp/fh-clones --out go.candidates.json
/tmp/fault-harness select-reverts --preregistration go.prereg.json --hash go.prereg.json.sha256 \
  --rule tools/fault-harness/revert-rule.json --candidates go.candidates.json
/tmp/fault-harness generate-go --preregistration go.prereg.json --hash go.prereg.json.sha256 \
  --root REPO_DIR --pr 1234 --base BASE_SHA --head HEAD_SHA
/tmp/fault-harness generate-mutants --preregistration py.prereg.json --hash py.prereg.json.sha256 \
  --root REPO_DIR --pr 1234 --base BASE_SHA --head HEAD_SHA
/tmp/fault-harness generate-non-code --preregistration go.prereg.json \
  --hash go.prereg.json.sha256 --root REPO_DIR --pr 1234 --base BASE_SHA --head HEAD_SHA
/tmp/fault-harness seal --preregistration go.prereg.json --hash go.prereg.json.sha256 \
  --rule tools/fault-harness/revert-rule.json --candidates go.candidates.json \
  --set go.faults.json --out go.seal.json
/tmp/fault-harness run --preregistration go.prereg.json --hash go.prereg.json.sha256 \
  --set go.faults.json --seal go.seal.json --root REPO_DIR --clones /tmp/fh-clones \
  --record go.run.json --out go.results.json
/tmp/fault-harness verdict --preregistration go.prereg.json --hash go.prereg.json.sha256 \
  --set go.faults.json --seal go.seal.json --results go.results.json --record go.run.json \
  --out go.verdict.json
/tmp/fault-harness parity --root . --clones /tmp/fh-clones --out /tmp/parity.json
```

`fault-harness COMMAND --help` prints each command's flags and an example. Exit 0 means the
measurement passed, 1 a measured failure or a named refusal (`refused: CODE: detail`), 2 an
invocation or input error.

Files, each one strict JSON with a `profile`:

- `fault-harness-preregistration/1`: runner, language, repository SHA and pin date, sampling
  frame, the reverted-fix rule's path and SHA-256, operators per language, seeds, over-sample
  (at least 100), exclusion budget and rules; the Playwright flow manifest hash; a held-out
  draw record. Every command refuses `preregistration-changed` when its SHA-256 differs from
  the committed hash file (`sha256sum` format), and `held-out-not-drawn` for a held-out
  pre-registration with no matching draw record.
- `revert-rule.json`, hashed in `revert-rule.json.sha256`: the A17 reverted-fix rule. Its
  numbers are fixed; another value is refused.
- `fault-harness-pr-facts/1`: merged PRs with number, date, title, labels, whether they close a bug
  issue, base and head SHA. The operator supplies it; the harness has no network step.
- `fault-harness-revert-candidates/1`: observed facts about merged PRs that the rule reads.
  `observe-reverts` writes it from the PR facts, with three baseline runs and up to three full runs
  per revert, in one clone at the pin. A stopped run writes nothing.
- `fault-harness-fault-set/1`, sealed into `fault-harness-seal/1`; `run` and `verdict` refuse a
  set or pre-registration whose hash differs from the seal, and `verdict` refuses results that are
  not the measurement of exactly the sealed cases and faults (`fault-set-changed`,
  `results-not-sealed`) or a set sealed with fewer than 30 non-code cases. A case result must be
  one the run could have written: an `EXCLUDED` case only with reason `pin-unavailable`, no fault
  results and the recorded refusal naming its head; a `KILLED` fault names its killing tests and
  plan kind, and its misses are among its kills under a `NARROWED` plan; a `NO_KILL` fault lists no
  kills or misses; a case status agrees with its faults.
- `fault-harness-results/1` and `fault-harness-run/1`: `run` writes the run record beside the
  results with the SHA-256 of the results' compact JSON encoding, the runner, the pre-registration
  and the sealed fault-set hash; `verdict` recomputes the digest and refuses a mismatch
  (`results-digest-mismatch`). The digest is unkeyed: it refuses results edited without the record
  being rewritten, not someone who rewrites both, so it is not tamper resistance.
  The record also holds `corvintCommit`, the commit the planner binary reports for itself (`--version --json`), when
  that is a clean build of one full commit and is the same before and after the run. Otherwise the
  member is left out and `narrowing-measure` refuses the proof as unbound. The digest does not
  cover it.
  Results also hold `runnerArgv` (the argv prefix the suite ran with), `minitestScope`, and, when the
  run used them, `costMeasures` and `pins` (each observed value with the command that printed it, and
  case heads whose lockfile differs from the pin's). A fault may hold `notEvidence` (tests that failed
  with the fault but did not pass without it), `dropped` (why a `NO_KILL` fault has no kill:
  `no-confirmed-kill`, `tree-does-not-run` or `fails-without-the-fault`), `planOther` (planned units of other runners, driver
  targets and CI jobs, by kind) and `planNoTests` (planned units in which the runner found no test).
- `fault-harness-verdict/1`. `droppedReasons` splits the dropped cases by those reasons, joined with
  `+` when a case's faults differ, and `not-recorded` for older results; the printed verdict has a
  line for each.
- `proof-repositories-held-out-run/1`: `held-out-run` writes it for `proof-repositories verdict` from
  results that pass the same checks as `verdict`. A killed case is `counted` under a `NARROWED` plan
  and `refused` under a `FULL` or `UNKNOWN` one; an excluded case is an `error`. `suiteTests` is the
  smallest baseline suite and `excludedTests` the union over the baselines. `overSelected` counts
  the planned units outside the adapter's dependent units; it is reported and never blocks.

Fail-closed rules: a baseline needs three runs, and a test that does not pass in all three is
quarantined; a kill needs three of three failures of a test that passed every baseline run (or, when
the baseline ran at the pin, three runs of the PR head without the fault); a
planned unit the harness does not recognise, or cannot tie to a tracked test file of its runner, is
an error; a
faulted tree that does not build or crashes (including the runner's own test timeout) kills
nothing and is dropped; a faulted run that loses part of the outcomes (some tests report and a file
does not load, a report counts tests it does not list, or a whole run lacks a test that passes without
the fault, or a Go package breaks beside an unselected failure in another), a run without the fault that breaks, a faulted run or clone step stopped by cancellation, the harness's own wall
bound, its output bound or an unproved process cleanup, and a selected-run failure after a confirmed kill, are failed
measurements that make the verdict `INVALID`; an excluded case counts toward neither N nor the
non-code minimum of 30 measured cases; a miss is never waived.
The release sentence is printed only for a `ZERO_MISS` verdict.

`run --manifest FILE --manifest-hash FILE` refuses with `pin-mismatch`, before any case is cloned or
any test runs, when this host does not offer the manifest's pins, a pin is open or the manifest has no
pin for the runner itself. Versions are asked in a clone of the pin under `--clones`, where the suite
runs, not in the source checkout, and are read from stdout only: pytest before 7 prints its version on
stderr and needs `--observe`. They are not asked again at each PR head. `--observe NAME=COMMAND` (repeatable)
prints this host's value of a toolchain, `browserBuild` or `imageDigest`. Only the toolchain that
runs the suite has a default, and only when asking cannot fetch anything: go, pytest, `vitest` and
`jest` run directly or by `npx --no-install`, and minitest and ruby when `--minitest` starts with
`ruby`. RSpec always needs `--observe`; the refusal says why. A held-out set needs a manifest.

`--cost-measures 1` takes one baseline at the repository pin; `2` also confirms a kill by rerunning
only the failing tests (FIH-V1-010, in that order; default 0). With either, a kill counts only if the
same test passes three of three runs, selected the same way, on the PR head without the fault. With
`1` alone these are whole-suite runs, which cancel the saving; use `2`. A test that fails with the
fault but is absent or not clean at the pin is decided by the same three runs; when it does not pass
them, the case is an error, because nothing says whether the fault made it fail. A test that always
fails therefore stops every case it fails in: declare it with `--unrunnable`, or use no measure. A test
the PR adds that disappears with the fault is an error with no measure and under `2`, which compares the
first faulted run with one whole run of the PR head without the fault, made once per head (three when a
test is absent, so that a name that changes from run to run is not taken for a lost test); under `1` it
is one unless the fault has no other kill.

Every runner but Playwright has an adapter. `--go-test` sets the argv prefix that runs `go test` (Corvint runs use
the repository's heavy wrapper, as the oracle's corpus does). `--pytest` sets the argv prefix that
runs pytest (default `python -m pytest`); the pytest adapter selects node IDs and reads pytest's
JUnit XML report through the compiled-in runner contract (PYR-V1-010), and its dependent units are
every collected test file, a conservative superset.

`--vitest`, `--jest`, `--rspec` and `--minitest` set the argv prefixes of the other adapters
(defaults `npx --no-install vitest run`, `npx --no-install jest`, `bundle exec rspec`,
`bundle exec ruby -Itest -Ilib`). A test is `UNIT#NAME`, with the unit as the results list the plan
(`corvint affected` prints it as `typescript:<runner>:<file>`, or `ruby:<runner>:<file without .rb>`):

| Runner | Unit | Name |
|---|---|---|
| vitest, jest | `<runner>:<file>` | escaped describe and test titles joined by `::` |
| rspec | `rspec:<file>` | example position, `[1:2]` |
| minitest, Rails tests included | `minitest:<file>` | `Class#method` |

A case stops with an error naming the files when Vitest or Jest ran a test file that `corvint affected`
prints as `typescript:unknown:<file>`: the planner could not tell its runner, which is a planner defect
and not a miss. A clone holds no `node_modules`; put or link one in the `--clones` directory, where
Node also looks.

Vitest, and Jest when the contract cannot prove a name pattern, run whole files; results outside the
selection are dropped. Minitest runs one process per file. Its whole suite is every file the planner
classes as a Minitest test, so name fixtures that are not tests with a repeatable
`--minitest-scope !PATH` (or the suite's own files with `--minitest-scope PATH`). A planned file outside
that scope is reported on stderr and not run. Any other `.rb` file under a `test` directory, or named
`*_test.rb`, that the planner does not list stops the whole run with its name, because a test in it could
never show as a miss: leave out one that holds no tests, such as `--minitest-scope '!test/test_helper.rb'`.

The harness turns off the settings that end a run early: `--bail=0` for Vitest and Jest, `--maxfail=0`
and `--continue-on-collection-errors` for pytest, `--no-fail-fast` for RSpec. A crash, a missing or truncated report, a file that does
not load, no tests, an exit status that is not 0 or 1 or that the outcomes do not explain, or a selected test with no result is an
error of that run, never an outcome. In a faulted run it makes the case an error when other tests did
report; when nothing reported, the tree does not run and the case is dropped. RSpec runs nothing when one
file does not load, so there it is always an error. A Go package that does not build, panics or times out
still drops the case beside packages that report, unless one of those reports the failure of a test the
plan does not select: then the case is an error, because dropping it would hide the miss. So is a case
whose later faulted run breaks after such a failure. A runner that dies before it writes any report, as
pytest does on `os._exit` or a segmentation fault, shows no test at all, so that case is dropped. Dependent units are every test file, as for pytest.

Runner commands are trusted operator
input with process-group containment, not a sandbox. Clones are private, removed after each case,
and refused when the destination exists.

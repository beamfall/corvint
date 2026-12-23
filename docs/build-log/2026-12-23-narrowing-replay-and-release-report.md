# 2026-12-23: narrowing replay script, release report and planner commit

Tickets V1-5828 and V1-5829. Both stay open.

- `fault-harness run` writes `corvintCommit` in the run record when `--corvint` is a clean build and
  names the same commit before and after the run. Otherwise it leaves the field out and says so. The
  tool that reads it then answers NOT_RUN, which is safer than a commit nobody can confirm.
- `replay.sh` runs each case as a dry run that writes the manifest and then a run that reads it.
  `corvint test --manifest` is an input on a real run, so one call cannot record both.
- The replay takes `script/heavy.sh` slots with `--admit-only` and leaves the slot count alone. The
  timing starts after the slot is given, so a busy host does not count as test time.
- `timeout` leads its own process group, so the inner shell passes a stop on to it. The first
  rehearsal left a test run going after the script had ended.
- A rehearsal deletes its manifests, receipts and logs. The thresholds are not frozen yet, and a
  sample that shows selection counts could shape them.
- `replay` reports over-selection as `NOT_MEASURED`. NMS-V1-010 asks for the figure, and no
  requirement says which selected test was not needed. A definition needs an amendment.
- `release` refuses a demotion reason for a runner that was selective at the candidate commit and
  regressed at the RC. It cannot tell a reason written before the freeze from one written after, so
  the refusal covers both.
- Per-test times for full runs of runners other than Go are still missing. The full run uses the
  declared command, and its output is not read. An amendment or a contract full run is needed.

## Repairs after the first review

- A missing or NOT_RUN report is NOT_RUN in the release report, also when the owner gave a demotion
  reason. NMS-V1-007 says to record every runner without PASS as DEMOTED, but an absent report could
  hide a regression, which the same requirement never lets be demoted.
- `findings` lists everything that holds the release, and the verdict is the first of them. A blocking
  miss would otherwise hide the `release-slip` that NMS-V1-007 also asks for.
- Only Playwright, RSpec and Minitest count as selective with PUBLISH-ONLY (NMS-V1-003).
- A carry-forward record is read for its two commits and a named diff. The check of the declared input
  paths and of the age needs data that no report holds yet.
- `agreement` takes the forced full run as the other side, never a plan that happened to run in full.
  It compares the runner's own tests. A plan that selected nothing for the runner counts as a pass, so
  a failing full run disagrees.
- NMS-V1-011 sets no minimum. `agreement` applies the counts of NMS-V1-010, and still writes the
  figure when it falls short.
- The refusal of a manifest given twice also applies to `measure`, which reads the same evidence.
- `replay.sh` refuses a clone with any file it would delete, ignored files included, and cleans up
  after its own runs so that the next call accepts the clone. A marker file was the other choice; it
  would not have shown the owner what is about to go.
- An output directory names its Corvint build in `corvint-commit`. Results without that file are
  refused, because nothing shows which build made them.

## Repairs after the second review

- `replay` and `agreement` take a PR list only when HEAD holds the same bytes or the caller names its
  SHA-256. They do not read the bar, because the soak-window list is not in it.
- No two PRs of a list may name one head commit. The runs are found by head, so one pair of runs would
  otherwise count for each of them.
- A complete receipt replaces an `INCOMPLETE` one of the same manifest shard, and the report states
  it. A failure or timeout seen before the cut must show in the complete run too. Otherwise a rerun
  could remove a result nobody liked. Two complete receipts stay refused for the same reason.
- `release` computes each report's totals and status again with the functions `measure` uses, instead
  of a second list of rules. A report does not say whether a store was damaged or its list was short,
  so the statuses those two give are accepted as well. Neither one is a PASS.
- A rehearsal refuses a clone that has a `corvint/test-run.json` and deletes the one it makes. Moving
  the old file aside was the other choice; a stopped script could then lose it.
- `replay.sh` records the list hash for each job name in `OUT/.NAME.list`. It resumes by PR number, so
  another list with the same numbers did nothing and exited 0. Results without that record are refused.

## Owner decisions

- 2026-12-23: the owner accepted the amendments of NMS-V1-002 (a baseline form for each runner) and
  NMS-V1-010 (over-selection comes from the fault set, not from the replay). Neither is built yet.
- 2026-12-23: the owner confirmed that `agreement` applies the counts 200 for Corvint, 100 for
  Beamfall and 50 for each proof repository. The text of NMS-V1-011 does not change.

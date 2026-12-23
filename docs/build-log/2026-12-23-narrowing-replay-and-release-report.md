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

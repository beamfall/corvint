# Agent hook commands (V1-5830, 2026-12-22)

Tasks 4 and 5 of change `agent-packages`: `corvint agent hook`, `corvint agent manifest` and
`corvint agent doctor`. The upstream facts behind each payload are in
`docs/build-log/2026-12-22-agent-upstream-check.md`; the page behind each fixture is in
`internal/agenthook/testdata/SOURCES.md`. No agent host was installed or run.

## Decisions

- **The planner is a child process.** The hook runs the `corvint affected` command of its own
  binary and reads the plan's JSON, so the report and the command cannot answer differently. The
  child is killed when the budget ends. Rejected: calling the planner in the same process, where a
  slow plan cannot be stopped.
- **No repository and a broken repository differ.** With no `.git` in any parent directory the
  end-of-turn hook prints nothing. With one that Git cannot read it prints "UNKNOWN, run all"
  (`repository-unavailable`).
- **Loop guard by tree digest.** Session state holds one SHA-256 of the working tree that was last
  reported. AGT-V1-022 lists paths, commit SHAs and timestamps only, and AGT-V1-013 needs to know
  whether the tree changed. The digest holds no content and is the least that serves both.
- **The report is recorded before it is printed.** Two end-of-turn hooks that run at the same time
  print one report. When it cannot be recorded, the loop guard cannot hold either, so the hook
  prints "UNKNOWN, run all" (`session-state-unavailable`) without a block.
- **Recorded paths only widen.** A recorded edit that the diff does not show (an ignored file, or
  one marked assume-unchanged) is planned on its own. When the plan cannot account for it the
  report is "UNKNOWN, run all" (`recorded-path-outside-diff`).
- **No start commit is filled in later.** A session whose start was not seen gets
  "UNKNOWN, run all", never a diff against today's HEAD.
- **Compaction writes no state, and a fork gets its own.** A resumed session keeps its start
  commit.
- **Exit 2 is for a malformed command line only.** An event or a host this binary does not know
  exits 0 with no output, because a newer host may send either to an older binary.
- **`doctor` exits 1 only when a check is FAIL.** A warning, such as a host that is not installed,
  exits 0.
- **Receipts count for the same tree only.** A receipt written before the same content was
  committed reads as "no receipt". The text never says that a test did not run.

## Limits

- OpenCode's `file.edited` and `tool.execute.after` document no path field that the hook can rely
  on, so an OpenCode edit records nothing. The end-of-turn diff still finds it. The mapping covers
  OpenCode's V1 plugin API; V2 removed `file.edited` and `session.compacted`.
- Pi's `tool_execution_end` carries no input, so only `tool_result` records an edit.
- `Stop` returns a block whenever the diff is not empty and this tree was not reported, as
  AGT-V1-013 says. That includes a turn whose tests all have a passing receipt, a selection of no
  test and a tree that was dirty before the session began.
- The budgets are the accepted ones. End-of-turn latency is not measured here (task 9).

## Evidence

`internal/agenthook` tests each host and event against the fixtures, with a planner double, and
`cmd/corvint/agent_test.go` runs the commands on real Git repositories with the real planner.
`TestAGTV1013ReportMatchesAffected` compares the report with `corvint affected --base` for eleven
changes in several languages. HOME and the cache directory are temporary in every test.

Rollback: revert the commits, or set `CORVINT_HOOKS=off`. No existing format changed.

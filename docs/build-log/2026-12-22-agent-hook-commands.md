# Agent hook commands (V1-5830 and V1-5840, 2026-12-22)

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
- **Loop guard by tree digest.** Session state holds a SHA-256 of each working tree that was
  reported. AGT-V1-022 listed paths, commit SHAs and timestamps only, and AGT-V1-013 needs to know
  whether the tree changed. The digest holds no content and is the least that serves both. The owner
  accepted the amendment that names it, its random ID and the `incomplete` marker on 2026-12-22.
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
- **`agent hook` never exits 2 for a host.** A host reads exit 2 as a block, so a usage error exits 0 with its
  message on stderr, also when the error is in an option before `agent hook` or in a profile
  setting, and a panic exits 0. An event or a host this binary does not know exits 0 with no
  output, because a newer host may send either to an older binary. `manifest` and `doctor` keep
  exit 2. So does a hook call with undefined options and no event, `--host` or `--supported`: no
  registration has that form, and `TestCMPV1003CorvintExitCodes` requires exit 2 for an undefined
  option on every command (CMP-V1-003).
- **`doctor` exits 1 only when a check is FAIL.** A warning, such as a host that is not installed,
  exits 0.
- **A receipt counts only when it can account for the tree, ignored files aside.** A receipt
  records a commit and the changed paths Git reports. A file outside both can change without the
  receipt showing it, so the hook says of no test that it passed when the tree has a submodule, a
  nested repository, or a tracked file with the assume-unchanged or skip-worktree bit; when the
  session state is incomplete or has no start commit; or when an edit was recorded that Git does not
  show. The report says so with the reason (`receipts-not-accountable` for the files, the reason
  code of the session state otherwise), and says that a passing run does not clear the flag; "no
  receipt" alone sent the agent back to tests that had passed. An UNKNOWN report counts only a full run and says that.
  Rejected: comparing file times with the receipt, because a receipt has no start time and a tool
  can set a file time.
- **Ignored files do not stop a receipt (owner, 2026-12-22, V1-5840 choice b).** Under the first rule a
  repository with `node_modules` never had a receipt that counted. Now the receipt counts, and every report
  that counts one adds "Git-ignored files were not checked for changes since the run". The sentence is about
  ignored files only. It is said whether or not the tree still has such a file, because the run may have had
  one that is gone now, and no receipt records that. An ignored directory that is itself a repository stays
  strict. One deeper inside an ignored directory is not looked for, because that means walking all of
  `node_modules` in the budget of the hook; the sentence covers it. After a compaction with nothing pending
  the hook prints nothing, as AGT-V1-018 says, so it makes no claim that needs the sentence. A recorded edit
  of an ignored path keeps the strict rule when its file is gone, because the tests may have run with it.
  Detecting such a change needs the digests of ignored files in the receipt, a format change.
- **A turn whose selected tests all passed is not held open (owner, 2026-12-22, V1-5840).** Claude Code
  and Codex document `systemMessage` as a common hook output field that is shown to the user, and
  hold a turn open only for `"decision": "block"`, so the report goes there. Sources, read
  2026-12-22: `https://code.claude.com/docs/en/hooks.md` ("Stop decision control": omit `decision` to
  let the agent stop) and `https://learn.chatgpt.com/docs/hooks.md`. That a Codex turn ends after a
  reply with `systemMessage` only follows from that page and is not stated there; neither host was
  run. A plan that is partly unknown holds the turn, because its selected tests are not all that the
  change needs.
- **Only an outcome that covers a test proves that it passed (V1-5840 review).** The first version took a
  passing run of the whole plan as proof for every selected test. Such a run leaves out make targets, CI
  jobs, languages declared without a command and `--line-index` exclusions, and it records a declared
  language as one outcome. So `internal/sessiontest/covers.go` says what an outcome says about a unit:
  that unit, its declared language, or one contract case or runner instance of its file, which counts
  only from a run of the whole plan. The newest receipt that says anything decides. Tests that `corvint
  test` does not run are marked "not run by corvint test". An outcome that may or may not include the
  test (a Gradle task, a pytest file beside a Python module) never passes it, and its failure withdraws
  an older pass. A failed nested Go module beside a pass of the package's own unit does not. A `corvint
  watch` receipt names no version, so its passes do not count; its failures do.
- **No child outlives the hook.** Each Git read runs in a process group of its own and ends with the
  hook's budget or signal. The planner gets SIGTERM, then after a grace period it is stopped, its
  children are killed with the groups they lead, and it is killed. Four Git probes that the planner
  shares with `affected` take no context; they stay in the planner's group and end with it.
- **State is append-only, with two exceptions.** Hooks of one session run at once, so the file is
  created only where there is none, expired state is started over by a record after a gap longer
  than the lifetime, and the first start record counts. Each report record has a random ID, and the
  hook whose record is first reports. A forked session replaces the file: its state is new by
  definition. So does expired state with no room for a start record, and the new state is then
  marked incomplete. A hook whose record went to a replaced file writes it to the new one, at most
  four times; after that the session is marked incomplete. Rejected: a lock file, which a killed
  hook can leave.
- **Names that could read as prose are quoted.** A path or a test name with a space, a quote, a
  backtick, an angle bracket, a control character or invalid UTF-8 is quoted in a report.
- **The block and the passing report are two records.** The block of a tree is claimed only when the
  verdict holds the turn. A passing report is recorded as `<digest>/passed`, so it is printed once and
  leaves the block for a later failure. Rejected: releasing a claim, which two hooks at once can undo
  for each other.
- **Records are read in write order, the unreadable ones in their place.** `log.jsonl` is read before
  the records, because the store's snapshot has no place for a record it could not read. A run stored
  between the two reads counts as newer. Without a place, the record counts as the newest until the
  next `corvint test` rebuilds the log, so it does not hold later turns for good.
- **The receipt says what the line index left out.** `lineNarrowed` is new and absent when empty. The
  argument `^$` alone does not tell a line index from the typed test selection (TSP-V0-006).
- **A pass counts only from the running binary (final V1-5840 check, proposed).** The hook compares the
  receipt's `tool` with the text `corvint test` writes, version and build. Another build may have selected
  or recorded less. A failure or a lost outcome in such a receipt still withdraws an older pass, and an
  older pass of the running binary still counts beside it.
- **A package that only had to build does not hold the turn (final V1-5840 check, proposed).** The run says
  so, not its arguments: each launched go invocation of a receipt lists in `untested` the units that did not
  fail and started no test. The report marks them "built only, no test ran" and leaves out the sentence that
  every selected test passed. An older run of its tests on the same tree still counts as a pass. An edit of
  comments only is such a case, and so is a pattern that matches only a test which build constraints leave
  out. The alternative for the owner is to hold the turn once per tree state.
- **A receipt without a usable `untested` falls back to the pattern `^$`.** Any other pass of a go run then
  counts, marked "the receipt does not say whether a test ran", without the sentence about every test. The
  hook reads a value of another type as missing and keeps the rest of the receipt. The strict reader of
  `verify-shards` refuses such a value. An older binary refuses a receipt with the new member, as it did for
  `testId` and `lineNarrowed`.
- **A run without a test clears nothing (final V1-5840 check, proposed).** After a failure, a unit that did
  not end, lost outcomes or a damaged record, only a run with a test clears the package. The narrowed run
  would only build again, so the report then names `CORVINT_SELECTION=full corvint test`.
- **An Example without an output comment is not a test name.** `go test` compiles it and never runs it, so a
  pattern of it matched nothing. No package is lost: a change confined to such an example runs its package
  whole when the changed test files name no other test. A change of the function it calls builds the package.
- **The receipt contract gained the member.** `untested` is in the documented member list and the fixture of
  `corvint-test-run/0`, as the contract test asks for an addition (CMP-V1-004).
- **Receipts count for the same tree only.** A receipt written before the same content was
  committed reads as "no receipt". The text never says that a test did not run.

## Limits

- OpenCode's `file.edited` and `tool.execute.after` document no path field that the hook can rely
  on, so an OpenCode edit records nothing. The end-of-turn diff still finds it. The mapping covers
  OpenCode's V1 plugin API; V2 removed `file.edited` and `session.compacted`.
- Pi's `tool_execution_end` carries no input, so only `tool_result` records an edit.
- A repository whose make targets or CI jobs are selected has every changed tree held once, also after all
  tests that `corvint test` runs have passed. Gradle tasks and some Python modules are held in the same way,
  because their outcomes do not name the selected test.
- A changed file that no test covers (`uncovered` in the plan) is not an unknown part. It does not hold the
  turn when the selected tests passed, and the report counts it among the changed paths without naming it.
- Apart from a turn whose selected tests all passed, `Stop` returns a block whenever the diff is not
  empty and this tree was not reported, as AGT-V1-013 says. That includes a selection of no test, a
  tree that was dirty before the session began and "UNKNOWN, run all". The owner has not decided
  those cases.
- A change to an ignored file after a run is not detected. The report says that ignored files were
  not checked, not that one changed. It also does not make a new tree state, so it alone gives no second
  report.
- When the evidence of a failing run cannot be stored (`run-evidence-write-failed`), the older pass stays
  the newest record.
- The next writer rebuilds a damaged log and drops what it cannot place. A damaged record that is gone
  no longer holds a test. That is the store's behaviour (RVD-V1-010), not changed here.
- A run that was killed leaves no receipt, so an older pass on the same tree still counts.
- After an update of the binary, tests that passed on the same tree have to run once more. Builds without a
  stamped build number all report build 0, so two of them with one version look the same. A build from a
  dirty tree carries the stamp of its clean commit, so it looks the same as that commit's build.
- A package with no test (`NO_TESTS`) counts as passed, as in `corvint test`, and is marked "built only".
- A package whose only selected test calls `t.Skip` counts as one that ran a test.
- After a block, a later pass on the same tree is not reported.
- The budgets are the accepted ones. End-of-turn latency is not measured here (task 9).

- SIGKILL of the hook itself cannot be handled: the children end on their own limits then. On
  platforms other than Linux and macOS the hook ends the planner only, not its descendants.
- A session whose state expired and that resumes at the moment another session's start removes
  expired files can lose that state. Its next report is "UNKNOWN, run all".
- A session whose start was not seen stays at `no-start-commit` until it ends. Recording HEAD at the
  first end of turn would hide the commits made before it.
- On macOS a recorded path that differs from Git's in case or Unicode form counts as an edit Git
  does not show. That widens the report.

## Evidence

`internal/agenthook` tests each host and event against the fixtures, with a planner double, and
`cmd/corvint/agent_test.go` runs the commands on real Git repositories with the real planner.
`TestAGTV1013ReportMatchesAffected` compares the report with `corvint affected --base` for eleven
changes in several languages. HOME and the cache directory are temporary in every test.
`TestAGTV1015NoProcessSurvives` hangs each kind of Git child, ends the hook by its budget and by a
signal, and finds every planted process gone. `TestAGTV1022ConcurrentFirstStops` and
`TestAGTV1022ConcurrentFirstEdits` pass 50 runs with the race detector.

Rollback: revert the commits, or set `CORVINT_HOOKS=off`. No existing format changed.

2026-12-23: the owner accepted the V1-5840 texts of `AGT-V1-013`, `AGT-V1-014`, `AGT-V1-018`,
`AGT-V1-022`, `STR-V0-010`, `STR-V0-011` and `STR-V0-063`. A package that was only built does not
hold the turn.

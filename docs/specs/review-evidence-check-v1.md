# Review Evidence Check V1

Owner: Russell Lewis
Date: 2026-12-22
Intent status: accepted by the owner on 2026-12-23 (change `review-evidence-check`; V1-5837)
Delivery status: experimental; partial
Health: KEEP
Authoritative inputs: change folder `docs/specs/openspec/changes/review-evidence-check/`
(`proposal.md`, `design.md`, `tasks.md` and `specs/review-evidence-check/spec.md`).

## Agent digest
- Claim: `corvint review` recomputes the affected plan and reports whether recorded evidence covers it; missing or stale evidence is never clean.
- Status: accepted by the owner on 2026-12-23 (change `review-evidence-check`; V1-5837) / experimental; partial
- Exists: the command, its `corvint-review-check/0` body, the consumer contract and the preview tool `corvint.review` on `corvint mcp`; no Tasks gate consumer yet.
- Blocked on: the Tasks gate and GitHub Action consumers (changes `tasks-integration` and `github-action`).
- Read next: Requirements; Failure modes; Delivery record.

## User and boundary

The user is a reviewer, or a tool acting for one, who wants to know whether the evidence already
recorded for a commit range covers what the range changed. This spec is the canonical home of
requirements RVE-V1-001 to RVE-V1-010, copied from the change's delta. Decisions and rollback stay
in the change's `design.md`, which owns them.

`corvint review --base FULL_SHA [--ticket ID] [--receipt FILE ...] [--docs-check FILE]` runs no
test, records nothing and selects nothing for any other command. It is a preview: no release gate
or release-blocking report may require it. Commands that block read `corvint affected` plus the
receipt.

## Requirements

- `RVE-V1-001`: (accepted 2026-12-23 by the owner; delivery experimental; preview) The plan is recomputed, not trusted

`corvint review` MUST recompute the affected plan for the range and MUST NOT take the selection
from a receipt.

**Scenario: Receipt with a narrow selection**
- WHEN a receipt ran fewer tests than the recomputed plan selects
- THEN each missing test is reported as `selected-not-run`

- `RVE-V1-002`: (accepted 2026-12-23 by the owner; delivery experimental; preview) Selected tests must have passed on the head tree

A test selected for a changed line MUST be reported as `selected-not-run` unless a receipt bound to
the head tree records it as passed. A pass counts only when the receipt records the run settings of
STR-V0-010 and each one recorded as changed is set by the recorded command itself or cannot change
which tests run. A failure recorded for the head tree MUST win over a pass. When receipts are
counted, the body MUST say that files Git ignores were not checked.

**Scenario: Test failed**
- WHEN the receipt records a selected test as failed
- THEN the finding is `selected-not-run` with reason `failed`

**Scenario: Run narrowed by the caller**
- WHEN a selected test passed in a run whose `GOFLAGS` came from the shell and held `-short`
- THEN the finding is `selected-not-run` with reason `settings-not-declared: GOFLAGS`

**Scenario: Failed run beside a pass**
- WHEN one receipt records a selected test as passed and another of the head tree records it as
  failed
- THEN the finding is `selected-not-run`

- `RVE-V1-003`: (accepted 2026-12-23 by the owner; delivery experimental; preview) Untested variations of changed flows

A changed flow MUST produce `untested-variation` for each variation with no linked test or whose
linked tests have no passing outcome.

**Scenario: Variation without link**
- WHEN a changed flow has a variation with no accepted link
- THEN that variation is reported

- `RVE-V1-004`: (accepted 2026-12-23 by the owner; delivery experimental; preview) Unassigned E2E tests

Each inventory E2E test without an accepted, non-stale link MUST be reported as `unassigned-e2e`.
This holds with or without a flow declaration: without one no test has a link. When the head uses
Playwright and its tests cannot be listed, the inventory MUST be `NOT_OBSERVED`.

**Scenario: New Playwright test**
- WHEN the range adds a Playwright test with no link
- THEN it is reported as `unassigned-e2e`

**Scenario: No flow declaration**
- WHEN the head has a Playwright test and no flow declaration
- THEN the test is reported as `unassigned-e2e`

- `RVE-V1-005`: (accepted 2026-12-23 by the owner; delivery experimental; preview) Stale docs through a file

Stale claims MUST come only from a saved docs check file bound to the head revision; without one,
or when corvint-docs is absent, the kind is `NOT_OBSERVED`. A `NOT_OBSERVED` docs input MUST NOT
block `CLEAN`, so a testing-only install can reach `CLEAN`. `stale-docs` findings MUST be marked
advisory in the body and MUST NOT change the verdict; a consumer fails on them only when its
opt-in setting is on.

**Scenario: No docs check file**
- WHEN `--docs-check` is not given and every other input is observed with no finding
- THEN the inputs list shows docs `NOT_OBSERVED` and the verdict is `CLEAN`

- `RVE-V1-006`: (accepted 2026-12-23 by the owner; delivery experimental; preview) Ticket criteria without evidence

With `--ticket ID`, each acceptance criterion with no recorded evidence MUST be reported as
`criterion-without-evidence`. Recorded evidence counts for a criterion only when it names that
criterion by number, as in `criterion 2`. The `criteria` input is always `NOT_OBSERVED` in this
version, so a review with `--ticket` is never `CLEAN`.

**Scenario: One criterion has a receipt**
- WHEN a ticket has two criteria and evidence is recorded for one
- THEN the other is reported

- `RVE-V1-007`: (accepted 2026-12-23 by the owner; delivery experimental; preview) Verdict and exit code

The verdict MUST be `CLEAN` only when no input other than the docs input is `NOT_OBSERVED` and no
non-advisory finding exists (the docs input follows RVE-V1-005). A receipt listed as `NOT_COUNTED`
gives no pass and does not block `CLEAN`. The verdict MUST be `INCOMPLETE` when any other input is
`NOT_OBSERVED`, which includes a `FULL` or `UNKNOWN` plan of which not every unit passed, and
`FINDINGS` otherwise, with exit codes 0, 3 and 1. The body MUST name each changed language declared
to have no test suite and state each changed unit the plan has no test for; neither changes the
verdict. A default receipt of the head tree that `--receipt` leaves out MUST be named when it
failed, cannot be read or is newer than the named receipts; one that failed or cannot be read is a
missing input.

**Scenario: All inputs, no findings**
- WHEN all inputs are present and every check passes
- THEN the verdict is `CLEAN` and the exit code is 0

**Scenario: Failing receipt left out**
- WHEN `--receipt` names a passing receipt and a default receipt of the head tree failed
- THEN the body names the default receipt with reason `left-out-failing` and the verdict is not
  `CLEAN`

- `RVE-V1-008`: (accepted 2026-12-23 by the owner; delivery experimental; preview) One body for all consumers

Every consumer of `review` (the Action comment and the Tasks completion gate) MUST read the same
`corvint-review-check/0` body. Each consumer MUST treat the body as advisory unless its opt-in
setting makes it blocking. The agent end-of-turn report is not a consumer; it reads `corvint
affected` and receipts (AGT-V1-013).

**Scenario: Tasks gate without opt-in**
- WHEN a ticket gate records `review` for the ticket's range and the policy has no opt-in
- THEN it stores the body's digest and its result is set by `affected` plus the receipt, not by
  the verdict

**Scenario: Tasks gate with opt-in**
- WHEN the policy opts in and the verdict is `FINDINGS`
- THEN the gate fails and names the findings

- `RVE-V1-009`: (accepted 2026-12-23 by the owner; delivery experimental; preview) Preview, deterministic, read-only; old review removed

The check MUST be labelled preview, MUST be byte-identical for identical inputs, MUST write
nothing, MUST NOT be a release gate, MUST NOT be required by any release-blocking gate or report,
and the guidance-based review MUST be removed.

**Scenario: Repeated run**
- WHEN the check runs twice on the same inputs
- THEN both outputs are byte-identical and `git status` shows no change

- `RVE-V1-010`: (accepted 2026-12-23 by the owner; delivery experimental; preview) One MCP table row

If `review` is offered over MCP, its server, tool name, input schema, output profile and error
codes MUST be those of its row in the table of change `mcp-tool-table`.

**Scenario: Tool list**
- WHEN a client lists the tools of both servers
- THEN any `review` tool appears only on the server its table row names, with that row's schema

## Reason codes

A reason is a code, for some codes followed by `:` and the first detail. A changed binding of a docs
check gives that check's own state and reason instead. Unless the meaning says otherwise, a code on
an input means `NOT_OBSERVED` or, for the first two, `NOT_COUNTED`.

| Where | Code | Meaning |
|---|---|---|
| `receipt` input | `tree-mismatch` | The receipt is of another tree. Its outcomes are not counted. |
| `receipt` input | `dirty-source` | The receipt is of a tree with uncommitted edits. Its outcomes are not counted. |
| `receipt` input | `source-digest-mismatch` | The receipt's source identity does not match its own digest or revision. |
| `receipt` input | `receipt-incomplete` | The run was incomplete. Only its failures are kept. |
| `receipt` input | `adapter-unregistered` | This build does not know the adapter of an invocation. Only failures are kept. |
| `receipt` input | `failure-not-shown` | The run failed and an invocation, or the receipt, does not say which unit failed. |
| `receipt` input | `unreadable` | The default receipt cannot be read or decoded. |
| `receipt` input | `left-out-failing` | `--receipt` leaves out a default receipt of the head tree that failed. |
| `receipt` input | `left-out-unreadable` | `--receipt` leaves out a default receipt that cannot be read or fails its own digest. |
| `receipt` input | `left-out-newer` | `--receipt` leaves out a newer default receipt of the head tree that did not fail; it may be incomplete. This does not block `CLEAN`. |
| `receipts` input | `no-receipt` | No receipt was found. |
| `receipts` input | `no-counted-receipt` | Receipts were found and none counts. |
| `receipts` input | `too-many-receipts` | There are more than 256 default receipts, so none was read. |
| `receipts` input | `unplanned-unit-failed` | A unit outside the recomputed plan failed on the head tree. |
| `receipts` input | `ignored-files-not-checked` | Said with `OBSERVED`: receipts are counted, and no receipt says whether the run read a file Git ignores. The first such file present now is named. |
| `plan` input | `plan-error` | The planner reported an error. |
| `plan` input | `self-binary-unverified` | The build source of this binary could not be compared with the checkout. |
| `plan` input | `hidden-worktree-state` | A path is marked assume-unchanged or skip-worktree, so Git may hide an edit. |
| `plan` input | `plan-incomplete` | The plan says it does not hold everything the change needs. |
| `plan` input | `units-excluded` | The plan excludes units it cannot run. |
| `plan` input | `full-set-not-covered` | The plan is the full set, or a kill switch is active, and not every unit passed. |
| `plan` input | `plan-scope-unknown` | The plan has a scope this build does not know. |
| `plan` input | `no-suite` | Said beside the scope: these changed languages are declared to have no test suite. This does not block `CLEAN`. |
| `plan` input | `no-test` | Said beside the scope: the plan has no test for these changed units. This does not block `CLEAN`. |
| `checks` input | `checks-not-run` | The plan names a check outside the test runners, which leaves no receipt. |
| `flows` and `inventory` inputs | `not-declared` | Said with `OBSERVED`: the head has no flow declaration. |
| `flows` and `inventory` inputs | `flows-declaration-invalid` | The flow declaration cannot be read. |
| `flows` and `inventory` inputs | `flows-declaration-removed` | The range removes the flow declaration. |
| `flows` and `inventory` inputs | `e2e-not-planned` | The planner gave no E2E plan for a declared repository. |
| `flows` and `inventory` inputs | `flow-intents-unreadable` | The flow intents of the head cannot be read. |
| `flows` and `inventory` inputs | `results-too-large` | The counted outcomes are too large for the flow join. |
| `flows` and `inventory` inputs | `results-unreadable` | The flow join refused the counted outcomes. |
| `flows` and `inventory` inputs | `flow-status-failed` | The flow status could not be computed. |
| `flows` and `inventory` inputs | `flow-status-truncated` | The flow status dropped test rows, so a gap may be hidden. |
| `flows` and `inventory` inputs | `flow-links-unreadable` | The flow links could not be evaluated. |
| `flows` and `inventory` inputs | `e2e-plan-full`, `e2e-plan-unknown` | The E2E plan is not bounded and passing every unit does not settle it. |
| `flows` and `inventory` inputs | `reach-unknown` | What the change reaches is not proved, and a flow outside the known reach has a gap. |
| `flows` and `inventory` inputs | `inventory-not-derived` | The E2E tests of the head could not be listed, or the head uses Playwright and no test file was found. |
| `docs` input | `not-requested` | `--docs-check` was not given. |
| `docs` input | `revision-mismatch` | The docs check is of another revision. |
| `docs` input | `output-not-checked` | Said with `OBSERVED`: the docs check did not compare the generated output. |
| `criteria` input | `ticket-not-found` | Neither this checkout nor the main one holds the ticket. |
| `criteria` input | `no-criteria` | The ticket has no acceptance criteria. |
| `criteria` input | `no-criterion-evidence` | The ticket has no evidence at the current acceptance revision. |
| `criteria` input | `evidence-not-per-criterion` | The ticket records its evidence as statements for the ticket, and whether one shows its criterion is not read. As a finding's reason: no statement names this criterion. |
| `selected-not-run` finding | `not-run` | No counted receipt holds an outcome of the test, or it says the test did not run. |
| `selected-not-run` finding | `failed` | The test failed, timed out or did not build. Also a reason of `untested-variation`. |
| `selected-not-run` finding | `exit-nonzero` | The test's command failed and no outcome says which unit did. |
| `selected-not-run` finding | `settings-not-recorded` | The receipt does not record the settings of the run, as one of an earlier build. |
| `selected-not-run` finding | `settings-not-declared` | A setting of the caller's environment, named without its value, may have narrowed the run. Unset the variable, or set it in the declared command, and run `corvint test` again. A variable of the STR-V0-010 list blocks with a harmless value too, and the list applies to every declared command that is not a plain `go` command, whichever tool reads the variable. |
| `selected-not-run` finding | `narrower-run` | The run shows a flag, a pattern, a slice or test results narrower than the selection. |
| `selected-not-run` finding | `no-tests-ran` | The run found no test in a unit that has test files. |
| `selected-not-run` finding | `excluded` | The run excluded the unit. |
| `selected-not-run` finding | `no-planned-unit` | The E2E plan selects a test file that no unit of the plan would run. |
| `untested-variation` finding | `no-linked-test` | The variation has no linked test. |
| `untested-variation` finding | `no-passing-test` | No linked test has a passing outcome of the head tree. |
| `untested-variation` finding | `partial-run` | Only a slice of the linked test passed. |
| `untested-variation` finding | `linked-test-not-passed` | The file passed and its own test results do not show that the linked test did. |
| `unassigned-e2e` finding | `no-link` | No accepted link names the test file. |
| `unassigned-e2e` finding | `link-` and a review state | The links of the test file have this review state, the worst of them, and none is reviewed. |
| `criterion-without-evidence` finding | `no-evidence` | The ticket has no evidence at the current acceptance revision. |
| `stale-docs` finding | `output-differs` | The saved docs check says this page differs from its source. |
| refusal, exit 2 | `review-input-invalid` | A `--receipt`, `--docs-check` or `--ticket` input is not what its flag names. |

## Failure modes

- No counted receipt: every selected test is `selected-not-run`, the `receipts` input says why, and
  the verdict is `INCOMPLETE`.
- Receipt for another tree: not counted, listed in `inputs` with reason `tree-mismatch`.
- Receipt without recorded run settings, as every one of an earlier build: each of its passes is
  `settings-not-recorded`, so the answer is not `CLEAN` until `corvint test` runs again.
- Edited receipt: receipts are unsigned local files. Truncated or non-canonical bytes are refused,
  but a well-formed edit of a result is not detected, and it can make a review read `CLEAN`.
- Test skipped inside a passing Go package or provider file: not visible in the receipt.
- Caller settings: only Go's own settings and the variables STR-V0-010 lists are recorded. A
  variable a test reads itself, or a runner's user configuration file, is not detected. `TEST`,
  `N`, `X`, `A` and `FILTER`, with which Rake and minitest choose files and tests, are not recorded
  either, because other programs use those common names: a run they narrowed can read `CLEAN`.
- Declared `GOFLAGS` with a quote character: a quoted flag is not read, so each pass of that run
  is `narrower-run`, also when the quoted flag is harmless. Put such a flag in `go.flags` instead.
- Declared suites other than `go`: the declaration says what the suite is, so a narrower command
  written there counts as the whole suite.
- Inventory: it counts files, not single tests. Without a flow declaration only JavaScript and
  TypeScript Playwright is recognised.
- Git-ignored file read by the run: not detected. The receipt counts and the `receipts` input says
  `ignored-files-not-checked`.
- Plan `FULL` or `UNKNOWN`: every test of the full set needs a passing outcome, or the verdict is
  `INCOMPLETE`.
- Missing ticket input: the kind is `NOT_OBSERVED` and the verdict is at best `INCOMPLETE`.
- Missing docs input, or corvint-docs absent: `NOT_OBSERVED`, which does not block `CLEAN`.
- Malformed input: typed refusal, exit 2, no body.
- A consumer configured to require `review` in a release-blocking gate: refused (RVE-V1-009).

## Delivery record

The owner accepted the change on 2026-12-23. Its delivery is experimental and partial. In the tree:

| Requirement | Code | Test |
|---|---|---|
| RVE-V1-001 | `checkReview` in `cmd/corvint/review_check.go` recomputes the plan with the planner of `corvint test` | `TestRVEV1002SelectedTestWithoutACountedPass` |
| RVE-V1-002 | `readReceipts`, `coverage` in `cmd/corvint/review_receipts.go` | `TestRVEV1002SelectedTestWithoutACountedPass`, `TestRVEV1002SlicesOfAUnit`, `TestRVEV1002ReadsEveryReceipt`, `TestRVEV1002SelectedFileWithoutAUnit`, `TestRVEV1002CallerSettingsNarrowARealRun`, `TestRVEV1002ReceiptWithoutSettingsIsNotCounted`, `TestRVEV1002DeclaredSettings`, `TestRVEV1002QuotedDeclaredFlags`, `TestRVEV1002GoEntryOfAFullPlan`, `TestRVEV1002AFailedRunWinsOverAPass`, `TestRVEV1002IgnoredFilesAreNamed` |
| RVE-V1-003, RVE-V1-004 | `cmd/corvint/review_flows.go` | `TestRVEV1003FlowVariationsAndInventory`, `TestRVEV1003UnprovedReachIsIncomplete`, `TestRVEV1003LinkedTestNeedsItsOwnPass`, `TestRVEV1003FlowInputsThatAreNotObserved`, `TestRVEV1003UnreadableFlowsAreIncomplete`, `TestRVEV1004UnassignedTestOfALinkedFile`, `TestRVEV1004PlaywrightWithoutADeclaration` |
| RVE-V1-005 | `checkDocs` in `cmd/corvint/review_check.go` | `TestRVEV1005DocsCheckFile` |
| RVE-V1-006 | `checkTicket` in `cmd/corvint/review_check.go` | `TestRVEV1006TicketCriteria`, `TestRVEV1006EvidenceForOneCriterion`, `TestRVEV1006TicketOfALinkedWorktree` |
| RVE-V1-007 | `verdict` in `internal/reviewcheck/body.go`, `untested` in `cmd/corvint/review_check.go`, `leftOutReceipts` in `cmd/corvint/review_receipts.go` | `TestRVEV1007Verdict`, `TestRVEV1007ReviewIsCleanAfterACompleteRun`, `TestRVEV1007UnboundedPlanIsIncomplete`, `TestRVEV1007PlanThatDoesNotBoundTheAnswer`, `TestRVEV1007ReviewRefusals`, `TestRVEV1007UntestedChangeIsNamed`, `TestRVEV1002LeftOutReceiptsAreNamed` |
| RVE-V1-008, RVE-V1-009 | `Consume` in `internal/reviewcheck/body.go` | `TestRVEV1008Consumer`, `TestRVEV1008ConsumerRefusesOtherBytes` (a fixture consumer) |
| RVE-V1-010 | row `corvint.review` in `internal/capcatalog/mcp.go`; `Review` in `internal/mcp/toolgroup/review.go`; `mcpReviewRunner` in `cmd/corvint/mcp.go`; `reviewNext` in `cmd/corvint/review_next.go` | `TestMTTV1009ReviewToolMatchesCLI`, `TestRVEV1010ReviewToolRefusesWhereTheCommandDoes`, `TestRVEV1010ReviewToolRefusesAPathEscape`, `TestRVEV1010ReviewToolReadsNamesBelowTheRoot`, `TestRVEV1010ReviewNamesTheStepOfASettledRefusal`, `TestRVEV1010ReviewToolInAWorkspace` (cmd/corvint); `TestRVEV1010ReviewRowIsTheAcceptedOne`; `TestRVEV1010ReviewToolMatchesItsRow`, `TestRVEV1010ReviewGroupNeedsTheCheck`, `TestRVEV1010ReviewGroupRoots`; `TestRVEV1010ReviewVerdictIsNotAnError`, `TestRVEV1010ReviewPathsStayInsideTheRepository`, `TestRVEV1010ReviewArgumentsAreClosed`, `TestRVEV1010ReviewSaysWhetherToRepeat`, `TestRVEV1010ReviewCancelledDuringTheRun`, `TestRVEV1010OneReviewAtATime` |

Open, each named in the build log
([`2026-12-22-review-evidence-check.md`](../build-log/2026-12-22-review-evidence-check.md)):

- the two RVE-V1-008 scenarios on a real Corvint Tasks gate are NOT_RUN: they need changes
  `tasks-integration` and `github-action`;
- whether a statement of evidence shows the criterion it names is not read, so with `--ticket` the
  `criteria` input is always `NOT_OBSERVED` and the verdict is at best `INCOMPLETE`;
- a refusal of the command whose code the `corvint.review` row does not list is answered as
  `internal-error`, with the command's code at the start of the message.

## Rollback

Revert the change's commits; the guidance-based review returns with the reverted diff. The IDs are
then retired and not reused.

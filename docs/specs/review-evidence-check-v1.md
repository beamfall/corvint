# Review Evidence Check V1

Owner: Russell Lewis
Date: 2026-12-22
Intent status: proposed (change `review-evidence-check`, awaiting the owner; V1-5837)
Delivery status: experimental; partial
Health: KEEP
Authoritative inputs: change folder `docs/specs/openspec/changes/review-evidence-check/`
(`proposal.md`, `design.md`, `tasks.md` and `specs/review-evidence-check/spec.md`).

## Agent digest
- Claim: `corvint review` recomputes the affected plan and reports whether recorded evidence covers it; missing or stale evidence is never clean.
- Status: proposed (change `review-evidence-check`, awaiting the owner; V1-5837) / experimental; partial
- Exists: the command, its `corvint-review-check/0` body and the consumer contract; no MCP row and no Tasks gate consumer yet.
- Blocked on: owner acceptance of the change.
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

- `RVE-V1-001`: (proposed 2026-11-09; delivery experimental; preview) The plan is recomputed, not trusted

`corvint review` MUST recompute the affected plan for the range and MUST NOT take the selection
from a receipt.

**Scenario: Receipt with a narrow selection**
- WHEN a receipt ran fewer tests than the recomputed plan selects
- THEN each missing test is reported as `selected-not-run`

- `RVE-V1-002`: (proposed 2026-11-09; delivery experimental; preview) Selected tests must have passed on the head tree

A test selected for a changed line MUST be reported as `selected-not-run` unless a receipt bound
to the head tree records it as passed.

**Scenario: Test failed**
- WHEN the receipt records a selected test as failed
- THEN the finding is `selected-not-run` with reason `failed`

- `RVE-V1-003`: (proposed 2026-11-09; delivery experimental; preview) Untested variations of changed flows

A changed flow MUST produce `untested-variation` for each variation with no linked test or whose
linked tests have no passing outcome.

**Scenario: Variation without link**
- WHEN a changed flow has a variation with no accepted link
- THEN that variation is reported

- `RVE-V1-004`: (proposed 2026-11-09; delivery experimental; preview) Unassigned E2E tests

Each inventory E2E test without an accepted, non-stale link MUST be reported as `unassigned-e2e`.

**Scenario: New Playwright test**
- WHEN the range adds a Playwright test with no link
- THEN it is reported as `unassigned-e2e`

- `RVE-V1-005`: (proposed 2026-11-09; delivery experimental; preview) Stale docs through a file

Stale claims MUST come only from a saved docs check file bound to the head revision; without one,
or when corvint-docs is absent, the kind is `NOT_OBSERVED`. A `NOT_OBSERVED` docs input MUST NOT
block `CLEAN`, so a testing-only install can reach `CLEAN`. `stale-docs` findings MUST be marked
advisory in the body and MUST NOT change the verdict; a consumer fails on them only when its
opt-in setting is on.

**Scenario: No docs check file**
- WHEN `--docs-check` is not given and every other input is observed with no finding
- THEN the inputs list shows docs `NOT_OBSERVED` and the verdict is `CLEAN`

- `RVE-V1-006`: (proposed 2026-11-09; delivery experimental; preview) Ticket criteria without evidence

With `--ticket ID`, each acceptance criterion with no recorded evidence MUST be reported as
`criterion-without-evidence`.

**Scenario: One criterion has a receipt**
- WHEN a ticket has two criteria and evidence is recorded for one
- THEN the other is reported

- `RVE-V1-007`: (proposed 2026-11-09; delivery experimental; preview) Verdict and exit code

The verdict MUST be `CLEAN` only when every input other than the docs input is observed and no
non-advisory finding exists (the docs input follows RVE-V1-005), `INCOMPLETE` when any input is
missing or the plan is not bounded, and `FINDINGS` otherwise, with exit codes 0, 3 and 1.

**Scenario: All inputs, no findings**
- WHEN all inputs are present and every check passes
- THEN the verdict is `CLEAN` and the exit code is 0

- `RVE-V1-008`: (proposed 2026-11-09; delivery experimental; preview) One body for all consumers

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

- `RVE-V1-009`: (proposed 2026-11-09; delivery experimental; preview) Preview, deterministic, read-only; old review removed

The check MUST be labelled preview, MUST be byte-identical for identical inputs, MUST write
nothing, MUST NOT be a release gate, MUST NOT be required by any release-blocking gate or report,
and the guidance-based review MUST be removed.

**Scenario: Repeated run**
- WHEN the check runs twice on the same inputs
- THEN both outputs are byte-identical and `git status` shows no change

- `RVE-V1-010`: (proposed 2026-11-09; delivery experimental; preview) One MCP table row

If `review` is offered over MCP, its server, tool name, input schema, output profile and error
codes MUST be those of its row in the table of change `mcp-tool-table`.

**Scenario: Tool list**
- WHEN a client lists the tools of both servers
- THEN any `review` tool appears only on the server its table row names, with that row's schema

## Failure modes

- No counted receipt: every selected test is `selected-not-run`, the `receipts` input says why, and
  the verdict is `INCOMPLETE`.
- Receipt for another tree: not counted, listed in `inputs` with reason `tree-mismatch`.
- Plan `FULL` or `UNKNOWN`: every test of the full set needs a passing outcome, or the verdict is
  `INCOMPLETE`.
- Missing ticket input: the kind is `NOT_OBSERVED` and the verdict is at best `INCOMPLETE`.
- Missing docs input, or corvint-docs absent: `NOT_OBSERVED`, which does not block `CLEAN`.
- Malformed input: typed refusal, exit 2, no body.
- A consumer configured to require `review` in a release-blocking gate: refused (RVE-V1-009).

## Delivery record

The change is not accepted, so nothing here is a delivered claim. In the tree:

| Requirement | Code | Test |
|---|---|---|
| RVE-V1-001 | `checkReview` in `cmd/corvint/review_check.go` recomputes the plan with the planner of `corvint test` | `TestRVEV1002SelectedTestWithoutACountedPass` |
| RVE-V1-002 | `readReceipts`, `coverage` in `cmd/corvint/review_receipts.go` | `TestRVEV1002SelectedTestWithoutACountedPass`, `TestRVEV1002SlicesOfAUnit`, `TestRVEV1002ReadsEveryReceipt`, `TestRVEV1002SelectedFileWithoutAUnit` |
| RVE-V1-003, RVE-V1-004 | `cmd/corvint/review_flows.go` | `TestRVEV1003FlowVariationsAndInventory`, `TestRVEV1003UnprovedReachIsIncomplete`, `TestRVEV1003LinkedTestNeedsItsOwnPass`, `TestRVEV1003FlowInputsThatAreNotObserved`, `TestRVEV1003UnreadableFlowsAreIncomplete`, `TestRVEV1004UnassignedTestOfALinkedFile` |
| RVE-V1-005 | `checkDocs` in `cmd/corvint/review_check.go` | `TestRVEV1005DocsCheckFile` |
| RVE-V1-006 | `checkTicket` in `cmd/corvint/review_check.go` | `TestRVEV1006TicketCriteria` |
| RVE-V1-007 | `verdict` in `internal/reviewcheck/body.go` | `TestRVEV1007Verdict`, `TestRVEV1007ReviewIsCleanAfterACompleteRun`, `TestRVEV1007UnboundedPlanIsIncomplete`, `TestRVEV1007PlanThatDoesNotBoundTheAnswer`, `TestRVEV1007ReviewRefusals` |
| RVE-V1-008, RVE-V1-009 | `Consume` in `internal/reviewcheck/body.go` | `TestRVEV1008Consumer`, `TestRVEV1008ConsumerRefusesOtherBytes` (a fixture consumer) |
| RVE-V1-010 | no `review` tool is served, because the table has no row for it | `TestRVEV1010NoServerOffersReview` |

Open, each named in the build log
([`2026-12-22-review-evidence-check.md`](../build-log/2026-12-22-review-evidence-check.md)):

- the two RVE-V1-008 scenarios on a real Corvint Tasks gate are NOT_RUN: they need changes
  `tasks-integration` and `github-action`;
- the RVE-V1-006 scenario with evidence for one of two criteria is NOT_RUN: a ticket records
  evidence for the ticket and not for one criterion, so the kind is always `NOT_OBSERVED`;
- the RVE-V1-010 scenario holds because no server offers the tool.

## Rollback

Revert the change's commits; the guidance-based review returns with the reverted diff. The IDs are
then retired and not reused.

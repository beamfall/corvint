# Design: flow-link-proposals

## Decisions

1. **Propose.** `corvint-docs flows propose --links [--flow ID] [--all]` reads the flows in
   `.corvint/flows.json`, the test inventory (TIV-V1-001) and
   static reachability, and proposes for each unassigned E2E test the flow variations it most likely
   exercises. `--all` proposes for every E2E test in the inventory (bulk bootstrap). It runs no
   tests.

2. **Private proposals file.** Proposals are written to `<git-dir>/corvint/flow-link-proposals.json`
   (profile `corvint-flow-link-proposals/0`), replacing the previous file. It is never committed and
   never under `.corvint/`, so it never forces a full run (owner decision R31) and never reaches
   selection.

3. **Confidence score.** Each proposal holds `confidence` from 0.00 to 1.00 with two decimals and
   `confidenceFormula` naming the formula version. The formula is deterministic: the same inputs
   give
   the same score. Version 1 cites a title path matching the flow or variation name, a
   source tag naming the flow, and static reachability from the test file to declared flow files.
   Missing inputs contribute zero and are listed as `absent`. Route visits and entry-symbol
   reachability are future inputs for a later formula version. The score orders and filters
   proposals for review; it never accepts, and never enters selection. The fixed weights are
   0.35 for title, 0.25 for the source tag and 0.40 for static reach.

4. **Accept.** `corvint-docs flows accept --flow ID --by NAME [--variation V] [--only TEST_ID...]`
   copies the chosen proposals of one flow into `.corvint/flows.json` as link records, with
   `accepted_by` = NAME and `accepted_at` = the current UTC time. Acceptance is per flow. It refuses
   with `flow-accept-needs-person` when standard input is not a terminal, and no MCP tool, hook,
   Tasks gate or Action step calls it. Corvint cannot prove that a person ran the command; the
   review
   of the commit that changes `.corvint/flows.json` is the check.

5. **Link record.** `{test_id, variation_id, evidence[], confidence, confidenceFormula, accepted_by,
   accepted_at, pinned_commit, test_content_hash, variation_digest}`. `test_id` is the canonical
   test ID
   (CTI-V1-005 for Playwright, which holds the file path and title path). `pinned_commit` is HEAD at
   acceptance. `test_content_hash` is the blob digest of the test file at that commit;
   `variation_digest` is the SHA-256 of the canonical variation record resolved through
   `.corvint/flows.json` at that commit. The record stores no
   test `kind`. Kind is a property of the test: the report and the planner read it from the test
   inventory by the canonical `test_id`, with `unit` as the default and the kind source reported
   (`affected-plan-kinds` decision 2). A link whose `test_id` is not in the inventory is dangling
   (decided 2026-11-09 under R42, N2).

6. **Only accepted links narrow.** Selection reads link records from `.corvint/flows.json` and
   nothing else. A test with no accepted link is `unassigned` and always runs (G11). Tags in test
   source are evidence for proposals only.

7. **Staleness and agreement.** A link is stale when the test file's blob digest differs from
   `test_content_hash` or the canonical variation digest differs from `variation_digest`; a stale
   link's
   test runs as `unassigned` with reason `link-stale`. A link whose test is not reached by static
   reachability from the changed files while its flow is, or the reverse, does not narrow: the test
   runs with reason `link-reachability-disagrees`. If flow reachability cannot be computed at the
   candidate, the test runs as unassigned with reason `link-reachability-unknown`.
   A link whose test ID is not in the inventory or
   whose variation no longer exists is dangling, reported with `link-dangling`, and never narrows.

8. **Other browser runners.** pytest with pytest-playwright and RSpec system tests are kind `e2e`
   (G13). Their links may be proposed and accepted, but in 1.0 they select their whole group with a
   reason; only Playwright narrows by links.

## Decision log

Amended 2026-11-19 by the orchestrator under the owner's 1.0 delegation: route evidence is not in
the base schemas; variation_digest and the reduced v1 inputs replace it, fail closed.

Amended 2026-11-19 (round 3): application files outside testDir never prove browser non-reach;
execution keeps Playwright config identity.

## Failure modes

| Failure | Behaviour |
| --- | --- |
| No proposals file | `flows accept` refuses with `flow-proposals-absent`; selection unaffected. |
| Proposals file from another commit | `flows accept` refuses with `flow-proposals-stale`; rerun propose. |
| Accept run from a script without a terminal | Refused, `flow-accept-needs-person`. |
| Test file changed after acceptance | Link stale; test runs as `unassigned`, `link-stale`. |
| Any variation field changed | Link stale; test runs, `link-stale`. |
| Reachability disagrees with the link | Test runs, `link-reachability-disagrees`. |
| Test renamed or deleted | Link dangling, reported, `link-dangling`; never narrows. |
| Unknown flow file version | Refused per the G6 schema rules (owned elsewhere); every E2E test runs. |
| Score inputs missing | Score computed from the remaining evidence; missing inputs listed. |

## Acceptance evidence

- PROD-DOCS-012 scenario: `flows propose --links` on a fixture with Playwright tests shows proposals
  with evidence and scores, and a plan made before acceptance runs every E2E test as `unassigned`.
- After `flows accept --flow F --by NAME`, the plan narrows only through F's links, with tier
  `flow`.
- Stale, disagreeing and dangling fixtures each run the test with their reason.
- A determinism test: two proposal runs on the same inputs give identical scores.
- Proposals and acceptance recorded on Corvint's own flows (PROD-DOCS-012 acceptance evidence).
- On the pinned JupyterLab repository (freeCodeCamp until 2026-12-22, PRR-V1-010): flow declarations
  written by agents, links proposed by Corvint and accepted by the owner per flow with `flows accept
  --flow ID --by NAME`. Target: 10 flows with at least 40 accepted links, accepted in one sitting,
  then frozen and hashed into the proof manifest before the Playwright fault set is sealed; that
  set holds at least 20 faults in code reached by a linked flow. The first date set for the
  acceptances, 2026-12-04, was missed; the date is now 2026-12-29 (PRR-V1-003). The acceptances are the owner's act
  (decided 2026-11-09 under R42, A16; PRR-V1-003, FIH-V1-002).

## Rollback

Revert the change's commits. Link records already in `.corvint/flows.json` stay as data; with the
reader reverted they are ignored, and every E2E test runs as before. The private proposals file
can be
deleted. FLP-V1-001 to FLP-V1-011 stay listed as retired if the change is withdrawn.

# Change proposal: outcome of every remaining docs tool, and promotion of three

Change name: `docs-tools-promotion`
Ticket: V1-5831 in `.taskman/`, milestone `v1-0`
Product requirement served: PROD-DOCS-001, PROD-DOCS-009 and PROD-DOCS-010 in
`docs/specs/PRODUCT-PLAN-1.0.md`
Owning capability spec: `docs/specs/docs-tools-promotion-v1.md`, a new spec with prefix `DTP-V1`,
written when this change was accepted (the prefix was absent from the repository at 32f686e97,
checked 2026-12-22)
Requirement IDs this change adds: DTP-V1-001 to DTP-V1-009
Requirement IDs this change modifies: CMP-V1-003 item 6 and CMP-V1-005
(`compatibility-promise-v1.md`), for three more tools only
Owner answers this change implements: the scope decision of 2026-12-22 recorded in V1-5831 (in
scope for 1.0.0-rc.5, not deferred to 1.0.x)
Intent status: accepted (owner, 2026-12-22, DTP-D1 in `design.md`; written the same day)
Delivery status: in progress; see `docs/specs/docs-tools-promotion-v1.md`
Written before dispatch: yes. No lane has been started for this change.

This change follows the G14 layout: `proposal.md` (this file), `design.md`, `tasks.md` and
`specs/docs-tools-promotion/spec.md`. It is logged `owner` in `../../acceptance-log.tsv`.

## Why

`rc4-candidate` (V1-5679) promoted `corvint.docs_search`, `corvint.docs_get` and
`corvint.docs_info`, and left every other `docs_*` tool out. No text says what happens to the rest.
A user cannot tell which of them will become stable, which are waiting on something, and on what.

The published tables also disagree about the three tools already promoted. `docs/COMPATIBILITY.md`
and `docs/CAPABILITIES.md` call their schemas stable. The generated tool table in
`docs/MCP-SERVER.md` calls the tools `experimental`, because `corpusRow` in
`internal/capcatalog/mcp.go` gives every corpus tool that label.

## What exists today

- The tool table has 22 `docs_*` rows: the three promoted tools, 16 other corpus tools,
  `docs_draft`, `docs_consume` and the planned `docs_how`.
- Every one of the 16 has a CLI twin, `corvint-docs docs corpus <verb>`.
  `TestCorpusTypedCLIMCPEndToEnd` is the parity test the table names for them.
- The rc.4 qualification runner, `cmd/corvint-docs/rcf_qualification_test.go`, verifies passages,
  compares canonical CLI and MCP records and checks that the checkouts are unchanged. It accepts
  only `search`.
- `docs-mcp-hardening` (V1-5409) fixed descriptions, errors and reload. It decided no stability.

## What Changes

Each remaining tool gets one outcome. Reasons and evidence are in `design.md`.

| Tool | Outcome | Reason |
|---|---|---|
| `corvint.docs_locate` | stable for path lookup; the `query`, `kind` and `paths` inputs stay preview | Answers "where is this path documented" with line anchors on a plain corpus; the CLI verb has no text lookup to compare with |
| `corvint.docs_claims` | stable; the `kind`, `exclude_kind`, `state`, `qualifier`, `run` and `paths` inputs stay preview | Claim text can be compared with the pinned lines; the first five need supplied records, and `paths` has no CLI twin |
| `corvint.docs_find_related` | stable | Relations carry anchors on a plain corpus |
| `corvint.docs_validate` | still experimental | Returns the same payload as `docs_info` with no passage; its description promises a list of failed checks it does not return |
| `corvint.docs_inventory` | still experimental | Pages through mixed record types with no closed record shape |
| `corvint.docs_concept` | still experimental | Overlaps `docs_search`; no separate use is shown |
| `corvint.docs_trace` | still experimental | Mixed records and an open flow-walk shape |
| `corvint.docs_flow` | still experimental | Empty without supplied flow records (V1-4858) |
| `corvint.docs_navigation` | still experimental | Empty without supplied flow records (V1-4858); for a Go file ID it returns imported packages, not navigation |
| `corvint.docs_vocabulary` | still experimental | Empty without supplied records |
| `corvint.docs_intent` | still experimental | Empty without supplied records |
| `corvint.docs_dependencies` | still experimental | Reports only supplied `depends_on` relations and omits imports, so an empty answer can mislead |
| `corvint.docs_coverage` | still experimental | Counts in open maps, no passage to verify |
| `corvint.docs_gaps` | still experimental | Generated gaps with no anchor and mixed shapes |
| `corvint.docs_get_journey` | still experimental | Not listed on a plain corpus: the capability is absent |
| `corvint.docs_get_stability` | still experimental | Not listed on a plain corpus: the capability is absent |
| `corvint.docs_draft` | still experimental | Generated documentation, decided by V1-4859 and V1-4858, not here |
| `corvint.docs_consume` | still experimental | Rechecks a draft, decided with `docs_draft` |
| `corvint.docs_how` | still planned, not shipped | Owned by `how-rewrite` (HOW-V1-011) |

No tool is removed. MTT-V1-001 allows removal before the freeze only when a fixture test shows a
tool's answer is a strict subset of another tool's answer. No such test exists for any of them.

- The three promoted tools must first pass a frozen query set on the three rc.4 repositories.
- Their CLI verbs `locate`, `claims` and `related` stay experimental. The owner was asked about the
  tools only (DTP-D1); promoting the verbs needs its own answer.
- `paths` returns a different document, `corvint-corpus-batch/1`. That answer stays preview too.
- Each preview input says so in the description the tool serves, in `docs/MCP-SERVER.md` and in
  `docs/COMPATIBILITY.md`.
- The tool table takes its label per tool, which also corrects the three rc.4 tools.
- A test compares the label of every `docs_*` tool across all published tables.

## Capabilities

### New Capabilities

- `docs-tools-promotion`: the outcome of every remaining `docs_*` tool, the qualification of three
  of them, and agreement of the published tables.

### Modified Capabilities

- `compatibility-promise` (CMP-V1-003 item 6, CMP-V1-005): three more tools' schemas become
  stable and leave the preview list, except the inputs and the batch answer DTP-V1-002 keeps
  preview.

## Impact

- New files: `docs/specs/docs-tools-promotion-v1.md`, a frozen query set and digest under
  `cmd/corvint-docs/testdata/dtp-v1-qualification/`, contract fixtures under
  `internal/mcp/corpusbridge/testdata/dtp-contract/`, `docs/specs/dtp-qualification.json` and one
  qualification build-log entry.
- Changed code: `internal/capcatalog/mcp.go` (labels and preview marks on inputs),
  `internal/mcp/corpusbridge/descriptions.go` (the word "experimental" in the trust sentence of
  stable tools, and preview marks on inputs) and `tools/rcf-currency/main.go` (a second pin; the
  file hard-codes the rc.4 paths, variable, schema and counts today).
- Changed tests: `cmd/corvint-docs/rcf_qualification_test.go`,
  `internal/mcp/corpusbridge/parity_test.go`, `internal/capcatalog/mcp_table_test.go`.
- Changed workflow: `.github/workflows/release-gates.yml` sets the new qualification variable empty
  beside `CORVINT_RCF_QUALIFY`.
- Changed documents and data: `tools/compatibility-table/surfaces.json` (two existing rows,
  `docs-search-mcp-schemas` and `mcp-schemas`), the generated
  `docs/COMPATIBILITY.md` and `docs/MCP-SERVER.md`, `docs/CAPABILITIES.md`, `README.md`,
  `docs/RELEASE-NOTES.md`, `docs/specs/compatibility-promise-v1.md`,
  `docs/specs/PRODUCT-PLAN-1.0.md` (PROD-DOCS-009 state only), `.corvint/test-selection.json`.
- Changed golden: any `tools/list` golden that holds the description of a stable tool or its inputs.
- No change to `tools/compatibility-table/main.go`. Its catalogue rejects a row ID it does not list,
  so this change extends an existing row instead of adding one.
- No change to ranking, the corpus wire, or the names, types and meaning of tool inputs and outputs.

## Non-goals

- No decision on generated documentation. V1-4859 and V1-4858 own it. `user-docs` owns prose
  guides and does not promote tools.
- No promise about result order. It stays `preview`.
- No text lookup or batch flag for the CLI verbs. Promoting those inputs later needs CLI twins and a
  qualification of their own.
- No fix to the tools that stay experimental.
- No change to the rc.4 query set, its digest or its recorded evidence.
- No tag, publication or claim of independent usefulness.

## Not verified

- No qualification has been run. The outcomes rest on reading the code and on one probe described
  in `design.md`.
- The three tools have not been run on Beamfall, on the pinned public repository or on the whole of
  Corvint.
- The preview inputs get no qualification evidence from this change. The stable `repository`
  input of `docs_locate` is held by the schema fixtures and an existing CLI and MCP parity test, but
  the query set does not require a query that uses it.
- Tools that need supplied records were not run on a corpus that has them.
- Whether anyone uses the tools that stay experimental is unknown.

Failure modes, acceptance evidence and rollback are in `design.md`.

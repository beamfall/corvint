# Docs tools promotion V1

Owner: Russell Lewis
Date: 2026-12-22
Requirement prefix: `DTP-V1`
Intent status: accepted by the owner on 2026-12-22
Delivery status: partial
Health: KEEP
Authoritative inputs: change folder `docs/specs/openspec/changes/archive/2026-12-24-docs-tools-promotion/`
(`proposal.md`, `design.md`, `tasks.md` and `specs/docs-tools-promotion/spec.md`),
`docs/specs/release-candidate-4-v1.md` (RCF-V1-006 to RCF-V1-013),
`docs/specs/compatibility-promise-v1.md` (CMP-V1-002 to CMP-V1-005) and
`docs/specs/PRODUCT-PLAN-1.0.md` (PROD-DOCS-001, PROD-DOCS-009, PROD-DOCS-010).

## Agent digest
- Claim: Every docs MCP tool has one outcome; three more turn stable only after a frozen run.
- Status: accepted by the owner on 2026-12-22 / partial
- Exists: the outcome table, query set, runner, both pins and the promotion. The three tools are stable.
- Blocked on: nothing.
- Read next: Outcome of every docs tool; Requirements; Delivery and traceability; Rollback.

## User and boundary

A person choosing a docs tool needs to know which ones will keep their shape through 1.x and what
the others wait on. The owner accepted DTP-D1 on 2026-12-22: `corvint.docs_locate`,
`corvint.docs_claims` and `corvint.docs_find_related` may join the stable set once they pass the
qualification of DTP-V1-004. This spec is the canonical home of DTP-V1-001 to DTP-V1-009,
synchronized with the change's spec delta. The decisions and their evidence stay in the change's
`design.md`. Ticket: V1-5831.

Non-goals (from the change): no decision on generated documentation; no promise about result order,
which stays `preview`; no text lookup or batch flag for the CLI verbs; no fix to the tools that stay
experimental; no change to the rc.4 query set, its digest or its evidence; no tag, publication or
claim of independent usefulness.

Trust boundary: the qualification is owner-run. It measures whether answers are verified, bounded
and the same on both surfaces, not whether they are useful. Independent external utility is
`EXTERNAL_DEPENDENT` and `NOT_RUN`. Beamfall evidence keeps digests and counts, never passage text.

## Requirements

Requirement IDs are stable. Each requirement keeps the change's text.

- `DTP-V1-001`: (accepted by the owner, 2026-12-22) Every remaining docs tool has one outcome

Every `corvint.docs_*` row of the tool table MUST have exactly one outcome. The outcomes SHALL be:

- stable under RCF-V1-006: `docs_search`, `docs_get`, `docs_info`;
- stable under this change: `docs_locate`, `docs_claims`, `docs_find_related`;
- experimental: `docs_validate`, `docs_inventory`, `docs_concept`, `docs_trace`, `docs_flow`,
  `docs_navigation`, `docs_vocabulary`, `docs_intent`, `docs_dependencies`, `docs_coverage`,
  `docs_gaps`, `docs_get_journey`, `docs_get_stability`, `docs_draft`, `docs_consume`;
- planned and not served: `docs_how`.

The owning spec MUST give a reason for each experimental tool. No tool is removed by this change.
V1-4859 and V1-4858 own any later outcome of `docs_draft` and `docs_consume`.

**Scenario: Tool without an outcome**

- GIVEN a new `corvint.docs_*` row is added to the tool table
- WHEN `TestDTPV1001EveryDocsToolHasAnOutcome` runs without an outcome for it
- THEN the test fails and names the tool

- `DTP-V1-002`: (accepted by the owner, 2026-12-22) Promotion scope

The promotion MUST cover exactly `corvint.docs_locate`, `corvint.docs_claims` and
`corvint.docs_find_related` on `corvint-docs mcp`. The CLI verbs `corvint-docs docs corpus locate`,
`claims` and `related` stay `experimental`; the qualification uses them only to compare answers
(DTP-V1-004). These parts of the three tools SHALL stay `preview`:

- the `query` and `kind` inputs of `docs_locate` and the answers they select. The tool is stable for
  path lookup only, because the CLI verb `locate` takes a path and no text;
- the `paths` input of `docs_locate` and of `docs_claims`, and the `corvint-corpus-batch/1` answer
  it returns, which is a different document with no CLI twin;
- the `kind`, `exclude_kind`, `state`, `qualifier` and `run` inputs of `docs_claims` and the
  answers they select, because each depends on supplied records;
- the result order of all three tools.

A caller MUST be able to see this in three places: the description the tool serves for each preview
input says that the input is preview, the input's row in `docs/MCP-SERVER.md` says the same, and
`docs/COMPATIBILITY.md` names each preview input and the batch answer. Every other `docs_*` tool
that DTP-V1-001 lists as experimental MUST keep that label.

**Scenario: Status selector stays preview**

- GIVEN the promotion commit has landed
- WHEN a reader looks up the `state` input of `corvint.docs_claims` in `docs/COMPATIBILITY.md`
- THEN it is listed as `preview`, and the tool's `path` and `query` inputs are `stable`

**Scenario: Text lookup by locate stays preview**

- GIVEN the promotion commit has landed
- WHEN a client lists the tools of `corvint-docs mcp`
- THEN the descriptions of the `query`, `kind` and `paths` inputs of `corvint.docs_locate` say
  they are preview, and the description of its `path` input does not

**Scenario: Batch answer stays preview**

- GIVEN the promotion commit has landed
- WHEN a reader looks up the `paths` input of `corvint.docs_claims` in `docs/COMPATIBILITY.md`
- THEN the input and its `corvint-corpus-batch/1` answer are listed as `preview`

- `DTP-V1-003`: (accepted by the owner, 2026-12-22) Frozen query set

Before the first qualification run, a query set MUST be committed with its SHA-256 digest. It SHALL
use the three repositories and commits of the RCF-V1-007 set and hold, for each repository, five
queries for each promoted tool, which is 15 for each repository and 45 in all. Every `docs_locate`
query MUST be a single-path query. `docs_claims` MUST have at least two single-path queries and two
text queries for each repository. No query SHALL use an input that DTP-V1-002 keeps `preview`, so
the set gives no evidence for those inputs. Each query MUST state whether it expects `records` or
`empty`, and each tool SHALL have at least four queries per repository that expect `records`. The
set MUST NOT change after the first run; a change starts a new set and a new run. The RCF-V1-007 set
MUST NOT change.

**Scenario: Query uses a preview input**

- GIVEN a `docs_locate` entry that gives `query` or `paths` in place of `path`
- WHEN `TestDTPV1003FrozenQuerySet` runs
- THEN it fails and names the entry

**Scenario: Query edited after a run**

- GIVEN a run recorded against query-set digest D
- WHEN one query or its expectation is edited
- THEN `TestDTPV1003FrozenQuerySet` fails, and evidence against D does not count for the new set

- `DTP-V1-004`: (accepted by the owner, 2026-12-22) Verified, consistent and read-only qualification

For every query of the DTP-V1-003 set, the qualification MUST run the CLI verb and the MCP tool
against the same corpus artifact and SHALL require all of the following:

- every returned record has an anchor, and every anchor verifies against its pinned blob;
- every claim text equals the source lines its anchor names. One trailing newline is ignored on
  each side, and no other difference is;
- the CLI and MCP records are byte-equal after RFC 8785 canonical JSON encoding (PROD-DOCS-010);
- the answer matches the query's stated `records` or `empty` expectation;
- output stays within the documented bounds;
- `git status --porcelain` of each repository is unchanged.

One failure in any query MUST fail the run. A run that did not cover all 45 queries SHALL be
reported `NOT_RUN`. Beamfall evidence MUST keep only digests and counts.

**Scenario: Clean run**

- GIVEN the 45 frozen queries and the three pinned checkouts
- WHEN `TestDTPV1004Qualification` completes
- THEN its report shows 45 queries, zero unverified passages and zero surface differences

**Scenario: Claim text differs from its anchor**

- GIVEN a claim whose anchor verifies but whose text is not the text of those lines
- WHEN the qualification checks it
- THEN the run is `FAIL` and names the query and the claim

- `DTP-V1-005`: (accepted by the owner, 2026-12-22) The runner detects each failure

A focused fixture test MUST inject each of these failures and SHALL see the run fail: an altered
passage digest, a record with no anchor, an altered claim text, an MCP answer that differs from the
CLI answer, an empty answer where records are expected, and a changed checkout. An operation or
record shape the runner does not know MUST fail the run rather than be skipped.

**Scenario: Empty answer is not a pass**

- GIVEN a query that expects `records`
- WHEN both surfaces return the same empty answer
- THEN the run is `FAIL` and names the query

- `DTP-V1-006`: (accepted by the owner, 2026-12-22) Stable schemas

The stable input and output members of the three promoted tools MUST be held by committed contract
fixtures, one schema fixture for each tool and output fixtures for an answer with records and one
without. A removed, renamed or retyped stable member SHALL fail the contract tests. The fixtures
MUST NOT hold the inputs DTP-V1-002 keeps `preview` or the `corvint-corpus-batch/1` answer, so a
change to those does not fail them. The promotion MUST extend the existing `stable` row
`docs-search-mcp-schemas` of `tools/compatibility-table/surfaces.json` to name the three tools and
those tests (CMP-V1-002). The notes of that row and of the `preview` row `mcp-schemas` SHALL name
the preview inputs and the batch answer.

**Scenario: Field renamed**

- GIVEN the committed schema fixture of `corvint.docs_locate`
- WHEN an output member is renamed in code
- THEN `TestDTPV1006DocsToolSchemas` fails and names the member

- `DTP-V1-007`: (accepted by the owner, 2026-12-22) Published tables agree

The label of every `docs_*` tool MUST agree in each of these that lists it: the capability
catalog, `docs/MCP-SERVER.md`, `docs/CAPABILITIES.md` and `docs/COMPATIBILITY.md`. The catalog SHALL
be the source of the label. A tool is `stable` in the first three exactly when
`docs/COMPATIBILITY.md` lists its schemas as `stable`, with or without named preview inputs. The
description a stable tool serves MUST NOT call the tool or its evidence experimental. It still marks
the inputs DTP-V1-002 keeps `preview`. The three tools of RCF-V1-006 MUST meet this requirement
too, before and independently of the promotion.

**Scenario: Catalog label lags the compatibility table**

- GIVEN `docs/COMPATIBILITY.md` lists the schemas of `corvint.docs_search` as `stable`
- WHEN the catalog labels the tool `experimental`
- THEN `TestDTPV1007DocsToolStatusAgrees` fails and names the tool and both labels

- `DTP-V1-008`: (accepted by the owner, 2026-12-22) Rerun on change

A change to the corpus build, to any promoted tool or its CLI twin, or to code either depends on
MUST make the recorded DTP-V1-004 evidence stale. The release-candidate currency check SHALL apply
the RCF-V1-013 rules to a second pin, `docs/specs/dtp-qualification.json`, and MUST fail a candidate
whose pin is stale until the qualification passes on it.

**Scenario: Late change to locate**

- GIVEN passing evidence pinned at commit A
- WHEN commit B changes how `docs_locate` builds its anchors
- THEN the currency check fails for B until a DTP-V1-004 run passes at B

- `DTP-V1-009`: (accepted by the owner, 2026-12-22) One promotion commit and its rollback

The three tools' labels MUST change in one commit, and only after DTP-V1-004 passes. Before a
release carries them, reverting that commit SHALL restore every label with no data migration and
leave the three RCF-V1-006 tools `stable`. After publication, narrowing or removing a promoted
surface MUST follow the CMP-V1-004 notice rule. Independent external utility SHALL be reported
`EXTERNAL_DEPENDENT` and `NOT_RUN`, never as passed.

**Scenario: Revert before publication**

- GIVEN the promotion commit has landed and no release carries it
- WHEN the commit is reverted
- THEN the three tools read `experimental` in every table, `corvint.docs_search` still reads
  `stable`, and the table checks pass

## Outcome of every docs tool

One row for each `corvint.docs_*` row of the tool table. `TestDTPV1001EveryDocsToolHasAnOutcome` and
`TestDTPV1007DocsToolStatusAgrees` read the first two columns. "Stable under this change" says
where a tool goes, not where it is. Until the promotion commit (task 5.1) it is `experimental`.

| Tool | Outcome | Reason |
|---|---|---|
| `corvint.docs_search` | stable under RCF-V1-006 | Promoted by `release-candidate-4-v1.md`; not decided again here |
| `corvint.docs_get` | stable under RCF-V1-006 | Promoted by `release-candidate-4-v1.md`; not decided again here |
| `corvint.docs_info` | stable under RCF-V1-006 | Promoted by `release-candidate-4-v1.md`; not decided again here |
| `corvint.docs_locate` | stable under this change | Path lookup only; the `query`, `kind` and `paths` inputs stay preview. Answers "where is this path documented" with line anchors on a plain corpus; the CLI verb has no text lookup to compare with |
| `corvint.docs_claims` | stable under this change | The `kind`, `exclude_kind`, `state`, `qualifier`, `run` and `paths` inputs stay preview. Claim text can be compared with the pinned lines; the first five need supplied records, and `paths` has no CLI twin |
| `corvint.docs_find_related` | stable under this change | Relations carry anchors on a plain corpus |
| `corvint.docs_validate` | experimental | Returns the same payload as `docs_info` with no passage; its description promises a list of failed checks it does not return |
| `corvint.docs_inventory` | experimental | Pages through mixed record types with no closed record shape |
| `corvint.docs_concept` | experimental | Overlaps `docs_search`; no separate use is shown |
| `corvint.docs_trace` | experimental | Mixed records and an open flow-walk shape |
| `corvint.docs_flow` | experimental | Empty without supplied flow records (V1-4858) |
| `corvint.docs_navigation` | experimental | Empty without supplied flow records (V1-4858); for a Go file ID it returns imported packages, not navigation |
| `corvint.docs_vocabulary` | experimental | Empty without supplied records |
| `corvint.docs_intent` | experimental | Empty without supplied records |
| `corvint.docs_dependencies` | experimental | Reports only supplied `depends_on` relations and omits imports, so an empty answer can mislead |
| `corvint.docs_coverage` | experimental | Counts in open maps, no passage to verify |
| `corvint.docs_gaps` | experimental | Generated gaps with no anchor and mixed shapes |
| `corvint.docs_get_journey` | experimental | Not listed on a plain corpus: the capability is absent |
| `corvint.docs_get_stability` | experimental | Not listed on a plain corpus: the capability is absent |
| `corvint.docs_draft` | experimental | Generated documentation, decided by V1-4859 and V1-4858, not here |
| `corvint.docs_consume` | experimental | Rechecks a draft, decided with `docs_draft` |
| `corvint.docs_how` | planned | Not shipped. Owned by `how-rewrite` (HOW-V1-011) |

## Failure modes and acceptance

- A passage or claim text that does not match its pinned blob, or a CLI and MCP difference, fails
  the run and holds all three tools. The query is not dropped or edited.
- A query marked `records` that returns none fails the run, and so does one marked `empty` that
  returns a record.
- A missing repository or a skipped live run is `NOT_RUN`, never a pass.
- A tool that cannot pass leaves the scope by an amendment of the change. It keeps its experimental
  label with the reason, and the others need a new run.
- A docs tool with no outcome, or with labels that disagree between tables, fails a test.

Acceptance needs the query set and its digest committed before the first run, the injected-failure
tests of DTP-V1-005, a build-log entry for the binding run, and the promotion commit with its table
checks passing.

## Delivery and traceability

Each entry names the task in `tasks.md`, then the requirements, implementation and evidence.

- Task 1.2 (all): this spec, its `docs/specs/README.md` row and the generated spec index. Evidence:
  `make spec-requirements-check`.
- Task 2.1 (DTP-V1-007): `corpusRow` in `internal/capcatalog/mcp.go` takes the availability, the
  three tools of RCF-V1-006 are `stable`, and `internal/mcp/corpusbridge/descriptions.go` no longer
  calls them experimental. Evidence: `TestDTPV1007StableToolDescriptions`,
  `make mcp-server-doc-check` and the `tools/list` tests.
- Task 2.2 (DTP-V1-001, DTP-V1-007): `internal/capcatalog/mcp_table_test.go` compares the outcome
  table with the catalog and the three published tables. Evidence:
  `TestDTPV1001EveryDocsToolHasAnOutcome` and `TestDTPV1007DocsToolStatusAgrees`, each with a changed
  label and a missing tool.
- Task 3.1 (DTP-V1-006): one schema fixture for each of the three tools and eight output fixtures, with
  records and without, under `internal/mcp/corpusbridge/testdata/dtp-contract/`. The preview inputs
  and the batch answer are in none of them. Evidence: `TestDTPV1006DocsToolSchemas` and
  `TestDTPV1006DocsToolOutputs`, which also inject a renamed, a removed and a retyped member and a
  changed preview input.
- Task 4.1 (DTP-V1-003): the frozen set of 45 queries, digest
  `3c2044eb9559e7f30d2f0b2a1580f33db9ab8f9d1eefad2443ef8d29d0dcac64`, under
  `cmd/corvint-docs/testdata/dtp-v1-qualification/`. Evidence: `TestDTPV1003FrozenQuerySet`, which
  also refuses an edited query, an edited expectation and each preview input by entry name.
- Task 4.2 (DTP-V1-004, DTP-V1-005): `cmd/corvint-docs/rcf_qualification_test.go` asks the three
  tools and their CLI verbs on the rc.4 runner. Evidence: the focused `TestDTPV1004` tests, one
  injected failure for each case of DTP-V1-005 in the `TestDTPV1005` tests, and the unchanged
  `TestRCFV1008` tests. A trial run failed on `vue-11` to `vue-14`: the vue corpus has no relation
  (`docs/build-log/2026-12-22-docs-tools-qualification-runner.md`).
- Task 4.3 (DTP-V1-008): `tools/rcf-currency` checks the second pin with the rules of the first, and
  `.corvint/test-selection.json` has the owner row of the query set. The gate fails while the second
  pin is missing. Evidence: `TestCurrencyDocsToolsPin`, with a changed `locate` source, and
  `TestCurrencyDocsToolsLiveConfiguration`. The empty `CORVINT_DTP_QUALIFY` in the release workflow is
  handed to the integrator and is not in this delivery.
- Task 4.4 (DTP-V1-004, DTP-V1-008): both qualifications passed on one commit and both pins name it.
  Evidence: `docs/build-log/2026-12-24-rc5-docs-qualification.md`.
- Tasks 5.1 and 5.2 (DTP-V1-002, DTP-V1-006, DTP-V1-007): the three tools are `stable` in the catalog
  and the published tables, and each preview input says so. Evidence:
  `TestDTPV1002PreviewInputsMarked`, `make compatibility-check` and `make mcp-server-doc-check`.
- Task 5.3 (DTP-V1-009): the revert drill, in the same build-log entry.
- Task 6.1: done; the review is in the same record.

## Rollback

Before a release carries the labels, revert the promotion commit. The three tools read
`experimental` again in every table with no data migration, and the three RCF-V1-006 tools stay
`stable`, because their table correction is a separate commit. After publication, narrowing or
removing a promoted surface follows the CMP-V1-004 notice rule. Reverting the runner commit also
removes the query set and its owner rows. The DTP-V1 IDs are then retired, not reused.

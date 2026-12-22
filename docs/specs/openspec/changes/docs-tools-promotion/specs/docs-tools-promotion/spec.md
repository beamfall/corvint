## ADDED Requirements

### Requirement: DTP-V1-001 Every remaining docs tool has one outcome

Every `corvint.docs_*` row of the tool table MUST have exactly one outcome. The outcomes SHALL be:

- stable under RCF-V1-006: `docs_search`, `docs_get`, `docs_info`;
- stable under this change: `docs_locate`, `docs_claims`, `docs_find_related`;
- experimental: `docs_validate`, `docs_inventory`, `docs_concept`, `docs_trace`, `docs_flow`,
  `docs_navigation`, `docs_vocabulary`, `docs_intent`, `docs_dependencies`, `docs_coverage`,
  `docs_gaps`, `docs_get_journey`, `docs_get_stability`, `docs_draft`, `docs_consume`;
- planned and not served: `docs_how`.

The owning spec MUST give a reason for each experimental tool. No tool is removed by this change.
V1-4859 and V1-4858 own any later outcome of `docs_draft` and `docs_consume`.

#### Scenario: Tool without an outcome

- **GIVEN** a new `corvint.docs_*` row is added to the tool table
- **WHEN** `TestDTPV1001EveryDocsToolHasAnOutcome` runs without an outcome for it
- **THEN** the test fails and names the tool

### Requirement: DTP-V1-002 Promotion scope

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

#### Scenario: Status selector stays preview

- **GIVEN** the promotion commit has landed
- **WHEN** a reader looks up the `state` input of `corvint.docs_claims` in `docs/COMPATIBILITY.md`
- **THEN** it is listed as `preview`, and the tool's `path` and `query` inputs are `stable`

#### Scenario: Text lookup by locate stays preview

- **GIVEN** the promotion commit has landed
- **WHEN** a client lists the tools of `corvint-docs mcp`
- **THEN** the descriptions of the `query`, `kind` and `paths` inputs of `corvint.docs_locate` say
  they are preview, and the description of its `path` input does not

#### Scenario: Batch answer stays preview

- **GIVEN** the promotion commit has landed
- **WHEN** a reader looks up the `paths` input of `corvint.docs_claims` in `docs/COMPATIBILITY.md`
- **THEN** the input and its `corvint-corpus-batch/1` answer are listed as `preview`

### Requirement: DTP-V1-003 Frozen query set

Before the first qualification run, a query set MUST be committed with its SHA-256 digest. It SHALL
use the three repositories and commits of the RCF-V1-007 set and hold, for each repository, five
queries for each promoted tool, which is 15 for each repository and 45 in all. Every `docs_locate`
query MUST be a single-path query. `docs_claims` MUST have at least two single-path queries and two
text queries for each repository. No query SHALL use an input that DTP-V1-002 keeps `preview`, so
the set gives no evidence for those inputs. Each query MUST state whether it expects `records` or
`empty`, and each tool SHALL have at least four queries per repository that expect `records`. The
set MUST NOT change after the first run; a change starts a new set and a new run. The RCF-V1-007 set
MUST NOT change.

#### Scenario: Query uses a preview input

- **GIVEN** a `docs_locate` entry that gives `query` or `paths` in place of `path`
- **WHEN** `TestDTPV1003FrozenQuerySet` runs
- **THEN** it fails and names the entry

#### Scenario: Query edited after a run

- **GIVEN** a run recorded against query-set digest D
- **WHEN** one query or its expectation is edited
- **THEN** `TestDTPV1003FrozenQuerySet` fails, and evidence against D does not count for the new set

### Requirement: DTP-V1-004 Verified, consistent and read-only qualification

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

#### Scenario: Clean run

- **GIVEN** the 45 frozen queries and the three pinned checkouts
- **WHEN** `TestDTPV1004Qualification` completes
- **THEN** its report shows 45 queries, zero unverified passages and zero surface differences

#### Scenario: Claim text differs from its anchor

- **GIVEN** a claim whose anchor verifies but whose text is not the text of those lines
- **WHEN** the qualification checks it
- **THEN** the run is `FAIL` and names the query and the claim

### Requirement: DTP-V1-005 The runner detects each failure

A focused fixture test MUST inject each of these failures and SHALL see the run fail: an altered
passage digest, a record with no anchor, an altered claim text, an MCP answer that differs from the
CLI answer, an empty answer where records are expected, and a changed checkout. An operation or
record shape the runner does not know MUST fail the run rather than be skipped.

#### Scenario: Empty answer is not a pass

- **GIVEN** a query that expects `records`
- **WHEN** both surfaces return the same empty answer
- **THEN** the run is `FAIL` and names the query

### Requirement: DTP-V1-006 Stable schemas

The stable input and output members of the three promoted tools MUST be held by committed contract
fixtures, one schema fixture for each tool and output fixtures for an answer with records and one
without. A removed, renamed or retyped stable member SHALL fail the contract tests. The fixtures
MUST NOT hold the inputs DTP-V1-002 keeps `preview` or the `corvint-corpus-batch/1` answer, so a
change to those does not fail them. The promotion MUST extend the existing `stable` row
`docs-search-mcp-schemas` of `tools/compatibility-table/surfaces.json` to name the three tools and
those tests (CMP-V1-002). The notes of that row and of the `preview` row `mcp-schemas` SHALL name
the preview inputs and the batch answer.

#### Scenario: Field renamed

- **GIVEN** the committed schema fixture of `corvint.docs_locate`
- **WHEN** an output member is renamed in code
- **THEN** `TestDTPV1006DocsToolSchemas` fails and names the member

### Requirement: DTP-V1-007 Published tables agree

The label of every `docs_*` tool MUST agree in each of these that lists it: the capability
catalog, `docs/MCP-SERVER.md`, `docs/CAPABILITIES.md` and `docs/COMPATIBILITY.md`. The catalog SHALL
be the source of the label. A tool is `stable` in the first three exactly when
`docs/COMPATIBILITY.md` lists its schemas as `stable`, with or without named preview inputs. The
description a stable tool serves MUST NOT call the tool or its evidence experimental. It still marks
the inputs DTP-V1-002 keeps `preview`. The three tools of RCF-V1-006 MUST meet this requirement
too, before and independently of the promotion.

#### Scenario: Catalog label lags the compatibility table

- **GIVEN** `docs/COMPATIBILITY.md` lists the schemas of `corvint.docs_search` as `stable`
- **WHEN** the catalog labels the tool `experimental`
- **THEN** `TestDTPV1007DocsToolStatusAgrees` fails and names the tool and both labels

### Requirement: DTP-V1-008 Rerun on change

A change to the corpus build, to any promoted tool or its CLI twin, or to code either depends on
MUST make the recorded DTP-V1-004 evidence stale. The release-candidate currency check SHALL apply the
RCF-V1-013 rules to a second pin, `docs/specs/dtp-qualification.json`, and MUST fail a candidate
whose pin is stale until the qualification passes on it.

#### Scenario: Late change to locate

- **GIVEN** passing evidence pinned at commit A
- **WHEN** commit B changes how `docs_locate` builds its anchors
- **THEN** the currency check fails for B until a DTP-V1-004 run passes at B

### Requirement: DTP-V1-009 One promotion commit and its rollback

The three tools' labels MUST change in one commit, and only after DTP-V1-004 passes. Before a
release carries them, reverting that commit SHALL restore every label with no data migration and
leave the three RCF-V1-006 tools `stable`. After publication, narrowing or removing a promoted
surface MUST follow the CMP-V1-004 notice rule. Independent external utility SHALL be reported
`EXTERNAL_DEPENDENT` and `NOT_RUN`, never as passed.

#### Scenario: Revert before publication

- **GIVEN** the promotion commit has landed and no release carries it
- **WHEN** the commit is reverted
- **THEN** the three tools read `experimental` in every table, `corvint.docs_search` still reads
  `stable`, and the table checks pass

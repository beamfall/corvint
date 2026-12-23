# Release candidate 4 V1

Owner: Russell Lewis
Date: 2026-11-18
Requirement prefix: `RCF-V1`
Intent status: accepted by the owner on 2026-11-18
Delivery status: implemented
Health: KEEP
Authoritative inputs: change folder `docs/specs/openspec/changes/archive/2026-12-22-rc4-candidate/` (`proposal.md`,
`design.md`, `tasks.md` and `specs/release-candidate-4/spec.md`), `docs/specs/PRODUCT-PLAN-1.0.md`
(PROD-DOCS-001, PROD-DOCS-009, PROD-DOCS-010, PROD-INT-012 to PROD-INT-014),
`docs/specs/release-process-v1.md` (REL-V1) and the change folder
`docs/specs/openspec/changes/proof-repositories/` (PRR-V1, the pinned proof set).

## Agent digest
- Claim: rc.4 is the M5a candidate; docs corpus search leaves experimental after a frozen run.
- Status: accepted by the owner on 2026-11-18 / implemented
- Exists: the frozen query set and its digest, the qualification runner, its rerun trigger.
- Blocked on: nothing for rc.4, published on 2026-12-22; V1-0019 stays `NOT_RUN` and blocks stable 1.0.
- Read next: Requirements; Delivery and traceability; Rollback.

## User and boundary

The owner wants the next release candidate named and bounded, and the documentation corpus search
read path out of `experimental` (request of 2026-11-18). This spec is the canonical home of
RCF-V1-001 to RCF-V1-013, synchronized with the change's spec delta. Decisions and failure modes
stay in the change's `design.md`, which owns them. Ticket: V1-5679.

Non-goals (from the change): no promotion of generation, flows, claims, drafts, navigation,
journeys or any `docs_*` tool other than `corvint.docs_search`, `corvint.docs_get` and
`corvint.docs_info`; no ranking-order promise, so result order stays `preview`; no new release
mechanics; no publishing by anyone but the owner; no claim of independent validation, market
usefulness or adoption from owner-run evidence.

Trust boundary: the qualification is owner-run and measures correctness (verified, bounded,
consistent), not usefulness. Independent external utility stays an `EXTERNAL_DEPENDENT` gate,
reported `NOT_RUN`. Beamfall evidence keeps only digests and counts, never passage text.

## Requirements

Requirement IDs are stable. Each requirement keeps the change's text.

- `RCF-V1-001`: (accepted by the owner, 2026-11-18) rc.4 is the M5a qualification candidate

The M5a qualification candidate tag MUST be `v1.0.0-rc.4`, and its commit SHA SHALL be the seed of
the held-out draw (REL-V1-002). It MUST be published only as a GitHub prerelease, and only after
the owner approves the protected publish job (REL-V1-005 to REL-V1-007).

**Scenario: rc.4 seeds the draw**

- GIVEN the readiness record for commit C has every row `PASS` or `WAIVED`
- WHEN the owner pushes `v1.0.0-rc.4` at C
- THEN the held-out draw is seeded from C and recorded with the tag
- AND the release is marked as a prerelease, never as latest stable

- `RCF-V1-002`: (accepted by the owner, 2026-11-18; amended 2026-12-22 and 2026-12-23) Candidate numbering after rc.4

`v1.0.0-rc.5` MAY add features, limited to the member tickets of release `v1-0-0-rc-5`. Finished
code of a ticket that the owner moved from that release to `v1-0-0-rc-6` MAY stay in rc.5. A blocker
found in rc.4 is fixed in rc.5, whose release notes SHALL cite the blocker ticket. rc.5 MUST redo
every evidence class that REL-V1-014 lists as always redone. The other classes that REL-V1-014
allows to be redone MUST be listed as `NOT_RUN` in the rc.5 release record. The rc.5 release notes
MUST say that test narrowing is a preview and has not been proven on the proof repositories. That
statement is not a demotion. A result measured on rc.4 MUST NOT be carried forward to rc.5 unless a
later owner decision allows it.

One narrowing candidate MUST follow rc.5. It is `v1.0.0-rc.6`, or the next unused number if a
blocker rebuild took rc.6. It MAY carry only blocker fixes and changes that correct or prove test
selection, the latter limited to the member tickets of release `v1-0-0-rc-6`. It MUST redo every
evidence class of REL-V1-014 except the held-out draw, and it MUST NOT carry forward a result
measured on rc.4 or rc.5. This amendment does not change the demotion rule (REL-V1-004). REL-V1-003
sets the freeze.

Every candidate after rc.5, other than the narrowing candidate, MUST be a qualification rebuild for
a blocker or the M8 release candidate. The M8 release candidate MUST follow the freeze. A
qualification rebuild MUST take the next unused `rc` number and SHALL cite its blocker ticket in the
release notes. The M8 release candidate MUST take the next unused number after the last
qualification rebuild. A number SHALL never be reused or moved to another commit.

**Scenario: Feature candidate**

- GIVEN `v1.0.0-rc.4` is published and qualification finds blocker ticket B
- WHEN `v1.0.0-rc.5` is tagged with the features of release `v1-0-0-rc-5` and the fix for B
- THEN its release notes cite B and no evidence result is carried forward from rc.4
- AND the held-out draw seeded by rc.4 is not redrawn

**Scenario: Feature after rc.5**

- GIVEN `v1.0.0-rc.5` is published
- WHEN a later candidate is proposed that adds a feature other than a test-selection change of release
  `v1-0-0-rc-6`
- THEN it is not tagged; only the narrowing candidate, a blocker rebuild or the M8 release candidate
  may follow

**Scenario: Blocker rebuild**

- GIVEN `v1.0.0-rc.5` is published and qualification finds blocker ticket B
- WHEN the fix is merged and a rebuild is tagged
- THEN the tag takes the next unused `rc` number and its release notes cite B
- AND the held-out draw seeded by rc.4 is not redrawn

**Scenario: Narrowing candidate**

- GIVEN `v1.0.0-rc.5` is published and no blocker rebuild was cut
- WHEN the narrowing candidate is tagged
- THEN the tag is `v1.0.0-rc.6`, every evidence class except the held-out draw is redone on it, and
  a second narrowing candidate is refused

- `RCF-V1-003`: (accepted by the owner, 2026-11-18) Readiness record before the tag

Before `v1.0.0-rc.4` is pushed, a readiness record for the candidate commit MUST list each item
below with `PASS`, `WAIVED` (quoting the owner's words and date) or `NOT_RUN`. The tag MUST NOT be
pushed while any row is `NOT_RUN` or `FAIL`. Items: M4 merged (H7); removals done; flow links signed
(H6); held-out pools sealed (PRR-V1-004); release gates passing on the commit (V1-3177, V1-3055,
V1-4850); tag workflow build job (REL-V1-005); three-target `binaries.json` (REL-V1-008); core-set
archives installable by `corvint-update` (V1-5473); owner decision RCF-D1 (keep `corvint-mcp`)
applied, with V1-5545 retired; the candidate-byte linux/amd64 qualification workflow (V1-0374);
commit authorship on `origin/main` fixed or waived by the owner (V1-5621); RCF-V1-006 to
RCF-V1-011 delivered or explicitly deferred by the owner.

**Scenario: Unready item holds the tag**

- GIVEN a readiness record whose release-gates row is `FAIL`
- WHEN the tag is proposed
- THEN the tag is not pushed and the record names the failing gate and its ticket

- `RCF-V1-004`: (accepted by the owner, 2026-11-18) Untouched-repository validation on published
  bytes

V1-0019 MUST run on the archives published for `v1.0.0-rc.4`, verified against `SHA256SUMS`, and
its result SHALL be recorded in the rc.4 release notes as `PASS`, `FAIL` or `NOT_RUN` with a reason.
A `FAIL` or `NOT_RUN` MUST NOT be reported as a pass and SHALL block stable.

**Scenario: Validation not run**

- GIVEN rc.4 is published and V1-0019 has not run
- WHEN the release notes are read
- THEN they report V1-0019 as `NOT_RUN` with the reason, and stable stays blocked

- `RCF-V1-005`: (accepted by the owner, 2026-11-18) Release notes name promotions and previews

The rc.4 release notes MUST list every surface whose stability or delivery status changed since
rc.3, and SHALL list the docs surfaces that stay `experimental` or `preview`.

**Scenario: Promotion listed**

- GIVEN RCF-V1-011 has landed before the rc.4 tag
- WHEN the rc.4 release notes are generated
- THEN they list the three promoted tools, the four CLI verbs and the corpus format as changed
- AND they list generation, flows and claims as still `experimental`

- `RCF-V1-006`: (accepted by the owner, 2026-11-18) Docs search promotion scope

The promotion MUST cover exactly the CLI verbs `corvint-docs docs corpus build`, `search`, `get`
and `info`; the MCP tools `corvint.docs_search`, `corvint.docs_get` and `corvint.docs_info` on
`corvint-docs mcp`; and the artifact format `corvint-evidence-corpus/2`. Every other docs verb,
tool and format SHALL keep its current delivery and stability label.

**Scenario: Out-of-scope tool stays experimental**

- GIVEN the promotion commit has landed
- WHEN the delivery status of `corvint.docs_claims` is read
- THEN it is unchanged from before the promotion

- `RCF-V1-007`: (accepted by the owner, 2026-11-18) Frozen qualification query set

Before the first qualification run, a query set MUST be committed with its SHA-256 digest: 25
queries for each of Corvint, Beamfall and one public repository from the pinned proof set, each
pinned to a commit. Queries SHALL be file lookups, symbol lookups and prose questions. The set MUST
NOT change after the first run; a change starts a new set and a new run.

**Scenario: Query edited after a run**

- GIVEN a qualification run recorded against query-set digest D
- WHEN one query is edited
- THEN the digest changes, and evidence recorded against D does not count for the new set

- `RCF-V1-008`: (accepted by the owner, 2026-11-18) Verified, consistent and read-only
  qualification

For every query in the frozen set, the qualification MUST run the CLI and the MCP tool against the
same corpus artifact and SHALL require all of the following:

- every returned passage verifies against its pinned blob;
- the CLI and MCP records are byte-equal after canonical JSON encoding (PROD-DOCS-010);
- output stays within the documented bounds;
- `git status --porcelain` of each repository is unchanged.

One failure in any query MUST fail the run. Beamfall evidence SHALL keep only digests and counts.

**Scenario: One unverified passage**

- GIVEN 75 queries where one returned passage does not match its pinned blob
- WHEN the qualification completes
- THEN the run is `FAIL`, names the query and passage, and the promotion is blocked

**Scenario: Surfaces disagree**

- GIVEN a query where `docs corpus search` and `corvint.docs_search` return different records
- WHEN the records are compared
- THEN the run is `FAIL` and names the query

- `RCF-V1-009`: (accepted by the owner, 2026-11-18) Ranking evaluation floor

The DCS-V1-404 ranking evaluation MUST pass on the promotion commit in two separate runs, and the
two runs SHALL report identical ranks.

**Scenario: Unstable ranks**

- GIVEN two DCS-V1-404 runs on one commit
- WHEN their ranks differ for any query
- THEN the promotion is blocked and the difference is recorded

- `RCF-V1-010`: (accepted by the owner, 2026-11-18) Rerun on change

A change to ranking, corpus build, the corpus format, or any promoted verb or tool after a passing
qualification MUST rerun RCF-V1-008 and RCF-V1-009 before the promotion lands or before the next
candidate tag. This includes changes to pagination and the construction of result citations.

**Scenario: Late ranking fix**

- GIVEN a passing qualification at commit A
- WHEN a ranking change lands at commit B
- THEN evidence from A does not count for B until both runs pass at B

- `RCF-V1-011`: (accepted by the owner, 2026-11-18; amended 2026-12-23 by the owner (V1-1994)) Status and stability updates in one commit

When RCF-V1-008 and RCF-V1-009 pass, one commit MUST set the promoted scope's delivery status to
`validated` naming the qualification build-log entry; change the `README.md` row for the promoted
scope; set PROD-DOCS-009's state; and mark the three tools' input and output schemas and the
corpus format `stable` in `tools/compatibility-table/surfaces.json` with contract tests
(CMP-V1-002). Result order SHALL stay `preview`. Independent external utility MUST be reported
`EXTERNAL_DEPENDENT` and `NOT_RUN`, never as passed.

**Scenario: Promotion lands**

- GIVEN the qualification and both ranking runs pass
- WHEN the promotion commit lands
- THEN delivery status is `validated` and the three schemas and the format are `stable`
- AND result order is still `preview` in `docs/COMPATIBILITY.md`

Amendment to RCF-V1-011 (accepted 2026-12-23 by the owner; V1-1994): the stable input schema of
`corvint.docs_get` MAY gain the optional members `path` and `repository` and stop listing `id` as
required, because the tool then takes exactly one of `id` or `path` (`DCP-V1-856`). Every call valid
before stays valid and returns the same bytes, except the timing in `_meta`, and the output schema
does not change. The change stays subject to the rerun of RCF-V1-010 before the next candidate tag.

- `RCF-V1-012`: (accepted by the owner, 2026-11-18) Rollback

Before rc.4 is published, reverting the promotion commit MUST restore every changed label with no
data migration. After publication, removing or narrowing a promoted `stable` surface SHALL follow
the CMP-V1-004 notice rule.

**Scenario: Revert before publish**

- GIVEN the promotion commit has landed and rc.4 is not published
- WHEN the commit is reverted
- THEN `docs/COMPATIBILITY.md` and the corpus specs show their earlier labels and checks pass

- `RCF-V1-013`: (accepted under the owner's standing auto-accept (2026-10-11); V1-5692)
  The release-candidate currency check MUST derive trigger patterns from the owner entries in
  `.corvint/test-selection.json` naming `cmd/corvint-docs/rcf_qualification_test.go` at both the
  qualified and candidate commits. Those owners MUST cover every non-test Go source file in the
  repository packages serving the promoted CLI verbs and MCP tools, including their transitive
  implementation dependencies. Use package-wide patterns so a newly added file is covered.
  The catalog MUST identify one corvint-docs product in the package exercised by the live runner.
  Pin reuse requires owned regular blobs in the candidate tree for local production inputs.
  Missing or unsupported catalogs MUST identify the read or validation failure before live setup.
  The release builder and its profile MUST have qualification owners. Pin reuse requires the
  same resolved local input set for each shipped target at the qualified and candidate commits.
  Unmodeled command-directory entries, including automatic PGO profiles, require fresh qualification.
  Before pin reuse the gate MUST verify owner coverage of the production import closure and
  resolved embedded inputs for every shipped target. Uncovered inputs, unsupported build inputs
  or an incomplete closure MUST require fresh qualification. The DCS-V1-404 ranking fixture
  directory MUST select both qualification and ranking tests. The gate MUST use the
  existing owner-pattern dialect and include deleted and renamed paths. Missing or invalid
  selection or qualification pins MUST fail closed.
  The committed `docs/specs/rcf-qualification.json` MUST pin the last qualified commit and report
  SHA-256. With no trigger diff and unchanged selection, the check MAY reuse that pinned evidence.
  Otherwise it MUST require `CORVINT_RCF_QUALIFY`, run `TestRCFV1008Qualification` uncached at the
  isolated checkout of the candidate commit under the release build environment, observe that named
  test pass, and validate a fresh PASS report against
  the candidate's frozen query-set digest. It MUST also observe two uncached passes of
  `TestDCSV1404SearchRankingEvalFixture`, which checks identical ranks across evaluations.
  Missing configuration, a skipped test, failed execution, missing or stale report, or a changed
  checkout MUST produce a named nonzero failure, never PASS. The gate's retained output MUST bind
  the report digest to the candidate commit; the existing qualification report format is unchanged.
  Only a dispatched release-candidate gate SHALL invoke the check, never ordinary main PRs.

**Scenario: Stale qualification holds the candidate**

- GIVEN a ranking or pagination change after the pinned qualification
- WHEN the release-candidate currency check has no live configuration or fresh passing report
- THEN it fails with the missing evidence named, even if ordinary package tests passed

**Scenario: Unchanged promoted scope**

- GIVEN a valid qualification pin and selection at both immutable commits
- WHEN the gate proves production owner coverage for all shipped targets and no trigger path or selection declaration changed
- THEN the check passes and names the reused commit and report digest

## Currency gate failure modes and acceptance

`tools/rcf-currency` is release support, not a shipped binary or a core command. It reads Git
objects, refuses a dirty or mismatched candidate checkout, and never fetches or changes repository
state. The configuration uses an absolute path; its new report must live outside the checkout.
The live run uses the existing three-repository configuration; the gate does not provision private
data.
The owner-supplied historical pin is an assertion of accepted evidence, not independently
reconstructed proof. A missing historical Git object fails closed. Input files are bounded at
8 MiB; the selection file at 64 KiB. Test output streams to the caller for external retention.

Acceptance tests cover unchanged scope, trigger changes, additions/deletions/renames, removed
owner mappings, missing configuration, a skipped named test, missing/stale/failing reports,
wrong query-set digest, wrong candidate checkout, and live success bound to the candidate.
The `rcf-currency` job of `.github/workflows/release-gates.yml` runs the gate on a dispatch, and
readiness row 13 cites it.

## Delivery and traceability

Each entry names the task in `tasks.md`, then the requirements, implementation and evidence.

- Task 4.3 (RCF-V1-001, RCF-V1-002): done. `v1.0.0-rc.4` is published as a prerelease and its tag
  commit seeds the draw. Record: `docs/build-log/2026-12-22-rc4-publication.md`.
- Task 4.1 (RCF-V1-003): done (RCF-D1 applied, V1-5545 COMPLETED).
- Task 4.2 (RCF-V1-003): done. Record `docs/build-log/2026-12-22-rc4-readiness.md` holds every row
  as `PASS` or `WAIVED` on the candidate commit.
- Task 5.1 (all): independent review (gpt-6.1-sol, high) found three P1s and one P2. The repair
  (`e86fc10a2`) fixed live-span verification, artifact binding and checkout identity; the
  fix-only re-review confirmed all three. P1-3, executable enforcement of the RCF-V1-010 rerun,
  stayed open after two rounds and was rescoped to V1-5692 under the lane convergence cap. V1-5692
  is COMPLETED (`tools/rcf-currency`). Record: `docs/build-log/2026-11-18-rc4-qualification-review-repair.md`.
- Task 4.4 (RCF-V1-004, RCF-V1-005): section "1.0.0-rc.4 release candidate" in
  `docs/RELEASE-NOTES.md`, with V1-0019 `NOT_RUN`.
- Task 3.2 (RCF-V1-006): delivery `validated` for exactly the promoted scope: the four CLI verbs,
  the three MCP tools and `corvint-evidence-corpus/2`. Every other docs verb, tool and format keeps
  its label (`docs/CAPABILITIES.md`, `docs/COMPATIBILITY.md`). The corpus spec headers are frozen
  and their specs still hold `standing` requirements (SRG-V0-010), so the scoped status is
  recorded here and in PROD-DOCS-009, not in those headers.
- Task 2.1 (RCF-V1-007): `cmd/corvint-docs/testdata/rcf-v1-qualification/queries.json`
  (Corvint, `beamfall/core` and `vuejs/core`, 25 queries each, each repository pinned
  to a commit) and its digest `queries.sha256`. Evidence: `TestRCFV1007FrozenQuerySet`.
- Task 2.2 (RCF-V1-008): `cmd/corvint-docs/rcf_qualification_test.go` (`rcfQualify`, and the
  opt-in run `TestRCFV1008Qualification` under `CORVINT_RCF_QUALIFY`). The owner runs it with
  `make rcf-qualify RCF_QUALIFY_DIR=/abs/dir`, which first builds the checkouts, artifacts and
  configuration through `cmd/corvint-docs/rcf_prepare_test.go` (`TestRCFV1008Prepare`, V1-5689;
  steps in `docs/RELEASE-RUNBOOK.md`). It refuses, unchanged, a directory or checkout that its own
  marker does not identify. Evidence: `TestRCFV1008PrepareMakesAQualifiableRun`,
  `TestRCFV1008PrepareRefusesWhatItDidNotMake`, `TestRCFV1008PrepareResumesItsOwnDirectory`,
  `TestRCFV1008PrepareIgnoresInheritedGitLocation`,
  `TestRCFV1008QualificationPassesOnAFixture`, `TestRCFV1008UnverifiedPassageFailsTheRun`,
  `TestRCFV1008SurfaceMismatchFailsTheRun`, `TestRCFV1008DigestOnlyReport`,
  `TestRCFV1008LiveSymbolSpanFailsTheRun`, `TestRCFV1008UnknownReceiptFormFailsClosed`,
  `TestRCFV1008ArtifactReplacementFailsTheRun`, `TestRCFV1008CheckoutMutationFailsTheRun`,
  `TestRCFV1008UnknownCheckoutFormFailsClosed`. Search receipts are decoded as closed subject
  results, every live symbol span is verified, receipts bind the admitted artifact content digest,
  and before/after checks compare artifact bytes, HEAD, index entries and worktree contents.
  The earlier run itself
  (task 2.3) passed twice on `1f35e9f28` with byte-identical reports
  (`docs/build-log/2026-11-18-rc4-docs-qualification.md`).
- Task 2.3 (RCF-V1-009): two runs of `TestDCSV1404SearchRankingEvalFixture`, both PASS with equal
  ranks (`docs/build-log/2026-11-18-rc4-docs-qualification.md`).
- Task 2.4 (RCF-V1-010): owner rows in `.corvint/test-selection.json` select the runner and the
  DCS-V1-404 evaluation for ranking, corpus build, corpus format and promoted-surface paths.
  Evidence: `corvint affected` on a ranking diff names both test packages.
- Task 3.1 (RCF-V1-011, RCF-D2): `TestRCFV1011DocsToolSchemas`,
  `TestRCFV1011DocsToolOutputs` and `TestRCFV1011CorpusFormat` in
  `internal/mcp/corpusbridge/parity_test.go`, extending the existing typed schema and compact
  receipt fixtures. Field contracts live in `internal/mcp/corpusbridge/testdata/rcf-contract/`;
  they pin input/output fields and nested manifest/artifact types without ranking order.
  Schema comparison rejects unpinned constraints; runtime checks validate each member against
  closed record variants. Comparator regressions are `TestRCFV1011SchemaComparatorRejectsRestrictions`,
  `TestRCFV1011SchemaComparatorClosedForms` and `TestRCFV1011OutputComparatorChecksEveryMember`
  in `internal/mcp/corpusbridge/rcf_contract_test.go`.
  The corpus guard also pins scalar underlying kinds and checks representative JSON encodings.
  `TestRCFV1011ScalarContractClosedForms` and `TestRCFV1011AttemptStateJSON` in
  `internal/mcp/corpusbridge/rcf_scalar_test.go` reject named scalar retyping, unknown scalar
  forms and custom scalar encoders. Dynamic receipt results and raw JSON contents remain
  outside this static scalar check; the output fixtures above cover their exercised forms.
- Task 3.2 (RCF-V1-011): the promotion commit. `tools/compatibility-table/surfaces.json` rows
  `docs-search-mcp-schemas` and `evidence-corpus-format` are `stable` with the task 3.1 contract
  tests; `mcp-schemas` stays `preview` for every other tool and for result order (CMP-V1-003
  item 6 and CMP-V1-005 amended). `README.md` gains a `stable` Documentation search row;
  PROD-DOCS-009 is `validated`, `DELIVERED`. Independent external utility is
  `EXTERNAL_DEPENDENT` and `NOT_RUN`. Evidence: `make compatibility-check`,
  `make capabilities-check`, `make openspec-check`.
- Task 3.3 (RCF-V1-012): reverting the two promotion commits restores the pre-promotion tree
  byte for byte, and the compatibility, capabilities, openspec and spec-requirements checks pass
  on it (`docs/build-log/2026-11-18-rc4-docs-qualification.md`).

| Requirement | Implementation | Acceptance evidence |
|---|---|---|
| RCF-V1-013, RCF-V1-010 | `tools/rcf-currency`, `docs/specs/rcf-qualification.json` | `TestCurrency`, `TestCurrencyPromotedSourceChange`, `TestCurrencyProductionCoverage`, `TestCurrencyNestedModuleHidesEmbed`, `TestCurrencyIsolatedLiveProfile`, `TestCurrencyCatalogFailure`, `TestCurrencyUnknownPackageField`, `TestCurrencySourceIdentity`, `TestCurrencyReleaseExecutable`, `TestCurrencyImplicitCommandInput`, `TestCurrencyRepositoryProductionOwners`, `TestNamedTestPass`, `TestTriggerPatterns` in `tools/rcf-currency/main_test.go`; `docs/build-log/2026-11-18-rcf-currency-gate.md`, `docs/build-log/2026-11-19-rcf-trigger-fail-closed.md` |

## Rollback

Before rc.4 is published: revert the promotion commit; the three surfaces return to `experimental`
and `preview`, and no data migration is needed. After publication: the surfaces are `stable`, so a
removal follows the CMP-V1-004 notice rule. Reverting the readiness record or the rc.4 numbering
changes no shipped bytes. Reverting the runner commit removes the query set, the runner and its
owner rows; the RCF-V1 IDs are then retired, not reused.

Currency gate rollback: revert the support tool, qualification pin and dispatch-only integration
patch together. Restore the explicit readiness hold for RCF-V1-010; removing enforcement is not
qualification evidence and cannot authorize a tag. No product JSON or compatibility label changes.

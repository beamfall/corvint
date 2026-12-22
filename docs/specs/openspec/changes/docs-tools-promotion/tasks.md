# Tasks: `docs-tools-promotion`

The owner accepted DTP-D1 on 2026-12-22 (`design.md`), so every task may start. The labels change
only in task 5.1, after the qualification of task 4.4 passes.

## 1. Spec

- [x] 1.1 Record the owner's answer to DTP-D1 in `design.md` and the acceptance log.
  Requirements: DTP-V1-002. Proof: `script/acceptance-log-audit.sh` reports nothing for this change.
- [x] 1.2 Write `docs/specs/docs-tools-promotion-v1.md` from the accepted delta and index it.
  Requirements: DTP-V1-001 to DTP-V1-009. Proof: `make spec-requirements-check`.

## 2. Tables agree

- [ ] 2.1 Give `corpusRow` in `internal/capcatalog/mcp.go` an availability argument, set the three
  rc.4 tools to `stable`, stop calling them experimental in
  `internal/mcp/corpusbridge/descriptions.go`, and regenerate `docs/MCP-SERVER.md`.
  Requirements: DTP-V1-007. Proof: `make mcp-server-doc-check` and the `tools/list` golden tests.
- [ ] 2.2 Add `TestDTPV1007DocsToolStatusAgrees` and `TestDTPV1001EveryDocsToolHasAnOutcome` to
  `internal/capcatalog/mcp_table_test.go`. Both read each tool's outcome from the outcome table of
  `docs/specs/docs-tools-promotion-v1.md` (task 1.2), one row for each tool with its name and
  outcome. The status test also reads the label from the catalog, `docs/MCP-SERVER.md`,
  `docs/CAPABILITIES.md` and `docs/COMPATIBILITY.md`. Before task 5.1 the three tools of this change
  are expected to read `experimental`.
  Requirements: DTP-V1-001, DTP-V1-007. Proof: each fails on a changed label and a missing tool.

## 3. Contracts

- [ ] 3.1 Add schema and output fixtures for the three tools under
  `internal/mcp/corpusbridge/testdata/dtp-contract/`, with `TestDTPV1006DocsToolSchemas` and
  `TestDTPV1006DocsToolOutputs` in `internal/mcp/corpusbridge/parity_test.go`. Leave out the preview
  inputs and the `corvint-corpus-batch/1` answer.
  Requirements: DTP-V1-006. Proof: both fail on a renamed or removed field.

## 4. Qualification

- [ ] 4.1 Commit `queries.json` and `queries.sha256` under
  `cmd/corvint-docs/testdata/dtp-v1-qualification/`, with `TestDTPV1003FrozenQuerySet`.
  Fifteen queries for each repository, 45 in all: five path queries for `locate`, five for `claims`
  with at least two path and two text queries, and five IDs for `related`.
  Requirements: DTP-V1-003. Proof: the test fails on an edited query and on a preview input.
- [ ] 4.2 Extend `cmd/corvint-docs/rcf_qualification_test.go` to `locate`, `claims` and `related`,
  with one injected-failure test for each case DTP-V1-005 names. `TestDTPV1004Qualification` takes
  its run configuration from the file `CORVINT_DTP_QUALIFY` names, and is skipped when the variable
  is unset. It writes a report with schema `corvint-dtp-qualification-report/1` to the absolute
  `report` path in that configuration, which must be outside the checkout and must not exist yet.
  It expects 3 repositories, 15 queries each and 45 in all. Keep `CORVINT_RCF_QUALIFY`,
  `corvint-rcf-qualification-report/1`, the 25 queries a repository and the rc.4 tests unchanged.
  Requirements: DTP-V1-004, DTP-V1-005. Proof: focused `TestDTPV1004` and `TestDTPV1005` tests,
  and the existing `TestRCFV1008` tests.
- [ ] 4.3 Add owner rows to `.corvint/test-selection.json` and make `tools/rcf-currency/main.go`
  check a second pin, with `TestCurrencyDocsToolsPin`. The file hard-codes the rc.4 values, so the
  second pin needs its own: pin `docs/specs/dtp-qualification.json` (members `commit` and
  `report_sha256`), test `TestDTPV1004Qualification`, query set
  `cmd/corvint-docs/testdata/dtp-v1-qualification/queries.json`, variable `CORVINT_DTP_QUALIFY`,
  report schema `corvint-dtp-qualification-report/1`, and 15 queries and records for each of 3
  repositories. Set `CORVINT_DTP_QUALIFY` empty in `.github/workflows/release-gates.yml`, as for rc.4.
  Requirements: DTP-V1-008. Proof: a changed `locate` source needs a new run.
- [ ] 4.4 Run `TestDTPV1004Qualification` with `CORVINT_DTP_QUALIFY` and the rc.4 qualification with
  `CORVINT_RCF_QUALIFY` on one commit, each with its own configuration and report file. Record the
  build-log entry and both pins, each with the SHA-256 of its own report.
  Requirements: DTP-V1-004, DTP-V1-008. Proof: the entry shows 45 of 45 docs tool queries, 75 of 75
  rc.4 queries and zero unverified passages.

## 5. Promotion

- [ ] 5.1 One commit: the catalog labels, the preview marks on inputs (task 5.2),
  `tools/compatibility-table/surfaces.json`, `docs/COMPATIBILITY.md`,
  `docs/MCP-SERVER.md`, `docs/CAPABILITIES.md`, `README.md`, `docs/RELEASE-NOTES.md`, the
  PROD-DOCS-009 state, CMP-V1-003 item 6 and CMP-V1-005. Extend the surface text, tests and notes of
  the existing row `docs-search-mcp-schemas`, and name the preview inputs and the batch answer in its
  notes and in those of `mcp-schemas`. Add no row, so the catalogue in `tools/compatibility-table/main.go` does not change.
  Requirements: DTP-V1-002, DTP-V1-006, DTP-V1-007. Proof: `make compatibility-check`,
  `make mcp-server-doc-check` and `make openspec-check`.
- [ ] 5.2 In the commit of task 5.1, begin the description of each preview input with "Preview:":
  `query`, `kind` and `paths` of `docs_locate`; `paths`, `kind`, `exclude_kind`, `state`,
  `qualifier` and `run` of `docs_claims`. Change the served text in `internal/mcp/corpusbridge/descriptions.go` and the catalog
  text in `internal/capcatalog/mcp.go`, and regenerate `docs/MCP-SERVER.md`. `path` and `query` of
  `docs_claims` stay unmarked. Add `TestDTPV1002PreviewInputsMarked` to
  `internal/mcp/corpusbridge/parity_test.go`.
  Requirements: DTP-V1-002. Proof: the test fails when a mark is missing or is on a stable input, and
  `make mcp-server-doc-check`.
- [ ] 5.3 Revert drill on a scratch branch.
  Requirements: DTP-V1-009. Proof: the same checks pass on the reverted tree.

## 6. Review

- [ ] 6.1 One independent review of the runner and the promotion commit; fix P0 and P1 findings.
  Requirements: all. Proof: a review record in `docs/build-log/`.

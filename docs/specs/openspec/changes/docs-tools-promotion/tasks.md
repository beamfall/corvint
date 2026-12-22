# Tasks: `docs-tools-promotion`

Waits for the owner (DTP-D1 in `design.md`). Task 2.1 may start earlier, because it applies the
accepted RCF-V1-011.

## 1. Spec

- [ ] 1.1 Record the owner's answer to DTP-D1 in `design.md` and the acceptance log.
  Requirements: DTP-V1-002. Proof: `script/acceptance-log-audit.sh` reports nothing for this change.
- [ ] 1.2 Write `docs/specs/docs-tools-promotion-v1.md` from the accepted delta and index it.
  Requirements: DTP-V1-001 to DTP-V1-009. Proof: `make spec-requirements-check`.

## 2. Tables agree

- [ ] 2.1 Give `corpusRow` in `internal/capcatalog/mcp.go` an availability argument, set the three
  rc.4 tools to `stable`, stop calling them experimental in
  `internal/mcp/corpusbridge/descriptions.go`, and regenerate `docs/MCP-SERVER.md`.
  Requirements: DTP-V1-007. Proof: `make mcp-server-doc-check` and the `tools/list` golden tests.
- [ ] 2.2 Add `TestDTPV1007DocsToolStatusAgrees` and `TestDTPV1001EveryDocsToolHasAnOutcome` to
  `internal/capcatalog/mcp_table_test.go`.
  Requirements: DTP-V1-001, DTP-V1-007. Proof: each fails on a changed label and a missing tool.

## 3. Contracts

- [ ] 3.1 Add schema and output fixtures for the three tools under
  `internal/mcp/corpusbridge/testdata/dtp-contract/`, with `TestDTPV1006DocsToolSchemas` and
  `TestDTPV1006DocsToolOutputs` in `internal/mcp/corpusbridge/parity_test.go`.
  Requirements: DTP-V1-006. Proof: both fail on a renamed or removed field.

## 4. Qualification

- [ ] 4.1 Commit `queries.json` and `queries.sha256` under
  `cmd/corvint-docs/testdata/dtp-v1-qualification/`, with `TestDTPV1003FrozenQuerySet`.
  Requirements: DTP-V1-003. Proof: the test fails on an edited query.
- [ ] 4.2 Extend `cmd/corvint-docs/rcf_qualification_test.go` to `locate`, `claims` and `related`,
  with one injected-failure test for each case DTP-V1-005 names. Keep the rc.4 tests unchanged.
  Requirements: DTP-V1-004, DTP-V1-005. Proof: focused `TestDTPV1004` and `TestDTPV1005` tests,
  and the existing `TestRCFV1008` tests.
- [ ] 4.3 Add owner rows to `.corvint/test-selection.json` and make `tools/rcf-currency` check
  `docs/specs/dtp-qualification.json`, with `TestCurrencyDocsToolsPin`.
  Requirements: DTP-V1-008. Proof: a changed `locate` source needs a new run.
- [ ] 4.4 Run `TestDTPV1004Qualification` and the rc.4 qualification on one commit. Record the
  build-log entry and both pins.
  Requirements: DTP-V1-004, DTP-V1-008. Proof: the entry shows zero unverified passages.

## 5. Promotion

- [ ] 5.1 One commit: the catalog labels, `tools/compatibility-table/surfaces.json`,
  `docs/COMPATIBILITY.md`, `docs/MCP-SERVER.md`, `docs/CAPABILITIES.md`, `README.md`,
  `docs/RELEASE-NOTES.md`, the PROD-DOCS-009 state, CMP-V1-003 item 6 and CMP-V1-005.
  Requirements: DTP-V1-002, DTP-V1-006, DTP-V1-007. Proof: `make compatibility-check`,
  `make mcp-server-doc-check` and `make openspec-check`.
- [ ] 5.2 Revert drill on a scratch branch.
  Requirements: DTP-V1-009. Proof: the same checks pass on the reverted tree.

## 6. Review

- [ ] 6.1 One independent review of the runner and the promotion commit; fix P0 and P1 findings.
  Requirements: all. Proof: a review record in `docs/build-log/`.

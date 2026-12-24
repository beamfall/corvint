# Design: `docs-tools-promotion`

## Evidence behind the outcomes

On 2026-12-22 a `corvint-docs` built from 32f686e97 was run on a scratch repository holding two
Go packages and two documents copied from this one. The corpus was built with `docs corpus manifest
--no-workspace` and `docs corpus build`, with no supplied provider records. This is a probe. It is
not a qualification and does not count toward DTP-V1-004.

| Verb | Result |
|---|---|
| `locate` by path | 1 and 19 records, every one with an anchor |
| `claims` by path and by query | 56 claims; every text equals the lines its anchor names, ignoring one trailing newline |
| `related` | 3 Go import relations, every one with an anchor; the probe held no TypeScript or JavaScript, whose imports are relations since derivation 13 (`DCP-V1-860`) |
| `concept` | 19 records with anchors, overlapping `search` |
| `trace` | 5 results where `get` gave 2, so it is not a subset of `get` |
| `navigation` by a Go file ID | 3 imported packages |
| `navigation` by query, `vocabulary`, `intent`, `dependencies`, `flow` | empty |
| `coverage` | 12 rows, no citation |
| `gaps` | 4 rows with no ID and no anchor |
| `inventory` | 20 records of mixed types a page |
| `info`, `validate` | same payload except the operation name, no passage |
| `journey`, `stability` | tool not listed |

For `locate`, `claims` and `related`, the CLI and MCP receipts were equal after canonical JSON
encoding on each of the five calls compared. The raw bytes differ, because the two surfaces indent
JSON differently.

## Decisions

- Three tools are promoted because they pass four tests: a CLI twin, closed input and output
  schemas, answers whose every passage can be checked against a pinned blob, and a use on a corpus
  built with no extra input. Each other tool fails at least one. An input of a promoted tool that
  fails one of the tests stays preview.
- "Byte-equal" means byte-equal after RFC 8785 canonical JSON encoding, as in RCF-V1-008. Raw
  equality would only test indentation.
- Claim text is checked, not only its anchor. `docs_claims` returns prose a reader will quote. A
  valid anchor beside altered text would pass an anchor-only check. One trailing newline is ignored,
  because a claim holds the text of a line and the pinned blob also holds its line ending.
- Expected emptiness is written in the query set. Without it, a tool that returns nothing passes
  every passage check.
- `docs_locate` is promoted for path lookup only. `corvint-docs docs corpus locate` takes `--path`
  and `--repository`, so a text query has no CLI answer to compare with. Alternative considered: add
  `--query` and `--kind` to the CLI verb. It was rejected here because it adds a surface to the
  release only to qualify it.
- `paths` on `docs_locate` and `docs_claims` stays preview. It returns `corvint-corpus-batch/1`, which
  wraps one receipt for each path, and no CLI verb produces it.
- A preview input is marked where a caller reads it: the input description from `tools/list`, the
  input row in `docs/MCP-SERVER.md`, and the notes in `docs/COMPATIBILITY.md`.
- The existing compatibility row `docs-search-mcp-schemas` is extended. A new row would also need a
  new ID in the catalogue of `tools/compatibility-table/main.go` and new row counts.
- `state`, `qualifier` and `run` on `docs_claims` stay preview. They read supplied status records,
  which none of the three qualification repositories is known to have. Alternative considered: hold
  the whole tool back. It was rejected because the path and query forms do not depend on them.
- `kind` and `exclude_kind` on `docs_claims` stay preview for the same reason. The filter reads claim
  details that only supplied records carry. On a corpus built with no extra input every claim is
  `unspecified`, so the filter returns all claims or none.
- `docs_validate` is not removed although its payload matches `docs_info`. It also rederives the
  artifact from its pinned inputs and refuses on a mismatch, which `docs_info` does not do.
- The query set is new and small: 15 queries for each repository, 45 in all. The rc.4 set is frozen
  by RCF-V1-007, so it is not extended. All five `docs_locate` queries of a repository are path
  queries; `docs_claims` has both path and text queries. The repositories and commits are the same,
  so no new checkout or licence review is needed.
- The second qualification has its own variable, report schema, report file and pin. The rc.4 report
  is checked for 25 queries a repository, so one shared report would change a frozen check.
- The rc.4 runner is extended in place. Its session, canonical encoder, passage verifier and
  checkout snapshot do not depend on the operation. Only query collection and the record shape do.
- No ranking evaluation is added. This change does not alter ranking, order stays preview, and
  RCF-V1-010 still reruns DCS-V1-404 when ranking changes.
- The table correction for the three rc.4 tools ships first and alone. It does not depend on
  acceptance of this change, since RCF-V1-011 already made those tools stable.

## Failure modes

- A passage or claim text that does not match its pinned blob fails the run and blocks all three
  tools until it is fixed and the whole set is rerun. The query is not dropped or edited.
- A CLI and MCP difference fails the run (PROD-DOCS-010).
- A query marked `records` that returns none fails the run, and so does one marked `empty` that
  returns a record.
- If one tool cannot pass, it is taken out of scope by amending this change. It keeps its
  experimental label with the reason, and the other two may proceed with a new run.
- A missing repository or skipped live run is `NOT_RUN`, never a pass.
- A `docs_*` tool with no outcome, or with labels that disagree between tables, fails a test.

## Acceptance evidence

- The query-set file and its SHA-256, committed before the first run.
- A build-log entry with the commit, query-set digest, artifact digests, counts of queries, records
  and passages, zero unverified passages, and the checkout status before and after. Beamfall
  evidence holds digests and counts only.
- Focused tests that inject each failure and see the run fail.
- The promotion commit with `make compatibility-check`, `make mcp-server-doc-check`,
  `make spec-requirements-check` and `make openspec-check` passing.

## Rollback

Before a release carries the labels, revert the promotion commit. The three tools return to
`experimental` and `preview`, with no data migration. The table correction for the rc.4 tools is a
separate commit and stays. After publication, narrowing or removal follows the CMP-V1-004 notice
rule. Reverting the runner commit also removes the query set and its owner rows.

## Owner decisions

- DTP-D1: may the input and output schemas of `corvint.docs_locate` (path lookup only),
  `corvint.docs_claims` (path and text lookup only) and `corvint.docs_find_related` join the stable
  set for 1.x, with every preview input of DTP-V1-002 and the batch answer left out?
  Recommended: yes, once DTP-V1-004 passes. This is the same kind of decision as RCF-D2.
  Answer (owner, 2026-12-22): "Accept", to the question "Do you accept making those three
  documentation tools part of the stable 1.x set once they pass qualification?". The question stated
  path lookup for `docs_locate` and path and text lookup for `docs_claims`. The preview inputs and
  the batch answer stay out. A tool that does not pass DTP-V1-004 stays experimental.

## Risks

- The runner, catalog and descriptions are rc.4 qualification triggers. This change therefore
  makes the pin in `docs/specs/rcf-qualification.json` stale and needs a fresh rc.4-scope run
  (RCF-V1-013). Both runs should be made together, on one commit, before the rc.5 tag.
- The whole-repository corpora are much larger than the probe and may show claims whose text is
  not a plain copy of the cited lines. The run would then fail, and the claim format or the scope
  has to be settled first.
- A stable schema limits later changes to these tools within 1.x to additions.

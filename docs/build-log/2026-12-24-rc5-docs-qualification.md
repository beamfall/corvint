# 2026-12-24: rc.5 docs search and docs tools qualification (RCF-V1-008, DTP-V1-004)

Requirements: RCF-V1-008, RCF-V1-009, RCF-V1-010, DTP-V1-002, DTP-V1-004, DTP-V1-005, DTP-V1-008, DTP-V1-009.
Changes: `docs-tools-promotion`, tasks 4.4 to 5.3; `rc4-candidate`, the rerun rule of RCF-V1-010.
Tickets: V1-5831, V1-5689.

## Result

PASS for both qualifications: 75 of 75 docs search queries and 45 of 45 docs tool queries, with no
unverified passage. Two runs on one commit gave byte-identical reports.

| Field | Value |
| --- | --- |
| Corvint commit under test | `7644b2f2febf75f2b52f8b6b4052281730379fbc` (tree `908e5064691747ecb6cbf45e8706005d3d10f1aa`) |
| Toolchain and host | go1.27.5, WSL lane host (Linux/amd64) |
| Query set digests | docs search `d1ade010f0c6f6b4c08b7fc2bafecef1e3e0780556100e50c3d8ad0d8ff1e5a0`; docs tools `3c2044eb9559e7f30d2f0b2a1580f33db9ab8f9d1eefad2443ef8d29d0dcac64` |
| `TestRCFV1007FrozenQuerySet`, `TestDTPV1003FrozenQuerySet` | PASS |
| `TestRCFV1008Qualification` | PASS, 89.64 s and 90.55 s |
| `TestDTPV1004Qualification` | PASS, 55.63 s and 56.39 s |
| `TestDTPV1005` failure tests | PASS |
| `TestDCSV1404SearchRankingEvalFixture` | PASS in both runs, at the same commit on darwin/arm64 |
| Docs search report sha256, both runs | `8f9b4060fd6da0a54afeba6bb7bf819f17cf2db708808d671e0fdf90e733e918` |
| Docs tools report sha256, both runs | `08f922dbdd4e41258367046b93d7583c296090f1865cff3ec37e3b61bb4a38f3` |

| Repository | Pinned commit | Evidence | Docs search: queries, passages | Docs tools: queries, passages | Unverified | Artifact sha256 |
| --- | --- | --- | --- | --- | --- | --- |
| corvint | `3dc980b7aec44eb4f880f3bdaec2fc2a23da2102` | full | 25, 504 | 15, 175 | 0 | `48af5b073372c93e852c81d0879e8c5b44a8a92f09dbf8d8f91f13b6f5c79a7c` |
| beamfall | `947a28cc384b40643f7417b334f6b3490aa2b206` | digest-only | 25, 570 | 15, 177 | 0 | `188be6af9d2ce5ef447bce6d469e2b0187c92147d803c9d7d44516cffb99e0bc` |
| vue (`vuejs/core`) | `148fdacdc3a67aaa2b8d1b615da227c3fcc2df53` | full | 25, 886 | 15, 329 | 0 | `c050cbfbe632f13563057349f8d5f03ba5eb27b8b11553390c052dfd28a789cf` |

Each query has one record: 25 for docs search and 15 for docs tools per repository. The `git status` of
every pinned checkout was empty before and after
(`e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`).

The runs followed `docs/RELEASE-RUNBOOK.md` in a clean worktree. A further run of
`make rcf-qualify RCF_QUALIFY_DIR=...` alone, from a clean clone at the same commit, passed in 89.23 s
with the same docs search report digest (V1-5689). The pinned repositories came from
local copies through a Git URL rewrite, at the commits above. The earlier trial of the docs tools
failed on `vue-11` to `vue-14` because the vue corpus had no relation; rc.5 reads TypeScript and
JavaScript imports, and those queries now pass.

## Order of the promotion

DTP-V1-002 allows new labels only after a pass. The first pass was on
`cd979eba0c91f7b8562fa5b57f748b81e48e569d` (the merge of pull request 307), the same day, with the
same two report digests. The promotion commit `7644b2f2f` changed trigger paths, so the runs above
repeated both qualifications on it. They are the runs the pins name.

## Revert drill (DTP-V1-009)

`git revert` of the promotion commit in a scratch worktree gave the exact tree of its parent.
`make compatibility-check` and `make mcp-server-doc-check` passed on it, and so did
`TestDTPV1001EveryDocsToolHasAnOutcome` and `TestDTPV1007DocsToolStatusAgrees`. `make openspec-check`
first refused a stale `docs/specs/REQUIREMENTS.tsv`: the parent, which set the version line, had not
regenerated that table. After `make spec-requirements` it passed.

## Independent review (task 6.1)

A reviewer who did not write the change read the runner, the promotion and this record on 2026-12-24,
without running Go. No P0. Two P1 findings were about this record: it did not name the ranking
evaluation on the pinned commit, and the revert drill did not name its tests. Both are now recorded
above. Two sentences that still called every MCP schema preview, or counted three tools, were
corrected. A second reviewer found no open P0, P1 or P2. Left as a follow-up: the `rcf-currency` job
of `release-gates.yml` clears `CORVINT_RCF_QUALIFY` but not `CORVINT_DTP_QUALIFY`, which hosted
runners do not set.

## Pins

`docs/specs/rcf-qualification.json` and `docs/specs/dtp-qualification.json` name this commit and the
two reports. They hold for a candidate only while
`go run ./tools/rcf-currency --candidate FULL_SHA` reports no trigger-path change from it.

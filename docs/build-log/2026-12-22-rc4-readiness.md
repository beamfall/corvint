# 2026-12-22: v1.0.0-rc.4 readiness record (RCF-V1-003), second pass

Requirements: RCF-V1-003. Change: `rc4-candidate`, task 4.2.

## Result

READY. Every row is `PASS` or `WAIVED` on the candidate commit
`3e70c063821b7330383d78112eceeae6dd875fee` (Corvint 1.0.0-rc.4, build 274),
so RCF-V1-003 no longer holds the tag. The owner waived rows 1 to 3 for rc.4 only. This record replaces the
[first pass](2026-11-18-rc4-readiness.md).

| # | Item | Status | Evidence or blocker |
| --- | --- | --- | --- |
| 1 | M4 merged (H7) | WAIVED | Owner, 2026-12-22, in chat: "do it", answering "Do you want to waive the M4 merge, the old code removals and the flow link sign-off for RC4 only?" It covers rc.4 only; the item stays required for 1.0. State when waived: No layering and release merge (PRODUCT-PLAN-1.0 milestone M4) was found in the history of `origin/main`. |
| 2 | Removals done | WAIVED | Owner, 2026-12-22, in chat: "do it", answering "Do you want to waive the M4 merge, the old code removals and the flow link sign-off for RC4 only?" It covers rc.4 only; the item stays required for 1.0. State when waived: The `source-removal` change has 1 of 17 tasks ticked. Batches B0 to B3 have landed without their tasks being ticked. No evidence was found for B4 to B11. |
| 3 | Flow links signed (H6) | WAIVED | Owner, 2026-12-22, in chat: "do it", answering "Do you want to waive the M4 merge, the old code removals and the flow link sign-off for RC4 only?" It covers rc.4 only; the item stays required for 1.0. State when waived: The `flow-link-proposals` change has 7 of 8 tasks done. Task 8, the recorded Corvint proposals and acceptances, is open. |
| 4 | Held-out pools sealed (PRR-V1-011) | PASS | The four pool files and their SHA-256 files are on `main` from merge `b222a9f59` (pull request 301), an ancestor of the candidate. Each hash matches its file; the pools list 5 Go, 5 JS/TS, 6 Python and 5 Ruby repositories. The tag commit seeds the draw (PRR-V1-004) and the draw is never repeated. |
| 5 | Release gates pass on the commit (V1-3177, V1-3055, V1-4850) | PASS | [`release-gates.yml` run 51202792751](https://github.com/beamfall/corvint/actions/runs/51202792751), dispatched on the candidate commit, passed every gate job, including the full gate on ubuntu-24.04 and macos-15. The three tickets are still open. |
| 6 | Tag workflow build job (REL-V1-005) | PASS | The `build` job in `.github/workflows/release-binaries.yml` built the rc.3 archives (run 44356855906). A rehearsal of its steps for rc.4 found that the flow-report smoke used an outdated fixture; [pull request 303](https://github.com/beamfall/corvint/pull/303) corrects it, and the rehearsal then passed every step on linux/amd64. The job runs again for the rc.4 tag. |
| 7 | Three-target `binaries.json` (REL-V1-008) | PASS | `tools/release-binary/binaries.json` lists darwin/arm64, linux/amd64 and linux/arm64. |
| 8 | Core-set archives installable by `corvint-update` (V1-5473) | PASS | Live proof of 2026-11-18 on darwin/arm64 against published rc.3, described in the first pass. The ticket is still open. |
| 9 | RCF-D1 applied; V1-5545 retired | PASS | Task 4.1 is done: MTT-V1-010 is superseded and the three archives are kept. V1-5545 is COMPLETED. |
| 10 | Candidate-byte linux/amd64 qualification workflow (V1-0374) | PASS | The `linux-core` job of [`release-gates.yml` run 51202792751](https://github.com/beamfall/corvint/actions/runs/51202792751) rebuilt the archives and matched the candidate's `SHA256SUMS`, SHA-256 `fce639284605faab37d5faf56ccb40b493bfb04b594aa1b6f61d1c2df305ed27` (`verdict=CANDIDATE_BYTES`). The ticket is still open. |
| 11 | Commit authorship on `origin/main` (V1-5621) | PASS | The history was rewritten on 2026-11-18 with owner approval. The ticket is COMPLETED. |
| 12 | RCF-V1-006 to RCF-V1-011 delivered | PASS | See the [2026-11-18 qualification record](2026-11-18-rc4-docs-qualification.md). |
| 13 | Qualification current for the candidate (RCF-V1-010) | PASS | The qualification passed on `b69738d02` and the pin names it ([record](2026-12-22-rc4-docs-qualification.md)). The `rcf-currency` job of [`release-gates.yml` run 51202792751](https://github.com/beamfall/corvint/actions/runs/51202792751) found no trigger change between that commit and the candidate. V1-5692 is COMPLETED. |

## Candidate evidence

- The five archives built on darwin/arm64 and rebuilt independently on linux/amd64 are
  byte-identical (`SHA256SUMS` digest in row 10). The published archives are built from the notes
  commit (build 275), so their `SHA256SUMS` differs from that digest. The two commits differ only in
  Markdown under `docs/` (ARTIFACT-RDY-V0-003).
- On darwin/arm64 the install lifecycle, the rc.3 to rc.4 upgrade and rollback, and the hostile
  regressions pass. The hostile matrix reports `memory-resident` as `NOT_COVERED`.
- `linux-core` in the run of row 5 covers the linux/amd64 lifecycle, including the upgrade from
  rc.3. Its hostile matrix also reports `case-folds-context-index` as `NOT_RUN`. linux/arm64 and
  darwin/amd64 lifecycles are `NOT_RUN`.
- V1-0019 is `NOT_RUN`: its draw is seeded by the tag commit, so it follows publication
  (RCF-V1-004).

## Owner decisions for rc.4

Both were approved in chat on 2026-12-22, as decision 0433 and decision 0544 item 1 require:

- **Signing:** "Release RC4 unsigned". `policy/signing` is `NOT_RUN` under decision 0544
  (the policy of decision 0433) with the reason
  `No signing: SHA256SUMS only; publisher identity NOT_VERIFIED`.
- **Toolchain:** "Accept Go 1.27.5". On that day go.dev listed go1.27.5 (2026-12-08) as the newest
  release, and no later security release.

## What remains

- Rows 1 to 3 are waived for rc.4 only. They stay open requirements for 1.0.
- The owner approved pushing the tag and publishing the prerelease (chat, 2026-12-22), on the
  condition that every remaining release check passes. The tag workflow must pass before
  publication.
- The published archives must pass their own checks first. The install lifecycle and the rc.3 to
  rc.4 upgrade and rollback run again on the build 275 archives, and the hostile regressions on
  their source commit, on darwin/arm64 and linux/amd64. Publication is refused if any of them fails
  or if the archives those checks used differ from the tag workflow's.
- Tasks 4.3, 4.4 and 5.1 close after publication. They closed with the
  [publication record](2026-12-22-rc4-publication.md).

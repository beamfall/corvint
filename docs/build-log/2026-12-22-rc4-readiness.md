# 2026-12-22: v1.0.0-rc.4 readiness record (RCF-V1-003), second pass

Requirements: RCF-V1-003. Change: `rc4-candidate`, task 4.2.

## Result

HOLD. The tag `v1.0.0-rc.4` MUST NOT be pushed: rows 5, 10 and 13 are `NOT_RUN`. This pass reads
`origin/main` at `af6ae42ca59a94c6fc3cc7586ae988658443bcf7`, and row 4 at `b222a9f59`. The candidate commit is not chosen
yet, so rows 5, 10 and 13 must be read again on it. The owner waived rows 1 to 3 for
rc.4 only. It replaces the [first pass](2026-11-18-rc4-readiness.md).

| # | Item | Status | Evidence or blocker |
| --- | --- | --- | --- |
| 1 | M4 merged (H7) | WAIVED | Owner, 2026-12-22, in chat: "do it", answering "Do you want to waive the M4 merge, the old code removals and the flow link sign-off for RC4 only?" It covers rc.4 only; the item stays required for 1.0. State when waived: No layering and release merge (PRODUCT-PLAN-1.0 milestone M4) was found in the history of `origin/main`. |
| 2 | Removals done | WAIVED | Owner, 2026-12-22, in chat: "do it", answering "Do you want to waive the M4 merge, the old code removals and the flow link sign-off for RC4 only?" It covers rc.4 only; the item stays required for 1.0. State when waived: The `source-removal` change has 1 of 17 tasks ticked. Batches B0 to B3 have landed without their tasks being ticked. No evidence was found for B4 to B11. |
| 3 | Flow links signed (H6) | WAIVED | Owner, 2026-12-22, in chat: "do it", answering "Do you want to waive the M4 merge, the old code removals and the flow link sign-off for RC4 only?" It covers rc.4 only; the item stays required for 1.0. State when waived: The `flow-link-proposals` change has 7 of 8 tasks done. Task 8, the recorded Corvint proposals and acceptances, is open. |
| 4 | Held-out pools sealed (PRR-V1-011) | PASS | The four pool files and their SHA-256 files are on `main` from merge `b222a9f59` (pull request 301), an ancestor of the candidate. Each hash matches its file; the pools list 5 Go, 5 JS/TS, 6 Python and 5 Ruby repositories. The tag commit seeds the draw (PRR-V1-004) and the draw is never repeated. |
| 5 | Release gates pass on the commit (V1-3177, V1-3055, V1-4850) | NOT_RUN | The scheduled `release-gates.yml` run 50834875371 on `main` at `639c4ba05` (2026-12-21) passed every gate job. It must pass on the candidate commit. The three tickets are still open. |
| 6 | Tag workflow build job (REL-V1-005) | PASS | The `build` job in `.github/workflows/release-binaries.yml` built the rc.3 archives (run 44356855906). It runs again for the rc.4 tag. |
| 7 | Three-target `binaries.json` (REL-V1-008) | PASS | `tools/release-binary/binaries.json` lists darwin/arm64, linux/amd64 and linux/arm64. |
| 8 | Core-set archives installable by `corvint-update` (V1-5473) | PASS | Live proof of 2026-11-18 on darwin/arm64 against published rc.3, described in the first pass. The ticket is still open. |
| 9 | RCF-D1 applied; V1-5545 retired | PASS | Task 4.1 is done: MTT-V1-010 is superseded and the three archives are kept. V1-5545 is COMPLETED. |
| 10 | Candidate-byte linux/amd64 qualification workflow (V1-0374) | NOT_RUN | The `linux-core` job binds the candidate through its `candidate_sums_sha256` input. The run on the candidate archives remains. |
| 11 | Commit authorship on `origin/main` (V1-5621) | PASS | The history was rewritten on 2026-11-18 with owner approval. The ticket is COMPLETED. |
| 12 | RCF-V1-006 to RCF-V1-011 delivered | PASS | See the [2026-11-18 qualification record](2026-11-18-rc4-docs-qualification.md). |
| 13 | Qualification current for the candidate (RCF-V1-010) | NOT_RUN | The qualification passed again on `b69738d02`, which includes the audit fixes, and the pin names it ([record](2026-12-22-rc4-docs-qualification.md)). V1-5692 is COMPLETED: the `rcf-currency` job of `release-gates.yml` compares the candidate with the pin. That job must pass on the candidate. |

## What frees the tag

- Rows 1 to 3 are waived for rc.4 only. They stay open requirements for 1.0.
- Rows 5, 10 and 13 need one `release-gates.yml` dispatch on the candidate commit, with
  `release` set to `1.0.0-rc.4` and `candidate_sums_sha256` set to the digest of the candidate's
  `SHA256SUMS`.

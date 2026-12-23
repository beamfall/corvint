# Repository guidance V0

Owner: Russell Lewis
Date: 2026-09-13
Requirement prefix: `RGV-V0`
Intent status: accepted (owner first-release instruction, 2026-09-13); RGV-V0-015 proposed (V1-0995); RGV-V0-050 accepted under the owner's standing auto-accept (2026-10-11; V1-2053)
Delivery status: experimental
Health: KEEP

## Agent digest
- Claim: The guidance commands are cut; what is left is the clean-HEAD, ancestry and own-binary admission of `corvint review` (proposed, V1-5837).
- Status: accepted (owner first-release instruction, 2026-09-13); RGV-V0-015 proposed (V1-0995); RGV-V0-050 accepted under the owner's standing auto-accept (2026-10-11; V1-2053); experimental.
- Exists: the admission in `internal/genesis/guidance.go`; the command itself is `review-evidence-check-v1.md`.
- Blocked on: integrated first-release qualification; no authority or coverage promotion.
- Read next: Requirements; Acceptance and rollback.

## Intent and non-goals

The owner requested the CodeSage-inspired feature-discovery, overview, and review ideas in the
first release. This is deterministic local composition, not model inference, embeddings, SCIP,
Serena integration, remote branch discovery, benchmark superiority, or accepted feature authority.
The existing explicit-ID `feature FEATURE_ID` command retains its grammar and semantics.

## Requirements

- **RGV-V0-001:** The `features` and `overview` commands MUST NOT exist: a call to either gets the usage refusal and exit 2. `corvint review` is the evidence check of [`review-evidence-check-v1.md`](review-evidence-check-v1.md) and MUST NOT carry a `features` or `changedFeatures` member, languages, entrypoints, manifests or `nextCalls`. (amended 2026-11-11, decision 0597; amended 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): the guidance document and `--max-refs` are cut)
- **RGV-V0-002:** `corvint review` MUST capture a clean HEAD, take its answer from that immutable commit and tree, and recheck HEAD and status before emission. Dirty worktrees and drift MUST refuse with `unsupported-repository-guidance`; malformed arguments refuse without observation, trace, index or repository writes. (amended 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): one command is left)
- **RGV-V0-003:** Retired 2026-11-11 (decision 0597): the inferred feature list is cut; review still reads the Genesis inventory for RGV-V0-013, and feature maps come from flows (decision 0596 G25). The ID stays for traceability.
- **RGV-V0-004:** Retired 2026-11-11 (decision 0597): regex feature discovery is cut. The ID stays for traceability.
- **RGV-V0-005:** Retired 2026-11-11 (decision 0597): `overview` is cut; `corvint affected` and `corvint impact` answer change questions. The ID stays for traceability.
- **RGV-V0-006:** Retired 2026-11-11 (decision 0597): only `features` and `overview` emitted `nextCalls`. The ID stays for traceability.
- **RGV-V0-007:** Review MUST require a full immutable ancestor base. (amended 2026-11-11, decision 0597; amended 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): RVE-V1-001 states the plan it recomputes)
- **RGV-V0-008:** Retired 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): the local branch overlap hints are cut with the guidance document; `corvint review` reads no other ref. The ID stays for traceability.
- **RGV-V0-009:** Retired 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): no branch is compared, so there is no overlap to skip or intersect. The ID stays for traceability.
- **RGV-V0-010:** Retired 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): the path and overlap bounds belonged to the branch hints; the bounds of the evidence check are in `review-evidence-check-v1.md`. The ID stays for traceability.
- **RGV-V0-011:** Git subprocesses MUST use trust-isolated existing adapters, no replacement/graft-sensitive ancestry, a shared deadline and contained cleanup. No child scripts execute. (amended 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): review materializes no snapshot, so it leaves no scratch path to clean up)
- **RGV-V0-012:** Real committed fixtures MUST verify immutable evidence, deterministic bytes, drift, refusals and unchanged repository and ledger state. Promotion beyond experimental requires separately accepted evidence. (amended 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): the branch fixtures went with the branch hints)
- **RGV-V0-013:** Review recomputes a plan with this binary, so it MUST apply the AFP-V0-846 judgement of its own binary before planning: a `self-binary-stale` binary refuses with exit 2, the error code `self-binary-stale`, the AFP-V0-846 detail and a `fix:` clause naming the rebuild (`go install ./cmd/corvint`) and the uninstalled build (`go run ./cmd/corvint review --base FULL_SHA`), writing no body. Review accepts no `--accept-stale-binary`. A `self-binary-unverified` binary MUST NOT give a CLEAN answer: the plan input is `NOT_OBSERVED` and stderr carries the ACX-V0-750 notice. A fresh binary, or one Corvint cannot judge, is unchanged. (proposed, experimental; V1-5012, 2026-11-11; applies AFP-V0-9730 to review; amended 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): the embedded `review.affected` receipt and its inventory fallback are cut) Rollback: drop the judgement in `checkReview` (`cmd/corvint/review_check.go`).
- **RGV-V0-014:** Retired 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): the review body makes no repository gate claim. The ID stays for traceability.
- **RGV-V0-015:** Retired 2026-12-22 (proposed, V1-5837; change `review-evidence-check`): the review body embeds no affected document; `corvint affected --base FULL_SHA` prints it. The ID stays for traceability.
- **RGV-V0-050:** (accepted under the owner's standing auto-accept, 2026-10-11; V1-2053) The RGV-V0-002 dirty-worktree refusal MUST name the dirty paths: the total count and, in `git status --porcelain=v1` order, the status code and quoted path of at most the first 8 entries, with `(+N more)` for the rest. When any entry is untracked it MUST also state that Corvint runs Git without global configuration (decision 0158), so a path ignored only by a global excludes file (`core.excludesFile` or `~/.config/git/ignore`) is untracked here, and name the fix: a tracked `.gitignore` or `.git/info/exclude`. The refusal code, its trigger and the no-observation rule are unchanged. Non-goal: honouring global excludes, and the `MIXED` worktree state of the MCP binding, whose dirty set lives in the context index. Rollback: restore the fixed refusal text.
- **RGV-V0-955:** Retired 2026-11-11 (decision 0597): `overview` and `features`, the only commands it governed, are cut; `review` still refuses every dirty state under RGV-V0-002. The ID stays for traceability.
- **RGV-V0-956:** Retired 2026-11-11 (decision 0597): `features` and `feature` are cut. The ID stays for traceability.

## Bounds and failure modes

One invocation has a 60-second global deadline, 2,048 contained Git operations, a 10-second per-Git
limit and 64 MiB aggregate Git output. `unsupported-repository-guidance` includes dirty, drift,
ancestry, layout, deadline and output refusal reasons. Rollback removes the `review` route without
changing explicit feature authority or existing gates.

## Acceptance and rollback

The tests below live in `cmd/corvint/repository_guidance_test.go`, `cmd/corvint/review_check_test.go`
and `cmd/corvint/review_removed_verbs_test.go`; the RGV-V0-050 test and the Git output budget test are
in `internal/genesis/guidance_test.go`.
Genesis Git containment retains the existing `TestDescendantCleanupOnCancellation` and
`TestDescendantCleanupOnTimeout` regressions in `internal/gitrun/gitrun_unix_test.go`.

| Requirement | Test |
|---|---|
| RGV-V0-001 | TestRepositoryGuidanceRemovedVerbsRefuse; TestRemovedGuidanceVerbsKeepTheirBytes |
| RGV-V0-002 | TestRepositoryGuidanceRefusalsDoNotObserve; TestGuidanceReviewRefusesUntrackedDirt; TestRVEV1007ReviewRefusals |
| RGV-V0-003 | retired (decision 0597) |
| RGV-V0-004 | retired (decision 0597) |
| RGV-V0-005 | retired (decision 0597) |
| RGV-V0-006 | retired (decision 0597) |
| RGV-V0-007 | TestRVEV1007ReviewRefusals |
| RGV-V0-008 | retired (proposed, V1-5837) |
| RGV-V0-009 | retired (proposed, V1-5837) |
| RGV-V0-010 | retired (proposed, V1-5837) |
| RGV-V0-011 | TestRepositoryGuidanceAncestryTrustAndDeadline; TestRepositoryGuidanceNestedGitOutputBudget |
| RGV-V0-012 | TestRepositoryGuidanceRefusalsDoNotObserve; TestRVEV1007ReviewIsCleanAfterACompleteRun |
| RGV-V0-013 | TestReviewJudgesSelfBinaryFreshness_V15012 in `cmd/corvint/repository_guidance_stale_test.go` (stale refused with exit 2, the code, the fix: line and no opt-in, stdout empty) |
| RGV-V0-014 | retired (proposed, V1-5837) |
| RGV-V0-015 | retired (proposed, V1-5837) |
| RGV-V0-050 | TestGuidanceDirtyRefusalNamesPathsAndGlobalExcludes (a path ignored only by `~/.config/git/ignore`, a tracked modification without the hint, and the 8-path bound) |
| RGV-V0-955 | retired (decision 0597) |
| RGV-V0-956 | retired (decision 0597) |

Focused results and independent review are recorded in BUILD-LOG. Root owns final frozen full gate,
CEM/OCM and first-release integration; focused results alone do not assert promotion.

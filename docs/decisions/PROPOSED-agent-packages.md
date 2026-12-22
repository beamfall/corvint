# Proposed: rebuild the agent packages and replace PRS-V1-006

- Date: 2026-12-22
- Status: proposed; owner acceptance pending. This file has no decision number and no row in
  `docs/decisions/README.md`. Until the owner accepts it, `AGT-V1-028` allows no build work.
- Scope direction: on 2026-12-22 the owner said in chat that the agent packages are in scope for
  `1.0.0-rc.5`. That sets scope. It does not accept this text.
- Would supersede: decision 0594 item 1, in part. Would replace: `PRS-V1-006`, and with it
  rows 5 and 6 of decision 0373, which ratified it.
- Read with: `docs/specs/openspec/changes/agent-packages/` (the change; `AGT-V1-001` to `-030`) and
  decision 0596 (G19 to G21, R5, R25, R27, R39, R40, D2, D4, D5, D17, N5, N6).

## Context

Decision 0596 accepted the outcome: Claude Code and Codex block 1.0 at a full bar, and OpenCode and
Pi ship as preview (G19). It left the older texts to a later agent decision
(`docs/specs/PRODUCT-PLAN-1.0.md:2197@cbd64180`). This is that decision. Today `integrations/` holds
two skill-only packages, with no hooks and no MCP registration, and no package is qualified.

## Decision

1. **What returns.** Commit `841a58cbd` (2026-11-09) removed the hook adapters, the MCP plugin
   wiring and the OpenCode and Pi packages, citing decision 0594. Item 1 of 0594
   (`docs/decisions/0594-refocus-on-test-selection-2026-11-09.md:41-45@594f06db`) names "the
   OpenCode qualifier, the native hook observer" but no hook adapter or package, so this reversal is
   stated against the commit. After-edit, end-of-turn, session-start and after-compaction hooks, MCP
   registration in packages, and the OpenCode and Pi packages return as a rebuild. The commit is not
   reverted: only its event mappings, payload fixtures and qualification harness may be reused
   (`PROD-INT-025`).
2. **What stays cut.** Context injection, MCP tools that return retrieved context, the LSP server,
   the evaluation runner, the shared `corvint-harness-event/0` profile and its event layer, and the
   Gemini CLI package. This record changes no other item of decision 0594.
3. **PRS-V1-006 is replaced** (`docs/specs/corvint-1.0-product-and-release-v1.md:356-358@76775ce6`;
   evidence row at `docs/specs/corvint-1.0-product-and-release-v1.md:560@c34ff9a8`). The new rule:
   the plain CLI stays in Core scope; Claude Code and Codex must meet `AGT-V1-008` to `AGT-V1-021`
   and qualify under `AGT-V1-023` before 1.0. "At FALLBACK" and "Formal FULL ... MUST NOT block
   Core" no longer apply. OpenCode and Pi are preview and never block, and Pi is installed only on
   opt-in. The FALLBACK and FULL host vocabulary and the nine HLQ cases give way to one meaning of
   "supported": a retained pass for an exact agent version, model, package version, Corvint version
   and operating system.
4. **Retired specs stay retired.** `agent-harness-integration-v0.md` and
   `host-lifecycle-qualification-v1.md` stay as history. The first commit of the change annotates
   the `PRS-V1-006` citations at `docs/specs/host-lifecycle-qualification-v1.md:13@3a57eacb`,
   `docs/specs/host-lifecycle-qualification-v1.md:27@663cd515`,
   `docs/specs/host-lifecycle-qualification-v1.md:84@d1dcd932` and
   `docs/specs/public-release-v0.md:97@217d4a9a`. The first spec does not cite `PRS-V1-006`, so it
   needs no annotation.
5. **Home and licence.** The packages, generator, skills and harness live in
   `beamfall/corvint-agents` under Apache-2.0 (R25), the terms this repository has had since
   decision 0586 (`LICENSING.md:5-10@6536f97b`). No licence boundary is crossed and decision 0002
   needs no amendment. The logic stays in the `corvint` binary.
6. **Removal of `integrations/`.** `integrations/claude-code/**`, `integrations/codex/**` and
   `integrations/README.md` leave only after the first `corvint-agents` release that qualifies both
   Claude Code and Codex, with the migration note for dropped skills (`AGT-V1-027`).
   `instruction-profiles.json` is kept.
7. **Safety limits.** `CORVINT_HOOKS=off` makes every shim exit 0 silently before it calls the
   binary (`AGT-V1-021`). No hook or skill adds repository content to a conversation
   (`AGT-V1-019`). Session state holds only paths, commit SHAs and timestamps, in the user cache
   directory, outside the repository and `.corvint/`; it is bounded, expires and is never an input
   to ranking, evidence, authority or learning (`AGT-V1-022`). Invariant 4 already permits it
   (`AGENTS.md:29@222675ff`).
8. **Qualification.** It runs on Linux and macOS with the owner's logged-in subscription clients on
   the owner's machines, with no API keys, no spend cap and no GitHub-hosted runner (R39, R40). The
   D2 pass rule is committed before the first run. A run that did not happen is `NOT_RUN`, never a
   pass. The next section says what happens if the runs have not passed by the freeze.
9. **Pi order.** The note at `docs/EXTENSION-ECOSYSTEM.md:125@6c984395`, "Add only after the four
   existing adapters pass", is superseded. Its warning that Pi packages run with full system access
   stands, and is why Pi is opt-in.
10. **Relation to answer 18.** The change asked for this to be part of the single decision that
    supersedes the pre-cut contract. That decision is 0596, accepted on 2026-11-10, and it is not
    reopened. This record completes it for `PRS-V1-006` and takes its own number on acceptance.

## If qualification has not passed by the freeze

The sources do not settle this. `AGT-V1-001` and `PROD-INT-023` make both hosts block 1.0.
`PROD-INT-012` lets the owner demote any unproven requirement by a written note before the freeze.
The accepted freeze date, 2026-12-15 (`PROD-INT-013`), has passed, and no later date is recorded.

| Choice | Effect |
|---|---|
| A. Hold, no exit | 1.0 waits until both hosts pass, however long that takes. |
| B. Hold, with an owner exit (recommended) | 1.0 waits. The owner may demote one or both hosts to preview in a written note that names the host and each scenario that failed or is `NOT_RUN`. |
| C. Demote automatically | An unqualified host ships as preview and 1.0 is not held. |

B keeps the bar, uses the exit decision 0596 already has, and leaves the call with the owner. Under
every choice an unqualified host is never called supported, and `integrations/` stays. `rc.5` may
carry the packages before they qualify if its notes call them unqualified.

## Rollback

Before acceptance, delete this file. After it, a later decision withdraws the change: the thirty
`AGT-V1` IDs are retired, not reused, and `PRS-V1-006` applies again. Users set `CORVINT_HOOKS=off`
or uninstall the package.

## What the owner accepts

> I accept PROPOSED-agent-packages: it supersedes decision 0594 item 1 in part and replaces
> PRS-V1-006 as written in points 1 to 10, with the recommended answer to each open choice.

Open choices. The sentence takes each recommendation unless the owner names another answer:

1. **Not qualified by the freeze: A, B or C?** Recommended: B.
2. **Which freeze applies to agent versions?** Recommended: the commit tagged as the final release
   candidate (M8). Agent versions and models are pinned, and any demotion note is written, before
   that tag. This replaces 2026-12-15 for the agent packages only.
3. **May `beamfall/corvint-agents` be created as a public repository now?** It does not exist, and
   decision 0596 keeps its creation and visibility with the owner. Recommended: yes, created empty
   on acceptance. Publishing any package or npm version still needs separate owner approval.

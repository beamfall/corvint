# Design: `release-process`

## Decisions

- Calendar (owner decision R2, 2026-11-09; G10a; review finding 1; owner decision H1 (2026-11-10)).
  M5a tags a qualification candidate about 2026-12-08. The freeze is the day the owner records the
  demotion decisions from the verdicts on the freeze candidate (owner, 2026-12-23; it was the day
  `v1.0.0-rc.5` is tagged, and before that 2026-12-15). Stable is promoted no earlier than the
  latest of four dates: 2027-01-05; the end of the 21-day Tasks RC trial (2026-12-08 to 2026-12-29
  unless it restarts); the Corvint RC publish date plus 21 days; and the end of the 7-day soak
  (REL-V1-003, PROD-INT-013).
- Clock restarts (owner decision H1 (2026-11-10)). A code change in the Corvint RC restarts the
  soak and the RC-publish clock and does not restart the Tasks trial. The Tasks trial restarts as
  TCF-V1-009 says, on a store format change. A late batch (B8b, B11) restarts a clock only if it
  changes a shipped binary, read here as a binary listed in `binaries.json`; it then counts as a
  code change in the Corvint RC. A batch that changes only `.github` files restarts nothing. How
  "changes a shipped binary" is tested (changed build inputs or a changed built digest) is not
  decided by H1.
- Tag first (review finding 3). The candidate tag is pushed first. Its commit SHA is the seed of
  the held-out repository draw (G12), so the draw cannot be known before the candidate exists.
  Owner decision H3 (2026-11-10): the held-out repositories come from a seeded draw that is never
  redrawn, one repository per family (Go, JS/TS, Python, Ruby) from that family's sealed, hashed
  pool; PRR-V1-004 and PRR-V1-011 own the pools and the draw rule. No fixed held-out list applies;
  the names fixed earlier (fastapi, solidus, payload, helm, go-task) may be pool candidates. The
  tag workflow runs the full suite and builds, then stops. M8 is "RC approval and publish": the
  owner signs and approves the protected publish job. The soak clock starts at publish, not at tag.
- Rebuild only for blockers (owner decision R2), except the one feature candidate `v1.0.0-rc.5`
  (owner, 2026-12-22; RCF-V1-002) and the one narrowing candidate that follows it (owner,
  2026-12-23; RCF-V1-002). A rebuilt candidate cites the blocker ticket that caused it. Decided
  2026-11-09 under R42, D16: the held-out draw is never redrawn on a blocker rebuild; its seed is
  the first pushed candidate tag. REL-V1-014 sorts all other evidence into three classes: always
  redone, redone only when the diff touches the class's declared input paths, and never redone. The
  path sets are frozen before M5a, and the reuse check is a plain path-set comparison, not Corvint's
  own selection.
- Demotion basis (review finding 2; plan checklist O20). Before the freeze the owner records
  demotions from the fault-injection (FIH) and measurement (NMS) verdicts recorded on one named
  freeze-candidate SHA. The RC run repeats them on the RC SHA; any verdict that regresses from the
  freeze-candidate verdict is a blocking miss. "Selective" means zero-miss and not demoted (settled
  without the owner). Owner decision H2 (2026-11-10): a regression found on the RC blocks, for
  each of the seven blocking runners, and is never turned into a demotion of that runner.
- Release object (owner decision R3; review finding 4). Each open `v1-0` ticket gets one of: a
  `requirementRefs` entry naming the `PROD` requirement it serves, or a move to `post-1-0` with a
  reason recorded in the ticket. The release object's acceptance criteria are replaced by the plan's
  1.0 bar, and its required gates by the PROD-INT-017 gates. Which existing gate IDs survive
  (full-gate, interop-gate, companion-release, focused-docs, release-checklist) is decided in task
  2.2 against PROD-INT-017. Final round, M5: the nightly `release-gates.yml` run contains exactly
  the REL-V1-012 gates; tickets V1-4848, V1-4849 and V1-4850 close against that rule, and a gate
  dropped from the run closes its ticket as superseded.
- Tag workflow permissions (G15a; owner decision R24; ci-agents review F11). The build job has
  only `contents: read`. The isolated job that attests its artifacts on protected tags has
  `contents: read`, `id-token: write` and `attestations: write` (decision 0607). Only the
  publish job has `contents: write`, and it runs in a protected environment bound to protected `v*`
  tags. All actions are pinned by commit SHA. No job checks out pull-request code under
  `pull_request_target`. GitHub release immutability is NOT_VERIFIED and is not claimed.
- Attestation (settled without the owner; plan checklist O26). Decision 0433 item 1 is superseded
  for the build attestation and npm provenance only. Its support window (item 2) and its rule that
  no agent may create or use a signing identity stay. The superseded text is quoted in the
  acceptance record.
- Platforms (settled without the owner; G15a; answer 16). linux/amd64, linux/arm64, darwin/arm64.
  PRS-V1-004 is modified to match.
- Artifacts (review finding 18). `binaries.json` keeps only the surviving products' binaries for the
  three targets, grouped by product. Binaries retired by the removals (analyzers, provider binaries
  under owner decision R14, 2026-11-09) leave the list in the removal batch that deletes them. Tasks
  ships the same three targets from its own repository; `corvint-update` covers both components.
- Removals (settled without the owner; plan checklist O24). M3 removal batches finish by 2026-12-01;
  a batch not merged by then moves to 1.0.x. Decided 2026-11-09 under R42, E5: B8b may land up
  to 2026-12-10 and B11 follows the G18 deadline of 2026-12-15 (REL-V1-009, RMV-V1-001).
- Soak and trial counts (review finding 14; plan checklist O21, O22). A real PR is one merged during
  the soak window in a Corvint or Beamfall repository, counted from the GitHub API. Held-out upstream
  PRs replayed on the RC are a separate count. The Tasks trial needs at least 50 ticket writes and
  5 completions per trial repository, read from the store event log.
- Benchmark host (review finding 17; plan checklist O23). Linux runs on WSL2 on the Windows
  benchmark box; macOS runs on the owner's Mac. Decided 2026-11-09 under R42, D8: both are
  reserved only during declared measurement sessions; each result records host, kernel, load and
  concurrent processes; a result from a session in which a lane ran is NOT_VERIFIED and rerun.
- Release gates (G8; PROD-INT-017; plan checklist O29). The affected plan, exhaustive `go test` and
  `go vet` in both modules, and one scripted qualification per product: the PROD-INT-004 "install
  alone" scenario plus the product's primary verb on an untouched and pinned repository. Decided
  2026-11-09 under R42, D9: one qualification for each of the three products; Tasks runs a new
  store through create, claim, submit, gate, complete and receipt audit. M7: each qualification
  installs from the candidate archive after checking `SHA256SUMS`.
- `greptile-gate` was retired on 2026-11-12 (decision 0598, superseding D14). It is neither a
  merge check nor a release gate; Codex CLI reviews replace it.
- macOS (decided 2026-11-09 under R42, D7; REL-V1-015). Exhaustive macOS test and vet are a
  release gate on the freeze-candidate and release-candidate commits. The per-merge macOS check
  is advisory until its flake tickets close and 20 consecutive main runs pass; if that has not
  happened by 2026-12-15 it stays advisory for 1.0.
- Release workflow requirements (decided 2026-11-09 under R42, D6). GHA-V1-040 to GHA-V1-043
  stay in change `github-action` with their IDs; this change cites them.
- Owner identity (decided 2026-11-09 under R42, D12 and D13). The RC and stable signatures are
  tags signed by the owner with a touch-required key listed in a committed allowed-signers file
  (ACR-V1-011). The publish job verifies against the allowed-signers file as at the previously
  accepted tag. The environment approval is a second step under the owner's account, identity
  `NOT_VERIFIED`. Generating the key, signing the tags and giving the approvals are the owner's
  acts.

## Failure modes

- A tag is pushed without owner approval: artifacts and the attestation are built and retained as
  workflow artifacts; nothing is published.
- The full suite fails in the tag workflow: the build stops before the attestation step; the
  candidate is not eligible for approval.
- A ticket in `v1-0` has neither a requirement reference nor a move record after M0: the M0 audit
  (task 2.1) lists it and M0 is not complete.
- A verdict regresses between the freeze-candidate SHA and the RC SHA: blocking miss for each of
  the seven blocking runners; the RC is not approved until the regression is fixed. It is never
  recorded as a demotion of that runner (owner decision H2 (2026-11-10)), and a demotion cannot be
  added after the freeze. A fix made after RC publish is a code change under REL-V1-003.
- A late batch (B8b, B11) changes a shipped binary after RC publish: the soak and the RC-publish
  clock restart (REL-V1-003). A late batch that changes no shipped binary restarts nothing.
- A held-out repository yields a blocker: it is rerun and labelled `refit`; the draw is not
  repeated (REL-V1-014).
- A removal batch is not merged on 2026-12-01: it moves to 1.0.x; the binaries it would have
  removed stay in the 1.0 artifact list.
- The benchmark host runs a lane during a declared measurement session: the timing results from
  that session are marked NOT_VERIFIED and rerun (D8).
- A rebuild changes a path that no evidence class declares: every class is redone (REL-V1-014).
- The acceptance tag does not verify against the earlier allowed-signers file: the publish job
  refuses (REL-V1-013).
- The attestation step cannot obtain an OIDC token: the build fails closed; no unattested artifact
  is offered for approval.
- The GitHub count of soak PRs is unavailable: the count is NOT_OBSERVED and stable is not promoted.

## Acceptance evidence

- The M0 audit output: every formerly open `v1-0` ticket with its requirement reference or move
  record; `corvint-tasks release show` of the rewritten release object.
- The M5a candidate tag, its workflow run, its `SHA256SUMS`, manifest and attestation for three
  targets.
- The freeze-candidate verdict record and the RC verdict record, side by side.
- A test run of the tag workflow on a non-`v*` test tag in a fork or a dry-run mode showing the
  publish job waiting for approval and holding the only write permission.
- `binaries.json` with three targets and product groups; `make release-binaries-check` output.
- The soak and trial count records at stable promotion.

## Rollback

- M0: each ticket move is a store mutation with its prior milestone recorded; moves are reversed
  ticket by ticket. The release object keeps its revision history (`release update` creates a new
  revision); the prior revision's criteria and gates are restored by another `release update`.
- Tag workflow: delete the workflow file in a `.github`-only PR; tags are never deleted (G10 rollback
  order: kill switch, 1.0.1 forward fix, withdraw).
- `binaries.json`: revert the commit; the removed targets return.
- PRS-V1-004: revert the spec edit in the same revert as the workflow.

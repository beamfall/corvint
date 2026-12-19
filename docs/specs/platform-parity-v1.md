# Platform Parity V1

Owner: Russell Lewis
Date: 2026-12-18
Intent status: proposed
Delivery status: experimental
Health: KEEP

## Agent digest
- Claim: Compare declared features across project targets, keeping test scope, candidate discoveries and stale ticket links distinct from verified behavior.
- Status: proposed / experimental
- Exists: `corvint-docs flows parity` and `internal/parity`.
- Blocked on: independent project validation before any automatic filing.
- Read next: Requirements, Acceptance and Rollback.

## Job and scope

V1-5775 asks for a cross-repository parity report with Beamfall as the first consumer.
A project adapter exports its accepted IDs and decisions at pinned revisions. This comparison
does not change the single-project flow map in PROD-DOCS-013. Inferred declarations are leads
for review only. Never interpret a missing test as a missing implementation.

## Requirements

- `PPR-V1-001`: (proposed) Emit one cell per declared feature and target, with source citations, exclusions, releases, and separate shared, scoped and behavioral evidence.
- `PPR-V1-002`: (proposed) Report candidate discoveries separately. Refuse conflicting decisions, unknown references and unbounded input. Unavailable targets and unresolved intent block verification.
- `PPR-V1-003`: (proposed) Compare two captures of the same project and join a complete Tasks ticket list. Report inactive and missing references and withhold automatic actions until validation.
- `PPR-V1-004`: (proposed) The report is read-only. Only an independently reviewed, unchanged comparison can supply confirmed gaps to a separate opt-in Tasks client.

## Trust boundary and non-goals

Adapters attest source attribution and commit identity. The report checks consistency, not the
truth or completeness of adapter declarations. It neither runs tests nor grants approval.
Never execute input paths, commands or ticket prose. Do not edit project intent or close tickets.

## Acceptance

Exercise mixed, missing and conflicting evidence, target attribution, bounded input, stale
ticket references, snapshot differences and fail-closed verification. Check the first integration
against its independent coverage ledger and repository inventory. Log unresolved scope.

## Rollback

Stop calling the experimental command and remove the optional adapter. The read path writes
no project state. Keep existing ticket history.

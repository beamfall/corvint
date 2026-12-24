# Decision 0606: a proof repository may carry a Corvint setup

- Date: 2026-12-23
- Status: accepted (owner, 2026-12-23, "Approve all as advised"). Ticket: V1-5827.
- Adds `PRR-V1-012` and amends `PRR-V1-005`, `PRR-V1-008` and `PROD-TEST-015`. Their text in
  `docs/specs/proof-repositories-v1.md` and `docs/specs/PRODUCT-PLAN-1.0.md` wins over this record.

## Decision

- The seven named and four held-out repositories may be measured with the files that a project
  adopting Corvint would commit, and with their own locked dependencies installed.
- One written procedure, hashed before the first setup, says how each setup is written. A held-out
  setup is written without sight of any Corvint result on that repository.
- A refusal is a case with a confirmed kill and no narrowed plan. The whole-suite plan is a refusal
  and not over-selection.
- The replay of merged changes reports selection size only. Over-selection comes from the
  fault-injection sets.

## Reasons

- Without a setup, test selection refused to narrow 62 to 100 percent of the last 40 merged changes
  in each of the seven repositories. The limit is 25 percent. A project that adopts Corvint commits
  such declarations, so a bare clone does not show what that project gets.
- A setup could be tuned to its result. The hashed procedure, the setup record and the rule that a
  change voids or labels the results keep that visible.

## Consequences

- The setup trial on lazygit of 2026-12-23 ran before the procedure existed. Its numbers are not
  proof and are not used.
- The report must publish each setup and say that the results hold for a repository with it.
- Every other part of `docs/specs/proof-repositories-v1.md` that was not accepted before this decision stays
  proposed.

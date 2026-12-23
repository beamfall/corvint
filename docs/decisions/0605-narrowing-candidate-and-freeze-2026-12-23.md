# Decision 0605: one narrowing candidate after rc.5, and the freeze follows its results

- Date: 2026-12-23
- Status: accepted (owner, 2026-12-23, "approved"). Ticket: V1-5833.
- Amends `RCF-V1-002`, `REL-V1-002`, `REL-V1-003`, `NMS-V1-007`, `PRR-V1-009`, `PROD-INT-012` (notes)
  and `PROD-INT-013`. Their text in `docs/specs/release-candidate-4-v1.md`,
  `docs/specs/release-process-v1.md`, `docs/specs/narrowing-measurement-v1.md`,
  `docs/specs/proof-repositories-v1.md` and `docs/specs/PRODUCT-PLAN-1.0.md` wins over this record.
- Replaces the freeze date that decision 0604 explains. The rest of 0604 stands: rc.5 may add
  features.

## Question and choices

The owner was sent the old and new text of four parts: a separate candidate for proving test
narrowing, the freeze, the held-out runs and the matching plan text. Two choices were open:

- Choice 1, the freeze: A, the day the owner records the demotion decisions from the verdicts on the
  freeze candidate; or another day. The owner took the recommended A.
- Choice 2, rc.5 evidence: A, the measured classes that `REL-V1-014` allows to be redone are listed as
  `NOT_RUN` on rc.5; or some of them run on rc.5 as well. The owner took the recommended A.

## Decision

- rc.5 ships its features and says that test narrowing is a preview, not proven on the proof
  repositories.
- One narrowing candidate follows: `v1.0.0-rc.6`, or the next unused number if a blocker rebuild
  took rc.6. It carries only blocker fixes and the test-selection members of release
  `v1-0-0-rc-6`. Fault injection, the narrowing measurement and the held-out runs are done on it.
- The freeze is the day the owner records all seven demotion decisions from those results.

## Reasons

- On 2026-12-23 test selection refused to narrow 62 to 100 percent of the last 40 merged changes in
  each of the seven proof repositories. The limit is 25 percent. Holding rc.5 for that work would
  hold every other rc.5 feature.
- With the freeze on the day rc.5 is tagged, demotions had to be recorded before the results they
  depend on could exist. The new freeze puts the results first.
- A held-out repository can be used once. Measuring it on rc.5 would spend it on a build that is
  known not to narrow enough.

## What does not change

- The held-out draw is still seeded by the commit of `v1.0.0-rc.4` and is never redrawn.
- The demotion rule (`REL-V1-004`), the limits, the separate 2026-12-15 deadlines and the 21 days
  between the final candidate and stable.
- This decision approves no tag, publication or draw.

## Cost

One more candidate is built and qualified. The final candidate, and so stable, follows the freeze by
the same waiting times as before, so a late narrowing result moves both.

## Rollback

A later owner decision restores the earlier wording of the amended requirements. That is only
possible before the narrowing candidate is tagged; a used number is not reused (`RCF-V1-002`).

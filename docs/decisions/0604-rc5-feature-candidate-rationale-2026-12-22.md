# Decision 0604: rationale for the rc.5 feature candidate and the freeze date

- Date: 2026-12-22
- Status: accepted. This record adds no acceptance: it holds the owner answers of 2026-12-22 that
  the `rc4-candidate` row of `docs/specs/openspec/acceptance-log.tsv` already records. Ticket: V1-5833.
- Explains the 2026-12-22 amendments of `RCF-V1-002`, `REL-V1-003` and `PROD-INT-013`, which are
  already in force and which this record does not change. Their text is in
  `docs/specs/release-candidate-4-v1.md`, `docs/specs/release-process-v1.md` and
  `docs/specs/PRODUCT-PLAN-1.0.md`, and wins over the quotations below.

## Why this is a separate record

The text below was written into the `rc4-candidate` change while that change was still active. The
change was then archived without it, and an archived change is never edited (`OSC-V1-006`). It is
quoted here unchanged. The amended requirement text that was also written there is not repeated: it is
the text of `RCF-V1-002` in `docs/specs/release-candidate-4-v1.md`.

## Rationale, from the change's `design.md`

> - One feature candidate after rc.4 (owner decision, 2026-12-22, amends RCF-V1-002). The question
>   was "Do you approve changing the rc.4 release rule so that 1.0.0-rc.5 can add features, with only
>   blocker fixes or the final candidate allowed after it?" and the answer was "all approved". rc.5
>   carries the tickets of release `v1-0-0-rc-5` (V1-5833) and any fix for an rc.4 blocker.
>   Stable still waits 21 days after the final candidate is published. The owner was not asked
>   about reuse of rc.4 evidence: REL-V1-014 allows it only for a blocker rebuild, so rc.5 redoes
>   everything except the held-out draw until the owner decides otherwise.
>   The decision does not approve a tag or a publication. Alternative considered: ship the features
>   after 1.0. The owner chose them for rc.5.
> - Freeze (owner, 2026-12-22). The question was "move the 1.0 feature freeze from 2026-12-15 to the
>   day 1.0.0-rc.5 is tagged?" and the answer was "all three approved". With the old date every rc.5
>   feature would have shipped in 1.0 as preview. The demotion rule and the separate 2026-12-15
>   deadlines (macOS per-merge check, action cut-over) were not part of the question and stay.

The same edit reworded the end of the first decision in that file, on numbering after rc.4:

> - rc.4 is the M5a candidate. The plan already fixes a qualification candidate about 2026-12-08,
>   rebuilt only for blockers (R2, REL-V1-002), and an RC published at M8 after the freeze. Naming
>   the M5a tag `v1.0.0-rc.4` gives the qualification run published bytes. V1-0019 and the held-out
>   repositories then judge the same bytes a user can install, as rc.1 to rc.3 did. A blocker
>   rebuild takes the next number and cites its blocker ticket. The M8 RC takes the next free number
>   after the freeze. Alternative considered: cut rc.4 now as an interim like rc.3. It
>   was rejected because it would spend a candidate before M4 lands (H7) and before the release gates
>   can pass on the single-root repository (V1-3177).

## Scope line, from the change's `proposal.md`

> - `v1.0.0-rc.4` is the M5a qualification candidate tag. Its commit seeds the held-out draw
>   (REL-V1-002). `v1.0.0-rc.5` may add features (RCF-V1-002, owner 2026-12-22).
>   A blocker rebuild takes the next `rc` number. The M8 release candidate takes the
>   number after the last qualification rebuild.

## Rollback

Removing this record changes no rule. A later owner decision that changes the rule or the freeze date
amends the three requirements and supersedes this record.

# From fault-harness results to a held-out verdict

Date: 2026-12-23. Ticket: V1-5827.

`fault-harness run` wrote `fault-harness-results/1` and `proof-repositories verdict` read
`proof-repositories-held-out-run/1`. Nothing turned one into the other, so no held-out verdict could
have been produced. `fault-harness held-out-run` does it now, and `held-out-run.sh` runs the steps in
order.

## Decisions

- **The record restates results; it does not judge them.** The bounds stay in one place,
  `proof-repositories verdict`.
- **An excluded case is an error.** PRR-V1-008 has no budget for unavailable pins, so such a case
  blocks. FIH-V1-012 does not settle whether the exclusion budget applies to a held-out set.
- **The excluded share uses the smallest baseline suite and the union of excluded tests.** Each PR
  head has its own baseline and the record has one number. This can only overstate the share.
- **Over-selection is counted in units.** The harness records planned and dependent units, not
  selected tests. The number is reported and does not block.
- **The narrowing tool reads the real draw record.** `narrowing-measure list --held-out-draw`
  expected a `repositories` array that `proof-repositories draw` never writes. It now reads the
  `proof-repositories-draw/1` record and refuses a fixture.

## Open

- The record does not mark non-code cases, so they count towards the 100. The harness verdict counts
  code and non-code cases apart, and the script keeps it beside each run.
- The run names are the operator's. The same results given twice under two names would read as two
  identical runs. The script measures twice.
- The 2 percent quarantine cap of FIH-V1-004 disqualifies in the harness verdict only.
- **Python plans may put every case above the refusal ceiling.** `affected` built at `785122f9f`
  returned scope `UNKNOWN` for all ten sampled merged PRs of more-itertools, each with
  `python:conditional-import` and `python:dynamic-import`. The harness counts such a plan as refused,
  so N would be 0 and PRR-V1-008 would block. Whether a drawn Python repository behaves the same is
  not known before the draw.

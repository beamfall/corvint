# From fault-harness results to a held-out verdict

Date: 2026-12-23. Ticket: V1-5827.

`fault-harness run` wrote `fault-harness-results/1` and `proof-repositories verdict` read
`proof-repositories-held-out-run/1`. Nothing turned one into the other, so no held-out verdict could
have been produced. `fault-harness held-out-run` does it now, and `held-out-run.sh` runs the steps in
order. The harness also gained the pin check (FIH-V1-009), the first two cost measures (FIH-V1-010),
the revert observer and the non-code fault generator (FIH-V1-002).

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
- **Every pin problem is one refusal, `pin-mismatch`.** A pin the manifest leaves open and a pin
  nobody observed cannot be shown to match, so they are refused like a wrong one.
- **The default version check asks the command that runs the suite.** A fixed `python` or `go` on
  PATH could name a toolchain that runs nothing. Other pins need `--observe`.
- **A held-out run needs a manifest.** Other runs may go without and say `NOT_CHECKED`.
- **Cost measures are a count, off by default.** The spec fixes their order, so `--cost-measures 2`
  cannot skip the first. The results record the count.
- **One non-code fault per PR.** The edit keeps the file's syntax where it can, so that a kill is
  more likely to come from the value than from a parse error.
- **PR facts come in as a file.** The harness stays without a network step.
- **A crash counts as a revert that does not build.** The adapters report both the same way.

## Open

- **One baseline per pin can invent kills.** A test that passes at the pin but fails without any
  fault at an older PR head counts as killing that PR's faults, which can make a false miss or a
  false kill. A test that exists only at the head cannot count at all. Measure 1 is what the spec
  asks for when the budget is exceeded; its results need a check of this before they are evidence.
- **No held-out run passes the pin check yet.** Image digests are `NOT_OBSERVED` and some toolchain
  versions are ranges in the named manifests. A drawn repository needs a manifest with every pin.
- An older PR head often has another lockfile than the pin. It is reported and not refused, because
  FIH-V1-009 does not say which one binds.
- A changed lock file may break the build and then kill nothing. Such a case adds nothing to the
  non-code N.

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

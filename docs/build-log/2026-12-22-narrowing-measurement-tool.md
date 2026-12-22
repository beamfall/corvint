# The narrowing measurement tool and its proposed bar (V1-5838)

Date: 2026-12-22

`tools/narrowing-measure` measures one runner at one Corvint commit against a frozen bar. No runner
has been measured: the bar is a proposal, and the repositories, the release candidate and the
replays do not exist yet (V1-5828).

## Decisions

- **Fail closed at the runner, not at the PR.** One listed PR with a missing, partial, stale or
  self-reported run makes the runner NOT_RUN. Measuring the rest would let a failed run improve the
  rate by disappearing.
- **The bar is frozen by history.** A matching hash file proves nothing when both files are edited
  together. The bar, its hash and its lists must be committed, and a bar already frozen in an
  earlier commit with other bytes is refused.
- **A bar may be stricter than NMS-V1, never looser.** The committed `bar.json` holds the
  requirement's numbers, null PR lists and status `proposed`. Every command refuses it.
- **The verdict is recomputed.** The tool runs `fault-harness verdict` on its six inputs and accepts
  no verdict file, because a verdict file is self-reported.
- **A proof must name the measured Corvint commit.** `fault-harness-run/1` records no Corvint
  commit, and its shape is frozen. So a zero-miss proof is NOT_RUN `fault-proof-build-unbound`
  today, and no runner can pass. Adding `corvintCommit` to that record is work for V1-5828.
- **Cost uses the full run's times on both sides**, so a noisy narrowed run cannot change it. A Go
  package narrowed to some tests is charged whole; the overstatement is counted.
- **A full run is one under the kill switch, or one whose manifest scope is FULL.** Two candidate
  runs for one PR are refused; the tool does not pick one.
- **Exclusions are few and named**: the full run did not build, or the plan selected nothing for the
  runner. Both shrink the sample, and under 100 measured PRs is INVALID.
- **The draw record format is an assumption.** PRR-V1-004 defines none in this tree, so
  `--held-out-draw` reads a committed JSON file with a `repositories` array of four.

## Not built here

Demotion and the release decision (NMS-V1-007), the agreement figure (NMS-V1-011), the replay
report (NMS-V1-010) and the frozen bar stay with V1-5828.

Rollback: revert the commit. Nothing reads the tool or its files.

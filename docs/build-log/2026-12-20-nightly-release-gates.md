# Nightly release gates on main (#192, #225, V1-3177)

The nightly `release-gates.yml` run on main failed for three separate reasons.

**N-1 selection.** Published `v1.0.0-rc.3` (tag object a7cc5e4b, commit
4c665c49) is not an ancestor of main after the V1-5621 history rewrite.
Scheduled runs carry no `previous_release_tag`, so `script/core-n1-source.sh`
refused the stranded release with exit 2, failing both `core-n1-replay` and
`linux-core`'s N-1 steps. `script/core-n1-preserved-releases.tsv` now pins
such releases as `TAG<TAB>DIRECT_TAG_OID`. With no explicit inputs and no
reachable tag, the script selects the last pinned release that is published
and unreachable. It goes through `select-previous-release.sh`'s explicit mode,
so a retargeted tag still refuses (CCF-V1-007). At 45ee9a7 it printed
`v1.0.0-rc.3` with exit 0. `core-n1-source_test.sh` covers a pinned
selection, a draft, an unpinned sibling, the last-line order, a commit OID in
place of a tag OID and malformed lines. It passes under `sh` and `dash`.

**Refusal frame under load.** The local `make core-n1-replay
CORE_N1_TAG=v1.0.0-rc.3` then failed only
`TestCoreRefusalsKeepTheFrozenEnvelope/impact_of_an_untracked_path`. On a
host with load about 560, the in-memory build took 5,005 ms. The
IDX-SNAP-V0-102 notice was written ahead of the refusal's JSON line, which
breaks CCF-V1-004's one stderr line. `impact` now writes the notice only after
the call succeeds. `TestSnapshotMissNoticeNeverPrecedesARefusal` forces the
notice with a zero threshold and checks both halves. The full replay against
rc.3 passed afterward. The install lifecycle passed with `status=PASS`, run
from the published rc.3 darwin archive and upgrading to this build.

**Plan budget on slower runners.** `TestLazyPlanBudget` measured process CPU
p95 at 118 ms and 121 ms against 100 ms on hosted nightly runners. Process CPU
time scales with host speed, which the V1-5003 load heuristic does not cover.
Both GLS-V0-003 and MCJ-V0-025 tests now time a calibration probe before and
after the plan runs. They judge an over-budget p95 in probe units, the V1-1343
pattern. On the Apple M2 Max reference class at load about 470, the probe p95
was 20 to 30 ms (reference 25 ms). Open plus plan was 78 to 82 ms (3.2
probes), so 100 ms is 4 probes. A doubled plan on a runner 1.3 times slower
still fails. The faster probe is used and capped at the contention factor of
2, so no host excuses more than twice the budget. Neither an explicit
`LINECOV_PLAN_P95_BUDGET` nor a `-race` build is calibrated, since the race
budget is already scaled and the race detector slows the probe as well.

**Notice in success-path tests.** At load about 510, the same build cost
put the advisory notice on the stderr of successful `impact` calls in seven
`cmd/corvint` tests that compare stderr, such as
`TestImpactRequireCleanCLI` and `TestImpactProviderV1CrossRepository`.
Their fixture repositories built in 1.0 to 2.5 s. A package `TestMain`
now raises the notice floor out of reach, and the one test of the notice sets
its own floor. A snapshot hit never writes the notice, even at a zero floor.

**Weekly flake (#225).** The only flake was
`gorunner.TestRunCollectsRealUnitCoverage`, in run 48579242619 on PR #260 at
d7b05d165. That head predates 07cb34034 (V1-5262), which raised the nested
coverage timeout from 30 s to 2 min. It is already fixed on main. The test passed 10 of 10 runs
(`-count=10`) on this branch.

The `full-gate` ubuntu log of run 50486389168 has expired (BlobNotFound), so
that failure's cause is `NOT_OBSERVED`.

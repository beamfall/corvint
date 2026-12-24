# Narrowing Measurement V1

Owner: Russell Lewis
Date: 2026-12-22
Requirement prefix: `NMS-V1`
Intent status: accepted by the owner on 2026-12-22 (change `narrowing-measurement`; V1-5828)
Delivery status: experimental
Health: KEEP
Authoritative inputs: change folder `docs/specs/openspec/changes/narrowing-measurement/`
(`proposal.md`, `design.md`, `tasks.md` and `specs/narrowing-measurement/spec.md`) and
`docs/specs/PRODUCT-PLAN-1.0.md` (PROD-TEST-002, PROD-TEST-008, PROD-TEST-011, PROD-TEST-013,
PROD-INT-007 and PROD-INT-008).

## Agent digest
- Claim: Each runner's narrowing is measured against a bar frozen before the release candidate, misses first, and one kill switch forces full runs.
- Status: accepted by the owner on 2026-12-22 (change `narrowing-measurement`; V1-5828) / experimental
- Exists: the kill switch (NMS-V1-008) and `tools/narrowing-measure` (NMS-V1-001 to 006, 009, 010).
- Blocked on: the proof repositories (V1-5827) and the owner's bar values for every measured verdict.
- Read next: Requirements; Delivery and traceability; Rollback.

## User and boundary

The release owner needs to know, per runner, whether Corvint narrows enough to be worth shipping,
and only after the miss proof says that nothing was left out. This spec is the canonical home of
NMS-V1-001 to NMS-V1-011, copied from the change's spec delta. Decisions, failure modes and open
questions stay in the change's `design.md`.

The measurement is release evidence, not a product verb. It never computes a plan: it reads plans
and run evidence that other commands wrote. It fails closed: missing, partial, stale or
self-reported input is NOT_RUN, never a pass.

Non-goals (from the change): no change to how plans are computed; no bar for Playwright, RSpec or
Minitest in 1.0 (G4); no Cypress (owner decision R6 (2026-11-09)).

## Requirements

Requirement IDs are stable. Each requirement keeps the change's text; a closing `Delivery:` line
says what this tree delivers.

- `NMS-V1-001`: (accepted by the owner, 2026-12-22; V1-5838; delivery experimental) Narrowing rate per runner

The measurement MUST report, for each runner, the number of replayed PRs, the number whose plan is
narrowed, and their ratio. A PR is narrowed for a runner when that runner's tier is `line` or
`file`; tier `flow`, tier `full` and state UNKNOWN do not count as narrowed (owner decision R16
(2026-11-09)). For Go, Vitest, Jest and pytest the runner MUST reach at least 60 percent to pass.
(G4)

**Scenario: A runner below the bar**
- GIVEN 100 replayed pytest PRs, 55 of them narrowed
- WHEN the measurement runs
- THEN the pytest status is FAIL with reason `narrowing-rate-below-bar` and the rate 55 percent

**Scenario: Flow tier is not narrowed**
- GIVEN a replayed PR whose Playwright selection has tier `flow`
- WHEN the measurement runs
- THEN that PR does not count as narrowed for Playwright

Delivery: experimental, V1-5838. `tools/narrowing-measure` counts a PR as narrowed only when every
unit its plan ran for the runner has tier `line` or `file`; an unknown tier counts as full. No
runner has been measured.

- `NMS-V1-002`: (accepted by the owner, 2026-12-22; V1-5838; amended 2026-12-23 by the owner (V1-5828, V1-5829); delivery experimental) Cost ratio from recorded per-test durations

For each narrowed PR the measurement MUST compute the selected tests' summed duration divided by the
full suite's summed duration, using per-test durations recorded from a full baseline run at the same
commit (change `per-test-durations`, owner decision R19 (2026-11-09)) and excluding build and setup
time. The frozen bar MUST name one baseline form for each runner, and the form MUST NOT change after
the bar is frozen. `test-durations`: the full run records a duration for each test.
`command-report`: the full run is the repository's declared full command, and that same run writes
the runner's own machine report, which names each test file it ran and the time of its tests. With
`command-report` the unit is the test file: a file with any selected test is charged whole, both
sums use the times of that one report, and the report's SHA-256 is recorded with the run. The report
MUST cover that runner's suite and nothing else: the suite is the test files Corvint assigns to the
runner at that commit, and the run MUST record that list. The report file MUST NOT exist before the
full run starts. Until a full run has written a report there are no baseline times. A missing
report, one that existed before the run, one that names a file outside the suite, or one that does
not name a selected file makes the cost ratio NOT_MEASURED, which never passes. The median over
replayed PRs MUST be at most 50 percent for Go, Vitest, Jest and pytest to pass. A PR whose plan is
not narrowed counts as 100 percent. The two bars are linked: at exactly 60 percent narrowed, a
median of 50 percent or less needs more than 83 percent of the narrowed PRs at 50 percent or less;
the report MUST state this. (G4, review release-tasks 13)

**Scenario: Durations recorded**
- GIVEN a baseline run with per-test durations and a plan selecting 30 percent of that time
- WHEN the measurement runs
- THEN the PR's cost ratio is 0.30 and it enters the median

**Scenario: Durations missing**
- GIVEN a runner whose receipts carry only per-invocation time
- WHEN the measurement runs
- THEN the cost ratio is `NOT_MEASURED` and the runner cannot PASS

Delivery: experimental, V1-5838. The ratio uses the full run's recorded times for both sides. A Go
package narrowed to some tests is charged whole. One missing time makes the PR and the median
`NOT_MEASURED`. The 2026-12-23 amendment, V1-5828: the bar names one baseline form per runner, and
`command-report` reads a Vitest JSON, Jest JSON or pytest JUnit XML report. The suite list is the
runner's test files in the test inventory that `corvint inventory refresh` writes at the run's
commit. A suite file the report does not name is `NOT_MEASURED` too. Not delivered: a report format
for Playwright, RSpec and Minitest, and a run on a drawn repository.

- `NMS-V1-003`: (accepted by the owner, 2026-12-22; V1-5838; delivery experimental) Publish-only runners

Playwright, RSpec and Minitest MUST be measured and published with the same fields, with status
PUBLISH-ONLY and no threshold. (G4)

**Scenario: Minitest numbers**
- GIVEN a completed Minitest replay
- WHEN the report is written
- THEN its rate and cost ratio appear with status PUBLISH-ONLY

Delivery: experimental, V1-5838. The same report with status PUBLISH-ONLY. A missing proof, a miss or
incomplete evidence still replaces that status.

- `NMS-V1-004`: (accepted by the owner, 2026-12-22; V1-5838; delivery experimental) Zero misses are evaluated first

A runner whose fault-injection verdict (FIH-V1) is missing or not zero-miss MUST have status FAIL,
and its narrowing numbers MUST NOT change that status. (G3, G4)

**Scenario: Good narrowing, one miss**
- GIVEN Jest narrows 80 percent of PRs and the fault-injection set records one unselected kill
- WHEN the report is written
- THEN Jest's status is FAIL with reason `confirmed-miss`

Delivery: experimental, V1-5838. The tool recomputes the verdict with `fault-harness verdict` and
judges it before any number. A zero-miss proof that does not name the measured Corvint commit is
NOT_RUN. `fault-harness run` records that commit when its `--corvint` binary is a clean build.

- `NMS-V1-005`: (accepted by the owner, 2026-12-22; V1-5838; delivery experimental) Replay source, Go feasibility check and freeze before the RC

For each runner, the replay source MUST be the merged PRs of its pinned repository in the 12 months
before the manifest SHA, at least 100 PRs (owner decision R19 (2026-11-09), review release-tasks
13). The 200-PR Go replay of Corvint is a feasibility check of the thresholds only and is not a
runner verdict. The bar file (thresholds, per-runner PR lists, their SHA-256 hashes) MUST be
committed before the RC is measured, and the measurement MUST refuse a bar file whose hash differs
from the frozen one. (G4, G10a)

**Scenario: Edited bar after freeze**
- GIVEN a frozen bar file and a later edit to a threshold
- WHEN the RC measurement runs
- THEN it refuses with `bar-file-changed-after-freeze` and measures nothing

**Scenario: Too few merged PRs**
- GIVEN a pinned repository with 80 merged PRs in the 12 months before the manifest SHA
- WHEN the PR list is built
- THEN the runner's result is `INVALID` with reason `replay-source-too-small`

Delivery: experimental, V1-5838. `list` builds the 12-month list from the pinned repository's
history, `bar-check` and `measure` refuse a bar that is proposed, edited, uncommitted or frozen
twice, under its own name or another name in its directory. `tools/narrowing-measure/bar.json` is a
proposal. Not delivered: a refusal of a second frozen bar in another directory; the frozen bar, the
four repositories and the 200-PR Go feasibility replay, which are the owner's and V1-5828's.

- `NMS-V1-006`: (accepted by the owner, 2026-12-22; V1-5838; delivery experimental) The report states its sample and uncertainty

Each runner report MUST state the commit, repository, PR count, excluded PRs with reasons, the
excluded-test share, and a 95 percent Wilson interval for the narrowing rate (settled release-tasks
S6). Excluded tests (flaky or quarantined in the baseline) MUST be at most 5 percent of the full
suite, or the runner's result is `INVALID` (owner decision R19 (2026-11-09)). The G3 2 percent
quarantine cap also applies to the same baseline, to the quarantined set only, and disqualifies the
runner's miss proof (R42 (panel pick) A10). (G4)

**Scenario: Small sample**
- GIVEN 100 replayed PRs
- WHEN the report is written
- THEN the rate carries an interval of roughly plus or minus 10 points

**Scenario: Too many excluded tests**
- GIVEN a baseline in which 7 percent of tests are excluded
- WHEN the report is written
- THEN the runner's result is `INVALID` with reason `excluded-share-over-cap`

Delivery: experimental, V1-5838. Every field is in `narrowing-measurement/0`. The share is the
largest one over the proof's baselines. A PR that did not build in its full run, or whose plan
selected nothing for the runner, is excluded and counted. The 2 percent cap stays in the fault
harness. Missing, partial, stale or self-reported evidence is NOT_RUN and never a pass.

- `NMS-V1-007`: (accepted by the owner, 2026-12-22; amended 2026-12-23; V1-5828; delivery experimental) Freeze and demote

A runner is selective when its FIH-V1 verdict is zero-miss and it is not DEMOTED (settled
release-tasks S5, review release-tasks 22). Verdicts MUST be judged on the SHA of the freeze
candidate (REL-V1-003; owner, 2026-12-23; it was the M5a qualification candidate); verdicts taken
after the freeze confirm them on the RC SHA. At the freeze (REL-V1-003) every runner without PASS or
PUBLISH-ONLY with a zero-miss verdict MUST be recorded as DEMOTED in the release decision file with
an owner reason, and in 1.0 MUST run its full suite with a printed reason. Demotions MUST be
recorded on the day of the freeze, and none after it. If fewer than four of the seven runners are
selective, the report MUST state `release-slip` instead of a ship verdict. (G10, G10a)

A verdict on the RC SHA that regresses from the freeze-candidate verdict MUST be reported as a
blocking miss, for each of the seven blocking runners. The report MUST NOT record that runner as
DEMOTED because of the regression; REL-V1-004 in change `release-process` holds the RC until it is
fixed. (owner decision H2 (2026-11-10))

**Scenario: Three runners selective**
- GIVEN three runners at PASS or PUBLISH-ONLY with zero misses and four demoted
- WHEN the release report is written
- THEN it states `release-slip` and names the four runners

**Scenario: RC regresses from the freeze candidate**
- GIVEN a runner at PASS on the freeze candidate SHA
- WHEN its post-freeze verdict on the RC SHA records a miss
- THEN the report states a blocking miss for that runner and names both SHAs
- AND the runner is not recorded as DEMOTED

Delivery: experimental, V1-5828. `release` compares the seven reports at each of the two named
commits and writes `SHIP`, `release-slip`, `blocking-miss` or `NOT_RUN`. A missing or NOT_RUN report
is never a demotion and never gives `SHIP`. The owner's reasons come from a `narrowing-demotions/0`
file, and a reason for a runner that regressed at the RC is refused. Equal commits are refused, and
results of the candidate stand for the RC only with a carry-forward record (REL-V1-014), whose path
sets and age the command does not check. Not delivered: the verdicts themselves, the release decision
file and the listing in the release manifest. The command does not check when a demotion was recorded.

- `NMS-V1-008`: (accepted by the owner, 2026-12-22; V1-5838; delivery experimental) Kill switch

Owner decision R13 (2026-11-09). `CORVINT_SELECTION` accepts exactly two forms: `full`, which
forces every runner's plan to FULL, and `full:<runner>[,<runner>]`, which forces each named runner
to FULL on every instance; the reason is `kill-switch`. The same grammar applies in
`corvint affected`, `corvint test`, `corvint watch`, the GitHub action, agent hooks and the MCP
tools. An unknown value or runner name MUST exit 2 with `kill-switch-value-unknown` on the CLI
surfaces and in the action, and MUST select all tests, naming the unknown value, in agent hooks and
MCP. The RC qualification MUST exercise both forms. (G10, G16)

This requirement is the only owner of the `CORVINT_SELECTION` grammar. The watch, runner-contract,
pytest, Ruby and GitHub action proposals cite it and do not define their own forms.

**Scenario: Global switch**
- GIVEN `CORVINT_SELECTION=full` in the environment
- WHEN `corvint affected --base FULL_SHA` runs
- THEN the plan state is FULL and the reason `kill-switch` is printed and recorded in the receipt

**Scenario: Typo on the CLI**
- GIVEN `CORVINT_SELECTION=ful`
- WHEN any selecting CLI command runs
- THEN it exits 2 with `kill-switch-value-unknown`

**Scenario: Typo in an agent hook**
- GIVEN `CORVINT_SELECTION=ful`
- WHEN an agent hook asks for the affected tests
- THEN all tests are selected and the answer names the unknown value

Delivery: experimental, V1-5838. `internal/testrunner/killswitch` is the only parser (`Parse`;
`Read` for a surface that answers instead of exiting 2). `corvint affected` (every planning form),
`affected jobs`, `test`, `watch` and `review` exit 2 on an unknown value; `context --path` and the
MCP `affected` tool withhold the narrowed plan and name the reason. With either form the plan
carries scope UNKNOWN and the unknown `kill-switch`, the state every plan reader already runs in
full. The parts of the plan that belong to one runner widen for each named runner: the Go package
list and command name every package with tests and the Go line selection is dropped, the RSpec and
pytest commands lose their file operands, and the Playwright selection and end-to-end scope become
unknown. The compact verdict says full, for the named runner or for all. Not delivered: the agent
hook command, which change `agent-packages` owns and which will answer with `Read`; the GitHub
Action; the release-candidate exercise.

- `NMS-V1-009`: (accepted by the owner, 2026-12-22; V1-5838; delivery experimental) Every fallback is printed and listed

Every full-suite fallback, whether from demotion, kill switch, refusal or UNKNOWN, MUST be printed
in the run output and listed in the release manifest with its reason. (G1, G2)

**Scenario: Demoted runner in a user run**
- GIVEN Minitest is DEMOTED in the release
- WHEN a user runs `corvint affected` in a Minitest repository
- THEN the output states that Minitest runs in full and why

Delivery: experimental, V1-5838. The measurement prints each fallback reason and lists it with its
PRs. The plan and run outputs already print theirs. Not delivered: the release manifest and
demotion, which need NMS-V1-007.

- `NMS-V1-010`: (accepted by the owner, 2026-12-22; V1-5838; amended 2026-12-23 by the owner (V1-5828, V1-5829); delivery experimental) Replay corpora and their role

Plain replay over 200 Corvint, 100 Beamfall and 50 PRs on each held-out repository MUST report
selection size only; it MUST NOT be presented as miss evidence. Over-selection MUST be reported for
each runner from its FIH-V1 fault set. The unit is the plan unit, the package or test file that a
plan entry names. For one fault, over-selection is the share of the selected units that hold no
confirmed kill. Only a fault with a narrowed plan of at least one unit and at least one confirmed
kill counts; the report MUST state the median over those faults, their number, and the number of
faults left out by reason. A quarantined test is never a confirmed kill (FIH-V1-004), so a unit with
no other failing test counts as over-selected; the report MUST state how many selected units hold a
quarantined test. The figure has no bar. The held-out repositories are the four drawn under
PRR-V1-004, one for each family (Go, JS/TS, Python, Ruby), by a seeded draw that is never redrawn;
no fixed list names them (owner decision H3 (2026-11-10)). For each, the replay uses the 50 most
recent merged PRs before its pinned commit, the list frozen with the manifest (R42 (panel pick)
A12). Non-Go runners MUST be replayed on their pinned repository from `proof-repositories` (PRR-V1)
with a frozen PR list built under NMS-V1-005 (at least 100 PRs, owner decision R19 (2026-11-09)).
(G3, G12)

**Scenario: Held-out replay follows the draw**
- GIVEN a held-out draw that names one repository for each of the four families
- WHEN the held-out replay lists are built
- THEN each list holds the 50 most recent merged PRs before that repository's pinned commit
- AND no list is built for a repository the draw did not name

**Scenario: Replay report wording**
- GIVEN a completed plain replay
- WHEN the report is written
- THEN it reports selection size, gives no over-selection figure, and states that over-selection and
  misses are measured by the fault-injection set

Delivery: experimental, V1-5838. `list --held-out-draw` builds the 50-PR list for a repository the
committed draw names and none for another. It reads the `proof-repositories-draw/1` record of
PRR-V1-004 and refuses one marked `fixture`. `replay` writes the selection size of each PR, the median
share, the list's hash and mode, whether the PR count is reached, and the statement about misses.
The share is `NOT_MEASURED` when a plan and its full run name different units. The replay report has
no over-selection field and names the fault-injection set as the source of over-selection and misses.
Not delivered: the draw, and the over-selection figure from the fault set, which no report gives yet.

- `NMS-V1-011`: (accepted by the owner, 2026-12-22; V1-5828; delivery experimental) Agreement figure

Owner decision R20 (2026-11-09). The release report MUST state the agreement figure: the share of
PRs in the soak window whose narrowed-run pass/fail outcome equals the full-run pass/fail outcome
on the same commit, with the PR count and a 95 percent Wilson interval. A PR without both runs on
the same commit is excluded and counted.

**Scenario: One disagreement**
- GIVEN 120 soak-window PRs with both runs, 119 with equal outcomes
- WHEN the release report is written
- THEN it states 119 of 120 agree, with the interval, and lists the disagreeing PR

Delivery: experimental, V1-5828. `agreement` writes the figure for the PRs of the list it is given,
from the runner's own result in the plan run and in a forced full run, and says how many plans were
narrowed and how many PRs agree because both runs failed. The list must be committed, or its hash
given. It applies the PR counts of NMS-V1-010, since this requirement sets none.
Not delivered: the soak-window list and the release report that states the figure.

## Delivery and traceability

Requirements without a row have no delivered part.

| Requirement | Evidence |
|---|---|
| `NMS-V1-001` | `tools/narrowing-measure`: `TestNMSV1001NarrowingRate`, `TestNMSV1001FlowAndFullTiersAreNotNarrowed` |
| `NMS-V1-002` | `tools/narrowing-measure`: `TestNMSV1002CostRatio`, `TestNMSV1002MissingDurationsNeverPass`, `TestNMSV1002SlicesAreChargedAtTheWholePackage`, `TestNMSV1002MeasureEndToEnd`, `TestNMSV1002CommandReportGivesBothSums`, `TestNMSV1002UnusableReportGivesNoRatio`, `TestNMSV1002FullPlanNeedsNoReport`, `TestNMSV1002OneMissingReportNeverPasses`, `TestNMSV1002RealReportsAreRead`, `TestReplayScriptKeepsTheCommandReport`, `TestReplayScriptKeepsNoReportOfABrokenRun` |
| `NMS-V1-003` | `tools/narrowing-measure`: `TestNMSV1003PublishOnlyRunners` |
| `NMS-V1-004` | `tools/narrowing-measure`: `TestNMSV1004MissesAreJudgedFirst`, `TestNMSV1004ProofIsRecomputedAndBound`, `TestNMSV1004ProofThatCannotBeRecomputedIsRefused` |
| `NMS-V1-005` | `tools/narrowing-measure`: `TestNMSV1005FrozenBarIsAccepted`, `TestNMSV1005ProposedBarIsRefused`, `TestNMSV1005EditedBarIsRefused`, `TestNMSV1005RenamedBarIsRefused`, `TestNMSV1005BarNameIsNotAPattern`, `TestNMSV1005GitOutputIsBounded`, `TestNMSV1005EditedListIsRefused`, `TestNMSV1005UnusableBarsAreRefused`, `TestNMSV1005ReplayListIsTheTwelveMonthWindow`, `TestNMSV1005TooFewMergedPRsIsInvalid`, `TestNMSV1005ShallowHistoryIsRefused`, `TestNMSV1005BaselineFormIsRequired`, `TestReplayScriptRefusesAnUnusableBar` |
| `NMS-V1-006` | `tools/narrowing-measure`: `TestNMSV1006SampleAndUncertainty`, `TestNMSV1006ExcludedPRsAreCountedAndShrinkTheSample`, `TestNMSV1006UnusableEvidenceIsNotRun`, `TestNMSV1006SelfReportedEvidenceIsNotAccepted`, `TestNMSV1006DamagedInputIsNotRun`, `TestNMSV1006RepeatedManifestIsRefused`, `TestNMSV1006RerunRepairsAnIncompleteRun` |
| `NMS-V1-007` | `tools/narrowing-measure`: `TestNMSV1007ReleaseVerdict`, `TestNMSV1007RegressionIsNeverADemotion`, `TestNMSV1007ReleaseRefusesMixedInputs`, `TestNMSV1007MissingReportNeverShips`, `TestNMSV1007ReportsAreBoundToTheNamedCommits`, `TestNMSV1007FaultSetIsTheSameAtBothCommits`, `TestNMSV1007LostFaultProofIsARegression`, `TestNMSV1007PublishOnlyIsForThePublishOnlyRunners`, `TestNMSV1007SlipIsStatedBesideABlockingMiss`, `TestNMSV1007ReleaseCommandNeedsBothCommits`, `TestNMSV1007ReportMustAgreeWithItself`, `TestNMSV1007CostReasonIsOneOfMeasure`, `TestNMSV1007ReportsOfMeasureAreRead`, `TestNMSV1007And010And011Commands` |
| `NMS-V1-008` | `internal/testrunner/killswitch`: `TestNMSV1008HookReadingNeverNarrowsOnAnUnknownValue`; `cmd/corvint`: `TestNMSV1008OneParserForEverySurface`, `TestNMSV1008AffectedRefusesUnknownKillSwitch`, `TestNMSV1008AffectedAppliesTheKillSwitch`, `TestNMSV1008AffectedNamesEveryGoPackage`, `TestNMSV1008SwitchDropsEachRunnersNarrowing`, `TestNMSV1008SwitchDropsThePlaywrightSelection`, `TestNMSV1008SwitchedGoProjectionStates`, `TestNMSV1008AffectedJobsRunUnderTheKillSwitch`, `TestNMSV1008ReviewAndPathBriefFollowTheKillSwitch`, `TestNMSV1008TestEntryPoint`, `TestNMSV1008WatchEntryPoint`; `internal/mcp/toolgroup`: `TestNMSV1008AffectedToolNeverNarrowsOnAnUnknownValue` |
| `NMS-V1-009` | `tools/narrowing-measure`: `TestNMSV1009FallbacksAreListedWithTheirReason` |
| `NMS-V1-010` | `tools/narrowing-measure`: `TestNMSV1010HeldOutListFollowsTheDraw`, `TestNMSV1010ReplayReportsSelectionSizeOnly`, `TestNMSV1010ShareNeedsTheSelectedUnitsInTheSuite`, `TestNMSV1010And011CountsAreChecked`, `TestNMSV1010And011UnusableListsAreRefused`, `TestNMSV1010And011ListIsBound`, `TestNMSV1010And011ShardedEvidenceIsReadTogether`, `TestNMSV1007And010And011Commands` |
| `NMS-V1-011` | `tools/narrowing-measure`: `TestNMSV1011OneDisagreement`, `TestNMSV1011OnlyAForcedFullRunIsTheOtherSide`, `TestNMSV1011ComparesTheNamedRunnersOwnResult`, `TestNMSV1011HiddenFailuresDisagree`, `TestNMSV1011AgreementByFailingIsStated`, `TestNMSV1010And011CountsAreChecked`, `TestNMSV1010And011UnusableListsAreRefused`, `TestNMSV1010And011ListIsBound`, `TestNMSV1007And010And011Commands` |

## Rollback

The kill switch (NMS-V1-008) is the first rollback for a bad selection in the field. To withdraw
this change, revert its commits; the measurement tool and report schema go, and NMS-V1-001 to
NMS-V1-011 stay listed as retired and are never reused.

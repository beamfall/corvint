# Spec delta: narrowing-measurement

The lane copies each statement below into `narrowing-measurement-v1.md`, inside its
`## Requirements` section, as a numbered definition line that begins
`(proposed 2026-11-09; delivery not-started)`.

## ADDED Requirements

### Requirement: NMS-V1-001 Narrowing rate per runner

The measurement MUST report, for each runner, the number of replayed PRs, the number whose plan is
narrowed, and their ratio. A PR is narrowed for a runner when that runner's tier is `line` or
`file`; tier `flow`, tier `full` and state UNKNOWN do not count as narrowed (owner decision R16
(2026-11-09)). For Go, Vitest, Jest and pytest the runner MUST reach at least 60 percent to pass.
(G4)

#### Scenario: A runner below the bar

- **GIVEN** 100 replayed pytest PRs, 55 of them narrowed
- **WHEN** the measurement runs
- **THEN** the pytest status is FAIL with reason `narrowing-rate-below-bar` and the rate 55 percent

#### Scenario: Flow tier is not narrowed

- **GIVEN** a replayed PR whose Playwright selection has tier `flow`
- **WHEN** the measurement runs
- **THEN** that PR does not count as narrowed for Playwright

### Requirement: NMS-V1-002 Cost ratio from recorded per-test durations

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

#### Scenario: Durations recorded

- **GIVEN** a baseline run with per-test durations and a plan selecting 30 percent of that time
- **WHEN** the measurement runs
- **THEN** the PR's cost ratio is 0.30 and it enters the median

#### Scenario: Durations missing

- **GIVEN** a runner whose receipts carry only per-invocation time
- **WHEN** the measurement runs
- **THEN** the cost ratio is `NOT_MEASURED` and the runner cannot PASS

### Requirement: NMS-V1-003 Publish-only runners

Playwright, RSpec and Minitest MUST be measured and published with the same fields, with status
PUBLISH-ONLY and no threshold. (G4)

#### Scenario: Minitest numbers

- **GIVEN** a completed Minitest replay
- **WHEN** the report is written
- **THEN** its rate and cost ratio appear with status PUBLISH-ONLY

### Requirement: NMS-V1-004 Zero misses are evaluated first

A runner whose fault-injection verdict (FIH-V1) is missing or not zero-miss MUST have status FAIL,
and its narrowing numbers MUST NOT change that status. (G3, G4)

#### Scenario: Good narrowing, one miss

- **GIVEN** Jest narrows 80 percent of PRs and the fault-injection set records one unselected kill
- **WHEN** the report is written
- **THEN** Jest's status is FAIL with reason `confirmed-miss`

### Requirement: NMS-V1-005 Replay source, Go feasibility check and freeze before the RC

For each runner, the replay source MUST be the merged PRs of its pinned repository in the 12 months
before the manifest SHA, at least 100 PRs (owner decision R19 (2026-11-09), review release-tasks
13). The 200-PR Go replay of Corvint is a feasibility check of the thresholds only and is not a
runner verdict. The bar file (thresholds, per-runner PR lists, their SHA-256 hashes) MUST be
committed before the RC is measured, and the measurement MUST refuse a bar file whose hash differs
from the frozen one. (G4, G10a)

#### Scenario: Edited bar after freeze

- **GIVEN** a frozen bar file and a later edit to a threshold
- **WHEN** the RC measurement runs
- **THEN** it refuses with `bar-file-changed-after-freeze` and measures nothing

#### Scenario: Too few merged PRs

- **GIVEN** a pinned repository with 80 merged PRs in the 12 months before the manifest SHA
- **WHEN** the PR list is built
- **THEN** the runner's result is `INVALID` with reason `replay-source-too-small`

### Requirement: NMS-V1-006 The report states its sample and uncertainty

Each runner report MUST state the commit, repository, PR count, excluded PRs with reasons, the
excluded-test share, and a 95 percent Wilson interval for the narrowing rate (settled release-tasks
S6). Excluded tests (flaky or quarantined in the baseline) MUST be at most 5 percent of the full
suite, or the runner's result is `INVALID` (owner decision R19 (2026-11-09)). The G3 2 percent
quarantine cap also applies to the same baseline, to the quarantined set only, and disqualifies the
runner's miss proof (R42 (panel pick) A10). (G4)

#### Scenario: Small sample

- **GIVEN** 100 replayed PRs
- **WHEN** the report is written
- **THEN** the rate carries an interval of roughly plus or minus 10 points

#### Scenario: Too many excluded tests

- **GIVEN** a baseline in which 7 percent of tests are excluded
- **WHEN** the report is written
- **THEN** the runner's result is `INVALID` with reason `excluded-share-over-cap`

### Requirement: NMS-V1-007 Freeze and demote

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

#### Scenario: Three runners selective

- **GIVEN** three runners at PASS or PUBLISH-ONLY with zero misses and four demoted
- **WHEN** the release report is written
- **THEN** it states `release-slip` and names the four runners

#### Scenario: RC regresses from the freeze candidate

- **GIVEN** a runner at PASS on the freeze candidate SHA
- **WHEN** its post-freeze verdict on the RC SHA records a miss
- **THEN** the report states a blocking miss for that runner and names both SHAs
- **AND** the runner is not recorded as DEMOTED

### Requirement: NMS-V1-008 Kill switch

Owner decision R13 (2026-11-09). `CORVINT_SELECTION` accepts exactly two forms: `full`, which
forces every runner's plan to FULL, and `full:<runner>[,<runner>]`, which forces each named runner
to FULL on every instance; the reason is `kill-switch`. The same grammar applies in
`corvint affected`, `corvint test`, `corvint watch`, the GitHub action, agent hooks and the MCP
tools. An unknown value or runner name MUST exit 2 with `kill-switch-value-unknown` on the CLI
surfaces and in the action, and MUST select all tests, naming the unknown value, in agent hooks and
MCP. The RC qualification MUST exercise both forms. (G10, G16)

This requirement is the only owner of the `CORVINT_SELECTION` grammar. The watch, runner-contract,
pytest, Ruby and GitHub action proposals cite it and do not define their own forms.

#### Scenario: Global switch

- **GIVEN** `CORVINT_SELECTION=full` in the environment
- **WHEN** `corvint affected --base FULL_SHA` runs
- **THEN** the plan state is FULL and the reason `kill-switch` is printed and recorded in the receipt

#### Scenario: Typo on the CLI

- **GIVEN** `CORVINT_SELECTION=ful`
- **WHEN** any selecting CLI command runs
- **THEN** it exits 2 with `kill-switch-value-unknown`

#### Scenario: Typo in an agent hook

- **GIVEN** `CORVINT_SELECTION=ful`
- **WHEN** an agent hook asks for the affected tests
- **THEN** all tests are selected and the answer names the unknown value

### Requirement: NMS-V1-009 Every fallback is printed and listed

Every full-suite fallback, whether from demotion, kill switch, refusal or UNKNOWN, MUST be printed
in the run output and listed in the release manifest with its reason. (G1, G2)

#### Scenario: Demoted runner in a user run

- **GIVEN** Minitest is DEMOTED in the release
- **WHEN** a user runs `corvint affected` in a Minitest repository
- **THEN** the output states that Minitest runs in full and why

### Requirement: NMS-V1-010 Replay corpora and their role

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

#### Scenario: Held-out replay follows the draw

- **GIVEN** a held-out draw that names one repository for each of the four families
- **WHEN** the held-out replay lists are built
- **THEN** each list holds the 50 most recent merged PRs before that repository's pinned commit
- **AND** no list is built for a repository the draw did not name

#### Scenario: Replay report wording

- **GIVEN** a completed plain replay
- **WHEN** the report is written
- **THEN** it reports selection size, gives no over-selection figure, and states that over-selection
  and misses are measured by the fault-injection set

### Requirement: NMS-V1-011 Agreement figure

Owner decision R20 (2026-11-09). The release report MUST state the agreement figure: the share of
PRs in the soak window whose narrowed-run pass/fail outcome equals the full-run pass/fail outcome
on the same commit, with the PR count and a 95 percent Wilson interval. A PR without both runs on
the same commit is excluded and counted.

#### Scenario: One disagreement

- **GIVEN** 120 soak-window PRs with both runs, 119 with equal outcomes
- **WHEN** the release report is written
- **THEN** it states 119 of 120 agree, with the interval, and lists the disagreeing PR

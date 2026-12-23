# Spec delta: proof-repositories

The lane copies each statement below into `proof-repositories-v1.md`, inside its
`## Requirements` section, as a numbered definition line that begins
`(proposed 2026-11-09; delivery not-started)`.

## ADDED Requirements

### Requirement: PRR-V1-001 The selection rule is measured, then committed and hashed

The rule MUST be committed with its SHA-256 before any run: licence MIT, Apache-2.0 or BSD; at least
500 tests; full suite at most 30 minutes of elapsed CI time; default-branch green rate at least 85
percent; at least 100 merged PRs in 12 months. The green rate MUST be computed as successful runs
divided by completed runs of the repository's named test workflow on default-branch pushes over the
90 days before the seal, read from the GitHub Actions API; the manifest names the workflow. Each
named repository's values MUST be measured before the rule is hashed. The Playwright repository MUST
additionally run browser E2E against a running application. (G12, review release-tasks 15)

Suite time (accepted by the owner 2026-12-22, this whole paragraph: "accepted, go with your
recommendations"). The suite time MUST be
measured in the same way for all seven runners: it is the median elapsed time of the latest 20
successful runs with a single attempt of the workflow that the green rate names, on the default
branch, started by a push or a schedule. The latest runs are the latest ones created on or before
the last day of the green-rate window, UTC. Where fewer than 20 exist, all of them count. Elapsed
time is the time from the earliest job start to the latest job end, counting every job that ran and
no skipped job, never the sum of the jobs. There is one fallback: where the workflow has no such run
on the default branch, its pull-request runs on any branch are read instead, with everything else
unchanged, and the manifest records that it uses the fallback. The rule file MUST state this
definition in full, so that the rule's hash binds it, and a rule file that leaves out a part or
states another definition is refused. The manifest MUST record the count and, for each run, its ID,
its attempt and its elapsed minutes. A wrong count, an attempt other than 1 and a stated suite time
that is not the median of the listed runs are refused.

#### Scenario: Rule edited after a run

- **GIVEN** a committed rule hash and a recorded run
- **WHEN** the rule file changes
- **THEN** every selection check refuses with `rule-hash-mismatch`

#### Scenario: Green rate computed

- **GIVEN** 180 completed runs of the named test workflow on default-branch pushes in the 90 days
  before the seal, 160 of them successful
- **WHEN** the rule check runs
- **THEN** the recorded green rate is 88.9 percent with the API query as its source

#### Scenario: Suite time computed

- **GIVEN** 20 listed runs with a single attempt, nine of them longer than 30 minutes, and a median of
  28.5 minutes
- **WHEN** the rule check runs
- **THEN** the suite time is 28.5 minutes and passes, and a manifest that states the time of one run
  instead is refused

### Requirement: PRR-V1-002 Seven named repositories

One named repository per blocking runner MUST be recorded with its measured rule values and used for
tuning and published numbers: the G12a primaries, or a swap made under PRR-V1-010. A repository
that is in a sealed held-out pool (PRR-V1-011) MUST NOT be used as a named repository or
alternate; fastapi/fastapi, solidusio/solidus, payloadcms/payload and helm/helm, held out under
owner decision R21 (2026-11-09) and A14, are kept out as pool candidates (owner decision H3
(2026-11-10)). (G12, G12a, answer 17)

#### Scenario: Measured values recorded

- **GIVEN** the pinned rubocop/rubocop manifest
- **WHEN** the rule check runs
- **THEN** it records test count, suite time, green rate and merged PRs with their sources

#### Scenario: Held-out repository proposed as a swap

- **GIVEN** payloadcms/payload in the JS/TS held-out pool and proposed as the Playwright swap
- **WHEN** the swap is checked
- **THEN** it refuses with `held-out-repository`

### Requirement: PRR-V1-003 Manifest pins everything

Each manifest MUST pin the repository URL, commit SHA, lockfile hashes, toolchain versions, browser
build where used and container image digest, and the manifest itself MUST be hashed. Source MUST be
fetched at the pinned SHA, never vendored. (G1, G12)

Flows on the pinned Playwright repository (decided 2026-11-09 under R42, A16). Agents write the
flow declarations on the JupyterLab pin. Corvint proposes links and the owner accepts them, per
flow, with `corvint-docs flows accept --flow ID --by NAME`. The target is 10 flows with at least 40
accepted links, accepted in one sitting. The date is 2026-12-29: the
first one, 2026-12-04, was missed, and the owner, asked for a new one on 2026-12-22, answered "as
recommended", which left the choice to the orchestrating agent. The flow file MUST then be frozen and its hash recorded in the JupyterLab
manifest before the Playwright fault set is sealed (FIH-V1-002). The acceptances are the owner's
act. Held-out repositories get no flows (PRR-V1-007). (Amended 2026-12-22 by the owner's answer
quoted in PRR-V1-010; it named freeCodeCamp before.)

Qualification mirrors (decided 2026-11-09 under R42, N4; recorded with low confidence). The seven
named repositories each need a public mirror in the `beamfall` organisation, a pushed copy of the
pinned commit and not a GitHub fork, named by runner so that a swap keeps the name:
`beamfall/corvint-qual-go`, `-vitest`, `-jest`, `-playwright`, `-pytest`, `-rspec` and `-minitest`.
They are needed by 2026-11-27 so that the 30 shadow PRs can start. Creating them is the owner's
act. They were created on 2026-12-22 with the
owner's approval, with Actions and issues off. Each `main` is the pinned commit, then one commit
that adds the README note, then, except in `-vitest`, one commit that removes the Dependabot
configuration, so the pin is an ancestor of `main`. Each named manifest records its mirror URL
only after the mirror is created.

#### Scenario: Lockfile drift

- **GIVEN** a manifest whose lockfile hash differs from the fetched lockfile
- **WHEN** a run starts
- **THEN** it refuses with `pin-mismatch`

#### Scenario: Flow file not frozen

- **GIVEN** the JupyterLab manifest with no flow file hash
- **WHEN** the Playwright fault set is sealed
- **THEN** sealing refuses and names the missing flow file hash

#### Scenario: Mirror not yet created

- **GIVEN** a named manifest whose mirror the owner has not created
- **WHEN** the manifest is read
- **THEN** it holds no mirror URL, and no URL is assumed from the name

### Requirement: PRR-V1-004 Four held-out repositories, drawn from sealed pools

Owner decision H3 (2026-11-10). One held-out repository per family (Go, JS/TS, Python, Ruby) MUST
be drawn from that family's sealed pool (PRR-V1-011), once, after the first candidate tag
(REL-V1-002) is pushed. The seed is the commit SHA of that tag. The draw MUST be deterministic from
the seed and the sealed pool and reproducible by anyone who holds both. The draw record (seed, pool
hashes, indexes, drawn slugs) MUST be committed before any fault is generated for a drawn
repository. The drawn list, with each repository's runner, pinned SHA and check results against
the rule's licence and activity criteria and the untouched rule (PRR-V1-005), and its hash MUST be
committed before qualification starts. A drawn repository MUST get the same treatment (100 faults,
the 50-PR replay). A drawn repository that proves unusable MUST be reported as unusable with the
failed check; it MUST NOT be replaced, and no family MUST be redrawn. (G12; owner decision H3
(2026-11-10))

Accepted 2026-12-23 by the owner (V1-5827): a real draw MUST read the pools in
`benchmarks/proof-repositories/heldout/` and record itself as `draw.json` there. If any commit that a
ref of the clone reaches holds or removes that record, also on a merged side branch, a real draw MUST
be refused. A real draw record or drawn list MUST be refused if the `draw.json` there, on disk or in
any such commit, has another seed or cannot be read. The tag counts as pushed only if the remote has
it under its exact name at the same commit, and the address of the remote is not a local path or a
`file://` URL of the clone itself or of one of its worktrees. A shallow clone MUST be refused for a
real draw and for its proof.

Earlier wording, superseded by H3: owner decision R21 (2026-11-09) named fastapi, solidus and
payload as a fixed list, with a failing one going back to the owner with a replacement from its
pool; A14 (decided 2026-11-09 under R42) added helm/helm with alternate go-task/task.

#### Scenario: Same seed, same four

- **GIVEN** four sealed pool files and a candidate tag commit SHA
- **WHEN** the draw is computed twice, by two independent readers
- **THEN** both name the same repository in each family

#### Scenario: Drawn repository unusable

- **GIVEN** a drawn repository that fails a check after the draw
- **WHEN** the drawn list is frozen
- **THEN** it is reported as unusable with the failed check, no second draw is run, and no other
  pool entry is substituted

#### Scenario: Draw attempted again

- **GIVEN** a committed draw record for a seed
- **WHEN** a second draw is requested for the same family
- **THEN** it refuses with `held-out-already-drawn`

#### Scenario: Record deleted on a merged branch (accepted 2026-12-23 by the owner)

- **GIVEN** a draw record committed and deleted on a side branch that was then merged
- **WHEN** the seed tag is moved and a second draw is requested
- **THEN** it refuses with `held-out-already-drawn`

#### Scenario: Draw from copied pools (accepted 2026-12-23 by the owner)

- **GIVEN** a committed draw record and a copy of the sealed pools in another directory
- **WHEN** the seed tag is moved and a draw from the copy is requested
- **THEN** it refuses with `draw-invalid`

#### Scenario: Second record made by hand (accepted 2026-12-23 by the owner)

- **GIVEN** a committed draw record and a seed tag that was then moved
- **WHEN** a record or a drawn list with the new seed is given to `verify-draw`, `freeze-list` or
  `gate-heldout`
- **THEN** it refuses with `held-out-already-drawn`

#### Scenario: Clone as its own remote (accepted 2026-12-23 by the owner)

- **GIVEN** a seed tag that exists only in the clone
- **WHEN** a draw is requested with the clone's own path or `file://` URL as the remote
- **THEN** it refuses with `candidate-tag-not-pushed`

### Requirement: PRR-V1-005 Untouched means untouched

A held-out repository or pool entry MUST have had no Corvint run, configuration, flow or fix keyed to
it before its pool is sealed. go-chi/chi MUST be excluded because run-001 used it. Every pool entry
MUST then stay untouched from the seal until the draw, and a drawn repository until its first
qualification run; the planned qualification work on a drawn repository (its pin, checks,
Corvint setup under PRR-V1-012, fault set and replay list) is the only exception. A drawn repository
touched in that period MUST be recorded as void and MUST NOT be replaced. (G12; owner decision H3
(2026-11-10); the setup accepted by the owner, 2026-12-23)

#### Scenario: Previously used repository

- **GIVEN** go-chi/chi in a proposed Go pool
- **WHEN** the pool is sealed
- **THEN** sealing refuses and names chi as touched

#### Scenario: Pool entry touched between the seal and the draw

- **GIVEN** a sealed pool and a Corvint run on one of its entries before the draw
- **WHEN** the draw selects that entry
- **THEN** its result is recorded as void, it is not replaced and the family is not redrawn

### Requirement: PRR-V1-006 One hundred frozen faults per held-out repository

Each drawn held-out repository MUST carry 100 injected faults frozen and hashed before execution,
produced by the FIH-V1 method (FIH-V1-012). The sets can only be built after the draw, between the
first candidate tag and the freeze. (G12, G3, owner decision R19 (2026-11-09), owner decision H3
(2026-11-10))

#### Scenario: Fault set frozen

- **GIVEN** a drawn held-out repository
- **WHEN** its 100 faults are generated
- **THEN** their hash is committed before any selected run

### Requirement: PRR-V1-007 No flows on held-out repositories

Held-out runs MUST use no flow declarations and MUST run E2E tests unnarrowed. (G12, G2)

#### Scenario: E2E on held-out

- **GIVEN** a held-out JS/TS repository with Playwright tests
- **WHEN** the plan is computed
- **THEN** every E2E test is selected with reason `held-out-unnarrowed`

### Requirement: PRR-V1-008 Held-out blocking conditions

A held-out result MUST block the release on more than 3 confirmed misses in N = 100 (reported with
the 95 percent Wilson interval), on excluded tests above 5 percent of the suite, on refusals above 25
percent of cases, or on a result that differs between two identical reruns. Over-selection MUST be
reported and MUST NOT block. Each confirmed held-out miss within the bound MUST be published with its
Wilson interval, filed as a P1 ticket and fixed by widening before the release candidate; the
seven named repositories' fault sets allow zero known misses. (G12, owner decision R19
(2026-11-09), settled release-tasks S6, R42 (panel pick) A9)

A refusal is a case with a confirmed kill and no narrowed plan: the plan is UNKNOWN or selects the
whole suite. The share is refusals over refusals plus counted cases. A whole-suite plan is not
over-selection. (accepted by the owner, 2026-12-23)

#### Scenario: Refusal ceiling

- **GIVEN** 26 of 100 cases refused on a held-out repository
- **WHEN** the verdict is computed
- **THEN** it blocks with `refusal-above-ceiling`

#### Scenario: Miss bound

- **GIVEN** 4 confirmed misses in 100 counted faults on a held-out repository
- **WHEN** the verdict is computed
- **THEN** it blocks with `miss-bound-exceeded`

### Requirement: PRR-V1-009 Where and when held-out runs happen

Held-out runs MUST run on the benchmark box, on Linux or macOS, only against the pushed tag of the
narrowing candidate (RCF-V1-002) or of a later candidate. No held-out repository may be measured
before that tag is pushed. The run on the freeze candidate's tag gives the results the owner uses
for demotions at the freeze; the run on the RC tag confirms them. (G12, G1; decided 2026-11-09 under
R42, A18)

#### Scenario: Early run attempt

- **GIVEN** the narrowing candidate's tag has not been pushed
- **WHEN** a held-out run is started
- **THEN** it refuses with `held-out-before-rc`

### Requirement: PRR-V1-010 Swaps are made by rule and reported

A named repository that fails the rule MUST be replaced only by a repository that passes the hashed
rule, chosen before the rule is hashed and before any Corvint run on that repository. Each swap MUST
be reported in the manifest with the failed criterion, its evidence and the replacement's measured
values. A swap is also justified when the primary's green rate or suite time is NOT_OBSERVED because
the rule's own source does not exist for that repository; the evidence MUST then give the reason,
the date and a source URL that shows it, on github.com or api.github.com and in the replaced
repository. This is reported as "cannot be measured by the rule", never as a failure or a pass, and
no other criterion may use it. Only two cases MUST go back to the owner: a Minitest alternate that
is a second Rails component, and Playwright if freeCodeCamp fails with no passing candidate. The
Playwright case is decided: freeCodeCamp failed, and the owner was asked "use JupyterLab as the
Playwright proof repository, with the 30-minute limit measured as elapsed CI time?" and answered
"all three approved" on 2026-12-22. That answer approves two things here: JupyterLab as the
Playwright repository, and the 30-minute limit measured as elapsed CI time. They were one of the
three items; the other two, the freeze on the day `v1.0.0-rc.5` is tagged and TypeScript and
JavaScript import relations in the documentation index, do not concern this requirement.
jupyterlab/jupyterlab replaces freeCodeCamp. (G12a, G10; R42 (panel pick) A13)

#### Scenario: Flask fails activity

- **GIVEN** the measured 20 merged PRs for pallets/flask
- **WHEN** it is proposed as the pytest alternate
- **THEN** the rule check fails it, and only a replacement that passes the rule and has no Corvint
  run can be recorded, with the swap reported in the manifest

### Requirement: PRR-V1-011 Held-out candidate pools

Review release-tasks 16; owner decision H3 (2026-11-10). For each family (Go, JS/TS, Python, Ruby)
a pool file MUST list at least 5 candidates, each entry stating its runner and the search showing
it is untouched (the query, its date and the result), and each candidate MUST be checked against the
held-out rule (licence and activity criteria) and the untouched search. The four pool files MUST be
hashed and sealed, with their hashes committed, before the first candidate tag is pushed. A sealed
pool MUST NOT change; the draw (PRR-V1-004) reads it as sealed.

#### Scenario: Short pool

- **GIVEN** a Python pool file with 4 candidates
- **WHEN** the pools are sealed
- **THEN** sealing refuses with `pool-too-small`

#### Scenario: Missing untouched search

- **GIVEN** a pool entry without a recorded untouched search
- **WHEN** the pools are sealed
- **THEN** sealing refuses and names the entry

#### Scenario: Candidate fails a check

- **GIVEN** a candidate measured below 100 merged PRs in 12 months
- **WHEN** the pools are sealed
- **THEN** sealing refuses and names the candidate, which is not in the pool

#### Scenario: Pool changed after sealing

- **GIVEN** a committed pool hash and a draw record
- **WHEN** the pool file differs from its hash
- **THEN** the draw refuses with `pool-hash-mismatch`

### Requirement: PRR-V1-012 A proof repository may carry a Corvint setup

A named or held-out repository MAY be measured with a Corvint setup: the declaration files under
`.corvint/` that a project adopting Corvint would commit, and the repository's own locked
dependencies, installed.

The setup MUST be written by one written procedure, the same for all repositories, committed with
its SHA-256 before the first setup is written. The procedure MUST read only the repository at its
pinned commit and Corvint's documentation at the candidate tag. It MUST NOT name a pool entry, MUST
NOT be tried on one before the first held-out setup is written, and MUST NOT change from then on.

Every declaration MUST be true of the repository, with its evidence recorded. A declaration made
only to remove a refusal MUST NOT be used. When a declaration is false at a measured commit, a miss
in that case stays a miss; a case without a miss counts as a refusal.

Flow declarations follow PRR-V1-003. The setup of a held-out repository MUST NOT contain flow
declarations (PRR-V1-007), and MUST be written without sight of any Corvint result on that
repository.

The setup MUST be committed, and its SHA-256 recorded in a setup record committed beside the
repository's pre-registration (FIH-V1-001), before the fault set is generated or the replay list is
built. A changed setup of a named repository MUST be added to that record as a new version before
anything is rerun; the pre-registration does not change. The same files MUST be laid unchanged over
every measured commit and MUST NOT count as changed paths.

A change to the setup of a named repository after a result voids every result of that repository.
The fault set and replay list stay, and the report MUST list each setup version and why it changed.
A held-out setup MUST NOT be changed after its first result. If it is, the first result stands and
counts, and no later result replaces it.

A held-out repository rerun after a fix prompted by its result MUST be labelled `refit`. The report
MUST publish the setup and state that the results hold for a repository with it.

#### Scenario: Setup changed after the held-out result

- **GIVEN** a held-out repository with a first result
- **WHEN** its setup is changed and it is run again
- **THEN** the first result stands and counts, and the later run does not replace it

#### Scenario: Declaration false at a measured commit

- **GIVEN** a setup declaration that is false at a measured commit, and a case there without a miss
- **WHEN** the case is counted
- **THEN** it counts as a refusal

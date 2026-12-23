<!-- SPDX-License-Identifier: Apache-2.0 -->
# Tasks Integration V1

Owner: Russell Lewis
Date: 2026-12-22
Intent status: accepted by the owner on 2026-12-22
Delivery status: partial
Health: KEEP
Authoritative inputs: change folder `docs/specs/openspec/changes/tasks-integration/`; change
`tasks-conformance` (record profile `taskman-conformance/1`); `docs/specs/PRODUCT-PLAN-1.0.md`
(PROD-TASK-008, 010 to 013; PROD-INT-004; G6, G9, G25, G27); owner decisions R4, R17 and R18
(2026-11-09); the 2026-11-09 decisions under R42 (C9, C22, C23); V1-5832.

## Agent digest
- Claim: Corvint 1.0 and corvint-tasks 1.0 meet through pinned files, a stored receipt and a conformance record that the RC waits for.
- Status: accepted by the owner on 2026-12-22 / partial
- Exists: the pinned files, caller check, citation resolver, I1 gate example and release check (`tools/tasks-contract`, `examples/tasks-gate`).
- Blocked on: the corvint-tasks 1.0.x tag and its conformance record (TIN-V1-001 to 003), a corvint-tasks audit that checks stored `corvint test` receipts (TIN-V1-012), change `review-evidence-check` (TIN-V1-008), the owner's decision on the proposed amendment to TIN-V1-013, and the owner's trial steps (TIN-V1-009, 014).
- Read next: Requirements; Failure modes; Acceptance and rollback.

## User and boundary

Corvint selects and runs tests. corvint-tasks keeps tickets, claims, gates and receipts. A team can
use either product alone. This spec says how they meet in 1.0: two JSON schemas and one fixture, a
published list of supported commands, a test receipt that Tasks stores by content, flow citations
that Corvint can check, and a release check that reads the Tasks conformance record.

Non-goals:

- no shared Go package and no import in either direction;
- no Tasks MCP server and no Tasks tool in `corvint mcp`;
- no Corvint command that resolves a stored receipt;
- no tagging, signing, publishing or trial-store initialization by a tool: those are the owner's
  acts;
- no release check inside an ordinary build, test run or developer build.

## Requirements

- `TIN-V1-001`: The Corvint RC waits for Tasks conformance. The release check MUST refuse to sign
  the Corvint RC unless a corvint-tasks 1.0 conformance record exists for the paired Tasks tag and
  reports every check passed. The refusal MUST name the failed check. (G9; PROD-TASK-010)
- `TIN-V1-002`: Contents of the conformance record. The record MUST contain the nine Tasks
  requirements PROD-TASK-001 to 009, each traced to a passing test on Tasks `main`; the published
  supported-command list (TIN-V1-013) with each listed command passing its test; at least 8
  concurrent agents with no double claim; recovery after kill -9 during a write; and
  `receipt audit` with zero failures. Change `tasks-conformance` sets the record's file format and
  criteria. (G9; owner decision R17, 2026-11-09)
- `TIN-V1-003`: Version pair and tag order. The Corvint release manifest MUST name the compatible
  Tasks version (Corvint 1.0.0 with corvint-tasks 1.0.x), and the Tasks tag MUST exist before the
  Corvint RC is signed. The two products keep separate semver lines. (G9; PROD-TASK-011)
- `TIN-V1-004`: File contract with a shared fixture. The contract MUST be ticket schema v1
  (`taskman-ticket/1`) plus receipt reference v1 (`taskman-receipt-ref/1`), both defined in files,
  with one shared fixture checked byte for byte in both repositories' CI. corvint-tasks owns and
  publishes the schemas and the fixture. Corvint MUST keep a vendored copy whose SHA-256 is pinned
  in this repository, and its CI MUST fail when the vendored bytes do not match the pin or the
  pinned Tasks release. Neither product MUST import the other's code. (G9, answer 13; PROD-TASK-011;
  owner decision R17, 2026-11-09)
- `TIN-V1-005`: Retired and replaced by `TIN-V1-012`. It named a read-only Corvint receipt resolver
  (`receipt-not-found`), which was dropped. The ID is not reused. (fix release-tasks 6)
- `TIN-V1-006`: Corvint stays optional for Tasks. A project MUST be able to use Tasks with no
  Corvint installed. When a gate declares the I1 step and `corvint` is absent, the gate MUST fail
  with `corvint-not-installed`, never pass. (PROD-TASK-008, PROD-INT-004, G9)
- `TIN-V1-007`: Flow and variation citations (I2). A ticket MAY cite flow or variation IDs. A
  resolver MUST check each against `.corvint/flows.json` at the ticket's recorded commit and MUST
  fail closed on an unknown ID, naming the ticket and the ID, or when both flow files exist. (G9,
  G6; PROD-TASK-013)
- `TIN-V1-008`: Review evidence in the completion gate. `corvint review` MUST emit a versioned JSON
  report of the G25 findings, and the Tasks completion gate MUST be able to record it as evidence.
  Change `review-evidence-check` owns the report format. The gate MUST treat the report as advisory
  unless the queue policy opts in to blocking. The gate's blocking test input MUST be
  `corvint affected` plus the stored `corvint test` receipt (TIN-V1-012), never `review`. When
  corvint-docs is absent, the report's docs section is NOT_OBSERVED and is not a failure. (G25;
  PROD-TASK-003; owner decision R4, 2026-11-09)
- `TIN-V1-009`: Takeover trial. Corvint and `beamfall/core` MUST run Tasks on the frozen RC binary
  for 21 days with zero lost tickets, checked by a ticket ID and content hash diff at start and end.
  A store format change MUST restart the clock. Each trial repository MUST record at least 50 ticket
  writes and 5 completions, read from the store event log, or the trial does not count. The planned
  dates are 2026-12-08 to 2026-12-29 (TCF-V1-009). (G9, answer 12; PROD-TASK-009; owner decision
  R18, 2026-11-09; R42, C9 and C22)
- `TIN-V1-010`: Tasks specs leave only after PR #4 merges. Tasks specs in this repository MUST stay
  as retired-in-place files until corvint-tasks PR #4 is merged, and their deletion MUST cite that
  merge. (G27; R42, C22)
- `TIN-V1-011`: No Tasks tools in Corvint MCP. `corvint mcp` MUST list no Tasks tools. There is no
  Tasks MCP server in 1.0; agents reach Tasks through the `corvint-tasks` CLI. (answer 11;
  PROD-TASK-007; owner decision R17, 2026-11-09)
- `TIN-V1-012`: Receipt ID stored and audited by Tasks. A `corvint test` receipt ID MUST be the
  SHA-256 of the receipt file bytes as written, and `corvint test` MUST print the receipt path. The
  I1 gate MUST store the file with `corvint-tasks receipt put`, which returns the ID, and audit MUST
  check it with `corvint-tasks receipt audit --witness-receipts`. A `corvint test` run that writes
  no receipt file MUST fail the gate with a typed reason. Corvint MUST NOT add a receipt resolver
  command, and Tasks MUST NOT need Corvint installed to audit a stored receipt. (G9; PROD-TASK-012;
  fix release-tasks 6)
- `TIN-V1-013`: Corvint uses only the Tasks supported commands. corvint-tasks MUST publish a
  supported-command list with its 1.0 release, and every Corvint-side caller (the I1 gate example
  policy, the agent tasks skill of change `agent-packages`, and Corvint documentation) MUST use only
  commands on that list. A check MUST compare the callers with the vendored list, fail and name an
  unlisted command, and report NOT_RUN when no list is vendored; TIN-V1-001 then refuses the RC.
  (owner decision R17, 2026-11-09; release-tasks 7/8)
- `TIN-V1-014`: The trial store in `beamfall/core` is initialized by pull request. The store MUST be
  initialized by a pull request from a worktree off `origin/main` of that repository, on 2026-12-08,
  with the tagged Tasks RC binary. The seed file MUST be prepared and reviewed by 2026-12-01, and a
  dry run on a copy MUST be done by 2026-12-04. Merging the pull request is the owner's act. A store
  written by a build older than the tagged Tasks RC does not start the trial. (R42, C23;
  PROD-TASK-009)

### Audit gap in TIN-V1-012

At the pinned corvint-tasks commit, `receipt audit --witness-receipts` hashes only the Playwright
reports that tickets cite. It counts a stored `corvint test` receipt and stays `OK` after the stored
bytes change. The requirement stands and is unmet until corvint-tasks checks these files. Until then
the receipt's name, which is its SHA-256, lets any hash tool check it by hand.

### Limit of TIN-V1-001

The release check trusts the conformance record as input. It reads the record's values again and
compares them with the paired tag, the pin and the official origin of the local corvint-tasks clone.
It does not prove who made the record. A person who can run the check can also write a false record,
or point a local clone at the official address and add a false tag. TIN-V1-001 asks that a record
exists for the paired tag and reports every check passed. It asks for no signature. The check also
does not prove that the paired tag is on the Tasks `main` branch, which TIN-V1-002 names.

### Proposed amendment to TIN-V1-013

Status: proposed, not accepted. The sentence above stays in force until the owner decides.

This repository's own lane tools and contributor documents use development commands of corvint-tasks
that are not on the 1.0 list. The caller check scans them, so it needs a rule for them. Proposed
text to add to TIN-V1-013:

> Files that only drive this repository's own development MAY use an unlisted command when the
> check names the file, the command and the number of uses in one list. The check MUST print that
> list on every pass. It MUST fail when a file has more uses than listed or fewer. A use whose
> command cannot be read is listed with a digest of its line, so that no other use can take its
> place: a variable that holds the program's name, a wrapper that passes its arguments on, or a value
> that only names the product. The I1 gate example, the integrations and the agent tasks skill MUST
> NOT be on the list for an unlisted command.
>
> A place that only names the product starts nothing and needs no listed command. In Markdown code
> that is the name alone in a code span, or the name followed by nothing but a version, `@VERSION`,
> `#NUMBER`, a version bound such as `>= 1.0.0`, `--version`, `--help` or `-h`. In every file it is
> the repository name `beamfall/corvint-tasks` with no argument after it, alone in parentheses, or
> behind a word of prose such as "in" or "the". In a JSON string it is the name that begins a
> sentence, before one of five fixed verbs that are no commands, such as "publishes". In Markdown
> code, and in other text files, it is also the name as the last argument of a command that starts
> nothing: `brew install`, `brew upgrade`, `brew uninstall`, `go install`, `git clone`, `cd`,
> `chmod +x`, and `command -v` or `which` outside a command substitution. A clone may also name its
> directory. Such a command begins its line or follows a sign such as `;`, `&&` or `|`, even in a
> quoted string. At the start of a quoted string, and anywhere in a Go string, the check refuses it.
> Where Markdown does not show whether the name stands in code, the check MUST read it as code and
> fail if it finds no listed command there.
>
> Records of past work are not callers: tickets, change folders, evidence, benchmark results, the
> inputs and results in the folders under `benchmarks/untouched-repository-v1/`, release notes,
> release records and the directories `agent-memory`, `build-log`, `decisions`, `experiments`,
> `plans` and `specs` under `docs/`. Any other directory under `docs/` is read. The check also skips
> tests outside `examples/`, `integrations/` and `.claude/skills/`, its own folder
> `tools/tasks-contract/`, `.gitignore` files, comments in scripts and code, and Markdown comments
> that run over several lines.

The list names one skill, `corvint-lane-flow`, which drives this repository's own lanes. It is not
the agent tasks skill, which change `agent-packages` adds later.

The check works this way except for a few text cases. It cannot see what a listed variable or
wrapper runs later, or a program name put together at run time. It does not see these commands:

- one written as plain prose, or split over two code spans;
- one in Markdown or a JSON string with only the product name in backticks;
- one in a heading or comment inside a Markdown code block;
- one behind a word such as "and", "with" or "the" in a quoted string;
- a lookup with `command -v` or `which` in a command substitution, after an unpaired `)` there, such
  as one in quotes or in a `case` branch;
- one straight after an escape that ends in a letter or digit, other than `\n`, `\r` and `\t`, such
  as `\u000a` or a colour code;
- one in a code comment that a tool runs, such as `//go:generate`.

It also passes a few mentions that the proposed text does not allow, among them the bare name behind
such a word in a quoted string, the bare name in backticks in a JSON string, and a bare name that Go
code only compares with a value. None of them starts anything. It is stricter than the text in a few
places: for example, it refuses an install line in a quoted string when a comma follows the string.

If the owner refuses the amendment, those commands go on the corvint-tasks list or the files stop using
them, and `outsideList` in `tools/tasks-contract/callers.go` becomes empty.

## Failure modes

| Condition | Result |
|---|---|
| The vendored bytes differ from the pin, or the fixture names other schema bytes | The contract check fails and names the file (TIN-V1-004) |
| The RC is prepared with no corvint-tasks 1.0.x tag | `tasks-tag-missing` (TIN-V1-003) |
| There is no conformance record | `tasks-record-missing` (TIN-V1-001) |
| The record is not a `taskman-conformance/1` record this check can read | `tasks-record-invalid` (TIN-V1-001) |
| The record says it is a fixture | `tasks-record-fixture` (TIN-V1-001) |
| The record lacks a check, a value or a version, or a check did not run | `tasks-record-partial` (TIN-V1-001, 002) |
| The record is for another version or commit than the paired tag | `tasks-record-stale` (TIN-V1-001) |
| A check, test, recovery run or receipt audit failed | `tasks-check-failed` (TIN-V1-002) |
| The record or the paired tag has other schema bytes than the pin | `tasks-schema-mismatch` (TIN-V1-001, 004) |
| The corvint-tasks clone's origin is not `beamfall/corvint-tasks` on GitHub | `tasks-repository-unofficial` (TIN-V1-001) |
| The clone lacks the pinned commit, or the commit is not part of the paired tag | `tasks-pin-unverified`; `tasks-pin-check` alone reports NOT_RUN when the clone lacks it (TIN-V1-004) |
| The checkout is not the clean commit the release manifest names | `release-checkout-mismatch` (TIN-V1-001) |
| The versions are not a 1.0.x pair, or the release manifest names no pair | `version-pair-mismatch` (TIN-V1-003) |
| The release manifest cannot be read | `release-manifest-invalid` (TIN-V1-003) |
| The local corvint-tasks repository cannot be read | `tasks-repository-unreadable` (TIN-V1-003) |
| The concurrency run used fewer than 8 agents | `concurrency-below-minimum` (TIN-V1-002) |
| A gate runs the I1 step with no `corvint` on PATH | `corvint-not-installed` (TIN-V1-006) |
| `corvint test` writes no receipt file in the I1 step | `corvint-receipt-missing` (TIN-V1-012) |
| Tasks refuses the receipt in the I1 step | `corvint-receipt-not-stored` (TIN-V1-012) |
| A cited flow or variation ID is unknown | The citation check fails and names the ticket and the ID (TIN-V1-007) |
| Both `.corvint/flows.json` and `.corvint/e2e-flows.json` exist | `E2E_FLOWS_INVALID` (TIN-V1-007) |
| A Corvint-side caller uses an unlisted command | `tasks-command-unlisted`, naming the command (TIN-V1-013) |
| A caller starts `corvint-tasks` and no command can be read after it | `tasks-command-unreadable`, naming the file and line (TIN-V1-013) |
| No supported-command list is vendored | The caller check reports NOT_RUN, and the RC is refused with `supported-command-list-missing` (TIN-V1-013) |

## Acceptance and rollback

Acceptance needs the refusal scenarios of the change's spec delta as tests, the shared fixture
passing in both repositories, one recorded I1 gate run whose receipt audits with Corvint
uninstalled, one resolved and one refused citation, and the 21-day trial record.

Rollback: revert the Corvint-side commits. The release check, the citation resolver, the caller
check and the vendored files go, and the IDs are retired. Receipts already stored stay in the Tasks
store, and any hash tool can still check them against their names. Whether `receipt audit` checks
them depends on corvint-tasks (see the audit gap in TIN-V1-012). Reversing
the coupling itself needs a new owner decision.

# V1-5837: `corvint review` checks evidence and no longer gives guidance

Date: 2026-12-22

`corvint review --base FULL_SHA` recomputes the affected plan for the range and reports whether the
recorded evidence covers it (RVE-V1-001 to 009). The change `review-evidence-check` still waits for
the owner, so every requirement text here and every amended line in an older contract is a proposal.
The aim of each choice below is the same: evidence that is missing or unclear never gives `CLEAN`.

## Decisions

- **Receipts are found by name or by default.** Named `--receipt` files replace the defaults, and
  the body names each default of the head tree that this leaves out and that failed, cannot be read
  or is newer. The first two block `CLEAN`; a newer passing one does not. Without any name, every
  `test-run*.json` in `<git-dir>/corvint/` is read, so a sharded run counts whole. More than 256
  defaults make the input `NOT_OBSERVED`. A named file that cannot be read is a refusal; an
  unreadable default is `NOT_OBSERVED`.
- **A receipt counts by tree.** Another tree, a dirty source, an incomplete receipt or an unknown
  adapter is not counted. Its passes never count. A failure recorded on the head tree always does,
  and wins over a pass in another receipt, whichever ran later. A command that failed and names no
  unit makes its receipt `NOT_OBSERVED`. A failed unit that the plan does not hold makes `receipts`
  `NOT_OBSERVED`, because it may hold a selected test under another name.
- **A receipt states what the caller's environment changed.** The runner records, per invocation,
  each go setting that differs from Go's default (`go env -json -changed`, so a `GOENV` file counts
  too) and the name of each set variable of the closed list in STR-V0-010. The review counts a
  pass only when each entry is set by the declared command itself, or is a `GOFLAGS` of flags that
  cannot change which tests run. No list of narrowing flags is kept: an unknown flag is not counted.
  This is strict on purpose: a shell `GOARCH`, `CGO_ENABLED` or outside `GOWORK` is not counted
  either. `-exec` in the command is a narrower run except under the `ci` runner profile.
- **The variable list is closed, and says so.** A name is on it when a runner or its launcher takes
  arguments, plugins or files from it that can change which tests run or hide a failure. The make
  variables are tested with real runs. The npm names come from reading npm 10.9.9, and the Java and
  pytest names from their documentation; no run of those tools was made. npm hands a script only the
  settings somebody changed, so an ordinary `npm run` session sets none of the nine listed names.
  Values are not read, so `MAVEN_OPTS=-Xmx2g` in the shell also stops a pass from counting; unset it
  or set it in the declared command.
- **Rake variables.** `RAKEOPT` holds arguments of rake itself, and `TESTOPT`, `TEST_OPTS` and
  `TEST_OPT` are other names of `TESTOPTS`, by reading rake 13.1.0; no rake run was made. `TEST`, `N`,
  `X`, `A` and `FILTER` also choose files or tests and are left out, because other programs use those
  names and every declared command would stop on them. Failure modes says so.
- **`-count` is read as the go command reads it**, as an integer literal, so `00` and `0x0` are zero.
- **A quote in a declared `GOFLAGS` makes the run narrower.** The go command removes the quotes and
  obeys the flag, so `'-count=0'` ran no test and read `CLEAN`. The flags are not unquoted here: the
  caller's `GOFLAGS` already refuses a quote, and `go.flags` takes such a flag without one.
- **The `go` entry of a `FULL` plan is held to the same flags.** `declared:go` runs `go test ./...`
  with the declaration's flags and `GOFLAGS`, and its pass was counted without reading them, quoted
  or not. Every other declared suite stays what its declaration says it is, as a `make` target is.
- **Accepted text stays as it was.** The change replaces parts of accepted requirements. Until the
  owner accepts it, each accepted sentence keeps its bytes, and the change stands under it as a
  separate `Proposed amendment (V1-5837)`: AFP-V0-151, 162, 510 and 930, ADN-V0-009, PUB-V0-017,
  RGV-V0-001, 002 and 007 to 015, the bounds section of `repository-guidance-v0.md` and one delivery
  paragraph of SLF-V1-007. A note under V1-4321 in `affected-plan-selection-v0.md` says that RGV-V0-015
  is proposed as retired. STR-V0-010 and 011 only gain text, set apart the same way. Traceability
  rows, the test locations and the digest lines cannot keep the old text: they name tests, files and
  functions that this change removed, and `traceability-tests-check` refuses a missing test.
- **npm variables left out.** `prefix`, `local_prefix`, `global_prefix`, `cache`, `user_agent`,
  `node_gyp`, `noproxy`, `userconfig` and `globalconfig` are set in ordinary npm sessions. The last
  two name a user configuration file, which is a stated limit. `version` and `versions` are read
  from the command line only, `global` and `location` do not redirect a script, and `loglevel`,
  `json`, `yes`, `force` and `dry_run` do not change what a script runs. `call` conflicts with a
  named command. Variables of pnpm and yarn were not examined.
- **A `-skip` counts only as the last slice's own.** The planner gives every numbered slice a `-run`
  pattern except the last, which skips the others' tests. A `-skip` on another slice, a second one,
  one from `GOFLAGS`, or a `-run` on the last slice makes the run narrower.
- **The member is optional (STR-V0-010, proposed).** A receipt without it still reads, and none of
  its passes counts. A corvint binary from before this change refuses a receipt that has it as an
  unknown member, as with `completedAt` before.
- **Git-ignored files do not block `CLEAN`.** No receipt records them, so the `receipts` input
  always says that they were not checked and names the first one present.
- **A counted receipt is always needed**, also when the plan selects nothing.
- **`INCOMPLETE` wins over `FINDINGS`.** The findings stay listed.
- **`FULL`, `UNKNOWN` and the kill switch need every unit.** The plan input is `OBSERVED` only when
  the whole set has a counted pass. An active kill switch is held to that rule in every scope.
- **Mandatory checks block `CLEAN`.** A check the plan names outside the runners, such as
  `make gate`, leaves no receipt, so the input `checks` is `NOT_OBSERVED`. A repository whose
  Makefile declares a `gate` target therefore reaches `INCOMPLETE` at best.
- **A pass must be as wide as the selection.** A whole unit needs a run without a narrowing flag,
  all numbered slices of the recomputed partition, or the same `-run` pattern the plan selects.
- **`NO_TESTS` counts only for a Go package without test files.** `EXCLUDED` never counts.
- **Flow evidence comes from the same receipts.** They become one synthetic receipt that the flow
  status reader joins; no second reader of the format decides anything.
- **An unproved reach is not a gap.** When the impact graph is not bounded and a flow outside the
  known reach lacks a run, the input `flows` is `NOT_OBSERVED`.
- **The E2E inventory needs a settled plan**: bounded, or full with every unit passed.
- **No flow declaration at the head** gives `flows` `OBSERVED` with reason `not-declared`. Each
  Playwright test file of the head is then `unassigned-e2e`, so a repository that uses Playwright
  and declares no flows never reaches `CLEAN`. If its test files cannot be listed, `inventory` is
  `NOT_OBSERVED`. A declaration removed inside the range is `NOT_OBSERVED`.
- **Ticket criteria are never claimed as satisfied (proposed).** The open question was how evidence
  names a criterion. The proposal is its position plus `acceptanceRevision`, with no Tasks change. A
  ticket holds its evidence as statements, so a statement counts for a criterion only when it names
  the number, as in `criterion 2`; every other criterion is listed. Whether the statement shows the
  criterion is not read, so with `--ticket` the input `criteria` stays `NOT_OBSERVED`. A linked
  worktree without the ticket reads it from the main checkout. Without `--ticket` the kind was not
  asked for and does not block `CLEAN`.
- **Docs never change the verdict.** `stale-docs` is advisory, and an absent docs file is
  `not-requested`.
- **`UNKNOWN` binary freshness** makes the plan `NOT_OBSERVED`. A stale binary is a refusal.
- **No `review` tool over MCP.** RVE-V1-010 allows it only as a row of the accepted tool table,
  which has none and is a closed list. A test keeps it off both servers. Adding the row belongs to
  that table's contract and its owner.
- **The consumer contract has a fixture consumer.** `reviewcheck.Consume` reads the body for each
  consumer kind. The two scenarios on a Tasks gate need changes that are not built: NOT_RUN.
- **The guidance review is gone.** `features` and `overview` answer the same bytes as before; that
  test was written before the removal. `internal/appflows/review.go` is another feature and stays.

## Known limits

- A skipped Go test, or a skipped provider test inside a passing file, is not visible in a receipt.
- The inventory lists test files and not single tests, so a file with one link counts as linked.
- A changed language declared to have no suite, and a changed unit without a test, are named in the
  `plan` reason. They are not findings and do not block `CLEAN`.
- A variable that a test or a declared script reads itself is not seen, nor is a runner's own user
  file such as `~/.rspec`, nor a variable outside the list of STR-V0-010.
- Receipts are unsigned local files. Someone who can write the Git directory can turn a recorded
  failure into a pass, and a well-formed edit is not detected.
- Go before 1.23 has no `go env -changed`, so its receipts carry no settings and never give `CLEAN`.
- Without a flow declaration only JavaScript and TypeScript Playwright tests are found, component
  tests included.
- A numbered slice counts only under the partition files of the repository. One from a run with a
  written shard plan does not, so its unit stays a finding.
- A multi-project browser variation is not proved by receipt rows and stays a finding.

Rollback: revert the commits of V1-5837. A receipt written with `settings` is refused by the older
binary; run `corvint test` again to replace it.

2026-12-23: the owner accepted the change `review-evidence-check` (V1-5837): RVE-V1-001 to 010, the
22 changes to accepted text, and as written the six choices: changed code with no test does not block
`CLEAN`; Playwright without a flow declaration never reaches `CLEAN`; `--ticket` never gives `CLEAN`
in this version; a stale-docs finding is advice only; the end-of-turn agent report does not read this
result; no MCP tool in RC5. The table row for a `review` tool (MTT-V1-005) stays proposed.

2026-12-23: the owner accepted the amended RGV-V0-003 and MTT-V1-005 and the table row for a
`corvint.review` tool on `corvint mcp`, preview, served with `--tool-profile review` (V1-5837).

## Review tool (2026-12-23)

`corvint mcp --tool-profile review` serves `corvint.review`. The owner's row replaces the earlier
choice of no MCP tool in RC5. The tool calls `runReview` in the server process, so there is no
second implementation. Choices made while building it:

- The answer is accepted only when `reviewcheck.Consume` reads the printed bytes and the exit code
  is the one of the verdict. Anything else is `internal-error` and carries no verdict.
- `FINDINGS` and `INCOMPLETE` are successful tool results. A client reads `verdict`.
- The row's error list is closed. `corvint review` has refusals outside it: an unknown base or an
  unclean worktree (`unsupported-repository-guidance`), an unreadable test-command file, an unknown
  `CORVINT_SELECTION` value and a repository owned by another user. They are answered as
  `internal-error` with the command's code first in the message. The row was not changed.
- `internal-error` is retryable by default, which is wrong for a refusal that repeating the call
  cannot change. For those the tool answers `retryable: false` and names the step in `next`: a dirty
  worktree, an unusable base, a shallow or grafted history, an unknown `CORVINT_SELECTION` value, an
  invalid test-command file, another owner, a workspace declaration, and a result over the message
  limit. Every other refusal stays retryable, an unrecognised one included. Git reports an unknown
  base as `git-read-failed`, the code of any failed read, so the server asks Git about the base
  before it calls it final.
- A repository with `.corvint/workspace.json` is refused on every call. The tool takes no
  `--no-workspace` argument, so its message leaves out the advice to pass it, and `next` names
  `corvint review --no-workspace`. The command's own text is unchanged.
- `receipt` and `docs_check` come from a client that is not trusted, so the tool is stricter than
  the command: the file must be below the repository root, with no `..`, no symbolic link and no
  special file on the way. Files under `.git/corvint` are allowed. The body shows the name the
  client gave, so it equals the command run from the repository root.
- An empty `receipt` list is refused, because it could be read as "no receipts" or as "the default
  ones".
- A result over the MCP message limit is refused whole. A cut list could hide a finding.
- One review runs at a time per root, as for `corvint.affected`.
- `corvint-mcp` has no planner and refuses the group by name before it serves a byte.

Limits of the tool:

- In a linked worktree the Git directory is outside the root, so a receipt there cannot be named.
  The default receipts are still read.
- A local program that can write the repository can replace a named file between the check and the
  read.

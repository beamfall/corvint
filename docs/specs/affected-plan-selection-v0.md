# Affected Plan Selection Precision V0

Owner: Russell Lewis
Date: 2026-11-01
Requirement prefix: `AFP-V0`
Intent status: per requirement, each experimental under the owner's standing lane auto-accept (2026-10-11)
Delivery status: experimental
Health: KEEP

## Agent digest
- Claim: Affected plans name timeouts and deletions, narrow fixture and go-list reads, retain runtime-rooted Go readers, match CI, and honour owners and must-run tests.
- Status: per requirement, each experimental under the owner's standing lane auto-accept (2026-10-11); delivery experimental.
- Exists: Selection, read-scope and typed-reach machinery; see Implemented readers.
- Blocked on: the parent spec's gates.
- Read next: Requirements; the parent spec's Non-goals and authority and Failure modes.

V1-5176's comment-only Go classification is specified in
[Comment-only Go changes](#comment-only-go-changes-v1-5176), implemented by
`golang.GoChangeRecords`, `Graph.WithGoChanges` and `Select`, with acceptance evidence in
`docs/build-log/2026-11-08-comment-only-go-edits.md`.

Authoritative inputs: `docs/specs/affected-plan-v0.md` (parent contract: wire, authority,
failure codes and acceptance gates), `docs/specs/affected-plan-python-playwright-v0.md` (the
Python adapter), `docs/specs/corvint-self-development-v0.md` (ASD-V0-895, the
`//corvint:fixture-path` marker), `internal/liveverify/affected`, `AGENTS.md` invariants 2, 4
and 8. The parent's Requirements section is at the 256-obligation OCM limit, so lane aff-w26's
requirements live here under the parent's `AFP-V0` prefix; see build-log entry
`2026-11-01-aff-w26`. Lane selprec (2026-11-03; native tickets V1-4409, V1-4362, V1-4173,
V1-4278, V1-3864) adds AFP-V0-2200 to AFP-V0-2206 here for the same reason; see build-log entry
`2026-11-03-selprec-selection-precision`. Lane selprec2 (2026-11-03; native tickets V1-4437,
V1-4173, V1-4284) adds AFP-V0-2240 to AFP-V0-2244, and its third round (V1-4173, V1-3282)
AFP-V0-2245 to AFP-V0-2247, of which its fourth round withdrew AFP-V0-2245 and its fifth round
withdrew AFP-V0-2246; see build-log
entries `2026-11-03-selprec2-ci-selector-parity`, `2026-11-03-selprec2-round3-typescript-anchors`
and `2026-11-03-selprec2-round4-withdraw-typescript-anchors`, with round 5 recorded in
`2026-11-03-selprec2-round5-withdraw-shell-canonicalization` and round 6, which amends
AFP-V0-2203, AFP-V0-2240, AFP-V0-2242 and AFP-V0-2243 in place, in
`2026-11-04-selprec2-round6-runtime-roots`. Round 7 amends AFP-V0-2203, AFP-V0-2204, AFP-V0-2240
and AFP-V0-2243 in place; see `2026-11-04-selprec2-round7-file-names-and-redirections`. Round 8
amends AFP-V0-2203 and AFP-V0-2240 to AFP-V0-2242 in place: no Go path literal is narrowed by
placement any more, in the planner or the CI selector; see
`2026-11-04-selprec2-round8-runtime-roots-retained`. Round 9 amends AFP-V0-2241 and AFP-V0-2242 in
place, so a lexicon rewrite only adds tokens beside the written ones, and disables AFP-V0-2243 and
AFP-V0-2244 for 1.0 under the owner-approved last-round cap; see
`2026-11-04-selprec2-round9-additive-lexicon`.

Lane selmark (2026-11-03; native tickets V1-2662,
V1-1184, V1-1189, V1-2277) adds AFP-V0-2480 to AFP-V0-2489 here for the same reason; see
build-log entry `2026-11-03-selmark-owned-selection`. V1-1184 and V1-1189 name the e2e-safe
profile's AFU-V1-019 to AFU-V1-023; their must-run and order rules apply to the unit plan every
consumer reads, so they live here, and AFP-V0-2486 carries must-run into that profile.
Lane selbugs (2026-11-03; V1-3489, V1-4363, V1-3480,
V1-4281) adds AFP-V0-2400 to AFP-V0-2406 here for the same reason; see build-log entry
`2026-11-03-selbugs-selection-correctness`.
Lane
fr-scripts (2026-11-04; V1-4532, V1-4512) adds AFP-V0-2540 to AFP-V0-2542 here for the same reason.
Lane rc5-adopt (2026-12-22; V1-5800, V1-5801) adds AFP-V0-900 to AFP-V0-908 here
for the same reason; see build-log entry `2026-12-22-rc5-adopt`.
Lane gcr-w20 (2026-11-01; V1-3912) adds AFP-V0-920
here for the same reason; see build-log entry `2026-11-01-gcr-w20`.
Lane selaudit (2026-11-06; the selection audit, build-log entry `2026-11-06-selection-audit`) adds
AFP-V0-2610 here for the same reason. Lane selgo (2026-11-06; native tickets V1-4931, V1-4932,
V1-4933, build-log entry `2026-11-06-selgo`) adds AFP-V0-2740 to AFP-V0-2750 here for the same
reason, including the rows that amend the CI selector (CIN-V0-860) and `corvint test` (STR-V0-064);
its review fix rounds add AFP-V0-2746 to AFP-V0-2750.
Lane ghci3 (2026-11-11; V1-5211) adds AFP-V0-2830 and AFP-V0-2831 here for the same reason; see
build-log entry `2026-11-11-ghci3-orphaned-ci`.
Lane ci-speed (2026-11-06; V1-4815) adds AFP-V0-2700 to AFP-V0-2702 here for the same reason; see
build-log entry `2026-11-06-ci-speed`. Lane selgh (2026-11-06; V1-4930, V1-4934) adds AFP-V0-2720
to AFP-V0-2726 here for the same reason; see build-log entry `2026-11-06-selgh`.
Lane r1layers (2026-11-16; V1-5235) adds AFP-V0-2790 to AFP-V0-2793 here for the same reason.
Lane floor (2026-11-03; V1-0643, V1-2744) adds
AFP-V0-2360 to AFP-V0-2363 and AFP-V0-2370 to AFP-V0-2378 here for the same reason; see build-log
entry `2026-11-03-floor-typed-reach`.
Lane selmin (2026-11-07; V1-5029, V1-5026, V1-5030) adds AFP-V0-9009 to AFP-V0-9011
here for the same reason; see build-log entry `2026-11-07-selmin`.
V1-5071 (2026-11-08) adds AFP-V0-9600 here for the same reason; see build-log entry
`2026-11-08-v1-5071-proven-golist-readers`.
Lane rscope (2026-11-07; V1-4993) adds AFP-V0-3010, AFP-V0-3011, AFP-V0-3150 and AFP-V0-3151 here
for the same reason; see build-log entry `2026-11-07-rscope`.
V1-5174 (2026-11-08) adds AFP-V0-3300 through AFP-V0-3305 for predicate, listing-only tree scopes and per-unit declaration comparison.
Lane nomiss (2026-11-11; V1-3999) adds AFP-V0-3660 to AFP-V0-3665 here for the same reason; see
build-log entry `2026-11-11-nomiss`.
Lane seldis (2026-11-09; V1-4968, V1-4971, V1-4363) adds AFP-V0-9730 to AFP-V0-9732 here for the
same reason; see build-log entry `2026-11-09-seldis`. Lane seldisfix (2026-11-09, the review of
seldis) adds AFP-V0-11033, the same refusal for `affected jobs` and `affected audit`; see build-log
entry `2026-11-09-seldisfix`.
Lane affux (2026-11-11; V1-4399) adds AFP-V0-9987 to AFP-V0-9989 here for the same reason; see
build-log entry `2026-11-11-affux`.
Lane guardsel (2026-11-11; V1-5364, V1-5365) adds AFP-V0-9980 to AFP-V0-9983 here for guard
predicates that match only the guard's reads; see build-log entry `2026-11-11-guardsel`.

## Implemented readers

`wholeTree` and `readTrees` in `tools/test-read-scopes-check/main.go` with
`.corvint/test-read-scope-trees.json`, `fixtureOnlyClaim` in
`internal/liveverify/affected/select.go`, `deadlineCode` in `internal/liveverify/affected/dirty.go`,
`withWholePackages` in `cmd/corvint/affected_whole.go`, `fixtureTokens` in
`internal/liveverify/affected/golang/golang.go`, the measured rounds of
`TestIncrementalSelectionMeetsTheLiveBudget`, `TestScanImportsAgreesWithAst_V13322`;
`goListScanFile` and `ImportSetRecords` in `internal/liveverify/affected/golang`,
`importGraphReadersOf` in `internal/liveverify/affected/importgraph.go`, `resolves`, `namesAny` and
`anchoredWithin` in `readers.go`, `tempRoots` and `ExtensionlessScript` in `shell/shell.go`,
`affectedDeletedPaths` in `cmd/corvint/affected.go`; `parentBackslash` in
`internal/gateselect/readers.go`; `readTestSelection`, `ownersOf` and `mustRunOf` in
`internal/liveverify/affected/testselection.go`, `affectedFailFastOrder` in
`cmd/corvint/affected_order.go`; `droppedDeclarations` in `tools/unbounded-readers` and
`droppedUnrecorded` in `tools/test-read-scopes-check`; `leafPattern` in
`internal/liveverify/affected/golang/unbounded.go` and `internal/gateselect/readers.go`;
`internal/liveverify/affected/golang/typedreach`, `testTypedSlices` in
`cmd/corvint/test_typed_slices.go`; `boundedJoinConsumed` in
`internal/liveverify/affected/golang/locatorproof.go` and `internal/gateselect/locatorproof.go`,
`driverGoBuildOnlyCommands`, `driverXargs` and `scanShellOutput` in
`internal/liveverify/affected/driver_shell.go`, `RequireLiveTier` in
`internal/testsupport/livetier.go`, `LiveTests` in `.github/cishards/live.go`, `Size` in
`.github/cishards/size.go` and `.github/forward-rows/github-guard.sh`.

## User and current state

The affected user and the plan wire are the parent's: an engineer or agent that wants the tests a
change plausibly needs before the mandatory gate. These requirements tighten how a plan reports a
Git deadline, a TestMain change and a fixture-only path literal, and how two existing checks
measure. None of them drops a unit the change can reach.

## Requirements

### Audited shell sibling reads (V1-5178)

- **AFP-V0-3330:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5178)
  Amend TSP-V0-950: a shell read-scope entry MAY carry `localReads`, an optional
  sorted unique array of repository-relative read-scope entries under the test's
  directory, bounded by the same 256-entry limit as `reads`. An explicit empty
  array declares no sibling reads; omission retains the entire own-directory
  scope. The test itself always remains in scope. Invalid entries refuse the
  declaration with the existing invalid-scope frontier. Root-level tests retain
  their conservative whole-tree scope. The project must audit each narrowed
  declaration against the actual test and its executed/copied helpers. This is
  declared authority, not a new static proof of arbitrary shell behavior.
- **AFP-V0-3331:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5178)
  Apply the complete shell scope consistently to declared, literal, glob and
  transitive reader selection, without changing Go's implicit package subtree.
  An enumerating test without an audited local declaration remains selected for
  a sibling data edit. Keep explicitly named helpers, source changes, external
  declared reads, and declaration-change uncertainty. Do not infer an empty
  local scope from absence of a matching token or from a filename suffix.
- **AFP-V0-3332:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5178)
  Shell literal read operands SHALL retain the pre-lane bare-utility rules for
  `cp`, `mv` and `mkdir`. Qualified or computed commands SHALL preserve every
  operand: a basename does not prove standard utility behavior. Preserve source
  operands, target-directory options, ambiguous arity and recursive source reads;
  unresolved computed paths remain conservative. No file-specific exclusion or
  relaxed Go token matching is authorized by this change.


- **AFP-V0-3333:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5178)
  A complete simple shell wildcard path MAY retain its wildcard through
  reader selection alongside its conservative directory fragments. Matched names
  can feed derived read paths, so a pattern SHALL NOT replace those tokens. Admit
  only slash-qualified components made of literal path characters and `*`,
  optionally following one leading plain root-variable expansion. Match at
  any depth because the root is unresolved. Keep unrestricted `*` enumeration;
  parent climbs, globstars, escapes, other expansions, shell pattern extensions
  and heredoc bodies retain the existing conservative relation. Count patterns
  against the existing token bound and retain its frontier if exceeded.
- **AFP-V0-9129:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5185)
  In a shell test, an AFP-V0-3333 wildcard path SHALL also name its literal directory
  prefix (the components before the first wildcard) as a directory fragment in the `/dir/`
  form, which matches that component at any depth, so a read derived from a matched name
  (`${f%_test.sh}.tsv`) selects the test for a sibling file. A lone `dir/` token names only
  a file called `dir` (V1-0290) and SHALL NOT be relied on for that read. No wider fallback is
  admitted: a derivation outside the glob's directory keeps the conservative relation. A
  helper source keeps the glob and its conservative tokens alone, because a non-test shell
  unit bears the foreign-invocation frontier on every unit that reaches it.
- **AFP-V0-9133:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5193)
  In a shell test, a bare path operand of a listing or walking command (`ls`; `find` before
  its first expression word; `du`; `tree`; `rg`, `ag`, `ack` and recursive `grep` after the
  pattern) made only of name characters SHALL name that directory as a `/dir/` fragment, so
  a file added to or deleted from the directory selects the test. The plan reads dirty paths
  without their base-tree status, so it cannot tell an addition from an edit and an edit
  below the directory selects the test too, unless the read is a name-listing read, which
  AFP-V0-9962 narrows to the change statuses that can alter a listing. A helper's bare
  operands are not named, for the reason AFP-V0-9129 gives.
- **AFP-V0-9134:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5194)
  A shell test that walks the tree from its working directory SHALL be an unbounded reader
  with the reason `shell:tree-walk`, selected as AFP-V0-9963 states: `find` with no path or
  with `.` or `./`, recursive `grep`, `rg`, `ag` or `ack` with no path or with `.`, `du`,
  `tree` or `ls -R` likewise. No declaration bounds it. A walker whose operands are literal
  directories keeps the AFP-V0-9133 fragments; one whose operands are all computed, a private
  temporary root included, keeps the existing conservative relation; a plain `ls` of the
  working directory reads one directory's names and is not a walk. A helper that walks the
  tree stays a bounded source (V1-4283): the test that runs it is selected by its own reads.
- **AFP-V0-9960:** (proposed 2026-11-11; delivery experimental; V1-5193, V1-5194)
  The affected planner MUST accept, for each dirty path, one change status against the base:
  `added`, `deleted`, `type-changed`, `modified` or `unknown`. A rename MUST be reported as
  `deleted` for the old path and `added` for the new path. `modified` MUST mean a regular file
  at both sides; a changed symlink or submodule entry, which can redirect a listing, MUST be
  `type-changed`. A path whose status is absent or cannot be established MUST be `unknown`.
  `corvint affected --base` MUST compute the status from the base tree and pass it to the
  planner.
- **AFP-V0-9961:** (proposed 2026-11-11; delivery experimental; V1-5193, V1-5194)
  The shell plugin MUST record a name-listing read, separate from a content read, for a
  directory operand of a command whose output depends only on entry names and kinds. The
  admitted forms are a closed list: `ls` with no flags or only `-1`, `-a`, `-A` (direct
  children); the same with `-R` (all descendants); `find` with an empty expression or only
  `-name`, `-iname`, `-path`, `-type`, `-maxdepth`, `-mindepth`, `-print`, `-print0` with
  literal arguments; and `tree` with no flags. Every other form MUST stay a content read. When
  a unit holds a content read and a name-listing read of the same directory, the content read
  MUST decide. An admitted form MUST also stay a content read unless every later stage of its
  pipeline is a standard-input filter (`wc`, `sort`, `head`, `tail`, a non-recursive `grep`
  with a literal pattern) and the whole test passes a closed grammar: the gate admits only
  what follows and MUST refuse every construct it does not recognise. (1) The file defines no
  function and holds no here-document, `case` statement or `((` arithmetic command. (2) No
  word of any command is an assignment word (`x=1`, `x+=1`, `x[0]=1`, in any position and of
  any case), a `{name}` redirection word, a backtick or process substitution; and every `$` in
  a word is `$name`, `${name}`, `${name:-text}`, `${name-text}` with literal text, `$#`, `$?`,
  a single-digit positional parameter, or a `$(…)` substitution whose inner commands are
  commands of the test held to this same grammar. (3) Every command outside an admitted
  pipeline is one of: control words and redirections alone (`if`, `then`, `else`, `elif`,
  `fi`, `while`, `until`, `do`, `done`, `!`, `{ }`, `( )` joined by `;`, `&`, `&&`, `||` or
  `|`); `echo`, `true`, `false`, `:` or `exit`; `printf` whose first argument is literal,
  does not begin with `-` and holds no `%n` conversion or numeric escape (bash's `printf`
  stores its output count in the variable a `%n` names; a length modifier such as `%ln` or
  a backslash before the `%` still forms one); `test` or `[` whose literal arguments beginning with `-` are `-e -f
  -d -h -L -z -n -eq -ne -lt -le -gt -ge -a -o`, where an argument holding an expansion is a
  double-quoted single field and appears only as `[ X ]`, `[ ! X ]`, `[ -z X ]`, `[ -n X ]` or
  `[ X OP Y ]` with OP one of `= == != -eq -ne -lt -le -gt -ge`; `[[` with the same unary
  operators and string comparisons but no integer operator (whose operands `[[` evaluates
  arithmetically) and no `=~` (which sets `BASH_REMATCH`), and with an expansion only when no
  file operator is present; or `cat`, `head`, `tail`, `wc`, `sort`, `cmp`, `grep`, `egrep` or
  `fgrep` with short options only (no `-r`, `-R`, `-d`, `-e` or `-f` for a grep, judged by the
  unquoted value), a digit count after `head` or `tail` `-n` or `-c`, a literal grep pattern
  with no unquoted glob, and literal path-shaped operands. (4) An expansion appears only in an
  argument of `echo`, `printf` after the first, `test`, `[`, `[[`, `:` or `exit`; a
  redirection target is `1`, `2`, `&1`, `&2`, `-`, `/dev/null` or a literal path-shaped word.
  (5) A reader operand or redirection target that ends in `/` or `/.`, or that names a
  directory a listing of the test names, MUST be refused. Under this grammar no command can
  write a variable, change the working directory, run a program other than the named
  utilities, or open a file by a name no literal token holds, so no write needs to be judged
  environment-style. `diff`, a checksum tool, `set`, `read`, `for`, `cd` and every other
  command are refused as unrecognised. Not modelled, with the limit each leaves: the
  environment the test runner exports before the unit starts (`PATH`, `BASH_ENV`, `SHELLOPTS`,
  `CLICOLOR_FORCE`, `GREP_OPTIONS`, positional parameters) is outside the unit's words, so a
  runner that exports one changes reads this gate cannot see; variables the shell itself
  maintains (`_`, `?`, `PIPESTATUS`, `LINENO`) are written by every shell and no word of the
  unit names them as a write; a reader operand naming a directory without a trailing slash
  that no listing of the test names is admitted because every admitted reader fails on a
  directory operand and reads nothing below it; and an operand that is a tracked symbolic link
  is matched by its own path and not by its target's, so a link into a listed directory is not
  seen as a content read of it. (6) A first line that begins with `#!` MUST name a shell the
  lexer reads, as `#!/PATH/sh`, `bash`, `dash`, `zsh` or `ksh`, or as `#!/usr/bin/env SHELL`
  with no option and no NAME=value field; every other `#!` line MUST be refused, because the
  lexer reads it as a comment and the program it names may not read the file as a shell does.
  Three admitted shapes are deliberate: the pipeline restriction is carried by the gate alone,
  so `{ ls; } | cat` is admitted, which is harmless because the group writes only entry names;
  `true` and `false` are admitted with expansions in their arguments, which they ignore; and a
  command whose command word is empty after control words and redirections is admitted.
- **AFP-V0-9962:** (proposed 2026-11-11; delivery experimental; V1-5193, V1-5194)
  A name-listing read MUST select its unit for a dirty path within the read's depth whose
  status is `added`, `deleted`, `type-changed` or `unknown`, and MUST NOT select it for a path
  whose status is `modified`.
- **AFP-V0-9963:** (proposed 2026-11-11; delivery experimental; V1-5193, V1-5194)
  An unbounded reader with the reason `shell:tree-walk` whose every walking command is an
  admitted name-only form MUST be selected for a dirty path only when the path's status is
  `added`, `deleted`, `type-changed` or `unknown`. A unit with at least one content-searching
  walker MUST be selected on every dirty path.
- **AFP-V0-9964:** (proposed 2026-11-11; delivery experimental; V1-5193, V1-5194)
  The graph cache MUST store name-listing reads, and its version MUST change with this field.
  A cache written under an older version MUST be rebuilt and MUST NOT be read as holding no
  name-listing reads. Change status MUST NOT be cached.
- **AFP-V0-11054:** (proposed 2026-11-15; delivery experimental; V1-5367; reports AFP-V0-9962
  and AFP-V0-9963) A plan that change status narrowed MUST say so. The plan member
  `changeStatusNarrowed` MUST list, sorted by unit ID, each unit that the same plan with every
  status read as `unknown` selects and this plan does not select. Each entry carries `unitId`;
  `gate`, the requirement whose rule dropped it (`AFP-V0-9962` for a unit whose own
  name-listing read was narrowed, `AFP-V0-9963` for a name-only walker, the rule of the first
  such unit on its unknown-status witness chain otherwise, and `AFP-V0-9960` when no unit on
  that chain is either); `via`, that chain unit when it is not the unit itself; `paths`, the
  dirty paths that would otherwise have selected it, each with its `status` (`added`,
  `deleted`, `type-changed`, `modified` or `unknown`), sorted by path and at most 16 of them;
  and `pathCount`, the number of such paths. For `AFP-V0-9962` those paths are the dirty paths a
  name-listing token names and no other token of the unit names; for `AFP-V0-9963` and
  `AFP-V0-9960` they are every dirty path. The member is reporting only: it never changes
  `selected`, `scope`, `unknown`, the provider, advice or the exit status. It is omitted when no
  unit was dropped, so a plan with no status, or with no unit holding a name-listing read or a
  name-only walk, is byte-identical to the plan before this member and is planned once. The
  full (`affected-plan/0`) and compact (`affected-plan/1`) plans both carry it, as an optional
  member under CCF-V1-006 (no profile change), and `--format text` prints one
  `status-narrowed UNIT gate GATE [via UNIT] paths N PATH:STATUS...` line per entry.
- **AFP-V0-9990:** (proposed 2026-11-11; delivery experimental; V1-5191, V1-5193, V1-5194)
  The shell plugin MUST record three walk facts for every unit, test or helper. Walk
  directories are the literal directories its own commands list or walk: a path operand of a
  recognised walker, which is a closed list (`ls`, `find` before its first expression word,
  `du`, `tree`, `grep`, `egrep`, `fgrep` or `zgrep` with a recursive option, `rg`, `ag` and
  `ack` after the pattern, and a shell glob, which names its literal directory prefix),
  normalised to a relative path without `./` or a trailing `/`. A walk opacity reason is the
  first of these constructs in the unit, each of which lists, walks or runs a set no word of the
  unit names: a walker operand holding an expansion not below a private temporary root
  (`computed-walk-operand`); a walker operand that is `/`, starts with `~` or holds `..`
  (`climbing-walk-operand`); a walk of the working directory under AFP-V0-9134 or AFP-V0-9973
  (`tree-walk`); `ls` with no operand or a glob whose first component holds the wildcard
  (`working-directory-listing`); an unquoted glob after an expansion that neither AFP-V0-3333
  nor a private temporary root bounds (`computed-glob`); a command word that is a positional
  expansion (`forwarded-command`) or any other expansion that links no repository script
  (`computed-command`); `eval`; `xargs`; an interpreter whose programs no planned plugin
  observes (`perl`, `php`, `lua`, `luajit`, `Rscript`, `tclsh`, `wish`, `pwsh`, `osascript`),
  or one that has a plugin (`python`, `python2`, `python3`, `ruby`, `node`, `nodejs`, `deno`,
  `bun`) not run as `INTERPRETER FILE` with a literal file operand first (`interpreter`); an awk
  program holding `system`, `getline` or `|` (`awk-command`); a helper that runs a toolchain
  (`toolchain`); and a unit whose path tokens were dropped at their bound (`token-bound`). Run
  names are the file-name patterns of the scripts the unit runs by a computed name no value
  resolves (TSP-V0-960), `*` standing for any text. No other planner rule reads the walk facts.
  Not modelled, with the limit each leaves: the `sed` `e` command and a GNU `s///e` flag; a
  program file an interpreter with a plugin runs, whose reads are that plugin's unit's; and the
  directory a test runner starts the unit in, which only `working-directory-listing` and
  `tree-walk` stand in for.
- **AFP-V0-9991:** (proposed 2026-11-11; delivery experimental; V1-5193)
  In a shell test, a literal path operand of a recognised walker that is spelled with a slash
  (`ls script/`, `find ./script`, `ls script/sub`) SHALL name its normalised directory as a
  `/dir/` fragment, as AFP-V0-9133 does for a bare operand, so a file added to or deleted from
  the directory selects the test. A computed, absolute or climbing operand and the working
  directory are not named. A helper's operands are not named, for the reason AFP-V0-9129
  gives; AFP-V0-9993 reads its walk directories instead.
- **AFP-V0-9992:** (proposed 2026-11-11; delivery experimental; V1-5191)
  A dirty path MUST be an admitted deletion, raising no `UNINDEXED_SOURCE_PATH`, when the
  shell plugin is its only claimant, it has a file suffix,
  no unit owns it, it is absent from the observed checkout, it lies outside every directory
  the shell plugin does not observe, the checkout is not sparse, and its change status is
  deleted or unknown. An unknown status (a plan with no base) proves nothing, so the observed
  absence decides. A path the change added, modified or changed the type of, a path present on
  disk,
  an extensionless path
  (the plugin claims extensionless files under script directories by location alone), a
  second claimant, an unobserved directory, a sparse checkout and a graph with no disk root
  MUST keep the entry. The admitted path MUST stay unowned for frontier rules (AFP-V0-2749), so
  another plugin's path-open entry still bears on it; its literal and glob readers and its
  `/dir/` fragment readers are selected by rule (c), and unbounded readers by rule (d).
- **AFP-V0-9993:** (proposed 2026-11-11; delivery experimental; V1-5191)
  A non-Go unit MUST be treated as an observer of an admitted deleted shell script when it has
  a walk opacity reason, its path tokens were dropped at their bound, one of its walk
  directories is a run of the path's directory components at any depth, one of its run names
  matches the path's file name, or one of its path tokens names a directory component of the
  path while naming no run of the path itself (a lone `dir/` token, left by a read below the
  directory by a computed name). A unit whose declared read scope excludes the path MUST NOT
  be an observer. A Go unit is not one: its lone token component names a directory at any depth
  under rule (c) already (AFP-V0-2203). The relation is closed: the AFP-V0-9990 constructs are
  the only ways a shell unit's walk is unresolved, and each makes the unit an observer of every
  deleted script. Other plugins outside Go and shell need not report computed script names.
  Every such unit whose declared read scope permits the path MUST be treated as an observer.
- **AFP-V0-9994:** (proposed 2026-11-11; delivery experimental; V1-5191)
  The planner MUST select every observer of an admitted deleted shell script that no other
  rule reached, with the witness kind `DELETED_SCRIPT_OBSERVER` naming the smallest such path,
  as a terminal selection like a literal reader. An observer with no test of its own MUST be
  followed to the units that run, source or import it, as a test-less reader is
  (AFP-V0-2992): those units are selected and followed, so a frontier the observer bears on its
  dependents (the shell foreign-invocation frontier included) bears on the plan. `Readers`
  MUST name the observers too. An opaque helper therefore widens the plan to the units that run
  it and to its frontier instead of refusing the admission.
- **AFP-V0-9995:** (proposed 2026-11-11; delivery experimental; V1-5191)
  The walk facts MUST be part of the graph digest when set, and a graph whose units carry none
  MUST keep its digest. The graph cache MUST store them, and its profile MUST change to
  `corvint-affected-graph-cache/5`, so an entry written under `/4`, which cannot hold them, is
  rebuilt and is not read as holding none.
- **AFP-V0-9965:** (proposed 2026-11-11; delivery experimental; V1-5368)
  A shell unit matches a path it reads through a symbolic link by the link's path and never by
  the target's, so a change below the target names none of its tokens (V1-5368). `corvint
  affected`, its snapshot plan included, MUST pass the planner the symbolic links of the planned
  tree: every link at the measured commit, listed with `git ls-tree -r`, with its target read
  from the tree, and every dirty path that is a link at the measured commit or in the tree. In
  a graph built with the shell plugin, the plan MUST then carry the unknown
  `LANGUAGE_FRONTIER` `shell:symlink-target:<path>` for each dirty path that is one of those
  links, lies below one, or equals or lies below the repository path a link resolves to. A
  relative target MUST also match under ASCII case folding. Two components that both hold
  non-ASCII bytes MUST be taken as one name, because filesystem normalization is unknown. A
  component with non-ASCII bytes and one without MUST be taken as one name when the ASCII
  characters of the first, case folded, appear in the second in the same order: a character
  past ASCII may be ignored or fold to any letters (`straße` and `STRASSE`). Each comparison
  respects directory boundaries. A path component that names a link only under such another
  spelling MUST resolve the target to the repository root, because the file system decides
  whether the link is followed, and a dirty path MUST lie below a link under the same
  comparison. A target resolves lexically against the link's directory and
  then through further links of the tree. A target outside the repository resolves to no path.
  A target that cannot be read, or
  whose resolution passes through more than 40 links, resolves to the repository root. When
  the links cannot be listed (no measured commit, a Git failure, or a listing that reaches the
  8 MiB status bound), a plan with a dirty path MUST carry `shell:symlink-inventory-unknown`
  instead. A plan over a graph given no list (a library caller of `Select`) is unchanged. A
  target that climbs above the tree, or an absolute target that is not below the tree or the
  repository by name, MUST be resolved on the file system from the tree's physical path (every
  link of the tree's own path followed) and, in a snapshot plan whose tree is not the
  repository, also against the repository's physical path, cutting raw components so that
  a `..` after a link
  climbs from the link's target: a target that so re-enters the tree, by the repository's name,
  through an alias of an ancestor (`/tmp` and `/private/tmp`) or through a link outside the
  repository, resolves to the repository path it reaches; one whose remaining components cannot
  be evaluated (a dangling link followed by more components, a `..` after a missing component,
  an unreadable directory) resolves to the repository root; one that stays outside resolves to
  no path. An absolute target below the tree or repository by name MUST be cut at that prefix
  and not cleaned lexically; one that is the tree or repository followed by `/` alone resolves
  to the repository root. A target that reaches the tree's or repository's physical path only
  when ASCII letter case is folded, or that is evaluated when it or one of those physical
  paths holds a byte outside ASCII, MUST resolve to the repository root, since a
  case-insensitive file system opens it there; the byte check comes first, so a non-ASCII
  target below a physical path by exact prefix resolves to the root too. This fails closed at
  a precision cost: a non-ASCII target that stays outside the repository, or any evaluated
  target while a physical path holds a non-ASCII byte, also resolves to the root, so the plan
  carries the frontier for every dirty path. When the tree's physical path, or in a
  snapshot plan the repository's, cannot be read the links count as not listed. Not modelled: a link Git ignores; a link inside a submodule; an untracked link a
  `--path` plan does not name; a reader of a plugin other than shell and Go that names a path
  through a link (the Go plugin resolves its literals through links itself); a link outside
  the repository created or retargeted after the plan, since outside links are read when the
  plan is built; Windows link forms (junctions, other reparse points, `.lnk` files and Git's
  `core.symlinks=false` text stand-ins), which are not read as links; and case-insensitive
  file systems: a shell (or other plugin's) path literal, and a link's target that stays
  inside the tree lexically (`l -> Script` beside `script/`), are matched case-sensitively, so
  `cat Script/a.sh` is not selected for an edit of `script/a.sh` on such a file system.
- **AFP-V0-3334:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5178)
  A direct string literal argument to a diagnostic method of a syntactically
  resolved `*testing.T` parameter is output metadata, not a path read. The same
  applies to `Run`'s direct literal name only when its literal callback's test
  parameter is used exclusively for diagnostics, `Helper`, or `Parallel`.
  Resolve lexical bindings and the exact testing import, including aliases;
  custom or shadowed receivers, unparsed code, nested read expressions, and
  callbacks observing or escaping their handles retain all path tokens. This
  amends AFP-V0-2203 only for these proven metadata sinks; preserve real tokens
  elsewhere in the same file and all root-locating calls.

### Unindexed paths and frozen digest consumers (selwide)

- **AFP-V0-9012:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5018)
  Reuse AZU-V0-005 and AZU-V0-9920's bounded Go discovery for dot-directory packages,
  including `.github/cishards` and `.github/testconfine`, in disk and immutable source
  universes. Their source changes select the package and its importers rather than becoming
  unindexed source. Declared retained output remains outside the package universe, and Git
  metadata is never descended. A new claimed source kind with no indexed unit MUST retain
  `UNINDEXED_SOURCE_PATH` and force the session's FULL fallback. Preserve the frozen
  read-scope profile's conservative rejection of hidden-directory declarations.
  Graph construction and `HiddenSourcePaths` share one Go source walk. Embed resolution
  validates filename representability only for actual pattern targets.
  FULL execution keeps Go's own `./...` as the authority for every package it discovers
  (including symlinked sources, build constraints and packages present when Go lists them)
  and appends only the package directories `./...` skips: directories below a `.` or `_`
  element holding a Go file, outside `testdata`, `vendor` and nested modules, found by a
  narrow walk of the source root. A walk error refuses. Unsharded FULL checks the clean
  source snapshot after the walk, so a hidden package added after it is refused, never
  skipped. Sharded placement, reruns and historical shadow observations use `go list -race`
  (the execution build context, so race-only packages count) of the same argv as their
  expected universe. A container FULL receipt's argv MUST equal
  `./...` plus the hidden packages of the target commit's own Git tree, never a list the
  receipt supplies. CI placement keeps `go list ./...`, the universe the narrowing record
  places with, so every shard partitions identically; shard 0 always runs the packages of
  `corvint-pr-tests --mode packages --root .` (hidden and race-only) that `./...` lacks, whole,
  outside placement and narrowing,
  and a discovery failure fails the shard. No wire member changes.
- **AFP-V0-9013:** (accepted under the owner's standing auto-accept (2026-10-11); V1-4941)
  Preserve AFP-V0-2440's fixture-only classification through session selection: an unindexed
  file below Go-hosted `testdata` selects its enclosing and literal readers, retains their
  uncertainty where necessary, and alone MUST NOT force FULL. A genuinely compiled source
  that the claimant failed to index MUST still force FULL, including a claimant that indexes
  another unit beneath the fixture directory. This does not expand the unknown allowlist or
  erase any reader or frontier. The confined-read-data shortcut MUST NOT suppress a compiled
  source claim or an unobserved-language frontier.
- **AFP-V0-9014:** (accepted under the owner's standing auto-accept (2026-10-11); V1-4710)
  Changes to affected graph construction or the compact exclusion digest MUST select
  `cmd/corvint` with `TestCoreVerbsEmitTheFrozenProfiles` retained by any function slice, or
  report uncertainty. Reproduce the alleged omission before changing selection. If the
  existing dependency closure already retains the test, keep that behavior and add a
  regression for graph inputs and an exclusion-digest implementation edit. Frozen outputs
  and their digest algorithms remain unchanged.

Acceptance: `TestHiddenGoSelection_AFPV09012`, `TestHiddenGoExecution_AFPV09012`,
`TestHiddenPackageDirs_AFPV09012`, `TestFullExecutionHiddenAndSymlinked_AFPV09012` (failing
tests in a hidden package, a symlink-only package and a hidden symlink-only package all run
under FULL), `TestFullSourceDriftHidden_AFPV09012` (a hidden package added after the walk is
refused), `TestFullShardedRaceOnly_AFPV09012` (a race-only package runs under sharded FULL), `TestUnindexedFixtureSession_AFPV09013` and `TestCoreFreezeDigestSelection_AFPV09014`;
the build-log entries record the reproduction, package checks and limits. Rollback: remove the reused hidden-directory discovery and
its new regression witnesses, restoring conservative unindexed-source fallback; retain the
existing fixture classification and frozen output contracts. Non-goals: a new source-kind
protocol, changing digest bytes, and broadening the session unknown allowlist.

- `AFP-V0-9500`: (accepted under the owner's standing auto-accept (2026-10-11); V1-5094)
  Amending AFP-V0-2402 at the execution boundary, the CI selector and local test runner SHALL
  consume one qualified root-Go package contract.
  Starting from conservative attribution, a fresh observation through the existing Go planner
  SHALL supply each exclusion: a graph-bound no-dependency certificate, a recomputed additive
  exclusion against the immutable base, or an observed unit with no tests. Receipt-selected
  packages and freshly witnessed selections SHALL be unioned, never intersected away. A
  supplied additive claim SHALL NOT certify its own exclusion. A partial observation SHALL
  retain the Go test holders of unobserved declared runtime targets with a named reason.
  Unknown, malformed, capped,
  unreadable or unsupported inputs SHALL retain the wider attribution or produce a named FULL
  fallback. Every dirty path SHALL pass validation before a nested-module downgrade to NOTHING.
  Missing base evidence SHALL disable additive narrowing. The legacy selector APIs,
  receipt and manifest shapes, exit codes and stderr contracts stay unchanged. Re-observation
  is bounded by the existing graph bounds and a two-minute context. AFP-V0-9952 lets a cached
  local plan supply that observation from its own verified graph. The pinned CI executable
  and tested checkout remain the authority; a receipt is not an authentication mechanism.
- `AFP-V0-9501`: (accepted under the owner's standing auto-accept (2026-10-11); V1-5094)
  `make selection-contract-check`, via `script/selection-contract-check.sh`, SHALL replay the
  actual selector and `corvint test --profile ci --dry-run` over every selection-baseline range
  and SHALL fail on either a root-Go package difference or an undeclared scope difference.
  `doc-gates` SHALL include this target. The check SHALL bypass result caches that do not bind
  parity. Permitted execution differences are test-function slicing, placement/order, non-Go
  adapters and nested-module suites outside root-Go shards; none permits unequal root-Go sets.
  The workflow's separate `.github/` FULL guard is outside this package-selection comparison.
  Same-scope FULL means both run the root universe, never a zero-package narrow success.
  FULL coverage SHALL match an independent Go listing of the replayed root, including explicit
  hidden root packages; missing, truncated or unrecognized coverage evidence SHALL fail.
  Report driver-minus-shadow package counts and package-seconds only from observed evidence;
  a replay not executed SHALL remain NOT_RUN with its reason. Before/after evidence and
  outstanding CI pin/control-plane work SHALL be retained in the V1-5094 build-log entry.

- `AFP-V0-9499`: (accepted under the owner's standing auto-accept (2026-10-11); V1-5162)
  Amending AFP-V0-9501's cache bypass, `selection-contract-check` SHALL share
  `selection-baseline-check`'s input decision, skipping only a diff disjoint from the replayed
  binaries' compilation closure and the driver's reads, and SHALL replay at the default
  parallelism. It SHALL reuse only result-cache records whose key binds
  `SELECTION_CONTRACT_CHECK`, so a record that never ran the parity assertions cannot pass.
  Failure mode: PR 145's serial cache-off second replay exceeded doc-gates' 30-minute cap.
  Rollback: restore the serial cache-off invocation in `script/selection-contract-check.sh`.

- `AFP-V0-9498`: (accepted under the owner's standing auto-accept (2026-10-11); V1-5162)
  Amending AFP-V0-9501's doc-gates membership, `selection-baseline-check` SHALL run its one
  corpus replay with `SELECTION_CONTRACT_CHECK=1`, asserting the AFP-V0-9501 root-Go parity
  together with its floor and miss check, except when `SELECTION_BASELINE_OUT` records results.
  `doc-gates` SHALL NOT also run `selection-contract-check`, which stays a standalone target.
  Under CI cadence DEFER both stay NOT_RUN on the pull request and run in the nightly gates.
  Failure mode: two concurrent full replays on a 4-CPU runner overran doc-gates' 30-minute cap.
  Rollback: restore `selection-contract-check` to `DOC_GATE_TARGETS` and drop the env prefix.

### Unindexed hosted Swift fixtures (V1-4941)

- **AFP-V0-9310:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4941) A Swift claim on an unindexed `Package.swift` below a Go-hosted `testdata`
  directory SHALL be treated as fixture build metadata, even when Swift lists target files
  below that directory, only when the existing `swift:exclusion-evidence-unrepresentable`
  frontier carries its declared suite obligation. Empty or unfamiliar frontier forms retain
  the source claim and FULL; they SHALL NOT fall through to the fixture-only exception.
  With no other source claimant the admitted path retains `UNOWNED_DIRTY_PATH`,
  rather than `UNINDEXED_SOURCE_PATH`. Its Swift claimant and all bearing frontiers remain:
  the manifest can change its targets and their dependencies, so a narrowed execution plan
  still accounts for the declared Swift suite. The manifest also participates in unowned-path
  frontier checks for every other plugin, including computed readers and undeclared frontier
  forms; claimant participation SHALL NOT substitute for those checks.
  Existing enclosing-package, literal-reader,
  declared-scope and unbounded-reader rules continue to select readers. No new hint, wire
  member, reason code or unknown allowance is introduced. An unhosted manifest, a manifest
  outside `testdata`, another source claimant, or a claimant's unobserved directory SHALL
  retain the existing conservative classification. Ordinary `.swift` source files do not
  gain this metadata exception; the existing fixture-only rule still applies where proved.
- **AFP-V0-9311:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4941) The confined Go read-data shortcut SHALL apply only after classification as
  `UNOWNED_DIRTY_PATH`. Read confinement proves readers of data, never the absence of missing
  compiler dependency edges: an unindexed compiled source, including one below `testdata`,
  SHALL retain its source uncertainty and force FULL through the existing consumers. The
  admitted-deletion rules remain separate and unchanged.
- **AFP-V0-9312:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4941) Regression evidence SHALL carry the Swift fixture shape from mbapproved head
  `12b66eb3907ea8da99e51216df9584cd84304bf6` through affected selection, the structural Go
  selector and the session manifest builder. Disk and immutable graphs SHALL agree; the
  manifest fixture SHALL keep its enclosing and literal Go readers and Swift suite, exclude
  an unrelated Go test, and stay NARROWED with uncertainty visible. Omitted compiled Go and
  Swift source controls SHALL force FULL. A replay on the historical tree SHALL retain its
  exact dirty-path scope, counts and limits; it does not establish hidden-package execution
  completeness or authorize a whole-repository gate.

### Located runner locality (V1-4679)

- **AFP-V0-2600:** (accepted under the owner's standing lane auto-accept (2026-10-11); V1-4679) Amending AFP-V0-511 (4): for a plugin that owns no dirty source, has no reached
  unit, reads no arbitrary path and has no changed resolution input, a located
  `AncestorBoundFrontiers` entry MAY be omitted when every unowned path is provably outside
  its hidden runner/build edges. This optional plugin declaration MUST name only fixture-closed reasons whose hidden edges
  bind the plugin's own sources or ancestor configuration, not arbitrary runner assets or
  runtime reads. Build MUST validate the namespace/category grammar and fixture-closed subset;
  malformed declarations fail with `ErrInvalidLanguage`. Without the declaration the existing
  conservative behavior applies. TypeScript declares only unknown test runners,
  whose classification inspects source imports and ancestor manifests/configs. The declaration
  classifies plugin code, is reconstructed on cache reads and does not change the graph digest.
  The site MUST be a source or test path actually owned by
  that plugin; bare, summarized (`+N`) and unresolved sites stay unknown. Each unowned path
  MUST independently satisfy either the existing Go-hosted fixture rule, or be outside the
  site's directory and every ancestor directory, with no modelled read/dependency edge
  reaching the plugin. The latter proof applies only to paths outside `testdata`; unhosted
  fixtures retain their existing uncertainty. A build or CI driver input MUST NOT use this
  proof, even when it is outside the site's ancestors: it can drive every job. Resolution
  inputs, path-open reasons (including arbitrary dynamic loads), reached readers and
  dependents retain the existing frontier rules. One unrelated path MUST NOT invalidate
  another path's fixture proof when each independently meets these conditions.
  `UNOWNED_DIRTY_PATH`, selections, wire members and graph digest are unchanged. A declared
  non-source output remains unowned for this rule, but its plan can be `BOUNDED` when no
  remaining uncertainty bears; missing evidence always retains `UNKNOWN`. Non-goals: closing
  arbitrary dynamic loads, narrowing selected tests, or treating exclusions as authority.
  Acceptance: regressions for sibling data, mixed fixture/data and declared output, plus
  fail-closed controls for CI drivers, ancestor configs, unknown sites, resolution inputs
  and real readers/dependents. Rollback: remove the located-runner proof, restoring AFP-V0-511's
  conservative cascade.

- **AFP-V0-548:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-3414)
  When a `DirtyPaths` Git read ends because the read's own deadline elapsed, the returned error
  MUST carry `cemcode.GitTimeout`, not `cemcode.GitCancelled` or a bare context error. Git's runner
  sees only a done context, so `deadlineCode` maps a cancelled or context-ended read to
  `GitTimeout` when the deadline context reports `DeadlineExceeded`. A caller's cancellation
  without a deadline keeps `GitCancelled`. `ErrStatusUnavailable` still wraps both.

- **AFP-V0-549:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-2728)
  Amended under the owner's standing auto-accept, 2026-11-04, V1-4576, TSP-V0-7318:
  `TestIncrementalSelectionMeetsTheLiveBudget` MUST measure up to three rounds of 32 interleaved
  samples per representative edit, bracketing each selection with calibration probes before and
  after it. It MUST normalize each selection against the mean of the two adjacent probes, stop at the first
  round within the budget, and enforce the round with the lowest normalized p95. A slower Select is over the budget in
  every round and still fails; a transient spike from a concurrent heavy.sh run does not. The
  budget, the probe and the reference ratio are unchanged.

- **AFP-V0-550:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-3688)
  For each selected Go unit with a dirty `_test.go` file that adds, removes or changes a
  `TestMain` between the base (or HEAD when no base is given) and the tree, `corvint affected`
  MUST add a `whole_packages` entry `{unit, path, reason}` stating that TestMain wraps every test
  of the package. A test file that cannot be read or parsed on either side keeps its unit whole
  with that reason. The plan's selection is unchanged; the entry replaces a hand-written
  `HEAVY_WHOLE_REASON`. The compact form names the same entries.

- **AFP-V0-551:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4173,
  V1-3392) The Go plugin's path-literal reads MUST honour the ASD-V0-895 marker
  `//corvint:fixture-path`. A token held only by string literals of a `_test.go` file that start
  or end on a line carrying the marker names no `PATH_LITERAL_READER` read for that file. Any
  unmarked literal in the same file that holds the token keeps the read. A marker in a non-test
  file, or on a line the literal neither starts nor ends on, has no effect. The marker never hides
  an unbounded read: a marked `".."` or a climbing literal still makes the file an
  `UNBOUNDED_READER`. `FilePathTokens`, which `tools/test-read-scopes-check` applies the marker to
  itself, still returns every token. Measured on this lane (build log `2026-11-01-aff-w26`): a
  Makefile-only edit selects 58 units, down from 60 (`internal/liveverify/affected/cfamily` and
  `tools/ci-forward-row` leave). A Makefile plus `.gitignore` edit selects 77, down from 79. Every
  unit that remains names its witness and cause, for example the `".."` root readers of
  `internal/liveverify/affected/golang` and `tools/test-read-scopes-check`.

- **AFP-V0-552:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-3322)
  A differential test MUST compare the Python adapter's `scanImports` with the imports that
  Python's own `ast` finds, over a corpus of tricky inputs: f-strings, t-strings, bytes and raw
  prefixes, nested and triple quotes, escapes, line continuations, compound bodies and semicolon
  chains. Every import `ast` finds must either be read with the same module and relative level,
  or the file must raise a frontier. A silent miss fails the test. An input the installed
  `python3` rejects fails the test, unless the corpus lists it as needing a newer Python. The test
  skips without `python3`. On this lane's corpus there are no silent misses. Three imports that
  follow a closing multi-line triple-quoted string are missed but covered by
  `python:conditional-import`. They are logged and reported as an over-wide frontier, not fixed.

- **AFP-V0-553:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4170)
  The shell plugin MUST link a script that a file runs through a variable in three more forms: a
  default that names the script's own directory (`heavy=${H-$(dirname "$0")/heavy.sh}`), a
  `${NAME:+word}` or `${NAME+word}` command word, whose values are empty or the word's first
  field, and a `sh -c` or `bash -c` command string held in a variable, which is parsed once for
  each value the file gives it. Any other `$(...)` part stays unknown, so it never reads as a
  literal path. Each form only adds edges. With it, `script/analyzer-schema_test.sh` and
  `script/codex-review_test.sh` inherited `shell:dynamic-source` from `script/heavy.sh` until AFP-V0-3341 bounded its
  host-only source, as the historical `.corvint/unbounded-readers.json` recorded; that inheritance no longer holds.

- **AFP-V0-830:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-3509,
  amending `AFP-V0-160` (6) and `AFP-V0-465`) This repository's `.corvint/documentation-paths.json`
  MUST also declare `integrations/README.md` and every tracked `integrations/HOST/README.md` one
  directory down, and `script/gen-documentation-paths.sh` MUST generate them, so `--check` keeps
  the list current. A host README describes a host package: no build or test reads it except by a
  path literal or its enclosing directory, which `AFP-V0-160` (3) keeps selecting, and a package
  `files` list ships it without running it. A README-only edit is then `DECLARED_DOCUMENTATION`,
  not `UNOWNED_DIRTY_PATH`, and admits no language plugin. Target, measured on this repository
  with `affected --path integrations/opencode/README.md`: no `UNOWNED_DIRTY_PATH` entry and no
  frontier of a plugin that neither owns, reads nor reaches the path (cfamily, dotnet and the
  others; 76 entries before), with `internal/opencodequalification`, which hashes that README,
  still selected. The TypeScript tests that name `README.md` stay selected as path-literal
  readers, so that plugin still takes part and keeps its own entries under `AFP-V0-511` (3).
  Non-goal: any other file under `integrations/`, which stays a source or unowned path, and the
  TypeScript literal rule itself.

- **AFP-V0-831:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-3509,
  V1-4258; amending the `AFP-V0-551` non-goal) The dependent nested-module reader
  (`AFP-V0-582`, `nested.go`) MUST honour the `//corvint:fixture-path` marker as the package reader
  does: a token only marked literals of the module's `_test.go` files hold is no path token of the
  module's unit. The token still adds its import edge, and a marked literal still counts toward
  the module's unbounded-read reasons. Motivation: `tools/local-authority`'s
  `codec_package_test.go` builds a Git tree object whose entry is named `README.md`; the bare token
  made that module a reader of every `README.md` and brought `go:nested-module-frontier` into a
  host README plan. Target: an `integrations/claude-code/README.md` edit beside a Go change adds no
  unknown entry to the Go change's own plan (`AFP-V0-830`).

- **AFP-V0-832:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4259,
  amending `AFP-V0-094`) `affected --path` MUST NOT refuse a dirty worktree whose every dirty path
  is a declared documentation path (`AFP-V0-160`, read from the worktree's own
  `.corvint/documentation-paths.json`, which must itself be clean) that no unit of the built graph
  owns: no plugin reads such a file as source, so the graph and the plan are HEAD's, and the
  receipt is byte-identical to the one a clean worktree gives. Any other dirty path, an unreadable
  declaration, or a dirty path a unit owns keeps the `unsupported-affected-mixed-worktree`
  refusal; `--require-clean` is unchanged. Motivation: a lane's untracked build-log entry made
  every `--path` probe refuse until the entry was committed. Non-goal: tolerating any other
  untracked file.

- **AFP-V0-2200:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4409, V1-4362) The Go plugin SHALL record a unit's import-graph reads. A file of the unit
  that calls `exec.Command` or `exec.CommandContext` (through an unshadowed `os/exec` import) with
  the command literal `"go"` and the first argument literal `"list"` makes the unit an
  import-graph reader. The arguments are the call's own, or a local `[]string` variable that is
  only declared by a composite literal, extended by `name = append(name, ...)` and passed as the
  call's variadic argument. The call is *proven* when every flag is `-deps`, `-e`, `-f TEMPLATE`
  or `-f=TEMPLATE` with a literal template whose field references are only `ImportPath`,
  `Imports`, `Deps`, `Name`, `Standard` or `DepOnly` and which holds no bare dot (`{{.}}`) and no
  variable (`$`), and every other argument is a package pattern: a literal, or a `+`
  concatenation whose first operand is a literal or a file constant that does not start with `-`.
  The outermost function holding the call must also assign no `Args` field, assign an `Env`
  field only `append(os.Environ(), ...)` or `[]string{...}` of string literals none of which sets
  `GOFLAGS` or `GOENV`. At every environment proof site, the `Environ` receiver SHALL
  resolve to an unshadowed standard `os` import (including an explicit alias), not merely
  have the spelling `os`; unknown receivers and environment forms leave the call unproven.
  It must also make every other `os/exec` call with string-literal arguments only, so
  no listed name feeds another command; the call, its command, its output and every value derived
  from them must stay in that function: none is returned, sent on a channel, stored anywhere but a
  local of the function, or passed to a call other than a builtin or conversion, a function of a
  standard-library import, or a method of a derived value or of a `*testing.T`, `*testing.B`,
  `*testing.F` or `testing.TB` parameter of a function enclosing the call, so no helper or caller
  can build or run what it lists; and no file of the unit may name `GOFLAGS` or `GOENV`.
  Every builtin or predeclared conversion used by these proofs SHALL have unshadowed identity:
  conservatively, any declaration or import shadowing a predeclared name anywhere in the unit,
  a dot import, or an unreadable/unparseable file leaves every listing unproven.
  Each literal pattern of a proven call names the directory it
  resolves to as `commandDirectory` resolves a command literal (AFP-V0-402); a pattern with
  `...`, the `all` pattern, a computed pattern or a directory that holds no observed package
  makes the unit a reader of the whole module (`Unit.ImportGraphReadsAll`), and `std` and `cmd`
  name nothing. A literal that is only an argument of a proven call SHALL add no command edge
  (AFP-V0-037): it lists an import graph and runs no binary. A `go list` call that is not proven
  makes the unit a reader of the whole module and keeps its literals as ordinary uses, so their
  command edges stay. The targets are `Unit.ImportGraphReads` (unit ids), part of the graph
  digest and the graph cache entry when present.

- **AFP-V0-2201:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4409, V1-4362) A plan SHALL select an import-graph reader with the witness
  `IMPORT_GRAPH_READER` exactly when the change can alter the import graph it lists: the module's
  import graph changed (AFP-V0-2202), or the reader reads the whole module and some import set
  changed, or a unit it names depends, through import edges, on a unit whose import set changed
  (the changed unit itself included). The witness chain runs from the changed unit through its
  importers to the listed unit, then the reader; a module-wide change names the reader alone with
  the module file as its dirty path. Like a binary-exec runner it is selected one edge past what
  it reads and the traversal does not continue from it (a terminal selection, AFP-V0-560), and
  additive narrowing (ADN-V0-003) prunes no edge of the closure. A body-only edit changes no
  import set and selects no reader through this edge; an edge the unit also holds (an import, a
  command edge, a path literal, a declared read scope, an unbounded read) selects it as before.

- **AFP-V0-2202:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4409) `corvint affected`, `corvint test` and a review's snapshot plan SHALL compare, when the
  graph holds an import-graph reader and a dirty path is a `.go` file the go tool may build or a
  module file, each such directory's package header at the commit the change is measured from
  with the observed tree: for every `.go` file of the directory, test files included, its name,
  its `//go:build` and `// +build` lines, its `//go:embed` lines, its package clause and its
  sorted import paths. A dirty data file present on one side only below a Go unit that embeds
  changes that unit's import set as well, since `go list` fails on an embed pattern that matches
  nothing (the unknown comparison counts every dirty data file below an embedding unit). A
  directory whose header differs, or cannot be read or parsed on either side, changed its unit's
  import set; a changed directory that holds no unit of the graph (a removed package), a dirty
  `go.mod`, `go.sum`, `go.work`, `go.work.sum` or `vendor/modules.txt` changes the module's import
  graph. A path under `testdata` is no package file. (selbatch fix round 1, 2026-11-06,
  AZU-V0-005) A `.go` path below a directory whose name starts with `_` or `.`, which `./...`
  skips but an import still builds and the Go plugin indexes, SHALL be a package file in both
  the comparison and the assumption below, unless no unit owns it and the repository declares it
  non-source output (AZU-V0-9921) or it lies below `.git`, `.hg` or `.svn`, so an import change in
  an indexed hidden package selects the readers that list an importer of it. Unconstrained test files
  fold into their package's test import sets (AFP-V0-9010). Without the comparison (a `--path` plan, an unreadable base, a caller of `affected.Select`
  that supplies none; library planners that measure from a base supply it, AFP-V0-9011) the selector SHALL assume every dirty `.go` file of a Go unit changes its
  unit's import set and every unowned one, or a module file, changes the module's, so no reader is
  lost. Measured (build-log entry `2026-11-03-selprec-selection-precision`): deleting
  `cmd/corvint-lsp/swift_impact.go`, an import-set change in a binary that
  `internal/swiftimpact`'s `TestNGIV0988TasksClosureExcludesPlannerAndImpactBinariesLinkReader` (since V1-5071 in `internal/closureguard`)
  names only by a computed string, selected 57 units without that package before (its test fails
  on the change) and selects it now, 58 units.

- **AFP-V0-2203:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4173; amending `AFP-V0-072` (1) and (2) and V1-0290 for Go units; round 8) A Go unit's path
  literal SHALL NOT be narrowed by placement: outside the CEM sidecar and sealed-CEM paths, every
  token of a Go unit, anchored, climbing, lone or multi-component, SHALL name a dirty path by the
  component-run relation at any depth, so a lone token also names a directory component, not only
  the file name, and a unit that a token names this way is a `PATH_LITERAL_READER`. Placement may
  drop a reader only when every root a token can be joined to is a literal or proven-bounded
  repository-relative root, and no such proof is sound for Go source: a root can come from
  `os.Getenv`, a flag, a variable, a helper in another package, a changed working directory or a
  walked directory (`filepath.WalkDir(os.Getenv("FIXTURES") + "/repo", ...)` with `FIXTURES` set
  to `app/x` reads every file below `app/x/repo`), and no literal of the unit spells it. A Go unit
  therefore keeps every reader its tokens name; only a non-Go unit whose plugin certifies its
  roots (`Unit.PlacesFileNames`, AFP-V0-400) keeps the AFP-V0-072 placement test, the CEM rules
  (V1-0230, AFP-V0-931) are unchanged, and a declared read scope still bounds a unit. Rounds 6
  and 7 retained multi-component and file-name runs of a runtime-rooted token; round 8 closes the
  class by retaining every run. Amended by lane affprec2 (V1-5201, 2026-11-09): one root is
  proven to hold no checkout file, a test-scoped temporary directory, so `AFP-V0-9810` in
  `affected-reader-precision-v0.md` leaves out of a unit's tokens a literal joined only to
  `t.TempDir()` or a once-bound local variable rooted there, within one file;
  every other root keeps this rule. The PR 86 measurement of the withdrawn placement (24 Go readers of
  `internal/jslinecov/testdata/repo/lib.js` became 6) no longer holds: those 24 readers are
  selected again, as before this lane.

- **AFP-V0-2204:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4173) The shell plugin SHALL add no path token for a literal path that follows the
  expansion of a temp root: a variable assigned exactly once in the file, whose every other
  occurrence is an expansion that cannot assign or text joined to a `/`, `.` or `-`, and whose
  value is one `$(mktemp -d ...)` substitution or another temp root followed only by a literal
  path without `..` (`repo="$tmp/repo"`). The assignment is a command of its own at the file's
  top level, not after `&&` or `||` and not in a pipeline or the background, carries no
  redirection (round 7: a redirection that fails, `3>&9` in dash, skips the assignment and leaves
  an inherited value in place), and no expansion of the name precedes it, so no value from the
  environment stands in. A file that defines or aliases
  `mktemp` has no temp root, nor does one that can fill a directory with repository files no token
  names: a recursive (`r`, `R` or `a` anywhere in a short option group, as in `cp -rf`), archive
  or `--parents` `cp`, `rsync`, `tar`, `cpio`, `pax`, `unzip`,
  `ditto`, `ln`, `mv`, `xargs`, or a `git` `clone`, `worktree`, `archive`, `checkout-index` or
  `--work-tree`. One that assigns `PATH` before the variable must call `command -p mktemp`. A temp
  root's directory is new when created, so a path below it is what the script itself put there;
  a single file it copies there is read through the copy's source path, which keeps its token. A
  path with `..` after the root keeps its tokens. Measured with the by-path probe below: the shell
  path-literal readers of `internal/jslinecov/testdata/repo/lib.js` fall from 28 to 23; the rest
  copy trees, assign the name more than once or assign it in a function.

- **AFP-V0-2205:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4278; amending `NSA-V0-006`) The shell plugin SHALL own each file directly under a top-level
  `bin/`, `script/` or `scripts/` directory whose name has no dot, and SHALL build a unit for one
  whose first line is a shebang running `sh`, `bash`, `dash`, `zsh` or `ksh`, directly or through
  `env`. The unit is modelled as any shell file (links, sources, foreign-invocation frontier,
  unbounded reasons), so a caller that runs it by path links to it. An owned file with another
  interpreter gets no unit, so an edit to it is `UNINDEXED_SOURCE_PATH`. Measured: an edit to
  `script/release-checklist` drops from 75 unknown entries (74 `LANGUAGE_FRONTIER` and the
  `UNOWNED_DIRTY_PATH`) to 2 (`shell:foreign-invocation-unmodelled` and the honest
  `NO_SELECTABLE_TEST`: its test copies it into a temporary repository), with 51 units selected.

- **AFP-V0-2206:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-3864) A plan SHALL name, in `plan.deleted` in `plan.dirty` order, each dirty path that is
  absent from the tree the graph was observed from (`Lstat` reports it missing): a file the
  change deletes or renames away, including a path whose ancestor is now a file. The member is
  omitted when no dirty path is absent, in a sparse checkout, where an absent path may lie outside
  the cone (AFP-V0-821), and in a `--path` plan, whose paths are probes rather than changes; the
  compact form carries the same list. Selection is unchanged.
- **AFP-V0-2480:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-2662, V1-1184; the second profile added by V1-4685, 2026-11-16) A repository MAY declare
  test ownership in `.corvint/test-selection.json`, a closed JSON object of at most 64 KiB whose
  profile is `corvint-test-selection/0` or `corvint-test-selection/2`, with an optional `owners`
  list, an optional `mustRun` list and, under `corvint-test-selection/2` only, an optional
  `treeReaders` list (AZU-V0-8921). An owner is `{"paths": PATTERN, "tests": [TEST,
  ...]}` with 1 to 16 tests; a must-run entry is `{"tests": TEST, "reason": TEXT}`. There are at
  most 256 owners and 256 must-run entries; owners are strictly ascending by `paths`, each owner's
  tests strictly ascending, and must-run entries strictly ascending by `tests`. A TEST is a
  repository-relative test file, or a directory when it ends in `/`, in the AFP-V0-160 entry
  grammar, never `.corvint` or under it; a reason is 1 to 200 bytes of printable UTF-8 without a
  control character. The declaration is project-owned authority (`AGENTS.md` invariant 3) that
  only adds selections: it never removes a unit, never narrows any other rule, and changes no
  unknown except as AFP-V0-2482 states. A declaration that is unreadable, not a regular file,
  oversized or invalid in any member refuses the graph build, naming the declaration and the
  member. Its entries are part of the graph digest only when present, so graphs without it keep
  their digest, and of the graph cache entry. When the declaration itself is a dirty path no unit
  names, it is a `CORVINT_DECLARATION` (AFP-V0-443).
  The two profiles differ in `treeReaders` and in nothing else. A `corvint-test-selection/2` file
  without `treeReaders` declares what the `corvint-test-selection/0` file with the same owners
  and must-run entries declares, to the same graph digest. What each reader does with the other
  profile's file:
  - A reader that knows `corvint-test-selection/2` (this requirement as amended) SHALL read a
    `corvint-test-selection/0` file exactly as a reader that knows only that profile reads it.
    It SHALL refuse a `corvint-test-selection/0` file that carries `treeReaders`, even an empty
    list, saying that the member needs `corvint-test-selection/2`.
  - A reader that knows only `corvint-test-selection/0` (every planner built before the second
    profile) refuses every `corvint-test-selection/2` file: one with `treeReaders` by its
    unknown member, one without by its profile. `corvint affected` then exits 2 with
    `unsupported-affected-graph`, so that planner never plans a tree as if its declaration named
    no whole-tree reader.
  - Either reader refuses any other profile; the reader of both names both in the refusal.
  A project therefore moves its file to `corvint-test-selection/2` only when it declares tree
  readers, and only once every planner that reads the tree, a pinned CI planner included, reads
  that profile. This is a change by addition under CMP-V1-004: no `corvint-test-selection/0`
  file changes its meaning, and CMP-V1-006 holds because no label is renamed. The value skips
  `/1`, the version of the runner's selection expectation (TRE-V0-021), a different object.
- **AFP-V0-2481:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-2662) An owner's PATTERN is at most 256 bytes of `/`-separated segments, with no leading or
  trailing `/` and no empty, `.` or `..` segment. A segment that is exactly `**` matches zero or
  more whole path segments, and at most four segments are `**`. In any other segment `*` matches
  any run of characters other than `/` and `?` one such character; `[`, `]`, `{`, `}` and `\`
  are refused, so no character class, alternation or escape exists. A pattern matches a dirty
  path when it matches the whole repository-relative path, case-sensitively. No pattern matches a
  path that is `.git` or `.corvint` or lies under either, whatever its segments.
- **AFP-V0-2482:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-2662) For each dirty path an owner's pattern matches, every unit holding a test file equal
  to or under one of that owner's tests MUST be selected. A unit not already reached gets the
  terminal witness `DECLARED_TEST_OWNER`: the first such dirty path in plan order, `via` the unit
  alone, and `glob` the pattern. Like a declared read scope (AFP-V0-023) it is not traversed. The
  plan then removes each `UNOWNED_DIRTY_PATH` unknown whose path an owner pattern matches and
  whose owner resolves to at least one unit. It lists those paths, in plan order, as one
  `nonSource` group of class `DECLARED_TEST_OWNER` with a stated reason, after the
  `DECLARED_RUNTIME_READERS` groups and before `CORVINT_DECLARATION`. The reader rules have
  already selected every unit that names such a path, and the declaration states that its owners
  are the tests that exercise it. An `UNINDEXED_SOURCE_PATH` (a path a plugin claims as source),
  a `LANGUAGE_FRONTIER` entry and every other unknown are never removed (AFP-V0-2488).
- **AFP-V0-2483:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-2662, V1-1184) A declared TEST that holds no test file of any unit contradicts the observed
  graph. In a graph built from every plugin, such an owner test or must-run entry refuses the
  graph build fail-closed, naming the declaration and the entry, so a stale mapping can never
  turn an unowned path into a selection of nothing. A partial graph, built from a subset of the
  plugins (AFP-V0-819), cannot tell a stale entry from one an absent plugin observes. It skips
  that entry instead. An owner left with no resolving test keeps its unknown entries.
- **AFP-V0-2484:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-1184) When a plan has at least one dirty path, every unit holding a test file equal to or
  under a must-run entry's TEST MUST be selected, whatever else the plan decides. No exclusion
  basis removes it: not `NO_DEPENDENCY_PATH_TO_DIRTY_UNIT`, an additive narrowing
  (`goAdditiveExcluded`, ADN-V0-005), a documentation-only or other non-source classification, or
  a frontier left out (AFP-V0-560). A unit nothing else reaches gets the witness `MUST_RUN`, with
  the first dirty path and `via` the unit alone. A unit something else reaches keeps that witness.
  The plan names each must-run unit in a `mustRun` member, sorted by unit id and then TEST, with
  `unitId`, `tests` (the entry) and `reason`. The member is omitted when there is none, and the
  compact form carries the same list. The step runs after the frontier and unknown steps and is
  not part of the reached universe (`ReachedUnitIDs`), so a must-run unit adds no unknown, never
  changes `scope`, and never counts as reached by the change. A plan with no dirty path selects
  nothing.
- **AFP-V0-2485:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-1184, V1-2662) The `DECLARED_TEST_OWNER` and `MUST_RUN` witnesses rank in tier 0
  (AFP-V0-162). `corvint test` MUST run a Go unit named in `plan.mustRun` or
  `plan.declaredOwners` whole, never as a STR-V0-063 or TSP-V0-006 slice. Its slice reason is
  `whole: MUST_RUN (REASON)`, or `whole: DECLARED_TEST_OWNER via PATH` for an owner-selected unit. The CI selector
  (`internal/gateselect`) and `corvint test` start from the plan's Go packages, so both run every
  must-run and owner selection.
- **AFP-V0-2486:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-1184) Under `--selection-profile e2e-safe`, an inventory test whose file a unit in
  `plan.mustRun` owns MUST be selected with the reason `declared-must-run`, an additive value of
  the AFU-V1-019 `reasons` list, so no exclusion proof can omit it. Such a unit puts no path into
  the obligation closure through its must-run selection alone, so a must-run test is never
  labelled `static-reach` and selects no linked test by itself. The `strict` and `coverage`
  profiles are unchanged (AFU-V1-024).
- **AFP-V0-2487:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-1189; amended under the owner's standing auto-accept, 2026-11-04, V1-4472,
  TSP-V0-7305; amended under the owner's standing auto-accept, 2026-11-05, self-review repair;
  receipt names amended by owner acceptance 2026-12-22) `corvint affected --fail-fast-order` MUST add an `order` member to the compact plan.
  `order.key` is `["recent-local-failure", "plan-order"]`. `order.units` lists every
  `plan.selected` unit once, as `{unitId, recentFailure, planIndex}`: units with a recent local
  failure first, each group in `plan.selected` order. That order is already AFP-V0-007's: via
  length, then proximity, then unit id. `order.failures` names the evidence. Its `receipts` list
  holds each `corvint test` receipt read from `<git-dir>/corvint/test-run.json`,
  `test-run.<n>.json`, `test-run.<runner>.json` and `test-run.<runner>.<n>.json` (GHA-V1-005; a
  word that is no known runner or language is not a receipt name), at most 64: probe the newest 64 mtime-ordered candidates (ties by name),
  plus the unsharded `test-run.json` when outside that prefix. Retain the newest 64 of that pool
  by valid RFC3339Nano `completedAt` from bounded 64 KiB headers, with mtime fallback and name
  as tie breaker. List retained receipts in name order. At most 65 headers are probed; no
  completion-time recency is claimed for older shards outside the pool. Metadata Info
  failures MUST be disclosed in `order.failures.detail` even outside the retained 64 and make
  no recency claim; they set the aggregate state to `UNREADABLE`. Each retained receipt is
  read by the STR-V0-010 strict reader. Each entry has the
  `path` relative to the Git directory, `state` `OBSERVED` or `UNREADABLE` (with `detail`), and
  for an observed receipt its `sha256`, `revision` and `failed` (units with a `FAIL`,
  `BUILD_FAILED` or `TIMED_OUT` outcome, sorted). `order.failures.state` is `OBSERVED` when a
  canonical receipt was observed and no candidate metadata failed. It is `UNREADABLE` with a
  `detail` when `<git-dir>/corvint` exists but cannot be listed (no receipts), or when candidate
  metadata fails (other observed receipts remain). It is `NOT_OBSERVED` otherwise, including
  an absent directory. The order only reorders: `plan.selected`, the
  tiers and every other member are byte-identical with and without the flag. Without the flag
  nothing is read. The flag is refused with `--full`, `--summary`, `--by-path`,
  `--format text` and `--playwright-config`, whose documents carry no compact plan member.
- **AFP-V0-2488:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-2662) An owner declaration only adds. A dirty path in the `DECLARED_TEST_OWNER` group still
  counts as a path no plugin owns for the frontier rules: it raises every non-participating
  plugin's frontier entries as AFP-V0-511 raises them for an unowned path, and it turns the
  AFP-V0-560 terminal rule off, so no plugin's frontier moves to `frontierExcluded` because of
  the declaration. Every `LANGUAGE_FRONTIER` entry a plan holds without the declaration it also
  holds with it, and so does its `UNKNOWN` scope when a frontier bears; the declaration removes
  only the `UNOWNED_DIRTY_PATH` entry AFP-V0-2482 names.
- **AFP-V0-2489:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-2662, V1-1184) The plan and its compact form name, in a `declaredOwners` member, every
  unit an owner pattern selects for the plan's dirty paths, whatever witness reached it first:
  `{unitId, paths, dirtyPath}` with the pattern and the first dirty path in plan order it
  matches, once per unit and pattern, sorted by unit id and then pattern. The member is omitted
  when no owner pattern matches a dirty path. Selection, scope and unknowns are unchanged. The
  AFP-V0-162 tiers rank in tier 0 every unit the plan names in `mustRun` or `declaredOwners`,
  whatever its first witness. Only that witness decides whether the unit raises a parent
  neighbourhood: a declared unit reached by its own source raises one as before, and one reached
  only as a declared or must-run unit raises none.

### Owner rows name the tests that exercise the owned paths (V1-5199)

Human-owned intent (test-selection audit 2026-11-09, lane e2ejoin): this repository's
`.corvint/test-selection.json` held 186 owner rows, 185 of which named only the ownership audit
test, `extensions/vscode/**` among them, so a change under such a pattern "owned" the audit alone
while the tests that live beside the owned paths were reached only through a driver target or not
at all. An owner row is the project's statement of which tests exercise the owned paths; a row that
names some other test in their place hides them behind the declaration. Experimental under the
owner's standing lane auto-accept (2026-10-11).

- **AFP-V0-10329:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-5199) Amending AFP-V0-2482: an owner whose pattern matches a test file some unit of the graph
  holds covers an exercised path, and that unit is an owner unit of the pattern whether or not the
  row names one of its tests. For each dirty path the pattern matches, the plan selects it as it
  selects the named tests (witness `DECLARED_TEST_OWNER`, `glob` the pattern; `declaredOwners`
  lists it), so a row that names only some other test in their place, such as this repository's
  ownership audit test, cannot narrow the exercising tests away, and a declaration committed before
  this rule still plans (the AZU-V0-009 replay reads exact historical trees). A test file with a
  `testdata`, `fixture` or `fixtures` directory segment is fixture data of the test that reads the
  tree (the AFP-V0-2440 `testdata` convention and this repository's non-Go fixture trees), not a
  test of the repository, and never makes a path exercised: a plugin lists it as a unit's test, but
  no runner of the repository exercises the owned paths through it. The rule only adds owner units;
  it changes no witness of a unit reached otherwise and removes no unknown. This repository's rows
  then name the tests the planner selects anyway, and
  `TestRepositoryOwnerRowsNameExercisingTests_AFPV010329` refuses a row that names only the
  ownership audit test while a tracked test file outside a fixture tree matches its pattern
  (test-file suffixes over the tracked listing; nested Go modules excluded, because CI runs their
  suites outside selection, AFP-V0-2742): a row whose pattern matches no such file keeps naming the
  audit test, which claims the paths for AZU-V0-002, and the absence of an exercising test is its
  justification. Rejected alternatives: refusing the graph build for such a row, because the replay
  and every plan over an older tree then refuse, and the planner can select the tests instead; a
  `reason` member on owner rows, because a new member of a closed position fails
  `tools/declaration-compat-check` until the CI planner pin advances, and 185 identical reasons
  would state less than the check does. Non-goals: inferring which tests exercise a path from
  anything but the test files the pattern matches; deciding whether a plugin's unit is runnable
  here. Rollback: remove `exercisingUnits`, `fixtureTest` and the repository test; the owner rows
  that now name their tests stay valid under AFP-V0-2482 and keep selecting them.

- **AFP-V0-2440:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4446)
  A plugin's claim on a dirty path no unit lists SHALL be a fixture-only claim, not a source claim,
  when the plugin is not Go, the path lies below a `testdata` directory a Go unit hosts (the
  AFP-V0-446 hosting rule, outermost `testdata` component) and the plugin lists no path below that
  directory. A path whose every claim is fixture-only SHALL be `UNOWNED_DIRTY_PATH`, never
  `UNINDEXED_SOURCE_PATH`, with the hint `claimed only as fixture data by <plugins>: the path lies
  below <directory>, a testdata directory a Go unit hosts, below which that plugin lists no path
  (AFP-V0-2440)`. The path keeps its claimants for every frontier rule: it is not an unowned path
  for AFP-V0-511 or the AFP-V0-560 terminal rule, so other plugins' frontiers are not raised for it
  (a claimed path raises its claimants' whole frontiers instead). A claim by the
  Go plugin, a path outside `testdata`, an unhosted directory, and a plugin that lists a path below
  the directory keep `UNINDEXED_SOURCE_PATH`. Motivation: the Ruby plugin drops `testdata` files in
  a Go-module root (RUBY-AFFECTED-V0-041) but still claims `*.rb`, so PR 85's new package's Ruby
  fixtures made the CI selector fall back to every shard (run 41714153849). The Go toolchain builds
  nothing below `testdata`; the hosting package's tests read the files as bytes, which the CI
  selector's rules (b) to (d) attribute to Go packages as they do for an unowned path.
- **AFP-V0-2540:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4532)
  When `unbounded-readers-check` reports a package unrecorded and HEAD's committed
  `.corvint/test-read-scopes.json` declares it while the working tree's copy does not, the report
  SHALL add a `likely cause` line naming the removed declaration and both repairs: restore the
  entry, or record the package. Other unrecorded packages keep the existing report, and without
  Git, a commit or a readable committed declaration no line is added. Motivation: the refusal named
  only the unbounded-readers record, so a lane that dropped a declaration edited the wrong file.
- **AFP-V0-2541:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4532)
  `test-read-scopes-check` SHALL fail for each package that HEAD's committed declaration lists and
  the working tree's copy does not, when the package's Go tests are now unbounded readers and
  `units` of `.corvint/unbounded-readers.json` does not list it. The failure names the package, both
  files and both repairs, citing AFP-V0-025, whose ratchet compares sets. A listed package, a
  package no commit declares, and an unreadable record (left to `unbounded-readers-check`) are not
  reported.
- **AFP-V0-2542:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4512)
  AFP-V0-012 rule (d) SHALL NOT make a Go test file an unbounded reader for a relative package
  pattern, `"./..."` or `"./NAME/..."` whose components are plain names, when the pattern's subtree,
  resolved against the test's package directory, holds no other directory with a Go file outside
  `testdata` and no nested `go.mod`. Such a pattern reaches no more than `"."`, which rule (d)
  already accepts. The planner's Go plugin and the CI selector (`internal/gateselect`) SHALL apply
  the same rule and agree on every fixture case. A subtree with another package or a nested module,
  an import-path pattern, a component that is empty, `.`, `..` or holds `...`, and any non-test file
  keep rule (d). The exemption SHALL hold only while no Go file of the package moves the working
  directory: a `Dir` assigned or keyed to anything but the literal `"."` or `""`, a `Chdir` or
  `Fchdir` identifier, or a string literal with a `cd` or `pushd` word or a `-C` or `--chdir`
  option keeps rule (d) for every such pattern in the package, as when a test finds the
  repository root through `runtime.Caller`, sets `cmd.Dir` there and runs `go build ./...`.
  Motivation: a leaf package whose test passed `./...` to a Go command was selected on every
  change, though the pattern reaches nothing outside the package directory.

- **AFP-V0-2400:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-3489) A repository MAY declare, in `.corvint/shell-test-inputs.json` (the closed object
  `{"profile":"corvint-shell-test-inputs/0","tests":{TEST:{"inputs":[ENTRY...],"reason":R}}}`,
  at most 64 KiB, 1 to 64 tests, 1 to 64 sorted unique inputs each, a printable reason of at most
  512 bytes), the paths a shell test reads by a word the shell plugin does not resolve as a path. An
  `ENTRY` is a repository file, a directory ending in `/` (AFP-V0-023 grammar, never `.git`), or
  such a directory followed by one last component holding a `path.Match` wildcard
  (`script/*.sh`). Each input SHALL join the declared test unit's path globs anchored at the root
  (`/Makefile`, `/integrations`, `/script/*.sh`), so a dirty path it holds selects the test with a
  `PATH_GLOB_READER` witness naming that glob (AFP-V0-401). The declaration only adds: the unit
  keeps every literal, edge and unbounded read the plugin observed. A declaration that is
  unreadable or invalid adds nothing and names the plugin frontier `shell:test-inputs-invalid`; an
  entry naming no observed shell test (a unit with one test file and no source) adds nothing and
  names `shell:test-inputs-invalid:TEST is not an observed shell test`. Because the plugin reads
  the declaration when the graph is built, a plan whose dirty paths hold
  `.corvint/shell-test-inputs.json`, a deletion included, SHALL be UNKNOWN with the
  `LANGUAGE_FRONTIER` detail `shell:test-inputs-changed` (review round d), so an edit that drops an
  input together with a change that input covered never narrows a selection, and
  `tools/shell-test-select` runs every step. The repository declares
  `script/no-python-runtime-dependency_test.sh` (it prints the bare word `Makefile` and lists
  `script/*.sh` and `integrations/` with `find`).
- **AFP-V0-2401:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-3489) `tools/shell-test-select --plan PLAN [--makefile Makefile]` SHALL print, one per line,
  the `shell-test` prerequisites whose recipe runs a `script/*_test.*` file the plan selects as a
  unit, and every prerequisite whose recipe names no such file. It SHALL print every prerequisite,
  with `shell-test-select: FULL N of N steps: REASON` on stderr, when the plan is unreadable or not
  a successful `affected-plan/1`, omits or nulls any of the `dirty`, `selected` or `unknown`
  arrays, contains a malformed member, names `Makefile` as dirty, or carries an unknown other than a
  `LANGUAGE_FRONTIER` `gateselect.AllowedUnknown` admits, a `NO_SELECTABLE_TEST` or a well-formed
  `UNSELECTED_BINARY_CONSUMER`; an `UNOWNED_DIRTY_PATH` and every `shell:` frontier but
  `shell:foreign-invocation-unmodelled` (an invalid or changed shell declaration can hide a shell
  test's edge or input) run every step. Each dirty path MUST be a nonempty relative slash path
  with no dot or parent element, backslash, whitespace or control character; each selected entry
  MUST have a `unitId` comprising a lowercase language token (`[a-z][a-z0-9-]*`), a colon and
  such a path (the root `.` is admitted). Each unknown MUST have nonempty `reason` and `detail`
  strings. Missing, null or wrongly typed members SHALL take FULL; complete empty arrays are
  valid. The FULL reasons SHALL name incomplete arrays (`the plan is incomplete: dirty, selected
  and unknown must be arrays`), a malformed dirty path (`the plan has a malformed dirty path`),
  incomplete unknown entries (`the plan has an incomplete unknown entry`), or invalid selected
  IDs (`the plan has a missing or malformed selected unitId`), as applicable. It SHALL print
  `shell-test-select: NARROWED K of N steps` otherwise, and name each selected shell test no step
  runs (`selected PATH is no shell-test step; run it by its own driver`). `make shell-test-affected
  BASE=SHA` SHALL build `corvint` and the tool from the checkout, plan with `corvint affected
  --base`, and run the printed steps with `--keep-going`; a failed plan runs every step.
- **AFP-V0-2402:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4363; amends STR-V0-061 and STR-V0-002) The AFP-V0-012 attribution `corvint test` computes
  SHALL still decide `FALLBACK` and `NOTHING`, but a `run` verdict SHALL run exactly the plan's
  own Go selection (`provider.go.packages`), so `corvint test` and `corvint affected` select the
  same Go packages. The attribution's rule (a) to (c) lines add packages the plan's reviewed
  narrowings exclude (the lone-component and directory-resolved literal rules of AFP-V0-021 and
  AFP-V0-072, namer edges from any path token naming a package directory) and no longer enter the
  run set or the manifest. A `run` verdict over a plan that selects no Go package SHALL be
  `NOTHING the plan selects no Go package; the AFP-V0-012 attribution names only packages the
  plan's rules exclude (AFP-V0-2402)`. The CI PR tier's deciding selector (`gateselect.Select`) is
  unchanged, so CI's executed set keeps the attribution.
- **AFP-V0-2403:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4363) `tools/selection-baseline` SHALL compare, for every replayed change whose `corvint
  test --dry-run` manifest is `NARROWED`, the manifest's Go units (`go:` units, nested-module units
  excepted) with the plan's selected units and the change's failing packages, recording
  `testExtra` (run but not selected), `testOmitted` (a root Go package the plan selects, a `go:`
  unit, that the manifest does not run; review round e P2) and `testMisses` (failing but not run)
  per change and in the summary, and `make selection-baseline-check` SHALL fail when any change has
  a `testExtra` or `testOmitted` entry, whether or not the change records a failing package, or
  the `testMisses` total exceeds the floor's `misses`. Only a `FULL` manifest SHALL be exempt
  from the `testOmitted` and `testMisses` comparisons: a `NOTHING` manifest, or one of any other scope, SHALL be
  compared as an empty run set whatever units it lists, so each failing package of its change is
  a `testMisses` entry even when the CI selector selects that package (review round c P2), and
  each root Go package its plan selects is a `testOmitted` entry. A dependent nested module's
  synthetic `go:` unit (AFP-V0-582) is no root package: it SHALL be left out of `testOmitted` only
  when the manifest's `excluded` list names it (STR-V0-069) and its directory below the root module
  path holds a regular `go.mod` at the replayed head; any other excluded unit stays compared. The
  verdict line SHALL end `test-extra=N test-omitted=N test-misses=N`.
- **AFP-V0-2404:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-3480) This repository's `.corvint/runtime-readers.json` (AFP-V0-602) SHALL declare
  `LICENSING.md`, `protocol/` and each Corvint declaration that is neither self-classifying nor a
  driver input (`.corvint/evidence-reach.json` until decision 0594 removed it on 2026-11-09), `existence-readers.json`,
  `gated-root-locators.json`, `runtime-edges.json`, `shell-foreign-callers.json`,
  `shell-read-scopes.json`, `shell-test-inputs.json`, `test-binary-consumers.json`,
  `test-binary-execs.json`, `test-nested-sandboxes.json`, `test-read-scope-literals.json`,
  `test-read-scope-trees.json` (V1-4993) and `work-queue-policy.json`, each with the readers its reason names. A change to one alone is then a
  `DECLARED_RUNTIME_READERS` path whose literal, scoped and unbounded readers are selected, with no
  `UNOWNED_DIRTY_PATH` and no frontier fan-out; a `*-changed` frontier such a declaration already
  raises (`go:gated-root-locators-changed`, `shell:read-scopes-changed`,
  `shell:foreign-callers-changed`, `shell:test-inputs-changed`) is unchanged. `Makefile` and
  `.github/` workflow and action files stay `UNOWNED_DIRTY_PATH`: no sound mapping exists, because
  a driver input runs every step it defines. The parser-owned control declarations
  (`.corvint/documentation-paths.json`, `.corvint/runtime-readers.json`,
  `.corvint/unbounded-reader-exclusions.json` and the others AZU-V0-8910 names) are declared only by
  their exact AZU-V0-8910 entries, so an edit to one, including a change that adds an entry to
  `.corvint/runtime-readers.json`, is `DECLARED_RUNTIME_READERS` with its readers selected; without
  its exact entry each keeps `UNOWNED_DIRTY_PATH` (V1-5009).
- **AFP-V0-2405:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-3480) An `UNOWNED_DIRTY_PATH` entry whose path is a driver input (a make file, a
  `.github/workflows/` or `.github/actions/` file) and that carries no hint SHALL carry the hint
  `build or CI driver input: every recipe or job it defines runs through it, so no declaration maps
  it to its consumers (AFP-V0-602, AFP-V0-2405); ...`, naming why it keeps the entry. Selection and
  scope are unchanged.
- **AFP-V0-2406:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4281; amends AFP-V0-381) A plan's `frontierSites` SHALL count the repository sites, reached or
  not, of each plugin the plan involves (`participants`) or whose frontier one of its unknown
  entries names, and no other plugin's; it is omitted when those plugins have none. Adding,
  removing or changing a plugin the change does not involve SHALL leave every other byte of the
  plan unchanged but the graph digest and the exclusion universe that names it.

### Whole-tree read scopes need a measured reason (V1-4993)

Intent (lane rscope charter, 2026-11-07; V1-4993): 25 of the 219 packages in
`.corvint/test-read-scopes.json` declared a whole top-level tree (`internal/`, `cmd/`, `script/`
or `docs/`), so `corvint affected` selected their tests through `DECLARED_READ_SCOPE` for any edit
under that tree; a three-line comment edit to `internal/cem/verify/guards.go` selected
`internal/jstestprovider`, whose tests read nothing below `internal/` outside its own directory
and an opt-in build closure. The goal is the required minimum of tests and no missed test, so
over-selection is acceptable where a read cannot be bounded and a narrower declaration must never
drop a real read.

- **AFP-V0-3010:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4993; extends AFP-V0-051) An AFP-V0-023 entry that names a whole top-level directory (one
  path component followed by `/`, such as `internal/`, `cmd/`, `script/`, `docs/` or `.github/`)
  makes every edit under that tree select the package. Each such entry of a declared Go package
  SHALL carry a reason in the closed record `.corvint/test-read-scope-trees.json`,
  `{"profile":"corvint-test-read-scope-trees/0","trees":{PACKAGE:{ENTRY:REASON}}}`, at most
  64 KiB, whose REASON begins with the Git-tracked repository file that holds the read, then names
  the read that keeps the tree. `make test-read-scopes-check` SHALL exit 1 for each such entry
  with no reason, or whose reason does not begin with a tracked file, naming the package and the
  entry, with a `fix:` line: narrow the entry to the paths the package's tests read (AFP-V0-3011),
  or record the reason. A record that is not exactly this grammar, or holds a blank reason, exits
  2. A reason whose package no longer declares that entry is reported on stderr without failing,
  as AFP-V0-051 (4) treats a stale literal. The record is read only by the check; it is classified
  in `tools/declaration-compat-check` and declared in `.corvint/runtime-readers.json` as
  `.corvint/test-read-scope-literals.json` is (AFP-V0-2404). Shell test scopes (TSP-V0-950) carry
  their own `reason` member and are not covered.
- **AFP-V0-3011:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4993; applies AFP-V0-023 to this repository's declaration) A whole top-level directory entry
  SHALL stay only where a test's read under that tree is not bounded by a literal the check
  models: (1) a walk, listing or glob of the tree, since a Landlock rule that lets a directory be
  listed also grants its subtree; (2) an existence check (`os.Stat`) of a path read from data, which
  the wrapper does not mediate and an open trace does not see; (3) a go build or go list whose
  target the check does not model: a variable, a helper argument, or a `+` concatenation outside a
  `range` over literal names (ASD-V0-611), which AFP-V0-847 models as the directory's `/...`; or
  (4) shell scripts the tests run that compute repository paths at run time. The size of an import
  closure is no reason to keep a tree (AFP-V0-3150). Every other whole top-level entry SHALL be
  replaced by the measured reads: each literal path the tests open, and each package directory of
  the import closure of a literal go build or go list target the check models, as a subtree entry
  (AFP-V0-3150). A measurement compiles the package's tests and runs them from the
  package directory with `GOFLAGS=-buildvcs=false`, as the confined shard does, recording every
  file and directory opened below the root; the narrowed declaration SHALL pass the check and the
  package's tests under the AFP-V0-023 wrapper, and the tests are read for darwin-only and opt-in
  reads, which a Linux trace misses.

Review round 1 (independent review of the lane, 2026-11-07, P2): an earlier text of AFP-V0-3011
kept a tree for any literal-target closure of 64 or more package directories. That left provably
bounded scopes whole: an edit confined to `internal/tasks/journal/` still selected
`cmd/corvint-analyzer-rust`, although that directory is outside both closures its tests list and
outside every other read of `main_test.go`. The two requirements below replace that exemption.

- **AFP-V0-3150:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4993 review round 1; refines AFP-V0-3011) A declared Go package whose tests read a top-level
  tree only through the import closures of go build or go list targets the check models (a literal
  at an `exec.Command`, `exec.CommandContext` or `procgroup.Spec` site, or a concatenation inside a
  `range` over literal names; AFP-V0-847, ASD-V0-611), plus literal paths, SHALL declare each
  package directory of those closures outside its own subtree as a subtree entry, whatever the
  closure's size, and not the tree. The entries are generated from the repository root with
  `go list -deps -f '{{if not .Standard}}{{.Dir}}{{end}}' TARGET...`, made root-relative, and an
  entry below another declared subtree entry is dropped. `make test-read-scopes-check` SHALL exit 1
  for every closure directory a modelled target loads outside the entries, naming the package, the
  test file and the directory (the V1-2037 and V1-3210 findings). So an entry dropped from such a
  declaration, or an import that adds a directory to a target's closure, fails the check on the
  change that makes it, and the declaration cannot fall below the closure silently. A tree stays,
  with an AFP-V0-3010 reason naming the count, only where the entries would exceed the
  AFP-V0-023 limit of 256 per package. The check lists closures for the host platform; the closures
  of this repository's targets are identical for linux, darwin and windows (measured), and a target
  whose closure differs by platform declares the union.
- **AFP-V0-3151:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4993 review round 1; applies AFP-V0-3150 to this repository's declaration; amended 2026-11-09 by the owner's decision cutting the hosted surfaces, which removed `corvint-corpus-mcp`) The packages whose
  only remaining reason to keep `internal/` was a modelled closure SHALL declare their closures:
  `cmd/corvint-analyzer-rust`, `cmd/corvint-analyzer-shader`, `conformance/cli-parity-v0`,
  `conformance/mcp-2026-07-28`, `conformance/mcp-test-validity-v0`,
  `examples/evidence-provider/v0/conformance`, `internal/analyzerstructured`,
  `internal/liveverify/provider/interlock`, `internal/mcp/cli` and `internal/mcp/docsbridge`, and
  `internal/perfbudget` for `cmd/` too, because its `"../../cmd/"+pkg` build ranges over two literal
  names. `cmd/corvint-corpus-mcp` SHALL spell its literal build of `./cmd/corvint` and
  `./cmd/corvint-corpus-mcp` in a `procgroup.Spec` literal, which the check models, with the same
  timeout, output limit and process-group check as before, and then declare that closure.
  `cmd/corvint-test` keeps `cmd/` and `internal/`: it builds four companion packages through a
  helper parameter (`buildCompanion`), which the check does not model (AFP-V0-3011 (3)).
  A repository test SHALL show, through `affected.Select` over the repository graph, that an edit to
  a file below `internal/tasks/journal/` selects no `cmd/corvint-analyzer-rust` through
  `DECLARED_READ_SCOPE`, while an edit to `internal/cem/verify/guards.go`, inside its closure,
  still does.

- **AFP-V0-3300:** (experimental; owner-requested V1-5174) Every entry in
  `.corvint/test-read-scopes.json` (`corvint-test-read-scopes/0`) SHALL remain a plain
  string with its existing meaning, including each converted guard's whole-tree string.
  Optional narrowing metadata belongs only in `.corvint/test-read-scope-trees.json`
  (`corvint-test-read-scope-trees/0`), whose package/tree values accept either the existing
  reason string or `{"reason":"GUARD READ","contentPredicate":"REGEX","samples":["POSITIVE LINE"]}`.
  A dirty path under a tree with admitted object metadata SHALL select the declaring package
  when either its immutable BASE content or planned HEAD/worktree content matches the Go regex.
  Exclusion requires both endpoints to be readable regular text, neither matching, and a valid
  predicate with covered samples. Missing/unreadable/malformed trees files, absent package/tree
  objects, missing/invalid predicates, empty matches, binary/NUL/invalid UTF-8, unreadable or
  oversized endpoints, added/deleted/renamed paths without both readable sides, sparse checkout,
  exhausted read budgets and every unknown SHALL retain the plain whole-tree selection.
  Own-subtree, plain overlapping scopes, import and execution dependencies retain existing
  selection. Path-literal and glob readers respect the same predicate so they cannot reselect
  a disproven declared read. No inferred regex may replace the guard's reviewed intent.
- **AFP-V0-3301:** (experimental; owner-requested V1-5174) A trees-file value
  `{"reason":"GUARD READ","listingOnly":true}` SHALL select when a direct child is added,
  deleted, renamed or changes type. A content-only edit of an existing child, or a nested
  path change leaving the direct children identical, SHALL not select through this entry.
  Both BASE and HEAD direct-child names and types must be known to exclude; unavailable
  listings, unknown entry/change kinds, missing directories and other uncertainty select.
  A newly added directory is detected even when Git names only its first contained file.
  Listing-only conversion is permitted only when the guard reads that tree's listing alone;
  content readers, including computed build/source closures, retain a plain reason value.
- **AFP-V0-3302:** (experimental; owner-requested V1-5174) `test-read-scopes-check` SHALL
  accept reason strings and object values in the trees file and still require the AFP-V0-3010
  reason for every whole top-level tree, including predicates and listings. Each predicate
  carries nonempty `samples` of positive lines taken from its guard's matching logic. The
  checker refuses missing/invalid regexes, unmatched samples, regexes matching the empty string,
  and mixed listing/predicate forms, naming the package and tree. Samples are a regression
  check, not proof of a semantic superset: conversions SHALL be justified against all of the
  package's repository reads; unproven conversions remain plain with reasons recorded.
- **AFP-V0-3303:** (experimental; owner-requested V1-5174) Observed graph units and their
  digest/cache SHALL retain the tree predicates, samples and listing markers. The graph cache
  SHALL bind the trees file's content digest and read stamp, including absence, and advance to
  `corvint-affected-graph-cache/3` (which also carries the test embed facts; AFP-V0-9964 advances it to `/4`) so older entries rebuild. A metadata-only change MUST NOT
  reuse a stale graph. BASE/HEAD content and listings are per-plan inputs and SHALL NOT survive
  in the reusable graph cache. Edits of either declaration retain selection: the string-only
  file keeps its existing package comparison; the trees file compares package entries under AFP-V0-3304 and selects declared scopes when
  its metadata is missing or invalid under AFP-V0-3305. Every other reader, including old binaries, confinement,
  CI selection, test reuse and gate-ledger, SHALL consume the unchanged string-only file and
  retain its conservative whole-tree superset without reader changes. Witnesses name the actual
  bearing entry or edited declaration. `declaration-compat-check` SHALL accept the trees file's
  string/object value alternatives, reject unknown object members and preserve top-level checks.

- **AFP-V0-3306:** (accepted 2026-12-23 by the owner; V1-5528; delivery experimental; amends
  AFP-V0-3300) `corvint affected --worktree --path PATH` SHALL judge the content predicate of a
  tree on PATH's content at HEAD and in the worktree, also when PATH has no uncommitted change.
  PATH names a path and not a change, so equal listings (AFP-V0-3301) and an equal trees
  declaration (AFP-V0-3304) SHALL NOT exclude a reader: those readers stay selected as before.
  When a content predicate cannot be judged on a planned path, the reader SHALL stay selected and
  the plan SHALL print `READ_SCOPE_PREDICATE_NOT_EVALUATED` with the path, the reader, the tree
  and the reason. Paths that share a reader, a tree and a reason share one line, which names the
  first path and counts the others.
  Known limit: the comparison starts at HEAD. A change that is already committed is judged on its
  new content only, so a reader that only the old content matched is not selected. Use
  `--base REVISION` to compare with the content before the commit.

- **AFP-V0-3304:** (experimental; owner-requested V1-5174) When the trees declaration
  is dirty, selection SHALL compare each Go unit's parsed package/tree entries at the immutable
  comparison commit (explicit base, otherwise HEAD) with the planned tree. Added, removed or
  changed entries, including reasons, predicates, samples and listing markers, select that unit
  with `DECLARED_READ_SCOPE`. JSON whitespace and object key order, and edits to other units'
  entries, SHALL NOT select it through the declaration edit. Explicit reads of the declaration
  and other dependency witnesses remain effective. A changed string-only declaration keeps
  AFP-V0-050 selection independently. Comparison data SHALL remain per-plan input, outside the
  reusable graph cache; the trees content digest and read stamp SHALL remain cache inputs.
- **AFP-V0-3305:** (experimental; owner-requested V1-5174) Declaration narrowing SHALL
  require both trees files to be readable and valid under `corvint-test-read-scope-trees/0`.
  A missing, unreadable, malformed or unsupported-profile file on either side, an unknown
  comparison base, or a sparse checkout SHALL retain the existing selection of all read-scoped
  units on a trees-file edit. No missing prior file may be interpreted as an empty declaration.
  Legacy reason-only declarations SHALL receive the same comparison and fallback as objects.

- **AFP-V0-2240:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4437; round 8) `internal/gateselect`'s rule (c), in `Select`, `SelectStructural` and the
  `-bounds` attribution, SHALL NOT narrow an anchored token by placement: as in the planner
  (AFP-V0-2203), any token of a package names a dirty path by the component-run relation at any
  depth, whatever root it may be joined to at run time. This is the base rule (c) of AFP-V0-012;
  the round 1 to 7 placement filter (`keepsReader`) is removed. AFP-V0-2204 has no counterpart:
  this index holds only Go packages. The CEM sidecar and sealed-CEM rule (`resolvingReaders`) is
  unchanged.

- **AFP-V0-2241:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4437; round 8) The same rule (c) SHALL NOT apply the lone-token file-name restriction
  (V1-0290) or the AFP-V0-072 (1) placement test to any other token: a single-component run of an
  unanchored token names any matching component of the path, so a reader that joins `"lib.js"`
  or `"repo"` to a runtime root stays selected. After the printf-verb blanking this index SHALL
  keep every token of the literal as written and add the tokens of its `..\` to `../` rewrite,
  exactly as the planner does (AFP-V0-506; round 9, replacing round 8's substitution):
  `os.Getenv("PREFIX") + strings.ReplaceAll("foo..\\notes", "\\", "/")` keeps `foo..` and `notes`
  and adds `foo../notes`, so it names `app/prefoo../notes`, and
  `os.Getenv("FIXTURES") + strings.Split("foo..\\notes", "\\")[1]` keeps `notes`, so it names the
  root file `notes`, in the verdict and in `-bounds` alike. Round 8 kept only `foo../notes`, so a
  change to `notes` skipped the Split reader with no fallback. A `..\x` literal keeps a bare `..`,
  which rule (d) reads as reaching the repository root from a test file deep enough. The
  narrowing measured on PR 86's range in rounds 1 to 7 (`reader` lines 79 to 28, the run 257 to
  209 packages; AFP-V0-2240 alone 79 to 78) is withdrawn with it, and rule (c) selects as base.

- **AFP-V0-2242:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4437) The CI selector's rule (c) SHALL stay a superset of the planner's Go path-literal
  readers. On a shared fixture of anchored, runtime-rooted, directory-walking, climbing, lone,
  multi-component, `..\x`, prefixed `foo..\notes` and closing-tag (`"</repo/page.html>"`,
  `"&lt;/repo/page.html&gt;"`) tokens, a test SHALL build both the planner's graph and the CI
  selector's index and fail when, for any probed dirty path, the planner's `PATH_LITERAL_READER`
  Go units differ from rule (c)'s readers, and, since round 9, from the packages rule (c) or
  rule (d) selects counted together with the planner's `UNBOUNDED_READER` units. Since round 9 a
  lexicon rewrite only ever adds a token, in both lexicons: the `..\` to `../` rewrite, the
  `/`-anchored spelling of an import path under the module and the closing-tag spelling without
  its `/` are each kept beside the token as written, never in its place, so every token either
  lexicon read before a rewrite was added is still read. The fixture holds the `strings.Split`
  reader of `foo..\notes` and a walker of a runtime root joined to the module's own import path
  (`filepath.Join(os.Getenv("SRC"), "example.com/fixture")`), each with a control that names
  another path. Wherever the two lexicons differ (AFP-V0-765), this index keeps a token the planner
  drops or a broader one; `..\x` is no difference. A token whose `/` directly follows `<` or an
  HTML-escaped `&lt;` in any letter case is kept in both lexicons as written and without the `/`
  (round 6 here and round 9 in the planner; amending AFP-V0-505, AFP-V0-840 and AFP-V0-765
  difference (4)), so its first component may end a longer name.

- **AFP-V0-2243:** (disabled for 1.0 in round 9, 2026-11-04: an orchestrator-made, owner-delegated
  decision under the owner-approved last-round cap; the ID is kept and not reused, and the rest of
  this entry is the round 6 to 8 text, historical. Since round 9 a `&&`, `||`, `|` or `&` after
  a temp root's assignment refuses it, as at base AFP-V0-2204, because no test this round proves
  where such a list ends: an `&` after a compound command, a continued line or an empty compound
  can background the assignment. The kept refusals (a multi-word assignment command, a refusing
  operator before a compound closer) only widen selection. Repro:
  `tmp=$(mktemp -d) || exit 1` then `cat "$tmp/repo/internal/x/y.json"` keeps the token.)
  (Formerly experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4173; amending `AFP-V0-2204`) A temp root's assignment MAY be followed by `&&` or `||`: it is
  still the list's first command and always runs in the file's own shell, so
  `tmp=$(mktemp -d ...) || exit 1` makes a temp root as a line of its own does. An assignment
  after `&&` or `||`, in a pipeline or in the background still makes none, and a second
  assignment on the right side refuses as any second assignment does. A list the assignment leads
  that ends in `&` runs in the background, assignment included, and makes none. An assignment
  after a compound command joined by `&&` or `||` (`{ :; } || tmp=...`, `esac && tmp=...`) is
  after `&&` or `||`. A list the assignment leads that continues into a compound command (a brace
  group, subshell, `if`, `while`, `until`, `for`, `case`, `select`, `time`, `coproc` or a function
  definition) makes none (round 6): whether such a list ends in `&` is not visible to the command
  scan (`tmp=$(mktemp -d) && { :; } &`). A list member whose lead operator is not the previous
  member's trail also makes none (round 7): an empty compound (`case x in esac`) leaves no command
  of its own, so `tmp=$(mktemp -d) && case x in esac & wait` shows only the `&` that backgrounds
  it. The lexer reads `&&` and `||` whole, so the next command's lead
  is `&&` or `||`, not a second `&` or `|`. If mktemp fails and the
  right side does not exit, the value is empty and a path below it is absolute below `/`, which is
  no repository path. Measured with the by-path probe below: the shell path-literal readers of
  `internal/jslinecov/testdata/repo/lib.js` fall from 23 to 16; the rest copy trees
  (`cp -R`, `ln`, `mv`, `tar`, `git clone`, `git worktree`) or assign the name twice. None of the
  23 is kept only because it assigns the name in a function.

- **AFP-V0-2244:** (disabled for 1.0 in round 9, 2026-11-04: an orchestrator-made, owner-delegated
  decision under the owner-approved last-round cap; the ID is kept and not reused, and the rest of
  this entry is historical. `.corvint/shell-foreign-callers.json` is the base declaration again, so
  `internal/dogfoodflow` stays a caller of `script/batch-regen.sh`: whether every test that
  imports it, transitively (`cmd/corvint`, `internal/localcompletion`,
  `tools/capabilities-check`), reads only the committed copy is not proven by a test. Repro: a
  `script/heavy.sh` edit over the lane base selects the `BINARY_EXEC` units the measurement below
  removed again (inferred: 52 units back to 71, not re-measured).)
  (Formerly experimental: an orchestrator-made, owner-delegated decision, 2026-11-03;
  V1-4284; amending the use of `TSP-V0-005`) A file that names a declared shell script only to run
  a committed copy of it read from Git history (a parent commit's blob checked out in a private
  clone), or a fixture's own copy, SHALL be listed among the script's `mentions`, not its
  `callers`, with the declaration's reason naming it a history input: its tests never read the
  worktree file, so a worktree edit of the script reaches them only once committed and replayed
  as history. `internal/dogfoodflow` (`batch.go`, `regenerated.go`, `regenerated_test.go`), which
  replays `script/batch-regen.sh` from a parent commit (DCW-V0-401), is the first such entry in
  `.corvint/shell-foreign-callers.json`. The declaration's shape is unchanged, so a planner built
  from the CI pin reads it (AFP-V0-710). Measured on a `script/heavy.sh` edit over the lane base
  with the declaration committed: 71 units to 52, `BINARY_EXEC` 25 to 0.

- **AFP-V0-2245:** (withdrawn 2026-11-03, rejected by the orchestrator under owner delegation:
  unsound: data- and filesystem-derived directories escape the certificate (re-review
  2026-11-03). The ID is not reused and no code implements it; the text is historical.) The
  TypeScript plugin was to record each module's runner directories and certify modules whose
  anchored tokens could then resolve as a Go unit's did under AFP-V0-2203 before round 8. A re-review found
  counterexamples that the certificate cannot see (listed under Failure modes), and TypeScript keeps
  the component-run relation of AFP-V0-072 (3). The counterexamples are regression tests that a
  future attempt must keep passing (`TestTypeScriptAnchoredCounterexamplesStaySelected_AFPV02245`).

- **AFP-V0-2246:** (withdrawn and superseded by the pre-canonicalization `AFP-V0-2204` rule:
  orchestrator-made, owner-delegated decision, 2026-11-03; V1-4173; ID retained, never reused)
  The canonicalization-through-`pwd` narrowing is withdrawn entirely. Independent review found
  that compound-keyword prefixes hide refused commands, expansion can remove a command word's
  slash, scripts can signal their own traps, and line continuations can hide function names.
  These bypasses invalidate the shell allowlist; extending it is not an accepted repair.
  A temp-root token SHALL be dropped only by the earlier `AFP-V0-2204` rule: a literal path
  suffix written directly after a proven temp-root expansion in the script text. A path derived
  through `pwd`, `cd`, a command substitution other than the original `mktemp -d` root creation,
  or a variable assigned from those operations MUST keep its path tokens. In particular,
  `NAME=$(cd "$NAME" && pwd)` (also `pwd -P`) remains an assignment, so the name is assigned
  twice and no longer qualifies as a temp root. The old allowlist and canonicalization helpers
  MUST be removed. The counterexamples remain regression tests for any future proposal.

- **AFP-V0-2247:** (experimental: an orchestrator-made, owner-delegated decision, 2026-11-03;
  V1-3282; amending `LGP-V0-027`) The TypeScript plugin's impact profile (its probes, its dynamic
  load pattern and its static-load rule) SHALL live in `internal/webdialect`, a TypeScript plugin
  package with no package-level variable whose initializer calls a function (its patterns are
  compiled when `webdialect.Impact` builds the profile, so ADN-V0-004's initializer rule holds), and
  core SHALL register `webdialect.Impact(flowWebCodeLines)` for each declared `module-imports`
  impact dialect, its web mask staying in `internal/contextindex`. Behavior is unchanged. Measured
  on a `flowWordBefore` body edit: the `contextindex` record no longer reaches the profile's var
  initializer, but still falls back on the registering `init`
  (`CHANGE_REACHES_PACKAGE_INITIALIZATION`), 151 units as before. The fallback is the real reach:
  `Build` reaches `nonGoImpactUnknowns`, whose `dialect.LookupImpact` runs the registered code
  lines, which run `flowWordBefore`; a registration rule could at most select 147.

- **AFP-V0-900:** (accepted 2026-12-23 by the owner; V1-5800; delivery experimental; amends AFP-V0-008) In a tree
  whose root holds neither a `go.mod` nor a `go.work` and that has no nested module, and no directory
  above the root holds either file, every Go file is outside every module. The Go plugin SHALL then
  record `go:module-path-unresolved` on each such package, not on the whole language: the entry
  makes a plan `UNKNOWN` when the plan reaches that package (its source, a file it embeds or reads,
  or a path a build constraint hides), and a change to another language keeps its own scope. The
  directories above the root are those of its path as given and of its real path. A manifest that
  exists and cannot be read, names no module or is a symbolic link to nothing, a `go.work`, a nested
  module, a lookup that fails, and a source that has nothing above it to look up (a Git tree) are
  not absence: each keeps the language-wide entry. Each lookup above the root is an input of the
  graph cache, so a manifest that appears there later invalidates the entry. A Go file under
  `testdata` is no package and no gap, as the go command ignores it.

Non-goals: finding the repository the file is copied into, and trees with a nested module but no
root one, whose nested imports are judged against observed module paths that do not exist there.
Failure mode: a package that reads paths the plugin cannot bound still bears on every change.
Acceptance: `TestAFPV0900GoFileOutsideEveryModuleGapsOnlyItsOwnPlans`,
`TestAFPV0900TestdataGoFileIsNoGapWithoutAModule`, `TestAFPV0900ManifestAboveTheRootKeepsTheGap`,
`TestAFPV0900ManifestAboveTheRootInvalidatesTheCache`. Rollback: raise the language-wide entry
whenever the root module path is unread.

- **AFP-V0-901:** (accepted 2026-12-23 by the owner; V1-5800; delivery experimental; amends AFP-V0-003 and
  STR-V0-069) `corvint test` SHALL leave a package of AFP-V0-900 out of the full Go universe and name
  it on an `EXCLUDED` line, because `go list ./...` lists no package there, so the full Go run cannot
  include it. It SHALL stay in the universe, which plans the full Go fallback, when the plan selects
  it, when the change touches a `go.mod` or `go.work`, and when `go env GO111MODULE`, run in the root
  with the declared Go environment, prints a value other than `on` or fails. That value covers Go's
  own configuration file; an empty value is module mode. `provider.go.state` SHALL be
  `MODULE_PATH_UNRESOLVED` when the plan selects such a package, and SHALL NOT be otherwise.

Non-goals: running the package's tests. Failure mode: the exclusion is stated, never silent.
Acceptance: `TestAFPV0901ForeignChangeLeavesAModulelessGoTestOut`,
`TestAFPV0901ReachedModulelessGoTestStaysFull`, `TestAFPV0901ModuleModeIsTheGoCommandsAnswer`,
`TestAFPV0901ManifestAboveTheRepositoryStaysFull`. Rollback: return every graph package from
`testGoUniverse`.

- **AFP-V0-902:** (accepted 2026-12-23 by the owner; V1-5801; delivery experimental; amends TJAA-V0-001) The
  TypeScript plugin SHALL read a `.d.mts` or `.d.cts` file and SHALL NOT raise
  `typescript:unparsed-source` for it when the file is valid UTF-8 and its import scan completes
  with no import, re-export, reference or AMD dependency directive, module augmentation, computed
  load, glob or module mock. Such a file names no module in any form listed above. Every other
  `.mts` or `.cts` file SHALL keep the entry. The file stays unowned, so a change to it is still
  `UNOWNED_DIRTY_PATH`.
- **AFP-V0-903:** (accepted 2026-12-23 by the owner; V1-5801; delivery experimental; amends TJAA-V0-005) In a
  `.jsx` or `.tsx` source the TypeScript plugin SHALL read an apostrophe as JSX text, and not as the
  start of a string, only when all of these hold: it directly follows a word that is no keyword a
  string may follow; the nearest of `<`, `>`, `{` and `}` before it is `>` or `}`, and after it `<`
  or `{`; and no loading, glob or mocking word (`import`, `require`, `createRequire`, `glob`, a word
  that holds `mock` or `Mock`, `requireActual` and its kin) follows it anywhere in the source. Every
  scan of the source SHALL then read the literals after it in place, so a path literal there stays a
  path token. One quote that fails a condition SHALL keep `typescript:unparsed-source` for the
  source, and so SHALL another token that AFP-V0-905 refuses, before or after the apostrophe.
- **AFP-V0-904:** (accepted 2026-12-23 by the owner; V1-5801; delivery experimental; amends TJAA-V0-005) A
  relative import whose specifier ends in `.json`, with no query or fragment, SHALL resolve when the
  repository walk lists a file of exactly that name, no ignored-path hold excludes it and its
  candidate paths are certified. The importer's path token for that file (TJAA-V0-126) is the edge,
  so a change to the file selects every test that reaches the importer; the file itself stays
  unowned and its change `UNOWNED_DIRTY_PATH`. A missing file, a name that differs in case, a path
  outside the repository and any other data file SHALL keep `typescript:relative-import-unresolved`.
- **AFP-V0-905:** (accepted 2026-12-23 by the owner; V1-5801; delivery experimental; amends TJAA-V0-005) The
  delimiters of a comment, string, template or regular expression mean nothing in JSX text, so
  `<p>https://x.example {load('gen/g.go')}</p>` holds a call and no comment. In a `.jsx`, `.tsx`,
  `.js`, `.mjs` or `.cjs` source the TypeScript plugin SHALL raise `typescript:unparsed-source` for
  a comment, string, template chunk or regular expression that may start in JSX text and may hold
  code. It may start in JSX text when the nearest of `<`, `>`, `{` and `}` before it is `>` or `}`
  and it lies between the first opening and the last closing tag of one name, both read from the
  raw text. It may hold code when, from its first `<` or `{`, it has a loading, glob or mocking
  word, a quote, unbalanced braces, or a slash or a tag after which its end could be read
  differently. The path tokens of such a source SHALL be those of its whole text; this also applies
  to a `.ts` source with such a token, which gets no entry. When the plugin cannot tell, it SHALL
  keep the entry: a comment or string inside the range of an element that only quotes a tag or
  braces raises it too. The plugin SHALL raise the same entry for such a source when a quoted
  attribute value may have a backslash directly before its first matching quote (`title="C:\"`):
  JSX ends the value there, but the comment scan reads an escaped quote and is out of phase after
  it. It SHALL read the raw text for this and leave out only a quote that has no `<` before it, that
  follows neither a comment nor a `=` that ends no `==` or `!=`, or whose value is followed by
  something that cannot stand in a tag, so a JavaScript string such as `x = 'a\'b'` raises nothing.
  For such a source AFP-V0-903 SHALL NOT clear an apostrophe, and the path tokens SHALL be those of
  the whole text. A `.ts` source holds no JSX and is not checked for it.

- **AFP-V0-906:** (accepted 2026-12-23 by the owner; V1-5800; delivery experimental; amends AFP-V0-008) The
  sentence of AFP-V0-008 that a listed module whose path cannot be read is
  `go:module-path-unresolved` SHALL gain the exception that in a tree with no module at all the
  entry is recorded per package (AFP-V0-900).
- **AFP-V0-907:** (accepted 2026-12-23 by the owner; V1-5801; delivery experimental; amends TJAA-V0-001) The
  sentence of TJAA-V0-001 that an observed `.mts` or `.cts` file raises `typescript:unparsed-source`
  SHALL gain one exception, a `.d.mts` or `.d.cts` file proven to name no module (AFP-V0-902).
- **AFP-V0-908:** (accepted 2026-12-23 by the owner; V1-5801; delivery experimental; amends TJAA-V0-005) The
  sentences of TJAA-V0-005 on relative edges and on quoted tokens SHALL gain one exception each: the
  walked `.json` file AFP-V0-904 resolves, and the apostrophe AFP-V0-903 proves to be JSX text.

Non-goals: a JSX parser, an edge to a data file, and turning `SLF-V1-006` on. Failure mode: an
unproven source keeps its entry and the plan stays `UNKNOWN`. Acceptance: the tests in
`source_proofs_afpv0902_test.go` and `jsx_text_afpv0905_test.go`, and `TestAFPV0902WebProjectPlan`.
Rollback: remove the three calls in `typescript.go` for AFP-V0-902 to AFP-V0-904; AFP-V0-905 only
widens.

- **AFP-V0-920:** (experimental under the owner's standing lane auto-accept, 2026-10-11; V1-3912)
  When `corvint affected` cannot create a scratch directory under the temporary directory (a full
  `/tmp` with no `TMPDIR`, or a `TMPDIR` that is missing or unwritable), it SHALL exit 2 with the
  stable code `temp-unavailable` on stderr. The message SHALL name the temporary directory it tried
  and tell the caller to set `TMPDIR` to a writable directory with free space. The `affected audit`
  scratch clone is the only temporary directory the command creates; the plan itself writes no
  temporary file, and a failed receipt write already exits 2 with `output-failed`.

Non-goals: no free-space probe before the work starts and no fallback directory. Failure mode: a
child process (`git`) that writes its own temporary files reports its own error, which the audit
names as that change's error. Acceptance: `TestAffectedAuditTempUnavailableNamesTMPDIR_AFPV0920`.
Rollback: restore the `cannot create a scratch clone` message in `auditAffectedChange`.



### Deleted Go sources of a surviving package (selection audit 2026-11-06)

- **AFP-V0-2610:** (experimental under the owner's standing lane auto-accept (2026-11-06); lane
  selaudit, the 2026-11-06 selection audit; amends AFP-V0-620) A deleted or renamed-away non-test
  `.go` path SHALL drop its `UNINDEXED_SOURCE_PATH` entry under exactly AFP-V0-620's conditions:
  only the Go plugin claims it, it is absent from the disk checkout the graph was observed from, no
  directory the Go plugin reports as unobserved encloses it, and its directory still holds a Go
  package the graph observes. Rule (a) of AFP-V0-004 (`goSourceRule`) already attributes such a
  path to that package with a `DIRECT_SOURCE_CHANGE` witness, which is a traversal root, so every
  importer and test importer of the package is selected as for an edit to one of its files; the
  ADN-V0 additive narrowing never applies to it, because a deleted file is a `DELETED_FILE`
  additive fallback (ADN-V0-004). A file of the directory compiles into no package other than the
  directory's own, whatever its build constraints, so what other packages compile against changes
  only through that package. Readers of the path are attributed before this rule, as for any
  unowned path (AFP-V0-600, AFP-V0-601). This removes the local/CI divergence in which
  gate-affected-select narrowed the same plan (CIN-V0-860 (4)) while `corvint test` fell back to
  FULL, so the AFP-V0-098 superset guard forced the whole CI suite on every pull request that
  deleted or moved a Go source out of a surviving package (beamfall/corvint#114). Every exclusion
  AFP-V0-620 keeps still applies: a path present on disk, a graph with no disk root, and a deleted
  path whose directory holds no observed package keep the entry (a wholly deleted directory is
  AFP-V0-821's). Failure mode: as AFP-V0-620's, a graph observed from another checkout reads
  absence from the wrong tree. Falsifier: a deleted non-test Go path whose removal changes a test
  outcome in a package the plan excludes. Acceptance:
  `TestMovedGoTestIsAttributedToItsBasePackage_AFPV0620` and
  `TestDeletedGoSourceIsAttributedToItsPackageAndImporters_AFPV02610`. Rollback: restore the
  `_test.go` suffix check in `deletedGoSource`; the path raises `UNINDEXED_SOURCE_PATH` again.

### Deleted fixtures, nested modules on the ci profile, and record entries (lane selgo, 2026-11-06)

Intent (owner goal, 2026-11-06: every local and CI run executes only the minimum tests the change
can affect, every time, and never fewer). The 2026-11-06 selection audit found three causes of
whole-suite or over-wide runs that these rows remove: beamfall/corvint#114 (a moved TypeScript
fixture below `cmd/corvint/testdata` forced FULL), #105 (the `corvint test` shadow refused a nested
module that the CI selector admits, so the AFP-V0-098 superset guard forced FULL), and the readers
that a sealed CEM and a build-log entry select on every pull request (#106).

- **AFP-V0-2740:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4931;
  amends AFP-V0-2440) A dirty path that a non-Go plugin claims as source SHALL raise no
  `UNINDEXED_SOURCE_PATH` when it is absent from the disk checkout the graph was observed from, lies
  below a `testdata` directory a Go unit hosts (AFP-V0-446), and no claimant lists a path of its
  fixture subtree (the first directory below that `testdata` on the path, or the `testdata`
  directory itself for a file directly in it) or reports the path inside a directory it does not
  observe (AFP-V0-191). That is AFP-V0-2440's fixture-only claim for a deleted or moved-away file:
  Go builds and runs nothing below `testdata`, the hosting package's tests read the file as bytes,
  and no unit of the claimant survives in that fixture to have held it. The path stays unowned:
  rule (b) selects the hosting package, rule (c) selects every unit, in any language, whose import
  or path literal names it (AFP-V0-021), and `frontierUnknowns` treats it as any other unowned path
  (AFP-V0-511) although the claimant's `Owns` still claims it. The claimant takes part as the owner
  of a dirty path, and every other plugin's unowned-path checks see the path, so a path-open entry
  of a third plugin, such as a test that reads files by a computed name, still bears. A path
  present on disk, a graph with no disk root, a sparse checkout, a Go claim, a path no plugin
  claims, a `testdata` directory no Go unit hosts, and a fixture subtree the claimant still lists
  keep the entry. Failure mode: a plugin unit in a sibling fixture that loaded the file
  by a name no literal states is not selected. Falsifier: a deleted fixture file whose removal
  changes a test outcome in a unit the plan excludes. Acceptance:
  `TestDeletedFixtureIsFixtureData_AFPV2740`, and
  `TestDeletedFixtureStaysUnownedForOtherPlugins_AFPV2740` for the third plugin's entry (review fix
  round 3). Rollback: drop `deletedFixture` from `admittedDeletion`, which `seed` and
  `participants` share (AFP-V0-2749).
- **AFP-V0-2741:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4931;
  CI selector, CIN-V0-860) `gate-affected-select` and `corvint test` SHALL give the same decision
  for a deleted fixture of AFP-V0-2740 because both read the one plan: the plan carries no unknown
  for the path itself (a frontier entry the path bears under AFP-V0-511 is the same unknown in
  both), `corvint test` narrows, and the CI selector's rules (b) and (c) select the hosting
  package and every Go package whose literal names the path, a superset of the plan's Go selection
  as for every dirty path. The CI selector admits no new unknown for it: a plan that still carries
  the entry (an AFP-V0-2740 exclusion) is FULL in both. Acceptance: the beamfall/corvint#114
  replay in build-log entry `2026-11-06-selgo` (both selectors narrow; `cmd/corvint` and
  `internal/command/flows` are selected by both). Rollback: as AFP-V0-2740.
- **AFP-V0-2742:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4932;
  amends STR-V0-064 for the `ci` profile; related V1-0872, V1-4363) On the `ci` runner profile a
  well-formed AFP-V0-650 `go:unobserved-module:<directory>:<path>` entry SHALL keep the run at the
  scope the rest of the plan earns, as the deciding driver does for the same entry (CIN-V0-860),
  and SHALL add to `checks` the module's own suite as a check still required and not run
  (`sessiontest.ModuleCheck`: `go -C <directory> test ./...` and the reason). The `ci` profile
  launches no `go-module:` unit, because its confined runner is not qualified for a nested module;
  CI runs each nested module's suite in a job of its own outside the Go shards (`go-static` runs
  the tests and vet of `interop/cem01-go`, AFP-V0-380; `tools/local-authority` and CIN-V0-008 were retired by decision 0594). A malformed detail and every other
  unknown keep FULL; the local profile is unchanged. Failure mode: a CI workflow that stopped
  running the module's suite would leave the check unrun; the check line names it. Falsifier: a
  `ci` dry run over a plan whose only non-allowlisted entry is a well-formed module frontier that is
  FULL, or that names no module check. Acceptance: `TestCIProfileNamesTheNestedModuleSuite_AFPV2742`
  and the amended `TestSTRV0064NestedModuleUnit`; the beamfall/corvint#105 replay. Rollback:
  restore the `RunnerProfile != ProfileCI` condition on the module branch of `Build`.
- **AFP-V0-2743:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4933;
  amends AFP-V0-152 and AFP-V0-072; V1-1820) A record entry is a sealed CEM directly under
  `.corvint/changes/` or a Markdown file directly under `docs/build-log/`; nearly every change adds
  one of each. For a record entry a Go unit's path token SHALL select it as a literal reader only
  when the token, resolved against the unit's directory, or against the repository root when the
  unit holds a parent-only or `/`-anchored token or locates the root at run time (it is in the
  unbounded-reader closure), names the entry itself, the record directory, or a fragment completed
  at the entry's position. A token that resolves to the repository root or to a proper ancestor of
  the record directory (`.corvint`, `docs`) does not select by itself. AFP-V0-2746 keeps a unit
  whose other literals join it down to the record directory. Otherwise the token reaches the entry
  only through a name computed or walked at run time, which the unbounded-reader rule and declared
  read scopes cover; AFP-V0-2745 and AFP-V0-2747 ratchet every package that names such an
  ancestor. A `/`-anchored token
  is resolved from the root. Build-log entries are thereby narrowed as sealed CEMs already were, so
  a fixture-root token (`docs/build-log/` in a package that never climbs to the root) no longer
  selects its package. Declared read scopes, globs, embeds, unbounded readers and every other path
  keep their rules. Falsifier: a test outside the plan whose outcome a new record entry changes.
  Acceptance: `TestRecordEntriesSelectOnlyTheirReaders_AFPV2743` and `TestRecordDirectory_AFPV2743`.
  Rollback: drop the record branch of `resolves`.
- **AFP-V0-3420:** (experimental; owner-directed V1-4933 / V1-4544, 2026-11-08;
  refines AFP-V0-2743 for additions) An added record entry SHALL select a literal, glob or
  declared directory reader only when its tests read that exact filename or enumerate entries
  (`ReadDir`, `Glob`, `Walk`, `DirFS`, `ls`, `find`, `git ls-files`) and their result can depend
  on the set of entries. Enumeration filtered to fixed names is an exact-file read. Unknown
  readers remain selected. The reviewed declaration `.corvint/record-entry-read-scopes.json`
  SHALL have the closed profile `corvint-record-entry-read-scopes/0` and a `units` map keyed by
  full Go or shell unit ID. Each scope has `sourceSha256`, a sorted unique `reads` list, a
  nonblank code-citing `reason`, and optional sorted unique `inputs` for data supplying names.
  A read is an exact record filename or either record directory; an empty list declares no
  repository record reads (fixture paths and expected text). The declaration is bounded to
  1 MiB, 256 units, 256 reads and 4096 inputs per unit. It does not infer absence of reads
  from a missing enumeration token. The real corpusbinding and wire corpus enumerators remain
  selected; fixture-only cemchain and shell readers can be excluded.
- **AFP-V0-3421:** (experimental; V1-4933) A record scope SHALL narrow only with a matching
  SHA-256 over the sorted unique source/test/input filenames and their complete bytes, using
  domain `corvint-record-entry-sources/0` followed by LF and, per file, decimal name-byte length,
  `:`, name, `:`, decimal content-byte length, `:`, content. Every file must be a regular bounded
  source (at most `MaxSourceBytes`), total bytes at most 32 MiB, inventory at most 4096 files;
  Go syntax must parse. Added test files, changed bound data, stale digests, missing files,
  invalid/unknown declaration members, truncated path tokens and any unparseable input SHALL
  retain readers. Scope authors must bind data that supplies filenames, including the use-case
  ledger and receipts. A changed declaration SHALL not narrow its own change.
- **AFP-V0-3422:** (experimental; V1-4933) The narrowing SHALL require Git `A` status from a
  bounded NUL-delimited no-renames diff against the immutable measured base, restricted to the
  record directories. Modified, deleted, untracked, unknown-status, path-probe and materialized
  snapshot inputs SHALL keep the existing selection. Malformed status or failed observation
  SHALL admit no exclusions. The inputs are per-change observations, never graph-cache state.
  Other selection causes, including ownership, imports and unbounded reads, remain unchanged.
- **AFP-V0-3423:** (experimental; V1-4933) `gate-affected-select` SHALL re-observe the same
  addition and source-scope evidence before narrowing its literal or declared readers, in both
  structural and qualified selection. It SHALL not trust a receipt-supplied exclusion. Its
  path-only bounds, lacking a measured status, remain conservative. Acceptance compares both
  selectors on added and modified CEM and build-log entries, exact names, listing consumers,
  fixed siblings and unknown readers.
- **AFP-V0-3424:** (experimental; V1-4933; extends AFP-V0-2745) The existing
  `unbounded-readers-check` record-reader ratchet SHALL include shell test units, keyed by test
  filename, as well as Go packages. A new literal/glob record-directory reader without a
  general read scope, a current addition-only read scope or an existing explicitly reasoned
  baseline entry SHALL fail. A stale addition-only source binding SHALL also fail rather than
  silently restoring perpetual over-selection. The ratchet remains independent of selection:
  its baseline record grants no exclusion. Acceptance introduces new Go and shell readers,
  admits their audited scopes, then changes source and requires refusal.
  Ancestor-only walkers SHALL remain refused under AFP-V0-2747 even with a current
  addition-only scope: that scope filters existing reader matches and does not create them.
- **AFP-V0-3425:** (experimental; V1-4933) Acceptance SHALL retain a regression failure with
  the prior implementation and a before/after CLI measurement on identical record additions:
  a copied sealed CEM under a new 40-hex name and one new dated build-log entry. Report
  `summary.line`, all selected units, and code citations for retained directory enumerators.
  A copied CEM is a selection probe, not a claim that the corpus-binding tests pass it.
- **AFP-V0-2744:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4933;
  CI selector rule (c), CIN-V0-860, AFP-V0-012) `gate-affected-select` SHALL apply AFP-V0-2743 to
  its own rule (c): a record entry's readers are `resolvingReaders`, whose resolution must lie at
  or below the record directory (`resolvesRecord`), in selection and in the `-bounds` output the
  gate ledger keys on (GL-V0-009). Because the CI selector always starts from the plan's Go
  selection, its run stays a superset of `corvint test`'s. Acceptance:
  `TestRecordEntryReadersResolveToTheDirectory_AFPV2744` and the amended
  `TestSelectPackagesNarrowsSealedChangeEvidenceReaders`; the beamfall/corvint#106 replay. Rollback:
  make `resolvedReaders` return `resolvedEvidence` and drop `resolvesRecord`.
- **AFP-V0-2745:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4933)
  `make unbounded-readers-check` (`tools/unbounded-readers`) SHALL also fail, exit 1, when a Go test
  package without a declared read scope reads a record directory, by a path literal or glob that
  selects it for a probe entry no literal names (`Graph.RecordReaders`) or by a token that resolves
  to an ancestor of the directory other than the root, and the closed record
  `.corvint/record-readers.json` (`{"profile":"corvint-record-readers/0","directories":
  {DIRECTORY:{PACKAGE:REASON}}}`, DIRECTORY `.corvint/changes/` or `docs/build-log/`, every reason
  non-blank) does not list it. The message names the package and the routes: declare its reads in
  `.corvint/test-read-scopes.json` (with the directory when its tests really read it), mark a
  fixture literal with `//corvint:fixture-path`, or record it with its reason. A listed package that
  no longer reads the directory is reported on stderr without failing, as AFP-V0-025 treats a stale
  entry; a malformed record exits 2; an absent record is the empty set. The record is a ratchet,
  not a selection input. AFP-V0-2747 says how a literal or glob is matched against new entries and
  which packages the record cannot admit. Acceptance: `TestAFPV2745RecordDirectoryReadersRatchet`;
  the repository check passes with the baseline record. Rollback: delete `records.go`, its call in
  `run` and the record.
- **AFP-V0-2746:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4933;
  review fix round 1, finding P1; amends AFP-V0-2743 and AFP-V0-2744) For a record entry, the
  planner (a Go unit) and `gate-affected-select` (a package, in selection and in `-bounds`) SHALL
  still select a literal reader whose path token resolves, by the rules of AFP-V0-2743 and
  AFP-V0-2744, to the repository root or to a proper ancestor of the record directory, when every
  component of the record directory below that ancestor is a whole `/`-separated component of one
  of the unit's own tokens. Such separate literals can be joined in any order
  (`os.ReadFile(filepath.Join("../docs", "build-log", name))` in package `reader`) to reach every
  entry of the directory. The literal index does not reconstruct the expression, so any token of the
  unit witnesses a component. A unit whose literals join the ancestor only to another directory
  (`docs/build`, `.corvint/change`) or file stays narrowed. A unit that computes the directory's
  name at run time is a walker, which AFP-V0-2747 refuses to record. Each selector reads its own
  lexicon, so `gate-affected-select`, whose tokens include fixture-marked literals and whose lone
  components compose beside a climbing token, stays a superset of the planner. Failure mode: a
  record directory component spelt only by concatenation (`"build" + kind`) is no whole component
  of any token, so the unit is a walker, not a reader. Falsifier: a test outside the plan that reads
  a new record entry through literals it joins. Acceptance:
  `TestRecordEntryReadersJoinSeparateLiterals_AFPV2746` and
  `TestRecordEntryJoinedReadersSelectedByBothSelectors_AFPV2746` (a fixture whose test really reads
  each entry through `filepath.Join` of separate literals; it fails with the join removed from
  either selector). Rollback: make `reachesRecord` return `resolvesRecord` and drop the `joins` pass
  of `resolvingReaders`.
- **AFP-V0-2747:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4933;
  review fix round 1, finding P2; amends AFP-V0-2745) The ratchet SHALL match each literal and glob
  of a package against the record directory's entry namespace, not against one synthetic name. The
  namespace is every name with at least one byte before the entry suffix (`.cem.json`, `.md`). Two
  kinds of package read new entries:
  - one with a glob whose last component holds a wildcard (`*`, `?` or a class) and admits a name of
    the namespace (`2026-*.md`, decided by `globEntry` over `path.Match` syntax);
  - one with a literal whose last component follows the record directory's own last component as a
    fragment that does not end with the entry suffix (`docs/build-log/2026-`).
  A glob or literal that names one entry, by having no wildcard or by ending with the suffix, does
  not read new entries, and neither does a glob whose names cannot end with the suffix
  (`*.json`). `Graph.RecordReaders` takes the record directory and returns the readers and,
  apart, the walkers. A walker names a proper ancestor of the record directory below the root and
  joins no literal that reaches the directory (AFP-V0-2746). It does not locate the root at run time
  and declares no read scope. A walker SHALL fail the check even when the record lists it: no
  selector selects it for a new entry, so a record entry would only hide a reader. Its routes are a
  declared read scope (AFP-V0-023) or the fixture marker. A unit that locates the root and names an
  ancestor is a reader, because the unbounded-reader rule selects it on every change. AFP-V0-2748
  keeps a walker refused whatever narrower literal or glob it also reads by. Acceptance:
  `TestRecordReadersMatchTheEntryNamespace_AFPV2747` (fails when `recordProbes` returns only its
  fixed probe) and `TestAFPV2747RecordRatchetMatchesTheEntryNamespace` (fails with the fixed probe
  alone, and when walkers are returned among readers); the repository check passes with the
  unchanged baseline record. Rollback: return only the fixed probe from `recordProbes` and return
  walkers among the readers.
- **AFP-V0-2748:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4933;
  review fix round 2, finding P1; amends AFP-V0-2747) A package whose literal names a proper
  ancestor of a record directory below the root (`../docs`) SHALL stay a walker, and fail the check
  even when the record lists it, unless the reader rules select it for every name of the entry
  namespace. That holds in three cases:
  - a token resolves to the record directory itself, or to the root or a proper ancestor of it from
    which the package's literals join the rest of the way (AFP-V0-2746);
  - a glob matches the directory or one of its ancestors, or matches the directory with its leading
    components and admits every name of the namespace with its last one (`*`, `*.md`, `*.json` for
    `.cem.json`), as `globCovers` decides over `path.Match` syntax;
  - the package locates the root at run time (AFP-V0-2747).
  A reader match through a narrower literal or glob never masks the walker. Such a match is a
  fragment (`docs/build-log/f`), an entry name, or a glob constrained in the name
  (`../docs/*/2026-*.md`, `[0-9a-f]*.cem.json`), and it selects the package for some entries only.
  A walk of `../docs` still reads `docs/build-log/2027-entry.md`, for which no selector selects the
  package. `gate-affected-select` has no glob reader and no walker classification, so the ratchet
  decides this once for both selectors, neither of which selects such a package for that entry.
  `globCovers` searches every rune class its pattern tells apart; to that end it adds each class
  bound and the runes beside it to `globEntry`'s alphabet, which `globEntry` then uses too.
  Failure mode: a package that walks `docs` and globs only some of its entries can no longer be
  recorded; it needs a declared read scope (AFP-V0-023) or the fixture marker. Falsifier: a package
  the check admits that names an ancestor of a record directory and that no selector selects for
  some new entry. Acceptance: `TestRecordWalkerNotMaskedByNarrowerReads_AFPV2748` (fails when a
  narrower read masks the walker), `TestAFPV2748RecordRatchetRefusesAMaskedWalker` (real Go source
  that walks `../docs` and calls `filepath.Glob("../docs/*/2026-*.md")`, listed in the record; it
  passes the check without the fix) and `TestRecordWalkerWithGlobSkippedByBothSelectors_AFPV2748`
  (neither selector selects that package for `docs/build-log/2027-entry.md`, and it is a walker);
  the repository check passes with the unchanged baseline record. Rollback: classify a walker with
  any reader match as a reader again, dropping `coversRecord`, `globCoversRecord` and `globCovers`.
- **AFP-V0-2749:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4931;
  review fix round 4, finding P1; extends AFP-V0-2740's unowned-path rule to AFP-V0-2610 and
  AFP-V0-821) Every dirty path the plan admits as a deletion without `UNINDEXED_SOURCE_PATH`
  although a plugin's `Owns` claims it SHALL stay unowned for `frontierUnknowns` (AFP-V0-511): a
  deleted Go source or `_test.go` file of a surviving package (AFP-V0-620, AFP-V0-2610), a file of a
  wholly deleted Go package (AFP-V0-821), and a deleted fixture (AFP-V0-2740). `seed` and
  `participants` decide this through one predicate, `admittedDeletion`, so no path is admitted by
  one and left Go-owned by the other. The claimant still takes part as the owner of a dirty path.
  Every other plugin's unowned-path checks see the path, so a path-open entry of a plugin that
  neither owns a dirty path nor reaches a changed unit, such as a Ruby spec that reads repository
  files by a computed name, still bears with a hint naming the deleted path, as it did through the
  `UNINDEXED_SOURCE_PATH` fallback before the deletion was admitted. Source-bound entries still do
  not bear (a Go path is no Ruby source), and an edit to a file a unit still declares is owned, so
  this adds no entry to an ordinary edit. The extra entries are `LANGUAGE_FRONTIER` unknowns of
  non-Go plugins; both selectors add each one's language suite to execution (AFP-V0-2750), so
  `corvint test` and `gate-affected-select` keep giving the same decision. Failure mode: a deleted Go path now
  makes the plan `UNKNOWN` wherever another plugin has a path-open frontier entry; the selection is
  unchanged. Falsifier: a Go deletion `seed` admits that `participants` does not list among the
  unowned paths, or a path-open entry of another plugin that does not bear on it. Acceptance:
  `TestDeletedGoSourceStaysUnownedForOtherPlugins_AFPV2749` (a Ruby computed-name reader bears on a
  deleted source, a deleted `_test.go` file and a wholly deleted package, and not on an edited
  declared source; fails with `participants` testing only `deletedFixture`) and
  `TestAdmittedDeletionsStayUnownedInParticipants_AFPV2749` (`participants` lists exactly what
  `admittedDeletion` admits on a disk checkout, a sparse checkout and a graph with no disk root,
  and `seed` raises no entry for those paths). Rollback: in `participants`, call `deletedFixture`
  in place of `admittedDeletion`; deleted Go paths are Go-owned for the frontier checks again.
- **AFP-V0-2750:** (experimental under the owner's standing lane auto-accept (2026-11-06); V1-4931;
  review fix round 5, finding P1; the orchestrator's fail-closed decision; amends AFP-V0-982, the
  STR-V0-004 language set of `corvint test` and the CIN-V0-860 audit lines) Every
  `LANGUAGE_FRONTIER` the plan names bears on the change: `frontierUnknowns` names an entry only
  through a participating plugin, a reached or narrowed unit, a dirty path no plugin owns, or a
  cross-language entry of a terminal plugin, and a clean plan names none. So no non-Go frontier is
  unrelated to a changed path, and the blanket non-Go allowance SHALL be removed from
  `gateselect.AllowedUnknown`. Its `LANGUAGE_FRONTIER` case SHALL admit only
  `go:build-constraint-variants`, `go:nested-module-frontier` and a `driver:` frontier: driver units
  are make targets and CI jobs that no adapter or declared command runs, so neither a narrowed nor a
  FULL run has a suite to add for them (the `NO_SELECTABLE_TEST` rule already excludes the driver
  namespace, AZU-V0-9704). Every other `LANGUAGE_FRONTIER` whose detail is `<language>:...` with a
  plain lowercase language name and no `go:` prefix SHALL be read by `gateselect.FrontierSuite`
  for both selectors and SHALL add that language's declared suite to execution without widening Go
  selection:
  - `corvint test` (`sessiontest.Build`) adds the language to the set it runs through
    `declaredLanguage`, as it does for a `NO_SELECTABLE_TEST` unit: outside the `ci` profile the
    declared full command runs as `declared:<language>`; on the `ci` profile it is named as a check
    still required; a declared `none` records the project's no-suite assertion; and a language the
    declaration does not name leaves the run `INCOMPLETE` (STR-V0-004). The run stays `NARROWED`.
  - `gate-affected-select` (`gateselect.Select`) admits the entry and writes one
    `suite <language> <- <detail>` audit line per language, naming the first such entry, before
    the verdict; the Go verdict is unchanged. The CI PR tier runs non-Go suites outside the Go
    shards, and this requirement does not change those jobs: `host-adapters` runs the declared
    TypeScript family on every pull request, `shell-test-selected` keeps its own shell rule, and a
    language the declaration marks `none` has no suite.
  A detail with no language prefix, an empty detail, or a malformed language name is outside both
  rules and still forces FULL. `tools/shell-test-select` keeps its own shell rule and admits the
  other non-Go frontiers it admitted before. The repository declares `cfamily` as `none` in
  `.github/cishards/test-commands.json`, since its only C sources are fixtures, so a deleted Go
  source that raises a `cfamily` entry stays complete here; `tools/test-commands-check` names the
  C and C++ runners it looks for in `make gate` to hold that assertion (STR-V0-006). A historic
  tree still has no `cfamily` declaration, so `tools/selection-baseline` reads an `INCOMPLETE`
  `corvint test` dry run (exit 3 with its manifest written) as that verdict, not a failed replay,
  and records its reasons as `testIncomplete`. Failure mode: a narrowed run now carries
  each bearing non-Go language's declared suite, or its no-suite assertion; a plan naming a
  language the declaration omits is `INCOMPLETE` locally and FULL in CI through the AFP-V0-098
  shadow check. Falsifier: a plan with a non-Go, non-driver frontier whose `corvint test` manifest
  omits that language, or whose `gate-affected-select` output names no `suite` line for it.
  Acceptance: `TestFrontierSuiteRunsInCorvintTest_AFPV2750` and
  `TestFrontierSuiteNamedByGateAffectedSelect_AFPV2750` in `internal/sessiontest` (a declared Ruby
  suite whose computed reader bears on a deleted Go source runs as `declared:ruby` in a `NARROWED`
  manifest, is a check on the `ci` profile, and is named by a `suite ruby` line in
  `gate-affected-select` output with the Go verdict unchanged; both fail with the blanket allowance
  restored) and the updated `TestDriverAndShadowShareOneUnknownAllowlist_AFPV0982`; the
  replays in build-log entry `2026-11-07-selgo-fix5`. Rollback: restore the non-Go clause of
  `AllowedUnknown`, delete `FrontierSuite` and its calls, and drop the `cfamily` declaration.

### Root locators and runtime sources are not reads (V1-4283)

Measured on 2026-11-06 at `4052b8540b5fff818a819db37b55371ea5428c2c`: a one-line edit of
`docs/TICKET-PRIORITY.md` selected 117 `UNBOUNDED_READER` units under 30 causes: 53 through a
`package main` unit's non-test root locator (`cmd/corvint`, `benchmarks/runner`,
`cmd/corvint-tasks`, `tools/gate-ledger`, `tools/test-commands-run`, `tools/cem-stable-regen`), 2
through a prose literal (`internal/perfbudget`), 39 through two shell scripts the plugin marked
`shell:dynamic-source` (`script/heavy.sh`, `script/dogfood-finish.sh`) and 3 toolchain-running
shell tests with no declared read scope. None of those units reads the edited file. The
requirements below make AFP-V0-012 rule (d) and the shell plugin's source classification state
what is read, and keep every unit whose reads are genuinely unbounded, with a witness that says why;
the before and after plans are in `docs/build-log/2026-11-06-unbounded-readers.md`. The independent
review of 2026-11-07 found four of the first versions too broad (a joined path a later
`filepath.Dir` widens, a stop at every command, a line break taken as proof of text, an
environment-named source taken as external); the requirements below are the corrected rules, each
of which keeps the broader selection where its proof does not hold
(`docs/build-log/2026-11-07-unbounded-readers-review-fix.md`). The second review of 2026-11-07
found two more gaps: a `go list` whose output a later command runs (`go list ./lib | xargs -I PKG
go test PKG`) was a build-only edge, and a standard stream the program itself redirects to a pipe
made printed text a path it opens. AFP-V0-2956 to AFP-V0-2960 close them by keeping the
uncertainty (`docs/build-log/2026-11-07-unbounded-readers-review-fix-2.md`). The third review of
2026-11-07 found that a helper package imported by the command's test could still capture its
stream. A printed literal can be read back anywhere in the process, by the Go test runtime, or by
any process that runs the command, so AFP-V0-2962 withdraws the printed-text exemption rather than
narrow it a third time (`docs/build-log/2026-11-07-unbounded-readers-review-fix-3.md`).

- **AFP-V0-2950:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  amends AFP-V0-012 rule (d) and AZU-V0-9930; review fix 2026-11-07) Locating the working directory
  is not a read. An `os.Getwd` call (under the local name the file's import gives `os`) whose two
  results are bound by one `:=` or `=` statement to a local variable and a local variable or blank
  SHALL NOT make its package an unbounded reader only after every initializer and assignment is
  certified: the closed allowlist is a two-result call of the imported `os.Getwd`, a single local
  string declaration with no initializer, or a single local declaration initialized to the empty
  string literal. Arbitrary calls, parameters, other literals, unresolved receivers and all other
  write forms retain the root-locator claim, even before a conditional fallback. Every other use
  of the path variable must be (a) an
  operand of `==` or `!=` against a string literal, or (b) the first argument of a `filepath.Join`
  or `path.Join` call (under the local name the file's import gives `path/filepath` or `path`) whose
  every other argument is a string literal whose path components are plain names, not empty, `.`,
  `..` or a glob, and whose result only a read at or below the joined path consumes: the join is
  the one argument of `os.ReadFile`, `os.Stat`, `os.Lstat` or `os.ReadDir`, or the value of a `:=`
  or `var` binding of one local variable, never rebound or addressed, whose every use is such an
  argument or an operand of `==` or `!=` against a string literal (`boundedJoinConsumed`). The
  joined path becomes a root-anchored rule (c) token of the package (`/docs/guide.md`), so a change
  to the file it names (or below a directory it names) selects the package as
  `PATH_LITERAL_READER`; a change elsewhere does not. Any other use of the root (a return, an
  assignment to another variable, a struct field, an argument to any other function,
  `filepath.Dir`, a `Join` with a computed, empty, `.` or `..` argument) and any other consumer of
  the joined path (`filepath.Dir(p)`, a further join, a return, `os.Open`, whose file reports the
  path, a walk, whose callback receives it, or any other call) keeps the package a root locator
  exactly as before, as does a `--show-toplevel` literal: the subprocess that answers it reads the
  repository's Git metadata, and its output flows through text the lexical pass cannot follow. The
  planner's Go plugin (`comparisonOnlyLocators` in
  `internal/liveverify/affected/golang/locatorproof.go`) and the CI selector
  (`internal/gateselect/locatorproof.go`) SHALL apply the same proof and agree on every fixture case.
- **AFP-V0-2951:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  amends AFP-V0-012 rule (d); review fix 2026-11-07) A rule (d) chain from a root locator SHALL NOT
  follow a build-only edge, and SHALL follow every other edge. A build-only edge runs from a driver
  unit (a make target, CI job or action) to a unit whose owned paths the driver names only as the
  package patterns of `go vet` or `go list` whose standard output feeds no other command and whose
  arguments no feeder supplies (AFP-V0-2956, AFP-V0-2957; the unit's `buildPathImports`) and by no other path
  import, declared import or declared caller (TSP-V0-005): those commands read the packages without
  running any of their code or leaving a binary a later step could run, so the driver reads nothing
  a root locator in them would. `go build`, `go install`, `go run`, `go test`, `go generate` and
  every other path import stay execution edges: a later step, or a target that depends on this
  one, may run what they build. A Go unit whose non-test files declare `package main` and locate the
  root SHALL stay `locatesRoot`, so every unit that runs the command through an execution edge is
  an unbounded reader with the command as its cause. A build-only edge is still a dependency edge:
  a change to a vetted or listed unit selects the driver as before. The first version of this
  requirement stopped every chain at a command; a target that runs a repository-walking command
  over the live checkout was then selected only when its recipe or the command's code changed,
  which the review rejected. The CI selector was unchanged here: its rule (d) closure followed Go
  import edges only (AFP-V0-464) until AFP-V0-2994 added execution edges, and this requirement's
  Go-side claim held only for driver edges until AFP-V0-2990.
- **AFP-V0-2952:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  amends AFP-V0-012 rule (d); review fix 2026-11-07; superseded by AFP-V0-2962, review fix 3,
  2026-11-07) Superseded by AFP-V0-2962. This requirement exempted a `..`-climbing token that a
  file held only inside line-broken literals, each reaching only a standard stream (`fmt.Print`,
  `fmt.Printf` or `fmt.Println`; `fmt.Fprint*` or `io.WriteString` to `os.Stdout` or `os.Stderr`;
  `os.Stdout.WriteString`), as text the file prints, not a path it opens. The three reviews found
  three ways to read such text back and open it: a formatted value, a pipe in the same package and
  a helper imported into the process. Printed text also reaches every process that runs the
  command. No repository unit used the exemption.
- **AFP-V0-2953:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 2026-11-07) The shell plugin SHALL keep `shell:dynamic-source` for a `source` or `.`
  whose operand is an expansion of a name the environment gives (`$NAME`, `${NAME}`, or `${NAME`
  followed by `/`, `#` or `%` and a pattern), whether or not the file ever assigns NAME: a file
  that gives the name no value proves nothing about where its caller's value points, and a caller
  that names a repository file (`ENVFILE=lib.sh`) makes the sourcing file read it. Only a literal
  link (NSA-V0-008, AFP-V0-2954), a TSP-V0-004 fresh-directory source or the checked host-only
  operand of AFP-V0-3341 bounds a source. The first
  version of this requirement admitted such a source when the file never assigned the name and
  sourced no repository file; the review rejected it, so the former unguarded `script/heavy.sh` ENVFILE source stayed dynamic until AFP-V0-3340/3341
  introduced its runtime refusal and checked operand. An unguarded environment source stays dynamic.
- **AFP-V0-2954:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  amends NSA-V0-008) A variable that leads a `source`, `.`, `load` or run target SHALL resolve as a
  directory form when it is assigned more than once only if every assignment is a plain
  `NAME=VALUE` word with byte-identical VALUE text and the file never otherwise declares, reads into,
  appends to or iterates the name: whichever assignment ran, the value is the same. A second
  assignment with different text (`DIR=$(dirname "$0")` then `DIR=/tmp`), a `local`, `read`, `for`
  or `+=` form, or a `${NAME=...}` default keeps the target unresolved, as before. TSP-V0-004's
  fresh-directory proof still requires exactly one assignment.
- **AFP-V0-2955:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 2026-11-07) The repository SHALL declare in `.corvint/shell-read-scopes.json`
  (TSP-V0-950) the repository paths `script/qualify-tasks-basic_test.sh` (`cmd/corvint-tasks/`,
  `go.mod`, `go.sum`, `internal/`) reads outside `script/`, with the reason its toolchain run needs
  them, and `.corvint/unbounded-readers.json` SHALL list exactly the units the corrected
  AFP-V0-2950 to AFP-V0-2954 leave on the floor, each with its reason.
  `script/dogfood-cache_test.sh` declares no scope: it names the dogfood wrappers, whose chain
  reached `script/heavy.sh`'s environment-named source (AFP-V0-2953). AFP-V0-3341 now bounds that
  source; the test still has its own toolchain floor without a read-scope declaration. `script/lane-scripts_test.sh` stays recorded:
  it sources a `sed`-filtered copy of `script/heavy.sh` it writes into its temporary directory,
  a read of its own directory that no proof links (TSP-V0-004 admits no write between the
  `mktemp` and the source), so TSP-V0-950 refuses a declaration over it. `script/heavy.sh` SHALL
  keep its remote half provable under TSP-V0-004 (the payload directory variable is assigned once
  and no other function or embedded program reuses its name) and its toolchain probe a literal
  binary name (`"$sdk/go"`), so the shell plugin links or bounds every source and run target it
  holds, including the checked host-only source of AFP-V0-3341.
- **AFP-V0-2956:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 2, 2026-11-07; amends AFP-V0-2951) A `go vet` or `go list` whose standard output feeds
  another command SHALL record its package patterns as path imports (execution edges), not build
  path imports: its output feeds a command when a pipe (`|` or `|&`, not `||`) follows it, or a
  command substitution (`$(...)`, backticks), a process substitution (`<(...)`, `>(...)`) or a make
  `$(shell ...)` encloses it, at any nesting (a `sh -c` script inside such a context inherits it).
  The consumer may run what the command lists: `go list ./lib | xargs -I PKG go test PKG` runs
  lib's tests, so a root locator in lib reaches the driver. Buffered listing output can also be
  executed as a named program (`go list -f 'go test {{.ImportPath}}' ./lib > /tmp/check; sh /tmp/check`).
  A listing without a known direct consumer keeps build-only classification only for the closed
  output allowlist: default package paths, or the exact single-field `{{.Dir}}` and `{{.ImportPath}}`
  formats. The understood options are `f`, `C`, `tags`, `mod`, `modfile`, `overlay`, `compiler`,
  `gcflags`, `asmflags`, `ldflags`, `pkgdir`, `e`, `deps`, `test`, `find`, `race`, `msan`, `asan`,
  `trimpath`, `modcacherw` and `buildvcs`. Any other option or output format retains execution edges
  to every possible owner and marks the invocation computed: an emitted program may execute a
  package other than the listed input
  (`go list -f 'go test ./{{printf "%s%s" "rea" "der"}}' ./lib` runs `reader`, not `lib`).
  Do not infer that a later file consumer must be fed or expanded. This is conservative over
  arbitrary templates whether or not the scanner sees their eventual consumer. The shell scanner
  SHALL NOT take the word after `<(` or `>(` as a redirect target.
- **AFP-V0-2957:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 2, 2026-11-07) A command that `xargs`, `parallel`, or `find`'s `-exec`, `-execdir`,
  `-ok` or `-okdir` runs takes arguments the scanner cannot read. A go package command it runs
  SHALL import every owner (the pattern `...`, as an expanded pattern does; a build-only edge for
  `go vet` and `go list` unless AFP-V0-2956 applies); a make call it runs SHALL be computed (every
  target of its make file); and an interpreter it runs, a command word holding the replacement
  string that `-I`, `-J`, `-i` or `--replace` names, or a `{}` command word after `find -exec` (any
  `{` word after `parallel`) SHALL mark the site a computed invocation. An xargs option missing its
  value keeps the site computed (AZU-V0-001).
- **AFP-V0-2958:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 2, 2026-11-07) A shell or interpreter in the driver scanner's interpreter list that
  reads its program from standard input SHALL mark the site a computed invocation: one with no
  script operand and no inline program, a shell given `-s` (alone or in an option cluster) or `-`,
  as in `... | sh`, `bash -s` and a heredoc-fed `bash <<EOF`, whose body the scanner skips. A shell's
  `-o NAME` and `+o NAME` take their value; `+x`-style options are options, not the script.
- **AFP-V0-2959:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 2, 2026-11-07; superseded by AFP-V0-2962, review fix 3, 2026-11-07) Superseded by
  AFP-V0-2962. This requirement limited the AFP-V0-2952 exemption to a `package main` file, on the
  claim that a command's directory is all the code that shares its process. The claim was wrong:
  the packages the command's tests import run in the same test process.
- **AFP-V0-2960:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 2, 2026-11-07; superseded by AFP-V0-2962, review fix 3, 2026-11-07) Superseded by
  AFP-V0-2962. This requirement further required that no Go file of the command's directory give
  evidence of capturing a standard stream (a `Pipe`, `Dup2`, `NewFile` or `Output` identifier, an
  assignment to `os.Stdout`, a `//go:linkname`). The third review's imported helper
  (`capture.Read(main)`) carries that evidence outside the directory, so the check never saw it.
- **AFP-V0-2962:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 3, 2026-11-07; amends AFP-V0-012 rule (d); supersedes AFP-V0-2952, AFP-V0-2959 and
  AFP-V0-2960) No output proof SHALL exempt a `..`-climbing token from rule (d): the token gives
  the reason and, in a non-test file, the `locatesRoot` it gave before AFP-V0-2952, whatever the
  literal holding it reaches (printed or stored, line-broken or not, in a command or a library).
  Every unit that runs such a command through an execution edge is then an unbounded reader
  (AFP-V0-2951). A standard stream feeds code neither analyzer can bound. (1) Any package in the
  import closure of the command or of its test packages shares the process and can redirect the
  stream: the third review's helper reads the command's `"../config%s\n"` back through
  `capture.Read(main)` and opens `../config.go`. (2) The standard library: `fmt` imports `os`, which
  defines `Pipe` and `NewFile`, and every test binary links `testing`, which sets `os.Stdout` to an
  `os.Pipe` writer to check examples. Under the AFP-V0-2960 evidence rule every command's closure
  therefore carries capture evidence, and a closure proof would exempt nothing without a
  per-release list of standard packages proven inert. The CI selector reads only repository
  sources and cannot inspect a module or standard package at all. (3) Any process that runs the
  command, such as a make target `cd quiet && cat "$(go run .)"` or a test that runs the binary and
  opens what it printed. No import closure includes that process. A sound exemption would have to
  bound every reader of the stream, so it is withdrawn instead. Over-selection is the accepted cost;
  no repository unit used the exemption when it was withdrawn. The planner's Go plugin and the CI
  selector SHALL apply the same rule and agree on every fixture case, and the selector's scan memo
  SHALL carry no per-file exemption state (`textOnly`, `main`, `captures`), so a warm scan agrees
  with a cold one.

### Rule (d) and runtime traversals follow execution edges (V1-4983)

The fix-only review of 2026-11-07 found that rule (d) skipped Go binary consumers (V1-4983):
`Graph.unboundedReaders` followed import edges and the drivers' path imports, but no `execs` edge,
and the binary-consumer step ran before the unbounded readers were added. A command that prints
`"../config%s\n"` keeps rule (d) (AFP-V0-2962), yet a test in another package that ran it with
`exec.Command("go", "run", ".../tool")`, trimmed the output and opened that path was not selected
by an edit of `config.go`; round 3 found the same gap with an `os.Getwd` command and an unrelated
edit. AFP-V0-464 assumed that such a runner is its own unbounded reader because it runs `go`; no
scan marks that. The requirements below follow execution edges wherever a traversal follows code,
keep a test-only run one level past what it runs, as a test-only import is, and measure the cost
in `docs/build-log/2026-11-07-binary-runners.md`.

- **AFP-V0-2990:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  Amending AFP-V0-012 rule (d), AFP-V0-464 and AFP-V0-2951, a Go unit that runs the built binary of
  a unit the rule (d) closure walks SHALL be an unbounded reader whose cause is the closure's root
  locator, selected on any dirty path with an `UNBOUNDED_READER` witness, unless its own declared
  read scope bounds it (AFP-V0-023). The run may come through an `execs` edge from a path literal
  (`go run`, `go build`, a binary path), from `.corvint/test-binary-execs.json` or from a declared
  runtime edge (AFP-V0-819). In the review's case, where `tool` prints `"../config%s\n"` and a
  separate package's test runs it with `go run`, trims the output and opens that path, an edit of
  `config.go` SHALL select the test's package as well as `tool`. In round 3's case, where `tool`
  calls `os.Getwd` and hands the root on and another package's test runs it, an unrelated edit
  SHALL select that package.
- **AFP-V0-2991:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  The Go plugin SHALL record a unit's `testOnlyExecs`: the members of `execs` that only its
  `_test.go` files use. The sources are searched first, so a command a non-test file uses is never
  test-only, and an unparsed source uses every candidate. A `.corvint/test-binary-execs.json` edge
  is never test-only. A declared runtime edge that the unit's code does not already run is
  test-only, because a test file holds it. A unit whose `testOnlyExecs` is not a subset of `execs`
  is invalid; the member is part of the AFP-V0-005 projection when non-empty. The rule (d) closure
  SHALL follow a code-run edge (an `execs` member not in `testOnlyExecs`) as it follows an import,
  so the runner's importers and code runners follow transitively. It SHALL add a unit whose tests
  alone run a walked unit's binary one level past that unit, as it adds a test user, and never
  walk past it. A unit that rule (d) reaches only that way reads nothing unbounded with its own
  code. For AFP-V0-560 plugin participation it is a terminal selection, as a `BINARY_EXEC` runner
  is, so a Playwright spec that runs a root-locating Go command through a declared runtime edge
  brings no TypeScript frontier into an unrelated plan.
- **AFP-V0-2992:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  Amending AFP-V0-495, the traversal from a test-less reader of an unowned path SHALL follow the
  same edges: it walks code runners like importers and adds test-only runners one level past every
  walked unit. A test-less command's runners are the only checks of its read, as a test-less
  library's importers are. That traversal SHALL NOT select a unit whose declared read scope
  excludes the path (AFP-V0-161): its tests read nothing there, whatever code or binary they run.
  The walk still passes through the unit.
- **AFP-V0-2993:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  Amending AFP-V0-037, the dependency traversal of rules (a) and (b) SHALL walk a code-run edge as
  it walks an import edge. A unit whose code may run the binary of a command the traversal reaches
  is reached with a `BINARY_EXEC` witness, and its importers and code runners are reached from it,
  so its declared binary consumers (AFP-V0-762) and its frontier (AFP-V0-581) bear as they do for
  any traversed unit. A unit whose tests alone run the binary stays selected one edge past the
  command and is not expanded. The CI selector's rules (a) and (b) already follow transitively a
  non-test literal that names a package directory (`namers`, AFP-V0-464). Before this requirement,
  `corvint affected` and `corvint test` stopped one edge past a rebuilt command and could select
  fewer packages than CI.
- **AFP-V0-2994:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  The CI selector (`internal/gateselect`) SHALL apply the rule (d) closure of AFP-V0-2990 and
  AFP-V0-2991 over the execution edges its literal index can see. A directory is a command when a
  non-test file declares `package main`. A package that holds a path token able to name a command
  directory runs that command: from its code when a non-test file holds the token, from its tests
  alone otherwise. The token names the directory as the plugin's `commandDirectory` resolves it,
  or through any of its component runs. Each `.corvint/test-binary-execs.json` entry is a code run.
  A declaration the selector cannot apply (unreadable, oversized, malformed, or with a member that
  names no package or no command) makes every package a rule (d) unit. The selector cannot follow
  a literal to its use as the plugin does, so its set may exceed the planner's. It SHALL hold every
  planner rule (d) unit on every fixture case, and the parity tests SHALL hold the two sets equal
  where the plugin's position rule changes nothing. The scan memo SHALL carry each file's
  `package main` flag (`command`). Like the file's imports, the flag is a function of its bytes, not
  exemption state, so AFP-V0-2962's memo clause holds and a warm scan agrees with a cold one.
- **AFP-V0-2995:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  `.corvint/unbounded-readers.json` SHALL list the 24 units that AFP-V0-2990 to AFP-V0-2992 add to
  the floor, each with its chain and cause. Nineteen of them reach the floor through
  `cmd/corvint-go-test-provider`, whose import of `internal/liveverify/parentverify` locates the
  root, and a directory literal of the language manifests in `internal/langplugin` and
  `internal/langplugin/decl`. Neither analyzer can prove that literal never reaches a process. That
  one edge class accounts for nearly all of the measured widening (`docs/build-log/2026-11-07-binary-runners.md`).
  Removing it needs a precision change or an owner declaration, not a weaker rule.
  `TestPrecisionReplay_AFPV09003` keeps its bound of 86 on the heavy.sh-only plan's units beyond
  the rule (d) floor, because this record holds the floor unit by unit (AFP-V0-025).

### Additive narrowing follows every traversal class (V1-4983)

The fix-only review of 2026-11-07 (round 5) found that additive narrowing missed the code-run class
that AFP-V0-2993 added to the dependency walk. `traverseWhere` walks four edge classes, but
`reachedThrough`, which demotes a `NARROWED` record whose package the walk reaches from another
changed unit (ADN-V0-004), checked only the three import classes. Take a change that edits a
command that locates nothing and adds an unused exported function to a library whose existing
`Run` executes that command. The library kept its `NARROWED` record, and an importer that calls
`Run` but names no new declaration was excluded, although its tests observe the changed command.
The requirements below close the gap in both analyzers. They derive the walk and the check from
one list, so a later class cannot reopen it.

- **AFP-V0-3140:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  Applying ADN-V0-004's walk clause to AFP-V0-2993's code-run class, a `NARROWED` record whose
  package the dependency walk reaches by a code-run edge from another reached unit SHALL fall back with `REACHED_THROUGH_ANOTHER_CHANGED_UNIT` naming
  that unit, as it does for an import, advisory or route-dispatch edge, and the plan SHALL follow
  the package's importers. In the review's case, `harness`'s code runs `quiet` through
  `exec.Command("go", "run", ...)` or a `.corvint/test-binary-execs.json` entry. An edit of `quiet`
  together with an unused `Fresh` added to `harness` SHALL select `consumer`, which calls
  `harness.Run`.
- **AFP-V0-3141:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  A record whose package no followed edge reaches SHALL keep its narrowing. A unit whose tests alone
  run a changed command is added one level past the walk (`execUsersOf`), never through a followed
  edge. So when only `harness`'s tests run `quiet`, a change of `quiet` together with `harness`'s
  additive change keeps the record `NARROWED` and leaves `consumer` out, as `harness`'s additive
  change alone does.
- **AFP-V0-3142:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  The edge classes the dependency walk follows SHALL be one list (`traversalEdges`): imports,
  advisory imports, route-dispatch imports and code runs. `traverseWhere` and `reachedThrough` SHALL
  both take their classes from it, so a class that one follows cannot be missing from the other. A
  test SHALL add, for each listed class, one edge from a changed unit to a narrowed package. It SHALL
  require the fall-back and the selection of every importer and test user the record would exclude.
  It SHALL fail when the list changes length, until this row and the test name the new class.
- **AFP-V0-3143:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4983)
  Amending AFP-V0-2993's CI-selector clause and ADN-V0-006, the CI selector's rules (a) and (b)
  SHALL walk a command's code runners (AFP-V0-2994's `codeRunners`, declared runs included) as they
  walk its importers and namers. `attributeNarrowed` SHALL start from a narrowed package's code
  runners as well as its referencing importers and namers, because a record prunes import edges
  only, as the planner's `follows` does. The plugin never narrows a `main` package (ADN-V0-004), so
  that start matters for a stale or forged receipt, which the selector does not trust to prove it.
  Before this requirement, a run declared in
  `.corvint/test-binary-execs.json` was no namer edge. Once the runner's own path was narrowed, a
  changed command therefore missed the runner's importers. On the review's case, with the record
  `NARROWED` as the planner emitted it before AFP-V0-3140, `SelectStructural` SHALL select every
  package the planner selects. `Select` keeps the whole attribution and takes the same walk, which
  can only add packages.
### Shell run targets and conditionals keep their commands (V1-4283)

- **AFP-V0-3144:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 6, 2026-11-07; amends TSP-V0-960 in `docs/specs/test-selection-precision-v0.md`) The
  shell plugin MAY leave a computed run target or interpreter operand (TSP-V0-960) unexpanded when
  its file name is literal (no `$`, backquote or brace), carries no owned shell suffix, and is the
  file name of no shell unit's file (an owned extensionless file with no shell shebang has no unit,
  and an edit of it is `UNINDEXED_SOURCE_PATH`, AFP-V0-2205). No value of such a target can link an
  edge or build a script name, so a 64-value bound that cuts its values drops nothing, and the unit
  SHALL NOT become `shell:dynamic-source` for it; `script/heavy.sh`'s toolchain probe `"$sdk/go"` is
  one (AFP-V0-2955). A target whose file name an owned extensionless script has (AFP-V0-2205), such
  as `"$dir/check"` beside `script/check`, SHALL be expanded as TSP-V0-960 requires: each fully
  literal value that names the script is an import edge, so `for dir in script; do "$dir/check";
  done` imports `shell:script/check` and an edit of `script/check` selects the tests that reach the
  caller, and a value bound that cuts its values makes the unit `shell:dynamic-source`.
- **AFP-V0-3145:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 6, 2026-11-07; amends NSA-V0-008 in `docs/specs/native-shell-affected-test-v0.md`) The
  shell lexer SHALL take `[[` as opening a conditional expression, whose `&&`, `||`, `|`, `<`, `>`
  and parentheses belong to the expression and not to the command list, only in command position:
  the first word of a command, or a word that only the reserved words `if`, `while`, `until`, `!`,
  `time`, `then`, `do`, `else` and `elif` precede in it. A `;`, `&&`, `||`, `|`, newline, `{`, `(`,
  case arm or command substitution starts a new command. The expression ends at the first `]]`
  after the `[[`. A `[[` in any other position is an argument (`echo [[ marker && . "$ENVFILE"`):
  the operator after it SHALL still end the command, so the next command is scanned, an
  environment-named source there keeps `shell:dynamic-source` (AFP-V0-2953) and a literal source
  keeps its edge.
- **AFP-V0-3146:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 7, 2026-11-07; amends TSP-V0-960 in `docs/specs/test-selection-precision-v0.md`) A
  name that a file gives more than 16 values (TSP-V0-960's per-name bound) SHALL be a cut, as the
  64-value bound is: the expansion stands the unknown part in for every value the file gives, so the
  unit SHALL set `UnboundedReads` to `shell:dynamic-source` (a non-test unit also `LocatesRoot`)
  rather than read the unknown part as an environment input. A test that runs `"$dir/check"` from
  `for dir in a b c d e f g h i j k l m n o p script` beside an owned extensionless `script/check`
  (AFP-V0-3144) SHALL then be selected by an edit of `script/check` and by an edit any dynamic
  source `script/check` holds may read, such as a configuration file it sources through
  `. "$ENVFILE"`. A name given 16 values or fewer is expanded and links its values as before.
- **AFP-V0-3147:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 7, 2026-11-07; amends TSP-V0-960) Every other bound of that expansion that drops values
  the file gives SHALL be a cut in the same way: depth 4 reached through a variable chain, a nested
  `-`, `:-`, `=` or `:=` default, or a `+` or `:+` alternative, and the per-name or 64-value bound
  reached while expanding a command string held in a variable (`sh -c "$cmd"`), whose dropped strings
  may run scripts. An unknown part that drops nothing the file gives (a name the file never sets, a
  positional or special parameter, a command substitution, an operator the model does not follow, an
  empty `:+` alternative) is no cut and keeps TSP-V0-960's treatment. A name whose value refers to
  itself reaches depth 4 through that cycle and is a cut too, unless AFP-V0-3149 unrolls it.
- **AFP-V0-3148:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 7, 2026-11-07; refines TSP-V0-960) The per-name bound SHALL count distinct values: a
  value the file gives a name more than once, verbatim (the same word list in several `for` loops),
  expands to the same values each time and SHALL count once, so a name given 16 or fewer distinct
  values stays expanded and bounded however often it repeats them. Seventeen distinct values remain
  a cut (AFP-V0-3146).
- **AFP-V0-3149:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4283;
  review fix 7, 2026-11-07; refines TSP-V0-960 and AFP-V0-3147) A value of a name that refers to that
  name SHALL be expanded once, with no cut, only when every self-referential assignment
  belongs to this closed allowlist:
  - the plain identity `$name` or `${name}`;
  - a standalone `-`, `:-`, `=` or `:=` default with a literal operand containing no `$` or
    backquote (`dir=${dir:-script}`);
  - a plain reference with exactly the working-directory prefix `$PWD/` or `${PWD}/`
    (`corvint_bin="$PWD/$corvint_bin"`), with no suffix, whose complete bounded expansion is
    exactly one unknown part followed by `/`. Other prefixes and appended suffixes are unproven:
    wildcard-prefixed extensionless execution targets are not resolved by `constructed`.

  Each reference takes all non-self-referential values, every allowed default's literal operand,
  and the unknown part for earlier values. Thus one default cannot discard another default's
  reachable target. The unrolled value expands at its name's depth, because its reference cannot
  recur on itself. References inside opaque command substitutions or backquotes do not recurse
  through the value expander and SHALL NOT be classified as self-reference cycles; they retain
  TSP-V0-960's existing opaque-result treatment. Existing working-directory normalization chains stay within depth 4 and retain their edges and
  constructed names. Any self-reference outside this allowlist SHALL retain the dynamic-source
  protection of AFP-V0-3147, whether or not expansion reaches a numerical bound. This includes
  composed alternatives (`x=${x:-script}; x=${x:+$x/check}`), unknown transformations
  (`x=${x%/unused}`), unknown-prefix references with suffixes (`x="$PWD/$x/check"`), literal
  wrappers, nested self-references and cycles through other names. A prefix that adds a directory
  (`x=check; x="$PWD/script/$x"`), an opaque command-result prefix, or an in-file `PWD` value
  that adds a directory SHALL retain the same protection. Unknown prefix forms fail closed.
  Failure mode: discarding a default or certifying an arbitrary braced reference can omit a
  reachable extensionless script and its dynamic sources. Acceptance: the reported default/alternative
  composition, prefix-directory composition and unknown prefix/transform forms select the wrapper
  for configuration and target changes; composed defaults and plain working-directory normalization
  preserve the literal execution edge. Rollback: disable this shortcut
  and retain dynamic-source protection for every self-reference; never restore unchecked unrolling.

### Live test tier (V1-4815)

- **AFP-V0-2700:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4815)
  A Go test that reads the live repository at HEAD or builds release binaries MAY join the live
  test tier by calling `testsupport.RequireLiveTier(t)` as its first statement. The helper SHALL
  run the test by default, and SHALL skip it, naming AFP-V0-2700 and the job that runs it, only when
  the environment holds exactly `CORVINT_SKIP_LIVE_TIER=1` and the test binary was built without the
  `live` build tag (a tagged binary always runs the tier). Every run that does not set the variable
  (local `go test`, `corvint test`, the consumers of `.github/cishards/test-commands.json`, `make
  gate`, batch-precheck and nightly gates) therefore runs the tier, and a change that breaks a live
  test fails there, before the merge queue (V1-4923). A live-tier test SHALL keep passing when run;
  the tier changes where it runs, never what it asserts. A test that selection or a gate names as always selected, such as
  `TestOwnershipAuditRatchet_AZU_V0_002` (AZU-V0-002), SHALL NOT join the tier.
- **AFP-V0-2701:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4815)
  The tier SHALL be discovered from source, never listed by hand: `cishards.LiveTests` lists each
  top-level `TestXxx` in a tracked root-module `_test.go` file (outside `testdata`, `vendor`,
  hidden and `_` directories and nested modules) whose body calls `RequireLiveTier` through a
  selector, grouped by package. `make live-test` runs `tools/live-test-run`, which runs each
  package's tier with `go test -tags live -count=1 -timeout T -run '^(A|B)$'`, exits 1 on any
  failure and 2 on an unreadable or empty tier. `live-test` is not a `GATE_STEPS` entry: `make gate`
  and the nightly release gates (which run `make -k gate`) already run the tier through `go-test`.
  `script/batch-precheck.sh` runs `make live-test` as an extra target before every batch push.
- **AFP-V0-2702:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4815)
  PR shards SHALL exclude the tier: the Go test step of the `go-product-shard` job in
  `.github/workflows/ci.yml` sets `CORVINT_SKIP_LIVE_TIER: "1"` (the confirmation reruns of
  `.github/workflows/main-miss.yml` repeat that step's setting, CIN-V0-7922), no other line of the workflow or of
  `.github/cishards/test-commands.json` sets it, and no `go test` line passes a `-tags` value naming
  `live`, so every live test skips in the shards and runs everywhere else. The
  merge queue SHALL run the tier in a `go-live` job (`make live-test`) on `merge_group` events,
  which the required `go-product` result requires to succeed there and to be skipped on other
  events. The job runs without the race detector, which the PR shards used for these tests
  before; a race in a live-tier test surfaces only where `-race` runs it. The workflow half takes effect only after the owner's ci-control-plane review of its own
  PR; until then PR shards run the tier as before.

### Narrowing-input guard and sized shard matrix (V1-4930, V1-4934)

- **AFP-V0-2720:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4930;
  amends AFP-V0-098 and AFP-V0-933) `narrow.sh` SHALL force FULL for a `.github/` change only when
  the range BASE..TESTED_MERGE changes a trusted narrowing input: a path the trusted narrowing reads
  or executes. `github-guard.sh`, beside `narrow.sh` in the trusted checkout (the
  `CORVINT_PR_TOOL_SOURCE` tools of a pull request, the queue base's `forward-rows` of a merge-queue
  entry), names the inputs: `.github/forward-rows`, `.github/cishards`, `.github/testconfine`,
  `.github/actions`, `.github/workflows/ci-forward-bar.yml`,
  `.github/workflows/ci-control-plane.yml`, and the narrowing sections of
  `.github/workflows/ci.yml` (AFP-V0-2721). It reads the range with
  `git diff --name-only -z --no-renames` over those pathspecs (raw NUL-separated paths, so a
  non-ASCII path is never display-quoted away, and both sides of a rename), prints `0`, or `1`
  followed by the changed inputs one per line, or `unreadable` and its reason, and exits 0 in every
  case. `narrow.sh` records `0` as no `.github/` reason; `1` as the FULL reason "the change touches
  .github/ narrowing inputs (AFP-V0-2720): INPUTS", the first five inputs also in the record's
  `githubInputs` list; and anything else (`unreadable`, a missing guard, a guard that exits
  non-zero, a base that was not proven) as the unreadable FULL reason, as before. Every other
  `.github/` path (another workflow, `ci-cadence`, `macos`, `flake-report`, `nightly-signal`,
  `gate-reuse`, `qualifications`, a document) does not force FULL: such a change narrows when every
  other AFP-V0-098 condition holds (a MET verdict, the driver a superset of the shadow). The tested
  tree's copies of the guard, of its list and of ci.yml are never read for the decision: the list
  lives in the trusted copy, and the compare reads Git objects of both revisions.
- **AFP-V0-2721:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4930)
  For `.github/workflows/ci.yml` the guard SHALL compare sections, not the file. When
  `git diff --quiet` says the file changed, it reads both revisions with `git show` and compares,
  for each of `docs-plan`, `narrowing-verdict`, `shard-plan`, `go-product-shard`,
  `ci-tested-tree-record`, `ci-narrowed-tree-record` and `go-product`, the job's block (its
  two-space key line to the next two-space key or top-level key), and, as the section `-`, the text
  outside the members of `jobs:` (every top-level key: `on`, `concurrency`, `permissions`, `env`),
  naming each differing section as `.github/workflows/ci.yml (NAME)`; another job's block may
  change, be added or be deleted. It fails closed: a YAML anchor (`&name`) in either revision is a
  change (`(a YAML anchor)`), since an anchor lets one block rewrite another; a `jobs:` key that is
  not a plain block mapping compares the whole file; a job key not written as exactly two spaces,
  the name and a colon leaves its lines in the preceding section, so a guarded block that moves or
  vanishes differs from the base; a deleted or renamed ci.yml compares as empty; an unreadable base
  file is `unreadable`.
- **AFP-V0-2722:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4930)
  Fault-injection evidence. Tests SHALL hold, through the real `narrow.sh`, `github-guard.sh` and
  git over a repository, that a pull request that edits `narrow.sh`, one that edits the
  `test-confine` wrapper and one that edits the selection line of the `go-product-shard` tests
  step each record FULL naming that input as the one `.github/` reason, and that one that adds an
  unrelated workflow, one that edits `ci-cadence` data and a document, and one that edits another
  job of ci.yml each record NARROWED with an empty `githubInputs`. The merge-queue path
  (`mq-narrow.sh`, then the same `narrow.sh`) applies the same guard over the queue range.
- **AFP-V0-2723:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4934)
  `cishards.Size` (`SizeFrom`) SHALL return the fewest shards from `min` to `max` whose AFP-V0-590
  balanced placement of the selection (`SelectFromParallel`, at the shards' `go test -p`) keeps
  every shard's predicted wall time (the AFP-V0-2181 `Wall` over the parallelism) within a budget
  in milliseconds, or within the longest unit of the `max`-shard placement when that unit alone
  exceeds the budget (a whole package no slice file splits cannot be brought under the budget by
  any count; a split package's slices are its units, so a count too small to split it is not
  accepted at the whole package's cost); `max` when no count does; `min` for a selection that
  names no package of the universe; and `max` for a cost table the placement would discard, so a
  job is never traded on an unpriced guess. The helper takes `--size-budget-ms MS` with
  `--select FILE` (`--min-shards N`, default `MinNarrowedShards` = 2; `--shards` as the maximum;
  `--parallel`) and prints the count alone; a refusal is an error, never a count. The workflow
  passes `DefaultWallBudgetMs`, 400 s, the AFP-V0-060 slice bound, so a sized shard is never
  planned longer than the longest slice a full shard runs; the floor of two bounds the fallback
  (half the suite at the shards' parallelism when every shard's own gate records FULL).
- **AFP-V0-2724:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4934;
  amends AFP-V0-590 (4) and AFP-V0-591) The `shard-plan` job of `.github/workflows/ci.yml` SHALL
  size the `go-product-shard` matrix of a pull request before any shard starts. It runs only for a
  same-repository `pull_request` with `CORVINT_PR_NARROWING` on and a MET verdict, and it needs only
  `narrowing-verdict`, never `docs-plan`, so its checkout, builds and narrowing run beside docs-plan
  rather than after it. It reads no docs-plan output: on a DOCS or REUSE decision no consumer reads
  its outputs (`go-product-shard` does not start, `go-product`'s AFP-V0-591 guard requires no
  marker and `ci-narrowed-tree-record` does not run), so its count is unused there. It resolves and builds the trusted tools as a shard does (`pin-main`,
  the pinned planner, selector, driver and shadow, `ci-shards` and `test-confine` from the tested
  checkout) and, after `pin-lag.sh`, runs the trusted `shard-plan.sh` from the
  `CORVINT_PR_TOOL_SOURCE` checkout. `shard-plan.sh` runs `narrow.sh` beside it once, as shard 0 of
  `FULL_SHARDS` (16) with every input a shard's gate gets, and only on a NARROWED record sizes the
  record's `selected` with `ci-shards --shards FULL_SHARDS --min-shards MIN_SHARDS (2)
  --size-budget-ms WALL_BUDGET_MS (400000) --parallel SHARD_TEST_P (4)`; it writes the step
  outputs `count` and `matrix` (the JSON list `[0, …, count-1]`), keeps `FULL_SHARDS` for a FULL
  decision, a missing or unreadable record or selection, a sizing failure and a count outside
  1..FULL_SHARDS, and never fails the job. The job's outputs default to sixteen on a failed step or
  a skipped job, and `go-product-shard` takes
  `shard: fromJSON(needs.shard-plan.outputs.matrix || '[0, …, 15]')`, so a `main` push keeps sixteen
  shards (a `merge_group` entry is sized by AFP-V0-3260). `SHARDS` stays `strategy.job-total` in every shard step, so the
  complete-universe partition (AFP-V0-022), the balanced placement (AFP-V0-590), each record and
  each coverage marker name the sized count, and `go-product`'s AFP-V0-591 guard and
  `ci-narrowed-tree-record`'s `shards=` read `needs.shard-plan.outputs.count || '16'`. The shards
  decide for themselves: a shard whose own gate records FULL runs its complete-universe partition
  over the sized matrix, so no package is lost and the superset rule is unchanged; the plan job's
  own record is retained as `ci-shard-plan`, never as `ci-narrowing-*`. The narrowing pins
  (`CORVINT_PR_TOOL_SOURCE`, `CORVINT_TEST_SHADOW_SOURCE`, `CORVINT_PR_SAMPLE_K`,
  `CORVINT_PR_SAMPLE_SEED`) move to the workflow `env`, which both jobs read unchanged. Wall-clock
  budget: a sized shard is planned within 400 s of predicted test wall time (or its longest unsplit
  unit), the bound a full shard's slices run under, plus the shard's fixed setup (about 110 s
  measured on run 42212454082). The plan job (about 80 s: the median of the same steps in the
  sixteen shards of that run, 56 s to 89 s) starts when `narrowing-verdict` ends (17 s into that
  run) and runs beside docs-plan (which ended at 72 s), so the first shard starts at the later of
  docs-plan and narrowing-verdict plus the plan job: about 100 s into the run, at most about 110 s,
  instead of 72 s unsized. A sized run with the same predicted longest shard therefore finishes
  about 30 s later than the unsized run (650 s on that run), in exchange for its fewer jobs; a plan
  job that waited for docs-plan would start the first shard at about 154 s.
- **AFP-V0-2725:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4934;
  amends AFP-V0-099 and AFP-V0-734) Consumers SHALL accept the selection run's own shard count.
  `row.jq` admits one count `$m`, named by every readable selection document and narrowing record
  of the selection run, when it equals the full matrix `$n` or a record with that count says
  NARROWED; the narrowing records and selection documents then validate against `$m` and must cover
  shards 0..`$m`-1, a pull-request row's outcomes take `$m` and a queue row's outcomes the full queue
  run's `$n`, and the row records `selectionShards`. Any other count fails the shard-count shape, as
  before. `tools/ci-reuse-plan` admits a narrowed record (`corvint-ci-tested-tree/2`) of any count
  from 1 to 64 when every `go-product-shard (i)` job of that count, `docs-plan`, `narrowing-verdict`
  and `go-product` passed, and its REUSE decision names that count in `shards` with one record per
  shard; a full record still needs the asked count. The docs-plan REUSE step accepts a decision
  whose `records` length equals its `shards`, and whose `shards` equals `REUSE_SHARDS` unless the
  scope is NARROWED.
- **AFP-V0-2726:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4934)
  Every isolated helper build in `.github/workflows/*.yml` (a run step that sets a variable to a
  `$RUNNER_TEMP/...` module directory, copies `.github/cishards/` or `.github/testconfine/` files
  into it with `cp ... "$VAR/"` and `cp ... "$VAR/cmd/"`, and writes its `go.mod` with `printf`)
  SHALL copy every file its packages and their `//go:embed` directives need. A Go test in
  `.github/cishards` reads every workflow, attributes every `cp .github/cishards/` and
  `cp .github/testconfine/` line to such a module (an unattributed one fails), replays each
  distinct module from the checkout into a temporary directory, checks that every `//go:embed`
  pattern of every copied Go file names a copied file, and runs `go vet ./...` there and
  `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...`, with the same `GOENV=off`,
  `GOWORK=off`, `GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off` and empty `GOFLAGS` the
  workflows set. Because `./...` skips `.github` and the isolated modules do not copy this test,
  the `go-static` job runs it in the checkout beside the AFP-V0-2701 and AFP-V0-2702 tests, on
  every pull request, merge-queue entry and main push that runs go-static.

- **AFP-V0-2790:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5235; decision 0594
  item 8) A pull-request shard SHALL be able to derive its packages from the layers of
  `tools/import-ratchet/areas.json`, longest prefix first as the import ratchet maps them. The
  selected areas SHALL be every area holding a changed path, then, to a fixpoint, every entry area,
  every area of a strictly higher layer than a selected one, and the importing area of a baselined
  edge (`tools/import-ratchet/baseline.json`) into a selected one. Beside those areas it SHALL select
  every unbounded reader (`.corvint/unbounded-readers.json`), every test-only package the manifest
  does not map, and every package whose tests import a selected package, whose directory or
  declared read scope (`.corvint/test-read-scopes.json`) holds a changed path, or whose test string
  literals name a changed path or a directory of two or more segments above it. The plan SHALL be
  FULL, with its reason, when a changed path is not clean, lies under `.github`, is one of the
  derivation's inputs (the manifest, the baseline, the unbounded and read-scope declarations,
  `go.mod`, `go.sum`), or maps to no area; when a production package has no area, imports a package
  with no area, or imports against the layer direction outside the baseline; when a package of the
  shard universe (`go list ./...`) is not in the scanned tree; when no path changed; when every area
  is selected; or when the selection names no package. Every doubt fails open to more tests, never
  fewer. The derivation is `PlanLayers` in `.github/cishards/layers.go`, run by
  `.github/cishards/layerplan`.
- **AFP-V0-2791:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5235; amends
  AFP-V0-097) A `pull_request` shard of `go-product-shard` whose narrowing verdict is not MET and
  whose docs plan is neither DOCS nor REUSE SHALL run the layer plan of AFP-V0-2790 over the tested
  merge's first-parent diff and the pull request's own range, built in its own isolated module like
  the other helpers (AFP-V0-2726). On a LAYERS plan it SHALL place the selection with `ci-shards
  --select` at the tests step's `-p` (AFP-V0-540) and retain a `corvint-pr-narrowing/0` record
  (`mode` NARROWED, `placement` BALANCED, `source` `layers`, reason code `layers`) as the shard's
  `ci-narrowing-<index>` artifact, which the AFP-V0-099 record never uploads beside it. The tests
  step SHALL run the layer placement only when that record was retained and the placement it
  recomputes from the record's selection equals the record's executed set; on a difference it SHALL
  run the union, and on an unreadable record or placement the whole shard. Any failure of the layer
  step SHALL leave the whole shard. A shard whose layer step chose LAYERS SHALL report `layers`
  LAYERS, and `ci-tested-tree-record` SHALL NOT record that run's tree as fully tested.
- **AFP-V0-2792:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5235) A drift check
  SHALL fail when a production Go package of the tree has no area, when a manifest prefix holds no
  package, when a non-test import runs against the layer direction outside the baseline, when a
  shard table (`.github/cishards/package-costs.json`, `test-slices.json`,
  `test-split-allow.json`) cannot be read or names a key outside the module, when one of those
  tables, an unbounded-reader unit or a read-scope package names a production package of the tree
  that has no area, and when `.github/workflows/ci.yml` loses a line that wires the layer selection.
  A shard-table row for a package the tree no longer holds is the cost tables' own staleness and
  selects nothing here. The check is `LayerDrift` in `.github/cishards/layers.go`; the `go-static`
  job runs it on the checkout with the AFP-V0-2701, AFP-V0-2702 and AFP-V0-2726 tests.
- **AFP-V0-2793:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5235) The layer step of
  shard 0 SHALL append the plan to the job's step summary: the mode and each FULL reason, every
  changed path and its area, the selected areas and why each was selected, the skipped areas, and
  the packages selected outside the selected areas and why. A shard that falls back SHALL say why in
  its log, and shard 0 also in the summary. `push` runs on `main` and `merge_group` entries SHALL
  NOT run the layer step: their shards, the merge queue's deciding full suite among them, are
  unchanged.

- **AFP-V0-3260:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4353;
  amends AFP-V0-2724) The `shard-plan` job SHALL also size the `go-product-shard` matrix of a
  `merge_group` entry whose base is `refs/heads/main`, when `CORVINT_MQ_NARROWING` is on and the
  verdict is MET. Its `pin-main` step resolves `origin/main` as the shards do, and its plan step takes
  `shard-plan.sh` and `pin-lag.sh` (`git archive` of `.github/forward-rows`) from the same commit the
  shards' queue gate takes `mq-narrow.sh` from: `QUEUE_BASE` when it is on `origin/main`, else its
  merge base with `origin/main`, never the entry. A copy without `mq-narrow.sh` fails the step, which
  keeps sixteen. With `QUEUE_BASE` set, `shard-plan.sh` runs `mq-narrow.sh` instead of `narrow.sh`,
  with the queue variables a shard's gate gets and `MQ_DELTA` empty, so its selection is the whole
  queue range: a superset of every shard's own selection, which a stacked entry's delta can only
  narrow, so the sized count never undersizes a shard. It prices placement at the queue shards'
  `SHARD_TEST_P` (1), by the same expression the gate and tests steps use. A queue entry that docs-plan
  decides DOCS or REUSE starts no shard, as before. The full fixed-count paths stay sixteen: the
  docs-plan `REUSE_SHARDS`, `ci-tested-tree-record` (which runs only when all sixteen shards record
  FULL) and the forward-row collector's `SHARDS`. `row.jq` (amending AFP-V0-2725) gives a queue row's
  outcomes the one count every readable outcomes document of the queue run names, when it is within
  1..`SHARDS`, and still requires them to cover shards 0..count-1: a sized queue run whose shards all
  fall back to FULL ran the complete universe over that count, so it is a complete row, not a false
  INCOMPLETE that counts toward the narrowing kill switch. Any other count keeps `SHARDS`.

- **AFP-V0-2360:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-0643, owner direction 2026-11-03) `internal/companionrelease` SHALL be declared in
  `.corvint/test-read-scopes.json` (AFP-V0-023) and leave `.corvint/unbounded-readers.json`. Its
  tests that exported the enclosing checkout's `HEAD` through Git SHALL instead export one
  disposable fixture repository per test binary (`currentSourceFixture`): the Tasks subset
  (`tasksExportFiles`, `tasksExportPrefixes`), `.gitattributes`, `.gitignore` and
  `extensions/vscode/` copied from the working tree, the repository's own ignore rules applied,
  committed with `closedGitEnv`, no hooks and fixed identities, outside the repository root. The
  production `exportSource`, `tasksExport` and every assertion are unchanged; the content is the
  working tree's bytes of the declared paths, so in CI's clean checkout it is `HEAD`'s. Builds from
  the repository root pass `-buildvcs=false` and read only declared entries.
- **AFP-V0-2361:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-0643; amended in batch-1107x: the later rescue-c fail-closed decision PUB-V0-671 keeps this
  package on the `UNBOUNDED_READER` floor with no read-scope declaration, pinned by
  `TestPUBV0671HostArchiveProofKeepsTheUnboundedFloor`; the disposable-repository rule below still
  holds) `conformance/release-artifact-v0` SHALL be declared the same way. Its tests that ran
  Git against the enclosing checkout SHALL run it against a disposable repository: the shared
  archive repository for destination validation, and one committing the package's own
  `manifest.json` for the cancelled archive build; fixture repositories are created from a
  temporary parent directory, never with the checkout as Git's working directory. Plain reads of
  committed files stay `../..` reads of declared entries, and the two evidence trees the
  historical-version sweep walks (`.agent-evidence/`, `benchmarks/results/`) are declared whole so
  the sweep keeps its strength.
- **AFP-V0-2362:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-0643) The darwin/arm64 Corvint host archive proof (`TestCorvintHostArchivePartialProof`),
  which exports and builds the checkout's `HEAD` through its `.git`, SHALL run only when
  `CORVINT_HOST_ARCHIVE_PROOF=1`, which the `release-gates` workflow's legs set, and SHALL skip
  naming the variable otherwise. It is the one read outside the package's declaration and runs
  only in a whole-suite release gate, never in a planned selection.
- **AFP-V0-2363:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-0643; amended in batch-1107x: in effect for `internal/companionrelease` only, since
  `conformance/release-artifact-v0` stays on the floor under PUB-V0-671) With the declarations of
  AFP-V0-2360 and AFP-V0-2361, `corvint affected` SHALL NOT
  select either package for a dirty path outside its subtree and declared entries (no
  `UNBOUNDED_READER` witness), and SHALL still select it, with `DECLARED_READ_SCOPE`,
  `PATH_LITERAL_READER`, `BINARY_EXEC` or a dependency witness, for a path inside them. The
  measured per-merge saving is retained in build-log entry `2026-11-03-floor-typed-reach`.
- **AFP-V0-2370:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-2744) `corvint test` SHALL narrow a Go package of the allow-list `typedReachPackages`
  (`cmd/corvint`, `internal/tasks/cli`, `internal/tasks/store`) that the plan selects by
  `DEPENDENCY_PATH` to the test functions a type-checked call graph of its host test binary
  (`internal/liveverify/affected/golang/typedreach`) cannot prove unable to reach the change.
  Every other package, and every allow-listed package any AFP-V0-2372, AFP-V0-2374 or AFP-V0-2377
  condition refuses, keeps its whole-package selection with the refusal named.
- **AFP-V0-2371:** (experimental; V1-2744) The graph SHALL load every module package of the test
  binary from source under the executor's build configuration, type-check it with
  `go/types` (standard-library packages from that configuration's `GOROOT` without bodies), and give each function or
  method body, with its function literals, an edge to: every function it calls or names as a
  value; every method of every module named type structurally inside a value it converts to an
  interface (call arguments, assignments, returns, composite elements, sends, comparisons,
  explicit conversions, `append`) or passes as a type argument, which covers standard-library and
  reflective calls; every module method of a name it calls on a type parameter; and the code a
  package variable it mentions holds. A package variable initializer's calls run at
  initialization; the functions, literals and converted values it only stores, and those an
  `init` function only assigns to a package variable, are held by that variable. Source discovery
  SHALL use the configuration's cgo setting; cgo files it selects are refused by AFP-V0-2372.
  Build constraints (`//go:build`, legacy `// +build`, file-name suffixes) SHALL be evaluated
  under the executor's exact build configuration (`typedreach.ProbeConfig`): `go env GOFLAGS`
  and the `context` of `go list -e [-tags, -race, -msan, -asan] unsafe`, run with the
  environment and `go test` flags the run uses (`sessiontest.GoExecutor`: the declared Go
  environment and flags, or the CI profile's), so `GOFLAGS` from the environment or from
  `go env -w`, `CGO_ENABLED`, `GOOS`, `GOARCH`, `GOEXPERIMENT` and feature levels such as
  `GOAMD64` are read as the go command reads them. The configuration is `GOROOT`, `GOOS`,
  `GOARCH`, `CgoEnabled`, `Compiler`, `UseAllFiles`, build, tool and release tags; its identity
  (`sha256:` of its canonical encoding) SHALL be named in every narrowed reason, and the
  executing shard recomputes the plan under its own environment, so a run whose configuration
  differs from the planner's refuses the supplied plan. A `go test` flag or `GOFLAGS` entry
  the model does not classify (any build flag other than `-tags`, `-race`, `-msan`, `-asan` and
  `-mod=readonly|mod`, such as `-toolexec`, `-overlay`, `-gcflags`, `-pgo`, `-coverpkg`,
  `-mod=vendor`, a switch with an explicit value such as `-race=1`, `-race=false` or `-race=true`,
  a build switch (`-tags`, `-race`, `-msan`, `-asan`) set both in `GOFLAGS` and in the flags, or a
  positional argument; the explicit-value and both-places forms are disabled for 1.0), a configuration
  that cannot be read, or a compiler other than `gc` SHALL keep every allow-listed package whole,
  naming that the executor build configuration cannot be read. As in the go command, a flag's
  last occurrence wins. Without a configuration (`typedreach.Load`, `LoadBase`) every explicit
  constraint SHALL still refuse narrowing with `UNMODELLED_SOURCE`.
- **AFP-V0-2372:** (experimental; V1-2744) The always-run code is every module package's
  initialization (variable initializer calls and `init` bodies) and `TestMain`, less each
  `TestMain` `if` statement without `else` whose condition requires `os.Args[N] == "C"` (N at
  least 1, C a non-empty constant not starting with `-`, alone or in a conjunction) and whose body
  ends by calling `os.Exit`: `go test` passes the binary only `-test.*` flags, so the branch runs
  only in a child the binary starts as itself, which only a process start can do, and that start
  keeps its test by AFP-V0-2373. The condition itself runs in the parent and stays always-run. When it reaches the change the package SHALL stay whole with
  `ALWAYS_RUN_REACHES_CHANGE`, and when it starts an unproved process with
  `ALWAYS_RUN_STARTS_PROCESS`. A module package with cgo, assembly or other non-Go source, a
  `//go:linkname` directive, an import outside the module and `GOROOT`, or any type error SHALL
  keep the package whole with `UNMODELLED_SOURCE` or `TYPE_CHECK_FAILED`.
- **AFP-V0-2373:** (experimental; V1-2744) A test function (`Test`, `Benchmark`, `Fuzz`, `Example`
  names `go test` runs) SHALL be kept with `REACHES_CHANGE` when its closure reaches a changed
  declaration (a changed function by edge, a changed constant, variable or type by mention, a
  changed type by any expression of a type holding it), and with `STARTS_PROCESS` when its closure
  may start a process: any use of package `os/exec` (a `Cmd` however made, by `Command`,
  `CommandContext`, `new`, a literal or a variable declaration, and its `Start`, `Run`, `Output`
  or `CombinedOutput`), `os.StartProcess`, `syscall.Exec`, `ForkExec`, `StartProcess`,
  `plugin.Open`, or any of these taken as a value, whatever the program: a constant `git` or shell
  can still run module code through configuration, aliases or hooks. The changed set is closed
  over declarations: a constant, type or variable whose type, value or type parameters name a
  changed constant or type, in any package, and each later member of a changed constant's group,
  is changed too; a function's signature (an array length, a parameter type) counts as part of the
  function. Every other test function SHALL be dropped.
- **AFP-V0-2374:** (experimental; V1-2744) A dropped test whose closure reads a package variable
  a kept test's closure may write SHALL be kept with `READS_STATE_A_KEPT_TEST_WRITES`, to a
  fixpoint. A dropped test whose closure may write a package variable a kept test's closure reads
  SHALL be kept with `WRITES_STATE_A_KEPT_TEST_READS` in the same fixpoint, whatever the order
  the tests run in: unchanged setup that sets a flag a kept test branches on decides whether the
  kept test reaches a broken branch, so the kept test run alone could pass where the package
  fails. Such a writer's reads count as a kept test's reads in turn; its writes count as a kept
  test's writes only once its own closure reads state a test kept by `REACHES_CHANGE`,
  `STARTS_PROCESS` or `READS_STATE_A_KEPT_TEST_WRITES` may write, since until then it writes at
  head what it wrote at base. While any test is kept, a dropped test whose closure calls a
  process-wide setter (the `processState` functions below, called or taken as a value) SHALL be
  kept that way too, and so keeps the package whole, since that state has no per-reader pseudo
  variable and no kept test can be proved not to read it; a file write at a constant path also
  writes the file-system pseudo variable, so it is kept only when a kept test may read files.
  A write is an assignment, increment, address-taking, or `append`/`copy`/`clear`/`delete`
  destination rooted at the variable, and for a module variable also a pointer-receiver method
  call on it or passing it, when of map, slice, pointer, channel or interface type, as an argument,
  through any selector, index, slice, dereference or type assertion; the
  read-only methods of `regexp.Regexp`, `strings.Replacer` and the template types' execution are
  not writes (`sync.Mutex`/`RWMutex` locks, `sync.Once.Do` and `sync.Pool` are, since lock state
  can outlive a test). Any other use of a module variable holding a map, slice, pointer, channel or interface (directly
  or in a struct or array field) than
  an index, field or range yielding no such reference, a `len`/`cap` argument or a comparison
  operand is a write, since a copy of the reference can be written through. A file write
  (`os.WriteFile`, `Create`, `OpenFile` unless its constant flags only read, `Mkdir*`, `Remove*`,
  `Rename`, `Symlink`/`Link` at their link path, `Ch*`, `Truncate`, `os.CopyFS`,
  `io/ioutil.WriteFile`) whose path mentions a module
  package variable writes that variable; a bound pointer-method value taken on a package variable
  is a call for this rule. The file system is a third pseudo variable: every file write or read
  (`os.ReadFile`, `Open`, `Stat`, `Lstat`, `ReadDir`, `Readlink`, `DirFS`, `filepath.Walk*`,
  `Glob`, `EvalSymlinks`, `fs.ReadFile`, `io/ioutil.ReadFile`, `io/ioutil.ReadDir`, a read-only
  `OpenFile`) writes or reads it unless its path is private: a call of `TempDir`, `os.MkdirTemp`,
  `os.CreateTemp`, `io/ioutil.TempDir` or `io/ioutil.TempFile`, a local variable a body assigned
  once from a private path (a range clause key or value is an assignment, so a ranged
  variable is never private; a range or assignment target that is not a bare identifier, such
  as a parenthesized one, is not modelled and ends the privacy of every variable in the body,
  disabled for 1.0), `filepath.Join` or `path.Join` of a private first element and constant
  elements naming no `..`, or a private path plus a constant starting with `/` naming no `..`; any
  other expression, a helper call included, is not private. Temporary creation by `os.MkdirTemp`,
  `os.CreateTemp`, `io/ioutil.TempDir` or `io/ioutil.TempFile` also writes the file system unless
  its parent directory is provably private: a private result still changes a shared parent's
  directory entries. These creators taken as values write the file system too. Any use of
  `os.OpenRoot`, `os.OpenInRoot` or an `os.Root` method reads and writes it;
  and every state reader or writer taken as a value reads or writes its pseudo variable. A closure
  that may start a process (AFP-V0-2373) writes the file system, environment and signal pseudo
  variables, since a child's writes are not bounded. Standard-library state read without being
  named counts as read: a call into `fmt` reads `os.Stdout` and `os.Stderr`, into `log` reads
  `os.Stderr` and the log default (written by `log.SetOutput`, `SetFlags`, `SetPrefix`, and
  `(*log.Logger).SetOutput`, `SetFlags`, `SetPrefix`, including bound method values and method
  expressions). Without a receiver ownership proof, these methods SHALL count as default-logger
  writes even when the receiver is a local alias or a call result such as `log.Default()`. Into
  `log/slog` also the slog default (written by `slog.SetDefault`, `SetLogLoggerLevel`), and into
  `time` reads `time.Local`. Output through a process stream or a logger (`fmt.Print*`, the `log`
  `Print*`, `Fatal*`, `Panic*` and `Output` functions and `*log.Logger` methods, and the `log/slog`
  `Debug`, `Info`, `Warn`, `Error`, `Log`, `LogAttrs` functions and `*slog.Logger` methods with their
  `Context` forms), called or taken as a value, SHALL write the file-system pseudo variable, since
  the stream or the logger writer may be a file a later test reads. Input from the process
  standard input (`fmt.Scan`, `Scanf`, `Scanln`, called or taken as a value) SHALL read it,
  since an earlier test or `TestMain` may have redirected `os.Stdin` to a file; `Fscan*` on
  `os.Stdin` reads `unknown` through its `io.Reader` argument. The standard library is otherwise closed by an allow-list: a use of a
  standard-library function or method that the model neither records above nor finds in
  `purePackages` (value-only packages such as `strings`, `encoding/json`, `regexp`, `sync`,
  `testing`, `time`, `fmt`, less `impureFunctions` and the package-level `math/rand` functions) or
  `pureOS` makes its closure read and write a fourth pseudo variable, `unknown`, as do a process
  start, any write of a standard-library variable, `os.Symlink` and `os.Link` (a link can lead a
  private path anywhere), a call of an abstract method of an `io`, `io/fs`, `net`, `os`,
  `net/http`, `database/sql` or `bufio` interface (it may dispatch to a file or connection), and a
  standard-library call handing such an interface parameter anything but a module type or an
  in-memory `bytes.Buffer`, `strings.Builder`, `bytes.Reader` or `strings.Reader`. The same
  argument check SHALL apply to an indirect call whose callee the model cannot resolve, through
  its static signature, and a standard-library function or method taken as a value with such an
  interface parameter SHALL itself be unknown, since it may later be called with any argument; `fmt`'s
  `Fprint*` and `Fscan*` are pure only with such a buffer. `runtime` is admitted per function
  (`Caller`, `Callers`, `CallersFrames`, `FuncForPC`, `Gosched`, `KeepAlive`, `Version`,
  `NumCPU`); `crypto` and `archive/zip` (their registries) are not admitted; `time.LoadLocation`,
  the template and `go/parser` file-loading entry points and `filepath.Abs` are impure. `os.TempDir`,
  `UserHomeDir`, `UserCacheDir`, `UserConfigDir`, `MkdirTemp`, `CreateTemp`, `io/ioutil.TempDir`
  and `io/ioutil.TempFile` read the
  environment; `signal.NotifyContext` writes signal dispositions; `slog.SetDefault` writes both
  default loggers; a function taken as a value carries its implicit reads, and so SHALL a stored
  bound method value or method expression (such as `log.Default().Prefix` or
  `(*log.Logger).Prefix` held in a package variable), whose holder reads what its call reads; an
  `os.Process` method value reads signal dispositions and an `os.Root` method value reads and
  writes the file system. `unknown` on either side conflicts with any
  pseudo or standard-library variable on the other: an `os.File` method, `net`, `net/http`, a
  listener on a fixed port or any unlisted package therefore keeps every dropped test that reads
  such state when a kept test may write it. The environment (`os.Setenv` family; read by `os.Getenv` family and every process
  start) and signal dispositions (`signal.Notify`, `Ignore`, `Reset`, `Stop`, as calls or values) are two
  pseudo variables under the same rule: `signal.Stop` deregisters a channel, so a signal a later
  test sends itself can take its default action and end the suite. A `signal.Stop` call SHALL NOT erase a `Notify` write without proof of
  matching channels and restoration on every exit. The current model retains the write even
  with an unconditional deferred Stop; mismatched channels, conditional cleanup and early returns
  cannot establish restoration. A kept
  test whose closure calls another process-wide setter (`os.Chdir`, `runtime.GOMAXPROCS` with an
  argument other than a constant below 1, `flag.Set`/`Parse`, `net/http.Handle*`, the
  `runtime/debug` setters except the goroutine-local `SetPanicOnFault`, and the others
  `processState` lists), a file write at a constant path, or one of these functions taken as a
  value, SHALL keep the package whole with `KEPT_TEST_WRITES_PROCESS_STATE`.
- **AFP-V0-2375:** (experimental; V1-2744) A narrowed package SHALL run `-run ^(KEPT...)$` with
  reason `selected: the tests reaching <changed files> (typed reach: N of M test functions cannot
  reach it)` (code `SELECTED_REACHING_CHANGE`), or `-run ^$` with `selected: no test reaches
  <changed files>; build and vet only` when none is kept; a pattern past `cishards.MaxPatternBytes`
  or every test kept (`EVERY_TEST_REACHES_CHANGE`) keeps it whole. A refusal keeps the plan's
  whole reason and appends ` (typed reach: <refusal>)`.
- **AFP-V0-2376:** (experimental; V1-2744) The changed declarations SHALL be read per changed
  non-test Go file by comparing base and head top-level declarations by key (function name,
  `Type.Method`, each declared name; a constant group as a whole) on printed text, either side
  absent counting as changed (`typedreach.DiffFile`). A name Go lets repeat SHALL keep one key
  per occurrence: each `init` function, and each blank (`_`) declaration by its ordinal among the
  file's blank declarations, so no blank initializer hides an edit of another and each keeps its
  own initialization status. The declarations' package SHALL be the
  module path joined with the file's directory (`typedreach.ImportPath`): a file beside `go.mod`
  belongs to the module path itself, never `module/.`, in `corvint test` and the measurement tool
  alike, so a root-package change is resolved and base-checked like any other. Compiled source positions are observable:
  a declaration whose file, line or column positions move SHALL also be changed, even when its
  printed text is identical, including positions adjusted by `//line` directives and positions
  inside a declaration. A preceding declaration's growth therefore seeds unchanged functions
  that move, retaining their dependent-package callers. An `init` function, a package variable
  whose initializer calls or is blank, a package clause change or a parse failure SHALL be an
  initialization change, which keeps whole every test binary linking that package and bears on no
  other. Before narrowing, the changed files' base bytes SHALL also be type-checked over the
  current source closure, omitting files absent at base, without modifying the worktree. An
  unreadable, deleted or incompatible base closure, a changed file absent at head, a changed
  file whose build constraint lines differ between base and head, or (without an executor
  configuration) any constrained base file keeps the package whole with
  `BASE_SOURCE_UNPROVED`; the base closure is selected under the same configuration as head. If any changed function or method present at base, a method of a
  changed type, or the code a changed package variable present at base holds (a function literal,
  function value or method value its initializer stores, which a test reading the variable runs)
  can write any shared state, start a process or call a process-wide setter, the
  package SHALL stay whole with `BASE_MAY_WRITE_SHARED_STATE`, naming the declaration. This
  conservative check includes calls and held values: state the edit stopped writing still counts.
  The measurement tool SHALL apply this same base check. A changed name absent at head (removed)
  SHALL count every declaration of its package as
  changed; an added or removed method counts its receiver type as changed. An import change SHALL
  count every declaration of the file using a path imported under a new name, or newly imported,
  as changed; an added path no other file of the package imports, or a removed path the binary no
  longer links, SHALL be an initialization change; a blank or dot import change always is.
- **AFP-V0-2377:** (experimental; V1-2744) A package SHALL be refused narrowing, with the reason
  named, when it is an unbounded reader, when one of its globs matches a dirty path
  (`Graph.GlobRead`), when it embeds files, reads the import graph or is a declared existence
  reader, when its path literals name a dirty path (`Graph.NamesPath`), when its declared read
  scope holds one, when a dirty path is its own file, when a dirty path lies in or under the
  directory of a package that embeds files, when a dirty path other than a non-test `.go` file
  (a data file, test data, or a `.go` file under `testdata`) lies in or under the directory of any
  Go package, whether embedded or read at run time, when a changed file's base cannot be read, or
  when the change shows no changed Go declaration at all: an empty change set never slices.
  Another package's `_test.go` files are never linked and are left out; a path outside every Go
  package directory reaches a test only through a read the conditions above refuse.

Retirement status: AFP-V0-2378 is retired by source-removal B1 (owner, 2026-11-18).
The clause and trace row remain as history; the measurement tool is removed.

- **AFP-V0-2378:** (experimental; V1-2744) The retired typed-reach harness SHALL replay
  the narrowing
  of one package for the Go change between a base and a checked-out head and, with `-oracle`, run
  each test function alone in a test binary built at head and in one with
  `panic("typed-reach fault")` at the entry of every changed function, classifying each outcome
  from `-test.v` output (`pass`, `skip`, `fail`, `timeout`, `none`), naming every test whose
  outcome differs and every such test the plan dropped; `-oracle-dropped-only` runs only the
  dropped tests (a missed observer can only be one of them) plus `-oracle-also` controls. Recall
  against observed outcomes is retained in the build-log entry.

### Test-file import edges, line-less runtime sites and library planning (V1-5029, V1-5026, V1-5030)

- **AFP-V0-9009:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-5026; amending AZU-V0-8902) The file of a located
  `typescript:e2e-runtime-dependency:` site SHALL be the site text with its trailing backquoted
  token (a space and a backquoted spelling, cut at the last space-backquote) removed, then a trailing `:LINE` of digits
  removed. A line-less site such as `` dir/tests/items.spec.cjs `playwright` `` therefore reaches
  a directory runtime edge (`.corvint/runtime-edges.json`) that declares its test, selects the
  declared caller and closes, as a site with a line already did. A site ending in a backquote
  with no space-backquote, a truncated `+N` entry, or one whose file no unit owns as a test still
  names no declared caller and stays unknown. When the whole site text is itself a test path (a
  file whose name ends in a backquoted word or `:digits`), that test is the site. When the parsed
  file is a test as well, the site is ambiguous and stays unknown, so the parse never moves a site
  onto another declared test. Measured on this tree with `corvint affected
  --path extensions/vscode/src/extension.ts`: the three live-1.61.1 Playwright specs
  (`internal/doccorpus/.../behavior-events/live-1.61.1/tests/items.spec.cjs` and the two
  `internal/jstestprovider/.../route-stubs/live-1.61.1*/tests/*.spec.cjs`) become selections
  (264 to 267 selected units), and their three `e2e-runtime-dependency` unknowns close (67 to 64).

- **AFP-V0-9010:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-5029; amending AFP-V0-2202) A test file adds an import edge to no other package unless it
  changes its package's test import set. The package header compared by AFP-V0-2202 SHALL
  therefore fold every *unconstrained* test file of a directory into one summary line, when
  the directory's non-test files declare exactly one package clause N that neither ends in
  `_test` nor is `documentation`, and every unconstrained test file declares N or `N_test`. The
  summary holds the sorted set of import paths of the N test files, that of the `N_test` files,
  and the sorted `//go:embed` lines of both. A test file is unconstrained when it has no
  `//go:build` or `// +build` line, imports no `"C"`, and its name names no GOOS or GOARCH
  (`go/build.Context.MatchFile` accepts it for a platform no name names). A new, edited or
  removed test file that leaves both role sets and the embed lines as they were changes no import
  set and selects no *proven* import-graph reader outside its package. A test file that adds an
  import path to its role's set, moves one between roles, shrinks a set, adds an embed line,
  declares another package clause, carries a constraint or a platform name, or imports `"C"`
  still changes it. So does any test file of a directory without exactly one non-test clause,
  which keeps its own header line. The fold, and every header comparison, narrows only readers
  proven to observe the import graph alone. A reader (a unit with a `go list` call) SHALL be
  marked `Unit.ImportGraphReadsFiles` (set only with `ImportGraphReadsAll`, part of the graph
  digest and the graph cache entry when set) unless it is proven: every `go list` call is proven
  (AFP-V0-2200; a `-json` call, a template naming `Doc`, `TestGoFiles` or another field outside
  the AFP-V0-2200 list, or a unit that names `GOFLAGS` or `GOENV` is not), and no file of the
  unit may observe package metadata or source text by another channel. The channel classifier is
  a closed allowlist that fails closed: a file is proven only when every construct in it is one
  the allowlist names, and anything it cannot classify is observing. A file is proven when it
  can be read and parsed; every `//go:` line is `build`, `generate`, `noinline` or `fix` (so
  `embed`, `linkname`, `wasmimport` and any unknown directive are not); every function has a body
  (one without is implemented in assembly); every import is either a standard package on the
  inert list (`inertImports`: packages such as `bytes`, `context`, `encoding/json`, `fmt`, `io/fs`,
  `runtime`, `strings`, `testing` and `time`, whose API cannot read a file, start a process or
  report build metadata from the values a file can build without the classified packages) or a
  classified package (`os`, `io/ioutil`, `path/filepath`, `reflect`, `os/exec`), named by a local
  name no declaration of the file shadows, never by a dot import; and no selector names `Chdir`,
  `Setenv`, `Unsetenv` or `Clearenv`, whatever the receiver (`t.Chdir` and `t.Setenv` included),
  because a working-directory move redirects every relative read and `go list` target, and an
  environment change can set `GOFLAGS` or `GOENV` by a computed name. A classified package's
  members are allowed one by one (`classifiedImports`). `reflect` allows only `DeepEqual`. Among
  the other packages, only explicitly classified non-observing members, including path arithmetic
  (`filepath.Join`, `Dir`, `Rel` and the like) and environment reads, are allowed. Filesystem
  mutators are observing: their errors can reveal source existence or metadata. No mutator
  is certified here, including one targeting fixtures or temporary outputs, because mutation-path
  confinement is not proven. Unknown members also remain observing. `ReadFile`, `Open`, `ReadDir`, `Stat` and `Lstat` of `os` (and
  `ReadFile` and `ReadDir` of `io/ioutil`) are allowed only as a call whose path is a literal, or
  a `path` or `path/filepath` `Join` of literals, naming the package's own `testdata` directory or
  a path below it. This path proof SHALL reject climbing components and admit only
  regular files and directories in unfollowed source-directory entries, checking every ancestor
  before descent. An absent entry after checked ancestors is harmless; a symlink, other entry
  mode, metadata failure or unknown filesystem result is observing. Any other member makes the file observing: `filepath.Walk`, `WalkDir`, `Glob`,
  `os.DirFS`, `OpenRoot` and `StartProcess` among them. An `os/exec` member is allowed only as the
  selector of a `go list` call that AFP-V0-2200 proves (recorded by byte offset), and only inside
  a function. Every other reference makes the file observing: an alias (`run := exec.Command`), a
  function or method value, an `exec.Cmd` or `exec.ExitError` type, a struct literal, a
  package-level command, or any other command. The command such a call builds SHALL stay confined
  to its outermost function. It is either the receiver of a call of `Output`, `CombinedOutput`,
  `Run`, `Start`, `Wait`, `String`, `Environ` or a pipe method, or the sole value of a
  `name := call` (or `var name = call`). Every other use of name SHALL be such a method call; an
  assignment of `Stdin`, `Stdout`, `Stderr`, `WaitDelay`, `Cancel`, `Dir`, or `Env` from a literal
  environment proven by the closed AFP-V0-2200 forms and import identity; a read of `Stdin`,
  `Stdout`, `Stderr`, `Process` or `ProcessState` that does not take its address; or another definition by an `os/exec` call. Any other use leaves the call
  unproven: an argument (`json.Unmarshal(data, c)` included), a stored or returned value, an
  address, a `Path` or `Args` reference (`c.Args[4] = ...` included) or a reassignment. A `Dir`
  assignment SHALL keep the call proven only for the closed directory-origin allowlist:
  the literals `""` and `"."`; a direct fresh `TempDir()` on an unshadowed testing parameter
  used only as a direct method receiver; or the module root derived from this source file's
  `runtime.Caller(0)` physical filename through `filepath.Dir`, `Clean` and `Join` with relative
  literals. This filename origin SHALL be certified only without line remapping: either
  `//line` or `/*line ...*/` directives anywhere in the file invalidate this origin.
  Root derivations may use uniquely declared, preceding top-level locals only when
  every use belongs to the derivation (no assignment, address, alias or escape), and only when
  resolving the call from the root preserves its target set. Every unknown origin or form
  makes the call unproven, retaining whole-module source observation as well as import reads.
  Directory provenance alone SHALL NOT add a binary-execution edge for the listing's literal
  targets: when the arguments, command confinement, environment and output uses otherwise
  satisfy the closed AFP-V0-2200 proof, those literals are still only listing arguments.
  An unknown command use, mutation or escape keeps them ordinary uses and retains any binary
  edge. A later known directory assignment SHALL NOT erase an earlier unknown one.
  The comparison SHALL record
  `ImportSetChanges.Source` (`Graph.SourcePath`), whatever the headers: the least dirty path
  that the go command or a source parser may observe. That is a `.go` file (paths the go tool
  ignores included), a file the go command lists by another suffix (`.c`, `.h`, `.s`, `.syso`
  and the rest), or any file below an embedding Go unit's directory, whose content its build
  reads. Every `ImportGraphReadsFiles` reader is selected through it when no import set changed, with the witness chain owning unit (when a Go unit owns the path),
  reader. So a package comment, a body edit, a kept-set test file, an assembly file or an
  embedded file's content selects every unproven reader and no proven one; a path of none of
  these kinds (a README) selects none through this edge. A reader's file reads of other paths
  stay governed by its read scopes. With no comparison (nil), `Source` is computed from the dirty paths
  the same way.

- **AFP-V0-9011:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-5030) Library planning from a known base SHALL compare import sets as `corvint affected
  --base` does. `languages.SelectAt(ctx, root, head, commit, graph, dirty)` compares at a
  pinned commit read from the repository under root, and `languages.SelectBetween(base, head,
  graph, dirty)` compares two source trees; both then call `affected.Select`. The library callers
  that measure a change from a base use them: `prove`'s affected-test rows, `flows impact`
  (`appflows.FlowImpactAt`) and `delta.Compile`. So does `corvint affected --snapshot`, which
  pins its base. An unpinned or unreadable base (or a nil base tree) leaves the comparison
  unknown, and the plan counts every dirty Go file as an import-set change, exactly as a
  `--path` plan and plain `affected.Select` do. A caller with no base keeps that conservative
  fallback; none drops a reader.

### Test-only Go embeds (V1-5177)

This extension belongs beside V1-5176's comment-only guard (AFP-V0-3324), whose
implementation is on the sibling branch and absent from the V1-5177 base.

- **AFP-V0-3350:** (experimental, owner-requested V1-5177, 2026-11-08)
  A `_test.go` `//go:embed` directive SHALL contribute test-scoped embed facts to its
  owning unit, including external-package tests. An edit to an embedded file, including
  a code or comment edit to a non-imported package's source, SHALL select the embedding
  unit's tests. Production `Embeds` and `EmbedFiles` facts SHALL remain production-only;
  test-embed edges SHALL NOT propagate through production import or binary-execution
  edges. Existing independent structural selection rules remain unchanged.
  An unparsable directive or invalid pattern SHALL retain `go:unparsed-source` frontier
  uncertainty, as for a production directive, and retain the enclosing test reader.
- **AFP-V0-3351:** (experimental, owner-requested V1-5177, 2026-11-08)
  AFP-V0-3324's comment-only narrowing guard SHALL refuse a path resolved by a test-only
  embed. The shared resolved-embed index SHALL include both scopes, while the byte-reader
  selection retains the embedding tests without production propagation. Missing narrowing
  code at this slice's base SHALL remain an explicit integration limit until exercised
  together with V1-5176.
- **AFP-V0-3352:** (experimental, owner-requested V1-5177, 2026-11-08)
  Test embed flags and paths SHALL participate in the graph digest, path validation and
  cache serialization. Graph-cache entries predating these facts SHALL NOT be reused:
  use `corvint-affected-graph-cache/3` (which also carries the tree predicates), rejecting the older `/0` to `/2` profiles;
  AFP-V0-9964 advances it to `/4`, which rejects `/3` too.

- **AFP-V0-9600:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-5071) This repository's `go list` import-graph guards that the AFP-V0-9010 rule can prove
  SHALL live in `internal/closureguard`, a test-only package that reads nothing but the listings,
  so it is a bounded unit, every test in it is a proven reader, and a body-only edit selects none
  of them while an import-set change still does. Each guard SHALL derive its own module root from
  its own `runtime.Caller(0)` file name by nested `filepath.Dir` calls (no `..` or `/...`
  literal, which rule (d) of AFP-V0-023 reads as the repository root), feed that root to exactly
  one listing, give each listing its own output and error names, set a literal environment, and
  capture stderr in a buffer rather than recovering it from an `*exec.ExitError`. A guard that
  sets an environment SHALL reset ambient flags with the exact empty `"GOFLAGS="` entry, because an
  inherited `-overlay`, `-e` or `-f` changes what the listing reports, and an empty value cannot
  widen what `go list` reads. A package that names `GOFLAGS` or `GOENV` anywhere keeps the proof
  only when every `Env` assignment in its files (any receiver; an assignment to a field named
  `Env`, an index of one, or an `Env:` composite key) is an `x.Env = append(os.Environ(), ...)` or
  `x.Env = []string{...}` of string literals carrying that entry directly, and those entries are its
  only mentions of either name. Any other shape, an `Env` assignment without the reset (including a
  later reassignment that drops it), a non-empty or dynamic `GOFLAGS` value, any `GOENV` value, and
  any other mention SHALL keep the unproven fallback. Any identifier named `Setenv`, `Unsetenv` or
  `Clearenv` in a reader package also keeps it, because `os.Environ()` carries what they set. A guard that
  needs more (a `/...` pattern, a computed environment, a package that also reads files) SHALL stay
  in its owning package as an unproven or unbounded reader, and its build-log entry SHALL say why.
  `TestClosureGuardIsProvenImportGraphReader_AFPV09600` classifies the real package and fails when
  any of its tests stops being a proven reader.


### Comment-only Go changes (V1-5176)

Intent: avoid recompiling the reverse dependency closure for ordinary Go comment and
intraline whitespace edits, while retaining the changed package and every observed byte reader.
The owner requested this bounded optimization on 2026-11-08; it does not prove test
adequacy, remove unknowns, or narrow any independent byte-read witness.

- **AFP-V0-3320:** (owner-requested V1-5176, 2026-11-08)
  Classify a dirty `.go` path as `COMMENT_ONLY` only when both BASE and HEAD bytes are
  readable within the source bound, both parse fully with `go/parser` and `ParseComments`,
  and `go/scanner` yields identical tokens, literal text and unadjusted line numbers after
  dropping comments, including automatic semicolons. Line numbers are compiled into
  `runtime.Caller`, panics and `log.Lshortfile` output (as TSP-V0-941 records), so an
  edit that moves any token to another line, such as a comment or blank line inserted
  above a function, is not comment-only; only the EOF position is exempt, so an edit in
  place or a comment appended after the last token stays eligible. Columns are ignored.
  Compare protected comment lines separately:
  any `//go:` directive (including build, embed, generate and linkname), `//line`,
  `/*line`, legacy `// +build`, `//export`, any comment containing `+build` or
  `//go:build` anywhere in its text (including block comments, which vet's buildtag check
  reads), and the comment group immediately preceding `import "C"` or its grouped import spec. Changes to their bytes or token attachment
  (including raw separation before the next token and the prefix before a legacy build
  constraint, to preserve blank lines and the header region)
  refuse classification. Missing sides, additions, deletions, renames, parse/scanner
  errors, unreadable or oversized sources, and any analysis error retain full propagation.
- **AFP-V0-3321:** (owner-requested V1-5176, 2026-11-08)
  A proven comment-only path owned by a Go unit still selects its package with
  `DIRECT_SOURCE_CHANGE`, but does not seed `DEPENDENCY_PATH`, `BINARY_EXEC`,
  `IMPORT_GRAPH_READER`, or driver build-dependency edges from compilation of that file.
  Narrow each path independently: a code or structural change in the same package or
  another package keeps its existing propagation and names the propagating dirty path.
  An unowned or unindexed Go path remains conservative rather than inventing ownership.
- **AFP-V0-3322:** (owner-requested V1-5176, 2026-11-08)
  Every byte-read route still receives the complete dirty set: `PATH_LITERAL_READER`,
  `PATH_GLOB_READER`, `DECLARED_READ_SCOPE`, `UNBOUNDED_READER`, driver readers and their
  existing reader-dependent rules, including a testless package reading its own source.
  A testless independent literal or glob reader of a comment-only path still carries
  its callers transitively even when the owning package has tests: removing compilation
  seeds cannot remove the tests that exercise those source-byte reads.
  Unproven `go list` observers marked `ImportGraphReadsFiles` may read package documentation:
  keep them through an explicit `UNBOUNDED_READER` source-comment cause rather than an
  `IMPORT_GRAPH_READER` edge, preserving AFP-V0-9010's byte-reader safety.
  Such an observer without tests is checked only through its callers, so its importers and
  the runners of a binary built from it are carried as a testless literal reader's are.
  A `_test.go` file is not classified when its package
  or tests may inspect comments: importing `go/doc`, or `go/ast` together with an
  identifier use of `parser.ParseComments` (including aliases and dot imports) suffices
  conservatively without claiming to prove the parser's source roots. Read/directory/parse
  errors while inspecting either endpoint's package also refuse classification.
- **AFP-V0-3323:** (owner-requested V1-5176, 2026-11-08)
  Supply the comparison as explicit per-plan evidence through `WithGoChanges`, analogous
  to `WithImportSetChanges`, from the CLI's measured BASE/HEAD and snapshot routes and
  the Go-aware library planning helpers. A plain library caller, absent comparison,
  unknown classification or `--path` probe retains today's propagation. Full and compact
  plan JSON add optional `goChanges` entries with `path` and `kind: COMMENT_ONLY`; existing
  fields keep their shapes. Entries follow normalized dirty-path order. The comparison is
  recomputed after graph-cache lookup, never persisted as cached graph observation or
  inferred from the graph digest. A later plan or changed dirty content cannot inherit it.
- **AFP-V0-3324:** (owner-requested V1-5176, 2026-11-08)
  `WithGoChanges` refuses a `COMMENT_ONLY` record for a `.go` path that a unit's
  `EmbedFiles` names, or that lies below an embedding Go package's directory (the rule
  `SourcePath` applies). A `//go:embed` consumer, such as a profile digest over embedded Go
  sources, observes those bytes beyond compilation, so the path keeps full propagation.
- **AFP-V0-3325:** (owner-requested V1-5176, 2026-11-08)
  A seeded unit every dirty input of which is an admitted `COMMENT_ONLY` path compiles
  identically under AFP-V0-3320 and AFP-V0-3324, so it is excluded from the
  `NO_SELECTABLE_TEST` coverage-gap check (neither `unknown` nor `uncovered`) and cannot
  make the scope `UNKNOWN` on that ground. Any other dirty input reaching the unit,
  through ownership or any Go structural rule, restores the check unchanged. This includes
  added, deleted and renamed files and enclosing data inputs, even when the retained
  seed witness names a comment-only sibling; every input must be an admitted edit of an
  existing file before the check can be skipped.

Failure modes: token comparison alone misses compiler/tool directives and cgo code;
protected raw lines and attachment checks prevent this. Ignoring positions would hide line
shifts that change `runtime.Caller`, panic and log output; per-token line comparison
prevents this. Vet reads build-constraint text even inside ordinary or block comments; any
comment mentioning `+build` or `//go:build` is protected. Embedded `.go` files have byte
consumers outside the compile graph; AFP-V0-3324 refuses them. Reporting
`NO_SELECTABLE_TEST` for a unit that compiles identically would turn a precision gain into
an `UNKNOWN` plan; AFP-V0-3325 skips only units whose every dirty input is admitted, so a
real code edit still reports its coverage gap. Package-level suppression can hide a
second dirty code file; per-path compilation seeds and import-set witness reassignment prevent
this. Removing the path from all selection loses source-reading tests; reader selection keeps
the original dirty set. Ignoring inserted semicolons can change Go syntax; scanner output keeps
them. Unsupported/unavailable evidence always leaves the prior propagation in place.

Acceptance: focused tests named `AFP_V0_3320` through `AFP_V0_3325` cover lexical and line
equality, directives/cgo, build-constraint text, embedded sources, the coverage-gap
exclusion, failure cases, all reader routes, mixed edits, caller defaults, CLI JSON and
cache/non-cache planning. The build-log records the paired `anchor.go` comment measurement
against the same base, with selected units, Go packages, tests and witness-kind counts.
Non-goals: semantic equivalence of different token streams, excluding the own package,
changing the CI selector, or certifying all comment readers from syntax alone.
Rollback: remove the comparison attachment to restore full propagation; no store migration
or graph-cache schema change is required.

### Host-only shell environment source (V1-3360)

- **AFP-V0-3340:** (experimental, owner-requested V1-3360, 2026-11-08) `HEAVY_REMOTE_ENV` is
  executable host-only configuration. Before sourcing it, `heavy.sh` SHALL resolve its real path
  on the consuming host and refuse with its infra error (97) if it is not a regular file, cannot
  be resolved, contains CR/LF, has a link count above 1 (a hard link outside every checkout can
  name a checkout file, which no path check sees), lies within a Git checkout (including linked worktrees and symlink
  targets), or lies at/below the caller checkout, remote clone or remote worktree area. The caller
  checkout SHALL travel in generated metadata; clone and worktree roots SHALL use the remote
  HOME for tilde expansion and their existing defaults. A missing excluded root has no content to
  read. An external host file, including a symlink to one and a sibling sharing a checkout path
  prefix, SHALL still load, preserving exported settings and the existing infra fallback behavior.
- **AFP-V0-3341:** (experimental, owner-requested V1-3360, 2026-11-08; amends AFP-V0-2953/2955 and
  TSP-V0-004) The shell analyzer MAY bound exactly the quoted inline Perl realpath/check/print
  operand retained as `hostEnvironmentOperand` in `internal/liveverify/affected/shell/host_source.go`.
  The validator SHALL emit only an absolute canonical host-file path, or nothing on refusal;
  sourcing the empty operand fails. Matching SHALL retain raw quoting and every validation step,
  require exactly the source verb and operand with no prefix or redirection, outside a command
  substitution or `sh -c`/`bash -c` command string, reject a redefined `command`, `source` or `.`,
  and reject alias/hash/enable/eval rewriting. It SHALL also reject, anywhere in the file, any
  `trap` other than a listing, a reset (`-`), or an EXIT, INT, TERM, HUP or QUIT handler whose text
  lexes to commands without definitions or assignments that each run a function the file defines,
  an inert builtin or an exact allowlisted external command: `git`, `rm`, `/bin/rm`, `rmdir` or
  `/bin/rmdir`. For `git`, the only permitted global options are `-C <dir>` pairs and the subcommand
  MUST be exactly `update-ref`. Each directory operand SHALL be a literal path containing only
  letters, digits, `_`, `.`, `/`, `+` or `-` after unquoting, or the exact quoted
  `"${clone:-/nonexistent}"` form heavy.sh uses; other expansions and globbing could inject global
  options and SHALL be refused. All other global options (including `-c`, `--config-env` and
  `--exec-path`) and subcommands SHALL be refused. Every other external command, including command
  runners such as `bash`, `sh` and `env`, SHALL be refused rather than unwrapped. Trap strings are
  otherwise unparsed. Before parsing a handler, the analyzer SHALL refuse command substitution
  (`$(` or backtick), process substitution (`<(` or `>(`), any input redirection (`<`, whose file
  read the reader index never records), arithmetic expansion, and parameter
  operator words containing `$` or backtick. This check includes arguments to inert builtins and
  single-quoted raw actions; literal parameter defaults remain permitted. DEBUG, RETURN and ERR
  handlers run between ordinary commands. It SHALL
  also reject any mention of
  `command_not_found_handle`, which `command -p` still runs when perl is missing; and any mention
  of a `PERL`-prefixed variable longer than `PERL` (`PERL5LIB`, `PERL5OPT`, `PERLLIB`, other
  `PERL5*`) or an `LD_`/`DYLD_` loader variable, which could make perl load chosen code. Both mention
  checks SHALL match the raw text and normalized text: first remove backslash-newline continuations,
  then delete every single quote, double quote and backslash. Quoting or escaping a name SHALL NOT
  evade either check. Any other source anywhere in the file (function
  bodies run in call order, not text order) is admitted only if TSP-V0-004 proves its fresh
  runtime metadata form. A filename or comment alone
  SHALL never grant the exemption. Any changed guard or other unresolved source stays
  `shell:dynamic-source`; unrelated script names with the same proof are admitted. This is a
  static source-path proof under the existing trusted host tool/runtime-metadata model, not a
  sandbox for arbitrary host configuration code or concurrent hostile filesystem replacement.
- **AFP-V0-3342:** (experimental, owner-requested V1-3360, 2026-11-08) Repository assertions and
  unbounded-reader records SHALL reflect the checked host source, including its hard-link,
  trap, perl-environment and not-found-handler refusals. Retain independent dynamic
  sources and toolchain floors. The comment-only `internal/tasks/journal/anchor.go` probe SHALL
  record the before/after number of `driver:make` units whose witness cause is
  `shell:script/heavy.sh`, using a baseline binary from `origin/main` and a candidate built outside
  the checkout. No zero-cause result may be reported as complete affected-plan coverage.

Acceptance: `TestHostEnvironmentSource_AFPV03341`, the repository heavy.sh guard-mutation
regression `TestRepositoryScriptsAreBoundedSources_V14283`, `script/lane-scripts_test.sh
--heavy-host-env-only` (successful load before fault injection, remote 97 and no execution side
effect for caller/clone/worktree files and their symlinks, a file in an unrelated Git checkout
  outside every excluded root, and a hard link outside every checkout to a checkout file), the unbounded-reader ratchet and
`docs/build-log/2026-11-08-heavy-envfile-bounded.md`. No wire format or command flag changes.
Rollback: revert the checked operand and analyzer rule together, restore the conservative floor
and its declarations. Non-goal: prove what trusted host configuration executes after it loads.
### Driver narrowing after the convergence cap (V1-5000)

- **AFP-V0-9628:** **Parsed-reference floor and complete-parse narrowing.** (experimental,
  owner-requested V1-5000 convergence-cap redesign, 2026-11-08; supersedes review round 1)
  The scanner SHALL retain parsed local declarations and command references in every scope,
  including make recipes and opaque inline shells. A locally declared command prefix SHALL
  stay computed even where the earlier root-like `$VAR/` rule would otherwise admit it.
  AFP-V0-9621, AFP-V0-9622, AFP-V0-9624 and AFP-V0-9627 MAY remove a computed reason only
  after the entire script has been parsed with no unsupported construct and no parsed use of
  an assigned/read local. References in operands, redirects and substitutions count as uses;
  unknown indirect or arithmetic references count as any local. Raw-text whole-word occurrence
  counting SHALL NOT justify removal of a computed site.

  Backslash-newline continuations SHALL be joined before keyword/name recognition, and escaped
  names decoded before reference analysis. These spellings still disqualify narrowing. The
  scanner SHALL fail closed for every loop variable (including an unused lowercase variable),
  escaped or quoted command/declaration names, continuations, function definitions in any
  spelling, `source`/`.`, `eval`, `set -a`/`allexport`, opaque inline scripts, indirect/arithmetic
  contexts, unsupported wrappers/control flow, incomplete words or here-docs, here-doc
  delimiters containing a backslash, and any other
  construct not positively understood. Existing path scanning MAY continue after abstention;
  it SHALL NOT reauthorize narrowing. Revocation restores every provisional computed reason.

  A skipped here-doc body containing `$(`, a backtick, `${` or `$[` SHALL retain a computed fallback,
  even with a quoted delimiter, no referenced local, or no provisional narrowing. Parsed
  here-doc parameter uses SHALL also prevent local narrowing. A local used in any command,
  operand or redirection stays computed (`shell:local-referenced`); code-bearing references
  additionally retain `shell:local-command-word`. `GITHUB_OUTPUT` references revoke narrowing
  because values may reach later steps. Existing assigning-expansion, brace/arithmetic
  substitution and environment-file guards remain in force.

  The admitted subset is deliberately small: fully parsed simple-command scripts with known
  environments, allowlisted builtins/options and unused plain locals. Conditional assignments
  and loops are no longer positive cases. Literal local values SHALL NOT be recorded as paths.
  The inherited root-like exemption for a command with no local declaration remains outside
  this redesign; this requirement does not claim a complete shell interpreter.

### Frozen affected digests (V1-4710; lane swgold)

- `AFP-V0-9320`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4710)
  Corvint's repository policy MUST declare `cmd/corvint/core_freeze_test.go` as must-run,
  naming `TestCoreVerbsEmitTheFrozenProfiles` and its affected graph/excluded digest purpose.
  Every nonempty affected plan therefore retains its whole Go package, including changes
  whose dependency paths do not reach the test. This deliberately broad baseline trades
  additional local verification cost for protection against unmodelled digest dependencies;
  it adds no planner special case, wire member, error code or frozen-output change.
- `AFP-V0-9321`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4710)
  Regression evidence MUST fix a graph-changing diff and a separate exclusion-only diff,
  verify that the claimed digests really change, and assert selection of the frozen test
  under the repository's actual declaration. Exercise worktree, staged and committed ranges.
  Undeclared controls MUST demonstrate that an unrelated frozen test can otherwise be omitted.
  Retain the reproduction attempt against the pinned public base even when it does not
  reproduce the historical incident; a failed reproduction is not proof of universal soundness.
- `AFP-V0-9322`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4710)
  The affected plan's runnable Go provider and advisory verification command MUST include
  the frozen test's package, and downstream test slicing MUST keep it whole. An edit to
  another test cannot narrow away the frozen test. If the declared test file disappears,
  retain the existing contradicted-declaration refusal instead of silently dropping the guard.
  A clean range remains empty under the existing must-run contract. Acceptance is selection
  and verification-plan coverage, not permission to update a failing frozen golden.

- **AFP-V0-9450:** Experimental under the owner's avgo charter (2026-11-08; V1-5085).
  Go literal path readers SHALL retain each traversed file or directory symlink and its
  repository-relative target as additive read dependencies, including intermediate links and
  missing target leaves. Components SHALL resolve before parent traversal is normalized.
  Unreadable, cyclic, over-bound or escaping links SHALL retain unbounded reads; a source
  without a link-reading contract SHALL NOT certify a symlink target. Ordinary sibling files
  SHALL NOT become dependencies of a fully resolved literal solely because a directory link
  was traversed. Existing lexical, declared-scope and uncertainty rules remain authoritative.
  Tests: `TestLiteralSymlinkReaders_AFPV09450` in
  `internal/liveverify/affected/golang/literal_links_test.go`.

- **AFP-V0-9451:** Experimental under the owner's avgo charter (2026-11-08; V1-4971),
  amending AFP-V0-035 and AFP-V0-990's Go `testCount` semantics without changing their members.
  Compact and by-path Go counts SHALL count statically runnable top-level Test and Fuzz
  functions and examples with output in the selected test files, using Go's discovery name
  and signature rules. Benchmarks, methods, helpers, output-free examples and the TestMain
  main hook SHALL NOT count. This is the observed graph's static function inventory across
  build variants, not a count of subtests, fuzz cases, executed tests or successful outcomes.
  An unreadable or unparsable selected file, or invalid discovered test signature, SHALL
  yield `-1` (unavailable), never a fabricated zero or a test-file count. Counts SHALL be
  captured before the existing worktree drift recheck and before snapshot cleanup; projection
  SHALL NOT reread mutable source. Non-Go counts and full selected test-file lists remain
  unchanged. Tests: `TestRunnableGoTestCounts_AFPV09451`,
  `TestAffectedFunctionCounts_AFPV09451`, `TestAffectedCapturedCounts_AFPV09451` and
  `TestAffectedByPathFunctionCounts_AFPV09451` in `cmd/corvint/affected_test_counts_test.go`.

### Driver input and file-set reads (lane avdrv, 2026-11-08)

- **AFP-V0-9400:** (accepted under the owner's standing auto-accept (2026-10-11); V1-4973, V1-5034) A driver shell scanner that skips a here-document body SHALL retain
  `driver:computed-invocation` for its target or job. A wrapper may pass that body to
  an interpreter, save it for later execution, or pass a nested body's output to another
  command; a literal first command word does not prove the input inert. Quoted and
  tab-stripped delimiters and unterminated bodies retain the same fallback. Literal
  `<<` inside a quoted argument is not a redirection. The existing direct
  `sh <<'A' | sh` nested-body case remains conservative. This rule does not execute
  the body, infer its language, or claim to have found its hidden execution edges.
- **AFP-V0-9401:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5033) A literal driver invocation of `git ls-files`, `git grep`, `find`, or `rg`, and a
  modelled `go run` invocation, SHALL retain a dependency on every repository file.
  It SHALL use the existing anchored ancestor glob `/*` in `Unit.PathGlobs` when the
  target or job has no computed-invocation fallback. The file-set edge matches additions,
  deletions, unindexed paths, dot paths and tested source without requiring the path to
  exist in the scanner's inventory. Flags, shell expansions in operands, changed working
  directories and file or directory symlinks SHALL NOT narrow that dependency. A Go
  program's package dependencies do not bound its runtime reads or its subprocess
  `Cmd.Dir`; these commands keep the whole-tree bound until a separate proof can narrow
  it. A pure command mentioning an enumerator as data does not itself enumerate.
  Ordinary Go build, vet and test invocations retain their existing package edges.
  File-set reads discovered in shared make evaluation or remainder recipes, including
  special rules, SHALL propagate to every target builder (avdrv self-review, 2026-11-07).
- **AFP-V0-9402:** (accepted under the owner's standing auto-accept (2026-10-11); V1-5033) A reached driver file-set reader SHALL also reach its driver dependents,
  including make prerequisites and workflow callers, even when a dirty path has an
  already tested owner. Existing computed fallbacks and their `FRONTIER_SITE` witnesses
  SHALL remain intact; an enumerator edge is not a proof that another command in the
  same target has bounded reads. An empty change selects no file-set reader. Unknown
  ownership and other frontier reasons remain visible. No new graph fields, plan kinds,
  reason codes or execution authority are introduced.

The owner-requested lane builds on `205d188261990927b4118f73fdd1c232ccc0e2c7` and retains
`a7d38e73236cea3a237ce972f3bd50e11e723c29` as its requested evidence base. V1-4684,
V1-4687 and V1-4690 already have the AZU driver, verified caller and runnable-consumer
implementations at that head. V1-5087 is left out: changing the stale-runtime-edge refusal
would violate an existing assertion, and integration into the trusted CI caller is outside
this lane's allowed paths. These facts and the pending integration checks are recorded in
`docs/build-log/2026-11-08-avdrv.md`; no runtime-edge compatibility relaxation is claimed.

### Fixture-only dashboard readers (V1-5180)

- **AFP-V0-3360:** (experimental; owner direction 2026-11-08, V1-5180; amended 2026-11-09 by the owner's decision cutting the hosted surfaces, which removed `internal/dashboard`)
  `internal/dashboard/repository.openDirectory` SHALL open the first absolute path component
  directly instead of reading the filesystem root merely to traverse it. Before binding it,
  the opener SHALL refuse a symlink or non-directory; the opened descriptor and a second
  no-follow observation SHALL identify the same directory as the first observation. Remaining
  components retain the existing descriptor-relative no-follow walk. An explicit request for
  the filesystem root SHALL still require reading that root. This removes the fixture tests'
  confinement blocker without granting any extra repository reads.
- **AFP-V0-3361:** (experimental; owner direction 2026-11-08, V1-5180; amended 2026-11-09 by the owner's decision cutting the hosted surfaces, which removed `internal/dashboard`, `conformance/dashboard-snapshot-v0`, `corvint-dashboard-snapshot`)
  The existing `.corvint/test-read-scopes.json` SHALL bound `internal/dashboard/repository` to
  its implicit own subtree and `go.mod`, used to build its own standard-library-only process
  fixture; it SHALL bound `conformance/dashboard-snapshot-v0` to its implicit own subtree,
  `internal/secretscreen/testdata/parity.json`, `go.mod`, `go.sum` and the complete non-standard
  import closure of the `cmd/corvint-dashboard-snapshot` producer its tests build. Neither scope
  grants `docs/build-log/` or `.corvint/changes/`. Both entries SHALL leave the unbounded-reader
  ratchet record. No new scope grammar, runtime-command exemption or record-path exclusion is
  introduced.
  Amended by decision 0594: `conformance/dashboard-snapshot-v0` and its producer were removed, so
  only the `internal/dashboard/repository` scope remains.
- **AFP-V0-3362:** (experimental; owner direction 2026-11-08, V1-5180)
  A repository regression SHALL exclude both declared readers for an unrelated build-log or
  CEM entry and retain them for their real fixture, source and build inputs. A dependency-closure
  check SHALL fail when the producer gains a repository build dependency outside its declared
  set. Unresolved shell execution closures and tracked-tree readers SHALL remain selected for
  the build-log probe. The existing ratchet SHALL continue refusing an added undeclared
  unbounded reader, including a shell declaration that hides an unresolved source.
- **AFP-V0-3363:** (experimental; owner direction 2026-11-08, V1-5180)
  The lane's evidence SHALL audit every original unbounded witness against its source and
  distinguish a bounded test read from a command's runtime reads. A test-only declaration SHALL
  NOT bound `go run`; a command-line input, environment-named source, unknown execution edge or
  unsupported confinement proof SHALL retain selection. Before/after evidence SHALL use the
  same two added record paths, report `summary.line` and counts by unit prefix and witness kind,
  and retain the computed-driver reason histogram and its unchanged uncertainty.
- **AFP-V0-3364:** (experimental; owner direction 2026-11-08, V1-5180)
  In the existing shell foreign-caller declaration, `script/dogfood-change-runs.sh` SHALL be
  a non-executing mention of `script/dogfood-change.sh`, not its caller: the reporter names
  the writer only in a comment and reads the Git common directory's run ledger with `awk`.
  An unrelated build-log entry SHALL NOT select the reporting target through that comment;
  changing the reporter SHALL still select the target, and the actual writer SHALL retain
  its unresolved execution closure. Independent computed-invocation reasons remain selected.
  The caller/mention completeness gate remains mandatory.
  Retired by decision 0594: both dogfood scripts were removed, so the declaration row is gone.

### Selection agreement between `corvint affected` and `corvint test` (lane seldis, 2026-11-09)

- **AFP-V0-9730:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4968; amends AFP-V0-846, AFP-V0-871, ACX-V0-750 and ACX-V0-751) When the AFP-V0-846 judgement
  of its own binary is `self-binary-stale`, `corvint affected` (every form: the compact and
  `--full` plan, `--summary`, `--by-path`, `--snapshot`, `--format text`; the `jobs` and `audit`
  subcommands by AFP-V0-11033) and `corvint test`
  SHALL refuse with exit 2 and the error code `self-binary-stale`, writing no plan, manifest or
  run to stdout: the stale binary's selection engine differs from the analyzed checkout's and its
  plan may select fewer tests than the checkout's own build gives, so it is never returned
  silently. The error message SHALL carry the AFP-V0-846 detail and one `fix:` clause naming the
  rebuild (`go install ./cmd/corvint`), the uninstalled build (`go run ./cmd/corvint affected ...`
  or `... test ...`) and the opt-in. The flag `--accept-stale-binary`, accepted once and without
  a value by both commands, SHALL restore the AFP-V0-846 degraded behaviour unchanged (exit as
  before, the `degradations` and `degradationDetails` members, the `DEGRADED` line and the
  AFP-V0-871 merged-stream rule), so a deliberate replay of one binary over historical trees
  (`tools/selection-baseline`, `tools/affected-edit-oracle`) still runs and still marks its plans.
  `self-binary-unverified` is not refused: it keeps the degradation, because a 2-second Git
  deadline on a loaded host or a stamped commit absent from this clone is not evidence that the
  selection differs (retained limit: an absent commit may hide a stale binary; `script/lane-binary-check.sh`
  judges it separately). A binary built at `HEAD`, or one Corvint cannot judge, is unchanged.
  Consumers that build the planner from the checkout (`make shell-test-affected`, the CI
  selector) see no change; `script/gate-affected.sh` and `tools/corvint-pr-tests` treat the exit
  2 as a planner failure and already run everything. Failure mode: a lane with an installed
  binary from another commit must rebuild or pass the flag before any plan is printed; the
  message says so.
- **AFP-V0-9731:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4971; amends AFP-V0-035, AFP-V0-990, AFP-V0-928 and AFP-V0-9451) Each `affected-plan/1`
  selection and each `affected-by-path/1` shared or added unit SHALL carry, beside `testCount`
  (the AFP-V0-9451 count of runnable top-level tests for a Go unit, the length of `tests`
  otherwise), the member `testFileCount`: the length of the `--full` plan's `tests` list for the
  unit, the observed test files, which `testCount` replaced before AFP-V0-9451 and which
  selected-versus-run reporting must not mistake for a test count. Their `--format text` lines
  SHALL read `tests=N test-files=M`. `testCount` for a Go unit SHALL equal the number of names
  `go test -list .` prints for the package less its benchmarks, on a fixture holding tests, a
  lowercase helper, a benchmark, a fuzz target, examples with and without output and `TestMain`.
  The `--full` plan is unchanged. The member is an optional addition under CCF-V1-006; the
  core-freeze golden `affected-committed-range.json` is regenerated for it.
- **AFP-V0-9732:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-4363; pins AFP-V0-2402 on its originating range) The V1-4361 range (base
  `ea09e3db5565637336f482a308f18ae2b08f33b2`, head `2f4447b3ce53c30bd9e2ce35eb3280bc1fc6c103`,
  nine files) SHALL be replayed in a private repository built from this repository's own history
  by `git archive`, and `corvint test --dry-run` on it SHALL run exactly the Go packages
  `corvint affected --base` selects: no extra, no omission, a `NARROWED` manifest and a plan far
  below the 2026-11-03 observation (24 extras over 91 units, replayed here as 100 = 100). Where a
  commit is absent the test skips and the replay is `NOT_RUN`. Where it runs (recorded by lane
  seldisfix, 2026-11-09): locally on any clone holding both commits, which are ancestors of `main`;
  in this repository's CI only in the `go-product-shard` job of `.github/workflows/ci.yml`, whose
  checkout is `fetch-depth: 0` and whose shards run `go test -race` without `-short`, and there
  only when `cmd/corvint` is in the shard's run set. The `go-static` job checks out at depth 2 and
  runs no `cmd/corvint` test; a job on a depth-2 checkout would skip it, so a CI run whose shards
  omit `cmd/corvint` leaves the replay `NOT_RUN` in CI for that run. The plan's non-Go units (shell,
  driver, typescript) are not `corvint test`'s to run: the selected shell tests run in the CI
  `shell-test-selected` job through `make shell-test-affected` (AFP-V0-2401, CIN-V0-2320), which
  names each selected shell test no step runs.
- **AFP-V0-11033:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  review of lane seldis, 2026-11-09; amends AFP-V0-9730, AFP-V0-2341 and AFP-V0-445) `corvint
  affected jobs` and `corvint affected audit` compute a selection with this binary's selector
  (the job plan from the range's affected plan, the audit by replaying it over each change), so
  they SHALL apply the AFP-V0-9730 judgement: a `self-binary-stale` binary refuses with exit 2,
  the error code `self-binary-stale`, the AFP-V0-846 detail and a `fix:` clause naming `go run
  ./cmd/corvint affected jobs ...` or `... audit ...` and the opt-in, writing no job plan or report
  to stdout; `jobs` refuses after its plan compiles (an unreadable declaration still exits 3 with
  the `DECLARATION_INVALID` document, which selects nothing), `audit` before any change is
  replayed. Both subcommands SHALL accept `--accept-stale-binary` once and without a value, and
  the accepted or `self-binary-unverified` document SHALL carry the optional members
  `degradations` (the code) and `degradationDetails` (the code to its ACX-V0-750 notice) in the
  `corvint-ci-job-plan/0` and `corvint-affected-audit/1` documents, with the `DEGRADED` line on
  stderr except when stdout and stderr are one stream (AFP-V0-871); exit codes are otherwise
  unchanged (0 for a plan, the audit's 0, 1 or 3). The members are optional additions; a fresh
  binary writes neither. `--ownership-audit`, `discovery` and `cache` compute no selection and are
  unchanged. Failure mode: a lane running `affected jobs` with an installed binary from another
  commit gets the refusal where it got a plan before, and the message says how to proceed.
  (Proposed, experimental; V1-5012, 2026-11-11.) Because `affected audit` replays this binary's
  selector over historical changes by design, every `corvint-affected-audit/1` report SHALL also
  carry the additive member `producer`, the PUB-V0-027 identity of the binary that replayed them
  (`version`, `build`, `commit`, `commitState`, each stated or the explicit `unknown` marker per
  PUB-V0-028), so the report names the commit its plans were computed with whether the binary was
  fresh, accepted stale, unverified or unstamped. The audit has no text form, so no text line is
  added. No existing member changes meaning. Rollback: drop `producer` from `affectedAuditReport`
  (`cmd/corvint/affected_audit.go`).

### Hub read scopes (V1-5201)

Copied from the OpenSpec change `hub-read-scopes`; the build log entry
`docs/build-log/2026-11-10-hub-read-scopes.md` records the confined runs and the blockers.

- **AFP-V0-107:** (proposed 2026-11-10; delivery partial; V1-5201)
  A test that reads the whole repository (it lists the repository root, reads Git metadata, or
  builds a graph over every package) MUST live in a test package that holds only such tests when
  its former package declares a read scope. That package MUST be listed in
  `.corvint/unbounded-readers.json` with its reason. (PROD-TEST-001)
  Delivered for `internal/liveverify/affected`, whose whole-repository tests moved to
  `internal/liveverify/affected/liverepo`; `internal/contextindex`,
  `internal/liveverify/affected/golang` and `cmd/corvint` stay unbounded with recorded blockers.
- **AFP-V0-108:** (proposed 2026-11-10; delivery delivered; V1-5201)
  A read scope for a package that leaves the unbounded set MUST be declared only after that
  package's tests pass under the Landlock wrapper with exactly that scope. The build log MUST name
  the run. (PROD-TEST-002)
- **AFP-V0-109:** (proposed 2026-11-10; delivery delivered; V1-5201)
  A package without a passing confined run MUST stay selected on every change, and the build log
  MUST NOT count it as freed. (PROD-TEST-002)
- **AFP-V0-110:** (proposed 2026-11-10; delivery partial; V1-5201)
  The change MUST record the plan for the diff of pull request 178 from base `2913fdc7e` before and
  after it, with the selected Go packages and their test counts. A scoped hub MUST be absent from
  the plan after the change. (PROD-TEST-001)
  The lane measured a fixed docs-only scratch diff (`AGENTS.md`, `Makefile`,
  `docs/specs/eol-policy-gate-v0.md`) instead; pull request 178's diff is not yet measured.

### A bounded stderr headline for the default plan (V1-4321)

Intent (lane bin-w32 friction, 2026-11-02; lane affread charter, 2026-11-11; V1-4321): the
default `corvint affected` stdout is one canonical JSON line (AFP-V0-003, AFP-V0-398) that measured
255,266 bytes for this repository's `main~1` plan, so an agent reading its terminal could not see
the verdict without a JSON tool. AFP-V0-872's `--summary` is opt-in. RGV-V0-015 is
retired in [`repository-guidance-v0.md`](repository-guidance-v0.md). AFP-V0-003 and AFP-V0-398 still
pin the stdout bytes, so the headline stays on stderr. (Amended 2026-12-23 by the owner (V1-5837).)

- **AFP-V0-3642:** (proposed; experimental under the owner's standing lane auto-accept
  (2026-10-11); V1-4321) When `corvint affected` writes the compact `affected-plan/1` JSON plan
  (no `--full`, `--summary`, `--format text`, `--by-path` or `--playwright-config`), it SHALL
  first write to stderr a headline of at most ten lines, each at most 200 bytes and starting
  `corvint affected: `: the AFP-V0-510 summary line, with SLF-V1-008's `tests=` and `drivers=`
  counts after its `selected=` total, then `revision=` and, for a range, `base=`; `tiers` with the AFP-V0-162 counts when anything is selected; one
  `unknown REASON xCOUNT: DETAIL` line for each of the five most frequent unknown reasons (count
  descending, then reason), with that reason's first detail, then one line counting the reasons
  and entries left out; `warning` with the receipt warning when present; and a last line naming
  `--format text` and `--summary --format text` as the ways to read the plan without a JSON
  tool. A longer line is cut to 200 bytes ending `...`; a control character is quoted as
  `--format text` quotes it. Stdout SHALL stay byte for byte the AFP-V0-398 document. The
  headline SHALL be left out when stdout and stderr are the same pipe or regular file (as after
  `2>&1`), as AFP-V0-871 leaves out the degradation line, so the merged output still parses as
  one document, when stderr is not a file (an in-process caller), and when stderr is a pipe or
  socket, where a write to a closed reader raises SIGPIPE and would end the run before the plan
  reaches stdout; only a character device (a terminal or /dev/null) or a regular file receives it,
  and a write failure there is
  ignored. A refusal writes no
  headline. Non-goals: any change to stdout, to the selection or to the other output forms; a
  headline in the merged-stream case, which no single byte stream can carry without breaking
  the `2>&1` readers AFP-V0-871 protects. Failure mode: a harness that captures stdout and stderr
  into one file (this lane's agent shell does) shows no headline; the reader then runs
  `--summary --format text`, or sends stdout to a file. A reader that greps stderr on success
  sees the new lines. Acceptance evidence: `TestAffectedHeadlineIsBounded_AFPV03642` and
  `TestAffectedHeadlineOnSeparateStderr_AFPV03642` and
  `TestAffectedHeadlineClosedStderrPipe_AFPV03642` in `cmd/corvint`. Rollback: delete
  `cmd/corvint/affected_headline.go` and its call in `runAffected`.

### Shell walker fail-closed gaps (lane shellwalk, 2026-11-11; V1-5382, V1-5217, V1-5226)

Lane shellwalk adds AFP-V0-9970 to AFP-V0-9977 to the shell plugin
(`internal/liveverify/affected/shell`). Every rule only adds a hold, an edge or a token; none
removes one the plugin had before. The ticket bodies of V1-5217 and V1-5226 were not readable on
the lane host; their gaps are the ones the lane observed and confirmed with bash and dash, named
in build-log entry `docs/build-log/2026-11-11-shellwalk.md`.

- **AFP-V0-9970:** (proposed 2026-11-11; delivery experimental; V1-5382)
  The shell plugin SHALL treat a carriage return as word text, as bash, dash, zsh and POSIX sh
  do: it never ends a word, so the `#` of `echo a\r#;cat golden` is word text and starts no
  comment, and the read after it keeps its token. A here-document delimiter line SHALL match
  the delimiter byte for byte, with no trailing carriage return trimmed, so `EOF\r` does not end
  a body delimited by `EOF` and the body is never lexed as commands. The trap-handler words of
  the fresh-directory rule and the discarded redirections of a directory substitution SHALL be
  split at space, tab and newline only.
- **AFP-V0-9971:** (proposed 2026-11-11; delivery experimental; V1-5382)
  A quoted empty here-document delimiter (`<<''`, `<<""`, `<<-''`) SHALL open a here-document
  whose body ends at the first empty line (after leading tabs are stripped for `<<-`), read as
  data like any other body; its lines SHALL NOT be lexed as commands. Only a missing delimiter
  word opens none. An ANSI-C or locale quoted delimiter (`<<$'EOF'`, `<<$"EOF"`) SHALL end at its
  decoded spelling for a plain quoted string. Only an unquoted, unescaped dollar introduces
  these forms. The plan MUST hold when dialect, locale or escape decoding is uncertain, and
  when an unquoted delimiter holds a command, parameter or arithmetic expansion.
  A quote inside the other quote kind is literal. Only a syntactically active backslash
  escapes the next byte. A shift inside arithmetic commands, expansions or quoted operands
  of `let` MUST NOT open a here-document. An ambiguous shift or redirection MUST hold the file.
  A plain arithmetic command that holds a shift (`((x<<2))`, or one in `if`, `while` or `for`)
  also holds the file, because adjacent subshells start the same way, and so does a shift in an
  array subscript or in the old `$[` form. A word SHALL open a subscript only where a shell
  accepts an assignment: before the command word, and never as the operand of a redirection
  (`2>err[`). A subscript or a `$[` expression that holds a newline or an unquoted `;`, `&` or
  `|`, or that nothing closes, MUST hold the file, because a shell that reads none there runs
  the rest as commands. An arithmetic expansion that closes with `))` does not hold for its shift,
  unless the expression also holds a single quote or a newline.
  A backslash-newline MUST be removed before operators, words and delimiters are recognised, and
  in a here-document body whose delimiter is unquoted before its lines are compared, but not where
  a quote keeps it. Double quotes, comments and command substitutions inside an array value, a
  subscript, an arithmetic expression or a `${` operand MUST be read as such, and one that nothing
  closes MUST hold the file. A process substitution MUST be read as commands in a `[[` test too,
  and an empty one MUST hold the file, because bash drops it. A single quote or `$'` is a quote in
  an array value, a `${` pattern (`#`, `%`, `/`) and an unquoted `${` default. In an arithmetic
  expression, a subscript or a `${name:offset}` bash runs a substitution between such quotes, and
  dash does in `$((`, so a quoted span in arithmetic or a subscript that holds `$`, a backquote, a
  backslash, a double quote or a bracket of any kind MUST hold the file. In an offset, in a `${`
  default inside double quotes and in a here-document body, its `${` operands included, they are
  text, so a substitution after one is read. An assignment whose subscript cannot be matched (more
  than two further levels of brackets, or a quoted `]`) MUST hold the file. An unquoted `${`
  expansion MUST hold the file when its text, quotes removed and nested expansions dropped, holds
  the word `.` or `source` after a blank or one of `-=+/?` and before a blank, or ends with that
  word where the expansion starts a command (`${x:-. ./a.sh}`, `${S:-source} "$X"`), and when its
  quotes cannot be decoded.
  `${ command; }` and `${| command; }` MUST hold the file.
  No other computed command is detected. These forms resolve as if they sourced or ran nothing:
  a command name held in a variable or printed by a substitution (`$D "$X"`, `$(echo .) "$X"`);
  a source or run command after an expansion that leaves no word (`${x/} . "$X"`, and
  `$e bash ./x.sh` with `$e` empty); a script name joined to such an expansion
  (`bash sourced.sh$x`); text that a builtin reads again (`eval`, a `trap` handler,
  `let 'a[$(. ./x.sh)]=1'`, `declare 'a[$(. ./x.sh)]=1'`, or a variable with such text that
  arithmetic expands); `coproc`; a command string built
  by an array, `printf -v`, `read`, `+=` or `$1`; and a script that a shell reads from standard
  input, a device or a process substitution (`. /dev/stdin <./x.sh`, `source <(cat ./x.sh)`),
  except a here-document that AFP-V0-780 scans.
  Forms of one shell are excluded too: in dash an alias of `.` (`alias z=.`), a `[[` that holds
  `&` (`[[ a & . "$X" ]]`) and a `$'` string with an escaped quote, which dash ends there; in
  bash 3.2 a file that ends in a backslash with no newline (`. ./x.sh\`).
  A command string MUST be read after quote removal, `$'` escapes decoded; one whose
  decoding is uncertain MUST hold the file. A variable that a command string
  expands MUST also be read as written when its value holds a backquote, a `$` that starts no
  plain name or a `${` operator.
  Splitting a file into commands MUST cost work in proportion to its size; the bound covers the
  lexer, not the resolution of the commands it returns. It makes at most two readings, each stopped
  after 64 units a byte plus 4,096 (a unit is a byte read, read again or copied) or at 1,000
  constructs open at once. A construct that nothing closes ends the first reading, and the second
  takes its brackets as plain text. A reading that stops MUST hold the file.
  Inside a command substitution, a body line that starts with the
  delimiter and whose rest holds the unbalanced `)` SHALL end the body, its rest lexed as the
  shell text that closes the substitution (bash ends `$(cat <<''` at the `)` line and
  `$(cat <<EOF` at `EOF)`). A here-document that no delimiter line ends, one so cut, one whose
  operator line closes its substitution or ends the text SHALL hold the file as a
  `shell:dynamic-source`: shells disagree on such a body (dash
  refuses the substitution forms), so it is never treated as complete data. The same holds for a
  command string and a trap handler holding one.
- **AFP-V0-9972:** (proposed 2026-11-11; delivery experimental; V1-5217)
  The AFP-V0-9134 tree-walk test SHALL read option values both ways: once with no option taking
  a value, which names every word that may be a path, and once with every option of `grep`,
  `rg`, `ag`, `ack`, `ls`, `du` or `tree` that is not listed as taking no value consuming the
  next non-option word, which names the fewest. The test walks the tree when either reading
  leaves no path operand or a `.` operand, so `grep -rm 1 FIXME`, `rg -g '*.go' FIXME`,
  `du -d 1` and `tree -L 2` are `shell:tree-walk`. The AFP-V0-9133 listed directories keep the
  first reading.
- **AFP-V0-9973:** (proposed 2026-11-11; delivery experimental; V1-5217)
  A shell test SHALL be a `shell:tree-walk` unbounded reader when it runs `git ls-files`,
  `ls-tree`, `grep`, `status`, `diff`, `diff-files`, `diff-index`, `diff-tree`, `clean`, `log`,
  `reflog`, `show` or `whatchanged` (after any wrapper, AFP-V0-9975) in a repository not proven
  private: the output is paths, or text about paths, chosen by the working tree, the index or
  the history of every path. Proven private means every `-C`, `--git-dir` and `--work-tree`
  value and every `GIT_DIR` or `GIT_WORK_TREE` assignment starts with a private temporary root,
  or, with none of them, an earlier `cd` of the file's own commands in the same straight-line
  list changed to such a root (unconditionally, or followed by `|| exit`) with no other
  directory change between. A private root here is an AFP-V0-2204 temp root, also admitting the
  one assignment form `NAME=$(mktemp -d ...) || exit [N]`; AFP-V0-2243 keeps refusing it for
  path tokens. The repository's shell tests this rule makes unbounded are recorded in
  `.corvint/unbounded-readers.json` with their reasons.
- **AFP-V0-9974:** (proposed 2026-11-11; delivery experimental; V1-5217)
  A shell test that runs `awk`, `gawk`, `mawk` or `nawk` with a program file (`-f`, `--file`, or
  gawk's `-i`/`--include`, `-E`/`--exec`, `-l`/`--load`) or `sed` with a script file (`-f`,
  `--file`, a short group holding `f`) SHALL be an unbounded reader with the reason
  `shell:runs-toolchain`, as a language toolchain is (NSA-V0-011): what that program reads by
  `getline`, a redirection or an `r` command no word of the test names. Every word before `--`
  is read as a possible option, past option values and the program operand.
- **AFP-V0-9975:** (proposed 2026-11-11; delivery experimental; V1-5226)
  When a command's first word (past assignments) runs its operand as an external command (`env`,
  `sudo`, `timeout`, `exec`, `command`, `nohup`, `time`, `run`, `xcrun`) or is a wrapper runner
  (`nice`, `ionice`, `stdbuf`, `setsid`, `taskset`, `flock`, `xargs`, `strace`, `valgrind`,
  `unshare` and the others named in `wrapperRunners`), the first later word that is a shell, a
  toolchain, a tree walker, git, awk or sed SHALL be classified as a command too, in addition to
  the command word the plugin reads on the base, so `sudo -u u bash x.sh` links `x.sh`,
  `nice -n 5 go test` runs a toolchain and `env -u X find .` walks the tree, while the script of
  `exec script/heavy.sh go test` keeps its edge. Unless that command word is already a path or
  computed word, every later word of such a command that holds a `/` SHALL be linked as a
  repository script when it names one. Control words (`if`, `then`, `!`, ...) lead no wrapper,
  and `command -v` and `-V` stay lookups. Write detection (NSA-V0-016) does not look through
  these wrappers.
- **AFP-V0-9976:** (proposed 2026-11-11; delivery experimental; V1-5226)
  A shell file SHALL be an unbounded reader with the reason `shell:dynamic-source` when any of
  its commands assigns or exports an interpreter startup name: `BASH_ENV`, `ENV`, `ZDOTDIR`,
  `BASH_LOADABLES_PATH`, `AWKPATH`, `AWKLIBPATH`, `GCONV_PATH`, `RUBYOPT`, `RUBYLIB`,
  `NODE_OPTIONS`, `NODE_PATH`, `PYTHONPATH`, `PYTHONSTARTUP`, `PYTHONHOME`, `PYTHONUSERBASE`,
  `JAVA_TOOL_OPTIONS`, `_JAVA_OPTIONS`, `JDK_JAVA_OPTIONS`, `PHPRC`, `PHP_INI_SCAN_DIR`,
  `TCLLIBPATH`, `LUA_PATH`, `LUA_CPATH` or `LUA_INIT` and their versioned forms (`LUA_PATH_5_4`),
  a `PERL`-prefixed name longer than `PERL`, or an `LD_`, `DYLD_` or `BASH_FUNC_` name. An assignment word counts anywhere among a
  command's words (a prefix, a standalone assignment, which also changes an inherited exported
  value, or one after `env` or another wrapper), as do a bare name given to `export`,
  `declare`, `typeset`, `readonly`, `local`, `read`, `printf`, `getopts`, `for`, `select`,
  `mapfile` or `readarray`, and a `${NAME=...}` or `${NAME:=...}` expansion. The interpreter
  then reads a file no word links. A helper source holding one is a dynamic source for every
  file that sources it. An assignment whose unquoted value is empty, which clears the name, or a
  `:`-separated list of absolute literal paths names no repository file, as a `source` of an
  absolute literal names none, and is not counted.
- **AFP-V0-9977:** (proposed 2026-11-11; delivery experimental; V1-5226)
  NSA-V0-016's dropping of the written operands of `mkdir`, `cp` and `mv` SHALL apply only when
  those names run the standard utilities: in a file that defines a function named `cp`, `mv`,
  `mkdir`, `command`, `builtin` or `exec`, runs any `alias`, `hash` or `enable` command, or
  assigns `PATH`, every operand of those commands SHALL stay a read word. A `>` or `>|` target is
  still dropped, since the shell truncates it before the command runs.

### Scripts a file writes from a here-document (lane rc5-missed, 2026-12-22; V1-5013)

- **AFP-V0-780:** (accepted 2026-12-23 by the owner; delivery experimental; V1-5013)
  When a shell file may run a script that it writes from a here-document
  (`cat >run.sh <<EOF`, then `bash run.sh`), the plugin SHALL scan every here-document of that
  file as commands, in addition to reading it as data, so the body's commands add the edges,
  holds and frontiers that the file's own commands would. The file may run one when a name it
  writes may be a name it runs or sources, or when a shell reads its standard input
  (`bash <<EOF`, `cat <<EOF | bash`) or a command string whose first text is not fixed. Written
  names are the targets of every redirection, the operands of the command that reads the
  here-document, and the operands of `tee`, `cp`, `mv`, `ln`, `install`, `dd` and `rsync`. Names
  are compared by last component only. A computed or globbed part matches any text, so a wholly
  computed name meets every name. Devices and descriptor numbers are no names. A bare command
  word counts only when a written name equals it. A here-document that a `python`, `node`,
  `ruby` or `perl` command reads as its program, or whose `#!` line names no shell, is not
  scanned.
- **AFP-V0-781:** (accepted 2026-12-23 by the owner; delivery experimental; V1-5013)
  The commands of a here-document whose delimiter is quoted, or whose text escapes a `$` or a
  backquote, SHALL be resolved against the assignments of the here-document and the values the
  file gives the same names, a name that only the file assigns taking an unknown value too. No
  directory form (`$0`, `$BASH_SOURCE`) in the here-document's own text SHALL resolve there,
  because the written script runs from another place, so a source through one holds the file as
  `shell:dynamic-source`. A value the file gives a name keeps the directory it has in the file
  (AFP-V0-787). The commands of any other here-document resolve as the file's own.
- **AFP-V0-782:** (accepted 2026-12-23 by the owner; delivery experimental; V1-5013)
  The here-documents scanned for one file SHALL total at most 8 times its size, nested ones
  counted at each level. Text past that bound, and a scanned here-document that itself holds one
  no delimiter line ends, SHALL hold the file as `shell:dynamic-source`.
- **AFP-V0-785:** (accepted 2026-12-23 by the owner; delivery experimental; V1-5013)
  A here-document that `read -r -d '' NAME` puts in a variable SHALL NOT be scanned under
  AFP-V0-780 when the file uses the variable only as a program of another language: every use is
  the quoted operand of `perl -e`, `ruby -e`, `node -e` or `python -c`, in command position, and
  there is at least one. Any other mention of the name outside a comment, a comment that expands
  it otherwise, a second operand or another option of `read`, and a `read` inside a command
  string or a scanned here-document SHALL leave the here-document scanned. The uses of all names
  SHALL be read in one pass over the file.
- **AFP-V0-786:** (accepted 2026-12-23 by the owner; delivery experimental; V1-5013)
  The script a shell runs SHALL be its first operand after its options, where these options take
  the next word: `-o` and `+o` (an option name), `-O` and `+O`, `--rcfile`, `--init-file` and
  `--emulate`, and in ksh `-R`. In a cluster (`bash -euo pipefail run.sh`) each `o` and `O` takes
  one word, in order. ksh and zsh also read the name attached (`-opipefail`), so there the
  attached and the separate reading both count. The file of `--rcfile`, `--init-file` and `-R` is
  a run target as well. `-c` in any cluster (`-xc`) makes the first operand a command string, and
  a shell without an operand, or with `-s`, runs its standard input, so the file of an input
  redirection is then a run target. A word that starts with an expansion and may hold options or
  nothing (`bash $flags run.sh`, `bash "${opts[@]}" run.sh`) is both an option and an operand, so
  the next word stays a target. The rule covers `bash`, `sh`, `dash`, `ash`, `zsh`, `ksh`,
  `ksh93`, `mksh`, `yash` and `rbash`, also below a directory and through `busybox` and `toybox`.
- **AFP-V0-787:** (accepted 2026-12-23 by the owner; delivery experimental; V1-5013)
  In a computed run target and in the values it reads, each directory form of the file (`$0`,
  `$BASH_SOURCE`, `$(cd "$(dirname "$0")/.." && pwd)`), wherever it stands in the text, SHALL be
  read as the repository directory it names, and `$PWD` and `$(pwd)` as the repository root. A
  script written from a here-document inherits these places from the file that writes it, so
  `"$ROOT/script/x.sh"` in the body links the script whether the body expands `$ROOT` when it is
  written or when it runs. A directory form of the written script itself (AFP-V0-781) is an
  unknown part: a target that joins it to the name of an owned script SHALL hold the file as
  `shell:dynamic-source`.
- **AFP-V0-788:** (accepted 2026-12-23 by the owner; delivery experimental; V1-5013)
  An edge from a shell file to a file it runs or sources SHALL select as before, and SHALL be no
  proof of coverage where AZU-V0-006 carries readers to their callers, since the caller need not
  check what the other file says. A file that tests reach only over such an edge, or over one of
  AFP-V0-884, SHALL count as untested there. The list of uncovered files still counts it as
  reached. The rule covers each run and source the plugin links, whatever its form. The graph
  cache stores the attribute, so its profile SHALL advance to `corvint-affected-graph-cache/6`
  (TJAA-V0-1187 advances it to `/7` and AFL-V1-007 to `/9`).

### Defaults of every parameter (lane rc5-missed, 2026-12-22; V1-5655)

- **AFP-V0-783:** (accepted 2026-12-23 by the owner; delivery experimental; V1-5655)
  The shell plugin SHALL keep, as path tokens, the word of every value-supplying expansion that
  AZU-V0-8920 leaves unread: one nested deeper than 8, and one of an indirect (`${!X:-P}`),
  special (`${#:-P}`) or subscripted (`${arr[0]:-P}`) parameter. When the text joined under
  AZU-V0-8920 still holds such a form, the text is read twice more, with every default joined in
  place at any depth and with every opener through its operator blanked, which leaves each
  default alone. Both reads only add tokens. The word of a `?` form stays an error message.
  When an expansion changes the text of a variable the file sets, so that no literal spells the
  result, the plugin SHALL keep the results as path tokens. It works out a removal (`${F#P}`,
  `##`, `%`, `%%`), for every result it may have where part of the value is unknown, a
  replacement of text without glob syntax, and `${!F}` for the names the file gives `F`. A result
  it does not work out (a substring, a replacement by pattern, a case change, an `@` operator, an
  unknown `${!F}`) SHALL hold the file as `shell:dynamic-source` when a word that may open a file
  takes it and the variable holds a path outside `/dev` and the temporary directory. In a word
  whose values a bound cut, each expansion that changes text is judged alone. There, and only
  there, one that ends where a name ends (an array slice, `${L%% *}`, `${A#*=}`, `${D%/}`, a removed
  quote or blank, a replaced `@NAME@` mark) reads as the plain value, whose names are tokens
  already. A variable has at most 256 values, and one with more counts as unknown. The words of a
  file visit at most 65,536 values while its expansions are read alone, and a word past that counts
  as unknown. A name that every function using it declares local is a variable of each function. A
  word opens no file when it is an operand of `echo`, `printf`, `exit`, `return`, `true`, `false`,
  `:`, `mkdir` or `rmdir`, a text comparison of `test` or `[[`, an operand of a function that only
  passes it to those, or an assignment or `for` list, whose uses of the name count instead. That
  exception ends when the text goes to a file, a pipe or a substitution, itself or with a block or
  `exec`, and, for a name, when the file exports it, sources a file or uses `eval`. It also ends
  in each function whose output goes there, and in each function that one runs. A function named in
  an argument, in an assigned value or by a word computed in part (`check_$kind`) counts as such a
  one. In these functions a command sent to `>&2` keeps the exception and passes it to the function
  it runs, unless the file sends the errors of a function, a block, `exec` or a computed command to
  a file, a pipe or a descriptor. The functions are told apart only where the text shows each call.
  The exception ends in every command of a file that defines a function when one that counts is
  defined twice or has no brace body. It ends in every command, `>&2` or not, when the file sources
  a file, uses `eval` or `set -a`, is sourced by another shell file, or runs nothing outside its
  functions but declarations, shell settings, `trap` and sourcing. When a command word is wholly
  computed (`"$f"`, `"${1:-emit}"`, `"$@"`, `"$(b)"`) or has quotes or a pattern left in it, the
  exception ends in every function, and in every command if one function is defined twice or has no
  brace body.
- **AFP-V0-784:** (accepted 2026-12-23 by the owner; delivery experimental; V1-5655)
  In a computed run target (TSP-V0-960), the default or alternative of a positional,
  special, indirect or subscripted parameter SHALL be a value the target may take, beside an
  unknown one, as a plain name's default is. A target that reads such a default, itself or
  through a variable, SHALL stay a computed command for the walk facts of AFP-V0-9990, since the
  parameter may name any other script. A source through such a default keeps the
  `shell:dynamic-source` hold. Every other expansion form of a name the file sets SHALL be read
  too: `${F?W}` and `${F:?W}` as the value of `F`, `${F+W}` and `${F=W}` as `W` or that value, a
  removal and `${!F}` as in AFP-V0-783, an array member or slice as every member, an unquoted
  value as each of its words, and `$(echo X)`, `$(printf ... X)`, `$(realpath X)`,
  `$(readlink X)` as `X` or an unknown value. `${F:=W}` also gives `F` the value `W` for later
  commands, and an assignment after a reserved word (`then F=X`) counts as any other. When the
  file name of a target stays unknown and comes from text of the file, the file SHALL be held as
  `shell:dynamic-source`. A name that the file never sets stays outside the model (TSP-V0-960).

### Command-running environment names and interpreter preload options (lane selwalk1113, 2026-11-13; V1-5217)

Lane selwalk1113 closes the two remaining V1-5217 forms. Both rules only add a hold.

- **AFP-V0-9710:** (proposed 2026-11-13; delivery experimental; V1-5217)
  A shell file SHALL be an unbounded reader with the reason `shell:dynamic-source` when any of
  its commands assigns, exports or default-assigns a command-running name: `PAGER`, `GIT_PAGER`,
  `MANPAGER`, `EDITOR`, `VISUAL`, `GIT_EDITOR`, `GIT_SEQUENCE_EDITOR`, `GIT_SSH`,
  `GIT_SSH_COMMAND`, `GIT_ASKPASS`, `SSH_ASKPASS`, `GIT_EXTERNAL_DIFF`, `GIT_PROXY_COMMAND`,
  `LESSOPEN` or `LESSCLOSE`, in every AFP-V0-9976 position (a prefix, a standalone assignment, an
  assignment after `env` or any other wrapper such as `command env PAGER=...` or
  `nohup env GIT_SSH_COMMAND=...`, a bare name given to a naming command, a `${NAME:=...}`
  expansion). The program runs that value as a command line, which no operand of the file names.
  A value that is empty, a `:`-separated list of absolute literal paths, or one bare command word
  with no `/`, blank, expansion, quote-removed operator or glob character (`GIT_EDITOR=true`,
  `PAGER=cat`) names no repository file and is not counted. Each absolute path SHALL be one
  unquoted word with no blank, quote, escape, shell operator or expansion; any other value, such
  as `GIT_SSH_COMMAND='/bin/sh tools/ssh.sh'`, may pass a repository file as an argument and is
  counted, as is every quoted or escaped value except an empty one. `GIT_EXEC_PATH` and
  `GIT_TEMPLATE_DIR`, whose directories git runs commands and hooks from, are AFP-V0-9976
  startup names.
- **AFP-V0-9711:** (proposed 2026-11-13; delivery experimental; V1-5217)
  An interpreter run whose first operand is an option, joined (`--import=./x.mjs`,
  `--require=x.cjs`, `--loader=./x.mjs`, `--preload=./x.ts`) or separate (`--import ./x.mjs`,
  `-r x`), SHALL NOT read that option's value as the program operand: a helper's run of `node`,
  `bun` or another AFP-V0-9990 interpreter so spelled is opaque (`interpreter`, or `toolchain`
  for a toolchain), and a test that runs `node` stays a `shell:runs-toolchain` unbounded reader
  (NSA-V0-011), so the preload file is never judged unread.

### Read-scope declaration edits narrow again when attributable (lane selwalk1113, 2026-11-13; V1-5465)

NCM-V1-006 (V1-5424) made every edit of `.corvint/test-read-scopes.json` and
`.corvint/test-read-scope-literals.json` run every test. Under the owner's 2026-11-12 decision that
filed V1-5465, the two files narrow again where the AFP-V0-012 selector can attribute the edit,
recorded as an owner-delegated amendment of NCM-V1-005 and NCM-V1-006 in
`docs/specs/non-code-map-v1.md`. No other configuration path changes.

- **AFP-V0-9712:** (proposed 2026-11-13; delivery experimental; V1-5465)
  For an edit of `.corvint/test-read-scopes.json`, the selector SHALL print
  `noncode read-scope-declaration .corvint/test-read-scopes.json` and keep its attribution, with
  no full run for that path, only when the current declaration is valid and the base declaration
  of AFP-V0-050 is known (a full commit, no snapshot, a readable tree and declaration, every
  declared directory an observed Go package at that commit). The attribution then selects each
  package whose key was added, whose entries changed or whose key was removed, each package whose
  declared scope holds the declaration, and each rule (c) reader of the declaration, each on its
  own `declared` or reader line. When the current declaration is invalid or the base is unknown,
  the edit SHALL select everything with `FALLBACK corvint-config .corvint/test-read-scopes.json`.
- **AFP-V0-9713:** (proposed 2026-11-13; delivery experimental; V1-5465)
  For an edit of `.corvint/test-read-scope-literals.json`, which changes no package's test and is
  read only by the declaration tools, the selector SHALL print
  `noncode read-scope-declaration .corvint/test-read-scope-literals.json` and keep its
  attribution of that file's readers only when the current file is absent, or a regular file of at
  most 1 MiB that is exactly `{"profile":"corvint-test-read-scope-literals/0","literals":
  {PACKAGE:{PATH:REASON}}}` with valid relative package and path names, at least one path per
  package and a non-empty reason for every path. Any other content, including a symbolic link,
  SHALL select everything with `FALLBACK corvint-config`; an edit no package attributes falls
  back as any unattributed path does.

### Flat selection, one witness shape, `--json` and `--head` replay (lane affux, 2026-11-11; V1-4399)

Fail-closed rule for AFP-V0-9987 to AFP-V0-9989: the classes known to need tests the plan cannot
bound widen and never narrow. An unresolved package (a unit AFP-V0-012 rule (d) selects as
`UNBOUNDED_READER`) stays selected on every change; any plan input `--head` would have to read
outside Git objects is refused, never read from the checkout; a base whose identity cannot be
proven widens (AFP-V0-800 already plans a pull request against the tested merge's first parent and
goes FULL with a named `pr-base-*` reason otherwise; V1-5211 found no CI consumer that narrows on a
stale event base, see build-log entry `2026-11-11-affux`). The members AFP-V0-9987 adds are
reporting only: they are derived from `plan.selected` after selection and never change
`plan.selected`, `plan.scope`, `plan.unknown`, `provider`, advice or the exit status.

- **AFP-V0-9987:** (proposed 2026-11-11; experimental; V1-4399) The default `affected-plan/1`
  document SHALL carry the top-level member `selectedFlat`, an array that is always present
  (empty when nothing is selected) with one object per `plan.selected` entry, in the same order:
  `unitId`; `test`, the Go package import path for a `go:` unit, the unit's only test file when
  the `--full` plan lists exactly one, and the unit ID otherwise; `witness`, the witness kind;
  `dirtyPath`, the witness's dirty path; and `reason`, one line naming the dirty path and the
  witness detail (the unbounded cause's unit and read, the glob, the read-scope declaration entry,
  or the chain length when it exceeds one unit). The `--full` (`affected-plan/0`), `--by-path`,
  `--summary` and `--format text` documents are unchanged by this member. The member is an
  optional addition under CCF-V1-006. The `summary` object of the `affected-plan/1` document, and
  so of the `affected-summary/1` verdict that embeds it, SHALL carry
  `unresolvedPackages`: the number of selected `go:` units whose witness kind is `UNBOUNDED_READER`,
  the Go packages whose reads no literal or read-scope declaration bounds and which every change
  selects (AFP-V0-012 rule (d); the affected counterpart of `tools/gate-affected-select
  -unresolved`). `summary.line` and the text forms are unchanged. The fail-closed rule above SHALL
  be tested: on one fixture plan, `plan.selected` with these members present is the same list as
  the receipt projected without them, `selectedFlat` names exactly the units of `plan.selected` in
  order, and the `--full` plan selects the same unit IDs; a fixture with an unresolved package
  keeps it selected and counts it. The core-freeze goldens `affected-committed-range.json` and
  `affected-worktree.json` gain only these two members.
- **AFP-V0-9988:** (proposed 2026-11-11; experimental; V1-4399; extends TSP-V0-7311 (V1-4439) and
  documents AFP-V0-035, AFP-V0-640 and AFP-V0-990 without changing their wire) The compact plan, the `--full` plan and the
  `--by-path` document SHALL emit every witness as one object shape: `kind` (string) and
  `dirtyPath` (string), always; `viaLength` (integer), always in the compact plan and `--by-path`
  and never in `--full`; `via` (array of unit IDs), always in `--full` and in the compact plan only
  for a chain `plan.viaLinks` cannot state (AFP-V0-640), never in `--by-path`; `anyDirtyPath`
  (`true`, only on `UNBOUNDED_READER`); `cause` (`{unit, reads}`, only on `UNBOUNDED_READER`);
  `glob` (string); and `readScope` (`{declaration, entry}`). No witness carries another member. A
  witness of each of the three documents SHALL decode into one type that rejects unknown members,
  and a unit both plans select SHALL carry the same `kind`, `dirtyPath`, `cause`, `glob` and
  `readScope` in each, with `viaLength` equal to the length of the `--full` `via`. The plan forms
  of `corvint affected` SHALL accept `--json` once and without a value as `--format json`: the output is
  byte-identical to the same invocation without it, because the default output is already JSON.
  `--json` with `--format text` SHALL refuse with exit 2, naming that the two conflict and that
  JSON is the default; a repeated `--json` or one with a value SHALL refuse like any repeated
  switch. `corvint affected --help` SHALL say so. The `jobs`, `audit`, `discovery`, `cache` and
  `--ownership-audit` forms are unchanged.
- **AFP-V0-9989:** (proposed 2026-11-11; experimental; V1-4399) `corvint affected --base BASE
  --head HEAD` SHALL plan the commit pair from Git objects alone, without reading the root's
  working tree, index or untracked or ignored files: HEAD is resolved in the root repository as
  `--base` is (full id, prefix of at least 7 digits or a revision); Corvint copies the root
  repository's objects into a private temporary directory outside the repository (a local `git
  clone --no-checkout` with the hermetic Git configuration, hooks off; never `--shared`, whose
  borrowed object store the alternates denial of CEM-V1-323 refuses), checks HEAD out detached
  there, plans `--base BASE` over that clean checkout with the unchanged planner, and removes the
  directory before it exits, on success and on failure. The receipt is the `--base` receipt of a
  clean checkout of HEAD: `revision` is HEAD, the dirty set is the committed range BASE..HEAD, and
  `summary.worktree` is 0. The AFP-V0-846 and AFP-V0-9730 judgement applies to HEAD as to any plan,
  so a replay of a historical HEAD with a binary built elsewhere needs `--accept-stale-binary`, as
  `tools/selection-baseline` passes it. `--head` without `--base` SHALL refuse; so SHALL `--head`
  with any option whose input lies outside Git objects: `--path`, `--paths-from`, `--worktree`,
  `--snapshot`, `--require-clean`, `--fail-fast-order`, `--by-path`, `--provider`,
  `--provider-command`, `--repository`, `--repository-base`, `--appmap-impact`,
  `--playwright-config`, `--playwright-discovery`, `--playwright-env`, `--line-index`,
  `--line-exec` and `--line-test-timeout`, each exit 2 naming the option and that `--head` reads
  only Git objects. A HEAD tree that holds a gitlink (its content is not in this repository's
  objects) or a symlink other than the canonical documentation alias, or a clone or checkout that fails, SHALL refuse with exit 2 and the error code
  `unsupported-affected-head`, writing no plan. The temporary directory is transient private
  scratch like the `--snapshot` scratch of `plansnapshot.Materialize`, never repository, Git,
  trace or `.corvint/` state, and never an input beyond the Git objects it was written from.
  The only admitted symlink is root `CLAUDE.md` with literal target `AGENTS.md` and a regular
  root blob at that path. Verify the link blob before checkout and its literal value afterward.
  A missing target, a chain, a different target or a host unable to create the link must refuse.

### Location sources reach rule (d) (V1-3999)

Lane nomiss (2026-11-11). A test that rebuilds the repository root from `runtime.Caller`, or reads
a directory named by the environment, carries no literal that rule (d) or rule (c) can see, so
before this change it was treated as bounded and skipped on changes to files it reads. The
requirements below hold such a package unless every value the source yields is used in a way that
cannot form a path. They are keyed on sources, not on reads, so a use they do not list holds the
package. The design, the closed-world argument and its residuals, the measurements and the
mutations are in `docs/build-log/2026-11-11-nomiss.md`. Run-time confinement (AFP-V0-023) already
refuses such a read for a package that declares a read scope, which the selector drops from
rule (d); these requirements matter for undeclared packages.

- **AFP-V0-3660:** (proposed 2026-11-11; delivery experimental; V1-3999) Amending AFP-V0-012
  rule (d), AFP-V0-467 and AFP-V0-810: rule (d) in `internal/gateselect` and in the planner's Go
  plugin (root and nested modules) SHALL treat as a location source each reference, under the
  local name the file's import gives the package or through a dot import, called or not, to
  `os.Getenv`, `os.LookupEnv`, `os.Environ`, `os.ExpandEnv`, `syscall.Getenv`, `syscall.Environ`,
  `syscall.Getwd`, `syscall.Getcwd`, `runtime.Caller`, `runtime.FuncForPC`,
  `runtime.CallersFrames` and `filepath.Abs`, and, in a file that imports `os/exec`, each call
  `X.Environ()` of any receiver, an environment list judged as `os.Environ` is, since with `Env`
  nil `(*exec.Cmd).Environ` returns the process environment and the receiver's type is not known
  without type checking (nomiss review P1; a method value `X.Environ` that is not called where it
  is named is not seen). `syscall.Getwd` and `syscall.Getcwd` are the working
  directory and no use of them is safe; `filepath.Abs` of an absolute string literal is no source,
  of a plain relative literal (AFP-V0-3662) its value result is followed as a bounded join, and of
  anything else its value result is followed as a location. A reference whose values are not all
  used safely (AFP-V0-3661, AFP-V0-3662) SHALL make the package an unbounded reader. A file
  holding a `//go:linkname` directive or importing `"C"` SHALL do the same, since either can reach
  a source the scan cannot name, and so SHALL a file that declares a package-level `len` or
  `append`, since the scan reads an unresolved `len` or `append` in any file of the package as the
  builtin. `runtime.Callers` yields program counters only and is no source. Frame metadata alone
  stays outside rule (d) as AFP-V0-810 states; a frame's file used as more than metadata is a
  read. A source is no lexical reason, so in the planner a `//corvint:read-kinds fixtures` file
  (AFP-V0-9005) keeps its sources; under `//corvint:read-kinds .go go.mod` (AFP-V0-9000) a source
  is one of the file's reasons the declared globs replace, as its other reasons are.
  `internal/gateselect` reads neither declaration and keeps every such reason, so it holds a
  superset there. Failure mode: a file whose source cannot be parsed holds every source it names.
- **AFP-V0-3661:** (proposed 2026-11-11; delivery experimental; V1-3999) A source value SHALL be
  used safely only when it is discarded or assigned to the blank identifier; bound by `:=`, `=` or
  `var` to a local variable whose every read is a safe use (a plain reassignment is no read; a
  variable reached again while its reads are being checked is safe only when it is reached with
  the same kind of value, a copy, and a transform written back, such as `v = filepath.Dir(v)`,
  directly or through another variable, SHALL hold the package); an
  operand of a comparison, a switch tag, the argument of `len`, of `strconv.Atoi`, `ParseBool`,
  `ParseInt`, `ParseUint`, `ParseFloat` or of `time.ParseDuration`; for the raw value of
  `os.Getenv`, `os.LookupEnv` or `syscall.Getenv` of a literal variable name `NAME`, untransformed,
  the right operand of `+` after the literal `"NAME="` of that same name, where that sum is an
  element of a `[]T{...}` literal or a variadic argument of the builtin `append` that is itself
  used safely as an environment list; for `os.Environ`, `syscall.Environ` and such an environment
  list, the value of the `Env` key of an `exec.Cmd` literal, or of an assignment to the `Env`
  field, of a proven command local, directly or through `append`, `slices.Clip` or
  `slices.Clone`, or the argument of `len`. A proven command local is a local variable whose only
  assignment is its definition by `:=` from `exec.Command`, `exec.CommandContext`, `exec.Cmd{...}`
  or `&exec.Cmd{...}`, and whose every other use is a member selector that is neither a read of
  `Env` nor `Environ`; it is never passed, returned, stored, copied, reassigned or address-taken.
  For `LookupEnv`, `syscall.Getenv` and `runtime.Caller` only the value result is followed; for a
  `*runtime.Func`, `Name` and `Entry`, and `FileLine`, whose file is followed; for
  `*runtime.Frames`, `Next`, whose frame is followed; for a frame, `Function`, `Line`, `PC`, `Func`
  and `Entry`, and `File`, which is followed. The result of `filepath.Dir`, `Join`, `Clean`,
  `FromSlash`, `ToSlash`, `path.Dir`, `Join`, `Clean`, the value result of `filepath.Abs` and any
  other `+` of a location SHALL be followed as a location, and is no raw environment value. Every
  other use SHALL hold the package, including a function value that is not discarded, a value
  bound to a package-level variable, stored in a field, returned, passed to any other function or
  method, or whose address is taken; an entry of a computed name or of another variable's name; an
  entry in an argument vector, in `Args` or in any list that does not reach a proven command's
  `Env`; an environment list in the `Env` field of any other type or of a parameter.
- **AFP-V0-3662:** (proposed 2026-11-11; delivery experimental; V1-3999) A location joined to
  plain literal components SHALL be bounded by those components' rule (c) tokens (AFP-V0-2203,
  AFP-V0-2240): `location + "/a/b"` or `filepath.Join(location, "a", "b")` (or `path.Join`), whose
  every literal component is not empty, `.` or `..`, holds no backslash and no glob character, and
  at least one of which is made only of path token characters. Such a join SHALL be used safely
  only as a comparison operand or as the first argument of `os.ReadFile`, `os.Stat`, `os.Lstat` or
  `os.ReadDir`, whose results carry no path, or of a further such join, or bound to a local so
  used. Anything else SHALL hold the package, including `filepath.Dir`, `filepath.Glob`, a
  command, a return, a store, `os.Open` and `os.OpenFile` (the file's `Name` is the path) and
  `filepath.Walk` and `WalkDir` (the callback receives full paths), since `filepath.Dir` of any of
  those can climb above the join.
- **AFP-V0-3663:** (proposed 2026-11-11; delivery experimental; V1-3999) A held source SHALL give
  the reason `<file> calls <source>, whose value may name a repository path` (`<source> (dot
  import)` for a dot import), or `<file> has a //go:linkname directive, which can reach a location
  source the scan cannot see` and the same for `cgo (import "C")`, or `<file> has a package-level
  declaration of len or append, which hides a builtin the location-source scan trusts`, marked
  after every literal and locator reason of every file of the package, whichever file sorts first.
  As for any reason, a non-test reason replaces a reason of test files alone, since it makes the
  package locate the root; otherwise the package keeps naming its earlier reason. A source in a
  non-test file SHALL make the package locate the root for every dependent rule (d) reaches, as
  `os.Getwd` does; an owner-declared gated locator (TSP-V0-003) applies to it unchanged.
- **AFP-V0-3664:** (proposed 2026-11-11; delivery experimental; V1-3999) A location whose only use
  that is not safe is `name.Dir = location`, where `name` is a proven command local (AFP-V0-3661)
  defined by `exec.Command` or `exec.CommandContext` whose `Args`, `Path` and `Environ` are never
  named (with `Env` nil, `Environ` appends `PWD=<Dir>`) and whose `Dir` is never read, SHALL hold the package in `internal/gateselect`, and in the planner
  unless the AFP-V0-2200 scan of the same file proves that call a `go list` reading only the import
  graph from a proven directory and the unit observes no source by another channel (AFP-V0-9010).
  An unproven listing SHALL hold the package whatever its source: the whole-module fallback of
  AFP-V0-9010 and AFP-V0-9600 follows source, tool-source and embedded paths, not every file an
  unproven `go list` can read (a `default.pgo` profile, a file a flag names, a path read back out
  of its output). A nested module's unit has no such scan and SHALL be held.
- **AFP-V0-3665:** (proposed 2026-11-11; delivery experimental; V1-3999) The residuals of the
  closed-world argument SHALL stay named, not inferred to be bounded: a path parsed out of
  `runtime.Stack` or `debug.Stack` text, of a `log` line written with `log.Llongfile` (or
  `Lshortfile`) or of a `slog.Record`'s `Source` (residual R2); host locations the standard library reads from the
  environment (`os.UserHomeDir`, `UserCacheDir`, `UserConfigDir`, `TempDir`, `exec.LookPath`,
  `os/user`, `go/build`, `runtime.GOROOT`); the argument vector and flags (`testing`'s
  `-test.outputdir` and `T.ArtifactDir` included); `os.Executable`; another process's output, a
  pipe or a socket; a child process that reads a location from its own environment, inherited
  whole or re-exported under the same name, or that expands a variable in literal shell text;
  file contents; `/proc/self` pseudo-files; an absolute literal naming the checkout; a tracked
  symbolic link under a computed read; assembly and `unsafe` memory reads; and third-party
  modules. Each is listed in the build log with its reason.

### Computed driver invocations only where the executed command is unknown (V1-5179)

Lane compsite (2026-11-11; V1-5179, with V1-5159 as its acceptance rerun) adds AFP-V0-3600 to
AFP-V0-3602. The measurement, the classification of every computed-site reason and the replay are
in `docs/build-log/2026-11-11-compsite.md`. Each requirement is proposed and experimental; none is
owner-accepted.

- **AFP-V0-3600:** **Evaluation confined to an admitted cache value.** (proposed 2026-11-11;
  experimental; lane compsite, V1-5179) An evaluated make target (AFP-V0-3122) that runs an
  uncertified command SHALL NOT be kept a `driver:computed-invocation` site by the AFP-V0-3122
  hedge when all five conditions hold:
  1. Its recipe lines, expanded again with every make variable unknown (every name the file
     assigns or not, `MAKE`, `MAKEFILE_LIST`, and every target-specific, pattern-specific,
     `override`, `define`, environment and command-line value) and every automatic variable
     unknown except `$@`, `$(@D)` and `$(@F)` of a non-pattern target, carry an unknown part only
     in the value of a `GOCACHE` assignment that is a command prefix or an `env` operand. No
     other word holds one: no command word, operand, option, other assignment, `cd` or `pushd`
     operand, redirection target, sourced file, word of a command substitution or text of an
     inline script.
  2. That expansion scans with no computed reason, reaches no `$(shell ...)`, unmodeled
     function or evaluation effect, and stays exact within the AFP-V0-3121 walk bound.
  3. Every prerequisite line of the target, expanded the same way, holds no unknown part.
  4. Make reading the target's file left it neither evaluated nor uncertified: no include,
     export, recipe shell, read-time command, bare statement or remainder recipe marked it
     (AZU-V0-610, AFP-V0-3127).
  5. The target reads the whole tree (AFP-V0-9401): a `go run`, `find`, `rg`, `git ls-files` or
     `git grep` it runs gives it the `/*` file-set edge.

  Such a target keeps the edges of the default-invocation alternatives (AFP-V0-3121) and of the
  second expansion, including its AFP-V0-9401 file-set read. Soundness: under condition 1 the
  only text that make evaluation, the environment or the command line can change is a Go build
  cache location, which AFP-V0-3128 already admits with any value in a target that was never
  evaluated. Every command run, its operands, working directory, redirections, sourced files and
  make goals are literal recipe text, so the evaluation hides nothing the target runs. The hedge
  also covers a literal operand that no edge records, such as a linked path (AFP-V0-9051);
  condition 5 keeps that cover, because the `/*` edge selects the target and its dependents on
  every dirty path, exactly as its `FRONTIER_SITE` claim did, so the selection is unchanged and
  only the witness becomes the file-set read it also has. This narrows AFP-V0-9402's clause that
  existing computed fallbacks remain intact: for a target that meets these five conditions, the
  fallback is replaced by the file-set witness. That change to an owner-accepted clause needs the
  owner's acceptance like every requirement here. When a condition fails the hedge applies as
  before (AFP-V0-3122, AFP-V0-3123). Among the
  forms that fail it: an overridable variable used as a command word (`$(HEAVY_ADMIT)`,
  `$(MAKE)`); an environment or command-line value used as an operand or assignment value of a
  repository script or `go run` program; and any value from a conditional, `override`, `define`,
  a target- or pattern-specific assignment, `include`, `$(shell ...)`, `$(eval ...)` or
  `$(call ...)`, or a recursive definition that refers to an unresolved name, whenever it reaches
  a word other than a `GOCACHE` value.
- **AFP-V0-3601:** **Go toolchain selection assignments.** (proposed 2026-11-11; experimental;
  lane compsite, V1-5179) The AFP-V0-3128 assignment allowlist SHALL also admit these exact
  assignments, as a command prefix, an `env` operand or a standalone assignment: `GOOS` set to
  `linux`, `darwin`, `windows`, `freebsd`, `netbsd` or `openbsd`; `GOARCH` set to `amd64`,
  `arm64`, `386` or `arm`; `CGO_ENABLED=0`; `GOENV=off`; `GOWORK=off`; `GOPROXY=off`. Soundness:
  `GOOS` and `GOARCH` choose only which files of a package the go command compiles, and the Go
  claimant's package units already union every build variant's files and imports (AFP-V0-580),
  so no file such a value makes the go command read lacks an edge. None of the listed systems
  runs its programs through a wrapper inside the Go distribution, as `js` and `wasip1` do.
  `CGO_ENABLED=0` stops cgo files compiling and the C toolchain running. `GOENV=off` stops the go
  command reading the user's `go env` file, `GOWORK=off` stops it reading `go.work`, so only the
  main module's packages match, and `GOPROXY=off` forbids module downloads. None of them names a
  file that a command then reads or runs. Quoting the value changes nothing. Any other value
  keeps `shell:assignment`: empty, a shell expansion, command substitution or arithmetic, a make
  value only the environment supplies, `GOOS=js`, `GOARCH=wasm`, `CGO_ENABLED=1`, or a path or URL
  for `GOENV`, `GOWORK` or `GOPROXY`. `export`, `read` and loop forms keep their own reasons.
- **AFP-V0-3602:** **`node --test` over literal files.** (proposed 2026-11-11; experimental; lane
  compsite, V1-5179) A `node` invocation whose first argument is exactly `--test` and whose every
  later word is a literal relative path, with no glob character, ending in `.js`, `.mjs` or
  `.cjs`, recorded as a repository edge (AFP-V0-9051) and proved by the source to be an existing
  regular file, SHALL NOT be marked `shell:interpreter-inline`. Each of those files SHALL be a
  path edge, as the script operand of `node FILE` is. Soundness: `--test` takes no value, and
  with file operands Node runs exactly those files as tests, the same programs `node FILE` runs.
  Refusal: no file operand (Node then discovers test files), another option before or after the
  files (`--test-reporter` loads a module, `--import` and `--require` preload one), a glob, a
  directory, a missing file, an expansion or an unknown working directory keep
  `shell:interpreter-inline`.

### Proven pull-request base for shell-test and web-flows selection (V1-5211)

Intent (V1-5211, P2): the narrowing shadow already plans a pull request from the tested merge's
proven first parent (AFP-V0-800), but `shell-test-selected` and `web-flows-plan` diffed from the raw
event `base.sha`. Lane ghci3 reproduced the suspected defect on retained run evidence: run
42965249854 attempt 2 (pull request branch `claude/context-path-build`, 2026-11-11) logged
`BASE_SHA` `02c66d0e2` while its checkout tested `Merge 02cf02136 into 993c60eba`; `02c66d0e2` is an
ancestor of `993c60eba`, four commits and two files behind. A stale base only over-selects, so the
fix narrows the range to the change; it repairs no missed coverage.

- **AFP-V0-2830:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5211;
  effective only after the owner's `ci-control-plane` review of the `.github` change) Shell-test
  selection base. GitHub keeps a pull request's `base.sha` from the event that started the run, while
  a re-run tests a merge rebuilt on the moved base: run 42965249854 attempt 2 received `base.sha`
  `02c66d0e2` and tested a merge whose first parent was `993c60eba`, four commits later. On a
  pull request the `shell-test-selected` job (CIN-V0-2320) SHALL plan from the tested merge's first
  parent proven by the event base's `.github/forward-rows/pr-base.sh` (the AFP-V0-800 proof:
  two parents, the second the event head, the event base an ancestor of the first), never from the
  raw event base, and SHALL run every shell-test step when the proof is refused. A merge-queue entry
  keeps `merge-base(HEAD, base_sha)`: its first parent can be an earlier queue entry. Non-goals: the
  stale base only over-selected (a superset of the true range), so this narrows the range to the
  change, not a coverage repair. Failure modes: a refused proof runs every step (latency only).
  Acceptance: `test_AFPV02830_pull_request_plans_from_the_proven_first_parent` and
  `test_AFPV02830_unproven_first_parent_runs_every_step` in
  `.github/shell-tests/trusted_selection_test.py`; hosted run `NOT_OBSERVED`. Rollback returns the
  step to `git merge-base HEAD BASE_SHA`.
- **AFP-V0-2831:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5211;
  effective only after the owner's `ci-control-plane` review of the `.github` change) Web-flows plan
  base. On a pull request the `web-flows-plan` job SHALL diff from the tested merge's first parent
  proven by the event base's `pr-base.sh`, as AFP-V0-2830, and SHALL require the web-flows consumer
  (`required=true`, the planner not run) when the proof is refused. A merge-queue entry keeps its
  `base_sha` and a push its `event.before`. Acceptance: the three run cases and the bindings test of
  `.github/web-flows/plan_base_test.py`; `TestCINV07504WebFlowsConsumerJob` still passes; hosted run
  `NOT_OBSERVED`. Rollback restores the raw event base.

### Guard predicates match only the guard's reads (V1-5364, V1-5365)

Intent (lane guardsel charter, 2026-11-11; V1-5364, V1-5365): `tools/flow-guide-check` declares a
content predicate on its `cmd/`, `internal/` and `tools/` trees (AFP-V0-3300), but the kebab and
upper-snake alternatives of that predicate matched any hyphenated or underscored word, including
`pache-2` of every `SPDX-License-Identifier: Apache-2.0` header: 3069 of the 3309 tracked `.go`
files under `internal/` matched at `b55635262`, so the predicate filtered almost nothing.
Separately, a frontier site reached under such a tree re-selected the guard whatever the dirty
file held: a comment-only edit of `internal/analyzerruby/lexer.go` selected
`go:.../tools/flow-guide-check` through `typescript:internal/appmap/navigation-events.cjs` with a
`PATH_LITERAL_READER` witness. The observer edge (AZU-V0-212, `observersOf`) passes the site's own
files to the reader rule, and the predicate had no endpoint content for a file that is not dirty,
so it selected. Both are precision defects; selection stayed fail-closed. Fail-closed rule for this
section: a tree entry stops selecting the guard only when the guard's outcome provably does not
depend on the file, which means both endpoints are known text and neither matches the reviewed
predicate. Every other case selects as before.

- **AFP-V0-9980:** (experimental; owner-requested V1-5364) The content predicate of
  `tools/flow-guide-check` for `cmd/`, `internal/` and `tools/` in
  `.corvint/test-read-scope-trees.json` SHALL match only the content the guard reads there: a
  call shape `[rR]efuse\w*\s*\(` (the callees `unclassifiedCounts` counts in `--audit`), and each
  refusal code of the guide's recovery table as a literal alternative (the codes `checkGuide`
  looks up with `bytes.Contains` in the `sourceText` concatenation). No alternative may match a
  class of words, such as any hyphenated or underscored word. The guard's other reads below those
  trees, the command-tree snapshots under `internal/capcatalog/trees/` and the retired
  `internal/dogfoodflow/` surface, SHALL be plain subtree entries in
  `.corvint/test-read-scopes.json`, so they select the guard whatever their content (AFP-V0-3300:
  plain overlapping scopes retain selection). A comment-only edit of a licensed file under these
  trees that holds no listed code and no refuse call SHALL NOT select the guard through a tree
  entry. An edit that adds or removes a listed code or a refuse call SHALL still select it.
- **AFP-V0-9981:** (experimental; owner-requested V1-5364) A test of `tools/flow-guide-check`
  SHALL fail, naming the tree and the code, when a code the guide's recovery table maps is not
  matched by one of the guard's declared content predicates, or when a predicate does not match a
  refuse call. A guide edit selects the guard through its plain `docs/LANE-ORCHESTRATION.md`
  entry, so the predicate cannot fall behind the codes the guard can report. The same test SHALL
  fail when a predicate matches a licence header line alone
  (`// SPDX-License-Identifier: Apache-2.0` or `AGPL-3.0-or-later`).
- **AFP-V0-9982:** (experimental; owner-requested V1-5365; amends AFP-V0-3300 for the AZU-V0-212
  observer edge) When `observersOf` passes a frontier site's own file to the reader rule, a reader
  whose bearing read-scope entry for that file is a content-predicate tree SHALL apply the
  predicate to the file's BASE and HEAD bytes, as it does for a dirty path. It reads them on
  demand from the plan's immutable BASE and planned HEAD sources, once per file, and keeps them in
  the per-plan inputs, never in the reusable graph cache. The edge is dropped only when both
  endpoints are readable regular text within `MaxSourceBytes`, valid UTF-8 without NUL, and
  neither matches.
- **AFP-V0-9983:** (experimental; owner-requested V1-5365) Under AFP-V0-9982 the reader SHALL stay
  selected when the site file's content matches the predicate at either endpoint, and when the
  file is missing, unreadable, binary, oversized or outside a sparse checkout at either endpoint,
  or when the plan has no BASE and HEAD sources. Listing-only trees (AFP-V0-3301), plain and
  own-subtree entries, and the site's import, embed and execution edges are unchanged. A dirty
  edit of the site file itself is a dirty path and keeps the AFP-V0-3300 rule.

Known escape classes (V1-5364, V1-5365): (1) the guard gains a read the predicate does not model,
such as a new walk, literal path or code source other than the guide table; AFP-V0-3302 review
covers that, and the AFP-V0-9981 test checks only guide codes and refuse calls. (2) A refuse call
written with a comment between the callee and `(` is not matched. The guard counts it only in
`--audit`, whose counts do not change the test verdict. (3) A guard that executes a file under a
predicate tree is misdeclared, because AFP-V0-3302 admits predicates only for content reads.
AFP-V0-9982 would drop that guard's frontier edge for a non-matching site file; embed and import
edges stay separate and unaffected. A code cannot span two files, because `sourceText` joins
files with a newline and no code holds one. Precision that is not an escape:
`driver:make:Makefile#flow-guide-check` is still selected through the Makefile driver's
`FRONTIER_SITE` on every edit, and that driver frontier is outside this section.

### One partial Go observation per qualified selection (lane perf1115, 2026-11-15; V1-5162)

Intent (lane perf1115 charter, 2026-11-15; V1-5162): the doc-gates `selection-baseline-check`
replay is CPU-bound in per-change planning (`docs/build-log/2026-11-11-selection-baseline-profile.md`),
and one `corvint test --dry-run` of the batch range `16ba0021a..7a0c1e26a` observed the same
464-directory Go tree three times: once for the plan graph and twice through
`affected.BuildPartial`, inside one `gateselect.SelectQualifiedIndexed` call, by the
record-addition admission (AFP-V0-3423) and by the qualifying proof (AFP-V0-9500). Both build the
same Go-only partial graph of the same root; each then derives its own copy through the graph's
copy-on-write `With` methods.

- **AFP-V0-11134:** (experimental under the owner's standing lane auto-accept (2026-10-11);
  V1-5162) Within one repository index of `internal/gateselect`, the record-addition admission
  and the qualifying proof SHALL share one Go-only partial observation of the index's root: the
  first of them to need it builds it with `affected.BuildPartial` and the Go plugin, and the other
  reuses it. Only a successful build is kept. A failed or cancelled build is kept by no one, and
  the next caller builds again under its own context and deadline. A different root, or a
  selection with no index, builds a fresh graph and keeps nothing. The kept graph lives as long as
  the index, so only selections that already read one index of the same root, module and tree
  (AFP-V0-822) share it, never another root, process or the user graph cache (invariant 4). Neither
  caller may mutate the shared graph; each derives its selection inputs through the `With`
  methods, which copy. Every selection, verdict, audit line and exit code SHALL stay as it was
  before. Measured on the batch range with the Makefile and two `.corvint` edits dropped, cold
  graph cache, this host (12 CPUs): `corvint test --dry-run` went from 38.1–42.3 s to
  32.6–33.3 s wall, and from 60.1–65.5 to 49.8–51.2 CPU-s, with byte-identical JSON and stderr.
  Six of the slowest selection-baseline changes replayed with identical results and summed step
  seconds 405.5 to 386.0 (inside run-to-run noise). AFP-V0-9952 amends the last bound for a
  cached local plan only: the shared observation may then come from that plan's own graph.
  Non-goals: a cache of the partial graph itself; a CI time budget. Failure mode:
  a future caller that mutated the shared graph in place would leak one caller's selection inputs
  into the other's, so the graph's `With` methods stay copy-on-write.

### Local plan latency (2026-12-22)

Intent (owner, 2026-12-22): every everyday Corvint command must be fast enough never to slow the
work down. On a Go server of 128 packages with a web application, a cache hit of
`corvint affected --base` spent most of its time observing the Go tree again for the verdict,
after the verified cache had already answered the plan. The requirements below change where and
when work happens, never what is selected.

- **AFP-V0-9951:** (experimental under the owner's standing lane auto-accept (2026-10-11))
  The TypeScript plugin MAY scan the import sites of its owned modules beside each other on at
  most 8 workers. Each scan SHALL depend only on its module's name and body, and the plugin SHALL
  read the scans in module order, so the first refusal, every edge and the result are those of a
  serial scan. Falsifier: a pooled scan that differs from the serial scan of the same module.
- **AFP-V0-9952:** (experimental under the owner's standing lane auto-accept (2026-10-11))
  Amending AFP-V0-9500 and AFP-V0-11134: when a local `corvint affected` or `corvint test` plan
  accepts the verified graph cache, its qualifying proof MAY take the Go observation from that
  plan's own graph instead of reading the Go sources a second time. The derived graph SHALL be
  composed from the golang plugin's admitted result by the same builder as a fresh partial graph,
  with the repository declarations read afresh, and SHALL equal it in canonical body, digest and
  every unit. Another root, a graph without a disk root, a plugin the plan did not observe, or any
  derivation error SHALL fall back to a fresh `affected.BuildPartial`. An uncached plan, the CI
  profile, `tools/gate-affected-select` and every other caller SHALL keep the fresh observation.
  The proof then rests on the cache validity rules (AFP-V0-391) the plan already rests on: it is
  no longer an independent second read of the tree, which only the uncached and CI forms give.
  Failure mode: a stale entry the stamps accept would mislead the proof as well as the plan. A
  proof that reuses a graph built on a cache miss likewise does not see an already dirty file
  edited again after the plan observed it; the next plan does.
  Falsifier: a tree on which the derived and the fresh partial graphs differ. Non-goal: reuse
  across roots or by a frozen selection.
- **AFP-V0-9953:** (experimental under the owner's standing lane auto-accept (2026-10-11))
  `corvint affected` MAY count the runner entries of its selected units beside each other on at
  most 8 workers. Every count SHALL be the one AFP-V0-9451 gives the unit alone, an unreadable
  file included. Falsifier: a count that depends on the number of workers.
- **AFP-V0-9954:** (experimental under the owner's standing lane auto-accept (2026-10-11))
  A disk build MAY observe its language plugins beside each other, at most 4 at a time. Results
  SHALL be admitted in plugin order, the failure reported SHALL be the first in that order however
  late it arrives, and no observation SHALL still run when the build returns, cancelled or not.
  Failure mode: more file bodies are held in memory at once than one plugin after another holds,
  still bounded by the source limits. Falsifier: a graph, digest or error that differs from the
  serial build's, or a data race under `go test -race`.

Measured evidence and its limits are in `docs/build-log/2026-12-22-local-plan-latency.md`.

## Non-goals

V1-4710 does not change hidden Go test discovery, the CI execution universe, FULL fallback,
committed goldens, Core profiles, or digest encodings. It makes no claim about unrelated
repositories without this repository-owned must-run declaration.

The parent contract's non-goals and authority rules apply. AFP-V0-551 does not narrow by suffix
literals, a runtime read trace, or symbol-level reachability inside a hub package (V1-3282,
V1-2744). It does not narrow a test-only edit's unbounded readers (V1-4143). The nested-module
reader path (`nested.go`) honours the marker only since AFP-V0-831. AFP-V0-552 does not add a Python tokenizer to the
adapter. AFP-V0-2200 does not narrow a declared read scope or an unbounded read: the repository's
`go list` guards whose scopes declare `internal/` (`internal/liveverify/provider/interlock`,
`internal/analyzerstructured`, `cmd/corvint-analyzer-rust`, `cmd/corvint-analyzer-shader`) stay
selected on any `internal/` edit by AFP-V0-023, and a header-only scope would be a new owner
declaration. AFP-V0-9600 moved the last three packages' guards to `internal/closureguard` but does not narrow their declared scopes either. AFP-V0-2205 does not sniff extensionless files elsewhere in the tree. AFP-V0-2240
and AFP-V0-2241 port no non-Go reader to the CI selector, and change neither its rules (a), (b)
and (d), the CEM evidence rule, nor declared read scopes (TSP-V0-980). No TypeScript token is narrowed: AFP-V0-2245
is withdrawn, and TypeScript keeps the component-run relation (AFP-V0-072 (3)). AFP-V0-2246 is
withdrawn; shell tokens derived through canonicalization stay selected. AFP-V0-2243 and
AFP-V0-2244 are disabled for 1.0: no temp root is accepted before a list operator, and
`batch-regen.sh` keeps its base callers. Round 9 does not change the planner's V1-1818
short-component rule (`wholeShortEnds`), which the CI selector does not apply. AFP-V0-2247 does not move the web mask out of
`internal/contextindex`, and the symbol rule for a registering `init` (V1-3282) is not changed:
measured, a sound rule would select 147 of 151 units for a contextindex body edit, because
contextindex's own registry lookups reach the registered profile (build-log entries
`2026-11-03-selprec2-ci-selector-parity` and `2026-11-03-selprec2-round3-typescript-anchors`).
AFP-V0-2480 to AFP-V0-2484 add no annotation or
tag inside test source: the declaration is one reviewed file, and a must-run or owner entry names a
test file or directory, so a Go entry selects the whole package that holds it. A pattern that
matches no file is not refused, because an owner may be declared before the files it owns exist.
AFP-V0-2487 does not change what `corvint test` runs or in which order; it orders the plan for a
runner or agent that reads it. It reads no CI history and no remote failure data, learns no
weights, and does not order the e2e-safe `selected` list.
AFP-V0-2400 infers no input from a test's
text; AFP-V0-2401 does not run Python, Node or other non-shell steps beyond the `shell-test` list,
and AFP-V0-2402 does not change the CI deciding selector. AFP-V0-2404 gives `Makefile` no consumer
mapping.
AFP-V0-3010 does not judge whether a reason is true: it checks that one exists and names its
file, as AFP-V0-025 reasons are reviewed statements. AFP-V0-3011 changes neither the declaration
grammar nor the wrapper; it does not narrow the shell scopes of `.corvint/shell-read-scopes.json`.
AFP-V0-3150 adds no entry form naming a build target: a closure is spelled as subtree entries, and
a subtree entry of a closure directory also covers that directory's non-closure subpackages, which
over-selects. It does not model a helper parameter or a variable target, and reports no closure
entry that a target no longer loads, which only over-selects.
AFP-V0-2542 does not narrow an
import-path or climbing pattern, and the nested-module reader path (`nested.go`) keeps rule (d) for
every `/...` token. Its directory-move check reads only the package's own tokens: a helper in
another package that changes the directory, or a directory built by `filepath.Join` or string
concatenation into a command argument other than `Dir`, `-C` or a `cd` word, is not seen.
sniff extensionless files elsewhere in the tree. AFP-V0-2370 does not trace process argument
values through data structures (a gate or pool command a test defines keeps its test by
`STARTS_PROCESS`), does not model files shared through paths computed at run time (other than from a package
variable), child processes left running, or function and interface values one test stores in
shared state for another to call outside a package variable the second reads; the
`companionrelease` fixture applies the repository's ignore rules, which equals `HEAD`'s tracked set
only while no tracked file matches an ignore rule (none does on 2026-11-03), and does not narrow `cmd/corvint` or `internal/tasks/cli`, which stay unbounded
readers (AFP-V0-025) and keep their whole selection with that refusal named.
AFP-V0-2743 to AFP-V0-2745 do not narrow the unbounded readers a build-log entry selects:
`internal/doccorpus/selfcorpus` inventories the checkout's documentation, so `docs/build-log/` gets
no AFP-V0-772 exclusion. They do not narrow the CI selector's own rule (d) closure, which every
change selects (V1-2162), nor the declared `internal/` read scopes a `_test.go` edit selects. The
baseline record lists the current literal readers; giving them declared read scopes is follow-up
work. AFP-V0-2742 does not run a nested module on the `ci` profile.
AFP-V0-3143 does not add a command's test-only runners to the CI selector's rules (a) and (b): the
planner selects them one edge past a rebuilt command (`execUsersOf`, AFP-V0-037), and CI unions the
plan's packages. AFP-V0-3140 to AFP-V0-3143 do not narrow a code-run edge itself: a record prunes
import edges only, so a narrowed package's code runners are always followed.
AFP-V0-2990 to AFP-V0-2995 do not narrow AFP-V0-402's rule for which literal positions reach a
process, and they keep the language manifests' directory literals as code runs. They do not make a
path-literal, glob, declared-scope, existence or import-graph reader that has its own tests select
its runners, just as AFP-V0-021 does not select such a reader's importers. The runners of a command
that only an enclosed path reaches stay one edge past it (AFP-V0-037), as its importers stay
unwalked.
AFP-V0-3144 does not link a computed target whose file name is a glob (`"$dir"/chec?`): as under
TSP-V0-960, such a value is neither an edge nor a constructed name. AFP-V0-3146 and AFP-V0-3147 do
not model an environment input: a value whose unknown part is a name the file never sets
(`"$TOOLS/check"`) stays outside the model as TSP-V0-960 and failure mode (12) there state, because no
bound dropped a value the file gives. AFP-V0-3145 does not recognise `[[` after `time -p` or
`coproc`; the lexer splits such an expression at its operators and scans the pieces as commands. No
repository script uses either form.

AFP-V0-3600 to AFP-V0-3602 do not propagate shell values, change a target that was never
evaluated, take a `?=` default or other make value as known, or change any base rule that already
leaves a site uncomputed; the base gaps the lane observed are listed in
`docs/build-log/2026-11-11-compsite.md`. AFP-V0-3600 does not model what a repository script or Go
program does with an operand, so an environment value in an operand keeps the hedge.

## Failure modes

For AFP-V0-10329, treating a fixture spec as an exercising test would select units no runner here
runs on every change under a fixture tree; the fixture-segment convention leaves those units to the
plugins' own reach, and a fixture tree matched otherwise only over-selects. A test file the
convention misclassifies as fixture data is not added to its row's owner units, which leaves that
row as it was before the rule: never fewer selections than before. The rule refuses nothing, so a
historical declaration plans; the repository check alone refuses an audit-only row here.

For V1-4941, treating every hosted source as data could hide an omitted compiled dependency.
Only the Swift package manifest gains the metadata exception; ordinary source omissions and
unobserved directories keep uncertainty. Treating a manifest as irrelevant could omit its Swift
suite: claimant/frontier participation is preserved and the consumer regression requires that
suite. Rollback removes the manifest exception and the read-data classification guard together
with their new witnesses; this restores the prior FULL fallback and its documented confinement
soundness limitation, without changing any protocol or execution-universe rule.


The parent contract's failure codes apply. A fixture marker on a literal the test really reads is
an author error. It narrows that read the same way ASD-V0-895 does for `test-read-scopes-check`, so
the marker is reviewable in the diff. A `whole_packages` entry the parser cannot compute keeps the
unit whole. A missing `python3` skips AFP-V0-552 rather than passing it. A `go list` reader whose call
the AFP-V0-2200 grammar does not recognise (arguments passed through a helper, a slice built in
another function) keeps whatever edges it had before and, if a `"list"` literal sits in the
calling function, reads the whole module; one with no recognisable call at all is not an
import-graph reader, as before. A test that sets `cmd.Dir` to another directory lists that
directory's packages while its targets are resolved against its module, as AFP-V0-402 resolves
command literals. A shell test that reads a repository file through a temp-root path it did not
create (a variable the AFP-V0-2204 rule accepts but a later redirection rebinds) is an author
error the confined CI shard surfaces. Since round 8 no Go reader is narrowed by placement, so a
reader whose root is supplied at run time stays selected in the planner, the CI selector and the
`-bounds` attribution of `tools/gate-ledger` (GL-V0-009) alike. Two placement rules remain and
are suspected gaps of the same class, recorded for their own tickets: the V1-0230 and AFP-V0-931
narrowing of CEM paths, and the V1-0290 file-name prefilter for a non-Go unit whose plugin does
not certify its roots. Since round 9 a literal that spells `..\x` keeps its bare `..`, so a test
package deep enough that `..` climbs to the repository root is an unbounded reader in the planner
and unresolved in the CI selector (fail closed); measured on this repository's lane tree, the CI
selector's unresolved packages are the same 39 as round 8's, each already unresolved by another
literal or a root-locating call. The
withdrawn AFP-V0-2245 dropped these TypeScript tests for `app/x/repo/lib.js`, each of which joins
an anchored `"/repo"` (or a glob) to a directory taken from data, the filesystem or a launcher its
literals do not spell, so it can read that path (cases 2, 6 and 12 show the shape; their fixtures
resolve the directory elsewhere), and each of which the component-run relation selects (the
re-review's list has no case 10): (1) `globSync('**/repo/*')`; (2)
`readdirSync(process.cwd())[0] + '/repo/lib.js'`; (3) an environment variable other than `PWD`,
`OLDPWD` and `INIT_CWD` (`FIXTURES=app/x node --test`); (4) a directory parsed from JSON
(`JSON.parse(readFileSync(...dirs.json)).app`); (5) a launcher outside the manifest's script text
(a shell script, a Makefile, a CI `working-directory`, an nx target's `cwd`); (6) a
`.mocharc.yml` whose `spec` climbs out of its directory (YAML, which the config check lexed as
script); (7) a Vitest `setupFiles` or `globalSetup` module or a Mocha `--require` module that
calls `process.chdir`; (8) a dynamic `import()` of a template literal, or a package `"imports"`
alias (`#dirs`), which the import closure did not follow; (9) identifiers turned into components
(`Object.keys({ app: 1, x: 2 }).join('/')`); (11) a case transform (`'APP/X'.toLowerCase()`); and
(12) a directory taken from `module.parent.filename` or an `Error().stack`. The withdrawn
AFP-V0-2246 allowlist missed (1) `if`, `!`, `while`, `for` and `time` prefixes before `eval`,
source, `enable`, `set -T`, DEBUG traps or dash aliases; (2) backticks and nested parameter
expansions whose slash vanishes; (3) an INT trap fired by `kill -INT $$`; (4) function names or
the `function` keyword split by a backslash-newline; and (5) a missing standalone `set -T`
regression. All these cases, and plain canonicalization without any override, MUST keep the
`internal/x/y.json` token. The CI PR
and merge-queue selector runs the pinned `CORVINT_PR_TOOL_SOURCE` build, so AFP-V0-2240 and
AFP-V0-2241, including round 8's removal of their placement filter, reach CI only with the next
re-pin; until then a pin from rounds 1 to 7 can drop a runtime-rooted reader.
An owner mapping that names the wrong tests for a path it
owns is an author error: the path's real readers are still selected by the reader rules, and only
the unowned-path unknown is lifted, as for a documentation declaration (AFP-V0-160). A mapping
whose tests no longer exist refuses the build (AFP-V0-2483). A must-run entry makes every plan
larger; it never makes one smaller. An unreadable `corvint test` receipt leaves the order with
that receipt `UNREADABLE` and contributes no failure; it never fails the plan. A test file
whose header cannot be parsed on either side changes its directory, as any unparsable file
does (AFP-V0-9010). A base that `SelectAt` cannot resolve or read never narrows a plan: it
falls back to the unknown comparison (AFP-V0-9011).
A stale AFP-V0-2400 declaration misses an input the
test later reads, as before the declaration; it can never narrow. An AFP-V0-2402 run set misses a
package only where the plan's reviewed rules exclude a real reader, which AFP-V0-2403 measures on
the failed-CI corpus; CI's decider still runs the attribution. A wrong AFP-V0-2404 reason is a
project authority error; the reader rules still select every literal, scoped and unbounded
reader.
A package added
below a leaf package makes the leaf's pattern an unbounded read again, so `unbounded-readers-check`
fails on the unrecorded unit until the record or the test changes (AFP-V0-2542). A package whose
tests set `Dir` for an unrelated command loses the exemption for its leaf patterns too; that is
conservative, and the read is recorded or the pattern rewritten as `"."`.
A literal that names a command directory but is only data, such as a language manifest, still
makes its holder a code runner whose importers rule (d) and the dependency traversal walk
(AFP-V0-2991, AFP-V0-2993). That over-selection is measured, not removed. A runner whose declared
read scope omits a read is an author error that the confined CI shard surfaces. On an unusable
binary-execs declaration the CI selector's rule (d) widens to every package, and the planner's
module-level `go:test-binary-execs-invalid` frontier sends the CI tier to its full run.
A live-tier test that regresses passes every PR shard and fails in any run without
`CORVINT_SKIP_LIVE_TIER=1`: the local selected run, batch-precheck's `make live-test`, the merge
queue, the nightly gates or a local `make gate`. A test that calls `RequireLiveTier` through a local
helper, or not in its own body, is not discovered by `make live-test`, but still runs in every
untagged run without the variable; AFP-V0-2701 reads only the test's own body. A CI step other than
the shard Go test step that copied the variable would silently skip the tier; AFP-V0-2702's
single-occurrence check refuses that.
A change to a trusted narrowing input that the guard admits by mistake would narrow a pull
request against its own machinery; the list is a reviewed file of the trusted checkout, the
AFP-V0-2722 fault injections hold it to the three inputs the charter named, and the merge queue,
which runs `mq-narrow.sh` from main, retests the merged tree. A pull request whose shard-plan
narrowed but whose shards record FULL (an input that differed between the two runs) runs the whole
suite over the sized matrix: slower, never smaller. A sized run leaves fewer `ci-outcomes-*`
artifacts than `ci-shard-cost-drift` expects, so that advisory report abstains, as it does for
every selected run; `ci-tested-tree-record` runs only when all sixteen `full<index>` outputs say
FULL, so a sized run never records a full tree. A selection run of another count that did not
narrow leaves its queue row INCOMPLETE, as before AFP-V0-2725. A pull request with narrowing on and
a MET verdict whose docs-plan decides DOCS or REUSE still runs the plan job (about 80 runner
seconds), because the job cannot read docs-plan's mode without waiting for it; nothing reads its
count. A file that an isolated helper build needs but does not copy fails that workflow's helper
build; AFP-V0-2726 catches it before merge, on the pull request that adds the file or the
dependency.
Had AFP-V0-3144's shortcut been kept for every literal non-shell file name, an edit of an
extensionless script that a caller runs through a computed directory would miss the caller's tests;
had AFP-V0-3145's `[[` been taken as a test anywhere in a command, an argument `[[` would hide the
next command, and an environment-named source there would lose its `shell:dynamic-source`. Each
has a fault-injection test. AFP-V0-3144 scans the shell units' paths once for each target it would
skip, which is linear in the shell file count and bounded by the targets a file holds.
Had AFP-V0-3146 and AFP-V0-3147 left a per-name or depth bound silent, its unknown part would read as
an environment input: a value naming an owned extensionless script would be dropped with no edge and
no `shell:dynamic-source`, and an edit of that script, or of anything a dynamic source it holds may
read, would miss the caller's tests. A file that legitimately gives a name more than 16 values now
selects its tests on every change; its precision cost is visible as an `UNBOUNDED_READER` witness
and in `.corvint/unbounded-readers.json`, never as a missed test.

An AFP-V0-3010 reason that names the wrong read keeps a tree that could be narrower; selection
only over-selects. A narrowed AFP-V0-3011 entry that drops a real read fails twice: the check
names a test-file literal or a modelled closure directory outside the entries, and the confined
shard fails the package's tests with `permission denied` for any other read, such as a literal in
non-test code. A data-driven existence check or a darwin-only read is invisible to both and to the
trace, so it keeps its tree (AFP-V0-3011 (2)).
An AFP-V0-3150 closure declaration that loses a directory, through a dropped entry or a new import
of a modelled target, fails `make test-read-scopes-check` on that change; a test that builds the
same closure fails under the confined shard with `permission denied` as well. A build through a
helper or a variable target is not modelled, so its package keeps the tree rather than an unchecked
closure (AFP-V0-3151, `cmd/corvint-test`).

Guard predicate failure modes (AFP-V0-9980 to AFP-V0-9983): a guide code missing from the
predicate fails the AFP-V0-9981 test on the guide edit that adds it; an unreadable or oversized
site file keeps the reader selected; a misdeclared predicate on a guard that executes its tree is
escape class (3) of that section.

Predicate failure modes (AFP-V0-3300 to AFP-V0-3303): an uncovered guard branch can hide a
verdict-changing edit even when examples pass; source review is mandatory before conversion.
Syntax-valid content filters cannot stand in for guards which independently reject parse errors,
read arbitrary literals, or follow computed build/import closures. Such entries stay broad unless
those reads have separately declared plain bounds. Missing endpoint/listing observations never
prove non-impact. Rollback replaces tree metadata objects with their reason strings; the main
read-scope declaration remains string-only throughout.

Shell walker fail-closed gaps (AFP-V0-9970 to AFP-V0-9977): a file written with CRLF line
endings now carries a carriage return in its last word of each line, which a shell also keeps, so
a path token may include it and a resolver may fail to resolve the word; both only keep a wider
relation. A quoted empty here-document delimiter whose body never reaches an empty line keeps the
rest of the file as data, as the shell does. The option grammars of AFP-V0-9972 list only options
known to take no value; an option missing from a list is read as taking one, which can only add a
walk. The git rule (AFP-V0-9973) cannot see a `cd` inside a function body, a subshell other than
the git command's own list or a `cd` guarded by anything but `|| exit`, so a test that builds its
fixture repository that way is held as a walker; it reads no `git rev-parse`, `rev-list`,
`for-each-ref`, `cat-file` or `merge-base` output, whose history identity a committed range also
changes, and no `add`, `commit` or `stash` effect, which a later path-output command shows. The
wrapper list (AFP-V0-9975) is closed: a wrapper outside it still hides the command it runs, as on
the base. The startup-name list (AFP-V0-9976) is closed and does not include `PATH`: a `PATH`
assignment that makes a repository program run under a bare name stays unmodelled, as on the
base. AFP-V0-9977 does not model a utility's dependence on its written operand's prior existence
(`mkdir` of an existing path fails), as NSA-V0-016 does not.
AFP-V0-780 relates names within one file. It does not see a script that another file runs, one
that a command writes from its operands (`printf ... >run.sh`), one that a written stub
on `PATH` reaches through another program, a body that `eval`, a `trap`, `ssh` or a container
runs, or a body that is no shell script. Nor does it see a script written by `echo` or `printf`,
one that `run-parts`, `parallel bash :::`, `setarch x86_64 bash` or `env -S 'bash -eu'` runs, or
what `x.sh` uses when `cp script/x.sh y.sh` comes before `bash y.sh`.
A script that a file names but whose run is not linked still selects the file, and what that script
uses does not. No run is linked for a script passed to a command string as an operand
(`bash -c 'bash "$@"' _ script/x.sh`, `bash -c '"$0"' ./script/x.sh`,
`bash -c 'exec "$1"' _ script/x.sh`), for the command strings of `su -c`, `script -c` and
`flock l -c`, or for `coproc bash x.sh`. Nor is one linked below a root or directory given by
`$(git rev-parse --show-toplevel || pwd)`, `$(git -C "$(dirname "$0")" rev-parse --show-toplevel)`,
`ROOT=${HERE%/*}`, `S=$0; $(dirname "$S")` or `S=$(readlink -f "$0")`, or, where `script/` is not
the directory of the file itself, by `(cd script && ./a.sh)`.
AFP-V0-783 and AFP-V0-784 do not see the value a command prints other than `echo`, `printf`,
`realpath` and `readlink` (`$(sed ... <<<"$F")`, `$(basename ...)`, `$(... | tr ...)`), nor a name
in a variable the file never sets, which includes `$1` and `${1%.txt}`. A file name that only
several texts together spell is no path token: `data/$F.json`, `data/${!F}.json`, a brace list
(`data/{a,b}.json`), and a part given by `declare -n`, `printf -v`, `mapfile`, `set --` or
`while read ... <<EOF`. The key of an array member is read as a name only where the file expands
the keys (`${!A[@]}`). The relation covers the whole file, so an unrelated here-document of a file
that runs any script it writes is scanned too, which only adds. An argument of a message function
that a captured function calls counts as opened under AFP-V0-783, which only adds too. A file with
commands outside its functions that only a program of another language, a make recipe or a workflow
sources is not seen as sourced, so a message its functions print there opens no file.
No path token names a file whose last component starts with `{`, `%` or a letter outside ASCII
(`{id}.tsx`, `%5Bid%5D.tsx`), or, in a shell file, with `[`, `(` or `$`. Nor does one name a file
without a directory whose name holds one of `, = # ! ' & : ;`.
The command-running list (AFP-V0-9710) is closed: a program that runs a command from another
environment name, or from a configuration file such as `GIT_CONFIG_GLOBAL` (left out because the
repository's tests point it at temporary roots), stays unmodelled, as on the base. A bare command
word is assumed to resolve on `PATH`; a `PATH` holding `.` would run a repository file of that name.
For AFP-V0-9712, a confined package whose entries an edit leaves byte-identical is not selected,
so a test whose verdict depends on another package's scope (none is known) would be missed; the
declaration's own rule (c) readers stay selected. For AFP-V0-9713, a test whose verdict depends on
a literal exemption without naming the file is not selected; the declaration tools that read it
are.

For AFP-V0-9987 to AFP-V0-9989 (lane affux): a consumer that reads `selectedFlat` or
`summary.unresolvedPackages` as a selection decision would still see exactly `plan.selected`; the
members are derived after selection, so a defect in them misreports and never narrows.
`selectedFlat[].test` names one runnable handle per unit, not every test: a reader that needs the
test files still reads `--full`. `--head` fails closed: an option that needs a file or the
worktree is refused before any clone, a gitlink or a failed clone or checkout refuses with
`unsupported-affected-head`, and a cancelled run removes its scratch through the same cleanup (a
killed process can leave one `corvint-affected-head-*` directory in the temporary directory, which
nothing reads again); a host without space for one copy of the objects and one checkout of HEAD
refuses rather than reading the root's checkout. The checkout applies the tree's own
`.gitattributes` like any checkout, and no filter driver is configured, so a filter passes blobs
through. A
historical HEAD planned by a binary built at another commit is refused as `self-binary-stale`
unless accepted, and an accepted plan is marked degraded. `--json` is an alias, so it cannot
change bytes; combined with `--format text` it refuses instead of guessing.

AFP-V0-3600 to AFP-V0-3602 failure modes: a defect in the second expansion that resolves a
variable instead of leaving it unknown would admit an overridden command or operand, which the
fail-closed table of `TestDriverEvaluatedCacheOnlyFailClosed_AFP_V0_3600` guards per form; a build
cache that serves a stale or foreign build stays outside the model, as under AFP-V0-3128; a future
`GOOS` port with an execution wrapper is not admitted because the list is closed; a Node release
that reads `--test` operands as globs matches a literal operand without glob characters only to
itself, and a directory is refused by the regular-file proof.

## Acceptance evidence and traceability

V1-4321: `TestAffectedHeadlineIsBounded_AFPV03642` pins the headline's text shape and its
ten-line, 200-byte-per-line bound; `TestAffectedHeadlineOnSeparateStderr_AFPV03642` pins that
stdout is unchanged byte for byte, that a separate stderr file carries the headline, and that a
merged stream and an in-process writer carry none; `TestAffectedHeadlineClosedStderrPipe_AFPV03642`
pins that an stderr pipe whose reader has closed leaves the plan on stdout with exit 0 (it died of
SIGPIPE before batch 1111g). `../build-log/2026-11-11-affread.md` records the
design choice and the live output.

AFP-V0-3600 to AFP-V0-3602 (V1-5179): `evaluatedCacheOnly`, `strictWords` and `leak` in
`internal/liveverify/affected/driver_cacheonly.go`, the opaque expander mode in `driver_make.go`,
its call in `makeUnits` (`driver.go`), and the assignment and `node --test` allowlists in
`driver_shell.go` are covered by
`TestDriverEvaluatedWholeTreeReader_AFP_V0_3600`, `TestDriverEvaluatedCacheOnlyFailClosed_AFP_V0_3600`,
the AFP-V0-3600 cases of `TestDriverEnumerationKeepsComputedFallback_AFPV09402` and
`TestDriverFrontierSiteWitnessNamesEdgeOrReason_AFPV09402` (`driver_frontier_witness_test.go`),
`TestDriverGoSelectionAssignments_AFP_V0_3601`, `TestDriverGoSelectionAssignmentsFailClosed_AFP_V0_3601`,
`TestDriverNodeTestFiles_AFP_V0_3602` and `TestDriverNodeTestFilesFailClosed_AFP_V0_3602` in
`internal/liveverify/affected/driver_compsite_test.go`; the mutation results, the histogram and
probe before and after, and the V1-5159 replay are in `../build-log/2026-11-11-compsite.md`.

AFP-V0-3350 to AFP-V0-3352 are covered by `TestTestOnlyEmbedSelectsNonImportedSource_AFPV03350`,
`TestTestOnlyEmbedMalformedFailsClosed_AFPV03350`, `TestTestEmbedReadersStayTestScoped_AFPV03350`,
`TestCommentOnlyTestEmbedIndex_AFPV03351`, `TestTestEmbedFactsAreDigestedValidatedAndCached_AFPV03352`
and `TestTestEmbedGraphCacheRejectsOldProfile_AFPV03352`. The before/after regression and
V1-5176 integration evidence are retained in `../build-log/2026-11-08-test-only-embeds.md`.

V1-5180: `TestBoundedDirectoryOpen_AFPV03360` and
`TestBoundedDirectoryOpenRejectsReplacement_AFPV03360` in `internal/dashboard/repository`
cover AFP-V0-3360; `TestUnboundedDashboardScopes_AFPV03360` and
`TestRepositoryBuiltReaderDeclarations_AFPV0873` in `internal/liveverify/affected` cover
AFP-V0-3361 and AFP-V0-3362. The existing `tools/unbounded-readers` negative controls
`TestAFPV0025RatchetFailsOffTheRecordedSet` and `TestInvalidShellReadScopeEntryRefused_TSP_V0_831`
retain the refusal boundary. `../build-log/2026-11-08-unbounded.md` records AFP-V0-3363's
per-unit audit, measurements and qualification limits.
`TestUnboundedLedgerMention_AFPV03364` in `internal/liveverify/affected` checks AFP-V0-3364
against the real graph and the unchanged caller/mention completeness gate.

AFP-V0-3330/3331: `TestShellDataReaders_AFPV03330`,
`TestRepositoryShellDataReaders_AFPV03330` and
`TestShellLocalReadScopeValidation_AFPV03330` cover explicit/empty/omitted/invalid
local declarations, actual audited source paths, and fail-closed enumeration.
AFP-V0-3332: `TestShellCopyDestinationReaders_AFPV03332` retains real copy inputs;
`TestShellQualifiedUtilityReaders_AFPV03332` retains computed/project wrapper inputs.
AFP-V0-3333: `TestShellGlobDataReaders_AFPV03333` retains matching files and
unsupported patterns; `TestShellDerivedGlobReaders_AFPV03333` retains data reads
derived from wildcard matches. AFP-V0-3334: `TestTestMetadataReaders_AFPV03334` retains
name-derived reads, escaped handles, shadowed receivers and nested reads.
The per-unit diagnosis, source audit and measured plans are recorded in
`docs/build-log/2026-11-08-tsv-readers.md`.
AFP-V0-9129: the `literal_root` case of `TestShellDerivedGlobReaders_AFPV03333` selects the
reader for a sibling `.tsv` and keeps the fragment off a helper. AFP-V0-9133:
`TestShellListingDirectoryOperand_AFPV09133` selects `ls`, `find` and recursive `grep` listers
for a file added to or deleted from the listed directory and not for one elsewhere.
AFP-V0-9134: `TestShellTreeWalkerUnbounded_AFPV09134` makes each `.`-rooted walker an
unbounded reader selected for an added, edited or deleted file anywhere, and keeps
directory-rooted, file-rooted, temp-rooted and helper walkers bounded. The lane entry is
`docs/build-log/2026-11-09-affshell.md`.
AFP-V0-9960: `TestClassifyChange_AFPV09960` and `TestChangeStatuses_AFPV09960` (added, deleted,
renamed, file to directory, changed symlink, modified, untracked, no base, unreadable base);
`TestAffectedChangeStatusCLI_AFPV09960` runs `corvint affected` with and without `--base`.
AFP-V0-9961: `TestNameListingForms_AFPV09961` (one row per admitted and refused form, the
pipeline and unit-gate refusals included, one `grammar_` row per construct outside the closed
grammar and one `r2_` row per round-2 review path), `TestNameListingGrammarPositions_AFPV09961`
(each refused construct before and after a listing, bare and inside `if`, a subshell, a brace
group and a command substitution) and `TestNameListingContentDecides_AFPV09961`.
AFP-V0-9962: `TestNameListingSelection_AFPV09962`. AFP-V0-9963:
`TestNameOnlyTreeWalker_AFPV09963`. AFP-V0-9964: `TestGraphCacheNameListings_AFPV09964`. The
mutation evidence and measurements are in `docs/build-log/2026-11-11-affstatus.md`.
AFP-V0-11054: `TestChangeStatusNarrowedRecord_AFPV011054` in `internal/liveverify/affected`
(an edit below a listed directory records the lister under AFP-V0-9962 and the name-only walker
under AFP-V0-9963 and selects neither; an addition, an unknown status and a content read record
nothing) and `TestAffectedChangeStatusCLI_AFPV09960`, which reads the record from the compact
JSON and the text form. The entry is `docs/build-log/2026-11-15-sel1115.md`.
AFP-V0-9990: `TestShellWalkFacts_AFPV09990` (one row per walker, opacity reason and control)
and `TestShellWalkFactsTempRoot_AFPV09990`. AFP-V0-9991: `TestShellWalkOperandFragments_AFPV09991`
and `TestBareOperandListerAcceptance_V15193`. AFP-V0-9992: `TestShellDeletionRequiresStatus`
(added, modified and type-changed paths refused; deleted, unknown and no-base ones admitted),
`TestDeletedShellScriptAdmission_AFPV09992`
(the admitted deletion and the on-disk, extensionless, sparse, unobserved and second-claimant
controls) and `TestSeamWidensRatherThanNarrowingOnUnknownInput`, whose shell case now writes the
new file to disk. AFP-V0-9993: `TestDeletedScriptRelationHelpers_AFPV09993`. AFP-V0-9994:
`TestDeletedScriptObservers_AFPV09994` (one unit per relation branch and control, the read-scope
exclusion, the carried helper and its bearing frontier, `Readers`) and
`TestDeletedScriptObserversEndToEnd_AFPV09994`. AFP-V0-9995: `TestGraphCacheWalkFacts_AFPV09995`
and `TestGraphDigestWalkFacts_AFPV09995`. `TestUnboundedWalkerAcceptance_V15194` runs the V1-5194
inputs under AFP-V0-9134 and AFP-V0-9963. The mutation evidence and the pr-39 and selection-baseline
measurements are in `docs/build-log/2026-11-11-walk-selection.md`.
AFP-V0-9970 and AFP-V0-9971 (V1-5382): `TestCarriageReturnIsWordText_AFPV09970` (the
`echo a\r#;cat` read keeps its token; `EOF\r` does not end an `EOF` body; `exit\r` is no INT exit
handler; each failed on the base), `TestEmptyHereDocumentDelimiter_AFPV09971` (`<<''`, `<<""`
and `<<-''` bodies are data and the command after the empty line is lexed),
`TestCarriageReturnAndEmptyDelimiterAgreeWithShells_AFPV09970` (runs each fixture under bash and
dash when present and checks the shells read the file the plugin names),
`TestIncompleteHereDocumentsHold_AFPV09971` (`echo $(cat <<''\n)\n. "$X"`,
`x=$(cat <<''\nbody\n)\n. "$X"`, `EOF)`, end of file without the delimiter, an operator on the
last line or on its substitution's closing line, an escaped ANSI-C delimiter and a command string
each hold; closed bodies, including one with a `)` in a body line, do not),
`TestAnsiCQuotedDelimiterWidens_AFPV09971` (dollar-quoted delimiters keep the hold),
`TestQuotedDollarDelimiter_AFPV09971` (`<<'$''EOF'`, `<<"$"'EOF'` and
`<<\$'EOF'` end at the `$EOF` line and the source after it holds; each failed with the round-1
decode) and `TestHereDocumentFixturesAgreeWithBash_AFPV09971` (bash runs the source after each
fixture), and `TestShiftAndDelimiterCollision` (later delimiter lookalikes and arithmetic
shifts preserve the source command). `TestSourceBashRunsHolds_AFPV09971` holds one row per
script found by a differential run against bash 5.3.9, `TestSourcedByBashAgreesWithBash_AFPV09971`
runs each row under bash, `TestBracketOutsideAssignmentResolves_AFPV09971` and
`TestOrdinaryExpansionsDoNotHold_AFPV09971` keep plain brackets and operands from holding,
`TestReadingCostIsBounded_AFPV09971` counts the work of deeply nested and unclosed text,
`TestAnsiCommandStringLinks_AFPV09971` checks the scripts a decoded
command string names, and `TestArithmeticShiftDoesNotHold_AFPV09971` keeps plain arithmetic
expansions narrow. AFP-V0-9972 to
AFP-V0-9974 (V1-5217): `TestWalkerOptionValues_AFPV09972`, `TestGitPathOutputWalks_AFPV09973`
and `TestAwkProgramFiles_AFPV09974`. AFP-V0-780 to AFP-V0-782 (V1-5013):
`TestWrittenScriptSelectsItsJob_AFPV0780`, `TestWrittenScriptForms_AFPV0780`,
`TestUnrunHereDocumentStaysData_AFPV0780`, `TestWrittenScriptHasItsOwnDirectory_AFPV0781` and
`TestWrittenScriptBoundsHold_AFPV0782`. AFP-V0-786 and AFP-V0-787 (V1-5013):
`TestShellOptionsKeepTheScript_AFPV0786`, `TestComputedShellOptions_AFPV0786`,
`TestShellOptionArgumentIsNoScript_AFPV0786`, `TestWrittenScriptKeepsItsWritersRoot_AFPV0787`,
`TestDirectoryFormInsideAValue_AFPV0787` and `TestWrittenScriptRunsBesideItself_AFPV0787`.
AFP-V0-788 (V1-5013): `TestAFPV0788ShellEdgeProvesNoCoverage` in
`internal/liveverify/affected/languages` (a shell, a TypeScript and a Go reader, each with seven
forms of run and source).
AFP-V0-785 (V1-5013): `TestProgramVariablesInOnePass_AFPV0785`,
`TestProgramVariableStaysData_AFPV0785`, `TestHeavyShEditKeepsShellReaders_V14170` and
`TestRepositoryScriptsAreBoundedSources_V14283`. AFP-V0-783 and AFP-V0-784 (V1-5655):
`TestEveryDefaultIsAToken_AFPV0783`, `TestEveryDefaultSelectsItsReader_AFPV0783`,
`TestUnfixedParameterDefaultIsARunTarget_AFPV0784`,
`TestSourcedParameterDefaultStaysDynamic_AFPV0784` and
`TestUnfixedParameterDefaultKeepsTheCommandComputed_AFPV0784`,
`TestEveryExpansionFormIsReadOrHeld_AFPV0784` (every form, quoted and unquoted, as a program and
as a file), `TestExpansionFormsHoldNoMore_AFPV0784`, `TestSplitValuesLinkTheirScript_AFPV0784`,
`TestAssignmentAfterReservedWord_AFPV0784`, `TestArrayCommandReadsItsFunction_AFPV0784`,
`TestChangedPathIsHeldWhereItIsOpened_AFPV0783`, `TestCutValuesHoldTheirChangedPaths_AFPV0783`,
`TestCutValueNamesItsFile_AFPV0783`, `TestLongChainOfChangesIsHeld_AFPV0783`,
`TestCopyCycles_AFPV0784`, `TestManyValuesHideNoChangedPath_AFPV0783`,
`TestPointersAndKeys_AFPV0783`, `TestLocalNamesAreTheirFunctions_AFPV0783`,
`TestMessageIsHeldByItsFunction_AFPV0783`, `TestCapturedOutputNamesItsFile_AFPV0783` and
`TestSpelledCommandsKeepMessages_AFPV0783`. AFP-V0-9975 to
AFP-V0-9977 (V1-5226): `TestWrappedCommands_AFPV09975`, `TestInterpreterStartupNames_AFPV09976`,
`TestWrappedStartupAssignments_AFPV09976` (a startup assignment after `timeout`, `nice`, `nohup`,
`time`, `exec` or `command`, directly or through `env`), `TestMoreInterpreterStartupNames_AFPV09976`
and `TestRedefinedUtilitiesKeepOperands_AFPV09977`, each in `internal/liveverify/affected/shell`
with bounded controls. AFP-V0-9710 and AFP-V0-9711 (V1-5217, lane selwalk1113):
`TestCommandRunningNamesBehindWrappers_AFPV09710` (pager, ssh, editor, askpass and external diff
commands behind `command env`, `nohup env`, `timeout 5 env` and `sudo -E`, exported and
default-assigned, held; `GIT_EDITOR=true`, `PAGER=cat`, empty and absolute values not),
`TestAbsoluteCommandValueWithArgumentsHolds_AFPV09710` (an absolute value with an argument, an
escaped blank, a `;` or quotes held, and the helper's data file selects the caller) and
`TestInterpreterPreloadOptions_AFPV09711` (node `--import`, `-r`, `--require`, `--loader` and bun
`--preload`, joined and separate). Fault injection: with the AFP-V0-9710 code reverted every held
row of the first test failed; with the option check of `programOperand` removed, the joined bun
row failed; with `node` removed from `Toolchains`, every test row of the second failed. AFP-V0-9712 and
AFP-V0-9713 (V1-5465): `TestReadScopeDeclarationNarrowingFaults_AFPV09712` (ten edit shapes, each
selecting every package whose entries changed and no other; an invalid declaration and a second
configuration path still run everything), `TestSelectPackagesNarrowsDeclarationEditsAgainstTheBase_AFPV0050`
(a known base narrows, an unknown base runs everything) and
`TestReadScopeLiteralsNarrowToReaders_AFPV09713` (`internal/gateselect`);
`TestNCMV1006ReadScopeDeclarationNarrowsWhenAttributable_V15465` (`internal/noncodemap`);
`TestSelectorNarrowsDeclarationEditAgainstThePlanBase_AFPV0050` (`tools/gate-affected-select`).
Fault injection: without the entry comparison of `declaredBears` five edit shapes missed their
package; with the literal validation skipped every invalid literal case narrowed; with the base
check dropped every unknown-base case narrowed. `TestHeavyShEditKeepsShellReaders_V14170` now admits a docs edit selecting
`script/analyzer-schema_test.sh` only by its own `shell:tree-walk` read and checks its and
`script/codex-review_test.sh`'s import chains to `script/heavy.sh` directly. `TestShellUnitDifferential_AFPV09970` is the reproducible base-versus-head check over every
repository shell file (procedure in its doc comment, output in the lane's build-log entry). The
census of repository tests the git rule holds is
`make unbounded-readers-check` against `.corvint/unbounded-readers.json`; the lane entry is
`docs/build-log/2026-11-11-shellwalk.md`.
AFP-V0-9965: `TestSymlinkOperand_V15368` (one row per V1-5368 case and neighbour; no row
misses a test), `TestSymlinkAliasBeforeClimb_AFPV09965` (a chained link or a dirty path
that spells a link in another case or Unicode form, or with a letter that folds to two),
`TestSymlinks_AFPV09965` (the list read from a Git repository: tracked,
retargeted, deleted, dangling, chained, escaping, absolute and unreadable links, and an
unlistable commit), `TestSymlinksReenter_AFPV09965` (targets that climb out and re-enter,
absolute targets through an alias, a `..` after an outside or in-tree link, a dangling
re-entry; each over the physical tree and its alias), `TestSymlinksRootEdges_AFPV09965` (a
trailing `/` after the tree, a case-folded re-entry, and a snapshot tree with the repository
given physically and by alias), `TestSymlinksPhysicalTarget_AFPV09965` (a non-ASCII target or
physical root resolves to the root before any exact match, and one outside every root
still does) and
`TestAffectedSymlinkTargetCLI_AFPV09965`
(`corvint affected` with and without `--base`). The mutation evidence and measurements are in
`docs/build-log/2026-11-11-affsym-operand.md` and, for the fix rounds,
`docs/build-log/2026-11-11-affsym-fix-round.md` and
`docs/build-log/2026-11-11-affsym-fix-round-2.md`; the non-ASCII ordering is recorded in
`docs/build-log/2026-11-11-affstack-split.md`.

For AFP-V0-9628, `TestDriverRoundTwoCounterexamples_AFP_V0_9628` checks all five round-2
spellings through computed-site discovery and `Select`, including make's `$$d` expansion.
`TestDriverNarrowingRequiresCompleteParse_AFP_V0_9628` covers parsed-reference retention in
opaque scopes and unsupported/incomplete syntax (including here-doc `$[n]`); `TestDriverReviewCounterexamples_AFP_V0_9628`
holds both decodings of a backslashed here-doc delimiter computed. The existing AFP-V0-9621 through AFP-V0-9628
cases remain the compatibility floor, with conditional assignment and unused-loop positives
changed deliberately. Evidence and the convergence-cap decision are in
`docs/build-log/2026-11-08-v1-5000-redesign.md`.

The avdrv additions are build-only candidates; their new regressions have not been executed
in the lane. The integration branch must run the complete affected package and independent
review before promotion. See `docs/build-log/2026-11-08-avdrv.md` for check results and limits.

| Requirement | Implementation | Regression witness (pending execution) |
|---|---|---|
| AFP-V0-9400 | `driverShellScanner.script` in `internal/liveverify/affected/driver_shell.go` | `TestDriverHeredocConsumers_AFPV09400` in `internal/liveverify/affected/driver_avdrv_test.go`: wrapper, generated script, substitution, nested output, unclosed and tab-stripped body; workflow selection and quoted-text controls |
| AFP-V0-9401 | `driverShellScanner.simple`, `goInvocation`, `driverUnitBuilder.unit` | `TestDriverSharedEnumeration_AFPV09401`, `TestDriverEnumerationSelectsFilesAndCallers_AFPV09401`, `TestDriverEnumerationDoesNotInventReaders_AFPV09401`, `TestDriverEnumerationSymlinkTargets_AFPV09401`: direct and nested commands, new/deleted/unindexed files, unknown directories, file and directory links, negative controls |
| AFP-V0-9402 | `Graph.driverSites` in `internal/liveverify/affected/driver.go` | `TestDriverEnumerationSelectsFilesAndCallers_AFPV09401`, `TestDriverEnumerationKeepsComputedFallback_AFPV09402`, `TestDriverFrontierSiteWitnessNamesEdgeOrReason_AFPV09402`: tested-owner callers, unrelated exclusions, empty change, retained computed witnesses, each naming its site edge and reason; an AFP-V0-3600 whole-tree reader takes the file-set witness instead |

| Requirement | Implementation | Evidence |
|---|---|---|
| AFP-V0-9980 | `.corvint/test-read-scope-trees.json` and `.corvint/test-read-scopes.json` entries of `tools/flow-guide-check` | `TestGuidePredicateMatchesOnlyGuardReads_AFPV09980` in `tools/flow-guide-check`; `TestFlowGuidePredicateSelection_AFPV09980` in `internal/liveverify/affected/liverepo`; before and after match counts in `../build-log/2026-11-11-guardsel.md` |
| AFP-V0-9981 | `tools/flow-guide-check/main_test.go` | `TestGuidePredicateCoversGuardCodes_AFPV09981` (and its fixture of a predicate missing a code) |
| AFP-V0-9982 | `observeSiteFile` in `readscope_tree.go`, called by `observersOf` in `frontier_closure.go` | `TestFrontierSiteObserverAppliesTreePredicate_AFPV09982`; the lexer.go reproduction before and after in `../build-log/2026-11-11-guardsel.md` |
| AFP-V0-9983 | `observeSiteFile` and `treeScopeBears` | `TestFrontierSiteObserverAppliesTreePredicate_AFPV09982` (matching site file and unreadable endpoint subtests) |
| AFP-V0-3300 | `readscope_tree.go`, graph declarations, reader predicates and CLI planning tail | `TestTreePredicateEndpointsAndFallback_AFP_V0_3300`, `TestTreePredicateUnreadable_AFP_V0_3300`, `TestTreeMetadataFailureKeepsPlainScopes_AFP_V0_3300` |
| AFP-V0-3301 | direct-child snapshots in `readscope_tree.go` | `TestListingOnlyTransitions_AFP_V0_3301`; conversion audit in `../build-log/2026-11-08-tree-scope-predicates.md` |
| AFP-V0-3302 | `ReadScopeTree.Validate`, `ParseReadScopeTrees` and `readTrees` | `TestTreeScopeSamplesAndReasons_AFP_V0_3302` in `tools/test-read-scopes-check` |
| AFP-V0-3303 | graph/digest/cache, trees-file inputs and string-only declaration compatibility | `TestTreeScopeCacheAndDeclarationIdentity_AFP_V0_3303`, `TestTreeMetadataValuesKeepStringScopes_AFP_V0_3303`; focused vet and before/after planner measurements in `../build-log/2026-11-08-tree-scope-predicates.md` |
| AFP-V0-3304 | per-plan parsed trees comparison in `readscope_tree.go`, `scopedReadersOf`, CLI base admission | `TestTreeDeclarationChanges_AFPV03304`, `TestAffectedTreeDeclarationBase_AFPV03304`; declaration-edit measurements in `../build-log/2026-11-08-tree-scope-predicates.md` |
| AFP-V0-3306 | `WithReadScopeProbeSources` and `UnevaluatedReadScopePredicates` in `readscope_tree.go`, called from `cmd/corvint/affected_readscopes.go` and `affected.go` | `TestUnevaluatedReadScopePredicates_V15528` (`internal/liveverify/affected`), `TestAffectedWorktreePathProbeKeepsUnprovedReaders_V15528` (`cmd/corvint`) |
| AFP-V0-3305 | conservative declaration endpoint admission | `TestTreeDeclarationChanges_AFPV03304`, `TestTreeDeclarationUnreadable_AFPV03305`, `TestAffectedTreeDeclarationBase_AFPV03304` |
| AFP-V0-9012 | bounded hidden-directory discovery reused from `claude/selbatch` in `golang/golang.go`; FULL argv, universe and receipt check in `tools/corvint-pr-tests/universe.go`, `main.go`, `run_result.go`; the shard-0 hidden run in `.github/workflows/ci.yml` is pending the separate follow-up `.github` PR (the github-split-check gate refuses a mixed `.github`+code range) | `TestHiddenGoSelection_AFPV09012`, `TestHiddenGoExecution_AFPV09012`, `TestHiddenUnrepresentableNames_AZU_V0_005`, `TestHiddenPackageDirs_AFPV09012`, `TestWriteSortedPackages_AFPV09012` (`--mode packages` output order), `TestFullExecutionHiddenAndSymlinked_AFPV09012`, `TestFullSourceDriftHidden_AFPV09012`, `TestFullShardedRaceOnly_AFPV09012`, `TestShardedSourceDrift_AFPV0022`, `TestContainerRunResult`; the workflow-placement evidence (the `TestAFPV0098SupersetGuardSidecar` subtest "AFP-V0-9012 shard 0 runs hidden packages outside placement", with a race-only package and a discovery-failure case) is pending and lands with that follow-up PR's `ci.yml` change |
| AFP-V0-9013 | `seed` guards `goReadData` with `unownedUnknown`; existing `fixtureOnlyClaim`, Go selector and session unknown allowlist | `TestUnindexedFixtureSession_AFPV09013` |
| AFP-V0-9014 | existing dependency closure and `testSourceSlice` | `TestCoreFreezeDigestSelection_AFPV09014` |
| AFP-V0-9500 | `internal/gateselect/qualified.go`; `internal/liveverify/affected/selection_contract.go`; `cmd/corvint/test.go`; `tools/gate-affected-select/main.go` | `TestQualifiedSelectionProofAndParity_AFPV09500`, `TestQualifiedSelectionRecomputesAdditive_AFPV09500`, `TestQualifiedSelectionFailsClosed_AFPV09500`, `TestQualifiedSelectionModuleCoverageFailsClosed_AFPV09500`, `TestQualifiedSelectionRetainsUnobservedRuntimeReader_AFPV09500`, `TestSelectionContractUnobservedRuntimeReaders_AFPV09500` (positive proof and missing/forged/unknown/capped negative controls) |
| AFP-V0-9501 | `tools/selection-baseline/contract.go`, `main.go`; `script/selection-contract-check.sh`; `Makefile` | `TestSelectionContractReplay_AFPV09501`, `TestSelectionContractFullCoverage_AFPV09501` (FULL universe coverage; equal sets and declared differences pass; extra, omitted, malformed and scope differences fail); corpus evidence in `2026-11-08-selection-contract.md` |
| AFP-V0-9499 | `script/selection-contract-check.sh`; `Makefile`; `tools/selection-baseline/cache.go` | `TestCacheEnvironmentKeepsBehaviourVariables_ASCV0778` (`SELECTION_CONTRACT_CHECK` is keyed); the shared decision prints `run`/`skip` like `selection-baseline-check` | implemented |
| AFP-V0-9498 | `Makefile` (`selection-baseline-check`, `DOC_GATE_TARGETS`) | `TestSelectionReplayRunsOnce_AFPV09498` | implemented |
| AFP-V0-9500 | nested-module NOTHING downgrade blocked by a declared runtime edge: `runtimeEdgeIntoModule` in `internal/gateselect/qualified.go` | `TestQualifiedSelectionModuleCoverageRuntimeEdges_AFPV09500` (edge into the nested module, unplaceable Go edge and invalid declaration fall back; an edge elsewhere keeps NOTHING); `TestQualifiedSelectionRuntimeEdgesBoundedRead_AFPV09500` (a non-regular or oversized declaration fails closed without opening or fully reading it) |
| AFP-V0-9310 | `unownedUnknown` in `internal/liveverify/affected/select.go` | `TestUnindexedSwiftFixtureReaders_AFPV09310` in `internal/liveverify/affected/swfix_test.go`; hosted manifest and plain fixture retain readers, Swift suite and UNKNOWN; omitted Swift source keeps FULL; `TestSwiftFixtureComputedReaders_AFPV09310` (computed Ruby reader and unknown frontier retain suites), `TestSwiftFixtureSuiteProof_AFPV09310` (empty and unknown Swift frontiers retain FULL); `TestSwiftFixtureClaimBoundaries_AFPV09310` preserves other claimants and unobserved directories |
| AFP-V0-9311 | `seed` in `internal/liveverify/affected/select.go` | `TestUnindexedCompiledSourceStillWidens_AFPV09311` in `internal/liveverify/affected/swfix_test.go`; injected omissions in confined compiled sources outside and below testdata keep FULL |
| AFP-V0-9312 | `Select`, `gateselect.SelectStructural`, `sessiontest.Build` | `TestUnindexedSwiftFixtureReaders_AFPV09310` in `internal/liveverify/affected/swfix_test.go`; disk/immutable parity and consumer integration; historical replay and limits in `../build-log/2026-11-08-swfix.md` |
| AFP-V0-2600 | `unownedOutsideRunnerSite`, `frontierUnknowns` in `internal/liveverify/affected/select.go` | `TestUnownedRunnerSiteLocality_AFPV02600`, `TestDeclaredOutputOutsideRunnerSite_AFPV02600`, `TestUnboundedRunnerInputsFailClosed_AFPV02600` (`frontier_unowned_locality_test.go`); `docs/build-log/2026-11-05-affected-unknown-frontier.md` |
| AFP-V0-548 | `deadlineCode` and its three calls in `internal/liveverify/affected/dirty.go` | `TestAFPV0548DeadlineExpiryIsGitTimeout` in `internal/liveverify/affected/dirty_deadline_test.go` |
| AFP-V0-549 | `selectionBudgetRounds`, `selectionRound`, `measureIncrementalSelection` in `internal/liveverify/affected/liverepo/measure_test.go`; immutable `Graph.tokens` prepared by `finish` | `TestIncrementalSelectionMeetsTheLiveBudget` (three consecutive runs, build log `2026-11-01-aff-w26`); `TestPreparedPathTokensPreserveSelection` (2026-11-05 repair, exact cached/uncached plan parity) |
| AFP-V0-550 | `affectedWhole`, `withWholePackages`, `testMainSource`, `testMainOf` in `cmd/corvint/affected_whole.go`; `WholePackages` in `cmd/corvint/affected.go`; `cmd/corvint/affected_compact.go` | `TestAFPV0550TestMainChangeMakesThePackageWhole` in `cmd/corvint/affected_whole_test.go` |
| AFP-V0-551 | `FixturePathMarker`, `fileScan.fixture`, `fixtureOnly`, `scannedLiteral`, `fixtureTokens`, `pathTokens` and `observeDirectory` in `internal/liveverify/affected/golang/golang.go` | `TestAFPV0551FixtureMarkedLiteralsNameNoRead` in `internal/liveverify/affected/golang/fixture_marker_test.go`; before/after counts in build log `2026-11-01-aff-w26` |
| AFP-V0-552 | `astImports`, `differentialCorpus` in `internal/liveverify/affected/python/differential_test.go` | `TestScanImportsAgreesWithAst_V13322` |
| AFP-V0-553 | `ownDirectory` and the `+` operators of `braced` in `internal/liveverify/affected/shell/computed.go`; `commandStrings` in `internal/liveverify/affected/shell/shell.go` | `TestInvocationThroughVariables_AFP_V0_553` in `internal/liveverify/affected/shell/invocation_test.go`; `TestHeavyShEditKeepsShellReaders_V14170` in `internal/liveverify/affected/liverepo/replay_v14170_test.go` |
| AFP-V0-830 | the integrations README listing in `script/gen-documentation-paths.sh`; `.corvint/documentation-paths.json` | `TestIntegrationReadmesAreDocumentation_AFP_V0_830` in `internal/liveverify/affected/liverepo/integration_readme_documentation_repo_test.go`; `script/gen-documentation-paths_test.sh` case 6 |
| AFP-V0-831 | the `fixtureOnly` check on the token loop of `observeDependentModule` in `internal/liveverify/affected/golang/nested.go`; the marker in `tools/local-authority/codec_package_test.go` | `TestNestedModuleHonoursFixtureMarker_AFP_V0_831` in `internal/liveverify/affected/golang/fixture_marker_test.go`; `TestIntegrationReadmesAreDocumentation_AFP_V0_830` (repository plan) |
| AFP-V0-2200 | `goListScanFile`, `goListArguments`, `importGraphTemplate`, `isolatedList`, `literalEnvironment`, `goListUnits` in `internal/liveverify/affected/golang/importgraph.go`; the `listed` skip in `usedCommandLiterals` (`binaryexecs.go`); `Unit.ImportGraphReads` and `ImportGraphReadsAll` in `unit.go`, `graph.go` and `graphcache.go` | `TestGoListReadersAreImportGraphReaders_AFPV02200` in `internal/liveverify/affected/golang/importgraph_test.go`; `TestRepositoryImportGraphReaders_V14409_V14362` in `internal/liveverify/affected/liverepo/importgraph_repo_test.go` |
| AFP-V0-2201 | `importGraphReadersOf`, `importClosure`, `WitnessImportGraphReader` in `internal/liveverify/affected/importgraph.go`; `terminalWitness` in `select.go` | `TestImportGraphReadersFollowImportSetChanges_AFPV02201` (body-only narrowing; import-added, out-of-closure, `go.mod` and no-comparison controls); `importGraphWitnessResolves` in `measure_test.go`; the fault-injection runs in build-log entry `2026-11-03-selprec-selection-precision` |
| AFP-V0-2202 | `ImportSetChangesAt`, `ImportSetRecords`, `packageHeader` in `internal/liveverify/affected/golang/importsets.go`; `unknownImportSets`, `ModuleFile`, `GoPackageFile` in `importgraph.go`; `planAffectedGraph` and `affectedMeasuredCommit` in `cmd/corvint/affected.go` | `TestImportSetRecordsCompareHeaders_AFPV02202`, `TestHiddenPackageImportSetSelectsObserver_AFPV02202` in `internal/liveverify/affected/golang/importgraph_test.go` |
| AFP-V0-2203 | the `goUnit && !resolvedEvidence` any-depth argument of `namesAny` in `readers` and the Go branch of `resolves` in `internal/liveverify/affected/readers.go`; `namesAt`; `namesFileOnlyWithin` only for certified non-Go units | `TestAnchoredTokensResolveFromModuleBases_AFPV02203`, `TestRuntimeRootedRunsKeepComponentRuns_AFPV02203`, `TestRuntimeRootedFileNamesStaySelected_AFPV02203` and `TestRuntimeRootedDirectoryWalkStaysSelected_AFPV02203` (round 8: an `os.Getenv("FIXTURES")+"/repo"` walker and a `filepath.Join` walker stay selected; `/elsewhere` control) in `internal/liveverify/affected/golang/anchored_test.go`; the amended cases of `TestFileNameOnlyReadersMustPlaceThePath_AFPV0072`, `TestFileNameOnlyReadersKeepWhatTheyCanReach_AFPV0072` and `TestChangeEvidenceReadersAreNarrowed_V1_0230`; `TestReadersMatchesDirtyMajorScan` (certified-unit narrowing) |
| AFP-V0-2204 | `tempRoots`, `unconditionalAssignment`, `populates`, `assignedOnce`, `firstAssignment`, `underTempRoot`, `tempExpansion` and the temp step of `pathTokens` in `internal/liveverify/affected/shell/shell.go` | `TestTempRootPathsAreNoTokens_AFPV02204` (plain root dropped; recursive copy, tree copy, archive, worktree, link, conditional and used-first controls keep the token); the redirection cases of `TestEmptyCompoundsAndRedirectedAssignmentsKeepTokens_AFPV02243` (round 7: `3>&9`, `2>/dev/null` and leading redirections keep the token, run under dash); `TestWriteOnlyWordsAreNoPathTokens_NSAV0016` |
| AFP-V0-2205 | `ExtensionlessRoots`, `ExtensionlessScript`, `shellShebang`, `shellExecutables` and `Owns` in `internal/liveverify/affected/shell/shell.go` | `TestOwnsOnlyShellSuffixes_NSAV0006`; `TestExtensionlessShellExecutablesAreUnits_AFPV02205` in `internal/liveverify/affected/shell/shell_test.go` |
| AFP-V0-2206 | `Plan.Deleted` in `internal/liveverify/affected/select.go`; `affectedDeletedPaths` and its call in `planAffectedGraph` (`cmd/corvint/affected.go`); `cmd/corvint/affected_compact.go` | `TestAffectedPlanMarksDeletedPaths_AFPV02206` in `cmd/corvint/affected_deleted_test.go` |
| AFP-V0-2240 | `readers` and `pathReaders` in `internal/gateselect/readers.go` (plain `namesPath`, no placement filter); `packageBounds` in `select.go` | `TestRuleCAnchoredTokens_AFPV02240`, `TestRuleCRuntimeRootedRuns_AFPV02240`, `TestRuleCRuntimeRootedFileNames_AFPV02240` and `TestRuleCRuntimeRootedDirectoryWalk_AFPV02240` (round 8: walker and joined walker in readers, verdict and `-bounds`; `/elsewhere` control) in `internal/gateselect/naming_test.go` |
| AFP-V0-2241 | `parentBackslash` and its additive use in `pathTokens` in `internal/gateselect/readers.go` | `TestRuleCLoneTokens_AFPV02241` (lone, directory-shaped, climbing, prefixed `foo..\notes` and round 9 `split` tokens; `-bounds` keeps `app/prefoo../notes` and `notes`); `TestRuleCParentBackslashKeepsWrittenTokens_AFPV02242` (round 9: the `strings.Split` reader of `foo..\notes` is selected for `notes` in readers, the verdict and `-bounds`, with a `foo..\other` control); the `..\x` cases of `TestFastTierLiteralLexiconDiffers_AFPV0765`; the fail-before runs in build-log entry `2026-11-04-selprec2-round9-additive-lexicon` |
| AFP-V0-2242 | the test itself; `pathTokens`, `spelledTokens`, `appendSpellings`, `parentBackslash`, `moduleAnchored` and `closesTag` in `internal/gateselect/readers.go`; `literalTokens`, `spelledTokens` and `appendSpellings` in `internal/liveverify/affected/golang/golang.go` | `TestRuleCMatchesThePlanner_AFPV02242` in `internal/gateselect/naming_test.go` (round 6 adds the closing-tag packages; round 8 the walker, joined walker and `prefix` packages; round 9 the `split` and `srcwalk` packages and the unbounded and unresolved sets, with no intended difference); `TestRuleCParentBackslashKeepsWrittenTokens_AFPV02242` and `TestParentBackslashKeepsWrittenTokens_AFPV0506` (round 9, in `internal/liveverify/affected/golang/anchored_test.go`); the fault-injection runs in build-log entries `2026-11-03-selprec2-ci-selector-parity`, `2026-11-04-selprec2-round6-runtime-roots`, `2026-11-04-selprec2-round8-runtime-roots-retained` and `2026-11-04-selprec2-round9-additive-lexicon` |
| AFP-V0-2243 | disabled for 1.0 (round 9): the base trail refusal of `&&`, `\|\|`, `\|` and `&` in `unconditionalAssignment` in `internal/liveverify/affected/shell/shell.go`; kept, only widening: the one-word assignment refusal there, the refusing-operator lead after a compound closer in `endCommand` and the whole-operator advance (`lex.go`) | the `or exit` and `and cd` cases (kept since round 9) and the `piped`, `background`, `list in background`, `or list in background`, `or reassign` and `or read` cases of `TestTempRootPathsAreNoTokens_AFPV02204`; `TestBackgroundedCompoundListsKeepTokens_AFPV02243` (round 6: brace group, subshell, `if`, `while`, `for`, `case`, `time` and after-compound cases; round 9: every list after the assignment is kept, with lone-assignment controls); `TestEmptyCompoundsAndRedirectedAssignmentsKeepTokens_AFPV02243` (round 7: empty `case` lists in the background under bash and dash; round 9: own-line, newline-list and right-redirection lists kept, with a lone-assignment control); the fault-injection runs in build-log entry `2026-11-04-selprec2-round7-file-names-and-redirections` |
| AFP-V0-2244 | disabled for 1.0 (round 9): `.corvint/shell-foreign-callers.json` is the base declaration | the repository declaration check (`TestRepositoryShellForeignCallersComplete_TSP_V0_005` in `internal/liveverify/affected/liverepo/shell_callers_repo_test.go`); `tools/declaration-compat-check`; the `heavy.sh` replay in the build log |
| AFP-V0-2245 | withdrawn; no implementation | `TestTypeScriptAnchoredCounterexamplesStaySelected_AFPV02245` in `internal/liveverify/affected/typescript/anchored_counterexamples_test.go` (the 17 counterexample cases stay selected; each fails against the withdrawn implementation at `7f7458dc9`) |
| AFP-V0-2246 | Withdrawn: canonicalization helpers removed; `tempRoots` and `pathTokens` in `internal/liveverify/affected/shell/shell.go` retain the pre-canonicalization rule | `TestTempRootPathsAreNoTokens_AFPV02204` (all canonical cases kept; literal temp-root controls unchanged); `TestCanonicalizationCounterexamplesStaySelected_AFPV02246` (all five review classes and sub-cases, standalone `set -T`, direct and assigned derived paths, shell variants) |
| AFP-V0-2247 | `Impact` and `StaticLoad` in `internal/webdialect/webdialect.go`; `flowWebCodeLines` in `internal/contextindex/flowlexical.go` and the registration in `dialect_hooks.go`; the TypeScript plugin's paths in `internal/langplugin` and `internal/langplugin/decl`; the Tasks export prefix in `internal/companionrelease/export.go` | `TestImpactProfileIsUnchanged_AFPV02247` in `internal/webdialect/webdialect_test.go`; the unchanged `internal/contextindex` and `internal/langplugin` suites; the contextindex replay in the build log |
| AFP-V0-10329 | `exercisingUnits`, `fixtureSegments` and `fixtureTest` in `resolveTestSelection`, `internal/liveverify/affected/testselection.go`; `OwnerPatternMatches`; the rows of `.corvint/test-selection.json` that name their exercising tests (`extensions/vscode/**`, `tools/web-flows/**`, the Go conformance suites, `.github/cishards/**`, `benchmarks/**`, `internal/capcatalog/**`) and the split `script/*` and `conformance/ruby-profile-v0/*` rows | `TestOwnerSelectsExercisingTests_AFPV010329` in `internal/liveverify/affected/testselection_test.go`; `TestRepositoryOwnerRowsNameExercisingTests_AFPV010329` in `internal/liveverify/affected/ownership_rows_repo_test.go`; probe plans in `docs/build-log/2026-11-09-e2ejoin.md` |
| AFP-V0-2480 | `DeclaredSelectionPath`, `readTestSelection`, `validTestSelectionReason` in `internal/liveverify/affected/testselection.go`; the `testSelection` member of `declarations`, `digestBody` and `Canonical` (`graph.go`) and of `cacheEntry` (`graphcache.go`); the declaration list of `declarationPath` (`documentation.go`) | `TestTestSelectionDeclarationGrammar_AFPV02480` in `internal/liveverify/affected/testselection_test.go`; both profiles and both reader directions: `TestCMPV1003TestSelectionFileContract`, `TestCMPV1004TestSelectionProfilesAcrossReaders` in `internal/liveverify/affected/testselection_contract_test.go` |
| AFP-V0-2481 | `validOwnerPattern`, `ownerPatternMatches` in `internal/liveverify/affected/testselection.go` | `TestOwnerPatternGrammar_AFPV02481` |
| AFP-V0-2482 | `ownersOf` (called at the end of `reach`), `ownedPaths` (called in `selectPlan`), `WitnessDeclaredTestOwner`, `ClassDeclaredTestOwner`; `terminalWitness` in `select.go` | `TestDeclaredOwnerSelectsItsTests_AFPV02482` (the `docs/contracts/**/*.json` example; negative controls: an unmatched path, an `UNINDEXED_SOURCE_PATH`); `TestDeclaredTestOwnersWithoutDeclaration_AFPV02482` |
| AFP-V0-2488 | `frontierNonSource` in `selectPlan` (`select.go`), which passes `frontierUnknowns` the `nonSource` groups without the `DECLARED_TEST_OWNER` group | `TestOwnerKeepsFrontierUnknowns_AFPV02488` in `internal/liveverify/affected/testselection_test.go` (two frontier-bearing plugins; negative control without an owner; fault injection: passing the owned group makes the plan `BOUNDED` with the ts frontier excluded) |
| AFP-V0-2489 | `DeclaredOwner`, `declaredOwnersOf` in `testselection.go`, `Plan.DeclaredOwners`; `DeclaredOwners` in `affectedCompactPlan`; `tierAffectedPlan` and `tierDeclaredSelections` in `cmd/corvint/affected_tiers.go` | `TestDeclaredOwnerSelectsItsTests_AFPV02482` (member, with an unmatched control); `TestMustRunAndOwnerAreTierZero_AFPV02485` (compact member); `TestDeclaredUnitsAreTierZeroWhateverReachedThem_AFPV02489` in `cmd/corvint/affected_testselection_test.go` (undeclared control) |
| AFP-V0-2483 | `resolveTestSelection` in `testselection.go`, called by `build` in `graph.go` | `TestContradictedTestSelectionRefuses_AFPV02483` (full build refuses; partial build skips) |
| AFP-V0-2484 | `mustRunOf` and `Plan.MustRun`; the hook before the selection loop of `selectPlan` | `TestMustRunSurvivesEveryExclusion_AFPV02484` (no dependency path, documentation-only change, empty dirty set control) |
| AFP-V0-2485 | the tier-0 case of `tierAffectedSelections` (`cmd/corvint/affected_tiers.go`); `MustRun` in `affectedCompactPlan`; the must-run and declared-owner branches of `testGoSlices`, `testDeclaredOwnerReason` (`cmd/corvint/test_slices.go`) | `TestMustRunAndOwnerAreTierZero_AFPV02485` in `cmd/corvint/affected_testselection_test.go`; `TestMustRunUnitRunsWhole_AFPV02485`; `TestDeclaredOwnerUnitRunsWhole_AFPV02485` (undeclared control) |
| AFP-V0-2486 | the `declared-must-run` reason and the `mustRun` skip of `selected` in `internal/appflows/selection.go` | `TestE2ESafeKeepsMustRunTests_AFPV02486` in `internal/appflows/selection_mustrun_test.go` |
| AFP-V0-2487 | `affectedFailFastOrder`, `readFailFastReceipts` in `cmd/corvint/affected_order.go`; the `--fail-fast-order` parse and its refusals in `cmd/corvint/affected.go`; `Order` in `affectedCompactReceipt` | `TestFailFastOrderPutsRecentFailuresFirst_AFPV02487`, `TestFailFastOrderKeepsTheMostRecentReceipts_AFPV02487` (the 64 newest by time, ties by name), `TestFailFastOrderReadsRunnerReceipts_AFPV02487` (a `--runner` job's receipt, GHA-V1-005) and `TestFailFastOrderUnlistableDirectoryIsUnreadable_AFPV02487` (absent-directory control) in `cmd/corvint/affected_order_test.go` |
| AFP-V0-2540 | `droppedDeclarations` and the `likely cause` line of `run` in `tools/unbounded-readers/main.go` | `TestAFPV2540RefusalNamesTheDroppedDeclaration` in `tools/unbounded-readers/main_test.go` (a dropped declaration; controls: a package HEAD never declared, no commit) |
| AFP-V0-2541 | `droppedUnrecorded`, `droppedDeclarations` and the `dropped` report of `run` in `tools/test-read-scopes-check/main.go` | `TestDroppedDeclarationNamesTheRatchetEntry_AFP_V0_2541` in `tools/test-read-scopes-check/main_test.go` (controls: a package the record lists, no commit) |
| AFP-V0-2542 | `leafPattern`, `directoryMove` and `packageDirectories` in `internal/liveverify/affected/golang/unbounded.go`, their calls in `observeDirectory` and `pathTokens` (`golang.go`); `leafPattern`, `directoryMove`, `goDirectories`, their calls in `record`, `scanSource` and `indexRepositoryMemo` in `internal/gateselect/readers.go`, and the `movesDirectory` memo field in `scanmemo.go` | `TestLeafPackagePatternParity_AFPV02542` in `internal/gateselect/leaf_pattern_test.go` (both analyzers agree, and a cold and a warm scan memo agree; bounded: a leaf, a data-only subtree, Go files only under `testdata`, a `Dir` set to `"."`; unbounded: a package below, a nested module, an import-path, a climbing, a deep and a wildcard pattern, and a leaf pattern in a package that sets `cmd.Dir` to a `runtime.Caller` root, sets `Dir` in another file or in a composite literal, calls `t.Chdir`, or passes `-C` or a `cd` shell word) and `TestAFPV2542LeafPackagePatternIsNoUnboundedRead` in `tools/unbounded-readers/main_test.go` (a package added below makes the read unbounded again) |
| AFP-V0-3010 | `wholeTree`, `readTrees` and the `tree` and stale-reason reports of `run` in `tools/test-read-scopes-check/main.go`; `.corvint/test-read-scope-trees.json`; its `closed` entry in `tools/declaration-compat-check/main.go` and its `.corvint/runtime-readers.json` entry | `TestWholeTreeEntryNeedsAReason_AFP_V0_3010` in `tools/test-read-scopes-check/main_test.go`; `make test-read-scopes-check` on the tree |
| AFP-V0-3011 | the narrowed `internal/jstestprovider`, `internal/mcp/tasksbridge`, `cmd/corvint-go-test-provider` and `tools/flow-guide-check` entries of `.corvint/test-read-scopes.json` and the reasons of `.corvint/test-read-scope-trees.json` | the per-package measurement, confined runs, fault injection and before/after plan counts in `../build-log/2026-11-07-rscope.md` |
| AFP-V0-3150 | `goListTargets`, `goBuildTargets`, `dependencyDirectories` and `dependencyCovered` in `tools/test-read-scopes-check/main.go` (the closure findings); the generation command in `docs/TEST-READ-SCOPES.md` | `TestClosureDeclarationCannotFallBelowItsClosure_AFP_V0_3150` in `tools/test-read-scopes-check/main_test.go` (a complete closure passes; a dropped entry and a new import of the target each exit 1 naming the directory); the repository fault injection in `../build-log/2026-11-07-rscope.md` |
| AFP-V0-3151 | the closure entries of the twelve packages in `.corvint/test-read-scopes.json`, the `procgroup.Spec` build in `cmd/corvint-corpus-mcp/binary_unix_test.go`, and the remaining reasons of `.corvint/test-read-scope-trees.json` | `TestClosureReaderIsNotSelectedOutsideItsClosure_AFP_V0_3151` in `tools/test-read-scopes-check/main_test.go`; confined runs and the before/after plans for the `guards.go` and `internal/tasks/journal/` edits in `../build-log/2026-11-07-rscope.md` |
| AFP-V0-900 | `observeModules`, `moduleAbsent` and the `absent` entry of `observeDirectory` in `internal/liveverify/affected/golang/golang.go`; `OutsideModuleUnit` in `nested.go`; `Source.AbsentAbove` in `internal/liveverify/affected/source.go`; `stampablePath` in `graphcache.go` | `internal/liveverify/affected/golang/outside_module_afpv0900_test.go` TestAFPV0900GoFileOutsideEveryModuleGapsOnlyItsOwnPlans, TestAFPV0900TestdataGoFileIsNoGapWithoutAModule, TestAFPV0900ManifestAboveTheRootKeepsTheGap; `internal/liveverify/affected/manifest_above_afpv0900_test.go` TestAFPV0900ManifestAboveTheRootInvalidatesTheCache, TestAFPV0900AbsentAboveReadsBothPathsOfTheRoot |
| AFP-V0-901 | `testGoUniverse`, `testKeepsOutsideModule` and `testGoModuleMode` in `cmd/corvint/test.go`; `providerGoProjection`, `providerGoTested` and `graphHasGoUnit` in `cmd/corvint/affected.go` | `cmd/corvint/outside_module_afpv0901_unix_test.go` TestAFPV0901ForeignChangeLeavesAModulelessGoTestOut, TestAFPV0901ReachedModulelessGoTestStaysFull, TestAFPV0901ModuleModeIsTheGoCommandsAnswer, TestAFPV0901ManifestAboveTheRepositoryStaysFull |
| AFP-V0-902 | `importFreeDeclaration` in `internal/liveverify/affected/typescript/source_proofs.go` | `internal/liveverify/affected/typescript/source_proofs_afpv0902_test.go` TestImportFreeDeclarationFile_AFPV0902, TestWebProjectShapeNarrows_AFPV0902; `cmd/corvint/web_project_afpv0902_unix_test.go` TestAFPV0902WebProjectPlan |
| AFP-V0-903 | `withoutJSXTextApostrophes` and `jsxTextApostrophe` in `internal/liveverify/affected/typescript/source_proofs.go`; `observe` in `typescript.go` | `internal/liveverify/affected/typescript/source_proofs_afpv0902_test.go` TestJSXTextApostrophe_AFPV0903, TestJSXTextApostropheKeepsLaterPathLiterals_AFPV0903 |
| AFP-V0-904 | `jsonModuleFiles` in `internal/liveverify/affected/typescript/source_proofs.go`; `buildResult` in `typescript.go` | `internal/liveverify/affected/typescript/source_proofs_afpv0902_test.go` TestJSONImportResolves_AFPV0904, TestUnprovenJSONImportKeepsTheFrontier_AFPV0904 |
| AFP-V0-905 | `jsxTextRun`, `jsxElements`, `jsxTextHoldsCode` and `jsxAttributeBackslash` in `internal/liveverify/affected/typescript/jsx_text.go`; `stripSource` and `scanImportSites` in `typescript.go`; `pathTokensSkipping` and `sourcePathTokens` in `path_tokens.go` | `internal/liveverify/affected/typescript/jsx_text_afpv0905_test.go` TestJSXTextDelimiterNeverHidesCode_AFPV0905, TestJSXTextTemplateOpeningKeepsItsCall_AFPV0905, TestJSXTextDelimiterHidingALoadKeepsTheEntry_AFPV0905, TestJSXTextDelimiterBeforeTheClosingTag_AFPV0905, TestJSXTextDelimiterInAScript_AFPV0905, TestAttributeEndingInABackslashKeepsTheEntry_AFPV0905, TestJSXAttributeBackslash_AFPV0905, TestInertTokensStayBounded_AFPV0905, TestJSXElements_AFPV0905 |
| AFP-V0-906 | as AFP-V0-900 | as AFP-V0-900 |
| AFP-V0-907 | as AFP-V0-902 | as AFP-V0-902 |
| AFP-V0-908 | as AFP-V0-903 and AFP-V0-904 | as AFP-V0-903 and AFP-V0-904 |
| AFP-V0-920 | `affectedTempUnavailable` and `auditAffectedChange` in `cmd/corvint/affected_audit.go` | `TestAffectedAuditTempUnavailableNamesTMPDIR_AFPV0920` (a missing `TMPDIR` exits 2 with `temp-unavailable`, the path and the `TMPDIR` advice) |
| AFP-V0-832 | `affectedDocumentationOnly` and its two checks in `compileAffectedGraph` (`cmd/corvint/affected.go`, `cmd/corvint/affected_freshness.go`); the `--path` paragraph of `corvint help affected` | `TestPathListToleratesDirtyDocumentation_AFP_V0_832` in `cmd/corvint/affected_path_test.go` |
| AFP-V0-2440 | `unownedUnknown` and `fixtureOnlyClaim` in `internal/liveverify/affected/select.go` | `TestFixtureOnlyClaimIsNoUnindexedSource_AFPV2440` in `internal/liveverify/affected/fixtures_test.go` (two reclassified shapes; five kept: unhosted, indexed below, outside testdata, a Go claim, a second indexing claimant); `TestRubyFixturesOfANewGoPackageAreNoUnindexedSource_V14446` in `internal/liveverify/affected/replay_v14446_test.go` (real plugins; a no-`go.mod` negative control); both fail with the rule disabled; live replay of PR 85 in build log `2026-11-03-mqfix` |
| AFP-V0-2400 | `internal/liveverify/affected/shell/testinputs.go` (`readShellTestInputs`, `applyShellTestInputs`) and its call in `shell.go`; `shellTestInputsChanged` in `internal/liveverify/affected/readers.go` and its call in `select.go`; `.corvint/shell-test-inputs.json`; the `tools/declaration-compat-check` entry | `TestShellTestInputsDeclaration_AFPV02400` and `TestShellTestInputsDeclarationChanged_AFPV02400` in `internal/liveverify/affected/shell/testinputs_test.go`; the `inputs changed` case of the `tools/shell-test-select` step test; the before/after and fault-injection runs in build-log entries `2026-11-03-selbugs-selection-correctness` and `2026-11-04-selbugs-review-round-d` |
| AFP-V0-2401 | `tools/shell-test-select/main.go`; `make shell-test-affected` | `TestAFPV02401SelectsTheShellTestStepsThePlanSelects`, `TestAFPV02401RepositoryStepsMapToTheirScripts`, `TestAFPV02401IncompleteReceiptsRunEveryStep` in `tools/shell-test-select/main_test.go`; the fault-injected `script/batch-regen.sh` run |
| AFP-V0-2402 | `testPlanRunSet` in `cmd/corvint/test.go` | `TestAFPV02402RunSetIsThePlanGoSelection` in `cmd/corvint/test_whole_reasons_test.go`; ten merged ranges in the build-log entry |
| AFP-V0-2403 | `checkAgreement`, `nestedModuleUnits`, `Summary.TestExtra`, `Summary.TestOmitted`, `Summary.TestMisses` and `Failures` in `tools/selection-baseline/main.go` | `TestSelectionBaselinePinsTestAffectedAgreement_AFPV02403`; `TestAFPV02403NothingManifestMissesFailingPackages` (a NOTHING manifest's failing package is a test miss while the CI selector selects it; a NOTHING manifest without failures whose plan selects a package fails the gate; an unrecognized scope pinned); `TestAFPV02403ManifestOmitsPlannedPackage` (a NARROWED manifest that omits a planned package on a change with no failure fails the gate, a nested-module unit and a non-Go plan unit excepted); `TestAFPV02403NestedModuleUnitIsNotOmitted` (an excluded dependent nested module unit with a go.mod is not omitted; an excluded root package, a path outside the root module and one escaping the clone stay compared); `make selection-baseline-check` |
| AFP-V0-2404 | `.corvint/runtime-readers.json` | the per-path plan summaries in the build-log entry |
| AFP-V0-2405 | `driverInputUnownedHint`, `driverInputHints` in `internal/liveverify/affected/documentation.go` and its call in `select.go` | the `Makefile` plan in the build-log entry |
| AFP-V0-2406 | `frontierSites`, `planFrontierSites` in `internal/liveverify/affected/graph.go`; `frontierUnknowns` returning the participants in `select.go` | `TestAFPV0381PlanCountsRepositoryFrontierSites` (amended), `TestFixtureFrontierBearsOnlyWhereAGoUnitHostsIt_AFPV0446`; regenerated `cmd/corvint/testdata/affected-selection-*.golden` |
| AFP-V0-2360 | `currentSourceFixture` in `internal/companionrelease/source_fixture_test.go`; its use in `exported_current_test.go`; `-buildvcs=false` in `companion_cli_contract_test.go` and `tasks_export_closure_test.go`; `.corvint/test-read-scopes.json`; `.corvint/unbounded-readers.json` | `go test -exec test-confine ./internal/companionrelease/` (build log); `TestCurrentTasksSourceArchiveBuildsOffline` (removed), `TestCurrentExportedTasksSmokeGenerator` (removed) |
| AFP-V0-2361 | `manifestArchiveTestRepository`, `sharedArchiveTestRepository`, `initArchiveTestRepository` in `conformance/release-artifact-v0/archive_gate_test.go`; `newPublicationFixture` in `publication_status_test.go`; `.corvint/test-read-scopes.json` | `go test -exec test-confine ./conformance/release-artifact-v0/` (build log); `TestArchiveDestinationRequiresTrustedAbsentExternalChild`, `TestBuildArchivesCancellationRemovesScratchStageAndOutput` |
| AFP-V0-2362 | the `CORVINT_HOST_ARCHIVE_PROOF` check in `conformance/release-artifact-v0/corvint_archive_test.go`; the job env of `.github/workflows/release-gates.yml` | `TestCorvintHostArchivePartialProof` (skips naming the variable) |
| AFP-V0-2363 | the two declarations and `.corvint/unbounded-readers.json` | `make unbounded-readers-check`; planner runs and per-merge saving in build-log entry `2026-11-03-floor-typed-reach` |
| AFP-V0-2370 | `typedReachPackages`, `testTypedSlices` in `cmd/corvint/test_typed_slices.go`; its call in `testGoSlices` | `corvint test --dry-run` replays in build-log entry `2026-11-03-floor-typed-reach` |
| AFP-V0-2371 | `buildGraph`, `funcDecl`, `packageVar`, `walkInitializer`, `heldAssignment`, `visitExpr`, `call`, `composite`, `convertTo` in `internal/liveverify/affected/golang/typedreach/graph.go`; `Load`, `runnerSourceParity` in `load.go`; `namedIn` in `analyze.go` | `TestAFPV02371ConversionsAndHeldValuesCarryReach`, `TestAFPV02371RunnerConfigurationRefusesHiddenSource` |
| AFP-V0-2372 | `childOnly`, `moduleHazard`, `hasLinkname`, `Analyze`; `Config`, `BuildFlags`, `ProbeConfig`, `LoadFor`, `LoadBaseFor` in `typedreach`; `sessiontest.GoExecutor`; `typedReachExecutor` in `cmd/corvint/test_typed_slices.go` | `TestAFPV02372AlwaysRunReachKeepsThePackageWhole`, `TestAFPV02372LoadRefusesUnmodelledSource`, `TestAFPV02372ExecutorConfigSelectsConstrainedSource`, `TestAFPV02372BuildFlagsClassifiesExecutorFlags`, `TestAFPV02372ProbeConfigReadsTheExecutorEnvironment`, `TestAFPV02372DryRunBindsExecutorBuildConfiguration`, `TestAFPV02372RunRefusesAnotherConfiguration`, `TestAFPV02372ExplicitSwitchValueRefuses`, `TestAFPV02373KeepsOnlyTheTestsReachingAChangedFunction` (negative control) |
| AFP-V0-2373 | `Analyze`, `reach`, `provenTool`, `externalTools`, `processStarters` | `TestAFPV02373KeepsOnlyTheTestsReachingAChangedFunction`, `TestAFPV02373RoundThreeRegressions` (constants, `os/exec` uses, ioutil and `os.Root`) |
| AFP-V0-2374 | `Analyze`, `conflict`, `sharedVar`, `fileWrite`, the `setters` of a node, `streamOutput`, `streamInput`, `assignedElsewhere`, `opaqueArguments`, `opaqueParameter`, `stateWriters`, `stateReaders`, `processState`, `exemptStateMethods`, `readOnlyReceivers`, `queryOnly`, `rootVar` | `TestAFPV02373KeepsOnlyTheTestsReachingAChangedFunction` (`TestRead`); `TestAFPV02374ReviewRegressions`, `TestAFPV02374ReReviewRegressions`, `TestAFPV02373RoundThreeRegressions` (process-start writes, `os.Stdout` and `fmt`), `TestAFPV02374RoundFourRegressions` (interface-held references, discarded-temp privacy, `os.File` handles, `net/http` defaults, fixed-port listeners), `TestAFPV02374AllowListRegressions`, `TestAFPV02374LoggerReceiverSettersKeepOrderedReaders`, `TestAFPV02374SignalCleanupCannotEraseWrites`, `TestAFPV02374StoredMethodValuesCarryImplicitReads`, `TestAFPV02374SignalStopWritesSignalState`, `TestAFPV02374StreamOutputWritesFiles`, `TestAFPV02374IndirectStdCallsKeepOpaqueArguments`, `TestAFPV02374RangeAssignmentEndsPrivacy` (value, key, parenthesized value, key and assignment), `TestAFPV02374ScanReadsFiles`, `TestAFPV02374SetupWritersOfKeptReadsAreKept` (a setup flag, through a helper, transitive setup, a process-wide and a fixed-path setup; the full fixture fails, the kept test alone passes, in build-log entry `2026-11-07-mbapproved-setup-writers`) |
| AFP-V0-2375 | the slice and whole forms in `testTypedSlices` | `corvint test --dry-run` replays (build log) |
| AFP-V0-2376 | `DiffFile`, `FileChange.Declarations`, `ImportPath`, `fileDecls` in `typedreach/diff.go`; `resolve`, `BaseEffects` in `analyze.go`; its use in `testTypedSlices` and `tools/typed-reach-measure` | `TestAFPV02376DiffFileNamesChangedDeclarations`, `TestAFPV02376MovedPositionsKeepDependentReaders`, `TestAFPV02376ImportPathOfRootPackageFiles`, `TestAFPV02376DryRunReadsRootPackageChanges`, `TestAFPV02376BaseConstraintChangeRefuses`, `TestAFPV02376BaseEffectsPreserveRemovedWrites`, `TestAFPV02376BaseEffectsSeeHeldCallbacks`, `TestAFPV02376BlankInitializersKeepOwnKeys` |
| AFP-V0-2377 | `typedReachChangedPaths`, `typedReachUnitRefusal`; `Graph.NamesPath`, `Graph.GlobRead` in `internal/liveverify/affected/readers.go` | `corvint test --dry-run` replays (build log); `TestAFPV02370DryRunNarrowsAnAllowListedDependent` (embedded and run-time data files) |
| AFP-V0-2378 | `tools/typed-reach-measure/main.go` | fault-injection oracle runs in build-log entry `2026-11-03-floor-typed-reach` |
| AFP-V0-2740 | `deletedFixture`, `fixtureSubtree` in `internal/liveverify/affected/deletedfixtures.go`, the call in `seed` and the unowned-path listing in `participants` (`select.go`) | `TestDeletedFixtureIsFixtureData_AFPV2740` in `internal/liveverify/affected/deletedfixtures_test.go` (no unknown, hosting package and literal reader selected; seven kept cases; fails with the call removed); `TestDeletedFixtureStaysUnownedForOtherPlugins_AFPV2740` there (a deleted Python fixture still bears a third plugin's path-open entry; fails with `participants` reading `claimantsOf` alone); the PR #114 replay in build-log entry `2026-11-06-selgo` |
| AFP-V0-2741 | the shared plan; rules (b) and (c) of `internal/gateselect` unchanged | the PR #114 replay in build-log entry `2026-11-06-selgo` (driver and shadow narrow, shadow a subset of the driver) |
| AFP-V0-2742 | the module branch of `Build` and `ModuleCheck` in `internal/sessiontest/plan.go`; the `UnobservedModule` comment in `internal/gateselect/allowlist.go` | `TestCIProfileNamesTheNestedModuleSuite_AFPV2742` in `internal/sessiontest/module_ci_afpv2742_test.go` (fails with the profile condition restored); the amended ci case of `TestSTRV0064NestedModuleUnit`; `TestDriverAndShadowShareOneUnknownAllowlist_AFPV0982`; the PR #105 replay |
| AFP-V0-3420 | `recordadditions.go`, the record-entry scope declaration, and reader guards | `TestAddedRecordEntryReaders_AFPV3420`; retained corpus enumeration citations in `2026-11-08-record-entry-readers` |
| AFP-V0-3421 | `ReadRecordEntryScopes`, `RecordEntrySourceDigest`, `WithRecordEntryBase` | `TestAddedRecordEntryUnknownFailsClosed_AFPV3421`; stale binding ratchet control |
| AFP-V0-3422 | `AddedRecordEntries`, `addedRecordEntries`, `RecordEntryAllows` and `planAffectedGraph` | `TestAddedRecordEntryReaders_AFPV3420` M/D controls; unknown/untracked controls |
| AFP-V0-3423 | `internal/gateselect/recordadditions.go` and literal/declared selection guards | `TestAddedRecordEntryBothSelectors_AFPV3423` |
| AFP-V0-3424 | `Graph.RecordReaders`, `tools/unbounded-readers/records.go` | `TestAddedRecordEntryReadScopeRatchet_AFPV3424`, `TestRecordEntryShellReaderRatchet_AFPV3424`, `TestRecordEntryScopeCannotAdmitWalker_AFPV3424` |
| AFP-V0-3425 | CLI probe retained in the build log | baseline/candidate `summary.line` and selected-unit comparison; fail-before ratchet control |
| AFP-V0-2743 | `recordDirectory`, `resolvesRecord`, `BuildLogDirectory` and the record branch of `resolves` in `internal/liveverify/affected/readers.go` | `TestRecordEntriesSelectOnlyTheirReaders_AFPV2743` and `TestRecordDirectory_AFPV2743` in `internal/liveverify/affected/records_test.go` (both fault injections fail it); the PR #106 replay |
| AFP-V0-2744 | `recordDirectory`, `resolvedReaders` in `internal/gateselect/select.go`; `resolvesRecord` and the record branch of `resolvingReaders` in `internal/gateselect/readers.go` | `TestRecordEntryReadersResolveToTheDirectory_AFPV2744` in `internal/gateselect/records_afpv2744_test.go` (both fault injections fail it); the amended `TestSelectPackagesNarrowsSealedChangeEvidenceReaders`; the PR #106 replay |
| AFP-V0-2745 | `Graph.RecordReaders`, `namesRecordAncestor` in `internal/liveverify/affected/recordreaders.go`; `tools/unbounded-readers/records.go` and its call in `run`; `.corvint/record-readers.json` and its `notPlanner` entry in `tools/declaration-compat-check` | `TestAFPV2745RecordDirectoryReadersRatchet` in `tools/unbounded-readers/records_test.go`; the `RecordReaders` cases of `TestRecordEntriesSelectOnlyTheirReaders_AFPV2743`; `make unbounded-readers-check` on the repository |
| AFP-V0-2746 | `reachesRecord`, `recordAncestor`, `joinsComponents` and the record branch of `resolves` in `internal/liveverify/affected/readers.go`; `recordAncestor`, `heldComponents` and the `joins` pass of `resolvingReaders` in `internal/gateselect/readers.go` | `TestRecordEntryReadersJoinSeparateLiterals_AFPV2746` in `internal/liveverify/affected/records_test.go` (fails with the join removed from `reachesRecord`); `TestRecordEntryJoinedReadersSelectedByBothSelectors_AFPV2746` in `internal/gateselect/records_afpv2746_test.go` (real Go source; fails with the join removed from either selector); the PR #106 replay in build-log entry `2026-11-07-selgo-fix1` |
| AFP-V0-2747 | `Graph.RecordReaders`, `recordProbes`, `globEntry`, `globItems` and `suffixPrefix` in `internal/liveverify/affected/recordreaders.go`; `recordDirectories` and the walker refusal of `checkRecordReaders` in `tools/unbounded-readers/records.go` | `TestRecordReadersMatchTheEntryNamespace_AFPV2747` in `internal/liveverify/affected/records_test.go` (fails with `recordProbes` reduced to its fixed probe); `TestAFPV2747RecordRatchetMatchesTheEntryNamespace` in `tools/unbounded-readers/records_test.go` (fails with the fixed probe alone and with walkers admitted); `make unbounded-readers-check` on the repository |
| AFP-V0-2748 | `Graph.RecordReaders`, `coversRecord`, `globCoversRecord`, `globCovers`, `globAlphabet` and `classBounds` in `internal/liveverify/affected/recordreaders.go` | `TestRecordWalkerNotMaskedByNarrowerReads_AFPV2748` in `internal/liveverify/affected/records_test.go` (fails with a narrower read masking the walker); `TestAFPV2748RecordRatchetRefusesAMaskedWalker` in `tools/unbounded-readers/records_test.go` (fails without the fix); `TestRecordWalkerWithGlobSkippedByBothSelectors_AFPV2748` in `internal/gateselect/records_afpv2748_test.go`; `make unbounded-readers-check` on the repository |
| AFP-V0-2749 | `admittedDeletion` in `internal/liveverify/affected/deletedtests.go`, its calls in `seed` and `participants` (`select.go`) | `TestDeletedGoSourceStaysUnownedForOtherPlugins_AFPV2749` and `TestAdmittedDeletionsStayUnownedInParticipants_AFPV2749` in `internal/liveverify/affected/deletedsources_test.go` (both fail with `participants` testing only `deletedFixture`); the one-file deletion replays in build-log entry `2026-11-07-selgo-fix4` |
| AFP-V0-2750 | `AllowedUnknown` and `FrontierSuite` in `internal/gateselect/allowlist.go`; the `FrontierSuite` case and `suite` lines of `unknownNarrowing` and `selectPackagesFrom` in `internal/gateselect/select.go`; `frontierSuite` and its call in `Build` (`internal/sessiontest/plan.go`); the shell-test-select allowance; the `cfamily` entry of `.github/cishards/test-commands.json` and of `languageRunners` in `tools/test-commands-check/main.go`; `dryRunManifest` and `testIncomplete` in `tools/selection-baseline/main.go` | `TestFrontierSuiteRunsInCorvintTest_AFPV2750` and `TestFrontierSuiteNamedByGateAffectedSelect_AFPV2750` (`internal/sessiontest/frontiersuite_afpv2750_test.go`; both fail with the blanket allowance restored); `TestDriverAndShadowShareOneUnknownAllowlist_AFPV0982`; `TestSelectionBaselineReadsAnIncompleteDryRun_AFPV2750`; the replays in build-log entry `2026-11-07-selgo-fix5` |
| AFP-V0-2610 | `deletedGoSource` (was `deletedGoTest`) in `internal/liveverify/affected/deletedtests.go` and its call in `seed` (`select.go`); `goSourceRule` in `structure.go` | `TestDeletedGoSourceIsAttributedToItsPackageAndImporters_AFPV02610` and the amended `TestMovedGoTestIsAttributedToItsBasePackage_AFPV0620` in `internal/liveverify/affected/golang/deletedtests_test.go` (fails before the change: `UNINDEXED_SOURCE_PATH provider/extra.go`); amended to the new rule: `TestDeletedGoSourceSelectsItsPackageAndImporters_V1_0340` (no unindexed entry), the two AFP-V0-191 tests in `golang/unobserved_test.go` and the Go case of `TestSeamWidensRatherThanNarrowingOnUnknownInput` (a new unindexed file is written to disk), and the two abstention rows of `TestUseCaseHostileChangeConsequence` (a directory left with no package); the PR #114 replay and a one-file deletion replay in build-log entry `2026-11-06-selection-audit` |
| AFP-V0-2950 | `comparisonOnlyLocators`, `boundedJoin`, `boundedJoinArgument`, `boundedJoinConsumed`, `boundedRead` and `literalComparison` in `internal/liveverify/affected/golang/locatorproof.go` and the identical `internal/gateselect/locatorproof.go`; their calls in `pathTokens` (`golang.go`) and `scanSource` (`gateselect/readers.go`) | `TestBoundedJoinLocatorIsNoRead_AFPV02950` in `internal/liveverify/affected/golang/locator_selection_test.go` (a join read through `os.ReadFile`, `os.Stat`, `os.ReadDir` or a bound variable is selected only by the path it names; returned, re-assigned, `Dir`-climbed, computed-join, `..`-join controls stay rule (d), and so do the review's `Dir`-widened joined path, a returned join, an `os.Open` join, a rebound joined variable and a joined path handed to a function); `TestUnprovenLocatorInitializerSelection_AFPV02950`, `TestLocatorInitializerAllowlist_AFPV02950` and `TestUnprovenInitializerParity_AFPV02950` cover environment, unknown-call, parameter and unknown-write roots; `TestBoundedJoinLocatorParity_AFPV02950` in `internal/gateselect/locator_parity_test.go` (both analyzers agree; cold and warm memo agree); counts in build logs `2026-11-06-unbounded-readers` and `2026-11-07-unbounded-readers-review-fix` |
| AFP-V0-2951 | `driverGoBuildOnlyCommands`, `goInvocation`, `goPattern` and `embedded` in `internal/liveverify/affected/driver_shell.go`; `buildPaths` in `driver.go`; `Unit.BuildPathImports` (`unit.go`, `graphcache.go`, `graph.go`); `buildOnly` in `resolvePathImports` and `callerEdges` and the edge filter of `unboundedReaders` (`graph.go`); `traverseWhere` in `select.go` | `TestCommandLocatorReachesItsRunners_AFPV02951` in `internal/liveverify/affected/golang/locator_selection_test.go` (a real Makefile: `go run`, `go build` and its dependent target and a vet-and-run target are selected on an unrelated change through the command's runtime read; `go vet` and `go list` targets are not, and a vet target is still selected by an edit of what it vets); `TestRepositoryScriptsAreBoundedSources_V14283` (the five commands locate the root); counts in build log `2026-11-07-unbounded-readers-review-fix` |
| AFP-V0-2952 | Superseded by AFP-V0-2962; the implementation was removed in review fix 3, and its history is in build logs `2026-11-06-unbounded-readers`, `2026-11-07-unbounded-readers-review-fix` and `2026-11-07-unbounded-readers-review-fix-2` | `TestPrintedClimbKeepsRuleD_AFPV02962` and `TestPrintedClimbParity_AFPV02962` pin the replacement |
| AFP-V0-2953 | the source branch of `observe` (`internal/liveverify/affected/shell/shell.go`), which marks every source no literal or fresh directory resolves dynamic | `TestEnvironmentNamedSourceStaysDynamic_AFPV02953` in `internal/liveverify/affected/shell/shell_test.go` (five environment-named forms stay dynamic, and a test containing only `. "$ENVFILE"` is selected by an edit of the repository's `lib.sh`); the `envfile.sh` near miss of `TestFreshTemporaryDirectorySourceIsBounded_TSP_V0_004`; `TestRepositoryScriptsAreBoundedSources_V14283` in `internal/liveverify/affected/liverepo/unbounded_readers_v14283_repo_test.go`; `TestHeavyShEditKeepsShellReaders_V14170` |
| AFP-V0-2954 | `conflicting` in `resolver`, its assignment in `newResolver` and the count check of `base` (`internal/liveverify/affected/shell/shell.go`) | `TestSameValuedReassignmentResolves_AFPV02954` in `internal/liveverify/affected/shell/shell_test.go` (the dogfood-finish.sh form links; controls: differing values, `local`, `read`, `for`, `+=`); `TestReassignedVariableIsNotADirectoryForm_NSAV0008` (unchanged) |
| AFP-V0-2955 | `.corvint/shell-read-scopes.json`, `.corvint/unbounded-readers.json`, `unwrap_shell` in `script/heavy.sh` | `TestRepositoryScriptsAreBoundedSources_V14283` (heavy.sh dynamic only through its environment-named source, dogfood-finish.sh linked, qualify-tasks-basic_test.sh read-scoped, dogfood-cache_test.sh on the floor); `make unbounded-readers-check`; `make test-read-scopes-check`; `make selection-baseline-check`; the plans in build logs `2026-11-06-unbounded-readers` and `2026-11-07-unbounded-readers-review-fix` |
| AFP-V0-2956 | `feeds`, `flush` and the substitution stack of `script`, the `$(...)` and backtick branches of `word`, `scanShellOutput` and the `buildOnly` condition of `goInvocation` in `internal/liveverify/affected/driver_shell.go`; `scanBothOutput` in `internal/liveverify/affected/driver.go` | `TestBufferedListingProgramSelection_AFPV02956` and `TestDriverListOutputAllowlist_AFPV02956` cover buffered programs, unknown templates/options and certified path formats; `TestDriverListingOutputKeepsExecution_AFPV02956` in `internal/liveverify/affected/driver_shell_test.go` (the review's `go list ./lib \| xargs -I PKG go test PKG`, `\|&`, `cd`, `$(...)`, quoted `$(...)`, backticks, a while-read loop, a process substitution, piped `go vet`, a piped `sh -c` all give lib an execution edge; output to a file, `\|\|` and `&&` keep the build-only edge); `TestListingOutputReachesItsRunner_AFPV02956` in `internal/liveverify/affected/golang/locator_selection_test.go` (a real Makefile: the review's target, a backtick target and a while-read target are selected through lib's root locator on an unrelated change; a `go list > pkgs.txt` target is not); `TestBufferedListingOtherPackageSelection_AFPV02956` (cross-package buffered template and unknown option retain the driver for runtime configuration edits; all three certified formats preserve precision) |
| AFP-V0-2957 | `driverXargs`, the `xargs` branch of `command`, the replacement check and the `s.fed` condition of `simple`, `embedded`, the `fed` parameter of `goInvocation` and `makeInvocation` in `internal/liveverify/affected/driver_shell.go` | `TestDriverListingOutputKeepsExecution_AFPV02956` (xargs, `xargs -a`, `parallel` and `find -execdir` go runs import every owner; a fed `go vet` keeps the build-only class; a fed make call is computed); `TestDriverStdinProgramIsComputed_AFPV02958` (an interpreter xargs runs, an xargs replacement command word, `find -exec {}`, `parallel {}`); `TestDriverTruncatedWrapperOptions_AZU_V0_001` (`xargs -I` stays computed) |
| AFP-V0-2958 | `operand` and the `-s`, `-`, `-o`/`+o` and `+` branches of the interpreter loop in `simple` (`internal/liveverify/affected/driver_shell.go`) | `TestDriverStdinProgramIsComputed_AFPV02958` (`\| sh`, a heredoc-fed `bash`, `bash -s`; a named script, an inline `-c` program and `bash -eu script` stay uncomputed) |
| AFP-V0-2959 | Superseded by AFP-V0-2962; the implementation was removed in review fix 3, and its history is in build log `2026-11-07-unbounded-readers-review-fix-2` | `TestPrintedClimbKeepsRuleD_AFPV02962` (the commands `printed`, `streamed`, `raw` keep rule (d)) pins the replacement |
| AFP-V0-2960 | Superseded by AFP-V0-2962; the implementation was removed in review fix 3, and its history is in build log `2026-11-07-unbounded-readers-review-fix-2` | `TestImportedCaptureKeepsClimb_AFPV02962` and `TestCapturedStreamKeepsClimb_AFPV02962` pin the replacement |
| AFP-V0-2962 | rule (d) marks of `observeDirectory` and the literal loop of `pathTokens` (`internal/liveverify/affected/golang/golang.go`) and of `record`, `scanFile` and `scanSource` (`internal/gateselect/readers.go`), which hold no printed-text branch; `scanMemoEntry` (`internal/gateselect/scanmemo.go`), which carries no exemption state; both `outputproof.go` files removed | `TestImportedCaptureKeepsClimb_AFPV02962` in `internal/liveverify/affected/golang/text_literal_test.go` (the review's exact example: `tool` prints `"../config%s\n"`, its test calls the imported `capture.Read(main)`; `tool` keeps rule (d) with `locatesRoot` and an edit of `config.go` selects it); `TestPrintedTextReachesItsRunner_AFPV02962` (a make target that runs a printing command and opens what it printed is an unbounded reader on an edit of `config.go` and on an unrelated edit); `TestPrintedClimbKeepsRuleD_AFPV02962` and `TestCapturedStreamKeepsClimb_AFPV02962` (every earlier fixture keeps rule (d), the formerly exempt commands and `quiet` included); `TestImportedCaptureParity_AFPV02962`, `TestPrintedClimbParity_AFPV02962` and `TestCapturedStreamParity_AFPV02962` in `internal/gateselect/locator_parity_test.go` (both analyzers agree, cold and warm memo agree, and the selector's verdict for an edit of `config.go` runs `tool`); each new regression fails at `c083f6927`; counts in build log `2026-11-07-unbounded-readers-review-fix-3` |
| AFP-V0-2990 | the `codeRunners` class of `traverseWhere` and `testRunnersOf` (`internal/liveverify/affected/select.go`); their use in `unboundedReaders` (`graph.go`) | `TestRuleDReachesGoRunRunner_AFPV02990` (the review's exact `go run` example: an edit of `config.go` selects `runner` as `UNBOUNDED_READER` caused by `tool`) and `TestRuleDReachesGetwdRunner_AFPV02990` (round 3's `os.Getwd` example) in `internal/liveverify/affected/golang/binary_runner_selection_test.go`; both fail at `c80f5059c`; counts in build log `2026-11-07-binary-runners` |
| AFP-V0-2991 | `Unit.TestOnlyExecs` (`unit.go`, `graph.go`, `graphcache.go`); the source-first split of `literalExecs` and `applyBinaryExecs` (`golang/binaryexecs.go`); the test-only runtime edge of `applyRuntimeEdges` (`runtime_edges.go`); `codeRunners`, `testRunners` and `runnerOnly` (`graph.go`); the `runnerOnly` branch of `participants` (`select.go`) | `TestRuntimeUncertaintyFollowsExecutionEdges_AFPV02991` (a wrapper command, a code-running library and its importer and a test-only runner are reached; the test-only runner's importer and a non-locating command's runner are not); `TestExecsSplitCodeFromTestRuns_AFPV02991`; `TestDeclaredRuntimeEdgeSelectsTheSpec_AFP_V0_819` (unchanged); `TestBatchReplayDeclaredRuntimeReaders_V12941` (a documentation plan gains no TypeScript frontier); `viaEdges` in `measure_test.go` accepts a code-run hop |
| AFP-V0-2992 | `testlessReaderUsers` and `scopeExcludes` (`internal/liveverify/affected/readers.go`) | `TestRuntimeUncertaintyFollowsExecutionEdges_AFPV02991` (the runner of the test-less `reporter` is selected by an edit of `data/report.txt`); `TestTestlessReaderRunnersKeepReadScopes_AFPV02992` (a runner whose read scope excludes the path is not selected; one whose scope holds it is); `TestDeclaredReadScopesNarrowSpecAndRequirementsPlans_TSP_V0_900` (unchanged); `TestSealOnlyCEMDeltaStaysBounded_V13571` (a seal selects the runners of a CEM reader's dependent command) |
| AFP-V0-2993 | the `codeRunners` class of `traverseWhere`, which `traverse` and so `additiveTraverse` take; `execUsersOf` (`execs.go`) | `TestBuildReachWalksCodeRunners_AFPV02993` (a library change that rebuilds `tool` selects a code runner's importer and the runner of a command whose code runs `tool`; a test-only runner's importer is not selected); `TestSelectionOnTheLiveDirtyWorktree` and `TestAppmapOnlyChangeSelectsOnlyJustifiedUnboundedReaders_V1_0999` resolve every chain |
| AFP-V0-2994 | `internal/gateselect/runners.go` (`linkRunners`, `commandTargets`, `applyBinaryExecs`, `readBinaryExecs`, `runReach`); `command` in `scanFile`, `record` and `goPackage` (`readers.go`); the `execsErr` branch and `runReach` call of `unresolved`; the memo's `command` entry (`scanmemo.go`) | `TestGoRunRunnerParity_AFPV02990`, `TestGetwdRunnerParity_AFPV02990`, `TestExecutionEdgeParity_AFPV02992` (both analyzers agree, cold and warm memo agree, the verdict runs each runner), `TestBinaryExecsDeclarationWidens_AFPV02994` and `TestRunnerEdgesNeverNarrowerThanThePlanner_AFPV02994` in `internal/gateselect/binary_runner_parity_test.go`; `TestReachMatchesThePlannerGraph_V12727` (unchanged) |
| AFP-V0-2995 | `.corvint/unbounded-readers.json` | `make unbounded-readers-check`; `TestPrecisionReplay_AFPV09003`; the before and after plans in build log `2026-11-07-binary-runners` |
| AFP-V0-3140 | the code-run class in `reachedThrough` (`internal/liveverify/affected/additive.go`) | `TestAdditiveNarrowingFollowsCodeRuns_AFPV03140` in `internal/liveverify/affected/golang/additive_exec_test.go` (the review's case, by a `go run` literal and by a declared run: `harness` falls back naming `quiet`, `consumer` is selected); both cases fail at `ec11d63c3`; build log `2026-11-07-additive-code-runs` |
| AFP-V0-3141 | `reachedThrough` follows only the walk's classes; `execUsersOf` adds a test-only runner past the walk | `TestAdditiveNarrowingKeepsUnrunRecords_AFPV03141` (an additive change alone and a test-only run keep `NARROWED` and leave `consumer` out) |
| AFP-V0-3142 | `traversalEdges` and the class constants in `internal/liveverify/affected/select.go`; their use in `traverseWhere`, `reachedThrough` and `follows` | `TestReachedThroughCoversEveryTraversalClass_AFPV03142` in `internal/liveverify/affected/additive_classes_test.go` (one injected edge per listed class demotes the record; it fails for the code-run class when `reachedThrough` drops it) |
| AFP-V0-3143 | the `codeRunners` edges of `reach` (`internal/gateselect/readers.go`) and the code-runner start of `attributeNarrowed` (`internal/gateselect/select.go`) | `TestNarrowedRunnerFollowsTheChangedCommand_AFPV03143`, `TestNarrowedRunnerKeepsItsNarrowing_AFPV03143` and `TestNarrowedCommandKeepsItsRunners_AFPV03143` in `internal/gateselect/additive_runner_parity_test.go` (the structural verdict holds the planner's narrowed selection; the declared case and the narrowed command each fail without their mechanism); `TestReachMatchesThePlannerGraph_V12727` and `TestSelectStructuralHonorsAdditiveNarrowing_ADNV0006` (unchanged) |
| AFP-V0-3144 | the shortcut and `ownedExtensionless` in `internal/liveverify/affected/shell/computed.go` | `TestComputedTargetKeepsOwnedExtensionlessScripts_AFPV03144` in `internal/liveverify/affected/shell/computed_extensionless_test.go` (a loop over `script` and a file-relative value link `script/check`, its edit selects the test that runs it and not another script's, a cut list naming `check` is a dynamic source; `go` and `check.py` stay bounded, and fail when the shortcut is deleted); the before/after plans in build log `2026-11-07-unbrd-fix6` |
| AFP-V0-3146 | `named` and `truncated` in `internal/liveverify/affected/shell/computed.go`; the `computed` closure of `observe` (`internal/liveverify/affected/shell/shell.go`) | `TestPerVariableBoundKeepsTheCallerSelected_AFPV03146` in `internal/liveverify/affected/shell/computed_bounds_test.go` (the review's reproducer: a 17-word loop running `"$dir/check"` beside a `script/check` that sources `"$ENVFILE"` is `shell:dynamic-source`, and edits of `config/settings.env` and of `script/check` select the wrapper test; it fails at `aa16cbf1a`); the 16-value control in `TestEveryExpansionBoundIsACut_AFPV03147` |
| AFP-V0-3147 | `truncated` at the depth bounds of `braced` and `named` in `computed.go`; `commandStrings` and its use in `observe` (`shell.go`) | `TestEveryExpansionBoundIsACut_AFPV03147` in `computed_bounds_test.go` (17 plain and braced assignments, a five-name chain, a five-deep default, a five-deep `:+` alternative and a 17-valued `sh -c "$cmd"` each make the test `shell:dynamic-source`, and each fails at `aa16cbf1a`; an environment-input directory stays bounded, and a 16-value loop links `script/check` with no unbounded witness); build log `2026-11-07-unbrd-fix7` |
| AFP-V0-3148 | the distinct-value `add` of `variableValues` in `computed.go` | `TestRepeatedValuesCountOnce_AFPV03148` in `computed_bounds_test.go` (six loops over the same three words link `script/check` with no unbounded witness; it fails when `add` keeps duplicates); `script/gen-spec-requirements_test.sh`, whose `mode` repeats 6 distinct flags across 7 loops, stays bounded in build log `2026-11-07-unbrd-fix7` |
| AFP-V0-3149 | `unrolled`, `unrollSeed`, `selfReference`, `topLevel` and their use in `named` (`computed.go`) | `TestComposedSelfReferencesKeepSelection_AFPV03149` in `computed_bounds_test.go` (default/alternative, unknown-transform, prefix-directory, opaque-prefix and unknown-prefix suffix selection, composed-default and working-directory execution edges); `TestSelfReferenceUnrollsOnceWhenNoValueIsLiteral_AFPV03149` in `computed_bounds_test.go` (`b="$PWD/$b"`, `dir=${dir:-script}` and two unrolled names in one chain stay bounded, the second linking `script/check`; a single unrolling keeps the `script/run.sh` edge and the constructed name's frontier; `x="../$x"`, `${y:-abc$x}` and a two-name cycle are `shell:dynamic-source`; the bounded cases fail without `unrolled`); `TestRepositoryScriptsAreBoundedSources_V14283`, `TestRepositoryInboundCallers_AZU_V0_8901` and `TestDeclaredReadScopesNarrowSpecAndRequirementsPlans_TSP_V0_900` (unchanged) keep the dogfood wrappers bounded |
| AFP-V0-3145 | `openTest` and `testLeaders` in `internal/liveverify/affected/shell/lex.go` | `TestConditionalOpensOnlyInCommandPosition_AFPV03145` in `internal/liveverify/affected/shell/conditional_position_test.go` (an argument `[[` before `&&`, `||` or `\|` keeps the next source; the test after every leader keeps its operators, and fails without the leaders); `TestCasePatternsAndConditionalsAreNotCommands_NSAV0008_NSAV0009` (unchanged) |

| AFP-V0-2700 | `RequireLiveTier`, `liveTierSkipped`, `LiveTierSkipEnv` in `internal/testsupport/livetier.go`; `liveTier` in `livetier_default.go` and `livetier_live.go`; the `RequireLiveTier` calls in 25 tests of `internal/liveverify/affected`, `internal/companionrelease` and `cmd/corvint` | `TestRequireLiveTierRunsUnlessThePRShardSkips_AFPV02700` and the fault-injection `TestBrokenLiveTestFailsAnOrdinaryRun_AFPV02700` in `internal/testsupport/livetier_test.go` (with and without `-tags live`); before/after package seconds in build-log entry `2026-11-06-ci-speed` |
| AFP-V0-2701 | `LiveTests`, `rootModuleSource`, `liveTestsInFile` in `.github/cishards/live.go`; `tools/live-test-run/main.go`; the `live-test` target in `Makefile`; `live-test` in `EXTRA_TARGETS` of `script/batch-precheck.sh` | `TestLiveTestsInFileFindsMarkedTopLevelTests_AFPV02701`, `TestRootModuleSourceMatchesGoTestReach_AFPV02701` (including a module-root file) in `.github/cishards/live_test.go`; the `make -s live-test` assertion in `script/batch-precheck_test.sh`; `TestArgvRunsOnlyTheLiveTestsWithTheTag_AFPV02701`, `TestRunExecutesEachLivePackage_AFPV02701` in `tools/live-test-run/main_test.go` |
| AFP-V0-2702 | `CORVINT_SKIP_LIVE_TIER` in the `go-product-shard` Go test step, the `go-live` job and the `go-product` needs in `.github/workflows/ci.yml` | `TestRepositoryLiveTierIsExcludedFromPRShards_AFPV02702` in `.github/cishards/live_test.go`; the workflow diff; an observed merge-queue run is pending the owner's ci-control-plane review |
| AFP-V0-2720 | `.github/forward-rows/github-guard.sh` (the input list and the `-z` diff); the guard call, `githubInputs` and the reason in `.github/forward-rows/narrow.sh` and `narrow.jq` | `TestAFPV02720GuardNamesOnlyTheNarrowingInputs_AFPV02720` in `tools/ci-forward-row/github_guard_test.go`; the `PR-owned github edit stays full` and `an unreadable range stays full` cases of `TestAFPV0098SupersetGuardSidecar`; the `.github/` cases of `TestAFPV0731MergeQueueSelection`; replay of PR #120 (run 42294716102) and PR #111 (run 42233489680) in build-log entry `2026-11-06-selgh` |
| AFP-V0-2721 | `section` and the `jobs` list in `.github/forward-rows/github-guard.sh` | `TestAFPV02721GuardComparesTheNarrowingJobsOfCIYML_AFPV02721` (every narrowing job, the top-level text, a moved key, a deleted file, an anchor; another job's edit, a new job and a deleted job narrow) |
| AFP-V0-2722 | the real-git harness `guardRepo` in `tools/ci-forward-row/github_guard_test.go` | `TestAFPV02720NarrowShFaultInjection_AFPV02720` in `tools/ci-forward-row/narrowing_sized_test.go` (narrow.sh, the confine wrapper and the selection step each FULL; an unrelated workflow, ci-cadence data, another job and code-only each NARROWED) |
| AFP-V0-2723 | `Size`, `SizeFrom`, `PredictedWallMs`, `MinNarrowedShards`, `DefaultWallBudgetMs` in `.github/cishards/size.go`; `--size-budget-ms` and `--min-shards` in `.github/cishards/cmd/main.go`; `size.go` in `profileNames` | `TestAFPV02723SizeIsTheFewestShardsWithinTheBudget_AFPV02723`, `TestAFPV02723UnitsAboveTheBudgetWidenTheBound_AFPV02723`, `TestAFPV02723SizeRefusesOrKeepsTheMaximumWhenItCannotPrice_AFPV02723` in `.github/cishards/size_test.go`; `TestAFPIsolatedBuildIgnoresModuleRedirection` (the isolated build carries `size.go`); the PR #106, #111 and #120 sizings in build-log entry `2026-11-06-selgh` |
| AFP-V0-2724 | the `shard-plan` job, the `go-product-shard` matrix and `needs`, the workflow-level pins, the `SHARDS` of `go-product` and `ci-narrowed-tree-record` in `.github/workflows/ci.yml`; `.github/forward-rows/shard-plan.sh` | `TestAFPV02724ShardPlanSizesTheMatrix_AFPV02724` and `TestAFPV02724ShardPlanOverlapsDocsPlan_AFPV02724` (the plan job needs only `narrowing-verdict`, and every reader of its outputs skips or ignores them on DOCS and REUSE) in `tools/ci-forward-row/narrowing_sized_test.go`; `TestAFPV0097WorkflowBindings`, `TestAFPV0591CoverageGuard`, `TestCINV0011ToolsBuildFromComparedMain` and `TestCINV0010PinLagRefusesNarrowing` (`pinlag_test.go`), `TestAFPV0734NarrowedRecordJob` and `TestAFPV0024WorkflowShardCountsAgree` (`tools/ci-reuse-plan`) on the workflow text; an observed sized pull-request run is pending the owner's ci-control-plane review and a `CORVINT_PR_TOOL_SOURCE` that carries `shard-plan.sh` |
| AFP-V0-2725 | `$counts`, `$m` and `$no` in `.github/forward-rows/row.jq`; `narrowedRecordOf`, `recordedNarrowed` and `recordShards` in `tools/ci-reuse-plan/main.go`; the REUSE check of the docs-plan reuse step in `ci.yml` | `TestAFPV02725RowsAcceptTheSelectionRunsShardCount_AFPV02725` in `tools/ci-forward-row/narrowing_sized_test.go`; the sized cases of `TestAFPV0734ReusesANarrowedPullRequestRunOfTheSameRange` in `tools/ci-reuse-plan/main_test.go` |
| AFP-V0-2726 | the `size.go` copy in `.github/workflows/linecov-index.yml`; the go-static `-run` pattern in `.github/workflows/ci.yml` | `TestIsolatedHelperBuildsCopyWhatTheyNeed_AFPV02726` in `.github/cishards/isolated_copies_test.go` (it fails with `partition.go embeds size.go` and the isolated vet error when `size.go` is dropped from the linecov copy list) |
| AFP-V0-2790 | `PlanLayers`, `ParseLayerInputs`, `ScanLayerPackages` in `.github/cishards/layers.go`; `.github/cishards/layerplan/main.go` | `TestPlanLayers_AFPV02790`, `TestParseLayerInputsRefuses_AFPV02790` in `.github/cishards/layers_test.go`; `TestLayerDriftLive_AFPV02792` (a docs-area path of this repository selects docs and release and skips shared, analyzers and tests) |
| AFP-V0-2791 | the `layers` and `layers-record` steps, `LAYER_MODE` and the layer block of the tests step, the `layers` output of `go-product-shard`, and the `layers` clause of `ci-tested-tree-record` in `.github/workflows/ci.yml` | `LayerWorkflowMarkers` checked by `TestLayerDrift_AFPV02792` and `TestLayerDriftLive_AFPV02792`; the workflow's pinned tests in `tools/ci-forward-row` and `tools/ci-reuse-plan`; a recorded pull-request run touching only docs-area packages is `NOT_OBSERVED` |
| AFP-V0-2792 | `LayerDrift` and `LayerWorkflowMarkers` in `.github/cishards/layers.go`; the go-static `-run` pattern in `.github/workflows/ci.yml` | `TestLayerDrift_AFPV02792` (one case per failure) and `TestLayerDriftLive_AFPV02792` in `.github/cishards/layers_test.go` |
| AFP-V0-2793 | `WriteLayerSummary` in `.github/cishards/layers.go`; the summary lines of the `layers` step in `.github/workflows/ci.yml` | `TestLayerSummary_AFPV02793` in `.github/cishards/layers_test.go`; hosted run `NOT_OBSERVED` |
| AFP-V0-9009 | `inboundRuntimeSiteFile`, `ownedTest` and their calls in `inboundRuntimeSite` (`internal/liveverify/affected/inbound_runtime.go`) | `TestLinelessInboundRuntimeSite_AFP_V0_9009` (declared directory edge selects the caller and closes the entry; the undeclared fault injection keeps it unknown) `TestInboundRuntimeSiteFile_AFP_V0_9009` and `TestInboundRuntimeSiteAmbiguity_AFP_V0_9009` in `internal/liveverify/affected/inbound_runtime_test.go`; `TestDeclaredInboundRuntime_AZU_V0_8902`; the before/after repro in build-log entry `2026-11-07-selmin` |
| AFP-V0-9010 | `packageHeader`, `readHeaderFile`, `platformFree`, `testSummary` and `Source` in `ImportSetRecords` (`internal/liveverify/affected/golang/importsets.go`); `goListFile.unproven` and `goListFile.proven`, the `confinedCommand` check of `goListScanFile` and the `observesSource` pass of `goListUnits` (`golang/importgraph.go`) and the allowlist `observesSource`, `inertImports`, `classifiedImports`, `allowedDirectives`, `observingMethods`, `confinedCommand` and `ownTestdata` (`golang/sourcereaders.go`), and `commandDirectoryProven` (`golang/commanddirectories.go`); `ImportSetChanges.Source`, `Graph.SourcePath`, `unknownImportSets` and the `ImportGraphReadsFiles` case of `importGraphReadersOf` (`internal/liveverify/affected/importgraph.go`); `Unit.ImportGraphReadsFiles` in `unit.go`, `graph.go` and `graphcache.go` | `TestTestFileImportEdges_AFP_V0_9010` in `internal/liveverify/affected/golang/importsets_tests_test.go` (kept sets change no import set and select no proven reader, but a new kept-set file or a test body edit still selects the unproven `-json` reader wide; added import, role move, shrink, constraint, platform name, foreign clause, embed, cgo and test-only directory each still change it and select guard, slice and wide); `TestFoldedTestFilesKeepUnprovenReaders_AFP_V0_9010` (a duplicate-import test file added, or a test file renamed, selects the unproven file-name reader names and not the proven guard; dropping `Source` loses it; an added import selects both); `TestPackageDocReaderSelected_AFP_V0_9010` (a package comment edit selects the computed-target `{{.Doc}}` reader with chain lib, docs and not guard; dropping `Source` loses it); `TestUnknownReaderFallsBackToRun_AFP_V0_9010` (34 channels each make a proven reader unproven and selected by a body-only edit, among them an `os.Symlink` into testdata, an aliased `exec.Command` and `exec.CommandContext`, a function value of `exec.Command`, an `exec.ExitError` type, a package-level command, an `Args` index swap, a command passed to `json.Unmarshal`, and the unclassified `net/http/cgi` import, `reflect.ValueOf`, an unknown `//go:` directive, `t.Chdir` and a computed `t.Setenv`; an own-testdata read, an environment read and a confined command with literal `Env`, `Dir`, `Stderr`, `ProcessState` and `reflect.DeepEqual` stay proven and unselected); `TestReaderEnvironmentIdentity_AFP_V0_9010` (custom and shadowed receivers and an unknown environment producer retain folded-test-addition selection; standard, aliased and literal controls); `TestReaderBuiltinIdentity_AFP_V0_9010` (package/local append, argument append, shadowed conversion and unknown environment retain folded-test-addition selection; builtin control); `TestCallerFilenameProvenance_AFP_V0_9010` (line/block/column directives and unknown filename transform retain remapped-target import selection; physical filename control) |
| AFP-V0-9010 | Same implementation as the preceding AFP-V0-9010 row | `TestCommandDirectoryFallsBack_AFP_V0_9010` (computed byte directory and unknown origins retain import and body selection; derived root and fresh temporary directory controls); `TestUnknownDirectoryListingIsNotExecution_AFP_V0_9010` (computed directory, Git stdout and unknown origins retain import/body reads without a false execution edge; unknown command methods and escapes retain that edge); `TestExistingTestdataSymlinkFallsBack_AFP_V0_9010` (existing directory, root and file symlinks retain body selection); `TestTestdataUnknownEntryFailsClosed_AFP_V0_9010` (regular-file control, unknown filesystem modes and lookup error); `TestFilesystemMutatorsObserveSource_AFP_V0_9010` (filesystem mutators and unknown members fail closed as calls and values); `TestMutatorSeesFoldedTestFileAddition_AFP_V0_9010` (computed-path mutator errors and an unknown operation retain selection on a kept-import test addition, with import-only and dropped-Source controls); `TestSourcePath_AFP_V0_9010` (`.go`, testdata `.go`, `.s`, `.syso`, `.c` and embedded-file paths give the Source, a README or a non-embedded text file none; an assembly file selects the unproven reader wide and a README does not); `TestImportSetRecordsCompareHeaders_AFPV02202`; the file-set reader case of `TestBuildRejectsUnitsThatBreakTheSeamContract` in `internal/liveverify/affected/affected_test.go` |
| AFP-V0-9011 | `SelectAt`, `SelectBetween` in `internal/liveverify/affected/languages/select.go`; their calls in `affectedTestRows` (`cmd/corvint/prove.go`), `FlowImpactAt` (`internal/appflows/impact.go`), `Compile` (`internal/delta/compile.go`); the `ImportSetChangesAt` call in `compileSnapshotAffected` (`cmd/corvint/affected.go`) | `TestSelectAtComparesImportSets_AFP_V0_9011` (real Git base: body edit drops the reader, import edit keeps it, no base falls back) and `TestSelectBetweenComparesImportSets_AFP_V0_9011` in `internal/liveverify/affected/languages/select_test.go` |
| AFP-V0-9600 | `internal/closureguard` (`network_test.go`, `candidates_test.go`, `companion_test.go`, `ledgers_test.go`, `proctrace_test.go`); the moved guards' former homes in `cmd/corvint`, `cmd/corvint-test`, `cmd/corvint-analyzer-rust`, `cmd/corvint-analyzer-shader`, `cmd/corvint-analyzer-structured-data`, `internal/analyzerpython`, `internal/analyzerstructured`, `internal/console`, `internal/contextindex`, `internal/proctrace` and `internal/swiftimpact` | `TestClosureGuardIsProvenImportGraphReader_AFPV09600` in `internal/liveverify/affected/golang/closureguard_repo_test.go` (the real package is bounded and every test a proven reader); `TestClosureGuardShapeIsProven_AFP_V0_9600` in `internal/liveverify/affected/golang/importreader_closureguard_test.go` (distinct roots per test are proven, unselected by a body edit and selected by an import-set change; an empty `GOFLAGS=` reset carried by every literal `.Env` assignment stays proven, while a non-empty literal, a dynamic value, an empty reset outside an `.Env` assignment, a later `.Env` reassignment that drops the reset, a second guard without it, an `.Env` assigned from a variable, `t.Setenv("GOFLAGS", "")` and a `Setenv` of a computed name are unproven; a `..` root is unbounded; a shared root name, a reused root and an `exec.ExitError` stay unproven); before/after body-edit plan in build-log entry `2026-11-08-v1-5071-proven-golist-readers` |
| AFP-V0-3260 | the `shard-plan` job's `if:`, `pin-main` and plan steps in `.github/workflows/ci.yml`; the gate choice in `.github/forward-rows/shard-plan.sh`; `$qcounts` and `$no` in `.github/forward-rows/row.jq` | `TestAFPV03260ShardPlanSizesMergeQueueEntries_AFPV03260` and the sized queue cases of `TestAFPV02725RowsAcceptTheSelectionRunsShardCount_AFPV02725` in `tools/ci-forward-row/narrowing_sized_test.go`; `TestCINV0011ToolsBuildFromComparedMain` (the plan and shard `pin-main` bodies are equal and the plan runs for both events) and `TestAFPV0540PullRequestParallelismBinding`; an observed sized queue run is pending merge |
| AFP-V0-9320, AFP-V0-9321 | `.corvint/test-selection.json` using the existing must-run planner | `TestAffectedDigestChangeKeepsFrozenProfiles_AFPV09320` in `cmd/corvint/affected_core_freeze_test.go`; pinned base probe in `../build-log/2026-11-08-swgold.md` |
| AFP-V0-9730 | `selfBinaryStaleRefusal` and `judgeBeforePlanning` in `cmd/corvint/self_binary.go`; `degradeStaleAffected` and `--accept-stale-binary` in `cmd/corvint/affected.go`; `runAffectedByPath` in `cmd/corvint/affected_by_path.go`; the stale check and `--accept-stale-binary` in `runTest` and `parseTestOptions` (`cmd/corvint/test.go`); the opt-in in `tools/selection-baseline/main.go` and `tools/affected-edit-oracle/main.go` | `TestStaleBinaryRefusesThePlanUnlessAccepted_AFPV09730` in `cmd/corvint/self_binary_refusal_test.go` (every form refused with the code and fix line, stdout empty, accepted plan degraded, unverified not refused, repeated flag refused; it fails on the exit-0 behaviour); `TestStaleBinaryIsRefusedBeforePlanning_AFPV09730` (refused with no graph built, and another refusal still wins); the accepted forms in `TestSelfBinaryStaleIsReportedByAffectedAndTest`, `TestStaleBinaryNoticeReachesEveryAffectedForm_ACXV0750`, `TestStaleBinaryNoticeOncePerInvocation_ACXV0751`, `TestAffectedStaleBinaryMergedStreamStillParses`, `TestAFPV0825StaleCheckReusesThePlanHEAD`; `make capabilities-check` |
| AFP-V0-9731 | the `testFileCount` member of `affectedCompactSelection` (`cmd/corvint/affected_compact.go`) and `affectedByPathUnit` (`cmd/corvint/affected_by_path.go`); the `test-files=` word in `renderAffectedText` and `renderAffectedByPathText` | `TestAffectedTestCountsMatchGoTestList_AFPV09731` in `cmd/corvint/affected_test_file_counts_test.go` (go test -list parity, both counts in the compact, text and by-path forms, unchanged full plan); `TestCoreVerbsEmitTheFrozenProfiles/affected_committed_range` with the regenerated golden |
| AFP-V0-9732 | `gateselect.PlannedRunSet` through `testPlanRunSet` in `cmd/corvint/test.go` (AFP-V0-2402, unchanged) | `TestV14361RangeAffectedAndTestSelectTheSameGoPackages_AFPV09732` in `cmd/corvint/selection_agreement_replay_test.go` (100 Go packages on both sides, NARROWED; skipped where the commits are absent; in CI it runs only in the `go-product-shard` job, `fetch-depth: 0`, when `cmd/corvint` is in the shard's run set); `TestAFPV02402RunSetIsThePlanGoSelection`; the CLI replay in `../build-log/2026-11-09-seldis.md` |
| AFP-V0-11033 | `parseAcceptStaleBinary` in `cmd/corvint/affected.go`; `staleBinaryGate` in `cmd/corvint/self_binary.go`; its calls and the flag in `parseAffectedJobsOptions` and `runAffectedJobs` (`cmd/corvint/affected_jobs.go`) and `parseAffectedAuditOptions` and `runAffectedAudit` (`cmd/corvint/affected_audit.go`); the `Degradations` and `DegradationDetails` members of `jobinputs.Plan` (`internal/jobinputs/jobinputs.go`) and `affectedAuditReport` | `TestStaleBinaryRefusesThePlanUnlessAccepted_AFPV09730` in `cmd/corvint/self_binary_refusal_test.go`, the `jobs` and `audit` forms (refused on separate and merged streams with the subcommand's `go run` recovery, accepted documents carry the members with the stderr line exactly when the streams differ, repeated flag refused; it fails on the exit-0 and exit-3 documents); `TestAffectedJobsCLI`; `TestAffectedAuditReplaysChangesAgainstOutcomes_AFPV0445`; `TestAffectedAuditMissingObservationIsUnknown_AFPV0447`; the V1-5012 `producer` member in `runAffectedAudit`: `TestAffectedAuditNamesItsPlanningBinary_V15012` in `cmd/corvint/affected_audit_producer_test.go` (fresh, accepted-stale and unstamped binaries name HEAD, the older commit and `unknown`; it fails without the member); `make capabilities-check` |
| AFP-V0-11134 | `partialGraph` in `internal/gateselect/partialgraph.go`; its field on `repositoryIndex` (`readers.go`) and its uses in `recordAdditionAllows` (`recordadditions.go`), `attributeLines` (`select.go`) and `SelectQualifiedIndexed` (`qualified.go`) | `TestPartialGraphObservedOncePerIndex_AFPV011134` (one kept build per index and root, a failed build retried, another root fresh, a nil memo building every time); the build count added to `TestAddedRecordEntryBothSelectors_AFPV3423` (the qualified selector builds once; it fails with 2 builds without the share) |
| AFP-V0-9987 | `affectedFlatSelected` and the `SelectedFlat` member of `affectedCompactReceipt` (`cmd/corvint/affected_flat.go`, `cmd/corvint/affected_compact.go`); `UnresolvedPackages` in `summarizeAffectedPlan` (`cmd/corvint/affected_summary.go`) | `TestAffectedSelectedFlatAndUnresolvedCount_AFPV09987` and `TestAffectedNewMembersNeverChangeSelection_AFPV09987` in `cmd/corvint/affected_flat_test.go`; core-freeze goldens `affected-committed-range.json` and `affected-worktree.json` regenerated for these two members only |
| AFP-V0-9988 | `affectedCompactWitness`, `compactWitness` (`cmd/corvint/affected_compact.go`) and `affected.Witness.MarshalJSON` (`internal/liveverify/affected/select.go`), unchanged; `--json` in `parseAffectedOptions` (`cmd/corvint/affected.go`) and `affectedHelp` (`cmd/corvint/help.go`) | `TestAffectedWitnessOneShapeAcrossModes_AFPV09988` and `TestAffectedJSONFlagIsTheDefaultJSON_AFPV09988` in `cmd/corvint/affected_flat_test.go`; `make capabilities-check` |
| AFP-V0-9989 | `--head` in `parseAffectedOptions` and `affectedHeadOptionRefusal` (`cmd/corvint/affected_head.go`); `materializeAffectedHead` (`cmd/corvint/affected_head.go`) | `TestAffectedHeadPlansTheCommitPairFromGitObjects_AFPV09989` and `TestAffectedHeadRefusesInputsOutsideGitObjects_AFPV09989` in `cmd/corvint/affected_head_test.go`; before/after counts in `../build-log/2026-11-11-affux.md` |
| AFP-V0-9322 | Existing affected provider, advice and must-run slice preservation | `TestAffectedDigestChangeKeepsFrozenProfiles_AFPV09320` and `TestAffectedFrozenProfilesGuardFailureModes_AFPV09322`; generated lane verify plan in the same build-log entry |
| AFP-V0-3660, AFP-V0-3661, AFP-V0-3662, AFP-V0-3663 | `locationSourceUses`, `locationSources`, `locationSourceReason`, `redeclaresBuiltin`, `execCommandLocal` and `commandEnvironmentEntry` in `internal/gateselect/locationsources.go` and its copy in `internal/liveverify/affected/golang/locationsources.go`; `scanFile` and `record` in `internal/gateselect/readers.go`; `observeDirectory` in `internal/liveverify/affected/golang/golang.go`; `dependentModule` scanning in `nested.go`; the `Sources` member of the scan memo (`scanmemo.go`) | `TestLocationSourceReads_AFPV03660` in `internal/gateselect/locationsources_test.go` (each V1-3999 fixture read, fix round 1's `childenv`, `envstruct`, `absdir`, `shadowedlen`, `renamedentry`, `openname` and `literalwalk` and fix round 2's `selfassign` and `environpwd` and the review's `cmdenviron` included, is held in the gate index cold and warm and in the planner, the helper's dependent too, and the controls stay bounded); `TestLocationSourceUses_AFPV03661` (each safe and unsafe use, every fix round 1 and fix round 2 repro shape); `TestLocationReexportHeld_AFPV03661` in `internal/liveverify/affected/golang/locationsources_reexport_test.go` (a re-exported entry of a self-reassigned value and an entry of a command's `Environ()` are held and a body-only edit selects them; the raw value, a copy and the length of `Environ()` are not held); `TestLocationSourceUnseenCalls_AFPV03660` (linkname, cgo, package-level `len` and `append`); `TestLocationSourceReadKinds_AFPV03660`; the before and after counts, the selection baseline and one mutation per rule in `../build-log/2026-11-11-nomiss.md` |
| AFP-V0-3664 | `commandDirectory` and `execCommandLocal` in `locationsources.go`; `contingentRead` and `applyContingentReads` in `internal/liveverify/affected/golang/importgraph.go`; the call order in `UnitsSource` | `TestClosureGuardIsProvenImportGraphReader_AFPV09600` (the proven repository guards stay bounded); `TestClosureGuardShapeIsProven_AFP_V0_9600` (every unproven listing variant is held and a body-only edit selects it); the `execdir` case of `TestLocationSourceReads_AFPV03660`; the `command ...` cases of `TestLocationSourceUses_AFPV03661` (`Path` written, passed, returned, stored, `Dir` read back, `Environ` read) |
| AFP-V0-3665 | `../build-log/2026-11-11-nomiss.md` (closed-world table) | review of the residual list; no test |
| AFP-V0-2830 | `.github/shell-tests/run.sh` (the `pr-base.sh` proof before planning) | `test_AFPV02830_pull_request_plans_from_the_proven_first_parent`, `test_AFPV02830_unproven_first_parent_runs_every_step` in `.github/shell-tests/trusted_selection_test.py`; hosted run `NOT_OBSERVED` |
| AFP-V0-2831 | the `Select web-flows consumer` step of `ci.yml` | `.github/web-flows/plan_base_test.py` (proven parent, refused proof requires the consumer, merge queue keeps its base, bindings); hosted run `NOT_OBSERVED` |
| AFP-V0-9951 | `scanOwned` in `internal/liveverify/affected/typescript/typescript.go` | `TestAFPV09951PooledScansAreTheSerialScans` |
| AFP-V0-9952 | `Graph.Partial`, `Graph.observed` and `ErrNotObserved` (`internal/liveverify/affected/graph.go`); `(*Index).ReuseObservation` and `derive` (`internal/gateselect/partialgraph.go`); `reusesPlanObservation` (`cmd/corvint/test.go`) | `TestAFPV09952PartialGraphFromAnObservationIsTheFreshOne` (fresh and restored graphs, read-scope trees), `TestAFPV09952PartialRefusesWhatItDidNotObserve`, `TestPartialGraphFromThePlanObservation_AFPV09952` (no build, another root and no offer build fresh), `TestOnlyCachedLocalPlansReuseTheirObservation_AFPV09952`, `TestAFPV09952AffectedCachedPlanMatchesUncached` |
| AFP-V0-9953 | `affectedTestCounts` and `selectedTestCount` in `cmd/corvint/affected_test_counts.go` | `TestAffectedCountsBesideEachOther_AFPV09953` |
| AFP-V0-9954 | `observeAhead`, `observedAhead` and `observeDisk` in `internal/liveverify/affected/graph.go` | `TestAFPV09954ObservationsBesideEachOtherBuildTheSameGraph`, `TestAFPV09954FirstFailureInPluginOrderAndNoObservationOutlivesTheBuild` |

## Rollback

For AFP-V0-9951 to AFP-V0-9954, revert their commit: drop `ReuseObservation` with its two calls, `Graph.Partial` and `derive`, and
restore the serial loops. No plan, cache entry or receipt changes.

For AFP-V0-11134, delete `internal/gateselect/partialgraph.go`, the `partial` field of
`repositoryIndex` and the build count in `TestAddedRecordEntryBothSelectors_AFPV3423`, and call
`affected.BuildPartial(ctx, root, golang.New())` again in `recordAdditionAllows` and
`SelectQualifiedIndexed`. No selection, cache or receipt changes.

For AFP-V0-9987 to AFP-V0-9989, revert the lane affux commits: drop `selectedFlat` and
`summary.unresolvedPackages` and restore the two core-freeze goldens, delete `--json` and `--head`
with their help and catalog rows. No selection, cache or stored-receipt migration is involved;
readers fall back to `plan.selected[].unitId` and `.witness.kind` and to a scratch clone for a
historical replay.

For AFP-V0-3660 to AFP-V0-3665, delete `locationsources.go` and its test from both packages,
the `sources` field and its marking in `internal/gateselect` (`readers.go`, `scanmemo.go`), the
location-source block of `observeDirectory`, the nested-module check, `contingentRead` and
`applyContingentReads`, and move `goListUnits` back into `applyBinaryExecs`; remove the V1-3999 entries from `.corvint/unbounded-readers.json`. The
fixture changes of the AFP-V0-2240 to AFP-V0-2242, AFP-V0-506, AFP-V0-072, AFP-V0-810 and
AFP-V0-9010 tests, and fix round 1's AFP-V0-2240, AFP-V0-2242, AFP-V0-2203 and AFP-V0-506 walk
fixtures, may stay: they root the same reads at values that are no location source. Fix round 1's
flip of the unproven `TestClosureGuardShapeIsProven_AFP_V0_9600` rows goes back with
`applyContingentReads`.

For AFP-V0-3600 to AFP-V0-3602, revert the lane compsite commits: the evaluated target keeps
the AFP-V0-3122 hedge again, the six Go assignments mark `shell:assignment` again and `node --test`
is again an inline interpreter option. No unit field, wire member or cache profile changes.

For AFP-V0-10329, remove `exercisingUnits`, `fixtureTest` and
`TestRepositoryOwnerRowsNameExercisingTests_AFPV010329`; the owner rows that name their exercising
tests stay valid and keep selecting them under AFP-V0-2482.

For AFP-V0-3350 to AFP-V0-3352, revert the test-scoped fields, collector, reader selection
and resolved-index additions together. Retain the cache-profile bump or clear derived
cache entries before reusing an older observer; reverting restores the known under-selection.

For AFP-V0-3360 to AFP-V0-3364, first remove the two new read-scope entries and restore their
unbounded-ratchet entries, then restore the original filesystem-root opener. Reverting the
opener while retaining the declarations would reintroduce confinement failures. No wire or
stored-receipt migration is involved.
Restore the reporter to the writer's callers to roll back AFP-V0-3364; this widens selection.

For AFP-V0-3420 through AFP-V0-3425, remove the record-entry read-scope declaration
to restore conservative readers immediately; then remove the addition-only guards and
status observation. Do not remove the record-reader ratchet.

For AFP-V0-3330 through AFP-V0-3334, remove the optional `localReads` members
before restoring the legacy shell adapter and reader rules; restore the Go
metadata and shell wildcard token behavior. No persistent format migration is
required. Missing or invalid declarations keep broad selection/uncertainty.

For AFP-V0-9628, reverting the redesign restores the unsound round-1 occurrence counter and
its four round-2 regressions. Prefer disabling narrowing while preserving parsed-reference and
here-doc safeguards if a rollback is needed; do not advertise the earlier narrowing as qualified.

For AFP-V0-9320 to AFP-V0-9322, revert the must-run declaration and its regression together;
this restores the prior selection policy and loses the explicit digest guard. No encoding,
golden or cache migration is needed.

For AFP-V0-9400..9402, revert the avdrv scanner, builder and driver-dependent traversal
changes together. No persisted wire migration or declaration rewrite is required. Reversion
restores the known wrapper-heredoc and literal enumerator selection gaps; keep those cases
UNKNOWN or run the full affected scope until a replacement passes integration verification.

Revert the lane's commits for the requirement and delete its row here. For AFP-V0-9009, cut the
site at its first `:` again. For AFP-V0-9010, make `packageHeader` add every test file's own
line, so every test-file header change counts again; keep `ImportSetChanges.Source`, `observesSource`
and `Unit.ImportGraphReadsFiles`, which only add selections. For AFP-V0-9011, call `affected.Select`
directly in the four callers: they fall back to the unknown comparison, which drops no reader. For AFP-V0-9600,
move each `internal/closureguard` test back to its former package (or keep the package): either way
the guards keep their assertions, and the former homes only add selections. For AFP-V0-2720 to
AFP-V0-2722, restore the `git diff --quiet ... -- .github/` check in `narrow.sh` and delete
`github-guard.sh`: every `.github/` change is FULL again. For AFP-V0-2723 to AFP-V0-2725, delete
`shard-plan.sh`, `size.go` and the `shard-plan` job, restore the literal sixteen-shard matrix and
`SHARDS: "16"` in `go-product` and `ci-narrowed-tree-record`, and restore the `== $n` shard-count
checks in `row.jq` and the `shards` equality in `narrowedRecordOf`; the pins may stay at the
workflow level. Either half reverts alone. For AFP-V0-2726, delete
`.github/cishards/isolated_copies_test.go` and its alternative in the go-static `-run` pattern; the
`size.go` copy in `linecov-index.yml` stays while `partition.go` embeds it. For AFP-V0-2790 to AFP-V0-2793, delete the `layers` and `layers-record` steps, the `LAYER_MODE` env and layer block of the tests step, the `layers` output and its `ci-tested-tree-record` clause from `ci.yml`, and their alternative in the go-static `-run` pattern; `layers.go`, `layers_test.go` and `layerplan` can then be deleted. Every pull-request shard the narrowing verdict does not cover runs whole again. For AFP-V0-3260, drop the
`merge_group` clause from the `shard-plan` job's `if:`: queue entries keep sixteen shards again. The `$qcounts` choice in `row.jq` may stay: an unsized queue run names sixteen. For AFP-V0-2370 to
AFP-V0-2378, emptying `typedReachPackages` restores whole-package selection; the package and the
tool can then be deleted. For AFP-V0-2360 to AFP-V0-2363, deleting a declaration and restoring its
`.corvint/unbounded-readers.json` row returns the package to the floor; the fixtures stay correct. For AFP-V0-551, removing
`fixtureTokens` makes marked literals read paths again; the markers are inert comments. For
AFP-V0-830, drop the integrations listing from `script/gen-documentation-paths.sh` and run
`make documentation-paths`. For AFP-V0-2200 to AFP-V0-2202, delete
`internal/liveverify/affected/importgraph.go`, `golang/importgraph.go` and `golang/importsets.go`,
the two `Unit` fields and the `WithImportSetChanges` call: every `go list` literal is a command
edge again. AFP-V0-2203 and AFP-V0-2240 to AFP-V0-2242 need no rollback of round 8, which only
widens selection: reverting its commit restores round 7's Go placement in `readers.go` and
`internal/gateselect/naming.go`, which drops runtime-rooted readers. For AFP-V0-2204, call `pathTokens` without temp roots; for AFP-V0-2205, drop `ExtensionlessScript`
from `Owns` and the file walk; for AFP-V0-2206, drop `Plan.Deleted`; for AFP-V0-2243, restore `&&` and `||` to the trail
refusal (round 9 did so). Rounds 6 to 9 only widen selection, so reverting a round's commit
restores the previous round's relation (round 7's lexer change alters only command leads, which
every consumer refuses alike); for AFP-V0-2244, move the three `internal/dogfoodflow` files back to
`callers` (round 9 did so). Reverting round 9's code commit restores round 8's substituting
lexicon, which skips the `strings.Split` reader of `foo..\notes`. AFP-V0-2245
and AFP-V0-2246 are withdrawn and need none; for AFP-V0-2247, move `Impact` back into
`internal/contextindex` as the `webImpact` variable and delete `internal/webdialect`. Run
`make spec-requirements` after deleting this file.
For AFP-V0-2440, make `fixtureOnlyClaim` return false; such paths are
`UNINDEXED_SOURCE_PATH` again and the CI selector falls back to FULL for them. Run
`make spec-requirements` after deleting this file. For AFP-V0-2480 to AFP-V0-2486, AFP-V0-2488 and AFP-V0-2489, delete
`internal/liveverify/affected/testselection.go`, the `testSelection` declaration member, the two
`selectPlan` hooks, `Plan.MustRun`, `Plan.DeclaredOwners`, `tierAffectedPlan` and the e2e-safe reason; a repository's
`.corvint/test-selection.json` then refuses nothing and selects nothing, because no reader reads it,
and its paths fall back to `UNOWNED_DIRTY_PATH`. For AFP-V0-2487, drop the flag and
`cmd/corvint/affected_order.go`; plans without the flag are unchanged either way.
For AFP-V0-2400, delete
`shell/testinputs.go`, `shellTestInputsChanged` and its call, and `.corvint/shell-test-inputs.json`; for AFP-V0-2401, delete
`tools/shell-test-select` and the `shell-test-affected` target; for AFP-V0-2402, restore
`testAttributionReasons`; for AFP-V0-2403, drop `checkAgreement`; for AFP-V0-2404, remove the
entries; for AFP-V0-2405, drop `driverInputHints`; for AFP-V0-2406, count `graph.sites` for every
plugin again and regenerate the two goldens.
For AFP-V0-2540
and AFP-V0-2541, delete `droppedDeclarations` from both tools and `droppedUnrecorded`; the refusals
then name only the unbounded-readers record again. For AFP-V0-2542, delete both `leafPattern`
and `directoryMove` functions, `packageDirectories`, `goDirectories`, the `leafReads` and
`movesDirectory` fields and the memo's `movesDirectory` entry; such patterns are unbounded reads
again.
For AFP-V0-3010, delete `wholeTree`, `readTrees` and their reports, the record, and its
`closed` and runtime-readers entries; a whole-tree entry then needs no reason again. For
AFP-V0-3011, restore the four packages' previous entries from the parent commit; each restored
`internal/`, `cmd/`, `tools/`, `docs/` or `.claude/` entry over-selects again and drops no read.
For AFP-V0-3150 and AFP-V0-3151, restore the twelve packages' `internal/` entries (and
`internal/perfbudget`'s `cmd/`) with their reasons, and the `execute` build in
`cmd/corvint-corpus-mcp/binary_unix_test.go`, from the parent commit; each restored tree
over-selects again and drops no read.
For AFP-V0-2740 and AFP-V0-2741, drop `deletedFixture` from `admittedDeletion`; such paths are
`UNINDEXED_SOURCE_PATH` again and both selectors fall back to FULL. For AFP-V0-2742, restore the
profile condition on the module branch of `Build`. For AFP-V0-2743 and AFP-V0-2744, drop the record
branch of `resolves` and make `resolvedReaders` return `resolvedEvidence`. For AFP-V0-2745, delete
`tools/unbounded-readers/records.go`, its call and `.corvint/record-readers.json`. For AFP-V0-2746,
make `reachesRecord` return `resolvesRecord` and drop the `joins` pass of `resolvingReaders`; joined
readers of a record entry are dropped again. For AFP-V0-2747, return only the fixed probe from
`recordProbes` and return walkers among the readers. For AFP-V0-2748, classify a walker with any
reader match as a reader and drop `coversRecord`, `globCoversRecord` and `globCovers`. For
AFP-V0-2749, call `deletedFixture` in place of `admittedDeletion` in `participants`. For
AFP-V0-2750, restore the non-Go clause of `AllowedUnknown`, delete `FrontierSuite` and its calls,
and drop the `cfamily` declaration from `.github/cishards/test-commands.json` and its
`languageRunners` entry, and make `dryRunManifest` in `tools/selection-baseline` refuse exit 3.
For AFP-V0-2990 to AFP-V0-2995, drop the `codeRunners` class of `traverseWhere`, `testRunnersOf`,
`runnerOnly` and the scope bound of `testlessReaderUsers`; drop `TestOnlyExecs` and the
source-first split of `literalExecs`; delete `internal/gateselect/runners.go`, its two calls, the
`command` flag and the memo's `command` entry, and restore `reach(false, …)` in `unresolved`; then
remove the 24 record entries. Rule (d) then stops at a command again and misses its runners.
For AFP-V0-3140 to AFP-V0-3143, inline the class list back into `traverseWhere`, drop the code-run
class from `reachedThrough`, and drop `codeRunners` from the CI selector's `reach` and from
`attributeNarrowed`'s start. Additive narrowing then misses a changed command that a narrowed
package's code runs, and `corvint test` misses that package's importers.
For AFP-V0-3144 and AFP-V0-3145, revert the review-fix-6 commit: the shortcut again skips every
literal non-shell file name, and any `[[` in a command again opens a test; delete the two tests.
For AFP-V0-3149, make `named` expand each value with `values` instead of `unrolled`; the four
dogfood wrappers' `corvint_bin` then becomes a cut, they become dynamic sources, and
`script/dogfood-change_test.sh`'s read scope must move to `.corvint/unbounded-readers.json`.
For AFP-V0-3148, drop the `slices.Contains` test from `variableValues`' `add`; a repeated word list
then counts toward the bound again, which is sound but makes such a file a dynamic source.
For AFP-V0-3146 and AFP-V0-3147, revert the review-fix-7 commit: `named`, `braced` and
`commandStrings` again return the unknown part at their per-name and depth bounds without the cut,
so a value they drop is read as an environment input; delete `computed_bounds_test.go`.
For AFP-V0-2700 to AFP-V0-2702, delete the `RequireLiveTier` calls and imports, the three
`internal/testsupport/livetier*.go` files, `.github/cishards/live.go`, `tools/live-test-run`, the
`live-test` target and its batch-precheck `EXTRA_TARGETS` entry, the `CORVINT_SKIP_LIVE_TIER`
line of the shard step and the `go-live` job; every test then runs in PR shards again. Deleting only
the shard step's `CORVINT_SKIP_LIVE_TIER` line is the one-line rollback of the PR-shard exclusion.

For AFP-V0-9980 and AFP-V0-9981, restore the previous `contentPredicate` and samples of
`tools/flow-guide-check` and drop its two plain subtree entries and the coverage test; the guard
then selects on nearly every edit again. For AFP-V0-9982 and AFP-V0-9983, delete the
`observeSiteFile` call in `observersOf`; a site file then has no endpoint content and selects every
predicate reader under its tree, as before. No state migrates.

For AFP-V0-9500 and AFP-V0-9501, restore the callers' legacy `Select` and
`SelectStructuralIndexed`/plan projection paths, remove the parity target from doc-gates,
and roll back both trusted CI pins together. No receipt migration is needed. Until corpus
qualification and the separate CI pin/control-plane change land, this contract is experimental;
no measured CI saving or qualified deployment is claimed.

For AFP-V0-780 to AFP-V0-782, drop the `written.scan` call in `observe` and `written.go`: a
here-document is then read as data only. For AFP-V0-785, drop the `programVariables` call in
`collect`, which scans more. For AFP-V0-786, restore the first-operand read of a shell call in
place of `readShell`; for AFP-V0-787, drop the `located` branches of `constructed` and `observe`.
For AFP-V0-788, stop setting `UnprovenImports` in `observe`.
For AFP-V0-783, drop the `unjoinedValueWords` and `changedReads` uses in `pathTokens`; for
AFP-V0-784, drop the `leadingParameter` branch of `braced` and the `readsUnfixedDefault` term in
`observe`. No state migrates.

For AFP-V0-9970 to AFP-V0-9977, revert the lane shellwalk commits: restore the carriage return
to the lexer's blanks and the delimiter trim, `strings.Fields` in `trapAllowed` and `\s` in
`redirection`; return no here-document for an empty delimiter; drop `holds.go`, the `consume`
reading of `walkerPaths`, the calls in `observe`, the `utilities` parameter of `pathTokens` and
`readWords` and `rootsWith`; then remove the units AFP-V0-9973 recorded from
`.corvint/unbounded-readers.json`. The plugin then misses the reads these rules hold.

For AFP-V0-9710, delete `commandNames`, `commandOutsideValue` and their uses in
`setsStartupName`, and the `GIT_EXEC_PATH` and `GIT_TEMPLATE_DIR` startup names; AFP-V0-9711
pins existing behaviour and needs no code rollback. No repository shell file changes its
selection under either rule.

For AFP-V0-9712 and AFP-V0-9713, delete `readScopeDeclarations`, `ReasonReadScopeDeclaration` and
`Input.ReadScopeAttributable` from `internal/noncodemap` and `readScopeAttributable` and
`validReadScopeLiterals` from `internal/gateselect/noncode.go`; both files then run everything
again, and the selection-baseline floor returns to its earlier value.

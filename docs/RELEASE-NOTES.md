# Release notes

## 1.0.0-rc.5 release candidate

`v1.0.0-rc.5` is the fifth 1.0 release candidate. It adds CI planning, a check that recorded test
evidence covers a change, commands for coding agent hosts, and imports for TypeScript and JavaScript
in documentation search. It also closes many cases in which a test was left out of a selection. It
does not qualify for 1.0 final.

Test narrowing is still a preview. It will be measured and judged on the next narrowing candidate,
planned as `v1.0.0-rc.6`, not on this one ([decision
0605](decisions/0605-narrowing-candidate-and-freeze-2026-12-23.md)).

The candidate is `FULL_COMMIT` TO-FILL (build TO-FILL). Readiness record: TO-FILL. Publication
record: TO-FILL.

### Added since rc.4

- **CI planning** (`corvint ci`, experimental). `corvint ci plan` writes one plan for a pipeline,
  and each job runs one shard of it with `corvint test --base FULL_COMMIT_ID --placement measured
  --shard-plan PATH --plan-digest DIGEST --runner NAME --shard I/N`. `corvint ci summary` prints a
  summary of the plan. `corvint ci shadow-report` compares the plan with the receipts of a full run,
  so a team can check narrowing before it relies on it.
- **Evidence check** (`corvint review`, preview, advisory). On a clean `HEAD` it recomputes the plan
  of a change. It reports planned tests without a recorded pass, changed flow variations without a
  passing linked test and end-to-end test files without an accepted flow link. The same check is the
  MCP tool `corvint.review`, served only by `corvint mcp` when `--tool-profile` names `review`, alone
  or in a list such as `affected,review`.
- **Agent host commands** (`corvint agent`, experimental). `hook`, `manifest` and `doctor` serve
  Claude Code, Codex, OpenCode and Pi. The hooks tell the agent which affected tests are still to
  run. `CORVINT_HOOKS=off` turns them off ([decision
  0603](decisions/0603-agent-packages-2026-12-22.md)).
- **Confirmed misses** (`.corvint/selection-policy.json`). A repository can record that selection
  missed a failing test. Every planner then selects everything for that runner, and `corvint watch`
  exits 2 on a miss for Go or its watched runner. A policy file that cannot be read widens every
  runner and stops `corvint watch`. Deleting a record takes effect only for later changes, whose
  base no longer holds it.
- **Swift declarations** (experimental). `.corvint/swift-unmapped-sources.json` and
  `.corvint/swift-run-script-phases.json` state what unmapped directories and run-script phases
  read, so a Swift change elsewhere no longer has to select everything. A change inside such a
  directory, or to a module or file they read, still selects widely.
- **Documentation search.** `corvint-docs docs corpus get --path` and the `path` argument of
  `corvint.docs_get` look a subject up by its file. `corvint.docs_find_related` answers from static
  TypeScript and JavaScript imports ([record](build-log/2026-12-22-rc5-imports.md)).

### Changed since rc.4

- **Breaking: `corvint review` is a different command.** The repository guidance report it printed
  (`repository-guidance/0`) is gone. It now prints `corvint-review-check/0` and exits 0 for
  `CLEAN`, 1 for `FINDINGS`, 2 for a refusal and 3 for `INCOMPLETE`. The `--max-refs` flag is
  gone.
- **Breaking: exit codes.** `corvint inventory refresh` exits 1 when a test lister it ran fails, and
  still writes `.corvint/test-inventory.json`. `corvint-docs docs check`, `docs pages check` and its
  alias `docs flows check` exit 1 when only coverage gaps changed.
- **Breaking: matching `corvint-docs`.** `corvint docs`, `corvint how`, the `corvint flows`
  subcommands that need it and `corvint --corpus=FILE impact|affected` exit 2 when the
  `corvint-docs` binary they find is from another version or commit. Upgrade both together.
- **Breaking: receipts and versions.** `corvint-test-run/0` receipts record more about each run, so
  older binaries refuse rc.5 receipts. `corvint review` does not count passes from older receipts.
  Write and read receipts with one Corvint version, and run `corvint test` again after upgrading.
- **Breaking: rebuild `corvint-js-test-provider`.** `corvint test` now passes `--only-test-files` to a
  provider declared under `providers.vitest`. A provider built from an earlier release refuses that
  flag, so its Vitest units are `NOT_RUN` and the run is incomplete. Build it again from the rc.5
  source.
- **Kill switch.** An unknown `CORVINT_SELECTION` value is no longer ignored. `corvint affected`,
  `test`, `watch`, `review` and `ci plan` refuse it with exit 2, and so does the MCP tool
  `corvint.review` with an error. Agent hooks and `corvint.affected` select everything. `corvint
  context --path` withholds its plan. `corvint watch` also refuses `full` and `full:go`, because it
  cannot run a full suite.
- **Vitest and web projects.** Path aliases from `tsconfig.json`, solution files included, are
  followed in Vitest projects when the Vite or Vitest configuration can be read safely and maps them
  the same way. A literal `import()` is an edge. With `corvint-js-test-provider` built from source
  (it is not in the release archives) and declared under `providers.vitest` in
  `.corvint/test-commands.json`, a run limited to selected Vitest files does not collect coverage.
  The built-in Vitest runner does not turn coverage off, so a project's coverage thresholds can fail
  a narrowed run.
- **Swift.** A source file shared by several targets belongs to each of them. On the measured app,
  shared files hold none of 23 source targets open, down from 21. That alone does not narrow the
  app: without declarations for its script phases and preview directory, other reasons still hold
  all 23 open, and 5 narrow with them ([record](build-log/2026-12-22-swift-shared-memberships.md)).
- **Gradle.** One message lists every reason a plan stays open and names the declaration that would
  clear it, where there is one. Scanning a synthetic 50 KB build script with many tasks took 7.4 s
  and now takes about 10 ms ([record](build-log/2026-12-22-rc5-gradle.md)).
- **Clearer unknowns.** Python unknowns that hold the whole suite open name up to 16 places by file
  and line. In a repository with no `go.mod` or `go.work` at, inside or above its root, a Go file
  holds open only its own package.
- **Rebuild documentation indexes.** The corpus derivation is now 13; see [Corpus derivation
  versions](#corpus-derivation-versions-v1-2545). Ruby line indexes need a new recording. Go line
  selection (`--line-index`) keeps the static plan, because its qualification record does not cover
  the changed test runner yet.

### Fixed: tests no longer left out of a selection

- **Web.** A named config such as `vitest.config.e2e.ts` no longer hides the default config. Vitest
  and Jest mock loaders count as imports. When an apostrophe or a trailing backslash in JSX could
  hide an import, the plan widens.
- **Shell.** Nested and indirect expansions, here-documents, `case` arms, symbolic links and
  deleted files are read correctly. A script that writes another script and runs it is followed.
- **Python.** File paths, programs and modules named in literal text select the tests that read or
  run them, also when the text is passed to a helper.
- **Swift.** Dependencies on C-family targets, macros, copied and linked source files and
  run-script phases add an edge or hold the plan open.
- **Gradle.** Computed reads and unknown task types hold the plan open unless they are declared.
  Lifecycle hooks and paths outside a module that cannot be placed always select everything.
- **Ruby.** Line selection records files that a test opens or lists, and widens when it cannot see
  what a test reads or starts.
- **Flows.** `corvint flows impact` lists a changed file under `reach_unknown` when an import it
  cannot follow might load it, instead of leaving the flow out.

### Fixed: runs no longer reported as passed

- A Jest or Vitest report whose total does not match its listed tests loses its passes and keeps its
  failures.
- Older Go test keys are joined to current ones, so a newer failure recorded under an older key is
  not hidden behind an earlier pass. A damaged record hides passes only, never a failure.
- `corvint review` does not accept a pass recorded with a changed Go setting or a listed runner
  variable that is not declared, or a Go package that has test files but ran no test.

### Promoted (DTP-V1-002, DTP-V1-006)

- The input and output schemas of `corvint.docs_locate` (lookup by path), `corvint.docs_claims`
  (lookup by path or query) and `corvint.docs_find_related` on `corvint-docs mcp` are now `stable`,
  like those of `docs_search`, `docs_get` and `docs_info` (`docs-search-mcp-schemas`).

The promotion rests on 45 frozen queries over three pinned repositories: Corvint, `beamfall/core`
(digest-only) and `vuejs/core`. The 75 docs search queries passed again on the same commit
(`docs/build-log/2026-12-24-rc5-docs-qualification.md`). Independent external utility is
`EXTERNAL_DEPENDENT` and `NOT_RUN`.

### Still experimental or preview

- **Test narrowing.** Its safety and savings are not proven on other repositories. The tools that
  inject faults and measure savings are in the source tree, not in the release archives. Their
  results are `NOT_RUN`.
- **GitHub Action.** It is not published. The steps in `docs/AUTOMATION.md` have not run on hosted
  CI.
- **Agent packages.** The packages for the four hosts are not published or qualified. Only the
  commands they call are in this release.
- **Documentation tools.** Some inputs of the promoted tools stay `preview`: `query`, `kind` and
  `paths` of `docs_locate`, and `paths`, `kind`, `exclude_kind`, `state`, `qualifier` and `run` of
  `docs_claims`. So do the `corvint-corpus-batch/1` batch answer and the result order of all docs
  tools. The CLI verbs `corvint-docs docs corpus locate`, `claims` and `related`, and every other
  `docs_*` tool, stay `experimental`.

### Known limitations

- **Plans often stay full.** On the seven repositories chosen for the proof, selection refused to
  narrow 62 to 100 percent of the last 40 merged changes ([decision
  0605](decisions/0605-narrowing-candidate-and-freeze-2026-12-23.md)).
- **Web configuration.** `vitest.workspace.*`, `vitest.projects.*` and most plugins are not read. A
  test script that starts through `turbo`, `nx`, `cross-env` or `pnpm -r` keeps the whole suite.
- **JSX text.** Comment marks, quotes, templates or regular expressions between tags, or an
  attribute value that ends in a backslash, can make a file unreadable to the scanner. The plan then
  selects everything for that language, never fewer tests (AFP-V0-905).
- **`corvint flows impact`** reports imports it cannot follow, but does not see some loaders at
  all, such as `require.resolve`, `new URL(..., import.meta.url)`, `eval` and script tags
  (AFL-V1-007).
- **Ruby line selection** does not see reads through `File.exist?`, `File.stat` or C extensions.
- **Shell** does not follow `eval`, `trap` or scripts sourced from `/dev/stdin`, devices or process
  substitutions.
- **`corvint review`** reads unsigned receipts and does not show a skipped test inside a passing
  unit. Runner variables outside its list, such as `TEST` and `FILTER`, can narrow a run without
  being noticed. With `--ticket` it never answers `CLEAN`.

### Paired Corvint Tasks release

- **Named work plans.** `corvint-tasks plan save`, `show`, `list`, `resolve` and `update` keep an
  ordered set of tickets, and `claim --plan` takes the next one.
- **Work in more than one repository.** A ticket can name a repository from the queue policy for its
  files, so tickets for repositories proven different no longer block each other. Earlier builds
  refuse records that name one.
- **Delivered but open tickets.** `ticket show`, `ticket search`, `plan preview`, `next` and `claim
  --next` recognise a ticket whose work is already on `origin/main`, as last fetched. `claim --next`
  skips it. `ticket close-delivered` closes tickets on the commits you name.
- **Breaking: `gate run` fails when the gate fails.** It returned `OK` and exit 0. It now returns
  `REFUSED` with `GATE_FAILED` and a nonzero exit code.
- **Breaking: scopes and repository names.** `claim --scope` and `widen` accept `dir`, `dir/`,
  `dir/**` and plain paths. Any other pattern, such as `src/*.go`, is refused. Repository names that
  the queue policy does not declare are refused when a ticket is created or its files change.
- **Cited commits are checked.** `ticket complete-manual` refuses a delivery reason that cites a
  commit not on the integration branch, and `receipt audit` reports such commits.
  `--unverified-commits` records a commit whose presence cannot be observed.
- **Safer receipt cleanup.** `receipt prune` keeps every receipt another record still needs, and
  refuses when it cannot read a record that might need one.

## 1.0.0-rc.4 release candidate

`v1.0.0-rc.4` is the fourth 1.0 release candidate and the M5a qualification candidate (owner
decision RCF-D3). It makes test selection faster and narrower, stops several incomplete runs from
being reported as passed, and promotes documentation search. It does not qualify for 1.0 final.

The candidate is `FULL_COMMIT` `3e70c063821b7330383d78112eceeae6dd875fee`, Corvint 1.0.0-rc.4
(build 274), the merge of [pull request 303](https://github.com/beamfall/corvint/pull/303), which
corrects a release check and changes no shipped code. The tag
points at the release-notes commit whose only parent is that commit, and the published binaries are
built there, so they report build 275 and the notes commit. The two commits differ only in Markdown
under `docs/`. The [readiness record](build-log/2026-12-22-rc4-readiness.md) (RCF-V1-003) holds the
result of every readiness item and lists the checks that remained before publication. The
[publication record](build-log/2026-12-22-rc4-publication.md) gives their results.

The owner waived three readiness items for rc.4 only (chat, 2026-12-22: "do it"). Each stays
required for 1.0:

- the milestone M4 layering and release merge;
- the remaining `source-removal` batches;
- the recorded acceptance of Corvint's own flow links.

Like rc.3, rc.4 is unsigned: `SHA256SUMS` only, publisher identity `NOT_VERIFIED`. The owner
selected the policy of
[decision 0433](decisions/0433-rc2-stable-signing-and-support-policy-2026-09-29.md) for rc.4 in the
readiness record. darwin/amd64 and windows/amd64 are not release artifacts. The linux/arm64 archive
is published, but its install lifecycle is `NOT_RUN`.

### Promoted (RCF-V1-006, RCF-V1-011)

- Delivery `validated` (PROD-DOCS-009) for the four documentation-search CLI verbs:
  `corvint-docs docs corpus build`, `search`, `get` and `info`. Their command-catalog label stays
  `experimental`, because root help keeps `corvint docs` and `corvint-docs` in its Experimental
  group.
- The input and output schemas of the MCP tools `corvint.docs_search`, `corvint.docs_get` and
  `corvint.docs_info` on `corvint-docs mcp` (`docs-search-mcp-schemas`, CMP-V1-003 item 6). Their
  result order stays `preview`.
- The corpus format `corvint-evidence-corpus/2` (`evidence-corpus-format`).

The promotion rests on the frozen three-repository qualification: Corvint, `beamfall/core`
(digest-only) and `vuejs/core`, 25 queries each. Two runs on one commit gave byte-identical reports
with every passage verified, and the DCS-V1-404 ranking evaluation was identical in both runs
(`docs/build-log/2026-12-22-rc4-docs-qualification.md`). Independent external utility is
`EXTERNAL_DEPENDENT` and `NOT_RUN`.

### Changed since rc.3

- **Test selection narrows more often.** Go plans stay narrow in linked worktrees and with large
  build caches, and accept packages whose files are all excluded by build constraints. Swift
  changes select `swift test --filter` targets, with manifests read through
  `swift package describe`. Gradle changes select module test tasks. A path that cannot be placed
  still selects everything (fail closed). A local plan reuses one observation of the repository.
- **Line coverage.** Works with `-trimpath` toolchains, reads `//go:embed` windows correctly, and
  handles runs ended by a signal.
- **Ruby.** Line reading is refused below Ruby 3.3, and sources are read as UTF-8 in any locale.
- **Flow links.** Proposed test links are pinned, reviewed and selected explicitly.
- **Hardening.** Source-map URLs and map reads are confined to the repository root; browser probes
  are loopback-only and follow no redirects; JSON with trailing data, excessive nesting or a BOM is
  handled strictly; executable and browser identities are validated; incomplete map proposals and
  empty generation inputs are rejected.
- **Updater.** `corvint-update` reads private release assets through the GitHub API and explains
  inaccessible inventories.
- **Speed.** Measured on one large repository or index, one host each
  ([pull request 299](https://github.com/beamfall/corvint/pull/299),
  [local plan record](build-log/2026-12-22-local-plan-latency.md)): `corvint impact` 1.45–1.85 s to
  about 0.9 s with less than half the memory; `affected --head` 6.0 s to 4.3 s; a local
  `affected --base` plan about 6.0 s to 2.2 s, or 2.1 s to 0.8 s from the cache, using somewhat more
  memory; planning from line coverage 72 ms to 30 ms of CPU time (median). `affected` refuses a
  stale `corvint` binary before it plans instead of after.
- **Tests no longer left out of a selection.** Function tests are kept when new code lands outside
  every coverage block. A Gradle Kotlin build file or version catalog changed above Java tests
  keeps the plan open instead of selecting nothing. A changed module selects the tests of modules
  whose build scripts depend on it, or of every module when another script configures them. Every
  Swift process launcher is found across an import cycle.
- **Runs no longer reported as passed.** A Playwright run that exited nonzero with no failed test,
  a Playwright report that holds no test, a run whose test, config or lockfile changed while it
  ran, and a mutant killed only because the sandbox failed to start are all refused. Playwright and
  Vitest tests that never ran are `NOT_RUN`, not skipped. A run is incomplete when a leaked process
  still holds the runner's output. An RSpec dry run, which reports every example as passed without
  running it, is refused. `corvint-go-test-provider test-run` refuses flags given as packages.
- **Live sessions.** A watched file that is deleted, or edited just before a run settles, counts as
  a change.
- **Change evidence.** Both verifiers read a runner receipt only against the plan whose digest it
  records. A Go coverage path is credited to the file its module declares, not to another file
  with the same name. A failing result is not hidden by a passing one in the same record.
- **Run cleanup.** A timed-out JavaScript or Ruby coverage run ends together with its workers, and
  a suite run ends when its command exits.
- **Dependencies.** The pinned OpenSpec toolchain, the VS Code extension's development packages and
  the VS Code editor-test client move past published advisories in `cross-spawn`, `minimatch` and `semver`. None of them ships in a
  Corvint binary.
- **Toolchain.** Built with go1.27.5 ([decision 0602](decisions/0602-go-1-27-5-revision-admitted-2026-12-20.md)).

### Removed since rc.3

The owner narrowed 1.0 to three products on 2026-11-09: testing, documentation and task management
([PRODUCT-PLAN-1.0](specs/PRODUCT-PLAN-1.0.md), G22 to G27). These commands and tools fell outside
that scope and cost build time, test time and review attention, so they were removed.

The commands were `experimental`. The MCP tool name `corvint.test_validity` was `stable` in rc.3 and
is removed all the same. Nothing replaces any of them.

- `corvint test-validity` (with its `--corpus` join), `corvint test-plan` and `corvint runs`.
- `corvint tests lint`, `corvint tests duplicates` and `corvint tests validity`. The other
  `corvint tests` subcommands stay.
- The `corvint-test-validity-mcp` program and its `corvint.test_validity` tool. rc.3 had already
  removed the `test-validity` tool group of `corvint mcp`; the refusal still names
  `corvint test-validity`, which no longer exists.
- The runner-plugin source tools `corvint-runner-plugin`, `corvint-runner-reference` and
  `runner-qualification`. No release archive contained them.

### Added since rc.3

- `corvint line-evidence` (`experimental`): collects line evidence for declared Go, Vitest, Jest,
  RSpec or Minitest tests on a clean committed tree. It runs the project's tests and hooks.
- `corvint-docs flows propose`, `flows accept` and `flows parity` (`experimental`): propose test
  links for a flow, record a named reviewer's acceptance, and check a flow parity manifest.

### Still experimental or preview

- `corvint docs` and the other `corvint-docs` verbs and tools stay `experimental`: drafting,
  generated pages, flows, claims, subjects, relations, journeys, coverage, gaps and stability.
- `preview`: the MCP schemas of every other tool, and the result order of the three promoted tools
  (CMP-V1-005).
- `corvint-mcp` is kept (owner decision RCF-D1), so MTT-V1-010 is superseded and V1-5545 is
  retired.

### Known limitations

- Multi-root repositories (V1-5688): `docs corpus manifest` refuses a repository whose history has
  more than one root commit ("corpus requires one unambiguous root commit"). This refusal is
  deliberate and fail-closed. `prometheus/prometheus` and `pydantic/pydantic` are examples, and
  the qualification replaced prometheus with `vuejs/core` for this reason.
- Corpus setup (V1-5689): use a binary built with `-buildvcs=false`, and pass a `--manifest` path
  relative to `--root`.
- Live sessions: a watched file that becomes unreadable, larger than 16 MiB or not a regular file
  while the session is idle does not clear the last `passed` result. Run the session again.
- RSpec with its stock JSON formatter: a dry run set in spec code, or only inside a container, cannot
  be detected. The Corvint formatter detects both.
- Gradle: a module dependency added by a binary plugin or held in a variable is not seen when that
  module's build script changes.

### Untouched-repository validation (V1-0019, RCF-V1-004)

`NOT_RUN`. V1-0019 must run on the archives published for this tag, verified against `SHA256SUMS`.
Until it does, it blocks 1.0 stable and is not reported as a pass.

## 1.0.0-rc.3 release candidate

`v1.0.0-rc.3` is the third 1.0 release candidate, cut from `main` after `1.0.0-rc.2` (build 360).
Its headline is [decision 0525](decisions/0525-cem-1-0-only-rc3-2026-10-11.md): `cem/1.0` is the
only CEM wire. The `cem/0.1` to `cem/0.3` producers, consumers, packets and schemas were removed,
every committed legacy map was migrated to `cem/1.0`, and `cem/0.x` survives only in Git history.
It does not qualify for 1.0 final: the untouched-repository evaluation (V1-0019) for this candidate
is `NOT_RUN`, and the expanded stable-release scope of decision 0426 remains pending.

rc.3 is the first release from the single-root repository
([decision 0587](decisions/0587-fresh-1-0-repository.md)). `beamfall/corvint` restarts from one
commit, "Corvint 1.0". The earlier history, build log and dated evidence are archived read-only in
`beamfall/corvint-history` at `1c4d8793cf71cbb01b8509b68a6cb1502a40a13e` (tag `archive/final`), and
links into pruned paths resolve there. Corvint is Apache-2.0 from this release (`LICENSE`), and
contributors may optionally sign the [contributor agreement](../CONTRIBUTOR-AGREEMENT.md).

The owner released this candidate ahead of the CEM 1.0 proofs (chat, 2026-10-25): "we can release a
rc3 before we prove anything. proof can come before 1.0". The proofs are not rc.3 prerequisites,
but each one stays a prerequisite for 1.0 stable:
- V1-0415, V1-0835 and V1-0836;
- the CCE shadow window;
- the external-consumer row of the CEM release readiness. At this commit it is `NOT_OBSERVED`, so
  the hosted `cem-release-readiness` job refuses with `release-external-incomplete`;
- the V1-0019 untouched-repository validation.

The technical release gates still apply in full.

windows/amd64 is UNSUPPORTED for 1.0 (decision 0559, PR #1781, `PRS-V1-004`). The producer still
emits `corvint_windows_amd64.zip`. It is not attached and is not a release artifact. The
fail-closed Windows refusals of decision 0559 (V1-2485, V1-2484) are in this candidate.

Changes after the single-root commit `9477995d` ("Corvint 1.0"), 202 merges to the candidate:
- Product scope: [decision 0594](decisions/0594-refocus-on-test-selection-2026-11-09.md) refocuses
  Corvint on test selection, and [decision 0596](decisions/0596-accept-product-plan-1-0-2026-11-10.md)
  accepts the 1.0 product plan. Go, Vitest, Jest, Playwright, pytest, RSpec and Minitest are the
  release-blocking runners (G1); languages and analyzers beyond them are removed (G26), except the
  Swift and Kotlin providers ([decision 0600](decisions/0600-keep-swift-kotlin-providers-2026-11-16.md));
  the VS Code extension moves out (G22); the E2E proof lab is cut
  ([decision 0593](decisions/0593-cut-e2e-proof-lab-2026-11-09.md)); and context is limited to
  proven paths ([decision 0597](decisions/0597-context-proven-only-2026-11-11.md)).
- Test selection: a line-level test impact index with admission-gated narrowing
  ([decision 0590](decisions/0590-line-level-coverage-test-selection-2026-11-03.md)), per-test line
  coverage for Go, the node JS/TS runners, Playwright and Cypress runs and Ruby, a shared selection
  verdict (V1-5401), Jest and pytest file-tier providers, and experimental runner selection plugins
  ([decision 0592](decisions/0592-runner-selection-plugins-2026-11-07.md)).
- Commands: `corvint mcp` serves the MCP server from the core binary (V1-3244); `corvint context`
  takes a path (`PROD-INT-032`); `corvint impact` expands a directory operand to its admitted files
  (V1-5436); `flows appmap` works on real applications (V1-5466 to V1-5472).
- Release and CI: the Go pin is go1.27.4
  ([decision 0599](decisions/0599-go-1-27-4-revision-admitted-2026-11-12.md), V1-5408); a pushed
  version tag runs `.github/workflows/release-binaries.yml`, which tests both modules, runs the
  corvint archive gate and builds the release set (Candidate status below); the dogfood seal and
  Greptile steps left the merge path (decisions 0594 and
  [0598](decisions/0598-remove-greptile-codex-review-2026-11-12.md)).

Main changes since rc.2, up to the single-root commit:
- CEM 1.0 cutover: the 0.x wire, verifier, producers, examples and routes are deleted (V1-1278); a
  `cem/0.x` to `cem/1.0` converter migrated every committed map (V1-1275, V1-1277); the dogfood loop
  and the Tasks seal gate recompute the sealed `cem/1.0` verdict (V1-1283); the technical contract
  is accepted with recorded limits (decision 0546). New opt-in steps are `cem verify --hunk-revert`
  and `--guarding-tests`, consumer-side DSSE Ed25519 receipt authentication (`CEM-V1-084`), the
  plain-criterion producer (`CEM-V1-240`) and a tamper matrix shared by both consumers (V1-1340).
  Promotion of the stable profile stays owner-blocked (V1-0596).
- Tasks: pool member source identity (V1-1586), capacity slots (V1-1550), detached claims and pool
  acquire/release for live attempts (V1-1042), `doctor` queue-health detectors (#715), read facets
  and `--count`, `run-batch` and `qualify` job commands (#714), receipt retire/unretire (V1-1618),
  lease and liveness write performance (V1-0887), and reuse of a descendant full-gate PASS for
  merged seals (V1-2193). GitHub issues #622 to #628 were addressed after the rc.2 tag.
- Affected and context: orientation changes for the rc.2 V1-0019 misses (V1-0859, V1-0431; not yet
  re-evaluated), a Java adapter with Kotlin cross-reach frontiers (V1-1308), a Playwright static
  profile and discovery producer, fingerprinted result reuse (V1-1578), and a Verify-scoped full
  gate labelled conditional (`AFP-V0-009`).
- Runners and test providers: Ginkgo v2 native runner qualification (V1-0593), Playwright tuples on
  Node v24.11.1, Gradle per-run user homes, Storybook skip tags, e2e-safe selection ceilings of
  16,384 tests (V1-1676), and the experimental Ruby test provider (below). Most runners remain
  recorded limits (decision 0523 §3, below).
- Analyzers: Ruby named-constant reverse references and profile completion (V1-1674), flows and
  appmap name-level test references (V1-1581), and docs-corpus Playwright discovery and witness
  producers.
- CI and release tooling: the toolchain pin moves to go1.27.3, the single pin for go.mod, CI,
  release builds and release identity (decisions 0522, 0547, 0557); Windows test vet runs in PR CI and locally as `make windows-vet`
  (V1-1117, V1-1719); duration-balanced shard planning (V1-1579); the gate ledger runs unresolved
  packages after a failed batch (V1-0847); the hosted release gate no longer stops at the first
  failed step (V1-0848); and the workflow least-privilege check covers every workflow (V1-1469).
- Flake fixes: the rc.2 known issues V1-0845 and V1-0391 are fixed, and load- and timing-sensitive
  failures in `cmd/corvint`, the Tasks store and CLI, process-group snapshots (V1-1368) and the
  reaper (V1-2111) are hardened under the V1-0849 umbrella.

Changes after the first rc.3 candidate (`866a7fd5`, never tagged; see Candidate status below):
- Release: the fail-closed windows/amd64 refusals of decision 0559 (V1-2485, V1-2484); the rc.3
  full-gate failures V1-2695, V1-2706 and V1-2712 are fixed; empty-input Pi runner requests get
  `/dev/null` stdin instead of a pipe that a fast-exiting Git call could fault (`PWV-V0-020`,
  V1-2783), found by the rc.3 linux/amd64 full gate.
- Affected and Playwright: streaming output, test-function narrowing, project test directories for
  run identity (`runs identity --project-test-dir`), affected audit over two-repository inputs,
  Playwright scope, discovery and run identity fixes (GitHub #1873 to #1881), and the adopter
  reports #1883, #1884, #1885 and #1887 (V1-2784 to V1-2787).
- e2e-safe selection: identifier keys such as flow IDs are no longer screened as secret names, and a
  refused provider names a closed reason and the refused document (GitHub #1888, V1-2788).
- Appmap and flows: traces and impact, AngularJS flows (#1869), refusal detail, and Playwright 1.64
  traces.
- Work run roots and source acquisition scratch can be moved off the shared `/tmp` with the opt-in
  `CORVINT_WORK_RUN_PARENT`, which must name a private directory; unset, the parent stays `/tmp`
  and ambient `TMPDIR` is ignored (V1-2768, `WQO-V0-094`).
- Ruby affected memoization, the change-guard ancestor filter, and selector and lease staging fixes
  (#1601), plus further adopter issues #1786 to #1838 and #1851 to #1870 closed by batch PRs.

### Corpus derivation versions (V1-2545)

A documentation-corpus artifact records the derivation that built it as `derivation-N` in
`builder.engine`. A verified read refuses an artifact of another derivation with `builder differs:
derivation version differs (artifact N, running builder M)`. Each merge that changes the
derivation is listed here with its rebuild; `TestDCXV1564ReleaseNotesListEveryDerivation` fails
until the running derivation has an entry. Rebuild every committed artifact once after upgrading
past an entry:

```sh
corvint docs corpus build --artifact CORPUS.json > CORPUS.new.json && mv CORPUS.new.json CORPUS.json
```

- Derivation 1: #1673 (commit 4daa20d41). The first numbered derivation; an artifact built
  before it records no derivation and is refused as `unrecorded` until rebuilt.
- Derivation 2: #1687 (commit 1a46f822a, GitHub #1665 rows 3 and 5). Records-owned source
  declarations are derived and rank groups are served (DCS-V1-482 to DCS-V1-485). Rebuild with
  the command above.
- Derivation 3: #1709 (GitHub #1665). Derived declarations cover every additional repository of a
  multi-repository corpus (DCS-V1-549, DCS-V1-550). Rebuild with the command above.
- Derivation 4: #1722 (GitHub #1665). Declaration derivation stops at the record bound and keeps
  the prefix that fits the output byte bound, with one gap naming the bound (DCS-V1-568,
  DCS-V1-569). Rebuild with the command above.
- Derivation 5: #1769 (GitHub #1665). The methods and accessors of TypeScript and JavaScript
  class bodies are native declarations with their line; constructors and fields are not
  (DCS-V1-571). Rebuild with the command above.
- Derivation 6: #1901 (GitHub #1665). When a bound drops derived declarations, the
  inputs another provider's records anchor derive first, so the dropped ones are those of
  unanchored inputs; a build that reaches no bound is unchanged (DCS-V1-575). Rebuild with the
  command above.
- Derivation 7: #1976 (GitHub #1975). The top-level keys
  of an exported TypeScript or JavaScript object literal, such as `export default
  defineConfig({ ... })`, are native declarations with their line, bounded per object and per file
  (DCS-V1-583). Rebuild with the command above.

- Derivation 8: #2001 (GitHub #1996). Exported object
  keys and adjacent leading comments gain pinned claims on their native module subject
  (DCP-V1-760). Rebuild with the command above. Search receipts can also carry the additive
  `corvint-corpus-search-quality/1` weak-coverage explanation (DCP-V1-761).

- Derivation 9: #2003 (GitHub #1999). A repository
  inventory derives an npm `package` only with publish evidence (`publishConfig` or a release or
  publish job), else a `package_manifest`; adds the gem rules; names a deploy job's environment;
  names unsupported CI; and grades first-party references (DCI-V1-006 to DCI-V1-010). Rebuild with
  the command above.

- Derivation 10: #2017 (GitHub #2006 to #2009). A scope
  input over the 4 MiB per-input bound is pinned in the manifest's `over_bound_inputs` and
  recorded as an `input-over-bound` gap instead of refusing its whole scope (DCI-V1-024). A
  release or publish job makes an npm manifest a `package` only when a literal npm, pnpm or yarn
  publish step publishes that manifest's directory, else it is named as a candidate on a
  `package_manifest` (DCI-V1-021); a deploy job with no environment key takes one environment word
  from its job key, workflow name or file name as labelled, weaker evidence (DCI-V1-022); and
  CircleCI jobs are read by `circleci-job/1` (DCI-V1-023). Search quality also flags a query whose
  unmatched words carry most of its IDF mass (DCI-V1-020), and a further checkout refusal keeps its
  gitauth code and fix (DCI-V1-025). Rebuild with the command above.

- Derivation 11: #2031 (GitHub #2021). `prd`, `sbx` and
  `eph` are environment words (DCI-V1-027); a CI job is a deploy job only when one of its words is
  `deploy` and the words before it do not end in `can` or `can i`, so `pact_can_deploy` and
  `record_deployment` are no deployable units (DCI-V1-027); and
  `repository_inventory` can declare further environment words and the environment of named deploy
  jobs (DCI-V1-028, DCI-V1-029). Rebuild with the command above.

- Derivation 12: #307 (V1-1994). When a `/2` behavior
  repository is also a declared additional repository, its `repository-evidence-unavailable` gap
  now says that behavior evidence there is not supported, with the repository and revision
  (DCP-V1-852). Every other artifact differs only in the derivation its builder engine names
  (DCP-V1-855). Rebuild with the command above.

- Derivation 13: #307 (V1-5831). A TypeScript or JavaScript
  input now has an `imports` relation to each repository file or package its imports resolve to, so
  `docs_find_related` answers for those files and packages (DCP-V1-860 to DCP-V1-862). An import
  that cannot be resolved, is outside the corpus or has no line to anchor is a gap (DCP-V1-863), as
  are `require()` and computed `import()` calls (DCP-V1-864) and the imports of `.mts`, `.cts`,
  `.vue` and `.svelte` files (DCP-V1-860). Records of Go inputs are unchanged. Web imports over a
  record or output bound are one gap with their number, and the corpus still builds. The one
  exception is a corpus so close to the output bound that this gap does not fit: it is refused, and
  the refusal names web imports. A `corvint-corpus-input/2` manifest raises both bounds
  (DCP-V1-866). `require()` and computed `import()` calls in `.mts`, `.cts`,
  `.vue` and `.svelte` files are not counted. In the other file types a class or interface member
  named `require` or `import` can be counted by mistake; no import is hidden by that. Rebuild with the command above.

### CEM 1.0 hunk-revert limits (V1-1266)

- `cem verify --hunk-revert` (opt-in, `CEM-V1-088`/`089`) is the only source of the `held` tier.
  It reverse-applies one cited hunk in a disposable copy and runs the tests that the hunk's
  `test-claim` span declares. `cem verify --guarding-tests` (opt-in, `TCQ-V0-062`) is the producer
  step that finds those tests. It names the base tests in the hunk's own directory that were seen to
  fail with only that hunk reverted. It writes nothing and sets no tier.
- Both run under `go test` only. No other test runner is supported or qualified. A non-Go hunk is
  never held and never searched. The portable consumer (`interop/cem01-go`) does not re-execute.
- Both execute the target's test code with the caller's privileges and no filesystem
  confinement, as `go test` would. They also reuse the host Go module and build caches. Run them
  only on a change whose tests you would run yourself.
- The guarding-test search has these further limits:
  - It matches identifiers, so it over-approximates its candidates.
  - It looks only in the hunk's own directory. A guard in another package, such as `cmd/corvint`
    for `internal/...`, is not found.
  - It skips tests that the change itself adds.
  - Its bounds are 300 s per run and 1200 s in total.
- K1 fired. 0 of 95 non-mechanical Go code hunks were `held` in the first 30 dogfood changes after
  the step landed, and 0 of 3,790 in all 350 to 2026-10-20. The record is
  `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-20-V1-1266-hunk-revert-falsifier.md`.

### Ruby test provider in the workflow bundle (V1-1809)

The companion writer now emits `corvint-companion-bundle/3`: the `/2` core inventory plus
`corvint-ruby-test-provider` as a tenth binary, with its manifest row, `SHA256SUMS` line and one
smoke step that admits only its usage line (`CRB-V0-020`). Readers keep `/2` closed and readable. The
provider stays experimental and preview: RSpec execution is not qualified, and no `/3` bundle has
been built twice or qualified installed (`NOT_RUN`). Its reports and retained evidence now use the
shared `testevidence` ignore helper (`LPCV-V0-084`, `LPCV-V0-095` amended for V1-1811).

### Tasks pool source identity (V1-1586)

A pool may declare `allowedSources` and `defaultSource`, with a per-member `identity` command.
`pool acquire --source REV:TREE` outside the allow-list is refused `OUT_OF_SCOPE`
(`SOURCE_NOT_ALLOWED`); `pool confirm-safe` frees a member only when its identity reports the
default pair, otherwise it stays QUARANTINED with `SOURCE_DRIFT` or `SOURCE_IDENTITY_UNPROVED`.
`pool status` shows the last identity observation. Pools without these keys are unchanged; older
binaries refuse a store that uses them as `MALFORMED` (PSR-V0-081..086).

### Tasks slots compatibility (V1-1572)

- A corvint-tasks binary from before capacity slots (V1-1550; observed with `v1.0.0-rc.2`) refuses
  a store whose policy declares `slots`, or whose `pools.json` still holds a slot entry, as
  `MALFORMED` (unknown key) and writes nothing. Release every slot and publish policy without
  `slots` before running such a binary on that queue (`PSR-V0-080`).

### Decision 0523 recorded limits (V1-1267)

Under decision 0521 §2 and
[decision 0523](decisions/0523-cem-1-0-rc3-verifier-computed-support-2026-10-11.md), each item
below ships in rc.3 as a recorded limit. It is named here with its limit and is never reported as
qualified.

- Anchors (0523 P0): the verifier derives only the `id` and `path` anchor kinds. The Go-only
  `symbol` kind is not shipped.
- Receipt signing (0523 P1): consumers verify `dsse-ed25519` receipt authentication against
  caller-supplied trusted keys. No producer signs receipts; signing stays an operator step
  (`FPK-V0-036`).
- Hunk-revert runners (0523 P2): the `held` tier runs under `go test` only, as listed above. Every
  other runner is a recorded limit.
- Discriminating links (0523 P2): pre-mutation registration digests for `discriminating` links are
  a recorded limit, for Go only.
- Runner tickets (0523 §3): these ship as recorded limits and receive no further rc.3 capacity. Their
  runners and lifecycles are not qualified:
  - V1-0592: JavaScript/TypeScript, Python and Ruby runners.
  - V1-0593, except the `go test` runner: Rust, .NET and C/C++ runners.
  - V1-0594: JVM, Apple, Android and remaining supported domains.
  - V1-0612: Storybook `skipTags` qualification.
  - V1-0620: Nightwatch session-bearing native IDs.
  - V1-0622: Gradle isolated single-use daemon ownership.

Other scope changes (0523 §3):
- The `CEM-V1-006` "all main runners" matrix is decoupled from the V1-0595 wire freeze. Receipts are
  opaque digests on the wire, so runner breadth is a qualification limit, not a freeze input.
- V1-0632 is reduced to `verify`, `status` and `report` plus the portable consumer, and keeps the
  S3 refusals.
- V1-0596 promotion stays owner-blocked.
- The 0521 §2 blockers are unchanged, and none of P0..P4 closes one. They are `CEM-V1-008`
  independent consumers, owner promotion and device tuples.

Post-rc.3 (0523 §2): these are not in rc.3.
- frozen mutant-operator enumeration
- pinning the coverprofile as a Git blob
- the P4 evaluation run, which stays `NOT_RUN`

No rc.3 text says CEM "helps reviewers" or is "groundbreaking" until a first trial report whose
registration predates its first lane reads "met" under `CRT-V0-008`.

### What a `cem/1.0` ACCEPT does not establish (decision 0523 §6)

An ACCEPT does not establish any of the following:
- that any test ran, ran at this commit, or ran on these inputs
- that Corvint or the change author produced the map
- that receipt outcomes are genuine: a forged PASS receipt hashed into the map verifies
- that an anchor `verified` row covers its commit
- that a valid signature proves execution rather than who made the claim

P1 narrows the last two. Nothing in rc.3 removes the first three.

### Kill criteria (decision 0523 §5)

These are the criteria rc.3 is evaluated against. Only K1 is recorded as met at this writing, and
several are not yet measured:
- K1: under 25% of non-mechanical Go code hunks `held` across 30 dogfood changes after P2. The
  hunk-revert headline is then dropped from rc.3 text, and P0 ships alone. Met: the share is 0%,
  as noted above, so no rc.3 text carries the headline.
- K2: rubber-stamp and careful maps of one patch give the same `citation` block or the same tiers.
  P0 is then not done.
- K3: over 5% of 50 audited `held` witnesses are not behavioural test failures.
- K4: a stranger cannot produce and verify a `cem/1.0` map on a non-Corvint repository within one
  engineer-day with no Tasks store. The adoption claim is then withdrawn. The plain-criterion
  producer `cem-stable-plain-assembly/1` (`CEM-V1-240`, V1-1290) removes the hand-assembly step.
  Stranger time stays `NOT_OBSERVED`.
- K5: median dogfood change latency rises over 10% with P0 and P2 on.
- K6: native and portable `verdictSha256` differ on any public case.

[`docs/CHANGE-EVIDENCE-MAP.md`](CHANGE-EVIDENCE-MAP.md) carries the same §6 list and kill criteria
in its positioning section.

### Candidate status

The candidate is `FULL_COMMIT` `bd1b10330d7a40bfc01bebd32e988c476f4ae62b`, Corvint 1.0.0-rc.3
(build 203), the merge of pull request #228. The tag `v1.0.0-rc.3` points at the release-notes
commit whose only parent is that commit. At `FULL_COMMIT` the hosted release gates (run
44338922515) passed the linux/amd64 full gate, the interop gate, the N-1 replay as
`FIRST_RELEASE`, the selection baseline and the focused docs gates. The macOS full gate is
advisory; its 2026-11-17 failure at the same commit is the known `gokernel` timeout V1-5298.

The tag pipeline builds the release set at the tagged commit: `corvint`, `corvint-docs`,
`corvint-mcp`, `corvint-docs-mcp` and `corvint-update` for darwin/arm64, linux/amd64 and
linux/arm64, one `SHA256SUMS`, and the corvint archive gate's `verification-report.json`. Its
publish job stays off until the protected `release` environment and the build attestation exist
(`GHA-V1-040` to `GHA-V1-042`), so the owner publishes the prerelease from the build job's checked
artifact, unchanged. darwin/amd64 and windows/amd64 are not release artifacts.

Earlier rc.3 candidates in the archived history were never tagged. The first candidate, commit
`866a7fd52a3cd979f9fd038ecfa998e15111421c` (build 757), was built and checked on the owner
darwin/arm64 host (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-25-rc3-candidate-866a7fd5.md`) but never tagged: its full
gate was `NOT_RUN`. The next candidate, `6edb100b`, failed the full gate on linux/amd64 in
`host-adapter-test` (V1-2783). The owner approved running the full gate on the WSL linux/amd64 host
(chat, 2026-10-27: "a linux gate seems ok"); the archive, reproducibility, lifecycle, hostile,
replay and companion steps run on the owner darwin/arm64 host.

Like rc.2, rc.3 is unsigned: `SHA256SUMS` only, publisher identity `NOT_VERIFIED` (decision 0433).
`script/public-release-check` (core qualification, `PUB-V0-020`) is recorded `NOT_RUN` under the
decision 0382 amendment, and the V1-0019 untouched-repository validation of this candidate is
`NOT_RUN`.

## 1.0.0-rc.2 release candidate

`v1.0.0-rc.2` is the second 1.0 release candidate. It carries the fixes for the rc.1
untouched-repository failures: task context adds a selected file's paired test (V1-0431; its frozen
retrieval evaluation is still open), the harness records a harness failure instead of raising
(V1-0432), and the Corvint preregistration's loop target is a single-parent commit that adds no
sealed CEM (V1-0433). The next held-out repository for the V1-0019 evaluation is urfave/cli, with
the selection and release policy published before this candidate was cut. Governing rows are
screened for hidden or bidirectional Unicode and self-modified authority (V1-0414). `corvint-tasks` gains `submit`, `gate run` and `complete` (CAL-V0-015..017,
CAL-V0-024), plan preview and `claim --next` (CAL-V0-008, CAL-V0-014), scoped agent leases with
bounded preparation admission (#494), a continuous dispatcher with Claude Code, Codex and Gemini CLI
hosts (#431), typed escalations (#502), operator notes (#501), pool safe reuse with a supervised sweep
(#498), multi-repository programs (partial #354) and intent writes through a linked worktree
(V1-0325). The OpenCode adapter is ported to the OpenCode 2.0 plugin API, and host adapters name
their abstentions with degradation codes (V1-0746, V1-0767). Experimental, not part of the frozen
1.0 surface: the Go LSP context, the verified Core and Tasks updater with rollback, the CEM runner and
criterion evidence, the post-merge workflow and metrics companions, non-Go syntax impact, and the Pi
0.99.1 workflow.

Fixed before this candidate: defects that failed the hosted full gate on candidates `0ae3f88d`
(run 37358656556), `da78c157` (run 37381427566) and `7a83f52d` (run 37403195661). These were Windows
`cross-vet` failures (V1-0765, V1-0797, V1-0839), tests that assumed an unsymlinked `TMPDIR`
(V1-0840, V1-0842), darwin descriptor exhaustion in the Tasks change guard on a populated store
(V1-0841), and the S0E lingering-descendant shim running `/usr/bin/git` instead of the verifier's Git
on hosted macOS (V1-0846). Why rc.2 took four candidates is recorded in
`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-06-rc2-candidate-failures-root-cause.md`, and the gate ledger now runs every
unresolved package after a failed resolved batch (V1-0847, on `main` after this tag).

Known issues. The untouched-repository evaluation (V1-0019) ran on the published candidate, after the
stable-readiness record was built, and failed. Task orientation missed critical files that the
lexical baseline found: 6 files in 2 of 20 scored cases on urfave/cli, 9 files in 6 of 17 on the
Corvint repository and 1 file in 1 of 20 on the private beamfall/core repository. Change consequence
(0 misses in 18, 11 and 20 cases) and evidence-carrying completion (12 of 12 informative, no false
complete verdict, on each) passed. Of the 15 public missed files, 11 are documentation or other
non-Go files (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-06-v1-0019-rc2-runs.md`). 1.0 final stays gated on V1-0019.
On darwin, a lease commit on a store larger than the descriptor budget still re-reads the
over-budget stat tuples under the writer lock (V1-0845); `os/exec` pipe-drain bounds of one second can
fail a successful child on a saturated host (V1-0391); and the hosted release-gate workflow still
stops at the first failed step (V1-0848). Fixes for all three are reviewed and land after this tag.
Load- and timing-sensitive test failures are tracked under one umbrella (V1-0849). GitHub issues
#622 to #628 (Tasks dispatch, claim admission, batch refine, detached attempt runs and pool member
configuration) are open against this build. The remaining 1.0 blockers are listed under the `v1-0`
release in the task store.

The published prerelease is `Corvint 1.0.0-rc.2 (build 360)`, commit
`b7b212050dd10811a4dc78e2ed118edce0e91775`, built from a clean GitHub clone of `origin/main` at that
commit, which is on its first-parent chain. The full gate passed at that commit on the owner
darwin/arm64 host, and the hosted release-gate run 37466658604 passed on the same commit: full gate
on ubuntu-24.04 and macos-15, interop gate, focused documents, companion release, and the linux
amd64 lifecycles. `script/release-checklist --pre-promotion` reports `native-runtime`, `go-archive`
and `full-gate` PASS. The archives were built twice byte-identically (5 of 5), `SHA256SUMS` verified
independently, and the four Darwin/Linux archives are published with `SHA256SUMS` and
`verification-report.json`; the Windows zip is emitted but not a qualified target. The install
lifecycle passed in same-bytes mode and as the N-1 upgrade from 1.0.0-rc.1 (build 163), with
rollback, on darwin arm64, darwin amd64 (Rosetta 2), linux arm64 (the local `golang:1.27.1`
container, not native hardware) and linux amd64 (the hosted run). The three Core host tuples passed
on darwin arm64 and linux amd64. The hostile regression matrix passed on darwin arm64, linux arm64
and linux amd64, with `memory-resident` `NOT_COVERED`, and the CCF-V1-007 N-1 replay passed on darwin
arm64. A stable-readiness record (`SRR-V1`) bound to this candidate was built and verified before the
tag. It records every gate and platform row as PASS except the untouched-repository row, which is
`NOT_RUN` as described above. Signing, native performance (owner-cancelled, GOC-V0-005) and the
owner toolchain-review row are `NOT_RUN` under decision 0420; a comparison before the tag found that
the recorded toolchain, go1.27.1, is the newest Go 1.27 release. It is unsigned, with publisher
identity `NOT_VERIFIED`.

## 1.0.0-rc.1 release candidate

`v1.0.0-rc.1` is the first 1.0 release candidate. It freezes the Core surface: every frozen Core
mode is compared with a structural golden (V1-0337), refusals share one classification and their
stripped codes are emitted (V1-0284, V1-0336), nested Core enumerations have a register, and the
CCF-V1-007 N-1 replay runs every frozen mode under v0.8.1 (V1-0285, V1-0350). Git reads in `corvint`
are hermetic: runners run isolated, signal their process group before reaping, and refuse a promisor
object rather than fetch it (V1-0284, V1-0361, V1-0373). The three Core host tuples are qualified on
this build with retained runner reports (V1-0016, `HLQ-V1-008`). A candidate-bound stable-readiness
record replaces the alpha checklist semantics for 1.0 (`SRR-V1`, `corvint-readiness-record`,
decisions 0420 and 0422). Application flow proof ships as the `corvint-mcp` flows tool profile
(decision 0385, `AFU-V1`). `corvint-tasks` is built in tree as a separate companion binary (decision
0397). It gains a one-receipt authority cutover and external-agent leases with scoped parallel
claims (`CAL-V0`, `docs/specs/corvint-tasks-agent-leases-v0.md`). New production Go paths are
AGPL-3.0-or-later as `LICENSING.md` says (V1-0380); the frontier command files keep an
owner-approved Apache-2.0 exception (V1-0379). A stranded trace left by an amend or rebase is
quarantined by `migrate-traces` (V1-0144, `LTPM-V0-012`). The README describes a 1.0 release
candidate, not an experimental alpha. Pre-1.0 bug batches cover context, the console, CEM, the
dogfood workflow, the affected planner and the host adapters; `go-product` CI runs as four test
shards (V1-0357), and a hosted release-gate workflow exists (decisions 0415 and 0420). The
`cmd/corvint` tests compile for `GOOS=windows` again (V1-0399). Defects that failed the hosted full
gate on earlier candidates are fixed: two test races (V1-0427, V1-0428), analyzer-go darwin tests
that required the owner host's Homebrew Go (V1-0429), and gate scripts that assumed BSD `stat` and a
particular awk evaluation order, which failed on GNU/Linux (V1-0430).

Known issues that block 1.0 final. The untouched-repository evaluation (V1-0019, `PRS-V1-008`)
ran on this build and failed. On go-chi/chi, task orientation missed a critical file in 3 of 20
scored cases, while change consequence (19 cases) and evidence-carrying completion (12 of 12 cases
informative, no false complete verdict) passed. On the private beamfall/core repository,
orientation missed in 1 of 20 cases, while consequence (20 cases) and completion (12 of 12) passed.
Every miss is a test file: context without a named subject scores lexical rows flat and adds no
paired test (V1-0431). The run on the Corvint repository aborted before scoring: its completion
target range adds a sealed CEM, which `dogfood change` refuses (V1-0433), and the harness then
raised instead of recording a harness failure (V1-0432). The owner chose to publish rc.1 with these
results; the fixes land in rc.2, which is evaluated on spf13/cobra as the next held-out repository.
`corvint context` admits only root-level instruction files as governing, so a nested `AGENTS.md` in
the subject's own directory is not cited (V1-0411). Hidden or bidirectional Unicode in governing
documents is not flagged (V1-0414). The source tree's `integrations/compatibility.json` still names
the 0.8.1 host-lifecycle reports; the rc.1 reports and entries land on `main` after the tag (#299).
The remaining 1.0 blockers are listed under the `v1-0` release in the task store.

The published prerelease is `Corvint 1.0.0-rc.1 (build 163)`, commit
`b967f6bbe33c5eba367a07d7eeb2bd1e372e9162`, built from a clean GitHub clone of `origin/main` at that
commit, which is on its first-parent chain. The full gate passed at that commit on the owner
darwin/arm64 host, and the hosted release-gate run 36351494735 passed on the same commit: full gate
on ubuntu-24.04 and macos-15, interop gate, focused documents, companion release, and the linux
amd64 lifecycles. `script/release-checklist --pre-promotion` reports `native-runtime`, `go-archive`
and `full-gate` PASS. Earlier hosted runs on candidates c9019c4, 7075454 and aaaca01 failed on the
defects listed above, which were fixed before this candidate. The archives were built twice
byte-identically (5 of 5), `SHA256SUMS` verified independently, and the four Darwin/Linux archives
are published with `SHA256SUMS` and `verification-report.json`; the Windows zip is emitted but not a
qualified target. The install lifecycle passed in same-bytes mode and as the N-1 upgrade from 0.8.1
(build 82), with rollback, on darwin arm64, darwin amd64 (Rosetta 2), linux arm64 (the local
`golang:1.27.1` container, not native hardware) and linux amd64 (the hosted run). The three Core
host tuples passed on darwin arm64 and linux amd64. The hostile regression matrix passed on darwin
arm64 and linux amd64, with `memory-resident` `NOT_COVERED`, and the CCF-V1-007 N-1 replay passed on
darwin arm64. A stable-readiness record (`SRR-V1`) bound to this candidate was built and verified
before the tag. It records every gate and platform row as PASS except the untouched-repository row,
which is FAIL as described above. Signing, native performance (owner-cancelled, GOC-V0-005) and the
owner toolchain-review row are `NOT_RUN` under decision 0420; a comparison before the tag found that
the recorded toolchain, go1.27.1, is the newest Go 1.27 release. It is unsigned, with publisher
identity `NOT_VERIFIED`.


## 0.8.1 prerelease

`v0.8.1` makes the daily change-evidence path run from the installed binary. `corvint dogfood
change`, `check` and `seal` now work in any repository outside Corvint's own tree (V1-0236); an
installed 0.8.0 refused `dogfood change`. A first pass whose CEM sidecar is still untracked reports
`local-outcome: record-index-failed` instead of `complete: true` (V1-0175). Re-citing onto an
already cited map prints the delete-and-rerun step (V1-0174). The reviewer command in DOGFOOD.md
section 6 names the sealed map and the bind commit (V1-0180). The daily subverbs' refusal and step
codes are owned by `daily-change-evidence-workflow-v0` (`DCW-V0-020`). A Core-only release candidate
assembles without companion input (V1-0229, `PRS-V1-005`). `corvint work` and `gitstatus` name their
refusal reasons and bind a symlinked `--corvint-executable` (#156, #157). The OpenCode adapter
registers nothing outside a Git repository and keeps expected file-change refusals off the terminal
(decision 0378). The release checklist's tag row accepts the notes commit on the gated HEAD
(V1-0223). A `host-lifecycle-qualification-v1` runner checks exact host tuples, and its intent
is accepted with retained runner reports required (decision 0381); its first results, for 0.8.0,
predate that rule and are stale for 0.8.1, so V1-0016 stays open. The 0.7.0 to
0.8.0 N-1 upgrade is qualified (V1-0190), and opt-in reciprocal rank fusion is specified (V1-0219).
Two test fixes restore main's `go-product` CI (#166).

The published prerelease is `Corvint 0.8.1 (build 82)`, commit
`1281e2695ee87ff29009a97f913a0e6f0d0f530d`, built from a clean GitHub clone of `origin/main` at that
commit, which is on its first-parent chain. The full gate passed at that commit and
`script/release-checklist --pre-promotion` reports `native-runtime`, `go-archive` and `full-gate`
PASS. The first gate attempt, at `2a8d1ec` (build 81), failed on a cancellation race in the
`dogfood-measure` test and then on a stale work-queue obligation count in `internal/lrfrepo`; #166
fixed both, and the release moved to its merge. The archives were built twice byte-identically
(5 of 5), `SHA256SUMS` verified independently, and the four Darwin/Linux archives are published with
`SHA256SUMS` and `verification-report.json`; the Windows zip is emitted but not a qualified target.
The install lifecycle passed in same-bytes mode and as the N-1 upgrade from 0.8.0 (build 65) on
darwin arm64, darwin amd64 (Rosetta 2) and linux arm64 (the local `golang:1.27.1` container, not
native hardware); linux amd64 is `NOT_RUN`, as no amd64 host or image was available. The hostile
regression matrix passed on darwin arm64, with `memory-resident` `NOT_COVERED`. Native performance
stays `NOT_RUN` (owner-cancelled, GOC-V0-005), and the optional companion and
installed-qualification gates were not run. Not produced: no task-store release is promoted at
publication; no post-commit CEM binding covers this range. It is unsigned, with publisher identity
`NOT_VERIFIED`.


## 0.8.0 prerelease

`v0.8.0` is the "dependable integrations and operations" step. It freezes the Core command, wire
and migration contracts and the minimum portable proof wire, and ratifies Core and companion scope
(decision 0373). `prove` emits the `cem/v1` predicate; a digest-pinned CI verifier checks a CEM
offline, and a content-addressed receipt bundle carries its own offline verifier. Failure
reproductions export as bounded replayable bundles, and a citation plan that does not match the
prepared map is refused. Context gains opt-in ranking inputs: an identifier graph with personalized
PageRank, doc-comment role lines, recency, blame and ownership, gopls definition/reference expansion
as external evidence, line-budgeted span rows, and compact evidence summaries with exact drill-down.
Task mentions now anchor prompt context, governing-instruction paths reach task orientation, and
routing floors idf at 2.0. `corvint affected` names changed Go packages without tests as unknown
scope, reports changed units with no selectable test, treats `testdata` as fixture data and selects
the packages that name a changed path. The daily change-evidence adopter path ships with workflow
recipes, a console pane from changed hunk to recorded verification, a read-only handoff receipt that
re-resolves or reports drift, and packet coverage in dogfood and witness receipts. `corvint-mcp` pins
Git at start and executes the official schema; an opt-in `--tool-profile task-review` adds
`corvint.context` and `corvint.cem.report` while the default stays at three tools (decision 0374).
Linked worktrees share the clean index snapshot. The evidence-provider authoring kit is versioned
with two-transport conformance, and the release checklist has a `--pre-promotion` mode and accepts a
Core-only candidate. The build number is provenance, not order (decision 0375). DCW-V0-018/019,
AFP-V0-021 and the receipt-bundle intent are owner-accepted (decision 0376).

The published prerelease is `Corvint 0.8.0 (build 65)`, commit
`31d68b4adeb434bad5002be9ec534e932f4d5b7e`, built from a clean GitHub clone of `origin/main` at that
commit, which is on its first-parent chain. The full gate passed at that commit and
`script/release-checklist --pre-promotion` reports `native-runtime`, `go-archive` and `full-gate`
PASS. The archives were built twice byte-identically (5 of 5), `SHA256SUMS` verified independently,
and the four Darwin/Linux archives are published with `SHA256SUMS` and `verification-report.json`; the
Windows zip is emitted but not a qualified target. The install lifecycle passed in same-bytes mode
and as the N-1 upgrade from 0.7.0 (build 46), with `upgrade-b` reporting `packet=changed` under the
amended SOP-V0-003, on darwin arm64, darwin amd64 (Rosetta 2) and linux arm64 (the local
`golang:1.27.1` container, not native hardware); linux amd64 is `NOT_RUN`, as no amd64 host or image
was available. The hostile regression matrix passed on darwin arm64, with `memory-resident`
`NOT_COVERED`. Native performance stays `NOT_RUN` (owner-cancelled, GOC-V0-005), and the optional
companion and installed-qualification gates were not run. Not produced: the task-store `v0-8`
release is not marked candidate or promoted, because its predecessors `v0-5` to `v0-7` were never
promoted; no post-commit CEM binding covers this range. It is unsigned, with publisher identity
`NOT_VERIFIED`.

## 0.7.0 prerelease

`v0.7.0` is the "portable proof and inspectable workflows" step on the decision 0331 public
history: the first release whose source, build count and tag all live on that lineage. Over the
reapplied 0.6.0 source it adds a versioned `cem/v1` in-toto predicate that binds base and patch,
Git-native CEM anchoring through a notes ref and trailer provenance, frozen OCM V0 conformance
vectors, and four new test-claim qualifiers (patch coverage from a local coverprofile, bounded hunk
mutation as a `discriminates` witness, environment variants with a same-SHA flake qualifier, and a
deterministic mechanical-hunk classifier) while the CEM seams stay stdlib-only. Context packets
preserve repository anchors verbatim in lexical queries and carry a trust class per cited source so
a tainted row never satisfies a basis. External evidence gains a generated evidence kind, an
optional provider capabilities declaration, a deleted verification state and
`affected --provider-command` (issue #64). Admitted learned traces export as SKILL.md skills;
adapters re-pin across host compaction through PreCompact and PostCompact hooks; the OpenCode
legacy profile is verified at HEAD. Stable operations, recovery and security are qualified, the
install-lifecycle and hostile-regression scripts are wired into `make`, hostile case-fold paths and
read-only verbs are pinned, the work queue admits Corvint's own `decision-0046-v0` mapping, and the
gate ledger keys resolved packages per package across worktrees, and the Claude Code plugin (0.2.3) and OpenCode package (0.2.7) versions advance with their shipped content. Four chore batches close the
smaller defects and load-dependent tests recorded in the task store.

The published prerelease is `Corvint 0.7.0 (build 46)`, commit
`41f2b68934ce0d7b2ee6f0b22e31dab41ddffa25`. The full gate passed at that commit, the archives
were built twice byte-identically, and the four Darwin/Linux archives are published with
`SHA256SUMS` and `verification-report.json`; the producer also emits a Windows zip, which is not a
qualified target. The install lifecycle passed on darwin/arm64 in same-bytes mode and the hostile
regression matrix passed there; linux/amd64, linux/arm64 and darwin/amd64 lifecycles are `NOT_RUN`.
A real cross-version lifecycle from the 0.6.0 build-90 binary fails SOP-V0-003's byte comparison
at `upgrade-b`, because 0.7.0 adds the additive `governance_refused` list and per-evidence `trust`
field to the context packet; that report and the packet diff are retained with the release. Native performance stays
`NOT_RUN` (owner-cancelled measurement, GOC-V0-005). The release source was a clean local clone of
the integration branch at that commit rather than a GitHub clone, because nothing was pushed before
tagging. Not produced: the task-store `v0-7` readiness criteria remain unmet and the release is not
marked candidate or promoted; no post-commit CEM binding covers this range; sealed correctness and
cost benchmarks and genuine Beamfall workflow evidence are absent, so DCW-V0-006 stays unqualified.
It is unsigned, with publisher identity `NOT_VERIFIED`.

## 0.6.0 prerelease

`v0.6.0` selects decision 0332’s one-binary local workflow: task orientation, change consequence
and evidence-carrying completion. The nineteen historical use cases retain their original claims;
the three new jobs remain `UNPROVEN`. Optional companions and formal FULL host authority remain
separately qualified.

The published prerelease is `Corvint 0.6.0 (build 90)`, commit
`a03321028e0254bb8d554a2ca1b70e4349568e5e`, on the history that predates decision 0331. The full
gate passed at that commit, the archives were built twice byte-identically, and the four
Darwin/Linux archives are published with `SHA256SUMS` and `verification-report.json`. Installed-host
lifecycles ran on Codex 0.153.2 and Claude Code 2.1.267 against loopback model fixtures only.
Genuine Beamfall workflow evidence, sealed correctness/cost benchmarks and the CEM binding for the
build-90 fix were not produced, so DCW-V0-006 is unqualified; native Linux/arm64 still reports
environment-dependent test failures. It is unsigned, with publisher identity `NOT_VERIFIED`.

This source was reapplied onto the decision 0331 public history, where the Git-derived build count
restarted at 1. A binary built from `main` therefore reports a different build number and is not
the qualified build-90 artifact.

## 0.5.0a3 experimental alpha

`v0.5.0a3` integrates every GitHub issue open after `v0.5.0a2` (decision 0329): #53 behavior-contract
provider records and variation reconciliation frontiers, #54 criterion-level falsification controls
for browser behavior contracts, #55 OpenCode file-change events under bursts and unadmitted
suffixes, #56 redaction and rejection of sensitive input values in browser runtime evidence, and
#57 authoritative affected-test planning from explicit dirty-worktree snapshots. It also carries
`main`'s gate ledger, which records one full-gate pass per distinct content. It retains `v0.5.0a2`'s
unsigned prerelease, four non-Windows CLI archives and no-promotion boundaries; no companion is
attached because no exact-candidate companion qualification was run.
The candidate also fixes thirteen defects found by a pre-release audit: `dogfood-ocm`,
`taskman-fixture` and `corpus` now report output-write failures with an error envelope, and a
`--root` preamble refuses an option-like value; context-index authority citations bound a cited
line range to the target's length, a shard writer closes its file once, and a truncated symbol
window table is refused; sensitive-input redaction applies longer values first so a shorter
sensitive value that prefixes a longer one no longer leaks its tail, Vitest reports and external
config inputs are read under fixed bounds, the readiness probe honours cancellation, and the
qualified reporter tolerates a moved cached module; behavior falsification counts only executed
controls toward complete vocabulary, frames workspace digests by file length, gives every receipt at
least the validator's accepted size, and refuses a wall-clock budget inside the cleanup reserve;
the documentation-corpus behavior adapter separates reverse-link keys with NUL (which now also
appears in `lost_reverse_links` strings), names the test in each `missing-reverse-link`
diagnostic, surfaces an encode error as a digest mismatch, and emits only bundles its own validator
accepts. The analyzer schema moves to `corvint-analyzer/73`.

No retrieval, host, editor or command is promoted by this version change. Native performance remains
unmeasured, publisher identity remains `NOT_VERIFIED`, live Playwright `/2` and external MCP host
qualification remain `NOT_RUN`, and local qualification does not substitute for hosted CI. Exact
availability and platform claims come only from this version's attached assets and qualification
evidence; the detailed active scope is in `docs/RELEASE-NOTES-alpha.md`.

## 0.5.0a2 experimental alpha

The owner selected `v0.5.0a2` for the issue #49 release (decision 0328). It retains `v0.5.0a1`'s
unsigned prerelease, four non-Windows CLI archives, separately qualified macOS arm64 companion and
no-promotion boundaries. The companion carries the `corvint-js-test-provider` fix and regression for
ordinary Playwright `devices['Desktop Chrome']` project spreads while preserving issue #50's stricter
bundled-browser revision, manifest, path and executable-digest qualification.

No retrieval, host, editor or command is promoted by this version change. Native performance remains
unmeasured, publisher identity remains `NOT_VERIFIED`, and local qualification does not substitute
for hosted CI. Exact availability and platform claims come only from this version's attached assets
and qualification evidence; the detailed active scope is in `docs/RELEASE-NOTES-alpha.md`.

## 0.5.0a1 experimental alpha

The owner selected `v0.5.0a1` for the integrated candidate (decision 0327), superseding the
unperformed `v0.4.0a4` publication target. It remains an unsigned prerelease with publisher identity
`NOT_VERIFIED`, four non-Windows CLI archives and only a separately qualified optional companion.
Historical entries below retain their original versions; no feature or retrieval promotion follows.

This public prerelease candidate uses the native Go engine. The Python engine, live oracle and
wheel are retired under decision 0088. The owner cancelled the paired Python performance retry;
that unrun experiment is not a release prerequisite or a successful measurement. No Rust runtime
is included. Versioned CLI archives and the optional workflow bundle are usable only where the
exact release's attached artifact and installed qualification evidence says they were tested.

The optional macOS arm64 workflow bundle (`corvint-companion-bundle/2`) contains nine Go tools and
five raw agent-host package trees (Codex, Claude Code, Gemini CLI, OpenCode, Pi); every host tree
is labelled `FALLBACK` and none is qualified `FULL`. The VS Code extension is deferred and is not
in the bundle. Other workflow-bundle platforms and Windows CLI shipment remain outside this
release set. Dashboard, ticket-management and live test integration remain experimental
requirements under `docs/specs/public-release-v0.md`.
The task manager's autonomous dispatcher and process runtime remain unavailable.

Retrieval (`query`, `context`, learned task traces) is experimental and unqualified. The last
held-out qualification attempt, blind-v6 on 2026-09-17 under decision 0307's competition-relative
alpha bar, ran on the separate retrieval cycle line (`c31d928e`, not integrated here) and failed:
top-5 task success 0.571 against the exact-search baseline 0.343, abstention 5/10 and mean latency
7.19 s met the bar, but 7 of 36 must-exclude checks were hit. No sealed held-out partition remains.
The engine in this release has no held-out retrieval qualification of its own; ranking and
abstention are not a release claim.

The default CEM profile trusts the local Git executable and object database plus a stable
same-user operating-system boundary. It does not universally authenticate hostile object-store
mutation; the separately qualified protected profile must not be presented as a default guarantee.
Performance, FULL integration and workflow promotion remain separate evidence claims. Local checks
do not constitute a successful hosted CI run; consult the tagged revision's hosted workflow record.

Checksums verify integrity, not publisher identity. Publication status comes from the versioned
release and its owner receipt; this document does not assert that publication occurred.

The per-surface PUB-V0-007 detail (experimental features, qualified platforms, trust boundary,
performance and hosted CI) is in `docs/RELEASE-NOTES-alpha.md`.

### Verification

Go-only commands that apply to this candidate; no wheel, Python oracle, or Rust check exists
(decision 0088; `tools/release_artifact.py` and `requirements/release-build.txt` were removed by
`54735d98`, 2026-09-11):

```sh
test "$(GOTOOLCHAIN=local go env GOVERSION)" = "go1.27.1"
GOTOOLCHAIN=local go test -count=1 -timeout 30m ./...
GOTOOLCHAIN=local go vet ./...
(cd interop/cem01-go && GOTOOLCHAIN=local go test -count=1 -timeout 30m ./... && GOTOOLCHAIN=local go vet ./...)
```

```sh
PATH=/opt/homebrew/Cellar/go/1.27.1/bin:$PATH GOTOOLCHAIN=local make go-archive-gate
script/release-checklist
```

`make go-archive-gate` (`script/go-archive-gate`, ~6 minutes, needs a clean tree and the pinned
`go1.27.1` toolchain) hermetically builds and verifies the five release archives plus
`SHA256SUMS` and `verification-report.json` (`docs/specs/go-archive-gate-v0.md`,
`ARTIFACT-GO-V0-001..007`). `script/release-checklist` is read-only (it never builds, tags, signs,
publishes, or promotes) and reports `native-runtime`, `native-performance`, `go-archive`, `tag`,
`publication`, and `promotion` rows; it carries no `wheel-integrity` or `packet-5` row for this
candidate (`docs/specs/release-artifact-integrity-v0.md`).

## Development history since v0.4.0a3

The following records describe earlier development and measurements, not fresh `0.4.0a4`
qualification. Original revision and version identities are retained. Decision 0088 supersedes
Python/wheel and Packet 5 retry prerequisites below.

### What shipped

- Packet 5 retry preregistration and the checklist row that can bind it (decision
  `0085-packet-5-retry-preregistration-2026-09-11.md`): `conformance/perf-v0` admits scoped
  `corvint-perf-v0/2` manifests by raw digest, refuses overrides for them, and writes
  `corvint-perf-report-v0/2` receipts with `slicePerformanceStatus`; cold-corpus index-building
  and query rows are `REPORTED` beside the binding snapshot-present rows (decisions 0048 item 1
  and 0084); four snapshot-present grants are ratified for the Corvint mirrors;
  `script/release-checklist` binds a formal result to `HEAD` by source identity
  (`ARTIFACT-RDY-V0-002` amended) instead of a candidate revision no commit can equal.
- **Expert-panel decisions 0057 to 0064** (`docs/decisions/0057-*.md` to `0064-*.md`, memos under
  `docs/reviews/`): unruled-suffix impact is disclosed rather than refused; the learning loop gets
  an evaluation gate, retention and a wider secret screen (decision 0058); the extension surface is
  embedded data with an exact adapter bound; the parity runner isolates per case; Windows is a
  deferred target; the live test provider sits behind a containment interlock (`GLTP-V0-044`);
  vocabulary rows carry a citation check in `prove`; the add-on portfolio is sequenced after this
  tag with one positioning falsifier.
- **Documentation as searchable evidence** (decision 0065): documentation suffixes are indexed,
  placed after the fifth code row (`TCP-V0-013`), and LFS pointers are excluded.
- **`context` ranking**: the lexical slot ranks by BM25 over body, path and whole-identifier
  fields (`TCP-V0-014`, decision 0066 accepted); one query-time `test` row links tests and code
  (`TCP-V0-015`, decision 0067 proposed, its trace2code loss disclosed); the packet withholds its
  rows on an unsupported conjunction of the task's names and reports `coverage.answerability`
  (`TCP-V0-016`, decision 0068 proposed); read-only `context defs|refs|grep` lookups over the
  snapshot (`TCP-V0-017` proposed); an opt-in ranking recipe behind `CORVINT_CONTEXT_RECIPE`
  (`TCP-V0-018` proposed) whose `r` and `r+anchor` variants are falsified and whose code-first
  variant awaits a held-out run (decision 0071). The default packet order is unchanged by the
  proposed clauses.
- **Index storage**: the Index Snapshot spec is accepted with automatic refresh (decision 0049,
  `IDX-SNAP-V0-011..012`); an opt-in sectioned snapshot (`IDX-SNAP-V0-014`) and the zero-copy
  Corvint Pack with block verification and a co-change section (`IDX-SNAP-V0-015`,
  `CORVINT_SNAPSHOT_FORMAT=pack`) are prototypes; decision 0069 makes the pack the storage direction.
  Harness events can share one repository observation (`GPK-V0-058`,
  `CORVINT_HARNESS_SHARED_OBSERVATION=1`); a snapshot miss reuses the loader's observation.
- **Measurement**: the retrieval bench reports a baseline ladder (`grep`, `grep-ident`, `bm25`
  over `all` and `ident` terms, `context`), paired bootstrap intervals, repository folds,
  registration digests and per-arm latency; decision 0070 makes that the promotion gate for
  ranking lanes and declares the v2 positives development data.
- **Impact and record**: copy and rename range members and a changed `.gitignore` are admitted
  (decision 0050, `GPK-V0-049..050`); the tail reserves test-convention evidence; range refresh
  per decision 0049.
- **`prove`**: a replayable mutation-witness prototype with offline DSSE verification; the
  syntax-row falsifier and drift gate (decision 0063).
- **Platform and adapters**: every host hook fits its deadline and agrees on the prompt bound;
  injected repository data is framed as untrusted on every host; process groups own their umask
  and reap hook groups; quiescence proofs pin the leader's start-time identity; cold start fails
  closed on unknown TypeScript runners.
- **Gate**: every `path:line` citation in `docs/specs` and `docs/agent-memory` is checked; a
  requirement id that survives only as a table row fails the gate; analyzer permutation gates are
  sharded; the seven-command `GPK-V0-017(d)` manifest is preregistered and measured once.

### Wave 14-15 (2026-09-11/12): security hardening, agentic-completeness verbs, and public-alpha wiring

This range's ~760 unmerged commits (integration branch `integration-lanes-2026-09-12`) are
dominated by the public-alpha push. Security-relevant fixes, new CLI surface, and the decisions
that govern them are grouped below; narrower internal repairs are in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md`.

**Security hardening (descriptor-safe reads, symlink/FIFO refusal, `.git` case-folding):**

- Bounded CLI file reads (`FPK-V0-012/021/024/031`) now lstat the path, open no-follow and
  nonblocking, and re-check the opened descriptor's identity with `fstat` before any content read,
  so a FIFO or a symlink swapped in after the check is refused rather than blocking or misread.
- The test-validity MCP bridge and CLI reader (`MTV-V0-003/006/007`, `LPCV-V0-051`) adopt the same
  no-follow/nonblocking/pinned-parent-descent pattern, closing an outside-read gap reachable
  through a leaf or parent symlink swapped in after the existing same-file check but before `fstat`.
- The test-validity MCP bridge refuses any path segment equal to `.git` under case folding
  (`MTV-V0-003`): on a case-insensitive Darwin volume, a `.GIT/HEAD` receipt argument previously
  passed the case-sensitive segment rule and read `.git` content.
- `internal/projectpath` now proves symlink containment for an absent path suffix (resolving the
  root, the nearest existing ancestor, and each missing component's dangling-link chain) instead of
  an unsafe lexical fallback; this closes the same gap in both the native host adapter and the
  unplanned-read classifier (`AHI-014`, `URE-V0-001`).
- Depsource's external reads (module downloads, ziphash verification) enforce their declared memory
  bounds: Git stdout is capped at 8 MiB during command execution, and ziphash records are verified
  through a 1025-byte limiter that maps an over-cap record to the existing abstention
  (`DSE-V0-002/004/009`).
- The analyzer source traversal under the Darwin sandbox (`ACC-V0-002`) no longer leaks a file
  descriptor on a successful multi-level traversal or on a failed first-component `Lstat`; both
  paths now close explicitly rather than relying on process exit.

**Bug fixes:**

- OCM requirement enumeration is fence-aware (`OCM-V0-001`): a `## ` line inside a fenced code
  block no longer ends the Requirements section, and a bare `##` does. Comment masking now tells a
  JavaScript regex literal from division (`OCM-V0-005`), so a quote inside `/'/` cannot unmask a
  later commented-out test as a live claim.
- Work-source Git/pipe-drain timeouts are now finite hang detectors (10 minutes / 1 minute) and
  both expiry causes map to `INPUT_LIMIT`; previously a pipe-drain wait-delay error was
  misclassified as `SOURCE_UNQUALIFIED` (`WQO-V0-015/032`).
- `WQO-V0-042` native-index Go import resolution now walks every tracked `go.mod`, selects the
  longest module-path prefix, and refuses external, ambiguous, or cross-nested-module imports
  instead of inventing repository neighbours for a work-queue collision.
- CEM's cumulative Git-command deadline is now an explicit 30-minute hang detector rather than a
  fixed ceiling that could fail a slow-but-legitimate large CEM under host load (`GPK-V0-003`,
  `CEM-GO-003`).
- `dogfood event` no longer blocks past its own deadline waiting on an uncancellable in-memory
  index compile after a snapshot miss; it now aborts and reports `dogfood-event-deadline`
  (`LCP-V0-008`).
- Host adapter deadlines for Claude Code, Codex, and Gemini CLI are now derived from each host's
  declared kill timeout minus a fixed reserve, with a Go-side watchdog, so a slow hook call is
  reported by Corvint before the host force-kills it rather than after (`AHI-017/018`).
- `LookupTreeEntry` and `CanonicalDiff` (`internal/cem/gitauth`) now re-hash every tree and blob
  body they read from Git against the identity they read it under, closing a substitution gap where
  a mislabeled nested tree or diff blob was previously accepted (`CEM-CB-023/024`); Git's own
  `100664`-to-`100644` mode normalization is preserved separately for verified raw tree reads
  (decision 0126).
- `script/go-archive-gate` removes any pre-existing private build witness before building, so a
  failed witness write can no longer let a stale witness from a prior run pass the gate
  (`GAG-V0-007`).
- Answerability's `supported` marker now names the first three best-supporting indexed sources and
  their exact `supports`/`lacks` sets instead of an unsupported bare claim (`TCP-V0-016`, decision
  0146, amending decision 0068).
- The `context` task-context packet now reports `subject.evidence_gap` when the index could not pin
  a subject's `blob_hash`, instead of silently omitting the field (`TCP-V0-005`).
- Five scoped bug-hunt fixes: Go `//line` directives are now ignored when computing physical
  change-witness spans (`CWR-V0-014`); a JSON decoder that admitted a truncated semantic proposal
  document past its container-continuation check now requires a complete value (`SEG-011`); an
  integer-overflow and negative-cost bypass in semantic-escalation cost budgeting is closed
  (`SEG-015`); returned candidate slices are now cloned so caller mutation cannot corrupt the
  cached derivation ledger (`SEG-017`); and observation-ledger repair now drops an unterminated
  tail row without discarding the successfully appended event ahead of it (`SOL-V0-003`).

**New and changed CLI / wire contracts:**

- `corvint test-validity [--receipt FILE]` is a new experimental verb presenting Go and JavaScript
  test-run and per-test results through one shared projection (`LPCV-V0-051`); it also now accepts
  a completed Go live-session-event document, not only a JavaScript provider document, and refuses
  an unknown or ambiguous receipt kind with `invalid-test-validity-receipt`.
- Eight new experimental verbs ship under decision 0089: `depsource`, `lease`, `calibrate`,
  `necessity`, `answerability`, `surprise`, `reads`, and `kernel`. All are intent `proposed` /
  delivery `experimental`, and none is consumed by an existing capability; two harness call sites
  (`unplannedread.HookPostTool`, `compactionkernel.InjectionBlock`) were later wired behind
  operator opt-ins only (decision 0099). A prototype `symbol` verb from the same assessment was
  deleted rather than shipped, because `corvint context defs|refs|grep` already answers the same
  question with blob-pinned evidence.
- The unaccepted `lane-plan` command is retired: its interception, help entry, command inventory
  row, CLI implementation, tests, and the proposed Lane Plan V0 spec are removed (decision 0156);
  `work observe` and `work propose-wave` are unaffected, and the removed `LPL-V0-001..016` IDs are
  historical, not accepted obligations.
- Root and per-topic CLI help now lists `adapter`, `dogfood-ocm`, and `witness` (previously absent
  from help and the invalid-choice inventory), and `dogfood-ocm` argument-parsing failures use the
  shared argument-error renderer, exiting 2 with `invalid-arguments` (`GPK-V0-059`).
- A separate `corvint-docs-mcp` stdio server ships automatic docs draft/consume (`SDD-V0-006`); the
  frozen three-tool `corvint-mcp` profile (decision 0103) is untouched, and the test-validity
  projection reaches MCP through its own descendant profile rather than widening that frozen one
  (decision 0147).
- Local Git-status exclude handling is confirmed unchanged behavior, not new policy (decision
  0158): no wire, receipt, or digest change.
- Range impact gains a scoped untracked-path allowance (decision 0142).

**Public alpha and release readiness:**

- At the 2026-09-12 preparation snapshot, decision 0107 had chosen the optional companion's
  `corvint-taskman` license (AGPL-3.0-or-later), while the separate repository still lacked committed
  `LICENSE`/`PROVENANCE.md`; the companion gate therefore refused at the notices step in that snapshot.
- Decision 0108: the `0.4.0a4` alpha archives ship unsigned; `SHA256SUMS` and the double build
  prove integrity and reproducibility only, not publisher identity.
- Decision 0109 sets the alpha's publication destination (a GitHub prerelease at `v0.4.0a4`), the
  post-publication receipt's shape, a no-promotion rule for this alpha, and the readiness bar
  (native-performance, publication, and promotion staying `NOT_RUN` by design).
- Decision 0141 resolves a conflict decision 0109 left open: the publication receipt binds to the
  tagged revision, not `HEAD`.
- The companion install smoke path (`internal/companionrelease/smoke.go`) is exercised end to end
  against real binaries for the first time; two defects that would have hit the first licensed
  bundle are fixed: a fixed create payload predating `atm`'s `supersedes` field, and a fixture
  repository with no commit that `corvint-dashboard-snapshot snapshot --root` refuses without `HEAD`.
- Dashboard, roadmap, and task-manager integration slices (IPR-01 through IPR-10) land under an
  execution-disabled planning store; independent reviews found and repaired a session data race, a
  JS test-provider E2E path that reported pass on an empty report, dashboard rendering that showed
  a dirty worktree as current, and a docs-maintenance gap where a symlinked page or spoofed marker
  text could be read as the managed block. None of these slices claims qualification.

**Darwin sandbox:**

- Decision 0145: the Darwin analyzer sandbox profile gains exactly one allowance, listing the root
  directory's entries (`(allow file-read-data (literal "/"))`), fixing a SIGABRT that made every
  contained payload look like a timeout on macOS 26.6.2; `/System`, repository paths, and Mach
  lookup/registration stay denied.
- Decision 0153: keeps the existing 100 ms Darwin invocation cap and zero retries; documents a
  first-invocation `TIMEOUT` as expected Darwin behavior (`spctl`/`syspolicy_check` failing before
  any payload runs) rather than adding an unverified staging warmup.

**Further decisions in this range** (accepted unless noted; see `docs/decisions/` for full text):
0089 agentic-completeness wave; 0091 `cem status` `baseSpan` is a Go defect; 0092 three Go-only
observables become spec-owned; 0093 records `GPK-V0-055/056` acceptance; 0094 `relocated` for an
unmoved span is frozen cem/0.1 semantics; 0095 the index path screen is the current Go set,
`.claude` included; 0097 over-bound prompts get a disclosed anchor query, not a stored pointer;
0098 a same-path type change is `deleted` in frozen cem/0.1 drift; 0100 doc-compiler kebab codes
are secondary error-code details; 0101 three divergence-wording regions become owning-spec text;
0102 the learned-trace path screen adopts the index-snapshot screen (`IDX-SNAP-V0-018`); 0104
sql-native ratchets pin the toolchain by content; 0105 `SRG-V0`/`GAG-V0`/`OACS-V0` stay proposed;
0111 work-queue producer tests share one compiler cache; 0121 the refusal snapshot admits exactly
the ignored ledger; 0122 CEM/OCM next actions keep the contract command name `corvint`; 0130 the
work-queue adapter build trims paths inside the adapter; 0131 gate-affected attributes dirty paths
from a static import/path-literal index; 0132 claimless analyzer candidates are frozen as delivery
status `deferred`; 0136 extensionless root files are line-citation targets; 0148 contained analyzer
staging is content-addressed and reused; 0149 the test-validity execution report gains a `SKIPPED`
outcome; 0150 `EPG-V0` owns and accepts the existing end-of-line policy gate; 0151 the
change-witness symbol resolver is Go's standard-library parser over Git objects; 0152 the Semantic
Escalation Gate's first slice is an unwired deterministic gate; 0154 ratchets unpinned citations
and pins every new document. Decisions 0086 (one prospective Packet 5 retry import, status stays
`NOT_RUN`) and 0087 (Markdown stays the only documentation kind that can own authority) predate
this wave but were not previously cited by number above.

### What was measured

- `context` snapshot hit 70 to 80 ms wall against ripgrep 80 to 110 ms on the same tree; a miss
  (new commit or rebuilt binary) 480 to 560 ms; the bench never hits, so every bench latency is a
  full build (`docs/plans/context-miss-quick-wins-2026-09-05.md`, `docs/plans/corvint-pack-prototype-2026-09-05.md`).
- Corvint Pack in-process load 27.4 to 15.7 ms, heap 48 MB to 3 MB, subject hit 0.55 to 0.16 s wall,
  120 packet cells byte-identical, 721 of 721 flipped blocks refused; the 10 ms and 4 KB row
  targets were not decidable under load.
- Ranking, recall@5/@10/@20 for the `context` arm on the v2 positives: code2test .225/.356/.485,
  comment2context .221/.344/.479, edit2ripple .323/.509/.608, trace2code .421/.543/.833. Paired
  intervals resolve "beats grep" on code2test and comment2context only; `bm25:ident` beats
  `context` on trace2code recall@5 by 0.081 (CI [-0.158, -0.003]). Test-code linking lifts
  code2test recall@20 to .512 and costs trace2code recall@20 .833 to .804. Answerability lifts
  no-gold selective success 0 to 0.08 and counterfactual 0 to 0.312 at a 0.01 trace2code cost.
- Go precision on the development corpus 0.803 at recall 1.0 against the 0.80 gate.
- Snapshot-reader pack v2 (benchmark-only codec, not shipped in `internal/contextindex`): a 100k-row
  one-path read drops from 26.1 MB / 848.5 ms (pack v1) to 14 KB / 0.18 ms median cold, on a
  load-contaminated 12-core host (`benchmarks/snapshot-reader/README.md`).
  `DNIP-IDX-009` is unchanged and no format selection follows from this measurement alone.
- Retrieval-eval comparability (`REC-V0-001..007`): a registered dev/held-out split (22/9 of 31
  release rows) reports recall 1.0 and precision 0.860656 (dev) / 0.720426 (held-out) with 0
  critical misses in both; held-out rows are all `previously-observed`, so no generalization claim
  follows. Adapter-deadline fixes measured over 24 runs each: Go `user-prompt` max 1680 ms and
  Codex max 1762 ms against their host kill deadlines, versus 24-of-24 kills before the fix.
- Two ranking experiments stayed offline and did not change production ranking: a fitted
  multi-signal calibration lost to the existing relation-tier order on held-out and
  leave-one-repository-out splits (no-go), and a symbol-frontier/admission-cap variant gained 4
  gold rows in-sample but touches Python-oracle parity, so it is filed as a promotion follow-up
  rather than shipped.

### Known limitations and open owner calls

- Superseded 2026-09-12 by decision 0088: the retry below is cancelled, not pending. Packet 5 stays
  `NOT_RUN`: the retry preregistration `conformance/perf-v0/packet-5-retry-manifest.json` (decision
  `0085-packet-5-retry-preregistration-2026-09-11.md`, twelve rows, Corvint pin `d4f69c2f`) is
  registered but the formal run is not started; decision 0037 item 1's report path is amended
  only when the result lands. The 2026-09-03 `/1` run measured snapshot-present compact
  `session-start` at 955 ms p95 against the 250 ms cap.
- The core retrieval claim is established at top ranks on two of four subsets and tied or
  fold-dependent on the other two; the honest external ceiling without embeddings is
  RepoMap-class structure-aware retrieval, which `context` is below on three subsets at recall@20.
- The learning loop has no measured consumer in `context` (`docs/agent-memory/ideas.md`,
  "traces feed `context` or the learning claim is withdrawn").
- Idle-host re-measurement of the pack and miss-path falsifiers, the first `v2_abstention` run
  under the ladder, and the blob-keyed shard store (decision 0069 step c) are open.
- Every `NOT_PRODUCED` dogfood step for this range is listed in `.corvint/dogfood-report.json` and
  named in the landing's BUILD-LOG entry.
- In this 2026-09-12 preparation snapshot, the optional companion bundle could not be assembled:
  `corvint-taskman` had no tracked `LICENSE` or `PROVENANCE.md`, so
  `script/corvint-companion-release-gate` refused at the `atm` notices step.
- In the same preparation snapshot, GitHub Actions hosted CI was blocked by account
  billing/spending restrictions; no hosted-CI run backed a check in that range.
- The task manager's non-inferiority gate margin rule, capacity-reservation planner, and reservation
  liveness checks (taskman decisions 0006/0009, TCP-02c/03/04a/04b) landed with race-clean tests,
  but read verbs never wire an `AttemptOracle`, so `SELECTED`/`DEFERRED` planner outcomes are proven
  only by fixtures, not live attempt evidence.
- `calibrate` returns every bucket empty against this repository's own trace store, because the
  schema it reads carries no `packet_stance`/`relevance_score`; `depsource` module verification and
  `surprise` (dirty-worktree refusal) likewise have fixture-only or negative-path evidence on this
  repository (decision 0089 wave).

## 0.4.0a3 (2026-09-04)

This section covers work landed on `main` between the `v0.4.0a2` tag (8feba58, 2026-09-04) and the
`v0.4.0a3` tag. The tag is a local alpha of a reproducible artifact and not a publication, promotion,
or readiness claim: the publication and promotion rows of `script/release-checklist` stay
`NOT_RUN`, packet 5 stays `NOT_RUN` for the reason given below, and the V4 generalization gate is
unmet. Decisions are cited by full filename.

### What shipped

- **Wave 17** (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md`, 2026-09-04): parallel term-table inversion in the index build;
  the session-start snapshot read; `LoadEventSnapshot` and a compact event snapshot for
  `file-change` and compact `session-start`; `evalPruneAuxiliarySymbols` and the Go precision gap
  review (`docs/reviews/GO-PRECISION-GAP-2026-09-04.md`); the analyzer-shell test package
  parallelised; the Python syntax differential driver (`CORVINT_PYTHON_DIFFERENTIAL=1`); the
  observation ledger sweeps temporaries left by a dead writer; OCM resume after a sidecar-only
  move; the dogfood scripts build the binary they run.
- **Work Queue Observation V0** accepted and amended with derived path clashes and a maximal
  collision-free wave (`docs/decisions/0046-work-queue-observation-v0-acceptance-and-clash-wave-amendment-2026-09-04.md`,
  `WQO-V0-041..045`), then implemented as an experimental queue, adapter and conformance suite,
  now retired.
  Source-removal B1 records their removed paths and recovery revision. The
  exact wave search carries a clique-cover bound and a node budget after review found it
  enumerating every equal-size maximum.
- **Eight proposed specs accepted as intent**
  (`docs/decisions/0047-batch-acceptance-eight-proposed-specs-2026-09-04.md`); delivery stays
  not-started. The frontier decision brief and the native CEM claim carry real statuses in
  `docs/specs/INDEX.json`.
- **The four open owner calls are made** (`docs/decisions/0048-four-owner-calls-2026-09-04.md`):
  `GPK-V0-017(a)` measures index-building events with a snapshot under the 250 ms portable cap;
  the `0016` decision pair is grandfathered and `make decision-numbers-check` joins `make gate`;
  the Beamfall work-queue shadow is deferred to the Beamfall repository; this alpha is cut at the
  wave-17 head.

### What was measured

- Index build p50 1,253 → 1,013 ms; session-start p95 99 → 85 ms; `file-change` p95 158 → 151 ms
  and compact `session-start` 166 → 147 ms with a snapshot present (the gob snapshot must be read
  whole; the next lever is a sectioned format, `docs/agent-memory/optimizations.md`).
- Go precision on the development corpus 0.780 → 0.795 at recall 1.0 against the 0.80 gate
  (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/benchmarks/results/v4-development-go-2026-09-04.json`); the earlier Python baseline was never
  same-revision, so the remaining gap is under 0.01.
- `cmd/corvint-analyzer-shell` tests 77 → 7 s; the Python syntax differential (13,720 inputs) leaves
  176 over-permissive verdicts, all from opaque balanced spans (`docs/agent-memory/fixes.md`).
- The dogfood loop for `8feba58..a373f15` (121 hunks, every hunk cited) produced every step except
  range impact, which refuses the copy `benchmarks/results/v4-development.json →
  v4-development-go-2026-09-04.json`; `make dogfood-check` therefore records `FAIL
  dogfood-report-drift` on an incomplete report, and no exception path exists to record it
  otherwise (`docs/agent-memory/fixes.md`, five loop frictions).

### Known limitations and open owner calls

- Packet 5 stays `NOT_RUN`: under the amended `GPK-V0-017(a)` the snapshot-present corpus binds
  only once an automatic index refresh ships and is dogfooded (decision 0037 item 1). That refresh
  is the follow-up that unblocks the row; no retry preregistration was written.
- The Beamfall adapter and independent recorder for the work-queue shadow cycles are owned by the
  Beamfall repository; `WQO-V0-035..037` stay `NOT_RUN`.
- The `0.4.0a2` notes listed DR-0018 as still open; it was closed in wave 8 by `GPK-V0-048`
  (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md`), so that line was stale.

Still unproven, and the reason this is an alpha rather than a release: the core retrieval claim is
not established (blind-v3 8/10 critical misses; recorded at repository revision
`daf0fe05d8a32fa448d71cf92da20c009bd349a8`, the valid 2026-09-04 CEM reviewer-trial pilot re-run
using Corvint `0.4.0a3` scored 5 pairs with 0 dropped pairs and 0 errored lanes, with mean missed
evidence of 0.90 for control and 0.86 for treatment, `delta: 0.04`, and `relative_reduction:
0.044444`; no sealed held-out outcome run exists; the 2026-09-03 pilot remains published invalid
with 31 errored lanes, 5 dropped pairs, and 0 scored pairs).

From `script/release-checklist` (read-only; exits 1 while incomplete), run at the tagged revision:

| Check | Status | Requirement | Reason |
|---|---|---|---|
| packet-5 | NOT_RUN | GPK-V0-017 | formal current-pin requalification is incomplete |
| wheel-integrity | PASS | ARTIFACT-V0-001..010 | current-revision wheel build and verification pass |
| go-archive | PASS | ARTIFACT-GO-V0-001..007 | current-revision archive build and verification pass |
| tag | PASS | ARTIFACT-RDY-V0-003 | expected release tag points at HEAD |
| publication | NOT_RUN | ARTIFACT-RDY-V0-004 | no repository-owner publication receipt is present |
| promotion | NOT_RUN | ARTIFACT-RDY-V0-005 | no repository-owner promotion acceptance is present |

## 0.4.0a2 (2026-09-04)

This section covers work landed on `main` between the `v0.4.0a1` tag (2026-09-03) and the
`v0.4.0a2` tag. Like its predecessor, the tag is a local alpha of a reproducible artifact and not a
publication, promotion, or readiness claim: the publication and promotion rows of
`script/release-checklist` stay `NOT_RUN`, packet 5 stays `NOT_RUN` for the reason given below, and
the V4 generalization gate is unmet. Decisions are cited by full filename.

### What shipped

- **Wave 15 landed** (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md`, 2026-09-03): `Source.Text()` reports whether a source
  was loaded, so a rule reading an unloaded source refuses instead of reading an empty file
  (invariant 2); `stabilizePacketBytes` refuses a receipt that never reaches a fixed point; the
  observations writer validates its own contract (SOL-V0-002); `dogfood-record --verify` names
  unsupported shell syntax; `harness event --budget-bytes` bounds at `gokernel.MinOutputBytes`;
  `cem cite` refuses an evidence path the CEM's own hunks modify; TCQ-V0-047's per-edge
  `unsupported-python-grammar` abstention; three more Python false-accept classes rejected;
  `dogfood-check` refuses a dirty tree and `docs/DOGFOOD.md` documents the order that produces a
  complete report; `make release-wheel-witness` builds the release-builder profile;
  `perf-v0 diagnose` reproduces one task on both runtimes member by member; the perf sample timeout
  rises to 120 s (`docs/decisions/0042-perf-sample-timeout-amendment-2026-09-03.md`); owner
  approval for staged Python retirement is recorded
  (`docs/decisions/0043-python-retirement-owner-approval-2026-09-03.md`).
- **Wave 16** (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md`, 2026-09-04): DR-0009 grants for the last three ungranted
  perf-v0 invocations (`docs/decisions/0044-perf-grants-dr0009-beamfall-harness-and-snapshot-2026-09-04.md`);
  `file-change` and compact `session-start` read the index snapshot (`IDX-SNAP-V0-010`);
  `GLTP-V0-037` freezes the unit-coverage tokens and digest preimages; decision 0045 records the
  OCM-V0-013 / CF-V0-030 acceptance; perf-v0 refuses a corpus pin unreachable from `HEAD`;
  impact convention-authority and ordering tests, a decision 0014 mutant-killing test,
  `BenchmarkTaskContext` with a `CORVINT_CPUPROFILE` hook, and the IDX-SNAP-V0-007 eviction test.

### What was measured

- Packet-5 protocol, run3 (`https://github.com/beamfall/corvint-history/tree/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/conformance/perf-v0/results/packet-5-current-pin-requalification-2026-09-03-run3/`,
  22 tasks, 100 samples per runtime, 120 s timeout): every `unequal-stdout` task is now diagnosed
  and granted; valid index-building harness events measure 835.5–955.1 ms p95 on both corpora
  against the 250 ms cap of `GPK-V0-017(a)`. Two run3 tasks are excluded under `GPK-V0-016`
  because their state is `insufficient_evidence` (`unequal-stdout`):
  `beamfall-harness-file-change-snapshot-present` (1,079.5 ms) and `beamfall-harness-file-change`
  (942.4 ms). The cheap events
  measure 76–95 ms, `user-prompt` 363/405 ms cold and 193 ms with a snapshot against its 500 ms cap.
- IDX-SNAP-V0-010 on a Beamfall clone with a snapshot present, 30 fresh processes, p50/p95:
  file-change 973.6/1,773.1 → 163.0/170.0 ms; compact session-start 1,086.3/1,311.1 → 135.0/189.2 ms
  (not a harness verdict; the binding cold corpus is unchanged).

### Known limitations and open owner calls

Still open and owner-owned (`docs/agent-memory/questions.md`):

1. `GPK-V0-017(a)` cannot be met by the index-building harness events on the binding cold corpus.
   Either the clause is amended so those events are measured after an index is available with
   their own cap, or the alpha ships with packet 5 measured `FAIL` after a retry preregistration
   under `P5R-V0-004`. Neither the retry preregistration nor a new Corvint pin was written without
   that call.
2. DR-0018 and the `0016` decision-number collision, carried from `0.4.0a1`.

Still unproven, and the reason this is an alpha rather than a release: the core retrieval claim is
not established (blind-v3 8/10 critical misses; recorded at repository revision
`daf0fe05d8a32fa448d71cf92da20c009bd349a8`, the valid 2026-09-04 CEM reviewer-trial pilot re-run
using Corvint `0.4.0a3` scored 5 pairs with 0 dropped pairs and 0 errored lanes, with mean missed
evidence of 0.90 for control and 0.86 for treatment, `delta: 0.04`, and `relative_reduction:
0.044444`; no sealed held-out outcome run exists; the 2026-09-03 pilot remains published invalid
with 31 errored lanes, 5 dropped pairs, and 0 scored pairs).

From `script/release-checklist` (read-only; exits 1 while incomplete), run at the tagged revision:

| Check | Status | Requirement | Reason |
|---|---|---|---|
| packet-5 | NOT_RUN | GPK-V0-017 | formal current-pin requalification is incomplete |
| wheel-integrity | PASS | ARTIFACT-V0-001..010 | current-revision wheel build and verification pass |
| go-archive | PASS | ARTIFACT-GO-V0-001..007 | current-revision archive build and verification pass |
| tag | PASS | ARTIFACT-RDY-V0-003 | expected release tag points at HEAD |
| publication | NOT_RUN | ARTIFACT-RDY-V0-004 | no repository-owner publication receipt is present |
| promotion | NOT_RUN | ARTIFACT-RDY-V0-005 | no repository-owner promotion acceptance is present |

## 0.4.0a1 (2026-09-03)

This section covers work landed on `main` between the `v0.4.0a0` tag (2026-08-30) and the
`v0.4.0a1` tag. The tag is a local alpha of a reproducible artifact; it is not a publication,
promotion, or readiness claim (`script/release-checklist` rows publication and promotion stay
`NOT_RUN`, and the V4 generalization gate is unmet). Decisions are cited by full filename because
numbers collide across lineages (`docs/decisions/README.md`).

### What shipped

- **Release-hardening wave** (`docs/decisions/0036-release-hardening-wave-2026-09-02.md`, three
  sub-waves): a `query` packet that abstains now always carries `abstention.reason`
  (GPK-V0-045); a packet whose only non-advisory support is `authority: syntax` reports zero
  `authoritative_results` with one deterministic uncertainty line (GPK-V0-046); `query` and the
  `user-prompt` harness event read the `corvint index` snapshot when the tree matches
  (IDX-SNAP-V0-008/009); `impact` and `harness event`'s ledger appends are now disclosed in
  top-level help rather than described as non-mutating; three kernel paths that reported a
  failure as an answer are repaired (Git error classification, one-`Unparsed`-row-per-source
  import refusal, CEM U+2028/U+2029 byte parity); `benchmarks/run.py` gained `--engine corvint`
  and `--repos`, and a subset run can no longer report `v4_release.ready`; the Go engine's
  `EvalQuery` confident-symbol selection gained index-wide term frequency and dependency-link
  promotion (GPK-V0-047); web (JavaScript/TypeScript) symbols joined the index instead of a
  per-query enrichment; `make gate` is now reproducible from a fresh clone; a frozen blind-v4
  partition, quieter gates, bounded reads, and one secret screen also landed.
- **Release-checklist and trial waves** (waves 4-6, 2026-09-03): `script/release-checklist` reads a
  wheel witness instead of emitting a hard-coded `NOT_RUN`, and `tools/release_artifact.py check`
  writes that witness bound to the commit and tree it built;
  `docs/decisions/0037-release-owner-calls-2026-09-03.md` answers the four owner calls carried by
  the previous alpha (below); `docs/specs/cem-reviewer-trial-v0.md` (CRT-V0-001..010) and
  `tools/cem-trial` preregister and implement the paired reviewer trial that is the one CEM
  measurement needing no outside users; `conformance/perf-v0` gains the preregistered
  `beamfall-snapshot-present` corpus beside the binding cold one; `script/dogfood-change.sh` no
  longer dirties the tree before `dogfood-record`, so `local-outcome` can be PRODUCED at all; and a
  Go/Python selector drift over parenthesized `const (...)`/`var (...)` groups is registered as the
  spec gap DR-0018 rather than repaired toward either runtime.
- **Retrieval/context-index mechanisms**: a reference slot for files naming a subject symbol
  (`docs/decisions/0035-reference-slot-2026-09-02.md`); a lexical/sibling term-table lookup
  (`docs/decisions/0033-term-table-2026-09-02.md`); an index snapshot that removes the rebuild
  from a packet call (`docs/decisions/0032-index-snapshot-2026-09-02.md`); sibling rows sharing
  a basename term rank first (`docs/decisions/0031-sibling-name-overlap-2026-09-02.md`); Swift
  module importers naming a subject symbol are reverse-import rows
  (`docs/decisions/0030-swift-module-importers-2026-09-02.md`); corroborated rows rank first
  (`docs/decisions/0027-corroborated-rank-2026-09-02.md`); packet rows carry an action
  (`docs/decisions/0028-row-actions-2026-09-02.md`); a co-change slot with an age-dependent
  commit cap (`docs/decisions/0025-cochange-slot-2026-09-02.md`); anywhere-in-tree pair rows
  rate medium (`docs/decisions/0026-pair-anywhere-medium-2026-09-02.md`); `t.Run` literals
  anchor Go test claims (`docs/decisions/0029-run-case-anchors-2026-09-02.md`).
- **Confidently-wrong trial harness (cw-trial)**: a task-context packet for the trial's corvint arm
  (`docs/decisions/0024-task-context-packet-2026-09-02.md`, `0023-corvint-arm-answers-2026-09-02.md`);
  a no-repository-access dispatch mode (`docs/decisions/0022-trial-no-repository-access-2026-09-02.md`);
  retrieval-native metrics scored beside the agent outcome
  (`docs/decisions/0034-retrieval-native-metrics-2026-09-02.md`).
- **Query/impact surface**: the `vN` version-token filter no longer empties the universe
  (`docs/decisions/0017-version-token-filter-2026-09-01.md`); three standalone query refusal
  paths lifted (`docs/decisions/0013-query-refusal-paths-2026-09-01.md`); a project-operations
  instruction result rests on its classifying words
  (`docs/decisions/0014-project-operations-floor-support-2026-09-01.md`); `impact` admits `.py`
  and web paths without a Go module (`docs/decisions/0015-impact-without-go-module-2026-09-01.md`);
  a change-anchored packet joins `prove --base`, range impact, and mutation
  (`docs/decisions/0016-change-anchored-packet-2026-09-01.md`); change mode counts coverage per
  changed path (`docs/decisions/0018-affected-coverage-summary-2026-09-01.md`); `reference-resolves`
  reaches JavaScript/TypeScript (`docs/decisions/0019-javascript-reference-resolves-2026-09-01.md`);
  `test-kills-mutant` runs for Python (`docs/decisions/0020-python-test-kills-mutant-2026-09-01.md`);
  nested modules without `go.work` are admitted only through the importer's own `replace`
  (`docs/decisions/0021-nested-module-replace-admission-2026-09-01.md`).
- **Acceptance/governance**: harness authority boundary
  (`docs/decisions/0009-harness-authority-boundary.md`); query and Go-archive acceptance
  (`docs/decisions/0010-query-and-go-archive-acceptance-2026-08-31.md`); standalone query
  trace-state acceptance (`docs/decisions/0011-standalone-query-trace-state-acceptance-2026-09-01.md`);
  expert-panel ratifications (`docs/decisions/0012-expert-panel-ratifications-2026-09-01.md`);
  perf-corpus repin (`docs/decisions/0008-perf-corpus-repin-2026-08-30.md`).

### What was measured

- Development corpus (31 cases, 5 repositories), both engines: Python 0/31 critical misses,
  recall 1.0, byte-weighted precision 0.804952 at `corvint_commit`
  `3fe7ac60459076005964bd8a0f729b028550879f`; native
  `--engine corvint` 0/31, recall 1.0,
  precision 0.780332. `benchmarks/results/v4-development.json`,
  `benchmarks/results/v4-development-go.json`.
- Beamfall clone (3,233 files) query latency, interleaved fresh-process n=20, snapshot present vs.
  earlier baseline: `query --limit 1` p50/p95 337.7/361.2 -> 181.0/193.1 ms; `harness user-prompt`
  421.3/451.0 -> 219.2/231.0 ms (`docs/decisions/0036-release-hardening-wave-2026-09-02.md`, "What
  was measured"; GPK-V0-017(b) is met only on the path where `index` has already run).
- Native Go install/build: cold `go build` 4.27 s, warm 0.32 s, cold/warm binary byte-identical;
  first cold query 0.42 s, warm 0.44 s, byte-identical to cold.
  `benchmarks/results/install-smoke-go.json`.
- Python wheel install: 2.45 s install, first useful query 0.46 s, CEM verify 0.70 s, total 3.61 s.
  `benchmarks/results/install-smoke.json`.
- CEM 0.1 kit run standalone (not an independence claim; needs an outside author): `doctor` PASS,
  50/50 fixture digests, same-author Go probe 31/31 (`docs/decisions/0036-...`, "What was measured").
- Change-anchored packet on a real committed change: `benchmarks/results/prove-change-77d4d62-first-run.json`
  (`docs/decisions/0018-affected-coverage-summary-2026-09-01.md`).
- Confidently-wrong trial pilot and later runs: `benchmarks/results/cw-trial-pilot-first-run.json`,
  `benchmarks/results/cw-trial-heldout-v1-development-run-3.json`,
  `benchmarks/results/cw-trial-unseen-corvint-v1-run-3.json` (decisions 0022, 0025, 0026).
- CEM reviewer trial pilot, published invalid and carrying no estimate:
  `benchmarks/results/cem-reviewer-trial-pilot.json`. The agent budget ran out mid-run, 31 of 50
  lanes exited non-zero, and no pair scored ("no scored pair: the run measured nothing"). It stands
  as evidence of the scorer defect it exposed - a failed invocation was being scored as a total
  miss - not as a measurement of CEM. Nothing is yet known about whether CEM reduces missed
  evidence.
- Blind-v3 (held-out, public repositories), unchanged by this wave: 8/10 critical misses, recall
  0.181818, precision 0.258638, top-five 0.6, abstention/epistemic accuracy 0.0
  (`benchmarks/results/blind-v3-first-run.json`; also cited in `docs/V4-STATUS.md`). No blind-v4
  result is reported: `benchmarks/blind-v4-manifest.json` is frozen (31 cases) but has never been
  run (`first_observed_at` is null).

### Known limitations and open owner calls

The four owner calls carried by `v0.4.0a1`'s first tagging were answered by
`docs/decisions/0037-release-owner-calls-2026-09-03.md` (accepted): the Packet 5 cold path stays
binding and a snapshot-present corpus is added beside it; `MinPacketBytes` rises from 1,024 to a
test-derived floor of 1,216; blind-v4 stays sealed under a preregistered run condition; and
reference chains are dropped, the informal 0.02 precision allowance replaced by a gate-tied rule.

Still open and owner-owned (`docs/agent-memory/questions.md`):

1. DR-0018: accept the clause that would close the Go/Python declaration-set drift, or keep it a
   registered spec gap? Neither runtime may win it unilaterally under GPK-V0-033.

Still unproven, and the reason this is an alpha rather than a release: the core claim that Corvint
retrieves better evidence than a conventional search is not established. Blind-v3 stands at 8/10
critical misses, the Go engine is below the 0.80 precision gate on its own development corpus, and
the one trial designed to settle the CEM half of the question has produced a valid pilot re-run,
recorded at repository revision `daf0fe05d8a32fa448d71cf92da20c009bd349a8` using Corvint `0.4.0a3`:
5 scored pairs, 0 dropped pairs, 0 errored lanes, mean missed evidence of 0.90 for control and 0.86
for treatment, `delta: 0.04`, and `relative_reduction: 0.044444`. It has not produced the sealed
held-out outcome run. The 2026-09-03 pilot remains published invalid with 31 errored lanes, 5
dropped pairs, and 0 scored pairs.

From `script/release-checklist` (read-only; exits 1 while incomplete), current run:

| Check | Status | Requirement | Reason |
|---|---|---|---|
| packet-5 | NOT_RUN | GPK-V0-017 | formal current-pin requalification is incomplete |
| wheel-integrity | PASS | ARTIFACT-V0-001..010 | current-revision wheel build and verification pass |
| go-archive | PASS | ARTIFACT-GO-V0-001..007 | current-revision archive build and verification pass |
| tag | PASS | ARTIFACT-RDY-V0-003 | expected release tag points at HEAD |
| publication | NOT_RUN | ARTIFACT-RDY-V0-004 | no repository-owner publication receipt is present |
| promotion | NOT_RUN | ARTIFACT-RDY-V0-005 | no repository-owner promotion acceptance is present |

### Verification (historical, recorded for the `v0.4.0a1` tag)

This is the exact procedure run against the `v0.4.0a1` tag above, kept as a historical record, not
current instruction: decision 0088 retired the Python engine and wheel, and `tools/release_artifact.py`
and `requirements/release-build.txt` no longer exist in this checkout (removed by `54735d98`,
2026-09-11). See "Verification" under the `0.4.0a4 candidate` section above for the current,
Go-only procedure. The wheel-integrity row needed the pinned release-builder profile, which no
Make target created:

```sh
python3.14 -m venv BUILDER
BUILDER/bin/pip install --require-hashes -r requirements/release-build.txt
BUILDER/bin/python tools/release_artifact.py check --revision "$(git rev-parse HEAD)" --output TMP
script/go-archive-gate
script/release-checklist
```

```sh
test "$(GOTOOLCHAIN=local go env GOVERSION)" = "go1.27.0"
GOTOOLCHAIN=local go test -count=1 ./...
GOTOOLCHAIN=local go vet ./...
(cd interop/cem01-go && GOTOOLCHAIN=local go test -count=1 ./... && GOTOOLCHAIN=local go vet ./...)
```

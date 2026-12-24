# Spec delta: `application-flow-status` (change `flows-status-report`)

## ADDED Requirements

The lane copies each statement below into `application-flow-status-v1.md`, inside its
`## Requirements` section, as a numbered definition line that begins
`(proposed 2026-11-09; V1-5257; delivery not-started)`.

### Requirement: AFL-V1-001 One native report per flow and variation

Source: G5, G11. `corvint flows status` MUST run with `corvint` installed alone and MUST report,
for each flow and variation in `.corvint/flows.json`, the tests tied to it by accepted, non-stale
link records, plus the `unassigned` count of the E2E inventory.

#### Scenario: corvint installed alone

- **GIVEN** a repository with two flows, link records and no `corvint-docs` on `PATH`
- **WHEN** the user runs `corvint flows status`
- **THEN** the report lists both flows, their variations and their linked tests

### Requirement: AFL-V1-002 Results only from named writers

Source: G5, G24. The report MUST take a test result only from a `corvint-test-run/0` receipt
written by `corvint test` or from a `test-run-evidence/0` file written by `flows ingest`, MUST show
`NOT_OBSERVED` for any test with neither, and MUST mark a result from another commit as stale with
its source commit.

#### Scenario: One test has no recorded result

- **WHEN** the receipt covers one linked test and not another
- **THEN** the first shows its outcome and the second shows `NOT_OBSERVED`

### Requirement: AFL-V1-003 The MCP tool returns the same report

Source: G5; owner decision R30 (2026-11-09). `corvint.flows.status` on `corvint mcp` MUST return the
same records as the command for the same inputs, and its tool name, input schema, output profile and
error codes MUST match its row in the table of change `mcp-tool-table`.

#### Scenario: Command and tool agree

- **WHEN** the command and the tool run on the same inputs
- **THEN** both return byte-identical report bodies

### Requirement: AFL-V1-004 `--base` matches `flows impact`

Source: G5, G6. With `--base FULL_SHA`, the report MUST contain exactly the flows and variations
that `corvint flows impact` reports as touched for the same base and head.

#### Scenario: One flow touched

- **WHEN** a change touches one route of one flow
- **THEN** the report and `flows impact` name the same single flow and variation

### Requirement: AFL-V1-005 Bounded, read-only and deterministic

Source: invariant 4. The report MUST be bounded with a stable order, truncation marker and totals,
MUST write nothing, and MUST be byte-identical for identical inputs.

#### Scenario: Repeated run

- **WHEN** the command runs twice on the same inputs
- **THEN** both outputs are byte-identical and `git status` shows no change

### Requirement: AFL-V1-006 Invalid input is refused whole

Source: G5, invariant 2. A malformed, oversized or unknown-profile flow file, receipt or evidence
file the command names MUST produce a typed refusal with exit 2 and MUST NOT produce a partial
report. A record read from the run evidence store is not such input: whatever its bytes, a stored
record the report cannot read is skipped and named under RVD-V1-010, and the report exits 0 (owner
ruling 2026-11-16).

#### Scenario: Unknown flow file version

- **WHEN** `.corvint/flows.json` declares profile `corvint-flows/9`
- **THEN** the command exits 2 with a typed refusal naming the profile

### Requirement: AFL-V1-007 `flows impact` is native

Source: G5 (docs F2). `corvint flows impact --base FULL_SHA` MUST run with `corvint` installed
alone, computing the touched flows and variations and their linked tests on the shared flow model
and readers with the reach of APK-V0-010. The `corvint-docs` copy of the verb MUST be removed and
replaced by a notice naming `corvint flows impact`. The `corvint.flows.impact` tool MUST stay on
`corvint mcp` and return the same records as the command. The report MUST follow
the imports of the TypeScript and JavaScript code under each link target: static, re-exported, literal
`require` and `import()`, `import.meta.glob` and `require.context`, by relative, root-absolute, aliased,
`#`, workspace or bare specifier, less a loader prefix, query or fragment. Every other use of `import`,
`require`, `import.meta`, `createRequire`, `requireActual`, `requireMock`, `importActual` or
`importMock` MUST count as an import of the literal it names, or else as one whose target is computed,
unless it is a form on a closed list that loads no module (a member such as `import.meta.env` or
`require.resolve`, a declaration, a key, a type query, prose). An import is open when the
impact graph has no edge for it, a glob of modules that got no edges included, unless (a) it names a
runtime builtin by its whole specifier, a URL, or a package that is declared with no repository path, declared through `@types`, or installed, and no alias of the nearest
`tsconfig.json` or `jsconfig.json` gives it an existing repository file; (b) it names only file types
that import no code (data, styles, images, fonts, media, shaders, WebAssembly); (c) it is relative, stays
inside the repository, and the revision holds no file of that name or of that name with a platform part
(`Cart.ios.tsx` for `./Cart`); or (d) it names a workspace
package the graph links the importing file to, whose files all have an owning unit, are of a type in
(b), or are documents, dotfiles, locks, logs, shell files or files with no extension. An import whose
target is computed, or cannot be read because the file does not parse, is open, except a template that
ends in an extension of a type in (b). When the code under a link target has an open import of a file with no owning unit,
one that names no known file, or one that leads to a unit owning a changed path, the report MUST list
every changed path in `reach_unknown` and name every flow with reason `reach-unknown`, never an empty
list, and the graph's `unknown` MUST name the import as `IMPORT_TARGET_UNOWNED: TARGET imported by
FILE`, or `IMPORT_TARGET_UNOWNED: computed import in FILE` (owner ruling 2026-12-23, V1-5651). Not
seen, so not reported: a file the revision does not hold, such as a generated one, or holds only in
another letter case or under another `rootDirs` root; a load by any other function or means, such as
`new URL(PATH, import.meta.url)`, `import.meta.resolve`, `require.resolve`, `importScripts`, `eval`, a
loader package (`proxyquire`, `jiti`) or a script tag; a loader renamed in a
destructuring (`{ require: load } = module`) or read by a string key (`module["require"]`); a loading word
or an `export * as "name"` hidden by a slash, an apostrophe or other code on its line; a platform file beside a module of the plain
name; a globbed module in a directory the graph does not read; a workspace package in such a directory
declared by version alone; a bundler alias that renames a package (a) proves external; JSX text that
hides an import in a way no check here expects; and the imports of other languages.

#### Scenario: corvint installed alone

- **GIVEN** a repository with `.corvint/flows.json`, link records and no `corvint-docs` on `PATH`
- **WHEN** the user runs `corvint flows impact --base FULL_SHA`
- **THEN** the touched flows, variations and linked tests are printed and the exit code is 0

#### Scenario: Tool and command agree

- **WHEN** `corvint.flows.impact` and the command run on the same inputs
- **THEN** both return byte-identical report bodies

#### Scenario: Reach through a file no adapter owns

- **GIVEN** a linked `src/search.ts` that imports `Cart.vue`, which no adapter owns and which imports
  `src/lib/price.ts`
- **WHEN** only `src/lib/price.ts` changes and `corvint flows impact` runs
- **THEN** `reach_unknown` lists `src/lib/price.ts` and every flow is named with reason `reach-unknown`

#### Scenario: Reach through an import the graph has no edge for

- **GIVEN** a linked `src/search.ts` that loads `Cart.vue` by a literal `import()`, or loads
  `src/lib/price.ts` or `Cart.vue` by a root-absolute path, an undeclared alias, a workspace
  subpath or a computed `import()`
- **WHEN** only `src/lib/price.ts` changes and `corvint flows impact` runs
- **THEN** `reach_unknown` lists `src/lib/price.ts` and `graph.unknown` names the import

#### Scenario: An external package leaves the report narrow

- **GIVEN** a linked `src/search.ts` whose only unresolved imports are declared packages and runtime
  builtins
- **WHEN** only `src/lib/price.ts` changes and `corvint flows impact` runs
- **THEN** no flow is named and `reach_unknown` is absent

Failure mode: the flow file has an unknown profile or the graph is over its bound: typed refusal,
exit 2, no partial answer (as AFL-V1-006). Acceptance: the five scenarios as Go tests, the release
smoke test with `corvint-docs` absent, and the APK-V0-007 comparison test. Rollback: revert the
commit; `runFlowsShim` again forwards `flows impact` to `corvint-docs`, and APK-V0-007 returns to
blocked.

### Requirement: AFL-V1-008 One docs command group before 1.0

Source: R42 (panel pick) B4 (docs-mcp finding 20). The three look-alike docs command families,
`docs flows generate` / `docs flows check`, `flows docs` / `flows docs maintain` and
`docs maintain`, MUST be renamed into one command group inside this change's window, so the verbs
move once. The new names MUST be recorded in this change's design before the rename commit. Each
old name MUST stay as an alias for one release that runs the same command and prints a notice
naming the new name. The rename MUST land before change `user-docs` and the command table of change
`mcp-tool-table` are written.

#### Scenario: Old name still works with a notice

- **GIVEN** a build with the renamed group
- **WHEN** the user runs `corvint-docs docs maintain --preview`
- **THEN** the command runs as its new name does, and stderr prints a notice naming the new name

#### Scenario: Help lists one group

- **WHEN** the user runs `corvint-docs --help`
- **THEN** the three families appear under one group, and the old names are marked as aliases

Failure mode: an alias and a new name diverge in output: the alias test fails the build. Acceptance:
the two scenarios as Go tests and a golden of the help text. Rollback: revert the rename commit;
the old names return as the only names.

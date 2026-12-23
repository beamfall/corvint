# Web aliases and Vitest file selection (V1-5844, V1-5270, V1-5801)

## V1-5844: aliases

Two web repositories map `@/` in a referenced tsconfig and again in the Vitest config. The adapter
read neither, so about 3,400 imports were bare and undeclared and one web change kept the whole
TypeScript suite.

### Decisions

- **A solution config is recognised by its empty `files` list.** That is the form TypeScript
  documents. A `tsconfig.json` with `references` and its own files keeps its own aliases
  (TJAA-V0-1170).
- **The referenced config must hold the importer by its own lists.** TypeScript also puts imported
  files in a program. Following that needs the aliases being resolved, so such an importer is
  refused and named, not guessed (TJAA-V0-1171).
- **The Vitest proof is over the whole repository, import by import.** Comparing the two tables as
  text would need a rule for every spelling. Comparing the path each import gets needs none, and one
  import that differs keeps the suite (TJAA-V0-1174).
- **Any plugin blocks the proof.** A plugin can add aliases and Corvint does not run the config. No
  list of trusted plugins is kept (TJAA-V0-1176).
- **An unproven Vitest config now blocks at the alias.** For a solution config the reason was
  `bare-import-undeclared`; it is now `path-alias-unresolved` with the config line. The suite is
  kept in both cases.

### Measurement

Planner only, no web test run. Six recent merges of each repository, `corvint affected --base` with
a build of the base and of this change. "TS" counts selected TypeScript units.

| Merge | Selected before | Selected after | TS before | TS after | Verdict after |
|---|---|---|---|---|---|
| core 7ac935a8e | 175 | 175 | 1 | 1 | narrowed, TypeScript suite added |
| core b80fac448 (1 web file) | 260 | 260 | 33 | 33 | narrowed, TypeScript suite added |
| core 02c3b6be7 | 177 | 177 | 0 | 0 | narrowed, no TypeScript suite |
| core 7be0e4f78 | 238 | 238 | 0 | 0 | full, `unowned-path AGENTS.md` |
| core 89deab6c8 | 229 | 229 | 1 | 1 | narrowed, TypeScript suite added |
| core 252fafca4 (28 web files) | 358 | 610 | 119 | 371 | narrowed, TypeScript suite added |
| web a6ed2d0 | 28 | 28 | 18 | 18 | full, `go:module-path-unresolved` |
| web 3500c8c | 81 | 81 | 71 | 71 | full, `go:module-path-unresolved` |
| web 1b8b76d | 16 | 16 | 5 | 5 | full, `go:module-path-unresolved` |
| web f36c1f7 | 22 | 22 | 5 | 5 | full, `go:module-path-unresolved` |
| web 18f81c2 | 22 | 22 | 12 | 12 | full, `go:module-path-unresolved` |
| web a5b5b83 | 26 | 26 | 16 | 16 | full, `go:module-path-unresolved` |

The aliased edges now exist: 252fafca4 names 252 dependent tests that only the suite covered before.
No measured merge runs fewer tests yet, because other reasons still keep the suite:

| Reason | Core before | Core after | Web before | Web after |
|---|---|---|---|---|
| `bare-import-undeclared` | 3421 | 2 | 25 | 2 |
| `path-alias-unresolved` | 0 | 0 | 0 | 2 |
| `relative-import-unresolved` | 54 | 57 | 22 | 22 |
| `dynamic-import` | 27 | 27 | 23 | 23 |
| `test-runner-ambiguous` | 44 | 44 | 0 | 0 |
| `test-runner-unknown` | 29 | 29 | 0 | 0 |
| `e2e-runtime-dependency` | 7 | 7 | 0 | 0 |
| `unparsed-source` | 3 | 3 | 0 | 0 |
| `executable-config-unresolved` | 2 | 2 | 1 | 1 |

- Core's `executable-config-unresolved` is the `include` list of its Vitest config and the
  `globalSetup` of its Playwright config. A reader of a literal `include` exists but is switched off
  until its fault reports are in (SLF-V1-006), so it stays off here.
- The web repository's Vitest config has plugins, so its alias stays unproven and is named.
- None of these drops the suite on its own. V1-5801 below takes them up by counterfactual.

## V1-5270: only the selected Vitest files

### Decisions

- `corvint test` always adds `--only-test-files` to the Vitest provider command. The criterion is
  unconditional, so an opt-in through the declaration was rejected. A provider older than the flag
  refuses it, which leaves its units `NOT_RUN`; both programs ship together.
- A filter is a substring, so the claim is made after the run: the files in the report must equal
  the named files. One extra file also counts as a difference. That costs a full run when one test
  file's path contains another's, and it keeps the receipt's claim exact.
- The provider, not `corvint test`, runs the full command after an unproven filtered run. It holds
  the report, the timeout and the process boundary already.
- A failure seen only in the filtered run stays in the receipt, so the second run cannot hide it.
  A filtered run that timed out or crashed is reported as that and is not repeated.
- A selected file that Vitest did not list is `NOT_RUN`. Before, it was `PASS` on the strength of
  the suite, though its tests never ran.
- The verdict tier of a Vitest provider is now `file`. SLF-V1-007 states that the tier is the one
  of the execution, and that execution changed. Its test expectation moved from `full` to `file`.
- An open TypeScript frontier still adds the declared full command, as AFP-V0-2750 requires.

### Measurement

The planner is unchanged by this ticket, so the counts above hold after it. In each measured merge
a frontier is still open and the declared suite still runs, so the filter saves no time there yet.
Core also has to declare `providers.vitest`: its declaration names only the TypeScript command.
No web test run was made and no time saving is claimed.

## After merging the JSX text rule (AFP-V0-905)

The repaired adoption work was merged with both sides kept; only two generated spec files
conflicted. Its rule keeps `unparsed-source` for JSX text that may hide code. The same twelve
merges were planned again with a build of the merged tree. No selection, count or verdict changed.
One reason did:

| Repository | `unparsed-source` before the merge | After |
|---|---|---|
| core (7ac935a8e) | 3 | 20 |
| web (a6ed2d0) | 0 | 2 |

Paths under `internal/web/app/src/` are shortened to `src/`. The files that raise it:

- web: one test and one component (a private repository, so they are not named here).
- core, before and after: `src/areas/viewer/components/LibraryLetterRail.tsx:14`,
  `src/components/assign/AssignDialog.test.tsx:474`, `src/storybook/Workspace.stories.tsx:68`.
- core, new, under `src/areas/`: `console/PairingPrompt.test.tsx:140`,
  `console/sections/Plugins.test.tsx:1933`, `console/sections/Plugins.tsx:1611`,
  `manage/pages/BulkOpsPage.tsx:373`, `manage/pages/NavOverridePage.tsx:673`,
  `slideshow/SlideshowPage.test.tsx:454`, `viewer/components/MediaItemCard.test.tsx:664`,
  `viewer/components/feeds/FeedFollowPanel.tsx:126`, `viewer/pages/MyDataPage.tsx:149`,
  `viewer/pages/PlayerPage.test.tsx:1957`, `viewer/player/useChromeAutoHide.test.tsx:78`,
  `viewer/player/usePlayerShortcuts.test.tsx:133`,
  `viewer/player/visualizer/visualChoice.test.tsx:259`.
- core, new, elsewhere: `internal/web/app/scripts/generate-graphql-map.mjs:73`,
  `src/components/beamfall/surface/index.tsx:92`, `src/components/layout/DetailHeroLayout.tsx:28`,
  `script/web-responsive-sheet.mjs:45`.

The other counts of the table above are unchanged. What keeps each repository wide:

- **web runs every test because of one Go test.** `go:module-path-unresolved` is now an entry of
  that test's package alone (AFP-V0-900), but the package reads paths Corvint cannot bound, so
  every change reaches it. The one-file merge 1b8b76d has no other unknown. Without it, the
  TypeScript reasons still add the whole Vitest suite to a change that reaches them.
- **core adds its TypeScript suite for every reason in the table.** Removing `unparsed-source` alone
  would drop no suite. Most sites are style sheet imports (47 of the 57
  `relative-import-unresolved`), Playwright files that Vitest might also claim (44) and Storybook
  files with no known runner (27 of the 29 `test-runner-unknown`).

`TestProvenAliasKeepsJSXTextUnknown_V1_5844` checks that a proven alias does not clear the new
unknown, in an importer and in a Vitest config.

## V1-5801: which unknowns keep the whole suite

### Counterfactual

A throwaway build could drop chosen kinds of unknown from a plan. Each measured merge was planned
with all kinds dropped, with each kind dropped alone and with each kind left alone.

- **Core 7ac935a8e and 89deab6c8:** any one of eight kinds left alone keeps the suite, so all eight
  must go. The ninth, `path-alias-unresolved`, has no site there and decides nothing.
- **Core b80fac448 and 252fafca4:** whole even with every kind dropped, because they also select
  files with no known runner (18 and 46). So no kind can be tested alone there. That the same eight
  must go as well is inferred from the two merges above.
- **Core, the other two:** one has no web change at all and one changes a file no graph owns.
- **Web, one merge of six:** only the Go test outside a module decides it. Four others are whole
  because they change a file no graph owns, and the last for that and for its Go test.
- **Web, the one-file change of criterion 4:** any one of the six kinds it has keeps the suite, and
  so does the Go test. Without them it selects 18 units, ten of them Vitest files.
- **Every merge** also needs a committed test inventory (`TIV-V1-006`), which neither repository
  has. Core also needs a Vitest provider declaration.

The first run of the "left alone" cases was void: the kind names lacked their `typescript:` prefix,
so nothing was dropped. The results above are from the corrected run.

### Decisions

- **A literal `import()` is an edge** (`TJAA-V0-1180`, `1181`). Two accepted sentences say
  otherwise. They stay as they are, with a proposed amendment beside them.
- **Images, fonts and self-contained style sheets are edges** (`TJAA-V0-1182`, `1183`). A sheet that
  names another file, or that a PostCSS config may rewrite, keeps its unknown: resolving it would
  hide the file it names.
- **Reading `test.include` to tell that a path is no Vitest test does not turn on SLF-V1-006.** That
  switch lets a literal config close its own unknown. Here the unknown stays raised, and the list
  only decides whether a story or a browser test is claimed by Vitest (`TJAA-V0-1184` to `1186`).
- **The Go rule belongs to `corvint test`, not to the graph** (`STR-V0-8766`). The package reads
  paths named by its environment, so the graph is right to select it for every change. But the
  repository has no `go.mod`, declares no Go run, and `go list ./...` cannot list the package. A run
  that could never include it need not become the full run because of it. The plan names it as
  excluded. A changed path in its directory, or any other reason to select it, keeps the full run.
- **New edges must not drop a test** (`TJAA-V0-1187`). The first measurement lost two tests in one
  merge. A module without tests names the changed file in a string, and its users were followed only
  while no test reached that file. A literal `import()` edge now reached it. The unit carries a mark
  that keeps the old answer. Stories and helpers that are no longer tests carry the same mark.
- `SLF-V1-005` and `SLF-V1-006` stay off, so `executable-config-unresolved` stays in both
  repositories. `unparsed-source`, undeclared bare imports and computed loading also stay.

### Measurement

The same twelve merges and the one-line edit, planned by the build before and after this ticket.
"Whole" means the full web suite runs. The last column assumes a current inventory, and for core
also a Vitest provider. Counts are selected test files.

| Case | Before | After | With an inventory |
|---|---|---|---|
| core 7ac935a8e | whole, Vitest 1 | whole, Vitest 1 | whole |
| core b80fac448 | whole, Vitest 10, Playwright 5, unknown 18 | whole, Vitest 10, Playwright 20, unknown 1 | whole |
| core 02c3b6be7 | whole, no web test | whole, no web test | no web run, before and after |
| core 7be0e4f78 | whole, no web test | whole, no web test | whole |
| core 89deab6c8 | whole, Vitest 1 | whole, Vitest 1 | whole |
| core 252fafca4 | whole, Vitest 320, Playwright 5, unknown 46 | whole, Vitest 322, Playwright 22, unknown 1 | whole |
| web a6ed2d0 | whole, Vitest 18 | whole, Vitest 18 | whole |
| web 3500c8c | whole, Vitest 70, Node 1 | whole, Vitest 70, Node 1 | whole |
| web 1b8b76d | whole, Vitest 5 | whole, Vitest 5 | **5 Vitest files**, whole before |
| web f36c1f7 | whole, Vitest 5 | whole, Vitest 5 | whole |
| web 18f81c2 | whole, Vitest 12 | whole, Vitest 12 | whole |
| web a5b5b83 | whole, Vitest 16 | whole, Vitest 16 | whole |
| web a5b5b83, one-line edit | whole, Vitest 152, Node 1 | whole, Vitest 152, Node 1 | whole |

What still decides, after this ticket:

- core 7ac935a8e and 89deab6c8: seven kinds, each enough alone; `test-runner-ambiguous` is gone.
- core b80fac448 and 252fafca4: one script test with no known runner, enough alone, and the kinds.
- core 7be0e4f78 and web a6ed2d0, f36c1f7, 18f81c2 and a5b5b83: a changed file no graph owns, which
  runs every test by an owner decision (RNC-V1-004). For the web ones the Go test decided too.
- web 3500c8c: its Go package is reached by more than its own reads, and it changes unowned files.
- the one-line edit: `executable-config-unresolved`, `path-alias-unresolved`, `unparsed-source`,
  `relative-import-unresolved` and `bare-import-undeclared`, each enough alone; `dynamic-import` no
  longer is. 152 Vitest files are selected because open unknowns reach them. The unresolved relative
  imports alone select all 152. All 22 remain. 19 of them name tracked files
  in folders called `vendor` or `build`, which the repository walk skips by name.

One of twelve merges narrows, and only once its repository commits an inventory. No merge lost a
test: the units that left the core plans are stories and Playwright helpers, which hold no test.

A real Vitest 3.2.4 ran once through a narrowed `corvint test` in a neutral repository with a Go
test outside every module. The change was to a page that one test reaches by a literal `import()`.
The runner got that one file, `src/route.test.ts`; the unrelated test file did not run.

## Repair round 1: silent misses found by a cold review

A review found plans that said bounded, with no unknown, and left out a test that depended on the
change. The rule for this round: a plan may say that only if every dependent test is in it. A shape
the reader cannot prove keeps the suite.

### Decisions

- **What starts Vitest is read from an allow-list of words, not searched for a flag**
  (`TJAA-V0-1188`). The old check looked for `--config` in package scripts with a pattern. An
  escaped quote, `npm run unit -- --config ...` and a script file each got past it. Scripts are now
  decoded as JSON and followed through other scripts, and every command file, program and module is
  read. A word after the binary that is not on the list refuses the proof. So do arguments passed
  on, a binary held in a variable and a config import that is not in a known config.
- **Config options are an allow-list too** (`TJAA-V0-1189`). A list of dangerous names would miss
  the next option. A key or value the list does not know raises the config unknown at its line, and
  every test the config governs gets an edge to the config, so closing the unknown selects them all.
- **Hidden folders that hold commands are read**: `.github`, `.husky`, `.vscode` and others. The
  repository walk skips them, so this needs the wider walk the Go adapter already does.
- **Every mock loader is an edge or an unknown.** `vi.importActual` was neither. The same function
  now reads all the members of `vi` and `jest` that name a module. The object passed on or renamed
  is an unknown. `SLF-V1-004` lists the members and is accepted, so its text has a proposed
  amendment.
- **An alias key with `:` is refused**, and an address is skipped only when no table claims it.
- **A filtered Vitest run measures no coverage** (`STR-V0-8762`). Part of a suite cannot meet
  thresholds set for all of it. The full command still measures.
- **The graph cache profile is `/6`.** The mark of `TJAA-V0-1187` changed what an entry holds.
- **The test of `STR-V0-8766` depended on the machine.** A `go.mod` above the temporary folder
  governs every fixture in it, and then the full Go plan is right. The test now makes its repository
  in a folder that no module file is above, and ignores the user's Go settings file.

Left alone: a config file that is itself listed as a selected test is older than this lane. So are
Jest options that name a module, which this lane never read.

### Measurement

The twelve web merges were planned again with the code of this round. One of twelve still narrows,
the same one as before: 5 Vitest files, and only with a committed inventory. It changes one shell
script, and no TypeScript edge can carry that change further. The other eleven keep the suite whole
as before. No merge selects fewer Vitest files.

The round costs two Core merges part of what the last step gained. One script there holds the
Vitest binary in a variable, which `TJAA-V0-1188` refuses, so `TJAA-V0-1184` to `TJAA-V0-1186` do
not apply. Those plans select 5 Playwright files and 18 or 46 files with no known runner, where the
last step had 20 or 22 and 1. The suite was whole in both cases.

Two harmless shapes had been refused at first and are now read: a type-only import of `vitest/node`
and a package's own entry that ends in `/vitest`.

`--coverage.enabled=false` was tried with Vitest 3.2.4, 4.1.12 and 5.1.0 and a line threshold of
100. The whole suite passed. One file of two failed on the threshold with coverage on, although its
test passed, and passed with coverage off.

## Repair round 2: closed lists

A second review found more forms of the same two misses: other ways to start Vitest, and config
values that a check of the option name alone let pass. Both rules listed bad forms and let the rest
through. They are now closed lists. A form that is not on the list keeps every governed test.

### Decisions

- **A start is a sentence of a small grammar** (`TJAA-V0-1188`, `vitest_commands.go`). A text is
  split into words before it is split into commands. A text that cannot be split simply is refused.
  A command that names Vitest, or a script that reaches it, must be a listed runner, the binary and
  listed flags with plain values. Any other program beside a start is refused too, unless it is one
  of the listed commands. Each kind of file has its own rule for what is a command.
- **`NODE_OPTIONS` refuses wherever it is tracked**, whatever its value. A closed list of harmless
  values would be a second grammar for no measured gain.
- **A config option passes by its name and its value** (`TJAA-V0-1189`). The value is made of plain
  literals, or it is one of the named forms such as an alias table. One checker reads the values of
  every option, so an option with its own check cannot skip the rule.
- **The specification holds the lists, and a test compares them with the code.**
  `TestVitestClosedListsMatchTheSpec_V1_5844` fails when either side changes alone.
- **`vi` and `jest` are matched by where the name comes from.** A mock object is refused when it is
  passed on only if the name is imported from `vitest` or `@jest/globals`, or is an unbound global.
- **A filtered run says `NOT_MEASURED`** (`STR-V0-8767`), in the receipt and in the printed text.
- **No backstop.** The idea was to report an unknown when aliases narrow the plan and a changed file
  reaches no test. The plan does not know that aliases did the narrowing: an adapter hands the graph
  only its unknowns. That needs a new field through the graph and its cache. A wider form without
  that field, an unknown for any TypeScript file that reaches no test, was measured in a scratch
  build. It changed none of the twelve merges and none of 29 one-line edits. It proves little,
  because the edits already kept the whole suite for other reasons. The wider form would also change
  what `AZU-V0-006` reports for repositories without aliases.

### Checks of the tests

Each branch of the grammar, of the file rules, of the option rule and of the mock rule was broken by
hand, 129 changes in all. The first run left 25 alive. Tests were added for each, and now every
change fails a test. The work also found a wrong refusal: the `|` that opens a YAML block was read
as a pipe, so a plain start on the first line of a block was refused.

### Measurement

The twelve merges give the same plans as before this round. One narrows, with the same 5 Vitest
files, and only with a committed inventory. No merge gained or lost a Vitest file.

### Harmless forms that are refused

`cd web && vitest`, `NODE_OPTIONS=--max-old-space-size=4096`, `--typecheck`, a call through
`turbo`, `nx` or `npm-run-all`, a repository script beside a start in one command, a lint rule name
such as `vitest/no-focused-tests` in a lint config, `test.css: true` and `resolve.conditions`. Each
keeps the suite. None changed a measured merge.

## Closing repair

A last cold review found five more gaps in the closed lists. Every fix is narrower text matching.

- **A workspace file is refused by its name, before its kind is asked.** The name was one branch of
  the module rules, behind a check that let a module without a `vitest` string pass. A plain list
  exported from `vitest.workspace.ts` was silent, and so was a change to that file itself.
- **Vitest finds a config by six exact names.** `vitest.config.e2e.ts` counted as the config of its
  folder and hid the `vite.config.ts` that a plain run loads. It is still read as a config, so its
  own unknowns stay. `prefixedConfig`, which other runners share, is unchanged. A
  `vite.config.e2e.ts` stays read as a config that may govern, which can only keep more tests.
- **A type import is one clause.** The old pattern ran on to a later statement when no semicolon
  stood between them.
- **A `#` is a comment only when it surely is one** (`vitest_comments.go`). The reader follows
  quotes over lines, escapes and YAML values. When it cannot tell, it keeps the text, and the
  grammar refuses it if it names Vitest. Batch, PowerShell and fish files keep every `#`, because
  their quoting differs.
- **A `/pattern/` after `run` is refused**, since pnpm runs every script it matches.

Each new guard was broken by hand. Guards whose change no test could see were removed or given a
test.

The twelve merges and 29 one-line edits measured above were planned again with the code before and
after this repair. Every plan has the same tests, unknowns and scope.

## Review 4 repair

- **Only a config that the runner finds by itself ends the outward search** (`TJAA-V0-1190`). The
  deepest folder with any config used to win, so `packages/web/vitest.config.e2e.ts` hid the root
  `vitest.config.ts` that a plain run loads there, and a change to the root file dropped the test.
  Jest and every other runner had the same fault. Now a config with another name is kept, the
  search goes on, and the two together raise `typescript:test-runner-ambiguous`, as two configs in
  one folder already did.
- **One table of names per runner**, `defaultConfigNames`, from the documentation of each.
  `foundVitestConfig` reads it too. WebdriverIO and the Storybook test-runner are not in it, because
  no name was found that is stated for certain. Leaving a name out keeps more tests.
- **A text laid out over lines is one text** when it is checked for a script pattern or for a script
  it does not spell out. That covers a line with a mark at its end and every value of YAML but a
  `|` block. Refusing any line that ends in `run` was the other choice. It would refuse a plain
  `pnpm run \` with a known script below it, and miss a `pnpm` with the pattern alone.
- **`$'` is a quote of its own only at the start of a word or after `=`.** In `$$'a\'` and `\$'a\'`
  the dollar belongs to what stands before it. The reader keeps the text there.
- **A backslash in a block of a Windows workflow keeps the text**, since PowerShell takes it as a
  letter. A step for `cmd` keeps all of it: `#` starts no comment there.

The root and a folder directly below it count as equally near. That is how the folders were compared
before, and it can only add an unknown, so it stays and the requirement now says it.

43 small changes to the new guards each fail a test.

## Review 5 repair

- **A run that starts above a found config is loud** (`TJAA-V0-1190`). A root `vitest run` or `jest`
  uses the root config for the tests of `packages/web` too, though that folder has a config of its
  own. A change to the root config dropped those tests without a word. Now a Vitest or Jest config
  hides those above it only when nothing in the repository is seen to start its runner above it
  (`runner_starts.go`). Otherwise both govern, and that raises `typescript:test-runner-ambiguous`.
  The change only adds governing configs, so no plan can lose a test by it.
- **Vitest and Jest only.** Every other runner with a config keeps the suite already.
- **What cannot be placed counts as the root.** The reader follows a package script, which starts in
  the folder of its `package.json`, and `cd FOLDER && COMMAND`. Any way up, variable or flag of a
  package manager before the runner goes to the root. The cost is a wider plan, never a missed test.
- **Nothing is read without a config that hides another**, so most repositories pay nothing.
- **The search for the folders of a run is a reader of its own**, not a use of the closed grammar of
  `TJAA-V0-1188`. That grammar covers Vitest only and says whether a line is safe, not where it
  runs. The list of files and the reading of one are shared.
- **Two odd line breaks are stated as limits** of `TJAA-V0-1188`: a `\` that splits a script name in
  a quoted YAML value, and one that splits the name `vitest` in a shell file. Nobody writes these by
  habit, and joining lines before every rule would change what each rule reads.

2026-12-23: the owner accepted all six parts of the web test selection wording (V1-5844, V1-5270, V1-5801).

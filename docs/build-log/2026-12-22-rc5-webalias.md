# Web aliases and Vitest file selection (V1-5844, V1-5270)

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
- None of these is both small and enough to drop the suite on its own, so none is changed here.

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

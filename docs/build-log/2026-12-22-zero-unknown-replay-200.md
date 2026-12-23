# The zero-unknown replay over 200 merges

V1-4692, AZU-V0-009 and AZU-V0-10043. The replay runs and reports each merge. Qualification is
not reached: 194 of 200 merges have an unknown and no merge has a complete safety receipt.

## What was missing

`script/affected-zero-unknown-replay.sh` existed. Four things stopped its use:

- The later merges could not be listed. The public history was rewritten, so the eight frozen
  merges are not ancestors of `main`. The first of them, `8e2c13aa9`, has one copy with the same
  tree and the same first-parent tree: `3ab8f6663`. The replay now lists later merges after that
  copy and names it as `anchor`. The frozen list is unchanged.
- One run over the whole list takes about half an hour. `--part I/N` replays a slice.
- A run stopped by a time limit left a report that looked whole, and a run that failed early left
  the report of the run before it. Both happened during this measurement. The report now has
  `planned`, and a run first removes an earlier `report.json`.
- Nothing produced a safety receipt. `--observe MERGE` does.

## Unknowns

The candidate was built from this change on base `a2ade98a3` (SHA-256 `35fbeeb7cd46`). The list is
the eight frozen merges and the 192 merges after them, replayed one at a time on the Linux host.

| Frozen merge | Unknown, 2026-11-15 | Unknown now | Selected units |
|---|---|---|---|
| `8e2c13aa9` | 79 | 63 | 594 |
| `39c031980` | 7 | 7 | 401 |
| `d436dff76` | 76 | 75 | 561 |
| `6c33df33b` | 58 | 57 | 527 |
| `ea770fa17` | 62 | 61 | 331 |
| `24d8c04f9` | 3 | 3 | 259 |
| `f13f52b16` | 77 | 64 | 276 |
| `9fdc2f02e` | 3 | 3 | 256 |

Six of the 200 merges have none: `02e28084c`, `9f4d5d89a`, `f60e4ec67`, `319827f06`, `4a9a49b0c`
and `51a811d35`. Another 111 have 1 to 8, 78 have 13 to 99, and five have 119 to 550.

No unknown was removed by this change. Each class below lacks a proof, so it stays:

| Class | Merges | Why analysis cannot prove the answer |
|---|---|---|
| `shell:foreign-invocation-unmodelled` | 185 | Another language can run a script by a computed path. A text search finds literal names only. A reviewed declaration would close it, but the replay never changes the declarations of a historical tree. |
| `go:build-constraint-variants` | 123 | The changed package has files for other systems. One host runs only its own variant (AFP-V0-580). |
| `python:conditional-import`, `python:dynamic-import` | 89 | The imported name is chosen at run time. |
| C-family, .NET, Swift and TypeScript classes, `ruby:implicit-test-dependency` | 79 or 80 | A wide change makes the fixtures of these languages take part. Their includes, host modules, computed imports and computed test settings are not in the tree. |
| `go:nested-module-frontier` | 70 | The historical trees hold a second module, `tools/local-authority`. HEAD does not. |
| `python:absolute-import-unresolved` | 55 | The module is not in the tree. |
| `NO_SELECTABLE_TEST`, `UNSELECTED_BINARY_CONSUMER`, `UNOWNED_DIRTY_PATH`, `UNINDEXED_SOURCE_PATH`, `E2E_UNMAPPED_CHANGE` | 7 to 43 | The tree names no test, owner or flow for the path. |
| `shell:foreign-callers-invalid`, `shell:foreign-callers-changed`, `shell:read-scopes-changed`, `shell:test-inputs-changed`, `go:gated-root-locators-changed` | 1 to 29 | The merge changes a declaration, or its declaration is incomplete under the current rule. |
| `go:unobserved-module`, `kotlin:java-dependent`, `cfamily:jni-boundary` and the other Ruby, .NET and TypeScript classes | 3 to 9 | The dependency leaves the languages or modules the plan can read. |

A plan for the base commit itself has 67 unknowns, so new merges keep adding to the list. The
class that would help most new merges is the first one: 224 of 254 tracked shell files have no
caller declaration.

## Safety receipts

The command was proved on one merge, `4a9a49b0c`, which has no unknown and changes two Go files.
Its parent and merge suites have 277 Go units each and it has four mutants. Both
suites and the first mutant ran against all 277 units. That mutant has 22 killing tests, all in
the selected package `tools/release-binary`, so no miss was seen. This is not a safety result: the
other three mutants did not finish, and the receipt says so. The run was made in budgeted calls,
and each call continued from the units the one before it had finished.

The projected time for that merge is about one hour, four units at once. For all 200 merges it is
about 14,000 hours: they have 78,408 candidate mutants, and each needs the whole Go suite. The
median merge has four, and three merges have 6,812, 9,351 and 17,685. The eight frozen merges have
1,376, which is about 250 hours. The full run is NOT_RUN.

More time alone does not complete the receipts either. Only 17 of the 200 merges change no file
without mutation operators. At the proved merge another 373 inventory units are not Go: 230 tests
in other languages, many of them fixtures under `testdata`, and 143 drivers, which are commands
and not tests. Nothing here runs them. The specification does not say what counts as evidence for
either, or whether a uniform sample of mutants is enough. These are owner decisions.

## Decisions

- Units run one package at a time in one clone, so a run can stop and continue, and a time limit
  leaves no child process.
- The Go test cache is off. It does not see files that a child process of a test reads.
- A test that gives no outcome under a mutant counts as a killer. That can report a false miss.
- A deleted line has no mutant. The parent's tests are compared instead.

Rollback: revert this change. The replay then lists the frozen merges only when `--through` holds
them.

2026-12-23: the owner accepted AZU-V0-10043.

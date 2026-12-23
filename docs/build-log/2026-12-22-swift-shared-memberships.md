# 2026-12-22: A file belongs to every Swift target that compiles it

Ticket V1-5845, `SATS-V0-790` to `SATS-V0-797`. The change is
`docs/specs/openspec/changes/swift-shared-memberships`.

A fixture with one file in two targets reproduced the report. The plugin kept the first target,
raised `swift:overlapping-target-membership`, and a change to the file ran the whole Swift suite.
The new Swift tests for shared files fail on the plugin code of the base commit.

## Decisions

- Several units of one plugin may own a path when the plugin declares it. The other plugins keep
  the duplicate owner error, and so does a path that units of two plugins declare.
- `OwnerOf` still names the first owner, for a label. Each use that decides what a change reaches
  takes all owners: the seeds, path imports, declared callers, readers, witnesses and the
  application flows.
- An import resolves to the module it names. Two targets that share a file get no edge between
  them, so a test of the first is not selected for a change to another file of the second.
- A membership is proven when the build file has no condition, or when the manifest is literal. A
  platform filter, a source setting, an unread configuration file and two SwiftPM targets of one
  package are not proven. Then each target bears an entry that names the file, the reason and the
  targets.
- Up to 32 targets may own one file. Past that, or when a target lists more paths than a unit may
  hold, the first target keeps the file and the entry widens the plan, as before this change.
- A changed file counts as covered when a test of any of its owners is selected. `AZU-V0-006`
  already counts every test that the same path reaches. An owner without a test is reported when no
  owner of the file has one, or when a file of its own changed too: a test of the other owner sees
  nothing of that file. This affects a report and never drops a test.

## Measurement on the application checkout

The probes ran on a Linux host, on a scratch export of the application checkout at 2e350d5f with the
two declarations of the earlier entries in a scratch commit. Images and text files of one design
catalogue were left out; no Swift file is among them. Each probe added one line to one file and ran
`corvint affected --base HEAD`, first with a build of the base commit and then with this change.

| Probe | Before | After |
|---|---:|---:|
| source targets of the package that bear no Swift entry | 0 of 23 | 5 of 23 |
| source targets that bear the overlap entry | 21 of 23 | 0 of 23 |
| source targets that bear the preview directory entry | 18 of 23 | 18 of 23 |
| test targets of the package that select themselves alone | 4 of 5 | 5 of 5 |

- The five are `BeamfallAppStorePolicy`, `BeamfallMobile`, `BeamfallSearch`, `BeamfallTV` and
  `BeamfallWatchCore`. They select 11, 9, 11, 6 and 10 of the 21 test targets.
- The watch application is an Xcode target with its own source directory, outside the 23. It bore
  the overlap entry before and bears no Swift entry now.
- Of the 910 files that several targets compile, one has six targets and no other has more than
  five.

### The preview directory (open)

The earlier entry said that the preview directory holds two source targets. It holds 18. Sixteen
others bore both entries, and the overlap entry hid the second cause.

This is not an overlap. A script builds the preview application from a copy of several modules, and
no build target owns its files. The project declares which modules the directory reads, and accepted
`SATS-V0-773` makes the entry bear when a change reaches one of them or something they depend on.
The 18 targets are those modules and their dependencies. To narrow them, the script would have to be
a test the plan can select. That changes an accepted requirement, so it needs the owner and is not
part of this change.

## Fault check

A second program read the project file and the manifest on its own, without the plugin's code. For
each probe it computed which test targets depend on any target that compiles the changed file.

- After the change, 38 plans bore no Swift entry: 18 of the probes above, and 20 for more files of
  the six newly narrowed directories. None lacked a test target that the program required.
- These plans select up to four targets that the program does not require. The program reads only
  declared dependencies, and the plugin also follows imports. The cause of each extra target was
  not traced, since an extra target only costs time.
- The same check on the plans of the base commit found 17 that lacked a required test target. Each
  of them bore an entry, so the whole suite ran. The check can therefore see a missing test.

The check compares graphs. No Swift toolchain was on the host, so no fault was put in the
application's code and no test time was measured.

## Mutation check

Each new rule was broken once, 42 times in all, and the focused tests ran on each result. The first
runs found rules that no test guarded, so tests were added for them. One of those tests showed a
fault in the coverage rule: with a shared file and a file of its own both changed, a target counted
as covered by the other target's test. The last rule of the decisions above states the repair.

41 of the 42 now fail a test. The one that does not is in `coverageGap`: a reached unit whose
witness names a shared file counts for each owner of it. The loops before it already follow the
other owners and the readers of the file, and no fixture was found where this line alone decides.
It was kept because it states the same rule as for a file with one owner, and it only affects the
report of uncovered units.

After that repair the 36 probe plans were made again and did not change. The 20 further plans of the
fault check were not made again.

## Files that the old entry had hidden (2026-12-23)

A review found tests that the new plan missed. The overlap entry of each shared file had kept the
whole suite selected, and so covered files that the plugin never attributed to a target.

- **Symbolic links.** The source walk drops them, while SwiftPM compiles what they lead to. A target
  now owns the Swift files behind a link below its directory. A link the plugin cannot place raises
  `swift:symlinked-source-unattributed` for the whole plugin. An entry for every link was the
  simpler choice. It was not taken, because one linked file would then keep the whole suite.
- **Other readers of the file list.** C-family, macro and binary targets, default target
  directories, manifests and projects, Xcode references, run-script phases and the Maestro and
  Appium search all read the same list. Each now follows a link or keeps an unknown.
- **Synchronized folders.** The entry was raised only for a target that lists the folder. A folder's
  exception set can name another target, so any such object in a project now raises it.
- **Copied Swift files.** A target whose resources phase lists a Swift file now has an edge to it.
- **Imports by product name.** Two platform targets of one framework share a product name. An import
  of that name now reaches both without a declared dependency.

The accepted text of `SATS-V0-764`, and `SATS-V0-009`, are back as they were. The changes to them
are the proposed amendments `SATS-V0-778` and `SATS-V0-797`. The experimental code follows the
amendments before the owner has decided on them.

Checks on this round. Each of 48 rules was broken once, and each break failed a test. A first run
left 11 breaks unseen. New tests closed them, and two pieces of code that no input could reach were
removed. The 36 application probes were made again with the final code. The result is the same: 5 of
23 source targets narrow, and so do the watch application and all 12 test directories. An
independent reader of the manifest and the project file found no missed test target in the 36 plans.
SwiftPM's own treatment of links was not run.

## Names and links that nothing resolved (2026-12-23)

A second review found four faults. All were real, and three were tests missed in silence. They have
two causes: a module name, or a link, that the plugin could not resolve and did not report.

- **Module names.** The rule read the product's file name alone. It took `libKit.a` for a module
  `libKit`, and ignored build settings. It now collects every name that the target, its product
  reference and its settings give, and asks whether the project files leave one open. An import that
  no known target answers then raises `swift:xcode-module-unresolved`, with an edge to each target
  that may be meant. `SATS-V0-796` had listed the silent case as a known unknown. That text is gone.
- **Links below a copied folder or a declared resource.** The path import names the files that the
  walk lists, and the walk lists no link. A link that leads out of such a folder now raises the
  entry for the whole plugin. Following it was not taken: it needs the real path of each file behind
  the link, for a shape the application does not have.
- **More of the same.** A path that goes up with `..` out of a link, a `projectDirPath`, and a
  copied reference whose place is not known were silent too. Each now raises an entry.
- **A test that proved nothing.** `TestPackageBehindALink_SATSV0794` passes on the code before the
  first repair, since the unresolved package already raised an entry there. It guards that behaviour
  and is no evidence for the repair.

Three tests now generate their cases: link shape by reference by build phase, link shape by resource
list, and naming shape by import. They accept a selected test or an `UNKNOWN` plan. What a link
leads to comes from the file system, and what a module is called comes from a table in the test. All
nine new tests fail on the code before this round. Each of 32 rules was broken once, and each break
failed a test. The first run left one unseen, the rule that an aggregate target makes no module, and
a case was added for it.

The 36 application probes were made again with the code before and after this round. The selected
tests and the unknowns are the same in every plan. Still 5 of 23 source targets narrow, with the
watch application and all 12 test directories. The new rule widens none of them, because each native
target there has a literal product reference and settled settings, and the tree has no link to a
source. The other 18 bear the entry of `Preview/UnifiedMac/`, as `SATS-V0-773` requires. The
independent reader found no missed test target.

Not run: Xcode and SwiftPM themselves. How Xcode names a module, and how both treat a link, are
assumptions that no build has checked.

## Importers that are not plain Swift lines (2026-12-23)

A third review found three more silent losses. The rule had read Swift import lines, and only files
that the source walk lists.

- **C-family code.** `@import Kit;`, a generated header, a bridging header or a linker flag named a
  module and got no edge, also with an Objective-C framework in between. The plugin now looks for
  the words of each module name in all that a target reads, and raises the entry where it cannot
  read something. A parser of directives was not taken: each spelling it lacks is a silent loss.
- **Spellings of a Swift import.** A line pattern missed `import A; import B`, a comment before the
  word or after it, and a modifier in front. Any word `import` now counts, in comments and strings
  too.
- **Links in directories that the walk skips.** SwiftPM and Xcode read `vendor` or `build` below a
  target. The plugin now reads the names and links there.
- **Smaller ones.** Blanks before a condition in a setting, a byte order mark, other line ends, and
  `my-kit` imported as `my_kit` are read. Flags of one build file count, and a build rule leaves the
  target's names open.

Each new test fails on the code before this round, apart from the controls that narrow on both and
eight spellings that the line pattern already read. Each of 32 rules was broken once. Seven breaks
went unseen at first, and a case was added for each.

On the application checkout these rules change no plan's scope: 5 of 23 source targets narrow, with
the watch application and all 12 test directories, and the independent reader found no missed test
target.

**Script phases of a target that an import reaches.** The entry of a run-script phase stood only for
a declared dependency, so a target reached by an import alone lost it. It now counts, in a commit of
its own. This one has a price: two test targets of the application compile a file with
`#if canImport(BeamfallViewer)` and an import below it, and that application has an undeclared
script phase. The plugin does not evaluate conditions, so the entry bears on every plan and none of
the 23 source targets narrows. A declaration of that phase in the application's repository, as
`SATS-V0-776` describes, would answer the entry. Reading conditions was not taken here.

## Unread code beside settled names (2026-12-23)

A fourth review found three smaller gaps. All were real.

- **`SATS-V0-774`.** The search for reached targets started at Swift tests anywhere, but at other
  test bundles of the same project only. An Objective-C test bundle of a second project that reaches
  a target with a script phase raised nothing. It now starts at every project's targets.
- **`SATS-V0-796`.** A target with code that the plugin does not read got the entry only if another
  target had an open name or a shared file. It now gets the entry always, with an edge to every
  Xcode target. The edge is needed too: without it a change to the target that the unread code may
  import does not reach the reader, and the plan stays narrow. A C-family import that no known
  target answers raises the entry always as well. The same condition on Swift imports is unchanged.
- **An optional include.** `#include? "Local.xcconfig"` was not read as an include. A missing file
  behind it now raises the entry like any other.
- **A NUL after `import`.** Swift reads it as a blank, and so does the plugin now.

Tests of the round before asserted the old behaviour, and are reversed: with unread code in
`MacTests`, a change to the unrelated `Other` had to select `OtherTests` alone. It now has to select
`MacTests` too and be `UNKNOWN`. That holds for five rows of the C-family table, the build rule, and
four rows of the naming table. The module map row has to bear the entry. This round alters no
test that is older than the change.

Each new test fails on the code before this round, apart from its controls. Each of the five rules
was broken once, and each break failed a test.

**Application checkout, and a correction.** One appended line in each of 23 source targets and the
watch application, on an export of the application's main branch. "Narrow" means that no Swift entry
bears on the plan.

| Declared in the checkout | Narrow before this round | Narrow now |
| --- | --- | --- |
| nothing, as on its main branch | not measured here | 0 of 23 |
| the `BeamfallViewer` script phase only | not measured here | 0 of 23 |
| all six script phases and `Preview/UnifiedMac/` | 5 of 23 | 5 of 23 |

With everything declared the watch application narrows too, and all 24 plans have the same selected
Swift tests and entries before and after. The tree has no Objective-C file or header, so the wider
rule costs nothing there. The counts of "5 of 23" in the sections above came from a prepared copy
that already declared the other five phases and the preview directory. They do not hold for the
application's main branch, and declaring the one phase named in the last section is not enough.

Not run: Xcode and SwiftPM themselves.

2026-12-23: the owner accepted `SATS-V0-790` to `SATS-V0-797`, with the overlap sentences of `SATS-V0-764` and
`SATS-V0-009`.

The owner accepted the whole of `SATS-V0-765` on 2026-12-23, with the sentence that points to
`SATS-V0-793`.

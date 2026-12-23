# 2026-12-22: Swift and C-family selection edges

Tickets V1-5808, V1-5824, V1-5826 and V1-5804.

## C-family SwiftPM targets keep their edges (V1-5808, `SATS-V0-770`)

A fixture package with C, C++, Objective-C and system-library targets showed two defects at the base
commit. A header change selected no Swift test, with the C-family frontier as the only trace. A
change to a Swift target that an Objective-C target depends on selected nothing and reported no
unknown at all, because `observePackage` skipped every target without a Swift file and so dropped
its edges.

Decisions:

- The target stays a unit with no paths. The C-family plugin owns its files, and one file may not
  belong to two units. The unit reaches those files through `PathImports`, which already resolves a
  directory across plugins.
- The edge covers the whole target directory. Honouring `sources`, `exclude` and
  `publicHeadersPath` would narrow on text the scanner may read wrongly, and the C-family plugin's
  include edges do not see SwiftPM's header search paths.
- An Objective-C test target bears `swift:test-framework-unresolved` when a change reaches it. No
  Swift unit holds its tests, so selecting nothing there would be silent.
- A target directory outside the repository root makes the manifest unresolved.

A cold review showed that the first form still lost edges silently. Decisions after it:

- A dependency is matched to targets through the products of each local package. The first form
  compared the declared name with target names only, so a product with another name gave no edge and
  no unknown. The same comparison served Swift targets and Xcode targets, so all three now go
  through one step.
- What that step cannot place raises `swift:unresolved-dependency` on the declaring target. A
  product without a `package:` is taken as remote when the manifest declares any remote package,
  because the manifest does not say what a remote package offers. A plain name is not, since it
  reaches a remote package only under that package's own name.
- A macro target raises the entry: the plugin has no unit for it. A binary target behind a URL does
  not, since no file here holds it.
- Default directories follow SwiftPM's list, the single-target fallback included. A directory that
  is missing raises the manifest entry; before, the target was read as one without files.
- C-family text is searched for process launches, so an Objective-C helper that starts a built
  executable has the launch edge a Swift helper has.

A second cold review showed that the entry of the last round is silent where it matters. It is a
site entry on the declaring target, and the edge that is missing is the only way a change reaches
that target. Decisions after it:

- An unplaced dependency gets an edge to every target it may mean, and keeps its entry. The other
  form, making every plan of that package unknown, would drop the selection the edges give. The
  edges widen only: nothing that was selected before is left out.
- The same fault was looked for in every other entry that sits on one target. A launcher with a
  computed product name now has an edge to every executable. A C-family file that cannot be read is
  a plugin entry as well, because no list of candidates exists for it. A macro target became a unit,
  since a change to its dependencies stopped at it. A package clause that was not read is a plugin
  entry.
- An Xcode target without Swift files is a unit that carries edges and no paths. Raising an unknown
  for it instead would need the same walk over its dependencies and would select nothing. Reading
  its Objective-C stays a non-goal, and a dependency on it keeps the entry it had.
- A binary target with a computed name or path gets no plugin entry. A change to its headers is
  unknown by the C-family plugin's permanent entry, and its other files belong to no unit.

A third cold review found two faults, repaired here:

- The C-family sources of an Xcode target were listed in object id order, and twice when two
  references name one file. The graph refuses such a unit, so no language had a plan. The list is
  now sorted and unique. The search for the same fault found one more: a package that declares a
  name twice, in two `#if` branches, repeated the unit id since targets without Swift files became
  units. Those declarations now join one unit. Two that both hold Swift files are still refused, as
  they were at the base commit.
- A product linked by a plain file reference is matched by its file name across all projects, and an
  unmatched one is an unplaced dependency, as a reference proxy is. A reference that takes
  `BUILT_PRODUCTS_DIR` from its group is not matched.

A fourth cold review found that an unmatched product was not looked for in its own project, where a
build setting in either name hides the match (`$(LIB).framework` against `Lib.framework`). Such a
target now also has an edge to every other target of its project. Comparing expanded build settings
would be narrower, but the plugin does not read them. The review's four other gaps are known
unknowns of `SATS-V0-770`.

A fifth review found that a match elsewhere still hid the project's own target. On a match, the
linking target now also has an edge to each target of its project that records no product, a name
with a build setting, or a name that differs only in case or extension. The match stays placed, so
these edges bring no entry. What a match can still hide is stated in `SATS-V0-770`.

## xcrun's cache file in the describe sandbox (V1-5824, `SATS-V0-766`)

The ticket's compile error does not reproduce at the base commit: the CPU-limit fixture already
declares `let arguments: [UnsafeMutablePointer<CChar>?]`, and hosted run 51078192067 (macOS 15)
prints no compile error. That run fails four describe tests for sandbox reasons, in this order:

1. `couldn't create cache file .../T/xcrun_db-RSqFQ7sY (Operation not permitted)`. The profile let
   xcrun read `xcrun_db` and write neither name.
2. `xcodebuild` cannot load `MobileDevice.framework` (`file system sandbox blocked open()`) and
   aborts. `/System/Library/PrivateFrameworks/MobileDevice.framework` links to
   `/Library/Apple/System/Library/PrivateFrameworks`, which the profile does not let it read.
3. `Failed to open property list '<cwd>/macosx/SDKSettings.plist'`, then
   `xcode-select: Failed to locate 'swift'`.

Decisions:

- The write rules stay as they were: describe reads `xcrun_db` and writes neither name. The first
  form of this change let it write both. That is removed, with its tests. `xcrun_db` tells later
  xcrun calls of the same user where a tool lives, so manifest code could have changed what `git` or
  `clang` run outside the sandbox. The owner has not accepted that cost, and it brings no proven
  gain. A test on macOS now holds that the sandbox refuses the write.
- The refused cache write is a warning, not the cause. In a local probe with `sandbox-exec`, xcrun
  still found swift with only the cache write denied. With only reads of `MobileDevice.framework`
  denied, it failed as the hosted log does (`unable to find utility "swift"`).
- The profile may therefore read that one framework, by the owner's decision of 2026-12-22. Its
  links all stay inside it, so one path is enough. The frameworks beside it stay unreadable, and a
  test on macOS holds both.
- `xcrun_nocache=1` is not set in describe's environment. It widens nothing, but it gains nothing:
  in the same probe xcrun still tried the write and printed the error eight times instead of not at
  all, and it no longer used the cache it may read.
- No hosted run has tested any of this, so the effect there is unproven. V1-5824 stays partial
  until the four tests pass in a hosted macOS run.

## The C-family entry names its possible readers (V1-5826, `SATS-V0-771`)

A fixture with a Swift change, an OpenSpec proposal and an unrelated C program reproduced the
report: `cfamily:link-graph-unmodelled` bore on the plan because the proposal has no owner, and it
named no file.

Decisions:

- The entry stays, and its hint names the files that may read the path. The ticket allows either
  that or leaving the entry out.
- The first form left it out for prose when no C-family text looked able to read the path. A review
  found readers it missed. The proof would need a complete list of the functions that open a file,
  and there is none; assembler, included tables and macros add more. A rule simple enough to trust,
  "no C-family file exists", never applies where the entry does. That code is removed.
- Every C-family file counts as a possible reader, and so do assembler sources and included tables
  the plugin gives no unit. The hint names three and counts the rest, so it stays one line.
- The readers travel in a field of their own, `FrontierReaders`, through the graph cache. Recorded
  sites would have changed how the entry bears.

The whole-package run for this change also showed that `SATS-V0-770` named an Objective-C test
target where a Swift test target had only lost its sources. The entry now needs a C-family source.

## A declaration for unmapped directories (V1-5804, `SATS-V0-772`, `SATS-V0-773`)

A fixture with an independent target `C` and a preview directory outside every target reproduced the
report: a change to `C` selected only `C`'s tests, but `swift:unmapped-source` made the plan
`UNKNOWN`. The change is `docs/specs/openspec/changes/swift-unmapped-sources`.

Decisions:

- The declared directory becomes a unit without tests that depends on the modules it reads. The
  graph then decides when its entry bears, so the selection code did not change.
- That unit owns no path. The first design let it own the covered files. A change to one of them
  would then have lost its `UNINDEXED_SOURCE_PATH`, which runs every suite, and the declaration does
  not say who reads the directory.
- Any defect refuses the whole declaration. A stale entry, an unknown module and an import the entry
  omits count as defects, so a declaration cannot quietly drift from its files.
- A read without an import cannot be proven or refuted: sources compiled into one module need none.
  The project asserts it, and the spec lists it as a known unknown.
- An import the check cannot read whole refuses the declaration. The first form skipped such a line,
  so a backquoted name or a comment after `import` hid a module. The raw text is checked as well as
  the masked text, so prose in a block comment that starts with `import` refuses too.
- The bounded reader refuses a path behind a directory link, as it refused a linked file. The fix is
  in the shared reader; its other callers read the same bytes as before on a tree without such
  links, and treat a linked directory like a linked file.
- A version-specific package manifest is never covered, because the plugin does not parse it.
- `corvint affected --help` does not describe the declaration yet. The spec and the design hold the
  format.

A run of the built command on a small repository showed the plan with the declaration absent, valid,
edited, broken and deleted, each as the tests expect, with the graph cache in use.

The saving on the ticket's application checkout is not measured, and at its commit 2e350d5f none is
expected yet. Plans over a scratch export of that commit, on Linux, accepted a declaration for its
preview directory and showed:

- The declaration works as specified. A change to `BeamfallWatchCore`, which the preview does not
  read, no longer bears `swift:unmapped-source`. The ticket's own probe changes
  `BeamfallListenerCore`, which the preview copies, so it bears the entry with the check command.
- `swift:dynamic-test-discovery` is plugin-wide there, before and after this change, and keeps the
  whole Swift suite by itself. Test targets of the Xcode project depend on applications with
  run-script phases, and `SATS-V0-764` keeps that case plugin-wide. V1-5841 tracks it. The rule was
  completed after the measurement of 2026-12-20, which is why that entry does not list it.
- The `BeamfallWatchCore` change also bears `swift:overlapping-target-membership`.

Narrowing those two entries is separate work; this change leaves both rules alone.

2026-12-23: the owner accepted `SATS-V0-770` and a second readable framework in `SATS-V0-766`,
`Mercury.framework`, which `xcodebuild` also loads. The profile now reads those two and nothing else
below `/Library/Apple`.

2026-12-23: the owner approved new wording for one sentence of `SATS-V0-770`, the one on the two kinds
of target that are still missed when another target records the linked file name. It now excepts the
targets that `SATS-V0-796` reaches. The code already did this and did not change.

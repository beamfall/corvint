# 2026-12-22: Swift and C-family selection edges

Tickets V1-5808, V1-5824, V1-5826 and V1-5804.

## C-family SwiftPM targets keep their edges (V1-5808, `SATS-V0-770`)

A fixture package with C, C++, Objective-C and system-library targets showed two defects at the base
commit. A header change selected no Swift test, with the C-family frontier as the only trace. A change
to a Swift target that an Objective-C target depends on selected nothing and reported no unknown at
all, because `observePackage` skipped every target without a Swift file and so dropped its edges.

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

- The profile now lets describe read and write exactly `xcrun_db` and `xcrun_db-` with eight letters
  or digits, anchored in the Darwin temporary directory. The pattern is one constant, so a test on
  any host checks which names it accepts.
- The write has a cost: `xcrun_db` tells later xcrun calls of the same user where a tool lives, so
  manifest code can now change it. Setting `xcrun_nocache=1` for describe would avoid the write and
  the exposure, at the price of a rescan on each lookup. That choice is left to the owner.
- The SDKSettings message is read as a consequence of step 2, not of the cache write: a cache file
  that cannot be created is a warning to xcrun. Two local probes with `sandbox-exec` on macOS
  support this. With only the cache write denied, `xcrun --no-cache --find swift` (with and without
  `--sdk macosx`) prints the same cache warning and still finds swift. With only reads of the
  MobileDevice framework denied, it fails as the hosted log does: the library is not loaded,
  `xcodebuild` fails, and xcrun is `unable to find utility "swift"`. No hosted run has tested it. So this repair alone may leave the four hosted tests failing. The read
  they would then need is
  `(subpath "/Library/Apple/System/Library/PrivateFrameworks/MobileDevice.framework")`, which this
  change does not add because it was scoped to the cache file.

## Prose no C-family file reads (V1-5826, `SATS-V0-771`)

A fixture with a Swift change, an OpenSpec proposal and an unrelated C program reproduced the
report: `cfamily:link-graph-unmodelled` bore on the plan only because the proposal has no owner.

Decisions:

- The C-family plugin now declares its frontier reach, as the Python and Swift plugins do. The
  link-graph reason joins sources the plugin owns, so an unowned path bears on it only through a
  build input or a file that reads the path.
- Only prose is known to be no build input. The plugin reads no build description, so data, `.txt`
  (`CMakeLists.txt`) and names without an extension keep the entry.
- "Can read" is a lexical over-approximation. A call or constructor whose name suggests a path is a
  read, and only a plain literal with a file extension bounds it. The first form also accepted an
  empty argument list; that was wrong, because `QFile f(path); f.open()` holds its path already.
- Files with an unbounded read are recorded as the reason's `FrontierSites`, which the graph cache
  already keeps. A source-only reason with recorded sites bears on every unowned path. No other
  plugin combines the two for a bare reason except Python's absolute import, whose bare form is
  never an entry.
- The hint names the reader: the unit and the path, or up to three files whose path is not shown.
- `execv` and its family are not reads: the started program is no C-family file. The spec lists this
  with the other known unknowns, which `UNOWNED_DIRTY_PATH` keeps visible.

The whole-package run for this change also showed that `SATS-V0-770` named an Objective-C test target
where a Swift test target had only lost its sources. The entry now needs a C-family source.

## A declaration for unmapped directories (V1-5804, `SATS-V0-772`, `SATS-V0-773`)

A fixture with an independent target `C` and a preview directory outside every target reproduced the
report: a change to `C` selected only `C`'s tests, but `swift:unmapped-source` made the plan
`UNKNOWN`. The change is `docs/specs/openspec/changes/swift-unmapped-sources`.

Decisions:

- The declared directory becomes a unit without tests that depends on the modules it reads. The graph
  then decides when its entry bears, so the selection code did not change.
- That unit owns no path. The first design let it own the covered files. A change to one of them would
  then have lost its `UNINDEXED_SOURCE_PATH`, which runs every suite, and the declaration does not say
  who reads the directory.
- Any defect refuses the whole declaration. A stale entry, an unknown module and an import the entry
  omits count as defects, so a declaration cannot quietly drift from its files.
- A read without an import cannot be proven or refuted: sources compiled into one module need none.
  The project asserts it, and the spec lists it as a known unknown.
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
  run-script phases, and `SATS-V0-764` keeps that case plugin-wide. The rule was completed after the
  measurement of 2026-12-20, which is why that entry does not list it.
- The `BeamfallWatchCore` change also bears `swift:overlapping-target-membership`.

Narrowing those two entries is separate work; this change leaves both rules alone.

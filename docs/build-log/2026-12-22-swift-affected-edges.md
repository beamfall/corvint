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
  that cannot be created is a warning to xcrun. This is inference from the order of the log; no
  hosted run has tested it. So this repair alone may leave the four hosted tests failing. The read
  they would then need is
  `(subpath "/Library/Apple/System/Library/PrivateFrameworks/MobileDevice.framework")`, which this
  change does not add because it was scoped to the cache file.

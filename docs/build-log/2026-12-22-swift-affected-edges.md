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

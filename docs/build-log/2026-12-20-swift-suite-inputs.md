# Swift suite inputs for SwiftPM and Xcode metadata (V1-5788)

On the Beamfall Apple repository (SwiftPM and Xcode, no Go tests), the
selection verdict forced every test whenever `Package.resolved` or
`BeamfallApple.xcodeproj/project.pbxproj` changed. No plugin owns those
paths. Without a Go test universe the AFP-V0-012 attribution is absent, so
`corvint test` maps every UNOWNED_DIRTY_PATH to forces-full (RNC-V1-004).

A change that touches only `Sources/BeamfallMobile/*.swift` already narrowed.
It selected the owning SwiftPM and Xcode test targets (45 tests) with no
unowned path. The permanent `swift:exclusion-evidence-unrepresentable`
frontier still adds the declared Swift suite. That trust boundary is
unchanged here.

SATS-V0-013 adds a closed, plugin-declared rule. The Swift adapter names three
kinds of file as suite inputs of its observed units:

- a SwiftPM `Package.resolved` beside an observed package manifest;
- an observed Xcode bundle's `project.pbxproj`;
- that bundle's embedded workspace pin file.

A dirty suite input becomes `swift:suite-input:<path>`, which adds the
declared Swift suite, under three conditions:

- no plugin owns the path;
- a Swift unit has tests;
- no Go unit has tests.

The path stays unowned for every other plugin's path-open frontier. On this
repository the shell reader `script/check_pbxproj_source_drift.sh` and the
cfamily link frontier still add their suites. A pin file of an unobserved
package, a standalone workspace, `project.yml` and every other unowned path
still force the full run.

## Evidence

Results on a disposable clone of the repository at 7b84769f, with base
7b84769f, for a commit that appends a newline to both pin files and to
`project.pbxproj`:

| Binary | Verdict | Unknowns |
| --- | --- | --- |
| installed 1.0.0-rc.3.dev build 239 | full: unowned-path `project.pbxproj` | 3 UNOWNED_DIRTY_PATH |
| this change | narrowed | 3 `swift:suite-input:` and the swift, cfamily and shell suites |

The Swift-only probe commit (`// probe` appended to
`Sources/BeamfallMobile/AmbientRemoteView.swift`) gives the same result on
both binaries: narrowed, 45 tests selected, zero UNOWNED_DIRTY_PATH, adding
the swift and shell suites.

The live gate layout still forces the full run, with or without this change.
Its pin and project files become suite inputs, but other entries still force
full:

- `go:included-directory-walk-bounded` is outside the AFP-V0-028 allowlist;
- `project.yml`, documentation, openspec, SBOM and PNG paths stay unowned.

These are separate causes and are tracked separately.

`swift/suite_input_test.go` is the SwiftPM + Xcode regression fixture. With
the rule disabled, its attribution test fails.

## Review round 1

Greptile (4/5) found that a repository with Swift and another non-Go tested language would skip
that language's tests: the pin file left UNOWNED_DIRTY_PATH (full) and became Swift-only. The
rule now adds `<language>:suite-input:<path>` for every other tested language, so each of their
declared suites runs. The cold reviewer's P2s are fixed too: a path the repository declares as
documentation, runtime-reader input or non-source keeps that class; the tested-language scan runs
once per unowned path only when a plugin declares suite inputs; tests cover the other-suite,
declaration, untested and effect-layer cases, and both new guards fail when removed.

## Review round 2

Greptile scored the head 5/5 and the cold reviewer found no P0 or P1. Two P2 notes are stated in
SATS-V0-013: a language declared in `test-commands.json` with no observed tested unit is not run
(the confined-reader precedent), and the ownership audit no longer lists a converted path. The
remaining P2s are left as they are: a declared-selection owner of a pin file is widened, not
narrowed, and the tested-language scan costs O(paths × units) within MaxUnits.

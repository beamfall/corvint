# Swift target-level selection (V1-5790)

V1-5790 asks a one-file Swift change to run only the test targets it can
affect. Three changes deliver that. SATS-V0-762 retires the permanent
`swift:exclusion-evidence-unrepresentable` frontier, because an unselected
target is a module-level exclusion of the parsed graph. SATS-V0-763 and
STR-V0-8708 run selected `swift:spm:` units through the declared
`swiftTargets` argv, as `--package-path <dir> --filter ^(T1|T2)\.`.
SATS-V0-764 moves per-target frontier facts onto their unit and stops raising
facts the graph already closes.

## Decisions

- A source `#if`, a `.when` condition inside one target and an ambiguous import
  raise nothing. SATS-V0-008 already keeps every edge they could add, so the
  frontier hid no reader.
- A remote revision pin raises nothing. It is fixed content, like the version
  requirement V1-2055 already accepted. Changing the pin changes
  `Package.swift`, which runs FULL. A remote package that depends back on this
  repository stays a known unknown, whether it is pinned or version-required.
- Overlapping membership and dynamic discovery stay as unit entries. They bear
  only when the plan reaches the unit, when a manifest is dirty, or under the
  unowned-path rule of AFP-V0-511.
- Unmapped `.swift` source stays plugin-wide. On beamfall-apple,
  `Preview/UnifiedMac/native-build.py` copies module sources into a staged
  package and compiles the preview files beside them. Fifteen of the 25 preview
  files read those modules without importing them, so scoping by imports would
  miss readers. The preview also carries its own check programs, such as
  `tests/ImportChecks.swift`. Only a project-owned declaration can narrow this.
  That is a follow-up.

## beamfall-apple measurement

The probe ran in a scratch clone at CORE-4886 head bafd407d. The change was a
one-line edit to `Sources/BeamfallListenerCore/HUDStateMachine.swift`, on macOS
arm64 with a warm build.

| Run | Wall clock | Tests |
| --- | ---: | ---: |
| Before: `make test` (whole suite) | 215.4 s | 3,800 XCTest |
| After: `swift test --filter '^(BeamfallListenerCoreTests)\.'` | 15.2 s | 28 XCTest + 7 Swift Testing |

`corvint affected` now selects one Swift unit,
`swift:spm:./BeamfallListenerCoreTests`, and no Swift frontier other than
`swift:unmapped-source`. Before this change the plan ran FULL. Because
unmapped source still bears, `corvint test` on beamfall-apple keeps the
declared whole Swift suite. The filtered run is what the plan selects once the
repository declares its preview sources. V1-5790 acceptance 3 is therefore
PARTIAL: the 15.2 s command was run by hand, and `corvint test` will produce it
on beamfall-apple only after V1-5804 lands. The single full-run failure,
`ManagerCapabilityParityTests`, needs `BEAMFALL_SERVER_REPO` set and is
environmental.

Note of 2026-12-22: V1-5804 alone does not produce that command. Application
targets with run-script phases keep `swift:dynamic-test-discovery` plugin-wide
on beamfall-apple, so `corvint test` keeps the whole Swift suite until V1-5841
is settled too.

## Review round 2

A cold review found two ways a target filter could drop tests that a change
reaches, and both are fixed under SATS-V0-764:

- A non-test target that declares tests (an `XCTestCase` subclass or a Swift
  Testing suite in shared support code) carries the site entry
  `swift:tests-in-non-test-target`. Those tests run under the test target's
  module, which no filter names, so a change that reaches the target keeps the
  whole Swift suite.
- A change to an executable target ran no Swift test, because the tests that
  launch the built tool do not import it. A target whose code starts a process
  now gets an edge to each SwiftPM executable target that its code or string
  literals name. A blanket edge to every executable would have pulled
  `BeamfallKitTests` into every beamfall-apple change, because that target
  launches `git`, `sh` and `python3`. With the name-based edges, the probe
  above still selects only `BeamfallListenerCoreTests`. A change to
  `Sources/BeamfallManager/EmbeddedServerShell.swift` selects
  `BeamfallKitTests`, `BeamfallManagerIntegration` and the two Xcode suites
  that launch the manager. A tool name computed at run time is a known
  unknown.

Target names that start with a digit now fall back to the full command,
because SwiftPM renames the module (`1Tests` becomes `_1Tests`).

## Review round 3

Greptile scored the head 2/5 with three findings, all fixed:

- A test launches a tool by its executable product name, which may differ
  from the target name. `.executable(name:targets:)` product names are now
  aliases of their targets for the launch edges. A product clause that is not
  literal makes the manifest unresolved.
- A target whose every file an earlier target claimed was dropped with its
  dependency edges, so a change to its dependency could not reach its tests.
  It now stays as a unit with no paths.
- `discover` probed `env --version`, which BSD `env` rejects, so an
  env-prefixed `swiftTargets` argv failed on macOS. Discovery and launch now
  run the command after the `NAME=value` assignments, with those assignments
  in its environment.

The beamfall-apple probes select the same units as in round 2.

## Review round 4

Greptile scored the round-3 head 2/5. Its overlap finding repeated round 3
against code that already keeps every target. The other three came from the
round-3 env fix, which ran the command behind `env` directly: discovery was
keyed by `env` alone, the command was looked up on the caller's `PATH` rather
than the declared one, and the receipt's environment digest left out the
assignments. Discovery now runs `env <assignments> <command> --version`, and
the run is the declared argv unchanged, so env resolves the command and the
receipt records what ran. The discovery key holds the prefix through the
command. The env-prefix test passes against GNU env on WSL and against BSD
env on macOS.

## Review round 5

Greptile scored 3/5 with two parser gaps, both of which could skip tests. A
spaced `.executable (name:…)` product was neither read nor counted as
unreadable, and `swift:tests-in-non-test-target` needed the exact text
`import XCTest` or `import Testing`, so `import class XCTest.XCTestCase`
hid a support target's tests. Products now accept whitespace before `(`, and
the test-declaration check uses the parsed import names. The beamfall-apple
probes are unchanged.

## Review round 6

Greptile scored 4/5 with one finding. A target that lost a shared test file
to another target bore no overlap entry, so a change that reached only that
target could filter the run and skip its tests. Both targets now bear
`swift:overlapping-target-membership`. The beamfall-apple probes are
unchanged.

## Review round 7

Greptile scored 4/5 with one finding. A test that names a tool and calls an
imported helper target that starts the process got no edge to the tool: the
test's text holds no process call and the helper's text holds no tool name.
A target that imports, directly or transitively, a target that starts a
process now counts as a launcher, so its own text is matched against the
executable names. The beamfall-apple probes are unchanged.

## Review round 8

Greptile scored 4/5 with one finding. A regular `.target` with a
`main.swift`, the older SwiftPM executable form, was not treated as an
executable, so tests that launch it got no edge. Such a target now counts as
an executable named after itself.

## Review round 9

Greptile scored 3/5 with two findings, both fixed by failing closed. A
non-test target that declares `@Test` or an `XCTestCase` subclass through a
re-exported framework now bears `swift:tests-in-non-test-target` without a
direct import; the looser `func test` form still needs a direct XCTest
import, since library code uses it too. A manifest that assigns to or
appends to a member of a declared value, such as
`extra.dependencies = ["Core"]`, is now unresolved. The beamfall-apple
probes are unchanged.

## Rollout

A `corvint` binary older than STR-V0-8708 refuses the `swiftTargets` member,
so `corvint test` fails closed. Upgrade before adding the member to
`.corvint/test-commands.json`.

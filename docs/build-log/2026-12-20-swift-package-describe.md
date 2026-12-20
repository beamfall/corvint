# Swift package-wide fail-closed and SwiftPM describe (V1-5809)

V1-5809 follows V1-5790's target-level Swift selection. It closes two gaps. A
heuristic entry on a target the change did not reach could still sit beside a
`--filter` run in the same package. And the scanner's reading of `Package.swift`
gave up on any manifest it could not read literally.

## Decisions

- Package-wide fail-closed (STR-V0-8709, SATS-V0-765). `corvint test` runs a
  package's whole swift command, with no `--filter`, when any of its targets
  carries one of these entries:
  - an overlap between two SwiftPM targets of the package
    (`swift:package-overlapping-membership`);
  - an unresolved process launch: a launcher that uses `productsDirectory` but
    names no executable (`swift:unresolved-process-launch`);
  - tests in a non-test target, the way a re-exported test framework declares
    them;
  - dynamic test registration.

  An unresolved manifest is plugin-wide, so the declared swift command already
  runs (AFP-V0-2750). The generic SwiftPM-against-Xcode overlap stays a site
  entry: its other claimant is an Xcode target that a `--filter` cannot reach
  in either case.
- SwiftPM describe (SATS-V0-766). When `swift` is on `PATH`, test planning
  takes targets, kinds, sources, dependencies and executable products from
  `swift package --scratch-path <temp> --manifest-cache none describe --type
  json`. It runs on a temporary copy that holds the manifests and empty
  placeholders for every other `.swift` file, so the repository, its `.build`
  and the user cache stay unmodified. Describe resolves no dependency. It also
  runs with no network: the real-toolchain test runs it under a
  network-denying sandbox, with SwiftPM's own sandbox turned off, because the
  two cannot nest. A failure falls back to the scanner.
- Only planning describes. `swift.Described()` serves `affected` and `test`.
  Path impact, indexing, link proposals and tools keep the scanner-only
  `swift.New()`. The first build described every read, and that pushed a
  fixture's impact call past the 1 s snapshot-miss notice
  (`TestNativeCLISwiftReverseImpact`).
- A described manifest that reads `ProcessInfo` or `getenv` still counts as
  unresolved, because describe saw one environment. A package plugin, a
  manifest `#if` and a local package outside the root keep their entries.

## beamfall-apple re-probe

Setup: a scratch clone of the read-only `.batch/b1/beamfall-apple` at
`bdc159bd`, a probe-only `.corvint/test-commands.json` naming
`./script/swift_test.sh` as `swiftTargets`, and one-line changes committed on
top. The command was `corvint affected --base HEAD~1 --no-cache`, the measure
V1-5790 used.

| Change | #285 binary | V1-5809 binary |
|---|---|---|
| `HUDStateMachine.swift` | `BeamfallListenerCoreTests` only, 4.4 s | `BeamfallListenerCoreTests` only, 5.9 s warm (9.0 s first run) |
| `EmbeddedServerShell.swift` | `BeamfallKitTests`, `BeamfallManagerIntegration`, `BeamfallManagerE2ETests`, `BeamfallManagerUIJourneysTests`; 4.2 to 5.5 s | the same four; 9.8 s (14.5 s first run, under load) |

The two warm HUD runs put describe's cost at about 1.5 s, for the two SwiftPM
manifests read in turn. The cached plan does not pay it again.

`corvint test --dry-run` still runs `./script/swift_test.sh` whole for both
changes. That is because the plugin-wide `swift:unmapped-source` and
`swift:dynamic-test-discovery` entries bear (V1-5804), not because of
V1-5809. With the #285 binary the result is the same.

## Rollback

- Leave `Input.SwiftWholePackages` empty to drop the package-wide rule.
- Build the planning plugin with `swift.New()` instead of `swift.Described()`
  to drop describe.

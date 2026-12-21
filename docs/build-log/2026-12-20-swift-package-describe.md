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
  placeholders for every other `.swift` file. Describe resolves no dependency.
  A failure falls back to the scanner.
- Describe writes only inside its temporary directory. A probe found that a
  plain describe still writes outside it: SwiftPM recreates the
  `~/.swiftpm/{security,cache,configuration}` links from the account's home
  directory (from `getpwuid`, not `HOME`), and the `/usr/bin/swift` shim writes
  `xcrun_db` and developer-tool caches under the per-user Darwin directories.
  So every SwiftPM path flag (`--scratch-path`, `--cache-path`,
  `--config-path`, `--security-path`) and `HOME`, `XDG_CACHE_HOME`,
  `CLANG_MODULE_CACHE_PATH` and `TMPDIR` point into the temporary directory.
  On macOS describe also runs under `sandbox-exec` with a profile that denies
  the network and every write outside that directory. SwiftPM's own manifest
  sandbox is turned off, because the two cannot nest. With both in place the
  probe saw no write outside the directory, and describe took about 1 s.
  Without `sandbox-exec` describe does not run.
- Describe executes the repository's manifest code. Greptile's review of the
  first head found that off macOS it ran that code unconfined, with the
  planner's whole environment. Now describe runs only under the macOS
  sandbox; on every other host the scanner and the package-wide rule apply.
  It inherits only `PATH`, `DEVELOPER_DIR`, `SDKROOT`, `TOOLCHAINS`, `LANG`
  and `LC_ALL`. A Linux confinement (bubblewrap or a user namespace) is a
  follow-up.
- Greptile's third round found that the sandbox still let a manifest read
  private files, whose contents could come back as target names in the plan.
  A first fix denied reads under `/Users`, the home directory and the system
  temporary directory; the fourth round showed that a denylist still leaves
  files elsewhere (`/Volumes`, `/opt`, `/etc`) in reach. The profile is now an
  allowlist: describe reads only its own directory, the toolchain, the
  developer directory and the system. Without xcrun's lookup cache
  (`$DARWIN_USER_TEMP_DIR/xcrun_db`) every xcrun call rescanned the developer
  directory and describe took about 27 s instead of 2 s, so that one file is
  allowed. A test reads secrets from two temporary directories in a manifest
  and sees both denied; with the rule relaxed it sees them. Where describe
  cannot run, no temporary copy of the manifests is made.
- On the hosted macOS 15 runner, describe then failed in about a second: xcrun
  selects Xcode through `/var/select/developer_dir`, which points to an
  `/Applications/Xcode_*.app` the profile did not allow, so `libxcrun` could not
  load. Locally the toolchain sat under `/private/var/db/xcode_select_link`,
  which the system list covers. The developer directory now comes from
  `DEVELOPER_DIR`, else `xcode-select -p`, else either link. Stubbing it out
  locally with `DEVELOPER_DIR` set to Xcode.app reproduces the CI frontier, and
  the tests that use a real toolchain now print describe's standard error.
- Greptile's sixth round found three gaps, each now closed with a test that
  fails without its fix. The profile allowed a manifest to signal other
  processes of the same user, so signals now reach only describe's own
  sandbox. The read check masked strings, so it missed a read inside an
  interpolation; it now keeps string text and errs toward the whole package.
  The toolchain identity keyed only the older xcode-select link, so it now
  keys `/var/select/developer_dir` too.
- Greptile's seventh round found that a manifest child outlived a successful
  describe, since the process group was killed only on cancellation. It is
  now killed on every exit. That alone does not reach the manifest's
  children: SwiftPM starts the manifest in a process group of its own, and a
  child can call `setsid`. SBPL ignores every filter on `process-fork`
  (tried `process-path`, `signing-identifier`, `literal` and `regex`), so
  the sandbox cannot refuse a fork to the manifest and still let swift run
  its compiler. Every process under describe therefore inherits
  `ulimit -t` equal to the timeout, so none computes past it. A sleeping
  survivor keeps the sandbox's limits. `swift build` and `swift test` later
  run the same manifest with SwiftPM's own sandbox, which lets children
  escape too.
- Residual (orchestrator decision, 2026-12-21): a manifest child that
  leaves describe's process group is not killed when describe ends.
  It stays in the sandbox and stops at the CPU limit. A reaper inside the sandbox was not built:
  a full pid sweep costs about 2.4 s per describe, a windowed sweep loses to pid wrap, and a
  hostile manifest can kill the reaper. V1-5818 tracks full containment, with the four limits
  and that design.
- When `swift` is the `/usr/bin/swift` shim, the toolchain identity also names the `swift` and
  `swift-frontend` that `xcrun --no-cache --find swift` returns, by path, size and modification
  time. An in-place Xcode or Command Line Tools update changes neither the shim nor the
  `xcode-select` choice, and used to reuse stale graphs.
- The package overlap entry now needs both targets in one package. An outer package that points
  a target at a nested package's sources is an ordinary layout across packages, so it keeps only
  the generic overlap entry, and an unrelated change no longer runs both packages unfiltered.
  The scan compares a new claim with every target that compiles the path, not only the first,
  so two targets of a nested package still meet when an outer target claimed their path first.
- Describe starts in a new session, not just a new process group, and its sandbox no longer allows
  writes to `/dev/tty`. Without that, a hostile manifest could write prompts or control sequences
  to the terminal of a user running `corvint affected`. The process group kill still works, because
  a session leader's group id is its pid.
- Describe stops with the plan: its timeout derives from the source's
  context, so a cancelled plan kills the process group at once.
- Describe runs in its own process group with a `WaitDelay`, so a timeout
  kills a toolchain child too.
- The graph cache keys on the toolchain identity, so a graph that one
  toolchain described, which may have chosen another `Package@swift-*`
  variant, is not served under another toolchain.
- Only planning describes. `swift.Described()` serves `affected` and `test`.
  Path impact, indexing, link proposals and tools keep the scanner-only
  `swift.New()`. The review-guidance affected section and the ownership
  audit share `affectedLanguages()` and so describe too. The first build described every read, and that pushed a
  fixture's impact call past the 1 s snapshot-miss notice
  (`TestNativeCLISwiftReverseImpact`).
- A described package still counts as unresolved when any of its manifest
  variants reads the environment, SwiftPM's `Context` or the file system
  (`ProcessInfo`, `getenv`, `Context.`, `FileManager`, `contentsOf…`,
  `#filePath` and similar). Describe saw one environment and a copy with no
  `.git` and empty sources. A package plugin, a
  manifest `#if` and a local package outside the root keep their entries.
- A graph unit that cannot be read leaves its package unfiltered.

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

A re-run with the final, sandboxed describe gave the same selections: 13.7 s
for HUD and 15.8 s for EmbeddedServerShell, at a host load average near 50.
The clone's `git status --ignored` and `~/.swiftpm` were unchanged.
A re-run with the allowlist profile gave the same selections again
(`affected --no-cache`: 10.6 s for HUD, 9.5 s for EmbeddedServerShell, load near 35).

The two warm HUD runs put describe's cost at about 1.5 s, for the two SwiftPM
manifests read in turn. The cached plan does not pay it again.

`corvint test --dry-run` still runs `./script/swift_test.sh` whole for both
changes. That is because the plugin-wide `swift:unmapped-source` and
`swift:dynamic-test-discovery` entries bear (V1-5804), not because of
V1-5809. With the #285 binary the result is the same.

## Follow-up

- Describe recreates every placeholder file and compiles the manifest once
  per package on each uncached plan. That cost is V1-5810.

## Rollback

- Leave `Input.SwiftWholePackages` empty to drop the package-wide rule.
- Build the planning plugin with `swift.New()` instead of `swift.Described()`
  to drop describe.

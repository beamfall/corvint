# Swift affected-test understanding V0

Owner: Russell Lewis
Date: 2026-08-29
Intent status: proposed
Delivery status: experimental
Health: KEEP
Authoritative inputs: operator request dated 2026-08-29,
[`live-proof-carrying-verification-v0.md`](live-proof-carrying-verification-v0.md),
[`../SPEC-DRIVEN-DEVELOPMENT.md`](../SPEC-DRIVEN-DEVELOPMENT.md)

## Agent digest
- Claim: Static SwiftPM and Xcode analysis conservatively maps Swift changes to test targets while preserving scheme and runtime unknowns.
- Status: proposed/experimental
- Exists: `internal/liveverify/affected/swift` static SwiftPM/Xcode planning adapter and focused tests.
- Blocked on: runtime-provider qualification, scheme/runtime unknowns, and cross-language ownership.
- Read next: Verified current state; Cross-language ownership decision required; Traceability.

## User and measurable job

Given repository-relative Swift changes, Corvint should identify the statically reachable Swift test
targets without building or running SwiftPM or Xcode; test selection alone may ask SwiftPM to
describe a manifest (`SATS-V0-766`). It must recognize XCTest, Swift Testing, and XCUITest;
preserve mixed-framework targets; and expose uncertainty whenever source text cannot establish the
target, dependency, discovery, scheme, or cross-language E2E boundary. This adapter is planning
evidence only. It does not qualify a runtime provider or authorize narrow test omission.

## Verified current state

`internal/liveverify/affected.Language` provides a namespace, source-path ownership predicate, and a
static unit graph. A unit contains paths and imports but no runner command, scheme, test plan,
destination, toolchain, or environment. `Graph` rejects a path assigned to two units. `Select`
already provides deterministic dependency witnesses and graph-bound exclusions, and any language
frontier makes scope `UNKNOWN`.

Before this slice, only the Go and Python adapters implemented the seam. Swift source, executable
`Package.swift` manifests, Xcode projects, shared schemes, XCTest/Swift Testing discovery, and
XCUITest app-host edges were absent.

## Unit and invocation contract

The unit is one SwiftPM target or Xcode native target. Target granularity is the smallest common
runner-addressable unit that does not assign one `.swift` file to several class/function units.
Test-declaring files are `Tests`; helper files compiled into a test target are `Sources`. Source
targets remain traversal-only units.

Stable identities are:

- `swift:spm:<package-directory>/<target>`;
- `swift:xcode:<project>.xcodeproj/<shared-scheme>/<target>` when a shared scheme is known;
- `swift:xcode:<project>.xcodeproj/<target>` with an explicit frontier when it is not.

The exact SwiftPM target invocation represented by the first identity is:

```console
swift test --package-path <package-directory> --enable-xctest --enable-swift-testing --filter '^<regex-escaped-target>\.'
```

The current Swift 6.3.3 runner was observed listing XCTest as
`Target.Case/testMethod` and Swift Testing as `Target.Suite/testFunction()`. The anchored target
filter executed both frameworks in one target.

The Xcode and XCUITest target invocation is:

```console
xcodebuild test -project <project>.xcodeproj -scheme <shared-scheme> -destination <qualified-destination> -only-testing:<target>
```

Repository-required `-testPlan` and environment belong in the runtime-provider plan. Because the
current `Unit` cannot carry them, the static adapter does not claim that an Xcode identity alone is
a complete executable plan. An absent shared scheme or XCUITest app-host edge is a frontier.

## Requirements

- `SATS-V0-001`: `Owns` MUST claim `.swift` and MUST NOT claim `.yaml`, `.yml`, `.feature`, or a
  non-Swift Appium test body.
- `SATS-V0-002`: A SwiftPM target declaration with literal name, path, sources, excludes, and local
  dependencies MUST produce one deterministic target unit. Executable/computed or plugin-generated
  target structure that static reading cannot close MUST add a frontier.
- `SATS-V0-003`: An Xcode `PBXNativeTarget` MUST derive membership through its `PBXGroup` and
  `sourceTree` hierarchy from its sources build phase, local dependencies from target dependencies,
  and test kind from product type. It MUST NOT guess ownership from a unique basename. Unresolved,
  synchronized, generated, or ambiguous project structure MUST add a frontier.
- `SATS-V0-004`: XCTest detection MUST recognize XCTest target membership, `XCTestCase` test
  declarations, performance methods, and runtime-discovery hooks. Performance tests remain in their
  ordinary unit-test target.
- `SATS-V0-005`: Swift Testing detection MUST recognize `import Testing` plus `@Test`, including
  top-level, implicit-suite, explicit `@Suite`, and parameterized declarations. `#expect` alone is
  not test-discovery evidence.
- `SATS-V0-006`: XCTest and Swift Testing files in one target MUST remain one mixed-framework target
  unit and MUST be runnable by the same target filter.
- `SATS-V0-007`: XCUITest MUST be identified by the UI-testing bundle product type and MUST remain a
  target distinct from unit-test bundles. A dependency suppresses the app-host frontier only when
  it resolves to an application product target, and that host MUST become an edge;
  `XCUIApplication` is supporting syntax, not target authority.
- `SATS-V0-008`: Literal target dependencies and static Swift imports, including attributed and
  `@testable` imports, MUST resolve to observed local target identities. Conditional compilation is
  retained conservatively: every import in every `#if` branch and every `.when` target dependency is
  an unconditional edge. Ambiguous module resolution adds all candidate edges. Neither raises a
  frontier any more (`SATS-V0-764`); a manifest-level condition still does.
- `SATS-V0-009`: (amended 2026-12-23 by the owner (V1-5845)) Unreadable source, nonliteral manifest
  fields, unparsed manifest/project structure, an owned source outside a target, overlapping target
  membership that is not proven, unresolved shared/enabled scheme or app host, a test-target shell build phase, and reflection-driven or generated discovery MUST be
  explicit frontiers. They MUST NOT become silent exclusions.
- `SATS-V0-010`: Maestro and non-Swift Appium presence MAY be observed without owning their body
  paths. Their bodies remain outside the Swift graph and MUST add a cross-language frontier.
- `SATS-V0-011`: Unit, path, import, framework, and frontier ordering MUST be deterministic for fixed
  source text, preserving `LPCV-V0-013` witnesses and `LPCV-V0-019` canonical plans.
- `SATS-V0-012`: The adapter MUST remain a static reader. It MUST NOT invoke SwiftPM, Xcode, package
  resolution, a simulator, Appium, or Maestro, except the one read-only
  `swift package describe` call of `SATS-V0-766`.
- `SATS-V0-013`: (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5788)
  The adapter MUST declare, as Swift suite inputs, exactly a `Package.resolved` beside the manifest
  of an observed SwiftPM package, and an observed Xcode bundle's `project.pbxproj` or its embedded
  `project.xcworkspace/xcshareddata/swiftpm/Package.resolved`. A dirty suite input that an observed
  Swift unit declares and that no plugin owns MUST be the frontier
  `swift:suite-input:<path>`, which runs the declared Swift suite, instead of
  `UNOWNED_DIRTY_PATH`, only when some Swift unit has tests, no Go unit has tests and the
  repository does not declare the path as documentation, a runtime-reader input or non-source
  (project authority outranks the plugin); otherwise it stays `UNOWNED_DIRTY_PATH` for those rules.
  Beside it the plan MUST carry `<language>:suite-input:<path>` for every other language with a
  tested unit, so a test of any language that reads the path by a computed name still runs; Go is
  never narrowed away because the rule stands aside for it. A language that the repository
  declares a command for but whose observed units carry no test is not run, as for the
  confined-reader rule; the ownership audit no longer lists a converted path as unowned. The path stays unowned for every other plugin's path-open frontier,
  and `Package.resolved` is a Swift resolution input so Swift frontiers bear on it. A pin file of an
  unobserved package, a standalone workspace, an XcodeGen spec and every other unowned path stay
  `UNOWNED_DIRTY_PATH`.
- `SATS-V0-761`: (experimental under the owner's standing lane auto-accept (2026-10-11); V1-2055)
  A `Package.swift` dependency on another repository whose changes this graph cannot see MUST be
  the named cross-repository frontier `swift:cross-repository-package:<dependency>`: a literal
  `.package(path:)` resolving outside the repository root, named by the path as written. A local
  package inside the root, and a revision, version, range or branch requirement on a remote
  package, raise nothing (a revision pin was a frontier until `SATS-V0-764`). The sibling's
  units and edges stay absent, so the frontier widens the plan to `UNKNOWN` and names the
  dependency for the cross-repository route; `corvint breakage` (BKM-V0) covers Go relations only,
  so no route resolves it yet. Non-goals: no fetch or checkout of the dependency, no resolution
  of `Package.resolved`. Rollback: remove `crossRepositoryPackages` and the frontier.
- `SATS-V0-762`: (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5790)
  A Swift result with test units MUST NOT raise the former permanent frontier
  `swift:exclusion-evidence-unrepresentable`. An unselected Swift test target is a module-level
  exclusion of the parsed target graph: its witness is the absence of a literal dependency or
  static import path from any changed unit, which `Select` already records. Literal
  `LPCV-V0-014` stays unclosed, as for Kotlin (`KAT-V0-008`): the `Exclusion` seam still carries
  no provider or evidence-identity field. Every other Swift frontier (`SATS-V0-009`,
  `SATS-V0-761`, and the site entries of `SATS-V0-764` once they bear) still makes the plan `UNKNOWN` and runs the whole declared Swift suite. A changed
  `Package.swift` or `.xcodeproj` is claimed by no unit, so it stays an unindexed source path and
  runs FULL; a `Package.swift` hosted below Go `testdata` therefore runs FULL too (`AFP-V0-9310`).
  Known unknowns: runtime-only test registration inside a selected target is below target
  granularity and runs with it; one not visible to the static reader raises
  `swift:dynamic-test-discovery`. Non-goals: per-case or per-file Swift selection, Xcode target
  execution. Rollback: restore the loop that raised `FrontierExclusionContract` in `Units`.
- `SATS-V0-763`: (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5790)
  A bounded plan's selected `swift:spm:<package-directory>/<target>` units MUST be runnable as
  their own targets through the `swiftTargets` declaration of `STR-V0-8708`, one invocation per
  package directory with the anchored filter `^(<target>|…)\.` of the invocation contract above.
  A selected `swift:xcode:` unit, or any whole-suite cause, keeps the declared full Swift command.
  Rollback: remove the `swiftTargets` member; the full command runs again.
- `SATS-V0-764`: (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5790;
  amended 2026-12-23 by the owner (V1-5841, V1-5845))
  A Swift frontier whose site is one target MUST be that unit's `Frontier` entry, and the plugin
  opts into site-scoped bearing (`SiteScopedFrontiers`): the entry bears on a plan only when the
  plan reaches the unit, when a resolution input (a manifest or project file) is dirty, or when a
  dirty path no plugin owns keeps it under the `AFP-V0-511` reach rule. Site entries are
  overlapping target membership that is not proven (on each target that compiles the path,
  `SATS-V0-793`; a target that loses every
  path to an earlier target stays a unit with no paths, so its dependency edges still carry a
  change to the tests that import it), a test target's
  dynamic-registration pattern, an Xcode test target with no shared scheme (its selection
  already runs the full Swift command), and a non-test target whose files declare XCTest or Swift Testing tests
  (`swift:tests-in-non-test-target`; a `@Test` attribute or an `XCTestCase` subclass counts without a
  direct framework import, which another module may re-export: they run in every dependent bundle under that target's module
  name, which a target filter does not match). A target whose code starts a process (`Process`,
  `NSTask`, `executableURL`, `launchPath`, `posix_spawn`, `productsDirectory`), or that imports,
  directly or transitively, a target whose code does (a helper that takes the tool name), gets an edge to
  each SwiftPM executable target (an `executableTarget`, or a regular `.target` with a
  `main.swift`, which SwiftPM builds as an executable) whose name, or the name of an `.executable(name:targets:)`
  product that runs it, its code or string literals mention as a whole identifier, so a change
  that reaches a tool selects the tests that could run it. An executable product clause that is
  not a literal name and a literal target list makes the manifest unresolved. Known unknowns:
  a tool name computed at run time, and a process started through a shell script or another
  repository. A run-script build phase on a test target or its host is a
  build step with unmodelled inputs, not registration inside the target, so it stays plugin-wide
  (`SATS-V0-774`) unless its reads are proven or declared (`SATS-V0-775`, `SATS-V0-776`).
  Edge-closed facts raise nothing: a source `#if`, a condition inside one target declaration and
  an ambiguous import, since `SATS-V0-008` already keeps every edge they could add, and a remote
  package revision pin, which is fixed content like a version requirement; changing the pin
  changes `Package.swift`, which runs FULL. These stay plugin-wide and make every Swift plan
  `UNKNOWN`: a manifest `#if` or a condition outside every target declaration, a package plugin,
  an incompletely scanned or post-declaration-mutated manifest (`package.targets…`,
  `.dependencies.append`, or any member assignment such as `extra.dependencies = [...]`), a local package outside the root (`SATS-V0-761`), unreadable
  source, a UI-test app host, Appium/Maestro presence, and a `.swift` file outside every target
  (`swift:unmapped-source`). Unmapped source stays plugin-wide because such files can be compiled
  together with copied target sources and so read them without any import; only a
  project-owned declaration can narrow it (`SATS-V0-772`, `SATS-V0-773`). Known unknowns: a remote
  package that depends back on this repository is invisible whether pinned or version-required.
  Non-goals: per-file Swift selection, import-scoped unmapped source. Rollback: drop
  `SiteScopedFrontiers` from the Swift plugin, which makes unit entries bear only when reached as
  before, and restore the removed conditional, ambiguous and revision-pin entries in `swift.go`.
- `SATS-V0-765`: (accepted 2026-12-23 by the owner; V1-5809, V1-5845; delivery experimental) Every site entry of a
  `swift:spm:` unit is heuristic-dependent evidence about its whole package, and `STR-V0-8709`
  runs that package unfiltered for it. Two entries join the `SATS-V0-764` site entries for it:
  `swift:package-overlapping-membership`, on both SwiftPM targets of one package that compile one
  path (SwiftPM itself rejects that within one package, so it means the manifest was misread),
  beside the existing `swift:overlapping-target-membership`, which alone also marks a SwiftPM
  target sharing files with an Xcode target or with a target of another package (an outer package
  pointing a target at a nested package's sources) and is the one site entry `STR-V0-8709` does
  not count, bare or naming its file (it is raised only for a membership that is not proven,
  `SATS-V0-793`, which every overlap within one package is); and
  `swift:unresolved-process-launch`, on a SwiftPM target that is a launcher under `SATS-V0-764`,
  whose code uses XCTest's `productsDirectory` to locate a built product, and whose text names no
  executable target or executable product the graph links. A launcher whose text names an
  external tool (`git`, a binary in another repository) or a bundle resource raises nothing.
  Failure modes: a misread manifest or an unnamed product location runs the package whole, never
  a filter. Known unknowns: a tool name computed at run time without `productsDirectory`.
  Non-goals: package-wide handling for Xcode projects, which never run filtered. Rollback: drop
  the two entries from `materialize` and `linkExecutables`; `STR-V0-8709` then counts only the
  `SATS-V0-764` entries.
- `SATS-V0-766`: (proposed 2026-12-20; V1-5809; delivery experimental) When a `swift` executable is
  on `PATH`, the plugin built for `affected` and `test` planning (`Described`) SHALL take each package's targets, their kinds (an executable inferred
  from `main.swift` included), sources, target and product dependencies, and executable products
  from `swift package --scratch-path <temp> --manifest-cache none describe --type json`, run on a
  copy of the package made in a new temporary directory outside the repository: its manifests
  (`Package.swift`, `Package@swift-*.swift`) with their content and each other `.swift` file below
  it as an empty file. Every path SwiftPM and the toolchain write SHALL lie in that directory:
  `--scratch-path`, `--cache-path`, `--config-path` and `--security-path`, and `HOME`,
  `XDG_CACHE_HOME`, `CLANG_MODULE_CACHE_PATH` and `TMPDIR`. On macOS, where SwiftPM recreates its
  `~/.swiftpm` links from the account's home directory whatever `HOME` says and the `xcrun` shim
  writes its own caches, describe SHALL run under `/usr/bin/sandbox-exec` with a profile that denies
  the network, signals to any process outside its own sandbox and every file write outside that directory, with SwiftPM's own manifest sandbox
  turned off (`--disable-sandbox`) because the two cannot nest. The same profile SHALL deny
  reading file contents anywhere but that directory, the toolchain, the developer directory xcrun
  uses (`DEVELOPER_DIR`, else `xcode-select -p`, widened to its `.app` bundle) and the system (`/System`, `/usr`, `/bin`, `/sbin`, `/dev`, `/Library/Developer`,
  `/Library/Preferences`, `/private/var/db`,
  `/Library/Apple/System/Library/PrivateFrameworks/MobileDevice.framework` and
  `/Library/Apple/System/Library/PrivateFrameworks/Mercury.framework`, which `xcodebuild` loads
  (these two additions accepted by the owner 2026-12-23; nothing else below `/Library/Apple`, and no
  write), and xcrun's lookup cache, which is the file `xcrun_db` in
  any per-user directory `/private/var/folders/<x>/<y>/T`: only file permissions limit that read to
  the user's own, and describe never writes it), because a manifest's reads
  can return in target names and so in the plan; without `sandbox-exec` it does not run
  and no temporary copy is made. Describe runs the repository's manifest code, so off macOS, where no such confinement is
  available, it does not run and the scanner with `SATS-V0-765` applies. Describe inherits only
  `PATH`, `DEVELOPER_DIR`, `SDKROOT`, `TOOLCHAINS`, `LANG` and `LC_ALL` from the planner, so no
  credential in its environment reaches manifest code. Describe runs in a session of its own, with
  no controlling terminal and no write to `/dev/tty`, so manifest code cannot print to the caller's
  terminal outside the captured output; its process group is
  killed whole when describe exits, succeeds, times out or is cancelled. SwiftPM runs a manifest in a
  process group of its own and a manifest child can start a new session, so on macOS every process
  under describe also inherits a CPU limit equal to the timeout; a survivor stays in the sandbox. Residual (accepted 2026-12-21, V1-5818): a manifest child that leaves describe's process group is not killed when describe ends. It keeps running until it exits or reaches the CPU limit. It stays in the sandbox, which allows it no network, no reads outside the allowed files, no writes outside the temporary directory and no signals out of the sandbox. `sandbox-exec` cannot refuse a fork to the manifest alone, and cannot reach into the sandbox from outside it. `swift build` and `swift test` run the same manifest with weaker containment. The temporary
  directory is removed afterwards; the repository, its `.build`, the user's home and caches stay
  unmodified (invariant 4), and describe resolves no package and makes no network request. A
  described package needs no literal manifest, so the scanner's incomplete, mutated or
  unreadable-product causes of `swift:manifest-unresolved` do not apply to it; a package plugin, a
  manifest `#if` or out-of-target condition, a local package outside the root, and any manifest
  variant of the package whose code reads the environment, SwiftPM's `Context`, or the file system
  (`ProcessInfo`, `getenv`, `Context.`, `FileManager`, `FileHandle`, any `contentsOf…` initializer
  or label, `fileURLWithPath`, `URL(filePath:)`, `InputStream`, `NSData`, `Bundle`, `Process`, the
  C file, directory and process calls such as `fopen`, `open`, `stat`, `opendir`, `popen` and
  `system`, `#file`, `#fileID`, `#filePath`), which the copy does not carry, still raise their
  entries. The graph cache keys on the toolchain identity (the `swift` on `PATH`, its resolved
  file's size and modification time, both `xcode-select` links, `DEVELOPER_DIR` and `TOOLCHAINS`, and when that `swift` is the `/usr/bin/swift` shim, the path, size and modification time of the `swift` and `swift-frontend` that `xcrun` finds, so an in-place Xcode or Command Line Tools update also misses),
  so a graph one toolchain described is not served under another. Failure modes: no `swift` on
  `PATH`, no sandbox (any host but macOS, or macOS without `sandbox-exec`), a non-zero exit, a timeout (60 s), output that is not the expected
  JSON, or a target with no `.swift` source the copy kept all fall back to the static scanner of
  `SATS-V0-002` with `SATS-V0-765`, never fewer units or entries than the scanner. Known
  unknown: that describe succeeds on a hosted macOS runner is unproven (V1-5824). Non-goals:
  resolving dependencies, reading `Package.resolved`, describing Xcode projects. The planning
  plugin serves every caller of `affectedLanguages`: `affected`, the planning step of `test`, the
  review-guidance affected section and the ownership audit. Path impact, indexing and every other
  reader build the scanner-only plugin (`New`), so no read pays a manifest compile. Rollback: build
  the planning plugin with `New` instead of `Described`, which restores the scanner alone.
- `SATS-V0-770`: (accepted 2026-12-23 by the owner; amended 2026-12-23 by the owner; V1-5808; delivery
  experimental) A SwiftPM target that
  compiles no Swift file (a C, C++ or Objective-C `target`, `executableTarget` or `testTarget`, or a
  `systemLibrary`) MUST stay a `swift:spm:` unit. It keeps no path, because the C-family plugin
  owns its files. It MUST keep every declared dependency as an edge, and an edge to every unit that
  owns a file below the target directory, so a change
  to its headers or sources, or to a target it depends on, reaches the Swift targets that depend on
  it and their tests. The whole directory counts, whatever `sources`, `exclude` or
  `publicHeadersPath` say; that only widens. A `.binaryTarget(path:)` is such a unit for its path. A
  target with a C-family main file is an executable, and one whose C-family text starts a process is
  a launcher, for the launch edges of `SATS-V0-764`. A `testTarget` of this kind with a C-family
  source below its directory MUST
  bear the site entry `swift:test-framework-unresolved`, because no Swift unit holds its tests.
  Declared dependencies, for every Swift target, SwiftPM or Xcode: a name MUST give an edge to the
  target of that name and, when it is a product of an observed package, to every target of the
  product, whatever the product is called. A dependency the graph cannot place MUST raise the site
  entry `swift:unresolved-dependency` on the target that declares it. That entry bears only on a
  plan that reaches the target, so the target MUST also get an edge to everything the dependency may
  mean: every target of each local package it may come from, and of every other observed package
  when none is known. For an Xcode package product that is every observed package, and for a target
  of another project every target of every other project. A change there thus selects the tests
  behind the dependency and bears the entry. A package clause that was not read MUST also raise
  `swift:package-manifest-unresolved` for the plugin. A dependency is placed when it
  names a target of its own package that has a unit, or an observed target or product and no local
  package it may come from has a product list the plugin could not read. It is also placed in a
  package outside the root, which `swift:cross-repository-package` reports, unless another local
  package it may come from has such a list. It is placed in a remote package: with `package:`, when
  that names a remote package the manifest declares; as a product without `package:`, when the
  manifest declares any remote package; as a plain name, only when a remote package has that name. A
  binary target behind a URL is placed; a macro target is not. A macro target the scanner sees MUST
  be a unit without paths that keeps its declared dependencies, so a change to one of them reaches
  the targets that use the macro; its own files stay `swift:unmapped-source`, and a macro
  declaration that was not read raises `swift:package-manifest-unresolved`. A manifest may declare
  one name twice, as in two `#if` branches: declarations that hold no Swift file MUST join the unit
  of that name instead of repeating it. An Xcode dependency is placed when its product reference
  names a remote package or when it is observed.
  Xcode targets without a Swift file: a native, aggregate or legacy target that compiles none MUST
  be a `swift:xcode:` unit without paths. It keeps an edge to each target it depends on, to each
  target whose product it links or copies, and to the unit of each C-family source it compiles, so a
  change passes through it to the Swift tests behind it. When it shares its name with another target
  of the project, its id ends in its object id. A unit-test or UI-test bundle of this kind MUST bear
  `swift:test-framework-unresolved` when a change reaches it, because no Swift unit holds its tests.
  Nothing is placed by the name of such a target or of a macro, so a dependency on one still bears
  `swift:unresolved-dependency`. A legacy target that another target depends on raises
  `swift:dynamic-test-discovery`, as a run-script phase does.
  Linked products, for every Xcode target: a linked or copied file reference in
  `BUILT_PRODUCTS_DIR` that is not itself the recorded product of a target MUST give an edge to each
  other target, in any project, whose product has that file name. When there is one, the target MUST
  also get an edge to each other target of its own project that may make the product too: one that
  records no product, whose recorded name holds a build setting, or whose recorded name differs only
  in case or extension. When there is none, it is a dependency the graph cannot place, on a target
  of another project or a package product, and MUST also give an edge to every other target of its
  own project, because a build setting in either name can hide the match. A reference below another
  source tree, such as `SDKROOT`, raises nothing.
  A launcher that bears `swift:unresolved-process-launch` MUST have an edge to every executable
  target, because the entry alone would never be reached from one. A package clause that leads
  outside the root raises `swift:cross-repository-package` even with a comment inside it.
  Target directory: the declared `path`, else SwiftPM's default. For sources that is the first of
  `Sources`, `Source`, `src` and `srcs` that exists, and for tests `Tests` before those four; in it,
  the directory named after the target, or the default directory itself when the package has only
  one target of that kind. A target directory that is missing, holds no file or lies outside the
  repository root MUST raise `swift:package-manifest-unresolved` for the plugin, and a test target
  also bears `swift:test-framework-unresolved`; it is never taken as empty. Failure modes: a
  dependency list the scanner cannot read keeps `swift:package-manifest-unresolved`
  (`SATS-V0-009`). A C-family file that cannot be read raises `swift:unreadable-source`
  for the plugin and on the target, because it may start an executable that nothing then links.
  A deleted header or
  a changed `module.modulemap` belongs to no unit and keeps its own unknown. Before this rule such a
  target and its edges were dropped, so a change to a Swift target behind an Objective-C target
  selected nothing and reported no unknown. Known unknowns: a header search path outside the target
  directory is covered only by the C-family include edges. A framework named only in `OTHER_LDFLAGS`
  is not seen. Whether a remote package really holds a product is not checked. When another target
  records the linked file name, two kinds of target that make the same product are still missed,
  unless `SATS-V0-796` reaches them by one of their names or because their names are open: one
  of the same project whose recorded name differs in more than case or extension and holds no build
  setting, and one of another project that records any other file name or none. A linked product is
  also missed when its reference reaches the products directory another way: through its group,
  through a path that starts with `$(BUILT_PRODUCTS_DIR)`, or through the source tree
  `CONFIGURATION_BUILD_DIR`. Two Swift targets of one name, in one package or in one Xcode project,
  repeat a unit id, and the graph is refused for every language. An object with a 32-digit id in a
  project file whose other ids have 24 digits is not followed, so a product it links is missed.
  Non-goals: a target that mixes Swift and C-family files, Objective-C analysis of any kind (an
  Xcode target without Swift files passes changes on and no more), and
  which tests an Objective-C test target holds. Rollback: skip targets with no Swift file in
  `observePackage` again, drop the `swift:xcode:` units without paths that `observeProject` makes
  for Xcode targets without a Swift file, and drop the calls to `linkProducts` and `linkDeclared`.
- `SATS-V0-771`: (accepted 2026-12-22 by the owner; V1-5826; delivery experimental) The permanent
  `cfamily:link-graph-unmodelled` entry MUST bear on every plan with a changed path no plugin owns,
  as before, and its hint MUST name the files whose code may read that path. Those are all files the
  C-family plugin owns and all files it owns nothing about but a C-family build can compile in:
  names ending in `.S`, `.s`, `.asm`, `.inc`, `.def` or `.tcc`. The hint gives the first three in
  ascending order and counts the rest: `possible readers: a.c, b.h, c.S (and 4 more)`. The graph
  cache MUST carry it. The entry is kept because no simple reading of C-family text proves that it
  does not name or build a path: the functions that open a file have no closed list, and the
  preprocessor and the assembler (`.incbin`) read files too. Selection, scope and
  `UNOWNED_DIRTY_PATH` do not change. Failure mode: the hint lists a file that reads nothing, which
  is noise and not a missed read. Known unknowns: a program the C-family code starts, and a document
  a build step turns into a header. Non-goals: leaving the entry out, and the link graph itself.
  Rollback: drop `FrontierReaders` from the plugin's result, which removes the hint text.
- `SATS-V0-772`: (accepted 2026-12-22 by the owner; V1-5804; delivery experimental) A repository MAY declare in
  `.corvint/swift-unmapped-sources.json` what its `.swift` files outside every target read. The file
  is one object of at most 64 KiB with exactly two members: `profile`, equal to
  `corvint-swift-unmapped-sources/0`, and `directories`, a list of 1 to 256 entries. An entry has
  exactly four members. `directory` is a repository-relative directory with a trailing `/`, never
  the root and never `.corvint/` or below. `reads` is a non-empty, strictly ascending list of module
  names (SwiftPM target or Xcode product module). `command` is the project's own check of the
  directory, and `reason` says why the list is complete; both are printable text of at most 512
  bytes without backquotes. Entries MUST be strictly ascending by `directory`, and none may lie
  below another. The plugin MUST check the file against the tree: every module in `reads` names at
  least one observed target (a name several targets share reads all of them), every entry covers at
  least one unmapped file, and every covered file is readable and imports no repository module its
  entry omits. An import counts in every spelling: each import kind, attributes, access levels, a
  backquoted name, and a name that differs from the target's only in characters an identifier cannot
  hold. A line that holds the `import` keyword in code, or starts with it anywhere, and is not one
  whole import declaration is a defect (`unreadable import`), a line of a block comment included.
  The declaration itself is refused when it is a symbolic link or lies behind one below the root, as
  is every file Corvint reads by its bounded reader. A
  package manifest, version-specific ones included, is never covered. Failure modes: any defect MUST
  refuse the whole declaration, so `swift:unmapped-source` stays plugin-wide and
  `swift:unmapped-declaration-refused:<defect>` joins it. The defect is a fixed text with the
  entry's position and never repeats the refused input. A repository with no unmapped file raises
  neither. Corvint MUST NOT run `command`. Known unknowns: a covered file compiled together with
  copied target sources needs no import, and a program below the directory may start a built tool,
  so a read the project left out of `reads` is not detected; `reason` puts that claim before a
  reviewer. Non-goals: entries for single files or patterns, and deriving `reads` from imports.
  Rollback: delete the declaration.
- `SATS-V0-773`: (accepted 2026-12-22 by the owner; V1-5804; delivery experimental) Each entry of an accepted
  `SATS-V0-772` declaration MUST replace `swift:unmapped-source`, for the files it covers only, by
  the site entry `swift:unmapped-source:<directory>:check=<command>` of a unit
  `swift:unmapped:<directory>` that depends on every unit of the modules in `reads`. The entry bears
  under the rules of `SATS-V0-764`: when the plan reaches the unit, so when a declared module or
  anything it depends on changes, and on a dirty resolution input or unowned path. The declaration
  file is a resolution input. An unmapped file no entry covers MUST keep the plugin-wide
  `swift:unmapped-source`. The unit holds no tests and owns no path, so a changed file inside the
  directory MUST keep its `UNINDEXED_SOURCE_PATH`, and it MUST bear the site entry as well. Failure
  mode: an entry whose `reads` is wider than needed bears more often, which only widens. Known
  unknowns: the ones of `SATS-V0-772`. Non-goals: running the check, and narrowing a change inside
  the directory; the declaration says what the directory reads, not who reads the directory.
  Rollback: drop the call to the reader in `UnitsSource`, which makes every unmapped file
  plugin-wide again.
- `SATS-V0-774`: (accepted 2026-12-23 by the owner; V1-5841; delivery experimental) The entry that a run-script
  build phase of an Xcode test target, or of a target another one depends on, raises MUST be
  `swift:dynamic-test-discovery:<target>:<phase>`, one per phase. A target depends on another by a
  declared dependency of its project. It also counts when a test target of any project or package,
  or a target that one of any project depends on, reaches it by the imports, products and names of
  `SATS-V0-770` and `SATS-V0-796`, over any number of targets. The language of the test does not
  matter. A phase without a name is
  `Run Script`, as Xcode shows it, and an external build system target is
  `swift:dynamic-test-discovery:<target>:external build tool`. A `/`, `:`, backslash, backquote or
  unprintable character of a name, and a leading `+`, become `_`, so a name adds no field to the
  entry and does not look like a path. The entry MUST stay plugin-wide, so that every Swift plan is
  `UNKNOWN`, unless `SATS-V0-775` or an accepted declaration of `SATS-V0-776` covers the phase. A
  pattern in a test source that registers tests keeps the bare `swift:dynamic-test-discovery` as an
  entry of its target. Failure modes: two phases with one name in one target share an entry, and an
  import below a condition that never holds for the target counts too. Known
  unknowns: a script in a build rule or a scheme action raises no entry here; `SATS-V0-796` says
  what a build rule does. Non-goals: reading what a script does. Rollback: raise the bare entry in
  `runScriptPhases`.
- `SATS-V0-775`: (accepted 2026-12-23 by the owner; V1-5841; delivery experimental) A phase whose project file
  proves its reads MUST bear only on them: its entry moves to a unit `swift:phase:<project>/<target
  object id>/<phase object id>` that names the reads and that the phase's target imports, so the
  entry bears, and the target is selected, when a change touches a read, and under the other rules
  of `SATS-V0-764`. The proof MUST hold all of this. (1) `ENABLE_USER_SCRIPT_SANDBOXING` is
  literally `YES` in every configuration of the target, set there or in the project's configuration
  of the same name, with no conditional form of it, no `.xcconfig` file and no override of a source
  or build directory setting. (2) The project stands in the repository root and moves its directory
  nowhere else. (3) The phase has no `dependencyFile`, no `alwaysOutOfDate` other than `0`, and a
  shell outside the repository. (4) It has at least one input and one output, in its paths or file
  lists. Each input and each list is a regular file of the tree, named through `SRCROOT`,
  `PROJECT_DIR` or a relative path, and is a read. Each output is a plain path below a build
  directory variable. (5) Neither the script nor an input names another file of the tree, by its
  path, by the end of its path or by its file name. The phase, target, project and configuration
  objects MUST parse whole, with no repeated key. Anything else leaves the entry plugin-wide. A
  file that is added to, deleted from or changes its kind in a directory above a read bears as well.
  Why the setting is needed: without it a declared input list is a promise nothing checks. Why
  (5) is needed: the sandbox denies the content of an undeclared file, but not running an
  undeclared program or reading a file's existence and size. Failure mode: a word that happens to
  be a file name keeps the entry plugin-wide, which only widens. Known unknowns: an undeclared
  program or file whose name the script computes, a new entry in the repository root that a script
  lists, and a build that overrides the setting on its command line. Rule (5) compares names by
  exact case, so on a volume that ignores case a script that writes `./OTHER.swift` for
  `Other.swift` names a file the rule does not see. Non-goals: build variables
  other than the two source ones, and projects below the root. Rollback: drop the `declaredInputs`
  call, which makes every phase unproven.
- `SATS-V0-776`: (accepted 2026-12-23 by the owner; V1-5841; delivery experimental) A repository MAY declare in
  `.corvint/swift-run-script-phases.json` which of its files a run-script phase reads. The file is
  one object of at most 256 KiB with exactly two members: `profile`, equal to
  `corvint-swift-run-script-phases/0`, and `phases`, a list of 1 to 256 entries. An entry has
  exactly six members. `project` is the `.xcodeproj` directory, `target` the target and `phase` the
  phase name. `sha256` is the hexadecimal digest of the phase object's text in the project file,
  between its braces. `reads` is a strictly ascending list, which may be empty, of repository files
  and of directories with a trailing `/`. `reason` says why the list is complete, in printable text
  of at most 512 bytes without backquotes. Entries MUST be strictly ascending by project, target and
  phase. Each entry of an accepted declaration MUST give its phase the unit of `SATS-V0-775` with
  the declared reads, whether or not the project file proves the phase, and needs no sandbox. The
  declaration is a resolution input, so changing it makes every Swift entry bear. A build product
  the phase reads is no repository file: a change that reaches the phase's target already selects
  it, and the sources of any other product belong in `reads`. Known unknowns: a read the project
  left out and the phase does not name; `reason` puts that claim before a reviewer. Non-goals:
  external build system targets, and deriving `reads`. Rollback: delete the declaration.
- `SATS-V0-777`: (accepted 2026-12-23 by the owner; V1-5841; delivery experimental) The plugin MUST check a
  `SATS-V0-776` declaration against the tree. Each entry names exactly one phase that raises an
  entry, `sha256` is the digest of that phase as it stands, each read covers at least one file, and
  every file that the phase itself names is covered: its input paths, its input file lists, the
  paths in them, and each word of its script that is the path of a file, or a written path of a
  directory, from the project directory. Any defect MUST refuse the whole declaration: every phase
  keeps the entry it has without one, and `swift:run-script-declaration-refused:<defect>` joins
  them for the whole plugin. The defect is a fixed text with the entry's position and never repeats
  the refused input; for a changed phase it states the present digest, which is what a reader who
  checked the phase again writes. Failure mode: any edit of the phase, even of white space, refuses
  the declaration until the digest is renewed. Known unknowns: an edit of a script the phase runs
  changes no digest, but that script is a read and bears. Non-goals: accepting the sound entries of
  a file with a defect. Rollback: delete the declaration.
- `SATS-V0-778`: (accepted 2026-12-23 by the owner; V1-5841; delivery experimental) Amendment to
  `SATS-V0-764`. It said that a run-script build phase on a test target or its host "stays
  plugin-wide". Under this amendment the entry of such a phase MUST stay plugin-wide
  (`SATS-V0-774`) unless its reads are proven or declared (`SATS-V0-775`, `SATS-V0-776`). Failure
  mode: the ones of `SATS-V0-775` and `SATS-V0-776`. Non-goals: every other sentence of
  `SATS-V0-764`. Rollback: raise the entry of every phase for the whole plugin in
  `linkRunScriptPhases`.
- `SATS-V0-790`: (accepted 2026-12-23 by the owner; V1-5845; delivery experimental) A language plugin MAY declare
  that its build system compiles one file into several targets (`SharedMemberships`). Several units
  of that plugin MAY then declare one path, as a source or as a test, and the graph MUST record
  every one of them as an owner. A path that units of two plugins declare, that two units of a
  plugin without the declaration declare, or that one unit declares twice MUST stay a duplicate
  owner error. Failure mode: a declaring plugin that shares a path it cannot prove has to raise an
  entry itself; the graph cannot see it. Non-goals: ownership shared between plugins. Rollback: drop
  the declaration, and one path has one owner again.
- `SATS-V0-791`: (accepted 2026-12-23 by the owner; V1-5845; delivery experimental) A change to a path with
  several owners MUST select the tests that reach any of them. Every use of a path's owner that
  decides what a change reaches MUST take all of them: the changed units, the edges a path import or
  a declared caller adds, the readers of a file, the witness of an observed test, and the changed,
  covered and explained units of an application flow. Where such a use proves that something cannot
  matter, each owner needs the proof. A frontier entry whose site is a file with several owners
  MUST bear. A test of one owner observes the file, so an owner that no test reaches is reported
  as uncovered only when no owner of the file has a test, or when a file that it alone owns also
  changed. Failure mode: a use of the first owner alone selects too few tests, or too many, by the
  order of the units. Known unknowns: the ones of each owner. Rollback: with `SATS-V0-790`.
- `SATS-V0-792`: (accepted 2026-12-23 by the owner; V1-5845; delivery experimental) Each Swift target that
  compiles a file MUST own it, for SwiftPM targets, Xcode targets and a mix of them. A membership
  the plugin proved raises no entry. The proof is a build file the project lists without a
  condition, or a literal `path`, `sources` and `exclude` of a manifest the plugin read whole. Each
  target MUST keep its own identity: a file in two modules is two compilations, and an import
  resolves to the targets of the module it names, never through a file to that file's other target.
  `SATS-V0-794` says which files a target compiles through a symbolic link, and `SATS-V0-795` what
  holds for a Swift file that a target copies and does not compile. Known unknowns: a source
  setting given on a command line. Non-goals: which declarations of a shared file differ by module.
  Rollback: keep the first target's membership and raise
  `swift:overlapping-target-membership` for every shared file.
- `SATS-V0-793`: (accepted 2026-12-23 by the owner; V1-5845; delivery experimental) A shared membership that is
  not proven MUST raise, on each target that compiles the file,
  `swift:overlapping-target-membership:<count> targets compile <file> (<reasons>): <targets>`, so a
  plan that reaches any of them is `UNKNOWN` and runs the whole Swift suite. The reasons are:
  - `platform filter`: the build file carries `platformFilter` or `platformFilters`;
  - `excluded source setting`: the project sets `EXCLUDED_SOURCE_FILE_NAMES` or
    `INCLUDED_SOURCE_FILE_NAMES` anywhere;
  - `configuration file`: a configuration names an `.xcconfig` file that is missing or unreadable,
    includes another file, sets one of those two names, or lies in a synchronized folder;
  - `targets of one package`: two SwiftPM targets of one package claim it (`SATS-V0-765`), be it
    through a link;
  - `too many targets`: more than 32 targets compile it;
  - `too many files`: one of its targets lists more paths than a unit may hold.

  Every target still owns the file, except under the last two reasons, where the first target keeps
  it. An entry names at most 32 targets and counts the others. A target carries at most 64 entries
  that name a file, and the entry without a name stands for the rest. A character that would end a
  field or does not print becomes `_`. These keep an entry for the whole plugin instead: a project
  with a synchronized folder or an exception set of one, whether or not a target lists the folder;
  a file reference of a compile phase, or of a copied Swift file, that is not resolved; a manifest
  that is not read whole; and a link that is not placed (`SATS-V0-794`). Failure mode: one
  source setting for a single target makes every shared file of the project unproven. Non-goals:
  evaluating a filter, a setting or an included configuration file. Rollback: with `SATS-V0-792`.
- `SATS-V0-794`: (accepted 2026-12-23 by the owner; V1-5845; delivery experimental) A symbolic link MUST NOT
  hide a source from the plan. A SwiftPM target that reads Swift files through a link below its
  directory, under its `sources` and `exclude`, MUST own each Swift file at the end of the chain,
  by the path the file really has, and a change to any other file there MUST reach the target. This
  holds for a link to a file, a link to a directory and a chain of links. A link below a target's
  directory that the plugin cannot place MUST raise `swift:symlinked-source-unattributed` for the
  whole plugin. That is a link that dangles, leaves the repository, leads to no file that the
  source walk lists or to more than a unit may hold, gives a file another extension, gives a
  directory a Swift file's name, or leads to a manifest, to a directory that holds one or to a
  directory that another link leaves. The entry is plugin-wide because the change is to another
  path, which no target can stand for. The same entry stands for:
  - a link that the target's `sources` and `exclude` leave out and that leads out of a path in its
    `resources:`. A list that is not made of rule calls with a literal path counts as the whole
    target directory;
  - a link that leaves the directory of a C-family, macro or binary target, or that stands in the
    place of a default target directory;
  - a C-family file of an Xcode target without Swift sources, when a link stands at, above or below
    its path, or when the project does not place it and the tree holds any link;
  - a manifest with a string that goes up with `..` after a component that has the name of a link.

  The source walk does not descend `vendor`, `dist`, `build`, `target`, `node_modules`, a directory
  whose name starts with a dot or one that Git ignores, while SwiftPM and Xcode do. So the plugin
  MUST also read the names and the links in every directory below a SwiftPM target, a binary target,
  a C-family file reference, a folder that an Xcode target copies, and a path that a run-script
  phase declares or its text names; and in each directory that a link there leads to. Only `.git` is
  left out. A link found that way counts like a listed one. One that stays in the place and leads to
  no listed file adds nothing, since a change there is outside the source walk and leaves the plan
  `UNKNOWN` by its own path. A directory that cannot be read, or more entries than the walk limit,
  MUST raise the entry.

  An Xcode reference with such a `..` counts as one that the project does not place. A linked
  manifest or project keeps the unresolved entry of its kind. A link named as a Swift file outside
  every target that leads to no Swift file is `swift:unmapped-source`; any other link outside the
  targets raises nothing, since what it leads to is in the graph, or unmapped, by its own path. A
  run-script phase that names a link proves nothing under `SATS-V0-775`, and `SATS-V0-777` refuses a
  declaration for it. A link that may lead to a Maestro or Appium file raises the entry of
  `SATS-V0-010`. Failure mode: one dangling link in a target, or one resource link that leads out of
  its folder, keeps the whole Swift suite. Known unknowns: a link in a skipped directory outside all
  of those places, such as a dependency's checkout, is not looked for; a path that the text of a
  script computes is not known; how SwiftPM treats each kind of link was
  not checked by running it, and two targets of one package that share a file through a link keep
  the entries of `SATS-V0-765`. A resource path with no link on it that another target owns raises
  nothing, as before. Non-goals: hard links. Rollback: raise the entry for every link of the tree.
- `SATS-V0-795`: (accepted 2026-12-23 by the owner; V1-5845; delivery experimental) An Xcode target that lists a
  Swift file in a phase other than its compile phase, such as its resources, MUST be reached by a
  change to that file. It does not own the file, since it does not compile it. A folder reference
  there MUST reach the target through every Swift file the source walk lists below the folder. The
  walk follows no link, so a reference with a link at, above or below its path that leads outside
  the path MUST also raise `swift:symlinked-source-unattributed`, if a Swift file stands behind the
  link or the plugin does not know what does. These raise `swift:xcode-project-unresolved`:
  - a reference to a Swift file that the walk does not list;
  - a reference that the project does not place in its own directory, unless its `sourceTree` is
    `BUILT_PRODUCTS_DIR`, `SDKROOT` or `DEVELOPER_DIR`;
  - a project with a `projectDirPath`, for every file of it.

  Failure mode: a copied folder with many Swift files selects the tests of its target for each of
  them, and one link out of a copied folder to a Swift file keeps the whole Swift suite. Known
  unknowns: a file that a build rule, a build setting or a script copies, and a folder that is not
  Swift in a compile phase. Non-goals: following a link of a copied folder, and copied files that
  are not Swift, which no unit owns and which leave a plan `UNKNOWN` as before. Rollback: raise the
  entry for every Swift file outside a compile phase.
- `SATS-V0-796`: (accepted 2026-12-23 by the owner; V1-5845; delivery experimental) An import MUST reach each
  Xcode target that may make the module it names, or leave the plan `UNKNOWN`. A native target may
  have any of these module names, and an import of one MUST add an edge to it:
  - the target's name;
  - the file name of its `productReference`, with and without the extension and a leading `lib`;
  - each `PRODUCT_NAME`, `PRODUCT_MODULE_NAME` and `SWIFT_MODULE_NAME` of any build configuration of
    the target or the project, conditional ones included, and of the `.xcconfig` file a
    configuration names. `$(TARGET_NAME)` stands for the target's name, and `$(PRODUCT_NAME)` in a
    module name for each product name. An empty value and `$(inherited)` add nothing.

  A Swift import is the name after any word `import` of a Swift file, behind blanks, line ends, NUL
  characters, comments, a backquote and one declaration keyword such as `struct`. What stands before
  the word does not matter, and a comment or a string counts, which only adds an edge. Names compare
  as Xcode makes identifiers of them, and the import `my_kit` also means a SwiftPM target `my-kit`.
  A settings file is read with any line end, with or without a byte order mark, and with blanks
  before a condition. The names are open when a value holds any other variable; when the product
  reference holds one and no setting gives a name; when a configuration list or a configuration is
  missing; when an `.xcconfig` file is not read or includes another; or when a setting changes
  `TARGET_NAME`, `TARGETNAME` or `MODULEMAP_FILE` or passes `-module-name`. Otherwise they are
  settled when the product reference, a product name, or a module name without `$(PRODUCT_NAME)`
  gives one. With none of these they are unstated.

  An Xcode target with an import that some known target answers MUST get an edge to each target with
  open names. One with an import that no known target answers MUST get an edge to each target with
  open or unstated names, and, if there is one, bear `swift:xcode-module-unresolved`. `Foundation`,
  `Swift`, `Testing` and `XCTest` are the toolchain's unless a known target has the name. Where the
  target or the project sets `SWIFT_MODULE_ALIASES` or passes `-module-alias`, a target with an
  import gets an edge to every Xcode target and bears the entry. A linked product reaches its makers
  by the same names, and every target with open names. A directory declared under `SATS-V0-772` is
  refused when it imports any of these names of a target its reads do not cover, and it depends on
  every target with open or unstated names.

  A file that is not Swift names a module in ways the plugin does not follow. So an Xcode target
  MUST get an edge to each target one of whose names stands anywhere in what the target reads: its
  C-family and assembler sources and headers; each file of the tree with the base name of a file
  that one of these includes, over any number of includes; its bridging and prefix headers; the
  `COMPILER_FLAGS` of its build files; and the values of the build settings of the target and the
  project. Case does not matter, and any character but a letter or a digit ends a word. The settings
  that name the target itself, its files, its signing or a warning do not count. Every header and
  module map of the tree counts as read when one of those files has an import or an include, when a
  setting names a header, a module map or a search path, or when a Swift import has a word of a
  module map. A target without Swift, such as an Objective-C framework, passes the edges on. A
  C-family target of SwiftPM gets an edge to each target that one of its own imports or includes
  names; what else it sees is a declared dependency.

  Where the plugin does not know what an Xcode target reads, the target MUST bear
  `swift:xcode-module-unresolved` and get an edge to every Xcode target and to every target that
  shares a source file or a module name with another, whether or not any name is open. That is so
  when:
  - one of those files cannot be read, or an include in it takes its file from a macro;
  - no file of the tree has the name of a quoted include, or of a header that a setting or a flag
    names, unless it is the `-Swift.h` header that Xcode writes;
  - an include names a directory that the source walk skips, or, once every header counts, a setting
    does or has a `**`, or the tree holds a link that is not placed;
  - a source of its compile phase is generated or not placed, a configuration file or one that it
    includes is not found, also with `#include?`, or the target has a build rule, which may write
    any source.

  An Xcode target that has an import or an include in one of those files, or for which every header
  counts, gets an edge to each Xcode target with open or unstated names. It MUST also bear the entry
  for an import in what it reads that no known target answers and that is not one of the toolchain's
  four, whether or not any name is open. That import alone adds no other edge. An include such as
  `<Name/File.h>`, when no file of the tree is called `File.h`, counts as an import of `Name`.

  Failure modes, which all only widen: two unrelated products of one name get edges from every
  import of it. One open name makes each target whose Swift files import a system framework bear the
  entry. A target that reads `@import UIKit;`, `<UIKit/UIKit.h>` or `<sys/types.h>` in a C-family
  file or a header bears it always, and one with a quoted include that is not found also reaches
  every Xcode target. A target name that is also a common word, such as `Core`, gets an edge from
  each C-family file that has the word. Known unknowns: a name set outside the project files, by a
  command line, the environment or a script; a module name that a C-family file puts together from
  parts; an include in angle brackets without a directory that no file of the tree has, such as
  `<Glue.h>`, which counts as one of the SDK, also where Git ignores the file or a search path leads
  out of the tree; a class that a nib, a storyboard or a string names at run time; and a C-family
  target of SwiftPM that reaches a module through a header of another package without a declared
  dependency. Non-goals: choosing the configuration that a build uses. Rollback: raise the entry for
  each import that names no target.
- `SATS-V0-797`: (accepted 2026-12-23 by the owner; V1-5845; delivery experimental) Amendment to
  `SATS-V0-764` and `SATS-V0-009`. `SATS-V0-009` listed "overlapping target membership" as a
  frontier, and `SATS-V0-764` put it "on the target that keeps the paths and on each target that loses them".
  Under this amendment only an overlapping membership that is not proven is a frontier, and its
  entry MUST stand on each target that compiles the path (`SATS-V0-793`). A target loses a path
  only to a count limit; one that loses every path stays a unit with no paths, as `SATS-V0-764`
  says, so its dependency edges still carry a change to the tests that import it. Failure mode: the
  ones of `SATS-V0-792` and `SATS-V0-793`. Non-goals: every other sentence of both. Rollback: the
  one of `SATS-V0-792`.

## Detection and known unknowns

| Framework | Static authority | Runnable unit | Explicit unknown cases |
|---|---|---|---|
| XCTest | SwiftPM test target or Xcode unit-test product type; `import XCTest`, `XCTestCase`, `test…` support classification | test target | custom `defaultTestSuite`, `testInvocations`, `allTests`/`XCTMain`, runtime suites/selectors, generated declarations, unresolved inheritance |
| Swift Testing | test-target membership plus `import Testing` and `@Test`; `@Suite` is optional | test target | custom macro synthesis, runtime-computed parameter inventory, generated source, runner-module ambiguity |
| XCTest performance | XCTest target plus `measure`/metrics | containing XCTest target | configuration-conditioned methods or generated metrics |
| XCUITest | Xcode UI-testing bundle product type, scheme testable, and app-target dependency | distinct UI-test target | missing shared scheme, test plan, destination, app host, generated project membership |
| Appium | recognizable Appium dependency/configuration or Swift client import | host framework target only when Swift-owned and statically known | external JavaScript/Python/Java/etc. bodies and driver capabilities remain cross-language `UNKNOWN` |
| Maestro | YAML/YML flow in a Maestro path | not representable by the Swift plugin | every flow and `runFlow` edge remains cross-language `UNKNOWN` |

Parameterized Swift Testing cases and reflection-created XCTest cases are below the chosen target
granularity, so selecting their target still runs them. Their static case inventory and per-case
selectors remain unknown and cannot support individual-test exclusion.

## Cross-language ownership decision required

Maestro `.yaml`/`.yml` flows, Gherkin `.feature` files, and Appium bodies written in another host
language do not have one natural language owner. The Swift adapter therefore observes recognizable
harness presence but returns `Owns=false` and never places those paths in a Swift unit.

If two plugins place the same path in units, `Graph` fails with `ErrDuplicateOwner`. If several
plugins only return `Owns=true`, the current graph does not reject the overlap and a dirty unindexed
path collapses to a generic unknown without naming all claimants. If one plugin attaches the path,
it silently becomes the owner even when another runtime consumes it. None is a reviewed shared-file
contract.

A resolution must define: canonical artifact identity; exclusive versus shared ownership; repository
authority for matching file/config content; deterministic claimant priority or fan-out; one dirty
path reaching multiple provider units; cross-provider dependency edges; digest and ordering rules;
duplicate behavior; provider-specific witnesses, exclusions, and unknowns; and how a step binding in
one host language relates to a feature/flow. Until then these files stay unclaimed and widen scope.

Swift itself exposed a second seam limitation: one `.swift` file can be compiled into several
SwiftPM/Xcode targets, while `Graph` permitted exactly one owning unit. `SATS-V0-790` to
`SATS-V0-793` give the answer for targets of one plugin: each target owns the file, and only a
membership that is not proven leaves scope unknown. Ownership shared between two plugins stays the
open decision above.

## Trust boundary, limits, and failure behavior

All reads stay beneath the absolute repository root and use the shared bounded source walker/reader.
The explicit hidden `.maestro` presence check is bounded by `affected.MaxWalkEntries`, follows no
symlink, and reads no flow content. Static false-positive import edges widen selection. A possible
miss, ambiguous mapping, or unsupported dynamic mechanism adds a fixed frontier and therefore
`UNKNOWN_SCOPE` under `LPCV-V0-016`.

The current core `Exclusion` shape lacks the provider and evidence-identity fields demanded by the
full text of `LPCV-V0-014`. Until V1-5790 every Swift result containing a test unit therefore raised
`swift:exclusion-evidence-unrepresentable`, so every Swift change ran the whole Swift suite.
`SATS-V0-762` retires that frontier: like Kotlin (`KAT-V0-008`), an unselected target is a
module-level exclusion of the parsed graph, and literal `LPCV-V0-014` stays open as a seam gap, not
as a per-plan unknown. Every structural frontier still makes the plan `UNKNOWN`.

The shared walker now returns `ErrWalkUnreadable` for an unreadable directory entry instead of
suppressing it, so an invisible subtree fails the build rather than becoming a bounded Swift plan;
the permanent frontier is no longer needed to cover walk gaps.

## Acceptance, rollout, and rollback

Acceptance requires deterministic fixture coverage for SwiftPM, XCTest, Swift Testing, mixed
targets, performance tests, Xcode unit/UI target separation, dependency closure, unknown cases,
cross-language non-ownership, and seam conformance; one real SwiftPM/Xcode repository comparison;
the repository Go/Python/interop gates; and byte-stable CLI parity using a path-proven candidate.

Rollout is opt-in through `swift.New()` behind the existing language interface; since V1-5790 its
bounded plans run selected SwiftPM targets through the `swiftTargets` declaration
(`SATS-V0-762`, `SATS-V0-763`). No default provider,
registry, runtime execution, support claim, or receipt change is authorized. Rollback removes the
Swift package and its seam fixture/spec entries; the shared selection implementation and existing
Go/Python behavior remain unchanged.

## Traceability

| Requirements | Implementation | Evidence |
|---|---|---|
| `SATS-V0-001..003` | `internal/liveverify/affected/swift/swift.go` | Swift ownership, SwiftPM, and Xcode fixture tests |
| `SATS-V0-004..007` | framework classification and Xcode product/scheme parsing | mixed-framework, performance, and separate XCUITest fixtures; real Beamfall Apple observation |
| `SATS-V0-008..009` | import/dependency resolution and frontier constants | dependency-closure seam suite and unknown/overlap tests |
| `SATS-V0-010` | external-harness observation without ownership | Maestro/Appium non-ownership fixture |
| `SATS-V0-011` | canonical sorting plus unchanged `affected.Select` | shared determinism, witness, and exclusion conformance |
| `SATS-V0-012` | static `Units` implementation | source inspection; the only process is `SATS-V0-766`'s describe |
| `SATS-V0-013` | `swift/frontier_reach.go` `SuiteInput`; `affected/select.go` `suiteInputUnknown` | `swift/suite_input_test.go` SwiftPM + Xcode fixture, other-suite, declaration and untested cases; `sessiontest/effect_suite_input_test.go`; Beamfall Apple before/after (build log 2026-12-20) |
| `SATS-V0-761` | `crossRepositoryPackages` in `internal/liveverify/affected/swift/swift.go` | `TestCrossRepositoryPackageIsANamedFrontier_SATSV0761` |
| `SATS-V0-762` | `Units` in `internal/liveverify/affected/swift/swift.go`; `unownedUnknown` in `internal/liveverify/affected/select.go` | `TestSwiftPMTargetIsTheRunnableMixedFrameworkUnit`, `TestFrontierReachHoldsForUnownedPaths_AFPV0511`, seam conformance, `TestUnindexedSwiftFixtureReaders_AFPV09310` |
| `SATS-V0-763` | `placeSwiftTargets` in `internal/sessiontest/plan.go`; `swiftFilter` in `internal/sessiontest/run.go` | `TestSwiftTargetSelection_SATSV0763` |
| `SATS-V0-764` | `SiteScopedFrontiers` in `internal/liveverify/affected/swift/frontier_reach.go`; `frontierUnknowns` in `internal/liveverify/affected/select.go`; `observePackage`/`materialize` in `internal/liveverify/affected/swift/swift.go` | `TestSiteScopedFrontiersBearOnlyWhenReached_SATSV0764`, `TestCrossRepositoryPackageIsANamedFrontier_SATSV0761`, `TestFrontierReachHoldsForUnownedPaths_AFPV0511` |
| `SATS-V0-765` | `shareMemberships` in `internal/liveverify/affected/swift/shared_membership.go`; `linkExecutables` in `internal/liveverify/affected/swift/swift.go`; `testSwiftWholePackages` in `cmd/corvint/test.go` | `TestPackageWideEntries_SATSV0765`, `TestCrossPackageOverlapIsNotPackageWide_SATSV0765`, `TestPackageOverlapSurvivesAnEarlierOuterClaim_SATSV0765` |
| `SATS-V0-766` | `describePackage`, `runDescribe` and `ToolchainIdentity` in `internal/liveverify/affected/swift/describe.go`; `describeSandbox` in `describe_darwin.go` and `describe_other.go` | `TestDescribeEnvironmentAndCancellation_SATSV0766`, `TestDescribeRefusedWithoutSandbox_SATSV0766`, `TestDescribedPackage_SATSV0766`, `TestDescribeLeavesRepositoryUnmodified_SATSV0766`, `TestDescribeFailureFallsBack_SATSV0766`, `TestDescribedManifestReadsStayUnresolved_SATSV0766`, `TestDescribeTimeoutKillsTheProcessGroup_SATSV0766`, `TestDescribeKillsTheProcessGroupOnSuccess_SATSV0766`, `TestProcessRunningSeesZombiesAsStopped_SATSV0766`, `TestDescribeRunsWithoutTheCallersTerminal_SATSV0766`, `TestDescribeManifestChildrenStopAtTheCPULimit_SATSV0766`, `TestDescribeSandboxFindsTheToolchainWithoutTheXcrunCache_SATSV0766`, `TestToolchainIdentityKeysTheCompilerBehindTheShim_SATSV0766`, `TestDescribeCannotWriteTheXcrunCache_SATSV0766`, `TestDescribeReadsOnlyTwoFrameworksBelowLibraryApple_SATSV0766` (both macOS) |
| `SATS-V0-770` | `nonSwiftTarget` and `packageTargetRoot` in `internal/liveverify/affected/swift/swift.go`; `observeProject` there; `linkDeclared`, `linkProducts`, `mayMake`, `mergeRepeated`, `places` and `macroTargets` in `declared_dependencies.go` | `TestCFamilyTargetsKeepDependencyEdges_SATSV0770`, `TestCFamilyTargetUncertaintyStaysUnknown_SATSV0770`, `TestObjectiveCTestTargetIsANamedFrontier_SATSV0770`, `TestLocalPackageProductsReachTheirTargets_SATSV0770`, `TestUnplacedDependencyIsANamedFrontier_SATSV0770`, `TestSwiftTargetDependenciesArePlaced_SATSV0770`, `TestDescribedProductsPlaceDependencies_SATSV0770`, `TestXcodeDependenciesArePlaced_SATSV0770`, `TestTargetsUseSwiftPMDefaultDirectories_SATSV0770`, `TestAMissingTargetDirectoryIsNotEmpty_SATSV0770`, `TestCFamilyLaunchersReachTheExecutable_SATSV0770`, `TestUnreadableCFamilySourceIsANamedFrontier_SATSV0770`, `TestUnreadProductsReachTheirDependents_SATSV0770`, `TestDescribedDependencyOnUnreadProducts_SATSV0770`, `TestDescribeFallbackReachesUnreadProducts_SATSV0770`, `TestMacroTargetsPassDependenciesOn_SATSV0770`, `TestUnresolvedLauncherIsReachedByExecutables_SATSV0770`, `TestUnreadableLauncherIsPluginWide_SATSV0770`, `TestCommentedOutsidePackageIsNamed_SATSV0770`, `TestXcodeTargetWithoutSwiftKeepsTheChain_SATSV0770`, `TestXcodeObjectiveCUncertaintyIsNamed_SATSV0770`, `TestXcodeCFamilySourcesAreCanonical_SATSV0770`, `TestRepeatedPackageTargetsAreOneUnit_SATSV0770`, `TestXcodeProductsAreMatchedByFileName_SATSV0770`, `TestAMatchKeepsTheProjectsOwnProducts_SATSV0770` |
| `SATS-V0-771` | `possibleReaders` in `internal/liveverify/affected/cfamily/cfamily.go`; `frontierUnknowns` in `internal/liveverify/affected/select.go` | `TestLinkGraphFrontierNamesItsPossibleReader_SATSV0771`, `TestNoTextRemovesTheLinkGraphFrontier_SATSV0771`, `TestPossibleReadersAreBounded_SATSV0771`, `TestPossibleReadersSurviveTheGraphCache_SATSV0771` |
| `SATS-V0-772` | `readUnmappedDeclaration` and `importDefect` in `internal/liveverify/affected/swift/unmapped_sources.go`; `ReadBounded` in `internal/liveverify/affected/source.go` | `TestDefectiveDeclarationKeepsThePluginWideEntry_SATSV0772`, `TestUndeclaredImportFormsRefuse_SATSV0772`, `TestEveryImportSpellingIsReadOrRefused_SATSV0772`, `TestImportedModulesReadQuotedNamesAndEveryKind_SATSV0772`, `TestSourceReadBoundedRefusesALinkedParent_SATSV0772`, `TestSharedModuleNameReadsEveryTarget_SATSV0772`, `TestUnreadableAndIdleDeclarations_SATSV0772` |
| `SATS-V0-773` | `declaredDirectories` in `internal/liveverify/affected/swift/unmapped_sources.go`; `ResolutionInput` in `frontier_reach.go` | `TestDeclaredDirectoryBearsOnlyWhenItsReadsAreReached_SATSV0773`, `TestChangeInsideDeclaredDirectoryKeepsItsUnknown_SATSV0773`, `TestUncoveredUnmappedSourceStaysPluginWide_SATSV0773` |
| `SATS-V0-774` | `runScriptPhases`, `scripted` and `discoveryEntry` in `internal/liveverify/affected/swift/run_script_phases.go` | `TestRunScriptPhaseEntryNamesItsTargetAndPhase_SATSV0774`, `TestUnprovenRunScriptPhaseKeepsTheWholeSuite_SATSV0774`, `TestRunScriptPhaseInputBehindASymlinkIsUnproven_SATSV0774`, `TestRunScriptPhaseOfAnImportedTarget_SATSV0774`, `TestRunScriptPhaseReachedFromAnotherProject_SATSV0774` |
| `SATS-V0-775` | `sandboxed`, `declaredInputs`, `undeclaredNames` and `linkRunScriptPhases` in `internal/liveverify/affected/swift/run_script_phases.go`; `dictionary` in `project_plist.go` | `TestProvenRunScriptPhaseBearsOnlyOnItsInputs_SATSV0775`, `TestProvenRunScriptPhaseDoesNotCoverAnother_SATSV0775`, `TestProvenRunScriptPhaseBearsOnAListingAboveAnInput_SATSV0775`, `TestPlistReader_SATSV0775` |
| `SATS-V0-776` | `linkRunScriptPhases` in `internal/liveverify/affected/swift/run_script_phases.go`; `ResolutionInput` in `frontier_reach.go` | `TestDeclaredRunScriptPhaseBearsOnlyOnItsReads_SATSV0776` |
| `SATS-V0-777` | `readPhaseDeclaration` in `internal/liveverify/affected/swift/run_script_phases.go` | `TestDefectiveRunScriptDeclarationNarrowsNothing_SATSV0777`, `TestDeclaredRunScriptPhaseOfANestedProject_SATSV0777` |
| `SATS-V0-778` | `linkRunScriptPhases` in `internal/liveverify/affected/swift/run_script_phases.go` | the tests of `SATS-V0-774` to `SATS-V0-777` |
| `SATS-V0-790` | `SharedMemberships` in `internal/liveverify/affected/unit.go`; `admit`, `sharesPath` and `OwnersOf` in `internal/liveverify/affected/graph.go` | `TestSharedPathNeedsTheDeclaration_SATSV0790`, `TestSiteInASharedPathStaysOpen_SATSV0790` |
| `SATS-V0-791` | `seed` in `internal/liveverify/affected/select.go`; `resolvePathImports` and `callerEdges` in `graph.go`; `DriversRunning` in `testselection.go`; `coverageGap` in `uncovered.go`; `WitnessResolves` in `affectedcheck/witness.go`; `changedUnits` and `reach` in `internal/appflows/impact.go` | `TestDriversRunEveryOwnerOfASharedPath_SATSV0791`, `TestEveryOwnerKeepsATest_SATSV0791`, `TestReachFollowsEveryOwner_SATSV0791`, `TestReaderOfASharedPathIsFollowed_SATSV0791`, `TestSharedPathIsCoveredByATestOfAnyOwner_SATSV0791`, `TestSharedPathKeepsEdgesOfEveryUnit_SATSV0791`, `TestSharedPathSelectsTheTestsOfEveryUnit_SATSV0791`, `TestSharedTestFileSelectsEveryTestUnit_SATSV0791`, `TestWitnessResolvesThroughEveryOwner_SATSV0791` |
| `SATS-V0-792` | `shareMemberships` in `internal/liveverify/affected/swift/shared_membership.go`; `SharedMemberships` in `frontier_reach.go` | `TestImportOfASharedFileResolvesToTheNamedModule_SATSV0792`, `TestSharedFileAcrossBuildSystems_SATSV0792`, `TestSharedFileSelectsTheTestsOfBothTargets_SATSV0792`, `TestSharedTestFileSelectsBothTargets_SATSV0792` |
| `SATS-V0-793` | `membershipConditions`, `overlapEntry`, `platformCondition` and `sourceSettingsCondition` in `internal/liveverify/affected/swift/shared_membership.go` | `TestNamedOverlapsAreBounded_SATSV0793`, `TestOverlapEntryIsPlainText_SATSV0793`, `TestReadConfigurationFileIsNoCondition_SATSV0793`, `TestSynchronizedFolderKeepsTheWholeSuite_SATSV0793`, `TestSynchronizedFolderWithoutAListingTarget_SATSV0793`, `TestTooManyFilesKeepTheFirstOwner_SATSV0793`, `TestTooManySharedTargetsKeepTheWholeSuite_SATSV0793`, `TestUnprovenSharedMembershipKeepsTheWholeSuite_SATSV0793` |
| `SATS-V0-794` | `readLinks`, `all`, `packageFiles`, `leave`, `leaveAny`, `climbs`, `report`, `named` and `harnesses` in `internal/liveverify/affected/swift/linked_sources.go`; `Links` and `LinkedPath` in `internal/liveverify/affected/source.go` | `TestLinkBetweenTargetsOfOnePackage_SATSV0794`, `TestLinkInATargetWithoutSwift_SATSV0794`, `TestLinkOutsideEveryTarget_SATSV0794`, `TestLinkOutsideTheTargetSources_SATSV0794`, `TestLinkedDirectoryBelongsToTheTarget_SATSV0794`, `TestLinkedHarness_SATSV0794`, `TestLinkedMainFileMakesAnExecutable_SATSV0794`, `TestLinkedManifestKeepsTheWholeSuite_SATSV0794`, `TestLinkedSourceBelongsToTheTarget_SATSV0794`, `TestPackageBehindALink_SATSV0794`, `TestRunScriptPhaseNamingALink_SATSV0794`, `TestSourceNamesItsLinks_SATSV0794`, `TestEveryResourceLinkIsReachedOrUnknown_SATSV0794`, `TestUnplacedLinkKeepsTheWholeSuite_SATSV0794`, `TestXcodeReferenceThroughALink_SATSV0794`, `TestCopiedFolderWithALinkTheWalkSkips_SATSV0794`, `TestCopiedFolderOfASkippedName_SATSV0794`, `TestPackageLinkTheWalkSkips_SATSV0794`, `TestNativePackageLinkTheWalkSkips_SATSV0794`, `TestNativeSourceIsALinkTheWalkSkips_SATSV0794`, `TestRunScriptReadsALinkTheWalkSkips_SATSV0794` |
| `SATS-V0-795` | `observeProject` and `locateProjectFile` in `internal/liveverify/affected/swift/swift.go`; `hideSwift` in `linked_sources.go` | `TestCopiedSwiftFileReachesTheTarget_SATSV0795`, `TestEveryCopiedLinkIsReachedOrUnknown_SATSV0795`, `TestProjectDirectoryElsewhereIsUnknown_SATSV0795`, `TestUnplacedCopyIsUnknown_SATSV0795` |
| `SATS-V0-796` | `readModuleSettings`, `names` and `linkModules` in `internal/liveverify/affected/swift/module_names.go`; `linkProducts` in `declared_dependencies.go`; `importDefect` in `unmapped_sources.go`; `linkNative`, `doubtful`, `reached`, `headers`, `importedNames` and `settingValues` in `native_imports.go` | `TestImportByProductNameReachesEachMaker_SATSV0796`, `TestEveryModuleNameIsReachedOrUnknown_SATSV0796`, `TestUnmatchedImportRaisesTheEntry_SATSV0796`, `TestOpenNameBesideAMatch_SATSV0796`, `TestLinkedProductByItsSetting_SATSV0796`, `TestDeclaredDirectoryImportsAProduct_SATSV0796`, `TestNativeCodeReachesTheModulesItNames_SATSV0796`, `TestNativeCodeWithoutAModule_SATSV0796`, `TestNativeFrameworkBetweenModules_SATSV0796`, `TestBuildFileFlagsAndRules_SATSV0796`, `TestNativeIncludeOfALink_SATSV0796`, `TestSettingsNotFound_SATSV0796`, `TestSettingsFileIncludesAnother_SATSV0796`, `TestNativePackageTargetImports_SATSV0796`, `TestNativeImportOfAnOpenName_SATSV0796`, `TestSwiftImportSpellings_SATSV0796`, `TestPackageModuleWithAHyphen_SATSV0796`, `TestSettingSpellings_SATSV0796`, `TestUnreadCodeAmongSettledNames_SATSV0796` |
| `SATS-V0-797` | `shareMemberships` in `internal/liveverify/affected/swift/shared_membership.go` | the tests of `SATS-V0-792` and `SATS-V0-793` |

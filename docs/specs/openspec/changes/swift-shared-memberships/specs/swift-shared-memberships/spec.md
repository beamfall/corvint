# Spec delta: `swift-shared-memberships` (change `swift-shared-memberships`)

## ADDED Requirements

### Requirement: SATS-V0-790 Several units of one plugin may own one path

A plugin MAY declare `SharedMemberships`. Several of its units MAY then declare one path, and the
graph MUST record each as an owner. Any other path that two units declare MUST stay a duplicate
owner error.

#### Scenario: A plugin without the declaration

- **GIVEN** two units of one plugin that declare `shared.x`
- **WHEN** the graph is built and the plugin does not declare `SharedMemberships`
- **THEN** the build fails with the duplicate owner error

### Requirement: SATS-V0-791 A change reaches the tests of every owner

A change to a path with several owners MUST select the tests that reach any of them, and every use
of an owner that decides what a change reaches MUST take all of them.

#### Scenario: Two owners and a third unit

- **GIVEN** units `First` and `Second` that own `Shared.swift`, and a unit `Third` that does not
- **WHEN** `Shared.swift` changes
- **THEN** the tests of `First` and `Second` are selected and those of `Third` are not

### Requirement: SATS-V0-792 Each Swift target owns the files it compiles

Each Swift target that compiles a file MUST own it, and a proven membership MUST raise no entry.
An import MUST resolve to the targets of the module it names, never to the other target of a file.

#### Scenario: A file of one of the two modules

- **GIVEN** `SecondTests`, which imports `Second`, and `Shared.swift` in `First` and `Second`
- **WHEN** `First.swift` changes
- **THEN** only `FirstTests` is selected

### Requirement: SATS-V0-793 A membership that is not proven keeps the whole suite

A shared membership under a platform filter, a source setting, a configuration file that proves
nothing, a second target of one package or a count over a limit MUST raise
`swift:overlapping-target-membership` on each target, with the file, the reasons and the targets.

#### Scenario: A platform filter

- **GIVEN** `Shared.swift` in `First` and `Second`, with `platformFilter = ios` in `Second`
- **WHEN** `Shared.swift` changes
- **THEN** the plan is `UNKNOWN`
- **AND** its entry names `Shared.swift`, `platform filter`, `First` and `Second`

#### Scenario: A synchronized folder that no target lists

- **GIVEN** a project with a synchronized folder whose exception set names a target, and no target
  that lists the folder
- **WHEN** a Swift file of the project changes
- **THEN** the plan is `UNKNOWN`

### Requirement: SATS-V0-794 A symbolic link does not hide a source

A SwiftPM target MUST own each Swift file that it reads through a link below its directory, by the
path the file really has. A link there that the plugin cannot place, or that leads out of a declared
resource and is no source, MUST raise `swift:symlinked-source-unattributed` for the whole plugin.

#### Scenario: A file of another target

- **GIVEN** `Sources/Second/Shared.swift`, a link to `Sources/First/Shared.swift`
- **WHEN** `Sources/First/Shared.swift` changes
- **THEN** the tests of `First` and of `Second` are selected

#### Scenario: A link that dangles

- **GIVEN** a link in `Sources/Second` that leads to no file
- **WHEN** a source of `First` changes
- **THEN** the plan is `UNKNOWN`

#### Scenario: A link in a resource folder

- **GIVEN** `Two` with `sources: ["Two.swift"]` and `resources: [.copy("Fix")]`, and a link in `Fix`
  to a source of `One`
- **WHEN** that source changes
- **THEN** the plan is `UNKNOWN`

#### Scenario: A link in a directory that the source walk skips

- **GIVEN** `Sources/Two/vendor/Shared.swift`, a link to a source of `One`
- **WHEN** that source changes
- **THEN** the tests of `Two` are selected, or the plan is `UNKNOWN`

### Requirement: SATS-V0-795 A copied Swift file reaches its target

An Xcode target that lists a Swift file outside its compile phase, or a folder that holds one, MUST
be reached by a change to that file, and MUST NOT own it. A link that leads out of such a folder to
a Swift file, or to files that are not known, MUST raise `swift:symlinked-source-unattributed`.

#### Scenario: A Swift file in the resources phase

- **GIVEN** `Third`, which copies `Shared.swift` as a resource
- **WHEN** `Shared.swift` changes
- **THEN** the tests of `Third` are selected

#### Scenario: A link in a copied folder

- **GIVEN** `ThirdTests`, which copies the folder `Fix`, and a link in `Fix` to `Shared.swift`
- **WHEN** `Shared.swift` changes
- **THEN** the plan is `UNKNOWN`

### Requirement: SATS-V0-796 An import reaches every target that may make the module

An import MUST add an edge to each Xcode target that has the module's name by its own name, its
product reference or a build setting. An import that no known target answers MUST raise
`swift:xcode-module-unresolved` on its target while another Xcode target has a name that the project
files do not settle, unless the import is one of the toolchain's. In a C-family file or a header
that import MUST raise the entry always. An Xcode target with code that the plugin does not read
MUST bear the entry and get an edge to every Xcode target.

#### Scenario: One framework for two platforms

- **GIVEN** two targets that both make `Kit.framework`, and a test with `import Kit` and no declared
  dependency
- **WHEN** a source of either target changes
- **THEN** the test is selected

#### Scenario: A static library

- **GIVEN** two targets that both make `libKit.a`, and a test with `import Kit` and no declared
  dependency
- **WHEN** a source of either target changes
- **THEN** the test is selected

#### Scenario: A name with a variable

- **GIVEN** a target with `PRODUCT_NAME = "$(BRAND)"`, and a test with `import Kit`, which no known
  target answers
- **WHEN** a source of the target changes
- **THEN** the plan is `UNKNOWN`

#### Scenario: An Objective-C framework in between

- **GIVEN** two targets that both make `Kit.framework`, a target `Wrap` of one Objective-C file with
  `@import Kit;`, and a test with `import Wrap`, with no declared dependency
- **WHEN** a source of either target changes
- **THEN** the test is selected

#### Scenario: An include that no file answers

- **GIVEN** a test target with an Objective-C file that has `#import "Gone.h"`, no such file in the
  tree, and two targets that share a source file
- **WHEN** a source of either target changes
- **THEN** the plan is `UNKNOWN`

#### Scenario: Unread code beside settled names

- **GIVEN** a test target with an Objective-C file that has `#import "Gone.h"`, no such file in the
  tree, and a target `Kit` with a settled name that shares no file
- **WHEN** a source of `Kit` or of the test target changes
- **THEN** the plan is `UNKNOWN`

#### Scenario: An import behind another statement

- **GIVEN** a test with `import Foundation; import Kit` on one line
- **WHEN** a source of a target that makes `Kit` changes
- **THEN** the test is selected

### Requirement: SATS-V0-797 Proposed amendment: a proven overlap is not a frontier

This amends SATS-V0-764 and SATS-V0-009 and is not accepted. Only an overlapping membership that is
not proven MUST be a frontier, on each target that compiles the path.

#### Scenario: The owner has not decided

- **GIVEN** a file that two targets compile without a condition
- **WHEN** the file changes
- **THEN** the experimental code raises no overlap entry
- **AND** the text of SATS-V0-764 and SATS-V0-009 still lists the overlap as a frontier

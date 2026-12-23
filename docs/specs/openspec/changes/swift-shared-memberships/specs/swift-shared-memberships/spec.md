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

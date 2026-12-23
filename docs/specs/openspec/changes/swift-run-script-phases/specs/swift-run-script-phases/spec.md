# Spec delta: `swift-run-script-phases` (change `swift-run-script-phases`)

## ADDED Requirements

### Requirement: SATS-V0-774 The entry of a run-script phase names its target and phase

A run-script build phase of an Xcode test target, or of a target another one depends on, MUST raise
`swift:dynamic-test-discovery:<target>:<phase>`. It MUST stay plugin-wide unless SATS-V0-775 or an
accepted declaration of SATS-V0-776 covers the phase.

#### Scenario: A phase with undeclared inputs

- **GIVEN** a test target `CoreTests` with a phase `Generate` that declares no input
- **WHEN** a source that no test of `CoreTests` reaches changes
- **THEN** `swift:dynamic-test-discovery:CoreTests:Generate` bears for the whole plugin

### Requirement: SATS-V0-775 A phase with proven reads bears only on them

A phase MUST bear only when a change touches a file it reads, or under the other rules of
SATS-V0-764, when the project file proves every read: the script sandbox is literally on, each input
is a file of the repository, each output lies in a build directory, the phase does not run on every
build, and neither the script nor an input names another file of the repository.

#### Scenario: A change outside the declared inputs

- **GIVEN** a sandboxed phase of `CoreTests` with the input `Config/list.json`
- **WHEN** a source of the independent target `Other` changes
- **THEN** only the tests of `Other` are selected and no run-script entry bears

#### Scenario: A change to a declared input

- **GIVEN** the same phase
- **WHEN** `Config/list.json` changes
- **THEN** `CoreTests` is selected and the entry bears

#### Scenario: The sandbox is not set

- **GIVEN** the same phase in a project that does not set `ENABLE_USER_SCRIPT_SANDBOXING`
- **WHEN** a source of `Other` changes
- **THEN** the entry bears for the whole plugin

### Requirement: SATS-V0-776 A project declares what a phase reads

`.corvint/swift-run-script-phases.json` MAY name phases with the digest of their text, the
repository files and directories they read, and a reason. Each phase of an accepted declaration MUST
bear only when a change touches a declared read, or under the other rules of SATS-V0-764. A changed
declaration MUST make every Swift entry bear.

#### Scenario: A declared phase that runs on every build

- **GIVEN** a phase with `alwaysOutOfDate` and a declaration that reads `script/stamp.sh`
- **WHEN** a source of `Other` changes
- **THEN** no run-script entry bears
- **AND** a change to `script/stamp.sh` selects the phase's target and bears its entry

### Requirement: SATS-V0-777 A defect refuses the whole declaration

The plugin MUST refuse all of a declaration that is malformed, names no phase or more than one, has
the digest of another text, or leaves out a file the phase itself names. Every phase then keeps its
entry, and `swift:run-script-declaration-refused:<defect>` MUST join them without repeating the
refused input.

#### Scenario: The phase changed after it was declared

- **GIVEN** a declaration with the digest of an earlier text of the phase
- **WHEN** a plan reaches a Swift target
- **THEN** the phase's entry bears for the whole plugin
- **AND** the refusal states the digest of the phase as it stands

### Requirement: SATS-V0-778 Proposed amendment: a proven phase is not plugin-wide

This amends SATS-V0-764 and is not accepted. The entry of a run-script phase of a test target or its
host MUST stay plugin-wide unless its reads are proven or declared.

#### Scenario: The owner has not decided

- **GIVEN** a phase whose reads the project file proves
- **WHEN** a source of an independent target changes
- **THEN** the experimental code raises no run-script entry
- **AND** the text of SATS-V0-764 still says that the entry stays plugin-wide

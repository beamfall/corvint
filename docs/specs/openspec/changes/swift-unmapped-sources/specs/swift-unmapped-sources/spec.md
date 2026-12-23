# Spec delta: `swift-unmapped-sources` (change `swift-unmapped-sources`)

## ADDED Requirements

### Requirement: SATS-V0-772 A project-owned declaration names what an unmapped directory reads

`.corvint/swift-unmapped-sources.json` MAY declare directories whose `.swift` files belong to no
target, with the modules they read, a check command and a reason. The Swift plugin MUST validate the
whole file. Any defect MUST refuse all of it, keep the plugin-wide `swift:unmapped-source`, and add
`swift:unmapped-declaration-refused:<defect>`, which never repeats the refused input. An entry that
names an unknown module, covers no unmapped file, or omits a repository module a covered file imports
is a defect. So is an import statement the plugin cannot read whole, and a declaration that is a
symbolic link or lies behind one below the root. Corvint MUST NOT run the command.

#### Scenario: The declaration is malformed

- **GIVEN** an unmapped directory and a declaration with an unknown member
- **WHEN** a plan reaches a Swift target
- **THEN** it bears `swift:unmapped-source` and the refusal entry

#### Scenario: A file imports a module its entry omits

- **GIVEN** an entry that reads only `A` and a covered file with `import C`
- **WHEN** a plan reaches a Swift target
- **THEN** it bears `swift:unmapped-source` and the refusal entry

#### Scenario: A covered file has an import the plugin cannot read

- **GIVEN** an entry that reads only `A` and a covered file with a comment between `import` and `C`
- **WHEN** a plan reaches a Swift target
- **THEN** it bears `swift:unmapped-source` and the refusal entry

### Requirement: SATS-V0-773 A declared directory bears only when a plan reaches what it reads

An accepted entry MUST replace `swift:unmapped-source` for the unmapped files below its directory by
one site entry that names the directory and the check command. It MUST bear when the plan reaches a
unit of a declared module, directly or through its dependencies. An unmapped file outside every
declared directory MUST keep the plugin-wide entry. A changed file inside a declared directory MUST
keep its own unknown and also bear the site entry. A changed declaration MUST make every Swift entry
bear.

#### Scenario: A change outside the declared reads

- **GIVEN** a directory declared to read `A`, and an independent target `C`
- **WHEN** a source of `C` changes
- **THEN** only the tests of `C` are selected and no unmapped-source entry bears

#### Scenario: A change inside the declared reads

- **GIVEN** a directory declared to read `A`, and a target `B` that `A` depends on
- **WHEN** a source of `A` or of `B` changes
- **THEN** the site entry bears and names the check command

#### Scenario: A second directory is not declared

- **GIVEN** a declared directory and an unmapped file outside it
- **WHEN** a source of `C` changes
- **THEN** `swift:unmapped-source` bears for the whole plugin

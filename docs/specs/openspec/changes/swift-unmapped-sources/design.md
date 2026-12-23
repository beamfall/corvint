# Design: `swift-unmapped-sources`

## Decisions

### D1: one closed file, read by the Swift plugin (SATS-V0-772)

```json
{
  "profile": "corvint-swift-unmapped-sources/0",
  "directories": [
    {
      "directory": "Preview/UnifiedMac/",
      "reads": ["Core", "Player"],
      "command": "Preview/UnifiedMac/verify.sh",
      "reason": "The preview script copies these modules' sources into a staged package."
    }
  ]
}
```

The other plugin declarations use the same form: a profile name, unknown members refused, sorted
entries, 64 KiB, at most 256 entries. `reads` names modules and not files, because a module is the
smallest thing the Swift graph selects.

### D2: a defect refuses the whole declaration (SATS-V0-772)

Accepting the good entries of a bad file would need a rule for each defect. Refusing all of it needs
one rule, and gives the plan the project had before it wrote the declaration. A second
entry names the defect, so the refusal is visible and does not look like a missing declaration. That
entry gives the entry's position and a fixed text, never the refused input.

### D3: what is checked, and what the project asserts (SATS-V0-772)

The plugin can check that each module exists, that the directory still holds an unmapped file, and
that no covered file imports a repository module its entry omits. It cannot check a read without an
import: sources compiled into one module need none. That part is an assertion of the project, in a
reviewed file, and the reason field is there for the reviewer.

An undeclared import is refused even when another declared module depends on the imported one. The
extra line costs nothing, and a declaration that disagrees with its files is not trusted.

### D4: the entry is a unit without paths (SATS-V0-773)

An accepted entry becomes a unit whose imports are the units of its modules. Reachability then does
the rest: a change to a module, or to anything it depends on, reaches the unit, and its site entry
names the command. The unit has no tests, so nothing extra is selected.

The unit owns no path. If it owned the covered files, a change to one of them would no longer be an
unindexed source path. That unknown runs every suite today, and the declaration says what the
directory reads, not who reads the directory. The files are path tokens of the unit, so
such a change still names the command.

### D5: manifests are never covered (SATS-V0-772)

A version-specific manifest such as `Package@swift-6.0.swift` is outside every target too, but the
plugin does not parse it. An entry cannot say what it reads, so it keeps the plugin-wide entry.

## Failure modes

- No declaration, or a file outside every entry: `swift:unmapped-source`, as before.
- A defect: `swift:unmapped-source` and `swift:unmapped-declaration-refused:<defect>`.
- A changed declaration: a resolution input of the plugin, so every Swift entry bears.
- A read the project left out and no import shows: not detected.

## Acceptance evidence

Fixture tests run the Swift and C-family plugins through the graph and `Select`. Each guard has a
mutation that makes a test fail. The measurement of the ticket's third criterion runs on another
repository and is task 3.1.

## Rollback

Delete the declaration. The code path is one call after target materialization.

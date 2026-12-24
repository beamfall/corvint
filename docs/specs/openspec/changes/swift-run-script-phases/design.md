# Design: `swift-run-script-phases`

## Decisions

### D1: the project file proves a phase only with the sandbox on (SATS-V0-775)

A declared input list is a promise. Xcode uses it to skip a phase that is up to date, but a script
may still read any file. With `ENABLE_USER_SCRIPT_SANDBOXING` Xcode denies the script the content of
every undeclared file below the project directory, so the promise is kept. Without the setting the
project vouches for the phase in a declaration instead (D4).

The setting has to be literally `YES` in each configuration. An `.xcconfig` file or a conditional
value can turn it off, and the plugin does not evaluate either.

### D2: the sandbox alone is not enough (SATS-V0-775)

The profile that Xcode writes denies reading a file. A probe with the same rules on macOS showed
that a script still runs an undeclared program of the repository and still sees the size of an
undeclared file. It also may list the project directory and the directories above an input. So:

- no text the script can read, which is the script and its inputs, may name another file of the
  tree. The match is loose on purpose: a word that equals the last part of a file's path counts;
- a file that appears in, or goes from, a directory above an input bears.

A name the script computes, and a new entry in the project directory itself, are not covered. The
spec lists both as known unknowns.

### D3: the phase is a unit that its target imports (SATS-V0-775)

The unit names the reads as path tokens and holds the entry. A change to a read reaches the unit,
then the phase's target and every test that depends on it, and the entry bears. A change that
touches no read reaches none of them. This is how a declared unmapped directory works too.

### D4: a declaration vouches for one text of one phase (SATS-V0-776, SATS-V0-777)

```json
{
  "profile": "corvint-swift-run-script-phases/0",
  "phases": [
    {
      "project": "App.xcodeproj",
      "target": "App",
      "phase": "Stamp build identity",
      "sha256": "<digest of the phase object's text>",
      "reads": ["script/stamp.sh"],
      "reason": "The script writes the commit into the built Info.plist."
    }
  ]
}
```

A person read the phase once. The digest says which text that was, so an edited phase needs another
look. The refusal states the present digest, so nobody has to compute it. The object's raw text is
hashed because its fields have no canonical form here.

`reads` may be empty. A phase that only copies a build product reads no repository file, and the
targets that build the product reach the phase's target through their own edges, or belong in
`reads` when they do not.

The declaration is a separate file from the one for unmapped directories. That file's profile is
closed, and a defect in one of the two should not refuse the other.

### D5: a defect refuses the whole declaration (SATS-V0-777)

This is the rule of the unmapped directories, for the same reason: one rule, and the plan the
project had before. The plugin also refuses reads that leave out a file the phase itself names. That
finds a forgotten file, but proves nothing about a script that calls another one.

### D6: the names in the entry are cleaned (SATS-V0-774)

The entry's fields are separated by `:` and a third field with a `/` reads as a path. A target or
phase may hold either character, so they become `_`.

## Failure modes

- A phase with no proof and no declaration: its entry for the whole plugin, as before.
- A defect in the declaration: the entries as before, and
  `swift:run-script-declaration-refused:<defect>`.
- A changed project file or declaration: a resolution input, so every Swift entry bears.

## Acceptance evidence

Fixture tests run the Swift and C-family plugins through the graph and `Select`. The measurement of
the ticket's fourth criterion ran on an export of the application checkout.

## Rollback

Delete the declaration, or raise every entry for the whole plugin in `linkRunScriptPhases`.

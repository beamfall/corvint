# Change proposal: a project declares what its unmapped Swift directories read

Change name: `swift-unmapped-sources`
Ticket: V1-5804 (P1): "Declare what unmapped Swift source directories read, so
`swift:unmapped-source` stops forcing the whole Swift suite."
Owning capability spec: `docs/specs/swift-affected-test-understanding-v0.md`, prefix `SATS-V0`
Requirement IDs this change adds: SATS-V0-772 and SATS-V0-773
Requirement IDs this change modifies: SATS-V0-764, whose unmapped-source sentence gains a pointer to
the declaration it already allows for
Owner answers this change implements: owner answer 2026-12-22, which accepted SATS-V0-772 and
SATS-V0-773; the ticket's acceptance criteria were the input
Intent status: accepted 2026-12-22 by the owner (written 2026-12-22)
Delivery status: experimental (tasks 2.1 and 2.2; the measurement of task 3.1 is open)
Written before dispatch: yes. The proposal and requirement text were committed before the code.

This change follows the G14 layout: `proposal.md` (this file), `design.md`, `tasks.md` and
`specs/swift-unmapped-sources/spec.md`.

## Why

A `.swift` file outside every SwiftPM and Xcode target raises `swift:unmapped-source` for the whole
plugin, so every plan that touches Swift is `UNKNOWN` and runs the whole declared Swift suite. On
the application checkout of the ticket, 25 files below `Preview/UnifiedMac/` cause this. A one-line
change to one small library ran 3,800 tests in 215.4 s, where its own test target takes 15.2 s for
35 tests (`docs/build-log/2026-12-20-swift-target-selection.md`).

## What exists today

- `SATS-V0-764` keeps the entry plugin-wide on purpose: a preview script copies module sources next
  to its own files and compiles them as one module, so 15 of the 25 files read other modules without
  importing them. It says only a project-owned declaration can narrow it. No such declaration
  exists.
- A plugin already reads project-owned declarations below `.corvint/`
  (`internal/liveverify/affected/typescript/path_declarations.go`).
- A change below `.corvint/` already makes the plan run everything.

## What Changes

1. The Swift plugin reads `.corvint/swift-unmapped-sources.json`. Each entry names one directory,
   the modules its unmapped sources read, the command that checks it and a reason (SATS-V0-772).
2. An accepted entry replaces the plugin-wide unknown, for the files below that directory only, by
   an entry that bears when a plan reaches one of the named modules (SATS-V0-773).
3. Every file no accepted entry covers, and every defect in the declaration, keeps
   `swift:unmapped-source` for the whole plugin.

## Impact

- `internal/liveverify/affected/swift/`: one new reader, one call in `UnitsSource`, one more
  resolution input. No other package, flag, output field or exit code changes.
- A repository without the declaration gets the same plan as before.

## Non-goals

- Running or checking the declared command.
- Entries for single files, patterns or the repository root.
- Deriving what a directory reads from its imports.
- Narrowing a change to a file inside a declared directory.

## Failure modes

- A malformed, oversized, unreadable or stale declaration, an unknown module, or a file that imports
  a repository module its entry does not list: the whole declaration is refused, the plugin-wide
  entry stays, and a second entry names the defect.
- An entry that omits a module a copied file reads without importing it: the plan can miss that
  check. The analysis cannot prove this case, so the spec lists it as a known unknown.

## Acceptance evidence

- Fixture tests for a change outside the declared reads, a change inside them, and every defect.
- A wall-clock measurement on the application checkout of the ticket. It is not part of this
  repository and stays an open task.

## Rollback

Delete `.corvint/swift-unmapped-sources.json`: the plugin-wide entry returns. To remove the feature,
drop the call in `UnitsSource`.

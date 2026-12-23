# Change proposal: a run-script phase bears only on what it reads

Change name: `swift-run-script-phases`
Ticket: V1-5841 (P1): "Swift: a run-script build phase on a test host keeps the whole Swift suite
selected, and the unknown does not name its target."
Owning capability spec: `docs/specs/swift-affected-test-understanding-v0.md`, prefix `SATS-V0`
Requirement IDs this change adds: SATS-V0-774, SATS-V0-775, SATS-V0-776, SATS-V0-777 and
SATS-V0-778
Requirement IDs this change modifies: none. SATS-V0-778 proposes to amend the run-script sentence
of accepted SATS-V0-764; that text stands unchanged until the owner decides
Owner answers this change implements: none yet; the ticket's acceptance criteria are the input
Intent status: proposed (written 2026-12-22; only the owner can accept it)
Delivery status: experimental (tasks 1.1 to 2.3; the measurement of task 3.1 is open)
Written before dispatch: no. The requirement text was written with the code and lands with it.

This change follows the G14 layout: `proposal.md` (this file), `design.md`, `tasks.md` and
`specs/swift-run-script-phases/spec.md`.

## Why

A run-script build phase on a test target, or on a target another one depends on, raises
`swift:dynamic-test-discovery` for the whole plugin. Every plan that touches Swift is then `UNKNOWN`
and runs the whole Swift suite, and the entry does not say which phase to look at.

## What exists today

- `SATS-V0-764` keeps the entry plugin-wide on purpose: a script may read any file, so a change it
  reads may reach no selected target.
- `SATS-V0-772` lets a project declare what its unmapped Swift directories read. Nothing similar
  exists for a phase.

## What Changes

1. The entry names the target and the phase (SATS-V0-774).
2. A phase whose project file proves its reads bears only on them. The proof needs Xcode's script
   sandbox (SATS-V0-775).
3. A project can declare the reads of any other phase in `.corvint/swift-run-script-phases.json`,
   pinned to the phase's text (SATS-V0-776), and a defect refuses the whole file (SATS-V0-777).

## Impact

- `internal/liveverify/affected/swift/`: two new files, one call in `UnitsSource`, one more
  resolution input. No other package, flag, output field or exit code changes.
- The entry's text changes for every project with such a phase. Its first two fields do not.
- A project with neither a proven phase nor a declaration gets the same selection as before.

## Non-goals

- Reading what a script does, and running it.
- External build system targets, build rules and scheme actions.
- Proofs through `.xcconfig` files or for a project below the repository root.
- Comparing the names in a script without regard to case (a known limit of SATS-V0-775).

## Failure modes

- A phase that misses one part of the proof keeps the whole Swift suite.
- A malformed, oversized, unreadable or stale declaration keeps the whole Swift suite and names the
  defect in a second entry.
- A read that the project left out of its declaration, and that the phase does not name, is not
  detected.

## Acceptance evidence

- Fixture tests for the names, for each missing part of the proof, for a change inside and outside
  the reads, and for each defect.
- A wall-clock measurement on the application checkout of the ticket, in
  `docs/build-log/2026-12-22-swift-run-script-phases.md`.

## Rollback

Delete `.corvint/swift-run-script-phases.json` to drop a declaration. To remove the feature, raise
every phase's entry for the whole plugin in `linkRunScriptPhases`.

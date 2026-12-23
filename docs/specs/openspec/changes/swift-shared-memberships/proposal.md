# Change proposal: a file belongs to every Swift target that compiles it

Change name: `swift-shared-memberships`
Ticket: V1-5845 (P1): "affected (Swift): a source file in several targets keeps the whole Swift
suite selected."
Owning capability spec: `docs/specs/swift-affected-test-understanding-v0.md`, prefix `SATS-V0`
Requirement IDs this change adds: SATS-V0-790, SATS-V0-791, SATS-V0-792, SATS-V0-793, SATS-V0-794,
SATS-V0-795, SATS-V0-796 and SATS-V0-797
Requirement IDs this change modifies: SATS-V0-765 (proposed), whose sentence on overlapping
membership points to them, and SATS-V0-774 (proposed), which now says what a dependency is.
SATS-V0-797 proposes to amend the sentences of SATS-V0-764 and
SATS-V0-009; their text stands unchanged until the owner decides
Owner answers this change implements: none yet; the ticket's acceptance criteria are the input
Intent status: proposed (written 2026-12-22; only the owner can accept it)
Delivery status: experimental
Written before dispatch: no. The requirement text was written with the code and lands with it.

This change follows the G14 layout: `proposal.md` (this file), `design.md`, `tasks.md` and
`specs/swift-shared-memberships/spec.md`.

## Why

A project that builds one source tree as a SwiftPM package and as Xcode targets compiles most files
more than once. The graph allowed one owner for a path, so the plugin kept the first target and
raised `swift:overlapping-target-membership`. Every change to such a file ran the whole Swift suite.

## What exists today

- `Graph` refuses a path two units declare, with a duplicate owner error.
- `SATS-V0-764` puts the overlap entry on every target that compiles the file.

## What Changes

1. A plugin can declare that several of its units may own one path (SATS-V0-790).
2. Selection, witnesses and application flows start from every owner (SATS-V0-791).
3. Each Swift target owns the files it compiles, and a proven membership raises nothing
   (SATS-V0-792).
4. A membership that is not proven keeps the whole suite, and its entry names the file, the reason
   and the targets (SATS-V0-793).
5. A symbolic link gives its target the files it leads to, or keeps the whole suite (SATS-V0-794).
6. A Swift file that an Xcode target copies reaches the target, or keeps the whole suite when a link
   hides it (SATS-V0-795).
7. An import reaches each Xcode target that may make the module, by any name the project files give
   it. An import that may mean a target whose name they leave open keeps the plan unknown
   (SATS-V0-796).

Items 5 to 7 are part of this change because the old overlap entry hid each loss: it kept the whole
suite selected for files that the plugin never attributed.

## Impact

- `internal/liveverify/affected/`, its `swift` and `affectedcheck` packages, and
  `internal/appflows/`. No flag, output field or exit code changes.
- A project with shared files gets narrower plans. The text of an entry that stays is longer; its
  first two fields do not change.
- No other language plugin declares shared memberships, so their selection is the same as before.

## Non-goals

- Ownership of one path by units of two plugins.
- Evaluating a platform filter, a source setting or an included `.xcconfig` file.

## Failure modes

- One source setting on a single target makes every shared file of that project unproven.
- A count over a limit keeps the whole suite.
- A link that the plugin cannot place keeps the whole suite.
- One C-family file, header or build rule that is not read leaves unknown each plan that reaches a
  target that reads it, and that target is reached from every Xcode target.
- One Xcode target with an open module name leaves each plan unknown that reaches an Xcode target
  with an import no known target answers, such as one of a system framework.

## Acceptance evidence

- Fixture tests for each rule and each reason, a fault check that breaks each rule once, and probes
  on the application checkout of the ticket, in
  `docs/build-log/2026-12-22-swift-shared-memberships.md`.

## Rollback

Remove `SharedMemberships` from the Swift plugin, keep the first target's membership in
`shareMemberships`, and raise the entry for every shared file.

# 2026-12-22: Run-script phases and the Swift selection

Ticket V1-5841, `SATS-V0-774` to `SATS-V0-777`. The change is
`docs/specs/openspec/changes/swift-run-script-phases`.

A fixture project whose test target has a run-script phase reproduced the report: a change to an
independent target bore the plugin-wide `swift:dynamic-test-discovery`, which named neither the
target nor the phase.

## Decisions

- The entry is `swift:dynamic-test-discovery:<target>:<phase>`. The first two fields stay, so a
  reader of the old text still finds it.
- A declared input list narrows only with `ENABLE_USER_SCRIPT_SANDBOXING` on. Without it Xcode does
  not check the list. A project that leaves the setting off can declare the phase instead, in the
  way V1-5804 lets it declare an unmapped directory.
- The declaration needs no sandbox. It is the project's own claim, pinned to the phase's text by a
  digest, and a reviewer sees its reason.
- The declaration has its own file. The profile of `swift-unmapped-sources.json` is closed, and a
  defect in one file should not refuse the other.
- A phase becomes a unit that its target imports. The graph then decides when the entry bears, so
  the selection code did not change.
- An `.xcconfig` file, a build variable other than the two source ones, a project below the root and
  an external build system target are never proven. Each of them only widens.

## What the script sandbox lets through

Xcode writes a sandbox profile for each script. A profile with the same rules, run with
`sandbox-exec` on macOS, gave:

| Access from the script | Result |
|---|---|
| read an undeclared file, or run an undeclared shell script | denied |
| run an undeclared program of the repository | allowed |
| see that an undeclared file exists, and its size | allowed |
| list the project directory, or a directory above an input or output | allowed |

So the setting is no complete proof. The plugin also requires that neither the script nor an input
names another file of the tree, and a file added to or deleted from a directory above an input
bears. Two gaps stay and the spec lists them: a name the script computes, and a new entry in the
project directory itself. The experiment used a copy of the rules, not a build in Xcode.

## Measurement on the application checkout (open)

The probes ran on a scratch export of the application checkout at 2e350d5f, on macOS arm64. Both
declarations stood in a scratch commit: the one for the preview directory, and one for the five
run-script phases that raise an entry. Three of the five run `script/stamp_app_build_identity.sh`
on every build, and two copy a file that is no source of the repository. None sets the sandbox.

One added line in `Sources/BeamfallWatchCore/WatchApprovalsModel.swift`, planned with
`corvint affected --base HEAD`, bears these Swift entries:

| Declaration of the phases | Swift entries |
|---|---|
| absent | five `swift:dynamic-test-discovery:<target>:<phase>`, `swift:overlapping-target-membership` |
| names a phase that raises no entry | the same six, and the refusal with the entry's position |
| the five phases | `swift:overlapping-target-membership` |

So the phases no longer keep the whole Swift suite, but this change still runs it. The same probe in
one file of each target of the package, with both declarations, gave:

- Each of the 23 source targets probed still bears an entry that adds the whole Swift suite.
  `swift:overlapping-target-membership` bears for 21, because the Xcode project compiles the same
  files. The other two, `BeamfallListenerCore` and `BeamfallListener`, bear the preview directory,
  which copies them.
- A change to a file of four of the five test targets bears no Swift entry, and selects that test
  target alone. The fifth, `BeamfallKitTests`, bears the overlap.

| Run | Wall clock | Tests |
|---|---:|---:|
| Before: `swift test`, warm build after the probe edit | 283.1 s | 3,808 XCTest, 1 failure |
| After: `swift test --filter` for the selected target | not run | |

The host was busy, with a load average of 62 to 68, so a quiet host should need less. The failure is
`ManagerCapabilityParityTests`, which the entry of 2026-12-20 already lists as environmental. The
filtered run waits for a quiet host, so task 3.1 stays open.

The plan's `selectionVerdict` names the tier `full` for Swift in every one of these cases, also
where no entry bears. The planner gives that tier to every language outside Go and Gradle that no
contract runner runs, so the entries and the selected tests show the difference, not the tier.

2026-12-23: the owner accepted `SATS-V0-774` to `SATS-V0-778`, with the run-script sentence of `SATS-V0-764`.

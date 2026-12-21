# A bounded subtree that holds no Go is exact (V1-5793, AFP-V0-008)

Beamfall apple is a SwiftPM and Xcode repository with no Go. After one build its ignored `.build`
directory held 44,415 entries. The Go plugin admits every hidden directory (AZU-V0-005), so the
walk hit the 20,000-entry per-subtree bound of AFP-V0-008 and raised
`go:included-directory-walk-bounded`. That frontier falls outside the AFP-V0-028 allowlist, so
`corvint test` planned FULL for every change once the checkout was warm, while a cold checkout
narrowed. Moving `.build` aside restored the narrowed plan.

Two other fixes were rejected. Skipping ignored paths for Go is unsafe, because ignored
generated `.go` files are still compiled. Dropping the frontier for a language that has no
declared suite turns an unknown into a narrow plan.

The chosen fix proves absence instead. When the bounded walk observed no Go at all, one more
walk with the same admissions and no per-subtree bound claims any `*.go` or `go.mod` name, on a
regular file or a symlink, since Go compiles a symlinked source file and reads a symlinked `go.mod`. If it
completes and finds none, the empty view is exact. Any finding or failure keeps the frontier. The
walk stamps each directory it lists, so a cached graph misses when one changes. A repository with
any observed Go keeps the old behaviour; widening that is left for later.

On macOS arm64 the checkout was apple at `bafd407d`, with `.build` present and one appended
comment line in `Sources/BeamfallA11y/A11yID.swift`. Each binary ran
`corvint test --base HEAD --dry-run --summary`:

| Binary | Scope | Reason |
| --- | --- | --- |
| Installed `corvint` | FULL | `LANGUAGE_FRONTIER go:included-directory-walk-bounded` |
| This change | NARROWED (shell, swift) | none |

Against base `HEAD~1`, the installed binary's dry run took 4.38 s and this change's took 4.28 s.
With this change the frontier was gone there too; the plan stayed FULL because the diff changes `.corvint/`
declarations. These are single local samples. The two tests fail with the call disabled and pass with it.

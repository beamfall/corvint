# A bounded subtree beside observed Go can be exact (V1-5530, AFP-V0-008)

Beamfall Core planned FULL whenever one hidden, `build`, `dist` or `target` subtree of the working
tree held more than 20,000 entries, even when nothing in it was Go. V1-5793 proved such a subtree
exact only in a repository where the walk observed no Go at all, and left this case for later. A
range planned with `--head` reads the committed tree, so it never showed the bound.

The absence proof is now a completeness proof. When a subtree is bounded, one more walk with the
same admissions, exclusions and linked-checkout rule and no per-subtree bound claims every `*.go`
and `go.mod` name. If it completes and claims only files the bounded walk already observed, the
view is exact. A claimed name the bound hid keeps the frontier, so an unseen importer of a changed
package still forces the full plan. So do a symlinked Go name and a failed walk.

Two alternatives were rejected. Raising the bound only moves the threshold. Using the complete
walk's files as the unit set would index Go in generated trees, which is a larger change.

The linked-checkout rule applies only when the source has a context, as in the first walk.
Otherwise the proof could skip a checkout that the bounded walk had descended only in part.

On macOS arm64, Core was at `252fafca4` with 20,500 empty files under `.claude/scratch`. Each binary
ran `corvint test --base a04ba727c --dry-run --summary`:

| Tree | Before | After |
| --- | --- | --- |
| Filler only | FULL, 130 Go packages | NARROWED, 84 |
| Filler and a later `late.go` | not run | FULL, 130 |
| No filler | NARROWED, 84 | not run |

This does not touch the unbounded readers that V1-5530 is mainly about.

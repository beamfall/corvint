# A bounded subtree beside observed Go can be exact (V1-5822, AFP-V0-008)

Beamfall Core planned FULL whenever one hidden, `build`, `dist` or `target` subtree of the working
tree held more than 20,000 entries, even when nothing in it was Go. V1-5793 proved such a subtree
exact only in a repository where the walk observed no Go at all, and left this case for later. The
Core checkout on the WSL host held a `.gocache` directory of 51,125 entries, the likely cause of its
full plans.

A range planned with `--head` reads the committed tree, which has the same 20,000-entry bound. An
untracked cache is not in that tree, so it raises the bound only in working-tree plans. A committed
subtree over the bound raises it in both.

The absence proof is now a completeness proof. When a subtree is bounded, one more walk with the
same admissions, exclusions and linked-checkout rule and no per-subtree bound claims every `*.go`
and `go.mod` name. If it completes and claims only files the bounded walk already observed, the
view is exact. A claimed name the bound hid keeps the frontier, so an unseen importer of a changed
package still forces the full plan. So does a failed walk.

Once a subtree is bounded, a symlinked `.go` file or `go.mod` anywhere the walk reaches keeps the
plan full, not only one past the bound. The bounded walk drops links, so the proof always counts one
as unseen. This concerns working-tree plans: `--head` refuses a tree with any symlink other than the
root `CLAUDE.md` alias.

Only a `.go` file or `go.mod` has to have a path Corvint can name. Another file, such as
`build/zz/a\b.txt`, does not spoil the proof. A directory that cannot be read or named does.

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

The tests lower the bound through the package variable `IncludedDirectoryBound`, which no flag, file
or environment variable sets. One in-memory test runs at the shipped 20,000.

This does not touch the unbounded readers of V1-5530, which stays open.

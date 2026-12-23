# One reader decides about a confirmed miss

V1-5109 and V1-4692: repairs after a cold review of the selection policy and of `--observe`.

## The policy

`script/heavy.sh` decoded the policy with its own Perl rules, which accepted texts the planners
refuse, for example a numeric rate. It now asks `tools/selection-miss stated`, which uses the
planners' decoder. `internal/selectionpolicy/testdata/policies.tsv` holds the policy texts; the Go
test and `script/lane-scripts_test.sh` both run every row.

- The script looks from the repository root, so a nested module sees the policy too.
- The tool is built only when the working tree, HEAD or the manifest's base may hold a policy. A
  checkout without one pays three cheap reads. A tool that gives no answer refuses.
- A manifest states a miss by id and runner. The id alone also matched another runner's record.
- A compared commit that is absent here counted as one without a policy. It now blocks every
  runner. A repository without any commit still has none.
- `corvint affected` and `corvint test` already refuse an absent base, or run every test for it.
  They keep that answer and its text, which callers parse as one document. The block applies to
  readers that would otherwise narrow: the gate selector and `script/heavy.sh`. The notice of a
  block that only the policy causes is printed once a plan exists, never before a refusal.
- `affected --snapshot` pins its own commits, and the policy was read only at HEAD. It is now read
  at the pinned base and commit too, so a change that removes a record stays widened by it.
- A linked `.corvint` and a policy whose name differs only in case block every runner. Git lists
  neither under the expected name, so both were read as "no policy".
- `corvint watch` read the policy once, at its start. It now reads it before each plan and ends
  when Go is blocked. Ending matches the refusal at the start; a full run on each save does not.

## The replay evidence

- `go test` reports a binary that calls `os.Exit` as a failed or even a passed package, with no
  outcome for the tests that never ran. A unit now has an outcome only when every test the binary
  lists has one.
- Records are kept under a digest of everything that changes them: the merge, the corvint binary,
  the replay tool, the Go version and settings, and the host. A hand-removed directory is no longer
  part of the instructions.
- A lock refuses a second run in one output directory. Both runs edit the same clone.
- An interrupt ends the process group of each running test and writes no record for it.
- A test that already fails at the merge cannot kill a mutant. It is listed, and it keeps the
  receipt incomplete unless the plan selects its package.

The retained run of merge `4a9a49b0c` was checked against the new rule. Its 15 failed units at the
parent and 16 at the merge have an outcome for every test that `go test -list` gives, so no binary
stopped early and its result stands: no miss seen so far, receipt incomplete. Under the new rule
the failing tests of its unselected packages also keep the receipt incomplete.

Rollback: revert this change. Removing the policy file restores every plan without a revert.

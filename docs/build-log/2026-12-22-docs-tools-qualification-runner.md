# Docs tools qualification runner and its first trial (V1-5831, 2026-12-22)

## What was wrong

DTP-V1-004 asks for one frozen run over `corvint.docs_locate`, `corvint.docs_claims` and
`corvint.docs_find_related`. The rc.4 runner knew only `corvint.docs_search`. It checked neither a
claim's text against its lines nor a stated `records` or `empty` expectation.

## Decision

- The rc.4 runner is extended, not copied. Collection, the anchor verifier, the CLI and MCP
  comparison and the worktree snapshot are shared. The rc.4 failure texts, report schema, query
  count and tests are unchanged.
- The three tools get their own closed receipt. It holds only the members they return for the frozen
  questions. A member that a preview input or a supplied record brings, or a record shape the
  operation does not return, fails the run until its passages are verified too.
- Claim text is compared only with anchors that verified, so one bad passage gives one failure. One
  trailing newline is ignored on each side, and no other difference is.
- A repository that is not configured, or has a question missing, is `NOT_RUN`. A failure outranks it.
- The report is created only at an absolute path that does not exist and is outside this checkout
  and outside every repository under test, links resolved.
- `tools/rcf-currency` checks both pins with the same rules, each with its own variable, and prints
  every refusal. A run of one never stands in for the other. A missing second pin fails the gate, as
  a missing first one does (RCF-V1-013), so a release candidate is held until task 4.4 pins a run or
  the owner withdraws the second check.

## Evidence

This was a trial of the runner. It is not the binding run of task 4.4, it records no pin, and it
did not pass. The configuration and the report were throwaway files outside every checkout.
linux/amd64, query set `3c2044eb9559e7f30d2f0b2a1580f33db9ab8f9d1eefad2443ef8d29d0dcac64`,
checkouts and corpora made by `TestRCFV1008Prepare`:

| Repository | Verdict | Queries passed | Passages verified | Unverified |
|---|---|---|---|---|
| corvint | PASS | 15 of 15 | 175 | 0 |
| beamfall | PASS | 15 of 15 | 177 | 0 |
| vue | FAIL | 11 of 15 | 254 | 0 |

No surface differed, no claim text differed from its lines and no checkout changed. The four
failures are `vue-11` to `vue-14`, each "the answer holds 0 records, want records". They ask
`docs_find_related` for the relations of TypeScript files that do import other files. A native
corpus takes `imports` relations only from Go files, so the vue corpus holds no relation at all.
The questions stay as they are: DTP-V1-003 asks for four `records` questions for each tool in each
repository, and the answer a reader needs is missing.

Three ways are open to the owner: take `docs_find_related` out of the promotion, amend the
expectation of DTP-V1-003 for a repository with no Go source and freeze a new set, or add TypeScript
import relations to the native corpus first.

# Zero-unknown replay

`script/affected-zero-unknown-replay.sh --help` documents the flags. Build the candidate and
baseline binaries through `script/heavy.sh`, then pass their absolute paths with `--corvint` and
`--baseline`. `--out` must name a private directory outside the repository. The report retains
binary/list digests, exact historical revisions, plans and before/after deltas. It adds later
first-parent merges through `--through` (default `origin/main`); it never changes a historical
snapshot's declarations. When that history was rewritten, the later merges follow the one merge
with the same tree and first-parent tree as the first frozen merge; the report names it as
`anchor`. `--part I/N` replays one slice of the list for hosts with a time limit. A part is never
accepted. `planned` is the number of merges a run set out to replay, so a report with fewer rows was
cut off. A run first removes the `report.json` an earlier run left in `--out`. Exit 1 and
`accepted: false` mean qualification is incomplete or unsafe.

`--safety DIR` reads `DIR/<full-merge-sha>.json`. Each document uses this shape:

```json
{
  "format": 3,
  "merge": "FULL_MERGE_SHA",
  "parent": "FULL_FIRST_PARENT_SHA",
  "parentSuite": {
    "revision": "FULL_FIRST_PARENT_SHA",
    "inventory": ["go:example.test/pkg"],
    "complete": true,
    "results": [{"unit":"go:example.test/pkg","test":"TestExample","outcome":"pass"}]
  },
  "mergeSuite": {
    "revision": "FULL_MERGE_SHA",
    "inventory": ["go:example.test/pkg"],
    "complete": true,
    "results": [{"unit":"go:example.test/pkg","test":"TestExample","outcome":"pass"}]
  },
  "mutationComplete": true,
  "mutants": [{"id":"changed-line-mutant-1","side":"merge","path":"pkg/pkg.go","line":12,
    "killedBy":[{"unit":"go:example.test/pkg","test":"TestExample"}]}]
}
```

A receipt of another `format`, or without one, is refused: run the merge again.

Inventories are sorted unit IDs and must match all eligible units (selected plus excluded) at
that exact revision. Every inventory unit needs results. Outcomes are `pass`, `fail` or `skip`;
unit/test pairs are unique. A parent test absent from the merge outcomes keeps safety
`NOT_PRODUCED`, including a missing test within an otherwise observed unit. Mutant IDs are unique; `side` is `parent` or `merge`; its line must
belong to a zero-context diff hunk on that side. Killers must occur in the merge suite inventory
and results. Every differing/new outcome and every killer must be selected. The tool's mutation
fixture deliberately removes such a selection and requires `UNSAFE_DROP` from this same checker.

## Producing a receipt

`--observe FULL_SHA` runs the suites and mutants of one listed merge and writes
`OUT/safety/FULL_SHA.json`, which `--safety OUT/safety` reads. `--budget 5m` starts no further test
unit after five minutes. Repeat the same command to continue; finished units are kept under
`OUT/observe`. Units already running are allowed to end, so allow for the longest one. The last line
prints the projected time for this merge and for the whole list. It counts the mutants of the other
merges first, within the budget, and names how many merges it has counted; repeat the command until
that is the whole list.

Records are reused only for the same merge, corvint binary, replay tool, Go version and settings,
and host. After a change to any of them the command starts again beside the old records. One run
at a time may use an `--out` directory; a second one refuses. Ctrl-C and SIGTERM end the running
builds and test binaries, and nothing is recorded for them. Records of another format, or
without one, are ignored: they do not say why a build failed.

`FULL_SHA.observation.json` beside the receipt lists what the receipt does not cover: units without
a test outcome, units of other languages, changed files without mutation operators and mutants that
do not compile. It also lists the tests that fail or are skipped at the merge without a mutant,
because no mutant can be judged by them. A mutant counts as one that does not compile only when the
compiler provably refused its package: every message stands under Go's `# import/path` header for
that package, and one is about the mutated file, below its imports. Any other failed build lists the
mutant under `unresolvedMutants`, and the next run builds it again. A package that Go could not load
is one such failure. So is a mutant that only leaves an import unused, and that one stays unresolved
in every run. Any of the first three, an unresolved mutant or a failing test in a package the plan
does not select, keeps the receipt incomplete. Its `missesSoFar` covers only units observed at both
revisions. An empty list there is not a safety result.

Do not replace Go or its module cache during a run. When a dependency still loads but some of its
files are missing or cut short, the compiler reports a true `undefined` name in the mutated file.
The command cannot tell that from a mutant that does not compile, so it drops the mutant and can
hide a miss.

A unit that fails has an outcome only when each of its tests has one. A binary that stops early,
through `os.Exit`, a panic or the time limit, leaves its unit without one.

Each unit runs as `go test -json -count=1 -vet=off PACKAGE`, four at a time, in one clone. A mutant
is an uncommitted edit in that clone, so a test that requires a clean checkout counts as a killer.
That can report a miss that is none.

## Who owns completeness

The external runner owns the completeness statements. This comparator checks bindings and
selection inclusion; it cannot authenticate full-suite execution or establish mutation adequacy.
Keep the original runner artifacts with these receipts. Missing receipts remain `NOT_PRODUCED`.
The example is documentation, never qualification evidence. No historical receipt is supplied by
this repository.

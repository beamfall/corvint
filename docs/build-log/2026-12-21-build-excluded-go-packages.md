# corvint test: a package build constraints exclude no longer ends the run (V1-5802)

## What was wrong

The Go index plans every directory that holds a Go file, and `corvint test` requires
`go list ./...` to list exactly that universe before any Go unit runs. `go list ./...` omits a
package whose every file a build constraint excludes, so one `//go:build ignore` generator or
one package behind an undeclared tag ended the run `INCOMPLETE` with `0 unplanned [],
1 unlisted [...]` and no test ran. The declared Go suite shares the check.

## Decision

`STR-V0-5802`. The check stays exact. For a planned package the listing lacks, discovery asks
the same `go`, with the environment and build flags of the tests, through `go list -e -json`, and
accepts only its own report that build constraints exclude every Go file of a package of the root
module. A deleted, emptied, moved or broken package gets another answer and still refuses, as
does any answer that cannot be read. The excluded package is never passed to `go test`, which
would fail its setup; it is recorded `EXCLUDED`, counted apart from the passes, and named on
stderr, in the receipt and by `verify-shards`, which also reads the packages a receipt lists
without an outcome (outside the selected units, or under the declared Go suite).

A run whose every selected Go unit is excluded is `INCOMPLETE`, not `PASS`: a mistyped tag on the
only package, or a failing test behind an undeclared one, would otherwise pass untested. Another
language's passing tests do not change that. The rule is about the run, not the shard, so a shard
that happens to hold only excluded packages does not refuse a run whose other shards test Go.

The base listing now also gets the build flags of the tests (`-tags`, `-race`), because a
package a declared tag enables is otherwise unlisted too.

Leaving such packages out of the plan was rejected: the planner does not run the toolchain, so it
would decide the exclusion from source text and could drop a package the tests do build.

## Evidence

- Before the fix `TestSTRV05802*` failed in both packages; the CLI test reported the ticket's
  symptom, `INCOMPLETE go: go list ./... differs from the planned Go universe: 0 unplanned [],
  1 unlisted [example.test/r/gen]`, exit 3. They pass with it.
- `TestSTRV05802OtherDifferencesStillRefuse` covers deleted, emptied, underscore-only, moved,
  unplanned, broken and hidden deleted packages and an unknown build flag.
- Review found the untested `PASS` and the packages `verify-shards` left out.
  `TestSTRV05802OnlyExcludedUnits`, `TestSTRV05802OnlyExcludedUnitsPerShard` and three CLI tests
  reproduced both before the second change and pass with it.

## Consequence

`corvint-test-run/0` gains the outcome value `EXCLUDED`, and `verify-shards` an `excluded` member
only when it is not empty. An older `verify-shards` reports `FAIL` for a receipt that holds the
new outcome. A package built only under a tag stays untested until `goFlags` declares the tag, and
a change to only such packages ends `INCOMPLETE` and needs the full gate when they have test files.
One without test files, such as a lone `//go:build ignore` generator, selects no unit, so a change
to only that package still passes with `no execution unit selected`.

Rollback: revert this change; the refusal returns.

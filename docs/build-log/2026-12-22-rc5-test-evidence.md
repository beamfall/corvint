# RC5 test evidence

V1-5705 tightens the retained fixture reader at its two producer boundaries. A passing
Playwright observation needs attempts. A known build needs its digest at start and publish.
An unknown build may still have an empty digest.

V1-5536 preserves the Vitest receipt's existing missing-duration marker for older readers.
A nonnumeric value also carries the optional invalid marker. The session receipt keeps the
test outcome, reports the duration as unmeasured and lists the affected unit under
`durationInvalid` (PTD-V1-003 and PTD-V1-007).

V1-5807 uses the existing file tier for a selected SwiftPM target, consistent with the
module-level Gradle selection. The effect summary uses the placement rules for a valid
target. A whole package, full suite or mixed selection keeps the full tier (STR-V0-8708).

V1-5535 reads a Go import path as a package directory only from a commit's own tree and root
`go.mod` (CTI-V1-012). Receipts resolve at their commit and links at the evaluated one. The
store keeps the bytes it was given. A run whose module cannot be established joins nothing,
and it withdraws an older pass of any test it may name.

Decisions taken for V1-5535:

- The report of legacy link keys is in `flows docs --check` and `flows status`. The
  `internal/flowdocs` checker reads generated bindings and has no intents or links as input.
- A legacy key is reported and never fails the check, so an existing check keeps its status.
- `corvint test-evidence` joins a queried test to stored runs through the same code as the flows
  reports, so a stored Go unit whose commit is not in the repository no longer answers a query by
  its text.
- A run of a nested, vendored or absent package withdraws an older pass of a directory it may name,
  and always one of the root package. It never removes a failure: the first text of CTI-V1-012
  required that, and a passing run of a package nobody can place then hid a real failure. A unit of
  another module withdraws nothing. The order of the rows inside one run changes none of this.
- The run evidence reader maps every unit form `testid.FromUnit` knows, not only Go ones, so a
  newer Vitest, Jest, Playwright, RSpec or Minitest failure without `testId` is not hidden either.
  A link or query that spells such a unit keeps joining it.
- A go.mod may give its path alone in a `module ( ... )` block. `corvint test` still stamps no
  `testId` for such a module.
- A key with no dot in its first element, outside the root module, is read as the canonical ID of
  a removed package and is not reported.

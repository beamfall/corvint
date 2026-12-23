# Vitest, Jest, RSpec and Minitest adapters for the fault harness

Date: 2026-12-23. Ticket: V1-5827.

`tools/fault-harness` refused every runner but Go and pytest with `runner-adapter-missing`, so a
held-out repository of another family could give no evidence. Four more adapters exist now
(FIH-V1-008). Playwright is still refused.

## Decisions

- **The unit is the string the plan prints.** `typescript:<runner>:<file>`, `ruby:rspec:<stem>`,
  `ruby:minitest:<stem>` and `ruby:rails-test:<stem>`. `testid.FromUnit` maps a unit to its file.
  A unit of another runner, and a path holding `#`, are refused.
- **No new report parser.** Vitest and Jest use the runner contract's parser, RSpec and Minitest the
  strict `dynamic.RubySelectionReport`. The contract's RSpec parser gives file outcomes only and its
  Minitest parser is not implemented.
- **The contract's Jest and Vitest parser does not compare the report's test count.** The adapter
  does, so a report that lost tests is an error.
- **Vitest and Jest may run more than the selection.** The contract runs whole Vitest files, and gives
  Jest a name pattern only when it can prove the pattern. The adapter drops what was not selected, so
  a neighbour's failure is never counted as a kill. `sessiontest.JestSetup` is exported to supply the
  proof's input.
- **An RSpec test is named by its position, `[1:2]`.** RSpec takes that as an argument, so no
  description needs quoting and two examples with one description stay apart. A fault never edits a
  spec file, so positions hold between the baseline and the faulted run.
- **`--no-fail-fast` is always passed to RSpec, and a dry run is refused.** Either project option
  would hide failures.
- **Minitest runs one process per file.** Its report names a class and a method but no file.
- **Minitest names are selected by a staged Ruby file, not `-n`.** Names travel as JSON and are
  escaped by Ruby, so no name reaches a command line. It sets the option Minitest 5 reads and the one
  Minitest 6 reads.
- **Minitest's whole suite is the planner's own list of Minitest files**, because Minitest has no
  suite file. A fixture named like a test may not load, which is an error, so `--minitest-scope`
  leaves it out. A plan that selects a file outside the scope gets no outcome and a line on stderr.
- **Dependent units are every test file**, the superset pytest already uses.
- **The npx defaults carry `--no-install`**, so a tree without the runner fails instead of fetching one.

## Not covered

- `run.go` keeps only plan units that start with `<runner>:`. Plans print `typescript:vitest:` and
  the like, so a plan's units reach none of these adapters until that filter changes.
- The JavaScript planner names a unit `typescript:unknown:<file>` when it cannot tell the runner. The
  adapters refuse such a unit.
- Minitest 6 was not run.

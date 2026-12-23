# Vitest, Jest, RSpec and Minitest adapters for the fault harness

Date: 2026-12-23. Ticket: V1-5827.

`tools/fault-harness` refused every runner but Go and pytest with `runner-adapter-missing`, so a
held-out repository of another family could give no evidence. Four more adapters exist now
(FIH-V1-008). Playwright is still refused.

## Decisions

- **The unit is the canonical file ID, `<runner>:<file>`.** `planEntries` turns the plan's own units
  (`typescript:<runner>:<file>`, `ruby:rspec:<stem>`, `ruby:minitest:<stem>`, `ruby:rails-test:<stem>`)
  into these, so an adapter must report the same string or every kill reads as a miss. The adapters
  first used the plan's own strings; one test now follows a unit from the planner plugin through
  `planEntries` to the adapter. Any other unit, and a path holding `#`, are refused.
- **A file whose runner the planner does not know stops the case.** `typescript:unknown:<file>` in a
  bounded plan was already an error; it now names every such file. A plan can also omit the file, or
  be unbounded, so the harness compares the planner's own listing of the tree with the tests that ran.
  An unknown file the measured runner did not run belongs to another runner and is no error.
- **A runner's version is asked only by a command that cannot fetch it.** `bundle exec` can install
  gems and plain `npx` can download, so neither has a default. `rspec --version` prints the versions
  of its parts, so a match could come from the wrong part. These need `--observe`, and the refusal
  says so.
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

- Jest and RSpec were run only as fake runners with hand-written reports; neither is on the test host.
- Minitest 6 and a real Rails application were not run.

## End-to-end check

`fault-harness run` on two throwaway repositories, each with two source files and a test file for
each, one changed-line fault (`+` to `-`), real `corvint affected` plans. Vitest 2.1.9 and
Minitest 5.20.0 (Ruby 3.3.14) both gave a `NARROWED` plan of one unit out of two, one confirmed kill
and no miss.

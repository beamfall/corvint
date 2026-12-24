# 2026-12-23: command-report baseline and over-selection

Tickets V1-5828 and V1-5829. Both stay open. This follows the 2026-12-23 amendment of NMS-V1-002 and
NMS-V1-010.

- The suite list is the test inventory of `corvint inventory refresh --runner`, taken in the clone
  after the full run. The run's own manifest cannot give it: a declared full run records one unit for
  the whole command. Only files that hold a listed test count, because the inventory also names
  candidate files without tests.
- The refresh runs after the full run and outside its timing. A lister may need what the run
  installed. It accepts a clone with untracked files, so the report does not stop it.
- A report path that exists before the full run does not stop the run. The run still counts for the
  narrowing rate and the agreement figure, and only its report is refused.
- `replay.sh` adds the report path to the clone's `info/exclude`. A trial with the real `corvint test`
  and Vitest ended every full run as incomplete, "source drift after the last adapter launch",
  because the new report was an untracked file.
- A suite file the report does not name makes the PR `NOT_MEASURED`. The requirement asks for exactly
  the runner's suite. A smaller full sum would raise the ratio, and nothing would show it.
- The report is bound through the manifest's SHA-256, the head commit and the clone's path. An
  absolute file name is accepted only below that path.
- A PR that ran in full counts as 100 percent and needs no report.
- A test without a time is refused, also when it was skipped. Vitest writes no time for a skipped
  test, so a suite with one cannot be measured this way. Counting it as 0 ms needs a decision.
- Playwright, RSpec and Minitest have no accepted report format, so their bar entries can only say
  `test-durations`. They are PUBLISH-ONLY runners.
- `replay` lost its over-selection field. NMS-V1-010 takes that figure from the fault-injection set,
  and no command computes it yet.

Reports of Vitest 4.1.12 and pytest 8.4.2, written by the installed tools, are in
`tools/narrowing-measure/testdata`. No Jest was installed, so its format is tested on a written
sample only.

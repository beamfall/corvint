# The fault harness refuses a run that lost part of its outcomes

Date: 2026-12-23. Ticket: V1-5827. Follows
[the runner adapters](2026-12-23-fault-harness-runner-adapters.md).

A review of the adapters found ways in which a miss could read as a pass: a runner that stops at the
first failure, a file that does not load beside files that do, a test unknown at the pin, a file the
planner does not list, and a version asked in a directory where the suite never runs.

## Decisions

- **A faulted run that lost outcomes is an error, not a dropped case.** Dropping needs a tree in which
  nothing reports. When some tests report and others are lost, the lost ones could hold the miss.
- **Early stops are turned off, and absence is checked as well.** The options cover the settings known
  today (`--bail=0`, `--maxfail=0`, `--continue-on-collection-errors`). The check covers the rest: a test
  that passes without the fault and has no result in a whole faulted run stops the case.
- **A baseline at the pin cannot tell a lost test from one the PR removed.** One whole run of the clean
  head, made once per case and only when a test is absent, tells them apart.
- **A test not proven at the pin needs three clean runs of the head.** Without them the case is an error.
  The strict reading costs something: a test that always fails stops each case it fails in, so it must be
  declared with `--unrunnable`.
- **A clean run that breaks is an error.** It was read before as "no evidence", which dropped the kill.
- **Every RSpec load error is an error of the case.** RSpec runs no example when one file does not load, so
  the report cannot show whether the rest of the suite would have run.
- **Minitest refuses a test-like file the planner does not list.** `test/test_helper.rb` is such a file, so
  most projects need one `--minitest-scope '!PATH'`. The harness does not guess which files hold no tests.
- **Versions are asked in a clone of the pin.** `npx --no-install` and `python -m` answer from the current
  directory. Only stdout counts, since a warning on stderr can hold a version number.

## Limits

- A Go package that does not build or panics still drops the case beside packages that report, as
  FIH-V1-005 says.
- With a cost measure, a test the PR adds that disappears with the fault is not noticed under measure 2,
  nor under measure 1 when the fault has no other kill.
- Vitest and Jest: a file skipped as a whole that holds `todo` tests is refused, because its count cannot be
  matched.
- Versions are not asked again at each PR head; a changed lockfile is listed, as before.

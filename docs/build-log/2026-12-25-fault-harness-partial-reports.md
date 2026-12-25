# The fault harness keeps a miss beside a broken package or an early exit

Date: 2026-12-25. Tickets: V1-5857, V1-5858, V1-5859, V1-5860. Follows
[the lost-outcomes entry](2026-12-23-fault-harness-lost-outcomes.md) and replaces two of its limits.

## Decisions

- **Measure 2 makes one whole run of the clean head.** Its reruns never run the whole suite again, so the
  first faulted run is compared with that run, also when nothing failed. It is made once per head, so
  measure 2 now costs one whole run more per head that is not the pin, and three more when a test is
  absent: one run cannot tell a lost test from one whose name changes from run to run.
- **A Go package that breaks is an error only when it would hide a miss.** Faults often stop one package
  from building or make it panic. An error for each would make most verdicts `INVALID`, so the case is
  still dropped unless a test the plan does not select failed in a package that finished.
- **Any other exit status after a test reported is lost outcomes.** This covers pytest 2 and 3, and also a
  project's own failure status (`--failure-exit-code`, `testFailureExitCode`): the harness cannot tell it
  from a crash. Such a project needs the option removed for the measurement.
- **pytest reads every harness stop the way the other runners do**: output overflow and unproved cleanup.

## Review

An independent review confirmed the ticket cases and found six gaps. Five are fixed: the changing names
above, a report cut short beside exit 1, a `go` command killed after a package broke, a later faulted run
that breaks after an unselected failure, and a rerun read as a whole run. The sixth is the first limit.

## Limits

- A runner that dies before it writes its report (`os._exit`, a segmentation fault) shows no test, so the
  case is dropped, as V1-5859 asks for a run in which no test reported. A failure before it is not seen.
- Failures reported inside the Go package that itself broke are still not looked at.
- Under measure 1, a test the PR adds that disappears with the fault is not noticed when the fault has no
  other kill.

## Evidence

The pytest cases ran against pytest 9.1.1; the ticket names 8.4.2, which is `NOT_RUN`. Real RSpec, Jest and
Vitest runs are `NOT_RUN`; their reports are stubs. Unproved cleanup is injected, not provoked.

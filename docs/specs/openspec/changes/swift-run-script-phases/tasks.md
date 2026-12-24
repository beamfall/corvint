# Tasks: `swift-run-script-phases`

Each task names the requirement IDs it delivers and its proof. Tick tasks in order.

## Tasks

- [x] 1.1 Write this change and the requirement text in
      `docs/specs/swift-affected-test-understanding-v0.md` (proposed). Requirements: SATS-V0-774,
      SATS-V0-775, SATS-V0-776, SATS-V0-777. Proof:
      `make -s openspec-check spec-requirements-check`.
- [x] 2.1 Name the target and the phase in the entry. Requirements: SATS-V0-774. Proof:
      `go test ./internal/liveverify/affected/swift/ -run SATSV0774`.
- [x] 2.2 Prove a phase's reads from the project file. Requirements: SATS-V0-775. Proof:
      `go test ./internal/liveverify/affected/swift/ -run SATSV0775`.
- [x] 2.3 Read, check and apply the declaration. Requirements: SATS-V0-776, SATS-V0-777. Proof:
      `go test ./internal/liveverify/affected/swift/ -run 'SATSV077[67]'`.
- [x] 2.4 Owner accepts or amends the requirements. Requirements: all. Proof: the owner's recorded
      answer of 2026-12-23, in `docs/specs/openspec/acceptance-log.tsv`.
- [ ] 3.1 Measure a selected run against the whole suite on the ticket's application checkout.
      Requirements: SATS-V0-776. Proof: both wall-clock times and the plan, in
      `docs/build-log/2026-12-22-swift-run-script-phases.md`.

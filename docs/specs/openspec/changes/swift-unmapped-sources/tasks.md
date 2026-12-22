# Tasks: `swift-unmapped-sources`

Each task names the requirement IDs it delivers and its proof. Tick tasks in order.

## Tasks

- [x] 1.1 Write this change and the requirement text in
      `docs/specs/swift-affected-test-understanding-v0.md` (proposed). Requirements: SATS-V0-772,
      SATS-V0-773. Proof: `make -s openspec-check spec-requirements-check`.
- [x] 2.1 Read and validate the declaration in `internal/liveverify/affected/swift/`. Requirements:
      SATS-V0-772. Proof: `go test ./internal/liveverify/affected/swift/ -run SATSV0772`.
- [x] 2.2 Turn an accepted entry into a unit with a site entry, and keep the plugin-wide entry for
      every other unmapped file. Requirements: SATS-V0-773. Proof:
      `go test ./internal/liveverify/affected/swift/ -run SATSV0773`.
- [ ] 3.1 Measure a selected run against the whole suite on the ticket's application checkout with a
      declaration for `Preview/UnifiedMac/`. Requirements: SATS-V0-773. Proof: both wall-clock times
      and the plan, recorded on V1-5804.
- [ ] 3.2 Owner accepts or amends the requirements. Requirements: all. Proof: the owner's recorded
      answer.

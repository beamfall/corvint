# Tasks: `swift-shared-memberships`

Each task names the requirement IDs it delivers and its proof. Tick tasks in order.

## Tasks

- [x] 1.1 Write this change and the requirement text in
      `docs/specs/swift-affected-test-understanding-v0.md` (proposed). Requirements: SATS-V0-790,
      SATS-V0-791, SATS-V0-792, SATS-V0-793. Proof:
      `make -s openspec-check spec-requirements-check`.
- [x] 2.1 Let units of a declaring plugin own one path together, and start from every owner.
      Requirements: SATS-V0-790, SATS-V0-791. Proof:
      `go test ./internal/liveverify/affected/ ./internal/appflows/ -run 'SATSV079[01]'`.
- [x] 2.2 Give each Swift target the files it compiles. Requirements: SATS-V0-792. Proof:
      `go test ./internal/liveverify/affected/swift/ -run SATSV0792`.
- [x] 2.3 Keep the whole suite for a membership that is not proven, and name it. Requirements:
      SATS-V0-793. Proof: `go test ./internal/liveverify/affected/swift/ -run SATSV0793`.
- [x] 3.1 Repeat the probes of the ticket on the application checkout. Requirements: SATS-V0-792.
      Proof: the counts in `docs/build-log/2026-12-22-swift-shared-memberships.md`.
- [x] 4.1 Follow symbolic links, and keep the whole suite for one that is not placed. Requirements:
      SATS-V0-794. Proof: `go test ./internal/liveverify/affected/... -run SATSV0794`.
- [x] 4.2 Reach a target through the Swift files it copies, and keep the whole suite for every
      synchronized folder. Requirements: SATS-V0-793, SATS-V0-795. Proof:
      `go test ./internal/liveverify/affected/swift/ -run 'SATSV0795|SynchronizedFolder'`.
- [x] 4.3 Reach every target that makes an imported product. Requirements: SATS-V0-796. Proof:
      `go test ./internal/liveverify/affected/swift/ -run SATSV0796`.
- [x] 4.4 Restore the text of SATS-V0-764 and SATS-V0-009 and propose the change to them apart.
      Requirements: SATS-V0-797. Proof: the two blocks equal those of the commit before the change.
- [x] 4.5 Reach every target that may make an imported module, or keep the plan unknown.
      Requirements: SATS-V0-796. Proof:
      `go test ./internal/liveverify/affected/swift/ -run SATSV0796`, which compares each naming
      shape with a table of the module names.
- [x] 4.6 Keep the whole suite for a link that leads out of a copied folder or a declared resource.
      Requirements: SATS-V0-794, SATS-V0-795. Proof:
      `go test ./internal/liveverify/affected/swift/ -run 'SATSV079[45]'`, which compares each link
      shape with what the file system resolves.
- [x] 4.7 Count every mention of a module by C-family code, headers, flags and settings, and every
      spelling of a Swift import, or keep the plan unknown. Requirements: SATS-V0-796. Proof:
      `go test ./internal/liveverify/affected/swift/ -run SATSV0796`.
- [x] 4.8 Read links in the directories that the source walk skips. Requirements: SATS-V0-794.
      Proof: `go test ./internal/liveverify/affected/swift/ -run SATSV0794`.
- [x] 4.9 Raise the entry of a run-script phase for a target that a test reaches by an import.
      Requirements: SATS-V0-774. Proof:
      `go test ./internal/liveverify/affected/swift/ -run RunScriptPhaseOfAnImportedTarget`.
- [x] 4.10 Raise the entry whenever code of an Xcode target is not read or names an unknown module,
      and read a NUL as a blank. Requirements: SATS-V0-796. Proof:
      `go test ./internal/liveverify/affected/swift/ -run 'UnreadCode|SwiftImportSpellings'`.
- [x] 4.11 Raise the entry of a run-script phase for a target that a test of another project
      reaches. Requirements: SATS-V0-774. Proof:
      `go test ./internal/liveverify/affected/swift/ -run ReachedFromAnotherProject`.
- [x] 3.2 Owner accepts or amends the requirements. Requirements: all. Proof: the owner's recorded
      answer of 2026-12-23, in `docs/specs/openspec/acceptance-log.tsv`.

# Decision 0602 — go1.27.5 is admitted as a structural tuple

Date: 2026-12-20. Status: accepted. Authority: repository owner, in chat on 2026-12-20: "we should
update the go on corvint to match everything else". Ticket: V1-5796. This decision amends decisions
0522, 0547, 0557 and 0599 without superseding them. go1.27.1, go1.27.2, go1.27.3 and go1.27.4 stay
admitted, and go1.27.5 joins them as an equally supported patch revision.

## Context

V1-5796 moves the repository's Go pin from go1.27.4 to go1.27.5. Without a tuple, a go1.27.5 host
refuses the `CEM-V1-050` structural runtime gate with `unsupported-structural-runtime`, and the
tests that need a structural mark fail, as they did for go1.27.4 before decision 0599.

## Decision

- `CEM-V1-050`: `go1.27.5` joins `structuralTuples` in both `internal/cem/verify/stable.go` and
  the portable `interop/cem01-go/cem.go`. It is admitted on the sealed packet
  `protocol/cem-1.0/structural-tuples/go1.27.5/`, made of `TUPLE.json` plus `manifest.json`.
- The packet is shaped like the go1.27.4 packet. It binds the frozen S0E packet manifest and its two
  result files by SHA-256, and declares a single substitution of `expectedResult.runtime.goVersion`
  from `go1.27.1` to `go1.27.5`.
- The packet records this qualification evidence, gathered on darwin/arm64 with the official
  module-cache toolchains (go1.27.5 is `golang.org/toolchain v0.0.1-go1.27.5.darwin-arm64`, verified
  by the checksum database). Homebrew go 1.27.5 gave the same listings and digests.
  - The parser closure (`tools/cem-structural-closure`) is `83e19e1d…` with 35 packages and 323
    files. That value is identical for go1.27.1 through go1.27.5, so `CEM-V1-370` applies.
  - The 70-package closure of the five structural stdlib packages has 2323 files. Compared with
    go1.27.4, 66 packages are byte-identical. Seven files differ in `internal/godebugs`,
    `internal/poll`, `runtime` and `time`, and all four packages are outside the parser closure.
  - The go/ast, go/format, go/parser, go/printer, go/scanner, go/token, go/build/constraint and
    cmd/gofmt trees are identical to go1.27.4 and to go1.27.1.
  - The decision 0551 structural corpus covers 4836 repository files. Its portable observation under
    go1.27.5 is byte-identical to the qualified go1.27.1 observation, and so is the case observation.
    Native parity holds: 19190 repository pairs and 85 case pairs give verdicts equal to the
    portable ones.
  - The native S0E public cases (54 of 56) and the linked control pass through the binding. The two
    go1.24.13 cases stay NOT_RUN.
- `protocol/cem-1.0/structural-corpus/QUALIFICATION.json` admits go1.27.5 and records these runs as
  an amendment. Its manifest entry is resealed.
- NOT_RUN:
  - The go1.27.3 packet's ad hoc 4621-file corpus, because its harness is not in the repository.
  - The structural corpus under the Homebrew go1.27.5 build; only its listings and digests were
    compared.
  - Linux and Windows hosts.
  - CI-hosted runs.

## Consequences

- A go1.27.5 host runs the structural proof.
- A go1.27.6 or later host still refuses. Admitting it needs its own decision and its own sealed
  packet.

## Rollback

Revert this change. go1.27.5 then refuses the structural proof with
`unsupported-structural-runtime`, and the earlier tuples apply unchanged.

# Gate order, test parallelism, qualification command and updater reasons (2026-12-22)

## What was wrong

- V1-5812: `make gate` ran `go-test` before most static checks, so a lint or format fault showed
  only after the full test run.
- V1-5815: the gate tested one package at a time on every host, whatever its CPU count.
- V1-5689: the owner's docs-search qualification (RCF-V1-008) had no written setup. A stamped
  builder, the default corpus schema or a generated file in scope each stopped it.
- V1-5573: `corvint-update` gave an unreadable-inventory text for a private source, a source with
  no release and a failed read alike, with nothing a script could branch on.

## Decision

- `GATE_STATIC_STEPS` orders the gate; `GATE_STEPS` stays the one list of its steps, because
  STR-V0-006 and its checker read that literal (GOC-V0-090). Rejected: reordering `GATE_STEPS`
  alone, which `make -j` does not honour; the order-only rule covers that (GOC-V0-091).
- Format, vet and lint run before the `*-check` steps. They find most faults, while
  `spec-requirements-check` alone takes about 90 s and a check that goes through `script/heavy.sh`
  can queue on host load.
- `GO_TEST_P` replaces `-p` when a command starts. The declared test command keeps `-p 1`, so no
  recorded declaration, ledger key or receipt changes (GOC-V0-093 to 095). The default is a quarter
  of the CPUs, the share the `script/heavy.sh` slots already use. An `--admit-only` command does not
  receive the value, because its `GOFLAGS` would enter ledger keys.
- The qualification setup is an opt-in Go test behind `make rcf-qualify`, not a shell script: it
  shares the query set and the report code, and it adds no gate step. The seven generated files are
  named one by one. An unlisted one stops the build, and a listed one that the pin does not hold is
  an error, so the list cannot go stale unseen.
- The updater keeps its texts, success output and exit codes and adds `unknownReasonCode`
  (UPD-V0-200, UPD-V0-201).

## Evidence

All on linux/amd64, 32 CPUs, 31 GB of memory, with other work on the host.

- A seeded `crypto/md5` use in `internal/update` made the real `make gate` exit 2 after 161 s, load
  average 13.5 to 15.8. `go-lint` reported G501 and G401 on the seeded file and none of the later
  steps, replaced by stubs that log their start, was started. `go-lint` also reports nine findings
  that the base commit already holds in files this change does not touch, so the gate stops there on
  the base tree too until they are fixed.
- `TestRCFV1008PrepareMakesAQualifiableRun` prepares a local repository and gets a `PASS` report from
  it, twice. The preparation step alone ran on the three pinned repositories in 40 s, build
  included. The qualification itself was not run.
- The same 30 packages passed at every value of `-p`: about 268 to 315 s at 1, 90 s at 4, 57 s at 8
  and about 43 s at 16, one run each under other load. `docs/agent-memory/optimizations.md` says how
  the two inexact times were derived.

NOT_RUN: a full `make gate` before and after, three full gate runs at the new default, and the
owner's qualification.

## Repair after review

- `gate-static` did not set the mandatory Node variable that `gate` sets and the ledger key hashes,
  so its passes were never reused (GOC-V0-092). Both targets now set it. Rejected: dropping the
  variable from the key, which would let a run without Node count for the gate. The requirement now
  covers only steps with a declared input scope; the others run every time, as GL-V0-003 says.
- `rcf-qualify` took over a directory it had not made: it detached the HEAD of a user's checkout,
  deleted `report.json` and overwrote `config.json`. It now writes a marker into its directory and
  into each checkout's `.git`, and checks everything before its first change. Its own checkout is
  refused too when it is on a branch, at a commit the command did not check out, or has local
  changes. Rejected: recognising a checkout by its remote or commit, which a user's clone can share.
  An earlier `report.json` is renamed, not deleted, because the marker cannot say who wrote it.
- `script/heavy.sh` accepts a `GO_TEST_P` up to 9999 and caps it at the CPU count, while
  `gate-ledger` refuses one above 256. Left as is: both are safe, and a test asserts the cap at
  9999.

Both new tests fail on the code before the repair.

## Rollback

`GO_TEST_P=1` restores the serial run. Making `gate` depend on `GATE_STEPS` alone restores the old
order. The other two changes revert on their own; no stored format changed.

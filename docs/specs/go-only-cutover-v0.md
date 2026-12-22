# Go-only cutover V0

Health: KEEP

- Owner: Russell Lewis
- Date: 2026-09-11
- Intent status: accepted
- Delivery status: experimental
- Authoritative inputs: `AGENTS.md`, `docs/specs/go-production-kernel-migration-v0.md`,
  `docs/specs/release-artifact-integrity-v0.md`, and decision 0088.

## Agent digest
- Claim: The legacy Python engine, live oracle and wheel are retired; native Go carries the product and conformance checks.
- Status: accepted/experimental; owner ordered the cutover and cancelled the pending Python comparison run.
- Exists: native Go CLI, Go conformance suites and reproducible Go archive machinery.
- Blocked on: `make gate` receipt (`GOC-V0-010`) and final CEM at the frozen release candidate, both NOT_RUN; at `573bd72b` the OCM links 0 of 9 after prepare and 8 of 9 after replaying decision 0234's committed link plan.
- Read next: Requirements; Acceptance; Rollout and rollback.

## User and measurable job

A user installs and runs the native Go product without the retired Python implementation or wheel.
A maintainer verifies it against independent frozen fixtures and explicit spec assertions without
repeatedly executing the old Python runtime. The pending paired Packet 5 retry is cancelled,
not measured, passed or reinterpreted.

## Verified current state

At `9ca27f9a`, `src/` contains eighteen legacy modules, `pyproject.toml` exposes `corvint_cli:main`,
Go tests execute the Python oracle, and paired performance validation still times both runtimes.
Go's implementation is already under `cmd/corvint` and `internal/`; its archive gate is native Go.
The existing source-only, platform, safety, evidence and integration qualifications remain distinct.

CEM/OCM closure of the committed cutover range (confirmed 2026-09-13, decision 0234). The CEM
committed at `573bd72b` binds base `9ca27f9a`. A clean worktree at that commit reproduces the
following from committed inputs plus three private coordinator inputs: an intent manifest naming
only this spec, an empty citation plan (the committed CEM is already cited) and a local outcome of
`blocked` for `make gate`, which was not run there. `make dogfood-change
BASE=9ca27f9a62a2add263ff559fd711feea5cdfd93d` exits 0 with `complete: true`. Its only
`NOT_PRODUCED` step is `prechange-impact unsupported-impact-range` (`GOC-V0-009`). The CEM is
`ready-for-ci`, with 512 of 513 hunks supported and 1 unknown intent bootstrap. `ocm prepare`
alone yields a `ready-for-review` OCM that links 0 of 9 requirements, all `unassessed`. OCM maps
are local reviewer artifacts that bind the exact target commit (`OCM-V0-002`, `OCM-V0-009`), so no
link state is committed. Replaying the eight `ocm link` rows recorded in decision 0234 against that
map links `GOC-V0-001..006`, `008` and `009`. `GOC-V0-007` stays `unassessed`. A rerun of
`dogfood-change` keeps those links. `make dogfood-check` with the same base then exits 0 with
`dogfood-check: PASS`, `outputsAgree: true` and OCM coverage 8 of 9. `GOC-V0-010` postdates
`573bd72b` and is outside that OCM scope. Changes after `573bd72b` are outside that CEM. A final
CEM at the release candidate stays with the release coordinator. Under load, CEM and OCM
commands intermittently reported `git-timeout` or `repository-object-unavailable`; clean reruns passed.

Artifact witness and exact-target gate. `script/go-archive-gate` already records the private archive
witness bound to the exact commit, tree and archive digests (`GOC-V0-006`). `GOC-V0-010` binds a
complete `make gate` run to that witness. At the frozen release candidate, in a clean worktree, run
`PATH=/opt/homebrew/Cellar/go/1.27.0/bin:$PATH make gate` and then `script/release-checklist`.
The gate must exit 0 and the checklist must print `PASS` on both the `go-archive` and `full-gate`
rows; `script/release-checklist --pre-promotion` exits 0 only then and only when no row is
`FAIL`, before any tag (ticket V1-0189). Together they would prove that every gate step passed
at that exact commit and tree, and that the archive witness is the one the same run recorded.
Both remain NOT_RUN: running the gate at the release candidate belongs to the coordinator, not to
this change.

## Requirements

- `GOC-V0-001`: The current tree MUST contain no legacy `src/corvint_cli.py` or
  `src/context_corvint*.py` engine modules, Python wheel entry point or wheel release job.
  `VERSION` MUST carry the product version used by release and dogfood scripts.
- `GOC-V0-002`: Default Go verification MUST NOT execute, reconstruct from Git, or install the
  retired Python oracle. Existing immutable historical fixtures and reports MUST retain their
  original provenance and verdicts. Expectations MUST NOT be generated from the current candidate.
- `GOC-V0-003`: Removal of live comparisons MUST preserve unique positive, negative, malformed-input,
  read-nonmutation, private-mode, error-precedence and boundary assertions as independent
  spec assertions or frozen expectation checks. A candidate agreeing with itself is not conformance.
- `GOC-V0-004`: Legacy trace migration MUST remain supported using independently authored canonical
  input fixtures and Go validation; preparing a legacy input MUST NOT require the retired runtime.
- `GOC-V0-005`: The cancelled Packet 5 paired retry MUST NOT run. A historical PASS/FAIL/NOT_RUN
  MUST NOT be relabeled. Release validation MUST use native correctness and artifact checks;
  absolute performance claims require native measurements and stay NOT_RUN until those exist.
  No Go/Python relative-speed threshold remains a Go-only release prerequisite.
- `GOC-V0-006`: Go archives MUST remain reproducible, source-bound, offline, checksum-verified and
  native-smoke-tested where the host permits. Unsupported platform and integration surfaces MUST
  keep their existing explicit status; removing Python does not grant FULL or publication authority.
- `GOC-V0-007`: Rollback MUST use a retained prior Go artifact or Git revision, without receipt,
  map, repository or trace migration. Historical Python evidence remains inspectable through Git;
  rollback MUST NOT require reinstalling Python as a product dependency.

- `GOC-V0-008`: Maintained Corvint adapters and developer tools MUST have no Python interpreter
  dependency. Required behavior and safety tests MUST be ported to Go; obsolete migration-only
  tools MAY be retired with an explicit replacement or historical-only disposition. Python source
  used as analysis fixture data is not executable Corvint tooling. An explicitly requested command
  in a user's Python project may use that project's own interpreter; Corvint MUST NOT require it for
  its own build, tests, hooks, packaging or default execution. Its one external-conformance exception
  is `GOC-V0-011`.
- `GOC-V0-009`: The cutover's final coordinator MAY complete with `prechange-impact` visibly
  `NOT_PRODUCED unsupported-impact-range` because the full immutable delivery range exceeds the
  experimental compiler's supported shape. It MUST retain a closed private artifact binding the
  exact argv, base, target, exit status and raw stdout/stderr digests. Only that typed exit qualifies;
  malformed output, another exit, missing evidence or drift blocks completion. This is context
  abstention, not impact success: ordinary inspection MUST record the miss, and CEM/OCM closure,
  selected checks, clean-target validation and independent verifier agreement remain unchanged.
- Accepted amendment (decision 0388, V1-0264, DCW-V0-025): widen the qualifying typed exit above to
  exactly `unsupported-impact-range`, `unsupported-impact-repository` and `unsupported-impact-path`,
  each retained under its own code with the same artifact bindings. Every other exit still blocks
  completion.
- `GOC-V0-010`: A complete `make gate` MUST first remove the private receipt
  `<git-dir>/corvint/release-gate-receipt` and, only from a clean worktree, stamp HEAD's commit and
  tree in `<git-dir>/corvint/release-gate-start`, finishing both before any other gate step starts,
  including under `make -j`; a step run on its own MUST NOT clear the receipt. Only after every
  step has passed, it MUST record that
  receipt as one mode-0600 line: `corvint-gate-receipt/0 <commit> <tree> <witness-sha256>`. The line
  binds HEAD and the SHA-256 of the archive witness that `go-archive-gate` recorded in the same run.
  Recording MUST refuse and leave no receipt when the witness is absent or a symlink, when the
  worktree has any change or untracked file or `git status` fails (a tracked path flagged
  skip-worktree or assume-unchanged, or an ignored `.go` file outside a `.`- or `_`-prefixed or
  `testdata` directory, counts as a change: `git status` does not report either, and `go ./...`
  compiles the second; decision 0238), when no start stamp exists or it
  differs from HEAD's commit and tree, when `archive-status` for HEAD is not `PASS`, or when
  the witness changes while it is judged. A `record` signalled by `HUP`, `INT` or `TERM` MUST exit
  129, 130 or 143 and leave no receipt (decision 0248). `script/release-checklist` MUST report the `full-gate` row
  as follows. It is `PASS` only when the receipt names HEAD and the digest of the current witness.
  It is `NOT_RUN` when the receipt is absent, stale or names another witness. It is `FAIL` when the
  receipt is a symlink, a non-regular file or noncanonical, including any byte after its one LF. The receipt is local operator evidence,
  not a signature or CI attestation (decision 0224).
- `GOC-V0-011`: `script/spec-toolchain-conformance.sh` (`STA-V0-011`) MAY run Python and `pip` to
  install third-party Spec Kit into a throwaway virtual environment, because it measures upstream's
  own view and is not Corvint's build, test, hook, packaging or default path. The
  `GOC-V0-008` scan MUST exempt that file by its exact repository path only: the same invocation in
  any other scanned file, a copy under another name or a line that names the script still fails.
  The scan MUST also fail when `GATE_STEPS` lists `spec-toolchain-conformance`, any other Makefile
  target depends on it, a recipe other than its own runs the script, or another scanned script
  invokes it outside a comment. Removing the exemption is the rollback once that job no longer
  needs Python.
- `GOC-V0-081`: `make doc-gates` MUST run `no-python-runtime-dependency-test`, so a pull request whose
  shell test, script or Makefile gains a Python invocation fails CI rather than only the local
  `make gate` (V1-3842). So that the current tree passes, the scan MUST mask a single-quoted shell
  word that parses as JSON arrays or objects (after an optional leading comma) like quoted `printf`
  data, and MUST scan it when it is not valid JSON, when its command names a shell, `eval` or a `-c`
  flag, or when it is a bare word in command position (a continuation line); a later call is still
  reported. Residual risk: an argv written as a single-quoted JSON array is not scanned. Removing the
  target from `DOC_GATE_TARGETS` and the JSON literal mask is the rollback.
- `GOC-V0-062`: The `GOC-V0-008` scan MUST treat Python named as a language in JSON data as data,
  not an interpreter. It masks only two forms: `"python"` in a JSON list assigned to a field or
  variable whose name ends in `LANGS`, `LANGUAGES`, `langs` or `languages` (the first letter of the
  lower-case forms in either case), up to the list's first `]` on the line, and `"python:REASON"`
  as the value of a `"detail"` field.
  `python3`, a `"python"` in any other list, such as a JSON argv (`["python","go"]` included),
  `"python:REASON"` outside a `"detail"` field, such as an image tag, and a line that also runs an
  interpreter MUST still fail (V1-4531).
- `GOC-V0-090`: `make gate` MUST run its static steps before every other gate step, `go-test`
  included, and a static step that fails MUST stop the gate before any other step starts. The static
  steps are `go-version`, `go-vet`, `go-lint`, `cross-vet` and every `*-check` step of `GATE_STEPS`;
  `GATE_STATIC_STEPS` in the Makefile lists them in run order. The set of gate steps, each step's
  ledger key and the meaning of the receipt (`GOC-V0-010`) stay the same: a clean gate still runs
  every step and records last. A static fault used to surface after the full test run
  (V1-5812). Under `make --keep-going` the static faults are all reported and the other steps still
  do not start. Making the `gate` rule depend on `GATE_STEPS` alone again is the rollback.
- `GOC-V0-091`: `GOC-V0-090` MUST hold under `make -j` too: when `gate` is a goal, every other step
  waits for all static steps. A step run on its own MUST NOT wait for them.
- `GOC-V0-092`: `make gate-static` MUST run exactly the static steps through the ledger, with the
  same key inputs as `make gate`, the mandatory Node setting included. A static step with a declared
  input scope that passed is then a hit in the next `make gate` on the same inputs. A step without
  one runs again there and is never recorded (`GL-V0-003`). `gate-static` MUST neither clear nor
  record the gate receipt, and its pass is no gate result.
- `GOC-V0-093`: The Makefile variable `GO_TEST_P` MUST size how many packages `make gate`'s
  `go-test` step and the `GO_TEST_COMMAND` targets build and test at once. Unset or empty, it MUST be
  max(1, CPUs/4), and 1 when the CPU count cannot be read. `make gate GO_TEST_P=N`, or the same name
  in the environment, overrides it. `GO_TEST_FLAGS` keeps the `-p 1` that `STR-V0-006` compares with
  the declared test command, and `go test`'s per-package timeout is unchanged (V1-5815).
  `make go-test` runs the declaration as written, at `-p 1`, and so does the gate's `go-test` step
  with `CORVINT_GATE_LEDGER=off`. `GO_TEST_P=1` is the rollback.
- `GOC-V0-094`: `gate-ledger go-test` MUST replace the value of the `-p` flag in the command it is
  given with a set `GO_TEST_P` and print the value it used. The value MUST NOT enter any ledger key,
  and the launched tests MUST NOT see the variable, so a pass recorded at one value holds at every
  other. A value that is not a decimal integer from 1 to 256 MUST exit 2 before any package runs.
- `GOC-V0-095`: `script/heavy.sh` MUST use a set `GO_TEST_P`, capped at the CPU count, as the `-p` it
  exports through `GOFLAGS` when `HEAVY_P` is unset. `HEAVY_P`, a `-p` in `GOFLAGS` and an explicit
  `-p` argument win over it. `GOMAXPROCS` keeps the `HEAVY_P` default. An `--admit-only` command MUST
  NOT receive it, because a ledger key binds the `GOFLAGS` an admitted gate runs with. An offloaded
  command keeps the remote host's own bound. A malformed value is refused with exit 2.

## Non-goals and boundaries

This cutover does not rewrite the engine in Rust, change protocol bytes to make tests pass,
remove support for analyzing Python projects, or delete historical evidence. Python-language
fixtures and optional pytest execution describe user projects, not the retired Corvint engine.
Installed protected hooks and their pinned executable are outside repository cutover authority.
The owner additionally requested removal of every Python runtime dependency, including optional
host adapters and developer tools. Installed protected configuration remains user-owned.

## Failure modes and trust boundary

A missing independent expectation, weakened refusal, changed read state, secret exposure, unsafe
write, process leak or failed artifact gate blocks completion. Never satisfy a removed oracle check
by skipping it or substituting the candidate as its own oracle. Preserve bounded child ownership,
timeouts and cleanup. No source, receipt or historical benchmark is rewritten to manufacture PASS.

## Acceptance

The smallest path is a successful native Go build and real read-only query after deleting `src/`.
Then the focused replacement regressions, complete `make gate`, independent review and final
CEM/OCM workflow must pass. Source and CI inspection must show no live Corvint Python oracle caller.
Native archive witnesses remain bound to the exact final commit/tree. Performance remains
unmeasured when the owner has cancelled measurement; it is not an inferred PASS.

## Traceability

| Requirement | Implementation | Evidence |
|---|---|---|
| GOC-V0-001 | source removal, VERSION, packaging/CI changes | `cmd/corvint/go_only_cutover_test.go::TestGoOnlySourceAndVersion`; native build/read-only query observed; a CI-workflow scan fails if any `.github/workflows/*.y*ml` names wheel/pypi/twine/bdist_wheel/cibuildwheel/setup.py; exact-target gate required |
| GOC-V0-002 | Go tests and frozen conformance runners | `conformance/cli-parity-v0/runner_test.go::TestGPKV0002ManifestReplay`; immutable expected bytes, no live oracle; `::TestGPKV0002ReplayRefusesLiveOracle` and `::TestGPKV0002CaptureCannotRegenerateExpectationsFromCandidate` assert `replay`/`capture` refuse a live-oracle override and expectation regeneration under decision 0088 |
| GOC-V0-003 | spec-authored regression assertions | `cmd/corvint/main_test.go::TestFreshProcessCLICompatibilityEdgesHaveStableNativeResults` (removed), including exact `invalid-harness-input` message-precedence assertions (nesting depth vs. duplicate key vs. UTF-8 validity vs. unpaired surrogate); deletion disposition in `tests/README.md`; independent review repaired migration and process cleanup gaps (untested: the decision 0594 cut of PR #176 removed its last citing test; a path or function its row names remains; no test cites it now, V1-5333) |
| GOC-V0-004 | Go migration fixture and assertions | `cmd/corvint/migrate_traces_test.go::TestMigrateTracesApplyMatchesPythonOracle` (removed); independently authored bytes, SHA-256, private mode and quarantine assertions |
| GOC-V0-005 | release checklist and legacy perf refusal | `conformance/perf-v0/main_test.go::TestRetiredPerfProtocolPreservesEvidence`; frozen verdict bytes survive rejected run/diagnose/capture; `script/release-checklist_test.sh` asserts the exact owner-cancellation reason text for the `native-performance` row and statically refuses any relative-speed/"Nx"/"faster" wording in `script/release-checklist` |
| GOC-V0-006 | existing Go archive checker | `conformance/release-artifact-v0/archive_gate_test.go::TestRawCommitExportBuildCarriesExactVCSIdentity`; final gate must retain the exact-target archive witness; `conformance/release-artifact-v0/smoke_test.go::TestWriteChecksumsUsesCanonicalSHA256SUMSFormat` pins the SHA256SUMS line format and `::TestSmokeTestExecutesRealSubprocessAndDetectsFailures` drives `smokeTest`/`querySmoke` against a real subprocess, requiring genuine PASS and genuine FAIL on a wrong version banner, wrong resolved intent, and a mutated fixture repository |
| GOC-V0-007 | retained prior Go revision `9ca27f9a62a2add263ff559fd711feea5cdfd93d` | no automated test, by design: rollback is an unchanged, previously-accepted executable-selection policy exercised operationally, not a new Go-only behavior; operational smoke evidence is recorded separately, not represented as a new automated OCM test claim |
| GOC-V0-008 | Native tools | (untested: last citing test removed by decision 0594; V1-5333) |
| GOC-V0-009 | explicit delivery context abstention | `cmd/corvint/go_only_cutover_test.go::TestGoOnlyContextAbstentionRemainsClosed` (removed) executes `script/dogfood-change_test.sh` refusal, malformed-output, crash and drift cases; actual refusal and ordinary-inspection evidence remain required (untested: the decision 0594 cut of PR #176 removed its last citing test; a path or function its row names remains; no test cites it now, V1-5333) |
| GOC-V0-010 | `script/gate-receipt`, `make gate` clear-first/record-last wiring, `full-gate` checklist row | `script/gate-receipt_test.sh` covers the canonical binding, mode 0600, the clear step, each refusal leaving no receipt (including a worktree dirty at the start, a commit made during the run, a failing `git status`, a tracked file edited under skip-worktree or assume-unchanged, and an ignored `.go` file Go compiles, while one under a dot directory records), a `record` signalled with `TERM` during a passing status check exiting 143 with no receipt (decision 0248), the Makefile wiring, and under `make -j8` the real Makefile graph starting no step before the clear finished while a standalone step does not clear; `script/release-checklist_test.sh` covers `full-gate` PASS for a bound receipt, NOT_RUN for a stale receipt or a changed or missing witness, and FAIL for a malformed, trailing-byte or symlinked receipt; the gate run at the release candidate is still NOT_RUN |
| GOC-V0-011 | exact-path external-conformance exemption in `script/no-python-runtime-dependency_test.sh` | the script's self-test allows the exempt script's own `python3` line and fails the same line under `script/build.sh`, `script/spec-toolchain-conformance.sh.bak`, a prefixed path and a Makefile recipe naming the script; it detects `GATE_STEPS` listing `spec-toolchain-conformance`, another target depending on it and another recipe running it, while allowing its own target; four mutants of the exemption and reachability rules each fail a self-test (V1-1970) |
| GOC-V0-081 | `DOC_GATE_TARGETS` in `Makefile` | the script's self-test fails unless `DOC_GATE_TARGETS` lists `no-python-runtime-dependency-test`; it allows a single-quoted JSON language list and a quoted JSON `detail` naming `python`, and still reports a call after a JSON literal, a braced `sh -c` or `bash -lc` group, a JSON-shaped argument to `sh -c`, `bash -c --`, `/bin/sh` or `eval`, a JSON-shaped continuation line and a non-JSON braced assignment; dropping the command guard or the command-position guard fails a self-test; `script/batch-precheck_test.sh` passes with the extended list |
| GOC-V0-062 | `mask_language_names` stage in `scan()` of `script/no-python-runtime-dependency_test.sh` | the script's self-test passes a copy of the `FRONTIER_OTHER_LANGS` list line of `script/batch-precheck.sh`, a `"detail":"python:dynamic-import"` plan fixture and a `"languages"` list, and checks that each is flagged without the stage. It still flags a `["python3", ...]` argv, `["python","build.py"]`, `["python","-c","go"]`, a `"python3 hook.py"` command, a language list followed by `python3 -c` on the same line, `"python:3"` and an `"image": "python:alpine"` tag, and the argv `["python","go"]` as a JSON `"command"`, as a shell argument and after a `"languages"` list on the same line, which the first stage masked by adjacency alone. At `6c33df33` the scan failed on a JSON language list in `script/batch-precheck.sh` and one in `script/batch-precheck_test.sh`, and it passes after the change |
| GOC-V0-090 | `GATE_STATIC_STEPS`, `GATE_STATIC_RUN`, `GATE_LATER_RUN` and the `gate` rule in `Makefile` | `script/gate-receipt_test.sh`: the static list equals the named steps of `GATE_STEPS`; a passing gate runs every step, the static steps first and the record last; a failing `go-format-check`, `go-lint` or `cross-vet` fails the gate with no other step started |
| GOC-V0-091 | the order-only rule for `GATE_LATER_RUN` in `Makefile` | `script/gate-receipt_test.sh` runs the `GOC-V0-090` cases under `-j1` and `-j8`; its standalone-step case still runs one step only |
| GOC-V0-092 | `gate-static` in `Makefile` | `script/gate-receipt_test.sh`: `gate-static` runs exactly the static steps, with no clear and no record; with the ledger on, `gate` after `gate-static` hits `go-format-check` and runs the undeclared `stray-backups-check` again |
| GOC-V0-093 | `GO_TEST_P` and `GO_TEST_COMMAND` in `Makefile` | `script/lane-scripts_test.sh`: the default follows the CPU count, an override reaches `GO_TEST_COMMAND` and `GO_TEST_FLAGS` stays `-p 1`; `tools/test-commands-check` tests; measurements in `docs/agent-memory/optimizations.md` |
| GOC-V0-094 | `goTestParallelism` in `tools/gate-ledger/main.go` | `TestGoTestParallelismReachesTheCommandAndNoKey` in `tools/gate-ledger/main_test.go` |
| GOC-V0-095 | `go_p` in `script/heavy.sh` | `script/lane-scripts_test.sh`: default, override, CPU cap, `HEAVY_P` and `GOFLAGS` precedence, `--admit-only` and the refusal |

GOC-V0-008 retained evidence (source-removal B1):

native adapters and developer tools

`cmd/corvint/host_adapter_javascript_test.go::TestHostAdapterJavaScriptHosts` (removed), native
hook/process tests and per-tool authored regressions; OpenCode producer, architecture, atomic
invalidation and Node-consumer checks in `internal/opencodequalification/record_test.go`, invalid
executable admission in `internal/opencodequalification/command_test.go`, and detached-gate
interruption/negative control in `internal/opencodequalification/witness_posix_test.go`; maintained
native and PTY qualification use `tools/qualify-opencode`;
`script/no-python-runtime-dependency_test.sh` statically refuses a literal Python interpreter
invocation (`python`/`python3`/`pip`/`pytest`) in `Makefile`, `script/*.sh`, or
`integrations/**/*.{mjs,json}`, dropping every line that names the `CORVINT_TEST_EXTERNAL_PYTEST`
opt-in token (a textual exemption, not a proof that the call is guarded: `python3 -c 1 #
CORVINT_TEST_EXTERNAL_PYTEST` passes, and the self-test pins that limit) and, in `Makefile` and
`script/*.sh` only, every full-line `#` comment other than a `#!` interpreter line (V1-3842; an
`.mjs` line is never skipped, since a leading `#` there begins a private field; the self-test still
fails a `#!/usr/bin/env python3` line, a trailing comment after a call and an `.mjs` private-field
initializer that runs `python3`, while a `printf` fixture string that spells an interpreter is still
flagged), and masking the `corvint-analyzer-python` Go tool name and the check's own name before
matching, so neither exempts the rest of a line, and skipping only the exact path
`script/spec-toolchain-conformance.sh` (`GOC-V0-011`); `make gate` runs it as the
`no-python-runtime-dependency-test` step and `make doc-gates` lists it in `DOC_GATE_TARGETS`, so
every pull request runs it (V1-3842; `script/batch-precheck_test.sh` group 14 asserts the listing),
and its self-test fails a `python3` call added to a `script/*_test.sh` line. The Pi and protected-Pi
TUI tests and their Go helper are retired; exact-target gate required (untested: the decision 0594
cut of PR #176 removed its last citing test; a path or function its row names remains; no test cites
it now, V1-5333)


The GOC-V0-008 integration target enumeration prunes installed `node_modules` directories at
every depth. Its self-test retains adjacent maintained `.mjs` and `.json` files and a directory
whose name merely starts with `node_modules`, and requires interpreter detection in each.
This applies the maintained-adapter boundary without changing the interpreter assertions.

At `573bd72b`, the cutover OCM scope links eight of nine requirements only after decision 0234's
committed link plan is replayed onto a freshly prepared local map. Each row names the
requirement-labelled test case and the supported CEM hunk whose target lines contain it. Prepare alone links none.
`GOC-V0-007` keeps the prior executable-selection policy unchanged, has no requirement-labelled
claim and stays `unassessed`. A manual rollback smoke is separate evidence.
Structural links do not grant a gate PASS or integration/publication qualification.

## Rollout and rollback

Remove the old engine and packaging, replace live-oracle assertions, then complete the native gates.
The owner explicitly supersedes GPK-V0-025's Python coexistence windows and GPK-V0-033's mandatory
live cross-check for this cutover; independent spec conformance remains binding. On a failed gate,
repair the Go path or restore the prior Go revision. Do not restart the cancelled paired run.
Delivery remains experimental until acceptance evidence is recorded; native integration support,
publication and product promotion remain separate.

## Native tooling contracts

`benchmarks/dogfood-workers` replaces the Python worker-accounting command with the same
`corvint-dogfood-workers/0` receipt. Missing counters and decreasing cumulative counters remain
`NOT_OBSERVED`; cancelled and failed workers remain in totals. Receipt publication is atomic and
owner-only. Native CLI regressions retain the independently authored repeated-snapshot and
missing-request cases.

`benchmarks/dogfood-measure` replaces the interpreter-based measurement supervisor. Its new
`corvint-dogfood-measure/1` receipt identifies the Go runtime and executable digest, uses a monotonic
wall clock, and retains nearest-rank p50/p95/MAD, input fingerprints, rotating workload blocks,
private cache phases, live output bounds, process-group cleanup, and the 30-sample claim floor.
The input protocol remains `/0`; `{root}` is supported and the retired `{python}` placeholder
is rejected before any workload starts. CPU/RSS accounting is supported on Linux and macOS;
other hosts refuse measurement rather than report unavailable accounting as zero. Existing
Python-produced measurement artifacts retain their original `/0` identity and verdicts.
Synthetic fixture tests of this tool are not product performance qualification.

External Python-project execution remains a separate, opt-in integration qualification:
`CORVINT_TEST_EXTERNAL_PYTEST=1` enables the existing pytest toolchain tests when explicitly selected.
The default Corvint source gate does not start that interpreter. Frozen Python source and AST
verdict fixtures remain native-Go conformance inputs. The obsolete live AST differential experiment
and whole-retired-engine source walk are retired; the authored valid/invalid syntax table and
recorded `ast-parity/EXPECTED.tsv` checks remain required.

### Protected native hook replacement

The Go `native-hook` entry point replaces the repository's Python authority wrapper. It derives
its own canonical `/Library/CorvintAuthority/versions/<release>/corvint` path, refuses uninstalled
copies, and process-replaces itself with exactly `LANG=C.UTF-8` and `PATH=<release>/bin` before
reading host input. This preserves the old closed environment without a supervising child.
The host retains its two-second watchdog; a single 1600 ms post-bootstrap context covers bounded
normalization and the existing independent consumer. Only the fixed active-enrollment pointer may
supply a Stop enrollment lookup; qualified lifecycle normalization never reads that pointer.
Caller root, consumer, policy, transcript and claimed qualification fields are discarded.

Prepared native bundles use `corvint-authority-release/1` and `corvint-authority-source-release/1`.
Their `authority-hook.json` is an immutable, non-executable declaration containing the final
consumer path and digest. Its digest binds configuration; the consumer digest binds the executable
normalizer. Qualified-hook preparation emits `/1` evidence and validates both identities before
writing an authority-`NONE` sidecar. Existing installed `/0` artifacts are not rewritten, admitted,
or promoted by this cutover. Native qualification must independently cover the new exact bundle.

#### Native hook fallback reasons

The `native-hook` entry point and its fallback-reason table were removed by decision 0594.

### Native conformance and tooling dispositions

The use-case ledger and Human Documentation Compiler conformance commands now live in native Go
packages in their original directories. Ledger content addresses, all six promotion classes,
receipt reuse/path/digest refusals, and the 19-job closed set are unchanged. The documentation
runner retains the 19 frozen cases, canonical observations, exact source/claim/patch bindings,
external environment checks, private isolated fixtures, and owned-group interruption cleanup.
Neither runner promotes an unobserved outcome: all current use cases remain UNPROVEN, and a
structural build/denial receipt cannot prove an execution that the runner did not observe.

`script/spec-coverage-audit` replaces the Python mention inventory. Its separation of test/case
mentions, fixture names, comments, binary files and symlinks remains an inventory rather than
behavioral verification. The original real-Git TCQ static/dynamic vectors are consumed by
`internal/frontierrepo/tcq_conformance_test.go`, including the independent legacy Python-claim
input and hostile XML/partial-tuple refusals; no Python code is executed. The public OCM writer's
existing Python-enumeration refusal remains unchanged.

The redundant Python CEM 0.1/0.2, LRF and TCQ drivers are retired in favor of the existing native
corpus suites plus the real-Git TCQ vectors. Frontier's Python derivation generator is retired;
hand-authored vectors and the independent native reference codec remain binding. Historical LRF
Python mismatches retain their failed status. No candidate-generated expectation replaces them.

The wheel-install first-run experiment is retired with the wheel. The dated blob-shard benchmark,
next-generation evidence-restoration script and September 8 unprivileged local-authority campaign
supervisor are historical-only tooling, retained through Git at `9ca27f9a`; their reports are not
rerun, rewritten, or promoted. Native archive integrity and the local-authority Go module tests
remain separate evidence and do not replace a native first-use or production qualification.
The shipped Python aider bridge is retired; the existing optional caller-provided alternative
retriever command remains external, with no claim of a native reimplementation of aider ranking.

The native batch-investigation supervisor uses audited cooperative lifecycle hooks. Each has an
allowance of at most one second, in addition to the normal two-second group-shutdown budget.
The startup hook observes only the launched leader's descendants; the shutdown hook joins its
bounded observer, checks retained PID/start identities before TERM and KILL, and reports observed
survivors or probe failures before any fallback. Hook error, panic or allowance exhaustion never
skips owned-group termination, reap or pipe drain. An exited leader can have unobserved reparented
children; that completeness remains explicitly unverified, never universal containment.

### Native experiment and regression closure

`experiments/cem-30x30` retains the seven preregistered gates using exact Go rational arithmetic,
closed blinded observation schemas, deterministic assignment, and hash-bound human task registry.
Synthetic gate outcomes remain `NOT_RUN`; the native scorer creates no human qualification claim.
Its frozen pass/failure fixtures and all eight schema documents are unchanged. Decimal elapsed
observations now use exact rational subtraction consistently with their admitted number schema.

`tests/README.md` maps the retired Python test-driver families to native suites. Gemini/OpenCode
boundary checks execute their actual JavaScript adapters with the selected host runtime. The
Codex/Claude wrappers now invoke the linked Go kernel, so legacy wrapper-to-Python IPC fault
injection is retired with that boundary; closed input, kernel protocol, authority and process
supervision checks remain. `script/dogfood-w12.sh` is retired as a Python/candidate migration-only
comparison. No retained historical failed or unrun result is promoted by these changes.

### Native host regression fixture and cleanup observations

The Gemini/OpenCode transport tests use an independently authored native fixture, built under
bounded process ownership. It emits fixed receipt fields, independently computes the canonical
hash, and supplies explicit tamper/hang cases. It is not the candidate implementation or a source
of frozen expectations. HTML characters, Unicode separators and literal escape sequences are
included in the canonical-hash checks. Valid cases have no timeout retry; production deadlines
remain unchanged.

A reproduced Gemini group-signal race now preserves unexpected cleanup errors as
`corvint-process-cleanup-unconfirmed` instead of throwing from output or timer callbacks. Only
`ESRCH`, or `EPERM` after the owned leader's observed exit, is treated as benign. Darwin also returns
`EPERM` for a group whose members have all exited but are not yet reaped, so an `EPERM` before the
leader's exit is observed is decided at close by a signal-0 probe of the group: only `ESRCH` confirms
cleanup, and a repeated `EPERM` stays unconfirmed. The adapter still
waits for close and pipe drain, except that after a termination it completes one grace after its group
decision even when a descendant holds an inherited pipe; it does not report uncertain cleanup as
successful containment.
Close is not group exit: a same-group descendant that ignores SIGTERM and closes its stdio outlives
it. Gemini and OpenCode now signal the owned group only while its leader is unreaped, deciding in a
`setImmediate` turn after libuv's reap batch and holding the event loop through the SIGTERM grace so
the group SIGKILL follows before Node can reap. After a reap
they only probe the group with signal 0, and a surviving descendant at a normal exit completes as
`corvint-process-cleanup-unconfirmed` rather than being signalled through a possibly reused group ID
(`AHI-050`, accepted by decision 0474, V1-0371).
The test supervisor composes caller cancellation with shutdown and includes an outer-supervisor
interruption regression proving its detached native descendant exits.

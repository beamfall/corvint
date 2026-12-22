# Gate ledger V0

Owner: Russell Lewis
Date: 2026-09-21
Requirement prefix: `GL-V0`
Intent status: accepted (owner instruction 2026-09-21)
Delivery status: implemented
Health: KEEP
Amendment status: GL-V0-002 and GL-V0-009 amendments accepted, decision 0511; GL-V0-050 accepted under the owner's standing auto-accept (2026-10-11; V1-0634); GL-V0-051 experimental under the standing lane auto-accept (2026-10-28; V1-2985); GL-V0-720 experimental under the standing lane auto-accept (2026-11-01; V1-3846); GL-V0-787 experimental under the standing lane auto-accept (2026-11-01; V1-4188); GL-V0-775, GL-V0-776 and GL-V0-785 experimental under the standing lane auto-accept (2026-11-01; V1-4160); GL-V0-786 experimental under the standing lane auto-accept (2026-11-01; V1-4194); GL-V0-3720 and GL-V0-788 experimental under the standing lane auto-accept (2026-11-01; V1-4193)
Authoritative inputs: `../../AGENTS.md` invariants 4 and 8 and its Verify block, the owner
instruction of 2026-09-21 that Corvint manage which gate work is already proven so parallel agents
stop repeating a full gate each, `go-only-cutover-v0.md` GOC-V0-010 for the receipt the gate
records, `affected-plan-v0.md` for the affected tier this ledger must not replace and for the
rules (a) to (d) whose index proves a resolved package's bound, and decision 0352 for the
per-package key (GL-V0-009).

## Agent digest
- Claim: `make gate` skips a step, or one resolved package, only when this user recorded a pass for byte-identical inputs, from any worktree, never narrowing a step.
- Status: accepted (owner instruction 2026-09-21; GL-V0-009 decision 0352; GL-V0-051 experimental, 2026-10-28) / implemented
- Exists: `tools/gate-ledger` (`run`, `go-test`, `plan`), the `ledger/STEP` targets in `Makefile`, `gate-affected-select -unresolved` and `-bounds`, `tools/gate-ledger/main_test.go`, the ledger-off branch of `script/gate-receipt_test.sh`.
- Blocked on: nothing (V1-0245 amendments accepted, decision 0511). The unresolved packages (`cmd/corvint` among them) rerun on any tree change; narrowing them is the affected tier's job, not this ledger's. Resolved packages key per package across worktrees (GL-V0-009), and a package the read-scope declaration bounds keys by its scope (GL-V0-050).
- Read next: Requirements; Non-goals; Trust boundary, limits, and failure modes; Unresolved.

## Human intent and scope

Several agents work on Corvint in parallel worktrees, and each one ran the whole of `make gate`
before every commit: 29 steps, of which `go-test` over 197 packages dominates. Almost all of that
work repeated a pass another worktree, or the same worktree a minute earlier, had already
established on identical content. Nothing recorded what had been proven, so nothing could refuse to
prove it again.

Measurable job: for one user on one host, run a gate step at most once per distinct content of the
inputs that step reads, across every worktree of the repository, and never let that skip weaken the
gate. A skipped step is one whose exact inputs a recorded pass already covers; every other step
runs unchanged.

The affected tier (`make gate-affected`, `affected-plan-v0.md`) answers a different question,
"which packages could this diff have changed?", and is gated by its own qualification before it can
stand in for a push gate. This ledger asks only "has this exact content passed this step before?"
and therefore needs no qualification: a hit is a replay of a recorded pass on the same bytes.

## Verified current state

At the base of this change, `Makefile` ran every step with `-count=1`, which discards Go's test
cache, so a rerun in the same worktree on the same content repeated every package. Measured on this
host, Go's test cache never hits across worktrees even with `-trimpath`, because its test log hashes
the absolute paths of files a test opens under the module root; cross-worktree deduplication must
therefore come from something keyed on content, not from Go's cache.
`gate-affected-select` indexes which packages read the tree without a literal bound (`runtime.Caller`,
`os.Getwd`, `..` to the root, git); 104 of 197 packages are unresolved by that index, and
`cmd/corvint` is one of them.

## Requirements

- `GL-V0-001`: A step MUST be skipped only when the ledger holds a pass whose key equals the key
  of the current run. The key MUST derive from the record schema, the step name, the ledger tool's
  own identity (its Go source digest and the pinned toolchain version), `GO_TEST_TIMEOUT`,
  `GOFLAGS`, the raw invocation values of `CORVINT_REQUIRE_NODE` and `CI`, and a digest of the step's declared inputs taken from the exact worktree content:
  tracked and untracked files with ignored files excluded, written as a Git tree through a private index so the
  repository index is never touched. Cached stat data or timestamps MUST NOT authorize content reuse.
  Tracked files remain included when ignored; ignored untracked files remain excluded.
  The key MUST NOT include the worktree path, branch, commit,
  host, user, or time, so that one recorded pass serves every worktree of this user. Every step's
  scope MUST include the gate's own tooling (`Makefile`, `go.mod`, `go.sum`, `script/`, `tools/`),
  so a change to how a step runs is a change to its inputs. Optional and mandatory Node
  runs MUST NOT share a key, including resolved package and unresolved whole-tree keys;
  unchanged environment values still hit. The Node-only host gate step uses whole-tree scope.
- `GL-V0-002`: (accepted, decision 0511) A whole-step record MUST be
  written only after that step exits zero. Resolved Go packages MUST instead be recorded individually
  after the batch exits, including on nonzero exit, only when a complete, valid `go test -json`
  stream proves a package-level pass with no test/package failure or build failure for that package.
  Every requested package MUST have a start and exactly one terminal package outcome; malformed,
  truncated, missing or contradictory outcomes (including unfinished ordinary tests or duplicate JSON
  fields) MUST refuse all package records from that batch. Every defined test2json/build event field,
  when present, MUST have its defined JSON type, including RFC3339 string `Time`, numeric `Elapsed`,
  and string `FailedBuild`; null or malformed typed fields MUST refuse all batch records. A non-empty
  `FailedBuild` MUST mark the event's `Package` failed, even when `FailedBuild` names a dependency; a subsequent
  package pass MUST refuse all batch records. Benchmark pass, skip or fail terminals MUST match a
  preceding run by exact name or, for benchmarks only, by removing a trailing numeric CPU suffix.
  Previously seen benchmark run names MUST remain eligible for repeated terminals without another
  run, with any failure remaining sticky. Exact run names MUST take precedence over CPU suffix matching. Benchmark
  runs MAY close with a `bench` event or the package terminal without individual test terminals;
  benchmark events MUST NOT close ordinary tests. Events MUST be bounded to 1 MiB and
  simultaneously active tests and benchmarks and remembered benchmark run names to 100000 each per
  package; exceeding any bound MUST refuse records.
  The ledger MUST pass the exit status through and forward decoded output and build diagnostics;
  JSON outcome capture is the only change to execution on a resolved-package miss. Failed packages
  MUST NOT be recorded. Unresolved packages retain whole-step recording.
- `GL-V0-003`: A step without a declared input scope MUST run and MUST NOT be recorded. A step
  declared `never` MUST always run; `go-archive-gate` is `never`, because GOC-V0-010 binds its
  witness to the HEAD the receipt names, which is not content the ledger keys on. A step declared
  `tree` MUST key on the whole worktree tree id.
- `GL-V0-004`: `ledger/go-test` MUST run every package `go test ./...` would run. Packages the
  affected-plan index lists as unresolved (`gate-affected-select -unresolved`) MUST run with
  `-count=1` under one record keyed on the whole tree id and the package list; every other package
  MUST run without `-count=1`, so Go's own test cache may answer it, with the same flags `make
  go-test` uses, under the per-package key of GL-V0-009. When the partition cannot be computed (no
  module path, `go list` or the index failing, a package outside the module), every package MUST
  run with `-count=1` under the tree key. A failing resolved batch MUST NOT stop the unresolved
  packages from running, so one run reports every failing package as `go test ./...` would; the
  step MUST then exit with the resolved batch's status. `make go-test` and `make gate-affected`
  MUST keep running with `-count=1` unchanged.
- `GL-V0-005`: The ledger MUST refuse to digest, and therefore run without recording, any
  worktree whose content `git status` cannot see fully: a tracked file marked skip-worktree or
  assume-unchanged, an ignored `.go` file outside `.`-, `_`- and `testdata` directories that the
  build would still compile, or any failing git command. These are the same refusals GOC-V0-010
  makes for the receipt.
- `GL-V0-006`: Records MUST live in a per-user directory (`CORVINT_GATE_LEDGER_DIR`, else
  `$XDG_CACHE_HOME/corvint/gate-ledger`, else `~/.cache/corvint/gate-ledger`) that is a plain
  directory owned by the caller with no group or world permission; any other directory MUST make
  every step run without recording. The directory MUST hold at most 4096 records, oldest pruned
  (amended by GL-V0-910 and GL-V0-911: 32768 records, pruned at most once per interval).
  A record the tool cannot parse, or whose schema or key does not match, MUST count as absent.
  Records are private derived state: nothing in Corvint's product path, ranking, learning,
  evidence, or authority MAY read them (`AGENTS.md` invariant 4).
- `GL-V0-007`: `CORVINT_GATE_LEDGER=off` MUST make every `ledger/STEP` target exactly `make
  STEP`, and `make STEP` on its own MUST stay unchanged. `gate-ledger plan STEP...` MUST print one
  HIT or RUN line per step and MUST NOT execute or record anything. The `gate` target MUST keep
  GOC-V0-010's wiring: `gate-receipt-clear` first, `script/gate-receipt record` last, and no step
  starting before the clear, including under `make -j`.
- `GL-V0-008`: Two runs of one key at once MUST execute the step once: the second MUST wait on a
  per-key lock and read the record the first wrote. A lock the tool cannot take MUST make the
  step run without recording. GL-V0-912 and GL-V0-913 govern the lock file's lifetime.
  (Amended by GL-V0-786, disabled for 1.0: the second run waits on the lock and then runs the step
  again, never reusing a pass recorded while it waited.)
- `GL-V0-009`: (accepted, decision 0511) A resolved package MUST run under its own key, step `go-test-package`, derived as
  GL-V0-001 derives every key from the package's import path and a digest of the worktree entries
  in its proven bound together with the gate tooling. The bound MUST be the union of every file
  `go list -deps -test` compiles or embeds into the package's test binary within the module and
  every worktree path whose change would select the package under `affected-plan-v0.md` rules (a)
  to (c), taken from the same index and relation `make gate-affected` uses
  (`gate-affected-select -bounds`); by construction of rule (d) that union covers every path a
  resolved package's tests can read. `-bounds` also binds a reached command's dependencies to
  packages whose tests alone run it. The record MUST state how the bound was proven: the `go
  list` file count, the path count per selector rule, and the number of entries digested. A
  package whose bound cannot be proven, because the selector attributes no path to it, `go list`
  does not list it, or `go list` names a file the worktree digest does not hold, MUST run in the
  same `go test` invocation and MUST NOT be recorded; when the bounds cannot be computed at all,
  every resolved package MUST run through Go's test cache unrecorded, as before this requirement.
  Resolved packages without a recorded pass MUST run in one `go test` invocation with the flags
  `make go-test` uses plus `-json` for outcome capture, each under its per-key lock (GL-V0-008).
  Each proven pass MUST be recorded independently under GL-V0-002, even if another package fails.
  An identical-input rerun MUST run only packages without a recorded pass and the unresolved set
  unless its whole-tree pass already exists. The record format MUST stay additive: `bound` is an optional
  field, and records without it keep matching.
- `GL-V0-050`: (accepted under the owner's standing auto-accept, 2026-10-11; V1-0634) A package
  that `.corvint/test-read-scopes.json` declares (`affected-plan-v0.md` AFP-V0-023) MUST NOT be
  listed by `gate-affected-select -unresolved` and MUST be a resolved package under GL-V0-009,
  exactly as the affected selector leaves it off rule (d). Its `-bounds` listing MUST add, as
  rule `declared`, every input path the declaration admits for it under the selector's
  `inReadScope`: the declaration file itself, any path in the package's subtree, and any path
  equal to or under a declared entry; the rules (a) to (c) bounds stay. Its key therefore covers
  its subtree, its declared entries and the declaration, and an unrelated tree change hits its
  record. The record's proof MUST name the declared path count. A declaration the selector
  cannot read exactly is an error in both listings, so the partition or the bounds are
  unavailable and every package runs as GL-V0-004 and GL-V0-009 already state; it never keys a
  package by a scope. Failure mode: a declared package whose tests read outside the declaration
  is the AFP-V0-023 hazard, enforced only by the full-CI Landlock wrapper, so the ledger shares
  that trust; it adds none. Rollback: drop `undeclaredUnresolved` and the declared bind in
  `internal/gateselect/select.go`; declared packages return to the tree key.
- `GL-V0-1920`: (experimental under the standing lane auto-accept, 2026-11-02; V1-4262; amends
  GL-V0-006) Pruning MUST tolerate concurrent writers and prunes of one ledger directory: a record
  globbed by one prune and removed by another before it is stat-ed MUST be skipped, and when fewer
  records survive than the bound, that prune MUST remove nothing. It MUST NOT panic or fail the
  step it follows. Failure mode before the change: the overflow `records[:len(records)-maxRecords]`
  went negative and `make gate` died with `slice bounds out of range [:-N]`. Rollback: revert the
  `overflow` guard; concurrent gates may again panic in `prune`.
- `GL-V0-051`: (experimental under the standing lane auto-accept, 2026-10-28; V1-2985; amends
  `GL-V0-003` for salted names) A `run` step named `NAME+SALT`, with a non-empty NAME and SALT,
  MUST key on NAME's declared scope with the whole step string, salt included, in the key, so
  one NAME run under different commands or environments keeps separate records and a different
  salt never hits. An undeclared NAME with a salt MUST key on the whole tree; an unsalted
  undeclared name still runs and records nothing (GL-V0-003), and `never` scopes still always
  run. `make batch-precheck` is the caller (`corvint-self-development-v0.md` `ASD-V0-042`).
- `GL-V0-720`: (experimental under the standing lane auto-accept, 2026-11-01; V1-3846; amends
  `GL-V0-005` for a scoped run) `gate-ledger go-test --packages LIST -- go test FLAGS` MUST run
  only the packages that LIST names. LIST is one or more `go list` patterns, separated by
  whitespace or commas. The run partitions them as GL-V0-005 partitions `./...`, prints
  `gate-ledger: SCOPE packages LIST` first, and adds `"scope":[...]` to each record it writes.
  The unresolved key already includes the package names, so a scoped run never matches a
  whole-tree record. When the `go list` or selector partition fails, it MUST fall back to one
  uncached run of LIST, not `./...`. An empty LIST, or a pattern that starts with `-`, MUST be
  refused with usage and exit 2 before anything runs. A LIST that partitions to no package (for
  example `./docs/...`) MUST fail with exit 1 and `gate-ledger: SCOPE packages LIST matches no
  packages to test` before anything runs, as `go test` fails with no packages to test. Without `--packages`, `go-test` behaves
  exactly as before. Design: the flag belongs to the tool, not to the Makefile, because
  `ledger/go-test` is pinned by `STR-V0-006`. A lane that changes three packages can now record
  a ledger run of only those, where before it needed a full-tree run of about 25 minutes.
  Non-goals: choosing the packages; a Makefile scope variable. Failure mode: a scope that
  leaves out an affected package does not test it. The SCOPE line and the record show what ran. Rollback: remove
  `--packages` and `record.Scope`; `go-test` then runs `./...` only.
- `GL-V0-600`: (experimental under the standing lane auto-accept, 2026-11-01; V1-3580, V1-4099) A
  scope entry MAY also be `@root` (every root-level path), `DIR/*.ext` (a glob whose `*` stays in
  one path component, through `path.Match`) or `@go` (every Go build input: any `*.go`, `go.mod`,
  `go.sum`, `go.work` or `go.work.sum` file, and every path below a directory that holds a `.go`
  file, so `//go:embed` targets and `testdata` count). `@go` MUST be computed from the same tree
  listing the key digests, so a new Go package directory widens the scope in that key. Failure
  mode: a Go reader that opens a path outside every Go package directory, the root and the step's
  other entries would hit when it should run; each GL-V0-601 scope therefore also names the step's
  own data directories, and `tooling` still adds `Makefile`, `go.mod`, `go.sum`, `script/` and
  `tools/`. Rollback: drop the three forms; a step using them then keys on fewer paths, so remove
  the GL-V0-601 entries in the same change.
- `GL-V0-601`: (experimental under the standing lane auto-accept, 2026-11-01; V1-3580, V1-4099)
  `selection-baseline-check` MUST be scoped `@go @root .github/cishards/
  benchmarks/selection-baseline/` and `capability-catalog-check` `@go @root docs/*.md`, the input
  lists `script/batch-precheck.sh` already declares for them (`corvint-self-development-v0.md`
  `ASD-V0-944`, `ASD-V0-051`), so the post-seal `make batch-precheck` whose only new paths are a
  CEM under `.corvint/changes/` or a `docs/build-log/` entry hits instead of repeating both checks.
  A change to any declared input, the checker's own source under `tools/` or `script/` included,
  and a different toolchain (the tool identity) MUST run the step. Measured on the WSL lane host
  (build log 2026-11-01-perf-w22): the post-seal rerun of `selection-baseline-check` went from
  221 s (a miss) to 2 s, and `capability-catalog-check` from 11 s to 2 s. Rollback: delete the two
  entries; both steps return to the whole-tree key of GL-V0-051.
- `GL-V0-770`: (experimental under the standing lane auto-accept (2026-11-02); V1-4194)
  `lane-scripts-test` MUST be scoped `script/ Makefile docs/DOGFOOD.md benchmarks/retained-data.tsv`,
  the inputs `script/batch-precheck.sh` declares for it (`LST_INPUTS`, `ASD-V0-640`), so a rebind
  rerun whose only new paths are a Go file, a spec, a CEM, a build log or another document hits
  instead of repeating the serial shell suite (about 85 s per run on the WSL lane host). A change
  to any declared input, the gate tooling under `tools/` or `go.mod`/`go.sum` included, MUST run
  the step. Failure mode: a lane script test that reads a path outside these inputs would hit when
  it should run; its Go calls build only fixture modules, and `ASD-V0-640` already skips the step on
  the same input list. Measured in build log 2026-11-02-bat-w43. Rollback: delete the entry; the
  step returns to the whole-tree key of GL-V0-051.

- `GL-V0-910`: (experimental under the standing lane auto-accept (2026-11-01; V1-4241); amends
  `GL-V0-006`) The directory MUST hold at most 32768 records, the oldest by modification time
  pruned. Design: a busy host writes about 370 records an hour, and 4096 records spanned only
  2026-11-01T13:47Z to 2026-11-02T00:28Z (about 11 h), so a pass from the morning was gone by
  night. 32768 records keep about 88 h at that rate (at least 72 h was asked). A record is about
  290 bytes, so the bound is about 9.5 MB of content, or about 128 MB counting 4 KiB filesystem
  blocks. Failure mode: a faster writer keeps proportionally fewer hours; nothing else changes.
- `GL-V0-911`: (experimental under the standing lane auto-accept (2026-11-01; V1-4241)) A record
  write MUST scan the directory to prune only when the file `prune.stamp` in it is missing or was
  last modified at least 5 minutes ago; the scan MUST touch `prune.stamp` first, then prune the
  records to GL-V0-910's bound and reclaim stale lock files (GL-V0-913). Every other write costs
  one `stat`. Between scans the directory may exceed the bound by the records written in one
  interval (about 31 at 370 an hour). Design: the former prune globbed and `lstat`ed every record
  on every write, about 32 ms per write on a full ledger, and would cost more at 32768 records.
  Failure modes: two writers that both see an old stamp both scan; removals are idempotent, so
  the only cost is one extra scan. A stamp that cannot be written leaves the scan to the next write.
- `GL-V0-912`: (experimental under the standing lane auto-accept (2026-11-01; V1-4241); amends
  `GL-V0-008`) The per-key lock MUST be the file `locks/KEY.lock` in a `locks` subdirectory of the
  ledger directory, a plain directory the tool creates with mode `0700`; a `locks` entry that is not
  a plain directory MUST make the lock unavailable. The holder MUST remove its lock file before
  releasing it. After `flock` succeeds, the acquirer MUST confirm that the path still names the
  file it locked (`lstat`, same device and inode) and otherwise MUST close it and open the path
  again, at most 8 times; after that the lock is unavailable and the step runs without recording
  (GL-V0-008). So a waiter that wakes on a removed file never runs beside a newer holder, a lock
  file that is a symlink cannot loop forever, and no lock file outlives its run. Design: older
  binaries (an older worktree's own `tools/gate-ledger`) still create `KEY.lock` at the top of the
  directory and never re-check the inode, so the new protocol uses a name they never touch.
  Failure modes: a holder killed before removal leaves one stale file, which GL-V0-913 reclaims.
  While an older binary and a newer one run the same key at once, they take different lock files
  and may both execute it; both write the same key by atomic rename, so the cost is one duplicate
  run, never a wrong record.
- `GL-V0-913`: (experimental under the standing lane auto-accept (2026-11-01; V1-4241)) A prune
  scan MUST remove each `locks/*.lock` file whose lock it can take without waiting, under the
  GL-V0-912 protocol (remove while holding, only when the path still names the locked file). A
  held lock MUST be left alone. The scan MUST NOT remove a top-level `KEY.lock`: an older acquirer
  that opened one before the scan locked it would flock the unlinked file while another older run
  created a new one, and the key would run twice. The leaked top-level files (8,397 of 12,493
  entries on the host of V1-4241) are removed once by the operator after no older binary can run:
  `find "$DIR" -maxdepth 1 -name '*.lock' -delete`.
- `GL-V0-914`: (experimental under the standing lane auto-accept (2026-11-01; V1-4241)) GL-V0-910
  to GL-V0-913 MUST NOT change a key, a record's bytes, or how a record is looked up: `key`,
  `digestKey`, `lookup` and the record encoding stay as they are, so every HIT and RUN decision
  for a retained record is unchanged.
- `GL-V0-787`: (experimental under the standing lane auto-accept, 2026-11-01; V1-4188) One run
  MUST read its working directory and environment only from the invocation it is given: `main`
  passes the process's (`os.Getwd`, `os.Environ`), and a test passes its fixture's. Every Git and
  `go` call, every executed step command (its directory, environment and PATH lookup), each
  environment lookup (`CORVINT_GATE_LEDGER`, `CORVINT_GATE_LEDGER_DIR`, `XDG_CACHE_HOME`, `HOME`,
  `GO_TEST_TIMEOUT`, `GOFLAGS`, `CORVINT_REQUIRE_NODE`, `CI`) and the private index's temporary directory (`TMPDIR`) come from
  it, the last entry of a repeated key winning as in `exec.Cmd.Env`. A run from `main` therefore
  behaves exactly as before, and two runs in one process share no cwd or env, so the tests run
  in parallel. Off Unix, command lookup and the temporary and home directories stay the
  process's: the ledger refuses its directory there and runs every step (GL-V0-005). Failure
  mode: an invocation built without a PATH finds no command, and the run refuses as an unfound
  command. Rollback: pass `processInvocation()` everywhere. Behaviour is then as before, and
  the tests go back to `t.Setenv` and `t.Chdir`.
- `GL-V0-775`: (experimental under the standing lane auto-accept, 2026-11-01; V1-4160; refines
  `GL-V0-051`) A scope entry `@test:DIR` MUST key the step on the gate tooling, the scope's other
  entries, every file `go list -deps -test ./DIR` compiles or embeds into DIR's test binary within
  the module, and every worktree path `.corvint/test-read-scopes.json` admits for DIR as GL-V0-050
  states it (the declaration, DIR's subtree, each declared entry and the paths under it). When
  that closure cannot be proven (DIR has no declaration, the declaration does not decode exactly,
  `go list` fails or names a file the worktree digest lacks) the step MUST key on the whole tree and
  print `gate-ledger: SCOPE @test:DIR unavailable: REASON; keyed on the whole tree`. It never
  narrows on a doubt; the declared-read trust is GL-V0-050's. Rollback: delete
  `tools/gate-ledger/test_scope.go` and call `inputs` from `key` again.
- `GL-V0-776`: (experimental under the standing lane auto-accept, 2026-11-01; V1-4160) The
  batch-precheck steps `shell-test-registration-check` and `go-version-pins-check`, each exactly one
  `go test -run PATTERN ./DIR` of a declared package, MUST be declared with `@test:DIR`, so a seal
  that adds only a CEM, or a lane edit outside the package's closure, reuses their pass instead of
  rerunning them on the whole-tree key of an undeclared salted name. The audit of the other
  undeclared salted steps, with each one's reason to stay tree-keyed, is in
  `docs/build-log/2026-11-01-csp-w33.md`. Rollback: drop `testScopes`; both return to the tree key.
- `GL-V0-785`: (experimental under the standing lane auto-accept, 2026-11-01; V1-4160) Every
  ledger name `script/batch-precheck.sh` keys a step under MUST be classified by one table test:
  either it declares a scope, and its key changes on an edit under each declared entry and not on
  a CEM-only change outside them, or it is undeclared (or `tree`), and its key changes on a
  CEM-only change, a build-log edit and a source edit, so no input dimension lies outside its key.
  The table MUST name every `DOC_GATE_TARGETS` and `EXTRA_TARGETS` entry, so a new step fails
  the test until it is classified. A declared scope's completeness (that the command reads
  nothing outside it) stays the declaring change's claim under GL-V0-001; the test proves the
  key follows the declaration. Rollback: delete `tools/gate-ledger/precheck_steps_test.go`.
- `GL-V0-786`: (experimental under the standing lane auto-accept, 2026-11-01; V1-4194)
  - `gate-ledger digest FILE` MUST write this worktree's digest (root, tree, entries or the
    GL-V0-005 refusal) as `corvint-gate-ledger-digest/1`.
  - A ledger process whose `GATE_LEDGER_SHARED_DIGEST` names such a file, and whose working
    directory is that file's root, MUST take its digest from the file instead of digesting the
    worktree. Its keys are then exactly the keys it would derive itself.
  - A missing, foreign, malformed or other-root file is ignored, and the process digests the
    worktree itself.
  - `gate-ledger digest FILE` MUST also create, or empty, the private stage `FILE.stage` (a
    directory of mode 0700 owned by this user, not a symlink), and refuse to write FILE when it
    cannot.
  - Every ledger process, on the shared digest or on its own, MUST digest the worktree immediately
    before it executes a step under a key and derive the step's key again from that digest. When
    it is the key, the process MUST do the same after the step passes. It MUST record the pass only
    when both keys equal the key it runs under, so the step's declared inputs before execution,
    after it and in the key are the same (`RECORD STEP skipped: its inputs changed before the step
    started ...` or `... while the step ran ...`). A write outside the declared inputs does not
    refuse the pass; a tree-keyed step compares the whole tree.
  - For `go-test` the checks bracket the one batch of resolved packages and compare the whole
    worktree with the tree the package keys were derived from, a superset of every package's bound
    (`RECORD go-test PKG skipped: the worktree moved ...`), so a batch that writes into the
    worktree records no package.
  - An input edited before the step starts therefore records no pass, even if the step restores
    it before returning or the edit is undone before `--verify` (A, B, A). Stated limit: an edit
    made and undone entirely inside one step's execution is not detected, nor one made after the
    check before the step and undone before the check after it.
  - Disabled for 1.0: post-lock-wait HIT reuse (always rerun). A process MAY reuse a pass only
    when its lookup before it takes the step's or package's lock finds it. A pass found by the
    lookup after it holds the lock, one another run recorded while this one waited, MUST NOT be
    reused. That pass was tested on the holder's tree, and this worktree may have moved after it
    was digested, so the process runs the step under the checks above (`RUN STEP: a pass for KEY
    recorded while this run waited for its lock is not reused`). This amends GL-V0-008: two
    concurrent runs of one key each execute the step.
  - A process on the shared digest MUST NOT write a pass into the ledger. A pass on an unmoved tree
    MUST be staged in `FILE.stage`, which no lookup, `plan` or other process reads, so no other
    run or worktree can reuse it before it is verified. A host where the stage cannot be proven
    private stages nothing.
  - `gate-ledger digest --verify FILE` MUST digest the worktree again. When the tree is unchanged,
    it MUST promote into the ledger each staged record of FILE's tree that is named by its own
    key, and empty the stage. When the tree moved, it MUST discard the stage, remove every record
    written under FILE's tree since FILE was written (those an earlier `--verify` promoted), and
    exit 1. No pass then stays keyed on content its step may not have read.
  - `script/batch-precheck.sh` keeps FILE and its stage in the run's private directory, which its
    EXIT, HUP, INT and TERM cleanup removes, so an interrupted run discards every unverified
    pass; a run killed outright leaves them where nothing reads them.
  - A `--verify` that exits non-zero MUST fail the batch-precheck run (`batch-precheck: FAIL the
    worktree changed during the run ...`, exit 1, no receipt), since a step may have reused or
    recorded a pass for content it did not read. The verify MUST run after the steps and again
    after every retry attempt, so a step that fails, edits an input and then passes its retry
    (FLAKY) fails the run too.
  - With ledger reuse on, `script/batch-precheck.sh` MUST write the digest once, after the
    repins, and export it to every step. It MUST hash every step's salt in one
    `git hash-object --no-filters --stdin-paths` call, checked against the per-step
    `git hash-object --stdin` form on the first salt, and run `--verify` after the steps.
  - The variable is outside the GO*, CGO_* and CORVINT_* prefixes the salt hashes, so the
    run-specific path never enters a key.
  - Measured in `docs/build-log/2026-11-01-csp-w33.md`.
  - `BATCH_PRECHECK_SHARED_DIGEST=off` keeps the per-step digest and salts; their keys are the same.
  - Rollback: unset the variable in `script/batch-precheck.sh`; each step digests itself again.
- `GL-V0-3720`: (experimental under the standing lane auto-accept, 2026-11-01; V1-4193; refines
  `GL-V0-775`) A scope entry `@deps:DIR` MUST add every file `go list -deps -test ./DIR`
  compiles or embeds, without requiring a read-scope declaration for DIR: the scope's other
  entries declare what the step reads. `@all` MUST select every worktree path; an entry
  `!PATTERN` MUST remove the paths it matches from `@all` only, and only a regular file (mode
  100644 or 100755) whose name has only `A-Za-z0-9._@+-` characters and no `.` or `..` component.
  Any other name or mode stays in the key, since a step's source walk may refuse the name or follow
  the link even where it never reads the content. A plain entry (a `*.ext` suffix, a
  `DIR/` prefix, a one-component `DIR/*.ext` glob or an exact path) MUST add paths. The gate
  tooling is always in the key. A closure that cannot be proven keys on the whole tree, as
  GL-V0-775 states. Rollback: drop the `@deps:`, `@all` and `!` branches of `scopedInputs`.
- `GL-V0-788`: (experimental under the standing lane auto-accept, 2026-11-01; V1-4193)
  - `shell-foreign-callers-check` MUST be declared as `@deps:internal/liveverify/affected/liverepo
    @all !*.md !*.json !*.jsonl !*.tsv .corvint/*.json` (the test moved there for V1-5201).
  - Why that is its full read set: `TestRepositoryShellForeignCallersComplete_TSP_V0_005` reads
    the tracked listing and every source-walk file except `.md`, `.json`, `.jsonl` and `.tsv`
    ones. The walk skips hidden directories. The shell plugin reads its `.sh` and
    foreign-source files there and under `.github`, plus the `.corvint/` declarations.
  - So a seal that adds only a CEM, a build-log edit or a `.tsv` regeneration reuses its pass.
    A shell script, a file naming one, a declaration, a new caller or an embedded file of the
    test closure reruns it.
  - Measured (Go test log of the real test, 2026-11-01): it opened no `.md`, `.json`, `.jsonl` or
    `.tsv` file except `.corvint/shell-foreign-callers.json` and
    `.corvint/shell-read-scopes.json`, and nothing under `.corvint/changes/`.
  - No read-scope declaration is added for `internal/liveverify/affected`: this test reads the
    whole tree, and a declaration would change the affected selector's and the confined CI
    shard's treatment of every test in that package.
  - Failure mode: a later edit that makes the test read a `.md` or `.json` file outside
    `.corvint/` must update this scope.
  - Rollback: delete the entry; the step returns to the whole-tree key.

- `GL-V0-9500`: (accepted under the owner's standing auto-accept (2026-10-11); V1-2211)
  Full-capacity retention and concurrent-prune tests may overlap only with private ledger
  directories and after serial lock-hook tests finish. Keep the production capacity, writer
  count, iteration count and every existing assertion. Compare three whole-package runs before
  and after with the same command. Rollback removes only their parallel scheduling.
  The concurrent-prune fixture may link identical immutable filler bytes inside its private
  temporary directories: pruning only unlinks names and writer keys remain disjoint. Keep
  every directory entry and use ordinary writes when links are unavailable; no inode or
  timestamp-order assertion may depend on this sharing. Rollback restores individual writes.

## Non-goals and simpler baseline

The simpler baseline is the state before this change: every gate run repeats every step, and Go's
test cache is discarded by `-count=1`. It is correct and slow, and it is still what CI runs.

This ledger never narrows a step: a miss runs the same command `make STEP` runs, over the same
inputs. It is not the affected tier and does not replace it; the only principled way to run fewer
packages for a tree change is `affected-plan-v0.md`, with its own qualification. It does not share
records between users or hosts, does not run in CI, does not key unresolved packages per package
(their reads have no proven bound; see Unresolved), and does not change what the GOC-V0-010 receipt means: a
receipt still says every step passed for the HEAD the run started at, whether a step's pass was
executed or replayed from a record keyed on identical content.

## Trust boundary, limits, and failure modes

The tool reads the worktree through git, writes a temporary private index and the per-user record
directory, and spawns the step's command. It reads no record as an instruction: a record is a key,
a tree id, a time, a host and a package list, and only key equality matters.

The record directory is the trust boundary (owner decision 2026-10-04, V1-0744). `GL-V0-006`
admits only a plain directory owned by the caller with no group or world permission. Any process
able to write a record there already runs as the owner, including an agent session, and could write
a complete record as easily as one that carries only `schema` and `key`. A stricter `lookup`
(strict decoding, a byte bound, or every field required) would therefore reject stray files but
would not stop forgery, so it is not required. `record` writes by atomic rename, so the tool never
leaves a partial record of its own. A replayed pass is exactly as trustworthy as the owner's
account. Records stay out of every product path under `GL-V0-006`.

| Failure | Behavior |
|---|---|
| No recorded pass for the key | run, record on exit zero (GL-V0-001, GL-V0-002) |
| The step exits non-zero | pass the status through, no whole-step record; resolved package passes may record (GL-V0-002) |
| The step has no declared scope, or is `never` | run, no record (GL-V0-003) |
| A salted step `NAME+SALT` whose NAME has no declared scope | keyed on the whole tree with the salt (GL-V0-051) |
| skip-worktree or assume-unchanged entry, ignored compiled `.go`, git failure | run, no record (GL-V0-005) |
| Ledger directory absent, shared, symlinked, or another user's | run, no record (GL-V0-006) |
| Record unreadable or mismatched | treated as absent (GL-V0-006) |
| Partition unavailable for `go-test` | every package with `-count=1` under the tree key (GL-V0-004) |
| Bounds unavailable for `go-test` (selector, `go list`, module path or digest failing) | resolved packages through Go's test cache, no record (GL-V0-009) |
| A resolved package's bound cannot be proven | runs in the resolved batch, no record (GL-V0-009) |
| One package of the resolved batch fails | the unresolved packages still run; status through, record only individually proven passes (GL-V0-002, GL-V0-004, GL-V0-009) |
| Malformed or partial resolved JSON stream | forward output and status, no package records (GL-V0-002) |
| Per-key lock unavailable | run, no record (GL-V0-008) |
| A pass recorded while the run waited on the per-key lock | run again, record only under the GL-V0-786 checks (disabled for 1.0, GL-V0-786) |
| `CORVINT_GATE_LEDGER=off` | every step runs as `make STEP`, nothing printed by the ledger (GL-V0-007) |

Limits. The ledger costs one worktree digest per step, about half a second on this repository, so
a full gate whose every step hits still spends roughly twenty seconds in digests and `go run`
start-up; that is the price of computing each key from content rather than trusting a cached
plan. The unresolved packages key on the whole tree, so any tree change reruns all of them; with
`cmd/corvint` unresolved, that is most of the suite's wall time. A step whose scope is declared
too narrowly would hit when it should run; every declared scope therefore errs wide (`tree` where
a script reads paths the declaration cannot enumerate), and the scope table is inputs to every
key, so widening a scope invalidates its records. The per-package bounds cost one selector index
and one `go list -deps -test` per `ledger/go-test`, about three and a half seconds on this
repository (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md`, 2026-09-22). A bound errs wide the same way a scope does: rule (c)
attributes every path a package's string literals name, so a package holding a broad path token
(`docs/`, `internal/`) is keyed on hundreds of paths and reruns more often than its tests need,
never less. A package at the module root encloses every path under rule (b) and therefore reruns
on any change. Tests that read the tree through git or the environment rather than a literal are
unresolved by rule (d) and stay on the tree key; a resolved package whose test reads a path no
literal names is outside rule (d)'s promise, not a gap this ledger can detect.

## Acceptance criteria and testing matrix

`tools/gate-ledger/main_test.go` runs the tool inside a fixture repository with a private ledger
directory; `internal/gateselect/select_test.go` covers the `-unresolved` listing;
`script/gate-receipt_test.sh` covers the gate wiring with the ledger off.

| Requirement | Evidence |
|---|---|
| GL-V0-9500 | `TestPruneKeepsTheNewestRecords`, `TestPruneSurvivesConcurrentPrunes`; whole-package timings in `docs/build-log/2026-11-05-slowperf.md` |
| GL-V0-001 | `TestRunStepSkipsOnlyRecordedIdenticalInputs`: a rerun on identical content hits, a change outside the scope still hits, a change inside the scope runs; `TestRunStepRecordsFromLinkedWorktree`: a pass recorded in a `git worktree add` checkout hits from the main worktree; `TestWorktreeDigestIgnoresCachedStat`: same-size restored-time edits miss even with a newer index; `TestWorktreeDigestPreservesMembershipAndPaths`: tracked/ignored/staged/intent-to-add membership, executable/symlink modes and NUL-safe paths; `TestWorktreeDigestWithoutIndex`: unborn worktree |
| GL-V0-002 | `TestRunStepSkipsOnlyRecordedIdenticalInputs`: a step exiting 3 returns 3 and records nothing; `TestGoTestPartialPassRerun`: a failed package never records, passed packages hit on a same-tree rerun while failed and unresolved packages run; `TestPackageOutcomesRefusesIncomplete`: partial, malformed and contradictory streams refuse records; `TestPackageOutcomesRefusesUnfinishedTestsAtTerminal`: unfinished ordinary tests at package pass, fail or skip refuse all batch records even alongside benchmarks; `TestPackageOutcomesAcceptsBenchmarkRuns`: framed benchmarks and subbenchmarks close at package termination, and bench events close benchmark runs; `TestPackageOutcomesBenchmarkFailure`: benchmark failure never records that package; `TestPackageOutcomesRepeatedBenchmarkTerminals`: repeated terminals without another run preserve unrelated passes and cannot undo a benchmark failure; `TestPackageOutcomesRefusesMalformedFieldTypes`: malformed types and nulls refuse all records; `TestPackageOutcomesAcceptsTypedFields`: valid timing, build and metadata fields are accepted; `TestPackageOutcomesAcceptsNonTerminalEvents`: Go metadata and benchmark output do not terminate ordinary tests or packages; `TestRunPackagesRefusesPartialOutput`: refusal reaches the record-writing boundary |
| GL-V0-003 | the same test: an undeclared step runs and records nothing; `plan` reports `go-archive-gate: always runs` |
| GL-V0-004 | `TestGoTestFallsBackToOneUncachedRun`: the fallback passes `-count=1 ./...` and hits on an identical tree; `TestGoTestRunsUnresolvedAfterResolvedFailure`: a resolved batch exiting 3 still runs and records the unresolved packages, and the step exits 3; `TestUnresolvedPackagesListsRootLocators`: the partition's input; measured partition on this repository in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md` |
| GL-V0-005 | `TestRunStepRefusesWhatItCannotDigest`: skip-worktree, assume-unchanged and an ignored `build/build.go` run and record nothing; `TestWorktreeDigestImportFailureRunsWithoutRecord`: private import failure runs without recording and removes the private index/lock |
| GL-V0-006 | the same test: a `0755` ledger directory runs and records nothing |
| GL-V0-007 | the same test: `CORVINT_GATE_LEDGER=off` runs silently; `TestRunStepSkipsOnlyRecordedIdenticalInputs`: `plan` leaves the run count unchanged; `script/gate-receipt_test.sh` ordering probe through the `ledger/` targets |
| GL-V0-008 | `lock` in `tools/gate-ledger/main.go`, flock per key; the second lookup after acquisition (`afterLock`) never reuses (GL-V0-786); inspection; `TestLockRemovesItsFileAndExcludesARacer`; `TestLockWaiterRerunsAStepWhosePassWasRecordedWhileItWaited_GLV0786` |
| GL-V0-910 | `TestPruneKeepsTheNewestRecords`: a ledger over the bound keeps exactly the newest 32768 |
| GL-V0-911 | `TestPruneScansOncePerInterval`: a fresh stamp skips the scan, an old or missing stamp scans and touches it; `BenchmarkRecordFullLedger` before and after in build log 2026-11-01-glc-w34 |
| GL-V0-912 | `TestLockRemovesItsFileAndExcludesARacer`: a waiter provably holding the removed file's descriptor, with a newer holder forced in before it re-checks, reopens instead of running beside it, and no `.lock` remains; `TestLockGivesUpOnASymlink`: a symlinked lock file makes the lock unavailable after the bounded retries |
| GL-V0-913 | `TestPruneReclaimsOnlyFreeLockFiles`: free `locks/` files go, a held one and every top-level legacy `KEY.lock` stay |
| GL-V0-914 | `TestRecordBytesUnchanged`; the existing GL-V0-001 and GL-V0-009 hit tests |
| GL-V0-009 | `TestGoTestKeysResolvedPackagesPerPackage`: three resolved packages record with a `bound` proof, hit from a `git worktree add` checkout, an edit to a package's source reruns it and its dependent while a reader package hits, an edit to a path a test literal names reruns only that reader, an edit outside every nested bound hits; `TestPackageBoundsAttributesResolvedPackages`: the `-bounds` listing per rule and the unresolved reason; `TestPackageBoundsFollowTestOnlyRunners`: a command only a test runs binds its dependencies; `TestPathMatcherAgreesWithNamesPath`: the batched rule (c) matcher equals `namesPath`; measured cross-worktree hit in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md` (2026-09-22) |
| GL-V0-050 | `TestGoTestKeysDeclaredPackagesByTheirScope`: a declared `os.Getwd` package records per package, hits after an edit outside its scope, reruns after an edit under a declared entry or to the declaration, and an invalid declaration keys nothing by scope; `TestDeclaredPackagesAreBoundByTheirScope`: `-unresolved` omits the declared locator and keeps the undeclared one, `-bounds` lists its `declared` paths, and an invalid declaration is an error in both; both fail before the change |
| GL-V0-051 | `TestRunStepKeysSaltedStepsByBaseScope`: `NAME+SALT` records, hits after a change outside NAME's scope, a different salt runs, an undeclared salted name records on the whole tree and reruns after any change, an unsalted undeclared name records nothing |
| GL-V0-1920 | `TestPruneSurvivesConcurrentPrunes`: concurrent writers that each record and prune an over-full ledger never panic; `TestOverflowNeverSlicesBelowZero`: fewer survivors than the bound prune nothing |
| GL-V0-600 | `TestInScopeBatchPrecheckForms`: `@root` matches a root file only, `docs/*.md` matches a top-level docs page but not a build-log entry or another extension, `@go` matches a Go file, a `testdata` file under a Go package, a nested `go.sum` and a data file beside a `.go` file, and not a workflow, a CEM, a build-log entry or a non-Go directory |
| GL-V0-601 | `TestRunStepKeysBatchPrecheckScopes`: both steps hit after a new CEM or build-log entry and run after a change to a Go file, an embedded `testdata` file, `go.mod`, a root file or `script/`; `selection-baseline-check` runs after a cost-table or change-set edit and hits after a docs page edit, `capability-catalog-check` the reverse; measured hit on WSL (build log 2026-11-01-perf-w22) |
| GL-V0-770 | `TestRunStepKeysLaneScriptsScope`: `lane-scripts-test+SALT` hits on an unchanged tree and after a CEM, build-log, spec, Go or decision edit, and runs after a change to a script, the `Makefile`, `docs/DOGFOOD.md` or `benchmarks/retained-data.tsv`; measured hit on WSL (build log 2026-11-02-bat-w43) |

## Traceability

| Requirement | Implementation | Evidence |
|---|---|---|
| GL-V0-001 | `key`, `inputs`, `worktreeDigest`, `tooling`, `scopes` in `tools/gate-ledger/main.go` | `TestRunStepSkipsOnlyRecordedIdenticalInputs`; `TestRunStepRecordsFromLinkedWorktree` |
| GL-V0-002 | `runStep`, `runPackages`, `packageOutcomes`, `execute` | `TestRunStepSkipsOnlyRecordedIdenticalInputs`; `TestGoTestPartialPassRerun`; `TestPackageOutcomesRefusesIncomplete`; `TestPackageOutcomesRefusesUnfinishedTestsAtTerminal`; `TestPackageOutcomesAcceptsBenchmarkRuns`; `TestPackageOutcomesBenchmarkFailure`; `TestPackageOutcomesRepeatedBenchmarkTerminals`; `TestPackageOutcomesRefusesUnmatchedBenchmarkTerminals`; `TestPackageOutcomesRefusesFailedBuildPass`; `TestPackageOutcomesRefusesMalformedFieldTypes`; `TestPackageOutcomesAcceptsTypedFields`; `TestRunPackagesRefusesPartialOutput` |
| GL-V0-003 | `scopes`, `key` | `TestRunStepSkipsOnlyRecordedIdenticalInputs` |
| GL-V0-004 | `goTest`, `partition`; `unresolvedPackages` in `internal/gateselect/select.go`; `GO_TEST_FLAGS` and `ledger/go-test` in `Makefile` | `TestGoTestFallsBackToOneUncachedRun`; `TestGoTestRunsUnresolvedAfterResolvedFailure`; `TestUnresolvedPackagesListsRootLocators` |
| GL-V0-005 | `worktreeDigest`, `hasFlaggedEntry`, `compiledIgnored` | `TestRunStepRefusesWhatItCannotDigest` |
| GL-V0-006 | `ledgerDirectory`, `lookup`, `record`, `prune`; `ownedByInvokingUser` in `tools/gate-ledger/platform_unix.go` (`platform_other.go` refuses the directory on non-Unix hosts) | `TestRunStepRefusesWhatItCannotDigest` |
| GL-V0-007 | `open`, `plan`; the `ledger/%` targets and their `off` branch in `Makefile` | `TestRunStepRefusesWhatItCannotDigest`; `script/gate-receipt_test.sh` |
| GL-V0-008 | `lock`; `lockExclusive` in `tools/gate-ledger/platform_unix.go` (`platform_other.go` fails the lock on non-Unix hosts) | inspection |
| GL-V0-910 | `maxRecords`, `prune` in `tools/gate-ledger/main.go` | `TestPruneKeepsTheNewestRecords` |
| GL-V0-911 | `record`, `prune`, `pruneStamp`, `pruneInterval` | `TestPruneScansOncePerInterval`; `BenchmarkRecordFullLedger` |
| GL-V0-912 | `lock`, `locksDir`, `sameFile`, `maxLockAttempts`, `lockHook` | `TestLockRemovesItsFileAndExcludesARacer`; `TestLockGivesUpOnASymlink` |
| GL-V0-913 | `reclaimLocks` | `TestPruneReclaimsOnlyFreeLockFiles` |
| GL-V0-914 | `key`, `digestKey`, `lookup`, `record` unchanged in encoding | `TestRecordBytesUnchanged` |
| GL-V0-009 | `packageKeys`, `packageKey`, `selectorBounds`, `listedFiles`, `runPackages`, `digestKey` in `tools/gate-ledger/main.go`; `packageBounds`, `attribute`, `attributeStructure` in `internal/gateselect/select.go` and `pathMatcher` in `internal/gateselect/readers.go` | `TestGoTestKeysResolvedPackagesPerPackage`; `TestPackageBoundsAttributesResolvedPackages`; `TestPackageBoundsFollowTestOnlyRunners`; `TestPathMatcherAgreesWithNamesPath` |
| GL-V0-050 | `undeclaredUnresolved`, `packageBounds`, `unresolvedPackages` in `internal/gateselect/select.go`; the declared proof count in `packageKey`, `tools/gate-ledger/main.go` | `TestGoTestKeysDeclaredPackagesByTheirScope`; `TestDeclaredPackagesAreBoundByTheirScope` |
| GL-V0-051 | `key` in `tools/gate-ledger/main.go`; the ledger wrapper in `script/batch-precheck.sh` | `TestRunStepKeysSaltedStepsByBaseScope`; `make batch-precheck-test` |
| GL-V0-1920 | `prune` and `overflow` in `tools/gate-ledger/main.go` | `TestPruneSurvivesConcurrentPrunes`: 32 writers record then prune an over-full ledger and none panics (it panicked with `[:-2]` before the change); `TestOverflowNeverSlicesBelowZero` |
| GL-V0-720 | `run` and `goTest` `--packages`, `partition` and `record.Scope` in `tools/gate-ledger/main.go` | `TestGoTestScopedPackages`: only the listed package runs, the SCOPE line prints, each record carries the scope, an empty list or a `-x` pattern refuses with exit 2, and a list that matches no package fails with exit 1 |
| GL-V0-600 | `goScope`, `rootScope`, `goDirectories`, `goInput`, `inScope` and `inputs` in `tools/gate-ledger/main.go` | `TestInScopeBatchPrecheckForms` |
| GL-V0-601 | the `selection-baseline-check` and `capability-catalog-check` entries of `scopes` in `tools/gate-ledger/main.go` | `TestRunStepKeysBatchPrecheckScopes`; build log 2026-11-01-perf-w22 |
| GL-V0-787 | `invocation`, `processInvocation`, `command`, `getenv` in `tools/gate-ledger/main.go`; `lookPath`, `tempDir`, `userHomeDir` in `tools/gate-ledger/invocation_unix.go` and `invocation_other.go` | Every test in `tools/gate-ledger/main_test.go` runs on a per-test invocation with `t.Parallel`, except `TestWorktreeDigestImportFailureRunsWithoutRecord`, which stays serial because it writes and execs a `git` wrapper. That test finds the wrapper through the invocation's PATH and its private index through the invocation's TMPDIR, and passes only if both are honoured. `TestRunStepRefusesWhatItCannotDigest` (`CORVINT_GATE_LEDGER=off` from the invocation); `TestRunStepRecordsFromLinkedWorktree` (the invocation's directory). `-race` is clean. Package 7.6-8.1 s → 2.3-2.5 s (build log `docs/build-log/2026-11-01-tsf-w33.md`) |
| GL-V0-770 | the `lane-scripts-test` entry of `scopes` in `tools/gate-ledger/main.go` | `TestRunStepKeysLaneScriptsScope`; build log 2026-11-02-bat-w43 |
| GL-V0-775 | `scopedInputs`, `testClosure`, `readTestScopes`, `inTestReadScope` in `tools/gate-ledger/test_scope.go`; `listedFilesFor` in `tools/gate-ledger/main.go` | `TestRunStepKeysTestScopeOnPackageClosure`: a CEM-only change, a build-log edit and an unrelated package edit hit; a subtree, dependency source, embedded file, declared entry or declaration edit reruns; `TestRunStepTestScopeFallsBackToTheTree`: an undeclared package, an unknown member, a wrong profile and a `..` entry key on the tree with the reason printed |
| GL-V0-776 | `testScopes` in `tools/gate-ledger/test_scope.go` | `TestDeclaredTestScopesNameOnePackage`: each declared step's Makefile recipe is one go test of its package; the batch-precheck REUSE lines in `docs/build-log/2026-11-01-csp-w33.md` |
| GL-V0-785 | `precheckLedgerNames` in `tools/gate-ledger/precheck_steps_test.go` | `TestPrecheckLedgerNamesAreComplete_GLV0785` (every `DOC_GATE_TARGETS` and `EXTRA_TARGETS` entry is classified); `TestEveryPrecheckStepDeclaresOrKeysOnTheTree_GLV0785` (each declared step's key follows its entries and ignores a CEM-only change; each undeclared step's key changes on a CEM, build-log and source edit) |
| GL-V0-786 | `openShared`, `digestCommand`, `forgetSince`, `stepMoved`, `treeMoved`, `promoteStaged`, `discardStaged`, `privateStage` in `tools/gate-ledger/shared_digest.go`, the stage branch of `record`, the before and after `stepMoved` checks of `runStep` and the `treeMoved` checks of `runPackages`, and `afterLock` in `tools/gate-ledger/main.go`; `salt_input`, the shared digest, salt batch and `--verify` in `script/batch-precheck.sh` | `TestSharedDigestKeysEqualOwnDigest_GLV0786` (shared keys equal own keys for declared, salted, tree, `@test:` and unscoped steps; other-root, foreign and malformed files are ignored); `TestSharedDigestVerifyForgetsRecordsOfAMovedTree_GLV0786`; `TestSharedDigestStagesPassesUntilVerify_GLV0786` (a concurrent consumer on its own or another run's digest finds no unverified pass; an abandoned stage is never promoted; verify promotes); `TestSharedDigestRefusesAPassWhoseTreeMovedDuringTheStep_GLV0786` (an edit between the digest and the step, undone before verify, records nothing); `TestSharedDigestRefusesAPassOfAnEditRestoredBeforeTheStepReturns_GLV0786` (an edit before the step that the step restores before it returns is neither staged nor promoted); `TestOwnDigestRefusesAPassWhoseInputChangedWhileTheStepRan_GLV0786` (V1-4547: on its own digest, a step that edits an input records nothing, and the restored input runs again; an untracked write outside the inputs still records); `TestRunStepSkipsOnlyRecordedIdenticalInputs` (a step writing an untracked file outside its inputs records, red with the whole tree compared); `TestOwnDigestRefusesAPassOfAnEditRestoredBeforeTheStepReturns_GLV0786` (on its own digest, an edit made once the step holds its lock and restored by the step records nothing); `TestGoTestRecordsAPackagePassOnlyOnAnUnmovedTree_GLV0786` (a resolved package records nothing for an edit before the batch that the batch restores, or for an edit made by the batch); `TestLockWaiterRerunsAStepWhosePassWasRecordedWhileItWaited_GLV0786` and `TestLockWaiterRerunsAPackageWhosePassWasRecordedWhileItWaited_GLV0786` (a run that digested A and provably waited on a held lock, whose worktree moved to B while the holder recorded A, runs the step or package instead of reusing that pass); `make batch-precheck-test` 4b (the ledger holds no pass while the serial step runs and the verify promotes the staged ones; a run interrupted by TERM exits 143 and leaves no pass, so its rerun reuses nothing; an always-run step that edits the tree while another step reuses fails the run, writes no receipt for HEAD, red with the failure check disabled; a step whose retry edits the tree and passes fails the run, red without the per-retry verify); the batch-precheck spawn counts and the per-step `plan` HIT check in the build log |
| GL-V0-3720 | `scopedInputs`, `matchesScope` and `testClosure`'s undeclared mode in `tools/gate-ledger/test_scope.go` | `TestRunStepKeysDepsAndAllScope_GLV03720` |
| GL-V0-788 | the `shell-foreign-callers-check` entry of `testScopes` | `TestRunStepKeysDepsAndAllScope_GLV03720` (CEM, build-log and `.tsv` edits hit; a script, a caller, the declaration, a new caller, an embedded `.json`, an excluded-suffix name with a backslash or a space, and a symlink rerun); `TestDeclaredTestScopesNameOnePackage`; the test-log read audit in `docs/build-log/2026-11-01-csp-w33.md` |

## Rollout, rollback, and drift

The ledger is on from the commit that introduces it, and the first gate on any tree records rather
than hits. Rollback is `CORVINT_GATE_LEDGER=off` for one run, or removing the `ledger/` targets
and restoring `gate: gate-receipt-clear $(GATE_STEPS)`; records are derived state and can be
deleted at any time.

Drift rules. A new `GATE_STEPS` member without a `scopes` entry runs and is never recorded
(GL-V0-003), so forgetting the table costs time, never correctness; adding the entry is the
follow-up. A step that starts reading a path its scope does not name must widen its scope in the
same change. The tool identity in every key includes the tool's own source, so a change to the
scope table or the key derivation invalidates every record.

## Unresolved

- `cmd/corvint` is unresolved because of one `os.Getwd` in its dogfood recording; bounding that
  read would move the largest package under a per-package key (GL-V0-009) and let it hit across
  worktrees.
- A resolved batch is recorded package by package but run as one `go test` invocation, so one
  failing package leaves every package of the batch unrecorded; recording the packages `go test`
  reported as `ok` would need the tool to parse test output, which it does not do.
- The receipt records a pass whose steps may have been replayed; whether the receipt should name
  the records it replayed from is not decided here.

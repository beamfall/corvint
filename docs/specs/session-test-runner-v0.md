# Session Test Runner V0

Owner: Russell Lewis
Date: 2026-10-11
Requirement prefix: `STR-V0`
Intent status: accepted (decision 0524; V1-0040); STR-V0-050..060 accepted under the owner's standing auto-accept (2026-10-11; V1-1579; GitHub #1022; V1-1613, V1-1584, V1-1583, V1-1257, V1-2129); STR-V0-061 accepted under the owner's standing lane auto-accept (2026-10-11; V1-2708), amending STR-V0-002; STR-V0-062 accepted under the owner's standing lane auto-accept (2026-10-11; V1-2808); STR-V0-063 accepted under the owner's standing lane auto-accept (2026-10-11; V1-2806), amending STR-V0-002 and the test-level selection non-goal; STR-V0-069 accepted under the owner's standing lane auto-accept (2026-10-11; V1-2988); STR-V0-064 experimental under the owner's standing lane auto-accept (2026-10-11; V1-2980); STR-V0-173 and STR-V0-174 experimental under the owner's standing lane auto-accept (2026-10-11; V1-3149, V1-3155); STR-V0-800 experimental under the owner's standing lane auto-accept (2026-10-11; V1-3382)
Delivery status: implemented for the runner, `corvint test` (V1-1257 under decision 0544 item 6: promotion measurements in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-16-v1-1257-str-v0-promotion-evidence.md`, executable STR-V0-004, STR-V0-011, STR-V0-058 and STR-V0-059 evidence in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-19-V1-1257-str-v0-runner-promotion.md`); the CI call site stays experimental and shadow-only, and balanced and measured placement stay experimental and unpromoted
Health: KEEP
Authoritative inputs: V1-0040 owner request (2026-09-19 recommendation, widened 2026-10-11);
`docs/specs/affected-plan-v0.md` (AFP-V0-011..013, 022, 023, 028..030, 041);
`docs/specs/live-proof-carrying-verification-v0.md` (LPCV-V0-021..026);
`docs/specs/go-live-test-provider-v0.md`; AGENTS.md invariants 2, 3, 4, 7 and 8.

## Agent digest
- Claim: `corvint test` plans from the diff, runs only selected tests through runner adapters, shards deterministically, and falls back alike locally and in CI.
- Status: accepted (decision 0524; V1-0040); STR-V0-050..060 accepted under the owner's standing auto-accept (2026-10-11; V1-1579; GitHub #1022; V1-1613, V1-1584, V1-1583, V1-1257, V1-2129); STR-V0-061 accepted under the owner's standing lane auto-accept (2026-10-11; V1-2708), amending STR-V0-002; STR-V0-062 accepted under the owner's standing lane auto-accept (2026-10-11; V1-2808); STR-V0-063 accepted under the owner's standing lane auto-accept (2026-10-11; V1-2806), amending STR-V0-002 and the test-level selection non-goal; STR-V0-069 accepted under the owner's standing lane auto-accept (2026-10-11; V1-2988); STR-V0-064 experimental under the owner's standing lane auto-accept (2026-10-11; V1-2980); STR-V0-173 and STR-V0-174 experimental under the owner's standing lane auto-accept (2026-10-11; V1-3149, V1-3155); STR-V0-800 experimental under the owner's standing lane auto-accept (2026-10-11; V1-3382)/implemented for the runner, `corvint test` (V1-1257 under decision 0544 item 6: promotion measurements in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-16-v1-1257-str-v0-promotion-evidence.md`, executable STR-V0-004, STR-V0-011, STR-V0-058 and STR-V0-059 evidence in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-19-V1-1257-str-v0-runner-promotion.md`); the CI call site stays experimental and shadow-only, and balanced and measured placement stay experimental and unpromoted
- Exists: `corvint test` (`cmd/corvint/test.go`, `internal/sessiontest`), behind `make gate-affected` through `script/gate-affected-corvint.sh` (slice 3; `script/gate-affected.sh` stays as the rollback); in CI a shadow `--profile ci --dry-run` step beside the deciding driver `tools/corvint-pr-tests` with `tools/gate-affected-select`, built from its own pin `CORVINT_TEST_SHADOW_SOURCE` (AFP-V0-047) while the driver pins stay empty, so it plans and retains each PR shard's selection without deciding; `.github/cishards` (complete-universe partition and test slices), `cmd/corvint-go-test-provider` (experimental Go execute provider); `corvint test shards` and `--placement measured` (STR-V0-050..057, experimental: a duration-balanced shard plan from retained full-run cost tables, optionally carrying AFP-V0-041 test slices, executed locally only); `tools/ci-shard-costs refresh --history` retains each refreshed table as a dated, count-bounded file (STR-V0-056).
- Blocked on: nothing for the runner, which is implemented (STR-V0-004's versioned capability manifest: TestSTRV0004AdapterCapabilityManifest, TestSTRV0058AdapterManifestVersionPinned, TestSTRV0059ReceiptBindsAdapterManifestVersion; STR-V0-011: TestSTRV0011ReceiptsHaveNoOtherReader); CI narrowing waits for the AFP-V0-029 shadow bar (met at 2026-10-14T17:59:52Z, NOT MET again at 1/5 failing rows on 2026-10-16) and V1-0812 before `corvint test` decides or narrows anything in CI; balanced placement stays unpromoted until the local 20% bar is measured or an accepted AFP-V0-028 amendment defines the CI comparison; the AFP-V0-011 list stays `NOT_OBSERVED`; the full-suite commands are declared in `.github/cishards/test-commands.json`, kept equal to `make go-test` by `make test-commands-check`.
- Read next: Requirements; Boundaries and failure modes; Rollout and rollback.

## User and verified baseline

Affected user: an engineer or agent who wants the tests a change needs, run once, quickly, with
the same answer on their machine and in CI. Measurable job: for one session (one base, one
revision, one worktree state) produce and execute a deterministic run set, record exactly what ran,
and never present an omission as a pass.

Verified state at `645304a2fb71065f9061d8d8d866600d703e84c6`:

- `corvint affected --base` emits `affected-plan/1` with selected units across eight language
  plugins, an unknown frontier, and runnable argv only for Go (`provider.go.packages`); the
  Playwright profile emits file commands separately. It executes nothing (AFP-V0-001).
- Two drivers plan the same selection through different code: `make gate-affected`
  (`script/gate-affected.sh`, AFP-V0-011/012) locally, and `tools/corvint-pr-tests` with
  `tools/gate-affected-select` (AFP-V0-013) in CI. Both run Go only.
- `.github/workflows/ci.yml` runs eight `go-product-shard` jobs. Its trusted tool pins are empty,
  so the race-test invocation never narrows today; it is skipped only in the `DOCS` and `REUSE`
  modes, and a `ci:batched` constituent (AFP-V0-027) skips the shard jobs. When pinned, each
  shard would intersect its selection with the AFP-V0-022 complete-universe partition, leaving
  shards idle when the selection clusters, so full and narrowed shards cannot omit a package. `tools/corvint-pr-tests` places whole packages
  and refuses sharded execution while AFP-V0-041 slices are active, as they are for
  `internal/tasks/store`.
- `.github/cishards` already places packages by advisory cost and splits allowed packages into
  test-name slices (AFP-V0-041); placement never changes membership.
- LPCV (decision 0047) specifies runtime providers with discovery, plan, execute and cancel, but is
  `not-started`; the Go live-test provider is experimental and its containment is unqualified.

Simpler baseline: keep the two drivers and run the full suite. That baseline remains the fallback
of every requirement below and the binding gate until this spec is promoted.

## Requirements

- `STR-V0-7305`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4472) A shard executed by the session runner MUST record its completion wall time as optional RFC3339Nano completedAt. Legacy receipts without that field remain admissible. It is ordering advice, never an execution, revision or evidence-validity assertion.
  Acceptance evidence: `TestFailFastContentTimeSurvivesTimestampTies` in `cmd/corvint/affected_order_test.go` and the session-runner round-trip tests.

- `STR-V0-7313`: (accepted under the owner's standing auto-accept (2026-10-11); amended under the owner's standing auto-accept (2026-11-06), batch review repair; V1-3424) The default local-profile test --dry-run output MUST be a bounded summary (at most 4096 bytes across stdout and stderr), including counts, selection and fallback reasons sufficient to justify HEAVY_WHOLE_REASON. --full and explicit --format json MUST request the complete JSON argv listing. --summary remains an explicit synonym for the local default; the CI profile retains its JSON default for pinned shadow consumers, and --pins retains its own output. The shared budget includes stale or unverified binary degradation notices. Oversized notices and summary sections truncate with an explicit marker while preserving valid UTF-8 and complete summary lines; bounded notices retain their degradation prefix and leave room for the summary. The bounded form MUST include top whole-package causes and a usable HEAVY_WHOLE_REASON; it MUST NOT append the full per-invocation advice or a duplicate verdict on stderr. All forms write identical manifests. --full outside --dry-run or with --summary or --pins MUST refuse. This amends STR-V0-800's output default, not planning or execution.
  Acceptance evidence: `TestDryRunDefaultsToBoundedSummary`, `TestSTRV0800DryRunSummaryIsBounded` and `TestSTRV0800CLIDryRunSummary` and `TestDryRunStaleBinarySharesSummaryBudget`, `TestDryRunLongStalePathsStayWithinSummaryBudget` and `TestDryRunSummaryEverySectionHonorsBudget` in `cmd/corvint`.

- `STR-V0-7500`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4356) The declaration-runner regression MUST pin `CORVINT_GOCACHE` explicitly when it tests the declared GOCACHE, so an offload host override cannot change the fixture. The separate STR-V0-174 override regression MUST continue to prove intentional override precedence.

- `STR-V0-001`: `corvint test --base FULL_COMMIT_ID [--shard I/N] [--placement universe|balanced]
  [--dry-run] [--receipt PATH]` SHALL plan in process through the same code and profile as
  `corvint affected --base` and record that plan's graph and plan digests and the STR-V0-017
  source identity. It is an executing
  command, never classified as a read command: it MUST NOT write tracked files, the index, trace
  stores or the `.corvint/` ledgers, and writes only its receipt and runner-owned caches.
  `--dry-run` prints the run set, argv and verdict and executes nothing.
- `STR-V0-002`: The run set SHALL be, per language, the union of the plan's selected units and the
  AFP-V0-012 attribution for every dirty path, expanded into execution units. An execution unit is
  a canonical (unit, slice) pair: slice `whole`, or one AFP-V0-041 slice, the catch-all included,
  taken from the slice table in the run's inputs. A split unit is complete only when every one of
  its expected slices is complete. Advice strings MUST NOT execute. Repository-declared
  mandatory checks (`advice.checks`) are reported as still required and never counted as run.
- `STR-V0-003`: The command SHALL run the complete relevant suite (`FULL`), naming the reason as
  `corvint-test: FALLBACK <reason>`, under every AFP-V0-011 fallback condition, and also when a
  module-level frontier or any `plan.unknown` entry outside the AFP-V0-028 reviewed allowlist is
  present. `FULL` covers every language with selected or unknown units, never only the languages
  that narrowed. The repository declares its full-suite commands in one project-owned file,
  `.github/cishards/test-commands.json` (profile `corvint-test-commands/0`): the Go full-suite
  environment and flags, and for each other language either its full command or `{"none":
  reason}`. `corvint test` reads that file as a plain, bounded, strictly-schemed read, independently
  of the planner, and SHALL NOT interpret the Makefile. A declared command runs from the
  repository root; an `argv[0]` containing a path separator is a repository-relative path resolved
  against the root, never against the caller's working directory, and a bare name is looked up on
  `PATH`. When no plan can be produced, `FULL` SHALL run every full command it declares. When the declaration cannot be read (absent, oversized,
  unknown or malformed member, missing `go`), the run is `INCOMPLETE` in every scope and exits
  nonzero. Since `RNC-V1-013` that file is read only in Corvint's own repository and only while
  `.corvint/test-commands.json` is absent; every other repository reads `.corvint/test-commands.json`
  (`go` optional), refuses a malformed one with exit 2 (`test-commands-invalid`), and without it
  runs each runner's built-in default full command. The verdict is a pure function of the plan, the declared full scope and the source
  identity, so every host and shard reaches it from the same inputs.
- `STR-V0-004`: Execution SHALL go through registered runner adapters, one per runner, each with a
  versioned capability manifest (the discover, plan, execute and cancel subset of LPCV-V0-021) and
  the exact runner version captured before execution. The first adapter is Go. A selected or
  unknown unit in a language with no qualified adapter SHALL run that language's declared full
  command. `{"none": reason}` is a gate-scoped assertion: the repository's full gate (`make gate`),
  its existing drivers (`script/gate-affected.sh`, `tools/corvint-pr-tests`) and CI run no suite
  for that language. It SHALL NOT be declared for a language whose suite any gate step, driver or
  CI job does run; such a language declares that step's command. A suite
  outside the gate (the `extensions/vscode` npm test and `tools/web-flows` `node --test` suites) is a recorded limit this runner does not run, not a
  contradiction of `none`. For a `none` language the manifest records `<language>: <reason>` in
  `noSuite`, nothing runs for it, and the run is not `INCOMPLETE` on its account; the STR-V0-006
  gate refuses a `none` language whose runner a `make gate` step recipe names. When the
  declaration names the language neither way, the run is `INCOMPLETE` and exits nonzero. A
  selected unit is never silently skipped.
- `STR-V0-005`: An adapter SHALL receive only its selected targets and invoke the runner's native
  target filter (for example `go test <packages>`, `cargo test -p <crate>`, `swift test --filter`,
  `dotnet test <project>`, `gradle :<module>:test`, or Playwright files reconciled by discovery as
  `typescript-javascript-affected-adapter-v0.md` requires), so the runner compiles only those
  targets' dependency closure. Corvint SHALL NOT run a separate whole-repository build first, and
  SHALL NOT claim build or isolation guarantees stronger than the runner supplies (LPCV-V0-025).
- `STR-V0-006`: (rule (f) exception for `GO_TEST_P=$(GO_TEST_P)` accepted 2026-12-22 by the owner; V1-4803)
  Adapter argv SHALL be typed with no shell. Environment, AFP-V0-023 `test-confine`
  wrapper and cache policy SHALL equal the repository's full-suite invocation; only the target set
  may differ between narrowed and `FULL` runs (as AFP-V0-028 requires in CI). Locally the Go
  environment and flags come from the declaration (STR-V0-003), and the Makefile SHALL delegate
  to it rather than restate it: `make go-test` is the one fixed recipe line
  `go run ./tools/test-commands-run`, and `tools/test-commands-run` reads the declaration through
  the STR-V0-003 reader (an unreadable or absent declaration, an argument, or a directory without
  `go.mod` is a refusal, exit 2, before `go` starts), runs `go test <go.flags> ./...` from the
  repository root with each `go.env` entry replacing any inherited value of the same name, passes
  stdout and stderr through and returns `go`'s exit status. `make gate` runs Go tests through
  `ledger/go-test` (GL-V0-004) rather than `go-test`, so that rule's command is pinned to the
  declaration by rule (f). A maintained repository gate (`make test-commands-check`,
  a `make gate` step and part of the CI doc-gates job) keeps the Makefile to that delegation.
  Rules (a), (b), (c) and (f) read source text only; (d) and (e) dry-run make (`make -s -n` on a
  minimal `PATH`), which expands the Makefile, including any parse-time `$(shell ...)`, so those
  two are not text-only: (a) exactly one rule line reads
  `go-test:` (no prerequisites, no `;` recipe, no `::`), followed by exactly one recipe line
  `go run ./tools/test-commands-run` (blank, comment and conditional-directive lines between do
  not end the recipe, so a tab line inside an `ifeq` branch after it counts as a second recipe
  line; a backslash continuation joins into the compared text), and any other rule line names `go-test`
  only as a prerequisite; a rule whose target could match `go-test` (a `%` pattern it fits, or a
  target word make would expand) MAY list prerequisites (GOC-V0-010's order-only
  `gate-receipt-clear` line) but SHALL carry no recipe, tab-indented or after `;`; (b) no line of
  the Makefile or of a file it `include`s assigns `SHELL`, `.SHELLFLAGS`, `MAKEFLAGS` or
  `.RECIPEPREFIX`, globally, through `export`/`override`/`private`, or for any target or pattern;
  exports `MAKEFLAGS`; exports every variable (`export` alone, `.EXPORT_ALL_VARIABLES`); names
  `.IGNORE` as a target (which would let a failing recipe succeed); or
  defines a target- or pattern-specific variable whose target could match `go-test`; (c) the text
  is readable without make: `$(eval ...)`/`${eval ...}` anywhere, a `define` block, an `include`
  name holding `$` or a glob character and a missing non-optional include are each refused, and
  includes are followed at most four deep; (d) `GATE_STEPS` is exactly one `GATE_STEPS = ...` assignment
  (one logical line, its entries one per continued line, `STR-V0-920`) with a `$`-free value, and for each language declared `none` the gate dry-runs those steps
  (`make -s -n`, together first, per step only to name a violation) and fails when a recipe
  word's basename names that language's runner (a closed per-language list: for example `node`,
  `npm`, `bun`, `pytest`, `python3`, `cargo`, `swift`, `dotnet`, `gradle`), inspecting only the
  words make prints, not what a script those words name runs, and refusing a `none` language it
  has no runner list for; (e) every declared `make` language command names a target that
  dry-runs; (f) when a `ledger/go-test:` rule exists, it is exactly that line with the one recipe
  `@$(GATE_LEDGER) go-test -- go test $(GO_TEST_FLAGS)`; `GATE_LEDGER`, `GO_TEST_FLAGS`,
  `GO_TEST_TIMEOUT` and `CORVINT_GOCACHE` each have exactly one global `=`, `:=`, `::=` or `?=`
  assignment and none for a target; no variable is set for `ledger/go-test`, `ledger/%` or an
  expanded target word; and, expanding only those four, the `NAME=VALUE` words before `go` in
  `GATE_LEDGER` equal the declared `go.env`, the one word `GO_TEST_P=$(GO_TEST_P)` (`GOC-V0-093`)
  aside, and `GO_TEST_FLAGS` equals the declared `go.flags`
  without `-count=1`, which gate-ledger adds itself only for the packages it cannot key, running
  the others through Go's test cache (GL-V0). Without that rule `make gate` reaches `go-test`
  through the `ledger/%` sub-make. A line inside a conditional counts as live, so the check is
  stricter than make, never looser. Recorded limits: the environment make itself is started with
  (a caller's `GOFLAGS` or `GO_TEST_TIMEOUT`, or a Makefile `export GOFLAGS`) reaches `go` and is
  not refused; the `none` check sees only the direct recipe words of the
  `GATE_STEPS` steps, so a suite started inside a script, by a driver or by a CI job is the
  owner's to review, not the gate's. The gate was first a make-observing one (a recording `go`
  shim, a control recipe and a `make -p` parse; decision 0526, review rounds 4 to 8); the owner
  replaced it on 2026-10-12 because each round found another make semantic it had to
  reverse-engineer, and acceptance now follows one independent review round of this text check
  with findings fixed or recorded here, not a `VERDICT: PASS`.
  The reader (STR-V0-003) refuses any environment name that is not a portable identifier
  (`[A-Za-z_][A-Za-z0-9_]*`), any word with whitespace or a control character, because
  `corvint test` passes declared words to exec literally, and a declared `go.env` `PATH`, because
  the `go` executable is found on the caller's `PATH` and a declared one would not select it. The manifest binds the declaration's
  digest as `declaredDigest`.
- `STR-V0-007`: `--shard I/N` with `--placement universe` (the default) SHALL use the AFP-V0-022
  complete-universe partition intersected with the run set, unchanged. An empty intersection runs
  nothing and says so. Every shard records the partition digest; a digest mismatch fails the shard.
- `STR-V0-008`: `--placement balanced` (experimental, off by default) SHALL partition the run
  set's execution units themselves by the advisory cost table, so a narrowed run uses every shard.
  Every execution unit SHALL be placed exactly once. Because membership then depends on the plan,
  every shard of one run SHALL reproduce the same STR-V0-018 manifest digest; a shard that cannot
  fails rather than falling back alone. `FULL` runs use the complete-universe partition in either
  mode. Balanced placement MAY execute only in the local profile. In CI it SHALL only be computed
  and retained beside the executing universe placement, because AFP-V0-028 requires the
  complete-universe intersection; executing it in CI needs an accepted AFP-V0-028 amendment.
- `STR-V0-009`: `corvint test verify-shards --manifest PATH RECEIPT...` SHALL read the expected run
  from the STR-V0-018 manifest, never from the receipts. It reports `PASS` only when there is
  exactly one receipt for each shard index `0..N-1` of the manifest's shard count, empty shards
  included; every receipt carries the manifest digest and source identity and records result
  `PASS`; the union of executed
  execution units equals the manifest's with none twice; every execution unit has exactly one
  passing terminal outcome, or is `EXCLUDED` with its recorded reason in a run that tested another
  Go unit (STR-V0-5802); and every adapter invocation exited zero. A missing, extra, duplicate
  or foreign receipt, a receipt whose result is `INCOMPLETE` (drift, cancellation or an exceeded
  bound), or an execution unit without an outcome, is `INCOMPLETE`; any failed, timed
  out or build-failed outcome, or any nonzero exit, is `FAIL`. Both exit nonzero, `INCOMPLETE`
  taking precedence in the report. A CI required check SHALL depend on this fan-in, not on
  per-shard exits alone, and an unsharded run applies the same rules to its single receipt.
- `STR-V0-010`: (amended 2026-12-23 by the owner (V1-5837)) Each shard, including an empty one,
  SHALL write one bounded `corvint-test-run/0` receipt (at most 1 MiB) with tool version, base,
  revision, source identity, plan and manifest digests, scope (`NARROWED`, `FULL` with reason,
  `NOTHING`), result (`PASS`, `FAIL`, `INCOMPLETE`), placement mode, partition digest, shard index
  and count, and per adapter the runner identity and version, exact argv, environment digest, exit,
  elapsed time and per execution unit terminal outcome. A narrowed run SHALL summarise as "selected
  units passed: N of M" and name where the full suite runs, never "suite passed". An invocation that
  ran SHALL also carry `settings`, whose sorted `changed` list names what of the caller's
  environment could change which tests ran. For a `go` command, and for any other command when a
  `go.mod` is at the root or in the directory it runs from, the list holds each go setting that
  differs from Go's default as `NAME=value`, and `GOWORK` when it names a file outside the
  repository. It leaves out the settings that only place files, fetch and check modules, pick the
  toolchain or control telemetry: `GOAUTH`, `GOBIN`, `GOCACHE`, `GOCACHEPROG`, `GOENV`,
  `GOINSECURE`, `GOMODCACHE`, `GONOPROXY`, `GONOSUMDB`, `GOPATH`, `GOPRIVATE`, `GOPROXY`, `GOROOT`,
  `GOSUMDB`, `GOTELEMETRY`, `GOTELEMETRYDIR`, `GOTMPDIR`, `GOTOOLCHAIN`, `GOTOOLDIR`, `GOVCS`. A
  command other than a plain `go` command, with or without an `env` prefix, also lists by name alone
  each variable of this list whose value is not empty: `GNUMAKEFLAGS`, `GRADLE_OPTS`, `JAVA_OPTS`,
  `JAVA_TOOL_OPTIONS`, `JDK_JAVA_OPTIONS`, `MAKEFILES`, `MAKEFLAGS`, `MAVEN_ARGS`, `MAVEN_OPTS`,
  `NODE_OPTIONS`, `PYTEST_ADDOPTS`, `PYTEST_PLUGINS`, `RAKEOPT`, `RUBYOPT`, `SPEC_OPTS`, `TESTOPT`,
  `TESTOPTS`, `TEST_OPT`, `TEST_OPTS`, `_JAVA_OPTIONS`, `npm_config_if_present`,
  `npm_config_ignore_scripts`, `npm_config_include_workspace_root`, `npm_config_node_options`,
  `npm_config_package`, `npm_config_script_shell`, `npm_config_usage`, `npm_config_workspace`,
  `npm_config_workspaces`. A plain `go` command does not consult that list. An `npm_config_` name
  matches in any case and with `-` for `_`, as npm reads it. A listed variable the recorded command
  sets itself is left out. The member is absent when the settings could not be read and in a receipt
  of an earlier build; a reader MUST NOT take its absence for defaults.
  Manifest and receipt list in `lineNarrowed` each Go unit whose tests a line selection left out or
  cut down (GLS-V0-020), and omit the field when there is none (V1-5840, accepted 2026-12-23 by the
  owner). Each launched Go invocation lists in `untested` its units that did not fail although none of
  their tests ran, read from the run's own events; an empty list says that every such unit ran a test
  (V1-5840, accepted 2026-12-23 by the owner).
- `STR-V0-011`: (amended 2026-12-23 by the owner (V1-5837)) Receipts are evidence only. They MUST
  NOT feed ranking, selection, learning or authority; a later CEM citation needs its own accepted
  requirement. The accepted readers besides `verify-shards` are AFP-V0-2487's advisory
  `--fail-fast-order`, which reorders the disclosed plan for its reader and changes no selection,
  run order, shard or authority, the run evidence store (RVD-V1-006, RVD-V1-007), which reports
  stored receipts in `flows status` and `test-evidence` and never feeds selection (RVD-V1-011), the
  agent hook (AGT-V1-014 and AGT-V1-018, decision 0603), which names changed paths and selected tests
  with no passing receipt and never changes the plan, and two report-only readers:
  `tools/narrowing-measure` (NMS-V1-001, NMS-V1-002, NMS-V1-004) and `corvint ci shadow-report`
  (GHA-V1-020). Neither changes a plan, a selection or what runs. A third report-only reader is
  `corvint review` (RVE-V1-001, RVE-V1-002), which compares a plan it recomputes with the receipts of
  the head tree. It changes no plan, selection or run either.
  Amended 2026-12-23 by the owner (V1-5840): the agent hook also decides from receipts
  whether the end of a turn is held open (AGT-V1-013); it never changes the tests selected or a run.
- `STR-V0-012`: Local and CI SHALL run the same binary code path. The CI profile adds only
  admission: planner and runner built outside the PR checkout from the reviewed pinned source
  (AFP-V0-013/028), the merge-queue backstop and the forward-qualification trip and kill switch
  (AFP-V0-029/030). Every AFP-V0-028 FULL condition still applies in CI, and CI executes only
  universe placement (STR-V0-008). A local narrowed PASS
  SHALL NOT be reported as a gate PASS; `make gate` and the required CI checks stay binding.
  (Slice 3.) `make gate-affected` SHALL run `corvint test --base BASE` in the local profile through
  `script/gate-affected-corvint.sh`, which builds the binary from the checkout under test into a
  private temporary directory, never from `PATH`, and passes its exit status through; `BASE=`
  is HEAD (the dirty worktree alone), and a BASE that does not resolve to a commit is a usage
  error (exit 2), not the previous full fallback. The make-introduced `MAKEFLAGS`, `MAKELEVEL` and
  `MFLAGS` are inherited unchanged, as `make go-test`'s own `go test` inherits them (no make
  jobserver is passed through). The ci profile's Go environment and flags SHALL equal the full
  branch of the `go-product-shard` job, the environment its `go test` sees (the job `env` over the
  runner's own) and its two `go test -exec` invocations, not the driver's closed environment
  (amended by `AFP-V0-540`, V1-2890: the job's `-p` is `SHARD_TEST_P`, which is `1`, this
  profile's value, on every run except a pull-request shard, where it is `4`; V1-4728); they
  are constants held equal to `.github/workflows/ci.yml` by a maintained test, not read from the
  declaration's `go` section, which declares the local full suite. The ci profile SHALL NOT launch
  a declared language command, a make target included: the CI full branch runs only Go, so a
  declared command is reported in `checks` as still required and not run. The partition inputs
  are the tested checkout's `.github/cishards` JSON files, the bytes the full branch's protected
  helper copies, placed by the algorithm compiled into the pinned binary; a changed `.github/`
  path and partition drift stay AFP-V0-028 FULL conditions that CI admission applies.
- `STR-V0-013`: Neither `make gate-affected` nor `tools/corvint-pr-tests` SHALL switch to
  `corvint test` until a parity check over the retained substitute corpus,
  `tools/str-parity/testdata/pairs-645304a2.txt` (the 50 first-parent pairs ending at
  `645304a2fb71065f9061d8d8d866600d703e84c6`, the ones slice 2 measured), shows the same Go
  package set, argv, environment and fallback verdict as the driver it replaces, with every
  difference explained in a build-log entry. The original AFP-V0-011 pair list and the AFP-V0-029
  shadow rows were not retained and stay `NOT_OBSERVED`; parity is measured over the committed
  corpus, never over a list reconstructed from memory. Switching the CI call site is a `.github/`
  change under AFP-V0-016 consent, SHALL advance `CORVINT_PR_FORWARD_EPOCH`, because forward
  qualification binds the driver's identity, and SHALL first meet the AFP-V0-029 shadow bar
  before any CI narrowing. (Slice 3.) With parity met, `make gate-affected` switched
  (STR-V0-012). The CI call site gains only a shadow step: the pinned `corvint test --profile ci
  --placement universe --dry-run` for each shard, retained as an artifact, while
  `tools/corvint-pr-tests` keeps deciding and executing and CI narrowing is unchanged.
  `CORVINT_PR_FORWARD_EPOCH` is introduced at `1` in the `go-product-shard` job environment;
  the advance was vacuous, since no forward shadow row existed in any epoch. AFP-V0-047 builds
  the shadow planner from its own pin `CORVINT_TEST_SHADOW_SOURCE`, so the shadow runs on every
  PR shard while the driver pins stay empty, and its retained selections are the first rows of
  epoch `1`; the shadow still never decides, executes or narrows.
- `STR-V0-014`: A hangup, interrupt or termination SHALL kill every owned process group, exit
  nonzero and write an `INCOMPLETE` receipt; it MUST NOT start the fallback.
- `STR-V0-015`: The run SHALL be bounded: the plan's existing walk and status bounds, at most 4096
  execution units, the receipt bound, the runner's native per-unit timeout unchanged from the
  profile's current call site (for Go, a per-package hang detector: the declared `-timeout` flag
  locally, which `make go-test` runs unchanged through `tools/test-commands-run` (STR-V0-006), and the `50m`
  that `tools/corvint-pr-tests` and the full CI branch pass in CI), and a
  separate total wall-clock budget per shard that covers runner discovery and every adapter
  invocation of the shard (slice 3): 6 hours locally, an outer hang bound above the per-package detector rather than a
  speed target (at the declared `-p 1` a change reaching about 236 packages outran 70 minutes, and
  `script/gate-affected.sh` had no total budget; a full local run's duration is `NOT_OBSERVED`), and
  60 minutes in the ci profile, which leaves the `go-product-shard` job's 75-minute timeout at
  least 10 minutes for checkout, toolchain and tool builds, so the runner, not the job timeout,
  kills a slow shard. Once the budget is spent nothing further launches. Exceeding a bound yields
  `INCOMPLETE` and nonzero, never a narrower run.
- `STR-V0-016`: Adapters execute repository code with the invoking user's authority. The local
  profile claims no containment or network denial. The CI profile keeps read-only workflow
  permissions, no persisted credentials or secrets, and no `pull_request_target` execution.
- `STR-V0-017`: The source identity SHALL bind the bytes that execute: the HEAD commit and tree,
  plus, for every dirty path, its SHA-256 or a deletion marker, captured before planning. The run
  SHALL recompute it before each adapter launch and after the last one; any difference is drift,
  and the shard is `INCOMPLETE`. In CI the AFP-V0-013 captured merge commit with a clean tree is
  the source identity.
- `STR-V0-018`: Before execution the command SHALL derive one canonical `corvint-test-manifest/0`
  from the plan, declared full scope, slice table, cost table, source identity, placement mode and
  shard count, holding the expanded execution units and their shard assignment, at most 1 MiB. Its
  digest is recorded in every receipt. `--dry-run` writes it; in CI one job SHALL compute it and
  pass it to every shard and to the fan-in, and each shard SHALL recompute and match it.
- `STR-V0-019`: Every `go test` command that a `make gate` step recipe runs SHALL carry a
  `-timeout` flag (`$(GO_TEST_TIMEOUT)`, decision 0082), because Go's 600s default panics
  `cmd/corvint` under load. `make test-commands-check` dry-runs the `GATE_STEPS` steps and
  fails naming each `go test` command without it.

Duration-balanced shard plans (V1-1579, GitHub #1022; experimental). A directory or fixed-count
partition leaves shards finishing far apart, and the slowest shard ends every full run. The plan
weighs each listed file by its measured history instead, and feeds the existing sharded run and
STR-V0-009 fan-in through a third placement.

- `STR-V0-050`: `corvint test shards --count N --files PATH [--durations PATH]... [--runs K]` SHALL
  print one canonical `corvint-test-shards/0` plan on stdout: the shard count, K, the revisions of
  the runs used, the per-file weights, the flagged unknown files, the fallback reason (empty when
  history decided), each shard's index, files in lexical order and summed weight, and its
  partition digest. `--files` lists the universe, whitespace-separated (for the Go adapter, one
  package import path per entry): 1 to 4096 entries, no entry twice, valid UTF-8 with no control
  character, at most 1 MiB. N is 1 to 64 and K 1 to 64 (default 5); more than 64 `--durations`
  is the STR-V0-053 fallback. Every input is read through its opened descriptor, only when it
  is a regular file (a FIFO or other non-regular file is refused without blocking), and at
  most 1 MiB of it. The encoded plan is bounded by what those inputs admit: 6 MiB (each name
  escapes to at most twice its bytes and appears at most three times) plus 16 bytes per
  appearance of each of the 4096 entries plus 64 KiB for the fixed members, 64 shard headers,
  64 revisions and the fallback reason, plus 4 MiB and 64 KiB for STR-V0-057 slices, so a plan
  from admitted inputs always encodes. It is a
  read command (invariant 4): it reads only its named inputs and writes only stdout and one
  stderr line, never the repository, the index, trace stores or the `.corvint/` ledgers. A usage
  error (bad count, K or list, unreadable list) exits 2 and prints no plan; a plan exits 0.
- `STR-V0-051`: Each `--durations` file is one retained full run in the `corvint-ci-package-costs/0`
  shape `tools/ci-shard-costs refresh` writes, given oldest first. A table is admitted only when it
  decodes strictly (no unknown member, nothing trailing) with that profile, a 40- or 64-hex source
  revision, and 1 to 4096 durations, each positive and at most one day, keyed by an entry without
  whitespace. The last K admitted tables are used. A listed file weighs the median of its
  durations in those runs that record it (the mean of the two middle values, rounded down, for an
  even count). A listed file none of them records SHALL weigh the median of the known listed
  files' weights and be listed in `unknown`, so every file has a positive estimate.
- `STR-V0-052`: The plan SHALL take the files heaviest first (ties by name) and put each on the
  lightest shard so far (ties by lowest index), so every listed file appears in exactly one shard.
  The partition digest is `sha256:` over the canonical JSON of the profile, the count and each
  shard's file list in index order. The same files, count, K and history bytes SHALL give the
  same plan bytes and digest.
- `STR-V0-053`: When no table is supplied, more than 64 are, any supplied table is unreadable or
  not admitted, or no listed file has a duration in the used runs, the plan SHALL be the complete
  round-robin (file `i` of the sorted list on shard `i mod N`) with no weights, history or unknown
  files, `fallback` naming the reason, and stderr `corvint-test: shards FALLBACK <reason>`. One bad
  table discards the whole history rather than weighing from the rest. Over 64 tables none is
  read. A table's durations are checked in sorted key order, so the reason is the same on every
  run, and the reason is cut to at most 1024 bytes of valid UTF-8.
- `STR-V0-054`: `corvint test --placement measured --shard-plan PATH` (experimental, off by
  default) SHALL place every Go package of the run set, NARROWED or FULL, as one whole execution
  unit on the shard the plan assigns it, or, for a package the plan carries as AFP-V0-041 test
  slices (STR-V0-057), each slice as one unit on its planned shard. The plan is read
  strictly: canonical bytes of the profile within the STR-V0-050 plan bound, `count` shards
  indexed in order, no file twice, 1 to 4096 files, and a partition digest that recomputes,
  else exit 2. The manifest's
  `partitionDigest` SHALL be the plan's, so the STR-V0-018 manifest digest, every receipt and the
  STR-V0-009 fan-in bind the plan, and `verify-shards` stays `INCOMPLETE` for a missing shard
  receipt. A plan whose count differs from the run's, or that omits a run-set package, places no
  Go unit and is `INCOMPLETE`. `--shard-plan` applies only to measured placement. As for balanced
  placement (STR-V0-008), measured placement executes only in the local profile (`--profile ci`
  with `--dry-run` only), and a sharded execution needs one `--manifest` from a `--dry-run`.
- `STR-V0-055`: `--shard-plan PATH` SHALL be read as the STR-V0-050 inputs are: through its
  opened descriptor without following a symbolic link and without blocking, only when it is a
  regular file, and at most the STR-V0-050 plan bound. A FIFO, device, directory, symbolic link,
  missing or oversized file SHALL be refused promptly, before any git work or runner starts, with exit 2 and
  the error code `test-shard-plan-unreadable`; the refusal never waits for a writer. A readable
  regular file decodes and is checked exactly as STR-V0-054 says, and a plan that fails those
  checks keeps `invalid-arguments`. (V1-1613)
- `STR-V0-056`: `tools/ci-shard-costs refresh --history DIR [--keep N] [--at TIME]` SHALL, after
  the refreshed table is admitted and before the table is replaced, write the same bytes to
  `DIR/<YYYYMMDDTHHMMSSZ>-<revision>.json` through a sibling temporary file and a rename, the time
  being `--at` (RFC 3339, UTC) or the current UTC time. It then deletes, by name order, every file
  of DIR whose name matches `^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{40}\.json$` beyond the newest N (1 to
  64, default 5, the STR-V0-051 default K) and no other file. A retained file is byte-identical to
  the table, so `corvint test shards --durations` reads it directly, and name order is oldest
  first. A refused refresh writes neither the table nor a retained file. When a supplied table is
  not admitted, the STR-V0-053 fallback reason SHALL begin with the named code
  `test-shards-history-invalid` (unreadable, oversized, malformed, wrong profile, no full source
  revision, or an invalid duration). (V1-1584)
- `STR-V0-057`: `corvint test shards ... --test-slices PATH --split-allow PATH` (both or neither,
  read as STR-V0-050 inputs) SHALL, when history decides, place each listed entry that the
  AFP-V0-041 slice file and allow-list split for N shards as its test slices instead of whole.
  Slice `i` weighs `max(1, w * m_i / sum(m))`, rounded down, where `w` is the entry's STR-V0-051
  weight and `m` the slice file's slice times. Whole entries and slices go heaviest first (ties by
  name, then slice index) onto the lightest shard that holds no sibling slice, so the slices of
  one package land on distinct shards. A shard records its slices under `slices` (package, index,
  count, flag, pattern, weight), sorted by package and index; a shard without slices omits the
  member, so a plan with no slices is byte-identical to STR-V0-050..052. Every listed entry
  appears exactly once: in one shard's `files`, or as all `count` of its slices with each index
  once. When any shard has slices the partition digest also binds each shard's slices (package,
  index, count, flag and pattern). An unusable slice file or allow-list, more than 256 slices, or
  slices whose canonical encoding exceeds 4 MiB split nothing; the fallback never slices, and
  stderr counts the sliced packages. STR-V0-054 reads a sliced plan strictly: complete slices of
  2 to 16 per package and at most the plan's count, `-run` on every slice but the last and `-skip`
  on the last, a compiling pattern of at most 64 KiB, no sibling on a shard, no package both whole
  and sliced. (V1-1583)

Capability manifest binding (V1-1257). STR-V0-004's manifest is checked before discovery; these
two requirements make its version name its content and make each receipt carry it.

- `STR-V0-058`: (accepted under the owner's standing auto-accept (2026-10-11); V1-1257) The
  STR-V0-004 capability manifest version SHALL identify its content. Each shipped version is
  pinned, in an append-only test table, to the canonical digest of its profile and operation set.
  Changing the operations under a pinned version, or registering a version without a pin, SHALL
  fail that test; a pin is never edited or removed, so changed content needs a new version and a
  new pin beside the old ones.
- `STR-V0-059`: (accepted under the owner's standing auto-accept (2026-10-11); V1-1257) Each
  `corvint-test-run/0` receipt invocation SHALL cite, as `adapterManifest`, the capability
  manifest version its adapter ran under. `verify-shards` SHALL treat an invocation whose cited
  version is absent, or is not the version the verifying binary registers for that adapter, as
  `INCOMPLETE`. A receipt without the member is not canonical and is refused by the strict reader,
  which is also `INCOMPLETE`.
- `STR-V0-060`: (accepted under the owner's standing auto-accept (2026-10-11); V1-2129) The
  STR-V0-017 digest of a dirty regular file SHALL open it without following a final symlink and
  without blocking on a FIFO (on platforms without those open flags, through the checked open),
  and SHALL digest it only when the opened handle is a regular file that is the same file the
  path's Lstat reported. A path replaced between that Lstat and the open, by a symlink, a FIFO or
  another file, SHALL be refused as changed, never followed, blocked on or digested.
- `STR-V0-061`: (accepted under the owner's standing lane auto-accept (2026-10-11); V1-2708)
  Amending STR-V0-002, the AFP-V0-012 attribution `corvint test` adds for each dirty path SHALL be
  rules (a) to (c) and the AFP-V0-023 declarations only. The packages whose reads no path literal
  bounds (rule (d)) SHALL enter the run set only as the plan's own `UNBOUNDED_READER` selections,
  which `make unbounded-readers-check` holds equal to the reviewed `.corvint/unbounded-readers.json`
  set (AFP-V0-025, AFP-V0-033). The frozen selector `tools/gate-affected-select`
  (`script/gate-affected.sh` and the CI PR tier) keeps rule (d) in `gateselect.Select`, whose
  reach is the planner's (AFP-V0-464): non-test edges closed, test-only importers taken one level
  and not expanded, and rule (d) closed over imports only, so it names no tested package the
  planner proves unreachable; `make gate-affected` runs `corvint test` (STR-V0-012) and so
  follows this requirement.
  Failure modes: a plan that cannot be produced is still `FULL` (STR-V0-003), so no rule (d)
  package is lost to it; a rule (d) reader the plan names but the reviewed set does not fails
  `make unbounded-readers-check` before merge and never narrows a run silently. Falsifier: a
  dirty path whose plan-selected `UNBOUNDED_READER` package is absent from the `--dry-run` run
  set, or a `--dry-run` run set that lacks a package `gateselect.Select` attributes by rules (a)
  to (c). Rollback: call `gateselect.Select` from `testFillPlan` again. Amended by AFP-V0-2402 (`docs/specs/affected-plan-selection-v0.md`, V1-4363): a `run` verdict runs only the plan's own Go selection; the attribution still decides FALLBACK and NOTHING.
- `STR-V0-062`: (accepted under the owner's standing lane auto-accept (2026-10-11); V1-2808) An `invalid-arguments`
  refusal of `corvint test` for an unknown flag, a flag without its value or a stray positional
  argument SHALL name the word at fault before the usage line (`flag provided but not defined:
  -out; usage: ...`, `flag needs an argument: -base; usage: ...`, `unexpected argument "extra";
  usage: ...`), so the caller corrects that word instead of re-reading the usage. A flag whose
  required companion is missing or misplaced SHALL name the companion flag (`--profile ci needs
  --confine ABSOLUTE_PATH ...`, `--confine applies only to --profile ci`, `--placement measured
  needs --shard-plan PATH ...`). Exit code 2 and the usage text are unchanged; no plan, manifest
  or receipt is written. Rollback: restore the usage-only message.
- `STR-V0-063`: (accepted under the owner's standing lane auto-accept (2026-10-11); V1-2806; amended 2026-12-23 by the owner (V1-5840)) A
  selected Go package SHALL be placed as one `selected` execution unit, `-run` with the anchored
  alternation of every Test, Example and Fuzz function its changed test files declare, only when
  every proof below holds, and otherwise whole with the first missing proof as the unit's
  `reason`; a `selected` unit records its reason too. The proofs are: the plan selects the
  package by `DIRECT_TEST_CHANGE` alone, and the same graph planned without the package's own
  changed test files no longer selects it (no source change, importer, path reader, declared
  read scope or unbounded reader reaches it); every test file of the package exists and parses;
  no changed test file declares `init` or `TestMain` or initializes a package-level variable with
  a call, neither now nor in its content at the plan's base (a removed initialization effect
  changes what every test of the package observes; a base read or parse failure is a missing
  proof); no unchanged test file mentions a name a changed one declares (a shared helper, type,
  constant or variable could carry the edit into a test the pattern would skip); the changed
  files declare at least one test function; and the pattern fits the AFP-V0-041 bound. The slice
  is a manifest unit like an AFP-V0-041 slice (`flag`, `pattern`, slice `selected`), so the
  manifest digest binds it and `verify-shards` expects it by its (unit, slice) key; a FULL run
  places every package whole; AFP-V0-041 split slices are unchanged. Which assertion inside a
  test function changed is not modelled: every test function of a changed file runs. Rollback:
  leave `Input.GoSlices` empty, which places every package whole as before.
  Amended 2026-12-23 by the owner (V1-5840): an Example counts as declared only with
  an output comment, because `go test` compiles any other without running it.
- `STR-V0-069`: (accepted under the owner's standing lane auto-accept (2026-10-11); V1-2988; amended under the owner's standing auto-accept (2026-11-05), fullplan Verifier repair 1) The
  root Go universe SHALL hold only graph Go units the root module's `go list ./...` can list,
  augmented by explicit child-directory patterns below `.github/` when the universe contains
  AZU-V0-9920 helper packages (even `./.github/...` skips its dot-named root). Those directories
  SHALL be enumerated independently of the plan, excluding hidden and shared skipped directories,
  testdata and child module roots, preserving AZU-V0-9920's graph admission boundaries. Discovery SHALL compare that combined listing with
  the planned universe, still refusing extra or missing helpers. A
  dependent nested module's synthetic AFP-V0-582 unit (no source, no test, the single unit frontier
  `go:nested-module-frontier`) names a module, not a root package, so it SHALL be left out of the
  universe and recorded in the manifest's `excluded` list as `<unit>: <reason>`, sorted, which
  every shard receipt copies, and the verdict SHALL print one `corvint-test: EXCLUDED <entry>` line
  for it. The manifest digest binds the list; a manifest or receipt with nothing excluded omits the
  key and keeps its bytes. Nothing runs for an
  excluded unit: the module's own tests stay unselected (the AFP-V0-582 non-goal), and a change
  inside the module stays `UNKNOWN` through its plan. Failure mode: before this, every real local
  run with a root `go` invocation on a repository holding such a module ended `INCOMPLETE` with one
  unlisted unit. Rollback: drop `testGoUniverse`'s exclusion and the `excluded` field.

- `STR-V0-064`: (experimental under the owner's standing lane auto-accept (2026-10-11); V1-2980) On
  the local runner profile, each well-formed AFP-V0-650 `go:unobserved-module:<directory>:<path>`
  entry SHALL be admitted by one execution unit for its module instead of forcing `FULL`: unit
  `go-module:<directory>`, adapter `go`, `dir` the module directory, shard 0, slice `whole`, and a
  `reason` stating that the module's packages are not indexed so its own `go test ./...` runs
  whole. Several entries for one module make one unit, sorted by directory. The unit is present in
  `NARROWED` and in `FULL` alike, because `FULL` runs only the root universe. Its invocation is
  the declared Go flags over `./...`, run from the module directory with the declared Go
  environment plus `GOWORK=off`; the dry-run document and the receipt invocation carry the same
  `dir`. Runner discovery for it is keyed by that directory and runs `go list ./...` there; a
  failing listing makes the shard `INCOMPLETE` (`go list ./... failed in <dir>; the nested module
  cannot be confirmed`) and launches nothing for it, and its packages are not compared with the
  root universe. Its one outcome folds the module's package outcomes: the first of `BUILD_FAILED`,
  `TIMED_OUT` or `FAIL` seen, else `FAIL` for a nonzero exit, else `PASS` when a package passed and
  `NO_TESTS` otherwise. When every dirty path is covered by such an entry, the root's empty
  selection is read as `NOTHING` for the root, not the AFP-V0-012 empty-selection fallback, so the
  run is `NARROWED` to the module units. A detail that is malformed, names `.` or a non-local or
  unclean directory, carries any other reason, or is the AFP-V0-191 `unobserved-directory` form
  stays outside the allowlist and the run is `FULL`. The `ci` profile launches no module unit,
  because its confined runner is not qualified for a nested module; since AFP-V0-2742
  (`affected-plan-selection-v0.md`, V1-4932) it keeps the scope the rest of the plan earns and names
  the module's own suite in `checks` instead, as the deciding driver admits the entry.
- `STR-V0-750`: (experimental under the owner's standing lane auto-accept (2026-10-11); V1-4008;
  extended to the `ci` profile by V1-4361 with the AFP-V0-028 amendment) On every runner profile,
  each well-formed AFP-V0-762 `UNSELECTED_BINARY_CONSUMER`
  entry SHALL keep the run at the scope the rest of the plan earns instead of forcing `FULL`, and
  SHALL be named once, in plan order, as a `checks` entry: `<file> (UNSELECTED_BINARY_CONSUMER:
  it runs the built binary of a Go command this change reaches; run it by its own driver, since
  no Go test run covers it)`, which the run prints as `corvint-test: still required, not run:`
  and the dry-run document carries under `checks`. Intent: the entry names a declared file, such
  as a Node e2e script, that runs a command's built binary and is no Go test, so neither a
  narrowed nor a `FULL` Go run executes it; widening to `FULL` for it ran every Go package and
  still left it unrun. A well-formed detail is a clean, relative, slash-separated path that
  `io/fs.ValidPath` accepts, other than `.`, with no backslash or control character, judged the
  same on every host so the manifest stays host-independent. A malformed detail stays outside the
  allowlist and the run is `FULL`. The `ci` profile names it the same way (V1-4361): the deciding
  driver admits the same entry through `gateselect.BinaryConsumer`, so the AFP-V0-098 superset
  rule holds, and a FULL Go run left the consumer unrun as well. Non-goals: running the consumer,
  which stays its own driver's job (`script/web-flows-gate` for `tools/web-flows/test/*.mjs`);
  widening `gateselect.AllowedUnknown`. Failure mode: a consumer the
  project never declared in `.corvint/test-binary-consumers.json` is no entry at all, as before.
  Evidence: `TestBinaryConsumerIsANamedCheck_STRV0750`,
  `TestSTRV0750CLIBinaryConsumerIsANamedCheck`, and the unchanged
  `TestDriverAndShadowShareOneUnknownAllowlist_AFPV0982`, which requires the driver to admit a
  well-formed consumer. Rollback:
  drop `binaryConsumer` and its case in `Build`; the entry then forces `FULL` again.
  Rollback: revert the change; the entries then force `FULL` as before, and manifests and receipts
  lose the optional `dir` member.
- `STR-V0-070`: (experimental under the standing lane auto-accept, 2026-10-28; V1-2998), amending
  STR-V0-063. The names a changed test file declares, which no unchanged test file may mention,
  SHALL include its Test, Example and Fuzz functions as well as its other declarations: an unchanged
  test that calls a changed test function runs the edit, so the package runs whole with the reason
  `whole: <unchanged file> uses <name> declared in <changed file>`, naming both. Failure mode: a
  test name that only appears in an unchanged file's comment or string also keeps the package
  whole, which is conservative. Rollback: count only the non-test declarations again.
- `STR-V0-071`: (experimental under the standing lane auto-accept, 2026-10-28; V1-3000), amending
  STR-V0-063. Imports change what the test binary initializes, so a package SHALL also run whole
  when a changed test file has a blank (`_`) or dot (`.`) import now or at the plan's base (`whole:
  <file> imports <path> for its side effects`, `whole: <file> dot-imports <path>`, with ` at base`
  for the base content), when a changed file imports a path that no test file of the package
  imported at base (`whole: <file> imports <path>, which no test file of the package imported at
  base`), or when a path a changed file imported at base is imported by no test file of the package
  now (`whole: <file> imported <path> at base, which no test file of the package imports now`). An
  import another test file of the package already had slices. The test-file declarations reader
  records each file's import paths, sorted and unique. Rollback: drop the import-union check in
  `testGoSlice` and the `Imports` member.
- `STR-V0-072`: (experimental under the standing lane auto-accept, 2026-10-28; V1-3021), amending
  how STR-V0-063's "planned without its own changed test files" proof is computed, without
  changing what it proves. Slicing SHALL walk the graph at most twice however many packages it
  slices: once over every dirty path without the AFP-V0-036 own-test insertion
  (`Graph.ReachedBeyondOwnTests`), where a package reached through a path that is not one of its own
  changed test files stays whole with `whole: also selected by <kind> via <path>`; and, only when a
  witness names one of the package's own files, once more over the dirty paths minus every
  candidate's changed test files, shared by all candidates. When that second plan does not select
  the package and more than one package is a candidate, the package stays whole with `whole:
  <kind> via its own <path> is not separable from the other packages' changed test files`. The base
  content of every changed test file is read in at most two Git processes (one `ls-tree -l -z`, one
  `cat-file --batch` over the distinct blob IDs), whatever the count; an unlisted path is absent at
  base, a non-blob is `is not a file at base`, and a listing, size or read failure is `cannot be
  read at base`. The slice reasons equal those of the per-package re-plan in every case the
  per-package re-plan separates; the only new reason is the conservative whole above. Failure mode:
  a package the per-package re-plan would have sliced can stay whole in that ambiguous multi-package
  case. Rollback: restore one `affected.Select` per candidate and one `cat-file` per changed file.
- `STR-V0-073`: (experimental under the standing lane auto-accept, 2026-10-29; V1-3120) For each
  planned `go test` invocation that runs its packages whole (no `-run`), `corvint test` (before any
  invocation starts) and `--dry-run` SHALL print on stderr one ready line `HEAVY_WHOLE_REASON='<reason>'` built from the
  units' own reasons, or the plan's reason when a unit has none, naming at most three packages
  (more are counted), so a lane copying the plan into `script/heavy.sh` (`ASD-V0-030`) needs no
  hand-written reason; a `-run` slice and a non-Go declared command get no line, and the stdout
  JSON plan is unchanged. Amended by STR-V0-7313 (V1-3424): the bounded dry-run summary
  instead includes one whole-package count, top causes and a ready HEAVY_WHOLE_REASON within
  its output budget; detailed JSON dry runs and executing runs retain the per-invocation stderr.
  Non-goals: exporting the variable or weakening heavy.sh's refusal of a
  hand-typed whole run. Rollback: remove `testWholeReasons` and its call.
- `STR-V0-173`: (experimental under the standing lane auto-accept, 2026-10-11; V1-3149) `corvint
  test --go-parallel N`, accepted once with N from 1 to 64 and only with `--profile local`, SHALL run
  every Go invocation with `-p N` in place of the declared `-p` (a `-p VALUE` pair or `-p=VALUE`
  word, else appended), leaving every other declared flag and the declaration file unchanged. The
  manifest digests the resulting declaration (`declaredDigest`), so every shard of one manifest and
  the receipt argv state the parallelism that ran, and a shard passing another value does not match
  the manifest. Intent: a focused selection run serially at the declared `-p 1` outran
  `script/heavy.sh`'s 40-minute remote cap (`HEAVY_REMOTE_TIMEOUT`), and heavy.sh's
  `GOFLAGS=-p=N` cannot raise it because an explicit `-p` flag wins. Non-goals: the ci profile and
  CI's flags (AFP-V0-028); a default other than the declared `-p`. Failure mode: tests that share a
  host resource can contend at a higher `-p`; the flag is opt-in. The full gate
  sizes its own `-p` with `GO_TEST_P` (`GOC-V0-093`) and leaves the declaration at `-p 1`.
  Rollback: remove `--go-parallel` and `Declared.WithGoParallel`.
- `STR-V0-174`: (experimental under the standing lane auto-accept, 2026-10-11; V1-3155) When the
  caller's environment sets `CORVINT_GOCACHE` non-empty, `corvint test` (local profile) and
  `tools/test-commands-run` (`make go-test`) SHALL launch Go, and `corvint test` SHALL run its
  discovery probes (`go env GOVERSION`, `go list ./...`), with `GOCACHE` set to it in place of
  the declared `GOCACHE`, as the Makefile's `CORVINT_GOCACHE ?=` default already does for its other
  Go targets and `script/heavy.sh` exports on a remote; the receipt's invocation env records the
  value used, and the manifest keeps the declared one, so a `--manifest` from a host with another
  cache still matches. The ci profile, which declares no `GOCACHE`, is unchanged. Intent: a lane
  with a per-lane cache ran `make` targets on it but `corvint test` and `make go-test` on the shared
  `/tmp/corvint-go-build-cache`, so two focused runs of one change used different caches. The
  reported difference in results between the caches is not reproduced; this removes the one
  confirmed way the caches diverged. Rollback: drop `GoCacheOverride` and its two calls.
- `STR-V0-800`: (experimental under the standing lane auto-accept, 2026-10-11; V1-3382)
  `corvint test --dry-run --summary` SHALL print, in place of the JSON plan, a text summary of at
  most 4096 bytes: the scope, placement, shard and manifest digest; the fallback reason (`none`
  when there is none); the shard's unit count by adapter and slice and its invocation count; the
  counts of still-required checks, no-suite languages and incomplete entries; then the incomplete
  entries and the selected units, each cut to 200 bytes, as many as fit, and `(+N more)` for the
  rest; and a last line naming the JSON form. Stderr, the exit status and `--manifest` are those
  of the JSON dry run. `--summary` without `--dry-run` SHALL be refused as invalid arguments.
  Intent: a FULL dry run printed about 66 KB, which an agent read only to learn the scope and the
  reason. Non-goals: a machine-readable summary; the JSON stays the contract. Failure mode: a
  long reason or entry is cut with `...`. Evidence: `TestSTRV0800DryRunSummaryIsBounded` (400
  units, a long reason and incomplete entry stay under the bound; another shard's unit is not
  named; `--summary` alone is refused) and `TestSTRV0800CLIDryRunSummary`. Rollback: remove
  `testDryRunSummary` and the flag.
- `STR-V0-120`: (experimental under the standing lane auto-accept, 2026-11-01; V1-3530; refines `STR-V0-003`) When a `corvint test` manifest has any `incomplete` entry, the human stderr SHALL end with one `corvint-test: VERDICT INCOMPLETE: scope SCOPE is planned but cannot run complete (FIRST-ENTRY); exit 3 is INCOMPLETE, not FAIL` line, and the `--dry-run` JSON SHALL carry `"verdict": "INCOMPLETE"` (else `"PLANNED"`), so the two agree although the scope reads FULL; for an unreadable declaration the first entry names `.github/cishards/test-commands.json`. The `corvint test` help SHALL say a dry run exits 0 for PLANNED and 3 for INCOMPLETE. Non-goals: changing the planned scope, the exit codes or the existing FALLBACK and INCOMPLETE lines. Evidence: `TestSTRV0120DryRunVerdictAgreesAndNamesTheDeclaration`. Rollback: drop the VERDICT line, the `verdict` key and the help sentence.

- `STR-V0-920`: (experimental under the standing lane auto-accept, 2026-10-31; V1-3470; refines `STR-V0-004` and the `GATE_STEPS` rule (d) above) The Makefile's `GATE_STEPS` assignment and `shell-test:` rule SHALL each list one entry per backslash-continued line, ending in a comment line that names the rule: `GATE_STEPS` keeps its first five steps (`host-adapter-node-test go-version go-test go-vet cross-vet`) in that order and the rest sorted, and the `shell-test` prerequisites are sorted, so two lanes that add different steps insert at different lines and merge without a conflict. Rule (d) still reads exactly one plain `GATE_STEPS = ...` assignment, as make's logical line (continuations joined, the comment dropped); `TestSTRV0004ShellTestIsTheGateShellSteps` and the `no-python-runtime-dependency` reader read logical lines too. Non-goals: a merge driver for the Makefile; two lanes adding the same step, or steps that sort to the same place, still conflict, trivially. Failure modes: an entry line without its trailing backslash ends the list early, which test-commands-check reports as gate steps missing from `shell-test`. Evidence: `TestGateStepsTwoLaneMergeIsClean_STR_V0_920` (the real Makefile's lists are sorted; two lanes each adding a step to both lists merge cleanly and the merged `GATE_STEPS` and `shell-test` list both). Rollback: rejoin each list on one line.
- `STR-V0-908`: (experimental under the standing lane auto-accept, 2026-11-01; V1-3796; refines rule (f) of `STR-V0-006`) In the `ledger/go-test` comparison, `tools/test-commands-check` SHALL resolve the exact expression `$(patsubst %/,%,$(or $(TMPDIR),/tmp))` in a ledger variable's value as `/tmp`, its value in the declared CI environment, which sets no `TMPDIR`, and SHALL keep refusing every other make expression it cannot expand. Intent: the Makefile's `CORVINT_GOCACHE` default follows `TMPDIR` (ASD-V0-914) so lanes stop filling a small `/tmp`; as with `STR-V0-174`, a caller's `TMPDIR` only moves the build cache, which is not a test input. Failure mode: a local `make gate` with `TMPDIR` set runs on a different cache directory than the declaration names; results do not depend on it. Evidence: `TestSTRV0006DeclarationMatchesMakefile` on the repository Makefile and the `cache` and `cache function` mutations of `TestSTRV0006LedgerMatchesDeclaration` (`tools/test-commands-check/main_test.go`). Rollback: drop `tmpdirDefault` and restore `CORVINT_GOCACHE ?= /tmp/corvint-go-build-cache`.

- **STR-V0-770:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-3573)
  Every whole-package unit of a `corvint test` manifest MUST carry a `reason` naming the reader it
  rests on. A plan selection's `whole: KIND via PATH` reason SHALL add, for `BINARY_EXEC`, the
  command whose built binary the package runs (`(runs the built UNIT binary)`), for
  `UNBOUNDED_READER`, the cause of its unbounded reads, and for `DEPENDENCY_PATH`, the unit its
  dependency path comes through (`(imports UNIT)`); other witnesses already name the package. A
  package the AFP-V0-012 attribution adds beyond the plan's selections, which had no reason
  before, SHALL carry `whole: attributed: LINE`, its own attribution line from
  `gateselect.SelectStructural` (for example `reader PKG <- PATH` or `frontier PKG ...`). The
  selection, its slices and every verdict are unchanged. Measured on this lane's head with a
  probe change to `internal/appmap/compile.go` and `docs/E2E-ADOPTION.md`: 109 whole Go packages,
  47 of them with no reason before and none after; 30 `BINARY_EXEC` consumers of `cmd/corvint`,
  14 dependency paths, 12 and 32 unbounded readers (code and documentation path), and 46
  attribution-only packages (36 `reader`, 10 `frontier`). The base binary and this head select the
  same 109 packages on it, so a stale binary accounts for none of the count here; the attribution-only
  `reader` lines come from the fast-tier lexicon (AFP-V0-765 difference (4)). Rollback: remove
  `wholeReader` and `testAttributionReasons`.

- **STR-V0-548:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-3478)
  Every Go unit of a `corvint test` manifest that carries a prose `reason` MUST also carry
  `reasonCode`, a stable code from a closed set that `sessiontest.ReasonCode` derives from the prose:
  `selected-changed-tests`, `selected-reaching-change`, `selected-build-only`, `whole-attributed`,
  `whole-also-selected`, `whole-not-separable`, `whole-test-side-effect`, `whole-unreadable`,
  `whole-shared-declaration`, `whole-test-imports-changed`, `whole-no-test-function`,
  `whole-pattern-bound`, `whole-not-in-graph`, `whole-no-changed-test-file`,
  `whole-foreign-test-file`, `whole-nested-module`, `direct-source-change`,
  `direct-source-non-function-edit`, `direct-source-reference-signature`,
  `direct-source-every-test-reaches`, `direct-source-slice-bound`, `reached-via-KIND` (the plan
  witness kind in kebab case, for example `reached-via-unbounded-reader`), and `other` for prose
  no rule matches. The prose is unchanged. `tools/selection-baseline` classifies units by the code
  and no longer greps the prose; its old `changed too` match had been dead since the prose
  changed (V1-3348). Non-goals: codes for non-Go units. Failure modes: a new prose shape without a
  rule reads as `other`, which the pinning test catches. Evidence:
  `TestSTRV0548ReasonCodesPinTheProseShapes`. Rollback: remove `reasonCode` and `ReasonCode`, and
  restore the prose grep.

- **STR-V0-8301:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5011;
  amends STR-V0-018) A `corvint-test-manifest/0` written by a binary whose Go build stamp names a
  Git commit (`vcs.revision`, the same build information AFP-V0-846 judges) SHALL carry
  `producer`: `{"commit": <40 hex>, "commitState": "clean" | "modified" | "unknown"}`, read from
  that stamp alone, beside `source.head`, the HEAD the manifest was planned for. A binary without a
  stamp (a release archive, a `-buildvcs=false` build) records no `producer`, never a guess, and
  such a manifest keeps its bytes; the member is part of the canonical encoding and the digest, so
  a shard cannot match a manifest another binary wrote. Consumers that run a manifest's selection
  outside `corvint test` (`script/heavy.sh --plan`, TSP-V0-8131) refuse a manifest whose producer
  is missing, unknown here or stale for HEAD. Non-goals: judging a modified worktree by anything
  but its stamped commit (as AFP-V0-846). Evidence:
  `TestSTRV08301ManifestCarriesItsProducer_STRV08301` (Build records it, round trip, a manifest
  without one reads, the digests differ) and `TestSTRV08301DryRunManifestNamesItsProducer_STRV08301`
  (a stamped binary writes it with `source.head`; an unstamped one writes none). Rollback: remove
  `Producer` from `Manifest` and `Input` and `manifestProducer` from `cmd/corvint`.


- `STR-V0-8701`: (proposed 2026-11-09; V1-5256; delivery experimental) Decision: the first non-Go
  adapter is `provider`. It runs the Vitest and Playwright test files a plan selected through the
  existing `corvint-js-test-provider` (`unit` for Vitest, `e2e` for Playwright) instead of only
  naming the language's declared full command. The adapter SHALL be registered beside `go` and
  `declared` under the unchanged `corvint-test-adapter/0` capability manifest (STR-V0-004,
  STR-V0-058), and SHALL be used only where `.github/cishards/test-commands.json` declares it in
  the optional member `"providers"`: an object that maps a runner of the closed set `playwright`,
  `vitest` to the provider argv without the selected files, run from the repository root, for
  example `{"vitest": ["corvint-js-test-provider", "unit", "--dir", "web"]}`, or for Playwright
  `["corvint-js-test-provider", "e2e", "--test-arg", "npx", "--test-arg", "playwright",
  "--test-arg", "test"]`, since the provider takes the Playwright command as `--test-arg` words.
  The strict read (STR-V0-003) SHALL refuse the whole declaration for: a runner outside the set;
  an argv word that is empty or holds whitespace or a control character; an argv whose first
  word's base name is not `corvint-js-test-provider` or whose second word is not the runner's
  subcommand; a `watch` flag;
  a bare `--` word that is not the value directly after a `--server-arg` or `--test-arg` flag,
  because the provider stops reading flags there and would ignore the selected files appended
  after it; and a Vitest `--dir` with no value, an absolute value or one that leaves the
  repository. A declaration without the member SHALL keep its digest and its behaviour.
  Non-goals: driving `corvint-ruby-test-provider` or `corvint-go-test-provider`; any other
  JavaScript runner; installing or building the provider; a new adapter manifest version.
  Failure modes: a refused `providers` member makes the declaration unreadable, which is
  `INCOMPLETE` in every scope with no unit run (STR-V0-003).
  Acceptance evidence: `TestSTRV08701DeclaredProviders` and `TestSTRV0004AdapterCapabilityManifest`
  in `internal/sessiontest`.
  Rollback: delete the `providers` member from the declaration, which restores the declared full
  command for those files with no code change; to remove the capability, revert the commits that
  add `internal/sessiontest/provider.go`, the member and the adapter registration.

- `STR-V0-8702`: (proposed 2026-11-09; V1-5256; delivery experimental) On the local runner profile,
  a selected unit `typescript:<runner>:<path>` whose runner has a declared provider SHALL become
  one execution unit: adapter `provider`, unit the selected id, slice `whole`, shard 0. The path
  SHALL be a clean, repository-relative, slash-separated path that cannot be read as an option
  (no leading `-` or `/`, no `:`, backslash, control character or `..` segment), and a Vitest path
  SHALL lie under the directory of the declared `--dir` (the repository root without one). Such a
  unit does not by itself add its language's declared full command. Everything else that names the
  language SHALL add that command, its `none` assertion or its undeclared-language `INCOMPLETE`
  exactly as before: a selected unit this requirement does not admit, a `NO_SELECTABLE_TEST`
  entry, an AFP-V0-2750 frontier, `FULL`, and a dirty language. A Playwright spec file carries
  the `typescript:e2e-runtime-dependency` frontier today, so the declared `typescript` suite
  still applies beside its provider unit. A provider unit SHALL be present in `NARROWED` and in
  `FULL` alike, a run whose only units are provider units SHALL be `NARROWED` and never
  `NOTHING`, and a shard's units SHALL be ordered Go, then provider, then declared. The `ci`
  profile SHALL plan no provider unit: there the selected id names its language's declared
  command in `checks`, as before (STR-V0-012).
  Non-goals: narrowing the `e2e-runtime-dependency` frontier, which the E2E join owns; placing
  provider units on other shards; selecting single tests inside a file.
  Failure modes: an id that is not admitted falls back to the language's declared command or to
  `INCOMPLETE`; it is never dropped.
  Acceptance evidence: `TestSTRV08702BuildProviderUnits` in `internal/sessiontest`.
  Rollback: as STR-V0-8701.

- `STR-V0-8703`: (proposed 2026-11-09; V1-5256; amended 2026-12-23 by the owner (V1-5270); delivery
  experimental) A shard's provider units SHALL run as one invocation per runner, after the shard's
  Go and declared invocations and in runner-name order: the declared argv, then `--test-file <path>`
  for each unit, and for Playwright then `--test-arg <filter>` for each unit, where the filter is
  the path with its regular-expression metacharacters escaped, because Playwright reads a file
  filter as a regular expression. The invocation runs from the repository root with the run's
  environment and adds no variable. The Vitest argv then ends with `--only-test-files`, which limits
  the run to the selected files (STR-V0-8760). Runner discovery (STR-V0-004) finds the executable
  and reads its `--version`. `--dry-run` SHALL list the invocation with its argv and units and
  launch nothing. Non-goals: starting an application server other than as the declared argv states;
  splitting one runner's files over several invocations. Failure modes: with `--external-server` the
  provider refuses a result for a file no `--test-file` names (`test-file-unbound`), for example a
  setup file of a project dependency; the declared argv must name such files, and the refusal is
  `NOT_RUN` under STR-V0-8705. A unit whose runner the declaration no longer names has no argv and
  is refused before discovery. A declared argv that ends the provider's flags with a positional word
  is not detected at read time (only a bare `--` is, STR-V0-8701); the provider then ignores the
  appended flags, and a selected file is `PASS` only as STR-V0-8704 says: a Playwright file when the
  receipt names its tests, a Vitest file when the receipt lists it among those that ran. Acceptance
  evidence: `TestSTRV08703ProviderInvocations` in `internal/sessiontest`;
  `TestSTRV08707CLIDryRunListsProviderInvocation` in `cmd/corvint`. Rollback: as STR-V0-8701.

- `STR-V0-8704`: (proposed 2026-11-09; V1-5256; amended 2026-12-23 by the owner (V1-5270); delivery
  experimental) The provider invocation SHALL be recorded in the same `corvint-test-run/0` receipt
  as the Go invocations, with adapter `provider`, its argv, runner, version, exit and one outcome
  per unit, and SHALL count toward the same result, summary and exit code (STR-V0-009, STR-V0-010).
  The adapter reads the document the provider prints on stdout, at most 8 MiB, and does not copy it
  to the output. A run counts only when the provider exits 0 with a receipt of the runner's kind
  (`unit` or `e2e`) that reports at least one test and no run-level failure. In a counted run a unit
  SHALL be `FAIL` when a test in any state other than `passed`, `flaky` or `skipped` is in its file
  or in no selected file; a failing test that cannot be attributed therefore fails every unit of the
  invocation. Otherwise a Playwright unit SHALL be `PASS` when a passed or flaky test names its file
  alone, `NO_TESTS` when only skipped tests do, and `NOT_RUN` with a reason when the receipt names
  no test of that file alone. A Vitest receipt names no file for a passing test, so a Vitest unit
  without a failure SHALL be `PASS` when the receipt lists its file among those that ran
  (STR-V0-8764). A reported file names a selected path when the two are equal or one is the other's
  trailing path segments. The output SHALL name each failing test, at most 50, and one line with the
  counts of passed, failed and skipped tests. Non-goals: per-test outcomes in the receipt; retaining
  the provider's document; a retry or flake policy (a `flaky` test passed on a retry, as the
  provider reports it). Failure modes: a test state the adapter does not know is failing; a passed
  test that two selected paths could own counts for neither. Acceptance evidence:
  `TestSTRV08704ProviderOutcomes` and `TestSTRV08704RunnerReportsProviderWithGo` in
  `internal/sessiontest`; `TestSTRV08704CLIMixedGoAndPlaywrightRun` in `cmd/corvint`. Rollback: as
  STR-V0-8701.

- `STR-V0-8705`: (proposed 2026-11-09; V1-5256; delivery experimental) A selected provider unit
  SHALL never be reported as passed without an observed result. (a) Runner unavailable: when the
  declaration names no command for the unit's runner, the executable is not found, or its version
  cannot be read, nothing is launched for that runner; the receipt SHALL record one provider
  invocation with exit -1 and every unit `NOT_RUN`, and its `incomplete` list SHALL carry the
  reason, for example `provider corvint-js-test-provider: runner corvint-js-test-provider not
  found`. (b) Unusable run: when the provider exits nonzero (1 infrastructure, 2 usage, 3
  admission or version refusal), prints no receipt document or one over the bound, or its receipt
  reports a run-level infrastructure failure, another kind, a cancelled run, a stale application
  build or no test, every unit of the invocation SHALL be `NOT_RUN` and `incomplete` SHALL gain
  `provider <runner>: <reason>; its selected tests are NOT_RUN`. (c) A Playwright unit whose file
  no reported test names alone is `NOT_RUN` with its own reason (STR-V0-8704). In each case the
  shard result SHALL be `INCOMPLETE` and `corvint test` SHALL exit 3, the other invocations of the
  shard, the Go ones included, SHALL still launch and report, and `verify-shards` SHALL report the
  run `INCOMPLETE`. The exit codes are unchanged: 0 `PASS`, 1 `FAIL`, 2 usage, 3 `INCOMPLETE`,
  and `INCOMPLETE` outranks `FAIL`.
  Non-goals: retrying a refused run; falling back to the declared full command after a refusal.
  Failure modes: every case above; a budget, cancellation or drift stop leaves the units `NOT_RUN`
  as for any adapter (STR-V0-009).
  Acceptance evidence: `TestSTRV08705ProviderRefusalsAreNotRun` and
  `TestSTRV08705RunnerProviderUnavailable` in `internal/sessiontest`;
  `TestSTRV08705CLIUnavailableProviderIsNotRun` in `cmd/corvint`.
  Rollback: as STR-V0-8701.

- `STR-V0-8706`: (proposed 2026-11-09; V1-5256; delivery experimental) When the plan `corvint test`
  compiled carries `advice.test_selection`, the command SHALL read it. An `e2e-safe-selection/1`
  member in state `narrow-selection-allowed` or `full-relevant-suite-required` adds each
  `selected[].path` once as the selected unit `typescript:playwright:<path>`, to which STR-V0-8702
  then applies; in the second state the list is the full relevant suite. Any other member (another
  schema, a `blocked` or unknown state, no `selected` list, an entry without a path) SHALL add its
  reason to the manifest's `incomplete` list, so the run and its dry run are `INCOMPLETE`, exit 3.
  An absent member changes nothing. `corvint test` passes the planner neither a selection profile
  nor a provider document today, so the member is absent and this requirement fixes how it is
  read once the E2E join supplies it. The joined plan member `plan.e2e` (APK-V0-001) is read the
  same way: each `plan.e2e.selected[].path` is added once as `typescript:playwright:<path>`, and
  a member whose scope is `UNKNOWN` while it selects nothing adds its first unknown to
  `incomplete`, so a file the plan selects is run or the run is `INCOMPLETE`. A member that
  carries `E2E_INVENTORY_UNDERIVABLE` lists only flow-linked files, so its files are added and
  that unknown is added to `incomplete` too: a test no flow links is not claimed as run.
  Non-goals: producing the member (`application-flow-understanding-v1.md` owns it); running an
  `external-test-selection/0` member; passing `selected[].project`, so a selected file runs in
  every project of the declared configuration, a superset.
  Failure modes: a member that cannot be read as a set of tests is never read as no tests.
  Acceptance evidence: `TestSTRV08706TestSelectionUnits` in `cmd/corvint`;
  `TestSTRV08702BuildProviderUnits` (the `selection incomplete` case) in `internal/sessiontest`.
  Rollback: revert the `testSelectionUnits` call in `cmd/corvint/test.go`.

- `STR-V0-8707`: (proposed 2026-11-09; V1-5256; delivery experimental) The "Per-language run
  status" section of this spec SHALL state, for each language and runner the affected plan
  selects, whether `corvint test` runs the selected tests, runs the declared full command, names
  a check or reports `INCOMPLETE`, per runner profile, and SHALL change in the same commit as the
  adapter set. `corvint test --help` SHALL describe the `providers` member, the `provider`
  adapter and the `NOT_RUN` and exit 3 rule of STR-V0-8705.
  Non-goals: a machine-readable status document.
  Failure modes: none at run time; a stale table is a documentation defect.
  Acceptance evidence: the section below; `TestSTRV08707CLIDryRunListsProviderInvocation` in
  `cmd/corvint`, which also reads the help.
  Rollback: revert the section and the help paragraph with STR-V0-8701.

- `STR-V0-8708`: (proposed 2026-12-20; V1-5790; delivery experimental) The test-command
  declaration MAY name a top-level `swiftTargets` member, `{"argv": [<word>, …]}`, the project's
  `swift test` prefix with its environment (for example
  `["env", "SWIFT_MODULE_CACHE_PATH=…", "swift", "test"]`). The argv MUST be non-empty plain
  words, and the declaration MUST also name a `swift` full command, or it is refused. When it is
  named, the plan is not FULL, the profile is local and no kill switch sends swift whole, the
  plan SHALL place each selected `swift:spm:<dir>/<target>` unit as
  `declared:swift-target:<dir>/<target>` in place of the swift full command, and SHALL run, per
  package directory, the argv plus `--package-path <dir>` (omitted for `.`) and
  `--filter '^(<target>|…)\.'` with each target name regex-quoted (`SATS-V0-763`). The full
  swift command runs instead, and no target unit is placed, when a selected Swift unit is not a
  `swift:spm:` target (an Xcode target), when a target name is not a plain identifier or starts with a digit (SwiftPM renames that
  module), or when a
  frontier, the fallback, the kill switch or FULL already runs the swift suite.
  An argv that starts with `env` and plain `NAME=value` assignments is discovered through env as
  `env <assignments> <command> --version`, since BSD `env` takes no `--version`, so env resolves
  the command under the declared `PATH` for both the probe and the run; the discovery key holds
  the prefix through the command, so two prefixed commands are never discovered as one.
  Non-goals: Xcode `-only-testing` selection, per-test filters, the `ci` profile.
  Failure modes: an unreadable or ambiguous selection runs the full command, never fewer tests;
  a filter that matches no test is a pass of `swift test` that the selection already proved
  reaches the changed target.
  A target-filtered Swift run reports the file tier. A whole package or suite reports full.
  Acceptance evidence: `TestSwiftTargetEffectTier` and `TestSwiftTargetSelection_SATSV0763`
  in `internal/sessiontest`; the
  beamfall-apple timing in `docs/build-log/2026-12-20-swift-target-selection.md`.
  Rollback: remove the `swiftTargets` member from the declaration; the full command runs again.


- `STR-V0-8709`: (proposed 2026-12-20; V1-5809; delivery experimental) A SwiftPM package whose
  graph units carry heuristic-dependent evidence SHALL run whole under `swiftTargets`: when any
  `swift:spm:<dir>/<target>` unit of the graph, reached or not, carries a `Frontier` entry other
  than `swift:overlapping-target-membership` (`SATS-V0-765`: a misread manifest's overlapping
  membership, an unresolved process launch, tests in a non-test target, which covers a re-exported
  test framework, or dynamic registration), a selected target of that package is placed as
  `declared:swift-package:<dir>` and runs the `swiftTargets` argv plus `--package-path <dir>`
  (omitted for `.`) with no `--filter`. Other packages keep their filters. Plugin-wide entries,
  which include an unresolved manifest, already run the declared swift command when they bear
  (`AFP-V0-2750`). Failure modes: a graph unit that cannot be read leaves the package unfiltered;
  an entry is never turned into a narrower selection. Non-goals: package-wide handling of Xcode
  units, which never run filtered. Acceptance evidence: `TestSwiftWholePackage_STRV08709` in
  `internal/sessiontest`, `TestSwiftWholePackages_STRV08709` in `cmd/corvint`.
  Rollback: stop filling `Input.SwiftWholePackages`; every package is filtered as under
  STR-V0-8708.

- `STR-V0-8740`: (accepted 2026-12-23 by the owner; V1-5548, V1-5598; delivery experimental) When a repository
  other than Corvint's own holds `.github/cishards/test-commands.json` and no
  `.corvint/test-commands.json`, `corvint test` SHALL print one `corvint-test: MIGRATE` line after
  its `IGNORED` line, and the `test-commands` check of `corvint adopt --setup` SHALL carry the same
  text as `migration:` evidence. The text SHALL be the exact command
  `mkdir -p .corvint && mv .github/cishards/test-commands.json .corvint/test-commands.json`,
  which works whether or not Git tracks the old file, then what the moved file means there: every
  member keeps its meaning, or, when the file is malformed for the new path or cannot be read, why
  it would be refused or was not checked. The
  old file SHALL NOT count: `.corvint/test-commands.json` stays the one supported location
  (`RNC-V1-013`), and the plan stays as it is without a declaration.

  A `languages` entry runs that one command whole. To run only the selected files, replace it by
  an entry for its runner; a `languages` entry left in place overrides the `runners` entry:

  | `languages` member | `runners` member |
  |---|---|
  | `javascript`, `typescript` | `vitest`, `jest` or `playwright` |
  | `python` | `pytest` |
  | `ruby` | `rspec` or `minitest` |
  | any other language | none; keep the `languages` entry |

  Non-goals: reading the old file, writing or moving any file, choosing a runner. Failure mode: an
  unreadable old file is named as unchecked, never as valid. Acceptance evidence:
  `TestSTRV08740PrintedMigrationMakesTheOldDeclarationCount`, which runs the printed command and
  sees the declared shell command planned in place of `INCOMPLETE`, for a tracked and an untracked
  old file, and
  `TestSTRV08740MigrationNamesWhyTheMovedFileWouldBeRefused`.
  Rollback: remove the `MIGRATE` line and the `migration:` evidence.

- `STR-V0-8760`: (accepted 2026-12-23 by the owner; V1-5270; delivery experimental; amends
  STR-V0-8703) The Vitest provider invocation SHALL end with `--only-test-files`, and with that flag
  `corvint-js-test-provider unit` SHALL run Vitest with only its `--test-file` files as positional
  file filters, relative to `--dir`, sorted and without repeats. Without the flag the command and
  the receipt stay as they were: the whole suite of `--dir`. Non-goals: selecting tests inside a
  file; the declared command; a Vitest configured by a file outside `--dir`; an opt-out. Failure
  modes: a provider older than the flag refuses it as a usage error, so its units are `NOT_RUN`
  under STR-V0-8705. Acceptance evidence: `TestSTRV08760RunsOnlyTheNamedFiles`,
  `TestSTRV08760SymlinkedProjectIsTheSameFile` and `TestSTRV08760WithoutTheFlagRunsTheSuite` in
  `internal/jstestprovider`; `TestSTRV08703ProviderInvocations` and
  `TestSTRV08760ProviderDirReadsPastTheFlag` in `internal/sessiontest`. Rollback: stop appending the
  flag in `providerInvocations`; every Vitest run is whole again.

- `STR-V0-8761`: (accepted 2026-12-23 by the owner; V1-5270; delivery experimental) Vitest matches a
  file filter as a substring of each path, so a filtered run SHALL count as the selected files only
  when the files its JSON report lists, compared by real path, equal the named files. A file that
  ran with every test skipped is listed and counts as run. Non-goals: predicting what a filter
  matches without running it. Failure modes: any difference is STR-V0-8762's full command, never a
  narrower claim. Acceptance evidence: `TestSTRV08760RunsOnlyTheNamedFiles` and
  `TestSTRV08762UnprovenSelectionRunsTheFullCommand` in `internal/jstestprovider`. Rollback: as
  STR-V0-8760.

- `STR-V0-8762`: (accepted 2026-12-23 by the owner; V1-5270; delivery experimental) The provider
  SHALL run the full command, without a filter, and record why, when no file is named, a file is
  outside `--dir`, a name starts with `-` or holds `:` (Vitest reads these as an option and a line),
  the names do not fit one command line, the filtered run left no report, an unreadable one or one
  with no test, or the files that ran differ from the named ones. Both runs SHALL share one
  `--timeout`. The filtered run SHALL be started with `--coverage.enabled=false`: part of a suite
  cannot meet coverage thresholds set for all of it, so only the full command measures coverage. A
  failure of the filtered run that the full run does not repeat SHALL stay in the receipt. A
  filtered run that failed in any other way, such as a timeout or `exit-status-unexplained`, SHALL
  be reported as that failure and not run again. Non-goals: a retry; keeping the filtered result
  when it ran more files than named. Failure modes: a name that is part of another test file's path
  costs a filtered and a full run. Acceptance evidence:
  `TestSTRV08762UnprovenSelectionRunsTheFullCommand`,
  `TestSTRV08762OversizedSelectionRunsTheFullCommand`, `TestSTRV08762FullRunKeepsFilteredFailures`,
  `TestSTRV08762RunFailureIsNotRerun` and `TestSTRV08762FilteredRunMeasuresNoCoverage` in
  `internal/jstestprovider`. Rollback: as STR-V0-8760.

- `STR-V0-8763`: (accepted 2026-12-23 by the owner; V1-5270; delivery experimental) A provider
  receipt of a run with `--only-test-files` SHALL carry `selection`: `requested` and `ran`, the
  files relative to `--dir`, `exact`, true only when the two are equal, and otherwise `reason`. The
  member is absent from every other receipt, whose bytes do not change. Non-goals: the file of each
  test. Failure modes: none beyond STR-V0-8762. Acceptance evidence: the tests of STR-V0-8760 and
  STR-V0-8762. Rollback: as STR-V0-8760.

- `STR-V0-8764`: (accepted 2026-12-23 by the owner; V1-5270; delivery experimental; amends
  STR-V0-8704) The `corvint test` receipt SHALL record `selection` on a Vitest provider invocation
  that ran: `files`, the selected repository-relative files, `exact`, and `reason` when it is false.
  `exact` SHALL be true only when the provider says so and the files it lists are the selected ones.
  A unit whose file is not listed SHALL be `NOT_RUN` with a reason instead of `PASS`, and so SHALL
  every unit of a receipt without the record; a `FAIL` stands. After a full command the output SHALL
  state the reason, and no unit takes that run's time as its duration. Non-goals: a new result or
  exit code. Failure modes: a missing or contradictory record only removes a `PASS` or `exact`,
  never adds one; a listed file whose tests were all skipped is `PASS`, unlike a Playwright file,
  because the receipt does not name it. Acceptance evidence: `TestSTRV08764SelectionOutcomes` and
  `TestSTRV08764FullRunTimeIsNotTheFilesTime` in `internal/sessiontest`. Rollback: as STR-V0-8760.

- `STR-V0-8765`: (accepted 2026-12-23 by the owner; V1-5270; delivery experimental) A complete
  TypeScript selection SHALL run its Vitest files alone, at tier `file`. While a TypeScript frontier
  is open the selection is incomplete: the declared full command SHALL run beside the provider and
  the plan SHALL name the cause (AFP-V0-2750, SLF-V1-007). A plan that is `FULL` or `INCOMPLETE`
  keeps STR-V0-8702. Non-goals: closing any frontier. Failure modes: as AFP-V0-2750. Acceptance
  evidence: `TestSTRV08765IncompleteSelectionRunsTheDeclaredCommand` in `internal/sessiontest`.
  Rollback: as STR-V0-8760; the tier returns to `full`.

- `STR-V0-8766`: (accepted 2026-12-23 by the owner; V1-5801; delivery experimental; amends
  AFP-V0-901) When the repository declares no Go run, `corvint test` SHALL leave a package outside
  every module (AFP-V0-900) out of the plan and the full Go universe although the plan selects it,
  and SHALL name it on an `EXCLUDED` line, when its own unbounded read is the only thing that
  selects it, no changed path is at or below its directory, the change touches no `go.mod` or
  `go.work`, and the go command is in module mode. `go list ./...` lists no such package, so no Go
  run could include it. For such a package alone this replaces the words "when the plan selects it"
  in AFP-V0-901; its other conditions stand. `go:module-path-unresolved` SHALL leave the test plan
  only when every selected package outside a module is left out this way and the language has no
  such entry of its own. Non-goals: running that package; bounding what it reads; the plan of
  `corvint affected`, which still names it. Failure modes: a test that only another command runs is
  stated as excluded, not as passed; a declared Go run keeps the package and the full plan.
  Acceptance evidence: `TestSTRV08766UnboundedModulelessGoTestIsLeftOut` and
  `TestSTRV08766ReachedModulelessGoTestStaysFull` in `cmd/corvint`. Rollback: drop
  `testReleasesUnboundedOutsideModule`.

- `STR-V0-8767`: (accepted 2026-12-23 by the owner; V1-5270; delivery experimental; amends
  STR-V0-8763) The `selection` of a filtered Vitest run SHALL carry `coverage`: `NOT_MEASURED`,
  because STR-V0-8762 turns coverage off. `corvint test` SHALL copy it to the `selection` of the
  invocation and print one line that says coverage and its thresholds were not measured. The member
  is absent when the full command gave the result. Non-goals: measuring coverage of a part of the
  suite; a new outcome or exit code. Failure modes: a provider that does not report the member
  prints no line. Acceptance evidence: `TestSTRV08762FilteredRunMeasuresNoCoverage` in
  `internal/jstestprovider` and `TestSTRV08764SelectionOutcomes` in `internal/sessiontest`.
  Rollback: as STR-V0-8760.

- `STR-V0-8741`: (accepted 2026-12-23 by the owner; V1-5598; delivery experimental; amends `RNC-V1-013`) The
  `RNC-V1-013` scenario of an adopter repository that has only the old file SHALL gain one outcome:
  `corvint test` names the ignored file and the exact migration (`STR-V0-8740`). The file stays
  unread.
- `STR-V0-8742`: (accepted 2026-12-23 by the owner; V1-5598; delivery experimental; amends `ADS-V0-802`) The
  `test-commands` check of `ADS-V0-802` SHALL, for an absent declaration beside an old
  `.github/cishards/test-commands.json`, also name that file as not read and carry its `migration:`
  line (`STR-V0-8740`).

  Non-goals, failure mode, acceptance and rollback are those of `STR-V0-8740`.

- `STR-V0-5802`: (proposed 2026-12-21; V1-5802; delivery experimental; amends STR-V0-009 and the
  universe check of STR-V0-004) `go list ./...` omits a package whose every Go file a build
  constraint excludes (`//go:build ignore`, an undeclared tag, another platform, cgo off), while
  the plan indexes it. Discovery SHALL accept a planned package the listing lacks only when the
  toolchain proves that exclusion: `go list -e -json`, under the runner, environment and build
  flags of the tests, reports the package in the repository's own root module with ignored Go
  files, no other Go file and the error `build constraints exclude all Go files`. The source text
  is never read to decide it. The listing itself uses the same build flags. An excluded hidden
  package (AZU-V0-9923) is proved the same way and left out of the explicit patterns, which
  `go list` and `go test` refuse. The declared Go suite shares the check. Such a package SHALL
  NOT be an argument of `go test`; a selected one gets the outcome `EXCLUDED` in an invocation
  record with no argv, and every one is an entry
  `go:<package>: build constraints exclude every Go file; not built or tested` in the receipt's
  `excluded` list, with one `corvint-test: EXCLUDED <entry>` line. The summary SHALL count
  excluded units apart from passed ones (`; N excluded by build constraints, not tested`), and
  `verify-shards` SHALL list under `excluded`, each once, every package an `EXCLUDED` outcome or a
  receipt's `excluded` list names for this reason, selected or not; it reports `INCOMPLETE` for an
  `EXCLUDED` unit whose receipt records no such entry.
  A run whose every selected Go unit is excluded tested no Go and SHALL be `INCOMPLETE`, whatever
  other adapters ran, with one reason that names the packages and says to declare the tag in
  `goFlags` or run the full gate. The rule covers the whole manifest: a shard that holds only
  excluded packages is `PASS` with `0 of N` passed when another shard has a Go unit to run, and
  `verify-shards` applies the same rule to the union of the receipts. One Go unit that ran leaves
  the result to the outcomes.
  Failure modes: a deleted, emptied, moved or broken package, an unplanned package, a build flag
  the build-context model does not know, an unreadable answer or a changed toolchain message
  proves nothing, and the run stays `INCOMPLETE`. A change to only an excluded package that has test
  files selects just that package, so its narrowed run is `INCOMPLETE` too. An excluded package
  without test files, such as a lone `//go:build ignore` program, selects no unit: a change to only
  that package runs no test and passes with `no execution unit selected`, as before this rule.
  Non-goals: testing the package under its tags (declare them in `goFlags`); nested modules, whose
  own `./...` is not compared with a plan; the dry-run plan, which still counts the unit.
  Acceptance evidence: `TestSTRV05802*` in `internal/sessiontest` and `cmd/corvint`.
  Rollback: revert the change; a repository holding such a package ends every Go run
  `INCOMPLETE` again.

## Per-language run status

Status at STR-V0-8701 to STR-V0-8707 (2026-11-09; V1-5256). "Declared command" is the language's
entry in `.github/cishards/test-commands.json`: its argv runs whole, `{"none": reason}` runs
nothing and records `noSuite`, and no entry is `INCOMPLETE` (STR-V0-004).

| Language or runner | Selected by the plan as | Local profile | `ci` profile |
|---|---|---|---|
| Go, root module | `go:<package>` and STR-V0-063 slices | runs the selected packages through the `go` adapter | runs them confined |
| Go, nested module (STR-V0-064) | `go:unobserved-module:<dir>:<path>` | runs `go test ./...` in the module | named in `checks`, not run |
| TypeScript and JavaScript, Vitest | `typescript:vitest:<path>` | with `providers.vitest`: runs the selected files through `corvint-js-test-provider unit`, or the whole suite of its `--dir` when it cannot show that only they ran (STR-V0-8762, experimental); otherwise the declared command, or with no `typescript` command the selected files through the `contract` adapter in each owning instance (RNC-V1-019) | declared command named in `checks`, not run |
| TypeScript and JavaScript, Playwright | `typescript:playwright:<path>`, and `advice.test_selection` when present (STR-V0-8706) | with `providers.playwright`: runs the selected files through `corvint-js-test-provider e2e` (experimental), and the declared command also applies for the `e2e-runtime-dependency` frontier; otherwise the declared command, or with no `typescript` command the `contract` adapter (RNC-V1-019) | declared command named in `checks`, not run |
| TypeScript and JavaScript, Jest | `typescript:jest:<path>` | the declared command, or with no `typescript` command the selected files through the `contract` adapter (RNC-V1-019) | declared command named in `checks`, not run |
| TypeScript and JavaScript, any other runner | `typescript:<runner>:<path>` | declared command | declared command named in `checks`, not run |
| Ruby | `ruby:<unit>` | declared command, or with no `ruby` command `ruby:rspec:` files through the `contract` adapter and Minitest through each instance's full command (RNC-V1-019); `corvint-ruby-test-provider` is not driven | declared command named in `checks`, not run |
| Python | `python:<module>` | declared command, or with no `python` command the module's listed test files through the `contract` adapter's pytest instances (RNC-V1-019) | declared command named in `checks`, not run |
| Swift, SwiftPM target | `swift:spm:<dir>/<target>` | with `swiftTargets`: one filtered `swift test` per package directory (STR-V0-8708, experimental), unfiltered for a package with heuristic-dependent evidence (STR-V0-8709); otherwise the declared command | declared command named in `checks`, not run |
| Rust, Swift (Xcode targets), Kotlin, .NET, shell and every other plugin language | `<language>:<unit>` | declared command | declared command named in `checks`, not run |
| Go live tests (`corvint-go-test-provider`) | not selected by this command | not driven; Go runs through the `go` adapter | not driven |
| Make targets and CI jobs (`driver:`) | reported by the plan | not run by this command | not run by this command |
| Declared binary consumers (STR-V0-750) | `UNSELECTED_BINARY_CONSUMER` | named in `checks`, not run | named in `checks`, not run |

A selected provider unit that did not run is `NOT_RUN` and the run is `INCOMPLETE`, exit 3
(STR-V0-8705).

## Non-goals

- A watch daemon, IDE integration, or per-keystroke runs; that is LPCV's live loop.
- Learned or cost-based suppression of any selected unit; costs change placement only.
- Replacing vet, format, build, interop, documentation or artifact checks; they stay full.
- Retry and flake policy (AFP-V0-029 owns reruns), remote execution, or a hosted service.
- Test-level selection inside a package beyond the existing AFP-V0-041 slices and the
  STR-V0-063 changed-test-file slices; in particular, selecting single test functions by the
  assertion that changed, or by a source change's reach inside a package.
- Relaxing any AFP-V0-028..030 admission condition or the shadow bar.
- Fetching durations: the shard planner reads tables an operator already retained (STR-V0-051;
  `refresh --history` retains them locally, STR-V0-056); it fetches no hosted run and never
  reads `corvint-test-run/0` receipts (STR-V0-011). Wiring `--history` into the CI workflow is a
  `.github/` change outside these requirements.
- Splitting one listed file across shards other than by its AFP-V0-041 slices (STR-V0-057): an
  unsplit file heavier than the ideal shard still sets the floor of a measured plan.
- Age-based retention: STR-V0-056 bounds the retained tables by count only.
- Narrowing a run whose dirty set holds an unindexed source file under `.github/` (V1-2708 AC5):
  such a file is `UNINDEXED_SOURCE_PATH`, outside the STR-V0-003 allowlist, and the control plane
  it lives in is admitted whole (AFP-V0-420 to AFP-V0-430), so the run stays `FULL` with that
  typed reason, which is already the narrower typed fallback; indexing `.github/` sources is not
  this runner's decision.
- For the provider adapter (STR-V0-8701 to STR-V0-8707): driving the Ruby or Go live-test
  provider, any JavaScript runner other than Vitest and Playwright, provider units in the `ci`
  profile, narrowing a Playwright file's `e2e-runtime-dependency` frontier, selecting single
  tests inside a file, and retrying or replacing a refused provider run.

## Boundaries and failure modes

| Condition | Result |
|---|---|
| Plan cannot be produced, base unresolved, module-level frontier, unallowed unknown | `FULL` with named reason |
| Language with selected units but no adapter, undeclared in `test-commands.json` | `INCOMPLETE`, nonzero |
| Language with no adapter declared `{"none": reason}` (gate-scoped: no gate step, driver or CI job runs its suite) | nothing runs; `<language>: <reason>` recorded in the manifest's `noSuite` |
| Runner version cannot be read | that adapter `INCOMPLETE`, nonzero |
| Partition, manifest or source identity differs across shards | shard fails; fan-in `INCOMPLETE` |
| Worktree bytes change during the run | drift, shard `INCOMPLETE` |
| Missing shard receipt, duplicate execution unit, unit without terminal outcome | fan-in `INCOMPLETE` |
| Receipt invocation citing no, or another, adapter manifest version (STR-V0-059) | fan-in `INCOMPLETE` |
| Any failed outcome or nonzero adapter exit | `FAIL`, nonzero |
| `.github/cishards/test-commands.json` unreadable (absent, oversized, unknown or malformed member, no `go`) | `INCOMPLETE` in every scope, nonzero, no unit runs |
| The Makefile `go-test` rule is not exactly the `tools/test-commands-run` delegation (a prerequisite, `::`, a changed, continued or second recipe line, no recipe, a second rule, a recipe on a rule whose target could match `go-test`), a Makefile or included line sets `SHELL`, `.SHELLFLAGS`, `MAKEFLAGS` or `.RECIPEPREFIX`, exports `MAKEFLAGS` or every variable, or defines a target- or pattern-specific variable that could reach `go-test`, the Makefile needs make to be read (`$(eval)`, `define`, a computed or missing `include`), `GATE_STEPS` is not one literal line, a declared `make` target is absent, or a `make gate` step recipe runs a `none` language's runner | `make test-commands-check` fails (`make gate`, CI doc-gates) |
| The declaration is unreadable or absent when `make go-test` runs, or the runner is started with arguments or outside the repository root | `tools/test-commands-run` refuses with exit 2 before `go` starts; `go test` does not run |
| Bound exceeded | `INCOMPLETE`, nonzero |
| Signal | owned groups killed, `INCOMPLETE`, no fallback |
| CI admission fails (pins, queue rules, `.github/` change, trip, kill switch) | `FULL` |
| A `DIRECT_TEST_CHANGE` package whose changed test files share a declared name with an unchanged one, declare `init` or `TestMain` or initialize a variable with a call (now or at base), declare no test function, do not parse or cannot be read, or whose package another dirty path also reaches (STR-V0-063) | the package runs whole with that reason in its manifest unit; nothing is narrowed on a missing proof |
| A dependent nested module's synthetic unit (AFP-V0-582) in the graph (STR-V0-069) | left out of the root Go universe and recorded in the manifest's and each receipt's `excluded` list and an `EXCLUDED` verdict line; the run is not `INCOMPLETE` for it |
| A planned Go package whose every Go file a build constraint excludes, proved by the toolchain (STR-V0-5802) | never given to `go test`; `EXCLUDED` outcome when selected, receipt `excluded` entry and verdict line; the run is not `INCOMPLETE` for it while another Go unit runs |
| Every selected Go unit of the manifest is such a package (STR-V0-5802) | `INCOMPLETE` naming the packages, whatever other adapters ran |
| A planned Go package missing from `go list` for any other reason, or an unplanned one (STR-V0-004, STR-V0-5802) | `INCOMPLETE` naming it, no Go unit runs |
| A changed test file whose test function an unchanged test file calls (STR-V0-070), or whose import set differs from the package's at base or holds a blank or dot import now or at base (STR-V0-071) | the package runs whole with a reason naming the files, the name or the import path |
| Several changed test packages whose separability the one bulk walk cannot settle (STR-V0-072) | each such package runs whole with the `not separable` reason; nothing is narrowed |
| Unknown flag, flag without its value, stray argument (STR-V0-062) | exit 2 `invalid-arguments` naming the word at fault, then the usage line; nothing written |
| A dirty path the plan attributes only through rule (d) (STR-V0-061) | run set holds the plan's `UNBOUNDED_READER` selections for it, never `gateselect.Select`'s rule (d) set, which shares the planner's reach (AFP-V0-464) |
| `test shards` history absent, unreadable, not admitted, over 64 tables, or naming no listed file | complete round-robin, `fallback` reason, stderr `FALLBACK`, exit 0 (STR-V0-053) |
| `test shards` list empty, oversized, repeated or malformed entry; bad count or K | exit 2, no plan |
| `--shard-plan` a FIFO, device, directory, symbolic link, missing or oversized (STR-V0-055) | exit 2 `test-shard-plan-unreadable` at once, nothing runs |
| `--shard-plan` non-canonical, incomplete, with a foreign digest, or with an incomplete, misflagged, oversized or co-located slice set | exit 2, nothing runs |
| `test shards` supplied table not admitted (STR-V0-056) | STR-V0-053 fallback, reason begins `test-shards-history-invalid` |
| `test shards` only one of `--test-slices` and `--split-allow`, or either unreadable | exit 2, no plan |
| Slice file or allow-list unusable, over 256 slices or 4 MiB of slices, or history fallback (STR-V0-057) | nothing split, every entry whole |
| `refresh --history` refused refresh, bad `--keep` or `--at` | exit 2, neither table nor retained file written |
| `refresh --history` retained-file write or prune fails | exit 2; the table is unchanged when the write fails |
| Measured plan for another shard count, or omitting a run-set package | no Go unit, `INCOMPLETE` |
| A dirty path in a nested Go module the root does not build (AFP-V0-650), local profile (STR-V0-064) | one `go-module:<dir>` unit runs `go test ./...` from the module with `GOWORK=off`; `FULL` still runs it |
| The module's `go list ./...` fails (STR-V0-064) | nothing launched for it; `INCOMPLETE` naming the module directory |
| A module the root requires or replaces, an unreadable `go.mod`, a malformed module detail, or the `ci` profile (STR-V0-064) | `FULL`, the unallowed entry naming the module |
| A declared binary consumer of a Go command the change reaches (AFP-V0-762), any profile (STR-V0-750) | the run keeps its scope and names the consumer once under `checks` as still required, not run |
| A malformed consumer detail (STR-V0-750) | `FULL`, the unallowed entry naming the file |
| A `providers` member with an unsupported runner, a wrong executable or subcommand, a `watch` flag, a bare `--` that ends the provider's flags, or a Vitest `--dir` outside the repository (STR-V0-8701) | the declaration is unreadable: `INCOMPLETE` in every scope, nonzero, no unit runs |
| A selected `typescript:<runner>:<path>` with no declared provider, an unsafe path, a Vitest path outside the declared `--dir`, or the `ci` profile (STR-V0-8702) | the language's declared command, its `none` assertion, a `checks` entry in `ci`, or `INCOMPLETE` when undeclared; never dropped |
| A provider that is not found, has no readable version, or is no longer declared for a planned unit (STR-V0-8705) | nothing launched for it; its units recorded `NOT_RUN` in an invocation with exit -1, the reason in `incomplete`, `INCOMPLETE`, exit 3; the other invocations still run |
| A provider run that exits nonzero, prints no receipt document or one over 8 MiB, or reports an infrastructure failure, another kind, a cancelled run, a stale application build or no test (STR-V0-8705) | every unit of the invocation `NOT_RUN`, the reason in `incomplete`, `INCOMPLETE`, exit 3 |
| A Playwright unit whose file no reported test names alone (STR-V0-8704) | that unit `NOT_RUN` with its reason, `INCOMPLETE`, exit 3 |
| A Vitest run that cannot be shown to have run exactly the selected files (STR-V0-8762) | the provider runs its full command; `selection.exact` is false with the reason, also printed |
| A Vitest unit whose file the receipt does not list as run, or a receipt without `selection` (STR-V0-8764) | that unit, or every unit, `NOT_RUN` with its reason, `INCOMPLETE`, exit 3 |
| A failing provider test in a selected file, or in no selected file (STR-V0-8704) | the owning unit, or every unit of the invocation, `FAIL`; exit 1 unless the run is also `INCOMPLETE` |
| An `advice.test_selection` member of another schema, `blocked`, or malformed (STR-V0-8706) | the reason in the manifest's `incomplete`; `INCOMPLETE`, exit 3, in a dry run as well |

Every failure fails closed toward a larger run or a nonzero exit. No path narrows on missing
evidence (invariant 2), and repository declarations outrank the planner (invariant 3).

## Acceptance evidence

Testing matrix (all `NOT_RUN` until implementation):

- fixture repositories per verdict (`NARROWED`, `FULL` for each fallback reason, `NOTHING`,
  `INCOMPLETE`), each asserting the exact receipt;
- `--dry-run` executes no process other than Git;
- universe placement equals the current `go-product-shard` membership for the same inputs;
- the `--dry-run` run set of a dirty source file holds its package, its importers, its path-literal
  readers and the plan's `UNBOUNDED_READER` selections, and no package reached only past a test
  importer's own package or through a path-token holder of a root locator (STR-V0-061,
  AFP-V0-464);
- balanced placement places every execution unit once for 1 to 16 shards, a split package's
  catch-all slice included;
- `verify-shards` reports `INCOMPLETE` for a dropped, duplicated, extra or foreign-digest receipt
  and a missing empty-shard receipt, and for a shard that recorded `INCOMPLETE` after drift while
  its outcomes all passed with zero exits, and `FAIL` for a failed outcome or nonzero exit with every
  digest correct;
- editing an already-dirty file between planning and launch, or during the run, yields drift;
- planning failure runs the declared full scope, and an unreadable declaration is `INCOMPLETE`
  in every scope with no runner started;
- a language without an adapter runs its declared full command, records a declared `none`
  assertion in `noSuite` and runs nothing, or is `INCOMPLETE` when undeclared;
- a declared repository-relative command (`./tools/...`) runs from `--root` when `corvint` is
  invoked from another directory;
- `make test-commands-check` passes on the repository and fails for an absent declaration, a
  declared `make` target that does not exist, a `none` language whose runner a gate step runs, a
  `none` language the gate has no runner list for, and for each Makefile text rule: a changed,
  continued or second `go-test` recipe line (also after a comment line), a missing recipe, a
  prerequisite or `::` on the `go-test` line, a second `go-test:` rule, `SHELL`, `.SHELLFLAGS`,
  `MAKEFLAGS` or `.RECIPEPREFIX` assigned (plain, exported, for `go-test`, for a pattern),
  `export MAKEFLAGS`, bare `export`, `.EXPORT_ALL_VARIABLES`, a target-, pattern-, match-anything-
  or expanded-target variable reaching `go-test`, a recipe on a pattern or expanded-target rule
  (tab-indented or after `;`), `$(eval ...)`, `define`, a computed or missing `include`, a second
  or expanded `GATE_STEPS`, and a `SHELL` set in a nested included file; and passes for an
  unrelated pattern variable or rule, `go-test` as a prerequisite, an empty conditional and a
  missing optional include;
- `tools/test-commands-run` under a fake `go` on `PATH` receives `test <go.flags> ./...`, the
  repository root as its directory and `go.env` over an inherited `GOCACHE` while an inherited
  `GOFLAGS` is kept, propagates `go`'s exit status, and refuses arguments, an unreadable or
  absent declaration and a directory without `go.mod` with exit 2; `make -n go-test` prints the
  one line `go run ./tools/test-commands-run`;
- signal tests show killed groups and no fallback start;
- the STR-V0-013 parity report over the retained substitute corpus;
- `test shards` weighs by the median of the last K runs, flags unknown files, places every file
  once for 1 to 16 shards, repeats its bytes and digest, falls back to the reported round-robin for
  each history failure, and writes nothing but stdout and stderr; a measured plan drives a
  two-shard local run whose union `verify-shards` accepts and whose missing receipt is
  `INCOMPLETE`;
- a FIFO `--shard-plan` is refused with `test-shard-plan-unreadable` within a bounded time while
  no writer opens it (STR-V0-055);
- `refresh --history` writes byte-identical dated tables, keeps exactly the newest N matching
  names and no other file, and the retained files plan without fallback; a malformed table names
  `test-shards-history-invalid` (STR-V0-056);
- a sliced plan places every slice once on distinct shards, binds its slices in the digest,
  round-trips through `ReadShardPlan`, and runs each slice as a measured unit (STR-V0-057). The
  STR-V0-057 wall-clock comparison against whole-package measured placement is `NOT_RUN`.
- a fixture repository with one changed Go package and one changed Playwright spec file runs
  both through `corvint test --base`: the receipt holds a `go` invocation and a `provider`
  invocation whose argv names the spec file, each with a `PASS` outcome, and the same fixture
  without the provider on `PATH` records the unit `NOT_RUN` with the reason and exits 3 while
  the Go invocation still passes (STR-V0-8704, STR-V0-8705);
- the provider adapter's declaration refusals, planning fallbacks, argv and outcome mapping are
  table-tested in `internal/sessiontest` (STR-V0-8701 to STR-V0-8705), and the
  `advice.test_selection` read in `cmd/corvint` (STR-V0-8706). A run against a real Vitest or
  Playwright installation is `NOT_RUN`: the fixtures use a stand-in provider executable that
  prints the provider's receipt document.

Promotion from experimental requires the parity report, 20 merged PRs through the queue on the new
CI call site with complete forward rows and no trip, and median and p90 PR wall time and
runner-minutes per merged PR measured before and after, retained in a build-log entry. Unavailable
hosted measurements stay `NOT_OBSERVED`. Balanced placement is promoted separately. Locally it
qualifies only if executed runs over the same frozen pairs, with the same shard count, lower the
p90 of the slowest shard's wall time by at least 20% against universe placement, with every
execution unit placed once; otherwise it stays unpromoted. In CI it qualifies only after an accepted AFP-V0-028 amendment defines an executed
comparison, and only if that lowers p90 narrowed-PR wall time over 20 PRs. Computed placement
estimates never count as observed timing.

Kill criteria: an unexplained parity difference that cannot be fixed; any queue `MISS` caused by the
runner rather than the selector; or balanced placement failing the local 20% bar or the CI p90 bar
above, which removes balanced placement only.

## Rollout and rollback

1. Go adapter, `--dry-run`, receipts and universe placement, used by hand alongside both drivers.
   Done (slice 1).
2. Parity report (STR-V0-013); then `make gate-affected` calls `corvint test`. Done: the parity
   report (slice 2, decision 0526), and the call site (slice 3, `script/gate-affected-corvint.sh`).
3. CI call site behind AFP-V0-016 consent with a new forward epoch; shadow first, as AFP-V0-029.
   Slice 3 adds the shadow `--dry-run` step and `CORVINT_PR_FORWARD_EPOCH: "1"`. The shadow now
   runs: AFP-V0-047 builds it from `CORVINT_TEST_SHADOW_SOURCE`, outside the tested checkout and
   apart from the empty driver pins, and retains each PR shard's selection for the AFP-V0-029
   forward rows. Step 3 remains a shadow, NOT promoted: the Go tests step still executes every
   shard in full, and nothing narrows until the AFP-V0-029 bar is met and V1-0812 lands.
   Promotion evidence (V1-1257, 2026-10-16): parity over the retained corpus and 142 hosted shadow
   runs with no `UNEXPLAINED` difference or `MISS`, 20 queue-merged epoch-1 PRs with complete
   forward rows and no AFP-V0-030 trip, and observed before and after timing. With the STR-V0-004
   manifest and STR-V0-011 now executable (STR-V0-058, STR-V0-059), the runner is implemented
   under decision 0544 item 6, which adopts the non-latching AFP-V0-030 reading; this step stays an
   experimental shadow.
4. Balanced placement executes locally; in CI it is computed and retained while universe
   placement executes, until an accepted AFP-V0-028 amendment says otherwise.
5. Further adapters, each with its own fixture qualification, before its language may narrow.
6. Duration-balanced shard plans (STR-V0-050..054): `corvint test shards` and local measured
   placement, experimental; CI keeps universe placement and `.github/` is unchanged. Promotion
   follows balanced placement's local 20% bar against universe placement. STR-V0-055..057 keep
   that status: sliced measured plans need the same executed 20% comparison, `NOT_RUN`.
7. The `provider` adapter for Vitest and Playwright (STR-V0-8701 to STR-V0-8707): local profile
   only, opt-in through the declaration's `providers` member, experimental. This repository's own
   declaration does not declare it. Promotion needs an executed run against a real Vitest and a
   real Playwright project, `NOT_RUN`, and the E2E join before a Playwright file's declared suite
   may be narrowed away.

Rollback of STR-V0-8701 to STR-V0-8707: delete the `providers` member from the declaration, which
restores the declared full command with no code change; or revert their commits. A receipt with a
`provider` invocation is then refused by the older binary's `verify-shards` as an unregistered
adapter, so mixed binaries fail closed, `INCOMPLETE`. `advice.test_selection` is then ignored
again, as before.
Rollback of STR-V0-750: revert its commit; AFP-V0-762 consumer entries then force `FULL` again on
the local profile. Rollback of its V1-4361 `ci` extension: revert that commit; the driver and the
`ci` profile then force `FULL` on a consumer again, together.
Rollback of STR-V0-064: revert its commit; AFP-V0-650 module entries then force `FULL` again, and
the optional `dir` member leaves manifests, dry-run documents and receipts.
Rollback of STR-V0-055..057: revert their commits. STR-V0-055 restores the earlier plain open;
`--history`, `--test-slices` and `--split-allow` are additive flags, a plan without slices is
byte-identical, and retained files under a `--history` directory may be deleted by hand.
Rollback of STR-V0-050..054: revert their commit; `test shards` and `--placement measured` are
additive, read no state other than their named inputs, and change no default, CI step or receipt
reader. Rollback of the V1-1257 evidence edits: revert their commit; they change no code, CI or selection.
Rollback of the V1-1257 promotion (STR-V0-058, STR-V0-059): revert its commit. The delivery status
returns to experimental, receipts lose the `adapterManifest` member and `verify-shards` its check;
receipts written by the promoted binary are then refused by the strict reader, so mixed binaries
fail closed, `INCOMPLETE`.
Rollback: restore the previous call site (`script/gate-affected.sh`, `tools/corvint-pr-tests`),
which this spec leaves in place until step 3 is promoted. For slice 3: point the `gate-affected`
target back at `GO_TEST_COMMAND='$(GO_TEST_COMMAND)' script/gate-affected.sh "$(BASE)"` (the
script and its test stay in the tree, and `gate-affected-test` still runs it), and delete the two
shadow steps and `CORVINT_PR_FORWARD_EPOCH` from `.github/workflows/ci.yml`, which changes no CI
decision (clearing `CORVINT_TEST_SHADOW_SOURCE` alone stops the shadow, AFP-V0-047); `CORVINT_PR_NARROWING=off` restores full
CI immediately (AFP-V0-030). Removing the command removes no other capability.

## Traceability

| Requirement | Implementation | Evidence |
|---|---|---|
| STR-V0-7305 | `Runner.Execute`, optional `Receipt.CompletedAt` | `TestExecuteCompletionTime_STRV07305` |
| STR-V0-001 | `cmd/corvint/test.go` (`compileAffectedGraph` shared with `affected`) | `cmd/corvint/session_test_command_unix_test.go` TestSTRV0018CLIDryRunLaunchesNoRunner, TestSTRV0010CLIRunWritesReceipt, TestSTRV0001CLIRefusesProtectedOutputPaths |
| STR-V0-002 | `internal/sessiontest/plan.go`, `internal/gateselect` | `internal/sessiontest/plan_test.go` TestSTRV0003BuildVerdicts, TestSTRV0007UniversePlacementEqualsCIPlan |
| STR-V0-003 | `internal/sessiontest/plan.go`, `internal/sessiontest/declared.go` (`ReadDeclared`: strict, bounded read of `.github/cishards/test-commands.json`) | TestSTRV0003BuildVerdicts, TestSTRV0003ReadDeclared, TestSTRV0003CLINoPlanRunsDeclaredScope, TestSTRV0003CLINoPlanRunsDeclaredLanguageCommand, TestRNCV1013CLIMalformedCommandsRefused, TestSTRV0003DeclaredRelativeCommandResolvesAgainstRoot, TestSTRV0003CLIDeclaredRelativeCommandRunsFromRoot |
| STR-V0-004 | `internal/sessiontest/run.go` (Go adapter; declared language argv), `declaredLanguage` in `plan.go` (gate-scoped `none` to `noSuite`, undeclared to `INCOMPLETE`); `tools/test-commands-check` refuses a `none` language a `GATE_STEPS` recipe runs; `internal/sessiontest/adapter.go` (`AdapterManifests`: the in-process `corvint-test-adapter/0` capability manifest of the Go and declared adapters, exactly the LPCV-V0-021 `cancel`, `discover`, `execute` and `plan` operations; `refuseUnmanifested` in `Execute` refuses an absent, re-versioned, misnamed or incomplete manifest before discovery) | TestSTRV0004ParseTestEvents, TestSTRV0004RunnerDiscoveryRefusals, TestSTRV0003BuildVerdicts, TestSTRV0003CLINoPlanRunsDeclaredLanguageCommand; `internal/sessiontest/adapter_test.go` TestSTRV0004AdapterCapabilityManifest (pinned version and operations), TestSTRV0004AdapterManifestRefusals (absent, other or empty version, other adapter, missing or unknown operations); TestSTRV0004RunnerRefusesAdapterWithoutManifest (no probe or launch for an absent or mismatched Go manifest; an unregistered adapter refused by name while Go still runs; the declared command neither probed nor run without the declared manifest) |
| STR-V0-005 | `Invocations` in `run.go` | TestSTRV0006Invocations, TestSTRV0010CLIRunWritesReceipt |
| STR-V0-006 | `Invocations` (typed argv from the declaration's Go environment and flags); `tools/test-commands-run` behind the fixed Makefile `go-test` recipe; `tools/test-commands-check` behind `make test-commands-check` (`GATE_STEPS`, CI doc-gates) | TestSTRV0006Invocations, TestSTRV0003ReadDeclared, `tools/test-commands-run/main_test.go` TestSTRV0006RunnerRunsTheDeclaration (fake `go`: argv, directory, environment precedence, exit status), TestSTRV0006RunnerRefusals, TestSTRV0006Invocation; `tools/test-commands-check/main_test.go` TestSTRV0006DeclarationMatchesMakefile (repository pass, three declaration mutations and an absent file), TestSTRV0006MakefileTextRules (thirty-five Makefile text refusals, among them a recipe line inside a conditional and `.IGNORE`, and five passes), TestSTRV0006LedgerMatchesDeclaration (twelve `ledger/go-test` refusals: flags, timeout, `-race`, cache, ledger environment, an appended or unknown variable, a changed or second recipe line, target variables; the rule removed passes), TestSTRV0006IncludedFile (nested include, prerequisite-only `$` target line), TestSTRV0006Classify |
| STR-V0-007 | `placeGo` over `cishards.PlanFrom` | TestSTRV0007UniversePlacementEqualsCIPlan, TestSTRV0009CLIShardsAndVerify |
| STR-V0-008 | `placeGo` balanced branch over the run set (`Input.Placement`); `cmd/corvint/test.go` refuses `--profile ci` execution and a sharded run without `--manifest` | `internal/sessiontest/balanced_test.go` TestSTRV0008BalancedPlacesEveryUnitOnce (1 to 16 shards, catch-all slice), TestSTRV0008BalancedUsesEveryShard, TestSTRV0008BalancedFullAndManifest; TestSTRV0008CLIUsageRefusals, TestSTRV0008CLIBalancedShards; the slice-3 CI shadow retains universe placement only, so retaining balanced placement in CI and the local 20% bar are `NOT_RUN` |
| STR-V0-009 | `internal/sessiontest/verify.go`, `corvint test verify-shards` | TestSTRV0009VerifyShardsMatrix, TestSTRV0009CLIShardsAndVerify |
| STR-V0-010 | `Receipt`, `Finish`, `testWriteReceipt`; `RunSettings` in `internal/sessiontest/runsettings.go` (V1-5837) | TestSTRV0011FinishResultAndSummary, TestSTRV0018ManifestStrictRoundTrip, TestSTRV0010CLIRunWritesReceipt, TestSTRV0010RunSettingsOfTheCaller, TestSTRV0010NamesEveryRunnerVariable, TestSTRV0010SettingsAreOptional, TestSTRV0010GoEventsNameRunTests, TestSTRV0010ReceiptWithAndWithoutUntested, TestSTRV0010ReceiptNamesUntestedPackages, TestSTRV0010NestedModuleUntested |
| STR-V0-011 | no reader other than `verify-shards` (`runTestVerifyShards` over `sessiontest.ReadReceipt` and `Verify`) | `cmd/corvint/session_test_receipt_readers_test.go` TestSTRV0011ReceiptsHaveNoOtherReader: the exact set of receipt sites in product Go (receipt symbols), scripts (including extensionless `#!` files), workflows and Makefiles (receipt profile and file name), with spy controls; a second reader in `cmd/corvint`, in `internal/sessiontest` or in a script fails it (re-proved for V1-1257: a synthetic `cmd/corvint` reader fails it, `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-19-V1-1257-str-v0-runner-promotion.md`); V1-2025 adds the indirect reach: the exact set of product packages importing `internal/sessiontest` (`cmd/corvint`, `tools/test-commands-check`, `tools/test-commands-run`) and the one use of `runTestVerifyShards` (the `runTest` dispatch), with spies for a reflecting importer and a second call or function-value use (a synthetic `cmd/corvint` `var learnHook = runTestVerifyShards` fails it). Static limit, recorded rather than closed: the guard is a source scan, so reflection or a decode inside an already-admitted importer that names no receipt symbol, a non-Go reader that computes the receipt path rather than naming it, and any reader outside this repository are not detected and stay review-only |
| STR-V0-012 | `--profile ci` argv and environment on the same code path (`ciGoEnv`, `ciGoFlags` in `run.go`); the ci branch of `declaredLanguage` in `plan.go` (declared commands to `checks`); `gate-affected` in `Makefile` over `script/gate-affected-corvint.sh` | TestSTRV0006Invocations; `internal/sessiontest/ciconstants_test.go` TestSTRV0012CIConstantsMatchFullBranch (job env, the `SHARD_TEST_P` expression whose non-PR value is `ciGoFlags` `-p 1` (AFP-V0-540), and the whole, slice and rerun `go test` lines of `go-product-shard`); TestSTRV0003BuildVerdicts (two ci-profile cases: a declared command and a make target become `checks`); `script/gate-affected-corvint_test.sh` via `make gate-affected-test` (clean, narrowed, `go.mod` FULL, committed range, failing test, bad and option-shaped BASE, SIGTERM forwarding); `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-12-session-test-runner-slice-3.md` (a real `make gate-affected` run); CI admission (pinned build, queue backstop, trip) stays the driver's, and the shadow step runs from `CORVINT_TEST_SHADOW_SOURCE` (AFP-V0-047; `TestAFPV0047WorkflowBindings`), with its first hosted run `NOT_OBSERVED` |
| STR-V0-013 | `tools/str-parity` (offline replay of `corvint test --dry-run` against `script/gate-affected.sh` and `tools/corvint-pr-tests` over `tools/str-parity/testdata/pairs-645304a2.txt`); slice 3: the local call site switched, and the shadow steps and `CORVINT_PR_FORWARD_EPOCH` in `.github/workflows/ci.yml` | `tools/str-parity/main_test.go` TestSTRV0013ParityReading, TestSTRV0013CorpusReading; `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-11-session-test-runner-parity.md` and `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-12-session-test-runner-declaration.md`: the retained 50-pair corpus, no `UNEXPLAINED` difference; the AFP-V0-011 list and the AFP-V0-029 shadow rows are `NOT_OBSERVED`, and the AFP-V0-029 shadow bar is still owed before CI narrowing; `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-12-session-test-runner-slice-3.md`: zero shadow rows, a vacuous epoch advance; `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-13-ci-forward-rows.md`: the AFP-V0-047 shadow pin and forward rows, hosted rows `NOT_OBSERVED`; `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-16-v1-1257-str-v0-promotion-evidence.md`: the 50-pair corpus rerun at the promotion base and 142 hosted shadow runs against the driver, no `UNEXPLAINED` difference, and the 20-PR forward-row count |
| STR-V0-014 | `internal/sessiontest/procgroup_unix.go`, `testExecute`; signal forwarding in `script/gate-affected-corvint.sh` | TestSTRV0014RunnerCancelAndBudgetKillGroup, TestSTRV0014CLISignalKillsRunAndExits; `script/gate-affected-corvint_test.sh` (SIGTERM reaches the running corvint, exit 143; HUP, INT or TERM during the build stops every build descendant, V1-1310; TERM with a failing `ps` stops them from a stand-in `/proc` table, V1-1400) |
| STR-V0-015 | `MaxUnits`, `MaxDocumentBytes`, `DefaultBudget`, `CIBudget`, `Runner.ShardBudget` (one deadline per shard in `Execute`, read from the `Runner.now` clock and bound through `Runner.deadline`, which tests drive as a virtual clock, V1-1445) | TestSTRV0015UnitBound, TestSTRV0014RunnerCancelAndBudgetKillGroup, TestSTRV0015BudgetBoundsTheShard, TestSTRV0012CIConstantsMatchFullBranch (the ci budget against the job's `timeout-minutes`) |
| STR-V0-016 | local profile claims no containment (help text); the slice-3 shadow steps run under the workflow's existing read-only permissions with no persisted credentials | help text; `make ci-least-privilege-check`; the AFP-V0-047 shadow checkout keeps `persist-credentials: false`; hosted shadow runs observed from AFP-V0-047 (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-16-v1-1257-str-v0-promotion-evidence.md`: 142 hosted runs retained shadow selections; the permissions themselves rest on `make ci-least-privilege-check`) |
| STR-V0-017 | `internal/sessiontest/identity.go`, drift rechecks in `Execute` | TestSTRV0017Identify, TestSTRV0017RunnerDrift |
| STR-V0-018 | `internal/sessiontest/manifest.go`, `--dry-run --manifest`, shard recompute match | TestSTRV0018ManifestStrictRoundTrip, TestSTRV0018CLIDryRunLaunchesNoRunner, TestSTRV0009CLIShardsAndVerify |
| STR-V0-019 | `checkGoTestTimeouts` in `tools/test-commands-check/main.go`; `go-test` passes `-timeout $(GO_TEST_TIMEOUT)` (V1-1552) | `tools/test-commands-check/main_test.go` TestSTRV0019GateGoTestHasTimeout (repository pass; an unbounded gate-step `go test` refused; `-timeout=` passes) |
| STR-V0-050 | `ListedFiles`, `PlanShards` in `internal/sessiontest/shards.go`; `runTestShards` in `cmd/corvint/test.go` | `internal/sessiontest/shards_test.go` TestSTRV0050ListedFiles, TestSTRV0050NearBoundaryPlanRoundTrip (4096 escaping names at the 1 MiB list bound, 4095 unknown, 64 shards: encodes over 1 MiB within the plan bound and reads back byte-identically; non-UTF-8 refused); `cmd/corvint/session_test_shards_unix_test.go` TestSTRV0050CLIShardsPlan (deterministic stdout, plan reads back, input directory unchanged, seven usage refusals), TestSTRV0050ShardsInputReadIsBounded (FIFO refused without blocking; a file growing past the bound is never returned over it) |
| STR-V0-051 | `readHistory`, `historyWeights`, `median` | TestSTRV0051MedianOfLastKRuns (K=2 and K=3 over three runs, a partially recorded file, an unknown file, K bounds), TestSTRV0050CLIShardsPlan |
| STR-V0-052 | `PlanShards` placement, `ShardPartitionDigest` | TestSTRV0052LongestFirstExactlyOnceDeterministic (a worked longest-first example; 97 files on 1 to 16 shards placed once with equal bytes and digest on repeat) |
| STR-V0-053 | `historyWeights` fallback reasons, round-robin branch of `PlanShards` | TestSTRV0053FallbackIsCompleteRoundRobin (thirteen history failures), TestSTRV0053FallbackReasonIsDeterministic (sixteen invalid durations give identical plan bytes over 50 runs; a long reason is cut), TestSTRV0053CLIShardsOverTableBound (65 tables: exit 0, FALLBACK), TestSTRV0050CLIShardsPlan (absent and missing history) |
| STR-V0-054 | `ReadShardPlan`; `placeMeasured` and the measured partition digest in `Build`; `--placement measured --shard-plan` in `parseTestOptions` and `runTest` | TestSTRV0054ReadShardPlan (seven malformed plans), TestSTRV0054MeasuredPlacement (NARROWED, FULL, other count, omitted package, no plan); TestSTRV0054CLIMeasuredShards (two-shard run, `verify-shards` PASS and missing-shard `INCOMPLETE`, five usage refusals) |
| STR-V0-055 | `DecodeShardPlan` in `internal/sessiontest/shards.go`; `readBoundedFile` of `--shard-plan` in `runTest` (`cmd/corvint/test.go`) | `cmd/corvint/session_test_shards_unix_test.go` TestSTRV0055ShardPlanReadIsBounded (FIFO with no writer refused with `test-shard-plan-unreadable` within the unchanged 30-second deadline; symbolic link, directory and missing file refused; a regular plan still runs, requesting --full for its JSON assertion under STR-V0-7313); TestSTRV0054ReadShardPlan |
| STR-V0-056 | `retain` and the `--history`, `--keep`, `--at` flags in `tools/ci-shard-costs/main.go`; `HistoryInvalidCode` in `historyWeights` | `tools/ci-shard-costs/main_test.go` TestSTRV0056RefreshRetainsDatedTables (byte-identical retained tables, newest N kept, foreign files untouched, refused refresh writes nothing, bad flags refused, retained files plan with no fallback); `internal/sessiontest/shards_test.go` TestSTRV0053FallbackIsCompleteRoundRobin (reasons begin `test-shards-history-invalid`); `cmd/corvint/session_test_shards_unix_test.go` TestSTRV0050CLIShardsPlan (absent table's reason begins `test-shards-history-invalid`) |
| STR-V0-057 | `PlanShardsSliced`, `sliceUnits`, `placeUnits`, `checkPlannedSlices` in `DecodeShardPlan`, `ShardPartitionDigest` in `internal/sessiontest/shards.go`; `placeMeasured` slice units; `--test-slices`, `--split-allow` in `runTestShards` | `internal/sessiontest/shards_test.go` TestSTRV0057SlicedPlan (weights, distinct shards, digest binds slices, round trip, no-slice plans byte-identical, fallback and unusable inputs split nothing), TestSTRV0057ReadShardPlanSliceRefusals (flags, patterns, weights, siblings, missing, duplicate, whole and sliced, order, count, empty member, each under a recomputed digest), TestSTRV0057MeasuredPlacementRunsSlices (each slice on its planned shard with its flag and pattern); `cmd/corvint/session_test_shards_unix_test.go` TestSTRV0057CLIShardsSlices |
| STR-V0-058 | `AdapterManifestProfile` and `adapterOperations` in `internal/sessiontest/adapter.go`; the pin table `adapterManifestVersionPins` in `internal/sessiontest/adapter_test.go` | `internal/sessiontest/adapter_test.go` TestSTRV0058AdapterManifestVersionPinned (every registered manifest matches its version's pin; an added or dropped operation under `corvint-test-adapter/0` and an unpinned `corvint-test-adapter/1` refused; a pinned bump passes beside the old pin); V1-2026: TestSTRV0058PinTableMatchesLock holds the pin table append-only against the committed lock `internal/sessiontest/testdata/adapter-manifest-pins.lock` (an edited or removed locked pin, a pin not appended to the lock, a duplicated or malformed lock row each fail; a synthetic edit of the shipped pin fails it). Editing the lock and the table together in one change remains review-only |
| STR-V0-059 | `Invocation.AdapterManifest` set in `Runner.Execute`; the per-invocation check in `Verify` (`internal/sessiontest/verify.go`) | `internal/sessiontest/runner_unix_test.go` TestSTRV0059ReceiptBindsAdapterManifestVersion (the receipt cites `corvint-test-adapter/0`, survives the strict read and verifies `PASS`; an empty, other or unregistered-adapter citation is `INCOMPLETE`; a receipt without the member is refused as non-canonical); `internal/sessiontest/run_test.go` TestSTRV0009VerifyShardsMatrix; `cmd/corvint/session_test_command_unix_test.go` TestSTRV0010CLIRunWritesReceipt |
| STR-V0-061 | `SelectStructural` and `selectPackages` in `internal/gateselect/select.go`; `testFillPlan` in `cmd/corvint/test.go` | `internal/gateselect/select_test.go` TestSelectStructuralLeavesRuleDToThePlan_STRV0061 (`Select` names the walker's test importer as `unresolved` and not that importer's importer, `SelectStructural` names neither, keeps the plan's selection and attributes rules (a) to (c)); `internal/gateselect/reach_parity_test.go` TestReachMatchesThePlannerGraph_V12727 (shared reach, AFP-V0-464; measured in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-26-v1-2727-shared-selector-reach.md`: on the PR #1816 mirror `gateselect.Select` fell from 210 to 163 packages, the 14 `unresolved` left having no test file; on a change to `internal/testsupport` the `--dry-run` run set fell from 262 to 114 execution units); measured on PR #1816 (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-25-v1-2708-selection-precision.md`): the `--dry-run` run set fell from 199 to 147 Go packages, the 52 dropped being `unresolved` closure entries none of which the plan selects |
| STR-V0-063 | `testGoSlices` in `cmd/corvint/test_slices.go` (the proofs, the per-package re-plan without its own changed test files); the declarations reader in `internal/liveverify/affected/golang/testfunctions.go`; `GoSlice`, `Input.GoSlices`, `goUnit`, `SliceSelected` and `Unit.Reason` in `internal/sessiontest` | `cmd/corvint/test_slices_strv0063_unix_test.go` TestSTRV0063DryRunSlicesTestOnlyChanges (a change to one of a package's two test files runs only that file's Test and Example functions, with its reason and argv; a shared helper, a source change beside the test, a dependency change, `init`, a call-initialized variable, no test function and a parse failure each stay whole with the named reason); `cmd/corvint/test_slices_strv0063_unix_test.go` TestSTRV0063RemovedInitializationKeepsPackageWhole (an `init` or call-initialized variable removed from a changed test file, or a deleted test file that had one, keeps the package whole); `internal/sessiontest/slices_strv0063_test.go` TestSTRV0063SelectedSlicePlacement (unit shape, argv, digest binds the pattern, FULL places whole); `internal/liveverify/affected/golang/testfunctions_test.go` TestSTRV0063TestFileDeclarations. Measured on `bebabe67e` with one appended comment per test file (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-27-selection-precision-tags-writes-docs.md`): `cmd/corvint`, `internal/liveverify/affected/golang` and `internal/tasks/dispatch` slice (166, 114 and 216 pattern bytes); `internal/sessiontest` and `internal/gateselect` stay whole because an unchanged test file uses a helper the changed file declares; on the five batch merges 1 of 5 `DIRECT_TEST_CHANGE` Go units slices, the rest being reached by a dependency path |
| STR-V0-069 | `Runner.discover` (AZU-V0-9920 explicit helper inventory); `testGoUniverse` and the `EXCLUDED` verdict line in `cmd/corvint/test.go`; `DependentModuleUnit` in `internal/liveverify/affected/golang/nested.go`; `Input.Excluded`, `Manifest.Excluded`, `Receipt.Excluded` and `NewReceipt` in `internal/sessiontest` | `internal/sessiontest/hidden_unix_test.go` TestHiddenHelperUniverse_AZU_V0_9920 (real exact, root-package, extra and missing helper probes); `cmd/corvint/test_universe_strv0069_test.go` TestSTRV0069NestedModuleRequiringTheRootLeavesTheGoUniverse (a nested module requiring the root is excluded with its reason, the universe equals the root's `go list ./...`, the verdict names it); `internal/sessiontest/excluded_strv0069_test.go` TestSTRV0069ExcludedUnitsAreRecorded (sorted, digest-bound, strict read-back, copied into the receipt, absent key when empty); `internal/liveverify/affected/golang/nested_test.go` TestDependentModuleUnitNamesOnlyTheSyntheticUnit_STR_V0_069; a real local `corvint test` on this repository with `tools/local-authority` present reads `COMPLETE` (`https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-28-v1-2988-nested-module-go-universe.md`) |
| STR-V0-070 | the `declared` set of `testGoSlice` in `cmd/corvint/test_slices.go` | `cmd/corvint/test_slices_strv0070_unix_test.go` TestSTRV0070WrapperTestKeepsPackageWhole (fails without the change: the package sliced to the changed test only) |
| STR-V0-071 | the import-union check of `testGoSlice` and `testBaseDeclarations` in `cmd/corvint/test_slices.go`; the import paths the test-file declarations reader in `internal/liveverify/affected/golang/testfunctions.go` records | `cmd/corvint/test_slices_strv0070_unix_test.go` TestSTRV0071ImportChangesKeepPackageWhole (a removed blank import fails without the change; added blank, dot and new imports, a removed path, a deleted file, and a shared import that still slices); `internal/liveverify/affected/golang/testfunctions_test.go` TestSTRV0071TestFileImports |
| STR-V0-072 | `testGoSlices`, `testSlicesReachedElsewhere`, `testBaseDeclarations`, `testBatchContents` in `cmd/corvint/test_slices.go`; `testSliceGitInput` in `cmd/corvint/test_slices.go`; `Graph.ReachedBeyondOwnTests` and the `ownTests` flag of `reach` in `internal/liveverify/affected` | `cmd/corvint/test_slices_strv0072_unix_test.go` TestSTRV0072SliceWalksDoNotGrowWithPackages (1, 2, 4 and 8 packages: at most 2 walks and 2 Git processes; the per-package code took 8 walks and 16 processes at 8), TestSTRV0072BulkSliceReasonsMatchPerPackageSelect (parity with the per-package re-plan); `internal/liveverify/affected/affected_test.go` TestReachedBeyondOwnTestsDropsOnlyOwnTestSelection_V1_3021 |
| STR-V0-073 | `testWholeReasons`, `wholeGoTest` in `cmd/corvint/test_whole_reason.go`; the call in `cmd/corvint/test.go` | `cmd/corvint/test_whole_reason_test.go` TestSTRV0073DryRunNamesHeavyWholeReason (fails without the change: no reason line); `cmd/corvint/test_whole_reason_cli_unix_test.go` TestSTRV0073CommandNamesHeavyWholeReasonInBothModes drives the real command in both modes (its execute case fails without the call in the run path) |
| STR-V0-173 | `--go-parallel` in `parseTestOptions` and `runTest` (`cmd/corvint/test.go`); `Declared.WithGoParallel` in `internal/sessiontest/declared.go` | `TestSTRV0173GoParallelIsBoundedAndLocal` in `cmd/corvint/test_arguments_strv0062_test.go`; `TestSTRV0173WithGoParallelReplacesTheDeclaredP` in `internal/sessiontest/declared_overrides_test.go`; `TestSTRV0173GoParallelBindsTheManifest` in `cmd/corvint/test_go_parallel_unix_test.go` (dry-run and launched argv, `declaredDigest`, refusal of a shard with another or no parallelism) |
| STR-V0-174 | `GoCacheOverride` in `internal/sessiontest/declared.go`; its calls in `Runner.discover` and `Runner.launch` (`internal/sessiontest/run.go`) and `invocation` (`tools/test-commands-run/main.go`) | `TestSTRV0174GoCacheOverride`; `TestSTRV0174InvocationHonoursCorvintGocache`; `TestSTRV0174DiscoveryAndLaunchUseCorvintGocache` (fails without the discovery override) |
| STR-V0-062 | `parseTestOptions` in `cmd/corvint/test.go` (the parse error and the first leftover argument are named before the usage line; the companion refusals name `--confine` and `--shard-plan`) | `cmd/corvint/test_arguments_strv0062_test.go` TestSTRV0062ArgumentRefusalNamesTheFault (unknown flag, missing value, stray positional, and the missing or misplaced companions `--profile ci` without or with a relative `--confine`, `--confine` under the local profile, `--placement measured` without `--shard-plan` and `--shard-plan` without it: exit 2, `invalid-arguments`, the flag at fault, empty stdout) |
| STR-V0-064 | `ModuleUnitPrefix`, `moduleDirectory`, `ModuleCovered` and the module units of `Build` in `internal/sessiontest/plan.go`; `Unit.Dir` in `manifest.go`; `Invocation.Dir`, `Planned.Dir`, the module case of `Invocations`, `runnerKey`, `discover`, `workDir`, `probe`, `launch` and `moduleOutcome` in `run.go`; `testFillPlan` and the dry-run `dir` in `cmd/corvint/test.go` | `internal/sessiontest/module_test.go` TestSTRV0064NestedModuleUnit, TestSTRV0064ModuleInvocation, TestSTRV0064ModuleOutcome, TestSTRV0064ModuleCovered; `internal/sessiontest/module_unix_test.go` TestSTRV0064RunnerExecutesNestedModule; `cmd/corvint/test_module_strv0064_unix_test.go` TestSTRV0064CLINestedModuleRuns; replay and real run in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-28-nested-module-test-unit.md` |
| STR-V0-060 | `pathDigest` in `internal/sessiontest/identity.go` (no-follow, non-blocking `openInput` plus an fstat identity check against the Lstat) | `internal/sessiontest/identity_swap_unix_test.go` TestSTRV0060PathDigestRefusesSwap (symlink, symlink-to-same-inode, FIFO and other-file swaps between the Lstat and the open are refused with the typed error inside a deadline) |
| STR-V0-800 | `testDryRunSummary`, `summaryList` and `summaryClip` in `cmd/corvint/test_summary.go`; the `--summary` flag and its refusal in `parseTestOptions` (`cmd/corvint/test.go`) | `TestSTRV0800DryRunSummaryIsBounded`, `TestSTRV0800CLIDryRunSummary` |
| STR-V0-770 | `wholeReader` in `cmd/corvint/test_slices.go`; `testAttributionReasons` in `cmd/corvint/test.go` | `TestWholePackageSelectionsNameTheirReader_V13573` |
| STR-V0-750 | `binaryConsumer`, `BinaryConsumerCheck` and the consumer case of `Build` in `internal/sessiontest/plan.go` | `internal/sessiontest/consumer_strv0750_test.go` TestBinaryConsumerIsANamedCheck_STRV0750; `cmd/corvint/test_consumer_strv0750_unix_test.go` TestSTRV0750CLIBinaryConsumerIsANamedCheck; `internal/sessiontest/allowlist_afpv0982_test.go` TestDriverAndShadowShareOneUnknownAllowlist_AFPV0982 |
| STR-V0-548 | `ReasonCode` and its codes in `internal/sessiontest/reasoncode.go`; `Unit.ReasonCode` in `internal/sessiontest/manifest.go` and `plan.go`; the classifier in `tools/selection-baseline/main.go` | `TestSTRV0548ReasonCodesPinTheProseShapes` in `internal/sessiontest/reasoncode_test.go`; `tools/selection-baseline` tests; the TSP-V0-006/861 and STR-V0-063 manifest tests |
| STR-V0-8301 | `Producer` in `internal/sessiontest/manifest.go` and `plan.go`; `manifestProducer` in `cmd/corvint/producer.go`, wired in `testRunInput` | `TestSTRV08301ManifestCarriesItsProducer_STRV08301` (internal/sessiontest); `TestSTRV08301DryRunManifestNamesItsProducer_STRV08301` (cmd/corvint) |
| STR-V0-920 | `Makefile` `GATE_STEPS` and `shell-test:`; `tools/test-commands-check/main_test.go` `TestGateStepsTwoLaneMergeIsClean_STR_V0_920`, `TestSTRV0004ShellTestIsTheGateShellSteps` on logical lines; `script/no-python-runtime-dependency_test.sh` continued-list fixtures | implemented; Go and shell tests PASS |
| STR-V0-908 | `tmpdirDefault` and its use in `checkLedger` (`tools/test-commands-check/main.go`); `CORVINT_GOCACHE ?=` in the `Makefile` | `TestSTRV0006DeclarationMatchesMakefile`; the `cache` and `cache function` cases of `TestSTRV0006LedgerMatchesDeclaration` in `tools/test-commands-check/main_test.go` |
| STR-V0-120 | `testVerdict`, `testPlanVerdict`, `testDryRun` and the `corvint test` help in `cmd/corvint/test.go` | `TestSTRV0120DryRunVerdictAgreesAndNamesTheDeclaration` (cmd/corvint) |
| STR-V0-8701 | `Declared.Providers`, `providerCommand` and `providerDir` in `internal/sessiontest/declared.go`; `AdapterProvider` in `manifest.go` and its registration in `adapter.go` | `internal/sessiontest/provider_test.go` TestSTRV08701DeclaredProviders; `internal/sessiontest/adapter_test.go` TestSTRV0004AdapterCapabilityManifest |
| STR-V0-8702 | `providerUnit`, `providerPath` in `internal/sessiontest/provider.go`; the provider branch of `Build` and `adapterOrder` in `plan.go` | `internal/sessiontest/provider_test.go` TestSTRV08702BuildProviderUnits |
| STR-V0-8703 | `providerInvocations`, `providerSelector` in `internal/sessiontest/provider.go`; `Invocations` in `run.go` | `internal/sessiontest/provider_test.go` TestSTRV08703ProviderInvocations; `cmd/corvint/test_provider_strv08701_unix_test.go` TestSTRV08707CLIDryRunListsProviderInvocation |
| STR-V0-8704 | `providerOutcomes`, `providerOwners` in `internal/sessiontest/provider.go`; the provider case of `Runner.launch` in `run.go` | `internal/sessiontest/provider_test.go` TestSTRV08704ProviderOutcomes; `internal/sessiontest/provider_unix_test.go` TestSTRV08704RunnerReportsProviderWithGo; `cmd/corvint/test_provider_strv08701_unix_test.go` TestSTRV08704CLIMixedGoAndPlaywrightRun |
| STR-V0-8705 | `providerUnavailable` and the refusals of `providerOutcomes` in `internal/sessiontest/provider.go`; `Runner.Execute` in `run.go` | `internal/sessiontest/provider_test.go` TestSTRV08705ProviderRefusalsAreNotRun; `internal/sessiontest/provider_unix_test.go` TestSTRV08705RunnerProviderUnavailable; `cmd/corvint/test_provider_strv08701_unix_test.go` TestSTRV08705CLIUnavailableProviderIsNotRun |
| STR-V0-8706 | `testSelectionUnits` and its call in `testFillPlan` (`cmd/corvint/test.go`); `Input.SelectionIncomplete` in `internal/sessiontest/plan.go` | `cmd/corvint/test_selection_strv08706_test.go` TestSTRV08706TestSelectionUnits; TestSTRV08702BuildProviderUnits |
| STR-V0-8707 | "Per-language run status" in this spec; `testHelp` in `cmd/corvint/test.go` | `cmd/corvint/test_provider_strv08701_unix_test.go` TestSTRV08707CLIDryRunListsProviderInvocation |
| STR-V0-8708 | `swiftTargetsDeclaration` in `internal/sessiontest/declared.go`; `placeSwiftTargets` in `internal/sessiontest/plan.go`; `swiftFilter` in `internal/sessiontest/run.go` | `internal/sessiontest/swift_target_test.go` TestSwiftTargetSelection_SATSV0763, TestSwiftTargetEffectTier; `internal/sessiontest/swift_target_env_unix_test.go` TestSwiftTargetsEnvPrefixRuns_STRV08708, TestCommandNameSeparatesEnvPrefixes_STRV08708 |
| STR-V0-8709 | `testSwiftWholePackages` in `cmd/corvint/test.go`; `placeSwiftTargets` in `internal/sessiontest/plan.go`; the `declared:swift-package:` case in `internal/sessiontest/run.go` | `internal/sessiontest/swift_target_test.go` TestSwiftWholePackage_STRV08709; `cmd/corvint` TestSwiftWholePackages_STRV08709 |
| STR-V0-8740 | `oldDeclarationMigration` in `cmd/corvint/adopt_setup.go`; `testCommandNotices` in `cmd/corvint/test.go` | `cmd/corvint/old_declaration_strv08740_unix_test.go` TestSTRV08740PrintedMigrationMakesTheOldDeclarationCount, TestSTRV08740MigrationNamesWhyTheMovedFileWouldBeRefused |
| STR-V0-8760 | `providerInvocations` in `internal/sessiontest/provider.go`; `runTestFiles`, `fileFilters` in `internal/jstestprovider/unit_files.go` | `internal/jstestprovider/unit_files_test.go` TestSTRV08760RunsOnlyTheNamedFiles, TestSTRV08760SymlinkedProjectIsTheSameFile, TestSTRV08760WithoutTheFlagRunsTheSuite; `internal/sessiontest/provider_files_test.go` TestSTRV08760ProviderDirReadsPastTheFlag |
| STR-V0-8761 | `ranFiles`, `selectionDifference` in `internal/jstestprovider/unit_files.go` | `internal/jstestprovider/unit_files_test.go` TestSTRV08760RunsOnlyTheNamedFiles, TestSTRV08762UnprovenSelectionRunsTheFullCommand |
| STR-V0-8762 | `runTestFiles`, `unrepeatedFailures` in `internal/jstestprovider/unit_files.go` | `internal/jstestprovider/unit_files_test.go` TestSTRV08762UnprovenSelectionRunsTheFullCommand, TestSTRV08762OversizedSelectionRunsTheFullCommand, TestSTRV08762FullRunKeepsFilteredFailures, TestSTRV08762RunFailureIsNotRerun |
| STR-V0-8763 | `FileSelection` in `internal/jstestreceipt/receipt.go` | `internal/jstestprovider/unit_files_test.go` TestSTRV08760RunsOnlyTheNamedFiles, TestSTRV08760WithoutTheFlagRunsTheSuite |
| STR-V0-8764 | `providerResult` in `internal/sessiontest/provider_files.go`; `Invocation` in `run.go` | `internal/sessiontest/provider_files_test.go` TestSTRV08764SelectionOutcomes, TestSTRV08764FullRunTimeIsNotTheFilesTime |
| STR-V0-8765 | `selectedTier` in `internal/sessiontest/effect.go` | `internal/sessiontest/provider_files_test.go` TestSTRV08765IncompleteSelectionRunsTheDeclaredCommand |
| STR-V0-8766 | `testReleasesUnboundedOutsideModule` in `cmd/corvint/test.go` | `cmd/corvint/outside_module_strv08766_unix_test.go` TestSTRV08766UnboundedModulelessGoTestIsLeftOut, TestSTRV08766ReachedModulelessGoTestStaysFull |
| STR-V0-8767 | `runTestFiles` in `internal/jstestprovider/unit_files.go`; `providerResult` in `internal/sessiontest/provider_files.go` | `internal/jstestprovider/unit_files_test.go` TestSTRV08762FilteredRunMeasuresNoCoverage; `internal/sessiontest/provider_files_test.go` TestSTRV08764SelectionOutcomes |
| STR-V0-8741 | as STR-V0-8740 | as STR-V0-8740 |
| STR-V0-8742 | as STR-V0-8740 | as STR-V0-8740 |
| STR-V0-5802 | `internal/sessiontest/gouniverse.go`; `Runner.confirmUniverse`, `Runner.Execute` and `Finish` in `internal/sessiontest/run.go`; `Verify` in `internal/sessiontest/verify.go`, both through `untestedGo`; `testWriteReceipt` and `runTestVerifyShards` in `cmd/corvint/test.go`; `receiptOutcomes` in `internal/runevidence/record.go` | `internal/sessiontest/excluded_packages_unix_test.go` TestSTRV05802ExcludedPackagesDoNotEndTheRun, TestSTRV05802OnlyExcludedUnits, TestSTRV05802OnlyExcludedUnitsPerShard, TestSTRV05802DeclaredGoSuite, TestSTRV05802DeclaredGoSuiteWithoutPackages, TestSTRV05802DeclaredTagsDecideTheExclusion, TestSTRV05802OtherDifferencesStillRefuse (real `go`); `cmd/corvint/test_excluded_packages_unix_test.go` TestSTRV05802CLIExcludedPackage (bound run, receipt, verify-shards), TestSTRV05802CLIFullRunTestsNothing, TestSTRV05802CLIVerifyListsReceiptExclusions; `internal/runevidence/store_test.go` TestRVDV1006RowsFromBothProfiles (never a pass) |

## Open decisions

- Decided for the experimental slice (STR-V0-8701, 2026-11-09; V1-5256, intent proposed): the first
  non-Go adapter is `provider`, which runs selected Vitest and Playwright files through
  `corvint-js-test-provider`. The Playwright profile's own file commands stay separate.
- Adapter order after Go, likely by the languages adopters run most.
- Whether balanced placement should ever become the default.

### pk-affected boundaries and rollback

These refinements change diagnostics, ordering advice, output projection and test measurement only.
They grant no new narrowing authority. Missing or invalid evidence keeps the existing uncertainty.
Revert the corresponding implementation and requirement together to restore the prior behavior.
Qualification limits and explicit exclusions are retained in `docs/build-log/2026-11-04-pk-affected.md`.

## Lane maintenance evidence (2026-11-04)

| Requirement | Implementation and regression |
| --- | --- |
| `STR-V0-7500` | `tools/test-commands-run/main_test.go`; `TestSTRV0006RunnerRunsTheDeclaration`, `TestSTRV0174InvocationHonoursCorvintGocache`. |

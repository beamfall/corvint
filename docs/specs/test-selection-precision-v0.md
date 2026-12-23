# Test Selection Precision V0

Owner: Russell Lewis
Date: 2026-10-30
Requirement prefix: `TSP-V0`
Intent status: experimental under the owner's standing lane auto-accept (2026-10-11; V1-3160); TSP-V0-001 amends AFP-V0-580
Delivery status: experimental
Health: KEEP
Authoritative inputs: native ticket V1-3160 (related V1-2763, V1-2896); TSP-V0-006: V1-2806; TSP-V0-007: V1-3050; TSP-V0-860: V1-2892; TSP-V0-908: V1-3538; TSP-V0-861: V1-3348; TSP-V0-940: V1-3346; TSP-V0-960: V1-3347; TSP-V0-864: V1-3348; TSP-V0-785: V1-4109; TSP-V0-950 and TSP-V0-951: V1-2167; TSP-V0-941: V1-3507; TSP-V0-942: V1-3349; TSP-V0-943: V1-3351; TSP-V0-944: V1-3808; TSP-V0-945: V1-3798; TSP-V0-946: V1-3616; TSP-V0-961: V1-3907; TSP-V0-947: V1-3587, V1-3763, V1-3788, V1-3616; TSP-V0-820: V1-4062; TSP-V0-720: V1-3350; TSP-V0-721: V1-3355; TSP-V0-722: V1-3300; TSP-V0-723: V1-3780, V1-3825; TSP-V0-830: V1-3763, V1-3587, V1-3788, V1-3755; TSP-V0-831: V1-4254; TSP-V0-980: V1-4357. These requirements narrow
when the [affected plan](affected-plan-v0.md) names a unit frontier; that spec's Requirements
section is at the 256-obligation OCM limit (`maxObligations`), so they live here.

## Agent digest
- Claim: frontiers bear only where they can; declared locators and shell callers stop widening plans; Go edits run reaching tests; PR reruns reuse passes.
- Status: experimental under the owner's standing lane auto-accept (2026-10-11; V1-3160); TSP-V0-001 amends AFP-V0-580.
- Exists: `FrontierBearsOnOwnFiles` in `internal/liveverify/affected/unit.go`; `ownFilesBear` in `internal/liveverify/affected/select.go`; `observeDirectory` in `internal/liveverify/affected/golang/golang.go`; `applyGatedLocators` in `internal/liveverify/affected/golang/gatedlocators.go`; `applyForeignCallers` in `internal/liveverify/affected/shell/callers.go`; `testSourceSlice` in `cmd/corvint/test_source_slices.go`; `rerun` and `buildPrior` in `tools/corvint-pr-tests/rerun.go`; tests named in the traceability table.
- Blocked on: TSP-V0-007's CI wiring (a `.github` change, Open question 4); Open questions names the residual shell frontier and the source-and-test slice.
- Read next: Requirements; Failure modes; Open questions.

## Intent and scope

Intent (orchestrator lane request, 2026-10-30; V1-3160): the owner asked that every run select only
the minimum safe tests. At `fd51f53a2` every non-empty Corvint plan was `UNKNOWN`, and therefore
FULL in CI, because three global frontiers bore on it: `go:build-constraint-variants`,
`go:nested-module-frontier` and `shell:foreign-invocation-unmodelled`. Each frontier SHALL be scoped
to the changes it can actually bear on, and SHALL still make the plan `UNKNOWN` wherever it applies.

## Requirements

- `TSP-V0-7301`: (accepted under the owner's standing auto-accept (2026-10-11); V1-3912) A scratch-directory refusal reaching `affected` MUST exit nonzero with code `unsupported-affected-temp`, naming the temporary-directory candidates (system/operator temp and available user cache) and suggesting TMPDIR with free writable space outside the repository. Other status failures retain their existing code.
  Acceptance evidence: `TestAffectedTempFailureNamesPathAndRemedy` and `TestAffectedTempFailureOnUnwritableParent` in `cmd/corvint/affected_temp_pk_test.go`.

- `TSP-V0-7303`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4279) Every UNBOUNDED_READER witness MUST disclose `anyDirtyPath: true`; its dirtyPath is only a representative path, never a claim that the unit reads only that path.
  Acceptance evidence: `TestUnboundedWitnessSaysAnyDirtyPath` in `internal/liveverify/affected/unbounded_cause_test.go`.

- `TSP-V0-7305`: (accepted under the owner's standing auto-accept (2026-10-11); amended under the owner's standing auto-accept (2026-11-05), self-review repair; V1-4472) Fail-fast retention MUST probe an mtime-ordered prefix of at most 64 candidates (ties by name), plus `test-run.json` if it exists outside that prefix. From this pool of at most 65 candidates it MUST retain the newest 64 by each header's RFC3339Nano `completedAt` time when available within a 64 KiB bounded header, falling back to mtime for legacy, invalid or over-bound headers. Equal times retain name ordering. This bounded pool does not claim completion-time recency for older shard receipts outside the prefix. Metadata Info failures MUST be disclosed even if the receipt falls outside the retained set; they make no recency claim. The retained receipts still undergo canonical admission and ordering MUST NOT change the selected set. This refines AFP-V0-2487 in affected-plan-selection-v0.md.
  Acceptance evidence: `TestFailFastContentTimeSurvivesTimestampTies`, `TestFailFastCompletionTimeDecidesRetention` and `TestFailFastDroppedInfoFailureIsDisclosed` in `cmd/corvint/affected_order_test.go`.

- `TSP-V0-7311`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4439) Full, compact and by-path selections MUST encode witness as an object with string kind and string dirtyPath; fields MUST NOT be retyped between forms. Full witnesses MUST retain their frozen string-array via without adding viaLength. Compact and by-path witnesses carry integer viaLength; compact chains may use viaLinks and by-path chains may be omitted. The 2026-11-05 repair charter preserves the frozen full profile over the earlier uniform-length proposal. anyDirtyPath, cause and glob carry the same meanings in each form.
  Acceptance evidence: `TestWitnessFormsShareOneObjectDecoder` in `cmd/corvint/affected_by_path_test.go`; compact/full witness reconstruction, validating compact viaLength against the frozen full via array, in `TestAffectedSnapshotMatchesCommittedPlanAcrossDirtySources` in `cmd/corvint/affected_snapshot_test.go` and `TestAFPV0035CompactDefaultPlanSummarizesTheFullPlan` in `cmd/corvint/affected_test.go`.

- `TSP-V0-7317`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4484) The fresh-directory source proof MUST reject an assignment in a backgrounded AND/OR or pipeline list, including a trailing ampersand on a later command in that list. A foreground AND/OR list remains eligible under the existing straight-line fresh-directory checks.
  Acceptance evidence: `TestFreshDirectoryRejectsBackgroundAndOrList` in `internal/liveverify/affected/shell/fresh_background_pk_test.go`.

- `TSP-V0-7318`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4576) The incremental-selection budget measurement MUST bracket each sample with the same fixed calibration workload before and after it and normalize against the mean of the two adjacent probes. On an absolute budget miss, its calibrated p95 MUST retain the existing 100 ms bound and three-round limit, while absolute over-budget results remain explicitly unenforced on a contended host. A sustained slowdown exceeding both adjacent probes MUST still fail. Parallel full-suite load qualification is separate from focused calibration tests.
  Acceptance evidence: `TestSelectionCalibrationBracketsLoadChanges` and `TestIncrementalSelectionMeetsTheLiveBudget` in `internal/liveverify/affected/liverepo/measure_test.go`.

- `TSP-V0-7315`: (accepted under the owner's standing auto-accept (2026-10-11); V1-4381) The command test executable builders MUST choose CORVINT_GOCACHE, then GOCACHE, before a TMPDIR fallback. Parallelized test candidates MUST exclude transitive environment changes, chdir, package-hook writes and timing-dependent helpers; retained serial command tests MUST carry a per-test reason inventory. Shuffled focused outcomes and measured host-specific timings MUST be retained separately from quiet-host or CI qualification.
  Acceptance evidence: `TestExecutableBuildHelpersHonorSharedGoCache` in `cmd/corvint/build_cache_pk_test.go`; `docs/build-log/2026-11-04-pk-affected-serial-tests.tsv`; the lane build log.

- `TSP-V0-7302`: (accepted under the owner's standing auto-accept (2026-10-11); V1-3913) A foreign-caller completeness refusal caused by an undeclared comment mention MUST retain the conservative refusal and additionally name the offending candidate path and line. Declaring the file as a mention remains the recovery; comments MUST NOT silently grant caller authority.
  Acceptance evidence: `TestForeignCallerCommentDiagnostic` in `internal/liveverify/affected/shell/callers_scan_test.go`.

- **TSP-V0-001:** (experimental, amending AFP-V0-580, under the owner's standing lane auto-accept,
  2026-10-11; V1-3160) A unit MAY declare `frontierBears: OWN_FILES`. Its frontier SHALL then be
  named only on a plan with a dirty path whose directory is the unit's directory (the directory of
  its first source or test file) or an ancestor of it, whatever reached the unit. A unit with no source or test file
  SHALL bear as before. `OWN_FILES` SHALL apply in both the reached-unit and the narrowed-reader
  frontier loops of selection. The Go plugin SHALL declare `OWN_FILES` on every unit it gives
  `go:build-constraint-variants`. The model: a Go package's files all live in its directory, so a
  file is added, deleted, or gains or loses a constraint only by a dirty path there; the module
  and workspace manifests and the build configuration that choose the toolchain and tags (`go.mod`,
  `go.work`, `Makefile`) lie in an ancestor; every
  variant's imports are already graph edges, so a change elsewhere reaches every variant's
  dependents through the same union edges; and one test run compiles one host variant whichever
  packages it selects, so naming the frontier for a change outside the directory added
  unreached packages to the run without exercising any other variant.
- **TSP-V0-002:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3160)
  A disk walk drops a symbolic link, though Go compiles a symlinked `.go` file's target, so a
  package's own files need not all be in its directory. The Go plugin SHALL therefore NOT declare
  `OWN_FILES` on a constrained package whose directory has a symlinked `.go` entry, or whose
  directory it cannot list; its frontier then bears whenever the package is reached, as before
  TSP-V0-001. `Source.LinkedEntries` SHALL list a directory's symlinked entries, record the
  directory unfollowed for the graph cache, and answer none on an immutable tree source, whose walk
  already refuses every non-regular entry.
- **TSP-V0-003:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; the
  orchestrator's go:nested-module-frontier decision, 2026-10-30; V1-0872) The project MAY declare
  gated root locators in `.corvint/gated-root-locators.json`, the closed JSON object
  `{"profile": "corvint-gated-root-locators/0", "packages": {DIR: {"gate": ABS, "reason": TEXT}}}`
  (at most 64 KiB and 64 packages): DIR a clean relative package directory other than `.`, ABS a
  clean absolute path other than `/`, TEXT non-empty printable text of at most 512 bytes. A
  declared package's root-locating code SHALL run only after it admits a protected document read
  under the gate, a path outside every checkout, so a test that links it reads the repository only
  on a host where the protected document names that checkout. The Go plugin SHALL clear
  `LocatesRoot` on each declared package, which keeps its own unbounded-read reason and test
  selection, so its dependents (including a dependent nested module's unit) are no longer followed
  on every dirty path (AFP-V0-012 rule (d)) but only when a change reaches them. The declaration
  SHALL declare nothing, and every plan SHALL name `go:gated-root-locators-invalid`, when it is
  unreadable, oversized, not a regular file, has an unknown member or a wrong profile, or names a
  package that is not observed, does not locate the root, or whose non-test sources do not carry
  the gate as a Go string literal. A plan with the declaration dirty SHALL name
  `go:gated-root-locators-changed`, so it is `UNKNOWN`, unless TSP-V0-608 bounds the edit. Each
  declared package SHALL carry a test
  that proves the gate from its own non-test sources and fails when the gate or the declaration
  drifts; for `internal/authoritystore` it is `TestRootLocatorGated_TSP_V0_003`.
- **TSP-V0-608:** (experimental, under the owner's standing lane auto-accept; lane affprec2 charter
  2026-11-09; V1-5192) A plan measured from a commit (`--base`, a worktree plan measured from
  `HEAD`, or a `--snapshot` plan from its pinned base) whose dirty paths hold
  `.corvint/gated-root-locators.json` SHALL compare the declaration at that commit, read from
  immutable Git objects (an absent declaration is empty), with the tree's, and SHALL seed the Go
  unit of every package directory whose entry was added, removed or changed in gate or reason as
  a changed unit, witness `GATED_LOCATOR_CHANGE` with the declaration as its dirty path, traversed
  to its transitive importers as any changed unit is: under the base declaration those importers
  were root-locator dependents (AFP-V0-012 rule (d)), and under the head declaration they are not,
  so the edit can change only what they and the package itself select. When every changed
  directory holds an observed unit and the head declaration is valid, the plan SHALL NOT name
  `go:gated-root-locators-changed`; the declaration path keeps its own classification and readers.
  The edit SHALL stay `UNKNOWN`, with that frontier, when the base declaration cannot be read or is
  invalid, when the head declaration is invalid (the plugin's `go:gated-root-locators-invalid`
  frontier is also present), when a changed directory holds no unit (a removed package), or in
  `--path` mode, which measures from no commit. The selector's qualified proof (`SelectQualified`,
  `internal/gateselect/qualified.go`), which re-plans on its own Go graph and takes that graph's
  unknowns, SHALL apply the same comparison from the plan's measured commit (`range.base`, else
  `revision`, when it is a full object ID and the plan is no snapshot), beside its AFP-V0-050
  read-scope base; a comparison it cannot make leaves its graph's frontier and the fallback. A plan
  that still names the frontier falls back at module level (TSP-V0-940), and one that does not
  attributes the declaration path by its own rules and takes the planner's Go packages, so the
  selection-baseline replay of merged change `pr-14`, which adds the declaration, narrows instead
  of `FALLBACK` (verdict `run`, cost share 0.790, misses 0).
- **TSP-V0-609:** (experimental, under the owner's standing lane auto-accept; lane affprec2 charter
  2026-11-09; V1-5207) `cmd/corvint` SHALL wire TSP-V0-608 through both planning tails,
  `planAffectedGraph` (measured plans) and the `--snapshot` tail, and a `cmd/corvint` test SHALL
  drive `corvint affected --snapshot` over a Git fixture whose change adds a gating declaration,
  asserting the gated package and its dependents are selected and the plan names no
  `go:gated-root-locators-changed` entry, and SHALL drive `--path` over the same declaration,
  asserting the entry stays.
- **TSP-V0-004:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; the
  orchestrator's V1-3325 decision, 2026-10-30) The shell plugin SHALL treat a `source` or `.` of
  `$NAME/REST` or `${NAME}/REST` as a read of a runtime file outside the repository, and not as a
  dynamic source, only when REST is literal, non-empty and has no `..` segment; NAME occurs in the
  file exactly once as an assignment and otherwise only as `$NAME` or `${NAME...}` expansions other
  than `${NAME=...}` and `${NAME:=...}`; that assignment is a command of its own whose value is one
  `$(mktemp ...)` substitution with `-d` or `--directory`, no `-u` or `--dry-run`, and no list,
  pipeline, redirection or backquote inside; it precedes the source in the same block (one function
  body, brace group or conditional arm, never a subshell or command substitution), does not follow
  `&&`, `||`, `|` or `&` and does not precede `|` or `&`. Every command between them (in that
  block, or a substitution within it; a command of another block fails, and a function defined
  there is skipped) SHALL be on this allow-list, since a link, copy, move, mount, `cd` or write
  there could make the read a repository file: no backquote or process substitution, a redirection
  only to `/dev/null` or a file descriptor, no assignment or prefix other than `command -p`, and the
  command one of `:`, `true`, `false`, `echo`, `printf` without `-v`, `exit`, `return`, `hostname`
  without operands, `base64` with only decode options, a `tar` extraction of standard input
  (`-x`/`--extract`, `-C`/`--directory DIR`, `-f -`, option groups of `xvzjJpom`, no member), a
  `trap` in that block for EXIT, or for INT, TERM, HUP or QUIT with the handler `exit [N]`, or a
  call to a function defined exactly once, earlier, in that block, with a body of allow-listed
  commands and no call or nested block. The proof SHALL fail when the file defines a function
  named `mktemp`, `command`, `tar`, `base64`, `hostname` or an allow-listed builtin, runs `alias`,
  `hash` or `enable`, names TAPE or TAR_OPTIONS other than as an expansion, or runs a `source`,
  `.`, `load` or `eval` before the fresh source; and when the file names PATH other than as an
  expansion, `mktemp`, `tar`, `base64` and `hostname` SHALL each run as `command -p NAME`. Every
  other non-literal source SHALL stay `shell:dynamic-source`, an unguarded environment-named one
  included (AFP-V0-2953 in `docs/specs/affected-plan-selection-v0.md`, V1-4283). AFP-V0-3341 in
  that spec additionally admits the exact inline host-only realpath validator; it does not widen
  this fresh-directory rule.
- **TSP-V0-005:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; the
  orchestrator's option (c) decision, 2026-10-30) The project MAY declare, in
  `.corvint/shell-foreign-callers.json` (profile `corvint-shell-foreign-callers/0`), for a non-test
  shell script, every repository file that names it, split into sorted, unique, disjoint `callers`
  (files that run it) and `mentions` (files that only name it), with a non-empty reason. The shell
  plugin SHALL verify the declaration against the source universe: it holds only when every
  declared script is an observed single-file non-test shell unit and, for each script, the files
  other than the script among the shell sources, the planned languages' sources, Make files
  (`Makefile`, `makefile`, `GNUmakefile`, `*.mk`) and YAML files whose text contains the script's
  file name are exactly its callers and mentions, and every one of them is readable. A verified
  script SHALL carry its callers and SHALL NOT carry `shell:foreign-invocation-unmodelled`; each
  caller that is a test file of a unit SHALL add a test-user edge from the script to that unit, and
  each other owned caller SHALL make its unit a dependent of the script; a mention SHALL add no edge.
  A missing declaration SHALL change nothing; a present one that is unreadable, invalid or not
  exactly complete SHALL declare nothing and name `shell:foreign-callers-invalid`, so every script
  keeps the frontier. A plan with the declaration dirty SHALL name `shell:foreign-callers-changed`.
  The repository's declaration SHALL be checked by a test that fails on any tracked file naming a
  declared script, other than prose and data (`.md`, `.json`, `.tsv`), that is not listed.
  (V1-4989, 2026-11-08) The declaration is read with a 256 KiB bound; one over it is invalid, and
  the refusal SHALL name the declaration's path and the byte bound.
- **TSP-V0-006:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-2806)
  `corvint test` SHALL slice a Go package the plan selects by `DIRECT_SOURCE_CHANGE` to the test
  functions that can reach what changed, and otherwise SHALL keep it whole with a reason naming the
  missing proof. Slicing SHALL require that the package's own dirty paths are existing non-test `.go`
  files present at base, that none of its test files is dirty, that the plan of the other dirty
  paths does not select it (at most 16 such plans in one run, counting the plan of every candidate
  those paths select as well as every candidate it keeps; amended 2026-11-11, V1-5162: a change
  whose other paths select many candidates planned once per candidate without bound, 102 plans
  over 567 dirty paths in the selection baseline's `pr-41`, and a candidate past the bound stays
  whole naming it), that its directory holds no assembly, C or other
  non-Go source, that no file names `go:linkname` or imports `"C"`, and that every file parses. Each
  changed file with its receiver-less functions other than `init` removed SHALL equal base token for
  token, comments included; the changed names are the functions whose text differs, added or
  removed. No file of the package SHALL write a changed name other than as a call's callee or its
  own declaration; no variable initializer, `init` or `TestMain` SHALL reach a changed name; and no
  changed name SHALL reach a package variable, where a changed function's base body joins the
  closure beside its head body (state the change stopped touching still counts). Each changed
  function SHALL have, in head and base, no type parameters and only parameters and results of a
  predeclared basic value type the package does not redeclare (`bool`, `string`, `byte`, `rune`, the
  sized and unsized integer, float and complex types; not `uintptr`, not variadic), and its file no
  dot import. No declaration the changed functions reach, base bodies included, SHALL write other
  than to `_` or a plain identifier: an assignment, increment or range target through a pointer,
  selector or index, or a call of `copy`, `clear` or `delete`, keeps the package whole. Reach is the closure over top-level declarations by
  identifier, where a method is also reached by its receiver type's name and a selector qualified
  by an unshadowed import name is no use. Every test function of an external (`_test` package) file
  SHALL be kept, and each internal one whose closure holds a changed name. A package with every
  test kept SHALL stay whole; one with none SHALL run `-run ^$` (build and vet only). Dependents of
  the package SHALL stay whole. The base SHALL be read in the same two Git processes as STR-V0-072.
- **TSP-V0-961:** (experimental, refining TSP-V0-006, under the owner's standing lane auto-accept,
  2026-11-01; V1-3907) A TSP-V0-006 decision for a `cmd/corvint` change confined to a Core verb's
  own source (`affected.go`, `prove.go`, `ocm.go`, `frontier.go`) SHALL keep
  `TestCoreVerbsEmitTheFrozenProfiles`: the package stays whole, or the slice names that test, and
  it is never `-run ^$`. Evidence for V1-3907: `corvint affected` selects `cmd/corvint` for such a
  change (`DIRECT_SOURCE_CHANGE`, `core_freeze_test.go` among its test files), four committed
  repro changes ran the package whole under `corvint test --dry-run --manifest`, and a scan that
  changed each of the 510 receiver-less functions of the Core-verb files sliced none, so the
  reported miss came from a hand-picked `-run` list, not from selection. Failure mode guarded: a
  later relaxation of TSP-V0-006 that slices those files without the frozen test. Rollback: delete
  `TestTSPV0961CoreVerbChangeKeepsFrozenProfileTest`; no product code depends on it.
- **TSP-V0-007:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3050)
  `corvint-pr-tests --mode prior --evidence DIR` SHALL write `prior.json`
  (`corvint-pr-tests-prior/0`) from one completed run's output directories: the PR head, tested
  merge, tree and identity (shard count cleared) on which every directory agrees and which each
  observed, and the packages with a package-level `pass` event, no `fail` event and no slice in any
  directory. It SHALL refuse evidence with no or more than 64 directories, an execution error, a
  selection that recorded any fallback or drift reason (its tests may have run on a tree other than
  the one it names), an unreadable event or disagreeing directories. `--mode plan --prior FILE` SHALL write `rerun.json`
  (`corvint-pr-tests-rerun/0`) beside an unchanged `selection.json`: the packages of `go list ./...`
  at the tested merge M1 that the record does not list as passed, plus the selector's `run` set for
  the planner's `affected --base M0` at M1, where M0 is the record's tested merge. It SHALL instead
  name `./...` and a reason when the tool profile or the deciding plan's topology failed, the record
  is unreadable, malformed (including any data after its one JSON value, which a second decode must
  report as end of input) or carries an unknown field, its identity differs, M0 does not resolve to
  the recorded tree or its second parent is not the recorded head, that head is not an ancestor of
  the current head, M0..M1 changes a `.github` path, the planner or selector fails or gives no `run`
  verdict, the universe is unavailable, or the source drifts after planning.
- **TSP-V0-940:** (experimental, under the owner's standing lane auto-accept, 2026-10-31; V1-3346;
  refines TSP-V0-003 and STR-V0-061) `internal/gateselect` SHALL read the same
  `.corvint/gated-root-locators.json` from the checkout it indexes, with the same validity rules
  (closed object, profile, at most 64 KiB and 64 packages, each package an indexed package whose
  non-test code locates the root and whose non-test sources carry the gate as a Go string
  literal, the gate a clean absolute path other than `/`, the reason non-empty printable text of
  at most 512 bytes). A valid declaration SHALL stop each declared package's rule (d) reach: the
  package keeps its own `unresolved` reason, and its dependents are no longer `unresolved` for
  depending on it, so the selector and the planner agree on which units every dirty path selects,
  a nested-module change included. An absent or invalid declaration SHALL declare nothing (the
  wider selection). A plan that names `go:gated-root-locators-invalid` or
  `go:gated-root-locators-changed` SHALL make the selection `FALLBACK`, as the module-level
  frontiers do. Amended by TSP-V0-608 (lane affprec2, 2026-11-09): the qualified proof's own graph
  closes a dirty declaration by the planner's immutable-base comparison; the module-level fallback
  for a plan that names the frontier is unchanged.

- **TSP-V0-665:** (experimental, amending TSP-V0-005, under the owner's standing lane auto-accept,
  2026-10-11; V1-4178) The completeness scan SHALL also cover the caller candidates under each
  `HiddenRoots` directory (`.github`), so a workflow that runs a declared script must be listed; such
  a file owns no unit and adds no edge. The repository test SHALL apply the plugin's own candidate
  rule (`CallerCandidate`) to every tracked file, `.github` included, and SHALL run the plugin over
  the tracked files only, so an untracked scratch file cannot fail it; its check that a listed file
  still names the script is the plugin's, which counts a name a shell file builds (TSP-V0-960).

Retirement status: TSP-V0-666 is retired by source-removal B1 (owner, 2026-11-18).
The clause and trace row remain as history; the measurement tool is removed.

- **TSP-V0-666:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-4118)
  `tools/plan-delta` SHALL compare two `corvint affected --format json` receipts for one path list
  (the plan before a declaration edit and, through `--worktree --path`, the plan after it) and SHALL
  print the units removed, added and re-witnessed and the unknowns removed and added. It SHALL refuse
  receipts for different path lists or without a plan scope. It reads receipts only and decides nothing.
- **TSP-V0-960:** (experimental, amending TSP-V0-005, under the owner's standing lane auto-accept,
  2026-10-11; V1-3347) The shell plugin SHALL expand a command word or `bash`/`sh` operand that is
  computed (contains `$` or a backquote) through the file's own assignments, `${NAME-default}`,
  `${NAME:-default}`, `${NAME=default}` and `${NAME:=default}` defaults and `for NAME in` word lists,
  bounded to depth 4, 16 values a name and 64 values a word; any other expansion, a positional or
  special parameter, a command substitution and a name the file never sets is unknown. A word whose
  values the 64-value bound cuts short SHALL NOT drop them silently: its kept values stay edges and
  the unit SHALL set `UnboundedReads` to `shell:dynamic-source`, a non-test unit also `LocatesRoot`
  (NSA-V0-009), so a change to a dropped script still selects the tests that reach it. Each fully
  literal value SHALL be resolved as a literal target, adding an import edge when it names a source.
  A value whose file name is still unknown but whose text after its last unknown part ends in an
  owned shell suffix is a constructed script name: its non-test unit SHALL carry
  `shell:foreign-invocation-unmodelled` bearing on dependents, and the TSP-V0-005 completeness scan
  SHALL count the file as naming every declared script whose file name the pattern matches, so an
  unlisted constructor makes the declaration invalid. A declared script that itself constructs a
  script name SHALL keep the frontier while still carrying its callers. A value with no literal shell
  suffix is not a constructed script name.
- **TSP-V0-920:** (experimental, amending TSP-V0-005, under the owner's standing lane auto-accept,
  2026-10-11; V1-3913, V1-3899) The shell plugin SHALL export its completeness rule as
  `ForeignCallerFindings`, which returns each file on which the declaration and the tree disagree: a
  caller-candidate file that names a declared script's file name (a comment included) or builds a
  name it may be but is listed as neither caller nor mention, by file and first naming line, and a
  listed file that no longer names it. It is empty exactly when `foreignCallersComplete` holds. The
  repository declaration test SHALL use it, so it and the plugin share one caller rule (only
  caller-candidate files count; a `.txt` file does not) and a refusal names each offending file:line.
  Limit (mbrescue merge, 2026-11-06): the repository test does not call it yet. Its stale rule (a
  listed file must still name the script) disagrees with the `AZU-V0-004` declaration, which lists
  files that construct a path in a script's directory as callers or mentions without naming it
  (754 such findings on the merged tree); the test keeps origin/main's `AZU-V0-8901` loop and the
  plugin's own acceptance. Reconciling the two rules stays open under V1-3913 and V1-3899.
- **TSP-V0-861:** (experimental, amending TSP-V0-006, under the owner's standing lane auto-accept,
  2026-10-11; V1-3348) A package TSP-V0-006 would keep whole only because its own test files
  changed with its source SHALL instead be sliced when both proofs hold: TSP-V0-006's over its
  changed non-test files, with the head test files (changed ones included) in its reach graph, and
  STR-V0-063's over its changed test files (each exists and parses, none declares `init` or
  `TestMain`, initializes a variable with a call or has a blank or dot import, now or at base; no
  unchanged test file uses a name a changed one declares; the test files' imports together equal
  base's; the changed files declare at least one test function). The slice SHALL run the union of
  the tests TSP-V0-006 keeps and every test function of the changed test files. Either proof
  failing SHALL keep the package whole with that proof's reason; a union holding every test
  function of the package SHALL keep it whole naming that. The plan of the dirty paths outside the
  package's own source and test files SHALL still not select it, and the base reads SHALL stay in
  the same two Git processes (STR-V0-072). TSP-V0-006's `go:linkname` refusal SHALL be decided on
  the parsed comments: a file names it when one of its comments starts with `//go:linkname`, the
  only form the compiler honours, so a string literal or prose naming the directive (this
  slicer's own source does) no longer keeps its package whole.
- **TSP-V0-864:** (experimental, amending TSP-V0-006, under the owner's standing lane auto-accept,
  2026-10-11; V1-3348) A changed file whose residue (the file less its receiver-less functions
  other than `init`) differs from base SHALL still be sliced when, comments ignored, the head
  residue less each wholly new `const` or `type` declaration (none of whose names base declares)
  equals base's residue, and the files' directive comments are the same in source order, each
  paired with the declaration it binds (the package clause for a directive above it, else the
  innermost declaration or grouped spec that begins next, keyed by its keyword and names), so a
  `//go:embed` moved from one `var` to another keeps the package whole. A directive comment is one
  starting `//go:`, `//line ` or `/*line `, or a build constraint as `go/build/constraint`
  classifies it (`IsGoBuild`, `IsPlusBuild`), so `//+build ignore` without a space counts. The new names SHALL seed reach beside the changed
  functions; they are no function, so the value-use, signature and write proofs apply to the
  changed functions alone. A new name that a method's receiver names, a changed or removed
  declaration, a new import, `var`, method or `init`, and a changed package clause SHALL keep the
  package whole as before. An external test SHALL be kept only when a function changed or a name
  is new: a comment-only change is observed by no test, so it runs `-run ^$` (build and vet).
- **TSP-V0-941:** (experimental, amending TSP-V0-006 and TSP-V0-864, under the owner's standing
  lane auto-accept, 2026-10-11; V1-3507) Compiled positions are observable (`runtime.Caller`, panic
  traces), so `testSourceSlice` SHALL compare each changed file's code declarations by start line as
  well as text. A receiver-less function other than `init` whose text is unchanged but whose `func`
  keyword moved to another line SHALL seed reach as a changed function, and the slice reason SHALL
  name it as `(<names> moved to another line)`. When the start lines of the file's methods, `init`
  functions or `var` declarations, in file order, differ from base, the package SHALL stay whole,
  naming `<file> shifts the line of a method, init or var declaration`. `const` and `type`
  declarations carry no position into the binary and are not compared.
- **TSP-V0-942:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3349)
  A plan SHALL name, for each `LANGUAGE_FRONTIER` entry of `unknown`, what made it bear, as
  `plan.frontierBearers[]` objects `{detail, via, language?, unit?, witness?, dirtyPath?, count?}`.
  `via` is `PARTICIPATING_PLUGIN` (a plugin-level entry of an involved plugin), `REACHED_UNIT` (a
  reached unit's own entry, with the reaching witness kind and dirty path), `NARROWED_READER` (a
  narrowed reader unit's entry), `UNOWNED_DIRTY_PATH` (a plugin raised by a dirty path no plugin
  owns, with the first such path), `CROSS_LANGUAGE_ENTRY` (a terminal plugin's cross-language
  entry) or `OMITTED`. Entries are ordered by detail then source and deduplicated; at most
  `MaxFrontierBearerUnits` (16) unit sources are listed per detail, the rest counted in one
  `OMITTED` entry. Every listed detail SHALL be a frontier entry of the plan and every frontier
  entry SHALL have at least one bearer. `--format text` SHALL restate each bearer as one
  `bears <detail> <via> [language L] [unit U] [witness W] [dirty P] [count N]` line after the
  `unknown` lines. The list restates `unknown` and never changes selection, scope or verdict.
- **TSP-V0-943:** (experimental, amending TSP-V0-005, under the owner's standing lane auto-accept,
  2026-10-11; V1-3351) The foreign-caller completeness scan SHALL read each caller candidate at most
  once per graph build, by at most 8 concurrent readers on a disk source (serially on an FS source),
  holding at most one body per reader, and SHALL return the verdict of the serial pass: any
  unreadable candidate fails it. The candidate set is NOT narrowed to shell, Make and workflow files,
  because a Go or other foreign source that names a script is a caller the declaration must list;
  reuse across builds of one tree is the graph cache's (AFP-V0-391), not a second cache. Measured on
  this repository (WSL, GOMAXPROCS 8, warm page cache): 7,150 candidates, 62.5 MB, 152-158 ms
  serial before, 81-87 ms after.
- **TSP-V0-944:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3808)
  `corvint test --dry-run --pins` SHALL print, in place of the JSON plan, a
  `corvint-test: PINS manifest=<digest> names=N literals=N packages=N` header and, per selected Go
  unit, one `pins <unit> -run '^(A|B)$'` line naming its `Test`, `Fuzz` and `Example` functions
  that are pinned, then an `advisory:` line. A test is pinned when its body, or a top-level helper
  it reaches in its test files, names a top-level declaration whose text changed in a dirty
  non-test Go file of the same directory, selects such a name through an import of that directory,
  or holds a string literal that contains a changed literal or is contained in one of at most 256
  bytes. Changed literals are those whose count differs between the base and the head, excluding
  import paths, struct tags and literals shorter than 8 bytes, with fewer than four letters, or
  that are a bare word under 12 bytes. Over 256 changed files or 512 changed tokens no test is
  pinned and a `clipped:` line says why; at most 64 tests are named per unit, the rest counted.
  `--pins` SHALL be refused without `--dry-run` or with `--summary`. The report is advice: the
  plan, the manifest and the selection are unchanged, and the full selection remains the gate.
- **TSP-V0-945:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3798)
  A change to a Makefile recipe alone SHALL select every shell test that runs `make`, as an
  `UNBOUNDED_READER` (`shell:runs-toolchain`) of the dirty Makefile, or report the plan UNKNOWN with
  the reason; it SHALL NOT plan no test. The reported empty plan did not reproduce at
  6d4713fb8b5d: a recipe-only edit of the `batch-precheck` target selected 62 units, among them
  `shell:script/batch-precheck_test.sh` and `shell:script/lane-scripts_test.sh`.
- **TSP-V0-946:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3616)
  A gitignored file SHALL NOT enter the plan's dirty set or selection, in dirty mode or against a
  base, so a stray build product beside the sources neither selects nor widens a plan.
- **TSP-V0-947:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3587,
  V1-3763, V1-3788, V1-3616 b-e) The planner SHALL keep selecting a unit whose read set is unbounded
  (`UNBOUNDED_READER`: a `..` or `--show-toplevel` literal, `os.Getwd`, a shell test running a
  toolchain) for any dirty path, until that unit declares a read scope, because each such unit may
  read the changed file and dropping it could drop a test that pins the behavior. Measured at
  6d4713fb8b5d (WSL): one spec edit selects 71 `corvint affected` units (42 unbounded readers, 20
  path-literal readers, 7 dependency paths, 2 declared scopes) and 48 `corvint test` units, with a
  3,033-byte `--dry-run --summary` and a 15,343-byte JSON plan; a REQUIREMENTS.tsv edit selects 75
  units with 1 unknown; a Makefile recipe edit 62 units (39 unbounded readers) with 69 unknowns, all
  `LANGUAGE_FRONTIER` entries raised by the unowned Makefile; a `script/lane-guard.sh` edit 58 units
  with 18 unknowns. Narrowing proceeds per unit through declared read scopes (ASD read-scope
  declarations), each with a test that the declared reader stays selected for a path it reads;
  focused runs use `--dry-run --summary` and `--pins` (TSP-V0-944) meanwhile.
- **TSP-V0-785:** (experimental, amending TSP-V0-006, under the owner's standing lane auto-accept,
  2026-11-01; V1-4109) `testSourceSlice` SHALL parse each file of the sliced package at most once
  per process for the same path and bytes, keyed by the SHA-256 of both, and reuse that read-only
  parse (with its test functions) on a later call, so a scan that slices one package for many
  candidate changes parses each unchanged file once. A hit SHALL yield the slice a fresh parse
  yields; a changed byte SHALL miss. The cache SHALL hold at most 4096 files and empties when full.
- **TSP-V0-860:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-2892)
  `tools/selection-baseline` SHALL replay a corvint binary and a gate-affected-select binary over
  the fixed change set `benchmarks/selection-baseline/changes.json`
  (`corvint-selection-baseline-changes/0`): every lane change merged to `origin/main` (base its
  first parent) and every merged-branch commit whose pull-request CI run failed (base the newest
  first-parent ancestor on `main`), with the packages each failed run's shard annotations name. It
  SHALL check each head out detached and clean in a `--shared` clone, so the repository's index,
  worktrees and refs are not written, and record per change the plan scope, the dirty, selected,
  unknown and universe counts, the unknown kinds (a language frontier by its name without the
  site) and witness kinds, the selector verdict, whether `.github/` changed, the CI scope (`FULL`
  for a `.github/` change or a verdict other than `run` or `NOTHING`), the selected share of the
  Go packages and of the milliseconds in `.github/cishards/package-costs.json` (1 for `FULL`),
  and the Go packages `corvint test --dry-run` runs whole, sliced, and whole because their source
  and test files both changed. A failing package a `NARROW` or `NOTHING` change does not select
  SHALL be a miss with its cause; a failure naming no package SHALL be counted as unattributed,
  never as covered. The narrow count SHALL only be reported together with the miss count.
  `make selection-baseline-check` SHALL build both binaries from the tree under test, replay them
  and fail when fewer merged changes narrow than the file's `floor.narrowMerged` or any miss
  appears. It SHALL be one of `DOC_GATE_TARGETS`, so `make doc-gates` (the CI `doc-gates` job, which
  checks out full history) and `make batch-precheck` run it (owner ci-control-plane approval
  delegated to the orchestrator, 2026-10-31).
- **TSP-V0-7330:** (experimental, amending TSP-V0-860, under the owner's standing lane
  auto-accept, 2026-10-11) The baseline SHALL decide whether a change's `.github/` paths force
  `FULL` with the CI narrowing guard, never with a bare `.github/` prefix: it SHALL read
  `.github/forward-rows/github-guard.sh` once from the replaying checkout (the trusted copy, never a
  replayed head's), run it over each change's base and head in the clone, record `githubChange`
  false for its `0` and true with `githubInputs` the inputs it names for its `1`, and SHALL fail
  closed as a change, with an `unreadable:` input, for any other output or a guard that cannot run
  (AFP-V0-2720, AFP-V0-2721). The guard's bytes SHALL join the result-cache key, and a change to the
  guard SHALL make `selection-baseline-check` run. A change that touches only an unguarded
  `.github/` path (another workflow, a release gate) SHALL count as narrowed when its verdict is
  `run` or `NOTHING`, as CI narrows it.
- **TSP-V0-820:** (experimental, amending TSP-V0-005, under the owner's standing lane auto-accept,
  2026-11-01; V1-4062) A declared script's `reason` SHALL be at most 1024 bytes (was 512, which the
  `script/heavy.sh` entry reached with 24 callers and mentions). A refused declaration member SHALL
  name its cause, and a reason refusal its length and the limit
  (`script "S" reason has N bytes; want ..., at most 1024 bytes`). `shell.CheckForeignCallers`
  SHALL return that cause, or nil for an absent or readable declaration, so a caller that sees
  `shell:foreign-callers-invalid` (the repository completeness test) reports why rather than only
  that the plugin refused.

- **TSP-V0-950:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-2167)
  The project MAY declare, in `.corvint/shell-read-scopes.json` (profile
  `corvint-shell-read-scopes/0`, `{"profile", "tests": {TEST: {"reads", "reason"}}}`), for a shell
  test file, the repository paths it reads outside its own directory: `reads` is 1 to 256 sorted,
  unique AFP-V0-023 read-scope entries (a path, or a subtree with one trailing `/`), and `reason` a
  non-empty single-line statement of at most 512 bytes naming what the toolchain run reads. The
  shell plugin SHALL accept the declaration only when every declared test is an observed shell test
  unit whose only unbounded read is NSA-V0-011's `shell:runs-toolchain` and that reaches, through
  its `Imports`, `TestImports` and `Execs` transitively, no unit with unbounded reads or that locates
  the root (a test that sources a dynamic path, itself or through a literal helper, stays
  unbounded). An accepted test's unit SHALL then carry no `UnboundedReads` and
  SHALL be read-scoped to its entries, as an AFP-V0-023 Go package is: it is selected by a dirty path
  in its own directory or in a declared entry, and a literal it names outside them selects nothing.
  A missing declaration SHALL change nothing; a present one that is unreadable, oversized, invalid in
  any member, or names a test that is not such a unit SHALL declare nothing and name
  `shell:read-scopes-invalid`, so every toolchain test stays an unbounded reader. A plan with the
  declaration dirty SHALL name `shell:read-scopes-changed` and be `UNKNOWN`.
  `tools/test-read-scopes-check` SHALL keep checking Go packages only.
- **TSP-V0-951:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-2167)
  `script/check-sql-native-ratchets_test.sh` SHALL be declared under TSP-V0-950 with `Makefile`,
  `go.mod`, `go.sum`, `go.work` and the non-standard packages `go list -deps` gives for
  `./cmd/corvint-go-toolchain-receipt`, and SHALL leave the units of
  `.corvint/unbounded-readers.json`. A repository test SHALL fail when that package gains a
  dependency outside the declared reads or the plugin does not accept the declaration. For a
  `shell:runs-toolchain` unit that is neither declared nor recorded, `tools/unbounded-readers`
  SHALL still refuse with exit 1 and its line SHALL name `.corvint/shell-read-scopes.json` as the
  bounded route before the `units` entry.
- **TSP-V0-900:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3763,
  V1-3587, V1-3788, V1-3616) This repository SHALL declare an AFP-V0-023 read scope in
  `.corvint/test-read-scopes.json` for each Go test package whose literals outside its directory
  name only temporary fixtures or a bounded toolchain input, and a TSP-V0-950 read scope in
  `.corvint/shell-read-scopes.json` for each `shell:runs-toolchain` script test whose toolchain reads
  a bounded set, and SHALL remove each declared unit from `.corvint/unbounded-readers.json`. A Go
  declaration SHALL hold under `tools/test-read-scopes-check` and under the `.github/testconfine`
  wrapper with every test of the package passing; a shell declaration SHALL pass in a copy of the
  tree holding only `script/` and its declared reads, or fail there exactly as in the full tree. A
  one-spec edit and a `docs/specs/REQUIREMENTS.tsv` edit SHALL then select none of the declared
  units, while a unit that reads every spec or the index stays selected. Measured from 6d4713fb8b5d
  to e00f422d3af1, `corvint affected` units fall from 71 to 44 (spec), 75 to 44 (index), 62 to 38
  (Makefile recipe; 69 unknowns before and after), 58 to 42 (`script/lane-guard.sh`), 59 to 43
  (`script/check-bash32.sh`), 60 to 36 (`docs/DOGFOOD.md`) and 20 to 18 (a new CEM under
  `.corvint/changes/`); for the spec edit `corvint test --dry-run` falls from 48 to 28 units, its
  stdout from 15,343 to 8,802 bytes and its `--summary` stdout from 3,033 to 1,859 bytes. Non-goals:
  row-level selection within `REQUIREMENTS.tsv` (every remaining reader parses the whole file);
  declaring a unit that opens `/` or `.git`, runs Git over the real checkout, launches a nested
  sandbox or walks the whole tree. Failure mode: a declared unit that gains a read outside its scope
  is missed until the scope is widened; the static checker and TSP-V0-901 catch literal drift, and a
  confined run catches runtime drift only when rerun. Rollback: restore the three declaration files
  from the base; the units are unbounded readers again.
- **TSP-V0-901:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3763,
  V1-3587, V1-3788) A repository test SHALL select each class of narrowed unit for a dirty path its
  declared scope names (a spec file, another package's fixture, a `.github` input, an integrations
  input, a capability tree, a Go package source, the Makefile, an extension file, a tool source and
  a dogfood document) and SHALL fail when the declaration drops that read. Rollback: delete the test
  with TSP-V0-900's declarations.
- **TSP-V0-902:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3763,
  V1-3788, V1-3616; amended 2026-11-09 by the owner's decision cutting the hosted surfaces, which removed `internal/console`, `internal/postmergehost`, `internal/postmergeworkflow`) The plans TSP-V0-900 leaves wide SHALL stay sound; they are recorded, not
  narrowed, and each still names its unknowns. The spec-edit plan's 19 unbounded readers cannot be
  read-scoped: units that open `/` (the dashboard walks, `internal/console`, `internal/lspstdio`,
  `internal/postmergehost`, `internal/postmergeworkflow`), run Git on the real checkout
  (`internal/analyzerhtmlcss`, `internal/analyzerpython`, `internal/doccorpus/selfcorpus`,
  `internal/companionrelease`, `conformance/release-artifact-v0`), launch a nested sandbox
  (`internal/liveverify/mutate`) or read the whole tree (`internal/tasks`, `internal/tasks/cli`,
  `internal/liveverify/affected/golang`), and five shell tests that source `script/heavy.sh`
  dynamically or run `make` or `git` on the real root; with the true spec readers
  (`internal/specindex`, `internal/lrfrepo`, `cmd/corvint`) the safe floor is above 20 units. A
  Makefile recipe edit keeps 68 `LANGUAGE_FRONTIER` entries and the `UNOWNED_DIRTY_PATH`, because
  the Makefile is an unowned driver input that runs `node --test`, `go` and scripts: 58 are
  TypeScript `runtime-flags-unresolved`, `e2e-runtime-dependency`, `executable-config-unresolved`,
  `dynamic-import` and `test-runner-unknown` entries that plugin declares path-open, `cfamily` reads
  a Makefile as a build input, and `dotnet`, `swift` and `ruby` declare no FrontierReach. A declared
  per-driver plugin list was rejected: it would drop 6 entries, leave the plan `UNKNOWN` and go stale
  silently when a recipe gains an invocation. `shell:script/dogfood-cache_test.sh` and
  `shell:script/batch-precheck_test.sh` are in every probe plan as `DEPENDENCY_PATH` because a
  non-test script that names the dirty path carries its TSP-V0-005 callers, which is sound;
  `.corvint/test-binary-consumers.json` names only `cmd/corvint-web-flows`, so no hub command widens
  a plan. Rollback: delete this record; no code depends on it.
- **TSP-V0-830:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3763,
  V1-3587, V1-3788, V1-3755; amending TSP-V0-902) The three `shell:runs-toolchain` script tests whose
  only toolchain is `make` over this repository's `Makefile`, `script/capability-catalog_test.sh`
  (a stub generator in a scratch directory), `script/repin_test.sh` (`make -n repin`) and
  `script/gate-receipt_test.sh` (`make -pq gate` and a logger-recipe `make -j8 gate`), SHALL be
  declared under TSP-V0-950 with the one read `Makefile` and SHALL leave
  `.corvint/unbounded-readers.json`. The `Makefile` includes no file and its only `$(shell ...)`
  call is `command -v nice`, so make reads nothing else of the tree; each test passes in a copy of
  the tree holding only `script/` and `Makefile`. A spec edit and a `REQUIREMENTS.tsv` edit SHALL
  then select none of the three, and a `Makefile` edit SHALL still select all three. Target,
  measured with `affected --path` at the lane head: 46 to 43 units for each of those two edits.
  `script/qualify-tasks-basic_test.sh` stays on the floor: `script/qualify-tasks-basic.sh` runs
  `git status` and `git rev-parse` over the real checkout. Failure mode: a recipe these tests run
  that gains a file read outside `script/` is missed until the declaration is widened; the
  scratch-tree run catches it when rerun. Rollback: drop the three entries from
  `.corvint/shell-read-scopes.json` and restore them in `.corvint/unbounded-readers.json`.
- **TSP-V0-831:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-4254;
  amending TSP-V0-950) A declared shell test that is not an observed `shell:runs-toolchain` test
  unit, or whose sourced, run or executed files reach an unbounded reader, SHALL declare nothing
  for that test alone: the other entries still read-scope their tests. The plugin SHALL name each
  such entry as the frontier entry `shell:read-scopes-invalid:TEST REASON`, where REASON is `is not
  an observed shell test`, `runs no toolchain` or `reaches UNIT, an unbounded reader` (the first
  such unit in id order). A declaration that does not parse, breaks the grammar or the limits
  still declares nothing and names the bare `shell:read-scopes-invalid`. `tools/unbounded-readers`
  (`make unbounded-readers-check`, a doc gate) SHALL exit 1 naming every such entry, so an entry
  that a merge invalidates is refused before it lands. Motivation: merging two lanes linked
  `script/dogfood-cache_test.sh` to dogfood wrappers that locate the repository root; the bare
  frontier dropped all ten scopes and named none. Rollback: restore the all-or-nothing loop in
  `applyShellReadScopes` and drop the check.
- **TSP-V0-710:** (experimental, amending TSP-V0-860, under the owner's standing lane auto-accept,
  2026-10-11; V1-3501) A change of `changes.json` MAY carry `recorded: {ciScope, verdict}`, the CI
  scope and selector verdict of the replay the floor was last measured on. `tools/selection-baseline`
  SHALL print, before the floor verdict, one line
  `selection-baseline: MOVED <id> ci <old> -> <new> (verdict <old> -> <new>[: <reason>])` for every
  change whose replayed CI scope or verdict differs from its record, the reason being the replayed
  selector's fallback or `NOTHING` reason, and SHALL print
  `selection-baseline: UNRECORDED <n> change(s) carry no recorded verdict` when any change lacks one.
  The floor and miss checks are unchanged. Refreshing the record (copying each result's `ciScope`
  and `verdict` from a `--out` file into `changes.json`) is part of moving the floor. Non-goals:
  failing on a move alone; recording per-package selections. Failure mode: a record left stale after
  a deliberate floor change makes every later replay print the same MOVED lines until it is
  refreshed. Rollback: drop `Moved` and its lines in `verdictLines`; the `recorded` members are then
  ignored, so remove them with it.
- **TSP-V0-908:** (experimental, amending TSP-V0-860, under the owner's standing lane auto-accept,
  2026-10-11; V1-3538) Before any replay, `tools/selection-baseline` SHALL refuse (exit 2) every
  change of `changes.json` whose base or head commit neither `origin/main` nor any other
  `refs/remotes/origin/` ref contains, with one line per commit naming the change id, the side and
  the commit. Adding an entry is a hand edit of `changes.json`, so this same check refuses a new
  failed-CI entry whose rewritten head origin no longer serves, locally as in CI. Intent: a local
  clone kept the objects of two rewritten pull-request heads, so `make doc-gates` passed locally and
  CI then failed with `unable to read tree`. Non-goals: fetching; checking tags. Failure modes: a
  stale local remote-tracking branch that origin has deleted still counts until
  `git fetch --prune origin`; a clone without origin refs refuses every entry. Rollback: drop
  `servedByOrigin` and its call in `main`.
- **TSP-V0-720:** (experimental, extending ACX-V0-854 to `corvint test`, under the owner's
  standing lane auto-accept, 2026-10-11; V1-3350) `corvint test --base` SHALL accept every `--base`
  shape `corvint affected --base` admits: a full commit id, an AFP-V0-230 prefix, or an ACX-V0-854
  revision such as `HEAD`, `HEAD^`, `HEAD~1` or `origin/main`. Both commands SHALL resolve the value
  once through the shared `resolveBaseArgument` to the full commit id, which the affected receipt's
  `range.base` and the test manifest's `base` record; the expression itself is never recorded. A
  value that names no commit SHALL be refused with exit 2 and the ACX-V0-854 full-id hint.
  Non-goals: ranges, `<rev>:<path>` and message searches. Failure mode: a moving ref resolves to
  whatever it names at that call, which is why the receipt records the id. Rollback: restore the
  full-id check in `parseTestOptions` and drop the `resolveBaseArgument` call in `runTest`.
- **TSP-V0-721:** (experimental, amending TSP-V0-002, under the owner's standing lane auto-accept,
  2026-10-11; V1-3355) The Go plugin SHALL treat each symlinked `.go` entry of a walked package
  directory as one of that package's files: the link path is a `Sources` (or, for a `_test.go`
  name, `Tests`) entry, the target's imports are the package's, and the package imports the
  package of the target's directory, so a change to the target, to what it imports or to the link
  itself selects the package and its dependents. A link whose target is not a regular `.go` file
  inside the root, lies in a directory the go tool ignores or lies outside the package's module
  SHALL add the unit frontier `go:symlinked-source-unattributed`, which bears wherever the unit is
  reached. TSP-V0-002's build-constraint behavior is unchanged. Non-goals: a directory holding
  only symlinked files (the walk lists no file there, so no unit exists); immutable tree sources,
  whose walk already refuses links. Failure mode: a target in a nested module's directory gets an
  edge under the linking module's path that no unit carries. Rollback: make `linkedSources`
  return nil, false, false, and the links are dropped again.
- **TSP-V0-722:** (experimental, amending AFP-V0-846, under the owner's standing lane auto-accept,
  2026-10-11; V1-3300) When the binary's build information names its main package and the root has
  no `go.work` and a `go.mod` without `replace`, `self-binary-stale` SHALL count only the changed
  paths the main package's build compiles: `go.mod`, `go.sum` and the non-test `.go` files of a
  directory the main package reaches through in-module imports, read from disk at the root with
  every build constraint admitted, so every platform's build is covered. A change only to another
  command or to a package nothing it builds imports SHALL leave the binary fresh. A truncated diff,
  an absent or file-less main package, a file that does not parse, more than 4096 directories or
  the expired deadline SHALL count every changed path, as before. Non-goals: tracking embedded
  files or packages reached only through `go:linkname`. Failure mode: the walk reads the import
  graph at HEAD, so a package the binary built from that HEAD no longer imports counts only through
  the importing file's own change, which is itself in the graph. Rollback: drop the
  `mainBuildDirectories` branch in `binaryStaleAgainst`.
- **TSP-V0-723:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-3780,
  V1-3825) When `tools/unbounded-readers` refuses an unrecorded unbounded reader, it SHALL print,
  for each such directory, the record file `.corvint/unbounded-readers.json` and the entry that
  records it: the directory inserted into `units` in ascending order and a `reasons` entry keyed by
  the directory that states the unbounded read and why `.corvint/test-read-scopes.json` cannot
  declare it. The existing import-chain lines are unchanged, and `docs/DOGFOOD.md` SHALL state that
  a new test package importing a recorded reader fails the check. Non-goals: writing the record or
  choosing the reason text. Failure mode: the printed shape drifts from the record's parser; the
  test pins the exact line. Rollback: remove the entry-shape `Fprintf` in the unrecorded loop.
- **TSP-V0-980:** (experimental, extending AFP-V0-161 to the AFP-V0-012 selector, under the owner's
  standing lane auto-accept, 2026-10-11; V1-4357) `internal/gateselect` SHALL NOT select a package
  on a rule (c) `reader` line for a dirty path when `.corvint/test-read-scopes.json` declares that
  package and its declaration does not bear on the path (`declaredBears`, which keeps AFP-V0-050's
  rule for a changed declaration). `.github/testconfine` confines a declared package's tests to its
  own subtree and its declared entries, so a path literal naming anything else cannot be read. An
  undeclared package is unchanged, and the `declared` lines still select a declared package whose
  scope holds the path. `packageBounds` (GL-V0-009) SHALL apply the same bound, so the bounds
  `tools/gate-ledger` hashes never name a path that cannot select the package. Non-goals: bounding rule (a), (b) or (d), or declaring more packages.
  Failure mode: a declared test reads outside its scope; testconfine fails it in CI rather than
  the change being missed silently. Rollback: make `boundedReaders` return its input.
- **TSP-V0-1061:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-4544)
  This repository SHALL retain the root-locator floor for `docs/build-log/`; it SHALL NOT
  exclude that directory through `.corvint/runtime-readers.json` or
  `.corvint/unbounded-reader-exclusions.json`. New dated records select literal, glob,
  enclosing and declared-scope readers as well as unbounded readers, including
  `internal/contextindex`: its self-corpus regression reads every tracked regular file
  within its source-size bound. The former exclusion was unsound and is withdrawn after
  independent review (2026-11-04). Other paths retain the existing conservative rules;
  no declaration grammar, confinement permission or generic documentation rule changes.
- **TSP-V0-1062:** (experimental, under the owner's standing lane auto-accept, 2026-10-11; V1-4544)
  A new indexed Go test file SHALL select its package without traversing its importers.
  Explicit declared consumers remain selected: a broad source-reading scope is real evidence,
  not an import edge. Each `DECLARED_READ_SCOPE` witness SHALL include optional `readScope`
  with `declaration` naming the Go or shell declaration and `entry` naming the matching scope
  entry, the implicit own-directory subtree, or the changed read-scope declaration itself.
  Full JSON, compact JSON and text SHALL retain that explanation. This additive witness
  changes no selection rule, including the conservative unindexed/deleted-file fallback.

### Stale-producer manifests and unresolved go targets (lane cinarrow, 2026-11-09)

Intent (V1-5011, V1-5028): a `corvint-test-manifest/0` carried no producer, so `script/heavy.sh
--plan` ran a selection a stale installed corvint computed, which can drop tests a change affects;
and `tools/test-read-scopes-check` recorded nothing for a go command whose target is a variable or
helper parameter, so a narrowed declaration could drift unseen. Both are selection-precision
holes: a test the selection should run goes unrun without a refusal or a finding.

- **TSP-V0-8131:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5011;
  refines ASD-V0-891 and ASD-V0-722, extends AFP-V0-846 to a manifest consumer) `script/heavy.sh
  --plan PATH` and a `HEAVY_SELECTION=PATH` admission SHALL refuse a manifest the current checkout
  cannot trust, before any unit is printed or admitted: `manifest-head` when `source.head` is not
  `git rev-parse HEAD` (the ASD-V0-722 wording `source.head H is not HEAD H2 (regenerate the
  manifest after this commit)` stays the first admission cause); `manifest-producer-missing` when
  the manifest names no `producer.commit` (STR-V0-8301: a corvint older than it, or a build without
  a Git stamp); `manifest-producer-unverified` when that commit is absent here, is not HEAD or an
  ancestor of HEAD, or git cannot compare it; `manifest-producer-stale` when it is an ancestor of
  HEAD from which a non-test Go source file, `go.mod` or `go.sum` differs (the AFP-V0-846 rule,
  narrowed to descendants, so a selection a pre-fix binary computed never runs). `--plan` prints
  `heavy.sh: REFUSE CODE WHY`, then `fix: ...` naming the rebuild (`go install ./cmd/corvint`, or
  `go run ./cmd/corvint`) and the regenerate command (`corvint test --base <origin/main sha>
  --dry-run --manifest PATH`), then the stdout marker `heavy.sh: REFUSED CODE (exit 2)`; an
  admission prints `heavy.sh: HEAVY_SELECTION=PATH not admitted: CODE: WHY` and the same `fix:`
  line before the ASD-V0-030 refusal. A manifest written at HEAD, or by a binary built from an
  ancestor of HEAD with no such difference, is accepted as before. Only git reads run; a manifest
  Perl cannot parse keeps the ASD-V0-891 refusal. Non-goals: judging uncommitted edits made after
  the manifest (as ASD-V0-891). Evidence: `make lane-scripts-test` group `policy` (TSP-V0-8131
  cases): a manifest without a producer, one from an unknown commit, one from an ancestor whose Go
  source differs and one planned for another HEAD each refuse `--plan` and admission with the code
  and the `fix:` line; one from HEAD and one from an ancestor that only changed a test file run.
  Proposed amendment (V1-5109, not accepted by the owner): a manifest is also refused,
  with the code `manifest-confirmed-miss`, when the committed selection policy records a confirmed Go
  miss the manifest does not state (`AZU-V0-10041`); besides Git reads, `tools/selection-miss stated`
  then runs when the working tree, HEAD or the base may hold a selection policy.
- **TSP-V0-8132:** (experimental under the owner's standing lane auto-accept (2026-10-11); V1-5028;
  refines ASD-V0-611 and ASD-V0-612) `tools/test-read-scopes-check` SHALL report, as a finding of
  the package and test file, a `go build`, `run`, `vet`, `test`, `install` or `list` target it
  cannot resolve because the argument is no literal at all (a variable, a helper parameter, a
  call), naming the argument's source text, unless the package declares a whole top-level tree with
  its reason (AFP-V0-3010) or `.corvint/test-read-scope-literals.json` records `go-target:EXPR` for
  the package with the reason the target is a temporary path outside the repository (an unused
  record is reported stale); before this change such a target recorded nothing and the check
  passed. A `go list` target written as a literal joined to a range over string literals expands as
  `go build` does (ASD-V0-611), and a `go list` whose only positional argument is unresolved is not
  taken for the package itself. `go run` takes only its first positional as a target, and `go test`
  none after a literal `-args`; the value of a `go list -f` is no target. Non-goals: resolving
  variables. Evidence: `TestTSPV08132UnresolvedGoTargetsAreFindings_TSPV08132` (the V1-5028
  probe, a whole-tree entry, a record, a stale record, a variable `go list`, a ranged `go list`,
  `go run` arguments, `-args`, a `-f` value); on this repository three temporary-path builds are
  recorded and the native-bridge candidate build spells its targets, so `make
  test-read-scopes-check` passes with the rule.

Rollback: remove `manifest_producer_check` from `script/heavy.sh` and the `unresolved` results and
`go-target:` admission from `tools/test-read-scopes-check`; the three records and the spelled
candidate targets can stay.

## Non-goals

Evaluating build constraints for a host or running non-host variants; scoping the frontier to the
dirty file's own constraint (a plain file in the directory can be what a variant calls, which
AFP-V0-580's review withdrew a narrower scoping over); selecting a dependent nested module's tests
(AFP-V0-582).

## Failure modes

For the gated-locator base comparison (TSP-V0-608), the base declaration is read for the wrong commit, or a package's entry changes
while its unit is renamed in the same change. Mitigations: the measured commit is the one every
other base comparison uses (`affectedMeasuredCommit`, a snapshot's pinned base); a changed
directory with no head unit keeps the plan `UNKNOWN`; an invalid declaration on either side keeps
it; and `TestGatedLocatorChangeSelection_TSP_V0_608` pins each refusal beside the bounded case.

(1) A non-host variant that calls code in another package can break when that package changes,
and the plan is now `BOUNDED`; a FULL run on the same host compiles the same host variant, so it
would not have caught it either; the cross-compiling checks (`make windows-vet`, the CI Windows vet
step) remain the evidence for that variant. (2) A dirty path in a constrained package's directory
or an ancestor still names the frontier, including a non-Go file, an added variant and a deleted one;
a root-level change (`README.md`) therefore keeps it for every constrained package it reaches.
Build configuration outside an ancestor (`.github/**`, which forces FULL in CI; a script under
`script/` that passes `-tags`) is not modelled; no repository script passes `-tags` today. (3) A plan
from an older planner, or a unit graph cached before this change, carries no `OWN_FILES` and bears
as before; the graph cache is bound to the program identity, so a new binary rebuilds it.
(4) TSP-V0-003: a gated package whose gate admits the checkout (an operator whose protected root
names this repository) runs its locating code in a dependent's test; the planner then misses the
read only if the dependent is not otherwise reached, the declared gate is unchanged and the
package's proof test still passes, which the test's call-order and constructor checks are there to
prevent. The proof is static over the package's own sources: a reflective or `unsafe` call path
it does not model is out of its reach. `internal/gateselect` (the CI PR tier and
tools/gate-ledger) reads the declaration since TSP-V0-940 and shares this failure mode.
(5) TSP-V0-004: the rule is static over one file's text. A sourced runtime file that rebinds NAME
is excluded by refusing any source after the first; an `eval` of computed text naming NAME, a
nameref (`declare -n`) or an indirect `${!x}` assignment it cannot see would let the read escape,
and only a textual occurrence of NAME in another form refuses. `mktemp -d` that fails leaves NAME
empty, so the read is of an absolute path, still outside the repository. The shadowing and PATH
checks see this file only: a function, alias or PATH inherited from the environment (an exported
bash function, say), a `source` the text places after the fresh one but that runs first at run
time, and another process writing into the new directory concurrently are out of the model; the
`command -p` form bypasses functions and a PATH override. The payload `tar` extracts is run-time
data, so a link inside it is the script's own, as before.
(6) TSP-V0-005: the scan is textual. A caller in another language that builds the script's file name from parts is
missed, so the declaration can verify while a caller is unlisted; a shell caller doing so with a
literal shell suffix fails the scan under TSP-V0-960, whose failure mode (12) names what it still
misses. The caller or mention split is
the project's own per-file claim: a file listed as a mention that does run the script loses its
edge, so its tests are not selected for a change to the script. A caller in a file outside the
candidate suffixes (a `.md` runbook an operator pastes from) is not a code path and is not
scanned. A declared script stays an unbounded reader when it is one, so its callers' tests are
selected on every plan; that is the declared price of the narrowing. Each graph build reads every
candidate file once more for the scan. Undeclared non-test shell scripts keep the frontier, so a
plan that reaches one still bears it.
(7) TSP-V0-006: reach is lexical over identifiers, so it over-approximates (any declaration of a
name is reached, a field shares a method's name) and never sees reflection, `unsafe` or a function
reached through an interface method of the same name declared elsewhere; a changed function is
never a value, so it cannot travel into another package or an interface. Its signature passes no
reference, and no write it reaches goes through a pointer, selector or index, so the state it can
change is its own locals or a package variable, which keeps the package whole; state of another
package or the process it changes by calling that package's functions (`os.Setenv`, a setter, an
`append` into a slice another package exposes) is out of the model, as files and the environment are. Like STR-V0-063, a skipped
test is assumed independent of the kept ones except through package variables, which a changed
function may not reach: a test that observes a changed function only through files, the
environment or another process it starts is missed. The slice keeps external tests whole because a
package they import may call the changed function. A package whose source and own test files both
changed was kept whole (44 of 57 such packages on 29 replayed commits) until TSP-V0-861.
(8) TSP-V0-007: a package's prior pass is reused only when the planner does not select it for
M0..M1, so a missed reader in that delta is missed as it is in the deciding plan; a test that passed
at M0 by chance (flaky, time or network dependent) is not rerun; a record is only as trustworthy as
the run that produced it, which executed PR code, so a run able to forge its own go.json could mark a
package passed; the FULL merge-queue run is the backstop for all three. Packages the prior run did
not execute, ran in slices, or skipped (no test files) are never reused.
(9) TSP-V0-860: the change set is as old as the repository (19 merged changes on 2026-10-31,
fewer than V1-2892's 50, because the 1.0 repository was minted on 2026-10-30); the failures are
package-level (a shard annotation names a failing package, not a test), so a narrowed selection
that keeps the package but slices the failing test away is not seen; a failed job whose annotations
name no package is unattributed; a failure that only a non-host variant or another workflow
(Release gates, `cross-vet`) shows is out of the set. The replay uses the tree under test's
planner on historical trees, so it measures today's selection of yesterday's changes, not what CI
ran then.
(10) TSP-V0-861: the union is sound only as far as each half is: a test of a changed test file runs
whatever it reaches, and a test of an unchanged file is skipped only when it neither reaches a
changed function (TSP-V0-006's lexical reach over the head test files) nor uses a name a changed
test file declares; a test file that is deleted, or a change to a test file of another package, is
outside both proofs and keeps the package whole through the other dirty paths' plan.
(11) TSP-V0-864: a new type or const is observed only by code that names it, which lexical reach
finds; a new type's method set could satisfy an interface, so any method on it keeps the package
whole. A comment is no input to the compiled program except a directive, which must match.
(12) TSP-V0-960: the expansion is static over one file. A value set in another file, the environment,
an argument or a command's output is unknown, so a computed name built only from those, or with no
literal shell suffix (`"$tool"` holding a script path from the environment), is still missed, as is a
construction in a Make, Go or YAML candidate; the frontier is then not named and the scan can verify
while such a caller is unlisted. The frontier bears on the constructing file's dependents, not on the
scripts it may run, so a change to the constructed callee does not select the caller's tests; failing
closed through `UnboundedReads`, as NSA-V0-009 does for a dynamic source, was rejected because it
would select those tests on every plan. A test file is a leaf and carries no frontier for what it
constructs. Unknown parts match any text, so a pattern can count a file as naming a script it never
runs, which can only invalidate the declaration, never verify it.
(13) TSP-V0-950: no wrapper confines a shell test to its declared reads, as `.github/testconfine` does a
Go package, so a declaration is the project's claim; a read the toolchain gains outside it (a new
dependency of a built package) is missed until the declaration is widened. TSP-V0-951's repository
test catches the ratchet test's one such drift, a new dependency of the receipt tool; any other
declared test needs its own check.

(14) TSP-V0-941: positions are compared per declaration start line. A line cannot move inside an
unchanged function without changing its text, so the start line suffices. Every edit that adds or
removes lines above a function therefore seeds it, so a mid-file insertion selects more tests than
before; that is the price of soundness. A position observed through another file is outside the
rule (a `//line` directive is already a compared directive).

(15) TSP-V0-942: a bearer list that drifts from `unknown` would mislead a reader about why a
plan is UNKNOWN. The unit test pins both directions (every bearer names an entry, every entry has a
bearer), so a new frontier source added without a bearer fails it.

(16) TSP-V0-943: the scan's cost is linear in the candidate bytes; a repository with far more
foreign source pays proportionally. Narrowing the candidates would drop a real caller, so the floor
is the full candidate set.

(17) TSP-V0-944: the pins are lexical, so a test that reaches a changed declaration through a
non-test helper, reflection or a computed string is not named; it is still selected by the plan,
which stays the gate. A large diff of shared strings names many tests, which only weakens the
advice.

(18) TSP-V0-947: spec-only, REQUIREMENTS.tsv and Makefile edits keep paying for every unbounded
reader until those units declare read scopes; the floor trades run time for never dropping a
pinning test.

## Open questions

These need an owner decision because no existing project-owned model bounds them; each frontier
stays as it was:

1. Resolved by TSP-V0-003 (the orchestrator chose option (a), 2026-10-30, rejecting unenforced
   read scopes for dependent-module keys and accepting AFP-V0-650's failure mode):
   `go:nested-module-frontier` bore on every plan because the `tools/local-authority` unit
   inherited root locating from `internal/authoritystore`. Its tests still run only in the job
   V1-3329 adds.
2. Resolved by TSP-V0-004 and TSP-V0-005 (the orchestrator chose option (c), 2026-10-30):
   `shell:foreign-invocation-unmodelled` bore on every plan through `script/heavy.sh`, an unbounded
   reader followed on every dirty path. Its callers, and those of the scripts that run it, are now a
   verified declaration. The frontier still bears through the undeclared non-test shell scripts
   that read a dirty path by a literal path (the `docs/specs/**` checkers and the CEM scripts under
   `script/`); declaring them would make many Go packages that only name them dependents.
3. Resolved by TSP-V0-861 (V1-3348): a package whose own test files changed with its source runs the
   union of the TSP-V0-006 and STR-V0-063 slices, each under its own proof.
4. TSP-V0-007 is not wired into CI: `.github/workflows/ci.yml` must keep each PR run's shard output
   directories, fetch the previous run's tested merge for the same PR, build the record with
   `--mode prior` and pass `--prior`, and the narrowing gate must decide from `rerun.json` (its
   superset check against the shadow selection unchanged, its `.github` refusal applied to
   M0..M1). Whether a record produced by a run of PR code may narrow a later run is an owner
   decision. Intersecting `rerun.json` with the base-relative `selection.json` is also sound under
   both proofs and would narrow further; it is not proposed here.

## Acceptance evidence and traceability

The tests below, failing on base `fd51f53a2`; the measured plans in build log
`docs/build-log/2026-10-30-v1-3160-frontier-scoping.md`.

| Requirement | Implementation | Evidence |
|---|---|---|
| TSP-V0-001 | `FrontierBearsOnOwnFiles` and `validFrontierBears` in `internal/liveverify/affected/unit.go`; `ownFilesBear` and its two call sites in `internal/liveverify/affected/select.go`; `observeDirectory` in `internal/liveverify/affected/golang/golang.go` | `TestBuildConstraintFrontierBearsOnOwnFiles_TSP_V0_001` (a dirty plain file, variant, absent variant or non-Go file in the directory, alone or with another path, and a root or ancestor file the package reads, bears and stays `UNKNOWN`; a dirty package the variant imports, a named data path and an unrelated package do not, the variant's tests stay selected, and the imported package's plan is `BOUNDED`), the narrowing, V1-0289 and V1-1818 cases in `internal/liveverify/affected/golang/golang_test.go` |
| TSP-V0-002 | `LinkedEntries` in `internal/liveverify/affected/source.go`; `observeDirectory` in `internal/liveverify/affected/golang/golang.go` | `TestBuildConstraintFrontierSymlinkedSource_TSP_V0_002` (a constrained package reached through an imported package, with a dirty symlink target outside its directory: the frontier bears and the plan is `UNKNOWN` with the link, and is not named without it) in `internal/liveverify/affected/golang/golang_test.go` |
| TSP-V0-003 | `readGatedLocators`, `applyGatedLocators` and `carriesLiteral` in `internal/liveverify/affected/golang/gatedlocators.go`; their call in `internal/liveverify/affected/golang/golang.go`; `gatedLocatorsChanged` in `internal/liveverify/affected/readers.go` and its call in `internal/liveverify/affected/select.go`; `.corvint/gated-root-locators.json` | `TestGatedRootLocators_TSP_V0_003` in `internal/liveverify/affected/golang/gatedlocators_test.go` (undeclared: the dependent is selected on an unrelated change; declared: it is not and the plan is `BOUNDED`, the locator's own tests stay selected and a change to the locator still selects it; a gate not carried, a package that is not a locator or not present, a relative gate, an unknown member and unparsed JSON each name the invalid frontier and keep it selected; a dirty declaration is `UNKNOWN`); `TestRootLocatorGated_TSP_V0_003` (removed) in `internal/authoritystore/gated_locator_test.go` |
| TSP-V0-004 | `freshDirectorySource`, `makesDirectory`, `onlyExpanded`, `onlyRead`, `freshShadowed`, `freshCheck.allowed`, `tarExtracts` and `trapAllowed` in `internal/liveverify/affected/shell/fresh.go`; block identity, separators, definition counts and function bodies in `parse` in `internal/liveverify/affected/shell/lex.go`; the `command -p` serve payload commands in `script/heavy.sh`; `plainAt` and the source case of `observe` in `internal/liveverify/affected/shell/shell.go` | `TestFreshTemporaryDirectorySourceIsBounded_TSP_V0_004` in `internal/liveverify/affected/shell/shell_test.go` (a heavy.sh-shaped `serve` is bounded; another value, a second assignment, a `for`, `read`, `local` or `unset` rebinding, `${w:=}`, a `local w=` declaration, another function, a subshell, an `if` arm, `&&`, a pipeline, an inner pipeline, a dynamic, `..` or empty rest, `mktemp` without `-d` or with `-u`, a prefix assignment, an `ENVFILE` source, a source between, a second fresh source, a source before the assignment and backquotes each stay dynamic; a PATH-setting `command -p` variant with a function defined between is bounded; an `ln`, `cp`, `mv`, `mount`, `cd`, write redirection, unlisted command, `env` or assignment prefix, tar member file, substituted or brace-group `ln`, `printf -v`, DEBUG or non-exit INT trap, a called function whose body links, is defined later, twice or with a nested block, a `mktemp`, `tar` or `command` function, an `alias`, `hash`, PATH or TAPE assignment, an unprefixed tar under PATH, and a `.` of another file before the assignment each stay dynamic; all but the `command` function and the unprefixed tar were bounded before this amendment) |
| TSP-V0-005 | `readForeignCallers`, `applyForeignCallers` and `foreignCallersComplete` in `internal/liveverify/affected/shell/callers.go` and their call in `internal/liveverify/affected/shell/shell.go`; `Unit.Callers` in `internal/liveverify/affected/unit.go`; `callerEdges` in `internal/liveverify/affected/graph.go`; `foreignCallersChanged` in `internal/liveverify/affected/readers.go`; `.corvint/shell-foreign-callers.json` | `TestForeignCallerDeclaration_TSP_V0_005` in `internal/liveverify/affected/shell/callers_test.go` (declared: the frontier is gone, the plan on an unrelated change is `BOUNDED` and selects the caller, test-file caller and upstream dependents' tests but not a mention's; undeclared keeps it bearing; an unlisted Go, shell, Make, Python or workflow caller or mention, a stale caller or mention, unsorted lists, a script that is no unit, an empty reason, a bad profile, an unknown member, unparsed JSON and a file both caller and mention each name the invalid frontier and keep it bearing; a dirty declaration is `UNKNOWN`); `TestRepositoryShellForeignCallersComplete_TSP_V0_005` in `internal/liveverify/affected/liverepo/shell_callers_repo_test.go`; `TestForeignCallerDeclarationBound_V14989` in `internal/liveverify/affected/shell/callers_test.go` (100 KiB accepted; one byte over the bound refused, naming path and bound); `TestBatchReplayDeclaredRuntimeReaders_V12941` frontier floor in `internal/liveverify/affected/liverepo/replay_v12941_test.go` |
| TSP-V0-820 | `maxForeignCallerReason`, the reason error in `readForeignCallers` and `CheckForeignCallers` in `internal/liveverify/affected/shell/callers.go`; its use in `TestRepositoryShellForeignCallersComplete_TSP_V0_005` | `TestForeignCallerReasonLimit_TSPV0820` in `internal/liveverify/affected/shell/callers_test.go` (a 1024-byte reason reads; a 1025-byte reason names its length and the limit; an absent declaration is nil) |
| TSP-V0-006 | `testSourceEligibles`, `testSourceEligible`, `testSourceSlice`, `testSourcePlainFunctions`, `testSourceValueUse`, `testSourceQualifiers`, `testSourceDeclOf`, `testSourceReferenceSignature` and `testSourceWrite` in `cmd/corvint/test_source_slices.go`; their call and the shared base read in `testGoSlices` in `cmd/corvint/test_slices.go`; the TSP-V0-006 verdict line in `testVerdict` in `cmd/corvint/test.go` | `TestTSPV0006DryRunSlicesSourceChanges` in `cmd/corvint/test_source_slices_tspv0006_unix_test.go` (a called function, a doc comment, a function a method calls and an added function slice to the reaching and external tests; a function no test reaches builds only; every test reaching, an own test file, a value use, a package variable reached, initialization reaching, a method, an import, a variable, a comment outside functions, a dependency also changed, a new file, an assembly file, `go:linkname` and cgo stay whole, and so do a function that stopped reaching a package variable, a pointer parameter, a write through another package's variable in the head or only in the base body, a function reaching such a write, and a dot import; the importer stays whole); `TestTSPV0006PlainFunctionsAndQualifiers` and `TestTSPV0006ReferenceSignatureAndWrites` (basic-only signatures; pointer, slice, map, channel, function, interface, named, struct, array, variadic, `uintptr`, pointer-result, generic and redeclared-basic signatures and writes through a selector, pointer, index or range target or by `copy`, `delete` or `clear` are named) in `cmd/corvint/test_source_slices_tspv0006_test.go`; `TestSTRV0072SliceWalksDoNotGrowWithPackages` (two Git processes with a source change present); `TestTSPV0006SourceSlicingPlansAtMostSixteen` in `cmd/corvint/test_source_slices_bound_unix_test.go` (21 candidates that the other paths select make at most 16 plans and every package stays whole; it failed with 21 plans before the 2026-11-11 amendment); the mutation check in `docs/build-log/2026-10-30-v1-2806-source-slices.md`; the plan-bound measurement in `docs/build-log/2026-11-11-selection-baseline-profile.md` |
| TSP-V0-961 | `testSourceSlice` in `cmd/corvint/test_source_slices.go` over the Core-verb files of `cmd/corvint` | `TestTSPV0961CoreVerbChangeKeepsFrozenProfileTest` in `cmd/corvint/core_freeze_selection_test.go` (a body change to the first basic-signature function of `affected.go`, `prove.go`, `ocm.go` and `frontier.go` keeps the package whole or keeps `TestCoreVerbsEmitTheFrozenProfiles`, never `^$`) |
| TSP-V0-980 | `boundedReaders` and its calls in `selectPackagesFrom` and `packageBounds` (`internal/gateselect/select.go`) | `TestSelectBoundsDeclaredPathReaders` in `internal/gateselect/readscopes_test.go` (a declared package naming `notes/` is no reader of `notes/x.md` outside its `docs/` scope while an undeclared one naming the same path is; `docs/a.md` still selects it; the `packageBounds` lines agree) |
| TSP-V0-007 | `readPrior`, `rerun`, `buildPrior` and `readPriorEvents` in `tools/corvint-pr-tests/rerun.go`; `selectSince` and the `--prior` branch of `planOnly` in `tools/corvint-pr-tests/main.go` | `TestTSPV0007RerunReusesPriorPasses` in `tools/corvint-pr-tests/rerun_tspv0007_test.go` (the fixed package alone reruns while the base-relative selection keeps both; nothing passed, everything passed and one passed; a missing, malformed, unknown-field, other-schema or invalid-package record, another identity, tree, unresolvable merge or head, a rewritten head, a planner failure, a non-`run` verdict, an unavailable tool profile, a refused plan and a `.github` delta each run `./...`; a record followed by a stray `}` or a second value is malformed); `TestTSPV0007PriorRecordFromRunEvidence` (only whole-package passes no directory contradicts; no directories, another merge, an unobserved merge, another identity, a source-drift or planner-drift fallback reason, an execution error, an unreadable or missing event stream each refuse); the replay in `docs/build-log/2026-10-30-v1-3050-pr-rerun-reuse.md` |
| TSP-V0-861 | `tests` of `testSourceCandidate`, `testSourceEligible`, `testSourceOwnPaths` and the TSP-V0-861 union in `testSourceSlice` in `cmd/corvint/test_source_slices.go` | `TestTSPV0861DryRunSlicesSourceAndTestChanges` in `cmd/corvint/test_source_slices_tspv0861_unix_test.go` (a new internal test file, an edited external test file and a new test of a function no test reached slice to the union; every test kept, a `TestMain`, an `init`, a new import, a failing source proof and a test file with no test function stay whole; a string literal and a prose comment naming the directive slice, and a `//go:linkname` comment stays whole); the "its test file changed too" case of `TestTSPV0006DryRunSlicesSourceChanges`; the replay in build log `docs/build-log/2026-10-31-ci-select-w1.md` |
| TSP-V0-864 | `testSourceAdditive` and the `added`, `additive` and `seeds` handling in `testSourceSlice` in `cmd/corvint/test_source_slices.go` | `TestTSPV0864DryRunSlicesAdditiveDeclarations` in `cmd/corvint/test_source_slices_tspv0861_unix_test.go` (a file comment, a new const no test names, a new const a changed function uses, and a new type with its new test slice; a new var, import, method on a new type, directive, `//+build ignore` without a space, swapped `//go:embed` bindings and a changed declaration stay whole); the "a comment outside functions" case of `TestTSPV0006DryRunSlicesSourceChanges`; the replay in build log `docs/build-log/2026-10-31-ci-select-w1.md` |
| TSP-V0-941 | `testSourceCodeLines` and the `moved` handling in `testSourceSlice` in `cmd/corvint/test_source_slices.go` | `TestTSPV0941DryRunSeedsMovedDeclarations` in `cmd/corvint/test_source_slices_tspv0941_unix_test.go` (a const inserted above a `runtime.Caller` function and a body edit adding lines above it keep the fixture's line-asserting test; an edit below leaves it unmoved and unselected; a shifted `var` keeps the package whole); the line-preserving edits of the "a comment outside functions" and linkname-prose cases |
| TSP-V0-942 | `FrontierBearer`, `frontierBearerList` and the bearer records in `frontierUnknowns` in `internal/liveverify/affected/select.go`; the compact copy in `cmd/corvint/affected_compact.go`; the `bears` lines in `cmd/corvint/affected_text.go` | `TestFrontierBearersNameTheSource_TSP_V0_942` in `internal/liveverify/affected/frontier_bearers_test.go` (clean plan has none; bearers and frontier entries match both ways; reached, participating, unowned and omitted sources; the 16-unit cap); `TestAffectedTextNamesFrontierBearers_TSP_V0_942` in `cmd/corvint/affected_bearers_test.go` |
| TSP-V0-943 | `foreignCallersComplete` and `foreignCallerWorkers` in `internal/liveverify/affected/shell/callers.go` | `TestForeignCallersScanVerdict_TSP_V0_943` in `internal/liveverify/affected/shell/callers_scan_test.go` (disk and FS sources agree: complete, an unlisted late candidate, an unreadable listed candidate; run under `-race`); `TestForeignCallerDeclaration_TSP_V0_005` unchanged |
| TSP-V0-944 | `testChangedTokens`, `testPins` and `testPinsReport` in `cmd/corvint/test_pins.go`; the `--pins` flag in `cmd/corvint/test.go`; the focused-run note in `docs/LANE-ORCHESTRATION.md` | `TestTSPV0944DryRunPinsNamesPinnedTests` in `cmd/corvint/test_pins_tspv0944_unix_test.go` (a direct reference, a helper reference and a cross-package literal are pinned; unrelated tests are not; both refusals) |
| TSP-V0-945 | the shell plugin's `shell:runs-toolchain` unbounded-reader witness in `internal/liveverify/affected/shell` | `TestAffectedMakefileRecipeOnlySelectsScriptTest_TSP_V0_945` in `cmd/corvint/affected_makefile_recipe_unix_test.go` |
| TSP-V0-946 | the gitignore-aware source walk and dirty set in `internal/liveverify/affected` | `TestAffectedIgnoresGitignoredBuildProducts_TSP_V0_946` in `cmd/corvint/affected_makefile_recipe_unix_test.go` (dirty and `--base` modes; fails when the ignore rule is removed) |
| TSP-V0-947 | the `UNBOUNDED_READER` witness in `internal/liveverify/affected/select.go` | measured counts in the requirement and `docs/build-log/2026-11-01-aff-w16.md`; `TestAffectedMakefileRecipeOnlySelectsScriptTest_TSP_V0_945` pins one unbounded reader |
| TSP-V0-785 | `testSourceParse`, `testSourceParsed` and `testSourceParsedCache` in `cmd/corvint/test_source_slices.go` | `TestTSPV0785ParsedFilesAreReusedAndEqual` in `cmd/corvint/test_source_slices_tspv0785_test.go` (a cold slice, a warm slice and a slice after the cache is emptied are equal and the warm one adds no entry; one changed byte adds one entry); the before/after in build log `docs/build-log/2026-11-01-tsf-w33.md` |
| TSP-V0-860 | `replay`, `measure`, `CIScope`, `checkFailures`, `Summarize` and `Failures` in `tools/selection-baseline/main.go`; `benchmarks/selection-baseline/changes.json`; the `selection-baseline-check` target in `Makefile` | `TestSelectionBaselineGateFailsOnFloorOrMiss_V12892`, `TestSelectionBaselineUnknownKindsAndManifest_V12892` and `TestSelectionBaselineChangeSetIsValid_V12892` in `tools/selection-baseline/main_test.go`; the replays in `benchmarks/results/v2892-selection-baseline-*.json` and build log `docs/build-log/2026-10-31-ci-select-w1.md` |
| TSP-V0-7330 | `githubGuard`, `guardPath` and the guard read in `replay` in `tools/selection-baseline/main.go`; the `guard` stamp line in `cache.go`; `guardPath` in the explicit inputs of `inputs.go` | `TestTSPV07330GuardDecidesTheGithubScope_TSPV07330`, `TestTSPV07330RealGuardNarrowsAnUnguardedWorkflow_TSPV07330` and `TestTSPV07330MissingGuardKeepsTheReport_TSPV07330` (an absent guard still reports each change as unreadable) in `tools/selection-baseline/guard_test.go`; the `github-guard.sh` case of `TestBaselineInputDecisionASDV0944`; the replay in build log `docs/build-log/2026-11-09-selbase-guard.md` (pr-4 and pr-6 FULL to NARROW) |
| TSP-V0-8131 | `manifest_producer_check` in `script/heavy.sh`, called by `manifest_admits` and `print_plan` | `make lane-scripts-test` group `policy`, TSP-V0-8131 cases: missing, unknown, stale and another-HEAD manifests refuse `--plan` and admission with the code and `fix:` line; HEAD and a test-only ancestor run |
| TSP-V0-8132 | `goBuildTargets` and `goListTargets` (`unresolved`) and the `goTargetRecord` admission in `checkFile` of `tools/test-read-scopes-check/main.go` | `TestTSPV08132UnresolvedGoTargetsAreFindings_TSPV08132`; `make test-read-scopes-check` on this repository (three `go-target:` records, the spelled native-bridge candidates) |
| TSP-V0-710 | `Moved`, `change.Recorded` and the `replay` call in `tools/selection-baseline/main.go`; the `recorded` member of every change in `benchmarks/selection-baseline/changes.json` | `TestSelectionBaselineNamesMovedVerdicts_V13501` (one recorded change flips each way and one carries no record; a move alone leaves the floor check passing) and the recorded-verdict check of `TestSelectionBaselineChangeSetIsValid_V12892` in `tools/selection-baseline/main_test.go`; the records come from the base replay at 12/19 narrowed, 0 misses (build log 2026-11-01-sel-w10) |
| TSP-V0-720 | `validBaseArgument` and `resolveBaseArgument` in `cmd/corvint/affected_abbrev_base.go`; their calls in `parseTestOptions` and `runTest` (`cmd/corvint/test.go`) and in `resolveAffectedAbbrevBase` | `TestTSPV0720BaseRevisionExpressionResolves` in `cmd/corvint/affected_abbrev_base_test.go` (`HEAD`, `HEAD^`, `HEAD~1`, a branch, `branch^{commit}` and `@` resolve and the affected receipt records the full id; an unknown ref, an out-of-range ancestor, a range, a leading `-`, a path and whitespace are refused; all-hex values are not revisions; `test --base HEAD~1 --dry-run` records the full id in its manifest and `test --base HEAD~9` exits 2); `TestACXV0854RevisionBase`, `TestAFPV0230AbbreviatedBaseAndTrailingRoot` and `TestAFPV0232AmbiguousAbbreviatedBase` unchanged |
| TSP-V0-721 | `LinkTarget` in `internal/liveverify/affected/source.go`; `linkedSources`, `linkedImportPath`, `inModule` and their use in `observeDirectory` in `internal/liveverify/affected/golang/golang.go`; `FrontierSymlinkedSource` | `TestSymlinkedGoSourceIsAttributedToItsPackage_TSP_V0_721` in `internal/liveverify/affected/golang/golang_test.go` (the source and test links are the package's, it imports the target's package and the target's import, the link is owned by the package, and a dirty target, target import or link selects the package and its dependent but not an unrelated package, `BOUNDED`; without the link the target does not reach it; a link outside the root, dangling, to a non-Go file or into `testdata` names the frontier where the package is reached and not elsewhere); `TestBuildConstraintFrontierSymlinkedSource_TSP_V0_002` unchanged |
| TSP-V0-722 | `mainBuildDirectories`, `moduleDirectory`, `inMainBuild` and their call in `binaryStaleAgainst` in `cmd/corvint/self_binary.go` | `TestSelfBinaryStaleCountsOnlyTheMainBuildGraph` in `cmd/corvint/self_binary_test.go` (a change to another command, an unimported package and the root package is fresh; an absent or unknown main package and a `go.work` count every path; a constrained reached package, the main package and `go.mod` are stale and named); `TestSelfBinaryStaleComparesStampedCommitWithHEAD` and `TestSelfBinaryStaleIsReportedByAffectedAndTest` unchanged |
| TSP-V0-723 | the entry-shape line in the unrecorded loop of `run` in `tools/unbounded-readers/main.go`; the unbounded-readers paragraph under §3 of `docs/DOGFOOD.md` | `TestUnrecordedRefusalNamesTheEntryShape` in `tools/unbounded-readers/main_test.go` (an unrecorded reader reached through an import is refused with the exact entry-shape line and its import chain) |
| TSP-V0-960 | `variableValues`, `expand`, `braced`, `named` and `constructed` in `internal/liveverify/affected/shell/computed.go`; the computed command and interpreter cases of `observe` and the `built` map in `internal/liveverify/affected/shell/shell.go`; the `built` argument of `applyForeignCallers` and `foreignCallersComplete` in `internal/liveverify/affected/shell/callers.go` | `TestComputedInvocation_TSP_V0_960` and `TestComputedInvocationValueBoundIsUnbounded_TSP_V0_960` (81 values from two nine-word loops make the test an unbounded reader with its 64 kept edges; 64 values stay bounded) in `internal/liveverify/affected/shell/computed_test.go` (a literal `${NAME-default}` value is an import edge with no frontier; a constructed `"$here/$name.sh"` keeps the frontier of a non-test caller, bearing on dependents, and not of a test; a declared script that constructs a name keeps the frontier; an unlisted literal-parts, pattern or interpreter-operand constructor makes the declaration invalid; a listed one and a pattern naming another script keep it declared) |
| TSP-V0-665 | the `HiddenRoots` candidates of `foreignCallersComplete` and `CallerCandidate` in `internal/liveverify/affected/shell/callers.go`; `.corvint/shell-foreign-callers.json` (the release-gates workflow caller) | the hidden, unlisted hidden and stale hidden workflow cases of `TestForeignCallerDeclaration_TSP_V0_005`; `TestRepositoryShellForeignCallersComplete_TSP_V0_005` (the workflow line removed fails both the literal check and the plugin; an untracked script naming a declared script passes) |
| TSP-V0-666 | `delta` and `run` in `tools/plan-delta/main.go` (removed under RMV-V1-007) | (untested: retired by source-removal B1; tool and its tests removed) `TestPlanDeltaNamesNarrowedUnits_TSP_V0_666` (removed) (narrowed, re-witnessed and unknown changes; refusals for a different path list, a missing scope and bad input); a live replay where one read-scope declaration removed `internal/analyzerhtmlcss` (63 to 62 selected) |
| TSP-V0-920 | `ForeignCallerFindings`, `ForeignCallerFinding.String` and `builtNames` in `internal/liveverify/affected/shell/callers_findings.go`; their use in `internal/liveverify/affected/liverepo/shell_callers_repo_test.go` | `TestForeignCallerFindingsMatchThePlugin_TSP_V0_920` in `internal/liveverify/affected/shell/callers_findings_test.go` (a built-name caller counts, a `.txt` file does not and listed is stale, a Go comment is reported at line 3 of the fixture file `lane/lane.go`, and findings are empty exactly when the plugin accepts); `TestRepositoryShellForeignCallersComplete_TSP_V0_005` |
| TSP-V0-950 | `readShellReadScopes` and `applyShellReadScopes` in `internal/liveverify/affected/shell/readscopes.go` and their call in `internal/liveverify/affected/shell/shell.go`; `shellReadScopesChanged` in `internal/liveverify/affected/readers.go` and its call in `internal/liveverify/affected/select.go`; the `go:` filter in `tools/test-read-scopes-check/main.go` | `TestShellReadScopeDeclaration_TSP_V0_950` in `internal/liveverify/affected/shell/readscopes_test.go` (undeclared: the toolchain test is selected on an unrelated change; declared: it is not, the plan is `BOUNDED`, and a dirty declared entry or a file in its directory selects it; a test that also sources a dynamic path, one that sources a literal helper sourcing a dynamic path directly or two sources away, a non-toolchain test, a source script, an absent file, unsorted or empty reads, a `.git` entry, an empty or multi-line reason, a bad profile, an unknown member and unparsed JSON each name the invalid frontier and keep it unbounded; a dirty declaration is `UNKNOWN`) |
| TSP-V0-951 | `.corvint/shell-read-scopes.json`; `.corvint/unbounded-readers.json`; the `shell:runs-toolchain` line in `tools/unbounded-readers/main.go` | `TestRepositoryShellReadScopes_TSP_V0_951` and `TestListedDirectoriesKeepSpaces_TSP_V0_951` in `internal/liveverify/affected/liverepo/shell_readscopes_repo_test.go`; `TestRunsToolchainRefusalNamesTheUnitsEntry` in `tools/unbounded-readers/main_test.go` (an undeclared, unrecorded toolchain test still exits 1 and the line names the declaration) |
| TSP-V0-900 | `.corvint/test-read-scopes.json`, `.corvint/test-read-scope-literals.json`, `.corvint/shell-read-scopes.json` and `.corvint/unbounded-readers.json`, read by `ReadScoped` in `internal/liveverify/affected/readers.go` and `applyShellReadScopes` in `internal/liveverify/affected/shell/readscopes.go` | `TestDeclaredReadScopesNarrowSpecAndRequirementsPlans_TSP_V0_900` in `internal/liveverify/affected/liverepo/readscope_narrowing_repo_test.go` (fails with the base declarations: 30 narrowed units selected); `TestRepositoryShellReadScopes_TSP_V0_951`; `make test-read-scopes-check`; `make unbounded-readers-check`; confined runs and measured plans in build log `docs/build-log/2026-11-01-rsd-w17.md` |
| TSP-V0-901 | the same declarations | `TestDeclaredReadScopesKeepTrueReaders_TSP_V0_901` in `internal/liveverify/affected/liverepo/readscope_narrowing_repo_test.go` (fails when the `conformance/mcp-2026-07-28` spec read or the `internal/tasks/ticket` fixture read is dropped) |
| TSP-V0-902 | `driverInput`, `bearsOnUnowned` and `readsResolutionInput` in `internal/liveverify/affected/select.go` (unchanged) | the measured plans in build log `docs/build-log/2026-11-01-rsd-w17.md` |
| TSP-V0-830 | `.corvint/shell-read-scopes.json` and `.corvint/unbounded-readers.json` (the three Makefile-only entries) | `TestMakefileOnlyShellTestsAreReadScoped_TSP_V0_830` in `internal/liveverify/affected/liverepo/readscope_narrowing_repo_test.go`; `TestRepositoryShellReadScopes_TSP_V0_951`; the scratch-tree runs in build log `docs/build-log/2026-11-01-aff-w34.md` |
| TSP-V0-831 | `applyShellReadScopes` and `invalidEntry` in `internal/liveverify/affected/shell/readscopes.go`; the read-scope frontier refusal in `tools/unbounded-readers/main.go` | `TestShellReadScopeEntryInvalidAlone_TSP_V0_831` in `internal/liveverify/affected/shell/readscopes_test.go`; `TestInvalidShellReadScopeEntryRefused_TSP_V0_831` in `tools/unbounded-readers/main_test.go` |
| TSP-V0-608 | `GatedLocatorChanges`, `gatedLocatorSeeds`, `WitnessGatedLocatorChange` and `gatedLocatorsChanged` in `internal/liveverify/affected/readers.go`, the seed hook in `select.go`, `WithGatedLocatorChanges` in `graph.go`; `GatedLocatorChangesAt` in `internal/liveverify/affected/golang/gatedlocators_base.go` | `TestGatedLocatorChangeSelection_TSP_V0_608` (bounded edit selects the gated package and its importer and names no frontier; no comparison, an empty change, a removed package and an invalid head each keep the frontier) and `TestGatedLocatorChangesAt_TSP_V0_608` (Git fixture: added entry, unchanged, edited reason, invalid head, unreadable base) in `internal/liveverify/affected/golang/gatedlocators_base_test.go`; pr-14 replay in `docs/build-log/2026-11-09-affprec2.md` |
| TSP-V0-608 (selector) | `WithGatedLocatorChanges` beside `WithReadScopeBase` in `internal/gateselect/qualified.go` | `TestGatedLocatorChangeNarrowsTheProof_TSP_V0_608` in `internal/gateselect/gatedlocators_base_test.go` (bounded edit runs loc and dep, not other; measured from the revision runs; an unmeasurable revision keeps the frontier fallback; a planner-named frontier falls back at module level); single-change baseline replay of pr-14 in `docs/build-log/2026-11-09-affprec2.md` |
| TSP-V0-609 | the two `WithGatedLocatorChanges` calls in `cmd/corvint/affected.go` | `TestAffectedSnapshotBoundsGatedLocatorChange_TSP_V0_609` in `cmd/corvint/affected_gated_locators_test.go` (`--snapshot` selects the gated package and dependents with no changed frontier; `--path` keeps it) |
| TSP-V0-940 | `gatedLocators` and `applyGatedLocators` in `internal/gateselect/gatedlocators.go`, their call in `indexRepository` (`internal/gateselect/readers.go`); the two frontiers in `moduleLevelFrontiers` (`internal/gateselect/select.go`) | `TestGatedRootLocatorsMatchThePlanner_TSP_V0_940` in `internal/gateselect/gatedlocators_test.go`: with a nested module and a dependent of a gated locator, the selector's rule (d) equals the planner's `UnboundedReaders` undeclared (the dependent included) and declared (the locator alone), a nested-module change selects the same root-module units in both, an invalid declaration declares nothing, and a plan naming either frontier falls back. |
| TSP-V0-908 | `servedByOrigin` and its call in `main` (`tools/selection-baseline/main.go`) | `TestSelectionBaselineRefusesCommitsOriginDoesNotServe_TSPV0908` in `tools/selection-baseline/served_test.go` (a commit on origin/main and one only on an origin branch pass; a local-only head is refused naming its change id and no other) |
| TSP-V0-1061 | `.corvint/runtime-readers.json`, `.corvint/unbounded-reader-exclusions.json`; existing `unboundedDirty` in `internal/liveverify/affected/runtime_readers.go` | `TestNewBuildLogKeepsDeclaredReaders_TSPV01061` in `internal/liveverify/affected/liverepo/new_build_log_repo_test.go` requires `internal/contextindex` and its root-locator witness; `TestReferenceScannersMatchTheirRegexes` in `internal/contextindex/reference_scan_test.go` reads the tracked self corpus; rebuilt CLI replay recorded in `docs/build-log/2026-11-04-cx-affected-final-review-fixes.md` |
| TSP-V0-1062 | `scopedReadersOf`, `readScopeCause` in `internal/liveverify/affected/readers.go`; `compactAffectedSelections` and `renderAffectedText` in `cmd/corvint` | `TestNewTestKeepsNamedDeclaredConsumers_TSPV01062`; `TestReadScopeCausePairsDeclarationAndEntry_TSPV01062` in `internal/liveverify/affected/readscope_cause_test.go`; `TestDeclaredScopeExplanation_TSPV01062` in `cmd/corvint/affected_readscope_test.go` |

## Rollback

Remove `frontierBears = affected.FrontierBearsOnOwnFiles` in `observeDirectory`; the constant and
`ownFilesBear` are then inert. No stored state depends on the value. TSP-V0-002: drop the
`LinkedEntries` check in `observeDirectory` only together with TSP-V0-001. TSP-V0-003: delete
`.corvint/gated-root-locators.json` (a change that itself plans `UNKNOWN`); the package is then a
root locator again and its dependents are followed on every dirty path. TSP-V0-608/609: drop the
two `WithGatedLocatorChanges` calls in `cmd/corvint/affected.go`; every declaration edit then plans
`UNKNOWN` again and the selector falls back, as before; no stored state or wire member depends on
the `GATED_LOCATOR_CHANGE` witness, which then never appears. TSP-V0-004: make
`freshDirectorySource` return false; every such source is then dynamic again, as before.
TSP-V0-820: restore the 512-byte limit after shortening any longer reason. TSP-V0-005: delete `.corvint/shell-foreign-callers.json` (a change that itself plans `UNKNOWN`) or
make `applyForeignCallers` return at once; every script then carries the frontier again and the
`Callers` edges are empty. TSP-V0-006: in `testGoSlices`, stop collecting `sources` (leave every
`DIRECT_SOURCE_CHANGE` selection on the `reason` path); every such package then runs whole with its
original reason. No stored state depends on it. Its 2026-11-11 plan bound (V1-5162): pass
`len(eligible)` to `testSourceEligible` again, so only kept candidates count. TSP-V0-007: stop passing `--prior`; `rerun.json` is then
not written and only `selection.json` decides, as before. TSP-V0-860: delete the
`selection-baseline-check` target; no other target or stored state depends on it. TSP-V0-861: in
`testSourceEligible`, return the fallback again when a test file of the package is dirty. TSP-V0-864: make
`testSourceAdditive` return false; every residue change keeps the package whole again. TSP-V0-785: make
`testSourceParse` skip the cache lookup; every call then parses afresh, as before. TSP-V0-665: drop the `HiddenRoots` loop in
`foreignCallersComplete` and the workflow caller; `.github` is then unscanned again. TSP-V0-666: delete `tools/plan-delta`; nothing depends on it. TSP-V0-960: make
`constructed` return false and pass an empty `built` map; computed words are then ignored again.
No stored state depends on it. TSP-V0-950 and TSP-V0-951: delete `.corvint/shell-read-scopes.json` (a
change that itself plans `UNKNOWN`) and restore the ratchet test's `units` and `reasons` entries in
`.corvint/unbounded-readers.json`; every toolchain shell test is then an unbounded reader again.
TSP-V0-942: drop `Plan.FrontierBearers` and the `bears` text lines; `unknown` is unchanged, so
no consumer loses a verdict input. No stored state depends on it.
TSP-V0-943: restore the serial loop in `foreignCallersComplete`; the verdict is unchanged and only
the scan time returns. No stored state depends on it.
TSP-V0-944: drop `--pins` and `cmd/corvint/test_pins.go`; the plan never depended on it. No
stored state depends on it.
TSP-V0-945, TSP-V0-946 and TSP-V0-947 record existing behavior with tests; dropping them removes
only the tests and the record.
TSP-V0-941: drop the `testSourceCodeLines` comparison in `testSourceSlice`; moved functions are
then unseeded again (the V1-3507 miss returns). No stored state depends on it.
TSP-V0-980: make `boundedReaders` return its input. TSP-V0-720: restore the full-id check in `parseTestOptions` and drop the `resolveBaseArgument` call in `runTest`. TSP-V0-721: make `linkedSources` return nil, false, false. TSP-V0-722: drop the `mainBuildDirectories` branch in `binaryStaleAgainst`. TSP-V0-723: remove the entry-shape `Fprintf` in the unrecorded loop of `tools/unbounded-readers`.
TSP-V0-940: drop the `applyGatedLocators`
call in `indexRepository` and the two `moduleLevelFrontiers` entries; the selector then follows a
declared package's dependents on every dirty path again, as before.

### pk-affected boundaries and rollback

These refinements change diagnostics, ordering advice, output projection and test measurement only.
They grant no new narrowing authority. Missing or invalid evidence keeps the existing uncertainty.
Revert the corresponding implementation and requirement together to restore the prior behavior.
Qualification limits and explicit exclusions are retained in `docs/build-log/2026-11-04-pk-affected.md`.

V1-4544 rollback: keep the restored `docs/build-log/` root-locator floor; reinstating its
withdrawn exclusion would miss the self-corpus reader. Remove `Witness.ReadScope` and its
projections to restore unexplained scope fan-out; this affects no persisted repository or trace state.

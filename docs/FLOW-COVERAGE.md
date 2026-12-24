# Flow variation coverage

`corvint flows coverage` reports the complete declared documentation inventory against accepted
AFU variation matrices and retained original Playwright `/3` receipts. It does not execute tests,
accept generated intent, or discover runs that were never retained. The command runs in the
`corvint-docs` executable, which `corvint flows ...` forwards to (decision 0595).

```sh
corvint flows coverage --denominator coverage/denominator.json --receipts coverage/runs.json
corvint flows coverage --denominator coverage/denominator.json --receipts coverage/runs.json --offset 0 --limit 20
corvint flows coverage --denominator coverage/denominator.json --receipts coverage/runs.json --write-back /existing/parent/fresh-docs
corvint flows coverage --denominator coverage/denominator.json --receipts coverage/runs.json --check /existing/parent/fresh-docs
```

Both input paths are repository-relative committed files read at captured HEAD, or `--revision FULL_SHA`.
Exit0 means every row is PROVEN, API_PROVEN or validly EXCLUDED; exit1 means a gap or documentation
byte drift; exit2 means invalid/incomplete input or unsafe output. Paging never narrows the evaluated
inventory: every page carries global gap count, verdict, total and full-report digest. Default20,
maximum100 rows per page; reduce the limit if the300KiB page bound is exceeded.

The opt-in `corvint-mcp --tool-profile flows` adds read-only `corvint.flows.coverage` with
`denominator`, `receipts`, `offset`, `limit`. The default profile is unchanged. The same page request
returns the same compiler document as the CLI, inside the MCP evidence envelope. Write-back is CLI-only.

## Inputs and authority

`application-flow-coverage-denominator/1` has `source:{id,revision}` (the existing corpus repository
identity), `intents:{directory,revision}`, `documented_inventory:{kind,path,revision,sha256}`,
`flows:[{documented_id,intent_flow_ids}]` and `variations`.

Inventory kind `generation` strictly rederives a338 `generation.json`; `corpus` strictly Opens the
complete corpus and selects every typed flow subject. Kind `intents` uses the complete loaded AFU
intent set: path equals the intent directory and sha256 hashes deterministic JSON of the sorted
`[]FlowIntent` array (`flowcoverage.Encode(set.Flows)`), without a trailing newline. It does not
require a behavior adapter. Generation input retains256MiB and corpus128MiB ceilings.

Every documented ID occurs exactly once in `flows`; every loaded AFU flow is mapped; every accepted
variation occurs exactly once in `variations`. An empty mapping, empty matrix or proposed intent
stays a gap. Current committed and dirty inventory additions/changes cannot leave an old subset green.
Actor, preconditions, actions, facts and observable outcome records come from the accepted AFU source.
A variation entry is the first selected accepted navigation locator; an optional entry supplement
requires a valid locator and original human review anchor.

Each variation contains `intent_flow_id`, `variation_id`, optional `entry`, `citations`, `tests`
and optional `exclusion`. Citations have exactly `docs`, `claims`, `source_branches`, `legacy_tests`,
`downstream_flows`. Each category has `anchors`, `ids`, `unavailable`: evidence or an explicit missing
reason, never both. Claim IDs resolve through the selected corpus/generator; downstream IDs resolve
through the complete AFU set. Other categories use existing `doccorpus.Anchor` values. Span hashes
retain exact line-ending bytes. Cited source, test, configuration, build, documentation and acceptance
changes produce STALE; source declarations are never runtime witnesses.

An exact test has `file`, `full_title`, `project` (required; empty string is valid), `anchor` and
`assertions`. An asserting contract additionally has `mode` (`browser` for accepted ui, `api` for
accepted api), `outcomes` (accepted IDs), `controls` (different exact tests), `fixtures`, `page_objects`,
and an `acceptance` anchor with authority `source-document`, evidence_kind `review`. These anchors
are declared project-owned review references, not authenticated signatures or machine-understood
proof of the prose. All required outcomes need asserting tests; navigating links cannot satisfy them.

An exclusion is an immutable `{path,revision,sha256}` reference to a closed
`application-flow-coverage-exclusion/1` document: `flow_id`, `variation_id`, `matrix_sha256`
(deterministic JSON of the complete accepted FlowIntent), `source_revision`, `author`, `rationale`,
`generated:false`, `accepted:true`. Exact matrix/source bindings and freshness are mandatory.
A sign-off cannot turn a proposed/empty accepted matrix into green coverage.

Selection inventory (V1-5252). The `plan.e2e` selection of `corvint affected` does not read this
denominator: its E2E inventory is the `playwright-discovery/0` receipt that the flows declaration
`.corvint/flows.json` names, used only when it binds HEAD, the config bytes and the source digest of
the planned tree (AFU-V1-140 to AFU-V1-145, `docs/specs/application-flow-understanding-v1.md`). A
discovered test file no flow links is selected on every change and reported as unlinked; the
variation coverage here is where that gap is then closed with a reviewed link.

## Original receipt binding

`application-flow-coverage-runs/1` has `directory`, `revision`, and `runs`, listing every JSON file in
that committed directory. Keep the inventory outside that directory. Each run carries its immutable
`path`, `revision`, `sha256`, `kind` (`planned` or `manual`), `source_revision`, `test_revision`, exact
reporter-label-to-Git-path `paths` map, ordered `package_paths` labels (package and lock), `build_scope`,
`application_identity`, and declared `environment` values.

All reporter config inputs must be retained, including the provider-generated temporary override and
reporter source. Preserve override bytes from `receipt.external.configOverride` and the exact reporter
bytes; commit them and map their original absolute labels to those immutable paths. Never map by
basename or open a path taken from a receipt. Recompute package identity with original labels/order
and recompute the full served-build directory from immutable regular Git entries. Symlinks/gitlinks
cannot be admitted build entries. Dirty/untracked build additions also invalidate freshness.

PROVEN/API_PROVEN requires exact test identity, original canonical `/3` projections, one observed
attempt and one schedule start at retry0, **configured retries0**, qualified lifecycle/browser tuple,
unchanged test/config/package/build bytes and a passing subject. Its accepted negative control must
be observed failing with `assertion-or-test`, under the same source/test/build/app/config/package/
environment/browser binding group. A run with an expected failing control may have failed aggregate
execution. Infrastructure, cancellation, missing schedules and nonzero configured retry budgets cannot
prove coverage. Comparable byte-group retry/conflicting manual history is FLAKY. Source/test commit IDs and caller app labels remain provenance, but metadata-only commits or relabeling cannot reset identical-byte failure history. Subject/control proof pairing still requires matching declared app identity. Historical groups stay in the
report but do not permanently poison a separately requalified current group.

The bounded result proves byte binding and caller-declared application identity. `/3` does **not**
attest deployed lineage, observe a clean execution checkout, or localize the failing assertion. A
control result means only the accepted declared control was observed failing; its independent
adequacy remains unknown. Missing committed served-build binding stays MISSING_TEST. External server
cleanup remains caller-owned; only provider runner cleanup is observed. These results grant no ETS
exclusion authority and do not prove migration parity.

## Documentation and bounds

Write-back exclusively creates a fresh directory beneath nonsymlink parents. For generation input,
it retains all eight pages per flow and appends escaped E2E coverage to functional-overview.md. The
original manifest becomes `source-generation.json`; `coverage-manifest.json` binds actual changed
page hashes, original generation, denominator, receipt inventory and complete `coverage.json`.
Corpus/intents input writes one coverage page per documented flow. `--check` rederives and compares
all bytes read-only. Human files are never overwritten. Missing-test rows include a skeleton request
with entry/outcomes and revalidated fixture/page-object anchors, with missing discovery explicit.

Limits:512 documented flows,8,192 expanded rows,128 receipts of4MiB each and64MiB aggregate,
64MiB full report,300KiB page,320MiB output package. Generation retains256 flows/2,048 pages;
coverage allows four metadata files. Counts or bytes above limits refuse rather than truncate.

## Unlinked tests and the flow status report (experimental)

Two reports answer the owner's tracking question in both directions, on the CLI and through the
`flows` MCP profile (AFU-V1-150 to AFU-V1-165, proposals `flows-unlinked-tests-report` and
`flows-status-report` under `docs/specs/openspec/changes/`).

`corvint flows gaps --flows DIR --provider FILE` adds to `application-flow-gaps/1` the E2E tests
that belong to no variation. `FILE` is the repository-relative
`application-flow-selection-provider/1` document the e2e-safe selection reads; its `inventory` is
the E2E inventory and it must declare the same `flows` directory. Each inventory test that no
variation links with a non-inferred test link is listed under `unlinked_tests` with the code
`unlinked-test`, in test-key order, at most 1024 entries with `unlinked_total` and
`unlinked_truncated`. `inventory.state` says what the list was compared against: `absent` (no
`--provider`; nothing is claimed), `complete` (no discovery receipt declared, so completeness is
the provider author's attestation, or a receipt bound to `HEAD` that lists exactly the inventory),
`partial` (a `HEAD` receipt that differs from the inventory), `stale` (a receipt bound to another
revision, named in `bound_to`) or `unverified` (a declared receipt that is missing or malformed).
An absent, partial, stale or unverified inventory is never a complete answer. The MCP tool
`corvint.flows_gaps` takes the same `provider` input and returns the same records.

`corvint flows status --flows DIR [--evidence FILE]... [--provider FILE] [--no-store]
[--base SHA]` writes `application-flow-status/0`: for each flow and each variation,
the attached tests (the targets of its `reviewed` test links crossed with the variation's
projects; a stale, unreviewed or inferred link attaches none) and the last
recorded result of each ([AFL-V1](specs/application-flow-status-v1.md)). It runs in `corvint`
with no other executable installed; `corvint-docs flows status|impact|gaps` only name the
`corvint` command (AFL-V1-001, AFL-V1-007). Results come only from two writers (AFL-V1-002):
`corvint-test-run/0` receipts that `corvint test` writes and `test-run-evidence/0` documents that
`flows ingest` writes. By default the report reads the private run evidence store, to which
`corvint test` appends every receipt it writes and `flows ingest --record` appends its document;
each `--evidence FILE` adds to it, and `--no-store` reads only the named files. The report opens
no receipt file itself: STR-V0-011 admits no receipt reader but `corvint test verify-shards` and
the store's (RVD-V1-006). `result_sources` lists every source the report looked at, `read` or
`not-read`, with its record count, so a report of only `NOT_OBSERVED` results says what it
missed. The newest record naming a test gives its result; it is `stale` with its
`source_commit` unless bound to `HEAD`'s commit and tree from a clean worktree. A receipt names a
test file or a Go package, never one title, so its outcome reaches a title link of that file with
`granularity: file` and is never shown as a per-title result, with its `slice` when the run
covered part of the file; an ingested record has `granularity: test`. A receipt names no
Playwright project, so for a variation of several projects each test stays `NOT_OBSERVED` with
reason `project-not-recorded`. A link that still names a Go package by its import path
(`go:<module>/<package>`) joins the package's canonical `go:<directory>` results only when the
root `go.mod` establishes it; `flows status` and `flows docs --check` list it in
`legacy_test_keys` with the `replacement` to write, or the `reason` there is none (CTI-V1-012).
`STATIC` records never count. A variation with no attached test carries the
code `no-test`. `--provider FILE` adds the provider's `inventory` state and `unassigned`, the count
of its E2E tests no variation links (the same number as gaps' `unlinked_total`); without it
`unassigned` is `null`. `--base SHA` limits the report to exactly the flows and variations
`corvint flows impact --base SHA` names and carries that report's `impact_graph` scope, so an
`UNKNOWN` scope is visible (AFL-V1-004). A changed path with no owning unit in the impact graph
has unknown reach (APK-V0-010), whether or not a link targets it: `flows impact` lists it in
`reach_unknown` and names every flow, with every variation and `reason: reach-unknown`, so `--base`
never narrows to nothing. A link target with no owning unit (a language with no adapter, or a file
that no longer exists) leaves every changed path's reach unknown in the same way, and the graph's
`unknown` names it as `LINK_TARGET_UNOWNED: PATH`. So does an import in the TypeScript or
JavaScript code under a link target that the graph has no edge for, unless it is proven to name an
external package or a file that imports no code: a `Cart.vue`, an alias that no `tsconfig.json` or
`jsconfig.json` declares, a glob of modules the graph did not expand, or a computed `import()`. `unknown` names it as `IMPORT_TARGET_UNOWNED:
TARGET imported by FILE` or `computed import in FILE`. A generated file outside the revision, a load
that is no import (`new URL`, `require.resolve`, `eval`, a loader package), a bundler alias that renames a declared package, and
imports in other languages are not seen. Only the flow declaration and the `.json` files
directly in the intents directory are left out, as flow inputs. The report holds at most 8192 test rows; past that, rows
are dropped with `truncated` true and the full counts in `totals`. The MCP tool
`corvint.flows_status` takes the same `flows`, `evidence`, `provider` and `base`
inputs and returns the same report (AFL-V1-003). Both reports are read-only and byte-identical for
identical inputs; a malformed flows directory, an unsupported flows schema, an unresolvable base,
or a malformed, oversized or other-profile receipt or evidence file is refused whole with exit 2
(AFL-V1-005, AFL-V1-006). A stored record is never refused: one that was edited after it was
written, is malformed, is of another profile or is oversized is skipped, the report exits 0 and
names it under `run_evidence`, and every test it held whose stored result is a pass, or that has
none, shows `NOT_OBSERVED` with reason `run-evidence-corrupt`, since the skipped record may be
newer and hold a failure. Any other stored result, such as failed or flaky, stays visible
(RVD-V1-013). When the store cannot name the record's tests (no readable log), every test counts as
held; a result from a named `--evidence` file, read after the store, still stands. `flows
impact` marks its `last_results` the same way (RVD-V1-010). The store and the named files are
bounded separately, 8192 records each.

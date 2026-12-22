# Falsifiable Packet V0

Owner: Russell Lewis
Date: 2026-09-01
Requirement prefix: `FPK-V0`
Intent status: retired 2026-11-09 (decision 0594)
Delivery status: retired
Health: RETIRE
Retirement base: 756d3670892cf4a1eb733347774ed639625e005b
Retirement note: decision 0594 (the test-selection refocus) deleted the `prove` and `query` command groups and their packet/checkpoint code (756d3670 is the last tree with them). The body below is historical and its requirement IDs stay for traceability.
Revision status: revision 34 (FPK-V0-920 reports a `prove` status read that outlasts its Git deadline as `repository-probe-timeout`, V1-3042, experimental under the standing lane auto-accept); revision 33 (FPK-V0-142 retries one refused nesting preflight once and carries the launcher's quoted refusal line in the `UNSUPPORTED` detail, since a loaded Linux host's transient `bwrap` `EAGAIN` reads as a nesting refusal, V1-2940, standing lane auto-accept of 2026-10-11; revision 32 FPK-V0-143 reports a Go baseline run that go test's own `-timeout` ended as `BUDGET_EXCEEDED` naming the limit, V1-2199, standing lane auto-accept of 2026-10-11; revision 31 FPK-V0-142 keeps the Go mutation runner's cold baseline build out of the per-run kill, reports a warm per-run kill as `BUDGET_EXCEEDED` naming the limit, finds an enclosing sandbox's refusal once by a preflight, and makes the test budget overridable, V1-1483/1484/1485/1577, standing lane auto-accept of 2026-10-11; revision 30 FPK-V0-078 refuses a container workspace that resolves to, under, or above the repository root and a container CLI over the runner's 256 MiB executable bound, hashing the CLI with a bounded streaming read; FPK-V0-080 gives a containerised run whose report the runner's parser rejects or observes as incomplete no verdict, with a typed `report_error`, Codex review of V1-2116, standing lane auto-accept of 2026-10-11; revision 29 FPK-V0-078 to FPK-V0-081 let Ruby mutation rows run through a declared containerised RSpec runner (`--mutate-runner`, the corvint-test-runner rspec request with an exec prefix and path map, TRE-V0-081 to TRE-V0-086), one disposable copy and one admitted runner receipt per run, the host path unchanged without a declaration, GitHub #1354 and V1-2116, standing lane auto-accept of 2026-10-11; revision 28 FPK-V0-074 to FPK-V0-077 let `--mutate` judge a named, possibly unchanged, `.rb` source against cited RSpec examples (`--mutate-source`, `--mutate-example`), running only those examples and naming the line basis, GitHub #1354 and V1-2115, standing lane auto-accept of 2026-10-11; revision 27 FPK-V0-068 to FPK-V0-073 add a Ruby/RSpec mutation engine under `--mutate`, with per-mutant verdicts, retained receipts and typed witnesses, GitHub #1321 and V1-2094, standing lane auto-accept of 2026-10-11, and narrow FPK-V0-057 to minitest and TypeScript claims; revision 26 FPK-V0-057 gives a `--mutate` claim in a language without a mutation engine, such as an RSpec example claiming a changed `.rb` source, an explicit `UNSUPPORTED` witness, GitHub #1321, standing lane auto-accept of 2026-10-11; revision 25 decision 0393 accepts FPK-V0-052 and sets its discovery ceiling only for a root that holds its own `.git` entry; revision 24 FPK-V0-052 makes every `cmd/corvint` Git read ignore repository-configured programs and replace refs; revision 23 FPK-V0-050 adds `prove --cem ... --attest-cem-v1`, the only command that emits the `cem/v1` predicate, and FPK-V0-051 replaces the UNCONFIRMED field-name alignment with a comparison against the fetched OpenFab `openfab/generation` v0.1 draft and agentattest predicate v1, adopting none of their fields; revision 22 FPK-V0-041 to FPK-V0-049 add an explicit, bounded, secret-screened `prove --export-bundle` failure-reproduction bundle for query and checkpoint results, a `prove --replay-bundle` that recomputes it on a second checkout or refuses with a named reason, and a `historical` marker that `prove-observe` refuses; revision 21 FPK-V0-033 to FPK-V0-036 add a versioned `cem/v1` in-toto CEM predicate that also binds the base revision and patch, its verifier, a digest-pinned interop consumer with the known deviations from the OpenSSF generation draft, and an optional external Sigstore step; revision 20 FPK-V0-037 to FPK-V0-040 add an explicit `cem anchor` notes-ref mutation for a committed CEM and a read-only `cem provenance` that reads the anchor, a foreign Git AI `refs/notes/ai` note, and `Assisted-by`/`Agent-Logs-Url` trailers as untrusted `repository-history`; revision 19 FPK-V0-032 stamps one trust class on every proof row and refuses a tainted row as a basis; revision 18 FPK-V0-015 and FPK-V0-030 refuse repeated and case-variant JSON member names in a signed envelope and CEM statement; revision 17 FPK-V0-030 refuses a signed CEM claim `CEMStatement` could not have produced; revision 16 restated FPK-V0-021 and FPK-V0-024 rationale against the implemented checkpoint branch)
Authoritative inputs: `docs/plans/BREAKTHROUGH-BET-2026-09-01.md` (the bet this is slice 1 of),
`docs/reviews/FABLE-5.1-AUDIT-2026-09-01.md` (F2, F3), `docs/specs/go-production-kernel-migration-v0.md`
(GPK-V0-002 exact parity of the `query` wire), `conformance/cli-parity-v0` (byte-exact replay of committed
expectations; its Python oracle was retired by decision 0088), `docs/decisions/0063-vocabulary-rows-carry-a-citation-check-2026-09-05.md`
(accepted prototype), `docs/reviews/b2-evidence-breakthroughs.md` (B1), and `AGENTS.md` invariants
1, 2, 4, and 8.

## Agent digest
- Claim: `corvint prove` embeds the unchanged query packet and attaches a mechanical falsifier and PASS/FAIL/NOT_RUN verdict beside every evidence row.
- Status: retired 2026-11-09 (decision 0594) / retired
- Exists: `cmd/corvint/prove.go` and its test files, `internal/liveverify/pyresolve`, `internal/liveverify/jsresolve`, `internal/liveverify/mutate`, `internal/liveverify/pymutate`, `internal/liveverify/rbmutate` (FPK-V0-068 to FPK-V0-073, experimental), `cmd/corvint/prove_named.go` (FPK-V0-074 to FPK-V0-077 named Ruby source, experimental), `cmd/corvint/prove_container.go` and `internal/liveverify/rbmutate/container.go` (FPK-V0-078 to FPK-V0-081 containerised Ruby runner, experimental), `internal/attest`, help topic `prove`; `cmd/corvint/prove_trust.go` (FPK-V0-032 trust class, proposed); `cmd/corvint/prove_bundle.go` (FPK-V0-041 to FPK-V0-049 failure bundles, proposed). V1-0408: `internal/revieworder` is a pure experimental library projection, with no CLI; FPK-V0-053..056 are accepted, decision 0515.
- Blocked on: the 19-of-20 second-checkout witness replay gate, a falsification rate over time, and the three-arm trial in the bet.
- Read next: Requirements; Non-goals and authority; Failure modes.

## Intent and scope

The audit found that a query packet counts every non-advisory row as authoritative, including rows
that matched the task only by vocabulary, and never says "nothing here is proven" (F3). The bet
answers with one rule: every statement carries the check that would catch it being wrong, Corvint runs
the check or says `NOT_RUN`, and only checked statements count. The `query` wire cannot change
today because `conformance/cli-parity-v0` compares it byte-for-byte against the Python oracle, so
this slice ships the rule as a separate, opt-in, read-only command whose document embeds the query
packet unchanged and places the verdicts beside it.

Affected user: an agent or engineer about to act on a packet. Measurable job: for one task on one
tree, say in bounded time which results rest on content Git can confirm at the packet's revision,
and refuse to call a packet ready when none do. Before Decision 0063, the audit's out-of-domain
task (`add OAuth2 login with Google to the web dashboard`) produced five vocabulary rows that
`prove` left `NOT_RUN`. Those rows now receive `history-consistent`; a clean, otherwise `READY`
vocabulary-only packet reports `CITED`, not `PROVEN`, when every citation resolves.

2026-09-02: the premise above that the `query` wire cannot change is superseded for this one
condition. `GPK-V0-046` withdraws `authoritative_results` from a syntax-only query packet and names
the condition in `coverage.uncertainty`, taking the identical repair to the Python oracle rather
than declaring a divergence, so that packet now reports `authoritative_results: 0`. This narrows
what `prove` adds on this task — the packet already refuses to call the rows corroborated — and
removes none of it: `prove` still says which rows Git can confirm and which were never checked,
which no coverage count states. The slice's requirements are unchanged.

2026-09-12: decision 0088 retired the Python oracle, and `GOC-V0-002` forbids reconstructing it. The
`query` wire is still held byte-exact, now by replaying the expectations committed in
`conformance/cli-parity-v0/manifest.json` rather than by a live oracle comparison, so the premise
above stands with that substitution.

## Requirements

- **FPK-V0-001:** `prove` MUST be read-only. It MUST NOT write repository, trace, or
  self-observation ledger state on any path, including every error path, and its wire MUST carry
  `mutates:false`.
- **FPK-V0-002:** The document MUST embed the packet that `query` would emit for the same root,
  task, limit, and budget, byte-identical under canonical encoding. Verdicts MUST live outside the
  packet, under `proof.rows`, one entry per evidence row under `packet.results[].evidence[]`, in
  packet order, each naming the result kind and id, path, line, blob hash, authority, `falsifier`,
  and `falsified`. A row is bound to its result by kind and id together, because one packet can
  carry two results with one id (an external-package `_test.go` is both a `test` and a
  `reverse-import` result). Evidence rows elsewhere in the packet (for example `abstention.nearest_claims`) are
  outside this requirement in v0.
- **FPK-V0-003:** `falsifier` MUST be one of `history-consistent`, `reference-resolves`,
  `verifier-accepts`, `test-kills-mutant`, or `none`, assigned by a closed table keyed on the
  row's `authority`; an authority absent from the table MUST get `none`. `falsified` MUST be one of
  `PASS`, `FAIL`, or `NOT_RUN`. The table is consulted first on the pair (result `kind`,
  `authority`) and then on `authority` alone. All five run in v0; `test-kills-mutant` is judged only
  under `--mutate` (FPK-V0-014) and is otherwise `NOT_RUN`.
  Accepted amendment (decision 0063, 2026-09-05): `syntax` is assigned
  `history-consistent`. When a pair-specific falsifier cannot judge the row's language or test
  path, assignment MUST fall through to the authority table instead of returning `none`; an
  authority absent from that table still gets `none`. The falsifier vocabulary remains the same
  five values.
  End of accepted amendment.
- **FPK-V0-004:** `history-consistent` MUST be judged against Git, never against the index that
  produced the row. Its verdict is `PASS` when `git cat-file` at `<packet.revision>:<path>` yields a
  blob whose id equals the row's `blob_hash` and the row's `line` lies in `1..lines(blob)` (an
  empty blob counts as one line); `FAIL` when the object is missing, is not a blob, has another
  id, or has no such line; `NOT_RUN` when the path is dirty in the worktree or contains a newline
  or carriage return. Rows with `falsifier: none` are always `NOT_RUN`.
  Accepted amendment (decision 0063, 2026-09-05): `history-consistent` is a citation check for
  every authority that carries it and is never evidence of relevance. Its claim is exactly: `the
  cited blob and line still exist at the packet revision; this is a check of the citation, not
  evidence that the row is relevant`.
  End of accepted amendment.
- **FPK-V0-005:** A result answers for the rows that carry its kind and id only. It is `proven`
  only when it has at least one falsifier-bearing row and every
  such row is `PASS`; it is `failed` when any row is `FAIL`; otherwise it is `unproven`. Rows with
  `falsifier: none` never contribute. `proof` MUST report `proven_results`, `unproven_results`,
  `failed_results`, and `counts` per falsifier and verdict. A packet whose own state is `READY`
  with zero proven results MUST be reported with `state: UNPROVEN`; every other packet state passes
  through unchanged.
  Accepted amendment (decision 0063, 2026-09-05): before the zero-proven-results rule, a packet
  whose own state is `READY`, with at least one falsifier-bearing row and every such row carrying
  authority `syntax` and falsifier `history-consistent`, MUST report `state: CITED`. Its result
  counts and per-falsifier counts are unchanged.
  End of accepted amendment.
- **FPK-V0-006:** The whole operation MUST be bracketed: the dirty set is read before the packet is
  compiled and again after the cited blobs are read, and the HEAD tree MUST still equal the
  packet's revision at the end; any difference MUST fail closed with `unsupported-prove-drift`.
- **FPK-V0-007:** For a fixed tree, HEAD, dirty set, task, limit, and budget the document MUST be
  byte-identical across runs. No wall-clock cost appears in the wire.
  Accepted amendment (AT-06, decision 0052): under `--checkpoint` the fixed inputs are the tree, HEAD,
  dirty set, and the bytes of the checkpoint document, and EVERY member of the emitted document
  MUST be byte-identical across runs, `proof.ledger` excluded because checkpoint mode omits it
  entirely (see the FPK-V0-016 amendment). The checkpoint path reads no index snapshot and emits no
  cache-metadata member, so it claims no exemption from this clause (see FPK-V0-024). That
  read-nothing claim is not checkable from the wire, since `IDX-SNAP-V0-006` requires a snapshot
  reader to emit identical bytes on a hit and a miss, so the implementation exposes the package-level
  `var loadSnapshot = contextindex.LoadSnapshot` and its deferred sibling `loadSnapshotDeferred = contextindex.LoadSnapshotDeferred`
  (`cmd/corvint/index_snapshot.go:22-25@8984cf3b`), and the observed sibling `loadSnapshotObserved = contextindex.LoadSnapshotObserved`
  (`cmd/corvint/index_snapshot.go:274-276@097dbc58`, `LCP-V0-016`). The deferred seam's one call is `deferredSnapshotIndex` (`cmd/corvint/index_snapshot.go:97-99@5f8b0e86`). The
  snapshot seams' seven current production call sites are `snapshotIndex` (`cmd/corvint/index_snapshot.go:62-64@01cf3343`) and batch (`cmd/corvint/batch.go:149@dbef447a`),
  answerability (`cmd/corvint/answerability.go:94-95@6278a445`) and surprise (`cmd/corvint/surprise.go:118-119@6278a445`),
  context lookup (`cmd/corvint/context_lookup.go:75-79@9f1de421`) and local completion events (`cmd/corvint/local_completion_event.go`, `localEventContext`),
  and the experimental host adapter (`cmd/corvint/host_adapter_experimental.go:48-53@b6d4dd7c`). The task-context path instead uses its separate
  `loadContextSnapshot` seam (`cmd/corvint/taskcontext.go:321-328@73708428`), backed by `LoadContextSnapshotDeferred` and the private loader (`internal/contextindex/observed_build.go:42-49@d916a414`).
  The `cmd/corvint` seam does not cover `LoadEventSnapshot` or `ProbeSnapshot`, called directly by the harness and index paths (`cmd/corvint/harness_context.go:35-37@44bd361a`, `cmd/corvint/index_snapshot.go:144-145@9a7d60f2`); the harness calls `LoadEventSnapshotDeferred` there too.
  The load-bearing guard scans every non-test Go file in `cmd/corvint`, rejects direct `LoadSnapshot`, `LoadSnapshotDeferred` or `LoadSnapshotObserved` references outside their seam bindings, and additionally rejects `LoadEventSnapshot`, `LoadEventSnapshotDeferred` and `ProbeSnapshot` in `prove*` files
  (`cmd/corvint/prove_checkpoint_test.go:739-806@c3f154c6`); the counting test wraps all three dynamic seams (`loadSnapshot`, `loadSnapshotDeferred`,
  `loadSnapshotObserved`; `cmd/corvint/prove_checkpoint_test.go:649-671@1ad54cf1`) and asserts the
  checkpoint run traverses none of them (`cmd/corvint/prove_checkpoint_test.go:713-717@7c769b06`)
  (FPK-V0-024).
  End of accepted amendment.
- **FPK-V0-008:** Failures MUST be typed and exit 2 with nothing on stdout: query compile errors
  pass through with their own codes; `unsupported-prove-revision` (no Git, no HEAD tree, no
  packet revision); `unsupported-prove-history` (status or `cat-file` failure, bound exceeded,
  unreadable batch stream); `unsupported-prove-drift`; `invalid-arguments` for anything the query
  parser rejects.
  Accepted amendment (AT-06, decision 0052): the
  "nothing on stdout" guarantee binds refusals only. An output-transport failure is not a refusal:
  encoding and the stdout write both happen after every verdict is decided, either can fail, and
  both exit 2 with `output-failed` (`cmd/corvint/prove.go:576-580@4c0799f8`, `cmd/corvint/prove.go:588-590@ea3220b5`). A failed write
  MAY leave partial bytes on stdout, so a consumer MUST read the exit status, never stdout
  emptiness, as the signal that no verdict was produced — the same exit-2 signal the harness
  gives for its own write failure (`cmd/corvint/main.go:1407-1409@f3b5fd7c`), which the adapter contract
  converts into a visible host-valid no-op (`docs/specs/agent-harness-integration-v0.md:68-69`).
  This clause's code list is also extended, under `--checkpoint` only, by the six codes FPK-V0-024
  enumerates: `unreadable-checkpoint-document`, `invalid-checkpoint-document`,
  `checkpoint-bound-exceeded`, `object-format-mismatch`, `unsupported-prove-index`, and
  `unsupported-prove-tree`. No other
  `prove` mode may emit any of them, so the accepted vocabulary of every mode that exists today is
  unchanged.
  End of accepted amendment.
- **FPK-V0-009:** The `query`, `impact`, `feature`, and harness wires and every parity case MUST be
  byte-unchanged by this slice.
- **FPK-V0-010:** `prove [--limit N] PATH...` MUST embed the packet that `impact` would emit for the
  same root, paths, and limit, under the same rules as FPK-V0-002. `--working-tree-untracked` MUST
  be refused with `invalid-arguments`: the falsifiers judge tracked blobs at the packet's revision
  only. `--base` selects change mode (FPK-V0-017) and MUST be refused with paths, as `impact`
  refuses it.
- **FPK-V0-011:** `reference-resolves` is assigned to `syntax` rows of results of kind
  `reverse-import` and `reference` whose cited path ends in `.go`, `.py` (judged under
  FPK-V0-013), or a web suffix (judged under FPK-V0-018); the same rows for any other language
  fall through to the authority table and get `history-consistent` under the decision 0063
  amendment to FPK-V0-003. The citing blob MUST hold the row's `blob_hash` and MUST parse as Go, else
  `FAIL`. An import row (`reason` `imports X`) is `PASS` when an import spec whose path is `X` sits
  on the cited line. A reference row (`reason` `references N declared by C`) is `PASS` when an
  identifier named `N` sits on the cited line of the citing blob and the blob at `C` declares `N`
  at top level as a function, method, type, var, or const; `NOT_RUN` when `C` is dirty; `FAIL`
  otherwise. The check is identifier occurrence, not binding: a same-named identifier bound
  elsewhere passes. Rows under `abstention.nearest_claims` remain outside v0.
- **FPK-V0-012:** `prove --cem MAP [--expected-base REV] [--target REV] [--patch FILE]` MUST embed
  the document that `cem verify` would emit for the same inputs, under the same rules as
  FPK-V0-002, and MUST emit one row per hunk of the map: `result` is the hunk id, `path` and
  `line` are the hunk's path and new-range start, `blob_hash` is the first basis evidence's blob,
  and `authority` is `cem-` followed by the hunk's disposition. `supported` and `mechanical` hunks
  get `verifier-accepts`; `unknown` hunks get `none`, because an explicit unknown is not a claim.
  A `verifier-accepts` row is `PASS` when the verifier accepted the map and every basis evidence of
  the hunk is `stable` or `relocated` at the target when a drift check ran; `FAIL` otherwise,
  including for every claim row of a rejected map, because the verifier's contract is whole-map
  acceptance. Inputs the verifier requires but did not receive (`expected-base-required`,
  `target-required`, `map-unavailable`) are typed failures with exit 2, not verdicts. `state` is
  `REJECTED` when the map was refused, `UNPROVEN` when it was accepted with no proven hunk, and
  `READY` otherwise. The bracket checks the dirty set and that the map bytes read for the rows are
  byte-identical to a second read after verification (else exit 2 `unsupported-prove-drift`); the
  verifier reads committed objects, and a worktree edit of the map is otherwise caught by its own
  target-side sidecar comparison. An absolute or climbing map path is `map-unavailable` before any
  read, as is a map path with an existing path component under `--root` that is itself a symlink
  (even one that resolves back inside `--root`) or that case-folds equal to `.git`
  (`strings.EqualFold`, the same rule `internal/companionrelease.refuseUnsafePath` uses) — a lexical
  "repository-relative" check alone would let a symlinked parent or a case-insensitive filesystem's
  `.GIT` read outside the intended tree. A map path that is not itself a regular file, including a
  symlink, or whose identity changes while it is opened is also `map-unavailable`, before any
  content read. The CEM branch MUST also
  read the HEAD tree before and after verification and refuse with
  `unsupported-prove-drift` if it changes; with an explicit non-HEAD `--target`, this tree half MAY
  refuse conservatively. A CEM failure that carries no frozen CEM code is reported as
  `unsupported-prove-cem` (`cmd/corvint/prove.go:1024@975538a3`).
- **FPK-V0-013:** A `reverse-import` row whose cited path ends in `.py` (`reason` `imports X`) MUST
  be judged by the Python import grammar in `internal/liveverify/pyresolve` over the committed blob,
  never by the index. It is `PASS` when an import statement that begins on the cited line binds
  `X`, either as written (`import a.b` binds `a.b`; `from a.b import c` binds `a.b` and `a.b.c`) or
  as a relative import resolved from the citing file's package, which is its directory with a
  leading `src` or `lib` dropped, the rule the index used to make the claim. It is `FAIL` when the
  blob does not tokenize or no statement on that line binds `X`. Comments and strings are never
  imports. A `reference` row for a `.py` path is `NOT_RUN`.
- **FPK-V0-018:** A `reverse-import` or `reference` row whose cited path ends in `.js`, `.mjs`,
  `.cjs`, `.jsx`, `.ts`, or `.tsx` (a `.d.ts` path is a `.ts` path) MUST be judged by the lexer in
  `internal/liveverify/jsresolve` over the committed blob, never by the index. That lexer is a
  line-tracking copy of the index's own web import lexer (`internal/contextindex/webimports.go`,
  unexported and line-blind): comments produce no tokens, a `//` comment ends at `\n`, `\r`,
  U+2028, or U+2029, each of those four also separates statements (bare or inside a block
  comment) while lines count `\n` only, an unclosed plain-quoted literal ends at `\n` or `\r`
  (U+2028 and U+2029 are legal inside one and do not end it, and a `\` before `\r\n` continues it
  through both bytes as one escaped line break),
  a template literal is one token, and a `/` reads as division unless it follows nothing or one of
  the punctuators `( , = : [ & | ? { ; ~ ^ % *` and closes on its line, when it is one
  regular-expression token whose quotes and backticks open nothing; in particular, a `/`
  immediately after a closing `}` remains division. An import row (`reason`
  `imports X`) is `PASS` when a statement whose specifier literal is exactly `X` as written spans
  the cited line, its keyword on or before the line and the literal on or after it: ESM
  `import ... from "X"`, `import "X"`, `export ... from "X"`, dynamic `import("X")`, or
  `require("X")`; `FAIL` otherwise. `X` is the specifier the index recorded, not a resolved path,
  so the falsifier compares the literal and does not re-resolve it to the changed file;
  `require` is accepted although the index never records it (decision 0019). A reference row
  (`reason` `references N declared by C`) is `PASS` when a word token spelled `N` sits on the cited
  line of the citing blob and the blob at `C` declares `N` at top level, outside every brace,
  bracket, and parenthesis and at a statement start, as `function N` (`async` and generator
  forms included), `class N`, `const|let|var N`, any of those after `export` or `export default`,
  or a name in a top-level `export { ... }` list; `NOT_RUN` when `C` is dirty; `FAIL` otherwise.
  The check is identifier occurrence, not binding, as FPK-V0-011 states. Not admitted:
  destructuring declarations, TypeScript `type`, `interface`, and `enum`, and `module.exports`
  assignments. Accepted false positives: a quote inside a regular-expression literal opens a
  string on that line, and a name inside a regular-expression literal counts as an occurrence.
  The index today emits no `reference` rows for web paths (its same-package reference rule is
  Go-only), so that arm is exercised over committed blobs by test, not by an `impact` packet.
- **FPK-V0-014:** `test-kills-mutant` is assigned to `test-convention` rows of results of kind
  `test` whose cited path ends in `_test.go` (`reason` `same-package test for C`); other languages
  get `none`. Without `--mutate` the row is `NOT_RUN` and carries no `detail`. `--mutate` is
  accepted in impact mode only and MUST be refused elsewhere. Under `--mutate` the runner in
  `internal/liveverify/mutate` exports the packet revision from raw objects, listing its tree
  with `git ls-tree -r -z --full-tree` and streaming the blobs with `git cat-file --batch`, the
  revision passed after `--end-of-options` so an option-shaped revision is never read as an
  option. Neither command applies attributes or conversion settings, so no committed, worktree,
  or local `.git/info/attributes` `export-ignore`, `export-subst`, or eol attribute, and no
  `core.autocrlf`, can drop or rewrite a blob in the copy (`git archive` offers no way to ignore
  `.git/info/attributes`). It exports once
  per invocation into a temporary directory and judges every row on that copy, restoring the
  changed file after each mutant so no row sees another's mutation; a claim naming another
  revision is refused. The copy MUST NOT silently differ from the revision's tree: a gitlink is
  an empty directory, as in a checkout without that submodule, and a tracked symlink, any other
  entry the copy does not reproduce, or two tracked paths the volume folds into one file fails
  the export (`unsupported-prove-mutation`). For each row it runs the cited test file's tests once as a baseline,
  then applies at most eight
  single-operator AST mutants to `C` one at a time (`negate-condition`, `swap-binary`,
  `replace-literal`, `delete-statement`), stopping at the first kill. Rows claiming the same
  changed path are judged as a group, one `go test` per package per mutant whose `-json` output
  attributes each row's own test functions, and each row's verdict and `detail` are those
  judging it alone would give. Baseline, mutant, and isolated fallback invocations MUST all use
  the same `go test -json` mode: JSON implies verbose testing, so changing that mode can itself
  change test behavior. The 2026-09-06 authorized audit repair enforces this in the single-claim
  helper shared with grouped fallbacks; it does not establish exploitation of earlier default CLI
  grouped runs. A mode-only failure MUST fail baseline admission before any mutant receives credit.
  The row is `PASS` when a
  mutant is killed, `FAIL` when every mutant survives, and `NOT_RUN` when `C` holds nothing
  mutable, the ten-minute budget for the row runs out, the baseline fails, or module dependencies
  are unavailable offline; `detail` carries the runner's one deterministic line. A mutant that
  does not build (`go test` reports `[build failed]` or `[setup failed]`) is neither killed nor a
  survivor: it is counted separately in `detail`, and a file whose every mutant fails to build is
  `NOT_RUN`. A `:=` definition is never deleted, since that deletion almost never builds. The cited
  test blob MUST sit at the cited path in the packet revision, else the row is `FAIL` before any
  run. A dirty cited path is `NOT_RUN`. Every mutation row of one invocation shares a
  thirty-minute invocation budget beside the row budget, whose clock starts before the packet
  revision is exported, and the export's git commands together run under a sixty-second
  deadline whose expiry is an export failure: rows are judged in document order,
  and a row reached after that budget is spent is `NOT_RUN` with `detail`
  `invocation mutation budget exhausted before this row`, so a wide change is disclosed as
  partly judged rather than proved late. Runs happen inside the FPK-V0-006 bracket; a runner
  failure is exit 2 `unsupported-prove-mutation`, not a verdict. The runner itself never writes
  the repository, and the cited tests are never trusted: every `go test` MUST run inside a host
  sandbox that denies every network operation, every signal to a process outside the sandbox,
  and every write outside a scratch directory and the build cache, with `/dev/null` writable;
  the exported revision is read-only to the tests and only the runner writes mutants into it.
  The scratch directory is emptied before every run so no run inherits another's state.
  `TMPDIR`, `GOTMPDIR`, and `GOCACHE` point inside the writable set, `GOENV` is off, and
  `GOMODCACHE` is pinned to the host's module cache, resolved in-process by the same precedence
  `go env GOMODCACHE` uses (the `GOMODCACHE` variable, then the user go/env file, then
  `GOPATH`/`pkg/mod`) without executing `go`, so the resolution itself stays read-only, and only
  read thereafter. Each run is
  its own process group, killed after the run whatever its outcome. On macOS the sandbox is
  `/usr/bin/sandbox-exec`; on Linux it is `bwrap` with the filesystem bound read-only, the
  writable set bound read-write, a fresh `/dev` and `/proc` (the exported revision and module cache
  are bound back read-only when they lie under `/dev`, as under `/dev/shm`), `--unshare-net`, and
  `--unshare-pid` so the pid namespace dies with the run. A host with no sandbox runs no test
  and the row is `NOT_RUN` with `detail` `cited tests cannot be sandboxed: R`. A run that ends
  without go test's own failure report (`--- FAIL` or a `FAIL` package line) is a
  runner failure (`unsupported-prove-mutation`), never a kill, so a `panic:` printed by anything
  but a test go test reported failing (a toolchain crash) earns no credit; go test's `-timeout` is the
  per-run share and the runner waits five seconds longer, so a hung mutant is go test's
  failure. The rows of one invocation share the copy's temporary build cache, removed with
  the copy; the host's own cache is never used. Tests run with `GOPROXY=off`,
  `GOFLAGS=-mod=readonly`, and `CGO_ENABLED=0`. Uncited tests of the same package (`TestMain`,
  `init`) still execute under the same confinement. Accepted residuals: a test may fill the
  scratch directory or build cache until the per-run timeout; a baseline test that predicts
  the deterministic mutants could poison the shared build cache for them; on macOS a
  descendant that changes its session outlives the process-group kill but stays confined for
  its lifetime.
- **FPK-V0-017:** `prove --base FULL_COMMIT_ID [--limit N] [--mutate]` is change mode, the
  packet anchored to a committed change (decision 0016). It MUST embed the document that
  `impact --base FULL_COMMIT_ID --limit N` would emit, under the same rules as FPK-V0-002, and its
  packet rows are assigned exactly as in impact mode. It MUST then add one row per test the
  affected-plan selector (`docs/specs/affected-plan-v0.md`) names when run over the paths the
  range changed (`git diff-tree -r --name-only --no-renames --diff-filter=ACMT BASE HEAD`,
  bounded at 1 MiB and 100 paths, else exit 2 `unsupported-prove-history`): kind
  `affected-test`, `result` and `path` the test path, `line` 1, `blob_hash` the blob at
  `<revision>:<test>` (empty when Git holds no blob there), `authority` `affected-selection`,
  and the claim `affected test for C` where `C` is the selection witness's dirty path, the
  changed path that reached the test's unit. Rows follow plan order and are deduplicated by
  test path. The falsifier is `test-kills-mutant` when the test path ends in `_test.go` and
  `C` is neither a `_test.go` file nor the test itself; otherwise `none`, because mutating a
  test proves nothing about the code and the runner mutates Go only. Under `--mutate` such a
  row is judged as FPK-V0-014 judges a same-package row, with `C` as the changed file and the
  test's own package as the package under test, and the mutants of both the affected-test rows
  and the packet's same-package rows are confined to the lines the range changed in `C` (the
  new-side ranges of `git diff -U0 --no-renames --no-ext-diff --no-textconv BASE HEAD -- '*.go'`,
  bounded at 16 MiB else exit 2 `unsupported-prove-history`, a pure deletion naming the line
  before it), so a survivor is a survivor inside the change and a file whose changed lines hold
  nothing mutable is `NOT_RUN`. A `C` the diff gives no hunk (a mode-only change, a header the
  parser does not read) admits no mutant and its rows are `NOT_RUN`, never judged on the whole
  file; a test whose enclosing Go module is not `C`'s is `NOT_RUN`, since the runner runs one
  module. Without `--mutate` every such row is `NOT_RUN`. Each row keeps its own verdict and
  is tallied per row in `proof.counts`, but the falsifier answers "does this test pin the
  change" per test while the packet asks "is the change covered" per path, so affected-test
  rows are summarised per changed path, not per row (decision 0018). `proof.affected.paths`
  MUST carry one entry per changed path `C` that at least one affected-test row claims, sorted
  by path: `path` `C`; `covered_by`, the sorted test paths whose row is `PASS`; `reached_not_covering`,
  the number of `FAIL` rows for `C`; `not_run`, the number of `NOT_RUN` rows for `C`. In
  `proven_results`, `failed_results`, and `unproven_results` each such entry counts once, beside
  the packet's results: proven when `covered_by` is non-empty, failed when it is empty and
  `reached_not_covering` is positive, unproven otherwise. Packet rows keep the per-row counting
  of FPK-V0-005, and `state` follows the summary as elsewhere. `proof.affected` MUST also carry
  the plan's `graph_digest`, `scope`, the number of affected-test rows as `selected`, and the
  number of plan unknowns as `unknown`; a `scope` of `UNKNOWN`
  means the selection may be incomplete and the reader MUST NOT treat absent rows as evidence
  of no coverage. A graph the selector cannot build is exit 2 `unsupported-prove-affected`. The
  bracket, determinism, read-only, and failure rules of FPK-V0-001, 006, 007, and 008 apply
  unchanged; the selector reads the worktree's source text, so a dirty path's row is
  `NOT_RUN` as elsewhere.
- **FPK-V0-015:** `prove --cem ... --attest` MUST emit, instead of the document, an in-toto
  Statement v1 in canonical JSON (keys sorted at every level, no whitespace, no trailing newline
  inside the statement) whose `predicateType` is
  `https://corvint-context.dev/attestation/falsifiable-packet/0`, whose `predicate` is the document
  unchanged, and whose `subject` is the map path with the `sha256` of the bytes the verifier read
  followed by `git:` plus the document's `revision` with a `gitCommit` digest. `--attest-key PEM`
  implies `--attest` and wraps the statement in a DSSE envelope with `payloadType`
  `application/vnd.in-toto+json` and one Ed25519 signature over the pre-authentication encoding,
  `keyid` being the lowercase hex SHA-256 of the raw public key. The key is read only from a
  PKCS#8 `PRIVATE KEY` PEM of at most 16 KiB with nothing but whitespace before or after its one
  block (a second, even malformed, BEGIN line included), and is never generated
  or written; a missing or malformed key is exit 2 `attest-key-unavailable`, and an empty
  `--attest-key=` is `invalid-arguments`, each with nothing on stdout. `internal/attest.Verify`
  returns the statement for a matching public key and rejects any other envelope member, and a
  public key that is not 32 bytes is an error rather than a panic. It also rejects, in the envelope
  and in its signature object, a repeated member name and a member name that differs from
  `payload`, `payloadType`, `signatures`, `sig`, or `keyid` only in case, because a decoder that
  keeps the last duplicate or folds case would read a different envelope than a strict DSSE reader;
  any other signature-object member is ignored. `internal/attest.Statement`
  refuses any non-whitespace byte after the document, a stray `}` or `]` included, and a document
  that repeats a member name at any depth or is not valid UTF-8, because a last-wins or replacing
  decoder would sign a predicate that is not the document unchanged. The canonical encoder, shared
  with FPK-V0-030, refuses any string or member name that is not valid UTF-8, a subject name
  included, rather than writing U+FFFD, so two distinct byte names cannot sign as one. An
  attestation is not a verdict: it binds who produced the document to what it said.
- **FPK-V0-016:** `prove` MUST report `proof.ledger`, the repository's falsification rate over the
  `proof` rows the self-observation ledger retains: `proofs`, `judged` (rows whose verdict is
  `PASS` or `FAIL`; `NOT_RUN` and `none` rows are not judgments), `failed` (`FAIL`), and `rate`
  as `failed/judged`. The block is read from the ledger, never written by `prove`, carries no
  authority, and MUST be absent when the ledger has no `proof` row or cannot be read. The only
  writer of `proof` rows is `corvint prove-observe` (SOL-V0-009), which reads one
  `falsifiable-packet/0` document on stdin, bounded at 8 MiB, recounts `proof.rows`, and appends
  one row of kind `proof` carrying only those counts; any other document, an oversized one, a row
  with an unknown falsifier or verdict, or a `proof.counts` that disagrees with the rows is exit 2
  `invalid-proof-document` with nothing on stdout and no ledger change. Triage and `prove` skip a
  ledger row whose counts are malformed, and `none` never contributes to `judged`.
  Accepted amendment (AT-06, decision 0052): checkpoint mode omits `proof.ledger` entirely, never
  emitting it even absent. `runProve` today sets `receipt.Proof.Ledger` unconditionally for every
  mode, checkpoint included (`cmd/corvint/prove.go:571-574@6e7d631a`), but this clause's own byte-identity
  requirement (`repository.dirty_paths_sha256`) fixes checkpoint output to the tree, HEAD, dirty
  set, and the checkpoint document alone; `prove-observe` can append a ledger row, changing
  `proof.ledger`, without changing any of those four (`cmd/corvint/prove_observe.go:45-66@2adc0365`,
  `cmd/corvint/prove_observe.go:118-126@8a1965ef`), so an emitted ledger member would make the checkpoint document vary on an input this
  proposal does not list as fixed. `runProve` MUST skip the ledger assignment when
  `options.proveMode == "checkpoint"`. End of accepted amendment.
- **FPK-V0-019:** `test-kills-mutant` is also assigned to a test row whose path names a pytest
  file (`test_*.py` or `*_test.py`) when the claimed changed path `C` ends in `.py`, is not
  itself such a test, and is not the test (decision 0020). This covers impact's same-package
  rows (`same-package test for C`) and change mode's affected-test rows, and narrows the
  "other languages get `none`" of FPK-V0-014 and FPK-V0-017 to languages other than Go and
  Python; a test row of one language claiming a changed path of another stays `none`. Under
  `--mutate` the runner in `internal/liveverify/pymutate` judges the row on the same exported
  copy, sandbox, per-row and invocation budgets, drift bracket, and line confinement as
  FPK-V0-014 and FPK-V0-017, the hunk spans of change mode being read with the pathspec
  `'*.go' '*.py'`. It resolves `python3` on `PATH` and proves inside the sandbox that it
  imports pytest, else the row is `NOT_RUN` with `detail` `python3 is not available` or
  `pytest is not available to python3`; reads the `def test*` functions the cited file
  defines (`test file declares no tests: T` when none); and runs
  `python3 -m pytest -q -x --no-header -p no:cacheprovider T -k "<names joined by or>"` from
  the export root with `PYTHONDONTWRITEBYTECODE=1`, `PYTHONPATH` the export root,
  `PYTHONHASHSEED=0`, `PYTEST_ADDOPTS` empty, and temporary files in the scratch directory,
  once as a baseline. It then applies at most eight single-operator mutants of `C`, each one
  token rewrite confined to one line, produced in Go over the repository's Python lexer with
  no Python run, in source order, stopping at the first kill: `negate-condition` (an `if`,
  `elif`, or `while` condition wrapped in `not (...)`), `swap-binary` (`+`/`-`, `*`/`/`,
  `==`/`!=`, `<`/`>=`, `>`/`<=`, `and`/`or`, only after an operand, so a sign, a star
  argument, and a positional-only marker are untouched), `replace-literal` (a number or plain
  string literal in a `return`), and `delete-statement` (one physical line holding one
  expression statement, augmented assignment, or attribute or subscript assignment; never a
  keyword statement, definition, block opener, bare-name binding, or tuple target). Before
  each run Python is asked to `ast.parse` the mutant inside the sandbox: a mutant that does
  not parse, or that pytest cannot collect (exit 2 or 5), is neither killed nor a survivor
  and is counted in `detail` as `did not parse or collect`; a run the per-run timeout ends is
  counted as `timed out`, because pytest has no timeout of its own to report; only pytest
  exit 1 is a kill and only exit 0 a survivor, and any other status is a runner error (exit 2
  `unsupported-prove-mutation`). The row is `PASS`, `FAIL`, or `NOT_RUN` exactly as
  FPK-V0-014 maps `KILLED`, `SURVIVED`, and the rest, `NOT_RUN` carrying `module
  dependencies unavailable offline` when the baseline reports `ModuleNotFoundError` or
  `ImportError`, `baseline tests do not collect: T`, `baseline tests fail before mutation:
  T`, `baseline tests exceed the per-run timeout: T`, `pytest refuses the project
  configuration: T` when the baseline is a usage error (exit 4: a configuration or
  `minversion` this host's pytest cannot read), `changed file does not tokenize: C`,
  `no mutable statements [inside the changed lines of] C`, or `none of N mutants of C could
  be asked`. Impact mode emits same-package test rows for Go paths only and change mode's
  range impact still requires a slash-qualified Go module, so today a Python claim reaches
  this runner through `prove --base` in a repository that also holds a Go module; both are
  recorded as open in decision 0020, not widened here.
- **FPK-V0-020:** (accepted 2026-09-04 for AT-06 by decision 0052) A checkpoint document is caller-owned, version `corvint-checkpoint/0`, canonical JSON, at
  most 256 KiB: `task` (visible intent text); `obligations` (spec/requirement ids the caller names);
  `repository` `{object_format, base_commit, base_tree, dirty_paths_sha256}`; `handles`, at most
  256, each `{path, blob_hash, line?, kind?, id?, authority?, reason?}`, the shape `evidence`
  emits (`internal/contextindex/impact.go:646-648@fd0a67cc`) minus `confidence`, plus the result's
  `kind`/`id`, as FPK-V0-002's rows carry; `critical`, at most 256, selectors of the same shape
  naming handles that MUST survive; `unknowns` and `failed_approaches`, free text; `verification`,
  `[{command, observed_status, provenance}]`; and `provenance` `{receiptId?, packet_sha256?}`.
  Keys are snake_case with one compatibility exception: `receiptId` keeps the camelCase spelling of
  the accepted harness response key it mirrors (`internal/gokernel/harness.go:509@cc998e6b`); every other
  key, `packet_sha256` included, is snake_case. A `receiptId` is a request-identity hash, not proof
  of possession (`internal/gokernel/harness.go:495-499@a9b1d3f6`); a checkpoint MUST NOT claim it establishes
  that a handle was read. `repository.dirty_paths_sha256` is the lowercase hex SHA-256 of the
  canonical-JSON encoding of the sorted dirty path list `affected.DirtyPaths` returns
  (`internal/liveverify/affected/dirty.go:46@abebde5b` is the entry point; the deduplication and sort happen
  in `DecodeStatus` at `internal/liveverify/affected/dirty.go:245@a543bfa1` via the exported function
  `NormalizePaths` in `internal/liveverify/affected/select.go`, named by symbol rather than line
  span because that file changes often (V1-3328)), by the same construction
  `internal/gokernel/repository.go:428-429@425ed3ff` and `internal/gokernel/repository.go:439@54fe2926` already take — cited as a construction
  precedent only, since that digest's input is gokernel's own status list, whereas this digest's
  input is the `affected.DirtyPaths` list the run already reads (`cmd/corvint/prove.go:619-621@70263bb7`). It hashes
  path names, never
  content, so a caller can compute a matching value and an equal dirty set is decidably equal.
  `repository.object_format` names the Git object format the document's
  `blob_hash` values were computed under, and is consumed rather than decorative: FPK-V0-021
  compares it against the object format of the index built at the current revision
  (`Index.ObjectFormat`, `internal/contextindex/index.go:219@1e49fe84`, set at `internal/contextindex/index.go:541-543@02852e4a`) and FPK-V0-024
  refuses a mismatch, because a sha256 `blob_hash` compared against a sha1 repository would
  otherwise read as a confident `blob-changed` for every handle. Schema validation MUST also check
  every `blob_hash` against that declared format's object-id shape, stated here rather than
  borrowed as a mechanism: exactly 40 lowercase hex digits under `sha1` and exactly 64 under
  `sha256`. That is the shape the index applies to Git's own output (`validObjectID`,
  `internal/contextindex/git.go:588-601@f2d5aceb`, called at `internal/contextindex/git.go:527@842ac930`), cited as precedent only: the
  predicate is unexported, and this clause requires no change to it or to any other code outside
  the checkpoint branch. A value of the wrong shape is `invalid-checkpoint-document`, refused
  before any handle is judged. `handles` MUST be total over its paths: two entries sharing a `path`
  but carrying different `blob_hash` values are `invalid-checkpoint-document`, since a path pinned
  twice at two contents has no single verdict to report; two byte-identical entries are collapsed
  to one entry yielding one verdict, and are not a refusal. The 256-entry bound applies
  independently to `handles` and to `critical`, each counted on the entries as written, before that
  collapse: a 257-entry `handles` whose 257th entry duplicates another byte-identically is
  `checkpoint-bound-exceeded`, never accepted as 256 post-collapse, so the bound is decidable from
  the document's bytes without first computing the collapse.
  A `critical` selector's `path` need not
  occur as the `path` of any `handles` entry: such a selector has no handle verdict to be gated on,
  so FPK-V0-022 answers it with `handle-undeclared` and the document is never refused for it.
  Corvint defines no writer for this document in V0; the caller composes and
  keeps the only copy.
- **FPK-V0-021:** (accepted 2026-09-04 for AT-06 by decision 0052) `--checkpoint FILE` accepts an absolute or relative path outside the repository root,
  unlike `--cem` (`cmd/corvint/prove_attest_cem.go:345-352@2adcddfb`), and is read through `readBoundedFile`
  (`cmd/corvint/prove.go:1005@9388fe37`) at 256 KiB. FILE itself MUST be an unchanged regular file;
  symlinks, directories, FIFOs, devices, and an identity change while opening are unreadable.
  `proveWrappedCommand` (`cmd/corvint/prove.go:415-434@8ae224e9`) dispatches on
  `--checkpoint` as a third branch beside `--task` and `--cem`. The flag MUST be mutually exclusive
  with `--task`, `--cem`, `--base`, and `--mutate`; combining it with any of them is
  `invalid-arguments`. Two paths reach that one code, and which one runs is argv-order dependent.
  `proveWrappedCommand` is a single loop over the arguments in argv order that returns on the first
  matching argument (`cmd/corvint/prove.go:415-434@8ae224e9`); the `--checkpoint` test MUST sit in that same loop body
  beside the `--task` and `--cem` tests, so the FIRST of the three flags to appear in argv selects
  the branch. Before this branch the loop scanned every element of `rest` with no `--` handling,
  while `parseImpactArguments` treats a literal `--` as ending flag recognition and
  reading every later token positionally (`cmd/corvint/main.go:334-341@bcf2181e`), which is how positional
  impact paths are preserved (FPK-V0-010). Wrapper flag recognition, including the
  `--checkpoint` test, MUST therefore stop scanning at the first `--` (the loop breaks there,
  `cmd/corvint/prove.go:420-422@0bd3675a`), so a tracked path literally
  named `--checkpoint=foo.go` given after `--` is read as a positional impact path, never as the
  checkpoint flag. The `=` form `--checkpoint=FILE` is accepted: the `--checkpoint` test MUST match it
  by prefix exactly as the `--task=` and `--cem=` tests do (`cmd/corvint/prove.go:423-431@474c00a2`), so a spelling
  accepted everywhere else in `prove` is not silently rejected here.
  Its `"checkpoint"` result MUST be consumed at its own early-return dispatch site
  (`cmd/corvint/prove.go:330-333@f89c7c4b`), like the one `cem` uses (`cmd/corvint/prove.go:334-337@5ee2e164`), before `withoutMutateFlag` lifts `--mutate` out
  (`cmd/corvint/prove.go:347@7f6e5897`): the branch then sees the arguments as written and owns its own refusal of
  `--checkpoint --mutate`, rather than reaching the existing impact-mode `--mutate` check
  (`cmd/corvint/prove.go:375-376@13b30987`), which gives the same `invalid-arguments` code under another message.
  `prove --checkpoint FILE --task T` therefore reaches the checkpoint branch, and
  `prove --task T --checkpoint FILE` rewrites to `query` (`parseProveInvocation`,
  `cmd/corvint/prove.go:347-350@4e053440`) and is refused by the query argument parser, whose allowlist admits only
  `--task`, `--limit`, and `--budget-bytes` and refuses everything else as `invalid-arguments`
  (`parseQueryArgumentsForPlatform`, `cmd/corvint/main.go:257-264@b64e9610`; `argumentError`, `cmd/corvint/main.go:86-87@9e55e110`).
  The requirement is therefore stated on what is observable: `--checkpoint` with `--task` MUST
  exit 2 with `invalid-arguments` in EITHER argv order. Which parser refuses is a property of the
  ordering — `--task` first is refused by the query allowlist (`cmd/corvint/main.go:257-258@66cf57ce`) without the
  checkpoint branch running at all, and `--checkpoint` first by the checkpoint branch's own
  parser, `parseProveCheckpointArguments`, which admits only `--checkpoint` and refuses every
  other flag as unrecognized (`cmd/corvint/prove_checkpoint.go:66-85@1d21b973`) — but the refusal is
  total, so no ordering admits the combination. That parser classifies the next token before
  consuming it as a value (`argparseOptionLike`, GPK-V0-064, decision 0173): a flag-looking
  checkpoint filename such as `--task` is refused with `argument --checkpoint: expected one
  argument` in the bare form, and must be written inline as `--checkpoint=--task` to name that
  literal file.
  `--checkpoint` combined with `--base` or `--mutate`, in either order,
  reaches the checkpoint parser, because neither is a wrapper flag, and is refused there; with
  `--cem` written first, the CEM parser's unrecognized-flag branch refuses `--checkpoint`
  (`cmd/corvint/prove.go:463-464@8081236a`) with the same code. Before this branch, `prove --checkpoint FILE` rewrote to
  `impact` and was refused by `parseImpactArguments` (`cmd/corvint/main.go:517-518@6955320f`); it now
  reaches the checkpoint branch, which is the accepted invocation. The parsers are distinct —
  `--budget-bytes` is accepted by the query parser and rejected by the checkpoint parser — so the
  requirement is stated on the code, not on one shared parser. `prove --checkpoint FILE` MUST be read-only under FPK-V0-001: no
  self-observation append, no ledger write. The read bracket of FPK-V0-006/007 MUST apply
  unchanged, and the checkpoint compile function (`compileCheckpointProof`, `cmd/corvint/prove.go:706@01d34b22`) MUST
  implement it itself, since the early-return
  dispatch (`cmd/corvint/prove.go:623-625@acc310b7`) leaves the surrounding function's own closing check unreached: the
  dirty set is read before compilation with the semantics of `cmd/corvint/prove.go:619-622@b2c01ced`, and after every
  verdict is decided the function re-reads the dirty set and the HEAD commit plus its immutable tree, refusing
  `unsupported-prove-drift` if any has moved and all were read successfully; if a closing
  read instead FAILS, the refusal is that read's own code — `unsupported-prove-history` for the
  status re-read, `unsupported-prove-revision` for the tree re-read (FPK-V0-024) — never
  `unsupported-prove-drift`, which asserts a difference, not a read failure. The closing re-read
  is `checkpointClosingRead` (`cmd/corvint/prove_checkpoint.go:517-530@28e2237b`): it re-reads the dirty
  set, then re-resolves the HEAD commit and its tree through `checkpointRevision` (`cmd/corvint/prove_checkpoint.go:499-516@39afb808`).
  `compileStableCEMProof` brackets the tree and dirty set the same way (`cmd/corvint/prove_attest_cem.go:425-455@4b84aa98`) but not the
  commit. After the closing read, `compileCheckpointProof` also refuses `unsupported-prove-drift`
  when `contextindex.Build` pinned a commit or tree other than the opening read's
  (`cmd/corvint/prove.go:748-752@7e436d2a`), because `Build` can observe a later stable revision inside the bracket. Every handle MUST be
  judged against the CURRENT snapshot, never the checkpoint's own `base_commit`/`base_tree`.
  After the index is built and before any handle is judged or the checkpoint branch's own blob
  reads, `repository.object_format` MUST equal
  the object format of the index built at the current revision (`Index.ObjectFormat`,
  `internal/contextindex/index.go:219@1e49fe84`, `internal/contextindex/index.go:541-543@02852e4a`); a mismatch is refused under FPK-V0-024 as
  `object-format-mismatch`. This is decided after `Build`, not before every `cat-file` call in the
  run: `Build` itself reads blobs through `cat-file --batch` while pinning sources
  (`internal/contextindex/git.go:638-670@f142e28d`, `internal/contextindex/index.go:522-524@16cf1c1f`, `internal/contextindex/index.go:1621-1623@b9840036`), so `Index.ObjectFormat`
  is not known until that call has already made its own `cat-file` calls. It is the unframable
  class one level up: as an LF-bearing path cannot
  be framed for Git at all, a document whose `blob_hash` values were computed under another object
  format is not comparable to this repository at all, and no per-handle verdict can express that,
  so the document is refused rather than judged. Every
  handle MUST receive exactly one verdict, decided by this total order over all inputs, first match
  wins: (1) `unframable` — the path is not normalized
  (`internal/contextindex/impact.go:633-643@00d37054`) or the LF-delimited `cat-file --batch` protocol cannot
  carry it (`cmd/corvint/prove.go:1695-1699@7d324499`), so it is never sent to Git at all; (2) `unsupported` — the current
  tree lists the path at a non-blob mode, or lists it as a blob for which the path has no entry in
  `Index.Sources` (`internal/contextindex/index.go:218-224@aa5d6289`, `internal/contextindex/index.go:540-543@478ddf23`), whether because its kind
  is unadmitted or because an index exclusion removed it — the named field, not
  `Index.Exclusions`, decides, so a path that is both dirty and excluded is settled here — ordered
  ahead of every absence test so an omission from
  the index is never mistaken for a deletion; (3) `dirty` — the path is in the current dirty set,
  which includes untracked and worktree-deleted names, content unresolved; (4) `path-deleted` —
  the current tree lists no entry for the path AND `readCitedBlobs` returned no entry for it. That
  absence is how a `missing` object MUST be detected: the batch is addressed `<revision>:<path>`
  (`cmd/corvint/prove.go:1875-1884@06a841dc`), so a path Git does not hold is simply left out of the returned map. The
  verdict branch MUST decide from that map absence rather than re-parsing Git's batch framing;
  `parseCatFileBatch` matches the exact echoed `<revision>:<path> missing` header, including a path
  bearing a space (`cmd/corvint/prove.go:1925-1931@aa98f5c8`);
  (5) `blob-changed` — the current blob differs from `blob_hash`;
  (6) `unchanged` — the current blob equals `blob_hash`. Directories and gitlinks are decided at
  step (2) by mode: `git ls-tree --full-tree <tree> -- <path>` reports `040000` for a directory and
  `160000` for a gitlink, neither of which the index admits (`internal/contextindex/git.go:520-528@7e57b664`), so
  both MUST be `unsupported` whatever `cat-file` then returns — a tree object for the directory, a
  commit object or `missing` for the gitlink — and only `100644`, `100755`, and `120000` continue
  past step (2). `path-deleted` means the path is not present at the current tree, never that it
  once existed. Independent flags accompany, never replace, these verdicts: `tree-moved` (current
  tree differs from `base_tree`); `commit-moved` (current commit differs from `base_commit`; a same
  tree is reported as that fact alone, never attributed to a merge, revert, amend, or rebase);
  `dirty-set-moved` (FPK-V0-020's digest, recomputed by that one construction over the current
  dirty path list, differs from the checkpoint's `dirty_paths_sha256`; both hash names only,
  never content, the digest being taken over the path list alone
  (`internal/gokernel/repository.go:428-429@425ed3ff`), which collects status path names (`internal/gokernel/repository.go:241@e2af9ea7`), so
  equal dirty sets yield equal digests and the flag is not set);
  `authority-changed` (the current blob of a `critical` handle differs from `blob_hash` AND
  the handle's authority class — re-derived at the CURRENT snapshot from the live classifier
  `documentResult` uses: `Record.Kind == "instructions"` → `project-instructions`; `"decision"`
  → `accepted-decision`/`non-binding-decision`; else `repository-spec`/`accepted-spec`
  (`internal/contextindex/impact.go:655-668@3c81c0ac`) — is instruction- or spec-authority; never keyed on
  the checkpoint's own `authority?` field, per AGENTS.md invariant 3. When present, that field is
  echoed as `claimed_authority`; its absence does not change the flag, which is computed only from
  the live class).
  The response document this branch emits is its own shape, not `proveReceipt` — it carries no
  `packet`, `profile`, `rows`, `mutates`, or `proof` member, since none of those is produced by a
  Git-tree-and-`cat-file` judgment over caller-declared handles. The attributed caller fields
  `task`, `unknowns`, `failed_approaches`, `verification`, and `obligations` are also emitted exactly as
  FPK-V0-023 requires; they carry no evidence authority. `obligations_authority` is always the
  literal `"caller-reported-unverified"`. No member outside those and the fields
  named here is emitted: `tool` (`"prove"`), `ok` (`true` for any run that reaches output, since
  every non-refusal case is a judgment, never a failure, on FPK-V0-022's authority), `revision`
  (the current HEAD tree, the same value FPK-V0-024's drift check compares), `handles` (one entry
  per input handle after FPK-V0-020's byte-identical collapse, ordered by ascending `path`, each
  `{path, verdict, tree_moved?, commit_moved?, dirty_set_moved?, authority_changed?,
  claimed_authority?}` — the four flags and `claimed_authority` are omitted, never emitted `false`
  or empty, when the condition that sets them does not hold, matching the `?` optionality
  convention FPK-V0-020 already uses for the input document), and `critical_missing` (FPK-V0-022,
  one entry per selector so reported, `{path, kind?, id?, reason, recovery}`, ordered the same way
  as `handles`, then by the selector's own `path`/`kind`/`id` for two selectors on one handle). A
  rehydrated row selectors match (FPK-V0-022) is not itself a top-level member: it is a value under
  its handle's `handles` entry, keyed `rows` on that entry, in the shape `query`/`impact` rows
  carry, present only on a `critical` handle that is eligible and matched at least one row. This
  wire is new to V0 and this requirement is its only source; the checkpoint tests named in the
  traceability table pin it. It is stated here because FPK-V0-023, FPK-V0-024, and FPK-V0-026 each assert
  facts about "the document" that presuppose a member list to be byte-identical or absent over.
- **FPK-V0-022:** (accepted 2026-09-04 for AT-06 by decision 0052) Selector matching MUST be gated on the handle's FPK-V0-021 verdict, before any row
  lookup is attempted. Only a handle whose verdict is `unchanged` or `blob-changed` is eligible:
  the path is admitted and its current content is the committed blob the evidence rows describe. A
  handle whose verdict is `dirty`, `unsupported`, `unframable`, or `path-deleted` MUST place every
  selector on it into `critical_missing` with that handle verdict as the typed reason, and MUST NOT
  look up a row for it. A `critical` selector whose `path` occurs in no `handles` entry
  (FPK-V0-020) MUST likewise be reported `critical_missing`, with the typed reason
  `handle-undeclared` and no row lookup: there is no handle verdict to gate it, and matching it
  against current rows would rehydrate bytes for a path the checkpoint never pinned. It is not a
  refusal — the document is caller-owned and the refusal list of FPK-V0-024 stays closed. The
  typed reasons are therefore exactly six: the four ineligible handle verdicts, `handle-undeclared`,
  and `selector-unresolved` below. The gate is load-bearing: current evidence rows are compiled from the
  committed tree (`internal/contextindex/impact.go:115-121@d2231c48`), so a dirty or unadmitted path still has
  matching committed rows, and an ungated match would rehydrate committed bytes as if they were
  what the agent will read — the same reason `judgeHistory` declines to judge a dirty path at all
  (`cmd/corvint/prove.go:1192-1198@72ba1935`). For an eligible handle, selectors MUST be matched by identity,
  not by position. Checkpoint lookup compiles unranked results from the current index using the
  existing direct-path, document, feature/scenario, symbol, test, reverse-import and reference
  result constructors. It uses only eligible critical paths, never the stored task prose, and
  does not apply a query/impact receipt's result-count cap; constructor evidence bounds remain
  unchanged. Matching walks RESULTS, not rows: `kind` and `id` are members of the
  enclosing result (`internal/contextindex/impact.go:261-264@4c91fa62`, `internal/contextindex/impact.go:310-316@b4e89879`, `internal/contextindex/impact.go:689-691@92896c26`), never of an evidence
  row, which carries exactly `path`, `line`, `blob_hash`, `reason`, `confidence`, and `authority`
  (`evidence`, `internal/contextindex/impact.go:646-648@fd0a67cc`). A selector carrying `kind` and `id` therefore selects the
  results whose `kind` and `id` equal its own, and within them the evidence rows at the selector's
  `path`; a selector carrying neither selects the evidence rows at that `path` in every result.
  Selecting by the result's identity and the row's `path` matters because a result's evidence rows
  need not sit at the result's own id — `documentResult` emits rows whose `path` is a referenced
  file (`internal/contextindex/impact.go:685-687@25e804e8`). Identity does not single out one
  row — `impact` emits a reference row per changed path, so one result identity can supply a
  row at the same `path` more than once (`internal/contextindex/impact.go:320-328@318d5d46`) — so a match
  is the whole set of matching rows, never "the row". Byte-identical matched rows collapse to one,
  as FPK-V0-020's byte-identical `handles` entries do: `documentResult` emits one row per
  `references` entry (`internal/contextindex/impact.go:680-687@2a45c822`), so a `references` list naming one path twice yields
  two rows equal in all six members, and they rehydrate as one row.
  All of them MUST be rehydrated, in the shape `query`/`impact` rows carry,
  ordered by ascending `line`, then lexicographic `reason`, then lexicographic `blob_hash`, then
  lexicographic `confidence`, then lexicographic `authority`: those six members are all `evidence`
  emits, the path is fixed by the match, and two matching
  rows that agree on `line`, `reason`, and `blob_hash` can still differ in the last two, so the
  order is total over the emitted members only with all five keys. A
  selector's `line` MUST be advisory: it is refreshed from the first row of that order, and its
  movement is never by itself a miss. A selector on an eligible handle that matches no row MUST be
  reported `critical_missing` with reason `selector-unresolved`: the path is still admitted but no
  current row carries the selector's `kind` and `id`, the case of a symbol renamed or removed
  inside a file that is still admitted. `selector-unresolved` MUST NOT change the handle's own
  FPK-V0-021 verdict. Every `critical_missing` entry MUST carry a recovery operation (for example,
  re-run `query`/`impact` at the current revision for the handle's path). A document whose
  `handles` or `critical` exceeds 256 entries MUST be refused before any verdict is computed, never
  truncated to the bound.
- **FPK-V0-023:** (accepted 2026-09-04 for AT-06 by decision 0052) Stored `verification` rows are echoed as attributed observations of a prior run —
  original `command`, `observed_status`, `provenance` — and MUST NOT be re-executed or treated as
  current. Stored `task`, `unknowns`, and `failed_approaches` prose is echoed verbatim and MUST NOT
  be interpreted, summarized, or promoted to evidence: it carries no authority (AGENTS.md invariant
  3), consistent with never claiming a supplied handle was read, remembered, or causally used
  (`PCCO-V0-009`, `docs/specs/proof-carrying-context-optimization-v0.md:95-97`).
  The 2026-09-06 user-authorized experimental audit follow-up also echoes the original
  `obligations` array exactly, preserving order, duplicates, empty strings, and an empty array,
  with `obligations_authority: "caller-reported-unverified"`. The strings are inert caller input,
  never executable commands, accepted requirement IDs, or verified completion. Neither an empty
  array, caller-reported verification, nor current, changed, or deleted handles may remove,
  complete, or reclassify obligations. `ok: true` continues to mean the judgment reached output,
  not task completion. This transport fixture does not qualify fresh-agent recovery: AT-06 remains
  experimental and open pending its separate interruption/outcome evaluation.
- **FPK-V0-024:** (accepted 2026-09-04 for AT-06 by decision 0052) `prove --checkpoint` MUST refuse — exit 2, a typed error, nothing on stdout, mirroring
  the refusal rule of `FPK-V0-008` — in exactly these cases and no others, each bearing the exact
  `code` named here, so a refusal carrying any other code is a defect: (1) the file is missing,
  unreadable, non-regular, or changes identity while opening, or exceeds the 256 KiB bound of
  `readBoundedFile` (`cmd/corvint/prove_checkpoint.go:95-99@afdb91b4`) —
  `unreadable-checkpoint-document`, the branch supplying its own message for the over-bound case
  rather than surfacing that helper's, which names a CEM `map` (`cmd/corvint/prove.go:1005-1018@d4769336`);
  (2) the document fails schema or canonical-JSON validation —
  `invalid-checkpoint-document`, which includes a `blob_hash` whose shape is not the one
  `repository.object_format` declares and two `handles` entries sharing a `path` with different
  `blob_hash` values (FPK-V0-020); (3) `handles` or `critical` exceeds 256 entries (FPK-V0-022) —
  `checkpoint-bound-exceeded`; (4) the flag is combined with `--task`, `--cem`, `--base`, or
  `--mutate` (FPK-V0-021) — `invalid-arguments`; (5) any other argument the parser rejects, an
  unrecognized flag, a missing flag value, or a malformed integer among them — also
  `invalid-arguments`, the single code `argumentError` gives every such refusal
  (`cmd/corvint/main.go:86-87@9e55e110`), whichever parser produces it: the query allowlist when `--task` is
  the first wrapper flag (`cmd/corvint/main.go:257-258@66cf57ce`), the CEM parser when `--cem` is
  (`cmd/corvint/prove.go:463-464@8081236a`), and `parseProveCheckpointArguments` otherwise
  (`cmd/corvint/prove_checkpoint.go:68-69@191ad3c1`);
  `--checkpoint` introduces no parser vocabulary of its
  own, and this case is enumerated so the closed list is not read as excluding ordinary parse
  failures; (6) the `git` executable is unavailable — `unsupported-prove-revision`
  (`cmd/corvint/prove.go:615-618@429f1ce3`), decided in `compileProof` before it dispatches to any mode
  compile function (`cmd/corvint/prove.go:623-628@75d9bf23`), so it is settled before the checkpoint compile function is ever
  entered; (7) the worktree status cannot be read — `unsupported-prove-history`
  (`cmd/corvint/prove.go:619-622@b2c01ced`), likewise decided in `compileProof` before dispatch; (8) the repository has
  no resolvable HEAD tree — `unsupported-prove-revision` (`checkpointRevision`,
  `cmd/corvint/prove_checkpoint.go:499-516@39afb808`, refusing at `cmd/corvint/prove_checkpoint.go:508-509@c3ca96ba`), a separate case from (6): `compileProof` itself never calls `proveTreeRevision`
  before dispatch (the shared closing check that does, `cmd/corvint/prove.go:672@4667fe9f`, sits inside the
  non-checkpoint path only), so the checkpoint compile function MUST first resolve the HEAD commit
  and then its immutable tree, before `readBoundedFile`, to settle this case ahead of the file read; (9) the tree
  cannot be listed at HEAD, or the `git ls-tree` output passes the same 64 MiB bound
  `readTreeEntries`
  already applies to a full-tree listing (`maxTreeBytes`, `internal/contextindex/git.go:31@8c6b184d`,
  `internal/contextindex/git.go:501@33f5b343`)
  — `unsupported-prove-tree`, a code this requirement added because no earlier `prove` code named
  a tree-listing failure; the checkpoint compile function performs this bounded, whole-tree `git
  ls-tree -r -t -z --full-tree <tree>` read once (`readCheckpointTree`,
  `cmd/corvint/prove_checkpoint.go:312-316@d56e3c2f`, bounded by `checkpointTreeByteBound`, `cmd/corvint/prove_checkpoint.go:23@1dba213a`), immediately after resolving the HEAD tree in case (8)
  and
  before the checkpoint file is read, so every handle's directory/gitlink/blob classification in
  FPK-V0-021 step (2) is answered from this one map rather than a call per handle; (10) the index
  cannot be built — the
  `contextindex.Build` error raised by the checkpoint compile function's own call to
  `contextindex.Build` (`internal/contextindex/index.go:321@1cafb447`) and surfaced with its own code
  unchanged, which `--checkpoint` MUST NOT re-code, so the exact expected code is
  whatever `Build` returns for that repository. A `Build` error can carry no code at all
  (`internal/contextindex/git.go:514-515@bf504d51`), and `emitError` deliberately prints such an error without
  a `code` member (`cmd/corvint/main.go:1671-1678@22dfe31e`); because this clause requires every checkpoint
  refusal to bear a code, a code-less `Build` error MUST be reported as `unsupported-prove-index`,
  a checkpoint-only mapping that preserves the `Build` message verbatim as the refusal's `error`
  member — for an error carrying no `DRC-V0` diagnostic, which this refusal never does, the only
  members `emitError` writes are `code`, `error`, and `ok`
  (`cmd/corvint/main.go:1680-1684@b96186e4`), so there is no `reason` member on this wire — and MUST NOT
  change what plain `prove` emits for the same error. The mapping MUST construct a
  fresh `&gokernel.Error{Code: "unsupported-prove-index", Message: buildErr.Error()}` that does
  NOT wrap the `*contextindex.Error`: `emitError` prints without a `code` member for an error
  that unwraps to a code-less context error (`cmd/corvint/main.go:1653-1667@40f3e6b1`), so wrapping to preserve the message
  would still emit an uncoded refusal, which this clause forbids. That mapping MUST live in the
  checkpoint branch's own compile function — `compileCheckpointProof` (`cmd/corvint/prove.go:706@01d34b22`), the sibling of
  `compileCEMProof` (`cmd/corvint/prove.go:925@e469a50d`) that `compileProof` dispatches to on the
  checkpoint mode (`cmd/corvint/prove.go:614@6d433de3`, `cmd/corvint/prove.go:623-625@acc310b7`) — between its
  index build and its return to `runProve` (`cmd/corvint/prove.go:719-729@5563dd2e`, `cmd/corvint/prove.go:559-567@73e66e84`). It MUST NOT be placed in
  `emitError` (`cmd/corvint/main.go:1665-1667@4f554a82`), which plain `prove` shares, so plain `prove`'s
  stderr for the same code-less `Build` error stays byte-unchanged, which FPK-V0-026 requires as a
  named test; (11) `repository.object_format` differs from the object format of the index
  built at the current revision (FPK-V0-021) — `object-format-mismatch`, decided after the index
  build (10) and before the checkpoint's own blob reads (12), because every `blob_hash` in the
  document is then incomparable and an unrefused run would report a confident `blob-changed` for
  every handle. It is NOT decided before every `cat-file` call in the run: `Build` itself reads
  blobs
  through `git cat-file --batch` while pinning sources (`fetchBlobs`,
  `internal/contextindex/git.go:638-670@f142e28d`,
  called from `pinCandidates`/`readResidualBlobs`, `internal/contextindex/index.go:522-524@16cf1c1f`, `internal/contextindex/index.go:1621-1623@b9840036`), so `Build` (case
  10) necessarily runs, and necessarily calls `cat-file`, before `Index.ObjectFormat` is even known
  to compare; (12) the `cat-file --batch` stream fails or passes its 64 MiB
  bound — `unsupported-prove-history` (`cmd/corvint/prove.go:1875-1882@a1df6715`); (13) the read bracket drifts,
  the HEAD commit, its tree, or dirty set having been read again successfully but found to differ from the
  opening read — `unsupported-prove-drift`, decided by the closing re-read FPK-V0-021 requires the
  checkpoint compile function to perform itself (`checkpointClosingRead`,
  `cmd/corvint/prove_checkpoint.go:517-530@28e2237b`), or the index `Build` having pinned a revision other
  than the opening read's (`cmd/corvint/prove.go:748-752@7e436d2a`). A closing re-read that FAILS outright, rather than succeeding and
  differing, is not case (13): it refuses with the code its own kind of read always carries —
  `unsupported-prove-history` for a failing closing status re-read, `unsupported-prove-revision`
  for a failing closing HEAD-tree re-read — and both are exempt from the fixed evaluation order
  below, since a closing read can only be attempted after every case it could otherwise be confused
  with has already passed; it is last by construction, not by numbered precedence.
  When more than one of cases (1)-(12) holds at once the run MUST refuse for the first in this fixed
  evaluation order, so a co-occurrence has one deterministic code: arguments (4, 5) before
  `git` availability (6), before the worktree status read (7), before HEAD-tree resolution (8),
  before the tree listing (9), before the file read (1), before schema and canonical-JSON validation
  (2), before the entry bounds (3), before the index build (10), before the object-format comparison
  (11), before the `cat-file` stream the handle verdicts need (12); the closing drift check (13) and
  the two closing-read-failure codes above are evaluated last in every case because they can only be
  decided after the reads they bracket. This order is the one `compileProof` already runs for its
  shared prefix (`cmd/corvint/prove.go:614@6d433de3`): `exec.LookPath("git")` (`cmd/corvint/prove.go:615-618@429f1ce3`) and
  `affected.DirtyPaths` (`cmd/corvint/prove.go:619-622@b2c01ced`) both decide before it dispatches to any mode compile function
  (`cmd/corvint/prove.go:623-628@75d9bf23`), so cases (6) and (7) are settled ahead of every case the checkpoint compile function
  itself decides; within that function, `checkpointRevision` as the first statement (`cmd/corvint/prove.go:707@a1870ebe`)
  settles case (8) ahead of the tree listing (9) and the file read (1). A
  document that is both over the entry bound and
  schema-invalid is therefore `invalid-checkpoint-document`, not
  `checkpoint-bound-exceeded`, and a schema-invalid document replayed in a repository with no
  resolvable HEAD refuses `unsupported-prove-revision` from case (8), not
  `invalid-checkpoint-document`.
  Output-transport failure is NOT a refusal and is not on that list. Encoding
  the receipt as canonical JSON and writing it to stdout both happen after every verdict is already
  decided, and either can fail: both exit 2 with `output-failed` (`cmd/corvint/prove.go:576-580@4c0799f8`,
  `cmd/corvint/prove.go:588-590@ea3220b5`). The "nothing on stdout" guarantee therefore binds refusals only, which return before
  the write is reached (`cmd/corvint/prove.go:563-566@21e8ca71`). `stdout.Write` can fail having already written part of
  the document (`cmd/corvint/prove.go:588-590@ea3220b5`), so an `output-failed` exit MAY leave a partial document on
  stdout; a consumer MUST read the exit status, never stdout emptiness, as the signal that no
  verdict was produced. The checkpoint branch MUST call `contextindex.Build`
  (`internal/contextindex/index.go:321@1cafb447`) directly, as prove's impact and change modes did until `IDX-SNAP-V0-020`, which
  left them `Build` only on a snapshot miss (`cmd/corvint/prove.go:1132@a1c6494d`, `cmd/corvint/index_snapshot.go:110@90129c09`), and MUST NOT read an on-disk index snapshot. `prove --task` is not the model
  for this: its project-operations query profile acquires through `standaloneQueryContext`
  (`cmd/corvint/prove.go:1115-1117@d473eb95`, `cmd/corvint/main.go:1453-1468@501b9e1b`), which reaches `deferredSnapshotIndex` and `snapshotIndex`
  (`cmd/corvint/index_snapshot.go:97-99@5f8b0e86`, `cmd/corvint/index_snapshot.go:62-64@01cf3343`) at `cmd/corvint/main.go:1489-1490@c39315fe` and
  `cmd/corvint/harness_context.go:73-74@70282d2c` and only builds (`BuildQuery`, `internal/contextindex/index.go:445-447@cb623283`, called at
  `cmd/corvint/main.go:1482@33d39726`; `BuildEval`, `internal/contextindex/index.go:347-348@b1c33c59`, called at `cmd/corvint/harness_context.go:71@4dbd8b14`) on a miss — so plain
  `prove --task` does read the snapshot today, which a run of the binary confirms: with a
  populated `.corvint/index/`, the snapshot file's access time advances under `prove --task` and
  did not under `prove PATH...` before `IDX-SNAP-V0-020` (decision 0180) gave impact and change modes the same read. `IDX-SNAP-V0-008` (`docs/specs/index-snapshot-v0.md:79-81`)
  grants the snapshot read to two verbs, `corvint query` and the harness `user-prompt` event, but
  the grant is realized as two call sites inside functions `prove --task` also reaches, so the
  code's reach is wider than the clause's verb list. That overlap is an open IDX-SNAP question
  recorded in `docs/agent-memory/fixes.md`, not evidence that this proposal conforms: the
  checkpoint path's obligation here rests on the direct `Build` call, not on the verb grant.
  Extending that read to
  `prove --checkpoint` would widen an accepted spec without amending it, and the hit/miss
  byte-identity that spec requires (`IDX-SNAP-V0-006`, `docs/specs/index-snapshot-v0.md:73-74`)
  contradicts a `snapshot` cache-metadata member whose whole purpose is to differ on a hit. The
  member is therefore dropped from this proposal rather than defended: no cache metadata is
  emitted, a present or absent `.corvint/index/` changes nothing observable about the run, and
  FPK-V0-007's byte-identity holds over every member of the document with no exemption. Admitting
  this verb to the snapshot read stays open and would need its own labelled amendment to
  `docs/specs/index-snapshot-v0.md`; until one is accepted the checkpoint path builds the index
  fresh on every invocation, and a missing `.corvint/index/` is neither a refusal nor a reportable
  event. That "no snapshot read" obligation is not observable from the wire — `IDX-SNAP-V0-006`
  (`docs/specs/index-snapshot-v0.md:73-74`) requires a correct snapshot reader to emit the same
  bytes on a hit as on a miss, so byte-identity across a present and an absent `.corvint/index/`
  passes for a snapshot-reading implementation too. It MUST therefore be tested through a seam.
  The implementation exposes the package-level `var loadSnapshot = contextindex.LoadSnapshot` and
  `loadSnapshotDeferred = contextindex.LoadSnapshotDeferred`
  (`cmd/corvint/index_snapshot.go:22-25@8984cf3b`) and `loadSnapshotObserved = contextindex.LoadSnapshotObserved`
  (`cmd/corvint/index_snapshot.go:274-276@097dbc58`), the dogfood event's zero-spawn seam
  (`LCP-V0-016`). The one call through the deferred seam is
  `deferredSnapshotIndex` (`cmd/corvint/index_snapshot.go:97-99@5f8b0e86`). The seven current production calls through the snapshot seams are
  `snapshotIndex` (`cmd/corvint/index_snapshot.go:62-64@01cf3343`), batch
  (`cmd/corvint/batch.go:149@dbef447a`), answerability
  (`cmd/corvint/answerability.go:94-95@6278a445`), surprise
  (`cmd/corvint/surprise.go:118-119@6278a445`), context lookup
  (`cmd/corvint/context_lookup.go:75-79@9f1de421`), local completion events through the observed
  seam (`cmd/corvint/local_completion_event.go`, `localEventContext`), and the experimental host adapter
  (`cmd/corvint/host_adapter_experimental.go:48-53@b6d4dd7c`). The task-context path does not use
  that seam: it supplies `loadContextSnapshot` to `compileTaskContext`
  (`cmd/corvint/taskcontext.go:204-211@6ab23946`), with that variable bound to
  `contextindex.LoadContextSnapshotDeferred` (`cmd/corvint/taskcontext.go:321-328@73708428`), which
  reaches the private `internal/contextindex.loadSnapshot`
  (`internal/contextindex/observed_build.go:42-49@d916a414`).
  `LoadSnapshot` is not the tree's only exported snapshot reader. The harness calls
  `contextindex.LoadEventSnapshot` and `contextindex.LoadEventSnapshotDeferred` directly (`cmd/corvint/harness_context.go:35-37@44bd361a`), and the
  index path calls `contextindex.ProbeSnapshot` directly
  (`cmd/corvint/index_snapshot.go:144-145@9a7d60f2`); none passes through the `cmd/corvint`
  `loadSnapshot` variables. Internally, `LoadEventSnapshot` reaches the private `loadSnapshot`
  (`internal/contextindex/snapshot.go:830-853@cd5ffb8c`), while `ProbeSnapshot` delegates to `SnapshotFreshness`, which opens and validates
  the snapshot (`internal/contextindex/snapshot.go:750-828@6a82c80f`). A checkpoint compile
  function written to call either would therefore register zero calls on the dynamic seam. The
  load-bearing source guard scans every non-test Go file in `cmd/corvint`, rejects direct
  `LoadSnapshot`, `LoadSnapshotDeferred` or `LoadSnapshotObserved` references outside their seam bindings, and additionally rejects `LoadEventSnapshot`,
  `LoadEventSnapshotDeferred`, `ProbeSnapshot` or `SnapshotFreshness` references in `prove*` files
  (`cmd/corvint/prove_checkpoint_test.go:739-806@c3f154c6`). A separate test substitutes a counting
  function for all three dynamic seams (`cmd/corvint/prove_checkpoint_test.go:649-671@1ad54cf1`;
  its negative control `TestCheckpointSnapshotLoadCounterSeesEverySeam` counts one call through
  each) and asserts zero calls during a `prove --checkpoint` run
  (`cmd/corvint/prove_checkpoint_test.go:713-717@7c769b06`), a secondary `LoadSnapshot`-specific
  check consistent with the guard but not a substitute for it. The
  byte-identity comparison stays as a secondary assertion.
  Index omission MUST NOT be evidence of deletion:
  `path-deleted` rests on the tree-entry and `git cat-file` presence checks of FPK-V0-021.
  `judgeHistory` is the precedent for judging against Git rather than the index, but only a
  partial one: it consults the `cat-file` map alone (`cmd/corvint/prove.go:1192-1203@c20da0d4`) and makes no
  `ls-tree` check, so the tree-entry half of the FPK-V0-021 test is new work here. Neither rests
  on index omission; `dirty_paths_sha256` itself hashes path names only, not content
  (`internal/gokernel/repository.go:429@8febb932`).
- **FPK-V0-025:** (accepted 2026-09-04 for AT-06 by decision 0052) This clause activates no SESSION-V0 lifecycle: SESSION-V0-001 through SESSION-V0-016
  stay deferred and unimplemented (`docs/specs/session-context-dividend-v0.md:6`, `:29`), and
  `prove --checkpoint` MUST NOT persist, cache, or index a checkpoint document server-side. The
  caller's file is the only copy; Corvint reads it once per invocation and retains nothing after exit.
- **FPK-V0-026:** (accepted 2026-09-04 for AT-06 by decision 0052) Before promotion this slice MUST demonstrate each of the following as a test.
  Determinism: a fresh process resuming a pinned fixture reproduces the verdict bytes of an
  earlier run over the same fixture, and those bytes are additionally asserted against an
  expectation written
  out in the test — the named verdict for every handle, the exact flag set, and the reason of every
  `critical_missing` entry — because two identically wrong runs are also equal, so run-to-run
  equality alone proves nothing. Refusal: an unresolvable Git repository or HEAD yields a typed
  refusal, and each other case FPK-V0-024 enumerates yields the exact code that clause names for
  it, an invented code being a failure; a `Build` error carrying its own code yields that code
  unchanged, and a code-less `Build` error yields `unsupported-prove-index` carrying the `Build`
  message verbatim as its `error` member (`cmd/corvint/main.go:1680-1684@b96186e4`), an uncoded refusal
  being a failure; and a checkpoint whose
  `repository.object_format` is `sha256` replayed in a sha1 repository refuses
  `object-format-mismatch` before any handle verdict, a confident all-`blob-changed` document being
  a failure. Index acquisition: a `prove --checkpoint` run makes zero calls to the snapshot loader,
  asserted through the `loadSnapshot` seam FPK-V0-024 names over the whole run, with a source-level
  guard asserting that no reference to `contextindex.LoadSnapshot` occurs under any import name
  outside the `loadSnapshot` initializer, scanning the non-test `.go` files of `cmd/corvint`, and
  the run additionally asserted to call no function outside `cmd/corvint` that reaches
  `internal/contextindex`'s `LoadSnapshot`, the tree's only loader, since byte-identity between
  a hit and a miss is what `IDX-SNAP-V0-006` demands of a correct snapshot reader and so cannot
  distinguish one; the same fixture with and without a valid `.corvint/index/` snapshot additionally
  yields byte-identical documents, and neither carries a `snapshot` or any other cache-metadata
  member; and the stderr of a plain `prove PATH...` (or `prove --base`, the two modes that reach
  `contextindex.Build` on a snapshot miss at `cmd/corvint/prove.go:1132@a1c6494d` and `cmd/corvint/index_snapshot.go:110@90129c09`) for a code-less `Build` error is
  byte-equal to a pinned expectation, so an `unsupported-prove-index` mapping placed in `emitError`
  rather than in the checkpoint branch fails. History
  flags: a merge and a revert each yield `commit-moved`, with the same tree reported as a fact and
  never attributed to either; and a `dirty_paths_sha256` recomputed by the FPK-V0-020
  construction — the lowercase hex SHA-256 of the canonical JSON of `affected.DirtyPaths`'s
  sorted list — over a dirty set equal to the checkpoint's leaves `dirty-set-moved` unset, while
  one added dirty path sets it, so the negative case is decidable and not merely unasserted.
  Deletion: a path the current tree does not list and `git cat-file`
  reports `missing` yields `path-deleted`; the same verdict is asserted for a space-bearing path,
  whose exact echoed missing header the shared parser accepts (FPK-V0-021).
  Precedence: a path present in the tree but absent from
  the index — an unadmitted kind or an exclusion — yields `unsupported`, never `path-deleted`; a
  directory path and a gitlink path each yield `unsupported`, never `path-deleted`; a symlink path
  (mode `120000`) is judged as a blob and MUST NOT be refused; a path bearing LF and a path bearing
  CR each yield `unframable`; a worktree-deleted path yields `dirty`, never `path-deleted`; and a
  path that is both dirty and unadmitted yields `unsupported`. Authority: a changed instruction blob
  named by a `critical` selector yields `authority-changed`, a changed `critical` instruction blob
  is the only population the flag covers, so a changed instruction handle that no `critical`
  selector names yields `blob-changed` without the flag; a changed non-authority `critical` handle
  yields `blob-changed`
  without the flag, and an UNCHANGED `critical` instruction blob yields `unchanged` without the
  flag, so the
  flag requires the blob to differ and is not set by the authority class alone. Selectors: a `critical` selector whose symbol was renamed inside a
  still-admitted changed file yields `critical_missing` with reason `selector-unresolved` while its
  handle stays `blob-changed`; a selector on a `dirty` handle, one on a `path-deleted` handle, one on an
  `unsupported` handle, and one on an `unframable` handle each yield `critical_missing` with that
  handle verdict as the reason and no rehydrated row; a selector whose `path` occurs in no
  `handles` entry yields `critical_missing` with reason `handle-undeclared` and no rehydrated row,
  and is not a refusal; a
  selector whose row moved lines survives with its `line` refreshed; a selector matching more than
  one row rehydrates all of them in the clause's order; and selectors that still resolve are
  rehydrated rather than reported. Bounds: exactly 256 handles is accepted and judged and 257 is
  refused, and the same bound is proved for `critical` independently of `handles`; neither is
  truncated. Preservation: every stored `verification` row and every prose member is echoed
  byte-for-byte as given. Non-execution: a stored `command` that would create a sentinel file is
  never run, proved by that file's absence. No retention: a tree digest over the repository and
  `.corvint/` is unchanged across the run. Forgery: a forged `blob_hash` yields `blob-changed`, never
  an error. The comparison against competent structured human notes that AT-06's acceptance criteria
  name is an AT-08 evaluation item, not a test in this repository.

- **FPK-V0-027:** `proof.claims` MUST be present in every output that carries `proof`, keyed by all
  five falsifier values, with exactly these values:
  - `history-consistent`: `the cited blob and line still exist at the packet revision; this is a check of the citation, not evidence that the row is relevant`
  - `reference-resolves`: `the cited line holds the claimed import or identifier and the declaring blob declares it; this is a check of the reference, not evidence that the row is relevant`
  - `verifier-accepts`: `the frozen CEM verifier accepted the map and this hunk's evidence is stable or relocated at the target`
  - `test-kills-mutant`: `the cited test failed on a mutant of the changed lines and passed on the baseline`
  - `none`: `nothing about this row was checked`
  A `READY` packet whose only falsifier-bearing rows are `syntax` with `history-consistent` MUST
  report `state: CITED`; at least one falsifier-bearing row is required. The legend is emitted once,
  never copied into individual rows, and does not alter the embedded packet.

- **FPK-V0-028:** (experimental prototype, decision 0063 item 5) When `--mutate` attempts a
  `test-kills-mutant` row, that row MUST carry `witness` beside its verdict and outside the embedded
  packet. An attributable Go kill MUST carry `status: PRODUCED`, the checkout commit in
  `checkout_revision`, the named `killing_test`, `observed_kill: KILLED`, and `mutant` containing
  the changed source `path`, its original Git `blob` at that commit, a zero-based/end-exclusive
  `byte_span` in that blob, and the closed-table `mutation_operator` that was applied there. These
  fields are sufficient to check out the commit, confirm the blob, reapply the deterministic
  operator to the span, establish that the named test passes on the baseline, and observe that it
  fails on the mutant. A runner that is unavailable MUST leave the row `NOT_RUN` and carry
  `witness: {"status":"NOT_PRODUCED","reason":"mutation-runner-unavailable"}`; other attempts
  without an attributable Go kill MUST also say `NOT_PRODUCED`, never invent witness fields.
  Without `--mutate`, `witness` is absent. This prototype neither adds a packet member nor changes
  the oracle-pinned packet bytes. Acceptance remains `NOT_RUN` until at least 19 of 20 produced
  witnesses replay as kills on a second checkout; the focused fixture replay is development
  evidence, not that acceptance cohort.

- **FPK-V0-057:** (experimental; proposed 2026-10-20 for GitHub #1321, accepted under the owner's
  standing auto-accept of lane requirements of 2026-10-11) Under `--mutate`, an `affected-test` row
  whose claim no mutation engine can judge MUST say so rather than carry nothing. Such a row is one
  the claim gate left with falsifier `none` whose test path and claimed changed path differ, whose
  changed path is not itself one of the run's affected-test paths, and whose two paths the same
  affected-selection language provider owns, that provider being neither `go` nor `python` (the two
  with a mutation engine, FPK-V0-014 and FPK-V0-019); an RSpec example claiming a changed `.rb`
  source was the motivating case, and since revision 27 the claim gate gives that row the Ruby
  engine (FPK-V0-068), so a minitest or TypeScript claim is such a row now. The row MUST keep falsifier `none` and verdict `NOT_RUN`, MUST carry
  exactly `witness: {"status":"UNSUPPORTED","reason":"mutation-language-unsupported"}`, and MUST
  carry `detail: "no mutation engine for LANGUAGE sources"` with the provider's name. `UNSUPPORTED`
  means no mutant was attempted, distinct from `NOT_PRODUCED` with `no-mutant-in-range`, which means
  the engine ran and found nothing to mutate. No export, sandbox, or runner starts for such a row,
  `proof.counts`, `proof.affected` and the row verdicts are unchanged, and without `--mutate` the row
  carries neither member. Every other row, including every Go and Python row and a claim whose two
  paths different providers own, is byte-identical to its output before this clause. Non-goals:
  this is not a Ruby mutation engine; hunk-confined `.rb` mutation for RSpec spec files with a
  retained receipt per run is FPK-V0-068 to FPK-V0-073. Failure mode:
  a provider whose `Owns` misclassifies a path yields a misnamed language or no witness, never a
  verdict change. Rollback: delete `cmd/corvint/prove_unsupported.go`, restore the
  `summarizeProof(packet, rows)` call in `compileProof`, and delete its tests.

- **FPK-V0-068:** (experimental; proposed 2026-10-20 for GitHub #1321 and V1-2094, accepted under
  the owner's standing auto-accept of lane requirements of 2026-10-11) The claim gate MUST give
  `test-kills-mutant` to an `affected-test` row whose path is an RSpec spec file (base name ending
  `_spec.rb`) claiming a changed `.rb` source that is not itself a selected test, as FPK-V0-019
  does for pytest. Under `--mutate`, `internal/liveverify/rbmutate` MUST plan mutants over the
  changed source's offset-preserving masked code view (`analyzerruby.MaskSource`, which also
  returns every line comment's offset, so a `#` inside a string is not a comment), so strings,
  comments, regular expressions, heredocs, symbols and `%` literals are never mutated, confined to
  the range's changed lines of that path. The operator set is closed: `relational-boundary`
  (`<`/`<=`, `>`/`>=` swapped), `relational-negation` (`==`/`!=`), `arithmetic-swap` (`+`/`-`,
  `*`/`/`), `constant-decrement` and `constant-increment` (a decimal integer literal by one, never
  below zero), and `negate-condition` (an `if`, `elsif`, `unless`, `while` or `until` condition
  wrapped as `!(...)` when it is balanced, does not continue onto the next line, and no bare `end`
  follows it on its line). Floats (their exponent included, such as `1e-3`), radix literals,
  superclass `<`, `<=>`, `**`, unary signs, splats, method calls named like keywords, hash keys
  and conditions continued on the next line are never sites. A changed file that does not lex is
  `NOT_RUN` with `changed file does not lex: C`. Sites are ordered by source offset and at most
  12 are selected, the first in source order; the record keeps both counts and the `detail` names
  a selection bound that applied.
- **FPK-V0-069:** (experimental; proposed 2026-10-20, V1-2094; accepted under the 2026-10-11 standing auto-accept) The Ruby
  engine MUST run on the same export, sandbox, invocation budget and no-network confinement as
  FPK-V0-014, write nothing outside the export, and install nothing. It resolves RSpec as
  `bundle exec rspec` when the revision has a `Gemfile` and `bundle` is on `PATH`, else `rspec` on
  `PATH`, and proves inside the sandbox that `--version` starts; otherwise the row is `NOT_RUN`
  with `detail` `bundle is not available`, `rspec is not available`, `gem dependencies unavailable
  offline`, `rspec does not start within the per-run timeout`, `rspec cannot run inside the
  sandbox` or `cannot write the rspec options file` (amended by TCQ-V0-094, V1-2963: the
  first four append the cause, the probed command and its exit status). Each run is `RUNNER --options
  EXPORT/.corvint-rspec-options --format json --out SCRATCH/rspec.json --no-color T` with the cited
  spec file `T`; the options file holds only the revision's `.rspec` and `.rspec-local`, so RSpec
  reads no host `~/.rspec` or `$XDG_CONFIG_HOME/rspec/options`. Host `SPEC_OPTS` is cleared, temporary files and Bundler's home in the scratch
  directory, and a per-run timeout of the budget over the selection bound plus two, at least ten
  seconds. The unmodified baseline MUST load, run at least one example and pass; else the row is
  `NOT_RUN` with a `detail` naming why (over the timeout, offline gems, no report, examples that
  do not load, no examples, red examples, or a non-zero exit with every example passing). Every
  selected mutant MUST then run, the changed file restored after each. RSpec's JSON report
  decides a mutant: a report with errors outside examples or no examples, a failed example whose
  exception class is in Ruby's `ScriptError` family (such as `SyntaxError` or `LoadError`), a missing report, or an
  exit status that disagrees with the report's failure count is `unloadable`, and a run the per-run timeout ends is
  `timed-out`; neither is ever killed nor survived. Only failed examples with a non-zero exit
  kill. The row is `PASS` when any mutant is killed, `FAIL` when at least one survives and none is
  killed, and `NOT_RUN` when none could be asked or the budget ends first; the `detail` reads
  `killed K of N mutants; S survived T` or `all S mutants survived T`, with suffixes for mutants
  that did not load or timed out and for a selection bound.
- **FPK-V0-070:** (experimental; proposed 2026-10-20, V1-2094; accepted under the 2026-10-11 standing auto-accept) A Ruby
  row judged under `--mutate` MUST carry a `mutation` member that retains the run inline, because
  `prove` writes nothing: `engine: "rbmutate"`, `runner` (argv words, absolute paths cut to base
  names), `stage` (`input`, `runner`, `baseline` or `mutants`), the `planned`, `selected`,
  `killed`, `survived`, `unloadable`, `timed_out` and `skipped` counts, the `baseline` receipt and
  `mutants`: every selected mutant's `operator`, `line`, `start`, `end`, `original`,
  `replacement`, `outcome` and `receipt`. A receipt holds the exit status, the timed-out flag,
  RSpec's example, failure, pending and errors-outside-examples counts, at most 8 sorted failed
  example ids, and the SHA-256 of the changed file's bytes that run saw. It holds no timing and
  no temporary path, so a rerun on the same revision is byte-identical. Rows of other languages
  and every row without `--mutate` carry no `mutation` member.
- **FPK-V0-071:** (experimental; proposed 2026-10-20, V1-2094; accepted under the 2026-10-11 standing auto-accept) A Ruby
  row under `--mutate` MUST never be silently absent: it carries a witness whatever its verdict.
  A Ruby claim has no replayable witness, because the FPK-V0-028 replay contract is Go's, so a
  judged row carries `NOT_PRODUCED` with `ruby-mutation-witness-not-produced`. A row stopped
  before any mutant could be asked carries `UNSUPPORTED` with `ruby-runner-unavailable` (no runner
  or no sandbox) or `ruby-baseline-unusable` (the baseline failed as FPK-V0-069 describes); an
  absent input carries `NOT_PRODUCED` `mutation-input-unavailable`, an exhausted budget
  `mutation-budget-exhausted`, and a range with no site `no-mutant-in-range`. The verdict is
  `NOT_RUN` in every case but a judged one.
- **FPK-V0-072:** (experimental; proposed 2026-10-20, V1-2094; accepted under the 2026-10-11 standing auto-accept) Scope
  boundary. A minitest `_test.rb` claim and a TypeScript claim keep the FPK-V0-057 `UNSUPPORTED`
  `mutation-language-unsupported` witness; a claim across languages, a spec file claiming another
  spec file, and every Go and Python row keep their earlier output. `--attack-tests` stays Go-only.
  No container runner is declared: a Ruby project whose gems are not already installed for the
  host's `bundle` is `NOT_RUN` with `ruby-runner-unavailable` or `ruby-baseline-unusable`.
- **FPK-V0-073:** (experimental; proposed 2026-10-20, V1-2094; accepted under the 2026-10-11 standing auto-accept) Failure
  modes and rollback. A planner that misses a site lowers `selected`, never changes another row; a
  misclassified run is at worst `unloadable`, never a kill. The repository tree, index and ledger
  are unchanged by the run (tree digest in the end-to-end test). Rollback: delete
  `internal/liveverify/rbmutate`, `cmd/corvint/prove_rb.go` and `analyzerruby.MaskSource`, drop
  the `.rb` branches from `mutationTestPath`, `mutationLanguage`, `rangeHunkSpans` and
  `judgeMutationMode`, and the `mutation` row member; RSpec rows then return to FPK-V0-057.
- **FPK-V0-074:** (experimental; proposed 2026-10-20, V1-2115 for GitHub #1354; accepted under the 2026-10-11 standing auto-accept)
  Named-source selector. Under `--mutate` in path impact or change mode, `prove` MUST accept
  `--mutate-source PATH.rb[:START-END[,START-END...]]` once and `--mutate-example
  SPEC_spec.rb:LINE[:LINE...]` one or more times (each as `--flag VALUE` or `--flag=VALUE`, never
  after `--`). The source is a repository-relative `.rb` file that is not a test file, whether or
  not the range changed it; each example names a repository-relative `*_spec.rb` file and its
  1-based example or group lines. Lines of one spec file merge, sorted and deduplicated. Bounds:
  one source, at most 4 spec files, 16 lines per spec file and 16 caller spans, each span
  `1 <= START <= END`. In path impact mode the source joins the positional paths when absent. Each
  cited spec file becomes one `named-source-test` row with authority `test-convention`, trust
  `repository-content`, falsifier `test-kills-mutant`, `path` the spec file, `line` its first
  cited line, `result` the selector `SPEC:L1:L2...`, and the spec file's blob at the packet
  revision. The rows join `proof.rows` and `proof.counts`; the packet's own result verdicts and
  `proof.affected` are unchanged. A selector without `--mutate`, with `--attack-tests`, in task
  mode, with a malformed or out-of-bound value, a source that is a test file or not `.rb`, an
  example without a line or outside `*_spec.rb`, a repeated source, or an example without a
  source is exit 2 `invalid-arguments`.
- **FPK-V0-075:** (experimental; proposed 2026-10-20, V1-2115 for GitHub #1354; accepted under the 2026-10-11 standing auto-accept)
  A `named-source-test` row MUST be judged by the FPK-V0-068 to FPK-V0-071 engine with every
  bound unchanged: the 12-mutant cap, the per-run and invocation deadlines, the export, sandbox
  and no-network confinement, a per-mutant receipt, and no write to the exported revision or the
  repository. Every run, the baseline included, passes the RSpec location selector
  `SPEC:L1:L2...` instead of the bare spec file, so only the cited examples (or the examples of a
  cited group) run, and the baseline and mutant receipts count only those. A selection that runs
  no example is `NOT_RUN` with `ruby-baseline-unusable` and `detail` `spec file runs no examples:
  SPEC:L1...`. The row's verdict, witness and detail follow FPK-V0-069 and FPK-V0-071, with the
  selector in place of the spec path.
- **FPK-V0-076:** (experimental; proposed 2026-10-20, V1-2115 for GitHub #1354; accepted under the 2026-10-11 standing auto-accept)
  Line basis. Mutants MUST be planned over the named source's masked code view confined to the
  caller's spans when given, else over the whole file, ordered by offset and capped at 12 as
  FPK-V0-068 does. The lines the cited examples execute are not cheaply knowable without
  instrumenting RSpec, so that basis is never claimed. The row's `mutation` record MUST name the
  basis as `line_basis` (`caller-spans` or `whole-file`) and the RSpec selector as `target`; no
  other row carries either member. Caller spans with no mutable site give `NOT_RUN`
  `no-mutant-in-range` with `detail` `no mutable sites inside the named lines of PATH`.
- **FPK-V0-077:** (experimental; proposed 2026-10-20, V1-2115 for GitHub #1354; accepted under the 2026-10-11 standing auto-accept)
  Non-goals, failure modes and rollback. This does not infer which examples cover a source,
  measure line coverage, rank or weight rows, judge minitest or TypeScript sources, or extend
  `--attack-tests`. A cited line that is neither an example nor a group runs nothing and is
  `NOT_RUN`, never a pass; a whole-file plan over 12 sites keeps the first 12 in source order and
  says so in `detail`; a spec file absent at the revision is `FAIL` `mutation-input-unavailable`
  as for any cited test blob. The repository tree is unchanged (tree digest in the end-to-end
  test). Rollback: delete `cmd/corvint/prove_named.go` and its test, the `named-source-test`
  falsifier entry, the `withoutNamedSourceFlags` call, the `namedSourceRows` append and the
  `Examples`/`LineBasis` request fields with `Report.Target`/`Report.LineBasis`; runs then pass
  the bare spec path again.
- **FPK-V0-078:** (experimental; proposed 2026-10-20, V1-2116 for GitHub #1354; accepted under the 2026-10-11 standing auto-accept)
  Container declaration. Under `--mutate`, `prove` MUST accept `--mutate-runner FILE` once (as
  `--flag VALUE` or `--flag=VALUE`, never after `--`): a bounded (64 KiB) regular file holding one
  `corvint-rbmutate-container/0` JSON object with exactly the members `profile`, `executable` (an
  absolute clean path to the container CLI), `executableSha256` (its 64 lowercase hex digest),
  `execPrefix` (1 to 64 words that follow the CLI up to and including the in-container rspec
  command, at least one naming the placeholder `{run}`), `container` (the absolute clean non-root
  path at which the prefix mounts `{run}`) and `workspace` (an existing absolute host directory
  the container runtime can mount). Unknown members, trailing content, or any other shape is exit
  2 `invalid-arguments`, as is the flag without `--mutate` or repeated. With a declaration, every
  Ruby mutation row of the invocation (RSpec claim rows and `named-source-test` rows) uses it;
  Go, Python and other rows are unchanged. Before any run the declaration is checked on the host:
  a workspace that is not a directory, a workspace whose resolved path is the repository root,
  lies under it, or contains it (compared by directory identity, so a symbolic link into the
  checkout is refused too), a CLI that is not a regular file, a CLI larger than the test runner's
  256 MiB pinned-executable bound (refused from its size; the digest is a bounded streaming read,
  never a whole-file read), a CLI whose digest differs, an export over the copy bound (20,000 files or 256 MiB), or a prefix the rspec runner profile
  refuses (TRE-V0-081, TRE-V0-082, secret-shaped words included) is `NOT_RUN` with witness
  `UNSUPPORTED` `ruby-runner-unavailable` and a fixed `detail`; a baseline run that cannot start
  the CLI is the same with `detail` `the declared container runner did not start`.
- **FPK-V0-079:** (experimental; proposed 2026-10-20, V1-2116 for GitHub #1354; accepted under the 2026-10-11 standing auto-accept)
  Disposable copy per run. With a declaration, the baseline and every mutant MUST each run in a
  fresh directory `RUN` created under the workspace: `RUN/tree` is a copy of the exported
  revision (directories, regular files with their permission bits, symbolic links as links) with
  that run's source (the original or one mutant) written at the changed path and the options
  file of FPK-V0-069 beside it; `RUN/report` is the runner's fresh report directory. Each run is
  one corvint-test-runner `rspec` request with `root` `RUN/tree`, the selector of FPK-V0-069 or
  FPK-V0-075, `config` the options file pinned by digest, the declared CLI pinned by digest,
  `execPrefix` the declared words with `{run}` replaced by `RUN`, `pathMap` the single mapping
  `RUN` to `container`, `inputFiles` the run's source and spec file pinned by digest, and the
  per-run deadline of FPK-V0-069 in whole seconds (1 to 1800). `RUN` MUST be removed after the
  run, and the export and repository MUST NOT be written: the mutant is never written into the
  export. The container is the run's isolation, so the host sandbox requirement of FPK-V0-069 does
  not apply; every other bound (12-mutant cap, row and invocation deadlines, stock JSON report,
  verdict classification, receipt fields) is unchanged.
- **FPK-V0-080:** (experimental; proposed 2026-10-20, V1-2116 for GitHub #1354; accepted under the 2026-10-11 standing auto-accept)
  Admitted runner receipt per run. Before a containerised run's report is read, its
  `corvint-test-runner-plan/0` plan MUST rebuild to the same invocation, and its
  `corvint-test-runner-receipt/0` receipt MUST bind that plan's digest, its runner, its input
  digest and its invocation digest, and decode as a closed receipt document (TRE-V0-083, the
  plain admission checks of CEM-V1-281 and CEM-V1-282 without a target revision, since the inputs
  are the run's bytes). The verdict MUST rest on the report the receipt's own parser admitted: a
  run whose report that parser rejects, or whose observation is not `complete` (its counts
  disagree with its examples, or its exit status with its outcomes), is never killed or survived.
  At the baseline it is `NOT_RUN` `ruby-baseline-unusable` with `detail` `the runner did not
  admit the baseline RSpec report: TARGET`; at a mutant its outcome is `unadmitted`, counted in
  the record's `unadmitted`, and the claim's detail adds `; N reports not admitted`. The receipt's
  `runner_receipt` then carries `report_error`: `report-unparsed` or `observation-incomplete`.
  A run whose receipt is not admitted, or whose setup fails, has no verdict:
  `ruby-baseline-unusable` or `ruby-runner-unavailable` at the baseline, and an engine failure
  (`unsupported-prove-mutation`) at a mutant. A run the runner refused after it exited (a pinned
  input, options file or template changed under it) is never credited as killed or survived; it
  is `unloadable`. Each receipt in the row's `mutation` record (baseline and every mutant) MUST
  carry `runner_receipt` with `profile`, `plan_sha256`, `receipt_sha256` and `complete`, and
  `report_error` when the runner named one. The plan
  binds the run's disposable paths and the receipt its output digests, so these digests identify
  that run and differ between invocations: a containerised record is not byte-identical on rerun.
- **FPK-V0-081:** (experimental; proposed 2026-10-20, V1-2116 for GitHub #1354; accepted under the 2026-10-11 standing auto-accept)
  Host path unchanged, non-goals and rollback. Without `--mutate-runner` the host sandbox runner
  of FPK-V0-069 runs exactly as before and no receipt carries `runner_receipt`. This does not pull,
  build or pin a container image beyond what the declared prefix says, does not add network or
  resource limits beyond the prefix, does not use the Corvint RSpec formatter (TRE-V0-084), does
  not retire container processes left behind by a killed CLI, and does not make the
  `ruby-mutation-witness-not-produced` witness replayable. A container that leaves files the
  host user cannot remove leaves them in the workspace, never in the export or repository.
  Rollback: delete `cmd/corvint/prove_container.go`, `internal/liveverify/rbmutate/container.go`
  and their tests, the `withoutMutateRunnerFlag` and `checkMutateRunner` calls, the `rubyRunner`
  option and row fields, `Request.Container` and `Receipt.Runner`, and the container branches of
  `judge`, `falsify` and `judgeMutants`; Ruby rows then run only on the host.
- **FPK-V0-142:** (proposed 2026-10-21, V1-1483, V1-1484, V1-1485 and V1-1577; accepted under the
  2026-10-11 standing auto-accept; IDs FPK-V0-082 to FPK-V0-141 are left free) Go mutation
  runner limits, amending the FPK-V0-014 runner (`internal/liveverify/mutate`). (1) A package's
  first run of a request, its baseline, also builds its dependencies into the copy's fresh build
  cache; the runner MUST NOT kill that cold run at the per-run share plus grace. Only the request
  budget bounds its build, and go test's own `-timeout` (the per-run share) still bounds its test
  binary. Every later (warm) run keeps the per-run kill. `Report.Baseline` retains the baseline
  run's wall time; `Elapsed` minus `Baseline` is the warm runs; neither enters `detail`. (2) A warm
  run the runner kills at its limit while the request still has budget is `BUDGET_EXCEEDED`, never
  a runner failure, with `detail` `per-run limit of T reached after K of N mutants` or
  `per-run limit of T reached during the baseline run`, where `T` is the run's `-timeout` (the
  per-run share, or a package run's share times its claims, capped at the budget). (3) Each
  export runs one preflight, `go version` through the sandbox launcher, before any test. An output
  that is nothing but the launcher's refusal line (TCQ-V0-059, TCQ-V0-064) is retried exactly once
  after a one-second pause (amended 2026-10-28, V1-2940: on a loaded Linux host `bwrap` writes
  `bwrap: Creating new namespace failed: Resource temporarily unavailable` when `clone(2)` fails
  with `EAGAIN`, byte-for-byte a TCQ-V0-064 refusal line, so one transient refusal must cost one
  retry, never the export). A second refusal makes every claim on that export `UNSUPPORTED` with
  `detail` `cited tests cannot be sandboxed: the host refused to apply the sandbox profile (an
  enclosing sandbox forbids nesting); the launcher wrote "<line>"`, where `<line>` is the
  launcher's refusal line without its newline, Go-quoted; it is carried because the match admitted
  it (a launcher's fixed prefix, printable ASCII, the whole output of `go version`, which no
  repository test runs under), and no `go test` starts. A preflight that is not refused, on either
  attempt, or one cancelled or out of budget during the pause, leaves the per-run TCQ-V0-059
  classification in charge. Nothing ever runs
  outside the sandbox: a refused export keeps its copy until `Close`, so a sibling runner can
  still name an absent runner from the revision (TCQ-V0-094), and its `Run` refuses to execute
  anything (amended 2026-10-28, GitHub #1949). (4) The default request budget (ten minutes) and the per-run floor (ten
  seconds) are package variables that only tests change. The package tests' request budget is
  four minutes, or `CORVINT_MUTATE_TEST_BUDGET` (a Go duration) on a loaded host. A load-sensitive
  test accepts `BUDGET_EXCEEDED` as a distinct outcome (it skips with the detail) and never
  accepts "run ended without a verdict". Non-goals: no change to the mutant plan, the sandbox
  profiles, or the Python and Ruby runners. Rollback: revert the `cold` parameter of
  `runGoTest`, `runTimedOut`, `perRunDetail`/`perRunPartial`, `nestingRefused`, `Report.Baseline`
  and the tests; the cold build then shares the per-run limit again.

- **FPK-V0-143:** (proposed 2026-10-22, V1-2199; accepted under the 2026-10-11 standing lane
  auto-accept) Go baseline runs ended by go test's own `-timeout`, amending FPK-V0-142. A
  baseline run of the unmodified export whose test binary go test's alarm ended (the line
  `panic: test timed out after T`) is no verdict about the cited tests. The runner MUST report the
  claim `BUDGET_EXCEEDED` with `detail` `per-run limit of T reached during the baseline run`, `T`
  being that run's `-timeout`. It MUST NOT report `baseline tests fail before mutation`. go test
  -json attaches no `fail` event to the running test, so the grouped path re-runs that claim alone
  and names the alone run's limit. The alarm line is detected while the output streams, so a run
  whose output exceeded the 64 KiB detail buffer before the alarm is still classified. A baseline
  with a reported test failure and no alarm keeps `baseline tests fail before mutation: T`.
  Non-goals: the Python and Ruby runners are unchanged. (A mutant run that the alarm ends was
  left a kill here; `FPK-V0-740` narrows that, V1-2382.) Rollback: revert `testTimeoutMarker`,
  `baselineFailure`, the sink's `timeout` field and the two tests. A timed-out baseline is then
  reported as a red baseline again.

- **FPK-V0-029:** (accepted 2026-09-07 by decision 0080) A document's `status`, which decides every
  authority label in FPK-V0-011 and the `authority-changed` flag above, MUST be read as a labelled
  field wherever this repository writes one: at column zero, optionally after a list marker,
  emphasis markers, one qualifier word (`Intent status:`), or a run of preceding `Key: value.`
  segments on the same line. A preceding segment MUST itself have that field shape, so prose ending
  in a full stop MUST NOT introduce a status, and an indented `status:` MUST NOT be read, being a
  nested key rather than the document's own field. The captured value MUST be the status token
  alone — letters, digits and hyphens, optionally followed by `:argument` with optional spaces after
  that colon, so both `partially-superseded-by:0031` and a quoted `"partially-superseded-by: 0042"`
  survive with the colon the prefix test needs — and never the remainder of the sentence, because
  `binding` compares it against a fixed vocabulary by equality. A line inside a fenced code block
  (a backtick or tilde fence, closed only by a fence of the same character, at least as long, with
  no info string), the fence lines included, is an example rather than the document's own field and
  MUST NOT supply the status, so an example can neither make a document binding nor shadow the
  genuine field after it (amended 2026-09-26, V1-0363). The Go pattern and the Python
  oracle's pattern MUST remain the same pattern (`GPK-V0-002`).

- **FPK-V0-030:** (experimental prototype, not advertised) A CEM MUST be attestable in the same DSSE
  envelope FPK-V0-015 emits, so an external verifier reads one envelope shape for both artifacts.
  Intent: the CEM is the other artifact a consumer is asked to trust, and a second bespoke reader
  would be a second trust surface. `internal/attest.CEMStatement(name, cem)` MUST refuse an empty
  name and any bytes `wire.ParseMap` rejects, and otherwise return a canonical in-toto Statement v1
  whose `predicateType` is `https://corvint-context.dev/attestation/cem/0`, whose single `subject` is
  `name` with the `sha256` of the map bytes, and whose `predicate` is a content-addressed reference
  `{"digest":{"sha256":HEX},"name":NAME,"size":BYTES,"spec":SPEC}`. The map bytes MUST NOT be
  embedded: a map may be 4 MiB and the digest already binds it. The statement is signed by the
  unchanged `Envelope`. `internal/attest.VerifyCEM(envelope, publicKey, cem)` MUST first pass
  `Verify`, then refuse a statement that repeats a member name at any depth or carries a member
  name differing only in case from `_type`, `predicateType`, `subject`, `predicate`, `digest`,
  `sha256`, `name`, `size`, or `spec` at that position, so one signed payload cannot yield one claim
  to Corvint and another to a strict in-toto reader; members the statement does not define are
  ignored, as in-toto consumers must ignore unrecognized fields. It then refuses a statement whose
  `_type` or `predicateType` differs, whose subject count is
  not one, or whose subject and predicate disagree, and then refuse a claim `CEMStatement` could not
  have produced: a sha256 that is not 64 lowercase hex digits, a negative size, or an empty name or
  spec. With `cem` supplied it MUST refuse bytes whose
  sha256 or size differ from the signed claim, an empty map included, and otherwise report status
  `VERIFIED`. With no bytes supplied it MUST return the signed claim with status `NOT_RUN` and
  reason `cem-bytes-not-supplied`, never `VERIFIED`. Local only: no network, no signing service,
  and no key is generated, written, or read outside the FPK-V0-015 key path, the FPK-V0-031
  public-key path, and test fixtures. FPK-V0-031 is the only command surface; publishing the
  predicate type under `protocol/**` waits on promotion. Rollback: delete `internal/attest/cem.go`,
  its test, FPK-V0-031, and this clause; FPK-V0-015 is untouched.
  Amended 2026-10-12 by V1-1278 S2b (decision 0525 §1, `CEM-V1-218`): the `cem/0`
  predicate is retired with the `cem/0.x` wire. `CEMStatement` and `VerifyCEM` are deleted, and a
  signed `cem/0` envelope is refused by `VerifyCEMPredicate` as a retired predicate type, with or
  without map bytes; `cem/v2` (`CEM-V1-065`) is the only CEM predicate. The envelope shape, the
  member-name rules and the `NOT_RUN` disclosure without map bytes carry over to `cem/v2`.
- **FPK-V0-031:** (experimental prototype, not advertised; help labels it experimental) The CLI
  MUST expose FPK-V0-030 without changing any existing output. Intent: an external verifier needs
  a way to obtain and check the CEM envelope that does not break a caller already parsing the
  single FPK-V0-015 line. Emission: in CEM mode `--attest-cem` takes no value, may not repeat, and
  implies `--attest`. stdout is then two lines, each ending in a newline: first the FPK-V0-015
  statement or envelope, byte-identical to the output of the same invocation without
  `--attest-cem`; second `CEMStatement(MAP, bytes)`, where MAP is the `--cem` path with `/`
  separators and bytes are the map bytes the verifier read (the FPK-V0-006 bracket already binds
  them), unsigned under `--attest` and signed by the same `--attest-key`, read once, otherwise.
  Without `--attest-cem` every existing mode's output is unchanged. Verification:
  `prove --verify-cem-attestation ENVELOPE --attest-public-key PEM [--cem MAP]` selects its own mode
  wherever the flag appears before `--`, takes each flag once with one non-empty value, and accepts
  no other flag. It reads ENVELOPE (one envelope, at most 8 MiB, from any path) and an Ed25519 PKIX
  `PUBLIC KEY` PEM under the FPK-V0-015 key bounds, reads MAP unparsed as a repository-relative
  path under `--root` bounded at the CEM map bound, runs no Git, writes nothing, and calls
  `VerifyCEM` with MAP's bytes or, without `--cem`, none. Success is exit 0 with one canonical
  JSON line
  `{"cem":{"digest":{"sha256":HEX},"name":NAME,"size":BYTES,"spec":SPEC},"mutates":false,"ok":true,"predicateType":"https://corvint-context.dev/attestation/cem/0","status":STATUS,"tool":"prove"}`,
  STATUS being `VERIFIED`, or `NOT_RUN` with `"reason":"cem-bytes-not-supplied"` inserted before
  `status` when no map was given. The signed NAME is reported, not compared with `--cem`: the
  digest and size bind the bytes. Refusals exit 2 with nothing on stdout and the code on stderr,
  as FPK-V0-015 does: `attest-public-key-unavailable` (key missing, over 16 KiB, not one PKIX PEM
  block, or not Ed25519); `attest-envelope-unavailable` (envelope unreadable, non-regular, changed
  identity while opening, or over its bound);
  `attest-verification-failed` (any `VerifyCEM` refusal other than a byte mismatch: signature,
  envelope members, repeated or case-variant member names, `_type`, `predicateType`, subject count, subject/predicate agreement, or claim
  shape);
  `attest-cem-mismatch` (MAP bytes differ from the signed sha256 or size); `map-unavailable` (MAP
  absolute, climbing, unreadable, non-regular, changed identity while opening, over its bound, or
  having an existing path component under `--root` that is itself a symlink, even one that resolves
  back inside `--root`, or that case-folds equal to `.git`);
  both ENVELOPE and MAP must be paths that themselves name regular files, so symlinks are refused.
  `invalid-arguments` for a missing,
  empty, repeated, or unknown flag, including `--attest-cem=VALUE` and `--attest-cem` outside CEM
  mode. An emission whose CEM statement cannot be built is `attest-failed`. Rollback: delete
  `cmd/corvint/prove_attest_cem.go`, its test, `attest.ReadPublicKey`, the `--attest-cem` branch of
  `attestProof`, the help paragraph, and this clause; FPK-V0-015 output is unchanged either way.
  Amended 2026-10-12 by V1-1278 S2b (decision 0525 §1, `CEM-V1-218`): the `--attest-cem`
  emission is retired: `--attest-cem`, bare, with a value or repeated, is an unrecognized argument
  (exit 2, `invalid-arguments`, nothing on stdout), and `--attest-cem-v2` (`CEM-V1-065`) is the
  only CEM emission. `--verify-cem-attestation` keeps its grammar, bounds and refusal codes; its
  success line now names the `cem/v2` predicate type, and a `cem/0` envelope is
  `attest-verification-failed`.

- **FPK-V0-032:** (proposed 2026-09-22, not accepted; experimental; decision 0346) Every
  `proof.rows[]` entry MUST carry exactly one `trust` member, a string from the closed set
  `project-authority`, `repository-content`, `repository-history`, `external-provider`,
  `tool-output`, derived from the row's `authority` by the TCP-V0-023 table of
  `docs/specs/task-context-packet-v0.md` (`contextindex.TrustClass`, one table for both packets)
  and from no other input; a label the table does not name is `tool-output`. A row whose class is
  `external-provider` or `tool-output` is tainted and MUST NOT satisfy a basis: whatever the
  FPK-V0-003 tables would assign, its `falsifier` is `none`, so it is `NOT_RUN`, is never `PASS`,
  never counts toward `proven_results` and never answers for its result under FPK-V0-005; and it
  carries a `refusal` member, absent on every other row, naming the class, the result kind and
  id, and the path and line. The embedded packet is unchanged (FPK-V0-002). The change is
  additive: a consumer decoding the previous row shape reads the same values, and `prove
  observe` and the CEM ledger readers, which decode only `falsifier` and `falsified`, are
  unaffected. No label today's packet generators emit is tainted, so the rows of a repository-only
  proof carry no `refusal`. Rollback: delete `cmd/corvint/prove_trust.go` and its test, the
  `Trust` and `Refusal` members of `proveRow`, and restore the three `falsifierFor` call sites.
- **FPK-V0-033:** (experimental prototype, not advertised; proposed 2026-09-22, decision 0354) The
  CEM attestation predicate MUST be versioned by its `predicateType` URI, and a second version
  `https://corvint-context.dev/attestation/cem/v1` MUST exist beside the unchanged FPK-V0-030
  `https://corvint-context.dev/attestation/cem/0`. Intent: a consumer relating Corvint change
  evidence to an in-toto generation attestation needs the map bound to the revision and patch it
  covers, not only to its own bytes, and a new field must never change what a `cem/0` reader parses.
  `internal/attest.CEMStatementV1(name, cem)` MUST refuse what `CEMStatement` refuses and otherwise
  return a canonical in-toto Statement v1 whose single `subject` is the FPK-V0-030 ResourceDescriptor
  `{"digest":{"sha256":HEX},"name":NAME}` and whose `predicate` is
  `{"base":{"digest":{"gitCommit":OID}},"cem":SUBJECT,"patch":{"digest":{"sha256":PATCH}},"size":BYTES,"spec":SPEC}`,
  where OID is the map's `baseRevision`, PATCH its `patchSha256`, and `cem` equals the subject. The
  descriptors and digest keys are in-toto ResourceDescriptor and DigestSet names (checked against
  the fetched in-toto specification under FPK-V0-051); only the predicate's own members `base`,
  `cem`, `patch`, `size`, and `spec` are Corvint's. A later change to that shape takes a new URI.
  `CEMStatement`, `VerifyCEM`, the `cem/0` bytes, and the output of every invocation that existed
  before FPK-V0-050 are unchanged: FPK-V0-031 `--attest-cem` still emits `cem/0`, and FPK-V0-050
  `--attest-cem-v1` is the only command that emits `cem/v1`. A third version,
  `https://corvint-context.dev/attestation/cem/v2`, signs a `cem/1.0` stable map with its declared
  artifacts and accepted target and is specified by CEM-V1-065 in `docs/specs/cem-stable-v1.md`
  (amendment 2026-10-12, V1-1265). Rollback: delete `internal/attest/cem_v1.go`, its test, FPK-V0-034 to
  FPK-V0-036, and this clause; `cem/0` is untouched.
  Amended 2026-10-12 by V1-1278 S2b (decision 0525 §1, `CEM-V1-218`): `cem/v1` is retired.
  `CEMPredicateTypeV1`, `CEMStatementV1` and `internal/attest/cem_v1.go` are deleted; `cem/v2` is
  the only CEM predicate.
- **FPK-V0-034:** (experimental prototype, not advertised; proposed 2026-09-22, decision 0354)
  `internal/attest.VerifyCEMPredicate(envelope, publicKey, cem)` MUST pass `Verify`, read
  `predicateType` under the FPK-V0-030 member-name rules, and dispatch on a closed table: `cem/0`
  yields exactly the `VerifyCEM` result with `PredicateType` set, `cem/v1` is parsed as below, and
  any other type is refused. A `cem/v1` statement is refused when it repeats a member name, carries
  a member name differing only in case from one it reads, has another `_type`, has a subject count
  other than one, has a subject unequal to the predicate `cem`, has a `base` that is not a full
  lowercase Git commit OID or a patch digest that is not 64 lowercase hex digits, or fails an
  FPK-V0-030 claim-shape check. With `cem` supplied, bytes whose sha256 or size differ are refused
  with `ErrCEMBytesMismatch`; bytes that match but do not parse as a CEM, or whose `baseRevision`,
  `patchSha256`, or `spec` differ from the signed ones, are refused as a claim the signer made about
  a map that does not carry it, never as a byte mismatch; otherwise status `VERIFIED` with
  `BaseRevision` and `PatchSHA256`. Without bytes the signed claim is `NOT_RUN` with reason
  `cem-bytes-not-supplied`. `VerifyCEM` stays `cem/0` only. `prove --verify-cem-attestation` calls
  `VerifyCEMPredicate` in place of `VerifyCEM`: its receipt's `predicateType` is the envelope's, and
  for `cem/v1` the `cem` object also carries `baseRevision` and `patchSha256` in canonical member
  order; a `cem/0` receipt has neither member and is byte-identical to FPK-V0-031. Every `cem/v1`
  refusal other than a byte mismatch is `attest-verification-failed`. Rollback: restore the
  `VerifyCEM` call and delete the two receipt members.
  Amended 2026-10-12 by V1-1278 S2b (decision 0525 §1, `CEM-V1-218`): the dispatch table
  holds `cem/v2` only. A `cem/0` or `cem/v1` envelope is refused as a retired predicate type, with
  or without map bytes (CLI `attest-verification-failed`), and the two `cem/v1` receipt members
  are no longer emitted.
- **FPK-V0-035:** (retired by V1-1278 S3, `CEM-V1-222`: `interop/cem01-go/intoto.go` and its
  tests are deleted and kept in Git history; the text below is historical. Experimental prototype,
  not advertised; proposed 2026-09-22, decision 0354) A
  consumer outside the Corvint module MUST read `cem/v1` from its wire alone.
  `interop/cem01-go/intoto.go`, standard library only, in the separate `interop/cem01-go` module,
  verifies a DSSE envelope against a PKIX Ed25519 `PUBLIC KEY` PEM with no Git and no connection:
  exactly the members `payload`, `payloadType`, and `signatures`; `payloadType`
  `application/vnd.in-toto+json`; one signature whose `keyid` is the lowercase hex sha256 of the raw
  public key; Ed25519 over the DSSE pre-authentication encoding; `_type`
  `https://in-toto.io/Statement/v1` and `predicateType` `cem/v1`; one subject equal to the predicate
  `cem`; unique member names and no case variant of a name it reads; other members ignored. It
  reports `VERIFIED` when the supplied map has the signed sha256 and size and its own `spec`,
  `baseRevision`, and `patchSha256` equal the signed ones, and `NOT_RUN` without map bytes. The
  envelope `CEMStatementV1` and `Envelope` produce for the inherited vector now at
  `interop/cem01-go/testdata/inherited-vectors/maps/valid/supported-sha256.json`
  named `.corvint/change.cem.json`, under a public test key derived from the fixed seed
  sha256("corvint FPK-V0-033 fixture key"), is embedded byte for byte in the consumer's test, and
  both modules pin its sha256
  `283792cd974edb5112edfe9e23df7f4b155148310850c1001ae6c9cd9c976b38`, so a change to Corvint's
  emission fails both. Disclosure: the same author wrote this reader after reading
  `internal/attest`; it is a second-module, standard-library reader, not an independent adopter, and
  V1-0014 is unchanged. The field-name comparison with the OpenSSF generation-attestation draft
  (ossf/tac issue 628) and agentattest is the FPK-V0-051 table under Non-goals. Rollback: delete `interop/cem01-go/intoto.go`, its
  test, and this clause.
  Amended 2026-10-12 by V1-1278 S2b (decision 0525 §1, `CEM-V1-218`): Corvint no longer emits
  `cem/v1`, so this reader's pinned fixture is historical. `interop/cem01-go` keeps the reader and
  its test unchanged until S3 retires the 0.x interop packet; the Corvint-side digest pin test was
  deleted with `cem_v1.go`.
- **FPK-V0-036:** (experimental; proposed 2026-09-22, decision 0354) Transparency-log and keyless
  signing MUST stay an optional operator step outside the binary. Intent: a Rekor entry or a
  Fulcio certificate needs a network service, which the default product may not depend on
  (AGENTS.md invariant 7). Corvint adds no Go dependency for it (`go.mod`, `go.sum`, and
  `interop/cem01-go/go.mod` are unchanged by FPK-V0-033 to FPK-V0-035), no import that opens a
  connection, and no flag that invokes a signer or a log. The documented path: an operator who
  wants a public record passes the `cem/v1` statement or the DSSE envelope to their own Sigstore
  client, for example `cosign` for a blob attestation logged in Rekor or `gitsign` for the commit
  that carries the map, using that tool's own documented flags, which are not restated here
  because they were not verified offline. Corvint's verifiers do not read Rekor entries or Fulcio
  certificates and give no verdict on them; the Ed25519 check of FPK-V0-034 and FPK-V0-035 is the
  only verification Corvint performs. Running that external path is `NOT_RUN` in this revision.
  FPK-V0-050 keeps this boundary: `go list -deps ./cmd/corvint` names no Sigstore, Rekor, Fulcio,
  cosign, gitsign, or securesystemslib package and no package outside the standard library and
  the Corvint module. Rollback: delete this clause.
- **FPK-V0-050:** (experimental prototype, not advertised; proposed 2026-09-23, decision 0365) In
  CEM mode `--attest-cem-v1` MUST emit the FPK-V0-033 `cem/v1` statement where `--attest-cem`
  emits `cem/0`. Intent: a consumer can obtain a `cem/v1` envelope from the product, not only from
  the library, without a new verb and without changing any existing output. Grammar:
  `--attest-cem-v1` takes no value, may not repeat, implies `--attest`, and may not be given with
  `--attest-cem`; each of these, and the flag outside CEM mode, is `invalid-arguments`. Output: two
  lines, each ending in a newline. The first is byte-identical to the first line of the same
  invocation with `--attest-cem`, which FPK-V0-031 pins to the output without either flag. The
  second is `CEMStatementV1(MAP, bytes)`, with MAP and bytes as in FPK-V0-031, unsigned under
  `--attest` and signed by the same `--attest-key`, read once, otherwise. A statement that cannot be
  built is `attest-failed`. `--verify-cem-attestation` reads the envelope unchanged through
  FPK-V0-034, and the FPK-V0-035 reader verifies it. Every invocation without `--attest-cem-v1`
  keeps the revision 22 bytes. Rollback: delete `--attest-cem-v1` from `parseProveCEMArguments`
  and `helpBooleanFlags`, the `attestCEMV1` option, `cemAttestation.v1`, `attestFlagRefusal`,
  `cemAttestation.statement`, the help sentence, the two FPK-V0-050 tests, and this clause. The `cem/0` emission
  is unchanged either way.
  Amended 2026-10-12 by V1-1278 S2b (decision 0525 §1, `CEM-V1-218`): `--attest-cem-v1` is
  retired and, like `--attest-cem`, is an unrecognized argument (exit 2, `invalid-arguments`,
  nothing on stdout); `attestFlagRefusal` and `cemAttestation.v1` are deleted.
- **FPK-V0-051:** (experimental; proposed 2026-09-23, decision 0365) Each field-name alignment the
  spec claims for `cem/v1` MUST cite a source that was fetched and pinned to a revision, and MUST
  NOT rest on a recalled or guessed name. Intent: decision 0354 recorded every draft name as
  UNCONFIRMED because that work had no network. The sources compared on 2026-09-23 are listed
  below. ossf/tac issue 628 (open, opened 2026-06-30) proposes an AI-authorship predicate and links
  the OpenFab draft; the issue defines no fields of its own. The OpenFab draft is
  `docs/generation-predicate-v0.1.md` (v0.1, revision 0.1.3) and
  `schemas/openfab-generation.predicate.json` at Open-fab-ai/openfab `f558da05`. agentattest is
  `schemas/agent-provenance-v1.schema.json`, `internal/statement/statement.go`, and
  `internal/signing/signing.go` at AuroraAeon/agentattest `a19e7f96`. Two other GitHub
  repositories are also named agentattest; this one was chosen because it is the only one that
  emits an in-toto predicate. The in-toto Statement, ResourceDescriptor, and DigestSet are
  `spec/v1` at in-toto/attestation `fd2609c1`, and DSSE is `envelope.md` at
  secure-systems-lab/dsse `1d3370f6`. The comparison table under Non-goals is the record. This
  revision changes no `cem/v1` byte and adopts no draft field, for three reasons. Neither draft is
  an accepted OpenSSF or in-toto predicate. Both describe a generation run (agent, model, prompt,
  times, approvals) that Corvint does not observe. A rename would change the pinned FPK-V0-035
  fixture. Adopting a draft field later takes a new `predicateType` URI (FPK-V0-033). Rollback:
  restore the revision 22 UNCONFIRMED table and delete this clause. No code changes either way.

- **FPK-V0-052:** (accepted 2026-09-25, decision 0393; pre-1.0 panel
  blocker B2) Every Git process `cmd/corvint` starts for `prove`, `affected`, bundle export and
  replay, checkpoint, and compaction-pin reads MUST be built by `hermeticGitCommand`: the `-c` set
  of `internal/contextindex` (`core.fsmonitor=false`, `core.untrackedCache=false`,
  `core.excludesFile=`, `credential.helper=`, `submodule.recurse=false`) plus
  `core.hooksPath=/dev/null` and `--no-optional-locks`, with no global or system configuration,
  `GIT_NO_LAZY_FETCH=1`, `GIT_NO_REPLACE_OBJECTS=1`, and, when the root holds its own `.git` entry,
  `GIT_CEILING_DIRECTORIES` set to the parent of the root; a root inside a worktree, such as a
  `CLAUDE_PROJECT_DIR` subdirectory, keeps discovery up to its enclosing worktree. A
  repository-configured `core.fsmonitor` or hook program MUST NOT run, and a
  `refs/replace` entry MUST NOT change a changed path, hunk span, cited blob byte, or object id
  (invariant 1). Intent: those reads set only the environment, so a delivered `.git/config` ran its
  fsmonitor program during `prove --base`, and `prove --mutate` computed spans and cited bytes from
  a replacement object. The wire is unchanged. Rollback: restore the environment-only
  `scrubbedGitEnvironment` at each call site; no stored state changes.

- **FPK-V0-037:** (proposed 2026-09-22, not accepted; experimental; decision 0355) `corvint cem
  anchor --map MAP [--commit REV]` is an explicit mutation and the only writer of the Git notes
  ref `refs/notes/corvint`; no read command writes any notes ref. It MUST refuse, without moving
  any ref, a map that is untracked or absent from HEAD (`anchor-map-uncommitted`), a map whose
  worktree or index bytes differ from HEAD (`anchor-map-dirty`), and a map blob that is not in
  the object database (`anchor-blob-unavailable`). Otherwise it reads the HEAD blob of MAP
  (at most 4 MiB, `wire.ParseMap` valid) and attaches to REV (default `HEAD`) one note whose
  bytes are the JSON pointer `{"schema":"corvint-cem-anchor/0","cem_commit","map_path",
  "map_blob","map_sha256","map_spec"}`, the digest being the SHA-256 of the committed blob. The
  note is committed under the fixed identity `Corvint <corvint@localhost.invalid>`. An identical
  existing note is `written: false`; a different existing note is refused
  (`anchor-note-conflict`) and never replaced. The receipt carries `mutates: true`, `ref`,
  `commit`, `written`, `pointer`, and `verification`, the FPK-V0-038 state of the note read back.

- **FPK-V0-038:** (proposed 2026-09-22, not accepted; experimental; decision 0355) `corvint cem
  provenance --commit REV` is read-only (`mutates: false`) and MUST NOT move any ref. For a
  `refs/notes/corvint` note on REV it emits one `cem-anchor-note` row whose `state` is
  `malformed` (not exactly one pointer object of the FPK-V0-037 shape, no unknown member),
  `path-mismatch` (`cem_commit:map_path` does not name `map_blob`), `blob-unavailable`,
  `digest-mismatch`, or `verified`; a verified pointer is a digest of a committed map, never a
  claim about the map's content.

- **FPK-V0-039:** (proposed 2026-09-22, not accepted; experimental; decision 0355) The same
  command reads a Git AI `authorship/3.0.0` note on `refs/notes/ai` as one
  `git-ai-authorship-note` row, and each `Assisted-by` and `Agent-Logs-Url` commit trailer (key
  matched case-insensitively, unfolded) as one `assisted-by-trailer` or `agent-logs-url-trailer`
  row. Every FPK-V0-038 and FPK-V0-039 row carries `trust: repository-history` and `authority:
  git-history` and MUST NEVER be read as `project-authority`; the `trust` enum is not extended.
  Foreign text travels only inside an `untrusted` member, each string bounded to 256 bytes on a
  rune boundary with invalid UTF-8 replaced and control characters dropped, each list capped at
  64 entries, with `truncated` set when any bound applied; a foreign note whose divider or JSON
  metadata does not parse is `malformed` and carries no foreign text. `messages_url` and
  `Agent-Logs-Url` values are opaque text: no URL is fetched and `internal/gitnotes` imports no
  network package (invariant 7).

- **FPK-V0-040:** (proposed 2026-09-22, not accepted; experimental; decision 0355) `anchor` and
  `provenance` pass the same argparse stages and messages as the other `cem` actions, are listed
  after them, and reach `internal/gitnotes` only through the `cemcli.GitNotes` hook installed by
  the binary, so the CEM seams keep their dependency closure; with the hook absent both are an
  invalid choice. Both are labelled experimental in `cem --help`. Rollback: delete
  `internal/gitnotes/`, `cmd/corvint/cem_anchor.go` and its test,
  `internal/cem/cli/anchor_test.go`, the two `cemActions` entries, the hook and its dispatch
  case, the help lines, and these four clauses; anchors already written stay inert on
  `refs/notes/corvint` and are removed with `git update-ref -d refs/notes/corvint`.

- **FPK-V0-041:** (proposed 2026-09-23, not accepted; experimental; decision 0361) `corvint prove
  --export-bundle` is the only way a failure-reproduction bundle is made; no read command, and no
  `prove` call without the flag, ever creates one. The flag is admitted only with query mode
  (`--task TEXT [--limit N] [--budget-bytes N]`) or checkpoint mode (`--checkpoint FILE`); any
  other mode, a repeated flag, or the flag beside `--replay-bundle` exits 2 `invalid-arguments`.
  Export needs a clean worktree (no tracked or untracked change outside ignored paths), else exit 2
  `mixed-worktree`; HEAD must still be the exported commit and tree after the run, else exit 2
  `unsupported-prove-drift`. The bundle goes to stdout with exit 0, whether the recorded result is a
  receipt or a refusal. Export writes no file, ledger, index, or Git state; the caller redirects
  stdout and inspects the document before sharing it.

- **FPK-V0-042:** (proposed 2026-09-23, not accepted; experimental; decision 0361) The bundle is one
  canonical JSON object with version `corvint-failure-bundle/0`, `historical: true`, `tool: "prove"`,
  and `bundle_sha256`. It records the exact wrapped arguments after `prove` without `--root`
  or `--export-bundle` (`request.arguments`) and the mode (`request.mode`). It records `repository`:
  `object_format`, the HEAD `commit` and `tree`, and `blobs`, every distinct `path`/`blob_hash` pair
  the receipt cites. It records `engine`: `corvint_version`, `build`, and `prove_profile`. In
  checkpoint mode it records `inputs.checkpoint_document`, the caller's exact bytes. It records
  `original`, either `{exit: 0, receipt, receipt_sha256}` or `{exit: 2, error: {code, message}}`.
  The receipt is the one `prove` prints minus `proof.ledger`, and `receipt_sha256` is the SHA-256
  of its canonical bytes. The bundle has no member for the self-observation ledger, the local
  trace store, an index snapshot, the environment, the root path, or a timestamp. A recorded
  `--checkpoint` argument or refusal message may still name a local path. Replay never reads that
  path, and it does not compare `error.message`.

- **FPK-V0-043:** (proposed 2026-09-23, not accepted; experimental; decision 0361) Export is
  bounded and secret-screened. A bundle over 8 MiB exits 2 `bundle-bound-exceeded`. A bundle
  with any string value that matches `secretscreen.MatchString`, including the task text, a
  checkpoint byte, a refusal message, or a cited snippet, exits 2 `bundle-secret-detected` and
  writes nothing. Member names and numbers are wire vocabulary and are not screened. A checkpoint
  file that is unreadable or over 256 KiB exits 2 `unreadable-checkpoint-document`; one that is not
  UTF-8 exits 2 `unsupported-bundle-input`. `bundle_sha256` is the SHA-256 of the canonical bundle
  without that member. It detects an accidental or naive edit and is not a signature: anyone can
  recompute it.

- **FPK-V0-044:** (proposed 2026-09-23, not accepted; experimental; decision 0361) `corvint [--root
  PATH] prove --replay-bundle FILE` takes exactly that one flag and FILE, else `invalid-arguments`.
  It reruns `request.arguments` against this checkout's root through the same `prove` parser and
  `compileProof`. Checkpoint mode reads the frozen `inputs.checkpoint_document`, never the recorded
  path. Replay executes no command named in the bundle. It fetches nothing: object reads use the
  scrubbed Git environment with `GIT_NO_LAZY_FETCH=1`. It starts no process that outlives the call
  and writes no file, ledger, or learning state.

- **FPK-V0-045:** (proposed 2026-09-23, not accepted; experimental; decision 0361) Replay refuses
  with exit 2 and no stdout. It checks in this order and reports the first failure:
  1. `invalid-bundle`: FILE is unreadable, over 8 MiB, or not one canonical JSON object (one
     trailing LF allowed).
  2. `unsupported-version`: the version is not `corvint-failure-bundle/0`.
  3. `tampered`: `bundle_sha256` does not match.
  4. `invalid-bundle`: the bundle carries an unknown or mistyped member.
  5. `missing-input`: a required member for the mode is absent. This covers the historical
     marker, the arguments, the checkpoint bytes, the original receipt or refusal code, and a valid
     commit, tree, or blob id.
  6. `tampered`: `receipt_sha256` does not match, or `repository.blobs` is not exactly the sorted
     set of `path`/`blob_hash` pairs the original receipt cites.
  7. `incompatible-engine`: `corvint_version` or `prove_profile` differs from this binary. `build`
     is recorded and never compared.
  8. `missing-git-object`: the local object store lacks the commit, the tree, or a cited blob, or
     holds one as another object type.
  9. `drift`: HEAD's commit or tree is not the bundle's.
  10. `mixed-worktree`: the checkout is dirty.
  11. `invalid-bundle`: the arguments name a bundle flag or parse to another mode.
  12. `drift`: the rerun refuses `unsupported-prove-drift` (the checkout moved during a checkpoint
      replay) and the original did not.

- **FPK-V0-046:** (proposed 2026-09-23, not accepted; experimental; decision 0361) Replay compares
  `exit`, `error.code`, and the complete `receipt`, member by member. The exclusions are declared
  in advance and listed in every report as `excluded`:
  - `error.message`: it may name checkout-local paths.
  - `proof.ledger`: local ledger state, never bundled.

  Nothing else is excluded. The query packet's `learning` members describe the local trace store,
  a non-Git input, so a divergence confined to them names that store, not Git content. The report
  is canonical JSON with `profile: "corvint-failure-replay/0"`, `mutates: false`, `bundle_sha256`,
  `mode`, `repository.commit`/`tree`, `excluded`, `differences`, and `outcome`:
  - `reproduced`, exit 0, when `differences` is empty.
  - `diverged`, exit 1, otherwise. `differences` lists the first 64 differing member paths in key
    order.

  The report never embeds the replayed receipt.

- **FPK-V0-047:** (proposed 2026-09-23, not accepted; experimental; decision 0361) Bundles and
  replay reports are visibly historical: both carry `historical: true`. Neither carries the
  `falsifiable-packet/0` profile, so neither is a fresh `prove` receipt, CEM, attestation, or
  verification result.

- **FPK-V0-048:** (proposed 2026-09-23, not accepted; experimental; decision 0361) Existing
  verification, authority, promotion, and learning paths reject historical documents.
  `prove-observe` exits 2 `invalid-proof-document` on any document that has a `historical`
  member, whatever its value, including `null`. It refuses a bundle and a replay report on both the profile and the marker, and it
  appends no ledger row. No other command reads `prove` stdout. A person who extracts
  `original.receipt` by hand holds a historical record under the bundle's commit; this contract
  does not make that copy fresh.

- **FPK-V0-049:** (proposed 2026-09-23, not accepted; experimental; decision 0361) Non-goals:
  - bundling impact, change, CEM, verify-cem, or `--mutate` results;
  - replaying on a dirty or different checkout;
  - signing, uploading, fetching, or sharing bundles;
  - executing recorded commands;
  - a daemon;
  - any learning from bundles.

  Rollback, which removes both paths and leaves `prove` output unchanged; exported bundles become
  inert files:
  - delete `cmd/corvint/prove_bundle.go` and its test;
  - restore `parseProveInvocation`/`runProve` at the `main.go` dispatch;
  - restore `readCheckpointDocument` in `compileCheckpointProof` and join
    `decodeCheckpointDocument` back into it;
  - drop the `historical` condition in `proofCounts`;
  - remove the help lines, these nine clauses, and decision 0361.

The mutation runner FPK-V0-028 prototypes (`internal/liveverify/mutate`) is shared, since
decision 0353, with the `cem discriminate` hunk witness governed by `TCQ-V0-055..058` in
[`test-claim-qualification-v0.md`](test-claim-qualification-v0.md); it is no longer a
prove-only prototype, and its `Report.Survivors` export is additive. FPK-V0-028's own row shape,
its experimental label, and its 19-of-20 replay acceptance are unchanged and remain `NOT_RUN`.

- `FPK-V0-053`: (accepted, decision 0515; experimental)
  A pure, read-only library projection MUST return every supplied parsed patch hunk ranked
  lexicographically by AI-authored, unwitnessed, then uncovered. Each factor MUST have a value
  in `{yes,no,unknown}` and a citation identifying its source, revision, object/digest, path and
  hunk where applicable, or an explicit missing/ambiguous/stale-input reason. For each factor,
  `yes` precedes `unknown`, which precedes `no`. Ties MUST use path, new-range start/count,
  old-range start/count, hunk ID, then original input ordinal, all ascending. Factors describe
  review priority, never authority, correctness, test success or promotion.
- `FPK-V0-054`: (accepted, decision 0515; experimental)
  Authorship MUST be derived only from already-read, target-commit-bound `refs/notes/ai`
  authorship/3.0.0 note bytes with a pinned note blob. For added hunk lines, a recognized
  prompt/session attestation on at least one added line means AI-authored `yes`;
  only explicit human attestations with a matching metadata human record on every
  added line mean `no`. Missing notes, malformed/oversized notes and deletion-only hunks mean
  `unknown`. Paths containing spaces, tabs or newlines MUST be double-quoted; malformed or
  ambiguous path lines (including unquoted leading whitespace), empty quoted paths and paths
  without attestations MUST make the note unknown, even with a following valid human attestation.
  Omitted lines, unrecognized records and conflicting human/AI attestations mean
  unknown line authorship; when no other line establishes AI authorship, the factor MUST be
  `unknown`, otherwise its citation MUST disclose the remaining line uncertainty.
  Notes remain untrusted `repository-history`, never project authority; commit
  trailers and file listings alone MUST NOT infer line authorship. A real committed fixture
  without a Git AI note MUST report unknown authorship.
- `FPK-V0-055`: (accepted, decision 0515; experimental)
  The unwitnessed factor MUST cite a matching CHANGE path obligation in an already-read
  `corvint-witness/0` report bound to the exact base/target commits. `UNPROVEN` means `yes`;
  `CLOSED` means `no` only with a closing witness attached to this hunk; `NOT_RUN`, missing,
  ambiguous or mismatched reports mean `unknown`. This is obligation closure, not an exercising
  test. The uncovered factor MUST use a caller-verified CEM bound to the same base/target and
  patch digest, with exactly one matching hunk and its explicit coverage witness. It is `yes`
  if any AI-attested added line lacks observed coverage, or, when no AI lines are known, if
  any added line lacks it; it is `no` only when all those lines are covered. Missing coverage,
  deletion-only hunks, invalid bindings and ambiguous hunk mappings mean `unknown`. Coverage
  remains a caller-reported observation and cannot close an independent witness obligation.
- `FPK-V0-056`: (accepted, decision 0515; experimental)
  The projection MUST take already-read inputs, perform no filesystem, Git, network, trace or
  test-execution operations, and leave caller inputs unchanged. It MUST retain unknowns even
  when another factor is known. The prototype owns no CLI/wire change or persistent state.

- `FPK-V0-920`: (experimental under the standing lane auto-accept (2026-10-31); V1-3042) a `prove`
  worktree status read that fails because its fixed Git deadline elapsed while the command's own
  context was still live MUST refuse with exit 2 and `code` `repository-probe-timeout`, message
  `Git worktree status read exceeded its 10-second deadline`, not `unsupported-prove-history`; every
  other status failure keeps `unsupported-prove-history`. This holds at each status read: the
  opening and closing reads of `compileProof`, the `cem` mode's closing read, the bundle
  clean-worktree check and the checkpoint closing read. The status child stays hermetic: its
  environment is complete, so a caller's `GIT_DIR`, `GIT_INDEX_FILE` or staged entries never reach
  it. Non-goals: widening the deadline. Failure modes: none new; the refusal stays exit 2 with no
  stdout. Evidence: `TestProveStatusDeadlineRefusesWithTheTimeoutCode`. Rollback: map the timeout
  back to `unsupported-prove-history`.

- `FPK-V0-740`: (experimental under the owner's standing auto-accept (2026-11-01); V1-2382) A Go
  mutant run of a single claim (the `Judge` path, or a claim the grouped path re-runs alone) whose
  test binary go test's own `-timeout` alarm ended (`panic: test timed out after T`), with no test
  function's `fail` event reported first, MUST NOT count as a kill. The runner reports it as the
  per-run limit, exactly as its own per-run kill under `FPK-V0-142`: the claim is
  `BUDGET_EXCEEDED` with `detail` `per-run limit of T reached after N of M mutants`, keeping the
  mutants already judged. A function that failed before the alarm still kills the mutant, including
  through a subtest's `fail` event, which counts against its top-level function even when that
  function then hangs and reports no result of its own. A grouped package run that the alarm ends is not judged as a whole: claims whose functions all
  passed are credited from it, and the hung claim has no outcome and is re-run alone under this
  rule. Decision (2026-11-01): the alarm fires `runGrace` before the runner's own kill, so before
  this rule the same overrun was a kill or `BUDGET_EXCEEDED` depending on which deadline came
  first, and on a loaded host a passing mutant can outlast a limit its baseline met; an overrun is
  missing evidence (invariant 2), not a behavioural kill. Non-goals: crediting a hang-only mutant,
  such as one that makes a loop never end, as a kill (`CORVINT_MUTATE_TEST_BUDGET` raises the
  limit); the Python and Ruby runners. Failure modes: a mutant that only hangs now ends the claim
  `BUDGET_EXCEEDED` rather than `FALSIFIABLE`. Evidence:
  `TestFPKV0740MutantAlarmIsNotAKill`, `TestFPKV0740GroupedMutantAlarmIsNotAKill`. Rollback:
  remove `alarmEnded` and its two calls; the alarm's package `FAIL` line then scores a kill again.

V1-0408 implementation plan and limits (accepted, decision 0515):
`internal/revieworder` owns the experimental pure join over `internal/cem/patch`,
`internal/cem/wire`, `internal/witness`, and Git AI note bytes. Parsing follows the upstream [authorship/3.0.0 standard](https://github.com/git-ai-project/git-ai/blob/0670e7ef27590af0e8ff5409267f3f4b09b8fcb4/specs/git_ai_standard_v3.0.0.md)
fetched on 2026-10-10: bare legacy prompt hashes, session/trace keys and known-human keys
require matching metadata records. Parsing is bounded by
`gitnotes.MaxNoteBytes`; no per-line expansion of foreign note ranges is needed. The caller
supplies already-read immutable inputs and CEM verification; this library does not verify Git
objects or execute tests. A path-level witness cannot prove a line was exercised. The existing
file-only provenance row is insufficient to rank lines, so the join consumes the original note
bytes rather than treating an absent row as human authorship. Failures remain per-factor unknowns.
Missing witness and CEM inputs use the factor-detail reasons `witness-not-supplied` and
`cem-not-supplied`, respectively; these are projection reasons, not CLI failures.
Acceptance uses deterministic ranking, source-binding, conflicting/missing-input and nonmutation
unit fixtures, plus a real missing-note commit. Rollback removes the new internal package and
its tests; existing provenance, witness, CEM and command behavior are unchanged. Owner acceptance
remains unresolved and is required before promotion; local tests establish only this prototype.

## Simpler baseline and why it is insufficient

Re-reading the cited file from the index and comparing hashes would be cheaper, but it would check
the claimant against itself. The falsifier's value is that it consults an authority the packet
did not produce; Git is that authority for a citation of committed content.

## Trust boundary and resource limits

Git runs with a scrubbed environment, the FPK-V0-052 neutralizing options, a 30-second deadline per call, and one
`cat-file --batch` for all cited paths, whose output is bounded at 64 MiB; exceeding the bound is a
typed failure. Paths that cannot be framed by the LF-delimited batch protocol are never sent.
Python blobs are tokenized, never executed. Under `--mutate` the only writes are to a temporary
directory the runner removes and a temporary build cache the command removes; the sandbox of
FPK-V0-014 enforces this against the cited tests themselves, keeps the export read-only to them,
denies them the network and signals to outside processes, and their process group is killed
after every run. Each `go test` runs offline with output bounded at
64 KiB, and the whole row is bounded by a ten-minute budget. The attestation key is read once, bounded at 16 KiB,
and the command never generates one. Otherwise nothing is written. No network, daemon, or embedding
is involved.

## Non-goals and authority

The verdict is not an authority and does not alter the embedded packet's `coverage` block, which
remains the wrapped contract's number. `prove` runs no test unless `--mutate` is given, and then
only in an exported temporary copy; it does not type-check or bind
identifiers, does not check that an import path names the changed file's package, does not verify
CEM bindings, and does not decide relevance: a
`PASS` says the cited content exists where the row says it does, not that it answers the task. The
falsification rate of FPK-V0-016 is a count over what `prove-observe` was given, not a measurement
of the repository's claims; it says nothing about proofs nobody recorded. A
`verifier-accepts` `PASS` restates the CEM contract: structural integrity and mapping
completeness, never that the evidence semantically supports the hunk. No adapter or hook calls
`prove`. (Proposed, FPK-V0-020..026) A checkpoint verdict is not a completeness or correctness
claim about the caller's task: `unchanged` says a cited handle still matches Git, not that the
task is on track, and rehydrating a `critical` selector is not a claim that the model read or
retained it. It is also not a claim about undeclared handles: a binding instruction file added
since the checkpoint was written, and never cited in it, is not flagged by this verb — the caller
reruns `context`/`query` at the current revision to discover it.
The FPK-V0-030 CEM attestation binds who signed a map to its bytes; it is not a verdict on the map,
does not run the CEM verifier, and is not a build-provenance claim. Corvint evidence is not mapped
onto SLSA, SPDX, or CycloneDX predicates: those schemas describe how an artifact was produced, not
why context was judged relevant, and a consumer reading a Corvint judgement through such a field
would read a claim Corvint never made.

The FPK-V0-032 trust class is a refusal keyed on the label, not a verdict on the label or on
relevance: `prove` does not verify that a row's `authority` is true, so a row a forged packet
labels `syntax` is `repository-content` by label. The `query` and `impact` wires carry no `trust`
member (GPK-V0-002), and an `external` section row (`internal/extevidence`) is outside
`proof.rows` in v0.

The FPK-V0-033 `cem/v1` predicate is not an OpenSSF generation attestation. It binds a map to its
bytes, base revision, and patch. It names no generator, agent, model, prompt, context input,
invocation, time, or approval. The FPK-V0-051 comparison below was made on 2026-09-23 against the
fetched sources FPK-V0-051 pins ("OpenFab" is the `openfab/generation` v0.1 draft that ossf/tac
issue 628 links; "agentattest" is predicate v1). Adopting any draft field later takes a new URI.

| Concept | OpenFab v0.1 | agentattest v1 | `cem/v1` | Status |
|---|---|---|---|---|
| Statement layer | in-toto Statement v1 `_type`, `subject`, `predicateType`, `predicate` | same | same | aligned with both (confirmed) |
| Subject | `[{"name","digest":{"sha256"}}]` | `[{"name","digest"}]` | one ResourceDescriptor `name`, `digest.sha256` naming the map | aligned shape (confirmed); the subject is the map, not the generated files |
| Envelope | DSSE-style, not DSSE: `payload_type`, `payload_sha256`, `statement` in clear, signatures over canonical statement bytes with no PAE, `signatures[].keyid` a `did:key`, extra `algo` and `role`; the draft says v0.2 intends standard DSSE | DSSE (`application/vnd.in-toto+json`, PAE) via go-securesystemslib, Sigstore/Fulcio certificate identities | DSSE `payload`, `payloadType`, `signatures[].keyid`, `signatures[].sig`, PAE, Ed25519 raw key, `keyid` the sha256 of the raw public key | aligned with agentattest and DSSE `envelope.md`; deviation from OpenFab v0.1: by the documented shapes, a DSSE reader finds no `payload` in an OpenFab envelope and an OpenFab reader finds no `statement` in a DSSE one |
| `predicateType` | `https://open-fab.ai/attestation/generation/v0.1` (its JSON schema's `$id` says `https://openfab.ai/...`, an inconsistency inside the draft) | `https://agentattest.dev/predicate/v1` | `https://corvint-context.dev/attestation/cem/v1` | deviation by design: a different predicate about a different subject |
| Member-name case | snake_case (`spec_ref`, `prompt_sha256`, `acceptance_passed`) | camelCase (`baseCommit`, `startedAt`) | camelCase in-toto names (`gitCommit`) | matches agentattest and in-toto; deviates from OpenFab |
| Base revision | none | `repo.baseCommit` (40 or 64 hex), `repo.headCommit` | `base.digest.gitCommit` (in-toto DigestSet key) | concept aligned with agentattest, name deviates; `cem/v1` keeps the in-toto ResourceDescriptor form |
| Changed content | `generated[]` `{path, lines, sha256, author}` per file or range | `changes` `{filesChanged, insertions, deletions}` counts | `patch.digest.sha256` over the whole patch; per-hunk spans stay in the map | deviation: no per-file attribution in the predicate and no ai/human `author` |
| Specification reference | `spec_ref`, the product spec the artifact fulfils (`id#vN`) | none | `spec`, the CEM wire spec of the map (for example `cem/0.2`) | not aligned: same word, different meaning |
| Generator, agent, model | `builder{id,base}`, `agent{did,base,model,id?,tools?}` | `agent{name,version,invocationKind,declaredIdentity?}`, `model{provider,modelId,...}` | absent | deviation by design: Corvint does not know which agent wrote the change |
| Prompt and context inputs | `prompt_sha256`, `params`, `materials[]{uri,sha256?}` | `materials[]{type,uri,digest}` | absent | deviation: the context packet is not bound in v0 |
| Times | `timestamp` | `timestamps{startedAt,finishedAt}` | absent | deviation: a time would break byte-reproducible emission |
| Acceptance or verification | `acceptance_passed`, `acceptance[]{id,check,must_pass,passed}` | `verificationLevel`, `evidence[]` | absent from the predicate; the FPK-V0-015 proof statement on line 1 carries the verdicts | deviation: the proof is a separate statement |
| Human approval | `signoffs[]{did,name,timestamp}` | `humanApproval` (required) | absent | deviation |
| Map size | none | none | `size` | Corvint-only member |

The FPK-V0-037 to FPK-V0-040 notes surface does not push, fetch, or merge notes refs, does not
replace or remove an anchor, does not adopt the Git AI format as Corvint's own, does not verify
that a Git AI note or trailer is true, and does not feed any provenance row into `query`, `prove`,
ranking, learning, or authority in v0. A verified anchor proves which committed bytes a pointer
names, not that the change they describe is correct.

The FPK-V0-041 to FPK-V0-049 failure bundle is a local reproduction aid, not evidence. The bundle
does not sign, upload, fetch, or share anything. It does not reproduce a dirty worktree or a
different commit, and it does not execute a recorded command. Its members are not fed to ranking,
learning, authority, or promotion. A `reproduced` report says that this binary, at this commit,
recomputed the recorded result. It does not say that the result was right, and it is not fresh
verification.

## Failure modes

| Mode | Observable behaviour |
|---|---|
| Git missing or HEAD unresolvable | exit 2, `unsupported-prove-revision`, no stdout |
| Worktree or HEAD changes mid-run | exit 2, `unsupported-prove-drift` |
| `cat-file` fails, output over bound, or stream unreadable | exit 2, `unsupported-prove-history` |
| Cited path dirty or unframable | row `NOT_RUN`; result `unproven` |
| Cited blob absent, replaced, or line out of range | row `FAIL`; result `failed` |
| (FPK-V0-032) Row whose `authority` derives a tainted trust class (`external-provider`, `tool-output`, or an unlisted label) | row keeps falsifier `none` and `NOT_RUN`, `refusal` names the row; result `unproven` |
| Packet with only vocabulary rows | every row `history-consistent`/`PASS` when its citation resolves; `state: CITED` when the packet was `READY` |
| Citing Go blob does not parse, or the claimed import or identifier is not on the cited line | row `FAIL`; result `failed` |
| Declaring blob lacks the named top-level declaration | row `FAIL`; result `failed` |
| Import or reference row for a path that is neither Go, Python, nor a web language | row falls through to the authority table; `syntax` gets `history-consistent` |
| Python blob does not tokenize, or no import on the cited line binds the claimed module | row `FAIL`; result `failed` |
| Web blob has no statement with the claimed specifier spanning the cited line, the identifier is not on it, or the declaring blob lacks the top-level declaration | row `FAIL`; result `failed` |
| Test-convention row without `--mutate` | row `test-kills-mutant`/`NOT_RUN`, no `detail` |
| Every mutant survives the cited test | row `FAIL` with the runner's `detail`; result `failed` |
| Every mutant fails to build | row `NOT_RUN` with `detail`; result `unproven` |
| Cited test blob absent or replaced at the packet revision | row `FAIL` without running anything |
| Map bytes change between the row read and the verifier's read | exit 2, `unsupported-prove-drift` |
| Nothing mutable, budget exhausted, baseline red, or dependencies offline | row `NOT_RUN` with `detail` |
| Mutation row reached after the invocation's thirty-minute budget | row `NOT_RUN` with `detail` `invocation mutation budget exhausted before this row` |
| Mutation runner cannot export or write its temporary copy | exit 2, `unsupported-prove-mutation` |
| Mutation runner is unavailable after an attempted row | row `NOT_RUN`; `witness.status: NOT_PRODUCED`, reason `mutation-runner-unavailable` |
| Mutation attempt yields no attributable Go kill | `witness.status: NOT_PRODUCED`; no mutant, test, revision, or observed-kill field is invented |
| (FPK-V0-057) `--mutate` affected-test claim in a language with no mutation engine, such as minitest over `.rb` | row `NOT_RUN`, falsifier `none`; `witness: {"status":"UNSUPPORTED","reason":"mutation-language-unsupported"}`; `detail` names the language; nothing runs |
| `--mutate` outside impact or change mode, `--attest=VALUE`, `--base` with paths, or a repeated flag | exit 2, `invalid-arguments` |
| Range changes over 100 paths or 1 MiB of names | exit 2, `unsupported-prove-history` |
| Affected-plan graph cannot be built in change mode | exit 2, `unsupported-prove-affected` |
| Affected-test row for a test in a language neither runner mutates, a changed test, or a test that is the changed path | row `none`/`NOT_RUN`; result `unproven` |
| Affected-test row whose test is not a blob at the packet revision | row `FAIL` without running anything |
| Changed path reached only by tests that let its mutants survive | `paths` entry with empty `covered_by`; one failed result for the path |
| Changed path pinned by one reached test among many that do not | `paths` entry naming the test in `covered_by`; one proven result, no failed result; the `FAIL` rows stay in `proof.counts` |
| Range diff, changed-path list, or `cat-file` stream past its byte bound | exit 2, `unsupported-prove-history`, read stops one byte past the bound |
| Attestation key missing, oversized, not PKCS#8, or not Ed25519 | exit 2, `attest-key-unavailable` |
| (FPK-V0-030) Bytes given to `CEMStatement` are not a CEM, or the name is empty | error; no statement |
| (FPK-V0-030) CEM envelope signature, `_type`, `predicateType`, subject count, or subject/predicate agreement fails | `VerifyCEM` error; no claim returned |
| (FPK-V0-015, FPK-V0-030) Validly signed envelope, signature object, or statement repeats a member name or carries a case variant of a defined member name | `Verify` or `VerifyCEM` error; no claim returned; undefined statement and signature members are ignored |
| (FPK-V0-030) Validly signed claim with a sha256 that is not 64 lowercase hex digits, a negative size, or an empty name or spec | `VerifyCEM` error, with or without bytes; no claim returned, never `NOT_RUN` |
| (FPK-V0-030) Supplied CEM bytes differ from the signed sha256 or size | `VerifyCEM` error; no claim returned |
| (FPK-V0-030) No CEM bytes supplied | signed claim returned with status `NOT_RUN`, reason `cem-bytes-not-supplied` |
| (FPK-V0-031) `--attest-cem=VALUE`, repeated, or outside CEM mode; verify mode missing, empty, repeated, or unknown flag | exit 2, `invalid-arguments` (since V1-1278 `--attest-cem` in any form is an unrecognized argument, `CEM-V1-218`) |
| (FPK-V0-050) `--attest-cem-v1=VALUE`, repeated, given with `--attest-cem`, or outside CEM mode | exit 2, `invalid-arguments`, nothing on stdout (since V1-1278 `--attest-cem-v1` in any form is an unrecognized argument, `CEM-V1-218`) |
| (FPK-V0-031) Verify public key missing, over 16 KiB, not one PKIX PEM block, or not Ed25519 | exit 2, `attest-public-key-unavailable` |
| (FPK-V0-031) Verify envelope unreadable, non-regular, changed while opening, or over 8 MiB | exit 2, `attest-envelope-unavailable` |
| (FPK-V0-031) Envelope fails any `VerifyCEM` check other than the byte comparison | exit 2, `attest-verification-failed` |
| (FPK-V0-031) `--cem` bytes differ from the signed sha256 or size | exit 2, `attest-cem-mismatch` |
| (FPK-V0-031) `--cem` path absolute, climbing, unreadable, non-regular, changed while opening, or over the map bound | exit 2, `map-unavailable` |
| (FPK-V0-031) Verify without `--cem` | exit 0, `status: NOT_RUN`, `reason: cem-bytes-not-supplied` |
| CEM map rejected by the verifier | every `supported`/`mechanical` row `FAIL`; `state: REJECTED` |
| Basis evidence stale, deleted, or ambiguous at the target | that hunk's row `FAIL` |
| CEM verifier inputs missing or map unreadable, non-regular, or changed while opening | exit 2 with the verifier's own code, no stdout |
| `prove-observe` stdin is not a `prove` document, or its counts are malformed | exit 2, `invalid-proof-document`, no ledger change |
| Ledger unreadable or without `proof` rows | `proof.ledger` absent; verdicts unaffected |
| Python test row without `--mutate` | row `test-kills-mutant`/`NOT_RUN`, no `detail` |
| `python3` absent, or pytest not importable by it inside the sandbox | row `NOT_RUN` with `detail` `python3 is not available` or `pytest is not available to python3` |
| Python mutant does not parse, pytest cannot collect it, or the per-run timeout ends its run | mutant neither killed nor survivor, counted in `detail`; a row where every mutant is such is `NOT_RUN` |
| Python baseline red, uncollectable, over the timeout, refused by pytest as a usage error, or missing a dependency | row `NOT_RUN` with `detail` |
| Test row of one language claiming a changed path of another | row `none`/`NOT_RUN` |
| (FPK-V0-069) RSpec runner absent, unable to start in the sandbox, or missing gems offline | row `NOT_RUN`, `detail` names the cause, witness `UNSUPPORTED` `ruby-runner-unavailable` |
| (FPK-V0-069) RSpec baseline red, unloadable, empty, over the timeout, or without a report | row `NOT_RUN`, `detail` names the cause, witness `UNSUPPORTED` `ruby-baseline-unusable`; the `mutation` record keeps the baseline receipt |
| (FPK-V0-069) Ruby mutant that does not load, or whose run the per-run timeout ends | mutant `unloadable` or `timed-out` with its receipt, never killed nor survived; counted in `detail` |
| (FPK-V0-069) A mutant loaded lazily inside an example raises `SyntaxError` or `LoadError` | mutant `unloadable`, never killed |
| (FPK-V0-069) Host `~/.rspec` or XDG RSpec options (`--dry-run`, filters) | not read: every run names the export's options file, which holds only the revision's `.rspec` and `.rspec-local` |
| (FPK-V0-074) Named-source selector without `--mutate`, with `--attack-tests`, in task mode, malformed, out of bounds, naming a test file or a non-`.rb` source, or an example without a line | exit 2 `invalid-arguments` |
| (FPK-V0-075) Cited example lines that select no example | row `NOT_RUN`, witness `UNSUPPORTED` `ruby-baseline-unusable`, `detail` `spec file runs no examples: SPEC:L...` |
| (FPK-V0-077) Cited spec file absent at the packet revision | row `FAIL`, witness `NOT_PRODUCED` `mutation-input-unavailable` |
| (FPK-V0-078) `--mutate-runner` without `--mutate`, repeated, unreadable, oversized, or not one valid `corvint-rbmutate-container/0` object | exit 2 `invalid-arguments` |
| (FPK-V0-078) Workspace not a directory, CLI not a regular file or digest mismatch, export over the copy bound, prefix refused by the rspec profile, or CLI that does not start | row `NOT_RUN`, witness `UNSUPPORTED` `ruby-runner-unavailable`, fixed `detail` |
| (FPK-V0-078) Workspace that resolves to the repository root, under it (directly or through a link), or above it | row `NOT_RUN`, `ruby-runner-unavailable`, `detail` `the container workspace is inside or contains the repository`; no run directory created |
| (FPK-V0-078) Container CLI larger than the runner's 256 MiB executable bound | row `NOT_RUN`, `ruby-runner-unavailable`, `detail` `the container executable exceeds the runner's 256 MiB bound`; the file is never read whole |
| (FPK-V0-080) Report the runner's parser rejects, or whose observation is incomplete (for example passed examples only with `failure_count` 1 and exit 1) | baseline `NOT_RUN` `ruby-baseline-unusable`; mutant `unadmitted`, never killed or survived; `runner_receipt.report_error` `report-unparsed` or `observation-incomplete` |
| (FPK-V0-080) Containerised run whose runner receipt is not admitted, or whose disposable copy cannot be set up | no verdict: `NOT_RUN` at the baseline, `unsupported-prove-mutation` at a mutant |
| (FPK-V0-080) Runner refuses a containerised run after it exits (pinned input changed) | mutant `unloadable`, never killed or survived |
| (FPK-V0-068) Changed `.rb` source that does not lex, or a range with no site | row `NOT_RUN`, witness `NOT_PRODUCED` `mutation-input-unavailable` or `no-mutant-in-range` |
| Checkpoint document missing, unreadable, non-regular, changed while opening, or over 256 KiB | exit 2, `unreadable-checkpoint-document`, no stdout |
| Checkpoint document fails schema or canonical-JSON validation | exit 2, `invalid-checkpoint-document`, no stdout |
| Checkpoint `handles` or `critical` count over 256 | exit 2, `checkpoint-bound-exceeded`, never truncated |
| (Proposed) `--checkpoint` combined with `--task`/`--cem`/`--base`/`--mutate`, or any other rejected argument | exit 2, `invalid-arguments`, no stdout, in either argv order (`--task` first the query argument allowlist refuses it, `--checkpoint` first the branch's own check does; on the pre-change binary `parseImpactArguments`) |
| Checkpoint `repository.object_format` differs from the current repository's | exit 2, `object-format-mismatch`, after the index build and before any handle verdict or per-handle `cat-file` call |
| Checkpoint verdicts cannot be encoded, or the stdout write fails | exit 2, `output-failed`; not a refusal; stdout MAY hold a partial document |
| `critical` selector on a handle whose verdict is not `unchanged`/`blob-changed` | `critical_missing` with that handle verdict as reason and a recovery operation; no row lookup |
| Checkpoint names a repository or HEAD Git cannot resolve | exit 2, `unsupported-prove-revision` |
| Checkpoint's whole-tree `git ls-tree` read fails or passes the 64 MiB bound | exit 2, `unsupported-prove-tree` |
| Checkpoint handle names a directory or a gitlink | `unsupported`, never `path-deleted` |
| Checkpoint handle names a symlink (mode `120000`) | judged as a blob: `unchanged`/`blob-changed`; never a refusal |
| Checkpoint handle path is not normalized or bears LF/CR | `unframable`; never sent to Git |
| `critical` selector's `kind`/`id` no longer resolve at an admitted path | `critical_missing`, reason `selector-unresolved`; handle verdict unchanged |
| `critical` selector whose `path` occurs in no `handles` entry | `critical_missing`, reason `handle-undeclared`; no row lookup; not a refusal |
| `critical` selector's `path`/`kind`/`id` match more than one current row | every match rehydrated in the clause's order; `line` refreshed from the first |
| Checkpoint index build fails with a code-less `contextindex` error | exit 2, `unsupported-prove-index`, `Build`'s message kept as `error` in a fresh error that does not unwrap to `*contextindex.Error` |
| Checkpoint `verification` row carries a command string | echoed as an attributed prior observation; never executed |
| `.corvint/index/` snapshot present or absent at `prove --checkpoint` | no observable difference; the index is always built; no cache-metadata member is emitted |
| `prove --checkpoint` against a repository with a populated self-observation ledger | no `proof.ledger` member is emitted; checkpoint output is unaffected by ledger content |
| (FPK-V0-034) `cem/v1` statement with a malformed base or patch digest, a subject unequal to the predicate `cem`, a repeated or case-variant member, another `_type`, or an unknown `predicateType` | `VerifyCEMPredicate` refuses; CLI exit 2, `attest-verification-failed` |
| (FPK-V0-034) `cem/v1` `--cem` bytes match the signed digest and size but are not a CEM or carry another `baseRevision`, `patchSha256`, or `spec` | refused, never as a byte mismatch; CLI exit 2, `attest-verification-failed` |
| (FPK-V0-034) `cem/v1` verify without `--cem` | exit 0, `status: NOT_RUN`, signed `baseRevision` and `patchSha256` reported; superseded by V1-1278 (`CEM-V1-218`): every `cem/0` or `cem/v1` envelope is CLI exit 2, `attest-verification-failed` |
| (FPK-V0-035) Interop reader given an extra, repeated, or case-variant envelope or statement member, another key, a changed payload, another `predicateType`, a subject unequal to `cem`, or changed map bytes | error, no claim |
| `cem anchor` map untracked, absent from HEAD, or staged/modified | exit 2 `anchor-map-uncommitted` or `anchor-map-dirty`; no ref moves |
| `cem anchor` map blob missing from the object database | exit 2 `anchor-blob-unavailable`; no ref moves |
| `cem anchor` target already carries a different `refs/notes/corvint` note | exit 2 `anchor-note-conflict` with a guided hint; the note is never replaced |
| `refs/notes/corvint` note forged, unknown member, or pointing at changed bytes | `cem-anchor-note` row `malformed`, `path-mismatch`, `blob-unavailable`, or `digest-mismatch`; never `verified` |
| `refs/notes/ai` note without a `---` divider or with unparseable metadata | `git-ai-authorship-note` row `malformed`; no foreign text emitted |
| Foreign note or trailer text over 256 bytes, invalid UTF-8, or with control characters | bounded, replaced, and stripped inside `untrusted`; `truncated: true` |
| `prove --export-bundle` with impact, change, CEM, verify-cem, a repeated flag, or `--replay-bundle` | exit 2 `invalid-arguments`; no bundle |
| `prove --export-bundle` on a dirty worktree, or HEAD moves during export | exit 2 `mixed-worktree` or `unsupported-prove-drift`; no bundle |
| Bundle over 8 MiB, or any string value matching the secret screen | exit 2 `bundle-bound-exceeded` or `bundle-secret-detected`; no bundle |
| Checkpoint to bundle unreadable, over 256 KiB, or not UTF-8 | exit 2 `unreadable-checkpoint-document` or `unsupported-bundle-input` |
| Bundle unreadable, non-canonical, over 8 MiB, with unknown members, or with arguments that name a bundle flag or another mode | replay exit 2 `invalid-bundle` |
| Bundle of another version, or whose `bundle_sha256` or `receipt_sha256` does not match | replay exit 2 `unsupported-version` or `tampered` |
| Bundle lacking the historical marker, arguments, checkpoint bytes, original result, or valid Git ids | replay exit 2 `missing-input` naming the first absent member |
| Bundle from another Corvint version or `prove` profile | replay exit 2 `incompatible-engine` |
| Checkout lacking the bundle's commit, tree, or a cited blob | replay exit 2 `missing-git-object`; nothing is fetched |
| Checkout at another commit or tree, moved during a replay, or dirty | replay exit 2 `drift` or `mixed-worktree` |
| Recomputed result differs in `exit`, `error.code`, or the receipt outside `proof.ledger` | replay exit 1, `outcome: "diverged"`, at most 64 `differences` |
| A bundle, replay report, or any `historical` document given to `prove-observe` | exit 2 `invalid-proof-document`; no ledger row |

### Further named codes and witness reasons

`prove` and `prove-observe` emits the kebab-case codes below (decision 0100). Each row cites the
first emitting site and quotes the message returned there or states the condition checked there,
which is the whole of what the row asserts.

| Code | First emitting site | At the cited site |
|---|---|---|
| `attest-failed` | `cmd/corvint/prove.go:958@1506ae7d` | "cannot build the in-toto statement", or at the signing site "cannot sign the DSSE envelope" |
| `invalid-mutation-claim` | `cmd/corvint/prove.go:1431@bd8d0b17` | witness `NOT_PRODUCED` reason when the row reason names no recognizable test-claim target; the row is `FAIL` with detail "unrecognized test claim" |
| `mutation-budget-exhausted` | `cmd/corvint/prove.go:1232` | witness `NOT_PRODUCED` reason for an unjudged mutant row reached after the invocation mutation budget context has ended while the parent context has not; the row is `NOT_RUN` |
| `mutation-input-unavailable` | `cmd/corvint/prove.go:1434@d744f811` | witness `NOT_PRODUCED` reason when a cited path is dirty (row `NOT_RUN`), the cited test blob is not at the cited path (row `FAIL`), or, after a kill, the changed blob or checkout revision is missing or the reported witness has no operator, no killing test, or an empty span |
| `no-mutant-in-range` | `cmd/corvint/prove.go:1445@729b7f04` | witness `NOT_PRODUCED` reason when the range changed no lines of the claimed path; the row is `NOT_RUN` |
| `no-replayable-kill-observed` | `cmd/corvint/prove.go:1480@95b0adb8` | witness `NOT_PRODUCED` reason when the Go mutation report verdict is not killed or carries no witness, and the runner-unavailable case did not apply |
| `mutation-language-unsupported` | `cmd/corvint/prove_unsupported.go:9` | witness `UNSUPPORTED` reason (FPK-V0-057) on an `affected-test` row under `--mutate` whose test and changed source one non-Go, non-Python affected-selection provider owns; the row stays `NOT_RUN` with falsifier `none` |
| `observation-failed` | `cmd/corvint/prove_observe.go:64` | `prove-observe` could not append the `proof` row to the self-observation ledger; the message is the append error text and the exit is 2 |
| `ruby-baseline-unusable` | `cmd/corvint/prove_rb.go:16` | witness `UNSUPPORTED` reason (FPK-V0-071) when the RSpec baseline could not pass unmodified; the row is `NOT_RUN` |
| `ruby-mutation-witness-not-produced` | `cmd/corvint/prove_rb.go:14` | witness `NOT_PRODUCED` reason (FPK-V0-071) on every Ruby row the engine judged, whatever its verdict |
| `ruby-runner-unavailable` | `cmd/corvint/prove_rb.go:15` | witness `UNSUPPORTED` reason (FPK-V0-071) when no RSpec runner or no sandbox could start; the row is `NOT_RUN` |
| `python-mutation-witness-not-produced` | `cmd/corvint/prove.go:1452@b4d82985` | witness `NOT_PRODUCED` reason set on every row whose claimed changed path ends in `.py`, whatever the Python mutation verdict |

## Acceptance evidence and traceability

| Requirement | Implementation | Evidence |
|---|---|---|
| FPK-V0-001 | `runProve`, no `observeUnsupported` call on the prove path | `TestProveEmbedsTheQueryPacketUnchangedAndWritesNothing`, `TestProveRejectsBadArgumentsWithoutOutputOrLedgerWrite` (tree digest including the ignored ledger) |
| FPK-V0-002 | `compileProof`, `assignFalsifiers` | byte-equality of `packet` with `query` output in `TestProveEmbedsTheQueryPacketUnchangedAndWritesNothing` |
| FPK-V0-003 | `falsifierByAuthority`, `falsifierByKindAndAuthority`, `falsifierFor` | `TestProveVocabularyOnlyPacketIsCitedNotProven`, `TestFalsifyRowVerdicts`, `TestMutationVerdictVocabulary` |
| FPK-V0-004 | `falsifyRow`, `readCitedBlobs`, `parseCatFileBatch` | `TestFalsifyRowVerdicts`, `TestParseCatFileBatchHandlesMissingAndMalformedObjects`, `TestProveDirtyPrimaryRowLeavesTheResultUnproven` |
| FPK-V0-005 | `resultVerdict`, `summarizeProof`, `proveState` | `TestFalsifyRowVerdicts` (shared-id case), `TestProveVocabularyOnlyPacketIsCitedNotProven`, `TestProveDirtyPrimaryRowLeavesTheResultUnproven`, `TestProveResultsSharingAnIDAnswerForTheirOwnRows` |
| FPK-V0-006 | `compileProof`, `compileCEMProof` brackets | `TestProveRefusesDriftInEveryMode` (thirteen cases: dirty-set and HEAD-tree drift in all four non-checkpoint modes, CEM map-byte drift, and one control per mode) |
| FPK-V0-017 | `affectedTestRows`, `affectedRow`, `citeAffectedBlobs`, `citedPaths`, `rangeChangedPaths`, `rangeHunkSpans`, `boundedOutput`, `testClaimTarget`, `affectedPaths`, `proveAffectedPath.verdict`, `provePacket` change branch | `TestProveChangeModeAddsAffectedTestRowsAndJudgesThemUnderMutate` (packet byte-identical to `impact --base`, NOT_RUN then PASS under `--mutate`, determinism, tree digest unchanged), `TestProveChangeModeSummarizesCoveragePerChangedPath` (one covering and one reached-not-covering test: `paths`, one proven result, no failed result, per-row `counts` kept), `TestProveChangeModeReportsAnUncoveredPathAsOneFailedResult`, `TestProveRefusesAGitStreamPastItsByteBoundBeforeBufferingIt` (the three byte bounds), `TestProveChangeModeRefusesPathsAndUntrackedWithBase`, `TestAffectedRowMakesNoMutationClaimForAChangedTest`, `TestHunkSpansFollowTheNewSideOfTheDiff`, `TestProveMutateInvocationBudgetLeavesLaterRowsNotRun`, `TestCitedPathsBindsAnUncheckedAffectedTestRow`; runner `TestRunJudgesACrossPackageTest` and `TestGenerateMutantsConfinesToTheGivenLines` in `internal/liveverify/mutate`; dogfood runs in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md` 2026-09-01 |
| FPK-V0-007 | canonical JSON, sorted cited paths, no timing in wire | rerun byte-identity in `TestProveEmbedsTheQueryPacketUnchangedAndWritesNothing` |
| FPK-V0-008 | `compileProof` error mapping | `TestProveRejectsBadArgumentsWithoutOutputOrLedgerWrite` |
| FPK-V0-009 | no change to `query` or `impact` code paths | `conformance/cli-parity-v0` green on the same tree; `go-query-start-v0` replay `NOT_RUN` (pinned fixtures unavailable) |
| FPK-V0-010 | `provePacket`, `parseProveInvocation` | `TestProveImpactJudgesGoImportAndReferenceRows`, `TestProveImpactRefusesWorktreeModeAndUnknownBase`, `TestProveChangeModeRefusesPathsAndUntrackedWithBase`; MISSING: path-mode packet byte-equality against `impact` |
| FPK-V0-011 | `falsifierByKindAndAuthority`, `judgeReference`, `goImportsAtLine`, `goIdentifierAtLine`, `goDeclaresAtTopLevel` | `TestJudgeReferenceVerdicts` (fourteen verdicts), `TestFalsifierAssignmentByKindAndLanguage`, import line 5 and reference PASS in `TestProveImpactJudgesGoImportAndReferenceRows` |
| FPK-V0-013 | `importsAtLine`, `pythonImportsAtLine`, `pythonImportingPackage`, `internal/liveverify/pyresolve` | `TestProveImpactJudgesPythonImportRows` (absolute and relative rows PASS at line 2), `TestPythonImportsAtLineVerdicts` (ten verdicts), `TestPythonReferenceRowIsNotRun`, `TestFalsifierAssignmentByKindAndLanguage`, package tests in `pyresolve` |
| FPK-V0-018 | `jsPath`, `jsImportsAtLine`, `referenceResolves` (`cmd/corvint/prove_javascript.go`), `internal/liveverify/jsresolve` (`Imports`, `ImportsAtLine`, `IdentifierAtLine`, `DeclaresAtTopLevel`) | `TestProveImpactJudgesJavaScriptImportAndReferenceRows` (three import rows PASS at their lines in a module-free repository, a commented specifier makes no row, six reference verdicts over the committed blobs), `TestFalsifierAssignmentByKindAndLanguage`, package tests in `jsresolve` (`TestImportsAtLineVerdicts` with twenty-one verdicts, `TestImportsListsStatementsInOrderWithLines`, `TestSubstitutionBodiesLexAsCode`, `TestEscapedLineBreakInLiteralCountsALine` (a backslash line continuation in a quoted or template literal, before `\n` or `\r\n`, keeps the later import and identifier on their lines), `TestQuotedCRLFContinuationStaysInsideTheLiteral` (a `\` before `\r\n` continues a quoted literal through both bytes, so an import spelled in its remainder is not an import), `TestLineCommentEndsAtEveryLineTerminator` (an import after a `//` comment ended by `\r`, U+2028, or U+2029 is found on the same `\n`-counted line), `TestIdentifierAtLine`, `TestDeclaresAtTopLevel`, `TestMultiLineBlockCommentIsAStatementBoundary` (a block comment whose body holds `\n` or `\r\n` separates two declarations; a single-line one does not), `TestEveryLineTerminatorIsAStatementBoundary` (a bare `\r`, U+2028, or U+2029, or one inside a block comment, starts a statement for `DeclaresAtTopLevel` and does not shift the `\n`-counted line), `TestUnclosedQuoteEndsAtCarriageReturnOnly` (a declaration after an unclosed quote and a bare `\r` is found; a U+2028 or U+2029 inside a closed quote does not end it), `TestBacktickInRegexLiteralOpensNoTemplate` (a backtick in a regular expression after `=` or `(`, or inside a class, hides no later declaration or line; `x / y / z` stays division), `TestDivisionAfterClosingBraceStaysCode` (a `/` immediately after `}` remains division and leaves its operand visible)) |
| FPK-V0-014 | `withoutMutateFlag`, `judgeMutations`, `judgeMutation`, `mutationFalsified`, `internal/liveverify/mutate` (`Open`, `Judge`, `Close`, `classifyRun`, `deletableStatement`, `hostSandbox`, `seatbeltProfile`, `bubblewrap`, `newWorkspace`, `resetScratch`, `reportsTestFailure`, `configureProcess`) | `TestProveImpactMutationIsOptInAndKillsWithAStrongTest` (NOT_RUN without the flag, PASS with `detail`, tree digest), `TestProveImpactMutationFailsAnAssertionFreeTest`, `TestProveMutateFlagIsImpactOnly` (repeat, non-impact, `--`), `TestJudgeMutationFailsAMisplacedTestBlobWithoutRunning`, `TestMutationVerdictVocabulary`, package tests in `mutate` (root digest, temp-dir removal, budget, baseline, `TestRunNeverCreditsAMutantThatDoesNotCompile`, `TestRunRejectsModeOnlyFailureBeforeMutation`, `TestGroupFallbackRejectsModeOnlyBaseline`, `TestEventSinkPreservesFailureClassification`, `TestPlanNeverDeletesADefinition`, `TestClassifyRunSeparatesABuildFailureFromARedTest`, `TestRunConfinesTheCitedTests`, `TestRunKillsWhatTheCitedTestsLeftRunning`, `TestRunReportsUnsupportedWithoutASandbox`, `TestSeatbeltProfileConfinesWritesAndNetwork`, `TestBubblewrapArgvConfinesWritesAndNetwork`, `TestRunGivesEveryRunAFreshScratch`, `TestRunRefusesToJudgeARunWithoutAVerdict`, `TestRunRejectsARelativeCacheDir`, `TestOpenServesManyClaimsFromOneCopy`, `TestJudgeRejectsAClaimAgainstAnotherRevision`, `TestOpenRejectsCallerMistakes`, `TestOpenNeverReadsTheRevisionAsAnOption`, `TestOpenExportsCommittedBytesWhateverTheAttributes`, `TestOpenRefusesATreeEntryItCannotReproduce`) |
| FPK-V0-015 | `attestProof`, `cemSubjects`, `internal/attest` | `TestProveCEMAttestWrapsTheDocumentAndSignsIt` (predicate equals the document, subjects, `Verify` round trip, tree digest), `TestProveCEMAttestVerifiesOfflineWithCosignSemantics` (independent PKIX public-key, DSSE PAE, in-toto shape, and tampered-payload rejection), `TestProveCEMAttestRejectsBadFlagsAndKeys`, `TestProveCEMAttestRefusesAMapPathThatIsNotUTF8` (a map path whose bytes are not valid UTF-8 is exit 2 `attest-failed` with empty stdout; where the filesystem refuses the name, as APFS does with EILSEQ, `attestProof` refuses it with the real prove document after accepting the UTF-8 path; fails with the canonical string check disabled), package tests in `attest` (golden statement, envelope rejections, key bounds), `TestVerifyRejectsDuplicateMemberNames` (repeated envelope `payload` and signature `keyid`), `TestVerifyRejectsCaseVariantSignatureMember` (`KeyID` alone and `KEYID` before `keyid`); each accepted before the strict decoder; `TestStatementRejectsRepeatedMemberName` (top-level and nested), `TestStatementRejectsInvalidUTF8` (prove document, subject name, digest algorithm, CEM name); each accepted before the refusal |
| FPK-V0-016 | `runProveObserve`, `proofCounts`, `proveLedger`, `observations.Falsification`, `falsificationLines` | `TestProveObserveRecordsOnlyTheVerdictCounts` (a real proof piped in; the row carries kind and counts only; `ledger` absent before and present after; tree digest unchanged by the second `prove`; `observations` lines), `TestProveObserveRejectsWhatIsNotAProof` (seven rejections, unignored ledger, stray flag), `TestFalsificationRateCountsJudgedRowsOnly` |
| FPK-V0-012 | `compileCEMProof`, `cemRows`, `judgeVerifier`, `cemState`, `parseProveCEMArguments` | `TestProveCEMAcceptedMapProvesSupportedHunksAndWritesNothing` (embedded document equals `cem verify`, rerun byte-identical, tree digest), `TestCEMV1210ProveRefusesEveryMapOutsideTheStableRoute` (a retired 0.x map refuses `unsupported-spec`; the 0.x REJECTED row is unreachable and its test retired under `CEM-V1-210`), `TestCEMProofOfAnUnknownHunkIsNotAClaim` (an unknown hunk is `cem-unknown`, not falsifiable, `NOT_RUN`, and leaves the proof `UNPROVEN`), `TestProveCEMRejectsBadArgumentsWithoutOutputOrWrite`, `TestProveCEMRefusesAMapPathThroughASymlinkedParentOrCaseFoldedGit` (a symlinked parent, whether it resolves inside or outside `--root`, and a path component that case-folds equal to `.git`, exit 2 `map-unavailable`), `TestJudgeVerifierVerdicts`, `TestProveRefusesDriftInEveryMode`, `TestReadBoundedFileRefusesFIFO`, `TestReadBoundedFileRefusesDirectory` |
| FPK-V0-019 | `mutationTestPath`, `mutationClaim`, `judgePythonMutation` (`cmd/corvint/prove_py.go`); `falsifierFor`, `affectedRow`, `judgeMutation` Python branch, `rangeHunkSpans` `*.py`; `internal/liveverify/pymutate` (`Judge`, `Run`, test-file recognition, `planMutations`, `mergeCompoundOperators`, `generateMutants`, `findInterpreter`, `classifyRun`, `baselineDetail`); `Export.Dir`, `Export.Scratch`, `Export.Unsandboxed`, `Export.Run` (`internal/liveverify/mutate/shared.go`) | `TestProveChangeModeJudgesPythonTestRowsUnderMutate` (NOT_RUN without the flag, PASS with `detail` naming `swap-binary at calc.py:5`, tree digest), `TestMutationClaimSeparatesLanguagesAndTests`, `TestMutationVerdictVocabulary` (a `test_*.py` path), `TestAffectedRowMakesNoMutationClaimForAChangedTest`; package tests in `pymutate` (`TestRunKillsAMutantAndLeavesTheRootUntouched`, `TestRunReportsSurvivedWhenTheTestAssertsNothing`, `TestRunNeverCreditsAMutantThatDoesNotParse`, `TestRunReportsNoMutantsOutsideTheChangedLines`, `TestRunReportsUnsupportedWhenTheBaselineFails` (red and offline), `TestRunReportsUnsupportedWithoutPytest`, `TestFindInterpreterReportsUnavailablePythonAndPytest`, `TestAllUnaskableMutantsRemainUnjudged`, `TestRunRejectsCallerMistakes`, `TestClassifyRunSeparatesACollectionErrorFromARedTest`, `TestTestFunctionNamesSelectsOnlyTheClaimedTests`, `TestBaselineDetailSeparatesOfflineFromRed`, `TestPlanMutationsListsOperatorsInSourceOrder`, `TestRenderedMutantsAreSingleEdits`, `TestPlanNeverDeletesADefinition`, `TestGenerateMutantsConfinesToTheGivenLines`); bench snapshot run in `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/BUILD-LOG.md` 2026-09-01 |
| FPK-V0-020 | implemented experimentally in `prove_checkpoint.go` and `contextindex/checkpoint.go`; focused tests pass, full gate and Claude review pending | `TestCheckpointDocumentSchemaIsValidated`, `TestCheckpointEntryBoundsAndExactDuplicateCollapse`, `TestCheckpointHandlePrecedenceAndCriticalGates`, `TestCheckpointCallerProseAndVerificationAreInert`, `TestCheckpointHistoryFlagsAreFactsAndDirtyDigestHashesNames`, `TestCheckpointByteBoundAndCriticalBoundAreIndependent`; MISSING: absent `repository.object_format`, sha256 document with a 40-hex `blob_hash`, and an independently constructed dirty-path digest literal |
| FPK-V0-021 | implemented experimentally in `prove_checkpoint.go` and `contextindex/checkpoint.go`; focused tests pass, full gate and Claude review pending | `TestCheckpointArgumentDispatchAndExclusivity`, `TestCheckpointHandlePrecedenceAndCriticalGates`, `TestCheckpointCurrentIdentityAuthorityAndLineMovement`, `TestCheckpointRefusesAnObjectFormatMismatch`, `TestCheckpointHistoryFlagsAreFactsAndDirtyDigestHashesNames`, `TestCheckpointReadsNoIndexSnapshotAndRetainsNothing`, `TestCheckpointRejectsSameTreeHEADDrift`, `TestCheckpointAuthorityFlagsAreIndependentOfDirtyVerdict`, `TestReadBoundedFileRefusesFIFO`, `TestReadBoundedFileRefusesDirectory`; MISSING: a positive `tree_moved` assertion |
| FPK-V0-022 | implemented experimentally in `prove_checkpoint.go` and `contextindex/checkpoint.go`; focused tests pass, full gate and Claude review pending | `TestCheckpointEntryBoundsAndExactDuplicateCollapse`, `TestCheckpointHandlePrecedenceAndCriticalGates`, `TestCheckpointCurrentIdentityAuthorityAndLineMovement`, `TestCheckpointSelectorsMatchEnclosingResultAndAllRows`, `TestCheckpointRehydratesImpactTestMarkerEvidence`, `TestCheckpointByteBoundAndCriticalBoundAreIndependent`; MISSING: the exact recovery-operation content (the current test checks only that recovery is nonempty) |
| FPK-V0-023 | implemented experimentally in `prove_checkpoint.go` and `contextindex/checkpoint.go`; focused tests pass, full gate and Claude review pending | `TestCheckpointCallerProseAndVerificationAreInert`, `TestCheckpointObligationsSurvivePartialWorkAndAuthorityDrift`, `TestCheckpointForgedAndEmptyObligationsAreInert`; MISSING: an independent non-execution assertion for command-like `task` prose |
| FPK-V0-024 | implemented experimentally in `prove_checkpoint.go` and `contextindex/checkpoint.go`; focused tests pass, full gate and Claude review pending | `TestCheckpointDocumentSchemaIsValidated`, `TestCheckpointEntryBoundsAndExactDuplicateCollapse`, `TestCheckpointArgumentDispatchAndExclusivity`, `TestCheckpointRefusesAnObjectFormatMismatch`, `TestCheckpointUnreadableFilesAndRefusalPrecedence`, `TestCheckpointOutputFailureMayLeavePartialBytes`, `TestCheckpointReadsNoIndexSnapshotAndRetainsNothing`, `TestCheckpointSourceNeverReferencesSnapshotReaders`, `TestCheckpointRejectsSameTreeHEADDrift`, `TestCheckpointRefusalsAreEnumerated`, `TestPlainProveCodelessBuildErrorStderrIsUnchanged`, `TestCheckpointByteBoundAndCriticalBoundAreIndependent`, `TestReadBoundedFileRefusesFIFO`, `TestReadBoundedFileRefusesDirectory` |
| FPK-V0-025 | implemented experimentally in `prove_checkpoint.go` and `contextindex/checkpoint.go`; focused tests pass, full gate and Claude review pending | `TestCheckpointReadsNoIndexSnapshotAndRetainsNothing` (retention digest and caller-file reread) |
| FPK-V0-026 | implemented experimentally in `prove_checkpoint.go` and `contextindex/checkpoint.go`; focused tests pass, full gate and Claude review pending | `TestCheckpointVerdictBytesAreReproducible`, `TestCheckpointCallerProseAndVerificationAreInert`, and the FPK-V0-021/022/024 tests named above |
| FPK-V0-027 | `proofClaims`, `proveState`, `citedSyntaxOnly` | `TestProveEmbedsTheQueryPacketUnchangedAndWritesNothing` and `TestProveCEMAcceptedMapProvesSupportedHunksAndWritesNothing` (exact always-present legend and rerun byte identity), `TestProveVocabularyOnlyPacketIsCitedNotProven` (`CITED` with zero authoritative results) |
| FPK-V0-028 | `proveRow.Witness`, `mutationWitnessFromReport`, `citedPaths`; `mutate.Report.Witness`, mutation site byte spans, grouped test attribution | `TestProveMutationWitnessReplaysKillOnSecondCheckout` (second checkout, original blob, baseline pass, recorded operator/span, exact named-test kill), `TestMutationWitnessDisclosesNotProducedWhenRunnerUnavailable`, `TestMutationBudgetExhaustionDisclosesTypedWitness`, `TestMutationInputUnavailableDisclosesTypedWitness`, `TestNoMutantInRangeDisclosesTypedWitness`; 19-of-20 second-checkout acceptance cohort `NOT_RUN` because the repository has one focused replay fixture, not the required 20-witness cohort |
| FPK-V0-029 | `documentStatus` (`internal/contextindex/parse.go`) and its oracle twin in `src/context_corvint_index.py`; fenced examples skipped through `nextFence`; consumed by `documentAuthority` | `TestDocumentStatusReadsEveryFieldShapeAndCapturesTheTokenAlone`, `TestDocumentStatusIsAnchoredAndHeadingsTruncateByRune`, `TestDocumentStatusIgnoresFencedExamples`, `test_document_status_reads_every_field_shape_and_captures_the_token_alone`, `conformance/cli-parity-v0` with unchanged stdout digests |
| FPK-V0-030 | retired by V1-1278 S2b (`CEM-V1-218`): `CEMStatement` and `VerifyCEM` are deleted; `retiredCEMPredicateTypes`, `VerifyCEMPredicate`, `checkCEMClaim`, `ErrCEMBytesMismatch` (`internal/attest/cem.go`) remain for `cem/v2` | `TestCEMV1218RetiredPredicatesRefuse` (a signed `cem/0` envelope is refused as retired, with and without map bytes); the `cem/0` round-trip, tamper, missing-bytes, claim-shape and member-name tests were deleted with the predicate, and their envelope, member-name and `NOT_RUN` rules are held for `cem/v2` by the `CEM-V1-065` tests |
| FPK-V0-031 | experimental prototype (the `--attest-cem` emission retired by V1-1278, `CEM-V1-218`): `attestProof`, `cemAttestationInput`, `parseProveCEMArguments`, `parseProveVerifyCEMArguments`, `runVerifyCEMAttestation`, `verifyCEMAttestation` (`cmd/corvint/prove_attest_cem.go`), `attest.ReadPublicKey` | `TestCEMV1210ProveRefusesEveryMapOutsideTheStableRoute` (the 0.x `--attest-cem` emit and round-trip tests are retired with the 0.x map under `CEM-V1-210`; the stable emit and verify round trip is `TestCEMV1065ProveEmitsAndVerifiesTheV2Statement`), `TestProveCEMAttestationVerifyRefusesAChangedMap` (exit 2 `attest-cem-mismatch`, empty stdout), `TestProveCEMAttestationVerifyDisclosesMissingMapBytes` (`NOT_RUN` with reason), `TestProveCEMAttestationVerifyRefusesAnUnusablePublicKey` (missing, private-key PEM, and over-16-KiB key exit 2 `attest-public-key-unavailable`, empty stdout), `TestProveCEMAttestationVerifyRefusesAnUnreadableEnvelope` (missing envelope and the valid envelope whitespace-padded past 8 MiB exit 2 `attest-envelope-unavailable`), `TestProveCEMAttestationVerifyRefusesAnEnvelopeThatDoesNotVerify` (other signer's key, changed `payloadType`, changed payload, and the same-key FPK-V0-015 envelope exit 2 `attest-verification-failed`), `TestProveCEMAttestationVerifyRefusesInvalidArguments` (missing key flag, empty `--cem=`, repeated and unknown flags exit 2 `invalid-arguments`), `TestCEMV1218RetiredAttestationFlagsAreUnrecognized` (since V1-1278 `--attest-cem` bare, with a value, repeated, and outside CEM mode exit 2 `invalid-arguments` naming the unrecognized flag, empty stdout), `TestProveCEMAttestationVerifyRefusesAnUnavailableMap` (absolute, climbing with the signed map present at its target, missing, and over-4-MiB `--cem` exit 2 `map-unavailable`), `TestProveCEMAttestationVerifyRefusesASymlinkedOrCaseFoldedGitMap` (a symlinked parent, whether it resolves inside or outside `--root`, and a path component that case-folds equal to `.git`, exit 2 `map-unavailable`), `TestProveCEMAttestFailsWhenTheCEMStatementCannotBeBuilt` (`attestProof` with an attestable proof document and an empty CEM name or non-CEM bytes returns `attest-failed` and no output; the CLI reaches this branch only after the CEM verifier accepted the map, so the test calls `attestProof` directly), `TestReadBoundedFileRefusesFIFO`, `TestReadBoundedFileRefusesDirectory`; each refusal test fails with its refusal branch disabled |
| FPK-V0-032 | `classifyTrust` (`cmd/corvint/prove_trust.go`), `proveRow.Trust`, `proveRow.Refusal`; `contextindex.TrustClass`, `contextindex.TrustTainted` | `TestProveRowsCarryOneTrustClassAndOldConsumersDecode` (every row of a real proof carries the class its label derives, none refused, and the previous row shape decodes the wire to the wire minus `trust` and `refusal`), `TestProveRefusesATaintedRowAsBasis` (a learned-ledger row and an unlisted label keep falsifier `none` and are refused by name even when marked `PASS`, so they count as unproven; a `syntax` row and an affected-test row are untouched) |
| FPK-V0-033 | retired by V1-1278 S2b (`CEM-V1-218`): `internal/attest/cem_v1.go` deleted | `TestCEMV1218RetiredPredicatesRefuse` (a signed `cem/v1` envelope is refused as retired); the `cem/v1` statement tests were deleted with the predicate |
| FPK-V0-034 | experimental prototype: `VerifyCEMPredicate`, `retiredCEMPredicateTypes`, `checkCEMClaim` (`internal/attest`); `verifyCEMAttestation` (`cmd/corvint/prove_attest_cem.go`); the `cem/v1` parser and receipt members retired by V1-1278 (`CEM-V1-218`) | `TestCEMV1218RetiredPredicatesRefuse` (`cem/0` and `cem/v1` envelopes refused as retired, with and without map bytes), `TestProveCEMAttestationVerifyRefusesAnEnvelopeThatDoesNotVerify`; the `cem/v1` claim tests were deleted with the predicate |
| FPK-V0-035 | experimental prototype: `readCEMAttestation`, `intotoVerifyEnvelope`, `intotoCEMClaim`, `intotoCheckMap` (`interop/cem01-go/intoto.go`) | retired by V1-1278 S3 (`CEM-V1-222`): `interop/cem01-go/intoto.go` and its tests are deleted, since the reader verified `cem/v1` statements that `CEM-V1-218` already retired; the tests are kept at commit `5a056d0a` |
| FPK-V0-036 | no code: documentation only | measured: `git diff --stat` of `go.mod`, `go.sum`, and `interop/cem01-go/go.mod` against the base is empty; the new files import no `net/*`, `os/exec`, or `crypto/tls` package (`internal/attest` already reaches `net` and `net/url` through `crypto/x509` at the base); the external Sigstore path is `NOT_RUN`; revision 23: `go list -deps ./cmd/corvint` has 0 Sigstore, Rekor, Fulcio, cosign, gitsign, or securesystemslib packages and 0 packages outside the standard library and the Corvint module |
| FPK-V0-050 | retired by V1-1278 S2b (`CEM-V1-218`): `--attest-cem-v1`, `attestCEMV1`, `attestFlagRefusal` and `cemAttestation.v1` deleted; `parseProveCEMArguments`, `cemAttestation.statement`, `attestProof` (`cmd/corvint`) emit `cem/v2` only | `TestCEMV1218RetiredAttestationFlagsAreUnrecognized` (`--attest-cem-v1` bare, with a value, repeated, beside `--attest-cem`, and outside CEM mode exit 2 `invalid-arguments`, empty stdout), `TestCEMV1210ProveRefusesEveryMapOutsideTheStableRoute` |
| FPK-V0-051 | no code: documentation only | the comparison table under Non-goals, each source pinned to the revision fetched on 2026-09-23; the fixture pin test was deleted with `interop/cem01-go/intoto.go` by V1-1278 S3 (`CEM-V1-222`) |
| FPK-V0-052 | `hermeticGitCommand` at every Git read in `prove.go`, `prove_bundle.go`, `prove_checkpoint.go`, `affected.go`, and `host_adapter_compaction.go` | `TestProveGitReadsNeverRunRepositoryFSMonitor` (its control shows plain `git status` runs the program), `TestProveGitReadsIgnoreReplaceObjects`, `TestAffectedBaseRangeIgnoresReplaceObjects`, `TestCompactionPinVerifiesFromSubdirectoryRoot` |
| FPK-V0-053 | experimental `revieworder.Rank` (`internal/revieworder/order.go`), accepted, decision 0515 | `TestRankHunksWithCitedFactors`, `TestRankUnwitnessedIsOnlyDiscriminatingFactor` (equal authorship/coverage, opposing path/input order; omission mutation must fail), `TestRankDeterministicAndDoesNotMutateInputs` |
| FPK-V0-054 | experimental `readNote`, `lineAuthor`, `authorship` (`internal/revieworder`), accepted, decision 0515 | `TestAuthorshipUnknownAndExplicitLineAttestations`, `TestAuthorshipPathQuoting` (malformed/unquoted paths stay unknown despite valid human records; quoted spaces/tabs/newlines remain supported), `TestCommitWithoutGitAINoteReportsUnknownAuthorship` |
| FPK-V0-055 | experimental `witnessing`, `coverage` (`internal/revieworder/order.go`), accepted, decision 0515 | `TestWitnessAndCoverageUnknownsRemainIndependent`, `TestRankUnwitnessedIsOnlyDiscriminatingFactor`, `TestCoverageTargetsAIAddedLines` |
| FPK-V0-056 | experimental `revieworder.Rank`, accepted, decision 0515 | `TestRankDeterministicAndDoesNotMutateInputs`, `TestCommitWithoutGitAINoteReportsUnknownAuthorship` |
| FPK-V0-057 | `discloseUnsupportedMutations`, `unsupportedMutationLanguage` (`cmd/corvint/prove_unsupported.go`), called from `compileProof` | `TestFPKV0057UnsupportedLanguageLeavesEngineAndCrossLanguageRowsAlone` (Go, Python, RSpec, testdata, cross-language, test-to-test, already-falsified and packet rows unmarked; minitest named ruby, typescript named); the earlier RSpec row test is `TestFPKV0071RubyRowsUnderMutateNeverStaySilent` since revision 27 |
| FPK-V0-068 | `mutationTestPath`, `mutationLanguage` (`cmd/corvint/prove_py.go`), `rangeHunkSpans` `*.rb`, `judgeMutationMode` `.rb` branch (`cmd/corvint/prove.go`); `planMutations`, `lineTokens`, `planLine`, `constantSites`, `negateCondition`, `render` (`internal/liveverify/rbmutate/plan.go`); `analyzerruby.MaskSource` | `TestFPKV0068PlannerAppliesTheBoundedOperatorSet`, `TestFPKV0068PlannerLeavesNonCodeAndAmbiguousSitesAlone`, `TestFPKV0068PlannerConfinesSitesToChangedLines`, `TestFPKV0068PlannerKeepsLiteralsCommentsAndExponentsWhole`, `TestFPKV0068RequestRejectsCallerMistakes`, `TestFPKV0069SelectionBoundIsDisclosed` |
| FPK-V0-069 | `Judge`, `Run`, `falsify`, `judgeMutants`, `perRunTimeout` (`internal/liveverify/rbmutate/rbmutate.go`); `findRunner`, `writeOptions`, `runSpec`, `classifyRun`, `loadFailure`, `environment`, `baselineDetail` (`rspec.go`) | `TestFPKV0069WeakSpecLeavesBandMutantsSurviving` (issue #1321 band shape: 14 mutants, 6 killed, 8 survived, tree digest), `TestFPKV0069StrongSpecKillsBandMutants`, `TestFPKV0069UnloadableMutantIsNeverCredited`, `TestFPKV0069ClassifyRunReadsTheRSpecReport`, `TestFPKV0069HostRSpecOptionsNeverApply`, `TestFPKV0069BaselineMustPass`, `TestFPKV0069RunnerUnavailableIsUnsupportedAtTheRunnerStage`, all through the `minirspec` double on host Ruby; opt-in live `TestFPKV0069LiveRSpecQualification` (`CORVINT_TEST_RSPEC_IMAGE`, real RSpec 3.13 on Ruby 3.4 in a network-less container: the same 6 killed and 8 survived, 2026-10-20) |
| FPK-V0-070 | `proveMutationRecord`, `rubyVerdict` (`cmd/corvint/prove_rb.go`); `Receipt`, `Result`, `Report` (`rbmutate.go`); `proveRow.Mutation` | `TestFPKV0070RSpecRowCarriesPerMutantVerdictsAndReceipts` (end to end through `prove --base B --mutate`: 8 mutants on the two changed lines, 2 killed, 6 survived, every receipt and the baseline retained, tree digest), `TestFPKV0069WeakSpecLeavesBandMutantsSurviving` (per-mutant receipts) |
| FPK-V0-071 | `rubyWitness` (`cmd/corvint/prove_rb.go`) | `TestFPKV0071RubyWitnessNamesWhyNoReplayableWitnessExists` (eight report shapes), `TestFPKV0071RubyRowsUnderMutateNeverStaySilent` (a Gemfile project without installed gems: `UNSUPPORTED` with a typed reason and a `mutation` record naming the stage; nothing without `--mutate`), `TestFPKV0070RSpecRowCarriesPerMutantVerdictsAndReceipts` |
| FPK-V0-072 | `unsupportedMutationLanguage` unchanged; the RSpec-path predicate in `internal/liveverify/rbmutate/rbmutate.go` | `TestFPKV0057UnsupportedLanguageLeavesEngineAndCrossLanguageRowsAlone` (minitest still marked ruby), existing `Prove`/`Mutat`/`Python` focused tests unchanged |
| FPK-V0-073 | rollback statement; `treeDigest` checks | the tree digests in `TestFPKV0069WeakSpecLeavesBandMutantsSurviving`, `TestFPKV0070RSpecRowCarriesPerMutantVerdictsAndReceipts` and `TestFPKV0071RubyRowsUnderMutateNeverStaySilent` |
| FPK-V0-074 | `withoutNamedSourceFlags`, `parseNamedSource`, `checkNamedSource`, `namedSourceRows` (`cmd/corvint/prove_named.go`); `kindNamedSource` falsifier entry, `citeAffectedBlobs`, `testClaimTarget` (`cmd/corvint/prove.go`) | `TestFPKV0074NamedSourceSelectorParses` (grammar, merging, impact-path join, change mode, 16 refusals), `TestFPKV0075NamedUnchangedSourceGetsKillsMutantRows` |
| FPK-V0-075 | `Request.Examples`, `exampleTarget`, `runSpec` (`internal/liveverify/rbmutate`); minirspec location selection | `TestFPKV0075NamedSourceRunsOnlyTheCitedExamples`, `TestFPKV0075ExampleSelectionThatRunsNothingIsNotRun`, `TestFPKV0075RequestRejectsExampleMistakes`, `TestFPKV0075NamedUnchangedSourceGetsKillsMutantRows` (change mode on a range that leaves the source unchanged: 12 of 15 planned mutants, each killed or survived with a receipt counting the 3 cited examples) |
| FPK-V0-076 | `Request.LineBasis`, `Report.Target`, `Report.LineBasis`; `proveMutationRecord.Target`, `LineBasis`, `namedRecordTarget` (`cmd/corvint/prove_rb.go`) | `TestFPKV0076CallerSpansConfineTheNamedSource`, `TestFPKV0075NamedUnchangedSourceGetsKillsMutantRows` (whole-file in change mode, caller-spans in impact mode with every mutant inside lines 3 to 6) |
| FPK-V0-078 | `ContainerProfile`, `ParseContainerProfile`, `validate`, `findContainerRunner` (`internal/liveverify/rbmutate/container.go`); `withoutMutateRunnerFlag`, `checkMutateRunner` (`cmd/corvint/prove_container.go`) | `TestFPKV0078ContainerProfileDeclaration` (15 refusals), `TestFPKV0078UnusableContainerIsUnsupportedAtTheRunnerStage` (six fixed details, including a sparse CLI one byte over 256 MiB), `TestFPKV0078WorkspaceOverlappingTheRepositoryIsUnusable` (root, subdirectory, link into the root, parent of the root; no run started), `TestFPKV0078ProveRefusesAWorkspaceInsideTheRepository` (CLI passes the checkout root), `TestFPKV0078MutateRunnerFlagParses` |
| FPK-V0-079 | `containerRunner.execute`, `copyExport`, `walkExport`, `request`; the `inPlace` branch of `judgeMutants` and the sandbox skip in `judge` (`internal/liveverify/rbmutate`) | `TestFPKV0079ContainerRunsEachMutantInADisposableCopy` (fake CLI, unsandboxed copy: 15 distinct removed run directories, the host verdicts 6 killed and 8 survived, export digest unchanged), `TestFPKV0079ContainerRunsTheCitedExamples`, `TestFPKV0079ProveRunsRubyRowsThroughTheDeclaredContainer` (CLI end to end, repository digest unchanged); live: `TestFPKV0079LiveContainerQualification` (opt-in, `CORVINT_TEST_RSPEC_IMAGE`; passed locally 2026-10-20 with Docker 29.9.1 on colima and the local `corvint-rspec-qual:2026-10-20` RSpec 3.13 image: 6 killed, 8 survived, workspace empty afterwards) |
| FPK-V0-080 | `admitRunnerReceipt`, `RunnerReceipt` (`ReportError`), `Receipt.Runner`, `classifyReport`, the `runUnadmitted` override in `containerRunner.execute`; `buildRSpec` and `parseRSpec` plan and parse with the rspec runner's `dynamic` family behind the shared `testrunner.BuildWith` and `testrunner.ParseWith` that `registry.Build` and `registry.Parse` use, so the package does not link the other runner families (V1-4752) | `TestFPKV0079ContainerRunsEachMutantInADisposableCopy` (every receipt carries a distinct admitted plan digest and a complete observation), `TestFPKV0079ProveRunsRubyRowsThroughTheDeclaredContainer` (`runner_receipt` with `complete` true on every record receipt), `TestFPKV0080UnadmittedReportEarnsNoVerdict` (unversioned baseline report; inconsistent mutant reports never killed), `TestRSpecPathMatchesTheRegistry` (the same invocation and observation bytes and errors as the registry for admitted and refused requests) |
| FPK-V0-081 | `findSpecRunner` host branch; `Receipt.Runner` `omitempty` | `TestFPKV0081HostReceiptCarriesNoRunnerReceipt`; every FPK-V0-068 to FPK-V0-077 test unchanged |
| FPK-V0-142 | `runContext`, `runGoTest` (`cold`, `runTimedOut`), `perRunDetail`, `perRunPartial`, `falsify`, `judgeMutants`, `baselineGroup`, `baselineAlone`, `judgeMutantAcrossPackages`, `creditGroup`, `nestingRefused`, `preflightRefused`, `preflightRetryDelay`, `nestingRefusalDetail`, `open`, `Export.Run`, `Report.Baseline` (`internal/liveverify/mutate`) | `TestFPKV0142ColdBuildIsOutsideThePerRunLimit` (a 3 s cold run under a 2 s limit still judges; `Baseline` retained), `TestFPKV0142WarmRunKilledAtThePerRunLimitNamesTheLimit`, `TestFPKV0142GroupedWarmRunKilledAtThePerRunLimitNamesTheLimit`, `TestFPKV0142NestingPreflightReportsOneSupportedLimit` (no `go test` starts), `TestFPKV0142CancelledRetryIsNoConfirmedRefusal`, `TestFPKV0142PreflightRetriesATransientRefusalOnce` (one `bwrap` `EAGAIN` refusal, then `KILLED`; two preflight attempts), `TestFPKV0142NestingRefusalCarriesTheLauncherLine` (a refusal that persists: exactly two attempts, the quoted launcher line in `detail`, no `go test`), `TestFPKV0142NestingRefusalKeepsTheCopyAndRunsNothing` (the refused copy stays until `Close`; `Run` refuses with no launcher call), `TestRunReportsASandboxLauncherRefusalAsUnavailable` (per-run path behind a passing preflight); `sandboxedExport` in the `export_test.go` tests that read the copy names the export's own reason instead of an empty `Dir`; `skipOnBudget` in `TestRunKillsAMutantAndLeavesTheRootUntouched` and `TestRunReportsNoMutantsForADeclarationOnlyFile`; each fails under its mutation (2026-10-21; the two V1-2940 tests fail with the retry removed, 2026-10-28) |
| FPK-V0-143 | `testTimeoutMarker`, `baselineFailure`, `eventSink.timeout`, `runGoTest`, `baselineAlone`, `falsify` (`internal/liveverify/mutate`) | `TestFPKV0143BaselineTestTimeoutNamesTheLimit`, `TestFPKV0143GroupedBaselineTestTimeoutNamesTheLimit`; live run `https://github.com/beamfall/corvint-history/blob/1c4d8793cf71cbb01b8509b68a6cb1502a40a13e/docs/build-log/2026-10-22-docev-tests-1022g.md` |
| FPK-V0-077 | rollback statement; `treeDigest` checks | the absent-spec `FAIL` row and both tree digests in `TestFPKV0075NamedUnchangedSourceGetsKillsMutantRows`; `TestFPKV0075NamedSourceRunsOnlyTheCitedExamples` tree digest |
| FPK-V0-037 | experimental prototype: `gitnotes.Anchor`, `requireCleanMap`, `committedPointer`, `writeNote` (`internal/gitnotes/anchor.go`) | `TestAnchorWritesAVerifiedPointerAndReadsItBack` (stored note equals the pointer with an independently computed SHA-256, receipt `mutates: true`, re-anchor `written: false`), `TestAnchorRefusesAnUncommittedDirtyOrMissingMap` (untracked, modified, staged, absent, loose blob deleted, and different-note cases each refused by code with the notes ref unmoved) |
| FPK-V0-038 | experimental prototype: `gitnotes.Provenance`, `anchorRow`, `pointerState` (`internal/gitnotes/provenance.go`) | `TestAnchorWritesAVerifiedPointerAndReadsItBack` (read back `verified`, every ref unchanged by provenance, a forged digest `digest-mismatch`), `TestCEMAnchorAndProvenanceInteropThroughTheCLI` (`mutates: false`, `for-each-ref` unchanged) |
| FPK-V0-039 | experimental prototype: `aiNoteRow`, `trailerRows`, `boundedText` (`internal/gitnotes/provenance.go`) | `TestProvenanceReadsForeignNotesAndTrailersAsUntrustedHistory` (hand-written `authorship/3.0.0` note and a commit with both trailers: distinct kinds, `repository-history`, derived class never `project-authority`, 256-byte bound, control character stripped, `truncated`, malformed note without foreign text), `TestGitNotesFetchesNothing` (no `net` package in the dependency closure), `TestCEMAnchorAndProvenanceInteropThroughTheCLI` |
| FPK-V0-040 | experimental prototype: `cemActions` `anchor`/`provenance`, `cemcli.GitNotes`, `runCEMGitNotes` (`cmd/corvint/cem_anchor.go`), `cemHelpActions`, `cemHelp` | `TestAnchorActionsParseLikeTheirSiblings` (required, path, unrecognized, choice-list, and hook-absent invalid-choice messages), `TestCEMAnchorAndProvenanceInteropThroughTheCLI` (end-to-end through `corvint cem`, help lines), `TestCLIKit` (the `cem` group help names every action) |
| FPK-V0-041 | experimental prototype: `parseProveBundleInvocation`, `withoutExportFlag`, `exportProveBundle`, `bundleCleanWorktree` (`cmd/corvint/prove_bundle.go`), the `main.go` dispatch | `TestProveBundleExportRefusals` (repeated flag, impact mode, export with replay, replay with other arguments, dirty worktree `mixed-worktree`, empty stdout), `TestProveBundleQueryReproducesOnASecondClone` (worktree status unchanged by export) |
| FPK-V0-042 | experimental prototype: `proveBundle`, `exportBundleInputs`, `bundleRun`, `bundleBlobs`, `sealProveBundle` | `TestProveBundleQueryReproducesOnASecondClone` (arguments, mode, commit, tree, cited blobs, engine, ledger-free original receipt), `TestProveBundleCheckpointUsesFrozenBytes` (bundled checkpoint bytes, refused and admitted originals) |
| FPK-V0-043 | experimental prototype: `sealProveBundle`, `bundleHasSecret`, `bundleDigest`, `exportBundleInputs` | `TestProveBundleExportRefusals` (secret-shaped task, non-UTF-8 checkpoint), `TestProveBundleSizeBound` |
| FPK-V0-044 | experimental prototype: `replayProveBundle`, `bundleReplayOptions`, `checkpointDocumentFor`, `decodeCheckpointDocument` (`cmd/corvint/prove_checkpoint.go`), `bundleObjectsPresent` | `TestProveBundleQueryReproducesOnASecondClone` (a plain second clone), `TestProveBundleCheckpointUsesFrozenBytes` (checkpoint file deleted before replay) |
| FPK-V0-045 | experimental prototype: `readProveBundle`, `bundleComplete`, `bundleReceiptIntact`, `bundleCheckout` | `TestProveBundleReplayRefusalReasons` (not JSON, not canonical, unknown member, bundle flag, another mode, future version, unresealed edit, receipt edit, cited blob moved, blobs emptied, uncited blob added, no arguments, no marker, checkpoint without bytes, other engine, absent commit, absent blob, drift, mixed worktree) |
| FPK-V0-046 | experimental prototype: `bundleDifferences`, `bundleComparable`, `jsonDifferences`, `bundleExcluded` | `TestProveBundleReportsDivergence` (exit 1, `receipt.state`), `TestProveBundleQueryReproducesOnASecondClone` (`reproduced`, declared exclusions) |
| FPK-V0-047 | experimental prototype: `sealProveBundle`, `replayProveBundle` report | `TestProveBundleQueryReproducesOnASecondClone` (`historical: true` on bundle and report, report profile `corvint-failure-replay/0`) |
| FPK-V0-048 | experimental prototype: `proofCounts` (`cmd/corvint/prove_observe.go`) | `TestProveObserveRefusesHistoricalDocuments` (bundle, replay report, and a receipt marked `historical: true` or `historical: null` refused with no ledger row; the unmarked receipt accepted) |
| FPK-V0-049 | scope and rollback statement | the rollback list in FPK-V0-049; no bundle member feeds ranking, learning, or authority (`prove_bundle.go` imports no learning package) |
| FPK-V0-920 | `proveStatusRefusal` (`cmd/corvint/prove.go`) at each status read | `cmd/corvint/prove_status_timeout_test.go:TestProveStatusDeadlineRefusesWithTheTimeoutCode` |
| FPK-V0-740 | `alarmEnded`, `runTests`, `judgeMutants` (`internal/liveverify/mutate`) | `TestFPKV0740MutantAlarmIsNotAKill`, `TestFPKV0740GroupedMutantAlarmIsNotAKill` |

### 2026-09-12 literal marker audit

This audit classifies the 55 pre-audit literal occurrences in file order as A (an existing local
exercise), B (a focused test added by this audit), or C (not runnable in this worker). Protocol
vocabulary and expected wire values remain unchanged; PASS and FAIL below are observations of the
named exercise, not replacements for those wire literals. Locations are the pre-audit line numbers.

The C3-C6 exit-1 observations below and the nine markers first classed C for a denied nested
`sandbox-exec` were recorded inside a Codex workspace-write sandbox; rerun on 2026-09-12 outside
that sandbox, every one of them passes with a real domain verdict, so those nine markers move to A
and C3-C6 are corrected to their outside-sandbox exit.

Commands and observed exits on 2026-09-12:

- C1 (exit 0): `GOTOOLCHAIN=local go test -count=1 -timeout 30m ./cmd/corvint -run '^(TestProveEmbedsTheQueryPacketUnchangedAndWritesNothing|TestProveVocabularyOnlyPacketIsCitedNotProven|TestFalsifyRowVerdicts|TestJudgeReferenceVerdicts|TestFalsifierAssignmentByKindAndLanguage|TestPythonReferenceRowIsNotRun|TestProveImpactJudgesJavaScriptImportAndReferenceRows|TestAffectedRowMakesNoMutationClaimForAChangedTest|TestMutationClaimSeparatesLanguagesAndTests|TestConfinedSpansAdmitNothingForAPathWithoutHunks|TestJudgeMutationFailsAMisplacedTestBlobWithoutRunning|TestMutationVerdictVocabulary|TestMutationWitnessDisclosesNotProducedWhenRunnerUnavailable|TestMutationBudgetExhaustionDisclosesTypedWitness|TestMutationInputUnavailableDisclosesTypedWitness|TestNoMutantInRangeDisclosesTypedWitness|TestProveObserveRecordsOnlyTheVerdictCounts|TestProveCEMAttestationVerifyDisclosesMissingMapBytes)$'`
- C2 (exit 0): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./internal/liveverify/mutate -run '^(TestRunUnderAnExhaustedBudgetNeverErrorsAndCleansUp|TestRunReportsUnsupportedForATestInAnotherModule|TestRunReportsUnsupportedWithoutASandbox|TestClassifyRunSeparatesABuildFailureFromARedTest|TestPlanNeverDeletesADefinition)$'`
- C3 (exit 0 outside a nested sandbox; exit 1 inside one): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./internal/liveverify/mutate -run '^TestRunReportsNoMutantsForADeclarationOnlyFile$'`
- C4 (exit 0 outside a nested sandbox; exit 1 inside one): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./internal/liveverify/mutate -run '^TestRunReportsUnsupportedWhenTheBaselineFails$'`
- C5 (exit 0 outside a nested sandbox; exit 1 inside one): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./internal/liveverify/mutate -run '^TestRunNeverCreditsAMutantThatDoesNotCompile$'`
- C6 (exit 0 outside a nested sandbox; exit 1 inside one): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./internal/liveverify/mutate -run '^TestRunReportsSurvivedWhenTheTestAssertsNothing$'`
- C7 (exit 0): `GOTOOLCHAIN=local CORVINT_TEST_EXTERNAL_PYTEST=1 go test -v -count=1 -timeout 30m ./internal/liveverify/pymutate -run '^(TestFindInterpreterReportsUnavailablePythonAndPytest|TestAllUnaskableMutantsRemainUnjudged|TestClassifyRunSeparatesACollectionErrorFromARedTest|TestBaselineDetailSeparatesOfflineFromRed)$'`
- C8 (exit 0): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./internal/attest -run '^(TestCEMAttestationRoundTripsThroughTheExistingEnvelope|TestCEMAttestationRefusesTamperedMapBytes|TestCEMAttestationDisclosesMissingMapBytes|TestCEMAttestationRefusesASignedStatementThatIsNotACEMClaim|TestCEMAttestationRefusesAMalformedSignedClaim)$'`
- C9 (exit 0): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./cmd/corvint -run '^TestProveImpactMutationIsOptInAndKillsWithAStrongTest$'`
- C10 (exit 0): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./cmd/corvint -run '^TestProveChangeModeAddsAffectedTestRowsAndJudgesThemUnderMutate$'`
- C11 (exit 0): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./cmd/corvint -run '^(TestProveChangeModeSummarizesCoveragePerChangedPath|TestProveChangeModeReportsAnUncoveredPathAsOneFailedResult)$'`
- C12 (exit 0): `GOTOOLCHAIN=local go test -v -count=1 -timeout 30m ./internal/liveverify/mutate -run '^TestRunJudgesACrossPackageTest$'`
- C13 (exit 0): `GOTOOLCHAIN=local CORVINT_TEST_EXTERNAL_PYTEST=1 go test -v -count=1 -timeout 30m ./cmd/corvint -run '^TestProveChangeModeJudgesPythonTestRowsUnderMutate$'`

| Marker/location | Class | Observed result or precise reason |
|---|---|---|
| N01/L17 | A | PASS, C1: verdict vocabulary and packet rows |
| N02/L28 | A | PASS, C1: checked versus unchecked rows |
| N03/L37 | C | Historical pre-amendment OAuth observation; the current branch cannot reproduce its retired assignment table |
| N04/L69 | A | PASS, C1: closed verdict vocabulary |
| N05/L71 | A | PASS, C9: `TestProveImpactMutationIsOptInAndKillsWithAStrongTest`'s `--mutate` (opt-in) branch — PASS with `detail` containing `killed` |
| N06/L82 | A | PASS, C1: dirty and newline-bearing citation paths |
| N07/L83 | A | PASS, C1: `none` row remains unjudged |
| N08/L160 | A | PASS, C1: dirty Go declaring blob |
| N09/L190 | B | PASS, C1: `TestPythonReferenceRowIsNotRun` |
| N10/L207 | A | PASS, C1: dirty JavaScript declaring blob |
| N11/L216 | A | PASS, C9: `TestProveImpactMutationIsOptInAndKillsWithAStrongTest`'s no-flag branch — `test-kills-mutant`/`NOT_RUN`, no `detail` |
| N12/L233 | A | PASS, C2/C3/C4: budget, no-mutant, and red-baseline arms each report a typed verdict |
| N13/L238 | A | PASS, C5: runner classifies the uncompilable mutant without crediting it |
| N14/L240 | A | PASS, C1: dirty mutation input |
| N15/L244 | A | PASS, C1/C2: invocation and export budget branches |
| N16/L259 | A | PASS, C2: unavailable sandbox returns an unjudged row without running a test |
| N17/L291 | A | PASS, C3: runner returns the no-mutant result for a file with nothing mutable |
| N18/L292 | A | PASS, C1: a path absent from the hunk map admits no mutation |
| N19/L293 | A | PASS, C2: test and changed file in different Go modules |
| N20/L294 | A | PASS, C10: `TestProveChangeModeAddsAffectedTestRowsAndJudgesThemUnderMutate`'s no-flag branch — affected-test row is `NOT_RUN` before `--mutate` |
| N21/L300 | A | PASS, C11: `TestProveChangeModeSummarizesCoveragePerChangedPath` and `TestProveChangeModeReportsAnUncoveredPathAsOneFailedResult` — per-path `covered_by`/`reached_not_covering`/`not_run` counts |
| N22/L311 | A | PASS, C1: dirty changed path is left unjudged |
| N23/L328 | A | PASS, C1: ledger and proof counts exclude unjudged/`none` rows |
| N24/L356 | B | PASS, C7: absent Python and absent pytest branches |
| N25/L376 | A | PASS, C1: mutation verdict mapping |
| N26/L377 | A | PASS, C7: offline and red baseline detail mapping |
| N27/L903 | A | PASS, C1: unavailable runner witness |
| N28/L907 | C | Requires at least 19 successful replays from a 20-witness cohort; only one focused replay fixture exists |
| N29/L939 | A | PASS, C8: signed CEM claim without supplied bytes |
| N30/L963 | A | PASS, C1: CLI verification without map bytes |
| N31/L1029 | A | PASS, C1: dirty/unframable failure-mode row |
| N32/L1037 | A | PASS, C9: `TestProveImpactMutationIsOptInAndKillsWithAStrongTest`'s no-flag branch — `test-kills-mutant`/`NOT_RUN`, no `detail` |
| N33/L1039 | A | PASS, C5: runner completes the all-uncompilable classification, row `NOT_RUN` with `detail` |
| N34/L1042 | A | PASS, C2/C3/C4: budget-exhausted, no-mutant, and red-baseline arms each report a typed `NOT_RUN`/`UNSUPPORTED` verdict |
| N35/L1043 | A | PASS, C1/C2: typed invocation-budget result and detail |
| N36/L1045 | A | PASS, C1/C2: unavailable-runner row and witness reason |
| N37/L1050 | A | PASS, C1: changed/cross-language test rows receive `none` |
| N38/L1058 | A | PASS, C8: malformed signed CEM claims are refused, not reported as unjudged |
| N39/L1060 | A | PASS, C8: missing CEM bytes status and reason |
| N40/L1067 | A | PASS, C1: CLI missing-map status and reason |
| N41/L1073 | A | PASS, C13: `TestProveChangeModeJudgesPythonTestRowsUnderMutate`'s no-flag branch (needs `CORVINT_TEST_EXTERNAL_PYTEST=1`) — `test-kills-mutant`/`NOT_RUN`, no `detail` |
| N42/L1074 | B | PASS, C7: absent Python and absent pytest details |
| N43/L1075 | B | PASS, C7: all unparseable/uncollectable/timed-out mutants remain unjudged |
| N44/L1076 | A | PASS, C7: red, offline, collection, timeout, and usage-error baseline details |
| N45/L1077 | A | PASS, C1: cross-language mutation claim is rejected |
| N46/L1108 | B | PASS, C1: `mutation-budget-exhausted` witness reason |
| N47/L1109 | B | PASS, C1: `mutation-input-unavailable` witness reason |
| N48/L1110 | B | PASS, C1: `no-mutant-in-range` witness reason |
| N49/L1125 | A | PASS, C10/C12: `TestProveChangeModeAddsAffectedTestRowsAndJudgesThemUnderMutate` (cmd/corvint) and `TestRunJudgesACrossPackageTest` (internal/liveverify/mutate) |
| N50/L1128 | C | Replay requires `CORVINT_QUERY_PARITY_CORVINT_ROOT` and `CORVINT_QUERY_PARITY_BEAMFALL_ROOT`; their pinned repositories are not fixtures on this branch |
| N51/L1133 | A | PASS, C9: `TestProveImpactMutationIsOptInAndKillsWithAStrongTest` (NOT_RUN without `--mutate`, PASS with `--mutate`, tree digest unchanged) |
| N52/L1137 | A | PASS, C13: `TestProveChangeModeJudgesPythonTestRowsUnderMutate` (needs `CORVINT_TEST_EXTERNAL_PYTEST=1`; NOT_RUN without `--mutate`, PASS with `--mutate`) |
| N53/L1146 | C | Same unproduced 20-witness acceptance cohort as N28; one fixture cannot establish 19-of-20 |
| N54/L1148 | A | PASS, C8: missing-map-bytes result and malformed-claim refusal |
| N55/L1149 | A | PASS, C1: CLI missing-map-bytes result |

Compatibility and drift: the packet grammar is consumed, not redefined; if `query` gains or loses a
member, `prove` embeds the new packet as-is. The authority table must be extended in the same
commit as any new authority string in `internal/contextindex`, otherwise the new rows silently
become `none`. Unresolved decisions: whether `history-consistent` should also demand that no later
commit than the packet's touched the span (the packet revision is a tree, so "later" has no
meaning today; deferred with the owner); whether to fold the verdicts into the packet once the
Python oracle is retired; whether `abstention.nearest_claims` rows should be judged; whether an
import row should also prove that the import path names the package containing the changed file
(needs the module path at the packet revision); whether `reference-resolves` should bind
identifiers with `go/types` rather than match occurrences; whether CI should relax Ubuntu 24.04's
AppArmor restriction on unprivileged user namespaces so `bwrap` can run the mutation tests there.

Rollout: ships in the experimental Go candidate; no adapter calls it. Rollback: delete
`cmd/corvint/prove.go`, its tests, `internal/liveverify/pyresolve`, `internal/liveverify/mutate`,
`internal/liveverify/pymutate`,
`internal/attest`, the help entries, this spec, and its README/INDEX rows.
Promotion or kill: promote only when the three-arm trial in the bet reports a materially lower
confidently-wrong rate at non-inferior success; kill if the falsifiable packet costs more than 25%
extra tokens for no success gain, per the bet's stated criteria.

## Checkpoint handoff pilot (non-normative)

The owner-requested 2026-09-29 [pilot recipe](../experiments/checkpoint-handoff-pilot.md)
and [retained observations](../experiments/checkpoint-handoff-20260929.json) exercise the existing
existing checkpoint contract (FPK-V0-020..026) in separate fresh native-agent sessions. Both the checkpoint and
structured-notes arms repaired one synthetic task and passed an independent boundary test;
CLI drift cases retained exact omissions and historical attribution. This is a single-pair
exploratory observation, not the separate AT-08 comparison/outcome gate, general fresh-agent
qualification, real interruption recovery, or evidence of savings. Existing experimental status
and SESSION-V0-001..016 deferrals are unchanged.

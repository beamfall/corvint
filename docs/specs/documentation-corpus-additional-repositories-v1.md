# Documentation corpus additional repositories V1

Owner: Russell Lewis
Date: 2026-12-22
Intent status: accepted
Delivery status: experimental
Health: KEEP

Authoritative inputs: V1-1994; the [documentation corpus contract](documentation-corpus-v1.md),
`DCP-V1-175` to `DCP-V1-179` and `DCP-V1-600` to `DCP-V1-605`.

## Agent digest
- Claim: Refusals name the additional repository, and `get` selects a path in a named repository.
- Status: accepted by the owner 2026-12-22; experimental.
- Exists: the typed refusals, and get by path in the query API and `docs corpus get`, with tests.
- Blocked on: get by path in `corvint.docs_get` (approved by the owner 2026-12-22, not built).
- Read next: Requirements; Failure modes; Evidence.

## User and current state

`DCP-V1-175` to `DCP-V1-179` let a corpus span repositories, but an anchor at a revision nobody
declared, and evidence a primary-only read cannot span, were refused without naming either, and
`get` could not select a path in a named repository.

This is a companion to `documentation-corpus-v1.md`, whose Requirements section already holds 256
obligations, the limit (`SRG-V0-740`). The IDs keep the parent's DCP-V1 prefix, as
`lane-check-tooling-v0.md` keeps ASD-V0, because the block was reserved under it. The parent's
input and authority boundary, failure codes and acceptance gates also govern these requirements.

## Requirements

- `DCP-V1-850`: (owner acceptance 2026-12-22; V1-1994) A provider anchor with a well-formed repository, revision and
  path whose revision is not the primary revision, a pinned revision of an additional repository,
  or the revision of any scope or input MUST refuse the build with the code
  `corpus-revision-undeclared` and a message naming the path, repository and revision. An anchor at
  a declared revision that names another repository, a malformed identity, and an undeclared path
  at a declared revision keep their `corpus-refused` texts. The rule holds for every manifest.
  Test-knowledge, flow-relation and claim-audit anchors keep their own pin checks and joins.
- `DCP-V1-851`: (owner acceptance 2026-12-22; V1-1994) A read that does not span a declared additional repository
  MUST refuse it with `corpus-refused` and a message that opens with `repository-unsupported: ` and
  names the family, the repository, the revision and the reason. It covers a native provider
  pinned at an additional revision, a native input at an unaliased additional repository or at
  one of its further `revisions`, and any test-knowledge (`test`, `sources`, `receipt`),
  flow-relation or claim-audit anchor that names an additional repository.
- `DCP-V1-852`: (owner acceptance 2026-12-22; V1-1994) A `/2` behavior repository that is a declared additional
  repository keeps its nonfatal `repository-evidence-unavailable` gap. The gap's reason uses the
  `DCP-V1-851` form. An undeclared member keeps its existing reason.
- `DCP-V1-853`: (owner acceptance 2026-12-22; V1-1994) A corpus `get` query without an ID MAY give a path, with an
  optional `repository` (a root commit or a declared alias; the primary when omitted). It selects
  the native file subject of that path when that subject has an anchor at exactly that path and
  repository, else the one subject that has such an anchor, and answers with `path_resolution`.
  The same path in two repositories is therefore never ambiguous. Several anchored subjects are
  refused with `corpus-path-ambiguous`, their count and at most eight of their IDs. No subject is
  an ordinary miss, answered as for the native file ID of that path. Its `path_resolution.id` is
  that ID, or empty where native inputs do not reach or where another file's record holds that ID:
  the primary path `e2e:a.md` and the path `a.md` of the repository aliased `e2e` spell one ID. The
  same record MUST NOT answer a `trace` or `gaps` path either. A path is compared as given: `../x`,
  `/a.md`, `./a.md`, `d//a.md` and another letter case are ordinary misses that echo it, and
  nothing outside the corpus is read. A repository without a path, or with an ID, is refused
  (`corpus-refused`), and a query with an ID ignores a path. `docs corpus get` takes exactly one of
  `--id` or `--path`, and `--repository` only with `--path`; anything else is `invalid-arguments`.
  `corvint.docs_get` takes only an ID, as its stable input schema (`RCF-V1-011`) says.
- `DCP-V1-854`: (owner acceptance 2026-12-22; V1-1994) A manifest without additional repositories and its `get` by ID
  receipts, and the artifact built from it, are byte-identical to those built before
  `DCP-V1-850`, except for the builder's engine label, which names the derivation (`DCP-V1-855`),
  and the digests that cover it.
- `DCP-V1-855`: (owner acceptance 2026-12-22; V1-1994) Derivation `12` (`DCX-V1-471`) names the gap reason of
  `DCP-V1-852`. The verified read refuses an artifact of derivation `11` or earlier until it is
  rebuilt, and `docs/RELEASE-NOTES.md` lists the derivation.

## Non-goals

Reading additional repositories in the primary-only families, and exposing the path form of `get`
in the MCP tool.

## Failure modes

`corpus-revision-undeclared` covers a provider anchor at a revision the manifest declares nowhere
(`DCP-V1-850`), and `corpus-path-ambiguous` a `get` path several subjects are anchored at
(`DCP-V1-853`). Every other refusal here keeps `corpus-refused`.

## Evidence

| Requirement | Implementation | Tests |
|---|---|---|
| DCP-V1-850..855 | `internal/doccorpus/repository_refusals.go`, `providers.go`, `compile.go`, `test_knowledge.go`, `flow_relations.go`, `claim_audit.go`, `behavior_v2.go`, `query.go`, `encoding.go`; `cmd/corvint-docs/docs_corpus.go` | `TestDCPV1850AnchorAtUndeclaredRevision`, `TestDCPV1851NativeInputsNameUnsupportedRepository`, `TestDCPV1851PrimaryOnlyAnchorsNameUnsupportedRepository`, `TestDCPV1852BehaviorRepositoryGapNamesAdditionalRepository`, `TestDCPV1853GetByPathInEitherRepository`, `TestDCPV1853GetByPathWithoutAlias`, `TestDCPV1850DeclaredRevisions`, `TestDCPV1853PathNeverAnswersWithAnotherFile`, `TestDCPV1853UncanonicalPathIsAMiss`, `TestDCPV1853PathSelection`, `TestDCPV1853DocsCorpusGetByPath`, `TestDCPV1854SingleRepositoryGetUnchanged`, `TestDCPV1855RepositoryDerivationGuard` |

## Rollback

Revert `internal/doccorpus/repository_refusals.go`, its callers and the `get` path options. Every
artifact built at derivation 12 must then be rebuilt, because the restored build expects
derivation 11: raise the derivation again instead of reusing 11 if such artifacts were shared.

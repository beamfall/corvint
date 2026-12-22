# Documentation corpus additional repositories V1

Owner: Russell Lewis
Date: 2026-12-22
Intent status: proposed
Delivery status: experimental
Health: KEEP

Authoritative inputs: V1-1994; the [documentation corpus contract](documentation-corpus-v1.md),
`DCP-V1-175` to `DCP-V1-179` and `DCP-V1-600` to `DCP-V1-605`.

## Agent digest
- Claim: A corpus that spans repositories names the repository and revision in each refusal, and a corpus get query selects a path in a named repository.
- Status: proposed; experimental.
- Exists: the typed refusals and the path form of `get` in the corpus query API, with focused tests.
- Blocked on: the path form in the `docs corpus get` command and the `corvint.docs_get` tool; owner acceptance.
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

- `DCP-V1-850`: (proposed; V1-1994) A provider anchor with a well-formed repository, revision and
  path whose revision is not the primary revision, a pinned revision of an additional repository,
  or the revision of any scope or input MUST refuse the build with the code
  `corpus-revision-undeclared` and a message naming the path, repository and revision. An anchor at
  a declared revision that names another repository, a malformed identity, and an undeclared path
  at a declared revision keep their `corpus-refused` texts. The rule holds for every manifest.
  Test-knowledge, flow-relation and claim-audit anchors keep their own pin checks and joins.
- `DCP-V1-851`: (proposed; V1-1994) A read that does not span a declared additional repository
  MUST refuse it with `corpus-refused` and a message that opens with `repository-unsupported: ` and
  names the family, the repository, the revision and the reason. It covers a native provider
  pinned at an additional revision, a native input at an unaliased additional repository or at
  one of its further `revisions`, and any test-knowledge (`test`, `sources`, `receipt`),
  flow-relation or claim-audit anchor that names an additional repository.
- `DCP-V1-852`: (proposed; V1-1994) A `/2` behavior repository that is a declared additional
  repository keeps its nonfatal `repository-evidence-unavailable` gap. The gap's reason uses the
  `DCP-V1-851` form. An undeclared member keeps its existing reason.
- `DCP-V1-853`: (proposed; V1-1994) A corpus `get` query without an ID MAY give a path, with an
  optional `repository` (a root commit or a declared alias; the primary when omitted). It selects
  the native file subject of that path in that repository, else the one subject with an anchor at
  exactly that path and repository, and otherwise answers as for that ID with `path_resolution`.
  The same path in two repositories is therefore never ambiguous. Several anchored subjects are
  refused with `corpus-path-ambiguous`, their count and at most eight of their IDs. No subject is
  an ordinary miss, whose `path_resolution.id` is empty where native inputs do not reach.
  A repository without a path, or with an ID, is refused (`corpus-refused`). A `get` by ID still
  ignores a path. The CLI and `corvint.docs_get` do not expose the path form yet.
- `DCP-V1-854`: (proposed; V1-1994) A manifest without additional repositories, its artifact and
  its `get` by ID receipts are byte-identical to those built before `DCP-V1-850`.

## Non-goals

Reading additional repositories in the primary-only families, and exposing the path form of `get`
in the command line or the MCP tool.

## Failure modes

`corpus-revision-undeclared` covers a provider anchor at a revision the manifest declares nowhere
(`DCP-V1-850`), and `corpus-path-ambiguous` a `get` path several subjects are anchored at
(`DCP-V1-853`). Every other refusal here keeps `corpus-refused`.

## Evidence

| Requirement | Implementation | Tests |
|---|---|---|
| DCP-V1-850..854 | `internal/doccorpus/repository_refusals.go`, `providers.go`, `compile.go`, `test_knowledge.go`, `flow_relations.go`, `claim_audit.go`, `behavior_v2.go`, `query.go` | `TestDCPV1850AnchorAtUndeclaredRevision`, `TestDCPV1851NativeInputsNameUnsupportedRepository`, `TestDCPV1851PrimaryOnlyAnchorsNameUnsupportedRepository`, `TestDCPV1852BehaviorRepositoryGapNamesAdditionalRepository`, `TestDCPV1853GetByPathInEitherRepository`, `TestDCPV1853GetByPathWithoutAlias`, `TestDCPV1854SingleRepositoryGetUnchanged` |

## Rollback

Revert `internal/doccorpus/repository_refusals.go` and its callers. No stored artifact changes.

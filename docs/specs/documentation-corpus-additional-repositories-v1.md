# Documentation corpus additional repositories V1

Owner: Russell Lewis
Date: 2026-12-22
Intent status: accepted
Delivery status: experimental
Health: KEEP

Authoritative inputs: V1-1994; V1-5831; the [documentation corpus contract](documentation-corpus-v1.md),
`DCP-V1-175` to `DCP-V1-179` and `DCP-V1-600` to `DCP-V1-605`.

## Agent digest
- Claim: Refusals name the additional repository, `get` selects a path in a named repository, and TypeScript and JavaScript imports are relations.
- Status: accepted by the owner 2026-12-22; experimental.
- Exists: the typed refusals, get by path in the query API, `docs corpus get` and `corvint.docs_get`, and TypeScript and JavaScript import relations, with tests.
- Blocked on: the owner's acceptance of the wording of `DCP-V1-856`, which is proposed.
- Read next: Requirements; Failure modes; Evidence.

## User and current state

`DCP-V1-175` to `DCP-V1-179` let a corpus span repositories, but an anchor at a revision nobody
declared, and evidence a primary-only read cannot span, were refused without naming either, and
`get` could not select a path in a named repository.

The native provider recorded import relations for Go inputs only, so `docs_find_related` answered
nothing about a TypeScript or JavaScript file or package (V1-5831).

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
  and the digests that cover it. The records of `DCP-V1-860` to `DCP-V1-866` are outside this
  comparison.
- `DCP-V1-855`: (owner acceptance 2026-12-22; V1-1994) Derivation `12` (`DCX-V1-471`) names the gap reason of
  `DCP-V1-852`. The verified read refuses an artifact of derivation `11` or earlier until it is
  rebuilt, and `docs/RELEASE-NOTES.md` lists the derivation.
- `DCP-V1-856`: (proposed 2026-12-23, not accepted; V1-1994; the owner chose the path form on
  2026-12-22, not this wording) It would replace the last sentence of `DCP-V1-853`.
  `corvint.docs_get` takes exactly one of `id` or `path`, and `repository`, a root commit or a
  declared alias, only with `path`. The path form is that of `DCP-V1-853`, with the same matching,
  misses, refusals and `path_resolution`. A selection that breaks the rule is refused as
  `-32602 Invalid params`. Its `MCPV0-952` data names the rule and says whether both or neither were
  given; an argument that is present but empty counts as given. A path of more than 1,024 bytes of
  UTF-8 is refused the same way, naming that bound, when nothing else in the call is invalid. The
  input schema lists `path` and `repository`
  and no longer requires `id`; its `maxLength` counts characters (1,024 and 64), so a path within it
  can still exceed the byte bound. Every call that was valid before the tool took a path stays valid
  and MUST return the same bytes, except the timing in `_meta`. The data of a refused call can differ: the arguments it allows now
  include `path` and `repository`. The recorded calls prove this at the bridge, where the error data
  of a refusal is still null; the wire test covers the data.
- `DCP-V1-860`: (owner acceptance 2026-12-22; V1-5831) A native provider MUST record an `imports` relation for each
  import specifier the source index records in one of its TypeScript or JavaScript inputs (`.ts`,
  `.tsx`, `.js`, `.jsx`, `.mjs`, `.cjs`), when the index's import resolver names what the specifier
  imports, except as `DCP-V1-861` to `DCP-V1-866` say. The recorded forms are `import ... from`, a side-effect `import`, `import type`,
  `export ... from` and `import()` with a literal, on one line or several, also after an `export`
  that ends without a semicolon or with the block around it, and with a quoted import or export
  name. A type-only import has the same relation, whose limitation says that runtime applicability
  is unknown. No other resolver, project name or path rule decides a target. The imports of `.mts`, `.cts`, `.vue` and
  `.svelte` inputs have no relation, because the index reads those files as unstructured text; a
  `not-collected` gap of the file counts and names the ones the index holds. A form that is neither
  read nor counted is named in Failure modes.
- `DCP-V1-861`: (owner acceptance 2026-12-22; V1-5831) A specifier that resolves to a repository file has a relation
  to the subject `NATIVE:file:PATH` of exactly that file in the importer's own repository, with the
  identifier `NATIVE:imports-file:IMPORTER:SPECIFIER`. When that file is not among the provider's
  collected inputs, the import has no file relation and a gap says so.
- `DCP-V1-862`: (owner acceptance 2026-12-22; V1-5831) A specifier that resolves to a builtin, URL-scheme or declared
  package has a relation to `NATIVE:package:NAME`, with the identifier
  `NATIVE:imports:IMPORTER:SPECIFIER`. `NAME` is the package part of the specifier (`react` for
  `react/client`, `@scope/name` for `@scope/name/sub`), or the whole specifier when it has a URL
  scheme, so `fs` and `node:fs` stay two names and `fs/promises` is the package `fs`. A bare specifier that resolves to a repository file
  has this relation too, beside the file relation, only when the `package.json` nearest that file
  declares `NAME`: a workspace package mapped to its own source. A file that only shadows a package
  name has the file relation alone.
- `DCP-V1-863`: (owner acceptance 2026-12-22; V1-5831) Each relation has one anchor, at the line that holds the
  specifier's quoted text in the first statement that carries it. A comment, a string or a longer
  specifier that contains the same text is never the anchor. An unresolved or ambiguous specifier,
  a file outside the collected inputs, an unusable or taken package identifier (`DCP-V1-865`), and a
  line that is missing or over the span bound MUST each be a `not-collected` gap of the importer,
  never a guessed relation and never a refused build. One gap covers one reason in one file. It
  counts the specifiers and names at most 16 of them, each cut at 128 bytes.
- `DCP-V1-864`: (owner acceptance 2026-12-22; V1-5831) In an input of the six file types of `DCP-V1-860`, a
  `require()` or `module.require()` call, an `import()` call whose argument is not one whole
  literal, and every `require()` or `import()` call inside a template substitution have no
  relation. One `not-collected` gap of the file counts them, and the literal that starts a computed
  argument has no second gap. A method, accessor or private member named `require` or `import` is not
  counted, except in the shapes Failure modes names. A file whose source ends inside a block comment
  or a template keeps the gap the index already reports. A form that is neither read nor counted is
  named in Failure modes.
- `DCP-V1-865`: (owner acceptance 2026-12-22; V1-5831) A package whose identifier already names another record, such as
  a manifest record of the repository inventory (`DCP-V1-700`) or one of its claims, has no package
  relation, and a gap names the specifier. A Go import and a web import of one name, such as
  `path`, are therefore never one package. When the identifier of a relation is already taken, also
  by another web import, the later import has no relation and a gap.
- `DCP-V1-866`: (owner acceptance 2026-12-22; V1-5831) The records of Go inputs, their identifiers, labels, anchors
  and gap texts are unchanged, and every existing size and record bound holds. Web imports are
  added after every other record and MUST NOT refuse a corpus that builds without them; the one
  exception, a corpus with no room for the gap below, is in Failure modes. At the record bound, each import, in manifest input order and then specifier order, is recorded only if
  its relations and any new package subject still fit. Otherwise one `not-collected` gap of
  `NATIVE:web-imports` gives the bound, the number related, the number dropped and the first one
  dropped. When a corpus with web imports is refused by any corpus bound or check, it is compiled
  again without them, and that gap gives the refusal and the number of imports without a relation.
  Under `corvint-corpus-input/1` the gap names the `corvint-corpus-input/2` manifest, which raises
  the record and output bounds.
- `DCP-V1-867`: (owner acceptance 2026-12-22; V1-5831) Derivation `13` (`DCX-V1-471`) adds the records of
  `DCP-V1-860` to `DCP-V1-866`. The verified read refuses an artifact of derivation `12` or earlier
  until it is rebuilt, and `docs/RELEASE-NOTES.md` lists the derivation.

## Non-goals

Reading additional repositories in the primary-only families. Reading `require()`, relations for
`.mts`, `.cts`, `.vue` and `.svelte` importers,
teaching the lexer JSX text, inferring a target the import resolver leaves unresolved,
joining `fs` and `node:fs`, and import relations for languages other than Go, TypeScript and
JavaScript.

## Failure modes

`corpus-revision-undeclared` covers a provider anchor at a revision the manifest declares nowhere
(`DCP-V1-850`), and `corpus-path-ambiguous` a `get` path several subjects are anchored at
(`DCP-V1-853`). Every other refusal here keeps `corpus-refused`.

An import without a relation is a gap (`DCP-V1-863`, `DCP-V1-864`, `DCP-V1-866`), so an empty
`related` answer is read together with the gaps of the file and of `NATIVE:web-imports`. These forms
are the exception, neither a relation nor counted:

- `require` under another name, such as the result of `createRequire` or an alias, and `require`
  reached through any object other than `module`;
- `require.resolve()`, `require?.()`, `module?.require()` and `require<T>()`;
- `import.defer()` and `import.source()`;
- an `import()` type in a JSDoc comment and a `/// <reference>` directive;
- a side-effect import inside the braces of a `namespace` or `declare global` block that follows an
  `export`;
- every `require()` call and computed `import()` call in a `.mts`, `.cts`, `.vue` or `.svelte`
  input; such an input has no gap at all when the index holds no import for it;
- text the lexer misreads, as below.

A class or interface member named `require` or `import` can be counted as a call when it follows a
comma or a line without a semicolon, or when its body starts on the next line. The count is then too
high; no import is hidden.

The index's lexer does not know JSX text, and reads a `/` after `)`, `]`, `}` or a word such as
`return` as a division. So the JSX text `import "react" first` can become a false relation, and so
can the inside of a regular expression that follows `if (x)` or `return`. A quote or backtick in
such text can also hide the import after it. This is older index behavior; the relation shows the line, so a reader can see it.

A corpus over a bound keeps every other record and loses web imports (`DCP-V1-866`). Under
`corvint-corpus-input/1` the output byte bound is usually reached before the record bound, and then
no web import has a relation. Go imports over the relation bound still refuse the corpus with
`native relation bound exceeded`. The gap itself takes a few hundred bytes, so a corpus that is
already that close to the output bound derives fewer declarations or is refused. That refusal keeps
the text `output bound exceeded` and adds that the web imports were left out, and under
`corvint-corpus-input/1` it names the `corvint-corpus-input/2` manifest.

## Evidence

| Requirement | Implementation | Tests |
|---|---|---|
| DCP-V1-850..855 | `internal/doccorpus/repository_refusals.go`, `providers.go`, `compile.go`, `test_knowledge.go`, `flow_relations.go`, `claim_audit.go`, `behavior_v2.go`, `query.go`, `encoding.go`; `cmd/corvint-docs/docs_corpus.go` | `TestDCPV1850AnchorAtUndeclaredRevision`, `TestDCPV1851NativeInputsNameUnsupportedRepository`, `TestDCPV1851PrimaryOnlyAnchorsNameUnsupportedRepository`, `TestDCPV1852BehaviorRepositoryGapNamesAdditionalRepository`, `TestDCPV1853GetByPathInEitherRepository`, `TestDCPV1853GetByPathWithoutAlias`, `TestDCPV1850DeclaredRevisions`, `TestDCPV1853PathNeverAnswersWithAnotherFile`, `TestDCPV1853UncanonicalPathIsAMiss`, `TestDCPV1853PathSelection`, `TestDCPV1853DocsCorpusGetByPath`, `TestDCPV1854SingleRepositoryGetUnchanged`, `TestDCPV1855RepositoryDerivationGuard` |
| DCP-V1-856 (proposed) | `internal/mcp/corpusbridge/corpusbridge.go`, `group.go`, `descriptions.go`; `internal/capcatalog/mcp.go` | `TestDCPV1856DocsGetByIDKeepsItsBytes`, `TestDCPV1856DocsGetByPath`, `TestDCPV1856DocsGetPathStaysInTheCorpus`, `TestDCPV1856DocsGetPathWithSeveralRecords`, `TestDCPV1856DocsGetTakesExactlyOneSelector`, `TestDCPV1856MCPGetByPathMatchesTheCLI`, `TestDCPV1856MCPGetByIDOverTheWire`, `TestRCFV1011DocsToolSchemas` |
| DCP-V1-860..867 | `internal/doccorpus/web_imports.go`, `compile.go`, `encoding.go`; `internal/contextindex/webimportevidence.go`, `webimports.go`, `webresolve.go` | `TestDCPV1860WebImportRelations`, `TestDCPV1861WebImportInAdditionalRepository`, `TestDCPV1862WebImportPackage`, `TestDCPV1863WebImportStatements`, `TestDCPV1863WebImportWithoutAnchor`, `TestDCPV1862WebImportPackageReadsEachManifestOnce`, `TestDCPV1864WebImportForms`, `TestDCPV1864WebRegexScanIsLinear`, `TestDCPV1864WebRegexMarksKeepEveryAnswer`, `TestDCPV1864WebImportFileTypes`, `TestDCPV1864WebImportComputed`, `TestDCPV1865WebImportIdentifierClash`, `TestDCPV1865WebImportRelationClash`, `TestDCPV1865WebImportGoRelationClash`, `TestDCPV1865WebImportInventoryClash`, `TestDCPV1866WebImportRecordBound`, `TestDCPV1866WebImportSubjectBound`, `TestDCPV1866WebImportRefusedCorpus`, `TestDCPV1866WebImportNoRoomForGap`, `TestDCPV1867WebImportDerivationGuard`, `TestDCXV1471DerivationVersionGuard`, `TestDCPV1855RepositoryDerivationGuard` |

## Rollback

Revert `internal/doccorpus/repository_refusals.go`, its callers and the `get` path options. Every
artifact built at derivation 12 must then be rebuilt, because the restored build expects
derivation 11: raise the derivation again instead of reusing 11 if such artifacts were shared.

For `DCP-V1-856`, revert its rows of the Evidence table and the schema fixture before the path form
is published; afterwards, removing it follows the `CMP-V1-004` notice rule. No artifact changes.

For `DCP-V1-860` to `DCP-V1-867`, revert `internal/doccorpus/web_imports.go`, its call and the
retry without web imports in `compile.go`. The same rule applies: raise the derivation again if artifacts of derivation 13 were shared.

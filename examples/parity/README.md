# Cross-platform parity preview

Run the experimental comparison with the local `corvint-docs` binary. An adapter reads
committed declarations, records the revision of each repository, and emits a fresh
`feature-parity-input/1` capture. Repeat on a new head and pass the preceding capture
with `--base` to report added, removed and changed cell states. A new capture replaces
the previous snapshot. No daemon or database is needed.

```sh
# From the initialized project queue
corvint-tasks ticket list --fields ticketId,status --limit all > "$out/tickets.json"
corvint-docs flows parity --manifest "$out/current.json" --tickets "$out/tickets.json" --verify
```

Use a private output directory outside the repository. Supply regular files. The manifest, base and ticket list each have a 5 MiB limit.
The optional application map has a 64 MiB limit. An example of the adapter contract follows. Substitute
the actual repository revision and evidence references before using it.

```json
{
  "schema": "feature-parity-input/1",
  "project": "library",
  "inventory": {"source": "adapter"},
  "revisions": {"player": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
  "targets": [{"id": "phone", "repos": ["player"]}, {"id": "tv", "repos": ["player"]}],
  "features": [{
    "id": "resume", "summary": "Continue playing", "area": "playback",
    "applies": ["phone"], "unsupported": {"tv": "The remote client has no local history"},
    "tickets": {"phone": "APP-12"}, "release": {"phone": "2.0"}
  }],
  "observations": [
    {"kind": "scoped", "feature": "resume", "target": "phone",
     "repo": "player", "path": "tests/resume.go", "line": 8}
  ]
}
```

Adapters should emit stable IDs and optional `dependencies` as a list of feature IDs.
Declare incomplete scans in `blockers` on the capture or target. Missing roots stay
unavailable. Unmapped target decisions stay undecided. Discovery leads use `candidate`
observations, possibly without a target. Only project-reviewed declarations belong in
`features`. An adapter should retain unmatched discoveries on every run until a project
decision maps or dismisses them.

For a single-repository application map, pass `--map FILE` with a matching Git revision.
Omit `inventory` during discovery to enumerate candidate screen IDs. After review, supply
`"inventory":{"source":"appmap","mapDigest":"…","screens":{"screen-id":"feature-id"}}`.
Use the map's exact digest. A changed digest requires review, an unbound screen remains a
candidate and a screen mapping alone never proves behavior.

## Reading the result

`feature-parity/1` includes features, targets, per-target counts, cells, ticket status,
separate candidates and blockers. Each cell retains its observations. A shared test, an
implementation reference and a scoped test marker are distinct from an adapter's
`verified` observation of successful execution. An explicit `confirmed-gap` observation
requires independent evidence that intended behavior is absent. Never infer this from
missing tests. Conflicting implementation or verified evidence blocks the comparison.

Exit 2 means invalid input. With `--verify`, exit 1 emits the report but withholds all
filing proposals. Exit 0 with `readyForReview` permits independent validation of all
targets. Corvint cannot authenticate an adapter or infer completeness of product scope.

## Optional Tasks client

`python3 sync.py --help` describes the separate example client. In an initialized Tasks
checkout pass the expected `--queue`, the same `--manifest` and any required `--map`,
plus one `--repo alias=absolute-path` for each repository. It re-runs the gate, checks
the current heads and cited lines, and prints a dry-run digest covering the full queue-specific ticket payloads. Inspect every action,
coverage assumption and source before approving that exact digest. Use trusted local
executables. The digest records the comparison, not an authenticated identity.

Only a deliberate repeat with `--apply-reviewed DIGEST` can create approval-required
tickets. Stable labels and request IDs group each project, target and feature. Existing
links are reused. A matching unlinked label requires explicit reconciliation, including
after a partial run. Save returned IDs in the project's source registry. A refusal may
follow successful individual creates. Inspect the receipts before a retry. The client
never reopens, completes or edits existing tickets and never schedules work.

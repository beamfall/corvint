# Cross-platform comparison preview

V1-5775 adds the read-only comparison to the documentation app. Project adapters
own intent and evidence attribution. A separate example client uses the existing
Tasks CLI and requires explicit review before filing any confirmed gaps.

Independent review found that an optional discovery map could be lost during
reconciliation and that citation syntax alone could admit missing source lines.
The client now preserves declared map inputs and checks pinned regular blobs.
The repeated review passed. Unit tests cover incomplete ticket lists, conflicts,
map drift, stale approvals, deduplication and missing lines. The capability catalog,
focused CLI tests, vet, Windows vet and staged spec checks passed on the change.

The first adapter reconciled the nine targets of its existing registry. Its wider
inventory still has undecided scope, unavailable sources and unresolved candidates.
Verification returned 1 and produced no filing proposals. No automatic tracking
was enabled. Independent source-line checks validate citation locations only.
Runtime qualification and complete product coverage remain unobserved.

# Decision 0607: isolate the Core release attestation

- Date: 2026-12-26
- Status: accepted by the owner for D17 (GHA-V1-040, REL-V1-005 and REL-V1-006).
- Ticket: V1-5833.

## Owner record

> May I implement the mandatory attestation in an isolated, tag-only GitHub job with read access to code and write access only to OIDC tokens and attestations? The project leaves job placement open. This won’t create a tag or run a signing job now.

> Approve the isolated job

## Scope

The build runs tests and repository code with read access only. After the build succeeds on a
protected version tag, a separate job attests its artifacts without checking out source. Only that
job receives `id-token: write` and `attestations: write` alongside `contents: read`. This keeps
the credentials away from build scripts and leaves the evidence available before approval.

A failure to attest blocks publication. The protected `release` environment admits tags only
and requires owner review by `Russe11`. Publication remains disabled. Only the publish job can write repository contents. No agent creates or uses
a signing identity. This decision authorizes no tag, signing run or publication. It resolves D17
without accepting the rest of the proposed release process.

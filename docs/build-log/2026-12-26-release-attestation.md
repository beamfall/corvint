# 2026-12-26 Core release attestation (V1-5833)

## Owner acceptances

The owner approved an isolated attestation job on December 26
([decision 0607](../decisions/0607-isolate-release-attestation-2026-12-26.md), D17).
This settles placement under GHA-V1-040 and REL-V1-005 while leaving tag creation and
publication subject to separate approval.

## Release boundary

The build keeps read access. The protected tag job checks the exact release inventory and
reconstructs checksum lists from allowed names before attesting the files. It reads the
build artifact by ID and signs every file, including checksums, manifest and reports.
Only this job can request an OIDC token and write attestations. Neither privileged job
checks out source or runs repository code.

The attestation job and the protected publish job each verify the bundle against every
asset, the repository, signer workflow, source commit and tag ref. The publish job also
checks the current remote tag before it can upload the same files and the provenance bundle.
The [runbook](../RELEASE-RUNBOOK.md#check-the-tag-build-attestation) covers local verification.

## Local evidence

The workflow tests use a stub for GitHub CLI calls. They exercise file inventory, checksum
coverage, verification refusal, tag identity and the release upload list. The checksum
validator accepted the 15-archive build 284 rehearsal. On Linux/amd64 the updater installed
the Core set with an additional inert bundle fixture present. This checks asset selection
only. No signing, hosted attestation or publication ran.

The installed Core declined affected-test selection because its source was stale.
Impact omitted reverse imports for one file and did not support the exception table suffix.
The focused workflow, least-privilege and specification checks remain the relevant local
evidence. Hosted verification on a protected tag is still required.

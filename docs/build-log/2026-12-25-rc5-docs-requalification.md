# 2026-12-25 RC5 documentation requalification (V1-5831)

[Release gate 51887865146](https://github.com/beamfall/corvint/actions/runs/51887865146)
refused both pins from the [December 24 qualification](2026-12-24-rc5-docs-qualification.md).
Since that run, shell and TypeScript changes matched the shared qualification rule
`internal/liveverify/affected/*/*.go`. RCF-V1-010, RCF-V1-013 and DTP-V1-008 require fresh evidence.

## Candidate

Both pins now name `d0f6038769cc8ef71b3bf7e7d5c36e8f42dc1aa7`
(tree `b04c613748acf45bba71ee347519ecdd0b957380`). The Linux/amd64 runs used Go 1.27.5 in
a clean worktree and local mirrors at the same three commits as the December 24 run.
The frozen query sets and corpus digests also match that record. Beamfall evidence contains
only counts and digests.

| Check | Queries passed | Passages verified | Unverified |
| --- | ---: | ---: | ---: |
| RCF-V1-008 docs search | 75/75 | 1,960 | 0 |
| DTP-V1-004 docs tools | 45/45 | 681 | 0 |

On darwin/arm64 at the same commit, two uncached runs of
`TestDCSV1404SearchRankingEvalFixture` passed (1.48 s and 1.47 s). Each compared ranks across
two evaluations of six file and six claim lookups (RCF-V1-009). Both frozen query tests and all
four DTP-V1-005 failure tests passed.

## Repeatability

Following the [release runbook](../RELEASE-RUNBOOK.md), each pass ran `make rcf-qualify`
and then `TestDTPV1004Qualification` using that pass's corpora and a separate report path.
The repository status digests stayed unchanged. Each pair of reports compared byte for byte
equal and matched the December 24 digest.

| Named test | First pass | Second pass | Report SHA-256 |
| --- | ---: | ---: | --- |
| `TestRCFV1008Qualification` | 89.16 s | 122.62 s | `8f9b4060fd6da0a54afeba6bb7bf819f17cf2db708808d671e0fdf90e733e918` |
| `TestDTPV1004Qualification` | 52.37 s | 80.26 s | `08f922dbdd4e41258367046b93d7583c296090f1865cff3ec37e3b61bb4a38f3` |

`corvint impact` identified both pin files but had no reverse-import rules for JSON and
omitted ranked evidence. The installed build declined `affected` because its source was stale.
Running `go run ./cmd/corvint affected` from the candidate source gave a plan only.
The release gate must still verify pin currency on the final commit.

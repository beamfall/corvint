# 2026-12-22: rc.4 docs corpus and MCP search qualification, rerun (RCF-V1-008 to RCF-V1-010)

Requirements: RCF-V1-007, RCF-V1-008, RCF-V1-009, RCF-V1-010. Change: `rc4-candidate`, task 4.2.

## Result

PASS. Commits after `0bc3087bd` changed RCF-V1-010 trigger paths, so the earlier pin no longer
covered `main`. Two runs of `TestRCFV1008Qualification` on one newer commit produced
byte-identical reports, and DCS-V1-404 passed in both runs. The commit is the rc.4 branch with
the audit fixes merged. Earlier passes the same day on `af6ae42ca`, `0d47d3a93`,
`788eaf0ea`, `64982fcb9`, `3d249bbbf` and `030d0aab5` gave the same report digest.

| Field | Value |
| --- | --- |
| Corvint commit under test | `b69738d02882df5c7c60fc36bcca1171e34354df` (tree `aac31f706122074c2d9a27017a497f5d5a24bb21`) |
| Toolchain and host | go1.27.5, WSL lane host (Linux/amd64), `script/heavy.sh` local slot |
| Query set digest (`queries.sha256`) | `d1ade010f0c6f6b4c08b7fc2bafecef1e3e0780556100e50c3d8ad0d8ff1e5a0` |
| `TestRCFV1007FrozenQuerySet` | PASS |
| `TestRCFV1008Qualification` | PASS, 135.21 s and 124.03 s |
| Report sha256, both runs | `49150bbe1c2bb620b30d58f8454602211f8e5d61da97c070e6091c72f5a003bc` |
| `TestDCSV1404SearchRankingEvalFixture` | PASS in both runs |

| Repository | Pinned commit | Evidence | Queries | Passages verified | Unverified | Artifact sha256 |
| --- | --- | --- | --- | --- | --- | --- |
| corvint | `3dc980b7aec44eb4f880f3bdaec2fc2a23da2102` | full | 25 | 504 | 0 | `602f20941f03a866e33d3f85644ad8ed2007f9347c55b9578499d8cb9636d855` |
| beamfall | `947a28cc384b40643f7417b334f6b3490aa2b206` | digest-only | 25 | 570 | 0 | `ba514557365b3b04fd33336637ff2842e552b9373969176f51675cbc6d7e9ba6` |
| vue (`vuejs/core`) | `148fdacdc3a67aaa2b8d1b615da227c3fcc2df53` | full | 25 | 886 | 0 | `5d870ff5d707e169d100548e27a9afd00b38ca76a960271c31d3c9439704b927` |

The pinned checkouts, manifests and query set are those of
[the 2026-11-18 record](2026-11-18-rc4-docs-qualification.md). For corvint and vue every query
verified the same number of passages as the run behind the previous pin. That run's retained report
(sha256 `51800e0dcdfb250e23acf0deab35e9a75a533283022b7f6ffb3f69bab92138bd`) records 504 for corvint,
570 for beamfall and 886 for vue; the 2026-11-18 record did not state those counts, and the 502 and
504 in its table are from its first run, before the runner repair. The artifact digests above differ
from that report's, which match the 2026-11-18 table.

The `git status` digests before and after every repository's run are the empty-input digest, so the
runs left each checkout unchanged.

## Pin

`docs/specs/rcf-qualification.json` names this commit and report. It holds for a candidate only
while `go run ./tools/rcf-currency --candidate FULL_SHA` reports no trigger-path change from it.

# 2026-12-26 RC5 shell witnesses and documentation qualification (V1-4850)

The macOS full gate in [run 51895437278](https://github.com/beamfall/corvint/actions/runs/51895437278)
reported 11 missing source markers in `TestEvaluatedSourceAgreesWithShells_NSAV0820`.
The same 11 failed locally under macOS Bash 3.2.57. Bash 5.3.20 on macOS ran ten of them.
The remaining case reads `/proc/$$/fd/0`, which macOS lacks.

Only the live Bash test changed. A named subtest reports each unsupported case before execution.
On macOS, Bash 3.2 lacks the syntax or pipe behavior required by ten fixtures. The procfs
case is excluded on macOS regardless of Bash version. All other witnesses must still emit the
marker. The static checks, dash fixtures and product code are unchanged.

| Host and Bash version | Static cases passed | Bash witnesses passed | Bash cases skipped | dash witnesses passed |
| --- | ---: | ---: | ---: | ---: |
| macOS arm64, 3.2.57 | 134 | 106 | 11 | 16 |
| macOS arm64, 5.3.20 | 134 | 116 | 1 | 16 |
| Linux amd64, 5.3.9 | 134 | 117 | 0 | 16 |

The seven related tests passed on both Mac runs. All 161 top-level shell tests and
`make changed-checks` passed on Linux. `corvint impact` covered the changed test.
The installed binary declined `affected` because its source was stale. A source build
selected 110 tests and 152 drivers with 35 unresolved packages for the shell change.
The pin files have no JSON reverse-import rule. Release gates still apply.

## Qualification on the repair commit

The shared `internal/liveverify/affected/*/*.go` trigger requires requalification under
RCF-V1-010, RCF-V1-013 and DTP-V1-008. Both pins name
`64e9f5def60ca28a9087d28b8d3833a27ca2c43e`
(tree `b620abebac8e7178814c57cbe42d3f139ec574a8`). Go 1.27.5 on Linux/amd64 ran
`make rcf-qualify` and `TestDTPV1004Qualification` twice following the
[release runbook](../RELEASE-RUNBOOK.md). The frozen sets and pinned repositories match
the [previous qualification](2026-12-25-rc5-docs-requalification.md). Both pairs of
reports compared byte for byte equal. No passage was unverified.

| Qualification | Queries passed | Verified passages | Report SHA-256 |
| --- | ---: | ---: | --- |
| Docs search | 75/75 | 1,960 | `8f9b4060fd6da0a54afeba6bb7bf819f17cf2db708808d671e0fdf90e733e918` |
| Docs tools | 45/45 | 681 | `08f922dbdd4e41258367046b93d7583c296090f1865cff3ec37e3b61bb4a38f3` |

On macOS arm64, both uncached runs of `TestDCSV1404SearchRankingEvalFixture` passed
(RCF-V1-009), as did the two frozen query set tests and all four DTP-V1-005 failure tests.

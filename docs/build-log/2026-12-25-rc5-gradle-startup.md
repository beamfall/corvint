# 2026-12-25 RC5 Gradle startup cost (V1-5833)

The Gradle selector compiled 179 fixed regular expressions during package initialization,
including for commands that never inspect a Gradle build. The first change wrapped them in
`sync.OnceValue`. A temporary test compiled all 179 and verified pointer reuse. Reversing the
mechanical changes and formatting recovered the original 11 files, covering 308 uses.

Review of [PR 314](https://github.com/beamfall/corvint/pull/314) found that the derived
`anyRootDirectory` expression still called `rootReference()` during package initialization.
The follow-up defers both constructing and compiling the derived expression until first use.

## Measurements before the follow-up

These timings and allocation counts cover the first change at `a7c893f77`.
They do not measure the additional effect of deferring `anyRootDirectory`.

The baseline was `d0f6038769cc8ef71b3bf7e7d5c36e8f42dc1aa7`. Matched Go 1.27.5 builds on
darwin/arm64 ran three warmups and 40 timed trials per binary, alternating execution order.
Medians include process startup. The Gradle case started a fresh test process for
`TestGMSV0007CoreChangeSelectsDependents` each time.

| Command or test | Baseline | With lazy compilation |
| --- | ---: | ---: |
| `--version` | 29.09 ms | 24.53 ms |
| Indexed `impact` | 64.34 ms | 61.51 ms |
| First Gradle selection | 12.87 ms | 11.29 ms |

Go's initialization trace for `gradlemodules` fell from 4,304,576 bytes in 28,471 allocations
to 1,987,032 bytes in 13,439 allocations. Every command exited successfully. The impact packets
were byte-identical, including the same 11 results omitted by the limit. The shared host and
small fixture limit what these measurements say about larger projects.

## Verification

All 93 top-level Gradle tests and nine session caller tests passed, as did package vet,
`changed-checks`, Windows vet for both modules and `git diff --check`. These checks covered the
isolated startup change. The installed Core declined `affected` because its source was stale.
The baseline build selected 113 tests and 152 drivers, leaving 23 unresolved packages.
The combined release still needs its own gate.

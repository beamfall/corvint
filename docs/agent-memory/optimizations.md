---
name: optimizations
description: Performance and refactor improvements to apply
updated: 2026-12-22
---

# Optimizations

Performance wins and scoped refactors. Remove the entry when applied. Entries are dated, newest first, and kept to one short paragraph. The public tree starts this backlog empty.

This backlog now lives in the Corvint task store (`.taskman/`, read and written with `corvint-tasks`; see `AGENTS.md` §Agent routing). Do not add entries here: file a ticket with `corvint-tasks ticket create` and label it `agent-memory`.

<!--
### YYYY-MM-DD <area>: <one-line title>
One paragraph: what, where (file:line), why it matters, and what done looks like.
-->

### 2026-12-22 gate: test several packages at once by default (V1-5815, applied)
`GO_TEST_P` in the `Makefile` sizes the gate's package parallelism, max(1, CPUs/4) unless set
(GOC-V0-093). Measured with `script/heavy.sh go test -count=1` over 30 `internal/` packages on
linux/amd64, 32 CPUs, 31 GB of memory, `GOMAXPROCS=8`, warm build cache, other work on the host
(1-minute load average before and after). One run each, all 30 packages passed every time:

| `-p` | Wall time | Load average | Failures |
|---|---|---|---|
| 1 | about 268 to 315 s, derived | 15.9 to 24.5 | 0 |
| 4 | 90 s | 25.5 to 20.7 | 0 |
| 8 (default here) | 57 s | 20.1 to 15.9 | 0 |
| 16 | about 43 s, derived | 24.5 to 25.5 | 0 |

The gate's `go-test` step sets no `GOMAXPROCS`, so its times will differ from these. The derived
rows leave out a wait: a `sleep 600` that the `internal/groupreap` tests left behind (fixed since)
held the scratch lock of the next `script/heavy.sh` run, so the wrapper reported 733.5 s and
391.3 s. The start is the leaked process's recorded start plus 600 s; for `-p 1` that start is known
only to within the 57 s run that leaked it. One run at each value shows no flake but cannot rule one
out. 8 stays the default because 16 gained about 14 s here and four `script/heavy.sh` slots of 16
would oversubscribe the host. A full gate at the new default, three times, is still to be measured.

# Live verification overlap and CI timing (V1-5777, V1-4988)

On PR #272, job 155286534649 reported fixture setup failure, two stale runs and
a passing third run. The test spent 300 seconds waiting for the second run to
pass. Running is published before compilation. The fixtures now signal startup
from the executing test and wait until the session queues each expected digest
before completing. GLTP-V0-046 and GLTP-V0-047 still require a stale first run
and the latest scope. Tests share one private package compilation cache and
execute every fixture with Go test caching disabled.

On macOS arm64 with Go 1.27.4 the two overlap tests took 8.813 s before and
4.503 s after synchronization and cache reuse. Repeated cancellation testing
also caught a fixture that could return success after its shell child exited
early. A child now reports its own PID and the test checks liveness before
cancellation and absence after shutdown. Both cancellation and debounce passed
15 race-enabled iterations each. Review caught a dropped drain in the failed
digest test. The corrected package passed three race-enabled iterations.

In job 155286534644 the MCP first call took 2,914 ms against 7,374 ms to
rederive. V1-4988 records a similar miss. DCR-V1-418 still requires a 3x
speedup. On a miss only, both additional fresh registry measurements must
meet the same ratio against their own rederivations. The regression test
rejects two misses even with a passing sample between them.

| 66,752,193-byte fixture | First call | Rederivation | Warm p50 | Peak RSS in bytes |
| --- | ---: | ---: | ---: | ---: |
| Base 581b1f14f | 408 ms | 4,027 ms | 70 ms | 572,637,184 |
| Candidate | 554 ms | 2,636 ms | 63 ms | 554,106,880 |

These single local samples under concurrent load both passed on the first
measurement. They establish no change in production query speed.

Both CIN-V0-011 floors at 8205ecabb failed the CIN-V0-010 ancestry check on
main. The owner approved moving both to 581b1f14f on December 18. The same
pin-lag script returned 1 before and 0 after. Existing selection controls,
sampling, and full-run fallback conditions remain unchanged.

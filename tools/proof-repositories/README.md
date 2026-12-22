# Proof repositories

Private release-evidence tool for V1-5827, contract `docs/specs/proof-repositories-v1.md` (PRR-V1).
It pins, fetches and checks the public repositories that carry the 1.0 selection proof, seals the
held-out pools, draws from them and gates held-out runs. It is not a product command. It never runs
fetched content and never writes to a remote. `tools/fault-harness` generates and runs the faults.

```sh
GOTOOLCHAIN=local go build -o /tmp/proof-repositories ./tools/proof-repositories
/tmp/proof-repositories check-manifest --manifest benchmarks/proof-repositories/named/go.json
/tmp/proof-repositories check-rule --manifest benchmarks/proof-repositories/named/go.json
/tmp/proof-repositories fetch --manifest benchmarks/proof-repositories/named/go.json \
  --dest /tmp/prometheus
/tmp/proof-repositories seal-pools --named benchmarks/proof-repositories/named
```

`proof-repositories --help` lists the commands and `proof-repositories COMMAND --help` prints one
command's flags and an example. Exit 0 means the check passed, 1 a named refusal
(`refused: CODE: detail`) or a blocking result, 2 an invocation or input error.

| Step | Command | Refuses |
|---|---|---|
| Pin | `check-manifest`, `fetch`, `verify-checkout` | a moved or unavailable pin, a changed lockfile |
| Playwright flows | `check-flow-file` | a flow file that is not frozen, or changed since |
| Rule | `check-rule`, `hash-rule`, `check-swap` | an unmeasured or failing value, a held-out swap |
| Pools | `seal-pools` | under five entries, a touched candidate, a missing search |
| Draw | `draw`, `verify-draw`, `freeze-list` | any other tag, late pools, a second draw |
| Held-out runs | `gate-heldout`, `plan-e2e`, `verdict` | early runs, flows, narrowed E2E, one run |

Files are strict JSON with a `profile`. A file that must not change has its digest beside it in
`FILE.sha256`, in `sha256sum` format. A measured value is `OBSERVED` with its method, source and
date; a value nobody measured is `NOT_OBSERVED` or `NOT_RUN` with the reason, and never passes a
check. An empty `mirror` means the owner has not created that mirror; no URL is assumed.

The seed of the real draw is the commit of `v1.0.0-rc.4`, once that tag is pushed. `draw
--fixture-seed` rehearses the draw and marks its record as a fixture, which every later step
refuses as evidence. `testdata/fixture-draw` holds such a record, computed outside this tool.

`gate-heldout` records the benchmark box as the operator states it. The tool checks the operating
system, the tag, the pin and the flow files; it cannot prove which machine it runs on.

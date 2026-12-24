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
  --dest /tmp/lazygit
/tmp/proof-repositories seal-pools --named benchmarks/proof-repositories/named
```

`proof-repositories --help` lists the commands and `proof-repositories COMMAND --help` prints one
command's flags and an example. Exit 0 means the check passed, 1 a named refusal
(`refused: CODE: detail`) or a blocking result, 2 an invocation or input error.

| Step | Command | Refuses |
|---|---|---|
| Pin | `check-manifest`, `fetch`, `verify-checkout` | a moved or unavailable pin, a changed lockfile |
| Playwright flows | `check-flow-file` | a flow file that is not frozen, or changed since |
| Rule | `check-rule`, `hash-rule`, `check-swap` | an unmeasured or failing value, an unjustified or held-out swap, a rule that main or the first candidate tag hashed differently |
| Pools | `seal-pools` | under five entries, a touched candidate, a missing search, a pool that differs from the tagged one, or before a tag from the one on main |
| Draw | `draw`, `verify-draw`, `freeze-list` | any other tag or seed, late pools, a second draw, a changed slug |
| Held-out runs | `gate-heldout`, `plan-e2e`, `verdict` | early runs, an edited list, flows, narrowed E2E, one run, absent evidence |

Files are strict JSON with a `profile`. A file that must not change has its digest beside it in
`FILE.sha256`, in `sha256sum` format. A measured value is `OBSERVED` with its method, source and
date; a value nobody measured is `NOT_OBSERVED` or `NOT_RUN` with the reason, and never passes a
check. A field that is absent or null is refused with `evidence-missing`, never read as zero; write
an empty list as `[]`. `check-manifest` lists as `open` what is not pinned yet, version ranges
included. An empty `mirror` means the owner has not created that mirror; no URL is assumed.

The suite time is the median elapsed CI time of the latest 20 qualifying runs (PRR-V1-001).
`suiteTime` in `rule.json` states the whole definition, and a rule that states another one is
refused with `rule-invalid`. A manifest lists each run with its ID, attempt and elapsed minutes. The
tool computes the median and refuses a wrong count, an attempt other than 1 or a stated value that
differs from the median with `manifest-invalid`. It does not ask GitHub whether the runs are real.
Elapsed time is not the cost of a replay: the JupyterLab runs have a median of 14.7 minutes elapsed
and 135.7 summed.

A swap needs a measured value of the primary that fails. For the green rate and the suite time,
`check-swap` also accepts proof that the rule's source does not exist for the primary: a
`NOT_OBSERVED` value with a reason, a date and an https URL of that repository on `github.com` or
`api.github.com`. It then prints `cannot be measured by the rule`. The tool does not open the URL;
a reviewer has to confirm that it shows the reason.

Every command that takes `--rule` reads each version of the rule's hash file in the history of
`origin/main`, or `main` if the clone has no `origin/main`, and of the first candidate tag. A
different hash there is refused with `rule-hash-mismatch`, also after the file is rewritten or
deleted. A shallow clone and a repository without main are refused with `seal-ref-unreadable`. A
rule file at another path or outside a repository has no history to compare.

The seed of the real draw is the commit of `v1.0.0-rc.4`, once that tag is pushed. The tag
has to be on a remote whose address is not the clone's own path or `file://` URL. The pools are read in
`benchmarks/proof-repositories/heldout/` and the record is `draw.json` there; another place is refused
with `draw-invalid`. A record that any commit reached by a ref of the clone held forbids another draw.
`verify-draw`, `freeze-list` and `gate-heldout` read that tag and the pools in its commit again
(`--repo`, `--remote`, `--pools`) and recompute the draw; they do not trust the record. If the
`draw.json` in its place, on disk or in that history, has another seed, they refuse with
`held-out-already-drawn`. For a real draw all four commands refuse a shallow clone with
`history-incomplete`.

`draw --fixture-seed` rehearses the draw and marks its record as a fixture. `verify-draw` and
`freeze-list` accept it for the rehearsal, print `FIXTURE` and keep the mark; `gate-heldout`
refuses it. A verdict on fixture runs is `FIXTURE_PASS` or `FIXTURE_BLOCK` and always exits 1.
`testdata/fixture-draw` holds such a record, computed outside this tool.

`held-out-run.sh` does one drawn repository after its fault set is sealed: the gate, the E2E plan,
two runs of `fault-harness run`, their `held-out-run` records and the verdict. Its header lists the
inputs.

A held-out run is accepted only on the pushed tag `v1.0.0-rc.6` or a later candidate
(`held-out-before-rc`). That is the narrowing candidate of `RCF-V1-002`. If a blocker rebuild takes
rc.6, raise `firstHeldOutIndex` in `heldout.go` to the number of the narrowing candidate first.

`gate-heldout` records the benchmark box as the operator states it. The tool checks the operating
system, the tag, the pin and the flow files; it cannot prove which machine it runs on.

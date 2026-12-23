# V1-5837: `corvint review` checks evidence and no longer gives guidance

Date: 2026-12-22

`corvint review --base FULL_SHA` recomputes the affected plan for the range and reports whether the
recorded evidence covers it (RVE-V1-001 to 009). The change `review-evidence-check` still waits for
the owner, so every requirement text here and every amended line in an older contract is a proposal.
The aim of each choice below is the same: evidence that is missing or unclear never gives `CLEAN`.

## Decisions

- **Receipts are found by name or by default.** Named `--receipt` files replace the defaults.
  Without any, every `test-run*.json` in `<git-dir>/corvint/` is read, so a sharded run counts
  whole. More than 256 defaults make the input `NOT_OBSERVED`. A named file that cannot be read is a
  refusal; an unreadable default is `NOT_OBSERVED`.
- **A receipt counts by tree.** Another tree, a dirty source, an incomplete receipt or an unknown
  adapter is not counted. Its passes never count. A failure recorded on the head tree always does,
  and wins over a pass in another receipt.
- **A counted receipt is always needed**, also when the plan selects nothing.
- **`INCOMPLETE` wins over `FINDINGS`.** The findings stay listed.
- **`FULL`, `UNKNOWN` and the kill switch need every unit.** The plan input is `OBSERVED` only when
  the whole set has a counted pass. An active kill switch is held to that rule in every scope.
- **Mandatory checks block `CLEAN`.** A check the plan names outside the runners, such as
  `make gate`, leaves no receipt, so the input `checks` is `NOT_OBSERVED`. A repository whose
  Makefile declares a `gate` target therefore reaches `INCOMPLETE` at best.
- **A pass must be as wide as the selection.** A whole unit needs a run without a narrowing flag,
  all numbered slices of the recomputed partition, or the same `-run` pattern the plan selects.
- **`NO_TESTS` counts only for a Go package without test files.** `EXCLUDED` never counts.
- **Flow evidence comes from the same receipts.** They become one synthetic receipt that the flow
  status reader joins; no second reader of the format decides anything.
- **An unproved reach is not a gap.** When the impact graph is not bounded and a flow outside the
  known reach lacks a run, the input `flows` is `NOT_OBSERVED`.
- **The E2E inventory needs a settled plan**: bounded, or full with every unit passed.
- **No flow declaration at the head** gives `OBSERVED` with reason `not-declared`. A declaration
  removed inside the range is `NOT_OBSERVED`.
- **Ticket criteria are never claimed as satisfied (proposed).** The open question was how evidence
  names a criterion. The proposal is its position plus `acceptanceRevision`, with no Tasks change.
  The ticket format records evidence for the ticket and holds no position, so with `--ticket` the
  input `criteria` is `NOT_OBSERVED` and each criterion without evidence at the current revision is
  listed. Without `--ticket` the kind was not asked for and does not block `CLEAN`.
- **Docs never change the verdict.** `stale-docs` is advisory, and an absent docs file is
  `not-requested`.
- **`UNKNOWN` binary freshness** makes the plan `NOT_OBSERVED`. A stale binary is a refusal.
- **No `review` tool over MCP.** RVE-V1-010 allows it only as a row of the accepted tool table,
  which has none and is a closed list. A test keeps it off both servers. Adding the row belongs to
  that table's contract and its owner.
- **The consumer contract has a fixture consumer.** `reviewcheck.Consume` reads the body for each
  consumer kind. The two scenarios on a Tasks gate need changes that are not built: NOT_RUN.
- **The guidance review is gone.** `features` and `overview` answer the same bytes as before; that
  test was written before the removal. `internal/appflows/review.go` is another feature and stays.

## Known limits

- A skipped Go test, or a skipped provider test inside a passing file, is not visible in a receipt.
- The inventory lists test files and not single tests, so a file with one link counts as linked.
- A changed language without a test suite is listed by the plan and is not a finding.
- A numbered slice counts only under the partition files of the repository. One from a run with a
  written shard plan does not, so its unit stays a finding.
- A multi-project browser variation is not proved by receipt rows and stays a finding.

Rollback: revert the commits of V1-5837. No stored data changes format.

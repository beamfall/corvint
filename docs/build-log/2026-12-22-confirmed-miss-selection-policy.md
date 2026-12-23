# A confirmed miss turns its runner's selection off

V1-5109. The library that held a confirmed miss, `internal/runnerpolicy`, had no production
caller and was removed. Nothing stopped a runner from narrowing after a confirmed miss, and no
place held the owner's sampling rate.

`.corvint/selection-policy.json` now holds both. A confirmed miss forces its runner to its full
command through the `CORVINT_SELECTION` switch, so every surface that honours the variable honours
the miss: `corvint affected`, `corvint test`, `corvint ci plan`, the MCP tool and the watcher.
`tools/gate-affected-select` and `script/heavy.sh` also read the file themselves, because CI pins
an older planner and a lane may hold a manifest written before the miss was recorded. Until the
planners CI pins contain this change, CI honours a miss for Go only.

## Decisions

- The file is read at the compared base, at HEAD and in the working tree, and the union counts. A
  change can add a block for itself but cannot lift one its base holds.
- The block covers the runner, not one boundary class of it. That runs more tests than
  RSP-V0-037 asks for. No production plan records a class today, so a narrower block has no proof.
- A record is cleared by a reviewed deletion with an entry made from
  `TEMPLATE-rsp-baseline-update.md`. The exact-identity requalification of RSP-V0-057 is not built.
- An unset rate does not send existing runners to a full run. RSP-V0-046 keeps the existing plans
  in force until a rollout step enables a runner.
- `tools/selection-miss` prints a policy and writes no file, so a person commits the record.

## What the parity test found

`TestRSPV0038LocalSelectionIsNeverNarrowerThanCI` compares three package sets for one base and
head: CI's selector, `corvint test` and `script/heavy.sh --plan`. With a miss recorded for Jest,
CI ran every Go package and `corvint test` ran one: a plan has one scope for all its runners, and
the Go selector took the Jest block for its own. The selector now drops that entry when its text
equals what the policy it just read says about other runners alone. An entry `CORVINT_SELECTION`
had a part in still runs everything, so `CORVINT_SELECTION=full:jest` keeps its earlier result.

Making `corvint affected`, the selector and the script ignore the policy, one at a time, fails the
tests of each. Reverting this change restores the earlier selection; removing the policy file does
the same without a revert.

2026-12-23: the owner accepted AZU-V0-10040 to AZU-V0-10042 and the amendments of RSP-V0-037, RSP-V0-038,
the RSP failure table and open question, and TSP-V0-8131. With no spot-check rate set, plans stay narrow.

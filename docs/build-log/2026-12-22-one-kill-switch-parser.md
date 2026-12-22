# One kill-switch parser, and what `full` does to a plan (V1-5838)

Date: 2026-12-22

NMS-V1-008 and GHA-V1-009 are one behaviour, so it is built once and cited by both.
`internal/testrunner/killswitch` holds the only parser of `CORVINT_SELECTION`;
`TestNMSV1008OneParserForEverySurface` fails when another product or tool source names the
variable or cuts a `full:` value.

## Decisions

- **`full` reuses the plan's UNKNOWN state.** The `affected-plan` documents have no FULL scope and
  their shape is frozen. A plan with scope UNKNOWN and an unknown entry already makes every reader
  run everything, so `full` sets that, adds the unknown `kill-switch` and the degradation of the
  same name, and the compact verdict says `scope=full`. No field was added.
- **A runner list widens the plan too.** A plan has one scope for all its runners, so any active
  switch makes it UNKNOWN. The unit list stays as it was: it names files and packages, not runner
  instances, and stderr says it is not a complete selection. What the plan holds for one runner
  widens for that runner only: the Go package list, command and line selection, the RSpec and pytest
  commands, and the Playwright selection and end-to-end scope. Review found the first version left
  most of these narrowed under `full:<runner>`. Jest, Vitest and Minitest have no such part.
- **CI jobs and path briefs widen on any active switch.** A declared job or a brief can mix
  runners, so `full:jest` cannot be applied to part of it: `affected jobs` runs every declared job,
  and `context --path` lists no plan and gives the reason.
- **`context --path` does not exit 2 on an unknown value.** It is a brief, not a selection. It
  withholds the plan with reason `kill-switch-value-unknown`, so nothing narrowed is shown.
- **`affected audit` refuses an unknown value and ignores a valid one.** It measures the selector;
  a switch would only make it measure nothing.
- **The MCP view stays stricter on a repeated runner.** `full:jest,jest` is one runner on the
  command line and unknown in the tool (`TestMTTV1008Grammar`). Both select every test in the tool.
- **No hook command exists in this tree** (decision 0594 removed it; `agent-packages` owns the new
  one). `killswitch.Read` is the answer it must give: an unknown value selects every test and names
  the value. The tests cover that function, not a hook command.

Rollback: revert the commit; `corvint test` and `corvint watch` keep the switch they already had.

# Playwright configs with module.exports and a spread base (V1-5843)

JupyterLab's `galata/playwright.config.js` exports `module.exports = { ...baseConfig, projects: [...] }`
with `baseConfig = require('@jupyterlab/galata/lib/playwright-config')`. `inventory refresh` recorded
no test for it and reported `ok` true.

## Decisions

- **The spread is not provable from the checkout.** `lib/` is compiler output, ignored by Git and
  absent from a clean checkout. Its source, `galata/src/playwright-config.ts`, sets no membership key
  today, but reading it would assume how the package name resolves and that the installed build
  matches the source. The static profile therefore keeps the config unresolved and names the spread
  and the keys it can set (TJAA-V0-1163).
- **Refresh reads membership from its own listing (TJAA-V0-1164).** The `playwright test --list`
  report carries each project's resolved `testDir`, `testMatch` and `testIgnore`. Refresh ran that
  command itself in the bound tree, so the report is a better source than a guess about the package.
  The check that the listing names exactly the files those projects select still runs. The receipt
  says when this happened.
- **`corvint affected discovery` is unchanged.** It converts a listing the caller supplies, and the
  accepted TJAA-V0-019 refuses a config whose membership is not static. The selected-projects plan is
  unchanged too: it runs without a listing.
- **A fully overridden opaque spread stays unresolved.** The profile refuses a literal global `grep`,
  `grepInvert`, `testMatch` or `tsconfig`, so no config can set all the keys again. Accepting a spread
  that covers only `projects` and `testDir` would miss a base `testMatch`.
- **A config with `export default` and an earlier `module.exports`** still resolves through
  `export default`. That is the behavior before this change, kept because no config that resolves may
  change.
- **`inventory refresh` exits 1 with `ok` false** when an instance it selected failed, for every
  runner, since all record failures in one place. The file is still written (TIV-V1-011). Exit 2 stays
  for a refusal that writes nothing. No script, workflow or Action in the repository calls the command.

## Limits

- A global `grep` in the hidden base is not in the listing. A whole file it leaves out of a project is
  refused; cases it leaves out of a listed file are not seen.
- The hidden base is not bound by the inventory record. A change to it can move a file into another
  project without making the record stale, as for a Vitest or Jest preset. The instance is unproven,
  so files the record does not hold are still planned.

2026-12-23: the owner accepted one more sentence of `TIV-V1-011`: a refresh whose lister fails for
a selected instance reports `ok` false and exits 1 after writing the file.

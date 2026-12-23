# Flow links on a large repository (V1-5842, 2026-12-22)

## What was wrong

`corvint-docs flows propose --links` builds the commit's import graph under 1,024 Git operations.
JupyterLab at `9ae268ff` needs 2,841, so the build failed. The error was dropped and every
proposal said `static-reach:absent`, which reads as "no path found". A declaration that was not
committed gave an empty result and exit 0.

## Measurements

JupyterLab, 3,166 files and 697 directories, read through the commit on linux/amd64 with other
builds running:

| Build | Operations used | Units | Time |
|---|---|---|---|
| Before, bound 1,024 | 1,024, then refused | none | about 1.2 to 1.4 s |
| After, bound 16,480 | 2,841 | 1,587 | 2.2 s |
| Working tree, used by `affected` | no Git bound | 1,587 | about 0.5 s |

One object session already serves every read, and the plugins share the directory listings. The
1,814 distinct files alone exceed 1,024, so more sharing could not have fixed this. The "After" row
is the first version of this change. With the read-once source below the build needs 2,693.

## Decisions

- The bound is `gitrun.ScaledOperations` over the commit's files and directories, capped at the
  400,000 entries a source walk accepts. Time and byte limits are unchanged. Four operations for
  each is an allowance, not a proven need.
- The build reads each file of the commit once. Resolvers open a shared JSON file again for every
  importer, and 400 files that import the same 8 ran out of a 2,792-operation bound.
- The cause goes into the existing `static-reach:absent` citation. No output field was added.
  The directory walk hides why a listing failed, so the proposal's source keeps that error.
- `BuildFS` returns an error or a graph. The graph can still hold imports it could not resolve,
  so a bare `static-reach:absent` only says that no path was found among the resolved imports.
  Citing the unresolved ones is left for a follow-up. The citation has a form for a graph returned
  with an error, tested as text only, because no build does that today.
- An uncommitted declaration is an error (exit 2), also without `--flow`. Rejected: exit 0 with a
  note, because a script that reads the JSON would still see "no proposals". It uses the general
  error code, because this command's specific codes are named in its specification and a new one
  would be a new contract. A declaration committed as a symlink is refused with its own message.
  Otherwise only a file missing from the commit is reported. Uncommitted edits to a committed file are not, since accept itself makes them.

## Other users of a graph

| Place | Graph | Result |
|---|---|---|
| `flows accept` | same builder as propose | repaired with it |
| `corvint affected` with accepted links | working tree, no Git bound | not affected; narrows |
| `flows impact` | working tree, no Git bound | not affected |
| `flows status`, gaps, dangling checks | none | not affected |

`TestFLPV1003GraphBudgetScalesWithCommit` accepts a link on a commit past the old bound and sees
it narrow. `TestFLPV1010NoGraphNeverNarrows` keeps the linked test when there is no graph.

Rollback: revert this change. Links accepted with a cause in their evidence stay valid, since
evidence is free text.

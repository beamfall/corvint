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
1,814 distinct files alone exceed 1,024, so more sharing could not have fixed this.

## Decisions

- The bound is `gitrun.ScaledOperations` over the commit's files and directories, capped at the
  400,000 entries a source walk accepts. Time and byte limits are unchanged.
- The cause goes into the existing `static-reach:absent` citation. No output field was added.
  The directory walk hides why a listing failed, so the proposal's source keeps that error.
- `BuildFS` returns a complete graph or none. The citation has a form for a partial graph, tested
  as text only, because no build can produce one today.
- An uncommitted declaration is an error (exit 2), also without `--flow`. Rejected: exit 0 with a
  note, because a script that reads the JSON would still see "no proposals". It uses the general
  error code; a new code would need a requirement. Only a file missing from the commit is
  reported. Uncommitted edits to a committed file are not, since accept itself makes them.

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

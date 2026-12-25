# Shell sources that no command word shows

Date: 2026-12-25. Ticket: V1-5839. `NSA-V0-820` to `NSA-V0-827` in
[the shell spec](../specs/native-shell-affected-test-v0.md), proposed.

The shell reader held a file for `. "$X"` only where the source command stood as a literal word. A script that
reached it through `eval`, `trap`, an alias, a computed word, a pipe or arithmetic was read as bounded.

## Decisions

- **Text a builtin runs is read as the file's own commands**, as the text of `bash -c` already was. A literal
  script in it becomes an edge. Only what stays unknown holds the file.
- **An unknown part holds only where it stands for a whole command.** The first version held for each such
  string, trap and test operator and raised the held scripts of `script/` from 2 to 54.
- **A function's `"$1"` is what the file's calls give it.** `wait_for` and `on_target` in `script/` are
  written that way and always called with literal text.
- **An environment name with a default counts as its default**, as an unset `"$cmd"` in command position
  already does. The alternative holds `gate-affected.sh` and `pre-push-windows-vet.sh` for every change.
- **A command word that `read` fills holds only when the file itself holds source text.** Holding for every such
  word held `heavy.sh` and `changed-checks.sh`, whose words come from their caller.
- **Forms that only some shells run hold.** They have no single right reading.

## Measurement

| Units of `script/` (207) | `main` | this change |
|---|---:|---:|
| held as a dynamic source | 2 | 3 |

- New: `script/batch-regen.sh`, whose `run_step` function evaluates `cmd=$2`. Kept: `batch-precheck.sh` and
  `proof-tour.sh`.
- `script/check-ai-coauthor-trailers_test.sh` runs `bash -c "$recovery"` on a line it cuts from another program's
  output. Nothing bounds that, so its entry moves from `.corvint/shell-read-scopes.json` to `.corvint/unbounded-readers.json`: the
  test is selected for every change.
- Outside `script/`, `tools/narrowing-measure/replay.sh` is held for `eval "exec $1>..."`.

## Review

An independent review of the first version found ten defects: lost holds and edges against `main`, misread
`printf` formats, `|&`, here-strings and process input, names that later commands empty or set, evaluators
behind empty or computed words, cubic time on nested `eval`, and `[[` operators that dash runs. All ten are
fixed and have rows or tests.

A second independent review of the repaired version found no lost hold or edge. It found needless holds
(`$CC $OPTIONS` with options added in a loop, `$LINT .`, `xargs bash -n`), two slow shapes (one real script took
1.8 s) and about 40 missed forms, which `main` misses too. The holds, both slow shapes and the forms within reach
of the rules are fixed with rows; the rest are limits in `NSA-V0-827`. Over the 1,464 shell scripts of the review
host, `main` holds 154 and this version 200. Most of the 46 evaluate a string the file does not fix, such as
`eval "$(tool env)"`.

Two generated checks followed, run by hand and not kept as tests:

- 20,919 scripts nest the listed forms two or three deep around one source or run command. bash or dash reach
  the target in 17,798. The first run missed 147 of those, this version misses 4, and `main` misses 13,157. The 4 are
  the string-in-a-string limit of `NSA-V0-827`.
- 96,000 scripts (test literals, the repository's scripts, mutations, and the set above), on three seeds: no
  hold, edge or path token of `main` is lost. `main` panics on some, an expansion that never closes before
  `cat "$F"`; that is fixed here.

## Evidence

Each listed form is a row of `evaluated_test.go`. bash 5.2.21 and dash run the rows and print the marker of the
sourced file. bash 3.2 was not available, so the row for a backslash that ends the text has no oracle here
(`NOT_RUN`). Nine forms held on `main` already: `bash -ec`, `bash -lc`, `bash -e -c`, a
here-string, a here-document, `bash -c "$(printf ...)"`, `${S:-source}`, a string from an array, and an empty
process substitution. Their rows stay as regression tests.

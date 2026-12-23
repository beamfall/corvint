# Changes that reached a test the plan did not select

Lane rc5-missed closes five cases where `corvint affected` could miss a test. Every change only
adds selections, holds or refusals.

## Gradle: V1-5803 and V1-5825

V1-5803 did not reproduce on this base. The regression test records the correct behaviour.

V1-5825 selects FULL when the block of a task type whose members are not listed uses the name of
a script value. It also does so when the `val` is local to an outer lambda, which Kotlin resolves
before the receivers, so some of those plans are wider than Kotlin needs.

Neither Android repository shows a narrowed plan on this base, before or after the change, so
"stays narrowed" could not be observed there. All 7 Kotlin and resource probe files selected
FULL for unrelated reasons: beamfall-android (55f288cfba70) reads `settings.gradle.kts` from a
directory that is not modelled, and beamfall-android-ui (46199793ac7f) reads a path from
`BEAMFALL_SERVER_REPO`, which no `gradle.computedReads` entry vouches for. The new check itself
found nothing to refuse in any `*.gradle.kts` file of either repository.

## Python: V1-5627

A string literal that names a listed directory is no read. One that names nothing listed is kept,
because the change may delete its file. Docstrings are kept too, since a program may read one
(`__doc__`); they launch nothing, though (AFP-V0-884). A scratch estimate over this repository (119
Python files, 10,755 tracked files) found that counting directories would give 7,831 files a new
reader, 12,174 pairs of file and reader. The rule as built gives about 2,400 pairs, and at most 12
readers for one file.

The repository's own plans showed one cost worth a rule. Four harnesses under `benchmarks/` name
`.corvint/change.cem.json`, the sidecar of repositories they create. Every seal commit changes
that path, so every sealed change reached the Python plugin and named its two frontiers. A Python
unit without tests now reads the sidecar only through a literal that can place it in this
repository (AFP-V0-882), as Go units already do. The cost is a residual: a module without tests
that builds the repository root in code (`Path(__file__).parents[2]`) and reads the sidecar there
is not selected, as before this lane.

`benchmarks/untouched-repository-v1/harness.py` names `README.md` alone, which matched every
README of the repository. A script without tests that nothing imports or runs selects no test, so
its read only names Python's frontiers. A CI job of unmodelled steps and a `go vet ./...` target
depend on every unit and do not count as users. Such a script now reads a lone file name only
where its literals can place it (AFP-V0-883, the relation of AFP-V0-072). I did not apply the
relation to imported modules: their callers may supply the directory.

A `%` conversion is computed text. Read as written, `"%s/a"` in `.github/consumers/gate_test.py`
gave the token `s/a`, which matched 1,698 files (`changes/archive`), and `"%sdata/in.json"` missed
its file. With the conversion removed the test reads 11 files.

## Shell: V1-5013

The relation between a written name and a run name covers the whole file and compares only the
last path component. Following one here-document to one run needs the order of commands, the
working directory and every branch, and an error there would lose a selection. The cost is that a
file which runs any script it writes has all its here-documents scanned.

A here-document with a quoted delimiter expands nothing when written, so its commands resolve
against its own assignments first and the values the file gives, which it may inherit. `$0` there
is the written script. Its own directory forms resolve beside the place it is written to, while a
value the writing file computed keeps the writing file's directory (AFP-V0-787).

`script/heavy.sh` runs scripts it writes, and it also keeps Perl programs in variables
(`read -r -d '' slot_perl <<'PERL'`, then `perl -e "$slot_perl"`). Read as shell, those programs
held it as `shell:dynamic-source`, which failed four live-repository tests, among them the one
that keeps a comment-only edit from selecting `tools/flow-guide-check`. A here-document that
`read` puts in a variable therefore stays data when every use of the variable is the quoted
program of another language's interpreter (AFP-V0-785). The test is textual and covers the whole
file: any other mention of the name keeps the scan.

## Shell: V1-5655

The suspicion holds. GNU bash 5.3.9(1)-release (x86_64-pc-linux-gnu) gave:

| Word | Value |
|---|---|
| 11 nested `${A:-...}` around `data/deep.txt` | `data/deep.txt` |
| `${!X:-data/ind.txt}` with `X=N`, `N` unset | `data/ind.txt` |
| `${!X:-data/ind.txt}` with `X` unset | error: invalid indirect expansion |
| `${arr[0]:-data/sub.txt}` | `data/sub.txt` |
| `${arr[@]:-data/all.txt}` with `arr=()` | `data/all.txt` |
| `${#:-data/special.txt}` | `0`: the default is not taken |

The plugin lost the first, second, fourth and fifth, as path tokens and as run targets. They are
now read rather than reported unknown, because an unknown would hold every script that spells an
array default. `${#:-P}` is read too, which only adds. A quoted `}` and a `$(...)` inside a
default end the word early, but the rest is then read as plain text, so no token is lost.

The same silent miss existed for every other expansion form. One table test now holds each form,
quoted and unquoted, as `bash X`, `source X`, `. X`, a direct run and a plain file operand. Each is
read or holds the unit. The table was checked once against GNU bash 5.3.9: every row does yield
the file name.

## Repairs after the first review

The first review found three silent misses and two slow scans.

- The options of `bash`, `sh`, `dash`, `zsh` and `ksh` are parsed as each shell does, clustered and
  separate, so the argument of `-o` or `--rcfile` is no script (AFP-V0-786).
- A launch from a Python test is followed through the files it launches, with a cycle guard. Past
  the bound the unit is linked to every owned file (AFP-V0-884). A name in a file is taken for a
  launch, because telling the two apart needs the program's data flow. Four rules keep that cheap:
  comments and docstrings launch nothing unless they hold a doctest example; a `.go` name without
  a directory counts only in a module that names a `go` command, or for a file beside it; an edge
  proves no coverage, so a file reached only over one still counts as untested where that widens;
  and an edge that adds no test, make target or workflow job is dropped. Without the last rule the
  harnesses under `benchmarks/` brought the Python frontiers into every plan.
- A written script keeps the directory its writer computed, also when the body escapes `$` or the
  writer exports the name (AFP-V0-787).
- Holds of AFP-V0-783 are kept to changed text that may be a file name where it is opened.
  A first version held any word whose values a bound cut, which added 629,436 selected pairs here.
  Now each expansion of such a word is judged alone, and one that ends where a name ends
  (`${dir%/}`, `${line%% *}`) reads as the plain value. A function's local name is its own.
- `web/[id].tsx` is read as a path. A name with a space stays a declared limit.
- The search for program variables is one pass over the text. On the reviewer's input:

| Input | Base | Before the repair | Now |
|---|---|---|---|
| 28 KB | 16 ms | not measured | 23 ms |
| 56 KB | 27 ms | not measured | 46 ms |
| 115 KB | 64 ms | not measured | 92 ms |
| 137 KB | 68 ms | 59.1 s | not measured |

A chain of changed values (`V2=${V1%/}`) was slow too. The texts one file's words may visit are
now bounded at 65,536, and a file past the bound is held. 55 KB take 494 ms (base 433 ms, before
the bound 9.7 s). Cycles of copies are found in one pass: 32 KB take 40 ms (base 32 ms, before
3.2 s). No script of the nine repositories compared reaches the bound.

`internal/gradlemodules/taskblocks.go` still matches on all text before each block and stays
quadratic: 12.5, 25 and 50 KB take 0.37, 1.4 and 5.6 s. Another lane owns that package now.

### Requirement text edited in place

This lane changed the text of AZU-V0-8920, AFP-V0-9971, GMS-V0-002 and GMS-V0-004. None is
accepted. At the base `docs/specs/REQUIREMENTS.tsv` gives each the acceptance `unrecorded` with no
decision, `docs/specs/INTENT-STATUS-FROZEN.tsv` names none, and no file under `docs/decisions/`
does. The definition of AFP-V0-9971 says "proposed 2026-11-11". They stay edited in place.

### Tests that now run on every change

A held script is an unbounded reader, so its tests join every plan. The new holds come from paths
cut with `%`, `#` or `/` and then opened. `.corvint/unbounded-readers.json` records each such test
with its reason. Python tests are recorded by file: `.github/macos` holds two, and an entry by
directory admits one. That needed one more case in `tools/unbounded-readers`, which already
recorded shell tests by file.

## Measured precision

One plan per tracked file, base 56a2c602e against this lane, on the Linux host:

| Repository | Files | Selected tests, base | Added | Removed | Unknowns added |
|---|---|---|---|---|---|
| this repository | 10,754 | 10,692,576 | 28,028 | 0 | 130 |
| beamfall-android (6f110602) | 1,000 | 21,182 | 1,982 | 0 | 991 |

The counts are pairs of changed file and selected test. Every added unknown is a
`LANGUAGE_FRONTIER`.

Here three shell tests make 24,262 of the 28,028: `script/proof-tour-test.sh`,
`script/merge-drivers_test.sh` and `script/no-python-runtime-dependency_test.sh`. They join most
plans, which hold about 1,000 tests. `script/proof-tour.sh` writes Go and Markdown files below a
computed directory and also runs programs named by variables; the plugin cannot tell the two names
apart, so it scans those files as commands and holds the script as `shell:dynamic-source`. A rule
that a written file needs `chmod` before a direct run could remove that hold, but a redirection
onto an existing executable keeps its mode, so I did not add one. Most of the rest are Python
tests that launch programs.

In beamfall-android two tests make 1,946 of the 1,982, and join nearly every plan:
`script/test/gate_entrypoint_lifecycle_test.py`, which launches scripts that read computed paths,
and `script/test/tv_quality_gate_test.sh`, whose script opens a path cut from a variable. The
first is a Python test, so the Python frontier joins those plans too. That is the 991 unknowns.

On nine repositories no unit lost a path, an import or a hold. Reading this repository's shell
scripts takes 3.5 s (base 1.5 s) and its Python files 0.1 s (base 0.03 s).

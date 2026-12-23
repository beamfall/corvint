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
(`__doc__`). A scratch estimate over this repository (119 Python files, 10,755 tracked files)
found that counting directories would give 7,831 files a new reader, 12,174 pairs of file and
reader. The rule as built gives about 2,400 pairs, and at most 12 readers for one file.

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
is the written script, so no directory form resolves.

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

A run target of the form `${F:?message}`, where the file sets `F`, still links nothing. No ticket
of this lane covers it.

## Measured precision

One plan per tracked file, base 56a2c602e against this lane, on the Linux host:

| Repository | Files | Selected tests, base | Added | Removed | Unknowns added |
|---|---|---|---|---|---|
| this repository | 10,754 | 10,692,576 | 33,642 | 0 | 128 |
| beamfall-android (6f110602) | 1,000 | 21,182 | 36 | 0 | 13 |

The counts are pairs of changed file and selected test. Python adds about 100 selections of its
own tests here and all 36 in beamfall-android. Eight files, such as `.github/forward-rows/flaky.sh`,
gain the tests of `internal/command/flows`. Every added unknown is a `LANGUAGE_FRONTIER`.

Shell adds 32,960 of the 33,642, all from four tests that join most plans:
`script/proof-tour-test.sh`, `script/agent-preflight_test.sh`, `script/merge-drivers_test.sh` and
`script/no-python-runtime-dependency_test.sh`. A plan here selects about 1,000 tests, so four more
is 0.4%. `script/agent-preflight_test.sh` writes a fake `git` it then runs. `script/proof-tour.sh`
writes Go and Markdown files below a computed directory and also runs programs named by variables;
the plugin cannot tell the two names apart, so it scans those files as commands and holds the
script as `shell:dynamic-source`. The other three tests inherit a hold over edges the base has. A
rule that a written file needs `chmod` before a direct run could remove that hold, but a
redirection onto an existing executable keeps its mode, so I did not add one.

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

## Shell: V1-5013

The relation between a written name and a run name covers the whole file and compares only the
last path component. Following one here-document to one run needs the order of commands, the
working directory and every branch, and an error there would lose a selection. The cost is that a
file which runs any script it writes has all its here-documents scanned.

A here-document with a quoted delimiter expands nothing when written, so its commands resolve
against its own assignments first and the values the file gives, which it may inherit. `$0` there
is the written script, so no directory form resolves.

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

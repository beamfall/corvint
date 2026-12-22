# Gradle module test selection (V1-5791)

Beamfall Android's gate ran every module's unit tests for each change: 940 s on the last train. In
that repository `corvint test` placed nothing for a Kotlin change and reported INCOMPLETE, because
Java, Kotlin and shell declared no full command.

Decision: a project opts in with a `gradle` member in `.corvint/test-commands.json`
([`GMS-V0`](../specs/gradle-module-test-selection-v0.md)). The module graph comes from settings
`include` statements and literal `project(...)` and `projects.` references only. It is static, and
Gradle is never run to plan. These options were rejected:

- Asking Gradle for the graph (`./gradlew projects` or a tooling-API dump). That costs a
  configuration phase per plan and runs project code.
- Per-test selection inside a module. AGP filters exist, but runtime cross-test reads are not
  observable statically.

Settings or build files that the selector cannot read as literals select Full. So do changes to
build logic, root build files and the version catalog. A Full selection keeps the declared full
command (`make gate`), so the fallback never runs fewer tests than before.

Probe on the beamfall-android task branch (local commit 9da270ec over its origin/main), with a one-line change under `app-tv/`:
the plan is NARROWED with `:app-tv:testDebugUnitTest` and `spotlessCheck`, plus the shell script
checks. Further probes on the same checkout:

- A `decoder-ffmpeg/` change selects `:app-mobile`, `:app-tv` and `:decoder-ffmpeg`.
- An `app-common/` change, a directory both apps read through `rootProject.file`, selects both
  apps.
- `gradle/libs.versions.toml` selects Full.

beamfall-android-ui needs its own configuration: modules that settings does not include make the
selection Full by design. The measured gate times are recorded on V1-5791.

## Measured result and review (2026-12-21)

Both Android repositories now carry `make gate-affected`, which fails closed to `make gate`
(beamfall/android#105, beamfall/android-ui#103). On one `app-tv/` change on the Mac,
`make gate-affected` took 106 s and `make gate` took 811 s, at least 7.7x faster. The 811 s is a
lower bound, because the gate stopped on four unrelated failures.

A resource change (`src/main/res/`) first planned FULL: no language runner owns it, so it was an
`UNOWNED_DIRTY_PATH`. A path that a selected Gradle module owns is now ignored instead
(GMS-V0-011). `corvint affected` and the MCP tool compute the same Gradle selection, so every
surface reports the verdict the run uses. `TestGMSV0011GradleOwnedResourceVerdictParity` fails
without the affected-side call. After the change, resource probes narrow to `:app-mobile`
(android) and `:ui` (android-ui).

The local Greptile review went through about 30 rounds. It moved between 3/5 and 4/5 as each fix
exposed a narrower parse edge: settings `files()`, quoted accessors, chained path calls, escaped
and spaced literals, and computed reads into nested modules. The last finding is open as V1-5813,
and the run stopped at 4/5. A computed module-relative read is credited to its static prefix,
though its variable could point elsewhere. Failing closed on every `$` literal is not viable,
because the Android builds carry many computed message strings, so the fix has to tell
path-call arguments apart from other strings.

## V1-5813 follow-up review (2026-12-21)

The computed-read fix reached 5/5 on `cc88d3480`. CI then failed `go-lint` there: G115 on the
Unicode escape decoder and G703 on the lookup of a selected unit's file, which followed a link out of
the checkout. Both are fixed in the code, not suppressed. The next Greptile run scored 3/5 on two
older gaps: a settings literal under `dir("core")` was placed at the root, and a fallback reason
followed map order. A settings literal now counts only when it is read from the root directory
(GMS-V0-004), and the reason follows name order.

Two runs on `fa4ac0c73` disagreed: 5/5, then 3/5 with two P1s, both in Groovy: a slashy path
(`resources.srcDir(/test/)`) and a path cast (`('core/repo-url.txt' as File).text`) were neither
recorded nor refused. Every round had found another Groovy spelling, and neither repository this selector
serves (beamfall-android, beamfall-android-ui) has a Groovy build, so a Groovy settings or build file now selects Full and the Groovy
reading is removed. Settings files are held to the build files' rule: a read the reader cannot place
is refused. `beamfall-android` needs one more vouch for that, `::file`.

The next run, on `b75abd6f6`, scored 3/5 on two Kotlin renames: an import alias of a stream
constructor and a `::project` reference. The list of refused references is now a list of accepted
ones; any other callable reference, import alias or type alias selects Full.

The run on `d4bbad06b` scored 3/5 on `projects?.core` and on a stream read inside a string template.
Both are closed as classes: `projects` is accepted only as `projects.name`, and template code that
reads a path or looks up a project selects Full. A probe of similar forms found, and closed, reads on
another project (`parent!!.file("x")`, `with(rootProject)`), `getByPath`, `Scanner` and `fileContents`.

The run on `e722b4fdc` scored 3/5 on `with(file("fixtures")) { resolve("../data/value.txt") }` and
`URL("file:...").openStream()`. Each round had found another Kotlin spelling that a list of refused
forms missed, so the rule is turned around: every name in a build file must be one the reader knows,
one the file declares or one `gradle.knownNames` vouches for, and anything else selects Full. A probe
of the new rule found three older misses, now closed: `systemProperty("d", "../core/x")` was taken for
a lookup key, `":core:jar"` recorded no dependency on `:core`, and `projectDir.parentFile` left the module
unseen. The four Android probes (two files each in beamfall-android and beamfall-android-ui) still narrow
without a `knownNames` entry.

The run on `85cba63f1` scored 3/5 on an absolute path given to `srcFile` and on a task path joined with
`+`. An absolute path literal now selects Full whatever call takes it. Every literal shaped like a project
path is either resolved to a module, which becomes a dependency, or refused.

The run on `769488606` scored 4/5: `projectDir.copyRecursively(...)` also copies the modules nested in that
directory. A module whose build uses its own directory as a whole now depends on every module nested in it.

The run on `30ca1cb41` scored 4/5: `val gen = "fixtures:gen"` followed by `dependsOn(gen)` lost the dependency,
and so did a root value used inside `subprojects { }`. A nested module's task path now counts wherever it
stands, and a root block is read together with the declarations it uses.

The run on `0c6470671` scored 5/5, and a second run on the same head scored 3/5: a task path from a property
was missed when it came through a root declaration or a later assignment. Following values out was the wrong
rule. A `dependsOn` or similar call now takes only a literal, a task of the same project, or a `val` bound to
one of those; any other argument selects Full.

The run on `55d203f1e` scored 4/5: `tasks.named("gate")` gives a root block a task whose dependencies are
declared in another statement. When a value a block uses can hold a root task, the whole root build is now
read as part of the block. A root build that keeps `subprojects` in a value is read the same way.

The run on `dce0504de` scored 5/5 locally and 4/5 on the pull request. `parse(p)` with a computed `p` was missed,
because only a literal argument was looked for, and a log message holding `url = 'local'` selected Full,
because the text of strings was searched. Probing found the same miss for `url` and `maven`. A parser or
repository now takes only a plain file, stream or web address, outside strings and in template code alike;
anything else is vouched for as a whole use (`parse(report)`).

A second run on `dce0504de` scored 4/5: `subprojects { ... dependsOn("fixtures:gen") }` makes `:app` depend on
`:app:fixtures`, but the path was read from the root, where no such module exists, and a task call was accepted
without one. A relative task path in a block that configures other projects now selects Full, as does any task
call whose path names no included module. Refusing every task dependency in such a block was not taken:
beamfall-android-ui's `subprojects` block holds `dependsOn(releaseExactGateGuard)`, a root task with no project
path behind it, and would then always select Full.

The run on `3a66917fa` scored 5/5 on the pull request, with one note: `maven() { url = ... }` selected Full because
its empty parentheses were read as a url. Empty parentheses are now skipped, and the block's `url` is still checked.

The run on `bf27d75da` scored 5/5 twice locally and 4/5 on another machine: `val it = file("a.xml")` vouched for
`parse(it)` in a lambda whose own `it` is a property. A name was accepted when a suitable `val` stood anywhere in
the file. A parser now takes a name only from the one `val` earlier in the same block. `dependsOn(gen)` had the same
gap; it needs its `val` declared earlier in a block around it, and nothing in between but blocks whose receiver is a
task or a project, because beamfall-android-ui takes root tasks inside `subprojects`. `with`, `apply` and `run` select
Full. A member of a task type that the reader does not list can still hide a `val` of the same name in such a block.
A `val` with a written type (`val gen: String = "clean"`) now narrows as the untyped one does (V1-5819).

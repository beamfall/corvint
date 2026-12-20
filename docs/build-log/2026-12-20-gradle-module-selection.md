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

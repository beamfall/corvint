# Gradle module test selection V0

Owner: Russell Lewis
Date: 2026-12-20
Intent status: proposed; its six V1-5846 requirements are accepted by the owner (2026-12-23)
Delivery status: experimental
Health: KEEP
Authoritative inputs: V1-5791 (child of V1-5788, Corvint test ownership for every repository type),
[`session-test-runner-v0.md`](session-test-runner-v0.md),
[`../SPEC-DRIVEN-DEVELOPMENT.md`](../SPEC-DRIVEN-DEVELOPMENT.md)

## Agent digest
- Claim: A declared `gradle` member runs only changed Gradle modules' and their dependents' unit-test tasks, else the full command.
- Status: proposed; its six V1-5846 requirements are accepted by the owner (2026-12-23); experimental
- Exists: `internal/gradlemodules` static selector. The `gradle` member of `.corvint/test-commands.json` is read by `internal/sessiontest`, `corvint test` places `declared:gradle:<task>` units, and focused tests cover both.
- Blocked on: owner acceptance, and runtime cross-module reads the build files do not name.
- Read next: Requirements; Detection and known unknowns; Traceability.

## User and measurable job

An Android repository's gate runs every module's unit tests for a one-file change (about 15 minutes
on the Beamfall Android gate). The project gets its own gate wiring, which it owns.
Corvint names the Gradle tasks a change can reach, from settings includes and project dependencies:
`:app-tv:testDebugUnitTest` for a change under `app-tv/`, and the dependents too for a change to
a library module. Corvint never executes Gradle to decide.

## Verified current state

Before this slice, Kotlin and Java changes in a Gradle repository selected the language's declared
full command. The command was `make gate` in an Android repository, or nothing when none was
declared (INCOMPLETE).

## Requirements

All requirements are experimental under the owner's standing lane auto-accept (2026-10-11); V1-5791.

- `GMS-V0-001`: The selector MUST be a static reader. It MUST NOT run Gradle, resolve dependencies or
  read outside the planned tree, and its result MUST be deterministic for fixed tree content.
- `GMS-V0-002`: (amended 2026-12-23 by the owner (V1-5846)) `.corvint/test-commands.json` MAY declare a `gradle` member with these fields:
  - `argv`: the launcher; plain words.
  - `task`: the per-module task name.
  - `languages`: the languages it replaces; never `go`.
  - optional `modules`: per-module task overrides, where an empty list means no tests.
  - optional `always`: tasks that run whenever a module is selected.
  - optional `ignore`: relative globs for paths no module or test reads.
  - optional `reads`: per-module relative paths its tests read at run time outside its directory.
  - optional `computedSettings`: exact arguments of computed `uri`, `file`, `files` and `includeBuild` calls
    in the settings file, callable references (`::file`), or whole calls on another directory (`kitDir.resolve("x")`), that name nothing inside the repository (a sibling checkout chosen by an
    environment variable); any other computed settings path selects FULL
  - optional `computedReads`: per-module exact arguments of computed `rootProject.file` reads that
    the project vouches name nothing a test reads in the repository, and exact string literals
    (quotes included) of computed module-relative path-call arguments that the project vouches stay
    under their static prefix; the root project `":"` vouches for the exact keys of lookups whose
    paths the root build file reads (GMS-V0-004). A parser or repository use is vouched whole,
    `parse(report)`, `url(p)` or `maven(p)`. An entry may also be one whole
    use with other parentheses, such as `file(it)`, as GMS-V0-020 defines it.
  - optional `knownNames`: plain names of the project's own code (a buildSrc function, an extension or
    its properties) that the project vouches read no path; they join the names the reader knows
    (GMS-V0-004). An entry that is the simple name of a task type also vouches that the type has no
    member with the name of a script value used in its block.

  Unknown members, an invalid module path or task, a `knownNames` entry that is not one plain name, or an escaping glob or `reads` path MUST make the declaration
  Invalid. So MUST a language the `languages` member does not declare with a full command. An
  invalid configuration given to the selector MUST select Full.
- `GMS-V0-003`: Each settings or build file MUST be read with a bound (1 MiB). A larger file is
  not modelled and the selection MUST be Full.
- `GMS-V0-004`: The module set MUST come from every `include` call in `settings.gradle(.kts)`, at a
  line start or not, with literal project paths. Settings and build files MUST be read only inside
  the checkout. Each of these MUST select Full, naming the cause:
  - a missing settings file
  - a Groovy script: a `settings.gradle`, or a root or module `build.gradle`, whatever it holds. Only
    the Kotlin DSL is read; Groovy names a path in forms no list closes (`srcDir(/test/)`,
    `('core/x' as File).text`, a call without parentheses)
  - a computed include, an `include(` without its closing parenthesis, or `include` named without a
    call (`forEach(::include)`); a parenthesized include that spans lines is read whole
  - a `projectDir` or `buildFileName` override, matched case-insensitively
  - a settings hook that configures projects (`beforeProject`, `afterProject`, `allprojects`,
    `subprojects`, `projectsLoaded`, `projectsEvaluated`)
  - a `project(...)` reference, `projects.` accessor or applied script (`apply(from = ...)`) in the root
    build file
  - a `uri`, `file`, `files`, `dir`, `dirs` or `includeBuild` call in the settings file
    whose argument is not one literal, a sole such call with one literal argument, or an exact
    argument `computedSettings` vouches for; every argument of `files` is checked
  - any other read in the settings file whose path the reader cannot place, by the same rule as a
    build file's below, unless `computedSettings` holds the exact text the reason names; a literal
    read from the root directory (`rootDir.resolve("x")`) is placed
  - code that can give a read or a project lookup another name, in a settings or build file: an import
    alias (`import java.io.FileInputStream as X`), a member import of `Paths`, `Path` or `Files`, a
    `typealias`, a plain name in backticks (`` `file`(p) ``) and a callable reference
    (`paths.map(::file)`, `listOf(":core").map(::project)`), unless `computedSettings` or
    `computedReads` holds the exact text the reason names. `::class`, a string check
    (`text::contains`), a reference to a function the file declares and a name that needs its
    backticks (`` `java-library` ``) are accepted
  - a Java or Kotlin file API call in the settings file (`File`, `FileInputStream`, `FileReader`,
    `RandomAccessFile`, `ZipFile`, `JarFile`, Kotlin's `Path`, `Paths.get`, `Path.of`, any `Files.`
    method such as `Files.readString`) other than `File(rootDir, "x")`,
    `File(settingsDir, "x")` or `File(rootProject.projectDir, "x")` with one literal child, which is a
    settings read, a sole `file("x")` argument, or an exact argument `computedSettings` vouches for:
    a relative path resolves against the JVM's working directory, which Gradle does not fix
  - a directory walk or listing in the settings file (`walk`, `walkTopDown`, `listFiles`, `list`,
    `listDirectoryEntries`, `fileTree`), which
    finds the files it reads at run time
  - a settings `resolve` call (`rootDir.resolve(name)`), held to the same rule as `file`: one literal
    or an argument `computedSettings` vouches for
  - a literal settings path read from a directory other than the root directory
    (`layout.settingsDirectory.dir("core").file("x")`, `kitDir.resolve("x")`,
    `with(kitDir) { file("x") }`), unless it is inside an argument `computedSettings` vouches for;
    `rootDir`, `settingsDir`, the root project's directory and the `layout` root directories place it
  - a settings path saved in a name (`val f = file("x")`), a name that copies it or a helper
    parameter a call passes it to, that a later
    call changes (`f.resolveSibling("y")`, `f.parentFile`, `f / "y"`)
  - any move to a parent or sibling in the settings file (`parentFile`, `getParent`, `.parent`,
    `resolveSibling`), any `/` join with a string, and any `resolve` of a literal with a `..` segment
    on anything but the root directory, whatever name, lambda or scope holds the path (`g = f` then
    `g.parentFile`, `f.let { g -> g.parentFile }`)
  - in the root build file, a `file`, `files`, `srcDir`, `srcDirs`, `dir` or `rootDir.resolve` call
    whose argument is neither one literal nor another such call with one literal argument and
    nothing chained onto it, or a computed (`$`) or joined
    literal whose first path segment is a module directory's
  - an included module whose directory exists but has no build file
  - a computed or unknown `project(...)` reference, including a literal prefix that an expression
    extends (`project(":core" + suffix)`)
  - an unknown `projects.` accessor, or `projects` used any other way (`projects?.core`,
    `val refs = projects`, `with(projects)`)
  - a handle on another project other than `project(":x")` or `rootProject.member`, since a path read
    on it is not under the module: `parent!!.file("x")`, `gradle.rootProject`, `with(rootProject)`,
    `evaluationDependsOn`, `getByPath`
  - a string template whose code reads a path or looks up a project
    (`"${FileInputStream(p).read()}"`), in a settings, root or module build file; a build moves the
    read out of the string to vouch for its argument
  - in a settings, root or module build file, a name the reader does not know: every name in code is
    one of the reader's accepted names (`internal/gradlemodules/names.go`), one the file declares, one
    `knownNames` vouches for, or an import, annotation, label or `libs`/`projects` accessor. A member that reads a file or
    directory is refused where it has no receiver (`with(file("a")) { resolve("../x") }`), and so are a path call in an
    `apply` or `run` scope, a function or lambda with a `File`, `Directory` or `Project` receiver, a
    `"file:"` URL, and `parent` or `parentFile`
    of a directory other than for `mkdirs()`
  - a parser or repository that takes its path as text, in a settings, root or module build file:
    `parse(...)` of anything but one `file(...)` or stream call or a `val` bound to one (declared once, earlier in
    the same block; `it`, a parameter and a name used inside a nested block are refused), and a `url` or
    `maven(...)` of anything but an http or https literal, one `uri(...)` call, or an `if` whose every branch
    is one of those. The same words inside a string are a message and read nothing; the code of a
    template in it is checked
  - a project or task path that is a template or is joined to more text (`"$dep:jar"`, `dep + ":jar"`,
    `joinToString(":")`), unless it is only compared, is the module's own (`"${project.path}:test"`) or is the
    coordinates of a dependency, and one that names no included project outside a task call; a whole one (`":core"`, `":core:jar"`) makes the module depend on that module,
    and in a root-build block that configures other projects it selects Full
  - in such a block, a relative task path (`"fixtures:gen"`), which is a different task in each project; in any
    build file, a task call's path whose project part is not exactly an included module
  - a `dependsOn` or similar argument other than a string literal, a task of the same project, or a `val` that
    is only ever bound to one of those (a property, a reassigned variable and a parameter can name any task),
    is declared before the call in a block around it, and shares no name with a member the reader knows. Only
    blocks that take a task or a project (`tasks.named`, `configureEach`, `subprojects`, `withPlugin`) or no
    receiver (`if`, `for`) may stand between them; `with`, `apply`, `run` and any other block select Full;
  - a task path that reaches `dependsOn` or a similar call from a property, a root task (`":gate"`), and a
    root value that holds a task path and reaches a block that configures other projects, or `extra`
  - a root task that a block configuring other projects takes through a root value (`tasks.named("gate")`),
    when any statement of the root build names a project or task path or an unplaced `dependsOn` argument,
    and a root build that keeps `subprojects` in a value, which is read as one such block
  - an absolute path literal in a settings, root or module build file, whatever call takes it, and an
    absolute path or one with `../` inside a longer text (`"cat ../core/x"`, `"--dir=/work/core"`)
  - a `subprojects {}` or `allprojects {}` block in a module build file
  - an `apply(from = ...)` script in a module build file
  - an applied script in any other spelling: `apply { from(...) }`, or `apply(mapOf("from" to ...))`,
    in settings, root or module builds
  - a settings rename of a project (`project(":a").name = "b"` or `setName`), which moves its task
    path away from its directory; `rootProject.name` is not a rename
  - both `build.gradle` and `build.gradle.kts` (or both settings files) in one directory, since
    which one Gradle runs is not modelled
  - a path-call literal with a character outside letters, digits, `_`, `.`, `-`, `/` and space (such as
    `"fixtures/data@v2"`), which the reader cannot name exactly
  - a computed root-build path that a path call takes, directly or through a declared name
  - a build file of its own in the directory of a project that a nested include creates implicitly
    (`include(":a:b")` creates `:a`)
  - a computed `rootProject.file` path, unless `computedReads` names that module and that exact
    argument, the project vouching that it names nothing a test reads in the repository
  - a computed or joined module-relative string literal that a path call takes (`file`, `files`,
    `fileTree`, `zipTree`, `tarTree`, `fromFile`, `fileContents`, `Scanner`, `URL`, `URI`, `uri`, `getPath`, `srcFile`, `srcDir`, `srcDirs`, `setSrcDirs`, `resources`, `from`, `into`, `dir`, `resolve`,
    `resolveSibling`, `File`, `Paths.get`, `Path.of`, as an argument or anywhere inside one: a nested
    call, typed collection or lambda, `srcDirs = listOf("x")`, or through a
    name declared from it, as in `val p = "$fixtures/data"` then `srcDir(p)`, whatever type it declares,
    `val paths: Map<String, String> = mapOf(...)` included, or into a lambda or loop over that name,
    as in `paths.forEach { srcDir(it) }` or `for (p in paths) { srcDir(p) }`, or into a parameter of the
    build's own function, as in `addFixtures(p)` with `fun addFixtures(dir: String) { srcDir(dir) }`, and on through any further helper or lambda that parameter is passed to;
    a lambda chained onto the lookup itself, as in `gradleProperty("f").map { file(it).readText() }`,
    is followed the same way), unless `computedReads` names
    that module and that exact literal: its variable can leave the static prefix
    (`"$fixtures/data"` with `fixtures` set to `../core/fixtures`). That vouch covers that literal only:
    the call's other arguments are still checked (`srcDirs("data/$v", fixtureHome)` with only
    `"data/$v"` vouched fails closed); a vouched lookup key covers its lookup and the lambdas chained
    onto it, not the call's other arguments. A computed string that no path
    call takes, such as an exception or log message, is not a read
  - a path a path call takes from a property or environment lookup (`gradleProperty`, `findProperty`,
    `getProperty`, `property`, `environmentVariable`, `getenv`, `systemProperty`, `extra[...]`, a
    `by project` or `by extra` delegate),
    directly or through a declared name, unless `computedReads` names that module and the lookup's
    exact key argument, as in `"fixturesDir"` or `key` (a delegate's own name); a root build's
    lookup fails closed unless `computedReads[":"]` names its exact key. A name bound with `by`, or a function whose body holds the value
    (`fun fixturePath(): String { ... }`), is followed like one bound with `=`
  - any file read whose path the reader cannot place, in a module or the root build, however the value
    reached it: the argument of a path call, of Kotlin's `Path`, of any Java NIO `Files` method
    (`Files.readString`, `java.nio.file.Files.readAllBytes`) or of `FileInputStream`, `FileReader`,
    `RandomAccessFile`, `ZipFile` or `JarFile` (each also a path call, so an absolute or
    cross-module literal it takes is checked like one; a declared value is read to the end of its
    expression, an `else`, elvis or operator on the next line included, and every later
    `p = x` assignment, behind an unbraced `if` too, must resolve as well (a compound assignment such as
    `p += "tures/data"` to a name that is not a collection fails closed, since the path it joins is never checked whole), and so must a value put in a
    collection (`dirs.add(x)`, `dirs[0] = x`, a file collection's `dirs.setFrom(x)` or
    `dirs.from(x)`, also through
    `val alias = dirs`, grouped as `val alias = (dirs)` or cast as `val alias = dirs as MutableList<String>` too) or passed to a helper, none of them a whole module directory, while an `apply`, `also` or `run` block or `with` on it
    fails closed, and so does a collection declared by a collection call handed to a function the build declares (`addDirs(dirs)`,
    `dirs.addDir()`), which can change it unseen. A helper argument with a `..` segment, as in
    `load(file("data"), "../fixtures/x.json")`, fails closed, since the helper may resolve it against a base
    it leaves; so does one whose `..` comes from a helper it calls or a name it reads (`load(d, child())`). Every other use of such a collection, or of
    an alias of one, fails closed too: the reader follows only the forms above, a read-only member
    (`dirs.size`, `dirs.forEach { }`, `dirs.map { }`), a `for (d in dirs)` loop, and an argument or assigned
    value of a path call (`srcDirs(dirs)`, `srcDirs = dirs`). `x += dirs` only reads dirs
    but puts its paths in x, so it is followed only when x is such a collection or alias, whose own `+=` is then
    checked, or one of the Android properties that hold names, never paths: `abiFilters` and
    `resourceConfigurations`. Anything else, such as `registerDirs(dirs)`, `addDirs(alias)`, `other += dirs`
    or `fun share() = dirs`, selects Full. Every call on such a collection, or on a source directory set
    (`kotlin.directories.add(p)`, `java.directories.addAll(ps)`), other than a read-only member checks its
    arguments as reads, so `dirs.fill(p)` with an unresolved `p` selects Full even when dirs is never read.
    A project named inside a string without a template (`description = "Uses projects.core"`) is message
    text, not a project reference. An assignment's value is its whole expression, even when it starts on the next line (`srcDirs =` then
    `setOf(projectDir)`). A file's own name (`f.name`, `f.getName()`) taken as a whole path, as in
    `srcDir(file("unused/fixtures").name)`, through any conversion after it (`.toString()`) or path wrapper
    around it (`file(f.name)`), through a helper that returns it (`fun fixtures() = f.name`) and as an element of a collection
    (`srcDirs(listOf(f.name))`, `listOf<String>(f.name)`) or through a later
    assignment (`p = f.name`), reads a
    different directory than its literal and selects Full, as does the project's bare `name` or `path`
    (`file(name)`), which names no directory the reader records;
    it is placed only as the child of a two-argument `File(base, src.name)` whose base is not a whole module
    directory (`File(projectDir, f.name)` can name a nested module no read records, so it selects Full); a
    declared
    name joined into a path with `+`, as in `srcDir(left + right)`, fails closed unless it is
    declared as a collection, such as `listOf(...)`, in parentheses too; a read of a
    whole module or root directory, as in `srcDir(projectDir)`, `srcDir(projectDir.path)`, `file(".")`, an
    element of `srcDirs(...)` or `listOf(...)`, in parentheses, or through a name assigned one or a helper returning one or
    given one, or a lambda parameter or loop variable over one, fails
    closed because it covers the modules nested in it; so does a `File`, `Paths.get`, `Path.of` or
    `Path` call whose later argument is not a literal or a file's own name (`src.name`), as in
    `File(base, child)`; a Java file API (`File`, `FileInputStream`, `FileReader`,
    `RandomAccessFile`, `ZipFile`, `JarFile`, `Path`, `Paths.get`, `Path.of`) given a relative string
    first, directly, in parentheses, through a name or helper, through a helper parameter a call gives
    one, through a lambda or loop variable, through a template that starts from one (`"$p/x"`) or
    through a property or no-argument call on one (`p.toString()`), fails closed because it resolves against the JVM's working
    directory, not the module), an assigned `srcDirs = x`, or the receiver of a read (`readText`, `readLines`, `readBytes`, `inputStream`,
    `bufferedReader`, `reader`, `forEachLine`, `useLines`). A path is placed when it is built only from string literals (checked as above), the project's
    own directories (`projectDir`, `rootDir`, `layout`, `rootProject`, `temporaryDir`), Gradle outputs,
    lookups whose key `computedReads` names, names declared from such values, through `apply` and
    `also`, a lambda's parameter over such a value (`listOf("a").map { file(it) }`, chained lambdas
    included), the templates of a literal (`"lib/$abi"`), a Kotlin helper's parameter when every call
    of that helper in the build passes, or defaults it to, such a value, and the result of a helper
    whose expression body is one; a stream over bytes in memory (`ByteArrayInputStream`) reads no file.
    Anything else, a block-bodied helper's result, a helper named other than in calls, a
    lambda over an unplaced value, an unvouched lookup, an undeclared name, or a built-in name
    such as `path` that the build rebinds to an unplaced value, fails closed unless `computedReads` names that module (`":"` for the root build) and that exact
    argument or one of its literals: this check does not trace values, so a read no rule above follows
    still selects FULL
  - a later argument of `File`, `Paths.get` or `Path.of` whose value a path call reads, directly or through
    a name (`srcDir(File(base, "../shared"))`): it names a path under a parent this reader does not
    place, in a module or the root build; a child a task only writes (`File(dir, "x").mkdirs()`) is not read.
    A later literal argument with a `..` segment or an absolute path fails closed however the build uses it
    (`File(base, "../other.json").readText()`), since the parent's own read does not cover it
  - an absolute path a path call takes (`srcDir("/work/repo/core/fixtures")`), in a module or the root build,
    or that settings reads (`from(files("/work/repo/core/catalog.toml"))`); a settings read of `.` also
    fails closed, while one outside the checkout (`../shared`) cannot change with it and is dropped
  - a path a name holds that the build then moves upward or sideways (`val f = file("fixtures")` then
    `f.parentFile`, `f.resolveSibling("x")`, or `f.resolve` given a `..` segment anywhere, an absolute path, an
    escape or a computed argument), in a module or the root build (`val fixtures = rootProject.file("core/fixtures")`
    then `listOf(fixtures.parentFile)`); `f.resolve("images")` stays inside it; a path a call
    passes to a helper the build declares is followed into its parameters (`relocate(base)` with
    `fun relocate(p: File) = p.resolve("../other")`)
  - an escaping `rootProject.file` path
  - a root read followed by a call that names another path (`resolve`, `resolveSibling`, `parent`,
    `dir`, `file`, `files`, `div`, `toPath`, `normalize`, `relativize` or a `/` operator), also after
    property reads and no-argument calls (`.asFile.resolveSibling("x")`)
  - in the root build file, a path call followed by such a chain (`rootProject.file("core/fixtures").parentFile`)
  - in a module build file, the root directory taken as a value (`rootDir`, `rootProject.projectDir`,
    `rootProject.rootDir` or `rootProject.layout.projectDirectory`, including inside a string such
    as `"$rootDir/core/fixtures"`) other than in a `resolve`, `dir` or `file` call (a chain that
    continues on the next line included) or as the sole argument of `relativeTo`, which reads nothing
  - a shared or own-directory read (`rootProject.file`, a `..` or plain module-relative literal, escaped or
    not, or `reads`) whose path passes through a
    symbolic link inside the checkout, a root read outside every module (`rootProject.file("data")`) included
  - an included module directory reached through a symbolic link inside the checkout
  - a settings file that applies another script (`apply(from = "modules.gradle.kts")`)
  - a settings path changed by a chained call (`file("a.toml").resolveSibling("b.toml")`), and a quoted
    project accessor (``projects.`core` ``)
  - a settings path (`includeBuild`) reached through a symbolic link, and a root build source directory
    set from a root directory value (`srcDirs = listOf(rootDir)`)
  - a `..` literal whose call is followed by a path-changing call (`file("../core").resolveSibling("x")`);
    a settings `resolve("x")` argument is an included-build path like `file("x")`
  - a module build file whose root reference (`rootDir`, `rootProject.projectDir`) does not start a
    recorded read
  - a module build file that finds a project other than by a literal `project(":x")`
    (`findProject`, `rootProject.project`, `childProjects`)
  - a module build file that uses a `rootProject` member other than `file`, `projectDir`, `rootDir`
    or `layout` (`rootProject.files`, `rootProject.fileTree`), or a root build file that finds a
    project that way
  - a module build file that configures or reads another project (`project(":app") { ... }`,
    `project(":app").x`, `configure(project(":app"))`), and a root build path argument naming the
    whole checkout (`rootProject.file(".")`)
  - a settings or build file reached through a symbolic link, and a path literal with a backslash escape
    (`"core/\u0066ixtures"`), which is not decoded
  - a root build template such as `"$rootDir/core/fixtures"` naming a module directory in any path
    segment; a member access split across lines (`projects\n    .core`) is read as one reference
  - a relative literal with a `..` segment in a module build file that is computed (`$`), joined
    to more text (`"../core" + "-fixtures"`, `base + "../core"`, `"../core".plus(x)`), or escaping
  - a settings or build file reached through a link outside the checkout
  - an unterminated string or block comment in a settings or build file, or a raw string (`"""`) that
    holds a quote or a backslash; a comment marker inside a string, such as a URL's `//`, is text and
    MUST NOT hide the code after it, and an escaped quote (`"it\"s"`) does not end the string; a removed
    block comment still separates the words around it (`val/* c */p` is `val p`)
  - a change under a path that settings names (`includeBuild`, `uri`, `file`, every argument of `files`), or
    under a path any other settings literal holds, alone or as a word of a command line
    (`commandLine("cat", "core/x")`, `"cat core/x"`): the reader does not know what the call does with it
  - a configured `modules`, `reads` or `computedReads` module that settings does not include
  - a `val`, `var` or function of a build file used in the block of a task whose
    type can have a member of that name, because Kotlin reads the member there and this reader the
    script's value. The listed types are `Task`, `DefaultTask`, `Exec`, `JavaExec`, `Copy`, `Sync`,
    `Delete`, `Zip`, `Jar`, `Test`, `JavaCompile` and the `maven-publish` upload tasks, each with
    the properties Gradle gives it: a value with another name stays readable in their blocks. Any
    other type selects Full for such a use unless `knownNames` vouches for the type. So does a
    simple name that the file imports from another package, declares itself, or could take from
    another star import (V1-5825)
- `GMS-V0-005`: A change to any of the following MUST select Full:
  - root `settings.gradle(.kts)` or `build.gradle(.kts)`
  - `gradle.properties` or `local.properties`
  - the wrapper scripts
  - anything under `gradle/` (the version catalog and wrapper), `build-logic/` or `buildSrc/`
- `GMS-V0-006`: A path MUST belong to the module whose directory (its path with `:` as `/`) is the
  longest prefix of it. A change owned by a module that nothing depends on MUST select only that
  module.
- `GMS-V0-007`: The selection MUST also contain every module that depends on a selected module,
  directly or transitively. Dependencies are read from literal `project(":x")` references and
  type-safe `projects.x` accessors. Each module MUST record why it was selected: the changed path,
  or the dependency.
  A module whose build file uses its own directory as a whole (`projectDir.copyRecursively(...)`)
  depends on every module nested in that directory.
- `GMS-V0-008`: A module that reads a directory outside its own, or one under a nested module's
  directory inside its own, through a literal
  `rootProject.file(...)` or `rootDir.resolve(...)` path, or through any string literal with a `..`
  segment in its build file, whatever call or assignment carries it (`file("../x")`,
  `srcDirs = listOf("a", "../x")`; for a nested module's directory, any module-relative
  literal such as `srcDir("fixtures/data")`, or the directory of the static part of a computed or joined one that `computedReads` vouches for, such as `srcDir("fixtures/$variant")`), MUST own changes under that directory, beside the
  directory's own module. So MUST a module for each path its `reads` entry declares. A literal in
  the root build file that names a path inside a module (`subprojects { srcDir(rootProject.file(
  "core/fixtures")) }`), or a directory that holds modules (`rootProject.file("libs")` over
  `:libs:core` and `:libs:app`), MUST make every module own changes under that path. A relative
  literal read in a root block that configures other projects (`subprojects`, `allprojects`,
  `project(":app") { }`, `configure(...) { }`) resolves against each of them, so unless
  `rootProject.file(...)` or `rootDir.resolve(...)` anchors it to the root it MUST select Full.
- `GMS-V0-009`: A changed path that no module owns, and that no ignore glob matches, MUST select
  Full.
- `GMS-V0-010`: A selected module's tasks MUST be its `modules` override, or else `<module>:<task>`.
  An empty override runs nothing for the module. `always` tasks MUST run whenever at least one
  module is selected, and MUST NOT run when none is.
- `GMS-V0-011`: When a narrowed `corvint test` plan has a selection that is not Full, the plan
  MUST NOT place a `gradle` language's full command. It MUST place one
  `declared:gradle:<task>` unit per selected task, with the selection's reason. Every such unit
  MUST run in one invocation: `argv` followed by the tasks in manifest order. Languages the member
  does not name keep their own commands. The units are placed even when the plan chose no Gradle
  language unit, because a change the language selectors do not claim (a resource, a manifest) can
  still reach a module's tests. A plan whose only units are these tasks is NARROWED, not NOTHING.
  A changed path no runner instance owns (`UNOWNED_DIRTY_PATH`) that the selection's `Owned`
  paths contain is ignored rather than forcing FULL, because the owning module's tasks run for it;
  an ignored path, or a Full selection, keeps the entry's own effect. `corvint affected` and the MCP
  plan tool compute the same selection, so every surface reports the verdict the run uses.
  The selection verdict MUST report each Gradle language at the `file` tier when its tasks are
  placed, and at the `full` tier when GMS-V0-012 keeps its full command, for any one Gradle
  language a kill switch or an unusable inventory forces as well.
- `GMS-V0-012`: Each of these MUST keep the declared full commands of the Gradle languages. A
  Full selection or the argument limit MUST place them even when the plan chose no Gradle language
  unit, since an unmodelled path (a script the build runs) can still reach Gradle tests:
  - a Full selection, whose reason each such unit that states none carries as `gradle: <reason>`,
    so the manifest and the summary say why the suite runs whole
  - a FULL plan
  - the ci runner profile, which names them as required checks when the selection is Full or has
    tasks
  - a declaration without a `gradle` member
  - a task list whose single invocation would exceed the argument limit (`contract.ArgvFits`)
  - a Gradle language whose full command a kill switch (`CORVINT_SELECTION=full:<runner>`) or an
    absent, stale or unreadable runner inventory forces
- `GMS-V0-013`: Each test file the plan's language selectors chose for a Gradle language MUST
  select its owning module, so the module selection never drops it. A chosen test file that no
  module owns MUST select Full, and so MUST a chosen unit that names no test file to place.

GMS-V0-020 to GMS-V0-025 are accepted (2026-12-23 by the owner, V1-5846).

- `GMS-V0-020`: (accepted 2026-12-23 by the owner; V1-5846) Each `computedSettings`, `computedReads` or `knownNames` entry a refusal advises MUST
  be one the declaration accepts, and MUST clear that refusal. When no entry does, the refusal MUST
  NOT advise one.
  - The entry is the read's own argument (`p`). It is the whole use instead (`file(it)`,
    `File(out, doc.name).relativeTo(rootDir)`) when the argument is, or uses, `it` or `this`, holds a
    callable reference, or cannot be an entry.
  - In `computedReads`, a whole use is one complete expression that holds a call this reader checks
    for a path. A declaration (`val b = file(p)`) or another statement is not accepted. One
    assignment is: to a property whose value this reader takes for a path (`srcDirs = f(p)`).
  - A whole use is written on one line. Each run of whitespace outside a string counts as one space,
    in the entry and in the build file.
  - A whole use vouches wherever that same text stands as a complete expression in the file: not for
    the same value in another call, and not for a use that a longer name or chain contains.
  - In a module's build file, an entry vouches only for the path its own text names. The module keeps
    its narrowing only when every use of the value that the reader finds is one it knows to build no
    other path: a question about the file, its name or text, a task input or setting, a message, or
    the same value under another name or in a collection. The reader follows the value through those
    names, collections, blocks, parameters and the functions the file declares. Any other use, and
    any the reader cannot follow, MUST keep the module unproven, and the refusal MUST quote the
    line. An entry whose text holds the whole chain vouches for that chain. This applies to an entry
    that is an argument and to a whole use. What a task's own code or a test does with a path it is
    given is outside this rule.
  - These uses keep the same value, and the reader follows it on: `trim`, `trimStart` and `trimEnd`
    without arguments, also inside `map { it.trim() }`; and `orElse` and `getOrElse`, whose own
    argument MUST hold no string but the key of a lookup. `map { it + "/x" }` is lost.
  - A repository `url` may be chosen by `if` or `when`. Each branch MUST be a use that is known by
    itself. A branch that builds a further path is refused.
  - In the settings file, `includeBuild` of a vouched value, with `!!` or a configuration block or
    neither, is known. It takes in the whole directory, so the entry's promise that it names nothing
    inside the repository covers that directory. A change under a literal of the settings file still
    selects Full. An argument made from the build's own directory (`rootDir`, `user.dir`) or from
    steps up alone MUST select Full whatever the entry, also when a later assignment or a function
    of the file gives it that value.
  - A lambda's header (`current ->`) is no part of its first statement.
  - `ImageIO.write`, `FileOutputStream` and `FileWriter` end the value at the file they write, only
    when that file is traced to the module's own `build/` directory, neither this build file, the
    root one nor the settings moves that directory, and nothing else in the file reads the same path. An output in the sources, in
    another module's directory, or in a place the reader cannot trace MUST select Full.
  - A use of a directory as a whole stays refused whatever the entry.
- `GMS-V0-021`: (accepted 2026-12-23 by the owner; V1-5846) One run MUST report every refusal it finds in the settings file, the root build file
  and the module build files, in that order, modules by path, and in text order inside a file. Each
  names the entry to add, when there is one, and the key it belongs under
  (`gradle.computedReads[":app"]`). An entry already advised covers its later uses in the same file,
  and a `knownNames` entry those in later files. More than one refusal is numbered in the one
  reason. A module that is missing only because an `include` was refused is not one more refusal. A
  file that cannot be read as Kotlin text is refused as a whole, and the others are still read.
- `GMS-V0-022`: (accepted 2026-12-23 by the owner; V1-5846) The reason of a Full selection MUST say that the declared full command runs instead
  of a module selection, and for which languages.
- `GMS-V0-023`: (accepted 2026-12-23 by the owner; V1-5846) A changed file in an included module's directory MUST belong to that module by its
  directory, whatever the file is: a resource, a manifest, an asset, or a source file no index
  holds yet. A narrowed selection that owns it MUST NOT let its `UNINDEXED_SOURCE_PATH` entry force
  FULL when the file is a source of a language the `gradle` member names. A source of another
  language keeps that entry's effect, since a Gradle task need not run its readers.
- `GMS-V0-024`: (accepted 2026-12-23 by the owner; V1-5846) In a module's build file, a literal that a call resolves against a path the reader
  does not place MUST NOT be taken for a path under the module, whatever then uses the result:
  `systemProperty`, `environment`, `inputs.property` or nothing the reader sees.
  - `resolveSibling` MUST select Full on any receiver, the module directory included.
  - So MUST `resolve`, `file`, `files`, `fileTree` and `dir` on a receiver the reader does not place
    (`p.resolve("core/x")`), and `resolve` on the receiver of the block around it
    (`p.run { resolve("core/x") }`).
  - So MUST text that joins such a value to a relative path: a template (`"$p/core/x"`), `+` or
    `plus`, a format string (`"%s/core/x"`), and `joinToString` with a separator of `/`. One name
    after the separator (`"$p/core"`) is enough.
  - The value may stand anywhere in the text. What is before it changes nothing: a flag (`"-I$p/core"`),
    `@`, `=`, a comma, a colon, a directory (`"data/$p/core"`) or the module's own directory
    (`"$projectDir/$p/core"`). The one exception is a value in the host or the path of an `http` or
    `https` URL that starts the text or follows whitespace, `=`, `(` or a quote. Whitespace, a quote
    and each of `, ; | < > [ ] ( ) & ? = @ #` end that URL, and so does `:` unless a port in digits
    follows it. A value after the end is judged as any other. No other scheme is excused.
  - So MUST a text function that can make another path from such a value: `replace` and its
    variants, `replaceAfterLast` and its variants, `replaceRange`, `prependIndent`,
    `replaceIndent`, the padding functions, `center`, `concat`, `String.join`, `MessageFormat`,
    `buildString` and the string builders. Those that only shorten, split or change the case of a
    text do not add a name, and are left alone. A `replace` whose block gives other text makes a path.
  - Text that is directly the argument of a message names no file: `println`, `print`, `error`,
    `because`, a `logger` call, an exception's constructor, the block of `require`, `check`,
    `requireNotNull` or `checkNotNull`, and a `description` or `group` that the file does not read
    back, by name, by `getDescription()` or by `"description"` as a key. A function of the same name
    that the file declares is no message, and neither is `println` or `print` in the block of `run`,
    `apply` or `with`, which can write to a file.
  - A `computedReads` entry that is the whole call, or the whole string, vouches for it. One for the
    receiver does not.
  - A module's build file that uses one of these names of the root directory, or of a way to it, MUST
    select Full, and no entry is advised or vouches for it:
    - `settingsDirectory`, `settingsDir`, `rootDirectory` and their getters, `getRootDir()`,
      `getRootProject()`, `getLayout()`, `getGradle()`, `getStartParameter()` and `getIsolated()`
    - a property looked up as `"rootDir"`, `"rootProject"`, `"settingsDir"`, `"projectDir"`,
      `"parent"`, `"layout"`, `"gradle"`, `"project"` or `"isolated"` (`property("rootDir")`), and one
      whose name is a string joined to something else (`property("root" + "Dir")`), with
      `System.getProperty` and `System.getenv` too
    - the strings `"user.dir"` and `"PWD"`
    - `parent`, `parentFile`, `getParent`, `getParentFile`, `toPath().root` and `toPath().getRoot()`, on any
      receiver or on none (`run { parent }`, `let(File::getParent)`), unless `mkdirs`, `mkdir` or
      `exists` follows or the name is assigned a value (a publication's `parent = "x"`)
  - `layout`, `gradle`, `gradle.startParameter` and `gradle.lifecycle` are known by a list of members,
    in the settings, the root build file and the modules. Any other member, and the object itself as
    a value, MUST select Full with no entry. The settings' own `layout.settingsDirectory` and
    `layout.rootDirectory` are read as before.
    - `layout`: `projectDirectory`, `buildDirectory`, `dir`, `file` and `files`; on `rootProject.layout`
      only the first two.
    - `gradle`: `extra`, `ext`, `taskGraph`, `startParameter`, `gradleVersion`, `lifecycle`,
      `beforeProject`, `afterProject`, `projectsLoaded` and `projectsEvaluated`.
    - `gradle.startParameter`: `taskNames`, `taskRequests`, `excludedTaskNames`, `logLevel`,
      `maxWorkerCount`, and the flags `isOffline`, `isDryRun`, `isBuildScan`, `isRerunTasks`,
      `isRefreshDependencies`, `isContinueOnFailure`, `isBuildCacheEnabled` and
      `isParallelProjectExecutionEnabled`.
    - `gradle.lifecycle`: `beforeProject` and `afterProject`.
  - The settings file and the root build file MUST select Full, with no entry, wherever they use the
    looked-up names above, `"user.dir"`, `"PWD"`, or `parent`, `getParent` or `toPath().root` as above.
    `parentFile`, which many tasks use to make a directory, counts there only in what is handed on.
  - A settings or root build file that hands another project the root directory under any name in this
    requirement or in GMS-V0-004 MUST select Full, with no entry. It hands on what these use:
    - a block that configures other projects
    - a statement that uses an extra property other than to compare it, `extraProperties`, `extensions`, `version`, the
      `description` or `group` of a project, or the properties of `System`, or that uses `taskGraph`
    - any other statement, unless it is a declaration (`val`, `var`, `fun`), an `import`, a task of the
      root project (`tasks`, `task`), a message or a check (`println`, `logger`, `require`, `check`), or one of
      `plugins`, `buildscript`, `repositories`, `pluginManagement`, `dependencyResolutionManagement`,
      `include`, `includeBuild` and `enableFeaturePreview`
    - a value that one of these uses, directly or through another value
  - What is handed on MUST NOT hold the project, `rootProject`, the settings or `this` as a value.
    `this as Test` is a task and is left alone. Of `rootProject` it may use only `file`,
    `projectDir`, `rootDir`, `layout`, `extra`, `ext`, `name`, `version`, `group`, `description`,
    `findProperty`, `property`, `hasProperty` and `libs`. It MUST NOT hold a path with a `..` in it,
    also when the path is held in a value. The one exception is a whole `file("../x")`, which names a
    directory beside the checkout.
  - It may hold a path below the root directory (`layout.projectDirectory.asFile.resolve("docs/a.txt")`),
    which is read as GMS-V0-004 and GMS-V0-008 say. Such a path may be followed only by `asFile`,
    `path`, `absolutePath`, `absoluteFile`, `invariantSeparatorsPath` or `toString()`, and its argument
    may hold no `..` and no `parent`.
- `GMS-V0-025`: (accepted 2026-12-23 by the owner; V1-5846) A module whose build file, `reads` entry or root build file read (GMS-V0-008) names
  another module's `build/` directory, a path in it or a directory that holds it MUST depend on that
  module as GMS-V0-007 says. No change lands there, so ownership of the path alone would leave the
  reader out.
  - In a module's build file this holds for every string that names such a directory from the root,
    whatever uses it.
  - A `computedReads` entry does not remove the dependency. The part of a vouched path before its
    computed part (`"core/build/$p/out"`) counts as a name. When a `build` directory stands below a
    computed part (`"$p/build/out"`), in the path or in a name it uses, the module MUST depend on
    every module. A vouched path that names neither stays the entry's promise.
  - A literal in the root build file makes no such dependency when it stands in a top-level
    `tasks.register<Exec>("name") { … }` whose block uses only `dependsOn`, `commandLine`, `args`,
    `executable`, `environment`, `workingDir`, `description`, `group`, `isIgnoreExitValue`, `true` and
    `false`, and neither a project block nor an extra property can hold a root task.
  - `beforeProject`, `afterProject`, `projectsLoaded` and `projectsEvaluated` open a project block as
    `subprojects` and `allprojects` do. `getTasksByName` and `getAllTasks` MUST select Full unless
    their recursion is the literal `false`. So MUST `getByPath`, `findByPath`, `beforeTask`,
    `afterTask`, the `addTask…Listener` calls, and `allTasks` other than to ask about it (`any`, `none`,
    `all`, `count`, `size`, `isEmpty`, `isNotEmpty`, `contains`). The block of such a question may use only
    the members `name`, `path`, `project`, `group`, `enabled`, `didWork`, `getDependencies`, `startsWith`,
    `endsWith`, `contains`, `equals`, `matches` and `lowercase`. A module's build file that uses one of
    these hooks or the list of other projects MUST select Full. None of these has an entry.
  - A string that holds `..` in a block of the root build file that configures other projects, or in a
    value such a block uses, MUST select Full whatever call takes it. Each project reads the path from
    its own directory, where it leads to the other modules. No entry, a `knownNames` one included,
    hides it. `...` is no step up.
  - `::project` looks up any project by a name. In the settings file or the root build file it MUST
    select Full with no entry. In a module's build file GMS-V0-004 lets an entry vouch for it. Every
    module MUST then depend on every other one, since the reader cannot tell which is meant.

## Detection and known unknowns

These are not modelled. Each one either selects Full or stays a named unknown:

- **Runtime reads of another module's files.** Examples are test resources loaded by path, or
  Robolectric assets resolved from another module. These are unknown unless a build file names
  the directory or the module declares it in `reads`, which GMS-V0-008 covers.
- **Composite builds** (`includeBuild`). Changes inside the included build's directory select Full.
  The included build's own changes reach this repository only through its published or
  substituted artifact. They are outside this graph, as cross-repository packages are for Swift
  (SATS-V0-761).
- **Plugins applied from build logic.** These can add dependencies that no module build file
  names. Build logic changes select Full (GMS-V0-005), but an unchanged convention plugin's edges
  are not read. A repository whose convention plugins add `project(...)` dependencies has to name
  them in each module.
- **What a launched command reads.** `commandLine("python3", script, path)` runs a program this
  reader does not follow. A test that depends on such a command's inputs in another module declares
  them in `reads`.
- **Root-relative paths given in another form.** A build file reaches another module's directory
  through the edges GMS-V0-008 names. Each other spelling selects Full (GMS-V0-004): a template
  (`"$rootDir/x"`, `"${rootProject.projectDir}/x"`), `File(rootDir, "x")`, a root directory held in
  a variable or joined to text, a `resolve` on a root directory that a path call takes
  (`rootProject.projectDir.resolve("x")`, on one line or several), and a string held in a variable
  that `rootProject.file` takes. The other names of the directory that GMS-V0-024 lists
  are refused by it.
- **Names this reader cannot see.** Build files are read as text, and no Gradle or Kotlin code runs. The
  names of the root directory in GMS-V0-024 are a list. A root directory reached by a computed name
  (`property(key)`), by reflection, through the output of a command (`pwd`,
  `git rev-parse --show-toplevel`), through the parts of a path (`toPath().subpath(0, 3)`), or by
  code outside the build files (a plugin, build logic, a script a task runs) is not seen, and the
  plan can then leave out a module. The same holds for a path that leaves the checkout and enters it
  again by the checkout's own directory name (`file("../corvint/core")`). A repository that does
  this declares the read in `reads`.
- **What an entry leaves open.** An entry for a value with no literal part (`p`) promises that it is no
  other module's file. The reader cannot check a value that an environment variable or a property
  gives.
- **Files that one module makes outside its `build/` directory for another.** GMS-V0-025 ties a
  reader to the module whose `build/` directory it names. When a task writes to a shared directory
  instead (`into(rootProject.file("gen"))`), or the build moves the build directory, a module that
  reads the result owns changes there but does not depend on the writer. It names the writer with
  `project(":x")`.
- **A value that ends in a separator.** `"${p}core"` and `p + "core"` read as a longer name, which is
  what they are unless `p` itself ends in `/`. A module that reads another one this way declares it
  in `reads`.
- **An included build that an operator points back at this checkout.** The entry promises it does not
  (GMS-V0-004). The reader refuses the forms that show it in the text, not a value set outside it.
- **Task blocks this reader does not see as one.** A same-named member can still hide a script value
  in the body of an extension function on a task type (`fun Report.wire() { … }`), in a lambda typed
  with one (`Action<Report>`), and in the block of a build-logic class that has a listed type's
  simple name and no package. A task name `dependsOn` takes in the first two selects Full already.
- **Static checks are not unit tests.** Lint, coverage floors, release smoke tests and device
  suites stay in the repository's full gate. A narrowed PASS is not a merge signal.

## Trust boundary, limits, and failure behavior

The selector reads only the planned tree through `fs.FS`, so it cannot read outside the checkout.
Non-regular files are refused, and each file is read with the GMS-V0-003 bound. Each failure mode
in GMS-V0-004, GMS-V0-005 and GMS-V0-009 falls back to the declared full command (`make gate` in
Beamfall Android), never to a smaller set.

## Acceptance, rollout, and rollback

- Acceptance: the fixture tests in Traceability, and a recorded before/after wall time on a
  one-module Beamfall Android change, run through that repository's `make gate-affected`.
- Rollout: a repository opts in by adding the `gradle` member.
- Rollback: delete the `gradle` member from the repository's `.corvint/test-commands.json`. The
  Gradle languages then run their full commands again. In Corvint, removing `placeGradle`, the
  `declared:gradle:` invocation case and `internal/gradlemodules` restores the previous
  behaviour.

## Traceability

| Requirement | Implementation | Evidence |
|---|---|---|
| `GMS-V0-001` | `Select` over `fs.FS` in `internal/gradlemodules/gradlemodules.go` | `TestGMSV0006LeafChangeSelectsOnlyItself`, `TestGMSV0007CoreChangeSelectsDependents` (both read an in-memory `fstest.MapFS`) |
| `GMS-V0-002` | `Config.Validate`; `gradleDeclaration` in `internal/sessiontest/declared.go` | `TestGMSV0002InvalidConfigIsFull`, `TestGMSV0002KnownNames`, `TestGMSV0002GradleDeclaration` |
| `GMS-V0-003` | `MaxFileBytes`, `readFirst` | `TestGMSV0004UnmodelledSettingsFailClosed` (oversized case) |
| `GMS-V0-004` | `readProject`; `hiddenValues` in `internal/gradlemodules/taskblocks.go`; `os.OpenRoot` in `cmd/corvint/test.go` | `TestGMSV0004RelativeTaskPathInARootBlock`, `TestGMSV0004TaskTypeMemberHidesValue`, `TestGMSV0004TaskBlockScanGrowth`, `TestGMSV0004PathGivenAsText`, `TestGMSV0004UnmodelledSettingsFailClosed`, `TestGMSV0004InlineIncludes`, `TestGMSV0004SymlinkOutsideCheckout`, `TestGMSV0004VouchedComputedRead`, `TestGMSV0004CommentsInStrings`, `TestGMSV0004JoinedRelativePath`, `TestGMSV0004ComputedRootBuildPath`, `TestGMSV0004ComputedSettingsPath`, `TestGMSV0004MultilineInclude`, `TestGMSV0004RootValueAndLinkedRead`, `TestGMSV0004GroovyScriptFailsClosed`, `TestGMSV0004ProjectComparisonIsNotACall`, `TestGMSV0004RootBuildChainedPath`, `TestGMSV0004OwnReadThroughLink`, `TestGMSV0004SettingsAppliesScript`, `TestGMSV0004RootValueSourceAndLinkedSettingsPath`, `TestGMSV0004PlainLocalReadLinkAndChain`, `TestGMSV0004SettingsFilesRead`, `TestGMSV0004QuotedAccessorAndSettingsChain`, `TestGMSV0004ComputedModuleReadFailsClosed`, `TestGMSV0004RenameAndTwoBuildFilesFailClosed`, `TestGMSV0004UnmodelledPathArgumentsFailClosed`, `TestGMSV0004UnplacedReadFailsClosed`, `TestGMSV0004UnplacedSettingsReadFailsClosed`, `TestGMSV0004RenamedReadFailsClosed`, `TestGMSV0004TemplateAndProjectHandlesFailClosed`, `TestGMSV0004UnknownNameFailsClosed`, `TestGMSV0004OwnDirectoryReachesNestedModules`, `TestGMSV0004NamedTaskPathIsADependency`, `TestGMSV0004TaskPathIsADependency`, `TestGMSV0008RootRelativeForms` |
| `GMS-V0-005` | `rootConfig`, `configDirs` | `TestGMSV0005BuildConfigurationIsFull` |
| `GMS-V0-006` | `Select` ownership | `TestGMSV0006LeafChangeSelectsOnlyItself` |
| `GMS-V0-007` | `Select` reverse-dependency walk | `TestGMSV0007CoreChangeSelectsDependents` |
| `GMS-V0-008` | shared directories in `readProject`; `Config.Reads` | `TestGMSV0008SharedSourceDirectory`, `TestGMSV0008DeclaredReads`, `TestGMSV0008LaterSharedArguments`, `TestGMSV0008RootBuildSharedPath`, `TestGMSV0008RelativeReadCarriers`, `TestGMSV0008ReadUnderNestedModule`, `TestGMSV0008EscapedRelativeRead`, `TestGMSV0008EscapedPlainRead`, `TestGMSV0008ComputedReadUnderNestedModule`, `TestGMSV0008RootRelativeForms` |
| `GMS-V0-009` | `Select` unowned paths | `TestGMSV0009UnownedPathsFailClosed` |
| `GMS-V0-010` | task assembly in `Select` | `TestGMSV0010TestlessModulesAndAlways` |
| `GMS-V0-011` | `placeGradle` in `internal/sessiontest/plan.go`; `gradleTier` in `internal/sessiontest/effect.go`; the `declared:gradle:` case in `Invocations`; `testGradleSelection` in `cmd/corvint/test.go`, called from `testFillPlan` and `affectedDecideVerdict`; `creditGradle` in `internal/sessiontest/effect.go` | `TestGMSV0011NarrowedPlanRunsModuleTasks`, `TestGMSV0011EmptySelectionAndOtherLanguages`, `TestGMSV0011GradleTasksAloneAreNarrowed`, `TestGMSV0011VerdictTiers`, `TestGMSV0011GradleOwnedUnownedPath`, `TestGMSV0011GradleOwnedResourceVerdictParity` |
| `GMS-V0-012` | `placeGradle` guards | `TestGMSV0012FullKeepsDeclaredSuite`, `TestGMSV0012ForcedFullCommandIsKept` |
| `GMS-V0-013` | `observed` in `Select`; `gradleObserved` in `cmd/corvint/test.go` | `TestGMSV0013ObservedTestsKeepTheirModule` |
| `GMS-V0-020` | `validReadsEntry`, `validSettingsEntry`, `advise`, `coverage` in `internal/gradlemodules/vouch.go`; `chains` in `internal/gradlemodules/chained.go`; `written`, `namesCheckout` in `internal/gradlemodules/carriedpaths.go`; `urlArgument` in `internal/gradlemodules/textpaths.go`; `lostIn` in `internal/gradlemodules/gradlemodules.go` | `TestGMSV0020AdvisedEntryIsAcceptedAndClears`, `TestGMSV0020NoAdviceThatDoesNotHelp`, `TestGMSV0020WholeUseVouchesForItselfOnly`, `TestGMSV0020WholeUseEndsWhereItsTextEnds`, `TestGMSV0020WholeUseClearsOnlyTheBuildsOwnText`, `TestGMSV0020ReadsEntryForm`, `TestGMSV0020VouchedReadDoesNotVouchForAPathBuiltOnIt`, `TestGMSV0020VouchedReadStaysVouched`, `TestGMSV0020VouchedValueIsFollowedThroughEveryUse`, `TestGMSV0020RefusalNamesTheUseThatIsNotFollowed`, `TestGMSV0020GeneratedUsesOfAVouchedPath`, `TestGMSV0020RepositoryURLChosenByABranch`, `TestGMSV0020DirectoryGivenLater`, `TestGMSV0020VouchedIncludedBuild`, `TestGMSV0020SameValueThroughTextAndProviders`, `TestGMSV0020FirstStatementAfterALambdaHeader`, `TestGMSV0020WrittenFileInTheBuildDirectory` |
| `GMS-V0-021` | `refusals` in `internal/gradlemodules/vouch.go`; `readProject` | `TestGMSV0021EveryRefusalInFileOrder`, `TestGMSV0021UnmodelledIncludeDoesNotCascade` |
| `GMS-V0-022` | `testGradleSelection` in `cmd/corvint/test.go` | `TestGMSV0022FullNamesTheReplacingCommand` |
| `GMS-V0-023` | `owners` in `internal/gradlemodules/gradlemodules.go`; `creditGradle` in `internal/sessiontest/effect.go` | `TestGMSV0023ModuleDirectoryOwnsEveryFile`, `TestGMSV0023GradleOwnedNewSource` |
| `GMS-V0-024` | `builtPaths` in `internal/gradlemodules/pathbuilders.go`; `textCalls` in `internal/gradlemodules/textfunctions.go`; `messageText` in `internal/gradlemodules/messagetext.go`; `refuseMembers`, `refuseOtherProjects`, `refuseRootNames`, `namedRoot`, `stepsUp`, `handedOn`, `givesRoot` in `internal/gradlemodules/rootvalues.go` | `TestGMSV0024PathOnAnUnplacedReceiverIsNotUnderTheModule`, `TestGMSV0024PathUnderAPlacedDirectoryNarrows`, `TestGMSV0024OneNameAfterAValueIsAPathUnlessItIsAMessage`, `TestGMSV0024TextFunctionThatMakesAPathSelectsFull`, `TestGMSV0024PathAfterOtherTextInAString`, `TestGMSV0024EveryNameOfTheRootDirectory`, `TestGMSV0024MessageThatIsKept`, `TestGMSV0024RootDirectoryHandedOnByTheRootFile`, `TestGMSV0024ParentAndRootProjectMembers`, `TestGMSV0024OnlyWebAddressesNameNoPath` |
| `GMS-V0-025` | `addBuildReaders` in `internal/gradlemodules/gradlemodules.go`; `rootCommands` in `internal/gradlemodules/rootcommands.go`; `stepInBlock`, `asksOnly`, `dependOnEachOther`, `readBelow`, `dependOnBuilt` in `internal/gradlemodules/rootvalues.go` | `TestGMSV0025ReaderOfABuildDirectory`, `TestGMSV0025RootCommandOverBuiltFiles`, `TestGMSV0025RootCallThatReachesOtherProjects`, `TestGMSV0025VouchedPathBelowABuildDirectory`, `TestGMSV0025StepUpInABlockForOtherProjects`, `TestGMSV0025ProjectLookedUpByAName` |

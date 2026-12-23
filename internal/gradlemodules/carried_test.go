// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// settingsWith plans a change to changed for settings that end in text, with
// entries vouched for and every name in text known.
func settingsWith(t *testing.T, text string, entries []string, changed string) Selection {
	t.Helper()
	c := config()
	c.ComputedSettings = entries
	for _, name := range regexp.MustCompile(`[A-Za-z_]\w*`).FindAllString(text, -1) {
		if !slices.Contains(c.KnownNames, name) {
			c.KnownNames = append(c.KnownNames, name)
		}
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	return Select(appended([2]string{settingsFile, text}), c, []string{changed}, nil)
}

// GMS-V0-020: a repository's url may choose between uses that are each known.
// A branch that builds a further path is still refused.
func TestGMSV0020RepositoryURLChosenByABranch(t *testing.T) {
	const kit = `ui!!.resolve("kit/repo")`
	for _, tc := range []struct {
		name, url string
		full      bool
	}{
		{"if and else", "if (local) {\n        uri(" + kit + ")\n    } else {\n        uri(file(\"vendor/repo\"))\n    }", false},
		{"if without braces", `if (local) uri(` + kit + `) else uri("https://repo.example/m2")`, false},
		{"else if", `if (local) uri(` + kit + `) else if (other) uri("https://a.example") else { uri("https://b.example") }`, false},
		{"when", "when {\n        local -> uri(" + kit + ")\n        else -> uri(file(\"vendor/repo\"))\n    }", false},
		{"when with a subject", "when (mode) {\n        \"a -> b\", \"c\" -> { uri(" + kit + ") }\n        else -> \"https://repo.example/m2\"\n    }", false},
		{"a branch goes on", `if (local) uri(` + kit + `.resolve("core")) else uri(file("vendor/repo"))`, true},
		{"a branch goes back", `if (local) uri(` + kit + `.resolveSibling("core")) else uri(file("vendor/repo"))`, true},
		{"a branch is text", `if (local) uri(` + kit + `) else other`, true},
		{"a branch joins text", `if (local) uri(` + kit + `) else "$other/core"`, true},
		{"a when branch goes on", "when {\n        local -> uri(" + kit + ".resolve(\"core\"))\n        else -> uri(file(\"vendor/repo\"))\n    }", true},
		{"a when branch is text", "when {\n        local -> uri(" + kit + ")\n        else -> other\n    }", true},
		{"a condition follows", `(if (local) uri(` + kit + `) else uri(file("vendor/repo"))).resolve("core")`, true},
	} {
		text := "val ui: File? = given\ndependencyResolutionManagement { repositories { maven {\n    name = \"Kit\"\n    url = " + tc.url + "\n} } }"
		got := settingsWith(t, text, []string{kit, "ui!!"}, leafChange)
		if got.Full != tc.full {
			t.Errorf("%s: Full = %v, want %v: %s", tc.name, got.Full, tc.full, got.Reason)
		}
		if got := settingsWith(t, text, nil, leafChange); !got.Full {
			t.Errorf("%s: narrows without an entry", tc.name)
		}
		if strings.Contains(tc.url, "vendor/repo") {
			if got := settingsWith(t, text, []string{kit, "ui!!"}, "vendor/repo/a.pom"); !got.Full {
				t.Errorf("%s: a change in the other repository is not Full", tc.name)
			}
		}
	}
	// A url that is read again is followed there, and so is one that is no
	// repository's.
	for name, text := range map[string]string{
		"read again":    "maven { url = uri(" + kit + ")\n    file(url.path + \"/x\") }",
		"no repository": "thing { url = uri(" + kit + ") }",
	} {
		if got := settingsWith(t, "val ui: File? = given\n"+text, []string{kit, "ui!!"}, leafChange); !got.Full {
			t.Errorf("%s: narrows", name)
		}
	}
}

// GMS-V0-020: an included build takes its whole directory. Its entry promises
// that the directory is not in the checkout, a change below any directory the
// settings name selects Full, and a directory made from the build's own is
// refused.
func TestGMSV0020VouchedIncludedBuild(t *testing.T) {
	const outside = "val given = providers.environmentVariable(\"UI\").orNull?.let(::file)\n" +
		"val ui = given ?: listOf(file(\"../ui\"), file(\"../../../ui\")).firstOrNull { it.resolve(\"settings.gradle.kts\").isFile }\n"
	entries := []string{"ui", "ui!!", "::file", `it.resolve("settings.gradle.kts")`, `providers.environmentVariable("UI").orNull?.let(::file)`}
	const block = " {\n    dependencySubstitution { substitute(module(\"a:b\")).using(project(\":kit\")) }\n}"
	for _, tc := range []struct {
		name, text, changed string
		full                bool
	}{
		{"value", outside + "includeBuild(ui)", leafChange, false},
		{"not null", outside + "if (ui != null) { includeBuild(ui!!) }", leafChange, false},
		{"with a block", outside + "if (ui != null) {\n  includeBuild(ui!!)" + block + "\n}", leafChange, false},
		{"in plugin management", outside + "pluginManagement { includeBuild(ui!!)" + block + " }", leafChange, false},
		{"a change outside every module", outside + "includeBuild(ui!!)", "elsewhere/ui/a.kt", true},
		{"a further path", outside + "includeBuild(ui!!.resolve(\"kit\"))", leafChange, true},
		{"a further path in text", outside + "includeBuild(\"${ui!!.path}/kit\")", leafChange, true},
		{"inside, changed below", "val ui = file(\"core/plugins\")\nincludeBuild(ui)", "core/plugins/src/P.kt", true},
		{"inside with a block, changed below", "val ui = file(\"core/plugins\")\nincludeBuild(ui)" + block, "core/plugins/src/P.kt", true},
		{"one of two inside, changed below", "val ui = given ?: file(\"core/plugins\")\nincludeBuild(ui)", "core/plugins/src/P.kt", true},
		{"the parent", "val ui = file(\"..\")\nincludeBuild(ui)", leafChange, true},
		{"the parent of the parent", "val ui = file(\"../../\")\nincludeBuild(ui)", leafChange, true},
		{"the checkout by itself", "val ui = file(\".\")\nincludeBuild(ui)", leafChange, true},
		{"the root directory", "val ui = rootDir\nincludeBuild(ui)", leafChange, true},
		{"the root's parent", "val base = settingsDir\nval ui = base.parentFile\nincludeBuild(ui)", leafChange, true},
		{"the working directory", "val ui = File(System.getProperty(\"user.dir\"))\nincludeBuild(ui)", leafChange, true},
	} {
		if got := settingsWith(t, tc.text, entries, tc.changed); got.Full != tc.full {
			t.Errorf("%s: Full = %v, want %v: %s", tc.name, got.Full, tc.full, got.Reason)
		}
	}
	// An entry of a module makes no such promise.
	if got := selectWith(t, "val b = file(p)\nincludeBuild(b)", "p", leafChange); !got.Full {
		t.Error("includeBuild in a module's build file narrows")
	}
}

// GMS-V0-020: trimming a text and falling back to another provider give the
// same value, or one with an entry of its own.
func TestGMSV0020SameValueThroughTextAndProviders(t *testing.T) {
	const use = "\ntasks.withType<Test>().configureEach { systemProperty(\"d\", b) }"
	const given = `providers.gradleProperty("repo")`
	for _, tc := range []struct {
		name, text string
		full       bool
	}{
		{"trim", `val b = file(p).path.trim()`, false},
		{"trim an end", `val b = file(p).path.trimEnd().trimStart()`, false},
		{"map and trim", `val b = provider { file(p).path }.map { it.trim() }.get()`, false},
		{"map with a name and trim", `val b = provider { file(p).path }.map { text -> text.trim() }.get()`, false},
		{"fallback", `val b = provider { file(p).path }.orElse(other.asText.map { it.trim() }).get()`, false},
		{"fallback to a lookup", `val b = provider { file(p).path }.orElse(` + given + `).get()`, false},
		{"value or other", `val b = provider { file(p).path }.getOrElse(other)`, false},
		{"is the fallback", `val b = ` + given + `.orElse(provider { file(p).path }).get()`, false},
		{"two fallbacks", `val b = provider { file(p).path }.orElse(other).orElse(another).get()`, false},
		{"trim a character", `val b = file(p).path.trim('/')`, true},
		{"trim by a test", `val b = file(p).path.trimEnd { it != ':' }`, true},
		{"map adds text", `val b = provider { file(p).path }.map { it + "/x" }.get()`, true},
		{"map trims and adds text", `val b = provider { file(p).path }.map { it.trim() + "/x" }.get()`, true},
		{"map resolves", `val b = provider { file(p) }.map { it.resolve("core/x") }.get()`, true},
		{"fallback to text", `val b = provider { file(p).path }.orElse("core/src/a.txt").get()`, true},
		{"fallback adds text", `val b = provider { file(p).path }.orElse(other.map { it + "/core" }).get()`, true},
		{"goes on after the fallback", `val b = provider { file(p) }.orElse(other).get().resolve("core/x")`, true},
		{"goes on after being the fallback", `val b = other.orElse(provider { file(p) }).get().resolveSibling("core/x")`, true},
		{"text before the fallback", `val b = provider { "core/x" }.orElse(provider { file(p).path }).get()`, true},
	} {
		if got := selectWith(t, tc.text+use, "p", leafChange); got.Full != tc.full {
			t.Errorf("%s: Full = %v, want %v: %s", tc.name, got.Full, tc.full, got.Reason)
		}
	}
}

// GMS-V0-020: the header of a lambda is no part of its first statement.
func TestGMSV0020FirstStatementAfterALambdaHeader(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		full       bool
	}{
		{"on the next line", "others.forEach { current ->\n    val b = file(p)\n    println(b)\n}", false},
		{"on the same line", "others.forEach { current -> val b = file(p); println(b) }", false},
		{"typed", "others.forEach { current: File ->\n    val b = file(p)\n    println(b)\n}", false},
		{"two names", "others.forEachIndexed { i, current ->\n    val b = file(p)\n    println(b)\n}", false},
		{"in brackets", "names.forEach { (key, current) ->\n    val b = file(p)\n    println(b)\n}", false},
		{"first statement resolves a sibling", "others.forEach { current ->\n    val b = file(p).resolveSibling(\"core/x\")\n    println(b)\n}", true},
		{"second statement resolves a sibling", "others.forEach { current ->\n    val b = file(p)\n    println(b.resolveSibling(\"core/x\"))\n}", true},
		{"first statement joins text", "others.forEach { current ->\n    val b = \"${file(p)}/core\"\n    println(b)\n}", true},
		{"gives the value back", "val c = others.map { current -> file(p) }.first().resolveSibling(\"core/x\")", true},
		{"a when branch", "val c = when (names) {\n    others -> file(p)\n    else -> null\n}\nprintln(c!!.resolveSibling(\"core/x\"))", true},
	} {
		if got := selectWith(t, tc.body, "p", leafChange); got.Full != tc.full {
			t.Errorf("%s: Full = %v, want %v: %s", tc.name, got.Full, tc.full, got.Reason)
		}
	}
}

// GMS-V0-020: a known writer ends a path that is in the module's own build
// directory and that the build does not read as well.
func TestGMSV0020WrittenFileInTheBuildDirectory(t *testing.T) {
	const dir = "val dir = layout.buildDirectory.dir(\"out/diffs\")\n"
	const out = "val out = dir.get().asFile.apply { mkdirs() }\n"
	const loop = "others.forEach { current ->\n    "
	const helper = "fun save(before: File, after: File, to: File): Long {\n    ImageIO.read(before)\n    to.parentFile.mkdirs()\n" +
		"    ImageIO.write(ImageIO.read(after), \"png\", to)\n    ImageIO.write(shipped, \"png\", to)\n    return 1L\n}\n"
	for _, tc := range []struct {
		name, text string
		full       bool
	}{
		{"image", dir + out + loop + "ImageIO.write(shipped, \"png\", File(out, current.name))\n}", false},
		{"image by a name", dir + out + loop + "val b = File(out, current.name)\n    ImageIO.write(shipped, \"png\", b)\n}", false},
		{"text by a path", dir + out + loop + "java.nio.file.Files.writeString(File(out, current.name).toPath(), names)\n}", true},
		{"stream", dir + out + loop + "java.io.FileOutputStream(File(out, current.name)).close()\n}", false},
		{"helper", helper + dir + out + loop + "save(shipped, current, File(out, current.name))\n}", false},
		{"read by the same name", dir + out + loop + "val b = File(out, current.name)\n    ImageIO.write(shipped, \"png\", b)\n    println(ImageIO.read(b))\n}", true},
		{"read before by the same name", dir + out + loop + "val b = File(out, current.name)\n    println(b.readText())\n    ImageIO.write(shipped, \"png\", b)\n}", true},
		{"read by the same call", dir + out + loop + "ImageIO.write(shipped, \"png\", File(out, current.name))\n    println(ImageIO.read(File(out, current.name)))\n}", true},
		{"read in a message", dir + out + loop + "ImageIO.write(shipped, \"png\", File(out, current.name))\n    println(\"wrote ${File(out, current.name).readText()} now\")\n}", true},
		{"helper reads it", strings.Replace(helper, "ImageIO.read(before)", "ImageIO.read(to)", 1) + dir + out + loop + "save(shipped, current, File(out, current.name))\n}", true},
		{"passed as the file read", helper + dir + out + loop + "save(File(out, current.name), current, File(out, current.name))\n}", true},
		{"passed by name", helper + dir + out + loop + "save(shipped, current, to = File(out, current.name))\n}", true},
		{"a sibling of it", dir + out + loop + "val b = File(out, current.name)\n    ImageIO.write(shipped, \"png\", b.resolveSibling(\"core/x\"))\n}", true},
		{"in the sources", "val out = file(\"src/main/res\")\n" + loop + "ImageIO.write(shipped, \"png\", File(out, current.name))\n}", true},
		{"in another module", "val out = rootProject.file(\"core/build/out\")\n" + loop + "ImageIO.write(shipped, \"png\", File(out, current.name))\n}", true},
		{"above the build directory", strings.Replace(dir, "out/diffs", "../../core/src", 1) + out + loop + "ImageIO.write(shipped, \"png\", File(out, current.name))\n}", true},
		{"another build directory", "layout.buildDirectory.set(names)\n" + dir + out + loop + "ImageIO.write(shipped, \"png\", File(out, current.name))\n}", true},
		{"a name bound twice", dir + "var out = dir.get().asFile\n" + loop + "ImageIO.write(shipped, \"png\", File(out, current.name))\n}", true},
		{"an unknown writer", dir + out + loop + "Exporter.write(shipped, \"png\", File(out, current.name))\n}", true},
		{"not the file argument", dir + out + loop + "ImageIO.write(shipped, File(out, current.name), names)\n}", true},
	} {
		entry := "out, current.name"
		if got := selectWith(t, tc.text, entry, leafChange); got.Full != tc.full {
			t.Errorf("%s: Full = %v, want %v: %s", tc.name, got.Full, tc.full, got.Reason)
		}
	}
	const text = dir + out + loop + "ImageIO.write(shipped, \"png\", File(out, current.name))\n}"
	c := writer()
	c.ComputedReads = map[string][]string{":feature-x": {"out, current.name"}}
	for _, root := range []string{
		"subprojects { layout.buildDirectory.set(rootProject.file(\"out/all\")) }",
		"allprojects { buildDir = rootProject.file(\"out/all\") }",
	} {
		if got := Select(appended([2]string{"build.gradle.kts", root}, [2]string{moduleFile, text}), c, []string{leafChange}, nil); !got.Full {
			t.Errorf("%s: a file in a build directory the root build moves is taken for one in the module: %+v", root, got)
		}
	}
	// The file may be named in a message, whose use has an entry of its own.
	const helped = helper + dir + out + loop + "val n = save(shipped, current, File(out, current.name))\n    println(\"$n differ, see ${File(out, current.name).relativeTo(rootDir)} now\")\n}"
	c.ComputedReads = map[string][]string{":feature-x": {"out, current.name", "File(out, current.name).relativeTo(rootDir)"}}
	c.KnownNames = append(c.KnownNames, "save", "n", "relativeTo", "rootDir", "println", "to", "before", "after", "parentFile", "read", "Long")
	if got := Select(appended([2]string{moduleFile, helped}), c, []string{leafChange}, nil); got.Full {
		t.Errorf("a message about the written file: %s", got.Reason)
	}
}

// GMS-V0-025: a root task that only runs a command over what the modules build
// makes no module read it. Every other use of such a path in the root build
// file, or a way for a module to take that task, keeps the module.
func TestGMSV0025RootCommandOverBuiltFiles(t *testing.T) {
	const command = `commandLine("python3", "script/check.py", "feature-x/build/outputs/apk")`
	const check = "tasks.register<Exec>(\"check\") {\n    dependsOn(\"smoke\")\n    " + command + "\n}\n"
	const module = "app/build.gradle.kts"
	for _, tc := range []struct {
		name, root string
		app        string
		kept       bool
	}{
		{"command", check, "", false},
		{"command with an environment", strings.Replace(check, "dependsOn(\"smoke\")", "environment(\"SCAN\", \"0\")\n    isIgnoreExitValue = true", 1), "", false},
		{"a list of such tasks used by root tasks", check + "val checks = tasks.withType<Exec>()\ntasks.register(\"all\") { dependsOn(checks) }\n", "", false},
		{"command in every module", "subprojects { tasks.register<Exec>(\"check\") {\n " + command + "\n} }\n", "", true},
		{"input of every module's tests", check + "subprojects { tasks.withType<Test>().configureEach { inputs.dir(rootProject.file(\"feature-x/build/outputs/apk\")) } }\n", "", true},
		{"a value", check + "val apk = file(\"feature-x/build/outputs/apk\")\n", "", true},
		{"an output", strings.Replace(check, "dependsOn(\"smoke\")", "outputs.file(\"gen/report.txt\")", 1), "", true},
		{"an action", strings.Replace(check, "dependsOn(\"smoke\")", "doLast { publish() }", 1), "", true},
		{"a named task", "val check = " + check, "", true},
		{"a chained task", strings.TrimSuffix(check, "\n") + ".also { publish(it) }\n", "", true},
		{"taken by a block", check + "val gate = tasks.named(\"check\")\nsubprojects { tasks.withType<Test>().configureEach { dependsOn(gate) } }\n", "", true},
		{"taken by a block as a list", check + "val gates = tasks.withType<Exec>()\nsubprojects { tasks.withType<Test>().configureEach { inputs.files(gates) } }\n", "", true},
		{"taken by an extra property", check + "extra[\"gate\"] = tasks.named(\"check\")\n", "", true},
		{"taken by an extra property through a name", check + "val gate = tasks.named(\"check\")\nextra[\"gate\"] = gate\n", "", true},
		{"taken by a module's path", check, `tasks.withType<Test>().configureEach { dependsOn(":check") }`, true},
		{"taken by a module's input", check, `tasks.withType<Test>().configureEach { inputs.files(rootProject.tasks.named("check")) }`, true},
		{"taken by a module's parent", check, `tasks.withType<Test>().configureEach { dependsOn(parent!!.tasks.named("check")) }`, true},
		{"taken by a module's lookup", check, `tasks.withType<Test>().configureEach { dependsOn(project(":").tasks.named("check")) }`, true},
		{"taken by a module's task path", check, `tasks.withType<Test>().configureEach { inputs.files(tasks.getByPath(":check")) }`, true},
	} {
		c := config()
		for _, name := range usedName.FindAllString(tc.root+tc.app, -1) {
			c.KnownNames = append(c.KnownNames, name)
		}
		got := Select(appended([2]string{"build.gradle.kts", tc.root}, [2]string{module, tc.app}), c, []string{leafChange}, nil)
		if kept := got.Full || slices.Contains(got.Modules, ":app"); kept != tc.kept {
			t.Errorf("%s: :app kept = %v, want %v: %+v", tc.name, kept, tc.kept, got)
		}
	}
}

// writer declares the names a build uses to write a file.
func writer() Config {
	c := config()
	c.KnownNames = append(c.KnownNames, "current", "asFile", "mkdirs", "ImageIO", "write", "forEach", "out", "dir", "buildDirectory", "layout", "get", "apply", "name", "File")
	return c
}

// GMS-V0-025: a module that reads what another one builds depends on it, so a
// change to the sources behind it runs both. An unrelated module stays out.
func TestGMSV0025ReaderOfABuildDirectory(t *testing.T) {
	const text = "val out = layout.buildDirectory.dir(\"out/diffs\").get().asFile.apply { mkdirs() }\n" +
		"others.forEach { current ->\n    ImageIO.write(shipped, \"png\", File(out, current.name))\n}"
	c := writer()
	c.ComputedReads = map[string][]string{":feature-x": {"out, current.name"}}
	if got := Select(appended([2]string{moduleFile, text}), c, []string{leafChange}, nil); got.Full || slices.Contains(got.Modules, ":app") {
		t.Fatalf("control: %+v", got)
	}
	for _, read := range []string{
		`rootProject.file("feature-x/build/out/diffs/a.png")`,
		`rootProject.file("feature-x/build")`,
		`file("../feature-x/build/out")`,
		`project(":feature-x").layout.buildDirectory.dir("out/diffs")`,
	} {
		reader := [2]string{"app/build.gradle.kts", "tasks.withType<Test>().configureEach { inputs.files(" + read + ") }"}
		got := Select(appended([2]string{moduleFile, text}, reader), c, []string{leafChange}, nil)
		if !got.Full && !slices.Contains(got.Modules, ":app") {
			t.Errorf("%s: the module that reads the written file is left out: %+v", read, got)
		}
	}
	// So does one whose reads are declared.
	declared := c
	declared.Reads = map[string][]string{":app": {"feature-x/build/out/"}}
	if got := Select(appended([2]string{moduleFile, text}), declared, []string{leafChange}, nil); got.Full || !slices.Contains(got.Modules, ":app") {
		t.Errorf("the module that declares a read of the written file is left out: %+v", got)
	}
}

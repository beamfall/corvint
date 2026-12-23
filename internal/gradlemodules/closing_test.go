// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"slices"
	"strings"
	"testing"
)

// rootWith returns the selection of a :core change with text added to the root
// build file, more to the settings, and every name in either vouched for.
func rootWith(t *testing.T, text, more string) Selection {
	t.Helper()
	c := config()
	for _, name := range usedName.FindAllString(text+more, -1) {
		if !slices.Contains(c.KnownNames, name) {
			c.KnownNames = append(c.KnownNames, name)
		}
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	return Select(appended([2]string{rootFileName, text}, [2]string{settingsFile, more}), c, []string{builtOther}, nil)
}

// GMS-V0-024: a value this reader cannot place starts a path wherever it is in
// a string. Text before it that is no directory changes nothing.
func TestGMSV0024PathAfterOtherTextInAString(t *testing.T) {
	uses := []string{
		`tasks.withType<Test>().configureEach { environment("CFLAGS", %s) }`,
		`tasks.withType<Test>().configureEach { systemProperty("cfg", %s) }`,
		`tasks.withType<Test>().configureEach { jvmArgs(%s) }`,
		`tasks.register<Exec>("gen") { commandLine("cc", %s) }`,
		`android { defaultConfig { externalNativeBuild { cmake { cppFlags(%s) } } } }`,
	}
	for _, before := range []string{"", "-I", "-L", "-F", "@", "|", "!", "=", "-Dx=", "a,", "a:", "a;", "a b", "lib-", "-Iinclude/", "/", "//", "data/", "a/$q/", "$projectDir/", "${layout.buildDirectory.get()}/", "--from=a:", "file://", "$q", "$q-", "${q}"} {
		for _, text := range []string{`"` + before + `$p/core/src"`, `"` + before + `${p}/core/src"`, `"` + before + `${p.trim()}/core/src"`, `"` + before + `%s/core/src".format(p)`, `"` + before + `" + p + "/core/src"`, `"` + before + `$p" + "/core/src"`} {
			for _, use := range uses {
				build := strings.ReplaceAll(use, "%s", text)
				if got := selectWith(t, "val q = p\n"+build, "", builtOther); loses(got) {
					t.Errorf("modules %q leave out the read of %s in %s", got.Modules, builtOther, build)
				}
			}
		}
	}
	for _, text := range []string{`"$p${'/'}core/src"`, `"-I%-5s/core/src".format(p)`, `"-I%1${'$'}s/core/src".format(p)`, `"$p${"/"}core/src"`, `"$p${"/core"}/src"`, `"-javaagent:$p/core/a.jar"`, `"-I$rootDir/core/include"`,
		`p.replace(Regex("app")) { other }`, `p.replace(Regex("app")) { m -> other }`} {
		if got := selectWith(t, "val b = "+text+"\ntasks.withType<Test>().configureEach { systemProperty(\"d\", b) }", "", builtOther); loses(got) {
			t.Errorf("modules %q leave out the read of %s in %s", got.Modules, builtOther, text)
		}
	}
	// A URL, a message and a dollar sign that is text name no path here.
	for _, text := range []string{`"see https://$p/core/a.txt"`, `"https://host/$p/core"`, `"\$p/core/a"`} {
		if got := selectWith(t, "val b = "+text+"\ntasks.withType<Test>().configureEach { systemProperty(\"d\", b) }", "", leafChange); got.Full {
			t.Errorf("Full for %s: %s", text, got.Reason)
		}
	}
	if got := selectWith(t, `println("-I$p/core")`, "", leafChange); got.Full {
		t.Errorf("Full for a message: %s", got.Reason)
	}
}

// GMS-V0-004, GMS-V0-024: every name of the root or the settings directory is
// that directory, and a member of the objects that lead to it is refused
// unless this reader knows it.
func TestGMSV0024EveryNameOfTheRootDirectory(t *testing.T) {
	directories := []string{
		"rootDir", "project.rootDir", "getRootDir()", "rootProject.projectDir", "rootProject.layout.projectDirectory", "rootProject\n    .layout\n    .projectDirectory",
		"layout.settingsDirectory", "layout.getSettingsDirectory()", "project.layout.settingsDirectory", "layout.rootDirectory", "layout.someDirectory",
		"getLayout().settingsDirectory", "layout.let { it.settingsDirectory }", "with(layout) { settingsDirectory }", "layout",
		"isolated.rootProject.projectDirectory", "project.isolated.rootProject.projectDirectory", "getIsolated().rootProject.projectDirectory",
		"gradle.rootProject.projectDir", "gradle.rootProject.layout.projectDirectory", "project.gradle.rootProject.projectDir", "getGradle().rootProject.projectDir",
		"gradle.startParameter.currentDir", `System.getProperty("user.dir")`, `providers.systemProperty("user.dir").get()`,
		"projectDir.parentFile", "projectDir.getParentFile()", "projectDir.toPath().parent", "layout.projectDirectory.asFile.parentFile", "gradle.startParameter.projectDir", "gradle.settings.rootDir", "gradle.someMember", "gradle",
		`property("rootDir")`, `findProperty("rootDir")`, `properties["rootDir"]`, `project.property("rootProject")`,
	}
	for _, directory := range directories {
		for _, member := range []string{"", ".asFile", ".asFile.absolutePath", ".asFile.path", ".toString()"} {
			for _, use := range []string{`systemProperty("repo", %s)`, `environment("REPO", %s)`, `workingDir = %s`, `inputs.dir(%s)`, `jvmArgs("-Drepo=${%s}")`} {
				build := "tasks.withType<Test>().configureEach { " + strings.ReplaceAll(use, "%s", directory+member) + " }"
				if got := selectWith(t, build, "", builtOther); loses(got) {
					t.Errorf("modules %q leave out the read of the root directory in %s", got.Modules, build)
				}
			}
		}
	}
	// A member read under the root is Full too, and no entry removes it.
	const below = `val f = layout.settingsDirectory.dir("core/src")` + "\ntasks.withType<Test>().configureEach { inputs.dir(f) }"
	for _, entry := range []string{"", `layout.settingsDirectory.dir("core/src")`} {
		if got := selectWith(t, below, entry, builtOther); loses(got) {
			t.Errorf("entry %q: modules %q", entry, got.Modules)
		}
	}
	// The members that name no other directory narrow.
	for _, text := range []string{
		`val f = layout.projectDirectory.file("data/a.txt")`, `val f = layout.buildDirectory.dir("data")`, `val f = "${layout.projectDirectory}"`,
		`if (gradle.startParameter.taskNames.any { it == "a" }) { println("a") }`, `if (gradle.startParameter.isOffline) { println("a") }`,
		`val v = gradle.gradleVersion`, `gradle.taskGraph.whenReady { if (allTasks.any { it.name == "a" }) { println("a") } }`, `logger.lifecycle("a")`, `val f = rootProject.layout.projectDirectory.file("docs/a.txt")`,
	} {
		if got := selectWith(t, text, "", leafChange); got.Full {
			t.Errorf("Full for %s: %s", text, got.Reason)
		}
	}
	// What the root build file hands on under a name must be a path below the
	// directory, however the directory is named.
	for _, directory := range []string{"layout.projectDirectory", "layout.projectDirectory.asFile", "projectDir", "rootDir", "rootProject.projectDir"} {
		for _, given := range []string{
			"val top = %s\nsubprojects { tasks.withType<Test>().configureEach { systemProperty(\"a\", top) } }", `extra["top"] = %s`, `extra.set("top", %s)`,
			"val top = %s\nval up = top.parentFile\nsubprojects { tasks.withType<Test>().configureEach { systemProperty(\"a\", up) } }",
		} {
			for _, member := range []string{
				"", ".asFile", ".path", `.resolve("core/src")`, `.resolve(".")`, `.resolve("")`, `.resolve("..")`, `.resolve(top)`, `.resolve("docs").parentFile`, `.resolve("docs")!!.parentFile`,
				`.resolve("docs").let { f -> f.parentFile }`, `.resolve("docs").run { parentFile }`, ".resolve(\"docs\")\n    .parentFile", `.dir("docs").dir("../core")`,
			} {
				if text := strings.ReplaceAll(given, "%s", directory+member); loses(rootWith(t, text, "")) {
					t.Errorf("a module that takes the root directory is left out in %s", text)
				}
			}
		}
	}
	for _, below := range []string{`layout.projectDirectory.file("docs/a.txt")`, `layout.projectDirectory.asFile.resolve("docs/a.txt")`, `projectDir.resolve("docs/a.txt")`, `rootDir.resolve("docs/a.txt")`} {
		for _, given := range []string{"val top = %s\nsubprojects { tasks.withType<Test>().configureEach { systemProperty(\"a\", top) } }", `extra["top"] = %s`} {
			if got := rootWith(t, strings.ReplaceAll(given, "%s", below), ""); got.Full {
				t.Errorf("Full for %s given to other projects: %s", below, got.Reason)
			}
		}
	}
	// The root build file and the settings hand the directory on.
	for _, tc := range []struct {
		name, root, settings string
		full                 bool
	}{
		{"block", `subprojects { tasks.withType<Test>().configureEach { systemProperty("repo", rootDir.path) } }`, "", true},
		{"block through a name", "val top = projectDir\nsubprojects { tasks.withType<Test>().configureEach { systemProperty(\"repo\", top.path) } }", "", true},
		{"block with the settings directory", `subprojects { tasks.withType<Test>().configureEach { workingDir = layout.settingsDirectory.asFile } }`, "", true},
		{"extra property", `extra["top"] = rootDir`, "", true},
		{"settings property", "", `gradle.extra["top"] = rootDir`, true},
		{"root task", `tasks.register<Exec>("scan") { workingDir = rootDir; commandLine("true") }`, "", false},
		{"other settings property", "", `gradle.extra["flag"] = "a"`, false},
	} {
		if got := rootWith(t, tc.root, tc.settings); got.Full != tc.full {
			t.Errorf("%s: Full = %v, want %v: %s", tc.name, got.Full, tc.full, got.Reason)
		}
	}
}

// GMS-V0-025: a call of the root build file that reaches the other projects is
// a block that configures them, whatever names are vouched for.
func TestGMSV0025RootCallThatReachesOtherProjects(t *testing.T) {
	const drift = "tasks.register<Exec>(\"drift\") {\n dependsOn(\":core:assemble\")\n commandLine(\"python3\", \"x.py\", \"core/build/outputs/a.bin\")\n}\n"
	if got := rootWith(t, drift, ""); got.Full {
		t.Fatalf("control: %s", got.Reason)
	}
	for _, body := range []string{`dependsOn(":drift")`, `dependsOn(rootProject.tasks.named("drift"))`} {
		tests := "tasks.withType<Test>().configureEach { " + body + " }"
		for _, call := range []string{
			"subprojects { %s }", "allprojects { %s }", "gradle.beforeProject { %s }", "gradle.afterProject { %s }", "gradle.beforeProject(Action { %s })", "gradle.lifecycle.beforeProject { %s }",
			"gradle.lifecycle.afterProject { %s }", "gradle.projectsEvaluated { %s }", "gradle.projectsLoaded { %s }", "gradle.allprojects { %s }", "gradle.rootProject { %s }",
			"gradle.run { beforeProject { %s } }", "gradle.afterEveryProject { %s }", "gradle.addListener(l { %s })", "val g = gradle\ng.beforeProject { %s }", "project.gradle.beforeProject { %s }",
			"getAllprojects().forEach { it.run { %s } }", "childProjects.values.forEach { it.run { %s } }",
		} {
			if got := rootWith(t, drift+strings.ReplaceAll(call, "%s", tests), ""); loses(got) {
				t.Errorf("modules %q for %s", got.Modules, strings.ReplaceAll(call, "%s", tests))
			}
		}
	}
	for _, text := range []string{
		`getTasksByName("testDebugUnitTest", true).forEach { it.dependsOn("drift") }`, `getTasksByName("test", deep).forEach { it.dependsOn("drift") }`,
		`tasks.getByPath(":feature-x:test").dependsOn("drift")`, `tasks.findByPath(":feature-x:test")!!.dependsOn("drift")`,
		`gradle.taskGraph.whenReady { allTasks.filterIsInstance<Test>().forEach { it.systemProperty("r", rootDir.path) } }`, `gradle.taskGraph.beforeTask { println(this) }`,
		`project.getAllTasks(true).values.forEach { all -> all.forEach { it.dependsOn("drift") } }`,
	} {
		if got := rootWith(t, drift+text, ""); loses(got) {
			t.Errorf("modules %q for %s", got.Modules, text)
		}
	}
	for _, hook := range []string{"gradle.afterProject", "gradle.beforeProject", "gradle.lifecycle.beforeProject", "gradle.projectsEvaluated"} {
		text := hook + ` { tasks.withType<Test>().configureEach { dependsOn(":core:assemble") } }`
		if got := rootWith(t, text, ""); loses(got) {
			t.Errorf("modules %q for %s", got.Modules, text)
		}
		if got := rootWith(t, "", text); loses(got) {
			t.Errorf("modules %q for %s in the settings", got.Modules, text)
		}
		if got := selectWith(t, text, "", builtOther); loses(got) {
			t.Errorf("modules %q for %s in a module", got.Modules, text)
		}
	}
	if got := rootWith(t, drift+`getTasksByName("lint", false).forEach { it.dependsOn("drift") }`, ""); got.Full {
		t.Errorf("Full for the root's own tasks: %s", got.Reason)
	}
}

// GMS-V0-025: an entry for a path promises nothing about the module whose build
// directory the path starts in.
func TestGMSV0025VouchedPathBelowABuildDirectory(t *testing.T) {
	const use = "\ntasks.withType<Test>().configureEach { inputs.dir(b) }"
	// Every entry advised is taken, until none is.
	for _, read := range []string{
		`"core/build/$p/out"`, `"core/build/${p.trim()}"`, `"core/build/" + p`, `"core/build/" + p + "/out"`, `"core/build/%s/out".format(p)`, `"core/" + p + "/build"`, `"$p/build/out"`, `p`,
		`"core/build/$p".trim()`, `File("core/build/$p").path`, `if (q) "core/build/$p" else "data"`, `"core/build/debug".let { it }`,
	} {
		for _, reader := range []string{
			`tasks.withType<Test>().configureEach { inputs.dir(rootProject.file(%s)) }`, "val b = rootProject.file(%s)" + use, "val n = %s\nval b = rootProject.file(n)" + use,
			"val b = rootProject.layout.projectDirectory.dir(%s)" + use, "val b = file(\"../\" + %s)" + use, `val b = rootProject.fileTree(%s)` + use,
		} {
			text := strings.ReplaceAll(reader, "%s", read)
			c := config()
			for _, name := range usedName.FindAllString(text, -1) {
				if !slices.Contains(c.KnownNames, name) {
					c.KnownNames = append(c.KnownNames, name)
				}
			}
			var got Selection
			taken := []string{}
			for range 6 {
				got = Select(appended([2]string{moduleFile, text}), c, []string{builtOther}, nil)
				var entries []string
				if c, entries = withAdvice(t, c, got.Reason); len(entries) == 0 {
					break
				}
				taken = append(taken, entries...)
			}
			if loses(got) && strings.Contains(read, "build") {
				t.Errorf("modules %q leave out the reader in %s with %q", got.Modules, text, taken)
			}
		}
	}
	for _, tc := range []struct{ text, entry string }{
		{`val b = rootProject.file("core/build/debug/out")`, ""},
		{`val b = rootProject.file("core/build/$p/out")`, `"core/build/$p/out"`},
		{`val b = rootProject.file("core/build/${p}/out")`, `"core/build/${p}/out"`},
		{`val b = rootProject.file("core/$p/out")`, `"core/$p/out"`},
		{`val b = rootProject.file("$p/build/out")`, `"$p/build/out"`},
		{"val n = \"core/build/debug\"\nval b = rootProject.file(n)", "n"},
		{`val b = rootProject.layout.projectDirectory.dir("core/build/$p/out")`, `"core/build/$p/out"`},
	} {
		got := selectWith(t, tc.text+use, tc.entry, builtOther)
		if loses(got) {
			t.Errorf("modules %q leave out the reader in %s", got.Modules, tc.text)
		}
		if tc.entry != "" && got.Full {
			t.Errorf("Full for the vouched %s: %s", tc.text, got.Reason)
		}
	}
	// A path in no module narrows with its entry.
	if got := selectWith(t, `val b = rootProject.file("data/$p/out")`+use, `"data/$p/out"`, builtOther); got.Full || slices.Contains(got.Modules, ":feature-x") {
		t.Errorf("a vouched path outside every module: %+v", got)
	}
}

// GMS-V0-020: a value given to a var later, or returned by a function, is the
// value of the entry that names it.
func TestGMSV0020DirectoryGivenLater(t *testing.T) {
	for _, text := range []string{
		"var ui: File? = null\nui = rootDir\nincludeBuild(ui!!)",
		"var ui: File? = null\nif (given) { ui = file(\"core/plugins\") }\nincludeBuild(ui!!)",
		"fun find() = rootDir\nval ui = find()\nincludeBuild(ui)",
		"fun find(): File {\n    return rootDir\n}\nval ui = find()\nincludeBuild(ui)",
	} {
		if got := settingsWith(t, text, []string{"ui", "ui!!", "find()"}, "core/plugins/src/P.kt"); !got.Full {
			t.Errorf("modules %q for %s", got.Modules, text)
		}
	}
}

// GMS-V0-024: a printer the block brings writes to its file, and a description
// that the build asks for again is a value.
func TestGMSV0024MessageThatIsKept(t *testing.T) {
	for _, text := range []string{
		`file("x").printWriter().run { println("$p/core/src/a.txt") }`, `file("x").printWriter().apply { println("$p/core/src/a.txt") }`,
		`with(file("x").printWriter()) { println("$p/core/src/a.txt") }`, `file("x").printWriter().run { if (q) { print("$p/core/src/a.txt") } }`,
		"tasks.register(\"t\") { description = \"$p/core\" }\nval b = tasks[\"t\"].getDescription()",
		"tasks.register(\"t\") { description = \"$p/core\" }\nval b = tasks[\"t\"].property(\"description\")",
	} {
		if got := selectWith(t, text, "", builtOther); !got.Full {
			t.Errorf("modules %q for %s", got.Modules, text)
		}
	}
}

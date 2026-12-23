// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"slices"
	"testing"
)

// planWith returns the selection of a :core change with text added to the root
// build file, the settings and a module's build file. Every name in them is
// vouched for, and then every entry that a refusal advises, so what is Full
// here is Full with any declaration a reader could reach by the advice.
func planWith(t *testing.T, root, settings, module string) Selection {
	t.Helper()
	c := config()
	for _, name := range usedName.FindAllString(root+" "+settings+" "+module, -1) {
		if !slices.Contains(c.KnownNames, name) {
			c.KnownNames = append(c.KnownNames, name)
		}
	}
	files := appended([2]string{rootFileName, root}, [2]string{settingsFile, settings}, [2]string{moduleFile, module})
	for range 8 {
		got := Select(files, c, []string{builtOther}, nil)
		next, entries := withAdvice(t, c, got.Reason)
		if !got.Full || len(entries) == 0 {
			return got
		}
		c = next
	}
	return Select(files, c, []string{builtOther}, nil)
}

// tests passes value to the tests of a project.
func tests(value string) string {
	return `tasks.withType<Test>().configureEach { systemProperty("repo", ` + value + `) }`
}

// GMS-V0-025: a path with .. in a block that configures other projects is read
// from each project's own directory, so it selects Full.
func TestGMSV0025StepUpInABlockForOtherProjects(t *testing.T) {
	uses := []string{
		`tasks.withType<Test>().configureEach { inputs.dir("../core/src") }`,
		`tasks.withType<Test>().configureEach { inputs.dir(file("../core/src")) }`,
		tests(`file("../core/src")`), tests(`project.file("../core/src")`), tests(`"../core/src"`), tests(`"-I../core/src"`), tests(`"..\\core"`),
		tests(`layout.projectDirectory.dir("../core/src")`), tests(`file(up)`),
		`tasks.withType<Test>().configureEach { workingDir = file("..") }`,
		`tasks.withType<Test>().configureEach { workingDir = file("../core") }`,
		`sourceSets { test { resources.srcDir("../core/src") } }`,
	}
	for _, block := range []string{"subprojects", "allprojects", "configure(subprojects)", "gradle.beforeProject", "gradle.afterProject", "gradle.lifecycle.beforeProject"} {
		for _, use := range uses {
			text := "val up = \"../core/src\"\n" + block + " {\n    " + use + "\n}"
			if got := planWith(t, text, "", ""); !got.Full {
				t.Errorf("modules %q narrowed in the root build file for %s", got.Modules, text)
			}
			if got := planWith(t, "", text, ""); !got.Full {
				t.Errorf("modules %q narrowed in the settings for %s", got.Modules, text)
			}
		}
	}
	for _, text := range []string{
		`subprojects { tasks.withType<Test>().configureEach { doLast { println("wait...") } } }`,
		`tasks.register<Exec>("drift") { workingDir = file("../beside"); commandLine("true") }`,
	} {
		if got := planWith(t, text, "", ""); got.Full {
			t.Errorf("Full for %s: %s", text, got.Reason)
		}
	}
}

// GMS-V0-024: the root build file and the settings give no other project the
// root directory, under any name a module may not use and by any store.
func TestGMSV0024RootDirectoryHandedOnByTheRootFile(t *testing.T) {
	for _, value := range []string{`System.getProperty("user.dir")`, `System.getenv("PWD")`, `property("rootDir")!!`, `findProperty("projectDir")!!`, `parent!!.projectDir`, `rootProject.getProjectDir()`, `file("x").run { parent }`, `projectDir.getParent()`} {
		if got := planWith(t, "subprojects { "+tests(value)+" }", "", ""); !got.Full {
			t.Errorf("modules %q narrowed for a block with %s", got.Modules, value)
		}
		if got := planWith(t, `extra["top"] = `+value, "", tests(`rootProject.extra["top"]!!`)); !got.Full {
			t.Errorf("modules %q narrowed for a stored %s", got.Modules, value)
		}
		if got := planWith(t, "val top = "+value+"\nsubprojects { "+tests("top")+" }", "", ""); !got.Full {
			t.Errorf("modules %q narrowed for a value %s", got.Modules, value)
		}
	}
	for root, module := range map[string]string{
		`extra["top"] = rootDir`:      `rootProject.extra["top"]!!`,
		`extra.set("top", rootDir)`:   `rootProject.extra["top"]!!`,
		`val top by extra(rootDir)`:   `rootProject.extra["top"]!!`,
		`setProperty("top", rootDir)`: `rootProject.property("top")!!`,
		`extra["top"] = project`:      `(rootProject.extra["top"] as Project).projectDir`,
		`extra["top"] = this`:         `(rootProject.extra["top"] as Project).projectDir`,
		"var top: Any? = null\nallprojects { top = top ?: this }\nextra[\"top\"] = top": `(rootProject.extra["top"] as Project).projectDir`,
		`extra["top"] = rootProject`:                                  `(rootProject.extra["top"] as Project).projectDir`,
		`extra["top"] = project.let { it }`:                           `(rootProject.extra["top"] as Project).projectDir`,
		`extensions.extraProperties["top"] = rootDir`:                 `rootProject.extra["top"]!!`,
		`extensions.add("top", rootDir)`:                              `rootProject.property("top")!!`,
		`project.extensions.add("top", projectDir)`:                   `rootProject.property("top")!!`,
		`description = rootDir.path`:                                  `rootProject.description!!`,
		`project.description = projectDir.path`:                       `rootProject.description!!`,
		`setDescription(rootDir.path)`:                                `rootProject.description!!`,
		`version = projectDir`:                                        `rootProject.version`,
		`group = rootDir`:                                             `rootProject.group`,
		`System.setProperty("top", rootDir.path)`:                     `System.getProperty("top")`,
		`System.getProperties()["top"] = rootDir.path`:                `System.getProperty("top")`,
		"object Top { var dir = \"\" }\nTop.dir = rootDir.path":       `rootProject.name`,
		"val store = mutableListOf<Any>()\nstore.add(rootDir)":        `rootProject.name`,
		`listOf(rootDir).forEach { extra["top"] = it }`:               `rootProject.extra["top"]!!`,
		"val x = \"core/..\"\nextra[\"top\"] = projectDir.resolve(x)": `rootProject.extra["top"]!!`,
		`extra["top"] = file("docs/../..")`:                           `rootProject.extra["top"]!!`,
		`extra["top"] = file("docs").run { parent }`:                  `rootProject.extra["top"]!!`,
		`extra["top"] = file("docs").parentFile`:                      `rootProject.extra["top"]!!`,
	} {
		if got := planWith(t, root, "", tests(module)); !got.Full {
			t.Errorf("modules %q narrowed for the root build file's %s", got.Modules, root)
		}
	}
	for _, settings := range []string{
		`gradle.extra["top"] = System.getProperty("user.dir")`, `gradle.extra["top"] = System.getenv("PWD")`, `gradle.extra["top"] = rootDir`,
		"val x = \"core/..\"\ngradle.extra[\"top\"] = rootDir.resolve(x)", `gradle.extra["top"] = settings`, `gradle.extra["top"] = file("docs").run { parent }`,
		`gradle.extensions.add("top", rootDir)`, `System.setProperty("top", rootDir.path)`,
	} {
		if got := planWith(t, "", settings, tests(`gradle.extra["top"]!!`)); !got.Full {
			t.Errorf("modules %q narrowed for the settings' %s", got.Modules, settings)
		}
	}
	// What names no root directory, or only a path below it, still narrows.
	for _, root := range []string{
		`extra["top"] = projectDir.resolve("docs/a.txt")`, "val top = rootDir.resolve(\"docs/a.txt\")\nsubprojects { " + tests("top") + " }",
		`version = "1.0"`, `group = "a.b"`, `description = "The app"`, `extra["flag"] = "a..b"`,
		`tasks.register<Exec>("scan") { description = "Scans"; workingDir = rootDir; commandLine("true") }`,
		`tasks.register("dirs") { doLast { temporaryDir.parentFile.mkdirs() } }`,
		"val core = file(\"docs\")\nsubprojects { tasks.withType<Test>().configureEach { doFirst { val test = this as Test; test.maxHeapSize = core.name } } }",
	} {
		if got := planWith(t, root, `gradle.extra["flag"] = "a"`, ""); got.Full {
			t.Errorf("Full for %s: %s", root, got.Reason)
		}
	}
}

// GMS-V0-024: a module reaches the root directory by no member of rootProject
// that this reader does not list, and by no step to a parent.
func TestGMSV0024ParentAndRootProjectMembers(t *testing.T) {
	for _, module := range []string{
		"val p = parent\n" + tests(`p!!.projectDir`), tests(`checkNotNull(parent).projectDir`), tests(`(parent as Project).projectDir`),
		tests(`projectDir.run { parent }`), tests(`projectDir.parentFile`), tests(`projectDir.run { parentFile }`), tests(`projectDir.getParent()`),
		tests(`projectDir.let(File::getParent)`), tests(`projectDir.let(java.io.File::getParentFile)`), tests(`projectDir.toPath().root`),
		tests(`rootProject.property("projectDir")!!`), tests(`rootProject.findProperty("projectDir")!!`), tests(`rootProject.properties["projectDir"]!!`),
		tests(`property("root" + "Dir")!!`), tests(`System.getenv("PWD")`), tests(`rootProject.projectDirectory`), tests(`rootProject.rootProject`),
		tests(`rootProject.run { path }`), "val io = project\n" + tests(`io.gradle.startParameter.currentDir`),
		`gradle.taskGraph.whenReady { allTasks.any { it.dependsOn("drift"); true } }`,
	} {
		if got := planWith(t, "", "", module); !got.Full {
			t.Errorf("modules %q narrowed for %s", got.Modules, module)
		}
	}
	if got := planWith(t, `extra["docs"] = projectDir.resolve("docs")`, "", tests(`(rootProject.extra["docs"] as File).run { parent }`)); !got.Full {
		t.Errorf("modules %q narrowed for the parent of a handed-on path", got.Modules)
	}
	for _, module := range []string{
		`publishing { pom { parent = "x" } }`, `val out = file("build/a/b.txt").also { it.parentFile.mkdirs() }`,
		tests(`rootProject.layout.projectDirectory.file("docs/a.txt")`), tests(`rootProject.name`), `val s = objects.property(String::class.java)`,
		`gradle.taskGraph.whenReady { if (allTasks.any { it.project == project && it.name == "a" }) logger.lifecycle("a") }`,
		"gradle.taskGraph.whenReady {\n    val helpers = setOf(\"a\")\n    val b = tasks.named(\"b\").get()\n    if (allTasks.any { t -> t.project == project && t.name in helpers && getDependencies(t).contains(b) }) logger.lifecycle(\"a\")\n}",
	} {
		if got := planWith(t, "", "", module); got.Full {
			t.Errorf("Full for %s: %s", module, got.Reason)
		}
	}
}

// GMS-V0-024: only the host and the path of an http or https URL are part of a
// web address. Other text after a scheme can hold a path.
func TestGMSV0024OnlyWebAddressesNameNoPath(t *testing.T) {
	const src = "val src = providers.gradleProperty(\"src\").get()\n"
	for _, text := range []string{
		"-Durl=https://x:$src/core/a", "https://x?f=$src/core/a", "https://x|$src/core/a", "https://x&$src/core/a", "https://x>$src/core/a",
		"https://x]$src/core/a", "https://x(@$src/core/a", "https://x@$src/core/a", "https://x;$src/core/a", "https://x,$src/core/a", "https://x $src/core/a",
		"https://x=$src/core/a", "https://x/a:$src/core/a", "https://x:80:$src/core/a", "https://x#$src/core/a",
		"unix://$src/core/a", "jdbc:sqlite://$src/core/a.db", "vfs://$src/core/a", "local-file://$src/core/a", "file://$src/core/a", "xhttps://$src/core/a",
	} {
		if got := selectWith(t, src+tests(`"`+text+`"`), "", builtOther); loses(got) {
			t.Errorf("modules %q leave out the read of %s in %s", got.Modules, builtOther, text)
		}
	}
	if got := selectWith(t, src+tests(`"https://x?f=" + src + "/core/a"`), "", builtOther); loses(got) {
		t.Errorf("modules %q leave out the read of %s in a joined URL", got.Modules, builtOther)
	}
	for _, text := range []string{"https://$src/core/a", "http://host:8080/$src/core", "-Durl=https://host/a/$src/core", "see https://$src/a"} {
		if got := selectWith(t, src+tests(`"`+text+`"`), "", leafChange); got.Full {
			t.Errorf("Full for %s: %s", text, got.Reason)
		}
	}
}

// GMS-V0-025: a project looked up by a name is refused where one file
// configures the others. In a module an entry may accept it, and each module
// then goes with the others.
func TestGMSV0025ProjectLookedUpByAName(t *testing.T) {
	for _, lookup := range []string{"::project", "project::project", ":: project", "::`project`"} {
		text := `listOf(":feature-x").map(` + lookup + `).forEach { it.run { tasks.withType<Test>().configureEach { dependsOn(":core:assemble") } } }`
		if got := planWith(t, text, "", ""); !got.Full {
			t.Errorf("modules %q narrowed for the root build file's %s", got.Modules, text)
		}
		if got := planWith(t, "", text, ""); !got.Full {
			t.Errorf("modules %q narrowed for the settings' %s", got.Modules, text)
		}
		module := tests(`listOf(":core").map(` + lookup + `).first().projectDir`)
		if got := planWith(t, "", "", module); loses(got) {
			t.Errorf("modules %q leave out the module that uses %s", got.Modules, module)
		}
	}
	if got := planWith(t, "", "", tests(`"a"`)); got.Full {
		t.Errorf("Full for a plain value: %s", got.Reason)
	}
}

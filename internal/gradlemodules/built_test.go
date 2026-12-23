// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const builtOther = "core/src/a.txt"

// selectWith plans a change to changed for a build whose :feature-x holds
// text, vouched for by entry. Every name in text is listed as known, so no
// refusal here can rest on a name.
func selectWith(t *testing.T, text, entry, changed string) Selection {
	t.Helper()
	c := config()
	if entry != "" {
		c.ComputedReads = map[string][]string{":feature-x": {entry}}
	}
	for _, name := range regexp.MustCompile(`[A-Za-z_]\w*`).FindAllString(text, -1) {
		if !slices.Contains(c.KnownNames, name) {
			c.KnownNames = append(c.KnownNames, name)
		}
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	return Select(appended([2]string{moduleFile, text}), c, []string{changed}, nil)
}

// loses reports whether the plan leaves out the module that reads the change.
func loses(got Selection) bool { return !got.Full && !slices.Contains(got.Modules, ":feature-x") }

// GMS-V0-020: a vouched value keeps the narrowing only when every use of it is
// one the reader knows. Each family has a use of the same shape that builds no
// path, which must still narrow.
func TestGMSV0020VouchedValueIsFollowedThroughEveryUse(t *testing.T) {
	const use = "\ntasks.withType<Test>().configureEach { systemProperty(\"d\", b) }"
	for name, tc := range map[string]struct {
		lost    []string
		control string
	}{
		"index": {[]string{
			`val m = mapOf("a" to file(p)); val b = m["a"]!!.resolveSibling("core/src/a.txt")`,
			`val m = mapOf("a" to file(p)); val b = m["a"]?.resolveSibling("core/src/a.txt")`,
			`val m = mapOf("a" to file(p)); val b = File(m["a"], "core/src/a.txt")`,
			`val m = mapOf("a" to file(p)); val b = "${m["a"]}/core/src/a.txt"`,
			`val b = mapOf("a" to file(p))["a"]!!.resolveSibling("core/src/a.txt")`,
			`val m = mapOf(Pair("a", file(p))); val b = m["a"]!!.resolveSibling("core/src/a.txt")`,
			`val b = listOf(file(p))[0].resolveSibling("core/src/a.txt")`,
			"val m = mutableMapOf<String, File>()\nm[\"a\"] = file(p)\nval b = m[\"a\"]!!.resolveSibling(\"core/src/a.txt\")",
			"val m = mutableMapOf<String, File>()\nm.put(\"a\", file(p))\nval b = m[\"a\"]!!.resolveSibling(\"core/src/a.txt\")",
			"val m = mutableMapOf<String, File>()\nm.put(\"a\", file(p))\nval b = m[\"a\"]!!.path + \"/core/src/a.txt\"",
		}, `val m = mapOf("a" to file(p)); val b = m["a"]!!.name`},
		"extra property": {[]string{
			"extra[\"x\"] = file(p)\nval b = (extra[\"x\"] as File).resolveSibling(\"core/src/a.txt\")",
			"extra.set(\"x\", file(p))\nval b = (extra[\"x\"] as File).resolveSibling(\"core/src/a.txt\")",
			"ext.set(\"x\", file(p))\nval b = (ext.get(\"x\") as File).resolveSibling(\"core/src/a.txt\")",
			"rootProject.extra[\"x\"] = file(p)\nval b = File(rootProject.extra[\"x\"] as File, \"core/src/a.txt\")",
			"extra[\"x\"] = file(p)\nval x: File by extra\nval b = x.resolveSibling(\"core/src/a.txt\")",
			"val x by extra(file(p))\nval b = x.resolveSibling(\"core/src/a.txt\")",
		}, "extra[\"x\"] = file(p).exists()\nval b = extra[\"x\"]"},
		"default argument": {[]string{
			"fun child(base: File = file(p)) = base.resolveSibling(\"core/src/a.txt\")\nval b = child()",
			"fun child(base: File = file(p)): File {\n    return base.resolveSibling(\"core/src/a.txt\")\n}\nval b = child()",
			"fun child(base: File = file(p)) = base.path + \"/core/src/a.txt\"\nval b = child()",
			"fun child(n: Int, base: File = file(p)) = base\nval b = File(child(1), \"core/src/a.txt\")",
		}, "fun child(base: File = file(p)) = base.exists()\nval b = child()"},
		"local function value": {[]string{
			"val g = { f: File -> f.resolveSibling(\"core/src/a.txt\") }\nval b = g(file(p))",
			"val g = { f: File -> f.resolveSibling(\"core/src/a.txt\") }\nval b = g.invoke(file(p))",
			"val g = { f: File -> f.path + \"/core/src/a.txt\" }\nval b = g(file(p))",
			"val g = fun(f: File) = f.resolveSibling(\"core/src/a.txt\")\nval b = g(file(p))",
			"val g = { f: File -> f.resolveSibling(\"core/src/a.txt\") }\nval d = file(p)\nval b = g(d)",
		}, "val g = { f: String -> f.length }\nval b = g(file(p).name)"},
		"child constructor": {[]string{
			`val b = File(p, "core/src/a.txt")`,
			`val b = java.io.File(p, "core/src/a.txt")`,
			`val b = File(p, "core/src/a.txt").readText()`,
			`val b = java.nio.file.Paths.get(p, "core/src/a.txt")`,
			`val b = java.nio.file.Path.of(p, "core/src/a.txt")`,
		}, `val b = File(p).exists()`},
		"block parameters": {[]string{
			`val b = listOf(file(p) to "core/src/a.txt").map { (d, n) -> d.resolveSibling(n) }`,
			`val b = listOf(file(p) to "core/src/a.txt").map { (d, n) -> "$d/$n" }`,
			`val b = file(p).let { d: File? -> "$d/core/src/a.txt" }`,
			`val b = mapOf("a" to file(p)).map { (_, d) -> "$d/core/src/a.txt" }`,
			`val b = listOf(mapOf("a" to file(p))).map { d: Map<String, File> -> "${d["a"]}/core/src/a.txt" }`,
			`val (d, n) = listOf(file(p), 1); val b = "$d/core/src/a.txt"`,
		}, `val b = listOf(file(p)).map { d: File -> d.name }`},
		"file collection": {[]string{
			`val c = objects.fileCollection().from(file(p)); val b = "${c.singleFile}/core/src/a.txt"`,
			`val b = "${objects.fileCollection().from(file(p)).singleFile}/core/src/a.txt"`,
			`val b = objects.fileCollection().let { it.from(file(p)) }.singleFile.path + "/core/src/a.txt"`,
			"val c = objects.fileCollection()\nc.from(file(p))\nval b = \"${c.singleFile}/core/src/a.txt\"",
		}, "val c = objects.fileCollection()\nc.from(file(p))\nval b = c.isEmpty()"},
		"string in a template": {[]string{
			`val b = "${x}'s ${file(p)}/core/src/a.txt"`,
			`val b = "${mapOf("k" to file(p))["k"]!!}/core/src/a.txt"`,
			`val b = """${file(p)}/core/src/a.txt"""`,
			`val b = """\${file(p)}/core/src/a.txt"""`,
			"val d = file(p)\nval b = \"it's ${d}/core/src/a.txt\"",
			"val d = file(p)\nval b = \"${x}'s ${d}/core/src/a.txt\"",
			"val d = file(p)\nval b = \"${x}'s $d/core/src/a.txt\"",
		}, "val d = file(p)\nval b = \"it's d in ${d.name}\""},
	} {
		t.Run(name, func(t *testing.T) {
			for _, text := range tc.lost {
				for _, entry := range []string{"file(p)", "p"} {
					if name == "child constructor" && entry != "p" {
						continue
					}
					got := selectWith(t, text+use, entry, builtOther)
					if loses(got) {
						t.Errorf("modules %q: the entry %q hides a read of %s in\n%s", got.Modules, entry, builtOther, text)
					}
				}
			}
			if got := selectWith(t, tc.control+use, "p", leafChange); got.Full {
				t.Errorf("Full for\n%s\n%s", tc.control, got.Reason)
			}
		})
	}
	if got := selectWith(t, `val b = File(p, "data/a.txt")`+use, `File(p, "data/a.txt")`, leafChange); got.Full {
		t.Errorf("an entry for the whole call does not vouch for it: %s", got.Reason)
	}
}

// GMS-V0-020: a refusal names the place where the value is no longer followed.
func TestGMSV0020RefusalNamesTheUseThatIsNotFollowed(t *testing.T) {
	got := selectWith(t, "val m = file(p)\nval b = helper(m)", "p", leafChange)
	if want := `val b = helper(m)`; !got.Full || !strings.Contains(got.Reason, want) {
		t.Errorf("Full = %v, reason %q; want one that names %q", got.Full, got.Reason, want)
	}
	// The settings file and the root build file say it as a module's does.
	for _, name := range []string{"settings.gradle.kts", "build.gradle.kts"} {
		c := config()
		c.KnownNames = append(c.KnownNames, "helper")
		c.ComputedSettings = []string{"p"}
		c.ComputedReads = map[string][]string{":": {"p"}}
		got := Select(appended([2]string{name, "val m = file(p)\nval b = helper(m)"}), c, []string{leafChange}, nil)
		if want := `(its value is not followed in "val b = helper(m)")`; !got.Full || !strings.Contains(got.Reason, want) {
			t.Errorf("%s: Full = %v, reason %q; want one that names %q", name, got.Full, got.Reason, want)
		}
	}
}

// GMS-V0-020: every way to bind a vouched path, crossed with every way to
// carry it on and every way to use it. The expected answer comes from the use
// alone: one that builds a path reads core/src/a.txt, and one that only asks
// about the file reads nothing more.
func TestGMSV0020GeneratedUsesOfAVouchedPath(t *testing.T) {
	type form struct{ name, before, value string }
	bindings := []form{
		{"direct", "", "file(p)"},
		{"value", "val b0 = file(p)", "b0"},
		{"typed value", "val b0: File = file(p)", "b0"},
		{"lazy value", "val b0 by lazy { file(p) }", "b0"},
		{"late value", "lateinit var b0: File\nb0 = file(p)", "b0"},
		{"value of a value", "val a0 = file(p)\nval b0 = a0", "b0"},
		{"map", `val b0 = mapOf("a" to file(p))`, `b0["a"]!!`},
		{"map entry", "val b0 = mutableMapOf<String, File>()\nb0[\"a\"] = file(p)", `b0["a"]!!`},
		{"map put", "val b0 = mutableMapOf<String, File>()\nb0.put(\"a\", file(p))", `b0["a"]!!`},
		{"list", "val b0 = listOf(file(p))", "b0[0]"},
		{"list first", "val b0 = listOf(file(p))", "b0.first()"},
		{"list add", "val b0 = mutableListOf<File>()\nb0.add(file(p))", "b0[0]"},
		{"list plus", "val b0 = mutableListOf<File>()\nb0 += file(p)", "b0[0]"},
		{"pair", `val b0 = Pair("a", file(p))`, "b0.second"},
		{"destructuring", "val (a0, b0) = listOf(file(p), file(p))", "b0"},
		{"extra", `extra["b0"] = file(p)`, `(extra["b0"] as File)`},
		{"extra set", `extra.set("b0", file(p))`, `(extra["b0"] as File)`},
		{"extra delegate", "val b0 by extra(file(p))", "b0"},
		{"function", "fun b0(): File = file(p)", "b0()"},
		{"function body", "fun b0(): File {\n    return file(p)\n}", "b0()"},
		{"parameter default", "fun b0(f: File = file(p)) = f", "b0()"},
		{"parameter", "fun b0(f: File) = f", "b0(file(p))"},
		{"named argument", "fun b0(f: File) = f", "b0(f = file(p))"},
		{"function value", "val b0 = { f: File -> f }", "b0(file(p))"},
		{"function value without parameters", "val b0 = { file(p) }", "b0()"},
		{"getter", "val b0: File get() = file(p)", "b0"},
		{"object member", "object O0 {\n    val b0 = file(p)\n}", "O0.b0"},
		{"extension", "fun File.b0() = this", "file(p).b0()"},
		{"condition", "val b0 = if (others.isEmpty()) file(p) else null", "b0!!"},
		{"when", "val b0 = when {\n    others.isEmpty() -> file(p)\n    else -> null\n}", "b0!!"},
		{"try", "val b0 = try { file(p) } finally { }", "b0"},
		{"elvis", "val b0 = null ?: file(p)", "b0"},
		{"group", "", "(file(p))"},
		{"let", "val b0 = file(p).let { it }", "b0"},
		{"run", "val b0 = run { file(p) }", "b0"},
		{"backticks", "val `b0` = file(p)", "b0"},
	}
	carriers := []form{
		{"as it is", "", "%s"},
		{"not null", "", "%s!!"},
		{"cast", "", "(%s as File)"},
		{"absolute", "", "%s.absoluteFile"},
		{"index", "", "listOf(%s)[0]"},
		{"map index", "", `mapOf("k" to %s)["k"]!!`},
		{"let", "", "%s.let { it }"},
		{"also", "", "%s.also { println(it) }"},
		{"map", "", "listOf(%s).map { it }.first()"},
		{"another name", "val c0 = %s", "c0"},
		{"extra", `extra["c0"] = %s`, `(extra["c0"] as File)`},
		{"function value", "val c0 = { f: File -> f }", "c0(%s)"},
	}
	builders := []string{
		`%s.resolveSibling("core/src/a.txt")`,
		`%s.resolve("core/src/a.txt")`,
		`%s.parentFile.resolve("core/src/a.txt")`,
		`%s.toPath().resolveSibling("core/src/a.txt")`,
		`File(%s, "core/src/a.txt")`,
		`File(%s.path, "core/src/a.txt")`,
		`%s.path + "/core/src/a.txt"`,
		`"${%s}/core/src/a.txt"`,
		`"${%s.path}/core/src/a.txt"`,
		`listOf(%s.path, "core/src/a.txt").joinToString("/")`,
		`%s.path.plus("/core/src/a.txt")`,
		`java.nio.file.Paths.get(%s.path, "core/src/a.txt")`,
		`%s.run { resolveSibling("core/src/a.txt") }`,
		`%s.path.replace("x", "core/src/a.txt")`,
		`"${%s.resolveSibling("core/src/a.txt")}"`,
		`"${listOf("a").map { %s.path }.first()}/core/src/a.txt"`,
		`%s.path.replace("x", "core")`,
		`%s.path.replaceFirst("x", "core")`,
		`%s.path.replaceAfterLast("/", "core")`,
		`%s.path.replaceBeforeLast(":", "core")`,
		`%s.path.replaceRange(0, 1, "core")`,
		`%s.path.replace("-", "/")`,
		`%s.path.let { it.replace("x", "core") }`,
		`"core".prependIndent(%s.path + "/")`,
		`"x".replace("x", %s.path) + "/core"`,
		`%s.path.prependIndent("core/")`,
		`%s.path.padEnd(20, '/')`,
		`Regex("x").replace(%s.path, "core")`,
		`buildString { append(%s.path); append("/core") }`,
		`StringBuilder(%s.path).append("/core").toString()`,
		`String.join("/", %s.path, "core")`,
		`"${%s}/core"`,
		`"${%s.path}/core"`,
		`"-Dd=${%s.path}/core"`,
		`"${%s.path}${File.separator}core"`,
		`%s.path + "/core"`,
		`%s.path + "/" + "core"`,
		`%s.path + '/' + "core"`,
		`%s.path + File.separator + "core"`,
		`%s.path.plus("/core")`,
		`"%%s/core".format(%s.path)`,
		`listOf(%s.path, "core").joinToString("/")`,
		`listOf(%s.path, "core").joinToString(File.separator)`,
	}
	questions := []string{`%s.exists()`, `%s.readText()`, `%s.name`, `%s.path`}
	// These are the forms the reader follows. readText is left out: the reader
	// asks for an entry of its own for a receiver it cannot place. A build that stops narrowing in
	// one of them has lost the use of its entry.
	followed := map[string]bool{"direct": true, "value": true, "typed value": true, "lazy value": true, "late value": true, "value of a value": true,
		"map": true, "map entry": true, "map put": true, "list": true, "list first": true, "list add": true, "list plus": true,
		"function": true, "function body": true, "parameter default": true, "parameter": true, "named argument": true, "condition": true,
		"when": true, "elvis": true, "group": true, "let": true, "run": true}
	carried := map[string]bool{"as it is": true, "not null": true, "cast": true, "absolute": true, "index": true, "map index": true,
		"let": true, "also": true, "map": true, "another name": true}
	built, asked, narrowed := 0, 0, 0
	for _, b := range bindings {
		for _, c := range carriers {
			text := b.before
			if c.before != "" {
				text += "\n" + strings.ReplaceAll(c.before, "%s", b.value)
			}
			value := strings.ReplaceAll(c.value, "%s", b.value)
			plan := func(use, changed string) (Selection, string) {
				text := fmt.Sprintf("%s\nval e0 = %s\ntasks.withType<Test>().configureEach { systemProperty(\"d\", e0) }", text, strings.ReplaceAll(strings.ReplaceAll(use, "%s", value), "%%", "%"))
				return selectWith(t, text, "p", changed), text
			}
			for _, use := range builders {
				built++
				if got, text := plan(use, builtOther); loses(got) {
					t.Errorf("%s, %s: modules %q leave out the read of %s in\n%s", b.name, c.name, got.Modules, builtOther, text)
				}
			}
			for _, use := range questions {
				asked++
				got, text := plan(use, leafChange)
				if !got.Full {
					narrowed++
				} else if followed[b.name] && carried[c.name] && !strings.Contains(use, "readText") {
					t.Errorf("%s, %s: Full for\n%s\n%s", b.name, c.name, text, got.Reason)
				}
			}
		}
	}
	t.Logf("%d uses that build a path, %d that do not, of which %d narrow", built, asked, narrowed)
}

// GMS-V0-024: a literal that resolveSibling takes is not under the module,
// whatever becomes of the result.
func TestGMSV0024PathOnAnUnplacedReceiverIsNotUnderTheModule(t *testing.T) {
	uses := map[string]string{
		"system property":       `tasks.withType<Test>().configureEach { systemProperty("d", b) }`,
		"system property path":  `tasks.withType<Test>().configureEach { systemProperty("d", b.path) }`,
		"absolute path":         `tasks.withType<Test>().configureEach { systemProperty("d", b.absolutePath) }`,
		"canonical path":        `tasks.withType<Test>().configureEach { systemProperty("d", b.canonicalPath) }`,
		"text":                  `tasks.withType<Test>().configureEach { systemProperty("d", b.toString()) }`,
		"template":              `tasks.withType<Test>().configureEach { systemProperty("d", "$b") }`,
		"template member":       `tasks.withType<Test>().configureEach { systemProperty("d", "${b.path}") }`,
		"system properties":     `tasks.withType<Test>().configureEach { systemProperties(mapOf("d" to b)) }`,
		"system property entry": `tasks.withType<Test>().configureEach { systemProperties["d"] = b }`,
		"environment":           `tasks.withType<Test>().configureEach { environment("D", b) }`,
		"environment map":       `tasks.withType<Test>().configureEach { environment(mapOf("D" to b)) }`,
		"environment entry":     `tasks.withType<Test>().configureEach { environment["D"] = b }`,
		"input property":        `tasks.withType<Test>().configureEach { inputs.property("d", b) }`,
		"input properties":      `tasks.withType<Test>().configureEach { inputs.properties(mapOf("d" to b)) }`,
		"arguments":             `tasks.register<Exec>("x") { args(b) }`,
		"JVM arguments":         `tasks.withType<Test>().configureEach { jvmArgs("-Dd=$b") }`,
		"command line":          `tasks.register<Exec>("x") { commandLine("cat", b) }`,
		"working directory":     `tasks.withType<Test>().configureEach { workingDir = b }`,
		"copy":                  `b.copyTo(file("data/x"))`,
		"build constant":        `android { defaultConfig { buildConfigField("String", "D", "$b") } }`,
		"resource value":        `android { defaultConfig { resValue("string", "d", "$b") } }`,
		"extra property":        `extra["q"] = b`,
		"message":               `println(b)`,
		"nothing":               ``,
		"read":                  `val d = b.readText()`,
		"input file":            `tasks.withType<Test>().configureEach { inputs.file(b) }`,
	}
	for _, receiver := range []string{"p", "projectDir", "layout.projectDirectory.asFile", "project.projectDir", "rootDir", `file("data")`, "p.toPath()", "file(p)"} {
		for name, use := range uses {
			for _, call := range []string{`val b = %s.resolveSibling("core/src/a.txt")`, `val b = %s?.resolveSibling("core/src/a.txt")`, `val b = %s.run { resolveSibling("core/src/a.txt") }`, `val b = %s resolveSibling "core/src/a.txt"`} {
				text := fmt.Sprintf(call, receiver) + "\n" + use
				for _, entry := range []string{"", "p", "file(p)"} {
					if got := selectWith(t, text, entry, builtOther); loses(got) {
						t.Errorf("%s: modules %q leave out the read of %s in\n%s", name, got.Modules, builtOther, text)
					}
				}
			}
		}
	}
	// The other calls that build a path place their literal only under a
	// receiver this reader places.
	for _, built := range []string{`p.resolve("core/src/a.txt")`, `"${p.resolve("core/src/a.txt")}"`, `"${mapOf("k" to p)["k"]!!.resolveSibling("core/src/a.txt")}"`, `File(p, "core/src/a.txt")`, `p.toPath().resolve("core/src/a.txt")`, `p.dir("core/src/a.txt")`,
		`p.file("core/src/a.txt")`, `java.nio.file.Paths.get(p, "core/src/a.txt")`, `p.toURI().resolve("core/src/a.txt")`, `p resolve "core/src/a.txt"`,
		`rootDir.resolve("core/src/a.txt")`, "p.`resolve`(\"core/src/a.txt\")", `p.let { it.resolve("core/src/a.txt") }`,
		`"$p/core/src/a.txt"`, `"${p}/core/src/a.txt"`, `"${p}core/src/a.txt"`, `"${p.path}/core/src/a.txt"`, `p.run { resolve("core/src/a.txt") }`, `with(p) { resolve("core/src/a.txt") }`, `p.run { this.resolve("core/src/a.txt") }`,
		`"core/src/a.txt".let { "$p/$it" }`, `p + "core/src/a.txt"`, `p + "/core/src/a.txt"`, `p.path + "/core/src/a.txt"`, `p.plus("/core/src/a.txt")`, `"a".let { p + "core/src/a.txt" }`,
		`listOf(p, "core/src/a.txt").joinToString("/")`, `listOf(p, "core/src/a.txt").joinToString(File.separator)`,
		`"%s/core/src/a.txt".format(p)`, `String.format("%1$s/core/src/a.txt", p)`} {
		for name, use := range uses {
			if name == "nothing" || name == "message" {
				continue
			}
			text := "val b = " + built + "\n" + use
			for _, entry := range []string{"", "p"} {
				if got := selectWith(t, text, entry, builtOther); loses(got) {
					t.Errorf("%s: modules %q leave out the read of %s in\n%s", name, got.Modules, builtOther, text)
				}
			}
		}
	}
}

// GMS-V0-024: a child of a directory the reader places still narrows, and so
// does a whole call the project vouches for.
func TestGMSV0024PathUnderAPlacedDirectoryNarrows(t *testing.T) {
	const use = "\ntasks.withType<Test>().configureEach { systemProperty(\"d\", b) }"
	for _, tc := range []struct{ text, entry string }{
		{`val b = projectDir.resolve("data/a.txt")`, ""},
		{`val b = layout.projectDirectory.file("data/a.txt")`, ""},
		{`val b = layout.buildDirectory.dir("data")`, ""},
		{"val d = file(\"data\")\nval b = d.resolve(\"a.txt\")", ""},
		{`val b = p.resolveSibling("data/a.txt")`, `p.resolveSibling("data/a.txt")`},
		{`val b = projectDir.resolveSibling("data")`, `projectDir.resolveSibling("data")`},
		{`val b = p.resolve("data/a.txt")`, `p.resolve("data/a.txt")`},
		{`val b = "$projectDir/data/a.txt"`, ""},
		{`val b = "$p/data/a.txt"`, `"$p/data/a.txt"`},
		{`val b = "built $p from data/a.txt"`, ""},
		{`val b = "built " + "data/a.txt"`, ""},
		{`val b = "%s from data/a.txt".format(p)`, ""},
		{`val b = "https://$p/data/a.txt"`, ""},
		{`val b = listOf("a", "b").joinToString("/")`, ""},
		{`val b = "$p/word"`, `"$p/word"`},
		{`val b = p.trim()`, ""},
		{`val b = p.lowercase()`, ""},
		{`val b = p.replace('\\', '/')`, ""},
		{`val b = p.replace(File.separatorChar, '/')`, ""},
		{`val b = p.replace(" ", "-")`, ""},
		{`val b = p.replace(".", "")`, ""},
		{`val b = p.substringAfter("a", "")`, ""},
		{`val b = p.removeSuffix("a")`, ""},
		{`val b = p.replaceFirstChar { it.uppercase() }`, ""},
		{`val b = p.split(",").joinToString("+")`, ""},
		{`val b = version.toString().replace("-SNAPSHOT", "-dev")`, ""},
		{`val b = buildString { append(p); append("word") }`, ""},
	} {
		if got := selectWith(t, tc.text+use, tc.entry, leafChange); got.Full {
			t.Errorf("Full for %s: %s", tc.text, got.Reason)
		}
	}
}

// GMS-V0-024: a separator and one name after a value the reader does not place
// is a path, except directly in a message.
func TestGMSV0024OneNameAfterAValueIsAPathUnlessItIsAMessage(t *testing.T) {
	messages := []string{
		`println(%s)`, `print(%s)`, `System.err.println(%s)`, `logger.lifecycle(%s)`, `logger.info(%s, p)`, `logger.warn("a " + %s)`, `logger.debug(%s + " b")`,
		`if (p == "") error(%s)`, `if (p == "") throw GradleException(%s)`, `if (p == "") throw org.gradle.api.GradleException(%s)`,
		`if (p == "") throw IllegalStateException(%s, null)`, `require(p != "") { %s }`, `check(p != "") { "no " + %s }`, `requireNotNull(p) { %s }`,
		`tasks.register("t") { description = %s }`, "tasks.register(\"t\") {\n    group = %s\n}", `tasks.register("t") { description = "a " + %s }`,
		`logger.info { %s }`,
	}
	paths := []string{`"$p/core"`, `"${p}/core"`, `"in $p/core"`, `p + "/core"`, `"%s/core".format(p)`}
	for _, message := range messages {
		// A literal that starts with a separator is refused wherever it is.
		for _, path := range append(slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return strings.Contains(path, `"/`) }), `p + "a/b"`) {
			text := strings.ReplaceAll(message, "%s", path)
			if got := selectWith(t, text, "", leafChange); got.Full {
				t.Errorf("Full for the message %s: %s", text, got.Reason)
			}
		}
	}
	for _, use := range []string{
		`systemProperty("d", %s)`, `tasks.withType<Test>().configureEach { environment("D", %s) }`, `val b = %s`, `val b = listOf(%s)`,
		`tasks.register<Exec>("t") { commandLine("cat", %s) }`, `tasks.register<Exec>("t") { args = listOf(%s) }`, `file("x").writeText(%s)`,
		`val description = %s`, `println(file(%s).readText())`, `println(use(%s))`, `logger.info(p.let { %s })`, `error(p, use(%s))`,
		"tasks.register(\"t\") { description = %s }\nval b = tasks[\"t\"].description", `val b = %s; println(b)`,
		"fun error(a: String) = a\nval b = error(%s)", "fun println(a: String) = file(a)\nprintln(%s)", `require(use(%s)) { "a" }`,
		`check(p != "") { use(%s); "a" }`, `val b = run { %s }`, `x.error(%s)`, `buildConfigField("String", "D", %s)`,
	} {
		for _, path := range paths {
			text := strings.ReplaceAll(use, "%s", path)
			if got := selectWith(t, text, "", builtOther); !got.Full {
				t.Errorf("modules %q for %s", got.Modules, text)
			}
		}
	}
}

// GMS-V0-024: text the build puts into a value, or cuts from the end of a
// directory, makes another path.
func TestGMSV0024TextFunctionThatMakesAPathSelectsFull(t *testing.T) {
	const use = "\ntasks.withType<Test>().configureEach { systemProperty(\"d\", b) }"
	for _, text := range []string{
		"val sep = \"/\"\nval b = p + sep + \"core\"", "val sep = File.separator\nval b = \"$p${sep}core\"", "val tail = \"/core\"\nval b = p + tail",
		"val tail = \"/core\"\nval b = \"$p$tail\"", "val word = \"core\"\nval b = p.replace(\"x\", word)", `val b = p.replace("x") { "core" }`,
		"val sep = \"/\"\nval b = listOf(p, \"core\").joinToString(sep)", `val b = listOf(p, "core").joinToString("") { "/$it" }`,
		"val parts = listOf(p, \"core\")\nval b = parts.joinToString(\"/\")", "val name = p\nval b = \"$name/core\"",
		`val b = p.replace(":", "/")`, `val b = p.replaceAll("x", "core")`, `val b = p?.replace("x", "core")`, "val b = p.`replace`(\"x\", \"core\")",
		`val b = p.replace(newValue = "core", oldValue = "x")`,
		`val b = projectDir.path.replace("/app", "/core")`, `val b = projectDir.path.replace("app", "")`, `val b = projectDir.path.removeSuffix("app")`,
		`val b = projectDir.path.substringBeforeLast("/")`, `val b = projectDir.absolutePath.dropLast(3)`, "val d = projectDir.path\nval b = d.substringBeforeLast('/')",
		`val b = file("x").absolutePath.substringBefore("/app")`,
	} {
		if got := selectWith(t, text+use, "", builtOther); !got.Full {
			t.Errorf("modules %q for %s", got.Modules, text)
		}
	}
}

// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	settingsFile = "settings.gradle.kts"
	rootFileName = "build.gradle.kts"
	moduleFile   = "feature-x/build.gradle.kts"
	leafChange   = "feature-x/src/main/kotlin/X.kt"
)

// appended returns the fixture with text added to the end of name.
func appended(files ...[2]string) fstest.MapFS {
	fsys := fixture()
	for _, f := range files {
		fsys[f[0]] = &fstest.MapFile{Data: append(slices.Clone(fsys[f[0]].Data), "\n"+f[1]+"\n"...)}
	}
	return fsys
}

var advice = regexp.MustCompile(`; add ("(?:[^"\\]|\\.)*") to gradle\.(\w+)(?:\[("(?:[^"\\]|\\.)*")\])?`)

// withAdvice adds each entry that reason advises to the declaration, through
// its JSON form as a reader would, and returns it with the entries.
func withAdvice(t *testing.T, c Config, reason string) (Config, []string) {
	t.Helper()
	c.ComputedReads, c.ComputedSettings, c.KnownNames = cloneReads(c.ComputedReads), slices.Clone(c.ComputedSettings), slices.Clone(c.KnownNames)
	entries := []string{}
	for _, m := range advice.FindAllStringSubmatch(reason, -1) {
		var entry, module string
		if err := json.Unmarshal([]byte(m[1]), &entry); err != nil {
			t.Fatalf("entry %s: %v", m[1], err)
		}
		if m[3] != "" {
			if err := json.Unmarshal([]byte(m[3]), &module); err != nil {
				t.Fatalf("module %s: %v", m[3], err)
			}
		}
		switch m[2] {
		case "computedSettings":
			c.ComputedSettings = append(c.ComputedSettings, entry)
		case "computedReads":
			c.ComputedReads[module] = append(c.ComputedReads[module], entry)
		case "knownNames":
			c.KnownNames = append(c.KnownNames, entry)
		default:
			t.Fatalf("advice names gradle.%s", m[2])
		}
		entries = append(entries, entry)
	}
	return c, entries
}

func cloneReads(reads map[string][]string) map[string][]string {
	out := map[string][]string{}
	for module, entries := range reads {
		out[module] = slices.Clone(entries)
	}
	return out
}

// GMS-V0-020: the entry every refusal advises is accepted by the declaration
// and clears that refusal.
func TestGMSV0020AdvisedEntryIsAcceptedAndClears(t *testing.T) {
	cases := map[string]struct{ file, text, form, entry string }{
		"settings computed name":       {settingsFile, `includeBuild(p)`, "reads a computed path", "p"},
		"settings computed it":         {settingsFile, `val b = p.let { file(it) }`, "reads a computed path", "file(it)"},
		"settings computed over lines": {settingsFile, "uri(p.listOf(\n    f,\n))", "reads a computed path", "p.listOf( f, )"},
		"settings unrooted":            {settingsFile, `require(p.resolve("settings.gradle.kts").isFile)`, "other than the root directory", `p.resolve("settings.gradle.kts")`},
		"settings unrooted it":         {settingsFile, `val b = others.firstOrNull { it.resolve("settings.gradle.kts").isFile }`, "other than the root directory", `it.resolve("settings.gradle.kts")`},
		"settings Java read":           {settingsFile, `val b = File(p)`, "through a Java file API", "p"},
		"settings Java read it":        {settingsFile, `val b = p.let { File(it) }`, "through a Java file API", "File(it)"},
		"settings Java read child":     {settingsFile, `val b = File(p, "a.txt")`, "through a Java file API", `p, "a.txt"`},
		"settings reference":           {settingsFile, "val b = providers.environmentVariable(\"B\").orNull\n    ?.takeIf { it.isNotBlank() }\n    ?.let(::file)", "reads a path from", `providers.environmentVariable("B").orNull ?.takeIf { it.isNotBlank() } ?.let(::file)`},
		"settings bare reference":      {settingsFile, `val b = ::file`, "reads a path from", "::file"},
		"settings file read":           {settingsFile, `val b = p.readText()`, "reads a path from", "p"},
		"settings name":                {settingsFile, `slurp()`, "does not know", "slurp"},
		"root lookup":                  {rootFileName, `val b = File(System.getenv("SHARED_REPO"))`, "property or variable", `"SHARED_REPO"`},
		"root lookup by key":           {rootFileName, `val b = providers.gradleProperty("shared").map { layout.projectDirectory.asFile.resolve(it) }`, "property or variable", `"shared"`},
		"root path from":               {rootFileName, `val b = others.map { layout.projectDirectory.asFile.resolve(it) }`, "reads a path from", "layout.projectDirectory.asFile.resolve(it)"},
		"root url":                     {rootFileName, `repositories { maven { url = p } }`, "reads a path from", "url = p"},
		"root name":                    {rootFileName, `slurp()`, "does not know", "slurp"},
		"module lookup":                {moduleFile, `val b = file(providers.gradleProperty("shared").get())`, "property or variable", `"shared"`},
		"module lookup by name":        {moduleFile, `val b = file(providers.gradleProperty(p).get())`, "property or variable", "p"},
		"module lookup by it":          {moduleFile, `val b = others.map { file(providers.gradleProperty(it).get()) }`, "property or variable", "providers.gradleProperty(it)"},
		"module delegated lookup":      {moduleFile, "val shared: String by project\nval b = file(shared)", "reads a path from", "shared"},
		"module root path":             {moduleFile, `val b = rootProject.file(p)`, "computed root path", "p"},
		"module root path call":        {moduleFile, `val b = rootProject.file(p.f("a"))`, "computed root path", `rootProject.file(p.f("a"))`},
		"module root path it":          {moduleFile, `val b = p.let { rootProject.file(it) }`, "computed root path", "rootProject.file(it)"},
		"module template literal":      {moduleFile, `val b = file("data/$p")`, "reads a computed path", `"data/$p"`},
		"module template with a call":  {moduleFile, `val b = file("data/${p.f()}")`, "reads a computed path", `"data/${p.f()}"`},
		"module path from":             {moduleFile, `val b = file(p)`, "reads a path from", "p"},
		"module path from it":          {moduleFile, `val b = others.map { file(it) }`, "reads a path from", "file(it)"},
		"module path from call":        {moduleFile, `val b = file(p.f("a"))`, "reads a path from", `file(p.f("a"))`},
		"module message":               {moduleFile, `val b = "see ${File(p, doc.name).relativeTo(rootDir)}"`, "reads a path from", "File(p, doc.name).relativeTo(rootDir)"},
		"module reference":             {moduleFile, `val b = others.map(::file)`, "reads a path from", "others.map(::file)"},
		"module backticks":             {moduleFile, "val b = `file`(p)", "reads a path from", "`file`(p)"},
		"module import alias":          {moduleFile, `import java.io.File as Slurp`, "reads a path from", "import java.io.File as Slurp"},
		"module assignment":            {moduleFile, `srcDirs = others.f("a")`, "reads a path from", `srcDirs = others.f("a")`},
		"module collection":            {moduleFile, `kotlin.directories.addAll(others.f("a"))`, "reads a path from", `kotlin.directories.addAll(others.f("a"))`},
		"module reader":                {moduleFile, `val b = p.f("a").readText()`, "reads a path from", `p.f("a").readText()`},
		"module JVM directory":         {moduleFile, `val b = java.io.FileInputStream("a.txt")`, "reads a path from", `java.io.FileInputStream("a.txt")`},
		"module parser":                {moduleFile, `val b = doc.parse(p)`, "reads a path from", "parse(p)"},
		"module maven":                 {moduleFile, `repositories { maven(p) }`, "reads a path from", "maven(p)"},
		"module name":                  {moduleFile, `slurp()`, "does not know", "slurp"},
		"module task type":             {moduleFile, "val slot = \"a\"\ntasks.register<Slurp>(\"b\") { doLast { println(slot) } }", "in the block of a task", "Slurp"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fsys, c := appended([2]string{tc.file, tc.text}), config()
			got := Select(fsys, c, []string{leafChange}, nil)
			if !got.Full || !strings.Contains(got.Reason, tc.form) {
				t.Fatalf("got %+v, want Full about %q", got, tc.form)
			}
			advised, entries := withAdvice(t, c, got.Reason)
			if !slices.Contains(entries, tc.entry) {
				t.Errorf("advised %q, want %q\n%s", entries, tc.entry, got.Reason)
			}
			if err := advised.Validate(); err != nil {
				t.Fatalf("an advised entry is refused: %v", err)
			}
			if after := Select(fsys, advised, []string{leafChange}, nil); after.Full || !slices.Equal(after.Modules, []string{":feature-x"}) {
				t.Fatalf("with %q: %+v", entries, after)
			}
		})
	}
}

// GMS-V0-020: no entry is advised for a read that none clears, and none that
// is a bare it or this.
func TestGMSV0020NoAdviceThatDoesNotHelp(t *testing.T) {
	for name, text := range map[string]string{
		"whole module directory": `kotlin.directories.add(projectDir)`,
		"template of one":        `val b = "${fileTree(projectDir)}"`,
		"bound whole directory":  `listOf(projectDir).forEach { srcDir(it) }`,
		"absolute literal":       `val b = file("/work/data")`,
	} {
		t.Run(name, func(t *testing.T) {
			got := Select(appended([2]string{moduleFile, text}), config(), []string{leafChange}, nil)
			if !got.Full {
				t.Fatalf("got %+v", got)
			}
			c, entries := withAdvice(t, config(), got.Reason)
			if slices.Contains(entries, "it") || slices.Contains(entries, "this") {
				t.Errorf("advised %q", entries)
			}
			if after := Select(appended([2]string{moduleFile, text}), c, []string{leafChange}, nil); !after.Full {
				t.Errorf("%q cleared it", entries)
			}
		})
	}
}

// GMS-V0-020: a whole use vouches for that use alone.
func TestGMSV0020WholeUseVouchesForItselfOnly(t *testing.T) {
	const vouch = `File(out, it.name)`
	c := config()
	c.ComputedReads = map[string][]string{":feature-x": {vouch}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		text string
		full bool
	}{
		"itself":          {`val b = others.map { File(out, it.name) }`, false},
		"other path":      {`val b = others.map { File(out, it.path) }`, true},
		"other receiver":  {`val b = others.map { p.File(out, it.name) }`, true},
		"longer name":     {`val b = others.map { File(out, it.names) }`, true},
		"same value":      {`val b = others.map { file(it.name) }`, true},
		"chained":         {`val b = others.map { File(out, it.name).resolveSibling(p) }`, true},
		"chained literal": {`val b = others.map { File(out, it.name).resolveSibling("core/src/a.txt") }`, true},
		"more spaces":     {"val b = others.map { File(out,  \t it.name) }", false},
		"space in string": {`val b = others.map { File(out, "it.name") }`, true},
		"in another call": {`val b = others.map { files(File(out, it.name), p) }`, true},
	} {
		t.Run(name, func(t *testing.T) {
			got := Select(appended([2]string{moduleFile, tc.text}), c, []string{leafChange}, nil)
			if got.Full != tc.full {
				t.Errorf("Full = %v (%s), want %v", got.Full, got.Reason, tc.full)
			}
		})
	}
}

// GMS-V0-020: an entry that ends in a name does not vouch for a longer name or
// a call on it, and whitespace in an entry matches any other outside a string.
func TestGMSV0020WholeUseEndsWhereItsTextEnds(t *testing.T) {
	for name, tc := range map[string]struct {
		text, entry string
		full        bool
	}{
		"itself":            {`val b = File(p, doc.name).path`, `File(p, doc.name).path`, false},
		"longer name":       {`val b = File(p, doc.name).pathString`, `File(p, doc.name).path`, true},
		"called":            {`val b = File(p, doc.name).path("core/src/a.txt")`, `File(p, doc.name).path`, true},
		"indexed":           {`val b = File(p, doc.name).path["core/src/a.txt"]`, `File(p, doc.name).path`, true},
		"spaces in build":   {`val b = File(p,   doc.name)`, `File(p, doc.name)`, false},
		"spaces in entry":   {`val b = File(p, doc.name)`, `File(p,  doc.name)`, false},
		"argument spaces":   {`val b = file(p +  doc)`, `p + doc`, false},
		"spaces in string":  {`val b = file("a  $p")`, `file("a $p")`, true},
		"spaces in literal": {`val b = file("a  $p")`, `"a $p"`, true},
	} {
		t.Run(name, func(t *testing.T) {
			c := config()
			c.KnownNames = append(slices.Clone(c.KnownNames), "path", "pathString")
			c.ComputedReads = map[string][]string{":feature-x": {tc.entry}}
			if err := c.Validate(); err != nil {
				t.Fatal(err)
			}
			got := Select(appended([2]string{moduleFile, tc.text}), c, []string{leafChange}, nil)
			if got.Full != tc.full {
				t.Errorf("Full = %v (%s), want %v", got.Full, got.Reason, tc.full)
			}
		})
	}
}

// GMS-V0-020: an entry with parentheses is one whole use, a string or the
// parser and repository uses, and nothing looser.
func TestGMSV0020ReadsEntryForm(t *testing.T) {
	for entry, ok := range map[string]bool{
		`file(p)`: true, `File(a, b.name).relativeTo(rootDir)`: true, `"data/${p.f()}"`: true, `parse(p)`: true,
		`others.map(::file)`: true, `p`: true, `srcDirs = f(p)`: true,
		`f(x)`: false, `file(p`: false, `file(p))`: false, `file(a) + ")"`: true, `file(project(":core").projectDir)`: false,
		`val b = file(p)`: false, `b = file(p)`: false, `return file(p)`: false, `file(p); file(q)`: false, `fun f() = file(p)`: false,
		`p.f(q = file(p))`: true, `file(p) == file(q)`: true, `values.map { file(it) }`: true,
		"file(\n p)": false, ` file(p)`: false, `"file(p)" + f(x)`: false, ``: false,
	} {
		c := config()
		c.ComputedReads = map[string][]string{":app": {entry}}
		if err := c.Validate(); (err == nil) != ok {
			t.Errorf("%q: err = %v, want accepted %v", entry, err, ok)
		}
	}
}

// GMS-V0-021: one run reports every refusal, in file order.
func TestGMSV0021EveryRefusalInFileOrder(t *testing.T) {
	fsys := appended(
		[2]string{settingsFile, "includeBuild(p)\nrequire(p.resolve(\"x.kts\").isFile)\nslurp()"},
		[2]string{rootFileName, `val b = others.map { layout.projectDirectory.asFile.resolve(it) }`},
		[2]string{"app/build.gradle.kts", "val b = rootProject.file(p)\nval d = \"${File(p, doc.name)}\""},
		[2]string{moduleFile, "blend()\nval b = file(providers.gradleProperty(\"shared\").get())"},
	)
	got := Select(fsys, config(), []string{leafChange}, nil)
	at := 0
	for i, want := range []string{
		`(1) settings reads a computed path "p"`,
		`(2) settings reads "x.kts" from a directory other than the root`,
		`(3) settings uses "slurp"`,
		`(4) build.gradle.kts reads a path from "it"`,
		`(5) app/build.gradle.kts reads a computed root path "p"`,
		`(6) app/build.gradle.kts reads a path from "File(p, doc.name)"`,
		`(7) feature-x/build.gradle.kts uses "blend"`,
		`(8) feature-x/build.gradle.kts reads a path from property or variable "shared"`,
	} {
		found := strings.Index(got.Reason[at:], want)
		if found < 0 {
			t.Fatalf("refusal %d, %q, is not in order in\n%s", i+1, want, got.Reason)
		}
		at += found
	}
	if !strings.HasPrefix(got.Reason, "8 refusals: ") {
		t.Errorf("Reason = %s", got.Reason)
	}
	c, _ := withAdvice(t, config(), got.Reason)
	if after := Select(fsys, c, []string{leafChange}, nil); after.Full {
		t.Errorf("with every advised entry: %s", after.Reason)
	}
}

// GMS-V0-021: a module missing because the settings are not modelled is not
// reported as one more refusal.
func TestGMSV0021UnmodelledIncludeDoesNotCascade(t *testing.T) {
	fsys := appended([2]string{settingsFile, `include(p)`}, [2]string{moduleFile, `dependencies { implementation(project(":other")) }`})
	got := Select(fsys, config(), []string{leafChange}, nil)
	if !got.Full || strings.Contains(got.Reason, ":other") || !strings.Contains(got.Reason, `includes "p"`) {
		t.Fatalf("got %+v", got)
	}
}

// GMS-V0-023: a resource or a new source file in a module's directory belongs
// to that module and its dependents.
func TestGMSV0023ModuleDirectoryOwnsEveryFile(t *testing.T) {
	for _, name := range []string{"core/src/main/res/values-de/strings.xml", "core/src/main/AndroidManifest.xml", "core/src/main/assets/a.bin", "core/src/main/kotlin/New.kt"} {
		got := Select(fixture(), config(), []string{name}, nil)
		if got.Full || !slices.Equal(got.Modules, []string{":app", ":bench", ":core"}) || !slices.Equal(got.Owned, []string{name}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	fsys := appended([2]string{moduleFile, `srcDir("../core/src/main/res")`})
	if got := Select(fsys, config(), []string{"core/src/main/res/values-de/strings.xml"}, nil); got.Full || !slices.Contains(got.Modules, ":feature-x") {
		t.Errorf("a reader of the directory: %+v", got)
	}
}

// value resolves text by its offset in the build. Text that is not the
// build's own there must not be cleared by an entry for what stands there.
func TestGMSV0020WholeUseClearsOnlyTheBuildsOwnText(t *testing.T) {
	build := "val b = file(p)"
	r := resolver{build: build, vouched: []string{"file(p)"}, literals: scanLiterals(build), uses: newCoverage(build)}
	if got := r.usesIn("file(p)", 8); len(got) != 1 {
		t.Errorf("uses in the build's own text = %v, want one", got)
	}
	if got := r.usesIn("file(q)", 8); got != nil {
		t.Errorf("uses in other text = %v, want none", got)
	}
}

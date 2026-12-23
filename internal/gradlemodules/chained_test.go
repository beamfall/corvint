// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"slices"
	"testing"
)

// GMS-V0-020: an entry vouches for the path its own text names. A path built
// on that one is another path, so the module that reads it stays unproven.
func TestGMSV0020VouchedReadDoesNotVouchForAPathBuiltOnIt(t *testing.T) {
	const other = "core/src/a.txt"
	for name, tc := range map[string]struct{ text, entry string }{
		"whole use resolveSibling": {`val b = others.map { file(it).resolveSibling("core/src/a.txt") }`, "file(it)"},
		"whole use two arguments":  {`val b = others.map { File(out, it.name).resolveSibling("core/src/a.txt") }`, "File(out, it.name)"},
		"whole use resolve":        {`val b = others.map { file(it).resolve("core/src/a.txt") }`, "file(it)"},
		"whole use nested":         {`tasks.test { systemProperty("data", file(p).resolveSibling("core/src/a.txt")) }`, "file(p)"},
		"argument resolveSibling":  {`val b = others.map { file(it).resolveSibling("core/src/a.txt") }`, "it"},
		"argument two":             {`val b = others.map { File(out, it.name).resolveSibling("core/src/a.txt") }`, "out, it.name"},
		"argument resolve":         {`val b = others.map { file(it).resolve("core/src/a.txt") }`, "it"},
		"argument nested":          {`tasks.test { systemProperty("data", file(p).resolveSibling("core/src/a.txt")) }`, "p"},
		"string template argument": {`val b = file("${p.f()}/x").resolveSibling("core/src/a.txt")`, `"${p.f()}/x"`},
		"next line":                {"val b = file(p)\n    .resolveSibling(\"core/src/a.txt\")", "file(p)"},
		"next line safe call":      {"val b = file(p)\n    ?.resolveSibling(\"core/src/a.txt\")", "file(p)"},
		"safe call":                {`val b = file(p)?.resolveSibling("core/src/a.txt")`, "p"},
		"not null":                 {`val b = file(p)!!.resolveSibling("core/src/a.txt")`, "file(p)"},
		"parentFile":               {`val b = file(p).parentFile.resolve("core/src/a.txt")`, "file(p)"},
		"getParentFile":            {`val b = file(p).getParentFile().resolve("core/src/a.txt")`, "p"},
		"through path":             {`val b = file(p).toPath().resolveSibling("core/src/a.txt")`, "p"},
		"through absoluteFile":     {`val b = file(p).absoluteFile.resolveSibling("core/src/a.txt")`, "file(p)"},
		"relativeTo":               {`val b = file(p).relativeTo(rootDir).resolve("core/src/a.txt")`, "file(p)"},
		"relativeTo alone":         {`val b = file(p).relativeTo(rootDir)`, "file(p)"},
		"infix":                    {`val b = file(p) resolveSibling "core/src/a.txt"`, "file(p)"},
		"operator":                 {`val b = file(p) / "core/src/a.txt"`, "p"},
		"text operator":            {`val b = file(p).path + "/core/src/a.txt"`, "p"},
		"group":                    {`val b = (file(p)).resolveSibling("core/src/a.txt")`, "file(p)"},
		"elvis":                    {`val b = (file(p) ?: file("data")).resolveSibling("core/src/a.txt")`, "file(p)"},
		"let":                      {`val b = file(p).let { it.resolveSibling("core/src/a.txt") }`, "file(p)"},
		"let with a name":          {`val b = file(p).let { f -> f.resolveSibling("core/src/a.txt") }`, "p"},
		"block result":             {`val b = others.map { file(it) }.map { it.resolveSibling("core/src/a.txt") }`, "file(it)"},
		"run result":               {`val b = p.let { file(it) }.resolveSibling("core/src/a.txt")`, "file(it)"},
		"list":                     {`val b = listOf(file(p)).map { it.resolveSibling("core/src/a.txt") }`, "file(p)"},
		"loop":                     {"for (f in listOf(file(p))) {\n    f.resolveSibling(\"core/src/a.txt\")\n}", "file(p)"},
		"name":                     {"val b = file(p)\nval d = b.resolveSibling(\"core/src/a.txt\")", "file(p)"},
		"name, argument":           {"val b = file(p)\nval d = b.resolve(\"core/src/a.txt\")", "p"},
		"name of a name":           {"val b = file(p)\nval d = b\nval doc = d.resolveSibling(\"core/src/a.txt\")", "p"},
		"name safe call":           {"val b = file(p)\nval d = b?.resolveSibling(\"core/src/a.txt\")", "file(p)"},
		"name in with":             {"val b = file(p)\nval d = with(b) { resolveSibling(\"core/src/a.txt\") }", "file(p)"},
		"name in run":              {"val b = file(p)\nval d = b.run { resolveSibling(\"core/src/a.txt\") }", "file(p)"},
		"receiver block":           {`val b = file(p).run { resolveSibling("core/src/a.txt") }`, "file(p)"},
		"late assignment":          {"lateinit var b: File\nb = file(p)\nval d = b.resolveSibling(\"core/src/a.txt\")", "file(p)"},
		"function result":          {"fun d(p: String) = file(p)\nval b = d(\"x\").resolveSibling(\"core/src/a.txt\")", "file(p)"},
		"function return":          {"fun d(p: String): File {\n    return file(p)\n}\nval b = d(\"x\").resolveSibling(\"core/src/a.txt\")", "p"},
		"function parameter":       {"fun d(f: File) = f.resolveSibling(\"core/src/a.txt\")\nval b = d(file(p))", "file(p)"},
		"extension function":       {"fun File.d() = resolveSibling(\"core/src/a.txt\")\nval b = file(p).d()", "file(p)"},
		"child of the read":        {`val b = File(file(p), "core/src/a.txt")`, "file(p)"},
		"child of the read, name":  {"val b = file(p)\nval d = File(b, \"core/src/a.txt\")", "file(p)"},
		"in a string":              {`val b = "${file(p).resolveSibling("core/src/a.txt")}"`, "file(p)"},
		"alias":                    {"import java.io.File as Slurp\nval b = Slurp(p).resolveSibling(\"core/src/a.txt\")", "import java.io.File as Slurp"},
		"reference":                {`val b = p.let(::file).resolveSibling("core/src/a.txt")`, "p.let(::file)"},
		"reference in a list":      {`val b = others.map(::file).map { it.resolveSibling("core/src/a.txt") }`, "others.map(::file)"},
		"lookup":                   {`val b = file(providers.gradleProperty("shared").get()).resolveSibling("core/src/a.txt")`, `"shared"`},
		"lookup by name":           {"val b = providers.gradleProperty(\"shared\").get()\nval d = file(b).resolveSibling(\"core/src/a.txt\")", `"shared"`},
		"delegated lookup":         {"val shared: String by project\nval b = file(shared).resolveSibling(\"core/src/a.txt\")", "shared"},
		"root path by name":        {"val b = rootProject.file(p)\nval d = b.resolveSibling(\"core/src/a.txt\")", "p"},
		"root path safe call":      {`val b = rootProject.file(p)?.resolveSibling("core/src/a.txt")`, "rootProject.file(p)"},
		"root path operator":       {`val b = rootProject.file(p) / "core/src/a.txt"`, "p"},
		"written file":             {`val b = java.nio.file.Files.writeString(java.nio.file.Path.of(p), "x").resolveSibling("core/src/a.txt")`, "p"},
		"only part in the entry":   {`val b = file(p).resolve("x").resolveSibling("core/src/a.txt")`, `file(p).resolve("x")`},
	} {
		t.Run(name, func(t *testing.T) {
			c := config()
			c.ComputedReads = map[string][]string{":feature-x": {tc.entry}}
			c.KnownNames = append(slices.Clone(c.KnownNames), chainNames...)
			if err := c.Validate(); err != nil {
				t.Fatal(err)
			}
			if got := Select(appended([2]string{moduleFile, tc.text}), c, []string{other}, nil); !got.Full {
				t.Errorf("Full = false, modules %q: the entry %q hides a read of %s", got.Modules, tc.entry, other)
			}
		})
	}
}

// chainNames are the names the inputs use; a project would list them, so the
// refusal must not rest on them.
var chainNames = []string{"File", "Slurp", "absoluteFile", "asFile", "blessed", "current", "d", "exists", "getParentFile", "it", "lateinit",
	"length", "list", "map", "mkdirs", "name", "out", "parentFile", "path", "readText", "relativeTo", "run", "toPath", "with", "writeText"}

// GMS-V0-020: a chain that the entry's own text holds is what the owner
// vouched for, and a use that leads to no other path needs no more.
func TestGMSV0020VouchedReadStaysVouched(t *testing.T) {
	for name, tc := range map[string]struct{ text, entry string }{
		"alone":              {`val b = file(p)`, "file(p)"},
		"chain in the entry": {`val b = others.map { file(it).resolveSibling("data/a.txt") }`, `file(it).resolveSibling("data/a.txt")`},
		"relative in entry":  {`val b = "${file(p).relativeTo(rootDir)}"`, "file(p).relativeTo(rootDir)"},
		"child in the entry": {`val b = File(file(p), "data/a.txt")`, `File(file(p), "data/a.txt")`},
		"question":           {`val b = file(p).exists()`, "file(p)"},
		"text":               {`val b = file(p).readText()`, "p"},
		"own folder":         {`file(p).parentFile.mkdirs()`, "file(p)"},
		"argument":           {`tasks.test { systemProperty("data", file(p).path) }`, "p"},
		"name read":          {"val b = file(p)\nval d = b.readText()\nval doc = \"${b.name}\"", "p"},
		"loop":               {"for (f in listOf(file(p))) {\n    f.mkdirs()\n}", "file(p)"},
		"picture":            {"val b = file(p)\nval d = javax.imageio.ImageIO.read(b)\nval doc = d.width / 2", "p"},
		"parameter":          {"fun d(f: File) {\n    f.parentFile.mkdirs()\n    f.writeText(\"x\")\n}\nd(file(p))", "file(p)"},
	} {
		t.Run(name, func(t *testing.T) {
			c := config()
			c.ComputedReads = map[string][]string{":feature-x": {tc.entry}}
			c.KnownNames = append(slices.Clone(c.KnownNames), chainNames...)
			if err := c.Validate(); err != nil {
				t.Fatal(err)
			}
			if got := Select(appended([2]string{moduleFile, tc.text}), c, []string{leafChange}, nil); got.Full {
				t.Errorf("Full: %s", got.Reason)
			}
		})
	}
}

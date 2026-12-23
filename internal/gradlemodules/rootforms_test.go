// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"slices"
	"testing"
	"testing/fstest"
)

// rootForms spells one read of a/src/test/fixtures from :b's build file in
// every root-relative form. An edge form narrows and selects the reader; any
// other form must select Full, never :a alone.
var rootForms = []struct {
	name  string
	build string
	edge  bool
}{
	{"rootProject.file", `val f = rootProject.file("a/src/test/fixtures")`, true},
	{"resolve", `val f = rootDir.resolve("a/src/test/fixtures")`, false},
	{"projectDir resolve", `val f = rootProject.projectDir.resolve("a/src/test/fixtures")`, false},
	{"projectDir resolve over lines", "val f = rootProject\n    .projectDir\n    .resolve(\n        \"a/src/test/fixtures\",\n    )", false},
	{"template", `val f = "$rootDir/a/src/test/fixtures"`, false},
	{"braced template", `val f = "${rootDir}/a/src/test/fixtures"`, false},
	{"template of the root project", `val f = "${rootProject.projectDir}/a/src/test/fixtures"`, false},
	{"raw template", `val f = """$rootDir/a/src/test/fixtures"""`, false},
	{"template in file", `val f = file("$rootDir/a/src/test/fixtures")`, false},
	{"File", `val f = File(rootDir, "a/src/test/fixtures")`, false},
	{"qualified File", `val f = java.io.File(rootDir, "a/src/test/fixtures")`, false},
	{"File over lines", "val f = File(\n    rootDir,\n    \"a/src/test/fixtures\",\n)", false},
	{"File of the root project", `val f = File(rootProject.projectDir, "a/src/test/fixtures")`, false},
	{"joined", `val f = rootDir.path + "/a/src/test/fixtures"`, false},
	{"template in a variable", "val dir = \"$rootDir/a\"\nval f = file(\"$dir/src/test/fixtures\")", false},
	{"root in a variable", "val root = rootDir\nval f = File(root, \"a/src/test/fixtures\")", false},
	{"root path literal in a variable", "val rel = \"a/src/test/fixtures\"\nval f = rootProject.file(rel)", false},
	{"joined variable", "val rel = \"a/\" + \"src/test/fixtures\"\nval f = rootProject.file(rel)", false},
	{"module path in a variable", "val rel = \"../a/src/test/fixtures\"\nval f = file(rel)", true},
	{"module template in a variable", "val up = \"..\"\nval f = file(\"$up/a/src/test/fixtures\")", false},
	{"layout", `val f = rootProject.layout.projectDirectory.dir("a/src/test/fixtures")`, true},
}

func rootFormTree(build string) fstest.MapFS {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	return fstest.MapFS{
		"settings.gradle.kts":        file("include(\":a\", \":b\", \":c\")\n"),
		"build.gradle.kts":           file("plugins { }\n"),
		"a/build.gradle.kts":         file("plugins { }\n"),
		"b/build.gradle.kts":         file(build + "\ntasks.withType<Test>().configureEach { inputs.dir(f) }\n"),
		"c/build.gradle.kts":         file("plugins { }\n"),
		"a/src/test/fixtures/x.json": file("{}"),
	}
}

// GMS-V0-004, GMS-V0-008: a root-relative read of another module's directory
// selects the reading module or everything, in each form (V1-5803).
func TestGMSV0008RootRelativeForms(t *testing.T) {
	config := Config{Argv: []string{"./gradlew"}, Task: "test", Languages: []string{"kotlin"}}
	for _, form := range rootForms {
		t.Run(form.name, func(t *testing.T) {
			got := Select(rootFormTree(form.build), config, []string{"a/src/test/fixtures/x.json"}, nil)
			if form.edge {
				if got.Full || !slices.Equal(got.Modules, []string{":a", ":b"}) {
					t.Fatalf("got %+v, want :a and :b", got)
				}
				return
			}
			if !got.Full {
				t.Fatalf("got %+v, want Full", got)
			}
		})
	}
}

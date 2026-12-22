// SPDX-License-Identifier: Apache-2.0
package cfamily

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/swift"
)

// supervisor is a C program no build description or include joins to anything:
// it opens one device file and runs the program its arguments name.
const supervisor = `#include <fcntl.h>
#include <sys/wait.h>
#include <unistd.h>
int main(int argc, char **argv) {
    int sink = open("/dev/null", O_RDWR);
    if (fork() == 0) { dup2(sink, 1); execv(argv[1], argv + 1); _exit(127); }
    char byte;
    return (int)read(STDIN_FILENO, &byte, 1);
}
`

const proposal = "openspec/changes/start/proposal.md"

// frontierPlan selects for dirty over a Swift package, prose and the C-family
// files given, with the Swift and C-family plugins.
func frontierPlan(t *testing.T, files map[string]string, dirty ...string) affected.Plan {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"Package.swift": `import PackageDescription
let package = Package(name: "App", targets: [.target(name: "App"), .testTarget(name: "AppTests", dependencies: ["App"])])
`,
		"Sources/App/App.swift":         "public let app = 1\n",
		"Tests/AppTests/AppTests.swift": "import Testing\n@testable import App\n@Test func app() {}\n",
		proposal:                        "# Start\n",
		"docs/guide.md":                 "# Guide\n",
		"docs/My Notes.md":              "# Notes\n",
	} {
		write(t, root, name, body)
	}
	for name, body := range files {
		write(t, root, name, body)
	}
	graph, err := affected.Build(context.Background(), root, New(), swift.New())
	if err != nil {
		t.Fatal(err)
	}
	return affected.Select(graph, dirty)
}

// linkGraph returns the plan's link-graph entry, if it has one.
func linkGraph(plan affected.Plan) (affected.Unknown, bool) {
	for _, unknown := range plan.Unknown {
		if unknown.Reason == affected.UnknownLanguageFrontier && unknown.Detail == FrontierLinkGraph {
			return unknown, true
		}
	}
	return affected.Unknown{}, false
}

func unownedPaths(plan affected.Plan) []string {
	var paths []string
	for _, unknown := range plan.Unknown {
		if unknown.Reason == affected.UnknownUnownedDirtyPath {
			paths = append(paths, unknown.Detail)
		}
	}
	return paths
}

// SATS-V0-771 (V1-5826): a Swift and prose change that no C-family unit can
// read names no C-family frontier, while the prose stays an unowned unknown and
// the Swift tests stay selected.
func TestUnreadProseRaisesNoLinkGraphFrontier_SATSV0771(t *testing.T) {
	plan := frontierPlan(t, map[string]string{"Preview/Supervisor.c": supervisor}, "Sources/App/App.swift", proposal)
	if entry, bears := linkGraph(plan); bears {
		t.Fatalf("unrelated C-family frontier reported: %+v", entry)
	}
	if paths := unownedPaths(plan); !slices.Equal(paths, []string{proposal}) || plan.Scope != affected.ScopeUnknown {
		t.Fatalf("unowned=%v scope=%s", paths, plan.Scope)
	}
	if !slices.ContainsFunc(plan.Selected, func(selection affected.Selection) bool { return selection.UnitID == "swift:spm:./AppTests" }) {
		t.Fatalf("the Swift tests are not selected: %+v", plan.Selected)
	}
}

// SATS-V0-771: whatever the plugin cannot prove unread keeps the frontier.
func TestPossibleForeignReadKeepsTheLinkGraphFrontier_SATSV0771(t *testing.T) {
	inC := func(body string) map[string]string { return map[string]string{"src/a.c": body} }
	call := func(statement string) map[string]string { return inC("void f(const char *p) { " + statement + "; }\n") }
	for name, tc := range map[string]struct {
		files map[string]string
		dirty string
		hint  string
	}{
		"build description": {files: inC("int a;\n"), dirty: "CMakeLists.txt"},
		"unknown file":      {files: inC("int a;\n"), dirty: "data/table.bin"},
		"changed C file":    {files: inC("int a;\n"), dirty: "src/a.c"},

		"literal open":    {files: call(`fopen("docs/guide.md", "r")`), hint: `cfamily:src/a.c names "docs/guide.md"`},
		"literal below":   {files: call(`fopen("../docs/guide.md", "r")`), hint: `cfamily:src/a.c names`},
		"literal name":    {files: call(`fopen("guide.md", "r")`), hint: `cfamily:src/a.c names`},
		"literal stream":  {files: map[string]string{"src/a.cc": "#include <fstream>\nvoid f() { std::ifstream in(\"docs/guide.md\"); }\n"}, hint: `cfamily:src/a.cc names`},
		"spaced literal":  {files: call(`fopen("docs/My Notes.md", "r")`), dirty: "docs/My Notes.md", hint: `cfamily:src/a.c names`},
		"include":         {files: inC("#include \"../docs/guide.md\"\n"), hint: `cfamily:src/a.c names`},
		"angle include":   {files: inC("#include <docs/guide.md>\n"), hint: `cfamily:src/a.c names`},
		"embed":           {files: inC("const char d[] = {\n#embed \"docs/guide.md\"\n};\n"), hint: `cfamily:src/a.c names`},
		"through include": {files: map[string]string{"src/a.h": "#include \"../docs/guide.md\"\n", "src/a_test.c": "#include \"a.h\"\nint main(void) { return 0; }\n"}, hint: `cfamily:src/a.h names`},

		"computed open":       {files: call(`fopen(p, "r")`), hint: "its text does not show: src/a.c"},
		"concatenated":        {files: call(`fopen("docs/a.b" NAME, "r")`), hint: "does not show: src/a.c"},
		"escaped":             {files: call(`fopen("docs/\x67uide.md", "r")`), hint: "does not show: src/a.c"},
		"no extension":        {files: call(`load_document("guide")`), hint: "does not show: src/a.c"},
		"directory":           {files: call(`opendir("docs")`), hint: "does not show: src/a.c"},
		"descriptor relative": {files: call(`openat(root, "docs/guide.md", 0)`), hint: "does not show: src/a.c"},
		"shell":               {files: call(`system("cat docs/guide.md")`), hint: "does not show: src/a.c"},
		"function pointer":    {files: call(`void *g = fopen`), hint: "does not show: src/a.c"},
		"aliased by macro":    {files: inC("#define READ fopen\nvoid f(const char *p) { READ(p, 0); }\n"), hint: "does not show: src/a.c"},
		"aliased open":        {files: inC("#define READ open\nvoid f(const char *p) { READ(p, 0); }\n"), hint: "does not show: src/a.c"},
		"held path":           {files: map[string]string{"src/a.cc": "void f(Source &s) { s.open(); }\n"}, hint: "does not show: src/a.cc"},
		"built object":        {files: map[string]string{"src/a.cc": "void f(const char *p) { QFile source(p); }\n"}, hint: "does not show: src/a.cc"},
		"template call":       {files: map[string]string{"src/a.cc": "void f(const char *p) { load<Table>(p); }\n"}, hint: "does not show: src/a.cc"},
		"incbin":              {files: call(`__asm__(".incbin \"docs/guide.md\"")`), hint: "does not show: src/a.c"},
		"linked data":         {files: inC("extern const char _binary_docs_guide_md_start[];\n"), hint: "does not show: src/a.c"},
		"embed macro":         {files: inC("const char d[] = {\n#embed GUIDE\n};\n"), hint: "does not show: src/a.c"},
		"stream object":       {files: map[string]string{"src/a.cc": "#include <fstream>\nstd::ifstream in;\n"}, hint: "does not show: src/a.cc"},
		"brace stream":        {files: map[string]string{"src/a.cc": "#include <fstream>\nvoid f(const char *p) { std::ifstream in{p}; }\n"}, hint: "does not show: src/a.cc"},
		"selector":            {files: map[string]string{"src/a.m": "void f(void) { [Loader pathForResource:@\"guide\" ofType:@\"md\"]; }\n"}, hint: "does not show: src/a.m"},
		"macro include keeps": {files: inC("#include GUIDE\n")},
	} {
		t.Run(name, func(t *testing.T) {
			dirty := tc.dirty
			if dirty == "" {
				dirty = "docs/guide.md"
			}
			files := map[string]string{"CMakeLists.txt": "project(a)\n", "data/table.bin": "1\n"}
			for path, body := range tc.files {
				files[path] = body
			}
			plan := frontierPlan(t, files, dirty)
			entry, bears := linkGraph(plan)
			if name == "macro include keeps" {
				if !slices.ContainsFunc(plan.Unknown, func(unknown affected.Unknown) bool { return unknown.Detail == FrontierMacroInclude }) {
					t.Fatalf("the macro include was dropped: %+v", plan.Unknown)
				}
				return
			}
			if !bears || !strings.Contains(entry.Hint, tc.hint) {
				t.Fatalf("bears=%v hint=%q, want %q", bears, entry.Hint, tc.hint)
			}
			if name == "through include" && !slices.ContainsFunc(plan.Selected, func(selection affected.Selection) bool { return selection.UnitID == "cfamily:src/a_test.c" }) {
				t.Fatalf("the test including the reader is not selected: %+v", plan.Selected)
			}
		})
	}
}

// SATS-V0-771: names that only resemble a file operation, and a literal read of
// another file, do not keep the frontier.
func TestBoundedReadsCloseTheLinkGraphFrontier_SATSV0771(t *testing.T) {
	for name, statement := range map[string]string{
		"other literal":  `fopen("docs/other.md", "r")`,
		"device":         `open("/dev/null", 0)`,
		"redirect":       `redirect(p)`,
		"static assert":  `static_assert(1)`,
		"comment":        `/* fopen(p) */ g()`,
		"string text":    `puts("fopen(p)")`,
		"descriptor":     `read(0, p, 1)`,
		"atomic":         `atomic_load(p)`,
		"program launch": `execv(p, 0)`,
	} {
		t.Run(name, func(t *testing.T) {
			plan := frontierPlan(t, map[string]string{"src/a.c": "void f(char *p) { " + statement + "; }\n"}, "docs/guide.md")
			if entry, bears := linkGraph(plan); bears {
				t.Fatalf("frontier bears: %+v", entry)
			}
		})
	}
}

// SATS-V0-771: a file whose reads are unbounded is named, and the list of them
// is bounded in the hint.
func TestUnboundedReadersAreRecordedAndBounded_SATSV0771(t *testing.T) {
	files := map[string]string{}
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		files["src/"+name+".c"] = "void f(char *p) { open(p, 0); }\n"
	}
	entry, bears := linkGraph(frontierPlan(t, files, "docs/guide.md"))
	if !bears || !strings.HasSuffix(entry.Hint, "src/a.c, src/b.c, src/c.c (and 2 more)") {
		t.Fatalf("bears=%v hint=%q", bears, entry.Hint)
	}
}

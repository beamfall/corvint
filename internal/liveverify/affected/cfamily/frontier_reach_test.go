// SPDX-License-Identifier: Apache-2.0
package cfamily

import (
	"context"
	"os"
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

// SATS-V0-771 (V1-5826): beside a Swift and prose change, the entry an unrelated
// C program raises names that program, the prose stays an unowned unknown and
// the Swift tests stay selected.
func TestLinkGraphFrontierNamesItsPossibleReader_SATSV0771(t *testing.T) {
	plan := frontierPlan(t, map[string]string{"Preview/Supervisor.c": supervisor}, "Sources/App/App.swift", proposal)
	entry, bears := linkGraph(plan)
	if !bears || !strings.HasSuffix(entry.Hint, "; possible readers: Preview/Supervisor.c") {
		t.Fatalf("bears=%v hint=%q", bears, entry.Hint)
	}
	if paths := unownedPaths(plan); !slices.Equal(paths, []string{proposal}) || plan.Scope != affected.ScopeUnknown {
		t.Fatalf("unowned=%v scope=%s", paths, plan.Scope)
	}
	if !slices.ContainsFunc(plan.Selected, func(selection affected.Selection) bool { return selection.UnitID == "swift:spm:./AppTests" }) {
		t.Fatalf("the Swift tests are not selected: %+v", plan.Selected)
	}
	if owned := frontierPlan(t, map[string]string{"Preview/Supervisor.c": supervisor}, "Sources/App/App.swift"); len(owned.Unknown) != 0 {
		t.Fatalf("a Swift change alone bears a C-family entry: %+v", owned.Unknown)
	}
}

// SATS-V0-771: no text of a C-family file, or of a file it compiles in, removes
// the entry, because reads the text does not show cannot be told from none.
func TestNoTextRemovesTheLinkGraphFrontier_SATSV0771(t *testing.T) {
	call := func(statement string) string { return "void f(const char *p) { " + statement + "; }\n" }
	for name, files := range map[string]map[string]string{
		"no read":            {"src/a.c": "int a;\n"},
		"glob pattern":       {"src/a.c": call(`glob("docs/*.md", 0, 0, &g)`)},
		"format literal":     {"src/a.c": call(`snprintf(b, 9, "docs/%s.md", p); fopen(b, "r")`)},
		"directory listing":  {"src/a.cc": call(`for (auto &e : list_directory("docs")) use(e)`)},
		"directory entry":    {"src/a.cc": call(`std::filesystem::directory_entry e("docs")`)},
		"directory object":   {"src/a.cc": call(`Directory d("docs")`)},
		"named like atomics": {"src/a.c": call(`atomic_open(p)`)},
		"parsed literal":     {"src/a.cc": call(`toml::parse("docs/config")`)},
		"literal in a table": {"src/a.c": "static const char *paths[] = {\"docs/guide\"};\n"},
		"system call":        {"src/a.c": call(`syscall(257, -100, p, 0)`)},
		"include probe":      {"src/a.c": "#if __has_include(\"../docs/guide.md\")\nint a;\n#endif\n"},
		"other letter case":  {"src/a.c": call(`fopen("DOCS/GUIDE.MD", "r")`)},
		"assembler":          {"src/a.c": "int a;\n", "src/b.S": ".incbin \"docs/guide.md\"\n"},
		"included table":     {"src/a.c": "#include \"b.inc\"\n", "src/b.inc": "int b;\n"},
		"x-macro table":      {"src/a.c": "#include \"b.def\"\n", "src/b.def": "X(b)\n"},
	} {
		t.Run(name, func(t *testing.T) {
			entry, bears := linkGraph(frontierPlan(t, files, "docs/guide.md"))
			if !bears {
				t.Fatal("the link-graph entry does not bear")
			}
			for file := range files {
				if !strings.Contains(entry.Hint, file) {
					t.Errorf("hint=%q does not name %s", entry.Hint, file)
				}
			}
		})
	}
}

// SATS-V0-771: the hint names three files and counts the rest.
func TestPossibleReadersAreBounded_SATSV0771(t *testing.T) {
	files := map[string]string{}
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		files["src/"+name+".c"] = "int " + name + ";\n"
	}
	entry, bears := linkGraph(frontierPlan(t, files, "docs/guide.md"))
	if !bears || !strings.HasSuffix(entry.Hint, "; possible readers: src/a.c, src/b.c, src/c.c (and 2 more)") {
		t.Fatalf("bears=%v hint=%q", bears, entry.Hint)
	}
}

// SATS-V0-771: a graph restored from the cache names the same readers.
func TestPossibleReadersSurviveTheGraphCache_SATSV0771(t *testing.T) {
	saved := affected.GraphCacheRacyWindow
	affected.GraphCacheRacyWindow = 0
	t.Cleanup(func() { affected.GraphCacheRacyWindow = saved })
	root, dir := t.TempDir(), t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, root, "src/a.c", "int a;\n")
	write(t, root, "docs/guide.md", "# Guide\n")
	for _, hit := range []bool{false, true} {
		graph, outcome, err := affected.BuildCached(context.Background(), root, dir, "test", New())
		if err != nil || outcome.Hit != hit {
			t.Fatalf("outcome=%+v err=%v, want hit=%v", outcome, err, hit)
		}
		if entry, _ := linkGraph(affected.Select(graph, []string{"docs/guide.md"})); !strings.HasSuffix(entry.Hint, "; possible readers: src/a.c") {
			t.Fatalf("hit=%v hint=%q", hit, entry.Hint)
		}
	}
}

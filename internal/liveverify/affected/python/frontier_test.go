package python

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

func pythonUnits(t *testing.T, root string) affected.Result {
	t.Helper()
	result, err := New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func unitImports(result affected.Result, id string) ([]string, bool) {
	for _, unit := range result.Units {
		if unit.ID == id {
			return unit.Imports, true
		}
	}
	return nil, false
}

// TestAFPV0184UnresolvedRelativeImportRaisesItsFrontier covers AFP-V0-184's
// raise: a relative import naming no observed module, or climbing to the
// repository root, raises python:relative-import-unresolved and adds no edge,
// while one that resolves raises nothing.
func TestAFPV0184UnresolvedRelativeImportRaisesItsFrontier(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pkg/__init__.py", "")
	write(t, root, "pkg/sibling.py", "VALUE = 1\n")
	write(t, root, "pkg/resolved.py", "from .sibling import VALUE\n")
	clean := pythonUnits(t, root)
	if len(clean.Frontier) != 0 {
		t.Fatalf("a resolved relative import raised %s: %v", FrontierRelativeImport, clean.Frontier)
	}
	if imports, _ := unitImports(clean, "python:pkg.resolved"); !slices.Contains(imports, "python:pkg.sibling") {
		t.Fatalf("resolved relative import edges = %v", imports)
	}
	// A missing module sits in a namespace package: under pkg/__init__.py the
	// longest observed prefix, pkg itself, would resolve it (AFP-V0-182).
	for name, test := range map[string]struct{ file, unit, body string }{
		"missing module": {"ns/broken.py", "python:ns.broken", "from .missing import VALUE\n"},
		"above the root": {"pkg/broken.py", "python:pkg.broken", "from ...outside import VALUE\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "pkg/__init__.py", "")
			write(t, root, test.file, test.body)
			result := pythonUnits(t, root)
			if want := FrontierRelativeImport + ":" + test.file + ":1"; !slices.Contains(result.Frontier, want) {
				t.Fatalf("frontier = %v, want %s", result.Frontier, want)
			}
			imports, ok := unitImports(result, test.unit)
			if !ok || len(imports) != 0 {
				t.Fatalf("unresolved relative import kept edges %v (unit present %v)", imports, ok)
			}
		})
	}
}

// TestAFPV0185UnreadableSourceRaisesItsFrontier covers AFP-V0-185's
// unreadable case: a Python file the source reader refuses (here one over the
// per-file read bound) raises python:unreadable-source instead of vanishing
// silently, and the readable files still form units.
func TestAFPV0185UnreadableSourceRaisesItsFrontier(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ok.py", "VALUE = 1\n")
	write(t, root, "huge.py", "")
	if err := os.Truncate(filepath.Join(root, "huge.py"), affected.MaxSourceBytes+1); err != nil {
		t.Fatal(err)
	}
	result := pythonUnits(t, root)
	if want := FrontierUnreadableSource + ":huge.py"; !slices.Contains(result.Frontier, want) {
		t.Fatalf("frontier = %v, want %s", result.Frontier, want)
	}
	if _, ok := unitImports(result, "python:ok"); !ok {
		t.Fatalf("the readable module lost its unit: %+v", result.Units)
	}
	if _, ok := unitImports(result, "python:huge"); ok {
		t.Fatal("the unreadable file became a unit")
	}
}

// reasonOf is entry without its site.
func reasonOf(entry string) string {
	return strings.Join(strings.SplitN(entry, ":", 3)[:2], ":")
}

// TestCommentAndDocstringLoadsKeepReasons pins that scanModule reads raw source
// text, so a loader, indented import or pytest_plugins assignment in a comment
// or docstring still raises its labelled reason.
func TestCommentAndDocstringLoadsKeepReasons(t *testing.T) {
	for name, test := range map[string]struct {
		body string
		want string
	}{
		"loader in comment":            {"x = 1  # importlib\n", FrontierDynamicImport + ":ns/m.py:1"},
		"indented import in docstring": {"\"\"\"\n    import heavy\n\"\"\"\n", FrontierConditionalImport + ":ns/m.py:2"},
		"pytest_plugins in docstring":  {"\"\"\"\npytest_plugins = names()\n\"\"\"\n", FrontierPytestPlugins + ":ns/m.py:2"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "ns/m.py", test.body)
			if got := pythonUnits(t, root).Frontier; !slices.Contains(got, test.want) {
				t.Fatalf("frontier = %v, want %s", got, test.want)
			}
		})
	}
}

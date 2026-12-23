package python

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
)

// scanImports is scanModule with each reason reduced to whether it was raised.
func scanImports(owner, text string) ([]importRef, map[string]bool) {
	scan := scanModule(owner, text)
	flags := make(map[string]bool, len(scan.reasons))
	for reason := range scan.reasons {
		flags[reason] = true
	}
	return scan.refs, flags
}

// TestAFPV0120ReasonsNameTheirSite: every reason names the file and line that
// raised it, by file and then line, and an unreadable file names itself.
func TestAFPV0120ReasonsNameTheirSite(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ns/a.py", "import importlib\nx = (\n    __import__(n))\nif x:\n    import ns.b\nfrom .gone import (\n    y)\n")
	write(t, root, "ns/b.py", "\npytest_plugins = [\n    name,\n]\nfrom .gone import y\nfrom .gone import y\n")
	want := []string{
		FrontierConditionalImport + ":ns/a.py:5",
		FrontierDynamicImport + ":ns/a.py:1",
		FrontierDynamicImport + ":ns/a.py:3",
		FrontierPytestPlugins + ":ns/b.py:2",
		FrontierRelativeImport + ":ns/a.py:6",
		FrontierRelativeImport + ":ns/b.py:5",
	}
	slices.Sort(want)
	if got := pythonUnits(t, root).Frontier; !slices.Equal(got, want) {
		t.Fatalf("frontier = %v\nwant %v", got, want)
	}
}

// TestAFPV0120SitesAreBounded: sixteen sites are named, the first ones by
// file and line number, and one entry counts the rest.
func TestAFPV0120SitesAreBounded(t *testing.T) {
	root := t.TempDir()
	body := ""
	var want []string
	for line := 1; line <= absoluteImportSiteBound+2; line++ {
		body += "x = __import__(n)\n"
		if line <= absoluteImportSiteBound {
			want = append(want, fmt.Sprintf("%s:ns/a.py:%d", FrontierDynamicImport, line))
		}
	}
	write(t, root, "ns/a.py", body)
	want = append(want, FrontierDynamicImport+":+2")
	slices.Sort(want)
	if got := pythonUnits(t, root).Frontier; !slices.Equal(got, want) {
		t.Fatalf("frontier = %v\nwant %v", got, want)
	}
}

// bareReasons is the plugin as it was before AFP-V0-120: reasons without a site.
type bareReasons struct{ Language }

func (language bareReasons) UnitsSource(root *affected.Source) (affected.Result, error) {
	result, err := language.Language.UnitsSource(root)
	result.Frontier = withoutLabels(result.Frontier)
	return result, err
}

func withoutLabels(entries []string) []string {
	var bare []string
	for _, entry := range entries {
		if !strings.HasPrefix(entry, FrontierAbsoluteImport+":") {
			entry = reasonOf(entry)
		}
		if !slices.Contains(bare, entry) {
			bare = append(bare, entry)
		}
	}
	return bare
}

// TestAFPV0120SiteChangesNoDecision: a plan selects and refuses with located
// reasons exactly what it does with bare ones.
func TestAFPV0120SiteChangesNoDecision(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/fixture\n\ngo 1.22\n")
	write(t, root, "pkg/pkg.go", "package pkg\n")
	write(t, root, "pkg/pkg_test.go", "package pkg\n")
	write(t, root, "app/__init__.py", "")
	write(t, root, "app/loader.py", "import importlib\nif x:\n    import app.other\nfrom .gone.away import y\n")
	write(t, root, "app/other.py", "X = 1\n")
	write(t, root, "app/many.py", strings.Repeat("x = __import__(n)\n", absoluteImportSiteBound+2))
	write(t, root, "tests/test_loader.py", "import app.loader\n")
	write(t, root, "tests/test_other.py", "import app.other\n")
	write(t, root, "Makefile", "all:\n")
	located, err := affected.Build(context.Background(), root, golang.New(), New())
	if err != nil {
		t.Fatal(err)
	}
	bare, err := affected.Build(context.Background(), root, golang.New(), bareReasons{New()})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Equal(located.Frontier(), bare.Frontier()) {
		t.Fatal("both graphs hold the same reasons, so the case compares nothing")
	}
	raised := false
	for _, dirty := range [][]string{{"app/loader.py"}, {"app/other.py"}, {"tests/test_other.py"}, {"Makefile"}, {"pkg/pkg.go"}, {"app/gone.py"}, {"Makefile", "app/other.py"}} {
		got, want := affected.Select(located, dirty), affected.Select(bare, dirty)
		raised = raised || len(languageFrontier(want)) != 0
		if got.Scope != want.Scope || !slices.Equal(got.SelectedTests(), want.SelectedTests()) || !slices.Equal(withoutLabels(languageFrontier(got)), languageFrontier(want)) {
			t.Errorf("dirty %v: scope %s tests %v frontier %v\nwant %s %v %v", dirty, got.Scope, got.SelectedTests(), languageFrontier(got), want.Scope, want.SelectedTests(), languageFrontier(want))
		}
	}
	if !raised {
		t.Fatal("no plan raised a reason, so the case compares nothing")
	}
}

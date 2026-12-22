package golang_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
	"github.com/Beamfall/corvint/internal/testsupport"
)

func TestPackagesUnderBuildOutputDirectoryNamesAreSelected(t *testing.T) {
	root := fixtureRoot(t, "directory-names")
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"core/core.go"})
	want := map[string]bool{
		"core/core_test.go":            true,
		"nested/build/build_test.go":   true,
		"nested/dist/dist_test.go":     true,
		"nested/target/target_test.go": true,
	}
	for _, selected := range plan.SelectedTests() {
		delete(want, selected)
	}
	if len(want) != 0 {
		t.Fatalf("selected=%v missing=%v", plan.SelectedTests(), want)
	}
	if plan.Scope != affected.ScopeBounded {
		t.Fatalf("scope=%s unknown=%v", plan.Scope, plan.Unknown)
	}
}

func TestIncludedDirectoryWalkBoundWidensInsteadOfRefusing_AFPV0008(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":            "module example.test/bounded\n\ngo 1.27.0\n",
		"core/core.go":      "package core\n",
		"core/core_test.go": "package core\n",
		// Past every filler entry, so the bounded walk never reaches it.
		"dist/zz/late.go": "package late\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dist := filepath.Join(root, "dist")
	for index := 0; index < affected.MaxIncludedDirectoryEntries; index++ {
		name := filepath.Join(dist, fmt.Sprintf("entry-%05d", index))
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatalf("included directory bound refused graph: %v", err)
	}
	plan := affected.Select(graph, []string{"core/core.go"})
	if plan.Scope != affected.ScopeUnknown {
		t.Fatalf("scope=%s unknown=%v", plan.Scope, plan.Unknown)
	}
	for _, unknown := range plan.Unknown {
		if unknown.Reason == affected.UnknownLanguageFrontier && unknown.Detail == "go:included-directory-walk-bounded" {
			return
		}
	}
	t.Fatalf("included-directory frontier missing: %v", plan.Unknown)
}

func TestNoGoRepositoryProducesNoUnitsOrFrontier(t *testing.T) {
	result, err := golang.New().Units(context.Background(), fixtureRoot(t, "no-go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Units) != 0 || len(result.Frontier) != 0 {
		t.Fatalf("result=%+v", result)
	}
}

func TestDeletedGoSourceSelectsItsPackageAndImporters_V1_0340(t *testing.T) {
	gitExecutable, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is unavailable")
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixtureRoot(t, "directory-names"))); err != nil {
		t.Fatal(err)
	}
	deletedPath := filepath.Join(root, "core", "deleted.go")
	if err := os.WriteFile(deletedPath, []byte("package core\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, gitExecutable, root, "init", "--quiet")
	runGit(t, gitExecutable, root, "add", ".")
	runGit(t, gitExecutable, root, "commit", "--quiet", "-m", "baseline")
	if err := os.Remove(deletedPath); err != nil {
		t.Fatal(err)
	}
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	dirty, err := affected.DirtyPaths(context.Background(), gitExecutable, root)
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, dirty)
	want := "[core/core_test.go nested/build/build_test.go nested/dist/dist_test.go nested/target/target_test.go]"
	if got := fmt.Sprint(plan.SelectedTests()); got != want {
		t.Fatalf("selected tests = %s, want %s (the package that lost a file and its importers)", got, want)
	}
	reasons := make(map[string]string, len(plan.Excluded))
	for _, exclusion := range plan.Excluded {
		reasons[exclusion.UnitID] = exclusion.Reason
	}
	if got := reasons["go:example.test/directorynames/other"]; got != affected.ExcludedNoDependencyPath {
		t.Fatalf("unrelated exclusion reason=%q", got)
	}
	// Rule (a) attributes the deleted file to its package, so it raises no
	// UNINDEXED_SOURCE_PATH (AFP-V0-2610).
	for _, unknown := range plan.Unknown {
		if unknown.Reason == affected.UnknownUnindexedSourcePath {
			t.Fatalf("deleted source still unindexed: scope=%s unknown=%v", plan.Scope, plan.Unknown)
		}
	}
}

var runGit = testsupport.RunGit

func fixtureRoot(t *testing.T, name string) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// A file below testdata is fixture data the go tool never builds: it forms no
// unit, a fixture go.mod is no nested-module frontier, and a fixture edit is an
// unowned data path, not an untested package (V1-0203).
func TestTestdataIsFixtureDataNotAPackage_AFPV0008(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                         "module example.test/m\n",
		"pkg/pkg.go":                     "package pkg\n",
		"pkg/pkg_test.go":                "package pkg\n",
		"pkg/testdata/fixture.go":        "package fixture\n",
		"pkg/testdata/module/go.mod":     "module example.test/fixture\n",
		"pkg/testdata/module/fixture.go": "package fixture\n",
		"testdata/top/top.go":            "package top\n",
	})
	result, err := golang.New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Units) != 1 || result.Units[0].ID != "go:example.test/m/pkg" {
		t.Fatalf("units=%+v", result.Units)
	}
	if len(result.Frontier) != 0 {
		t.Fatalf("frontier=%v", result.Frontier)
	}
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	// The fixture is no unit's source, but it is data its hosting package's
	// tests read; that package is the only Go unit with tests and rule (b)
	// selects it, so it is attributed and raises no UNOWNED_DIRTY_PATH
	// (AFP-V0-601).
	fixture := affected.Select(graph, []string{"pkg/testdata/fixture.go"})
	if fmt.Sprint(fixture.SelectedTests()) != "[pkg/pkg_test.go]" || len(fixture.Unknown) != 0 {
		t.Fatalf("fixture edit selected=%v scope=%s unknown=%v", fixture.SelectedTests(), fixture.Scope, fixture.Unknown)
	}
	top := affected.Select(graph, []string{"testdata/top/top.go"})
	want := []affected.Unknown{{Reason: affected.UnknownUnownedDirtyPath, Detail: "testdata/top/top.go"}}
	if fmt.Sprint(top.Unknown) != fmt.Sprint(want) || top.Scope != affected.ScopeUnknown {
		t.Fatalf("unhosted fixture edit scope=%s unknown=%v", top.Scope, top.Unknown)
	}
	source := affected.Select(graph, []string{"pkg/pkg.go"})
	if fmt.Sprint(source.SelectedTests()) != "[pkg/pkg_test.go]" || source.Scope != affected.ScopeBounded {
		t.Fatalf("source edit selected=%v scope=%s unknown=%v", source.SelectedTests(), source.Scope, source.Unknown)
	}
}

// The testdata rule is relative to the owning module, as the go tool applies
// it: a workspace module whose own directory lies below testdata is observed.
func TestWorkspaceModuleBelowTestdataIsObserved_AFPV0008(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.work":                   "go 1.22\n\nuse ./testdata/ws\n",
		"testdata/ws/go.mod":        "module example.test/ws\n",
		"testdata/ws/ws.go":         "package ws\n",
		"testdata/ws/testdata/x.go": "package x\n",
	})
	result, err := golang.New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Units) != 1 || result.Units[0].ID != "go:example.test/ws" {
		t.Fatalf("units=%+v", result.Units)
	}
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	// Owns is repository-relative: an unindexed file of this module is disowned,
	// which labels it UNOWNED_DIRTY_PATH but still widens the plan to UNKNOWN.
	deleted := affected.Select(graph, []string{"testdata/ws/gone.go"})
	want := []affected.Unknown{{Reason: affected.UnknownUnownedDirtyPath, Detail: "testdata/ws/gone.go"}}
	if fmt.Sprint(deleted.Unknown) != fmt.Sprint(want) || deleted.Scope != affected.ScopeUnknown {
		t.Fatalf("deleted workspace file scope=%s unknown=%v", deleted.Scope, deleted.Unknown)
	}
}

// AFP-V0-021: a dirty path no plugin owns selects the package whose own files
// name it by literal, witnessed as PATH_LITERAL_READER, and stays unknown. An
// import path is an edge, never a token; a literal under the module keeps its
// written spelling beside its anchored one (AFP-V0-2242); a dependent of the
// reader and a path no literal names select nothing.
func TestPathLiteralSelectsItsReaderPackage_AFPV0021(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":            "module example.test/m\n",
		"docs/guide.md":     "guide\n",
		"pkg/pkg.go":        "package pkg\n\nimport _ \"example.test/m/other\"\n",
		"pkg/pkg_test.go":   "package pkg\n\nconst guide, data = \"../docs/guide.md\", \"example.test/m/data/%s.json\"\n",
		"pkg/block.go":      "package pkg\n\nimport (\n\t_ \"example.test/m/other\"\n\t_ \"strings\"\n)\n\nvar asset = \"assets/logo.svg\"\n",
		"pkg/bare.go":       "package pkg\n\nvar table = \"tables/rows.txt\"\n",
		"other/other.go":    "package other\n",
		"user/user.go":      "package user\n\nimport _ \"example.test/m/pkg\"\n",
		"user/user_test.go": "package user\n",
	})
	result, err := golang.New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, unit := range result.Units {
		if unit.ID != "go:example.test/m/pkg" {
			continue
		}
		found = true
		if fmt.Sprint(unit.PathTokens) != "[../docs/guide.md .json /data/ assets/logo.svg example.test/m/data/ tables/rows.txt]" {
			t.Fatalf("pkg path tokens=%q", unit.PathTokens)
		}
	}
	if !found {
		t.Fatalf("no pkg unit in %v", result.Units)
	}
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	named := affected.Select(graph, []string{"docs/guide.md"})
	want := []affected.Selection{{UnitID: "go:example.test/m/pkg", Tests: []string{"pkg/pkg_test.go"}, Witness: affected.Witness{Kind: affected.WitnessPathLiteralReader, DirtyPath: "docs/guide.md", Via: []string{"go:example.test/m/pkg"}}}}
	unknown := []affected.Unknown{{Reason: affected.UnknownUnownedDirtyPath, Detail: "docs/guide.md"}}
	if fmt.Sprint(named.Selected) != fmt.Sprint(want) || fmt.Sprint(named.Unknown) != fmt.Sprint(unknown) || named.Scope != affected.ScopeUnknown {
		t.Fatalf("named path selected=%v unknown=%v scope=%s", named.Selected, named.Unknown, named.Scope)
	}
	if reader := affected.Select(graph, []string{"data/x.json"}); len(reader.Selected) != 1 {
		t.Fatalf("a module-anchored literal must name its path: %v", reader.Selected)
	}
	unnamed := affected.Select(graph, []string{"notes/notes.md"})
	if len(unnamed.Selected) != 0 || fmt.Sprint(unnamed.Unknown) != "[{UNOWNED_DIRTY_PATH notes/notes.md}]" {
		t.Fatalf("unnamed path selected=%v unknown=%v", unnamed.Selected, unnamed.Unknown)
	}
}

// AFP-V0-021: a package over the token bound keeps no tokens and is unknown in
// a plan that matched a dirty path, rather than widening every plan.
func TestPathTokenBoundNamesThePackage(t *testing.T) {
	golang.SetMaxPathTokens(t, 2)
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":            "module example.test/m\n",
		"big/big.go":        "package big\n\nvar a, b, c = \"a.txt\", \"b.txt\", \"c.txt\"\n",
		"big/big_test.go":   "package big\n",
		"core/core.go":      "package core\n",
		"core/core_test.go": "package core\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	if clean := affected.Select(graph, nil); len(clean.Unknown) != 0 {
		t.Fatalf("clean plan unknown=%v", clean.Unknown)
	}
	plan := affected.Select(graph, []string{"core/core.go"})
	want := "[{LANGUAGE_FRONTIER go:path-token-bound:go:example.test/m/big}]"
	if fmt.Sprint(plan.Unknown) != want || plan.Scope != affected.ScopeUnknown {
		t.Fatalf("unknown=%v scope=%s", plan.Unknown, plan.Scope)
	}
}

// AFP-V0-021: a Go file that does not lex raises go:unparsed-source, except
// under a directory the go tool ignores.
func TestUnlexableSourceIsAFrontierOutsideIgnoredDirectories(t *testing.T) {
	unlexable := "package p\n\nvar s = \"unterminated\n"
	// AZU-V0-005: underscore packages are observed source, including parse failures.
	cases := map[string]bool{"_scratch/p.go": true, "fixtures/testdata/p.go": false, "p/p.go": true}
	for file, raised := range cases {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{"go.mod": "module example.test/m\n", file: unlexable})
		result, err := golang.New().Units(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(fmt.Sprint(result.Frontier), golang.FrontierUnparsedSource); got != raised {
			t.Fatalf("%s frontier=%v want raised=%v", file, result.Frontier, raised)
		}
	}
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for relative, body := range files {
		target := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// V1-0291: a test-only import selects the importing package's tests and stops
// there, as `go list -deps -test` does: an importer of that package never
// compiles its tests. A real dependency chain through the helper still reaches
// every package whose build includes it.
func TestTestOnlyImportSelectsTheTestUserButNotItsImporters(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":           "module example.test/m\n",
		"helper/h.go":      "package helper\n",
		"user/u.go":        "package user\n",
		"user/u_test.go":   "package user\n\nimport _ \"example.test/m/helper\"\n",
		"top/t.go":         "package top\n\nimport _ \"example.test/m/user\"\n",
		"top/t_test.go":    "package top\n",
		"real/r.go":        "package real\n\nimport _ \"example.test/m/helper\"\n",
		"real/r_test.go":   "package real\n\nimport _ \"example.test/m/helper\"\n",
		"deeper/d.go":      "package deeper\n\nimport _ \"example.test/m/real\"\n",
		"deeper/d_test.go": "package deeper\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	user, _ := graph.Unit("go:example.test/m/user")
	if fmt.Sprint(user.Imports, user.TestImports) != "[] [go:example.test/m/helper]" {
		t.Fatalf("user imports=%v testImports=%v", user.Imports, user.TestImports)
	}
	real, _ := graph.Unit("go:example.test/m/real")
	if fmt.Sprint(real.Imports, real.TestImports) != "[go:example.test/m/helper] []" {
		t.Fatalf("real imports=%v testImports=%v, want a shared import to stay an ordinary edge", real.Imports, real.TestImports)
	}
	plan := affected.Select(graph, []string{"helper/h.go"})
	want := "[deeper/d_test.go real/r_test.go user/u_test.go]"
	if got := fmt.Sprint(plan.SelectedTests()); got != want {
		t.Fatalf("selected tests = %s, want %s (top only imports user's non-test files)", got, want)
	}
	for _, selection := range plan.Selected {
		if selection.UnitID == "go:example.test/m/user" && fmt.Sprint(selection.Witness.Via) != "[go:example.test/m/helper go:example.test/m/user]" {
			t.Errorf("test user witness = %+v", selection.Witness)
		}
	}
	for _, exclusion := range plan.Excluded {
		if exclusion.UnitID == "go:example.test/m/top" && exclusion.Reason == affected.ExcludedNoDependencyPath {
			return
		}
	}
	t.Errorf("excluded = %+v, want top excluded with no dependency path", plan.Excluded)
}

// V1-0290, amended by AFP-V0-2241 round 8: for a Go unit a one-component
// token names a same-named component at any depth, file or directory,
// because the literal may be joined to a root supplied at run time (an
// environment variable, a flag, a walked directory), so the `internal/` of
// `"internal/%03d.go"` keeps noise a reader of internal/store/rows.txt. The
// file-name-only rule still holds for non-Go units without certified
// placement. Two-component and file-name tokens select their real readers.
func TestDirectoryShapedLiteralNamesNoPath(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                  "module example.test/m\n",
		"noise/n.go":              "package noise\n\nvar pattern = \"internal/%03d.go\"\n",
		"noise/n_test.go":         "package noise\n",
		"joined/j.go":             "package joined\n\nvar rows = \"store/rows.txt\"\n",
		"joined/j_test.go":        "package joined\n",
		"named/n.go":              "package named\n\nvar rows, build = \"rows.txt\", \"Makefile\"\n", //corvint:fixture-path
		"named/n_test.go":         "package named\n",
		"internal/store/s.go":     "package store\n",
		"internal/store/rows.txt": "rows\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"Makefile", "internal/store/rows.txt"}) //corvint:fixture-path
	selected := make([]string, 0, len(plan.Selected))
	for _, selection := range plan.Selected {
		selected = append(selected, selection.UnitID+"<-"+selection.Witness.DirtyPath)
	}
	want := "[go:example.test/m/joined<-internal/store/rows.txt go:example.test/m/named<-Makefile go:example.test/m/noise<-internal/store/rows.txt]" //corvint:fixture-path
	if got := fmt.Sprint(selected); got != want {
		t.Fatalf("selected = %s, want %s", got, want)
	}
}

func TestUnownedDirtyPathSelectsItsPackageAndImporters_V1_0340(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                      "module example.test/m\n",
		"web/web.go":                  "package web\n\nimport \"embed\"\n\n//go:embed static\nvar files embed.FS\n",
		"web/web_test.go":             "package web\n",
		"web/static/css/site.css":     "body{}\n",
		"server/server.go":            "package server\n\nimport _ \"example.test/m/web\"\n",
		"server/server_test.go":       "package server\n",
		"lib/lib.go":                  "package lib\n",
		"lib/lib_test.go":             "package lib\n",
		"lib/testdata/deep/case.json": "{}\n",
		"app/app.go":                  "package app\n\nimport _ \"example.test/m/lib\"\n",
		"app/app_test.go":             "package app\n",
		"caller/caller.go":            "package caller\n\nimport _ \"example.test/m/gone\"\n",
		"caller/caller_test.go":       "package caller\n",
		"other/other.go":              "package other\n",
		"other/other_test.go":         "package other\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		dirty, want string
	}{
		// An embedded asset reaches the embedding package and its importers.
		{"web/static/css/site.css", "[server/server_test.go web/web_test.go]"},
		// A fixture below a non-embedding package selects only that package.
		{"lib/testdata/deep/case.json", "[lib/lib_test.go]"},
		// A file directly in a package directory reaches its importers.
		{"lib/README.md", "[app/app_test.go lib/lib_test.go]"},
		// A deleted whole package reaches the importers that still name it.
		{"gone/gone.go", "[caller/caller_test.go]"},
	}
	for _, tc := range cases {
		plan := affected.Select(graph, []string{tc.dirty})
		if got := fmt.Sprint(plan.SelectedTests()); got != tc.want {
			t.Errorf("%s: selected tests = %s, want %s", tc.dirty, got, tc.want)
		}
		for _, exclusion := range plan.Excluded {
			if exclusion.UnitID == "go:example.test/m/other" && exclusion.Reason != affected.ExcludedNoDependencyPath {
				t.Errorf("%s: other exclusion = %+v", tc.dirty, exclusion)
			}
		}
	}
}

// V1-0230: gate rule (d). A package that locates the repository root or
// reads a path its literals do not bound is selected on any non-empty dirty
// set; the dependents of a non-test locator are selected with it, while a
// locator only in a test file reaches no importer.
func TestUnboundedReaderIsSelectedOnAnyChange_V1_0230(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                    "module example.test/m\n",
		"caller/caller.go":          "package caller\n\nimport \"os\"\n\nfunc F() string { dir, _ := os.Getwd(); return dir }\n",
		"caller/caller_test.go":     "package caller\n",
		"user/user.go":              "package user\n\nimport _ \"example.test/m/caller\"\n",
		"user/user_test.go":         "package user\n",
		"aliased/aliased.go":        "package aliased\n\nimport system \"os\"\n\nfunc F() { system.Getwd() }\n",
		"aliased/aliased_test.go":   "package aliased\n\nimport \"os\"\n\nvar read = os.ReadFile\n",
		"dotted/dotted.go":          "package dotted\n\nimport . \"os\"\n\nfunc F() { Getwd() }\n",
		"dotted/dotted_test.go":     "package dotted\n",
		"climb/climb.go":            "package climb\n\nvar data = \"../shared/data.json\"\n",
		"climb/climb_test.go":       "package climb\n",
		"toplevel/toplevel.go":      "package toplevel\n",
		"toplevel/toplevel_test.go": "package toplevel\n\nvar arguments = []string{\"rev-parse\", \"--show-" + "toplevel\"}\n",
		"testuser/testuser.go":      "package testuser\n\nimport _ \"example.test/m/toplevel\"\n",
		"testuser/testuser_test.go": "package testuser\n",
		"plain/plain.go":            "package plain\n",
		"plain/plain_test.go":       "package plain\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"docs/notes.md"})
	const want = "[aliased/aliased_test.go caller/caller_test.go climb/climb_test.go dotted/dotted_test.go toplevel/toplevel_test.go user/user_test.go]"
	if got := fmt.Sprint(plan.SelectedTests()); got != want {
		t.Fatalf("selected tests = %s, want %s", got, want)
	}
	for _, selection := range plan.Selected {
		if selection.Witness.Kind != affected.WitnessUnboundedReader {
			t.Errorf("%s witness = %+v, want %s", selection.UnitID, selection.Witness, affected.WitnessUnboundedReader)
		}
	}
	if empty := affected.Select(graph, nil); len(empty.Selected) != 0 {
		t.Errorf("empty dirty set selected %+v", empty.Selected)
	}
}

// AFP-V0-505, AFP-V0-506 (V1-2553): a `/` directly after `<` closes a markup
// tag, so `</script>` also yields the lone name `script`; a backslash after
// `..` separates a climbing path, so `..\x` also yields `../x`. Since
// AFP-V0-2242 round 9 both rewrites only add: the written `/script` stays,
// and so do the written `..` and `x`, because the literal may be split at the
// backslash, so slash's bare `..` reaches the root and slash is an unbounded
// reader beside parent. A `..` inside a comment is no literal. Since
// AFP-V0-2241 round 8 a Go unit's lone name names any same-named component,
// so tag's `script` and `x` keep it a reader of script/heavy.sh and
// fixtures/x: a lone literal may be joined to a root supplied at run time.
func TestLexiconClosingTagAndParentBackslash_AFPV0505(t *testing.T) {
	t.Parallel()
	body := "package p\n\n// a \"..\" in a comment is not a literal\nvar _ = []string{\"<script>x</script>\", \"a</b/c>\", \"..\\\\x\", \"x\\\\..\\\\y\"}\n"
	tokens, err := golang.FilePathTokens("p.go", []byte(body), "example.test/m")
	if want := "[script x /script script a /b/c/ ./b/c/ .. x ../x x .. y ../y]"; err != nil || fmt.Sprint(tokens) != want {
		t.Errorf("tokens = %v (%v), want %s", tokens, err, want)
	}
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                "module example.test/m\n",
		"tag/tag.go":            "package tag\n",
		"tag/tag_test.go":       "package tag\n\nvar page = \"<script>x</script>\"\n",
		"slash/slash.go":        "package slash\n",
		"slash/slash_test.go":   "package slash\n\nvar windows = \"..\\\\fixtures\\\\x\"\n",
		"parent/parent.go":      "package parent\n",
		"parent/parent_test.go": "package parent\n\nvar up = \"..\"\n",
		"script/script.go":      "package script\n",
		"script/script_test.go": "package script\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprint(graph.UnboundedReaders()), "[go:example.test/m/parent go:example.test/m/slash]"; got != want {
		t.Errorf("unbounded readers = %s, want %s", got, want)
	}
	plan := affected.Select(graph, []string{"script/heavy.sh"})
	if got, want := fmt.Sprint(plan.SelectedTests()), "[parent/parent_test.go script/script_test.go slash/slash_test.go tag/tag_test.go]"; got != want {
		t.Errorf("script/heavy.sh selected %s, want %s", got, want)
	}
	plan = affected.Select(graph, []string{"fixtures/x"})
	if got, want := fmt.Sprint(plan.SelectedTests()), "[parent/parent_test.go slash/slash_test.go tag/tag_test.go]"; got != want {
		t.Errorf("fixtures/x selected %s, want %s", got, want)
	}
}

// AFP-V0-840 (V1-3207): a path literal selects a reader only when it names
// the changed path or a directory holding it. A bare or prefixed file name
// (`source.sh`, `foo-source.sh`) is not `core-n1-source.sh`, and the
// HTML-escaped closing tag `&lt;/script&gt;` also yields the lone name
// `script` beside the written `/script` (AFP-V0-2242 round 9); the full path
// and a `../script/` directory prefix still select. Since AFP-V0-2241 round 8
// the lone `script` names any script/ component of a Go unit's path, so
// escaped stays a reader.
func TestPathLiteralBoundary_AFPV0840(t *testing.T) {
	t.Parallel()
	tokens, err := golang.FilePathTokens("p.go", []byte("package p\n\nvar _ = []string{\"&lt;/script&gt;\", \"&LT;/b&gt;\"}\n"), "example.test/m")
	if want := "[lt /script script gt LT /b b gt]"; err != nil || fmt.Sprint(tokens) != want {
		t.Errorf("tokens = %v (%v), want %s", tokens, err, want)
	}
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                   "module example.test/m\n",
		"script/core-n1-source.sh": "#!/bin/sh\n",
		"bare/bare.go":             "package bare\n",
		"bare/bare_test.go":        "package bare\n\nvar name = \"source.sh\"\n",
		"prefix/prefix.go":         "package prefix\n",
		"prefix/prefix_test.go":    "package prefix\n\nvar name = \"foo-source.sh\"\n",
		"escaped/escaped.go":       "package escaped\n",
		"escaped/escaped_test.go":  "package escaped\n\nvar page = \"&lt;script&gt;x&lt;/script&gt;\"\n",
		"full/full.go":             "package full\n",
		"full/full_test.go":        "package full\n\nvar path = \"../script/core-n1-source.sh\"\n",
		"dir/dir.go":               "package dir\n",
		"dir/dir_test.go":          "package dir\n\nvar scripts = \"../script/\"\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"script/core-n1-source.sh"})
	if got, want := fmt.Sprint(plan.SelectedTests()), "[dir/dir_test.go escaped/escaped_test.go full/full_test.go]"; got != want {
		t.Errorf("script/core-n1-source.sh selected %s, want %s", got, want)
	}
	for _, selection := range plan.Selected {
		if selection.Witness.Kind != affected.WitnessPathLiteralReader {
			t.Errorf("%s witness = %+v, want %s", selection.UnitID, selection.Witness, affected.WitnessPathLiteralReader)
		}
	}
}

// AFP-V0-841 (V1-3201): a change to a build-constrained test file, here only
// its `//go:build` line, selects the owning package's tests as any test-file
// change does: no package imports a test file, and the constraint changes
// only which platforms compile it. The platforms the plan did not build stay
// the retained go:build-constraint-variants unknown, never an unbounded
// fan-out to other packages.
func TestBuildConstrainedTestFileSelectsOwner_AFPV0841(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                       "module example.test/m\n",
		"fifo/fifo.go":                 "package fifo\n\nfunc Make() {}\n",
		"fifo/fifo_test.go":            "package fifo\n",
		"fifo/draft_fifo_unix_test.go": "//go:build darwin || freebsd || linux || netbsd || openbsd\n\npackage fifo\n",
		"user/user.go":                 "package user\n\nimport \"example.test/m/fifo\"\n\nfunc Use() { fifo.Make() }\n",
		"user/user_test.go":            "package user\n",
		"other/other.go":               "package other\n",
		"other/other_test.go":          "package other\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"fifo/draft_fifo_unix_test.go"})
	if got, want := fmt.Sprint(plan.SelectedTests()), "[fifo/draft_fifo_unix_test.go fifo/fifo_test.go]"; got != want {
		t.Errorf("build-constrained test change selected %s, want %s", got, want)
	}
	if len(plan.Selected) != 1 || plan.Selected[0].Witness.Kind != affected.WitnessDirectTest {
		t.Errorf("selected %+v, want only the owning package by DIRECT_TEST_CHANGE", plan.Selected)
	}
	retained := false
	for _, unknown := range plan.Unknown {
		retained = retained || unknown.Detail == golang.FrontierBuildConstraint
	}
	if !retained || plan.Scope != affected.ScopeUnknown {
		t.Errorf("unknown = %+v, scope %s; want the %s platform set retained", plan.Unknown, plan.Scope, golang.FrontierBuildConstraint)
	}
}

// AFP-V0-810 (V1-2758): frame metadata is not a file read, even in a
// logging package importing net/http and logrus as navidrome does.
func TestFrameMetadataDoesNotReadFiles_AFPV0810(t *testing.T) {
	for _, call := range []struct{ imports, body string }{
		{`"runtime"`, `_, file, _, _ := runtime.Caller(0); _ = file`},
		{`rt "runtime"`, `_, file, _, _ := rt.Caller(0); _ = file`},
		{`. "runtime"`, `_, file, _, _ := Caller(0); _ = file`},
		{`"runtime"`, `pcs := make([]uintptr, 4); runtime.Callers(0, pcs); _ = runtime.CallersFrames(pcs); _ = runtime.FuncForPC(pcs[0])`},
	} {
		t.Run(call.body, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{
				"go.mod":                               "module example.test/m\n",
				"log/log.go":                           "package log\nimport (" + call.imports + "; _ \"net/http\"; _ \"github.com/sirupsen/logrus\")\nfunc Source() { " + call.body + " }\n",
				"log/log_test.go":                      "package log\n",
				"persistence/album_repository.go":      "package persistence\nimport _ \"example.test/m/log\"\n",
				"persistence/album_repository_test.go": "package persistence\n",
				"server/server.go":                     "package server\nimport _ \"example.test/m/persistence\"\n",
				"server/server_test.go":                "package server\n",
				"scanner/scanner.go":                   "package scanner\nimport _ \"example.test/m/log\"\n",
				"scanner/scanner_test.go":              "package scanner\n",
			})
			graph, err := affected.Build(context.Background(), root, golang.New())
			if err != nil {
				t.Fatal(err)
			}
			if got := graph.UnboundedReaders(); len(got) != 0 {
				t.Fatalf("metadata readers: %v", got)
			}
			plan := affected.Select(graph, []string{"persistence/album_repository.go"})
			if got, want := fmt.Sprint(plan.SelectedTests()), "[persistence/album_repository_test.go server/server_test.go]"; got != want {
				t.Fatalf("selected %s, want %s", got, want)
			}
		})
	}
}

// V1-0230: the CEM sidecar narrowing of gate rule (c). Only a reader whose
// token resolves to the sidecar, from its own directory or from the root when
// an anchored or parent-only token can put it there, is selected; any other
// path keeps the component-run readers, including the one the sidecar drops.
func TestChangeEvidenceReadersAreNarrowed_V1_0230(t *testing.T) {
	if affected.ChangeEvidencePath != ".corvint/change.cem.json" {
		t.Fatalf("ChangeEvidencePath = %q, want %q", affected.ChangeEvidencePath, ".corvint/change.cem.json")
	}
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                    "module example.test/m\n",
		"fixture/fixture_test.go":   "package fixture\n\nvar a, b, c = \".corvint\", \"change.cem.json\", \".corvint/change.cem.json\"\n",
		"exact/exact_test.go":       "package exact\n\nvar sidecar = \"../.corvint/change.cem.json\"\n",
		"anchored/anchored.go":      "package anchored\n\nfunc Sidecar(root string) string { return root + \"/.corvint/change.cem.json\" }\n",
		"anchored/anchored_test.go": "package anchored\n",
		"deep/dir/dir_test.go":      "package dir\n\nvar evidence = \"../../.corvint\"\n",
		"partial/partial.go":        "package partial\n\nimport \"path/filepath\"\n\nvar evidence = filepath.Join(\"..\", \".corvint/change.cem\") + \".json\"\n",
		"partial/partial_test.go":   "package partial\n",
		"split/split.go":            "package split\n\nfunc Sidecar(root string) string { return root + \"/.cor\" + \"vint/change.cem.json\" }\n",
		"split/split_test.go":       "package split\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ dirty, want string }{
		{".corvint/change.cem.json", "[anchored/anchored_test.go deep/dir/dir_test.go exact/exact_test.go partial/partial_test.go split/split_test.go]"},
		// Any other path keeps rule (c): fixture's lone `.corvint` names the
		// directory, since its root may be supplied at run time (AFP-V0-2241
		// round 8).
		{".corvint/other.json", "[deep/dir/dir_test.go fixture/fixture_test.go]"},
		// A path of the same shape that is not the sidecar is not narrowed by
		// the sidecar rule; the anchored two-component token keeps the
		// component-run relation, since its root may lie under docs/ at run
		// time (AFP-V0-2203).
		{"docs/.corvint/change.cem.json", "[anchored/anchored_test.go deep/dir/dir_test.go exact/exact_test.go fixture/fixture_test.go partial/partial_test.go split/split_test.go]"},
	}
	for _, tc := range cases {
		plan := affected.Select(graph, []string{tc.dirty})
		if got := fmt.Sprint(plan.SelectedTests()); got != tc.want {
			t.Errorf("%s: selected tests = %s, want %s", tc.dirty, got, tc.want)
		}
	}
}

// AFP-V0-152 (V1-1820): a sealed CEM directly under .corvint/changes/ narrows
// its Go readers as the sidecar does. A fixture-root token naming the same
// components is dropped; a reader whose token resolves to the sealed CEM or its
// record directory, from its own directory or from the root, is still
// selected; since AFP-V0-2743 (V1-4933) one that resolves only to `.corvint`,
// an ancestor of the record directory (deep/dir), is not; any other path under
// .corvint/changes/ keeps the component-run readers.
func TestSealedChangeEvidenceReadersAreNarrowed_AFPV0152(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                    "module example.test/m\n",
		"fixture/fixture_test.go":   "package fixture\n\nvar a, b = \".corvint/changes\", \".corvint/changes/\"\n",
		"exact/exact_test.go":       "package exact\n\nvar sealed = \"../.corvint/changes\"\n",
		"anchored/anchored.go":      "package anchored\n\nfunc Sealed(root string) string { return root + \"/.corvint/changes/\" }\n",
		"anchored/anchored_test.go": "package anchored\n",
		"deep/dir/dir_test.go":      "package dir\n\nvar evidence = \"../../.corvint\"\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ dirty, want string }{
		{".corvint/changes/0123456789abcdef0123456789abcdef01234567.cem.json", "[anchored/anchored_test.go exact/exact_test.go]"},
		// Not a sealed CEM: a nested path and another file name keep rule (c).
		{".corvint/changes/x/y.cem.json", "[anchored/anchored_test.go deep/dir/dir_test.go exact/exact_test.go fixture/fixture_test.go]"},
		{".corvint/changes/README.md", "[anchored/anchored_test.go deep/dir/dir_test.go exact/exact_test.go fixture/fixture_test.go]"},
	}
	for _, tc := range cases {
		plan := affected.Select(graph, []string{tc.dirty})
		if got := fmt.Sprint(plan.SelectedTests()); got != tc.want {
			t.Errorf("%s: selected tests = %s, want %s", tc.dirty, got, tc.want)
		}
	}
}

// AFP-V0-072 (V1-1806), amended by AFP-V0-2203 round 8: placement no longer
// narrows a Go unit, so every Go unit naming a path's file name, anchored or
// not, stays a reader of it: `joined` joins its literal to a root parameter
// that may be any directory, and `anchored` concatenates one. AFP-V0-9810
// (V1-5201) then proves the one shape that can be told syntactically: a
// literal joined only to `t.TempDir()`, as tempfixture's README.md is, lies
// below the temporary directory and names no repository read, so tempfixture
// is a reader only of its own directory. Placement still narrows a non-Go unit
// whose plugin certifies it (AFP-V0-400).
func TestFileNameOnlyReadersMustPlaceThePath_AFPV0072(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                      "module example.test/m\n",
		"tempfixture/fixture_test.go": "package tempfixture\n\nimport (\n\t\"path/filepath\"\n\t\"testing\"\n)\n\nfunc TestFixture(t *testing.T) { _ = filepath.Join(t.TempDir(), \"README.md\") }\n",
		"joined/joined.go":            "package joined\n\nimport \"path/filepath\"\n\nfunc Index(root string) string { return filepath.Join(root, \"docs\", \"specs\", \"README.md\") }\n",
		"joined/joined_test.go":       "package joined\n",
		"multi/multi_test.go":         "package multi\n\nvar index = \"specs/README.md\"\n",
		"anchored/anchored.go":        "package anchored\n\nfunc Readme(root string) string { return root + \"/README.md\" }\n",
		"anchored/anchored_test.go":   "package anchored\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ dirty, want string }{
		// The PR #1134 shape no longer selects the fixture: its README.md
		// lies below t.TempDir() (AFP-V0-9810); joined and anchored, whose
		// roots are parameters, stay readers of every README.md.
		{"docs/specs/README.md", "[anchored/anchored_test.go joined/joined_test.go multi/multi_test.go]"},
		// A path inside the fixture package's own directory still selects it.
		{"tempfixture/testdata/README.md", "[anchored/anchored_test.go joined/joined_test.go tempfixture/fixture_test.go]"},
		{"README.md", "[anchored/anchored_test.go joined/joined_test.go]"},
		{"docs/README.md", "[anchored/anchored_test.go joined/joined_test.go]"},
		// Control: a file none of the tokens names selects nothing.
		{"other/INDEX.json", "[]"},
	}
	for _, tc := range cases {
		plan := affected.Select(graph, []string{tc.dirty})
		if got := fmt.Sprint(plan.SelectedTests()); got != tc.want {
			t.Errorf("%s: selected tests = %s, want %s", tc.dirty, got, tc.want)
		}
	}
}

// AFP-V0-072: a climbing token reaches the unit's ancestors and a narrowed
// unit's frontier still bears on the plan. Since AFP-V0-2203 round 8 a Go
// unit is not placed, so guides' `filepath.Join(repoRoot, "docs",
// "user guides", "README.md")`, whose root is supplied at run time, reads
// every README.md (the root is a package variable: an environment root that
// Index returns is held whole by rule (d), AFP-V0-3660), and variant's lone "core.go" reads core/core.go.
func TestFileNameOnlyReadersKeepWhatTheyCanReach_AFPV0072(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                  "module example.test/m\n",
		"pkg/model.go":            "package pkg\n",
		"pkg/model_test.go":       "package pkg\n",
		"pkg/check/read.go":       "package check\n\nimport \"path/filepath\"\n\nfunc Model() string { return filepath.Join(\"..\", \"model.go\") }\n",
		"pkg/check/read_test.go":  "package check\n",
		"guides/guides.go":        "package guides\n\nimport \"path/filepath\"\n\nvar repoRoot string\n\nfunc Index() string { return filepath.Join(repoRoot, \"docs\", \"user guides\", \"README.md\") }\n",
		"guides/guides_test.go":   "package guides\n",
		"variant/linux.go":        "//go:build linux\n\npackage variant\n\nvar fixture = \"core.go\"\n",
		"variant/variant_test.go": "package variant\n",
		"core/core.go":            "package core\n",
		"core/core_test.go":       "package core\n",
		// other/ stays on disk, so its dirty model.go is not a deleted
		// package (AFP-V0-821).
		"other/notes.txt": "",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ dirty, want string }{
		// ".." puts the parent directory's model.go in reach.
		{"pkg/model.go", "BOUNDED [pkg/check/read_test.go pkg/model_test.go]"},
		// read.go's lone "model.go" names any model.go.
		{"other/model.go", "UNKNOWN [pkg/check/read_test.go]"},
		{"docs/user guides/README.md", "UNKNOWN [guides/guides_test.go]"},
		{"docs/user-guides/README.md", "UNKNOWN [guides/guides_test.go]"},
		// Control: no token names this file.
		{"other/INDEX.md", "UNKNOWN []"},
		// variant reads core/core.go by its lone "core.go"; its
		// build-constraint frontier still bears only on a dirty path in
		// variant/ (TSP-V0-001).
		{"core/core.go", "BOUNDED [core/core_test.go variant/variant_test.go]"},
		{"variant/linux.go", "UNKNOWN [variant/variant_test.go]"},
	}
	for _, tc := range cases {
		plan := affected.Select(graph, []string{tc.dirty})
		if got := fmt.Sprint(plan.Scope, " ", plan.SelectedTests()); got != tc.want {
			t.Errorf("%s: %s, want %s (unknown %v)", tc.dirty, got, tc.want, plan.Unknown)
		}
	}
	plan := affected.Select(graph, []string{"variant/linux.go"})
	if got := fmt.Sprint(plan.Unknown); got != "[{LANGUAGE_FRONTIER go:build-constraint-variants}]" {
		t.Errorf("variant/linux.go unknown = %s, want the variant's own frontier", got)
	}
}

// V1-0289, TSP-V0-001: every build variant's imports are edges, so a
// constrained file raises a frontier on its own package only, named by a plan
// with a dirty path in that package's directory. A dependency change reaches
// the package through the union edges and selects it without the frontier.
func TestBuildConstraintIsTheConstrainedPackagesFrontier_V1_0289(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                  "module example.test/m\n",
		"variant/linux.go":        "//go:build linux\n\npackage variant\n\nimport _ \"example.test/m/core\"\n",
		"variant/variant_test.go": "package variant\n",
		"core/core.go":            "package core\n",
		"core/core_test.go":       "package core\n",
		"plain/plain.go":          "package plain\n",
		"plain/plain_test.go":     "package plain\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	if frontier := graph.Frontier(); len(frontier) != 0 {
		t.Fatalf("graph frontier = %v, want none", frontier)
	}
	cases := []struct{ dirty, want string }{
		{"plain/plain.go", "BOUNDED [] [plain/plain_test.go]"},
		{"core/core.go", "BOUNDED [] [core/core_test.go variant/variant_test.go]"},
		{"variant/linux.go", "UNKNOWN [{LANGUAGE_FRONTIER go:build-constraint-variants}] [variant/variant_test.go]"},
	}
	for _, tc := range cases {
		plan := affected.Select(graph, []string{tc.dirty})
		if got := fmt.Sprint(plan.Scope, " ", plan.Unknown, " ", plan.SelectedTests()); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.dirty, got, tc.want)
		}
	}
}

// V1-1818: a literal that may be concatenated keeps its outer fragments of
// any length, so `"docs/a" + "lpha.go"` still names docs/alpha.go and its
// root package stays its reader (its build-constraint frontier bears only on
// a dirty path in the root directory, TSP-V0-001), while a short outer
// component the literal itself delimits (the `s/a` of a sed expression) is a
// whole component and names only a path that has it whole.
func TestShortFragmentsKeepConcatenatedReaders_V1_1818(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":        "module example.test/m\n",
		"linux.go":      "//go:build linux\n\npackage m\n",
		"root_test.go":  "package m\n\nimport \"os\"\n\nvar _, _ = os.ReadFile(\"docs/a\" + \"lpha.go\")\n",
		"docs/alpha.go": "package docs\n",
	})
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"docs/alpha.go"})
	// AZU-V0-006: the literal reader already selects the observing test.
	want := "BOUNDED [] [root_test.go]"
	if got := fmt.Sprint(plan.Scope, " ", plan.Unknown, " ", plan.SelectedTests()); got != want {
		t.Errorf("docs/alpha.go: %s, want %s", got, want)
	}

	body := "package p\n\nvar _ = []string{\"docs/a\", \"sed 's/a b' x/yy;\", \"%sab/cd e\", \"ab/cd%s\", \"éab/cdé\", \"../a\"}\n"
	tokens, err := golang.FilePathTokens("p.go", []byte(body), "example.test/m")
	if want := "[docs/a sed ./s/a/ b ./x/yy/ ab/cd/ e ab/cd ab/cd ../a]"; err != nil || fmt.Sprint(tokens) != want {
		t.Errorf("tokens = %v (%v), want %s", tokens, err, want)
	}

	sed := t.TempDir()
	writeFiles(t, sed, map[string]string{
		"go.mod":              "module example.test/m\n",
		"tools/sed.go":        "package tools\n",
		"tools/sed_test.go":   "package tools\n\nconst script = \"sed 's/a b' file\"\n",
		"tools/tools_test.go": "package tools\n",
	})
	graph, err = affected.Build(context.Background(), sed, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ dirty, want string }{
		{"docs/specs/affected-plan-v0.md", "UNKNOWN []"},
		{"x/s/a/run.txt", "UNKNOWN [tools/sed_test.go tools/tools_test.go]"},
	}
	for _, tc := range cases {
		plan := affected.Select(graph, []string{tc.dirty})
		if got := fmt.Sprint(plan.Scope, " ", plan.SelectedTests()); got != tc.want {
			t.Errorf("%s: %s, want %s (selected %v)", tc.dirty, got, tc.want, plan.Selected)
		}
	}
}

// AFP-V0-580, TSP-V0-001: a GOOS or GOARCH file-name suffix makes a variant
// as a //go:build line does, and the build-constraint frontier bears only on a
// plan with a dirty path in the package's own directory: a changed variant, a
// changed plain file a variant calls, an added or deleted file, or any other
// file there. A change that reaches the package from elsewhere (a dependency,
// a data path its literal names) still selects it, through edges that are the
// union over every variant, but leaves the plan BOUNDED.
func TestBuildConstraintFrontierBearsOnOwnFiles_TSP_V0_001(t *testing.T) {
	files := map[string]string{
		"go.mod":                  "module example.test/m\n",
		"variant/variant.go":      "package variant\n\nimport _ \"example.test/m/mid\"\n\nvar plain = \"data/plain.txt\"\n\nvar conf = \"build.conf\"\n\nfunc helper() string { return plain }\n",
		"variant/os_windows.go":   "package variant\n\nvar win = helper()\n",
		"variant/variant_test.go": "package variant\n",
		"lib/inner/inner.go":      "//go:build linux\n\npackage inner\n\nimport _ \"example.test/m/mid\"\n\nvar conf = \"lib/inner.conf\"\n",
		"lib/inner/inner_test.go": "package inner\n",
		"mid/mid.go":              "package mid\n",
		"mid/mid_test.go":         "package mid\n",
		"other/other.go":          "package other\n",
		"other/other_test.go":     "package other\n",
	}
	root := t.TempDir()
	writeFiles(t, root, files)
	graph, err := affected.Build(context.Background(), root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		dirty []string
		want  bool
	}{
		// The fallback: every change that can alter the variant set or what a
		// variant compiles from keeps the frontier, so the plan stays UNKNOWN.
		{[]string{"variant/variant.go"}, true},
		{[]string{"variant/os_windows.go"}, true},
		{[]string{"variant/gone_linux.go"}, true},
		{[]string{"variant/notes.txt"}, true},
		{[]string{"mid/mid.go", "variant/os_windows.go"}, true},
		// An ancestor directory holds the manifests and build configuration
		// that choose the toolchain and tags.
		{[]string{"build.conf"}, true},
		{[]string{"lib/inner.conf"}, true},
		// Reached from elsewhere: selected, frontier not named.
		{[]string{"mid/mid.go"}, false},
		{[]string{"data/plain.txt"}, false},
		{[]string{"other/other.go"}, false},
	} {
		plan := affected.Select(graph, tc.dirty)
		got := slices.Contains(plan.Unknown, affected.Unknown{Reason: affected.UnknownLanguageFrontier, Detail: golang.FrontierBuildConstraint})
		if got != tc.want {
			t.Errorf("%v: build-constraint frontier %v, want %v (selected %v)", tc.dirty, got, tc.want, plan.Selected)
		}
		if tc.want && plan.Scope != affected.ScopeUnknown {
			t.Errorf("%v: scope %s, want %s", tc.dirty, plan.Scope, affected.ScopeUnknown)
		}
	}
	// data/plain.txt is owned by no unit, so its plan keeps that unknown.
	for _, dirty := range []string{"mid/mid.go", "data/plain.txt"} {
		plan := affected.Select(graph, []string{dirty})
		if !slices.Contains(plan.SelectedTests(), "variant/variant_test.go") {
			t.Errorf("%s: tests %v; want the variant package selected", dirty, plan.SelectedTests())
		}
	}
	if plan := affected.Select(graph, []string{"mid/mid.go"}); plan.Scope != affected.ScopeBounded {
		t.Errorf("mid/mid.go: scope %s (unknown %v), want BOUNDED", plan.Scope, plan.Unknown)
	}
}

// TSP-V0-002: a constrained package with a symlinked .go file compiles a
// target outside its directory, so a change to that target is a change to the
// package's own files: once the package is reached, its build-constraint
// frontier bears whatever directories the dirty paths are in. The same package
// without the link narrows as TSP-V0-001 says.
func TestBuildConstraintFrontierSymlinkedSource_TSP_V0_002(t *testing.T) {
	files := map[string]string{
		"go.mod":                    "module example.test/m\n",
		"pkg/pkg.go":                "//go:build linux\n\npackage pkg\n\nimport _ \"example.test/m/dep\"\n",
		"pkg/pkg_test.go":           "package pkg\n",
		"dep/dep.go":                "package dep\n",
		"shared/common.go":          "package pkg\n",
		"consumer/consumer.go":      "package consumer\n\nimport _ \"example.test/m/pkg\"\n",
		"consumer/consumer_test.go": "package consumer\n",
	}
	dirty := []string{"dep/dep.go", "shared/common.go"}
	for _, linked := range []bool{false, true} {
		root := t.TempDir()
		writeFiles(t, root, files)
		if linked {
			if err := os.Symlink(filepath.Join("..", "shared", "common.go"), filepath.Join(root, "pkg", "common.go")); err != nil {
				t.Skipf("symlink: %v", err)
			}
		}
		graph, err := affected.Build(context.Background(), root, golang.New())
		if err != nil {
			t.Fatal(err)
		}
		plan := affected.Select(graph, dirty)
		if !slices.Contains(plan.SelectedTests(), "consumer/consumer_test.go") {
			t.Errorf("linked %v: tests %v; want the consumer reached through pkg", linked, plan.SelectedTests())
		}
		got := slices.Contains(plan.Unknown, affected.Unknown{Reason: affected.UnknownLanguageFrontier, Detail: golang.FrontierBuildConstraint})
		if got != linked {
			t.Errorf("linked %v: build-constraint frontier %v, want %v (unknown %v)", linked, got, linked, plan.Unknown)
		}
		if linked && plan.Scope != affected.ScopeUnknown {
			t.Errorf("linked: scope %s, want %s", plan.Scope, affected.ScopeUnknown)
		}
	}
}

// TSP-V0-721: the disk walk drops a symlinked .go file, though the build
// compiles its target as one of the package's files. The link is the
// package's own source, the target's imports are the package's, and a change
// to the target selects the package and its dependents. A link the plugin
// cannot attribute leaves a unit frontier instead.
func TestSymlinkedGoSourceIsAttributedToItsPackage_TSP_V0_721(t *testing.T) {
	files := map[string]string{
		"go.mod":                    "module example.test/m\n",
		"pkg/pkg.go":                "package pkg\n",
		"pkg/pkg_test.go":           "package pkg\n",
		"shared/common.go":          "package pkg\n\nimport _ \"example.test/m/dep\"\n",
		"shared/helper_test.go":     "package pkg\n",
		"dep/dep.go":                "package dep\n",
		"dep/dep_test.go":           "package dep\n",
		"consumer/consumer.go":      "package consumer\n\nimport _ \"example.test/m/pkg\"\n",
		"consumer/consumer_test.go": "package consumer\n",
		"other/other.go":            "package other\n",
		"other/other_test.go":       "package other\n",
	}
	build := func(t *testing.T, links map[string]string) *affected.Graph {
		t.Helper()
		root := t.TempDir()
		writeFiles(t, root, files)
		for link, target := range links {
			if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(link))); err != nil {
				t.Skipf("symlink: %v", err)
			}
		}
		graph, err := affected.Build(context.Background(), root, golang.New())
		if err != nil {
			t.Fatal(err)
		}
		return graph
	}
	unlinked := build(t, nil)
	if plan := affected.Select(unlinked, []string{"shared/common.go"}); slices.Contains(plan.SelectedTests(), "pkg/pkg_test.go") {
		t.Fatalf("without the link: tests %v; want pkg unreached", plan.SelectedTests())
	}
	graph := build(t, map[string]string{
		"pkg/common.go":      filepath.Join("..", "shared", "common.go"),
		"pkg/linked_test.go": filepath.Join("..", "shared", "helper_test.go"),
	})
	unit, ok := graph.Unit("go:example.test/m/pkg")
	if !ok || !slices.Contains(unit.Sources, "pkg/common.go") || !slices.Contains(unit.Tests, "pkg/linked_test.go") {
		t.Fatalf("pkg unit %+v; want the links among its sources and tests", unit)
	}
	if !slices.Contains(unit.Imports, "go:example.test/m/shared") || !slices.Contains(unit.Imports, "go:example.test/m/dep") {
		t.Errorf("pkg imports %v; want the target's package and the target's own import", unit.Imports)
	}
	if owner, _ := graph.OwnerOf("pkg/common.go"); owner != "go:example.test/m/pkg" {
		t.Errorf("owner of the link %q; want pkg", owner)
	}
	for _, dirty := range []string{"shared/common.go", "dep/dep.go", "pkg/common.go"} {
		plan := affected.Select(graph, []string{dirty})
		tests := plan.SelectedTests()
		if !slices.Contains(tests, "pkg/pkg_test.go") || !slices.Contains(tests, "consumer/consumer_test.go") {
			t.Errorf("%s: tests %v; want pkg and its dependent", dirty, tests)
		}
		if slices.Contains(tests, "other/other_test.go") {
			t.Errorf("%s: tests %v; want other unselected", dirty, tests)
		}
		if plan.Scope != affected.ScopeBounded {
			t.Errorf("%s: scope %s (unknown %v), want BOUNDED", dirty, plan.Scope, plan.Unknown)
		}
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "far.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"outside the root":  filepath.Join(outside, "far.go"),
		"dangling":          filepath.Join("..", "shared", "absent.go"),
		"not a Go file":     filepath.Join("..", "go.mod"),
		"an ignored target": filepath.Join("..", "testdata", "t.go"),
	} {
		t.Run(name, func(t *testing.T) {
			files["testdata/t.go"] = "package pkg\n"
			defer delete(files, "testdata/t.go")
			graph := build(t, map[string]string{"pkg/far.go": target})
			want := affected.Unknown{Reason: affected.UnknownLanguageFrontier, Detail: golang.FrontierSymlinkedSource}
			if plan := affected.Select(graph, []string{"pkg/pkg.go"}); !slices.Contains(plan.Unknown, want) || plan.Scope != affected.ScopeUnknown {
				t.Errorf("reached: scope %s unknown %v; want the unattributed frontier", plan.Scope, plan.Unknown)
			}
			if plan := affected.Select(graph, []string{"other/other.go"}); slices.Contains(plan.Unknown, want) {
				t.Errorf("unreached: unknown %v; want the frontier to bear only where pkg is reached", plan.Unknown)
			}
		})
	}
}

// AFP-V0-580: a file name is a variant exactly when go/build's goodOSArchFile
// would constrain it.
func TestPlatformSuffixMatchesGoBuild_AFP_V0_580(t *testing.T) {
	for name, want := range map[string]bool{
		"a/os_windows.go": true, "a/os_linux_amd64.go": true, "a/x_arm64.go": true,
		"a/os_windows_test.go": true, "a/linux.go": false, "a/windows_test.go": false,
		"a/os_test.go": false, "a/plain.go": false, "a/os_unix.go": false,
	} {
		if got := golang.HasPlatformSuffix(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

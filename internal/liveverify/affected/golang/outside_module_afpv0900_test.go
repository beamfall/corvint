package golang_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
	"github.com/Beamfall/corvint/internal/liveverify/affected/typescript"
)

// outsideModuleTree is a TypeScript repository that keeps one Go test outside
// every module: it runs only when copied into another repository.
func outsideModuleTree() map[string]string {
	return map[string]string{
		"package.json":     `{"name": "web", "devDependencies": {"vitest": "3.0.0"}, "scripts": {"test": "vitest run"}}`,
		"src/step.ts":      "export const step = 1\n",
		"src/step.test.ts": "import { expect, test } from 'vitest'\nimport { step } from './step'\ntest('step', () => { expect(step).toBe(1) })\n",
		"test/sample-fixture/sample_fixture_test.go": "package fixture\n\nimport (\n\t_ \"embed\"\n\t\"os\"\n\t\"testing\"\n\n\t\"example.test/cloud/internal/auth\"\n)\n\n//go:embed interactions.json\nvar interactions []byte\n\nfunc TestFixture(t *testing.T) {\n\tif os.Getenv(\"FIXTURE\") == \"\" {\n\t\tt.Skip()\n\t}\n\tauth.Serve(t, interactions)\n}\n",
		"test/sample-fixture/interactions.json":      "{}\n",
	}
}

func outsideModulePlan(t *testing.T, files map[string]string, prepare func(root string), dirty ...string) affected.Plan {
	t.Helper()
	return outsideModulePlanAt(t, t.TempDir(), files, prepare, dirty...)
}

func outsideModulePlanAt(t *testing.T, root string, files map[string]string, prepare func(root string), dirty ...string) affected.Plan {
	t.Helper()
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if prepare != nil {
		prepare(root)
	}
	graph, err := affected.Build(context.Background(), root, golang.New(), typescript.New())
	if err != nil {
		t.Fatal(err)
	}
	return affected.Select(graph, dirty)
}

func hasModulePathGap(plan affected.Plan) bool {
	return slices.ContainsFunc(plan.Unknown, func(unknown affected.Unknown) bool {
		return unknown.Reason == affected.UnknownLanguageFrontier && unknown.Detail == golang.FrontierModulePath
	})
}

// AFP-V0-900: a Go file outside every module is a gap of the plans that reach
// it, not of a change to another language.
func TestAFPV0900GoFileOutsideEveryModuleGapsOnlyItsOwnPlans(t *testing.T) {
	withFiles := func(extra map[string]string) map[string]string {
		files := outsideModuleTree()
		maps.Copy(files, extra)
		return files
	}
	fixture := "test/sample-fixture/sample_fixture_test.go"
	for _, test := range []struct {
		name    string
		files   map[string]string
		prepare func(root string)
		dirty   string
		gap     bool
	}{
		{name: "another language", files: outsideModuleTree(), dirty: "src/step.ts"},
		{name: "the file itself", files: outsideModuleTree(), dirty: fixture, gap: true},
		{name: "a file it embeds", files: outsideModuleTree(), dirty: "test/sample-fixture/interactions.json", gap: true},
		{name: "a build-constrained package of its own", files: withFiles(map[string]string{"tool/t_linux.go": "//go:build linux\n\npackage tool\n"}), dirty: "tool/t_linux.go", gap: true},
		{name: "a go.mod that names no module", files: withFiles(map[string]string{"go.mod": "go 1.27\n"}), dirty: "src/step.ts", gap: true},
		{name: "a go.mod link to nothing", files: outsideModuleTree(), prepare: func(root string) {
			if err := os.Symlink("missing.mod", filepath.Join(root, "go.mod")); err != nil {
				t.Skip(err)
			}
		}, dirty: "src/step.ts", gap: true},
		{name: "a go.work without a root module", files: withFiles(map[string]string{"go.work": "go 1.27\n\nuse .\n"}), dirty: "src/step.ts", gap: true},
		{name: "a nested module", files: withFiles(map[string]string{"nested/go.mod": "module example.test/nested\n", "nested/n.go": "package nested\n"}), dirty: "src/step.ts", gap: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan := outsideModulePlan(t, test.files, test.prepare, test.dirty)
			if got := hasModulePathGap(plan); got != test.gap {
				t.Fatalf("module path gap = %v, want %v\nunknown=%+v\nselected=%+v", got, test.gap, plan.Unknown, plan.Selected)
			}
			if !test.gap && plan.Scope != affected.ScopeBounded {
				t.Fatalf("scope %s, unknown=%+v", plan.Scope, plan.Unknown)
			}
		})
	}
}

// AFP-V0-900 (V1-5800): the go command ignores testdata, so a Go file there is
// neither a unit nor a gap in a tree without a module.
func TestAFPV0900TestdataGoFileIsNoGapWithoutAModule(t *testing.T) {
	files := outsideModuleTree()
	delete(files, "test/sample-fixture/sample_fixture_test.go")
	files["test/testdata/sample/s.go"] = "package sample\n"
	plan := outsideModulePlan(t, files, nil, "src/step.ts")
	if plan.Scope != affected.ScopeBounded || hasModulePathGap(plan) {
		t.Fatalf("scope %s, unknown=%+v", plan.Scope, plan.Unknown)
	}
}

// AFP-V0-900: a go.mod or go.work in a directory above the root puts the
// root's Go files in a module the plugin cannot name, so the gap stays on
// every plan. One beside the root does not.
func TestAFPV0900ManifestAboveTheRootKeepsTheGap(t *testing.T) {
	for _, test := range []struct {
		name, manifest string
		link, gap      bool
	}{
		{name: "go.mod in the parent", manifest: "go.mod", gap: true},
		{name: "go.work in the parent", manifest: "go.work", gap: true},
		{name: "go.mod two directories up", manifest: "../go.mod", gap: true},
		{name: "a link to nothing", manifest: "go.mod", link: true, gap: true},
		{name: "go.mod in a sibling", manifest: "sibling/go.mod"},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := filepath.Join(t.TempDir(), "parent")
			root := filepath.Join(parent, "repo")
			manifest := filepath.Join(parent, filepath.FromSlash(test.manifest))
			for _, directory := range []string{root, filepath.Dir(manifest)} {
				if err := os.MkdirAll(directory, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if test.link {
				if err := os.Symlink("missing.mod", manifest); err != nil {
					t.Skip(err)
				}
			} else if err := os.WriteFile(manifest, []byte("module example.test/parent\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			plan := outsideModulePlanAt(t, root, outsideModuleTree(), nil, "src/step.ts")
			if got := hasModulePathGap(plan); got != test.gap {
				t.Fatalf("module path gap = %v, want %v; unknown=%+v", got, test.gap, plan.Unknown)
			}
		})
	}
}

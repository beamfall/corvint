package doccorpus

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// webImportRepository commits files to a new repository at root.
func webImportRepository(t *testing.T, root string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	git(t, root, "init", "-q")
	git(t, root, "config", "user.name", "Corpus test")
	git(t, root, "config", "user.email", "corpus@example.invalid")
	for p, data := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "source")
}

// webImportCorpus builds a corpus of the native inputs under scope in a repository holding files.
func webImportCorpus(t *testing.T, files map[string]string, scope string) *Artifact {
	t.Helper()
	root := t.TempDir()
	webImportRepository(t, root, files)
	m, err := Inventory(context.Background(), root, git(t, root, "rev-parse", "HEAD"), scope, "2026-09-19T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	a, err := Build(context.Background(), root, m)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// importsOf maps each relation a file has to the line of its evidence.
func importsOf(a *Artifact, file string) map[string]int {
	out := map[string]int{}
	for _, r := range a.Relations {
		if r.From == "native:file:"+file && r.Type == "imports" {
			out[r.To] = r.Evidence.Anchors[0].Start
		}
	}
	return out
}

func webGapReasons(a *Artifact, file string) []string {
	out := []string{}
	for _, g := range a.Gaps {
		if g.Subject == "native:file:"+file && g.Kind == "not-collected" {
			out = append(out, g.Reason)
		}
	}
	return out
}

var webImportFiles = map[string]string{
	"package.json":          "{\"name\":\"root\",\"dependencies\":{\"react\":\"1\"}}\n",
	"tsconfig.json":         "{\"compilerOptions\":{\"paths\":{\"@lib/*\":[\"./src/*/index.ts\"],\"~out\":[\"./outside/index.ts\"]}}}\n",
	"outside/index.ts":      "export const out = 1\n",
	"src/core/package.json": "{\"name\":\"@lib/core\"}\n",
	"src/core/index.ts":     "export const core = 1\n",
	"src/a.ts":              "export const a = 1\n",
	"src/a.test.ts":         "export const wrong = 1\n",
	"src/b.js":              "export const b = 1\n",
	"src/c.tsx":             "export const c = 1\n",
	"src/d.mjs":             "export const d = 1\n",
	"src/e.ts":              "export type E = 1\n",
	"src/f.ts":              "export const f = 1\n",
	"src/main.ts": "import {\n  a,\n} from './a'\n" + // 1-3
		"export { b } from './b.js'\n" + // 4
		"import './c'\n" + // 5
		"export * from './d.mjs'\n" + // 6
		"import type { E } from './e'\n" + // 7
		"export const lazy = () => import('./f')\n" + // 8
		"import { useState } from 'react'\n" + // 9
		"import { readFile } from 'node:fs'\n" + // 10
		"import { core } from '@lib/core'\n" + // 11
		"import { out } from '~out'\n" + // 12
		"import missing from './missing'\n" + // 13
		"import undeclared from 'undeclared'\n" + // 14
		"export const cjs = require('./a.test')\n" + // 15
		"export const computed = (n: string) => import('./a' + n)\n",
}

// TestDCPV1860WebImportRelations covers each specifier form and each outcome of one importer: a
// file, a package, both, or a gap that names the specifier (DCP-V1-860 to DCP-V1-864, proposed).
func TestDCPV1860WebImportRelations(t *testing.T) {
	t.Parallel()
	a := webImportCorpus(t, webImportFiles, "src")
	want := map[string]int{
		"native:file:src/a.ts": 3, "native:file:src/b.js": 4, "native:file:src/c.tsx": 5,
		"native:file:src/d.mjs": 6, "native:file:src/e.ts": 7, "native:file:src/f.ts": 8,
		"native:package:react": 9, "native:package:node:fs": 10,
		"native:package:@lib/core": 11, "native:file:src/core/index.ts": 11,
	}
	if got := importsOf(a, "src/main.ts"); !maps.Equal(got, want) {
		t.Errorf("relations = %v\nwant %v", got, want)
	}
	// The wrong target control: a corpus that points the import of ./a at the neighbouring file
	// of the same stem is not the wanted one.
	wrong := *a
	wrong.Relations = slices.Clone(a.Relations)
	moved := slices.IndexFunc(wrong.Relations, func(r Relation) bool { return r.ID == "native:imports-file:src/main.ts:./a" })
	if moved < 0 {
		t.Fatal("the import of ./a has no file relation")
	}
	wrong.Relations[moved].To = "native:file:src/a.test.ts"
	if maps.Equal(importsOf(&wrong, "src/main.ts"), want) {
		t.Error("a relation to src/a.test.ts passes for the import of ./a")
	}
	reasons := webGapReasons(a, "src/main.ts")
	wantReasons := []string{
		`1 imported specifiers have no relation to a file, because the imported repository file is not among this provider's collected inputs: "~out"`,
		`2 imported specifiers have no relation, because the import resolver finds neither one repository file nor a declared package: "./missing", "undeclared"`,
		"2 require() or computed import() calls are not read as imports",
	}
	if !slices.Equal(reasons, wantReasons) {
		t.Errorf("gaps = %q\nwant %q", reasons, wantReasons)
	}
	for _, r := range a.Relations {
		if r.Type == "imports" && (len(r.Evidence.Anchors) != 1 || r.Evidence.Anchors[0].Reason != "native TypeScript or JavaScript import declaration" || len(r.Evidence.Limitations) != 1) {
			t.Errorf("%s: evidence %+v", r.ID, r.Evidence)
		}
	}
	for _, s := range a.Subjects {
		if s.ID == "native:package:@lib/core" && (s.Kind != "package" || s.Name != "@lib/core") {
			t.Errorf("package subject %+v", s)
		}
	}
}

// TestDCPV1865WebImportIdentifierClash: a package whose identifier names a Go package or a
// manifest record keeps no relation, so neither record changes and the build stands (DCP-V1-865,
// proposed).
func TestDCPV1865WebImportIdentifierClash(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.mod":           "module example.invalid/clash\n\ngo 1.27.1\n",
		"src/main.go":      "package main\n\nimport \"path\"\n\nvar _ = path.Base\n",
		"src/package.json": "{\"name\":\"app\",\"dependencies\":{\"src\":\"1\"}}\n",
		"src/app.ts":       "import p from 'path'\nimport o from 'os'\n",
	}
	a := webImportCorpus(t, files, "src")
	if got, want := importsOf(a, "src/app.ts"), map[string]int{"native:package:os": 2}; !maps.Equal(got, want) {
		t.Errorf("relations = %v, want %v", got, want)
	}
	if reasons := webGapReasons(a, "src/app.ts"); len(reasons) != 1 || !strings.HasSuffix(reasons[0], `its identifier names another record: "path"`) {
		t.Errorf("gaps = %q", reasons)
	}
	if got, want := importsOf(a, "src/main.go"), map[string]int{"native:package:path": 3}; !maps.Equal(got, want) {
		t.Errorf("Go relations = %v, want %v", got, want)
	}
	used := &webImportIDs{records: map[string]bool{}, manifests: map[string]bool{"native:package:lib:package.json": true}}
	for id, want := range map[string]bool{
		"native:package:lib:package.json": true, "native:package:lib:package.json:derivation": true,
		"native:package:lib": false, "native:package:lib:package.jsonx": false,
	} {
		if used.names(id) != want {
			t.Errorf("names(%s) = %v", id, !want)
		}
	}
}

// TestDCPV1863WebImportWithoutAnchor: an import on a line over the span bound is a gap, not a
// refused build, and one gap names a bounded number of specifiers (DCP-V1-863, proposed).
func TestDCPV1863WebImportWithoutAnchor(t *testing.T) {
	t.Parallel()
	var many strings.Builder
	for i := range webImportGapNames + 3 {
		many.WriteString("import './missing" + strings.Repeat("x", i) + "'\n")
	}
	a := webImportCorpus(t, map[string]string{
		"src/a.ts":    "export const a = 1\n",
		"src/min.js":  "export const first = 1\nimport './a';const s='" + strings.Repeat("x", maxSpanBytes) + "'\n",
		"src/many.ts": many.String(),
	}, "src")
	if got := importsOf(a, "src/min.js"); len(got) != 0 {
		t.Errorf("relations = %v, want none", got)
	}
	if reasons := webGapReasons(a, "src/min.js"); !slices.ContainsFunc(reasons, func(r string) bool {
		return strings.HasPrefix(r, "1 imported specifiers have no relation, because the import line cannot be anchored") && strings.HasSuffix(r, `: "./a"`)
	}) {
		t.Errorf("gaps = %q", reasons)
	}
	if reasons := webGapReasons(a, "src/many.ts"); len(reasons) != 1 || !strings.HasPrefix(reasons[0], "19 imported") || !strings.HasSuffix(reasons[0], " and 3 more") {
		t.Errorf("gaps = %q", reasons)
	}
}

// TestDCPV1861WebImportInAdditionalRepository: an import of an aliased additional repository is
// related to the file of that repository, not to the primary file at the same path (DCP-V1-861,
// proposed).
func TestDCPV1861WebImportInAdditionalRepository(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	app, lib := filepath.Join(parent, "app"), filepath.Join(parent, "lib")
	files := map[string]string{"src/a.ts": "export const a = 1\n", "src/main.ts": "import './a'\n"}
	webImportRepository(t, app, files)
	files["src/main.ts"] = "\nimport './a'\n"
	webImportRepository(t, lib, files)
	m, err := InventoryWorkspace(context.Background(), app, git(t, app, "rev-parse", "HEAD"), []string{"src"}, ManifestSchema, "2026-10-28T00:00:00Z", []WorkspaceRepository{{Alias: "lib", Root: lib, Scopes: []string{"src"}}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := Build(context.Background(), app, m)
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]map[string]int{
		"src/main.ts":     {"native:file:src/a.ts": 1},
		"lib:src/main.ts": {"native:file:lib:src/a.ts": 2},
	} {
		if got := importsOf(a, file); !maps.Equal(got, want) {
			t.Errorf("%s: relations = %v, want %v", file, got, want)
		}
	}
}

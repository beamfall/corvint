package doccorpus

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/contextindex"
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
	// The wrong target control: with src/a.ts gone, the neighbouring file of the same stem is no
	// target of ./a, so the import has a gap; with ./a.test imported instead, it is the target.
	files := maps.Clone(webImportFiles)
	delete(files, "src/a.ts")
	moved := webImportCorpus(t, files, "src")
	delete(want, "native:file:src/a.ts")
	if got := importsOf(moved, "src/main.ts"); !maps.Equal(got, want) {
		t.Errorf("without src/a.ts: relations = %v\nwant %v", got, want)
	}
	if reasons := webGapReasons(moved, "src/main.ts"); !slices.ContainsFunc(reasons, func(r string) bool { return strings.HasSuffix(r, `: "./a", "./missing", "undeclared"`) }) {
		t.Errorf("without src/a.ts: gaps = %q", reasons)
	}
	files["src/main.ts"] = strings.Replace(files["src/main.ts"], "'./a'\n", "'./a.test'\n", 1)
	want["native:file:src/a.test.ts"] = 3
	if got := importsOf(webImportCorpus(t, files, "src"), "src/main.ts"); !maps.Equal(got, want) {
		t.Errorf("importing ./a.test: relations = %v\nwant %v", got, want)
	}
	reasons := webGapReasons(a, "src/main.ts")
	wantReasons := []string{
		`1 imported specifier has no relation to a file, because the imported repository file is not among this provider's collected inputs: "~out"`,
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
}

// TestDCPV1865WebImportRelationClash: two imports whose path and specifier join to the same
// identifier keep the first relation and state a gap for the second, and an identifier over the
// bound is a gap too; neither refuses the corpus (DCP-V1-865, proposed).
func TestDCPV1865WebImportRelationClash(t *testing.T) {
	t.Parallel()
	long := "./" + strings.Repeat("./", 510) + "b"
	a := webImportCorpus(t, map[string]string{
		"package.json":  "{\"name\":\"root\",\"dependencies\":{\"x\":\"1\"}}\n",
		"src/a.ts":      "import 'b.ts:x'\n",
		"src/a.ts:b.ts": "import 'x'\n",
		"src/b.ts":      "export const b = 1\n",
		"src/long.ts":   "import '" + long + "'\n",
	}, "src")
	if got, want := importsOf(a, "src/a.ts"), map[string]int{"native:package:b.ts:x": 1}; !maps.Equal(got, want) {
		t.Errorf("relations = %v, want %v", got, want)
	}
	for _, file := range []string{"src/a.ts:b.ts", "src/long.ts"} {
		if got := importsOf(a, file); len(got) != 0 {
			t.Errorf("%s: relations = %v, want none", file, got)
		}
		reasons := webGapReasons(a, file)
		if len(reasons) != 1 || !strings.HasPrefix(reasons[0], "1 imported specifier has no relation, because the import line cannot be anchored or the relation has no usable identifier: ") {
			t.Errorf("%s: gaps = %q", file, reasons)
		}
		if len(reasons) == 1 && file == "src/long.ts" && !strings.HasSuffix(reasons[0], `: "`+long[:128]+`..."`) {
			t.Errorf("%s: the gap does not cut the name at 128 bytes: %q", file, reasons)
		}
	}
	if slices.ContainsFunc(a.Subjects, func(s Subject) bool { return s.ID == "native:package:x" }) {
		t.Error("the import without a relation left a package subject")
	}
}

// TestDCPV1865WebImportGoRelationClash: an import whose relation would take the identifier of a Go
// import's relation is a gap, and the Go relation stays (DCP-V1-865, proposed).
func TestDCPV1865WebImportGoRelationClash(t *testing.T) {
	t.Parallel()
	a := webImportCorpus(t, map[string]string{
		"src/a.ts":      "import 'm.go:x'\n",
		"src/a.ts:m.go": "package m\n\nimport \"x\"\n",
	}, "src")
	if got, want := importsOf(a, "src/a.ts:m.go"), map[string]int{"native:package:x": 3}; !maps.Equal(got, want) {
		t.Errorf("Go relations = %v, want %v", got, want)
	}
	reasons := webGapReasons(a, "src/a.ts")
	if len(importsOf(a, "src/a.ts")) != 0 || len(reasons) != 1 || !strings.HasSuffix(reasons[0], `the relation has no usable identifier: "m.go:x"`) {
		t.Errorf("relations %v, gaps %q", importsOf(a, "src/a.ts"), reasons)
	}
	if got := webBoundGaps(a); len(got) != 0 {
		t.Errorf("the clash refused the first compile: %q", got)
	}
}

// TestDCPV1865WebImportInventoryClash: a package import spelled like the subject or claim the
// repository inventory derives from a package.json, go.mod or gemspec is a gap, and the inventory
// record is the one a corpus without the import has (DCP-V1-865, proposed).
func TestDCPV1865WebImportInventoryClash(t *testing.T) {
	t.Parallel()
	taken := []string{"lib:go.mod", "lib:lib.gemspec", "lib:package.json", "lib:package.json:derivation"}
	build := func(main string) *Artifact {
		parent := t.TempDir()
		app, lib := filepath.Join(parent, "app"), filepath.Join(parent, "lib")
		webImportRepository(t, app, map[string]string{"src/main.ts": main})
		webImportRepository(t, lib, map[string]string{
			"go.mod":       "module example.invalid/lib\n\ngo 1.27.1\n",
			"package.json": "{\n  \"name\": \"@example/ui\",\n  \"version\": \"1.0.0\"\n}\n",
			"lib.gemspec":  "Gem::Specification.new do |spec|\n  spec.name = \"lib\"\nend\n",
		})
		m, err := InventoryWorkspace(context.Background(), app, git(t, app, "rev-parse", "HEAD"), []string{"src"}, ManifestSchema, "2026-10-28T00:00:00Z", []WorkspaceRepository{{Alias: "lib", Root: lib, Scopes: []string{"go.mod", "lib.gemspec", "package.json"}}})
		if err != nil {
			t.Fatal(err)
		}
		m.RepositoryInventory = &RepositoryInventory{Repositories: []RepositoryDeclaration{{Repository: "lib", Name: "shared-lib"}}}
		a, err := Build(context.Background(), app, m)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	main := "import 'lib:other'\n"
	for _, name := range taken {
		main += "import '" + name + "'\n"
	}
	a, plain := build(main), build("export const none = 1\n")
	if got, want := importsOf(a, "src/main.ts"), map[string]int{"native:package:lib:other": 1}; !maps.Equal(got, want) {
		t.Errorf("relations = %v, want %v", got, want)
	}
	if reasons := webGapReasons(a, "src/main.ts"); len(reasons) != 1 || !strings.HasPrefix(reasons[0], "4 imported specifiers have ") ||
		!strings.HasSuffix(reasons[0], `another record: "lib:go.mod", "lib:lib.gemspec", "lib:package.json", "lib:package.json:derivation"`) {
		t.Errorf("gaps = %q", reasons)
	}
	records := func(a *Artifact) (out []string) {
		for _, s := range a.Subjects {
			if strings.HasPrefix(s.ID, "native:package:") && s.ID != "native:package:lib:other" {
				out = append(out, s.ID+" "+s.Kind+" "+s.Name)
			}
		}
		for _, claim := range a.Claims {
			if strings.HasPrefix(claim.ID, "native:package:") {
				out = append(out, claim.ID+" "+claim.Text)
			}
		}
		return out
	}
	if got, want := records(a), records(plain); len(want) < 6 || !slices.Equal(got, want) {
		t.Errorf("inventory records = %q\nwant %q", got, want)
	}
}

// TestDCPV1864WebImportFileTypes: a file whose imports the index records but no relation reads
// says so, and a file of that type without imports has no gap (DCP-V1-860, DCP-V1-864, proposed).
func TestDCPV1864WebImportFileTypes(t *testing.T) {
	t.Parallel()
	files := map[string]string{"src/x.ts": "export const x = 1\n", "src/none.mts": "export const n = 1\n"}
	for _, extension := range []string{".mts", ".cts"} {
		files["src/main"+extension] = "import { x } from './x'\n"
	}
	for _, extension := range []string{".vue", ".svelte"} {
		files["src/main"+extension] = "<script>\nimport { x } from './x'\n</script>\n"
	}
	a := webImportCorpus(t, files, "src")
	want := []string{`1 imported specifier has no relation, because the imports of this file type are not read as evidence: "./x"`}
	for _, extension := range []string{".mts", ".cts", ".vue", ".svelte"} {
		if got := importsOf(a, "src/main"+extension); len(got) != 0 {
			t.Errorf("main%s: relations = %v, want none", extension, got)
		}
		if got := webGapReasons(a, "src/main"+extension); !slices.Equal(got, want) {
			t.Errorf("main%s: gaps = %q, want %q", extension, got, want)
		}
	}
	if got := webGapReasons(a, "src/none.mts"); len(got) != 0 {
		t.Errorf("none.mts: gaps = %q, want none", got)
	}
}

// TestDCPV1864WebImportComputed: a computed import that starts with a literal is one gap, the
// count of unread calls, not a second one that calls the literal unresolved (DCP-V1-864, proposed).
func TestDCPV1864WebImportComputed(t *testing.T) {
	t.Parallel()
	a := webImportCorpus(t, map[string]string{"src/a.ts": "export const load = (n: string) => import('./x/' + n)\n"}, "src")
	if got, want := webGapReasons(a, "src/a.ts"), []string{"1 require() or computed import() call is not read as an import"}; !slices.Equal(got, want) {
		t.Errorf("gaps = %q, want %q", got, want)
	}
}

// webBoundGaps are the reasons of the gaps that state a web import bound.
func webBoundGaps(a *Artifact) (out []string) {
	for _, g := range a.Gaps {
		if g.Subject == "native:web-imports" && g.Kind == "not-collected" {
			out = append(out, g.Reason)
		}
	}
	return out
}

// webImportCompiler is a compiler at the point where every record but the web imports is known.
func webImportCompiler(t *testing.T, files map[string]string) *compiler {
	t.Helper()
	root := t.TempDir()
	webImportRepository(t, root, files)
	m, err := Inventory(context.Background(), root, git(t, root, "rev-parse", "HEAD"), "src", "2026-09-19T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	c := &compiler{root: root, manifest: m, indexes: map[string]*contextindex.Index{}, sources: map[string]contextindex.Source{}, artifact: &Artifact{}}
	for _, step := range []func() error{
		func() error { return c.pin(context.Background()) },
		func() error { return c.native(m.Providers[0]) },
		func() error { return c.nativeImports(m.Providers[0]) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

// TestDCPV1866WebImportRecordBound: at the relation bound the imports that do not fit are one
// counted gap naming the schema 2 manifest, and every relation already there stays. The same
// corpus builds in both schemas: schema 1 without web imports, because its output bound refuses
// them, and schema 2 with every one (DCP-V1-866, proposed).
func TestDCPV1866WebImportRecordBound(t *testing.T) {
	t.Parallel()
	const importers, targets = 420, 10
	files := map[string]string{"go.mod": "module example.invalid/bound\n\ngo 1.27.1\n", "src/z.go": "package main\n\nimport \"path\"\n\nvar _ = path.Base\n"}
	var imports strings.Builder
	for i := range targets {
		fmt.Fprintf(&imports, "import './t%d'\n", i)
		files[fmt.Sprintf("src/t%d.ts", i)] = "export const t = 1\n"
	}
	for i := range importers {
		files[fmt.Sprintf("src/a%03d.ts", i)] = imports.String()
	}
	goRelations := map[string]int{"native:package:path": 3}
	c := webImportCompiler(t, files)
	c.webImports()
	if got := importsOf(c.artifact, "src/z.go"); len(c.artifact.Relations) != MaxRecords || !maps.Equal(got, goRelations) {
		t.Errorf("%d relations, want the bound %d; Go relations = %v", len(c.artifact.Relations), MaxRecords, got)
	}
	// 4,095 fit beside the Go relation: 409 importers and 5 imports of the next.
	want := []string{`web import bound: record bound 4096 records (corvint-corpus-input/1) reached; related 4095 of 4200 imports that name a file or a package, 105 dropped, the first "./t5" of src/a409.ts; a corvint-corpus-input/2 manifest raises the record and output bounds`}
	if got := webBoundGaps(c.artifact); !slices.Equal(got, want) {
		t.Errorf("gaps = %q\nwant %q", got, want)
	}
	for schema, related := range map[string]int{ManifestSchema: 0, ManifestSchemaV2: importers * targets} {
		m, err := InventoryScopes(context.Background(), c.root, c.manifest.Scopes[0].Revision, []string{"src"}, schema, "2026-09-19T00:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		a, err := Build(context.Background(), c.root, m)
		if err != nil {
			t.Fatal(err)
		}
		if got := importsOf(a, "src/z.go"); len(a.Relations) != related+1 || !maps.Equal(got, goRelations) {
			t.Errorf("%s: %d relations, want %d; Go relations = %v", schema, len(a.Relations), related+1, got)
		}
		if got := webBoundGaps(a); len(got) == 1 != (related == 0) {
			t.Errorf("%s: gaps %q", schema, got)
		}
	}
}

// TestDCPV1866WebImportSubjectBound: a package subject that does not fit costs only its own
// import; an import of a file beside it keeps its relation (DCP-V1-866, proposed).
func TestDCPV1866WebImportSubjectBound(t *testing.T) {
	t.Parallel()
	c := webImportCompiler(t, map[string]string{"src/x.ts": "export const x = 1\n", "src/a.ts": "import 'node:fs'\nimport 'node:path'\nimport './x'\n"})
	for i := len(c.artifact.Subjects); i < MaxRecords-1; i++ {
		c.artifact.Subjects = append(c.artifact.Subjects, Subject{ID: fmt.Sprintf("native:filler:%d", i)})
	}
	c.webImports()
	if got, want := importsOf(c.artifact, "src/a.ts"), map[string]int{"native:package:node:fs": 1, "native:file:src/x.ts": 3}; !maps.Equal(got, want) {
		t.Errorf("relations = %v, want %v", got, want)
	}
	if got := webBoundGaps(c.artifact); len(c.artifact.Subjects) != MaxRecords || len(got) != 1 || !strings.Contains(got[0], `related 2 of 3 imports that name a file or a package, 1 dropped, the first "node:path" of src/a.ts`) {
		t.Errorf("%d subjects, gaps %q", len(c.artifact.Subjects), got)
	}
}

// TestDCPV1866WebImportRefusedCorpus: a corpus that only its web imports put over the output bound
// builds without them, states why with the count, and keeps the bytes of every other record; a
// refusal web imports do not cause keeps its text (DCP-V1-866, proposed).
func TestDCPV1866WebImportRefusedCorpus(t *testing.T) {
	// Not parallel: BuildsForTest counts every compile of the package.
	var imports strings.Builder
	for i := range 100 {
		// ./././x, a different spelling of ./x on each line.
		fmt.Fprintf(&imports, "import '%sx'\n", strings.Repeat("./", 200+i))
	}
	files := map[string]string{"src/x.ts": "export const x = 1\n", "src/r.ts": "require('./x')\n"}
	for i := range 40 {
		files[fmt.Sprintf("src/a%02d.ts", i)] = imports.String()
	}
	root := t.TempDir()
	webImportRepository(t, root, files)
	m, err := Inventory(context.Background(), root, git(t, root, "rev-parse", "HEAD"), "src", "2026-09-19T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	before := BuildsForTest()
	a, err := Build(context.Background(), root, m)
	if err != nil {
		t.Fatal(err)
	}
	if got := BuildsForTest() - before; got != 2 {
		t.Errorf("%d compiles, want 2", got)
	}
	want := []string{"web import bound: the compile with web imports was refused (corpus-refused: output bound exceeded); none of the 4000 imported specifiers of 40 files has a relation; 1 require() or computed import() call is not read as an import; a corvint-corpus-input/2 manifest raises the record and output bounds"}
	if got := webBoundGaps(a); len(a.Relations) != 0 || !slices.Equal(got, want) {
		t.Errorf("%d relations, gaps %q\nwant %q", len(a.Relations), got, want)
	}
	// Every file and the declaration of x.
	if len(a.Subjects) != len(files)+1 || len(a.Gaps) != 1 {
		t.Errorf("%d subjects and %d gaps, want %d and one", len(a.Subjects), len(a.Gaps), len(files)+1)
	}
	owned := maps.Clone(ownedSources)
	owned["src/app.ts"] = "import './x'\n"
	root, m = ownedSourceCorpus(t, owned, []string{"src/report.py"}, false)
	m = rewriteOwnedProvider(t, root, m, func(r *ProviderRecord) {
		r.Relations = append(r.Relations, Relation{"adapter:broken", "adapter:owner", "adapter:absent", "depends_on", "adapter", r.Subjects[0].Evidence})
		r.Capabilities = append(r.Capabilities, CapabilityDeclaration{"relations", "present", "fixture relations"})
	})
	if _, err := Build(context.Background(), root, m); err == nil || err.Error() != "corpus-refused: relationship target missing" {
		t.Errorf("err = %v, want the refusal of the supplied relation", err)
	}
}

// TestDCPV1866WebImportNoRoomForGap: a corpus that fits under the output bound by less than the web
// import gap takes is refused once a file imports something, and the refusal names web imports and
// the schema 2 manifest. Without an import the refusal keeps its text (DCP-V1-866, proposed).
func TestDCPV1866WebImportNoRoomForGap(t *testing.T) {
	t.Parallel()
	build := func(main string, padding int) (*Artifact, error) {
		texts := []string{}
		for ; padding > 0; padding -= 60000 {
			texts = append(texts, strings.Repeat("a", min(padding, 60000)))
		}
		files := map[string]string{"src/notes.md": "# Notes\n", "src/x.ts": "export {}\n", "src/main.ts": main}
		root, m := ownedSourceCorpus(t, files, []string{"src/notes.md"}, false, texts...)
		return Build(context.Background(), root, m)
	}
	const plain, rough = "export {}\n", 4080001 // 68 whole claims and one of a byte
	a, err := build(plain, rough)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := Encode(a)
	if err != nil {
		t.Fatal(err)
	}
	// The padding that leaves 100 bytes, which must not open another claim.
	full := rough + MaxBytes - 100 - len(encoded)
	if full/60000 != rough/60000 {
		t.Fatalf("the corpus has %d bytes, too far from the bound", len(encoded))
	}
	if _, err := build(plain, full); err != nil {
		t.Fatalf("the corpus without imports: %v", err)
	}
	const refused = "corpus-refused: output bound exceeded"
	if _, err := build("import './x'\n", full); err == nil || err.Error() != refused+", also with the web imports left out and one gap in their place; a corvint-corpus-input/2 manifest raises the record and output bounds" {
		t.Errorf("err = %v, want the bound, web imports and the schema 2 manifest", err)
	}
	if _, err := build(plain, full+200); err == nil || err.Error() != refused {
		t.Errorf("err = %v, want %s", err, refused)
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
		return strings.HasPrefix(r, "1 imported specifier has no relation, because the import line cannot be anchored") && strings.HasSuffix(r, `: "./a"`)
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

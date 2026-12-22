package contextindex

import (
	"maps"
	"testing"
)

// TestDCPV1863WebImportStatements places every import form at the line of its quoted specifier and
// counts the calls that name no module (DCP-V1-863, DCP-V1-864, proposed).
func TestDCPV1863WebImportStatements(t *testing.T) {
	t.Parallel()
	source := "// import x from './comment'\n" +
		"const text = \"from './string'\"\n" +
		"import {\n  one,\n  two,\n} from './multi'\n" + // 3-6
		"export { three } from './re-export'\n" + // 7
		"export * from './star'\n" + // 8
		"import './effect'\n" + // 9
		"import type { T } from './types'\n" + // 10
		"const lazy = () => import('./dynamic')\n" + // 11
		"const opts = import('./attributes', { with: {} })\n" + // 12
		"import again from './multi'\n" + // 13
		"import longer from './multi/longer'\n" + // 14
		"const cjs = require('./common')\n" + // 15
		"loader.require('./method')\n" +
		"import('./prefix/' + name)\n" +
		"import(`./template`)\n" +
		"import(name)\n" +
		"const base = import.meta.url\n"
	lines, unrecorded := WebImportStatements(source)
	want := map[string]int{
		"./multi": 6, "./re-export": 7, "./star": 8, "./effect": 9, "./types": 10,
		"./dynamic": 11, "./attributes": 12, "./multi/longer": 14,
	}
	if !maps.Equal(lines, want) {
		t.Errorf("lines = %v, want %v", lines, want)
	}
	if unrecorded != 4 {
		t.Errorf("unrecorded = %d, want the require, the concatenation, the template and the variable", unrecorded)
	}
	recorded, _ := webImports(source)
	for specifier := range lines {
		if _, ok := recorded[specifier]; !ok {
			t.Errorf("%s has a line but the index does not record it", specifier)
		}
	}
}

// TestDCPV1862WebImportPackage: a specifier is a package import when it resolves to a package, or
// to a file of the workspace package that declares its name; a file that only shadows the name is
// not (DCP-V1-862, proposed).
func TestDCPV1862WebImportPackage(t *testing.T) {
	files := map[string]string{
		"package.json":                `{"name":"root","dependencies":{"react":"1","@scope/dep":"1","shadowed":"1"}}`,
		"tsconfig.json":               `{"compilerOptions":{"baseUrl":".","paths":{"@lib/*":["packages/*/src"],"shadowed":["src/shim.ts"]}}}`,
		"packages/core/package.json":  `{"name":"@lib/core"}`,
		"packages/core/src/index.ts":  "export const core = 1\n",
		"packages/other/package.json": `{"name":"@lib/renamed"}`,
		"packages/other/src/index.ts": "export const other = 1\n",
		"src/shim.ts":                 "export const shim = 1\n",
		"src/app.ts":                  "import '@lib/core'\n",
	}
	_, resolver := webResolverFor(t, files)
	for specifier, want := range map[string]struct{ target, name string }{
		"react":          {"", "react"},
		"react/client":   {"", "react"},
		"@scope/dep/sub": {"", "@scope/dep"},
		"node:fs":        {"", "node:fs"},
		"fs":             {"", "fs"},
		"@lib/core":      {"packages/core/src/index.ts", "@lib/core"},
		"@lib/other":     {"packages/other/src/index.ts", ""},
		"shadowed":       {"src/shim.ts", ""},
		"./shim":         {"src/shim.ts", ""},
		"./missing":      {"", ""},
		"undeclared":     {"", ""},
	} {
		resolution := resolver.Resolve("src/app.ts", specifier)
		name, ok := resolver.Package("src/app.ts", specifier, resolution)
		if resolution.Target != want.target || ok != (want.name != "") || ok && name != want.name {
			t.Errorf("%s: target %q package %q %v, want target %q package %q", specifier, resolution.Target, name, ok, want.target, want.name)
		}
	}
}

package contextindex

import (
	"fmt"
	"maps"
	"strings"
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

// TestDCPV1864WebImportForms: every form is either read, by the index and with a line, or counted
// as unread, so none is dropped without a trace; a declaration or a member that is only spelled
// like a call is neither (DCP-V1-860, DCP-V1-864, proposed).
func TestDCPV1864WebImportForms(t *testing.T) {
	t.Parallel()
	read := map[string]int{"./x": 1}
	for _, c := range []struct {
		source string
		lines  map[string]int
		unread int
	}{
		// A statement that ends without a semicolon hands the next one its keyword.
		{"export { a }\nimport './x'", map[string]int{"./x": 2}, 0},
		{"export {}\nimport './x'", map[string]int{"./x": 2}, 0},
		{"export default class A {}\nimport './x'", map[string]int{"./x": 2}, 0},
		{"export default foo\nimport './x'", map[string]int{"./x": 2}, 0},
		{"export default a\nimport('./x').then(f)", map[string]int{"./x": 2}, 0},
		{"export default import('./x')", read, 0},
		{"export { a }\nexport { b }\nexport * from './x'", map[string]int{"./x": 3}, 0},
		{"import { import as a } from './x'", read, 0},
		{"export { default as import } from './x'", read, 0},
		{"export { default as import, export as b } from './x'", read, 0},
		{"import(import('./x'))", read, 1},
		// So does one that ends with the block around it, whose brace is no clause brace.
		{"declare global {\n  export {}\n}\nimport './x'", map[string]int{"./x": 4}, 0},
		{"declare module '*.css' {\n  const c: string\n  export default c\n}\nimport './x'", map[string]int{"./x": 5}, 0},
		{"namespace N { export interface A {} }\nimport './x'", map[string]int{"./x": 2}, 0},
		{"namespace N { namespace M { export {} } }\nexport { 'a' as b } from './x'", map[string]int{"./x": 2}, 0},
		{"namespace N { export {} }\nimport('./x')", map[string]int{"./x": 2}, 0},
		{"namespace N { export {} }\nclass A { static { import('./x') } }", map[string]int{"./x": 2}, 0},
		{"namespace N { export {} }\nnamespace M { namespace O { import './x' } }", map[string]int{"./x": 2}, 0},
		{"{ export { a as 'from' } }\nimport './x'", map[string]int{"./x": 2}, 0},
		{"{ export let from }\nimport './x'", map[string]int{"./x": 2}, 0},
		// A call inside the braces an export opens is a call, not a clause name.
		{"export class A { static { import('./x') } }", read, 0},
		{"export {}\n{ import('./x') }", map[string]int{"./x": 2}, 0},
		{"export class A { static { import(name) } }", nil, 1},
		// as renames only in braces and after a star.
		{"export default as\nimport './x'", map[string]int{"./x": 2}, 0},
		{"export * as import from './x'", read, 0},
		// A quoted export name is a clause word, not a specifier.
		{"import { \"a-b\" as x } from './x'", read, 0},
		{"export { x as \"a-b\" } from './x'", read, 0},
		{"export * as \"a-b\" from './x'", read, 0},
		{"export { 'a' as 'from' } from './x'", read, 0},
		// Calls in a template substitution, at any depth, are counted, never read.
		{"`${await import('./x')} ${require('./x')}`", nil, 2},
		{"`${`${import('./x')}`}`", nil, 1},
		{"`${import('./x')", nil, 1},
		{"f(`${a}`, import('./x'), `${b}`)", read, 0},
		{"import(`${require('./y')}`)", nil, 2},
		// Reached through module, or spread, a call still imports.
		{"module.require('./x')", nil, 1},
		{"a.module.require('./x')", nil, 0},
		{"[...require('./x')]", nil, 1},
		{"f(...import('./x'))", nil, 1},
		{"import a = require('./x')", nil, 1},
		{"new require('./x')", nil, 1},
		{"if (require('./x')) { a }", nil, 1},
		{"const a = b ? require('./x') : c", nil, 1},
		{"class A extends require(name) {}", nil, 1},
		{"class A extends module.require(name) {}", nil, 1},
		{"require('./x'", nil, 1},
		{"import('./x'", nil, 1},
		{"import('./x' + a, b)", nil, 1},
		// Declarations and members are no calls.
		{"function require(id) { return id }", nil, 0},
		{"function require(id)\n{ return id }", nil, 0},
		{"declare function require(id: string): string", nil, 0},
		{"class A { require(y) {} import(z) {} }", nil, 0},
		{"class A { a = 1; static async require(y) {} }", nil, 0},
		{"interface A { require(y: string): string }", nil, 0},
		{"interface A { static import(y: string): string }", nil, 0},
		{"this.#require('./x')", nil, 0},
		{"this.#import('./x')", nil, 0},
		{"this.import('./x')", nil, 0},
		{"class A { #import(a) {} }", nil, 0},
	} {
		lines, unread := WebImportStatements(c.source)
		if !maps.Equal(lines, c.lines) || unread != c.unread {
			t.Errorf("%s\nlines %v unread %d, want %v and %d", c.source, lines, unread, c.lines, c.unread)
		}
		recorded, _ := webImports(c.source)
		for specifier := range c.lines {
			if _, ok := recorded[specifier]; !ok {
				t.Errorf("%s\nthe index does not record %s", c.source, specifier)
			}
		}
		// With no call to count, a specifier without a line would be an import no one can explain.
		if c.unread == 0 && len(recorded) != len(c.lines) {
			t.Errorf("%s\nthe index records %v, want only %v", c.source, recorded, c.lines)
		}
	}
	// A type-only export no longer lends its type to the import that follows it, and a statement
	// word that is only a name keeps the type of its own statement.
	for source, want := range map[string]bool{
		"export type { A }\nimport x from './x'":              false,
		"export { A }\nimport type { X } from './x'":          true,
		"namespace N { export {} }\nimport type X from './x'": true,
		"export type * as import from './x'":                  true,
		"import type { import as a } from './x'":              true,
	} {
		if kinds, _ := WebImportKinds(source); kinds["./x"] != want {
			t.Errorf("%s: type-only %v, want %v", source, kinds["./x"], want)
		}
	}
}

// TestDCPV1864WebRegexScanIsLinear counts the characters failed regex scans read: a line of `(/[`
// opens a regex at every third character and none closes, so scanning each to the line's end grew
// with the square of the line (DCP-V1-864, proposed).
func TestDCPV1864WebRegexScanIsLinear(t *testing.T) {
	t.Parallel()
	for _, unit := range []string{"(/[", "(/", "(/\\", "(/[]", "(/[\\]", "`${(/[", "(/é"} {
		text := strings.Repeat(unit, 20000)
		lexer := &webLexer{text: text}
		for _, ok := lexer.next(); ok; _, ok = lexer.next() {
		}
		if limit := 8 * len(text); lexer.regexWork > limit {
			t.Errorf("%q repeated: %d characters read for %d bytes, want at most %d", unit, lexer.regexWork, len(text), limit)
		}
	}
}

// TestDCPV1864WebRegexMarksKeepEveryAnswer compares the marked scan with a fresh scan of the same
// offset over every short text of the characters that matter (DCP-V1-864, proposed).
func TestDCPV1864WebRegexMarksKeepEveryAnswer(t *testing.T) {
	t.Parallel()
	const alphabet = "/[]\\a\n"
	const length = 6
	total := 1
	for range length {
		total *= len(alphabet)
	}
	for n := range total {
		body := make([]byte, length)
		for i := range body {
			body[i] = alphabet[n%len(alphabet)]
			n /= len(alphabet)
		}
		lexer := &webLexer{text: string(body)}
		for position := range body {
			end, ok := lexer.regexBodyEnd(position)
			fresh := &webLexer{text: string(body)}
			if wantEnd, want := fresh.regexBodyEnd(position); ok != want || end != wantEnd {
				t.Fatalf("%q at %d: %d %v, a fresh scan gives %d %v", body, position, end, ok, wantEnd, want)
			}
		}
	}
}

// TestDCPV1862WebImportPackageReadsEachManifestOnce: every import of a workspace package asks for
// the name of the same package.json, which is parsed once (DCP-V1-862, proposed).
func TestDCPV1862WebImportPackageReadsEachManifestOnce(t *testing.T) {
	files := map[string]string{
		"package.json":          `{"name":"root"}`,
		"tsconfig.json":         `{"compilerOptions":{"paths":{"@app/*":["./app/*.ts"]}}}`,
		"app/package.json":      `{"name":"@app/core"}`,
		"other/package.json":    `{"name":"other"}`,
		"src/main.ts":           "export const main = 1\n",
		"unnamed/package.json":  `[]`,
		"unnamed/lib/index.ts":  "export const unnamed = 1\n",
		"app/more/package.json": `{"name":"@app/more"}`,
		"app/more/index.ts":     "export const more = 1\n",
	}
	for i := range 5 {
		files[fmt.Sprintf("app/m%d.ts", i)] = "export const m = 1\n"
	}
	_, resolver := webResolverFor(t, files)
	for range 2 {
		for i := range 5 {
			specifier := fmt.Sprintf("@app/m%d", i)
			resolution := resolver.Resolve("src/main.ts", specifier)
			if resolution.State != WebImportRepository {
				t.Fatalf("%s does not resolve: %+v", specifier, resolution)
			}
			if name, ok := resolver.Package("src/main.ts", specifier, resolution); ok {
				t.Fatalf("%s names package %q", specifier, name)
			}
		}
		for _, target := range []string{"unnamed/lib/index.ts", "app/more/index.ts"} {
			_, ok := resolver.Package("src/main.ts", "@app/more", WebImportResolution{State: WebImportRepository, Target: target})
			if want := target == "app/more/index.ts"; ok != want {
				t.Fatalf("%s: package %v, want %v", target, ok, want)
			}
		}
	}
	if len(resolver.packages) != 3 || resolver.packageReads != 3 {
		t.Errorf("%d manifests read %d times, want 3 read once each", len(resolver.packages), resolver.packageReads)
	}
}

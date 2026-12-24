// SPDX-License-Identifier: Apache-2.0
package typescript

import (
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// webProject is a small Vitest project in the shape of beamfall-web (V1-5801): a component with
// an apostrophe in JSX text, a generated module that imports a JSON catalog, a declaration file
// for a script, and one module only its own test imports.
func webProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "package.json", `{"name":"web","devDependencies":{"vitest":"3.0.0"}}`)
	write(t, root, "locales/en.json", `{"title":"Live TV"}`)
	write(t, root, "script/catalogs.d.mts", "export interface Catalog { readonly locale: string }\n"+
		"export const LOCALES: readonly string[]\nexport function render(catalog: Catalog): string\n")
	write(t, root, "src/shared/catalogs.ts", "import en from '../../locales/en.json' with { type: 'json' }\nexport const catalogs = { en }\n")
	write(t, root, "src/shared/catalogs.test.ts", "import { test } from 'vitest'\nimport { catalogs } from './catalogs'\ntest('catalogs', () => catalogs)\n")
	write(t, root, "src/shared/pendingStepUp.ts", "export const pending = 1\n")
	write(t, root, "src/shared/pendingStepUp.test.ts", "import { test } from 'vitest'\nimport { pending } from './pendingStepUp'\ntest('pending', () => pending)\n")
	write(t, root, "src/app/Surface.tsx", surfaceSource("server's 5,000-channel limit.", "'Guide window is partial.'"))
	write(t, root, "src/app/Surface.test.tsx", "import { test } from 'vitest'\nimport { Surface } from './Surface'\ntest('surface', () => <Surface />)\n")
	return root
}

func surfaceSource(text, literal string) string {
	return "import { catalogs } from '../shared/catalogs'\n" +
		"export function Surface() {\n  return <div>\n" +
		"    {catalogs.en && <p role=\"status\">This lineup is partial at the " + text + "</p>}\n" +
		"    <strong>{" + literal + "}</strong>\n  </div>\n}\n"
}

func selected(plan affected.Plan) string { return strings.Join(plan.SelectedTests(), " ") }

// AFP-V0-902..904: the three classes of a beamfall-web layout raise nothing, so a one-line change
// selects the one test that imports the module.
func TestWebProjectShapeNarrows_AFPV0902(t *testing.T) {
	root := webProject(t)
	if result := unitsOf(t, root); len(result.Frontier) != 0 {
		t.Fatalf("frontier=%v", result.Frontier)
	}
	plan := buildPlan(t, root, "src/shared/pendingStepUp.ts")
	if plan.Scope != affected.ScopeBounded || selected(plan) != "src/shared/pendingStepUp.test.ts" {
		t.Fatalf("scope=%s selected=%s unknown=%v", plan.Scope, selected(plan), plan.Unknown)
	}
}

// AFP-V0-902: a declaration file that names a module, does not tokenize or is no `.d.mts` or
// `.d.cts` file keeps the unparsed-source frontier, and a changed declaration file stays an
// unowned dirty path.
func TestImportFreeDeclarationFile_AFPV0902(t *testing.T) {
	const declaration = "export interface A { readonly b: string }\nexport const c: string\n"
	for name, tc := range map[string]struct {
		file, body string
		held       bool
	}{
		"module declaration":   {"script/a.d.mts", declaration, false},
		"commonjs declaration": {"script/a.d.cts", declaration, false},
		"module source":        {"script/a.mts", declaration, true},
		"commonjs source":      {"script/a.cts", declaration, true},
		"import":               {"script/a.d.mts", "import type { P } from '../src/shared/pendingStepUp'\nexport const c: P\n", true},
		"re-export":            {"script/a.d.mts", "export * from '../src/shared/pendingStepUp.js'\n", true},
		"import type query":    {"script/a.d.mts", "export const c: typeof import('../src/shared/pendingStepUp')\n", true},
		"reference directive":  {"script/a.d.mts", "/// <reference path=\"../src/shared/pendingStepUp.ts\" />\nexport const c: string\n", true},
		"type reference":       {"script/a.d.mts", "/// <reference types=\"node\" />\nexport const c: string\n", true},
		"module augmentation":  {"script/a.d.mts", "declare module '../src/shared/pendingStepUp' { export const c: string }\n", true},
		"AMD dependency":       {"script/a.d.mts", "/// <amd-dependency path=\"../src/shared/pendingStepUp\" />\nexport const c: string\n", true},
		"commented module":     {"script/a.d.mts", "declare module /*c*/ '../src/shared/pendingStepUp' { export const c: string }\n", true},
		"unterminated string":  {"script/a.d.mts", "export const c: 'open\n", true},
		"not text":             {"script/a.d.mts", "export const c: string\n\xff\xfe", true},
	} {
		root := webProject(t)
		write(t, root, tc.file, tc.body)
		if got := frontierAt(unitsOf(t, root), FrontierUnparsedSource, tc.file); got != tc.held {
			t.Errorf("%s: held=%t, want %t", name, got, tc.held)
		}
	}
	plan := buildPlan(t, webProject(t), "script/catalogs.d.mts")
	if plan.Scope != affected.ScopeUnknown || len(plan.Unknown) != 1 || plan.Unknown[0].Reason != affected.UnknownUnownedDirtyPath {
		t.Fatalf("scope=%s unknown=%v", plan.Scope, plan.Unknown)
	}
}

// AFP-V0-903: only an apostrophe that no program can place there is JSX text. A real unterminated
// string, a quote a literal may start at, a double quote and an apostrophe with module loading
// after it keep the unparsed-source frontier.
func TestJSXTextApostrophe_AFPV0903(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		held bool
	}{
		"possessive":           {surfaceSource("server's limit", "'x'"), false},
		"two in one run":       {surfaceSource("server's guide isn't whole", "'x'"), false},
		"across lines":         {surfaceSource("owner\n      doesn't have\n      a server's guide", "'x'"), false},
		"after an expression":  {surfaceSource("{'big'} server's limit", "'x'"), false},
		"unterminated string":  {"export const a = <p>x</p>\nexport const b = 'open\n", true},
		"keyword before":       {surfaceSource("import from' limit", "'x'"), true},
		"spaced quote":         {surfaceSource("server 'main limit", "'x'"), true},
		"double quote":         {surfaceSource("5\" limit", "'x'"), true},
		"code between braces":  {"export const a = { b: c'd }\n", true},
		"load after the quote": {surfaceSource("server's limit", "'x'") + "export const late = () => import('./late')\n", true},
		"unstable mock after":  {surfaceSource("server's limit", "'x'") + "jest.unstable_mockModule('./late', () => ({}))\n", true},
		"mock after the quote": {surfaceSource("server's limit", "'x'") + "vi.mock('./late')\n", true},
	} {
		root := webProject(t)
		write(t, root, "src/app/Surface.tsx", tc.body)
		if got := frontierAt(unitsOf(t, root), FrontierUnparsedSource, "src/app/Surface.tsx"); got != tc.held {
			t.Errorf("%s: held=%t, want %t", name, got, tc.held)
		}
	}
	root := webProject(t)
	write(t, root, "src/app/Surface.ts", "export const a = b'c\n")
	if !frontierAt(unitsOf(t, root), FrontierUnparsedSource, "src/app/Surface.ts") {
		t.Error("a source that holds no JSX dropped its frontier")
	}
}

// AFP-V0-903: a path literal after the apostrophe is still a read of the module, so a change to
// the file it names reaches the importing test.
func TestJSXTextApostropheKeepsLaterPathLiterals_AFPV0903(t *testing.T) {
	root := webProject(t)
	write(t, root, "src/app/Surface.tsx", surfaceSource("server's limit", "load('assets/guide.txt')"))
	unit := testUnit(unitsOf(t, root), "src/app/Surface.tsx")
	for _, candidate := range unitsOf(t, root).Units {
		if slices.Contains(candidate.Sources, "src/app/Surface.tsx") {
			unit = candidate
		}
	}
	if !slices.Contains(unit.PathTokens, "assets/guide.txt") {
		t.Fatalf("path tokens=%v", unit.PathTokens)
	}
	if plan := buildPlan(t, root, "assets/guide.txt"); !slices.Contains(plan.SelectedTests(), "src/app/Surface.test.tsx") {
		t.Fatalf("selected=%s unknown=%v", selected(plan), plan.Unknown)
	}
}

// AFP-V0-904: a relative import of a walked `.json` file resolves, and a change to that file
// selects every test that reaches the importer and no other. The file itself stays unowned.
func TestJSONImportResolves_AFPV0904(t *testing.T) {
	root := webProject(t)
	plan := buildPlan(t, root, "locales/en.json")
	if selected(plan) != "src/app/Surface.test.tsx src/shared/catalogs.test.ts" || len(plan.Unknown) != 1 || plan.Unknown[0].Reason != affected.UnknownUnownedDirtyPath {
		t.Fatalf("scope=%s selected=%s unknown=%v", plan.Scope, selected(plan), plan.Unknown)
	}
}

// AFP-V0-904: a missing file, a name that differs in case, a directory, a file no walk lists, a
// path outside the repository, an excluded file and another data type keep the frontier.
func TestUnprovenJSONImportKeepsTheFrontier_AFPV0904(t *testing.T) {
	const importer = "src/shared/late.ts"
	for name, ref := range map[string]string{
		"missing":      "../../locales/fr.json",
		"other case":   "../../locales/EN.json",
		"directory":    "../../locales/dir.json",
		"unwalked":     "../../node_modules/pkg/data.json",
		"outside":      "../../../outside.json",
		"held":         "../../generated/out.json",
		"not JSON":     "../../locales/en.txt",
		"no extension": "../../locales/en",
		"fragment":     "../../locales/en.json#part",
	} {
		root := webProject(t)
		write(t, root, "locales/dir.json/a.txt", "a")
		write(t, root, "locales/en.txt", "a")
		write(t, root, "node_modules/pkg/data.json", "{}")
		write(t, root, "generated/out.json", "{}")
		write(t, root, importer, "import data from '"+ref+"'\nexport const late = data\n")
		release, err := affected.HoldIgnoredExclusion(root, []string{"generated/"})
		if err != nil {
			t.Fatal(err)
		}
		if !frontierAt(unitsOf(t, root), FrontierUnresolvedImport, importer) {
			t.Errorf("%s: an unproven JSON import resolved", name)
		}
		release()
	}
}

// V1-5801, SLF-V1-005 and SLF-V1-006: literal setupFiles and include values are read, so with the
// rule on the whole layout narrows; a computed value keeps the frontier; and while the rule is
// held the config is the one reason left in the plan.
func TestWebProjectLiteralConfig_SLFV1005(t *testing.T) {
	const config = "import { defineConfig } from 'vitest/config'\nexport default defineConfig({\n  test: {\n" +
		"    setupFiles: [SETUP],\n    include: ['src/**/*.{test,spec}.{ts,tsx}'],\n  },\n})\n"
	project := func(setup string) string {
		root := webProject(t)
		write(t, root, "test/setup.ts", "export const ready = true\n")
		write(t, root, "vitest.config.ts", strings.Replace(config, "SETUP", setup, 1))
		return root
	}
	literal, computed := project("'./test/setup.ts'"), project("process.env.SETUP")

	plan := buildPlan(t, literal, "src/shared/pendingStepUp.ts")
	if plan.Scope != affected.ScopeUnknown || len(plan.Unknown) != 1 || !strings.HasPrefix(plan.Unknown[0].Detail, FrontierConfig+":vitest.config.ts:") {
		t.Fatalf("held rule: scope=%s unknown=%v", plan.Scope, plan.Unknown)
	}

	withGate(t, &literalConfigNarrowing)
	plan = buildPlan(t, literal, "src/shared/pendingStepUp.ts")
	if plan.Scope != affected.ScopeBounded || selected(plan) != "src/shared/pendingStepUp.test.ts" {
		t.Fatalf("literal config: scope=%s selected=%s unknown=%v", plan.Scope, selected(plan), plan.Unknown)
	}
	if plan = buildPlan(t, literal, "test/setup.ts"); !strings.HasPrefix(selected(plan), "src/app/Surface.test.tsx src/shared/catalogs.test.ts src/shared/pendingStepUp.test.ts") {
		t.Fatalf("setup file selected=%s unknown=%v", selected(plan), plan.Unknown)
	}
	if !frontierAt(unitsOf(t, computed), FrontierConfig, "vitest.config.ts:") {
		t.Fatal("a computed setupFiles value dropped the frontier")
	}
}

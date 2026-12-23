package typescript

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// gardenConfig is a literal Vitest config; gardenEnd is the Playwright config beside it.
const (
	gardenConfig = "import { defineConfig } from 'vitest/config'\n" +
		"export default defineConfig({ test: { globals: true, include: ['src/**/*.{test,spec}.{ts,tsx}', 'root.test.ts'] } })\n"
	gardenEnd = "import { defineConfig, devices } from '@playwright/test'\n" +
		"const config = defineConfig({\n  testDir: './e2e',\n  projects: [{ name: 'one', testMatch: /bed\\.spec\\.ts/, use: { ...devices['Any'] } }],\n})\n" +
		"config.projects = config.projects?.map((project) => ({ ...project }))\nexport default config\n"
	gardenPackage = `{"name":"garden","scripts":{"test":"vitest run"},"devDependencies":{"vitest":"3","@playwright/test":"1"}}`
)

func garden(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	base := map[string]string{
		"package.json": gardenPackage,
		"src/bed.ts":   "export const bed = 1\n",
		"src/other.ts": "export const other = 1\n",
		"src/other.test.ts": "import { test } from 'vitest'\nimport { other } from './other'\n" +
			"test('other', () => other)\n",
	}
	maps.Copy(base, files)
	for name, body := range base {
		write(t, root, name, body)
	}
	return root
}

func unresolvedKinds(result affected.Result) string {
	return strings.Join(result.Frontier, "\n")
}

// TJAA-V0-1180, TJAA-V0-1181: `import('./x')` with one quoted literal is an edge to the module and
// to what that module reaches; every other form keeps the computed-loading frontier.
func TestLiteralImportCallIsAnEdge_TJAAV01180(t *testing.T) {
	lazy := func(call string) map[string]string {
		return map[string]string{
			"src/page.ts":      "import { bed } from './bed'\nexport const page = bed\n",
			"src/page.view.ts": "export const view = 1\n",
			"src/route.ts":     "const name = 'page'\nexport const load = () => " + call + "\n",
			"src/route.test.ts": "import { test } from 'vitest'\nimport { load } from './route'\n" +
				"test('route', () => load())\n",
		}
	}
	for _, call := range []string{"import('./page')", `import("./page")`, "import(\n  './page'\n)", "import(/* chunk */ './page')"} {
		root := garden(t, lazy(call))
		if result := unitsOf(t, root); len(result.Frontier) != 0 {
			t.Errorf("%s: frontier=%v", call, result.Frontier)
		}
		for _, dirty := range []string{"src/page.ts", "src/bed.ts"} {
			if plan := buildPlan(t, root, dirty); plan.Scope != affected.ScopeBounded || selected(plan) != "src/route.test.ts" {
				t.Errorf("%s: change to %s: scope=%s selected=%s", call, dirty, plan.Scope, selected(plan))
			}
		}
	}
	for _, call := range []string{
		"import(`./page`)", "import(`./${name}`)", "import(name)", "import('./' + name)", "import('./page',)", "import('./page', { with: {} })",
		"import('./page' as string)", "import('/src/page')", "import('data:text/javascript,1')", `import('./\u0070age')`, "import('')",
	} {
		root := garden(t, lazy(call))
		if result := unitsOf(t, root); !frontierAt(result, FrontierDynamicImport, "src/route.ts") {
			t.Errorf("%s: frontier=%v", call, result.Frontier)
		}
		if plan := buildPlan(t, root, "src/bed.ts"); plan.Scope == affected.ScopeBounded {
			t.Errorf("%s: plan narrowed to %s", call, selected(plan))
		}
	}
	missing := garden(t, lazy("import('./absent')"))
	if result := unitsOf(t, missing); !frontierAt(result, FrontierUnresolvedImport, "src/route.ts") {
		t.Errorf("missing module: frontier=%v", result.Frontier)
	}
}

// TJAA-V0-1182, TJAA-V0-1183: an import of an existing asset or self-contained stylesheet is an
// edge to that file; a missing file, a computed name and a stylesheet that can load another file
// stay unknown.
func TestAssetImportIsAnEdge_TJAAV01182(t *testing.T) {
	const plain = "/* url(x) @import */\n@media (width > 1px) { .bed { color: red; content: \"/*\" } }\n@keyframes grow { to { top: 0 } }\n"
	card := func(file, body, imported string) map[string]string {
		return map[string]string{
			file:               body,
			"src/card.ts":      "import " + imported + "\nexport const card = 1\n",
			"src/card.test.ts": "import { test } from 'vitest'\nimport { card } from './card'\ntest('card', () => card)\n",
		}
	}
	for file, body := range map[string]string{"src/card.css": plain, "src/leaf.png": "x", "src/leaf.svg": "<svg/>", "src/leaf.woff2": "x"} {
		root := garden(t, card(file, body, "'./"+strings.TrimPrefix(file, "src/")+"'"))
		if result := unitsOf(t, root); len(result.Frontier) != 0 {
			t.Errorf("%s: frontier=%v", file, result.Frontier)
		}
		if plan := buildPlan(t, root, file); !slices.Contains(plan.SelectedTests(), "src/card.test.ts") {
			t.Errorf("change to %s selected %s", file, selected(plan))
		}
		if plan := buildPlan(t, root, "src/other.ts"); plan.Scope != affected.ScopeBounded || selected(plan) != "src/other.test.ts" {
			t.Errorf("%s: scope=%s selected=%s", file, plan.Scope, selected(plan))
		}
	}
	unknown := map[string]map[string]string{
		"missing file":     card("src/card.css", plain, "'./cart.css'"),
		"other case":       card("src/card.css", plain, "'./Card.css'"),
		"preprocessor":     card("src/card.scss", plain, "'./card.scss'"),
		"wasm":             card("src/leaf.wasm", "x", "leaf from './leaf.wasm'"),
		"imports a sheet":  card("src/card.css", "@import './base.css';\n", "'./card.css'"),
		"url":              card("src/card.css", ".bed { background: URL(leaf.png) }\n", "'./card.css'"),
		"tailwind":         card("src/card.css", "@tailwind base;\n", "'./card.css'"),
		"source directive": card("src/card.css", "@source '../x';\n", "'./card.css'"),
		"css module":       card("src/card.css", ".bed { composes: x from './base.css' }\n", "'./card.css'"),
		"escape":           card("src/card.css", ".bed { background: \\75rl(leaf.png) }\n", "'./card.css'"),
		"open comment":     card("src/card.css", ".bed { top: 0 } /* \n", "'./card.css'"),
	}
	for name, body := range map[string]string{
		"postcss.config.mjs": "export default { plugins: {} }\n", ".postcssrc.json": "{}", "vite.config.ts": "export default { css: { postcss: {} } }\n",
		"nested/package.json": `{"postcss":{"plugins":{}}}`,
	} {
		files := card("src/card.css", plain, "'./card.css'")
		files[name] = body
		unknown[name] = files
	}
	for name, files := range unknown {
		root := garden(t, files)
		if result := unitsOf(t, root); !frontierAt(result, FrontierUnresolvedImport, "src/card.ts") {
			t.Errorf("%s: frontier=%v", name, result.Frontier)
		}
		// The module with the unknown import may load the changed file, so its test runs as well.
		if plan := buildPlan(t, root, "src/other.ts"); selected(plan) != "src/card.test.ts src/other.test.ts" {
			t.Errorf("%s: scope=%s selected=%s", name, plan.Scope, selected(plan))
		}
	}
	queried := garden(t, card("src/card.css", plain, "'./card.css?inline'"))
	if plan := buildPlan(t, queried, "src/card.css"); len(unitsOf(t, queried).Frontier) != 0 || selected(plan) != "src/card.test.ts" {
		t.Errorf("query: selected=%s frontier=%v", selected(plan), unitsOf(t, queried).Frontier)
	}
	computed := card("src/card.css", plain, "'./card.css'")
	computed["src/card.ts"] = "const name = 'card'\nexport const card = import('./' + name + '.css')\n"
	if result := unitsOf(t, garden(t, computed)); !frontierAt(result, FrontierDynamicImport, "src/card.ts") {
		t.Errorf("computed name: frontier=%v", result.Frontier)
	}
}

const bedStory = "import { bed } from './bed'\nexport default { title: 'bed' }\nexport const Plain = () => bed\n"

func storyGarden(changes map[string]string) map[string]string {
	files := map[string]string{
		"vitest.config.ts": gardenConfig, "playwright.config.ts": gardenEnd, "src/bed.stories.tsx": bedStory,
		"src/sheet.test.ts": "import { test } from 'vitest'\nimport * as stories from './bed.stories'\ntest('sheet', () => stories)\n",
	}
	maps.Copy(files, changes)
	return files
}

// TJAA-V0-1184, TJAA-V0-1185: a story that the literal Vitest include leaves out is a module: no
// runner is unknown for it, and the test that imports it is still selected.
func TestStoryLeftOutByVitestIsAModule_TJAAV01185(t *testing.T) {
	root := garden(t, storyGarden(nil))
	result := unitsOf(t, root)
	if frontierAt(result, FrontierUnknownRunner, "src/bed.stories.tsx") || !frontierAt(result, FrontierConfig, "vitest.config.ts") {
		t.Fatalf("frontier=%s", unresolvedKinds(result))
	}
	if unit := sourceUnit(result, "src/bed.stories.tsx"); len(unit.Tests) != 0 {
		t.Fatalf("story unit=%+v", unit)
	}
	for _, dirty := range []string{"src/bed.stories.tsx", "src/bed.ts"} {
		if plan := buildPlan(t, root, dirty); !slices.Contains(plan.SelectedTests(), "src/sheet.test.ts") {
			t.Errorf("change to %s selected %s", dirty, selected(plan))
		}
	}
	for name, changes := range map[string]map[string]string{
		"include matches stories": {"vitest.config.ts": strings.Replace(gardenConfig, "'root.test.ts'", "'**/*.STORIES.tsx'", 1)},
		"include computed":        {"vitest.config.ts": strings.Replace(gardenConfig, "'root.test.ts'", "process.env.EXTRA", 1)},
		"include absent":          {"vitest.config.ts": "import { defineConfig } from 'vitest/config'\nexport default defineConfig({ test: { globals: true } })\n"},
		"include spread":          {"vitest.config.ts": strings.Replace(gardenConfig, "globals: true", "...shared", 1)},
		"include in source":       {"vitest.config.ts": strings.Replace(gardenConfig, "globals: true", "includeSource: ['src/**']", 1)},
		"projects":                {"vitest.config.ts": strings.Replace(gardenConfig, "globals: true", "projects: ['packages/*']", 1)},
		"plugins":                 {"vitest.config.ts": strings.Replace(gardenConfig, "{ test:", "{ plugins: [stories()], test:", 1)},
		"negated extglob":         {"vitest.config.ts": strings.Replace(gardenConfig, "'root.test.ts'", "'src/!(a).tsx'", 1)},
		"parent pattern":          {"vitest.config.ts": strings.Replace(gardenConfig, "'root.test.ts'", "'../**/*.tsx'", 1)},
		"other config":            {"other.config.ts": "import { defineConfig } from 'vitest/config'\nexport default defineConfig({})\n"},
		"workspace":               {"vitest.workspace.json": "[\"src\"]"},
		"script flag":             {"package.json": strings.Replace(gardenPackage, "vitest run", "vitest run --config x.ts", 1)},
		"storybook runner":        {"package.json": strings.Replace(gardenPackage, `"vitest":"3"`, `"vitest":"3","@storybook/test-runner":"0"`, 1)},
		"playwright directory":    {"playwright.config.ts": strings.Replace(gardenEnd, "./e2e", "./src", 1)},
		"playwright computed":     {"playwright.config.ts": strings.Replace(gardenEnd, "'./e2e'", "process.env.DIR", 1)},
	} {
		result := unitsOf(t, garden(t, storyGarden(changes)))
		if !frontierAt(result, FrontierUnknownRunner, "src/bed.stories.tsx") && !frontierAt(result, FrontierStorybookAddressing, "src/bed.stories.tsx") {
			t.Errorf("%s: frontier=%s", name, unresolvedKinds(result))
		}
	}
	imported := storyGarden(map[string]string{"src/bed.stories.tsx": "import { test } from 'vitest'\n" + bedStory})
	if unit := sourceUnit(unitsOf(t, garden(t, imported)), "src/bed.stories.tsx"); len(unit.Tests) != 1 {
		t.Errorf("a story that imports Vitest is no test: %+v", unit)
	}
}

func endGarden(changes map[string]string) map[string]string {
	files := map[string]string{
		"vitest.config.ts": gardenConfig, "playwright.config.ts": gardenEnd,
		"e2e/lib/fixture.ts": "import { bed } from '../../src/bed'\nexport const check = (name: string) => [name, bed]\n",
		"e2e/bed.spec.ts":    "import { check } from './lib/fixture'\ncheck('bed')\n",
	}
	maps.Copy(files, changes)
	return files
}

// TJAA-V0-1184, TJAA-V0-1186: under the literal testDir of a Playwright config, a spec Vitest
// leaves out belongs to Playwright and a helper is a dependency of the specs that import it.
func TestPlaywrightDirectoryOwnsItsFiles_TJAAV01186(t *testing.T) {
	root := garden(t, endGarden(nil))
	result := unitsOf(t, root)
	if frontierAt(result, FrontierAmbiguousRunner, "e2e/") {
		t.Fatalf("frontier=%s", unresolvedKinds(result))
	}
	if unit := sourceUnit(result, "e2e/bed.spec.ts"); !strings.HasPrefix(string(unit.ID), "typescript:playwright:") {
		t.Fatalf("spec unit=%+v", unit)
	}
	if unit := sourceUnit(result, "e2e/lib/fixture.ts"); len(unit.Tests) != 0 {
		t.Fatalf("helper unit=%+v", unit)
	}
	for _, dirty := range []string{"e2e/lib/fixture.ts", "src/bed.ts", "e2e/bed.spec.ts"} {
		if plan := buildPlan(t, root, dirty); !slices.Contains(plan.SelectedTests(), "e2e/bed.spec.ts") {
			t.Errorf("change to %s selected %s", dirty, selected(plan))
		}
	}
	// A helper only the config names still selects every spec of that config.
	for _, option := range []string{"globalTeardown: './e2e/end.ts',", "webServer: { command: 'node e2e/end.ts' },"} {
		named := garden(t, endGarden(map[string]string{
			"e2e/end.ts":           "export default async () => {}\n",
			"playwright.config.ts": strings.Replace(gardenEnd, "testDir: './e2e',", "testDir: './e2e',\n  "+option, 1),
		}))
		if plan := buildPlan(t, named, "e2e/end.ts"); !slices.Contains(plan.SelectedTests(), "e2e/bed.spec.ts") {
			t.Errorf("%s: selected %s", option, selected(plan))
		}
	}
	both, helper := []string{"e2e/bed.spec.ts", "e2e/lib/fixture.ts"}, []string{"e2e/lib/fixture.ts"}
	for name, test := range map[string]struct {
		changes map[string]string
		unknown []string
	}{
		"vitest includes e2e":  {map[string]string{"vitest.config.ts": strings.Replace(gardenConfig, "'root.test.ts'", "'e2e/**/*.ts'", 1)}, both},
		"vitest unread":        {map[string]string{"vitest.config.ts": strings.Replace(gardenConfig, "'root.test.ts'", "name", 1)}, both},
		"testDir computed":     {map[string]string{"playwright.config.ts": strings.Replace(gardenEnd, "'./e2e'", "process.env.DIR", 1)}, both},
		"testDir elsewhere":    {map[string]string{"playwright.config.ts": strings.Replace(gardenEnd, "./e2e", "./end", 1)}, both},
		"testDir replaced":     {map[string]string{"playwright.config.ts": strings.Replace(gardenEnd, "config.projects =", "config.testDir = './end'\nconfig.projects =", 1)}, both},
		"config passed on":     {map[string]string{"playwright.config.ts": strings.Replace(gardenEnd, "config.projects =", "Object.assign(config, extra)\nconfig.projects =", 1)}, both},
		"other object":         {map[string]string{"playwright.config.ts": strings.Replace(gardenEnd, "export default config", "export default {}", 1)}, both},
		"spread after":         {map[string]string{"playwright.config.ts": strings.Replace(gardenEnd, "}],\n})", "}],\n  ...devices.base,\n})", 1)}, both},
		"repository import":    {map[string]string{"playwright.config.ts": "import './shared'\n" + gardenEnd, "shared.ts": "export {}\n"}, both},
		"matcher owns helper":  {map[string]string{"playwright.config.ts": strings.Replace(gardenEnd, `/bed\.spec\.ts/`, `/lib/`, 1)}, helper},
		"matcher not readable": {map[string]string{"playwright.config.ts": strings.Replace(gardenEnd, `/bed\.spec\.ts/`, `process.env.MATCH`, 1)}, helper},
	} {
		result := unitsOf(t, garden(t, endGarden(test.changes)))
		for _, relative := range both {
			if got, want := frontierAt(result, FrontierAmbiguousRunner, relative), slices.Contains(test.unknown, relative); got != want {
				t.Errorf("%s: %s ambiguous=%v want %v\n%s", name, relative, got, want, unresolvedKinds(result))
			}
		}
	}
}

// TJAA-V0-1187: a test that reads a file through a test-less module that names it is still
// selected when a literal import() call gives the file its first test, and when the module that
// names it stops counting as a test itself.
func TestReadsThroughNamingModuleStaySelected_TJAAV01187(t *testing.T) {
	const reader = "import { test } from 'vitest'\nimport { names } from './names'\ntest('names', () => names)\n"
	lazy := func(load string) map[string]string {
		return map[string]string{
			"src/page.ts":       "import { bed } from './bed'\nexport const page = bed\n",
			"src/route.ts":      load,
			"src/route.test.ts": "import { test } from 'vitest'\nimport { load } from './route'\ntest('route', () => load())\n",
			"src/names.ts":      "export const names = ['src/page.ts', 'src/bed.ts']\n",
			"src/names.test.ts": reader,
		}
	}
	const called = "export const load = () => import('./page')\n"
	aliased := lazy("export const load = () => import('@/page')\n")
	aliased["tsconfig.json"] = `{"compilerOptions":{"paths":{"@/*":["./src/*"]}}}`
	for name, files := range map[string]map[string]string{
		"relative": lazy(called), "alias": aliased, "bundler query": lazy("export const load = () => import('./page?raw')\n"),
	} {
		root := garden(t, files)
		for _, dirty := range []string{"src/page.ts", "src/bed.ts"} {
			if got := buildPlan(t, root, dirty).SelectedTests(); !slices.Contains(got, "src/names.test.ts") || !slices.Contains(got, "src/route.test.ts") {
				t.Errorf("%s: change to %s selected %v", name, dirty, got)
			}
		}
	}
	// A statically tested file keeps the rule it had (AFP-V0-495).
	static := garden(t, lazy("import { page } from './page'\nexport const load = () => [page, import('./page')]\n"))
	if plan := buildPlan(t, static, "src/page.ts"); selected(plan) != "src/route.test.ts" {
		t.Errorf("static import: selected=%s", selected(plan))
	}
	story := garden(t, storyGarden(map[string]string{"src/bed.stories.tsx": bedStory + "export const source = 'src/other.ts'\n"}))
	if got := buildPlan(t, story, "src/other.ts").SelectedTests(); !slices.Contains(got, "src/sheet.test.ts") {
		t.Errorf("story: selected=%v", got)
	}
	helper := garden(t, endGarden(map[string]string{"e2e/lib/fixture.ts": "export const check = (name: string) => [name, 'src/other.ts']\n"}))
	if got := buildPlan(t, helper, "src/other.ts").SelectedTests(); !slices.Contains(got, "e2e/bed.spec.ts") {
		t.Errorf("helper: selected=%v", got)
	}
}

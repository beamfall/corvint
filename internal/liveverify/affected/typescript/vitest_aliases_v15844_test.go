// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

const (
	solutionConfig = `{
  "files": [],
  "references": [{ "path": "./tsconfig.app.json" }, { "path": "./tsconfig.node.json" }]
}
`
	solutionAppConfig = `{
  "compilerOptions": { "paths": { "@/*": ["./src/*"] } },
  "include": ["src"]
}
`
	solutionNodeConfig = `{ "compilerOptions": { "module": "ESNext" }, "include": ["vite.config.ts"] }
`
	vitestURLAlias = `import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  test: { environment: "node" },
});
`
	vitestResolveAlias = `import { resolve } from 'node:path';
import { defineConfig } from 'vitest/config';

export default defineConfig({
  resolve: { alias: { '@': resolve(__dirname, 'src') } },
});
`
)

// solutionRepository is a Vite-style project whose tsconfig.json only names references. Files in
// override replace or add to the defaults; an empty body removes the file.
func solutionRepository(t *testing.T, override map[string]string) string {
	t.Helper()
	files := map[string]string{
		"package.json":       `{"scripts":{"test":"vitest run"},"devDependencies":{"vitest":"4.0.0"}}`,
		"tsconfig.json":      solutionConfig,
		"tsconfig.app.json":  solutionAppConfig,
		"tsconfig.node.json": solutionNodeConfig,
		"vitest.config.ts":   vitestURLAlias,
		"src/lib/sum.ts":     "export const sum = (a: number, b: number) => a + b;\n",
		"src/lib/twice.ts":   "import { sum } from '@/lib/sum';\nexport const twice = (a: number) => sum(a, a);\n",
		"src/lib/word.ts":    "export const word = 'w';\n",
		"src/sum.test.ts":    "import { expect, test } from 'vitest';\nimport { sum } from '@/lib/sum';\ntest('sum', () => expect(sum(1, 1)).toBe(2));\n",
		"src/twice.test.ts":  "import { expect, test } from 'vitest';\nimport { twice } from './lib/twice';\ntest('twice', () => expect(twice(1)).toBe(2));\n",
		"src/word.test.ts":   "import { expect, test } from 'vitest';\nimport { word } from '@/lib/word';\ntest('word', () => expect(word).toBe('w'));\n",
	}
	for name, body := range override {
		files[name] = body
	}
	root := t.TempDir()
	for name, body := range files {
		if body != "" {
			write(t, root, name, body)
		}
	}
	return root
}

func aliasPlan(t *testing.T, root string, dirty ...string) affected.Plan {
	t.Helper()
	graph, err := affected.Build(context.Background(), root, New())
	if err != nil {
		t.Fatal(err)
	}
	return affected.Select(graph, dirty)
}

func aliasSites(t *testing.T, root string) frontierSet {
	t.Helper()
	_, frontier, err := New().units(root, false)
	if err != nil {
		t.Fatal(err)
	}
	return frontier
}

// joinSites renders the sites of reason as sorted "site token" lines.
func joinSites(frontier frontierSet, reason string) string {
	lines := []string{}
	for _, site := range sortedKeys(frontier[reason]) {
		lines = append(lines, strings.TrimSpace(site+" "+strings.TrimPrefix(frontier[reason][site], pinnedSite)))
	}
	return strings.Join(lines, "\n")
}

var solutionTests = []string{"src/sum.test.ts", "src/twice.test.ts", "src/word.test.ts"}

// TJAA-V0-1170, TJAA-V0-1174 (V1-5844): a solution tsconfig.json resolves `@/` through the
// referenced config that includes the importer, and a Vitest alias read from its config that maps
// every import the same way lets a change select only the tests that reach it.
func TestSolutionConfigAliasNarrowsVitest_V1_5844(t *testing.T) {
	for name, config := range map[string]string{"fileURLToPath": vitestURLAlias, "resolve": vitestResolveAlias} {
		t.Run(name, func(t *testing.T) {
			root := solutionRepository(t, map[string]string{"vitest.config.ts": config})
			plan := aliasPlan(t, root, "src/lib/sum.ts")
			if got, want := selectedTests(plan), []string{"src/sum.test.ts", "src/twice.test.ts"}; !slices.Equal(got, want) {
				t.Errorf("selected %v, want %v", got, want)
			}
			if len(plan.FrontierSites) != 0 || len(plan.Unknown) != 0 {
				t.Errorf("frontier %v, unknown %v; want none", plan.FrontierSites, plan.Unknown)
			}
			if got, want := selectedTests(aliasPlan(t, root, "src/lib/word.ts")), []string{"src/word.test.ts"}; !slices.Equal(got, want) {
				t.Errorf("selected %v, want %v", got, want)
			}
		})
	}
}

// TJAA-V0-1170..1172: which solution forms resolve, and what names each one that does not.
func TestSolutionConfigReferences_V1_5844(t *testing.T) {
	const playwright = `import { defineConfig } from '@playwright/test';
export default defineConfig({ use: { trace: 'off' } });
`
	base := map[string]string{
		"package.json":      `{"devDependencies":{"@playwright/test":"1.61.0"}}`,
		"vitest.config.ts":  "",
		"src/sum.test.ts":   "",
		"src/twice.test.ts": "",
		"src/word.test.ts":  "",
		"src/a.spec.ts":     "import { test } from '@playwright/test';\nimport { word } from '@/lib/word';\ntest('a', () => { word; });\n",
		"src/lib/twice.ts":  "",
	}
	base["playwright.config.ts"] = playwright
	for _, tc := range []struct {
		name     string
		override map[string]string
		site     string
	}{
		{name: "included by one reference"},
		{name: "a directory reference", override: map[string]string{
			"tsconfig.json":     `{"files":[],"references":[{"path":"./app"}]}`,
			"app/tsconfig.json": `{"compilerOptions":{"paths":{"@/*":["../src/*"]}},"include":["../src/**/*.ts"]}`,
		}},
		{name: "a nested solution", override: map[string]string{
			"tsconfig.json":     `{"files":[],"references":[{"path":"./tsconfig.all.json"}]}`,
			"tsconfig.all.json": `{"files":[],"references":[{"path":"./tsconfig.app.json"},{"path":"./tsconfig.json"}]}`,
		}},
		{name: "an inherited include", override: map[string]string{
			"tsconfig.app.json":  `{"extends":"./tsconfig.base.json"}`,
			"tsconfig.base.json": solutionAppConfig,
		}},
		{name: "importer outside every include", override: map[string]string{
			"tsconfig.app.json": strings.Replace(solutionAppConfig, `"src"`, `"src/lib"`, 1),
		}, site: "src/a.spec.ts:2 @/lib/word"},
		{name: "importer excluded", override: map[string]string{
			"tsconfig.app.json": `{"compilerOptions":{"paths":{"@/*":["./src/*"]}},"include":["src"],"exclude":["**/*.spec.ts"]}`,
		}, site: "src/a.spec.ts:2 @/lib/word"},
		{name: "references map one alias differently", override: map[string]string{
			"tsconfig.node.json": `{"compilerOptions":{"paths":{"@/*":["./other/*"]}},"include":["src"]}`,
			"other/lib/word.ts":  "export const word = 'o';\n",
		}, site: "tsconfig.json:3 references"},
		{name: "a reference that is absent", override: map[string]string{"tsconfig.node.json": ""},
			site: "tsconfig.json:3 references"},
		{name: "a reference that is refused", override: map[string]string{
			"tsconfig.node.json": `{"compilerOptions":{"rootDirs":["a","b"]}}`,
		}, site: "tsconfig.json:3 references"},
		{name: "an include template", override: map[string]string{
			"tsconfig.app.json": strings.Replace(solutionAppConfig, `"src"`, `"${configDir}/src"`, 1),
		}, site: "tsconfig.json:3 references"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{}
			for _, layer := range []map[string]string{base, tc.override} {
				for name, body := range layer {
					files[name] = body
				}
			}
			root := solutionRepository(t, files)
			frontier := aliasSites(t, root)
			raised := joinSites(frontier, FrontierPathAlias)
			if tc.site == "" {
				if raised != "" {
					t.Errorf("path alias sites %s, want none", raised)
				}
				if got := selectedTests(aliasPlan(t, root, "src/lib/word.ts")); !slices.Equal(got, []string{"src/a.spec.ts"}) {
					t.Errorf("selected %v", got)
				}
				return
			}
			if !strings.Contains(raised, tc.site) {
				t.Errorf("path alias sites %q, want %q", raised, tc.site)
			}
		})
	}
}

// TJAA-V0-1173..1177: a Vitest alias that cannot be read, or that a tsconfig maps another way,
// keeps the path-alias frontier and names what stopped the reader.
func TestVitestAliasRefusalsAreNamed_V1_5844(t *testing.T) {
	object := func(members string) string {
		return "import { fileURLToPath, URL } from \"node:url\";\nimport { defineConfig } from \"vitest/config\";\n" +
			"const other = {};\nexport default defineConfig({\n" + members + "\n});\n"
	}
	const alias = `  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },`
	for _, tc := range []struct {
		name, site string
		override   map[string]string
	}{
		{"computed value", "vitest.config.ts:5 alias", map[string]string{"vitest.config.ts": object(`  resolve: { alias: { "@": process.env.SOURCE } },`)}},
		{"computed object", "vitest.config.ts:5 alias", map[string]string{"vitest.config.ts": object(`  resolve: { alias: other },`)}},
		{"array form", "vitest.config.ts:5 alias", map[string]string{"vitest.config.ts": object(`  resolve: { alias: [{ find: "@", replacement: "/src" }] },`)}},
		{"plugin", "vitest.config.ts:6 plugins", map[string]string{"vitest.config.ts": object(alias + "\n  plugins: [other],")}},
		{"test alias", "vitest.config.ts:6 alias", map[string]string{"vitest.config.ts": object(alias + "\n  test: { alias: { \"@\": \"/other\" } },")}},
		{"projects", "vitest.config.ts:6 projects", map[string]string{"vitest.config.ts": object(alias + "\n  test: { projects: [\"packages/*\"] },")}},
		{"tsconfigPaths", "vitest.config.ts:5 tsconfigPaths", map[string]string{"vitest.config.ts": object(`  resolve: { tsconfigPaths: true },`)}},
		{"spread", "vitest.config.ts:4 export", map[string]string{"vitest.config.ts": object(alias + "\n  ...other,")}},
		{"merged config", "vitest.config.ts:3 export", map[string]string{"vitest.config.ts": "import { mergeConfig } from \"vitest/config\";\nimport base from \"./vite.config\";\nexport default mergeConfig(base, {});\n"}},
		{"escaped key", "vitest.config.ts:6", map[string]string{"vitest.config.ts": object(alias + "\n  \"\\u0070lugins\": [other],")}},
		{"differs from tsconfig", "vitest.config.ts:5 @", map[string]string{"vitest.config.ts": strings.Replace(vitestURLAlias, "./src", "./source", 1)}},
		{"no Vitest alias", "vitest.config.ts vitest", map[string]string{"vitest.config.ts": "import { defineConfig } from \"vitest/config\";\nexport default defineConfig({});\n"}},
		{"no tsconfig alias", "vitest.config.ts:5 @", map[string]string{"tsconfig.app.json": `{"compilerOptions":{"paths":{"~/*":["./src/*"]}},"include":["src"]}`}},
		{"script names a config", "package.json:1 --config", map[string]string{"package.json": `{"scripts":{"test":"vitest run --config other.ts"},"devDependencies":{"vitest":"4.0.0"}}`}},
		{"a second named config", "unit.vitest.config.ts", map[string]string{"unit.vitest.config.ts": vitestURLAlias}},
		{"a JavaScript importer", "vitest.config.ts:5 @", map[string]string{"src/plain.js": "import { word } from '@/lib/word';\nexport default word;\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := solutionRepository(t, tc.override)
			if raised := joinSites(aliasSites(t, root), FrontierPathAlias); !strings.Contains(raised, tc.site) {
				t.Errorf("path alias sites %q, want %q", raised, tc.site)
			}
			if plan := aliasPlan(t, root, "src/lib/word.ts"); plan.FrontierSites[FrontierPathAlias] == 0 {
				t.Errorf("plan frontier %v, want %s", plan.FrontierSites, FrontierPathAlias)
			}
		})
	}
}

// AFP-V0-905 beside TJAA-V0-1174 (V1-5844): JSX text that may hide code keeps its unknown in an
// importer whose alias is proven and in a config whose alias is read.
func TestProvenAliasKeepsJSXTextUnknown_V1_5844(t *testing.T) {
	hidden := "const page = <p>https://x.example/y {load('@/lib/sum')}</p>;\n"
	for name, override := range map[string]map[string]string{
		"src/page.tsx":     {"src/page.tsx": "import { word } from '@/lib/word';\n" + hidden + "export default word;\n"},
		"vitest.config.js": {"vitest.config.ts": "", "vitest.config.js": strings.Replace(vitestURLAlias, "\nexport", hidden+"export", 1)},
	} {
		t.Run(name, func(t *testing.T) {
			root := solutionRepository(t, override)
			if raised := joinSites(aliasSites(t, root), FrontierUnparsedSource); !strings.HasPrefix(raised, name) {
				t.Errorf("unparsed source sites %q, want %s", raised, name)
			}
			if plan := aliasPlan(t, root, "src/lib/sum.ts"); plan.FrontierSites[FrontierUnparsedSource] == 0 {
				t.Errorf("plan frontier %v, want %s", plan.FrontierSites, FrontierUnparsedSource)
			}
		})
	}
}

// TJAA-V0-1178: a config that decides an alias keeps the whole affected suite when it changes.
func TestAliasConfigChangeKeepsSuite_V1_5844(t *testing.T) {
	keeps := func(t *testing.T, root, changed string) {
		t.Helper()
		plan := aliasPlan(t, root, changed)
		if got := selectedTests(plan); !slices.Equal(got, solutionTests) && len(plan.Unknown) == 0 {
			t.Errorf("%s: selected %v with no unknown", changed, got)
		}
	}
	root := solutionRepository(t, nil)
	for _, changed := range []string{"tsconfig.json", "tsconfig.app.json", "tsconfig.node.json", "vitest.config.ts", "package.json"} {
		keeps(t, root, changed)
	}
	vite := strings.Replace(vitestURLAlias, "vitest/config", "vite", 1)
	vite = strings.Replace(vite, "  test: { environment: \"node\" },\n", "", 1)
	keeps(t, solutionRepository(t, map[string]string{"vitest.config.ts": "", "vite.config.ts": vite}), "vite.config.ts")
	setup := solutionRepository(t, map[string]string{
		"vitest.config.ts": strings.Replace(vitestURLAlias, `environment: "node"`, `setupFiles: ["./src/setup.ts"], globalSetup: "./src/global.ts"`, 1),
		"src/setup.ts":     "export {};\n",
		"src/global.ts":    "export default () => {};\n",
	})
	keeps(t, setup, "src/setup.ts")
	keeps(t, setup, "src/global.ts")
}

// TJAA-V0-1175: a plain vite.config is read when Vitest has no vitest.config beside it, and an
// aliased asset takes the reason its relative spelling has.
func TestVitestAliasFallbacks_V1_5844(t *testing.T) {
	vite := strings.Replace(vitestURLAlias, "vitest/config", "vite", 1)
	vite = strings.Replace(vite, "  test: { environment: \"node\" },\n", "", 1)
	root := solutionRepository(t, map[string]string{"vitest.config.ts": "", "vite.config.ts": vite})
	if raised := joinSites(aliasSites(t, root), FrontierPathAlias); raised != "" {
		t.Errorf("vite.config alias: path alias sites %q, want none", raised)
	}
	root = solutionRepository(t, map[string]string{
		"src/lib/word.ts": "import '@/word.scss';\nexport const word = 'w';\n",
		"src/word.scss":   ".word { color: red }\n",
	})
	frontier := aliasSites(t, root)
	if raised := joinSites(frontier, FrontierPathAlias); raised != "" {
		t.Errorf("aliased asset: path alias sites %q, want none", raised)
	}
	if raised := joinSites(frontier, FrontierUnresolvedImport); !strings.Contains(raised, "src/lib/word.ts:1") {
		t.Errorf("aliased asset: relative import sites %q", raised)
	}
}

// TJAA-V0-1179: the fault check of the newly narrowed case. Every test whose import closure, read
// here from the fixture's own import list, reaches the changed module is selected.
func TestVitestAliasFaultCheck_V1_5844(t *testing.T) {
	static := []string{"import '@/%s';\n", "export * from '@/%s';\n", "import type {} from '@/%s';\nimport '@/%s';\n"}
	t.Run("static", func(t *testing.T) { vitestAliasFaultCheck(t, static, true) })
	// A dynamic import always selects the test that reaches it, so more may run, never less.
	t.Run("dynamic", func(t *testing.T) {
		vitestAliasFaultCheck(t, append([]string{"await import('@/%s');\n"}, static...), false)
	})
	// The calls that load or replace a module by name.
	t.Run("mocks", func(t *testing.T) {
		vitestAliasFaultCheck(t, append([]string{
			"await vi.importActual('@/%s');\n", "vi.mock('@/%s');\n", "await vi.importMock('@/%s');\n",
			"await vi.importActual<typeof import('@/%s')>('@/%s');\n", "vi.doMock('@/%s');\n", "vi.unmock('@/%s');\n",
		}, static...), true)
	})
}

func vitestAliasFaultCheck(t *testing.T, forms []string, exact bool) {
	t.Helper()
	files := map[string]string{"src/sum.test.ts": "", "src/twice.test.ts": "", "src/word.test.ts": "", "src/lib/sum.ts": "", "src/lib/twice.ts": "", "src/lib/word.ts": ""}
	imports := map[string][]string{
		"src/m/a.ts": nil, "src/m/b.ts": {"src/m/a.ts"}, "src/m/c.tsx": {"src/m/b.ts"}, "src/m/d/index.ts": {"src/m/a.ts"},
		"src/m/e.ts": {"src/m/d/index.ts", "src/m/c.tsx"}, "src/m/f.ts": nil,
		"src/t/a.test.ts": {"src/m/a.ts"}, "src/t/c.test.tsx": {"src/m/c.tsx"}, "src/t/e.test.ts": {"src/m/e.ts"},
		"src/t/f.test.ts": {"src/m/f.ts"}, "src/t/none.test.ts": nil,
	}
	form := 0
	for _, name := range sortedKeys(imports) {
		body := "export {};\n"
		if strings.Contains(name, ".test.") {
			body = "import { test } from 'vitest';\ntest('x', () => {});\n"
		}
		for _, target := range imports[name] {
			spelled := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(target, "src/"), "/index.ts"), ".tsx"), ".ts")
			body = strings.ReplaceAll(forms[form%len(forms)], "%s", spelled) + body
			form++
		}
		files[name] = body
	}
	root := solutionRepository(t, files)
	if frontier := aliasSites(t, root); joinSites(frontier, FrontierPathAlias) != "" {
		t.Fatalf("path alias sites %q, want none", joinSites(frontier, FrontierPathAlias))
	}
	var reaches func(from, to string) bool
	reaches = func(from, to string) bool {
		return from == to || slices.ContainsFunc(imports[from], func(next string) bool { return reaches(next, to) })
	}
	for _, changed := range sortedKeys(imports) {
		want := []string{}
		for _, name := range sortedKeys(imports) {
			if strings.Contains(name, ".test.") && reaches(name, changed) {
				want = append(want, name)
			}
		}
		got := selectedTests(aliasPlan(t, root, changed))
		missed := slices.ContainsFunc(want, func(test string) bool { return !slices.Contains(got, test) })
		if missed || exact && !slices.Equal(got, want) {
			t.Errorf("%s: selected %v, want %v", changed, got, want)
		}
	}
}

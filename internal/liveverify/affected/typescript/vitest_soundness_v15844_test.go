// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// planIsHonest fails when a plan names no unknown and yet leaves a wanted test out.
func planIsHonest(t *testing.T, root, changed string, want ...string) {
	t.Helper()
	plan := aliasPlan(t, root, changed)
	if len(plan.Unknown) != 0 {
		return
	}
	got := selectedTests(plan)
	for _, test := range want {
		if !slices.Contains(got, test) {
			t.Errorf("change to %s: selected %v with no unknown, without %s", changed, got, test)
		}
	}
}

// noAliases is a project with relative imports only and no tsconfig alias.
func noAliases(override map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json": "{}\n", "tsconfig.app.json": "", "tsconfig.node.json": "",
		"vitest.config.ts":  "import { defineConfig } from 'vitest/config';\nexport default defineConfig({ test: { globals: true } });\n",
		"src/lib/twice.ts":  "import { sum } from './sum';\nexport const twice = (a: number) => sum(a, a);\n",
		"src/sum.test.ts":   "import { test } from 'vitest';\nimport './lib/sum';\ntest('sum', () => {});\n",
		"src/word.test.ts":  "import { test } from 'vitest';\nimport './lib/word';\ntest('word', () => {});\n",
		"src/twice.test.ts": "import { test } from 'vitest';\nimport './lib/twice';\ntest('twice', () => {});\n",
	}
	maps.Copy(files, override)
	return files
}

func vitestPackage(scripts string) string {
	return `{"scripts":{` + scripts + `},"devDependencies":{"vitest":"4.0.0"}}`
}

// TJAA-V0-1176, TJAA-V0-1188 (V1-5844): a run that is given a config, a root or arguments the
// reader cannot see keeps the suite, whatever file starts it and however it is spelled.
func TestVitestOtherConfigRunIsNotSilent_V1_5844(t *testing.T) {
	const unit = "import { defineConfig } from 'vitest/config';\nexport default defineConfig({});\n"
	const plainUnit = "export default { resolve: { alias: { '@': '/other' } } };\n"
	quiet := vitestPackage(`"test":"vitest run"`)
	for name, files := range map[string]map[string]string{
		"after an escaped quote":     {"package.json": vitestPackage(`"test":"vitest run \"src\" --config config/unit.ts"`)},
		"escaped flag":               {"package.json": vitestPackage(`"test":"vitest run \u002d-config config/unit.ts"`)},
		"through npm run":            {"package.json": vitestPackage(`"unit":"vitest run","test":"npm run unit -- --config config/unit.ts"`)},
		"through pnpm":               {"package.json": vitestPackage(`"unit":"vitest run","test":"pnpm unit --config config/unit.ts"`)},
		"through two scripts":        {"package.json": vitestPackage(`"a":"vitest run","b":"yarn a","test":"yarn b -c config/unit.ts"`)},
		"script passes arguments":    {"package.json": vitestPackage(`"test":"sh -c 'vitest run $0' x"`)},
		"unknown flag":               {"package.json": vitestPackage(`"test":"vitest run --someNewFlag config/unit.ts"`)},
		"program file":               {"package.json": vitestPackage(`"test":"node tools/run.mjs"`), "tools/run.mjs": "import { execSync } from 'node:child_process';\nexecSync('npx vitest run --config config/unit.ts');\n"},
		"program file, words":        {"package.json": vitestPackage(`"test":"node tools/run.mjs"`), "tools/run.mjs": "import { spawnSync } from 'node:child_process';\nspawnSync('npx', ['vitest', ...process.argv.slice(2)]);\n"},
		"program file, npm":          {"package.json": quiet, "tools/run.mjs": "import { spawnSync } from 'node:child_process';\nspawnSync('npm', ['run', 'test', '--', '--config', 'config/unit.ts']);\n"},
		"program file, vitest node":  {"package.json": vitestPackage(`"test":"node tools/run.mjs"`), "tools/run.mjs": "import { startVitest } from 'vitest/node';\nawait startVitest('test', [], { config: 'config/unit.ts' });\n"},
		"python file":                {"package.json": quiet, "tools/run.py": "subprocess.run(['npx', 'vitest', *sys.argv[1:]])\n"},
		"shell file":                 {"package.json": quiet, "tools/run.sh": "#!/bin/sh\nnpx vitest run \\\n  --config config/unit.ts\n"},
		"shell file, arguments":      {"package.json": quiet, "tools/run.sh": "#!/bin/sh\nexec npx vitest run \"$@\"\n"},
		"shell file, npm":            {"package.json": quiet, "tools/run.sh": "#!/bin/sh\nnpm test -- --config config/unit.ts\n"},
		"shell file, variable":       {"package.json": quiet, "tools/run.sh": "#!/bin/sh\nRUN=\"npx vitest\"\n$RUN --config config/unit.ts\n"},
		"file without extension":     {"package.json": quiet, "tools/run": "#!/bin/sh\nnpx vitest run -c config/unit.ts\n"},
		"make":                       {"package.json": quiet, "Makefile": "unit:\n\tnpx vitest run --config config/unit.ts\n"},
		"workflow":                   {"package.json": quiet, "ci.yml": "jobs:\n  t:\n    steps:\n      - run: >\n          npx vitest run\n          --config config/unit.ts\n"},
		"workflow list":              {"package.json": quiet, "ci.yaml": "command:\n  - vitest\n  - run\n  - --config\n  - config/unit.ts\n"},
		"command list":               {"package.json": quiet, "tools/commands.json": `{"unit":["npx","vitest","run","--config","config/unit.ts"]}`},
		"command and arguments":      {"package.json": quiet, "tools/commands.json": `{"command":"vitest","args":["--config","config/unit.ts"]}`},
		"command list, npm":          {"package.json": quiet, "tools/commands.json": `{"unit":["npm","test","--","--config","config/unit.ts"]}`},
		"hidden workflow":            {"package.json": quiet, ".github/workflows/ci.yml": "jobs:\n  t:\n    steps:\n      - run: npx vitest run --config config/unit.ts\n"},
		"hidden program":             {"package.json": quiet, ".github/scripts/run.mjs": "import { execSync } from 'node:child_process';\nexecSync('npx vitest run --config config/unit.ts');\n"},
		"build script":               {"package.json": quiet, "build/run.sh": "npx vitest run --config config/unit.ts\n"},
		"type and value import":      {"package.json": quiet, "tools/run.mts": "import type { Reporter } from 'vitest/node';\nconst { startVitest } = await import('vitest/node');\n"},
		"binary path":                {"package.json": quiet, "tools/run.mjs": "import { spawnSync } from 'node:child_process';\nspawnSync('node_modules/.bin/vitest', ['run', '--config', 'config/unit.ts']);\n"},
		"binary path, imported":      {"package.json": quiet, "tools/run.mjs": "await import('node_modules/.bin/vitest');\n"},
		"cli module":                 {"package.json": quiet, "tools/run.sh": "node node_modules/vitest/dist/cli.js run --config config/unit.ts\n"},
		"npm run, dashes first":      {"package.json": vitestPackage(`"unit":"vitest run","test":"npm run -- unit --config config/unit.ts"`)},
		"root flag":                  {"package.json": vitestPackage(`"test":"vitest run --root config"`)},
		"imported by another module": {"package.json": vitestPackage(`"test":"node tools/run.mjs"`), "tools/run.mjs": "import '../config/unit';\n"},
	} {
		for setting, base := range map[string]map[string]string{"alias": {}, "no alias": noAliases(nil)} {
			t.Run(name+"/"+setting, func(t *testing.T) {
				override := maps.Clone(base)
				override["config/unit.ts"] = plainUnit
				if name == "imported by another module" {
					override["config/unit.ts"] = unit
				}
				override["other/lib/sum.ts"], override["other/lib/word.ts"] = "export const sum = () => 2;\n", "export const word = 'w';\n"
				maps.Copy(override, files)
				root := solutionRepository(t, override)
				planIsHonest(t, root, "config/unit.ts", solutionTests...)
				planIsHonest(t, root, "other/lib/sum.ts", "src/sum.test.ts")
			})
		}
	}
}

// TJAA-V0-1188 (V1-5844): ways to start Vitest that change nothing the reader relies on stay quiet.
func TestVitestPlainRunsStayQuiet_V1_5844(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"scripts":        {"package.json": vitestPackage(`"test":"vitest run","watch":"vitest","cov":"vitest run --coverage --reporter=dot","one":"X=1 vitest run src/a.test.ts -t \"a b\" && vite build --config vite.x.ts","ci":"npm test -- --run && npm run cov"`)},
		"own config":     {"package.json": vitestPackage(`"test":"vitest run --config ./vitest.config.ts"`)},
		"command list":   {".corvint/test-commands.json": `{"vitest":["npx","vitest","run"],"other":["tool","--config","x"]}`},
		"workflow":       {"ci.yml": "steps:\n  - run: npx vitest run # --config x\n  - run: npm test\n    with: { config: x }\n"},
		"shell":          {"run.sh": "#!/bin/sh\nset -e\n# vitest --config x\nnpx vitest run --reporter=json --outputFile=out.json\nother --config \"$1\"\n"},
		"documents":      {"README.md": "Run `vitest --config config/unit.ts`.\n", "notes.txt": "vitest --config x\n"},
		"types":          {"src/env.d.ts": "/// <reference types=\"vitest/config\" />\n", "tsconfig.x.json": `{"compilerOptions":{"types":["vitest/globals"]}}`},
		"lock file":      {"package-lock.json": `{"packages":{"node_modules/vitest":{"bin":{"vitest":"vitest.mjs"}}}}`},
		"plain mentions": {"src/lib/word.ts": "// vitest --config x\nimport type {} from 'vitest';\nexport const word = 'w';\n"},
		"type import":    {"src/lib/report.ts": "import type { Reporter } from 'vitest/node';\nexport type Own = Reporter;\n"},
		"package entry":  {"src/lib/match.ts": "import '@scope/matchers/vitest';\nimport 'matchers/vitest';\n", "package.json": `{"scripts":{"test":"vitest run"},"devDependencies":{"vitest":"4.0.0","@scope/matchers":"1.0.0","matchers":"1.0.0"}}`},
	} {
		for setting, base := range map[string]map[string]string{"alias": {}, "no alias": noAliases(nil)} {
			t.Run(name+"/"+setting, func(t *testing.T) {
				override := maps.Clone(base)
				maps.Copy(override, files)
				plan := aliasPlan(t, solutionRepository(t, override), "src/lib/sum.ts")
				if want := []string{"src/sum.test.ts", "src/twice.test.ts"}; len(plan.Unknown) != 0 || !slices.Equal(selectedTests(plan), want) {
					t.Errorf("selected %v, unknown %v; want %v and none", selectedTests(plan), plan.Unknown, want)
				}
			})
		}
	}
}

// TJAA-V0-1178, SLF-V1-004 (V1-5844): the calls that load or replace a module by name are edges, and one
// that cannot be read is an unknown.
func TestMockLoadersAreEdges_V1_5844(t *testing.T) {
	calls := []string{
		"await vi.importActual('%s')", "await vi.importMock('%s')", "vi.mock('%s')", "vi.doMock('%s')", "vi.unmock('%s')", "vi.doUnmock('%s')",
		"await vi.importActual<typeof import('%s')>('%s')", "await vitest.importActual('%s')", "vitest.mock('%s')",
		"await vi?.importActual('%s')", "await vi['importActual']('%s')", "await v.importActual('%s')", "v.doMock('%s')",
		"const { importActual } = vi; await importActual('%s')", "const { importActual: real } = vi; await real('%s')",
		"await vi.importActual(`%s`)", "await vi.importActual('%s' + '')", "await vi.importActual(name)",
		"jest.requireActual('%s')", "jest.requireMock('%s')", "jest.mock('%s')", "jest.unmock('%s')", "jest.dontMock('%s')",
		"jest.deepUnmock('%s')", "jest.createMockFromModule('%s')", "jest.genMockFromModule('%s')", "jest.unstable_unmockModule('%s')",
		"const { requireActual } = jest; requireActual('%s')",
	}
	for _, call := range calls {
		for setting, base := range map[string]map[string]string{"alias": {}, "no alias": noAliases(nil)} {
			t.Run(call+"/"+setting, func(t *testing.T) {
				spelled := map[string]string{"alias": "@/lib/sum", "no alias": "./lib/sum"}[setting]
				override := maps.Clone(base)
				override["src/m.test.ts"] = "import { test, vi, vitest } from 'vitest';\nconst name = './lib/' + 'sum';\ntest('m', async () => { " + strings.ReplaceAll(call, "%s", spelled) + "; });\n"
				if strings.Contains(call, "v.") {
					override["src/m.test.ts"] = strings.Replace(override["src/m.test.ts"], "test, vi,", "test, vi as v,", 1)
				}
				planIsHonest(t, solutionRepository(t, override), "src/lib/sum.ts", "src/m.test.ts")
			})
		}
	}
	// A module that only names itself is still changed.
	root := solutionRepository(t, map[string]string{"src/m.ts": "import { vi } from 'vitest';\nexport const real = () => vi.importActual('@/lib/sum');\n", "src/m.test.ts": "import { test } from 'vitest';\nimport './m';\ntest('m', () => {});\n"})
	planIsHonest(t, root, "src/lib/sum.ts", "src/m.test.ts")
}

// TJAA-V0-1189 (V1-5844): a config option that names a file or a module, or that this reader does not
// know, keeps the suite, with and without aliases.
func TestVitestOptionFilesAreNotSilent_V1_5844(t *testing.T) {
	const own = `./src/own.ts`
	for name, option := range map[string]string{
		"environment":               `test: { environment: "` + own + `" }`,
		"environment by name":       `test: { environment: chosen }`,
		"reporters":                 `test: { reporters: ["` + own + `"] }`,
		"reporter with options":     `test: { reporters: ["default", ["` + own + `", {}]] }`,
		"reporter text":             `test: { reporters: "` + own + `" }`,
		"snapshotSerializers":       `test: { snapshotSerializers: ["` + own + `"] }`,
		"snapshotEnvironment":       `test: { snapshotEnvironment: "` + own + `" }`,
		"runner":                    `test: { runner: "` + own + `" }`,
		"quoted runner":             `test: { "runner": "` + own + `" }`,
		"pool":                      `test: { pool: "` + own + `" }`,
		"diff":                      `test: { diff: "` + own + `" }`,
		"coverage provider":         `test: { coverage: { provider: "custom", customProviderModule: "` + own + `" } }`,
		"coverage reporter":         `test: { coverage: { reporter: ["` + own + `"] } }`,
		"exec arguments":            `test: { execArgv: ["--import", "` + own + `"] }`,
		"pool exec arguments":       `test: { poolOptions: { forks: { execArgv: ["--import", "` + own + `"] } } }`,
		"typecheck":                 `test: { typecheck: { tsconfig: "` + own + `" } }`,
		"browser":                   `test: { browser: { enabled: true, provider: "` + own + `" } }`,
		"sequencer":                 `test: { sequence: { sequencer: chosen } }`,
		"environmentMatchGlobs":     `test: { environmentMatchGlobs: [["src/**", "` + own + `"]] }`,
		"unknown test option":       `test: { someNewOption: "` + own + `" }`,
		"unknown option":            `someNewOption: "` + own + `"`,
		"jsxInject":                 `esbuild: { jsxInject: "import '` + own + `'" }`,
		"jsxImportSource":           `esbuild: { jsxImportSource: "` + own + `" }`,
		"oxc":                       `oxc: { jsxInject: "import '` + own + `'" }`,
		"css":                       `css: { postcss: "` + own + `" }`,
		"plugin":                    `plugins: [{ name: "x", load: () => chosen }]`,
		"plugin with a file":        `plugins: [tool({ file: "` + own + `" })]`,
		"environment set by spread": `test: { ...chosen }`,
	} {
		for setting, base := range map[string]map[string]string{"alias": {}, "no alias": noAliases(nil), "vite config": noAliases(map[string]string{"vitest.config.ts": ""})} {
			t.Run(name+"/"+setting, func(t *testing.T) {
				alias, file := "", "vitest.config.ts"
				if setting == "alias" {
					alias = "  resolve: { alias: { \"@\": fileURLToPath(new URL(\"./src\", import.meta.url)) } },\n"
				}
				override := maps.Clone(base)
				module := "vitest/config"
				if setting == "vite config" {
					file, module = "vite.config.ts", "vite"
					option = strings.Replace(option, "test: ", `"test": `, 1)
				}
				override[file] = "import { fileURLToPath, URL } from 'node:url';\nimport { defineConfig } from '" + module + "';\nimport { tool } from 'tool';\nconst chosen: any = {};\nexport default defineConfig({\n" + alias + "  " + option + ",\n});\n"
				override["src/own.ts"] = "export const own = 1;\n"
				override["src/own.test.ts"] = "import { test } from 'vitest';\nimport './own';\ntest('own', () => {});\n"
				planIsHonest(t, solutionRepository(t, override), "src/own.ts", append([]string{"src/own.test.ts"}, solutionTests...)...)
			})
		}
	}
	// The option names a file outside the config's folder: the config's own tests still depend on it.
	root := solutionRepository(t, noAliases(map[string]string{
		"vitest.config.ts": "", "web/vitest.config.ts": "export default { test: { environment: '../shared/env.ts' } };\n",
		"web/a.test.ts": "import { test } from 'vitest';\ntest('a', () => {});\n", "shared/env.ts": "export default {};\n",
	}))
	planIsHonest(t, root, "shared/env.ts", "web/a.test.ts")
	// A plain vite.config is what Vitest loads when no vitest.config is beside it.
	root = solutionRepository(t, noAliases(map[string]string{"vitest.config.ts": "", "vite.config.ts": "export default {};\n"}))
	planIsHonest(t, root, "vite.config.ts", solutionTests...)
	// Without an alias proof the config's own table is a second resolver.
	root = solutionRepository(t, noAliases(map[string]string{
		"package.json":     `{"devDependencies":{"vitest":"4.0.0","left":"1.0.0"}}`,
		"vitest.config.ts": "export default { resolve: { alias: { left: '/src/lib/word.ts' } } };\n",
		"src/m.test.ts":    "import { test } from 'vitest';\nimport 'left';\ntest('m', () => {});\n",
	}))
	planIsHonest(t, root, "src/lib/word.ts", "src/m.test.ts")
}

// TJAA-V0-1189 (V1-5844): the options that name no file stay quiet, so an ordinary config still narrows.
func TestVitestPlainOptionsStayQuiet_V1_5844(t *testing.T) {
	const options = `test: {
    environment: "jsdom", globals: true, passWithNoTests: true, maxWorkers: "50%", testTimeout: 5_000, pool: "forks",
    reporters: ["default", ["junit", { outputFile: "junit.xml" }]], retry: 1, restoreMocks: true,
    coverage: { enabled: true, provider: "v8", reporter: ["text", "lcov"], thresholds: { lines: 90 } },
    sequence: { shuffle: true }, env: { A: "b" },
  },
  define: { __X__: "1" }, server: { port: 1 }, build: { outDir: "dist" }, esbuild: { target: "es2022", jsx: "automatic" },`
	for name, override := range map[string]map[string]string{
		"alias":    {"vitest.config.ts": strings.Replace(vitestURLAlias, `test: { environment: "node" },`, options, 1)},
		"no alias": noAliases(map[string]string{"package.json": `{"devDependencies":{"vitest":"4.0.0","@vitejs/plugin-react":"5.0.0"}}`, "vitest.config.ts": "import react from '@vitejs/plugin-react';\nimport { defineConfig } from 'vitest/config';\nexport default defineConfig({ plugins: [react()], " + options + " });\n"}),
	} {
		t.Run(name, func(t *testing.T) {
			plan := aliasPlan(t, solutionRepository(t, override), "src/lib/sum.ts")
			if want := []string{"src/sum.test.ts", "src/twice.test.ts"}; len(plan.Unknown) != 0 || !slices.Equal(selectedTests(plan), want) {
				t.Errorf("selected %v, unknown %v; want %v and none", selectedTests(plan), plan.Unknown, want)
			}
		})
	}
}

// TJAA-V0-1174 (V1-5844): an alias key that is a whole address claims the imports the scan calls external.
func TestVitestAliasClaimsAddresses_V1_5844(t *testing.T) {
	for _, key := range []string{"node:fs", "https://x.example/m", "fs", "data:text/javascript,1"} {
		t.Run(key, func(t *testing.T) {
			root := solutionRepository(t, map[string]string{
				"vitest.config.ts": strings.Replace(vitestURLAlias, "alias: {", `alias: { "`+key+`": fileURLToPath(new URL("./src/own.ts", import.meta.url)),`, 1),
				"src/own.ts":       "export const own = 1;\n",
				"src/own.test.ts":  "import { test } from 'vitest';\nimport './own';\ntest('own', () => {});\n",
				"src/n.test.ts":    "import { test } from 'vitest';\nimport '" + key + "';\ntest('n', () => {});\n",
			})
			planIsHonest(t, root, "src/own.ts", "src/own.test.ts", "src/n.test.ts")
		})
	}
}

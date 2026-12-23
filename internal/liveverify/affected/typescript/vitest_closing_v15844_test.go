// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"fmt"
	"maps"
	"strings"
	"testing"
)

const closingUnit = "export default { test: { root: '..', setupFiles: ['./setup.ts'] } };\n"

// closingRepository is a project whose second config loads ./setup, which loads src/lib/word. Only
// src/word.test.ts imports that module itself.
func closingRepository(t *testing.T, base, files map[string]string) string {
	t.Helper()
	override := maps.Clone(base)
	override["config/unit.ts"] = closingUnit
	override["setup.ts"] = "import './src/lib/word';\n"
	maps.Copy(override, files)
	return solutionRepository(t, override)
}

func closingSettings() map[string]map[string]string {
	return map[string]map[string]string{"alias": {}, "no alias": noAliases(nil)}
}

// TJAA-V0-1188 (V1-5844): a workspace file defines projects whatever its extension is and however
// plain its value looks, also in a repository where nothing else names Vitest.
func TestVitestWorkspaceFiles_V1_5844(t *testing.T) {
	bodies := map[string]string{
		"inline project": "export default ['packages/*', { test: { name: 'unit', setupFiles: ['./setup.ts'] } }];\n",
		"path":           "export default ['./config/unit.ts'];\n",
		"extends":        "export default [{ extends: './vite.config.ts', test: { setupFiles: ['./setup.ts'] } }];\n",
	}
	names := []string{"packages/a/vitest.workspace.ts", ".config/vitest.workspace.ts", ".config/vitest.workspace.json"}
	for _, stem := range []string{"vitest.workspace", "vitest.projects"} {
		for _, extension := range []string{".ts", ".js", ".mjs", ".cjs", ".mts", ".cts", ".json"} {
			names = append(names, stem+extension)
		}
	}
	for setting, base := range closingSettings() {
		for form, body := range bodies {
			for _, name := range names {
				text := body
				if strings.HasSuffix(name, ".json") {
					text = `["packages/*"]`
				}
				root := closingRepository(t, base, map[string]string{name: text})
				for _, changed := range []string{"src/lib/word.ts", name} {
					if plan := aliasPlan(t, root, changed); len(plan.Unknown) == 0 {
						t.Errorf("%s, %s, %s: change to %s selects %v with no unknown", setting, form, name, changed, selectedTests(plan))
					}
				}
			}
		}
	}
	root := closingRepository(t, noAliases(nil), map[string]string{"vitest.config.ts": "", "package.json": "{}", "vitest.workspace.ts": bodies["path"]})
	if plan := aliasPlan(t, root, "src/lib/word.ts"); len(plan.Unknown) == 0 {
		t.Errorf("a workspace file alone: selected %v with no unknown", selectedTests(plan))
	}
	for name, want := range map[string]bool{
		"vitest.workspace.ts": true, "vitest.projects.json": true, "vitest.workspaces.ts": false, "vitest.workspace": false, "my.vitest.workspace.ts": false, "vitest.config.ts": false,
	} {
		if vitestWorkspaceName(name) != want {
			t.Errorf("%s is a workspace file: want %v", name, want)
		}
	}
}

// TJAA-V0-1175, TJAA-V0-1184, TJAA-V0-1189 (V1-5844): Vitest finds a config by its exact name, so a
// config with one more word in its name does not stand in for the vite.config beside it.
func TestVitestConfigNames_V1_5844(t *testing.T) {
	const extra = "import { defineConfig } from 'vitest/config';\nexport default defineConfig({ test: { globals: true } });\n"
	const vite = "import { defineConfig } from 'vite';\nimport p from './plugin';\nexport default defineConfig({ plugins: [p()] });\n"
	const plugin = "import './src/lib/word';\nexport default () => ({ name: 'p' });\n"
	for _, word := range []string{"e2e", "integration"} {
		scripts := vitestPackage(`"test":"vitest run","e2e":"vitest run --config vitest.config.` + word + `.ts"`)
		for _, base := range closingSettings() {
			root := closingRepository(t, base, map[string]string{
				"package.json": scripts, "vitest.config.ts": "", "vitest.config." + word + ".ts": extra, "vite.config.ts": vite, "plugin.ts": plugin,
			})
			planIsHonest(t, root, "src/lib/word.ts", solutionTests...)
			planIsHonest(t, root, "vite.config.ts", solutionTests...)
			// The same below a folder of its own.
			nested := map[string]string{"web/package.json": scripts, "web/vitest.config." + word + ".ts": extra, "web/vite.config.ts": vite, "web/plugin.ts": plugin}
			for name, body := range map[string]string{"src/lib/word.ts": "export const word = 'w';\n", "src/word.test.ts": "import { test } from 'vitest';\nimport './lib/word';\ntest('word', () => {});\n", "src/own.test.ts": "import { test } from 'vitest';\ntest('own', () => {});\n"} {
				nested["web/"+name] = body
			}
			planIsHonest(t, closingRepository(t, base, nested), "web/src/lib/word.ts", "web/src/word.test.ts", "web/src/own.test.ts")
			// A folder without a config of its own takes the one above it.
			delete(nested, "web/vite.config.ts")
			root = closingRepository(t, base, nested)
			planIsHonest(t, root, "vitest.config.ts", append([]string{"web/src/word.test.ts", "web/src/own.test.ts"}, solutionTests...)...)
			// So do its tests, whatever the config above it is called and holds.
			for _, options := range []string{"setupFiles: ['./setup.ts']", "include: ['**/*.test.ts'], setupFiles: ['./setup.ts']", "include: ['**/*.test.ts'], globalSetup: './setup.ts'"} {
				for _, name := range []string{"vitest.config.ts", "vite.config.ts"} {
					nested["vitest.config.ts"] = ""
					delete(nested, "vite.config.ts")
					nested[name] = "import { defineConfig } from 'vitest/config';\nexport default defineConfig({ test: { " + options + " } });\n"
					root = closingRepository(t, base, nested)
					for _, changed := range []string{name, "setup.ts", "src/lib/word.ts"} {
						planIsHonest(t, root, changed, append([]string{"web/src/word.test.ts", "web/src/own.test.ts"}, solutionTests...)...)
					}
				}
			}
		}
	}
	// The aliases that count are those of the vite.config, here not the ones TypeScript reads.
	moved := map[string]string{"vitest.config.ts": "", "vitest.config.e2e.ts": vitestURLAlias, "vite.config.ts": strings.Replace(vitestURLAlias, "./src", "./other", 1), "other/lib/word.ts": "export const word = 'o';\n"}
	if plan := aliasPlan(t, solutionRepository(t, moved), "other/lib/word.ts"); !strings.Contains(fmt.Sprint(plan.Unknown), "path-alias-unresolved:vite.config.ts") {
		t.Errorf("alias of vite.config.ts: unknown %v", plan.Unknown)
	}
	// Nor do the patterns of a config with one more word say what a plain run leaves out.
	for name, changes := range map[string]map[string]string{
		"vite.config beside it": {"vite.config.ts": "export default { plugins: [] }\n"},
		"dedicated below":       {"web/vitest.config.ts": gardenConfig},
	} {
		changes["vitest.config.ts"], changes["vitest.config.e2e.ts"] = "export {}\n", gardenConfig
		files := storyGarden(changes)
		delete(files, "vitest.config.ts")
		if result := unitsOf(t, garden(t, files)); !frontierAt(result, FrontierUnknownRunner, "src/bed.stories.tsx") {
			t.Errorf("%s: frontier=%s", name, unresolvedKinds(result))
		}
	}
	// A run without a config collects by the default patterns, not by those of a config it is not given.
	narrow := "import { defineConfig } from 'vitest/config';\nexport default defineConfig({ test: { include: ['e2e/**/*.test.ts'] } });\n"
	planIsHonest(t, closingRepository(t, noAliases(nil), map[string]string{
		"vitest.config.ts": "", "vitest.config.e2e.ts": narrow, "web/vitest.config.ts": narrow, "web/package.json": vitestPackage(`"test":"vitest run"`),
		"web/e2e/a.test.ts": "import { test } from 'vitest';\ntest('a', () => {});\n",
	}), "src/lib/word.ts", "src/word.test.ts")
	for name, want := range map[string]bool{
		"vitest.config.ts": true, "vitest.config.mts": true, "vitest.config.cts": true, "vitest.config.js": true, "vitest.config.mjs": true, "vitest.config.cjs": true,
		"vitest.config.e2e.ts": false, "vitest.config.json": false, "vitest.config.tsx": false, "vitest.config": false, "vite.config.ts": false, "vitest.configuration.ts": false,
	} {
		if foundVitestConfig(name) != want {
			t.Errorf("Vitest finds %s: want %v", name, want)
		}
	}
}

// TJAA-V0-1188 (V1-5844): the types of one import let `vitest/node` pass, and no statement beside it.
func TestVitestTypeImportIsOneClause_V1_5844(t *testing.T) {
	read := vitestInvocations{scripts: map[string]bool{}, configs: map[string]bool{}}
	const start = "import { startVitest } from 'vitest/node'\nawait startVitest('test', [], { config: 'config/unit.ts' })\n"
	loud := map[string]string{
		"alias":             "export type Mode = number\n" + start,
		"object":            "export type M = {\n a: 1\n}\n" + start,
		"export, alias":     "export type {A} from './a'\nexport type B = string\n" + start,
		"local export":      "export type { A }\n" + start,
		"star":              "export type { A }\nexport * from 'vitest/node'\n",
		"import, names":     "import type { A } from './a'\n" + start,
		"import, import":    "import type A from './a'\n" + start,
		"generic":           "export type List<A> = A[]\n" + start,
		"config":            "export type Mode = number\nimport { defineConfig } from 'vitest/config'\nexport default defineConfig({})\n",
		"value named type":  "import type from 'vitest/node'\ntype.startVitest('test')\n",
		"type and a space":  "import type  from 'vitest/node'\ntype.startVitest('test')\n",
		"default and names": "import type, { startVitest } from 'vitest/node'\nstartVitest('test')\n",
		"names of a value":  "import { type A, startVitest } from 'vitest/node'\nstartVitest('test')\n",
	}
	for name, body := range loud {
		if !read.module("tools/run.ts", body) {
			t.Errorf("%s: %q passes", name, body)
		}
		if name == "config" {
			continue
		}
		for setting, base := range closingSettings() {
			root := closingRepository(t, base, map[string]string{"tools/run.ts": body, "tools/a.ts": "export type A = 1;\n"})
			if plan := aliasPlan(t, root, "src/lib/word.ts"); len(plan.Unknown) == 0 {
				t.Errorf("%s, %s: selected %v with no unknown", name, setting, selectedTests(plan))
			}
		}
	}
	for setting, base := range closingSettings() {
		config := "export type Mode = number\nimport { defineConfig } from 'vitest/config'\nexport default defineConfig({ test: { setupFiles: ['./setup.ts'] } })\n"
		if plan := aliasPlan(t, closingRepository(t, base, map[string]string{"config/other.ts": config}), "src/lib/word.ts"); len(plan.Unknown) == 0 {
			t.Errorf("config, %s: selected %v with no unknown", setting, selectedTests(plan))
		}
	}
	for _, body := range []string{
		"import type { A } from 'vitest/node'\n", "import type {\n  A,\n  B as C,\n} from 'vitest/node'\n", "import type{A}from'vitest/node'\n", "import type A from 'vitest/node'\n",
		"import type * as A from 'vitest/node'\n", "import type $a from 'vitest/node'\n", "export type { A } from 'vitest/node'\n", "export type * from 'vitest/node'\n", "export type * as A from 'vitest/node'\n",
		"type A = typeof import('vitest/node')\n", "export type Mode = number\nimport type { A } from 'vitest/node'\n",
	} {
		if read.module("a.ts", body) {
			t.Errorf("%q is refused", body)
		}
	}
}

// TJAA-V0-1188 (V1-5844): a `#` ends a line only where it surely starts a comment.
func TestVitestHashInText_V1_5844(t *testing.T) {
	const run = " && npx vitest run --config config/unit.ts\n"
	const step = "a:\n  steps:\n    - run: "
	loud := []struct{ name, body string }{
		// An escaped quote before it.
		{"a.sh", "echo \"suite \\\"unit # 1\\\" starts\"" + run},
		{"Makefile", "x:\n\techo \"suite \\\"unit # 1\\\" starts\"" + run},
		{"ci.yml", step + "|\n        echo \"suite \\\"unit # 1\\\" starts\"" + run},
		{"ci.yml", step + "\"echo \\\"x # y\\\" && npx vitest run --config config/unit.ts\"\n"},
		{"ci.yml", step + "\"echo \\\"x\\\" # y && npx vitest run --config config/unit.ts\"\n"},
		// A quote opened on an earlier line.
		{"a.sh", "echo \"a\n# b\"" + run},
		{"a.sh", "echo 'a\n b # c'" + run},
		{"Makefile", "x:\n\techo \"a \\\n # b\"" + run},
		{"Makefile", "define X\necho 'a\n# b'" + run + "endef\n"},
		{"Dockerfile", "RUN echo 'a \\\n b # c'" + run},
		{"Dockerfile", "RUN echo \"a \\\n  # say \"x\n b # c\"" + run},
		{"Dockerfile", "LABEL a=it's\nRUN echo 'x # y'" + run},
		{"Dockerfile", "RUN <<E\necho \"a\n# b\"" + run + "E\n"},
		{"ci.yml", step + "|\n        echo \"a\n        # b\"" + run},
		{"ci.yml", step + "\"echo a\n        # b && npx vitest run --config config/unit.ts\"\n"},
		{"ci.yml", "a:\n  run:\n    \"echo a\n    # b && npx vitest run --config config/unit.ts\"\n"},
		{"ci.yml", "a:\n  - \"echo a\n    # b && npx vitest run --config config/unit.ts\"\n"},
		{"a.toml", "run = '''\necho \"it is\"\n# b''' && npx vitest run --config config/unit.ts\n"},
		{"a.sh", "cat <<X\nit's\nX\necho 'a\n# b'" + run},
		{"a.sh", "x=$'a\\'\n# b'" + run},
		{"a.ps1", "echo \"a`\"\n# b\"" + run},
		// A `#` that is text for another reason.
		{"a.sh", "[[ $a =~ x\\ # ]]" + run},
		{"a.sh", "x=$'a\\' # b'" + run},
		{"a.sh", "echo a\\\n# b" + run},
		{"a.sh", "echo ${a/ #/}" + run},
		{"a.sh", "echo \"$(echo \"a # b\")\"" + run},
		{"a.sh", "x=\"$(\n  echo \"a # b\"" + run},
		{"a.sh", "x=\"$(echo \"a\n # b\")\"" + run},
		{"a.sh", "echo `echo # b`" + run},
		{"Makefile", "x:\n\techo a\\\n\t# b" + run},
		{"a.sh", "echo $$'a\\' 'x # y'" + run},
		{"a.sh", "echo \\$'a\\' 'x # y'" + run},
		{"a.sh", "echo $\\\n$'a\\' 'x # y'" + run},
		{"ci.yml", step + "|\n        echo $$'a\\' 'x # y'" + run},
		{"a.ps1", "echo \"a`\" # b\"" + run},
		{"a.ps1", "echo \"C:\\\" ; echo \"x # y\"" + run},
		{"a.ps1", "<# a\n#> npx vitest run --config config/unit.ts\n"},
		{"a.fish", "echo 'a\\' # b'" + run},
		{"ci.yml", "a:\n  - runs-on: windows-latest\n    run: |\n        echo \"C:\\\" ; echo \"x # y\"" + run},
		{"ci.yml", "a:\n  - shell: pwsh\n    run: |\n        cd C:\\'x # y'" + run},
		{"ci.yml", "a:\n  - run: |\n        cd C:\\'x # y'" + run + "    shell: pwsh\n"},
		{"ci.yml", "a:\n  - shell: cmd\n    run: |\n        echo a # b" + run},
		{"ci.yml", "a:\n  - run: |\n        echo a # b" + run + "    shell: \"cmd\"\n"},
		{"ci.yml", "vmImage: windows-latest\nsteps:\n  - script: |\n        echo a # b" + run},
		{"ci.yml", step + "|\n        <# a\n        #> npx vitest run --config config/unit.ts\n"},
		// Where a value of YAML ends.
		{"ci.yml", "a:\n  - run: |\n      echo b\n    name: Dog's\n  - run: 'echo \"x # y\" && npx vitest run --config config/unit.ts'\n"},
		{"ci.yml", "\"a b\": dog's\nrun: 'echo \"x\" # y && npx vitest run --config config/unit.ts'\n"},
		{"ci.yml", "\"a b\": dog's\nb: 1\nrun: 'echo x\n  # y && npx vitest run --config config/unit.ts'\n"},
		{"ci.yml", "a: [\"b\n  # c\", 'npx vitest run --config config/unit.ts']\n"},
		{"ci.yml", "a:\n  - run: >-\n      echo \"a\n      # b\"" + run},
		{"ci.yml", "a:\n  - run: | # it's\n      echo \"a\n      # b\"" + run},
		{"ci.yml", "a:\n  - \"echo: a # b && npx vitest run --config config/unit.ts\"\n"},
		{"ci.yml", "a:\n  - 'echo: a # b && npx vitest run --config config/unit.ts'\n"},
		{"ci.yml", step + "|\n        <# a\n        # b #> npx vitest run --config config/unit.ts\n"},
		{"ci.yml", "a: {b: dog's, run: 'echo x # y && npx vitest run --config config/unit.ts'}\n"},
		{"ci.yml", "a: {b: dog's, run: 'echo \"x # y\" && npx vitest run --config config/unit.ts'}\n"},
		{"ci.yml", "a:\n  - - |\n      echo b\n    - Dog's\n    - 'echo x # y && npx vitest run --config config/unit.ts'\n"},
		{"ci.yml", "a:\n  - shell: pwsh\n    run: |\n        echo \"`n`\"a # b\"" + run},
		{"ci.yml", "a:\n  - |\n    echo \"a\n    # b\"" + run},
		{"ci.yml", "a: [\"b\n  c\", dog's, 'e\n  # f && npx vitest run --config config/unit.ts']\n"},
		{"ci.yml", "a: [dog's, 'e\n  # f && npx vitest run --config config/unit.ts']\n"},
		{"ci.yml", "a: [dog's, 'e\n  f: g # h && npx vitest run --config config/unit.ts']\n"},
		{"ci.yml", "a: [b 'c, d]\ne: 'x # y && npx vitest run --config config/unit.ts'\n"},
		// The setting for every Node process, and a script.
		{"a.sh", "echo \"a\n# b\" && export NODE_OPTIONS=--import=./a.mjs\n"},
		{"a.sh", "echo \"a\n# b\" && npm run test -- --config config/unit.ts\n"},
		{"a.sh", "echo \"a\n# b\" && npm run $X -- --config config/unit.ts\n"},
	}
	read := vitestInvocations{scripts: map[string]bool{"test": true}, configs: map[string]bool{}}
	for _, row := range loud {
		if _, token := read.commandFile(row.name, row.body); token == "" {
			t.Errorf("%s %q passes", row.name, row.body)
		}
		if strings.Contains(row.body, "NODE_OPTIONS") {
			continue
		}
		for setting, base := range closingSettings() {
			if plan := aliasPlan(t, closingRepository(t, base, map[string]string{row.name: row.body}), "src/lib/word.ts"); len(plan.Unknown) == 0 {
				t.Errorf("%s, %s %q: selected %v with no unknown", setting, row.name, row.body, selectedTests(plan))
			}
		}
	}
	for _, row := range []struct{ name, body string }{
		{"a.sh", "npx vitest run # --config x\n"},
		{"a.sh", "# npx vitest run --config x, don't\necho 'a' \"b\" # vitest\n# the test\n"},
		{"a.sh", "echo \"it's\" # vitest --config x\nx='a\nb'\n# vitest --config x\n"},
		{"a.sh", "f() {\n  # vitest --config x\n  [ \"$a\" ] # vitest --config x\n}\n"},
		{"a.sh", "case $a in\n  b) # vitest --config x\nesac\n"},
		{"a.sh", "cat <<X\nit is\nX\n# vitest --config x\n"},
		{"Makefile", "# don't vitest --config x\nx: # vitest --config x\n\tnpx vitest run # b\n"},
		{"Dockerfile", "# vitest --config x\nRUN npx vitest run # b\n"},
		{"ci.yml", "a:\n  steps:\n    - name: Don't\n    # vitest --config x\n    - run: npx vitest run # --config x\n"},
		{"ci.yml", "a:\n  steps:\n    - run: |\n        node -e '\n        1'\n    - run: |\n        # vitest --config x\n        npx vitest run\n"},
		{"ci.yml", "a:\n  - run: |\n      echo it's\n    name: Dog's # vitest --config x\n  # vitest --config x\n  - run: |\n      npx vitest run\n"},
		{"ci.yml", "a:\n  b: \"it's\" # vitest --config x\n  c: 'd\n    e'\n  # vitest --config x\n  f: [\"g\", 'h'] # vitest --config x\n"},
		{"ci.yml", "a:\n  - run: |\n      echo \"a \\\"b\\\" c\" # vitest --config x\n      x=\"${y//\\\"/}\"\n      # vitest --config x\n"},
		{"a.sh", "x=\"${y//\\\"/}\"\n# vitest --config x\nx=\"$(cd \"$(dirname \"$0\")\" && pwd)\" # vitest --config x\nfoo \\\n  # vitest --config x\n"},
		{"a.sh", "x='a\\' # vitest --config x\nx=$'a\\'b' # vitest --config x\nx=`echo a` # vitest --config x\ny=$(foo \"a\" |\n  bar) # vitest --config x\n"},
		{"Makefile", "x:\n\techo \"a \\\n\t b\"\n# vitest --config x\n"},
		{"ci.yml", "a: |\n  echo b\nb: Dog's\nc: 1 # vitest --config x\n"},
		{"ci.yml", "a: |\n  it's\nb: 1 # vitest --config x\n"},
		{"ci.yml", "a: |\n  x='b' # vitest --config x\n"},
		{"ci.yml", "a: !!str |\n  x='b' # vitest --config x\n"},
		{"Dockerfile", "RUN a \\\n  # it's vitest --config x\n  && b\n# vitest --config x\n"},
		{"ci.yml", "a:\n  b:\n    # vitest --config x\n    c: \"d\"\n"},
		{"a.toml", "# vitest --config x\na = \"b\" # vitest --config x\n"},
		{"a.sh", "$'a\\'b' # vitest --config x\nx $'a' # vitest --config x\n"},
		{"ci.yml", "a:\n  - shell: pwsh\n    run: |\n        echo 'x' # vitest --config x\n"},
		{"ci.yml", "runs-on: windows-latest\na:\n  - run: |\n        # vitest --config x\n        npx vitest run\n"},
		{"ci.yml", "a:\n  script: |\n    # vitest --config x\n    npx vitest run\n"},
	} {
		if at, token := read.commandFile(row.name, row.body); token != "" {
			t.Errorf("%s %q is refused at %d, %q", row.name, row.body, at, token)
		}
	}
}

// TJAA-V0-1188 (V1-5844): pnpm runs every script whose name a `/pattern/` matches.
func TestVitestScriptPattern_V1_5844(t *testing.T) {
	const scripts = `"test":"vitest run","t:u":"vitest run"`
	read := vitestInvocations{scripts: map[string]bool{"t:u": true}, configs: map[string]bool{}}
	for _, line := range []string{
		"pnpm run /^t:.*/ --config config/unit.ts", `pnpm run "/^t:.*/" --config config/unit.ts`, "pnpm run '/^t:.*/' --config config/unit.ts", "pnpm run --parallel /^t/ --config config/unit.ts",
		"pnpm --filter web run --reporter append-only /^t/ --config config/unit.ts", "pnpm run-script /^t/ --config config/unit.ts", "pnpm /^t:.*/ --config config/unit.ts",
		`pnpm run "/^(t:u|x y)$/" --config config/unit.ts`, "npm run /^t/ --config config/unit.ts",
	} {
		if read.command(line, ".") == "" {
			t.Errorf("%q passes", line)
		}
		quoted := strings.ReplaceAll(line, `"`, `\"`)
		for kind, files := range map[string]map[string]string{
			"script": {"package.json": vitestPackage(scripts + `,"own":"` + quoted + `"`)},
			"shell":  {"package.json": vitestPackage(scripts), "run.sh": line + "\n"},
			"step":   {"package.json": vitestPackage(scripts), ".github/workflows/ci.yml": "a:\n  steps:\n    - run: |\n        " + line + "\n"},
			"json":   {"package.json": vitestPackage(scripts), "tasks.json": `{"command":"` + quoted + `"}`},
		} {
			for setting, base := range closingSettings() {
				if plan := aliasPlan(t, closingRepository(t, base, files), "src/lib/word.ts"); len(plan.Unknown) == 0 {
					t.Errorf("%q, %s, %s: selected %v with no unknown", line, kind, setting, selectedTests(plan))
				}
			}
		}
	}
	// In a list of words, and in a program that starts others.
	for name, body := range map[string]string{
		"tasks.json": `{"command":"pnpm","args":["run","/^t:.*/","--config","config/unit.ts"]}`, ".corvint/test-commands.json": `{"unit":["pnpm","run","/^t:.*/"]}`,
		"tools/run.mjs": "import { execSync } from 'node:child_process';\nexecSync('pnpm run /^t:.*/ --config config/unit.ts');\n",
		"tools/run.py":  "import subprocess\nsubprocess.run('pnpm run /^t:.*/ --config config/unit.ts', shell=True)\n",
	} {
		if plan := aliasPlan(t, closingRepository(t, noAliases(nil), map[string]string{"package.json": vitestPackage(scripts), name: body}), "src/lib/word.ts"); len(plan.Unknown) == 0 {
			t.Errorf("%s: selected %v with no unknown", name, selectedTests(plan))
		}
	}
	if at, token := read.document("tasks.json", `{"ignore":["/dist/","/build/"],"args":["run","/t"]}`); token != "" {
		t.Errorf("a list of paths is refused at %d, %q", at, token)
	}
	for _, line := range []string{"npx /opt/tool x", "npm --prefix /opt/web run lint", "npm run lint /opt/web", "node /opt/run /x/", "pnpm run lint", "pnpm run lint /opt/web", "pnpm --dir / run lint", "npm ci --cache /opt/npm/"} {
		if token := read.command(line, "."); token != "" {
			t.Errorf("%q is refused at %q", line, token)
		}
	}
}

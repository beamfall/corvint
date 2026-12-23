// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TJAA-V0-1188 (V1-5844): a start of Vitest that is not a whole line of the closed grammar keeps the
// suite, whatever form it has.
func TestVitestStartsOutsideTheGrammar_V1_5844(t *testing.T) {
	const unit = `"test":"vitest run","unit":"vitest run"`
	const step = "jobs:\n  a:\n    steps:\n      - run: "
	for name, files := range map[string]map[string]string{
		// An operator inside quotes.
		"quoted ampersand":      {"package.json": vitestPackage(`"test":"vitest run -t 'a & b' --config config/unit.ts"`)},
		"quoted semicolon":      {"package.json": vitestPackage(`"test":"vitest run -t 'a; b' --root config"`)},
		"quoted pipe":           {"package.json": vitestPackage(`"test":"vitest run --exclude 'e2e/**|x' -c config/unit.ts"`)},
		"escaped quote":         {"package.json": vitestPackage(`"test":"vitest run -t \"a|b\" --config config/unit.ts"`)},
		"quoted ampersand step": {".github/workflows/ci.yml": step + "npx vitest run -t 'a & b' --config config/unit.ts\n"},
		// A script started by something other than its package manager.
		"node run script":      {"package.json": vitestPackage(unit + `,"own":"node --run unit -- --config config/unit.ts"`)},
		"node run step":        {"package.json": vitestPackage(unit), ".github/workflows/ci.yml": step + "node --run unit -- --config config/unit.ts\n"},
		"node run module":      {"package.json": vitestPackage(unit), "tools/own.mjs": "import { spawnSync } from 'node:child_process';\nspawnSync('node', ['--run', 'unit', '--', '--config', 'config/unit.ts']);\n"},
		"concurrently npm":     {"package.json": vitestPackage(unit + `,"own":"concurrently \"npm:unit -- --config config/unit.ts\""`)},
		"concurrently pnpm":    {"package.json": vitestPackage(unit + `,"own":"concurrently 'pnpm:unit --config config/unit.ts'"`)},
		"concurrently pattern": {"package.json": vitestPackage(unit + `,"own":"concurrently 'npm:un* -- --config config/unit.ts'"`)},
		"deno task":            {"package.json": vitestPackage(unit), ".github/workflows/ci.yml": step + "deno task unit --config config/unit.ts\n"},
		"unknown starter":      {"package.json": vitestPackage(unit), "run.sh": "go-faster unit --config config/unit.ts\n"},
		"folder of the run":    {"package.json": vitestPackage(`"test":"cd config && vitest run"`)},
		// The binary named by a program.
		"resolved binary":      {"tools/own.cjs": "const { spawnSync } = require('child_process');\nspawnSync(process.execPath, [require.resolve('vitest/vitest.mjs'), 'run', '--config', 'config/unit.ts']);\n"},
		"import meta resolve":  {"tools/own.mjs": "import { spawnSync } from 'node:child_process';\nspawnSync(process.execPath, [import.meta.resolve('vitest/vitest.mjs'), '--config', 'config/unit.ts']);\n"},
		"binary by path":       {"tools/own.mjs": "import { fork } from 'node:child_process';\nfork('node_modules/vitest/vitest.mjs', ['--config', 'config/unit.ts']);\n"},
		"binary in a template": {"tools/own.mjs": "import { run } from './run.mjs';\nconst at = 'config/unit.ts';\nrun(`npx vitest run --config ${at}`);\n", "tools/run.mjs": "export const run = (line) => line;\n"},
		"binary imported":      {"tools/own.mjs": "import 'vitest/vitest.mjs';\n"},
		"binary by local path": {"tools/own.mjs": "import '../node_modules/vitest/vitest.mjs';\n"},
		"program in python":    {"tools/own.py": "import subprocess\nsubprocess.run(['npx', 'vitest', '--config', 'config/unit.ts'])\n"},
		"script in python":     {"package.json": vitestPackage(unit), "tools/own.py": "import subprocess\nsubprocess.run(['npm', 'run', 'unit', '--', '--config', 'config/unit.ts'])\n"},
		// Arguments that another tool fills in.
		"task template":         {"Taskfile.yml": "version: '3'\ntasks:\n  test:\n    cmds:\n      - npx vitest run {{.CLI_ARGS}}\n", ".github/workflows/ci.yml": step + "task test -- --config config/unit.ts\n"},
		"just template":         {"justfile": "test *args:\n  npx vitest run {{args}}\n"},
		"just script":           {"justfile": "test *args:\n  npm test -- {{args}}\n"},
		"make variable":         {"Makefile": "test:\n\tnpx vitest run $(ARGS)\n"},
		"powershell splat":      {"run.ps1": "npx vitest run @args\n"},
		"batch arguments":       {"run.cmd": "npx vitest run %*\r\n"},
		"nx command":            {"project.json": `{"targets":{"test":{"command":"vitest run {args.x}"}}}`},
		"nx script":             {"package.json": vitestPackage(unit), "project.json": `{"targets":{"x":{"command":"npm run unit -- {args.x}"}}}`},
		"editor task":           {".vscode/tasks.json": `{"tasks":[{"command":"npx","args":["vitest","run","--config","config/unit.ts"]}]}`},
		"editor config":         {".vscode/settings.json": `{"vitest.rootConfig":"config/unit.ts"}`},
		"workflow matrix":       {".github/workflows/ci.yml": step + "npx vitest run ${{ matrix.x }}\n"},
		"workflow folded":       {".github/workflows/ci.yml": step + ">\n          npx vitest run\n          --config config/unit.ts\n"},
		"workflow plain folded": {".github/workflows/ci.yml": step + "npx vitest run\n          --config config/unit.ts\n"},
		"workflow arguments":    {"ci.yml": "steps:\n  - run: npx vitest run\n    args: --config config/unit.ts\n"},
		"docker entry point":    {"Dockerfile": "ENTRYPOINT [\"npx\", \"vitest\", \"run\"]\nCMD [\"--config\", \"config/unit.ts\"]\n"},
		"toml table":            {"mise.toml": "[tasks.unit]\nrun = \"npx vitest run\"\nargs = [\"--config\", \"config/unit.ts\"]\n"},
		"shell continuation":    {"run.sh": "npx vitest run \\\n  --config config/unit.ts\n"},
		"shell continued":       {"run.sh": "echo \"--config config/unit.ts\" | xargs \\\nnpx vitest run\n"},
		"here document":         {"run.sh": "xargs npx < words\ncat <<END > words\nnpx vitest run\nEND\n"},
		"shell quote":           {"run.sh": "x='\nnpx vitest run\n--config config/unit.ts'\n$x\n"},
		"workspace list":        {"vitest.workspace.json": `["packages/*"]`},
		"unnamed script":        {"package.json": vitestPackage(unit), "run.sh": "npm run $1 -- --config config/unit.ts\n"},
		"unnamed package":       {"package.json": vitestPackage(unit + `,"own":"npm run $TARGET -- --config config/unit.ts"`)},
		// Options for every Node process.
		"node options program": {"tools/own.mjs": "import { spawnSync } from 'node:child_process';\nspawnSync('npm', ['test'], { env: { ...process.env, NODE_OPTIONS: '--import ./config/unit.ts' } });\n"},
		"node options npmrc":   {".npmrc": "node-options=--import ./config/unit.ts\n"},
		"node options yarnrc":  {".yarnrc.yml": "nodeOptions: --import ./config/unit.ts\n"},
		"node options dotenv":  {".env": "NODE_OPTIONS=--import ./config/unit.ts\n"},
		"node options script":  {"package.json": vitestPackage(`"test":"NODE_OPTIONS='--import ./config/unit.ts' vitest run"`)},
		"node options python":  {"tools/own.py": "import os\nos.environ['NODE_OPTIONS'] = '--import ./config/unit.ts'\n"},
		"node options docker":  {"Dockerfile": "ENV NODE_OPTIONS=--import=./config/unit.ts\n"},
	} {
		for setting, base := range map[string]map[string]string{"alias": {}, "no alias": noAliases(nil)} {
			t.Run(name+"/"+setting, func(t *testing.T) {
				override := maps.Clone(base)
				maps.Copy(override, files)
				override["config/unit.ts"] = "import { defineConfig } from 'vitest/config';\nexport default defineConfig({ test: { environment: 'node' } });\n"
				planIsHonest(t, solutionRepository(t, override), "config/unit.ts", solutionTests...)
				// The start alone keeps the suite: without the second config the plan is still honest.
				delete(override, "config/unit.ts")
				if plan := aliasPlan(t, solutionRepository(t, override), "src/lib/sum.ts"); len(plan.Unknown) == 0 {
					t.Errorf("no unknown for %v", files)
				}
			})
		}
	}
}

// TJAA-V0-1188 (V1-5844): the grammar itself, line by line. "unit" is a script that runs Vitest.
func TestVitestCommandGrammar_V1_5844(t *testing.T) {
	read := vitestInvocations{scripts: map[string]bool{"unit": true, "test": true, "unit:ci": true, "browser (all)": true}, configs: map[string]bool{"vitest.config.ts": true, "web/vitest.config.ts": true}}
	for _, line := range []string{
		"vitest", "vitest run", "vitest watch", "npx vitest run", "npx --no-install vitest", "npm exec -- vitest run", "pnpm vitest", "pnpm exec vitest run",
		"yarn vitest run", "bunx vitest", "./node_modules/.bin/vitest run", "CI=true TZ=UTC vitest run", "vitest run src/a.test.ts", "vitest src/a.test.ts",
		"vitest run sum", "vitest run -t 'a b'", `vitest run -t "a b" --bail 1`, "vitest run --bail=1 --shard=1/2", "vitest run --coverage",
		"vitest run --coverage.enabled=false", "vitest --run --passWithNoTests", "vitest run --reporter=dot --reporter json --outputFile=out.json",
		"vitest run --coverage.provider=v8 --coverage.reporter=text", "vitest run --pool=forks --poolOptions.forks.singleFork", "vitest --mode test --no-watch",
		"vitest run --environment jsdom", "vitest run --config vitest.config.ts", "vitest run -c ./vitest.config.ts",
		"npm test", "npm t", "npm run unit", "npm run -s unit", "npm --prefix web run unit", "npm run unit -- --run", "npm test -- src/a.test.ts", "yarn unit",
		"pnpm unit --bail 1", "bun run unit", "npm run unit && npm test; npm run lint || true", "vitest run && vite build --config vite.x.ts",
		"npm ci && npx vitest run", "npm install vitest", "echo vitest --config x", "npx eslint --config x vitest.config.ts", "go test ./unit && npm test",
		"node tools/a.mjs && vitest run", "sh tools/a.sh && vitest run", "npm run unit:ci", "npm run unit --", "npm run unit && npm", "npm run-script unit", "pnpm --silent --if-present unit", "yarn --prefix web unit",
		"echo \"$X\" && vitest run", "eslint src/*.ts ~/a @x && vitest run", "vitest run;",
		"anything at all --config x", // names neither
	} {
		if token := read.command(line, "."); token != "" {
			t.Errorf("%q is refused at %q", line, token)
		}
	}
	for _, line := range []string{
		"vitest bench", "vitest related src/a.ts", "vitest list", "vitest sum", "vitest init browser", "vitest run --config config/unit.ts", "vitest run --config=config/unit.ts",
		"vitest run -c", "vitest run --config web/vitest.config.ts", "vitest run --config /vitest.config.ts", "vitest run --root config", "vitest run -r config", "vitest run --dir config",
		"vitest run --project a", "vitest run --workspace a", "vitest run --browser", "vitest run --typecheck", "vitest run --setupFiles x", "vitest run --globalSetup=x",
		"vitest run --environment ./x.ts", "vitest run --environment", "vitest run --reporter ./x.ts", "vitest run --pool ./x.ts", "vitest run --mode staging",
		"vitest run --coverage.provider=custom", "vitest run --coverage.reporter=./x.ts", "vitest run --coverage=x", "vitest run --someNewFlag",
		"vitest run -t a*", "vitest run $X", "vitest run ${X}", `vitest run "$@"`, `vitest run "$X"`, "vitest run `x`", "vitest run $(x)", "vitest run %X%", "vitest run @args", "vitest run {{x}}",
		"vitest run {a,b}", `vitest run a\ b`, "vitest run 'a b'", "vitest run 'a", `vitest run "a"b`, `vitest run "$(x)"`, "vitest run\n--config x", "vitest run | tee x", "vitest run > x", "vitest run & x",
		"vitest run &&", "&& vitest run", "vitest run;; x", "(vitest run)", "! vitest run", "VITEST_X=./a vitest run", "NODE_ENV=staging vitest run", "X=$Y vitest run",
		"node node_modules/vitest/vitest.mjs run", "node_modules/vitest/vitest.mjs", "npx vitest@latest run", "npx -p vitest vitest run", "npx --package vitest vitest", "npx tsx vitest", "time vitest run", "env vitest run", "cross-env X=1 vitest run", "dotenv -- vitest run",
		"xargs vitest run", "sh -c 'vitest run'", "bash -c \"vitest run --config x\"", "cd web && vitest run", "npm run unit -- --config x", "npm run unit --config x", "npm test -- --root x",
		"npm unit", "bun test", "bun unit", "npm run $X", "npm run unit $X", "npm --prefix $X run unit", "npm run lint && yarn $X", "npm run unit -w a",
		"npm run unit lint", "npm run --prefix unit", "nx run web:unit", "nx unit", "turbo run unit", "turbo unit -- --config x", "lerna run unit", "wsrun unit", "npm-run-all unit", "run-s unit", "run-p 'un*'", "wireit unit", "just unit",
		"yarn workspace a unit", "yarn workspaces foreach run unit", "pnpm -r unit", "pnpm --filter a unit", "corepack pnpm unit", "npm explore a -- npm test", "npx npm-run-all unit", "node --run unit", "node --test unit",
		"watchexec npm test", "nodemon -x 'npm test'", "echo", "unit --config x", "foo && unit",
		// A shell runs these inside the words of a command that starts nothing itself.
		"echo \"`vitest --config x`\"", "echo \"$(vitest --config x)\"", "echo $(vitest --config x)", "echo `vitest --config x`", "echo <(vitest --config x)", "echo %vitest%",
		// Each way to name a script.
		"npm t -- --config x", "npm tst --root x", "nx run a:b:unit", "nx run web#unit", "concurrently npm:unit:ci", "concurrently 'npm:unit:c*'", "npm run 'browser (all)'",
		"npm run $X && npm run unit", "npm --prefix 'a b' run unit", "npm --prefix --config run unit", "go run ./tools unit", "cargo run unit", "npm publish unit",
		"vitest run --",
	} {
		if line == "echo" { // names neither Vitest nor a script
			continue
		}
		if token := read.command(line, "."); token == "" {
			t.Errorf("%q passes", line)
		}
	}
	// What counts as reaching Vitest: any text that names it, but for commands that only name it.
	for line, want := range map[string]bool{
		"vitest": true, "(vitest run)": true, "vitest 'x": true, "eslint vitest.config.ts": false, "npm install vitest": false, "eslint vitest.config.ts && npm run unit": true, "node a.mjs": false,
	} {
		if read.reaches(line) != want {
			t.Errorf("%q reaches Vitest: want %v", line, want)
		}
	}
	// A script that has the name of a tool is the script.
	named := vitestInvocations{scripts: map[string]bool{"vite": true, "make": true}}
	for _, line := range []string{"yarn vite --config x", "pnpm vite --root x", "make vite"} {
		if named.command(line, "") == "" {
			t.Errorf("%q passes for a tool", line)
		}
	}
	// Without a folder no config is the one Vitest finds itself.
	if read.command("vitest run --config vitest.config.ts", "") == "" {
		t.Error("a config named from an unknown folder passes")
	}
}

// TJAA-V0-1188 (V1-5844): where a file of each kind may hold a line of the grammar.
func TestVitestCommandFiles_V1_5844(t *testing.T) {
	read := vitestInvocations{scripts: map[string]bool{"unit": true}, configs: map[string]bool{}}
	for _, row := range []struct {
		name, body string
		plain      bool
	}{
		{"ci.yml", "a:\n  script:\n    - npx vitest run\n    - npm run unit\n", true},
		{"ci.yml", "a:\n  script:\n  - npm run unit\n", true},
		{"ci.yml", "a:\n  run: |\n    set -e\n    npx vitest run\n", true},
		{"ci.yml", "a:\n  run: 'npx vitest run'\n  name: unit --config\n  needs: [unit]\n", true},
		{"ci.yml", "unit:\n  needs:\n    - unit\n", true},
		{"ci.yml", "a:\n  run: |\n    npx vitest run\n", true},
		{"ci.yml", "a:\n  run: |\n    x: |\n    npx vitest run\n    y |\n    npx vitest run\n", false},
		{"ci.yml", "a:\n  other: |\n    npx vitest run\n", false},
		{"ci.yml", "a:\n  run: text\n    npx vitest run\n", false},
		{"ci.yml", "a:\n  script: x\n  - npm run unit\n", false},
		{"ci.yml", "a:\n  other:\n    - npx vitest run\n", false},
		{"ci.yml", "a:\n  command: npx vitest run\n", false},
		{"ci.yml", "a: { run: npx vitest run }\n", false},
		{"ci.yml", "a:\n  run: |\n    npx vitest run\n      --config x\n", false},
		{"ci.yml", "a:\n  run: |\n    x='\n    npx vitest run\n    '\n", false},
		{"ci.yml", "a:\n  run: >-\n    npx vitest run\n", false},
		{"ci.yml", "a:\n  run: \"npx vitest run \\\"a\\\"\"\n", false},
		{"ci.yml", "a:\n  script:\n    - npm run unit\n      --config x\n", false},
		{"ci.yml", "a:\n  run: npm run unit\n  flags: --config x\n", false},
		{"ci.yml", "- npx vitest run\n", false},
		{"Makefile", "unit: node_modules\n\t@npx vitest run\n\t-$(MAKE) unit\n", true},
		{"Makefile", "unit: ARGS = --config x\n", false},
		{"Makefile", "VITEST = npx vitest\n", false},
		{"a.mk", "x:\n\tcd web && npm run unit\n", false},
		{"Dockerfile", "RUN npx vitest run\n", true},
		{"Dockerfile", "CMD npx vitest run\n", false},
		{"a.toml", "[tasks.unit]\nother = 1\n", true},
		{"a.toml", "unit = \"x\"\n", true},
		{"a.toml", "[tasks.x]\nrun = \"npm run unit\"\n", false},
		{"a.sh", "npx vitest run # --config x\nnpm run unit\n", true},
		{"a.sh", "x=\"\nnpx vitest run\n\"\n", false},
		{"a.sh", "cat <<X\nnpx vitest run\nX\n", false},
		{"a.sh", "x \\\nnpx vitest run\n", false},
		{"a.sh", "x |\nnpx vitest run\n", false},
		{"a.sh", "x &&\nnpx vitest run\n", false},
		{"a.ps1", "x `\nnpx vitest run\n", false},
		{"a.cmd", "x ^\r\nnpx vitest run\r\n", false},
		{"a.sh", "NODE_OPTIONS=x node a.mjs\nnpm run unit\n", false},
		{"a.sh", "npm run $X\n", false},
		{"a.cmd", "npx vitest run\r\n", true},
		{"a.cmd", "npx vitest run # --config x\r\n", false},
		{"tool", "#!/usr/bin/env bash\nnpx vitest run\n", true},
		{"tool", "#!/usr/bin/env ruby\nnpx vitest run\n", false},
		{".husky/pre-push", "npm run unit\n", true},
		{"Procfile", "unit\n", true},
		{"Procfile", "a: npm run unit -- --config x\n", false},
		{"Procfile", "vitest\n", false},
		{"any.new-kind", "vitest\n", false},
	} {
		if _, token := read.commandFile(row.name, row.body); (token == "") != row.plain {
			t.Errorf("%s %q: token %q, want plain %v", row.name, row.body, token, row.plain)
		}
	}
	for _, row := range []struct {
		name, body string
		plain      bool
	}{
		{"a.json", `{"$schema":"x","jobs":{"unit":{}}}`, true},
		{"a.json", `{"jobs":{"unit":{"x":"--config y"}}}`, false},
		{"a.json", `{"jobs":["vitest"]}`, false},
		{"a.json", `{"vitest":1}`, false},
		{"a.json", `{"a":"vit\u0065st --config x"}`, false},
		{"a.json", "// vitest\n{}", false},
		{"a.json", `{"x":"npm run ${input:a}"}`, false},
		{"package.json", `{"description":"vitest --config x","scripts":{"vitest":"vitest run"}}`, true},
		{"package.json", `{"scripts":{"a":"NODE_OPTIONS=--import=./a.mjs node b.mjs"}}`, false},
		{"a.json", `{"env":{"NODE_OPTIONS":""}}`, false},
		{"a.json", `{"a":"--x","b":"npm run unit"}`, false},
		{"a.json", `{"b":"npm run unit"}`, true},
		{".corvint/test-commands.json", `{"unit (all of it)":["npx","vitest","run"]}`, true},
		{"package.json", `{"hooks":{"pre-push":"vitest run"}}`, false},
		{"package.json", `{"scripts":{"a":"npm run unit"},"x":{"y":"@nx/vite:test"}}`, false},
		{".corvint/test-commands.json", `{"vitest":["npx","vitest","run"],"one":"npm run unit"}`, true},
		{".corvint/test-commands.json", `{"a":["npx","vitest","run","--config","x"]}`, false},
		{".corvint/test-commands.json", `{"a":"vitest run --root x"}`, false},
	} {
		if _, token := read.document(row.name, row.body); (token == "") != row.plain {
			t.Errorf("%s %s: token %q, want plain %v", row.name, row.body, token, row.plain)
		}
	}
	for _, row := range []struct {
		name, body string
		plain      bool
	}{
		{"a.ts", "import { test } from 'vitest';\nconst vitest = 1; // 'vitest run'\n", true},
		{"a.ts", "const a = await import('vitest');\n", true},
		{"a.ts", "import 'vitest';\ndeclare module 'vitest' { interface A {} }\n", false},
		{"a.ts", "import x from '@vitest/eslint-plugin';\nimport '@scope/matchers/vitest';\nimport './vitest-setup';\n", true},
		{"a.ts", "import type { A } from 'vitest/node';\nconst unit = 'unit';\n", true},
		{"vitest.config.ts", "import { defineConfig } from 'vitest/config';\n", true},
		{"a.d.ts", "declare const a: 'vitest/node';\n", true},
		{"a.ts", "import { defineConfig } from 'vitest/config';\n", false},
		{"a.ts", "import { startVitest } from 'vitest/node';\n", false},
		{"a.ts", "import 'node_modules/vitest/x';\n", false},
		{"a.ts", "import './vitest.mjs';\n", false},
		{"a.ts", "import '../vitest/x';\n", false},
		{"a.ts", "const name = 'vitest';\n", false},
		{"a.ts", "const name = /vitest/;\n", false},
		{"a.ts", "const name = `${a}vitest`;\n", false},
		{"a.ts", "const name = `a ${b({ c: `x` })} vitest`;\n", false},
		{"a.ts", "import { execa } from 'execa';\nexeca('npm', ['run', 'unit']);\n", false},
		{"a.ts", "import { execa } from 'execa';\nexeca('npm', ['run', 'lint']);\nconst unit = 1;\n", true},
		{"a.ts", "const env = { NODE_OPTIONS: '' };\n", false},
	} {
		if starts := read.module(row.name, row.body); starts == row.plain {
			t.Errorf("%s %q: starts %v, want plain %v", row.name, row.body, starts, row.plain)
		}
	}
	for _, row := range []struct {
		body  string
		plain bool
	}{
		{"# vitest\nprint('unit')\n", true},
		{"subprocess.run(['go', 'vet'])\nprint('a')\n", true},
		{"exec.Command(\"go\", \"test\", \"unit\")\n", false},
		{"subprocess.run(['npm', 'run', 'unit'])\n", false},
		{"x = 'vitest'\n", false},
		{"env['NODE_OPTIONS'] = x\n", false},
	} {
		if _, token := read.program(row.body); (token == "") != row.plain {
			t.Errorf("%q: token %q, want plain %v", row.body, token, row.plain)
		}
	}
}

// TJAA-V0-1189 (V1-5844): a value that is not a plain literal keeps the suite, in every listed option.
func TestVitestOptionValuesAreLiterals_V1_5844(t *testing.T) {
	const own = `readFileSync('./src/own.ts', 'utf8')`
	rows := map[string]string{
		"define a call":           `define: { __OWN__: JSON.stringify(` + own + `) }`,
		"define a URL":            `define: { __OWN__: JSON.stringify(readFileSync(new URL('./src/own.ts', import.meta.url), 'utf8')) }`,
		"define a template":       "define: { __OWN__: `\"${" + own + "}\"` }",
		"env a call":              `test: { env: { OWN: ` + own + ` } }`,
		"environment option call": `test: { environment: 'jsdom', environmentOptions: { jsdom: { html: ` + own + ` } } }`,
		"reporter option call":    `test: { reporters: [['json', { outputFile: ` + own + ` }]] }`,
		"coverage threshold call": `test: { coverage: { thresholds: { lines: Number(` + own + `) } } }`,
		"coverage reporter call":  `test: { coverage: { reporter: [['text', { file: ` + own + ` }]] } }`,
	}
	for option, value := range map[string]string{ // the check of a listed option does not stand for the rule
		"coverage": `{ thresholds: chosen }`, "reporters": `[['json', { outputFile: chosen }]]`, "env": `{ OWN: chosen }`, "sequence": `{ shuffle: chosen }`, "deps": `{ interopDefault: chosen }`,
		"poolOptions": `{ forks: { singleFork: chosen } }`,
	} {
		rows["member in test."+option] = `test: { ` + option + `: ` + value + ` }`
	}
	rows["name in resolve.dedupe"], rows["member in esbuild"], rows["member in css"] = `resolve: { dedupe: chosen }`, `esbuild: { target: chosen }`, `css: { devSourcemap: chosen }`
	for key := range vitestInertKeys {
		rows["name in "+key] = key + `: chosen`
	}
	for key := range vitestInertTestKeys {
		rows["name in test."+key] = `test: { ` + key + `: chosen }`
	}
	for key := range vitestCheckedOptions {
		rows["name in test."+key] = `test: { ` + key + `: chosen }`
	}
	for name, value := range map[string]string{
		"a member": `chosen.x`, "a call": `chosen()`, "a spread": `{ ...chosen }`, "a list spread": `[...chosen]`, "a new object": `new Map()`, "a function": `() => 1`, "a method": `{ a() {} }`, "a getter": `{ get a() { return 1; } }`,
		"a shorthand": `{ chosen }`, "a computed key": `{ [chosen]: 1 }`, "an operator": `"a" + chosen`, "a condition": `chosen ? 1 : 2`, "a regular expression": `/a/`, "undefined": `undefined`, "an await": `await chosen`, "a cast": `"a" as string`, "a tagged template": "chosen`a`", "a nested name": `[[{ a: chosen }]]`,
	} {
		rows["define "+name] = `define: ` + value
		rows["define member "+name] = `define: { A: ` + value + ` }`
	}
	for name, option := range rows {
		for setting, base := range map[string]map[string]string{"alias": {}, "no alias": noAliases(nil)} {
			t.Run(name+"/"+setting, func(t *testing.T) {
				alias := ""
				if setting == "alias" {
					alias = "  resolve: { alias: { \"@\": fileURLToPath(new URL(\"./src\", import.meta.url)) } },\n"
				}
				override := maps.Clone(base)
				override["vitest.config.ts"] = "import { fileURLToPath, URL } from 'node:url';\nimport { defineConfig } from 'vitest/config';\nexport default defineConfig({\n" + alias + "  " + option + ",\n});\n"
				override["src/own.ts"] = "export const own = 1;\n"
				planIsHonest(t, solutionRepository(t, override), "src/own.ts", solutionTests...)
			})
		}
	}
	// A statement of the config file runs before its options are read.
	for name, statement := range map[string]string{
		"environment": "process.env.OWN = 'x';\n", "local import": "import './src/own';\n", "package import": "import tool from 'tool';\n", "constant": "const own = 1;\n",
	} {
		for setting, base := range map[string]map[string]string{"alias": {"vitest.config.ts": strings.Replace(vitestURLAlias, "\nexport", statement+"export", 1)}, "no alias": noAliases(map[string]string{"vitest.config.ts": statement + "export default { test: { globals: true } };\n"})} {
			t.Run(name+"/"+setting, func(t *testing.T) {
				override := maps.Clone(base)
				override["src/own.ts"] = "export const own = 1;\n"
				if plan := aliasPlan(t, solutionRepository(t, override), "src/own.ts"); len(plan.Unknown) == 0 {
					t.Error("no unknown")
				}
			})
		}
	}
	for source, want := range map[string]int{
		"import { defineConfig } from 'vitest/config';\nimport path from 'node:path';\nimport vue from '@vitejs/plugin-vue';\nimport type { A } from 'tool';\n": -1,
		"import tool from 'tool';\n": 0, "import { a } from './own';\n": 0, "import 'vite';\n": 0, "import { a } from 'node:fs';\n": 0, "f();\n": 0,
	} {
		if at := vitestPreamble(source); at != want {
			t.Errorf("%q: statement at %d, want %d", source, at, want)
		}
	}
	for _, value := range []string{`1`, `-1`, `1.5`, `5_000`, `true`, `null`, `"a"`, `'a'`, "`a`", `[]`, `{}`, `[1, 'a', [true]]`, `{ a: 1, "b-c": { d: [null] }, }`} {
		if !vitestLiteral(value) {
			t.Errorf("%s is not taken for a literal", value)
		}
	}
	for _, value := range []string{``, `a`, `"a`, `"\x41"`, `[1, , a]`, `{ a }`, `"a" + "b"`, `(1)`, `[1](0)`, `1n`} {
		if vitestLiteral(value) {
			t.Errorf("%s is taken for a literal", value)
		}
	}
}

// SLF-V1-004, TJAA-V0-1178 (V1-5844): only the runner's own `jest`, `vi` or `vitest`, passed on, hides
// which modules are loaded.
func TestMockObjectBinding_V1_5844(t *testing.T) {
	for name, row := range map[string]struct {
		body  string
		plain bool
	}{
		"plugin":               {"import vitest from '@vitest/eslint-plugin';\nexport default [{ plugins: { vitest }, rules: { ...vitest.configs.recommended.rules } }];\n", true},
		"jest plugin":          {"import jest from 'eslint-plugin-jest';\nexport default [{ plugins: { jest } }];\n", true},
		"namespace":            {"import * as jest from 'eslint-plugin-jest';\nexport const all = [jest];\n", true},
		"local object":         {"const vi = { hello: 'x' };\nexport const all = [vi];\n", true},
		"local in a function":  {"export function f() {\n  const vi = { hello: 'x' };\n  return [vi];\n}\n", true},
		"parameter":            {"export function f(a: number, vi: string) {\n  return [vi, a];\n}\n", true},
		"arrow parameter":      {"export const f = (vi: string): string[] => {\n  return [vi];\n};\n", true},
		"arrow bare parameter": {"export const f = (list: string[]) => list.map(vi => { return [vi]; });\n", true},
		"runner":               {"import { vi } from 'vitest';\nexport const all = [vi];\n", false},
		"runner renamed":       {"import { vitest as vi } from 'vitest';\nexport const all = [vi];\n", false},
		"jest globals":         {"import { jest } from '@jest/globals';\nexport const all = [jest];\n", false},
		"global":               {"export const all = [vi];\n", false},
		"passed on by module":  {"import { vi } from './own';\nexport const all = [vi];\n", false},
		"local runner":         {"const vi = globalThis.vi;\nexport const all = [vi];\n", false},
		"local required":       {"const { vi } = require('vitest');\nexport const all = [vi];\n", false},
		"other scope":          {"function f() {\n  const vi = { a: 1 };\n}\nexport const all = [vi];\n", false},
		"other parameter":      {"const f = (vi: string) => { return 1; };\nexport const all = [vi];\n", false},
		"not a parameter":      {"if (f(vi)) {\n  g();\n}\n", false},
	} {
		hidden := false
		for index := range row.body {
			if index > 0 && isIdentifier(row.body[index-1]) {
				continue
			}
			for _, word := range []string{"vitest", "jest", "vi"} {
				if end := index + len(word); strings.HasPrefix(row.body[index:], word) && (end == len(row.body) || !isIdentifier(row.body[end])) {
					if _, _, refused := mockObjectUse(row.body, index, end); refused {
						if row.plain {
							t.Errorf("%s: refused at %q", name, row.body[index:])
						}
						hidden = true
					}
				}
			}
		}
		if !row.plain && !hidden {
			t.Errorf("%s: nothing refused", name)
		}
	}
	// End to end: the lint config neither starts Vitest nor hides a mock.
	root := solutionRepository(t, map[string]string{
		"package.json":     `{"scripts":{"test":"vitest run"},"devDependencies":{"vitest":"4.0.0","@vitest/eslint-plugin":"1.0.0"}}`,
		"eslint.config.js": "import vitest from '@vitest/eslint-plugin';\nexport default [{ plugins: { vitest }, rules: { ...vitest.configs.recommended.rules } }];\n",
	})
	plan := aliasPlan(t, root, "src/lib/sum.ts")
	if want := []string{"src/sum.test.ts", "src/twice.test.ts"}; len(plan.Unknown) != 0 || !slices.Equal(selectedTests(plan), want) {
		t.Errorf("selected %v, unknown %v; want %v and none", selectedTests(plan), plan.Unknown, want)
	}
}

// The closed lists in the spec are the code's, item for item (TJAA-V0-1188, 1189).
func TestVitestClosedListsMatchTheSpec_V1_5844(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "specs", "typescript-javascript-affected-adapter-v0.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(body), "\n### Closed lists of TJAA-V0-1188")
	section, _, ended := strings.Cut(section, "\n### Proposed amendment")
	if !found || !ended {
		t.Fatal("the closed lists are not in the spec")
	}
	runners := map[string]bool{}
	for _, runner := range vitestRunners {
		runners[strings.Join(runner, " ")] = true
	}
	lists := map[string]map[string]bool{
		"Binaries": vitestBinaries, "Runners": runners, "Subcommands": vitestSubcommands, "Switches": vitestSwitches, "Valued flags": vitestValued,
		"Reporters": vitestReporters, "Coverage reporters": vitestCoverageReporters, "Environments": vitestEnvironments, "Pools": vitestPools,
		"Script managers": scriptManagers, "Script shorthands": scriptShorthands, "Deaf commands": deafCommands, "Deaf tools": deafTools,
		"Neighbours": neighbourCommands, "YAML command keys": yamlCommands, "YAML label keys": yamlLabels, "Manifest data fields": manifestData,
		"Program files": vitestProgramExtensions, "Hidden folders read": vitestHiddenDirectories, "Extensions not read": vitestUnreadExtensions,
		"Names not read": vitestUnreadNames, "Config keys": vitestInertKeys, "Test keys": vitestInertTestKeys, "Evaluated keys": vitestEvaluatedKeys,
		"Coverage keys": vitestCoverageKeys, "Plugins": vitestPlugins, "Config modules": vitestConfigModules,
	}
	for manager, verbs := range installVerbs {
		lists["Install verbs of "+manager] = verbs
	}
	for tool, verbs := range deafBuilders {
		lists["Deaf verbs of "+tool] = verbs
	}
	stated := map[string]map[string]bool{}
	for _, item := range regexp.MustCompile("(?m)^- ([A-Z][A-Za-z ]+): ((?:`[^`]+`,?\\s+)*`[^`]+`)\\.$").FindAllStringSubmatch(section, -1) {
		names := map[string]bool{}
		for _, name := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(item[2], -1) {
			names[strings.Join(strings.Fields(name[1]), " ")] = true // a list may wrap inside an item
		}
		stated[item[1]] = names
	}
	for label, want := range lists {
		if !reflect.DeepEqual(stated[label], want) {
			t.Errorf("%s: spec %v, code %v", label, sortedKeys(stated[label]), sortedKeys(want))
		}
	}
	if len(stated) != len(lists) {
		t.Errorf("the spec states %d lists, the code has %d", len(stated), len(lists))
	}
	for flag, names := range vitestNamedFlags {
		if !strings.Contains(section, "`"+flag+"`") {
			t.Errorf("%s is not in the spec", flag)
		}
		if flag == "--coverage.provider" || flag == "--mode" {
			for name := range names {
				if !strings.Contains(section, "`"+name+"`") {
					t.Errorf("%s %s is not in the spec", flag, name)
				}
			}
		}
	}
	for key := range vitestCheckedOptions {
		if !strings.Contains(section, "`test."+key+"`") {
			t.Errorf("test.%s is not in the spec", key)
		}
	}
}

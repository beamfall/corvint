// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// startedAbove plans a change to each root config of a project whose packages/web has a found config
// of its own, and reports for each whether the test below that one is selected with an unknown.
func startedAbove(t *testing.T, runner string, files map[string]string) (loud, silent bool) {
	t.Helper()
	body, extension := nearestVitest, ".ts"
	if runner == runnerJest {
		body, extension = nearestJest, ".js"
	}
	loud, silent = true, true
	for _, name := range []string{runner + ".config" + extension, runner + ".config.e2e" + extension} {
		all := map[string]string{"packages/web/" + runner + ".config" + extension: body, name: body}
		maps.Copy(all, files)
		selected, unknown := nearestPlan(t, runner, all, name)
		reached := slices.Contains(selected, "packages/web/src/w.test.ts")
		loud = loud && reached && strings.Contains(unknown, FrontierAmbiguousRunner)
		silent = silent && !reached && !strings.Contains(unknown, FrontierAmbiguousRunner)
	}
	return loud, silent
}

// TJAA-V0-1190 (V1-5844): a run that starts above a folder with a found config of its own reads the
// config up there, so that one governs the tests of the folder too, and the plan says so.
func TestRunStartedAboveAFoundConfig_V1_5844(t *testing.T) {
	const workflow = "on: push\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - name: Tests\n        run: "
	for name, row := range map[string]struct {
		runners string // default both
		files   map[string]string
	}{
		"root script":                  {files: map[string]string{"package.json": `script:"test":"RUNNER"`}},
		"root script with --config":    {files: map[string]string{"package.json": `script:"e2e":"RUNNER --config RUNNER.config.e2e.EXT"`}},
		"root script through npx":      {files: map[string]string{"package.json": `script:"test":"CI=1 npx RUNNER"`}},
		"root script by path":          {files: map[string]string{"package.json": `script:"test":"node_modules/.bin/RUNNER"`}},
		"second command":               {files: map[string]string{"package.json": `script:"test":"tsc -p packages/web && RUNNER"`}},
		"back at the root":             {files: map[string]string{"package.json": `script:"test":"cd packages/web && RUNNER ; RUNNER"`}},
		"folder in between":            {files: map[string]string{"packages/package.json": `script:"test":"RUNNER"`}},
		"cd to a folder in between":    {files: map[string]string{"package.json": `script:"test":"cd packages && RUNNER"`}},
		"workflow":                     {files: map[string]string{".github/workflows/ci.yml": workflow + "npx RUNNER\n"}},
		"workflow block":               {files: map[string]string{".github/workflows/ci.yml": workflow + "|\n          npm ci\n          npx RUNNER\n"}},
		"shell script":                 {files: map[string]string{"scripts/test.sh": "#!/bin/sh\nset -e\nnpx RUNNER\n"}},
		"Makefile":                     {files: map[string]string{"Makefile": "test:\n\tnpx RUNNER\n"}},
		"Dockerfile":                   {files: map[string]string{"Dockerfile": "FROM node:22\nRUN npx RUNNER\n"}},
		"package script, root config":  {files: map[string]string{"packages/web/package.json": `script:"e2e":"RUNNER --config ../../RUNNER.config.e2e.EXT"`}},
		"package script with $":        {files: map[string]string{"packages/web/package.json": `script:"e2e":"RUNNER --config $CONFIG"`}},
		"package script, other folder": {files: map[string]string{"packages/web/package.json": `script:"e2e":"cd ../.. && RUNNER"`}},
		"package script, workspace":    {files: map[string]string{"packages/web/package.json": `script:"e2e":"pnpm -w exec RUNNER"`}},
		"arguments for a script": {files: map[string]string{"packages/web/package.json": `script:"t":"RUNNER"`,
			"package.json": `script:"e2e":"npm --prefix packages/web run t -- --config ../../RUNNER.config.e2e.EXT"`}},
		"other field":        {runners: runnerJest, files: map[string]string{"package.json": `{"scripts":{},"lint-staged":{"*.ts":"jest --findRelatedTests"},"devDependencies":{"jest":"1.0.0"}}`}},
		"json file":          {runners: runnerJest, files: map[string]string{".vscode/tasks.json": `{"tasks":[{"command":"npx jest"}]}`}},
		"json with comments": {runners: runnerJest, files: map[string]string{".vscode/tasks.json": "{ // tasks\n\"tasks\":[{\"command\":\"npx jest\"}]}"}},
		"program":            {runners: runnerJest, files: map[string]string{"scripts/run.py": "import subprocess\nsubprocess.run(['npx', 'jest'])\n"}},
		"module":             {runners: runnerJest, files: map[string]string{"scripts/run.mjs": "import { spawnSync } from 'node:child_process';\nspawnSync('npx', ['jest']);\n"}},
		"module interface":   {runners: runnerJest, files: map[string]string{"scripts/run.js": "const { runCLI } = require('@jest/core');\nrunCLI({}, ['.']);\n"}},
		"toml":               {runners: runnerJest, files: map[string]string{"mise.toml": "[tasks]\ntest = \"npx jest\"\n"}},
		"make after a cd":    {runners: runnerJest, files: map[string]string{"packages/Makefile": "test:\n\tcd web && npx jest\n"}},
		"shell after a cd":   {runners: runnerJest, files: map[string]string{"scripts/test.sh": "cd packages\ncd web && npx jest\n"}},
		"docker after a cd":  {runners: runnerJest, files: map[string]string{"Dockerfile": "FROM node\nWORKDIR /src/packages\nRUN cd web && npx jest\n"}},
		"json after a cd":    {runners: runnerJest, files: map[string]string{".vscode/tasks.json": `{"tasks":[{"command":"cd web && npx jest","options":{"cwd":"packages"}}]}`}},
		"workflow in a folder": {runners: runnerJest, files: map[string]string{".github/workflows/ci.yml": "on: push\njobs:\n  test:\n    runs-on: ubuntu-latest\n" +
			"    steps:\n      - working-directory: packages\n        run: cd web && npx jest\n"}},
		"workflow goes there first": {runners: runnerJest, files: map[string]string{".github/workflows/ci.yml": workflow + "cd packages/web && npx jest\n"}},
		"over long script":          {runners: runnerJest, files: map[string]string{"scripts/all.sh": strings.Repeat("echo nothing here\n", 1<<18)}},
	} {
		for _, runner := range []string{runnerVitest, runnerJest} {
			if row.runners != "" && row.runners != runner {
				continue
			}
			if loud, _ := startedAbove(t, runner, forRunner(runner, row.files)); !loud {
				t.Errorf("%s, %s: a change to a root config leaves out the test in packages/web, or says nothing", runner, name)
			}
		}
	}
}

func forRunner(runner string, files map[string]string) map[string]string {
	extension := "ts"
	if runner == runnerJest {
		extension = "js"
	}
	named := map[string]string{}
	for name, text := range files {
		named[name] = strings.NewReplacer("RUNNER", runner, "EXT", extension).Replace(text)
	}
	return named
}

// TJAA-V0-1190 (V1-5844): with no run that starts above it, a found config still hides those above.
func TestNoRunAboveAFoundConfig_V1_5844(t *testing.T) {
	const workflow = "on: push\njobs:\n  jest:\n    runs-on: ubuntu-latest\n    steps:\n      - name: Run RUNNER\n        run: "
	for name, row := range map[string]struct {
		runners string
		files   map[string]string
	}{
		"no script":                  {},
		"package script":             {files: map[string]string{"packages/web/package.json": `script:"test":"RUNNER"`}},
		"package script, own config": {files: map[string]string{"packages/web/package.json": `script:"test":"npx RUNNER --config RUNNER.config.EXT"`}},
		"script of another package":  {files: map[string]string{"packages/api/package.json": `script:"test":"RUNNER"`}},
		"root script calls it": {files: map[string]string{"package.json": `script:"test":"npm --prefix packages/web test"`,
			"packages/web/package.json": `script:"test":"RUNNER"`}},
		"root script goes there first": {files: map[string]string{"package.json": `script:"test":"cd packages/web && RUNNER"`}},
		"install":                      {files: map[string]string{"package.json": `script:"setup":"npm install"`}},
		"output above":                 {runners: runnerJest, files: map[string]string{"packages/web/package.json": `script:"test":"jest --coverageDirectory ../../coverage"`}},
		"binary above":                 {runners: runnerJest, files: map[string]string{"packages/web/package.json": `script:"test":"node ../../node_modules/.bin/jest"`}},
		"quiet npx":                    {files: map[string]string{"packages/web/package.json": `script:"test":"npx --no-install RUNNER"`}},
		"build before":                 {runners: runnerJest, files: map[string]string{"packages/web/package.json": `script:"test":"npm run build --if-present && jest"`}},
		"names only":                   {files: map[string]string{".github/workflows/ci.yml": workflow + "npm --prefix packages/web test\n", "packages/web/package.json": `script:"test":"RUNNER"`}},
		"comment":                      {files: map[string]string{"scripts/test.sh": "#!/bin/sh\n# not npx RUNNER\nnpm --prefix packages/web test\n", "packages/web/package.json": `script:"test":"RUNNER"`}},
		"other names":                  {runners: runnerJest, files: map[string]string{"package.json": `script:"lint":"eslint --plugin eslint-plugin-jest . && babel-jest x"`}},
		"globals and types":            {runners: runnerJest, files: map[string]string{"src/a.test.ts": "import { jest } from '@jest/globals';\nimport './a';\njest.fn();\n", "packages/web/src/spawn.ts": "import { spawn } from 'node:child_process';\nexport { spawn };\n"}},
		"types of the interface":       {runners: runnerJest, files: map[string]string{"packages/web/src/types.ts": "import type { Config } from 'jest';\nexport type Settings = Config;\n"}},
		"lint settings":                {runners: runnerJest, files: map[string]string{".eslintrc.json": `{"plugins":["jest"],"env":{"jest/globals":true}}`}},
		"the config of the other":      {runners: runnerJest, files: map[string]string{"package.json": `script:"test":"vitest run"`}},
	} {
		for _, runner := range []string{runnerVitest, runnerJest} {
			if row.runners != "" && row.runners != runner {
				continue
			}
			if _, silent := startedAbove(t, runner, forRunner(runner, row.files)); !silent {
				t.Errorf("%s, %s: a root config governs the test in packages/web, though nothing starts above it", runner, name)
			}
		}
	}
}

// TJAA-V0-1190 (V1-5844): a workflow folder too large to list may hide a start, so it counts as one.
func TestRunBehindTheWalkBound_V1_5844(t *testing.T) {
	saved := affected.IncludedDirectoryBound
	affected.IncludedDirectoryBound = 4
	t.Cleanup(func() { affected.IncludedDirectoryBound = saved })
	files := map[string]string{}
	for index := range 8 {
		files[fmt.Sprintf(".github/workflows/w%d.yml", index)] = "on: push\n"
	}
	if loud, _ := startedAbove(t, runnerJest, files); !loud {
		t.Error("a folder over the walk bound passes as one that starts nothing")
	}
}

// TJAA-V0-1190 (V1-5844): the folder a command line starts its runner in, seen from packages/web.
func TestStartFolder_V1_5844(t *testing.T) {
	for text, want := range map[string]string{
		"jest":                                                           "packages/web",
		"cd app && jest":                                                 "packages/web/app",
		"cd ./app/ui/ && npx jest --ci":                                  "packages/web/app/ui",
		"cd app && jest && jest --rootDir ..":                            ".",
		"cd - && jest":                                                   "packages/web",
		"cd app/../.. && jest":                                           ".",
		"cd app && jest --rootDir ../..":                                 ".",
		"jest --rootDir=/srv/app":                                        ".",
		"jest --config `find-config`":                                    ".",
		"jest --config %CONFIG%":                                         ".",
		"jest --config ~/jest.config.js":                                 ".",
		"yarn workspace root jest":                                       ".",
		"yarn workspaces foreach jest":                                   ".",
		"npm --prefix app exec jest":                                     ".",
		"npm run build -s && pnpm -w exec jest":                          ".",
		"npm run build --if-present && jest":                             "packages/web",
		"npm exec -- jest --ci":                                          "packages/web",
		"jest --outputFile ../../out/jest.json":                          "packages/web",
		"jest --cacheDirectory=../../.jest":                              "packages/web",
		"node ../../node_modules/jest/bin/jest":                          "packages/web",
		"node ../../node_modules/../x.js && jest":                        ".",
		"jest --coverageDirectory ../../c --config ../../jest.config.js": ".",
	} {
		if got := startFolder(runnerNames[runnerJest], text, "packages/web"); got != want {
			t.Errorf("%q starts in %s, want %s", text, got, want)
		}
	}
	for text, want := range map[string]string{
		"jest": "jest", "npx jest-cli": "jest", "node_modules/.bin/jest --ci": "jest", "@jest/core": "jest", "a\\njest": "jest", "--config jest.config.e2e.js": "jest",
		"ts-jest": "", "jest-circus": "", "@jest/globals": "", "npm:jest": "", "jest:ci": "", "majestic": "", ".jest": "", "jest_x": "",
		"npx vitest run": "vitest", "--config ../../vitest.config.e2e.ts": "vitest", "npm t -- --config ../../vite.config.e2e.ts": "vitest",
		"vite build --config vite.config.ts": "", "@vitest/ui": "", "npx vite --config vite.config.ts": "",
	} {
		var got []string
		for _, runner := range []string{runnerJest, runnerVitest} {
			if runnerNames[runner](text) {
				got = append(got, runner)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(strings.Fields(want)) {
			t.Errorf("%q names %v, want %q", text, got, want)
		}
	}
}

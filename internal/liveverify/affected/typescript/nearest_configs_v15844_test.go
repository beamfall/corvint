// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

const (
	nearestVitest = "import { defineConfig } from 'vitest/config';\nexport default defineConfig({ test: { globals: true } });\n"
	nearestJest   = "module.exports = { verbose: true };\n"
)

// nearestPlan plans a change in a project with one test at the root and one two folders down.
func nearestPlan(t *testing.T, runner string, files map[string]string, changed string) (selected []string, unknown string) {
	t.Helper()
	root := t.TempDir()
	body := "test('x', () => {});\n"
	if runner == runnerVitest {
		body = "import { test } from 'vitest';\n" + body
	}
	manifest := func(scripts string) string {
		return `{"scripts":{` + scripts + `},"devDependencies":{"` + runner + `":"1.0.0"}}`
	}
	all := map[string]string{
		"package.json": manifest(""), "src/a.ts": "export const a = 1;\n", "src/a.test.ts": "import './a';\n" + body,
		"packages/web/package.json": manifest(""), "packages/web/src/w.ts": "export const w = 1;\n", "packages/web/src/w.test.ts": "import './w';\n" + body,
	}
	maps.Copy(all, files)
	for name, text := range all {
		if strings.HasPrefix(text, "script:") {
			text = manifest(strings.TrimPrefix(text, "script:"))
		}
		write(t, root, name, text)
	}
	plan := aliasPlan(t, root, changed)
	if len(plan.Unknown) != 0 {
		unknown = fmt.Sprint(plan.Unknown)
	}
	return selectedTests(plan), unknown
}

// TJAA-V0-1190 (V1-5844): a config that the runner reads only when a run names it does not hide the
// one it finds by itself further up, so a change to that one keeps the tests below both.
func TestNamedConfigDoesNotHideTheFoundOne_V1_5844(t *testing.T) {
	const root, web = "src/a.test.ts", "packages/web/src/w.test.ts"
	script := func(runner, config string) string { return `script:"e2e":"` + runner + ` --config ` + config + `"` }
	type row struct{ runner, found, body, named string }
	var rows []row
	for _, named := range []string{"vitest.config.e2e.ts", "vitest.config.integration.ts", "vitest.config.e2e.mjs", "vite.config.e2e.ts"} {
		for _, found := range []string{"vitest.config.ts", "vitest.config.mts", "vite.config.ts", "vite.config.js"} {
			rows = append(rows, row{runnerVitest, found, nearestVitest, named})
		}
	}
	for _, named := range []string{"jest.config.e2e.js", "jest.config.e2e.ts", "jest.config.integration.json"} {
		for _, found := range []string{"jest.config.js", "jest.config.mjs", "jest.config.cts", "jest.config.json"} {
			body := nearestJest
			if strings.HasSuffix(found, ".json") {
				body = `{"verbose":true}`
			}
			rows = append(rows, row{runnerJest, found, body, named})
		}
	}
	for _, row := range rows {
		named := row.body
		if strings.HasSuffix(row.named, ".json") {
			named = `{"verbose":true}`
		} else if row.runner == runnerJest {
			named = nearestJest
		}
		for form, files := range map[string]map[string]string{
			"no script":      {"packages/web/" + row.named: named},
			"script":         {"packages/web/" + row.named: named, "packages/web/package.json": script(row.runner, row.named)},
			"two levels":     {"packages/web/" + row.named: named, "packages/" + row.named: named},
			"beside as well": {"packages/web/" + row.named: named, row.named: named},
		} {
			files[row.found] = row.body
			for _, name := range sortedKeys(files) {
				if strings.HasSuffix(name, "package.json") {
					continue
				}
				wanted := []string{web}
				if !strings.HasPrefix(name, "packages/") {
					wanted = append(wanted, root)
				}
				selected, unknown := nearestPlan(t, row.runner, files, name)
				for _, test := range wanted {
					if unknown == "" && !slices.Contains(selected, test) {
						t.Errorf("%s over %s, %s: a change to %s selects %v with no unknown", row.found, row.named, form, name, selected)
					}
				}
			}
		}
	}
}

// TJAA-V0-1190 (V1-5844): a config that the runner finds by itself still hides those above it.
func TestFoundConfigHidesThoseAbove_V1_5844(t *testing.T) {
	const root, web = "src/a.test.ts", "packages/web/src/w.test.ts"
	for runner, names := range map[string][]string{
		runnerVitest: {"vitest.config.ts", "vitest.config.cjs", "vite.config.ts", "vitest.config.e2e.ts"},
		runnerJest:   {"jest.config.ts", "jest.config.mjs", "jest.config.js", "jest.config.e2e.ts"},
	} {
		body := nearestVitest
		if runner == runnerJest {
			body = strings.Replace(nearestJest, "module.exports =", "export default", 1)
		}
		for _, above := range names {
			for _, found := range names[:3] {
				files := map[string]string{above: body, "packages/web/" + found: body}
				if selected, unknown := nearestPlan(t, runner, files, "packages/web/"+found); unknown != "" || fmt.Sprint(selected) != fmt.Sprint([]string{web}) {
					t.Errorf("%s below %s: a change to it selects %v, unknown %q", found, above, selected, unknown)
				}
				if selected, unknown := nearestPlan(t, runner, files, above); unknown != "" || fmt.Sprint(selected) != fmt.Sprint([]string{root}) {
					t.Errorf("%s below %s: a change to that one selects %v, unknown %q", found, above, selected, unknown)
				}
			}
		}
	}
}

// TJAA-V0-1190 (V1-5844): the names are exact, for each runner whose documentation states them. No
// config of another runner ends the search.
func TestNearestConfigs_V1_5844(t *testing.T) {
	const test = "packages/web/app/src/w.test.ts"
	found := map[string]string{
		runnerVitest: "vitest.config.ts vitest.config.mts vitest.config.cts vitest.config.js vitest.config.mjs vitest.config.cjs " +
			"vite.config.ts vite.config.mts vite.config.cts vite.config.js vite.config.mjs vite.config.cjs",
		runnerJest:       "jest.config.js jest.config.ts jest.config.mjs jest.config.mts jest.config.cjs jest.config.cts jest.config.json",
		runnerPlaywright: "playwright.config.ts playwright.config.js playwright.config.mts playwright.config.mjs playwright.config.cts playwright.config.cjs",
		runnerCypress:    "cypress.config.js cypress.config.ts cypress.config.mjs cypress.config.cjs",
		runnerNightwatch: "nightwatch.conf.js nightwatch.json",
		runnerDetox:      ".detoxrc.js .detoxrc.json .detoxrc detox.config.js detox.config.json",
		runnerMocha:      ".mocharc.cjs .mocharc.js .mocharc.mjs .mocharc.yaml .mocharc.yml .mocharc.jsonc .mocharc.json",
		runnerTestCafe:   ".testcaferc.js .testcaferc.cjs .testcaferc.json",
	}
	other := map[string]string{
		runnerVitest:      "vitest.config.e2e.ts vite.config.e2e.ts vitest.config.json vitest.config.tsx",
		runnerJest:        "jest.config.e2e.js jest.config.e2e.json jest.config.jsx",
		runnerPlaywright:  "playwright.config.e2e.ts playwright.e2e.config.ts playwright.config.tsx",
		runnerCypress:     "cypress.config.e2e.ts cypress.config.mts cypress.config.json",
		runnerNightwatch:  "nightwatch.conf.e2e.js nightwatch.conf.ts nightwatch.config.js",
		runnerDetox:       "detox.config.e2e.js detox.config.ts .detoxrc.e2e.js jest.config.js",
		runnerWebdriverIO: "wdio.conf.js wdio.conf.ts wdio.shared.conf.ts",
	}
	at := func(runner, name, directory string) config {
		body := "export default { test: {} };"
		if runner == runnerDetox {
			body = "detox/runners/jest"
		}
		if read, known := configRunner(name, body); !known || read != runner {
			t.Errorf("%s is a config of %q, want %s", name, read, runner)
		}
		return config{path: strings.TrimPrefix(directory+"/"+name, "./"), directory: directory, runner: runner}
	}
	for runner, names := range found {
		if got := len(defaultConfigNames[runner]); got != len(strings.Fields(names)) {
			t.Errorf("%s: %d names, want %d", runner, got, len(strings.Fields(names)))
		}
		for _, name := range strings.Fields(names) {
			above, below := at(runner, name, "."), at(runner, name, "packages/web")
			if got := nearestConfigs(test, runner, []config{above, below}); fmt.Sprint(got) != fmt.Sprint([]string{below.path}) {
				t.Errorf("two %s: %v", name, got)
			}
			// The root and a folder directly below it count as equally near.
			if got := nearestConfigs(test, runner, []config{above, at(runner, name, "packages")}); len(got) != 2 {
				t.Errorf("%s at the root and directly below it: %v", name, got)
			}
		}
	}
	for runner := range defaultConfigNames {
		if found[runner] == "" {
			t.Errorf("%s has names this test does not list", runner)
		}
	}
	for runner, names := range other {
		for _, name := range strings.Fields(names) {
			configs := []config{at(runner, name, "."), at(runner, name, "packages/web"), at(runner, name, "packages/web/app"), at(runner, name, "packages/web/other")}
			want := []string{"packages/web/" + name, "packages/web/app/" + name, name}
			slices.Sort(want)
			if got := nearestConfigs(test, runner, configs); !slices.Equal(got, want) {
				t.Errorf("no config but %s: %v, want %v", name, got, want)
			}
			if found[runner] == "" {
				continue
			}
			// The found one ends the search, and one of the same folder does not hide it.
			name := strings.Fields(found[runner])[0]
			configs = append(configs, at(runner, name, "packages/web"), at(runner, name, "."), at(runnerMocha, ".mocharc.js", "packages/web/app/src"))
			want = append(slices.DeleteFunc(want, func(path string) bool { return !strings.Contains(path, "/") }), "packages/web/"+name)
			slices.Sort(want)
			if got := nearestConfigs(test, runner, configs); !slices.Equal(got, want) {
				t.Errorf("%s with %s above it: %v, want %v", want, name, got, want)
			}
		}
	}
}

// TJAA-V0-1190 (V1-5844): the runners whose files always keep the suite hide nothing either.
func TestNamedBrowserConfigDoesNotHideTheFoundOne_V1_5844(t *testing.T) {
	for _, row := range []struct{ runner, module, found, named string }{
		{runnerPlaywright, "@playwright/test", "playwright.config.ts", "playwright.config.e2e.ts"},
		{runnerPlaywright, "@playwright/test", "playwright.config.ts", "playwright.e2e.config.ts"},
		{runnerCypress, "cypress", "cypress.config.ts", "cypress.config.e2e.ts"},
		{runnerNightwatch, "nightwatch", "nightwatch.conf.js", "nightwatch.conf.e2e.js"},
		{runnerDetox, "detox", "detox.config.js", "detox.config.e2e.js"},
	} {
		body := "import { x } from '" + row.module + "';\n"
		selected, unknown := nearestPlan(t, runnerVitest, map[string]string{
			row.found: "module.exports = {};\n", "packages/web/" + row.named: "module.exports = {};\n", "packages/web/src/w.test.ts": body, "src/a.test.ts": body,
		}, row.found)
		if !slices.Contains(selected, "packages/web/src/w.test.ts") || !strings.Contains(unknown, FrontierAmbiguousRunner) {
			t.Errorf("%s over %s: selected %v, unknown %s", row.found, row.named, selected, unknown)
		}
	}
}

package typescript

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// playwrightExportRows are exported values the static profile reads, the shapes its fixtures use.
var playwrightExportRows = map[string]string{
	"object":        `{ projects: [{ name: "p" }] }`,
	"defineConfig":  `defineConfig({ testDir: "./e2e", projects: [{ name: "p", testMatch: /.*\.setup\.ts/ }, { name: "q", testDir: "./q", testIgnore: ["**/x/**"], dependencies: ["p"] }] })`,
	"devices":       `defineConfig({ use: { trace: "on-first-retry" }, projects: [{ name: "c", use: { ...devices["Desktop Chrome"] } }] })`,
	"testIgnore":    `{ testIgnore: ["**/skip/**"], fullyParallel: true, projects: [{ name: "p", testDir: "p" }], }`,
	"no projects":   `{ testDir: "e2e" }`,
	"global grep":   `{ grep: /smoke/, projects: [{ name: "p" }] }`,
	"computed name": `{ projects: [{ name: chosen }] }`,
	"nested spread": `{ use: { ...shared.use }, projects: [{ name: "p" }] }`,
}

// TJAA-V0-1162: `module.exports =` is read as `export default` is, unknowns included.
func TestPlaywrightModuleExports_TJAA_V0_1162(t *testing.T) {
	for name, value := range playwrightExportRows {
		// The heads leave the value on the same line, which some details name.
		for _, heads := range [][2]string{
			{"const shared = {};\nexport default ", "const shared = {};\nmodule.exports = "},
			{"// export default {}\nconst { devices } = require('@playwright/test')\n\nexport default\n  ", "// module.exports = {}\nconst { devices } = require('@playwright/test')\n\nmodule.exports =\n  "},
		} {
			projects, testDir, unknown := parsePlaywrightConfig("playwright.config.js", heads[0]+value+"\n")
			gotProjects, gotDir, gotUnknown := parsePlaywrightConfig("playwright.config.js", heads[1]+value+"\n")
			if !reflect.DeepEqual(gotProjects, projects) || gotDir != testDir || !reflect.DeepEqual(gotUnknown, unknown) {
				t.Errorf("%s: module.exports read %+v %q %+v, export default %+v %q %+v", name, gotProjects, gotDir, gotUnknown, projects, testDir, unknown)
			}
		}
	}
}

// TJAA-V0-1162: a second export, a later write to the exports, or an assignment that may not run
// stays unresolved.
func TestPlaywrightModuleExportsRefusals_TJAA_V0_1162(t *testing.T) {
	const config = "module.exports = { projects: [{ name: 'p' }] };\n"
	for name, source := range map[string]string{
		"two assignments":          config + "module.exports = { projects: [{ name: 'q' }] };\n",
		"later member":             config + "module.exports.projects = [];\n",
		"later exports member":     config + "exports.projects = [];\n",
		"earlier exports member":   "exports.projects = [];\n" + config,
		"computed module member":   config + "module['exports'] = {};\n",
		"escaped name":             config + "modul\\u0065.exports = {};\n",
		"module passed on":         config + "patch(module);\n",
		"alias":                    "const out = module;\n" + config + "out.exports = {};\n",
		"named ES export":          config + "export const x = 1;\n",
		"eval":                     config + "eval(code);\n",
		"wrapper arguments":        config + "arguments[2].exports = {};\n",
		"conditional block":        "if (process.env.CI) {\n" + config + "}\n",
		"conditional statement":    "if (process.env.CI)\n" + config,
		"else statement":           "if (process.env.CI) run(); else\n" + config,
		"in a function":            "function set() {\n" + config + "}\n",
		"chained":                  "module.exports = exports = { projects: [{ name: 'p' }] };\n",
		"conditional value":        "module.exports = process.env.CI ? { projects: [{ name: 'p' }] } : {};\n",
		"member of the object":     "module.exports = { projects: [{ name: 'p' }] }.other;\n",
		"unwrapped default member": "module.exports = { default: other, projects: [{ name: 'p' }] };\n",
		"prototype member":         "module.exports = { __proto__: other, projects: [{ name: 'p' }] };\n",
		"comparison":               "module.exports == { projects: [{ name: 'p' }] };\n",
		"only exports.x":           "exports.projects = [{ name: 'p' }];\n",
		"factory":                  "module.exports = make({ projects: [{ name: 'p' }] });\n",
	} {
		projects, _, unknown := parsePlaywrightConfig("playwright.config.js", source)
		if len(unknown) != 1 || unknown[0].Reason != PlaywrightUnknownConfigSyntax || len(projects) != 0 {
			t.Errorf("%s: projects=%+v unknown=%+v", name, projects, unknown)
		}
	}
}

// TJAA-V0-1163: a spread proven to set no membership key, or whose membership keys are all set
// again later, gives the config without it.
func TestPlaywrightSpreadResolved_TJAA_V0_1163(t *testing.T) {
	want, wantDir, unknown := parsePlaywrightConfig("playwright.config.ts", `export default { testDir: "e2e", testIgnore: ["**/x/**"], projects: [{ name: "p" }] }`)
	if len(unknown) != 0 || len(want) != 1 {
		t.Fatalf("control: %+v %+v", want, unknown)
	}
	const literal = `testDir: "e2e", testIgnore: ["**/x/**"], projects: [{ name: "p" }]`
	for name, source := range map[string]string{
		"inline":                  `export default { ...{ retries: 2 }, ` + literal + ` }`,
		"const":                   "const base = { retries: 2, use: { trace: 'on' } };\nexport default defineConfig({ ...base, " + literal + ", use: { ...base.use, video: 'on' } });\n",
		"const after the keys":    "const base = { retries: 2 };\nexport default { " + literal + ", ...base };\n",
		"membership key again":    "const base = { testDir: 'other', projects: [] };\nmodule.exports = { ...base, " + literal + " };\n",
		"spread sets the key":     "const base = { testDir: 'e2e' };\nmodule.exports = { ...base, testIgnore: [\"**/x/**\"], projects: [{ name: 'p' }], testDir: 'e2e' };\n",
		"two spreads":             "const a = { retries: 1 };\nconst b = { workers: 2 };\nmodule.exports = { ...a, ...b, " + literal + " };\n",
		"opaque spread in use":    "const base = require('./base');\nmodule.exports = { " + literal + ", use: { ...base.use } };\n",
		"opaque spread in expect": "const base = require('./base');\nmodule.exports = { " + literal + ", expect: { ...base.expect } };\n",
	} {
		projects, testDir, unknown := parsePlaywrightConfig("playwright.config.ts", source)
		// A spread inside use can leave the browser unknown, never the membership.
		unknown = slices.DeleteFunc(unknown, func(entry PlaywrightUnknown) bool { return entry.Reason == PlaywrightUnknownBrowserIdentity })
		if len(unknown) != 0 || testDir != wantDir || len(projects) != 1 || projects[0].Name != "p" || !reflect.DeepEqual(projects[0].TestIgnore, want[0].TestIgnore) {
			t.Errorf("%s: projects=%+v testDir=%q unknown=%+v", name, projects, testDir, unknown)
		}
	}
}

// TJAA-V0-1163: any other top-level spread stays unresolved, and the detail names the spread and
// the membership keys it can set.
func TestPlaywrightSpreadUnresolved_TJAA_V0_1163(t *testing.T) {
	const projects = "projects: [{ name: 'p' }]"
	const opaque = " has content the config file does not prove; it can set "
	for name, row := range map[string]struct{ source, want string }{
		"required base": {"var baseConfig = require('./lib/base');\nmodule.exports = { ...baseConfig, " + projects + " };\n",
			"top-level spread ...baseConfig" + opaque + "testDir, testIgnore, grep, grepInvert, testMatch, tsconfig, default, which no later literal key sets again"},
		"imported base": {"import base from './base';\nexport default defineConfig({ ...base, testDir: 'e2e', " + projects + " });\n",
			"top-level spread ...base" + opaque + "testIgnore, grep, grepInvert, testMatch, tsconfig, which no later literal key sets again"},
		"base after the keys":  {"import base from './base';\nexport default { " + projects + ", ...base };\n", "it can set projects, testDir,"},
		"known key not reset":  {"const base = { testDir: 'other' };\nexport default { ...base, " + projects + " };\n", "top-level spread ...base sets testDir, which no later literal key sets again"},
		"known key set before": {"export default { testDir: 'e2e', ...{ testDir: 'other' }, " + projects + " };\n", "sets testDir, which"},
		"known refused key":    {"export default { ...{ grep: /a/ }, " + projects + " };\n", "sets grep, which"},
		"mutated const":        {"const base = { retries: 1 };\nbase.testDir = 'other';\nexport default { ...base, " + projects + " };\n", "...base" + opaque},
		"const passed on":      {"const base = { retries: 1 };\npatch(base);\nexport default { ...base, " + projects + " };\n", "...base" + opaque},
		"let":                  {"let base = { retries: 1 };\nexport default { ...base, " + projects + " };\n", "...base" + opaque},
		"shadowed const":       {"const base = { retries: 1 };\n{ const base = { testDir: 'x' }; }\nexport default { ...base, " + projects + " };\n", "...base" + opaque},
		"nested opaque spread": {"const base = { ...other };\nexport default { ...base, " + projects + " };\n", "...base" + opaque},
		"computed key":         {"export default { ...{ [key]: 1 }, " + projects + " };\n", opaque},
		"conditional":          {"export default { ...(process.env.CI ? { testDir: 'ci' } : {}), " + projects + " };\n", "top-level spread ...(process.env.CI ? { testDir: 'ci' } : {})" + opaque},
		"long text":            {"export default { ...make('" + strings.Repeat("x", 200) + "'), " + projects + " };\n", " (cut)" + opaque},
	} {
		got, _, unknown := parsePlaywrightConfig("playwright.config.js", row.source)
		if len(got) != 0 || len(unknown) != 1 || unknown[0].Reason != PlaywrightUnknownConfigSyntax || !strings.Contains(unknown[0].Detail, row.want) {
			t.Errorf("%s: projects=%+v unknown=%+v", name, got, unknown)
			continue
		}
		clean, err := stripComments(row.source, false)
		if at, why := playwrightUnknownAt(row.source, unknown[0]); err != nil || at < 0 || !strings.HasPrefix(clean[at:], "...") {
			t.Errorf("%s: site %d %q", name, at, why)
		}
	}
}

// TJAA-V0-1162, TJAA-V0-1163: a global hook is bound through a CommonJS export and a proven spread.
func TestPlaywrightGlobalHookThroughSpread_TJAA_V0_1163(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"devDependencies":{"@playwright/test":"1.63.0"}}`)
	write(t, root, "e2e.config.js", `const base = { globalSetup: "./support/setup.ts" };
module.exports = { ...base, projects: [{ name: "chromium", testDir: "tests" }] };
`)
	write(t, root, "support/setup.ts", `import { setup } from "./helper"; export default setup`)
	write(t, root, "support/helper.ts", `export const setup = () => {}`)
	write(t, root, "tests/a.spec.ts", `import {test} from "@playwright/test";test("a",()=>{})`)
	receipt := discoveryFixtureBytesForConfig(t, root, "e2e.config.js", []PlaywrightDiscoveryUnit{{Project: "chromium", Test: "tests/a.spec.ts"}})
	plan, err := SelectPlaywright(root, "e2e.config.js", discoveryFixtureRevision, []string{"support/helper.ts"}, receipt)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Scope != "BOUNDED" || plan.Discovery.State != "MATCHED" || len(plan.Selected) != 1 {
		t.Fatalf("the global hook selects %+v; discovery %+v unknown %+v", plan.Selected, plan.Discovery, plan.Unknown)
	}
}

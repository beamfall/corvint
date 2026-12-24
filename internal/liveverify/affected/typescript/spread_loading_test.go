// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// A spread loading call is a load (V1-5651): the last dot of `...` is no member access. Reading it
// only ever widens a selection. Each spread is compared with a word of the same length that loads
// nothing, which is how the scan read it before.
func TestSpreadLoadingOnlyWidensSelection_V15651(t *testing.T) {
	for name, test := range map[string]struct {
		file, body string
		// selects is a test the spread's edge must add when src/price.ts changes.
		selects string
	}{
		"require in a test":     {"src/a.test.ts", "test(\"a\", () => ({ ...LOAD(\"./price\") }));\n", "src/a.test.ts"},
		"require in a list":     {"src/a.test.ts", "test(\"a\", () => [...LOAD(\"./price\")]);\n", "src/a.test.ts"},
		"require in a module":   {"src/shown.ts", "export const shown = { ...LOAD(\"./price\") };\n", "src/shown.test.ts"},
		"require of a package":  {"src/shown.ts", "export const shown = { ...LOAD(\"left-pad\") };\n", ""},
		"require of a runner":   {"src/a.test.ts", "test(\"a\", () => ({ ...LOAD(\"@playwright/test\") }));\n", ""},
		"import in a module":    {"src/shown.ts", "export const shown = { ...IMPO(\"./price\") };\n", ""},
		"import, unsure slash":  {"src/shown.ts", "export const shown = (q: string) => { if (q) /'/.test(q), 1, /'/.test(q); return { ...IMPO(\"./price\") }; };\n", ""},
		"a glob in a module":    {"src/shown.ts", "export const shown = { ...IMPO.meta.glob(\"./*.ts\") };\n", ""},
		"a context in a module": {"src/shown.js", "module.exports = { ...LOAD.context(\"./\") };\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{
				"package.json":      `{"name":"shop","devDependencies":{"vitest":"3"}}`,
				"src/price.ts":      "export const price = 1;\n",
				"src/other.ts":      "export const other = 1;\n",
				"src/shown.ts":      "export const shown = 1;\n",
				"src/price.test.ts": "import { test } from \"vitest\";\nimport { price } from \"./price\";\ntest(\"p\", () => price);\n",
				"src/other.test.ts": "import { test } from \"vitest\";\nimport { other } from \"./other\";\ntest(\"o\", () => other);\n",
				"src/shown.test.ts": "import { test } from \"vitest\";\nimport { shown } from \"./shown\";\ntest(\"s\", () => shown);\n",
			}
			body := test.body
			if strings.HasSuffix(test.file, ".test.ts") {
				body = "import { test } from \"vitest\";\n" + body
			}
			build := func(load, imported string) *affected.Graph {
				root := t.TempDir()
				written := maps.Clone(files)
				written[test.file] = strings.NewReplacer("LOAD", load, "IMPO", imported).Replace(body)
				for name, body := range written {
					file := filepath.Join(root, filepath.FromSlash(name))
					if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				graph, err := affected.Build(t.Context(), root, New())
				if err != nil {
					t.Fatal(err)
				}
				return graph
			}
			without, with := build("xequire", "xmport"), build("require", "import")
			tests := func(plan affected.Plan) []string { return plan.SelectedTests() }
			for _, dirty := range append(slices.Collect(maps.Keys(files)), test.file) {
				before, after := affected.Select(without, []string{dirty}), affected.Select(with, []string{dirty})
				for _, id := range tests(before) {
					if !slices.Contains(tests(after), id) {
						t.Errorf("%s changed: %s is no longer selected: %v", dirty, id, tests(after))
					}
				}
				for _, one := range before.Unknown {
					if !slices.ContainsFunc(after.Unknown, func(other affected.Unknown) bool { return other.Reason == one.Reason && other.Detail == one.Detail }) {
						t.Errorf("%s changed: unknown %+v is gone: %+v", dirty, one, after.Unknown)
					}
				}
				if dirty != "src/price.ts" || test.selects == "" {
					continue
				}
				names := func(id string) bool { return id == test.selects }
				if slices.ContainsFunc(tests(before), names) || !slices.ContainsFunc(tests(after), names) {
					t.Errorf("price.ts changed: %s selected before %v, after %v", test.selects, tests(before), tests(after))
				}
			}
		})
	}
}

// A spread import() of a test runner does not make its module a test, so a test that reads a file
// through that module stays selected (V1-5651, TJAA-V0-1187).
func TestSpreadRunnerImportKeepsModuleASource_V15651(t *testing.T) {
	root := garden(t, map[string]string{
		"data/config.txt":    "v1\n",
		"src/helper.ts":      "export const cfg = 'data/config.txt'\nexport const h = { ...import('vitest') }\n",
		"src/helper.test.ts": "import { test } from 'vitest'\nimport { h } from './helper'\ntest('h', () => h)\n",
	})
	if got := buildPlan(t, root, "data/config.txt").SelectedTests(); !slices.Contains(got, "src/helper.test.ts") {
		t.Errorf("selected=%v", got)
	}
}

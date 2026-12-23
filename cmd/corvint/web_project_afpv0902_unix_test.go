//go:build unix

package main

import (
	"strings"
	"testing"
)

// webProjectRepository is the shape of beamfall-web in V1-5801: a JSX text apostrophe, a JSON
// catalog import, a declaration file and a Makefile gate, with the Vitest config named in extra.
func webProjectRepository(t *testing.T, extra map[string]string) (root, base string) {
	t.Helper()
	files := map[string]string{
		".corvint/test-commands.json": `{"profile": "corvint-test-commands/0", "languages": {}, "runners": {"vitest": ["npx", "vitest", "run"]}}`,
		"package.json":                `{"name": "web", "private": true, "devDependencies": {"vitest": "3.0.0"}, "scripts": {"test": "vitest run"}}`,
		"locales/en.json":             "{\"title\": \"Live TV\"}\n",
		"script/catalogs.d.mts":       "export interface Catalog { readonly locale: string }\nexport function render(catalog: Catalog): string\n",
		"src/catalogs.ts":             "import en from '../locales/en.json' with { type: 'json' }\nexport const catalogs = { en }\n",
		"src/Surface.tsx":             "import { catalogs } from './catalogs'\nexport const Surface = () => <p title={catalogs.en.title}>Partial at the server's 5,000-channel limit.</p>\n",
		"src/Surface.test.tsx":        "import { test } from 'vitest'\nimport { Surface } from './Surface'\ntest('surface', () => { Surface() })\n",
		"src/pendingStepUp.ts":        "export const pending = 1\n",
		"src/pendingStepUp.test.ts":   "import { test } from 'vitest'\nimport { pending } from './pendingStepUp'\ntest('pending', () => { pending })\n",
	}
	for name, content := range extra {
		files[name] = content
	}
	root = inventoryRepository(t, files)
	return root, gitOutput(t, root, "rev-parse", "HEAD")
}

// AFP-V0-902..904 (V1-5801): with no executable config a one-line change in this layout is a
// narrowed plan, and a changed JSON catalog still selects the test that reaches its importer. With
// a literal config the one unknown left is the config, which SLF-V1-006 holds.
func TestAFPV0902WebProjectPlan(t *testing.T) {
	const config = "import { defineConfig } from 'vitest/config'\nexport default defineConfig({ test: { setupFiles: ['./test/setup.ts'], include: ['src/**/*.test.{ts,tsx}'] } })\n"
	root, base := webProjectRepository(t, nil)
	writeInventoryFiles(t, root, map[string]string{"src/pendingStepUp.ts": "export const pending = 2\n"})
	commitAll(t, root, "change")
	_, raw, stderr, code := runAffectedCLI(t, root, "--base", base)
	if code != 0 || !strings.Contains(string(raw), `"selectionVerdict":{"scope":"narrowed","unknown":[]`) ||
		!strings.Contains(string(raw), "src/pendingStepUp.test.ts") || strings.Contains(string(raw), `"unit":"typescript:vitest:src/Surface.test.tsx"`) {
		t.Fatalf("exit %d %s %s", code, stderr, raw)
	}

	base = gitOutput(t, root, "rev-parse", "HEAD")
	writeInventoryFiles(t, root, map[string]string{"locales/en.json": "{\"title\": \"TV\"}\n"})
	commitAll(t, root, "catalog")
	if _, raw, stderr, code = runAffectedCLI(t, root, "--base", base); code != 0 || !strings.Contains(string(raw), "src/Surface.test.tsx") {
		t.Fatalf("exit %d %s %s", code, stderr, raw)
	}

	root, base = webProjectRepository(t, map[string]string{"vitest.config.ts": config, "test/setup.ts": "export const ready = true\n",
		"Makefile": "gate:\n\tnpx vitest run\n.PHONY: gate\n"})
	writeInventoryFiles(t, root, map[string]string{"src/pendingStepUp.ts": "export const pending = 2\n"})
	commitAll(t, root, "change")
	_, raw, stderr, _ = runAffectedCLI(t, root, "--base", base)
	if !strings.Contains(string(raw), "typescript:executable-config-unresolved:vitest.config.ts") ||
		strings.Contains(string(raw), "unparsed-source") || strings.Contains(string(raw), "relative-import-unresolved") {
		t.Fatalf("%s %s", stderr, raw)
	}
}

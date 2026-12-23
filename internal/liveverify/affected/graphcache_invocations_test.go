// SPDX-License-Identifier: Apache-2.0
package affected_test

import (
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// TJAA-V0-1188 (V1-5844): the files that start Vitest are inputs of the graph, so a cached graph
// is rebuilt when one of them, in a hidden directory or not, starts to name another config.
func TestGraphCacheReadsVitestInvocations_V1_5844(t *testing.T) {
	pinnable(t)
	for script, command := range map[string]string{"tools/run.sh": "npx vitest run", ".github/workflows/ci.yml": "run: npx vitest run"} {
		t.Run(script, func(t *testing.T) {
			root, dir := t.TempDir(), privateCacheDir(t)
			writeCacheFixture(t, root, map[string]string{
				"package.json":     `{"scripts":{"test":"vitest run"},"devDependencies":{"vitest":"4.0.0"}}`,
				"vitest.config.ts": "export default { test: { globals: true } };\n",
				"src/a.ts":         "export const a = 1;\n",
				"src/a.test.ts":    "import { test } from 'vitest';\nimport './a';\ntest('a', () => {});\n",
				script:             command + "\n",
			})
			_, outcome := buildCached(t, root, dir, graphCacheIdentity)
			if !outcome.Stored {
				t.Fatalf("fixture must store: %+v", outcome)
			}
			graph, outcome := buildCached(t, root, dir, graphCacheIdentity)
			if plan := affected.Select(graph, []string{"src/a.ts"}); !outcome.Hit || len(plan.Unknown) != 0 {
				t.Fatalf("control: %+v, unknown %v", outcome, plan.Unknown)
			}
			writeCacheFixture(t, root, map[string]string{script: command + " --config other.ts\n"})
			graph, outcome = buildCached(t, root, dir, graphCacheIdentity)
			if plan := affected.Select(graph, []string{"src/a.ts"}); outcome.Hit || len(plan.Unknown) == 0 {
				t.Fatalf("after the edit: %+v, unknown %v", outcome, plan.Unknown)
			}
		})
	}
}

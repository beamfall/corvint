// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"strings"
	"testing"
)

// TJAA-V0-1188 (V1-5844): a run of a pattern, or of a script it does not spell out, is one however
// its text is laid out in lines.
func TestVitestScriptPatternOverLines_V1_5844(t *testing.T) {
	const scripts = `"test":"vitest run","t:u":"vitest run"`
	read := vitestInvocations{scripts: map[string]bool{"t:u": true}, configs: map[string]bool{}}
	loud := []struct{ name, body string }{
		{"run.sh", "pnpm run \\\n  \"/^t:.*/\" --config config/unit.ts\n"},
		{"run.sh", "pnpm run \\\r\n  /^t:.*/ --config config/unit.ts\r\n"},
		{"run.sh", "set -e\npnpm \\\n  run \\\n  --parallel \\\n  '/^t:.*/' \\\n  --config config/unit.ts\n"},
		{"run.sh", "pnpm run /^t\\\n:.*/ --config config/unit.ts\n"},
		{"run.sh", "pnpm run \"/^t\\\n:.*/\" --config config/unit.ts\n"},
		{"run.sh", "pnpm run \\\n  \"$X\" --config config/unit.ts\n"},
		{"run.cmd", "pnpm run ^\r\n  /^t:.*/ --config config/unit.ts\r\n"},
		{"run.ps1", "pnpm run `\n  '/^t:.*/' --config config/unit.ts\n"},
		{"run.ps1", "pnpm run`\n  '/^t:.*/' --config config/unit.ts\n"},
		{"run.ps1", "pnpm run`\n'/^t:.*/' --config config/unit.ts\n"},
		{"Makefile", "x:\n\tpnpm run \\\n\t\t'/^t:.*/' --config config/unit.ts\n"},
		{"Dockerfile", "FROM a\nRUN pnpm run \\\n  # all of them\n\n  '/^t:.*/' --config config/unit.ts\n"},
		{"a.toml", "run = \"\"\"pnpm run \\\n  /^t:.*/ --config config/unit.ts\"\"\"\n"},
		{"ci.yml", "a:\n  - run: |\n      pnpm run \\\n        '/^t:.*/' --config config/unit.ts\n"},
		{"ci.yml", "a:\n  - run: >\n      pnpm run\n      '/^t:.*/'\n      --config config/unit.ts\n"},
		{"ci.yml", "a:\n  - run: >-\n\n      pnpm run\n\n      '/^t:.*/' --config config/unit.ts\n    name: b\n"},
		{"ci.yml", "a:\n  - >-\n    pnpm run\n    '/^t:.*/' --config config/unit.ts\n"},
		{"ci.yml", "a:\n  - run: >\n      pnpm run\n      ${X} --config config/unit.ts\n"},
		{"ci.yml", "a:\n  - run: pnpm run\n      '/^t:.*/' --config config/unit.ts\n"},
		{"ci.yml", "a:\n  - run: pnpm run\n\n      '/^t:.*/'\n      --config config/unit.ts\n    name: b\n"},
		{"ci.yml", "a:\n  - pnpm run\n    '/^t:.*/' --config config/unit.ts\n"},
		{"ci.yml", "a:\n  - run:\n      pnpm run\n      '/^t:.*/' --config config/unit.ts\n"},
		{"ci.yml", "a:\n  - run: &x\n      pnpm run\n      '/^t:.*/' --config config/unit.ts\n"},
		{"ci.yml", "a:\n  - run: \"pnpm run\n      '/^t:.*/' --config config/unit.ts\"\n"},
		{"ci.yml", "a:\n  - run: \"pnpm run\n '/^t:.*/' --config config/unit.ts\"\n"},
		{"ci.yml", "a:\n  - run: 'pnpm run\n\n      \"/^t:.*/\" --config config/unit.ts'\n"},
		{"ci.yml", "a:\n  - run: \"pnpm run \\\n      '/^t:.*/' --config config/unit.ts\"\n"},
		{"package.json", vitestPackage(scripts + `,"own":"pnpm run \\\n  /^t:.*/ --config config/unit.ts"`)},
		{"package.json", vitestPackage(scripts + `,"own":"pnpm run \\\r\n  /^t:.*/ --config config/unit.ts"`)},
		{"tasks.json", `{"command":"pnpm run \\\n  /^t:.*/ --config config/unit.ts"}`},
		{"tools/run.mjs", "import { execSync } from 'node:child_process';\nexecSync(`pnpm run \\\n  /^t:.*/ --config config/unit.ts`);\n"},
		{"tools/run.py", "import subprocess\nsubprocess.run(\"\"\"pnpm run \\\n  /^t:.*/ --config config/unit.ts\"\"\", shell=True)\n"},
	}
	for _, row := range loud {
		for setting, base := range closingSettings() {
			files := map[string]string{"package.json": vitestPackage(scripts)}
			files[row.name] = row.body
			if plan := aliasPlan(t, closingRepository(t, base, files), "src/lib/word.ts"); len(plan.Unknown) == 0 {
				t.Errorf("%s, %s %q: selected %v with no unknown", setting, row.name, row.body, selectedTests(plan))
			}
		}
	}
	for _, row := range []struct{ name, body string }{
		{"run.sh", "pnpm install \\\n  --frozen-lockfile\ncp /a/ b\n"},
		{"run.sh", "pnpm install\n/a/ b\n"},
		{"run.sh", "pnpm install \\\n\n/a/ b\n"},
		{"Makefile", "x:\n\tpnpm install\n\tcp \\\n\t  /a/ b\n"},
		{"Dockerfile", "RUN pnpm install\n\nCOPY /a/ b\n"},
		{"ci.yml", "a:\n  - run: |\n      pnpm install \\\n        --frozen-lockfile\n      cp /a/ b\n"},
		{"ci.yml", "a:\n  - run: >\n      echo a\n      b\n    name: pnpm\n  - run: cp /a/ b\n"},
		{"ci.yml", "a:\n  - uses: pnpm\n    with: &x\n      path: /a/\n  - run: pnpm install\n  - run: cp /a/ b\n"},
		{"ci.yml", "---\na: pnpm\nb: /a/\nc:\n- pnpm\n- /a/\nd: \"pnpm\"\ne: ' /a/ '\n"},
		{"ci.yml", "a:\n  pnpm:\n    b: /a/\n"},
		{"ci.yml", "a:\n  - run: |\n      echo a\n\n      echo pnpm\n        /a/ b\n"},
		{"ci.yml", "a: &x\n  uses: pnpm\n  b: /a/\n"},
		{"ci.yml", "a b (c):\n  uses: pnpm\n  b: /a/\n"},
	} {
		if at, token := read.commandFile(row.name, row.body); token != "" {
			t.Errorf("%s %q is refused at %d, %q", row.name, row.body, at, token)
		}
	}
	// The place is the line where the text starts.
	for name, body := range map[string]string{
		"run.sh":     "set -e\npnpm \\\n  run \\\n  /^t/\n",
		"Dockerfile": "FROM a\n\npnpm run \\\n  /^t/\n",
		"notes.txt":  "first\npnpm run \\\n  /^t/\n",
	} {
		if at, token := read.commandFile(name, body); at != strings.Index(body, "pnpm") || token != "script" {
			t.Errorf("%s: refused at %d, %q", name, at, token)
		}
	}
}

// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// AFL-V1-007 (V1-5651): the graph lists each import it may hold no edge for, and nothing for an
// import with an edge or a proof.
func TestOpenImports_V15651(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"package.json":  `{"name":"shop","dependencies":{"react":"19","lib":"file:./vendor/lib"}}`,
		"tsconfig.json": `{"compilerOptions":{"paths":{"@cart":["src/Cart.vue"]}}}`,
		"src/price.ts":  "export const price = 1;\n",
		"src/linked.ts": "import { price } from \"./price\";\nimport react from \"react\";\nimport fs from \"fs\";\n",
		"src/open.ts": "import Cart from \"@cart\"; import \"./absent\";\nimport x from \"unknown/x\"; import l from \"lib\";\n" +
			"export const a = () => import(\"./price\");\nexport const b = (n: string) => import(`./w/${n}.json`);\n" +
			"export const c = import.meta.glob(\"./*.{ts,vue}\");\nexport const d = (n: string) => import(n);\n",
	} {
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
	if open := graph.OpenImports("src/linked.ts"); len(open) != 0 {
		t.Errorf("linked.ts has open imports %+v", open)
	}
	got := map[string]affected.OpenImport{}
	for _, one := range graph.OpenImports("src/open.ts") {
		got[one.Specifier] = one
	}
	for specifier, want := range map[string]struct {
		path     string
		unproved bool
	}{
		"@cart": {"src/Cart.vue", true}, "./absent": {"src/absent", false},
		"unknown/x": {"", true}, "lib": {"", true}, "./w/${n}.json": {"", true}, "./*.vue": {"", true}, "": {"", true},
		"./../src/linked.ts": {"src/linked.ts", false},
	} {
		one, found := got[specifier]
		path := ""
		if len(one.Paths) != 0 {
			path = one.Paths[0]
		}
		if !found || path != want.path || one.Unproved != want.unproved {
			t.Errorf("%q: got %+v (listed %t), want path %q unproved %t", specifier, one, found, want.path, want.unproved)
		}
	}
	// The literal import() of ./price is an edge (TJAA-V0-1180), so src/price.ts is not open.
	if len(got) != 8 {
		t.Errorf("open.ts has open imports %+v, want 8", got)
	}
}

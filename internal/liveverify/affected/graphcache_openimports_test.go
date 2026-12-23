// SPDX-License-Identifier: Apache-2.0

package affected_test

import (
	"reflect"
	"testing"
)

// AFL-V1-007 (V1-5651): a graph restored from the cache lists the same open imports as a fresh one,
// and the open imports are no part of the digest that names it.
func TestGraphCacheOpenImports_V15651(t *testing.T) {
	pinnable(t)
	root, dir := t.TempDir(), privateCacheDir(t)
	const file = "src/open.ts"
	writeCacheFixture(t, root, map[string]string{
		"package.json": `{"name":"shop"}`,
		file:           "import Cart from \"./Cart.vue\";\nimport x from \"@x/y\";\nexport const load = (n: string) => import(n);\n",
	})
	fresh, outcome := buildCached(t, root, dir, graphCacheIdentity)
	if !outcome.Stored {
		t.Fatalf("fixture must store: %+v", outcome)
	}
	cached, outcome := buildCached(t, root, dir, graphCacheIdentity)
	if !outcome.Hit {
		t.Fatalf("fixture must hit: %+v", outcome)
	}
	if got := fresh.OpenImports(file); len(got) != 3 || !reflect.DeepEqual(got, cached.OpenImports(file)) {
		t.Fatalf("open imports: fresh %+v cached %+v, want the same 3", got, cached.OpenImports(file))
	}
	if fresh.Digest() != cached.Digest() {
		t.Fatalf("digest differs after restore: %s %s", fresh.Digest(), cached.Digest())
	}
}

// SPDX-License-Identifier: Apache-2.0

package flowreports

import (
	"fmt"
	"strings"
	"testing"
)

// importTargetUnowned is the graph unknown reason of an existing file that code under a link target
// imports and no unit of the impact graph owns.
const importTargetUnowned = "IMPORT_TARGET_UNOWNED"

const cartImportsPrice = "<script setup lang=\"ts\">\nimport { price } from \"../lib/price\";\n</script>\n<template><span>{{ price }}</span></template>\n"

// AFL-V1-007 (owner ruling 2026-12-23, V1-5651): the changed price.ts reaches a flow only through
// Cart.vue, a file that did not change, that no link names and that no adapter owns. The linked
// code imports Cart.vue, so what the change reaches is unknown and never an empty list.
func TestAFLV1007UnownedImportIsReachUnknown_V15651(t *testing.T) {
	search := func(imports string) string {
		return imports + "export function find(q: string): string {\n  return q;\n}\n"
	}
	var crowded strings.Builder
	for i := range 40 {
		fmt.Fprintf(&crowded, "import a%02d from \"./absent/a%02d\";\n", i, i)
	}
	for name, files := range map[string]map[string]string{
		"imported by the link target": {"src/search.ts": search("import Cart from \"./components/Cart.vue\";\n")},
		"imported by a module the target imports": {
			"src/search.ts": search("import { shown } from \"./shown\";\n"),
			"src/shown.ts":  "import Cart from \"./components/Cart.vue\";\nexport const shown = Cart;\n",
		},
		"without its extension":     {"src/search.ts": search("import Cart from \"./components/Cart\";\n")},
		"with a query":              {"src/search.ts": search("import Cart from \"./components/Cart.vue?component\";\n")},
		"through an alias":          {"src/search.ts": search("import Cart from \"@/components/Cart.vue\";\n")},
		"past the frontier's bound": {"src/absent.ts": crowded.String(), "src/search.ts": search("import Cart from \"./components/Cart.vue\";\n")},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newShop(t)
			write(t, fx.root, map[string]string{cartPath: cartImportsPrice, pricePath: "export const price = 1;\n"})
			write(t, fx.root, files)
			base := commit(t, fx.root, "D: search imports Cart.vue, which imports price.ts")
			write(t, fx.root, map[string]string{pricePath: "export const price = 2;\n"})
			commit(t, fx.root, "E: change only price.ts")
			impact := wantEveryFlowReachUnknown(t, fx.root, base, []string{pricePath})
			if !graphNames(impact, importTargetUnowned, cartPath) {
				t.Errorf("graph unknown %q does not name %s", impact.Graph.Unknown, cartPath)
			}
		})
	}
}

// AFL-V1-007: an unresolved import leaves reach narrow when it cannot carry the change to a flow:
// the file holds no imports of code, no file has the name, or no code under a link target imports it.
func TestAFLV1007HarmlessUnresolvedImportStaysNarrow_V15651(t *testing.T) {
	const search = "export function find(q: string): string {\n  return q;\n}\n"
	for name, files := range map[string]map[string]string{
		"a stylesheet":              {"src/search.ts": "import \"./search.css\";\n" + search, "src/search.css": "a{}\n"},
		"data":                      {"src/search.ts": "import words from \"./words.json\";\n" + search, "src/words.json": "[]\n"},
		"a file that is not there":  {"src/search.ts": "import Cart from \"./components/Gone.vue\";\n" + search},
		"an importer under no flow": {"src/admin.ts": "import Cart from \"./components/Cart.vue\";\nexport default Cart;\n", cartPath: cartImportsPrice},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newShop(t)
			write(t, fx.root, files)
			write(t, fx.root, map[string]string{pricePath: "export const price = 1;\n"})
			base := commit(t, fx.root, "D: an unresolved import")
			write(t, fx.root, map[string]string{pricePath: "export const price = 2;\n"})
			commit(t, fx.root, "E: change only price.ts")
			if impact := impactOf(t, fx.root, base); len(impact.Flows) != 0 || impact.ReachUnknown != nil || graphNames(impact, importTargetUnowned, "") {
				t.Fatalf("flows %+v reach_unknown %v graph unknown %q", impact.Flows, impact.ReachUnknown, impact.Graph.Unknown)
			}
		})
	}
}

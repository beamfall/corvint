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

// AFL-V1-007 (V1-5651): every form of import that does not resolve to an owned module leaves the
// reach unknown, whatever else the importing file imports, on its own line or on the same one.
func TestAFLV1007EveryImportFormIsReachUnknown_V15651(t *testing.T) {
	const (
		static     = "import Cart from \"./components/Cart.vue\";\n"
		target     = "src/search.ts"
		workspaces = `{"name":"shop","private":true,"workspaces":["packages/*"]}` + "\n"
	)
	paths := func(mapped string) string {
		return `{"compilerOptions":{"baseUrl":".","paths":{` + mapped + "}}}\n"
	}
	for name, test := range map[string]struct {
		files map[string]string
		// names is the text the graph's unknown entry holds; Cart.vue's path when empty.
		names string
	}{
		"literal import() in an arrow":        {files: map[string]string{target: "export const load = () => import(\"./components/Cart.vue\");\n"}},
		"awaited literal import()":            {files: map[string]string{target: "export async function find() {\n  return await import(\"./components/Cart.vue\");\n}\n"}},
		"literal import() in lazy":            {files: map[string]string{target: "import { lazy } from \"./lazy\";\nexport const Cart = lazy(() => import(\"./components/Cart.vue\"));\n", "src/lazy.ts": "export const lazy = (load: unknown) => load;\n"}},
		"literal import() with options":       {files: map[string]string{target: "export const load = () => import(\"./components/Cart.vue\", { with: {} });\n"}},
		"import() of a plain template":        {files: map[string]string{target: "export const load = () => import(`./components/Cart.vue`);\n"}},
		"literal import() in JavaScript":      {files: map[string]string{target: "import \"./shown.js\";\n", "src/shown.js": "export const load = () => import(\"./components/Cart.vue\");\n"}},
		"literal import() of an owned module": {files: map[string]string{target: "export const load = () => import(\"./shown\");\n", "src/shown.ts": static + "export default Cart;\n"}},
		"after an undeclared bare import":     {files: map[string]string{target: "import { browser } from \"$app/env\";\nimport Cart from \"$lib/components/Cart.vue\";\n"}},
		"a bare path after a bare package":    {files: map[string]string{target: "import axios from \"axios\";\nimport Cart from \"components/Cart.vue\";\n"}},
		"on a line with a stylesheet":         {files: map[string]string{target: "import \"./a.css\"; " + static, "src/a.css": "a{}\n"}},
		"on a line with an absent file":       {files: map[string]string{target: "import \"./absent\"; " + static}},
		"on a line with an aliased stylesheet": {files: map[string]string{target: "import \"@/a.css\"; import Cart from \"@/components/Cart.vue\";\n", "src/a.css": "a{}\n",
			"tsconfig.json": paths(`"@/*":["src/*"]`)}},
		"an alias that renames its directory": {files: map[string]string{target: "import Cart from \"@app/ui/Cart.vue\";\n", "tsconfig.json": paths(`"@app/ui/*":["src/components/*"]`)}},
		"an alias of one file":                {files: map[string]string{target: "import Cart from \"@cart\";\n", "tsconfig.json": paths(`"@cart":["src/components/Cart.vue"]`)}},
		"an alias no config declares":         {files: map[string]string{target: "import Cart from \"@cart\";\n"}, names: "@cart imported by src/search.ts"},
		"a root-absolute path":                {files: map[string]string{target: "import Cart from \"/src/components/Cart.vue\";\n"}},
		"a file of a workspace package": {files: map[string]string{target: "import Cart from \"@acme/ui/Cart.vue\";\n", "package.json": workspaces,
			"packages/ui/package.json": `{"name":"@acme/ui"}` + "\n", "packages/ui/index.ts": "export const ui = 1;\n",
			"packages/ui/Cart.vue": strings.ReplaceAll(cartImportsPrice, "../lib", "../../src/lib")}, names: "packages/ui/Cart.vue"},
		"a workspace package that holds one": {files: map[string]string{target: "import { ui } from \"@acme/ui\";\n", "package.json": workspaces,
			"packages/ui/package.json": `{"name":"@acme/ui"}` + "\n", "packages/ui/index.ts": "export const ui = 1;\n",
			"packages/ui/Cart.vue": strings.ReplaceAll(cartImportsPrice, "../lib", "../../src/lib")}, names: "packages/ui imported by src/search.ts"},
		"a package.json import": {files: map[string]string{target: "import Cart from \"#cart\";\n",
			"package.json": `{"name":"shop","imports":{"#cart":"./src/components/Cart.vue"}}` + "\n"}},
		"with a fragment":               {files: map[string]string{target: "import Cart from \"./components/Cart.vue#x\";\n"}},
		"beside its declaration module": {files: map[string]string{target: static, "src/components/Cart.vue.d.ts": "declare const Cart: unknown;\nexport default Cart;\n"}},
		"a computed template import()":  {files: map[string]string{target: "export const load = (name: string) => import(`./components/${name}.vue`);\n"}, names: "./components/${name}.vue imported by src/search.ts"},
		"an alias of one like data":     {files: map[string]string{target: "import \"@/icons.map\";\n", "src/icons.map.ts": "export { price } from \"./lib/price\";\n"}, names: "@/icons.map imported by src/search.ts"},
		"a computed require":            {files: map[string]string{target: "import \"./shown.js\";\n", "src/shown.js": "module.exports = (name) => require(\"./components/\" + name);\n"}, names: "computed import in src/shown.js"},
		"import.meta.glob":              {files: map[string]string{target: "export const all = import.meta.glob(\"./components/*.vue\");\n"}, names: "./components/*.vue imported by src/search.ts"},
		"require.context":               {files: map[string]string{target: "import \"./shown.js\";\n", "src/shown.js": "module.exports = require.context(\"./components\", true, /\\.vue$/);\n"}, names: "src/components imported by src/shown.js"},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newShop(t)
			write(t, fx.root, map[string]string{cartPath: cartImportsPrice, pricePath: "export const price = 1;\n"})
			write(t, fx.root, test.files)
			base := commit(t, fx.root, "D: the linked code loads Cart.vue, which imports price.ts")
			write(t, fx.root, map[string]string{pricePath: "export const price = 2;\n"})
			commit(t, fx.root, "E: change only price.ts")
			impact := wantEveryFlowReachUnknown(t, fx.root, base, []string{pricePath})
			names := test.names
			if names == "" {
				names = cartPath
			}
			if !graphNames(impact, importTargetUnowned, names) {
				t.Errorf("graph unknown %q does not name %s", impact.Graph.Unknown, names)
			}
		})
	}
}

// AFL-V1-007 (V1-5651): a changed module that linked code loads by an import the graph has no edge
// for leaves the reach unknown. It is no hit, because every hit is a test the affected plan selects
// (APK-V0-007) and that plan has the same missing edge.
func TestAFLV1007OwnedModuleWithoutAnEdgeIsReachUnknown_V15651(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"package.json import": {"src/search.ts": "import { price } from \"#price\";\nexport const shown = price;\n",
			"package.json": `{"name":"shop","imports":{"#price":"./src/lib/price.ts"}}` + "\n"},
		"root-absolute path": {"src/search.ts": "import { price } from \"/src/lib/price\";\nexport const shown = price;\n"},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newShop(t)
			write(t, fx.root, files)
			write(t, fx.root, map[string]string{pricePath: "export const price = 1;\n"})
			base := commit(t, fx.root, "D: search loads price.ts")
			write(t, fx.root, map[string]string{pricePath: "export const price = 2;\n"})
			commit(t, fx.root, "E: change only price.ts")
			impact := wantEveryFlowReachUnknown(t, fx.root, base, []string{pricePath})
			if !graphNames(impact, importTargetUnowned, pricePath+" imported by src/search.ts") {
				t.Errorf("graph unknown %q does not name %s", impact.Graph.Unknown, pricePath)
			}
		})
	}
}

// AFL-V1-007 (V1-5651): an import proved to load nothing of this repository, or only files that
// import no code, leaves the reach resolved.
func TestAFLV1007ProvedExternalImportStaysNarrow_V15651(t *testing.T) {
	const manifest = `{"name":"shop","dependencies":{"react":"^19"},"devDependencies":{"@types/estree":"1"}}` + "\n"
	for name, files := range map[string]map[string]string{
		"a declared dependency":           {"src/search.ts": "import { lazy } from \"react\";\nimport { jsx } from \"react/jsx-runtime\";\nexport const load = () => import(\"react\");\n", "package.json": manifest},
		"a dependency declared for types": {"src/search.ts": "import type { Node } from \"estree\";\nexport type Found = Node;\n", "package.json": manifest},
		"a runtime builtin":               {"src/search.ts": "import fs from \"node:fs\";\nimport { readFile } from \"fs/promises\";\nimport path from \"path\";\n"},
		"a builtin under a baseUrl":       {"src/search.ts": "import path from \"path\";\nimport { lazy } from \"react\";\n", "package.json": manifest, "tsconfig.json": "{\"compilerOptions\":{\"baseUrl\":\".\"}}\n"},
		"a workspace package of owned code": {"src/search.ts": "import { ui } from \"@acme/ui\";\n", "package.json": `{"name":"shop","workspaces":["packages/*"]}` + "\n",
			"packages/ui/package.json": `{"name":"@acme/ui"}` + "\n", "packages/ui/index.ts": "export const ui = 1;\n", "packages/ui/README.md": "ui\n", "packages/ui/ui.css": "a{}\n"},
		"a lazy stylesheet":                       {"src/search.ts": "export const load = () => import(\"./a.css\");\n", "src/a.css": "a{}\n"},
		"an aliased data file":                    {"src/search.ts": "import words from \"@/words\";\n", "src/words.json": "[]\n", "tsconfig.json": "{\"compilerOptions\":{\"paths\":{\"@/*\":[\"./src/*\"]}}}\n"},
		"a glob of data":                          {"src/search.ts": "export const all = import.meta.glob(\"./words/*.json\");\n", "src/words/en.json": "[]\n"},
		"a lazy module the change does not reach": {"src/search.ts": "export const load = () => import(\"./shown\");\n", "src/shown.ts": "export const shown = 1;\n"},
		"a computed import of data":               {"src/search.ts": "export const load = (name: string) => import(`./words/${name}.json`);\n"},
		"a computed import outside":               {"src/admin.ts": "export const load = (name: string) => import(name);\n"},
		"a module beside a template": {"src/search.ts": "import { cart } from \"./cart.component\";\nexport const shown = cart;\n", "src/cart.component.ts": "export const cart = 1;\n",
			"src/cart.component.html": "<p></p>\n"},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newShop(t)
			write(t, fx.root, files)
			write(t, fx.root, map[string]string{cartPath: cartImportsPrice, pricePath: "export const price = 1;\n"})
			base := commit(t, fx.root, "D: imports that cannot carry the change")
			write(t, fx.root, map[string]string{pricePath: "export const price = 2;\n"})
			commit(t, fx.root, "E: change only price.ts")
			if impact := impactOf(t, fx.root, base); len(impact.Flows) != 0 || impact.ReachUnknown != nil || graphNames(impact, importTargetUnowned, "") {
				t.Fatalf("flows %+v reach_unknown %v graph unknown %q", impact.Flows, impact.ReachUnknown, impact.Graph.Unknown)
			}
		})
	}
}

// AFL-V1-007, TJAA-V0-1180 (V1-5801): the graph has an edge for a literal import() of a module, so
// the report names the flow that loads it and leaves the other one out.
func TestAFLV1007LiteralImportEdgeNamesItsFlow_V15801(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"module": {"src/search.ts": "export const load = () => import(\"./lib/price\");\n"},
		"module named like data": {
			"src/search.ts":    "export const load = () => import(\"./icons.map\");\n",
			"src/icons.map.ts": "export { price } from \"./lib/price\";\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newShop(t)
			write(t, fx.root, files)
			write(t, fx.root, map[string]string{pricePath: "export const price = 1;\n"})
			base := commit(t, fx.root, "D: search loads price.ts")
			write(t, fx.root, map[string]string{pricePath: "export const price = 2;\n"})
			commit(t, fx.root, "E: change only price.ts")
			impact := impactOf(t, fx.root, base)
			if len(impact.Flows) != 1 || impact.Flows[0].FlowID != "search" || impact.Flows[0].Reason != "" {
				t.Errorf("impact flows %+v, want only search, reached by an edge", impact.Flows)
			}
			if len(impact.ReachUnknown) != 0 || graphNames(impact, importTargetUnowned, "") {
				t.Errorf("reach_unknown %v, graph unknown %q, want no open import", impact.ReachUnknown, impact.Graph.Unknown)
			}
		})
	}
}

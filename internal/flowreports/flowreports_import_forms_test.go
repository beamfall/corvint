// SPDX-License-Identifier: Apache-2.0

package flowreports

import "testing"

// AFL-V1-007 (V1-5651): a form of loading the scan does not follow, or a name with no proof that it
// is external, leaves the reach unknown: an import is open until something proves otherwise.
func TestAFLV1007OpenUntilProvedOtherwise_V15651(t *testing.T) {
	const (
		target   = "src/search.ts"
		shown    = "src/shown.js"
		viaShown = "import \"./shown.js\";\n"
		price    = pricePath + " imported by " + target
		computed = "computed import in "
		react    = `{"name":"shop","dependencies":{"react":"^19"}}` + "\n"
	)
	type files = map[string]string
	one := func(body string) files { return files{target: body} }
	js := func(body string) files { return files{target: viaShown, shown: body} }
	for name, test := range map[string]struct {
		files files
		// names is the text the graph's unknown entry holds; Cart.vue's path when empty.
		names string
	}{
		"a glob of modules":           {one("export const all = import.meta.glob(\"./lib/*.ts\");\n"), price},
		"a recursive glob of modules": {one("export const all = import.meta.glob(\"./**/*.ts\");\n"), price},
		"an eager glob of modules":    {one("export const all = import.meta.glob(\"./lib/*.ts\", { eager: true, import: \"price\" });\n"), price},
		"a glob list of modules":      {one("export const all = import.meta.glob([\"./lib/*.ts\", \"!./lib/x.ts\"]);\n"), price},
		"a glob of pages": {files{target: "export const all = import.meta.glob(\"./pages/*.ts\");\n",
			"src/pages/cart.ts": "import Cart from \"../components/Cart.vue\";\nexport default Cart;\n"}, cartPath + " imported by src/pages/cart.ts"},
		"a glob the graph matches nothing for": {one("export const all = import.meta.glob(\"./absent/*.ts\");\n"), "./absent/*.ts imported by " + target},
		"a context of modules":                 {js("module.exports = require.context(\"./lib\");\n"), pricePath + " imported by " + shown},
		"a context under an alias":             {js("module.exports = require.context(\"@/components\", true, /\\.vue$/);\n"), computed + shown},
		"a glob on an optional chain":          {one("export const all = import.meta?.glob(\"./components/*.vue\");\n"), computed + target},
		"import.meta.webpackContext":           {js("export default import.meta.webpackContext(\"./components\");\n"), computed + shown},

		"a spread require":            {files: js("module.exports = { ...require(\"./components/Cart.vue\") };\n")},
		"a spread require in a list":  {files: js("module.exports = [...require(\"./components/Cart.vue\")];\n")},
		"a spread import()":           {files: one("export const load = async () => ({ ...(await import(\"./components/Cart.vue\")) });\n")},
		"a spread import() of a list": {files: one("export const all = [...import(\"./components/Cart.vue\")];\n")},
		"a spread glob":               {one("export const all = { ...import.meta.glob(\"./components/*.vue\") };\n"), "./components/*.vue imported by " + target},
		"a spread glob of modules":    {one("export const all = { ...import.meta.glob(\"./lib/*.ts\") };\n"), price},

		"a path below a builtin's name":  {files: one("import Cart from \"constants/Cart.vue\";\n")},
		"a module below a builtin":       {files: files{target: "import \"util/helpers\";\n", "src/util/helpers.vue": cartImportsPrice}, names: "src/util/helpers.vue"},
		"a list below a builtin's name":  {files: files{target: "import \"events/list\";\n", "src/events/list.vue": cartImportsPrice}, names: "src/events/list.vue"},
		"a dependency on a local path":   {files: files{target: "import \"ui\";\n", "package.json": `{"name":"shop","dependencies":{"ui":"./packages/ui"}}` + "\n"}, names: "ui imported by " + target},
		"a dependency on a home path":    {files: files{target: "import \"ui\";\n", "package.json": `{"name":"shop","dependencies":{"ui":"~/ui"}}` + "\n"}, names: "ui imported by " + target},
		"a package import with an array": {files: files{target: "import \"#cart\";\n", shown: "export {};\n", "package.json": `{"name":"shop","imports":{"#cart":{"types":"./src/shown.js","default":["./src/components/Cart.vue"]}}}` + "\n"}, names: "#cart imported by " + target},
		"a package import of a package":  {files: files{target: "import \"#cart\";\n", shown: "export {};\n", "package.json": `{"name":"shop","imports":{"#cart":{"types":"./src/shown.js","default":"@acme/ui"}}}` + "\n"}, names: "#cart imported by " + target},
		"files by platform":              {files: files{target: "import Cart from \"./widgets/Cart\";\n", "src/widgets/Cart.web.vue": cartImportsPrice}, names: "src/widgets/Cart.web.vue"},
		"modules by platform":            {files: files{target: "import Cart from \"./widgets/Cart\";\n", "src/widgets/Cart.ios.tsx": "export { price } from \"../lib/price\";\n"}, names: "src/widgets/Cart.ios.tsx imported by " + target},

		"after a literal import() and an ambiguous slash": {files{target: "import \"./other\";\n", "src/other.ts": "export const load = () => import(\"./shown.js\");\n" +
			"export const find = (q: string) => { if (q) /'/.test(q), import(\"./components/Cart.vue\"), /'/.test(q); };\n", shown: "export {};\n"}, computed + "src/other.ts"},
		"createRequire called at once":  {files: js("import { createRequire } from \"module\";\nexport default createRequire(import.meta.url)(\"./components/Cart.vue\");\n")},
		"createRequire of another name": {js("import { createRequire } from \"module\";\nconst load = createRequire(import.meta.url);\nexport default load(\"./components/Cart.vue\");\n"), computed + shown},
		"createRequire renamed":         {js("import { createRequire as make } from \"module\";\nexport default make(import.meta.url)(\"./components/Cart.vue\");\n"), computed + shown},
		"createRequire elsewhere":       {js("import { createRequire } from \"module\";\nconst require = createRequire(\"/srv/app.js\");\nexport default require(\"./x\");\n"), computed + shown},
		"module.require":                {files: js("module.exports = module.require(\"./components/Cart.vue\");\n")},
		"an optional require call":      {files: js("module.exports = require?.(\"./components/Cart.vue\");\n")},
		"require in a sequence":         {js("module.exports = (0, require)(\"./components/Cart.vue\");\n"), computed + shown},
		"require under another name":    {js("const load = require;\nmodule.exports = load(\"./components/Cart.vue\");\n"), computed + shown},
		"require passed on":             {js("module.exports = load(require);\n"), computed + shown},
		"import.defer()":                {files: one("export const load = () => import.defer(\"./components/Cart.vue\");\n")},
		"import.source() computed":      {one("export const load = (n: string) => import.source(n);\n"), computed + target},
		"a member named import":         {files: one("export const load = (jiti: any) => jiti.import(\"./components/Cart.vue\");\n")},
		"jest.requireActual":            {files: js("module.exports = jest.requireActual(\"./components/Cart.vue\");\n")},
		"vi.importActual":               {files: one("export const load = () => vi.importActual<object>(\"./components/Cart.vue\");\n")},
		"after a block on its line":     {files: one("{ } import Cart from \"./components/Cart.vue\";\n")},
		"right after a block":           {files: one("export function f() {}import\"./components/Cart.vue\"\n")},
		"import, line feed, string":     {files: one("import\n\"./components/Cart.vue\";\n")},
		"import, no-break space":        {files: one("import\u00a0\"./components/Cart.vue\";\n")},
		"import(), no-break space":      {files: one("export const load = () => import\u00a0(\"./components/Cart.vue\");\n")},
		"a name with a semicolon":       {files: one("import { \"a;b\" as c } from \"./components/Cart.vue\";\n")},
		"a re-export after a block":     {files: one("{ } export * as Cart from \"./components/Cart.vue\";\n")},
		"an escape in a specifier":      {one("import Cart from \"./components/\\x43art.vue\";\n"), computed + target},
		"a plain escape":                {files: one("import Cart from \"./components\\/Cart.vue\";\n")},
		"in JSX after a URL": {files{target: "import \"./link\";\n", "src/link.tsx": "export const Link = () => <a>http://x.test {import(\"./components/Cart.vue\")}</a>;\n"},
			computed + "src/link.tsx"},
		"in JSX of a script between apostrophes": {js("export const Note = () => <p>don't {import(\"./components/Cart.vue\")} can't</p>;\n"), computed + shown},
		"beside an ordinary package":             {files: files{target: "import { lazy } from \"react\";\nexport const x = [...require(\"./components/Cart.vue\"), lazy];\n", "package.json": react}},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newShop(t)
			write(t, fx.root, map[string]string{cartPath: cartImportsPrice, pricePath: "export const price = 1;\n"})
			write(t, fx.root, test.files)
			base := commit(t, fx.root, "D: the linked code loads what imports price.ts")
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

// AFL-V1-007 (V1-5651): the harmless uses of the loading words are a closed list, and none of them
// raises a false alarm.
func TestAFLV1007HarmlessLoadingWordsStayNarrow_V15651(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"builtin subpaths": {"src/search.ts": "import \"fs/promises\";\nimport \"path/posix\";\nimport \"util/types\";\nimport \"timers/promises\";\nimport \"stream/web\";\nimport \"assert/strict\";\n"},
		"import.meta members": {"src/search.ts": "export const a = [import.meta.url, import.meta.env.DEV, import.meta.hot, (import.meta as any).env.X];\n" +
			"export const b = new URL(\"./x\", import.meta.url);\n"},
		"words in keys, strings and comments": {"src/search.ts": "// import x from \"./gone\" and require it\n" +
			"export const words = { import: 1, require: 2, \"require\": 3, text: \"import('./x') require('./x')\", tpl: `require(\"./x\")` };\n" +
			"export type Options = { require?: boolean; import?: string };\n"},
		"createRequire for require": {"src/search.ts": "import { createRequire } from \"node:module\";\nconst require = createRequire(import.meta.url);\nexport const fs = require(\"fs\");\n"},
		"require guards and members": {"src/search.ts": "import \"./shown.js\";\n", "src/shown.js": "if (typeof require !== \"undefined\" && require.main === module) { require.cache; }\n" +
			"module.exports = require(\"path\");\n"},
		"prose in JSX": {"src/search.ts": "import \"./note\";\n", "src/note.tsx": "export const Note = () => <p>These settings require a restart. You can import your list and export it from here.</p>;\n"},
		"exports with no source": {"src/search.ts": "const from = 1;\nexport { from };\nexport default from;\nexport type T = { a: string };\nexport const s = \"./x\";\n" +
			"export class A { from = \"./x\"; }\nexport function g() {}\n"},
		"a glob the change is not in": {"src/search.ts": "export const all = import.meta.glob(\"./pages/*.ts\");\n", "src/pages/a.ts": "export const a = 1;\n"},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newShop(t)
			write(t, fx.root, files)
			write(t, fx.root, map[string]string{cartPath: cartImportsPrice, pricePath: "export const price = 1;\n"})
			base := commit(t, fx.root, "D: words that load nothing")
			write(t, fx.root, map[string]string{pricePath: "export const price = 2;\n"})
			commit(t, fx.root, "E: change only price.ts")
			if impact := impactOf(t, fx.root, base); len(impact.Flows) != 0 || impact.ReachUnknown != nil || graphNames(impact, importTargetUnowned, "") {
				t.Fatalf("flows %+v reach_unknown %v graph unknown %q", impact.Flows, impact.ReachUnknown, impact.Graph.Unknown)
			}
		})
	}
}
